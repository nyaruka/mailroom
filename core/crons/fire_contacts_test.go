package crons_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	valkey "github.com/gomodule/redigo/redis"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/jsonx"
	gqueues "github.com/nyaruka/gocommon/queues"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/crons"
	"github.com/nyaruka/mailroom/v26/core/models"
	_ "github.com/nyaruka/mailroom/v26/core/runner/handlers"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFireContacts(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Ann, models.ContactFireTypeWaitTimeout, "", time.Now().Add(3*time.Second), "f72b48df-5f6d-4e4f-955a-f5fb29ccb97b")
	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Ann, models.ContactFireTypeWaitExpiration, "", time.Now().Add(-1*time.Second), "f72b48df-5f6d-4e4f-955a-f5fb29ccb97b")
	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Ann, models.ContactFireTypeSessionExpiration, "", time.Now().Add(-2*time.Second), "f72b48df-5f6d-4e4f-955a-f5fb29ccb97b")

	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Bob, models.ContactFireTypeWaitTimeout, "", time.Now().Add(3*time.Second), "4010a3b2-d1f2-42ae-9051-47d41a3ef923")
	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Bob, models.ContactFireTypeWaitExpiration, "", time.Now().Add(-3*time.Second), "4010a3b2-d1f2-42ae-9051-47d41a3ef923")
	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Bob, models.ContactFireTypeSessionExpiration, "", time.Now().Add(10*time.Second), "4010a3b2-d1f2-42ae-9051-47d41a3ef923")

	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Cat, models.ContactFireTypeWaitTimeout, "", time.Now().Add(-time.Second), "5c1248e3-f669-4a72-83f4-a29292fdad4d")
	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Dan, models.ContactFireTypeCampaignPoint, fmt.Sprintf("%d:123", testdb.RemindersPoint2.ID), time.Now().Add(-time.Second), "")
	testdb.InsertContactFire(t, rt, testdb.Org2, testdb.Org2Contact, models.ContactFireTypeWaitTimeout, "", time.Now().Add(-time.Second), "8edf3b3c-0081-4d31-b199-1502b3190eb7")

	cron := &crons.FireContactsCron{FetchBatchSize: 3, TaskBatchSize: 5, FlowBatchSize: 2}
	res, err := cron.Run(ctx, rt)
	assert.NoError(t, err)
	assert.Equal(t, map[string]any{"wait_timeouts": 2, "wait_expires": 2, "session_expires": 1, "campaign_points": 1, "ticket_closes": 0}, res)

	// should have created 4 tasks in throttled queue.. unfortunately order is not guaranteed so we sort them
	var ts []*runtime.QueuedTask
	for range 4 {
		task, err := rt.Queues.Throttled.Pop(ctx, vc)
		assert.NoError(t, err)
		ts = append(ts, task)
	}
	slices.SortFunc(ts, func(a, b *runtime.QueuedTask) int {
		return cmp.Or(cmp.Compare(a.OwnerID, b.OwnerID), cmp.Compare(a.Type, b.Type))
	})

	// and one in the batch queue
	task, err := rt.Queues.Batch.Pop(ctx, vc)
	assert.NoError(t, err)
	ts = append(ts, task)

	assert.Equal(t, int(testdb.Org1.ID), ts[0].OwnerID)
	assert.Equal(t, "bulk_campaign_trigger", ts[0].Type)
	assert.Equal(t, int(testdb.Org1.ID), ts[1].OwnerID)
	assert.Equal(t, "bulk_wait_expire", ts[1].Type)
	assert.Equal(t, int(testdb.Org1.ID), ts[2].OwnerID)
	assert.Equal(t, "bulk_wait_timeout", ts[2].Type)
	assert.Equal(t, int(testdb.Org2.ID), ts[3].OwnerID)
	assert.Equal(t, "bulk_wait_timeout", ts[3].Type)
	assert.Equal(t, int(testdb.Org1.ID), ts[4].OwnerID)
	assert.Equal(t, "interrupt_session_batch", ts[4].Type)

	decoded1 := &tasks.BulkCampaignTrigger{}
	jsonx.MustUnmarshal(ts[0].Task, decoded1)
	assert.Len(t, decoded1.ContactIDs, 1)
	assert.Equal(t, testdb.Dan.ID, decoded1.ContactIDs[0])
	assert.Equal(t, testdb.RemindersPoint2.ID, decoded1.PointID)
	assert.Equal(t, 123, decoded1.FireVersion)

	decoded2 := &tasks.BulkWaitExpire{}
	jsonx.MustUnmarshal(ts[1].Task, decoded2)
	assert.Len(t, decoded2.Expirations, 2)
	assert.Equal(t, core.SessionUUID("4010a3b2-d1f2-42ae-9051-47d41a3ef923"), decoded2.Expirations[0].SessionUUID)
	assert.Equal(t, core.SessionUUID("f72b48df-5f6d-4e4f-955a-f5fb29ccb97b"), decoded2.Expirations[1].SessionUUID)

	decoded3 := &tasks.BulkWaitTimeout{}
	jsonx.MustUnmarshal(ts[2].Task, decoded3)
	assert.Len(t, decoded3.Timeouts, 1)
	assert.Equal(t, core.SessionUUID("5c1248e3-f669-4a72-83f4-a29292fdad4d"), decoded3.Timeouts[0].SessionUUID)

	decoded4 := &tasks.InterruptSessionBatch{}
	jsonx.MustUnmarshal(ts[4].Task, decoded4)
	assert.Equal(t, []models.SessionRef{{UUID: "f72b48df-5f6d-4e4f-955a-f5fb29ccb97b", ContactID: testdb.Ann.ID}}, decoded4.Sessions)
	assert.Equal(t, flows.SessionStatusExpired, decoded4.Status)

	assertdb.Query(t, rt.DB, `SELECT COUNT(*) FROM contacts_contactfire`).Returns(3) // only 3 fires in the future left

	res, err = cron.Run(ctx, rt)
	assert.NoError(t, err)
	assert.Equal(t, map[string]any{"wait_timeouts": 0, "wait_expires": 0, "session_expires": 0, "campaign_points": 0, "ticket_closes": 0}, res)
}

