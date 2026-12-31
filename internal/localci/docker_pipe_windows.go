//go:build windows

package localci

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/winhide"
)

// checkDockerServer refuses a Docker that is not this account's own. While Docker Desktop is down its pipe name is free, and any account on the
// PC may take it and answer that every step passed.
func checkDockerServer(ctx context.Context) error {
	host := os.Getenv("DOCKER_HOST")
	if host == "" {
		cmd := exec.CommandContext(ctx, "docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
		winhide.Hide(cmd)
		out, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("cannot read which Docker this PC uses: %w", err)
		}
		host = strings.TrimSpace(string(out))
	}
	name, ok := strings.CutPrefix(host, "npipe:////./pipe/")
	if !ok || name == "" {
		return fmt.Errorf("docker is reached at %q, not over a Windows pipe, so who runs it cannot be checked", host)
	}
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	return checkPipeOwner(`\\.\pipe\`+strings.ReplaceAll(name, "/", `\`), me.User.Sid)
}

// checkPipeOwner is nil only when the program serving the pipe runs as want. Anything unreadable is refused.
func checkPipeOwner(pipe string, want *windows.SID) error {
	path, err := windows.UTF16PtrFromString(pipe)
	if err != nil {
		return err
	}
	var h windows.Handle
	for try := 0; ; try++ {
		// SECURITY_IDENTIFICATION: the server may see who asks but cannot act as us.
		h, err = windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
			windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) || try == 50 {
			return fmt.Errorf("cannot open the Docker pipe %s: %w", pipe, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var pid uint32
	if err := windows.GetNamedPipeServerProcessId(h, &pid); err != nil {
		return fmt.Errorf("cannot read which program serves %s: %w", pipe, err)
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return fmt.Errorf("the program serving %s (process %d) is not this account's: %w", pipe, pid, err)
	}
	defer func() { _ = windows.CloseHandle(proc) }()
	var token windows.Token
	if err := windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &token); err != nil {
		return fmt.Errorf("the program serving %s (process %d) is not this account's: %w", pipe, pid, err)
	}
	defer func() { _ = token.Close() }()
	user, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	if !user.User.Sid.Equals(want) {
		return fmt.Errorf("the program serving %s (process %d) runs as another account", pipe, pid)
	}
	return nil
}
