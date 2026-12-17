package imports

import (
	"context"
	"fmt"
	"strings"

	"github.com/nyaruka/gocommon/i18n"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/modifiers"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/vinovest/sqlx"
)

// holds work data for import of a single contact
type importContact struct {
	record  int
	spec    *models.ContactSpec
	mc      *models.Contact
	created bool
	contact *core.Contact
	mods    []flows.Modifier
	errors  []string
}

func ImportBatch(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, b *models.ContactImportBatch, userID models.UserID) error {
	if err := b.SetProcessing(ctx, rt.DB); err != nil {
		return fmt.Errorf("error marking as processing: %w", err)
	}

	// unmarshal this batch's specs
	var specs []*models.ContactSpec
	if err := jsonx.Unmarshal(b.Specs, &specs); err != nil {
		return fmt.Errorf("error unmarsaling specs: %w", err)
	}

	// create our work data for each contact being created or updated
	imports := make([]*importContact, len(specs))
	importsByContact := make(map[*core.Contact]*importContact, len(specs))
	for i := range imports {
		imports[i] = &importContact{record: b.RecordStart + i, spec: specs[i]}
	}

	if err := getOrCreateContacts(ctx, rt.DB, oa, userID, imports); err != nil {
		return fmt.Errorf("error getting and creating contacts: %w", err)
	}

	// gather up scenes and modifiers
	scenes := make([]*runner.Scene, 0, len(imports))
	mods := make(map[models.ContactID][]flows.Modifier, len(imports))
	for _, imp := range imports {
		// ignore errored imports which couldn't get/create a contact
		if imp.mc == nil {
			continue
		}

		// multiple records in a batch can resolve to the same contact if one references it by UUID and another by a
		// URN it owns - parse time validation can't detect that without database lookups. We append to the contact's
		// modifiers so the later record isn't silently dropped, matching what already happens when such records fall
		// into different batches. Note that errors from the later record's modifiers will be misattributed to the
		// first record. Really such duplicates should be rejected up front, but that requires resolving all records
		// against the database before batching, i.e. moving more of the import processing into this service.
		if _, seen := mods[imp.mc.ID()]; seen {
			mods[imp.mc.ID()] = append(mods[imp.mc.ID()], imp.mods...)
			continue
		}

		scene := runner.NewScene(imp.mc, imp.contact)

		// let event handlers add hooks for newly created contacts, e.g. indexing - which might not otherwise happen
		// for a record with only URNs, because the contact is created with those URNs already on it and so produces
		// no change events at all
		if imp.created {
			if err := scene.AddEvent(ctx, rt, oa, runner.NewContactCreatedEvent(), userID, models.ViaImport); err != nil {
				return fmt.Errorf("error adding contact created event: %w", err)
			}
		}

		scenes = append(scenes, scene)
		mods[imp.mc.ID()] = imp.mods
		importsByContact[imp.contact] = imp
	}

	// and apply in bulk
	eventsByContact, err := runner.ModifyWithoutLock(ctx, rt, oa, userID, scenes, mods, models.ViaImport)
	if err != nil {
		return fmt.Errorf("error applying modifiers: %w", err)
	}

	// a contact missing from the results had its changes rolled back
	for contact, imp := range importsByContact {
		if _, ok := eventsByContact[contact]; !ok {
			imp.errors = append(imp.errors, "error saving contact")
		}
	}

	// extract errors from events so they can be reported against their records - e.g. invalid URNs which modifiers
	// skip, or URNs already taken by other contacts
	for contact, evts := range eventsByContact {
		for _, evt := range evts {
			switch typed := evt.(type) {
			case *events.Error:
				imp := importsByContact[contact]
				if typed.Code == events.ErrorCodeURNTaken {
					imp.errors = append(imp.errors, fmt.Sprintf("URN %s already taken by another contact", typed.Extra["urn"]))
				} else {
					imp.errors = append(imp.errors, typed.Text)
				}
			}
		}
	}

	if err := markBatchComplete(ctx, rt.DB, b, imports); err != nil {
		return fmt.Errorf("unable to mark as complete: %w", err)
	}

	return nil
}

