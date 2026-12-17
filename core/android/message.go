package android

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/nyaruka/gocommon/dbutil"
	"github.com/nyaruka/gocommon/i18n"
	"github.com/nyaruka/gocommon/stringsx"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/tasks"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/null/v3"
)

// CreateMessage creates an incoming message reported by an Android relayer, returning the id of the new message - or
// of the existing one if the relayer has already reported it, which it does when an earlier sync wasn't acked.
func CreateMessage(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, channelID models.ChannelID, phone, text string, receivedOn time.Time) (models.MsgID, bool, error) {
	cu, err := resolveContact(ctx, rt, oa, channelID, phone)
	if err != nil {
		return models.NilMsgID, false, fmt.Errorf("error resolving contact: %w", err)
	}

	text = dbutil.ToValidUTF8(stringsx.Truncate(text, 640))

	existingID, err := checkDuplicate(ctx, rt, text, cu.contactID, receivedOn)
	if err != nil {
		return models.NilMsgID, false, fmt.Errorf("error checking for duplicate message: %w", err)
	}
	if existingID != models.NilMsgID {
		return existingID, true, nil
	}

	m := models.NewIncomingAndroid(oa.OrgID(), channelID, cu.contactID, cu.urnID, text, receivedOn)
	if err := models.InsertMessages(ctx, rt.DB, []*models.Msg{m}); err != nil {
		return models.NilMsgID, false, fmt.Errorf("error inserting message: %w", err)
	}

	err = tasks.QueueContact(ctx, rt, oa.OrgID(), m.ContactID(), &ctasks.MsgReceived{
		ChannelID:     m.ChannelID(),
		MsgUUID:       m.UUID(),
		MsgExternalID: m.ExternalIdentifier(),
		URN:           cu.urn,
		URNID:         m.ContactURNID(),
		Text:          m.Text(),
	})
	if err != nil {
		// the relayer will resend this message, and it would be taken as a duplicate and never handled if we left it
		err = fmt.Errorf("error queueing handle task: %w", err)
		return models.NilMsgID, false, errors.Join(err, deleteUnqueued(ctx, rt, "msgs_msg", int64(m.ID())))
	}

	models.IncrementMsgTallies(ctx, rt, oa.OrgID(), []*models.Msg{m})

	return m.ID(), false, nil
}

// deleteUnqueued deletes a row we just inserted but failed to queue handling for. Queuing failing is often down to
// the request's context having run out, which mustn't stop us cleaning up.
func deleteUnqueued(ctx context.Context, rt *runtime.Runtime, table string, id int64) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()

	if _, err := rt.DB.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id = $1`, table), id); err != nil {
		return fmt.Errorf("error deleting unqueued row from %s: %w", table, err)
	}
	return nil
}

func checkDuplicate(ctx context.Context, rt *runtime.Runtime, text string, contactID models.ContactID, sentOn time.Time) (models.MsgID, error) {
	row := rt.DB.QueryRowContext(ctx, `SELECT id FROM msgs_msg WHERE direction = 'I' AND text = $1 AND contact_id = $2 AND sent_on = $3 LIMIT 1`, text, contactID, sentOn)

	var id models.MsgID
	err := row.Scan(&id)
	if err != nil && err != sql.ErrNoRows {
		return models.NilMsgID, fmt.Errorf("error checking for duplicate message: %w", err)
	}

	return id, nil
}

type contactAndURN struct {
	contactID models.ContactID
	urnID     models.URNID
	urn       urns.URN
}

func resolveContact(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, channelID models.ChannelID, phone string) (*contactAndURN, error) {
	country, err := channelCountry(ctx, rt, oa, channelID)
	if err != nil {
		return nil, err
	}

	urn, err := urns.ParsePhone(phone, country, true, true)
	if err != nil {
		return nil, models.NewURNInvalidError(0, err)
	}

	if err := urn.Validate(); err != nil {
		return nil, fmt.Errorf("URN failed validation: %w", err)
	}

	userID, err := models.GetSystemUserID(ctx, rt.DB.DB)
	if err != nil {
		return nil, fmt.Errorf("error getting system user id: %w", err)
	}

	// a contact this creates isn't reported as created to the tasks queued for it, because creating it here has
	// already evaluated its groups and counted it
	mc, _, _, err := models.GetOrCreateContact(ctx, rt.DB, oa, userID, models.ContactSourceInbound, []urns.URN{urn}, channelID)
	if err != nil {
		return nil, fmt.Errorf("error getting or creating contact: %w", err)
	}

	// find the URN on the contact
	var urnID models.URNID
	if cu := mc.FindURN(urn); cu != nil {
		urnID = cu.ID
	}

	return &contactAndURN{contactID: mc.ID(), urnID: urnID, urn: urn}, nil
}

// channelCountry gets the country of the given channel. A disabled channel isn't in the org's assets but its relayer
// still syncs, and what it receives is recorded like any other channel's - just not handled by flows.
func channelCountry(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, channelID models.ChannelID) (i18n.Country, error) {
	if channel := oa.ChannelByID(channelID); channel != nil {
		return channel.Country(), nil
	}

	var country null.String
	if err := rt.DB.GetContext(ctx, &country, `SELECT country FROM channels_channel WHERE id = $1`, channelID); err != nil {
		return "", fmt.Errorf("error loading country for channel %d: %w", channelID, err)
	}
	return i18n.Country(country), nil
}

// isInvalidURN reports whether the error is the device having given us a phone number we can't make sense of.
func isInvalidURN(err error) bool {
	var urnErr *models.URNError
	return errors.As(err, &urnErr) && urnErr.Code == "invalid"
}
