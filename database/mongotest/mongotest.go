// Package mongotest is the test harness for database-backed tests. It hands
// each test its own throwaway database on a persistent local test Mongo and
// drops it when the test finishes.
//
// The test Mongo is the local container startHint starts, on port 27019, or
// whatever the NFL_TEST_MONGO_URI environment variable names; the app's
// database settings and .env are never read. When it is unreachable or not yet
// a writable primary, database-backed tests skip with startHint. It is a persistent
// single-node replica set (so change streams work against it too), started
// once and left running; see the README's testing notes.
package mongotest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"nfl-app-go/config"
	"nfl-app-go/database"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// envURI names the test-only environment variable that overrides defaultURI.
const envURI = "NFL_TEST_MONGO_URI"

// defaultURI is the local test Mongo that startHint starts. Neither the ops
// (27017) nor the dev (27018) database listens on its port.
const defaultURI = "mongodb://localhost:27019/?directConnection=true"

// prefix starts every throwaway database's name. The harness creates and
// drops only databases carrying it.
const prefix = "nfltest_"

// startHint tells a developer how to get the skipped tests running.
const startHint = `start the test Mongo once and leave it running:
  docker run -d --name nfl-test-mongo --restart unless-stopped --hostname nfl-test-mongo -p 27019:27017 -v nfl-test-mongo-data:/data/db --health-cmd 'mongosh --quiet --eval "try { rs.status() } catch (e) { rs.initiate() }"' --health-interval 5s mongo:8.0 --replSet rs0 --bind_ip_all
tests find it at ` + defaultURI + ` (` + envURI + ` overrides that; see the README's testing notes)`

// New returns a database handle on a fresh, uniquely named throwaway database
// that is dropped when t finishes. It skips t when no test Mongo is available.
// Tests build repositories and services over it and seed their own data; the
// connection is shared, so tests must not Close the handle.
func New(t testing.TB) *database.MongoDB {
	t.Helper()
	client, err := sharedClient()
	if err != nil {
		t.Skipf("skipping database-backed test: %v\n%s", err, startHint)
	}

	name := prefix + randomSuffix(t)
	if err := checkDatabaseName(name, appDatabaseName()); err != nil {
		t.Fatalf("mongotest: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := client.Database(name).Drop(ctx); err != nil {
			t.Errorf("mongotest: drop throwaway database %s: %v", name, err)
		}
	})
	return database.NewMongoDBFromClient(client, name)
}

// checkDatabaseName is the safety rail: the harness only touches databases
// that carry the test prefix and are not the app's configured database.
func checkDatabaseName(name, appDatabase string) error {
	if !strings.HasPrefix(name, prefix) || len(name) == len(prefix) {
		return fmt.Errorf("refusing database %q: throwaway databases are named %s<suffix>", name, prefix)
	}
	if name == appDatabase {
		return fmt.Errorf("refusing database %q: it is the app's configured database", name)
	}
	return nil
}

// appDatabaseName is the database the app would use, read the way the app
// reads it (DB_NAME, else config.DefaultDatabaseName) but only to refuse it.
// .env is never loaded here, so a name set only there is caught by the prefix
// rule instead.
func appDatabaseName() string {
	if name := os.Getenv("DB_NAME"); name != "" {
		return name
	}
	return config.DefaultDatabaseName
}

func randomSuffix(t testing.TB) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("mongotest: random database suffix: %v", err)
	}
	return hex.EncodeToString(b)
}

var (
	clientOnce sync.Once
	client     *mongo.Client
	clientErr  error
)

// sharedClient connects to the test Mongo once per test binary.
func sharedClient() (*mongo.Client, error) {
	clientOnce.Do(func() { client, clientErr = dialTestMongo() })
	return client, clientErr
}

func dialTestMongo() (*mongo.Client, error) {
	uri := os.Getenv(envURI)
	if uri == "" {
		uri = defaultURI
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, err := mongo.Connect(ctx, options.Client().ApplyURI(uri).SetServerSelectionTimeout(3*time.Second))
	if err != nil {
		return nil, fmt.Errorf("test Mongo at %s: %w", uri, err)
	}
	// A fresh replica set answers pings before its health check has initiated
	// it, but cannot take writes until it is primary.
	var hello struct {
		IsWritablePrimary bool `bson:"isWritablePrimary"`
	}
	if err := c.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello); err != nil {
		_ = c.Disconnect(context.Background())
		return nil, fmt.Errorf("test Mongo at %s is unreachable: %w", uri, err)
	}
	if !hello.IsWritablePrimary {
		_ = c.Disconnect(context.Background())
		return nil, fmt.Errorf("test Mongo at %s is not a writable primary yet (its replica set initiates a few seconds after first start)", uri)
	}
	return c, nil
}
