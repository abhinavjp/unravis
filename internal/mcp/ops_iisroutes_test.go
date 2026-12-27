package mcp

// Backlog: BL-800.

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestBL800OpsRoutesArguments: without iisRoutes the reader is asked what it was asked before; with it only what was given is passed on.
func TestBL800OpsRoutesArguments(t *testing.T) {
	o := newOpFake(t)
	o.out = opOK("ops.blackbox", `{}`, "")
	win := `"from":"` + opTestFrom + `","to":"` + opTestTo + `"`
	base := []string{"ops", "blackbox", "--from", opTestFrom, "--to", opTestTo}
	for args, extra := range map[string][]string{
		"": nil, `,"iisRoutes":false`: nil, `,"iisRoutes":true`: {"--iis-routes"},
		`,"iisRoutes":true,"routeSort":"errors","routeSite":"W3SVC2","routeLimit":5,"rank":true`: {"--rank", "--iis-routes", "--route-sort", "errors", "--route-site", "W3SVC2", "--route-limit", "5"},
	} {
		if _, err := opCall(o.bridge(), "ops_blackbox", `{`+win+args+`}`); err != nil {
			t.Errorf("%s: %v", args, err)
			continue
		}
		if want := slices.Concat(base, extra, opTail); !reflect.DeepEqual(o.last(), want) {
			t.Errorf("%s: argv %q, want %q", args, o.last(), want)
		}
	}
	asked := o.count()
	for _, bad := range []string{
		`"routeSort":"slow"`, `"routeSite":"W3SVC2"`, `"routeLimit":5`, `"iisRoutes":"planted"`, `"iisRoutes":true,"routeSort":"planted"`,
		`"iisRoutes":true,"routeSite":"--planted"`, `"iisRoutes":true,"routeLimit":0`, `"iisRoutes":true,"routeLimit":101`, `"iisRoutes":true,"routeLimit":"planted"`,
	} {
		_, err := opCall(o.bridge(), "ops_blackbox", `{`+win+`,`+bad+`}`)
		if err == nil || Code(err) != CodeInvalidArguments || strings.Contains(err.Error(), "planted") {
			t.Errorf("%s: %v", bad, err)
		}
	}
	if o.count() != asked {
		t.Error("a refused call went out")
	}
}
