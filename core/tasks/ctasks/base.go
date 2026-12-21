package ctasks

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/flows/modifiers"
	"github.com/nyaruka/goflow/utils"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/core/search"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// Task is the interface for all contact tasks - tasks which operate on a single contact in real time
type Task interface {
	Type() string
	Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, mc *models.Contact) error
}

var registeredTypes = map[string]func() Task{}

func RegisterType(name string, initFunc func() Task) {
	registeredTypes[name] = initFunc
}

func ReadTask(type_ string, data []byte) (Task, error) {
	fn := registeredTypes[type_]
	if fn == nil {
		return nil, fmt.Errorf("unknown task type: %s", type_)
	}

	t := fn()
	return t, utils.UnmarshalAndValidate(data, t)
}

// Payload wrapper for encoding a contact task
type Payload struct {
	Type       string          `json:"type"`
	Task       json.RawMessage `json:"task"`
	QueuedOn   time.Time       `json:"queued_on"`
	ErrorCount int             `json:"error_count,omitempty"`
}

// Encode encodes a contact task for queuing
func Encode(task Task, errorCount int) []byte {
	return jsonx.MustMarshal(&Payload{Type: task.Type(), Task: jsonx.MustMarshal(task), QueuedOn: dates.Now(), ErrorCount: errorCount})
}

// NewURNSpec describes a new URN to add to a contact
type NewURNSpec struct {
	Value  urns.URN `json:"value" validate:"required"`
	Action string   `json:"action" validate:"required,eq=append"`
}

// Apply appends the new URN to the contact, recording channel affinity for the given channel if set.
func (s *NewURNSpec) Apply(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, scene *runner.Scene, channel *models.Channel) error {
	// as WhatsApp identity transitions from phone numbers to BSUIDs, a BSUID being appended here may already be owned
	// by a duplicate contact created from messages received with only that BSUID - if that contact has no other URNs
	// we reassign the URN to this contact, which lets the append below proceed and set priority and channel affinity
	if urns.IsWhatsAppBSUID(s.Value) {
		ownerID, reassigned, err := models.ReassignShellContactURN(ctx, rt.DB, oa, scene.ContactID(), s.Value)
		if err != nil {
			return fmt.Errorf("error reassigning URN from shell contact: %w", err)
		}
		if reassigned {
			// the shell contact isn't part of this scene so won't be re-indexed by scene events - index it here so
			// its ES doc no longer includes the URN it just lost
			if err := indexContact(ctx, rt, oa, ownerID); err != nil {
				return fmt.Errorf("error indexing shell contact after URN reassignment: %w", err)
			}
		} else if ownerID != models.NilContactID {
			slog.Info("BSUID URN not appended because it belongs to a contact with other URNs", "urn", s.Value, "contact", scene.ContactUUID(), "owner_id", ownerID)
		}
	}

	var flowCh *core.Channel
	if channel != nil {
		flowCh = oa.SessionAssets().Channels().Get(channel.UUID())
	}

	mod := modifiers.NewRoutes([]core.Route{{URN: s.Value, Channel: flowCh}}, modifiers.RoutesAppend)
	if err := scene.ApplyModifier(ctx, rt, oa, mod, models.NilUserID, ""); err != nil {
		return fmt.Errorf("error applying routes modifier: %w", err)
	}
	return nil
}

// indexContact loads the given contact and queues it for re-indexing in Elastic
func indexContact(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, contactID models.ContactID) error {
	mc, err := models.LoadContact(ctx, rt.DB, oa, contactID)
	if err != nil {
		return fmt.Errorf("error loading contact: %w", err)
	}

	contact, err := mc.EngineContact(oa)
	if err != nil {
		return fmt.Errorf("error creating engine contact: %w", err)
	}

	currentFlows := map[models.ContactID]assets.FlowUUID{mc.ID(): mc.CurrentFlowUUID()}
	if err := search.IndexContacts(ctx, rt, oa, []*core.Contact{contact}, currentFlows); err != nil {
		return fmt.Errorf("error indexing contact: %w", err)
	}
	return nil
}

// countCreatedContact counts a contact which a task reports as created by whatever queued it, i.e. a channel service.
// Tasks call this once they've succeeded so that a retried task doesn't count its contact again.
func countCreatedContact(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, mc *models.Contact) {
	models.IncrementContactTallies(ctx, rt, oa.OrgID(), models.ContactSourceInbound, 1, mc.CreatedOn())
}

// ErrSuspended is returned by Perform for a task which wasn't performed because the contact's session is suspended at
// a service request, and so has to wait for the response to be handled first
var ErrSuspended = errors.New("contact's session is suspended at a service request")

// ResponseWaitLimit is how long a session can be suspended at a service request before its response is assumed lost.
// Responses normally arrive within minutes, as errors if need be, so one this late was lost to a crash or outage.
const ResponseWaitLimit = time.Hour

// Perform performs the given contact task, unless the contact's session is suspended at a service request, since the
// task could then change how its flow behaves, e.g. a message which triggers a flow would interrupt the session. If
// the session has been suspended longer than ResponseWaitLimit, its request is abandoned instead so that the task can
// be performed.
func Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, contactID models.ContactID, task Task) error {
	contact, err := models.LoadContact(ctx, rt.DB, oa, contactID)
	if err != nil {
		if err == sql.ErrNoRows { // if contact no longer exists, ignore event, whatever it was gonna do is about to be deleted too
			return nil
		}
		return fmt.Errorf("error loading contact: %w", err)
	}

	suspended, suspendedOn, err := isSuspended(ctx, rt, contact)
	if err != nil {
		return err
	}
	if suspended {
		// a session with no record of when it suspended can't be waited on, so it's treated as having waited too long
		if suspendedOn != nil && time.Since(*suspendedOn) <= ResponseWaitLimit {
			return ErrSuspended
		}

		if err := abandonServiceRequest(ctx, rt, oa, contact); err != nil {
			return fmt.Errorf("error abandoning service request: %w", err)
		}

		// abandoning it may have left the session suspended at another request
		if contact, err = models.LoadContact(ctx, rt.DB, oa, contactID); err != nil {
			return fmt.Errorf("error reloading contact: %w", err)
		}
		if suspended, _, err = isSuspended(ctx, rt, contact); err != nil || suspended {
			return cmp.Or(err, ErrSuspended)
		}
	}

	return task.Perform(ctx, rt, oa, contact)
}

// checks whether the contact's session is suspended at a service request, and if so since when
func isSuspended(ctx context.Context, rt *runtime.Runtime, contact *models.Contact) (bool, *time.Time, error) {
	if contact.CurrentSessionUUID() == "" {
		return false, nil, nil
	}
	status, suspendedOn, err := models.GetSessionStatus(ctx, rt.DB, contact.CurrentSessionUUID())
	if err != nil {
		return false, nil, fmt.Errorf("error checking status of contact's session: %w", err)
	}
	return status == models.SessionStatusSuspended, suspendedOn, nil
}

// Respond handles the given response to a service request for the contact
func Respond(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, contactID models.ContactID, response *ServiceResponded) error {
	contact, err := models.LoadContact(ctx, rt.DB, oa, contactID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return fmt.Errorf("error loading contact: %w", err)
	}

	return response.Perform(ctx, rt, oa, contact)
}
