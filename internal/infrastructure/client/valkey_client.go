package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type ValkeyClient struct {
	client *redis.ClusterClient
	ttl    time.Duration
}

func NewValkeyClient(addrs []string, ttl time.Duration) (*ValkeyClient, error) {
	rdb := redis.NewClusterClient(&redis.ClusterOptions{
		Addrs: addrs,
	})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		return nil, fmt.Errorf("ping valkey cluster: %w", err)
	}
	return &ValkeyClient{
		client: rdb,
		ttl:    ttl,
	}, nil
}

func (v *ValkeyClient) Set(ctx context.Context, key string, value interface{}) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("failed to marshal value: %w", err)
	}
	if setErr := v.client.Set(ctx, key, data, v.ttl).Err(); setErr != nil {
		return fmt.Errorf("failed to set value: %w", setErr)
	}
	return nil
}

func (v *ValkeyClient) Get(ctx context.Context, key string, dest interface{}) error {
	data, err := v.client.Get(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return fmt.Errorf("cache miss: %w", err)
		}
		return fmt.Errorf("failed to get value: %w", err)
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
	return nil
}

func (v *ValkeyClient) Close() error {
	if err := v.client.Close(); err != nil {
		return fmt.Errorf("failed to close client: %w", err)
	}
	return nil
}
