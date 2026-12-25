//go:build windows

package keeper

import (
	"time"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/authenticode"
	"api-audit-explorer/internal/datadir"
)

// The Windows side of the ops.read caller check. UNVERIFIED on a real service account until the elevated SYSTEM spike has run (the keeper's
// virtual service account may not be allowed to open a SYSTEM process, or its token: then every call is refused, which is the safe failure).

type winOpsOS struct{}

// NewWindowsOpsOS is the real probe.
func NewWindowsOpsOS() OpsOS { return winOpsOS{} }

func (winOpsOS) Pin() (datadir.ReaderPin, error) {
	p, err := datadir.ReadReaderPin()
	if err != nil {
		return datadir.ReaderPin{}, err
	}
	return p.Validate()
}

func (winOpsOS) Hold(pid uint32) (OpsProc, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return nil, err
	}
	return &winProc{h: h}, nil
}

type winProc struct{ h windows.Handle }

func (p *winProc) Close() { _ = windows.CloseHandle(p.h) }

func (p *winProc) StartedAt() (time.Time, error) {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(p.h, &created, &exited, &kernel, &user); err != nil {
		return time.Time{}, err
	}
	return time.Unix(0, created.Nanoseconds()), nil
}

func (p *winProc) Running() bool {
	ev, err := windows.WaitForSingleObject(p.h, 0)
	return err == nil && ev == uint32(windows.WAIT_TIMEOUT)
}

func (p *winProc) SID() (string, error) {
	var tok windows.Token
	if err := windows.OpenProcessToken(p.h, windows.TOKEN_QUERY, &tok); err != nil {
		return "", err
	}
	defer func() { _ = tok.Close() }()
	u, err := tok.GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

func (p *winProc) Image() (string, error) {
	var image [windows.MAX_LONG_PATH]uint16
	n := uint32(len(image))
	if err := windows.QueryFullProcessImageName(p.h, 0, &image[0], &n); err != nil {
		return "", err
	}
	return windows.UTF16ToString(image[:n]), nil
}

// Inspect hashes the program and reads its Authenticode signer with the same code setup uses to write the record
// (internal/authenticode), so the two always agree on what a file is.
func (p *winProc) Inspect(path string) (OpsImage, error) {
	sum, signer, err := authenticode.Inspect(path)
	if err != nil {
		return OpsImage{}, err
	}
	return OpsImage{SHA256: sum, Signer: signer}, nil
}
