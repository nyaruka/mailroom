package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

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
	responseJSON, err := runner.DoServiceRequest(ctx, goflow.Engine(rt).Services(), oa, t.Request)
	if err != nil {
		// a request that can't be done never will be, so it's responded to as having failed, to continue the session
		slog.Error("error doing service request", "contact", t.ContactID, "session_uuid", t.SessionUUID, "request_uuid", t.RequestUUID, "error", err)

		responseJSON = jsonx.MustMarshal(&flows.ServiceResponse{Error: flows.NewServiceError(err.Error(), "")})
	}

	responded := &ctasks.ServiceResponded{SessionUUID: t.SessionUUID, RequestUUID: t.RequestUUID, Response: responseJSON}

	// the request has been made, so its response is queued even if the request took this task to its timeout
	if err := pushContactTask(context.WithoutCancel(ctx), rt, oa.OrgID(), t.ContactID, ctasks.Encode(responded, 0), true); err != nil {
		return fmt.Errorf("error queuing service response: %w", err)
	}
	return nil
}
