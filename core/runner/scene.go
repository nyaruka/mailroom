package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/modifiers"
	"github.com/nyaruka/mailroom/v26/core/goflow"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner/clocks"
	"github.com/nyaruka/mailroom/v26/runtime"
)

const (
	commitTimeout = time.Minute
)

// Scene represents the context that events are occurring in
type Scene struct {
	// required state set on creation
	DBContact *models.Contact
	Contact   *core.Contact

	// optional state set on creation
	DBCall      *models.Call
	Call        *core.Call
	StartID     models.StartID
	IncomingMsg *models.MsgInRef
	Broadcast   *models.Broadcast

	// optional state set during processing
	DBSession           *models.Session
	Session             flows.Session
	Sprint              flows.Sprint
	WaitTimeout         time.Duration
	PriorRunModifiedOns map[core.RunUUID]time.Time
	PriorRunNodes       map[core.RunUUID]core.NodeUUID
	PriorRunStatuses    map[core.RunUUID]core.RunStatus
	OutgoingMsgs        []*models.MsgOut

	// whether the contact's waiting session has been interrupted, since DBContact still references it afterwards
	interrupted bool

	preCommits    map[PreCommitHook][]any
	postCommits   map[PostCommitHook][]any
	rawEvents     []events.Event
	persistEvents []*models.Event
	publishEvents []events.Event
	notifications []*models.Notification

	// can be overridden by tests
	Engine func(*runtime.Runtime) flows.Engine
}

// NewScene creates a new scene for the passed in contact
func NewScene(dbContact *models.Contact, contact *core.Contact) *Scene {
	return &Scene{
		DBContact: dbContact,
		Contact:   contact,

		preCommits:  make(map[PreCommitHook][]any),
		postCommits: make(map[PostCommitHook][]any),
		rawEvents:   make([]events.Event, 0, 5),

		Engine: goflow.Engine,
	}
}

func (s *Scene) ContactID() models.ContactID   { return models.ContactID(s.Contact.ID()) }
func (s *Scene) ContactUUID() core.ContactUUID { return s.Contact.UUID() }

// SessionUUID is a convenience utility to get the session UUID for this scene if any
func (s *Scene) SessionUUID() core.SessionUUID {
	if s.Session == nil {
		return ""
	}
	return s.Session.UUID()
}

// SprintUUID is a convenience utility to get the sprint UUID for this scene if any
func (s *Scene) SprintUUID() flows.SprintUUID {
	if s.Sprint == nil {
		return ""
	}
	return s.Sprint.UUID()
}

// Events returns all events added to this scene (includes non-persisted events)
func (s *Scene) Events() []events.Event { return s.rawEvents }

func (s *Scene) AddEvent(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, e events.Event, userID models.UserID, via models.Via) error {
	handler := eventHandlers[e.Type()]
	if handler == nil {
		panic(fmt.Sprintf("no handler for event type: %s", e.Type()))
	}

	if err := handler(ctx, rt, oa, s, e, userID); err != nil {
		return err
	}

	// turn our userID into a reference
	var user *models.User
	if userID != models.NilUserID {
		user = oa.UserByID(userID)
	}

	e.SetUser(user.Reference(), string(via))

	switch e.(type) {
	case *ContactCreatedEvent, *ContactInterruptedEvent, *SprintEndedEvent: // our pseudo events aren't real...
	default:
		s.rawEvents = append(s.rawEvents, e)

		if models.PersistEvent(e) {
			s.persistEvents = append(s.persistEvents, &models.Event{
				Event:       e,
				OrgID:       oa.OrgID(),
				ContactUUID: s.ContactUUID(),
			})
		}
		if models.PublishEvent(e) {
			s.publishEvents = append(s.publishEvents, e)
		}
	}

	return nil
}

// SetCurrentFlow updates the contact's current flow (nil to clear) and if that's an actual change, adds a
// contact_flow_changed event to the scene. It doesn't update the database - callers are responsible for arranging
// that (e.g. via the update contact session hook or session interruption).
func (s *Scene) SetCurrentFlow(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, flow *models.Flow) (bool, error) {
	var flowUUID assets.FlowUUID
	var flowRef *assets.FlowReference
	if flow != nil {
		flowUUID = flow.UUID()
		flowRef = flow.Reference()
	}

	if s.DBContact.CurrentFlowUUID() == flowUUID {
		return false, nil
	}

	s.DBContact.SetCurrentFlowUUID(flowUUID)

	if err := s.AddEvent(ctx, rt, oa, events.NewContactFlowChanged(flowRef), models.NilUserID, ""); err != nil {
		return false, fmt.Errorf("error adding contact flow changed event: %w", err)
	}

	return true, nil
}

