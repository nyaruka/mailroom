package models_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/i18n"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/test"
	"github.com/nyaruka/goflow/utils"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBroadcasts(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	bcast := models.NewBroadcast(
		testdb.Org1.ID,
		core.BroadcastTranslations{"eng": {Text: "Hi there"}},
		"eng",
		true,
		[]models.GroupID{testdb.DoctorsGroup.ID},
		[]models.ContactID{testdb.Dan.ID, testdb.Bob.ID, testdb.Ann.ID},
		[]urns.URN{"tel:+593979012345"},
		"age > 33",
		models.NoExclusions,
		testdb.Admin.ID,
	)
	bcast.TemplateID = testdb.GoodbyeTemplate.ID
	bcast.TemplateVariables = []string{"@contact.name"}

	err := models.InsertBroadcast(ctx, rt.DB, bcast)
	assert.NoError(t, err)
	assert.NotEqual(t, models.NilBroadcastID, bcast.ID)

	assertdb.Query(t, rt.DB, `SELECT base_language, translations->'eng'->>'text' AS text, template_id, template_variables[1] as var1, query, created_by_id FROM msgs_broadcast WHERE id = $1`, bcast.ID).Columns(map[string]any{
		"base_language": "eng", "text": "Hi there", "query": "age > 33", "template_id": int64(testdb.GoodbyeTemplate.ID), "var1": "@contact.name", "created_by_id": int64(testdb.Admin.ID),
	})

	// broadcasts without a creator are stored with NULL
	bcast2 := models.NewBroadcast(testdb.Org1.ID, core.BroadcastTranslations{"eng": {Text: "Hi"}}, "eng", true, nil, []models.ContactID{testdb.Ann.ID}, nil, "", models.NoExclusions, models.NilUserID)
	require.NoError(t, models.InsertBroadcast(ctx, rt.DB, bcast2))
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_broadcast WHERE id = $1 AND created_by_id IS NULL`, bcast2.ID).Returns(1)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_broadcast_groups WHERE broadcast_id = $1`, bcast.ID).Returns(1)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_broadcast_contacts WHERE broadcast_id = $1`, bcast.ID).Returns(3)

	err = bcast.SetQueued(ctx, rt.DB, 5)
	assert.NoError(t, err)
	assertdb.Query(t, rt.DB, `SELECT status, contact_count FROM msgs_broadcast WHERE id = $1`, bcast.ID).Columns(map[string]any{"status": "Q", "contact_count": 5})

	err = bcast.SetStarted(ctx, rt.DB)
	assert.NoError(t, err)
	assertdb.Query(t, rt.DB, `SELECT status FROM msgs_broadcast WHERE id = $1`, bcast.ID).Returns("S")

	err = bcast.SetCompleted(ctx, rt.DB)
	assert.NoError(t, err)
	assertdb.Query(t, rt.DB, `SELECT status FROM msgs_broadcast WHERE id = $1`, bcast.ID).Returns("C")

	err = bcast.SetFailed(ctx, rt.DB)
	assert.NoError(t, err)
	assertdb.Query(t, rt.DB, `SELECT status FROM msgs_broadcast WHERE id = $1`, bcast.ID).Returns("F")
}

func TestInsertChildBroadcast(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	schedID := testdb.InsertSchedule(t, rt, testdb.Org1, models.RepeatPeriodDaily, time.Now())
	bcast := testdb.InsertBroadcast(t, rt, testdb.Org1, "0199877e-0ed2-790b-b474-35099cea401c", `eng`, map[i18n.Language]string{`eng`: "Hello"}, schedID, []*testdb.Contact{testdb.Bob, testdb.Ann}, nil)

	var bj json.RawMessage
	err := rt.DB.GetContext(ctx, &bj, `SELECT ROW_TO_JSON(r) FROM (
		SELECT id, org_id, translations, base_language, template_id, template_variables, query, created_by_id, parent_id FROM msgs_broadcast WHERE id = $1
	) r`, bcast.ID)
	require.NoError(t, err)

	parent := &models.Broadcast{}
	jsonx.MustUnmarshal(bj, parent)

	child, err := models.InsertChildBroadcast(ctx, rt.DB, parent)
	assert.NoError(t, err)
	assert.Equal(t, parent.ID, child.ParentID)
	assert.Equal(t, parent.OrgID, child.OrgID)
	assert.Equal(t, parent.BaseLanguage, child.BaseLanguage)
	assert.Equal(t, parent.TemplateID, child.TemplateID)
	assert.Equal(t, parent.TemplateVariables, child.TemplateVariables)
}

func TestNonPersistentBroadcasts(t *testing.T) {
	testsuite.Runtime(t) // this test doesn't touch the database but still needs the runtime's global setup

	translations := core.BroadcastTranslations{"eng": {Text: "Hi there"}}

	// create a broadcast which doesn't actually exist in the DB
	bcast := models.NewBroadcast(
		testdb.Org1.ID,
		translations,
		"eng",
		true,
		[]models.GroupID{testdb.DoctorsGroup.ID},
		[]models.ContactID{testdb.Dan.ID, testdb.Bob.ID, testdb.Ann.ID},
		[]urns.URN{"tel:+593979012345"},
		"",
		models.NoExclusions,
		models.NilUserID,
	)

	assert.Equal(t, models.NilBroadcastID, bcast.ID)
	assert.Equal(t, testdb.Org1.ID, bcast.OrgID)
	assert.Equal(t, i18n.Language("eng"), bcast.BaseLanguage)
	assert.Equal(t, translations, bcast.Translations)
	assert.Equal(t, []models.GroupID{testdb.DoctorsGroup.ID}, bcast.GroupIDs)
	assert.Equal(t, []models.ContactID{testdb.Dan.ID, testdb.Bob.ID, testdb.Ann.ID}, bcast.ContactIDs)
	assert.Equal(t, []urns.URN{"tel:+593979012345"}, bcast.URNs)
	assert.Equal(t, "", bcast.Query)
	assert.Equal(t, models.NoExclusions, bcast.Exclusions)

	batch := bcast.CreateBatch([]models.ContactID{testdb.Dan.ID, testdb.Bob.ID}, []models.ContactID{testdb.Dan.ID})

	assert.Equal(t, models.NilBroadcastID, batch.BroadcastID)
	assert.NotNil(t, testdb.Org1.ID, batch.Broadcast)
	assert.Equal(t, []models.ContactID{testdb.Dan.ID, testdb.Bob.ID}, batch.ContactIDs)
	assert.Equal(t, []models.ContactID{testdb.Dan.ID}, batch.CreatedContactIDs)
}

func TestBroadcastSend(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshNone)
	require.NoError(t, err)

	defer test.MockUniverse()()

	tcs := []struct {
		contactLanguage   i18n.Language
		contactURN        urns.URN
		translations      core.BroadcastTranslations
		baseLanguage      i18n.Language
		expressions       bool
		templateID        models.TemplateID
		templateVariables []string
		expected          []byte
	}{
		{ // 0
			contactURN:      "tel:+593979000000",
			contactLanguage: i18n.NilLanguage,
			translations:    core.BroadcastTranslations{"eng": {Text: "Hi @contact"}},
			baseLanguage:    "eng",
			expressions:     false,
			expected: []byte(`{
				"uuid": "01969b47-0d53-76f8-95cf-9fca95f1c30a",
				"type": "msg_created",
				"created_on": "2025-05-04T12:30:48.123456789Z",
				"msg": {
					"urn": "tel:+593979000000",
					"channel": {
						"uuid": "8e7b62ee-2e84-4601-8fef-2e44c490b43e",
						"name": "Android"
					},
					"text": "Hi @contact",
					"locale": "eng-EC"
				},
				"broadcast_uuid": "01969b47-0583-76f8-98c7-1f0d5859f77e"
			}`),
		},
		{ // 1: contact language not set, uses base language
			contactURN:      "tel:+593979000001",
			contactLanguage: i18n.NilLanguage,
			translations:    core.BroadcastTranslations{"eng": {Text: "Hello @contact.name"}, "spa": {Text: "Hola @contact.name"}},
			baseLanguage:    "eng",
			expressions:     true,
			expected: []byte(`{
				"uuid": "01969b47-1cf3-76f8-b774-0a98171a0712",
				"type": "msg_created",
				"created_on": "2025-05-04T12:30:52.123456789Z",
				"msg": {
					"urn": "tel:+593979000001",
					"channel": {
						"uuid": "8e7b62ee-2e84-4601-8fef-2e44c490b43e",
						"name": "Android"
					},
					"text": "Hello Felix",
					"locale": "eng-EC"
				},
				"broadcast_uuid": "01969b47-1523-76f8-b20c-e3cb6203e029"
			}`),
		},
		{ // 2: contact language iggnored if it isn't a valid org language, even if translation exists
			contactURN:      "tel:+593979000002",
			contactLanguage: "spa",
			translations:    core.BroadcastTranslations{"eng": {Text: "Hello @contact.name"}, "spa": {Text: "Hola @contact.name"}},
			baseLanguage:    "eng",
			expressions:     true,
			expected: []byte(`{
				"uuid": "01969b47-2c93-76f8-9729-57745fb13b06",
				"type": "msg_created",
				"created_on": "2025-05-04T12:30:56.123456789Z",
				"msg": {
					"urn": "tel:+593979000002",
					"channel": {
						"uuid": "8e7b62ee-2e84-4601-8fef-2e44c490b43e",
						"name": "Android"
					},
					"text": "Hello Felix",
					"locale": "eng-EC"
				},
				"broadcast_uuid": "01969b47-24c3-76f8-aac5-d9d0ae409dbe"
			}`),
		},
		{ // 3: contact language used
			contactURN:      "tel:+593979000003",
			contactLanguage: "fra",
			translations: core.BroadcastTranslations{
				"eng": {Text: "Hello @contact.name", Attachments: []utils.Attachment{"audio/mp3:http://test.en.mp3"}, QuickReplies: []core.QuickReply{{Type: "text", Text: "yes"}, {Type: "text", Text: "no"}}},
				"fra": {Text: "Bonjour @contact.name", Attachments: []utils.Attachment{"audio/mp3:http://test.fr.mp3"}, QuickReplies: []core.QuickReply{{Type: "text", Text: "oui"}, {Type: "text", Text: "no"}}},
			},
			baseLanguage: "eng",
			expressions:  true,
			expected: []byte(`{
				"uuid": "01969b47-3c33-76f8-89aa-1577771fa183",
				"type": "msg_created",
				"created_on": "2025-05-04T12:31:00.123456789Z",
				"msg": {
					"urn": "tel:+593979000003",
					"channel": {
						"uuid": "8e7b62ee-2e84-4601-8fef-2e44c490b43e",
						"name": "Android"
					},
					"text": "Bonjour Felix",
					"attachments": [
						"audio/mp3:http://test.fr.mp3"
					],
					"quick_replies": [
						{
							"type": "text",
							"text": "oui"
						},
						{
							"type": "text",
							"text": "no"
						}
					],
					"locale": "fra-EC"
				},
				"broadcast_uuid": "01969b47-3463-76f8-8b42-056e0211d5b9"
			}`),
		},
		{ // 4: broadcast with template
			contactURN:        "facebook:1000000000002",
			contactLanguage:   "eng",
			translations:      core.BroadcastTranslations{"eng": {Text: "Hi @contact"}},
			baseLanguage:      "eng",
			expressions:       true,
			templateID:        testdb.ReviveTemplate.ID,
			templateVariables: []string{"@contact.name", "mice"},
			expected: []byte(`{
				"uuid": "01969b47-4bd3-76f8-b384-a4094c3d60be",
				"type": "msg_created",
				"created_on": "2025-05-04T12:31:04.123456789Z",
				"msg": {
					"urn": "facebook:1000000000002",
					"channel": {
						"uuid": "0f661e8b-ea9d-4bd3-9953-d368340acf91",
						"name": "Facebook"
					},
					"text": "Hi Felix, are you still experiencing problems with mice?",
					"templating": {
						"template": {
							"uuid": "9c22b594-fcab-4b29-9bcb-ce4404894a80",
							"name": "revive_issue"
						},
						"components": [
							{
								"name": "body",
								"type": "body/text",
								"variables": {
									"1": 0,
									"2": 1
								}
							}
						],
						"variables": [
							{
								"type": "text",
								"value": "Felix"
							},
							{
								"type": "text",
								"value": "mice"
							}
						]
					},
					"locale": "eng-US"
				},
				"broadcast_uuid": "01969b47-4403-76f8-a943-ec055bbeb3b4"
			}`),
		},
	}

	for i, tc := range tcs {
		contact := testdb.InsertContact(t, rt, testdb.Org1, core.NewContactUUID(), "Felix", tc.contactLanguage, models.ContactStatusActive)
		testdb.InsertContactURN(t, rt, testdb.Org1, contact, tc.contactURN, 1000, nil)

		bcast := &models.Broadcast{
			UUID:              core.NewBroadcastUUID(),
			OrgID:             testdb.Org1.ID,
			Translations:      tc.translations,
			BaseLanguage:      tc.baseLanguage,
			Expressions:       tc.expressions,
			TemplateID:        tc.templateID,
			TemplateVariables: tc.templateVariables,
		}
		err = models.InsertBroadcast(ctx, rt.DB, bcast)
		require.NoError(t, err)

		_, ec, _ := contact.Load(t, rt, oa)

		evt, err := bcast.Send(ctx, rt, oa, ec)
		require.NoError(t, err)

		assert.JSONEq(t, string(tc.expected), string(jsonx.MustMarshal(evt)), "%d: msg json mismatch", i)
	}
}

func TestBroadcastSendEvaluatesPerContact(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshNone)
	require.NoError(t, err)

	bcast := &models.Broadcast{
		UUID:  core.NewBroadcastUUID(),
		OrgID: testdb.Org1.ID,
		Translations: core.BroadcastTranslations{"eng": {
			Text:         "Hi @contact.first_name",
			Attachments:  []utils.Attachment{"image/jpeg:http://example.com/@(contact.first_name).jpg"},
			QuickReplies: []core.QuickReply{{Text: "I am @contact.first_name"}},
		}},
		BaseLanguage: "eng",
		Expressions:  true,
	}

	for _, c := range []*testdb.Contact{testdb.Ann, testdb.Bob} {
		_, contact, _ := c.Load(t, rt, oa)

		evt, err := bcast.Send(ctx, rt, oa, contact)
		require.NoError(t, err)

		name := contact.Name()
		assert.Equal(t, "Hi "+name, evt.Msg.Text())
		assert.Equal(t, []utils.Attachment{utils.Attachment("image/jpeg:http://example.com/" + name + ".jpg")}, evt.Msg.Attachments())
		assert.Equal(t, []core.QuickReply{{Text: "I am " + name}}, evt.Msg.QuickReplies())
	}

	// broadcast itself is unchanged
	assert.Equal(t, "image/jpeg:http://example.com/@(contact.first_name).jpg", string(bcast.Translations["eng"].Attachments[0]))
	assert.Equal(t, "I am @contact.first_name", bcast.Translations["eng"].QuickReplies[0].Text)
}
