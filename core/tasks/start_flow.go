package tasks

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/i18n"
	"github.com/nyaruka/goflow/contactql"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/search"
	"github.com/nyaruka/mailroom/v26/runtime"
)

const (
	TypeStartFlow = "start_flow"

	FlowStartBatchSize = 25
)

func init() {
	RegisterType(TypeStartFlow, func() Task { return &StartFlow{} })
}

// StartFlow is the start flow task
type StartFlow struct {
	*models.FlowStart
}

func (t *StartFlow) Type() string {
	return TypeStartFlow
}

// Timeout is the maximum amount of time the task can run for
func (t *StartFlow) Timeout() time.Duration {
	return time.Minute * 60
}

// limits on how many contacts a start_session action can start, otherwise every contact passing through the action could
// start a whole group or query match - the overall limit is high enough for actions that name several recipients, such
// as staff to alert, whereas a query is meant to find a single contact
const (
	flowActionStartLimit      = 100
	flowActionQueryStartLimit = 1
)

func (t *StartFlow) WithAssets() models.Refresh {
	return models.RefreshNone
}

func (t *StartFlow) Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, taskID TaskID) error {
	if oa.Org().IsSuspended() {
		err := t.FlowStart.SetFailed(ctx, rt.DB)
		publishStartProgress(ctx, rt, oa, t.FlowStart, 0)
		return err
	}

	if err := createFlowStartBatches(ctx, rt, oa, t.FlowStart); err != nil {
		t.FlowStart.SetFailed(ctx, rt.DB)
		publishStartProgress(ctx, rt, oa, t.FlowStart, 0)

		// if error is user created query error.. don't treat it as a task error
		isQueryError, _ := contactql.IsQueryError(err)
		if !isQueryError {
			return err
		}
	}

	return nil
}

// creates batches of flow starts for all the unique contacts
func createFlowStartBatches(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, start *models.FlowStart) error {
	flow, err := oa.FlowByID(start.FlowID)
	if err != nil {
		return fmt.Errorf("error loading flow: %w", err)
	}

	var contactIDs []models.ContactID

	if start.CreateContact {
		// if we are meant to create a new contact, do so
		mc, _, err := models.CreateContact(ctx, rt.DB, oa, models.NilUserID, models.ContactSourceOther, "", i18n.NilLanguage, models.ContactStatusActive, nil)
		if err != nil {
			return fmt.Errorf("error creating new contact: %w", err)
		}
		contactIDs = []models.ContactID{mc.ID()}
	} else {
		// otherwise resolve recipients across contacts, groups, urns etc

		limit := -1
		if start.StartType == models.StartTypeFlowAction {
			if start.Query != "" {
				limit = flowActionQueryStartLimit
			} else {
				limit = flowActionStartLimit
			}
		}

		// created contacts don't need explicit indexing here because starting them in a flow will index them, and
		// contacts with open tickets are only excluded if the flow would interrupt them
		contactIDs, _, err = search.ResolveRecipients(ctx, rt, oa, start.CreatedByID, flow, &search.Recipients{
			ContactIDs:         start.ContactIDs,
			GroupIDs:           start.GroupIDs,
			URNs:               start.URNs,
			Query:              string(start.Query),
			Exclusions:         start.Exclusions,
			ExcludeGroupIDs:    start.ExcludeGroupIDs,
			ExcludeOpenTickets: flow.FlowType().Interrupts(),
		}, limit)
		if err != nil {
			return fmt.Errorf("error resolving start recipients: %w", err)
		}
	}

	// mark our start as queued
	if err := start.SetQueued(ctx, rt.DB, len(contactIDs)); err != nil {
		return fmt.Errorf("error marking start as queued: %w", err)
	}

	// if there are no contacts to start, mark our start as complete, we are done
	if len(contactIDs) == 0 {
		if err := start.SetCompleted(ctx, rt.DB); err != nil {
			return fmt.Errorf("error marking start as complete: %w", err)
		}
	}

	// watchers now know how many contacts this start will reach
	publishStartProgress(ctx, rt, oa, start, len(contactIDs))

	if len(contactIDs) == 0 {
		return nil
	}

	// batches will be processed in the throttled queue unless we're a single contact
	q := rt.Queues.Throttled
	if len(contactIDs) == 1 {
		q = rt.Queues.Realtime
	}

	// split the contact ids into batches to become batch tasks
	idBatches := slices.Collect(slices.Chunk(contactIDs, FlowStartBatchSize))

	RecordQueued(ctx, rt, start.UUID, &BatchInfo{
		Type:     TypeStartFlowBatch,
		OrgID:    start.OrgID,
		Label:    flow.Name(),
		Total:    len(idBatches),
		QueuedOn: dates.Now(),
	})

	for i, idBatch := range idBatches {
		batchTask := &StartFlowBatch{
			BatchTask:      BatchTask{BatchOwnerUUID: start.UUID, TotalBatches: len(idBatches)},
			FlowStartBatch: start.CreateBatch(idBatch, len(contactIDs)),
		}

		if err := Queue(ctx, rt, q, start.OrgID, batchTask, false); err != nil {
			if i == 0 {
				return fmt.Errorf("error queuing flow start batch: %w", err)
			}
			// if we've already queued other batches.. we don't want to error and have the task be retried
			slog.Error("error queuing flow start batch", "error", err)
		}
	}

	return nil
}
