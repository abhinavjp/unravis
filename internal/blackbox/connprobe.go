package blackbox

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"math"
	"net"
	"net/netip"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"
)

// Connection probes for an investigation. Nothing here is scheduled or runs on its own: a probe runs only when a person or
// their tool asks for it and names the checks, so it costs nothing while idle. Nothing is recorded or sent anywhere: the
// answer goes to the caller only. The only addresses reached are the dependencies already saved on this installation
// (there is no way to pass a host), this PC's proxy settings and the fixed cloud metadata address (connprobe_cloud.go).

// The checks a probe can be asked for. None is on by default and there is no "all".
const (
	ProbeDNS         = "dns"
	ProbeTLS         = "tls"
	ProbeProxy       = "proxy"
	ProbeCloud       = "cloud-metadata"
	ProbeAzureEvents = "azure-scheduled-events"
)

// ProbeCheckNames are the check names, in the order they are shown.
func ProbeCheckNames() []string {
	return []string{ProbeDNS, ProbeTLS, ProbeProxy, ProbeCloud, ProbeAzureEvents}
}

// AzureEventsWarning is shown whenever the Azure scheduled events check runs.
const AzureEventsWarning = "azure-scheduled-events: the first call from a virtual machine switches Azure Scheduled Events on for it. " +
	"Azure may then wait for an approval, or up to its notice time, before planned maintenance."

// The time limit of one check, in seconds.
const (
	ProbeDefaultTimeout = 5
	ProbeMaxTimeout     = 15
	probeMaxTargets     = 16
)

// ErrProbeRequest is a request that names no check, an unknown one or a time limit out of range.
var ErrProbeRequest = errors.New("the probe request is not valid")

// ErrProbeNoRecorder is the answer where no recorder is set up, or its settings cannot be read.
var ErrProbeNoRecorder = errors.New("the settings of a Blackbox recorder on this computer could not be read: run this on the server where the recorder is installed, as an administrator")

// ProbeRequest says what to check.
type ProbeRequest struct {
	Checks         []string `json:"checks"`
	ShowNames      bool     `json:"showNames,omitempty"`
	TimeoutSeconds int      `json:"timeoutSeconds,omitempty"`
}

// Validate checks the names and the time limit and fills the default limit.
func (r *ProbeRequest) Validate() error {
	names := strings.Join(ProbeCheckNames(), ", ")
	if len(r.Checks) == 0 {
		return fmt.Errorf("%w: name the checks to run (%s); none runs by default", ErrProbeRequest, names)
	}
	for _, c := range r.Checks {
		if !slices.Contains(ProbeCheckNames(), c) {
			return fmt.Errorf("%w: there is no such check; the checks are %s", ErrProbeRequest, names)
		}
	}
	if r.TimeoutSeconds == 0 {
		r.TimeoutSeconds = ProbeDefaultTimeout
	}
	if r.TimeoutSeconds < 1 || r.TimeoutSeconds > ProbeMaxTimeout {
		return fmt.Errorf("%w: the time limit is 1 to %d seconds", ErrProbeRequest, ProbeMaxTimeout)
	}
	return nil
}

// ProbeDNSResult is one name lookup.
type ProbeDNSResult struct {
	// State is ok, not-found, timeout, failed or address (the dependency is saved as an address, so nothing is looked up).
	State   string   `json:"state"`
	Millis  int64    `json:"millis"`
	Count   int      `json:"count"`
	Answers []string `json:"answers"`
}

// ProbeTLSResult is one TLS handshake. No certificate name or subject is kept.
type ProbeTLSResult struct {
	// State is ok, off (the dependency is saved without encryption), timeout or failed.
	State    string `json:"state"`
	Millis   int64  `json:"millis"`
	Protocol string `json:"protocol,omitempty"`
	// DaysToExpiry is the days until the first certificate of the chain the server sent ends; negative once it has.
	DaysToExpiry *int     `json:"daysToExpiry,omitempty"`
	ChainLength  int      `json:"chainLength,omitempty"`
	ChainErrors  []string `json:"chainErrors"`
}

// ProbeProxyResult is how an HTTPS request from this account would reach a dependency's host.
type ProbeProxyResult struct {
	// State is ok or failed.
	State string `json:"state"`
	// Route is direct or proxy.
	Route string `json:"route,omitempty"`
	// Source is none, environment, winhttp, pac or auto-detect.
	Source string `json:"source,omitempty"`
	Proxy  string `json:"proxy,omitempty"`
}

