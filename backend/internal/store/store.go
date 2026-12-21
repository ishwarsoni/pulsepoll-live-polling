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
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"pulsepoll/backend/internal/models"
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

// ---- Users ---------------------------------------------------------------

func (s *Store) CreateUser(ctx context.Context, user *models.User) error {
	user.ID = primitive.NewObjectID()
	user.CreatedAt = time.Now().UTC()
	_, err := s.users.InsertOne(ctx, user)
	if mongo.IsDuplicateKeyError(err) {
		return ErrEmailTaken
	}
	return err
}

func (s *Store) UserByEmail(ctx context.Context, email string) (*models.User, error) {
	var user models.User
	err := s.users.FindOne(ctx, bson.M{"email": email}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &user, err
}

func (s *Store) UserByID(ctx context.Context, id primitive.ObjectID) (*models.User, error) {
	var user models.User
	err := s.users.FindOne(ctx, bson.M{"_id": id}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &user, err
}

// ---- Polls ---------------------------------------------------------------

func countsKey(slug string) string  { return "poll:" + slug + ":counts" }
func channelKey(slug string) string { return "poll:" + slug + ":events" }

func (s *Store) CreatePoll(ctx context.Context, poll *models.Poll) error {
	poll.ID = primitive.NewObjectID()
	poll.Status = models.StatusOpen
	poll.CreatedAt = time.Now().UTC()
	if _, err := s.polls.InsertOne(ctx, poll); err != nil {
		return err // duplicate slug surfaces here; the handler retries
	}
	// Seed the Redis counts hash with zeroes so result reads are uniform.
	fields := make(map[string]any, len(poll.Options))
	for _, opt := range poll.Options {
		fields[opt.ID] = 0
	}
	return s.redis.HSet(ctx, countsKey(poll.Slug), fields).Err()
}

func (s *Store) PollBySlug(ctx context.Context, slug string) (*models.Poll, error) {
	var poll models.Poll
	err := s.polls.FindOne(ctx, bson.M{"slug": slug}).Decode(&poll)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := s.fillCounts(ctx, &poll); err != nil {
		return nil, err
	}
	return &poll, nil
}

func (s *Store) PollsByOwner(ctx context.Context, ownerID primitive.ObjectID) ([]models.Poll, error) {
	cursor, err := s.polls.Find(ctx, bson.M{"ownerId": ownerID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	polls := []models.Poll{}
	if err := cursor.All(ctx, &polls); err != nil {
		return nil, err
	}
	for i := range polls {
		if err := s.fillCounts(ctx, &polls[i]); err != nil {
			return nil, err
		}
	}
	return polls, nil
}

// SetPollStatus opens or closes a poll owned by ownerID and broadcasts the
// change so open poll pages update immediately.
func (s *Store) SetPollStatus(ctx context.Context, slug string, ownerID primitive.ObjectID, status string) (*models.Poll, error) {
	update := bson.M{"status": status}
	if status == models.StatusClosed {
		now := time.Now().UTC()
		update["closedAt"] = now
	} else {
		update["closedAt"] = nil
	}
	res, err := s.polls.UpdateOne(ctx,
		bson.M{"slug": slug, "ownerId": ownerID},
		bson.M{"$set": update})
	if err != nil {
		return nil, err
	}
	if res.MatchedCount == 0 {
		return nil, ErrNotFound
	}
	poll, err := s.PollBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	s.publish(ctx, poll)
	return poll, nil
}

func (s *Store) DeletePoll(ctx context.Context, slug string, ownerID primitive.ObjectID) error {
	var poll models.Poll
	err := s.polls.FindOne(ctx, bson.M{"slug": slug, "ownerId": ownerID}).Decode(&poll)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := s.votes.DeleteMany(ctx, bson.M{"pollId": poll.ID}); err != nil {
		return err
	}
	if _, err := s.polls.DeleteOne(ctx, bson.M{"_id": poll.ID}); err != nil {
		return err
	}
	// Tell watchers, then drop the cached counts.
	_ = s.redis.Publish(ctx, channelKey(slug), `{"deleted":true}`).Err()
	return s.redis.Del(ctx, countsKey(slug)).Err()
}

// ---- Voting --------------------------------------------------------------

// CastVote records a vote and returns the updated poll. Order matters:
//  1. make sure the Redis counts exist (rebuild from MongoDB if not),
//  2. insert the vote into MongoDB (the unique index rejects duplicates),
//  3. increment the count in Redis and publish the new results.
//
// Because counts are seeded before the insert, the increment in step 3 can
// never be overwritten by a rebuild, and a duplicate vote never reaches
// step 3, so counts stay exact under concurrency.
func (s *Store) CastVote(ctx context.Context, slug, optionID, voterID string) (*models.Poll, error) {
	var poll models.Poll
	err := s.polls.FindOne(ctx, bson.M{"slug": slug}).Decode(&poll)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if poll.Status != models.StatusOpen {
		return nil, ErrPollClosed
	}
	validOption := false
	for _, opt := range poll.Options {
		if opt.ID == optionID {
			validOption = true
			break
		}
	}
	if !validOption {
		return nil, ErrOptionNotFound
	}

	if err := s.ensureCounts(ctx, &poll); err != nil {
		return nil, err
	}

	vote := models.Vote{
		ID:        primitive.NewObjectID(),
		PollID:    poll.ID,
		OptionID:  optionID,
		VoterID:   voterID,
		CreatedAt: time.Now().UTC(),
	}
	if _, err := s.votes.InsertOne(ctx, vote); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, ErrAlreadyVoted
		}
		return nil, err
	}

	if err := s.redis.HIncrBy(ctx, countsKey(slug), optionID, 1).Err(); err != nil {
		// The vote is safely in MongoDB; drop the stale cache so the next
		// read rebuilds exact counts instead of serving wrong ones.
		_ = s.redis.Del(ctx, countsKey(slug)).Err()
		return nil, fmt.Errorf("update live counts: %w", err)
	}

	if err := s.fillCounts(ctx, &poll); err != nil {
		return nil, err
	}
	s.publish(ctx, &poll)
	return &poll, nil
}

// fillCounts copies vote counts from the Redis hash onto the poll,
// rebuilding the hash from MongoDB first if it is missing.
func (s *Store) fillCounts(ctx context.Context, poll *models.Poll) error {
	if err := s.ensureCounts(ctx, poll); err != nil {
		return err
	}
	raw, err := s.redis.HGetAll(ctx, countsKey(poll.Slug)).Result()
	if err != nil {
		return err
	}
	poll.TotalVotes = 0
	for i := range poll.Options {
		n, _ := strconv.ParseInt(raw[poll.Options[i].ID], 10, 64)
		poll.Options[i].Votes = n
		poll.TotalVotes += n
	}
	return nil
}

// ensureCounts guarantees the counts hash exists with a field per option.
// On a cache miss it aggregates the votes collection in MongoDB and seeds
// the hash with HSETNX, which never overwrites a count that a concurrent
// vote has already incremented.
func (s *Store) ensureCounts(ctx context.Context, poll *models.Poll) error {
	exists, err := s.redis.Exists(ctx, countsKey(poll.Slug)).Result()
	if err != nil {
		return err
	}
	if exists == 1 {
		return nil
	}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"pollId": poll.ID}}},
		{{Key: "$group", Value: bson.M{"_id": "$optionId", "count": bson.M{"$sum": 1}}}},
	}
	cursor, err := s.votes.Aggregate(ctx, pipeline)
	if err != nil {
		return err
	}
	counts := map[string]int64{}
	var rows []struct {
		OptionID string `bson:"_id"`
		Count    int64  `bson:"count"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return err
	}
	for _, row := range rows {
		counts[row.OptionID] = row.Count
	}
	pipe := s.redis.Pipeline()
	for _, opt := range poll.Options {
		pipe.HSetNX(ctx, countsKey(poll.Slug), opt.ID, counts[opt.ID])
	}
	_, err = pipe.Exec(ctx)
	return err
}

// publish sends the latest results to everyone watching this poll.
func (s *Store) publish(ctx context.Context, poll *models.Poll) {
	payload, err := json.Marshal(poll)
	if err != nil {
		return
	}
	_ = s.redis.Publish(ctx, channelKey(poll.Slug), payload).Err()
}

// Subscribe returns a Redis pub/sub subscription for a poll's live events.
// The caller must Close it when the client disconnects.
func (s *Store) Subscribe(ctx context.Context, slug string) *redis.PubSub {
	return s.redis.Subscribe(ctx, channelKey(slug))
}
