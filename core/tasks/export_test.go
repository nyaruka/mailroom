package tasks

import (
	"context"

	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/core/tasks/ctasks"
	"github.com/nyaruka/mailroom/v26/runtime"
)

// MockServiceRequests replaces how service requests are done until the returned function is called
func MockServiceRequests(fn func(context.Context, flows.Services, *models.OrgAssets, []byte) ([]byte, error)) func() {
	doServiceRequest = fn
	return func() { doServiceRequest = runner.DoServiceRequest }
}

// MockFailServiceSession replaces how sessions are failed after their responses error until the returned function is
// called
func MockFailServiceSession(fn func(context.Context, *runtime.Runtime, *models.OrgAssets, models.ContactID, core.SessionUUID) error) func() {
	failServiceSession = fn
	return func() { failServiceSession = ctasks.FailServiceSession }
}

// MockRespond replaces how responses are handled until the returned function is called
func MockRespond(fn func(context.Context, *runtime.Runtime, *models.OrgAssets, models.ContactID, *ctasks.ServiceResponded) error) func() {
	respond = fn
	return func() { respond = ctasks.Respond }
}

var WithRetries = withRetries
