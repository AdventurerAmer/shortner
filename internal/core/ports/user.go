package ports

import (
	"context"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/google/uuid"
)

type AuthRepository interface {
	Create(ctx context.Context, user *domain.User) error
	Get(ctx context.Context, id uuid.UUID) (*domain.User, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	Update(ctx context.Context, user *domain.User) error
	Delete(ctx context.Context, id uuid.UUID) error

	CreateRefreshToken(ctx context.Context, userId uuid.UUID, tokenHash []byte, familyId uuid.UUID, parentId *uuid.UUID, expiresAt time.Time) error
	GetRefreshTokenForUpdate(ctx context.Context, tokenHash []byte) (*domain.RefreshToken, error)
	RevokeFamily(ctx context.Context, familyId uuid.UUID) (int64, error)
	RotateRefreshToken(ctx context.Context, id uuid.UUID) error
	RevokeFamilyOf(ctx context.Context, tokenHash []byte) error
	WithTx(ctx context.Context, fn func(tctx context.Context) error) error
}

type UsersService interface {
	Get(ctx context.Context, req GetUserRequest) (GetUserResponse, error)
	Update(ctx context.Context, req UpdateUserRequest) (UpdateUserResponse, error)
	Delete(ctx context.Context, req DeleteUserRequest) (DeleteUserResponse, error)
}

type GetUserRequest struct {
	Id uuid.UUID `json:"id" validate:"required"`
}

type GetUserResponse struct {
	User *domain.FrontendUser `json:"user"`
}

type UpdateUserRequest struct {
	Id     uuid.UUID `json:"id" validate:"required"`
	Handle *string   `json:"handle" validate:"omitempty,min=3,max=32"`
}

type UpdateUserResponse struct {
	User *domain.FrontendUser `json:"user"`
}

type DeleteUserRequest struct {
	Id uuid.UUID `json:"id" validate:"required"`
}

type DeleteUserResponse struct {
	Message string `json:"message"`
}
