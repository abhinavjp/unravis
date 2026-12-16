package store

import (
	"errors"
	"log/slog"
	"net/url"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/mongoversion"
)

// observeMongoVersion records the generation and driver path a source was just opened with (BL-1027) and returns the refusal when the
// server's MongoDB changed so that it needs another driver path: Unravis never switches by itself (BL-1028), the source is not opened,
// and the answer carries the offer to accept. A version memory that cannot be read or written never blocks the source; it is logged.
func (s *Store) observeMongoVersion(uri string, shared *sharedClient, version string) error {
	if s.versions == nil {
		return nil
	}
	hosts := hostsOf(uri)
	if hosts == "" {
		return nil
	}
	wire := 0
	if a, ok := shared.client.(*adaptiveMongoHandle); ok {
		wire = int(a.serverWire())
	}
	seen := mongoversion.FromVersion(version, wire)
	if usesLegacyMongo(shared.client) {
		seen.DriverPath = mongoversion.PathMongo34
	}
	decision, err := s.versions.Observe(mongoversion.KeyOf(hosts), shared.label, seen)
	if err != nil {
		slog.Warn("the MongoDB version memory could not be updated; the source opens as usual", "error", err)
	}
	if decision.Open {
		return nil
	}
	return &audit.ConnectionError{Stage: "source", Code: "mongo_driver_change", Message: decision.Change.Offer}
}

// hostsOf is the host list of a MongoDB address without the user name, the password, the path or the options.
func hostsOf(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return ""
	}
	return u.Host
}

// unsupportedServerFrom turns the plain check answer back into the probe error the source add classifies.
func unsupportedServerFrom(plain error) error {
	var ce *audit.ConnectionError
	if errors.As(plain, &ce) {
		return &unsupportedServerError{facts: mongoversion.Facts{Warning: ce.Message}}
	}
	return plain
}
