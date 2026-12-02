package blackbox

import (
	"reflect"
	"testing"
)

func TestTCPOwnersSkipPidZero(t *testing.T) {
	var rows []pidRow
	rows = repeatRow(rows, tcpStateTimeWait, 0, 50)
	rows = repeatRow(rows, 5, 400, 3)
	rows = repeatRow(rows, 5, 100, 2)
	rows = repeatRow(rows, 2, 200, 1)
	got := tcpOwnersFromTable(tcpTableOf(rows))
	want := []TCPOwner{
		{PID: 400, Count: 3, Established: 3},
		{PID: 100, Count: 2, Established: 2},
		{PID: 200, Count: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v (pid 0 left out)", got, want)
	}
}
