package ctasks_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	valkey "github.com/gomodule/redigo/redis"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/mailroom/v26/core/ivr"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/search"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMsgReceivedTask(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	ivr.RegisterService(models.ChannelType("T"), testsuite.NewIVRServiceFactory)

	// create a disabled channel
	disabled := testdb.InsertChannel(t, rt, testdb.Org1, "TG", "Deleted", "1234567", []string{"telegram"}, "SR", map[string]any{})
	rt.DB.MustExec(`UPDATE channels_channel SET is_enabled = false WHERE id = $1`, disabled.ID)

	testdb.InsertKeywordTrigger(t, rt, testdb.Org1, testdb.Favorites, []string{"start"}, models.MatchOnly, nil, nil, nil)
	testdb.InsertKeywordTrigger(t, rt, testdb.Org1, testdb.IVRFlow, []string{"ivr"}, models.MatchOnly, nil, nil, nil)

	testdb.InsertKeywordTrigger(t, rt, testdb.Org2, testdb.Org2Favorites, []string{"start"}, models.MatchOnly, nil, nil, nil)
	testdb.InsertCatchallTrigger(t, rt, testdb.Org2, testdb.Org2SingleMessage, nil, nil, nil)

	// create a blocked contact
	blocked := testdb.InsertContact(t, rt, testdb.Org1, "2fc8601a-93eb-43a1-892c-9ff5fa291357", "Blocked", "eng", models.ContactStatusBlocked)

	// create a deleted contact
	deleted := testdb.InsertContact(t, rt, testdb.Org1, "116e40b1-cecb-4be7-9dea-1a21141a05bc", "Del", "eng", models.ContactStatusActive)
	rt.DB.MustExec(`UPDATE contacts_contact SET deleted_on = NOW() WHERE id = $1`, deleted.ID)

	// give Ann, Bob and the blocked contact some tickets...
	openTickets := map[*testdb.Contact][]*testdb.Ticket{
		testdb.Ann: {
			testdb.InsertOpenTicket(t, rt, "01992f54-5ab6-717a-a39e-e8ca91fb7262", testdb.Org1, testdb.Ann, testdb.DefaultTopic, time.Now(), nil),
		},
		blocked: {
			testdb.InsertOpenTicket(t, rt, "01992f54-5ab6-725e-be9c-0c6407efd755", testdb.Org1, blocked, testdb.DefaultTopic, time.Now(), nil),
		},
	}
	closedTickets := map[*testdb.Contact][]*testdb.Ticket{
		testdb.Ann: {
			testdb.InsertClosedTicket(t, rt, "01992f54-5ab6-7498-a7f2-6aa246e45cfe", testdb.Org1, testdb.Ann, testdb.DefaultTopic, nil),
		},
		testdb.Bob: {
			testdb.InsertClosedTicket(t, rt, "01992f54-5ab6-7658-a5d4-bdb05863ec56", testdb.Org1, testdb.Bob, testdb.DefaultTopic, nil),
		},
	}

	rt.DB.MustExec(`UPDATE tickets_ticket SET last_activity_on = '2021-01-01T00:00:00Z'`)

	// clear all of Dan's URNs
	rt.DB.MustExec(`UPDATE contacts_contacturn SET contact_id = NULL WHERE contact_id = $1`, testdb.Dan.ID)

	models.FlushCache()

	// insert a dummy message into the database that will get the updates from handling each message event which pretends to be it
	dbMsg := testdb.InsertIncomingMsg(t, rt, testdb.Org1, "0199bad8-f98d-75a3-b641-2718a25ac3f5", testdb.TwilioChannel, testdb.Ann, "", models.MsgStatusPending, "")

	tcs := []struct {
		preHook             func()
		org                 *testdb.Org
		channel             *testdb.Channel
		contact             *testdb.Contact
		text                string
		inboxOnly           bool
		expectedArchived    bool
		expectedReplyText   string
		expectedReplyStatus models.MsgStatus
		expectedFlow        *testdb.Flow
	}{
		{ // 0: no trigger match, inbox message
			org:     testdb.Org1,
			channel: testdb.TwilioChannel,
			contact: testdb.Bob,
			text:    "noop",
		},
		{ // 1: no trigger match, inbox message (trigger is keyword only)
			org:     testdb.Org1,
			channel: testdb.TwilioChannel,
			contact: testdb.Bob,
			text:    "start other",
		},
		{ // 2: keyword trigger match, flow message
			org:                 testdb.Org1,
			channel:             testdb.TwilioChannel,
			contact:             testdb.Bob,
			text:                "start",
			expectedReplyText:   "What is your favorite color?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Favorites,
		},
		{ // 3:
			org:                 testdb.Org1,
			channel:             testdb.TwilioChannel,
			contact:             testdb.Bob,
			text:                "purple",
			expectedReplyText:   "I don't know that color. Try again.",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Favorites,
		},
		{ // 4:
			org:                 testdb.Org1,
			channel:             testdb.TwilioChannel,
			contact:             testdb.Bob,
			text:                "blue",
			expectedReplyText:   "Good choice, I like Blue too! What is your favorite beer?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Favorites,
		},
		{ // 5:
			org:                 testdb.Org1,
			channel:             testdb.TwilioChannel,
			contact:             testdb.Bob,
			text:                "MUTZIG",
			expectedReplyText:   "Mmmmm... delicious Mutzig. If only they made blue Mutzig! Lastly, what is your name?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Favorites,
		},
		{ // 6:
			org:                 testdb.Org1,
			channel:             testdb.TwilioChannel,
			contact:             testdb.Bob,
			text:                "Bob",
			expectedReplyText:   "Thanks Bob, we are all done!",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Favorites,
		},
		{ // 7:
			org:     testdb.Org1,
			channel: testdb.TwilioChannel,
			contact: testdb.Bob,
			text:    "noop",
		},
		{ // 8:
			org:                 testdb.Org2,
			channel:             testdb.Org2Channel,
			contact:             testdb.Org2Contact,
			text:                "other",
			expectedReplyText:   "Hey, how are you?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Org2SingleMessage,
		},
		{ // 9:
			org:                 testdb.Org2,
			channel:             testdb.Org2Channel,
			contact:             testdb.Org2Contact,
			text:                "start",
			expectedReplyText:   "What is your favorite color?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Org2Favorites,
		},
		{ // 10:
			org:                 testdb.Org2,
			channel:             testdb.Org2Channel,
			contact:             testdb.Org2Contact,
			text:                "green",
			expectedReplyText:   "Good choice, I like Green too! What is your favorite beer?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Org2Favorites,
		},
		{ // 11:
			org:                 testdb.Org2,
			channel:             testdb.Org2Channel,
			contact:             testdb.Org2Contact,
			text:                "primus",
			expectedReplyText:   "Mmmmm... delicious Primus. If only they made green Primus! Lastly, what is your name?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Org2Favorites,
		},
		{ // 12:
			org:                 testdb.Org2,
			channel:             testdb.Org2Channel,
			contact:             testdb.Org2Contact,
			text:                "cat",
			expectedReplyText:   "Thanks cat, we are all done!",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Org2Favorites,
		},
		{ // 13:
			org:                 testdb.Org2,
			channel:             testdb.Org2Channel,
			contact:             testdb.Org2Contact,
			text:                "blargh",
			expectedReplyText:   "Hey, how are you?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Org2SingleMessage,
		},
		{ // 14:
			org:     testdb.Org1,
			channel: testdb.TwilioChannel,
			contact: testdb.Bob,
			text:    "ivr",
		},
		{ // 15: stopped contact should be unstopped
			preHook: func() {
				rt.DB.MustExec(`UPDATE contacts_contact SET status = 'S' WHERE id = $1`, testdb.Cat.ID)
			},
			org:                 testdb.Org1,
			channel:             testdb.TwilioChannel,
			contact:             testdb.Cat,
			text:                "start",
			expectedReplyText:   "What is your favorite color?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Favorites,
		},
		{ // 16: no URN on contact but failed reply created anyway
			org:                 testdb.Org1,
			channel:             testdb.TwilioChannel,
			contact:             testdb.Dan,
			text:                "start",
			expectedReplyText:   "What is your favorite color?",
			expectedReplyStatus: models.MsgStatusFailed,
			expectedFlow:        testdb.Favorites,
		},
		{ // 17: start Fred back in our favorite flow, then make it inactive, will be handled by catch-all
			org:                 testdb.Org2,
			channel:             testdb.Org2Channel,
			contact:             testdb.Org2Contact,
			text:                "start",
			expectedReplyText:   "What is your favorite color?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Org2Favorites,
		},
		{ // 18:
			preHook: func() {
				rt.DB.MustExec(`UPDATE flows_flow SET is_active = FALSE WHERE id = $1`, testdb.Org2Favorites.ID)
			},
			org:                 testdb.Org2,
			channel:             testdb.Org2Channel,
			contact:             testdb.Org2Contact,
			text:                "red",
			expectedReplyText:   "Hey, how are you?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Org2SingleMessage,
		},
		{ // 19: start Fred back in our favorites flow to test retries
			preHook: func() {
				rt.DB.MustExec(`UPDATE flows_flow SET is_active = TRUE WHERE id = $1`, testdb.Org2Favorites.ID)
			},
			org:                 testdb.Org2,
			channel:             testdb.Org2Channel,
			contact:             testdb.Org2Contact,
			text:                "start",
			expectedReplyText:   "What is your favorite color?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Org2Favorites,
		},
		{ // 20: deleted contact
			org:     testdb.Org1,
			channel: testdb.TwilioChannel,
			contact: deleted,
			text:    "start",
		},
		{ // 21: blocked contact
			org:              testdb.Org1,
			channel:          testdb.TwilioChannel,
			contact:          blocked,
			text:             "start",
			expectedArchived: true,
		},
		{ // 22: disabled channel
			org:              testdb.Org1,
			channel:          disabled,
			contact:          testdb.Ann,
			text:             "start",
			expectedArchived: true,
		},
		{ // 23: keyword trigger match but contact has open ticket so ignored
			org:     testdb.Org1,
			channel: testdb.TwilioChannel,
			contact: testdb.Ann,
			text:    "start",
		},
		{ // 24: contact waiting in a flow which doesn't ignore triggers but has open ticket so flow is resumed
			preHook: func() {
				openTickets[testdb.Cat] = append(openTickets[testdb.Cat], testdb.InsertOpenTicket(t, rt, "01992f54-5ab6-7b2d-8c6f-4e7a1f2d3c5b", testdb.Org1, testdb.Cat, testdb.DefaultTopic, time.Now(), nil))
			},
			org:                 testdb.Org1,
			channel:             testdb.TwilioChannel,
			contact:             testdb.Cat,
			text:                "start",
			expectedReplyText:   "I don't know that color. Try again.",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Favorites,
		},
		{ // 25: keyword trigger match and contact has open ticket but org has ticket triggers feature
			preHook: func() {
				rt.DB.MustExec(`UPDATE orgs_org SET features = '{"ticket_triggers"}' WHERE id = $1`, testdb.Org1.ID)
			},
			org:                 testdb.Org1,
			channel:             testdb.TwilioChannel,
			contact:             testdb.Ann,
			text:                "start",
			expectedReplyText:   "What is your favorite color?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Favorites,
		},
		{ // 26: keyword trigger match but handled as inbox only
			org:       testdb.Org1,
			channel:   testdb.TwilioChannel,
			contact:   testdb.Bob,
			text:      "start",
			inboxOnly: true,
		},
		{ // 27: contact waiting in a flow but handled as inbox only
			org:       testdb.Org2,
			channel:   testdb.Org2Channel,
			contact:   testdb.Org2Contact,
			text:      "green",
			inboxOnly: true,
		},
		{ // 28: and their flow is still waiting
			org:                 testdb.Org2,
			channel:             testdb.Org2Channel,
			contact:             testdb.Org2Contact,
			text:                "green",
			expectedReplyText:   "Good choice, I like Green too! What is your favorite beer?",
			expectedReplyStatus: models.MsgStatusQueued,
			expectedFlow:        testdb.Org2Favorites,
		},
	}

	makeMsgTask := func(channel *testdb.Channel, contact *testdb.Contact, text string, inboxOnly bool) ctasks.Task {
		return &ctasks.MsgReceived{
			ChannelID: channel.ID,
			MsgUUID:   dbMsg.UUID,
			URN:       contact.URN,
			URNID:     contact.URNID,
			Text:      text,
			InboxOnly: inboxOnly,
		}
	}

	last := time.Now()

	for i, tc := range tcs {
		models.FlushCache()

		// reset our dummy db message into an unhandled state
		rt.DB.MustExec(`UPDATE msgs_msg SET status = 'P', folder = 'P', flow_id = NULL WHERE id = $1`, dbMsg.ID)

		// get current last_seeon_on for this contact
		lastSeenOn := getLastSeenOn(t, rt, tc.contact)

		// run our setup hook if we have one
		if tc.preHook != nil {
			tc.preHook()
		}

		err := tasks.QueueContact(ctx, rt, tc.org.ID, tc.contact.ID, makeMsgTask(tc.channel, tc.contact, tc.text, tc.inboxOnly))
		assert.NoError(t, err, "%d: error adding task", i)

		task, err := rt.Queues.Realtime.Pop(ctx, vc)
		assert.NoError(t, err, "%d: error popping next task", i)

		err = tasks.Perform(ctx, rt, task)
		assert.NoError(t, err, "%d: error when handling event", i)

		// mark task done so the org doesn't hit the queue's owner limit
		require.NoError(t, rt.Queues.Realtime.Done(ctx, vc, task))

		var expectedFlowID any
		if tc.expectedFlow != nil {
			expectedFlowID = int64(tc.expectedFlow.ID)
		}

		if tc.contact != deleted {
			// check that message is marked as handled and moved into the right folder
			expectedFolder := models.DeriveMsgFolder(models.DirectionIn, models.MsgStatusHandled, models.VisibilityVisible, tc.expectedFlow != nil)
			if tc.expectedArchived {
				expectedFolder = models.MsgFolderArchived
			}

			assertdb.Query(t, rt.DB, `SELECT status, visibility, folder, msg_type, flow_id FROM msgs_msg WHERE id = $1`, dbMsg.ID).
				Columns(map[string]any{"status": "H", "visibility": "V", "folder": string(expectedFolder), "msg_type": "T", "flow_id": expectedFlowID}, "%d: msg state mismatch", i)

			// check that last_seen_on was updated
			newLastSeenOn := getLastSeenOn(t, rt, tc.contact)
			if lastSeenOn != nil {
				assert.Greater(t, *newLastSeenOn, *lastSeenOn, "%d: last_seen_on should be updated", i)
			} else {
				assert.NotNil(t, newLastSeenOn, "%d: last_seen_on should be set", i)
			}
		}

		// if we are meant to have a reply, check it
		if tc.expectedReplyText != "" {
			assertdb.Query(t, rt.DB, `SELECT text, status FROM msgs_msg WHERE contact_id = $1 AND created_on > $2 ORDER BY id DESC LIMIT 1`, tc.contact.ID, last).
				Columns(map[string]any{"text": tc.expectedReplyText, "status": string(tc.expectedReplyStatus)}, "%d: reply mismatch", i)
		} else {
			assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE contact_id = $1 AND created_on > $2`, tc.contact.ID, last).Returns(0, "%d: unexpected reply", i)
		}

		// check last open ticket for this contact was updated unless contact is blocked
		numOpenTickets := len(openTickets[tc.contact])
		if tc.contact != blocked {
			assertdb.Query(t, rt.DB, `SELECT count(*) FROM tickets_ticket WHERE contact_id = $1 AND status = 'O' AND last_activity_on > $2`, tc.contact.ID, last).
				Returns(numOpenTickets, "%d: updated open ticket mismatch", i)
		} else {
			assertdb.Query(t, rt.DB, `SELECT count(*) FROM tickets_ticket WHERE contact_id = $1 AND status = 'O' AND last_activity_on = '2021-01-01T00:00:00Z'`, tc.contact.ID).
				Returns(numOpenTickets, "%d: not updated open ticket mismatch", i)
		}

		// and that it has a close fire unless contact is blocked
		numCloseFires := numOpenTickets
		if tc.contact == blocked {
			numCloseFires = 0
		}
		assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contactfire WHERE contact_id = $1 AND fire_type = 'K'`, tc.contact.ID).
			Returns(numCloseFires, "%d: close fires mismatch", i)

		// check any closed tickets are unchanged
		numClosedTickets := len(closedTickets[tc.contact])
		assertdb.Query(t, rt.DB, `SELECT count(*) FROM tickets_ticket WHERE contact_id = $1 AND status = 'C' AND last_activity_on = '2021-01-01T00:00:00Z'`, tc.contact.ID).
			Returns(numClosedTickets, "%d: unchanged closed ticket mismatch", i)

		last = time.Now()
	}

	// incoming messages handled by flows are tallied by hour and by date
	_, err := rt.Tallies.Flush(ctx, vc, models.NewTallyStore(rt.DB, rt.Tallies.KeyBase()), 100)
	require.NoError(t, err)

	for _, prefix := range []string{"msgsin:hour:", "msgsin:date:"} {
		assertdb.Query(t, rt.DB, `SELECT flow_id, SUM(count)::int FROM flows_flowtally WHERE scope LIKE $1 GROUP BY flow_id`, prefix+"%").
			Map(map[string]any{"10000": 9, "20000": 7, "20001": 3}, "%s tallies mismatch", prefix)
	}

	rt.DB.MustExec(`UPDATE orgs_org SET features = '{}' WHERE id = $1`, testdb.Org1.ID)

	// check messages queued to courier
	testsuite.AssertCourierQueues(t, rt, map[string][]int{
		fmt.Sprintf("{msgs}:q:%s/1", testdb.TwilioChannel.UUID): {1, 1, 1, 1, 1, 1, 1, 1},
		fmt.Sprintf("{msgs}:q:%s/1", testdb.Org2Channel.UUID):   {1, 1, 1, 1, 1, 1, 1, 1, 1, 1},
	})

	// Fred's sessions should not have a timeout because courier will set them
	assertdb.Query(t, rt.DB, `SELECT count(*) from contacts_contactfire where contact_id = $1 and fire_type = 'T'`, testdb.Org2Contact.ID).Returns(0)

	// force an error by marking our run for fred as complete (our session is still active so this will blow up)
	rt.DB.MustExec(`UPDATE flows_flowrun SET status = 'C', exited_on = NOW() WHERE contact_id = $1`, testdb.Org2Contact.ID)
	tasks.QueueContact(ctx, rt, testdb.Org2.ID, testdb.Org2Contact.ID, makeMsgTask(testdb.Org2Channel, testdb.Org2Contact, "red", false))

	// should get requeued three times automatically
	for i := 0; i < 3; i++ {
		task, _ := rt.Queues.Realtime.Pop(ctx, vc)
		assert.NotNil(t, task)
		err := tasks.Perform(ctx, rt, task)
		assert.NoError(t, err)
	}

	// on third error, no new task
	task, err := rt.Queues.Realtime.Pop(ctx, vc)
	assert.NoError(t, err)
	assert.Nil(t, task)

	// mark Fred's flow as inactive
	rt.DB.MustExec(`UPDATE flows_flow SET is_active = FALSE where id = $1`, testdb.Org2Favorites.ID)
	models.FlushCache()

	// try to resume now
	tasks.QueueContact(ctx, rt, testdb.Org2.ID, testdb.Org2Contact.ID, makeMsgTask(testdb.Org2Channel, testdb.Org2Contact, "red", false))
	task, _ = rt.Queues.Realtime.Pop(ctx, vc)
	assert.NotNil(t, task)
	err = tasks.Perform(ctx, rt, task)
	assert.NoError(t, err)

	// should get our catch all trigger
	assertdb.Query(t, rt.DB, `SELECT text FROM msgs_msg WHERE contact_id = $1 AND direction = 'O' ORDER BY id DESC LIMIT 1`, testdb.Org2Contact.ID).Returns("Hey, how are you?")
	previous := time.Now()

	// and should have failed previous session
	assertdb.Query(t, rt.DB, `SELECT count(*) from flows_flowsession where contact_uuid = $1 and status = 'F'`, testdb.Org2Contact.UUID).Returns(2)

	// trigger should also not start a new session
	tasks.QueueContact(ctx, rt, testdb.Org2.ID, testdb.Org2Contact.ID, makeMsgTask(testdb.Org2Channel, testdb.Org2Contact, "start", false))
	task, _ = rt.Queues.Realtime.Pop(ctx, vc)
	err = tasks.Perform(ctx, rt, task)
	assert.NoError(t, err)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE contact_id = $1 AND direction = 'O' AND created_on > $2`, testdb.Org2Contact.ID, previous).Returns(0)

	// catch all trigger should be ignored if contact has an open ticket
	testdb.InsertOpenTicket(t, rt, "01992f54-5ab6-7a1c-9b5e-3d6f0e1c2b4a", testdb.Org2, testdb.Org2Contact, testdb.Org2DefaultTopic, time.Now(), nil)
	models.FlushCache()

	tasks.QueueContact(ctx, rt, testdb.Org2.ID, testdb.Org2Contact.ID, makeMsgTask(testdb.Org2Channel, testdb.Org2Contact, "blargh", false))
	task, _ = rt.Queues.Realtime.Pop(ctx, vc)
	err = tasks.Perform(ctx, rt, task)
	assert.NoError(t, err)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE contact_id = $1 AND direction = 'O' AND created_on > $2`, testdb.Org2Contact.ID, previous).Returns(0)

	// unless the org has the ticket triggers feature
	rt.DB.MustExec(`UPDATE orgs_org SET features = '{"ticket_triggers"}' WHERE id = $1`, testdb.Org2.ID)
	models.FlushCache()

	tasks.QueueContact(ctx, rt, testdb.Org2.ID, testdb.Org2Contact.ID, makeMsgTask(testdb.Org2Channel, testdb.Org2Contact, "blargh", false))
	task, _ = rt.Queues.Realtime.Pop(ctx, vc)
	err = tasks.Perform(ctx, rt, task)
	assert.NoError(t, err)

	assertdb.Query(t, rt.DB, `SELECT text FROM msgs_msg WHERE contact_id = $1 AND direction = 'O' AND created_on > $2`, testdb.Org2Contact.ID, previous).Returns("Hey, how are you?")
}

