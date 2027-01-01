package items

import (
	"fmt"
	"slices"

	"api-audit-explorer/internal/blackbox"
)

// Patch is what saving a selection changes in blackbox.json, for one area (the Go port of toRecorderSettings). It is a description first
// and is applied to a copy of the saved settings with Apply, so a caller can show what would change before anything is written.
//
// It touches sql.queryText and sql.queryTextMaxChars only when QueryText is set: the person's base (profile and checks) is never
// changed to make text work, because the recorder keeps text on any base that has the Heaviest queries check (FID-10).
type Patch struct {
	Area string
	// Profile is the starting point the saved settings name (SQL, Redis, MongoDB). Empty for the Recorder.
	Profile string
	// Custom is SQL only: the ticks match no starting point, so sql.checks (and sql.hostCounters) are written. An older recorder
	// refuses those keys, so a caller must check NeedsPerItemChecks first.
	Custom bool
	// Checks are the recorder check ids to run, with the seven always-on ones implied (Custom only; may be empty).
	Checks []string
	// HostCounters are the Windows counters to read. Nil means all thirteen (the key is left out); Custom only.
	HostCounters []string
	// Rows are the Redis or MongoDB rows that differ from the profile, by row id.
	Rows map[string]bool
	// SlowArgs is Redis only: keep the first argument of slow commands.
	SlowArgs bool
	// QueryText is SQL only. Nil leaves sql.queryText as it is saved. Otherwise it is the value to write: true keeps query text (with
	// TextSize), false switches it off.
	QueryText *bool
	// TextSize is the longest kept statement, written with sql.queryText when QueryText is true. 0 leaves the saved size.
	TextSize int
	// Record is the Recorder's three switches; Collectors is the Recorder's two collector rows by recorder id (true is on).
	Record     map[string]bool
	Collectors map[string]bool
	// Auto is the Recorder's automatic-snapshot switches by trigger word (true is on).
	Auto map[string]bool
	// ProcessScope is the Recorder area only: "all" writes record.processScope, "top5"/"top10"/"top20"/"top50"/"top100" write their value (top10 clears the key), and empty clears it.
	ProcessScope string
}

// NeedsPerItemChecks says whether saving this patch writes sql.checks, which only a recorder that reports the capability understands.
func (p Patch) NeedsPerItemChecks() bool { return p.Custom }

// ConfigPatchFromSelection turns a selection into the settings to save. Which of Standard, Everything or Deep a selection equals is
// worked out without the query text tick, because the text flag is a separate key and never changes the base.
func ConfigPatchFromSelection(area string, sel Selection) (Patch, error) {
	a, ok := ForArea(area)
	if !ok {
		return Patch{}, fmt.Errorf("%q is not an area", area)
	}
	switch area {
	case AreaRecorder:
		p := Patch{Area: area, Record: map[string]bool{}, Collectors: map[string]bool{}}
		// ProcessScope: write the value unless it's top10 (which clears the key)
		if sel.ProcessScope != "" {
			if lvl, err := blackbox.ParseProcessScope(sel.ProcessScope); err == nil && lvl.Value != "top10" {
				p.ProcessScope = sel.ProcessScope
			}
		}
		for _, k := range recordSwitches {
			p.Record[k] = sel.Ticks[k]
		}
		for row, id := range recorderCollectors {
			p.Collectors[id] = sel.Ticks[row]
		}
		p.Auto = map[string]bool{}
		for row, trigger := range autoRows {
			p.Auto[trigger] = sel.Ticks[row]
		}
		return p, nil
	case AreaSQL:
		return sqlPatch(a, sel), nil
	}
	ticks := cloneTicks(sel.Ticks)
	if exact := MatchingSet(a, ticks); exact != "" {
		return Patch{Area: area, Profile: exact}, nil
	}
	base, _ := a.StartingPoint(sel.BasedOn)
	p := Patch{Area: area, Profile: sel.BasedOn, Rows: map[string]bool{}}
	for _, i := range a.Choosable() {
		switch {
		case i.ID == "slowArgs":
			p.SlowArgs = ticks[i.ID]
		case ticks[i.ID] != slices.Contains(base.ItemIDs, i.ID):
			p.Rows[i.ID] = ticks[i.ID]
		}
	}
	return p, nil
}

