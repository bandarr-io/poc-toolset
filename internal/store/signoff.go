package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/richtext"
)

// Signoff is a customer's formal acceptance of one archived report -- the
// engagement-level act the per-requirement confirmations build toward.
type Signoff struct {
	ID             string    `json:"id"`
	ReportID       string    `json:"report_id"`
	SignerName     string    `json:"signer_name"`
	SignerEmail    string    `json:"signer_email"`
	TypedSignature string    `json:"typed_signature"`
	Note           string    `json:"note"`
	CreatedAt      time.Time `json:"created_at"`
}

// SignReport records a customer's acceptance of an archived report. Customers
// only: Elastic cannot sign on the customer's behalf, that is the whole point.
// Deliberately legal on a closed engagement -- accepting the record is exactly
// what follows a close. Insert-only: there is no unsign.
func (s *Store) SignReport(ctx context.Context, u User, pocID, reportID, typedSignature, note string) (Signoff, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return Signoff{}, err
	}
	if u.Role != RoleCustomer {
		return Signoff{}, ErrNotAllowed
	}
	if role, err := s.membershipRole(ctx, u.ID, pocID); err != nil {
		return Signoff{}, err
	} else if !role.CanSign() {
		return Signoff{}, ErrNotAllowed
	}
	typedSignature = strings.TrimSpace(typedSignature)
	if typedSignature == "" {
		return Signoff{}, fmt.Errorf("type your name to sign")
	}
	name := u.DisplayName
	if name == "" {
		name = u.Email
	}
	var so Signoff
	// The report must belong to this engagement; a report id from another
	// POC inserts nothing and reads as not found.
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO poc_signoffs (poc_id, report_id, signed_by, signer_name, signer_email, typed_signature, note)
		SELECT r.poc_id, r.id, $3, $4, $5, $6, $7
		  FROM reports r WHERE r.id = $2 AND r.poc_id = $1
		RETURNING id, report_id, signer_name, signer_email, typed_signature, note, created_at`,
		pocID, reportID, u.ID, name, u.Email, typedSignature, richtext.Sanitize(note)).
		Scan(&so.ID, &so.ReportID, &so.SignerName, &so.SignerEmail, &so.TypedSignature, &so.Note, &so.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Signoff{}, ErrNotFound
	}
	if err != nil {
		return Signoff{}, fmt.Errorf("sign report: %w", err)
	}
	return so, nil
}

// ListSignoffs returns the engagement's sign-offs, oldest first. Visible to
// everyone on the engagement: acceptance is a shared fact, like comments.
func (s *Store) ListSignoffs(ctx context.Context, u User, pocID string) ([]Signoff, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, report_id, signer_name, signer_email, typed_signature, note, created_at
		  FROM poc_signoffs WHERE poc_id = $1 ORDER BY created_at`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list signoffs: %w", err)
	}
	defer rows.Close()
	out := []Signoff{}
	for rows.Next() {
		var so Signoff
		if err := rows.Scan(&so.ID, &so.ReportID, &so.SignerName, &so.SignerEmail, &so.TypedSignature, &so.Note, &so.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, so)
	}
	return out, rows.Err()
}
