package pull

import (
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

	// Seams for tests that need a read to fail.
	pruneReadDir = os.ReadDir
	pruneLstat   = os.Lstat
)

// PruneOptions says what to look at and what to leave alone.
//
// Safety rules, all of which fail towards keeping the files:
//   - only StagingRoot/<server id>/<job id> folders are looked at, and a name that is not that shape is never touched;
//   - a job folder is a candidate only when the folder and every file in it have not changed for MinAge;
//   - a folder that a saved Blackbox (or any other record in Keep) uses, or that contains one, is kept (both directions of a path prefix);
//   - a folder that holds a link, a junction or any entry that is not a plain file or folder is kept whole, and the app never follows one;
//   - a read that fails (a folder, a file's time, the Keep list) means keep;
//   - a job on a server with a running pull is kept (Claim);
//   - deletion is done through an os.Root opened on the staging folder, so nothing outside it can be reached, and one job folder at a time.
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
}

// PruneItem is one job folder and what was decided for it.
type PruneItem struct {
	Server string `json:"server"`
	Job    string `json:"job"`
	Path   string `json:"path"`
	// Bytes is the sum of the file sizes in the folder (a file shared by a hard link with another job is counted in each).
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
	for _, s := range servers {
		if !s.IsDir() && s.Type()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
			continue // a loose file in the staging folder is not a pull
		}
		rep.Items = append(rep.Items, pruneServer(handle, root, rootReal, s.Name(), now, minAge, opt)...)
	}
	return rep
}

func pruneServer(handle *os.Root, root, rootReal, server string, now time.Time, minAge time.Duration, opt PruneOptions) []PruneItem {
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
		item := pruneJob(handle, root, rootReal, server, j.Name(), now, minAge, opt)
		removedAny = removedAny || item.Done
		items = append(items, item)
	}
	if removedAny {
		removeEmptyServer(handle, server, opt)
	}
	return items
}

func pruneJob(handle *os.Root, root, rootReal, server, job string, now time.Time, minAge time.Duration, opt PruneOptions) PruneItem {
	path := filepath.Join(root, server, job)
	item := PruneItem{Server: server, Job: job, Path: path}
	if !pruneJobRe.MatchString(job) {
		item.Reason = "kept: not a folder this app made"
		return item
	}
	if reason := judge(&item, root, rootReal, server, job, now, minAge, opt); reason != "" {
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
	// The claim is held now, so look again: a pull or a new Blackbox entry may have appeared since the first look.
	if reason := judge(&item, root, rootReal, server, job, now, minAge, opt); reason != "" {
		item.Remove = false
		item.Reason = reason
		return item
	}
	if err := handle.RemoveAll(filepath.Join(server, job)); err != nil {
		item.Remove = false
		item.Reason = "kept: could not remove it: " + err.Error()
		return item
	}
	item.Done = true
	item.Reason = "removed"
	return item
}

// judge fills the item's size and age and returns why the folder must be kept, or "" when it may be removed.
func judge(item *PruneItem, root, rootReal, server, job string, now time.Time, minAge time.Duration, opt PruneOptions) string {
	scan, err := scanJobFolder(item.Path)
	if err != nil {
		return "kept: a file in it could not be read (" + err.Error() + ")"
	}
	item.Bytes, item.Newest = scan.bytes, scan.newest
	item.Age = now.Sub(scan.newest)
	if scan.link != "" {
		return "kept: it holds a link or an unusual entry (" + scan.link + "), which the app never follows"
	}
	if item.Age < minAge {
		return fmt.Sprintf("kept: used in the last %d days", int(minAge/(24*time.Hour)))
	}
	if opt.Keep == nil {
		return "kept: the list of folders in use is not available"
	}
	keep, err := opt.Keep()
	if err != nil {
		return "kept: the list of folders in use could not be read"
	}
	if hit := usedBy(keep, item.Path, filepath.Join(rootReal, server, job)); hit != "" {
		return "kept: a saved Blackbox or record still uses " + hit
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
}

func scanJobFolder(dir string) (jobScan, error) {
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
	return s, walkJob(dir, &s)
}

func walkJob(dir string, s *jobScan) error {
	entries, err := pruneReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		info, err := pruneLstat(p)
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
		}
		switch {
		case info.IsDir():
			if err := walkJob(p, s); err != nil {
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

// usedBy returns the keep path that overlaps the job folder (either one inside the other), or "".
func usedBy(keep []string, jobPaths ...string) string {
	var jobs []string
	for _, p := range jobPaths {
		jobs = append(jobs, pathForms(p)...)
	}
	for _, k := range keep {
		if strings.TrimSpace(k) == "" {
			continue
		}
		for _, kf := range pathForms(k) {
			for _, jf := range jobs {
				if within(kf, jf) || within(jf, kf) {
					return k
				}
			}
		}
	}
	return ""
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
