package tasks_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/centrifugo"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/mailroom/v26/core/models"
	_ "github.com/nyaruka/mailroom/v26/core/runner/handlers"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStartFlowTask(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testdb.InsertWaitingSession(t, rt, testdb.Org1, testdb.Cat, models.FlowTypeMessaging, nil, testdb.Favorites)

	vc := rt.VK.Get()
	defer vc.Close()

	// someone has the favorites flow open in the editor, so its starts publish their progress
	_, err := vc.Do("SET", centrifugo.SubscriptionKey(models.FlowSocket(testdb.Favorites.UUID)), "1")
	require.NoError(t, err)
	published := 0

	tcs := []struct {
		flowID                   models.FlowID
		groupIDs                 []models.GroupID
		excludeGroupIDs          []models.GroupID
		contactIDs               []models.ContactID
		createContact            bool
		query                    string
		excludeInAFlow           bool
		excludeStartedPreviously bool
		queue                    runtime.TaskQueue
		expectedContactCount     int
		expectedBatchCount       int
		expectedTotalCount       int
		expectedStatus           models.StartStatus
		expectedActiveRuns       map[models.FlowID]int
		expectedProgress         []string // events published to the favorites socket, if asserted
	}{
		{ // 0: empty flow start
			flowID:                   testdb.Favorites.ID,
			excludeInAFlow:           true,
			excludeStartedPreviously: true,
			queue:                    rt.Queues.Batch,
			expectedContactCount:     0,
			expectedBatchCount:       0,
			expectedTotalCount:       0,
			expectedStatus:           models.StartStatusCompleted,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 1, testdb.PickANumber.ID: 0, testdb.BackgroundFlow.ID: 0},
			expectedProgress: []string{
				`{"type": "start_progress", "start_uuid": "%s", "status": "completed", "progress": {"current": 0, "total": 0}}`,
			},
		},
		{ // 1: single group
			flowID:                   testdb.Favorites.ID,
			groupIDs:                 []models.GroupID{testdb.DoctorsGroup.ID},
			excludeInAFlow:           true,
			excludeStartedPreviously: true,
			queue:                    rt.Queues.Batch,
			expectedContactCount:     121,
			expectedBatchCount:       5,
			expectedTotalCount:       121,
			expectedStatus:           models.StartStatusCompleted,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 122, testdb.PickANumber.ID: 0, testdb.BackgroundFlow.ID: 0},
		},
		{ // 2: group and contact (but all already active)
			flowID:                   testdb.Favorites.ID,
			groupIDs:                 []models.GroupID{testdb.DoctorsGroup.ID},
			contactIDs:               []models.ContactID{testdb.Ann.ID},
			excludeInAFlow:           true,
			excludeStartedPreviously: true,
			queue:                    rt.Queues.Batch,
			expectedContactCount:     121,
			expectedBatchCount:       0,
			expectedTotalCount:       0,
			expectedStatus:           models.StartStatusCompleted,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 122, testdb.PickANumber.ID: 0, testdb.BackgroundFlow.ID: 0},
		},
		{ // 3: don't exclude started previously
			flowID:                   testdb.Favorites.ID,
			contactIDs:               []models.ContactID{testdb.Ann.ID},
			excludeInAFlow:           false,
			excludeStartedPreviously: false,
			queue:                    rt.Queues.Realtime,
			expectedContactCount:     1,
			expectedBatchCount:       1,
			expectedTotalCount:       1,
			expectedStatus:           models.StartStatusCompleted,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 122, testdb.PickANumber.ID: 0, testdb.BackgroundFlow.ID: 0},
		},
		{ // 4: previous group and one new contact
			flowID:                   testdb.Favorites.ID,
			groupIDs:                 []models.GroupID{testdb.DoctorsGroup.ID},
			contactIDs:               []models.ContactID{testdb.Bob.ID},
			excludeStartedPreviously: true,
			queue:                    rt.Queues.Batch,
			expectedContactCount:     122,
			expectedBatchCount:       1,
			expectedTotalCount:       1,
			expectedStatus:           models.StartStatusCompleted,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 123, testdb.PickANumber.ID: 0, testdb.BackgroundFlow.ID: 0},
		},
		{ // 5: single contact, no restart
			flowID:                   testdb.Favorites.ID,
			contactIDs:               []models.ContactID{testdb.Bob.ID},
			excludeStartedPreviously: true,
			queue:                    rt.Queues.Realtime,
			expectedContactCount:     1,
			expectedBatchCount:       0,
			expectedTotalCount:       0,
			expectedStatus:           models.StartStatusCompleted,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 123, testdb.PickANumber.ID: 0, testdb.BackgroundFlow.ID: 0},
		},
		{ // 6: single contact, include active, but no restart
			flowID:                   testdb.Favorites.ID,
			contactIDs:               []models.ContactID{testdb.Bob.ID},
			excludeInAFlow:           false,
			excludeStartedPreviously: true,
			queue:                    rt.Queues.Realtime,
			expectedContactCount:     1,
			expectedBatchCount:       0,
			expectedTotalCount:       0,
			expectedStatus:           models.StartStatusCompleted,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 123, testdb.PickANumber.ID: 0, testdb.BackgroundFlow.ID: 0},
		},
		{ // 7: single contact, include active and restart
			flowID:                   testdb.Favorites.ID,
			contactIDs:               []models.ContactID{testdb.Bob.ID},
			excludeInAFlow:           false,
			excludeStartedPreviously: false,
			queue:                    rt.Queues.Realtime,
			expectedContactCount:     1,
			expectedBatchCount:       1,
			expectedTotalCount:       1,
			expectedStatus:           models.StartStatusCompleted,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 123, testdb.PickANumber.ID: 0, testdb.BackgroundFlow.ID: 0},
		},
		{ // 8: query start
			flowID:                   testdb.Favorites.ID,
			query:                    "bob",
			excludeInAFlow:           false,
			excludeStartedPreviously: false,
			queue:                    rt.Queues.Realtime,
			expectedContactCount:     1,
			expectedBatchCount:       1,
			expectedTotalCount:       1,
			expectedStatus:           models.StartStatusCompleted,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 123, testdb.PickANumber.ID: 0, testdb.BackgroundFlow.ID: 0},
		},
		{ // 9: query start with invalid query
			flowID:                   testdb.Favorites.ID,
			query:                    "xyz = 45",
			excludeInAFlow:           false,
			excludeStartedPreviously: false,
			queue:                    rt.Queues.Realtime,
			expectedContactCount:     0,
			expectedBatchCount:       0,
			expectedTotalCount:       0,
			expectedStatus:           models.StartStatusFailed,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 123, testdb.PickANumber.ID: 0, testdb.BackgroundFlow.ID: 0},
			expectedProgress: []string{
				`{"type": "start_progress", "start_uuid": "%s", "status": "failed", "progress": {"current": 0, "total": 0}}`,
			},
		},
		{ // 10: new contact
			flowID:               testdb.Favorites.ID,
			createContact:        true,
			queue:                rt.Queues.Realtime,
			expectedContactCount: 1,
			expectedBatchCount:   1,
			expectedTotalCount:   1,
			expectedStatus:       models.StartStatusCompleted,
			expectedActiveRuns:   map[models.FlowID]int{testdb.Favorites.ID: 124, testdb.PickANumber.ID: 0, testdb.BackgroundFlow.ID: 0},
		},
		{ // 11: other messaging flow
			flowID:                   testdb.PickANumber.ID,
			contactIDs:               []models.ContactID{testdb.Bob.ID},
			excludeInAFlow:           false,
			excludeStartedPreviously: true,
			queue:                    rt.Queues.Realtime,
			expectedContactCount:     1,
			expectedBatchCount:       1,
			expectedTotalCount:       1,
			expectedStatus:           models.StartStatusCompleted,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 123, testdb.PickANumber.ID: 1, testdb.BackgroundFlow.ID: 0},
		},
		{ // 12: background flow
			flowID:                   testdb.BackgroundFlow.ID,
			contactIDs:               []models.ContactID{testdb.Bob.ID},
			excludeInAFlow:           false,
			excludeStartedPreviously: true,
			queue:                    rt.Queues.Realtime,
			expectedContactCount:     1,
			expectedBatchCount:       1,
			expectedTotalCount:       1,
			expectedStatus:           models.StartStatusCompleted,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 123, testdb.PickANumber.ID: 1, testdb.BackgroundFlow.ID: 0},
		},
		{ // 13: exclude group
			flowID:                   testdb.Favorites.ID,
			contactIDs:               []models.ContactID{testdb.Ann.ID, testdb.Bob.ID},
			excludeGroupIDs:          []models.GroupID{testdb.DoctorsGroup.ID}, // should exclude Ann
			excludeInAFlow:           false,
			excludeStartedPreviously: false,
			queue:                    rt.Queues.Realtime,
			expectedContactCount:     1,
			expectedBatchCount:       1,
			expectedTotalCount:       1,
			expectedStatus:           models.StartStatusCompleted,
			expectedActiveRuns:       map[models.FlowID]int{testdb.Favorites.ID: 124, testdb.PickANumber.ID: 0, testdb.BackgroundFlow.ID: 0},
		},
	}

	for i, tc := range tcs {
		testsuite.IndexContacts(t, rt)

		// handle our start task
		start := models.NewFlowStart(testdb.Org1.ID, models.StartTypeManual, tc.flowID).
			WithGroupIDs(tc.groupIDs).
			WithExcludeGroupIDs(tc.excludeGroupIDs).
			WithContactIDs(tc.contactIDs).
			WithQuery(tc.query).
			WithExcludeInAFlow(tc.excludeInAFlow).
			WithExcludeStartedPreviously(tc.excludeStartedPreviously).
			WithCreateContact(tc.createContact)

		err = models.InsertFlowStart(ctx, rt.DB, start)
		assert.NoError(t, err, "%d: failed to insert start", i)

		err = tasks.Queue(ctx, rt, tc.queue, testdb.Org1.ID, &tasks.StartFlow{FlowStart: start}, false)
		assert.NoError(t, err, "%d: failed to queue start task", i)

		taskCounts := testsuite.FlushTasks(t, rt)

		// assert our count of batches
		assert.Equal(t, tc.expectedBatchCount, taskCounts["start_flow_batch"], "%d: unexpected batch count", i)

		// assert our count of total flow runs created
		assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun WHERE flow_id = $1 AND start_id = $2`, tc.flowID, start.ID).Returns(tc.expectedTotalCount, "%d: unexpected total run count", i)

		// assert final status
		assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowstart where status = $2 AND id = $1`, start.ID, tc.expectedStatus).Returns(1, "%d: status mismatch", i)

		// assert final contact count
		if tc.expectedStatus != models.StartStatusFailed {
			assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowstart where contact_count = $2 AND id = $1`, []any{start.ID, tc.expectedContactCount}, 1, "%d: contact count mismatch", i)
		}

		// assert count of active runs by flow
		for flowID, activeRuns := range tc.expectedActiveRuns {
			assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun WHERE status = 'W' AND flow_id = $1`, flowID).Returns(activeRuns, "%d: active runs mismatch for flow #%d", i, flowID)
		}

		// assert what this start published to the favorites socket, where the case says
		sent := testsuite.CentrifugoHistory(t, rt, models.FlowSocket(testdb.Favorites.UUID))
		if tc.expectedProgress != nil {
			require.Len(t, sent[published:], len(tc.expectedProgress), "%d: published event count mismatch", i)
			for j, e := range tc.expectedProgress {
				assert.JSONEq(t, fmt.Sprintf(e, start.UUID), string(sent[published+j]), "%d: published event %d mismatch", i, j)
			}
		}
		published = len(sent)
	}

	// only the start which creates a contact added one
	testsuite.AssertNewContactTallies(t, rt, map[string]int{"O1|contacts/new:other": 1})
}

