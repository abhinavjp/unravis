package blackbox

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"time"
)

// ExpiryFacts is batch C, BL-1672 of the server facts. A certificate is named by the first 8 characters of its thumbprint only:
// no subject, host name or address. Service account password expiry is not read (it needs the account's name, and a domain
// account needs a call to a domain controller). Log and tempdb space are figures of the SQL host counters already recorded.
type ExpiryFacts struct {
	Chains   []ChainFact   `json:"chains,omitempty"`
	Bindings []BindingFact `json:"bindings,omitempty"` // http.sys TLS bindings, which IIS uses
}

// ChainFact is when the chain of one certificate of the computer store stops being good.
type ChainFact struct {
	ID       string `json:"id"`
	NotAfter string `json:"notAfter"`          // the earliest end date in the chain
	Depth    int    `json:"depth"`             // certificates in the chain, the certificate itself included
	Issuer   bool   `json:"issuer,omitempty"`  // an issuer ends before the certificate does
	Partial  bool   `json:"partial,omitempty"` // no path to a root was found on this machine
}

// BindingFact is one TLS binding: the port, whether it is bound by host name, and the certificate.
type BindingFact struct {
	Port     int    `json:"port"`
	SNI      bool   `json:"sni,omitempty"`
	ID       string `json:"id"`
	NotAfter string `json:"notAfter,omitempty"` // empty: the certificate is not in the computer store
}

const (
	maxFactChains   = 32
	maxFactBindings = 32
)

// chainFact reduces the end dates of a chain, the certificate first. ok is false for a whole chain of one certificate, which
// the certificate list already says.
func chainFact(id string, ends []time.Time, partial bool) (ChainFact, bool) {
	if len(ends) == 0 || (len(ends) == 1 && !partial) {
		return ChainFact{}, false
	}
	low := ends[0]
	for _, t := range ends[1:] {
		if t.Before(low) {
			low = t
		}
	}
	return ChainFact{ID: id, NotAfter: low.UTC().Format(time.RFC3339), Depth: len(ends), Issuer: low.Before(ends[0]), Partial: partial}, true
}

// boundExpiryFacts sorts, deduplicates and caps: the soonest end dates are kept.
func boundExpiryFacts(in *ExpiryFacts) *ExpiryFacts {
	out := &ExpiryFacts{}
	chains := slices.Clone(in.Chains)
	sort.Slice(chains, func(i, j int) bool {
		if chains[i].NotAfter != chains[j].NotAfter {
			return chains[i].NotAfter < chains[j].NotAfter
		}
		return chains[i].ID < chains[j].ID
	})
	seen := map[string]bool{}
	for _, c := range chains {
		if !seen[c.ID] && len(out.Chains) < maxFactChains {
			seen[c.ID] = true
			c.ID, c.NotAfter = clip(c.ID), clip(c.NotAfter)
			out.Chains = append(out.Chains, c)
		}
	}
	binds := slices.Clone(in.Bindings)
	sort.Slice(binds, func(i, j int) bool {
		a, b := binds[i], binds[j]
		if a.NotAfter != b.NotAfter {
			return a.NotAfter < b.NotAfter
		}
		if a.Port != b.Port {
			return a.Port < b.Port
		}
		return a.ID < b.ID
	})
	binds = slices.Compact(binds) // several names on one port with one certificate are one entry
	if len(binds) > maxFactBindings {
		binds = binds[:maxFactBindings]
	}
	for _, b := range binds {
		b.ID, b.NotAfter = clip(b.ID), clip(b.NotAfter)
		out.Bindings = append(out.Bindings, b)
	}
	return out
}

// --- the reader's side ---

// FactsChain and FactsBinding add the days left at the time of the reading.
type FactsChain struct {
	ChainFact
	DaysLeft int    `json:"daysLeft"`
	State    string `json:"state"` // ok, ends-soon, expired
}

type FactsBinding struct {
	BindingFact
	DaysLeft int    `json:"daysLeft"`
	State    string `json:"state"` // ok, ends-soon, expired, missing
}

// FactsExpiry is the expiry block of the newest reading.
type FactsExpiry struct {
	Chains   []FactsChain   `json:"chains"`
	Bindings []FactsBinding `json:"bindings"`
}

var factsCertID = regexp.MustCompile(`^[0-9a-f]{8}$`)

func factsDaysLeft(at, end time.Time) (int, string) {
	const day = 24 * time.Hour
	if end.Before(at) {
		return -int((at.Sub(end) + day - 1) / day), "expired"
	}
	days := int(end.Sub(at) / day)
	if days <= FactsCertSoonDays {
		return days, "ends-soon"
	}
	return days, "ok"
}

func normExpiry(at time.Time, in *ExpiryFacts) *FactsExpiry {
	if in == nil {
		return nil
	}
	b := boundExpiryFacts(in)
	out := &FactsExpiry{Chains: []FactsChain{}, Bindings: []FactsBinding{}}
	for _, c := range b.Chains {
		end, err := time.Parse(time.RFC3339, c.NotAfter)
		if err != nil || !factsCertID.MatchString(c.ID) {
			continue
		}
		c.NotAfter = end.UTC().Format(time.RFC3339)
		c.Depth = min(max(c.Depth, 0), 32)
		v := FactsChain{ChainFact: c}
		v.DaysLeft, v.State = factsDaysLeft(at, end)
		out.Chains = append(out.Chains, v)
	}
	for _, x := range b.Bindings {
		if !factsCertID.MatchString(x.ID) || x.Port <= 0 || x.Port > 65535 {
			continue
		}
		v := FactsBinding{BindingFact: x, State: "missing"}
		v.NotAfter = factsStamp(x.NotAfter)
		if end, err := time.Parse(time.RFC3339, x.NotAfter); err == nil {
			v.DaysLeft, v.State = factsDaysLeft(at, end)
		}
		out.Bindings = append(out.Bindings, v)
	}
	return out
}

func diffExpiry(add func(what, name, from, to string), a, b *FactsExpiry, aUnread, bUnread []string) {
	if a == nil || b == nil {
		return
	}
	read := func(what string) bool { return !slices.Contains(aUnread, what) && !slices.Contains(bUnread, what) }
	if read("chains") {
		old := map[string]string{}
		for _, c := range a.Chains {
			old[c.ID] = c.NotAfter
		}
		// A chain that comes or goes is a certificate that came or went, which the certificate list says.
		for _, c := range b.Chains {
			if x, ok := old[c.ID]; ok && x != c.NotAfter {
				add("chain-end", c.ID, x, c.NotAfter)
			}
		}
	}
	if read("tls bindings") {
		text := func(e *FactsExpiry) map[string]string {
			m := map[string]string{}
			for _, x := range e.Bindings {
				k := strconv.Itoa(x.Port)
				if x.SNI {
					k += " by name"
				}
				if m[k] != "" {
					m[k] += "+"
				}
				m[k] += x.ID
			}
			return m
		}
		x, y := text(a), text(b)
		keys := map[string]bool{}
		for k := range x {
			keys[k] = true
		}
		for k := range y {
			keys[k] = true
		}
		for _, k := range factsSortedKeys(keys) {
			switch {
			case x[k] == "":
				add("tls-binding-added", k, "", y[k])
			case y[k] == "":
				add("tls-binding-removed", k, x[k], "")
			case x[k] != y[k]:
				add("tls-binding-certificate", k, x[k], y[k])
			}
		}
	}
}
