package keeper

import (
	"errors"
	"strings"
	"testing"

	"api-audit-explorer/internal/redisconn"
	"api-audit-explorer/internal/sqlconn"
)

// The saved Redis list lives in the keeper like the SQL one: the password goes in, never comes back, and the errors reach Unravis in the
// store's own words.
func TestKeeperHoldsSavedRedisConnections(t *testing.T) {
	h := newHarness(t, nil)
	s := NewRedisStore(h.client)

	rec, err := s.Save(redisconn.Input{Label: "Cache", Host: "redis01.example.test", Port: 6380, Username: "auditor", Password: redisSecret, RememberPassword: true})
	if err != nil || rec.ID == "" || !rec.HasPassword || rec.Port != 6380 {
		t.Fatalf("save: %+v %v", rec, err)
	}
	// No password at all is a valid Redis connection.
	open, err := s.Save(redisconn.Input{Host: "redis02.example.test"})
	if err != nil || open.HasPassword || open.Port != redisconn.DefaultPort {
		t.Fatalf("save with no password: %+v %v", open, err)
	}
	list, err := s.List()
	if err != nil || len(list) != 2 || list[0].ID != open.ID {
		t.Fatalf("list: %+v %v", list, err)
	}
	got, err := s.Describe(rec.ID)
	if err != nil || got.Host != "redis01.example.test" || !got.HasPassword {
		t.Fatalf("describe: %+v %v", got, err)
	}
	// Resolve gives the entry WITHOUT its password: the stored one stays in the keeper.
	in, err := s.Resolve(rec.ID)
	if err != nil || in.Password != "" || in.Username != "auditor" || in.Host != "redis01.example.test" {
		t.Fatalf("resolve: %+v %v", in, err)
	}
	h.noSecrets()

	// The SQL list and the Redis list are separate: a Redis id is not a SQL id.
	if sqlList, err := NewSQLStore(h.client).List(); err != nil || len(sqlList) != 0 {
		t.Fatalf("a Redis save reached the SQL list: %+v %v", sqlList, err)
	}
	if _, err := NewSQLStore(h.client).Describe(rec.ID); !errors.Is(err, sqlconn.ErrNotFound) {
		t.Fatalf("a Redis id found in the SQL list: %v", err)
	}

	if err := s.Delete(rec.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := s.Delete(rec.ID); !errors.Is(err, redisconn.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := s.Describe(rec.ID); !errors.Is(err, redisconn.ErrNotFound) {
		t.Fatalf("describe after delete: %v", err)
	}
	if _, err := s.Save(redisconn.Input{Host: "bad host", Port: 6379}); !errors.Is(err, redisconn.ErrInvalid) {
		t.Fatalf("invalid save: %v", err)
	}
	h.noSecrets()
	for _, line := range strings.Split(h.log.String(), "\n") {
		if strings.Contains(line, redisSecret) {
			t.Fatalf("the audit log holds the password: %s", line)
		}
	}
}

func TestKeeperRedisListIsFullAtTwenty(t *testing.T) {
	h := newHarness(t, nil)
	s := NewRedisStore(h.client)
	for i := 0; i < redisconn.MaxRecords; i++ {
		if _, err := s.Save(redisconn.Input{Host: "redis" + string(rune('a'+i)) + ".example.test"}); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}
	if _, err := s.Save(redisconn.Input{Host: "one-too-many.example.test"}); !errors.Is(err, redisconn.ErrFull) {
		t.Fatalf("21st save: %v", err)
	}
}
