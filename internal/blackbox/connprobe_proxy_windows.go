package blackbox

import (
	"context"
	"errors"
	"net/url"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winhttpDLL           = windows.NewLazySystemDLL("winhttp.dll")
	procWinHTTPOpen      = winhttpDLL.NewProc("WinHttpOpen")
	procWinHTTPClose     = winhttpDLL.NewProc("WinHttpCloseHandle")
	procWinHTTPTimeouts  = winhttpDLL.NewProc("WinHttpSetTimeouts")
	procWinHTTPDefault   = winhttpDLL.NewProc("WinHttpGetDefaultProxyConfiguration")
	procWinHTTPUserProxy = winhttpDLL.NewProc("WinHttpGetIEProxyConfigForCurrentUser")
	procWinHTTPForURL    = winhttpDLL.NewProc("WinHttpGetProxyForUrl")
	procGlobalFree       = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")
)

type winhttpProxyInfo struct {
	accessType    uint32
	proxy, bypass *uint16
}

type winhttpUserProxy struct {
	autoDetect                   int32
	autoConfigURL, proxy, bypass *uint16
}

type winhttpAutoOptions struct {
	flags, autoDetectFlags uint32
	autoConfigURL          *uint16
	reserved               uintptr
	reserved2              uint32
	autoLogon              int32
}

// takeString copies a string Windows allocated and frees it.
func takeString(p *uint16) string {
	if p == nil {
		return ""
	}
	s := windows.UTF16PtrToString(p)
	_, _, _ = procGlobalFree.Call(uintptr(unsafe.Pointer(p))) //nolint:gosec // WinHTTP takes caller buffers
	return s
}

// systemProxy asks WinHTTP, in the order a Windows program meets them: the running account's auto detect or PAC script, its
// fixed proxy, then the machine's WinHTTP proxy. It returns the proxy host and port ("" for direct) and where it came from.
var systemProxy = func(ctx context.Context, u *url.URL, timeout time.Duration) (string, string, error) {
	type answer struct {
		proxy, source string
		err           error
	}
	done := make(chan answer, 1)
	go func() {
		p, s, err := winhttpProxy(u, timeout)
		done <- answer{p, s, err}
	}()
	select {
	case a := <-done:
		return a.proxy, a.source, a.err
	case <-ctx.Done():
		return "", "winhttp", ctx.Err()
	}
}

func winhttpProxy(u *url.URL, timeout time.Duration) (string, string, error) {
	var user winhttpUserProxy
	if r, _, _ := procWinHTTPUserProxy.Call(uintptr(unsafe.Pointer(&user))); r != 0 { //nolint:gosec // WinHTTP takes caller buffers
		pac, proxy, bypass := takeString(user.autoConfigURL), takeString(user.proxy), takeString(user.bypass)
		if pac != "" || user.autoDetect != 0 {
			p, source, err := pacProxy(u, pac, timeout)
			// Auto detect that finds no script falls through to the fixed settings, as Windows does.
			if pac != "" || err == nil {
				return p, source, err
			}
		}
		if proxy != "" {
			if bypassed(bypass, u.Hostname()) {
				return "", "winhttp", nil
			}
			return firstProxy(proxy), "winhttp", nil
		}
	}
	var def winhttpProxyInfo
	if r, _, _ := procWinHTTPDefault.Call(uintptr(unsafe.Pointer(&def))); r == 0 { //nolint:gosec // WinHTTP takes caller buffers
		return "", "winhttp", errors.New("the WinHTTP proxy setting could not be read")
	}
	proxy, bypass := takeString(def.proxy), takeString(def.bypass)
	const namedProxy = 3
	if def.accessType != namedProxy || proxy == "" {
		return "", "none", nil
	}
	if bypassed(bypass, u.Hostname()) {
		return "", "winhttp", nil
	}
	return firstProxy(proxy), "winhttp", nil
}

// autoLogon stays off: a proxy script server that asks for a sign-in must never receive this account's Windows logon.
func pacProxy(u *url.URL, pac string, timeout time.Duration) (string, string, error) {
	const noProxy, autoDetect, configURL, dhcp, dns = 1, 1, 2, 1, 2
	source := "auto-detect"
	opt := winhttpAutoOptions{flags: autoDetect, autoDetectFlags: dhcp | dns}
	if pac != "" {
		source = "pac"
		p, err := windows.UTF16PtrFromString(pac)
		if err != nil {
			return "", source, err
		}
		opt = winhttpAutoOptions{flags: configURL, autoConfigURL: p}
	}
	agent, _ := windows.UTF16PtrFromString("unravis-probe")
	h, _, err := procWinHTTPOpen.Call(uintptr(unsafe.Pointer(agent)), noProxy, 0, 0, 0) //nolint:gosec // WinHTTP takes caller buffers
	if h == 0 {
		return "", source, err
	}
	defer func() { _, _, _ = procWinHTTPClose.Call(h) }()
	ms := uintptr(timeout.Milliseconds()) //nolint:gosec // a millisecond timeout the caller bounded
	_, _, _ = procWinHTTPTimeouts.Call(h, ms, ms, ms, ms)
	target, uerr := windows.UTF16PtrFromString(u.String())
	if uerr != nil {
		return "", source, uerr
	}
	var info winhttpProxyInfo
	r, _, err := procWinHTTPForURL.Call(h, uintptr(unsafe.Pointer(target)), uintptr(unsafe.Pointer(&opt)), uintptr(unsafe.Pointer(&info))) //nolint:gosec // WinHTTP takes caller buffers
	if r == 0 {
		return "", source, err
	}
	proxy := takeString(info.proxy)
	_ = takeString(info.bypass)
	return firstProxy(proxy), source, nil
}
