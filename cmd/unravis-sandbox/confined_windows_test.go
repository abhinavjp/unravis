//go:build windows

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"api-audit-explorer/internal/codemode"
	"api-audit-explorer/internal/codemode/winsandbox"
)

// With UNRAVIS_SANDBOX_TESTS=1 the whole suite runs its workers in the real sandbox (BL-375): the limits, the escapes and the frame
// errors must end the same way there. The variable is set by .github/workflows/code-sandbox.yml.
func init() {
	if os.Getenv("UNRAVIS_SANDBOX_TESTS") != "1" {
		return
	}
	confinedStart = func(t *testing.T) *worker {
		t.Helper()
		b, err := os.ReadFile(workerBin)
		if err != nil {
			t.Fatal(err)
		}
		if err := winsandbox.GrantWorkerAccess(filepath.Dir(workerBin)); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b)
		sp := winsandbox.New(workerBin, hex.EncodeToString(sum[:]))
		sp.AllowSession0 = true
		wk, err := sp.Start(t.Context(), codemode.SpawnOptions{})
		if err != nil {
			t.Fatalf("start in the sandbox: %v", err)
		}
		return attach(t, wk.Stdin(), wk.Stdout(), &bytes.Buffer{}, wk.Kill, func() int {
			if err := wk.Wait(); err != nil {
				return -1
			}
			// A run that comes near the memory cap of the sandbox (256 MiB) would sooner or later die of it instead of ending with its code.
			if peak := wk.(interface{ PeakCommit() uint64 }).PeakCommit(); peak > 192<<20 {
				t.Errorf("the worker committed %d MiB", peak>>20)
			} else {
				t.Logf("peak commit %d MiB", peak>>20)
			}
			return wk.(interface{ ExitCode() int }).ExitCode()
		})
	}
}
