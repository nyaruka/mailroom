package models_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/random"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/resumes"
	"github.com/nyaruka/goflow/test"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInsertSessions(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	dates.SetNowFunc(dates.NewSequentialNow(time.Date(2025, 2, 25, 16, 45, 0, 0, time.UTC), time.Second))
	random.SetGenerator(random.NewSeededGenerator(123))

	defer dates.SetNowFunc(time.Now)
	defer random.SetGenerator(random.DefaultGenerator)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/session_test_flows.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	mc, _, _ := testdb.Bob.Load(t, rt, oa)

	sa, flowSession, sprint1 := test.NewSessionBuilder().WithAssets(oa.SessionAssets()).WithFlow(flow.UUID).
		WithContact(testdb.Bob.UUID, core.ContactID(testdb.Bob.ID), "Bob", "eng", "").MustBuild()

	tx := rt.DB.MustBegin()

	session := models.NewSession(oa, flowSession, sprint1, nil)
	err = models.InsertSessions(ctx, tx, []*models.Session{session})
	require.NoError(t, err)

	require.NoError(t, tx.Commit())

	assert.Equal(t, models.FlowTypeMessaging, session.SessionType)
	assert.Equal(t, testdb.Bob.UUID, session.ContactUUID)
	assert.Equal(t, models.SessionStatusWaiting, session.Status)
	assert.Equal(t, flow.UUID, session.CurrentFlowUUID)
	assert.NotZero(t, session.CreatedOn)
	assert.NotZero(t, session.LastSprintUUID)
	assert.Nil(t, session.EndedOn)

	// check that matches what is in the db
	assertdb.Query(t, rt.DB, `SELECT status, session_type, current_flow_uuid::text, ended_on FROM flows_flowsession`).
		Columns(map[string]any{
			"status": "W", "session_type": "M", "current_flow_uuid": string(flow.UUID), "ended_on": nil,
		})

	flowSession, err = session.EngineSession(ctx, rt, oa.SessionAssets(), oa.Env(), flowSession.Contact(), nil)
	require.NoError(t, err)

	flowSession, sprint2, err := test.ResumeSession(flowSession, sa, "no")
	require.NoError(t, err)

	tx = rt.DB.MustBegin()

	err = session.Update(ctx, rt, tx, oa, flowSession, sprint2, mc)
	require.NoError(t, err)

	require.NoError(t, tx.Commit())

	assert.Equal(t, models.SessionStatusWaiting, session.Status)
	assert.Equal(t, flow.UUID, session.CurrentFlowUUID)

	flowSession, err = session.EngineSession(ctx, rt, oa.SessionAssets(), oa.Env(), flowSession.Contact(), nil)
	require.NoError(t, err)

	flowSession, sprint3, err := test.ResumeSession(flowSession, sa, "yes")
	require.NoError(t, err)

	tx = rt.DB.MustBegin()

	err = session.Update(ctx, rt, tx, oa, flowSession, sprint3, mc)
	require.NoError(t, err)

	require.NoError(t, tx.Commit())

	assert.Equal(t, models.SessionStatusCompleted, session.Status)
	assert.Equal(t, assets.FlowUUID(""), session.CurrentFlowUUID) // no longer "in" a flow
	assert.NotZero(t, session.CreatedOn)
	assert.NotNil(t, session.EndedOn)

	// check that matches what is in the db
	assertdb.Query(t, rt.DB, `SELECT status, session_type, current_flow_uuid FROM flows_flowsession`).
		Columns(map[string]any{"status": "C", "session_type": "M", "current_flow_uuid": nil})
}

