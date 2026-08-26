package store

import (
	"context"
	"fmt"
	"strings"
)

// Opportunity is the Salesforce deal an engagement supports. Elastic-internal:
// the customer never sees their own deal record through this tool.
type Opportunity struct {
	ID   string
	Name string
}

// POCOpportunity returns the linked opportunity, if any. canWrite is the
// staff gate here, as on ListMembers: this is an administrative surface.
func (s *Store) POCOpportunity(ctx context.Context, u User, pocID string) (Opportunity, error) {
	if err := s.canWrite(ctx, u, pocID); err != nil {
		return Opportunity{}, err
	}
	var o Opportunity
	err := s.db.QueryRowContext(ctx,
		`SELECT sfdc_opportunity_id, sfdc_opportunity_name FROM pocs WHERE id = $1`,
		pocID).Scan(&o.ID, &o.Name)
	if err != nil {
		return Opportunity{}, fmt.Errorf("get opportunity: %w", err)
	}
	return o, nil
}

// SetPOCOpportunity links (or, with an empty id, unlinks) the opportunity.
// canWrite, not canEdit: like membership, linking the deal record is
// administrative and legitimately happens after an engagement closes.
func (s *Store) SetPOCOpportunity(ctx context.Context, u User, pocID string, o Opportunity) error {
	if err := s.canAdminister(ctx, u, pocID); err != nil {
		return err
	}
	o.ID, o.Name = strings.TrimSpace(o.ID), strings.TrimSpace(o.Name)
	if o.ID == "" {
		o.Name = ""
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE pocs SET sfdc_opportunity_id = $2, sfdc_opportunity_name = $3, updated_at = now()
		  WHERE id = $1`, pocID, o.ID, o.Name)
	if err != nil {
		return fmt.Errorf("set opportunity: %w", err)
	}
	return nil
}
