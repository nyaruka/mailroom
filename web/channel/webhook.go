package channel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/telegram"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/web"
)

func init() {
	web.InternalRoute(http.MethodPost, "/channel/check_webhook", web.WriteDeadline(webhookWriteTimeout, web.JSONPayload(handleCheckWebhook)))
	web.InternalRoute(http.MethodPost, "/channel/reconnect_webhook", web.WriteDeadline(webhookWriteTimeout, web.JSONPayload(handleReconnectWebhook)))
}

const (
	webhookWriteTimeout = 30 * time.Second

	// leaves room under the write timeout to record the outcome
	webhookTimeout = 10 * time.Second
)

//	{
//	  "org_id": 1,
//	  "channel_id": 235
//	}
type webhookRequest struct {
	OrgID     models.OrgID     `json:"org_id"     validate:"required"`
	ChannelID models.ChannelID `json:"channel_id" validate:"required"`
}

// The status is ok, repointed or invalid_token, and if repointed, the host is where messages are now going.
//
//	{
//	  "status": "repointed",
//	  "host": "push.example.org"
//	}
type webhookResponse struct {
	Status models.ChannelWebhookStatus `json:"status"`
	Host   string                      `json:"host"`
}

// Checks whether a channel's provider is still sending its messages to us, without changing anything if it isn't.
func handleCheckWebhook(ctx context.Context, rt *runtime.Runtime, r *webhookRequest) (any, int, error) {
	return handleWebhook(ctx, rt, r, func(ctx context.Context, oa *models.OrgAssets, channel *models.Channel) (*models.ChannelWebhookState, error) {
		return telegram.CheckWebhook(ctx, rt, oa, channel, true)
	})
}

// Makes a channel's provider send its messages to us, wherever it's sending them now.
func handleReconnectWebhook(ctx context.Context, rt *runtime.Runtime, r *webhookRequest) (any, int, error) {
	return handleWebhook(ctx, rt, r, func(ctx context.Context, oa *models.OrgAssets, channel *models.Channel) (*models.ChannelWebhookState, error) {
		return telegram.ReconnectWebhook(ctx, rt, oa, channel)
	})
}

func handleWebhook(ctx context.Context, rt *runtime.Runtime, r *webhookRequest, action func(context.Context, *models.OrgAssets, *models.Channel) (*models.ChannelWebhookState, error)) (any, int, error) {
	oa, err := models.GetOrgAssets(ctx, rt, r.OrgID)
	if err != nil {
		return nil, 0, fmt.Errorf("error loading org assets: %w", err)
	}

	channel := oa.ChannelByID(r.ChannelID)
	if channel == nil {
		return errors.New("no such channel"), http.StatusBadRequest, nil
	}
	if channel.Type() != models.ChannelTypeTelegram {
		return errors.New("channel type doesn't support webhook checks"), http.StatusBadRequest, nil
	}

	ctx, cancel := context.WithTimeout(ctx, webhookTimeout)
	defer cancel()

	state, err := action(ctx, oa, channel)
	if err != nil {
		var providerErr *telegram.ProviderError
		if errors.As(err, &providerErr) {
			return err, http.StatusUnprocessableEntity, nil
		}
		return nil, 0, err
	}

	return &webhookResponse{Status: state.Status, Host: state.Host}, http.StatusOK, nil
}