func TestEngineSession(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/session_test_flows.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	_, flowSession, sprint := test.NewSessionBuilder().WithAssets(oa.SessionAssets()).WithFlow(flow.UUID).
		WithContact(testdb.Bob.UUID, core.ContactID(testdb.Bob.ID), "Bob", "eng", "").MustBuild()

	session := models.NewSession(oa, flowSession, sprint, nil)

	// simulate a legacy messaging session created with a call attached to it
	var envelope map[string]json.RawMessage
	jsonx.MustUnmarshal(session.Output, &envelope)
	envelope["call_uuid"] = json.RawMessage(`"0199ba54-f47c-77a1-a3b0-a83bd7f6c6a5"`)
	session.Output = jsonx.MustMarshal(envelope)
	session.CallUUID = "0199ba54-f47c-77a1-a3b0-a83bd7f6c6a5"

	// should still be readable without a call because the stored call is ignored for non-voice sessions
	readSession, err := session.EngineSession(ctx, rt, oa.SessionAssets(), oa.Env(), flowSession.Contact(), nil)
	require.NoError(t, err)
	assert.Nil(t, readSession.Call())

	// and re-serializing it (as a subsequent update would) no longer includes the call
	assert.NotContains(t, string(jsonx.MustMarshal(readSession)), `"call_uuid"`)

	// but a voice session read without a matching call is still an error
	session.SessionType = models.FlowTypeVoice
	_, err = session.EngineSession(ctx, rt, oa.SessionAssets(), oa.Env(), flowSession.Contact(), nil)
	assert.ErrorContains(t, err, "session call doesn't match provided")
}

func TestGetSessionStatus(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	waitingUUID := testdb.InsertWaitingSession(t, rt, testdb.Org1, testdb.Ann, models.FlowTypeMessaging, nil, testdb.Favorites)
	suspendedUUID := testdb.InsertFlowSession(t, rt, testdb.Bob, models.FlowTypeMessaging, models.SessionStatusSuspended, nil, testdb.Favorites)

	suspendedOn := time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC)
	rt.DB.MustExec(`UPDATE flows_flowsession SET suspended_on = $2 WHERE uuid = $1`, suspendedUUID, suspendedOn)

	for _, tc := range []struct {
		uuid                core.SessionUUID
		expectedStatus      models.SessionStatus
		expectedSuspendedOn *time.Time
	}{
		{waitingUUID, models.SessionStatusWaiting, nil},
		{suspendedUUID, models.SessionStatusSuspended, &suspendedOn},
		{"0199e5b2-1d1f-7ad0-8d8d-ec5cc4a5d2a5", "", nil},
	} {
		status, suspendedOn, err := models.GetSessionStatus(ctx, rt.DB, tc.uuid)
		assert.NoError(t, err)
		assert.Equal(t, tc.expectedStatus, status, "status mismatch for session %s", tc.uuid)
		if tc.expectedSuspendedOn != nil {
			assert.True(t, tc.expectedSuspendedOn.Equal(*suspendedOn), "suspended on mismatch for session %s", tc.uuid)
		} else {
			assert.Nil(t, suspendedOn, "suspended on mismatch for session %s", tc.uuid)
		}
	}
}

func TestGetContactWaitingSession(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	sessionUUID := testdb.InsertWaitingSession(t, rt, testdb.Org1, testdb.Ann, models.FlowTypeMessaging, nil, testdb.Favorites)
	testdb.InsertFlowSession(t, rt, testdb.Ann, models.FlowTypeMessaging, models.SessionStatusCompleted, nil, testdb.Favorites)
	testdb.InsertWaitingSession(t, rt, testdb.Org1, testdb.Cat, models.FlowTypeMessaging, nil, testdb.Favorites)

	oa := testdb.Org1.Load(t, rt)
	mc, _, _ := testdb.Ann.Load(t, rt, oa)

	session, err := models.GetContactWaitingSession(ctx, rt, oa, mc)
	assert.NoError(t, err)
	assert.NotNil(t, session)
	assert.Equal(t, sessionUUID, session.UUID)

	// a contact whose current session is suspended at a service request has no waiting session
	suspendedUUID := testdb.InsertFlowSession(t, rt, testdb.Bob, models.FlowTypeMessaging, models.SessionStatusSuspended, nil, testdb.Favorites)
	rt.DB.MustExec(`UPDATE contacts_contact SET current_session_uuid = $2 WHERE id = $1`, testdb.Bob.ID, suspendedUUID)
	mc, _, _ = testdb.Bob.Load(t, rt, oa)

	session, err = models.GetContactWaitingSession(ctx, rt, oa, mc)
	assert.NoError(t, err)
	assert.Nil(t, session)
}

