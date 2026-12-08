package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/tokens"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Errors clients see. Login and refresh failures say as little as possible.
var (
	ErrEmailTaken          = fmt.Errorf("%w: email already registered", errs.AlreadyExists)
	ErrInvalidCredentials  = fmt.Errorf("%w: invalid email or password", errs.Unauthenticated)
	ErrInvalidRefreshToken = fmt.Errorf("%w: invalid refresh token", errs.Unauthenticated)
	ErrUserNotFound        = fmt.Errorf("user %w", errs.NotFound)
)

type Config struct {
	VerificationTokenManager  *tokens.Manager
	PasswordResetTokenManager *tokens.Manager

	Signer     *Signer
	RefreshTTL time.Duration

	UsersRepo ports.AuthRepository
}

type Service struct {
	Config
	dummyHash string
}

func New(cfg Config) *Service {
	return &Service{Config: cfg}
}

// NewService returns a Service that keeps users and refresh tokens in pool's
// database, and signs access tokens with signer.
func NewService(cfg Config) *Service {
	// What Login checks a password against when the email isn't registered.
	// Its password is random, and thrown away.
	dummy, _ := hashPassword(context.Background(), rand.Text()) // only fails if canceled
	return &Service{
		Config:    cfg,
		dummyHash: dummy,
	}
}

func (s *Service) Register(ctx context.Context, req ports.RegisterRequest) (ports.RegisterResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.RegisterResponse{}, err
	}

	hash, err := hashPassword(ctx, req.Password)
	if err != nil {
		return ports.RegisterResponse{}, fmt.Errorf("hash password: %w", err)
	}
	u := &domain.User{
		Handle:       req.Handle,
		Email:        req.Email,
		PasswordHash: hash,
	}
	if err := s.UsersRepo.Create(ctx, u); err != nil {
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
			return ports.RegisterResponse{}, ErrEmailTaken // unique_violation
		}
		return ports.RegisterResponse{}, fmt.Errorf("create user: %w", err)
	}
	return ports.RegisterResponse{User: domain.NewFrontendUser(u)}, nil
}

func (s *Service) Refresh(ctx context.Context, req ports.RefreshRequest) (ports.RefreshResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.RefreshResponse{}, err
	}

	var resp ports.RefreshResponse
	fn := func(tctx context.Context) error {
		old, err := s.UsersRepo.GetRefreshTokenForUpdate(tctx, hashToken(req.Token))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidRefreshToken
		}
		if err != nil {
			return fmt.Errorf("get refresh token: %w", err)
		}
		if old.RevokedAt != nil || !old.ExpiresAt.After(time.Now()) {
			return ErrInvalidRefreshToken
		}
		if old.RotatedAt != nil {
			n, err := s.UsersRepo.RevokeFamily(tctx, old.FamilyId)
			if err != nil {
				return fmt.Errorf("revoke family: %w", err)
			}
			slog.WarnContext(tctx, "refresh token reused, family revoked",
				"user_id", old.UserId, "family_id", old.FamilyId, "revoken", n)
			return ErrInvalidRefreshToken
		}
		if err := s.UsersRepo.RotateRefreshToken(tctx, old.Id); err != nil {
			return fmt.Errorf("rotate refresh token: %w", err)
		}
		resp, err = s.issue(tctx, old.UserId, old.FamilyId, &old.Id)
		if err != nil {
			return err
		}
		return nil
	}

	if err := s.UsersRepo.WithTx(ctx, fn); err != nil {
		return ports.RefreshResponse{}, fmt.Errorf("translation: %w", err)
	}

	return resp, nil
}

