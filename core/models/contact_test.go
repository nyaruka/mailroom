package models_test

import (
	"maps"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/i18n"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/excellent/types"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/nyaruka/mailroom/v26/utils/test"
	"github.com/nyaruka/vkutil/assertvk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContacts(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testdb.InsertClosedTicket(t, rt, "01992f54-5ab6-717a-a39e-e8ca91fb7262", testdb.Org1, testdb.Ann, testdb.SupportTopic, testdb.Agent)
	testdb.InsertOpenTicket(t, rt, "01992f54-5ab6-725e-be9c-0c6407efd755", testdb.Org1, testdb.Ann, testdb.SalesTopic, time.Now(), nil)

	testdb.InsertContactURN(t, rt, testdb.Org1, testdb.Bob, "whatsapp:250788373373", 999, nil)
	testdb.InsertPendingTicket(t, rt, "01992f54-5ab6-7498-a7f2-6aa246e45cfe", testdb.Org1, testdb.Bob, testdb.DefaultTopic, time.Now(), testdb.Editor)

	org, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshAll)
	assert.NoError(t, err)

	rt.DB.MustExec(`DELETE FROM contacts_contacturn WHERE contact_id = $1`, testdb.Cat.ID)
	rt.DB.MustExec(`DELETE FROM contacts_contactgroup_contacts WHERE contact_id = $1`, testdb.Cat.ID)
	rt.DB.MustExec(`UPDATE contacts_contact SET is_active = FALSE, deleted_on = NOW() WHERE id = $1`, testdb.Dan.ID)
	rt.DB.MustExec(`UPDATE contacts_contact SET email = 'bob@example.com' WHERE id = $1`, testdb.Bob.ID)

	mcs, err := models.LoadContacts(ctx, rt.DB, org, []models.ContactID{testdb.Ann.ID, testdb.Bob.ID, testdb.Cat.ID, testdb.Dan.ID})
	require.NoError(t, err)
	require.Equal(t, 3, len(mcs))

	// LoadContacts doesn't guarantee returned order of contacts
	sort.Slice(mcs, func(i, j int) bool { return mcs[i].ID() < mcs[j].ID() })

	// convert to engine contacts
	contacts := make([]*core.Contact, len(mcs))
	for i := range mcs {
		contacts[i], err = mcs[i].EngineContact(org)
		assert.NoError(t, err)
	}

	ann, bob, cat := contacts[0], contacts[1], contacts[2]

	assert.Equal(t, "Ann", ann.Name())
	assert.Equal(t, "", ann.Email())
	assert.Len(t, ann.URNs(), 1)
	assert.Equal(t, urns.URN("tel:+16055741111"), ann.URNs()[0].Encode())
	assert.Equal(t, 1, ann.Groups().Count())
	assert.Len(t, ann.Tickets().All(), 1) // closed tickets aren't loaded

	annTicket := ann.Tickets().Active()
	assert.Equal(t, "Sales", annTicket.Topic().Name())
	assert.Nil(t, annTicket.Assignee())

	assert.Equal(t, "Yobe", ann.Fields()["state"].QueryValue())
	assert.Equal(t, "Dokshi", ann.Fields()["ward"].QueryValue())
	assert.Equal(t, "F", ann.Fields()["gender"].QueryValue())
	assert.Equal(t, (*core.FieldValue)(nil), ann.Fields()["age"])

	assert.Equal(t, "Bob", bob.Name())
	assert.Equal(t, "bob@example.com", bob.Email())
	assert.NotNil(t, bob.Fields()["joined"].QueryValue())
	assert.Len(t, bob.URNs(), 2)
	assert.Equal(t, urns.URN("tel:+16055742222"), bob.URNs()[0].Encode())
	assert.Equal(t, urns.URN("whatsapp:250788373373"), bob.URNs()[1].Encode())
	assert.Equal(t, 0, bob.Groups().Count())
	assert.NotNil(t, bob.Tickets().Active())
	assert.Equal(t, core.TicketStatusPending, bob.Tickets().Active().Status())

	// saving changes to the DB ticket doesn't change its status
	bobTicket := mcs[1].Tickets()[0]
	assert.Equal(t, models.TicketStatusPending, bobTicket.Status)

	bobTicket.TopicID = testdb.SalesTopic.ID
	require.NoError(t, models.UpdateTickets(ctx, rt.DB, []*models.Ticket{bobTicket}))
	assertdb.Query(t, rt.DB, `SELECT status, topic_id FROM tickets_ticket WHERE id = $1`, bobTicket.ID).Columns(map[string]any{"status": "P", "topic_id": testdb.SalesTopic.ID})

	assert.Equal(t, "Cat", cat.Name())
	assert.Equal(t, types.NewXNumberFromInt(30), cat.Fields()["age"].QueryValue())
	assert.Equal(t, 0, len(cat.URNs()))
	assert.Equal(t, 0, cat.Groups().Count())
	assert.Nil(t, cat.Tickets().Active())
}

