package templates

import (
	"context"
	"errors"
	"testing"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
)

func TestShouldRetrySync(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	deadlock := &pq.Error{Code: "40P01"}
	assert.True(t, shouldRetrySync(ctx, deadlock))
	assert.False(t, shouldRetrySync(ctx, errors.New("deadlock detected (SQLSTATE 40P01)")))
	cancel()
	assert.False(t, shouldRetrySync(ctx, deadlock))
}
