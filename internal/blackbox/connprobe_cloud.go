package blackbox

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// The cloud metadata service of AWS, Google Cloud and Azure is one fixed link-local address that only the virtual machine
// itself can reach. Only the machine type and planned maintenance are read: no instance, account, subscription or project
// id, no machine name and no free text.

// cloudBase is the metadata address. A variable so tests use a local fake server; no caller can set it.
var cloudBase = "http://169.254.169.254"

const (
	cloudMaxBody   = 64 << 10
	cloudMaxEvents = 16
)

// ProbeCloudEvent is one planned maintenance entry.
type ProbeCloudEvent struct {
	Kind      string `json:"kind"`
	State     string `json:"state,omitempty"`
	NotBefore string `json:"notBefore,omitempty"`
	NotAfter  string `json:"notAfter,omitempty"`
	Seconds   int    `json:"durationSeconds,omitempty"`
}

// ProbeCloudResult is what the metadata service of this machine says.
type ProbeCloudResult struct {
	// State is ok, or none when no AWS, Google Cloud or Azure metadata service answered in time.
	State       string `json:"state"`
	Provider    string `json:"provider,omitempty"`
	MachineType string `json:"machineType,omitempty"`
	// Maintenance holds planned events (AWS scheduled events, Google Cloud maintenance or preemption). Azure's are a separate check.
	Maintenance []ProbeCloudEvent `json:"maintenance"`
	// Unread names what the service did not give.
	Unread []string `json:"unread"`
}

// ProbeAzureResult is Azure's scheduled events.
type ProbeAzureResult struct {
	// State is ok or failed (not an Azure machine, or the service did not answer in time).
	State   string            `json:"state"`
	Events  []ProbeCloudEvent `json:"events"`
	Warning string            `json:"warning"`
}

var cloudWordRe = regexp.MustCompile(`^[A-Za-z0-9 ._:,+()-]{0,64}$`)

// cloudWord keeps a short plain value from the service; anything else is replaced.
func cloudWord(s string) string {
	s = strings.TrimSpace(s)
	if cloudWordRe.MatchString(s) {
		return s
	}
	return "other"
}

func cloudDo(ctx context.Context, method, path, header, value string) (string, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, method, cloudBase+path, nil)
	if err != nil {
		return "", nil, err
	}
	if header != "" {
		req.Header.Set(header, value)
	}
	// Never through a proxy and never after a redirect: the request stays on the fixed address.
	client := &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", nil, errors.New("the metadata service said no")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, cloudMaxBody))
	return string(b), res.Header, err
}

func probeCloud(ctx context.Context, timeout time.Duration) *ProbeCloudResult {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// The three are asked at once, so a machine that is not in a cloud costs one time limit, not three.
	found := make(chan *ProbeCloudResult, 3)
	for _, f := range []func(context.Context) *ProbeCloudResult{awsMetadata, gcpMetadata, azureMetadata} {
		go func() { found <- f(ctx) }()
	}
	for range 3 {
		if r := <-found; r != nil {
			return r
		}
	}
	return &ProbeCloudResult{State: "none", Maintenance: []ProbeCloudEvent{}, Unread: []string{}}
}

func newCloud(provider, machineType string) *ProbeCloudResult {
	return &ProbeCloudResult{State: "ok", Provider: provider, MachineType: cloudWord(machineType), Maintenance: []ProbeCloudEvent{}, Unread: []string{}}
}

func awsMetadata(ctx context.Context) *ProbeCloudResult {
	token, _, err := cloudDo(ctx, http.MethodPut, "/latest/api/token", "X-aws-ec2-metadata-token-ttl-seconds", "60")
	if err != nil || token == "" {
		return nil
	}
	get := func(path string) (string, error) {
		s, _, err := cloudDo(ctx, http.MethodGet, "/latest/meta-data/"+path, "X-aws-ec2-metadata-token", token)
		return s, err
	}
	kind, err := get("instance-type")
	if err != nil {
		return nil
	}
	r := newCloud("aws", kind)
	var events []struct{ Code, State, NotBefore, NotAfter string }
	if s, err := get("events/maintenance/scheduled"); err != nil || json.Unmarshal([]byte(s), &events) != nil {
		r.Unread = append(r.Unread, "scheduled events")
	}
	for _, e := range events[:min(len(events), cloudMaxEvents)] {
		r.Maintenance = append(r.Maintenance, ProbeCloudEvent{Kind: cloudWord(e.Code), State: cloudWord(e.State), NotBefore: cloudWord(e.NotBefore), NotAfter: cloudWord(e.NotAfter)})
	}
	return r
}

func gcpMetadata(ctx context.Context) *ProbeCloudResult {
	get := func(path string) (string, bool) {
		s, h, err := cloudDo(ctx, http.MethodGet, "/computeMetadata/v1/instance/"+path, "Metadata-Flavor", "Google")
		return s, err == nil && h.Get("Metadata-Flavor") == "Google"
	}
	kind, ok := get("machine-type")
	if !ok {
		return nil
	}
	r := newCloud("gcp", kind[strings.LastIndex(kind, "/")+1:]) // the rest of the path holds the project number
	if s, ok := get("maintenance-event"); !ok {
		r.Unread = append(r.Unread, "maintenance event")
	} else if s = cloudWord(s); s != "" && s != "NONE" {
		r.Maintenance = append(r.Maintenance, ProbeCloudEvent{Kind: strings.ReplaceAll(s, "_", "-")})
	}
	if s, ok := get("preempted"); ok && strings.TrimSpace(s) == "TRUE" {
		r.Maintenance = append(r.Maintenance, ProbeCloudEvent{Kind: "preempted"})
	}
	return r
}

func azureMetadata(ctx context.Context) *ProbeCloudResult {
	kind, _, err := cloudDo(ctx, http.MethodGet, "/metadata/instance/compute/vmSize?api-version=2021-02-01&format=text", "Metadata", "true")
	if err != nil || kind == "" || !cloudWordRe.MatchString(strings.TrimSpace(kind)) {
		return nil
	}
	return newCloud("azure", kind)
}

func probeAzureEvents(ctx context.Context, timeout time.Duration) *ProbeAzureResult {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	r := &ProbeAzureResult{State: "failed", Events: []ProbeCloudEvent{}, Warning: AzureEventsWarning}
	body, _, err := cloudDo(ctx, http.MethodGet, "/metadata/scheduledevents?api-version=2020-07-01", "Metadata", "true")
	var doc struct {
		Events *[]struct {
			EventType, EventStatus, NotBefore string
			DurationInSeconds                 int
		}
	}
	if err != nil || json.Unmarshal([]byte(body), &doc) != nil || doc.Events == nil {
		return r
	}
	r.State = "ok"
	for _, e := range (*doc.Events)[:min(len(*doc.Events), cloudMaxEvents)] {
		r.Events = append(r.Events, ProbeCloudEvent{Kind: cloudWord(e.EventType), State: cloudWord(e.EventStatus), NotBefore: cloudWord(e.NotBefore), Seconds: e.DurationInSeconds})
	}
	return r
}
