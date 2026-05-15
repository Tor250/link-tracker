package client

import (
	"context"
	"errors"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/push"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractInvalidatedKeys_ArrayPayload(t *testing.T) {
	t.Parallel()

	keys, flushAll := extractInvalidatedKeys([]interface{}{
		"invalidate",
		[]interface{}{"list:chat:1", []byte("list:chat:2"), 123},
	})

	assert.False(t, flushAll)
	assert.Equal(t, []string{"list:chat:1", "list:chat:2"}, keys)
}

func TestExtractInvalidatedKeys_FlushAll(t *testing.T) {
	t.Parallel()

	keys, flushAll := extractInvalidatedKeys([]interface{}{"invalidate", nil})

	assert.True(t, flushAll)
	assert.Nil(t, keys)
}

func TestInvalidateHandler_DeleteKeys(t *testing.T) {
	t.Parallel()

	cache := &ValkeyClient{}
	cache.localCache.Store("list:chat:1", []byte("one"))
	cache.localCache.Store("list:chat:2", []byte("two"))
	cache.localCache.Store("list:chat:3", []byte("three"))

	handler := invalidateHandler{cache: cache}
	err := handler.HandlePushNotification(context.Background(), push.NotificationHandlerContext{}, []interface{}{
		"invalidate",
		[]interface{}{"list:chat:1", "list:chat:2"},
	})
	require.NoError(t, err)

	_, ok := cache.localCache.Load("list:chat:1")
	assert.False(t, ok)
	_, ok = cache.localCache.Load("list:chat:2")
	assert.False(t, ok)
	_, ok = cache.localCache.Load("list:chat:3")
	assert.True(t, ok)
}

func TestInvalidateHandler_FlushAll(t *testing.T) {
	t.Parallel()

	cache := &ValkeyClient{}
	cache.localCache.Store("list:chat:1", []byte("one"))
	cache.localCache.Store("list:chat:2", []byte("two"))

	handler := invalidateHandler{cache: cache}
	err := handler.HandlePushNotification(context.Background(), push.NotificationHandlerContext{}, []interface{}{
		"invalidate",
		nil,
	})
	require.NoError(t, err)

	empty := true
	cache.localCache.Range(func(_, _ interface{}) bool {
		empty = false
		return false
	})
	assert.True(t, empty)
}

func TestEnableTracking_Success(t *testing.T) {
	t.Parallel()

	target := &fakeTrackingTarget{}
	err := enableTracking(context.Background(), target)
	require.NoError(t, err)
	require.Len(t, target.calls, 1)

	assert.Equal(t,
		[]interface{}{"CLIENT", "TRACKING", "ON", "BCAST", "PREFIX", listCachePrefix, "NOLOOP"},
		target.calls[0],
	)
}

func TestEnableTracking_Error(t *testing.T) {
	t.Parallel()

	target := &fakeTrackingTarget{err: errors.New("boom")}
	err := enableTracking(context.Background(), target)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "enable CLIENT TRACKING")
}

type fakeTrackingTarget struct {
	calls [][]interface{}
	err   error
}

func (f *fakeTrackingTarget) Do(ctx context.Context, args ...interface{}) *redis.Cmd {
	cmd := redis.NewCmd(ctx, args...)
	if f.err != nil {
		cmd.SetErr(f.err)
	}
	f.calls = append(f.calls, append([]interface{}(nil), args...))
	return cmd
}
