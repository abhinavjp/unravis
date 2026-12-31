package blackbox

import (
	"encoding/binary"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// HostFacts is batch A, BL-1670 of the server facts. A field that could not be read is left empty and named in Unread. No server
// name of a time source or proxy, no address of a listener, no serial number and no product key is ever held.
type HostFacts struct {
	CPUModel     string `json:"cpuModel,omitempty"`
	LogicalCPUs  int    `json:"logicalCpus,omitempty"`
	PhysicalCPUs int    `json:"physicalCores,omitempty"`
	Sockets      int    `json:"sockets,omitempty"`
	NUMANodes    int    `json:"numaNodes,omitempty"`
	MemoryBytes  uint64 `json:"memoryBytes,omitempty"`
	BIOSVersion  string `json:"biosVersion,omitempty"`
	BIOSDate     string `json:"biosDate,omitempty"`
	// Licence is one of the licenceWords. GraceDays is what is left of a grace or activation period, LicenceEnds the end of a
	// time-limited licence (RFC 3339).
	Licence     string         `json:"licence,omitempty"`
	GraceDays   int            `json:"graceDays,omitempty"`
	LicenceEnds string         `json:"licenceEnds,omitempty"`
	TimeSource  string         `json:"timeSource,omitempty"` // NT5DS, NTP, NoSync or AllSync
	PowerPlan   string         `json:"powerPlan,omitempty"`  // balanced, high-performance, power-saver, ultimate or custom
	DateFormat  string         `json:"dateFormat,omitempty"` // the short date pattern of the system account
	Decimal     string         `json:"decimalSep,omitempty"`
	ProxySet    *bool          `json:"proxySet,omitempty"` // the WinHTTP (system) proxy
	Listeners   []ListenerFact `json:"listeners,omitempty"`
	// Hosts is how many name entries the hosts file overrides and a keyed fingerprint of them. HostsMatches are the entries for
	// configured dependencies only, scrubbed unless readable names are on. No other entry is kept.
	Hosts        *SetFact     `json:"hosts,omitempty"`
	HostsCount   *int         `json:"hostsEntries,omitempty"`
	HostsMatches []HostsMatch `json:"hostsMatches,omitempty"`

	rawHosts []hostsEntry // from the platform, matched and dropped by finishHostFacts; never serialised
	hostsOK  bool
}

// ListenerFact is one listening TCP port and the program (base name) that owns it.
type ListenerFact struct {
	Port     int    `json:"port"`
	Program  string `json:"program,omitempty"`
	Loopback bool   `json:"loopbackOnly,omitempty"`
}

// HostsMatch is a hosts file entry for a configured dependency.
type HostsMatch struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

type hostsEntry struct{ addr, name string }

const (
	maxFactListeners    = 96
	maxFactHostsMatches = 8
	maxFactProgram      = 40
	maxHostsFileBytes   = 256 << 10
)

// boundHostFacts caps what the platform returned, so a sample cannot grow large.
func boundHostFacts(in *HostFacts) *HostFacts {
	out := *in
	out.CPUModel, out.BIOSVersion, out.BIOSDate = clip(strings.TrimSpace(in.CPUModel)), clip(in.BIOSVersion), clip(in.BIOSDate)
	out.DateFormat, out.Decimal = clip(in.DateFormat), clip(in.Decimal)
	out.Listeners = boundListeners(in.Listeners)
	if len(out.HostsMatches) > maxFactHostsMatches {
		out.HostsMatches = out.HostsMatches[:maxFactHostsMatches]
	}
	out.rawHosts = nil
	return &out
}

// boundListeners merges the rows of one port and program, sorts by port and caps. The cut takes the highest ports, which are
// mostly the ones Windows hands out again at every start.
func boundListeners(in []ListenerFact) []ListenerFact {
	type key struct {
		port int
		prog string
	}
	merged := map[key]bool{} // value: loopback only
	for _, l := range in {
		p := l.Program
		if len(p) > maxFactProgram {
			p = p[:maxFactProgram]
		}
		k := key{l.Port, clip(p)}
		if old, ok := merged[k]; ok {
			merged[k] = old && l.Loopback
		} else {
			merged[k] = l.Loopback
		}
	}
	var out []ListenerFact
	for k, lo := range merged {
		out = append(out, ListenerFact{Port: k.port, Program: k.prog, Loopback: lo})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Program < out[j].Program
	})
	if len(out) > maxFactListeners {
		out = out[:maxFactListeners]
	}
	return out
}

