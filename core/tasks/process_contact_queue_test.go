package tasks_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/queues"
	"github.com/nyaruka/gocommon/uuids"
	"github.com/nyaruka/mailroom/v26/core/models"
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
	assert.Equal(t, map[string]int{"handle_contact_event": 1}, tasksRan)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'S'`, testdb.Ann.ID).Returns(1)
}

func TestProcessContactQueueReleasesNudge(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	vc := rt.VK.Get()
	defer vc.Close()

	owner, contact := queues.OwnerID(fmt.Sprint(testdb.Org1.ID)), fmt.Sprint(testdb.Ann.ID)
	nudge := runtime.EncodeTask(tasks.TypePerformContactTask, int(testdb.Org1.ID), &tasks.ProcessContactQueue{ContactID: testdb.Ann.ID})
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
	assert.Equal(t, map[string]int{"handle_contact_event": 1}, tasksRan)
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
	assert.Equal(t, map[string]int{"handle_contact_event": 1}, tasksRan)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'S'`, testdb.Ann.ID).Returns(1)
}
