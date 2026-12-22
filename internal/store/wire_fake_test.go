package store

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net"
	"sync"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// fakeOldMongo is a TCP server that answers the way a MongoDB server of a given wire version answers a driver handshake: the legacy
// OP_QUERY isMaster gets an OP_REPLY that names its wire version. It never stores or reads data. A server older than 3.6 (wire 6) does
// not know OP_MSG, so like a real 3.4 it closes the connection on one. It lets the tests prove what the drivers do with an old server
// without a real MongoDB 3.4 (BL-1027, BL-AUD-061).
type fakeOldMongo struct {
	ln       net.Listener
	wire     int32
	mu       sync.Mutex
	opMsgs   int
	isMaster int
	conns    map[net.Conn]struct{}
	wg       sync.WaitGroup
}

const (
	opReply = 1
	opQuery = 2004
	opMsg   = 2013
)

func startFakeOldMongo(t *testing.T, wire int32) *fakeOldMongo {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	f := &fakeOldMongo{ln: ln, wire: wire, conns: map[net.Conn]struct{}{}}
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			f.mu.Lock()
			f.conns[conn] = struct{}{}
			f.mu.Unlock()
			f.wg.Add(1)
			go func() { defer f.wg.Done(); f.serve(conn) }()
		}
	}()
	t.Cleanup(func() {
		if err := ln.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Logf("close fake listener: %v", err)
		}
		f.mu.Lock()
		for c := range f.conns {
			_ = c.Close() // ends the serve loops still reading, so Wait returns
		}
		f.mu.Unlock()
		f.wg.Wait()
	})
	return f
}

func (f *fakeOldMongo) uri() string {
	return "mongodb://" + f.ln.Addr().String() + "/?directConnection=true"
}

func (f *fakeOldMongo) counts() (isMaster, opMsgs int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.isMaster, f.opMsgs
}

func (f *fakeOldMongo) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	for {
		var header [16]byte
		if _, err := io.ReadFull(conn, header[:]); err != nil {
			return
		}
		length := binary.LittleEndian.Uint32(header[0:4])
		var requestID [4]byte
		copy(requestID[:], header[4:8])
		opCode := binary.LittleEndian.Uint32(header[12:16])
		if length < 16 || length > 1<<20 {
			return
		}
		body := make([]byte, length-16)
		if _, err := io.ReadFull(conn, body); err != nil {
			return
		}
		switch opCode {
		case opMsg:
			f.mu.Lock()
			f.opMsgs++
			f.mu.Unlock()
			return // MongoDB 3.4 and older do not know OP_MSG; for newer wire versions the fake answers the handshake only
		case opQuery:
			f.mu.Lock()
			f.isMaster++
			f.mu.Unlock()
			if !f.reply(conn, requestID) {
				return
			}
		default:
			return
		}
	}
}

func (f *fakeOldMongo) reply(conn net.Conn, responseTo [4]byte) bool {
	doc, err := bson.Marshal(bson.D{
		{Key: "ismaster", Value: true}, {Key: "maxBsonObjectSize", Value: int32(16 << 20)}, {Key: "maxMessageSizeBytes", Value: int32(48000000)},
		{Key: "maxWriteBatchSize", Value: int32(1000)}, {Key: "minWireVersion", Value: int32(0)}, {Key: "maxWireVersion", Value: f.wire},
		{Key: "readOnly", Value: false}, {Key: "ok", Value: 1.0},
	})
	if err != nil {
		return false
	}
	size := 36 + len(doc)
	if size > math.MaxInt32 {
		return false
	}
	msg := make([]byte, 36, size)
	binary.LittleEndian.PutUint32(msg[0:4], uint32(size))
	binary.LittleEndian.PutUint32(msg[4:8], 1)
	copy(msg[8:12], responseTo[:])
	binary.LittleEndian.PutUint32(msg[12:16], opReply)
	// responseFlags (4), cursorID (8), startingFrom (4) stay zero; numberReturned is 1.
	binary.LittleEndian.PutUint32(msg[32:36], 1)
	msg = append(msg, doc...)
	_, err = conn.Write(msg)
	return err == nil
}
