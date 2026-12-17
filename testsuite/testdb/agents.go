package testdb

import (
	"testing"

	"github.com/nyaruka/gocommon/uuids"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/stretchr/testify/require"
)

type Agent struct {
	ID     models.AgentID
	UUID   assets.AgentUUID
	UserID models.UserID
}

// InsertAgent inserts an agent along with the user it acts as
func InsertAgent(t *testing.T, rt *runtime.Runtime, org *Org, uuid assets.AgentUUID, name string, llm *LLM) *Agent {
	userUUID := uuids.NewV4()
	var userID models.UserID
	err := rt.DB.Get(&userID,
		`INSERT INTO users_user(password, is_superuser, uuid, first_name, last_name, email, language, date_joined, is_system, is_agent, is_staff, is_active, settings)
		VALUES('!', FALSE, $1, $2, '', $3, 'en-us', NOW(), FALSE, TRUE, FALSE, TRUE, '{}') RETURNING id`, userUUID, name, "agent-"+string(userUUID),
	)
	require.NoError(t, err)

	var id models.AgentID
	err = rt.DB.Get(&id,
		`INSERT INTO ai_agent(org_id, uuid, name, llm_id, instructions, user_id, is_system, created_on, modified_on, created_by_id, modified_by_id)
		VALUES($1, $2, $3, $4, '', $5, FALSE, NOW(), NOW(), 1, 1) RETURNING id`, org.ID, uuid, name, llm.ID, userID,
	)
	require.NoError(t, err)
	return &Agent{ID: id, UUID: uuid, UserID: userID}
}
