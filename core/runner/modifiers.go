package runner

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// ModifyWithLock bulk modifies contacts by locking and loading them, applying modifiers and processing the resultant
// events. Returns the events of the contacts modified, and the contacts that couldn't be locked or whose changes didn't
// commit.
func ModifyWithLock(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, userID models.UserID, contactIDs []models.ContactID, mods map[models.ContactID][]flows.Modifier, includeTickets map[models.ContactID][]*models.Ticket, via models.Via) (map[*core.Contact][]events.Event, []models.ContactID, error) {
	scenes, skipped, unlock, err := LockAndLoad(ctx, rt, oa, contactIDs, includeTickets, 10*time.Second)
	if err != nil {
		return nil, nil, err
	}

	defer unlock() // contacts are unlocked whatever happens

	if err := applyModifiers(ctx, rt, oa, userID, scenes, mods, via); err != nil {
		return nil, nil, err
	}

	committed, err := BulkCommit(ctx, rt, oa, scenes)
	if err != nil {
		return nil, nil, fmt.Errorf("error committing scenes from modifiers: %w", err)
	}

	return eventsByContact(committed), append(skipped, uncommitted(scenes, committed)...), nil
}

// ModifyWithoutLock bulk modifies contacts without locking - used during contact creation and imports. Callers
// construct the scenes, so they can add events (e.g. contact created) before the modifiers are applied.
func ModifyWithoutLock(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, userID models.UserID, scenes []*Scene, mods map[models.ContactID][]flows.Modifier, via models.Via) (map[*core.Contact][]events.Event, error) {
	if err := applyModifiers(ctx, rt, oa, userID, scenes, mods, via); err != nil {
		return nil, err
	}

	committed, err := BulkCommit(ctx, rt, oa, scenes)
	if err != nil {
		return nil, fmt.Errorf("error committing scenes from modifiers: %w", err)
	}

	return eventsByContact(committed), nil
}

func applyModifiers(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, userID models.UserID, scenes []*Scene, mods map[models.ContactID][]flows.Modifier, via models.Via) error {
	for _, scene := range scenes {
		for _, mod := range mods[scene.ContactID()] {
			if err := scene.ApplyModifier(ctx, rt, oa, mod, userID, via); err != nil {
				return fmt.Errorf("error applying modifier %T to contact %s: %w", mod, scene.ContactUUID(), err)
			}
		}
	}
	return nil
}

// uncommitted returns the ids of the contacts of the given scenes which aren't in committed
func uncommitted(scenes, committed []*Scene) []models.ContactID {
	var ids []models.ContactID
	for _, s := range scenes {
		if !slices.Contains(committed, s) {
			ids = append(ids, s.ContactID())
		}
	}
	return ids
}

// eventsByContact gathers the events of the given scenes by their contacts
func eventsByContact(scenes []*Scene) map[*core.Contact][]events.Event {
	evts := make(map[*core.Contact][]events.Event, len(scenes))
	for _, s := range scenes {
		evts[s.Contact] = s.Events()
	}
	return evts
}

// ReevaluateGroupsWithLock re-evaluates query-based group membership for the given contacts
func ReevaluateGroupsWithLock(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, contactIDs []models.ContactID) ([]models.ContactID, error) {
	scenes, skipped, unlock, err := LockAndLoad(ctx, rt, oa, contactIDs, nil, 30*time.Second)
	if err != nil {
		return nil, fmt.Errorf("error locking contacts: %w", err)
	}
	defer unlock()

	for _, scene := range scenes {
		if err := scene.ReevaluateGroups(ctx, rt, oa); err != nil {
			return nil, fmt.Errorf("error re-evaluating groups: %w", err)
		}
	}

	if _, err := BulkCommit(ctx, rt, oa, scenes); err != nil {
		return nil, fmt.Errorf("error committing group population: %w", err)
	}

	return skipped, nil
}
