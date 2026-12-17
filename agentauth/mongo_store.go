package agentauth

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"nfl-app-go/database"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// MongoStore keeps registered agent hosts in oauth_clients and club members'
// agent connections in agent_connections.
type MongoStore struct {
	clients     *mongo.Collection
	connections *mongo.Collection
}

// NewMongoStore opens the store and makes sure token lookups are indexed.
func NewMongoStore(ctx context.Context, db *database.MongoDB) (*MongoStore, error) {
	s := &MongoStore{
		clients:     db.GetCollection("oauth_clients"),
		connections: db.GetCollection("agent_connections"),
	}
	_, err := s.connections.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "access_token_hash", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			// Sparse, because connections made before refresh tokens have none.
			Keys:    bson.D{{Key: "refresh_token_hash", Value: 1}},
			Options: options.Index().SetUnique(true).SetSparse(true),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("index agent_connections: %w", err)
	}
	return s, nil
}

func (s *MongoStore) CreateClient(ctx context.Context, c Client) error {
	_, err := s.clients.InsertOne(ctx, c)
	return err
}

func (s *MongoStore) FindClient(ctx context.Context, id string) (*Client, error) {
	var c Client
	err := s.clients.FindOne(ctx, bson.M{"_id": id}).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *MongoStore) CreateConnection(ctx context.Context, c Connection) error {
	_, err := s.connections.InsertOne(ctx, c)
	return err
}

func (s *MongoStore) FindConnectionByAccessToken(ctx context.Context, accessTokenHash string) (*Connection, error) {
	return s.findConnection(ctx, bson.M{"access_token_hash": accessTokenHash})
}

func (s *MongoStore) FindConnectionByRefreshToken(ctx context.Context, refreshTokenHash string) (*Connection, error) {
	return s.findConnection(ctx, bson.M{"refresh_token_hash": refreshTokenHash})
}

func (s *MongoStore) findConnection(ctx context.Context, filter bson.M) (*Connection, error) {
	var c Connection
	err := s.connections.FindOne(ctx, filter).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *MongoStore) RotateTokens(ctx context.Context, id, oldRefreshTokenHash string, t Tokens) (bool, error) {
	res, err := s.connections.UpdateOne(ctx,
		bson.M{"_id": id, "refresh_token_hash": oldRefreshTokenHash, "revoked": false},
		bson.M{"$set": t})
	if err != nil {
		return false, err
	}
	return res.MatchedCount == 1, nil
}

func (s *MongoStore) ListMemberConnections(ctx context.Context, memberID int) ([]Connection, error) {
	cur, err := s.connections.Find(ctx, bson.M{"member_id": memberID, "revoked": false})
	if err != nil {
		return nil, err
	}
	var out []Connection
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *MongoStore) RevokeConnection(ctx context.Context, id string) error {
	_, err := s.connections.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"revoked": true}})
	return err
}

func (s *MongoStore) RevokeMemberConnection(ctx context.Context, memberID int, id string) (bool, error) {
	res, err := s.connections.UpdateOne(ctx,
		bson.M{"_id": id, "member_id": memberID},
		bson.M{"$set": bson.M{"revoked": true}})
	if err != nil {
		return false, err
	}
	return res.MatchedCount == 1, nil
}

func (s *MongoStore) MarkConnectionUsed(ctx context.Context, id string, at time.Time) error {
	_, err := s.connections.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"last_used_at": at}})
	return err
}

// PruneUnusedClients deletes agent hosts that registered more than
// unusedClientTTL before now and never got a connection. /register is open to
// anyone, so this keeps abandoned and junk registrations from piling up. A
// host with any connection, revoked or not, stays, since the connection names
// it. It reports how many it deleted.
func (s *MongoStore) PruneUnusedClients(ctx context.Context, now time.Time) (int64, error) {
	connected, err := s.connections.Distinct(ctx, "client_id", bson.M{})
	if err != nil {
		return 0, err
	}
	res, err := s.clients.DeleteMany(ctx, bson.M{
		"created_at": bson.M{"$lt": now.Add(-unusedClientTTL)},
		"_id":        bson.M{"$nin": connected},
	})
	if err != nil {
		return 0, err
	}
	return res.DeletedCount, nil
}

// PruneUnusedClientsEvery runs PruneUnusedClients now and then at every
// interval until ctx ends.
func (s *MongoStore) PruneUnusedClientsEvery(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		switch deleted, err := s.PruneUnusedClients(ctx, time.Now()); {
		case err != nil:
			log.Printf("agentauth: delete agent hosts that never connected: %v", err)
		case deleted > 0:
			log.Printf("agentauth: deleted %d agent hosts that never connected", deleted)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
