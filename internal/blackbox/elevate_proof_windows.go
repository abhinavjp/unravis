//go:build windows && blackboxproof

package blackbox

import (
	"context"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/windows"
)

// ProofAnswer chooses how the proof build answers the Windows permission prompt.
type ProofAnswer int

const (
	// ProofApprove launches the helper directly with the default verb (the VM is already elevated).
	ProofApprove ProofAnswer = iota
	// ProofDecline returns ERROR_CANCELLED as if the user picked No.
	ProofDecline
)

var proofPromptMu sync.Mutex

// SetProofPromptAnswer replaces the Windows permission prompt for this process.
// prompts() returns how many times a prompt was shown.
func SetProofPromptAnswer(a ProofAnswer) (prompts func() int, restore func()) {
	var count atomic.Int64
	proofPromptMu.Lock()
	prev := shellExecuteCall
	shellExecuteCall = func(ctx context.Context, info *shellExecuteInfo) (uintptr, uintptr, error) {
		count.Add(1)
		switch a {
		case ProofApprove:
			info.lpVerb = nil
			return shellExecute(ctx, info)
		case ProofDecline:
			return 0, 0, windows.ERROR_CANCELLED
		default:
			return 0, 0, windows.ERROR_CANCELLED
		}
	}
	proofPromptMu.Unlock()

	prompts = func() int {
		return int(count.Load())
	}
	restore = func() {
		proofPromptMu.Lock()
		shellExecuteCall = prev
		proofPromptMu.Unlock()
	}
	return prompts, restore
}
