package models

import (
	"context"
	"fmt"
	"time"

	"github.com/lib/pq"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/null/v3"
	"github.com/vinovest/sqlx"
)

type FlowRunID int64

const NilFlowRunID = FlowRunID(0)

type RunStatus string

const (
	RunStatusActive      RunStatus = "A"
	RunStatusWaiting     RunStatus = "W"
	RunStatusCompleted   RunStatus = "C"
	RunStatusExpired     RunStatus = "X"
	RunStatusInterrupted RunStatus = "I"
	RunStatusFailed      RunStatus = "F"
)

var runStatusMap = map[core.RunStatus]RunStatus{
	core.RunStatusActive:    RunStatusActive,
	core.RunStatusWaiting:   RunStatusWaiting,
	core.RunStatusCompleted: RunStatusCompleted,
	core.RunStatusExpired:   RunStatusExpired,
	core.RunStatusFailed:    RunStatusFailed,
}

// FlowRun is the type for a run of a flow
type FlowRun struct {
	ID              FlowRunID        `db:"id"`
	UUID            core.RunUUID     `db:"uuid"`
	Status          RunStatus        `db:"status"`
	CreatedOn       time.Time        `db:"created_on"`
	ModifiedOn      time.Time        `db:"modified_on"`
	ExitedOn        *time.Time       `db:"exited_on"`
	Responded       bool             `db:"responded"`
	Results         string           `db:"results"`
	PathNodes       pq.StringArray   `db:"path_nodes"`
	PathTimes       pq.GenericArray  `db:"path_times"`
	CurrentNodeUUID null.String      `db:"current_node_uuid"`
	ContactID       ContactID        `db:"contact_id"`
	FlowID          FlowID           `db:"flow_id"`
	OrgID           OrgID            `db:"org_id"`
	SessionUUID     core.SessionUUID `db:"session_uuid"`
	StartID         StartID          `db:"start_id"`
}

// NewRun creates a flow run we can save to the database
func NewRun(oa *OrgAssets, fs flows.Session, fr flows.Run) *FlowRun {
	// build our path elements
	pathNodes := make(pq.StringArray, len(fr.Path()))
	pathTimes := make([]time.Time, len(fr.Path()))
	for i, p := range fr.Path() {
		pathNodes[i] = string(p.NodeUUID())
		pathTimes[i] = p.ArrivedOn()
	}

	// it's possible to resume a session with previous runs in now deleted flows - we don't need flow ID to update such runs
	var flowID FlowID
	if fr.Flow() != nil {
		flowID = fr.Flow().Asset().(*Flow).ID()
	}

	r := &FlowRun{
		UUID:        fr.UUID(),
		Status:      runStatusMap[fr.Status()],
		CreatedOn:   fr.CreatedOn(),
		ExitedOn:    fr.ExitedOn(),
		ModifiedOn:  fr.ModifiedOn(),
		ContactID:   ContactID(fr.Contact().ID()),
		FlowID:      flowID,
		OrgID:       oa.OrgID(),
		SessionUUID: fs.UUID(),
		StartID:     NilStartID,
		PathNodes:   pathNodes,
		PathTimes:   pq.GenericArray{A: pathTimes},
		Results:     string(jsonx.MustMarshal(fr.Results())),
		Responded:   fr.HadInput(),
	}

	if node := RunCurrentNode(fr); node != "" {
		r.CurrentNodeUUID = null.String(node)
	}

	return r
}

// RunCurrentNode returns the node which the given run is at, if it's active or waiting
func RunCurrentNode(fr flows.Run) core.NodeUUID {
	path := fr.Path()
	if len(path) > 0 && (fr.Status() == core.RunStatusActive || fr.Status() == core.RunStatusWaiting) {
		return path[len(path)-1].NodeUUID()
	}
	return ""
}

// FlowNodeTallies gets the tally amounts which move each of the given runs from the node it was at before a sprint, if
// any, to the node it's at now, if any
func FlowNodeTallies(runs []flows.Run, priorNodes map[core.RunUUID]core.NodeUUID) map[string]int64 {
	amounts := make(map[string]int64)
	for _, fr := range runs {
		if fr.Flow() == nil {
			continue // flow has since been deleted along with its tallies
		}
		flowID := fr.Flow().Asset().(*Flow).ID()

		if prior := priorNodes[fr.UUID()]; prior != "" {
			amounts[FlowTallyField(flowID, FlowNodeTallyScope(prior))]--
		}
		if node := RunCurrentNode(fr); node != "" {
			amounts[FlowTallyField(flowID, FlowNodeTallyScope(node))]++
		}
	}

	for field, amount := range amounts {
		if amount == 0 {
			delete(amounts, field)
		}
	}
	return amounts
}

