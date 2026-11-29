package hsaction

import "os/exec"

func spawnDetached(exe string, args []string, dir string) error {
	c := exec.Command(exe, args...) //nolint:gosec // the command is the start line this PC wrote itself
	c.Dir = dir
	detach(c)
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}
