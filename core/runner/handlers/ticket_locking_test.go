package handlers_test

import (
	"testing"
	"time"

	"github.com/nyaruka/gocommon/uuids"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/flows/modifiers"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/require"
)

// Replies aren't made with the contact locked, so can overlap with changes to the ticket's status, and will deadlock if
// the two don't lock the ticket and its close fire in the same order.
func TestTicketReplyDuringClose(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	// repeated because hooks with the same order run in a random order
	for range 10 {
		ticketUUID := core.TicketUUID(uuids.NewV7())
		ticket := testdb.InsertOpenTicket(t, rt, ticketUUID, testdb.Org1, testdb.Ann, testdb.DefaultTopic, time.Now(), nil)
		testdb.InsertContactFire(t, rt, testdb.Org1, testdb.Ann, models.ContactFireTypeTicketClose, string(ticketUUID), time.Now(), "")

		mc, contact, _ := testdb.Ann.Load(t, rt, oa)
		closing := runner.NewScene(mc, contact)
		require.NoError(t, closing.ApplyModifier(ctx, rt, oa, modifiers.NewTicketClose(ticketUUID, core.TicketOutcomeResolved), testdb.Admin.ID, ""))

		// make the database changes of a reply, pausing between them until the close is waiting for our locks
		tx, err := rt.DB.BeginTxx(ctx, nil)
		require.NoError(t, err)
		defer tx.Rollback()

		reply := ticket.Load(t, rt, testdb.Org1)
		require.NoError(t, models.UpsertTicketCloseFires(ctx, tx, 30, []*models.Ticket{reply}))

		closed := make(chan error, 1)
		go func() { closed <- closing.Commit(ctx, rt, oa) }()

		require.Eventually(t, func() bool {
			var waiting bool
			err := rt.DB.Get(&waiting, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')`)
			return err == nil && waiting
		}, 5*time.Second, 5*time.Millisecond)

		_, err = models.RecordTicketReply(ctx, tx, oa, reply, testdb.Admin.ID, time.Now())
		require.NoError(t, err)
		require.NoError(t, tx.Commit())
		require.NoError(t, <-closed)
	}
}
