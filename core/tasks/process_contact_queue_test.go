package tasks_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/queues"
	"github.com/nyaruka/gocommon/uuids"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/flows/triggers"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/core/runner/clocks"
	_ "github.com/nyaruka/mailroom/v26/core/runner/handlers"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/nyaruka/null/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProcessContactQueue(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	vc := rt.VK.Get()
	defer vc.Close()

	testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, &ctasks.EventReceived{
		EventUUID:  models.ChannelEventUUID(uuids.NewV7()),
		EventType:  models.EventTypeNewConversation,
		ChannelID:  testdb.FacebookChannel.ID,
		URNID:      testdb.Ann.URNID,
		Extra:      null.Map[any]{},
		NewContact: false,
	})
	testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, &ctasks.EventReceived{
		EventUUID:  models.ChannelEventUUID(uuids.NewV7()),
		EventType:  models.EventTypeStopContact,
		ChannelID:  testdb.FacebookChannel.ID,
		URNID:      testdb.Ann.URNID,
		Extra:      null.Map[any]{},
		NewContact: false,
	})

	// only the first task nudged
	tasksRan := testsuite.FlushTasks(t, rt)
	assert.Equal(t, map[string]int{"process_contact_queue": 1}, tasksRan)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'S'`, testdb.Ann.ID).Returns(1)
}

func TestProcessContactQueueOldTypeName(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	vc := rt.VK.Get()
	defer vc.Close()

	// queue a contact task with a nudge that uses the old type name
	payload := ctasks.Encode(&ctasks.EventReceived{
		EventUUID:  models.ChannelEventUUID(uuids.NewV7()),
		EventType:  models.EventTypeStopContact,
		ChannelID:  testdb.FacebookChannel.ID,
		URNID:      testdb.Ann.URNID,
		Extra:      null.Map[any]{},
		NewContact: false,
	}, 0)
	nudge := runtime.EncodeTask(tasks.TypePerformContactTask, int(testdb.Org1.ID), &tasks.ProcessContactQueue{ContactID: testdb.Ann.ID})
	owner := queues.OwnerID(fmt.Sprint(testdb.Org1.ID))
	_, err := rt.Queues.Contacts.Push(ctx, vc, owner, fmt.Sprint(testdb.Ann.ID), payload, false, nudge, false)
	require.NoError(t, err)

	tasksRan := testsuite.FlushTasks(t, rt)
	assert.Equal(t, map[string]int{"handle_contact_event": 1}, tasksRan)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'S'`, testdb.Ann.ID).Returns(1)
}