func (s *Service) Login(ctx context.Context, req ports.LoginRequest) (ports.LoginResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.LoginResponse{}, err
	}

	u, err := s.UsersRepo.GetByEmail(ctx, strings.TrimSpace(req.Email))
	if errors.Is(err, pgx.ErrNoRows) {
		verifyPassword(ctx, req.Password, s.dummyHash)
		return ports.LoginResponse{}, ErrInvalidCredentials
	}
	if err != nil {
		return ports.LoginResponse{}, fmt.Errorf("get user: %w", err)
	}
	ok, err := verifyPassword(ctx, req.Password, u.PasswordHash)
	if err != nil {
		return ports.LoginResponse{}, nil
	}
	if !ok {
		return ports.LoginResponse{}, ErrInvalidCredentials
	}

	tokens, err := s.issue(ctx, u.Id, uuid.New(), nil)
	if err != nil {
		return ports.LoginResponse{}, err
	}

	return ports.LoginResponse{
		Access:    tokens.Access,
		ExpiresIn: tokens.ExpiresIn,
		Refresh:   tokens.Refresh,
	}, nil
}

func (s *Service) Logout(ctx context.Context, req ports.LogoutRequest) (ports.LogoutResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.LogoutResponse{}, err
	}

	if err := s.UsersRepo.RevokeFamilyOf(ctx, hashToken(req.Token)); err != nil {
		return ports.LogoutResponse{}, fmt.Errorf("revoke family: %w", err)
	}
	return ports.LogoutResponse{}, nil
}

// User returns the user with the given ID.
func (s *Service) User(ctx context.Context, req ports.GetUserRequest) (ports.GetUserResponse, error) {
	u, err := s.UsersRepo.Get(ctx, req.Id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.GetUserResponse{}, ErrUserNotFound
	}
	if err != nil {
		return ports.GetUserResponse{}, fmt.Errorf("get user: %w", err)
	}
	user := &domain.FrontendUser{
		Email:      u.Email,
		Handle:     u.Handle,
		IsVerified: u.IsVerified,
		CreatedAt:  u.CreatedAt,
		UpdatedAt:  u.UpdatedAt,
		Version:    u.Version,
	}
	return ports.GetUserResponse{User: user}, nil
}

func (s *Service) issue(ctx context.Context, userId, family uuid.UUID, parent *uuid.UUID) (ports.RefreshResponse, error) {
	now := time.Now()
	access, err := s.Signer.Issue(userId, now)
	if err != nil {
		return ports.RefreshResponse{}, err
	}
	refresh := newRefreshToken()
	if err := s.UsersRepo.CreateRefreshToken(ctx, userId, hashToken(refresh), family, parent, now.Add(s.RefreshTTL)); err != nil {
		return ports.RefreshResponse{}, fmt.Errorf("store refresh token: %w", err)
	}
	return ports.RefreshResponse{Access: access, ExpiresIn: s.Signer.ttl, Refresh: refresh}, nil
}

func (srv *Service) VerifyUser(ctx context.Context, req ports.VerifyUserRequest) (ports.VerifyResponse, error) {
	if err := errs.Validate(req); err != nil {
		return ports.VerifyResponse{}, fmt.Errorf("validation failed: %w", err)
	}

	ok, token, err := srv.VerificationTokenManager.Check(ctx, req.Token)
	if err != nil {
		return ports.VerifyResponse{}, fmt.Errorf("VerificationTokenManager.Check")
	}

	if !ok {
		return ports.VerifyResponse{}, fmt.Errorf("%w: invalid or expired token", errs.FailedPrecondition)
	}

	txn := func(tctx context.Context) error {
		user, err := srv.UsersRepo.Get(tctx, token.UserId)
		if err != nil {
			return fmt.Errorf("'UsersRepo.GetById' failed: %w", err)
		}

		now := time.Now().UTC()
		user.IsVerified = true
		user.UpdatedAt = now
		if err := srv.UsersRepo.Update(tctx, user); err != nil {
			return fmt.Errorf("'UsersRepo.Update' failed: %w", err)
		}

		if err := srv.VerificationTokenManager.Use(ctx, token); err != nil {
			return fmt.Errorf("'VerificationTokenManager.Update' failed: %w", err)
		}

		return nil
	}
	if err := srv.UsersRepo.WithTx(ctx, txn); err != nil {
		return ports.VerifyResponse{}, fmt.Errorf("transaction failed: %w", err)
	}

	return ports.VerifyResponse{
		Message: "User was verified successfully",
	}, nil
}

