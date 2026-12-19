//go:build !windows

package blackbox

// publicFolderCheck has nothing to check off Windows: the copy lives under %ProgramData%, which only Windows has, so PublicConfigPath is
// "" there unless a test points it at a temporary folder. The recorder and the scan ship for Windows only.
func publicFolderCheck(string) error { return nil }
