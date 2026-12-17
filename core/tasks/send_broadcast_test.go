package tasks_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/elastic"
	"github.com/nyaruka/gocommon/i18n"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/gocommon/uuids"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/mailroom/v26/core/models"
	_ "github.com/nyaruka/mailroom/v26/core/runner/handlers"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/nyaruka/vkutil/assertvk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBroadcastsFromEvents(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	eng := i18n.Language("eng")
	basic := core.BroadcastTranslations{eng: {Text: "hello world"}}

	doctors := assets.NewGroupReference(testdb.DoctorsGroup.UUID, "Doctors")
	ann := core.NewContactReference(testdb.Ann.UUID, "Ann")

	// add an extra URN fo Ann
	testdb.InsertContactURN(t, rt, testdb.Org1, testdb.Ann, urns.URN("tel:+12065550100"), 1001, nil)

	// change Cat's URN to an invalid twitter URN so it can't be sent
	rt.DB.MustExec(`UPDATE contacts_contacturn SET identity = 'twitter:invalid-urn', scheme = 'twitter', path='invalid-urn' WHERE id = $1`, testdb.Cat.URNID)
	cat := core.NewContactReference(testdb.Cat.UUID, "Cat")
	catOnly := []*core.ContactReference{cat}

	tcs := []struct {
		translations       core.BroadcastTranslations
		baseLanguage       i18n.Language
		groups             []*assets.GroupReference
		contacts           []*core.ContactReference
		urns               []urns.URN
		queue              runtime.TaskQueue
		expectedBatchCount int
		expectedMsgCount   int
		expectedMsgText    string
	}{
		{ // 0
			translations:       basic,
			baseLanguage:       eng,
			groups:             []*assets.GroupReference{doctors},
			contacts:           nil,
			urns:               nil,
			queue:              rt.Queues.Batch,
			expectedBatchCount: 2,
			expectedMsgCount:   121,
			expectedMsgText:    "hello world",
		},
		{ // 1
			translations:       basic,
			baseLanguage:       eng,
			groups:             []*assets.GroupReference{doctors},
			contacts:           catOnly,
			urns:               nil,
			queue:              rt.Queues.Batch,
			expectedBatchCount: 2,
			expectedMsgCount:   122,
			expectedMsgText:    "hello world",
		},
		{ // 2
			translations:       basic,
			baseLanguage:       eng,
			groups:             nil,
			contacts:           catOnly,
			urns:               nil,
			queue:              rt.Queues.Realtime,
			expectedBatchCount: 1,
			expectedMsgCount:   1,
			expectedMsgText:    "hello world",
		},
		{ // 3
			translations:       basic,
			baseLanguage:       eng,
			groups:             []*assets.GroupReference{doctors},
			contacts:           []*core.ContactReference{ann},
			urns:               nil,
			queue:              rt.Queues.Batch,
			expectedBatchCount: 2,
			expectedMsgCount:   121,
			expectedMsgText:    "hello world",
		},
		{ // 4
			translations:       basic,
			baseLanguage:       eng,
			groups:             nil,
			contacts:           []*core.ContactReference{ann},
			urns:               nil,
			queue:              rt.Queues.Realtime,
			expectedBatchCount: 1,
			expectedMsgCount:   1,
			expectedMsgText:    "hello world",
		},
		{ // 5
			translations:       basic,
			baseLanguage:       eng,
			groups:             nil,
			contacts:           []*core.ContactReference{ann},
			urns:               []urns.URN{urns.URN("tel:+12065550100")},
			queue:              rt.Queues.Realtime,
			expectedBatchCount: 1,
			expectedMsgCount:   1,
			expectedMsgText:    "hello world",
		},
		{ // 6
			translations:       basic,
			baseLanguage:       eng,
			groups:             nil,
			contacts:           []*core.ContactReference{ann},
			urns:               []urns.URN{urns.URN("tel:+250700000001")},
			queue:              rt.Queues.Realtime,
			expectedBatchCount: 1,
			expectedMsgCount:   2,
			expectedMsgText:    "hello world",
		},
		{ // 7
			translations:       basic,
			baseLanguage:       eng,
			groups:             nil,
			contacts:           nil,
			urns:               []urns.URN{urns.URN("tel:+250700000001")},
			queue:              rt.Queues.Realtime,
			expectedBatchCount: 1,
			expectedMsgCount:   1,
			expectedMsgText:    "hello world",
		},
	}

	lastNow := time.Now()
	time.Sleep(10 * time.Millisecond)

	for i, tc := range tcs {
		testsuite.IndexContacts(t, rt)

		// handle our start task
		event := events.NewBroadcastCreated(tc.translations, tc.baseLanguage, tc.groups, tc.contacts, "", tc.urns, nil, nil)
		bcast, err := models.NewBroadcastFromEvent(ctx, rt.DB, oa, event)
		assert.NoError(t, err)

		err = tasks.Queue(ctx, rt, tc.queue, testdb.Org1.ID, &tasks.SendBroadcast{Broadcast: bcast}, false)
		assert.NoError(t, err)

		taskCounts := testsuite.FlushTasks(t, rt)

		// assert the tasks that were run
		assert.Equal(t, map[string]int{"send_broadcast": 1, "send_broadcast_batch": tc.expectedBatchCount}, taskCounts, "%d: unexpected tasks", i)

		// assert our count of total msgs created
		assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE org_id = 1 AND created_on > $1 AND text = $2`, lastNow, tc.expectedMsgText).
			Returns(tc.expectedMsgCount, "%d: unexpected msg count", i)

		lastNow = time.Now()
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSendBroadcastToURNsIndexesCreatedContacts(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	// send a broadcast to a URN that doesn't belong to an existing contact
	bcast := models.NewBroadcast(
		oa.OrgID(),
		core.BroadcastTranslations{"eng": {Text: "hello"}},
		"eng",
		false,
		nil,
		nil,
		[]urns.URN{"tel:+16055550133"},
		"",
		models.NoExclusions,
		testdb.Admin.ID,
	)
	err = models.InsertBroadcast(ctx, rt.DB, bcast)
	require.NoError(t, err)

	err = tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.SendBroadcast{Broadcast: bcast}, false)
	require.NoError(t, err)

	testsuite.FlushTasks(t, rt)

	// a contact should have been created for the URN and sent the broadcast message
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contacturn WHERE identity = 'tel:+16055550133'`).Returns(1)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE org_id = 1 AND text = 'hello'`).Returns(1)

	// and the created contact should have been indexed
	rt.ES.Writer.Flush()
	_, err = rt.ES.Client.Indices.Refresh().Index(rt.Config.ElasticContactsIndex).Do(ctx)
	require.NoError(t, err)

	src := map[string]any{"query": elastic.Nested("urns", elastic.Term("urns.path.keyword", "+16055550133"))}
	resp, err := rt.ES.Client.Count().Index(rt.Config.ElasticContactsIndex).Raw(bytes.NewReader(jsonx.MustMarshal(src))).Do(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), resp.Count, "expected created contact to be indexed")
}

func TestSendBroadcastTask(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	rt.DB.MustExec(`UPDATE orgs_org SET flow_languages = '{"eng", "spa"}' WHERE id = $1`, testdb.Org1.ID)

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshOrg)
	assert.NoError(t, err)

	// add an extra URN for Ann, change Cat's language to Spanish, and mark Bob as seen recently
	testdb.InsertContactURN(t, rt, testdb.Org1, testdb.Ann, urns.URN("tel:+12065550100"), 1001, nil)
	rt.DB.MustExec(`UPDATE contacts_contact SET language = 'spa', modified_on = NOW() WHERE id = $1`, testdb.Cat.ID)
	rt.DB.MustExec(`UPDATE contacts_contact SET last_seen_on = NOW() - interval '45 days', modified_on = NOW() WHERE id = $1`, testdb.Bob.ID)

	testsuite.IndexContacts(t, rt)

	tcs := []struct {
		translations    core.BroadcastTranslations
		baseLanguage    i18n.Language
		expressions     bool
		groupIDs        []models.GroupID
		contactIDs      []models.ContactID
		URNs            []urns.URN
		query           string
		exclusions      models.Exclusions
		createdByID     models.UserID
		queue           runtime.TaskQueue
		expectedBatches int
		expectedMsgs    map[string]int
	}{
		{
			translations: core.BroadcastTranslations{
				"eng": {Text: "hello world"},
			},
			baseLanguage:    "eng",
			expressions:     false,
			groupIDs:        []models.GroupID{testdb.DoctorsGroup.ID},
			contactIDs:      []models.ContactID{testdb.Ann.ID, testdb.Bob.ID},
			exclusions:      models.NoExclusions,
			createdByID:     testdb.Admin.ID,
			queue:           rt.Queues.Batch,
			expectedBatches: 2,
			expectedMsgs:    map[string]int{"hello world": 122},
		},
		{
			translations: core.BroadcastTranslations{
				"eng": {Text: "hi @(title(contact.name)) from @globals.org_name goflow URN: @urns.tel Gender: @fields.gender"},
			},
			baseLanguage:    "eng",
			expressions:     true,
			contactIDs:      []models.ContactID{testdb.Ann.ID},
			exclusions:      models.NoExclusions,
			createdByID:     testdb.Operator.ID,
			queue:           rt.Queues.Realtime,
			expectedBatches: 1,
			expectedMsgs:    map[string]int{"hi Ann from TextIt goflow URN: tel:+12065550100 Gender: F": 1},
		},
		{
			translations: core.BroadcastTranslations{
				"eng": {Text: "hello"},
				"spa": {Text: "hola"},
			},
			baseLanguage:    "eng",
			expressions:     true,
			query:           "name = Ann OR name = Cat OR name = Bob",
			exclusions:      models.NoExclusions,
			queue:           rt.Queues.Batch,
			expectedBatches: 1,
			expectedMsgs:    map[string]int{"hello": 2, "hola": 1},
		},
		{
			translations: core.BroadcastTranslations{
				"eng": {Text: "goodbye"},
				"spa": {Text: "chau"},
			},
			baseLanguage:    "eng",
			expressions:     true,
			query:           "name = Ann OR name = Cat OR name = Bob",
			exclusions:      models.Exclusions{NotSeenSinceDays: 60},
			queue:           rt.Queues.Batch,
			expectedBatches: 1,
			expectedMsgs:    map[string]int{"goodbye": 1},
		},
	}

	// tallies are by the UTC day messages are created on
	now := time.Now()
	dates.SetNowFunc(dates.NewFixedNow(now))
	defer dates.SetNowFunc(time.Now)

	for i, tc := range tcs {
		bcast := models.NewBroadcast(oa.OrgID(), tc.translations, tc.baseLanguage, tc.expressions, tc.groupIDs, tc.contactIDs, tc.URNs, tc.query, tc.exclusions, tc.createdByID)
		err := models.InsertBroadcast(ctx, rt.DB, bcast)
		assert.NoError(t, err)

		task := &tasks.SendBroadcast{Broadcast: bcast}

		err = tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, task, false)
		assert.NoError(t, err)

		taskCounts := testsuite.FlushTasks(t, rt)

		// assert our count of batches
		assert.Equal(t, tc.expectedBatches, taskCounts["send_broadcast_batch"], "%d: unexpected batch count", i)

		// assert our count of msgs created
		actualMsgs := make(map[string]int)
		rows, err := rt.DB.QueryContext(ctx, `SELECT text, count(*) FROM msgs_msg WHERE org_id = 1 AND broadcast_id = $1 GROUP BY text`, bcast.ID)
		require.NoError(t, err)
		defer rows.Close()
		for rows.Next() {
			var text string
			var count int
			require.NoError(t, rows.Scan(&text, &count))
			actualMsgs[text] = count
		}

		assert.Equal(t, tc.expectedMsgs, actualMsgs, "%d: msg count mismatch", i)
	}

	// every message with a channel is tallied
	today := now.UTC().Format(time.DateOnly)
	assertvk.HGetAll(t, vc, "{tallies}:live", map[string]string{
		"C10000|text:out@" + today:  "7",
		"C10003|text:out@" + today:  "120",
		"O1|msgs/text:out@" + today: "127",
	})
}

func TestSendBroadcastTaskSuspended(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	newBroadcast := func() *models.Broadcast {
		bcast := models.NewBroadcast(testdb.Org1.ID, core.BroadcastTranslations{"eng": {Text: "hi"}}, "eng", false, nil, []models.ContactID{testdb.Ann.ID, testdb.Bob.ID}, nil, "", models.NoExclusions, testdb.Admin.ID)
		require.NoError(t, models.InsertBroadcast(ctx, rt.DB, bcast))
		return bcast
	}

	// a broadcast whose batch was queued before the workspace was suspended
	bcast1 := newBroadcast()
	batch := bcast1.CreateBatch([]models.ContactID{testdb.Ann.ID, testdb.Bob.ID}, nil)
	err := tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.SendBroadcastBatch{BatchTask: tasks.BatchTask{BatchOwnerUUID: uuids.UUID(bcast1.UUID), TotalBatches: 1}, BroadcastBatch: batch}, false)
	require.NoError(t, err)

	testdb.Org1.SetStatus(t, rt, models.OrgStatusSuspended)

	// and one created after
	bcast2 := newBroadcast()
	err = tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.SendBroadcast{Broadcast: bcast2}, false)
	require.NoError(t, err)

	taskCounts := testsuite.FlushTasks(t, rt)
	assert.Equal(t, map[string]int{"send_broadcast": 1, "send_broadcast_batch": 1}, taskCounts)

	assertdb.Query(t, rt.DB, `SELECT status FROM msgs_broadcast WHERE id = $1`, bcast1.ID).Returns("F")
	assertdb.Query(t, rt.DB, `SELECT status FROM msgs_broadcast WHERE id = $1`, bcast2.ID).Returns("F")
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg`).Returns(0)
}

