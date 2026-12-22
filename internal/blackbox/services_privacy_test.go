package blackbox

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// servicePrivacyMarkers are planted in every text a Windows service carries beyond its short name. None may reach the
// services block or the sample (REQ-004).
var servicePrivacyMarkers = []string{
	"PLANTED_BINARY_PATH", "PLANTED_CMDLINE", "PLANTED_ACCOUNT", "PLANTED_SID", "PLANTED_DISPLAY", "PLANTED_DESCRIPTION",
}

// fakeWindowsService is everything the service manager could tell about one service. The recorder's reading type has
// room for only some of it; the rest has nowhere to go.
type fakeWindowsService struct {
	Name, BinaryPath, CommandLine, Account, SID, Display, Description string
	State                                                             uint8
	PID, ExitCode                                                     uint32
}

func plantedService(name string, state uint8, pid uint32) fakeWindowsService {
	return fakeWindowsService{
		Name:        name,
		BinaryPath:  `C:\Program Files\PLANTED_BINARY_PATH\svc.exe`, // winok: string data, not a path
		CommandLine: `"C:\svc.exe" -k PLANTED_CMDLINE`,              // winok: string data, not a path
		Account:     `NT AUTHORITY\PLANTED_ACCOUNT`,
		SID:         "S-1-5-80-PLANTED_SID",
		Display:     "PLANTED_DISPLAY Server",
		Description: "PLANTED_DESCRIPTION: keeps the site up.",
		State:       state, PID: pid, ExitCode: 1067,
	}
}

// readingOf copies a fake service into the reading type field by field, by name: a field of the fake with no field of
// the same name in serviceReading is dropped because the reading type cannot hold it.
func readingOf(t *testing.T, f fakeWindowsService, owner bool) serviceReading {
	t.Helper()
	var r serviceReading
	src, dst := reflect.ValueOf(f), reflect.ValueOf(&r).Elem()
	for i := 0; i < src.NumField(); i++ {
		if d := dst.FieldByName(src.Type().Field(i).Name); d.IsValid() && d.Type() == src.Field(i).Type() {
			d.Set(src.Field(i))
		}
	}
	r.OwnerAdded = owner
	r.Read = serviceReadOK
	return r
}

func TestServicesPrivacySample(t *testing.T) {
	// The reading type holds exactly the fields of P-01 change 2: one text (the short name) and numbers.
	want := map[string]reflect.Kind{"Name": reflect.String, "OwnerAdded": reflect.Bool, "State": reflect.Uint8, "PID": reflect.Uint32, "ExitCode": reflect.Uint32, "Read": reflect.Uint8}
	assertFields(t, reflect.TypeOf(serviceReading{}), want)
	assertFields(t, reflect.TypeOf(ServiceRow{}), map[string]reflect.Kind{"Name": reflect.String, "State": reflect.Uint8, "Restarts": reflect.Uint32, "ChangedAt": reflect.Pointer, "ExitCode": reflect.Pointer})
	assertFields(t, reflect.TypeOf(ServicesGroup{}), map[string]reflect.Kind{"Items": reflect.Slice, "Unreadable": reflect.Slice, "NotFound": reflect.Slice, "LeftOut": reflect.Slice, "Truncated": reflect.Bool})

	tr := newServiceTracker()
	round := func(i int, pid uint32, states [3]uint8) *ServicesGroup {
		readings := []serviceReading{
			readingOf(t, plantedService("W3SVC", states[0], pid), false),
			readingOf(t, plantedService("MSSQL$SQL2022", states[1], 200), false),
			readingOf(t, plantedService("MyAppSvc", states[2], 300), true),
		}
		// Names that carry a path, a command line, an account, a display name or a description are never written,
		// whichever list they would land in.
		readings = append(readings,
			readingOf(t, plantedService(`C:\Program Files\PLANTED_BINARY_PATH\svc.exe`, ServiceRunning, 1), true), // winok: string data, not a path
			serviceReading{Name: `"C:\svc.exe" -k PLANTED_CMDLINE`, Read: serviceReadUnreadable},                  // winok: string data, not a path
			serviceReading{Name: `NT AUTHORITY\PLANTED_ACCOUNT`, OwnerAdded: true, Read: serviceReadAbsent},
			readingOf(t, plantedService("PLANTED_DISPLAY Server", ServiceStopped, 0), false),
		)
		leftOut := []string{"PLANTED_DESCRIPTION: keeps the site up.", `NT AUTHORITY\PLANTED_ACCOUNT`, "MSSQL$LEFT"}
		return tr.round(svcRound(i), readings, leftOut)
	}
	var g *ServicesGroup
	for i, states := range [][3]uint8{{4, 4, 4}, {1, 3, 4}, {4, 4, 1}} {
		g = round(i, 100, states)
	}
	if g == nil || len(g.Items) != 3 || g.LeftOut == nil {
		t.Fatalf("the test is empty: %+v", g)
	}

	sample := Sample{V: FormatVersion, Run: "run-1", Seq: 3, T: svcRound(2), Services: g}
	for what, v := range map[string]any{"block": g, "sample": sample} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		for _, m := range servicePrivacyMarkers {
			if strings.Contains(text, m) {
				t.Errorf("%s JSON carries %s:\n%s", what, m, text)
			}
		}
		for _, name := range []string{"W3SVC", "MSSQL$SQL2022", "MyAppSvc", "MSSQL$LEFT"} {
			if !strings.Contains(text, `"`+name+`"`) {
				t.Errorf("%s JSON lacks %s (the test would prove nothing):\n%s", what, name, text)
			}
		}
	}
}

func assertFields(t *testing.T, typ reflect.Type, want map[string]reflect.Kind) {
	t.Helper()
	var got []string
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		got = append(got, f.Name)
		if k, ok := want[f.Name]; !ok || f.Type.Kind() != k {
			t.Errorf("%s has field %s of kind %s: only %v may be there", typ.Name(), f.Name, f.Type.Kind(), want)
		}
	}
	sort.Strings(got)
	if len(got) != len(want) {
		t.Errorf("%s fields %v, want exactly %d", typ.Name(), got, len(want))
	}
}