// FlowRunTallies gets the tally amounts which move each of the given runs from the status it had before a sprint to
// the status it has now, or if it didn't exist before the sprint, count it in its status and in the runs started on its
// UTC day
func FlowRunTallies(runs []flows.Run, priorStatuses map[core.RunUUID]core.RunStatus) map[string]int64 {
	amounts := make(map[string]int64)
	for _, fr := range runs {
		if fr.Flow() == nil {
			continue // flow has since been deleted along with its tallies
		}
		flowID := fr.Flow().Asset().(*Flow).ID()

		prior, existed := priorStatuses[fr.UUID()]
		if existed && prior == fr.Status() {
			continue
		}
		if existed {
			amounts[FlowTallyField(flowID, FlowStatusTallyScope(runStatusMap[prior]))]--
		} else {
			amounts[FlowTallyField(flowID, flowRunsStartedScope+fr.CreatedOn().UTC().Format(time.DateOnly))]++
		}
		amounts[FlowTallyField(flowID, FlowStatusTallyScope(runStatusMap[fr.Status()]))]++
	}
	return amounts
}

const sqlInsertRun = `
INSERT INTO
flows_flowrun(uuid, created_on, modified_on, exited_on, status, responded, results, path_nodes, path_times,
	          current_node_uuid, contact_id, flow_id, org_id, session_uuid, start_id)
	   VALUES(:uuid, :created_on, NOW(), :exited_on, :status, :responded, :results, :path_nodes, :path_times,
	          :current_node_uuid, :contact_id, :flow_id, :org_id, :session_uuid, :start_id)
RETURNING id
`

func InsertRuns(ctx context.Context, tx *sqlx.Tx, runs []*FlowRun) error {
	if err := BulkQuery(ctx, "insert runs", tx, sqlInsertRun, runs); err != nil {
		return fmt.Errorf("error inserting runs: %w", err)
	}
	return nil
}

const sqlUpdateRun = `
UPDATE
	flows_flowrun fr
SET
	status = r.status,
	exited_on = r.exited_on,
	responded = r.responded,
	results = r.results,
	path_nodes = r.path_nodes,
	path_times = r.path_times,
	current_node_uuid = r.current_node_uuid,
	modified_on = NOW()
FROM (
	VALUES(:uuid::uuid, :status, :exited_on::timestamptz, :responded::bool, :results, :path_nodes::uuid[], :path_times::timestamptz[], :current_node_uuid::uuid)
) AS
	r(uuid, status, exited_on, responded, results, path_nodes, path_times, current_node_uuid)
WHERE
	fr.uuid = r.uuid`

func UpdateRuns(ctx context.Context, tx *sqlx.Tx, runs []*FlowRun) error {
	if err := BulkQuery(ctx, "update runs", tx, sqlUpdateRun, runs); err != nil {
		return fmt.Errorf("error updating runs: %w", err)
	}
	return nil
}

const sqlSelectContactFlowHistory = `
SELECT contact_id, ARRAY_AGG(DISTINCT flow_id ORDER BY flow_id) FROM flows_flowrun WHERE contact_id = ANY($1) GROUP BY contact_id`

// GetContactFlowHistory returns the distinct flow IDs that each contact has run, keyed by contact ID.
func GetContactFlowHistory(ctx context.Context, db *sqlx.DB, contactIDs []ContactID) (map[ContactID][]FlowID, error) {
	result := make(map[ContactID][]FlowID, len(contactIDs))
	if len(contactIDs) == 0 {
		return result, nil
	}

	rows, err := db.QueryContext(ctx, sqlSelectContactFlowHistory, pq.Array(contactIDs))
	if err != nil {
		return nil, fmt.Errorf("error querying flow history: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var contactID ContactID
		var flowIDs pq.Int64Array
		if err := rows.Scan(&contactID, &flowIDs); err != nil {
			return nil, fmt.Errorf("error scanning flow history: %w", err)
		}
		ids := make([]FlowID, len(flowIDs))
		for i, id := range flowIDs {
			ids[i] = FlowID(id)
		}
		result[contactID] = ids
	}

	return result, rows.Err()
}

type RunReference struct {
	UUID core.RunUUID
	Flow *assets.FlowReference
}

const sqlSelectActiveAndWaitingRuns = `
    SELECT r.session_uuid, r.uuid AS uuid, f.uuid AS flow_uuid, f.name AS flow_name
      FROM flows_flowrun r
INNER JOIN flows_flow f ON f.id = r.flow_id
     WHERE session_uuid = ANY($1) AND status IN ('A', 'W')
	 ORDER BY r.id`

// GetActiveAndWaitingRuns gets references to the active/waiting runs for the given sessions
func GetActiveAndWaitingRuns(ctx context.Context, rt *runtime.Runtime, sessionUUIDs []core.SessionUUID) (map[core.SessionUUID][]*RunReference, error) {
	type envelope struct {
		SessionUUID core.SessionUUID `db:"session_uuid"`
		UUID        core.RunUUID     `db:"uuid"`
		FlowUUID    assets.FlowUUID  `db:"flow_uuid"`
		FlowName    string           `db:"flow_name"`
	}

	var all []*envelope

	if err := rt.DB.SelectContext(ctx, &all, sqlSelectActiveAndWaitingRuns, pq.Array(sessionUUIDs)); err != nil {
		return nil, fmt.Errorf("error fetching ongoing runs: %w", err)
	}

	runRefs := make(map[core.SessionUUID][]*RunReference, len(sessionUUIDs))
	for _, r := range all {
		runRefs[r.SessionUUID] = append(runRefs[r.SessionUUID], &RunReference{UUID: r.UUID, Flow: assets.NewFlowReference(r.FlowUUID, r.FlowName)})
	}

	return runRefs, nil
}
