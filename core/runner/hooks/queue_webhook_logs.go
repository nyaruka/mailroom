package hooks

import (
	"context"
	"log/slog"

	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// QueueWebhookLogs is our hook for writing webhook logs to DynamoDB. It's post-commit so we don't write logs for
// calls whose scenes never got committed, and failure to log doesn't fail the scenes.
var QueueWebhookLogs runner.PostCommitHook = &queueWebhookLogs{}

type queueWebhookLogs struct{}

func (h *queueWebhookLogs) Order() int { return 10 }

func (h *queueWebhookLogs) Execute(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, scenes map[*runner.Scene][]any) error {
	for _, args := range scenes {
		for _, a := range args {
			l := a.(*models.WebhookLog)
			if _, err := rt.Dynamo.Main.Queue(l); err != nil {
				slog.Error("error queuing webhook log", "org_id", oa.OrgID(), "log", l.UUID, "error", err)
			}
		}
	}

	return nil
}
