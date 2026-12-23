package twiml_test

import (
	"encoding/xml"
	"io"
	"net/http"
	"strconv"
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
	"github.com/nyaruka/mailroom/v26/services/ivr/twiml"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResponseForSprint(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	urn := urns.URN("tel:+12065550103")
	expiresOn := time.Now().Add(time.Hour)
	channelRef := assets.NewChannelReference(assets.ChannelUUID(uuids.NewV4()), "Twilio Channel")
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
			expected: `<Response><Say language="en-US">Hi there</Say><Hangup></Hangup></Response>`,
		},
		{
			// ivr msg, supported text language specified
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "Hi there", "", "eng-GB"), ""),
			},
			expected: `<Response><Say language="en-GB">Hi there</Say><Hangup></Hangup></Response>`,
		},
		{
			// ivr msg, unsupported text language specified
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "Amakuru", "", "kin"), ""),
			},
			expected: `<Response><Say language="en-US">Amakuru</Say><Hangup></Hangup></Response>`,
		},
		{
			// ivr msg with audio attachment, text language ignored
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "Hi there", "/recordings/foo.wav", "eng-US"), ""),
			},
			expected: `<Response><Play>https://mailroom.io/recordings/foo.wav</Play><Hangup></Hangup></Response>`,
		},
		{
			// 2 ivr msgs
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "hello world", "", ""), ""),
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "goodbye", "", ""), ""),
			},
			expected: `<Response><Say language="en-US">hello world</Say><Say language="en-US">goodbye</Say><Hangup></Hangup></Response>`,
		},
		{
			// ivr msg followed by wait for digits
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "enter a number", "", ""), ""),
				events.NewMsgWait(nil, expiresOn, hints.NewFixedDigits(1)),
			},
			expected: `<Response><Gather numDigits="1" timeout="30" action="http://temba.io/resume?session=1&amp;wait_type=gather"><Say language="en-US">enter a number</Say></Gather><Redirect>http://temba.io/resume?session=1&amp;wait_type=gather&amp;timeout=true</Redirect></Response>`,
		},
		{
			// ivr msg followed by wait for terminated digits
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "enter a number, then press #", "", ""), ""),
				events.NewMsgWait(nil, expiresOn, hints.NewTerminatedDigits("#")),
			},
			expected: `<Response><Gather finishOnKey="#" timeout="30" action="http://temba.io/resume?session=1&amp;wait_type=gather"><Say language="en-US">enter a number, then press #</Say></Gather><Redirect>http://temba.io/resume?session=1&amp;wait_type=gather&amp;timeout=true</Redirect></Response>`,
		},
		{
			// ivr msg followed by wait for recording
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "say something", "", ""), ""),
				events.NewMsgWait(nil, expiresOn, hints.NewAudio()),
			},
			expected: `<Response><Say language="en-US">say something</Say><Record action="http://temba.io/resume?session=1&amp;wait_type=record" maxLength="600"></Record><Redirect>http://temba.io/resume?session=1&amp;wait_type=record&amp;empty=true</Redirect></Response>`,
		},
		{
			// dial wait
			events: []events.Event{
				events.NewDialWait(urns.URN(`tel:+12345550100`), 60, 7200, expiresOn),
			},
			expected: `<Response><Dial action="http://temba.io/resume?session=1&amp;wait_type=dial" timeout="60" timeLimit="7200">+12345550100</Dial></Response>`,
		},
	}

	for i, tc := range tcs {
		response, err := twiml.ResponseForSprint(rt, env, urn, resumeURL, tc.events, false)
		assert.NoError(t, err, "%d: unexpected error")
		assert.Equal(t, xml.Header+tc.expected, response, "%d: unexpected response", i)
	}
}

func TestURNForRequest(t *testing.T) {
	s := twiml.NewService(http.DefaultClient, "12345", "sesame")

	makeRequest := func(body string) *http.Request {
		r, _ := http.NewRequest("POST", "http://textit.com/12345/incoming", strings.NewReader(body))
		r.Header.Add("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Add("Content-Length", strconv.Itoa(len(body)))
		return r
	}

	urn, err := s.URNForRequest(makeRequest(`CallSid=12345&AccountSid=23456&Caller=%2B12065550102&To=%2B12025550100&Called=%2B12025550100&CallStatus=queued&ApiVersion=2010-04-01&Direction=inbound`))
	assert.NoError(t, err)
	assert.Equal(t, urns.URN(`tel:+12065550102`), urn)

	// SignalWire uses From instead of Caller
	urn, err = s.URNForRequest(makeRequest(`CallSid=12345&AccountSid=23456&From=%2B12065550102&To=%2B12025550100&Called=%2B12025550100&CallStatus=queued&ApiVersion=2010-04-01&Direction=inbound`))
	assert.NoError(t, err)
	assert.Equal(t, urns.URN(`tel:+12065550102`), urn)

	_, err = s.URNForRequest(makeRequest(`CallSid=12345&AccountSid=23456&To=%2B12025550100&Called=%2B12025550100&CallStatus=queued&ApiVersion=2010-04-01&Direction=inbound`))
	assert.EqualError(t, err, "no Caller or From parameter found in request")
}

func TestDownloadMedia(t *testing.T) {
	client, mocks := testsuite.MockedHTTP(map[string][]*httpx.MockResponse{
		"https://api.twilio.com/recordings/foo.wav": {
			httpx.NewMockResponse(200, nil, []byte(`AUDIO`)),
		},
	})

	svc := twiml.NewService(client, "12345", "sesame")

	resp, err := svc.DownloadMedia(t.Context(), "https://api.twilio.com/recordings/foo.wav")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, 200, resp.StatusCode)
	body, _ := io.ReadAll(resp.Body)
	assert.Equal(t, []byte(`AUDIO`), body)

	// the download has to go via the service's own client, not http.DefaultClient
	require.Len(t, mocks.Requests(), 1)
	username, password, _ := mocks.Requests()[0].BasicAuth()
	assert.Equal(t, "12345", username)
	assert.Equal(t, "sesame", password)
}

func TestRedactValues(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	oa := testdb.Org1.Load(t, rt)
	ch := oa.ChannelByUUID(testdb.TwilioChannel.UUID)
	svc, _ := ivr.GetService(http.DefaultClient, ch)

	assert.Equal(t, []string{"U0lEMTIzNDU2Nzg5OnNlc2FtZQ==", "sesame"}, svc.RedactValues(ch))
}
