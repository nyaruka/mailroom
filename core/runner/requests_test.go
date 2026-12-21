package runner_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/requests"
	"github.com/nyaruka/goflow/flows/triggers"
	"github.com/nyaruka/mailroom/v26/core/goflow"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDoServiceRequest(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	svcs := goflow.Engine(rt).Services()
	request := requests.NewModelGenerate(assets.NewModelReference(testdb.TestLLM.UUID, "Test"), "Reverse", "Hello", 100)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	responseJSON, err := runner.DoServiceRequest(ctx, svcs, oa, jsonx.MustMarshal(request))
	require.NoError(t, err)

	response, err := requests.ReadResponse(request, responseJSON)
	require.NoError(t, err)
	assert.Nil(t, response.Error)
	assert.NotNil(t, response.Result)

	// an error from the service is part of the response
	other := requests.NewModelGenerate(assets.NewModelReference("8bf5dd75-a5c4-4c18-bc2e-7a6da1f6c8f1", "Gone"), "Reverse", "Hello", 100)
	responseJSON, err = runner.DoServiceRequest(ctx, svcs, oa, jsonx.MustMarshal(other))
	require.NoError(t, err)
	response, err = requests.ReadResponse(other, responseJSON)
	require.NoError(t, err)
	assert.Equal(t, &flows.ServiceError{Text: "no such model 8bf5dd75-a5c4-4c18-bc2e-7a6da1f6c8f1"}, response.Error)

	// whereas a request that can't be done at all is an error
	_, err = runner.DoServiceRequest(ctx, svcs, oa, []byte(`{"type": "fax"}`))
	assert.EqualError(t, err, "error reading request: unknown type: 'fax'")
}

func TestMakeServiceRequest(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	svcs := goflow.Engine(rt).Services()

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	// a request is made as a task, and its response read back
	request := requests.NewModelGenerate(assets.NewModelReference(testdb.TestLLM.UUID, "Test"), "Reverse", "Hello", 100)
	response := runner.MakeServiceRequest(ctx, svcs, oa.SessionAssets(), request)
	assert.Nil(t, response.Error)
	assert.IsType(t, &core.ModelResponse{}, response.Result)

	// as is an error
	response = runner.MakeServiceRequest(ctx, svcs, oa.SessionAssets(), requests.NewModelGenerate(assets.NewModelReference("8bf5dd75-a5c4-4c18-bc2e-7a6da1f6c8f1", "Gone"), "Reverse", "Hello", 100))
	assert.Equal(t, &flows.ServiceError{Text: "no such model 8bf5dd75-a5c4-4c18-bc2e-7a6da1f6c8f1"}, response.Error)

	// whereas a request which can't be written as a task is made directly
	unwritable := &unwritableRequest{}
	response = runner.MakeServiceRequest(ctx, svcs, oa.SessionAssets(), unwritable)
	assert.Equal(t, "made directly", response.Result)
	assert.True(t, unwritable.made)

	// and a request whose response can't be read, having been made, responds with an error rather than being made again
	response = runner.MakeServiceRequest(ctx, svcs, oa.SessionAssets(), &unreadableRequest{request})
	assert.Nil(t, response.Result)
	assert.Equal(t, "error reading response: error reading result of model_generate request: can't be read", response.Error.Text)
}

