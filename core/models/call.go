package models

import (
	"context"
	"database/sql/driver"
	"fmt"
	"log/slog"
	"time"

	"github.com/lib/pq"
	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/triggers"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/null/v3"
	"github.com/vinovest/sqlx"
)

// CallID is the type for call IDs
type CallID int

// NilCallID is the nil value for call IDs
const NilCallID = CallID(0)

// CallStatus is the type for the status of a call
type CallStatus string

// CallError is the type for the reason of an errored call
type CallError null.String

// call status constants
const (
	CallStatusPending    = CallStatus("P") // used for initial creation in database
	CallStatusQueued     = CallStatus("Q") // call can't be wired yet and is queued locally
	CallStatusWired      = CallStatus("W") // call has been requested on the IVR provider
	CallStatusInProgress = CallStatus("I") // call was answered and is in progress
	CallStatusCompleted  = CallStatus("D") // call was completed successfully
	CallStatusErrored    = CallStatus("E") // temporary failure (will be retried)
	CallStatusFailed     = CallStatus("F") // permanent failure

	CallErrorProvider  = CallError("P")
	CallErrorBusy      = CallError("B")
	CallErrorNoAnswer  = CallError("N")
	CallErrorMachine   = CallError("M")
	CallErrorSuspended = CallError("S") // never requested because the workspace is suspended

	CallMaxRetries = 3

	// CallRetryWait is our default wait to retry call requests
	CallRetryWait = time.Minute * 60

	// CallThrottleWait is our wait between throttle retries
	CallThrottleWait = time.Minute * 2
)

// Call models an IVR call
type Call struct {
	c struct {
		ID           CallID        `db:"id"`
		UUID         core.CallUUID `db:"uuid"`
		OrgID        OrgID         `db:"org_id"`
		ChannelID    ChannelID     `db:"channel_id"`
		ContactID    ContactID     `db:"contact_id"`
		ContactURNID URNID         `db:"contact_urn_id"`
		ExternalID   string        `db:"external_id"`
		Status       CallStatus    `db:"status"`
		SessionUUID  null.String   `db:"session_uuid"`
		Direction    Direction     `db:"direction"`
		StartedOn    *time.Time    `db:"started_on"`
		EndedOn      *time.Time    `db:"ended_on"`
		Duration     int           `db:"duration"`
		ErrorReason  null.String   `db:"error_reason"`
		ErrorCount   int           `db:"error_count"`
		NextAttempt  *time.Time    `db:"next_attempt"`
		Trigger      null.JSON     `db:"trigger"`
		CreatedOn    time.Time     `db:"created_on"`
		ModifiedOn   time.Time     `db:"modified_on"`
	}
}

func (c *Call) ID() CallID                    { return c.c.ID }
func (c *Call) UUID() core.CallUUID           { return c.c.UUID }
func (c *Call) ChannelID() ChannelID          { return c.c.ChannelID }
func (c *Call) OrgID() OrgID                  { return c.c.OrgID }
func (c *Call) ContactID() ContactID          { return c.c.ContactID }
func (c *Call) ContactURNID() URNID           { return c.c.ContactURNID }
func (c *Call) Direction() Direction          { return c.c.Direction }
func (c *Call) Status() CallStatus            { return c.c.Status }
func (c *Call) SessionUUID() core.SessionUUID { return core.SessionUUID(c.c.SessionUUID) }
func (c *Call) ExternalID() string            { return c.c.ExternalID }
func (c *Call) ErrorReason() CallError        { return CallError(c.c.ErrorReason) }
func (c *Call) ErrorCount() int               { return c.c.ErrorCount }
func (c *Call) NextAttempt() *time.Time       { return c.c.NextAttempt }

// IsEnded returns whether this call is over for good, so there is nothing left to hang up. Errored calls aren't, as
// they're still due to be retried.
func (c *Call) IsEnded() bool {
	return c.c.Status == CallStatusCompleted || c.c.Status == CallStatusFailed
}

func (c *Call) EngineTrigger(oa *OrgAssets) (flows.Trigger, error) {
	trigger, err := triggers.Read(oa.SessionAssets(), c.c.Trigger, assets.IgnoreMissing)
	if err != nil {
		return nil, fmt.Errorf("error reading call trigger: %w", err)
	}

	return trigger, nil
}

