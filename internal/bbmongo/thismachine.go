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
	return pinnableIPv4(a) && (a.IsLoopback() || slices.Contains(own, a))
}

// ThisMachine says whether host (a name or an IPv4 literal) is this machine, and returns the IPv4 addresses it stands for
// (loopback first, without repeats) so a caller can dial the literal. A name is ok only when it resolves to at least one IPv4
// address and every IPv4 address is loopback or one of this machine's own. IPv6 is never ok: the connection and the
// listener-owner check are IPv4 only.
func ThisMachine(ctx context.Context, host string) (ips []netip.Addr, ok bool) {
	ips, _, local, _ := machineTarget(ctx, host, false)
	if !local {
		return nil, false
	}
	return ips, true
}

// EndpointForSetup classifies the host and takes the candidate IP for a remote pin from the same lookup.
// It refuses a special-use address in the first position rather than changing the target.
func EndpointForSetup(ctx context.Context, host string) (local bool, remoteIP string, err error) {
	if !CanPinHost(host) {
		return false, "", ErrAddressNotLocal
	}
	ips, _, local, _ := machineTarget(ctx, host, false)
	if local {
		return true, "", nil
	}
	if len(ips) == 0 {
		return false, "", ErrUnreachable
	}
	if !pinnableIPv4(ips[0]) {
		return false, "", ErrAddressNotLocal
	}
	return false, ips[0].String(), nil
}

// machineTarget classifies the addresses from one lookup and returns the local interface list
// so the dialer can check ownership of the selected address, even for a mixed name.
func machineTarget(ctx context.Context, host string, pinned bool) (ips, own []netip.Addr, local bool, err error) {
	if !pinned && strings.EqualFold(host, "localhost") {
		return resolveIPv4(ctx, host), nil, true, nil
	}
	own, err = ownAddrs()
	if err != nil {
		if pinned {
			return nil, nil, false, ErrUntrustedListener
		}
		own = nil // nothing but loopback is local
	}
	ips = resolveIPv4(ctx, host)
	if len(ips) == 0 {
		return nil, own, false, nil
	}
	for _, a := range ips {
		if !localV4(a, own) {
			return ips, own, false, nil
		}
	}
	// loopback first: mongod binds 127.0.0.1 by default
	slices.SortFunc(ips, func(x, y netip.Addr) int {
		if x.IsLoopback() != y.IsLoopback() {
			if x.IsLoopback() {
				return -1
			}
			return 1
		}
		return x.Compare(y)
	})
	return slices.Compact(ips), own, true, nil
}

func resolveIPv4(ctx context.Context, host string) []netip.Addr {
	if strings.EqualFold(host, "localhost") {
		return []netip.Addr{netip.AddrFrom4([4]byte{127, 0, 0, 1})}
	}
	if a, err := netip.ParseAddr(host); err == nil {
		if a.Is4() {
			return []netip.Addr{a}
		}
		return nil
	}
	if host == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	found, err := lookupIP(ctx, strings.ToLower(host))
	if err != nil {
		return nil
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
	return ips
}

// ThisMachineHost is ThisMachine for a caller that only needs the answer.
func ThisMachineHost(host string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	_, ok := ThisMachine(ctx, host)
	return ok
}
