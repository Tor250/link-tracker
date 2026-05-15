package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/push"
)

const listCachePrefix = "list:chat:"
const minInvalidateNotificationLength = 2

type ValkeyClient struct {
	client             *redis.ClusterClient
	ttl                time.Duration
	clientCacheEnabled bool
	localCache         sync.Map
}

func NewValkeyClient(addrs []string, ttl time.Duration, clientCacheEnabled bool) (*ValkeyClient, error) {
	valkeyClient := &ValkeyClient{
		ttl:                ttl,
		clientCacheEnabled: clientCacheEnabled,
	}

	clusterOptions := &redis.ClusterOptions{
		Addrs: addrs,
	}
	if clientCacheEnabled {
		pushProcessor := push.NewProcessor()
		if err := pushProcessor.RegisterHandler("invalidate", invalidateHandler{cache: valkeyClient}, false); err != nil {
			return nil, fmt.Errorf("register invalidate push handler: %w", err)
		}
		clusterOptions.Protocol = 3
		clusterOptions.PushNotificationProcessor = pushProcessor
		clusterOptions.OnConnect = func(ctx context.Context, cn *redis.Conn) error {
			return enableTracking(ctx, cn)
		}
	}

	rdb := redis.NewClusterClient(clusterOptions)
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("ping valkey cluster: %w", err)
	}
	valkeyClient.client = rdb
	return valkeyClient, nil
}

func (v *ValkeyClient) Set(ctx context.Context, key string, value interface{}) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("failed to marshal value: %w", err)
	}
	if setErr := v.client.Set(ctx, key, data, v.ttl).Err(); setErr != nil {
		return fmt.Errorf("failed to set value: %w", setErr)
	}
	if v.clientCacheEnabled {
		v.localCache.Store(key, data)
	}
	return nil
}

func (v *ValkeyClient) Get(ctx context.Context, key string, dest interface{}) error {
	if v.clientCacheEnabled {
		if val, ok := v.localCache.Load(key); ok {
			rawData, _ := val.([]byte)
			if unmarshalErr := json.Unmarshal(rawData, dest); unmarshalErr == nil {
				return nil
			}
		}
	}
	data, err := v.client.Get(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return fmt.Errorf("cache miss: %w", err)
		}
		return fmt.Errorf("failed to get value: %w", err)
	}
	if v.clientCacheEnabled {
		v.localCache.Store(key, []byte(data))
	}
	if unmarshalErr := json.Unmarshal([]byte(data), dest); unmarshalErr != nil {
		return fmt.Errorf("failed to unmarshal value: %w", unmarshalErr)
	}
	return nil
}

func (v *ValkeyClient) Delete(ctx context.Context, key string) error {
	if err := v.client.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("failed to delete value: %w", err)
	}
	if v.clientCacheEnabled {
		v.localCache.Delete(key)
	}
	return nil
}

func (v *ValkeyClient) EnableClientCaching(ctx context.Context) error {
	if !v.clientCacheEnabled {
		return nil
	}
	if v.client == nil {
		return errors.New("valkey client is not initialized")
	}
	if err := v.client.ForEachShard(ctx, func(ctx context.Context, shard *redis.Client) error {
		return enableTracking(ctx, shard)
	}); err != nil {
		return fmt.Errorf("enable client-side caching: %w", err)
	}
	return nil
}

func (v *ValkeyClient) Close() error {
	if err := v.client.Close(); err != nil {
		return fmt.Errorf("failed to close client: %w", err)
	}
	return nil
}

type invalidateHandler struct {
	cache *ValkeyClient
}

func (h invalidateHandler) HandlePushNotification(_ context.Context, _ push.NotificationHandlerContext, notification []interface{}) error {
	if h.cache == nil {
		return nil
	}
	keys, flushAll := extractInvalidatedKeys(notification)
	if flushAll {
		h.cache.localCache.Clear()
		return nil
	}
	for _, key := range keys {
		h.cache.localCache.Delete(key)
	}
	return nil
}

func extractInvalidatedKeys(notification []interface{}) ([]string, bool) {
	if len(notification) < minInvalidateNotificationLength {
		return nil, false
	}
	payload := notification[1]
	if payload == nil {
		return nil, true
	}

	switch data := payload.(type) {
	case []interface{}:
		keys := make([]string, 0, len(data))
		for _, item := range data {
			if key, ok := toInvalidationKey(item); ok {
				keys = append(keys, key)
			}
		}
		return keys, false
	case []string:
		return append([]string(nil), data...), false
	default:
		if key, ok := toInvalidationKey(data); ok {
			return []string{key}, false
		}
	}
	return nil, false
}

func toInvalidationKey(value interface{}) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case []byte:
		return string(v), true
	default:
		return "", false
	}
}

type trackingTarget interface {
	Do(ctx context.Context, args ...interface{}) *redis.Cmd
}

func enableTracking(ctx context.Context, target trackingTarget) error {
	if target == nil {
		return errors.New("tracking target is nil")
	}
	if err := target.Do(ctx, "CLIENT", "TRACKING", "ON", "BCAST", "PREFIX", listCachePrefix, "NOLOOP").Err(); err != nil {
		return fmt.Errorf("enable CLIENT TRACKING: %w", err)
	}
	return nil
}
