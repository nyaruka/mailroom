package ctasks

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/svclogs"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/modifiers"
	"github.com/nyaruka/goflow/flows/resumes"
	"github.com/nyaruka/goflow/flows/triggers"
	"github.com/nyaruka/goflow/utils"
	"github.com/nyaruka/mailroom/v26/core/ivr"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/msgio"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/runtime"
)

const TypeMsgReceived = "msg_received"

func init() {
	RegisterType(TypeMsgReceived, func() Task { return &MsgReceived{} })
}

type MsgReceived struct {
	MsgUUID        events.EventUUID `json:"msg_uuid"`
	MsgExternalID  string           `json:"msg_external_id"`
	ChannelID      models.ChannelID `json:"channel_id"`
	URN            urns.URN         `json:"urn"`
	URNID          models.URNID     `json:"urn_id"`
	Text           string           `json:"text"`
	Attachments    []string         `json:"attachments,omitempty"`
	Payload        json.RawMessage  `json:"payload,omitempty"`
	NewContact     bool             `json:"new_contact"` // deprecated alias of contact_created
	ContactCreated bool             `json:"contact_created,omitempty"`
	NewURN         *NewURNSpec      `json:"new_urn,omitempty"`
	InboxOnly      bool             `json:"inbox_only,omitempty"`  // handle without triggering or resuming flows
	ReceivedOn     *time.Time       `json:"received_on,omitempty"` // set when handling is retried, so last_seen_on isn't stamped with the retry time
}

func (t *MsgReceived) Type() string {
	return TypeMsgReceived
}

func (t *MsgReceived) Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, mc *models.Contact) error {
	if err := t.perform(ctx, rt, oa, mc); err != nil {
		return err
	}

	if t.NewContact || t.ContactCreated {
		countCreatedContact(ctx, rt, oa, mc)
	}
	return nil
}

func (t *MsgReceived) perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, mc *models.Contact) error {
	channel := oa.ChannelByID(t.ChannelID)

	// fetch the attachments on the message (i.e. ask courier to fetch them)
	attachments := make([]utils.Attachment, 0, len(t.Attachments))
	logUUIDs := make([]svclogs.UUID, 0, len(t.Attachments))

	// no channel, no attachments
	if channel != nil {
		for _, attURL := range t.Attachments {
			// if courier has already fetched this attachment, use it as is
			if utils.Attachment(attURL).ContentType() != "" {
				attachments = append(attachments, utils.Attachment(attURL))
			} else {
				attachment, logUUID, err := msgio.FetchAttachment(ctx, rt, channel, attURL, t.MsgUUID)
				if err != nil {
					return fmt.Errorf("error fetching attachment '%s': %w", attURL, err)
				}

				attachments = append(attachments, attachment)
				logUUIDs = append(logUUIDs, logUUID)
			}
		}
	}

	// flow will only see the attachments we were able to fetch
	availableAttachments := make([]utils.Attachment, 0, len(attachments))
	for _, att := range attachments {
		if att.ContentType() != utils.UnavailableType {
			availableAttachments = append(availableAttachments, att)
		}
	}

	// associate this message with the last open ticket for this contact if there is one
	var ticketUUID core.TicketUUID
	if tks := mc.Tickets(); len(tks) > 0 {
		ticketUUID = tks[len(tks)-1].UUID
	}

	msgIn := core.NewMsgIn(t.URN, channel.Reference(), t.Text, availableAttachments, string(t.MsgExternalID), t.Payload)
	msgEvent := events.NewMsgReceived(msgIn, ticketUUID)
	msgEvent.UUID_ = t.MsgUUID

	// build our engine contact
	contact, err := mc.EngineContact(oa)
	if err != nil {
		return fmt.Errorf("error creating engine contact: %w", err)
	}

	scene := runner.NewScene(mc, contact)
	scene.IncomingMsg = &models.MsgInRef{
		UUID:        t.MsgUUID,
		ExtID:       t.MsgExternalID,
		Attachments: attachments,
		LogUUIDs:    logUUIDs,
	}

	if t.NewContact || t.ContactCreated {
		if err := scene.ReevaluateGroups(ctx, rt, oa); err != nil {
			return fmt.Errorf("error calculating groups for new contact: %w", err)
		}
	} else if contact.Status() == core.ContactStatusStopped {
		// if we get a message from a stopped contact, unstop them
		if err := scene.ApplyModifier(ctx, rt, oa, modifiers.NewStatus(core.ContactStatusActive), models.NilUserID, ""); err != nil {
			return fmt.Errorf("error applying modifier to unstop contact: %w", err)
		}
	}

	// if a new URN was specified, append it (with channel affinity) before affinity
	if t.NewURN != nil {
		if err := t.NewURN.Apply(ctx, rt, oa, scene, channel); err != nil {
			return fmt.Errorf("error applying new URN: %w", err)
		}
	}

	// if we have URNs make sure the message URN is our highest priority (this is usually a noop)
	if len(mc.URNs()) > 0 && channel != nil {
		if ch := oa.SessionAssets().Channels().Get(channel.UUID()); ch != nil {
			if err := scene.ApplyModifier(ctx, rt, oa, modifiers.NewAffinity(t.URN, ch), models.NilUserID, ""); err != nil {
				return fmt.Errorf("error applying affinity modifier: %w", err)
			}
		}
	}

	if err := scene.AddEvent(ctx, rt, oa, msgEvent, models.NilUserID, ""); err != nil {
		return fmt.Errorf("error adding message event to scene: %w", err)
	}

	if err := t.handleMsgEvent(ctx, rt, oa, channel, scene, msgEvent); err != nil {
		return fmt.Errorf("error handing message event in scene: %w", err)
	}

	// update last_seen_on last so that during flow execution it's the previous value which is more useful than now
	seenOn := dates.Now()
	if t.ReceivedOn != nil {
		seenOn = *t.ReceivedOn
	}
	if err := scene.ApplyModifier(ctx, rt, oa, modifiers.NewSeen(seenOn), models.NilUserID, ""); err != nil {
		return fmt.Errorf("error applying last seen modifier: %w", err)
	}

	if err := scene.Commit(ctx, rt, oa); err != nil {
		return fmt.Errorf("error committing scene: %w", err)
	}

	return nil
}