func TestProcessContactQueueReleasesNudge(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	vc := rt.VK.Get()
	defer vc.Close()

	owner, contact := queues.OwnerID(fmt.Sprint(testdb.Org1.ID)), fmt.Sprint(testdb.Ann.ID)
	nudge := runtime.EncodeTask(tasks.TypeProcessContactQueue, int(testdb.Org1.ID), &tasks.ProcessContactQueue{ContactID: testdb.Ann.ID})
	push := func(task []byte, expectNudged bool) {
		nudged, err := rt.Queues.Contacts.Push(ctx, vc, owner, contact, task, false, nudge, false)
		require.NoError(t, err)
		assert.Equal(t, expectNudged, nudged)
	}

	// queue an unreadable task ahead of a valid one, nudging once like a deduping pusher
	push([]byte(`{"type":"nonsense","task":{},"queued_on":"2026-12-10T12:00:00Z"}`), true)
	push(ctasks.Encode(&ctasks.EventReceived{
		EventUUID:  models.ChannelEventUUID(uuids.NewV7()),
		EventType:  models.EventTypeStopContact,
		ChannelID:  testdb.FacebookChannel.ID,
		URNID:      testdb.Ann.URNID,
		Extra:      null.Map[any]{},
		NewContact: false,
	}, 0), false)

	// the drain skips the unreadable task and carries on
	tasksRan := testsuite.FlushTasks(t, rt)
	assert.Equal(t, map[string]int{"process_contact_queue": 1}, tasksRan)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'S'`, testdb.Ann.ID).Returns(1)

	// and having drained the queue, the next push nudges again
	push(ctasks.Encode(&ctasks.EventReceived{
		EventUUID:  models.ChannelEventUUID(uuids.NewV7()),
		EventType:  models.EventTypeNewConversation,
		ChannelID:  testdb.FacebookChannel.ID,
		URNID:      testdb.Ann.URNID,
		Extra:      null.Map[any]{},
		NewContact: false,
	}, 0), true)
}

func TestProcessContactQueueRenudgesWithoutLock(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	vc := rt.VK.Get()
	defer vc.Close()

	testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, &ctasks.EventReceived{
		EventUUID:  models.ChannelEventUUID(uuids.NewV7()),
		EventType:  models.EventTypeStopContact,
		ChannelID:  testdb.FacebookChannel.ID,
		URNID:      testdb.Ann.URNID,
		Extra:      null.Map[any]{},
		NewContact: false,
	})

	// hold the contact's lock so that the nudged task can't get it
	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)
	locks, _, err := clocks.TryToLock(ctx, rt, oa, []models.ContactID{testdb.Ann.ID}, time.Second)
	require.NoError(t, err)
	require.Len(t, locks, 1)

	task, err := rt.Queues.Realtime.Pop(ctx, vc)
	require.NoError(t, err)
	require.NotNil(t, task)

	// give up waiting for the lock, either by timing out or by the context being cancelled
	shortCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	tasks.Perform(shortCtx, rt, task)

	// contact's task is still queued, and the nudge was requeued exactly once
	size, err := rt.Queues.Contacts.Size(ctx, vc, queues.OwnerID(fmt.Sprint(testdb.Org1.ID)), fmt.Sprint(testdb.Ann.ID))
	require.NoError(t, err)
	assert.Equal(t, 1, size)
	assert.Len(t, testsuite.CurrentTasks(t, rt, "realtime")[testdb.Org1.ID], 1)

	require.NoError(t, clocks.Unlock(ctx, rt, oa, locks))

	tasksRan := testsuite.FlushTasks(t, rt)
	assert.Equal(t, map[string]int{"process_contact_queue": 1}, tasksRan)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'S'`, testdb.Ann.ID).Returns(1)
}