func sqlPatch(a AreaCatalog, sel Selection) Patch {
	ticks := cloneTicks(sel.Ticks)
	ticks[QueryTextID] = false
	if exact := MatchingSet(a, ticks); exact != "" {
		return withText(Patch{Area: AreaSQL, Profile: exact}, sel)
	}
	p := Patch{Area: AreaSQL, Profile: sel.BasedOn, Custom: true, Checks: []string{}}
	allCounters := true
	var chosen []string
	for _, i := range a.Items {
		switch {
		case i.Kind == KindCheck && ticks[i.ID]:
			p.Checks = append(p.Checks, i.RecorderIDsOrSelf()...)
		case i.Kind == KindCounter && ticks[i.ID]:
			chosen = append(chosen, i.ID)
		case i.Kind == KindCounter:
			allCounters = false
		}
	}
	if !allCounters {
		p.HostCounters = append([]string{}, chosen...)
	}
	return withText(p, sel)
}

// withText adds the query text key to a SQL patch when the request touched it.
func withText(p Patch, sel Selection) Patch {
	if !sel.WriteText {
		return p
	}
	on := sel.Ticks[QueryTextID]
	p.QueryText = &on
	if on {
		p.TextSize = sel.TextSize
	}
	return p
}

// Settings is the patch in the shape of the web model's toRecorderSettings: the area's own block, or for the Recorder { record, collectors }
// with only the collectors that are off. It is what the cross-check cases compare, and what a plan shows.
func (p Patch) Settings() map[string]any {
	out := map[string]any{}
	switch p.Area {
	case AreaRecorder:
		record := map[string]any{}
		for _, k := range recordSwitches {
			record[k] = p.Record[k]
		}
		// ProcessScope: write the value unless it's top10 (which clears the key)
		if p.ProcessScope != "" {
			if lvl, err := blackbox.ParseProcessScope(p.ProcessScope); err == nil && lvl.Value != "top10" {
				record["processScope"] = p.ProcessScope
			}
		}
		out["record"] = record
		changed := map[string]any{}
		for _, id := range recorderCollectors {
			if on, set := p.Collectors[id]; set && on == defaultOffCollectors[id] {
				changed[id] = map[string]any{"on": on}
			}
		}
		if len(changed) > 0 {
			out["collectors"] = changed
		}
		auto := map[string]any{}
		for trigger, on := range p.Auto {
			if on {
				auto[autoKeys[trigger]] = true
			}
		}
		if len(auto) > 0 {
			out["autoSnapshot"] = auto
		}
	case AreaSQL:
		out["profile"] = p.Profile
		if p.Custom {
			out["checks"] = append([]string{}, p.Checks...)
			if p.HostCounters != nil {
				out["hostCounters"] = append([]string{}, p.HostCounters...)
			}
		}
		if p.QueryText != nil {
			out["queryText"] = *p.QueryText
			if *p.QueryText && p.TextSize > 0 {
				out["queryTextMaxChars"] = p.TextSize
			}
		}
	default:
		out["profile"] = p.Profile
		for id, v := range p.Rows {
			out[id] = v
		}
		if p.SlowArgs {
			out["slowArgs"] = true
		}
	}
	return out
}

