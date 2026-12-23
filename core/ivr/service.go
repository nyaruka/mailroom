package ivr

import (
	"context"
	"fmt"
	"net/http"

	"github.com/nyaruka/gocommon/httpx"
	"github.com/nyaruka/gocommon/urns"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// ServiceConstructor defines our signature for creating a new IVR service from a channel
type ServiceConstructor func(*http.Client, *models.Channel) (Service, error)

var registeredTypes = make(map[models.ChannelType]ServiceConstructor)

// RegisterService registers a new IVR service for the given channel type
func RegisterService(channelType models.ChannelType, constructor ServiceConstructor) {
	registeredTypes[channelType] = constructor
}

// GetService creates the right kind of IVR service for the passed in channel. The httpClient's transport is
// used as the base for the service's outbound provider calls, so tests can pass a client with a mocking
// transport while production passes the runtime's shared client.
func GetService(httpClient *http.Client, channel *models.Channel) (Service, error) {
	constructor := registeredTypes[channel.Type()]
	if constructor == nil {
		return nil, fmt.Errorf("no registered IVR service for channel type: %s", channel.Type())
	}

	return constructor(httpClient, channel)
}

// Service defines the interface IVR services must satisfy
type Service interface {
	RequestCall(number urns.URN, handleURL string, statusURL string, machineDetection bool) (CallID, *httpx.Trace, error)

	HangupCall(externalID string) (*httpx.Trace, error)

	WriteSessionResponse(ctx context.Context, rt *runtime.Runtime, oa *models.OrgAssets, channel *models.Channel, scene *runner.Scene, number urns.URN, resumeURL string, req *http.Request, w http.ResponseWriter) error
	WriteRejectResponse(w http.ResponseWriter) error
	WriteErrorResponse(w http.ResponseWriter, err error) error
	WriteEmptyResponse(w http.ResponseWriter, msg string) error

	ResumeForRequest(r *http.Request) (Resume, error)

	// StatusForRequest returns the call status for the passed in request, and if it's an error the reason,
	// and if available, the current call duration
	StatusForRequest(r *http.Request) (models.CallStatus, models.CallError, int)

	// CheckStartRequest checks the start request from the service is as we expect and if not returns an error reason
	CheckStartRequest(r *http.Request) models.CallError

	PreprocessResume(ctx context.Context, rt *runtime.Runtime, call *models.Call, r *http.Request) ([]byte, error)

	PreprocessStatus(ctx context.Context, rt *runtime.Runtime, r *http.Request) ([]byte, error)

	ValidateRequestSignature(r *http.Request) error

	DownloadMedia(ctx context.Context, url string) (*http.Response, error)

	URNForRequest(r *http.Request) (urns.URN, error)

	CallIDForRequest(r *http.Request) (string, error)

	RedactValues(*models.Channel) []string
}

// CallbackRouter is implemented by services whose provider sends every callback for a channel to a single URL,
// rather than to URLs we give it per call, which leaves it to us to work out what each callback is and which call
// it's for.
type CallbackRouter interface {
	// CallbackAction returns what the request is: ActionIncoming, ActionStart, ActionResume or ActionStatus, or
	// ActionNone if it's not something to act on
	CallbackAction(r *http.Request) string

	// CallUUIDForRequest returns the UUID of the call the request is for, if the request has it
	CallUUIDForRequest(r *http.Request) core.CallUUID
}