// ProbeTarget is one saved dependency and what was asked about it.
type ProbeTarget struct {
	// Kind is redis, mongo or file-share.
	Kind  string            `json:"kind"`
	Name  string            `json:"name"`
	Port  int               `json:"port"`
	DNS   *ProbeDNSResult   `json:"dns,omitempty"`
	TLS   *ProbeTLSResult   `json:"tls,omitempty"`
	Proxy *ProbeProxyResult `json:"proxy,omitempty"`
}

// ProbeAnswer is what one probe found.
type ProbeAnswer struct {
	At          time.Time         `json:"at"`
	Checks      []string          `json:"checks"`
	NamesShown  bool              `json:"namesShown"`
	Targets     []ProbeTarget     `json:"targets"`
	Cloud       *ProbeCloudResult `json:"cloud,omitempty"`
	AzureEvents *ProbeAzureResult `json:"azureEvents,omitempty"`
	Notices     []string          `json:"notices"`
}

// probeDep is one saved dependency before anything is asked about it. It never leaves this package.
type probeDep struct {
	kind, host, pin string
	port            int
	// dial is the address to connect to for TLS: the pinned one, this machine for a local server, else the host.
	dial  string
	local bool
	tlsOn bool
	// verify and roots say how the recorder itself checks this certificate, so the answer matches what it sees.
	serverName string
	roots      *x509.CertPool
}

// probeDeps reads the saved dependencies of one installation. A variable so tests can name local fake servers.
var probeDeps = savedDependencies

