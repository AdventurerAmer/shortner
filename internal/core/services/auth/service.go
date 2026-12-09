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
)

type Config struct {
	Store ports.AuthRepository

	VerificationTokenManager  *tokens.Manager
	PasswordResetTokenManager *tokens.Manager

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
	if err := s.Store.Create(ctx, &u); err != nil {
		return ports.RegisterResponse{}, fmt.Errorf("create user: %w", err)
	}

	return ports.RegisterResponse{User: ports.ToUser(&u)}, nil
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

func (s *Service) Login(ctx context.Context, req ports.LoginRequest) (ports.LoginResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.LoginResponse{}, err
	}

	u, err := s.Store.GetByEmail(ctx, strings.TrimSpace(req.Email))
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
	u, err := s.Store.Get(ctx, req.Id)
	if err != nil {
		return ports.GetUserResponse{}, err
	}
	return ports.GetUserResponse{User: ports.ToUser(u)}, nil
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

func (srv *Service) VerifyUser(ctx context.Context, req ports.VerifyRequest) (ports.VerifyResponse, error) {
	if err := errs.Validate(req); err != nil {
		return ports.VerifyResponse{}, fmt.Errorf("validation failed: %w", err)
	}

	ok, token, err := srv.VerificationTokenManager.Check(ctx, req.Token)
	if err != nil {
		return ports.VerifyResponse{}, err
	}

	if !ok {
		return ports.VerifyResponse{}, fmt.Errorf("%w: invalid or expired token", errs.FailedPrecondition)
	}

	txn := func(tctx context.Context) error {
		user, err := srv.Store.Get(tctx, token.UserId)
		if err != nil {
			return fmt.Errorf("'UsersRepo.GetById' failed: %w", err)
		}

		now := time.Now().UTC()
		user.IsVerified = true
		user.UpdatedAt = now
		if err := srv.Store.Update(tctx, user); err != nil {
			return fmt.Errorf("update user: %w", err)
		}

		if err := srv.VerificationTokenManager.Use(ctx, token); err != nil {
			return fmt.Errorf("use: %w", err)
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

	user, err := srv.Store.GetByEmail(ctx, req.Email)
	if err != nil {
		return ports.SendVerificationResponse{}, err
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

	user, err := srv.Store.GetByEmail(ctx, req.Email)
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

	ok, token, err := srv.PasswordResetTokenManager.Check(ctx, req.Token)
	if err != nil {
		return ports.ResetPasswordResponse{}, fmt.Errorf("check: %w", err)
	}

	if !ok {
		return ports.ResetPasswordResponse{}, fmt.Errorf("%w: invalid or expired token", errs.FailedPrecondition)
	}

	passwordHash, err := hashPassword(ctx, req.Password)
	if err != nil {
		return ports.ResetPasswordResponse{}, fmt.Errorf("'PasswordHasher.Hash' failed: %w", err)
	}

	txn := func(tctx context.Context) error {
		user, err := srv.Store.Get(tctx, token.UserId)
		if err != nil {
			return fmt.Errorf("'UsersRepo.GetById' failed: %w", err)
		}

		now := time.Now().UTC()
		user.PasswordHash = passwordHash
		user.UpdatedAt = now
		if err := srv.Store.Update(tctx, user); err != nil {
			return fmt.Errorf("update user: %w", err)
		}

		if err := srv.PasswordResetTokenManager.Use(ctx, token); err != nil {
			return fmt.Errorf("use: %w", err)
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

func (srv *Service) ChangePassword(ctx context.Context, req ports.ChangePasswordRequest) (ports.ChangePasswordResponse, error) {
	if err := errs.Validate(req); err != nil {
		return ports.ChangePasswordResponse{}, err
	}

	user, err := srv.Store.Get(ctx, req.UserId)
	if err != nil {
		return ports.ChangePasswordResponse{}, fmt.Errorf("get user: %w", err)
	}

	ok, err := verifyPassword(ctx, req.CurrentPassword, user.PasswordHash)
	if err != nil {
		return ports.ChangePasswordResponse{}, err
	}
	if !ok {
		return ports.ChangePasswordResponse{}, fmt.Errorf("%w: current password isn't correct", errs.FailedPrecondition)
	}

	hash, err := hashPassword(ctx, req.NewPassword)
	if err != nil {
		return ports.ChangePasswordResponse{}, err
	}

	user.PasswordHash = hash
	user.UpdatedAt = time.Now().UTC()
	if err := srv.Store.Update(ctx, user); err != nil {
		return ports.ChangePasswordResponse{}, fmt.Errorf("update user: %w", err)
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
