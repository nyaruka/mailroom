package mnotify_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/gocommon/uuids"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/goflow/core/hints"
	"github.com/nyaruka/mailroom/v26/core/ivr"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/services/ivr/mnotify"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActionsForSprint(t *testing.T) {
	cfg := runtime.NewDefaultConfig()
	cfg.AttachmentDomain = "mailroom.io"

	urn := urns.URN("tel:+233541234567")
	expiresOn := time.Now().Add(time.Hour)
	channelRef := assets.NewChannelReference(assets.ChannelUUID(uuids.NewV4()), "mNotify Channel")

	tcs := []struct {
		label    string
		events   []events.Event
		expected string
	}{
		{
			label: "msg without audio is skipped",
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "Hi there", "", "")),
			},
			expected: `[{"hangup":{}}]`,
		},
		{
			label: "msg with audio",
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "Hi there", "/recordings/foo.wav", "eng-US")),
			},
			expected: `[{"playback":{"url":"https://mailroom.io/recordings/foo.wav"}},{"hangup":{}}]`,
		},
		{
			label: "2 msgs with audio then wait for a digit",
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "hello world", "/recordings/hello.wav", "")),
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "enter a number", "/recordings/enter.wav", "")),
				events.NewMsgWait(nil, expiresOn, hints.NewFixedDigits(1)),
			},
			expected: `[{"playback":{"url":"https://mailroom.io/recordings/hello.wav"}},{"get_digits":{"url":"https://mailroom.io/recordings/enter.wav","num_digits":1,"timeout":30000}}]`,
		},
		{
			label: "wait for terminated digits",
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "enter a number, then press #", "/recordings/enter.wav", "")),
				events.NewMsgWait(nil, expiresOn, hints.NewTerminatedDigits("#")),
			},
			expected: `[{"get_digits":{"url":"https://mailroom.io/recordings/enter.wav","num_digits":32,"timeout":30000,"finish_on_key":"#"}}]`,
		},
		{
			label: "wait for digits without a count or a key to end on",
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "enter a number", "/recordings/enter.wav", "")),
				events.NewMsgWait(nil, expiresOn, hints.NewTerminatedDigits("")),
			},
			expected: `[{"get_digits":{"url":"https://mailroom.io/recordings/enter.wav","num_digits":32,"timeout":30000,"finish_on_key":"#"}}]`,
		},
		{
			label: "wait for digits with nothing to play",
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "enter a number", "", "")),
				events.NewMsgWait(nil, expiresOn, hints.NewFixedDigits(4)),
			},
			expected: `[{"get_digits":{"num_digits":4,"timeout":30000,"skip_audio":true}}]`,
		},
		{
			label: "wait for recording",
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "say something", "/recordings/say.wav", "")),
				events.NewMsgWait(nil, expiresOn, hints.NewAudio()),
			},
			expected: `[{"record":{"url":"https://mailroom.io/recordings/say.wav","max_duration":600,"play_beep":true}}]`,
		},
		{
			label: "dial wait isn't supported and ends call",
			events: []events.Event{
				events.NewIVRCreated(core.NewIVRMsgOut(urn, channelRef, "please hold", "/recordings/hold.wav", "")),
				events.NewDialWait(urns.URN(`tel:+12345550100`), 60, 7200, expiresOn),
			},
			expected: `[{"playback":{"url":"https://mailroom.io/recordings/hold.wav"}},{"hangup":{}}]`,
		},
	}

	for _, tc := range tcs {
		actions, err := mnotify.ActionsForSprint(cfg, tc.events)
		assert.NoError(t, err, "%s: unexpected error", tc.label)
		assert.JSONEq(t, tc.expected, string(jsonx.MustMarshal(actions)), "%s: unexpected actions", tc.label)
	}
}

