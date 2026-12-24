// Package telegram checks that Telegram bots still deliver their messages to the channels they're connected to.
package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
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

	errorRepointed    = "webhook_repointed"
	errorRepairFailed = "webhook_repair_failed"
	errorInvalidToken = "webhook_invalid_token"
)

// matches the path of any channel's webhook, on this or another installation
var channelPathRegex = regexp.MustCompile(`/c/tg/([0-9a-f\-]{36})/receive/?$`)

// CheckError is returned when Telegram couldn't tell us about a webhook
type CheckError struct {
	err error
}

func (e *CheckError) Error() string { return fmt.Sprintf("error getting webhook info: %s", e.err) }
func (e *CheckError) Unwrap() error { return e.err }

// CheckWebhook checks that the given channel's bot has its webhook pointed at the channel, and tries to point it back
// if not - to use a bot for something else, its channel has to be removed. Problems are recorded on the channel and its logs. Not being able to get an answer from Telegram isn't
// evidence of a problem, so is returned as an error and changes nothing. If logAll isn't set then a problem which is
// already recorded, and which there's no attempt to repair, isn't logged again. Returns the state of the webhook now, and
// whether it had to be pointed back at the channel.
func CheckWebhook(ctx context.Context, rt *runtime.Runtime, channel *models.Channel, logAll bool) (*models.ChannelWebhookState, bool, error) {
	token := channel.Config().GetString(configAuthToken, "")
	if token == "" {
		return nil, false, fmt.Errorf("missing %s in channel config", configAuthToken)
	}

	prev, err := models.GetChannelWebhookState(ctx, rt.DB, channel.ID())
	if err != nil {
		return nil, false, err
	}

	clog := models.NewChannelLog(models.ChannelLogTypeWebhookCheck, channel, []string{token})
	c := &client{http: rt.HTTP.Services, token: token, clog: clog}
	now := dates.Now()

	state := &models.ChannelWebhookState{Status: models.ChannelWebhookOK}
	attemptedRepair := false

	var info struct {
		URL string `json:"url"`
	}
	valid, err := c.call(ctx, "getWebhookInfo", nil, &info)
	if err != nil {
		return nil, false, &CheckError{err}
	}

	if !valid {
		state.Status = models.ChannelWebhookInvalidToken
	} else if connectedTo := channelPathRegex.FindStringSubmatch(info.URL); connectedTo == nil || connectedTo[1] != string(channel.UUID()) {
		state.Status = models.ChannelWebhookRepointed
		state.Host = hostOf(info.URL)

		if info.URL == "" {
			clog.Error(&svclogs.Error{Code: errorRepointed, Message: "Bot's webhook has been removed."})
		} else {
			clog.Error(&svclogs.Error{Code: errorRepointed, Message: fmt.Sprintf("Bot's webhook has been changed to %s.", state.Host)})
		}

		if connectedTo != nil {
			// the bot has been connected to another channel, which would take it back from us in the same way
			clog.Error(&svclogs.Error{Code: errorRepairFailed, Message: "Not changing webhook back because bot is connected to another channel."})
		} else {
			attemptedRepair = true

			valid, err := c.call(ctx, "setWebhook", url.Values{"url": {receiveURL(rt.Config, channel)}}, nil)
			if err != nil {
				clog.Error(&svclogs.Error{Code: errorRepairFailed, Message: fmt.Sprintf("Unable to change webhook back: %s", err)})
			} else if !valid {
				state.Status = models.ChannelWebhookInvalidToken
				state.Host = ""
			} else {
				state.Status = models.ChannelWebhookOK
				state.Host = ""
			}
		}
	}

	if state.Status == models.ChannelWebhookInvalidToken {
		clog.Error(&svclogs.Error{Code: errorInvalidToken, Message: "Bot's token is no longer valid."})
	}

	prevStatus := models.ChannelWebhookOK
	if prev != nil {
		prevStatus = prev.Status
	}
	changed := state.Status != prevStatus

	if state.Status != models.ChannelWebhookOK {
		state.Since = &now
		if !changed && prev.Since != nil {
			state.Since = prev.Since
		}
	}

	if attemptedRepair || changed || (state.Status != models.ChannelWebhookOK && logAll) {
		clog.End()

		if _, err := rt.Dynamo.Main.Queue(clog); err != nil {
			return nil, false, fmt.Errorf("error queuing webhook check channel log: %w", err)
		}
	}

	// nothing new to record about a channel which was and still is fine
	if !attemptedRepair && !changed && state.Status == models.ChannelWebhookOK {
		return state, false, nil
	}

	// the calls may have used up our context but we still want to record a repair
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()

	if err := models.UpdateChannelWebhookState(recordCtx, rt.DB, channel.ID(), state); err != nil {
		return nil, false, err
	}

	return state, attemptedRepair && state.Status == models.ChannelWebhookOK, nil
}

// gets the URL on which courier receives messages for the given channel
func receiveURL(cfg *runtime.Config, channel *models.Channel) string {
	domain := channel.Config().GetString(models.ChannelConfigCallbackDomain, cfg.Domain)

	return fmt.Sprintf("https://%s/c/tg/%s/receive", domain, channel.UUID())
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
