package models

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/lib/pq"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/envs"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/goflow"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/null/v3"
	"github.com/vinovest/sqlx"
)

type SessionStatus string

const (
	SessionStatusActive      SessionStatus = "A" // suspended, as stored before suspended had a status of its own
	SessionStatusSuspended   SessionStatus = "S" // suspended mid-sprint at a service request
	SessionStatusWaiting     SessionStatus = "W"
	SessionStatusCompleted   SessionStatus = "C"
	SessionStatusExpired     SessionStatus = "X"
	SessionStatusInterrupted SessionStatus = "I"
	SessionStatusFailed      SessionStatus = "F"
)

var sessionStatusMap = map[flows.SessionStatus]SessionStatus{
	flows.SessionStatusSuspended:   SessionStatusSuspended,
	flows.SessionStatusWaiting:     SessionStatusWaiting,
	flows.SessionStatusCompleted:   SessionStatusCompleted,
	flows.SessionStatusFailed:      SessionStatusFailed,
	flows.SessionStatusInterrupted: SessionStatusInterrupted,
	flows.SessionStatusExpired:     SessionStatusExpired,
}

// IsSuspended returns whether this is the status of a session suspended at a service request
func (s SessionStatus) IsSuspended() bool {
	return s == SessionStatusSuspended || s == SessionStatusActive
}

// Session is the mailroom type for a FlowSession
type Session struct {
	UUID            core.SessionUUID
	ContactUUID     core.ContactUUID
	SessionType     FlowType
	Status          SessionStatus
	LastSprintUUID  flows.SprintUUID
	CurrentFlowUUID assets.FlowUUID
	CallUUID        core.CallUUID
	Output          []byte
	CreatedOn       time.Time
	EndedOn         *time.Time
	SuspendedOn     *time.Time
}

// NewSession creates a db session from the passed in engine session
func NewSession(oa *OrgAssets, fs flows.Session, sprint flows.Sprint, call *Call) *Session {
	s := &Session{}
	s.UUID = fs.UUID()
	s.ContactUUID = fs.Contact().UUID()
	s.Status = sessionStatusMap[fs.Status()]
	s.LastSprintUUID = sprint.UUID()
	s.SessionType = flowTypeMapping[fs.Type()]
	s.Output = jsonx.MustMarshal(fs)
	s.CreatedOn = fs.CreatedOn()

	if call != nil {
		s.CallUUID = call.UUID()
	}

	s.setTimes()
	s.CurrentFlowUUID = currentFlowUUID(fs)

	return s
}

// sets when the session ended or suspended at a service request from its status
func (s *Session) setTimes() {
	now := time.Now()
	s.EndedOn, s.SuspendedOn = nil, nil

	switch s.Status {
	case SessionStatusWaiting:
	case SessionStatusSuspended:
		s.SuspendedOn = &now
	default:
		s.EndedOn = &now
	}
}

// CurrentRun gets the run a session is waiting in or, if it's suspended at a service request, the run making it
func CurrentRun(fs flows.Session) flows.Run {
	var current flows.Run

	switch fs.Status() {
	case flows.SessionStatusWaiting:
		for _, r := range fs.Runs() {
			if r.Status() == core.RunStatusWaiting {
				current = r
				break
			}
		}
	case flows.SessionStatusSuspended:
		// runs are in the order they were started, so the last active one is the innermost
		for _, r := range fs.Runs() {
			if r.Status() == core.RunStatusActive {
				current = r
			}
		}
	}

	if current == nil || current.Flow() == nil {
		return nil
	}
	return current
}

func currentFlowUUID(fs flows.Session) assets.FlowUUID {
	if r := CurrentRun(fs); r != nil {
		return r.FlowReference().UUID
	}
	return ""
}

