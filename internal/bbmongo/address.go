package bbmongo

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"
)

// DefaultPort is the MongoDB port used when an address names none.
const DefaultPort = 27017

// ErrAddress is the one error of ParseAddress. It never echoes the text it was given, because that text may carry a
// password the owner pasted by mistake.
var ErrAddress = errors.New("bbmongo: the Mongo address is not valid; use host:port or mongodb://host:port, without a user name or password")

// ParseAddress reads one Mongo server address: host:port, mongodb://host:port, mongodb://host (port 27017) or [::1]:27017.
// It refuses a user:pass@ part, mongodb+srv://, a query string, a path and a host list, so the password can only ever
// go to the one host the owner typed. An IPv6 host comes back without its brackets.
func ParseAddress(s string) (host string, port int, err error) {
	s = strings.TrimSpace(s)
	hasScheme := false
	if len(s) >= 10 && strings.EqualFold(s[:10], "mongodb://") {
		s, hasScheme = s[10:], true
	}
	if s == "" || strings.ContainsAny(s, "@?/\\, #") || hasControl(s) {
		return "", 0, ErrAddress
	}
	hostPart, portPart, hasPort := splitHostPort(s)
	if !validHost(hostPart) || (!hasPort && !hasScheme) {
		return "", 0, ErrAddress
	}
	port = DefaultPort
	if hasPort {
		p, perr := strconv.Atoi(portPart)
		if perr != nil || p < 1 || p > 65535 || portPart != strconv.Itoa(p) {
			return "", 0, ErrAddress
		}
		port = p
	}
	return hostPart, port, nil
}

// splitHostPort splits s at the port colon. A bracketed IPv6 host is returned without brackets. A malformed
// bracket form returns an empty host, which validHost refuses.
func splitHostPort(s string) (host, port string, hasPort bool) {
	if strings.HasPrefix(s, "[") {
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return "", "", false
		}
		rest := s[end+1:]
		if rest == "" {
			return s[1:end], "", false
		}
		if !strings.HasPrefix(rest, ":") {
			return "", "", false
		}
		return s[1:end], rest[1:], true
	}
	i := strings.IndexByte(s, ':')
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+1:], true
}

// validHost accepts an IP address (no zone) or a plain DNS-style name.
func validHost(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	if a, err := netip.ParseAddr(h); err == nil {
		return a.Zone() == ""
	}
	for _, r := range h {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.'
		if !ok {
			return false
		}
	}
	return h[0] != '.' && h[len(h)-1] != '.'
}
