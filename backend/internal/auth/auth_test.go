package auth

import "testing"

func TestPasswordHashing(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "correct horse battery" {
		t.Fatal("password stored in plain text")
	}
	if !CheckPassword(hash, "correct horse battery") {
		t.Error("correct password rejected")
	}
	if CheckPassword(hash, "wrong password") {
		t.Error("wrong password accepted")
	}
}

func TestTokenRoundTrip(t *testing.T) {
	token, err := IssueToken("test-secret", "user-123", "a@b.com", "Ishwar")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParseToken("test-secret", token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != "user-123" || claims.Email != "a@b.com" {
		t.Errorf("unexpected claims: %+v", claims)
	}
	if _, err := ParseToken("other-secret", token); err == nil {
		t.Error("token verified with the wrong secret")
	}
	if _, err := ParseToken("test-secret", token+"tampered"); err == nil {
		t.Error("tampered token verified")
	}
}

func TestNewSlug(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		slug, err := NewSlug(8)
		if err != nil {
			t.Fatal(err)
		}
		if len(slug) != 8 {
			t.Fatalf("slug %q has wrong length", slug)
		}
		for _, ch := range slug {
			ok := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
			if !ok {
				t.Fatalf("slug %q contains non-alphanumeric %q", slug, ch)
			}
		}
		if seen[slug] {
			t.Fatalf("duplicate slug %q in 200 draws", slug)
		}
		seen[slug] = true
	}
}