func TestCreateContact(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testdb.InsertContactGroup(t, rt, testdb.Org1, "d636c966-79c1-4417-9f1c-82ad629773a2", "Kinyarwanda", "language = kin")

	// add an orphaned URN
	testdb.InsertContactURN(t, rt, testdb.Org1, nil, urns.URN("telegram:200002"), 100, nil)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	mc, contact, err := models.CreateContact(ctx, rt.DB, oa, models.UserID(1), models.ContactSourceUI, "Rich", `kin`, models.ContactStatusActive, []urns.URN{urns.URN("telegram:200001"), urns.URN("telegram:200002")})
	assert.NoError(t, err)

	assert.Equal(t, "Rich", mc.Name())
	assert.Equal(t, i18n.Language(`kin`), mc.Language())
	assert.Equal(t, models.ContactStatusActive, mc.Status())
	assert.Len(t, mc.URNs(), 2)
	assert.Equal(t, urns.URN("telegram:200001"), mc.URNs()[0].Identity)
	assert.Equal(t, urns.URN("telegram:200002"), mc.URNs()[1].Identity)

	assert.Equal(t, "Rich", contact.Name())
	assert.Equal(t, i18n.Language(`kin`), contact.Language())
	assert.Equal(t, core.ContactStatusActive, contact.Status())
	assert.Equal(t, []urns.URN{"telegram:200001", "telegram:200002"}, contact.URNs().Encode())
	assert.Len(t, contact.Groups().All(), 1)
	assert.Equal(t, assets.GroupUUID("d636c966-79c1-4417-9f1c-82ad629773a2"), contact.Groups().All()[0].UUID())

	_, _, err = models.CreateContact(ctx, rt.DB, oa, models.UserID(1), models.ContactSourceUI, "Rich", `kin`, models.ContactStatusActive, []urns.URN{urns.URN("telegram:200001")})
	assert.EqualError(t, err, "URN 0 in use by other contacts")

	var uerr *models.URNError
	if assert.ErrorAs(t, err, &uerr) {
		assert.Equal(t, "taken", uerr.Code)
		assert.Equal(t, 0, uerr.Index)
	}

	// new blocked contact won't be added to smart groups
	mc, contact, err = models.CreateContact(ctx, rt.DB, oa, models.UserID(1), models.ContactSourceUI, "Bob", `kin`, models.ContactStatusBlocked, []urns.URN{urns.URN("telegram:200003")})
	assert.NoError(t, err)
	assert.Equal(t, models.ContactStatusBlocked, mc.Status())
	assert.Equal(t, core.ContactStatusBlocked, contact.Status())
	assert.Len(t, contact.Groups().All(), 0)
}

func TestCreateContactRace(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	assert.NoError(t, err)

	mdb := testsuite.NewMockDB(rt.DB, func(funcName string, call int) error {
		// Make beginning a transaction take a while to create race condition. All threads will fetch
		// URN owners and decide nobody owns the URN, so all threads will try to create a new contact.
		if funcName == "BeginTxx" {
			time.Sleep(100 * time.Millisecond)
		}
		return nil
	})

	var contacts [2]*models.Contact
	var errs [2]error

	test.RunConcurrently(2, func(i int) {
		contacts[i], _, errs[i] = models.CreateContact(ctx, mdb, oa, models.UserID(1), models.ContactSourceUI, "", i18n.NilLanguage, models.ContactStatusActive, []urns.URN{urns.URN("telegram:100007")})
	})

	// one should return a contact, the other should error
	require.True(t, (errs[0] != nil && errs[1] == nil) || (errs[0] == nil && errs[1] != nil))
	require.True(t, (contacts[0] != nil && contacts[1] == nil) || (contacts[0] == nil && contacts[1] != nil))
}

