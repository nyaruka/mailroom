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
	handler := web.WriteDeadline(checkWebhookWriteTimeout, web.JSONPayload(handleCheckWebhook))

	web.InternalRoute(http.MethodPost, "/channel/check_webhook", handler)
}

const (
	checkWebhookWriteTimeout = 40 * time.Second

	// leaves room under the write timeout to record the outcome
	checkWebhookTimeout = 20 * time.Second
)

// Checks that a channel's provider is still sending its messages to us, and tries to fix it if not.
//
//	{
//	  "org_id": 1,
//	  "channel_id": 235
//	}
type checkWebhookRequest struct {
	OrgID     models.OrgID     `json:"org_id"     validate:"required"`
	ChannelID models.ChannelID `json:"channel_id" validate:"required"`
}

// The status is ok, repointed or invalid_token, and if repointed, the host is where messages are now going.
//
//	{
//	  "status": "ok",
//	  "host": "",
//	  "repaired": true
//	}
type checkWebhookResponse struct {
	Status   models.ChannelWebhookStatus `json:"status"`
	Host     string                      `json:"host"`
	Repaired bool                        `json:"repaired"`
}

func handleCheckWebhook(ctx context.Context, rt *runtime.Runtime, r *checkWebhookRequest) (any, int, error) {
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

	ctx, cancel := context.WithTimeout(ctx, checkWebhookTimeout)
	defer cancel()

	state, repaired, err := telegram.CheckWebhook(ctx, rt, channel, true)
	if err != nil {
		var checkErr *telegram.CheckError
		if errors.As(err, &checkErr) {
			return err, http.StatusUnprocessableEntity, nil
		}
		return nil, 0, fmt.Errorf("error checking webhook: %w", err)
	}

	return &checkWebhookResponse{Status: state.Status, Host: state.Host, Repaired: repaired}, http.StatusOK, nil
}
