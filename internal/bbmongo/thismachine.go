package bbmongo

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"
)

const lookupTimeout = 3 * time.Second

// lookupIP and ownAddrs are variables so tests can fake the name service and the network interfaces.
var (
	lookupIP = net.DefaultResolver.LookupIPAddr
	ownAddrs = interfaceAddrs
)

// interfaceAddrs lists the addresses of this machine's own network interfaces.
func interfaceAddrs() ([]netip.Addr, error) {
	list, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	out := make([]netip.Addr, 0, len(list))
	for _, a := range list {
		var ip net.IP
		switch v := a.(type) {
		case *net.IPNet:
			ip = v.IP
		case *net.IPAddr:
			ip = v.IP
		}
		if addr, ok := netip.AddrFromSlice(ip); ok {
			out = append(out, addr.Unmap())
		}
	}
	return out, nil
}

// localV4 says whether a is an IPv4 loopback address or an address of one of this machine's own interfaces.
func localV4(a netip.Addr, own []netip.Addr) bool {
	a = a.Unmap()
	if !a.Is4() || a.IsUnspecified() || a.IsMulticast() || a.IsLinkLocalUnicast() || a == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return false // never an address a program accepts a login on
	}
	return a.IsLoopback() || slices.Contains(own, a)
}

// ThisMachine says whether host (a name or an IPv4 literal) is this machine, and returns the IPv4 addresses it stands for
// (loopback first, without repeats) so a caller can dial the literal. A name is ok only when it resolves to at least one IPv4
// address and every IPv4 address is loopback or one of this machine's own. IPv6 is never ok: the connection and the
// listener-owner check are IPv4 only.
func ThisMachine(ctx context.Context, host string) (ips []netip.Addr, ok bool) {
	ips, _, _ = machineTarget(ctx, host)
	return ips, len(ips) != 0
}

// machineTarget also returns the first IPv4 candidate when the host is remote.
// Both decisions use one lookup. A mixed name or wildcard can still reach a local listener.
func machineTarget(ctx context.Context, host string) (local []netip.Addr, first netip.Addr, checkOwner bool) {
	if strings.EqualFold(host, "localhost") {
		return []netip.Addr{netip.AddrFrom4([4]byte{127, 0, 0, 1})}, netip.Addr{}, true
	}
	own, err := ownAddrs()
	if err != nil {
		own = nil // nothing but loopback is local
	}
	if a, perr := netip.ParseAddr(host); perr == nil {
		if a.Is4() && localV4(a, own) {
			return []netip.Addr{a}, netip.Addr{}, true
		}
		a = a.Unmap()
		if a.Is4() {
			return nil, a, mustCheckOwner(a, own)
		}
		return nil, netip.Addr{}, false
	}
	if host == "" {
		return nil, netip.Addr{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	found, err := lookupIP(ctx, host)
	if err != nil {
		return nil, netip.Addr{}, false
	}
	var ips []netip.Addr
	for _, f := range found {
		a, good := netip.AddrFromSlice(f.IP)
		if !good {
			continue
		}
		if a = a.Unmap(); a.Is4() {
			ips = append(ips, a)
		}
	}
	if len(ips) == 0 {
		return nil, netip.Addr{}, false
	}
	first = ips[0]
	for _, a := range ips {
		if !localV4(a, own) {
			return nil, first, mustCheckOwner(first, own)
		}
	}
	// loopback first: mongod binds 127.0.0.1 by default, so that is the address most likely to answer
	slices.SortFunc(ips, func(x, y netip.Addr) int {
		if x.IsLoopback() != y.IsLoopback() {
			if x.IsLoopback() {
				return -1
			}
			return 1
		}
		return x.Compare(y)
	})
	return slices.Compact(ips), netip.Addr{}, true
}

func mustCheckOwner(a netip.Addr, own []netip.Addr) bool {
	return a.IsLoopback() || a.IsUnspecified() || slices.Contains(own, a)
}

// ThisMachineHost is ThisMachine for a caller that only needs the answer.
func ThisMachineHost(host string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	_, ok := ThisMachine(ctx, host)
	return ok
}