func TestGetOrCreateContact(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testdb.InsertContactGroup(t, rt, testdb.Org1, "dcc16d85-8274-4d19-a3c2-152d4ee99380", "Telegrammer", `telegram = 100001`)

	// add some orphaned URNs
	testdb.InsertContactURN(t, rt, testdb.Org1, nil, urns.URN("telegram:200001"), 100, nil)
	testdb.InsertContactURN(t, rt, testdb.Org1, nil, urns.URN("telegram:200002"), 100, nil)

	contactIDSeq := models.ContactID(30000)
	newContact := func() models.ContactID { id := contactIDSeq; contactIDSeq++; return id }
	prevContact := func() models.ContactID { return contactIDSeq - 1 }

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	tcs := []struct {
		OrgID       models.OrgID
		URNs        []urns.URN
		ContactID   models.ContactID
		Created     bool
		ContactURNs []urns.URN
		ChannelID   models.ChannelID
		GroupsUUIDs []assets.GroupUUID
	}{
		{
			testdb.Org1.ID,
			[]urns.URN{testdb.Ann.URN},
			testdb.Ann.ID,
			false,
			[]urns.URN{"tel:+16055741111"},
			models.NilChannelID,
			[]assets.GroupUUID{testdb.DoctorsGroup.UUID},
		},
		{
			testdb.Org1.ID,
			[]urns.URN{urns.URN(testdb.Ann.URN.String() + "?foo=bar")},
			testdb.Ann.ID, // only URN identity is considered
			false,
			[]urns.URN{"tel:+16055741111"},
			models.NilChannelID,
			[]assets.GroupUUID{testdb.DoctorsGroup.UUID},
		},
		{
			testdb.Org1.ID,
			[]urns.URN{urns.URN("telegram:100001")},
			newContact(), // creates new contact
			true,
			[]urns.URN{"telegram:100001?channel=74729f45-7f29-4868-9dc4-90e491e3c7d8"},
			testdb.TwilioChannel.ID,
			[]assets.GroupUUID{"dcc16d85-8274-4d19-a3c2-152d4ee99380"},
		},
		{
			testdb.Org1.ID,
			[]urns.URN{urns.URN("telegram:100001")},
			prevContact(), // returns the same created contact
			false,
			[]urns.URN{"telegram:100001?channel=74729f45-7f29-4868-9dc4-90e491e3c7d8"},
			models.NilChannelID,
			[]assets.GroupUUID{"dcc16d85-8274-4d19-a3c2-152d4ee99380"},
		},
		{
			testdb.Org1.ID,
			[]urns.URN{urns.URN("telegram:100001"), urns.URN("telegram:100002")},
			prevContact(), // same again as other URNs don't exist
			false,
			[]urns.URN{"telegram:100001?channel=74729f45-7f29-4868-9dc4-90e491e3c7d8"},
			models.NilChannelID,
			[]assets.GroupUUID{"dcc16d85-8274-4d19-a3c2-152d4ee99380"},
		},
		{
			testdb.Org1.ID,
			[]urns.URN{urns.URN("telegram:100002"), urns.URN("telegram:100001")},
			prevContact(), // same again as other URNs don't exist
			false,
			[]urns.URN{"telegram:100001?channel=74729f45-7f29-4868-9dc4-90e491e3c7d8"},
			models.NilChannelID,
			[]assets.GroupUUID{"dcc16d85-8274-4d19-a3c2-152d4ee99380"},
		},
		{
			testdb.Org1.ID,
			[]urns.URN{urns.URN("telegram:200001"), urns.URN("telegram:100001")},
			prevContact(), // same again as other URNs are orphaned
			false,
			[]urns.URN{"telegram:100001?channel=74729f45-7f29-4868-9dc4-90e491e3c7d8"},
			models.NilChannelID,
			[]assets.GroupUUID{"dcc16d85-8274-4d19-a3c2-152d4ee99380"},
		},
		{
			testdb.Org1.ID,
			[]urns.URN{urns.URN("telegram:100003"), urns.URN("telegram:100004")}, // 2 new URNs
			newContact(),
			true,
			[]urns.URN{"telegram:100003", "telegram:100004"},
			models.NilChannelID,
			[]assets.GroupUUID{},
		},
		{
			testdb.Org1.ID,
			[]urns.URN{urns.URN("telegram:100005"), urns.URN("telegram:200002")}, // 1 new, 1 orphaned
			newContact(),
			true,
			[]urns.URN{"telegram:100005", "telegram:200002"},
			models.NilChannelID,
			[]assets.GroupUUID{},
		},
	}

	for i, tc := range tcs {
		mc, contact, created, err := models.GetOrCreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceOther, tc.URNs, tc.ChannelID)
		assert.NoError(t, err, "%d: error creating contact", i)

		assert.Equal(t, tc.ContactID, mc.ID(), "%d: contact id mismatch", i)
		assert.Equal(t, tc.ContactURNs, contact.URNs().Encode(), "%d: URNs mismatch", i)
		assert.Equal(t, tc.Created, created, "%d: created flag mismatch", i)

		groupUUIDs := make([]assets.GroupUUID, len(contact.Groups().All()))
		for i, g := range contact.Groups().All() {
			groupUUIDs[i] = g.UUID()
		}

		assert.Equal(t, tc.GroupsUUIDs, groupUUIDs, "%d: groups mismatch", i)
	}
}

func TestGetOrCreateContactRace(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	assert.NoError(t, err)

	mdb := testsuite.NewMockDB(rt.DB, func(funcName string, call int) error {
		// Make beginning a transaction take a while to create race condition. All threads will fetch
		// URN owners and decide nobody owns the URN, so all threads will try to create a new contact.
		if funcName == "BeginTxx" {
			time.Sleep(100 * time.Millisecond)
		}
		return nil
	})

	var contacts [2]*models.Contact
	var errs [2]error

	test.RunConcurrently(2, func(i int) {
		contacts[i], _, _, errs[i] = models.GetOrCreateContact(ctx, mdb, oa, testdb.Admin.ID, models.ContactSourceOther, []urns.URN{urns.URN("telegram:100007")}, models.NilChannelID)
	})

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	assert.Equal(t, contacts[0].ID(), contacts[1].ID())
}

func TestGetOrCreateContactIDsFromURNs(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	assert.NoError(t, err)

	// add an orphaned URN
	testdb.InsertContactURN(t, rt, testdb.Org1, nil, urns.URN("telegram:200001"), 100, nil)

	ann, _, _ := testdb.Ann.Load(t, rt, oa)

	tcs := []struct {
		orgID   models.OrgID
		urns    []urns.URN
		fetched map[urns.URN]*models.Contact
		created []urns.URN
	}{
		{
			orgID: testdb.Org1.ID,
			urns:  []urns.URN{testdb.Ann.URN},
			fetched: map[urns.URN]*models.Contact{
				testdb.Ann.URN: ann,
			},
			created: []urns.URN{},
		},
		{
			orgID: testdb.Org1.ID,
			urns:  []urns.URN{urns.URN(testdb.Ann.URN.String() + "?foo=bar")},
			fetched: map[urns.URN]*models.Contact{
				urns.URN(testdb.Ann.URN.String() + "?foo=bar"): ann,
			},
			created: []urns.URN{},
		},
		{
			orgID: testdb.Org1.ID,
			urns:  []urns.URN{testdb.Ann.URN, urns.URN("telegram:100001")},
			fetched: map[urns.URN]*models.Contact{
				testdb.Ann.URN: ann,
			},
			created: []urns.URN{"telegram:100001"},
		},
		{
			orgID:   testdb.Org1.ID,
			urns:    []urns.URN{urns.URN("telegram:200001")},
			fetched: map[urns.URN]*models.Contact{},
			created: []urns.URN{"telegram:200001"}, // new contact assigned orphaned URN
		},
	}

	for i, tc := range tcs {
		fetched, created, err := models.GetOrCreateContactsFromURNs(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceOther, tc.urns)
		assert.NoError(t, err, "%d: error getting contact ids", i)
		assert.Equal(t, tc.fetched, fetched, "%d: fetched contacts mismatch", i)
		assert.Equal(t, tc.created, slices.AppendSeq([]urns.URN{}, maps.Keys(created)), "%d: created contacts mismatch", i)
	}
}

