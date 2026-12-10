package tasks

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/nyaruka/gocommon/dbutil"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/queues"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner/clocks"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// TypePerformContactTask is the task type for flagging that a contact has queued tasks
const TypePerformContactTask = "handle_contact_event"

func init() {
	RegisterType(TypePerformContactTask, func() Task { return &ProcessContactQueue{} })
}

// ProcessContactQueue is the task to flag that a contact has tasks
type ProcessContactQueue struct {
	ContactID models.ContactID `json:"contact_id"`
}

func (t *ProcessContactQueue) Type() string {
	return TypePerformContactTask
}

// Timeout is the maximum amount of time the task can run for
func (t *ProcessContactQueue) Timeout() time.Duration {
	return time.Minute * 5
}

func (t *ProcessContactQueue) WithAssets() models.Refresh {
	return models.RefreshNone
}

// Perform is called when an event comes in for a contact. To make sure we don't get into a situation of being off by one,
// this task ingests and handles all the events for a contact, one by one.
func (t *ProcessContactQueue) Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, taskID TaskID) error {
	// try to get the lock for this contact, waiting up to 10 seconds
	locks, _, err := clocks.TryToLock(ctx, rt, oa, []models.ContactID{t.ContactID}, time.Second*10)
	if err != nil {
		return fmt.Errorf("error acquiring lock for contact %d: %w", t.ContactID, err)
	}

	// we didn't get the lock.. requeue for later
	if len(locks) == 0 {
		rt.Stats.RecordRealtimeLockFail()

		err = Queue(ctx, rt, rt.Queues.Realtime, oa.OrgID(), &ProcessContactQueue{ContactID: t.ContactID}, false)
		if err != nil {
			return fmt.Errorf("error re-adding contact task after failing to get lock: %w", err)
		}
		slog.Info("failed to get lock for contact, requeued and skipping", "org_id", oa.OrgID(), "contact_id", t.ContactID)
		return nil
	}

	defer clocks.Unlock(ctx, rt, oa, locks)

	// if we stop before draining the contact's queue, its nudge is still pending and pushes won't nudge until it expires,
	// so nudge again for whatever we leave behind
	drained := false
	defer func() {
		if !drained {
			// use background context because ctx may have been cancelled by the task timeout
			if err := Queue(context.Background(), rt, rt.Queues.Realtime, oa.OrgID(), &ProcessContactQueue{ContactID: t.ContactID}, false); err != nil {
				slog.Error("error nudging contact queue after incomplete drain", "contact", t.ContactID, "error", err)
			}
		}
	}()

	// read all the events for this contact, one by one
	owner, contact := queues.OwnerID(fmt.Sprint(oa.OrgID())), fmt.Sprint(t.ContactID)
	for {
		// pop the next event off this contacts queue
		vc := rt.VK.Get()
		event, err := rt.Queues.Contacts.Pop(ctx, vc, owner, contact)
		vc.Close()

		// real error? report
		if err != nil {
			return fmt.Errorf("error popping contact task: %w", err)
		}

		// out of tasks? that's ok, exit
		if event == nil {
			drained = true
			return nil
		}

		// decode our event, this is a normal task at its top level
		taskPayload := &ctasks.Payload{}
		jsonx.MustUnmarshal([]byte(event), taskPayload)

		ctask, err := ctasks.ReadTask(taskPayload.Type, taskPayload.Task)
		if err != nil {
			slog.Error("error reading contact task, discarding", "contact", t.ContactID, "type", taskPayload.Type, "error", err)
			continue
		}

		start := time.Now()
		log := slog.With("contact", t.ContactID, "type", taskPayload.Type, "queued_on", taskPayload.QueuedOn, "error_count", taskPayload.ErrorCount)

		err = ctasks.Perform(ctx, rt, oa, t.ContactID, ctask)

		// record metrics
		rt.Stats.RecordContactTask(taskPayload.Type, int(oa.OrgID()), time.Since(start), time.Since(taskPayload.QueuedOn), err != nil)

		// if we get an error processing an event, requeue it for later and return our error
		if err != nil {
			if qerr := dbutil.AsQueryError(err); qerr != nil {
				query, params := qerr.Query()
				log = log.With("sql", query, "sql_params", params)
			}

			taskPayload.ErrorCount++
			if taskPayload.ErrorCount < 3 {
				// requeue at the front, which won't nudge while our nudge is pending, as we're about to stop without
				// draining. Use background context because ctx may have been cancelled by the task timeout.
				retryErr := pushContactTask(context.Background(), rt, oa.OrgID(), t.ContactID, ctasks.Encode(ctask, taskPayload.ErrorCount), true)
				if retryErr != nil {
					log.Error("error requeuing errored contact event", "error", retryErr)
				}

				log.Error("error handling contact event", "error", err, "error_count", taskPayload.ErrorCount)
				return nil
			}
			log.Error("error handling contact event, permanent failure", "error", err)
			continue
		}

		log.Warn("ctask completed", "elapsed", time.Since(start), "latency", time.Since(taskPayload.QueuedOn))
	}
}

// QueueContact queues a task for the given contact
func QueueContact(ctx context.Context, rt *runtime.Runtime, orgID models.OrgID, contactID models.ContactID, task ctasks.Task) error {
	return pushContactTask(ctx, rt, orgID, contactID, ctasks.Encode(task, 0), false)
}

// pushContactTask pushes an encoded task onto the contact's queue, nudging a worker to drain it if none is pending
func pushContactTask(ctx context.Context, rt *runtime.Runtime, orgID models.OrgID, contactID models.ContactID, payload []byte, front bool) error {
	vc := rt.VK.Get()
	defer vc.Close()

	nudge := runtime.EncodeTask(TypePerformContactTask, int(orgID), &ProcessContactQueue{ContactID: contactID})

	if _, err := rt.Queues.Contacts.Push(ctx, vc, queues.OwnerID(fmt.Sprint(orgID)), fmt.Sprint(contactID), payload, front, nudge, false); err != nil {
		return fmt.Errorf("error queuing contact task: %w", err)
	}
	return nil
}
