package store

import (
	"log/slog"
	"strings"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/mongoversion"
)

// observeMongoVersion records the generation and driver path a source was just opened with (BL-1027) and returns the refusal when the
// server's MongoDB changed so that it needs another driver path: Unravis never switches by itself (BL-1028), the source is not opened,
// and the answer carries the offer to accept (BL-AUD-061, approved 22 Dec 2026 with the hold on). line is the source's version line for
// the screens: the release line, the driver, and the notice of a change that keeps the same driver. A version memory that cannot be read
// or written never blocks the source; it is logged.
func (s *Store) observeMongoVersion(uri string, shared *sharedClient, version string) (line *audit.SourceMongo, refusal error) {
	wire := 0
	if a, ok := shared.client.(*adaptiveMongoHandle); ok {
		wire = int(a.serverWire())
	}
	seen := mongoversion.FromVersion(version, wire)
	if usesLegacyMongo(shared.client) {
		// The source was just opened and probed on the 3.4 path, so this build read the server with it.
		seen.DriverPath, seen.Readable, seen.Warning = mongoversion.PathMongo34, true, ""
	}
	if seen.Generation != "unknown" {
		line = &audit.SourceMongo{Generation: seen.Generation, Driver: driverShort(seen.DriverPath)}
	}
	if s.versions == nil {
		return line, nil
	}
	hosts := hostsOf(uri)
	if hosts == "" {
		return line, nil
	}
	key, err := s.versions.KeyOf(hosts)
	if err != nil {
		slog.Warn("the MongoDB version memory could not be read; the source opens as usual", "error", err)
		return line, nil
	}
	label := shared.versionLabel()
	decision, err := s.versions.Observe(key, label, seen, s.holdDriverChange)
	if err != nil {
		slog.Warn("the MongoDB version memory could not be updated; the source opens as usual", "error", err)
	}
	if decision.Open {
		if c := decision.Change; c != nil && !c.NeedsAccept && line != nil {
			line.Notice = "MongoDB on " + label + " changed from " + c.From.Generation + " to " + c.To.Generation + ". " + sameWayWords(c.To)
		}
		return line, nil
	}
	if !s.holdDriverChange {
		// The change waits in the memory (the CLI and MCP list it with its offer); the source opens as it did before this build.
		slog.Info("a MongoDB server now needs another driver path; the change waits for the person's accept", "server", decision.Key)
		return line, nil
	}
	c := decision.Change
	return nil, &audit.ConnectionError{Stage: "source", Code: "mongo_driver_change",
		Message: "MongoDB on " + label + " changed from " + c.From.Generation + " to " + c.To.Generation + ". Unravis read it with " + driverLong(c.From.DriverPath) +
			". MongoDB " + c.To.Generation + " needs " + driverLong(c.To.DriverPath) + ". Unravis does not switch drivers without your decision, so the source was not opened.",
		MongoChange: &audit.MongoChange{Key: decision.Key, Label: label, From: c.From.Generation, To: c.To.Generation, Driver: driverLong(c.To.DriverPath)},
	}
}

// driverLong and driverShort are the approved words for a driver path (mongo-version-offer prototype): "the main MongoDB driver" in a
// sentence, "main driver" on a source's line.
func driverLong(path string) string {
	if path == mongoversion.PathMongo34 {
		return "its MongoDB 3.4 path"
	}
	return "the main MongoDB driver"
}

func driverShort(path string) string {
	switch path {
	case mongoversion.PathMongo34:
		return "MongoDB 3.4 path"
	case mongoversion.PathNone:
		return "not readable"
	}
	return "main driver"
}

func sameWayWords(f mongoversion.Facts) string {
	if !f.Readable {
		return "This Unravis build cannot read it."
	}
	return "Unravis reads it the same way as before."
}

// rememberUnreadable records a server this build cannot read, with the plain words of why, so `unravis sources mongo-versions list`
// can say it. label is the one the person gave, or empty; the host is never used as a label (the memory holds no host). A memory that
// cannot be written is logged and changes nothing else.
func (s *Store) rememberUnreadable(uri, label string, facts mongoversion.Facts) {
	if s.versions == nil {
		return
	}
	hosts := hostsOf(uri)
	if hosts == "" {
		return
	}
	key, err := s.versions.KeyOf(hosts)
	if err == nil {
		_, err = s.versions.Observe(key, label, facts, s.holdDriverChange)
	}
	if err != nil {
		slog.Warn("the MongoDB version memory could not be updated", "error", err)
	}
}

// versionLabel is how the version memory names a connection: the label the person gave, else "connection" and its public id. Never the
// host, which the sources list may show but the memory must not keep.
func (c *sharedClient) versionLabel() string {
	if c.givenLabel != "" {
		return c.givenLabel
	}
	return "connection " + c.publicID
}

// hostsOf is the host list of a MongoDB address without the user name, the password, the path or the options. It is cut from the
// address by hand: url.Parse reads everything after the last colon as one port, so a seed list whose last host has no port
// ("mongodb://a:27017,b") fails there and the server would never be remembered.
func hostsOf(uri string) string {
	var rest string
	switch {
	case len(uri) >= len("mongodb://") && strings.EqualFold(uri[:len("mongodb://")], "mongodb://"):
		rest = uri[len("mongodb://"):]
	case len(uri) >= len("mongodb+srv://") && strings.EqualFold(uri[:len("mongodb+srv://")], "mongodb+srv://"):
		rest = uri[len("mongodb+srv://"):]
	default:
		return ""
	}
	// Split the way the Go driver does (connstring.go): user info ends at the first "@" (an "@" inside it must be escaped), and the
	// hosts end at the first "/", "?" or "#". Cutting the path first would let an unescaped "?" or "#" in a password, which the
	// driver accepts, put the user name into the host list.
	if i := strings.IndexByte(rest, '@'); i >= 0 {
		rest = rest[i+1:]
	}
	if i := strings.IndexAny(rest, "/?#@"); i >= 0 {
		if rest[i] == '@' {
			return "" // a second "@": the driver refuses this address
		}
		rest = rest[:i]
	}
	return rest
}