// EngineSession creates a flow session for the passed in session object
func (s *Session) EngineSession(ctx context.Context, rt *runtime.Runtime, sa flows.SessionAssets, env envs.Environment, contact *core.Contact, call *core.Call) (flows.Session, error) {
	output := s.Output

	// non-voice sessions created by older versions can have a call attached which would make them unreadable without
	// one, so strip that out (TODO: remove once all such sessions have ended)
	if s.SessionType != FlowTypeVoice && call == nil && s.CallUUID != "" {
		var envelope map[string]json.RawMessage
		if err := json.Unmarshal(output, &envelope); err == nil {
			delete(envelope, "call_uuid")
			output = jsonx.MustMarshal(envelope)
		}
	}

	session, err := goflow.Engine(rt).ReadSession(sa, output, env, contact, call, assets.IgnoreMissing)
	if err != nil {
		return nil, fmt.Errorf("unable to unmarshal session: %w", err)
	}

	return session, nil
}

const sqlUpdateSessionDB = `
UPDATE flows_flowsession SET output = :output, status = :status, last_sprint_uuid = :last_sprint_uuid, ended_on = :ended_on, suspended_on = :suspended_on, current_flow_uuid = :current_flow_uuid 
 WHERE uuid = :uuid`

// Update updates the session based on the state passed in from our engine session, this also takes care of applying any event hooks
func (s *Session) Update(ctx context.Context, rt *runtime.Runtime, tx *sqlx.Tx, oa *OrgAssets, fs flows.Session, sprint flows.Sprint, contact *Contact) error {
	s.Output = jsonx.MustMarshal(fs)
	s.Status = sessionStatusMap[fs.Status()]
	s.LastSprintUUID = sprint.UUID()
	s.setTimes()
	s.CurrentFlowUUID = currentFlowUUID(fs)

	dbs := &dbSession{
		UUID:            s.UUID,
		ContactUUID:     s.ContactUUID,
		SessionType:     s.SessionType,
		Status:          s.Status,
		LastSprintUUID:  null.String(s.LastSprintUUID),
		CurrentFlowUUID: null.String(s.CurrentFlowUUID),
		CallUUID:        null.String(s.CallUUID),
		Output:          null.String(s.Output),
		CreatedOn:       s.CreatedOn,
		EndedOn:         s.EndedOn,
		SuspendedOn:     s.SuspendedOn,
	}

	// write our new session state to the db
	if _, err := tx.NamedExecContext(ctx, sqlUpdateSessionDB, dbs); err != nil {
		return fmt.Errorf("error updating session: %w", err)
	}

	return nil
}

// InsertSessions inserts sessions and their runs into the database
func InsertSessions(ctx context.Context, tx *sqlx.Tx, sessions []*Session) error {
	if len(sessions) == 0 {
		return nil
	}

	return insertDatabaseSessions(ctx, tx, sessions)
}

// IsCurrentSession returns whether the given session is the given contact's current session
func IsCurrentSession(ctx context.Context, db DBorTx, contactID ContactID, sessionUUID core.SessionUUID) (bool, error) {
	var current bool
	err := db.GetContext(ctx, &current, `SELECT EXISTS(SELECT 1 FROM contacts_contact WHERE id = $1 AND current_session_uuid = $2)`, contactID, sessionUUID)
	if err != nil {
		return false, fmt.Errorf("error checking current session of contact #%d: %w", contactID, err)
	}
	return current, nil
}

const sqlSelectSessionByUUID = `
SELECT uuid, contact_uuid, session_type, status, last_sprint_uuid, current_flow_uuid, output, created_on, ended_on, suspended_on, call_uuid
  FROM flows_flowsession fs
 WHERE uuid = $1`

// GetSessionStatus returns the status of the given session, or an empty status if it doesn't exist, and if it's
// suspended at a service request, when it suspended
func GetSessionStatus(ctx context.Context, db DBorTx, uuid core.SessionUUID) (SessionStatus, *time.Time, error) {
	var row struct {
		Status      SessionStatus `db:"status"`
		SuspendedOn *time.Time    `db:"suspended_on"`
	}
	err := db.GetContext(ctx, &row, `SELECT status, suspended_on FROM flows_flowsession WHERE uuid = $1`, uuid)
	if err == sql.ErrNoRows {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, fmt.Errorf("error selecting status of session %s: %w", uuid, err)
	}
	return row.Status, row.SuspendedOn, nil
}

