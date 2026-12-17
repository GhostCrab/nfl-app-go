package agentauth

import (
	"context"
	"errors"
	"fmt"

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

// NewMongoStore opens the store and makes sure access-token lookups are indexed.
func NewMongoStore(ctx context.Context, db *database.MongoDB) (*MongoStore, error) {
	s := &MongoStore{
		clients:     db.GetCollection("oauth_clients"),
		connections: db.GetCollection("agent_connections"),
	}
	_, err := s.connections.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "access_token_hash", Value: 1}},
		Options: options.Index().SetUnique(true),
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
	var c Connection
	err := s.connections.FindOne(ctx, bson.M{"access_token_hash": accessTokenHash}).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}
