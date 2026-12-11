package bbmongo

import (
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// DefaultPort is the MongoDB port used when an address names none.
const DefaultPort = 27017

// ErrAddress is the one error of ParseAddress. It never echoes the text it was given, because that text may carry a
// password the owner pasted by mistake.
var ErrAddress = errors.New("bbmongo: the Mongo address is not valid; use host:port or mongodb://host:port, without a user name or password")

var ErrAddressNotLocal = errors.New("bbmongo: the Mongo address cannot be accepted as a remote endpoint")

const RemoteWarning = "This address is another server. A Blackbox records the machine it runs on, so readings from here describe this PC, not that server. Install the Blackbox on that server to record it."

const RemoteVerifiedWarning = "The certificate is still checked and the password stays sealed. The Blackbox service will keep connecting to it over the network."
const RemoteInsecureWarning = "The certificate is NOT checked, so Unravis cannot tell whether it reached the right server."
const RemotePlainWarning = "This is another server and the connection would not be encrypted. Choose an Encryption setting, or choose Off on purpose."

// RemoteEncryptionWarning describes the protection used by a remote connection.
func RemoteEncryptionWarning(mode string) string {
	switch mode {
	case "", TLSModeOff:
		return RemotePlainWarning
	case TLSModeInsecure:
		return RemoteInsecureWarning
	default:
		return RemoteVerifiedWarning
	}
}

// Address returns the parsed endpoint in the driver's canonical host:port form.
func Address(host string, port int) string {
	return net.JoinHostPort(strings.ToLower(host), strconv.Itoa(port))
}

// ValidPinnedAddress accepts only canonical host:port with no scheme or login.
func ValidPinnedAddress(s string) bool {
	host, port, err := ParseAddress(s)
	return err == nil && s == Address(host, port) && CanPinHost(host)
}

// CanPinHost excludes IPv6 literals and special-use IPv4 literals from remote acceptance.
func CanPinHost(host string) bool {
	addr, err := netip.ParseAddr(host)
	return err != nil || pinnableIPv4(addr)
}

func pinnableIPv4(addr netip.Addr) bool {
	return addr.Is4() && (addr.IsGlobalUnicast() || addr.IsLoopback())
}

// SavedAddress extracts the single endpoint of a saved Mongo connection. URI
// login information and options are never passed on, and SRV and seed lists are refused.
func SavedAddress(uri string) (string, error) {
	rest := strings.TrimSpace(uri)
	lower := strings.ToLower(rest)
	switch {
	case strings.HasPrefix(lower, "mongodb+srv://"):
		return "", ErrAddress
	case strings.HasPrefix(lower, "mongodb://"):
		rest = rest[len("mongodb://"):]
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		rest = rest[i+1:]
	}
	if strings.LastIndex(rest, ":") <= strings.LastIndex(rest, "]") {
		rest += ":27017"
	}
	host, port, err := ParseAddress(rest)
	if err != nil {
		return "", err
	}
	return Address(host, port), nil
}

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
