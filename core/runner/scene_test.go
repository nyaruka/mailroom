package runner_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/aws/dynamo/dyntest"
	"github.com/nyaruka/gocommon/centrifugo"
	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/i18n"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/random"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/modifiers"
	"github.com/nyaruka/goflow/flows/resumes"
	"github.com/nyaruka/goflow/flows/triggers"
	"github.com/nyaruka/goflow/test"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/core/runner/hooks"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/nyaruka/vkutil/assertvk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionCreationAndUpdating(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	dates.SetNowFunc(dates.NewSequentialNow(time.Date(2025, 2, 25, 16, 45, 0, 0, time.UTC), time.Second))
	random.SetGenerator(random.NewSeededGenerator(123))

	defer dates.SetNowFunc(time.Now)
	defer random.SetGenerator(random.DefaultGenerator)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/session_test_flows.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	trig := triggers.NewBuilder(flow.Reference()).Manual().Build()
	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Bob, testdb.Dan}, trig)
	scBob, scDan := scenes[0], scenes[1]

	assert.Equal(t, time.Minute*5, scBob.WaitTimeout)    // Bob's messages are being sent via courier
	assert.Equal(t, time.Duration(0), scDan.WaitTimeout) // Dan's messages are being sent via Android

	// check sessions and runs in database
	assertdb.Query(t, rt.DB, `SELECT contact_uuid::text, status, session_type, current_flow_uuid::text, ended_on FROM flows_flowsession WHERE uuid = $1`, scBob.SessionUUID()).
		Columns(map[string]any{
			"contact_uuid": string(testdb.Bob.UUID), "status": "W", "session_type": "M", "current_flow_uuid": string(flow.UUID), "ended_on": nil,
		})
	assertdb.Query(t, rt.DB, `SELECT contact_uuid::text, status, session_type, current_flow_uuid::text, ended_on FROM flows_flowsession WHERE uuid = $1`, scDan.SessionUUID()).
		Columns(map[string]any{
			"contact_uuid": string(testdb.Dan.UUID), "status": "W", "session_type": "M", "current_flow_uuid": string(flow.UUID), "ended_on": nil,
		})

	assertdb.Query(t, rt.DB, `SELECT contact_id, status, responded, current_node_uuid::text FROM flows_flowrun WHERE session_uuid = $1`, scBob.SessionUUID()).
		Columns(map[string]any{
			"contact_id": int64(testdb.Bob.ID), "status": "W", "responded": false, "current_node_uuid": "cbff02b0-cd93-481d-a430-b335ab66779e",
		})
	assertdb.Query(t, rt.DB, `SELECT contact_id, status, responded, current_node_uuid::text FROM flows_flowrun WHERE session_uuid = $1`, scDan.SessionUUID()).
		Columns(map[string]any{
			"contact_id": int64(testdb.Dan.ID), "status": "W", "responded": false, "current_node_uuid": "cbff02b0-cd93-481d-a430-b335ab66779e",
		})

	// check events were persisted to DynamoDB
	rt.Dynamo.History.Flush()
	dyntest.AssertCount(t, rt.Dynamo.History.Client(), rt.Dynamo.History.Table(), 6)

	testsuite.AssertContactFires(t, rt, testdb.Bob.ID, map[string]time.Time{
		fmt.Sprintf("E:%s", scBob.Session.UUID()): time.Date(2025, 2, 25, 16, 55, 10, 0, time.UTC), // 10 minutes in future
		fmt.Sprintf("S:%s", scBob.Session.UUID()): time.Date(2025, 3, 28, 13, 12, 19, 0, time.UTC), // 30 days + rand(1 - 24 hours) in future
	})
	testsuite.AssertContactFires(t, rt, testdb.Dan.ID, map[string]time.Time{
		fmt.Sprintf("T:%s", scDan.Session.UUID()): time.Date(2025, 2, 25, 16, 50, 30, 0, time.UTC), // 5 minutes in future
		fmt.Sprintf("E:%s", scDan.Session.UUID()): time.Date(2025, 2, 25, 16, 55, 25, 0, time.UTC), // 10 minutes in future
		fmt.Sprintf("S:%s", scDan.Session.UUID()): time.Date(2025, 3, 28, 2, 41, 9, 0, time.UTC),   // 30 days + rand(1 - 24 hours) in future
	})

	scene := testsuite.ResumeSession(t, rt, oa, testdb.Bob, "no")

	assert.Equal(t, time.Duration(0), scene.WaitTimeout) // wait doesn't have a timeout

	// check session and run in database
	assertdb.Query(t, rt.DB, `SELECT contact_uuid::text, status, session_type, current_flow_uuid::text, ended_on FROM flows_flowsession WHERE uuid = $1`, scBob.SessionUUID()).
		Columns(map[string]any{
			"contact_uuid": string(testdb.Bob.UUID), "status": "W", "session_type": "M", "current_flow_uuid": string(flow.UUID), "ended_on": nil,
		})

	assertdb.Query(t, rt.DB, `SELECT contact_id, status, responded, current_node_uuid::text FROM flows_flowrun WHERE session_uuid = $1`, scBob.SessionUUID()).
		Columns(map[string]any{
			"contact_id": int64(testdb.Bob.ID), "status": "W", "responded": true, "current_node_uuid": "bd8de388-811e-4116-ab41-8c2260d5514e",
		})

	// check we have a new contact fire for wait expiration but not timeout (wait doesn't have a timeout)
	testsuite.AssertContactFires(t, rt, testdb.Bob.ID, map[string]time.Time{
		fmt.Sprintf("E:%s", scBob.Session.UUID()): time.Date(2025, 2, 25, 16, 55, 44, 0, time.UTC), // updated
		fmt.Sprintf("S:%s", scBob.Session.UUID()): time.Date(2025, 3, 28, 13, 12, 19, 0, time.UTC), // unchanged
	})

	scene = testsuite.ResumeSession(t, rt, oa, testdb.Bob, "yes")

	assert.Equal(t, flows.SessionStatusCompleted, scene.Session.Status())
	assert.Equal(t, time.Duration(0), scene.WaitTimeout) // flow has ended

	// check session and run in database
	assertdb.Query(t, rt.DB, `SELECT status, session_type, current_flow_uuid::text FROM flows_flowsession WHERE uuid = $1`, scBob.SessionUUID()).
		Columns(map[string]any{"status": "C", "session_type": "M", "current_flow_uuid": nil})

	assertdb.Query(t, rt.DB, `SELECT contact_id, status, responded, current_node_uuid::text FROM flows_flowrun WHERE session_uuid = $1`, scBob.SessionUUID()).
		Columns(map[string]any{
			"contact_id": int64(testdb.Bob.ID), "status": "C", "responded": true, "current_node_uuid": nil,
		})

	// check we have no contact fires
	testsuite.AssertContactFires(t, rt, testdb.Bob.ID, map[string]time.Time{})
}

