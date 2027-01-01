// extras.go is the opt-in "extra samplers" seam (P1b): read-only samplers beyond
// the seven Standard ones, switched on by the owner's profile
// (sql.profile = everything | deep, or an explicit sql.extras list).
//
// Everything the Standard path guarantees holds here too: one connection, a
// fixed compile-time statement per sampler that passes lintStatement at init,
// a C6 row cap written into the SQL as TOP n+1, a fixed output struct with a
// column contract, numbers and enums only. What differs is the failure model.
// An extra is optional evidence, so one extra that fails must never degrade the
// Standard samples: it keeps its own back-off, its own continuity epoch and its
// own off-switch, and it never touches State (no OnFailure, OnSlow, OnSuccess).
// Only an instance-level failure (login, network, TLS, database, the C8
// ceiling) goes through Runner.fail, exactly as it would for a Standard sample.
//
// The extras registry is separate from the Standard one on purpose: Samplers()
// is the Standard set and stays exactly that, so a profile of "standard" (the
// default) sends nothing new.
package bbsql

import (
	"context"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Profiles name which extras run. "standard" is the default and sends none.
const (
	ProfileStandard   = "standard"
	ProfileEverything = "everything"
	ProfileDeep       = "deep"
)

// ExtraTier says which profile first includes an extra.
type ExtraTier int

const (
	// TierEverything is the "collect everything possible" set: light, read-only
	// DMV samples whose cost was reviewed.
	TierEverything ExtraTier = iota + 1
	// TierDeep is reserved for heavier samples that only the deep profile adds.
	TierDeep
	// TierText is the query-text unlock. No profile includes it: ExtrasForProfile
	// never lists it, Extras never builds it, and only ExtrasWithText does, when
	// the owner has turned query text on (Runner.QueryTextMaxChars > 0).
	TierText
	// TierNames is the object-name unlock (BL-1175). Like TierText no profile and no check list includes it: only Runner.ObjectNames builds it.
	TierNames
)

// Cadences an extra may use. The Standard registry allows only 15 s and 60 s;
// the slower ones exist because most extras are slow-moving facts.
const (
	ExtraEvery30s = 30 * time.Second
	ExtraEvery5m  = 5 * time.Minute
	ExtraEveryHr  = time.Hour
	ExtraEveryDay = 24 * time.Hour
)

// extraCadenceOK is the allowed cadence set for an extra: one place to widen,
// and a registration outside it stops the process at startup.
var extraCadenceOK = map[time.Duration]bool{
	BaseInterval: true, ExtraEvery30s: true, DemotedInterval: true,
	ExtraEvery5m: true, ExtraEveryHr: true, ExtraEveryDay: true,
}

// extraMaxFailures is how many consecutive failures switch ONE extra off for the
// rest of the process. It never touches State, so it can never auto-off the
// Standard samples.
const extraMaxFailures = 10

// extraMaxClamps is how many consecutive timeouts under a spent tick budget are
// forgiven before the next one counts as a real failure. A 60 s-or-slower extra
// always runs with less than its own limit (Standard already used part of the
// shared budget), so without this bound a permanently slow DMV would never back
// off and would be re-sent every tick.
const extraMaxClamps = 5

// extraBackoffBase and extraBackoffMax bound the retry delay after a failure of
// one extra: base * 2^fails, capped.
const (
	extraBackoffBase = 15 * time.Second
	extraBackoffMax  = 30 * time.Minute
)

type extraEntry struct {
	kind string
	tier ExtraTier
	new  func() Sampler
	// newText builds a TierText sampler with its scrub size cap; nil otherwise.
	newText func(maxChars int) Sampler
}

var (
	extraMu       sync.Mutex
	extraRegistry []extraEntry

	// extraStatements is the extras' own statement table. The statements are ALSO
	// in the private `statements` map (that is the send policy), but never in the
	// exported Statements view the Standard tests pin.
	extraStatements = map[string]string{}
	extraCaps       = map[string]int{}
	// extraSources records the FROM sources the extras approved, so a test can
	// pin the set and a new source cannot slip in without a test edit.
	extraSources = map[string]bool{}
	// extraColumnKeys is the extras' column -> JSON key table, consulted after
	// columnKeys. A column may not be mapped two different ways.
	extraColumnKeys = map[string]string{}
	// extraLintFrags are the per-statement lint carve-outs (bb:qtext, bb:qhash
	// and bb:qobject only), so lintStatement(id, text) applies the same rule at init and in tests.
	extraLintFrags = map[string][]string{}
)

// RegisterExtraFactory registers an extra sampler. It is called from an init()
// and panics on a programming error (a cadence outside extraCadenceOK, a nil
// factory, a kind registered twice), because a bad extra must stop the build's
// tests, not be silently dropped in production.
func RegisterExtraFactory(tier ExtraTier, new func() Sampler) {
	if new == nil {
		panic("bbsql: nil extra factory")
	}
	probe := new()
	if probe == nil {
		panic("bbsql: extra factory returned nil")
	}
	if !extraCadenceOK[probe.Interval()] {
		panic("bbsql: extra " + probe.Kind() + " has a cadence outside the allowed set")
	}
	if tier != TierEverything && tier != TierDeep && tier != TierNames {
		panic("bbsql: extra " + probe.Kind() + " has no tier")
	}
	extraMu.Lock()
	defer extraMu.Unlock()
	for _, e := range extraRegistry {
		if e.kind == probe.Kind() {
			panic("bbsql: extra kind registered twice: " + probe.Kind())
		}
	}
	extraRegistry = append(extraRegistry, extraEntry{kind: probe.Kind(), tier: tier, new: new})
}

// registerTextFactory registers the query-text sampler (TierText). Same startup
// checks as RegisterExtraFactory; it is the ONLY way to register a TierText kind.
func registerTextFactory(newText func(maxChars int) Sampler) {
	if newText == nil {
		panic("bbsql: nil text factory")
	}
	probe := newText(0)
	if probe == nil || !extraCadenceOK[probe.Interval()] {
		panic("bbsql: text extra has no sampler or a cadence outside the allowed set")
	}
	extraMu.Lock()
	defer extraMu.Unlock()
	for _, e := range extraRegistry {
		if e.kind == probe.Kind() {
			panic("bbsql: extra kind registered twice: " + probe.Kind())
		}
	}
	extraRegistry = append(extraRegistry, extraEntry{kind: probe.Kind(), tier: TierText, newText: newText})
}

// topRowRe finds the TOP n an extra statement carries.
var topRowRe = regexp.MustCompile(`(?i)\bTOP ([0-9]+)\b`)

// registerExtraStatement adds one extra statement to the send policy. It lints
// the text, checks the C6 contract (TOP == rowCap+1, or a single-row statement
// with no TOP and no GROUP BY), approves the single FROM source it reads, and
// panics on any violation or duplicate. Called from an init().
func registerExtraStatement(id, text string, rowCap int, source string) {
	registerExtraStatementFrags(id, text, rowCap, source, nil)
}

// registerExtraStatementFrags is registerExtraStatement with the lint carve-out
// of lintStatementFrags; only the text statement (extras_qtext.go), the plan
// fingerprint of bb:qhash (extras_qhash.go) and bb:qobject (extras_qobject.go) pass frags.
func registerExtraStatementFrags(id, text string, rowCap int, source string, frags []string) {
	if !strings.HasPrefix(id, "bb:") {
		panic("bbsql: extra statement id must start with bb: " + id)
	}
	if _, dup := statements[id]; dup {
		panic("bbsql: duplicate statement id " + id)
	}
	for _, other := range statements {
		if other == text {
			panic("bbsql: duplicate statement text for " + id)
		}
	}
	if rowCap < 1 {
		panic("bbsql: extra statement " + id + " has no row cap")
	}
	if m := topRowRe.FindStringSubmatch(text); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil || n != rowCap+1 {
			panic(fmt.Sprintf("bbsql: extra statement %s: TOP must be the row cap plus one (%d)", id, rowCap+1))
		}
	} else if rowCap != CapSingleRow || strings.Contains(text, "GROUP BY") {
		panic("bbsql: extra statement " + id + " has no TOP n but is not a single-row statement")
	}
	if source == "" {
		panic("bbsql: extra statement " + id + " names no source")
	}
	lintApprovedFrom[source] = true
	extraSources[source] = true
	extraLintFrags[id] = frags
	if err := lintStatementFrags(id, text, frags); err != nil {
		panic("bbsql: extra statement " + id + " fails the C2 grammar: " + err.Error())
	}
	statements[id] = text
	extraStatements[id] = text
	extraCaps[text] = rowCap
}