// for each import, fetches or creates the contact, creates the modifiers needed to set fields etc
func getOrCreateContacts(ctx context.Context, db *sqlx.DB, oa *models.OrgAssets, userID models.UserID, imports []*importContact) error {
	sa := oa.SessionAssets()

	// build map of UUIDs to contacts
	contactsByUUID, err := loadContactsByUUID(ctx, db, oa, imports)
	if err != nil {
		return fmt.Errorf("error loading contacts by UUID: %w", err)
	}

	for _, imp := range imports {
		addModifier := func(m flows.Modifier) { imp.mods = append(imp.mods, m) }
		addError := func(s string, args ...any) { imp.errors = append(imp.errors, fmt.Sprintf(s, args...)) }
		spec := imp.spec

		isActive := spec.Status == "" || spec.Status == core.ContactStatusActive

		// normalize URNs using the org's country so local phone numbers become E164, rejecting the whole record if
		// any URN is invalid or is a phone number that still isn't E164, so that imports can't create non-E164 tel URNs
		urnz, errMsg := normalizeURNs(spec.URNs, oa.Env().DefaultCountry())
		if errMsg != "" {
			addError("%s", errMsg)
			continue
		}

		uuid := spec.UUID
		if uuid != "" {
			imp.mc = contactsByUUID[uuid]
			if imp.mc == nil {
				addError("Unable to find contact with UUID '%s'", uuid)
				continue
			}

			imp.contact, err = imp.mc.EngineContact(oa)
			if err != nil {
				return fmt.Errorf("error creating engine contact for %d: %w", imp.mc.ID(), err)
			}

		} else {
			imp.mc, imp.contact, imp.created, err = models.GetOrCreateContact(ctx, db, oa, userID, models.ContactSourceImport, urnz, models.NilChannelID)
			if err != nil {
				urnStrs := make([]string, len(urnz))
				for i := range urnz {
					urnStrs[i] = string(urnz[i].Identity())
				}

				addError("Unable to find or create contact with URNs %s", strings.Join(urnStrs, ", "))
				continue
			}
		}

		addModifier(modifiers.NewURNs(urnz, modifiers.URNsAppend))

		if spec.Name != nil {
			addModifier(modifiers.NewName(*spec.Name))
		}
		if spec.Language != nil {
			lang, err := i18n.ParseLanguage(*spec.Language)
			if err != nil {
				addError("'%s' is not a valid language code", *spec.Language)
			} else {
				addModifier(modifiers.NewLanguage(lang))
			}
		}
		if spec.Email != nil {
			addModifier(modifiers.NewEmail(*spec.Email))
		}
		if !isActive {
			if spec.Status == core.ContactStatusArchived || spec.Status == core.ContactStatusBlocked || spec.Status == core.ContactStatusStopped {
				addModifier(modifiers.NewStatus(spec.Status))
			} else {
				addError("'%s' is not a valid status", spec.Status)
			}
		}

		for key, value := range spec.Fields {
			field := sa.Fields().Get(key)
			if field == nil {
				addError("'%s' is not a valid contact field key", key)
			} else {
				addModifier(modifiers.NewField(field, value))
			}
		}

		if len(spec.Groups) > 0 && isActive {
			groups := make([]*core.Group, 0, len(spec.Groups))
			for _, uuid := range spec.Groups {
				group := sa.Groups().Get(uuid)
				if group == nil {
					addError("'%s' is not a valid contact group UUID", uuid)
				} else {
					groups = append(groups, group)
				}
			}
			addModifier(modifiers.NewGroups(groups, modifiers.GroupsAdd))
		}
	}

	return nil
}

// normalizes the given URNs in the context of the given country, returning an error message if any is invalid or is a
// phone number which isn't E164
func normalizeURNs(urnz []urns.URN, country i18n.Country) ([]urns.URN, string) {
	normalized := make([]urns.URN, len(urnz))
	for i, urn := range urnz {
		norm, e164, err := models.NormalizeURN(urn, country)
		if err != nil {
			return nil, fmt.Sprintf("'%s' is not a valid URN", urn)
		}
		if norm.Scheme() == urns.Phone.Prefix && !e164 {
			return nil, fmt.Sprintf("'%s' is not a valid phone number, ensure it includes a country code", urn.Path())
		}
		normalized[i] = norm
	}
	return normalized, ""
}

// loads any import contacts for which we have UUIDs
func loadContactsByUUID(ctx context.Context, db *sqlx.DB, oa *models.OrgAssets, imports []*importContact) (map[core.ContactUUID]*models.Contact, error) {
	uuids := make([]core.ContactUUID, 0, 50)
	for _, imp := range imports {
		if imp.spec.UUID != "" {
			uuids = append(uuids, imp.spec.UUID)
		}
	}

	// build map of UUIDs to contacts
	contacts, err := models.LoadContactsByUUID(ctx, db, oa, uuids)
	if err != nil {
		return nil, err
	}

	contactsByUUID := make(map[core.ContactUUID]*models.Contact, len(contacts))
	for _, c := range contacts {
		contactsByUUID[c.UUID()] = c
	}
	return contactsByUUID, nil
}

func markBatchComplete(ctx context.Context, db models.DBorTx, b *models.ContactImportBatch, imports []*importContact) error {
	numCreated := 0
	numUpdated := 0
	numErrored := 0
	importErrors := make([]models.ImportError, 0, 10)
	for _, imp := range imports {
		if imp.mc == nil {
			numErrored++
		} else if imp.created {
			numCreated++
		} else {
			numUpdated++
		}
		for _, e := range imp.errors {
			importErrors = append(importErrors, models.ImportError{Record: imp.record, Row: imp.spec.ImportRow, Message: e})
		}
	}

	return b.SetComplete(ctx, db, numCreated, numUpdated, numErrored, importErrors)
}
