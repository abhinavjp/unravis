package cicli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/localci"
)

// branchHost records which branches the agent asks about, and serves one broken setting file.
type branchHost struct {
	*fakeHost
	mu    sync.Mutex
	asked []string
}

func (h *branchHost) BranchTip(_ context.Context, _, branch, _ string) (localci.BranchInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked = append(h.asked, branch)
	return localci.BranchInfo{SHA: strings.Repeat("1", 40)}, nil
}

func (h *branchHost) FileAt(_ context.Context, _, _, path string) ([]byte, error) {
	if path == ".github/local-ci.yml" {
		return []byte("schedule:\n  a.yml: [\"@daily\"]\n"), nil
	}
	// a workflow that has moved to the setting: it has no on.schedule entry any more
	return []byte("on:\n  workflow_dispatch:\njobs:\n  j:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo\n"), nil
}

func (h *branchHost) branches() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.asked)
}

func TestServeScheduleBranch(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"default":  {nil, "develop"},
		"explicit": {[]string{"--schedule-branch", "trunk"}, "trunk"},
		// a broken setting is reported and does not end the agent, flags or not
		"with a flag": {[]string{"--schedule", "a.yml"}, "develop"},
	} {
		t.Run(name, func(t *testing.T) {
			h := &branchHost{fakeHost: &fakeHost{}}
			old := newHost
			newHost = func([]string) localci.Host { return h }
			t.Cleanup(func() { newHost = old })
			state := filepath.Join(t.TempDir(), "store")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var so, se safeBuf
			done := make(chan int, 1)
			go func() {
				done <- realMain(ctx, append([]string{"serve", "--repo", "acme/widgets", "--state", state, "--in-process", "--no-push", "--no-status", "--no-claims",
					"--no-keep-awake", "--no-release-pause", "--interval", "100ms", "--name", "t1"}, tc.args...), &so, &se, os.Environ())
			}()
			waitFor(t, "the broken setting to be reported", 30*time.Second, func() bool {
				return strings.Contains(so.String(), "poll: ") && strings.Contains(so.String(), "local-ci.yml")
			})
			cancel()
			select {
			case code := <-done:
				if code != exitOK {
					t.Fatalf("serve exit %d\n%s\n%s", code, so.String(), se.String())
				}
			case <-time.After(30 * time.Second):
				t.Fatalf("serve did not stop\n%s", so.String())
			}
			for _, b := range h.branches() {
				if b != tc.want {
					t.Fatalf("asked for branch %q, want %q", b, tc.want)
				}
			}
		})
	}
}
