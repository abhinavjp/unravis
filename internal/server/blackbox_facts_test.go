package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// A recording whose facts change on the second hour: the server restarted, a restart is waiting, a service stopped, and a certificate
// with a planted subject was replaced. The hostile text of the host must not come out.
func factsRec(r *simRec) {
	r.Facts = func(t time.Time) *blackbox.FactsGroup {
		if t.Minute() != 0 || t.Second() != 0 {
			return nil
		}
		f := &blackbox.FactsGroup{OS: "Windows Server 2019 Standard", TimeZone: "GMT Standard Time", BootTime: "2026-11-20T03:00:00Z",
			Services: []blackbox.ServiceFact{{Name: "W3SVC", State: "running", Start: "auto"}},
			Certs:    []blackbox.CertFact{{Subject: "CN=PLANTED-SUBJECT.corp", Thumbprint: "AABBCCDDEEFF00112233445566778899AABBCCDD", NotAfter: "2027-02-01T00:00:00Z"}}}
		if t.Hour() > invT0.Hour()+1 {
			f.BootTime, f.PendingReboot = t.Add(-5*time.Minute).UTC().Format(time.RFC3339), true
			f.Services[0].State = "stopped"
			f.Certs[0].Thumbprint = "1122334455667788990011223344556677889900"
			f.Certs[0].Subject = "CN=OTHER-PLANTED-SUBJECT"
			f.OS = "Windows\nServer <script>alert(1)</script>"
		}
		return f
	}
}

func TestBlackboxFactsRouteAnswersLatestAndChanges(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-f", func(r *simRec) { factsRec(r) }))
	it := b.mustAdd(share, "")
	win := `{"start":"` + invT0.Add(-30*time.Minute).Format(time.RFC3339) + `","end":"` + invT0.Add(3*time.Hour).Format(time.RFC3339) + `"}`
	res := b.post("/api/blackbox/"+it.ID+"/facts", win)
	if res.Code != http.StatusOK {
		t.Fatalf("facts = %d %s", res.Code, res.Body)
	}
	var ans bbFactsAnswer
	decodeBody(t, res, &ans)
	if ans.Missing || ans.Facts.Readings < 2 || ans.Facts.Latest == nil || !ans.Facts.Latest.PendingReboot {
		t.Fatalf("answer = %+v", ans.Facts)
	}
	// The read decodes only the hourly lines (SWP-1213-3) but still counts every recorded sample of the window, so the summary
	// never reads as a recorder that was mostly off.
	if ans.Read.Samples < 10*ans.Facts.Readings {
		t.Errorf("read summary counts %d samples for %d hourly readings: the lines that were only checked are missing", ans.Read.Samples, ans.Facts.Readings)
	}
	seen := map[string]bool{}
	for _, c := range ans.Facts.Changes {
		seen[c.What] = true
	}
	for _, want := range []string{"boot-time", "pending-reboot", "service-state", "certificate-added", "certificate-removed"} {
		if !seen[want] {
			t.Errorf("no %s change in %+v", want, ans.Facts.Changes)
		}
	}
	body := res.Body.String()
	for _, bad := range []string{"PLANTED-SUBJECT", "CN=", "<script>", "AABBCCDDEEFF00112233445566778899AABBCCDD"} {
		if strings.Contains(body, bad) {
			t.Errorf("the answer contains %q: %s", bad, body)
		}
	}
	if ans.Facts.Latest.OS != "" {
		t.Errorf("hostile os text kept: %q", ans.Facts.Latest.OS)
	}
}

func TestBlackboxFactsRouteSaysWhenNoFactsWereRecordedAndRefusesBadInput(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-g", nil))
	it := b.mustAdd(share, "")
	win := `{"start":"` + invT0.Add(-30*time.Minute).Format(time.RFC3339) + `","end":"` + invT0.Add(3*time.Hour).Format(time.RFC3339) + `"}`
	res := b.post("/api/blackbox/"+it.ID+"/facts", win)
	if res.Code != http.StatusOK {
		t.Fatalf("facts = %d %s", res.Code, res.Body)
	}
	var ans bbFactsAnswer
	decodeBody(t, res, &ans)
	if !ans.Missing || ans.Facts.Latest != nil || ans.Notice == "" || ans.Facts.Changes == nil {
		t.Errorf("answer = %+v", ans)
	}
	// The route key is written whole ("POST /api/blackbox/{id}/facts") so the route matrix sees this test prove it.
	factsPath := strings.TrimPrefix(fmt.Sprintf("POST /api/blackbox/%s/facts", it.ID), "POST ")
	for name, body := range map[string]string{
		"empty": `{}`, "end before start": `{"start":"2026-12-02T00:00:00Z","end":"2026-12-01T00:00:00Z"}`,
		"over 7 days": `{"start":"2026-12-01T00:00:00Z","end":"2026-12-20T00:00:00Z"}`,
	} {
		if r := b.post(factsPath, body); r.Code != http.StatusBadRequest {
			t.Errorf("%s = %d", name, r.Code)
		}
	}
	if r := b.post("/api/blackbox/bb-000000000000000000000000/facts", win); r.Code != http.StatusNotFound {
		t.Errorf("unknown id = %d", r.Code)
	}
}
