package hooks

import (
	"context"
	"fmt"

	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/vinovest/sqlx"
)

// InsertMessages is our hook for committing scene messages
var InsertMessages runner.PreCommitHook = &insertMessages{}

type insertMessages struct{}

func (h *insertMessages) Order() int { return 20 } // after our urn creation hook

func (h *insertMessages) Execute(ctx context.Context, rt *runtime.Runtime, tx *sqlx.Tx, oa *models.OrgAssets, scenes map[*runner.Scene][]any) error {
	msgs := make([]*models.Msg, 0, len(scenes))
	for scene, args := range scenes {
		for _, m := range args {
			msg, urn := m.(MsgAndURN).Msg, m.(MsgAndURN).URN

			// resolved on every attempt rather than only when the message has no URN ID, since a failed bulk commit is
			// retried per scene and an ID from the rolled-back attempt would no longer exist
			if urn != urns.NilURN {
				cu, err := models.CreateOrClaimURN(ctx, tx, oa, scene.ContactID(), urn)
				if err != nil {
					return fmt.Errorf("error creating new URN %s for message: %w", urn, err)
				}
				msg.SetContactURNID(cu.ID)
			}

			msgs = append(msgs, msg)
		}
	}

	if err := models.InsertMessages(ctx, tx, msgs); err != nil {
		return fmt.Errorf("error writing messages: %w", err)
	}

	return nil
}

// MsgAndURN is the item for the InsertMessages hook. URN is set if it was added during the sprint and so needs to be
// created or claimed before the message can be inserted.
type MsgAndURN struct {
	Msg *models.Msg
	URN urns.URN
}
