package blackbox

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Discovery of the log sources of this server (see sources_types.go and docs/blackbox/SOURCES-MANIFEST.md).
// Pure Go: every read of the machine goes through SourcesEnv, so a test gives a fake and runs on any OS.

// scanLimit is maxSourceScan as a variable so a test can lower it.
var scanLimit = maxSourceScan

const (
	maxIISConfigBytes = 4 << 20
	maxRedisConfBytes = 64 << 10
	maxRedisConfs     = 8
	defaultIISLogDir  = `%SystemDrive%\inetpub\logs\LogFiles`
	appLogPattern     = "*.log|*.txt|*.json|*.ndjson"
)

// DiscoverSources builds the sources document. It never fails: what cannot be found is left out.
func DiscoverSources(env SourcesEnv, cfg Config, host, version string, now time.Time) SourcesDoc {
	getenv := sourcesGetenv(env)
	windir := sourcesWindir(getenv)

	var list []SourceEntry

	// Recordings of this Blackbox.
	recDir := ""
	if f := strings.TrimSpace(cfg.Folder); f != "" {
		recDir = strings.TrimRight(strings.ReplaceAll(f, "/", `\`), `\`)
		list = append(list, SourceEntry{
			ID: "recordings", Kind: SourceRecordings, Label: "Blackbox recordings",
			Dir: recDir, Pattern: "bb-*.ndjson", Origin: "settings",
		})
	}

	list = append(list, iisSources(env, getenv, windir)...)

	list = append(list, SourceEntry{
		ID: "httperr", Kind: SourceHTTPErr, Label: "HTTP.sys error log",
		Dir: windir + `\System32\LogFiles\HTTPERR`, Pattern: "httperr*.log", Origin: "default",
	})

	list = append(list, sqlSources(env)...)
	list = append(list, redisSources(env)...)

	for _, ch := range []string{"Application", "System"} {
		list = append(list, SourceEntry{
			ID: "evt." + strings.ToLower(ch), Kind: SourceWinEvents, Label: "Windows event log " + ch,
			Dir: windir + `\System32\winevt\Logs`, Pattern: ch + ".evtx", Channel: ch, Origin: "default",
		})
	}

	// App folders from the settings: only those no other entry already covers.
	covered := map[string]bool{}
	if recDir != "" {
		covered[strings.ToLower(recDir)] = true
	}
	for _, e := range list {
		switch e.Kind {
		case SourceIIS, SourceHTTPErr, SourceRedis, SourceSQL:
			covered[strings.ToLower(e.Dir)] = true
		}
	}
	n := 0
	for _, p := range cfg.LogPaths {
		d, ok := cleanLocalDir(p)
		if !ok || covered[strings.ToLower(d)] || holdsCovered(covered, d) {
			continue
		}
		covered[strings.ToLower(d)] = true
		n++
		list = append(list, SourceEntry{
			ID: "app." + strconv.Itoa(n), Kind: SourceApp, Label: "Log folder from Blackbox settings",
			Dir: d, Pattern: appLogPattern, Origin: "settings",
		})
	}

	// Look at each folder, drop the defaults that are not there, keep the first of a repeated ID.
	seen := map[string]bool{}
	out := make([]SourceEntry, 0, len(list))
	for _, e := range list {
		if seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		scanSource(env, &e)
		if e.Origin == "default" && e.Err == "not-found" {
			continue
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if len(out) > maxSourceEntries {
		out = out[:maxSourceEntries]
	}

	return SourcesDoc{
		Schema:    SourcesSchema,
		Host:      host,
		Version:   version,
		Generated: now.UTC(),
		Sources:   out,
	}
}

// sourcesGetenv reads an environment variable through env, trying the name as given, in lower case and in upper case.
func sourcesGetenv(env SourcesEnv) func(string) string {
	return func(name string) string {
		if env.Getenv == nil {
			return ""
		}
		for _, n := range []string{name, strings.ToLower(name), strings.ToUpper(name)} {
			if v := env.Getenv(n); v != "" {
				return v
			}
		}
		return ""
	}
}

// sourcesWindir is the Windows folder: %windir% when it is a local drive path, else C:\Windows.
func sourcesWindir(getenv func(string) string) string {
	if windir, ok := cleanLocalDir(getenv("windir")); ok {
		return windir
	}
	return `C:\Windows`
}

// holdsCovered reports whether a folder already listed lies below d. The IIS root LogFiles holds only W3SVC<id> folders,
// each listed on its own, so the root itself would show 0 files and mislead.
func holdsCovered(covered map[string]bool, d string) bool {
	p := strings.ToLower(d) + `\`
	for k := range covered {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return false
}

// scanSource lists one folder (no recursion) and fills in the counts and the error word.
func scanSource(env SourcesEnv, e *SourceEntry) {
	if env.ReadDir == nil {
		e.Err = "error"
		return
	}
	entries, err := env.ReadDir(e.Dir)
	switch {
	case err == nil:
		e.Exists, e.Readable = true, true
	case errors.Is(err, fs.ErrNotExist):
		e.Err = "not-found"
		return
	case errors.Is(err, fs.ErrPermission):
		e.Exists = true
		e.Err = "access-denied"
		return
	default:
		e.Err = "error"
		return
	}

	if len(entries) > scanLimit {
		entries = entries[:scanLimit]
		e.Truncated = true
	}
	pats := strings.Split(strings.ToLower(e.Pattern), "|")
	for _, de := range entries {
		if de == nil || !de.Type().IsRegular() {
			continue
		}
		if !matchAny(pats, strings.ToLower(de.Name())) {
			continue
		}
		info, err := de.Info()
		if err != nil || info == nil {
			continue
		}
		e.Files++
		e.Bytes += info.Size()
		if t := info.ModTime().Unix(); t > e.Newest {
			e.Newest = t
		}
	}
}

func matchAny(pats []string, name string) bool {
	for _, p := range pats {
		if ok, err := path.Match(p, name); err == nil && ok {
			return true
		}
	}
	return false
}

// cleanLocalDir returns s as a plain absolute local path (X:\a\b, backslashes, no trailing one), or false for
// anything else: UNC, relative, "..", control or wildcard characters.
func cleanLocalDir(s string) (string, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "/", `\`))
	if strings.HasPrefix(s, `\\`) || len(s) < 3 || s[1] != ':' || s[2] != '\\' {
		return "", false
	}
	c := s[0]
	if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || strings.IndexByte(`<>"|?*`, s[i]) >= 0 || (s[i] == ':' && i != 1) {
			return "", false
		}
	}
	var parts []string
	for _, seg := range strings.Split(s[3:], `\`) {
		switch seg {
		case "", ".":
		case "..":
			return "", false
		default:
			parts = append(parts, seg)
		}
	}
	if len(parts) == 0 {
		return s[:2] + `\`, true
	}
	return s[:2] + `\` + strings.Join(parts, `\`), true
}

// expandVars replaces %NAME% with its value. An unknown or empty variable, or a lone %, fails.
func expandVars(s string, getenv func(string) string) (string, bool) {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '%')
		if i < 0 {
			b.WriteString(s)
			return b.String(), true
		}
		b.WriteString(s[:i])
		rest := s[i+1:]
		j := strings.IndexByte(rest, '%')
		if j <= 0 {
			return "", false
		}
		v := getenv(rest[:j])
		if v == "" {
			return "", false
		}
		b.WriteString(v)
		s = rest[j+1:]
	}
}

func resolveDir(s string, getenv func(string) string) (string, bool) {
	x, ok := expandVars(s, getenv)
	if !ok {
		return "", false
	}
	return cleanLocalDir(x)
}

// dirAndBase splits a backslash path.
func dirAndBase(p string) (string, string) {
	i := strings.LastIndexByte(p, '\\')
	if i < 0 {
		return "", p
	}
	if i == 2 && len(p) > 2 && p[1] == ':' {
		return p[:3], p[3:]
	}
	return p[:i], p[i+1:]
}

// IIS

type iisLogFile struct {
	Directory string `xml:"directory,attr"`
	Enabled   string `xml:"enabled,attr"`
	Mode      string `xml:"centralLogFileMode,attr"`
	Format    string `xml:"logFormat,attr"`
	Period    string `xml:"period,attr"`
}

type iisCentral struct {
	Directory string `xml:"directory,attr"`
}

type iisApplication struct {
	Pool string `xml:"applicationPool,attr"`
}

type iisSite struct {
	Name         string           `xml:"name,attr"`
	ID           string           `xml:"id,attr"`
	LogFile      iisLogFile       `xml:"logFile"`
	Applications []iisApplication `xml:"application"`
}

type iisConfig struct {
	AppHost struct {
		Sites struct {
			Defaults struct {
				LogFile     iisLogFile     `xml:"logFile"`
				Application iisApplication `xml:"applicationDefaults"`
			} `xml:"siteDefaults"`
			Site []iisSite `xml:"site"`
		} `xml:"sites"`
		Log struct {
			W3C iisCentral `xml:"centralW3CLogFile"`
			Bin iisCentral `xml:"centralBinaryLogFile"`
		} `xml:"log"`
	} `xml:"system.applicationHost"`
}

// PoolSite is one IIS site that uses an app pool: Name is empty when the site has no name of its own, and ID is the numeric site id.
type PoolSite struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

// PoolSites is the bounded, numerically sorted list of IIS sites using one app pool and the count of further sites.
type PoolSites struct {
	Sites []PoolSite
	More  int
}

type iisPoolSites struct {
	names []string
	sites []PoolSite
	more  int
}

// PoolSitesFromConfig parses applicationHost.config bytes and returns each lower-cased app pool's up to three IIS sites
// (in numeric site-id order) and the count of further sites. Returns nil when the config cannot be parsed.
func PoolSitesFromConfig(data []byte) map[string]PoolSites {
	cfg, err := parseIISConfig(data)
	if err != nil {
		return nil
	}
	raw := cfg.queueSites()
	out := make(map[string]PoolSites, len(raw))
	for pool, ps := range raw {
		out[pool] = PoolSites{Sites: slices.Clone(ps.sites), More: ps.more}
	}
	return out
}

// queueSites gives each pool up to three site labels in numeric site order, and the count of all remaining sites.
func (cfg iisConfig) queueSites() map[string]iisPoolSites {
	type siteEntry struct {
		shown string
		site  PoolSite
	}
	sites := cfg.AppHost.Sites
	byPool := make(map[string]map[uint64]siteEntry)
	for _, site := range sites.Site {
		id := strings.TrimSpace(site.ID)
		if !digitsOnly(id) || len(site.Applications) == 0 {
			continue
		}
		number, _ := strconv.ParseUint(id, 10, 64) // digitsOnly allows at most 10 decimal digits
		entry := siteEntry{
			shown: iisSiteShown(id, site.Name),
			site:  PoolSite{Name: iisShownSiteName(id, cleanIISSiteName(site.Name)), ID: strconv.FormatUint(number, 10)},
		}
		for _, app := range site.Applications {
			pool := strings.ToLower(iisInheritedAttr(app.Pool, sites.Defaults.Application.Pool, "DefaultAppPool"))
			if byPool[pool] == nil {
				byPool[pool] = make(map[uint64]siteEntry)
			}
			byPool[pool][number] = entry
		}
	}
	out := make(map[string]iisPoolSites, len(byPool))
	for pool, sites := range byPool {
		numbers := make([]uint64, 0, len(sites))
		for number := range sites {
			numbers = append(numbers, number)
		}
		sort.Slice(numbers, func(i, j int) bool { return numbers[i] < numbers[j] })
		count := min(len(numbers), 3)
		names := make([]string, 0, count)
		poolSites := make([]PoolSite, 0, count)
		for _, number := range numbers[:count] {
			e := sites[number]
			names = append(names, e.shown)
			poolSites = append(poolSites, e.site)
		}
		out[pool] = iisPoolSites{names: names, sites: poolSites, more: len(numbers) - count}
	}
	return out
}

// iisSiteLog is one IIS site's log folder as applicationHost.config gives it. The sources manifest and the iisLog
// recorder group both read it from here, so there is one parser of that file.
type iisSiteLog struct {
	ID         string // the numeric site id, digits only
	Name       string // the site's name in the configuration (the id when it has none)
	Dir        string // <log directory>\W3SVC<id>
	LoggingOff bool   // logFile enabled="false" (the site's own, else siteDefaults')
	// DailyW3C says the site writes W3C logs rolled daily (logFormat W3C, period Daily: the IIS defaults, inherited from
	// siteDefaults when the site does not say). Only those have u_exYYMMDD.log files.
	DailyW3C bool
}

// iisLogLayout is what applicationHost.config says about where request logs go.
type iisLogLayout struct {
	// Central is set when IIS writes one log for all sites (centralW3C or centralBinary mode): there are no per-site
	// folders, and Sites is empty.
	Central *SourceEntry
	Sites   []iisSiteLog
	// Failed says the settings file could not be read or parsed (a sharing violation, a read mid-write, a bad document).
	// The caller must not take the empty Sites as "IIS has no sites". A file that is not there is not a failure: IIS is
	// not installed.
	Failed bool
}

// iisSiteShown is "Shop (W3SVC12)", or "W3SVC12" for a site with no name of its own: the same text the import scan shows.
func iisSiteShown(id, name string) string {
	key := "W3SVC" + strings.TrimLeft(strings.TrimSpace(id), "0")
	if key == "W3SVC" {
		key = "W3SVC0"
	}
	if n := iisShownSiteName(id, cleanIISSiteName(name)); n != "" {
		return n + " (" + key + ")"
	}
	return key
}

func iisSources(env SourcesEnv, getenv func(string) string, windir string) []SourceEntry {
	layout := iisLogLayoutOf(env, getenv, windir)
	if layout.Central != nil {
		return []SourceEntry{*layout.Central}
	}
	var out []SourceEntry
	for _, s := range layout.Sites {
		label := "IIS site " + iisSiteShown(s.ID, s.Name)
		if s.LoggingOff {
			label += " (logging off)"
		}
		out = append(out, SourceEntry{
			ID: "iis.site." + s.ID, Kind: SourceIIS, Label: label,
			Dir: s.Dir, Pattern: "*.log", Origin: "applicationHost.config",
		})
	}
	return out
}

func readIISConfig(env SourcesEnv, windir string) (iisConfig, error) {
	if env.ReadFile == nil {
		return iisConfig{}, fs.ErrNotExist
	}
	data, err := env.ReadFile(windir+`\System32\inetsrv\config\applicationHost.config`, maxIISConfigBytes)
	if err != nil {
		return iisConfig{}, err
	}
	return parseIISConfig(data)
}

func parseIISConfig(data []byte) (iisConfig, error) {
	var cfg iisConfig
	dec := xml.NewDecoder(bytes.NewReader(data))
	// Take any declared encoding as it is; a wrong one shows as a parse error and gives no entries.
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	err := dec.Decode(&cfg)
	return cfg, err
}

// iisLogLayoutOf reads applicationHost.config (at most maxIISConfigBytes) and says where the request logs are. It gives
// the zero value when the file is missing, and the zero value with Failed set when it is there but cannot be read or parsed.
func iisLogLayoutOf(env SourcesEnv, getenv func(string) string, windir string) iisLogLayout {
	cfg, err := readIISConfig(env, windir)
	if err != nil {
		return iisLogLayout{Failed: !errors.Is(err, fs.ErrNotExist)}
	}

	// %SystemDrive% falls back to the drive of windir.
	gv := func(name string) string {
		if v := getenv(name); v != "" {
			return v
		}
		if strings.EqualFold(name, "SystemDrive") && len(windir) >= 2 {
			return windir[:2]
		}
		return ""
	}

	sites := cfg.AppHost.Sites
	defDir := sites.Defaults.LogFile.Directory
	if strings.TrimSpace(defDir) == "" {
		defDir = defaultIISLogDir
	}

	mode := strings.ToLower(strings.TrimSpace(sites.Defaults.LogFile.Mode))
	switch mode {
	case "centralw3c", "centralbinary":
		central := cfg.AppHost.Log.W3C.Directory
		pattern := "*.log"
		if mode == "centralbinary" {
			central = cfg.AppHost.Log.Bin.Directory
			pattern = "*.log|*.ibl"
		}
		if strings.TrimSpace(central) == "" {
			central = defaultIISLogDir
		}
		d, ok := resolveDir(central, gv)
		if !ok {
			return iisLogLayout{}
		}
		return iisLogLayout{Central: &SourceEntry{
			ID: "iis.central", Kind: SourceIIS, Label: "IIS central log",
			Dir: d, Pattern: pattern, Origin: "applicationHost.config",
		}}
	}

	var out []iisSiteLog
	seenDir := map[string]bool{}
	for _, s := range sites.Site {
		id := strings.TrimSpace(s.ID)
		if !allDigits(id) || len(id) > 10 {
			continue
		}
		base := defDir
		if strings.TrimSpace(s.LogFile.Directory) != "" {
			base = s.LogFile.Directory
		}
		d, ok := resolveDir(base, gv)
		if !ok {
			continue
		}
		d += `\W3SVC` + id
		if seenDir[strings.ToLower(d)] {
			continue
		}
		seenDir[strings.ToLower(d)] = true
		name := strings.TrimSpace(s.Name)
		if name == "" {
			name = id
		}
		out = append(out, iisSiteLog{
			ID: id, Name: name, Dir: d,
			LoggingOff: strings.EqualFold(iisInheritedAttr(s.LogFile.Enabled, sites.Defaults.LogFile.Enabled, "true"), "false"),
			DailyW3C: strings.EqualFold(iisInheritedAttr(s.LogFile.Format, sites.Defaults.LogFile.Format, "W3C"), "W3C") &&
				strings.EqualFold(iisInheritedAttr(s.LogFile.Period, sites.Defaults.LogFile.Period, "Daily"), "Daily"),
		})
	}
	return iisLogLayout{Sites: out}
}

// iisInheritedAttr uses the configured value, then the site default, then the built-in IIS default.
func iisInheritedAttr(site, def, fallback string) string {
	if v := strings.TrimSpace(site); v != "" {
		return v
	}
	if v := strings.TrimSpace(def); v != "" {
		return v
	}
	return fallback
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// SQL Server

func sqlSources(env SourcesEnv) []SourceEntry {
	if env.SQLLogs == nil {
		return nil
	}
	var out []SourceEntry
	for _, inst := range env.SQLLogs() {
		lp, ok := cleanLocalDir(inst.LogPath)
		if !ok || strings.TrimSpace(inst.Label) == "" {
			continue
		}
		dir, _ := dirAndBase(lp)
		if dir == "" {
			continue
		}
		out = append(out, SourceEntry{
			ID: "sql." + strings.ToLower(inst.Label), Kind: SourceSQL,
			Label: "SQL Server " + inst.Label + " error log",
			Dir:   dir, Pattern: "ERRORLOG*", Origin: "registry",
		})
	}
	return out
}

// Redis and Memurai

func redisSources(env SourcesEnv) []SourceEntry {
	if env.RedisConfs == nil || env.ReadFile == nil {
		return nil
	}
	confs := env.RedisConfs()
	if len(confs) > maxRedisConfs {
		confs = confs[:maxRedisConfs]
	}
	var out []SourceEntry
	for i, c := range confs {
		conf, ok := cleanLocalDir(c)
		if !ok {
			continue
		}
		data, err := env.ReadFile(conf, maxRedisConfBytes)
		if err != nil {
			continue
		}
		val := redisLogfile(data)
		if val == "" || strings.EqualFold(val, "stdout") {
			continue
		}
		confDir, confBase := dirAndBase(conf)
		val = strings.ReplaceAll(val, "/", `\`)
		if strings.HasPrefix(val, `\`) {
			continue // UNC, or rooted on an unknown drive
		}
		if len(val) < 2 || val[1] != ':' {
			val = confDir + `\` + val // relative to the settings file
		}
		lp, ok := cleanLocalDir(val)
		if !ok {
			continue
		}
		dir, base := dirAndBase(lp)
		if dir == "" || base == "" {
			continue
		}
		out = append(out, SourceEntry{
			ID: "redis." + strconv.Itoa(i+1), Kind: SourceRedis, Label: "Redis log (" + confBase + ")",
			Dir: dir, Pattern: base + "*", Origin: "redis settings",
		})
	}
	return out
}

// redisLogfile returns the value of the last "logfile" line. It looks at no other line, so nothing else of the
// settings (passwords) leaves this function.
func redisLogfile(data []byte) string {
	val := ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		k := strings.IndexAny(line, " \t")
		if k < 0 || !strings.EqualFold(line[:k], "logfile") {
			continue
		}
		val = confValue(strings.TrimSpace(line[k+1:]))
	}
	return val
}

// confValue reads one value: bare, or in "..." or '...' (a backslash before the quote or another backslash
// escapes it inside double quotes, as the Redis settings reader does).
func confValue(s string) string {
	if s == "" {
		return ""
	}
	q := s[0]
	if q != '"' && q != '\'' {
		if i := strings.IndexAny(s, " \t"); i >= 0 {
			return s[:i]
		}
		return s
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			n := s[i+1]
			if (q == '"' && (n == '\\' || n == '"')) || (q == '\'' && n == '\'') {
				b.WriteByte(n)
				i++
				continue
			}
		}
		if c == q {
			break
		}
		b.WriteByte(c)
	}
	return b.String()
}
