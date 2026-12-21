package validate

import "testing"

func TestEmail(t *testing.T) {
	valid := map[string]string{
		"  Ishwar@Example.COM ": "ishwar@example.com",
		"a.b@sub.domain.in":     "a.b@sub.domain.in",
	}
	for in, want := range valid {
		got, err := Email(in)
		if err != nil || got != want {
			t.Errorf("Email(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "not-an-email", "a@b", "a b@c.com", "@x.com"} {
		if _, err := Email(in); err == nil {
			t.Errorf("Email(%q) should fail", in)
		}
	}
}

func TestPassword(t *testing.T) {
	if err := Password("short"); err == nil {
		t.Error("short password should fail")
	}
	if err := Password("long-enough-password"); err != nil {
		t.Errorf("valid password failed: %v", err)
	}
	long := make([]byte, 73)
	for i := range long {
		long[i] = 'x'
	}
	if err := Password(string(long)); err == nil {
		t.Error("password over bcrypt's 72-byte limit should fail")
	}
}

func TestPoll(t *testing.T) {
	got, err := Poll("  Best language? ", " pick one ", []string{" Go ", "Rust"})
	if err != nil {
		t.Fatalf("valid poll failed: %v", err)
	}
	if got.Question != "Best language?" || got.Options[0] != "Go" {
		t.Errorf("poll not trimmed: %+v", got)
	}

	bad := []struct {
		name        string
		question    string
		description string
		options     []string
	}{
		{"short question", "Hi?", "", []string{"A", "B"}},
		{"one option", "Best language?", "", []string{"Go"}},
		{"seven options", "Best language?", "", []string{"1", "2", "3", "4", "5", "6", "7"}},
		{"empty option", "Best language?", "", []string{"Go", "  "}},
		{"duplicate options", "Best language?", "", []string{"Go", "go"}},
	}
	for _, tc := range bad {
		if _, err := Poll(tc.question, tc.description, tc.options); err == nil {
			t.Errorf("%s should fail", tc.name)
		}
	}
}

func TestVoterID(t *testing.T) {
	if err := VoterID("550e8400-e29b-41d4-a716-446655440000"); err != nil {
		t.Errorf("uuid voter id failed: %v", err)
	}
	for _, in := range []string{"", "short", "has spaces in it", "semi;colon123"} {
		if err := VoterID(in); err == nil {
			t.Errorf("VoterID(%q) should fail", in)
		}
	}
}
