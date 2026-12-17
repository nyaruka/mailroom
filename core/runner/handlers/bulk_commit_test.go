package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/modifiers"
	"github.com/nyaruka/goflow/flows/triggers"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vinovest/sqlx"
)

// makes the bulk commit fail, via a deferred foreign key violation, and then fails its own scene's retry
type failingHook struct {
	calls int
}

func (h *failingHook) Order() int { return 1000 }

func (h *failingHook) Execute(ctx context.Context, rt *runtime.Runtime, tx *sqlx.Tx, oa *models.OrgAssets, scenes map[*runner.Scene][]any) error {
	h.calls++
	if h.calls == 1 {
		for s := range scenes {
			if _, err := tx.ExecContext(ctx, `UPDATE contacts_contact SET modified_by_id = -1 WHERE id = $1`, s.ContactID()); err != nil {
				return err
			}
		}
		return nil
	}
	return errors.New("boom")
}

func TestBulkCommitRetry(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	// remove Ann's URNs so her message goes to the URN added by her flow
	rt.DB.MustExec(`DELETE FROM contacts_contacturn WHERE contact_id = $1`, testdb.Ann.ID)

	models.FlushCache()

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	var actions ContactActionMap
	jsonx.MustUnmarshal([]byte(fmt.Sprintf(`{
		"%s": [
			{"type": "add_contact_urn", "uuid": "0b54716f-550f-4a90-8868-30a7054c2ec1", "scheme": "tel", "path": "+12065550100"},
			{"type": "send_msg", "uuid": "3c159ef5-b077-476f-ac80-94a60be1f30f", "text": "Ann Message"}
		],
		"%s": [
			{"type": "start_session", "uuid": "a4b1a9a4-7a3c-4b9c-9a43-0d6f1b5f2a11", "flow": {"uuid": "a7c11d68-f008-496f-b56d-2d5cf4cf16a5", "name": "Send All"}, "contacts": [{"uuid": "%s", "name": "Dan"}]}
		],
		"%s": [
			{"type": "send_msg", "uuid": "5a4b1c1e-4c43-4f0e-9a8a-2b8f6b0d3e21", "text": "Bob Message"}
		]
	}`, testdb.Ann.UUID, testdb.Cat.UUID, testdb.Dan.UUID, testdb.Bob.UUID)), &actions)

	testFlow := createTestFlow(t, testdb.Favorites.UUID, actions)
	flowDef, err := json.Marshal(testFlow)
	require.NoError(t, err)

	rt.DB.MustExec(`UPDATE flows_flowrevision SET definition = $2 WHERE flow_id = $1`, testdb.Favorites.ID, string(flowDef))

	oa, err = models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	// Bob's scene is last so that its failed retry follows scenes that have already committed
	scenes := make([]*runner.Scene, 3)
	for i, c := range []*testdb.Contact{testdb.Ann, testdb.Cat, testdb.Bob} {
		mc, contact, _ := c.Load(t, rt, oa)
		scenes[i] = runner.NewScene(mc, contact)

		trig := triggers.NewBuilder(testFlow.Reference(false)).Manual().Build()
		require.NoError(t, scenes[i].StartSession(ctx, rt, oa, trig, true))
	}
	scenes[2].AttachPreCommitHook(&failingHook{}, nil)

	committed, err := runner.BulkCommit(ctx, rt, oa, scenes)
	require.NoError(t, err)
	assert.Equal(t, scenes[:2], committed)

	// Ann's message is inserted with the URN created by its own attempt, not the rolled-back bulk attempt
	assertdb.Query(t, rt.DB, `SELECT u.identity FROM msgs_msg m JOIN contacts_contacturn u ON m.contact_urn_id = u.id WHERE m.contact_id = $1 AND m.text = 'Ann Message'`, testdb.Ann.ID).Returns("tel:+12065550100")

	// Bob's scene didn't commit
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE contact_id = $1 AND text = 'Bob Message'`, testdb.Bob.ID).Returns(0)

	// Cat's flow start is queued once, and only after its scene committed
	tasks := testsuite.GetQueuedTasks(t, rt)
	starts := 0
	for _, task := range tasks["batch/1"] {
		if task.Type == "start_flow" {
			starts++
		}
	}
	assert.Equal(t, 1, starts)
}

func TestModifyBulkCommitRetry(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	scenes := make([]*runner.Scene, 2)
	mods := make(map[models.ContactID][]flows.Modifier, 2)
	for i, c := range []*testdb.Contact{testdb.Ann, testdb.Bob} {
		mc, contact, _ := c.Load(t, rt, oa)
		scenes[i] = runner.NewScene(mc, contact)
		mods[c.ID] = []flows.Modifier{modifiers.NewName("Renamed")}
	}
	scenes[1].AttachPreCommitHook(&failingHook{}, nil)

	evts, err := runner.ModifyWithoutLock(ctx, rt, oa, testdb.Admin.ID, scenes, mods, models.ViaUI)
	require.NoError(t, err)

	// only Ann's change committed so only she's reported as modified
	assert.Len(t, evts, 1)
	assert.Contains(t, evts, scenes[0].Contact)
	assert.NotContains(t, evts, scenes[1].Contact)

	assertdb.Query(t, rt.DB, `SELECT name FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Returns("Renamed")
	assertdb.Query(t, rt.DB, `SELECT name FROM contacts_contact WHERE id = $1`, testdb.Bob.ID).Returns("Bob")
}
