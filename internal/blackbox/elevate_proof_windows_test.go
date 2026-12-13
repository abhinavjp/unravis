//go:build windows && blackboxproof

package blackbox

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestSetProofPromptAnswerDeclineAndRestore(t *testing.T) {
	sentinel := errors.New("sentinel shellExecuteCall")
	orig := shellExecuteCall
	defer func() { shellExecuteCall = orig }()

	shellExecuteCall = func(context.Context, *shellExecuteInfo) (uintptr, uintptr, error) {
		return 0, 0, sentinel
	}

	prompts, restore := SetProofPromptAnswer(ProofDecline)
	exe := filepath.Join(t.TempDir(), "does-not-exist-unravis-blackbox.exe")

	_, err := (OSElevator{}).Run(context.Background(), exe, []string{"start"}, true)
	if !errors.Is(err, ErrDeclined) {
		t.Fatalf("Run error = %v, want ErrDeclined", err)
	}
	if got := prompts(); got != 1 {
		t.Fatalf("prompts() = %d, want 1", got)
	}

	restore()

	_, _, err = shellExecuteCall(context.Background(), nil)
	if !errors.Is(err, sentinel) {
		t.Fatalf("after restore, shellExecuteCall error = %v, want sentinel", err)
	}
	if got := prompts(); got != 1 {
		t.Fatalf("after restore, prompts() = %d, want 1", got)
	}
}
