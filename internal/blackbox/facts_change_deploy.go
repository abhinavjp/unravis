package blackbox

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"hash"
	"io"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"api-audit-explorer/internal/iislog"
)

// Deploy detection. A file is read only when its size or time changed since the last pass, a pass reads a bounded
// number of files and bytes, reading is paced, and it runs beside the sample tick, never in it. An unchanged server
// costs one look at each file an hour. Folders on a network share are never read: that would send traffic.

const (
	maxDeployFileBytes = 64 << 20
	maxDeployPassBytes = 128 << 20
	maxDeployPerApp    = 8
	deployChunk        = 256 << 10
	// deployChunkPause holds a pass to about 25 MB a second.
	deployChunkPause = 10 * time.Millisecond
	deployWait       = 200 * time.Millisecond
)

// deployFile is one file to watch. dir is the application's folder, which is only ever stored scrubbed.
type deployFile struct {
	dir, path, role, name string
}

type deployCacheEntry struct {
	size, mod             int64
	hash, version, commit string
}

type deployResult struct {
	apps []AppFile
	cut  bool
}

type deployWatcher struct {
	mu      sync.Mutex
	cache   map[string]deployCacheEntry // only the running pass touches it
	running chan struct{}
	last    *deployResult
	pause   time.Duration
	reads   int // files read in full since the start, for tests
}

// read starts a pass when none runs, waits a moment for it and returns the newest finished result (nil before the first).
func (w *deployWatcher) read(list func() ([]deployFile, bool), scrub *Scrubber, wait time.Duration) *deployResult {
	w.mu.Lock()
	done := w.running
	if done == nil {
		done = make(chan struct{})
		w.running = done
		go func() {
			var res *deployResult
			defer func() {
				_ = recover() // a broken file must not stop the recorder
				w.mu.Lock()
				if res != nil {
					w.last = res
				}
				w.running = nil
				w.mu.Unlock()
				close(done)
			}()
			files, cut := list()
			res = w.pass(files, cut, scrub)
		}()
	}
	w.mu.Unlock()
	select {
	case <-done:
	case <-time.After(wait):
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last
}

func (w *deployWatcher) pass(files []deployFile, cut bool, scrub *Scrubber) *deployResult {
	res := &deployResult{apps: []AppFile{}, cut: cut}
	budget := int64(maxDeployPassBytes)
	next := map[string]deployCacheEntry{}
	for _, f := range files {
		if len(res.apps) == maxFactApps {
			res.cut = true
			break
		}
		if remotePath(f.path) || !factsFileShape.MatchString(f.name) {
			continue
		}
		st, err := os.Lstat(f.path)
		if err != nil || !st.Mode().IsRegular() {
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				res.cut = true // there but not readable: not a removal
			}
			continue
		}
		e, ok := w.cache[f.path]
		if !ok || e.size != st.Size() || e.mod != st.ModTime().UnixNano() {
			e = deployCacheEntry{size: st.Size(), mod: st.ModTime().UnixNano()}
			if e.size <= maxDeployFileBytes {
				if e.size > budget {
					res.cut = true // the next pass gets to it
					continue
				}
				budget -= e.size
				h := sha256.New()
				if f.role == roleWebConfig {
					// A settings file can hold a password, so its hash is keyed: it cannot be tried against guesses.
					if scrub == nil {
						res.cut = true
						continue
					}
					h = hmac.New(sha256.New, scrub.key)
				}
				if e.hash, err = w.hashFile(f.path, h); err != nil {
					res.cut = true
					continue
				}
			}
			if f.role != roleWebConfig {
				e.version, e.commit = fileVersion(f.path)
			}
		}
		next[f.path] = e
		res.apps = append(res.apps, AppFile{App: scrub.Name(f.dir), Role: f.role, Name: f.name, Version: e.version, Commit: e.commit, Hash: e.hash, Bytes: e.size})
	}
	w.cache = next
	return res
}

