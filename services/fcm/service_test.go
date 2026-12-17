package fcm_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/httpx"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/goflow/test"
	"github.com/nyaruka/mailroom/v26/services/fcm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	tokenURL = "https://oauth2.googleapis.com/token"
	sendURL  = "https://fcm.googleapis.com/v1/projects/my-project/messages:send"
)

// creates service account credentials with a freshly generated key, since the token request has to be signed
func testCredentials(t *testing.T, projectID string) []byte {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)

	return jsonx.MustMarshal(map[string]any{
		"type":         "service_account",
		"project_id":   projectID,
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email": "fcm@my-project.iam.gserviceaccount.com",
		"token_uri":    tokenURL,
	})
}

func TestNewService(t *testing.T) {
	_, err := fcm.NewService(http.DefaultClient, nil, []byte(`{`))
	assert.ErrorContains(t, err, "error parsing credentials")

	_, err = fcm.NewService(http.DefaultClient, nil, testCredentials(t, ""))
	assert.EqualError(t, err, "credentials have no project_id")

	_, err = fcm.NewService(http.DefaultClient, nil, []byte(`{"type": "service_account", "project_id": "my-project"}`))
	assert.EqualError(t, err, "credentials have no client_email or private_key")
}

func TestSend(t *testing.T) {
	ctx := context.Background()

	mocks := httpx.WithMocks(nil, map[string][]*httpx.MockResponse{
		tokenURL: {
			httpx.NewMockResponse(200, nil, []byte(`{"access_token": "ya29.abc", "token_type": "Bearer", "expires_in": 3600}`)),
		},
		sendURL: {
			httpx.NewMockResponse(200, nil, []byte(`{"name": "projects/my-project/messages/0:123"}`)),
			httpx.NewMockResponse(404, nil, []byte(`{"error": {"code": 404, "message": "Requested entity was not found.", "status": "NOT_FOUND", "details": [{"@type": "type.googleapis.com/google.firebase.fcm.v1.FcmError", "errorCode": "UNREGISTERED"}]}}`)),
			httpx.NewMockResponse(400, nil, []byte(`{"error": {"code": 400, "message": "The registration token is not a valid FCM registration token", "status": "INVALID_ARGUMENT", "details": [{"@type": "type.googleapis.com/google.firebase.fcm.v1.FcmError", "errorCode": "INVALID_ARGUMENT"}]}}`)),
			httpx.NewMockResponse(400, nil, []byte(`{"error": {"code": 400, "message": "The registration token is not a valid FCM registration token", "status": "INVALID_ARGUMENT", "details": [{"@type": "type.googleapis.com/google.firebase.fcm.v1.FcmError", "errorCode": "INVALID_ARGUMENT"}, {"@type": "type.googleapis.com/google.rpc.BadRequest", "fieldViolations": [{"field": "message.token", "description": "The registration token is not a valid FCM registration token"}]}]}}`)),
			httpx.NewMockResponse(403, nil, []byte(`{"error": {"code": 403, "message": "SenderId mismatch", "status": "PERMISSION_DENIED", "details": [{"@type": "type.googleapis.com/google.firebase.fcm.v1.FcmError", "errorCode": "SENDER_ID_MISMATCH"}]}}`)),
			httpx.NewMockResponse(502, nil, []byte(`Bad Gateway`)),
			httpx.NewMockResponse(502, nil, []byte(strings.Repeat("x", 1000))),
			httpx.NewMockResponse(503, nil, []byte(`{"error": {"code": 503, "message": "The service is currently unavailable.", "status": "UNAVAILABLE"}}`)),
			httpx.NewMockResponse(200, nil, []byte(`{"name": "projects/my-project/messages/0:124"}`)),
			httpx.NewMockResponse(503, map[string]string{"Retry-After": "60"}, []byte(`{"error": {"code": 503, "message": "The service is currently unavailable.", "status": "UNAVAILABLE"}}`)),
		},
	})
	retries := fcm.NewRetries(time.Millisecond, time.Millisecond)
	svc, err := fcm.NewService(&http.Client{Transport: mocks}, retries, testCredentials(t, "my-project"))
	require.NoError(t, err)

	msg := &fcm.Message{
		Token:   "FCMID1",
		Android: &fcm.AndroidConfig{Priority: "high", CollapseKey: "sync"},
		Data:    map[string]string{"msg": "sync"},
	}

	err = svc.Send(ctx, msg)
	assert.NoError(t, err)

	// one token fetch, then the send authorized with it
	reqs := mocks.Requests()
	require.Len(t, reqs, 2)
	assert.Equal(t, tokenURL, reqs[0].URL.String())
	assert.Equal(t, "Bearer ya29.abc", reqs[1].Header.Get("Authorization"))

	body, err := io.ReadAll(reqs[1].Body)
	require.NoError(t, err)
	test.AssertEqualJSON(t, []byte(`{
		"message": {
			"token": "FCMID1",
			"data": {"msg": "sync"},
			"android": {"priority": "high", "collapse_key": "sync"}
		}
	}`), body)

	// the token is reused, and an unregistered token is reported as such
	err = svc.Send(ctx, msg)
	assert.ErrorIs(t, err, fcm.ErrUnregistered)
	assert.Len(t, mocks.Requests(), 3)

	// an invalid argument is only taken to mean the token is dead if the token is the field named as invalid
	err = svc.Send(ctx, msg)
	assert.EqualError(t, err, "error calling FCM: INVALID_ARGUMENT: The registration token is not a valid FCM registration token")
	err = svc.Send(ctx, msg)
	assert.ErrorIs(t, err, fcm.ErrUnregistered)

	// a token from another sender will never work for us either
	err = svc.Send(ctx, msg)
	assert.ErrorIs(t, err, fcm.ErrUnregistered)

	err = svc.Send(ctx, msg)
	assert.EqualError(t, err, "error calling FCM, got status 502: Bad Gateway")

	// an unexpected body is truncated in the error
	err = svc.Send(ctx, msg)
	assert.EqualError(t, err, "error calling FCM, got status 502: "+strings.Repeat("x", 253)+"...")

	// a transient error is retried, with the body resent
	err = svc.Send(ctx, msg)
	assert.NoError(t, err)
	reqs = mocks.Requests()
	require.Len(t, reqs, 10)
	body, err = io.ReadAll(reqs[9].Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), `"token":"FCMID1"`)

	// but not if it asks us to wait longer than we would
	err = svc.Send(ctx, msg)
	assert.EqualError(t, err, "error calling FCM: UNAVAILABLE: The service is currently unavailable.")
}

func TestShouldRetry(t *testing.T) {
	req, _ := http.NewRequest("POST", sendURL, nil)
	resp := func(status int, retryAfter string) *http.Response {
		r := &http.Response{StatusCode: status, Header: http.Header{}}
		if retryAfter != "" {
			r.Header.Set("Retry-After", retryAfter)
		}
		return r
	}

	assert.True(t, fcm.ShouldRetry(req, nil, time.Second)) // network error
	assert.True(t, fcm.ShouldRetry(req, resp(429, ""), time.Second))
	assert.True(t, fcm.ShouldRetry(req, resp(500, ""), time.Second))
	assert.True(t, fcm.ShouldRetry(req, resp(503, ""), time.Second))
	assert.True(t, fcm.ShouldRetry(req, resp(503, "1"), time.Second))
	assert.False(t, fcm.ShouldRetry(req, resp(503, "60"), time.Second))
	assert.False(t, fcm.ShouldRetry(req, resp(400, ""), time.Second))
	assert.False(t, fcm.ShouldRetry(req, resp(404, ""), time.Second))
	assert.False(t, fcm.ShouldRetry(req, resp(502, ""), time.Second))
}
