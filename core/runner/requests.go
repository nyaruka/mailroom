package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"

	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/engine"
	"github.com/nyaruka/goflow/flows/requests"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// DoServiceRequest does the given service request, with the assets of its org, and returns its response as JSON. An
// error means the request wasn't done, since once it has been, any error is part of its response.
func DoServiceRequest(ctx context.Context, svcs flows.Services, oa *models.OrgAssets, requestJSON []byte) ([]byte, error) {
	request, err := requests.Read(requestJSON)
	if err != nil {
		return nil, fmt.Errorf("error reading request: %w", err)
	}

	responseJSON, err := json.Marshal(flows.DoRequest(ctx, svcs, oa.SessionAssets(), request))
	if err != nil {
		return json.Marshal(&flows.ServiceResponse{Error: &flows.ServiceError{Text: fmt.Sprintf("error writing response: %s", err)}})
	}
	return responseJSON, nil
}

// makes the given service request as it'll be made when requests are asynchronous, as a task which is written, done
// and read back, but still within the sprint. If the request can't be written or done as a task, it's made directly
// instead and the error is logged, so that it's never lost.
func makeServiceRequest(ctx context.Context, svcs flows.Services, sa flows.SessionAssets, request flows.ServiceRequest) *flows.ServiceResponse {
	log := slog.With("comp", "service requests", "type", request.Type())

	requestJSON, err := json.Marshal(request)
	if err != nil {
		log.Error("error writing service request", "error", err)
		return flows.DoRequest(ctx, svcs, sa, request)
	}

	responseJSON, err := DoServiceRequest(ctx, svcs, sa.Source().(*models.OrgAssets), requestJSON)
	if err != nil {
		log.Error("error doing service request as a task", "error", err)
		return flows.DoRequest(ctx, svcs, sa, request)
	}

	return readServiceResponse(request, responseJSON)
}

// reads the response to the given service request. The request has been made by now, so if its response can't be
// read, it can't be made again and the flow is continued as if it had failed.
func readServiceResponse(request flows.ServiceRequest, responseJSON []byte) *flows.ServiceResponse {
	response, err := requests.ReadResponse(request, responseJSON)
	if err != nil {
		slog.Error("error reading service response", "comp", "service requests", "type", request.Type(), "error", err)
		return &flows.ServiceResponse{Error: flows.NewServiceError(fmt.Sprintf("error reading response: %s", err), "")}
	}
	return response
}

// responds to the service requests a session is suspended at, replaced in tests to leave sessions suspended
var respond = respondToRequests

// LeaveSuspended is for tests, and stops sessions being continued past service requests, so that they're committed
// suspended, until the returned function is called
func LeaveSuspended() func() {
	respond = func(_ context.Context, _ *runtime.Runtime, _ flows.Session, sprint flows.Sprint) (flows.Sprint, error) {
		return sprint, nil
	}
	return func() { respond = respondToRequests }
}

// makes each service request the given session is suspended at and continues it with the response, until it's no
// longer suspended or is suspended at a request to be made asynchronously, returning the given sprint joined with the
// parts which followed it
func respondToRequests(ctx context.Context, rt *runtime.Runtime, session flows.Session, sprint flows.Sprint) (flows.Sprint, error) {
	for pending := session.PendingRequest(); pending != nil; pending = session.PendingRequest() {
		if isAsync(rt, session, pending.Request) {
			break
		}

		response := makeServiceRequest(ctx, session.Engine().Services(), session.Assets(), pending.Request)

		next, err := session.Respond(ctx, pending.UUID, response)
		if err != nil {
			return nil, err
		}

		sprint = engine.JoinSprints(sprint, next)
	}
	return sprint, nil
}

// whether the given request should be made after the session is committed suspended at it, rather than now. Voice
// handlers answer the provider with the call's next instructions, so requests in voice flows are always made now.
func isAsync(rt *runtime.Runtime, session flows.Session, request flows.ServiceRequest) bool {
	if session.Type() == flows.FlowTypeVoice || !slices.Contains(rt.Config.AsyncRequestTypes, request.Type()) {
		return false
	}

	orgs := rt.Config.AsyncRequestOrgs
	return len(orgs) == 0 || slices.Contains(orgs, int(session.Assets().Source().(*models.OrgAssets).OrgID()))
}
