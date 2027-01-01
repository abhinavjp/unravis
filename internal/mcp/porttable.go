package mcp

import "encoding/binary"

const tcpRowOwnerPIDBytes = 24

// foreignUseOfPort reads a Windows TCP_TABLE_OWNER_PID_ALL table and says whether a process other than self is listening on, or holds a live
// connection accepted at, 127.0.0.1:port. ok is false when the table is not whole. Connections that are closing carry no more answers and
// are not counted, so the last ones of a copy that has just quit do not matter.
func foreignUseOfPort(table []byte, port, self int) (used, ok bool) {
	if len(table) < 4 {
		return false, false
	}
	count := int(binary.LittleEndian.Uint32(table))
	if count < 0 || count > (len(table)-4)/tcpRowOwnerPIDBytes {
		return false, false
	}
	for i := 0; i < count; i++ {
		row := table[4+i*tcpRowOwnerPIDBytes:]
		state := binary.LittleEndian.Uint32(row)
		local := binary.LittleEndian.Uint32(row[4:])
		if int(row[8])<<8|int(row[9]) != port || (local != 0 && local != 0x0100007f) || int(binary.LittleEndian.Uint32(row[20:])) == self {
			continue
		}
		if state == 2 || state == 4 || state == 5 { // listen, handshake, established
			return true, true
		}
	}
	return false, true
}
