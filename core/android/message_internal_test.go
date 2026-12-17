package android

import (
	"errors"
	"testing"
	"time"

	valkey "github.com/gomodule/redigo/redis"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/nyaruka/null/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateUnqueuable(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	origVK := rt.VK
	rt.VK = &valkey.Pool{Dial: func() (valkey.Conn, error) { return nil, errors.New("valkey is down") }}
	defer func() { rt.VK = origVK }()

	receivedOn := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)

	// if handling can't be queued, nothing is left behind for the relayer's resend to be taken as a duplicate of
	_, _, err = CreateMessage(ctx, rt, oa, testdb.AndroidChannel.ID, testdb.Ann.URN.Path(), "hi", receivedOn)
	assert.ErrorContains(t, err, "error queueing handle task")
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE direction = 'I' AND text = 'hi'`).Returns(0)

	_, err = CreateEvent(ctx, rt, oa, testdb.AndroidChannel.ID, testdb.Ann.URN.Path(), models.EventTypeMissedCall, null.Map[any]{}, receivedOn)
	assert.ErrorContains(t, err, "error queueing handle task")
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM channels_channelevent`).Returns(0)

	rt.VK = origVK

	// and so the resend creates them properly
	_, existing, err := CreateMessage(ctx, rt, oa, testdb.AndroidChannel.ID, testdb.Ann.URN.Path(), "hi", receivedOn)
	assert.NoError(t, err)
	assert.False(t, existing)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE direction = 'I' AND text = 'hi'`).Returns(1)
}
