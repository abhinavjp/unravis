package items

// recorderCollectors are the Recorder rows that are collectors, by the id the recorder uses. An absent collector entry is on.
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

// recordSwitches are the Recorder rows that are the three "record" switches of blackbox.json, in the order the file lists them.
var recordSwitches = []string{"processes", "logsCatalogue", "copyLogsOnSnapshot"}

// sqlHostCollector is the collector that reads the Windows SQL counters. Off, no counter is read.
const sqlHostCollector = "sql.host"
