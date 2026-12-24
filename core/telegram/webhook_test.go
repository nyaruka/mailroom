package telegram_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/aws/dynamo/dyntest"
	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/httpx"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/telegram"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	getURL       = "https://api.telegram.org/bot123:sesame/getWebhookInfo"
	setURL       = "https://api.telegram.org/bot123:sesame/setWebhook"
	unauthorized = `{"ok": false, "error_code": 401, "description": "Unauthorized"}`
)

func respond(status int, body string) *httpx.MockResponse {
	return httpx.NewMockResponse(status, nil, []byte(body))
}

func pointsTo(u string) *httpx.MockResponse {
	return respond(200, fmt.Sprintf(`{"ok": true, "result": {"url": "%s", "pending_update_count": 0}}`, u))
}

func insertChannel(t *testing.T, rt *runtime.Runtime) (*models.OrgAssets, *models.Channel) {
	ch := testdb.InsertChannel(t, rt, testdb.Org1, "TG", "Telegram", "mybot", []string{"telegram"}, "SR", map[string]any{"auth_token": "123:sesame", "callback_domain": "example.com"})
	oa, err := models.GetOrgAssetsWithRefresh(t.Context(), rt, testdb.Org1.ID, models.RefreshChannels)
	require.NoError(t, err)
	return oa, oa.ChannelByID(ch.ID)
}

func assertRecorded(t *testing.T, rt *runtime.Runtime, channel *models.Channel, state *models.ChannelWebhookState, openIncidents, incidents, logs int, label string) {
	t.Helper()

	actual, err := models.GetChannelWebhookState(t.Context(), rt.DB, channel.ID())
	require.NoError(t, err)
	assert.Equal(t, state, actual, label)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM notifications_incident WHERE incident_type = 'channel:not_receiving' AND channel_id = $1 AND ended_on IS NULL`, channel.ID()).Returns(openIncidents, label)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM notifications_incident WHERE incident_type = 'channel:not_receiving' AND channel_id = $1`, channel.ID()).Returns(incidents, label)

	rt.Dynamo.Main.Flush()
	dyntest.AssertCount(t, rt.Dynamo.Main.Client(), rt.Dynamo.Main.Table(), logs, label)
}

