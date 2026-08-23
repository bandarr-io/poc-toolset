package auth_test

import (
	"strings"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/auth"
)

func TestHashAndVerify(t *testing.T) {
	const pw = "correct-horse-battery-staple"
	hash, err := auth.HashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	if err := auth.VerifyPassword(pw, hash); err != nil {
		t.Fatalf("correct password rejected: %v", err)
	}
	if err := auth.VerifyPassword("wrong", hash); err == nil {
		t.Fatal("wrong password accepted")
	}
}

func TestHashesAreSalted(t *testing.T) {
	a, _ := auth.HashPassword("same-password")
	b, _ := auth.HashPassword("same-password")
	if a == b {
		t.Fatal("identical passwords produced identical hashes; salt is not being applied")
	}
}

func TestMalformedHashIsRejected(t *testing.T) {
	for _, bad := range []string{"", "not-a-hash", "$argon2id$v=19$bad$x$y", "$bcrypt$v=19$m=1,t=1,p=1$a$b"} {
		if err := auth.VerifyPassword("x", bad); err == nil {
			t.Fatalf("malformed hash accepted: %q", bad)
		}
	}
}

func TestSessionTokensAreUniqueAndHashed(t *testing.T) {
	t1, h1, err := auth.NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	t2, _, _ := auth.NewSessionToken()
	if t1 == t2 {
		t.Fatal("session tokens are not unique")
	}
	if string(h1) == t1 {
		t.Fatal("stored hash equals the raw token")
	}
	if got := auth.HashSessionToken(t1); string(got) != string(h1) {
		t.Fatal("hashing is not deterministic")
	}
}
