//go:build windows

package blackbox

import "golang.org/x/sys/windows"

// osIrregularIsLink opens the entry itself (not what it points at), asks for its reparse data and decides from that.
// Any failure counts as a link: the safe answer for a path the recorder cannot understand is "do not follow it".
func osIrregularIsLink(path string) bool {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return true
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return true
	}
	defer func() { _ = windows.CloseHandle(h) }()
	buf := make([]byte, windows.MAXIMUM_REPARSE_DATA_BUFFER_SIZE)
	var n uint32
	if err := windows.DeviceIoControl(h, windows.FSCTL_GET_REPARSE_POINT, nil, 0, &buf[0], uint32(len(buf)), &n, nil); err != nil { //nolint:gosec // the buffer is a fixed 16 KiB
		return true
	}
	return reparseIsLink(buf[:n])
}