// hashFile reads through a handle that lets a deploy replace or delete the file meanwhile.
func (w *deployWatcher) hashFile(path string, h hash.Hash) (string, error) {
	file, err := iislog.OpenShared(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	w.reads++
	buf := make([]byte, deployChunk)
	r := io.LimitReader(file, maxDeployFileBytes)
	for {
		n, err := r.Read(buf)
		h.Write(buf[:n])
		if errors.Is(err, io.EOF) {
			return hex.EncodeToString(h.Sum(nil)[:8]), nil
		}
		if err != nil {
			return "", err
		}
		if n == len(buf) {
			time.Sleep(w.pause)
		}
	}
}

func remotePath(p string) bool { return strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") }

var commitInVersion = regexp.MustCompile(`\+(?:[0-9A-Za-z\-]*\.)*([0-9a-fA-F]{7,40})$`)

const maxResourceBytes = 8 << 20

// fileVersion reads the file version and the commit id of a program's version resource. Both are "" when it has none.
func fileVersion(path string) (version, commit string) {
	file, err := iislog.OpenShared(path)
	if err != nil {
		return "", ""
	}
	defer func() { _ = file.Close() }()
	p, err := pe.NewFile(file)
	if err != nil {
		return "", ""
	}
	s := p.Section(".rsrc")
	if s == nil {
		return "", ""
	}
	data, err := io.ReadAll(io.LimitReader(s.Open(), maxResourceBytes))
	if err != nil {
		return "", ""
	}
	return parseVersionResource(data)
}

func utf16Bytes(s string) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune(s)) {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

// parseVersionResource finds VS_VERSION_INFO in the bytes of a resource section.
func parseVersionResource(data []byte) (version, commit string) {
	key := utf16Bytes("VS_VERSION_INFO\x00")
	at := bytes.Index(data, key)
	if at < 6 {
		return "", ""
	}
	start := at - 6
	block := data[start:]
	if n := int(binary.LittleEndian.Uint16(block)); n > 0 && n < len(block) {
		block = block[:n]
	}
	// VS_FIXEDFILEINFO follows the key, on a 4-byte boundary.
	fixed := (6 + len(key) + 3) &^ 3
	if fixed+16 <= len(block) && binary.LittleEndian.Uint32(block[fixed:]) == 0xFEEF04BD {
		ms, ls := binary.LittleEndian.Uint32(block[fixed+8:]), binary.LittleEndian.Uint32(block[fixed+12:])
		version = strconv.Itoa(int(ms>>16)) + "." + strconv.Itoa(int(ms&0xFFFF)) + "." + strconv.Itoa(int(ls>>16)) + "." + strconv.Itoa(int(ls&0xFFFF))
	}
	name := utf16Bytes("ProductVersion\x00")
	if i := bytes.Index(block, name); i >= 0 {
		v := (i + len(name) + 3) &^ 3
		var u []uint16
		for ; v+1 < len(block) && len(u) < 128; v += 2 {
			c := binary.LittleEndian.Uint16(block[v:])
			if c == 0 {
				break
			}
			u = append(u, c)
		}
		if m := commitInVersion.FindStringSubmatch(strings.TrimSpace(string(utf16.Decode(u)))); m != nil {
			commit = strings.ToLower(m[1])
			commit = commit[:min(len(commit), 12)]
		}
	}
	return version, commit
}

// iisApp is one application of applicationHost.config: its pool and the folder it serves.
type iisApp struct{ pool, dir string }

// iisApps reads the applications and their root folders. An application without a pool takes the default one.
func iisApps(data []byte) ([]iisApp, error) {
	var doc struct {
		Sites struct {
			Site []struct {
				Application []struct {
					Path string `xml:"path,attr"`
					Pool string `xml:"applicationPool,attr"`
					Dirs []struct {
						Path     string `xml:"path,attr"`
						Physical string `xml:"physicalPath,attr"`
					} `xml:"virtualDirectory"`
				} `xml:"application"`
				Defaults struct {
					Pool string `xml:"applicationPool,attr"`
				} `xml:"applicationDefaults"`
			} `xml:"site"`
			Defaults struct {
				Pool string `xml:"applicationPool,attr"`
			} `xml:"applicationDefaults"`
		} `xml:"system.applicationHost>sites"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	var out []iisApp
	for _, s := range doc.Sites.Site {
		for _, a := range s.Application {
			pool := a.Pool
			if pool == "" {
				pool = s.Defaults.Pool
			}
			if pool == "" {
				pool = doc.Sites.Defaults.Pool
			}
			for _, d := range a.Dirs {
				if d.Path == "/" && d.Physical != "" {
					out = append(out, iisApp{pool: pool, dir: d.Physical})
				}
			}
		}
	}
	return out, nil
}

var winVariable = regexp.MustCompile(`%([A-Za-z0-9_()]+)%`)

func expandWinPath(p string) string {
	return winVariable.ReplaceAllStringFunc(p, func(v string) string {
		if x := os.Getenv(v[1 : len(v)-1]); x != "" {
			return x
		}
		return v
	})
}

// joinPath joins with the separator the folder already uses, so the same code runs in the tests.
func joinPath(dir, name string) string {
	sep := "/"
	if strings.Contains(dir, `\`) {
		sep = `\`
	}
	return strings.TrimRight(dir, `\/`) + sep + name
}

func baseName(p string) string { return p[strings.LastIndexAny(p, `\/`)+1:] }

// Shared libraries change with a framework or package update, not with the application's own code.
var sharedLibraries = []string{"microsoft.", "system.", "newtonsoft.", "windows.", "azure.", "serilog", "nlog", "log4net", "entityframework", "owin", "antlr", "webgrease"}

// appFiles lists the files to watch of one web application: web.config, then the program web.config starts
// (ASP.NET Core) or else the application's own libraries in bin. cut says some were left out.
func appFiles(dir string) (files []deployFile, cut bool) {
	if remotePath(dir) {
		return nil, false
	}
	add := func(path, role string) {
		files = append(files, deployFile{dir: dir, path: path, role: role, name: baseName(path)})
	}
	config := joinPath(dir, "web.config")
	add(config, roleWebConfig)
	if data, err := readBounded(config, maxIISConfigBytes); err == nil {
		process, args := aspNetCore(data)
		for _, w := range append(strings.Fields(args), process) {
			w = strings.Trim(w, `"'`)
			if l := strings.ToLower(w); strings.HasSuffix(l, ".dll") || strings.HasSuffix(l, ".exe") && l != "dotnet.exe" {
				add(joinPath(dir, baseName(w)), roleMainBinary)
				return files, false
			}
		}
	}
	bin := joinPath(dir, "bin")
	d, err := os.Open(bin) //nolint:gosec // the binary path of a watched program, opened read-only
	if err != nil {
		return files, false
	}
	names, err := d.Readdirnames(2000)
	_ = d.Close()
	if err != nil && !errors.Is(err, io.EOF) {
		return files, true
	}
	sort.Strings(names)
	names = slices.DeleteFunc(names, func(n string) bool {
		l := strings.ToLower(n)
		return !strings.HasSuffix(l, ".dll") || slices.ContainsFunc(sharedLibraries, func(p string) bool { return strings.HasPrefix(l, p) })
	})
	if len(names) > maxDeployPerApp {
		names, cut = names[:maxDeployPerApp], true
	}
	for _, n := range names {
		add(joinPath(bin, n), roleMainBinary)
	}
	return files, cut
}

// aspNetCore is the program and arguments of the first aspNetCore element of a web.config.
func aspNetCore(data []byte) (process, args string) {
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := d.Token()
		if err != nil {
			return "", ""
		}
		if el, ok := tok.(xml.StartElement); ok && el.Name.Local == "aspNetCore" {
			return xmlAttr(el, "processPath"), xmlAttr(el, "arguments")
		}
	}
}

// serviceProgram is the program of a service's ImagePath, without its arguments.
func serviceProgram(image string) string {
	image = strings.TrimSpace(expandWinPath(image))
	if rest, ok := strings.CutPrefix(image, `"`); ok {
		p, _, _ := strings.Cut(rest, `"`)
		return p
	}
	if i := strings.Index(strings.ToLower(image), ".exe"); i >= 0 {
		return image[:i+4]
	}
	return ""
}
