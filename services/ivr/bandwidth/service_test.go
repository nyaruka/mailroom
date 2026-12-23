package bandwidth_test

import (
	"encoding/xml"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/httpx"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/gocommon/uuids"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/core/hints"
	"github.com/nyaruka/goflow/envs"
	"github.com/nyaruka/mailroom/v26/core/ivr"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/services/ivr/bandwidth"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResponseForSprint(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	urn := urns.URN("tel:+12065550103")
	expiresOn := time.Now().Add(time.Hour)
	channelRef := assets.NewChannelReference(assets.ChannelUUID(uuids.NewV4()), "Bandwidth Channel")
	env := envs.NewBuilder().WithAllowedLanguages("eng", "spa").WithDefaultCountry("US").Build()

	resumeURL := "http://temba.io/resume?session=1"

	// set our attachment domain for testing
	rt.Config.AttachmentDomain = "mailroom.io"
	defer func() { rt.Config.AttachmentDomain = "" }()

	tcs := []struct {
		events   []events.Event
		expected string
	}{
		{
			// ivr msg, no text language specified
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "Hi there", "", ""), ""),
			},
			expected: `<Response><SpeakSentence locale="en_US">Hi there</SpeakSentence><Hangup></Hangup></Response>`,
		},
		{
			// ivr msg, supported text language specified
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "Hi there", "", "eng-GB"), ""),
			},
			expected: `<Response><SpeakSentence locale="en_GB">Hi there</SpeakSentence><Hangup></Hangup></Response>`,
		},
		{
			// ivr msg, unsupported text language specified
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "Amakuru", "", "kin"), ""),
			},
			expected: `<Response><SpeakSentence locale="en_US">Amakuru</SpeakSentence><Hangup></Hangup></Response>`,
		},
		{
			// ivr msg with audio attachment, text language ignored
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "Hi there", "/recordings/foo.wav", "eng-US"), ""),
			},
			expected: `<Response><PlayAudio>https://mailroom.io/recordings/foo.wav</PlayAudio><Hangup></Hangup></Response>`,
		},
		{
			// 2 ivr msgs
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "hello world", "", ""), ""),
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "goodbye", "", ""), ""),
			},
			expected: `<Response><SpeakSentence locale="en_US">hello world</SpeakSentence><SpeakSentence locale="en_US">goodbye</SpeakSentence><Hangup></Hangup></Response>`,
		},
		{
			// ivr msg followed by wait for digits
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "enter a number", "", ""), ""),
				events.NewMsgWait(nil, expiresOn, hints.NewFixedDigits(1)),
			},
			expected: `<Response><Gather maxDigits="1" interDigitTimeout="30" gatherUrl="http://temba.io/resume?session=1&amp;wait_type=gather"><SpeakSentence locale="en_US">enter a number</SpeakSentence></Gather><Redirect redirectUrl="http://temba.io/resume?session=1&amp;wait_type=gather&amp;timeout=true"></Redirect></Response>`,
		},
		{
			// ivr msg followed by wait for terminated digits
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "enter a number, then press #", "", ""), ""),
				events.NewMsgWait(nil, expiresOn, hints.NewTerminatedDigits("#")),
			},
			expected: `<Response><Gather terminatingDigits="#" interDigitTimeout="30" gatherUrl="http://temba.io/resume?session=1&amp;wait_type=gather"><SpeakSentence locale="en_US">enter a number, then press #</SpeakSentence></Gather><Redirect redirectUrl="http://temba.io/resume?session=1&amp;wait_type=gather&amp;timeout=true"></Redirect></Response>`,
		},
		{
			// ivr msg followed by wait for recording
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "say something", "", ""), ""),
				events.NewMsgWait(nil, expiresOn, hints.NewAudio()),
			},
			expected: `<Response><SpeakSentence locale="en_US">say something</SpeakSentence><Record recordCompleteUrl="http://temba.io/resume?session=1&amp;wait_type=record" maxDuration="600"></Record><Redirect redirectUrl="http://temba.io/resume?session=1&amp;wait_type=record&amp;empty=true"></Redirect></Response>`,
		},
		{
			// dial wait
			events: []events.Event{
				events.NewDialWait(urns.URN(`tel:+12345550100`), 60, 7200, expiresOn),
			},
			expected: `<Response><Transfer transferCompleteUrl="http://temba.io/resume?session=1&amp;wait_type=dial" callTimeout="60" timeLimit="7200"><PhoneNumber>+12345550100</PhoneNumber></Transfer></Response>`,
		},
	}

	for i, tc := range tcs {
		response, err := bandwidth.ResponseForSprint(rt, env, urn, resumeURL, tc.events, false)
		assert.NoError(t, err, "%d: unexpected error")
		assert.Equal(t, xml.Header+tc.expected, response, "%d: unexpected response", i)
	}
}

