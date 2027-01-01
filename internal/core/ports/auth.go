package ports

import (
	"context"
	"fmt"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/google/uuid"
)

var (
	ErrEmailTaken   = fmt.Errorf("email %w", errs.AlreadyExists)
	ErrUserNotFound = fmt.Errorf("user %w", errs.NotFound)

	ErrRefreshTokenNotFound = fmt.Errorf("refresh token %w", errs.NotFound)
	ErrInvalidCredentials   = fmt.Errorf("%w: invalid email or password", errs.Unauthenticated)
	ErrInvalidRefreshToken  = fmt.Errorf("%w: invalid refresh token", errs.Unauthenticated)
	ErrEmailIsUnverified    = fmt.Errorf("%w: email is unverified", errs.Unverified)

	ErrTokenNotFound      = fmt.Errorf("token %w", errs.NotFound)
	ErrTokenAlreadyExists = fmt.Errorf("token %w", errs.AlreadyExists)
)

type User struct {
	Handle     string    `json:"handle"`
	Email      string    `json:"email"`
	IsVerified bool      `json:"isVerified"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	Version    int       `json:"version"`
}

func ToUser(u *domain.User) *User {
	return &User{
		Handle:     u.Handle,
		Email:      u.Email,
		IsVerified: u.IsVerified,
		CreatedAt:  u.CreatedAt,
		UpdatedAt:  u.UpdatedAt,
		Version:    u.Version,
	}
}

type AuthStore interface {
	CreateUser(ctx context.Context, user *domain.User) error
	GetUser(ctx context.Context, id uuid.UUID) (*domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (*domain.User, error)
	UpdateUser(ctx context.Context, user *domain.User) error
	DeleteUser(ctx context.Context, id uuid.UUID) error

	CreateRefreshToken(ctx context.Context, userId uuid.UUID, tokenHash []byte, familyId uuid.UUID, parentId *uuid.UUID, expiresAt time.Time) error
	GetRefreshTokenForUpdate(ctx context.Context, tokenHash []byte) (*domain.RefreshToken, error)
	RevokeFamily(ctx context.Context, familyId uuid.UUID) (int64, error)
	RotateRefreshToken(ctx context.Context, id uuid.UUID) error
	RevokeFamilyOf(ctx context.Context, tokenHash []byte) error

	WithTx(ctx context.Context, do func(context.Context) error) error
}

type TokenStore interface {
	CreateToken(ctx context.Context, token *domain.Token) error
	UseToken(ctx context.Context, kind domain.TokenKind, hash string) (uuid.UUID, error)
	RevokeToken(ctx context.Context, hash string) error
}

type AuthService interface {
	Register(ctx context.Context, req RegisterRequest) (RegisterResponse, error)
	Login(ctx context.Context, req LoginRequest) (LoginResponse, error)
	Logout(ctx context.Context, req LogoutRequest) (LogoutResponse, error)
	Refresh(ctx context.Context, req RefreshRequest) (RefreshResponse, error)

	GetUser(ctx context.Context, req GetUserRequest) (GetUserResponse, error)
	SendVerification(ctx context.Context, req SendVerificationRequest) (SendVerificationResponse, error)
	VerifyUser(ctx context.Context, req VerifyRequest) (VerifyResponse, error)
	ForgotPassword(ctx context.Context, req ForgotPasswordRequest) (ForgotPasswordResponse, error)
	ResetPassword(ctx context.Context, req ResetPasswordRequest) (ResetPasswordResponse, error)
}

type TokenUser struct {
	Id uuid.UUID
}

type AuthVerifier interface {
	Verify(token string) (TokenUser, error)
}

type RegisterRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Handle   string `json:"handle" validate:"required,min=3,max=32"`
	Password string `json:"password" validate:"required,min=8,max=128"`
}

type RegisterResponse struct {
	User *User `json:"user"`
}

type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=8,max=128"`
}

type LoginResponse struct {
	Access    string        `json:"access"`
	ExpiresIn time.Duration `json:"expiresIn"`
	Refresh   string        `json:"refresh"`
}

type LogoutRequest struct {
	Token string `json:"token"`
}

type LogoutResponse struct {
	Message string `json:"message"`
}

type RefreshRequest struct {
	Token string `json:"token"`
}

type RefreshResponse struct {
	Access    string        `json:"access"`
	ExpiresIn time.Duration `json:"expiresIn"`
	Refresh   string        `json:"refresh"`
}

type GetUserRequest struct {
	Id uuid.UUID
}

type GetUserResponse struct {
	User *User `json:"user"`
}

type VerifyRequest struct {
	Token string `json:"token" form:"token" validate:"required,len=43"`
}

type VerifyResponse struct {
	Message string `json:"message"`
}

type SendVerificationRequest struct {
	Email string `json:"email" validate:"required,email"`
}

type SendVerificationResponse struct {
	Message string `json:"message"`
}

type ForgotPasswordRequest struct {
	Email string `json:"email" validate:"required,email"`
}

type ForgotPasswordResponse struct {
	Message string `json:"message"`
}

type ResetPasswordRequest struct {
	Token    string `json:"token" validate:"required,len=43"`
	Password string `json:"password" validate:"required,min=8,max=128"`
}

type ResetPasswordResponse struct {
	Message string `json:"message"`
}

type ChangePasswordResponse struct {
	Message string `json:"message"`
}
