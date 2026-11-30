package handlers_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/aws/dynamo/dyntest"
	"github.com/nyaruka/gocommon/dates"
	"github.com/nyaruka/gocommon/dbutil/assertdb"
	"github.com/nyaruka/gocommon/httpx"
	"github.com/nyaruka/goflow/flows"
	"github.com/nyaruka/goflow/flows/engine"
	"github.com/nyaruka/goflow/flows/triggers"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/core/runner"
	"github.com/nyaruka/mailroom/v26/runtime"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/nyaruka/vkutil"
	"github.com/nyaruka/vkutil/assertvk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebhookCalled(t *testing.T) {
	_, rt := testsuite.Runtime(t)

	rt.HTTP.Engine.Transport = httpx.WithMocks(http.DefaultTransport, map[string][]*httpx.MockResponse{
		"http://rapidpro.io/": {
			httpx.NewMockResponse(200, nil, []byte("OK")),
			httpx.NewMockResponse(200, nil, []byte("OK")),
		},
		"http://rapidpro.io/?unsub=1": {
			httpx.NewMockResponse(410, nil, []byte("Gone")),
			httpx.NewMockResponse(410, nil, []byte("Gone")),
			httpx.NewMockResponse(410, nil, []byte("Gone")),
		},
	})

	// add a few resthooks
	rt.DB.MustExec(`INSERT INTO api_resthook(is_active, slug, org_id, created_on, modified_on, created_by_id, modified_by_id) VALUES(TRUE, 'foo', 1, NOW(), NOW(), 1, 1);`)
	rt.DB.MustExec(`INSERT INTO api_resthook(is_active, slug, org_id, created_on, modified_on, created_by_id, modified_by_id) VALUES(TRUE, 'bar', 1, NOW(), NOW(), 1, 1);`)

	// and a few targets
	rt.DB.MustExec(`INSERT INTO api_resthooksubscriber(is_active, created_on, modified_on, target_url, created_by_id, modified_by_id, resthook_id) VALUES(TRUE, NOW(), NOW(), 'http://rapidpro.io/', 1, 1, 30000);`)
	rt.DB.MustExec(`INSERT INTO api_resthooksubscriber(is_active, created_on, modified_on, target_url, created_by_id, modified_by_id, resthook_id) VALUES(TRUE, NOW(), NOW(), 'http://rapidpro.io/?unsub=1', 1, 1, 30001);`)
	rt.DB.MustExec(`INSERT INTO api_resthooksubscriber(is_active, created_on, modified_on, target_url, created_by_id, modified_by_id, resthook_id) VALUES(TRUE, NOW(), NOW(), 'http://rapidpro.io/?unsub=1', 1, 1, 30000);`)

	runTests(t, rt, "testdata/webhook_called.json")

	// each call is also logged to DynamoDB against the org
	rt.Dynamo.Main.Flush()
	codes := []int{}
	for _, item := range dyntest.ScanAll(t, rt.Dynamo.Main.Client(), rt.Dynamo.Main.Table()) {
		if strings.HasPrefix(item.PK, "org#bf0514a5-9407-44c9-b0f9-3f36f9c18414#whk#") {
			data, err := item.GetData()
			require.NoError(t, err)
			codes = append(codes, int(data["http_logs"].([]any)[0].(map[string]any)["status_code"].(float64)))
		}
	}
	assert.ElementsMatch(t, []int{200, 200, 410, 410, 410}, codes)
}

// a webhook service which fakes slow responses
type failingWebhookService struct {
	delay time.Duration
}

func (s *failingWebhookService) IsBlocked(u *url.URL) bool { return false }

func (s *failingWebhookService) Call(request *http.Request) (*httpx.Trace, error) {
	return &httpx.Trace{
		Request:       request,
		RequestTrace:  []byte(`GET http://rapidpro.io/`),
		Response:      nil,
		ResponseTrace: nil,
		StartTime:     dates.Now(),
		EndTime:       dates.Now().Add(s.delay),
	}, nil
}