// NewIncomingCall creates a new incoming IVR call
func NewIncomingCall(orgID OrgID, ch *Channel, contact *Contact, urnID URNID, externalID string) *Call {
	call := &Call{}
	c := &call.c
	c.UUID = core.NewCallUUID()
	c.OrgID = orgID
	c.ChannelID = ch.ID()
	c.ContactID = contact.ID()
	c.ContactURNID = urnID
	c.Direction = DirectionIn
	c.Status = CallStatusInProgress
	c.ExternalID = externalID
	c.CreatedOn = dates.Now()
	return call
}

// NewOutgoingCall creates a new outgoing IVR call
func NewOutgoingCall(orgID OrgID, ch *Channel, contact *Contact, urnID URNID, trigger flows.Trigger) *Call {
	call := &Call{}
	c := &call.c
	c.UUID = core.NewCallUUID()
	c.OrgID = orgID
	c.ChannelID = ch.ID()
	c.ContactID = contact.ID()
	c.ContactURNID = urnID
	c.Direction = DirectionOut
	c.Status = CallStatusPending
	c.Trigger = null.JSON(jsonx.MustMarshal(trigger))
	c.CreatedOn = dates.Now()
	return call
}

const sqlInsertCall = `
INSERT INTO ivr_call( uuid,  org_id,  channel_id,  contact_id,  contact_urn_id, created_on, modified_on,  external_id,  status,  direction,  trigger, duration, error_count)
              VALUES(:uuid, :org_id, :channel_id, :contact_id, :contact_urn_id, :created_on, NOW(),       :external_id, :status, :direction, :trigger, 0,        0)
  RETURNING id, modified_on;`

// InsertCalls creates a new IVR call for the passed in org, channel and contact, inserting it
func InsertCalls(ctx context.Context, db DBorTx, calls []*Call) error {
	is := make([]any, len(calls))
	for i, c := range calls {
		is[i] = &c.c
	}

	return BulkQueryBatches(ctx, "inserted IVR calls", db, sqlInsertCall, 1000, is)
}

// CallTallies gets the tally amounts by field which count the given calls by their org, channel, direction and the UTC
// day they were created on
func CallTallies(calls []*Call) map[string]int64 {
	amounts := make(map[string]int64)
	for _, c := range calls {
		dir := c.tallyDirection()
		amounts[ChannelTallyField(c.ChannelID(), "calls:"+dir, c.c.CreatedOn)]++
		amounts[TallyField(c.OrgID(), TallyCalls+"/"+dir, c.c.CreatedOn)]++
	}
	return amounts
}

// CallMinsTallies gets the tally amounts which add the minutes of the given call's duration, rounded up, which its
// duration has gained since it was the given previous duration, by its org, channel and direction. The minutes are
// tallied on the UTC day the call was created on so that they're on the same day as the call is counted.
func CallMinsTallies(c *Call, prevDuration int) map[string]int64 {
	mins := durationMins(c.c.Duration) - durationMins(prevDuration)
	if mins <= 0 {
		return nil
	}
	dir := c.tallyDirection()
	return map[string]int64{
		ChannelTallyField(c.ChannelID(), "callmins:"+dir, c.c.CreatedOn): mins,
		TallyField(c.OrgID(), TallyCalls+"/mins:"+dir, c.c.CreatedOn):    mins,
	}
}

// IncrementCallMinsTallies increments the tallies which add up the minutes of the given call whose duration has been
// updated from the given previous one, logging rather than failing on errors since the call has already been written
func IncrementCallMinsTallies(ctx context.Context, rt *runtime.Runtime, c *Call, prevDuration int) {
	amounts := CallMinsTallies(c, prevDuration)
	if len(amounts) == 0 {
		return
	}

	vc := rt.VK.Get()
	defer vc.Close()

	if err := rt.Tallies.Increment(context.WithoutCancel(ctx), vc, amounts); err != nil {
		slog.Error("error incrementing call minutes tallies", "error", err, "org_id", c.OrgID(), "call_id", c.ID())
	}
}

func (c *Call) tallyDirection() string {
	if c.Direction() == DirectionIn {
		return "in"
	}
	return "out"
}

// durationMins converts a call duration in seconds to minutes, rounding up as providers usually bill
func durationMins(secs int) int64 {
	return (int64(secs) + 59) / 60
}

