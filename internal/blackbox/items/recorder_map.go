package items

import "api-audit-explorer/internal/blackbox"

// recorderCollectors are the Recorder rows that are collectors, by the id the recorder uses. An absent collector entry is on, or off for a DefaultOff row.
// Built from the catalog's "collector" field, so no door keeps its own list of collector names.
var recorderCollectors = RecorderCollectors()

// RecorderCollectors returns the Recorder rows that switch a collector, row id to collector id, read from the catalog.
func RecorderCollectors() map[string]string {
	out := map[string]string{}
	for _, it := range Load().Areas[AreaRecorder].Items {
		if it.Collector != "" {
			out[it.ID] = it.Collector
		}
	}
	return out
}

// defaultOffCollectors are the collector ids that stay off until the saved settings name them on.
var defaultOffCollectors = func() map[string]bool {
	out := map[string]bool{}
	for _, it := range Load().Areas[AreaRecorder].Items {
		if it.Collector != "" && it.DefaultOff {
			out[it.Collector] = true
		}
	}
	return out
}()

// autoRows are the Recorder rows that switch an automatic-snapshot trigger, row id to trigger word.
var autoRows = func() map[string]string {
	out := map[string]string{}
	for _, it := range Load().Areas[AreaRecorder].Items {
		if it.AutoTrigger != "" {
			out[it.ID] = it.AutoTrigger
		}
	}
	return out
}()

// autoKeys is each trigger word's key in the "autoSnapshot" block.
var autoKeys = map[string]string{
	blackbox.AutoCrashDump: "crashDump", blackbox.AutoServiceRestart: "serviceRestart",
	blackbox.AutoLowDisk: "lowDisk", blackbox.AutoSQLBlocking: "sqlBlocking",
}

// recordSwitches are the Recorder rows that are the three "record" switches of blackbox.json, in the order the file lists them.
var recordSwitches = []string{"processes", "logsCatalogue", "copyLogsOnSnapshot"}

// sqlHostCollector is the collector that reads the Windows SQL counters. Off, no counter is read.
const sqlHostCollector = "sql.host"