// parseListeners reads a TCP_TABLE_OWNER_PID_LISTENER table. Only the port, the owning process id and whether the local
// address is loopback are taken. A short buffer gives the rows that are whole.
func parseListeners(buf []byte, v6 bool, program func(pid uint32) string) []ListenerFact {
	if len(buf) < 4 {
		return nil
	}
	size, portAt, pidAt := 24, 8, 20
	if v6 {
		size, portAt, pidAt = 56, 20, 52
	}
	n := int(binary.LittleEndian.Uint32(buf))
	var out []ListenerFact
	for i := 0; i < n && 4+(i+1)*size <= len(buf); i++ {
		row := buf[4+i*size:][:size]
		var loop bool
		if v6 {
			loop = row[15] == 1 && !slices.ContainsFunc(row[:15], func(b byte) bool { return b != 0 })
		} else {
			loop = row[4] == 127
		}
		out = append(out, ListenerFact{Port: int(binary.BigEndian.Uint16(row[portAt:])), Program: program(binary.LittleEndian.Uint32(row[pidAt:])), Loopback: loop})
	}
	return out
}

// parseProcessorInfo counts cores, packages, NUMA nodes and logical processors in a GetLogicalProcessorInformationEx(all) buffer.
func parseProcessorInfo(buf []byte) (logical, cores, sockets, numa int) {
	for len(buf) >= 8 {
		rel, size := binary.LittleEndian.Uint32(buf), int(binary.LittleEndian.Uint32(buf[4:]))
		if size < 8 || size > len(buf) {
			break
		}
		rec := buf[:size]
		switch rel {
		case 0: // core
			cores++
		case 1: // NUMA node
			numa++
		case 3: // package
			sockets++
		case 4: // group: ActiveGroupCount at 10, 48-byte PROCESSOR_GROUP_INFO from 32, its active count at 1
			if size >= 12 {
				for i := 0; i < int(binary.LittleEndian.Uint16(rec[10:])) && 32+(i+1)*48 <= size; i++ {
					logical += int(rec[32+i*48+1])
				}
			}
		}
		buf = buf[size:]
	}
	return
}

// licenceWords are the SL_LICENSING_STATUS states of Windows.
var licenceWords = []string{"unlicensed", "licensed", "initial-grace", "tolerance-grace", "non-genuine-grace", "notification", "extended-grace"}

// parseLicence reads count SL_LICENSING_STATUS records (40 bytes each). Windows returns one per edition it knows; the licensed one
// wins, else any that is not plain unlicensed. ends is the validity end as a FILETIME, 0 when none.
func parseLicence(buf []byte, count int) (state string, graceMinutes uint32, ends uint64, ok bool) {
	best := -1
	for i := 0; i < count && (i+1)*40 <= len(buf); i++ {
		r := buf[i*40:]
		s := int(binary.LittleEndian.Uint32(r[16:]))
		if s >= len(licenceWords) {
			continue
		}
		if best < 0 || (best == 0 && s != 0) || s == 1 {
			best, state, graceMinutes, ends, ok = s, licenceWords[s], binary.LittleEndian.Uint32(r[20:]), binary.LittleEndian.Uint64(r[32:]), true
		}
		if s == 1 {
			break
		}
	}
	return
}

// powerPlanWord names the built-in plans; any other identifier is "custom".
func powerPlanWord(guid string) string {
	switch strings.ToLower(strings.Trim(guid, "{}")) {
	case "":
		return ""
	case "381b4222-f694-41f0-9685-ff5bb260df2e":
		return "balanced"
	case "8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c":
		return "high-performance"
	case "a1841308-3541-4fab-bc81-f71556f20b4a":
		return "power-saver"
	case "e9a42b02-d5df-448d-aa00-03f14749eb61":
		return "ultimate"
	}
	return "custom"
}

// parseHosts lists the name entries of a hosts file.
func parseHosts(data []byte) []hostsEntry {
	var out []hostsEntry
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		line, _, _ = strings.Cut(line, "#")
		f := strings.Fields(line)
		for i := 1; i < len(f); i++ {
			out = append(out, hostsEntry{addr: f[0], name: strings.ToLower(f[i])})
		}
	}
	return out
}

// factsKeyDir is the folder of the scrub key: the recorder's locked program folder, the same one the connection checks use.
var factsKeyDir = func() (string, error) { return OSEnv{}.ProgramDir() }

