package testsuite

import (
	"context"
	"slices"
	"testing"

	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/resumes"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	_ "github.com/nyaruka/mailroom/v26/core/runner/handlers"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/require"
)

func StartSessions(t *testing.T, rt *runtime.Runtime, oa *models.OrgAssets, contacts []*testdb.Contact, trigger any) []*runner.Scene {
	ctx := context.Background()

	var triggers []flows.Trigger
	switch typed := trigger.(type) {
	case []flows.Trigger:
		triggers = typed
	case flows.Trigger:
		triggers = slices.Repeat([]flows.Trigger{typed}, len(contacts))
	default:
		panic("invalid trigger type")
	}

	scenes := make([]*runner.Scene, len(contacts))
	for i, c := range contacts {
		mc, contact, _ := c.Load(t, rt, oa)
		scenes[i] = runner.NewScene(mc, contact)

		err := scenes[i].StartSession(ctx, rt, oa, triggers[i], true)
		require.NoError(t, err)
	}

	committed, err := runner.BulkCommit(context.Background(), rt, oa, scenes)
	require.NoError(t, err)
	return committed
}

func ResumeSession(t *testing.T, rt *runtime.Runtime, oa *models.OrgAssets, c *testdb.Contact, resume any) *runner.Scene {
	ctx := context.Background()

	mc, contact, _ := c.Load(t, rt, oa)

	require.NotEqual(t, core.SessionUUID(""), mc.CurrentSessionUUID(), "contact must have a waiting session")

	modelSession, err := models.GetContactWaitingSession(ctx, rt, oa, mc)
	require.NoError(t, err)

	scene := runner.NewScene(mc, contact)

	var r flows.Resume
	switch typed := resume.(type) {
	case flows.Resume:
		r = typed
	case string:
		msg := core.NewMsgIn(c.URN, nil, typed, nil, "", nil)
		r = resumes.NewMsg(events.NewMsgReceived(msg, "", ""))
	default:
		panic("invalid resume type")
	}

	err = scene.ResumeSession(ctx, rt, oa, modelSession, r)
	require.NoError(t, err)
	err = scene.Commit(ctx, rt, oa)
	require.NoError(t, err)
	return scene
}
