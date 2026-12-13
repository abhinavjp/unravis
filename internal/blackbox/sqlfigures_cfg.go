package blackbox

// sqlConfigFigures maps the numeric configuration_id values the bb:factscfg sampler stores
// (sys.configurations, value_in_use, ids only: no name travels in a sample) to the figure
// the reader shows, and the factor that turns the stored value into the figure's unit.
//
// Names: Microsoft Learn, "Server configuration options (SQL Server)",
// https://learn.microsoft.com/en-us/sql/database-engine/configure-windows/server-configuration-options-sql-server
// and "sys.configurations", https://learn.microsoft.com/sql/relational-databases/system-catalog-views/sys-configurations-transact-sql
// (configuration_id int, "unique ID for the configuration value").
//
// UNVERIFIED (BL-1132): Microsoft Learn does not publish the numeric ids. 518, 1538, 1539,
// 1544 and 1581 also appear in a public monitoring script that selects them by id; the
// others are the ids SQL Server ships in sys.configurations as known to the author, not
// checked on a live instance. A live check must run
// SELECT configuration_id, name FROM sys.configurations and confirm every row of this table.
// An id the table does not name is not drawn; factscfg.unnamed counts them.
var sqlConfigFigures = map[uint32]sqlConfigFigure{
	101:   {"recoveryIntervalMin", 1},      // recovery interval (min)
	103:   {"userConnections", 1},          // user connections (0 = as many as allowed)
	109:   {"fillFactorPct", 1},            // fill factor (%)
	400:   {"crossDbOwnershipChaining", 1}, // cross db ownership chaining
	503:   {"maxWorkerThreads", 1},         // max worker threads (0 = computed by SQL Server)
	505:   {"networkPacketBytes", 1},       // network packet size (B)
	518:   {"showAdvancedOptions", 1},      // show advanced options
	1517:  {"priorityBoost", 1},            // priority boost
	1519:  {"remoteLoginTimeoutSec", 1},    // remote login timeout (s)
	1520:  {"remoteQueryTimeoutSec", 1},    // remote query timeout (s)
	1535:  {"affinityMask", 1},             // affinity mask (a bit mask; 0 = all processors)
	1538:  {"costThresholdForParallelism", 1},
	1539:  {"maxDegreeOfParallelism", 1},
	1540:  {"minMemoryPerQueryBytes", 1024},  // min memory per query (KB)
	1541:  {"queryWaitSec", 1},               // query wait (s); -1 = computed
	1543:  {"minServerMemoryBytes", 1 << 20}, // min server memory (MB)
	1544:  {"maxServerMemoryBytes", 1 << 20}, // max server memory (MB); 2147483647 = not set
	1545:  {"queryGovernorCostLimit", 1},
	1546:  {"lightweightPooling", 1},
	1562:  {"clrEnabled", 1},
	1568:  {"defaultTraceEnabled", 1},
	1569:  {"blockedProcessThresholdSec", 1}, // blocked process threshold (s)
	1576:  {"remoteAdminConnections", 1},
	1579:  {"backupCompressionDefault", 1},
	1581:  {"optimizeForAdHocWorkloads", 1},
	1584:  {"backupChecksumDefault", 1},
	1585:  {"automaticSoftNumaDisabled", 1},
	16390: {"xpCmdshell", 1},
}

type sqlConfigFigure struct {
	name  string
	scale float64
}
