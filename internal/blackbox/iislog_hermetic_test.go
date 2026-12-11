package blackbox

// Keep IIS log and queue discovery off the local machine in tests.
func init() {
	iisLogSitesDefault = func() IISLogDiscovery { return IISLogDiscovery{Why: "test machine"} }
	httpPoolSitesDefault = func() map[string]iisPoolSites { return nil }
}
