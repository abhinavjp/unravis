package store

import (
	"context"
	"crypto/tls"
	"errors"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

// NewInMemory returns a store whose connections are stand-ins: any source can be added, no network connection is opened and no query
// finds a document. It exists so packages above the store (the key keeper's router, the HTTP layer) can test source naming, removal
// and reuse over the real store's own bookkeeping instead of a fake that re-implements it. The service never calls it.
func NewInMemory() *Store {
	return newStore(func(context.Context, string, *tls.Config) (clientHandle, error) { return inMemoryClient{}, nil })
}

type inMemoryClient struct{}

func (inMemoryClient) Probe(context.Context, string, string) (string, string, error) {
	return "in-memory", "", nil
}

func (inMemoryClient) Aggregate(context.Context, string, string, mongo.Pipeline) (mongoCursor, error) {
	return nil, errors.New("the in-memory store holds no documents")
}

func (inMemoryClient) Close(context.Context) error { return nil }
