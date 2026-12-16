package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
	"github.com/redis/go-redis/v9"
)

type Cache struct {
	client *redis.Client
}

func NewCache(client *redis.Client) *Cache {
	return &Cache{client: client}
}

func (r *Cache) Get(ctx context.Context, key string, v any) error {
	dctx, span := telemetry.NewSpan(ctx, "redis cache: get")
	defer span.End()

	data, err := r.client.Get(dctx, key).Result()
	if err == redis.Nil {
		return ports.ErrKeyNotFound
	} else if err != nil {
		span.RecordError(err)
		return fmt.Errorf("get: %w", err)
	}

	if err := json.Unmarshal([]byte(data), v); err != nil {
		span.RecordError(err)
		return fmt.Errorf("unmarshal: %w", err)
	}
	return err
}

func (r *Cache) Put(ctx context.Context, key string, v any, TTL time.Duration) error {
	dctx, span := telemetry.NewSpan(ctx, "redis cache: put")
	defer span.End()

	data, err := json.Marshal(v)
	if err != nil {
		span.RecordError(err)
		return fmt.Errorf("marshal: %w", err)
	}
	if _, err := r.client.Set(dctx, key, data, TTL).Result(); err != nil {
		span.RecordError(err)
		return fmt.Errorf("set: %w", err)
	}
	return nil
}
