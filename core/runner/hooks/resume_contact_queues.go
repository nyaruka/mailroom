package hooks

import (
	"context"
	"fmt"

	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// ResumeContactQueues is our hook for draining the queues of contacts whose interrupted sessions were suspended at
// service requests. Their queues may have been parked, waiting for responses that will now be dropped as stale, so
// they're drained now rather than when those responses arrive.
var ResumeContactQueues runner.PostCommitHook = &resumeContactQueues{}

type resumeContactQueues struct{}

func (h *resumeContactQueues) Order() int { return 10 }

func (h *resumeContactQueues) Execute(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, scenes map[*runner.Scene][]any) error {
	for s, args := range scenes {
		if args[0].(*ContactInterruption).WasSuspended {
			task := &tasks.ProcessContactQueue{ContactID: s.ContactID()}

			if err := tasks.Queue(ctx, rt, rt.Queues.Realtime, oa.OrgID(), task, false); err != nil {
				return fmt.Errorf("error queuing drain of contact queue: %w", err)
			}
		}
	}

	return nil
}