func TestDownloadMedia(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	bwChannel := testdb.InsertChannel(t, rt, testdb.Org1, "BW", "Bandwidth", "123", []string{"tel"}, "CASR",
		map[string]any{"username": "user", "password": "pass", "voice_application_id": "app-id", "account_id": "acc-id"})

	oa := testdb.Org1.Load(t, rt)
	ch := oa.ChannelByUUID(bwChannel.UUID)

	client, mocks := testsuite.MockedHTTP(map[string][]*httpx.MockResponse{
		"https://voice.bandwidth.com/recordings/foo.wav": {
			httpx.NewMockResponse(200, nil, []byte(`AUDIO`)),
		},
	})

	svc, err := bandwidth.NewServiceFromChannel(client, ch)
	require.NoError(t, err)

	resp, err := svc.DownloadMedia(t.Context(), "https://voice.bandwidth.com/recordings/foo.wav")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, 200, resp.StatusCode)
	body, _ := io.ReadAll(resp.Body)
	assert.Equal(t, []byte(`AUDIO`), body)

	// the download has to go via the service's own client, not http.DefaultClient
	require.Len(t, mocks.Requests(), 1)
	username, password, _ := mocks.Requests()[0].BasicAuth()
	assert.Equal(t, "user", username)
	assert.Equal(t, "pass", password)
}

func TestRedactValues(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	bwChannel := testdb.InsertChannel(t, rt, testdb.Org1, "BW", "Bandwidth", "123", []string{"tel"}, "CASR",
		map[string]any{"username": "user", "password": "pass", "voice_application_id": "app-id", "account_id": "acc-id"})

	oa := testdb.Org1.Load(t, rt)
	ch := oa.ChannelByUUID(bwChannel.UUID)
	svc, _ := ivr.GetService(http.DefaultClient, ch)

	assert.Equal(t, []string{"dXNlcjpwYXNz", "pass"}, svc.RedactValues(ch))
}

func TestRequestParsing(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	bwChannel := testdb.InsertChannel(t, rt, testdb.Org1, "BW", "Bandwidth", "123", []string{"tel"}, "CASR",
		map[string]any{"username": "user", "password": "pass", "voice_application_id": "app-id", "account_id": "acc-id"})

	oa := testdb.Org1.Load(t, rt)
	ch := oa.ChannelByUUID(bwChannel.UUID)

	svc, err := bandwidth.NewServiceFromChannel(http.DefaultClient, ch)
	require.NoError(t, err)

	newRequest := func(query, body string) *http.Request {
		r, _ := http.NewRequest(http.MethodPost, "https://localhost/mr/ivr/c/1/handle?"+query, strings.NewReader(body))
		r.ParseForm()
		return r
	}

	// the contact is the caller of an incoming call...
	urn, err := svc.URNForRequest(newRequest("", `{"eventType": "initiate", "direction": "inbound", "from": "+12065551212", "to": "+12065550000"}`))
	assert.NoError(t, err)
	assert.Equal(t, urns.URN("tel:+12065551212"), urn)

	// ...and the callee of an outgoing one
	urn, err = svc.URNForRequest(newRequest("", `{"eventType": "answer", "direction": "outbound", "from": "+12065550000", "to": "+12065551313"}`))
	assert.NoError(t, err)
	assert.Equal(t, urns.URN("tel:+12065551313"), urn)

	// recordComplete callbacks have no status field
	resume, err := svc.ResumeForRequest(newRequest("wait_type=record", `{"eventType": "recordComplete", "mediaUrl": "https://voice.bandwidth.com/recordings/foo.wav"}`))
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{Attachment: "audio:https://voice.bandwidth.com/recordings/foo.wav"}, resume)

	resume, err = svc.ResumeForRequest(newRequest("wait_type=dial", `{"eventType": "transferComplete", "eventTime": "2026-01-01T10:01:30Z", "startTime": "2026-01-01T10:00:00Z", "answerTime": "2026-01-01T10:00:10Z", "cause": "hangup"}`))
	assert.NoError(t, err)
	assert.Equal(t, ivr.DialResume{Status: core.DialStatusAnswered, Duration: 80}, resume)

	// a hangup before the transfer was answered
	resume, err = svc.ResumeForRequest(newRequest("wait_type=dial", `{"eventType": "transferComplete", "eventTime": "2026-01-01T10:00:20Z", "startTime": "2026-01-01T10:00:00Z", "cause": "hangup"}`))
	assert.NoError(t, err)
	assert.Equal(t, ivr.DialResume{Status: core.DialStatusNoAnswer, Duration: 0}, resume)

	resume, err = svc.ResumeForRequest(newRequest("wait_type=dial", `{"eventType": "transferComplete", "eventTime": "2026-01-01T10:01:00Z", "startTime": "2026-01-01T10:00:00Z", "cause": "busy"}`))
	assert.NoError(t, err)
	assert.Equal(t, ivr.DialResume{Status: core.DialStatusBusy, Duration: 0}, resume)

	resume, err = svc.ResumeForRequest(newRequest("wait_type=dial", `{"eventType": "transferComplete", "eventTime": "2026-01-01T10:01:00Z", "startTime": "2026-01-01T10:00:00Z", "cause": "timeout"}`))
	assert.NoError(t, err)
	assert.Equal(t, ivr.DialResume{Status: core.DialStatusNoAnswer, Duration: 0}, resume)

	// a machine detection result that's missing is ignored rather than panicking
	status, _, _ := svc.StatusForRequest(newRequest("", `{"eventType": "machineDetectionComplete"}`))
	assert.Equal(t, models.CallStatusInProgress, status)

	status, reason, _ := svc.StatusForRequest(newRequest("", `{"eventType": "machineDetectionComplete", "machineDetectionResult": {"value": "answering-machine"}}`))
	assert.Equal(t, models.CallStatusErrored, status)
	assert.Equal(t, models.CallErrorMachine, reason)
}
