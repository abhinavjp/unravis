package pull

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// PruneMinAge is how long a pulled job folder must have been untouched before it can be removed (SWP-1129-2).
const PruneMinAge = 14 * 24 * time.Hour

var (
	// These are the shapes of the folder names the app makes: StagingRoot/<server id>/<job id>. Anything else is never touched.
	pruneServerRe = regexp.MustCompile(`^srv-[0-9a-f]{24}$`)
	pruneJobRe    = regexp.MustCompile(`^job-[0-9a-f]{16}$`)

	// Seams for tests that need a read or a step to fail.
	pruneReadDir   = os.ReadDir
	pruneLstat     = os.Lstat
	pruneStat      = os.Stat
	pruneInfo      = func(e fs.DirEntry) (fs.FileInfo, error) { return e.Info() }
	pruneRename    = func(h *os.Root, from, to string) error { return h.Rename(from, to) }
	pruneRemoveAll = func(h *os.Root, name string) error { return h.RemoveAll(name) }

	// processStart has a monotonic reading, so the time since it is the process uptime even if the wall clock jumps.
	processStart = time.Now()
)

const (
	// pruneTrashDir is where a job folder is moved before it is deleted, inside the staging folder. Its name does not look like a server
	// folder, so a pull and the scan below never mistake it for one.
	pruneTrashDir = ".prune-trash"
	// pruneLastFile holds the time of the last real run (clock-jump guard).
	pruneLastFile = ".prune-last"
	// pruneJumpGap is how far past the last real run the clock may be before a jump is suspected.
	pruneJumpGap = 2 * 24 * time.Hour
)

// PruneOptions says what to look at and what to leave alone.
//
// Safety rules, all of which fail towards keeping the files:
//   - only StagingRoot/<server id>/<job id> folders are looked at, and a name that is not that shape is never touched;
//   - a job folder is a candidate only when the folder and every file in it have not changed for MinAge;
//   - a folder that a saved Blackbox (or any other record in Keep) uses, or that contains one, is kept: by path text (both directions of a
//     prefix) and by file identity (os.SameFile on the keep path and its parents), so a drive made with subst, a mapped drive, a
//     \\localhost\c$ share or a \\?\ path to the same folder is still seen; a keep path that cannot be checked keeps every folder;
//   - a folder that holds a link, a junction or any entry that is not a plain file or folder is kept whole, and the app never follows one;
//   - a read that fails (a folder, a file's time, the Keep list) means keep;
//   - a job on a server with a running pull is kept (Claim);
//   - deletion is done through an os.Root opened on the staging folder, so nothing outside it can be reached, and one job folder at a time:
//     the folder is first moved into <staging>/.prune-trash (so a pull never lists a half-deleted folder), then deleted there; what could
//     not be deleted is retried at the start of the next run;
//   - a real run is skipped once when the clock looks to have jumped forward (see clockJump).
type PruneOptions struct {
	// Root is the staging folder: Root/<server id>/<job id>.
	Root string
	// Now is the clock; zero means time.Now.
	Now time.Time
	// MinAge is how old a job folder must be; zero means PruneMinAge.
	MinAge time.Duration
	// Keep lists the folders other records still use (saved Blackbox sources, cases). It is called again right before each deletion.
	// A nil Keep, or an error from it, keeps everything: with no list there is no proof that a folder is unused.
	Keep func() ([]string, error)
	// DryRun makes a plan and deletes nothing.
	DryRun bool
	// Claim marks a job folder (or, with an empty job, the server folder) as being removed. It returns false when a pull is running on
	// the server or the job; the folder is then kept. The returned release is called when the removal is done. Nil means always allowed.
	Claim func(server, job string) (release func(), ok bool)
	// Removed is called right after a job folder was removed, while the claim is still held. Nil means nothing to do.
	Removed func(server, job string)
	// Uptime is how long the process has run, on a monotonic clock; nil means the time since this package started. It is only used to
	// tell a real long gap from a jump of the wall clock.
	Uptime func() time.Duration
}

// PruneItem is one job folder and what was decided for it.
type PruneItem struct {
	Server string `json:"server"`
	Job    string `json:"job"`
	Path   string `json:"path"`
	// Bytes is the sum of the file sizes in the folder (a file shared by a hard link with another job is counted in each). For a folder
	// younger than the minimum age the look stops at the first fresh entry, so Bytes and Newest are only what was seen until then.
	Bytes int64 `json:"bytes"`
	// Newest is the newest change time of the folder or any entry in it.
	Newest time.Time     `json:"newest"`
	Age    time.Duration `json:"age"`
	// Remove is the decision. Done says the folder was really deleted (never in a dry run).
	Remove bool   `json:"remove"`
	Done   bool   `json:"done"`
	Reason string `json:"reason"`
}