func TestMsgReceivedNewURN(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	dbMsg := testdb.InsertIncomingMsg(t, rt, testdb.Org1, "0199bad8-f98d-75a3-b641-2718a25ac3f5", testdb.TwilioChannel, testdb.Bob, "", models.MsgStatusPending, "")

	type urnRow struct {
		Identity  string            `db:"identity"`
		ChannelID *models.ChannelID `db:"channel_id"`
	}

	var shell, other *testdb.Contact
	var shellModifiedOn, bobModifiedOn time.Time

	tcs := []struct {
		label       string
		preHook     func()
		postHook    func(t *testing.T)
		contact     *testdb.Contact
		channel     *testdb.Channel
		newURN      *ctasks.NewURNSpec
		expectedURN []urnRow
	}{
		{
			label:   "append new URN saves channel affinity",
			contact: testdb.Bob,
			channel: testdb.TwilioChannel,
			newURN: &ctasks.NewURNSpec{
				Value:  "telegram:98765",
				Action: "append",
			},
			expectedURN: []urnRow{
				{Identity: "tel:+16055742222", ChannelID: &testdb.TwilioChannel.ID},
				{Identity: "telegram:98765", ChannelID: &testdb.TwilioChannel.ID},
			},
		},
		{
			label: "append new bsuid URN saves channel affinity",
			preHook: func() {
				rt.DB.MustExec(`DELETE FROM contacts_contacturn WHERE contact_id = $1 AND scheme = 'telegram'`, testdb.Bob.ID)
			},
			contact: testdb.Bob,
			channel: testdb.TwilioChannel,
			newURN: &ctasks.NewURNSpec{
				Value:  "bsuid:US.ABC123",
				Action: "append",
			},
			expectedURN: []urnRow{
				{Identity: "tel:+16055742222", ChannelID: &testdb.TwilioChannel.ID},
				{Identity: "bsuid:US.ABC123", ChannelID: &testdb.TwilioChannel.ID},
			},
		},
		{
			label: "append dedup existing URN",
			preHook: func() {
				// reset Bob's URNs to original state
				rt.DB.MustExec(`DELETE FROM contacts_contacturn WHERE contact_id = $1 AND scheme IN ('telegram', 'bsuid')`, testdb.Bob.ID)
				testdb.InsertContactURN(t, rt, testdb.Org1, testdb.Bob, "telegram:98765", 999, nil)
			},
			contact: testdb.Bob,
			channel: testdb.TwilioChannel,
			newURN: &ctasks.NewURNSpec{
				Value:  "telegram:98765",
				Action: "append",
			},
			// telegram URN already existed without a channel, stays unchanged
			expectedURN: []urnRow{
				{Identity: "tel:+16055742222", ChannelID: &testdb.TwilioChannel.ID},
				{Identity: "telegram:98765", ChannelID: nil},
			},
		},
		{
			label: "append WhatsApp BSUID URN owned by URN-less shell contact claims it",
			preHook: func() {
				rt.DB.MustExec(`DELETE FROM contacts_contacturn WHERE contact_id = $1 AND scheme != 'tel'`, testdb.Bob.ID)

				// create a shell contact whose only URN is the BSUID
				shell = testdb.InsertContact(t, rt, testdb.Org1, "778cb7bb-e6ef-4786-b8d0-a7e29e7cd7cd", "Shell", "eng", models.ContactStatusActive)
				testdb.InsertContactURN(t, rt, testdb.Org1, shell, "whatsapp:US.SHELL1", 1000, nil)

				require.NoError(t, rt.DB.Get(&shellModifiedOn, `SELECT modified_on FROM contacts_contact WHERE id = $1`, shell.ID))
				require.NoError(t, rt.DB.Get(&bobModifiedOn, `SELECT modified_on FROM contacts_contact WHERE id = $1`, testdb.Bob.ID))
			},
			contact: testdb.Bob,
			channel: testdb.TwilioChannel,
			newURN: &ctasks.NewURNSpec{
				Value:  "whatsapp:US.SHELL1",
				Action: "append",
			},
			expectedURN: []urnRow{
				{Identity: "tel:+16055742222", ChannelID: &testdb.TwilioChannel.ID},
				{Identity: "whatsapp:US.SHELL1", ChannelID: &testdb.TwilioChannel.ID},
			},
			postHook: func(t *testing.T) {
				// shell contact is left without URNs and both contacts have modified_on bumped for re-indexing
				assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contacturn WHERE contact_id = $1`, shell.ID).Returns(0)

				var newModifiedOn time.Time
				require.NoError(t, rt.DB.Get(&newModifiedOn, `SELECT modified_on FROM contacts_contact WHERE id = $1`, shell.ID))
				assert.True(t, newModifiedOn.After(shellModifiedOn), "shell contact modified_on should be bumped")
				require.NoError(t, rt.DB.Get(&newModifiedOn, `SELECT modified_on FROM contacts_contact WHERE id = $1`, testdb.Bob.ID))
				assert.True(t, newModifiedOn.After(bobModifiedOn), "message contact modified_on should be bumped")

				// shell contact isn't part of the scene so must have been explicitly re-indexed without the URN
				rt.ES.Writer.Flush()
				resp, err := rt.ES.Client.Get(rt.Config.ElasticContactsIndex, string(shell.UUID)).Routing(fmt.Sprintf("%d", testdb.Org1.ID)).Do(t.Context())
				require.NoError(t, err)
				require.True(t, resp.Found, "shell contact doc should be queued to ES writer")

				var doc search.ContactDoc
				require.NoError(t, json.Unmarshal(resp.Source_, &doc))
				assert.Empty(t, doc.URNs, "shell contact doc should no longer have any URNs")
			},
		},
		{
			label: "append WhatsApp BSUID URN owned by contact with other URNs isn't claimed",
			preHook: func() {
				rt.DB.MustExec(`DELETE FROM contacts_contacturn WHERE contact_id = $1 AND scheme != 'tel'`, testdb.Bob.ID)

				// create a contact that owns the BSUID but also has a phone URN
				other = testdb.InsertContact(t, rt, testdb.Org1, "d0d1a352-6e05-4a4c-9e07-2266a0dcfae7", "Other", "eng", models.ContactStatusActive)
				testdb.InsertContactURN(t, rt, testdb.Org1, other, "tel:+16055550133", 1000, nil)
				testdb.InsertContactURN(t, rt, testdb.Org1, other, "whatsapp:US.OTHER1", 999, nil)
			},
			contact: testdb.Bob,
			channel: testdb.TwilioChannel,
			newURN: &ctasks.NewURNSpec{
				Value:  "whatsapp:US.OTHER1",
				Action: "append",
			},
			expectedURN: []urnRow{
				{Identity: "tel:+16055742222", ChannelID: &testdb.TwilioChannel.ID},
			},
			postHook: func(t *testing.T) {
				// owning contact keeps both its URNs
				assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contacturn WHERE contact_id = $1`, other.ID).Returns(2)
			},
		},
	}

	for _, tc := range tcs {
		t.Run(tc.label, func(t *testing.T) {
			models.FlushCache()

			if tc.preHook != nil {
				tc.preHook()
			}

			rt.DB.MustExec(`UPDATE msgs_msg SET status = 'P', folder = 'P', flow_id = NULL WHERE id = $1`, dbMsg.ID)

			task := &ctasks.MsgReceived{
				ChannelID: tc.channel.ID,
				MsgUUID:   dbMsg.UUID,
				URN:       tc.contact.URN,
				URNID:     tc.contact.URNID,
				Text:      "hello",
				NewURN:    tc.newURN,
			}

			err := tasks.QueueContact(ctx, rt, testdb.Org1.ID, tc.contact.ID, task)
			require.NoError(t, err)

			queued, err := rt.Queues.Realtime.Pop(ctx, vc)
			require.NoError(t, err)
			require.NotNil(t, queued)

			err = tasks.Perform(ctx, rt, queued)
			require.NoError(t, err)

			// verify URN order and channel affinity
			var urnRows []urnRow
			err = rt.DB.Select(&urnRows, `SELECT identity, channel_id FROM contacts_contacturn WHERE contact_id = $1 ORDER BY priority DESC`, tc.contact.ID)
			require.NoError(t, err)
			assert.Equal(t, tc.expectedURN, urnRows)

			if tc.postHook != nil {
				tc.postHook(t)
			}
		})
	}
}

