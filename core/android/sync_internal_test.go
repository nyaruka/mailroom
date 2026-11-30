package android

import (
	"context"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/require"
)

func TestSaveSyncAfterCancel(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	channel, err := models.GetAndroidChannel(ctx, rt.DB, testdb.AndroidChannel.ID)
	require.NoError(t, err)

	// a request that has timed out or been dropped by the device still gets its sync recorded
	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	saveSync(cancelled, rt, channel, &models.AndroidSync{
		OrgID:       testdb.Org1.ID,
		ChannelID:   testdb.AndroidChannel.ID,
		ChannelUUID: testdb.AndroidChannel.UUID,
		SyncedOn:    time.Date(2026, 11, 28, 22, 53, 0, 0, time.UTC),
		PowerLevel:  42,
	})

	assertdb.Query(t, rt.DB, `SELECT sync_state->'android'->>'power_level' FROM channels_channel WHERE id = $1`, testdb.AndroidChannel.ID).Returns(`42`)
}
