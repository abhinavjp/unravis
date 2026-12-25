package blackbox

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"api-audit-explorer/internal/bbredis"
)

// The slower Redis reads of BL-1381, run after the ones of extra(): at most one per sample, so the older reads keep their
// pace. Settings are read once an hour (CONFIG GET, one fixed name at a time), and the data files, error counts, cluster
// and Sentinel figures once a minute. Every figure goes into Numbers or Words, so it is read back wherever the Redis
// figures are.

const (
	redisConfigGap = time.Hour
	redisMaxAOF    = 200 // entries looked at in an appendonly folder
)

// The data_files word: what became of looking at the files.
const (
	redisFilesOK       = "ok"
	redisFilesNotFound = "not-found" // no file there: nothing saved yet, or the server's paths are another machine's
	redisFilesDenied   = "denied"    // the recorder's account may not look in the folder
	redisFilesSkipped  = "not-checked"
)

// redisConfig is the settings read so far; paths are used for the data files and are never written into a sample.
type redisConfig struct {
	values map[string]string
	next   int // the next name of bbredis.ConfigNames; a slow server is finished over several samples
	done   bool
}

// settings runs one of the slower reads that is due.
func (g *redisGroup) settings(c *bbredis.Client, now time.Time, info map[string]string, out *RedisGroup) {
	due := func(name string, gap time.Duration) bool {
		last := g.lastExtra[name]
		return !g.unsupported[name] && !g.denied[name] && (last.IsZero() || now.Sub(last) >= gap-gap/10 || now.Before(last))
	}
	sentinel := strings.TrimSpace(info["redis_mode"]) == "sentinel"
	order := []struct {
		name string
		gap  time.Duration
		on   bool
	}{
		{"config", redisConfigGap, !sentinel},
		{"files", redisExtraGap, !sentinel && g.config.done},
		{"errorstats", redisExtraGap, true},
		{"cluster", redisExtraGap, strings.TrimSpace(info["cluster_enabled"]) == "1"},
		{"sentinel", redisExtraGap, sentinel},
	}
	pick := ""
	var oldest time.Time
	for _, o := range order {
		if o.on && due(o.name, o.gap) && (pick == "" || g.lastExtra[o.name].Before(oldest)) {
			pick, oldest = o.name, g.lastExtra[o.name]
		}
	}
	var rep bbredis.Reply
	var err error
	switch pick {
	case "":
		return
	case "config":
		g.readConfig(c, now, out)
		return
	case "files":
		g.lastExtra[pick] = now
		g.dataFiles(c, now, out)
		return
	case "errorstats":
		rep, err = c.Do("INFO", "errorstats")
	case "cluster":
		rep, err = c.Do("CLUSTER", "INFO")
	case "sentinel":
		rep, err = c.Do("INFO", "sentinel")
	}
	g.lastExtra[pick] = now
	if err != nil {
		g.readFailed(pick, err)
		return
	}
	parsed := bbredis.ParseInfo(rep.Str)
	var nums map[string]float64
	switch pick {
	case "errorstats":
		nums = bbredis.ErrorStats(parsed)
	case "cluster":
		nums = bbredis.ClusterFigures(parsed)
	case "sentinel":
		nums = bbredis.SentinelFigures(parsed)
	}
	for k, v := range nums {
		out.Numbers[k] = v
	}
}

// readFailed is the rule of extra() for a read that did not work: not permitted or not known is said once and not tried
// again; anything else drops the connection.
func (g *redisGroup) readFailed(name string, err error) {
	var re *bbredis.RedisError
	switch {
	case bbredis.IsNoPerm(err):
		g.denied[name] = true
	case errors.As(err, &re) && !bbredis.IsNoAuth(err):
		g.unsupported[name] = true
	default:
		g.drop()
	}
}

func (g *redisGroup) readConfig(c *bbredis.Client, now time.Time, out *RedisGroup) {
	if g.config.values == nil || g.config.done {
		g.config = redisConfig{values: map[string]string{}}
	}
	for g.config.next < len(bbredis.ConfigNames) {
		if c.Remaining() < redisExtraMin {
			return // the rest at the next sample
		}
		name := bbredis.ConfigNames[g.config.next]
		rep, err := c.Do("CONFIG", "GET", name)
		if err != nil {
			g.lastExtra["config"] = now
			g.readFailed("config", err)
			return
		}
		if v, ok := bbredis.ConfigValue(rep, name); ok {
			g.config.values[name] = v
		}
		g.config.next++
	}
	g.config.done = true
	g.lastExtra["config"] = now
	nums, words := bbredis.ConfigFigures(g.config.values)
	for k, v := range nums {
		out.Numbers[k] = v
	}
	for k, v := range words {
		out.Words[k] = v
	}
}

