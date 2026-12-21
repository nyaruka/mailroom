package ctasks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/runtime"
)

const TypeServiceResponded = "service_responded"

// ServiceResponded continues a session suspended at a service request with the response to that request. It isn't
// queued for the contact like other contact tasks, but carried by the task which drains the contact's queue, so that
// it's handled before anything else queued for the contact.
type ServiceResponded struct {
	SessionUUID core.SessionUUID         `json:"session_uuid" validate:"required"`
	RequestUUID flows.ServiceRequestUUID `json:"request_uuid" validate:"required"`
	Response    json.RawMessage          `json:"response"     validate:"required"`
	RespondedOn time.Time                `json:"responded_on"`

	// the state of the sprint the request was made in, which the response continues
	Sprint *Sprint `json:"sprint" validate:"required"`
}

// Sprint is what a sprint needs carried across a service request it's suspended at, which isn't in its session: how it
// was started, rather than what it has done, so that it's continued as it would have carried on inline
type Sprint struct {
	UUID flows.SprintUUID `json:"uuid" validate:"required"`

	// whether the sprint is bulk work, so that its further requests are queued as such
	Bulk bool `json:"bulk,omitempty"`

	// the incoming message the sprint is handling, if any, so that its messages are still sent as replies to it and its
	// labels still added to it
	IncomingMsg *IncomingMsg `json:"incoming_msg,omitempty"`
}

type IncomingMsg struct {
	UUID  events.EventUUID `json:"uuid"             validate:"required"`
	ExtID string           `json:"ext_id,omitempty"`
}

// NewSprint captures the state of the given scene's sprint which is to be carried across its pending service request
func NewSprint(ctx context.Context, scene *runner.Scene) *Sprint {
	s := &Sprint{UUID: scene.SprintUUID(), Bulk: runner.IsBulk(ctx)}
	if scene.IncomingMsg != nil {
		s.IncomingMsg = &IncomingMsg{UUID: scene.IncomingMsg.UUID, ExtID: scene.IncomingMsg.ExtID}
	}
	return s
}

// restores the sprint's state to the given context and the scene that's to continue it
func (s *Sprint) restore(ctx context.Context, scene *runner.Scene) context.Context {
	if s.Bulk {
		ctx = runner.WithBulk(ctx)
	}

	// the message was marked handled when the sprint was first committed suspended
	if s.IncomingMsg != nil {
		scene.IncomingMsg = &models.MsgInRef{UUID: s.IncomingMsg.UUID, ExtID: s.IncomingMsg.ExtID, Handled: true}
	}
	return ctx
}

func (t *ServiceResponded) Type() string {
	return TypeServiceResponded
}

func (t *ServiceResponded) Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, mc *models.Contact) error {
	sprint := t.Sprint

	log := slog.With("ctask", "service_responded", "contact_id", mc.ID(), "session_uuid", t.SessionUUID, "request_uuid", t.RequestUUID, "sprint_uuid", sprint.UUID)

	// the session may have been interrupted or expired while its request was being made, which leaves nothing to continue
	session, err := models.GetContactSessionIfSuspended(ctx, rt, mc, t.SessionUUID)
	if err != nil {
		return fmt.Errorf("error loading session %s: %w", t.SessionUUID, err)
	}
	if session == nil {
		log.Debug("skipping as session is no longer suspended at a service request")
		return nil
	}

	// continuing a foreground session commits it as the contact's current session, and failing one fails the current
	// session, so one that's no longer current is left alone rather than taking over the contact
	if session.SessionType != models.FlowTypeBackground && mc.CurrentSessionUUID() != session.UUID {
		log.Debug("skipping as session is no longer the contact's current session")
		return nil
	}

	contact, err := mc.EngineContact(oa)
	if err != nil {
		return fmt.Errorf("error creating engine contact: %w", err)
	}

	scene := runner.NewScene(mc, contact)
	ctx = sprint.restore(ctx, scene)

	// a call needs its flow's next instructions in the same request, so voice sessions make their requests inline,
	// and one suspended here would never end, so it's failed
	if session.SessionType == models.FlowTypeVoice {
		log.Error("failing voice session suspended at a service request")

		return failSession(ctx, rt, oa, scene)
	}

	if err := scene.ContinueSession(ctx, rt, oa, session, t.RequestUUID, t.Response); err != nil {
		if errors.Is(err, runner.ErrResponseNotPending) {
			log.Debug("skipping as session is suspended at another service request")
			return nil
		}
		return fmt.Errorf("error continuing session with service response: %w", err)
	}

	// the engine continues the sprint the request was made in, so another would mean the state restored isn't its own
	if scene.SprintUUID() != sprint.UUID {
		log.Error("service response continued a different sprint", "continued_sprint_uuid", scene.SprintUUID())
	}

	return scene.Commit(ctx, rt, oa)
}

// FailServiceSession fails the session a response was for, if the contact is still in it and it's still suspended,
// because its response couldn't be handled and would otherwise leave it suspended with nothing to continue it
func FailServiceSession(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, contactID models.ContactID, sessionUUID core.SessionUUID) error {
	mc, err := models.LoadContact(ctx, rt.DB, oa, contactID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return fmt.Errorf("error loading contact: %w", err)
	}

	if mc.CurrentSessionUUID() != sessionUUID {
		return nil
	}

	session, err := models.GetContactSuspendedSession(ctx, rt, oa, mc)
	if err != nil {
		return fmt.Errorf("error loading suspended session for contact %s: %w", mc.UUID(), err)
	}
	if session == nil {
		return nil
	}

	contact, err := mc.EngineContact(oa)
	if err != nil {
		return fmt.Errorf("error creating engine contact: %w", err)
	}

	return failSession(ctx, rt, oa, runner.NewScene(mc, contact))
}

// abandons the request the contact's session is suspended at, continuing it with an error response, because the
// response has been waited on so long that it's assumed lost
func abandonServiceRequest(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, mc *models.Contact) error {
	session, err := models.GetContactSuspendedSession(ctx, rt, oa, mc)
	if err != nil {
		return fmt.Errorf("error loading suspended session for contact %s: %w", mc.UUID(), err)
	}
	if session == nil {
		return nil
	}

	log := slog.With("contact_id", mc.ID(), "session_uuid", session.UUID)
	log.Error("abandoning service request whose response never arrived")

	contact, err := mc.EngineContact(oa)
	if err != nil {
		return fmt.Errorf("error creating engine contact: %w", err)
	}

	if session.SessionType == models.FlowTypeVoice {
		return failSession(ctx, rt, oa, runner.NewScene(mc, contact))
	}

	scene := runner.NewScene(mc, contact)

	if err := scene.AbandonRequest(ctx, rt, oa, session); err != nil {
		// a suspended session with no pending request can't be continued, so it's failed rather than left suspended
		if errors.Is(err, runner.ErrResponseNotPending) {
			log.Error("failing suspended session with no pending service request")

			return failSession(ctx, rt, oa, runner.NewScene(mc, contact))
		}
		return fmt.Errorf("error continuing session without service response: %w", err)
	}

	return scene.Commit(ctx, rt, oa)
}

func failSession(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, scene *runner.Scene) error {
	if err := scene.InterruptWaiting(ctx, rt, oa, flows.SessionStatusFailed); err != nil {
		return fmt.Errorf("error failing session: %w", err)
	}
	return scene.Commit(ctx, rt, oa)
}