// savedDependencies lists what this installation already connects to: the Redis and MongoDB saved in the recorder's sealed
// files (and the local one when it is encrypted), and the file shares the disk settings name. SQL Server is always on this
// PC, so there is nothing to look up for it.
func savedDependencies(cfg Config) (deps []probeDep, problems []string) {
	rdir, mdir := RedisDataDir(cfg.Folder), MongoDataDir(cfg.Folder)
	if bbredis.HasPassword(rdir) || bbredis.HasTLS(rdir) {
		if d, ok, err := redisDependency(cfg, rdir); err != nil {
			problems = append(problems, "the saved Redis setting could not be read (run as an administrator on the recorder's server)")
		} else if ok {
			deps = append(deps, d)
		}
	}
	prot, perr := mongoProtector()
	if perr == nil {
		c, found, err := bbmongo.LoadCredential(mdir, prot)
		switch {
		case err != nil:
			problems = append(problems, "the saved MongoDB setting could not be read (run as an administrator on the recorder's server)")
		case found && c.Host != "":
			d := probeDep{kind: "mongo", host: c.Host, dial: c.Host, port: c.Port, local: bbmongo.ThisMachineHost(c.Host), serverName: c.Host}
			if c.AcceptedRemoteIP != "" {
				d.pin, d.dial = c.AcceptedRemoteIP, c.AcceptedRemoteIP
			}
			if m := c.EffectiveTLSMode(); m != bbmongo.TLSModeOff {
				d.tlsOn = true
				if m == bbmongo.TLSModeCustom {
					d.roots = x509.NewCertPool()
					d.roots.AppendCertsFromPEM([]byte(c.CACert))
				}
			}
			deps = append(deps, d)
		}
	}
	if cfg.DiskDrives != nil {
		for _, s := range cfg.DiskDrives.Shares {
			host, _, _ := strings.Cut(strings.TrimLeft(s, `\`), `\`)
			if host != "" && !slices.ContainsFunc(deps, func(d probeDep) bool { return d.kind == "file-share" && strings.EqualFold(d.host, host) }) {
				deps = append(deps, probeDep{kind: "file-share", host: host, port: 445})
			}
		}
	}
	if len(deps) > probeMaxTargets {
		problems = append(problems, "only the first "+strconv.Itoa(probeMaxTargets)+" saved dependencies were checked")
		deps = deps[:probeMaxTargets]
	}
	return deps, problems
}

// redisDependency is the saved Redis: another server from the sealed password file, or this PC's when it uses TLS.
func redisDependency(cfg Config, dir string) (probeDep, bool, error) {
	prot, err := redisProtector()
	if err != nil {
		return probeDep{}, false, err
	}
	d := probeDep{kind: "redis", host: "127.0.0.1", dial: "127.0.0.1", port: cfg.RedisPort(), local: true}
	var set bbredis.TLSSettings
	if bbredis.HasPassword(dir) {
		s, _, lerr := bbredis.LoadSaved(dir, prot)
		if lerr != nil {
			return probeDep{}, false, lerr
		}
		if r := s.Remote; r != nil {
			d = probeDep{kind: "redis", host: r.Host, dial: r.Host, port: r.Port, serverName: r.Host}
			if r.IP != "" {
				d.pin, d.dial = r.IP, r.IP
			}
			set = r.TLS
		}
	}
	if d.local {
		t, found, lerr := bbredis.LoadTLS(dir, prot)
		if lerr != nil {
			return probeDep{}, false, lerr
		}
		if !found || !t.Enabled() {
			return probeDep{}, false, nil // a plain Redis on this PC has nothing to look up or shake hands with
		}
		set = t
	}
	if set.Enabled() {
		d.tlsOn = true
		if set.ServerName != "" {
			d.serverName = set.ServerName
		}
		if set.Mode == bbredis.TLSModeCustom {
			d.roots = x509.NewCertPool()
			d.roots.AppendCertsFromPEM([]byte(set.CACert))
		}
	}
	return d, true, nil
}

// probeConfigPath is the settings file of the recorder installed on this computer. A variable for tests.
var probeConfigPath = func() (string, error) {
	dir, err := OSEnv{}.ProgramDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ConfigFileName), nil
}

// RunInstalledProbes runs the asked checks against the dependencies of the recorder installed on this computer. It takes no
// path and no host: what can be reached is only what that recorder is already set up to reach.
func RunInstalledProbes(ctx context.Context, req ProbeRequest) (ProbeAnswer, error) {
	if err := req.Validate(); err != nil {
		return ProbeAnswer{}, err
	}
	path, err := probeConfigPath()
	if err != nil {
		return ProbeAnswer{}, ErrProbeNoRecorder
	}
	cfg, err := LoadConfigForRead(path)
	if err != nil {
		return ProbeAnswer{}, ErrProbeNoRecorder
	}
	return runProbes(ctx, cfg, filepath.Dir(path), req)
}

// runProbes answers req for one installation; keyDir is the recorder's locked program folder, where the scrub key lives.
func runProbes(ctx context.Context, cfg Config, keyDir string, req ProbeRequest) (ProbeAnswer, error) {
	if err := req.Validate(); err != nil {
		return ProbeAnswer{}, err
	}
	show := req.ShowNames || cfg.Privacy != nil && cfg.Privacy.ShowNames
	var scrub *Scrubber
	out := ProbeAnswer{At: time.Now().UTC(), NamesShown: show, Targets: []ProbeTarget{}, Notices: []string{}}
	for _, c := range ProbeCheckNames() {
		if slices.Contains(req.Checks, c) {
			out.Checks = append(out.Checks, c)
		}
	}
	// The key is never made inside the recordings folder, which is copied, bundled and pulled.
	if rel, err := filepath.Rel(cfg.Folder, keyDir); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		scrub, err = LoadScrubber(keyDir, show)
		if err != nil {
			scrub = nil
		}
	}
	if scrub == nil && show {
		scrub = &Scrubber{show: true}
	}
	timeout := time.Duration(req.TimeoutSeconds) * time.Second
	asked := func(c string) bool { return slices.Contains(req.Checks, c) }
	var wg sync.WaitGroup
	if asked(ProbeDNS) || asked(ProbeTLS) || asked(ProbeProxy) {
		deps, problems := probeDeps(cfg)
		out.Notices = append(out.Notices, problems...)
		if len(deps) == 0 {
			out.Notices = append(out.Notices, "no dependency on another server or with encryption is saved on this installation, so there is nothing to look up or connect to")
		}
		out.Targets = make([]ProbeTarget, len(deps))
		for i, d := range deps {
			wg.Add(1)
			go func() {
				defer wg.Done()
				t := ProbeTarget{Kind: d.kind, Name: scrub.Name(d.host), Port: d.port}
				if asked(ProbeDNS) {
					t.DNS = probeName(ctx, d.host, timeout, scrub)
				}
				if asked(ProbeTLS) && d.kind != "file-share" {
					t.TLS = probeHandshake(ctx, d, timeout)
				}
				if asked(ProbeProxy) && !d.local && d.kind != "file-share" {
					t.Proxy = probeProxy(ctx, d.host, d.port, timeout, scrub)
				}
				out.Targets[i] = t
			}()
		}
	}
	if asked(ProbeCloud) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out.Cloud = probeCloud(ctx, timeout)
		}()
	}
	if asked(ProbeAzureEvents) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out.AzureEvents = probeAzureEvents(ctx, timeout)
		}()
	}
	wg.Wait()
	if asked(ProbeAzureEvents) {
		out.Notices = append(out.Notices, AzureEventsWarning)
	}
	if asked(ProbeProxy) {
		out.Notices = append(out.Notices, "proxy shows how an HTTPS request from the account running this would go; Redis, MongoDB and file shares connect directly and do not use an HTTP proxy")
	}
	if !show && len(out.Targets) > 0 {
		out.Notices = append(out.Notices, ShowNamesNotice)
	}
	return out, nil
}

var probeLookup = net.DefaultResolver.LookupNetIP

func probeName(ctx context.Context, host string, timeout time.Duration, scrub *Scrubber) *ProbeDNSResult {
	r := &ProbeDNSResult{State: "ok", Answers: []string{}}
	if _, err := netip.ParseAddr(host); err == nil {
		r.State = "address"
		return r
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	ips, err := probeLookup(ctx, "ip", host)
	r.Millis = time.Since(start).Milliseconds()
	if err != nil {
		var de *net.DNSError
		switch {
		case errors.As(err, &de) && de.IsNotFound:
			r.State = "not-found"
		case ctx.Err() != nil || errors.As(err, &de) && de.IsTimeout:
			r.State = "timeout"
		default:
			r.State = "failed"
		}
		return r
	}
	r.Count = len(ips)
	for _, ip := range ips[:min(len(ips), 16)] {
		r.Answers = append(r.Answers, scrub.Name(ip.Unmap().String()))
	}
	slices.Sort(r.Answers)
	return r
}

// probeHandshake connects, shakes hands and closes: no password and no command is sent. The certificate is read whatever
// its state and then checked here, so an expired or untrusted one is described instead of only refused.
func probeHandshake(ctx context.Context, d probeDep, timeout time.Duration) *ProbeTLSResult {
	r := &ProbeTLSResult{State: "off", ChainErrors: []string{}}
	if !d.tlsOn {
		return r
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	dialer := net.Dialer{Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return errors.New("that address is not allowed")
		}
		// A name that has come to mean a link-local address (the metadata service) or nothing sensible is never connected to.
		if a := ap.Addr().Unmap(); a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsUnspecified() || !d.local && a.IsLoopback() {
			return errors.New("that address is not allowed")
		}
		return nil
	}}
	start := time.Now()
	raw, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(d.dial, strconv.Itoa(d.port)))
	if err == nil {
		conn := tls.Client(raw, &tls.Config{ServerName: d.serverName, InsecureSkipVerify: true, MinVersion: tls.VersionTLS10}) //nolint:gosec // G402: nothing is sent; the chain is checked below and the old version is reported, not used
		defer func() { _ = conn.Close() }()
		if err = conn.HandshakeContext(ctx); err == nil {
			st := conn.ConnectionState()
			r.State, r.Protocol, r.ChainLength = "ok", tls.VersionName(st.Version), len(st.PeerCertificates)
			r.ChainErrors, r.DaysToExpiry = checkChain(st.PeerCertificates, d.serverName, d.roots, time.Now())
		}
	}
	r.Millis = time.Since(start).Milliseconds()
	if err != nil {
		r.State = "failed"
		if ctx.Err() != nil {
			r.State = "timeout"
		}
	}
	return r
}

// checkChain says what is wrong with a chain, in closed words, and how many days the first certificate to end has left.
func checkChain(certs []*x509.Certificate, name string, roots *x509.CertPool, now time.Time) ([]string, *int) {
	problems := []string{}
	if len(certs) == 0 {
		return append(problems, "no-certificate"), nil
	}
	first := certs[0].NotAfter
	inter := x509.NewCertPool()
	add := func(w string) {
		if !slices.Contains(problems, w) {
			problems = append(problems, w)
		}
	}
	for i, c := range certs {
		if i > 0 {
			inter.AddCert(c)
		}
		if c.NotAfter.Before(first) {
			first = c.NotAfter
		}
		if now.After(c.NotAfter) {
			add("expired")
		}
		if now.Before(c.NotBefore) {
			add("not-yet-valid")
		}
	}
	if name != "" && certs[0].VerifyHostname(name) != nil {
		add("name-mismatch")
	}
	// Trust is checked at a time the leaf was valid, so an expired chain is not also called untrusted.
	at := now
	if now.After(certs[0].NotAfter) {
		at = certs[0].NotAfter.Add(-time.Second)
	}
	if _, err := certs[0].Verify(x509.VerifyOptions{Roots: roots, Intermediates: inter, CurrentTime: at}); err != nil {
		var unknown x509.UnknownAuthorityError
		var invalid x509.CertificateInvalidError
		switch {
		case errors.As(err, &unknown):
			add("unknown-authority")
		case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
			add("expired")
		default:
			add("invalid-chain")
		}
	}
	days := int(math.Floor(first.Sub(now).Hours() / 24))
	return problems, &days
}