func (srv *Service) SendVerification(ctx context.Context, req ports.SendVerificationRequest) (ports.SendVerificationResponse, error) {
	if err := errs.Validate(req); err != nil {
		return ports.SendVerificationResponse{}, fmt.Errorf("validation failed: %w", err)
	}

	user, err := srv.UsersRepo.GetByEmail(ctx, req.Email)
	if err != nil {
		return ports.SendVerificationResponse{}, fmt.Errorf("'UsersRepo.GetByEmail' failed: %w", err)
	}

	if user.IsVerified {
		return ports.SendVerificationResponse{}, fmt.Errorf("%w: user is already verified", errs.FailedPrecondition)
	}

	ok, err := srv.VerificationTokenManager.IsLastTokenStillValid(ctx, user.Id)
	if err != nil {
		return ports.SendVerificationResponse{}, fmt.Errorf("'VerificationTokenManager.IsLastTokenStillValid' failed: %w", err)
	}

	if ok {
		return ports.SendVerificationResponse{}, fmt.Errorf("%w: email was already sent", errs.FailedPrecondition)
	}

	txn := func(tctx context.Context) error {
		_, plain, err := srv.VerificationTokenManager.Create(ctx, user.Id)
		if err != nil {
			return fmt.Errorf("'VerificationTokenManager.Create' failed: %w", err)
		}
		_ = plain

		// e := domain.UserVerificationEvent{
		// 	Id:     uuid.NewString(),
		// 	UserId: user.Id,
		// 	Token:  plain,
		// }
		// data, err := json.Marshal(e)
		// if err != nil {
		// 	return fmt.Errorf("'json.Marshal' failed: %w", err)
		// }
		// // if err := srv.UserVerficiationProducer.Send(ctx, e.Id, data); err != nil {
		// // 	return fmt.Errorf("'UserVerficiationProducer.Send' failed: %w", err)
		// // }

		return nil
	}
	if err := srv.UsersRepo.WithTx(ctx, txn); err != nil {
		return ports.SendVerificationResponse{}, fmt.Errorf("transaction failed: %w", err)
	}

	return ports.SendVerificationResponse{
		Message: "Email was sent successfully",
	}, nil
}

func (srv *Service) ForgotPassword(ctx context.Context, req ports.ForgotPasswordRequest) (ports.ForgotPasswordResponse, error) {
	if err := errs.Validate(req); err != nil {
		return ports.ForgotPasswordResponse{}, fmt.Errorf("validation failed: %w", err)
	}

	user, err := srv.UsersRepo.GetByEmail(ctx, req.Email)
	if err != nil {
		return ports.ForgotPasswordResponse{}, fmt.Errorf("'UsersRepo.GetByEmail' failed: %w", err)
	}

	ok, err := srv.PasswordResetTokenManager.IsLastTokenStillValid(ctx, user.Id)
	if err != nil {
		return ports.ForgotPasswordResponse{}, fmt.Errorf("'PasswordResetTokenManager.IsLastTokenStillValid' failed: %w", err)
	}

	if ok {
		return ports.ForgotPasswordResponse{}, fmt.Errorf("%w: email was already sent", errs.FailedPrecondition)
	}

	txn := func(tctx context.Context) error {
		_, plain, err := srv.PasswordResetTokenManager.Create(ctx, user.Id)
		if err != nil {
			return fmt.Errorf("'PasswordResetTokenManager.Create' failed: %w", err)
		}
		_ = plain

		// e := domain.UserPasswordResetEvent{
		// 	Id:     uuid.NewString(),
		// 	UserId: user.Id,
		// 	Token:  plain,
		// }
		// data, err := json.Marshal(e)
		// if err != nil {
		// 	return fmt.Errorf("'json.Marshal' failed: %w", err)
		// }
		// if err := srv.UserPasswordResetProducer.Send(ctx, e.Id, data); err != nil {
		// 	return fmt.Errorf("'UserVerficiationProducer.Send' failed: %w", err)
		// }

		return nil
	}
	if err := srv.UsersRepo.WithTx(ctx, txn); err != nil {
		return ports.ForgotPasswordResponse{}, fmt.Errorf("transaction failed: %w", err)
	}

	return ports.ForgotPasswordResponse{
		Message: "email was send successfully",
	}, nil
}

