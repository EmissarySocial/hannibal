package sender

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestIsExpired verifies the edges of a delivery's age
func TestIsExpired(t *testing.T) {

	now := time.Unix(2_000_000_000, 0)

	require.False(t, isExpired(0, now), "a task that names no time never expires")
	require.False(t, isExpired(-5, now))
	require.False(t, isExpired(now.Unix(), now))
	require.False(t, isExpired(now.Add(time.Hour).Unix(), now), "a time in the future")
	require.False(t, isExpired(now.Add(-maximumDeliveryAge).Unix(), now))
	require.True(t, isExpired(now.Add(-maximumDeliveryAge-time.Second).Unix(), now))
}
