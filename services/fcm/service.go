// Package fcm is a client for sending messages with the Firebase Cloud Messaging HTTP v1 API.
package fcm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/nyaruka/gocommon/httpx"
	"github.com/nyaruka/gocommon/jsonx"
	"github.com/nyaruka/gocommon/stringsx"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const scope = "https://www.googleapis.com/auth/firebase.messaging"

const sendURL = "https://fcm.googleapis.com/v1/projects/%s/messages:send"

// error responses are small JSON documents, so anything bigger is something else, e.g. a proxy's HTML error page
const (
	maxResponseBytes = 32 * 1024
	maxErrorBody     = 256
)

// ErrUnregistered is returned when a registration token will never work, e.g. because the app was uninstalled or the
// token belongs to another sender, so it should be forgotten rather than retried.
var ErrUnregistered = errors.New("registration token is unregistered")

// Message is a message to a single device
type Message struct {
	Token   string            `json:"token"`
	Data    map[string]string `json:"data,omitempty"`
	Android *AndroidConfig    `json:"android,omitempty"`
}

// AndroidConfig is the Android specific delivery options of a message
type AndroidConfig struct {
	Priority    string `json:"priority,omitempty"`
	CollapseKey string `json:"collapse_key,omitempty"`
}

type errorResponse struct {
	Error struct {
		Message string `json:"message"`
		Status  string `json:"status"`
		Details []struct {
			ErrorCode       string `json:"errorCode"`
			FieldViolations []struct {
				Field string `json:"field"`
			} `json:"fieldViolations"`
		} `json:"details"`
	} `json:"error"`
}

// NewRetries creates a retry config for sends with the given backoffs
func NewRetries(backoffs ...time.Duration) *httpx.RetryConfig {
	return &httpx.RetryConfig{Backoffs: backoffs, Jitter: 0.25, ShouldRetry: ShouldRetry}
}

// ShouldRetry retries a send on a network error or a transient error status. Sends aren't idempotent requests so
// httpx.DefaultShouldRetry wouldn't retry them, but a repeated nudge is harmless. Any other error, e.g. UNREGISTERED,
// will fail the same way again.
func ShouldRetry(request *http.Request, response *http.Response, withDelay time.Duration) bool {
	if response == nil {
		return true
	}

	switch response.StatusCode {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusServiceUnavailable:
		// don't hold up the caller for longer than we planned to wait
		if retryAfter := response.Header.Get("Retry-After"); retryAfter != "" {
			return httpx.ParseRetryAfter(retryAfter) <= withDelay
		}
		return true
	}
	return false
}

// Service sends messages as the Firebase project of a service account
type Service struct {
	httpClient *http.Client
	projectID  string
}

// NewService creates a new service from service account credentials JSON. The given client makes both the token and
// send requests, and only sends are retried.
func NewService(httpClient *http.Client, retries *httpx.RetryConfig, credentialsJSON []byte) (*Service, error) {
	creds := &struct {
		ProjectID string `json:"project_id"`
	}{}
	if err := json.Unmarshal(credentialsJSON, creds); err != nil {
		return nil, fmt.Errorf("error parsing credentials: %w", err)
	}
	if creds.ProjectID == "" {
		return nil, errors.New("credentials have no project_id")
	}

	cfg, err := google.JWTConfigFromJSON(credentialsJSON, scope)
	if err != nil {
		return nil, fmt.Errorf("error parsing credentials: %w", err)
	}
	// otherwise we wouldn't find out until the first token request
	if cfg.Email == "" || len(cfg.PrivateKey) == 0 {
		return nil, errors.New("credentials have no client_email or private_key")
	}

	// the token source outlives any one request, so it gets a context that's never canceled
	tokenCtx := context.WithValue(context.Background(), oauth2.HTTPClient, httpClient)

	authClient := &http.Client{
		Transport: &oauth2.Transport{Source: cfg.TokenSource(tokenCtx), Base: httpx.WithRetries(httpClient.Transport, retries)},
		Timeout:   httpClient.Timeout,
	}

	return &Service{httpClient: authClient, projectID: creds.ProjectID}, nil
}

// Send sends the given message
func (s *Service) Send(ctx context.Context, msg *Message) error {
	payload := jsonx.MustMarshal(map[string]any{"message": msg})

	req, _ := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf(sendURL, s.projectID), bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("error calling FCM: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("error reading FCM response: %w", err)
	}
	if resp.StatusCode == http.StatusOK {
		return nil
	}

	er := &errorResponse{}
	if err := json.Unmarshal(body, er); err != nil || er.Error.Status == "" {
		return fmt.Errorf("error calling FCM, got status %d: %s",
			resp.StatusCode, stringsx.TruncateEllipsis(string(body), maxErrorBody))
	}
	for _, d := range er.Error.Details {
		if d.ErrorCode == "UNREGISTERED" || d.ErrorCode == "SENDER_ID_MISMATCH" {
			return ErrUnregistered
		}

		// INVALID_ARGUMENT is also returned for a bad payload, so only the token being named as invalid means it's dead
		for _, v := range d.FieldViolations {
			if v.Field == "message.token" {
				return ErrUnregistered
			}
		}
	}
	return fmt.Errorf("error calling FCM: %s: %s", er.Error.Status, er.Error.Message)
}