// registerPinnedStatement adds the one reviewed statement that is not a SELECT, which therefore has no TOP and no FROM source. The
// row cap is applied by the reader. lintStatement refuses any id but the pinned one with any text but the pinned one.
func registerPinnedStatement(id, text string, rowCap int) {
	if _, dup := statements[id]; dup || rowCap < 1 {
		panic("bbsql: bad pinned statement " + id)
	}
	if id != lintTraceFlagsID {
		panic("bbsql: no pinned statement is reviewed for " + id)
	}
	if err := lintStatement(id, text); err != nil {
		panic("bbsql: pinned statement " + id + " fails the C2 grammar: " + err.Error())
	}
	statements[id] = text
	extraStatements[id] = text
	extraCaps[text] = rowCap
}

// registerExtraColumns maps result columns to JSON keys for the extras. The
// same column may be mapped again only to the same key, and never differently
// from the Standard table.
func registerExtraColumns(m map[string]string) {
	for col, key := range m {
		if k, ok := columnKeys[col]; ok && k != key {
			panic("bbsql: extra column " + col + " conflicts with the standard mapping")
		}
		if k, ok := extraColumnKeys[col]; ok && k != key {
			panic("bbsql: extra column " + col + " is mapped two ways")
		}
		extraColumnKeys[col] = key
	}
}

