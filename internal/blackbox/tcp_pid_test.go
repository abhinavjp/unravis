package blackbox

import (
	"encoding/binary"
	"encoding/json"
	"reflect"
	"testing"
)

type pidRow struct{ state, pid uint32 }

func tcpTableOf(rows []pidRow) []byte {
	buf := make([]byte, 4+len(rows)*tcpRowStride)
	binary.LittleEndian.PutUint32(buf, uint32(len(rows))) //nolint:gosec // a test table of a few rows
	for i, r := range rows {
		off := 4 + i*tcpRowStride
		binary.LittleEndian.PutUint32(buf[off:], r.state)
		binary.LittleEndian.PutUint32(buf[off+4:], 0x0100007F)
		binary.LittleEndian.PutUint32(buf[off+16:], 0x1BB)
		binary.LittleEndian.PutUint32(buf[off+tcpPIDOffset:], r.pid)
	}
	return buf
}

func repeatRow(rows []pidRow, state, pid uint32, n int) []pidRow {
	for i := 0; i < n; i++ {
		rows = append(rows, pidRow{state, pid})
	}
	return rows
}

func TestTCPOwnersOrderAndTie(t *testing.T) {
	var rows []pidRow
	rows = repeatRow(rows, 5, 300, 2)
	rows = repeatRow(rows, 11, 300, 1)
	rows = repeatRow(rows, 5, 100, 2)
	rows = repeatRow(rows, 2, 200, 5)
	want := []TCPOwner{
		{PID: 200, Count: 5},
		{PID: 300, Count: 3, Established: 2, TimeWait: 1},
		{PID: 100, Count: 2, Established: 2},
	}
	if got := tcpOwnersFromTable(tcpTableOf(rows)); !reflect.DeepEqual(got, want) {
		t.Fatalf("owners = %+v, want %+v", got, want)
	}
	tie := repeatRow(repeatRow(nil, 5, 9, 2), 5, 4, 2)
	got := tcpOwnersFromTable(tcpTableOf(tie))
	if len(got) != 2 || got[0].PID != 4 || got[1].PID != 9 {
		t.Fatalf("tie order = %+v, want pid 4 then 9", got)
	}
}

func TestTCPOwnersKeepsOnlyTopFive(t *testing.T) {
	var rows []pidRow
	for pid := uint32(1); pid <= 8; pid++ {
		rows = repeatRow(rows, 5, pid, int(pid))
	}
	got := tcpOwnersFromTable(tcpTableOf(rows))
	if len(got) != tcpTopOwners {
		t.Fatalf("len = %d, want %d", len(got), tcpTopOwners)
	}
	for i, o := range got {
		if want := uint32(8 - i); o.PID != want || o.Count != want { //nolint:gosec // i is 0..4
			t.Fatalf("owner %d = %+v, want pid/count %d", i, o, want)
		}
	}
}

func TestTCPOwnersEmptyAndShort(t *testing.T) {
	if tcpOwnersFromTable(nil) != nil || tcpOwnersFromTable(tcpTableOf(nil)) != nil {
		t.Fatal("empty table must give no owners")
	}
	full := tcpTableOf(repeatRow(nil, 5, 7, 3))
	if got := tcpOwnersFromTable(full[:4+tcpRowStride+10]); len(got) != 1 || got[0].Count != 1 {
		t.Fatalf("partial row counted: %+v", got)
	}
}

func TestTCPOwnersOverCeilingReadsAndAllocatesNothing(t *testing.T) {
	reads := 0
	allocs := testing.AllocsPerRun(5, func() {
		res, err := tcpTableSnapshot(
			func() (uint32, error) { return maxTCPTableBytes + 1, nil },
			func([]byte) (uint32, error) { reads++; return 0, nil })
		if err != nil || !res.truncated || res.owners != nil || res.counts != nil {
			t.Fatalf("over ceiling = %+v, %v; want truncated and nothing else", res, err)
		}
	})
	if reads != 0 || allocs != 0 {
		t.Fatalf("over ceiling: %d reads, %v allocs, want 0, 0", reads, allocs)
	}
}

func TestTCPSnapshotCarriesOwners(t *testing.T) {
	tbl := tcpTableOf(repeatRow(nil, 5, 77, 2))
	res, err := tcpTableSnapshot(
		func() (uint32, error) { return uint32(len(tbl)), nil },             //nolint:gosec // a test table of a few rows
		func(b []byte) (uint32, error) { return uint32(copy(b, tbl)), nil }) //nolint:gosec // a test table of a few rows
	if err != nil || len(res.owners) != 1 || res.owners[0].PID != 77 || res.owners[0].Count != 2 {
		t.Fatalf("snapshot = %+v, %v", res, err)
	}
}

func TestTCPOwnersCarryNoAddressOrName(t *testing.T) {
	typ := reflect.TypeOf(TCPOwner{})
	for i := 0; i < typ.NumField(); i++ {
		switch typ.Field(i).Name {
		case "PID", "Count", "TimeWait", "Established":
		default:
			t.Fatalf("TCPOwner has unexpected field %s", typ.Field(i).Name)
		}
	}
}

// Worst case: the row cap, every owner distinct enough that 5000 compete.
func TestTCPOwnersWorstCaseJSONUnderOneKB(t *testing.T) {
	rows := make([]pidRow, 0, maxTCPStateRows)
	for i := 0; i < maxTCPStateRows; i++ {
		state := uint32(5)
		if i%2 == 0 {
			state = 11
		}
		rows = append(rows, pidRow{state, 4_000_000_000 + uint32(i%5000)})
	}
	owners := tcpOwnersFromTable(tcpTableOf(rows))
	if len(owners) != tcpTopOwners {
		t.Fatalf("owners = %d, want %d", len(owners), tcpTopOwners)
	}
	with, _ := json.Marshal(&TCPGroup{Owners: owners})
	without, _ := json.Marshal(&TCPGroup{})
	if added := len(with) - len(without); added >= 1024 {
		t.Fatalf("owners add %d bytes per sample, budget is under 1024", added)
	} else {
		t.Logf("worst case owners add %d bytes per sample", added)
	}
}

func BenchmarkTCPOwnersWorstCase(b *testing.B) {
	rows := make([]pidRow, 0, maxTCPStateRows)
	for i := 0; i < maxTCPStateRows; i++ {
		rows = append(rows, pidRow{5, uint32(i % 5000)})
	}
	tbl := tcpTableOf(rows)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tcpOwnersFromTable(tbl)
	}
}