// Apply writes the patch into cfg. cfg is changed in place, but the blocks it points at are copied first, so a settings value that
// was read from somewhere shared is never altered behind the caller's back.
func (p Patch) Apply(cfg *blackbox.Config) {
	switch p.Area {
	case AreaSQL:
		s := blackbox.SQLSettings{}
		if cfg.SQL != nil {
			s = *cfg.SQL
		}
		s.Profile = p.Profile
		s.Extras, s.Checks, s.HostCounters = nil, nil, nil
		if p.Custom {
			s.Checks = append([]string{}, p.Checks...)
			if p.HostCounters != nil {
				s.HostCounters = append([]string{}, p.HostCounters...)
			}
		}
		if p.QueryText != nil {
			s.QueryText = *p.QueryText
			if s.QueryText && p.TextSize > 0 {
				s.QueryTextMaxChars = p.TextSize
			}
		}
		cfg.SQL = &s
		// A save that no longer allows object names switches them off, so a later change never turns them on unasked (BL-1175).
		if s.ObjectNames && !cfg.SQLObjectNames() {
			s.ObjectNames = false
		}
		// Counters were asked for, so a saved "sql.host is off" must not keep them off.
		if p.countersWanted() {
			cfg.Collectors = withCollector(cfg.Collectors, sqlHostCollector, nil)
		}
	case AreaRedis:
		s := blackbox.RedisSettings{}
		if cfg.Redis != nil {
			s = *cfg.Redis
		}
		s.Profile, s.Slowlog, s.Latency, s.Clients, s.SlowArgs = p.Profile, nil, nil, nil, p.SlowArgs
		for id, v := range p.Rows {
			on := v
			switch id {
			case "slowlog":
				s.Slowlog = &on
			case "latency":
				s.Latency = &on
			case "clients":
				s.Clients = &on
			}
		}
		cfg.Redis = &s
	case AreaMongo:
		s := blackbox.MongoSettings{}
		if cfg.Mongo != nil {
			s = *cfg.Mongo
		}
		s.Profile, s.Ops, s.Slow = p.Profile, nil, nil
		for id, v := range p.Rows {
			on := v
			switch id {
			case "ops":
				s.Ops = &on
			case "slow":
				s.Slow = &on
			}
		}
		cfg.Mongo = &s
	case AreaRecorder:
		cfg.Record.Processes = p.Record["processes"]
		cfg.Record.LogsCatalogue = p.Record["logsCatalogue"]
		cfg.Record.CopyLogsOnSnapshot = p.Record["copyLogsOnSnapshot"]
		// ProcessScope: "all" writes the value, top10 clears it, other levels write their value
		if p.ProcessScope == "" {
			cfg.Record.ProcessScope = ""
		} else if lvl, err := blackbox.ParseProcessScope(p.ProcessScope); err == nil && lvl.Value == "top10" {
			cfg.Record.ProcessScope = ""
		} else {
			cfg.Record.ProcessScope = p.ProcessScope
		}
		for id, on := range p.Collectors {
			// The default is stored as no override; only the other state is written.
			var set *bool
			if on == defaultOffCollectors[id] {
				v := on
				set = &v
			}
			cfg.Collectors = withCollector(cfg.Collectors, id, set)
		}
		cfg.AutoSnapshot = withTriggers(cfg.AutoSnapshot, p.Auto)
	}
}

// withTriggers returns a copy of the autoSnapshot block with the named triggers set. It stays nil while nothing is on and there was
// no block, so an older recorder, which refuses the key, never gets it by surprise. The blocking minutes are kept.
func withTriggers(in *blackbox.AutoSnapshotSettings, on map[string]bool) *blackbox.AutoSnapshotSettings {
	out := blackbox.AutoSnapshotSettings{}
	if in != nil {
		out = *in
	}
	for trigger, v := range on {
		switch trigger {
		case blackbox.AutoCrashDump:
			out.CrashDump = v
		case blackbox.AutoServiceRestart:
			out.ServiceRestart = v
		case blackbox.AutoLowDisk:
			out.LowDisk = v
		case blackbox.AutoSQLBlocking:
			out.SQLBlocking = v
		}
	}
	if out == (blackbox.AutoSnapshotSettings{}) {
		return nil
	}
	return &out
}

// countersWanted is true unless the patch is a Custom one that chose no Windows counters.
func (p Patch) countersWanted() bool {
	return !p.Custom || p.HostCounters == nil || len(p.HostCounters) > 0
}

// withCollector returns a copy of the collectors map with one entry's on-switch set (nil removes the override, which means on). An
// entry left with nothing in it is dropped, and the map is nil when empty.
func withCollector(in map[string]blackbox.CollectorSetting, id string, on *bool) map[string]blackbox.CollectorSetting {
	out := make(map[string]blackbox.CollectorSetting, len(in)+1)
	for k, v := range in {
		out[k] = v
	}
	c := out[id]
	c.On = on
	if c == (blackbox.CollectorSetting{}) {
		delete(out, id)
	} else {
		out[id] = c
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