func (t *MsgReceived) handleMsgEvent(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, channel *models.Channel, scene *runner.Scene, msgEvent *events.MsgReceived) error {
	// if contact is blocked, or channel no longer exists or is disabled, or we've been asked to leave the message in
	// the inbox, no sessions
	if scene.Contact.Status() == core.ContactStatusBlocked || channel == nil || t.InboxOnly {
		return nil
	}

	// look for a waiting session for this contact
	session, err := models.GetContactWaitingSession(ctx, rt, oa, scene.DBContact)
	if err != nil {
		return fmt.Errorf("error loading waiting session for contact %s: %w", scene.ContactUUID(), err)
	}

	var flow *models.Flow

	if session != nil {
		// if we have a waiting voice session, we want to leave it as is
		if session.SessionType == models.FlowTypeVoice {
			return nil
		}

		// get the flow to be resumed and if it's gone, end the session
		flowAsset, err := oa.FlowByUUID(session.CurrentFlowUUID)
		if err == models.ErrNotFound {
			if err := scene.InterruptWaiting(ctx, rt, oa, flows.SessionStatusFailed); err != nil {
				return fmt.Errorf("error ending session %s: %w", session.UUID, err)
			}
			session = nil
		} else if err != nil {
			return fmt.Errorf("error loading flow for session: %w", err)
		} else {
			flow = flowAsset.(*models.Flow)
		}
	}

	// find any matching triggers
	trigger, keyword := models.FindMatchingMsgTrigger(oa, channel, scene.Contact, t.Text)

	// a contact with an open ticket is treated as if they're in a flow which ignores triggers, so that their
	// conversation with an agent isn't interrupted, unless the org has opted out of that
	hasTicket := len(scene.DBContact.Tickets()) > 0 && !oa.Org().HasFeature(models.FeatureTicketTriggers)
	ignoreKeywords := hasTicket || (flow != nil && flow.IgnoreTriggers())
	ignoreCatchall := hasTicket || flow != nil

	if (trigger != nil && trigger.TriggerType() != models.CatchallTriggerType && !ignoreKeywords) ||
		(trigger != nil && trigger.TriggerType() == models.CatchallTriggerType && !ignoreCatchall) {

		// load flow to check it's still accessible
		flow, err = oa.FlowByID(trigger.FlowID())
		if err != nil && err != models.ErrNotFound {
			return fmt.Errorf("error loading flow for trigger: %w", err)
		}

		if flow != nil {
			// create trigger from this message
			tb := triggers.NewBuilder(flow.Reference()).MsgReceived(msgEvent)
			if keyword != "" {
				tb = tb.WithMatch(&triggers.KeywordMatch{Type: trigger.KeywordMatchType(), Keyword: keyword})
			}
			flowTrigger := tb.Build()

			// if this is a voice flow, we request a call and wait for callback
			if flow.FlowType() == models.FlowTypeVoice {
				if _, err := ivr.RequestCall(ctx, rt, oa, scene.DBContact, flowTrigger); err != nil {
					return fmt.Errorf("error starting voice flow for contact: %w", err)
				}
			} else {
				if err := scene.StartSession(ctx, rt, oa, flowTrigger, flow.FlowType().Interrupts()); err != nil {
					return fmt.Errorf("error starting session for contact %s: %w", scene.ContactUUID(), err)
				}
			}

			return nil
		}
	}

	// if there is a session, resume it
	if session != nil && flow != nil {
		if err := scene.ResumeSession(ctx, rt, oa, session, resumes.NewMsg(msgEvent)); err != nil {
			return fmt.Errorf("error resuming flow for contact: %w", err)
		}
	}

	return nil
}