func (s *Scene) addSprint(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, ss flows.Session, sp flows.Sprint, resumed bool) error {
	s.Session = ss
	s.Sprint = sp

	evts := make([]events.Event, 0, len(sp.Events())+1)

	for _, e := range sp.Events() {
		// if session failed, only include failure events, otherwise all events
		if ss.Status() != flows.SessionStatusFailed || e.Type() == events.TypeFailure {
			evts = append(evts, e)
		}
	}

	evts = append(evts, newSprintEndedEvent(s.DBContact, resumed))

	for _, e := range evts {
		if err := s.AddEvent(ctx, rt, oa, e, models.NilUserID, ""); err != nil {
			return fmt.Errorf("error adding event to scene: %w", err)
		}
	}

	return nil
}

// ReevaluateGroups re-evaluates query based group membership for this scene's contact and adds any resulting events.
func (s *Scene) ReevaluateGroups(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets) error {
	evts := make([]events.Event, 0, 1)
	log := func(e events.Event) { evts = append(evts, e) }

	modifiers.ReevaluateGroups(oa.Env(), s.Contact, log)

	for _, e := range evts {
		if err := s.AddEvent(ctx, rt, oa, e, models.NilUserID, ""); err != nil {
			return fmt.Errorf("error adding group event to scene: %w", err)
		}
	}
	return nil
}

func (s *Scene) InterruptWaiting(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, status flows.SessionStatus) error {
	return addInterruptEvents(ctx, rt, oa, []*Scene{s}, nil, status)
}

// StartSession starts a new session.
func (s *Scene) StartSession(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, trigger flows.Trigger, interrupt bool) error {
	// interrupting supported from here as a convenience
	if interrupt {
		if err := addInterruptEvents(ctx, rt, oa, []*Scene{s}, nil, flows.SessionStatusInterrupted); err != nil {
			return fmt.Errorf("error interrupting existing session: %w", err)
		}
	}

	session, sprint, err := s.Engine(rt).NewSession(ctx, oa.SessionAssets(), oa.Env(), s.Contact, trigger, s.Call)
	if err != nil {
		return fmt.Errorf("error starting contact %s in flow %s: %w", s.ContactUUID(), trigger.Flow().UUID, err)
	}

	if sprint, err = respond(ctx, rt, session, sprint); err != nil {
		return fmt.Errorf("error responding to service requests for session %s: %w", session.UUID(), err)
	}

	if err := s.addSprint(ctx, rt, oa, session, sprint, false); err != nil {
		return fmt.Errorf("error adding events for session %s: %w", session.UUID(), err)
	}

	return nil
}

// ResumeSession resumes the passed in session
func (s *Scene) ResumeSession(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, session *models.Session, resume flows.Resume) error {
	fs, err := s.loadSession(ctx, rt, oa, session)
	if err != nil || fs == nil {
		return err
	}

	sprint, err := fs.Resume(ctx, resume)
	if err != nil {
		return fmt.Errorf("error resuming flow: %w", err)
	}

	if sprint, err = respond(ctx, rt, fs, sprint); err != nil {
		return fmt.Errorf("error responding to service requests for session %s: %w", session.UUID, err)
	}

	if err := s.addSprint(ctx, rt, oa, fs, sprint, true); err != nil {
		return fmt.Errorf("error processing events for session %s: %w", session.UUID, err)
	}

	return nil
}

// ErrResponseNotPending is returned when continuing a session with the response to a request it isn't suspended at
var ErrResponseNotPending = errors.New("session isn't suspended at the service request")

// ContinueSession continues the passed in session, suspended at a service request, with the response to that request
func (s *Scene) ContinueSession(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, session *models.Session, requestUUID flows.ServiceRequestUUID, responseJSON []byte) error {
	return s.continueSession(ctx, rt, oa, session, func(pending *flows.PendingRequest) *flows.ServiceResponse {
		if pending.UUID != requestUUID {
			return nil
		}
		return readServiceResponse(pending.Request, responseJSON)
	})
}

// AbandonRequest continues the passed in session, suspended at a service request, with an error response to whichever
// request that is, for when its response is assumed lost
func (s *Scene) AbandonRequest(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, session *models.Session) error {
	return s.continueSession(ctx, rt, oa, session, func(*flows.PendingRequest) *flows.ServiceResponse {
		return &flows.ServiceResponse{Error: flows.NewServiceError("no response received", "")}
	})
}

