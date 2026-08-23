package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/auth"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

func TestUserManagement(t *testing.T) {
	s, ctx, admin, op, cust, _ := setupPOC(t)

	t.Run("only admins list users", func(t *testing.T) {
		if _, err := s.ListUsers(ctx, op); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("operator listed users: %v", err)
		}
		users, err := s.ListUsers(ctx, admin)
		if err != nil || len(users) != 3 {
			t.Fatalf("admin list: %v, n=%d", err, len(users))
		}
	})

	t.Run("disabling ends sessions and blocks login lookup", func(t *testing.T) {
		_, hash, _ := auth.NewSessionToken()
		if err := s.CreateSession(ctx, cust.ID, hash, time.Now().Add(time.Hour), "", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetUserStatus(ctx, admin, cust.ID, "disabled"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.UserBySession(ctx, hash); !errors.Is(err, store.ErrNotFound) {
			t.Fatal("a disabled user's session survived")
		}
		if _, err := s.SetUserStatus(ctx, admin, cust.ID, "active"); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("an admin cannot disable themselves", func(t *testing.T) {
		if _, err := s.SetUserStatus(ctx, admin, admin.ID, "disabled"); err == nil {
			t.Fatal("admin disabled their own account")
		}
	})
}

func TestInviteManagement(t *testing.T) {
	s, ctx, admin, op, _, poc := setupPOC(t)

	if _, err := s.Invite(ctx, admin, "pending@leidos.com", store.RoleCustomer, poc.ID, time.Time{}); err != nil {
		t.Fatal(err)
	}

	invites, err := s.ListOpenInvites(ctx, admin)
	if err != nil || len(invites) == 0 {
		t.Fatalf("list invites: %v n=%d", err, len(invites))
	}
	var target string
	for _, inv := range invites {
		if inv.Email == "pending@leidos.com" {
			target = inv.ID
		}
	}

	t.Run("operators cannot see or revoke", func(t *testing.T) {
		if _, err := s.ListOpenInvites(ctx, op); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatal("operator listed invites")
		}
		if err := s.RevokeInvite(ctx, op, target); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatal("operator revoked an invite")
		}
	})

	t.Run("revoked invites cannot register", func(t *testing.T) {
		if err := s.RevokeInvite(ctx, admin, target); err != nil {
			t.Fatal(err)
		}
		hash, _ := auth.HashPassword("correct-horse-battery-staple")
		if _, err := s.Register(ctx, "pending@leidos.com", "P", hash); !errors.Is(err, store.ErrNotInvited) {
			t.Fatalf("revoked invite still registered: %v", err)
		}
	})
}

func TestPasswordReset(t *testing.T) {
	s, ctx, admin, op, _, _ := setupPOC(t)

	mint := func() (string, []byte) {
		tok, hash, err := auth.NewSessionToken()
		if err != nil {
			t.Fatal(err)
		}
		return tok, hash
	}

	t.Run("full flow: mint, consume, old sessions die", func(t *testing.T) {
		_, sess, _ := auth.NewSessionToken()
		if err := s.CreateSession(ctx, op.ID, sess, time.Now().Add(time.Hour), "", ""); err != nil {
			t.Fatal(err)
		}
		_, hash := mint()
		if err := s.CreatePasswordReset(ctx, admin, op.ID, hash, time.Hour); err != nil {
			t.Fatal(err)
		}
		newPw, _ := auth.HashPassword("a-brand-new-passphrase")
		usr, err := s.ConsumePasswordReset(ctx, hash, newPw)
		if err != nil || usr.ID != op.ID {
			t.Fatalf("consume: %v", err)
		}
		if _, err := s.UserBySession(ctx, sess); !errors.Is(err, store.ErrNotFound) {
			t.Fatal("old session survived a password reset")
		}
		_, storedHash, _ := s.GetUserByEmail(ctx, op.Email)
		if auth.VerifyPassword("a-brand-new-passphrase", storedHash) != nil {
			t.Fatal("new password does not verify")
		}
	})

	t.Run("a reset is single use", func(t *testing.T) {
		_, hash := mint()
		if err := s.CreatePasswordReset(ctx, admin, op.ID, hash, time.Hour); err != nil {
			t.Fatal(err)
		}
		pw, _ := auth.HashPassword("another-long-passphrase")
		if _, err := s.ConsumePasswordReset(ctx, hash, pw); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ConsumePasswordReset(ctx, hash, pw); !errors.Is(err, store.ErrResetInvalid) {
			t.Fatal("a reset token worked twice")
		}
	})

	t.Run("expired resets are refused", func(t *testing.T) {
		_, hash := mint()
		if err := s.CreatePasswordReset(ctx, admin, op.ID, hash, -time.Minute); err != nil {
			t.Fatal(err)
		}
		pw, _ := auth.HashPassword("yet-another-passphrase")
		if _, err := s.ConsumePasswordReset(ctx, hash, pw); !errors.Is(err, store.ErrResetInvalid) {
			t.Fatal("an expired reset worked")
		}
	})

	t.Run("a new reset invalidates the outstanding one", func(t *testing.T) {
		_, h1 := mint()
		_, h2 := mint()
		if err := s.CreatePasswordReset(ctx, admin, op.ID, h1, time.Hour); err != nil {
			t.Fatal(err)
		}
		if err := s.CreatePasswordReset(ctx, admin, op.ID, h2, time.Hour); err != nil {
			t.Fatal(err)
		}
		pw, _ := auth.HashPassword("the-final-passphrase-here")
		if _, err := s.ConsumePasswordReset(ctx, h1, pw); !errors.Is(err, store.ErrResetInvalid) {
			t.Fatal("a superseded reset still worked")
		}
		if _, err := s.ConsumePasswordReset(ctx, h2, pw); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("only admins mint resets", func(t *testing.T) {
		_, hash := mint()
		if err := s.CreatePasswordReset(ctx, op, admin.ID, hash, time.Hour); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatal("operator minted a reset")
		}
	})
}
