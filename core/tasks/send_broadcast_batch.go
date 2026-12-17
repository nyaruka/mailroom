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
)

const TypeSendBroadcastBatch = "send_broadcast_batch"

func init() {
	RegisterType(TypeSendBroadcastBatch, func() Task { return &SendBroadcastBatch{} })
}

// SendBroadcastBatch is the task to send broadcast batches
type SendBroadcastBatch struct {
	BatchTask

	*models.BroadcastBatch
}

func (t *SendBroadcastBatch) Type() string {
	return TypeSendBroadcastBatch
}

// Timeout is the maximum amount of time the task can run for
func (t *SendBroadcastBatch) Timeout() time.Duration {
	return time.Minute * 60
}

func (t *SendBroadcastBatch) WithAssets() models.Refresh {
	return models.RefreshNone
}

func (t *SendBroadcastBatch) Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, taskID TaskID) error {
	var bcast *models.Broadcast
	var err error

	// if this batch belongs to a persisted broadcast, fetch it
	if t.BroadcastID != models.NilBroadcastID {
		bcast, err = models.GetBroadcastByID(ctx, rt.DB, t.BroadcastID)
		if err != nil {
			return fmt.Errorf("error loading flow start for batch: %w", err)
		}
	} else {
		bcast = t.Broadcast // otherwise use broadcast from the task
	}

	// if this broadcast was interrupted, we're done
	if bcast.Status == models.BroadcastStatusInterrupted {
		t.RecordComplete(ctx, rt, taskID)
		return nil
	}

	// if the workspace has been suspended since this broadcast was queued, fail it rather than create messages
	if oa.Org().IsSuspended() {
		t.RecordComplete(ctx, rt, taskID)
		return bcast.SetFailed(ctx, rt.DB)
	}

	var batchErr error

	// if we're the first batch of the set to start, mark the broadcast itself as started
	if t.RecordStarted(ctx, rt) {
		if err := bcast.SetStarted(ctx, rt.DB); err != nil {
			batchErr = fmt.Errorf("error marking broadcast as started: %w", err)
		}
	}

	// create this batch of messages
	if batchErr == nil {
		_, skipped, err := runner.BroadcastWithLock(ctx, rt, oa, bcast, t.BroadcastBatch, models.StartModeBackground, nil)
		if err != nil {
			batchErr = fmt.Errorf("error creating broadcast messages: %w", err)
		} else if len(skipped) > 0 {
			slog.Warn("failed to acquire locks for contacts", "contacts", skipped)
		}
	}

	// failed batches aren't retried so they still count towards the broadcast completing
	cctx, cancel := completionCtx(ctx)
	defer cancel()

	// a failed batch fails the whole broadcast, which stops the last batch to complete from marking it completed
	if batchErr != nil {
		if err := bcast.SetFailed(cctx, rt.DB); err != nil {
			batchErr = errors.Join(batchErr, fmt.Errorf("error marking broadcast as failed: %w", err))
		}
	}

	// mark broadcast as done if this was the last batch to complete
	if t.RecordComplete(cctx, rt, taskID) {
		if err := bcast.SetCompleted(cctx, rt.DB); err != nil {
			return errors.Join(batchErr, fmt.Errorf("error marking broadcast as complete: %w", err))
		}
	}

	return batchErr
}