// continues the passed in session with the response the given function returns for its pending request, or returns
// ErrResponseNotPending if it has none or the function returns nil
func (s *Scene) continueSession(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, session *models.Session, responseFor func(*flows.PendingRequest) *flows.ServiceResponse) error {
	fs, err := s.loadSession(ctx, rt, oa, session)
	if err != nil || fs == nil {
		return err
	}

	pending := fs.PendingRequest()
	if pending == nil {
		return ErrResponseNotPending
	}
	response := responseFor(pending)
	if response == nil {
		return ErrResponseNotPending
	}

	sprint, err := fs.Respond(ctx, pending.UUID, response)
	if err != nil {
		return fmt.Errorf("error continuing flow: %w", err)
	}

	if sprint, err = respond(ctx, rt, fs, sprint); err != nil {
		return fmt.Errorf("error responding to service requests for session %s: %w", session.UUID, err)
	}

	if err := s.addSprint(ctx, rt, oa, fs, sprint, true); err != nil {
		return fmt.Errorf("error processing events for session %s: %w", session.UUID, err)
	}

	return nil
}

// loads the engine session of the passed in session and records the state of its runs, so that the runs a sprint adds
// or changes can be found. If the session's flow no longer exists, the session is failed and nil is returned.
func (s *Scene) loadSession(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, session *models.Session) (flows.Session, error) {
	if s.Sprint != nil {
		panic("scene already has a sprint")
	}

	// does the flow this session is part of still exist?
	_, err := oa.FlowByUUID(session.CurrentFlowUUID)
	if err != nil {
		if err == models.ErrNotFound {
			// if flow doesn't exist, the session can't go on, so fail it
			slog.Debug("unable to find flow for session", "contact", s.ContactUUID(), "session", session.UUID, "flow", session.CurrentFlowUUID)

			if err := s.InterruptWaiting(ctx, rt, oa, flows.SessionStatusFailed); err != nil {
				return nil, fmt.Errorf("error adding interrupt events for unresumable session %s: %w", session.UUID, err)
			}

			return nil, nil
		}
		return nil, fmt.Errorf("error loading session flow %s: %w", session.CurrentFlowUUID, err)
	}

	// build our flow session
	fs, err := session.EngineSession(ctx, rt, oa.SessionAssets(), oa.Env(), s.Contact, s.Call)
	if err != nil {
		return nil, fmt.Errorf("unable to read session %s: %w", session.UUID, err)
	}

	// record run modified times prior to resuming so we can figure out which runs are new or updated
	s.DBSession = session
	s.PriorRunModifiedOns = make(map[core.RunUUID]time.Time, len(fs.Runs()))
	s.PriorRunNodes = make(map[core.RunUUID]core.NodeUUID, len(fs.Runs()))
	s.PriorRunStatuses = make(map[core.RunUUID]core.RunStatus, len(fs.Runs()))
	for _, r := range fs.Runs() {
		s.PriorRunModifiedOns[r.UUID()] = r.ModifiedOn()
		s.PriorRunStatuses[r.UUID()] = r.Status()
		if node := models.RunCurrentNode(r); node != "" {
			s.PriorRunNodes[r.UUID()] = node
		}
	}

	return fs, nil
}

func (s *Scene) ApplyModifier(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, mod flows.Modifier, userID models.UserID, via models.Via) error {
	env := flows.NewAssetsEnvironment(oa.Env(), oa.SessionAssets())
	eng := goflow.Engine(rt)

	evts := make([]events.Event, 0)
	evtLog := func(e events.Event) { evts = append(evts, e) }

	if _, err := modifiers.Apply(ctx, eng, env, oa.SessionAssets(), s.Contact, mod, evtLog); err != nil {
		return fmt.Errorf("error applying %s modifier to contact %s: %w", mod.Type(), s.Contact.UUID(), err)
	}

	for _, e := range evts {
		creditUserID := userID

		// don't credit group changes to the user if they didn't initiate them, and never credit warnings or errors
		if (e.Type() == events.TypeContactGroupsChanged && mod.Type() != modifiers.TypeGroups) || e.Type() == events.TypeWarning || e.Type() == events.TypeError {
			creditUserID = models.NilUserID
		}

		if err := s.AddEvent(ctx, rt, oa, e, creditUserID, via); err != nil {
			return fmt.Errorf("error adding modifier events for contact %s: %w", s.Contact.UUID(), err)
		}
	}

	return nil
}

