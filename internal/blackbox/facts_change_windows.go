//go:build windows

package blackbox

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	winreg "golang.org/x/sys/windows/registry"

	"api-audit-explorer/internal/iislog"
)

// UNVERIFIED on a live server: registry and file reads only, compiled and vetted, with the logic tested elsewhere.

const (
	regServices    = `SYSTEM\CurrentControlSet\Services`
	regUninstall   = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	regUninstall32 = `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`
)

var deployWatching = &deployWatcher{pause: deployChunkPause}

// changeScrubber loads the key from the program folder, which only administrators and SYSTEM may read; recordings
// and support bundles are made of the data folder and never hold it.
var changeScrubber = struct {
	sync.Mutex
	s *Scrubber
}{}

func loadChangeScrubber(show bool) *Scrubber {
	changeScrubber.Lock()
	defer changeScrubber.Unlock()
	if changeScrubber.s == nil || changeScrubber.s.show != show {
		if dir, err := (OSEnv{}).ProgramDir(); err == nil {
			changeScrubber.s, _ = LoadScrubber(dir, show)
		}
	}
	return changeScrubber.s
}

// readChangeFacts reads batch B, BL-1671 into f. Read-only questions only; a question that cannot be answered goes to f.Unread.
func readChangeFacts(f *FactsGroup) {
	cfg := factsSettings.Load()
	if cfg == nil {
		cfg = &Config{}
	}
	c := &ChangeFacts{}
	scrub := loadChangeScrubber(cfg.Privacy != nil && cfg.Privacy.ShowNames)
	if res := deployWatching.read(func() ([]deployFile, bool) { return watchedFiles(*cfg) }, scrub, deployWait); res != nil {
		c.Apps, c.AppsCut = res.apps, res.cut
	}
	if entries, ok := readSoftwareEntries(); ok {
		c.Software = setFact(entries)
	} else {
		f.Unread = append(f.Unread, "software")
	}
	if entries, ok := readDriverEntries(); ok {
		c.Drivers = setFact(entries)
	} else {
		f.Unread = append(f.Unread, "drivers")
	}
	for _, s := range f.Services {
		if fact, ok := readServiceStart(s.Name); ok {
			c.Services = append(c.Services, fact)
		}
	}
	f.Changes = c
}

// watchedFiles lists the files of the watched web applications and services: the selected app pools and services, or
// every IIS application when none is selected. cut says a cap or an unreadable settings file left some out.
func watchedFiles(cfg Config) (files []deployFile, cut bool) {
	pools, services := []string{}, []string{}
	for _, t := range cfg.Targets {
		switch t.Kind {
		case "appPool":
			pools = append(pools, strings.ToLower(t.Name))
		case "service":
			services = append(services, t.Name)
		}
	}
	if cfg.Services != nil {
		services = append(services, cfg.Services.Watch...)
	}
	for _, name := range services {
		image, _ := regString(winreg.LOCAL_MACHINE, regServices+`\`+name, "ImagePath")
		if exe := serviceProgram(image); exe != "" {
			dir := filepath.Dir(exe)
			files = append(files, deployFile{dir: dir, path: exe, role: roleServiceBinary, name: filepath.Base(exe)})
			dll := strings.TrimSuffix(exe, filepath.Ext(exe)) + ".dll"
			files = append(files, deployFile{dir: dir, path: dll, role: roleServiceBinary, name: filepath.Base(dll)})
		}
	}
	path := filepath.Join(os.Getenv("SystemRoot"), `System32\inetsrv\config\applicationHost.config`)
	file, err := iislog.OpenShared(path)
	if errors.Is(err, os.ErrNotExist) {
		return files, false
	}
	if err != nil {
		return files, true
	}
	data, err := io.ReadAll(io.LimitReader(file, maxIISConfigBytes))
	_ = file.Close()
	apps, perr := iisApps(data)
	if err != nil || perr != nil {
		return files, true
	}
	for _, a := range apps {
		if len(pools) > 0 && !slices.Contains(pools, strings.ToLower(a.pool)) {
			continue
		}
		if len(files) >= maxFactApps {
			return files, true
		}
		more, c := appFiles(expandWinPath(a.dir))
		files, cut = append(files, more...), cut || c
	}
	return files, cut
}

// readSoftwareEntries is one entry per installed product: its name and version. Only their fingerprint is kept.
func readSoftwareEntries() ([]string, bool) {
	out := []string{}
	for i, root := range []string{regUninstall, regUninstall32} {
		names, ok := regSubKeys(root)
		if !ok {
			if i == 0 {
				return nil, false
			}
			continue
		}
		for _, n := range names {
			name, ok := regString(winreg.LOCAL_MACHINE, root+`\`+n, "DisplayName")
			if !ok {
				continue
			}
			version, _ := regString(winreg.LOCAL_MACHINE, root+`\`+n, "DisplayVersion")
			out = append(out, n+"="+name+"|"+version)
		}
	}
	return out, true
}

// readDriverEntries is one entry per installed driver: its name, file, and the file's size and time.
func readDriverEntries() ([]string, bool) {
	names, ok := regSubKeys(regServices)
	if !ok {
		return nil, false
	}
	root := os.Getenv("SystemRoot")
	out := []string{}
	for _, n := range names {
		kind, ok := regDWord(winreg.LOCAL_MACHINE, regServices+`\`+n, "Type")
		if !ok || (kind != 1 && kind != 2) { // kernel and file system drivers
			continue
		}
		image, _ := regString(winreg.LOCAL_MACHINE, regServices+`\`+n, "ImagePath")
		p := strings.TrimPrefix(image, `\??\`)
		if rest, ok := strings.CutPrefix(strings.ToLower(p), `\systemroot\`); ok {
			p = filepath.Join(root, rest)
		} else if strings.HasPrefix(strings.ToLower(p), `system32\`) {
			p = filepath.Join(root, p)
		}
		entry := n + "=" + image
		if p != "" && !remotePath(p) {
			if st, err := os.Stat(expandWinPath(p)); err == nil { //nolint:gosec // paths come from the service manager and IIS config, read-only
				entry += "|" + strconv.FormatInt(st.Size(), 10) + "|" + strconv.FormatInt(st.ModTime().Unix(), 10)
			}
		}
		out = append(out, entry)
	}
	return out, true
}

func readServiceStart(name string) (ServiceStartFact, bool) {
	k, err := winreg.OpenKey(winreg.LOCAL_MACHINE, regServices+`\`+name, winreg.QUERY_VALUE)
	if err != nil {
		return ServiceStartFact{}, false
	}
	defer func() { _ = k.Close() }()
	delayed, _, err := k.GetIntegerValue("DelayedAutostart")
	actions, _, _ := k.GetBinaryValue("FailureActions")
	return ServiceStartFact{Name: name, Delayed: err == nil && delayed == 1, Recovery: recoveryWords(actions)}, true
}