// registerExtraRowSpec pins the column contract of an extra's output struct.
func registerExtraRowSpec(typ reflect.Type, spec rowSpec) {
	if _, dup := rowSpecs[typ]; dup {
		panic("bbsql: duplicate row spec for " + typ.String())
	}
	rowSpecs[typ] = spec
}

// ExtraKinds lists every selectable extra kind, sorted. The text and object-name
// samplers are not selectable and are not listed.
func ExtraKinds() []string {
	extraMu.Lock()
	defer extraMu.Unlock()
	out := make([]string, 0, len(extraRegistry))
	for _, e := range extraRegistry {
		if e.tier == TierText || e.tier == TierNames {
			continue // never selectable by kind: only the owner's own flag builds it
		}
		out = append(out, e.kind)
	}
	sort.Strings(out)
	return out
}

// ExtrasForProfile maps a profile name to the extra kinds it turns on. An
// unknown profile turns on nothing (fail closed to Standard).
func ExtrasForProfile(profile string) []string {
	var upTo ExtraTier
	switch profile {
	case ProfileEverything:
		upTo = TierEverything
	case ProfileDeep:
		upTo = TierDeep
	default:
		return nil
	}
	extraMu.Lock()
	defer extraMu.Unlock()
	var out []string
	for _, e := range extraRegistry {
		if e.tier <= upTo {
			out = append(out, e.kind)
		}
	}
	sort.Strings(out)
	return out
}

// Extras returns FRESH sampler instances for the requested kinds, sorted by
// kind. Unknown kinds and kinds that collide with a Standard kind are ignored,
// so a config typo or a stale list can never change what is sent.
func Extras(kinds []string) []Sampler {
	return ExtrasWithText(kinds, 0)
}

