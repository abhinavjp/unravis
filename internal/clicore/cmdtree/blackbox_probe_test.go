package cmdtree

import (
	"context"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

func TestBlackboxProbeCommand(t *testing.T) {
	old := bbProbeRun
	t.Cleanup(func() { bbProbeRun = old })
	var ran []blackbox.ProbeRequest
	bbProbeRun = func(_ context.Context, r blackbox.ProbeRequest) (blackbox.ProbeAnswer, error) {
		ran = append(ran, r)
		return blackbox.ProbeAnswer{Checks: r.Checks, Notices: []string{blackbox.ShowNamesNotice}, Targets: []blackbox.ProbeTarget{{
			Kind: "redis", Name: "h:0123456789abcdef", Port: 6380, DNS: &blackbox.ProbeDNSResult{State: "not-found"},
		}}}, nil
	}
	if r := run(t, nil, "blackbox", "probe"); r.code == 0 || len(ran) != 0 {
		t.Fatalf("ran without --checks: %d", r.code)
	}
	r := run(t, nil, "blackbox", "probe", "--checks", "dns,tls", "-o", "table")
	if r.code != 0 || len(ran) != 1 || len(ran[0].Checks) != 2 {
		t.Fatalf("%d %s %s", r.code, r.out, r.err)
	}
	for _, want := range []string{"h:0123456789abcdef", "not-found", "--show-names"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("missing %q in %s", want, r.out)
		}
	}
}
