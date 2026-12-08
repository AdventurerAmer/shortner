package postgres

import (
	"context"
	"fmt"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type txnContextKey struct{}

func txFromContext(ctx context.Context) pgx.Tx {
	tx, _ := ctx.Value(txnContextKey{}).(pgx.Tx)
	return tx
}

func WithTx(ctx context.Context, pool *pgxpool.Pool, fn ports.TxnFunc) error {
	tx := txFromContext(ctx)
	if tx != nil {
		return fn(ctx)
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("'db.BeginTx' failed: %w", err)
	}
	defer tx.Rollback(ctx)

	dctx := context.WithValue(ctx, txnContextKey{}, tx)
	if err := fn(dctx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("'tx.Commit' failed: %w", err)
	}
	return nil
}
