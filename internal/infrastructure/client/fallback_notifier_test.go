package client

import (
	"context"
	"errors"
	"testing"

	"link-tracker/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockBotNotifier struct {
	calls int
	err   error
}

func (m *mockBotNotifier) Notify(_ context.Context, _ domain.LinkUpdate) error {
	m.calls++
	return m.err
}

func TestFallbackBotNotifier_PrimarySuccess(t *testing.T) {
	t.Parallel()

	primary := &mockBotNotifier{}
	secondary := &mockBotNotifier{}
	n := &fallbackBotNotifier{
		primary:   primary,
		secondary: secondary,
	}

	err := n.Notify(context.Background(), domain.LinkUpdate{URL: "https://github.com/a/b"})
	require.NoError(t, err)
	assert.Equal(t, 1, primary.calls)
	assert.Equal(t, 0, secondary.calls)
}

func TestFallbackBotNotifier_PrimaryFailedFallbackSuccess(t *testing.T) {
	t.Parallel()

	primary := &mockBotNotifier{err: errors.New("http unavailable")}
	secondary := &mockBotNotifier{}
	n := &fallbackBotNotifier{
		primary:   primary,
		secondary: secondary,
	}

	err := n.Notify(context.Background(), domain.LinkUpdate{URL: "https://github.com/a/b"})
	require.NoError(t, err)
	assert.Equal(t, 1, primary.calls)
	assert.Equal(t, 1, secondary.calls)
}

func TestFallbackBotNotifier_BothFailed(t *testing.T) {
	t.Parallel()

	primary := &mockBotNotifier{err: errors.New("http unavailable")}
	secondary := &mockBotNotifier{err: errors.New("kafka unavailable")}
	n := &fallbackBotNotifier{
		primary:   primary,
		secondary: secondary,
	}

	err := n.Notify(context.Background(), domain.LinkUpdate{URL: "https://github.com/a/b"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "http unavailable")
	assert.Contains(t, err.Error(), "kafka unavailable")
	assert.Equal(t, 1, primary.calls)
	assert.Equal(t, 1, secondary.calls)
}
