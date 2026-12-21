package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/goflow"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// TypeMakeServiceRequest is the type of the task which makes a service request for a session
const TypeMakeServiceRequest = "make_service_request"

// MaxQueuedRequests is how many service requests an org can have queued before its bulk work is paused, so that it
// can't suspend its contacts' sessions much faster than their requests are made
const MaxQueuedRequests = 200

func init() {
	RegisterType(TypeMakeServiceRequest, func() Task { return &MakeServiceRequest{} })
}

// MakeServiceRequest makes the service request a session is suspended at, without holding the contact's lock, and
// queues its response to continue the session ahead of anything else queued for the contact
type MakeServiceRequest struct {
	ContactID   models.ContactID         `json:"contact_id"   validate:"required"`
	SessionUUID core.SessionUUID         `json:"session_uuid" validate:"required"`
	RequestUUID flows.ServiceRequestUUID `json:"request_uuid" validate:"required"`
	Request     json.RawMessage          `json:"request"      validate:"required"`

	// the state of the sprint the request was made in, which its response passes on
	Sprint *ctasks.Sprint `json:"sprint" validate:"required"`
}

func (t *MakeServiceRequest) Type() string {
	return TypeMakeServiceRequest
}

// Timeout is the maximum amount of time the task can run for
func (t *MakeServiceRequest) Timeout() time.Duration {
	return 5 * time.Minute
}

func (t *MakeServiceRequest) WithAssets() models.Refresh {
	return models.RefreshNone
}

func (t *MakeServiceRequest) Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, taskID TaskID) error {
	// a request that waited in its queue until it was abandoned, or its session was interrupted, would have its response
	// dropped, so it isn't made. If the session can't be checked, the request is made anyway as the check only saves
	// making requests.
	status, _, err := models.GetSessionStatus(ctx, rt.DB, t.SessionUUID)
	if err != nil {
		slog.Error("error checking status of session before service request", "session_uuid", t.SessionUUID, "error", err)
	} else if status != models.SessionStatusSuspended {
		slog.Debug("skipping service request as session is no longer suspended", "session_uuid", t.SessionUUID)
		return nil
	}

	responded := &ctasks.ServiceResponded{
		SessionUUID: t.SessionUUID,
		RequestUUID: t.RequestUUID,
		Response:    t.doRequest(ctx, rt, oa),
		RespondedOn: dates.Now(),
		Sprint:      t.Sprint,
	}

	// the response is carried by a task which drains the contact's queue, so that it's handled before anything queued
	// for the contact. The request has been made, so that's queued even if the request took this task to its timeout,
	// and retried, since a response that's lost leaves its session suspended.
	ctx = context.WithoutCancel(ctx)
	task := &ProcessContactQueue{ContactID: t.ContactID, Response: responded}

	queue := func() error { return Queue(ctx, rt, rt.Queues.Realtime, oa.OrgID(), task, false) }
	if err := WithRetries(3, time.Second, queue); err != nil {
		return fmt.Errorf("error queuing service response: %w", err)
	}
	return nil
}

// makes the request and returns its response, which is an error if it couldn't be made, since anything else would
// leave the session suspended with nothing to continue it
func (t *MakeServiceRequest) doRequest(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets) (responseJSON []byte) {
	log := slog.With("contact", t.ContactID, "session_uuid", t.SessionUUID, "request_uuid", t.RequestUUID)

	defer func() {
		if panicVal := recover(); panicVal != nil {
			runtime.PanicHandler(panicVal, map[string]string{"task_type": TypeMakeServiceRequest})

			responseJSON = errorResponse(fmt.Sprintf("panic doing request: %v", panicVal))
		}
	}()

	responseJSON, err := doServiceRequest(ctx, goflow.Engine(rt).Services(), oa, t.Request)
	if err != nil {
		log.Error("error doing service request", "error", err)

		return errorResponse(err.Error())
	}
	return responseJSON
}

// does service requests, replaced in tests
var doServiceRequest = runner.DoServiceRequest

func errorResponse(text string) []byte {
	return jsonx.MustMarshal(&flows.ServiceResponse{Error: flows.NewServiceError(text, "")})
}
