package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/events"
	"github.com/AdventurerAmer/shortner/internal/platform/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Config struct {
	Store ports.AuthStore

	Verification  *TokenManager
	PasswordReset *TokenManager

	Signer     *Signer
	RefreshTTL time.Duration
}

type Service struct {
	Config
	dummyHash string
}

func New(cfg Config) *Service {
	return &Service{Config: cfg}
}

func NewService(cfg Config) *Service {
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

	u := domain.User{
		Handle:       strings.TrimSpace(req.Handle),
		Email:        strings.TrimSpace(req.Email),
		PasswordHash: hash,
	}

	if err := s.Store.WithTx(ctx, func(tctx context.Context) error {
		if err := s.Store.CreateUser(tctx, &u); err != nil {
			return fmt.Errorf("create user: %w", err)
		}

		t, plain, err := s.Verification.Create(tctx, u.Id)
		if err != nil {
			return fmt.Errorf("create token: %w", err)
		}

		userCreated := domain.UserCreatedV1Payload{
			Handle:                     u.Handle,
			Email:                      u.Email,
			VerificationToken:          plain,
			VerificationTokenExpiresAt: t.ExpiresAt,
		}

		payload, err := json.Marshal(userCreated)
		if err != nil {
			return fmt.Errorf("marshal event: %w", err)
		}

		e := domain.Event{
			UserId:  u.Id,
			Type:    domain.UserCreatedV1,
			Payload: payload,
		}

		if err := events.Add(tctx, postgres.TxFromContext(tctx), e); err != nil {
			return fmt.Errorf("add event: %w", err)
		}

		return nil
	}); err != nil {
		return ports.RegisterResponse{}, err
	}

	return ports.RegisterResponse{User: ports.ToUser(&u)}, nil
}

func (s *Service) Login(ctx context.Context, req ports.LoginRequest) (ports.LoginResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.LoginResponse{}, err
	}

	u, err := s.Store.GetUserByEmail(ctx, strings.TrimSpace(req.Email))
	if errors.Is(err, errs.NotFound) {
		verifyPassword(ctx, req.Password, s.dummyHash)
		return ports.LoginResponse{}, ports.ErrInvalidCredentials
	}
	if err != nil {
		return ports.LoginResponse{}, fmt.Errorf("get user: %w", err)
	}

	ok, err := verifyPassword(ctx, req.Password, u.PasswordHash)
	if err != nil {
		return ports.LoginResponse{}, err
	}

	if !ok {
		return ports.LoginResponse{}, ports.ErrInvalidCredentials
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

func (s *Service) Refresh(ctx context.Context, req ports.RefreshRequest) (ports.RefreshResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.RefreshResponse{}, err
	}

	var resp ports.RefreshResponse

	fn := func(tctx context.Context) error {
		old, err := s.Store.GetRefreshTokenForUpdate(tctx, hashToken(req.Token))
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrInvalidRefreshToken
		}
		if err != nil {
			return fmt.Errorf("get refresh token: %w", err)
		}

		if old.RevokedAt != nil || !old.ExpiresAt.After(time.Now()) {
			return ports.ErrInvalidRefreshToken
		}

		if old.RotatedAt != nil {
			n, err := s.Store.RevokeFamily(tctx, old.FamilyId)
			if err != nil {
				return fmt.Errorf("revoke family: %w", err)
			}
			slog.WarnContext(tctx, "refresh token reused, family revoked", "user_id", old.UserId,
				"family_id", old.FamilyId, "revoken", n)
			return ports.ErrInvalidRefreshToken
		}

		if err := s.Store.RotateRefreshToken(tctx, old.Id); err != nil {
			return fmt.Errorf("rotate refresh token: %w", err)
		}

		resp, err = s.issue(tctx, old.UserId, old.FamilyId, &old.Id)
		if err != nil {
			return err
		}
		return nil
	}

	if err := s.Store.WithTx(ctx, fn); err != nil {
		return ports.RefreshResponse{}, fmt.Errorf("translation: %w", err)
	}

	return resp, nil
}

func (s *Service) Logout(ctx context.Context, req ports.LogoutRequest) (ports.LogoutResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.LogoutResponse{}, err
	}

	if err := s.Store.RevokeFamilyOf(ctx, hashToken(req.Token)); err != nil {
		return ports.LogoutResponse{}, fmt.Errorf("revoke family: %w", err)
	}

	return ports.LogoutResponse{Message: "logged out"}, nil
}

func (s *Service) GetUser(ctx context.Context, req ports.GetUserRequest) (ports.GetUserResponse, error) {
	u, err := s.Store.GetUser(ctx, req.Id)
	if err != nil {
		return ports.GetUserResponse{}, err
	}
	return ports.GetUserResponse{User: ports.ToUser(u)}, nil
}

func (srv *Service) VerifyUser(ctx context.Context, req ports.VerifyRequest) (ports.VerifyResponse, error) {
	if err := errs.Validate(req); err != nil {
		return ports.VerifyResponse{}, err
	}

	txn := func(tctx context.Context) error {
		userId, err := srv.Verification.Use(tctx, req.Token)
		if err != nil {
			return fmt.Errorf("use token: %w", err)
		}

		user, err := srv.Store.GetUser(ctx, userId)
		if err != nil {
			return fmt.Errorf("get user: %w", err)
		}

		now := time.Now().UTC()
		user.IsVerified = true
		user.UpdatedAt = now
		if err := srv.Store.UpdateUser(tctx, user); err != nil {
			return fmt.Errorf("update user: %w", err)
		}

		return nil
	}
	if err := srv.Store.WithTx(ctx, txn); err != nil {
		return ports.VerifyResponse{}, fmt.Errorf("transaction failed: %w", err)
	}

	return ports.VerifyResponse{
		Message: "User was verified successfully",
	}, nil
}