// GetContactWaitingSession returns the waiting session for the passed in contact if any.
func GetContactWaitingSession(ctx context.Context, rt *runtime.Runtime, oa *OrgAssets, mc *Contact) (*Session, error) {
	return getContactSession(ctx, rt, mc, func(s SessionStatus) bool { return s == SessionStatusWaiting })
}

// GetContactSuspendedSession returns the session the passed in contact is in if it's suspended at a service request.
func GetContactSuspendedSession(ctx context.Context, rt *runtime.Runtime, oa *OrgAssets, mc *Contact) (*Session, error) {
	return getContactSession(ctx, rt, mc, SessionStatus.IsSuspended)
}

// GetContactSessionIfSuspended returns the given session of the passed in contact if it's suspended at a service
// request
func GetContactSessionIfSuspended(ctx context.Context, rt *runtime.Runtime, mc *Contact, uuid core.SessionUUID) (*Session, error) {
	session, err := getSession(ctx, rt, uuid)
	if err != nil || session == nil || session.ContactUUID != mc.UUID() || !session.Status.IsSuspended() {
		return nil, err
	}
	return session, nil
}

// gets the contact's current session if its status is one the given function accepts
func getContactSession(ctx context.Context, rt *runtime.Runtime, mc *Contact, accepts func(SessionStatus) bool) (*Session, error) {
	uuid := mc.CurrentSessionUUID()
	if uuid == "" {
		return nil, nil
	}

	session, err := getSession(ctx, rt, uuid)
	if err != nil {
		return nil, err
	}

	// shouldn't end up with a contact referencing a session that no longer exists or isn't theirs...
	if session == nil {
		slog.Error("contact current session no longer exists", "session", uuid, "contact", mc.UUID())
		return nil, nil
	}
	if session.ContactUUID != mc.UUID() {
		slog.Error("session is not a session of the contact", "session", uuid, "contact", mc.UUID())
		return nil, nil
	}
	if !accepts(session.Status) {
		return nil, nil
	}

	return session, nil
}

// gets the given session, or nil if it doesn't exist
func getSession(ctx context.Context, rt *runtime.Runtime, uuid core.SessionUUID) (*Session, error) {
	rows, err := rt.DB.QueryxContext(ctx, sqlSelectSessionByUUID, uuid)
	if err != nil {
		return nil, fmt.Errorf("error selecting session %s: %w", uuid, err)
	}
	defer rows.Close()

	if !rows.Next() {
		return nil, nil
	}

	// scan in our session
	dbs := &dbSession{}
	if err := rows.StructScan(dbs); err != nil {
		return nil, fmt.Errorf("error scanning session: %w", err)
	}

	return &Session{
		UUID:            dbs.UUID,
		ContactUUID:     dbs.ContactUUID,
		SessionType:     dbs.SessionType,
		Status:          dbs.Status,
		LastSprintUUID:  flows.SprintUUID(dbs.LastSprintUUID),
		CurrentFlowUUID: assets.FlowUUID(dbs.CurrentFlowUUID),
		CallUUID:        core.CallUUID(dbs.CallUUID),
		Output:          []byte(dbs.Output),
		CreatedOn:       dbs.CreatedOn,
		EndedOn:         dbs.EndedOn,
		SuspendedOn:     dbs.SuspendedOn,
	}, nil
}

// the old status is read from a locked subquery as RETURNING only sees the updated row
const sqlInterruptSessions = `
UPDATE flows_flowsession s
   SET status = $2, ended_on = NOW(), suspended_on = NULL, current_flow_uuid = NULL
  FROM (SELECT uuid, status FROM flows_flowsession WHERE uuid = ANY($1) AND status IN ('A', 'S', 'W') FOR UPDATE) o
 WHERE s.uuid = o.uuid
RETURNING s.uuid, o.status`

// the old status is read from a locked subquery as RETURNING only sees the updated row
const sqlInterruptSessionRuns = `
UPDATE flows_flowrun r
   SET exited_on = NOW(), status = $2, modified_on = NOW()
  FROM (SELECT id, status FROM flows_flowrun WHERE session_uuid = ANY($1) AND status IN ('A', 'W') FOR UPDATE) o
 WHERE r.id = o.id
RETURNING r.contact_id, r.flow_id, r.current_node_uuid, o.status`

