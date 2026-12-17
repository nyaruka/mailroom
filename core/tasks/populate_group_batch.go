package tasks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/vkutil/locks"
)

// TypePopulateGroupBatch is the type of the populate group batch task
const TypePopulateGroupBatch = "populate_group_batch"

func init() {
	RegisterType(TypePopulateGroupBatch, func() Task { return &PopulateGroupBatch{} })
}

// PopulateGroupBatch is our task to re-evaluate group membership for a batch of contacts
type PopulateGroupBatch struct {
	BatchTask

	GroupID    models.GroupID     `json:"group_id"`
	ContactIDs []models.ContactID `json:"contact_ids"`
	LockValue  string             `json:"lock_value"`
}

func (t *PopulateGroupBatch) Type() string {
	return TypePopulateGroupBatch
}

// Timeout is the maximum amount of time the task can run for
func (t *PopulateGroupBatch) Timeout() time.Duration {
	return time.Minute
}

func (t *PopulateGroupBatch) WithAssets() models.Refresh {
	return models.RefreshGroups
}

// Perform re-evaluates group membership for a batch of contacts
func (t *PopulateGroupBatch) Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, taskID TaskID) error {
	var batchErr error
	skipped, err := runner.ReevaluateGroupsWithLock(ctx, rt, oa, t.ContactIDs)
	if err != nil {
		batchErr = fmt.Errorf("error populating group membership: %w", err)
	} else if len(skipped) > 0 {
		slog.Warn("failed to acquire locks for contacts during group population", "group_id", t.GroupID, "skipped", len(skipped))
	}

	// failed batches aren't retried so they still count towards the population completing, else the group would be
	// left evaluating and locked
	cctx, cancel := completionCtx(ctx)
	defer cancel()

	// mark this batch as complete and check if the overall population is now finished
	if t.RecordComplete(cctx, rt, taskID) {
		if err := models.UpdateGroupStatus(cctx, rt.DB, t.GroupID, models.GroupStatusReady); err != nil {
			return errors.Join(batchErr, fmt.Errorf("error updating query group status: %w", err))
		}

		// release the distributed lock now that all batches are complete
		locker := locks.NewLocker(fmt.Sprintf(populateGroupLockKey, t.GroupID), time.Minute)
		if err := locker.Release(cctx, rt.VK, t.LockValue); err != nil {
			return errors.Join(batchErr, fmt.Errorf("error releasing populate group lock: %w", err))
		}

		slog.Info("completed populating query group", "group_id", t.GroupID)
	}

	return batchErr
}