// AttachPreCommitHook adds an item to be handled by the given pre commit hook
func (s *Scene) AttachPreCommitHook(hook PreCommitHook, item any) {
	s.preCommits[hook] = append(s.preCommits[hook], item)
}

// AttachPostCommitHook adds an item to be handled by the given post commit hook
func (s *Scene) AttachPostCommitHook(hook PostCommitHook, item any) {
	s.postCommits[hook] = append(s.postCommits[hook], item)
}

// AddNotifications records notifications created while committing this scene so they can be published to their users'
// realtime sockets once the commit succeeds. The pre-commit insert populates each notification's id in place, so the
// same pointer recorded here carries the persisted id by the time it's published.
func (s *Scene) AddNotifications(notifications ...*models.Notification) {
	s.notifications = append(s.notifications, notifications...)
}

// Commit commits this scene's events
func (s *Scene) Commit(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets) error {
	_, err := BulkCommit(ctx, rt, oa, []*Scene{s})
	return err
}

// CreateScenes creates scenes for the given contact ids
func CreateScenes(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, contactIDs []models.ContactID, extraTickets map[models.ContactID][]*models.Ticket) ([]*Scene, error) {
	// contacts are loaded from the primary database because they've just been locked, and a replica may not yet
	// reflect the changes of the previous lock holder, e.g. a session it started that we'd then fail to interrupt
	mcs, err := models.LoadContacts(ctx, rt.DB, oa, contactIDs)
	if err != nil {
		return nil, fmt.Errorf("error loading contacts for new scenes: %w", err)
	}

	scenes := make([]*Scene, len(mcs))
	for i, mc := range mcs {
		if extra, found := extraTickets[mc.ID()]; found {
			mc.IncludeTickets(extra)
		}

		contact, err := mc.EngineContact(oa)
		if err != nil {
			return nil, fmt.Errorf("error creating engine contact for %s: %w", mc.UUID(), err)
		}

		scenes[i] = NewScene(mc, contact)
	}

	return scenes, nil
}

// LockAndLoad tries to lock and load scenes for the given contact ids, returning any ids that could not be locked.
// The caller is responsible for unlocking the scenes by calling the returned unlock function.
func LockAndLoad(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, ids []models.ContactID, includeTickets map[models.ContactID][]*models.Ticket, timeout time.Duration) ([]*Scene, []models.ContactID, func(), error) {
	allScenes := make([]*Scene, 0, len(ids))
	allLocks := make(map[models.ContactID]string, len(ids))
	allGood := false

	unlockAll := func() {
		if err := clocks.Unlock(context.Background(), rt, oa, allLocks); err != nil {
			slog.Error("error unlocking contacts", "error", err, "contacts", maps.Keys(allLocks))
		}
	}

	defer func() {
		if !allGood {
			unlockAll()
		}
	}()

	remaining := ids
	start := time.Now()

	for len(remaining) > 0 && time.Since(start) < timeout {
		if ctx.Err() != nil {
			return nil, nil, nil, ctx.Err()
		}

		// try to get locks for these contacts, waiting for up to a second for each contact
		locks, skipped, err := clocks.TryToLock(ctx, rt, oa, remaining, time.Second)
		if err != nil {
			return nil, nil, nil, err
		}
		maps.Copy(allLocks, locks)

		locked := slices.Collect(maps.Keys(locks))

		// create scenes for the locked contacts
		scenes, err := CreateScenes(ctx, rt, oa, locked, includeTickets)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("error creating scenes after locking: %w", err)
		}

		allScenes = append(allScenes, scenes...)

		remaining = skipped // skipped are now our remaining
	}

	// for test determinism
	slices.SortFunc(allScenes, func(a, b *Scene) int { return cmp.Compare(a.Contact.ID(), b.Contact.ID()) })

	allGood = true // to prevent unlock in defer

	return allScenes, remaining, unlockAll, nil
}