// IncrementCallTallies increments the tallies which count the given inserted calls of an org, logging rather than
// failing on errors since the calls have already been written
func IncrementCallTallies(ctx context.Context, rt *runtime.Runtime, orgID OrgID, calls []*Call) {
	vc := rt.VK.Get()
	defer vc.Close()

	// the calls exist whatever has since happened to the request or task which created them
	ctx = context.WithoutCancel(ctx)

	if err := rt.Tallies.Increment(ctx, vc, CallTallies(calls)); err != nil {
		slog.Error("error incrementing call tallies", "error", err, "org_id", orgID)
	}
}

const sqlSelectCallByUUID = `
SELECT
    id,
    uuid,
    org_id,
    created_on,
    modified_on,
    external_id,
    status,
    direction,
    started_on,
    ended_on,
    duration,
    error_reason,
    error_count,
    next_attempt,
    channel_id,
    contact_id,
    contact_urn_id,
    session_uuid,
    trigger
           FROM ivr_call
          WHERE org_id = $1 AND uuid = $2`

// GetCallByUUID loads a call by its UUID
func GetCallByUUID(ctx context.Context, db DBorTx, orgID OrgID, uuid core.CallUUID) (*Call, error) {
	c := &Call{}
	if err := db.GetContext(ctx, &c.c, sqlSelectCallByUUID, orgID, uuid); err != nil {
		return nil, fmt.Errorf("error loading call %s: %w", uuid, err)
	}
	return c, nil
}

const sqlSelectCallByExternalID = `
SELECT
    id,
    uuid,
    org_id,
    created_on,
    modified_on,
    external_id,
    status,
    direction,
    started_on,
    ended_on,
    duration,
    error_reason,
    error_count,
    next_attempt,
    channel_id,
    contact_id,
    contact_urn_id,
    session_uuid,
    trigger
           FROM ivr_call
          WHERE channel_id = $1 AND external_id = $2
       ORDER BY id DESC
          LIMIT 1`

// GetCallByExternalID loads a call by its external ID
func GetCallByExternalID(ctx context.Context, db DBorTx, channelID ChannelID, externalID string) (*Call, error) {
	c := &Call{}
	if err := db.GetContext(ctx, &c.c, sqlSelectCallByExternalID, channelID, externalID); err != nil {
		return nil, fmt.Errorf("error loading call with external id: %s: %w", externalID, err)
	}
	return c, nil
}

const sqlSelectRetryCalls = `
SELECT
    cc.id,
	cc.uuid,
	cc.org_id,
    cc.created_on,
    cc.modified_on,
    cc.external_id,
    cc.status,
    cc.direction,
    cc.started_on,
    cc.ended_on,
    cc.duration,
    cc.error_reason,
    cc.error_count,
    cc.next_attempt,
    cc.channel_id,
    cc.contact_id,
    cc.contact_urn_id,
    cc.session_uuid,
	cc.trigger
           FROM ivr_call as cc
          WHERE cc.status IN ('Q', 'E') AND next_attempt < NOW()
       ORDER BY cc.next_attempt ASC
          LIMIT $1`

// LoadCallsToRetry returns up to limit calls that need to be retried
func LoadCallsToRetry(ctx context.Context, db *sqlx.DB, limit int) ([]*Call, error) {
	rows, err := db.QueryxContext(ctx, sqlSelectRetryCalls, limit)
	if err != nil {
		return nil, fmt.Errorf("error selecting calls to retry: %w", err)
	}
	defer rows.Close()

	calls := make([]*Call, 0, 10)
	for rows.Next() {
		c := &Call{}
		err = rows.StructScan(&c.c)
		if err != nil {
			return nil, fmt.Errorf("error scanning call: %w", err)
		}
		calls = append(calls, c)
	}

	return calls, nil
}

// UpdateExternalID updates the external id on the passed in channel session
func (c *Call) UpdateExternalID(ctx context.Context, db DBorTx, id string) error {
	c.c.ExternalID = id
	c.c.Status = CallStatusWired

	_, err := db.ExecContext(ctx, `UPDATE ivr_call SET external_id = $2, status = $3, modified_on = NOW() WHERE id = $1`, c.c.ID, c.c.ExternalID, c.c.Status)
	if err != nil {
		return fmt.Errorf("error updating external id to: %s for call: %d: %w", c.c.ExternalID, c.c.ID, err)
	}

	return nil
}

