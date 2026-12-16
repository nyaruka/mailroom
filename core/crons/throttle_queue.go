package crons

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/runtime"
	"golang.org/x/exp/maps"
)

const (
	throttleOutboxThreshold = 10_000

	// bulk work for an org is paused while it has this many service requests queued, so that it can't suspend its
	// contacts' sessions much faster than their requests are made
	throttleRequestsThreshold = 200
)

func init() {
	Register("throttle_queue", &ThrottleQueueCron{})
}

type ThrottleQueueCron struct {
}

func (c *ThrottleQueueCron) Next(last time.Time) time.Time {
	return Next(last, time.Second*10)
}

// Run throttles processing of bulk work for orgs with too many messages in their outboxes or too many service
// requests queued
func (c *ThrottleQueueCron) Run(ctx context.Context, rt *runtime.Runtime) (map[string]any, error) {
	vc := rt.VK.Get()
	defer vc.Close()

	ownersQueued, err := rt.Queues.Throttled.Queued(ctx, vc)
	if err != nil {
		return nil, fmt.Errorf("error getting queued task owners: %w", err)
	}
	ownersPaused, err := rt.Queues.Throttled.Paused(ctx, vc)
	if err != nil {
		return nil, fmt.Errorf("error getting paused task owners: %w", err)
	}

	// combine into a single set of org IDs
	orgIDs := make(map[models.OrgID]bool, len(ownersQueued)+len(ownersPaused))
	for _, ownerID := range ownersQueued {
		orgIDs[models.OrgID(ownerID)] = true
	}
	for _, ownerID := range ownersPaused {
		orgIDs[models.OrgID(ownerID)] = true
	}

	// and lookup all outbox counts
	outboxCounts, err := models.GetOutboxCounts(ctx, rt.DB.DB, maps.Keys(orgIDs))
	if err != nil {
		return nil, fmt.Errorf("error getting outbox counts: %w", err)
	}

	// and whether each has too many service requests queued
	overRequests := make(map[models.OrgID]bool, len(orgIDs))
	for orgID := range orgIDs {
		size, err := rt.Queues.Requests.OwnerSize(ctx, vc, int(orgID))
		if err != nil {
			return nil, fmt.Errorf("error getting queued service requests for org %d: %w", orgID, err)
		}
		overRequests[orgID] = size >= throttleRequestsThreshold
	}

	shouldPause := func(orgID models.OrgID) bool {
		return outboxCounts[orgID] >= throttleOutboxThreshold || overRequests[orgID]
	}

	numPaused, numResumed := 0, 0

	for _, ownerID := range ownersQueued {
		if shouldPause(models.OrgID(ownerID)) && !slices.Contains(ownersPaused, ownerID) {
			if err := rt.Queues.Throttled.Pause(ctx, vc, int(ownerID)); err != nil {
				return nil, fmt.Errorf("error pausing org %d: %w", ownerID, err)
			}
			numPaused++
		}
	}

	for _, ownerID := range ownersPaused {
		if !shouldPause(models.OrgID(ownerID)) {
			if err := rt.Queues.Throttled.Resume(ctx, vc, int(ownerID)); err != nil {
				return nil, fmt.Errorf("error resuming org %d: %w", ownerID, err)
			}
			numResumed++
		}
	}

	return map[string]any{"paused": numPaused, "resumed": numResumed}, nil
}