func (srv *Service) SendVerification(ctx context.Context, req ports.SendVerificationRequest) (ports.SendVerificationResponse, error) {
	if err := errs.Validate(req); err != nil {
		return ports.SendVerificationResponse{}, err
	}

	user, err := srv.Store.GetUserByEmail(ctx, req.Email)
	if err != nil {
		return ports.SendVerificationResponse{}, err
	}

	if user.IsVerified {
		return ports.SendVerificationResponse{}, fmt.Errorf("%w: user is already verified", errs.FailedPrecondition)
	}

	txn := func(tctx context.Context) error {
		t, plain, err := srv.Verification.Create(tctx, user.Id)
		if err != nil {
			return fmt.Errorf("create token: %w", err)
		}

		userVerified := domain.UserVerifiedV1Payload{
			Handle:    user.Handle,
			Email:     user.Email,
			ExpiresAt: t.ExpiresAt,
			Token:     plain,
		}
		payload, err := json.Marshal(userVerified)
		if err != nil {
			return fmt.Errorf("'json.Marshal' failed: %w", err)
		}

		if err := events.Add(tctx, postgres.TxFromContext(tctx), domain.Event{
			Type:    domain.UserVerifitedV1,
			Payload: payload,
		}); err != nil {
			return fmt.Errorf("add event: %w", err)
		}

		return nil
	}
	if err := srv.Store.WithTx(ctx, txn); err != nil {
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

	user, err := srv.Store.GetUserByEmail(ctx, req.Email)
	if err != nil {
		return ports.ForgotPasswordResponse{}, fmt.Errorf("get user: %w", err)
	}

	txn := func(tctx context.Context) error {
		t, plain, err := srv.PasswordReset.Create(ctx, user.Id)
		if err != nil {
			return fmt.Errorf("create token: %w", err)
		}

		userPasswordReset := domain.PasswordResetV1Payload{
			Handle:    user.Handle,
			Email:     user.Email,
			ExpiresAt: t.ExpiresAt,
			Token:     plain,
		}
		payload, err := json.Marshal(userPasswordReset)
		if err != nil {
			return fmt.Errorf("'json.Marshal' failed: %w", err)
		}

		if err := events.Add(tctx, postgres.TxFromContext(tctx), domain.Event{
			Type:    domain.PasswordResetV1,
			Payload: payload,
		}); err != nil {
			return fmt.Errorf("add event: %w", err)
		}

		return nil
	}
	if err := srv.Store.WithTx(ctx, txn); err != nil {
		return ports.ForgotPasswordResponse{}, fmt.Errorf("transaction failed: %w", err)
	}

	return ports.ForgotPasswordResponse{
		Message: "email was send successfully",
	}, nil
}

func (srv *Service) ResetPassword(ctx context.Context, req ports.ResetPasswordRequest) (ports.ResetPasswordResponse, error) {
	if err := errs.Validate(req); err != nil {
		return ports.ResetPasswordResponse{}, err
	}

	passwordHash, err := hashPassword(ctx, req.Password)
	if err != nil {
		return ports.ResetPasswordResponse{}, fmt.Errorf("'PasswordHasher.Hash' failed: %w", err)
	}

	txn := func(tctx context.Context) error {
		userId, err := srv.PasswordReset.Use(tctx, req.Token)
		if errors.Is(err, ports.ErrTokenNotFound) {
			return fmt.Errorf("%w: invalid or expried token", errs.FailedPrecondition)
		}
		if err != nil {
			return fmt.Errorf("use token: %w", err)
		}

		user, err := srv.Store.GetUser(tctx, userId)
		if err != nil {
			return fmt.Errorf("get user: %w", err)
		}

		now := time.Now().UTC()
		user.PasswordHash = passwordHash
		user.UpdatedAt = now
		if err := srv.Store.UpdateUser(tctx, user); err != nil {
			return fmt.Errorf("update user: %w", err)
		}

		return nil
	}

	if err := srv.Store.WithTx(ctx, txn); err != nil {
		return ports.ResetPasswordResponse{}, fmt.Errorf("transaction failed: %w", err)
	}

	return ports.ResetPasswordResponse{
		Message: "Password was successfully reset",
	}, nil
}

func (s *Service) issue(ctx context.Context, userId, family uuid.UUID, parent *uuid.UUID) (ports.RefreshResponse, error) {
	now := time.Now()
	access, err := s.Signer.Issue(userId, now)
	if err != nil {
		return ports.RefreshResponse{}, err
	}
	refresh := newRefreshToken()
	if err := s.Store.CreateRefreshToken(ctx, userId, hashToken(refresh), family, parent, now.Add(s.RefreshTTL)); err != nil {
		return ports.RefreshResponse{}, fmt.Errorf("store refresh token: %w", err)
	}
	return ports.RefreshResponse{Access: access, ExpiresIn: s.Signer.ttl, Refresh: refresh}, nil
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
