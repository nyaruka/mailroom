package telegram_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/aws/dynamo/dyntest"
	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/httpx"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/telegram"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckWebhook(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	defer dates.SetNowFunc(time.Now)

	const (
		getURL       = "https://api.telegram.org/bot123:sesame/getWebhookInfo"
		setURL       = "https://api.telegram.org/bot123:sesame/setWebhook"
		unauthorized = `{"ok": false, "error_code": 401, "description": "Unauthorized"}`
	)

	ch := testdb.InsertChannel(t, rt, testdb.Org1, "TG", "Telegram", "mybot", []string{"telegram"}, "SR", map[string]any{"auth_token": "123:sesame", "callback_domain": "example.com"})
	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshChannels)
	require.NoError(t, err)
	channel := oa.ChannelByID(ch.ID)

	ours := fmt.Sprintf("https://example.com/c/tg/%s/receive", ch.UUID)
	pointsTo := func(u string) *httpx.MockResponse {
		return httpx.NewMockResponse(200, nil, fmt.Appendf(nil, `{"ok": true, "result": {"url": "%s", "pending_update_count": 0}}`, u))
	}
	respond := func(status int, body string) *httpx.MockResponse {
		return httpx.NewMockResponse(status, nil, []byte(body))
	}

	start := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	at := func(hours int) *time.Time { t := start.Add(time.Duration(hours) * time.Hour); return &t }

	numLogs := 0

	// each check follows on from the one before
	tcs := []struct {
		label    string
		hour     int
		logAll   bool
		get      *httpx.MockResponse
		set      *httpx.MockResponse
		err      string
		state    *models.ChannelWebhookState
		isLogged bool
	}{
		{
			label: "healthy channel records nothing", hour: 0, logAll: true, get: pointsTo(ours),
		},
		{
			label: "our path on another of our domains is still us", hour: 0, get: pointsTo(fmt.Sprintf("https://old.example.com/c/tg/%s/receive", ch.UUID)),
		},
		{
			label: "telegram being down isn't a problem with the channel", hour: 0, get: respond(502, `bad gateway`),
			err: "error getting webhook info: unexpected response with status 502",
		},
		{
			label: "nor is being rate limited", hour: 0, get: respond(429, `{"ok": false, "error_code": 429, "description": "Too Many Requests"}`),
			err: "error getting webhook info: received error response with status 429",
		},
		{
			label: "failed repair", hour: 0, get: pointsTo("https://push.example.org/bots/secret"), set: respond(500, `{"ok": false, "error_code": 500}`),
			state: &models.ChannelWebhookState{Status: "repointed", Host: "push.example.org", Since: at(0)}, isLogged: true,
		},
		{
			label: "is retried and succeeds", hour: 1, get: pointsTo("https://push.example.org/bots/secret"), set: respond(200, `{"ok": true, "result": true}`),
			state: &models.ChannelWebhookState{Status: "ok"}, isLogged: true,
		},
		{
			label: "stays healthy", hour: 2, logAll: true, get: pointsTo(ours),
			state: &models.ChannelWebhookState{Status: "ok"},
		},
		{
			label: "changed again so repaired again", hour: 3, get: pointsTo("https://push.example.org/bots/secret"), set: respond(200, `{"ok": true, "result": true}`),
			state: &models.ChannelWebhookState{Status: "ok"}, isLogged: true,
		},
		{
			label: "webhook removed is repaired", hour: 26, get: pointsTo(""), set: respond(200, `{"ok": true, "result": true}`),
			state: &models.ChannelWebhookState{Status: "ok"}, isLogged: true,
		},
		{
			label: "bot connected to another channel is left alone", hour: 60, get: pointsTo("https://example.com/c/tg/b1f1c0de-5a3e-4d0c-9c1b-2f6a7e8d9c10/receive"),
			state: &models.ChannelWebhookState{Status: "repointed", Host: "example.com", Since: at(60)}, isLogged: true,
		},
		{
			label: "known problem not logged again", hour: 61, get: pointsTo("https://example.com/c/tg/b1f1c0de-5a3e-4d0c-9c1b-2f6a7e8d9c10/receive"),
			state: &models.ChannelWebhookState{Status: "repointed", Host: "example.com", Since: at(60)},
		},
		{
			label: "unless asked to", hour: 61, logAll: true, get: pointsTo("https://example.com/c/tg/b1f1c0de-5a3e-4d0c-9c1b-2f6a7e8d9c10/receive"),
			state: &models.ChannelWebhookState{Status: "repointed", Host: "example.com", Since: at(60)}, isLogged: true,
		},
		{
			label: "fixed by somebody else", hour: 61, get: pointsTo(ours),
			state: &models.ChannelWebhookState{Status: "ok"}, isLogged: true,
		},
		{
			label: "token revoked between calls", hour: 62, get: pointsTo("https://push.example.org"), set: respond(401, unauthorized),
			state: &models.ChannelWebhookState{Status: "invalid_token", Since: at(62)}, isLogged: true,
		},
		{
			label: "token still revoked", hour: 63, get: respond(401, unauthorized),
			state: &models.ChannelWebhookState{Status: "invalid_token", Since: at(62)},
		},
	}

	for _, tc := range tcs {
		dates.SetNowFunc(dates.NewFixedNow(*at(tc.hour)))

		mocks := map[string][]*httpx.MockResponse{getURL: {tc.get}}
		if tc.set != nil {
			mocks[setURL] = []*httpx.MockResponse{tc.set}
		}
		var transport *httpx.MocksTransport
		rt.HTTP.Services.Transport, transport = testsuite.MockTransport(mocks)

		current, repaired, err := telegram.CheckWebhook(ctx, rt, channel, tc.logAll)
		if tc.err != "" {
			assert.EqualError(t, err, tc.err, tc.label)
		} else {
			assert.NoError(t, err, tc.label)
			assert.Equal(t, tc.set != nil && current.Status == models.ChannelWebhookOK, repaired, tc.label)
			if tc.state != nil {
				assert.Equal(t, tc.state, current, tc.label)
			}
		}
		assert.False(t, transport.HasUnused(), "%s: unused mocks", tc.label)

		state, err := models.GetChannelWebhookState(ctx, rt.DB, ch.ID)
		require.NoError(t, err)
		assert.Equal(t, tc.state, state, tc.label)

		if tc.isLogged {
			numLogs++
		}
		rt.Dynamo.Main.Flush()
		dyntest.AssertCount(t, rt.Dynamo.Main.Client(), rt.Dynamo.Main.Table(), numLogs, tc.label)
	}
}