// ExtrasWithText is Extras plus the query-text unlock. A TierText kind is built
// ONLY when textMaxChars > 0 (the owner chose query text and a size cap); with
// 0 it is skipped even if the kind is listed, so a config typo or a stale list
// can never send a text statement.
func ExtrasWithText(kinds []string, textMaxChars int) []Sampler {
	return extrasUnlocked(kinds, textMaxChars, false)
}

// extrasUnlocked is ExtrasWithText plus the object-name unlock, with the same rule: without it a TierNames kind is skipped even if listed.
func extrasUnlocked(kinds []string, textMaxChars int, objectNames bool) []Sampler {
	if len(kinds) == 0 {
		return nil
	}
	want := make(map[string]bool, len(kinds))
	for _, k := range kinds {
		want[k] = true
	}
	registryMu.Lock()
	for _, e := range registry {
		delete(want, e.kind)
	}
	registryMu.Unlock()
	extraMu.Lock()
	entries := make([]extraEntry, 0, len(want))
	for _, e := range extraRegistry {
		if want[e.kind] {
			if (e.tier == TierText && textMaxChars <= 0) || (e.tier == TierNames && !objectNames) {
				continue
			}
			entries = append(entries, e)
		}
	}
	extraMu.Unlock()
	out := make([]Sampler, 0, len(entries))
	for _, e := range entries {
		if e.tier == TierText {
			out = append(out, e.newText(textMaxChars))
			continue
		}
		out = append(out, e.new())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind() < out[j].Kind() })
	return out
}

// extraRun is the health of ONE extra. It is deliberately not part of State.
type extraRun struct {
	// epoch advances on every miss or failure of this extra; the sampler sees
	// Runner.gen + epoch, so its delta never spans an unobserved interval.
	epoch uint64
	fails int
	// skipUntil is the back-off after a failure.
	skipUntil time.Time
	// off latches for the rest of the process (permission denied, or too many
	// consecutive failures).
	off bool
	// denied is why it is off: the login may not read it. unsupported is the last answer of a server that lacks what it reads.
	// Both are only for the state file (checkstate.go).
	denied, unsupported bool
	// clamps counts consecutive timeouts that happened under a clamped budget.
	clamps int
}

// extraCheckpoint lets a sampler whose cursor advances on Decode (bb:deadlocks)
// put it back when the decoded sample could not be written, so the events are
// read again instead of being lost.
type extraCheckpoint interface {
	checkpoint() func()
}

func (r *Runner) extraState(kind string) *extraRun {
	if r.extraRuns == nil {
		r.extraRuns = make(map[string]*extraRun)
	}
	run, ok := r.extraRuns[kind]
	if !ok {
		run = &extraRun{}
		r.extraRuns[kind] = run
	}
	return run
}

// ExtrasOff reports the extra kinds switched off for this process, sorted. It
// is a diagnostics seam: it carries kinds only, never an error text.
func (r *Runner) ExtrasOff() []string {
	var out []string
	for kind, run := range r.extraRuns {
		if run.off {
			out = append(out, kind)
		}
	}
	sort.Strings(out)
	return out
}

// dueExtras lists the extras due now, least recently run first so a slow tick
// never starves the tail of the list.
func (r *Runner) dueExtras(now time.Time) []Sampler {
	var due []Sampler
	for _, s := range r.extras {
		run := r.extraState(s.Kind())
		if run.off {
			continue
		}
		if run.skipUntil.After(now) && run.skipUntil.Sub(now) <= extraBackoffMax {
			continue
		}
		if !r.due(s, now) {
			continue
		}
		due = append(due, s)
	}
	sort.SliceStable(due, func(i, j int) bool {
		a, aok := r.lastRun[due[i].Kind()]
		b, bok := r.lastRun[due[j].Kind()]
		if aok != bok {
			return !aok // never run first
		}
		if !a.Equal(b) {
			return a.Before(b)
		}
		return due[i].Kind() < due[j].Kind()
	})
	return due
}

