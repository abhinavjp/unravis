// Command buildtags fails when a shipped program was built with a proof or other test-only build tag (SWP-1213-4).
//
// internal/blackbox/elevate_proof_windows.go exists only under the `blackboxproof` tag: it makes the Blackbox skip the Windows
// permission (UAC) prompt, for the reliability proof on a VM that is already elevated
// (tools/blackbox-reliability/scenarios/05-consent-fixes.ps1). A release built in a shell where GOFLAGS=-tags=blackboxproof was
// left set would ship a program that never asks before an administrator change. Go records the tags of every build in the program
// itself, and `go version -m <file>` prints them as a `build -tags=a,b` line. This command runs that on every .exe and fails on
// any tag that ends in "proof", and on any tag that is not in allowedTags.
//
//	go run ./tools/ci/buildtags <file-or-folder>...
//
// A folder is searched (with its subfolders) for .exe files; a file named directly is checked whatever its name. Needs `go` on
// PATH.
//
// Exit codes: 0 clean; 1 a bad tag, a file that is not a Go program, or output that could not be read (never a pass); 2 nothing to
// check, no arguments or no `go` (a check that looked at nothing is not a pass).
//
// It reads the loose dist/*.exe files only (unravis-setup.exe among them, as a program of its own); it does not open the zips or
// the payload inside the installer. Those are byte copies of the dist files: build.ps1 copies each program from dist into
// cmd/unravis-setup/payload and writes its SHA-256 into the payload's manifest.json, which setup checks (internal/setup/state.go:216)
// (build.ps1:183-201, the "one-file installer" block); build-blackbox.ps1 -Reuse zips the same dist/unravis-blackbox.exe whose
// SHA-256 the app is pinned to (build.ps1:141-165); release.yml's "Package the portable zip" and "Package Unravis Lite" steps zip
// files copied from dist.
// Run by release.yml and ci.yml on dist after build.ps1.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// allowedTags are the only build tags a shipped program may carry: none. A release build (build.ps1, build-blackbox.ps1) passes no
// -tags, and no shipped program is built with tauri_sidecar (only CI's compile check and tools/desktop/exe-size.mjs use it).
// TestSWP12134AllowedTags pins this set.
var allowedTags = []string{}

// allowedText names allowed for a message: "none" when it is empty.
func allowedText(allowed []string) string {
	if len(allowed) == 0 {
		return "none"
	}
	return strings.Join(allowed, ", ")
}

// buildInfo is what the check needs from `go version -m` of one program.
type buildInfo struct {
	File, GoVersion, Path string
	Tags                  []string
}

var headLine = regexp.MustCompile(`^(.*): (go[0-9]\S*)$`)

// parseVersionM reads the text `go version -m <one file>` prints. It returns an error for anything that is not the output for
// exactly one Go program (an error message, no path line, no build lines, two -tags lines), so odd output never passes as
// "no tags".
func parseVersionM(text string) (buildInfo, error) {
	var body []string
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if strings.TrimSpace(l) != "" {
			body = append(body, l)
		}
	}
	if len(body) == 0 {
		return buildInfo{}, errors.New("go version -m printed nothing")
	}
	head := headLine.FindStringSubmatch(body[0])
	if head == nil {
		return buildInfo{}, fmt.Errorf("not the build information of a Go program: %s", clip(body[0]))
	}
	info := buildInfo{File: head[1], GoVersion: head[2]}
	var tagsValue string
	tagLines, buildLines := 0, 0
	for _, l := range body[1:] {
		if l[0] != '\t' && l[0] != ' ' {
			return buildInfo{}, fmt.Errorf("more than one program, or an unexpected line: %s", clip(l))
		}
		kind, rest, _ := strings.Cut(strings.TrimSpace(l), "\t")
		switch kind {
		case "path":
			info.Path = rest
		case "build":
			buildLines++
			if key, value, ok := strings.Cut(rest, "="); ok && key == "-tags" {
				tagLines++
				tagsValue = value
			}
		}
	}
	if info.Path == "" {
		return buildInfo{}, errors.New("no path line in the build information")
	}
	if buildLines == 0 {
		return buildInfo{}, errors.New("no build settings in the build information")
	}
	if tagLines > 1 {
		return buildInfo{}, errors.New("more than one -tags line in the build information")
	}
	tags, err := splitTags(tagsValue)
	if err != nil {
		return buildInfo{}, err
	}
	info.Tags = tags
	return info, nil
}

