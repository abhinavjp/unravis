package blackbox

import (
	"errors"
	"os"
	"path/filepath"

	"api-audit-explorer/internal/bbmongo"
)

const MongoRemoteAuditEvent = "other-server warning accepted"
const MongoRemoteAuditWarning = "The Mongo login was saved. The administrator audit history could not be updated."

// AuditMongoRemoteAcceptance appends to the installed recorder's administrator history,
// with the recorder's Windows event source as a fallback.
// The detail is built from an address and a mode alone. It never receives a login.
func (m *Manager) AuditMongoRemoteAcceptance(address, mode string) error {
	host, _, err := bbmongo.ParseAddress(address)
	if err != nil || !bbmongo.ValidTLSMode(mode) || mode == "" {
		return bbmongo.ErrAddress
	}
	if !m.Env.IsAdmin() {
		return ErrNotAdmin
	}
	detail := "source=mongo host=" + host + " encryption=" + mode
	err = m.appendMongoRemoteAcceptance(detail)
	if err != nil {
		if env, ok := m.Env.(interface{ writeAdminEvent(string) error }); ok {
			if env.writeAdminEvent(MongoRemoteAuditEvent+" "+detail) == nil {
				return nil
			}
		}
	}
	return err
}

func (m *Manager) appendMongoRemoteAcceptance(detail string) error {
	_, dir, err := m.changeDir()
	if err != nil {
		return err
	}
	if err := m.prepareChangeDir(dir); err != nil {
		return err
	}
	release, err := acquireChangeLock(dir)
	if err != nil {
		return err
	}
	defer release()
	// Leave a pending settings transaction's reserved sequence for its recovery.
	if _, err := os.Lstat(filepath.Join(dir, pendingFileName)); !errors.Is(err, os.ErrNotExist) {
		return errors.New("the recorder has an unfinished settings change")
	}
	if err := ensureAuditRoom(dir); err != nil {
		return err
	}
	_, err = appendAudit(dir, AuditLine{Who: "local-admin", Verb: MongoRemoteAuditEvent,
		Detail: detail, Result: "saved"})
	return err
}