// PruneReport is what Prune did or, in a dry run, would do.
type PruneReport struct {
	Root   string      `json:"root"`
	DryRun bool        `json:"dryRun"`
	Items  []PruneItem `json:"items"`
	// Err is set when the staging folder itself could not be read; nothing was removed then.
	Err string `json:"err,omitempty"`
	// Skipped is set when a real run was left out on purpose (the clock looked to have jumped); nothing was removed then.
	Skipped string `json:"skipped,omitempty"`
}

// Counts returns how many folders are (or would be) removed and kept, and the bytes of each.
func (r PruneReport) Counts() (removed int, removedBytes int64, kept int, keptBytes int64) {
	for _, it := range r.Items {
		switch {
		case it.Remove && (r.DryRun || it.Done):
			removed++
			removedBytes += it.Bytes
		default:
			kept++
			keptBytes += it.Bytes
		}
	}
	return removed, removedBytes, kept, keptBytes
}

// Line is the one log line for a run.
func (r PruneReport) Line() string {
	removed, rb, kept, kb := r.Counts()
	verb := "removed"
	if r.DryRun {
		verb = "would remove"
	}
	line := fmt.Sprintf("pulled-files cleanup: %s %d folders (%d bytes), kept %d (%d bytes)", verb, removed, rb, kept, kb)
	if r.Err != "" {
		line += "; stopped: " + r.Err
	}
	if r.Skipped != "" {
		line += "; skipped: " + r.Skipped
	}
	return line
}

// Prune removes (or in a dry run lists) old pulled job folders. See PruneOptions for the rules.
func Prune(opt PruneOptions) PruneReport {
	rep := PruneReport{Root: opt.Root, DryRun: opt.DryRun}
	root := filepath.Clean(opt.Root)
	if opt.Root == "" || !filepath.IsAbs(root) || root == filepath.Dir(root) {
		rep.Err = "the staging folder is not a usable path"
		return rep
	}
	minAge := opt.MinAge
	if minAge <= 0 {
		minAge = PruneMinAge
	}
	now := opt.Now
	if now.IsZero() {
		now = time.Now()
	}
	info, err := pruneLstat(root)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return rep
	case err != nil:
		rep.Err = "could not read the staging folder: " + err.Error()
		return rep
	case !info.IsDir() || isLinkLike(info):
		rep.Err = "the staging folder is not a plain folder"
		return rep
	}
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		rep.Err = "could not resolve the staging folder: " + err.Error()
		return rep
	}
	handle, err := os.OpenRoot(root)
	if err != nil {
		rep.Err = "could not open the staging folder: " + err.Error()
		return rep
	}
	defer func() { _ = handle.Close() }() // nothing written through this handle is buffered

	servers, err := pruneReadDir(root)
	if err != nil {
		rep.Err = "could not read the staging folder: " + err.Error()
		return rep
	}
	if !opt.DryRun {
		if why := clockJump(handle, now, opt.Uptime); why != "" {
			rep.Skipped = why
			return rep
		}
		sweepTrash(handle, root)
	}
	keeps := newKeepSet()
	for _, s := range servers {
		if s.Name() == pruneTrashDir {
			continue // our own trash folder is never a pull
		}
		if !s.IsDir() && s.Type()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
			continue // a loose file in the staging folder is not a pull
		}
		rep.Items = append(rep.Items, pruneServer(handle, root, rootReal, s.Name(), now, minAge, opt, keeps)...)
	}
	return rep
}

func pruneServer(handle *os.Root, root, rootReal, server string, now time.Time, minAge time.Duration, opt PruneOptions, keeps *keepSet) []PruneItem {
	serverPath := filepath.Join(root, server)
	if !pruneServerRe.MatchString(server) {
		return []PruneItem{{Server: server, Path: serverPath, Reason: "kept: not a folder this app made"}}
	}
	if info, err := pruneLstat(serverPath); err != nil || !info.IsDir() || isLinkLike(info) {
		return []PruneItem{{Server: server, Path: serverPath, Reason: "kept: the server folder is a link or could not be read"}}
	}
	jobs, err := pruneReadDir(serverPath)
	if err != nil {
		return []PruneItem{{Server: server, Path: serverPath, Reason: "kept: the server folder could not be read"}}
	}
	var items []PruneItem
	removedAny := false
	for _, j := range jobs {
		if !j.IsDir() && j.Type()&fs.ModeSymlink == 0 && j.Type()&fs.ModeIrregular == 0 {
			continue // a loose file in the server folder is not a pull
		}
		item := pruneJob(handle, root, rootReal, server, j.Name(), now, minAge, opt, keeps)
		removedAny = removedAny || item.Done
		items = append(items, item)
	}
	if removedAny {
		removeEmptyServer(handle, server, opt)
	}
	return items
}

