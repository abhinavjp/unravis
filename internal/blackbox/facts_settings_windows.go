package blackbox

import (
	"encoding/hex"
	"regexp"
	"strings"

	winreg "golang.org/x/sys/windows/registry"
)

// BL-801: hotfixes, scheduled tasks, firewall rules and DNS settings, read from the registry alone. No process is
// started and nothing is looked up on the network.

const (
	regPackages  = `SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\Packages`
	regTasks     = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Schedule\TaskCache\Tasks`
	regFirewall  = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\FirewallRules`
	regTCPIP     = `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters`
	packageReady = 112 // CurrentState of an installed package
)

var hotfixPackage = regexp.MustCompile(`(?i)^Package_(?:\d+_)?for_(KB\d{6,8})~`)

func readHostSettingFacts(f *FactsGroup) {
	unread := func(what string) { f.Unread = append(f.Unread, what) }
	if kbs, ok := readHotfixes(); ok {
		f.Hotfixes = kbs
	} else {
		unread("hotfixes")
	}
	if tasks, ok := readTaskEntries(); ok {
		f.ScheduledTasks = setFact(tasks)
	} else {
		unread("scheduled tasks")
	}
	if rules, ok := readValueEntries(regFirewall); ok {
		f.Firewall = setFact(rules)
	} else {
		unread("firewall")
	}
	if servers, ok := readDNSServers(); ok {
		f.DNS = setFact(servers)
	} else {
		unread("dns")
	}
}

func regSubKeys(path string) ([]string, bool) {
	k, err := winreg.OpenKey(winreg.LOCAL_MACHINE, path, winreg.ENUMERATE_SUB_KEYS|winreg.QUERY_VALUE)
	if err != nil {
		return nil, false
	}
	defer func() { _ = k.Close() }()
	names, err := k.ReadSubKeyNames(-1)
	return names, err == nil
}

func readHotfixes() ([]string, bool) {
	names, ok := regSubKeys(regPackages)
	if !ok {
		return nil, false
	}
	out, seen := []string{}, map[string]bool{}
	for _, n := range names {
		m := hotfixPackage.FindStringSubmatch(n)
		if m == nil {
			continue
		}
		kb := strings.ToUpper(m[1])
		if seen[kb] {
			continue
		}
		if state, ok := regDWord(winreg.LOCAL_MACHINE, regPackages+`\`+n, "CurrentState"); ok && state == packageReady {
			seen[kb] = true
			out = append(out, kb)
		}
	}
	return out, true
}

// readTaskEntries is one entry per scheduled task: its id and the hash Windows keeps of its definition.
func readTaskEntries() ([]string, bool) {
	ids, ok := regSubKeys(regTasks)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		var hash []byte
		if k, err := winreg.OpenKey(winreg.LOCAL_MACHINE, regTasks+`\`+id, winreg.QUERY_VALUE); err == nil {
			hash, _, _ = k.GetBinaryValue("Hash")
			_ = k.Close()
		}
		out = append(out, id+"="+hex.EncodeToString(hash))
	}
	return out, true
}

func readValueEntries(path string) ([]string, bool) {
	k, err := winreg.OpenKey(winreg.LOCAL_MACHINE, path, winreg.QUERY_VALUE)
	if err != nil {
		return nil, false
	}
	defer func() { _ = k.Close() }()
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil, false
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		v, _, err := k.GetStringValue(n)
		if err != nil {
			return nil, false
		}
		out = append(out, n+"="+v)
	}
	return out, true
}

// readDNSServers lists the configured name servers per interface (set by hand, or else handed out by DHCP).
func readDNSServers() ([]string, bool) {
	ids, ok := regSubKeys(regTCPIP + `\Interfaces`)
	if !ok {
		return nil, false
	}
	out := []string{}
	for _, id := range ids {
		path := regTCPIP + `\Interfaces\` + id
		v, _ := regString(winreg.LOCAL_MACHINE, path, "NameServer")
		if v == "" {
			v, _ = regString(winreg.LOCAL_MACHINE, path, "DhcpNameServer")
		}
		for _, server := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
			out = append(out, id+"="+server)
		}
	}
	return out, true
}