func TestStartFlowTaskExcludesOpenTickets(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testdb.InsertOpenTicket(t, rt, "01992f54-5ab6-717a-a39e-e8ca91fb7262", testdb.Org1, testdb.Bob, testdb.DefaultTopic, time.Now(), nil)

	start := models.NewFlowStart(testdb.Org1.ID, models.StartTypeManual, testdb.SingleMessage.ID).
		WithContactIDs([]models.ContactID{testdb.Ann.ID, testdb.Bob.ID})

	err := tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.StartFlow{FlowStart: start}, false)
	assert.NoError(t, err)
	testsuite.FlushTasks(t, rt)

	assertdb.Query(t, rt.DB, `SELECT contact_id FROM flows_flowrun WHERE flow_id = $1`, testdb.SingleMessage.ID).Returns(int64(testdb.Ann.ID))

	// background flows don't interrupt so contacts with open tickets aren't excluded
	start = models.NewFlowStart(testdb.Org1.ID, models.StartTypeManual, testdb.BackgroundFlow.ID).
		WithContactIDs([]models.ContactID{testdb.Ann.ID, testdb.Bob.ID})

	err = tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.StartFlow{FlowStart: start}, false)
	assert.NoError(t, err)
	testsuite.FlushTasks(t, rt)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun WHERE flow_id = $1`, testdb.BackgroundFlow.ID).Returns(2)
}

func TestStartFlowTaskFlowActionLimit(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testsuite.IndexContacts(t, rt)

	// flow action starts are capped, e.g. from a group
	start := models.NewFlowStart(testdb.Org1.ID, models.StartTypeFlowAction, testdb.BackgroundFlow.ID).
		WithGroupIDs([]models.GroupID{testdb.DoctorsGroup.ID})

	err := tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.StartFlow{FlowStart: start}, false)
	assert.NoError(t, err)
	testsuite.FlushTasks(t, rt)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun WHERE flow_id = $1`, testdb.BackgroundFlow.ID).Returns(100)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun r JOIN contacts_contactgroup_contacts g ON g.contact_id = r.contact_id WHERE r.flow_id = $1 AND g.contactgroup_id = $2`, testdb.BackgroundFlow.ID, testdb.DoctorsGroup.ID).Returns(100)

	// but can still start several explicit contacts
	start = models.NewFlowStart(testdb.Org1.ID, models.StartTypeFlowAction, testdb.SingleMessage.ID).
		WithContactIDs([]models.ContactID{testdb.Ann.ID, testdb.Bob.ID})

	err = tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.StartFlow{FlowStart: start}, false)
	assert.NoError(t, err)
	testsuite.FlushTasks(t, rt)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun WHERE flow_id = $1`, testdb.SingleMessage.ID).Returns(2)

	// and queries only start a single contact
	start = models.NewFlowStart(testdb.Org1.ID, models.StartTypeFlowAction, testdb.PickANumber.ID).
		WithQuery(`group = "Doctors"`)

	err = tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.StartFlow{FlowStart: start}, false)
	assert.NoError(t, err)
	testsuite.FlushTasks(t, rt)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun WHERE flow_id = $1`, testdb.PickANumber.ID).Returns(1)

	// whereas other start types aren't limited
	start = models.NewFlowStart(testdb.Org1.ID, models.StartTypeManual, testdb.Favorites.ID).
		WithGroupIDs([]models.GroupID{testdb.DoctorsGroup.ID})

	err = tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.StartFlow{FlowStart: start}, false)
	assert.NoError(t, err)
	testsuite.FlushTasks(t, rt)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun WHERE flow_id = $1`, testdb.Favorites.ID).Returns(121)
}

