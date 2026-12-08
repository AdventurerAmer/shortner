package authrepo

import (
	"context"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type postgresRepo struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) ports.AuthRepository {
	return &postgresRepo{pool: pool}
}

func (repo *postgresRepo) Create(ctx context.Context, user *domain.User) error {
	query := `
		INSERT INTO users (email, password_hash, handle, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`
	row := postgres.QueryRow(ctx, repo.pool, query, user.Email, user.PasswordHash, user.Handle, user.CreatedAt, user.UpdatedAt)
	if err := row.Scan(&user.Id); err != nil {
		return err
	}

	return nil
}

func (repo *postgresRepo) Get(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	query := `
		SELECT email, password_hash, handle, is_verified, is_pending_delete, created_at, updated_at, version 
		FROM users 
		WHERE id = $1`

	row := postgres.QueryRow(ctx, repo.pool, query, id)

	user := domain.User{Id: id}
	if err := row.Scan(&user.Email, &user.PasswordHash, &user.Handle, &user.IsVerified, &user.IsPendingDelete, &user.CreatedAt, &user.UpdatedAt, &user.Version); err != nil {
		return nil, err
	}
	return &user, nil
}

func (repo *postgresRepo) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	query := `
		SELECT id, password_hash, handle, is_verified, is_pending_delete, created_at, updated_at, version 
		FROM users 
		WHERE email = $1`
	row := postgres.QueryRow(ctx, repo.pool, query, email)
	user := domain.User{
		Email: email,
	}
	if err := row.Scan(&user.Id, &user.PasswordHash, &user.Handle, &user.IsVerified, &user.IsPendingDelete, &user.CreatedAt, &user.UpdatedAt, &user.Version); err != nil {
		return nil, err
	}
	return &user, nil
}

func (repo *postgresRepo) Update(ctx context.Context, user *domain.User) error {
	query := `
		UPDATE users
		SET email = $1, password_hash = $2, handle = $3, is_verified = $4, is_pending_delete = $5, updated_at = $6, version = version + 1
		WHERE id = $7 AND version = $8
		RETURNING version
	`
	row := postgres.QueryRow(ctx, repo.pool, query, user.Email, user.PasswordHash, user.Handle, user.IsVerified, user.IsPendingDelete, user.UpdatedAt, user.Id, user.Version)
	if err := row.Scan(&user.Version); err != nil {
		return err
	}
	return nil
}

func (repo *postgresRepo) Delete(ctx context.Context, id uuid.UUID) error {
	query := `
		DELETE FROM users
		WHERE id = $1
	`
	if _, err := postgres.Exec(ctx, repo.pool, query, id); err != nil {
		return err
	}
	return nil
}

func (repo *postgresRepo) CreateRefreshToken(ctx context.Context,
	userId uuid.UUID, tokenHash []byte, familyId uuid.UUID, parentId *uuid.UUID, expiresAt time.Time) error {
	query := `
		INSERT INTO refresh_tokens (user_id, token_hash, family_id, parent_id, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`
	if _, err := postgres.Exec(ctx, repo.pool, query, userId, tokenHash, familyId, parentId, expiresAt); err != nil {
		return err
	}

	return nil
}

func (repo *postgresRepo) GetRefreshTokenForUpdate(ctx context.Context, tokenHash []byte) (*domain.RefreshToken, error) {
	query := `
		SELECT id, user_id, family_id, parent_id, rotated_at, revoked_at, expires_at, created_at
		FROM refresh_tokens
		WHERE token_hash = $1
		FOR UPDATE
	`
	t := domain.RefreshToken{
		TokenHash: tokenHash,
	}
	if err := postgres.QueryRow(ctx, repo.pool, query, tokenHash).Scan(
		&t.Id, &t.UserId, &t.FamilyId, &t.ParentId,
		&t.RotatedAt, &t.RevokedAt, &t.ExpiresAt, &t.CreatedAt); err != nil {
		return nil, nil
	}
	return &t, nil
}

func (repo *postgresRepo) RevokeFamily(ctx context.Context, familyId uuid.UUID) (int64, error) {
	query := `
		UPDATE refresh_tokens SET revoked_at = now()
		WHERE family_id = $1 AND revoked_at IS NULL`
	result, err := postgres.Exec(ctx, repo.pool, query, familyId)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}

func (repo *postgresRepo) RevokeFamilyOf(ctx context.Context, tokenHash []byte) error {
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

func (repo *postgresRepo) RotateRefreshToken(ctx context.Context, id uuid.UUID) error {
	query := `
		UPDATE refresh_tokens SET rotated_at = now()
		WHERE id = $1`
	if _, err := postgres.Exec(ctx, repo.pool, query, id); err != nil {
		return err
	}
	return nil
}

func (repo *postgresRepo) WithTx(ctx context.Context, fn func(tctx context.Context) error) error {
	return postgres.WithTx(ctx, repo.pool, fn)
}