// SetInProgress sets the status of this call to IN_PROGRESS and records the session UUID and started time
func (c *Call) SetInProgress(ctx context.Context, db DBorTx, sessionUUID core.SessionUUID, now time.Time) error {
	c.c.Status = CallStatusInProgress
	c.c.SessionUUID = null.String(sessionUUID)
	c.c.StartedOn = &now

	_, err := db.ExecContext(ctx, `UPDATE ivr_call SET status = $2, session_uuid = $3, started_on = $4, modified_on = NOW() WHERE id = $1`, c.c.ID, c.c.Status, c.c.SessionUUID, c.c.StartedOn)
	if err != nil {
		return fmt.Errorf("error marking call as started: %w", err)
	}

	return nil
}

// SetErrored sets the status of this call to ERRORED and schedules a retry if appropriate
func (c *Call) SetErrored(ctx context.Context, db DBorTx, now time.Time, retryWait *time.Duration, errorReason CallError) error {
	c.c.Status = CallStatusErrored
	c.c.ErrorReason = null.String(errorReason)
	c.c.EndedOn = &now

	if c.c.ErrorCount < CallMaxRetries && retryWait != nil {
		c.c.ErrorCount++
		next := now.Add(*retryWait)
		c.c.NextAttempt = &next
	} else {
		c.c.Status = CallStatusFailed
		c.c.NextAttempt = nil
	}

	_, err := db.ExecContext(ctx,
		`UPDATE ivr_call SET status = $2, ended_on = $3, error_reason = $4, error_count = $5, next_attempt = $6, modified_on = NOW() WHERE id = $1`,
		c.c.ID, c.c.Status, c.c.EndedOn, c.c.ErrorReason, c.c.ErrorCount, c.c.NextAttempt,
	)

	if err != nil {
		return fmt.Errorf("error marking call as errored: %w", err)
	}

	return nil
}

// SetFailed sets this call to be failed, updating status and ended time
func (c *Call) SetFailed(ctx context.Context, db DBorTx) error {
	now := dates.Now()

	c.c.Status = CallStatusFailed
	c.c.EndedOn = &now

	_, err := db.ExecContext(ctx, `UPDATE ivr_call SET status = $2, ended_on = $3, modified_on = NOW() WHERE id = $1`, c.c.ID, c.c.Status, c.c.EndedOn)
	if err != nil {
		return fmt.Errorf("error setting call #%d failed: %w", c.c.ID, err)
	}

	return nil
}

// SetFailedWithReason sets this call to be failed with the given error reason, updating status and ended time
func (c *Call) SetFailedWithReason(ctx context.Context, db DBorTx, reason CallError) error {
	now := dates.Now()

	c.c.Status = CallStatusFailed
	c.c.EndedOn = &now
	c.c.ErrorReason = null.String(reason)
	c.c.NextAttempt = nil

	_, err := db.ExecContext(ctx,
		`UPDATE ivr_call SET status = $2, ended_on = $3, error_reason = $4, next_attempt = NULL, modified_on = NOW() WHERE id = $1`,
		c.c.ID, c.c.Status, c.c.EndedOn, c.c.ErrorReason,
	)
	if err != nil {
		return fmt.Errorf("error setting call #%d failed: %w", c.c.ID, err)
	}

	return nil
}

// SetThrottled updates the status for this call to be queued, to be retried in a minute
func (c *Call) SetThrottled(ctx context.Context, db DBorTx) error {
	next := dates.Now().Add(CallThrottleWait)

	c.c.Status = CallStatusQueued
	c.c.NextAttempt = &next

	_, err := db.ExecContext(ctx, `UPDATE ivr_call SET status = $2, next_attempt = $3, modified_on = NOW() WHERE id = $1`, c.c.ID, c.c.Status, c.c.NextAttempt)
	if err != nil {
		return fmt.Errorf("error setting call #%d throttled: %w", c.c.ID, err)
	}

	return nil
}

