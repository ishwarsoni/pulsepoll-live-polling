// Package store is the only place that talks to MongoDB and Redis.
//
// Division of labour (the heart of this project):
//   - MongoDB is the source of truth: users, polls and every individual
//     vote are stored durably, with unique indexes that enforce the rules.
//   - Redis holds the live vote counts in a hash per poll, so reading
//     results is one fast HGETALL instead of counting votes in MongoDB,
//     and its pub/sub pushes every new result to all watching browsers
//     (via Server-Sent Events) the moment a vote lands.
//
// If Redis is ever wiped, counts are rebuilt from the votes collection in
// MongoDB, so no vote is ever lost.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrNotFound       = errors.New("not found")
	ErrEmailTaken     = errors.New("email already registered")
	ErrAlreadyVoted   = errors.New("already voted")
	ErrPollClosed     = errors.New("poll is closed")
	ErrOptionNotFound = errors.New("option does not belong to this poll")
)

type Store struct {
	users *mongo.Collection
	polls *mongo.Collection
	votes *mongo.Collection
	redis *redis.Client
	mongo *mongo.Client
}

func Connect(ctx context.Context, mongoURI, mongoDB, redisURL string) (*Store, error) {
	mongoClient, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURI))
	if err != nil {
		return nil, fmt.Errorf("connect mongo: %w", err)
	}
	if err := mongoClient.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("ping mongo: %w", err)
	}

	redisOpts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	redisClient := redis.NewClient(redisOpts)
	if err := redisClient.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	db := mongoClient.Database(mongoDB)
	s := &Store{
		users: db.Collection("users"),
		polls: db.Collection("polls"),
		votes: db.Collection("votes"),
		redis: redisClient,
		mongo: mongoClient,
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Close(ctx context.Context) {
	_ = s.redis.Close()
	_ = s.mongo.Disconnect(ctx)
}

// ensureIndexes creates the unique indexes that enforce our rules in the
// database itself, not just in application code.
func (s *Store) ensureIndexes(ctx context.Context) error {
	indexes := []struct {
		coll *mongo.Collection
		keys bson.D
	}{
		{s.users, bson.D{{Key: "email", Value: 1}}},                                  // one account per email
		{s.polls, bson.D{{Key: "slug", Value: 1}}},                                   // share links are unique
		{s.polls, bson.D{{Key: "ownerId", Value: 1}, {Key: "createdAt", Value: -1}}}, // dashboard listing
		{s.votes, bson.D{{Key: "pollId", Value: 1}, {Key: "voterId", Value: 1}}},     // one vote per voter per poll
	}
	for _, ix := range indexes {
		unique := ix.coll != s.polls || len(ix.keys) == 1
		_, err := ix.coll.Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys:    ix.keys,
			Options: options.Index().SetUnique(unique),
		})
		if err != nil {
			return fmt.Errorf("create index: %w", err)
		}
	}
	return nil
}

// Health reports whether each dependency answers a ping.
func (s *Store) Health(ctx context.Context) (mongoOK, redisOK bool) {
	mongoOK = s.mongo.Ping(ctx, nil) == nil
	redisOK = s.redis.Ping(ctx).Err() == nil
	return mongoOK, redisOK
}
