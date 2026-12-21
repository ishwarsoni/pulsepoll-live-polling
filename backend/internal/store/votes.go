package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"

	"pulsepoll/backend/internal/models"
)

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
