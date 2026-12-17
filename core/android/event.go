package android

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/null/v3"
)

// CreateEvent creates a channel event reported by an Android relayer, queueing it for handling if it needs it. Returns
// nil if the relayer has already reported it, which it does when an earlier sync wasn't acked.
func CreateEvent(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, channelID models.ChannelID, phone string, eventType models.ChannelEventType, extra null.Map[any], occurredOn time.Time) (*models.ChannelEvent, error) {
	cu, err := resolveContact(ctx, rt, oa, channelID, phone)
	if err != nil {
		return nil, fmt.Errorf("error resolving contact: %w", err)
	}

	isDuplicate, err := checkDuplicateEvent(ctx, rt, channelID, eventType, cu.contactID, occurredOn)
	if err != nil {
		return nil, err
	}
	if isDuplicate {
		return nil, nil
	}

	// only missed call events from Android relayers need handling, rest are just historical records
	needsHandling := eventType == models.EventTypeMissedCall

	status := models.EventStatusHandled
	if needsHandling {
		status = models.EventStatusPending
	}

	e := models.NewChannelEvent(oa.OrgID(), eventType, channelID, cu.contactID, cu.urnID, status, extra, occurredOn)
	if err := e.Insert(ctx, rt.DB); err != nil {
		return nil, fmt.Errorf("error inserting event: %w", err)
	}

	if needsHandling {
		err = tasks.QueueContact(ctx, rt, oa.OrgID(), e.ContactID, &ctasks.EventReceived{
			EventUUID: e.UUID,
			EventType: e.EventType,
			ChannelID: e.ChannelID,
			URNID:     e.URNID,
			Extra:     e.Extra,
		})
		if err != nil {
			// the relayer will resend this event, and it would be taken as a duplicate and never handled if we left it
			err = fmt.Errorf("error queueing handle task: %w", err)
			return nil, errors.Join(err, deleteUnqueued(ctx, rt, "channels_channelevent", int64(e.ID)))
		}
	}

	return e, nil
}

func checkDuplicateEvent(ctx context.Context, rt *runtime.Runtime, channelID models.ChannelID, eventType models.ChannelEventType, contactID models.ContactID, occurredOn time.Time) (bool, error) {
	var exists bool
	err := rt.DB.GetContext(ctx, &exists,
		`SELECT EXISTS(SELECT 1 FROM channels_channelevent WHERE contact_id = $1 AND channel_id = $2 AND event_type = $3 AND occurred_on = $4)`,
		contactID, channelID, eventType, occurredOn,
	)
	if err != nil {
		return false, fmt.Errorf("error checking for duplicate event: %w", err)
	}
	return exists, nil
}
