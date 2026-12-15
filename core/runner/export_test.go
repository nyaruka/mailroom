package runner

import (
	"context"

	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/runtime"
)

var MakeServiceRequest = makeServiceRequest

// LeaveSuspended stops sessions being continued past service requests, so that they're committed suspended, until the
// returned function is called
func LeaveSuspended() func() {
	respond = func(_ context.Context, _ *runtime.Runtime, _ flows.Session, sprint flows.Sprint) (flows.Sprint, error) {
		return sprint, nil
	}
	return func() { respond = respondToRequests }
}
