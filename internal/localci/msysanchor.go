package localci

import (
	"bufio"
	"os/exec"
	"time"

	"api-audit-explorer/internal/winhide"
)

// Git Bash mounts /tmp once for the whole Windows user session, from the TEMP of whichever MSYS process starts first,
// and keeps it while any of them runs. A job's first bash step carries the run's short TEMP: with no other Git Bash open,
// every later Git Bash of the owner got /tmp pointing into that folder, which is deleted with the run (BL-1389).
// startMsysAnchor starts one bash with the owner's own environment first and holds it for the run, so the mount is the
// owner's. It ends when its input closes: at release, or with the agent. Best effort: without bash it does nothing.
func startMsysAnchor(base []string) (cmd *exec.Cmd, release func()) {
	none := func() {}
	bash, err := findBash()
	if err != nil {
		return nil, none
	}
	c := exec.Command(bash, "--noprofile", "--norc", "-c", "echo ready; read -r _ || :") //nolint:gosec // fixed script
	winhide.Hide(c)
	c.Env = base
	in, err := c.StdinPipe()
	if err != nil {
		return nil, none
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, none
	}
	if err := c.Start(); err != nil {
		return nil, none
	}
	// Wait until bash runs, or a step could still be first.
	ready := make(chan struct{})
	go func() {
		_, _ = bufio.NewReader(out).ReadString('\n')
		close(ready)
	}()
	select {
	case <-ready:
	case <-time.After(30 * time.Second):
	}
	return c, func() {
		_ = in.Close()
		c.WaitDelay = 5 * time.Second
		kill := time.AfterFunc(10*time.Second, func() { _ = c.Process.Kill() })
		defer kill.Stop()
		_ = c.Wait()
	}
}
