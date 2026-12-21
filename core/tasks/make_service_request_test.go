package tasks_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	valkey "github.com/gomodule/redigo/redis"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/requests"
	"github.com/nyaruka/goflow/flows/triggers"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	_ "github.com/nyaruka/mailroom/v26/core/runner/handlers"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMakeServiceRequest(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "../runner/testdata/service_requests.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	restore := runner.LeaveSuspended()
	t.Cleanup(restore)

	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, triggers.NewBuilder(flow.Reference()).Manual().Build())
	sessionUUID := scenes[0].SessionUUID()

	newTask := func(pending *flows.PendingRequest) *tasks.MakeServiceRequest {
		return &tasks.MakeServiceRequest{Sprint: &ctasks.Sprint{UUID: scenes[0].SprintUUID()}, ContactID: testdb.Ann.ID, SessionUUID: sessionUUID, RequestUUID: pending.UUID, Request: jsonx.MustMarshal(pending.Request)}
	}

	first := pendingRequest(t, rt, oa, testdb.Ann)

	// the response is queued, carried by a task which drains the contact's queue
	require.NoError(t, newTask(first).Perform(ctx, rt, oa, ""))

	queued := queuedResponses(t, rt)
	require.Len(t, queued, 1)
	assert.Equal(t, testdb.Ann.ID, queued[0].ContactID)
	assert.Equal(t, sessionUUID, queued[0].Response.SessionUUID)
	assert.Equal(t, first.UUID, queued[0].Response.RequestUUID)
	assert.Contains(t, string(queued[0].Response.Response), `"result"`)
	assert.False(t, queued[0].Response.RespondedOn.IsZero())

	// queued as a task, the request is made and its response continues the session to its next request
	require.NoError(t, tasks.Queue(ctx, rt, rt.Queues.Realtime, testdb.Org1.ID, newTask(first), false))
	assert.Equal(t, map[string]int{"make_service_request": 1, "process_contact_queue": 1}, testsuite.FlushTasks(t, rt, "realtime"))
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Returns("S")

	second := pendingRequest(t, rt, oa, testdb.Ann)
	assert.NotEqual(t, first.UUID, second.UUID)

	// a request that can't be done is responded to as having failed, which the flow carries on from
	restore()
	unreadable := newTask(second)
	unreadable.Request = []byte(`{"type": "fax"}`)

	require.NoError(t, unreadable.Perform(ctx, rt, oa, ""))

	queued = queuedResponses(t, rt)
	require.Len(t, queued, 1)
	assert.JSONEq(t, `{"error": {"text": "error reading request: unknown type: 'fax'"}}`, string(queued[0].Response.Response))

	testsuite.QueueServiceResponse(t, rt, testdb.Org1, testdb.Ann, queued[0].Response)
	testsuite.FlushTasks(t, rt, "realtime")

	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Returns("W")
}

func TestMakeServiceRequestResponds(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	sessionUUID := testdb.InsertFlowSession(t, rt, testdb.Ann, models.FlowTypeMessaging, models.SessionStatusSuspended, nil, testdb.Favorites)

	request := requests.NewModelGenerate(assets.NewModelReference(testdb.TestLLM.UUID, "Test"), "Reverse", "Hello", 100)
	task := &tasks.MakeServiceRequest{
		ContactID:   testdb.Ann.ID,
		Sprint:      &ctasks.Sprint{UUID: "0199e5b2-3f3f-7ad0-8d8d-ec5cc4a5d2a5"},
		SessionUUID: sessionUUID,
		RequestUUID: "0199e5b2-2e2f-7ad0-8d8d-ec5cc4a5d2a5",
		Request:     jsonx.MustMarshal(request),
	}

	assertResponded := func(response string) {
		queued := queuedResponses(t, rt)
		require.Len(t, queued, 1)
		assert.Equal(t, task.RequestUUID, queued[0].Response.RequestUUID)
		if response != "" {
			assert.JSONEq(t, response, string(queued[0].Response.Response))
		}
	}

	// a task cancelled by its timeout still queues the response to its request
	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	require.NoError(t, task.Perform(cancelled, rt, oa, ""))
	assertResponded("")

	// a request which panics is responded to as having failed
	restore := tasks.MockServiceRequests(func(context.Context, flows.Services, *models.OrgAssets, []byte) ([]byte, error) {
		panic("boom")
	})
	defer restore()

	require.NoError(t, task.Perform(ctx, rt, oa, ""))
	assertResponded(`{"error": {"text": "panic doing request: boom"}}`)

	// a request for a session no longer suspended, e.g. because its request was abandoned, isn't made
	requested := false
	tasks.MockServiceRequests(func(context.Context, flows.Services, *models.OrgAssets, []byte) ([]byte, error) {
		requested = true
		return []byte(`{}`), nil
	})
	rt.DB.MustExec(`UPDATE flows_flowsession SET status = 'W' WHERE uuid = $1`, sessionUUID)

	require.NoError(t, task.Perform(ctx, rt, oa, ""))
	assert.False(t, requested)
	assert.Len(t, queuedResponses(t, rt), 0)
}

