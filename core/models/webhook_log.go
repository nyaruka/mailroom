package models

import (
	"fmt"
	"time"

	"github.com/nyaruka/gocommon/aws/dynamo"
	"github.com/nyaruka/gocommon/httpx"
	"github.com/nyaruka/gocommon/svclogs"
	"github.com/nyaruka/goflow/assets"
	"github.com/nyaruka/goflow/core/events"
)

const (
	WebhookLogTypeCalled svclogs.Type = "webhook_called"

	webhookLogDynamoTTL = time.Hour * 24 * 7
)

// WebhookLog stores the HTTP log of a webhook call made by a flow.
type WebhookLog struct {
	*svclogs.Log

	orgID    OrgID
	orgUUID  OrgUUID
	flowUUID assets.FlowUUID
}

// NewWebhookLog creates a new webhook log from the given event, sharing its UUID so the two can be tied together. The
// call has already been made and its trace redacted by the engine, so the log is built from the event as it is.
func NewWebhookLog(org *Org, flowUUID assets.FlowUUID, event *events.WebhookCalled) *WebhookLog {
	return &WebhookLog{
		Log: &svclogs.Log{
			UUID:      svclogs.UUID(event.UUID()),
			Type:      WebhookLogTypeCalled,
			HttpLogs:  []*httpx.Log{{LogWithoutTime: event.LogWithoutTime, CreatedOn: event.CreatedOn()}},
			Errors:    []*svclogs.Error{},
			CreatedOn: event.CreatedOn(),
			Elapsed:   time.Duration(event.ElapsedMS) * time.Millisecond,
		},
		orgID:    org.ID(),
		orgUUID:  org.UUID(),
		flowUUID: flowUUID,
	}
}

// WebhookLogDynamoKey returns the DynamoDB key for the webhook log with the given UUID
func WebhookLogDynamoKey(orgUUID OrgUUID, logUUID svclogs.UUID) dynamo.Key {
	return dynamo.Key{
		PK: fmt.Sprintf("org#%s#whk#%s", orgUUID, logUUID[35:36]), // 16 buckets for each org
		SK: fmt.Sprintf("log#%s", logUUID),
	}
}

func (l *WebhookLog) DynamoKey() dynamo.Key {
	return WebhookLogDynamoKey(l.orgUUID, l.UUID)
}

func (l *WebhookLog) MarshalDynamo() (*dynamo.Item, error) {
	type DataGZ struct {
		HttpLogs []*httpx.Log     `json:"http_logs"`
		Errors   []*svclogs.Error `json:"errors"`
	}

	dataGZ, err := dynamo.MarshalJSONGZ(&DataGZ{HttpLogs: l.HttpLogs, Errors: l.Errors})
	if err != nil {
		return nil, fmt.Errorf("error encoding webhook log as JSON+GZip: %w", err)
	}

	ttl := l.CreatedOn.Add(webhookLogDynamoTTL)
	call := l.HttpLogs[0]

	// everything a list of logs shows is kept uncompressed, so listing doesn't need to decompress each log
	return &dynamo.Item{
		Key:   l.DynamoKey(),
		OrgID: int(l.orgID),
		TTL:   &ttl,
		Data: map[string]any{
			"type":        l.Type,
			"flow_uuid":   l.flowUUID,
			"url":         call.URL,
			"status_code": call.StatusCode,
			"elapsed_ms":  int(l.Elapsed / time.Millisecond),
			"created_on":  l.CreatedOn,
			"is_error":    l.IsError(),
		},
		DataGZ: dataGZ,
	}, nil
}
