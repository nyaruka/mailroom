package handlers_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/i18n"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/nyaruka/vkutil/assertvk"
)

func TestMsgCreated(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	rt.Config.AttachmentDomain = "foo.bar.com"
	defer func() { rt.Config.AttachmentDomain = "" }()

	// add a URN for Ann so we can test all urn sends
	testdb.InsertContactURN(t, rt, testdb.Org1, testdb.Ann, urns.URN("tel:+12065550100"), 10, nil)

	// delete all URNs for bob
	rt.DB.MustExec(`DELETE FROM contacts_contacturn WHERE contact_id = $1`, testdb.Bob.ID)

	// change Dan's URN to a facebook URN and set her language to eng so that a template gets used for her
	rt.DB.MustExec(`UPDATE contacts_contacturn SET identity = 'facebook:12345', path='12345', scheme='facebook' WHERE contact_id = $1`, testdb.Dan.ID)
	rt.DB.MustExec(`UPDATE contacts_contact SET language='eng' WHERE id = $1`, testdb.Dan.ID)

	testdb.InsertBroadcast(t, rt, testdb.Org1, "01999b42-f414-7161-8814-fbef26d9d0d3", "eng", map[i18n.Language]string{"eng": "Cats or dogs?"}, models.NilScheduleID, nil, nil)

	runTests(t, rt, "testdata/msg_created.json")

	vc := rt.VK.Get()
	defer vc.Close()

	// Ann should have 1 batch of queued messages at high priority
	assertvk.ZCard(t, vc, fmt.Sprintf("{msgs}:q:%s/1", testdb.TwilioChannel.UUID), 1)

	// One bulk for Cat
	assertvk.ZCard(t, vc, fmt.Sprintf("{msgs}:q:%s/0", testdb.TwilioChannel.UUID), 1)

	// messages with a channel or which failed for having no destination are tallied, as are the flow segments taken, the
	// runs started and completed, and the incoming message handled by a flow
	assertvk.HGetAll(t, vc, "{tallies}:live", map[string]string{
		"F10000|msgsin:date:2025-05-04":                              "1",
		"F10000|msgsin:hour:12":                                      "1",
		"F10000|runs:started@2025-05-04":                             "4",
		"F10000|status:C":                                            "4",
		"F10000|segment:IbpFcIRuQUOn68xMyew-ay3O7wbmaUvciT9kIuU16ow": "1",
		"F10000|segment:Wa2EgRMyRFeyDOPLYgPgKcfpHkdkjENzs6W52sR2d0A": "1",
		"F10000|segment:pREWmbL4SjeXKVd0X7E7Bqxn6eu1QUPkmut_qmZ_E1U": "1",
		"F10000|segment:sm_K4au2SfiVz5_KlfHDCgOrXkFFpEbOj1W3eIrF40M": "1",
		"C10000|text:out@2025-05-04":                                 "2",
		"C10002|text:out@2025-05-04":                                 "1",
		"O1|msgs/text:nodest@2025-05-04":                             "1",
		"O1|msgs/text:out@2025-05-04":                                "3",
	})
}

func TestMsgCreatedNewURN(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	// switch our facebook channel to telegram
	rt.DB.MustExec(`UPDATE channels_channel SET channel_type = 'TG', name = 'Telegram', schemes = ARRAY['telegram'] WHERE uuid = $1`, testdb.FacebookChannel.UUID)

	runTests(t, rt, "testdata/msg_created_with_new_urn.json")
}

func TestMsgCreatedLoop(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	runTests(t, rt, "testdata/msg_created_loop.json")
}

func TestMsgCreatedTicketReply(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	testdb.InsertOpenTicket(t, rt, "01992f54-5ab6-717a-a39e-e8ca91fb7262", testdb.Org1, testdb.Ann, testdb.DefaultTopic, time.Date(2025, 5, 4, 11, 30, 0, 0, time.UTC), nil)
	closed := testdb.InsertOpenTicket(t, rt, "019a0f6c-5e3b-7d1a-9b2e-3c4d5e6f7a8b", testdb.Org1, testdb.Bob, testdb.DefaultTopic, time.Date(2015, 1, 1, 12, 30, 45, 0, time.UTC), nil)
	rt.DB.MustExec(`UPDATE tickets_ticket SET status = 'C', outcome = 'R', closed_on = '2015-01-02T12:30:45Z', last_activity_on = '2015-01-02T12:30:45Z' WHERE id = $1`, closed.ID)

	runTests(t, rt, "testdata/msg_created_ticket_reply.json")

	vc := rt.VK.Get()
	defer vc.Close()

	// replies to open tickets are tallied, and the first one's response time on the day the ticket was opened
	assertvk.HGetAll(t, vc, "{tallies}:live", map[string]string{
		"C10000|text:out@2025-05-04":              "3",
		"O1|msgs/text:out@2025-05-04":             "3",
		"O1|tickets/resptime:count@2025-05-04":    "1",
		"O1|tickets/resptime:total@2025-05-04":    "3600",
		"O1|tickets/teamreplies:10001@2025-05-04": "2",
		"O1|tickets/userreplies:5@2025-05-04":     "2",
	})
}
