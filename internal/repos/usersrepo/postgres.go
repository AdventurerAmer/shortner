package usersrepo

import (
	"context"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

type postgresRepo struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) ports.UsersRepository {
	return &postgresRepo{
		pool: pool,
	}
}

func (repo *postgresRepo) Create(ctx context.Context, user *domain.User) error {
	query := `
		INSERT INTO users (email, password_hash, display_name, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`
	row := postgres.QueryRow(ctx, repo.pool, query, user.Email, user.PasswordHash, user.DisplayName, user.CreatedAt, user.UpdatedAt)
	if err := row.Scan(&user.Id); err != nil {
		return err
	}

	return nil
}

func (repo *postgresRepo) Get(ctx context.Context, id string) (*domain.User, error) {
	query := `
		SELECT email, password_hash, display_name, is_verified, is_pending_delete, created_at, updated_at, version 
		FROM users 
		WHERE id = $1`

	row := postgres.QueryRow(ctx, repo.pool, query, id)

	user := domain.User{
		Id: id,
	}
	if err := row.Scan(&user.Email, &user.PasswordHash, &user.DisplayName, &user.IsVerified, &user.IsPendingDelete, &user.CreatedAt, &user.UpdatedAt, &user.Version); err != nil {
		return nil, err
	}
	return &user, nil
}

func (repo *postgresRepo) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	query := `
		SELECT id, password_hash, display_name, is_verified, is_pending_delete, created_at, updated_at, version 
		FROM users 
		WHERE email = $1`
	row := postgres.QueryRow(ctx, repo.pool, query, email)
	user := domain.User{
		Email: email,
	}
	if err := row.Scan(&user.Id, &user.PasswordHash, &user.DisplayName, &user.IsVerified, &user.IsPendingDelete, &user.CreatedAt, &user.UpdatedAt, &user.Version); err != nil {
		return nil, err
	}
	return &user, nil
}

func (repo *postgresRepo) Update(ctx context.Context, user *domain.User) error {
	query := `
		UPDATE users
		SET email = $1, password_hash = $2, display_name = $3, is_verified = $4, is_pending_delete = $5, updated_at = $6, version = version + 1
		WHERE id = $7 AND version = $8
		RETURNING version
	`
	row := postgres.QueryRow(ctx, repo.pool, query, user.Email, user.PasswordHash, user.DisplayName, user.IsVerified, user.IsPendingDelete, user.UpdatedAt, user.Id, user.Version)
	if err := row.Scan(&user.Version); err != nil {
		return err
	}
	return nil
}

func (repo *postgresRepo) Delete(ctx context.Context, id string) error {
	query := `
		DELETE FROM users
		WHERE id = $1
	`
	if _, err := postgres.Exec(ctx, repo.pool, query, id); err != nil {
		return err
	}
	return nil
}
