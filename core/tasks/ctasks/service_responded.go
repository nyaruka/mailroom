package ctasks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/runtime"
)

const TypeServiceResponded = "service_responded"

func init() {
	RegisterType(TypeServiceResponded, func() Task { return &ServiceResponded{} })
}

// ServiceResponded continues a session suspended at a service request with the response to that request
type ServiceResponded struct {
	SessionUUID core.SessionUUID         `json:"session_uuid" validate:"required"`
	RequestUUID flows.ServiceRequestUUID `json:"request_uuid" validate:"required"`
	Response    json.RawMessage          `json:"response"     validate:"required"`
}

func (t *ServiceResponded) Type() string {
	return TypeServiceResponded
}

func (t *ServiceResponded) Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, mc *models.Contact) error {
	log := slog.With("ctask", "service_responded", "contact_id", mc.ID(), "session_uuid", t.SessionUUID, "request_uuid", t.RequestUUID)

	// the session may have been interrupted while its request was being made, which leaves nothing to continue
	if mc.CurrentSessionUUID() != t.SessionUUID {
		log.Debug("skipping as contact's current session has changed")
		return nil
	}

	session, err := models.GetContactActiveSession(ctx, rt, oa, mc)
	if err != nil {
		return fmt.Errorf("error loading active session for contact %s: %w", mc.UUID(), err)
	}
	if session == nil {
		log.Debug("skipping as session is no longer suspended at a service request")
		return nil
	}

	contact, err := mc.EngineContact(oa)
	if err != nil {
		return fmt.Errorf("error creating engine contact: %w", err)
	}

	scene := runner.NewScene(mc, contact)

	// a call needs its flow's next instructions in the same request, so voice sessions make their requests inline,
	// and one suspended here would never end, so it's failed
	if session.SessionType == models.FlowTypeVoice {
		log.Error("failing voice session suspended at a service request")

		if err := scene.InterruptWaiting(ctx, rt, oa, flows.SessionStatusFailed); err != nil {
			return fmt.Errorf("error failing voice session: %w", err)
		}
		return scene.Commit(ctx, rt, oa)
	}

	if err := scene.ContinueSession(ctx, rt, oa, session, t.RequestUUID, t.Response); err != nil {
		if errors.Is(err, runner.ErrResponseNotPending) {
			log.Debug("skipping as session is suspended at another service request")
			return nil
		}
		return fmt.Errorf("error continuing session with service response: %w", err)
	}

	return scene.Commit(ctx, rt, oa)
}
