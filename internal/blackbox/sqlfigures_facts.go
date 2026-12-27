package blackbox

import (
	"strconv"

	"api-audit-explorer/internal/bbsql"
)

// The figures of the daily server facts and settings, and of the database options added with them (BL-1590). A figure the server did
// not give, or that an older recording does not hold, is absent.

// The settings that get a line of their own, by configuration_id (sys.configurations).
const (
	cfgCostThreshold = 1538
	cfgMaxDop        = 1539
	cfgMaxMemoryMb   = 1544
	cfgOptimizeAdHoc = 1581
	bytesPerMb       = 1 << 20
)

func addPtr[T uint8 | uint32 | int64](add func(string, float64), key string, v *T) {
	if v != nil {
		add(key, float64(*v))
	}
}

func serverFigures(s *SQLSample, add func(string, float64)) {
	f := s.Facts
	if f == nil {
		return
	}
	add("server.processors", float64(f.CPUs))
	if f.CPUs >= f.Schedulers { // one scheduler for each processor in use
		add("server.processorsUnused", float64(f.CPUs-f.Schedulers))
	}
	addPtr(add, "server.sockets", f.Sockets)
	addPtr(add, "server.numaNodes", f.NumaNodes)
	addPtr(add, "server.memoryModel", f.MemModel)
	addPtr(add, "server.instantFileInit", f.IFI)
	addPtr(add, "server.memoryDumps", f.Dumps)
	addPtr(add, "server.newestDumpAgeMin", f.DumpAgeMin)
}

func settingFigures(s *SQLSample, add func(string, float64), addItem sqlAddItem) {
	var waiting float64
	known := len(s.FactsCfg) > 0 && !s.Truncated
	for _, c := range s.FactsCfg {
		switch c.ID {
		case cfgMaxMemoryMb:
			add("settings.maxMemoryBytes", float64(c.Value)*bytesPerMb)
		case cfgMaxDop:
			add("settings.maxDop", float64(c.Value))
		case cfgCostThreshold:
			add("settings.costThreshold", float64(c.Value))
		case cfgOptimizeAdHoc:
			add("settings.optimizeAdHoc", float64(c.Value))
		}
		pending, ok := c.Pending()
		known = known && ok
		if pending {
			waiting++
			item := "c" + strconv.FormatUint(uint64(c.ID), 10)
			addItem("setting", item, "settings."+item+".configured", float64(*c.Set), 1)
			addItem("setting", item, "settings."+item+".inUse", float64(c.Value), 1)
		}
	}
	if known {
		add("settings.pending", waiting)
	}
}

// factsDBOptionFigures: a count is drawn when at least one database gave the option.
func factsDBOptionFigures(s *SQLSample, add func(string, float64)) {
	for _, o := range []struct {
		key string
		of  func(bbsql.FactsDB) *uint8
	}{
		{"factsDb.asyncStatsOn", func(d bbsql.FactsDB) *uint8 { return d.AsyncStats }},
		{"factsDb.forcedParamOn", func(d bbsql.FactsDB) *uint8 { return d.ForcedParam }},
		{"factsDb.snapshots", func(d bbsql.FactsDB) *uint8 { return d.IsSnapshot }},
		{"factsDb.delayedDurability", func(d bbsql.FactsDB) *uint8 { return d.DelayedDur }},
		{"factsDb.adrOn", func(d bbsql.FactsDB) *uint8 { return d.ADR }},
	} {
		var on float64
		known := false
		for _, d := range s.FactsDB {
			if v := o.of(d); v != nil {
				known = true
				if *v > 0 {
					on++
				}
			}
		}
		if known {
			add(o.key, on)
		}
	}
	for _, d := range s.FactsDB {
		addPtr(add, "factsDb.tempdbDataFiles", d.TdFiles)
		addPtr(add, "factsDb.tempdbUneven", d.TdUneven)
		addPtr(add, "factsDb.tempdbPercentGrowth", d.TdPctGrow)
		addPtr(add, "factsDb.tempdbNoGrowth", d.TdNoGrow)
	}
}