func TestRespondToRequests(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/service_requests.json")

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	// the session makes two requests before it waits, and two more after it's resumed, the second using the first's output
	testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, triggers.NewBuilder(testFlows[0].Reference()).Manual().Build())
	testsuite.ResumeSession(t, rt, oa, testdb.Ann, "hello")

	assertdb.Query(t, rt.DB, `SELECT string_agg(text, '|' ORDER BY id) FROM msgs_msg WHERE contact_id = $1 AND direction = 'O'`, testdb.Ann.ID).
		Returns("574r7 808|h3110 8y3")

	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE contact_uuid = $1`, testdb.Ann.UUID).Returns("C")
}

// a request which can't be written as JSON
type unwritableRequest struct {
	made bool
}

func (r *unwritableRequest) Type() string { return "unwritable" }

func (r *unwritableRequest) Do(context.Context, flows.Services, flows.SessionAssets) (any, error) {
	r.made = true
	return "made directly", nil
}

func (r *unwritableRequest) ReadResult(json.RawMessage) (any, error) { return nil, nil }

func (r *unwritableRequest) MarshalJSON() ([]byte, error) { return nil, errors.New("can't be written") }

// a request which is made and written as normal, but whose result can't be read back
type unreadableRequest struct {
	*requests.ModelGenerate
}

func (r *unreadableRequest) ReadResult(json.RawMessage) (any, error) {
	return nil, errors.New("can't be read")
}

func (r *unreadableRequest) MarshalJSON() ([]byte, error) { return json.Marshal(r.ModelGenerate) }

func TestCommitSuspended(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/service_requests.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	restore := runner.LeaveSuspended()
	t.Cleanup(restore)

	// a new session suspended at its first request is stored as active, is the contact's current session, and gets its
	// session expiration fire, so that it ends even if its response is lost
	scenes := testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Ann}, triggers.NewBuilder(flow.Reference()).Manual().Build())
	annSession := scenes[0].SessionUUID()

	assertdb.Query(t, rt.DB, `SELECT status, ended_on IS NULL AS not_ended, suspended_on > NOW() - INTERVAL '1 minute' AS suspended, current_flow_uuid::text FROM flows_flowsession WHERE uuid = $1`, annSession).
		Columns(map[string]any{"status": "S", "not_ended": true, "suspended": true, "current_flow_uuid": string(flow.UUID)})
	assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowrun WHERE session_uuid = $1`, annSession).Returns("A")
	assertdb.Query(t, rt.DB, `SELECT current_session_uuid::text, current_flow_uuid::text FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).
		Columns(map[string]any{"current_session_uuid": string(annSession), "current_flow_uuid": string(flow.UUID)})
	assertdb.Query(t, rt.DB, `SELECT string_agg(fire_type, '' ORDER BY fire_type) FROM contacts_contactfire WHERE contact_id = $1 AND session_uuid = $2`, testdb.Ann.ID, annSession).Returns("S")

	// and can be interrupted, which deletes that fire
	_, _, err = runner.InterruptWithLock(ctx, rt, oa, []models.ContactID{testdb.Ann.ID}, nil, flows.SessionStatusInterrupted)
	require.NoError(t, err)

	assertdb.Query(t, rt.DB, `SELECT status, ended_on IS NULL AS not_ended, suspended_on FROM flows_flowsession WHERE uuid = $1`, annSession).
		Columns(map[string]any{"status": "I", "not_ended": false, "suspended_on": nil})
	assertdb.Query(t, rt.DB, `SELECT current_session_uuid FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Returns(nil)
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM contacts_contactfire WHERE contact_id = $1`, testdb.Ann.ID).Returns(0)

	// a session which waits, with requests made, gets its wait and session expiration fires
	restore()
	scenes = testsuite.StartSessions(t, rt, oa, []*testdb.Contact{testdb.Bob}, triggers.NewBuilder(flow.Reference()).Manual().Build())
	bobSession := scenes[0].SessionUUID()

	assertdb.Query(t, rt.DB, `SELECT string_agg(fire_type, '' ORDER BY fire_type) FROM contacts_contactfire WHERE contact_id = $1`, testdb.Bob.ID).Returns("ES")
	assertdb.Query(t, rt.DB, `SELECT suspended_on FROM flows_flowsession WHERE uuid = $1`, bobSession).Returns(nil)

	// and when it's resumed and suspended again, the resumed wait's fires go but the session's expiration stays
	t.Cleanup(runner.LeaveSuspended())
	testsuite.ResumeSession(t, rt, oa, testdb.Bob, "hello")

	assertdb.Query(t, rt.DB, `SELECT status, ended_on IS NULL AS not_ended, suspended_on IS NOT NULL AS suspended FROM flows_flowsession WHERE uuid = $1`, bobSession).
		Columns(map[string]any{"status": "S", "not_ended": true, "suspended": true})
	assertdb.Query(t, rt.DB, `SELECT current_session_uuid::text FROM contacts_contact WHERE id = $1`, testdb.Bob.ID).Returns(string(bobSession))
	assertdb.Query(t, rt.DB, `SELECT string_agg(fire_type, '' ORDER BY fire_type) FROM contacts_contactfire WHERE contact_id = $1`, testdb.Bob.ID).Returns("S")
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM msgs_msg WHERE contact_id = $1 AND direction = 'O'`, testdb.Bob.ID).Returns(1)
}