func pruneJob(handle *os.Root, root, rootReal, server, job string, now time.Time, minAge time.Duration, opt PruneOptions, keeps *keepSet) PruneItem {
	path := filepath.Join(root, server, job)
	item := PruneItem{Server: server, Job: job, Path: path}
	if !pruneJobRe.MatchString(job) {
		item.Reason = "kept: not a folder this app made"
		return item
	}
	if reason := judge(&item, rootReal, server, job, now, minAge, opt, keeps); reason != "" {
		item.Reason = reason
		return item
	}
	item.Remove = true
	if opt.DryRun {
		item.Reason = fmt.Sprintf("would remove: not used for %d days and no saved Blackbox uses it", int(item.Age/(24*time.Hour)))
		return item
	}
	release := func() {}
	if opt.Claim != nil {
		rel, ok := opt.Claim(server, job)
		if !ok {
			item.Remove = false
			item.Reason = "kept: a pull is running on this server"
			return item
		}
		release = rel
	}
	defer release()
	// The claim is held now, so look again with nothing remembered: a pull or a new Blackbox entry may have appeared since the first look.
	if reason := judge(&item, rootReal, server, job, now, minAge, opt, newKeepSet()); reason != "" {
		item.Remove = false
		item.Reason = reason
		return item
	}
	moved, rest := removeJob(handle, server, job)
	if !moved {
		item.Remove = false
		item.Reason = "kept whole: could not move it aside to delete it: " + rest.Error()
		return item
	}
	item.Done = true
	item.Reason = "removed"
	if rest != nil {
		item.Reason = "removed (some leftovers could not be deleted yet and are retried next run: " + rest.Error() + ")"
	}
	if opt.Removed != nil {
		opt.Removed(server, job)
	}
	return item
}

// removeJob moves the job folder into the trash folder inside the staging folder and deletes it there. moved says the folder is no
// longer where a pull would look for it; when it is false, err is why and the folder is whole. When moved is true, err is what could not
// be deleted yet (sweepTrash tries again at the next run). Everything goes through the os.Root, which never leaves the staging folder.
func removeJob(handle *os.Root, server, job string) (moved bool, err error) {
	switch info, serr := handle.Lstat(pruneTrashDir); {
	case errors.Is(serr, fs.ErrNotExist):
		if merr := handle.Mkdir(pruneTrashDir, 0o700); merr != nil && !errors.Is(merr, fs.ErrExist) {
			return false, merr
		}
	case serr != nil:
		return false, serr
	case !info.IsDir() || isLinkLike(info):
		return false, errors.New("the trash folder is a link or not a folder")
	}
	dest := filepath.Join(pruneTrashDir, server+"-"+job+"-"+nonce())
	if rerr := pruneRename(handle, filepath.Join(server, job), dest); rerr != nil {
		return false, rerr
	}
	return true, pruneRemoveAll(handle, dest)
}

func nonce() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// sweepTrash deletes what an earlier run could not finish. Only the entries directly inside the trash folder are touched, a link there
// is removed as a link and never followed, and nothing else in the staging folder is looked at. A failure is ignored: it is retried next run.
func sweepTrash(handle *os.Root, root string) {
	dir := filepath.Join(root, pruneTrashDir)
	info, err := pruneLstat(dir)
	if err != nil || !info.IsDir() || isLinkLike(info) {
		return
	}
	entries, err := pruneReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		_ = pruneRemoveAll(handle, filepath.Join(pruneTrashDir, e.Name()))
	}
}