func TestGetOrCreateContactsFromURNsRace(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	assert.NoError(t, err)

	mdb := testsuite.NewMockDB(rt.DB, func(funcName string, call int) error {
		// Make beginning a transaction take a while to create race condition. All threads will fetch
		// URN owners and decide nobody owns the URN, so all threads will try to create a new contact.
		if funcName == "BeginTxx" {
			time.Sleep(100 * time.Millisecond)
		}
		return nil
	})

	var contacts [2]*models.Contact
	var errs [2]error

	test.RunConcurrently(2, func(i int) {
		var created map[urns.URN]*models.Contact
		_, created, errs[i] = models.GetOrCreateContactsFromURNs(ctx, mdb, oa, testdb.Admin.ID, models.ContactSourceOther, []urns.URN{urns.URN("telegram:100007")})
		contacts[i] = created[urns.URN("telegram:100007")]
	})

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	assert.Equal(t, contacts[0], contacts[1])
}

func TestGetContactIDsFromReferences(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	rt.DB.MustExec(`UPDATE contacts_contact SET is_active = FALSE, deleted_on = NOW() WHERE id = $1`, testdb.Cat.ID)

	ids, err := models.GetContactIDsFromReferences(ctx, rt.DB, testdb.Org1.ID, []*core.ContactReference{
		core.NewContactReference(testdb.Ann.UUID, "Ann"),
		core.NewContactReference(testdb.Bob.UUID, "Bob"),
		core.NewContactReference(testdb.Cat.UUID, "Cat"), // deleted
	})
	require.NoError(t, err)
	assert.ElementsMatch(t, []models.ContactID{testdb.Ann.ID, testdb.Bob.ID}, ids)
}

func TestGetActiveContactUUIDs(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	rt.DB.MustExec(`UPDATE contacts_contact SET is_active = FALSE, deleted_on = NOW() WHERE id = $1`, testdb.Bob.ID)

	uuids, err := models.GetActiveContactUUIDs(ctx, rt.DB, []core.ContactUUID{
		testdb.Ann.UUID,
		testdb.Bob.UUID,                        // released
		testdb.Org2Contact.UUID,                // other org but still active
		"e0c261e1-c95f-4a04-92c6-e6d13ea16d1a", // no such contact
	})
	require.NoError(t, err)
	assert.ElementsMatch(t, []core.ContactUUID{testdb.Ann.UUID, testdb.Org2Contact.UUID}, uuids)

	uuids, err = models.GetActiveContactUUIDs(ctx, rt.DB, nil)
	require.NoError(t, err)
	assert.Empty(t, uuids)
}

func TestContactExists(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	rt.DB.MustExec(`UPDATE contacts_contact SET is_active = FALSE, deleted_on = NOW() WHERE id = $1`, testdb.Dan.ID)

	tcs := []struct {
		orgID    models.OrgID
		uuid     core.ContactUUID
		groupID  models.GroupID
		status   models.ContactStatus
		expected bool
	}{
		{testdb.Org1.ID, testdb.Ann.UUID, models.GroupID(0), models.NilContactStatus, true},
		{testdb.Org1.ID, "e0c261e1-c95f-4a04-92c6-e6d13ea16d1a", models.GroupID(0), models.NilContactStatus, false}, // no such contact
		{testdb.Org1.ID, testdb.Org2Contact.UUID, models.GroupID(0), models.NilContactStatus, false},                // wrong org
		{testdb.Org1.ID, testdb.Ann.UUID, testdb.DoctorsGroup.ID, models.NilContactStatus, true},
		{testdb.Org1.ID, testdb.Bob.UUID, testdb.DoctorsGroup.ID, models.NilContactStatus, false}, // not a doctor
		{testdb.Org1.ID, testdb.Ann.UUID, models.GroupID(0), models.ContactStatusActive, true},
		{testdb.Org1.ID, testdb.Ann.UUID, models.GroupID(0), models.ContactStatusBlocked, false}, // not blocked
		{testdb.Org1.ID, testdb.Dan.UUID, models.GroupID(0), models.NilContactStatus, false},     // deleted
	}

	for i, tc := range tcs {
		exists, err := models.ContactExists(ctx, rt.DB, tc.orgID, tc.uuid, tc.groupID, tc.status)
		require.NoError(t, err)
		assert.Equal(t, tc.expected, exists, "%d: exists mismatch", i)
	}
}

func TestGetContactIDsPage(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	rt.DB.MustExec(`UPDATE contacts_contact SET is_active = FALSE, deleted_on = NOW() WHERE id = $1`, testdb.Bob.ID)

	// first page should return contacts, skipping deleted ones
	ids, err := models.GetContactIDsPage(ctx, rt.DB, testdb.Org1.ID, models.NilContactID, 3)
	require.NoError(t, err)
	assert.Equal(t, []models.ContactID{testdb.Ann.ID, testdb.Cat.ID, testdb.Dan.ID}, ids)

	// second page using last ID as cursor
	ids2, err := models.GetContactIDsPage(ctx, rt.DB, testdb.Org1.ID, ids[len(ids)-1], 3)
	require.NoError(t, err)

	// should not overlap with first page
	for _, id := range ids2 {
		assert.NotContains(t, ids, id)
	}
}

