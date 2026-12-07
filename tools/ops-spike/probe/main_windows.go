package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"api-audit-explorer/internal/keeperwire"
	"api-audit-explorer/tools/ops-spike/winprobe"
	"golang.org/x/sys/windows"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "probe mode required")
		os.Exit(1)
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(mode string, args []string) error {
	switch mode {
	case "pipe":
		return pipeClient(args[0])
	case "allocate", "stream":
		return memory(mode)
	case "start-child":
		return startChild(args[0])
	case "hold-child":
		return holdChild(args[0], args[1])
	case "priority":
		return priority()
	case "scheduled-priority":
		return scheduledPriority()
	case "semaphore", "slots":
		wait, err := strconv.ParseUint(args[1], 10, 32)
		if err != nil {
			return err
		}
		var inherited []windows.Handle
		for _, arg := range args[2:] {
			h, err := strconv.ParseUint(arg, 10, strconv.IntSize)
			if err != nil {
				return err
			}
			inherited = append(inherited, windows.Handle(h))
		}
		return holdSlot(mode, args[0], uint32(wait), inherited)
	default:
		return fmt.Errorf("unknown probe mode %q", mode)
	}
}

func pipeClient(name string) error {
	// The client fixture can only reach randomly named spike pipes. The
	// production dialer's owner and session checks are for a real Keeper.
	if !strings.HasPrefix(name, `\\.\pipe\UnravisOpsR0-`) {
		return errors.New("expected a spike pipe name")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := (keeperwire.PipeDialer{Name: name}).Dial(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	if _, err := conn.Write([]byte{1}); err != nil {
		return err
	}
	_, err = io.ReadFull(conn, make([]byte, 1))
	return err
}

func scheduledPriority() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	report := filepath.Join(filepath.Dir(exe), "priority.txt")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "priority") //nolint:gosec // G204: spike re-executes its own binary with a fixed argument
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: winprobe.DetachedFlags}
	cmd.Stdin = strings.NewReader("probe\n")
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		out = fmt.Appendf(out, "priority child: %v\n", runErr)
	}
	if err := os.WriteFile(report+".tmp", out, 0o600); err != nil {
		return err
	}
	return os.Rename(report+".tmp", report)
}