// returns the request the given contact's session is suspended at
func pendingRequest(t *testing.T, rt *runtime.Runtime, oa *models.OrgAssets, c *testdb.Contact) *flows.PendingRequest {
	mc, _, _ := c.Load(t, rt, oa)
	session, err := models.GetContactSuspendedSession(t.Context(), rt, oa, mc)
	require.NoError(t, err)
	require.NotNil(t, session)
	contact, err := mc.EngineContact(oa)
	require.NoError(t, err)
	fs, err := session.EngineSession(t.Context(), rt, oa.SessionAssets(), oa.Env(), contact, nil)
	require.NoError(t, err)
	pending := fs.PendingRequest()
	require.NotNil(t, pending)
	return pending
}

// returns the tasks queued on the realtime queue to carry responses, and clears them
func queuedResponses(t *testing.T, rt *runtime.Runtime) []*tasks.ProcessContactQueue {
	var queued []*tasks.ProcessContactQueue
	for _, qt := range testsuite.CurrentTasks(t, rt, "realtime")[testdb.Org1.ID] {
		require.Equal(t, tasks.TypeProcessContactQueue, qt.Type)
		task := &tasks.ProcessContactQueue{}
		jsonx.MustUnmarshal(qt.Task, task)
		queued = append(queued, task)
	}
	testsuite.ClearTasks(t, rt)
	return queued
}