func TestMsgReceivedPayload(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa := testdb.Org1.Load(t, rt)
	ann, _, _ := testdb.Ann.Load(t, rt, oa)

	dbMsg := testdb.InsertIncomingMsg(t, rt, testdb.Org1, "0199bad8-f98d-75a3-b641-2718a25ac3f5", testdb.TwilioChannel, testdb.Ann, "", models.MsgStatusPending, "")

	task := &ctasks.MsgReceived{
		ChannelID: testdb.TwilioChannel.ID,
		MsgUUID:   dbMsg.UUID,
		URN:       testdb.Ann.URN,
		URNID:     testdb.Ann.URNID,
		Text:      "form submitted",
		Payload:   json.RawMessage(`{"flow_token": "abc123", "answers": {"rating": "5"}}`),
	}

	err := task.Perform(ctx, rt, oa, ann)
	require.NoError(t, err)

	// check the payload made it onto the msg_received event in history
	items := testsuite.GetHistoryItems(t, rt, false, time.Time{})
	var msgEvent map[string]any
	for _, item := range items {
		data, err := item.GetData()
		require.NoError(t, err)
		if data["type"] == "msg_received" {
			msgEvent = data
		}
	}
	require.NotNil(t, msgEvent, "expected a msg_received event in history")

	msg := msgEvent["msg"].(map[string]any)
	assert.Equal(t, map[string]any{"flow_token": "abc123", "answers": map[string]any{"rating": "5"}}, msg["payload"])
}

