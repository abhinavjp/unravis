//go:build windows

package cmdtree

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/ops/auditlog"
	"api-audit-explorer/internal/ops/guard"
)

const (
	testMutexInitialOwner = 0x1
	testMutexAllAccess    = 0x1F0001
)

// holdSlots takes the two reader slots of the guard (two named mutexes, prefix-0 and prefix-1) the way two other readers would, WITHOUT
// calling guard.Enter: Enter also puts the calling process into a job with a memory limit, and a test binary must not do that to itself.
// A mutex belongs to the thread that took it, so one goroutine, pinned to its thread, takes both and gives them back. The cleanup
// releases them and closes every handle.
func holdSlots(t *testing.T, prefix string, n int) {
	t.Helper()
	release, done, ready := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		defer close(done)
		runtime.LockOSThread() // never unlocked: the thread ends with this goroutine
		var held []windows.Handle
		defer func() {
			for _, h := range held {
				_ = windows.ReleaseMutex(h)
				_ = windows.CloseHandle(h)
			}
		}()
		for i := 0; i < n; i++ {
			name, err := windows.UTF16PtrFromString(fmt.Sprintf("%s-%d", prefix, i))
			if err != nil {
				ready <- err
				return
			}
			h, err := windows.CreateMutexEx(nil, name, testMutexInitialOwner, testMutexAllAccess)
			if h == 0 {
				ready <- fmt.Errorf("create slot %d: %w", i, err)
				return
			}
			held = append(held, h)
		}
		ready <- nil
		<-release
	}()
	if err := <-ready; err != nil {
		<-done
		t.Fatal(err)
	}
	t.Cleanup(func() { close(release); <-done })
}

// Two readers are running (their slots are held); the third is told busy: exit 7, INCOMPLETE, a `refused` line in the audit log, and
// the verb never ran. This goes through the real guard (the slot is taken before the job, so the test process is not put into a job).
func TestOpsThirdReaderIsBusyWithExit7AndALoggedRefusal(t *testing.T) {
	e := newOpsEnv(t).seed()
	opsGuardEnter = guard.Enter // the real one
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	prefix := `Global\unravis-ops-test-cmdtree-` + hex.EncodeToString(b)
	opsGuardLimits = guard.Limits{SlotPrefix: prefix, BusyWait: 300 * time.Millisecond}
	holdSlots(t, prefix, guard.DefaultMaxReaders)

	r := e.probe()
	if r.code != 7 || errCode(t, r) != "INCOMPLETE" || !strings.Contains(errMessage(t, r), "Another read is running") {
		t.Fatalf("%+v", r)
	}
	if e.calls != 0 {
		t.Error("the verb ran while two readers held the slots")
	}
	recs := e.records()
	if len(recs) != 1 || recs[0].Outcome != auditlog.Refused || recs[0].Code != "INCOMPLETE" {
		t.Errorf("audit %+v", recs)
	}
}
