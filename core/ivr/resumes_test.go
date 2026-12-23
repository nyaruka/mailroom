package ivr

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error {
	b.closed = true
	return nil
}

type failingDownloadService struct {
	Service
	bodies []*trackedBody
}

func (s *failingDownloadService) DownloadMedia(ctx context.Context, url string) (*http.Response, error) {
	body := &trackedBody{Reader: strings.NewReader("not found")}
	s.bodies = append(s.bodies, body)
	return &http.Response{StatusCode: http.StatusNotFound, Body: body}, nil
}

func TestBuildMsgResumeDownloadFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	svc := &failingDownloadService{}
	resume := InputResume{Attachment: "audio/mp3:http://example.com/recording.mp3"}

	_, _, err, _ := buildMsgResume(ctx, nil, nil, svc, nil, "", nil, nil, resume, time.Now().Add(time.Minute))
	assert.ErrorContains(t, err, "context canceled")

	// a cancelled context stops retrying, and failed attempts don't leak their connections
	if assert.Len(t, svc.bodies, 1) {
		assert.True(t, svc.bodies[0].closed)
	}
}

type hangingDownloadService struct {
	Service
}

func (s *hangingDownloadService) DownloadMedia(ctx context.Context, url string) (*http.Response, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestBuildMsgResumeDownloadDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	resume := InputResume{Attachment: "audio/mp3:http://example.com/recording.mp3"}

	_, _, err, _ := buildMsgResume(ctx, nil, nil, &hangingDownloadService{}, nil, "", nil, nil, resume, time.Now().Add(50*time.Millisecond))
	assert.ErrorIs(t, err, context.DeadlineExceeded)

	// an attempt that hangs is given up on while there's still time to respond
	assert.NoError(t, ctx.Err())
}