func TestSingleSprintSession(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/session_test_flows.json")
	flow := testFlows[1]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	trig := triggers.NewBuilder(flow.Reference()).Manual().Build()
	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Bob}, trig)

	// check session and run in database
	assertdb.Query(t, rt.DB, `SELECT status, session_type, current_flow_uuid FROM flows_flowsession WHERE uuid = $1`, scenes[0].SessionUUID()).
		Columns(map[string]any{"status": "C", "session_type": "M", "current_flow_uuid": nil})

	assertdb.Query(t, rt.DB, `SELECT contact_id, status, responded, current_node_uuid::text FROM flows_flowrun WHERE session_uuid = $1`, scenes[0].SessionUUID()).
		Columns(map[string]any{
			"contact_id": int64(testdb.Bob.ID), "status": "C", "responded": false, "current_node_uuid": nil,
		})

	// run exited in its final sprint but its full path should still have been written to the database
	assertdb.Query(t, rt.DB, `SELECT array_to_string(path_nodes, ','), array_length(path_times, 1) FROM flows_flowrun WHERE session_uuid = $1`, scenes[0].SessionUUID()).
		Columns(map[string]any{"array_to_string": "7e5c2d93-dfcd-4531-8048-8ec7aa5f6cd6", "array_length": int64(1)})

	// but the session output should have been compacted so the exited run has no path
	outputRuns := readSessionOutputRuns(t, rt, scenes[0].SessionUUID())
	assert.Len(t, outputRuns, 1)
	assert.NotContains(t, outputRuns[0], "path")
	assert.NotContains(t, outputRuns[0], "locals")
	assert.NotContains(t, outputRuns[0], "webhook")

	// check we have no contact fires
	testsuite.AssertContactFires(t, rt, testdb.Bob.ID, map[string]time.Time{})
}

// reads the stored output of the given session and returns its runs as raw JSON maps
func readSessionOutputRuns(t *testing.T, rt *runtime.Runtime, sessionUUID core.SessionUUID) []map[string]json.RawMessage {
	var output string
	err := rt.DB.Get(&output, `SELECT output FROM flows_flowsession WHERE uuid = $1`, sessionUUID)
	require.NoError(t, err)

	envelope := struct {
		Runs []map[string]json.RawMessage `json:"runs"`
	}{}
	require.NoError(t, json.Unmarshal([]byte(output), &envelope))
	return envelope.Runs
}

