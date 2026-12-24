package crons_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/httpx"
	"github.com/nyaruka/mailroom/v26/core/crons"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
)

func TestCheckTelegramWebhooks(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	defer dates.SetNowFunc(time.Now)

	insert := func(id int, name string) *testdb.Channel {
		ch := testdb.InsertChannel(t, rt, testdb.Org1, "TG", name, name, []string{"telegram"}, "SR", map[string]any{"auth_token": name, "callback_domain": "example.com"})
		rt.DB.MustExec(`UPDATE channels_channel SET id = $2 WHERE id = $1`, ch.ID, id)
		return ch
	}
	receive := func(id, day, count int) {
		rt.DB.MustExec(`INSERT INTO channels_channeltally(channel_id, scope, count) VALUES($1, $2, $3)
			ON CONFLICT (channel_id, scope) DO UPDATE SET count = channels_channeltally.count + EXCLUDED.count`, id, fmt.Sprintf("text:in@2026-12-%d", day), count)
	}

	// IDs determine the hour of each channel's daily check, i.e. 6:00 for all but the last which is 11:00
	insert(24006, "busy")
	repointed := insert(24030, "repointed")
	insert(24054, "unused")
	insert(24078, "broken")
	insert(24102, "disabled")
	insert(24011, "daily")
	receive(24006, 24, 5)
	receive(24030, 24, 5)
	receive(24102, 24, 5)
	rt.DB.MustExec(`UPDATE channels_channel SET sync_state = '{"webhook": {"status": "invalid_token"}}' WHERE id = 24078`)
	rt.DB.MustExec(`UPDATE channels_channel SET is_enabled = FALSE WHERE id = 24102`)

	cron := &crons.CheckTelegramWebhooksCron{}
	assert.Equal(t, time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC), cron.Next(time.Date(2026, 12, 24, 10, 0, 1, 0, time.UTC)))

	run := func(day, hour, minute int, expected map[string]any) {
		t.Helper()
		dates.SetNowFunc(dates.NewFixedNow(time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC)))
		res, err := cron.Run(ctx, rt)
		assert.NoError(t, err)
		assert.Equal(t, expected, res)
	}

	// with nothing to compare against, only the channel with a known problem is checked
	run(24, 10, 0, map[string]any{"queued": 1})

	// running again in the same hour, e.g. on another instance, does nothing
	run(24, 10, 1, nil)

	testsuite.ClearTasks(t, rt)

	// an hour later one channel has received more but another hasn't
	receive(24006, 24, 1)
	run(24, 11, 0, map[string]any{"queued": 3}) // repointed, broken and daily

	unauthorized := httpx.NewMockResponse(401, nil, []byte(`{"ok": false, "error_code": 401}`))
	var transport *httpx.MocksTransport
	rt.HTTP.Services.Transport, transport = testsuite.MockTransport(map[string][]*httpx.MockResponse{
		"https://api.telegram.org/botrepointed/getWebhookInfo": {httpx.NewMockResponse(200, nil, []byte(`{"ok": true, "result": {"url": "https://push.example.org"}}`))},
		"https://api.telegram.org/botbroken/getWebhookInfo":    {unauthorized},
		"https://api.telegram.org/botdaily/getWebhookInfo":     {unauthorized},
	})

	testsuite.FlushTasks(t, rt)

	assert.False(t, transport.HasUnused())
	assertdb.Query(t, rt.DB, `SELECT sync_state->'webhook'->>'status' FROM channels_channel WHERE uuid = $1`, repointed.UUID).Returns("repointed")
	assertdb.Query(t, rt.DB, `SELECT sync_state->'webhook'->>'status' FROM channels_channel WHERE id = 24011`).Returns("invalid_token")
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM channels_channel WHERE id = 24006 AND sync_state = '{}'`).Returns(1)

	// clear the problems so that what's checked next only depends on what's been received
	rt.DB.MustExec(`UPDATE channels_channel SET sync_state = '{}'`)

	// over midnight one channel receives more just before, another just after, and others nothing
	receive(24030, 24, 1)
	run(24, 23, 0, map[string]any{"queued": 0})
	receive(24006, 24, 1)
	receive(24030, 25, 1)
	run(25, 0, 0, map[string]any{"queued": 0})

	// the hour after that neither do
	run(25, 1, 0, map[string]any{"queued": 2})
}
