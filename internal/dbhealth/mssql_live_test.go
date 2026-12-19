package dbhealth

import (
	"context"
	"os"
	"testing"
	"time"
)

// A real check, off unless UNRAVIS_LIVE_SQL_SERVER names a SQL Server on THIS PC that presents a self-signed certificate (a default install does).
// Windows sign-in is used, so no password is read or printed. It is read-only: it connects, reads the version and disconnects.
//
//	set UNRAVIS_LIVE_SQL_SERVER=.   (or the instance name)
//	go test ./internal/dbhealth -run TestLiveCertificateOnThisPC -v
//
// Expected: Encrypt mandatory with the tick off is refused as a certificate failure whose words say to tick the box; with the tick on it connects.
func TestLiveCertificateOnThisPC(t *testing.T) {
	server := os.Getenv("UNRAVIS_LIVE_SQL_SERVER")
	if server == "" {
		t.Skip("set UNRAVIS_LIVE_SQL_SERVER to a SQL Server on this PC to run the live check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	off, err := TestSQL(ctx, SQLTarget{Server: server, Auth: "windows", Encrypt: "mandatory"})
	if err == nil {
		t.Skipf("this server presents a certificate this PC already trusts, so the skip is not needed (version %s)", off.Version)
	}
	ce := ClassifyConnect(err)
	if ce.Code != "certificate" {
		t.Fatalf("with the tick off the failure is %q (%s), not a certificate failure", ce.Code, ce.Message)
	}
	if !tickAsk.MatchString(ce.Message) {
		t.Fatalf("this PC with the tick off should be told to tick: %q", ce.Message)
	}
	on, err := TestSQL(ctx, SQLTarget{Server: server, Auth: "windows", Encrypt: "mandatory", TrustServerCertificate: true})
	if err != nil {
		t.Fatalf("with the tick on the connection should open, got %v", ClassifyConnect(err))
	}
	t.Logf("tick off: refused (%s); tick on: connected, SQL Server %s", ce.Code, on.Version)
}
