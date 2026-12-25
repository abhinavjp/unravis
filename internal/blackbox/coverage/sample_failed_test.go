package coverage

import (
	"slices"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-1173: a Redis or MongoDB block that only says the server could not be read is a failed collection, never a record of it.
func TestAFailureBlockIsNotARecordOfTheServer(t *testing.T) {
	for name, c := range map[string]struct {
		s      blackbox.Sample
		kind   string
		failed bool
	}{
		"redis refused":    {blackbox.Sample{Redis: &blackbox.RedisGroup{State: blackbox.RedisPasswordRefused}}, TypeRedis, true},
		"redis read":       {blackbox.Sample{Redis: &blackbox.RedisGroup{State: blackbox.RedisOK}}, TypeRedis, false},
		"redis old record": {blackbox.Sample{Redis: &blackbox.RedisGroup{}}, TypeRedis, false},
		"mongo down":       {blackbox.Sample{Mongo: &blackbox.MongoGroup{State: "down"}}, TypeMongo, true},
		"mongo ops read":   {blackbox.Sample{Mongo: &blackbox.MongoGroup{State: "down"}, MongoOps: &blackbox.MongoOpsGroup{State: blackbox.MongoOK}}, TypeMongo, false},
	} {
		if got := slices.Contains(FailedKinds(&c.s), c.kind); got != c.failed {
			t.Errorf("%s: failed = %v, want %v", name, got, c.failed)
		}
		if got := slices.Contains(SampleKinds(&c.s), c.kind); got == c.failed {
			t.Errorf("%s: counted as recorded = %v", name, got)
		}
	}
}
