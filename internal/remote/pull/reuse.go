package pull

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const earlierJobLimit = 8

var linkFile = (*os.Root).Link

type earlierJob struct {
	name   string
	info   os.FileInfo
	record Result
}

func seedFromEarlierJobs(opt Options, plan Plan, outs []string, states []fileState, settled []bool) {
	if opt.Origin == "" || opt.Fresh || !slices.Contains(settled, false) {
		return
	}
	staging, err := os.OpenRoot(opt.StagingDir)
	if err != nil {
		return
	}
	defer func() { _ = staging.Close() }() // read-only handle
	dir, dirInfo := openReuseDir(staging, opt.JobID)
	if dir == nil {
		return
	}
	defer func() { _ = dir.Close() }() // read-only handle

	for _, candidate := range earlierJobs(staging, dirInfo, opt.Origin) {
		source, info := openReuseDir(staging, candidate.name)
		if source == nil {
			continue
		}
		if os.SameFile(info, candidate.info) {
			files := make(map[string]FileResult, len(candidate.record.Files))
			for _, f := range candidate.record.Files {
				if f.Status == statusDone && reusableOutName(f.OutName) {
					files[f.Name] = f
				}
			}
			for i, pf := range plan.Files {
				if settled[i] || !reusableOutName(outs[i]) {
					continue
				}
				if f, ok := files[pf.Name]; ok {
					if st, ok := seedFile(staging, source, dir, candidate.name, opt.JobID, pf, f, outs[i]); ok {
						states[i], settled[i] = st, true
					}
				}
			}
		}
		_ = source.Close()
		if !slices.Contains(settled, false) {
			break
		}
	}
}

func earlierJobs(staging *os.Root, current os.FileInfo, origin string) []earlierJob {
	entries, err := fs.ReadDir(staging.FS(), ".")
	if err != nil {
		return nil
	}
	var jobs []earlierJob
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		source, info := openReuseDir(staging, entry.Name())
		if source == nil {
			continue
		}
		if os.SameFile(info, current) || strings.TrimSpace(string(readReuseMetadata(source, originName))) != origin {
			_ = source.Close()
			continue
		}
		var record Result
		err := json.Unmarshal(readReuseMetadata(source, RecordName), &record)
		_ = source.Close()
		if err != nil {
			continue
		}
		jobs = append(jobs, earlierJob{name: entry.Name(), info: info, record: record})
		slices.SortStableFunc(jobs, func(a, b earlierJob) int {
			if c := b.record.Finished.Compare(a.record.Finished); c != 0 {
				return c
			}
			// The Windows clock can give two quick jobs the same time; the later job name wins.
			return strings.Compare(b.name, a.name)
		})
		if len(jobs) > earlierJobLimit {
			jobs[earlierJobLimit] = earlierJob{}
			jobs = jobs[:earlierJobLimit]
		}
	}
	return jobs
}

// openReuseDir accepts only a real child directory of staging.
func openReuseDir(staging *os.Root, name string) (*os.Root, os.FileInfo) {
	info, err := staging.Lstat(name)
	if err != nil || !info.IsDir() {
		return nil, nil
	}
	dir, err := staging.OpenRoot(name)
	if err != nil {
		return nil, nil
	}
	if opened, err := dir.Stat("."); err != nil || !os.SameFile(info, opened) {
		_ = dir.Close()
		return nil, nil
	}
	return dir, info
}

func reusableOutName(name string) bool {
	return name != "." && filepath.IsLocal(name) && !reUnsafe.MatchString(name) && !strings.Contains(name, "..")
}

func readReuseMetadata(dir *os.Root, name string) []byte {
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	data, err := dir.ReadFile(name)
	if err != nil {
		return nil
	}
	return data
}

func seedFile(staging, source, dir *os.Root, sourceJob, job string, pf PlanFile, old FileResult, out string) (fileState, bool) {
	var st fileState
	if err := json.Unmarshal(readReuseMetadata(source, old.OutName+".state"), &st); err != nil {
		return fileState{}, false
	}
	if st.Size != pf.Size || st.MTime != pf.MTime.Unix() || !st.currentScrubRev() ||
		st.Result == nil || st.Result.Status != statusDone || st.Result.Name != pf.Name || st.Result.OutName != old.OutName {
		return fileState{}, false
	}
	info, err := source.Lstat(old.OutName)
	if err != nil || !info.Mode().IsRegular() || info.Size() != st.Result.OutBytes {
		return fileState{}, false
	}

	if err := linkFile(staging, filepath.Join(sourceJob, old.OutName), filepath.Join(job, out)); err == nil {
		linked, err := dir.Lstat(out)
		if err != nil || !os.SameFile(info, linked) {
			_ = dir.Remove(out)
			return fileState{}, false
		}
	} else if !copyEarlierFile(source, dir, old.OutName, out, info) {
		return fileState{}, false
	}

	st.Result.Reused, st.Result.ReusedFrom, st.Result.OutName = true, sourceJob, out
	st.ScrubRev = scrubRev
	state, err := json.MarshalIndent(st, "", "  ")
	if err != nil || !stageReusedFile(dir, out+".state", bytes.NewReader(state), int64(len(state))) {
		_ = dir.Remove(out)
		return fileState{}, false
	}
	return st, true
}

func copyEarlierFile(source, dir *os.Root, oldName, out string, info os.FileInfo) bool {
	in, err := source.Open(oldName)
	if err != nil {
		return false
	}
	defer func() { _ = in.Close() }() // read-only handle
	opened, err := in.Stat()
	return err == nil && os.SameFile(info, opened) && stageReusedFile(dir, out, in, info.Size())
}

func stageReusedFile(dir *os.Root, name string, src io.Reader, size int64) bool {
	tmp := name + ".tmp"
	dst, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	n, err := io.Copy(dst, src)
	closeErr := dst.Close()
	if err == nil && closeErr == nil && n == size && dir.Rename(tmp, name) == nil {
		return true
	}
	_ = dir.Remove(tmp)
	return false
}
