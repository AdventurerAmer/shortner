package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/redis/go-redis/v9"
)

type Cache struct {
	client *redis.Client
}

func NewCache(client *redis.Client) *Cache {
	return &Cache{client: client}
}

func (r *Cache) Get(ctx context.Context, key string, v any) error {
	data, err := r.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return ports.ErrKeyNotFound
	} else if err != nil {
		return fmt.Errorf("get: %w", err)
	}

	if err := json.Unmarshal([]byte(data), v); err != nil {
		return fmt.Errorf("unmarshal: %w", err)
	}
	return err
}

func (r *Cache) Put(ctx context.Context, key string, v any, TTL time.Duration) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	if _, err := r.client.Set(ctx, key, data, TTL).Result(); err != nil {
		return fmt.Errorf("set: %w", err)
	}
	return nil
}
