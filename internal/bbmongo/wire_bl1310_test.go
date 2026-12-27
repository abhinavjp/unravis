package bbmongo

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// wireServer answers OP_MSG on a loopback port: a greeting to the driver, and answer(command) to an aggregate. It refuses a repeated
// field the way MongoDB does, which is what a fake above the driver cannot show: the driver adds maxTimeMS after the command is built.
func wireServer(t *testing.T, answer func(cmd bson.Raw) bson.D) *Client {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveWire(conn, answer)
		}
	}()
	// The stable API makes the driver greet with OP_MSG too, so the fake speaks one message format.
	mc, err := mongo.Connect(options.Client().SetHosts([]string{ln.Addr().String()}).SetDirect(true).SetMaxPoolSize(1).
		SetServerAPIOptions(options.ServerAPI(options.ServerAPIVersion1)))
	if err != nil {
		t.Fatal(err)
	}
	c := &Client{mc: mc, ceiling: DefaultReplyCeiling}
	c.exec = c.runCommand
	t.Cleanup(func() { c.Close(context.Background()) })
	return c
}

func serveWire(conn net.Conn, answer func(cmd bson.Raw) bson.D) {
	defer func() { _ = conn.Close() }()
	const head = 16 + 4 + 1 // header, flags, section kind
	for {
		var h [head]byte
		if _, err := io.ReadFull(conn, h[:]); err != nil {
			return
		}
		n := binary.LittleEndian.Uint32(h[:4])
		if n < head || n > 1<<20 {
			return
		}
		body := make([]byte, n-head)
		if _, err := io.ReadFull(conn, body); err != nil {
			return
		}
		size := int(binary.LittleEndian.Uint32(body))
		if size > len(body) {
			return
		}
		doc, err := bson.Marshal(wireReply(body[:size], answer))
		if err != nil {
			return
		}
		out := make([]byte, head, head+len(doc))
		binary.LittleEndian.PutUint32(out[0:], uint32(head+len(doc))) //nolint:gosec // a small reply
		copy(out[8:12], h[4:8])                                       // responseTo
		binary.LittleEndian.PutUint32(out[12:], 2013)
		if _, err := conn.Write(append(out, doc...)); err != nil {
			return
		}
	}
}

func wireReply(cmd bson.Raw, answer func(cmd bson.Raw) bson.D) bson.D {
	els, err := cmd.Elements()
	if err != nil || len(els) == 0 {
		return wireError(9, "FailedToParse")
	}
	seen := map[string]bool{}
	for _, e := range els {
		if seen[e.Key()] {
			return wireError(40413, "IDLDuplicateField")
		}
		seen[e.Key()] = true
	}
	switch els[0].Key() {
	case "aggregate":
		return answer(cmd)
	case "hello":
		return bson.D{{Key: "isWritablePrimary", Value: true}, {Key: "minWireVersion", Value: 0}, {Key: "maxWireVersion", Value: 21},
			{Key: "maxBsonObjectSize", Value: 16 << 20}, {Key: "maxMessageSizeBytes", Value: 48000000}, {Key: "maxWriteBatchSize", Value: 100000}, {Key: "ok", Value: 1.0}}
	}
	return bson.D{{Key: "ok", Value: 1.0}}
}

func wireError(code int32, name string) bson.D {
	return bson.D{{Key: "ok", Value: 0.0}, {Key: "errmsg", Value: "planted " + plantedUser}, {Key: "code", Value: code}, {Key: "codeName", Value: name}}
}

// BL-1310: the count as the driver really sends it is accepted by a server that refuses a repeated field, with one time limit on it.
func TestBL1310ProfileCountOnTheWireCarriesOneTimeLimit(t *testing.T) {
	limit := make(chan int64, 8)
	c := wireServer(t, func(cmd bson.Raw) bson.D {
		n, _ := cmd.Lookup("maxTimeMS").AsInt64OK()
		limit <- n
		return bson.D{{Key: "cursor", Value: bson.D{{Key: "firstBatch", Value: bson.A{bson.D{{Key: "n", Value: int32(7)}, {Key: "maxMillis", Value: int32(56)}}}},
			{Key: "id", Value: int64(0)}, {Key: "ns", Value: "app.system.profile"}}}, {Key: "ok", Value: 1.0}}
	})
	raw, err := c.ProfileCount(context.Background(), "app", time.Now())
	if err != nil {
		t.Fatalf("the count was refused: %v", err)
	}
	if p := ParseProfile(raw); p.Count == nil || *p.Count != 7 {
		t.Fatalf("count = %v", p.Count)
	}
	if n := <-limit; n <= 0 || n > profileMaxTimeMS {
		t.Fatalf("maxTimeMS on the wire = %d, want 1 to %d", n, profileMaxTimeMS)
	}
}

// BL-1310: the three failures the driver reports from a server that answered, or did not in time, are three different errors.
func TestBL1310ProfileCountFailureNamesItsCause(t *testing.T) {
	for name, c := range map[string]struct {
		answer func(bson.Raw) bson.D
		want   error
	}{
		"stopped by the server": {func(bson.Raw) bson.D { return wireError(50, "MaxTimeMSExpired") }, ErrTimeLimit},
		"no answer in time":     {func(bson.Raw) bson.D { time.Sleep(time.Second); return wireError(50, "MaxTimeMSExpired") }, ErrTimeLimit},
		"not permitted":         {func(bson.Raw) bson.D { return wireError(13, "Unauthorized") }, ErrNoAccess},
		"refused as malformed":  {func(bson.Raw) bson.D { return wireError(40413, "IDLDuplicateField") }, ErrCommandFailed},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := wireServer(t, c.answer).ProfileCount(context.Background(), "app", time.Now())
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
}
