package testsuite

import (
	"context"
	"slices"

	"github.com/nyaruka/mailroom/v26/services/fcm"
)

type MockFCMClient struct {
	// list of valid FCM tokens, sending to any other fails as unregistered
	ValidTokens []string

	// log of messages sent to this client
	Messages []*fcm.Message
}

func (fc *MockFCMClient) Send(ctx context.Context, msg *fcm.Message) error {
	fc.Messages = append(fc.Messages, msg)

	if !slices.Contains(fc.ValidTokens, msg.Token) {
		return fcm.ErrUnregistered
	}
	return nil
}
