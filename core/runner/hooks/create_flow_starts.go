package hooks

import (
	"context"
	"fmt"

	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// CreateFlowStarts is our hook to fire our scene starts. It's post-commit so starts are only queued for sprints that
// actually committed, and only once when a failed bulk commit is retried per scene.
var CreateFlowStarts runner.PostCommitHook = &createFlowStarts{}

type createFlowStarts struct{}

func (h *createFlowStarts) Order() int { return 10 }

func (h *createFlowStarts) Execute(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, scenes map[*runner.Scene][]any) error {
	for _, args := range scenes {
		for _, e := range args {
			event := e.(*events.SessionTriggered)

			// look up our flow
			f, err := oa.FlowByUUID(event.Flow.UUID)
			if err != nil {
				return fmt.Errorf("unable to load flow with UUID: %s: %w", event.Flow.UUID, err)
			}
			flow := f.(*models.Flow)

			// load our groups by uuid
			groupIDs := make([]models.GroupID, 0, len(event.Groups))
			for i := range event.Groups {
				group := oa.GroupByUUID(event.Groups[i].UUID)
				if group != nil {
					groupIDs = append(groupIDs, group.ID())
				}
			}

			// load our contacts by uuid
			contactIDs, err := models.GetContactIDsFromReferences(ctx, rt.DB, oa.OrgID(), event.Contacts)
			if err != nil {
				return fmt.Errorf("error loading contacts by reference: %w", err)
			}

			historyJSON, err := jsonx.Marshal(event.History)
			if err != nil {
				return fmt.Errorf("error marshaling session history: %w", err)
			}

			// create our start
			start := models.NewFlowStart(oa.OrgID(), models.StartTypeFlowAction, flow.ID()).
				WithGroupIDs(groupIDs).
				WithContactIDs(contactIDs).
				WithURNs(event.URNs).
				WithQuery(event.ContactQuery).
				WithExcludeInAFlow(event.Exclusions.InAFlow).
				WithCreateContact(event.CreateContact).
				WithParentSummary(event.RunSummary).
				WithSessionHistory(historyJSON)

			// and a task to process it
			task := &tasks.StartFlow{FlowStart: start}
			if err := tasks.Queue(ctx, rt, rt.Queues.Batch, oa.OrgID(), task, false); err != nil {
				return fmt.Errorf("error queuing flow start: %w", err)
			}
		}
	}

	return nil
}
