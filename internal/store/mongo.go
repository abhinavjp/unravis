package store

import (
	"api-audit-explorer/internal/audit"
	"context"
	"crypto/tls"
	"errors"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"api-audit-explorer/internal/mongoversion"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type mongoHandle struct {
	client *mongo.Client
	// wire is the newest maxWireVersion this client's own heartbeats reported (BL-1027): the handshake every MongoDB answers, so the
	// generation of an old server is known even when the driver refuses to send it a command.
	wire *wireSeen
}

// wireSeen holds a maxWireVersion seen in a heartbeat; 0 means none yet.
type wireSeen struct{ v atomic.Int32 }

func (w *wireSeen) load() int32 {
	if w == nil {
		return 0
	}
	return w.v.Load()
}

func (w *wireSeen) serverMonitor() *event.ServerMonitor {
	return &event.ServerMonitor{ServerHeartbeatSucceeded: func(e *event.ServerHeartbeatSucceededEvent) {
		if e != nil && e.Reply.MaxWireVersion > 0 {
			w.v.Store(e.Reply.MaxWireVersion)
		}
	}}
}

func defaultClientFactory(ctx context.Context, uri string, tlsConfig *tls.Config) (clientHandle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	modern, err := newModernMongoHandleWithMonitor(ctx, uri, tlsConfig, nil)
	if err != nil {
		return nil, err
	}
	return newAdaptiveMongoHandle(uri, tlsConfig, modern), nil
}

// newModernMongoHandleWithMonitor builds the v2 handle. The monitor is for tests only.
func newModernMongoHandleWithMonitor(ctx context.Context, uri string, tlsConfig *tls.Config, monitor *event.CommandMonitor) (*mongoHandle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	wire := &wireSeen{}
	clientOptions := mongoClientOptions(uri, tlsConfig).SetServerMonitor(wire.serverMonitor())
	if monitor != nil {
		clientOptions.SetMonitor(monitor)
	}
	client, err := mongo.Connect(clientOptions)
	if err != nil {
		return nil, mongoClientSetupFailure(err)
	}
	return &mongoHandle{client: client, wire: wire}, nil
}

// mongoClientOptions applies the URI first so that the app name and the connect
// and server selection timeouts always win over anything the URI carries.
func mongoClientOptions(uri string, tlsConfig *tls.Config) *options.ClientOptions {
	clientOptions := options.Client().ApplyURI(uri).
		SetAppName(appName()).
		SetConnectTimeout(audit.ConnectTimeout).
		SetServerSelectionTimeout(audit.ServerSelectionTimeout).
		SetMaxPoolSize(4).
		SetMinPoolSize(0).
		SetMaxConnIdleTime(2 * time.Minute)
	if tlsConfig != nil {
		clientOptions.SetTLSConfig(tlsConfig.Clone())
	}
	return clientOptions
}

const maxAppNameBytes = 128

// appName identifies Unravis in the server log and currentOp output.
func appName() string {
	version := "dev"
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		version = info.Main.Version
	}
	return truncateAppName("Unravis/" + version)
}

func truncateAppName(name string) string {
	if len(name) > maxAppNameBytes {
		return name[:maxAppNameBytes]
	}
	return name
}

