package blackbox

// No test of this package may read this machine's IIS settings: the iisLog group's default folder list is empty here.
// A test that wants folders gives GroupDeps.IISLogSites.
func init() {
	iisLogSitesDefault = func() IISLogDiscovery { return IISLogDiscovery{Why: "test machine"} }
}