func TestSessionWithSubflows(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	dates.SetNowFunc(dates.NewSequentialNow(time.Date(2025, 2, 25, 16, 45, 0, 0, time.UTC), time.Second))
	random.SetGenerator(random.NewSeededGenerator(123))

	defer dates.SetNowFunc(time.Now)
	defer random.SetGenerator(random.DefaultGenerator)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/session_test_flows.json")
	parent, child := testFlows[2], testFlows[3]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	startID := testdb.InsertFlowStart(t, rt, testdb.Org1, testdb.Admin, parent, []*testdb.Contact{testdb.Ann})

	mc, contact, _ := testdb.Ann.Load(t, rt, oa)
	scene := runner.NewScene(mc, contact)
	scene.StartID = startID

	err = scene.StartSession(ctx, rt, oa, triggers.NewBuilder(parent.Reference()).Manual().Build(), true)
	require.NoError(t, err)
	err = scene.Commit(ctx, rt, oa)
	require.NoError(t, err)

	assert.Equal(t, time.Duration(0), scene.WaitTimeout) // no timeout on wait

	// check session amd runs in the db
	assertdb.Query(t, rt.DB, `SELECT status, session_type, current_flow_uuid::text, ended_on FROM flows_flowsession WHERE uuid = $1`, scene.SessionUUID()).
		Columns(map[string]any{
			"status": "W", "session_type": "M", "current_flow_uuid": string(child.UUID), "ended_on": nil,
		})

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun WHERE session_uuid = $1`, scene.SessionUUID()).Returns(2)
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowrun WHERE session_uuid = $1 AND start_id IS NOT NULL`, scene.SessionUUID()).
		Columns(map[string]any{"status": "A"})
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowrun WHERE session_uuid = $1 AND start_id IS NULL`, scene.SessionUUID()).
		Columns(map[string]any{"status": "W"})

	// neither run has exited so both should still have their paths in the session output
	outputRuns := readSessionOutputRuns(t, rt, scene.SessionUUID())
	assert.Len(t, outputRuns, 2)
	assert.Contains(t, outputRuns[0], "path")
	assert.Contains(t, outputRuns[1], "path")

	// check we have a contact fire for wait expiration but not timeout
	testsuite.AssertContactFires(t, rt, testdb.Ann.ID, map[string]time.Time{
		fmt.Sprintf("E:%s", scene.Session.UUID()): time.Date(2025, 2, 25, 16, 55, 16, 0, time.UTC), // 10 minutes in future
		fmt.Sprintf("S:%s", scene.Session.UUID()): time.Date(2025, 3, 28, 13, 12, 19, 0, time.UTC), // 30 days + rand(1 - 24 hours) in future
	})

	mc, contact, _ = testdb.Ann.Load(t, rt, oa)
	modelSession, err := models.GetContactWaitingSession(ctx, rt, oa, mc)
	require.NoError(t, err)
	assert.Equal(t, scene.Session.UUID(), modelSession.UUID)
	assert.Equal(t, child.UUID, modelSession.CurrentFlowUUID)

	msg2 := core.NewMsgIn(testdb.Ann.URN, nil, "yes", nil, "", nil)
	scene = runner.NewScene(mc, contact)

	err = scene.ResumeSession(ctx, rt, oa, modelSession, resumes.NewMsg(events.NewMsgReceived(msg2, "", "")))
	require.NoError(t, err)
	err = scene.Commit(ctx, rt, oa)
	require.NoError(t, err)

	assert.Equal(t, flows.SessionStatusCompleted, scene.Session.Status())
	assert.Equal(t, time.Duration(0), scene.WaitTimeout) // flow has ended

	// both runs exited in their final sprint but their full paths should still have been written to the database
	assertdb.Query(t, rt.DB, `SELECT array_to_string(path_nodes, ','), array_length(path_times, 1) FROM flows_flowrun WHERE session_uuid = $1 AND start_id IS NOT NULL`, scene.SessionUUID()).
		Columns(map[string]any{
			"array_to_string": "69710037-4f39-495a-91b2-2eae89ca69f0,ef926afe-d42a-4d5b-8867-9dbfaeb5f176,2886a2a0-ad95-4811-81ed-f955c8e6f239",
			"array_length":    int64(3),
		})
	assertdb.Query(t, rt.DB, `SELECT array_to_string(path_nodes, ','), array_length(path_times, 1) FROM flows_flowrun WHERE session_uuid = $1 AND start_id IS NULL`, scene.SessionUUID()).
		Columns(map[string]any{
			"array_to_string": "7525b836-b61c-4fbb-9b89-8539d75d7304,03068be2-4748-48e5-b19b-228b5412ebd5",
			"array_length":    int64(2),
		})

	// but the session output should have been compacted so the exited runs have no paths
	outputRuns = readSessionOutputRuns(t, rt, scene.SessionUUID())
	assert.Len(t, outputRuns, 2)
	for _, r := range outputRuns {
		assert.NotContains(t, r, "path")
		assert.NotContains(t, r, "locals")
		assert.NotContains(t, r, "webhook")
	}

	// check we have no contact fires for wait expiration or timeout
	testsuite.AssertContactFires(t, rt, testdb.Ann.ID, map[string]time.Time{})
}

func TestBulkCommitPublishesEvents(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/session_test_flows.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	vc := rt.VK.Get()
	defer vc.Close()

	// someone is watching Ann's history socket
	socket := models.HistorySocket(testdb.Ann.UUID)
	_, err = vc.Do("SET", centrifugo.SubscriptionKey(socket), "1")
	require.NoError(t, err)

	trig := triggers.NewBuilder(flow.Reference()).Manual().Build()
	testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, trig)

	// the subscribed socket received the persisted events plus the ephemeral contact_flow_changed
	sent := testsuite.CentrifugoHistory(t, rt, socket)
	types := make([]string, len(sent))
	for i, data := range sent {
		var decoded map[string]any
		require.NoError(t, json.Unmarshal(data, &decoded))
		types[i] = decoded["type"].(string)
	}
	assert.Contains(t, types, "contact_flow_changed")

	// but ephemeral events are never persisted
	rt.Dynamo.History.Flush()
	ephemeral := 0
	for _, tp := range types {
		if tp == "contact_flow_changed" || tp == "contact_last_seen_changed" {
			ephemeral++
		}
	}
	dyntest.AssertCount(t, rt.Dynamo.History.Client(), rt.Dynamo.History.Table(), len(types)-ephemeral)

	// helper returning the contact_flow_changed events published since the last call
	seen := len(sent)
	flowChanges := func() []map[string]any {
		sent := testsuite.CentrifugoHistory(t, rt, socket)
		changes := []map[string]any{}
		for _, data := range sent[seen:] {
			var decoded map[string]any
			require.NoError(t, json.Unmarshal(data, &decoded))
			if decoded["type"] == "contact_flow_changed" {
				changes = append(changes, decoded)
			}
		}
		seen = len(sent)
		return changes
	}

	// answering the first question keeps the contact in the same flow so no new contact_flow_changed
	testsuite.ResumeSession(t, rt, oa, testdb.Ann, "yes")
	assert.Len(t, flowChanges(), 0)

	// answering the second question completes the session, publishing a contact_flow_changed with no flow
	testsuite.ResumeSession(t, rt, oa, testdb.Ann, "yes")
	changes := flowChanges()
	require.Len(t, changes, 1)
	assert.Nil(t, changes[0]["flow"])

	// restarting the contact in the flow publishes a contact_flow_changed with that flow
	testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, trig)
	changes = flowChanges()
	require.Len(t, changes, 1)
	assert.Equal(t, map[string]any{"uuid": string(flow.UUID), "name": "Two Questions"}, changes[0]["flow"])

	// interrupting the session publishes a contact_flow_changed with no flow
	_, _, err = runner.InterruptWithLock(ctx, rt, oa, []models.ContactID{testdb.Ann.ID}, nil, flows.SessionStatusInterrupted)
	require.NoError(t, err)
	changes = flowChanges()
	require.Len(t, changes, 1)
	assert.Nil(t, changes[0]["flow"])
}

func TestBulkCommitPublishesNotifications(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	vc := rt.VK.Get()
	defer vc.Close()

	// only the editor is watching their notifications socket
	adminSocket := fmt.Sprintf("notifications:%s:%s", testdb.Org1.UUID, testdb.Admin.UUID)
	editorSocket := fmt.Sprintf("notifications:%s:%s", testdb.Org1.UUID, testdb.Editor.UUID)
	_, err = vc.Do("SET", centrifugo.SubscriptionKey(editorSocket), "1")
	require.NoError(t, err)

	// commit a scene that creates a tickets:opened notification for each of the admin and editor, attaching them the
	// same way the ticket-opened handler does
	mc, contact, _ := testdb.Ann.Load(t, rt, oa)
	scene := runner.NewScene(mc, contact)
	scene.AttachPreCommitHook(hooks.InsertNotifications, models.NewTicketsOpenedNotification(oa.OrgID(), testdb.Admin.ID))
	scene.AttachPreCommitHook(hooks.InsertNotifications, models.NewTicketsOpenedNotification(oa.OrgID(), testdb.Editor.ID))

	_, err = runner.BulkCommit(ctx, rt, oa, []*runner.Scene{scene})
	require.NoError(t, err)

	// both notifications were persisted
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM notifications_notification WHERE notification_type = 'tickets:opened'`).Returns(2)

	// the admin isn't watching, so nothing was published to their socket
	assert.Empty(t, testsuite.CentrifugoHistory(t, rt, adminSocket))

	// but the editor's subscribed socket received the realtime publish, as the same JSON the API serves
	sent := testsuite.CentrifugoHistory(t, rt, editorSocket)
	require.Len(t, sent, 1)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(sent[0], &decoded))
	assert.Equal(t, "tickets:opened", decoded["type"])
	assert.Equal(t, false, decoded["is_seen"])
}

