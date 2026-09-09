package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/blob"
)

type Evidence struct {
	ID             string
	POCID          string
	RequirementID  sql.NullString
	MeetingID      sql.NullString
	QuestionID     sql.NullString
	Filename       string
	ContentType    string
	Bytes          int64
	ObjectKey      string
	SHA256         string
	UploadedByName string
	CreatedAt      time.Time
}

type EvidenceInput struct {
	Filename      string
	ContentType   string
	Size          int64
	RequirementID string
	MeetingID     string
	QuestionID    string
}

const evidenceColumns = `id, poc_id, requirement_id, meeting_id, question_id, filename,
       content_type, bytes, object_key, sha256, uploaded_by_name, created_at`

func scanEvidence(sc interface{ Scan(...any) error }) (Evidence, error) {
	var e Evidence
	err := sc.Scan(&e.ID, &e.POCID, &e.RequirementID, &e.MeetingID, &e.QuestionID, &e.Filename,
		&e.ContentType, &e.Bytes, &e.ObjectKey, &e.SHA256, &e.UploadedByName, &e.CreatedAt)
	return e, err
}

// CreateEvidence stores the metadata row and streams the bytes to object
// storage. Elastic staff only: customers view, never upload. If the blob write
// fails the row is removed, so the table never points at nothing.
func (s *Store) CreateEvidence(ctx context.Context, u User, bs blob.Store, pocID string, in EvidenceInput, r io.Reader) (Evidence, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Evidence{}, err
	}
	if strings.TrimSpace(in.Filename) == "" {
		return Evidence{}, fmt.Errorf("a filename is required")
	}
	parents := 0
	for _, id := range []string{in.RequirementID, in.MeetingID, in.QuestionID} {
		if id != "" {
			parents++
		}
	}
	if parents > 1 {
		return Evidence{}, fmt.Errorf("attach to a requirement, a meeting, or a question -- not several")
	}
	name := u.DisplayName
	if name == "" {
		name = u.Email
	}
	var reqID, demoID, questionID any
	if in.RequirementID != "" {
		reqID = in.RequirementID
	}
	if in.MeetingID != "" {
		demoID = in.MeetingID
	}
	if in.QuestionID != "" {
		questionID = in.QuestionID
	}

	// The object key is generated here rather than in SQL: reusing $1 as both a
	// uuid column and a text concatenation confuses parameter type deduction.
	keyRand := make([]byte, 16)
	if _, err := rand.Read(keyRand); err != nil {
		return Evidence{}, fmt.Errorf("generate object key: %w", err)
	}
	objectKey := pocID + "/" + hex.EncodeToString(keyRand)

	var e Evidence
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO evidence (poc_id, requirement_id, meeting_id, question_id, filename,
		                      content_type, bytes, object_key, uploaded_by, uploaded_by_name)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING `+evidenceColumns,
		pocID, reqID, demoID, questionID, strings.TrimSpace(in.Filename),
		in.ContentType, in.Size, objectKey, u.ID, name).Scan(
		&e.ID, &e.POCID, &e.RequirementID, &e.MeetingID, &e.QuestionID, &e.Filename,
		&e.ContentType, &e.Bytes, &e.ObjectKey, &e.SHA256, &e.UploadedByName, &e.CreatedAt)
	if err != nil {
		return Evidence{}, fmt.Errorf("create evidence: %w", err)
	}

	hasher := sha256.New()
	if err := bs.Put(ctx, e.ObjectKey, io.TeeReader(r, hasher), in.Size, in.ContentType); err != nil {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM evidence WHERE id = $1`, e.ID)
		return Evidence{}, fmt.Errorf("store evidence bytes: %w", err)
	}
	e.SHA256 = hex.EncodeToString(hasher.Sum(nil))
	_, _ = s.db.ExecContext(ctx, `UPDATE evidence SET sha256 = $2 WHERE id = $1`, e.ID, e.SHA256)
	return e, nil
}

// ListEvidence returns metadata for an engagement, optionally narrowed to one
// requirement or demo. Everyone on the engagement may look.
func (s *Store) ListEvidence(ctx context.Context, u User, pocID, requirementID, demoID, questionID string) ([]Evidence, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	q := `SELECT ` + evidenceColumns + ` FROM evidence WHERE poc_id = $1`
	args := []any{pocID}
	if requirementID != "" {
		args = append(args, requirementID)
		q += fmt.Sprintf(" AND requirement_id = $%d", len(args))
	}
	if demoID != "" {
		args = append(args, demoID)
		q += fmt.Sprintf(" AND meeting_id = $%d", len(args))
	}
	if questionID != "" {
		args = append(args, questionID)
		q += fmt.Sprintf(" AND question_id = $%d", len(args))
	}
	q += ` ORDER BY created_at DESC`

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list evidence: %w", err)
	}
	defer rows.Close()

	out := []Evidence{}
	for rows.Next() {
		e, err := scanEvidence(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// OpenEvidence returns the metadata and a reader over the bytes.
func (s *Store) OpenEvidence(ctx context.Context, u User, bs blob.Store, pocID, evidenceID string) (Evidence, io.ReadCloser, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return Evidence{}, nil, err
	}
	e, err := scanEvidence(s.db.QueryRowContext(ctx,
		`SELECT `+evidenceColumns+` FROM evidence WHERE poc_id = $1 AND id = $2`, pocID, evidenceID))
	if err == sql.ErrNoRows {
		return Evidence{}, nil, ErrNotFound
	}
	if err != nil {
		return Evidence{}, nil, fmt.Errorf("load evidence: %w", err)
	}
	rc, err := bs.Get(ctx, e.ObjectKey)
	if err != nil {
		return Evidence{}, nil, fmt.Errorf("open evidence bytes: %w", err)
	}
	return e, rc, nil
}

// DeleteEvidence removes the row and, best-effort, the object.
func (s *Store) DeleteEvidence(ctx context.Context, u User, bs blob.Store, pocID, evidenceID string) error {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return err
	}
	var key string
	err := s.db.QueryRowContext(ctx,
		`DELETE FROM evidence WHERE poc_id = $1 AND id = $2 RETURNING object_key`,
		pocID, evidenceID).Scan(&key)
	if err == sql.ErrNoRows {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("delete evidence: %w", err)
	}
	_ = bs.Delete(ctx, key)
	return nil
}
