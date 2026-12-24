package crons

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	valkey "github.com/gomodule/redigo/redis"
	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/runtime"
)

func init() {
	Register("check_telegram_webhooks", &CheckTelegramWebhooksCron{})
}

// CheckTelegramWebhooksCron finds Telegram channels which have stopped receiving messages, and queues checks that their
// bots are still connected to them. A bot only has one webhook, so connecting it to something else silently
// disconnects it from its channel.
type CheckTelegramWebhooksCron struct{}

func (c *CheckTelegramWebhooksCron) Next(last time.Time) time.Time {
	return last.Truncate(time.Hour).Add(time.Hour)
}

func (c *CheckTelegramWebhooksCron) Run(ctx context.Context, rt *runtime.Runtime) (map[string]any, error) {
	now := dates.Now().UTC()

	channels, err := models.GetReceivingChannels(ctx, rt.DB, models.ChannelTypeTelegram, now)
	if err != nil {
		return nil, err
	}

	prev, first, err := c.recordReceived(ctx, rt, now, channels)
	if err != nil {
		return nil, fmt.Errorf("error recording received counts: %w", err)
	}
	if !first {
		return nil, nil // crons can run on every instance but this hour's checks have already been queued
	}

	numQueued := 0

	for _, ch := range channels {
		// what was recorded an hour ago was that day's count, which at midnight is now yesterday's
		received := ch.Today
		if now.Hour() == 0 {
			received += ch.Yesterday
		}

		prevReceived, hasPrev := prev[fmt.Sprint(ch.ID)]
		quiet := hasPrev && prevReceived == received
		inUse := ch.Today+ch.Yesterday > 0

		// each channel has an hour of the day when it's checked regardless
		daily := int(ch.ID)%24 == now.Hour()

		// channels which rarely receive anything are only checked daily, but ones with a known problem are always
		// checked so that we notice when it's fixed
		if daily || ch.HasProblem || (quiet && inUse) {
			task := &tasks.CheckTelegramWebhook{ChannelID: ch.ID, LogAll: daily}

			// this hour isn't run again so carry on with the other channels
			if err := tasks.Queue(ctx, rt, rt.Queues.Batch, ch.OrgID, task, false); err != nil {
				slog.Error("error queuing webhook check", "error", err, "channel_id", ch.ID)
				continue
			}
			numQueued++
		}
	}

	return map[string]any{"queued": numQueued}, nil
}

// records how many messages each channel has received today as of this hour, returning the counts as of the previous hour, and
// whether this is the first time this has been called this hour
func (c *CheckTelegramWebhooksCron) recordReceived(ctx context.Context, rt *runtime.Runtime, now time.Time, channels []*models.ReceivingChannel) (map[string]int64, bool, error) {
	if len(channels) == 0 {
		return nil, false, nil
	}

	key := func(t time.Time) string { return "telegram_webhooks:received:" + t.Format("2006-01-02T15") }

	vc := rt.VK.Get()
	defer vc.Close()

	exists, err := valkey.Bool(valkey.DoContext(vc, ctx, "EXISTS", key(now)))
	if err != nil || exists {
		return nil, false, err
	}

	counts := make(map[models.ChannelID]int64, len(channels))
	for _, ch := range channels {
		counts[ch.ID] = ch.Today
	}

	vc.Send("MULTI")
	vc.Send("HSET", valkey.Args{}.Add(key(now)).AddFlat(counts)...)
	vc.Send("EXPIRE", key(now), 3*60*60)
	if _, err := valkey.DoContext(vc, ctx, "EXEC"); err != nil {
		return nil, false, err
	}

	prev, err := valkey.Int64Map(valkey.DoContext(vc, ctx, "HGETALL", key(now.Add(-time.Hour))))
	return prev, true, err
}
