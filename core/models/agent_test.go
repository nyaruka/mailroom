package models_test

import (
	"testing"

	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgents(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	support := testdb.InsertAgent(t, rt, testdb.Org1, "5f1c8a3e-2b4d-4c6e-9a8b-7d6e5f4a3b21", "Support Bot", testdb.OpenAI)
	sales := testdb.InsertAgent(t, rt, testdb.Org1, "8a2d4f6b-1c3e-4a5b-8d7c-9e0f1a2b3c42", "Sales Bot", testdb.Anthropic)
	deleted := testdb.InsertAgent(t, rt, testdb.Org1, "c3e5a7b9-4d6f-4b8a-9c1e-2f3a4b5c6d73", "Old Bot", testdb.OpenAI)
	org2LLM := testdb.InsertLLM(t, rt, testdb.Org2, "1d3f5b7a-8c9e-4f1a-9b2d-3c4e5f6a7b85", "test", "gpt-4", "Org 2 LLM", map[string]any{}, "G")
	testdb.InsertAgent(t, rt, testdb.Org2, "e7f9b1d3-6a8c-4e2b-8f4a-5b6c7d8e9f04", "Other Bot", org2LLM)

	rt.DB.MustExec(`UPDATE ai_agent SET deleted_on = NOW() WHERE id = $1`, deleted.ID)

	// an agent whose LLM has been deleted isn't loaded either
	deletedLLM := testdb.InsertLLM(t, rt, testdb.Org1, "7b9d1f3a-5c6e-4a8b-9d0f-1a2b3c4d5e96", "test", "gpt-4", "Gone", map[string]any{}, "G")
	testdb.InsertAgent(t, rt, testdb.Org1, "2a4c6e8f-0b1d-4f3a-8c5e-7f9a1b3c5d17", "Orphan Bot", deletedLLM)
	rt.DB.MustExec(`UPDATE ai_llm SET deleted_on = NOW() WHERE id = $1`, deletedLLM.ID)

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshAgents)
	require.NoError(t, err)

	agents, err := oa.Agents()
	require.NoError(t, err)

	if assert.Len(t, agents, 2) {
		assert.Equal(t, support.ID, agents[0].(*models.Agent).ID())
		assert.Equal(t, support.UUID, agents[0].UUID())
		assert.Equal(t, "Support Bot", agents[0].Name())
		assert.Equal(t, assets.NewModelReference(testdb.OpenAI.UUID, "GPT-4o"), agents[0].Model())
		assert.Equal(t, testdb.Org1.ID, agents[0].(*models.Agent).OrgID())
		assert.Equal(t, support.UserID, agents[0].(*models.Agent).UserID())

		assert.Equal(t, sales.ID, agents[1].(*models.Agent).ID())
		assert.Equal(t, "Sales Bot", agents[1].Name())
		assert.Equal(t, assets.NewModelReference(testdb.Anthropic.UUID, "Claude"), agents[1].Model())
	}

	// agent users aren't users of the org, even if they're made members of it
	rt.DB.MustExec(`INSERT INTO orgs_orgmembership(org_id, user_id, role_code, can_assign, can_reply_non_own, email_notifications) VALUES($1, $2, 'E', TRUE, TRUE, FALSE)`, testdb.Org1.ID, support.UserID)

	oa, err = models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshUsers)
	require.NoError(t, err)
	assert.Nil(t, oa.UserByID(support.UserID))

	// and they're available to the engine
	agent := oa.SessionAssets().Agents().Get(sales.UUID)
	if assert.NotNil(t, agent) {
		assert.Equal(t, "Sales Bot", agent.Name())
	}
}