// openScrubber is the installation's Scrubber; nil (which hides values) when the key cannot be read, or would end up in the
// recordings folder, which is copied, bundled and pulled.
func openScrubber(cfg Config) *Scrubber {
	dir, err := factsKeyDir()
	if err != nil || dir == "" {
		return nil
	}
	if rel, err := filepath.Rel(cfg.Folder, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil
	}
	s, err := LoadScrubber(dir, cfg.Privacy != nil && cfg.Privacy.ShowNames)
	if err != nil {
		return nil
	}
	return s
}

// configuredDependencies is the host names of the dependencies an administrator set up (probeDeps), for matching only.
var configuredDependencies = func(cfg Config) []string {
	deps, _ := probeDeps(cfg)
	var out []string
	for _, d := range deps {
		out = append(out, d.host)
	}
	return out
}

// finishHostFacts turns the raw hosts entries into the count, the keyed fingerprint and the matches, then drops them.
func finishHostFacts(f *FactsGroup, cfg Config) {
	if f == nil || f.Host == nil || !f.Host.hostsOK {
		return
	}
	h := f.Host
	entries := h.rawHosts
	h.rawHosts = nil
	n := len(entries)
	h.HostsCount = &n
	if n == 0 {
		return
	}
	s := openScrubber(cfg)
	if s == nil {
		f.Unread = append(f.Unread, "hosts: no key")
	} else {
		lines := make([]string, n)
		for i, e := range entries {
			lines[i] = e.addr + " " + e.name
		}
		sort.Strings(lines)
		hashed := &Scrubber{key: s.key} // the fingerprint is keyed whatever the display setting
		h.Hosts = &SetFact{Count: n, Hash: strings.TrimPrefix(hashed.Name(strings.Join(lines, "\n")), "h:")}
	}
	deps := configuredDependencies(cfg)
	seen := map[HostsMatch]bool{}
	for _, e := range entries {
		if !slices.ContainsFunc(deps, func(d string) bool {
			return strings.EqualFold(strings.TrimSuffix(d, "."), strings.TrimSuffix(e.name, "."))
		}) {
			continue
		}
		m := HostsMatch{Name: s.Name(e.name), Address: s.Name(e.addr)}
		if !seen[m] && len(h.HostsMatches) < maxFactHostsMatches {
			seen[m] = true
			h.HostsMatches = append(h.HostsMatches, m)
		}
	}
}

// --- the reader's side ---

var (
	factsHostShape = regexp.MustCompile(`^[^\x00-\x1f<>"\\]{1,128}$`)
	factsDepShape  = regexp.MustCompile(`^[A-Za-z0-9._:%\-]{1,128}$`)
)

func factsHostText(s string) string {
	if factsHostShape.MatchString(s) {
		return s
	}
	return ""
}

