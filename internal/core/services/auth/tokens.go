package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/google/uuid"
)

type TokenManager struct {
	pepper       []byte
	Store        ports.TokenStore
	Kind         domain.TokenKind
	ExpiresAfter time.Duration
}

func NewTokenManager(pepper string, store ports.TokenStore, kind domain.TokenKind, expiresAfter time.Duration) *TokenManager {
	return &TokenManager{
		pepper:       []byte(pepper),
		Store:        store,
		Kind:         kind,
		ExpiresAfter: expiresAfter,
	}
}

func (m *TokenManager) Create(ctx context.Context, userId uuid.UUID) (*domain.Token, string, error) {
	plain, hash, err := m.generate()
	if err != nil {
		return nil, "", err
	}
	now := time.Now().UTC()
	expiresAt := now.Add(m.ExpiresAfter)
	token := domain.Token{
		Kind:      m.Kind,
		UserId:    userId,
		ExpiresAt: expiresAt,
		Hash:      hash,
	}
	if err := m.Store.CreateToken(ctx, &token); err != nil {
		return nil, "", err
	}
	return &token, plain, nil
}

func (m *TokenManager) Use(ctx context.Context, token string) (uuid.UUID, error) {
	userId, err := m.Store.UseToken(ctx, m.Kind, m.hash(token))
	if err != nil {
		if errors.Is(err, ports.ErrTokenNotFound) {
			return uuid.UUID{}, fmt.Errorf("%w: %w", errs.FailedPrecondition, err)
		}
		return uuid.UUID{}, err
	}
	return userId, nil
}

func (m *TokenManager) Revoke(ctx context.Context, token string) error {
	if err := m.Store.RevokeToken(ctx, m.hash(token)); err != nil {
		if errors.Is(err, ports.ErrTokenNotFound) {
			return fmt.Errorf("%w: %w", errs.FailedPrecondition, err)
		}
		return err
	}
	return nil
}

func (m *TokenManager) generate() (plain string, hash string, err error) {
	b := make([]byte, 32) // 256 bits of entropy
	rand.Read(b)

	plain = base64.RawURLEncoding.EncodeToString(b)
	hash = m.hash(plain)
	return plain, hash, nil
}

func (m *TokenManager) hash(plain string) string {
	mac := hmac.New(sha256.New, m.pepper)
	mac.Write([]byte(plain))
	return hex.EncodeToString(mac.Sum(nil))
}

func (m *TokenManager) verify(plain, hash string) bool {
	expected, err := hex.DecodeString(hash)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, m.pepper)
	mac.Write([]byte(plain))
	return hmac.Equal(mac.Sum(nil), expected)
}
