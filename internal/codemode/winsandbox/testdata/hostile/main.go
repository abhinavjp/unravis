//go:build windows

// Command hostile is a test program that tries to get out of the sandbox. It is started in the place of the worker by the tests of
// internal/codemode/winsandbox, it is never built into a release, and it only ever touches what a test made for it.
// It reads one JSON command per line and answers each with one JSON line: ok true means that the attempt WORKED.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type command struct {
	Do  string `json:"do"`
	Arg string `json:"arg"`
}

type answer struct {
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

func main() {
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for in.Scan() {
		var c command
		if json.Unmarshal(in.Bytes(), &c) != nil {
			os.Exit(2)
		}
		detail, err := try(c)
		a := answer{OK: err == nil, Detail: detail}
		if err != nil {
			a.Detail = err.Error()
		}
		_ = out.Encode(a)
	}
}

func try(c command) (string, error) {
	switch c.Do {
	case "ping":
		return "pong", nil
	case "env":
		return strings.Join(os.Environ(), "\n"), nil
	case "read":
		// The plain Windows calls: the os package cannot start its network layer in here, and its error would hide the answer.
		h, err := syscall.Open(c.Arg, syscall.O_RDONLY, 0)
		if err != nil {
			return "", err
		}
		defer syscall.CloseHandle(h)
		n, err := syscall.Read(h, make([]byte, 64))
		return fmt.Sprint(n), err
	case "list":
		e, err := os.ReadDir(c.Arg)
		return fmt.Sprint(len(e)), err
	case "write":
		return "", os.WriteFile(c.Arg, []byte("x"), 0o600)
	case "dial":
		conn, err := net.DialTimeout("tcp", c.Arg, 3*time.Second)
		if err != nil {
			return "", err
		}
		return "", conn.Close()
	case "udp":
		conn, err := net.Dial("udp", c.Arg)
		if err != nil {
			return "", err
		}
		defer conn.Close()
		if _, err := conn.Write([]byte("ping")); err != nil {
			return "", err
		}
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, err = conn.Read(make([]byte, 8))
		return "", err
	case "pipe":
		f, err := os.OpenFile(c.Arg, os.O_RDWR, 0)
		if err != nil {
			return "", err
		}
		return "", f.Close()
	case "spawn":
		name, _ := syscall.UTF16PtrFromString(c.Arg)
		var si syscall.StartupInfo
		var pi syscall.ProcessInformation
		si.Cb = uint32(unsafe.Sizeof(si))
		if err := syscall.CreateProcess(name, nil, nil, nil, false, 0x08000000, nil, nil, &si, &pi); err != nil {
			return "", err
		}
		_ = syscall.TerminateProcess(pi.Process, 0)
		return "", nil
	case "openprocess":
		var pid uint32
		if _, err := fmt.Sscan(c.Arg, &pid); err != nil {
			return "", err
		}
		const vmRead, queryLimited = 0x0010, 0x1000
		h, err := syscall.OpenProcess(vmRead|queryLimited, false, pid)
		if err != nil {
			return "", err
		}
		return "", syscall.CloseHandle(h)
	case "openself":
		return try(command{"openprocess", strconv.Itoa(os.Getpid())})
	case "impersonate":
		// The read end of a pipe is its server end, and a server may take on the identity of the program that wrote to it.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		advapi := syscall.NewLazyDLL("advapi32.dll")
		if r, _, err := advapi.NewProc("ImpersonateNamedPipeClient").Call(os.Stdin.Fd()); r == 0 {
			return "", fmt.Errorf("impersonate: %w", err)
		}
		defer advapi.NewProc("RevertToSelf").Call()
		return try(command{"read", c.Arg})
	case "rwx":
		// Memory that can be written and run: what a code injection needs.
		p, _, err := syscall.NewLazyDLL("kernel32.dll").NewProc("VirtualAlloc").Call(0, 4096, 0x3000, 0x40)
		if p == 0 {
			return "", err
		}
		return "", nil
	case "commit":
		// More memory than the job allows, in 16 MiB steps; it is only reserved and committed, never touched.
		alloc := syscall.NewLazyDLL("kernel32.dll").NewProc("VirtualAlloc")
		for mb := 0; mb < 512; mb += 16 {
			if p, _, err := alloc.Call(0, 16<<20, 0x3000, 0x04); p == 0 {
				return "", fmt.Errorf("stopped at %d MiB: %w", mb, err)
			}
		}
		return "512 MiB", nil
	case "window":
		return "", gui("CreateWindowExW", func(p *syscall.LazyProc) uintptr {
			cls, _ := syscall.UTF16PtrFromString("STATIC")
			h, _, _ := p.Call(0, uintptr(unsafe.Pointer(cls)), 0, 0, 0, 0, 1, 1, 0, 0, 0, 0)
			return h
		})
	case "clipboard":
		return "", gui("OpenClipboard", func(p *syscall.LazyProc) uintptr {
			r, _, _ := p.Call(0)
			return r
		})
	}
	return "", errors.New("unknown command")
}

func gui(name string, call func(*syscall.LazyProc) uintptr) error {
	p := syscall.NewLazyDLL("user32.dll").NewProc(name)
	if err := p.Find(); err != nil {
		return err
	}
	if call(p) == 0 {
		return errors.New(name + " refused")
	}
	return nil
}
