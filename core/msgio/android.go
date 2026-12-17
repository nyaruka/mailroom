package msgio

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/services/fcm"
)

// SyncAndroidChannel tries to trigger sync of the given Android channel via FCM
func SyncAndroidChannel(ctx context.Context, rt *runtime.Runtime, channel *models.Channel) error {
	if rt.FCM == nil {
		return errors.New("instance has no FCM configuration")
	}

	if !channel.IsAndroid() {
		return fmt.Errorf("can't sync non-android channel %d", channel.ID())
	}

	// no FCM ID for this channel, noop, we can't trigger a sync
	fcmID := channel.Config().GetString(models.ChannelConfigFCMID, "")
	if fcmID == "" {
		return nil
	}

	sync := &fcm.Message{
		Token:   fcmID,
		Android: &fcm.AndroidConfig{Priority: "high", CollapseKey: "sync"},
		Data:    map[string]string{"msg": "sync"},
	}

	start := time.Now()

	if err := rt.FCM.Send(ctx, sync); err != nil {
		// a dead token will never work again, so stop nudging it until the relayer reports a new one
		if errors.Is(err, fcm.ErrUnregistered) {
			if cerr := models.ClearAndroidChannelFCMID(ctx, rt.DB, channel.ID(), fcmID); cerr != nil {
				return errors.Join(fmt.Errorf("error syncing channel: %w", err), cerr)
			}
		}

		return fmt.Errorf("error syncing channel: %w", err)
	}

	slog.Debug("android sync complete", "elapsed", time.Since(start), "channel_uuid", channel.UUID())
	return nil
}
