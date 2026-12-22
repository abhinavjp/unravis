package coverage

import "api-audit-explorer/internal/blackbox"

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
	add(TypeRedis, s.Redis != nil)
	add(TypeMongo, s.Mongo != nil || s.MongoOps != nil)
	add(TypeHostConfig, s.Facts != nil)
	add(TypePaths, s.Paths != nil)
	add(TypeExtraCounters, s.ExtraCounters != nil)
	add(TypeDiskCpu, s.DiskCPU != nil)
	add(TypeHost, !s.HostSkipped())
	add(TypeProcesses, len(s.Procs) > 0)
	add(TypeEvents, s.Events != nil || s.Dumps != nil)
	add(TypeIISLog, s.IISLog != nil)
	add(TypeQueue, s.HTTP != nil)
	return out
}