func TestBulkCommitPublishesFlowActivity(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/session_test_flows.json")
	other, parent, child := testFlows[1], testFlows[2], testFlows[3]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	vc := rt.VK.Get()
	defer vc.Close()

	// all three flows are open in editors
	parentSocket := models.FlowSocket(parent.UUID)
	childSocket := models.FlowSocket(child.UUID)
	otherSocket := models.FlowSocket(other.UUID)
	for _, s := range []string{parentSocket, childSocket, otherSocket} {
		_, err = vc.Do("SET", centrifugo.SubscriptionKey(s), "1")
		require.NoError(t, err)
	}

	// start two contacts in a flow that enters a subflow, committed as a single batch
	trig := triggers.NewBuilder(parent.Reference()).Manual().Build()
	testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Bob, testdb.Cat}, trig)

	// both scenes' segments in the parent collapse to a single activity ping on its socket
	parentSent := testsuite.CentrifugoHistory(t, rt, parentSocket)
	require.Len(t, parentSent, 1)
	assert.JSONEq(t, `{"type": "activity"}`, string(parentSent[0]))

	// and traversing into the subflow pinged its socket too, again just once
	childSent := testsuite.CentrifugoHistory(t, rt, childSocket)
	require.Len(t, childSent, 1)
	assert.JSONEq(t, `{"type": "activity"}`, string(childSent[0]))

	// while the untraversed flow's socket got nothing
	assert.Empty(t, testsuite.CentrifugoHistory(t, rt, otherSocket))
}

func TestBulkCommitPublishesTicketsChanged(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	vc := rt.VK.Get()
	defer vc.Close()

	// someone has the tickets page open
	socket := models.OrgTicketsSocket(oa.Org().UUID())
	_, err = vc.Do("SET", centrifugo.SubscriptionKey(socket), "1")
	require.NoError(t, err)

	topic := oa.SessionAssets().Topics().Get(testdb.DefaultTopic.UUID)

	// a change that touches no ticket publishes nothing
	scenes, err := runner.CreateScenes(ctx, rt, oa, []models.ContactID{testdb.Bob.ID}, nil)
	require.NoError(t, err)
	require.NoError(t, scenes[0].ApplyModifier(ctx, rt, oa, modifiers.NewName("Robert"), testdb.Admin.ID, ""))
	_, err = runner.BulkCommit(ctx, rt, oa, scenes)
	require.NoError(t, err)
	assert.Empty(t, testsuite.CentrifugoHistory(t, rt, socket))

	// opening tickets for two contacts in a single batch publishes a single tickets_changed
	scenes, err = runner.CreateScenes(ctx, rt, oa, []models.ContactID{testdb.Bob.ID, testdb.Cat.ID}, nil)
	require.NoError(t, err)
	for _, scene := range scenes {
		require.NoError(t, scene.ApplyModifier(ctx, rt, oa, modifiers.NewTicketOpen(topic, nil, ""), testdb.Admin.ID, ""))
	}
	_, err = runner.BulkCommit(ctx, rt, oa, scenes)
	require.NoError(t, err)

	// naming both of the opened tickets
	lastTicket := func(s *runner.Scene) core.TicketUUID {
		tickets := s.DBContact.Tickets()
		return tickets[len(tickets)-1].UUID
	}
	bobTicket, catTicket := lastTicket(scenes[0]), lastTicket(scenes[1])

	sent := testsuite.CentrifugoHistory(t, rt, socket)
	require.Len(t, sent, 1)

	var event struct {
		Type    string            `json:"type"`
		Tickets []core.TicketUUID `json:"tickets"`
	}
	require.NoError(t, json.Unmarshal(sent[0], &event))
	assert.Equal(t, "tickets_changed", event.Type)
	assert.ElementsMatch(t, []core.TicketUUID{bobTicket, catTicket}, event.Tickets)
}

func TestSessionFailedStart(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	dates.SetNowFunc(dates.NewSequentialNow(time.Date(2025, 2, 25, 16, 45, 0, 0, time.UTC), time.Second))
	random.SetGenerator(random.NewSeededGenerator(123))

	defer dates.SetNowFunc(time.Now)
	defer random.SetGenerator(random.DefaultGenerator)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/ping_pong.json")
	ping, pong := testFlows[0], testFlows[1]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	trig := triggers.NewBuilder(ping.Reference()).Manual().Build()
	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, trig)

	assert.Equal(t, flows.SessionStatusFailed, scenes[0].Session.Status())
	assert.Len(t, scenes[0].Session.Runs(), 250)

	// check session in database
	assertdb.Query(t, rt.DB, `SELECT status, session_type, current_flow_uuid FROM flows_flowsession`).
		Columns(map[string]any{"status": "F", "session_type": "M", "current_flow_uuid": nil})
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowsession WHERE ended_on IS NOT NULL`).Returns(1)

	// check the state of all the created runs
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun`).Returns(250)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun WHERE flow_id = $1`, ping.ID).Returns(125)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun WHERE flow_id = $1`, pong.ID).Returns(125)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun WHERE status = 'F' AND exited_on IS NOT NULL`).Returns(250)

	assertFlowStatusTallies(t, rt, ping.ID, map[models.RunStatus]int{"F": 125})
	assertFlowStatusTallies(t, rt, pong.ID, map[models.RunStatus]int{"F": 125})
	assertFlowRunsStartedTallies(t, rt, ping.ID, map[string]int{"2025-02-25": 125})
	assertFlowRunsStartedTallies(t, rt, pong.ID, map[string]int{"2025-02-25": 125})

	// check the contact
	assertdb.Query(t, rt.DB, `SELECT current_session_uuid, current_flow_uuid FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Columns(map[string]any{
		"current_session_uuid": nil, "current_flow_uuid": nil,
	})

	assert.Equal(t, []string{"failure"}, testsuite.GetHistoryEventTypes(t, rt, false, time.Time{})[testdb.Ann.UUID])
}

