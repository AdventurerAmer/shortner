package domain

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	UserCreatedV1   string = "shortner.auth.user.created.v1"
	UserVerifitedV1 string = "shortner.auth.user.verified.v1"
	PasswordResetV1 string = "shortner.auth.user.passwordReset.v1"
)

func NewEvent(userId uuid.UUID, eventType string, payload any) (Event, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return Event{}, fmt.Errorf("marshal: %w", err)
	}

	return Event{
		UserId:  userId,
		Type:    eventType,
		Payload: data,
	}, nil
}

type UserCreatedV1Payload struct {
	Handle                     string    `json:"handle"`
	Email                      string    `json:"email"`
	VerificationToken          string    `json:"verificationToken"`
	VerificationTokenExpiresAt time.Time `json:"verificationTokenExpiresAt"`
}

func NewUserCreatedV1(userId uuid.UUID, handle, email, token string, expiresAt time.Time) (Event, error) {
	payload := UserCreatedV1Payload{
		Handle:                     handle,
		Email:                      email,
		VerificationToken:          token,
		VerificationTokenExpiresAt: expiresAt,
	}
	return NewEvent(userId, UserCreatedV1, payload)
}

type UserVerifiedV1Payload struct {
	Handle    string    `json:"handle"`
	Email     string    `json:"email"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func NewUserVerifitedV1(userId uuid.UUID, handle, email, token string, expiresAt time.Time) (Event, error) {
	payload := UserVerifiedV1Payload{
		Handle:    handle,
		Email:     email,
		Token:     token,
		ExpiresAt: expiresAt,
	}
	return NewEvent(userId, UserVerifitedV1, payload)
}

type PasswordResetV1Payload struct {
	Handle    string    `json:"handle"`
	Email     string    `json:"email"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func NewPasswordResetV1(userId uuid.UUID, handle, email, token string, expiresAt time.Time) (Event, error) {
	payload := PasswordResetV1Payload{
		Handle:    handle,
		Email:     email,
		Token:     token,
		ExpiresAt: expiresAt,
	}
	return NewEvent(userId, PasswordResetV1, payload)
}

type User struct {
	Id              uuid.UUID `json:"id"`
	Handle          string    `json:"handle"`
	Email           string    `json:"email"`
	PasswordHash    string    `json:"passwordHash"`
	IsVerified      bool      `json:"isVerified"`
	IsPendingDelete bool      `json:"isPendingDelete"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	Version         int       `json:"version"`
}

type RefreshToken struct {
	Id        uuid.UUID
	UserId    uuid.UUID
	TokenHash []byte
	FamilyId  uuid.UUID
	ParentId  *uuid.UUID
	RotatedAt *time.Time
	RevokedAt *time.Time
	ExpiresAt time.Time
	CreatedAt time.Time
}

type TokenKind string

const (
	TokenKindVerification  TokenKind = "verification"
	TokenKindPasswordReset TokenKind = "passwordReset"
)

type Token struct {
	Id        uuid.UUID  `json:"id"`
	Kind      TokenKind  `json:"kind"`
	UserId    uuid.UUID  `json:"userId"`
	Hash      string     `json:"hash"`
	CreatedAt time.Time  `json:"createdAt"`
	ExpiresAt time.Time  `json:"expiresAt"`
	UsedAt    *time.Time `json:"usedAt"`
	RevokedAt *time.Time `json:"revokedAt"`
}