func TestGetContactSuspendedSession(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testdb.InsertWaitingSession(t, rt, testdb.Org1, testdb.Ann, models.FlowTypeMessaging, nil, testdb.Favorites)
	suspendedUUID := testdb.InsertFlowSession(t, rt, testdb.Bob, models.FlowTypeMessaging, models.SessionStatusSuspended, nil, testdb.Favorites)
	rt.DB.MustExec(`UPDATE contacts_contact SET current_session_uuid = $2 WHERE id = $1`, testdb.Bob.ID, suspendedUUID)

	oa := testdb.Org1.Load(t, rt)
	ann, _, _ := testdb.Ann.Load(t, rt, oa)
	bob, _, _ := testdb.Bob.Load(t, rt, oa)
	cat, _, _ := testdb.Cat.Load(t, rt, oa)

	session, err := models.GetContactSuspendedSession(ctx, rt, oa, bob)
	assert.NoError(t, err)
	if assert.NotNil(t, session) {
		assert.Equal(t, suspendedUUID, session.UUID)
		assert.Equal(t, models.SessionStatusSuspended, session.Status)
	}

	// a waiting session isn't suspended
	session, err = models.GetContactSuspendedSession(ctx, rt, oa, ann)
	assert.NoError(t, err)
	assert.Nil(t, session)

	// and neither is no session
	session, err = models.GetContactSuspendedSession(ctx, rt, oa, cat)
	assert.NoError(t, err)
	assert.Nil(t, session)
}

func TestGetContactSessionIfSuspended(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	waitingUUID := testdb.InsertWaitingSession(t, rt, testdb.Org1, testdb.Ann, models.FlowTypeMessaging, nil, testdb.Favorites)
	suspendedUUID := testdb.InsertFlowSession(t, rt, testdb.Bob, models.FlowTypeMessaging, models.SessionStatusSuspended, nil, testdb.Favorites)

	oa := testdb.Org1.Load(t, rt)
	ann, _, _ := testdb.Ann.Load(t, rt, oa)
	bob, _, _ := testdb.Bob.Load(t, rt, oa)

	// found whether or not it's the contact's current session
	session, err := models.GetContactSessionIfSuspended(ctx, rt, bob, suspendedUUID)
	assert.NoError(t, err)
	if assert.NotNil(t, session) {
		assert.Equal(t, suspendedUUID, session.UUID)
		assert.Equal(t, models.SessionStatusSuspended, session.Status)
	}

	// but not if it's another contact's
	session, err = models.GetContactSessionIfSuspended(ctx, rt, ann, suspendedUUID)
	assert.NoError(t, err)
	assert.Nil(t, session)

	// or isn't suspended
	session, err = models.GetContactSessionIfSuspended(ctx, rt, ann, waitingUUID)
	assert.NoError(t, err)
	assert.Nil(t, session)

	// a session stored as active, as suspended sessions were before they had a status of their own, is suspended
	legacyUUID := testdb.InsertFlowSession(t, rt, testdb.Cat, models.FlowTypeMessaging, models.SessionStatusActive, nil, testdb.Favorites)
	cat, _, _ := testdb.Cat.Load(t, rt, oa)
	session, err = models.GetContactSessionIfSuspended(ctx, rt, cat, legacyUUID)
	assert.NoError(t, err)
	if assert.NotNil(t, session) {
		assert.Equal(t, models.SessionStatusActive, session.Status)
	}

	// or doesn't exist
	session, err = models.GetContactSessionIfSuspended(ctx, rt, ann, "f3d0d6f6-9c4c-4a3e-8f0e-6d5b1a2c3d4e")
	assert.NoError(t, err)
	assert.Nil(t, session)
}

func TestIsCurrentSession(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	waitingUUID := testdb.InsertWaitingSession(t, rt, testdb.Org1, testdb.Ann, models.FlowTypeVoice, nil, testdb.IVRFlow)
	completedUUID := testdb.InsertFlowSession(t, rt, testdb.Ann, models.FlowTypeVoice, models.SessionStatusCompleted, nil, testdb.IVRFlow)

	current, err := models.IsCurrentSession(ctx, rt.DB, testdb.Ann.ID, waitingUUID)
	assert.NoError(t, err)
	assert.True(t, current)

	current, err = models.IsCurrentSession(ctx, rt.DB, testdb.Ann.ID, completedUUID)
	assert.NoError(t, err)
	assert.False(t, current)

	// another contact's session
	current, err = models.IsCurrentSession(ctx, rt.DB, testdb.Cat.ID, waitingUUID)
	assert.NoError(t, err)
	assert.False(t, current)
}