func TestFlowStats(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	defer dates.SetNowFunc(time.Now)
	dates.SetNowFunc(dates.NewSequentialNow(time.Date(2025, 2, 25, 16, 45, 0, 0, time.UTC), time.Second))

	defer random.SetGenerator(random.DefaultGenerator)
	random.SetGenerator(random.NewSeededGenerator(123))

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/flow_stats_test.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	trig := triggers.NewBuilder(flow.Reference()).Manual().Build()
	testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Bob, testdb.Dan, testdb.Cat}, trig)

	// should have no result counts yet
	assertdb.Query(t, rt.DB, "SELECT count(*) FROM flows_flowresultcount").Returns(0)

	assertFlowNodeTallies(t, rt, flow.ID, map[core.NodeUUID]int{"072b95b3-61c3-4e0e-8dd1-eb7481083f94": 3})
	assertFlowStatusTallies(t, rt, flow.ID, map[models.RunStatus]int{"W": 3})
	assertFlowRunsStartedTallies(t, rt, flow.ID, map[string]int{"2025-02-25": 3})
	assertFlowSegmentTallies(t, rt, flow.ID, map[string]any{
		"segment:X9LlNwU0TBKEJb74evCdRgcrlbNhw04OjdHrdIEIP5Q": 3,
	})
	assertFlowResultCounts(t, rt, flow.ID, map[string]int{})

	assertvk.Keys(t, vc, "recent_contacts:*", []string{
		"recent_contacts:5fd2e537-0534-4c12-8425-bef87af09d46:072b95b3-61c3-4e0e-8dd1-eb7481083f94", // "what's your fav color" -> color split
	})

	// all 3 contacts went from first msg to the color split - no operands recorded for this segment
	assertvk.ZRange(t, vc, "recent_contacts:5fd2e537-0534-4c12-8425-bef87af09d46:072b95b3-61c3-4e0e-8dd1-eb7481083f94", 0, -1,
		[]string{"GTMx3lXL/f|10001|", "olWKCThhRw|10003|", "rXq9q//T/j|10002|"},
	)

	testsuite.ResumeSession(t, rt, oa, testdb.Bob, "blue")
	testsuite.ResumeSession(t, rt, oa, testdb.Dan, "BLUE")
	testsuite.ResumeSession(t, rt, oa, testdb.Cat, "teal")

	assertFlowNodeTallies(t, rt, flow.ID, map[core.NodeUUID]int{"072b95b3-61c3-4e0e-8dd1-eb7481083f94": 1})
	assertFlowStatusTallies(t, rt, flow.ID, map[models.RunStatus]int{"C": 2, "W": 1})
	assertFlowRunsStartedTallies(t, rt, flow.ID, map[string]int{"2025-02-25": 3})
	assertFlowSegmentTallies(t, rt, flow.ID, map[string]any{
		"segment:X9LlNwU0TBKEJb74evCdRgcrlbNhw04OjdHrdIEIP5Q": 3, // "what's your fav color" -> color split
		"segment:wC_DujaaTIebxMOzdr2m0le1DTMrWkcmgt6YSMYe_24": 2, // color split :: Blue exit -> next node
		"segment:6mw43BHiRhafPld-RHZdRIcS22sl_0eJiSxYHyTu65U": 1, // color split :: Other exit -> next node
		"segment:K2mCGIflSriSLuZfkdEsEIjYvwBRzk5equhPlXoHYaA": 2, // split by expression :: Other exit -> next node
		"segment:Ck8uqcR_TpyiQomuWzjWeQcrlbNhw04OjdHrdIEIP5Q": 1, // "sorry I don't know that color" -> color split
		"segment:l81Ezt7CThmMok4g21HcCA4f4HJvA08pmKp77b6TDas": 2, // "X is a great color" -> split by expression
		"segment:YU50UeC9Q9mzFyre08jXkKHmSduR4EfEqxTroNFHURY": 2, // "you have X tickets" -> group split
	})
	assertFlowResultCounts(t, rt, flow.ID, map[string]int{"color/Blue": 2, "color/Other": 1})

	testsuite.ResumeSession(t, rt, oa, testdb.Cat, "azure")

	assertFlowNodeTallies(t, rt, flow.ID, map[core.NodeUUID]int{"072b95b3-61c3-4e0e-8dd1-eb7481083f94": 1})
	assertFlowStatusTallies(t, rt, flow.ID, map[models.RunStatus]int{"C": 2, "W": 1})
	assertFlowRunsStartedTallies(t, rt, flow.ID, map[string]int{"2025-02-25": 3})
	assertFlowSegmentTallies(t, rt, flow.ID, map[string]any{
		"segment:X9LlNwU0TBKEJb74evCdRgcrlbNhw04OjdHrdIEIP5Q": 3, // "what's your fav color" -> color split
		"segment:wC_DujaaTIebxMOzdr2m0le1DTMrWkcmgt6YSMYe_24": 2, // color split :: Blue exit -> next node
		"segment:6mw43BHiRhafPld-RHZdRIcS22sl_0eJiSxYHyTu65U": 2, // color split :: Other exit -> next node
		"segment:K2mCGIflSriSLuZfkdEsEIjYvwBRzk5equhPlXoHYaA": 2, // split by expression :: Other exit -> next node
		"segment:Ck8uqcR_TpyiQomuWzjWeQcrlbNhw04OjdHrdIEIP5Q": 2, // "sorry I don't know that color" -> color split
		"segment:l81Ezt7CThmMok4g21HcCA4f4HJvA08pmKp77b6TDas": 2, // "X is a great color" -> split by expression
		"segment:YU50UeC9Q9mzFyre08jXkKHmSduR4EfEqxTroNFHURY": 2, // "you have X tickets" -> group split
	})
	assertFlowResultCounts(t, rt, flow.ID, map[string]int{"color/Blue": 2, "color/Other": 1})

	assertvk.Keys(t, vc, "recent_contacts:*", []string{
		"recent_contacts:5fd2e537-0534-4c12-8425-bef87af09d46:072b95b3-61c3-4e0e-8dd1-eb7481083f94", // "what's your fav color" -> color split
		"recent_contacts:c02fc3ba-369a-4c87-9bc4-c3b376bda6d2:57b50d33-2b5a-4726-82de-9848c61eff6e", // color split :: Blue exit -> next node
		"recent_contacts:ea6c38dc-11e2-4616-9f3e-577e44765d44:8712db6b-25ff-4789-892c-581f24eeeb95", // color split :: Other exit -> next node
		"recent_contacts:2b698218-87e5-4ab8-922e-e65f91d12c10:88d8bf00-51ce-4e5e-aae8-4f957a0761a0", // split by expression :: Other exit -> next node
		"recent_contacts:0a4f2ea9-c47f-4e9c-a242-89ae5b38d679:072b95b3-61c3-4e0e-8dd1-eb7481083f94", // "sorry I don't know that color" -> color split
		"recent_contacts:97cd44ce-dec2-4e19-8ca2-4e20db51dc08:0e1fe072-6f03-4f29-98aa-7bedbe930dab", // "X is a great color" -> split by expression
		"recent_contacts:614e7451-e0bd-43d9-b317-2aded3c8d790:a1e649db-91e0-47c4-ab14-eba0d1475116", // "you have X tickets" -> group split
	})

	// check recent operands for color split :: Blue exit -> next node
	assertvk.ZRange(t, vc, "recent_contacts:c02fc3ba-369a-4c87-9bc4-c3b376bda6d2:57b50d33-2b5a-4726-82de-9848c61eff6e", 0, -1,
		[]string{"rMHV0HyTSf|10001|blue", "KijgYoWRmT|10003|BLUE"},
	)

	// check recent operands for color split :: Other exit -> next node
	assertvk.ZRange(t, vc, "recent_contacts:ea6c38dc-11e2-4616-9f3e-577e44765d44:8712db6b-25ff-4789-892c-581f24eeeb95", 0, -1,
		[]string{"lgugY4Zd6F|10002|teal", "Cd/nNWeyjN|10002|azure"},
	)

	// check recent operands for split by expression :: Other exit -> next node
	assertvk.ZRange(t, vc, "recent_contacts:2b698218-87e5-4ab8-922e-e65f91d12c10:88d8bf00-51ce-4e5e-aae8-4f957a0761a0", 0, -1,
		[]string{"MNVFZUfmz8|10001|0", "jNgwl/7786|10003|0"},
	)

	testsuite.ResumeSession(t, rt, oa, testdb.Cat, "blue")

	assertFlowResultCounts(t, rt, flow.ID, map[string]int{"color/Blue": 3, "color/Other": 0})

	assertFlowNodeTallies(t, rt, flow.ID, map[core.NodeUUID]int{})
	assertFlowStatusTallies(t, rt, flow.ID, map[models.RunStatus]int{"C": 3})
	assertFlowRunsStartedTallies(t, rt, flow.ID, map[string]int{"2025-02-25": 3})

	// a new session on a later day is counted on that day
	dates.SetNowFunc(dates.NewSequentialNow(time.Date(2025, 2, 26, 9, 0, 0, 0, time.UTC), time.Second))

	// a new session puts Ann on a node, and interrupting her takes her off it again
	testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, trig)

	assertFlowNodeTallies(t, rt, flow.ID, map[core.NodeUUID]int{"072b95b3-61c3-4e0e-8dd1-eb7481083f94": 1})
	assertFlowStatusTallies(t, rt, flow.ID, map[models.RunStatus]int{"C": 3, "W": 1})
	assertFlowRunsStartedTallies(t, rt, flow.ID, map[string]int{"2025-02-25": 3, "2025-02-26": 1})

	_, _, err = runner.InterruptWithLock(ctx, rt, oa, []models.ContactID{testdb.Ann.ID}, nil, flows.SessionStatusInterrupted)
	require.NoError(t, err)

	assertFlowNodeTallies(t, rt, flow.ID, map[core.NodeUUID]int{})
	assertFlowStatusTallies(t, rt, flow.ID, map[models.RunStatus]int{"C": 3, "I": 1})
	assertFlowRunsStartedTallies(t, rt, flow.ID, map[string]int{"2025-02-25": 3, "2025-02-26": 1})
}

