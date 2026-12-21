package ctasks_test

import (
	"testing"

	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/triggers"
	"github.com/nyaruka/mailroom/v26/core/goflow"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	_ "github.com/nyaruka/mailroom/v26/core/runner/handlers"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServiceResponded(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "../../runner/testdata/service_requests.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	restore := runner.LeaveSuspended()
	t.Cleanup(restore)

	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, triggers.NewBuilder(flow.Reference()).Manual().Build())
	sessionUUID := scenes[0].SessionUUID()
	sprintUUID := scenes[0].SprintUUID()

	// gets the request Ann's session is suspended at, and its response
	pendingRequest := func() (*flows.PendingRequest, []byte) {
		mc, _, _ := testdb.Ann.Load(t, rt, oa)
		session, err := models.GetContactSuspendedSession(ctx, rt, oa, mc)
		require.NoError(t, err)
		require.NotNil(t, session)
		contact, err := mc.EngineContact(oa)
		require.NoError(t, err)
		fs, err := session.EngineSession(ctx, rt, oa.SessionAssets(), oa.Env(), contact, nil)
		require.NoError(t, err)
		pending := fs.PendingRequest()
		require.NotNil(t, pending)

		responseJSON, err := runner.DoServiceRequest(ctx, goflow.Engine(rt).Services(), oa, jsonx.MustMarshal(pending.Request))
		require.NoError(t, err)
		return pending, responseJSON
	}

	respond := func(uuid flows.ServiceRequestUUID, responseJSON []byte) {
		testsuite.QueueServiceResponse(t, rt, testdb.Org1, testdb.Ann, &ctasks.ServiceResponded{Sprint: &ctasks.Sprint{UUID: sprintUUID}, SessionUUID: sessionUUID, RequestUUID: uuid, Response: responseJSON})
		assert.Equal(t, map[string]int{"process_contact_queue": 1}, testsuite.FlushTasks(t, rt, "realtime"))
	}

	assertSession := func(status models.SessionStatus) {
		assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Returns(string(status))
	}

	first, firstResponse := pendingRequest()

	// a response to another request is dropped
	respond("0199e5b2-1d1f-7ad0-8d8d-ec5cc4a5d2a5", firstResponse)
	assertSession(models.SessionStatusSuspended)
	second, _ := pendingRequest()
	assert.Equal(t, first.UUID, second.UUID)

	// the response continues the session, which is suspended again at its next request
	respond(first.UUID, firstResponse)
	assertSession(models.SessionStatusSuspended)
	second, secondResponse := pendingRequest()
	assert.NotEqual(t, first.UUID, second.UUID)

	// a repeat of a response is dropped
	respond(first.UUID, firstResponse)
	assertSession(models.SessionStatusSuspended)

	// with requests made inline again, the last response takes the session on to its wait
	restore()
	respond(second.UUID, secondResponse)
	assertSession(models.SessionStatusWaiting)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE contact_id = $1 AND direction = 'O'`, testdb.Ann.ID).Returns(1)
	assertdb.Query(t, rt.DB, `SELECT current_session_uuid::text FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Returns(string(sessionUUID))
	assertdb.Query(t, rt.DB, `SELECT string_agg(fire_type, '' ORDER BY fire_type) FROM contacts_contactfire WHERE contact_id = $1`, testdb.Ann.ID).Returns("ES")

	// a response for a session that isn't suspended is dropped
	respond(second.UUID, secondResponse)
	assertSession(models.SessionStatusWaiting)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE contact_id = $1 AND direction = 'O'`, testdb.Ann.ID).Returns(1)
}

func TestServiceRespondedUnreadable(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "../../runner/testdata/service_requests.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	restore := runner.LeaveSuspended()
	t.Cleanup(restore)

	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Bob, testdb.Cat, testdb.Dan}, triggers.NewBuilder(flow.Reference()).Manual().Build())
	restore()

	for i, c := range []*testdb.Contact{testdb.Bob, testdb.Cat, testdb.Dan} {
		mc, _, _ := c.Load(t, rt, oa)
		session, err := models.GetContactSuspendedSession(ctx, rt, oa, mc)
		require.NoError(t, err)
		contact, _ := mc.EngineContact(oa)
		fs, err := session.EngineSession(ctx, rt, oa.SessionAssets(), oa.Env(), contact, nil)
		require.NoError(t, err)

		task := &ctasks.ServiceResponded{Sprint: &ctasks.Sprint{UUID: "0199e5b2-3f3f-7ad0-8d8d-ec5cc4a5d2a5"}, SessionUUID: scenes[i].SessionUUID(), RequestUUID: fs.PendingRequest().UUID, Response: []byte(`"garbage"`)}

		// Cat's session is interrupted before its response arrives, so that's dropped
		if c == testdb.Cat {
			_, _, err := runner.InterruptWithLock(ctx, rt, oa, []models.ContactID{c.ID}, nil, flows.SessionStatusInterrupted)
			require.NoError(t, err)
		}

		// Dan's session is still active but no longer his current session, so it's left alone rather than continued
		if c == testdb.Dan {
			rt.DB.MustExec(`UPDATE contacts_contact SET current_session_uuid = NULL WHERE id = $1`, c.ID)
		}

		testsuite.QueueServiceResponse(t, rt, testdb.Org1, c, task)
		testsuite.FlushTasks(t, rt, "realtime")
	}

	// Bob's unreadable response is a failed request, which the flow carries on from
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, scenes[0].SessionUUID()).Returns("W")
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, scenes[1].SessionUUID()).Returns("I")
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, scenes[2].SessionUUID()).Returns("S")
	assertdb.Query(t, rt.DB, `SELECT current_session_uuid FROM contacts_contact WHERE id = $1`, testdb.Dan.ID).Returns(nil)
}

func TestServiceRespondedFailsSession(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "../../runner/testdata/service_requests.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	restore := runner.LeaveSuspended()
	t.Cleanup(restore)

	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, triggers.NewBuilder(flow.Reference()).Manual().Build())
	annSession := scenes[0].SessionUUID()
	restore()

	// a voice session should never be suspended here, but if one is, it's failed rather than left to never end
	voiceSession := testdb.InsertFlowSession(t, rt, testdb.Bob, models.FlowTypeVoice, models.SessionStatusSuspended, nil, testdb.IVRFlow)
	testdb.InsertFlowRun(t, rt, testdb.Org1, voiceSession, testdb.Bob, testdb.IVRFlow, models.RunStatusActive, "")
	rt.DB.MustExec(`UPDATE contacts_contact SET current_session_uuid = $2, current_flow_uuid = $3 WHERE id = $1`, testdb.Bob.ID, voiceSession, testdb.IVRFlow.UUID)

	testsuite.QueueServiceResponse(t, rt, testdb.Org1, testdb.Bob, &ctasks.ServiceResponded{Sprint: &ctasks.Sprint{UUID: "0199e5b2-3f3f-7ad0-8d8d-ec5cc4a5d2a5"}, SessionUUID: voiceSession, RequestUUID: "0199e5b2-1d1f-7ad0-8d8d-ec5cc4a5d2a5", Response: []byte(`{}`)})
	testsuite.FlushTasks(t, rt, "realtime")

	assertdb.Query(t, rt.DB, `SELECT status, ended_on IS NOT NULL AS ended FROM flows_flowsession WHERE uuid = $1`, voiceSession).
		Columns(map[string]any{"status": "F", "ended": true})
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowrun WHERE session_uuid = $1`, voiceSession).Returns("F")
	assertdb.Query(t, rt.DB, `SELECT current_session_uuid FROM contacts_contact WHERE id = $1`, testdb.Bob.ID).Returns(nil)

	// a session whose flow is gone while its request is being made is failed when its response arrives
	rt.DB.MustExec(`UPDATE flows_flow SET is_archived = TRUE WHERE uuid = $1`, flow.UUID)
	_, err = models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	testsuite.QueueServiceResponse(t, rt, testdb.Org1, testdb.Ann, &ctasks.ServiceResponded{Sprint: &ctasks.Sprint{UUID: "0199e5b2-3f3f-7ad0-8d8d-ec5cc4a5d2a5"}, SessionUUID: annSession, RequestUUID: "0199e5b2-1d1f-7ad0-8d8d-ec5cc4a5d2a5", Response: []byte(`{}`)})
	testsuite.FlushTasks(t, rt, "realtime")

	assertdb.Query(t, rt.DB, `SELECT status, ended_on IS NOT NULL AS ended FROM flows_flowsession WHERE uuid = $1`, annSession).
		Columns(map[string]any{"status": "F", "ended": true})
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowrun WHERE session_uuid = $1`, annSession).Returns("F")
	assertdb.Query(t, rt.DB, `SELECT current_session_uuid FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Returns(nil)
}