func TestMsgReceivedReplyLastSeenOn(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	testdb.InsertKeywordTrigger(t, rt, testdb.Org1, testdb.Favorites, []string{"start"}, models.MatchOnly, nil, nil, nil)

	// Ann hasn't been seen for a few days
	rt.DB.MustExec(`UPDATE contacts_contact SET last_seen_on = NOW() - INTERVAL '3 days' WHERE id = $1`, testdb.Ann.ID)
	oldLastSeenOn := getLastSeenOn(t, rt, testdb.Ann)

	oa := testdb.Org1.Load(t, rt)
	ann, _, _ := testdb.Ann.Load(t, rt, oa)

	dbMsg := testdb.InsertIncomingMsg(t, rt, testdb.Org1, "0199bad8-f98d-75a3-b641-2718a25ac3f5", testdb.TwilioChannel, testdb.Ann, "", models.MsgStatusPending, "")

	task := &ctasks.MsgReceived{
		ChannelID:     testdb.TwilioChannel.ID,
		MsgUUID:       dbMsg.UUID,
		MsgExternalID: "SM123",
		URN:           testdb.Ann.URN,
		URNID:         testdb.Ann.URNID,
		Text:          "start",
	}

	err := task.Perform(ctx, rt, oa, ann)
	require.NoError(t, err)

	newLastSeenOn := getLastSeenOn(t, rt, testdb.Ann)
	require.True(t, newLastSeenOn.After(*oldLastSeenOn))

	queueKey := fmt.Sprintf("{msgs}:q:%s/1", testdb.TwilioChannel.UUID)
	testsuite.AssertCourierQueues(t, rt, map[string][]int{queueKey: {1}})

	batches, err := valkey.ByteSlices(vc.Do("ZRANGE", queueKey, 0, -1))
	require.NoError(t, err)

	var msgs []struct {
		Contact struct {
			LastSeenOn *time.Time `json:"last_seen_on"`
		} `json:"contact"`
		ResponseToExternalID string `json:"response_to_external_id"`
	}
	jsonx.MustUnmarshal(batches[0], &msgs)
	require.Len(t, msgs, 1)

	// the reply is queued after last_seen_on has been updated, so channels can use it to tell that the contact is
	// within a messaging window, e.g. WhatsApp's customer service window
	require.NotNil(t, msgs[0].Contact.LastSeenOn)
	assert.WithinDuration(t, *newLastSeenOn, *msgs[0].Contact.LastSeenOn, time.Millisecond) // db stores microseconds
	assert.Equal(t, "SM123", msgs[0].ResponseToExternalID)
}

