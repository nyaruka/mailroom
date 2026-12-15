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
		callStatus     models.CallStatus
		mocks          []*httpx.MockResponse
		expectedCall   models.CallStatus
		expectedHangup bool
	}{
		{ // call in progress is hung up
			callStatus:     models.CallStatusInProgress,
			mocks:          []*httpx.MockResponse{httpx.NewMockResponse(200, nil, []byte(`{}`))},
			expectedCall:   models.CallStatusFailed,
			expectedHangup: true,
		},
		{ // provider refusing to hang up doesn't stop the session expiring
			callStatus:     models.CallStatusInProgress,
			mocks:          []*httpx.MockResponse{httpx.NewMockResponse(422, nil, []byte(`{"message": "Call is not in-progress"}`))},
			expectedCall:   models.CallStatusFailed,
			expectedHangup: true,
		},
		{ // call which has already ended isn't hung up
			callStatus:     models.CallStatusCompleted,
			expectedCall:   models.CallStatusCompleted,
			expectedHangup: false,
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

		if tc.expectedHangup {
			assert.Len(t, mocks.Requests(), 1, "%d: expected hangup request", i)
		} else {
			assert.Len(t, mocks.Requests(), 0, "%d: unexpected hangup request", i)
		}

		assertdb.Query(t, rt.DB, `SELECT status FROM flows_flowsession WHERE uuid = $1`, sessionUUID).Returns("X", "%d: session status mismatch", i)
		assertdb.Query(t, rt.DB, `SELECT current_session_uuid FROM contacts_contact WHERE id = $1`, testdb.Ann.ID).Returns(nil, "%d: contact session mismatch", i)
		assertdb.Query(t, rt.DB, `SELECT status FROM ivr_call WHERE id = $1`, call.ID).Returns(string(tc.expectedCall), "%d: call status mismatch", i)
	}
}
