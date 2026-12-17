package blackbox

// BL-1195: the administrator history line of a Redis saved on another server, like Mongo's (mongoaudit.go).

const (
	redisRemoteAuditEvent = "other-server warning accepted"
	// RedisRemoteAuditWarning is shown when the line could not be written.
	RedisRemoteAuditWarning = "The Redis server was saved. The administrator audit history could not be updated."
)

// AuditRedisRemoteAcceptance records the address and encryption mode, never a user or a password.
func (m *Manager) AuditRedisRemoteAcceptance(address, mode string) error {
	return m.appendAdminNote(redisRemoteAuditEvent, "source=redis host="+address+" encryption="+mode)
}
