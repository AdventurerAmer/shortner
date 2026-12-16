package events

import (
	"context"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/logging"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	relayBatch = 100
	relayEvery = 5 * time.Second
)

func Add(ctx context.Context, tx pgx.Tx, e domain.Event) error {
	query := `
		INSERT INTO outbox(user_id, type, payload)
		VALUES($1, $2, $3)
	`
	if _, err := tx.Exec(ctx, query, e.UserId, e.Type, e.Payload); err != nil {
		return err
	}
	notify := `SELECT pg_notify('outbox', '')`
	_, err := tx.Exec(ctx, notify)
	return err
}

type Relay struct {
	pool   *pgxpool.Pool
	bus    *Bus
	logger *logging.Logger
}

func NewRelay(pool *pgxpool.Pool, bus *Bus, logger *logging.Logger) *Relay {
	return &Relay{pool: pool, bus: bus, logger: logger}
}

func (r *Relay) Run(ctx context.Context) error {
	wake := make(chan struct{}, 1)
	go r.listen(ctx, wake)
	for {
		n, err := r.drain(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			r.logger.WarnContext(ctx, "outbox: not published yet", "error", err)
		}
		if n == relayBatch {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-wake:
		case <-time.After(relayEvery):
		}
	}
}

func (r *Relay) listen(ctx context.Context, wake chan<- struct{}) {
	for {
		err := r.pool.AcquireFunc(ctx, func(c *pgxpool.Conn) error {
			if _, err := c.Exec(ctx, "LISTEN outbox"); err != nil {
				return err
			}
			for {
				if _, err := c.Conn().WaitForNotification(ctx); err != nil {
					return err
				}
				select {
				case wake <- struct{}{}:
				default:
				}
			}
		})
		if ctx.Err() != nil {
			return
		}

		r.logger.WarnContext(ctx, "outbox: not listening, waiting for a few seconds instead", "err", err)

		select {
		case <-ctx.Done():
		case <-time.After(relayEvery):
		}
	}
}

func (r *Relay) drain(ctx context.Context) (int, error) {
	var sent []uuid.UUID
	var failed error
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		const grab = `
			SELECT id, user_id, type, payload, created_at FROM outbox
			WHERE published_at IS NULL ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED
		`
		rows, err := tx.Query(ctx, grab, relayBatch)
		if err != nil {
			return err
		}
		coll := func(row pgx.CollectableRow) (e domain.Event, err error) {
			err = row.Scan(&e.Id, &e.UserId, &e.Type, &e.Payload, &e.CreatedAt)
			return e, err
		}
		batch, err := pgx.CollectRows(rows, coll)
		if err != nil {
			return err
		}
		for _, e := range batch {
			if failed = r.bus.publish(ctx, e); failed != nil {
				break
			}
			sent = append(sent, e.Id)
		}

		const mark = `UPDATE outbox SET published_at = now() WHERE id = ANY($1)`
		_, err = tx.Exec(ctx, mark, sent)
		return err
	})
	if err != nil {
		return 0, err
	}
	if len(sent) > 0 {
		r.logger.InfoContext(ctx, "outbox: published", "events", len(sent))
	}
	return len(sent), failed
}