// UpdateStatus updates the status for this call
func (c *Call) UpdateStatus(ctx context.Context, db DBorTx, status CallStatus) error {
	c.c.Status = status

	_, err := db.ExecContext(ctx, `UPDATE ivr_call SET status = $2, modified_on = NOW() WHERE id = $1`, c.c.ID, c.c.Status)
	if err != nil {
		return fmt.Errorf("error updating status for call: %d: %w", c.c.ID, err)
	}

	return nil
}

// the previous duration is read under a row lock so that concurrent updates each see what the other wrote, and the
// duration never goes backwards
const sqlUpdateCallStatusAndDuration = `
   UPDATE ivr_call c
      SET status = $2, duration = GREATEST(c.duration, $3), ended_on = $4, modified_on = NOW()
     FROM (SELECT id, duration FROM ivr_call WHERE id = $1 FOR UPDATE) prev
    WHERE c.id = prev.id
RETURNING prev.duration AS prev, c.duration AS new`

// UpdateStatusAndDuration updates the status and duration of this call, returning its previous duration as stored
func (c *Call) UpdateStatusAndDuration(ctx context.Context, db DBorTx, status CallStatus, duration int, now time.Time) (int, error) {
	var r struct {
		Prev int `db:"prev"`
		New  int `db:"new"`
	}
	if err := db.GetContext(ctx, &r, sqlUpdateCallStatusAndDuration, c.c.ID, status, duration, now); err != nil {
		return 0, fmt.Errorf("error updating status and duration for call: %d: %w", c.c.ID, err)
	}

	c.c.Status = status
	c.c.Duration = r.New
	c.c.EndedOn = &now
	return r.Prev, nil
}

func (c *Call) AttachLog(ctx context.Context, db DBorTx, clog *ChannelLog) error {
	_, err := db.ExecContext(ctx, `UPDATE ivr_call SET log_uuids = array_append(log_uuids, $2) WHERE id = $1`, c.c.ID, clog.UUID)
	if err != nil {
		return fmt.Errorf("error attaching log to call: %w", err)
	}
	return nil
}

// ActiveCallCount returns the number of ongoing calls for the passed in channel
func ActiveCallCount(ctx context.Context, db DBorTx, id ChannelID) (int, error) {
	count := 0
	err := db.GetContext(ctx, &count, `SELECT count(*) FROM ivr_call WHERE channel_id = $1 AND (status = 'W' OR status = 'I')`, id)
	if err != nil {
		return 0, fmt.Errorf("unable to select active call count: %w", err)
	}
	return count, nil
}

func (i *CallID) Scan(value any) error         { return null.ScanInt(value, i) }
func (i CallID) Value() (driver.Value, error)  { return null.IntValue(i) }
func (i *CallID) UnmarshalJSON(b []byte) error { return null.UnmarshalInt(b, i) }
func (i CallID) MarshalJSON() ([]byte, error)  { return null.MarshalInt(i) }

const sqlSelectOutgoingCallByURN = `
SELECT
    c.id,
    c.uuid,
    c.org_id,
    c.created_on,
    c.modified_on,
    c.external_id,
    c.status,
    c.direction,
    c.started_on,
    c.ended_on,
    c.duration,
    c.error_reason,
    c.error_count,
    c.next_attempt,
    c.channel_id,
    c.contact_id,
    c.contact_urn_id,
    c.session_uuid,
    c.trigger
           FROM ivr_call c
           JOIN contacts_contacturn u ON u.id = c.contact_urn_id
          WHERE c.channel_id = $1 AND u.identity = $2 AND c.direction = 'O' AND c.status = ANY($3)
       ORDER BY c.id DESC
          LIMIT 1`

// GetOutgoingCallByURN loads the newest outgoing call on a channel to the given URN that has one of the given
// statuses. It's for providers whose callbacks don't always identify the call they're for, and is a guess when
// there's more than one such call: an older one that the provider never reports on stays wired, and so keeps
// counting towards the channel's concurrent calls.
func GetOutgoingCallByURN(ctx context.Context, db DBorTx, channelID ChannelID, urn urns.URN, statuses []CallStatus) (*Call, error) {
	c := &Call{}
	if err := db.GetContext(ctx, &c.c, sqlSelectOutgoingCallByURN, channelID, string(urn.Identity()), pq.Array(statuses)); err != nil {
		return nil, fmt.Errorf("error loading call to %s: %w", urn.Identity(), err)
	}
	return c, nil
}
