package blackbox

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PlatformFacts is batch D, BL-1673 of the server facts: what the server runs on, the limits of the watched programs
// that can be read, and counts of the Windows events that go with a pause or a maintenance of the machine. No serial
// number, UUID, asset tag or instance id is kept, and nothing is asked over the network.
type PlatformFacts struct {
	// Hypervisor is the CPUID hypervisor bit; absent when the processor could not be asked.
	Hypervisor       *bool  `json:"hypervisor,omitempty"`
	HypervisorVendor string `json:"hypervisorVendor,omitempty"` // vmware, hyper-v, kvm, qemu, xen, virtualbox, parallels, other
	// HostPartition: Hyper-V answers, but this Windows owns the machine (a Hyper-V host, or virtualization security).
	HostPartition bool           `json:"hostPartition,omitempty"`
	Platform      string         `json:"platform,omitempty"` // from SMBIOS: aws, gcp, azure, vmware, hyper-v, kvm, qemu, xen, virtualbox, parallels, physical
	Container     bool           `json:"container,omitempty"`
	Watched       []WatchedLimit `json:"watched,omitempty"`
	Events        []EventTally   `json:"events,omitempty"` // last 24 hours; a kind with none is left out
}

// WatchedLimit is what limits one watched program. Windows lets a process ask whether another one is in a job object,
// but not what that job's limits are; the limits below are the ones configured for an IIS application pool.
type WatchedLimit struct {
	Target           string  `json:"target"` // "pool:<name>" or "svc:<name>"
	InJob            bool    `json:"inJob,omitempty"`
	CPULimitPct      float64 `json:"cpuLimitPct,omitempty"`
	CPUAction        string  `json:"cpuAction,omitempty"`
	RecyclePrivateMB int64   `json:"recyclePrivateMB,omitempty"`
	RecycleVirtualMB int64   `json:"recycleVirtualMB,omitempty"`
}

// EventTally is how many events of one fixed kind the last 24 hours hold and when the newest was. No event text.
type EventTally struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"` // stops at maxEventTally
	Last  string `json:"last,omitempty"`
}

const (
	maxWatchedLimits = 16
	maxEventKinds    = 8
	maxEventTally    = 200
)

// platformEvents is the fixed list of maintenance and freeze signals: the channel, the XPath term and the kind.
var platformEvents = []struct{ kind, channel, term string }{
	{"clock-step", "System", `Provider[@Name='Microsoft-Windows-Kernel-General'] and EventID=1`},
	{"storage-reset", "System", `Provider[@Name='storahci' or @Name='stornvme' or @Name='storvsc' or @Name='vioscsi' or @Name='viostor' or @Name='pvscsi' or @Name='LSI_SAS' or @Name='xenvbd'] and EventID=129`},
	{"io-retry", "System", `Provider[@Name='disk'] and EventID=153`},
	{"unexpected-restart", "System", `Provider[@Name='Microsoft-Windows-Kernel-Power'] and EventID=41`},
	{"sleep", "System", `Provider[@Name='Microsoft-Windows-Kernel-Power'] and EventID=42`},
	{"unexpected-shutdown", "System", `Provider[@Name='EventLog'] and EventID=6008`},
	{"sql-io-frozen", "Application", `EventID=3197`}, // SQL Server: "I/O is frozen on database", a snapshot or backup stun
}

// recentEventQuery is the XPath for one term inside the last 24 hours.
func recentEventQuery(term string) string {
	return `*[System[` + term + ` and TimeCreated[timediff(@SystemTime) <= 86400000]]]`
}

// factsWatchedLimits fills the limits of the watched programs; Windows sets it.
var factsWatchedLimits = func(*PlatformFacts, []ResolvedTarget) {}

// hypervisorVendor turns the 12 characters of CPUID leaf 0x40000000 into a fixed word.
func hypervisorVendor(sig string) string {
	switch strings.TrimRight(sig, "\x00") {
	case "":
		return ""
	case "VMwareVMware":
		return "vmware"
	case "Microsoft Hv":
		return "hyper-v"
	case "KVMKVMKVM":
		return "kvm"
	case "XenVMMXenVMM":
		return "xen"
	case "VBoxVBoxVBox":
		return "virtualbox"
	case "TCGTCGTCGTCG":
		return "qemu"
	case "prl hyperv", " lrpepyh  vr", " lrpepyh vr":
		return "parallels"
	}
	return "other"
}

