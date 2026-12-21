// Package validate holds all server-side input checks. The frontend also
// validates for a good user experience, but the backend never trusts it:
// every rule here runs again on the server before anything is stored.
package validate

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Limits, kept in one place so they are easy to explain and change.
const (
	MinNameLen, MaxNameLen         = 2, 60
	MinPasswordLen, MaxPasswordLen = 8, 72 // 72 bytes is bcrypt's input limit
	MinQuestionLen, MaxQuestionLen = 5, 200
	MaxDescriptionLen              = 500
	MinOptions, MaxOptions         = 2, 6
	MaxOptionLen                   = 80
)

var voterIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

func Name(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < MinNameLen || n > MaxNameLen {
		return "", errors.New("name must be between 2 and 60 characters")
	}
	return name, nil
}

// Email normalises (trim + lowercase) and checks the address parses.
func Email(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email, ".") {
		return "", errors.New("a valid email address is required")
	}
	return email, nil
}

func Password(password string) error {
	if len(password) < MinPasswordLen {
		return errors.New("password must be at least 8 characters")
	}
	if len(password) > MaxPasswordLen {
		return errors.New("password must be at most 72 characters")
	}
	return nil
}

// PollInput is the cleaned-up result of validating a create-poll request.
type PollInput struct {
	Question    string
	Description string
	Options     []string
}

func Poll(question, description string, options []string) (PollInput, error) {
	question = strings.TrimSpace(question)
	if n := utf8.RuneCountInString(question); n < MinQuestionLen || n > MaxQuestionLen {
		return PollInput{}, errors.New("question must be between 5 and 200 characters")
	}
	description = strings.TrimSpace(description)
	if utf8.RuneCountInString(description) > MaxDescriptionLen {
		return PollInput{}, errors.New("description must be at most 500 characters")
	}
	if len(options) < MinOptions || len(options) > MaxOptions {
		return PollInput{}, errors.New("a poll needs between 2 and 6 options")
	}
	cleaned := make([]string, 0, len(options))
	seen := make(map[string]bool, len(options))
	for _, opt := range options {
		opt = strings.TrimSpace(opt)
		if opt == "" {
			return PollInput{}, errors.New("options cannot be empty")
		}
		if utf8.RuneCountInString(opt) > MaxOptionLen {
			return PollInput{}, errors.New("each option must be at most 80 characters")
		}
		key := strings.ToLower(opt)
		if seen[key] {
			return PollInput{}, errors.New("options must be different from each other")
		}
		seen[key] = true
		cleaned = append(cleaned, opt)
	}
	return PollInput{Question: question, Description: description, Options: cleaned}, nil
}

// VoterID checks the anonymous id the browser generates and keeps in
// localStorage. It only needs to be stable per browser, not secret.
func VoterID(id string) error {
	if !voterIDPattern.MatchString(id) {
		return errors.New("a valid voter id is required")
	}
	return nil
}
