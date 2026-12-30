package blackbox

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func connProbeRig(t *testing.T, deps ...probeDep) (Config, string) {
	t.Helper()
	oldDeps, oldLookup, oldBase, oldEnv, oldSys := probeDeps, probeLookup, cloudBase, probeEnvProxy, systemProxy
	t.Cleanup(func() {
		probeDeps, probeLookup, cloudBase, probeEnvProxy, systemProxy = oldDeps, oldLookup, oldBase, oldEnv, oldSys
	})
	probeDeps = func(Config) ([]probeDep, []string) { return deps, nil }
	probeLookup = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("10.1.2.3")}, nil
	}
	probeEnvProxy = func(*http.Request) (*url.URL, error) { return nil, nil }
	systemProxy = func(context.Context, *url.URL, time.Duration) (string, string, error) {
		return "proxy.corp.example:8080", "winhttp", nil
	}
	cfg := Default()
	cfg.Folder = t.TempDir()
	return cfg, t.TempDir()
}

func TestProbeRunsNothingUnlessNamed(t *testing.T) {
	cfg, keys := connProbeRig(t)
	for _, req := range []ProbeRequest{{}, {Checks: []string{"all"}}, {Checks: []string{"dns"}, TimeoutSeconds: 99}} {
		if _, err := runProbes(context.Background(), cfg, keys, req); !errors.Is(err, ErrProbeRequest) {
			t.Errorf("%+v: %v", req, err)
		}
	}
}

func TestProbeDependencyChecksAreScrubbed(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	_, p, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(p)
	dep := probeDep{kind: "redis", host: "cache.corp.example", dial: "127.0.0.1", port: port, local: true, tlsOn: true, serverName: "cache.corp.example"}
	cfg, keys := connProbeRig(t, dep)
	res, err := runProbes(context.Background(), cfg, keys, ProbeRequest{Checks: []string{ProbeTLS, ProbeDNS}})
	if err != nil {
		t.Fatal(err)
	}
	got := res.Targets[0]
	if got.TLS.State != "ok" || got.TLS.DaysToExpiry == nil || *got.TLS.DaysToExpiry < 1 || !strings.HasPrefix(got.TLS.Protocol, "TLS") {
		t.Fatalf("tls: %+v", got.TLS)
	}
	if !strings.Contains(strings.Join(got.TLS.ChainErrors, " "), "unknown-authority") || !strings.Contains(strings.Join(got.TLS.ChainErrors, " "), "name-mismatch") {
		t.Fatalf("chain errors: %v", got.TLS.ChainErrors)
	}
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw), "corp.example") || strings.Contains(string(raw), "10.1.2.3") || !strings.HasPrefix(got.Name, "h:") {
		t.Fatalf("readable without being asked: %s", raw)
	}
	if res.Notices[len(res.Notices)-1] != ShowNamesNotice || got.Proxy != nil {
		t.Fatalf("notice or unasked check: %s", raw)
	}
	if _, err := os.Stat(filepath.Join(keys, scrubKeyFile)); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(cfg.Folder); len(left) != 0 {
		t.Fatalf("something was written to the recordings folder: %v", left)
	}

	shown, err := runProbes(context.Background(), cfg, keys, ProbeRequest{Checks: []string{ProbeDNS}, ShowNames: true})
	if err != nil || shown.Targets[0].Name != "cache.corp.example" || shown.Targets[0].DNS.Answers[0] != "10.1.2.3" || !shown.NamesShown {
		t.Fatalf("show names: %+v %v", shown, err)
	}
	cfg.Privacy = &PrivacySettings{ShowNames: true}
	if set, err := runProbes(context.Background(), cfg, keys, ProbeRequest{Checks: []string{ProbeDNS}}); err != nil || set.Targets[0].Name != "cache.corp.example" {
		t.Fatalf("privacy.showNames: %+v %v", set, err)
	}
	// A key folder inside the recordings is refused: the value is hidden, never readable.
	cfg.Privacy = nil
	inside, err := runProbes(context.Background(), cfg, filepath.Join(cfg.Folder, "x"), ProbeRequest{Checks: []string{ProbeDNS}})
	if err != nil || inside.Targets[0].Name != "hidden" {
		t.Fatalf("key inside recordings: %+v %v", inside, err)
	}
}

