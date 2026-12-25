package iislog

import "os"

// OpenDirShared opens a folder for listing with every share mode and refuses a link at the folder's name. It is shared with
// the Redis data file sizes of the recorder, which list a folder a server named.
func OpenDirShared(path string) (*os.File, error) { return openDirShared(path) }