func TestCheckWebhook(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	defer dates.SetNowFunc(time.Now)

	oa, channel := insertChannel(t, rt)

	ours := fmt.Sprintf("https://example.com/c/tg/%s/receive", channel.UUID())
	start := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	at := func(hours int) *time.Time { t := start.Add(time.Duration(hours) * time.Hour); return &t }

	ok := &models.ChannelWebhookState{Status: "ok"}

	// each check follows on from the one before - nothing is mocked for changing the webhook, so trying to would fail
	tcs := []struct {
		label         string
		hour          int
		logAll        bool
		response      *httpx.MockResponse
		err           string
		state         *models.ChannelWebhookState
		openIncidents int
		incidents     int
		logs          int
	}{
		{label: "healthy channel records nothing", hour: 0, logAll: true, response: pointsTo(ours)},
		{label: "still us on another domain", hour: 0, response: pointsTo(fmt.Sprintf("https://old.example.com/c/tg/%s/receive", channel.UUID()))},
		{
			label: "telegram being down isn't a problem with the channel", hour: 0, response: respond(502, `bad gateway`),
			err: "error getting webhook info: unexpected response with status 502",
		},
		{
			label: "nor is being rate limited", hour: 0, response: respond(429, `{"ok": false, "error_code": 429, "description": "Too Many Requests"}`),
			err: "error getting webhook info: received error response with status 429",
		},
		{
			label: "pointed somewhere else", hour: 0, response: pointsTo("https://push.example.org/bots/secret"),
			state: &models.ChannelWebhookState{Status: "repointed", Host: "push.example.org", Since: at(0)}, openIncidents: 1, incidents: 1, logs: 1,
		},
		{
			label: "known problem not logged again", hour: 1, response: pointsTo("https://push.example.org/bots/secret"),
			state: &models.ChannelWebhookState{Status: "repointed", Host: "push.example.org", Since: at(0)}, openIncidents: 1, incidents: 1, logs: 1,
		},
		{
			label: "unless asked to", hour: 1, logAll: true, response: pointsTo("https://push.example.org/bots/secret"),
			state: &models.ChannelWebhookState{Status: "repointed", Host: "push.example.org", Since: at(0)}, openIncidents: 1, incidents: 1, logs: 2,
		},
		{
			label: "not being able to check changes nothing", hour: 1, response: respond(502, `bad gateway`), err: "error getting webhook info: unexpected response with status 502",
			state: &models.ChannelWebhookState{Status: "repointed", Host: "push.example.org", Since: at(0)}, openIncidents: 1, incidents: 1, logs: 2,
		},
		{
			label: "token since revoked is part of the same incident", hour: 2, response: respond(401, unauthorized),
			state: &models.ChannelWebhookState{Status: "invalid_token", Since: at(0)}, openIncidents: 1, incidents: 1, logs: 3,
		},
		{label: "fixed by somebody else", hour: 3, response: pointsTo(ours), state: ok, openIncidents: 0, incidents: 1, logs: 4},
		{label: "stays healthy", hour: 4, logAll: true, response: pointsTo(ours), state: ok, openIncidents: 0, incidents: 1, logs: 4},
		{
			label: "webhook removed", hour: 5, response: pointsTo(""),
			state: &models.ChannelWebhookState{Status: "repointed", Since: at(5)}, openIncidents: 1, incidents: 2, logs: 5,
		},
		{
			label: "bot connected to another channel", hour: 6, logAll: true, response: pointsTo("https://example.com/c/tg/b1f1c0de-5a3e-4d0c-9c1b-2f6a7e8d9c10/receive"),
			state: &models.ChannelWebhookState{Status: "repointed", Host: "example.com", Since: at(5)}, openIncidents: 1, incidents: 2, logs: 6,
		},
	}

	for _, tc := range tcs {
		dates.SetNowFunc(dates.NewFixedNow(*at(tc.hour)))

		var transport *httpx.MocksTransport
		rt.HTTP.Services.Transport, transport = testsuite.MockTransport(map[string][]*httpx.MockResponse{getURL: {tc.response}})

		current, err := telegram.CheckWebhook(ctx, rt, oa, channel, tc.logAll)
		if tc.err != "" {
			assert.EqualError(t, err, tc.err, tc.label)
		} else {
			assert.NoError(t, err, tc.label)
			if tc.state != nil {
				assert.Equal(t, tc.state, current, tc.label)
			}
		}
		assert.False(t, transport.HasUnused(), "%s: unused mocks", tc.label)

		assertRecorded(t, rt, channel, tc.state, tc.openIncidents, tc.incidents, tc.logs, tc.label)
	}

	// admins are notified of each incident
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM notifications_notification WHERE notification_type = 'incident:started' AND user_id = $1`, testdb.Admin.ID).Returns(2)
}

func TestReconnectWebhook(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	defer dates.SetNowFunc(time.Now)

	oa, channel := insertChannel(t, rt)

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	dates.SetNowFunc(dates.NewFixedNow(now))

	repointed := &models.ChannelWebhookState{Status: "repointed", Host: "push.example.org", Since: &now}
	success := respond(200, `{"ok": true, "result": true}`)

	var transport *httpx.MocksTransport
	rt.HTTP.Services.Transport, transport = testsuite.MockTransport(map[string][]*httpx.MockResponse{
		getURL: {pointsTo("https://push.example.org/bots/secret")},
		setURL: {respond(500, `{"ok": false, "error_code": 500}`), success, success, respond(401, unauthorized)},
	})

	_, err := telegram.CheckWebhook(ctx, rt, oa, channel, false)
	assert.NoError(t, err)
	assertRecorded(t, rt, channel, repointed, 1, 1, 1, "repointed")

	// a failed attempt is logged but changes nothing
	_, err = telegram.ReconnectWebhook(ctx, rt, oa, channel)
	assert.EqualError(t, err, "error setting webhook: received error response with status 500")
	assertRecorded(t, rt, channel, repointed, 1, 1, 2, "reconnect failed")

	state, err := telegram.ReconnectWebhook(ctx, rt, oa, channel)
	assert.NoError(t, err)
	assert.Equal(t, models.ChannelWebhookOK, state.Status)
	assertRecorded(t, rt, channel, &models.ChannelWebhookState{Status: "ok"}, 0, 1, 3, "reconnected")

	// reconnecting a channel that's fine is harmless and still logged
	_, err = telegram.ReconnectWebhook(ctx, rt, oa, channel)
	assert.NoError(t, err)
	assertRecorded(t, rt, channel, &models.ChannelWebhookState{Status: "ok"}, 0, 1, 4, "reconnected again")

	state, err = telegram.ReconnectWebhook(ctx, rt, oa, channel)
	assert.NoError(t, err)
	assert.Equal(t, models.ChannelWebhookInvalidToken, state.Status)
	assertRecorded(t, rt, channel, &models.ChannelWebhookState{Status: "invalid_token", Since: &now}, 1, 2, 5, "token revoked")

	assert.False(t, transport.HasUnused())

	for _, r := range transport.Requests() {
		if r.Method == "POST" {
			assert.NoError(t, r.ParseForm())
			assert.Equal(t, fmt.Sprintf("https://example.com/c/tg/%s/receive", channel.UUID()), r.PostForm.Get("url"))
		}
	}
}
