package bbredis

import (
	"errors"
	"time"
)

// The check for a program without administrator rights (BL-1520). A normal user cannot open a service's process, so the
// SWP-1126-1 rule refuses every Redis there. Two reads need no rights: the process list (creation time of every process)
// and the service manager's list of running services. Together they prove the same as before for an installed service.
// They cannot read a process token, so "runs under a service account" alone proves nothing here.

var errProcessGone = errors.New("bbredis: the process is not in the process list")

// listedOwner is ownerProcess from the process list: no handle, and never a service account.
type listedOwner struct {
	created uint64
	running bool
}

func (o listedOwner) Times() (uint64, bool, error) { return o.created, o.running, nil }
func (o listedOwner) ServiceAccount() bool         { return false }
func (o listedOwner) Close() error                 { return nil }

// listedTrusted is ownerTrusted over the process list. With no handle held, the PID could be freed and taken by a new
// service while the service list is read, so the creation time is read again afterwards and must not have changed.
func listedTrusted(pid uint32, sockCreated uint64, notAfter time.Time, listed func(uint32) (uint64, bool, error), activeServicePIDs func() (map[uint32]bool, error)) bool {
	var first uint64
	open := func(p uint32) (ownerProcess, error) {
		created, running, err := listed(p)
		if err != nil {
			return nil, err
		}
		first = created
		return listedOwner{created, running}, nil
	}
	if !ownerTrusted(pid, sockCreated, notAfter, open, activeServicePIDs) {
		return false
	}
	created, running, err := listed(pid)
	return err == nil && running && created == first
}
