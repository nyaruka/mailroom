package search_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/elastic"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/search"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveRecipients(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	group1 := testdb.InsertContactGroup(t, rt, testdb.Org1, "a85acec9-3895-4ffd-87c1-c69a25781a85", "Group 1", "", testdb.Cat, testdb.Dan)
	group2 := testdb.InsertContactGroup(t, rt, testdb.Org1, "eb578345-595e-4e36-a68b-6941e242cdbb", "Group 2", "", testdb.Cat)
	testdb.InsertOpenTicket(t, rt, "01992f54-5ab6-717a-a39e-e8ca91fb7262", testdb.Org1, testdb.Dan, testdb.DefaultTopic, time.Now(), nil)
	testdb.InsertPendingTicket(t, rt, "01992f54-5ab6-7498-a7f2-6aa246e45cfe", testdb.Org1, testdb.Cat, testdb.DefaultTopic, time.Now(), nil)

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshGroups)
	require.NoError(t, err)

	tcs := []struct {
		flow               *testdb.Flow
		recipients         *search.Recipients
		limit              int
		expectedIDs        []models.ContactID
		expectedCreatedIDs []models.ContactID
	}{
		{ // 0 nobody
			recipients:  &search.Recipients{},
			expectedIDs: []models.ContactID{},
		},
		{ // 1 only explicit contacts
			recipients: &search.Recipients{
				ContactIDs: []models.ContactID{testdb.Bob.ID, testdb.Dan.ID},
			},
			limit:       -1,
			expectedIDs: []models.ContactID{testdb.Bob.ID, testdb.Dan.ID},
		},
		{ // 2 explicit contacts, group and query
			recipients: &search.Recipients{
				ContactIDs: []models.ContactID{testdb.Bob.ID},
				GroupIDs:   []models.GroupID{group1.ID},
				Query:      `name = "Ann" OR name = "Bob"`,
			},
			limit:       -1,
			expectedIDs: []models.ContactID{testdb.Bob.ID, testdb.Cat.ID, testdb.Dan.ID, testdb.Ann.ID},
		},
		{ // 3 exclude group
			recipients: &search.Recipients{
				ContactIDs:      []models.ContactID{testdb.Cat.ID, testdb.Bob.ID},
				ExcludeGroupIDs: []models.GroupID{group2.ID},
			},
			limit:       -1,
			expectedIDs: []models.ContactID{testdb.Bob.ID},
		},
		{ // 4 exclude contacts with open tickets from a group (pending tickets don't exclude)
			recipients: &search.Recipients{
				GroupIDs:           []models.GroupID{group1.ID},
				ExcludeOpenTickets: true,
			},
			limit:       -1,
			expectedIDs: []models.ContactID{testdb.Cat.ID},
		},
		{ // 5 exclude explicit contacts with open tickets (pending tickets don't exclude)
			recipients: &search.Recipients{
				ContactIDs:         []models.ContactID{testdb.Bob.ID, testdb.Cat.ID, testdb.Dan.ID},
				ExcludeOpenTickets: true,
			},
			limit:       -1,
			expectedIDs: []models.ContactID{testdb.Bob.ID, testdb.Cat.ID},
		},
		{ // 6 limit number returned
			recipients: &search.Recipients{
				Query: `name = "Ann" OR name = "Bob"`,
			},
			limit:       1,
			expectedIDs: []models.ContactID{testdb.Ann.ID},
		},
		{ // 7 create new contacts from URNs
			recipients: &search.Recipients{
				ContactIDs: []models.ContactID{testdb.Bob.ID},
				URNs:       []urns.URN{"tel:+12345550101", "tel:+12345550102"},
				Exclusions: models.Exclusions{InAFlow: true},
			},
			limit:              -1,
			expectedIDs:        []models.ContactID{testdb.Bob.ID, 30000, 30001},
			expectedCreatedIDs: []models.ContactID{30000, 30001},
		},
		{ // 8 new contacts not included if excluding based on last seen
			recipients: &search.Recipients{
				URNs:       []urns.URN{"tel:+12345550103"},
				Exclusions: models.Exclusions{NotSeenSinceDays: 10},
			},
			limit:       -1,
			expectedIDs: []models.ContactID{},
		},
		{ // 9 new contacts is now an existing contact that can be searched
			recipients: &search.Recipients{
				URNs: []urns.URN{"tel:+12345550103"},
			},
			limit:       -1,
			expectedIDs: []models.ContactID{30002},
		},
		{ // 10 limit applies to explicit contacts too
			recipients: &search.Recipients{
				ContactIDs: []models.ContactID{testdb.Bob.ID, testdb.Dan.ID},
			},
			limit:       1,
			expectedIDs: []models.ContactID{testdb.Bob.ID},
		},
	}

	for i, tc := range tcs {
		testsuite.IndexContacts(t, rt)

		var flow *models.Flow
		if tc.flow != nil {
			flow = tc.flow.Load(t, rt, oa)
		}

		actualIDs, actualCreatedIDs, err := search.ResolveRecipients(ctx, rt, oa, testdb.Admin.ID, flow, tc.recipients, tc.limit)
		assert.NoError(t, err)
		assert.ElementsMatch(t, tc.expectedIDs, actualIDs, "contact ids mismatch in %d", i)
		assert.ElementsMatch(t, tc.expectedCreatedIDs, actualCreatedIDs, "created contact ids mismatch in %d", i)
	}

	// each URN which didn't have a contact was counted once, when its contact was created
	testsuite.AssertNewContactTallies(t, rt, map[string]int{"O1|contacts/new:other": 3})
}

