//go:build !windows

package blackbox

// osOpenServiceManager: only Windows has a service manager, so the services group is not applicable here.
func osOpenServiceManager(uint32) (serviceManager, error) { return nil, errServicesNotHere }
