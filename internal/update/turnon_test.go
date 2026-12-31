package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
)

// BL-1007: only the setup program of the running version, as the signed feed names it, is ever started, and every other answer starts nothing.
func TestTurnOnStartsOnlyTheSignedSetupOfThisVersion(t *testing.T) {
	payload := []byte("the setup program")
	sum := sha256.Sum256(payload)
	k, priv := key(t, ChannelRC)
	for _, c := range []struct {
		name, current, want string
		serve               []byte
		noFeed, badSig      bool
		code                int
		err                 error
		runs                int
	}{
		{name: "yes", current: "0.1.0-rc.48", serve: payload, want: TurnOnDone, runs: 1},
		{name: "no in Windows", current: "0.1.0-rc.48", serve: payload, code: 3, want: TurnOnCancelled, runs: 1},
		{name: "preflight", current: "0.1.0-rc.48", serve: payload, code: 1, want: TurnOnBlocked, runs: 1},
		{name: "put back", current: "0.1.0-rc.48", serve: payload, code: 4, want: TurnOnFailed, runs: 1},
		{name: "not all put back", current: "0.1.0-rc.48", serve: payload, code: 5, want: TurnOnPartly, runs: 1},
		{name: "not started", current: "0.1.0-rc.48", serve: payload, err: errors.New("x"), want: TurnOnFailed, runs: 1},
		{name: "swapped download", current: "0.1.0-rc.48", serve: []byte("an evil program!!"), want: TurnOnOffline},
		{name: "bad signature", current: "0.1.0-rc.48", serve: payload, badSig: true, want: TurnOnNoSetup},
		{name: "newer release", current: "0.1.0-rc.47", serve: payload, want: TurnOnUpdate},
		{name: "feed is behind", current: "0.1.0-rc.49", serve: payload, want: TurnOnNoSetup},
		{name: "no feed", current: "0.1.0-rc.48", noFeed: true, want: TurnOnOffline},
		{name: "development build", current: "dev", serve: payload, want: TurnOnNoSetup},
	} {
		t.Run(c.name, func(t *testing.T) {
			fs := newFeed(t)
			m := goodManifest("0.1.0-rc.48", ChannelRC)
			m.Assets[AssetSetup] = Asset{Name: m.Assets[AssetSetup].Name, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(payload))}
			fs.publish(t, "rc", m, k, priv)
			if c.badSig {
				fs.files["/rc.json"] = append(fs.files["/rc.json"], ' ')
			}
			fs.override = func(w http.ResponseWriter, r *http.Request) bool {
				switch {
				case c.noFeed:
					http.Error(w, "down", http.StatusServiceUnavailable)
				case strings.HasSuffix(r.URL.Path, ".exe"):
					_, _ = w.Write(c.serve)
				default:
					return false
				}
				return true
			}
			ran := 0
			turn := &TurnOn{Fetcher: fs.fetcher(t, k, ChannelRC, c.current),
				Downloader: &Downloader{Dir: t.TempDir(), Base: fs.srv.URL, HTTP: fs.srv.Client(), AllowHost: func(string) bool { return true }, Current: c.current},
				Run: func(path, sha, version string) (int, error) {
					ran++
					if b, _ := os.ReadFile(path); string(b) != string(payload) || sha != hex.EncodeToString(sum[:]) || version != "0.1.0-rc.48" { //nolint:gosec // a test path
						t.Error("started something else", path, sha, version)
					}
					return c.code, c.err
				}}
			if got := turn.Do(context.Background()); got != c.want || ran != c.runs {
				t.Fatal(got, ran)
			}
		})
	}
}
