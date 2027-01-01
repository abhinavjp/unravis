package mcp

import (
	"encoding/binary"
	"testing"
)

func TestForeignUseOfPortSeesALiveConnectionAnotherProcessKept(t *testing.T) {
	const loopback, any4, self = 0x0100007f, 0, 100
	table := func(state, local uint32, port, pid int) []byte {
		b := make([]byte, 4+tcpRowOwnerPIDBytes)
		binary.LittleEndian.PutUint32(b, 1)
		binary.LittleEndian.PutUint32(b[4:], state)
		binary.LittleEndian.PutUint32(b[8:], local)
		b[12], b[13] = byte(port>>8), byte(port)
		binary.LittleEndian.PutUint32(b[24:], uint32(pid))
		return b
	}
	for name, c := range map[string]struct {
		table []byte
		want  bool
	}{
		"another process, connection still open": {table(5, loopback, 51234, 7), true},
		"another process, listening everywhere":  {table(2, any4, 51234, 7), true},
		"our own listener":                       {table(2, loopback, 51234, self), false},
		"our own accepted connection":            {table(5, loopback, 51234, self), false},
		"another port":                           {table(5, loopback, 51235, 7), false},
		"a closing connection":                   {table(11, loopback, 51234, 0), false},
		"another local address":                  {table(5, 0x0200007f, 51234, 7), false},
	} {
		if got, ok := foreignUseOfPort(c.table, 51234, self); !ok || got != c.want {
			t.Errorf("%s: got %v, %v want %v", name, got, ok, c.want)
		}
	}
	for _, bad := range [][]byte{nil, {1, 0, 0, 0}, {255, 255, 255, 255, 0}} {
		if _, ok := foreignUseOfPort(bad, 51234, self); ok {
			t.Error("a broken table must not be trusted")
		}
	}
}
