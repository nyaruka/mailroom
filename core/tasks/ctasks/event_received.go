package ctasks

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/modifiers"
	"github.com/nyaruka/goflow/flows/triggers"
	"github.com/nyaruka/mailroom/v26/core/ivr"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/null/v3"
)

const TypeEventReceived = "event_received"

func init() {
	RegisterType(TypeEventReceived, func() Task { return &EventReceived{} })
}

type EventReceived struct {
	EventUUID      models.ChannelEventUUID `json:"event_uuid"`
	EventType      models.ChannelEventType `json:"event_type"`
	ChannelID      models.ChannelID        `json:"channel_id"`
	URNID          models.URNID            `json:"urn_id"`
	Extra          null.Map[any]           `json:"extra"`
	NewContact     bool                    `json:"new_contact"` // deprecated alias of contact_created
	ContactCreated bool                    `json:"contact_created,omitempty"`
}

func (t *EventReceived) Type() string {
	return TypeEventReceived
}

func (t *EventReceived) Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, mc *models.Contact) error {
	_, err := t.handle(ctx, rt, oa, mc, nil)
	if err != nil {
		return fmt.Errorf("error handling channel event %s: %w", t.EventUUID, err)
	}

	// the event's effects are already committed, so returning an error here would see it retried and handled twice
	if err := models.MarkChannelEventHandled(context.WithoutCancel(ctx), rt.DB, t.EventUUID); err != nil {
		slog.Error("error marking channel event as handled", "error", err, "event", t.EventUUID)
	}

	if t.NewContact || t.ContactCreated {
		countCreatedContact(ctx, rt, oa, mc)
	}
	return nil
}

// Handle let's us reuse this task's code for handling incoming calls.. which we need to perform inline in the IVR web
// handler rather than as a queued task.
func (t *EventReceived) Handle(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, mc *models.Contact, call *models.Call) (*runner.Scene, error) {
	return t.handle(ctx, rt, oa, mc, call)
}

func (t *EventReceived) handle(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, mc *models.Contact, call *models.Call) (*runner.Scene, error) {
	channel := oa.ChannelByID(t.ChannelID)

	// if contact is blocked or channel no longer exists, nothing to do
	if mc.Status() == models.ContactStatusBlocked || channel == nil {
		return nil, nil
	}

	urn := mc.GetURN(t.URNID)

	if t.EventType == models.EventTypeDeleteContact {
		slog.Info("delete contact event ignored", "contact", mc.UUID(), "event", t.EventUUID)

		return nil, nil
	}

	// build our engine contact
	contact, err := mc.EngineContact(oa)
	if err != nil {
		return nil, fmt.Errorf("error creating engine contact: %w", err)
	}

	var flowCall *core.Call
	if call != nil {
		flowCall = core.NewCall(call.UUID(), oa.SessionAssets().Channels().Get(channel.UUID()), urn.Identity)
	}

	scene := runner.NewScene(mc, contact)
	scene.DBCall = call
	scene.Call = flowCall

	if t.NewContact || t.ContactCreated {
		if err := scene.ReevaluateGroups(ctx, rt, oa); err != nil {
			return nil, fmt.Errorf("error calculating groups for new contact: %w", err)
		}
	} else if contact.Status() == core.ContactStatusStopped && (t.EventType == models.EventTypeNewConversation || t.EventType == models.EventTypeReferral) {
		if err := scene.ApplyModifier(ctx, rt, oa, modifiers.NewStatus(core.ContactStatusActive), models.NilUserID, ""); err != nil {
			return nil, fmt.Errorf("error applying modifier to unstop contact: %w", err)
		}
	}

	// make sure this URN is our highest priority (this is usually a noop)
	if t.URNID != models.NilURNID && urn != nil {
		if ch := oa.SessionAssets().Channels().Get(channel.UUID()); ch != nil {
			if err := scene.ApplyModifier(ctx, rt, oa, modifiers.NewAffinity(urn.Identity, ch), models.NilUserID, ""); err != nil {
				return nil, fmt.Errorf("error applying affinity modifier: %w", err)
			}
		}
	}

	// convert to real event
	event := t.toEvent(channel, flowCall)
	if event != nil {
		if err := scene.AddEvent(ctx, rt, oa, event, models.NilUserID, ""); err != nil {
			return nil, fmt.Errorf("error adding channel event to scene: %w", err)
		}

		trig, flowType, err := findEventTrigger(oa, event, channel, contact)
		if err != nil {
			return nil, err
		}

		if trig != nil {
			if flowType == models.FlowTypeVoice && call == nil {
				// request outgoing call and wait for callback
				if _, err := ivr.RequestCall(ctx, rt, oa, mc, trig); err != nil {
					return nil, fmt.Errorf("error requesting call: %w", err)
				}
			} else {
				// an incoming call can trigger a non-voice flow, in which case the call will be
				// rejected and shouldn't be attached to the session
				if flowType != models.FlowTypeVoice {
					scene.DBCall = nil
					scene.Call = nil
				}

				if err := scene.StartSession(ctx, rt, oa, trig, flowType.Interrupts()); err != nil {
					return nil, fmt.Errorf("error starting session: %w", err)
				}
			}
		}
	}

	if t.EventType == models.EventTypeStopContact {
		if err := scene.ApplyModifier(ctx, rt, oa, modifiers.NewStatus(core.ContactStatusStopped), models.NilUserID, ""); err != nil {
			return nil, fmt.Errorf("error applying stop modifier: %w", err)
		}
	}

	// update last_seen_on last so that during flow execution it's the previous value which is more useful than now
	if err := scene.ApplyModifier(ctx, rt, oa, modifiers.NewSeen(dates.Now()), models.NilUserID, ""); err != nil {
		return nil, fmt.Errorf("error applying last seen modifier: %w", err)
	}

	if err := scene.Commit(ctx, rt, oa); err != nil {
		return nil, fmt.Errorf("error committing scene: %w", err)
	}

	return scene, nil
}