func TestService(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	ch := testdb.InsertChannel(t, rt, testdb.Org1, "MN", "mNotify", "+233501234567", []string{"tel"}, "CA", map[string]any{"api_key": "key123", "secret": "sesame"})
	rt.DB.MustExec(`UPDATE channels_channel SET country = 'GH' WHERE id = $1`, ch.ID)
	testCall := testdb.InsertCall(t, rt, testdb.Org1, ch, testdb.Ann)

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshChannels)
	require.NoError(t, err)

	svc, err := ivr.GetService(http.DefaultClient, oa.ChannelByUUID(ch.UUID))
	require.NoError(t, err)

	router := svc.(ivr.CallbackRouter)

	request := func(query string) *http.Request {
		return httptest.NewRequest(http.MethodGet, "https://mailroom.io/mr/ivr/c/"+string(ch.UUID)+"/callback?"+query, nil)
	}

	post := func(query, contentType, body string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "https://mailroom.io/mr/ivr/c/"+string(ch.UUID)+"/callback?"+query, strings.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		return r
	}

	// requests are authenticated by token
	assert.NoError(t, svc.ValidateRequestSignature(request("token=sesame")))
	assert.EqualError(t, svc.ValidateRequestSignature(request("token=sesam")), "invalid token")
	assert.EqualError(t, svc.ValidateRequestSignature(request("")), "invalid token")

	// what a request is depends on its params
	assert.Equal(t, ivr.ActionIncoming, router.CallbackAction(request("IsStarting=true&context=incoming")))
	assert.Equal(t, ivr.ActionIncoming, router.CallbackAction(request("IsStarting=true&context=from-trunk")))
	assert.Equal(t, ivr.ActionIncoming, router.CallbackAction(request("IsStarting=true")))
	assert.Equal(t, ivr.ActionStart, router.CallbackAction(request("IsStarting=true&context=outgoing")))
	assert.Equal(t, ivr.ActionStart, router.CallbackAction(request("IsStarting=true&uniqueId=0199bad8-f98d-75a3-b641-2718a25ac3f5")))
	assert.Equal(t, ivr.ActionResume, router.CallbackAction(request("IsStarting=false&context=outgoing&action=get_digits&DTMF=1")))
	assert.Equal(t, ivr.ActionStatus, router.CallbackAction(request("disposition=BUSY")))

	// parameter names are matched ignoring case and underscores
	started := "callerId=233541234567&extension=0501234567&sequenceId=a9b282e4-c53f-435c-a1b2-e4487683a1c7&timestamp=2026-10-11T15%3A29%3A47%2B00%3A00&isStarting=1&context=outgoing"
	digits := "caller_id=233541234567&extension=0501234567&dtmf=1&sequenceId=a9b282e4-c53f-435c-a1b2-e4487683a1c7&isStarting=1&context=outgoing"
	assert.Equal(t, ivr.ActionStart, router.CallbackAction(request(started)))

	// and digits are always a resume
	assert.Equal(t, ivr.ActionResume, router.CallbackAction(request(digits)))

	for _, query := range []string{started, digits} {
		urn, err := svc.URNForRequest(request(query))
		assert.NoError(t, err)
		assert.Equal(t, urns.URN("tel:+233541234567"), urn)

		callID, err := svc.CallIDForRequest(request(query))
		assert.NoError(t, err)
		assert.Equal(t, "a9b282e4-c53f-435c-a1b2-e4487683a1c7", callID)
	}

	resume, err := svc.ResumeForRequest(request(digits))
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{Input: "1"}, resume)
	assert.Equal(t, ivr.ActionStatus, router.CallbackAction(request("action=hangup")))
	assert.Equal(t, ivr.ActionResume, router.CallbackAction(request("action=playback")))
	assert.Equal(t, ivr.ActionResume, router.CallbackAction(request("action=record&recordingUrl=http%3A%2F%2Fx.com%2Fa.wav")))
	assert.Equal(t, ivr.ActionNone, router.CallbackAction(request("action=dial")))
	assert.Equal(t, ivr.ActionNone, router.CallbackAction(request("IsStarting=1&context=outgoing&action=dial")))

	// what a callback is the end of counts for more than whether it says it's the first
	assert.Equal(t, ivr.ActionResume, router.CallbackAction(request("IsStarting=1&context=outgoing&action=Playback")))
	assert.Equal(t, ivr.ActionResume, router.CallbackAction(request("isStarting=1&context=incoming&Action=get_digits")))

	// and one that doesn't say either is the end of whatever was last asked for
	assert.Equal(t, ivr.ActionResume, router.CallbackAction(request("SequenceID=123")))

	assert.Equal(t, core.CallUUID("0199bad8-f98d-75a3-b641-2718a25ac3f5"), router.CallUUIDForRequest(request("uniqueId=0199bad8-f98d-75a3-b641-2718a25ac3f5")))
	assert.Equal(t, core.CallUUID(""), router.CallUUIDForRequest(request("SequenceID=123")))

	// a unique id that isn't a UUID was given to the call by the provider, so the call isn't one we started and
	// that's what identifies it
	incoming := "callerId=%2B233541234567&extension=0501234567&sequenceId=f7f92dcc-92f9-42a2-ae92-b51870f887bc&isStarting=1&context=incoming&uniqueId=1796652757-29887132"
	assert.Equal(t, ivr.ActionIncoming, router.CallbackAction(request(incoming)))
	assert.Equal(t, core.CallUUID(""), router.CallUUIDForRequest(request(incoming)))

	incomingID, err := svc.CallIDForRequest(request(incoming))
	assert.NoError(t, err)
	assert.Equal(t, "1796652757-29887132", incomingID)

	incomingURN, err := svc.URNForRequest(request(incoming))
	assert.NoError(t, err)
	assert.Equal(t, urns.URN("tel:+233541234567"), incomingURN)

	// which can be a UUID too, and then it's the call's context that says it isn't one of ours
	incomingUUID := "callerId=%2B233541234567&extension=0501234567&sequenceId=f7f92dcc-92f9-42a2-ae92-b51870f887bc&isStarting=1&context=incoming&uniqueId=3c0e1f6a-5d1b-4f0e-9d2a-7b8c9d0e1f2a"
	assert.Equal(t, ivr.ActionIncoming, router.CallbackAction(request(incomingUUID)))
	assert.Equal(t, core.CallUUID(""), router.CallUUIDForRequest(request(incomingUUID)))

	incomingID, err = svc.CallIDForRequest(request(incomingUUID))
	assert.NoError(t, err)
	assert.Equal(t, "3c0e1f6a-5d1b-4f0e-9d2a-7b8c9d0e1f2a", incomingID)

	// including on its later callbacks
	incomingID, err = svc.CallIDForRequest(request("caller_id=233541234567&dtmf=1&sequenceId=f7f92dcc-92f9-42a2-ae92-b51870f887bc&context=incoming&uniqueId=3c0e1f6a-5d1b-4f0e-9d2a-7b8c9d0e1f2a"))
	assert.NoError(t, err)
	assert.Equal(t, "3c0e1f6a-5d1b-4f0e-9d2a-7b8c9d0e1f2a", incomingID)

	// whereas a call we started is still identified by its sequence id
	for _, query := range []string{
		"sequenceId=123&uniqueId=0199bad8-f98d-75a3-b641-2718a25ac3f5",
		"sequenceId=123&uniqueId=0199bad8-f98d-75a3-b641-2718a25ac3f5&context=outgoing",
	} {
		startedID, err := svc.CallIDForRequest(request(query))
		assert.NoError(t, err)
		assert.Equal(t, "123", startedID)
		assert.Equal(t, core.CallUUID("0199bad8-f98d-75a3-b641-2718a25ac3f5"), router.CallUUIDForRequest(request(query)))
	}

	_, err = svc.CallIDForRequest(request("context=incoming"))
	assert.EqualError(t, err, "no unique id or sequence id set on call")

	// the contact is whichever number isn't ours
	urn, err := svc.URNForRequest(request("CallerId=233541234567&Extension=233501234567"))
	assert.NoError(t, err)
	assert.Equal(t, urns.URN("tel:+233541234567"), urn)

	urn, err = svc.URNForRequest(request("CallerId=0501234567&Extension=233541234567"))
	assert.NoError(t, err)
	assert.Equal(t, urns.URN("tel:+233541234567"), urn)

	urn, err = svc.URNForRequest(request("CallerId=0541234567&Extension=0501234567"))
	assert.NoError(t, err)
	assert.Equal(t, urns.URN("tel:+233541234567"), urn)

	_, err = svc.URNForRequest(request("SequenceID=123"))
	assert.EqualError(t, err, "no caller number found in request")

	callID, err := svc.CallIDForRequest(request("SequenceID=123"))
	assert.NoError(t, err)
	assert.Equal(t, "123", callID)

	// statuses come from dispositions
	statusTcs := []struct {
		query    string
		status   models.CallStatus
		error    models.CallError
		duration int
	}{
		{"action=get_digits&DTMF=1", models.CallStatusInProgress, "", 0},
		{"disposition=ANSWERED&duration=95", models.CallStatusCompleted, "", 95},
		{"disposition=NO+ANSWER", models.CallStatusErrored, models.CallErrorNoAnswer, 0},
		{"disposition=BUSY", models.CallStatusErrored, models.CallErrorBusy, 0},
		{"disposition=FAILED", models.CallStatusErrored, models.CallErrorProvider, 0},
		{"disposition=CONGESTION", models.CallStatusFailed, models.CallErrorProvider, 0},
		{"action=hangup", models.CallStatusCompleted, "", 0},
	}
	for _, tc := range statusTcs {
		status, errReason, duration := svc.StatusForRequest(request(tc.query))
		assert.Equal(t, tc.status, status, "status mismatch for %s", tc.query)
		assert.Equal(t, tc.error, errReason, "error mismatch for %s", tc.query)
		assert.Equal(t, tc.duration, duration, "duration mismatch for %s", tc.query)
	}

	// resumes come from the action that ended
	resume, err = svc.ResumeForRequest(request("action=get_digits&DTMF=0123"))
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{Input: "0123"}, resume)

	resume, err = svc.ResumeForRequest(request("action=get_digits"))
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{}, resume)

	resume, err = svc.ResumeForRequest(request("action=record&recordingUrl=https%3A%2F%2Fexample.com%2Frecording.wav"))
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{Attachment: "audio:https://example.com/recording.wav"}, resume)

	// a recording wins over the key that ended it
	resume, err = svc.ResumeForRequest(request("action=record&dtmf=%23&recordingUrl=https%3A%2F%2Fexample.com%2Frecording.wav"))
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{Attachment: "audio:https://example.com/recording.wav"}, resume)

	// no action and nothing from the caller is a timeout
	resume, err = svc.ResumeForRequest(request("SequenceID=123&isStarting=1"))
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{}, resume)

	// a parameter given under two names always takes the same one
	for range 10 {
		resume, err = svc.ResumeForRequest(request("dtmf=2&DTMF=1"))
		assert.NoError(t, err)
		assert.Equal(t, ivr.InputResume{Input: "1"}, resume)
	}

	_, err = svc.ResumeForRequest(request("action=dial"))
	assert.EqualError(t, err, "unable to resume for action: dial")

	// parameters can also come in a body, as JSON
	posted := post("token=sesame", "application/json", `{"callerId": "233541234567", "extension": "0501234567", "sequenceId": 483930111, "isStarting": true, "context": "outgoing"}`)
	assert.NoError(t, svc.ValidateRequestSignature(posted))
	assert.Equal(t, ivr.ActionStart, router.CallbackAction(posted))

	urn, err = svc.URNForRequest(posted)
	assert.NoError(t, err)
	assert.Equal(t, urns.URN("tel:+233541234567"), urn)

	callID, err = svc.CallIDForRequest(posted)
	assert.NoError(t, err)
	assert.Equal(t, "483930111", callID)

	// or as a form
	keyed := post("token=sesame", "application/x-www-form-urlencoded", "caller_id=233541234567&dtmf=42&sequenceId=483930111&isStarting=1")
	assert.Equal(t, ivr.ActionResume, router.CallbackAction(keyed))

	resume, err = svc.ResumeForRequest(keyed)
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{Input: "42"}, resume)

	// the URL wins over the body
	resume, err = svc.ResumeForRequest(post("token=sesame&dtmf=1", "application/json", `{"dtmf": "2"}`))
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{Input: "1"}, resume)

	// even when it has no value
	resume, err = svc.ResumeForRequest(post("token=sesame&action=get_digits&dtmf=", "application/json", `{"dtmf": "2"}`))
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{}, resume)

	// a body can come with a GET
	got := httptest.NewRequest(http.MethodGet, "https://mailroom.io/mr/ivr/c/"+string(ch.UUID)+"/callback?token=sesame", strings.NewReader(`{"CallerId": "233541234567", "SequenceID": "483930111", "IsStarting": true, "DTMF": "4", "context": "incoming"}`))
	assert.Equal(t, ivr.ActionResume, router.CallbackAction(got))

	resume, err = svc.ResumeForRequest(got)
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{Input: "4"}, resume)

	// a form that is wrong in part still gives the rest
	resume, err = svc.ResumeForRequest(post("token=sesame", "application/x-www-form-urlencoded", "dtmf=3&sequenceId=1001&recordingUrl=https://x/a%zz.wav"))
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{Input: "3"}, resume)

	// values that aren't text, numbers or booleans are ignored
	callID, err = svc.CallIDForRequest(post("token=sesame", "application/json", `{"sequenceId": 1e3, "dtmf": null, "action": ["playback"]}`))
	assert.NoError(t, err)
	assert.Equal(t, "1e3", callID)

	// and is the only place the token is taken from
	assert.EqualError(t, svc.ValidateRequestSignature(post("", "application/json", `{"token": "sesame"}`)), "invalid token")

	// a body that is neither is ignored, and can still be read by others
	garbled := post("token=sesame&action=get_digits", "text/plain", "%%%")
	resume, err = svc.ResumeForRequest(garbled)
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{}, resume)

	remaining, _ := io.ReadAll(garbled.Body)
	assert.Equal(t, "%%%", string(remaining))

	// every method called for the same callback sees the parameters in its body
	sameReq := post("token=sesame", "application/json", `{"sequenceId": "1001", "dtmf": "5"}`)
	assert.Equal(t, ivr.ActionResume, router.CallbackAction(sameReq))
	callID, err = svc.CallIDForRequest(sameReq)
	assert.NoError(t, err)
	assert.Equal(t, "1001", callID)
	resume, err = svc.ResumeForRequest(sameReq)
	assert.NoError(t, err)
	assert.Equal(t, ivr.InputResume{Input: "5"}, resume)

	// an action that isn't one we ask for is recognized as such from a body too
	assert.Equal(t, ivr.ActionNone, router.CallbackAction(post("token=sesame", "application/json", `{"sequenceId": "1001", "action": "dial"}`)))

	// queued actions are returned one at a time as playbacks end
	call, err := models.GetCallByUUID(ctx, rt.DB, testdb.Org1.ID, testCall.UUID)
	require.NoError(t, err)

	vc := rt.VK.Get()
	defer vc.Close()

	key := "mnotify:actions:" + string(testCall.UUID)
	_, err = vc.Do("RPUSH", key, `{"actions":{"playback":{"url":"https://mailroom.io/2.wav"}}}`, `{"actions":{"hangup":{}}}`)
	require.NoError(t, err)

	body, err := svc.PreprocessResume(ctx, rt, call, request("action=get_digits&DTMF=1"))
	assert.NoError(t, err)
	assert.Nil(t, body)

	body, err = svc.PreprocessResume(ctx, rt, call, request("action=playback"))
	assert.NoError(t, err)
	assert.JSONEq(t, `{"actions":{"playback":{"url":"https://mailroom.io/2.wav"}}}`, string(body))

	body, err = svc.PreprocessResume(ctx, rt, call, request("action=playback"))
	assert.NoError(t, err)
	assert.JSONEq(t, `{"actions":{"hangup":{}}}`, string(body))

	body, err = svc.PreprocessResume(ctx, rt, call, request("action=playback"))
	assert.NoError(t, err)
	assert.JSONEq(t, `{"actions":{"hangup":{}},"message":"no more actions for call"}`, string(body))

	// a callback that doesn't say what it's the end of gets the next queued action if there is one
	_, err = vc.Do("RPUSH", key, `{"actions":{"get_digits":{"url":"https://mailroom.io/3.wav"}}}`)
	require.NoError(t, err)

	body, err = svc.PreprocessResume(ctx, rt, call, request("SequenceID=123&isStarting=1&dtmf=1"))
	assert.NoError(t, err)
	assert.Nil(t, body)

	body, err = svc.PreprocessResume(ctx, rt, call, request("SequenceID=123&isStarting=1"))
	assert.NoError(t, err)
	assert.JSONEq(t, `{"actions":{"get_digits":{"url":"https://mailroom.io/3.wav"}}}`, string(body))

	// and otherwise is for the flow
	body, err = svc.PreprocessResume(ctx, rt, call, request("SequenceID=123&isStarting=1"))
	assert.NoError(t, err)
	assert.Nil(t, body)

	// responses that don't come from a session all end the call
	rec := httptest.NewRecorder()
	assert.NoError(t, svc.WriteErrorResponse(rec, assert.AnError))
	assert.JSONEq(t, `{"actions":{"hangup":{}},"message":"assert.AnError general error for testing"}`, rec.Body.String())

	assert.Equal(t, []string{"key123", "sesame"}, svc.RedactValues(oa.ChannelByUUID(ch.UUID)))
}