func TestInterruptContacts(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa := testdb.Org1.Load(t, rt)

	session1UUID, _ := insertSessionAndRun(t, rt, testdb.Ann, models.FlowTypeMessaging, models.SessionStatusCompleted, testdb.Favorites, nil)
	session2UUID, run2UUID := insertSessionAndRun(t, rt, testdb.Ann, models.FlowTypeVoice, models.SessionStatusWaiting, testdb.Favorites, nil)
	session3UUID, run3UUID := insertSessionAndRun(t, rt, testdb.Bob, models.FlowTypeMessaging, models.SessionStatusWaiting, testdb.Favorites, nil)
	session4UUID, _ := insertSessionAndRun(t, rt, testdb.Cat, models.FlowTypeMessaging, models.SessionStatusWaiting, testdb.Favorites, nil)

	// Ann's waiting run is at a node, Bob's isn't
	rt.DB.MustExec(`UPDATE flows_flowrun SET current_node_uuid = '072b95b3-61c3-4e0e-8dd1-eb7481083f94' WHERE uuid = $1`, run2UUID)

	tx := rt.DB.MustBegin()

	// noop if no contacts
	tallies, suspended, err := models.InterruptContacts(ctx, tx, []*models.Contact{}, flows.SessionStatusInterrupted)
	require.NoError(t, err)
	assert.Empty(t, tallies)
	assert.Empty(t, suspended)
	require.NoError(t, tx.Commit())

	assertSessionAndRunStatus(t, rt, session1UUID, models.SessionStatusCompleted)
	assertSessionAndRunStatus(t, rt, session2UUID, models.SessionStatusWaiting)
	assertSessionAndRunStatus(t, rt, session3UUID, models.SessionStatusWaiting)
	assertSessionAndRunStatus(t, rt, session4UUID, models.SessionStatusWaiting)

	ann, _, _ := testdb.Ann.Load(t, rt, oa)
	bob, _, _ := testdb.Bob.Load(t, rt, oa)
	cat, _, _ := testdb.Cat.Load(t, rt, oa)

	assert.Equal(t, session2UUID, ann.CurrentSessionUUID())
	assert.Equal(t, session3UUID, bob.CurrentSessionUUID())
	assert.Equal(t, session4UUID, cat.CurrentSessionUUID())

	tx = rt.DB.MustBegin()

	tallies, suspended, err = models.InterruptContacts(ctx, tx, []*models.Contact{ann}, flows.SessionStatusFailed)
	require.NoError(t, err)
	assert.Equal(t, map[models.ContactID]map[string]int64{testdb.Ann.ID: {
		"F10000|node:ByuVs2HDTg6N0et0gQg_lA": -1,
		"F10000|status:W":                    -1,
		"F10000|status:F":                    1,
	}}, tallies)
	assert.Empty(t, suspended)
	require.NoError(t, tx.Commit())

	// Bob's session is suspended at a service request, with an active run, which is still interrupted and its run's
	// tallies moved from that status
	rt.DB.MustExec(`UPDATE flows_flowsession SET status = 'S' WHERE uuid = $1`, session3UUID)
	rt.DB.MustExec(`UPDATE flows_flowrun SET status = 'A' WHERE uuid = $1`, run3UUID)

	tx = rt.DB.MustBegin()

	tallies, suspended, err = models.InterruptContacts(ctx, tx, []*models.Contact{bob}, flows.SessionStatusInterrupted)
	require.NoError(t, err)
	assert.Equal(t, map[models.ContactID]map[string]int64{testdb.Bob.ID: {"F10000|status:A": -1, "F10000|status:I": 1}}, tallies)
	assert.Equal(t, map[models.ContactID]bool{testdb.Bob.ID: true}, suspended)
	require.NoError(t, tx.Commit())

	assertSessionAndRunStatus(t, rt, session1UUID, models.SessionStatusCompleted) // wasn't waiting
	assertSessionAndRunStatus(t, rt, session2UUID, models.SessionStatusFailed)
	assertSessionAndRunStatus(t, rt, session3UUID, models.SessionStatusInterrupted)
	assertSessionAndRunStatus(t, rt, session4UUID, models.SessionStatusWaiting) // contact not included

	// check other columns are correct on interrupted session, run and contact
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowsession WHERE ended_on IS NOT NULL AND current_flow_uuid IS NULL AND uuid = $1 AND status = 'F'`, session2UUID).Returns(1)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowsession WHERE ended_on IS NOT NULL AND current_flow_uuid IS NULL AND uuid = $1 AND status = 'I'`, session3UUID).Returns(1)
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowrun WHERE uuid = $1`, run2UUID).Columns(map[string]any{"status": "F"})
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowrun WHERE uuid = $1`, run3UUID).Columns(map[string]any{"status": "I"})
	assertdb.Query(t, rt.DB, `SELECT current_session_uuid, current_flow_uuid FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Columns(map[string]any{"current_session_uuid": nil, "current_flow_uuid": nil})
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contactfire`).Returns(1)

	assert.Equal(t, core.SessionUUID(""), ann.CurrentSessionUUID())
	assert.Equal(t, core.SessionUUID(""), bob.CurrentSessionUUID())
	assert.Equal(t, session4UUID, cat.CurrentSessionUUID())
}

