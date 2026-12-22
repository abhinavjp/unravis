// Package mongoversion says which MongoDB generation an audit server runs, which of Unravis's driver paths reads it, and remembers
// the last generation seen per server so a later change is noticed and offered to the person instead of switched silently (BL-1027,
// BL-1028, BL-AUD-061). It never talks to a server itself: the store reads the wire version from the driver's handshake and the
// version from buildInfo, both read-only, and hands them here.
package mongoversion

import (
	"fmt"
	"strconv"
	"strings"
)

// The driver paths. A path names the code that reads the server, not a driver release.
const (
	// PathModern is the MongoDB 4.4 and later driver (go.mongodb.org/mongo-driver/v2).
	PathModern = "modern"
	// PathMongo34 is the kept MongoDB 3.4 path (the v1 driver and the 3.4 pipeline rewrite).
	PathMongo34 = "mongo-3.4"
	// PathNone means no path of this build reads the server.
	PathNone = "none"
)

const (
	// modernMinWire is MongoDB 4.4, the oldest server the modern driver selects.
	modernMinWire = 9
	// modernMaxWire is the newest wire version the bundled modern driver knows (v2.10.1: 29). A newer server is still read, with a warning.
	modernMaxWire = 29
	// mongo34Wire is MongoDB 3.4.
	mongo34Wire = 5
	// mongo34Readable says whether this build's 3.4 path can read a 3.4 server. It cannot: the v1 driver it uses (v1.17.10, taken for
	// GO-2026-5327) needs wire version 6 (MongoDB 3.6) and refuses a 3.4 server before any command
	// (store.TestBundledLegacyDriverRefusesMongo34 proves it and fails the day that changes).
	mongo34Readable = false
	maxWire         = 1 << 10 // a wire version above this is not a wire version
)

// lts names the wire version of each MongoDB release line (the MongoDB wire protocol table). Rapid releases between them are named by
// the line before.
var lts = []struct {
	wire int
	name string
}{{0, "2.4"}, {2, "2.6"}, {3, "3.0"}, {4, "3.2"}, {5, "3.4"}, {6, "3.6"}, {7, "4.0"}, {8, "4.2"}, {9, "4.4"}, {13, "5.0"}, {17, "6.0"}, {21, "7.0"}, {25, "8.0"}}

// Facts is what Unravis knows about one MongoDB server's generation. No field holds an address, a name or a credential.
type Facts struct {
	// WireVersion is the server's maxWireVersion from the handshake; 0 when only the version is known.
	WireVersion int `json:"wireVersion"`
	// Generation is the release line, such as "3.4", "4.2" or "7.0"; "unknown" when neither the wire version nor the version was read.
	Generation string `json:"generation"`
	// Version is the exact server version from buildInfo, read after login; empty before.
	Version string `json:"version,omitempty"`
	// DriverPath is the path that reads this generation (PathModern, PathMongo34 or PathNone).
	DriverPath string `json:"driverPath"`
	// Readable says whether this build can read the server at all.
	Readable bool `json:"readable"`
	// Note is one plain sentence about the server and the driver, always set.
	Note string `json:"note"`
	// Warning is the plain warning when the server is older (or newer) than the chosen driver supports; empty when all is well.
	// It never blocks a check: the check says it and goes on.
	Warning string `json:"warning,omitempty"`
}

// FromWire classifies a server by the maxWireVersion its handshake reported.
func FromWire(wire int) Facts {
	if wire <= 0 || wire > maxWire {
		return unknown()
	}
	f := Facts{WireVersion: wire, Generation: generationOfWire(wire)}
	return classify(f, wire)
}

// FromVersion classifies a server by the version its buildInfo reported (after login), keeping the wire version when one is known.
func FromVersion(version string, wire int) Facts {
	major, minor, ok := majorMinor(version)
	if !ok {
		if wire > 0 {
			return FromWire(wire)
		}
		return unknown()
	}
	if wire <= 0 || wire > maxWire {
		wire = wireOfVersion(major, minor)
	}
	f := Facts{WireVersion: wire, Generation: fmt.Sprintf("%d.%d", major, minor), Version: cleanVersion(version)}
	return classify(f, wire)
}

