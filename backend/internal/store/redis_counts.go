package store

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"

	"pulsepoll/backend/internal/models"
)

func countsKey(slug string) string  { return "poll:" + slug + ":counts" }
func channelKey(slug string) string { return "poll:" + slug + ":events" }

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