// convert to a real engine event
func (t *EventReceived) toEvent(ch *models.Channel, call *core.Call) events.Event {
	switch t.EventType {
	case models.EventTypeMissedCall:
		return events.NewCallMissed(ch.Reference())
	case models.EventTypeIncomingCall:
		return events.NewCallReceived(call.Marshal())
	case models.EventTypeNewConversation:
		return events.NewChatStarted(ch.Reference(), nil)
	case models.EventTypeReferral:
		var params map[string]string
		if t.Extra != nil {
			params = make(map[string]string, len(t.Extra))
			for k, v := range t.Extra {
				if vs, ok := v.(string); ok {
					params[k] = vs
				}
			}
		}
		return events.NewChatStarted(ch.Reference(), params)
	}
	return nil
}

func findEventTrigger(oa *models.OrgAssets, evt events.Event, ch *models.Channel, c *core.Contact) (flows.Trigger, models.FlowType, error) {
	var mtrig *models.Trigger

	switch typed := evt.(type) {
	case *events.CallMissed:
		mtrig = models.FindMatchingMissedCallTrigger(oa, ch)
	case *events.CallReceived:
		mtrig = models.FindMatchingIncomingCallTrigger(oa, ch, c)
	case *events.ChatStarted:
		if len(typed.Params) > 0 {
			mtrig = models.FindMatchingReferralTrigger(oa, ch, typed.Params["referrer_id"])
		} else {
			mtrig = models.FindMatchingNewConversationTrigger(oa, ch)
		}
	default:
		panic(fmt.Sprintf("unknown event type: %T", evt))
	}

	// check flow still exists
	var flow *models.Flow
	var err error
	if mtrig != nil {
		flow, err = oa.FlowByID(mtrig.FlowID())
		if err != nil && err != models.ErrNotFound {
			return nil, "", fmt.Errorf("error loading flow for trigger: %w", err)
		}
	}

	// no trigger or flow gone, nothing to do
	if flow == nil {
		return nil, "", nil
	}

	// build engine trigger
	var trig flows.Trigger
	tb := triggers.NewBuilder(flow.Reference())

	switch typed := evt.(type) {
	case *events.CallMissed:
		trig = tb.CallMissed(typed).Build()
	case *events.CallReceived:
		trig = tb.CallReceived(typed).Build()
	case *events.ChatStarted:
		trig = tb.ChatStarted(typed).Build()
	default:
		panic(fmt.Sprintf("unknown event type: %T", evt))
	}

	return trig, flow.FlowType(), nil
}