// clockJump says why a real run must be skipped, or "" to go on. The time of each real run is kept in the staging folder. When the clock
// is more than two days past the last run although this process has run for much less than that gap, the wall clock may have jumped
// forward (a wrong date would make every folder look old), so this run is skipped once and the new time is stored. A first run, with no
// file, is normal. A failure to read or write the file never blocks a run.
func clockJump(handle *os.Root, now time.Time, uptime func() time.Duration) string {
	defer writeLast(handle, now)
	raw, err := handle.ReadFile(pruneLastFile)
	if err != nil {
		return ""
	}
	last, err := time.Parse(time.RFC3339, strings.TrimSpace(string(raw)))
	if err != nil {
		return ""
	}
	gap := now.Sub(last)
	up := time.Since(processStart)
	if uptime != nil {
		up = uptime()
	}
	if gap > pruneJumpGap && up < gap/2 {
		return fmt.Sprintf("the clock is %d days past the last cleanup but this app has only run for %s, so the date may have jumped; will clean up on the next run", int(gap/(24*time.Hour)), up.Round(time.Second))
	}
	return ""
}

// writeLast stores the time atomically: a temporary file in the staging folder, then a rename over the old one.
func writeLast(handle *os.Root, now time.Time) {
	tmp := pruneLastFile + ".tmp"
	if err := handle.WriteFile(tmp, []byte(now.UTC().Format(time.RFC3339)+"\n"), 0o600); err != nil {
		return
	}
	if err := handle.Rename(tmp, pruneLastFile); err != nil {
		_ = handle.Remove(tmp)
	}
}

// judge fills the item's size and age and returns why the folder must be kept, or "" when it may be removed.
func judge(item *PruneItem, rootReal, server, job string, now time.Time, minAge time.Duration, opt PruneOptions, keeps *keepSet) string {
	scan, err := scanJobFolder(item.Path, now.Add(-minAge))
	if err != nil {
		return "kept: a file in it could not be read (" + err.Error() + ")"
	}
	item.Bytes, item.Newest = scan.bytes, scan.newest
	item.Age = now.Sub(scan.newest)
	if scan.link != "" {
		return "kept: it holds a link or an unusual entry (" + scan.link + "), which the app never follows"
	}
	if scan.young {
		return fmt.Sprintf("kept: used in the last %d days", int(minAge/(24*time.Hour)))
	}
	if opt.Keep == nil {
		return "kept: the list of folders in use is not available"
	}
	keep, err := opt.Keep()
	if err != nil {
		return "kept: the list of folders in use could not be read"
	}
	hit, unchecked := keeps.usedBy(keep, item.Path, filepath.Join(rootReal, server, job))
	if hit != "" {
		return "kept: a saved Blackbox or record still uses " + hit
	}
	if unchecked != "" {
		return "kept: " + unchecked
	}
	return ""
}

func removeEmptyServer(handle *os.Root, server string, opt PruneOptions) {
	release := func() {}
	if opt.Claim != nil {
		rel, ok := opt.Claim(server, "")
		if !ok {
			return
		}
		release = rel
	}
	defer release()
	_ = handle.Remove(server) // removes the folder only when it is empty
}

type jobScan struct {
	bytes  int64
	newest time.Time
	link   string // the first link or unusual entry found
	// young says an entry changed after the cutoff was found, and the walk stopped there: the folder is in use.
	young bool
}

// scanJobFolder adds up the size and the newest change time of a job folder. It stops at the first entry changed after cutoff (the
// folder is then kept, whatever else it holds), so a folder in use is not read to the end.
func scanJobFolder(dir string, cutoff time.Time) (jobScan, error) {
	var s jobScan
	info, err := pruneLstat(dir)
	if err != nil {
		return s, err
	}
	if isLinkLike(info) {
		s.link = filepath.Base(dir)
		return s, nil
	}
	s.newest = info.ModTime()
	if s.newest.After(cutoff) {
		s.young = true
		return s, nil
	}
	return s, walkJob(dir, &s, cutoff)
}

func walkJob(dir string, s *jobScan, cutoff time.Time) error {
	entries, err := pruneReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		info, err := pruneInfo(e)
		if err != nil {
			return err
		}
		if isLinkLike(info) {
			if s.link == "" {
				s.link = e.Name()
			}
			continue
		}
		if t := info.ModTime(); t.After(s.newest) {
			s.newest = t
			if t.After(cutoff) {
				s.young = true
				return nil
			}
		}
		switch {
		case info.IsDir():
			if err := walkJob(filepath.Join(dir, e.Name()), s, cutoff); err != nil || s.young {
				return err
			}
		case info.Mode().IsRegular():
			s.bytes += info.Size()
		default:
			if s.link == "" {
				s.link = e.Name()
			}
		}
	}
	return nil
}

