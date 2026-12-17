package models_test

import (
	"testing"

	"github.com/nyaruka/gocommon/i18n"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/assets/static"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/nyaruka/mailroom/v26/utils/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssets(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	defer models.FlushCache()

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	flow, err := oa.FlowByUUID(testdb.Favorites.UUID) // from db
	assert.NoError(t, err)
	assert.Equal(t, "Favorites", flow.Name())

	flow, err = oa.FlowByUUID(testdb.Favorites.UUID) // from cache
	assert.NoError(t, err)
	assert.Equal(t, "Favorites", flow.Name())

	flow, err = oa.FlowByUUID(`c1b78e46-de99-4ae1-beb8-205801178c35`)
	assert.Equal(t, err, models.ErrNotFound)
	assert.Nil(t, flow)

	flow, err = oa.FlowByName("PICK A NUMBER") // from db
	assert.NoError(t, err)
	assert.Equal(t, "Pick a Number", flow.Name())

	flow, err = oa.FlowByName("pick a number") // from cache
	assert.NoError(t, err)
	assert.Equal(t, "Pick a Number", flow.Name())

	flow, err = oa.FlowByName(`not a flow`)
	assert.Equal(t, err, models.ErrNotFound)
	assert.Nil(t, flow)

	dbFlow, err := oa.FlowByID(testdb.IVRFlow.ID) // from db
	assert.NoError(t, err)
	assert.Equal(t, "IVR Flow", dbFlow.Name())

	dbFlow, err = oa.FlowByID(testdb.IVRFlow.ID) // from cache
	assert.NoError(t, err)
	assert.Equal(t, "IVR Flow", dbFlow.Name())

	dbFlow, err = oa.FlowByID(123456)
	assert.Equal(t, err, models.ErrNotFound)
	assert.Nil(t, dbFlow)
}

func TestFlowAssetConcurrency(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	defer models.FlushCache()

	test.RunConcurrently(100, func(i int) {
		oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
		require.NoError(t, err)

		flow, err := oa.FlowByUUID(testdb.Favorites.UUID)
		assert.NoError(t, err)
		assert.Equal(t, "Favorites", flow.Name())
	})
}

func TestCloneForSimulation(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	testChannels := []assets.Channel{
		static.NewChannel("d7be3965-4c76-4abd-af78-ebc0b84ab621", "Test Channel 1", "1234567890", []string{"tel"}, nil),
		static.NewChannel("fd130d20-65f8-43fc-a3c5-a3fa4d1e4193", "Test Channel 2", "2345678901", []string{"tel"}, nil),
	}

	clone, err := oa.CloneForSimulation(ctx, rt, testChannels)
	require.NoError(t, err)

	// test channels should be accesible to engine
	testChannel1 := clone.SessionAssets().Channels().Get("d7be3965-4c76-4abd-af78-ebc0b84ab621")
	assert.Equal(t, "Test Channel 1", testChannel1.Name())
	testChannel2 := clone.SessionAssets().Channels().Get("fd130d20-65f8-43fc-a3c5-a3fa4d1e4193")
	assert.Equal(t, "Test Channel 2", testChannel2.Name())

	// as well as the regular channels
	vonage := clone.SessionAssets().Channels().Get(testdb.VonageChannel.UUID)
	assert.Equal(t, "Vonage", vonage.Name())

	// original assets doesn't have the test channels
	testChannel1 = oa.SessionAssets().Channels().Get("d7be3965-4c76-4abd-af78-ebc0b84ab621")
	assert.Nil(t, testChannel1)

	// a second clone with different test channels doesn't clobber those of the first
	clone2, err := oa.CloneForSimulation(ctx, rt, []assets.Channel{
		static.NewChannel("5f0f6aa1-8b3a-4cb4-9c5b-2a1c5d4ee8a1", "Test Channel 3", "3456789012", []string{"tel"}, nil),
	})
	require.NoError(t, err)

	cloneChannels, _ := clone.Channels()
	clone2Channels, _ := clone2.Channels()
	assert.Equal(t, "Test Channel 1", cloneChannels[len(cloneChannels)-2].Name())
	assert.Equal(t, "Test Channel 2", cloneChannels[len(cloneChannels)-1].Name())
	assert.Equal(t, "Test Channel 3", clone2Channels[len(clone2Channels)-1].Name())
}

func TestContactCount(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	defer models.FlushCache()

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	count, err := oa.ContactCount(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 124, count)

	// counts include contacts of every status
	testdb.InsertContact(t, rt, testdb.Org1, "e6e6c2e7-df6b-4a41-b5a1-08b3ca1e1e2b", "Zed", i18n.NilLanguage, models.ContactStatusBlocked)

	// but our assets have memoized the previous count
	count, err = oa.ContactCount(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 124, count)

	models.FlushCache()

	oa, err = models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	count, err = oa.ContactCount(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 125, count)

	// counts are per org
	oa2, err := models.GetOrgAssets(ctx, rt, testdb.Org2.ID)
	require.NoError(t, err)

	count, err = oa2.ContactCount(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 121, count)
}
