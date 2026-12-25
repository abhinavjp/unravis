package blackbox

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	winreg "golang.org/x/sys/windows/registry"

	"api-audit-explorer/internal/iislog"
)

// BL-801: hotfixes, scheduled tasks, firewall rules and DNS settings, read from the registry alone. No process is
// started and nothing is looked up on the network.

const (
	regPackages = `SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\Packages`
	regTasks    = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Schedule\TaskCache\Tasks`
	regFirewall = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\FirewallRules`
	regTCPIP    = `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters`
	// CurrentState of a package that is on the machine: installed, permanent, or still installed until a restart
	// finishes its removal.
	packageInstalled = 112
	packagePermanent = 128
	packageRemoving  = 80
	regTCPIP6        = `SYSTEM\CurrentControlSet\Services\Tcpip6\Parameters`
)

var hotfixPackage = regexp.MustCompile(`(?i)^Package_(?:\d+_)?for_(KB\d{6,8})~`)

func readHostSettingFacts(f *FactsGroup) {
	readIISFacts(f)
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
		rules = slices.DeleteFunc(rules, perUserRule)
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

// readIISFacts fingerprints applicationHost.config. No file means no IIS, which is not a failed read.
func readIISFacts(f *FactsGroup) {
	// With shared configuration the local file is not the one in force: say unread, never a stale fingerprint.
	if redirect, err := readBounded(filepath.Join(os.Getenv("SystemRoot"), `System32\inetsrv\config\redirection.config`), maxRedisConfBytes); err == nil &&
		bytes.Contains(redirect, []byte(`enabled="true"`)) {
		f.Unread = append(f.Unread, "iis config: shared")
		return
	}
	file, err := iislog.OpenShared(filepath.Join(os.Getenv("SystemRoot"), `System32\inetsrv\config\applicationHost.config`))
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var data []byte
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(file, maxIISConfigBytes))
		_ = file.Close()
	}
	var bindings, pools *SetFact
	if err == nil {
		bindings, pools, err = iisConfigFacts(data)
	}
	if err != nil {
		f.Unread = append(f.Unread, "iis config")
		return
	}
	f.IISBindings, f.IISPools = bindings, pools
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
		kb := ""
		if m := hotfixPackage.FindStringSubmatch(n); m != nil {
			kb = strings.ToUpper(m[1])
		} else if strings.HasPrefix(n, "Package_for_") {
			location, _ := regString(winreg.LOCAL_MACHINE, regPackages+`\`+n, "InstallLocation")
			kb = rollupKB(n, location)
		}
		if kb == "" || seen[kb] {
			continue
		}
		if state, ok := regDWord(winreg.LOCAL_MACHINE, regPackages+`\`+n, "CurrentState"); ok && (state == packageInstalled || state == packagePermanent || state == packageRemoving) {
			seen[kb] = true
			out = append(out, kb)
		}
	}
	return out, true
}

// readTaskEntries is one entry per scheduled task outside \Microsoft\: its id and the hash Windows keeps of its
// definition. Windows rewrites its own tasks on a healthy server, so they would show a change nobody made.
func readTaskEntries() ([]string, bool) {
	ids, ok := regSubKeys(regTasks)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		k, err := winreg.OpenKey(winreg.LOCAL_MACHINE, regTasks+`\`+id, winreg.QUERY_VALUE)
		if errors.Is(err, winreg.ErrNotExist) {
			continue // deleted since it was listed
		}
		if err != nil {
			return nil, false
		}
		path, _, pathErr := k.GetStringValue("Path")
		hash, _, hashErr := k.GetBinaryValue("Hash")
		_ = k.Close()
		if pathErr == nil && strings.HasPrefix(strings.ToLower(path), `\microsoft\`) {
			continue
		}
		if hashErr != nil && !errors.Is(hashErr, winreg.ErrNotExist) {
			return nil, false
		}
		out = append(out, id+"="+hex.EncodeToString(hash))
	}
	return out, true
}

// perUserRule says whether a firewall rule belongs to one user. Session hosts add copies of these at every logon.
func perUserRule(rule string) bool {
	return strings.Contains(rule, "|LUOwn=") || strings.Contains(rule, "|LUAuth=")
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
	paths := make([]string, 0, 2*len(ids))
	for _, id := range ids {
		paths = append(paths, regTCPIP+`\Interfaces\`+id)
	}
	if ids6, ok := regSubKeys(regTCPIP6 + `\Interfaces`); ok {
		for _, id := range ids6 {
			paths = append(paths, regTCPIP6+`\Interfaces\`+id)
		}
	}
	for _, path := range paths {
		v, _ := regString(winreg.LOCAL_MACHINE, path, "NameServer")
		if v == "" {
			v, _ = regString(winreg.LOCAL_MACHINE, path, "DhcpNameServer")
		}
		for _, server := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
			out = append(out, path+"="+server)
		}
	}
	return out, true
}
