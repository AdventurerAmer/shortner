package infra

import (
	"context"
	"fmt"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/redis/go-redis/v9"
)

type redisConfigWrapper struct {
	config.Redis
}

func (cfg *redisConfigWrapper) Connect(ctx context.Context) (Disconnecter, error) {
	opts, err := redis.ParseURL(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("redis parse url: %w", err)
	}
	client := redis.NewClient(opts)
	if _, err := client.Ping(ctx).Result(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return &Redis{Client: client}, nil
}

type Redis struct {
	Client *redis.Client
}

func (r *Redis) Disconnect(ctx context.Context) error {
	errCh := make(chan error)
	go func() {
		if err := r.Client.Close(); err != nil {
			errCh <- fmt.Errorf("redis close: %w", err)
		}
		errCh <- nil
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-errCh:
		return err
	}
}
