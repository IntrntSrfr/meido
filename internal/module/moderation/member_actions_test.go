package moderation

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMuteDuration(t *testing.T) {
	for _, input := range []string{"", "0", "59s", "673h", "1day"} {
		_, err := muteDuration(input)
		require.Error(t, err, input)
	}

	for input, expected := range map[string]time.Duration{
		"1m":    time.Minute,
		"1h30m": 90 * time.Minute,
		"672h":  28 * 24 * time.Hour,
	} {
		duration, err := muteDuration(input)
		require.NoError(t, err)
		require.Equal(t, expected, duration)
	}
}
