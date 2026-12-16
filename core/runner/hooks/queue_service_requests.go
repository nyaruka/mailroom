package hooks

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// QueueServiceRequests is our hook for queuing the service requests that sessions have been committed suspended at, to
// be made without the contact lock
var QueueServiceRequests runner.PostCommitHook = &queueServiceRequests{}

type queueServiceRequests struct{}

func (h *queueServiceRequests) Order() int { return 10 }

func (h *queueServiceRequests) Execute(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, scenes map[*runner.Scene][]any) error {
	// requests from bulk work like flow start batches and campaign fires go behind the org's requests from handling
	// its contacts' messages, so that a large start doesn't hold up its replies
	poppedFrom := tasks.PoppedFrom(ctx)
	bulk := poppedFrom == fmt.Sprint(rt.Queues.Throttled) || poppedFrom == fmt.Sprint(rt.Queues.Batch)

	for s, args := range scenes {
		pending := args[0].(*flows.PendingRequest)

		requestJSON, err := json.Marshal(pending.Request)
		if err != nil {
			return fmt.Errorf("error marshaling service request: %w", err)
		}

		task := &tasks.MakeServiceRequest{
			ContactID:   s.ContactID(),
			SessionUUID: s.SessionUUID(),
			RequestUUID: pending.UUID,
			Request:     requestJSON,
		}

		// a request which isn't queued is abandoned when the contact's queue is next drained
		if err := tasks.Queue(ctx, rt, rt.Queues.Requests, oa.OrgID(), task, !bulk); err != nil {
			return fmt.Errorf("error queuing service request: %w", err)
		}
	}

	return nil
}