// dataFiles records the size and age of the RDB snapshot and the append-only files. Only their size and time are asked
// for; no file is opened and no name or path is kept.
//
// The paths come from the server, so they are not trusted: a program that is not the Redis service gets nothing looked at
// (the same check that guards the password), another machine's Redis has no files here, and a path that is not a plain
// local one (a network share, a device path, a link on the way) is never touched, since touching a share would sign the
// recorder's account in to whoever named it.
func (g *redisGroup) dataFiles(c *bbredis.Client, now time.Time, out *RedisGroup) {
	v := g.config.values
	say := func(state string) { out.Words["data_files"] = state }
	if g.remote != nil || bbredis.ListenerCheck(c, g.cfg.RedisPort()) != nil {
		say(redisFilesSkipped)
		return
	}
	dir, ok := localDir(v["dir"])
	if !ok {
		say(redisFilesSkipped)
		return
	}
	state := redisFilesNotFound
	note := func(err error) {
		if errors.Is(err, fs.ErrPermission) {
			state = redisFilesDenied
		}
	}
	add := func(kind string, size int64, mod time.Time) {
		out.Numbers[kind+"_file_bytes"] = float64(size)
		out.Numbers[kind+"_file_age_sec"] = max(0, now.Sub(mod).Seconds())
		state = redisFilesOK
	}
	if name := v["dbfilename"]; plainName(name) {
		if fi, err := os.Lstat(filepath.Join(dir, name)); err != nil {
			note(err)
		} else if fi.Mode().IsRegular() {
			add("rdb", fi.Size(), fi.ModTime())
		}
	}
	if v["appendonly"] == "yes" {
		// Redis 7 keeps a folder of files; older servers one file.
		if sub := v["appenddirname"]; plainName(sub) {
			aofDir := filepath.Join(dir, sub)
			if fi, err := os.Lstat(aofDir); err != nil {
				note(err)
			} else if fi.IsDir() {
				var size int64
				var newest time.Time
				if err := eachEntry(aofDir, redisMaxAOF, func(e fs.DirEntry) {
					if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
						size += info.Size()
						if info.ModTime().After(newest) {
							newest = info.ModTime()
						}
					}
				}); err != nil {
					note(err)
				} else if !newest.IsZero() {
					add("aof", size, newest)
				}
			}
		} else if name := v["appendfilename"]; plainName(name) {
			if fi, err := os.Lstat(filepath.Join(dir, name)); err != nil {
				note(err)
			} else if fi.Mode().IsRegular() {
				add("aof", fi.Size(), fi.ModTime())
			}
		}
	}
	say(state)
}

func eachEntry(dir string, most int, f func(fs.DirEntry)) error {
	d, err := os.Open(dir) //nolint:gosec // a folder checked by localDir; only its listing is read
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	entries, err := d.ReadDir(most)
	for _, e := range entries {
		f(e)
	}
	if len(entries) > 0 {
		return nil
	}
	if errors.Is(err, fs.ErrPermission) {
		return err
	}
	return nil
}

// plainName says whether a setting is one file name, with no folder in it.
func plainName(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\:\x00")
}

// localDir accepts an absolute folder of this machine with no link anywhere on the way. On Windows that is a drive-letter
// path: a share (\\server\...), a device path and a relative path are refused.
func localDir(s string) (string, bool) {
	if s == "" || strings.ContainsRune(s, 0) || strings.HasPrefix(s, `\\`) || strings.HasPrefix(s, "//") || !filepath.IsAbs(s) {
		return "", false
	}
	p := filepath.Clean(s)
	if runtime.GOOS == "windows" && len(filepath.VolumeName(p)) != 2 {
		return "", false
	}
	// Each step from the root down, so no link is ever followed.
	root := filepath.VolumeName(p) + string(filepath.Separator)
	at := root
	for _, part := range strings.Split(strings.TrimPrefix(p, root), string(filepath.Separator)) {
		if part == "" {
			continue
		}
		at = filepath.Join(at, part)
		fi, err := os.Lstat(at)
		if errors.Is(err, fs.ErrPermission) {
			return p, true // the file check that follows reports it
		}
		if err != nil || !fi.IsDir() {
			return "", false
		}
	}
	return p, true
}