// smbiosPlatform names the platform from the system maker, product and BIOS version texts and the Azure mark.
func smbiosPlatform(maker, product, bios string, azure bool) string {
	m, p, b := strings.ToLower(maker), strings.ToLower(product), strings.ToLower(bios)
	switch {
	case azure:
		return "azure"
	case strings.Contains(m, "amazon") || strings.Contains(b, "amazon"):
		return "aws"
	case strings.Contains(p, "google compute") || m == "google":
		return "gcp"
	case strings.Contains(m, "vmware"):
		return "vmware"
	case strings.Contains(m, "microsoft") && strings.Contains(p, "virtual machine"):
		return "hyper-v"
	case strings.Contains(m, "innotek") || strings.Contains(p, "virtualbox"):
		return "virtualbox"
	case strings.Contains(m, "xen") || strings.Contains(p, "hvm domu"):
		return "xen"
	case strings.Contains(p, "kvm"):
		return "kvm"
	case strings.Contains(m, "qemu"):
		return "qemu"
	case strings.Contains(m, "parallels"):
		return "parallels"
	case m == "" && p == "":
		return ""
	}
	return "physical"
}

// azureAssetTag is the chassis asset tag every Azure machine carries. It is the same public constant everywhere.
const azureAssetTag = "7783-7084-3265-9085-8269-3286-77"

// smbiosHasAzureTag looks for the Azure mark in the chassis structure (type 3) of a raw SMBIOS table. It only compares;
// no string of the table is returned.
func smbiosHasAzureTag(table []byte) bool {
	for i := 0; i+4 <= len(table); {
		typ, length := table[i], int(table[i+1])
		if length < 4 || i+length > len(table) {
			return false
		}
		end := bytes.Index(table[i+length:], []byte{0, 0})
		if end < 0 {
			return false
		}
		if typ == 3 && length > 8 {
			strs := bytes.Split(table[i+length:i+length+end], []byte{0})
			if n := int(table[i+8]); n > 0 && n <= len(strs) {
				return string(strs[n-1]) == azureAssetTag
			}
		}
		i += length + end + 2
	}
	return false
}

// iisPoolLimits reads the configured CPU and recycle memory limits of every application pool, with the pool defaults
// applied, by lower-case pool name. Nothing else of the file is read.
func iisPoolLimits(data []byte) map[string]WatchedLimit {
	type pool struct {
		Name string `xml:"name,attr"`
		CPU  struct {
			Limit  string `xml:"limit,attr"`
			Action string `xml:"action,attr"`
		} `xml:"cpu"`
		Restart struct {
			Private string `xml:"privateMemory,attr"`
			Virtual string `xml:"memory,attr"`
		} `xml:"recycling>periodicRestart"`
	}
	var doc struct {
		Defaults pool   `xml:"system.applicationHost>applicationPools>applicationPoolDefaults"`
		Pools    []pool `xml:"system.applicationHost>applicationPools>add"`
	}
	if xml.Unmarshal(data, &doc) != nil {
		return nil
	}
	pick := func(own, def string) string {
		if own != "" {
			return own
		}
		return def
	}
	out := map[string]WatchedLimit{}
	for _, p := range doc.Pools {
		var l WatchedLimit
		// The CPU limit is in thousandths of a percent.
		if n, err := strconv.ParseInt(pick(p.CPU.Limit, doc.Defaults.CPU.Limit), 10, 64); err == nil && n > 0 {
			l.CPULimitPct = float64(n) / 1000
			l.CPUAction = pick(pick(p.CPU.Action, doc.Defaults.CPU.Action), "NoAction")
		}
		if n, err := strconv.ParseInt(pick(p.Restart.Private, doc.Defaults.Restart.Private), 10, 64); err == nil && n > 0 {
			l.RecyclePrivateMB = n / 1024
		}
		if n, err := strconv.ParseInt(pick(p.Restart.Virtual, doc.Defaults.Restart.Virtual), 10, 64); err == nil && n > 0 {
			l.RecycleVirtualMB = n / 1024
		}
		out[strings.ToLower(p.Name)] = l
	}
	return out
}