// isLinkLike is true for a symbolic link, a junction or any other reparse point, and for anything that is neither a plain file nor a folder.
func isLinkLike(info fs.FileInfo) bool {
	if info.Mode()&(fs.ModeSymlink|fs.ModeIrregular|fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket) != 0 {
		return true
	}
	return isReparsePoint(info)
}

// keepSet remembers, for one run, how each keep path looks (its text forms and the files it and its parents are), so the same path is not
// resolved again for every job. The list itself is read again before each deletion; only what a path resolves to is remembered, and the
// check right before a delete uses a fresh, empty set.
type keepSet struct {
	forms map[string]keepForm
}

func newKeepSet() *keepSet { return &keepSet{forms: map[string]keepForm{}} }

type keepForm struct {
	text []string
	// chain is the keep path (when it exists) and then each parent that exists, as the file system sees them (links followed).
	chain []fs.FileInfo
	// exists says chain[0] is the keep path itself and not a parent of a missing path.
	exists bool
	// problem is why the path could not be checked; a path that cannot be checked keeps every folder.
	problem string
}

func (ks *keepSet) form(k string) keepForm {
	if f, ok := ks.forms[k]; ok {
		return f
	}
	f := keepForm{text: pathForms(k)}
	f.chain, f.exists, f.problem = resolveChain(k)
	ks.forms[k] = f
	return f
}

// usedBy returns the keep path that overlaps the job folder (either one inside the other), or "". Two ways are tried: the path text, and
// file identity (os.SameFile), which sees through a subst or mapped drive, a \\localhost\c$ share or a \\?\ prefix. When no overlap is
// found but some keep path could not be checked, unchecked says so, and the job must be kept: there is no proof it is unused.
func (ks *keepSet) usedBy(keep []string, jobPaths ...string) (hit, unchecked string) {
	var jobs []string
	for _, p := range jobPaths {
		jobs = append(jobs, pathForms(p)...)
	}
	jobChain, jobExists, jobProblem := resolveChain(jobPaths[0])
	if jobProblem != "" || !jobExists {
		unchecked = "the folder itself could not be checked (" + jobProblem + ")"
	}
	for _, k := range keep {
		if strings.TrimSpace(k) == "" {
			continue
		}
		f := ks.form(k)
		for _, kf := range f.text {
			for _, jf := range jobs {
				if within(kf, jf) || within(jf, kf) {
					return k, ""
				}
			}
		}
		if f.problem != "" {
			if unchecked == "" {
				unchecked = "a saved Blackbox location could not be checked (" + k + ": " + f.problem + ")"
			}
			continue
		}
		if jobProblem != "" || !jobExists {
			continue
		}
		// The job folder is the keep path or inside it: some folder from the job up to the top is the keep path.
		if f.exists {
			for _, j := range jobChain {
				if os.SameFile(f.chain[0], j) {
					return k, ""
				}
			}
		}
		// The keep path is the job folder or inside it: the keep path, or its nearest parent that exists, is the job folder or inside it.
		for _, c := range f.chain {
			if os.SameFile(c, jobChain[0]) {
				return k, ""
			}
		}
	}
	return "", unchecked
}

// resolveChain stats p and each parent up to the top, following links. A missing p is fine as long as a parent of it exists; any other
// failure, or no part existing at all, is returned as the problem.
func resolveChain(p string) (chain []fs.FileInfo, exists bool, problem string) {
	cur, err := filepath.Abs(p)
	if err != nil {
		return nil, false, err.Error()
	}
	first := true
	for {
		info, err := pruneStat(cur)
		switch {
		case err == nil:
			if first {
				exists = true
			}
			chain = append(chain, info)
		case errors.Is(err, fs.ErrNotExist) && len(chain) == 0:
			// keep going up to the nearest folder that exists
		default:
			return nil, false, err.Error()
		}
		first = false
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	if len(chain) == 0 {
		return nil, false, "no part of the path can be read"
	}
	return chain, exists, ""
}

// pathForms is a path as given and with its links resolved, cleaned and, on Windows, lower-cased.
func pathForms(p string) []string {
	forms := []string{normPath(p)}
	if abs, err := filepath.Abs(p); err == nil {
		forms = append(forms, normPath(abs))
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			forms = append(forms, normPath(real))
		}
	}
	return forms
}

func normPath(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

// within is true when child is the same as parent or sits under it.
func within(child, parent string) bool {
	if child == parent {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(child, strings.TrimSuffix(parent, sep)+sep)
}