func insertSessionAndRun(t *testing.T, rt *runtime.Runtime, contact *testdb.Contact, sessionType models.FlowType, status models.SessionStatus, flow *testdb.Flow, call *testdb.Call) (core.SessionUUID, core.RunUUID) {
	// create session and add a run with same status
	sessionUUID := testdb.InsertFlowSession(t, rt, contact, sessionType, status, call, flow)
	runUUID := testdb.InsertFlowRun(t, rt, testdb.Org1, sessionUUID, contact, flow, models.RunStatus(status), "")

	if status == models.SessionStatusWaiting {
		// mark contact as being in that flow
		rt.DB.MustExec(`UPDATE contacts_contact SET current_session_uuid = $2, current_flow_uuid = $3 WHERE id = $1`, contact.ID, sessionUUID, flow.UUID)

		// add expiration fire
		testdb.InsertContactFire(t, rt, testdb.Org1, contact, models.ContactFireTypeSessionExpiration, "", time.Now().Add(10*time.Minute), sessionUUID)
	}

	return sessionUUID, runUUID
}

func assertSessionAndRunStatus(t *testing.T, rt *runtime.Runtime, sessionUUID core.SessionUUID, status models.SessionStatus) {
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Columns(map[string]any{"status": string(status)})
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowrun WHERE session_uuid = $1`, sessionUUID).Columns(map[string]any{"status": string(status)})
}

func TestCurrentRun(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "../runner/testdata/service_requests.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	// a session suspended at a service request is in the run making it
	_, suspended, _ := test.NewSessionBuilder().WithAssets(oa.SessionAssets()).WithFlow(flow.UUID).
		WithContact(testdb.Bob.UUID, core.ContactID(testdb.Bob.ID), "Bob", "eng", "").KeepSuspended().MustBuild()
	require.Equal(t, flows.SessionStatusSuspended, suspended.Status())
	assert.Equal(t, suspended.Runs()[0], models.CurrentRun(suspended))

	// a waiting session is in its waiting run
	_, waiting, _ := test.NewSessionBuilder().WithAssets(oa.SessionAssets()).WithFlow(flow.UUID).
		WithContact(testdb.Bob.UUID, core.ContactID(testdb.Bob.ID), "Bob", "eng", "").MustBuild()
	require.Equal(t, flows.SessionStatusWaiting, waiting.Status())
	assert.Equal(t, waiting.Runs()[0], models.CurrentRun(waiting))

	// and an ended session isn't in one
	sprint, err := waiting.Resume(ctx, resumes.NewMsg(events.NewMsgReceived(core.NewMsgIn("", nil, "hello", nil, "", nil), "", "")))
	require.NoError(t, err)
	ended, _, err := test.MakeRequests(ctx, waiting, sprint)
	require.NoError(t, err)
	require.Equal(t, flows.SessionStatusCompleted, ended.Status())
	assert.Nil(t, models.CurrentRun(ended))
}