func unknown() Facts {
	return Facts{Generation: "unknown", DriverPath: PathModern, Readable: true,
		Note: "Unravis could not tell which MongoDB version this server runs; it reads it with its MongoDB 4.4 and later driver."}
}

func classify(f Facts, wire int) Facts {
	g := f.Generation
	switch {
	case wire >= modernMinWire && wire <= modernMaxWire:
		f.DriverPath, f.Readable = PathModern, true
		f.Note = "This server runs MongoDB " + g + ". Unravis reads it with its MongoDB 4.4 and later driver."
	case wire > modernMaxWire:
		f.DriverPath, f.Readable = PathModern, true
		f.Note = "This server runs MongoDB " + g + ". Unravis reads it with its MongoDB 4.4 and later driver."
		f.Warning = "This server runs MongoDB " + g + ", newer than this Unravis build's driver was made for (8.x at most). Reading should work; if a read fails, update Unravis."
	case wire == mongo34Wire:
		f.DriverPath, f.Readable = PathMongo34, mongo34Readable
		f.Note = "This server runs MongoDB " + g + ". Unravis keeps a separate path for MongoDB 3.4."
		if !mongo34Readable {
			f.Warning = "This server runs MongoDB 3.4. This Unravis build cannot read it yet: the MongoDB driver its 3.4 path uses needs MongoDB 3.6 or later. Nothing was changed on the server."
		}
	default:
		f.DriverPath, f.Readable = PathNone, false
		f.Note = "This server runs MongoDB " + g + ". This Unravis build reads MongoDB 4.4 and later."
		if mongo34Readable {
			f.Note += " It reads 3.4 on its own path."
		}
		// The approved words (mongo-version-offer prototype, state 1; owner answer BL-AUD-061.offer, 22 Dec 2026).
		f.Warning = "This server runs MongoDB " + g + ". Unravis reads MongoDB 4.4 or newer, so it cannot read this server. Nothing was changed on the server."
	}
	return f
}

func generationOfWire(wire int) string {
	name, exact := lts[0].name, lts[0].wire == wire
	for _, l := range lts {
		if wire >= l.wire {
			name, exact = l.name, l.wire == wire
		}
	}
	if exact {
		return name
	}
	return "newer than " + name // a rapid release after that line, or a line this table does not know yet
}

func wireOfVersion(major, minor int) int {
	want := fmt.Sprintf("%d.%d", major, minor)
	best := 0
	for _, l := range lts {
		if l.name == want {
			return l.wire
		}
		lm, ln, _ := majorMinor(l.name)
		if major > lm || (major == lm && minor > ln) {
			best = l.wire
		}
	}
	if best == lts[len(lts)-1].wire && (major > 8 || (major == 8 && minor > 0)) {
		return best + 1 // a release after the newest line this table names
	}
	return best
}

func majorMinor(version string) (int, int, bool) {
	parts := strings.SplitN(strings.TrimSpace(version), ".", 3)
	if len(parts) < 2 {
		return 0, 0, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minorText := parts[1]
	if i := strings.IndexFunc(minorText, func(r rune) bool { return r < '0' || r > '9' }); i >= 0 {
		minorText = minorText[:i]
	}
	minor, err2 := strconv.Atoi(minorText)
	if err1 != nil || err2 != nil || major < 0 || major > 99 || minor < 0 || minor > 99 {
		return 0, 0, false
	}
	return major, minor, true
}

// cleanVersion keeps a version text short and plain (digits, dots, letters and dashes), so a reply never carries anything else.
func cleanVersion(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 32 {
		v = v[:32]
	}
	var b strings.Builder
	for _, r := range v {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '.' || r == '-' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
