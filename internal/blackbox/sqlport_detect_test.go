package blackbox

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

type fakeSQLPortSource struct {
	instances []SQLInstance
	err       error
}

func (f fakeSQLPortSource) Instances() ([]SQLInstance, error) {
	return f.instances, f.err
}

func fakeDial(listeningPorts ...int) func(int, time.Duration) error {
	set := make(map[int]bool, len(listeningPorts))
	for _, p := range listeningPorts {
		set[p] = true
	}
	return func(port int, _ time.Duration) error {
		if set[port] {
			return nil
		}
		return errors.New("connection refused")
	}
}

func TestDetectSQLPorts(t *testing.T) {
	errReg := errors.New("registry read failed")

	tests := []struct {
		name    string
		src     SQLPortSource
		dial    func(int, time.Duration) error
		want    []SQLPortCandidate
		wantErr error
	}{
		{
			name: "default instance static 1433 listening",
			src: fakeSQLPortSource{instances: []SQLInstance{
				{Name: "MSSQLSERVER", StaticPort: "1433", TCPEnabled: true},
			}},
			dial: fakeDial(1433),
			want: []SQLPortCandidate{
				{Instance: "MSSQLSERVER", Port: 1433, Source: "registry-static", Listening: true, Dynamic: false},
			},
		},
		{
			name: "named instance dynamic port",
			src: fakeSQLPortSource{instances: []SQLInstance{
				{Name: "SQLEXPRESS", StaticPort: "", DynamicPort: "54321", TCPEnabled: true},
			}},
			dial: fakeDial(54321),
			want: []SQLPortCandidate{
				{Instance: "SQLEXPRESS", Port: 54321, Source: "registry-dynamic", Listening: true, Dynamic: true},
			},
		},
		{
			name: "comma separated static and zero ignored",
			src: fakeSQLPortSource{instances: []SQLInstance{
				{Name: "INST1", StaticPort: "0, 1435", DynamicPort: "50000", TCPEnabled: true},
				{Name: "INST2", StaticPort: "0", DynamicPort: "0", TCPEnabled: true},
				{Name: "INST3", StaticPort: "", DynamicPort: "", TCPEnabled: true},
			}},
			dial: fakeDial(),
			want: []SQLPortCandidate{
				{Instance: "INST1", Port: 1435, Source: "registry-static", Listening: false, Dynamic: false},
			},
		},
		{
			name: "out of range ignored",
			src: fakeSQLPortSource{instances: []SQLInstance{
				{Name: "BADLOW", StaticPort: "-1", DynamicPort: "0", TCPEnabled: true},
				{Name: "BADHIGH", StaticPort: "65536", DynamicPort: "70000", TCPEnabled: true},
				{Name: "BADTEXT", StaticPort: "abc", DynamicPort: "1434", TCPEnabled: true},
			}},
			dial: fakeDial(1434),
			want: []SQLPortCandidate{
				{Instance: "BADTEXT", Port: 1434, Source: "registry-dynamic", Listening: true, Dynamic: true},
			},
		},
		{
			name: "duplicates collapsed",
			src: fakeSQLPortSource{instances: []SQLInstance{
				{Name: "INST1", StaticPort: "1433", TCPEnabled: true},
				{Name: "INST2", StaticPort: "1433", TCPEnabled: true},
			}},
			dial: fakeDial(1433),
			want: []SQLPortCandidate{
				{Instance: "INST1", Port: 1433, Source: "registry-static", Listening: true, Dynamic: false},
			},
		},
		{
			name: "tcp disabled instance skipped",
			src: fakeSQLPortSource{instances: []SQLInstance{
				{Name: "DISABLED", StaticPort: "1433", TCPEnabled: false},
				{Name: "ENABLED", StaticPort: "1434", TCPEnabled: true},
			}},
			dial: fakeDial(1433, 1434),
			want: []SQLPortCandidate{
				{Instance: "ENABLED", Port: 1434, Source: "registry-static", Listening: true, Dynamic: false},
			},
		},
		{
			name: "sort order listening then default then port",
			src: fakeSQLPortSource{instances: []SQLInstance{
				{Name: "Z_NOT_LISTENING", StaticPort: "1400", TCPEnabled: true},
				{Name: "MSSQLSERVER", StaticPort: "1500", TCPEnabled: true},
				{Name: "A_LISTENING_HIGH", StaticPort: "2000", TCPEnabled: true},
				{Name: "B_LISTENING_LOW", StaticPort: "1434", TCPEnabled: true},
			}},
			dial: fakeDial(2000, 1434),
			want: []SQLPortCandidate{
				{Instance: "B_LISTENING_LOW", Port: 1434, Source: "registry-static", Listening: true, Dynamic: false},
				{Instance: "A_LISTENING_HIGH", Port: 2000, Source: "registry-static", Listening: true, Dynamic: false},
				{Instance: "MSSQLSERVER", Port: 1500, Source: "registry-static", Listening: false, Dynamic: false},
				{Instance: "Z_NOT_LISTENING", Port: 1400, Source: "registry-static", Listening: false, Dynamic: false},
			},
		},
		{
			name: "cap of 8 candidates",
			src: fakeSQLPortSource{instances: []SQLInstance{
				{Name: "I1", StaticPort: "1401", TCPEnabled: true},
				{Name: "I2", StaticPort: "1402", TCPEnabled: true},
				{Name: "I3", StaticPort: "1403", TCPEnabled: true},
				{Name: "I4", StaticPort: "1404", TCPEnabled: true},
				{Name: "I5", StaticPort: "1405", TCPEnabled: true},
				{Name: "I6", StaticPort: "1406", TCPEnabled: true},
				{Name: "I7", StaticPort: "1407", TCPEnabled: true},
				{Name: "I8", StaticPort: "1408", TCPEnabled: true},
				{Name: "I9", StaticPort: "1409", TCPEnabled: true},
				{Name: "I10", StaticPort: "1410", TCPEnabled: true},
			}},
			dial: fakeDial(1409, 1410),
			want: []SQLPortCandidate{
				{Instance: "I9", Port: 1409, Source: "registry-static", Listening: true, Dynamic: false},
				{Instance: "I10", Port: 1410, Source: "registry-static", Listening: true, Dynamic: false},
				{Instance: "I1", Port: 1401, Source: "registry-static", Listening: false, Dynamic: false},
				{Instance: "I2", Port: 1402, Source: "registry-static", Listening: false, Dynamic: false},
				{Instance: "I3", Port: 1403, Source: "registry-static", Listening: false, Dynamic: false},
				{Instance: "I4", Port: 1404, Source: "registry-static", Listening: false, Dynamic: false},
				{Instance: "I5", Port: 1405, Source: "registry-static", Listening: false, Dynamic: false},
				{Instance: "I6", Port: 1406, Source: "registry-static", Listening: false, Dynamic: false},
			},
		},
		{
			name: "odd instance name dropped",
			src: fakeSQLPortSource{instances: []SQLInstance{
				{Name: "", StaticPort: "1433", TCPEnabled: true},
				{Name: "BAD NAME", StaticPort: "1434", TCPEnabled: true},
				{Name: "../evil", StaticPort: "1435", TCPEnabled: true},
				{Name: "OK_1$#", StaticPort: "1436", TCPEnabled: true},
			}},
			dial: fakeDial(1436),
			want: []SQLPortCandidate{
				{Instance: "OK_1$#", Port: 1436, Source: "registry-static", Listening: true, Dynamic: false},
			},
		},
		{
			name: "registry error returns partials plus error",
			src: fakeSQLPortSource{
				instances: []SQLInstance{
					{Name: "PARTIAL", StaticPort: "1433", TCPEnabled: true},
				},
				err: errReg,
			},
			dial: fakeDial(1433),
			want: []SQLPortCandidate{
				{Instance: "PARTIAL", Port: 1433, Source: "registry-static", Listening: true, Dynamic: false},
			},
			wantErr: errReg,
		},
		{
			name: "fallback 1433 when no registry candidate and 1433 listening",
			src:  fakeSQLPortSource{},
			dial: fakeDial(1433),
			want: []SQLPortCandidate{
				{Instance: "", Port: 1433, Source: "default", Listening: true, Dynamic: false},
			},
		},
		{
			name: "no fallback when nothing listening on 1433",
			src:  fakeSQLPortSource{},
			dial: fakeDial(),
			want: nil,
		},
		{
			name: "no fallback when registry candidate exists even if not listening",
			src: fakeSQLPortSource{instances: []SQLInstance{
				{Name: "NAMED", StaticPort: "1434", TCPEnabled: true},
			}},
			dial: fakeDial(1433),
			want: []SQLPortCandidate{
				{Instance: "NAMED", Port: 1434, Source: "registry-static", Listening: false, Dynamic: false},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DetectSQLPorts(tc.src, tc.dial)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
