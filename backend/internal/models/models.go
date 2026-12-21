// Package models defines the documents stored in MongoDB and the JSON
// shapes returned by the API.
package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// User is a registered account. PasswordHash is never sent to clients.
type User struct {
	ID           primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Name         string             `bson:"name" json:"name"`
	Email        string             `bson:"email" json:"email"`
	PasswordHash string             `bson:"passwordHash" json:"-"`
	CreatedAt    time.Time          `bson:"createdAt" json:"createdAt"`
}

// Option is one choice inside a poll. Votes is filled in from Redis when a
// poll is returned; it is not stored on the poll document itself.
type Option struct {
	ID    string `bson:"id" json:"id"`
	Text  string `bson:"text" json:"text"`
	Votes int64  `bson:"-" json:"votes"`
}

// Poll is the durable record of a poll. Vote counts live in Redis (fast
// increments + pub/sub) and can always be rebuilt from the votes collection.
type Poll struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Slug        string             `bson:"slug" json:"slug"`
	OwnerID     primitive.ObjectID `bson:"ownerId" json:"-"`
	Question    string             `bson:"question" json:"question"`
	Description string             `bson:"description,omitempty" json:"description,omitempty"`
	Options     []Option           `bson:"options" json:"options"`
	Status      string             `bson:"status" json:"status"` // "open" or "closed"
	TotalVotes  int64              `bson:"-" json:"totalVotes"`
	CreatedAt   time.Time          `bson:"createdAt" json:"createdAt"`
	ClosedAt    *time.Time         `bson:"closedAt,omitempty" json:"closedAt,omitempty"`
}

const (
	StatusOpen   = "open"
	StatusClosed = "closed"
)

// Vote is one person's choice. A unique index on (pollId, voterId) makes
// double voting impossible even if two requests race.
type Vote struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	PollID    primitive.ObjectID `bson:"pollId" json:"pollId"`
	OptionID  string             `bson:"optionId" json:"optionId"`
	VoterID   string             `bson:"voterId" json:"-"`
	CreatedAt time.Time          `bson:"createdAt" json:"createdAt"`
}
