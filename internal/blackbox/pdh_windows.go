//go:build windows

package blackbox

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Reuses the lazy pdh.dll procs, pdhFmtDouble/pdhFmtNoCap100 and
// pdhFmtCounterValue declared in extras_windows.go (same package); only the
// wildcard/localization procs are new.
var (
	procPdhExpandWildCard = pdh.NewProc("PdhExpandWildCardPathW")
	procPdhRemoveCounter  = pdh.NewProc("PdhRemoveCounter")
	procPdhAddCounter     = pdh.NewProc("PdhAddCounterW")
	procPdhGetCounterInfo = pdh.NewProc("PdhGetCounterInfoW")
)

const pdhMoreData = 0x800007D2 // PDH_MORE_DATA: size call, buffer needed

// Bounds for provider-driven work (W2-04). A large supported host runs
// hundreds of processes; proc10+procio together add ~11 counters per process,
// so 500 processes mean ~5500 counters. The ceilings leave generous headroom
// for such a host while keeping one source's native state far inside the
// 50 MiB footprint budget, and they reject a broken or hostile provider
// BEFORE allocating or adding handles.
const (
	// pdhMaxExpandChars caps one expansion buffer in UTF-16 code units
	// (512Ki chars = 1 MiB). A Process instance path is ~60 chars, so this
	// covers ~8000 instances per pattern, an order of magnitude above real
	// hosts.
	pdhMaxExpandChars = 512 * 1024
	// pdhExpandTries is how many times one expansion is asked when the instance list grows between the size call and the fill
	// call (PDH_MORE_DATA from the fill).
	pdhExpandTries = 3
	// pdhMaxInstancesPerPattern caps the handles retained from one pattern.
	// 4096 covers thousands of processes with margin.
	pdhMaxInstancesPerPattern = 4096
	// pdhMaxCountersPerSource caps the whole query (direct + expanded).
	// 8192 covers ~700 processes x 11 counters with margin.
	pdhMaxCountersPerSource = 8192
	// pdhMaxCounterInfoBytes caps the PdhGetCounterInfoW buffer; a counter
	// info with its full path is a few KiB at most.
	pdhMaxCounterInfoBytes = 64 * 1024
)

// Fixed over-bound errors: callers report unavailability, never partial data.
var (
	errPDHExpandTooLarge      = errors.New("PDH wildcard expansion buffer exceeds the size limit")
	errPDHTooManyInstances    = errors.New("PDH wildcard expansion exceeds the instance limit")
	errPDHTooManyCounters     = errors.New("PDH source exceeds the counter limit")
	errPDHNoCounters          = errors.New("PDH source has none of the requested counters")
	errPDHCounterInfoTooLarge = errors.New("PDH counter info exceeds the size limit")
)

// Native-call seams. Every default wires the real pdh.dll proc; tests replace
// them with fakes to observe format flags, provider sizes and call order
// without a live provider. Production code never reassigns them.
var (
	pdhFormatCall = func(handle, format uintptr, out *pdhFmtCounterValue) uintptr {
		r, _, _ := procPdhGetFormattedCtrValue.Call(handle, format, 0, uintptr(unsafe.Pointer(out)))
		return r
	}
	pdhCollectCall = func(query uintptr) uintptr {
		r, _, _ := procPdhCollectQueryData.Call(query)
		return r
	}
	pdhRemoveCall = func(handle uintptr) {
		procPdhRemoveCounter.Call(handle)
	}
	pdhAddEnglishCall = func(query uintptr, path string) (uintptr, error) {
		cp, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return 0, err
		}
		var h uintptr
		if r, _, _ := procPdhAddEnglishCounter.Call(query, uintptr(unsafe.Pointer(cp)), 0, uintptr(unsafe.Pointer(&h))); r != 0 {
			return 0, &pdhStatusErr{call: "PdhAddEnglishCounter", path: path, code: uint32(r)}
		}
		return h, nil
	}
	pdhAddCounterCall = func(query uintptr, path string) (uintptr, error) {
		cp, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return 0, err
		}
		var h uintptr
		if r, _, _ := procPdhAddCounter.Call(query, uintptr(unsafe.Pointer(cp)), 0, uintptr(unsafe.Pointer(&h))); r != 0 {
			return 0, &pdhStatusErr{call: "PdhAddCounter", path: path, code: uint32(r)}
		}
		return h, nil
	}
	// pdhGetInfoCall is one PdhGetCounterInfoW invocation; buf == nil is the
	// size-discovery call. Explain text is not retrieved (FALSE).
	pdhGetInfoCall = func(handle uintptr, buf *byte, size *uint32) uintptr {
		r, _, _ := procPdhGetCounterInfo.Call(handle, 0, uintptr(unsafe.Pointer(size)), uintptr(unsafe.Pointer(buf)))
		return r
	}
	// pdhExpandCall is one PdhExpandWildCardPathW invocation; buf == nil is
	// the size-discovery call.
	pdhExpandCall = func(pattern *uint16, buf *uint16, size *uint32) uintptr {
		r, _, _ := procPdhExpandWildCard.Call(0, uintptr(unsafe.Pointer(pattern)), uintptr(unsafe.Pointer(buf)), uintptr(unsafe.Pointer(size)), 0)
		return r
	}
)

