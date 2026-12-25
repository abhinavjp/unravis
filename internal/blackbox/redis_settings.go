package blackbox

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/iislog"
)

// The slower Redis reads of BL-1381, run after the ones of extra(): at most one per sample, so the older reads keep their
// pace. Settings are read once an hour (CONFIG GET, one fixed name at a time), and the data files, error counts, cluster
// and Sentinel figures once a minute. Every figure goes into Numbers or Words, so it is read back wherever the Redis
// figures are.

const (
	redisConfigGap  = time.Hour
	redisMaxEntries = 1000 // entries looked at in a data or appendonly folder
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
// folder on a local hard drive (a network share or mapped drive, a device path, a link on the way) is never touched, since
// touching a share would sign the recorder's account in to whoever named it. Files are read out of the folder's listing,
// never stat'ed by a path the server chose.
func (g *redisGroup) dataFiles(c *bbredis.Client, now time.Time, out *RedisGroup) {
	v := g.config.values
	say := func(state string) { out.Words["data_files"] = state }
	if g.remote != nil || bbredis.ListenerCheck(c, g.cfg.RedisPort()) != nil {
		say(redisFilesSkipped)
		return
	}
	dir, state := localDir(v["dir"])
	if state != redisFilesOK {
		say(state)
		return
	}
	rdb, aofFile, aofDir := fileName(v["dbfilename"]), "", ""
	if v["appendonly"] == "yes" {
		// Redis 7 keeps a folder of files; older servers one file.
		if aofDir = fileName(v["appenddirname"]); aofDir == "" {
			aofFile = fileName(v["appendfilename"])
		}
	}
	state = redisFilesNotFound
	add := func(kind string, size int64, mod time.Time) {
		out.Numbers[kind+"_file_bytes"] = float64(size)
		out.Numbers[kind+"_file_age_sec"] = max(0, now.Sub(mod).Seconds())
		state = redisFilesOK
	}
	hasAofDir := false
	err := listNoFollow(dir, func(e fs.DirEntry) {
		switch name := e.Name(); name {
		case rdb, aofFile: // a name from the listing is never empty, so an unset one matches nothing
			if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
				kind := "rdb"
				if name == aofFile {
					kind = "aof"
				}
				add(kind, info.Size(), info.ModTime())
			}
		case aofDir:
			hasAofDir = e.Type() == fs.ModeDir
		}
	})
	if err == nil && hasAofDir {
		var size int64
		var newest time.Time
		err = listNoFollow(filepath.Join(dir, aofDir), func(e fs.DirEntry) {
			if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
				size += info.Size()
				if info.ModTime().After(newest) {
					newest = info.ModTime()
				}
			}
		})
		if err == nil && !newest.IsZero() {
			add("aof", size, newest)
		}
	}
	if errors.Is(err, fs.ErrPermission) {
		state = redisFilesDenied
	}
	say(state)
}

// listNoFollow gives f the entries of a folder, opened as itself (a link at its name is refused), up to redisMaxEntries.
func listNoFollow(dir string, f func(fs.DirEntry)) error {
	d, err := iislog.OpenDirShared(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	entries, err := d.ReadDir(redisMaxEntries)
	for _, e := range entries {
		f(e)
	}
	if len(entries) > 0 || errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// fileName is s when it is one plain file name (no folder, no device name such as NUL or COM1), else "".
func fileName(s string) string {
	if s == "." || s == ".." || strings.ContainsAny(s, "/\\:\x00") || !filepath.IsLocal(s) {
		return ""
	}
	return s
}

// localDir accepts an absolute folder on a local hard drive of this machine with no link anywhere on the way. The state it
// answers is redisFilesOK, or why the folder is not looked at. A step that cannot be checked ends it: nothing below is touched.
func localDir(s string) (string, string) {
	if s == "" || strings.ContainsRune(s, 0) || strings.HasPrefix(s, `\\`) || strings.HasPrefix(s, "//") || !filepath.IsAbs(s) {
		return "", redisFilesSkipped
	}
	p := filepath.Clean(s)
	vol := filepath.VolumeName(p)
	if !onLocalDisk(vol) {
		return "", redisFilesSkipped
	}
	// Each step from the root down, so no link is ever followed.
	root := vol + string(filepath.Separator)
	at := root
	for _, part := range strings.Split(strings.TrimPrefix(p, root), string(filepath.Separator)) {
		if part == "" {
			continue
		}
		at = filepath.Join(at, part)
		fi, err := os.Lstat(at)
		switch {
		case errors.Is(err, fs.ErrPermission):
			return "", redisFilesDenied
		case errors.Is(err, fs.ErrNotExist):
			return "", redisFilesNotFound
		case err != nil || !fi.IsDir():
			return "", redisFilesSkipped
		}
	}
	return p, redisFilesOK
}
