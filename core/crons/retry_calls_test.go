package crons_test

import (
	"testing"

	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/mailroom/v26/core/crons"
	"github.com/nyaruka/mailroom/v26/core/ivr"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRetryCalls(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	// register our mock client
	ivr.RegisterService(models.ChannelType("ZZ"), testsuite.NewIVRServiceFactory)

	// update our twilio channel to be of type 'ZZ' and set max_concurrent_events to 1
	rt.DB.MustExec(`UPDATE channels_channel SET channel_type = 'ZZ', config = '{"max_concurrent_events": 1}' WHERE id = $1`, testdb.TwilioChannel.ID)

	// create a flow start for Ann
	start := models.NewFlowStart(testdb.Org1.ID, models.StartTypeTrigger, testdb.IVRFlow.ID).
		WithContactIDs([]models.ContactID{testdb.Ann.ID})
	err := models.InsertFlowStart(ctx, rt.DB, start)
	require.NoError(t, err)

	err = tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.StartFlow{FlowStart: start}, false)
	require.NoError(t, err)

	testsuite.IVRService.CallError = nil
	testsuite.IVRService.CallID = ivr.CallID("call1")

	testsuite.FlushTasks(t, rt)

	assertdb.Query(t, rt.DB, `SELECT COUNT(*) FROM ivr_call WHERE contact_id = $1 AND status = $2 AND external_id = $3`,
		testdb.Ann.ID, models.CallStatusWired, "call1").Returns(1)

	// change our call to be errored instead of wired
	rt.DB.MustExec(`UPDATE ivr_call SET status = 'E', next_attempt = NOW() WHERE external_id = 'call1';`)

	// fire our retries
	cron := &crons.RetryCallsCron{}
	res, err := cron.Run(ctx, rt)
	assert.NoError(t, err)
	assert.Equal(t, map[string]any{"retried": 1}, res)

	// should now be in wired state
	assertdb.Query(t, rt.DB, `SELECT COUNT(*) FROM ivr_call WHERE contact_id = $1 AND status = $2 AND external_id = $3`,
		testdb.Ann.ID, models.CallStatusWired, "call1").Returns(1)

	// a suspended workspace's calls are failed rather than requested again
	rt.DB.MustExec(`UPDATE ivr_call SET status = 'E', next_attempt = NOW() WHERE external_id = 'call1';`)
	testdb.Org1.SetStatus(t, rt, models.OrgStatusSuspended)
	testsuite.IVRService.CallID = ivr.CallID("call2")

	res, err = cron.Run(ctx, rt)
	assert.NoError(t, err)
	assert.Equal(t, map[string]any{"retried": 1}, res)

	assertdb.Query(t, rt.DB, `SELECT status, error_reason, next_attempt FROM ivr_call WHERE external_id = 'call1'`).
		Columns(map[string]any{"status": "F", "error_reason": "S", "next_attempt": nil})

	testdb.Org1.SetStatus(t, rt, models.OrgStatusActive)
	testsuite.IVRService.CallID = ivr.CallID("call1")

	// back to retry and make the channel inactive
	rt.DB.MustExec(`UPDATE ivr_call SET status = 'E', next_attempt = NOW() WHERE external_id = 'call1';`)
	rt.DB.MustExec(`UPDATE channels_channel SET deleted_on = NOW() WHERE id = $1`, testdb.TwilioChannel.ID)

	models.FlushCache()
	_, err = cron.Run(ctx, rt)
	assert.NoError(t, err)

	// this time should be failed
	assertdb.Query(t, rt.DB, `SELECT COUNT(*) FROM ivr_call WHERE contact_id = $1 AND status = $2 AND external_id = $3`,
		testdb.Ann.ID, models.CallStatusFailed, "call1").Returns(1)
}

func TestRetryCallsUnthrottled(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	ivr.RegisterService(models.ChannelType("ZZ"), testsuite.NewIVRServiceFactory)

	// no max concurrent calls so the channel can never be throttled
	rt.DB.MustExec(`UPDATE channels_channel SET channel_type = 'ZZ', config = '{}' WHERE id = $1`, testdb.TwilioChannel.ID)

	start := models.NewFlowStart(testdb.Org1.ID, models.StartTypeTrigger, testdb.IVRFlow.ID).
		WithContactIDs([]models.ContactID{testdb.Ann.ID, testdb.Bob.ID})
	require.NoError(t, models.InsertFlowStart(ctx, rt.DB, start))
	require.NoError(t, tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.StartFlow{FlowStart: start}, false))

	testsuite.IVRService.CallError = nil
	testsuite.IVRService.CallID = ivr.CallID("call1")

	testsuite.FlushTasks(t, rt)

	assertdb.Query(t, rt.DB, `SELECT COUNT(*) FROM ivr_call WHERE status = 'W'`).Returns(2)

	rt.DB.MustExec(`UPDATE ivr_call SET status = 'E', next_attempt = NOW()`)

	res, err := (&crons.RetryCallsCron{}).Run(ctx, rt)
	assert.NoError(t, err)
	assert.Equal(t, map[string]any{"retried": 2}, res)

	// both calls retried rather than the second being treated as throttled
	assertdb.Query(t, rt.DB, `SELECT COUNT(*) FROM ivr_call WHERE status = 'W'`).Returns(2)
}