// pdhCounterPathElements mirrors PDH_COUNTER_PATH_ELEMENTS_W; it exists only
// to size the union inside pdhCounterInfo. Go's natural alignment reproduces
// the C layout on both 386 and amd64.
type pdhCounterPathElements struct {
	szMachineName    uintptr
	szObjectName     uintptr
	szInstanceName   uintptr
	szParentInstance uintptr
	dwInstanceIndex  uint32
	szCounterName    uintptr
}

// pdhDataItemPathElements mirrors PDH_DATA_ITEM_PATH_ELEMENTS_W (the other
// union member; larger than CounterPath on 386, smaller on amd64).
type pdhDataItemPathElements struct {
	szMachineName  uintptr
	objectGUID     [16]byte
	dwItemID       uint32
	szInstanceName uintptr
}

const pdhCounterInfoUnionSize = max(unsafe.Sizeof(pdhCounterPathElements{}), unsafe.Sizeof(pdhDataItemPathElements{}))

// pdhCounterInfo mirrors PDH_COUNTER_INFO_W (pdh.h, SDK 10.0.22621): six
// DWORDs, two DWORD_PTRs, szFullPath, the path-elements union (opaque here,
// sized to its largest member so every offset holds on 386 and amd64),
// szExplainText and the trailing DataBuffer[1]. Only szFullPath is read.
type pdhCounterInfo struct {
	dwLength        uint32
	dwType          uint32
	cVersion        uint32
	cStatus         uint32
	lScale          int32
	lDefaultScale   int32
	dwUserData      uintptr
	dwQueryUserData uintptr
	szFullPath      uintptr
	union           [pdhCounterInfoUnionSize]byte
	szExplainText   uintptr
	dataBuffer      uint32
}

// pdhCounter is one added counter; wildcard marks entries RefreshInstances
// re-expands when the process set changes — never per tick (BL-122). path is
// always the ENGLISH logical identity, even when the native handle was added
// from a localized path (W2-03): groups parse English prefixes and engine
// specs key on English paths.
type pdhCounter struct {
	path     string
	handle   uintptr
	wildcard bool
}

// PDHSource implements CounterSource over PDH: one query handle reused for the
// source lifetime, English counters added once. No goroutines, no tickers, no
// process attach — PDH only reads counters.
type PDHSource struct {
	query     uintptr
	counters  []pdhCounter
	wildcards []string // original patterns, kept for RefreshInstances
	closed    bool
	// emptyOK: a wildcard with no instance is a normal state, not a failure
	// (tolerant-wild opens only); RefreshInstances then treats it as zero instances.
	emptyOK bool

	// Scope (NewPDHSourceScoped): identity counters stay machine-wide, every other
	// wildcard counter exists only for the instances in inScope. cache keeps every
	// expanded English path -> localized path of the last expansion, so changing
	// the scope adds handles without expanding the wildcards again.
	scoped  map[string]bool // identity counter names; nil: not scoped
	scopeOn bool
	inScope map[string]bool
	cache   map[string]string

	// optional holds the wildcard patterns that may fail, for any reason, without
	// failing the source (NewPDHSourceTolerantOptional). nil: none.
	optional map[string]bool
}

