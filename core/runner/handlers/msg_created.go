package handlers

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/core/runner/hooks"
	"github.com/nyaruka/mailroom/v26/core/search"
	"github.com/nyaruka/mailroom/v26/runtime"
)

func init() {
	runner.RegisterEventHandler(events.TypeMsgCreated, handleMsgCreated)
}

// handleMsgCreated creates the db msg for the passed in event
func handleMsgCreated(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, scene *runner.Scene, e events.Event, userID models.UserID) error {
	event := e.(*events.MsgCreated)

	slog.Debug("msg created", "contact", scene.ContactUUID(), "session", scene.SessionUUID(), "text", event.Msg.Text(), "urn", event.Msg.URN())

	// get our channel
	var channel *models.Channel
	if event.Msg.Channel() != nil {
		channel = oa.ChannelByUUID(event.Msg.Channel().UUID)
		if channel == nil {
			return fmt.Errorf("unable to load channel with uuid: %s", event.Msg.Channel().UUID)
		}
	}

	var msg *models.MsgOut
	var err error

	if event.BroadcastUUID != "" {
		msg, err = models.NewOutgoingBroadcastMsg(rt, oa.Org(), channel, scene.DBContact, event, scene.Broadcast)
	} else if userID != models.NilUserID {
		msg, err = models.NewOutgoingChatMsg(rt, oa.Org(), channel, scene.DBContact, event, userID)
	} else {
		flow, ferr := oa.FlowByUUID(e.Step().Flow.UUID)
		if ferr != nil {
			return fmt.Errorf("unable to load flow with uuid: %s: %w", e.Step().Flow.UUID, ferr)
		}

		msg, err = models.NewOutgoingFlowMsg(rt, oa.Org(), channel, scene.DBContact, flow.(*models.Flow), event, scene.IncomingMsg)
	}
	if err != nil {
		return fmt.Errorf("error creating outgoing message to %s: %w", event.Msg.URN(), err)
	}

	// a URN added during the sprint has no id yet, so it's created or claimed when the message is inserted
	var newURN urns.URN
	if msg.ContactURNID() == models.NilURNID {
		newURN = event.Msg.URN()
	}

	// commit this message in the transaction
	scene.AttachPreCommitHook(hooks.InsertMessages, hooks.MsgAndURN{Msg: msg.Msg, URN: newURN})
	if amounts := models.MsgTallies([]*models.Msg{msg.Msg}); len(amounts) > 0 {
		scene.AttachPostCommitHook(hooks.IncrementTallies, amounts)
	}

	// and queue it to be sent after the transaction is complete
	if event.Msg.UnsendableReason() == "" {
		scene.AttachPostCommitHook(hooks.SendMessages, msg)
	}

	scene.OutgoingMsgs = append(scene.OutgoingMsgs, msg)

	// a user reply on an open ticket counts as activity on that ticket
	if event.TicketUUID != "" && userID != models.NilUserID {
		ticket := scene.DBContact.FindTicket(event.TicketUUID)
		if ticket != nil && ticket.Status == models.TicketStatusOpen {
			reply := hooks.TicketReply{Ticket: ticket, UserID: userID, When: event.CreatedOn(), Tallies: make(map[string]int64)}
			scene.AttachPreCommitHook(hooks.RecordTicketReplies, reply)
			scene.AttachPostCommitHook(hooks.IncrementTallies, reply.Tallies)
			scene.AttachPreCommitHook(hooks.UpdateTicketFires, ticket)
			scene.AttachPostCommitHook(hooks.PublishTicketsChanged, ticket.UUID)
		}
	}

	// index message to Elasticsearch if it has sufficient text
	if len(event.Msg.Text()) >= search.MessageTextMinLength {
		scene.AttachPostCommitHook(hooks.IndexMessages, &search.MessageDoc{
			CreatedOn:   event.CreatedOn(),
			OrgID:       oa.OrgID(),
			UUID:        event.UUID(),
			ContactUUID: scene.ContactUUID(),
			URNPath:     event.Msg.URN().Path(),
			Text:        event.Msg.Text(),
			InTicket:    event.TicketUUID != "",
		})
	}

	return nil
}