func TestFireContactsSuspended(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Ann, models.ContactFireTypeWaitExpiration, "", time.Now().Add(-time.Second), "f72b48df-5f6d-4e4f-955a-f5fb29ccb97b")
	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Bob, models.ContactFireTypeSessionExpiration, "", time.Now().Add(-time.Second), "4010a3b2-d1f2-42ae-9051-47d41a3ef923")
	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Dan, models.ContactFireTypeCampaignPoint, fmt.Sprintf("%d:123", testdb.RemindersPoint2.ID), time.Now().Add(-time.Second), "")
	testdb.InsertContactFire(t, rt, testdb.Org2, testdb.Org2Contact, models.ContactFireTypeWaitTimeout, "", time.Now().Add(-time.Second), "8edf3b3c-0081-4d31-b199-1502b3190eb7")

	testdb.Org1.SetStatus(t, rt, models.OrgStatusSuspended)

	cron := &crons.FireContactsCron{FetchBatchSize: 2, TaskBatchSize: 5, FlowBatchSize: 2}
	res, err := cron.Run(ctx, rt)
	assert.NoError(t, err)
	assert.Equal(t, map[string]any{"wait_timeouts": 1, "wait_expires": 0, "session_expires": 0, "campaign_points": 0, "ticket_closes": 0}, res)

	// org 2's wait timeout was queued as normal
	task, err := rt.Queues.Throttled.Pop(ctx, vc)
	require.NoError(t, err)
	assert.Equal(t, int(testdb.Org2.ID), task.OwnerID)
	assert.Equal(t, "bulk_wait_timeout", task.Type)

	task, err = rt.Queues.Throttled.Pop(ctx, vc)
	assert.NoError(t, err)
	assert.Nil(t, task)

	task, err = rt.Queues.Batch.Pop(ctx, vc)
	assert.NoError(t, err)
	assert.Nil(t, task)

	// and org 1's fires were deleted without being fired
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contactfire`).Returns(0)
}

func TestFireContactsCampaignBatching(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	campaign := testdb.InsertCampaign(t, rt, testdb.Org1, "Test", testdb.DoctorsGroup)
	flowPoint := testdb.InsertCampaignFlowPoint(t, rt, campaign, testdb.Favorites, testdb.CreatedOnField, 5, "D")
	msgPoint := testdb.InsertCampaignMsgPoint(t, rt, campaign, testdb.Favorites, testdb.CreatedOnField, 10, "M")

	// insert 4 fires for the flow point
	for _, contact := range []*testdb.Contact{testdb.Ann, testdb.Bob, testdb.Cat, testdb.Dan} {
		testdb.InsertContactFire(t, rt, testdb.Org1, contact, models.ContactFireTypeCampaignPoint, fmt.Sprintf("%d:1", flowPoint.ID), time.Now().Add(-time.Second), "")
	}

	// insert 4 fires for the message point
	for _, contact := range []*testdb.Contact{testdb.Ann, testdb.Bob, testdb.Cat, testdb.Dan} {
		testdb.InsertContactFire(t, rt, testdb.Org1, contact, models.ContactFireTypeCampaignPoint, fmt.Sprintf("%d:1", msgPoint.ID), time.Now().Add(-time.Second), "")
	}

	cron := &crons.FireContactsCron{FetchBatchSize: 100, TaskBatchSize: 100, FlowBatchSize: 2}
	res, err := cron.Run(ctx, rt)
	assert.NoError(t, err)
	assert.Equal(t, map[string]any{"wait_timeouts": 0, "wait_expires": 0, "session_expires": 0, "campaign_points": 8, "ticket_closes": 0}, res)

	// pop all tasks from throttled queue
	var ts []*runtime.QueuedTask
	for {
		task, err := rt.Queues.Throttled.Pop(ctx, vc)
		assert.NoError(t, err)
		if task == nil {
			break
		}
		ts = append(ts, task)
	}

	// flow fires (4 contacts, batch size 2) => 2 tasks, message fires (4 contacts, no sub-batching) => 1 task
	assert.Len(t, ts, 3)

	slices.SortFunc(ts, func(a, b *runtime.QueuedTask) int {
		da, db := &tasks.BulkCampaignTrigger{}, &tasks.BulkCampaignTrigger{}
		jsonx.MustUnmarshal(a.Task, da)
		jsonx.MustUnmarshal(b.Task, db)
		return cmp.Or(cmp.Compare(da.PointID, db.PointID), cmp.Compare(len(da.ContactIDs), len(db.ContactIDs)))
	})

	// decode and verify
	for _, task := range ts {
		assert.Equal(t, "bulk_campaign_trigger", task.Type)
	}

	d0 := &tasks.BulkCampaignTrigger{}
	jsonx.MustUnmarshal(ts[0].Task, d0)
	assert.Equal(t, flowPoint.ID, d0.PointID)
	assert.Len(t, d0.ContactIDs, 2)

	d1 := &tasks.BulkCampaignTrigger{}
	jsonx.MustUnmarshal(ts[1].Task, d1)
	assert.Equal(t, flowPoint.ID, d1.PointID)
	assert.Len(t, d1.ContactIDs, 2)

	d2 := &tasks.BulkCampaignTrigger{}
	jsonx.MustUnmarshal(ts[2].Task, d2)
	assert.Equal(t, msgPoint.ID, d2.PointID)
	assert.Len(t, d2.ContactIDs, 4)

	assertdb.Query(t, rt.DB, `SELECT COUNT(*) FROM contacts_contactfire`).Returns(0)
}

func TestFireContactsTicketCloses(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Ann, models.ContactFireTypeTicketClose, "01992f54-5ab6-717a-a39e-e8ca91fb7262", time.Now().Add(-time.Second), "")
	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Bob, models.ContactFireTypeTicketClose, "01992f54-5ab6-725e-be9c-0c6407efd755", time.Now().Add(-2*time.Second), "")
	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Cat, models.ContactFireTypeTicketClose, "01992f54-5ab6-7498-a7f2-6aa246e45cfe", time.Now().Add(time.Hour), "")

	cron := &crons.FireContactsCron{FetchBatchSize: 100, TaskBatchSize: 100, FlowBatchSize: 2}
	res, err := cron.Run(ctx, rt)
	assert.NoError(t, err)
	assert.Equal(t, map[string]any{"wait_timeouts": 0, "wait_expires": 0, "session_expires": 0, "campaign_points": 0, "ticket_closes": 2}, res)

	task, err := rt.Queues.Throttled.Pop(ctx, vc)
	assert.NoError(t, err)
	assert.Equal(t, int(testdb.Org1.ID), task.OwnerID)
	assert.Equal(t, "bulk_ticket_inactive", task.Type)

	decoded := &tasks.BulkTicketInactive{}
	jsonx.MustUnmarshal(task.Task, decoded)
	assert.Equal(t, []*tasks.InactiveTicketRef{
		{ContactID: testdb.Bob.ID, TicketUUID: "01992f54-5ab6-725e-be9c-0c6407efd755"},
		{ContactID: testdb.Ann.ID, TicketUUID: "01992f54-5ab6-717a-a39e-e8ca91fb7262"},
	}, decoded.Tickets)

	assertdb.Query(t, rt.DB, `SELECT contact_id FROM contacts_contactfire`).Returns(int64(testdb.Cat.ID))
}

func TestFireContactsDeleteFails(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Dan, models.ContactFireTypeCampaignPoint, fmt.Sprintf("%d:1", testdb.RemindersPoint2.ID), time.Now().Add(-time.Second), "")

	// make deleting fires fail like it does on a server which has become read-only
	rt.DB.MustExec(`CREATE FUNCTION fail_delete() RETURNS trigger AS $$
	BEGIN RAISE EXCEPTION 'cannot execute DELETE in a read-only transaction' USING ERRCODE = '25006'; END;
	$$ LANGUAGE plpgsql`)
	rt.DB.MustExec(`CREATE TRIGGER fail_delete BEFORE DELETE ON contacts_contactfire FOR EACH STATEMENT EXECUTE FUNCTION fail_delete()`)

	cron := &crons.FireContactsCron{FetchBatchSize: 100, TaskBatchSize: 100, FlowBatchSize: 100}

	for range 3 {
		_, err := cron.Run(ctx, rt)
		assert.ErrorContains(t, err, "read-only transaction")
	}

	// nothing should have been queued and the fire is still there
	assertThrottledTasks(t, rt, 0)
	assertdb.Query(t, rt.DB, `SELECT COUNT(*) FROM contacts_contactfire`).Returns(1)

	rt.DB.MustExec(`DROP TRIGGER fail_delete ON contacts_contactfire`)

	res, err := cron.Run(ctx, rt)
	assert.NoError(t, err)
	assert.Equal(t, 1, res["campaign_points"])

	assertThrottledTasks(t, rt, 1)
	assertdb.Query(t, rt.DB, `SELECT COUNT(*) FROM contacts_contactfire`).Returns(0)
}

type failingQueue struct {
	runtime.TaskQueue
}

func (q *failingQueue) Push(ctx context.Context, vc valkey.Conn, taskType string, ownerID int, task any, priority bool) (gqueues.TaskID, error) {
	return "", errors.New("boom")
}

func TestFireContactsQueueFails(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Dan, models.ContactFireTypeCampaignPoint, fmt.Sprintf("%d:1", testdb.RemindersPoint2.ID), time.Now().Add(-time.Second), "")

	throttled := rt.Queues.Throttled
	rt.Queues.Throttled = &failingQueue{throttled}

	cron := &crons.FireContactsCron{FetchBatchSize: 100, TaskBatchSize: 100, FlowBatchSize: 100}
	_, err := cron.Run(ctx, rt)
	assert.ErrorContains(t, err, "boom")

	// fire should still be there to be retried
	assertdb.Query(t, rt.DB, `SELECT COUNT(*) FROM contacts_contactfire`).Returns(1)

	rt.Queues.Throttled = throttled

	res, err := cron.Run(ctx, rt)
	assert.NoError(t, err)
	assert.Equal(t, 1, res["campaign_points"])

	assertThrottledTasks(t, rt, 1)
	assertdb.Query(t, rt.DB, `SELECT COUNT(*) FROM contacts_contactfire`).Returns(0)
}

func assertThrottledTasks(t *testing.T, rt *runtime.Runtime, expected int) {
	t.Helper()

	vc := rt.VK.Get()
	defer vc.Close()

	size, err := rt.Queues.Throttled.Size(t.Context(), vc)
	require.NoError(t, err)
	assert.Equal(t, expected, size)
}
