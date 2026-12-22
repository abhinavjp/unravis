//go:build !windows

package datadir

// ReadFolderSecurity is Windows only: elsewhere there is no shared folder.
func ReadFolderSecurity(string) (FolderSecurity, error) { return FolderSecurity{}, ErrNotShared }

// ReadAnchor is Windows only: elsewhere there is no installer record.
func ReadAnchor() (Anchor, error) { return Anchor{}, ErrNoAnchor }

// ReadReaderPin is Windows only: elsewhere there is no installer record.
func ReadReaderPin() (ReaderPin, error) { return ReaderPin{}, ErrNoReaderPin }

// ReadFileSecurity has nothing to read off Windows.
func ReadFileSecurity(string) (FolderSecurity, error) { return FolderSecurity{}, ErrNotShared }
