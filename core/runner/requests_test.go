package runner_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/requests"
	"github.com/nyaruka/mailroom/v26/core/goflow"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDoServiceRequest(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	svcs := goflow.Engine(rt).Services()
	request := requests.NewModelGenerate(assets.NewModelReference(testdb.TestLLM.UUID, "Test"), "Reverse", "Hello", 100)

	responseJSON, err := runner.DoServiceRequest(ctx, rt, svcs, &runner.ServiceRequestTask{OrgID: testdb.Org1.ID, Request: jsonx.MustMarshal(request)})
	require.NoError(t, err)

	response, err := requests.ReadResponse(request, responseJSON)
	require.NoError(t, err)
	assert.Nil(t, response.Error)
	assert.NotNil(t, response.Result)

	// an error from the service is part of the response
	other := requests.NewModelGenerate(assets.NewModelReference("8bf5dd75-a5c4-4c18-bc2e-7a6da1f6c8f1", "Gone"), "Reverse", "Hello", 100)
	responseJSON, err = runner.DoServiceRequest(ctx, rt, svcs, &runner.ServiceRequestTask{OrgID: testdb.Org1.ID, Request: jsonx.MustMarshal(other)})
	require.NoError(t, err)
	assert.JSONEq(t, `{"error": {"text": "no such model 8bf5dd75-a5c4-4c18-bc2e-7a6da1f6c8f1"}}`, string(responseJSON))

	// whereas a request that can't be done at all is an error
	_, err = runner.DoServiceRequest(ctx, rt, svcs, &runner.ServiceRequestTask{OrgID: testdb.Org1.ID, Request: []byte(`{"type": "fax"}`)})
	assert.EqualError(t, err, "error reading request: unknown type: 'fax'")

	_, err = runner.DoServiceRequest(ctx, rt, svcs, &runner.ServiceRequestTask{OrgID: 999999, Request: jsonx.MustMarshal(request)})
	assert.ErrorContains(t, err, "error loading org assets")

	// and the engine does requests for real sessions this way
	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	engineResponse := svcs.Do(ctx, oa.SessionAssets(), request)
	assert.Nil(t, engineResponse.Error)
	assert.Equal(t, response.Result, engineResponse.Result)

	engineResponse = svcs.Do(ctx, oa.SessionAssets(), other)
	assert.Equal(t, &flows.ServiceError{Text: "no such model 8bf5dd75-a5c4-4c18-bc2e-7a6da1f6c8f1"}, engineResponse.Error)
}

func TestServiceRequestor(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	svcs := goflow.Engine(rt).Services()
	requestor := runner.NewServiceRequestor(rt)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	// a request is made as a task, and its result read back
	request := requests.NewModelGenerate(assets.NewModelReference(testdb.TestLLM.UUID, "Test"), "Reverse", "Hello", 100)
	result, err := requestor(ctx, svcs, oa.SessionAssets(), request)
	assert.NoError(t, err)
	assert.IsType(t, &core.ModelResponse{}, result)

	// as is an error
	_, err = requestor(ctx, svcs, oa.SessionAssets(), requests.NewModelGenerate(assets.NewModelReference("8bf5dd75-a5c4-4c18-bc2e-7a6da1f6c8f1", "Gone"), "Reverse", "Hello", 100))
	assert.Equal(t, &flows.ServiceError{Text: "no such model 8bf5dd75-a5c4-4c18-bc2e-7a6da1f6c8f1"}, err)

	// whereas a request which can't be written as a task is made directly
	unwritable := &unwritableRequest{}
	result, err = requestor(ctx, svcs, oa.SessionAssets(), unwritable)
	assert.NoError(t, err)
	assert.Equal(t, "made directly", result)
	assert.True(t, unwritable.made)
}

// a request which can't be written as JSON
type unwritableRequest struct {
	made bool
}

func (r *unwritableRequest) Type() string { return "unwritable" }

func (r *unwritableRequest) Do(context.Context, flows.Services, flows.SessionAssets) (any, error) {
	r.made = true
	return "made directly", nil
}

func (r *unwritableRequest) ReadResult(json.RawMessage) (any, error) { return nil, nil }

func (r *unwritableRequest) MarshalJSON() ([]byte, error) { return nil, errors.New("can't be written") }