func TestGetContactIDsWithActiveTicketPage(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testdb.InsertClosedTicket(t, rt, "01992f54-5ab6-717a-a39e-e8ca91fb7262", testdb.Org1, testdb.Ann, testdb.DefaultTopic, nil)
	testdb.InsertOpenTicket(t, rt, "01992f54-5ab6-725e-be9c-0c6407efd755", testdb.Org1, testdb.Bob, testdb.DefaultTopic, time.Now(), nil)
	testdb.InsertPendingTicket(t, rt, "01992f54-5ab6-7498-a7f2-6aa246e45cfe", testdb.Org1, testdb.Cat, testdb.DefaultTopic, time.Now(), nil)
	testdb.InsertOpenTicket(t, rt, "01992f54-5ab6-7a1c-8f9e-1b2c3d4e5f60", testdb.Org1, testdb.Dan, testdb.DefaultTopic, time.Now(), nil)
	testdb.InsertOpenTicket(t, rt, "01992f54-5ab6-7b2d-9a0f-2c3d4e5f6071", testdb.Org2, testdb.Org2Contact, testdb.Org2DefaultTopic, time.Now(), nil)

	rt.DB.MustExec(`UPDATE contacts_contact SET is_active = FALSE, deleted_on = NOW() WHERE id = $1`, testdb.Dan.ID)

	ids, err := models.GetContactIDsWithActiveTicketPage(ctx, rt.DB, testdb.Org1.ID, models.NilContactID, 1)
	require.NoError(t, err)
	assert.Equal(t, []models.ContactID{testdb.Bob.ID}, ids)

	ids, err = models.GetContactIDsWithActiveTicketPage(ctx, rt.DB, testdb.Org1.ID, testdb.Bob.ID, 10)
	require.NoError(t, err)
	assert.Equal(t, []models.ContactID{testdb.Cat.ID}, ids)

	ids, err = models.GetContactIDsWithActiveTicketPage(ctx, rt.DB, testdb.Org1.ID, testdb.Cat.ID, 10)
	require.NoError(t, err)
	assert.Len(t, ids, 0)

	ids, err = models.GetContactIDsWithActiveTicketPage(ctx, rt.DB, testdb.Org2.ID, models.NilContactID, 10)
	require.NoError(t, err)
	assert.Equal(t, []models.ContactID{testdb.Org2Contact.ID}, ids)
}

func TestUpdateContactLastSeenAndModifiedOn(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	t0 := time.Now()
	time.Sleep(time.Millisecond * 5)

	err = models.UpdateContactModifiedOn(ctx, rt.DB, []models.ContactID{testdb.Ann.ID})
	assert.NoError(t, err)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE modified_on > $1 AND last_seen_on IS NULL`, t0).Returns(1)

	t1 := time.Now().Truncate(time.Millisecond)
	time.Sleep(time.Millisecond * 5)

	ann, _, _ := testdb.Ann.Load(t, rt, oa)

	err = ann.UpdateLastSeenOn(ctx, rt.DB, t1)
	assert.NoError(t, err)
	assert.Equal(t, t1, *ann.LastSeenOn())

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE modified_on > $1 AND last_seen_on = $1`, t1).Returns(1)

	ann, err = models.LoadContact(ctx, rt.DB, oa, testdb.Ann.ID)
	require.NoError(t, err)
	assert.NotNil(t, ann.LastSeenOn())
	assert.True(t, t1.Equal(*ann.LastSeenOn()))
	assert.True(t, ann.ModifiedOn().After(t1))
}

func TestUpdateContactStatus(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	err := models.UpdateContactStatus(ctx, rt.DB, []*models.ContactStatusChange{})
	assert.NoError(t, err)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'B'`, testdb.Ann.ID).Returns(0)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'S'`, testdb.Ann.ID).Returns(0)

	changes := make([]*models.ContactStatusChange, 0, 1)
	changes = append(changes, &models.ContactStatusChange{testdb.Ann.ID, core.ContactStatusBlocked})

	err = models.UpdateContactStatus(ctx, rt.DB, changes)
	assert.NoError(t, err)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'B'`, testdb.Ann.ID).Returns(1)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'S'`, testdb.Ann.ID).Returns(0)

	changes = make([]*models.ContactStatusChange, 0, 1)
	changes = append(changes, &models.ContactStatusChange{testdb.Ann.ID, core.ContactStatusStopped})

	err = models.UpdateContactStatus(ctx, rt.DB, changes)
	assert.NoError(t, err)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'B'`, testdb.Ann.ID).Returns(0)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contact WHERE id = $1 AND status = 'S'`, testdb.Ann.ID).Returns(1)

}