func TestAsyncServiceRequests(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "../runner/testdata/service_requests.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	vc := rt.VK.Get()
	defer vc.Close()

	queuedRequests := func(priority int) int {
		n, err := valkey.Int(vc.Do("LLEN", fmt.Sprintf("{tasks:requests}:o:%d/%d", testdb.Org1.ID, priority)))
		require.NoError(t, err)
		return n
	}

	// requests of types not made asynchronously are made inline
	rt.Config.AsyncRequestTypes = []string{"webhook_call"}

	testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, triggers.NewBuilder(flow.Reference()).Manual().Build())
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE contact_uuid = $1`, testdb.Ann.UUID).Returns("W")
	assert.Equal(t, 0, queuedRequests(1))

	// as are those of orgs which aren't listed
	rt.Config.AsyncRequestTypes = []string{"model_generate"}
	rt.Config.AsyncRequestOrgs = []int{int(testdb.Org2.ID)}

	testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Bob}, triggers.NewBuilder(flow.Reference()).Manual().Build())
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE contact_uuid = $1`, testdb.Bob.UUID).Returns("W")
	assert.Equal(t, 0, queuedRequests(1))

	// otherwise the session is committed suspended at the request, which is queued ahead of the org's bulk requests
	rt.Config.AsyncRequestOrgs = nil

	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Cat}, triggers.NewBuilder(flow.Reference()).Manual().Build())
	catSession := scenes[0].SessionUUID()

	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, catSession).Returns("S")
	assert.Equal(t, 1, queuedRequests(1))
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE contact_id = $1 AND direction = 'O'`, testdb.Cat.ID).Returns(0)

	// each request is made and its response continues the session, to its next request and then to its wait
	assert.Equal(t, map[string]int{"make_service_request": 2, "process_contact_queue": 2}, testsuite.FlushTasks(t, rt))
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, catSession).Returns("W")

	// resumed, it makes its two remaining requests the same way, and ends as it would with them made inline
	testsuite.ResumeSession(t, rt, oa, testdb.Cat, "hello")
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, catSession).Returns("S")

	assert.Equal(t, map[string]int{"make_service_request": 2, "process_contact_queue": 2}, testsuite.FlushTasks(t, rt))
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, catSession).Returns("C")

	assertdb.Query(t, rt.DB, `SELECT string_agg(text, '|' ORDER BY id) FROM msgs_msg WHERE contact_id = $1 AND direction = 'O'`, testdb.Cat.ID).
		Returns("574r7 808|h3110 8y3")

	// requests from bulk work, like a flow start batch, are queued behind the org's other requests
	start := models.NewFlowStart(testdb.Org1.ID, models.StartTypeManual, flow.ID).WithContactIDs([]models.ContactID{testdb.Dan.ID})
	require.NoError(t, models.InsertFlowStart(ctx, rt.DB, start))

	batch := start.CreateBatch([]models.ContactID{testdb.Dan.ID}, 1)
	require.NoError(t, tasks.Queue(ctx, rt, rt.Queues.Throttled, testdb.Org1.ID, &tasks.StartFlowBatch{BatchTask: tasks.BatchTask{BatchOwnerUUID: start.UUID, TotalBatches: 1}, FlowStartBatch: batch}, false))
	assert.Equal(t, map[string]int{"start_flow_batch": 1}, testsuite.FlushTasks(t, rt, "throttled"))

	assert.Equal(t, 0, queuedRequests(1))
	assert.Equal(t, 1, queuedRequests(0))

	// as are the session's further requests, though their responses are handled on the realtime queue
	assert.Equal(t, map[string]int{"make_service_request": 1}, testsuite.FlushTasks(t, rt, "requests"))
	assert.Equal(t, map[string]int{"process_contact_queue": 1}, testsuite.FlushTasks(t, rt, "realtime"))

	assert.Equal(t, 0, queuedRequests(1))
	assert.Equal(t, 1, queuedRequests(0))
	testsuite.FlushTasks(t, rt)

	// and bulk work that takes its org's queued requests to the limit pauses the org's bulk work
	for i := range tasks.MaxQueuedRequests - 1 {
		_, err := rt.Queues.Requests.Push(ctx, vc, "make_service_request", int(testdb.Org1.ID), fmt.Sprintf("request%d", i), false)
		require.NoError(t, err)
	}

	start = models.NewFlowStart(testdb.Org1.ID, models.StartTypeManual, flow.ID).WithContactIDs([]models.ContactID{testdb.Dan.ID})
	require.NoError(t, models.InsertFlowStart(ctx, rt.DB, start))

	batch = start.CreateBatch([]models.ContactID{testdb.Dan.ID}, 1)
	require.NoError(t, tasks.Queue(ctx, rt, rt.Queues.Throttled, testdb.Org1.ID, &tasks.StartFlowBatch{BatchTask: tasks.BatchTask{BatchOwnerUUID: start.UUID, TotalBatches: 1}, FlowStartBatch: batch}, false))
	assert.Equal(t, map[string]int{"start_flow_batch": 1}, testsuite.FlushTasks(t, rt, "throttled"))

	paused, err := rt.Queues.Throttled.Paused(ctx, vc)
	require.NoError(t, err)
	assert.Equal(t, []int{int(testdb.Org1.ID)}, paused)

	testsuite.ClearTasks(t, rt)
	require.NoError(t, rt.Queues.Throttled.Resume(ctx, vc, int(testdb.Org1.ID)))
}

func TestAsyncServiceRequestsReplyToIncomingMsg(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	// the same flow, which also labels the message it's handling after its requests
	definition, err := os.ReadFile("../runner/testdata/service_requests.json")
	require.NoError(t, err)
	definition = bytes.Replace(definition, []byte(`"text": "@locals._d"`), []byte(`"text": "@locals._d"
            },
            {
              "type": "add_input_labels",
              "uuid": "1b2c3d4e-5f6a-4b7c-8d9e-0f1a2b3c4d5e",
              "labels": [{"uuid": "ebc4dedc-91c4-4ed4-9dd6-daa05ea82698", "name": "Reporting"}]`), 1)
	path := filepath.Join(t.TempDir(), "labeling.json")
	require.NoError(t, os.WriteFile(path, definition, 0o644))

	flow := testdb.ImportFlows(t, rt, testdb.Org1, path)[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	vc := rt.VK.Get()
	defer vc.Close()

	rt.Config.AsyncRequestTypes = []string{"model_generate"}

	testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, triggers.NewBuilder(flow.Reference()).Manual().Build())
	testsuite.FlushTasks(t, rt)
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE contact_uuid = $1`, testdb.Ann.UUID).Returns("W")
	vc.Do("DEL", fmt.Sprintf("{msgs}:q:%s/0", testdb.TwilioChannel.UUID))

	// a message resumes the session, which is suspended at each of its next two requests before it replies
	dbMsg := testdb.InsertIncomingMsg(t, rt, testdb.Org1, "0199bad8-f98d-75a3-b641-2718a25ac3f5", testdb.TwilioChannel, testdb.Ann, "hello", models.MsgStatusPending, "")
	testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, &ctasks.MsgReceived{
		ChannelID:     testdb.TwilioChannel.ID,
		MsgUUID:       dbMsg.UUID,
		MsgExternalID: "SM123",
		URN:           testdb.Ann.URN,
		URNID:         testdb.Ann.URNID,
		Text:          "hello",
	})
	assert.Equal(t, map[string]int{"process_contact_queue": 1}, testsuite.FlushTasks(t, rt, "realtime"))
	assertdb.Query(t, rt.DB, `SELECT status FROM msgs_msg WHERE uuid = $1`, dbMsg.UUID).Returns("H")

	assert.Equal(t, map[string]int{"make_service_request": 2, "process_contact_queue": 2}, testsuite.FlushTasks(t, rt))
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE contact_uuid = $1`, testdb.Ann.UUID).Returns("C")

	// the reply is still sent as a reply to the message, and the message is still labeled
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE contact_id = $1 AND direction = 'O' AND high_priority`, testdb.Ann.ID).Returns(1)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg_labels l JOIN msgs_msg m ON m.id = l.msg_id WHERE m.uuid = $1 AND l.label_id = $2`, dbMsg.UUID, testdb.ReportingLabel.ID).Returns(1)

	queueKey := fmt.Sprintf("{msgs}:q:%s/1", testdb.TwilioChannel.UUID)
	testsuite.AssertCourierQueues(t, rt, map[string][]int{queueKey: {1}})

	batches, err := valkey.ByteSlices(vc.Do("ZRANGE", queueKey, 0, -1))
	require.NoError(t, err)

	var msgs []struct {
		ResponseToExternalID string `json:"response_to_external_id"`
	}
	jsonx.MustUnmarshal(batches[0], &msgs)
	require.Len(t, msgs, 1)
	assert.Equal(t, "SM123", msgs[0].ResponseToExternalID)
}

func TestAsyncServiceRequestsInBackgroundFlows(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	// the same flow as a background flow, which is never the contact's current session for a response to continue
	definition, err := os.ReadFile("../runner/testdata/service_requests.json")
	require.NoError(t, err)
	definition = bytes.Replace(definition, []byte(`"type": "messaging"`), []byte(`"type": "messaging_background"`), 1)
	definition = bytes.Replace(definition, []byte(`"wait": {"type": "msg"},`), nil, 1) // background flows can't wait
	path := filepath.Join(t.TempDir(), "background.json")
	require.NoError(t, os.WriteFile(path, definition, 0o644))

	flow := testdb.ImportFlows(t, rt, testdb.Org1, path)[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	rt.Config.AsyncRequestTypes = []string{"model_generate"}

	// so its requests are made inline
	testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, triggers.NewBuilder(flow.Reference()).Manual().Build())
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowsession WHERE contact_uuid = $1 AND status = 'A'`, testdb.Ann.UUID).Returns(0)
	assert.Empty(t, testsuite.CurrentTasks(t, rt, "requests"))
}