func factsStamp(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// normHost re-checks a block that may come from another machine: words are closed, text has the shape of what it names.
func normHost(in *HostFacts) *HostFacts {
	if in == nil {
		return nil
	}
	out := &HostFacts{CPUModel: factsHostText(in.CPUModel), BIOSVersion: factsHostText(in.BIOSVersion), BIOSDate: factsHostText(in.BIOSDate),
		DateFormat: factsHostText(in.DateFormat), Decimal: factsHostText(in.Decimal), ProxySet: in.ProxySet,
		LogicalCPUs: max(in.LogicalCPUs, 0), PhysicalCPUs: max(in.PhysicalCPUs, 0), Sockets: max(in.Sockets, 0), NUMANodes: max(in.NUMANodes, 0),
		MemoryBytes: in.MemoryBytes, GraceDays: max(in.GraceDays, 0), Hosts: normSet(in.Hosts), HostsCount: in.HostsCount}
	if slices.Contains(licenceWords, in.Licence) {
		out.Licence = in.Licence
	}
	out.LicenceEnds = factsStamp(in.LicenceEnds)
	if slices.Contains([]string{"NT5DS", "NTP", "NoSync", "AllSync"}, in.TimeSource) {
		out.TimeSource = in.TimeSource
	}
	if slices.Contains([]string{"balanced", "high-performance", "power-saver", "ultimate", "custom"}, in.PowerPlan) {
		out.PowerPlan = in.PowerPlan
	}
	for _, l := range boundListeners(in.Listeners) {
		if l.Port > 0 && l.Port < 65536 {
			l.Program = factsHostText(l.Program)
			out.Listeners = append(out.Listeners, l)
		}
	}
	for _, m := range in.HostsMatches {
		if factsDepShape.MatchString(m.Name) && factsDepShape.MatchString(m.Address) && len(out.HostsMatches) < maxFactHostsMatches {
			out.HostsMatches = append(out.HostsMatches, m)
		}
	}
	return out
}

func diffHost(add func(what, name, from, to string), a, b *HostFacts, aUnread, bUnread []string) {
	if a == nil || b == nil {
		return
	}
	// A value one side did not read is not a change.
	text := func(what, x, y string) {
		if x != "" && y != "" && x != y {
			add(what, "", x, y)
		}
	}
	cpu := func(h *HostFacts) string {
		if h.LogicalCPUs == 0 {
			return ""
		}
		return strconv.Itoa(h.Sockets) + " sockets, " + strconv.Itoa(h.PhysicalCPUs) + " cores, " + strconv.Itoa(h.LogicalCPUs) + " logical, " + strconv.Itoa(h.NUMANodes) + " numa"
	}
	text("cpu-model", a.CPUModel, b.CPUModel)
	text("cpu-count", cpu(a), cpu(b))
	// The memory Windows sees can move by a few pages between starts: whole mebibytes only, and at least 16 of them.
	if x, y := int64(a.MemoryBytes>>20), int64(b.MemoryBytes>>20); x > 0 && y > 0 && (x-y >= 16 || y-x >= 16) {
		add("memory", "", strconv.FormatInt(x, 10)+" MB", strconv.FormatInt(y, 10)+" MB")
	}
	text("bios", strings.TrimSpace(a.BIOSVersion+" "+a.BIOSDate), strings.TrimSpace(b.BIOSVersion+" "+b.BIOSDate))
	text("licence", a.Licence, b.Licence)
	text("time-source", a.TimeSource, b.TimeSource)
	text("power-plan", a.PowerPlan, b.PowerPlan)
	text("date-format", a.DateFormat, b.DateFormat)
	text("decimal-separator", a.Decimal, b.Decimal)
	if a.ProxySet != nil && b.ProxySet != nil && *a.ProxySet != *b.ProxySet {
		add("system-proxy", "", factsYesNo(*a.ProxySet), factsYesNo(*b.ProxySet))
	}
	if a.HostsCount != nil && b.HostsCount != nil {
		switch {
		case a.Hosts != nil && b.Hosts != nil && *a.Hosts != *b.Hosts:
			add("hosts-file", "", factsSetText(a.Hosts), factsSetText(b.Hosts))
		case *a.HostsCount != *b.HostsCount:
			add("hosts-file", "", strconv.Itoa(*a.HostsCount), strconv.Itoa(*b.HostsCount))
		}
		am, bm := map[string]bool{}, map[string]bool{}
		for _, m := range a.HostsMatches {
			am[m.Name+" "+m.Address] = true
		}
		for _, m := range b.HostsMatches {
			bm[m.Name+" "+m.Address] = true
			if !am[m.Name+" "+m.Address] {
				add("hosts-match-added", m.Name, "", m.Address)
			}
		}
		for _, m := range a.HostsMatches {
			if !bm[m.Name+" "+m.Address] {
				add("hosts-match-removed", m.Name, m.Address, "")
			}
		}
	}
	diffListeners(add, a.Listeners, b.Listeners, aUnread, bUnread)
}

func diffListeners(add func(what, name, from, to string), a, b []ListenerFact, aUnread, bUnread []string) {
	if len(a) == 0 || len(b) == 0 || slices.Contains(aUnread, "listeners") || slices.Contains(bUnread, "listeners") {
		return
	}
	byPort := func(l []ListenerFact) map[int]string {
		m := map[int]string{}
		for _, x := range l { // sorted by port, then program
			p := x.Program
			if p == "" {
				p = "unknown"
			}
			if old, ok := m[x.Port]; ok {
				p = old + "+" + p
			}
			m[x.Port] = p
		}
		return m
	}
	x, y := byPort(a), byPort(b)
	// A full list is cut at its highest ports, so only ports below both cuts can be called added or removed.
	limit := 65536
	for _, l := range [][]ListenerFact{a, b} {
		if len(l) >= maxFactListeners {
			limit = min(limit, l[len(l)-1].Port)
		}
	}
	var ports []int
	for p := range x {
		ports = append(ports, p)
	}
	for p := range y {
		if _, ok := x[p]; !ok {
			ports = append(ports, p)
		}
	}
	sort.Ints(ports)
	for _, p := range ports {
		if p >= limit {
			break
		}
		name := strconv.Itoa(p)
		switch from, to := x[p], y[p]; {
		case from == "":
			add("listener-added", name, "", to)
		case to == "":
			add("listener-removed", name, from, "")
		case from != to:
			add("listener-program", name, from, to)
		}
	}
}
