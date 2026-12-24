package tasks

import (
	"context"
	"log/slog"
	"time"

	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/telegram"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// TypeCheckTelegramWebhook is the type of the task to check a Telegram channel's webhook
const TypeCheckTelegramWebhook = "check_telegram_webhook"

func init() {
	RegisterType(TypeCheckTelegramWebhook, func() Task { return &CheckTelegramWebhook{} })
}

// CheckTelegramWebhook is our task to check, and if necessary repair, a Telegram channel's webhook
type CheckTelegramWebhook struct {
	ChannelID models.ChannelID `json:"channel_id"`
	LogAll    bool             `json:"log_all"`
}

func (t *CheckTelegramWebhook) Type() string {
	return TypeCheckTelegramWebhook
}

func (*CheckTelegramWebhook) Timeout() time.Duration {
	return time.Minute
}

func (t *CheckTelegramWebhook) WithAssets() models.Refresh {
	return models.RefreshNone
}

// Perform implements tasks.Task
func (t *CheckTelegramWebhook) Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, taskID TaskID) error {
	channel := oa.ChannelByID(t.ChannelID)

	// channel has since been deleted or disabled
	if channel == nil || channel.Type() != models.ChannelTypeTelegram {
		return nil
	}

	// a check that can't be completed, e.g. because Telegram is unavailable, will be made again by the cron
	if _, _, err := telegram.CheckWebhook(ctx, rt, channel, t.LogAll); err != nil {
		slog.Warn("unable to check telegram webhook", "error", err, "channel_uuid", channel.UUID())
	}
	return nil
}