func TestResolveRecipientsIndexesExcludedCreatedContacts(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	// resolve a raw URN with a last seen exclusion which the created contact can't satisfy
	matches, createdIDs, err := search.ResolveRecipients(ctx, rt, oa, testdb.Admin.ID, nil, &search.Recipients{
		URNs:       []urns.URN{"tel:+12345550199"},
		Exclusions: models.Exclusions{NotSeenSinceDays: 10},
	}, -1)
	require.NoError(t, err)
	assert.Empty(t, matches)
	assert.Empty(t, createdIDs)

	// contact is created but excluded, so it should have been indexed directly
	rt.ES.Writer.Flush()
	_, err = rt.ES.Client.Indices.Refresh().Index(rt.Config.ElasticContactsIndex).Do(ctx)
	require.NoError(t, err)

	src := map[string]any{"query": elastic.Nested("urns", elastic.Term("urns.path.keyword", "+12345550199"))}
	resp, err := rt.ES.Client.Count().Index(rt.Config.ElasticContactsIndex).Raw(bytes.NewReader(jsonx.MustMarshal(src))).Do(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), resp.Count, "expected excluded created contact to be indexed")
}

func TestResolveRecipientsIndexesTruncatedCreatedContacts(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	// resolve an existing contact and a raw URN with a limit that only leaves room for the existing contact
	matches, createdIDs, err := search.ResolveRecipients(ctx, rt, oa, testdb.Admin.ID, nil, &search.Recipients{
		ContactIDs: []models.ContactID{testdb.Bob.ID},
		URNs:       []urns.URN{"tel:+12345550198"},
	}, 1)
	require.NoError(t, err)
	assert.Equal(t, []models.ContactID{testdb.Bob.ID}, matches)
	assert.Empty(t, createdIDs)

	// contact is created but dropped by the limit, so it should have been indexed directly
	rt.ES.Writer.Flush()
	_, err = rt.ES.Client.Indices.Refresh().Index(rt.Config.ElasticContactsIndex).Do(ctx)
	require.NoError(t, err)

	src := map[string]any{"query": elastic.Nested("urns", elastic.Term("urns.path.keyword", "+12345550198"))}
	resp, err := rt.ES.Client.Count().Index(rt.Config.ElasticContactsIndex).Raw(bytes.NewReader(jsonx.MustMarshal(src))).Do(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), resp.Count, "expected truncated created contact to be indexed")
}