func TestProbeProxyNamesOnlyTheHashedProxy(t *testing.T) {
	cfg, keys := connProbeRig(t, probeDep{kind: "mongo", host: "db.corp.example", port: 27017})
	res, err := runProbes(context.Background(), cfg, keys, ProbeRequest{Checks: []string{ProbeProxy}})
	if err != nil {
		t.Fatal(err)
	}
	p := res.Targets[0].Proxy
	if p.Route != "proxy" || p.Source != "winhttp" || !strings.HasPrefix(p.Proxy, "h:") {
		t.Fatalf("%+v", p)
	}
	if got := firstProxy("http=a:1;https=http://user:pw@b:2/"); got != "b:2" {
		t.Errorf("firstProxy %q", got)
	}
	if !bypassed("*.corp.example;<local>", "DB.corp.example") || !bypassed("<local>", "db") || bypassed("*.corp.example", "corp.example.net") {
		t.Error("bypass list")
	}
}

func TestProbeCloudAndAzureEvents(t *testing.T) {
	for _, cloud := range []string{"aws", "gcp", "azure", "none"} {
		t.Run(cloud, func(t *testing.T) {
			cfg, keys := connProbeRig(t)
			var scheduled int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				say := func(s string) { _, _ = w.Write([]byte(s)) }
				switch {
				case r.URL.Path == "/metadata/scheduledevents":
					scheduled++
					say(`{"DocumentIncarnation":1,"Events":[{"EventType":"Freeze","EventStatus":"Scheduled","NotBefore":"Mon, 19 Sep 2026 18:29:47 GMT","DurationInSeconds":5,"Resources":["secret-vm"],"Description":"secret text"}]}`)
				case cloud == "aws" && r.Method == http.MethodPut && r.URL.Path == "/latest/api/token":
					say("tok")
				case cloud == "aws" && r.Header.Get("X-aws-ec2-metadata-token") == "tok" && r.URL.Path == "/latest/meta-data/instance-type":
					say("m5.large")
				case cloud == "aws" && r.URL.Path == "/latest/meta-data/events/maintenance/scheduled":
					say(`[{"Code":"system-reboot","State":"active","NotBefore":"21 Jan 2026 09:00:43 GMT","EventId":"instance-event-1"}]`)
				case cloud == "gcp" && strings.HasPrefix(r.URL.Path, "/computeMetadata/"):
					w.Header().Set("Metadata-Flavor", "Google")
					switch {
					case strings.HasSuffix(r.URL.Path, "machine-type"):
						say("projects/123456/machineTypes/n2-standard-4")
					case strings.HasSuffix(r.URL.Path, "maintenance-event"):
						say("MIGRATE_ON_HOST_MAINTENANCE")
					default:
						say("FALSE")
					}
				case cloud == "azure" && r.URL.Path == "/metadata/instance/compute/vmSize":
					say("Standard_D4s_v3")
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			cloudBase = srv.URL
			res, err := runProbes(context.Background(), cfg, keys, ProbeRequest{Checks: []string{ProbeCloud}})
			if err != nil {
				t.Fatal(err)
			}
			if scheduled != 0 || res.AzureEvents != nil {
				t.Fatal("scheduled events were asked without being named")
			}
			raw, _ := json.Marshal(res)
			for _, bad := range []string{"123456", "instance-event-1"} {
				if strings.Contains(string(raw), bad) {
					t.Fatalf("an id is in the answer: %s", raw)
				}
			}
			switch {
			case cloud == "none":
				if res.Cloud.State != "none" {
					t.Fatalf("%s", raw)
				}
			case res.Cloud.Provider != cloud || res.Cloud.MachineType == "":
				t.Fatalf("%s", raw)
			case cloud != "azure" && len(res.Cloud.Maintenance) != 1:
				t.Fatalf("%s", raw)
			}
			az, err := runProbes(context.Background(), cfg, keys, ProbeRequest{Checks: []string{ProbeAzureEvents}})
			if err != nil || scheduled != 1 || az.AzureEvents.State != "ok" || az.AzureEvents.Events[0].Kind != "Freeze" || az.Notices[0] != AzureEventsWarning {
				t.Fatalf("azure events: %+v %v", az.AzureEvents, err)
			}
			if raw, _ := json.Marshal(az); strings.Contains(string(raw), "secret") {
				t.Fatalf("machine name or text kept: %s", raw)
			}
		})
	}
}

func TestProbeSavedSharesAreDependencies(t *testing.T) {
	cfg := Default()
	cfg.Folder = t.TempDir()
	cfg.DiskDrives = &DiskDrivesSettings{Mode: DiskModeRecording, Shares: []string{`\\files01\a`, `\\FILES01\b`}}
	deps, problems := savedDependencies(cfg)
	if len(problems) != 0 || len(deps) != 1 || deps[0].host != "files01" || deps[0].port != 445 {
		t.Fatalf("%+v %v", deps, problems)
	}
}