func TestResumeSession(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshOrg)
	require.NoError(t, err)

	flow, err := oa.FlowByID(testdb.Favorites.ID)
	require.NoError(t, err)

	trigger := triggers.NewBuilder(flow.Reference()).Manual().Build()
	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, trigger)
	sessionUUID := scenes[0].SessionUUID()

	assertdb.Query(t, rt.DB,
		`SELECT count(*) FROM flows_flowsession WHERE contact_uuid = $1 AND current_flow_uuid = $2
		 AND status = 'W' AND call_uuid IS NULL AND output IS NOT NULL`, testdb.Ann.UUID, flow.UUID()).Returns(1)

	assertdb.Query(t, rt.DB,
		`SELECT count(*) FROM flows_flowrun WHERE contact_id = $1 AND flow_id = $2
		 AND status = 'W' AND responded = FALSE AND org_id = 1`, testdb.Ann.ID, flow.ID()).Returns(1)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE contact_id = $1 AND direction = 'O' AND text like '%favorite color%'`, testdb.Ann.ID).Returns(1)

	tcs := []struct {
		input               string
		expectedStatus      models.SessionStatus
		expectedCurrentFlow any
		expectedRunStatus   models.RunStatus
		expectedNodeUUID    any
		expectedMsgOut      string
		expectedPathLength  int
	}{
		{ // 0
			input:               "Red",
			expectedStatus:      models.SessionStatusWaiting,
			expectedCurrentFlow: string(flow.UUID()),
			expectedRunStatus:   models.RunStatusWaiting,
			expectedNodeUUID:    "dfdda3da-bf5a-43d4-a81a-349bd51cc035",
			expectedMsgOut:      "Good choice, I like Red too! What is your favorite beer?",
			expectedPathLength:  4,
		},
		{ // 1
			input:               "Mutzig",
			expectedStatus:      models.SessionStatusWaiting,
			expectedCurrentFlow: string(flow.UUID()),
			expectedRunStatus:   models.RunStatusWaiting,
			expectedNodeUUID:    "65445d3d-25f9-490b-9649-0af057956e46",
			expectedMsgOut:      "Mmmmm... delicious Mutzig. If only they made red Mutzig! Lastly, what is your name?",
			expectedPathLength:  6,
		},
		{ // 2
			input:               "Luke",
			expectedStatus:      models.SessionStatusCompleted,
			expectedCurrentFlow: nil,
			expectedRunStatus:   models.RunStatusCompleted,
			expectedNodeUUID:    nil,
			expectedMsgOut:      "Thanks Luke, we are all done!",
			expectedPathLength:  7,
		},
	}

	for i, tc := range tcs {
		testsuite.ResumeSession(t, rt, oa, testdb.Ann, tc.input)

		assertdb.Query(t, rt.DB, `SELECT status, current_flow_uuid::text, call_uuid FROM flows_flowsession WHERE uuid = $1 AND output IS NOT NULL`, sessionUUID).
			Columns(map[string]any{
				"status": string(tc.expectedStatus), "current_flow_uuid": tc.expectedCurrentFlow, "call_uuid": nil,
			}, "%d: session mismatch", i)

		assertdb.Query(t, rt.DB, `SELECT status, responded, flow_id, current_node_uuid::text FROM flows_flowrun WHERE session_uuid = $1`, sessionUUID).
			Columns(map[string]any{
				"status": string(tc.expectedRunStatus), "responded": true, "flow_id": int64(flow.ID()), "current_node_uuid": tc.expectedNodeUUID,
			}, "%d: run mismatch", i)

		assertdb.Query(t, rt.DB, `SELECT text FROM msgs_msg WHERE contact_id = $1 AND direction = 'O' ORDER BY id DESC LIMIT 1`, testdb.Ann.ID).
			Columns(map[string]any{"text": string(tc.expectedMsgOut)}, "%d: msg out mismatch", i)
	}
}

func TestBroadcastWithLock(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	b1 := testdb.InsertBroadcast(t, rt, testdb.Org1, "0199877e-0ed2-790b-b474-35099cea401c", "eng", map[i18n.Language]string{"eng": "Hi", "spa": "Hola"}, models.NilScheduleID, []*testdb.Contact{testdb.Ann, testdb.Bob, testdb.Cat}, nil)

	bcast, err := models.GetBroadcastByID(ctx, rt.DB, b1.ID)
	require.NoError(t, err)

	defer test.MockUniverse()()

	batch1 := bcast.CreateBatch([]models.ContactID{testdb.Ann.ID, testdb.Bob.ID}, nil)
	batch2 := bcast.CreateBatch([]models.ContactID{testdb.Cat.ID}, nil)

	scenes, skipped, err := runner.BroadcastWithLock(ctx, rt, oa, bcast, batch1, models.StartModeBackground, nil)
	assert.NoError(t, err)
	assert.Len(t, scenes, 2)
	assert.Len(t, skipped, 0)

	test.AssertEqualJSON(t, []byte(`[
		{
			"Data": {
				"broadcast_uuid": "0199877e-0ed2-790b-b474-35099cea401c",
				"created_on": "2025-05-04T12:30:50.123456789Z",
				"msg": {
					"channel": {
						"name": "Twilio",
						"uuid": "74729f45-7f29-4868-9dc4-90e491e3c7d8"
					},
					"locale": "eng-US",
					"text": "Hi",
					"urn": "tel:+16055742222"
				},
				"type": "msg_created"
			},
			"OrgID": 1,
			"PK": "con#b699a406-7e44-49be-9f01-1a82893e8a10",
			"SK": "evt#01969b47-1523-76f8-98c7-1f0d5859f77e"
		},
		{
			"Data": {
				"broadcast_uuid": "0199877e-0ed2-790b-b474-35099cea401c",
				"created_on": "2025-05-04T12:30:47.123456789Z",
				"msg": {
					"channel": {
						"name": "Twilio",
						"uuid": "74729f45-7f29-4868-9dc4-90e491e3c7d8"
					},
					"locale": "eng-US",
					"text": "Hi",
					"urn": "tel:+16055741111"
				},
				"type": "msg_created"
			},
			"OrgID": 1,
			"PK": "con#a393abc0-283d-4c9b-a1b3-641a035c34bf",
			"SK": "evt#01969b47-096b-76f8-924e-9de1a11831b3"
		}
	]`), jsonx.MustMarshal(testsuite.GetHistoryItems(t, rt, false, time.Time{})))

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE broadcast_id = $1 AND created_by_id = $2`, bcast.ID, bcast.CreatedByID).Returns(2)

	scenes, skipped, err = runner.BroadcastWithLock(ctx, rt, oa, bcast, batch2, models.StartModeBackground, nil)
	assert.NoError(t, err)
	assert.Len(t, scenes, 1)
	assert.Len(t, skipped, 0)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE broadcast_id = $1 AND created_by_id = $2`, bcast.ID, bcast.CreatedByID).Returns(3)

	// create waiting sessions for Ann and Bob so we can test skip and interrupt modes
	testdb.InsertWaitingSession(t, rt, testdb.Org1, testdb.Ann, models.FlowTypeMessaging, nil, testdb.Favorites)
	testdb.InsertWaitingSession(t, rt, testdb.Org1, testdb.Bob, models.FlowTypeMessaging, nil, testdb.Favorites)

	// test skip mode: Ann and Bob have sessions so should be skipped, Cat should receive
	b2 := testdb.InsertBroadcast(t, rt, testdb.Org1, "0199877e-0ed2-790b-b474-35099cea401d", "eng", map[i18n.Language]string{"eng": "Skippable"}, models.NilScheduleID, []*testdb.Contact{testdb.Ann, testdb.Bob, testdb.Cat}, nil)
	bcast2, err := models.GetBroadcastByID(ctx, rt.DB, b2.ID)
	require.NoError(t, err)

	skipBatch := bcast2.CreateBatch([]models.ContactID{testdb.Ann.ID, testdb.Bob.ID, testdb.Cat.ID}, nil)
	scenes, skipped, err = runner.BroadcastWithLock(ctx, rt, oa, bcast2, skipBatch, models.StartModeSkip, nil)
	assert.NoError(t, err)
	assert.Len(t, skipped, 0) // all contacts were locked successfully
	assert.Len(t, scenes, 3)

	// Ann and Bob should have been skipped (no broadcast set), Cat should have received
	assert.Nil(t, scenes[0].Broadcast)    // Ann (10000) - has session, skipped
	assert.Nil(t, scenes[1].Broadcast)    // Bob (10001) - has session, skipped
	assert.NotNil(t, scenes[2].Broadcast) // Cat (10002) - no session, receives broadcast

	// only 1 new message created (for Cat)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE broadcast_id = $1`, bcast2.ID).Returns(1)

	// Ann and Bob should still be in their flow
	testsuite.AssertContactInFlow(t, rt, testdb.Ann, testdb.Favorites)
	testsuite.AssertContactInFlow(t, rt, testdb.Bob, testdb.Favorites)

	// test interrupt mode: Ann and Bob have sessions which should be interrupted, all should receive
	b3 := testdb.InsertBroadcast(t, rt, testdb.Org1, "0199877e-0ed2-790b-b474-35099cea401e", "eng", map[i18n.Language]string{"eng": "Interrupting"}, models.NilScheduleID, []*testdb.Contact{testdb.Ann, testdb.Bob, testdb.Cat}, nil)
	bcast3, err := models.GetBroadcastByID(ctx, rt.DB, b3.ID)
	require.NoError(t, err)

	intBatch := bcast3.CreateBatch([]models.ContactID{testdb.Ann.ID, testdb.Bob.ID, testdb.Cat.ID}, nil)
	scenes, skipped, err = runner.BroadcastWithLock(ctx, rt, oa, bcast3, intBatch, models.StartModeInterrupt, nil)
	assert.NoError(t, err)
	assert.Len(t, skipped, 0)
	assert.Len(t, scenes, 3)

	// all contacts should have received the broadcast
	assert.NotNil(t, scenes[0].Broadcast) // Ann
	assert.NotNil(t, scenes[1].Broadcast) // Bob
	assert.NotNil(t, scenes[2].Broadcast) // Cat

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE broadcast_id = $1`, bcast3.ID).Returns(3)

	// Ann and Bob's previous sessions should have been interrupted
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowsession WHERE contact_uuid = $1 AND status = 'I'`, testdb.Ann.UUID).Returns(1)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowsession WHERE contact_uuid = $1 AND status = 'I'`, testdb.Bob.UUID).Returns(1)
}

func assertFlowSegmentTallies(t *testing.T, rt *runtime.Runtime, flowID models.FlowID, expected map[string]any) {
	vc := rt.VK.Get()
	defer vc.Close()

	_, err := rt.Tallies.Flush(t.Context(), vc, models.NewTallyStore(rt.DB, rt.Tallies.KeyBase()), 100)
	require.NoError(t, err)

	assertdb.Query(t, rt.DB, `SELECT scope, count FROM flows_flowtally WHERE flow_id = $1 AND scope LIKE 'segment:%'`, flowID).Map(expected)
}

// assertFlowNodeTallies flushes tallies and asserts the flow's node tallies by node UUID
func assertFlowNodeTallies(t *testing.T, rt *runtime.Runtime, flowID models.FlowID, expected map[core.NodeUUID]int) {
	vc := rt.VK.Get()
	defer vc.Close()

	_, err := rt.Tallies.Flush(t.Context(), vc, models.NewTallyStore(rt.DB, rt.Tallies.KeyBase()), 100)
	require.NoError(t, err)

	expectedByScope := make(map[string]any, len(expected))
	for node, count := range expected {
		expectedByScope[models.FlowNodeTallyScope(node)] = int64(count)
	}

	assertdb.Query(t, rt.DB, `SELECT scope, count FROM flows_flowtally WHERE flow_id = $1 AND scope LIKE 'node:%'`, flowID).Map(expectedByScope)
}

// assertFlowStatusTallies flushes tallies and asserts the flow's status tallies by run status
func assertFlowStatusTallies(t *testing.T, rt *runtime.Runtime, flowID models.FlowID, expected map[models.RunStatus]int) {
	vc := rt.VK.Get()
	defer vc.Close()

	_, err := rt.Tallies.Flush(t.Context(), vc, models.NewTallyStore(rt.DB, rt.Tallies.KeyBase()), 100)
	require.NoError(t, err)

	expectedByScope := make(map[string]any, len(expected))
	for status, count := range expected {
		expectedByScope[models.FlowStatusTallyScope(status)] = int64(count)
	}

	assertdb.Query(t, rt.DB, `SELECT scope, count FROM flows_flowtally WHERE flow_id = $1 AND scope LIKE 'status:%'`, flowID).Map(expectedByScope)
}

// assertFlowRunsStartedTallies flushes tallies and asserts the flow's runs started tallies by day
func assertFlowRunsStartedTallies(t *testing.T, rt *runtime.Runtime, flowID models.FlowID, expected map[string]int) {
	vc := rt.VK.Get()
	defer vc.Close()

	_, err := rt.Tallies.Flush(t.Context(), vc, models.NewTallyStore(rt.DB, rt.Tallies.KeyBase()), 100)
	require.NoError(t, err)

	expectedByScope := make(map[string]any, len(expected))
	for day, count := range expected {
		expectedByScope["runs:started@"+day] = int64(count)
	}

	assertdb.Query(t, rt.DB, `SELECT scope, count FROM flows_flowtally WHERE flow_id = $1 AND scope LIKE 'runs:started@%'`, flowID).Map(expectedByScope)
}

func assertFlowResultCounts(t *testing.T, rt *runtime.Runtime, flowID models.FlowID, expected map[string]int) {
	var counts []*models.FlowResultCount
	err := rt.DB.Select(&counts, "SELECT flow_id, result, category, SUM(count) AS count FROM flows_flowresultcount WHERE flow_id = $1 GROUP BY flow_id, result, category", flowID)
	require.NoError(t, err)

	actual := make(map[string]int)
	for _, c := range counts {
		actual[fmt.Sprintf("%s/%s", c.Result, c.Category)] = c.Count
	}

	assert.Equal(t, expected, actual)
}

func TestInterruptOnlyOnce(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/session_test_flows.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	trig := triggers.NewBuilder(flow.Reference()).Manual().Build()
	waiting := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Bob}, trig)[0]

	scenes, err := runner.CreateScenes(ctx, rt, oa, []models.ContactID{testdb.Bob.ID}, nil)
	require.NoError(t, err)
	scene := scenes[0]

	// e.g. a message whose waiting session's flow is gone, which then matches a trigger for an interrupting flow
	require.NoError(t, scene.InterruptWaiting(ctx, rt, oa, flows.SessionStatusFailed))
	require.NoError(t, scene.StartSession(ctx, rt, oa, trig, true))

	var runsEnded []*events.RunEnded
	for _, e := range scene.Events() {
		if re, ok := e.(*events.RunEnded); ok && re.RunUUID == waiting.Session.Runs()[0].UUID() {
			runsEnded = append(runsEnded, re)
		}
	}
	if assert.Len(t, runsEnded, 1) {
		assert.Equal(t, core.RunStatusFailed, runsEnded[0].Status)
	}

	require.NoError(t, scene.Commit(ctx, rt, oa))

	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, waiting.SessionUUID()).Returns("F")
}
