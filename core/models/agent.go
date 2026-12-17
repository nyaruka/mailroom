package models

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"

	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/null/v3"
)

// AgentID is our type for agent IDs
type AgentID int

// Agent is an AI agent which converses with contacts using one of the org's LLMs. Its user is known only to mailroom,
// not the engine.
type Agent struct {
	ID_     AgentID                `json:"id"`
	UUID_   assets.AgentUUID       `json:"uuid"`
	OrgID_  OrgID                  `json:"org_id"`
	Name_   string                 `json:"name"`
	Model_  *assets.ModelReference `json:"model"`
	UserID_ UserID                 `json:"user_id"`
}

func (a *Agent) ID() AgentID                   { return a.ID_ }
func (a *Agent) UUID() assets.AgentUUID        { return a.UUID_ }
func (a *Agent) OrgID() OrgID                  { return a.OrgID_ }
func (a *Agent) Name() string                  { return a.Name_ }
func (a *Agent) Model() *assets.ModelReference { return a.Model_ }
func (a *Agent) UserID() UserID                { return a.UserID_ }

// loads the agents for the passed in org
func loadAgents(ctx context.Context, db *sql.DB, orgID OrgID) ([]assets.Agent, error) {
	rows, err := db.QueryContext(ctx, sqlSelectAgents, orgID)
	if err != nil {
		return nil, fmt.Errorf("error querying agents for org: %d: %w", orgID, err)
	}

	return ScanJSONRows(rows, func() assets.Agent { return &Agent{} })
}

const sqlSelectAgents = `
SELECT ROW_TO_JSON(r) FROM (
      SELECT a.id, a.uuid, a.org_id, a.name, JSON_BUILD_OBJECT('uuid', l.uuid, 'name', l.name) AS model, a.user_id
        FROM ai_agent a
  INNER JOIN ai_llm l ON l.id = a.llm_id
       WHERE a.org_id = $1 AND a.deleted_on IS NULL AND l.deleted_on IS NULL
    ORDER BY a.created_on ASC
) r;`

func (i *AgentID) Scan(value any) error         { return null.ScanInt(value, i) }
func (i AgentID) Value() (driver.Value, error)  { return null.IntValue(i) }
func (i *AgentID) UnmarshalJSON(b []byte) error { return null.UnmarshalInt(b, i) }
func (i AgentID) MarshalJSON() ([]byte, error)  { return null.MarshalInt(i) }