func (srv *Service) ResetPassword(ctx context.Context, req ports.ResetPasswordRequest) (ports.ResetPasswordResponse, error) {
	if err := errs.Validate(req); err != nil {
		return ports.ResetPasswordResponse{}, fmt.Errorf("validation failed: %w", err)
	}

	ok, token, err := srv.PasswordResetTokenManager.Check(ctx, req.Token)
	if err != nil {
		return ports.ResetPasswordResponse{}, fmt.Errorf("'PasswordResetTokenManager.Check' failed: %w", err)
	}

	if !ok {
		return ports.ResetPasswordResponse{}, fmt.Errorf("%w: invalid or expired token", errs.FailedPrecondition)
	}

	passwordHash, err := hashPassword(ctx, req.Password)
	if err != nil {
		return ports.ResetPasswordResponse{}, fmt.Errorf("'PasswordHasher.Hash' failed: %w", err)
	}

	txn := func(tctx context.Context) error {
		user, err := srv.UsersRepo.Get(tctx, token.UserId)
		if err != nil {
			return fmt.Errorf("'UsersRepo.GetById' failed: %w", err)
		}

		now := time.Now().UTC()
		user.PasswordHash = passwordHash
		user.UpdatedAt = now
		if err := srv.UsersRepo.Update(tctx, user); err != nil {
			return fmt.Errorf("'UsersRepo.Update' failed: %w", err)
		}

		if err := srv.PasswordResetTokenManager.Use(ctx, token); err != nil {
			return fmt.Errorf("'PasswordResetTokenManager.Invalidate' failed: %w", err)
		}

		return nil
	}

	if err := srv.UsersRepo.WithTx(ctx, txn); err != nil {
		return ports.ResetPasswordResponse{}, fmt.Errorf("transaction failed: %w", err)
	}

	return ports.ResetPasswordResponse{
		Message: "Password was successfully reset",
	}, nil
}

func (srv *Service) ChangePassword(ctx context.Context, req ports.ChangePasswordRequest) (ports.ChangePasswordResponse, error) {
	if err := errs.Validate(req); err != nil {
		return ports.ChangePasswordResponse{}, fmt.Errorf("validation failed: %w", err)
	}

	user, err := srv.UsersRepo.Get(ctx, req.UserId)
	if err != nil {
		return ports.ChangePasswordResponse{}, fmt.Errorf("'UsersRepo.GetById' failed: %w", err)
	}

	ok, err := verifyPassword(ctx, req.CurrentPassword, user.PasswordHash)
	if err != nil {
		return ports.ChangePasswordResponse{}, fmt.Errorf("'PasswordManager.Verify' failed: %w", err)
	}
	if !ok {
		return ports.ChangePasswordResponse{}, fmt.Errorf("%w: current password isn't correct", errs.FailedPrecondition)
	}

	hash, err := hashPassword(ctx, req.NewPassword)
	if err != nil {
		return ports.ChangePasswordResponse{}, fmt.Errorf("'PasswordManager.Hash' failed: %w", err)
	}

	user.PasswordHash = hash
	user.UpdatedAt = time.Now().UTC()
	if err := srv.UsersRepo.Update(ctx, user); err != nil {
		return ports.ChangePasswordResponse{}, fmt.Errorf("'UsersRepo.Update' failed: %w", err)
	}

	return ports.ChangePasswordResponse{
		Message: "Password was changed successfully",
	}, nil
}

func newRefreshToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
