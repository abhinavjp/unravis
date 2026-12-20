//go:build !windows

package blackbox

import "errors"

// publicConfigCheck trusts nothing off Windows: the copy lives under %ProgramData%, which only Windows has, and there is no owner and
// access list to check, so it fails closed. The recorder and the scan ship for Windows only; tests replace PublicConfigTrustCheck.
func publicConfigCheck(string) error {
	return errors.New("the Blackbox settings copy is only trusted on Windows")
}
