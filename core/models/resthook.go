package models

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/nyaruka/goflow/assets"
	"github.com/vinovest/sqlx"
)

// ResthookID is our type for the database id of a resthook
type ResthookID int

// Resthook is the mailroom type for resthooks
type Resthook struct {
	ID_          ResthookID `json:"id"`
	Slug_        string     `json:"slug"`
	Subscribers_ []string   `json:"subscribers"`
}

// ID returns the ID of this resthook
func (r *Resthook) ID() ResthookID { return r.ID_ }

// Slug returns the slug for this resthook
func (r *Resthook) Slug() string { return r.Slug_ }

// Subscribers returns the subscribers for this resthook
func (r *Resthook) Subscribers() []string { return r.Subscribers_ }

// loads the resthooks for the passed in org
func loadResthooks(ctx context.Context, db *sql.DB, orgID OrgID) ([]assets.Resthook, error) {
	rows, err := db.QueryContext(ctx, sqlSelectResthooksByOrg, orgID)
	if err != nil {
		return nil, fmt.Errorf("error querying resthooks for org: %d: %w", orgID, err)
	}

	return ScanJSONRows(rows, func() assets.Resthook { return &Resthook{} })
}

const sqlSelectResthooksByOrg = `
SELECT ROW_TO_JSON(r) FROM (
      SELECT id, slug, (
          SELECT ARRAY_AGG(u.target_url) FROM (SELECT rs.target_url FROM api_resthooksubscriber rs WHERE r.id = rs.resthook_id AND rs.deleted_on IS NULL ORDER BY rs.target_url ASC) u
        ) subscribers
        FROM api_resthook r
       WHERE r.org_id = $1 AND r.deleted_on IS NULL
    ORDER BY r.slug ASC
) r;`

// UnsubscribeResthooks unsubscribles all the resthooks passed in
func UnsubscribeResthooks(ctx context.Context, tx *sqlx.Tx, unsubs []*ResthookUnsubscribe) error {
	err := BulkQuery(ctx, "unsubscribing resthooks", tx, sqlUnsubscribeResthooks, unsubs)
	if err != nil {
		return fmt.Errorf("error unsubscribing from resthooks: %w", err)
	}
	return nil
}

type ResthookUnsubscribe struct {
	OrgID OrgID  `db:"org_id"`
	Slug  string `db:"slug"`
	URL   string `db:"url"`
}

const sqlUnsubscribeResthooks = `
UPDATE api_resthooksubscriber
   SET is_active = FALSE, deleted_on = NOW(), modified_on = NOW()
 WHERE id = ANY(
    SELECT s.id 
      FROM api_resthooksubscriber s
      JOIN api_resthook r ON s.resthook_id = r.id, (VALUES(:org_id::int, :slug, :url)) AS u(org_id, slug, url)
     WHERE s.deleted_on IS NULL AND r.org_id = u.org_id AND r.slug = u.slug AND s.target_url = u.url
)`
