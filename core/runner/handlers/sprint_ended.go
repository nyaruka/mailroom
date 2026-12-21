package handlers

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/random"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/core/runner/hooks"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/null/v3"
)

const (
	// SessionExpires is the default *overall* expiration time for a session
	SessionExpires = 30 * 24 * time.Hour
)

func init() {
	runner.RegisterEventHandler(runner.TypeSprintEnded, handleSprintEnded)
}

func handleSprintEnded(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, scene *runner.Scene, e events.Event, userID models.UserID) error {
	event := e.(*runner.SprintEndedEvent)

	slog.Debug("sprint ended", "contact", scene.ContactUUID(), "session", scene.SessionUUID())

	// computed before the session is compacted below, from the nodes and statuses that runs had before this sprint, if
	// resumed
	if amounts := models.FlowNodeTallies(scene.Session.Runs(), scene.PriorRunNodes); len(amounts) > 0 {
		scene.AttachPostCommitHook(hooks.IncrementTallies, amounts)
	}
	if amounts := models.FlowRunTallies(scene.Session.Runs(), scene.PriorRunStatuses); len(amounts) > 0 {
		scene.AttachPostCommitHook(hooks.IncrementTallies, amounts)
	}

	if !event.Resumed {
		runs := make([]*models.FlowRun, len(scene.Session.Runs()))

		for i, r := range scene.Session.Runs() {
			runs[i] = models.NewRun(oa, scene.Session, r)

			// set start id if first run of session
			if i == 0 {
				runs[i].StartID = scene.StartID
			}
		}

		// compact the session (clears state of exited runs) - must happen after runs are created above so they get
		// their complete paths, and before the session output is marshaled below
		scene.Session.Compact()

		session := models.NewSession(oa, scene.Session, scene.Sprint, scene.DBCall)

		scene.AttachPreCommitHook(hooks.InsertSessions, session)
		scene.AttachPreCommitHook(hooks.InsertRuns, runs)
	} else {
		// figure out which runs are new and which are updated
		insertRuns := make([]*models.FlowRun, 0, 1)
		updateRuns := make([]*models.FlowRun, 0, 1)

		for _, r := range scene.Session.Runs() {
			modifiedOn, found := scene.PriorRunModifiedOns[r.UUID()]
			if !found {
				insertRuns = append(insertRuns, models.NewRun(oa, scene.Session, r))
			} else if r.ModifiedOn().After(modifiedOn) {
				updateRuns = append(updateRuns, models.NewRun(oa, scene.Session, r))
			}
		}

		// compact the session (clears state of exited runs) - must happen after runs are created above so they get
		// their complete paths, and before the session output is marshaled by the update sessions hook
		scene.Session.Compact()

		scene.AttachPreCommitHook(hooks.UpdateSessions, scene.DBSession)
		scene.AttachPreCommitHook(hooks.InsertRuns, insertRuns)
		scene.AttachPreCommitHook(hooks.UpdateRuns, updateRuns)
	}

	// a session suspended at a service request is still the contact's current session, but its sprint hasn't ended
	sessionIsWaiting := scene.Session.Status() == flows.SessionStatusWaiting
	sessionIsSuspended := scene.Session.Status() == flows.SessionStatusSuspended
	currentFlowChanged := false

	// get flow that contact is now waiting in, or suspended in
	var waitingFlow *models.Flow
	if run := models.CurrentRun(scene.Session); run != nil {
		waitingFlow = run.Flow().Asset().(*models.Flow)
	}

	// if we're in a flow type that can wait, then contact current flow has potentially changed
	if scene.Session.Type() != flows.FlowTypeMessagingBackground {
		var waitingSessionUUID core.SessionUUID
		if sessionIsWaiting || sessionIsSuspended {
			waitingSessionUUID = scene.Session.UUID()
		}

		changed, err := scene.SetCurrentFlow(ctx, rt, oa, waitingFlow)
		if err != nil {
			return fmt.Errorf("error setting contact current flow: %w", err)
		}
		currentFlowChanged = changed

		if event.Contact.CurrentSessionUUID() != waitingSessionUUID || currentFlowChanged {
			var waitingFlowUUID null.String
			if waitingFlow != nil {
				waitingFlowUUID = null.String(waitingFlow.UUID())
			}

			scene.AttachPreCommitHook(hooks.UpdateContactSession, hooks.CurrentSessionUpdate{
				ID:                 scene.ContactID(),
				CurrentSessionUUID: null.String(waitingSessionUUID),
				CurrentFlowUUID:    waitingFlowUUID,
			})
		}
	}

	// if current flow has changed then we need to re-index, but also if this is a new session
	// then flow history may have changed too in a way that won't be captured by a flow_entered event
	if currentFlowChanged || !event.Resumed {
		scene.AttachPreCommitHook(hooks.UpdateContactModifiedOn, event)
		scene.AttachPostCommitHook(hooks.IndexContacts, event)
	}

	if sessionIsSuspended {
		scene.AttachPostCommitHook(hooks.QueueServiceRequests, scene.Session.PendingRequest())
	}

	if scene.DBCall != nil && !sessionIsSuspended {
		if !sessionIsWaiting {
			scene.AttachPreCommitHook(hooks.UpdateCallStatus, models.CallStatusCompleted)
		} else if scene.Sprint.IsInitial() {
			scene.AttachPreCommitHook(hooks.UpdateCallStatus, models.CallStatusInProgress)
		}
	}

	if scene.Session.Status() != flows.SessionStatusFailed {
		newFires, delFires, timeout := sprintFires(oa, scene)

		scene.WaitTimeout = timeout // used by post commit hooks

		scene.AttachPreCommitHook(hooks.InsertContactFires, hooks.FiresSet{Create: newFires, Delete: delFires})
		scene.AttachPreCommitHook(hooks.InsertFlowStats, event)
		if amounts := segmentTallies(scene.Sprint); len(amounts) > 0 {
			scene.AttachPostCommitHook(hooks.IncrementTallies, amounts)
		}
		scene.AttachPostCommitHook(hooks.PublishFlowActivity, event)
	}
	return nil
}

