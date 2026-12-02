package mcpaudit

// ExecForTest runs one statement on the store (tests only: they fill the table faster than Record can).
func ExecForTest(d *DB, q string, args ...any) (int64, error) {
	r, err := d.sql.Exec(q, args...)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

// CountForTest returns the row count of one profile.
func CountForTest(d *DB, profile string) (n int, err error) {
	err = d.sql.QueryRow(`SELECT count(*) FROM audit_events WHERE profile_id=?`, profile).Scan(&n)
	return n, err
}

// SetCapsForTest lowers the global and the per-host row caps and returns the function that puts them back (tests only).
func SetCapsForTest(global, perProfile int) (restore func()) {
	g, p := capGlobal, capProfile
	capGlobal, capProfile = global, perProfile
	return func() { capGlobal, capProfile = g, p }
}
