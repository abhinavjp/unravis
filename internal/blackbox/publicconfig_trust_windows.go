//go:build windows

package blackbox

import "api-audit-explorer/internal/datadir"

// publicFolderCheck reads the folder's owner, access list and link flag from one handle and applies the shared-folder rule
// (datadir.CheckFolder): owned by SYSTEM, Administrators or TrustedInstaller, not a link, and nobody else may change its permissions,
// take it over or delete or replace what is in it. A folder that is missing or cannot be read is not trusted.
func publicFolderCheck(dir string) error {
	fs, err := datadir.ReadFolderSecurity(dir)
	if err != nil {
		return err
	}
	return datadir.CheckFolder("The Blackbox settings copy folder", fs)
}
