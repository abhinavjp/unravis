package winhide

import (
	"os/exec"
	"testing"
)

func TestHideNilSysProcAttr(t *testing.T) {
	cmd := exec.Command("git", "version")
	Hide(cmd)
}