func TestUnhealthyWebhookCalls(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	vc := rt.VK.Get()
	defer vc.Close()

	defer dates.SetNowFunc(time.Now)

	dates.SetNowFunc(dates.NewSequentialNow(time.Date(2021, 11, 17, 7, 0, 0, 0, time.UTC), time.Second))

	testFlows := testdb.ImportFlows(t, rt, testdb.Org1, "testdata/webhook_flow.json")
	flow := testFlows[0]

	oa, err := models.GetOrgAssetsWithRefresh(ctx, rt, testdb.Org1.ID, models.RefreshFlows)
	require.NoError(t, err)

	mc, contact, _ := testdb.Ann.Load(t, rt, oa)

	// webhook service with a 2 second delay
	svc := &failingWebhookService{delay: 2 * time.Second}
	eng := engine.NewBuilder().WithWebhookServiceFactory(func(flows.Engine, flows.SessionAssets) (flows.WebhookService, error) { return svc, nil }).Build()

	runFlow := func() {
		scene := runner.NewScene(mc, contact)
		scene.Engine = func(r *runtime.Runtime) flows.Engine { return eng }

		err = scene.StartSession(ctx, rt, oa, triggers.NewBuilder(flow.Reference()).Manual().Build(), true)
		require.NoError(t, err)
		err = scene.Commit(ctx, rt, oa)
		require.NoError(t, err)
	}

	// start the flow twice
	for range 2 {
		runFlow()
	}

	healthySeries := vkutil.NewIntervalSeries("webhooks:healthy", time.Minute*5, 4)
	unhealthySeries := vkutil.NewIntervalSeries("webhooks:unhealthy", time.Minute*5, 4)

	total, err := healthySeries.Total(ctx, vc, "1bff8fe4-0714-433e-96a3-437405bf21cf")
	assert.NoError(t, err)
	assert.Equal(t, int64(2), total)

	total, err = unhealthySeries.Total(ctx, vc, "1bff8fe4-0714-433e-96a3-437405bf21cf")
	assert.NoError(t, err)
	assert.Equal(t, int64(0), total)

	// change webhook service delay to 30 seconds and re-run flow 9 times
	svc.delay = 30 * time.Second

	for range 9 {
		runFlow()
	}

	// still no incident tho..
	total, _ = healthySeries.Total(ctx, vc, "1bff8fe4-0714-433e-96a3-437405bf21cf")
	assert.Equal(t, int64(2), total)
	total, _ = unhealthySeries.Total(ctx, vc, "1bff8fe4-0714-433e-96a3-437405bf21cf")
	assert.Equal(t, int64(9), total)

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM notifications_incident WHERE incident_type = 'webhooks:unhealthy'`).Returns(0)

	// however 1 more bad call means this node is considered unhealthy
	runFlow()

	total, _ = healthySeries.Total(ctx, vc, "1bff8fe4-0714-433e-96a3-437405bf21cf")
	assert.Equal(t, int64(2), total)
	total, _ = unhealthySeries.Total(ctx, vc, "1bff8fe4-0714-433e-96a3-437405bf21cf")
	assert.Equal(t, int64(10), total)

	// and now we have an incident
	assertdb.Query(t, rt.DB, `SELECT count(*) FROM notifications_incident WHERE incident_type = 'webhooks:unhealthy'`).Returns(1)

	var incidentID models.IncidentID
	rt.DB.Get(&incidentID, `SELECT id FROM notifications_incident`)

	// and a record of the nodes
	assertvk.SMembers(t, vc, fmt.Sprintf("incident:%d:nodes", incidentID), []string{"1bff8fe4-0714-433e-96a3-437405bf21cf"})

	// another bad call won't create another incident..
	runFlow()

	assertdb.Query(t, rt.DB, `SELECT count(*) FROM notifications_incident WHERE incident_type = 'webhooks:unhealthy'`).Returns(1)
	assertvk.SMembers(t, vc, fmt.Sprintf("incident:%d:nodes", incidentID), []string{"1bff8fe4-0714-433e-96a3-437405bf21cf"})
}
