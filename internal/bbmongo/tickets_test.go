package bbmongo

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// MongoDB 8 reports the tickets under queues.execution and no longer under wiredTiger.concurrentTransactions.
func TestCacheTicketsFromQueuesExecution(t *testing.T) {
	raw, err := bson.Marshal(bson.M{"queues": bson.M{"execution": bson.M{
		"read":  bson.M{"out": 3, "available": 1},
		"write": bson.M{"out": 0, "available": 4},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	c := parseCache(raw)
	for name, got := range map[string]*float64{"readOut": c.TicketsReadOut, "readAvail": c.TicketsReadAvail, "writeOut": c.TicketsWriteOut, "writeAvail": c.TicketsWriteAvail} {
		if got == nil {
			t.Fatalf("%s not read", name)
		}
	}
	if *c.TicketsReadOut != 3 || *c.TicketsReadAvail != 1 || *c.TicketsWriteAvail != 4 {
		t.Fatalf("wrong tickets: %v %v %v", *c.TicketsReadOut, *c.TicketsReadAvail, *c.TicketsWriteAvail)
	}
}
