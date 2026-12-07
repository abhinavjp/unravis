package main

import (
	"context"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/store"
)

// opsLoginCheck is keeper.Backend.OpsLogin: it opens one short connection with the saved login, asks the server which privileges that login
// holds, and refuses a login that can do more than read. It reads the reply of connectionStatus only; it changes nothing on the server.
func opsLoginCheck(ctx context.Context, in audit.ConnectionInput) error {
	st := store.New()
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = st.Close(c)
	}()
	run, closeConn, err := st.OpenCommandClient(ctx, in)
	if err != nil {
		return err
	}
	defer closeConn()
	reply, err := run(ctx, "admin", `{"connectionStatus":1,"showPrivileges":true}`)
	if err != nil {
		return err
	}
	return keeper.OpsLoginReadOnly(reply)
}
