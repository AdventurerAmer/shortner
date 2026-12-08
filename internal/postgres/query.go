package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func QueryRow(ctx context.Context, pool *pgxpool.Pool, query string, args ...any) pgx.Row {
	tx := txFromContext(ctx)
	if tx == nil {
		return pool.QueryRow(ctx, query, args...)
	}
	return tx.QueryRow(ctx, query, args...)
}

func Exec(ctx context.Context, pool *pgxpool.Pool, query string, args ...any) (pgconn.CommandTag, error) {
	tx := txFromContext(ctx)
	if tx == nil {
		return pool.Exec(ctx, query, args...)
	}
	return tx.Exec(ctx, query, args...)
}
