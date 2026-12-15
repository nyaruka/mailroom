package tasks

import (
	"context"

	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
)

// MockServiceRequests replaces how service requests are done until the returned function is called
func MockServiceRequests(fn func(context.Context, flows.Services, *models.OrgAssets, []byte) ([]byte, error)) func() {
	doServiceRequest = fn
	return func() { doServiceRequest = runner.DoServiceRequest }
}
