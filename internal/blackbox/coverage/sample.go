package coverage

import (
	"slices"

	"api-audit-explorer/internal/blackbox"
)

// SampleKinds lists the kinds of data that one recorder sample is a record of, as the Coverage window judges them (JudgeWindow). The
// Coverage window route and `unravis ops coverage` both read samples by it, so they cannot count the same recording differently
// (BL-1187). SQL is not here: its record is the SQL service's own sample files, read on their own.
//
// processes is the process list, which the recorder writes on every round while it lists processes; the figures of the selected
// programs (proc10, procIO) come only on the rounds where a selected program was confirmed, so they are no measure of a hole. events
// is written only when something happened: a window judges it by the host's minutes, never by its own spacing.
func SampleKinds(s *blackbox.Sample) []string {
	var out []string
	add := func(kind string, has bool) {
		if has {
			out = append(out, kind)
		}
	}
	failed := FailedKinds(s)
	add(TypeRedis, s.Redis != nil && !slices.Contains(failed, TypeRedis))
	add(TypeMongo, (s.Mongo != nil || s.MongoOps != nil) && !slices.Contains(failed, TypeMongo))
	add(TypeHostConfig, s.Facts != nil)
	add(TypePaths, s.Paths != nil)
	add(TypeExtraCounters, s.ExtraCounters != nil)
	add(TypeDiskCpu, s.DiskCPU != nil)
	add(TypeHost, !s.HostSkipped())
	add(TypeProcesses, len(s.Procs) > 0)
	add(TypeEvents, s.Events != nil || s.Dumps != nil)
	add(TypeIISLog, s.IISLog != nil)
	add(TypeQueue, s.HTTP != nil)
	add(TypeServices, s.Services != nil)
	return out
}

// FailedKinds lists the kinds whose block in this sample only says the server could not be read (not answering, sign-in or permission
// refused). Redis and MongoDB write such a block instead of figures, so the block being there is no record of the server: the window
// counts it as a failed collection (BL-1173). An empty state word is an older recording and counts as read.
func FailedKinds(s *blackbox.Sample) []string {
	var out []string
	if g := s.Redis; g != nil && g.State != "" && g.State != blackbox.RedisOK {
		out = append(out, TypeRedis)
	}
	bad := func(state string) bool { return state != "" && state != blackbox.MongoOK }
	m, o := s.Mongo, s.MongoOps
	if (m != nil || o != nil) && (m == nil || bad(m.State)) && (o == nil || bad(o.State)) {
		out = append(out, TypeMongo)
	}
	return out
}