var _ CounterSource = (*PDHSource)(nil)

// isWildcard reports whether a path needs instance expansion ("*" or "(*)").
func isWildcard(path string) bool { return strings.Contains(path, "*") }

// NewPDHSource opens one query, adds every path (wildcards expanded once via
// the documented localization procedure) and primes with a single collect.
// Any open/add failure closes the query.
func NewPDHSource(paths []string) (*PDHSource, error) {
	return newPDHSource(paths, pdhStrict)
}

// pdhOpenMode says how forgiving an open is about counters this host lacks.
type pdhOpenMode int

const (
	pdhStrict         pdhOpenMode = iota // any add or expand failure fails the source
	pdhTolerantPlain                     // a missing plain counter is left out
	pdhTolerantAbsent                    // also a wildcard whose whole object is missing, or has no instance yet
)

// NewPDHSourceTolerant is NewPDHSource for groups made of independent machine
// counters: a plain (non-wildcard) path that this Windows does not have is left
// out instead of failing the whole source, so one missing counter on an older
// or trimmed system never removes the others. A wildcard that cannot expand
// still fails, and so does a source with no counter at all.
func NewPDHSourceTolerant(paths []string) (*PDHSource, error) {
	return newPDHSource(paths, pdhTolerantPlain)
}

// NewPDHSourceTolerantWild is NewPDHSourceTolerant that also leaves out a
// wildcard path whose object or counter this Windows does not have (PDH status
// "no such object" or "no such counter"), so one missing counter object never
// removes the objects that do exist (for example .NET CLR Exceptions missing
// while .NET CLR Memory is there). A wildcard that fails for any other reason
// (a real PDH failure, an over-size expansion) still fails the source, so a real
// defect stays visible. A wildcard whose object exists but has no instance yet
// is NOT a failure here: the fixed counters of the same source stay readable,
// the wildcard is remembered and RefreshInstances adds the instances when they
// appear (an empty wildcard also never fails a later refresh). Strict and
// plain-tolerant sources keep failing on it.
func NewPDHSourceTolerantWild(paths []string) (*PDHSource, error) {
	return newPDHSource(paths, pdhTolerantAbsent)
}

// NewPDHSourceTolerantOptional is NewPDHSourceTolerant plus optional wildcards:
// a pattern in optional that cannot be expanded or added, for ANY reason (a
// missing or damaged counter object, no instance, an over-size expansion, a
// failed add), is left out instead of failing the source. Its counters are
// then simply absent (never 0), and the counters the group already had stay
// readable: an extra per-instance detail never costs a group its core readings
// (review R-11, diskCpu's per-processor maxima). The optional patterns go on
// the same query (no new query), after every plain path, and an expanded
// instance whose English path the source already holds, and the _Total
// instance, are skipped, so no counter is read twice. RefreshInstances
// tries them again; one that fails then leaves with its counters and the
// refresh goes on. A source left with no counter at all still fails.
func NewPDHSourceTolerantOptional(paths, optional []string) (*PDHSource, error) {
	all := make([]string, 0, len(paths)+len(optional))
	all = append(all, paths...)
	all = append(all, optional...)
	return newPDHSourceScope(all, pdhTolerantPlain, nil, optional)
}

// NewPDHSourceScoped is NewPDHSource for the per-process groups: the identity
// counters (for example ID Process, Elapsed Time) are added for every instance,
// every other wildcard counter only for the instances later named by
// SetMetricInstances (none at first). PDH then formats the metric counters of
// the chosen processes only, not of every process on the host.
func NewPDHSourceScoped(paths []string, identity []string) (*PDHSource, error) {
	return newPDHSourceScope(paths, pdhStrict, identity, nil)
}

