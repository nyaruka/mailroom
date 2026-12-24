// Package telegram checks that Telegram bots still deliver their messages to their channels, and reconnects ones that
// don't.
package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/httpx"
	"github.com/nyaruka/gocommon/svclogs"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/utils"
)

const (
	apiURL = "https://api.telegram.org"

	configAuthToken = "auth_token"

	errorRepointed       = "webhook_repointed"
	errorReconnectFailed = "webhook_reconnect_failed"
	errorInvalidToken    = "webhook_invalid_token"
)

// ProviderError is returned when we can't get an answer from Telegram. That says nothing about whether a bot is still
// connected to its channel, so what's recorded on the channel isn't changed.
type ProviderError struct {
	action string
	err    error
}

func (e *ProviderError) Error() string { return fmt.Sprintf("error %s: %s", e.action, e.err) }
func (e *ProviderError) Unwrap() error { return e.err }

// CheckWebhook checks that the given channel's bot has its webhook pointed at the channel, and records what it finds on
// the channel. It never changes the webhook, as whoever changed it may have meant to - see ReconnectWebhook.
//
// Newly found and newly fixed problems are logged. One which is already recorded isn't logged again unless logAll is set.
func CheckWebhook(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, channel *models.Channel, logAll bool) (*models.ChannelWebhookState, error) {
	c, err := newClient(rt, channel, models.ChannelLogTypeWebhookCheck)
	if err != nil {
		return nil, err
	}

	var info struct {
		URL string `json:"url"`
	}
	valid, err := c.call(ctx, "getWebhookInfo", nil, &info)
	if err != nil {
		return nil, &ProviderError{"getting webhook info", err}
	}

	state := &models.ChannelWebhookState{Status: models.ChannelWebhookOK}

	if !valid {
		state.Status = models.ChannelWebhookInvalidToken
	} else if !isChannelURL(info.URL, channel) {
		state.Status = models.ChannelWebhookRepointed
		state.Host = hostOf(info.URL)

		if info.URL == "" {
			c.clog.Error(&svclogs.Error{Code: errorRepointed, Message: "Bot's webhook has been removed."})
		} else {
			c.clog.Error(&svclogs.Error{Code: errorRepointed, Message: fmt.Sprintf("Bot's webhook has been changed to %s.", state.Host)})
		}
	}

	return record(ctx, rt, oa, channel, c.clog, state, logAll, false)
}

// ReconnectWebhook points the webhook of the given channel's bot at the channel, whatever it points at now.
func ReconnectWebhook(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, channel *models.Channel) (*models.ChannelWebhookState, error) {
	c, err := newClient(rt, channel, models.ChannelLogTypeWebhookReconnect)
	if err != nil {
		return nil, err
	}

	valid, err := c.call(ctx, "setWebhook", url.Values{"url": {receiveURL(rt.Config, channel)}}, nil)
	if err != nil {
		c.clog.Error(&svclogs.Error{Code: errorReconnectFailed, Message: fmt.Sprintf("Unable to change webhook: %s", err)})

		if err := queueLog(rt, c.clog); err != nil {
			return nil, err
		}
		return nil, &ProviderError{"setting webhook", err}
	}

	state := &models.ChannelWebhookState{Status: models.ChannelWebhookOK}
	if !valid {
		state.Status = models.ChannelWebhookInvalidToken
	}

	return record(ctx, rt, oa, channel, c.clog, state, true, true)
}

