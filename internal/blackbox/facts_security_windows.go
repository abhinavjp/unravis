//go:build windows

package blackbox

import (
	"encoding/binary"
	"errors"
	"strings"

	"golang.org/x/sys/windows"
	winreg "golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// UNVERIFIED on a live server, like the rest of the facts (BL-696). Registry, service manager and event log only.

const (
	regDefender = `SOFTWARE\Microsoft\Windows Defender`
)

// readSecurityFacts reads batch E, BL-1674 into f. Read-only questions only; a question that cannot be answered goes to f.Unread.
func readSecurityFacts(f *FactsGroup) {
	s := &SecurityFacts{}
	var ok bool
	if s.Services, ok = readSecurityServices(); !ok {
		f.Unread = append(f.Unread, "security services")
	}
	if raw, ok := readFilterDrivers(); ok {
		s.Filters = maskFilters(securityKey(), raw)
	} else {
		f.Unread = append(f.Unread, "security filters")
	}
	s.BuiltInAV = readBuiltInAV(s.Services, &f.Unread)
	// 3033 and 3077: a driver or library was refused by the code integrity policy.
	if t, err := tallyEvents("blocked", "Microsoft-Windows-CodeIntegrity/Operational", recentEventQuery("(EventID=3033 or EventID=3077)")); err != nil {
		f.Unread = append(f.Unread, "events code integrity")
	} else if t.Count > 0 {
		s.Events = []EventTally{t}
	}
	f.Security = s
}

// securityKey keys the placeholders and the exclusion fingerprint with the installation's secret scrub key, so neither
// can be reversed by trying known names. nil when there is no key.
func securityKey() []byte {
	dir, err := factsKeyDir()
	if err != nil || dir == "" {
		return nil
	}
	s, err := LoadScrubber(dir, false)
	if err != nil {
		return nil
	}
	return []byte("unravis-filter:" + s.Name("unravis-filter-placeholders"))
}

// readFilterDrivers lists the file system minifilters from the services registry: a file system driver with an
// "FSFilter" load order group and an altitude. The service manager says whether each is loaded.
func readFilterDrivers() ([]rawFilter, bool) {
	names, ok := regSubKeys(regServices)
	if !ok {
		return nil, false
	}
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, false
	}
	defer func() { _ = windows.CloseServiceHandle(scm) }()
	var out []rawFilter
	for _, n := range names {
		path := regServices + `\` + n
		group, ok := regString(winreg.LOCAL_MACHINE, path, "Group")
		if !ok || !strings.HasPrefix(strings.ToLower(group), "fsfilter") {
			continue
		}
		inst, ok := regString(winreg.LOCAL_MACHINE, path+`\Instances`, "DefaultInstance")
		if !ok { // newer drivers keep the instances under Parameters
			path += `\Parameters`
			inst, ok = regString(winreg.LOCAL_MACHINE, path+`\Instances`, "DefaultInstance")
		}
		if !ok || strings.ContainsAny(inst, `\/`) {
			continue
		}
		altitude, ok := regString(winreg.LOCAL_MACHINE, path+`\Instances\`+inst, "Altitude")
		if !ok {
			continue
		}
		r := rawFilter{Name: n, Group: group, Altitude: altitude}
		if fact, err := queryService(scm, n); err == nil {
			r.Loaded = fact.State == "running"
		}
		out = append(out, r)
	}
	return out, true
}

// queryService reads one service's state and start type with the least rights.
func queryService(scm windows.Handle, name string) (ServiceFact, error) {
	fact := ServiceFact{Name: name, State: "other", Start: "other"}
	name16, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return fact, err
	}
	h, err := windows.OpenService(scm, name16, windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return fact, err
	}
	s := &mgr.Service{Name: name, Handle: h}
	defer func() { _ = s.Close() }()
	st, err := s.Query()
	if err != nil {
		return fact, err
	}
	fact.State = stateWord(svc.State(st.State))
	if cfg, err := s.Config(); err == nil {
		fact.Start = startWord(cfg.StartType)
	}
	return fact, nil
}

// readSecurityServices reads the fixed Windows security services; one that is not installed is left out.
func readSecurityServices() ([]SecurityService, bool) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, false
	}
	defer func() { _ = windows.CloseServiceHandle(scm) }()
	var out []SecurityService
	complete := true
	for _, w := range securityServices {
		fact, err := queryService(scm, w.name)
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			continue
		}
		if err != nil {
			complete = false
			continue
		}
		out = append(out, SecurityService{Role: w.role, State: fact.State, Start: fact.Start})
	}
	return out, complete
}

// readBuiltInAV reads the built-in antivirus settings. Absent when it is not installed.
func readBuiltInAV(services []SecurityService, unread *[]string) *BuiltInAV {
	lm := winreg.LOCAL_MACHINE
	running, installed := false, false
	for _, s := range services {
		if s.Role == "antivirus" {
			installed, running = true, s.State == "running"
		}
	}
	if !installed {
		return nil
	}
	a := &BuiltInAV{Realtime: "off"}
	if running {
		a.Realtime = "on"
		for _, path := range []string{regDefender + `\Real-Time Protection`, `SOFTWARE\Policies\Microsoft\Windows Defender\Real-Time Protection`} {
			if v, ok := regDWord(lm, path, "DisableRealtimeMonitoring"); ok && v == 1 {
				a.Realtime = "off"
			}
		}
	}
	// 5 is on and 4 is off; another value is left unsaid.
	switch v, _ := regDWord(lm, regDefender+`\Features`, "TamperProtection"); v {
	case 5:
		a.Tamper = "on"
	case 4:
		a.Tamper = "off"
	}
	const sig = regDefender + `\Signature Updates`
	a.SignatureVersion, _ = regString(lm, sig, "AVSignatureVersion")
	if k, err := winreg.OpenKey(lm, sig, winreg.QUERY_VALUE); err == nil {
		if b, _, err := k.GetBinaryValue("SignaturesLastUpdated"); err == nil && len(b) == 8 {
			a.SignatureDate = filetimeRFC3339(binary.LittleEndian.Uint64(b))
		}
		_ = k.Close()
	}
	var entries []string
	for _, kind := range []string{"Paths", "Processes", "Extensions"} {
		k, err := winreg.OpenKey(lm, regDefender+`\Exclusions\`+kind, winreg.QUERY_VALUE)
		if errors.Is(err, winreg.ErrNotExist) {
			continue
		}
		var names []string
		if err == nil {
			names, err = k.ReadValueNames(-1)
			_ = k.Close()
		}
		if err != nil {
			*unread = append(*unread, "security exclusions")
			return a
		}
		for _, n := range names {
			entries = append(entries, kind+"="+n)
		}
	}
	key := securityKey()
	if key == nil {
		*unread = append(*unread, "security exclusions")
		return a
	}
	a.Exclusions = keyedSetFact(key, entries)
	return a
}

// LocalSecurityNames reads the filter drivers of this computer with their placeholders. Only the local command calls it.
func LocalSecurityNames() ([]SecurityName, error) {
	raw, ok := readFilterDrivers()
	if !ok {
		return nil, errors.New("the filter drivers could not be read; run as administrator")
	}
	key := securityKey()
	if key == nil {
		return nil, errors.New("the machine id could not be read, so there are no placeholders to match")
	}
	var out []SecurityName
	for _, r := range raw {
		out = append(out, SecurityName{ID: filterID(key, r.Name), Class: filterClass(r.Group, r.Altitude), Name: r.Name, Loaded: r.Loaded})
	}
	return out, nil
}
