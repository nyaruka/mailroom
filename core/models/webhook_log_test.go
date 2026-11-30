package models_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/nyaruka/gocommon/aws/dynamo"
	"github.com/nyaruka/goflow/core/events"
	"github.com/nyaruka/mailroom/v26/core/models"
	"github.com/nyaruka/mailroom/v26/testsuite"
	"github.com/nyaruka/mailroom/v26/testsuite/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebhookLog(t *testing.T) {
	ctx, rt := testsuite.Runtime(t)

	oa, err := models.GetOrgAssets(ctx, rt, testdb.Org1.ID)
	require.NoError(t, err)

	readEvent := func(j string) *events.WebhookCalled {
		e, err := events.Read([]byte(j))
		require.NoError(t, err)
		return e.(*events.WebhookCalled)
	}

	evt1 := readEvent(`{
		"uuid": "01969b47-47eb-76f8-b3a5-b9dac4767741",
		"type": "webhook_called",
		"created_on": "2025-05-04T12:30:00Z",
		"url": "http://example.com/ok",
		"status": "success",
		"status_code": 200,
		"elapsed_ms": 123,
		"retries": 0,
		"request": "GET /ok HTTP/1.1",
		"response": "HTTP/1.1 200 OK\r\n\r\nOK"
	}`)
	evt2 := readEvent(`{
		"uuid": "01969b47-47eb-76f8-b3a5-b9dac476774a",
		"type": "webhook_called",
		"created_on": "2025-05-04T12:31:00Z",
		"url": "http://example.com/down",
		"status": "connection_error",
		"elapsed_ms": 5000,
		"retries": 2,
		"request": "GET /down HTTP/1.1"
	}`)

	log1 := models.NewWebhookLog(oa.Org(), testdb.Favorites.UUID, evt1)
	log2 := models.NewWebhookLog(oa.Org(), testdb.Favorites.UUID, evt2)

	assert.Equal(t, fmt.Sprintf("org#%s#whk#1", testdb.Org1.UUID), log1.DynamoKey().PK)
	assert.Equal(t, "log#01969b47-47eb-76f8-b3a5-b9dac4767741", log1.DynamoKey().SK)
	assert.Equal(t, fmt.Sprintf("org#%s#whk#a", testdb.Org1.UUID), log2.DynamoKey().PK)
	assert.False(t, log1.IsError())
	assert.True(t, log2.IsError())

	for _, l := range []*models.WebhookLog{log1, log2} {
		_, err := rt.Dynamo.Main.Queue(l)
		require.NoError(t, err)
	}
	rt.Dynamo.Main.Flush()

	item, err := dynamo.GetItem(ctx, rt.Dynamo.Main.Client(), rt.Dynamo.Main.Table(), log2.DynamoKey())
	require.NoError(t, err)
	if assert.NotNil(t, item) {
		assert.Equal(t, int(testdb.Org1.ID), item.OrgID)
		assert.Equal(t, time.Date(2025, 5, 4, 12, 31, 0, 0, time.UTC).Add(time.Hour*24*7), item.TTL.UTC())
		assert.Equal(t, map[string]any{
			"type":        "webhook_called",
			"flow_uuid":   string(testdb.Favorites.UUID),
			"url":         "http://example.com/down",
			"status_code": float64(0),
			"elapsed_ms":  float64(5000),
			"created_on":  "2025-05-04T12:31:00Z",
			"is_error":    true,
		}, item.Data)

		data, err := item.GetData()
		require.NoError(t, err)
		assert.Equal(t, []any{map[string]any{
			"url":        "http://example.com/down",
			"request":    "GET /down HTTP/1.1",
			"elapsed_ms": float64(5000),
			"retries":    float64(2),
			"sizes":      map[string]any{"request": float64(0), "response": float64(0)},
			"created_on": "2025-05-04T12:31:00Z",
		}}, data["http_logs"])
		assert.Equal(t, []any{}, data["errors"])
	}
}
