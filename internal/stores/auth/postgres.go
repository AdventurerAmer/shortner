package auth

import (
	"context"
	"errors"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

func (repo *Postgres) CreateUser(ctx context.Context, u *domain.User) error {
	query := `
		INSERT INTO users (handle, email, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, is_verified, is_pending_delete, created_at, updated_at, version
	`
	row := postgres.QueryRow(ctx, repo.pool, query, u.Handle, u.Email, u.PasswordHash)

	if err := row.Scan(&u.Id, &u.IsVerified, &u.IsPendingDelete,
		&u.CreatedAt, &u.UpdatedAt, &u.Version); err != nil {
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
			return ports.ErrEmailTaken // unique_violation
		}
		return err
	}

	return nil
}

func (repo *Postgres) GetUser(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	query := `
		SELECT handle, email, password_hash, is_verified, is_pending_delete, created_at, updated_at, version 
		FROM users 
		WHERE id = $1`
	row := postgres.QueryRow(ctx, repo.pool, query, id)

	u := domain.User{Id: id}
	if err := row.Scan(&u.Handle, &u.Email, &u.PasswordHash, &u.IsVerified, &u.IsPendingDelete, &u.CreatedAt, &u.UpdatedAt, &u.Version); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ports.ErrUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (repo *Postgres) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	query := `
		SELECT id, handle, password_hash, is_verified, is_pending_delete, created_at, updated_at, version 
		FROM users 
		WHERE email = $1`
	row := postgres.QueryRow(ctx, repo.pool, query, email)
	u := domain.User{Email: email}
	if err := row.Scan(&u.Id, &u.Handle, &u.PasswordHash, &u.IsVerified, &u.IsPendingDelete, &u.CreatedAt, &u.UpdatedAt, &u.Version); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ports.ErrUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (repo *Postgres) UpdateUser(ctx context.Context, u *domain.User) error {
	query := `
		UPDATE users
		SET handle = $1, email = $2, password_hash = $3, is_verified = $4, is_pending_delete = $5, updated_at = $6, version = version + 1
		WHERE id = $7 AND version = $8
		RETURNING version
	`
	row := postgres.QueryRow(ctx, repo.pool, query, u.Handle, u.Email, u.PasswordHash, u.IsVerified, u.IsPendingDelete, u.UpdatedAt, u.Id, u.Version)
	if err := row.Scan(&u.Version); err != nil {
		return err
	}
	return nil
}

func (repo *Postgres) DeleteUser(ctx context.Context, id uuid.UUID) error {
	query := `
		DELETE FROM users
		WHERE id = $1
	`
	if _, err := postgres.Exec(ctx, repo.pool, query, id); err != nil {
		return err
	}
	return nil
}

func (repo *Postgres) CreateRefreshToken(ctx context.Context, userId uuid.UUID, tokenHash []byte, familyId uuid.UUID, parentId *uuid.UUID, expiresAt time.Time) error {
	query := `
		INSERT INTO refresh_tokens (user_id, token_hash, family_id, parent_id, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`
	if _, err := postgres.Exec(ctx, repo.pool, query, userId, tokenHash, familyId, parentId, expiresAt); err != nil {
		return err
	}

	return nil
}

func (repo *Postgres) GetRefreshTokenForUpdate(ctx context.Context, tokenHash []byte) (*domain.RefreshToken, error) {
	query := `
		SELECT id, user_id, family_id, parent_id, rotated_at, revoked_at, expires_at, created_at
		FROM refresh_tokens
		WHERE token_hash = $1
		FOR UPDATE
	`
	t := domain.RefreshToken{TokenHash: tokenHash}
	if err := postgres.QueryRow(ctx, repo.pool, query, tokenHash).Scan(
		&t.Id, &t.UserId, &t.FamilyId, &t.ParentId,
		&t.RotatedAt, &t.RevokedAt, &t.ExpiresAt, &t.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ports.ErrRefreshTokenNotFound
		}
		return nil, err
	}
	return &t, nil
}

func (repo *Postgres) RevokeFamily(ctx context.Context, familyId uuid.UUID) (int64, error) {
	query := `
		UPDATE refresh_tokens SET revoked_at = now()
		WHERE family_id = $1 AND revoked_at IS NULL`
	result, err := postgres.Exec(ctx, repo.pool, query, familyId)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}

func (repo *Postgres) RevokeFamilyOf(ctx context.Context, tokenHash []byte) error {
	query := `
		UPDATE refresh_tokens SET revoked_at = now()
		WHERE revoked_at IS NULL
  		AND family_id = (SELECT t.family_id FROM refresh_tokens t WHERE t.token_hash = $1)
	`
	if _, err := postgres.Exec(ctx, repo.pool, query, tokenHash); err != nil {
		return err
	}
	return nil
}

func (repo *Postgres) RotateRefreshToken(ctx context.Context, id uuid.UUID) error {
	query := `
		UPDATE refresh_tokens SET rotated_at = now()
		WHERE id = $1`
	if _, err := postgres.Exec(ctx, repo.pool, query, id); err != nil {
		return err
	}
	return nil
}

func (repo *Postgres) CreateToken(ctx context.Context, token *domain.Token) error {
	query := `
		INSERT INTO tokens (kind, user_id, hash, expires_at)
		SELECT $1, $2, $3, $4
		WHERE NOT EXISTS (
			SELECT 1 FROM tokens 
			WHERE kind = $1 AND user_id = $2 AND expires_at > now() 
		)
		RETURNING id, created_at
	`
	row := postgres.QueryRow(ctx, repo.pool, query,
		token.Kind, token.UserId, token.Hash, token.ExpiresAt)
	if err := row.Scan(&token.Id, &token.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrTokenAlreadyExists
		}
		return err
	}

	return nil
}

func (repo *Postgres) UseToken(ctx context.Context, kind domain.TokenKind, hash string) (uuid.UUID, error) {
	query := `
		UPDATE tokens
		SET used_at = now()
		WHERE kind = $1 AND hash = $2 AND expires_at > now() AND used_at IS NULL AND revoked_at IS NULL
		RETURNING user_id
		`
	var userId uuid.UUID
	row := postgres.QueryRow(ctx, repo.pool, query, kind, hash)
	if err := row.Scan(&userId); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.UUID{}, ports.ErrTokenNotFound
		}
		return uuid.UUID{}, err
	}
	return userId, nil
}

func (repo *Postgres) RevokeToken(ctx context.Context, hash string) error {
	query := `
		UPDATE tokens
		SET revoked_at = now()
		WHERE hash = $1 AND expires_at > now() AND used_at IS NULL AND revoked_at IS NULL
	`
	result, err := postgres.Exec(ctx, repo.pool, query, hash)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ports.ErrTokenNotFound
	}
	return nil
}

func (repo *Postgres) WithTx(ctx context.Context, fn func(tctx context.Context) error) error {
	return postgres.WithTx(ctx, repo.pool, fn)
}
