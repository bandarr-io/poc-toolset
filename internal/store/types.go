// Package store is the only path to the database. Every read of engagement data
// goes through a function that takes the acting user, so a query cannot be written
// without deciding what the caller is allowed to see.
package store

import (
	"database/sql"
	"errors"
	"time"
)

type Role string

const (
	RoleAdmin    Role = "elastic_admin"
	RoleOperator Role = "elastic_operator"
	RoleCustomer Role = "customer_user"
)

func (r Role) Valid() bool {
	switch r {
	case RoleAdmin, RoleOperator, RoleCustomer:
		return true
	}
	return false
}

// IsElastic reports whether the role belongs to Elastic staff rather than a customer.
func (r Role) IsElastic() bool { return r == RoleAdmin || r == RoleOperator }

var (
	ErrNotFound      = errors.New("not found")
	ErrNotAllowed    = errors.New("not allowed")
	ErrEmailTaken    = errors.New("an account with that email already exists")
	ErrNotInvited    = errors.New("that email is not on the allowlist")
	ErrInviteUsed    = errors.New("that invitation has already been used")
	ErrInviteExpired = errors.New("that invitation has expired")
)

type User struct {
	ID          string
	Email       string
	DisplayName string
	Role        Role
	Status      string
	LastLoginAt sql.NullTime
	CreatedAt   time.Time
}

func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

type POC struct {
	ID                string
	CustomerName      string
	Slug              string
	Status            string
	UniversalPassFail string
	StartedOn         sql.NullTime
	ClosedOn          sql.NullTime
	CreatedAt         time.Time
}

type Invite struct {
	ID        string
	Email     string
	Role      Role
	POCID     sql.NullString
	ExpiresAt sql.NullTime
}

// AuditEntry is what gets written to the permanent record.
type AuditEntry struct {
	ActorID    string
	ActorEmail string
	POCID      string
	Action     string
	EntityType string
	EntityID   string
	Detail     map[string]any
	IP         string
}
