package blackbox

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBL1673PlatformDetection(t *testing.T) {
	for _, c := range []struct {
		maker, product, bios string
		azure                bool
		want                 string
	}{
		{"Amazon EC2", "m5.large", "1.0", false, "aws"},
		{"Xen", "HVM domU", "4.11.amazon", false, "aws"},
		{"Google", "Google Compute Engine", "Google", false, "gcp"},
		{"Microsoft Corporation", "Virtual Machine", "", true, "azure"},
		{"Microsoft Corporation", "Virtual Machine", "", false, "hyper-v"},
		{"VMware, Inc.", "VMware7,1", "", false, "vmware"},
		{"innotek GmbH", "VirtualBox", "", false, "virtualbox"},
		{"QEMU", "Standard PC", "", false, "qemu"},
		{"Red Hat", "KVM", "", false, "kvm"},
		{"Dell Inc.", "PowerEdge R650", "", false, "physical"},
	} {
		if got := smbiosPlatform(c.maker, c.product, c.bios, c.azure); got != c.want {
			t.Errorf("%s %s = %q, want %q", c.maker, c.product, got, c.want)
		}
	}
	if hypervisorVendor("KVMKVMKVM\x00\x00\x00") != "kvm" || hypervisorVendor("Microsoft Hv") != "hyper-v" || hypervisorVendor("zzz") != "other" {
		t.Error("vendor words")
	}
	// A chassis structure: asset tag is string 1 (offset 8).
	table := append([]byte{3, 9, 0, 0, 0, 0, 0, 0, 1}, []byte(azureAssetTag+"\x00\x00")...)
	if !smbiosHasAzureTag(table) || smbiosHasAzureTag(table[:12]) || smbiosHasAzureTag(nil) {
		t.Error("azure tag")
	}
}

func TestBL1673PoolLimits(t *testing.T) {
	got := iisPoolLimits([]byte(`<configuration><system.applicationHost><applicationPools>
<add name="Payroll"><cpu limit="50000" action="KillW3wp"/><recycling><periodicRestart privateMemory="2097152"/></recycling></add>
<add name="Api"/>
<applicationPoolDefaults><recycling><periodicRestart memory="1048576"/></recycling></applicationPoolDefaults>
</applicationPools></system.applicationHost></configuration>`))
	want := WatchedLimit{CPULimitPct: 50, CPUAction: "KillW3wp", RecyclePrivateMB: 2048, RecycleVirtualMB: 1024}
	if got["payroll"] != want || got["api"] != (WatchedLimit{RecycleVirtualMB: 1024}) {
		t.Fatalf("%+v", got)
	}
}

func TestBL1673PlatformChanges(t *testing.T) {
	read := func(platform, last string, cpu float64) Sample {
		return Sample{T: time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC), Facts: &FactsGroup{Platform: &PlatformFacts{Platform: platform,
			Watched: []WatchedLimit{{Target: "pool:Payroll", CPULimitPct: cpu}},
			Events:  []EventTally{{Kind: "storage-reset", Count: 1, Last: last}}}}}
	}
	v := BuildFactsView([]Sample{read("vmware", "2026-12-29T08:00:00Z", 0), read("aws", "2026-12-29T09:30:00Z", 50)})
	var whats []string
	for _, c := range v.Changes {
		whats = append(whats, c.What)
	}
	if got := strings.Join(whats, ","); got != "platform,process-limits,platform-event" {
		t.Fatal(got)
	}
	if v.Latest.Platform == nil || v.Latest.Platform.Platform != "aws" {
		t.Fatal("latest reading has no platform")
	}
}

// The worst case of batches D and E together must stay under 16 KB.
func TestBL1673And1674WorstCaseSize(t *testing.T) {
	yes := true
	long := strings.Repeat("n", 64)
	stamp := "2026-12-29T10:00:00Z"
	p := &PlatformFacts{Hypervisor: &yes, HypervisorVendor: "virtualbox", HostPartition: true, Platform: "virtualbox", Container: true}
	s := &SecurityFacts{BuiltInAV: &BuiltInAV{Realtime: "off", Tamper: "off", SignatureVersion: "999999.999999.999999.999999",
		SignatureDate: stamp, Exclusions: setFact([]string{"a"})}}
	for i := range 100 {
		id := string(rune('A'+i%26)) + strings.Repeat("x", i/26)
		p.Watched = append(p.Watched, WatchedLimit{Target: "pool:" + id + long[:60-len(id)], InJob: true, CPULimitPct: 99.999,
			CPUAction: "ThrottleUnderLoad", RecyclePrivateMB: 1 << 50, RecycleVirtualMB: 1 << 50})
		p.Events = append(p.Events, EventTally{Kind: "unexpected-shutdown", Count: 1 << 30, Last: stamp})
		s.Events = append(s.Events, EventTally{Kind: "blocked", Count: 1 << 30, Last: stamp})
		s.Services = append(s.Services, SecurityService{Role: "detection-response", State: "start-pending", Start: "disabled"})
		s.Filters = append(s.Filters, SecurityFilter{ID: "filter-0123abcd", Class: "activity-monitor"})
	}
	b, err := json.Marshal(boundFacts(&FactsGroup{Platform: p, Security: s}))
	if err != nil || len(b) >= 16*1024 {
		t.Fatalf("%d bytes, %v", len(b), err)
	}
}