// records the state of a channel's webhook on the channel, along with an incident for as long as there's a problem
func record(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, channel *models.Channel, clog *models.ChannelLog, state *models.ChannelWebhookState, logProblem, logOK bool) (*models.ChannelWebhookState, error) {
	// the calls may have used up our context but what they did or found still needs recording
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()

	prev, err := models.GetChannelWebhookState(ctx, rt.DB, channel.ID())
	if err != nil {
		return nil, err
	}
	if prev == nil {
		prev = &models.ChannelWebhookState{Status: models.ChannelWebhookOK}
	}

	isOK := state.Status == models.ChannelWebhookOK
	changed := state.Status != prev.Status

	if state.Status == models.ChannelWebhookInvalidToken {
		clog.Error(&svclogs.Error{Code: errorInvalidToken, Message: "Bot's token is no longer valid."})
	}

	if changed || (isOK && logOK) || (!isOK && logProblem) {
		if err := queueLog(rt, clog); err != nil {
			return nil, err
		}
	}

	if isOK {
		// nothing to record about a channel which was and still is fine
		if !changed {
			return state, nil
		}

		// done before the state is updated, so that if this fails, the next check still sees a change
		if err := models.EndChannelNotReceivingIncidents(ctx, rt.DB, channel.ID()); err != nil {
			return nil, err
		}
		if err := models.UpdateChannelWebhookState(ctx, rt.DB, channel.ID(), state); err != nil {
			return nil, err
		}
		return state, nil
	}

	now := dates.Now()
	state.Since = &now
	if prev.Since != nil {
		state.Since = prev.Since
	}

	if err := models.UpdateChannelWebhookState(ctx, rt.DB, channel.ID(), state); err != nil {
		return nil, err
	}

	_, notifications, err := models.IncidentChannelNotReceiving(ctx, rt.DB, oa, channel.ID())
	if err != nil {
		return nil, fmt.Errorf("error creating not receiving incident: %w", err)
	}

	// best effort as the notifications themselves have been saved
	if err := models.PublishNotifications(ctx, rt, oa, notifications); err != nil {
		slog.Error("error publishing incident notifications", "error", err, "channel_uuid", channel.UUID())
	}

	return state, nil
}

func queueLog(rt *runtime.Runtime, clog *models.ChannelLog) error {
	clog.End()

	if _, err := rt.Dynamo.Main.Queue(clog); err != nil {
		return fmt.Errorf("error queuing webhook channel log: %w", err)
	}
	return nil
}

// whether the given webhook URL is the given channel's - on any domain, as installations can have several and a channel
// connected on one that's since been changed can still be receiving its messages
func isChannelURL(rawURL string, channel *models.Channel) bool {
	return strings.HasSuffix(strings.TrimSuffix(rawURL, "/"), receivePath(channel))
}

func receivePath(channel *models.Channel) string {
	return fmt.Sprintf("/c/tg/%s/receive", channel.UUID())
}

// gets the URL on which courier receives messages for the given channel
func receiveURL(cfg *runtime.Config, channel *models.Channel) string {
	domain := channel.Config().GetString(models.ChannelConfigCallbackDomain, cfg.Domain)

	return "https://" + domain + receivePath(channel)
}

// only the host of somebody else's webhook is recorded as the rest of its URL can contain credentials
func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

type client struct {
	http  *http.Client
	token string
	clog  *models.ChannelLog
}

func newClient(rt *runtime.Runtime, channel *models.Channel, logType svclogs.Type) (*client, error) {
	token := channel.Config().GetString(configAuthToken, "")
	if token == "" {
		return nil, fmt.Errorf("missing %s in channel config", configAuthToken)
	}

	return &client{http: rt.HTTP.Services, token: token, clog: models.NewChannelLog(logType, channel, []string{token})}, nil
}

// makes a call to the bot API, returning false if the bot's token isn't valid
func (c *client) call(ctx context.Context, method string, params url.Values, result any) (bool, error) {
	httpMethod, body, headers := http.MethodGet, io.Reader(nil), map[string]string(nil)
	if params != nil {
		httpMethod, body = http.MethodPost, strings.NewReader(params.Encode())
		headers = map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	}

	req, err := httpx.NewRequest(ctx, httpMethod, fmt.Sprintf("%s/bot%s/%s", apiURL, c.token, method), body, headers)
	if err != nil {
		return false, err
	}

	trace, resp, err := utils.DoTraced(c.http, req)
	if trace != nil {
		c.clog.HTTP(trace)
	}
	if err != nil {
		return false, err
	}

	var envelope struct {
		OK        bool            `json:"ok"`
		ErrorCode int             `json:"error_code"`
		Result    json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(trace.ResponseBody, &envelope); err != nil {
		return false, fmt.Errorf("unexpected response with status %d", resp.StatusCode)
	}

	// a revoked token gets a 401 and one which was never valid a 404, and we check that it's the API itself saying so
	if !envelope.OK && (envelope.ErrorCode == http.StatusUnauthorized || envelope.ErrorCode == http.StatusNotFound) {
		return false, nil
	}
	if !envelope.OK || resp.StatusCode/100 != 2 {
		return false, fmt.Errorf("received error response with status %d", resp.StatusCode)
	}

	if result != nil {
		if err := json.Unmarshal(envelope.Result, result); err != nil {
			return false, fmt.Errorf("error unmarshaling result: %w", err)
		}
	}
	return true, nil
}
