package tasks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// TypeBulkWaitExpire is the type of the task
const TypeBulkWaitExpire = "bulk_wait_expire"

func init() {
	RegisterType(TypeBulkWaitExpire, func() Task { return &BulkWaitExpire{} })
}

type WaitExpiration struct {
	ContactID   models.ContactID `json:"contact_id"`
	SessionUUID core.SessionUUID `json:"session_uuid"`
	SprintUUID  flows.SprintUUID `json:"sprint_uuid"`
}

// BulkWaitExpire is the payload of the task
type BulkWaitExpire struct {
	Expirations []*WaitExpiration `json:"expirations"`
}

func (t *BulkWaitExpire) Type() string {
	return TypeBulkWaitExpire
}

// Timeout is the maximum amount of time the task can run for
func (t *BulkWaitExpire) Timeout() time.Duration {
	return time.Hour
}

func (t *BulkWaitExpire) WithAssets() models.Refresh {
	return models.RefreshNone
}

// Perform creates the actual task
func (t *BulkWaitExpire) Perform(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, taskID TaskID) error {
	// keep going after a failure as these items' fires have already been claimed and won't be retried
	var errs []error
	for _, e := range t.Expirations {
		err := QueueContact(ctx, rt, oa.OrgID(), e.ContactID, &ctasks.WaitExpired{SessionUUID: e.SessionUUID, SprintUUID: e.SprintUUID})
		if err != nil {
			errs = append(errs, fmt.Errorf("error queuing handle task for wait expiration on session %s: %w", e.SessionUUID, err))
		}
	}

	return errors.Join(errs...)
}
