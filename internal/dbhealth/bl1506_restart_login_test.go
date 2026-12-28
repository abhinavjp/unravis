package dbhealth

import (
	"testing"

	mssql "github.com/microsoft/go-mssqldb"
)

// BL-1506: a restart is not a wrong password.
func TestBL1506RestartIsNotARefusedLogin(t *testing.T) {
	for _, c := range []struct {
		number int32
		state  uint8
		want   string
	}{
		{18451, 1, "network"}, {18401, 1, "network"}, {18456, 13, "network"}, {17142, 1, "network"},
		{18456, 38, "database"}, {4064, 1, "database"},
		{18456, 8, "login_failed"}, {18452, 1, "login_failed"},
	} {
		if got := ClassifyConnect(mssql.Error{Number: c.number, State: c.state, Message: "Login failed"}).Code; got != c.want {
			t.Errorf("error %d state %d = %q, want %q", c.number, c.state, got, c.want)
		}
	}
}