func (m *mongoHandle) Probe(ctx context.Context, database, collection string) (string, string, error) {
	if err := m.client.Ping(ctx, nil); err != nil {
		return "", "", err
	}
	var build struct {
		Version string `bson:"version"`
	}
	if err := m.client.Database("admin").RunCommand(ctx, bson.D{{Key: "buildInfo", Value: 1}}).Decode(&build); err != nil {
		return "", "", err
	}
	if !supportedMongoVersion(build.Version) {
		return build.Version, "", unsupportedServer(mongoversion.FromVersion(build.Version, int(m.wire.load())))
	}
	readProbe := m.client.Database(database).Collection(collection).FindOne(ctx, bson.D{}, options.FindOne().SetProjection(bson.D{{Key: "_id", Value: 1}}))
	if err := readProbe.Err(); err != nil {
		if !errors.Is(err, mongo.ErrNoDocuments) {
			if mongoCommandCodeIs(err, 13) {
				names, listErr := m.client.Database(database).ListCollectionNames(ctx, bson.D{}, options.ListCollections().SetAuthorizedCollections(true))
				return build.Version, "", deniedCollection(err, names, listErr)
			}
			return build.Version, "", err
		}
		// No documents: an empty real collection is fine, a collection that does not exist is a wrong name.
		names, listErr := m.client.Database(database).ListCollectionNames(ctx, bson.D{}, options.ListCollections().SetAuthorizedCollections(true))
		if missing := missingCollection(database, collection, names, listErr); missing != nil {
			return build.Version, "", missing
		}
	}
	warning := ""
	indexes, err := m.client.Database(database).Collection(collection).Indexes().List(ctx)
	if err != nil {
		warning = "Could not inspect indexes; verify RequestInitiatedAt or CreatedOn is indexed."
	} else {
		defer func() {
			closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = indexes.Close(closeCtx)
		}()
		found := false
		for indexes.Next(ctx) {
			var index struct {
				Keys bson.D `bson:"key"`
			}
			if indexes.Decode(&index) != nil {
				continue
			}
			for _, key := range index.Keys {
				if key.Key == "RequestInitiatedAt" || key.Key == "CreatedOn" {
					found = true
				}
			}
		}
		if indexes.Err() != nil || !found {
			warning = "No timing index was confirmed; queries may be slow. Add an index on RequestInitiatedAt (or legacy CreatedOn)."
		}
	}
	return build.Version, warning, nil
}

func (m *mongoHandle) Ping(ctx context.Context) error {
	return m.client.Ping(ctx, nil)
}

func (m *mongoHandle) ListDatabases(ctx context.Context) ([]string, error) {
	return m.client.ListDatabaseNames(ctx, bson.D{}, options.ListDatabases().SetAuthorizedDatabases(true).SetNameOnly(true))
}

// ListCollections is the names of the collections of a database the login may see.
func (m *mongoHandle) ListCollections(ctx context.Context, database string) ([]string, error) {
	return m.client.Database(database).ListCollectionNames(ctx, bson.D{}, options.ListCollections().SetAuthorizedCollections(true))
}

func (m *mongoHandle) Aggregate(ctx context.Context, database, collection string, pipeline mongo.Pipeline) (mongoCursor, error) {
	// The driver derives maxTimeMS from the context deadline. Including it in
	// the raw command as well causes a duplicate-field server error.
	command := aggregateCommand(collection, pipeline)
	cmdCtx, cancel := commandContext(ctx)
	deadline, _ := cmdCtx.Deadline()
	cursor, err := m.client.Database(database).RunCommandCursor(cmdCtx, command)
	if err != nil {
		cancel()
		return nil, err
	}
	return &budgetCursor{inner: cursor, deadline: deadline, cancel: cancel}, nil
}

// budgetCursor keeps every getMore inside the command deadline and releases the
// command context when the cursor is closed.
type budgetCursor struct {
	inner    mongoCursor
	deadline time.Time
	cancel   context.CancelFunc
}

func (c *budgetCursor) Next(ctx context.Context) bool {
	nextCtx, cancel := context.WithDeadline(ctx, c.deadline)
	defer cancel()
	return c.inner.Next(nextCtx)
}

func (c *budgetCursor) Decode(target any) error { return c.inner.Decode(target) }

func (c *budgetCursor) Err() error { return c.inner.Err() }

func (c *budgetCursor) Close(ctx context.Context) error {
	defer c.cancel()
	return c.inner.Close(ctx)
}

func aggregateCommand(collection string, pipeline mongo.Pipeline) bson.D {
	return bson.D{
		{Key: "aggregate", Value: collection},
		{Key: "pipeline", Value: pipeline},
		{Key: "cursor", Value: bson.D{{Key: "batchSize", Value: int32(100)}}},
		{Key: "allowDiskUse", Value: false},
	}
}

func (m *mongoHandle) Close(ctx context.Context) error { return m.client.Disconnect(ctx) }

func supportedMongoVersion(version string) bool {
	parts := strings.SplitN(version, ".", 3)
	if len(parts) < 2 {
		return false
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return false
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	return major > 4 || (major == 4 && minor >= 4)
}
