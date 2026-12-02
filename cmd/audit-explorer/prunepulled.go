package main

import (
	"fmt"
	"io"
	"time"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/remote/pull"
)

// runPrunePulledDryRun is --prune-pulled-dry-run (SWP-1129-2): it lists every pulled job folder with its size, age and the reason it would
// be kept or removed by the cleanup, and deletes nothing, ever. It opens the saved Blackbox list read-only and does not touch a running
// Unravis. A pull that is running now writes constantly, so its folder is always newer than the 14 days; this one-off run does not need
// the running-job table. Exit 0 when the list was made, 2 when the staging folder could not be read.
func runPrunePulledDryRun(out, errOut io.Writer, getenv func(string) string, now time.Time) int {
	root, err := stagingRoot(getenv)
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "Cannot find the folder of pulled files: %v\n", err)
		return 2
	}
	return printPrunePlan(out, errOut, root, savedBlackboxFolders(getenv), now)
}

// savedBlackboxFolders reads the folders the saved Blackbox list points at, the same list the app keeps.
func savedBlackboxFolders(getenv func(string) string) func() ([]string, error) {
	return func() ([]string, error) {
		var bb blackboxLister
		if wired := wireSaved(getenv, storageFor(getenv)); wired.bb != nil {
			bb = wired.bb
		} else {
			list, err := bbsaved.NewDefault(getenv)
			if err != nil {
				return nil, err
			}
			bb = list
		}
		entries, err := bb.List()
		if err != nil {
			return nil, err
		}
		var keep []string
		for _, e := range entries {
			if e.Kind == blackbox.LocFolder {
				keep = append(keep, e.Location, e.Canon)
			}
		}
		return keep, nil
	}
}

type blackboxLister interface {
	List() ([]bbsaved.Entry, error)
}

func printPrunePlan(out, errOut io.Writer, root string, keep func() ([]string, error), now time.Time) int {
	rep := pull.Prune(pull.PruneOptions{Root: root, Now: now, Keep: keep, DryRun: true})
	_, _ = fmt.Fprintf(out, "Pulled files folder: %s\n", rep.Root)
	_, _ = fmt.Fprintf(out, "Dry run: nothing is deleted. A folder is removed only when nothing in it changed for %d days and no saved Blackbox uses it.\n\n", int(pull.PruneMinAge/(24*time.Hour)))
	for _, it := range rep.Items {
		decision := "KEEP  "
		if it.Remove {
			decision = "REMOVE"
		}
		name := it.Server
		if it.Job != "" {
			name += "/" + it.Job
		}
		age := "-"
		if !it.Newest.IsZero() {
			age = fmt.Sprintf("%dd", int(it.Age/(24*time.Hour)))
		}
		_, _ = fmt.Fprintf(out, "%s  %-52s %10s  age %-5s %s\n", decision, name, humanSize(it.Bytes), age, it.Reason)
	}
	_, _ = fmt.Fprintln(out)
	_, _ = fmt.Fprintln(out, rep.Line())
	if rep.Err != "" {
		_, _ = fmt.Fprintf(errOut, "Cannot read the pulled files folder: %s\n", rep.Err)
		return 2
	}
	return 0
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGT"[exp])
}
