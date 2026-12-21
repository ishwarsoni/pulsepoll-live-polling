package store

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"pulsepoll/backend/internal/models"
)

// ---- Polls ---------------------------------------------------------------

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
