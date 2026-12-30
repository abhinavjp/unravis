package keeper

import (
	"context"
	"slices"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/store"
)

// mongo.catalog (BL-1007): the names of the databases of one saved MongoDB link and of the collections in each, so a person can pick what
// the AI reader may read. Names only: never a document, a count or a password. It is not on the SYSTEM allow-list, and a SYSTEM or session 0
// caller is refused here as well: the AI agent must not learn names it was not allowed.

// CatalogReply is the answer of mongo.catalog.
type CatalogReply struct {
	Databases []store.DatabaseCollections `json:"databases"`
}

type mongoCataloger interface {
	CatalogMongo(ctx context.Context, in audit.ConnectionInput) ([]store.DatabaseCollections, error)
}

func (b *Backend) mongoCatalog(ctx context.Context, c *Call) (any, error) {
	var a IDArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	c.Record = a.ID
	if systemCaller(c.Caller) {
		return nil, &WireError{Code: CodeRefused, Message: "The key keeper does not serve that caller."}
	}
	runner, ok := b.Runner.(mongoCataloger)
	if !ok {
		return nil, &WireError{Code: CodeUnavailable, Message: "This key keeper cannot list databases."}
	}
	rec, err := describeMongo(b.Mongo, a.ID)
	if err != nil {
		return nil, classify(err)
	}
	in, err := b.mongoResolve(opsConnection(rec))
	if err != nil {
		return nil, err
	}
	if err := keeperMongoAllowed(in); err != nil {
		return nil, err
	}
	if !b.claim("catalog:" + a.ID) {
		return nil, errBusy
	}
	defer b.release("catalog:" + a.ID)
	all, err := runner.CatalogMongo(ctx, in)
	if err != nil {
		return nil, scrubbed(err, []string{in.Password})
	}
	// Only names a mark could hold leave.
	out := CatalogReply{Databases: []store.DatabaseCollections{}}
	for _, d := range all {
		if !OpsDatabaseNameOK(d.Database) {
			continue
		}
		cols := slices.DeleteFunc(append([]string{}, d.Collections...), func(n string) bool { return !OpsCollectionNameOK(n) })
		out.Databases = append(out.Databases, store.DatabaseCollections{Database: d.Database, Collections: cols})
	}
	return out, nil
}
