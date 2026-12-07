package server

import (
	"strconv"
	"sync"
	"time"

	"api-audit-explorer/internal/redisconn"
)

// demoRedisStore keeps saved Redis connections in memory for the demo, so the Redis dropdown works without a Redis server. It follows the
// same rules as the real store (the same checks, the same replace-on-same-server, the same 20-entry limit) and keeps no password, only the
// fact that one would be remembered.
type demoRedisStore struct {
	mu    sync.Mutex
	items []redisconn.Recent
	seq   int
}

func newDemoRedisStore(now time.Time) *demoRedisStore {
	return &demoRedisStore{items: []redisconn.Recent{{
		ID: "demo-redis-1", Label: "Demo Redis", Host: "demo-redis.example.invalid", Port: redisconn.DefaultPort, Username: "unravis_ro", HasPassword: true, SavedAt: now,
	}}}
}

func (s *demoRedisStore) List() ([]redisconn.Recent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]redisconn.Recent(nil), s.items...), nil
}

// Resolve gives the saved details back with no password: the demo never connects.
func (s *demoRedisStore) Resolve(id string) (redisconn.Input, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.items {
		if r.ID == id {
			return redisconn.Input{Label: r.Label, Host: r.Host, Port: r.Port, Username: r.Username}, nil
		}
	}
	return redisconn.Input{}, redisconn.ErrNotFound
}

func (s *demoRedisStore) Save(in redisconn.Input) (redisconn.Recent, error) {
	rec, err := redisconn.Normalize(in)
	if err != nil {
		return redisconn.Recent{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec.SavedAt = time.Now().UTC()
	for i, prior := range s.items {
		if redisconn.Same(prior, rec) {
			rec.ID = prior.ID
			if !rec.HasPassword && in.RememberPassword && prior.HasPassword {
				rec.HasPassword = true
			}
			s.items = append(s.items[:i], s.items[i+1:]...)
			break
		}
	}
	if len(s.items) >= redisconn.MaxRecords {
		return redisconn.Recent{}, redisconn.ErrFull
	}
	if rec.ID == "" {
		s.seq++
		rec.ID = "demo-redis-new-" + strconv.Itoa(s.seq)
	}
	s.items = append([]redisconn.Recent{rec}, s.items...)
	return rec, nil
}

func (s *demoRedisStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, r := range s.items {
		if r.ID == id {
			s.items = append(s.items[:i], s.items[i+1:]...)
			return nil
		}
	}
	return redisconn.ErrNotFound
}