const sqlInterruptSessionContacts = `
UPDATE contacts_contact 
   SET current_session_uuid = NULL, current_flow_uuid = NULL
 WHERE id = ANY($1) AND current_session_uuid = ANY($2)`

// InterruptContacts interrupts the waiting or suspended sessions for the given contacts. It's on the caller to only call
// this for contacts that have such sessions and to ensure they are batched appropriately. Returns by contact the tally amounts
// which remove the exited runs from the nodes they were at and move them to their new status, to be incremented once the
// transaction is committed, and the contacts whose sessions were suspended at a service request.
func InterruptContacts(ctx context.Context, tx *sqlx.Tx, contacts []*Contact, status flows.SessionStatus) (map[ContactID]map[string]int64, map[ContactID]bool, error) {
	dbStatus := sessionStatusMap[status]
	runStatus := RunStatus(dbStatus) // session status codes are subset of run status codes

	sessionUUIDs := make([]core.SessionUUID, len(contacts))
	contactIDs := make([]ContactID, len(contacts))
	bySession := make(map[core.SessionUUID]ContactID, len(contacts))
	for i, c := range contacts {
		sessionUUIDs[i] = c.CurrentSessionUUID()
		contactIDs[i] = c.ID()
		bySession[c.CurrentSessionUUID()] = c.ID()

		c.currentSessionUUID = ""
		c.currentFlowUUID = ""
	}

	// first update the sessions themselves
	rows, err := tx.QueryContext(ctx, sqlInterruptSessions, pq.Array(sessionUUIDs), dbStatus)
	if err != nil {
		return nil, nil, fmt.Errorf("error exiting sessions: %w", err)
	}
	defer rows.Close()

	suspended := make(map[ContactID]bool)
	for rows.Next() {
		var sessionUUID core.SessionUUID
		var oldStatus SessionStatus
		if err := rows.Scan(&sessionUUID, &oldStatus); err != nil {
			return nil, nil, fmt.Errorf("error scanning exited session: %w", err)
		}
		if oldStatus.IsSuspended() {
			suspended[bySession[sessionUUID]] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("error reading exited sessions: %w", err)
	}
	rows.Close()

	// then the runs that belong to these sessions
	tallies, err := exitSessionRuns(ctx, tx, sessionUUIDs, runStatus)
	if err != nil {
		return nil, nil, fmt.Errorf("error exiting session runs: %w", err)
	}

	// then the contacts from each session
	if _, err := tx.ExecContext(ctx, sqlInterruptSessionContacts, pq.Array(contactIDs), pq.Array(sessionUUIDs)); err != nil {
		return nil, nil, fmt.Errorf("error updating interrupted contacts: %w", err)
	}

	// finally any session related fires for these contacts
	if _, err := DeleteSessionFires(ctx, tx, contactIDs, true); err != nil {
		return nil, nil, fmt.Errorf("error deleting session contact fires: %w", err)
	}

	return tallies, suspended, nil
}

// exitSessionRuns exits the active and waiting runs of the given sessions, returning by contact the tally amounts which
// remove them from the nodes they were at and move them from their old status to the new one
func exitSessionRuns(ctx context.Context, tx *sqlx.Tx, sessionUUIDs []core.SessionUUID, status RunStatus) (map[ContactID]map[string]int64, error) {
	rows, err := tx.QueryContext(ctx, sqlInterruptSessionRuns, pq.Array(sessionUUIDs), status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	amounts := make(map[ContactID]map[string]int64)
	for rows.Next() {
		var contactID ContactID
		var flowID FlowID
		var nodeUUID null.String
		var oldStatus RunStatus
		if err := rows.Scan(&contactID, &flowID, &nodeUUID, &oldStatus); err != nil {
			return nil, err
		}
		if amounts[contactID] == nil {
			amounts[contactID] = make(map[string]int64)
		}
		if nodeUUID != "" {
			amounts[contactID][FlowTallyField(flowID, FlowNodeTallyScope(core.NodeUUID(nodeUUID)))]--
		}
		amounts[contactID][FlowTallyField(flowID, FlowStatusTallyScope(oldStatus))]--
		amounts[contactID][FlowTallyField(flowID, FlowStatusTallyScope(status))]++
	}
	return amounts, rows.Err()
}

// SessionRef is a reference to a specific session for a contact. Since it's used for some task payloads, we use short
// JSON field names
type SessionRef struct {
	UUID      core.SessionUUID `db:"session_uuid" json:"s"`
	ContactID ContactID        `db:"contact_id"   json:"c"`
}

const sqlSelectWaitingSessionsForFlow = `
SELECT DISTINCT contact_id, session_uuid FROM flows_flowrun WHERE status IN ('A', 'W') AND flow_id = $1 ORDER BY contact_id;`

// GetWaitingSessionsForFlow returns all waiting sessions for the given flow
func GetWaitingSessionsForFlow(ctx context.Context, db *sqlx.DB, flowID FlowID) ([]SessionRef, error) {
	var refs []SessionRef

	if err := db.SelectContext(ctx, &refs, sqlSelectWaitingSessionsForFlow, flowID); err != nil {
		return nil, fmt.Errorf("error selecting waiting sessions for flow #%d: %w", flowID, err)
	}

	return refs, nil
}

const sqlSelectWaitingSessionsForChannel = `
SELECT DISTINCT contact_id, session_uuid FROM ivr_call WHERE channel_id = $1 AND status = 'I' AND session_uuid IS NOT NULL ORDER BY contact_id;`

// GetWaitingSessionsForChannel returns all waiting sessions for the given channel (i.e. calls on IVR channel)
func GetWaitingSessionsForChannel(ctx context.Context, db *sqlx.DB, channelID ChannelID) ([]SessionRef, error) {
	var refs []SessionRef

	if err := db.SelectContext(ctx, &refs, sqlSelectWaitingSessionsForChannel, channelID); err != nil {
		return nil, fmt.Errorf("error selecting waiting sessions for channel %d: %w", channelID, err)
	}

	return refs, nil
}

type dbSession struct {
	UUID            core.SessionUUID `db:"uuid"`
	ContactUUID     core.ContactUUID `db:"contact_uuid"`
	SessionType     FlowType         `db:"session_type"`
	Status          SessionStatus    `db:"status"`
	LastSprintUUID  null.String      `db:"last_sprint_uuid"`
	CurrentFlowUUID null.String      `db:"current_flow_uuid"`
	CallUUID        null.String      `db:"call_uuid"`
	Output          null.String      `db:"output"`
	CreatedOn       time.Time        `db:"created_on"`
	EndedOn         *time.Time       `db:"ended_on"`
	SuspendedOn     *time.Time       `db:"suspended_on"`
}

const sqlInsertSessionDB = `
INSERT INTO
	flows_flowsession( uuid,  contact_uuid,  session_type,  status,  last_sprint_uuid,  current_flow_uuid,  output,  created_on,  ended_on,  suspended_on,  call_uuid)
               VALUES(:uuid, :contact_uuid, :session_type, :status, :last_sprint_uuid, :current_flow_uuid, :output, :created_on, :ended_on, :suspended_on, :call_uuid)`

func insertDatabaseSessions(ctx context.Context, tx *sqlx.Tx, sessions []*Session) error {
	dbss := make([]*dbSession, len(sessions))
	for i, s := range sessions {
		dbss[i] = &dbSession{
			UUID:            s.UUID,
			ContactUUID:     s.ContactUUID,
			SessionType:     s.SessionType,
			Status:          s.Status,
			LastSprintUUID:  null.String(s.LastSprintUUID),
			CurrentFlowUUID: null.String(s.CurrentFlowUUID),
			CallUUID:        null.String(s.CallUUID),
			Output:          null.String(s.Output),
			CreatedOn:       s.CreatedOn,
			EndedOn:         s.EndedOn,
			SuspendedOn:     s.SuspendedOn,
		}
	}

	if err := BulkQuery(ctx, "insert sessions", tx, sqlInsertSessionDB, dbss); err != nil {
		return fmt.Errorf("error inserting sessions: %w", err)
	}

	return nil
}