// buildExtras makes the extra samplers the first time they are needed.
func (r *Runner) buildExtras() {
	if r.extrasReady {
		return
	}
	wanted := r.EnabledExtras
	if r.QueryTextMaxChars > 0 {
		// The owner chose query text (deep profile only, decided by the host
		// config): this is the one place the text sampler is requested.
		wanted = append(append([]string(nil), wanted...), qtextKind)
	}
	if r.ObjectNames {
		wanted = append(append([]string(nil), wanted...), qobjectKind)
	}
	r.extras = extrasUnlocked(wanted, r.QueryTextMaxChars, r.ObjectNames)
	r.extrasReady = true
}

// tickExtras runs the extras that are due, after the Standard samples and
// inside the same tick budget. It returns an error only for an instance-level
// failure (already routed through fail) or a filesystem write failure.
func (r *Runner) tickExtras(ctx, parent context.Context, now time.Time) error {
	r.buildExtras()
	if len(r.extras) == 0 {
		return nil
	}
	due := r.dueExtras(now)
	for i, s := range due {
		kind := s.Kind()
		run := r.extraState(kind)
		limit := itemLimit(s.Interval())
		timeout := remaining(ctx, limit)
		if timeout <= 0 {
			// The tick budget is spent: these extras miss a scheduled
			// observation. No strike, they stay due for the next tick.
			for _, rest := range due[i:] {
				r.extraState(rest.Kind()).epoch++
			}
			break
		}
		clamped := timeout < limit
		if g, ok := s.(Gate); ok {
			open, err := r.gateIsOpen(ctx, g, timeout)
			if err != nil {
				if herr := r.extraFailed(parent, s, run, now, err, clamped); herr != nil {
					return herr
				}
				continue
			}
			if !open {
				r.lastRun[kind] = now
				run.epoch++
				continue
			}
		}
		text, ok := Statement(s.ID())
		if !ok {
			run.off = true
			r.logf("extra %s: %s", kind, "not-allowed")
			continue
		}
		qctx := ctx
		if isTextStatement(text) {
			// Second guard behind the construction gate: a text statement is sent
			// only while the unlock is on, and only with the unlock in the context.
			if r.QueryTextMaxChars <= 0 {
				run.off = true
				r.logf("extra %s: %s", kind, "not-allowed")
				continue
			}
			qctx = withTextUnlock(ctx)
		}
		rows, err := Query(qctx, r.q, text, timeout)
		if err != nil {
			if r.stepsDown(parent, s, run, err) {
				continue // still due: the next tick asks the simpler statement
			}
			if herr := r.extraFailed(parent, s, run, now, err, clamped); herr != nil {
				return herr
			}
			continue
		}
		if obs, ok := s.(ObservingSampler); ok {
			obs.Observe(Observation{Time: r.now(), Epoch: r.gen + run.epoch})
		}
		var restore func()
		if cp, ok := s.(extraCheckpoint); ok {
			restore = cp.checkpoint()
		}
		payload, truncated, err := s.Decode(rows)
		if err != nil {
			if herr := r.extraFailed(parent, s, run, now, err, false); herr != nil {
				return herr
			}
			continue
		}
		path := SamplePath(r.Dir, now)
		if kind == qtextKind {
			path = TextSamplePath(r.Dir, now) // statement text never shares a file with the numbers the read key can fetch
		}
		if err := r.appendSample(path, SampleDocs(now, kind, truncated, payload)...); err != nil {
			if restore != nil {
				restore()
			}
			r.fsWriteFailures++
			r.logf("tick: %s", CodeWriteFailed)
			return err
		}
		run.fails = 0
		run.clamps = 0
		run.unsupported = false
		r.lastRun[kind] = now
		readingOver(s)
	}
	return nil
}

// steppingSampler is an extra with a list of statements, fullest first (BL-1590). stepDown moves to the next simpler one and says
// false when there is none; lasting means the server cannot answer the fuller ones until the service restarts. readingOver ends one
// reading: the next begins at the fullest statement the server has not refused.
type steppingSampler interface {
	stepDown(lasting bool) bool
	readingOver()
}

