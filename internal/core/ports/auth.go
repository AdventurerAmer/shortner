package ports

import (
	"context"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/google/uuid"
)

type AuthService interface {
	Register(ctx context.Context, req RegisterRequest) (RegisterResponse, error)
	Login(ctx context.Context, req LoginRequest) (LoginResponse, error)
	Refresh(ctx context.Context, req RefreshRequest) (RefreshResponse, error)

	SendVerification(ctx context.Context, req SendVerificationRequest) (SendVerificationResponse, error)
	VerifyUser(ctx context.Context, req VerifyUserRequest) (VerifyResponse, error)
	ForgotPassword(ctx context.Context, req ForgotPasswordRequest) (ForgotPasswordResponse, error)
	ResetPassword(ctx context.Context, req ResetPasswordRequest) (ResetPasswordResponse, error)
	ChangePassword(ctx context.Context, req ChangePasswordRequest) (ChangePasswordResponse, error)
}

type RegisterRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Handle   string `json:"handle" validate:"required,min=3,max=32"`
	Password string `json:"password" validate:"required,min=8,max=128"`
}

type RegisterResponse struct {
	User *domain.FrontendUser `json:"user"`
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
}

type RefreshRequest struct {
	Token string `json:"token"`
}

type RefreshResponse struct {
	Access    string        `json:"access"`
	ExpiresIn time.Duration `json:"expiresIn"`
	Refresh   string        `json:"refresh"`
}

type VerifyTokenRequest struct {
	Token string `json:"token" validate:"required"`
}

type VerifyTokenResponse struct {
	UserId string `json:"userId"`
}

type VerifyUserRequest struct {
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

type ChangePasswordRequest struct {
	UserId          uuid.UUID `json:"userId" validate:"required"`
	CurrentPassword string    `json:"currentPassword" validate:"required"`
	NewPassword     string    `json:"newPassword" validate:"required,min=8,max=128"`
}

type ChangePasswordResponse struct {
	Message string `json:"message"`
}
