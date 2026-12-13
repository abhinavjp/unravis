package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"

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
	return m.appendAdminNote(MongoRemoteAuditEvent, detail)
}

// appendAdminNote adds one "saved" line with the given verb to the recorder's administrator history.
func (m *Manager) appendAdminNote(verb, detail string) error {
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
	_, err = appendAudit(dir, AuditLine{Who: "local-admin", Verb: verb,
		Detail: detail, Result: "saved"})
	return err
}

// LocalCertSkipAuditEvent is the history verb and the app-side log event for a certificate check that was skipped for a server on this PC.
const LocalCertSkipAuditEvent = "certificate check skipped on this PC"

// LocalCertSkipAuditWarning is said when the setting was saved but the history line could not be written.
const LocalCertSkipAuditWarning = "The connection was saved. The administrator audit history could not be updated."

var errLocalCertSkip = errors.New("blackbox: not a certificate-skip audit entry")

// localCertAddressRe is the shape of an address in the line: host name or IP, optional instance and port. No space, quote or "=".
var localCertAddressRe = regexp.MustCompile(`^[A-Za-z0-9._:,\\\[\]-]{1,255}$`)

// AuditLocalCertSkip records, in the installed recorder's administrator history (the recorder's Windows event source as the fallback),
// that the certificate check was skipped for a database on this PC. kind is "sql", "redis" or "mongo"; mode is "trust" (SQL) or
// "insecure". The detail is the kind, the address and the mode alone. It never receives a login or a password.
func (m *Manager) AuditLocalCertSkip(kind, address, mode string) error {
	switch kind {
	case "sql", "redis", "mongo":
	default:
		return errLocalCertSkip
	}
	if (mode != "trust" && mode != "insecure") || !localCertAddressRe.MatchString(address) {
		return errLocalCertSkip
	}
	if !m.Env.IsAdmin() {
		return ErrNotAdmin
	}
	detail := "source=" + kind + " address=" + address + " mode=" + mode
	err := m.appendAdminNote(LocalCertSkipAuditEvent, detail)
	if err != nil {
		if env, ok := m.Env.(interface{ writeAdminEvent(string) error }); ok {
			if env.writeAdminEvent(LocalCertSkipAuditEvent+" "+detail) == nil {
				return nil
			}
		}
	}
	return err
}
