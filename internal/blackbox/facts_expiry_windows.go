package blackbox

import (
	"crypto/sha1" //nolint:gosec // a certificate thumbprint is a SHA-1 by definition
	"crypto/x509"
	"encoding/hex"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	winreg "golang.org/x/sys/windows/registry"
)

// UNVERIFIED on a live server, like facts_windows.go. The stores are opened read-only, private keys are never touched, and the
// chain is built from what this machine already has: no download of issuers, roots or revocation lists.

const (
	chainCacheOnly         = 0x00000004 // CERT_CHAIN_CACHE_ONLY_URL_RETRIEVAL
	chainNoRootAutoUpdate  = 0x00000100 // CERT_CHAIN_DISABLE_AUTH_ROOT_AUTO_UPDATE
	chainNoAIA             = 0x00002000 // CERT_CHAIN_DISABLE_AIA
	chainPartial           = 0x00010000 // CERT_TRUST_IS_PARTIAL_CHAIN
	chainEngineLocalServer = windows.Handle(1)
)

type storedCert struct {
	ctx      *windows.CertContext
	id       string
	notAfter time.Time
}

// readExpiryFacts reads batch C, BL-1672 into f. Read-only questions only; a question that cannot be answered goes to f.Unread.
func readExpiryFacts(f *FactsGroup) {
	e := &ExpiryFacts{}
	f.Expiry = e
	my, closeMy, ok := openMachineCerts("MY")
	defer closeMy()
	web, closeWeb, _ := openMachineCerts("WebHosting") // absent without IIS
	defer closeWeb()
	if !ok {
		f.Unread = append(f.Unread, "chains")
	}
	known := map[string]storedCert{}
	for _, c := range append(append([]storedCert{}, my...), web...) {
		known[c.id] = c
	}
	bound := map[string]bool{}
	if !readBindings(e, known, bound) {
		f.Unread = append(f.Unread, "tls bindings")
	}
	// Bound certificates first, then the others that have not ended, soonest first. Chain building is capped.
	now := time.Now()
	var pick []storedCert
	for _, c := range known {
		if bound[c.id] || c.notAfter.After(now) {
			pick = append(pick, c)
		}
	}
	sort.Slice(pick, func(i, j int) bool {
		if bound[pick[i].id] != bound[pick[j].id] {
			return bound[pick[i].id]
		}
		return pick[i].notAfter.Before(pick[j].notAfter)
	})
	for i, c := range pick {
		if i >= maxFactChains {
			break
		}
		ends, partial, ok := chainEnds(c.ctx)
		if !ok {
			continue
		}
		if fact, keep := chainFact(c.id[:8], ends, partial); keep {
			e.Chains = append(e.Chains, fact)
		}
	}
}

// openMachineCerts reads one computer store. The returned certificates are valid until close is called.
func openMachineCerts(store string) (out []storedCert, closeAll func(), ok bool) {
	closeAll = func() {}
	name, err := windows.UTF16PtrFromString(store)
	if err != nil {
		return nil, closeAll, false
	}
	h, err := windows.CertOpenStore(windows.CERT_STORE_PROV_SYSTEM, 0, 0,
		windows.CERT_SYSTEM_STORE_LOCAL_MACHINE|windows.CERT_STORE_OPEN_EXISTING_FLAG|windows.CERT_STORE_READONLY_FLAG,
		uintptr(unsafe.Pointer(name))) //nolint:gosec // Windows fills a caller buffer
	runtime.KeepAlive(name)
	if err != nil {
		return nil, closeAll, false
	}
	var prev *windows.CertContext
	for len(out) < maxCertsRead {
		ctx, err := windows.CertEnumCertificatesInStore(h, prev)
		if err != nil || ctx == nil {
			prev = nil
			break
		}
		prev = ctx
		c, err := x509.ParseCertificate(unsafe.Slice(ctx.EncodedCert, ctx.Length)) //nolint:gosec // Windows fills a caller buffer
		if err != nil {
			continue
		}
		sum := sha1.Sum(c.Raw) //nolint:gosec // thumbprint
		out = append(out, storedCert{ctx: windows.CertDuplicateCertificateContext(ctx), id: hex.EncodeToString(sum[:]), notAfter: c.NotAfter})
	}
	if prev != nil {
		_ = windows.CertFreeCertificateContext(prev)
	}
	held := out
	return out, func() {
		for _, c := range held {
			_ = windows.CertFreeCertificateContext(c.ctx)
		}
		_ = windows.CertCloseStore(h, 0)
	}, true
}

// chainEnds lists the end dates of the first chain Windows builds for ctx, the certificate itself first.
func chainEnds(ctx *windows.CertContext) (ends []time.Time, partial, ok bool) {
	para := windows.CertChainPara{}
	para.Size = uint32(unsafe.Sizeof(para))
	var chain *windows.CertChainContext
	err := windows.CertGetCertificateChain(chainEngineLocalServer, ctx, nil, 0, &para,
		chainCacheOnly|chainNoRootAutoUpdate|chainNoAIA, 0, &chain)
	if err != nil || chain == nil {
		return nil, false, false
	}
	defer windows.CertFreeCertificateChain(chain)
	if chain.ChainCount == 0 {
		return nil, false, false
	}
	simple := *chain.Chains
	for _, el := range unsafe.Slice(simple.Elements, min(simple.NumElements, 16)) { //nolint:gosec // Windows fills a caller buffer
		ft := el.CertContext.CertInfo.NotAfter
		ends = append(ends, time.Unix(0, ft.Nanoseconds()).UTC())
	}
	return ends, chain.TrustStatus.ErrorStatus&chainPartial != 0, true
}

// readBindings reads the TLS bindings http.sys keeps in the registry. Only the port of each is kept, never the address or
// host name. No key means no binding was ever made.
func readBindings(e *ExpiryFacts, known map[string]storedCert, bound map[string]bool) bool {
	const root = `SYSTEM\CurrentControlSet\Services\HTTP\Parameters\`
	ok := true
	for _, set := range []struct {
		key string
		sni bool
	}{{"SslBindingInfo", false}, {"SslSniBindingInfo", true}} {
		k, err := winreg.OpenKey(winreg.LOCAL_MACHINE, root+set.key, winreg.ENUMERATE_SUB_KEYS)
		if err == winreg.ErrNotExist {
			continue
		}
		if err != nil {
			ok = false
			continue
		}
		names, err := k.ReadSubKeyNames(-1)
		_ = k.Close()
		if err != nil {
			ok = false
			continue
		}
		for i, n := range names {
			if i >= 256 {
				break
			}
			port, err := strconv.Atoi(n[strings.LastIndexByte(n, ':')+1:])
			if err != nil {
				continue
			}
			v, err := winreg.OpenKey(winreg.LOCAL_MACHINE, root+set.key+`\`+n, winreg.QUERY_VALUE)
			if err != nil {
				ok = false
				continue
			}
			hash, _, err := v.GetBinaryValue("SslCertHash")
			_ = v.Close()
			if err != nil || len(hash) != sha1.Size {
				continue // a central certificate store binding names no certificate
			}
			id := hex.EncodeToString(hash)
			b := BindingFact{Port: port, SNI: set.sni, ID: id[:8]}
			if c, found := known[id]; found {
				b.NotAfter = c.notAfter.UTC().Format(time.RFC3339)
				bound[id] = true
			}
			e.Bindings = append(e.Bindings, b)
		}
	}
	return ok
}