var (
	platformWords   = []string{"aws", "gcp", "azure", "vmware", "hyper-v", "kvm", "qemu", "xen", "virtualbox", "parallels", "physical", "other"}
	cpuActionWords  = []string{"NoAction", "KillW3wp", "Throttle", "ThrottleUnderLoad"}
	eventKindShape  = regexp.MustCompile(`^[a-z0-9\-]{1,32}$`)
	watchedKeyShape = regexp.MustCompile(`^(pool|svc):[^\x00-\x1f"<>\\]{1,64}$`)
)

func oneOf(s string, allowed []string) string {
	if slices.Contains(allowed, s) {
		return s
	}
	return ""
}

func boundTallies(in []EventTally) []EventTally {
	var out []EventTally
	for _, e := range in {
		if len(out) == maxEventKinds || !eventKindShape.MatchString(e.Kind) || e.Count <= 0 {
			continue
		}
		e.Count = min(e.Count, maxEventTally)
		if _, err := time.Parse(time.RFC3339, e.Last); err != nil {
			e.Last = ""
		}
		out = append(out, e)
	}
	return out
}

// boundPlatformFacts caps what the platform returned and drops anything that is not of the fixed shapes. It serves
// both the recorder and the reader, because a recording may come from another machine.
func boundPlatformFacts(in *PlatformFacts) *PlatformFacts {
	if in == nil {
		return nil
	}
	out := &PlatformFacts{Hypervisor: in.Hypervisor, HostPartition: in.HostPartition, Container: in.Container,
		HypervisorVendor: oneOf(in.HypervisorVendor, platformWords), Platform: oneOf(in.Platform, platformWords),
		Events: boundTallies(in.Events)}
	watched := slices.Clone(in.Watched)
	sort.SliceStable(watched, func(i, j int) bool { return watched[i].Target < watched[j].Target })
	for _, w := range watched {
		if len(out.Watched) == maxWatchedLimits || !watchedKeyShape.MatchString(w.Target) {
			continue
		}
		if n := len(out.Watched); n > 0 && out.Watched[n-1].Target == w.Target {
			out.Watched[n-1].InJob = out.Watched[n-1].InJob || w.InJob // several workers of one pool
			continue
		}
		w.CPUAction = oneOf(w.CPUAction, cpuActionWords)
		out.Watched = append(out.Watched, w)
	}
	return out
}

// diffPlatform adds the platform differences between two readings. A block that was not read is not a change.
func diffPlatform(add func(what, name, from, to string), a, b *PlatformFacts) {
	if a == nil || b == nil {
		return
	}
	differ := func(what, x, y string) {
		if x != y && x != "" && y != "" {
			add(what, "", x, y)
		}
	}
	differ("platform", a.Platform, b.Platform)
	differ("hypervisor-vendor", a.HypervisorVendor, b.HypervisorVendor)
	differ("container", factsYesNo(a.Container), factsYesNo(b.Container))
	old := map[string]WatchedLimit{}
	for _, w := range a.Watched {
		old[w.Target] = w
	}
	for _, w := range b.Watched {
		if x, ok := old[w.Target]; ok && x != w {
			add("process-limits", w.Target, limitText(x), limitText(w))
		}
	}
	diffTallies(add, "platform-event", a.Events, b.Events)
}

func limitText(w WatchedLimit) string {
	return "job " + factsYesNo(w.InJob) + ", cpu " + strconv.FormatFloat(w.CPULimitPct, 'f', -1, 64) + "% " + w.CPUAction +
		", private " + strconv.FormatInt(w.RecyclePrivateMB, 10) + " MB, virtual " + strconv.FormatInt(w.RecycleVirtualMB, 10) + " MB"
}

// diffTallies reports a kind that has a newer event than the reading before. The count itself falls as old events leave
// the 24 hours, which is no change.
func diffTallies(add func(what, name, from, to string), what string, a, b []EventTally) {
	last := map[string]string{}
	for _, e := range a {
		last[e.Kind] = e.Last
	}
	for _, e := range b {
		if e.Last > last[e.Kind] {
			add(what, e.Kind, last[e.Kind], e.Last)
		}
	}
}