// sprintFires works out the fires to create and delete for the given scene's sprint, and any wait timeout to pass to
// courier
func sprintFires(oa *models.OrgAssets, scene *runner.Scene) ([]*models.ContactFire, hooks.DeleteFires, time.Duration) {
	initial := scene.Sprint.IsInitial()

	switch scene.Session.Status() {
	case flows.SessionStatusSuspended:
		// the sprint carries on once its service request is responded to, so the only fires done with are those of the
		// wait it was resumed from, if any. A new session gets its expiration now rather than at its first wait, so that
		// it ends even if its response is lost.
		if initial {
			return []*models.ContactFire{sessionExpirationFire(oa, scene.ContactID(), scene.Session)}, hooks.DeleteFiresNone, 0
		}
		return nil, hooks.DeleteFiresWaits, 0

	case flows.SessionStatusWaiting:
		newFires, timeout := calculateFires(oa, scene.ContactID(), scene.Session, scene.Sprint, initial)
		if initial {
			return newFires, hooks.DeleteFiresAll, timeout // TODO are we over-deleting fires for new waiting sessions?
		}
		return newFires, hooks.DeleteFiresWaits, timeout

	default:
		newFires, timeout := calculateFires(oa, scene.ContactID(), scene.Session, scene.Sprint, initial)
		if initial {
			return newFires, hooks.DeleteFiresNone, timeout
		}
		return newFires, hooks.DeleteFiresAll, timeout
	}
}

// segmentTallies gets the tally amounts which count the flow segments taken in the given sprint
func segmentTallies(sprint flows.Sprint) map[string]int64 {
	amounts := make(map[string]int64)
	for _, seg := range sprint.Segments() {
		flowID := seg.Flow().Asset().(*models.Flow).ID()
		amounts[models.FlowTallyField(flowID, models.FlowSegmentTallyScope(seg.Exit().UUID(), seg.Destination().UUID()))]++
	}
	return amounts
}

// Calculates the fires needed for the given session - returns timeout separately if this session will queue messages to
// courier so that the message can be queued with that timeout delta and courier knows that it should create the actual
// wait timeout contact fire.
func calculateFires(oa *models.OrgAssets, contactID models.ContactID, session flows.Session, sprint flows.Sprint, initial bool) ([]*models.ContactFire, time.Duration) {
	waitExpiresOn, waitTimeout, queuesToCourier := getWaitProperties(oa, sprint.Events())
	var waitTimeoutOn *time.Time
	var timeout time.Duration

	if waitTimeout != 0 {
		ton := dates.Now().Add(waitTimeout)

		// if wait timeout would be after wait expiration, don't bother creating a timeout fire or
		// returning a timeout to courier since it would never be used
		if waitExpiresOn == nil || ton.Before(*waitExpiresOn) {
			if queuesToCourier {
				timeout = waitTimeout
			} else {
				waitTimeoutOn = &ton
			}
		}
	}

	fires := make([]*models.ContactFire, 0, 3)

	if waitTimeoutOn != nil {
		fires = append(fires, models.NewFireForSession(oa.OrgID(), contactID, session.UUID(), sprint.UUID(), models.ContactFireTypeWaitTimeout, *waitTimeoutOn))
	}
	if waitExpiresOn != nil {
		fires = append(fires, models.NewFireForSession(oa.OrgID(), contactID, session.UUID(), sprint.UUID(), models.ContactFireTypeWaitExpiration, *waitExpiresOn))
	}
	if initial && session.Status() == flows.SessionStatusWaiting {
		fires = append(fires, sessionExpirationFire(oa, contactID, session))
	}

	return fires, timeout
}

// session expiration time is the creation time + 30 days + random time between 0 and 24 hours
func sessionExpirationFire(oa *models.OrgAssets, contactID models.ContactID, session flows.Session) *models.ContactFire {
	expiresOn := session.CreatedOn().Add(SessionExpires).Add(time.Duration(random.IntN(86_400)) * time.Second)

	return models.NewFireForSession(oa.OrgID(), contactID, session.UUID(), "", models.ContactFireTypeSessionExpiration, expiresOn)
}

// looks thru sprint events to figure out if we have a wait on this session and if so what is its expiration and timeout
func getWaitProperties(oa *models.OrgAssets, evts []events.Event) (*time.Time, time.Duration, bool) {
	var expiresOn *time.Time
	var timeout time.Duration
	var queuesToCourier bool

	for _, e := range evts {
		switch typed := e.(type) {
		case *events.MsgWait:
			expiresOn = &typed.ExpiresOn

			if typed.TimeoutSeconds != nil {
				timeout = time.Duration(*typed.TimeoutSeconds) * time.Second
			}
		case *events.DialWait:
			expiresOn = &typed.ExpiresOn
		case *events.MsgCreated:
			if typed.Msg.Channel() != nil {
				channel := oa.ChannelByUUID(typed.Msg.Channel().UUID)
				if channel != nil && !channel.IsAndroid() {
					queuesToCourier = true
				}
			}
		}
	}

	return expiresOn, timeout, queuesToCourier
}
