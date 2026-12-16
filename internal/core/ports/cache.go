package ports

import (
	"context"
	"fmt"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
)

var (
	ErrKeyNotFound = fmt.Errorf("key %w", errs.NotFound)
)

type Cache interface {
	Get(ctx context.Context, key string, v any) error
	Put(ctx context.Context, key string, v any, TTL time.Duration) error
}

type cacheStub struct{}

func (c *cacheStub) Get(ctx context.Context, key string, v any) error {
	return ErrKeyNotFound
}

func (c *cacheStub) Put(ctx context.Context, key string, v any, TTL time.Duration) error {
	return nil
}

func NewCacheStub() Cache {
	return &cacheStub{}
}
