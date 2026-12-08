package tokensrepo

import (
	"context"
	"fmt"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type postgresRepo struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) ports.TokensRepository {
	return &postgresRepo{
		pool: pool,
	}
}

func (repo *postgresRepo) Create(ctx context.Context, token *domain.Token) error {
	query := `
		INSERT INTO tokens (type, user_id, hash, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`
	row := postgres.QueryRow(ctx, repo.pool, query, token.Type, token.UserId, token.Hash, token.CreatedAt, token.ExpiresAt)
	if err := row.Scan(&token.Id); err != nil {
		return fmt.Errorf("'row.Scan' failed: %w", err)
	}

	return nil
}

func (repo *postgresRepo) Get(ctx context.Context, tokenType domain.TokenType, hash string) (*domain.Token, error) {
	query := `
		SELECT id, user_id, created_at, expires_at, used_at, is_revoked 
		FROM tokens
		WHERE type = $1 AND hash = $2`

	row := postgres.QueryRow(ctx, repo.pool, query, tokenType, hash)

	token := domain.Token{
		Type: tokenType,
		Hash: hash,
	}
	if err := row.Scan(&token.Id, &token.UserId, &token.CreatedAt, &token.ExpiresAt, &token.UsedAt, &token.IsRevoked); err != nil {
		return nil, err
	}
	return &token, nil
}

func (repo *postgresRepo) GetLast(ctx context.Context, userId uuid.UUID, tokenType domain.TokenType) (*domain.Token, error) {
	query := `
		SELECT id, hash, created_at, expires_at, used_at, is_revoked 
		FROM tokens
		WHERE user_id = $1 AND type = $2
		ORDER BY created_at DESC
		LIMIT 1`

	row := postgres.QueryRow(ctx, repo.pool, query, userId, tokenType)

	token := domain.Token{
		Type:   tokenType,
		UserId: userId,
	}
	if err := row.Scan(&token.Id, &token.Hash, &token.CreatedAt, &token.ExpiresAt, &token.UsedAt, &token.IsRevoked); err != nil {
		return nil, err
	}
	return &token, nil
}

func (repo *postgresRepo) Update(ctx context.Context, token *domain.Token) error {
	query := `
		UPDATE tokens
		SET used_at = $1, is_revoked = $2
		WHERE id = $3
	`
	if _, err := postgres.Exec(ctx, repo.pool, query, token.UsedAt, token.IsRevoked, token.Id); err != nil {
		return err
	}
	return nil
}

func (repo *postgresRepo) Delete(ctx context.Context, id string) error {
	query := `
		DELETE FROM tokens
		WHERE id = $1
	`
	if _, err := postgres.Exec(ctx, repo.pool, query, id); err != nil {
		return err
	}
	return nil
}
