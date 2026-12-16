package items

// recorderCollectors are the Recorder rows that are collectors, by the id the recorder uses. An absent collector entry is on.
var recorderCollectors = map[string]string{"facts": "host.facts", "paths": "paths.files", "iisLog": "web.iislog"}

// recordSwitches are the Recorder rows that are the three "record" switches of blackbox.json, in the order the file lists them.
var recordSwitches = []string{"processes", "logsCatalogue", "copyLogsOnSnapshot"}

// sqlHostCollector is the collector that reads the Windows SQL counters. Off, no counter is read.
const sqlHostCollector = "sql.host"
