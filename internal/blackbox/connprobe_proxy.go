package blackbox

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// probeProxy says whether an HTTPS request to host would go direct or through a proxy: the HTTP_PROXY environment first,
// then what Windows is set to (connprobe_proxy_windows.go). A proxy is named by host and port only, scrubbed; a user name
// or password in the setting is never read out.
func probeProxy(ctx context.Context, host string, port int, timeout time.Duration, scrub *Scrubber) *ProbeProxyResult {
	u := &url.URL{Scheme: "https", Host: net.JoinHostPort(host, strconv.Itoa(port))}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if p, err := probeEnvProxy(&http.Request{URL: u}); err != nil {
		return &ProbeProxyResult{State: "failed", Source: "environment"}
	} else if p != nil {
		return &ProbeProxyResult{State: "ok", Route: "proxy", Source: "environment", Proxy: scrub.Name(p.Host)}
	}
	proxy, source, err := systemProxy(ctx, u, timeout)
	switch {
	case err != nil:
		return &ProbeProxyResult{State: "failed", Source: source}
	case proxy == "":
		return &ProbeProxyResult{State: "ok", Route: "direct", Source: source}
	}
	return &ProbeProxyResult{State: "ok", Route: "proxy", Source: source, Proxy: scrub.Name(proxy)}
}

var probeEnvProxy = http.ProxyFromEnvironment

// firstProxy is the HTTPS entry of a Windows proxy list ("host:port" or "http=a:1;https=b:2"), without any user name.
func firstProxy(list string) string {
	pick := ""
	for _, part := range strings.FieldsFunc(list, func(r rune) bool { return r == ';' || r == ' ' }) {
		scheme, addr, keyed := strings.Cut(part, "=")
		if !keyed {
			scheme, addr = "", part
		}
		if keyed && !strings.EqualFold(scheme, "https") {
			continue
		}
		if i := strings.Index(addr, "://"); i >= 0 {
			addr = addr[i+3:]
		}
		addr = strings.TrimSuffix(addr[strings.LastIndex(addr, "@")+1:], "/")
		if pick == "" || keyed {
			pick = addr
		}
	}
	return pick
}

// bypassed says whether a Windows bypass list ("*.corp.local;<local>") covers host.
func bypassed(list, host string) bool {
	host = strings.ToLower(host)
	for _, p := range strings.FieldsFunc(strings.ToLower(list), func(r rune) bool { return r == ';' || r == ' ' }) {
		if p == "<local>" {
			if !strings.Contains(host, ".") {
				return true
			}
			continue
		}
		if wildcardMatch(p, host) {
			return true
		}
	}
	return false
}

func wildcardMatch(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == s
	}
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	for _, p := range parts[1 : len(parts)-1] {
		i := strings.Index(s, p)
		if i < 0 {
			return false
		}
		s = s[i+len(p):]
	}
	return strings.HasSuffix(s, parts[len(parts)-1])
}