func newPDHSource(paths []string, mode pdhOpenMode) (*PDHSource, error) {
	return newPDHSourceScope(paths, mode, nil, nil)
}

// pdhCounterOf returns the instance and counter name of a one-instance path.
func pdhCounterOf(path string) (inst, counter string, ok bool) {
	inst, ok = pdhInstanceSection(path)
	if !ok {
		return "", "", false
	}
	i := strings.IndexByte(path, '(')
	end := strings.Index(path[i+1:], `)\`)
	return inst, path[i+1+end+2:], true
}

// wanted reports whether a wildcard counter gets a handle under the current scope.
func (p *PDHSource) wanted(english string) bool {
	if !p.scopeOn {
		return true
	}
	inst, counter, ok := pdhCounterOf(english)
	return !ok || p.scoped[counter] || p.inScope[inst]
}

// Scoped reports whether the source reads metric counters for chosen instances only.
func (p *PDHSource) Scoped() bool { return p.scopeOn }

// SetScoped turns the scope on (no metric instance) or off (every instance, as
// an ordinary source). It only flips the rule; RefreshInstances applies it.
func (p *PDHSource) SetScoped(on bool) {
	if p.scoped == nil {
		return
	}
	p.scopeOn = on
	p.inScope = map[string]bool{}
}

// SetMetricInstances makes the metric counters exist for exactly these instances
// (handles of instances that stay are kept, so their PDH baseline stays). It uses
// the last expansion, so no wildcard is expanded again; an instance missing from
// it is an error (the caller falls back to the all-instance read). It reports
// whether any handle was added or removed; new handles are primed with one collect.
func (p *PDHSource) SetMetricInstances(set map[string]bool) (bool, error) {
	if p.closed {
		return false, errors.New("PDH query closed")
	}
	if !p.scopeOn {
		return false, errors.New("PDH source is not scoped")
	}
	p.inScope = make(map[string]bool, len(set))
	for k := range set {
		p.inScope[k] = true
	}
	kept := make([]pdhCounter, 0, len(p.counters))
	present := make(map[string]bool, len(p.counters))
	changed := false
	for _, c := range p.counters {
		if c.wildcard && !p.wanted(c.path) {
			pdhRemoveCall(c.handle)
			changed = true
			continue
		}
		kept = append(kept, c)
		present[c.path] = true
	}
	p.counters = kept
	var add []string
	for ep := range p.cache {
		if p.wanted(ep) && !present[ep] {
			add = append(add, ep)
		}
	}
	sort.Strings(add)
	if err := p.roomFor(len(add)); err != nil {
		return changed, err
	}
	for _, ep := range add {
		if err := p.addLocalized(p.cache[ep], ep); err != nil {
			return true, err
		}
		changed = true
	}
	if changed {
		pdhCollectCall(p.query) // prime only the newly added counters
	}
	return changed, nil
}

func newPDHSourceScope(paths []string, mode pdhOpenMode, identity, optional []string) (*PDHSource, error) {
	tolerant := mode != pdhStrict
	p := &PDHSource{emptyOK: mode == pdhTolerantAbsent}
	if len(optional) > 0 {
		p.optional = make(map[string]bool, len(optional))
		for _, o := range optional {
			p.optional[o] = true
		}
	}
	if identity != nil {
		p.scoped = make(map[string]bool, len(identity))
		for _, c := range identity {
			p.scoped[c] = true
		}
		p.scopeOn = true
		p.inScope = map[string]bool{}
		p.cache = map[string]string{}
	}
	if err := pdh.Load(); err != nil {
		return nil, err
	}
	if r, _, _ := procPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&p.query))); r != 0 {
		return nil, fmt.Errorf("PdhOpenQuery: 0x%x", r)
	}
	// Tolerant sources count the plain adds that failed, so an all-absent result
	// can be told apart from a mixed or real failure (see errPDHAbsent).
	var addFailed, addAbsent, addMissing int
	for _, path := range paths {
		if !isWildcard(path) {
			if err := p.roomFor(1); err != nil {
				p.Close()
				return nil, err
			}
			if err := p.addCounter(path, false); err != nil {
				if tolerant {
					addFailed++
					if errors.Is(err, errPDHAbsent) {
						addAbsent++
					}
					if errors.Is(err, errPDHMissing) {
						addMissing++
					}
					continue
				}
				p.Close()
				return nil, err
			}
			continue
		}
		if p.optional[path] {
			p.wildcards = append(p.wildcards, path) // a refresh tries it again
			p.addOptional(path)
			continue
		}
		expanded, err := p.expandLocalized(path)
		if err != nil {
			if mode == pdhTolerantAbsent && errors.Is(err, errPDHMissing) {
				// Not remembered in p.wildcards: a refresh must not retry an
				// object this host does not have.
				addFailed++
				addAbsent++
				addMissing++
				continue
			}
			if p.emptyOK && errors.Is(err, errPDHNoInstances) {
				// The object exists but has no instance yet: keep the pattern for a
				// refresh, keep the fixed counters. Counted as a failure that is not
				// absent, so an all-empty source is never reported as "missing".
				p.wildcards = append(p.wildcards, path)
				addFailed++
				continue
			}
			p.Close()
			return nil, err
		}
		p.wildcards = append(p.wildcards, path)
		if p.scoped != nil {
			keep := expanded[:0:0]
			for _, e := range expanded {
				p.cache[e.english] = e.localized
				if p.wanted(e.english) {
					keep = append(keep, e)
				}
			}
			expanded = keep
		}
		if err := p.roomFor(len(expanded)); err != nil {
			p.Close()
			return nil, err
		}
		for _, e := range expanded {
			if err := p.addLocalized(e.localized, e.english); err != nil {
				p.Close()
				return nil, err
			}
		}
	}
	if tolerant && len(p.counters) == 0 {
		p.Close()
		if addFailed > 0 && addAbsent == addFailed {
			if addMissing == addFailed {
				return nil, fmt.Errorf("%w: %w: %w", errPDHNoCounters, errPDHAbsent, errPDHMissing)
			}
			return nil, fmt.Errorf("%w: %w", errPDHNoCounters, errPDHAbsent)
		}
		return nil, errPDHNoCounters
	}
	pdhCollectCall(p.query) // one priming collect
	return p, nil
}

// addOptional adds one optional wildcard's instances. Any failure leaves the
// pattern out: the handles it already added are removed again, so the source
// holds either all of its instances or none, and the error is dropped (the
// counters are absent, never 0). Instances the source already holds are skipped.
func (p *PDHSource) addOptional(pattern string) {
	expanded, err := p.expandLocalized(pattern)
	if err != nil {
		return
	}
	held := p.heldPaths()
	keep := expanded[:0:0]
	for _, e := range expanded {
		if !held[e.english] && !isTotalInstance(e.english) {
			keep = append(keep, e)
		}
	}
	if p.roomFor(len(keep)) != nil {
		return
	}
	start := len(p.counters)
	for _, e := range keep {
		if p.addLocalized(e.localized, e.english) != nil {
			for _, c := range p.counters[start:] {
				pdhRemoveCall(c.handle)
			}
			p.counters = p.counters[:start]
			return
		}
	}
}

// isTotalInstance reports whether an expanded path is the _Total aggregate. An
// optional pattern is per-instance detail: it never adds _Total (a group that
// wants the aggregate adds it as a plain path).
func isTotalInstance(path string) bool {
	inst, ok := pdhInstanceSection(path)
	return ok && inst == "_Total"
}

// heldPaths is the set of English paths the source holds now.
func (p *PDHSource) heldPaths() map[string]bool {
	held := make(map[string]bool, len(p.counters))
	for _, c := range p.counters {
		held[c.path] = true
	}
	return held
}

// roomFor enforces the per-source counter ceiling before handles are added.
func (p *PDHSource) roomFor(n int) error {
	if len(p.counters)+n > pdhMaxCountersPerSource {
		return errPDHTooManyCounters
	}
	return nil
}

// addCounter adds one concrete English counter to the existing query.
func (p *PDHSource) addCounter(path string, wildcard bool) error {
	h, err := pdhAddEnglishCall(p.query, path)
	if err != nil {
		return err
	}
	p.counters = append(p.counters, pdhCounter{path: path, handle: h, wildcard: wildcard})
	return nil
}

// addLocalized adds one expanded, already-localized path with PdhAddCounterW
// while retaining the English logical identity: Paths(), Collect() and the
// engine specs keep keying on English; only the native handle is localized.
func (p *PDHSource) addLocalized(localized, english string) error {
	h, err := pdhAddCounterCall(p.query, localized)
	if err != nil {
		return err
	}
	p.counters = append(p.counters, pdhCounter{path: english, handle: h, wildcard: true})
	return nil
}

// pdhExpanded pairs one expanded localized path with its English identity.
type pdhExpanded struct {
	english   string
	localized string
}

// expandLocalized implements the documented PdhAddEnglishCounterW wildcard
// procedure (W2-03): add the English wildcard, read its localized full path
// back with PdhGetCounterInfoW (szFullPath still contains the wildcard),
// expand THAT localized pattern, and pair every resulting localized path with
// its English identity. The temporary wildcard handle is removed again; only
// concrete instances are retained.
func (p *PDHSource) expandLocalized(pattern string) ([]pdhExpanded, error) {
	h, err := pdhAddEnglishCall(p.query, pattern)
	if err != nil {
		return nil, err
	}
	localizedPattern, err := pdhLocalizedPath(h)
	pdhRemoveCall(h) // temporary translation handle, never collected
	if err != nil {
		return nil, err
	}
	paths, err := expandWildCard(localizedPattern)
	if err != nil {
		return nil, err
	}
	out := make([]pdhExpanded, 0, len(paths))
	for _, lp := range paths {
		ep, ok := englishPathFor(pattern, lp)
		if !ok {
			return nil, fmt.Errorf("PDH wildcard %q: no English identity for %q", pattern, lp)
		}
		out = append(out, pdhExpanded{english: ep, localized: lp})
	}
	return out, nil
}

// pdhLocalizedPath reads the localized full counter path back from a counter
// handle using the two-call PdhGetCounterInfoW size pattern. The provider's
// size is bounded before allocation and the returned pointer is validated to
// lie inside the buffer (W2-04).
func pdhLocalizedPath(handle uintptr) (string, error) {
	var size uint32
	if r := pdhGetInfoCall(handle, nil, &size); r != pdhMoreData {
		return "", fmt.Errorf("PdhGetCounterInfo size: 0x%x", r)
	}
	if size == 0 {
		return "", errors.New("PdhGetCounterInfo: empty counter info")
	}
	if size > pdhMaxCounterInfoBytes {
		return "", errPDHCounterInfoTooLarge
	}
	buf := make([]byte, size)
	if r := pdhGetInfoCall(handle, &buf[0], &size); r != 0 {
		return "", fmt.Errorf("PdhGetCounterInfo: 0x%x", r)
	}
	if size < uint32(unsafe.Sizeof(pdhCounterInfo{})) {
		return "", errors.New("PdhGetCounterInfo: buffer smaller than PDH_COUNTER_INFO_W")
	}
	info := (*pdhCounterInfo)(unsafe.Pointer(&buf[0]))
	base := uintptr(unsafe.Pointer(&buf[0]))
	if info.szFullPath < base || info.szFullPath >= base+uintptr(len(buf)) || (info.szFullPath-base)%2 != 0 {
		return "", errors.New("PdhGetCounterInfo: full path outside buffer")
	}
	off := int(info.szFullPath - base)
	u := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[off])), (len(buf)-off)/2)
	n := 0
	for n < len(u) && u[n] != 0 {
		n++
	}
	if n == len(u) {
		return "", errors.New("PdhGetCounterInfo: unterminated full path")
	}
	return windows.UTF16ToString(u[:n]), nil
}

// pdhInstanceSection extracts the instance text between the first '(' and the
// following ')\'. Splitting on ')\', not the first ')', tolerates parentheses
// inside instance names (same rule as parseProc10Path). PDH path structure is
// locale-invariant; only object and counter names are translated.
func pdhInstanceSection(path string) (string, bool) {
	open := strings.IndexByte(path, '(')
	if open < 0 {
		return "", false
	}
	rest := path[open+1:]
	end := strings.Index(rest, `)\`)
	if end < 0 {
		return "", false
	}
	return rest[:end], true
}

// englishPathFor rebuilds the English logical path for one localized expanded
// path: object and counter come from the original English pattern, the
// instance from the expansion. Instance names are data (process image names,
// disk numbers, pool names), not translated text, so the result is the same
// identifier an English expansion produces on an English host.
func englishPathFor(pattern, localized string) (string, bool) {
	inst, ok := pdhInstanceSection(localized)
	if !ok {
		return "", false
	}
	open := strings.IndexByte(pattern, '(')
	if open < 0 {
		return "", false
	}
	rest := pattern[open+1:]
	end := strings.Index(rest, `)\`)
	if end < 0 {
		return "", false
	}
	return pattern[:open+1] + inst + pattern[open+1+end:], true
}

// expandWildCard expands one (already localized) wildcard pattern into
// concrete instance paths. Both the provider-reported buffer size and the
// instance count are bounded BEFORE allocating/retaining (W2-04).
func expandWildCard(path string) ([]string, error) {
	cp, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	// The size call and the fill call each list the instances afresh, so an instance that appears between them (a process
	// that starts) makes the fill answer PDH_MORE_DATA. That is asked again from the size call a few times instead of
	// failing the whole expansion.
	var buf []uint16
	var n uint32
	for try := 1; ; try++ {
		n = 0
		r := pdhExpandCall(cp, nil, &n)
		if pdhNoInstanceStatus(uint32(r)) {
			return nil, fmt.Errorf("PdhExpandWildCardPath %q: no instances: %w", path, errPDHNoInstances)
		}
		if r != 0 && r != pdhMoreData {
			return nil, fmt.Errorf("PdhExpandWildCardPath %q: 0x%x", path, r)
		}
		if n == 0 {
			return nil, fmt.Errorf("PdhExpandWildCardPath %q: no instances: %w", path, errPDHNoInstances)
		}
		if n > pdhMaxExpandChars {
			return nil, errPDHExpandTooLarge
		}
		buf = make([]uint16, n)
		r = pdhExpandCall(cp, &buf[0], &n)
		if r == pdhMoreData && try < pdhExpandTries {
			continue // the list grew between the two calls
		}
		if r != 0 {
			return nil, fmt.Errorf("PdhExpandWildCardPath %q: 0x%x", path, r)
		}
		break
	}
	if int(n) > len(buf) {
		n = uint32(len(buf)) //nolint:gosec // len(buf) is at most pdhMaxExpandChars
	}
	var out []string // multi-string: NUL-separated paths, double NUL at the end
	for start, i := 0, 0; i < int(n); i++ {
		if buf[i] == 0 {
			if i > start {
				if len(out) >= pdhMaxInstancesPerPattern {
					return nil, errPDHTooManyInstances
				}
				out = append(out, windows.UTF16ToString(buf[start:i]))
			}
			start = i + 1
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("PdhExpandWildCardPath %q: no instances: %w", path, errPDHNoInstances)
	}
	return out, nil
}

// Collect takes one query sample and formats every counter. A failed counter
// yields OK=false (missing, never 0); it does not abort the whole collect.
// PDH_FMT_NOCAP100 is mandatory: without it PDH itself caps percentages at
// 100 and multi-core CPU is truncated before the uncapped engine sees it
// (W2-02).
func (p *PDHSource) Collect() ([]CounterReading, error) {
	if p.closed {
		return nil, errors.New("PDH query closed")
	}
	if r := pdhCollectCall(p.query); r != 0 {
		return nil, fmt.Errorf("PdhCollectQueryData: 0x%x", r)
	}
	out := make([]CounterReading, 0, len(p.counters))
	for _, c := range p.counters {
		var v pdhFmtCounterValue
		r := pdhFormatCall(c.handle, pdhFmtDouble|pdhFmtNoCap100, &v)
		out = append(out, readingFrom(c.path, v, r))
	}
	return out, nil
}

// readingFrom maps one formatted result; OK only when both the API call and
// the per-counter CStatus report success. NEW_DATA (1) is a success status, so
// it is accepted here exactly as the engine accepts it.
func readingFrom(path string, v pdhFmtCounterValue, apiStatus uintptr) CounterReading {
	if apiStatus != 0 {
		return CounterReading{Path: path, Status: uint32(apiStatus)}
	}
	return CounterReading{Path: path, Value: v.Double, Status: v.CStatus, OK: CounterStatusOK(v.CStatus)}
}

// RefreshInstances reconciles ONLY wildcard counters on the same query handle:
// an instance that is still present keeps its handle (and therefore its PDH
// baseline), a departed instance is removed, a new one is added. The resolver
// calls it when the process set changes, never every tick.
//
// Every pattern is expanded (via the localization procedure) before the query
// is touched, and the total-counter ceiling is checked before any removal, so
// a failed or over-cap expansion leaves the working counters intact instead
// of stripping the source down to its direct counters.
func (p *PDHSource) RefreshInstances() error {
	if p.closed {
		return errors.New("PDH query closed")
	}
	direct := 0
	directPath := make(map[string]bool)
	for _, c := range p.counters {
		if !c.wildcard {
			direct++
			directPath[c.path] = true
		}
	}
	desired := make(map[string]string) // English identity -> localized path
	var order []string
	var cache map[string]string
	if p.scoped != nil {
		cache = make(map[string]string)
	}
	for _, pattern := range p.wildcards {
		expanded, err := p.expandLocalized(pattern)
		if err != nil {
			if p.emptyOK && errors.Is(err, errPDHNoInstances) {
				continue // no instance right now: its counters leave, the refresh goes on
			}
			if p.optional[pattern] {
				continue // an optional pattern that fails now: its counters leave (absent, never 0), the refresh goes on
			}
			return err
		}
		for _, e := range expanded {
			if cache != nil {
				cache[e.english] = e.localized
			}
			if !p.wanted(e.english) {
				continue
			}
			if p.optional[pattern] && (directPath[e.english] || isTotalInstance(e.english)) {
				continue // already a plain counter of this source, or the _Total aggregate: never added by an optional pattern
			}
			if _, dup := desired[e.english]; !dup {
				desired[e.english] = e.localized
				order = append(order, e.english)
			}
		}
	}
	if cache != nil {
		p.cache = cache
	}
	if direct+len(order) > pdhMaxCountersPerSource {
		return errPDHTooManyCounters
	}

	kept := make([]pdhCounter, 0, len(p.counters))
	present := make(map[string]bool, len(p.counters))
	changed := false
	for _, c := range p.counters {
		if !c.wildcard {
			kept = append(kept, c) // direct counters keep their handles
			continue
		}
		if _, ok := desired[c.path]; ok {
			kept = append(kept, c)
			present[c.path] = true
			continue
		}
		pdhRemoveCall(c.handle)
		changed = true
	}
	p.counters = kept
	for _, ep := range order {
		if present[ep] {
			continue
		}
		if err := p.addLocalized(desired[ep], ep); err != nil {
			return err
		}
		changed = true
	}
	if changed {
		pdhCollectCall(p.query) // prime only the newly added counters
	}
	return nil
}

// Close closes the query once; idempotent and safe on a zero value.
func (p *PDHSource) Close() error {
	if p.closed {
		return nil
	}
	p.closed = true
	if p.query != 0 {
		procPdhCloseQuery.Call(p.query)
	}
	return nil
}

// Paths returns the current expanded paths so groups can build engine specs.
// These are always ENGLISH logical identities, even on a localized host where
// the native handles were added from localized paths (W2-03).
func (p *PDHSource) Paths() []string {
	out := make([]string, len(p.counters))
	for i, c := range p.counters {
		out[i] = c.path
	}
	return out
}
