package hsaction

import "os/exec"

func spawnDetached(exe string, args []string, dir string) error {
	c := exec.Command(exe, args...)
	c.Dir = dir
	detach(c)
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}