// statementSteps is what a stepping extra embeds.
type statementSteps struct {
	ids         []string
	step, floor int // the statement of now, and the fullest one not refused
}

func (s *statementSteps) ID() string   { return s.ids[s.step] }
func (s *statementSteps) readingOver() { s.step = s.floor }
func (s *statementSteps) stepDown(lasting bool) bool {
	if s.step+1 >= len(s.ids) {
		return false
	}
	s.step++
	if lasting {
		s.floor = s.step
	}
	return true
}

// stepsDown moves a stepping extra to its simpler statement after a failure that belongs to the statement, so a figure added to a
// statement can never cost the figures it already had. A refused view or a missing column lasts until the service restarts. A
// statement that timed out or failed otherwise is given up for this reading only: the full one is asked once at the next.
func (r *Runner) stepsDown(parent context.Context, s Sampler, run *extraRun, err error) bool {
	st, ok := s.(steppingSampler)
	if !ok || parent.Err() != nil || IsCeilingFailure(err) {
		return false
	}
	code, lasting, until := Classify(err).Code, false, "for this reading"
	switch code {
	case CodeNotSupported, CodePermission:
		lasting, until = true, "from now on"
	case CodeTimeout, CodeQuery:
	default:
		return false
	}
	if !st.stepDown(lasting) {
		return false
	}
	run.epoch++
	run.skipUntil = time.Time{}
	r.logf("extra %s: %s, reading less %s", s.Kind(), code, until)
	return true
}

// readingOver tells a stepping extra that its reading ended, with an answer or without one.
func readingOver(s Sampler) {
	if st, ok := s.(steppingSampler); ok {
		st.readingOver()
	}
}

// extraFailed routes one extra's failure. Only a failure that is
// provably instance-wide (the C8 ceiling, a login or rights error) goes through
// the Standard fail path. Network, TLS and database codes are matched partly on
// error text, so one extra's odd message must not count against the Standard
// samples: those stay with the extra, and a really dead connection surfaces on
// the next Standard query.
func (r *Runner) extraFailed(parent context.Context, s Sampler, run *extraRun, now time.Time, err error, clamped bool) error {
	e := Classify(err)
	run.epoch++ // the next observation of this extra must rebaseline
	readingOver(s)
	if parent.Err() != nil {
		return e // a service stop is nobody's fault
	}
	if IsCeilingFailure(err) {
		return r.fail(err)
	}
	switch e.Code {
	case CodeLoginFailed, CodeTooManyRights:
		return r.fail(err)
	case CodeNotSupported:
		// An older SQL Server lacks a column the statement needs. Nothing is
		// wrong with the instance, so no strike and no latch: the extra stays on
		// its own cadence, records nothing (never a false zero) and is asked
		// again after its interval.
		r.lastRun[s.Kind()] = now
		run.fails, run.clamps = 0, 0
		run.unsupported = true
		run.skipUntil = time.Time{}
		r.logf("extra %s: %s", s.Kind(), e.Message)
		return nil
	case CodePermission:
		run.off, run.denied = true, true
		r.logf("extra %s: %s", s.Kind(), e.Code)
		return nil
	case CodeTimeout:
		if clamped {
			// Ran short of tick budget: forgiven a few times in a row, and it
			// keeps its own cadence so it is not re-sent every tick.
			r.lastRun[s.Kind()] = now
			run.clamps++
			if run.clamps < extraMaxClamps {
				return nil
			}
			run.clamps = 0
		}
	}
	run.fails++
	r.lastRun[s.Kind()] = now
	if run.fails >= extraMaxFailures {
		run.off = true
		r.logf("extra %s: off after %d failures", s.Kind(), run.fails)
		return nil
	}
	back := extraBackoffBase << uint(min(run.fails, 8))
	run.skipUntil = now.Add(min(back, extraBackoffMax))
	r.logf("extra %s: %s", s.Kind(), e.Code)
	return nil
}