// splitTags reads a -tags value. Go writes the tags comma separated and quotes a value that holds a space or a quote; both
// spellings are read.
func splitTags(value string) ([]string, error) {
	if strings.HasPrefix(value, `"`) {
		v, err := strconv.Unquote(value)
		if err != nil {
			return nil, fmt.Errorf("a -tags value that cannot be read: %s", clip(value))
		}
		value = v
	}
	return strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }), nil
}

// tagProblems returns one sentence per tag that may not ship: a *proof tag always (even if listed in allowed), any other tag that
// is not in allowed.
func tagProblems(tags, allowed []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range tags {
		if seen[t] {
			continue
		}
		seen[t] = true
		switch {
		case strings.HasSuffix(strings.ToLower(t), "proof"):
			out = append(out, "built with the proof tag "+t+" (a test-only build that may skip a safety check)")
		case !slices.Contains(allowed, t):
			out = append(out, "built with the tag "+t+", which is not on the allowed list (allowed: "+allowedText(allowed)+")")
		}
	}
	return out
}

// checkFile runs `go version -m` on one file and returns its problems (none when it is clean).
func checkFile(goExe, file string) []string {
	cmd := exec.Command(goExe, "version", "-m", file) //nolint:gosec // G204: the go found on PATH reads a file the release step named; no shell
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errOut.String() + out.String())
		if msg == "" {
			msg = err.Error()
		}
		return []string{"is not a Go program go can read: " + clip(msg)}
	}
	info, err := parseVersionM(out.String())
	if err != nil {
		return []string{err.Error()}
	}
	return tagProblems(info.Tags, allowedTags)
}

// filesUnder lists path itself when it is a file, or every .exe below it when it is a folder.
func filesUnder(path string) ([]string, error) {
	path = filepath.Clean(path)
	st, err := os.Stat(path) //nolint:gosec // G703: a CI tool that only lists the folder its caller named on the command line
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return []string{path}, nil
	}
	var out []string
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error { //nolint:gosec // G703: same path, listed only
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".exe") {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: go run ./tools/ci/buildtags <file-or-folder>...")
		return 2
	}
	goExe, err := exec.LookPath("go")
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "go is not on PATH: the build tags of the programs cannot be read, so nothing was checked.")
		return 2
	}
	checked, failed := 0, 0
	for _, p := range args {
		files, err := filesUnder(p)
		if err != nil {
			failed++
			_, _ = fmt.Fprintf(stderr, "FAIL %s cannot be read: %v\n", filepath.ToSlash(p), err)
			continue
		}
		for _, f := range files {
			checked++
			for _, problem := range checkFile(goExe, f) {
				failed++
				_, _ = fmt.Fprintf(stderr, "FAIL %s %s\n", filepath.ToSlash(f), problem)
			}
		}
	}
	if failed > 0 {
		_, _ = fmt.Fprintf(stderr, "A shipped program must be built without proof or test-only tags (check GOFLAGS and -tags; allowed: %s).\n", allowedText(allowedTags))
		return 1
	}
	if checked == 0 {
		_, _ = fmt.Fprintf(stderr, "No .exe found in %s: nothing was checked.\n", strings.Join(args, ", "))
		return 2
	}
	_, _ = fmt.Fprintf(stdout, "ok - %d program(s) checked, none was built with a proof or test-only tag\n", checked)
	return 0
}

func clip(s string) string {
	if len(s) > 300 {
		return s[:300] + "..."
	}
	return s
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