// BulkCommit commits the passed in scenes in a single transaction. If that fails, it retries committing each scene one
// at a time, skipping any that fail, and returns the scenes that committed, so callers report only on those.
func BulkCommit(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, scenes []*Scene) ([]*Scene, error) {
	if len(scenes) == 0 {
		return nil, nil // nothing to do
	}

	txCTX, cancel := context.WithTimeout(ctx, commitTimeout*time.Duration(len(scenes)))
	defer cancel()

	tx, err := rt.DB.BeginTxx(txCTX, nil)
	if err != nil {
		return nil, fmt.Errorf("error starting transaction for bulk scene commit: %w", err)
	}

	if err := ExecutePreCommitHooks(ctx, rt, tx, oa, scenes); err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("error executing scene pre commit hooks: %w", err)
	}

	// the scenes that actually committed - all of them on the happy path, or just those whose individual retry
	// succeeded - so post-commit work (notification publishing) doesn't act on rolled-back changes
	committed := scenes

	if err := tx.Commit(); err != nil {
		// retry committing our scenes one at a time
		slog.Debug("failed committing scenes in bulk, retrying one at a time", "error", err)

		tx.Rollback()

		// we failed committing the scenes in one go, try one at a time
		committed = make([]*Scene, 0, len(scenes))
		for _, scene := range scenes {
			txCTX, cancel := context.WithTimeout(ctx, commitTimeout)
			defer cancel()

			tx, err := rt.DB.BeginTxx(txCTX, nil)
			if err != nil {
				return committed, fmt.Errorf("error starting transaction for retry: %w", err)
			}

			// this attempt re-runs the pre-commit hooks, which re-record this scene's notifications, so clear the
			// rolled-back bulk attempt's first - otherwise we'd publish a notification whose row no longer exists
			scene.notifications = nil

			// a failing scene mustn't stop the others committing, or the post-commit work of those already committed
			if err := ExecutePreCommitHooks(ctx, rt, tx, oa, []*Scene{scene}); err != nil {
				tx.Rollback()
				slog.Error("error applying scene pre commit hooks", "error", err, "contact", scene.ContactUUID())
				continue
			}

			if err := tx.Commit(); err != nil {
				tx.Rollback()
				slog.Error("error committing scene", "error", err, "contact", scene.ContactUUID())
				continue
			}

			committed = append(committed, scene)
		}

		// only an error if nothing committed, since callers retrying would otherwise redo the committed scenes
		if len(committed) == 0 {
			return nil, fmt.Errorf("error committing scenes: %w", err)
		}
	}

	// do the realtime post-commit work for the scenes that actually committed, so a rolled-back scene's events never
	// reach the history table or its live subscribers and its notifications are never delivered: persist each scene's
	// events to the history table writer and publish them to the contact's history socket, and gather its notifications
	// to publish. Notifications are de-duped by what an unseen notification is unique on (org, user, type, scope) since
	// the same one can be recorded on several scenes (e.g. a workspace incident), taking the highest id as a tiebreak.
	eventsWritten := 0
	latest := make(map[string]*models.Notification)
	var order []string

	for _, scene := range committed {
		for _, evt := range scene.persistEvents {
			if _, err := rt.Dynamo.History.Queue(evt); err != nil {
				return committed, fmt.Errorf("error queuing scene event to writer: %w", err)
			}
		}

		// publish the persisted events plus the ephemeral-publishable ones (e.g. last seen / current flow changes
		// which update UI state but aren't history). Realtime delivery is best-effort - a publish failure shouldn't
		// fail the commit when the events are already safely queued for persistence
		if err := models.PublishToHistory(ctx, rt, scene.ContactUUID(), scene.publishEvents); err != nil {
			slog.Error("error publishing events to history channel", "error", err, "contact", scene.ContactUUID())
		}

		eventsWritten += len(scene.persistEvents)

		for _, n := range scene.notifications {
			key := fmt.Sprintf("%d|%d|%s|%s", n.OrgID, n.UserID, n.Type, n.Scope)
			if prev, seen := latest[key]; !seen {
				order = append(order, key)
				latest[key] = n
			} else if n.ID > prev.ID {
				latest[key] = n
			}
		}
	}

	slog.Debug("events queued to history writer", "count", eventsWritten)

	// publish the gathered notifications in a single centrifugo round-trip - best-effort, like history
	notifications := make([]*models.Notification, len(order))
	for i, key := range order {
		notifications[i] = latest[key]
	}
	if err := models.PublishNotifications(ctx, rt, oa, notifications); err != nil {
		slog.Error("error publishing notifications", "error", err)
	}

	// likewise only run post-commit hooks (sending messages, queuing tasks, search indexing) for scenes that committed
	// - a rolled-back scene has no persisted rows for them to act on
	if err := ExecutePostCommitHooks(ctx, rt, oa, committed); err != nil {
		return committed, fmt.Errorf("error processing post commit hooks: %w", err)
	}

	return committed, nil
}