func TestUpdateContactURNs(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	assert.NoError(t, err)

	numInitialURNs := 0
	rt.DB.Get(&numInitialURNs, `SELECT count(*) FROM contacts_contacturn`)

	assertURNs := func(contact *testdb.Contact, expected []string) {
		actual := []string{}
		if contact != nil {
			err = rt.DB.Select(&actual, `SELECT identity FROM contacts_contacturn WHERE contact_id = $1 ORDER BY priority DESC`, contact.ID)
		} else {
			err = rt.DB.Select(&actual, `SELECT identity FROM contacts_contacturn WHERE contact_id IS NULL ORDER BY identity`)
		}
		require.NoError(t, err)
		assert.Equal(t, expected, actual, "URNs mismatch for contact %v", contact)
	}

	updateURNs := func(us map[*testdb.Contact][]urns.URN) {
		changes := make([]*models.ContactURNsChanged, 0, 4)
		for c, urnz := range us {
			mc, contact, _ := c.Load(t, rt, oa)

			for _, u := range urnz {
				// simulate how the engine would claim new URNs
				if !contact.HasURN(u) {
					claimed, err := models.ContactClaimURN(ctx, rt, oa.Org(), contact, u)
					assert.NoError(t, err)
					assert.True(t, claimed)
				}
			}

			changes = append(changes, &models.ContactURNsChanged{mc, urnz})
		}

		tx := rt.DB.MustBegin()

		err = models.UpdateContactURNs(ctx, rt, tx, oa, changes)
		assert.NoError(t, err)
		assert.NoError(t, tx.Commit())
	}

	assertURNs(testdb.Ann, []string{"tel:+16055741111"})
	assertURNs(testdb.Bob, []string{"tel:+16055742222"})
	assertURNs(testdb.Cat, []string{"tel:+16055743333"})

	updateURNs(map[*testdb.Contact][]urns.URN{
		testdb.Ann: {"tel:+16055550111", "tel:+16055741111"}, // give Ann a new lower priority URN
		testdb.Bob: {"tel:+16055742222", "tel:+16055550112"}, // give Bob a new lower priority URN
	})

	assertURNs(testdb.Ann, []string{"tel:+16055550111", "tel:+16055741111"})
	assertURNs(testdb.Bob, []string{"tel:+16055742222", "tel:+16055550112"})
	assertURNs(testdb.Cat, []string{"tel:+16055743333"})
	assertURNs(nil, []string{})                                                                      // no orphan URNs
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contacturn`).Returns(numInitialURNs + 2) // but 2 new URNs

	updateURNs(map[*testdb.Contact][]urns.URN{
		testdb.Ann: {"tel:+16055550111"}, // remove a URN from Ann
	})

	assertURNs(testdb.Ann, []string{"tel:+16055550111"})
	assertURNs(testdb.Bob, []string{"tel:+16055742222", "tel:+16055550112"})
	assertURNs(testdb.Cat, []string{"tel:+16055743333"})
	assertURNs(nil, []string{"tel:+16055741111"}) // now orphaned

	updateURNs(map[*testdb.Contact][]urns.URN{
		testdb.Bob: {}, // release Bob's URNs
	})

	assertURNs(testdb.Bob, []string{})

	updateURNs(map[*testdb.Contact][]urns.URN{ // give Bob's URNs to Ann and Dan
		testdb.Ann: {"tel:+16055550111", "tel:+16055550112"},
		testdb.Cat: {"tel:+16055743333"},
		testdb.Dan: {"tel:+16055742222"},
	})

	assertURNs(testdb.Ann, []string{"tel:+16055550111", "tel:+16055550112"})
	assertURNs(testdb.Bob, []string{})
	assertURNs(testdb.Cat, []string{"tel:+16055743333"})
	assertURNs(testdb.Dan, []string{"tel:+16055742222"})

	// add new URN to Ann and don't change anything for Cat
	updateURNs(map[*testdb.Contact][]urns.URN{
		testdb.Ann: {"tel:+16055550111", "tel:+16055550112", "tel:+16055550113"},
		testdb.Cat: {"tel:+16055743333"},
	})

	assertURNs(testdb.Ann, []string{"tel:+16055550111", "tel:+16055550112", "tel:+16055550113"})
	assertURNs(testdb.Bob, []string{})
	assertURNs(testdb.Cat, []string{"tel:+16055743333"})
	assertURNs(testdb.Dan, []string{"tel:+16055742222"})

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contacturn`).Returns(numInitialURNs + 3)
}

