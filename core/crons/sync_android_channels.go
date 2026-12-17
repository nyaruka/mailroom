package crons

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/msgio"
	"github.com/nyaruka/mailroom/v26/runtime"
)

func init() {
	Register("sync_android_channels", &SyncAndroidChannelsCron{})
}

type SyncAndroidChannelsCron struct{}

func (s *SyncAndroidChannelsCron) Next(last time.Time) time.Time {
	return Next(last, time.Minute*10)

}

func (s *SyncAndroidChannelsCron) Run(ctx context.Context, rt *runtime.Runtime) (map[string]any, error) {
	oldSeenAndroidChannels, err := models.GetAndroidChannelsToSync(ctx, rt.DB)
	if err != nil {
		return nil, fmt.Errorf("error loading old seen android channels: %w", err)
	}

	syncedCount, unregisteredCount, erroredCount := 0, 0, 0

	for _, channel := range oldSeenAndroidChannels {
		err := msgio.SyncAndroidChannel(ctx, rt, &channel)
		if errors.Is(err, msgio.ErrFCMIDCleared) {
			slog.Info("android channel has unregistered FCM id", "channel_uuid", channel.UUID())
			unregisteredCount++
		} else if err != nil {
			slog.Error("error syncing messages", "error", err, "channel_uuid", channel.UUID())
			erroredCount++
		} else {
			syncedCount++
		}
	}

	return map[string]any{"synced": syncedCount, "unregistered": unregisteredCount, "errored": erroredCount}, nil

}
