package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type txnContextKey struct{}

type TxnFunc func(ctx context.Context) error

func TxFromContext(ctx context.Context) pgx.Tx {
	tx, _ := ctx.Value(txnContextKey{}).(pgx.Tx)
	return tx
}

func WithTx(ctx context.Context, pool *pgxpool.Pool, do TxnFunc) error {
	tx := TxFromContext(ctx)
	if tx != nil {
		return do(ctx)
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx)

	dctx := context.WithValue(ctx, txnContextKey{}, tx)
	if err := do(dctx); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}