func TestReassignShellContactURN(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa := testdb.Org1.Load(t, rt)

	// create a shell contact with only a WhatsApp BSUID URN
	shell := testdb.InsertContact(t, rt, testdb.Org1, "8b2b8b4c-8e6e-4c96-9e9c-bf6b56a04e37", "Shell", "eng", models.ContactStatusActive)
	shellURNID := testdb.InsertContactURN(t, rt, testdb.Org1, shell, "whatsapp:US.A1B2C3", 1000, nil)

	// and a contact with a BSUID URN as well as a phone URN
	other := testdb.InsertContact(t, rt, testdb.Org1, "a5b62498-f593-4dd2-a390-e2ff5b6d3c5b", "Other", "eng", models.ContactStatusActive)
	testdb.InsertContactURN(t, rt, testdb.Org1, other, "tel:+16055550131", 1000, nil)
	otherURNID := testdb.InsertContactURN(t, rt, testdb.Org1, other, "whatsapp:US.D4E5F6", 999, nil)

	var shellModifiedOn, annModifiedOn time.Time
	require.NoError(t, rt.DB.Get(&shellModifiedOn, `SELECT modified_on FROM contacts_contact WHERE id = $1`, shell.ID))
	require.NoError(t, rt.DB.Get(&annModifiedOn, `SELECT modified_on FROM contacts_contact WHERE id = $1`, testdb.Ann.ID))

	// noop if URN doesn't exist
	ownerID, reassigned, err := models.ReassignShellContactURN(ctx, rt.DB, oa, testdb.Ann.ID, "whatsapp:US.XXXXXX")
	assert.NoError(t, err)
	assert.Equal(t, models.NilContactID, ownerID)
	assert.False(t, reassigned)

	// noop if URN is already owned by the given contact
	ownerID, reassigned, err = models.ReassignShellContactURN(ctx, rt.DB, oa, shell.ID, "whatsapp:US.A1B2C3")
	assert.NoError(t, err)
	assert.Equal(t, models.NilContactID, ownerID)
	assert.False(t, reassigned)

	// URN owned by a contact with other URNs isn't reassigned
	ownerID, reassigned, err = models.ReassignShellContactURN(ctx, rt.DB, oa, testdb.Ann.ID, "whatsapp:US.D4E5F6")
	assert.NoError(t, err)
	assert.Equal(t, other.ID, ownerID)
	assert.False(t, reassigned)
	assertdb.Query(t, rt.DB, `SELECT contact_id FROM contacts_contacturn WHERE id = $1`, otherURNID).Returns(int64(other.ID))

	// URN owned by a shell contact is reassigned and both contacts have modified_on bumped
	ownerID, reassigned, err = models.ReassignShellContactURN(ctx, rt.DB, oa, testdb.Ann.ID, "whatsapp:US.A1B2C3")
	assert.NoError(t, err)
	assert.Equal(t, shell.ID, ownerID)
	assert.True(t, reassigned)
	assertdb.Query(t, rt.DB, `SELECT contact_id FROM contacts_contacturn WHERE id = $1`, shellURNID).Returns(int64(testdb.Ann.ID))
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contacturn WHERE contact_id = $1`, shell.ID).Returns(0)

	var newModifiedOn time.Time
	require.NoError(t, rt.DB.Get(&newModifiedOn, `SELECT modified_on FROM contacts_contact WHERE id = $1`, shell.ID))
	assert.True(t, newModifiedOn.After(shellModifiedOn))
	require.NoError(t, rt.DB.Get(&newModifiedOn, `SELECT modified_on FROM contacts_contact WHERE id = $1`, testdb.Ann.ID))
	assert.True(t, newModifiedOn.After(annModifiedOn))
}

func TestLoadContactURNs(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa := testdb.Org1.Load(t, rt)
	_, _, annURNs := testdb.Ann.Load(t, rt, oa)
	_, _, bobURNs := testdb.Bob.Load(t, rt, oa)

	urns, err := models.LoadContactURNs(ctx, rt.DB, []models.URNID{annURNs[0].ID, bobURNs[0].ID})
	assert.NoError(t, err)
	assert.ElementsMatch(t, []*models.ContactURN{annURNs[0], bobURNs[0]}, urns)
}

func TestContactLimit(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	defer models.FlushCache()

	// org 1 starts with 124 contacts so give it room for 2 more
	rt.DB.MustExec(`UPDATE orgs_org SET limits = '{"contacts": 126}' WHERE id = $1`, testdb.Org1.ID)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	// fetching an existing contact is never affected by the limit
	_, _, created, err := models.GetOrCreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceOther, []urns.URN{testdb.Ann.URN}, models.NilChannelID)
	assert.NoError(t, err)
	assert.False(t, created)

	_, _, err = models.CreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceUI, "Zed", i18n.NilLanguage, models.ContactStatusActive, []urns.URN{"telegram:100001"})
	assert.NoError(t, err)

	_, _, created, err = models.GetOrCreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceOther, []urns.URN{"telegram:100002"}, models.NilChannelID)
	assert.NoError(t, err)
	assert.True(t, created)

	// we're now at the limit so creating another fails
	_, _, err = models.CreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceUI, "Yan", i18n.NilLanguage, models.ContactStatusActive, []urns.URN{"telegram:100003"})
	assert.EqualError(t, err, "workspace has reached its limit of 126 contacts")

	var lerr *models.LimitReachedError
	if assert.ErrorAs(t, err, &lerr) {
		assert.Equal(t, "contacts", lerr.Limit)
		assert.Equal(t, 126, lerr.Max)
	}

	_, _, _, err = models.GetOrCreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceOther, []urns.URN{"telegram:100004"}, models.NilChannelID)
	assert.ErrorAs(t, err, &lerr)

	// but fetching an existing contact still works
	_, _, created, err = models.GetOrCreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceOther, []urns.URN{"telegram:100001"}, models.NilChannelID)
	assert.NoError(t, err)
	assert.False(t, created)

	// and so does a bulk fetch which doesn't need to create anything
	fetched, cr, err := models.GetOrCreateContactsFromURNs(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceOther, []urns.URN{testdb.Ann.URN, "telegram:100001"})
	assert.NoError(t, err)
	assert.Len(t, fetched, 2)
	assert.Len(t, cr, 0)

	// a bulk call which would need to create is rejected up front and creates nothing
	_, _, err = models.GetOrCreateContactsFromURNs(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceOther, []urns.URN{testdb.Ann.URN, "telegram:100005"})
	assert.ErrorAs(t, err, &lerr)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contacturn WHERE identity = 'telegram:100005'`).Returns(0)

	// raise the limit but not enough for a bulk call that needs 2 new contacts
	rt.DB.MustExec(`UPDATE orgs_org SET limits = '{"contacts": 127}' WHERE id = $1`, testdb.Org1.ID)
	models.FlushCache()

	oa, err = models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	_, _, err = models.GetOrCreateContactsFromURNs(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceOther, []urns.URN{"telegram:100005", "telegram:100006"})
	assert.ErrorAs(t, err, &lerr)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contacturn WHERE identity IN ('telegram:100005', 'telegram:100006')`).Returns(0)

	// with room for one, that one is created
	_, cr, err = models.GetOrCreateContactsFromURNs(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceOther, []urns.URN{"telegram:100005"})
	assert.NoError(t, err)
	assert.Len(t, cr, 1)

	// an org with no explicit limit falls back to the configured default
	rt.DB.MustExec(`UPDATE orgs_org SET limits = '{}' WHERE id = $1`, testdb.Org1.ID)
	models.FlushCache()

	oa, err = models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)
	assert.Equal(t, models.NoLimit, oa.Org().ContactLimit())

	rt.Config.DefaultContactLimit = 127
	_, _, err = models.CreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceUI, "Yan", i18n.NilLanguage, models.ContactStatusActive, []urns.URN{"telegram:100007"})
	assert.ErrorAs(t, err, &lerr)
	assert.Equal(t, 127, lerr.Max)

	// which an explicit limit on the workspace overrides
	rt.DB.MustExec(`UPDATE orgs_org SET limits = '{"contacts": 200}' WHERE id = $1`, testdb.Org1.ID)
	models.FlushCache()

	oa, err = models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	_, _, err = models.CreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceUI, "Yan", i18n.NilLanguage, models.ContactStatusActive, []urns.URN{"telegram:100007"})
	assert.NoError(t, err)

	// a default of zero means no limit
	rt.DB.MustExec(`UPDATE orgs_org SET limits = '{}' WHERE id = $1`, testdb.Org1.ID)
	rt.Config.DefaultContactLimit = 0
	models.FlushCache()

	oa, err = models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	_, _, err = models.CreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceUI, "Xu", i18n.NilLanguage, models.ContactStatusActive, []urns.URN{"telegram:100008"})
	assert.NoError(t, err)
}

func TestContactTallies(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)
	vc := rt.VK.Get()
	defer vc.Close()

	// tallies are by the UTC day contacts are created on
	dates.SetNowFunc(dates.NewFixedNow(time.Date(2026, 11, 3, 23, 30, 0, 0, time.FixedZone("", -2*3600))))
	defer dates.SetNowFunc(time.Now)

	assert.Equal(t, map[string]int64{"O1|contacts/new:inbound@2026-11-04": 3}, models.ContactTallies(testdb.Org1.ID, models.ContactSourceInbound, 3, dates.Now()))

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	_, _, err = models.CreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceUI, "Zed", i18n.NilLanguage, models.ContactStatusActive, []urns.URN{"telegram:100001"})
	require.NoError(t, err)

	// a contact which couldn't be created isn't counted
	_, _, err = models.CreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceUI, "Yan", i18n.NilLanguage, models.ContactStatusActive, []urns.URN{"telegram:100001"})
	require.Error(t, err)

	// and neither is a contact which already existed
	for _, urn := range []urns.URN{"telegram:100001", testdb.Ann.URN} {
		_, _, created, err := models.GetOrCreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceInbound, []urns.URN{urn}, models.NilChannelID)
		require.NoError(t, err)
		assert.False(t, created)
	}

	assertvk.HGetAll(t, vc, "{tallies}:live", map[string]string{"O1|contacts/new:ui@2026-11-04": "1"})

	for _, urn := range []urns.URN{"telegram:100002", "telegram:100003"} {
		_, _, created, err := models.GetOrCreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceInbound, []urns.URN{urn}, testdb.TwilioChannel.ID)
		require.NoError(t, err)
		assert.True(t, created)
	}

	_, _, err = models.CreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceAPI, "Wu", i18n.NilLanguage, models.ContactStatusActive, []urns.URN{"telegram:100006"})
	require.NoError(t, err)

	_, _, created, err := models.GetOrCreateContact(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceImport, []urns.URN{"telegram:100004"}, models.NilChannelID)
	require.NoError(t, err)
	assert.True(t, created)

	// only the URNs which don't have a contact are counted
	fetchedByURN, createdByURN, err := models.GetOrCreateContactsFromURNs(ctx, rt.DB, oa, testdb.Admin.ID, models.ContactSourceOther, []urns.URN{testdb.Bob.URN, "telegram:100004", "telegram:100005"})
	require.NoError(t, err)
	assert.Len(t, fetchedByURN, 2)
	assert.Len(t, createdByURN, 1)

	// contacts created elsewhere can be counted explicitly
	models.IncrementContactTallies(ctx, rt, testdb.Org2.ID, models.ContactSourceInbound, 1, dates.Now())

	assertvk.HGetAll(t, vc, "{tallies}:live", map[string]string{
		"O1|contacts/new:ui@2026-11-04":      "1",
		"O1|contacts/new:api@2026-11-04":     "1",
		"O1|contacts/new:inbound@2026-11-04": "2",
		"O1|contacts/new:import@2026-11-04":  "1",
		"O1|contacts/new:other@2026-11-04":   "1",
		"O2|contacts/new:inbound@2026-11-04": "1",
	})

	// they're kept for 400 days
	_, err = rt.Tallies.Flush(ctx, vc, models.NewTallyStore(rt.DB, rt.Tallies.KeyBase()), 10)
	require.NoError(t, err)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM orgs_orgtally WHERE scope LIKE 'contacts/new:%' AND expires_on = '2027-12-09'`).Returns(6)
	assertdb.Query(t, rt.DB, `SELECT count FROM orgs_orgtally WHERE org_id = 1 AND scope = 'contacts/new:inbound@2026-11-04'`).Returns(2)
}