func TestProcessContactQueueParksWhileSuspended(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "../runner/testdata/service_requests.json")
	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	restore := runner.LeaveSuspended()
	t.Cleanup(restore)

	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, triggers.NewBuilder(testFlows[0].Reference()).Manual().Build())
	sessionUUID := scenes[0].SessionUUID()
	restore()

	contactQueueSize := func() int {
		vc := rt.VK.Get()
		defer vc.Close()
		size, err := rt.Queues.Contacts.Size(ctx, vc, queues.OwnerID(fmt.Sprint(testdb.Org1.ID)), fmt.Sprint(testdb.Ann.ID))
		require.NoError(t, err)
		return size
	}

	// events for a contact whose session is suspended at a request are left queued, and the drain doesn't re-nudge
	testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, &ctasks.EventReceived{
		EventUUID:  models.ChannelEventUUID(uuids.NewV7()),
		EventType:  models.EventTypeStopContact,
		ChannelID:  testdb.FacebookChannel.ID,
		URNID:      testdb.Ann.URNID,
		Extra:      null.Map[any]{},
		NewContact: false,
	})
	testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, &ctasks.MsgDeleted{MsgUUID: "0199e5b2-1d1f-7ad0-8d8d-ec5cc4a5d2a5"})
	assert.Equal(t, map[string]int{"process_contact_queue": 1}, testsuite.FlushTasks(t, rt, "realtime"))
	assert.Equal(t, 2, contactQueueSize())
	assertdb.Query(t, rt.DB, `SELECT status FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Returns("A")
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Returns("A")

	// the response is handled first, taking the session on to its wait, and then the parked events
	pending := pendingRequest(t, rt, oa, testdb.Ann)
	makeRequest := &tasks.MakeServiceRequest{ContactID: testdb.Ann.ID, SessionUUID: sessionUUID, RequestUUID: pending.UUID, Request: jsonx.MustMarshal(pending.Request)}
	require.NoError(t, tasks.Queue(ctx, rt, rt.Queues.Realtime, testdb.Org1.ID, makeRequest, false))

	assert.Equal(t, map[string]int{"make_service_request": 1, "process_contact_queue": 1}, testsuite.FlushTasks(t, rt, "realtime"))
	assert.Equal(t, 0, contactQueueSize())
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE contact_id = $1 AND direction = 'O'`, testdb.Ann.ID).Returns(1)
	assertdb.Query(t, rt.DB, `SELECT status FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Returns("S")
}

func TestProcessContactQueueAbandonsLostRequest(t *testing.T) {
	testProcessContactQueueAbandonsLostRequest(t, false)
}

// a suspended session with no record of when it suspended has its request abandoned too, rather than being left parked
func TestProcessContactQueueAbandonsRequestWithoutSuspendedOn(t *testing.T) {
	testProcessContactQueueAbandonsLostRequest(t, true)
}

func testProcessContactQueueAbandonsLostRequest(t *testing.T, withoutTime bool) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "../runner/testdata/service_requests.json")
	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	restore := runner.LeaveSuspended()
	t.Cleanup(restore)

	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, triggers.NewBuilder(testFlows[0].Reference()).Manual().Build())
	sessionUUID := scenes[0].SessionUUID()
	restore()

	// an event is parked while the session's response could still arrive
	rt.DB.MustExec(`UPDATE flows_flowsession SET suspended_on = NOW() - INTERVAL '59 minutes' WHERE uuid = $1`, sessionUUID)
	testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, &ctasks.EventReceived{
		EventUUID:  models.ChannelEventUUID(uuids.NewV7()),
		EventType:  models.EventTypeStopContact,
		ChannelID:  testdb.FacebookChannel.ID,
		URNID:      testdb.Ann.URNID,
		Extra:      null.Map[any]{},
		NewContact: false,
	})
	assert.Equal(t, map[string]int{"process_contact_queue": 1}, testsuite.FlushTasks(t, rt, "realtime"))
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Returns("A")
	assertdb.Query(t, rt.DB, `SELECT status FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Returns("A")

	// but once it's waited too long, the next time the queue is woken, e.g. by a new event, the request is abandoned so
	// that the flow carries on from its failure, making its next request as normal, and then the event is handled
	rt.DB.MustExec(`UPDATE flows_flowsession SET suspended_on = NOW() - INTERVAL '61 minutes' WHERE uuid = $1`, sessionUUID)
	if withoutTime {
		rt.DB.MustExec(`UPDATE flows_flowsession SET suspended_on = NULL WHERE uuid = $1`, sessionUUID)
	}
	require.NoError(t, tasks.Queue(ctx, rt, rt.Queues.Realtime, testdb.Org1.ID, &tasks.ProcessContactQueue{ContactID: testdb.Ann.ID}, false))
	assert.Equal(t, map[string]int{"process_contact_queue": 1}, testsuite.FlushTasks(t, rt, "realtime"))
	assertdb.Query(t, rt.DB, `SELECT text FROM msgs_msg WHERE contact_id = $1 AND direction = 'O'`, testdb.Ann.ID).Returns("<ERROR> 808")
	assertdb.Query(t, rt.DB, `SELECT status FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Returns("S")
	assertdb.Query(t, rt.DB, `SELECT status, suspended_on FROM flows_flowsession WHERE uuid = $1`, sessionUUID).
		Columns(map[string]any{"status": "W", "suspended_on": nil})
}

func TestProcessContactQueueRequeuesResponseWithoutLock(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	vc := rt.VK.Get()
	defer vc.Close()

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	response := &ctasks.ServiceResponded{SessionUUID: "0199e5b2-1d1f-7ad0-8d8d-ec5cc4a5d2a5", RequestUUID: "0199e5b2-2e2f-7ad0-8d8d-ec5cc4a5d2a5", Response: []byte(`{}`)}
	testsuite.QueueServiceResponse(t, rt, testdb.Org1, testdb.Ann, response)

	locks, _, err := clocks.TryToLock(ctx, rt, oa, []models.ContactID{testdb.Ann.ID}, time.Second)
	require.NoError(t, err)
	require.Len(t, locks, 1)

	task, err := rt.Queues.Realtime.Pop(ctx, vc)
	require.NoError(t, err)
	require.NotNil(t, task)

	shortCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	tasks.Perform(shortCtx, rt, task)

	// the task is requeued with its response
	requeued := testsuite.CurrentTasks(t, rt, "realtime")[testdb.Org1.ID]
	require.Len(t, requeued, 1)
	retry := &tasks.ProcessContactQueue{}
	jsonx.MustUnmarshal(requeued[0].Task, retry)
	assert.Equal(t, response.RequestUUID, retry.Response.RequestUUID)

	require.NoError(t, clocks.Unlock(ctx, rt, oa, locks))
}

func TestProcessContactQueueFailsSessionOnResponseErrors(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	// a session whose output can't be read, so that continuing it errors
	sessionUUID := testdb.InsertFlowSession(t, rt, testdb.Bob, models.FlowTypeMessaging, models.SessionStatusActive, nil, testdb.Favorites)
	testdb.InsertFlowRun(t, rt, testdb.Org1, sessionUUID, testdb.Bob, testdb.Favorites, models.RunStatusActive, "")
	rt.DB.MustExec(`UPDATE contacts_contact SET current_session_uuid = $2, current_flow_uuid = $3 WHERE id = $1`, testdb.Bob.ID, sessionUUID, testdb.Favorites.UUID)

	testsuite.QueueServiceResponse(t, rt, testdb.Org1, testdb.Bob, &ctasks.ServiceResponded{SessionUUID: sessionUUID, RequestUUID: "0199e5b2-2e2f-7ad0-8d8d-ec5cc4a5d2a5", Response: []byte(`{}`)})

	// it's tried three times, then the session is failed, which like any interrupt of a suspended session queues a
	// drain of the contact's queue
	assert.Equal(t, map[string]int{"process_contact_queue": 4}, testsuite.FlushTasks(t, rt))
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Returns("F")
	assertdb.Query(t, rt.DB, `SELECT current_session_uuid FROM contacts_contact WHERE id = $1`, testdb.Bob.ID).Returns(nil)
}

func TestProcessContactQueueRetriesFailingSession(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	sessionUUID := testdb.InsertFlowSession(t, rt, testdb.Bob, models.FlowTypeMessaging, models.SessionStatusActive, nil, testdb.Favorites)
	testdb.InsertFlowRun(t, rt, testdb.Org1, sessionUUID, testdb.Bob, testdb.Favorites, models.RunStatusActive, "")
	rt.DB.MustExec(`UPDATE contacts_contact SET current_session_uuid = $2, current_flow_uuid = $3 WHERE id = $1`, testdb.Bob.ID, sessionUUID, testdb.Favorites.UUID)

	failures := 0
	restore := tasks.MockFailServiceSession(func(context.Context, *runtime.Runtime, *models.OrgAssets, models.ContactID, core.SessionUUID) error {
		failures++
		return errors.New("boom")
	})
	defer restore()

	testsuite.QueueServiceResponse(t, rt, testdb.Org1, testdb.Bob, &ctasks.ServiceResponded{SessionUUID: sessionUUID, RequestUUID: "0199e5b2-2e2f-7ad0-8d8d-ec5cc4a5d2a5", Response: []byte(`{}`)})

	// the response is tried three times, then failing its session is tried three times before it's given up on
	assert.Equal(t, map[string]int{"process_contact_queue": 5}, testsuite.FlushTasks(t, rt))
	assert.Equal(t, 3, failures)
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Returns("A")
}

func TestProcessContactQueueFailsSessionOnResponsePanics(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	vc := rt.VK.Get()
	defer vc.Close()

	sessionUUID := testdb.InsertFlowSession(t, rt, testdb.Bob, models.FlowTypeMessaging, models.SessionStatusActive, nil, testdb.Favorites)
	testdb.InsertFlowRun(t, rt, testdb.Org1, sessionUUID, testdb.Bob, testdb.Favorites, models.RunStatusActive, "")
	rt.DB.MustExec(`UPDATE contacts_contact SET current_session_uuid = $2, current_flow_uuid = $3 WHERE id = $1`, testdb.Bob.ID, sessionUUID, testdb.Favorites.UUID)

	restore := tasks.MockRespond(func(context.Context, *runtime.Runtime, *models.OrgAssets, models.ContactID, *ctasks.ServiceResponded) error {
		panic("boom")
	})
	defer restore()

	testsuite.QueueServiceResponse(t, rt, testdb.Org1, testdb.Bob, &ctasks.ServiceResponded{SessionUUID: sessionUUID, RequestUUID: "0199e5b2-2e2f-7ad0-8d8d-ec5cc4a5d2a5", Response: []byte(`{}`)})

	// perform tasks as a worker does, recovering from panics, until there are none left
	runs := 0
	for ; runs < 10; runs++ {
		task, err := rt.Queues.Realtime.Pop(ctx, vc)
		require.NoError(t, err)
		if task == nil {
			break
		}
		func() {
			defer func() { recover() }()
			tasks.Perform(ctx, rt, task)
		}()
		require.NoError(t, rt.Queues.Realtime.Done(ctx, vc, task))
	}

	// a panic counts as a try, so after three the session is failed rather than the response being tried forever, and
	// failing it queues one more drain
	assert.Equal(t, 5, runs)
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Returns("F")
}

func TestProcessContactQueueResumedByInterrupt(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "../runner/testdata/service_requests.json")
	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	restore := runner.LeaveSuspended()
	t.Cleanup(restore)

	// Ann's session is suspended at a request, Bob's is just waiting
	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, triggers.NewBuilder(testFlows[0].Reference()).Manual().Build())
	restore()
	testdb.InsertWaitingSession(t, rt, testdb.Org1, testdb.Bob, models.FlowTypeMessaging, nil, testdb.Favorites)

	// an event for Ann is parked
	testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, &ctasks.EventReceived{
		EventUUID:  models.ChannelEventUUID(uuids.NewV7()),
		EventType:  models.EventTypeStopContact,
		ChannelID:  testdb.FacebookChannel.ID,
		URNID:      testdb.Ann.URNID,
		Extra:      null.Map[any]{},
		NewContact: false,
	})
	assert.Equal(t, map[string]int{"process_contact_queue": 1}, testsuite.FlushTasks(t, rt, "realtime"))
	assertdb.Query(t, rt.DB, `SELECT status FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Returns("A")

	// interrupting Ann's session drains her queue without waiting for its response, but interrupting Bob's waiting
	// session doesn't queue anything
	interrupt := &tasks.InterruptContacts{ContactIDs: []models.ContactID{testdb.Ann.ID, testdb.Bob.ID}}
	require.NoError(t, interrupt.Perform(ctx, rt, oa, ""))

	assert.Equal(t, map[string]int{"process_contact_queue": 1}, testsuite.FlushTasks(t, rt, "realtime"))
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, scenes[0].SessionUUID()).Returns("I")
	assertdb.Query(t, rt.DB, `SELECT status FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Returns("S")
}