func TestSendBroadcastTaskNonPersistentLimit(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	defer func(l int) { tasks.NonPersistentBroadcastLimit = l }(tasks.NonPersistentBroadcastLimit)
	tasks.NonPersistentBroadcastLimit = 2

	testsuite.IndexContacts(t, rt)

	contactIDs := []models.ContactID{testdb.Ann.ID, testdb.Bob.ID, testdb.Cat.ID}
	newBroadcast := func(text, query string) *models.Broadcast {
		var ids []models.ContactID
		if query == "" {
			ids = contactIDs
		}
		return models.NewBroadcast(testdb.Org1.ID, core.BroadcastTranslations{"eng": {Text: text}}, "eng", false, nil, ids, nil, query, models.NoExclusions, testdb.Admin.ID)
	}

	// non-persistent broadcasts are truncated to the limit, whether to explicit contacts or a query
	err := tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.SendBroadcast{Broadcast: newBroadcast("flow", "")}, false)
	require.NoError(t, err)
	err = tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.SendBroadcast{Broadcast: newBroadcast("flow query", "name = Ann OR name = Cat OR name = Bob")}, false)
	require.NoError(t, err)

	// a persistent broadcast isn't
	persisted := newBroadcast("persisted", "")
	require.NoError(t, models.InsertBroadcast(ctx, rt.DB, persisted))
	err = tasks.Queue(ctx, rt, rt.Queues.Batch, testdb.Org1.ID, &tasks.SendBroadcast{Broadcast: persisted}, false)
	require.NoError(t, err)

	testsuite.FlushTasks(t, rt)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE text = 'flow'`).Returns(2)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE text = 'flow query'`).Returns(2)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE text = 'persisted'`).Returns(3)
}

func TestSendBroadcastBatchFailure(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	bcast := models.NewBroadcast(testdb.Org1.ID, core.BroadcastTranslations{"eng": {Text: "hi"}}, "eng", false, nil, []models.ContactID{testdb.Ann.ID}, nil, "", models.NoExclusions, testdb.Admin.ID)
	ownerUUID := uuids.UUID(bcast.UUID)

	tasks.RecordQueued(ctx, rt, ownerUUID, &tasks.BatchInfo{Type: tasks.TypeSendBroadcastBatch, OrgID: testdb.Org1.ID, Total: 1})

	task := &tasks.SendBroadcastBatch{
		BatchTask:      tasks.BatchTask{BatchOwnerUUID: ownerUUID, TotalBatches: 1},
		BroadcastBatch: bcast.CreateBatch([]models.ContactID{testdb.Ann.ID}, nil),
	}

	// batch fails by running out its context but is still recorded as complete
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	assert.Error(t, task.Perform(cancelled, rt, oa, testTaskID))

	inFlight, err := tasks.GetBatchTasks(ctx, rt.VK, 10)
	require.NoError(t, err)
	assert.Len(t, inFlight, 0)
}
