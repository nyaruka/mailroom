package hooks

import (
	"context"
	"fmt"

	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/vinovest/sqlx"
)

var UpdateTickets runner.PreCommitHook = &updateTickets{}

type updateTickets struct{}

// after InsertTickets so tickets opened in the same scene have ids, and after UpdateTicketFires so that, as for replies,
// a ticket's fire is always locked before the ticket itself, since locking them in different orders can deadlock
func (h *updateTickets) Order() int { return 11 }

func (h *updateTickets) Execute(ctx context.Context, rt *runtime.Runtime, tx *sqlx.Tx, oa *models.OrgAssets, scenes map[*runner.Scene][]any) error {
	tickets := make([]*models.Ticket, 0, len(scenes))

	for _, args := range scenes {
		for _, item := range args {
			tickets = append(tickets, item.(*models.Ticket))
		}
	}

	if err := models.UpdateTickets(ctx, tx, tickets); err != nil {
		return fmt.Errorf("error updating tickets: %w", err)
	}

	return nil
}
