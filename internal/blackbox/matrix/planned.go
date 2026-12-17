package matrix

// PlannedInfo is one collection the status table (docs/blackbox/COLLECTIONS-STATUS.md) lists as PENDING that nothing records yet: no
// registry entry exists, so the code registries cannot produce a row. The matrix still lists it, at "not built", so a planned collection
// stays visible next to the built ones and a door gap cannot hide behind a collection nobody wrote (BL-1171). Row is the status table's
// row number; Title is its Collection cell, word for word; TestPlannedRowsMatchTheStatusTable keeps both true. When a row is built (or
// its status leaves PENDING) it leaves this table and the registry row takes over.
type PlannedInfo struct {
	Row    int
	Title  string
	Source string
}

// plannedCollections is the hand-kept list. It is the only hand-kept input of the matrix, and a test ties it to the status table.
var plannedCollections = []PlannedInfo{
	{Row: 54, Title: "SQL processor use: SQL against other programs", Source: "SQL Server"},
	{Row: 55, Title: "SQL Query Store state and top queries", Source: "SQL Server"},
	{Row: 56, Title: "SQL missing index counts", Source: "SQL Server"},
	{Row: 57, Title: "SQL backups and Agent job failures", Source: "SQL Server"},
	{Row: 58, Title: "SQL integrity checks", Source: "SQL Server"},
	{Row: 59, Title: "SQL trace flags", Source: "SQL Server"},
	{Row: 60, Title: "Redis settings (CONFIG GET)", Source: "Redis"},
	{Row: 61, Title: "Redis log events", Source: "Redis"},
	{Row: 62, Title: "Redis data file size and age", Source: "Redis"},
	{Row: 63, Title: "Redis cluster, Sentinel and error counts", Source: "Redis"},
	{Row: 64, Title: "Redis on another machine", Source: "Redis"},
	{Row: 67, Title: "MongoDB log events", Source: "MongoDB"},
	{Row: 68, Title: "MongoDB on another machine", Source: "MongoDB"},
	{Row: 69, Title: "IIS bindings and app pool settings", Source: "IIS"},
	{Row: 70, Title: "HTTPERR log counts", Source: "IIS"},
	{Row: 71, Title: "IIS per-site web service counters", Source: "IIS"},
	{Row: 72, Title: "API timing per route", Source: "IIS"},
	{Row: 73, Title: ".NET Core and ASP.NET Core counters", Source: "Processes"},
	{Row: 84, Title: "Scheduled tasks", Source: "Machine"},
	{Row: 85, Title: "Installed hotfixes", Source: "Machine"},
	{Row: 86, Title: "Firewall rule fingerprint", Source: "Network"},
	{Row: 87, Title: "DNS settings and answers", Source: "Network"},
	{Row: 88, Title: "Service state each reading", Source: "Services"},
	{Row: 90, Title: "Dynamic port range and TIME_WAIT share", Source: "Network"},
	{Row: 91, Title: "Virtual machine CPU steal", Source: "Machine"},
	{Row: 92, Title: "Windows Defender performance", Source: "Machine"},
	{Row: 93, Title: "Network bytes per program (ETW)", Source: "Network"},
	{Row: 94, Title: "Per-minute summaries", Source: "Recorder"},
	{Row: 107, Title: "Scrubbed log tails in the bundle", Source: "Files and logs"},
	{Row: 108, Title: "Automatic snapshots on a trigger", Source: "Files and logs"},
}

func realPlanned() []PlannedInfo { return plannedCollections }
