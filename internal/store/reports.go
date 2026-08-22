package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"
)

// ReportMeta describes an archived report without its bytes.
type ReportMeta struct {
	ID              string
	POCID           string
	GeneratedByName string
	Verdict         string
	SHA256          string
	Bytes           int
	CreatedAt       time.Time
}

// SaveReport archives a generated PDF. Elastic staff only -- archiving is the
// formal "this is what we handed over" act.
func (s *Store) SaveReport(ctx context.Context, u User, pocID, verdict string, pdf []byte) (ReportMeta, error) {
	if err := s.canWrite(ctx, u, pocID); err != nil {
		return ReportMeta{}, err
	}
	name := u.DisplayName
	if name == "" {
		name = u.Email
	}
	sum := sha256.Sum256(pdf)
	var m ReportMeta
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO reports (poc_id, generated_by, generated_by_name, verdict, sha256, bytes, pdf)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id, poc_id, generated_by_name, verdict, sha256, bytes, created_at`,
		pocID, u.ID, name, verdict, hex.EncodeToString(sum[:]), len(pdf), pdf).
		Scan(&m.ID, &m.POCID, &m.GeneratedByName, &m.Verdict, &m.SHA256, &m.Bytes, &m.CreatedAt)
	if err != nil {
		return ReportMeta{}, fmt.Errorf("save report: %w", err)
	}
	return m, nil
}

// ListReports returns the archive for an engagement, newest first. Everyone on
// the engagement can see what was handed over.
func (s *Store) ListReports(ctx context.Context, u User, pocID string) ([]ReportMeta, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, poc_id, generated_by_name, verdict, sha256, bytes, created_at
		   FROM reports WHERE poc_id = $1 ORDER BY created_at DESC`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list reports: %w", err)
	}
	defer rows.Close()

	out := []ReportMeta{}
	for rows.Next() {
		var m ReportMeta
		if err := rows.Scan(&m.ID, &m.POCID, &m.GeneratedByName, &m.Verdict, &m.SHA256, &m.Bytes, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ReportPDF returns an archived report's bytes.
func (s *Store) ReportPDF(ctx context.Context, u User, pocID, reportID string) (ReportMeta, []byte, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return ReportMeta{}, nil, err
	}
	var m ReportMeta
	var pdf []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT id, poc_id, generated_by_name, verdict, sha256, bytes, created_at, pdf
		   FROM reports WHERE poc_id = $1 AND id = $2`, pocID, reportID).
		Scan(&m.ID, &m.POCID, &m.GeneratedByName, &m.Verdict, &m.SHA256, &m.Bytes, &m.CreatedAt, &pdf)
	if err == sql.ErrNoRows {
		return ReportMeta{}, nil, ErrNotFound
	}
	if err != nil {
		return ReportMeta{}, nil, fmt.Errorf("load report: %w", err)
	}
	return m, pdf, nil
}
