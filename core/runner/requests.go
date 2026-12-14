package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/engine"
	"github.com/nyaruka/goflow/flows/requests"
	"github.com/nyaruka/mailroom/v26/core/goflow"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/runtime"
)

func init() {
	goflow.RegisterServiceRequestor(NewServiceRequestor)
}

// ServiceRequestTask is a service request as a task carries it, so that it can be done by whichever worker picks it up
type ServiceRequestTask struct {
	OrgID   models.OrgID    `json:"org_id"`
	Request json.RawMessage `json:"request"`
}

// DoServiceRequest does the service request of the given task, with the assets of its org, and returns its response
// as JSON. An error means the request wasn't done, since once it has been, any error is part of its response.
func DoServiceRequest(ctx context.Context, rt *runtime.Runtime, svcs flows.Services, task *ServiceRequestTask) ([]byte, error) {
	oa, err := models.GetOrgAssets(ctx, rt, task.OrgID)
	if err != nil {
		return nil, fmt.Errorf("error loading org assets: %w", err)
	}

	request, err := requests.Read(task.Request)
	if err != nil {
		return nil, fmt.Errorf("error reading request: %w", err)
	}

	response := &flows.ServiceResponse{}

	result, err := request.Do(ctx, svcs, oa.SessionAssets())
	if err != nil {
		response.Error = flows.AsServiceError(err)
	} else {
		response.Result = result
	}

	responseJSON, err := json.Marshal(response)
	if err != nil {
		return json.Marshal(&flows.ServiceResponse{Error: &flows.ServiceError{Text: fmt.Sprintf("error writing response: %s", err)}})
	}
	return responseJSON, nil
}

// NewServiceRequestor creates a requestor which makes service requests for real sessions as they'll be made when
// they're asynchronous, as tasks which are written, done and read back, but still within the sprint. If a request can't
// be written or done as a task, it's made directly instead and the error is logged, so that it's never lost.
func NewServiceRequestor(rt *runtime.Runtime) engine.ServiceRequestor {
	return func(ctx context.Context, svcs flows.Services, sa flows.SessionAssets, request flows.ServiceRequest) (any, error) {
		log := slog.With("comp", "service requests", "type", request.Type())

		oa := sa.Source().(*models.OrgAssets)

		requestJSON, err := json.Marshal(request)
		if err != nil {
			log.Error("error writing service request", "error", err)
			return request.Do(ctx, svcs, sa)
		}

		responseJSON, err := DoServiceRequest(ctx, rt, svcs, &ServiceRequestTask{OrgID: oa.OrgID(), Request: requestJSON})
		if err != nil {
			log.Error("error doing service request as a task", "error", err)
			return request.Do(ctx, svcs, sa)
		}

		// the request has been done now, so if its response can't be read, that's the error it has
		response, err := requests.ReadResponse(request, responseJSON)
		if err != nil {
			log.Error("error reading service response", "error", err)
			return nil, fmt.Errorf("error reading response: %w", err)
		}

		if response.Error != nil {
			return nil, response.Error
		}
		return response.Result, nil
	}
}
