package tasks

import (
	"context"
	"errors"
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

// TypeProcessContactQueue is the name this task type is moving to. It's only read for now, so that every node can
// handle it before anything queues it.
const TypeProcessContactQueue = "process_contact_queue"

func init() {
	RegisterType(TypePerformContactTask, func() Task { return &ProcessContactQueue{} })
	RegisterType(TypeProcessContactQueue, func() Task { return &ProcessContactQueue{} })
}

// ProcessContactQueue is the task to flag that a contact has tasks, which can also carry a response to a service
// request, to be handled before the contact's queued tasks
type ProcessContactQueue struct {
	ContactID        models.ContactID         `json:"contact_id"`
	Response         *ctasks.ServiceResponded `json:"response,omitempty"`
	ResponseAttempts int                      `json:"response_attempts,omitempty"`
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
	// this task is the contact's pending nudge, and pushes won't nudge again until it expires, so if we stop for any
	// reason before draining the contact's queue, nudge again for whatever we leave behind, including any response we
	// haven't handled, since nothing else will deliver it
	drained := false
	defer func() {
		if !drained {
			retry := &ProcessContactQueue{ContactID: t.ContactID, Response: t.Response, ResponseAttempts: t.ResponseAttempts}

			// use background context because ctx may have been cancelled by the task timeout
			if err := Queue(context.Background(), rt, rt.Queues.Realtime, oa.OrgID(), retry, false); err != nil {
				slog.Error("error nudging contact queue after incomplete drain", "contact", t.ContactID, "error", err)
			}
		}
	}()

	// try to get the lock for this contact, waiting up to 10 seconds
	locks, _, err := clocks.TryToLock(ctx, rt, oa, []models.ContactID{t.ContactID}, time.Second*10)
	if err != nil {
		return fmt.Errorf("error acquiring lock for contact %d: %w", t.ContactID, err)
	}

	// we didn't get the lock.. leave it to our re-nudge to try again later
	if len(locks) == 0 {
		rt.Stats.RecordRealtimeLockFail()
		slog.Info("failed to get lock for contact, requeued and skipping", "org_id", oa.OrgID(), "contact_id", t.ContactID)
		return nil
	}

	defer clocks.Unlock(ctx, rt, oa, locks)

	if t.Response != nil {
		if !t.handleResponse(ctx, rt, oa) {
			return nil // leave it to our re-nudge to try again
		}
	}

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

		// while the contact's session is suspended at a service request, its tasks are put back at the front, keeping
		// their order, and we stop without nudging again, leaving them for the task which carries the response to drain.
		// Only a worker holding the contact's lock pushes to the front, so nothing can get ahead of them. If the session
		// was suspended by a response we just handled, the contact may have no pending nudge, so this push nudges once,
		// and the worker that wakes finds the session still suspended and stops in the same way.
		if errors.Is(err, ctasks.ErrSuspended) {
			pushBack := func() error {
				return pushContactTask(context.WithoutCancel(ctx), rt, oa.OrgID(), t.ContactID, event, true)
			}
			if err := WithRetries(3, 100*time.Millisecond, pushBack); err != nil {
				log.Error("error requeuing contact event while session is suspended, event lost", "error", err)
			}
			drained = true
			return nil
		}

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
				// requeue at the front and stop, leaving the retry to our re-nudge. Use background context because ctx may
				// have been cancelled by the task timeout.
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

// handles the response this task carries, returning whether to go on and drain the contact's queue. A response is
// tried up to a limit, after which its session is failed, since it would otherwise be left suspended with the contact's
// queue parked. Failing it is tried up to a limit too, after which it's left to request recovery. Tries are counted
// before they're made, so that one which panics or times out, and so never returns, counts too.
func (t *ProcessContactQueue) handleResponse(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets) bool {
	log := slog.With("contact", t.ContactID, "session_uuid", t.Response.SessionUUID, "request_uuid", t.Response.RequestUUID)

	if t.ResponseAttempts < maxResponseAttempts {
		t.ResponseAttempts++

		start := time.Now()
		err := respond(ctx, rt, oa, t.ContactID, t.Response)

		rt.Stats.RecordContactTask(ctasks.TypeServiceResponded, int(oa.OrgID()), time.Since(start), time.Since(t.Response.RespondedOn), err != nil)

		if err == nil {
			t.Response, t.ResponseAttempts = nil, 0
			return true
		}
		if t.ResponseAttempts < maxResponseAttempts {
			log.Error("error handling service response", "error", err, "attempts", t.ResponseAttempts)
			return false
		}

		log.Error("error handling service response, failing session", "error", err)
	}

	t.ResponseAttempts++

	if err := failServiceSession(ctx, rt, oa, t.ContactID, t.Response.SessionUUID); err != nil {
		if t.ResponseAttempts < maxResponseAttempts*2 {
			log.Error("error failing session after service response errors", "error", err, "attempts", t.ResponseAttempts)
			return false
		}

		log.Error("error failing session after service response errors, giving up", "error", err)
	}

	t.Response, t.ResponseAttempts = nil, 0
	return true
}

// the number of times a response is tried before its session is failed, and failing it is tried as many times again
const maxResponseAttempts = 3

// handles responses, replaced in tests
var respond = ctasks.Respond

// fails the session of a response which couldn't be handled, replaced in tests
var failServiceSession = ctasks.FailServiceSession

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