func TestStartFlowTaskNonPersistedStart(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	// create a start and start it...
	start := models.NewFlowStart(models.OrgID(1), models.StartTypeManual, testdb.SingleMessage.ID).
		WithContactIDs([]models.ContactID{testdb.Ann.ID, testdb.Bob.ID})

	err := tasks.Queue(ctx, rt, rt.Queues.Throttled, testdb.Org1.ID, &tasks.StartFlow{FlowStart: start}, false)
	assert.NoError(t, err)
	testsuite.FlushTasks(t, rt)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowrun`).Returns(2)
}

func TestStartFlowTaskSuspended(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testdb.Org1.SetStatus(t, rt, models.OrgStatusSuspended)

	start := models.NewFlowStart(testdb.Org1.ID, models.StartTypeManual, testdb.SingleMessage.ID).
		WithContactIDs([]models.ContactID{testdb.Ann.ID, testdb.Bob.ID})
	err := models.InsertFlowStart(ctx, rt.DB, start)
	require.NoError(t, err)

	err = tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.StartFlow{FlowStart: start}, false)
	require.NoError(t, err)

	taskCounts := testsuite.FlushTasks(t, rt)
	assert.Equal(t, map[string]int{"start_flow": 1}, taskCounts)

	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowstart WHERE id = $1`, start.ID).Returns("F")
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM flows_flowsession`).Returns(0)
}