func getLastSeenOn(t *testing.T, rt *runtime.Runtime, c *testdb.Contact) *time.Time {
	var lastSeenOn *time.Time
	err := rt.DB.Get(&lastSeenOn, `SELECT last_seen_on FROM contacts_contact WHERE id = $1`, c.ID)
	require.NoError(t, err)
	return lastSeenOn
}

func TestMsgReceivedTaskReceivedOn(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	dbMsg := testdb.InsertIncomingMsg(t, rt, testdb.Org1, "0199bad8-f98d-75a3-b641-2718a25ac3f5", testdb.TwilioChannel, testdb.Ann, "", models.MsgStatusPending, "")

	handle := func(receivedOn time.Time) {
		rt.DB.MustExec(`UPDATE msgs_msg SET status = 'P', folder = 'P' WHERE id = $1`, dbMsg.ID)

		err := tasks.QueueContact(ctx, rt, testdb.Org1.ID, testdb.Ann.ID, &ctasks.MsgReceived{
			ChannelID:  testdb.TwilioChannel.ID,
			MsgUUID:    dbMsg.UUID,
			URN:        testdb.Ann.URN,
			URNID:      testdb.Ann.URNID,
			Text:       "hello",
			InboxOnly:  true,
			ReceivedOn: &receivedOn,
		})
		require.NoError(t, err)

		task, err := rt.Queues.Realtime.Pop(ctx, vc)
		require.NoError(t, err)
		require.NoError(t, tasks.Perform(ctx, rt, task))
		require.NoError(t, rt.Queues.Realtime.Done(ctx, vc, task))
	}

	t1 := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	// last_seen_on is set to when the message was received rather than now
	rt.DB.MustExec(`UPDATE contacts_contact SET last_seen_on = NULL WHERE id = $1`, testdb.Ann.ID)
	models.FlushCache()
	handle(t2)
	assert.Equal(t, t2, getLastSeenOn(t, rt, testdb.Ann).UTC())

	// but never moved backwards by an older message
	models.FlushCache()
	handle(t1)
	assert.Equal(t, t2, getLastSeenOn(t, rt, testdb.Ann).UTC())
}
