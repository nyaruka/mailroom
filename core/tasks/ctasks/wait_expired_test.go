package ctasks_test

import (
	"testing"

	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/httpx"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/nyaruka/mailroom/v26/services/ivr/twiml"
)

func TestWaitExpiredVoice(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	// a TwiML API channel, as other tests replace the service for Twilio channels with a mock
	channel := testdb.InsertChannel(t, rt, testdb.Org1, "TW", "TwiML", "+12065551212", []string{"tel"}, "CA", map[string]any{
		"account_sid": "AC123",
		"auth_token":  "token",
		"base_url":    "https://twiml.example.com",
	})
	_, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshChannels)
	require.NoError(t, err)

	hangupURL := "https://twiml.example.com/2010-04-01/Accounts/AC123/Calls/ext1.json"

	tcs := []struct {
		callStatus      models.CallStatus
		mocks           []*httpx.MockResponse
		expectedHangups int
		expectedCall    models.CallStatus
		expectedSession models.SessionStatus
	}{
		{ // call in progress is hung up
			callStatus:      models.CallStatusInProgress,
			mocks:           []*httpx.MockResponse{httpx.NewMockResponse(200, nil, []byte(`{}`))},
			expectedHangups: 1,
			expectedCall:    models.CallStatusFailed,
			expectedSession: models.SessionStatusExpired,
		},
		{ // provider rejecting the hangup doesn't stop the session expiring
			callStatus:      models.CallStatusInProgress,
			mocks:           []*httpx.MockResponse{httpx.NewMockResponse(422, nil, []byte(`{"message": "Call is not in-progress"}`))},
			expectedHangups: 1,
			expectedCall:    models.CallStatusFailed,
			expectedSession: models.SessionStatusExpired,
		},
		{ // errored call is still hung up, so that it's failed rather than retried
			callStatus:      models.CallStatusErrored,
			mocks:           []*httpx.MockResponse{httpx.NewMockResponse(422, nil, []byte(`{"message": "Call is not in-progress"}`))},
			expectedHangups: 1,
			expectedCall:    models.CallStatusFailed,
			expectedSession: models.SessionStatusExpired,
		},
		{ // call which has already ended isn't hung up
			callStatus:      models.CallStatusCompleted,
			expectedHangups: 0,
			expectedCall:    models.CallStatusCompleted,
			expectedSession: models.SessionStatusExpired,
		},
		{ // provider failing to hang up leaves the call and session alone, and the task is retried
			callStatus: models.CallStatusInProgress,
			mocks: []*httpx.MockResponse{
				httpx.NewMockResponse(503, nil, []byte(`unavailable`)),
				httpx.NewMockResponse(503, nil, []byte(`unavailable`)),
				httpx.NewMockResponse(503, nil, []byte(`unavailable`)),
			},
			expectedHangups: 3,
			expectedCall:    models.CallStatusInProgress,
			expectedSession: models.SessionStatusWaiting,
		},
	}

	for i, tc := range tcs {
		var mocks *httpx.MocksTransport
		rt.HTTP.Services.Transport, mocks = testsuite.MockTransport(map[string][]*httpx.MockResponse{hangupURL: tc.mocks})

		call := testdb.InsertCall(t, rt, testdb.Org1, channel, testdb.Ann)
		rt.DB.MustExec(`UPDATE ivr_call SET status = $2 WHERE id = $1`, call.ID, tc.callStatus)

		sessionUUID := testdb.InsertWaitingSession(t, rt, testdb.Org1, testdb.Ann, models.FlowTypeVoice, call, testdb.IVRFlow)
		rt.DB.MustExec(`UPDATE ivr_call SET session_uuid = $2 WHERE id = $1`, call.ID, sessionUUID)

		var sprintUUID flows.SprintUUID
		require.NoError(t, rt.DB.Get(&sprintUUID, `SELECT last_sprint_uuid FROM flows_flowsession WHERE uuid = $1`, sessionUUID))

		testsuite.QueueContactTask(t, rt, testdb.Org1, testdb.Ann, &ctasks.WaitExpired{SessionUUID: sessionUUID, SprintUUID: sprintUUID})
		testsuite.FlushTasks(t, rt)

		assert.Len(t, mocks.Requests(), tc.expectedHangups, "%d: hangup requests mismatch", i)

		// every hangup request is recorded in a channel log attached to the call
		assertdb.Query(t, rt.DB, `SELECT coalesce(cardinality(log_uuids), 0) FROM ivr_call WHERE id = $1`, call.ID).Returns(tc.expectedHangups, "%d: call logs mismatch", i)

		assertdb.Query(t, rt.DB, `SELECT status FROM ivr_call WHERE id = $1`, call.ID).Returns(string(tc.expectedCall), "%d: call status mismatch", i)
		assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Returns(string(tc.expectedSession), "%d: session status mismatch", i)
	}
}
