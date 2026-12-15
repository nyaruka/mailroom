package search

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/runtime"
)

type Recipients struct {
	ContactIDs      []models.ContactID
	GroupIDs        []models.GroupID
	URNs            []urns.URN
	Query           string
	Exclusions      models.Exclusions
	ExcludeGroupIDs []models.GroupID

	// decided by the caller rather than the user, e.g. flow starts exclude these when the flow would interrupt them
	ExcludeOpenTickets bool
}

// ResolveRecipients resolves a set of contacts, groups, urns etc into a set of unique contacts. Also returns the ids
// of any contacts created by resolving raw URNs - such contacts won't generate change events so callers may need to
// arrange indexing for them.
func ResolveRecipients(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, userID models.UserID, flow *models.Flow, recipients *Recipients, limit int) ([]models.ContactID, []models.ContactID, error) {
	idsSeen := make(map[models.ContactID]bool)

	// start by loading the explicitly listed contacts
	includeContacts, err := models.LoadContacts(ctx, rt.DB, oa, recipients.ContactIDs)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range includeContacts {
		idsSeen[c.ID()] = true
	}

	// created contacts are handled separately because they won't be indexed
	var createdContacts map[urns.URN]*models.Contact
	var createdIDs []models.ContactID

	// resolve any raw URNs
	if len(recipients.URNs) > 0 {
		fetchedByURN, createdByURN, err := models.GetOrCreateContactsFromURNs(ctx, rt.DB, oa, userID, models.ContactSourceOther, recipients.URNs)
		if err != nil {
			return nil, nil, fmt.Errorf("error getting contact ids from urns: %w", err)
		}
		for _, c := range fetchedByURN {
			if !idsSeen[c.ID()] {
				includeContacts = append(includeContacts, c)
				idsSeen[c.ID()] = true
			}
		}

		createdContacts = createdByURN
	}

	// loaded contacts include their active tickets so we can exclude open ones here, which means the shortcut below
	// for explicit contacts still works - if we do search, the query also applies the condition to them
	if recipients.ExcludeOpenTickets {
		includeContacts = slices.DeleteFunc(includeContacts, func(c *models.Contact) bool {
			return slices.ContainsFunc(c.Tickets(), func(t *models.Ticket) bool { return t.Status == models.TicketStatusOpen })
		})
	}

	includeGroups := make([]*models.Group, 0, len(recipients.GroupIDs))
	excludeGroups := make([]*models.Group, 0, len(recipients.ExcludeGroupIDs))

	for _, groupID := range recipients.GroupIDs {
		group := oa.GroupByID(groupID)
		if group != nil {
			includeGroups = append(includeGroups, group)
		}
	}
	for _, groupID := range recipients.ExcludeGroupIDs {
		group := oa.GroupByID(groupID)
		if group != nil {
			excludeGroups = append(excludeGroups, group)
		}
	}

	var matches []models.ContactID

	// if we're only including individual contacts and there are no exclusions, we can just return those contacts
	if len(includeGroups) == 0 && recipients.Query == "" && recipients.Exclusions == models.NoExclusions && len(excludeGroups) == 0 {
		matches := make([]models.ContactID, 0, len(includeContacts)+len(createdContacts))
		for _, c := range includeContacts {
			matches = append(matches, c.ID())
		}
		for _, c := range createdContacts {
			matches = append(matches, c.ID())
			createdIDs = append(createdIDs, c.ID())
		}
		return applyLimit(ctx, rt, oa, matches, createdContacts, createdIDs, limit)
	}

	if len(includeContacts) > 0 || len(includeGroups) > 0 || recipients.Query != "" {
		// reduce contacts to UUIDs
		includeContactUUIDs := make([]core.ContactUUID, len(includeContacts))
		for i, contact := range includeContacts {
			includeContactUUIDs[i] = contact.UUID()
		}

		query, err := BuildRecipientsQuery(oa, flow, includeGroups, includeContactUUIDs, recipients.Query, recipients.Exclusions, excludeGroups, recipients.ExcludeOpenTickets)
		if err != nil {
			return nil, nil, fmt.Errorf("error building query: %w", err)
		}

		matches, err = GetContactIDsForQuery(ctx, rt, oa, nil, models.ContactStatusActive, query, limit)
		if err != nil {
			return nil, nil, fmt.Errorf("error performing contact search: %w", err)
		}
	}

	// only add created contacts if not excluding contacts based on last seen - other exclusions can't apply to a newly
	// created contact
	if recipients.Exclusions.NotSeenSinceDays == 0 {
		for _, c := range createdContacts {
			matches = append(matches, c.ID())
			createdIDs = append(createdIDs, c.ID())
		}
	} else if len(createdContacts) > 0 {
		// excluded created contacts aren't returned to the caller so nothing downstream will index them - do it here
		if err := indexCreated(ctx, rt, oa, slices.Collect(maps.Values(createdContacts))); err != nil {
			return nil, nil, err
		}
	}

	return applyLimit(ctx, rt, oa, matches, createdContacts, createdIDs, limit)
}

// applyLimit caps the resolved contacts at limit, which the search itself can't do alone because explicit and created
// contacts may not go through it. A limit of -1 means no limit. Created contacts the limit drops aren't returned to the
// caller so nothing downstream will index them - they're indexed here.
func applyLimit(
	ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, ids []models.ContactID,
	createdContacts map[urns.URN]*models.Contact, createdIDs []models.ContactID, limit int,
) ([]models.ContactID, []models.ContactID, error) {
	if limit < 0 || len(ids) <= limit {
		return ids, createdIDs, nil
	}

	ids = ids[:limit]
	kept := make(map[models.ContactID]bool, len(ids))
	for _, id := range ids {
		kept[id] = true
	}

	var dropped []*models.Contact
	for _, c := range createdContacts {
		if slices.Contains(createdIDs, c.ID()) && !kept[c.ID()] {
			dropped = append(dropped, c)
		}
	}
	if err := indexCreated(ctx, rt, oa, dropped); err != nil {
		return nil, nil, err
	}

	createdIDs = slices.DeleteFunc(createdIDs, func(id models.ContactID) bool { return !kept[id] })

	return ids, createdIDs, nil
}

func indexCreated(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, created []*models.Contact) error {
	contacts := make([]*core.Contact, 0, len(created))
	for _, c := range created {
		contact, err := c.EngineContact(oa)
		if err != nil {
			return fmt.Errorf("error creating engine contact for %s: %w", c.UUID(), err)
		}
		contacts = append(contacts, contact)
	}
	if err := IndexContacts(ctx, rt, oa, contacts, nil); err != nil {
		return fmt.Errorf("error indexing created contacts: %w", err)
	}
	return nil
}
