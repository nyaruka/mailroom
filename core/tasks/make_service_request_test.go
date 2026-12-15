package tasks_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/queues"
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

	// gets the request Ann's session is suspended at
	pendingRequest := func() *flows.PendingRequest {
		mc, _, _ := testdb.Ann.Load(t, rt, oa)
		session, err := models.GetContactActiveSession(ctx, rt, oa, mc)
		require.NoError(t, err)
		require.NotNil(t, session)
		contact, err := mc.EngineContact(oa)
		require.NoError(t, err)
		fs, err := session.EngineSession(ctx, rt, oa.SessionAssets(), oa.Env(), contact, nil)
		require.NoError(t, err)
		pending := fs.PendingRequest()
		require.NotNil(t, pending)
		return pending
	}

	newTask := func(pending *flows.PendingRequest) *tasks.MakeServiceRequest {
		return &tasks.MakeServiceRequest{ContactID: testdb.Ann.ID, SessionUUID: sessionUUID, RequestUUID: pending.UUID, Request: jsonx.MustMarshal(pending.Request)}
	}

	first := pendingRequest()

	// the response is queued ahead of anything already queued for the contact
	testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, &ctasks.MsgDeleted{MsgUUID: "0199e5b2-1d1f-7ad0-8d8d-ec5cc4a5d2a5"})
	require.NoError(t, newTask(first).Perform(ctx, rt, oa, ""))

	queued := popContactTasks(t, rt, testdb.Org1, testdb.Ann)
	require.Len(t, queued, 2)
	assert.Equal(t, ctasks.TypeServiceResponded, queued[0].Type)
	assert.Equal(t, "msg_deleted", queued[1].Type)

	responded := &ctasks.ServiceResponded{}
	jsonx.MustUnmarshal(queued[0].Task, responded)
	assert.Equal(t, sessionUUID, responded.SessionUUID)
	assert.Equal(t, first.UUID, responded.RequestUUID)
	assert.Contains(t, string(responded.Response), `"result"`)

	testsuite.ClearTasks(t, rt)

	// queued as a task, the request is made and its response continues the session to its next request
	require.NoError(t, tasks.Queue(ctx, rt, rt.Queues.Realtime, testdb.Org1.ID, newTask(first), false))
	assert.Equal(t, map[string]int{"make_service_request": 1, "handle_contact_event": 1}, testsuite.FlushTasks(t, rt))
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Returns("A")

	second := pendingRequest()
	assert.NotEqual(t, first.UUID, second.UUID)

	// a request that can't be done is responded to as having failed, which the flow carries on from
	restore()
	unreadable := newTask(second)
	unreadable.Request = []byte(`{"type": "fax"}`)

	require.NoError(t, unreadable.Perform(ctx, rt, oa, ""))

	queued = popContactTasks(t, rt, testdb.Org1, testdb.Ann)
	require.Len(t, queued, 1)
	responded = &ctasks.ServiceResponded{}
	jsonx.MustUnmarshal(queued[0].Task, responded)
	assert.JSONEq(t, `{"error": {"text": "error reading request: unknown type: 'fax'"}}`, string(responded.Response))

	testsuite.ClearTasks(t, rt)
	testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, responded)
	testsuite.FlushTasks(t, rt)

	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Returns("W")
}

func TestMakeServiceRequestResponds(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	request := requests.NewModelGenerate(assets.NewModelReference(testdb.TestLLM.UUID, "Test"), "Reverse", "Hello", 100)
	task := &tasks.MakeServiceRequest{
		ContactID:   testdb.Ann.ID,
		SessionUUID: "0199e5b2-1d1f-7ad0-8d8d-ec5cc4a5d2a5",
		RequestUUID: "0199e5b2-2e2f-7ad0-8d8d-ec5cc4a5d2a5",
		Request:     jsonx.MustMarshal(request),
	}

	assertResponded := func(response string) {
		queued := popContactTasks(t, rt, testdb.Org1, testdb.Ann)
		require.Len(t, queued, 1)
		responded := &ctasks.ServiceResponded{}
		jsonx.MustUnmarshal(queued[0].Task, responded)
		assert.Equal(t, task.RequestUUID, responded.RequestUUID)
		if response != "" {
			assert.JSONEq(t, response, string(responded.Response))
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
}

// pops every task queued for the given contact
func popContactTasks(t *testing.T, rt *runtime.Runtime, org *testdb.Org, contact *testdb.Contact) []*ctasks.Payload {
	vc := rt.VK.Get()
	defer vc.Close()

	var payloads []*ctasks.Payload
	for {
		raw, err := rt.Queues.Contacts.Pop(t.Context(), vc, queues.OwnerID(fmt.Sprint(org.ID)), fmt.Sprint(contact.ID))
		require.NoError(t, err)
		if raw == nil {
			return payloads
		}
		payload := &ctasks.Payload{}
		jsonx.MustUnmarshal([]byte(raw), payload)
		payloads = append(payloads, payload)
	}
}
