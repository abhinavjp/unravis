package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadMongoStatusSavedAt(t *testing.T) {
	now := time.Now().UTC()
	write := func(t *testing.T, extra map[string]any, cred bool) string {
		t.Helper()
		folder := t.TempDir()
		m := map[string]any{"state": "ok", "versionMajor": 7, "hasCredential": cred, "replicaSet": false, "wide": false, "writtenAt": now.Format(time.RFC3339Nano)}
		for k, v := range extra {
			m[k] = v
		}
		b, _ := json.Marshal(m)
		if err := os.WriteFile(filepath.Join(folder, MongoStatusFile), b, 0o600); err != nil {
			t.Fatal(err)
		}
		return folder
	}
	saved := now.Add(-time.Hour).Truncate(time.Second)
	t.Run("an older file with no time still reads", func(t *testing.T) {
		st := ReadMongoStatus(write(t, nil, true), now)
		if st.State != "ok" || st.CredentialSavedAt != nil {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("a time is read", func(t *testing.T) {
		st := ReadMongoStatus(write(t, map[string]any{"credentialSavedAt": saved.Format(time.RFC3339)}, true), now)
		if st.CredentialSavedAt == nil || !st.CredentialSavedAt.Equal(saved) {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("a time with no saved login is dropped, the rest is kept", func(t *testing.T) {
		st := ReadMongoStatus(write(t, map[string]any{"credentialSavedAt": saved.Format(time.RFC3339)}, false), now)
		if st.State != "ok" || st.CredentialSavedAt != nil {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("a time in the future is dropped, the rest is kept", func(t *testing.T) {
		st := ReadMongoStatus(write(t, map[string]any{"credentialSavedAt": now.Add(2 * time.Hour).Format(time.RFC3339)}, true), now)
		if st.State != "ok" || st.CredentialSavedAt != nil {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("an unknown field is still refused", func(t *testing.T) {
		if st := ReadMongoStatus(write(t, map[string]any{"user": "x"}, true), now); st.State != MongoWordUnknown {
			t.Fatalf("%+v", st)
		}
	})
}
