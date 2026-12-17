package hooks

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// QueueServiceRequests is our hook for queuing the service requests that sessions have been committed suspended at, to
// be made without the contact lock
var QueueServiceRequests runner.PostCommitHook = &queueServiceRequests{}

type queueServiceRequests struct{}

// runs before other post commit hooks, so that another's error can't stop requests being queued
func (h *queueServiceRequests) Order() int { return 1 }

// Execute queues each scene's request, logging rather than returning errors, so that one request failing to be queued
// doesn't stop the rest. A request which isn't queued is abandoned when its contact's queue is next drained.
func (h *queueServiceRequests) Execute(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, scenes map[*runner.Scene][]any) error {
	// requests from bulk work, like flow start batches and campaign fires, go behind the org's requests from handling
	// its contacts' events, so that a large start doesn't hold up its replies
	bulk := runner.IsBulk(ctx)

	for s, args := range scenes {
		pending := args[0].(*flows.PendingRequest)
		log := slog.With("contact", s.ContactID(), "session_uuid", s.SessionUUID(), "request_uuid", pending.UUID)

		requestJSON, err := json.Marshal(pending.Request)
		if err != nil {
			log.Error("error marshaling service request", "error", err)
			continue
		}

		task := &tasks.MakeServiceRequest{
			ContactID:   s.ContactID(),
			SessionUUID: s.SessionUUID(),
			RequestUUID: pending.UUID,
			Request:     requestJSON,
			Sprint:      ctasks.NewSprint(ctx, s),
		}

		queue := func() error { return tasks.Queue(ctx, rt, rt.Queues.Requests, oa.OrgID(), task, !bulk) }
		if err := tasks.WithRetries(3, time.Second, queue); err != nil {
			log.Error("error queuing service request", "error", err)
		}
	}

	// bulk work is paused as soon as it has queued too many requests, rather than when the throttle cron next runs, by
	// which time it could have queued thousands more
	if bulk {
		if err := pauseIfOverRequests(ctx, rt, oa.OrgID()); err != nil {
			slog.Error("error checking queued service requests", "org", oa.OrgID(), "error", err)
		}
	}

	return nil
}

func pauseIfOverRequests(ctx context.Context, rt *runtime.Runtime, orgID models.OrgID) error {
	vc := rt.VK.Get()
	defer vc.Close()

	size, err := rt.Queues.Requests.OwnerSize(ctx, vc, int(orgID))
	if err != nil {
		return err
	}
	if size >= tasks.MaxQueuedRequests {
		return rt.Queues.Throttled.Pause(ctx, vc, int(orgID))
	}
	return nil
}
