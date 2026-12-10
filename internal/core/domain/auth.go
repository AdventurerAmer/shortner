package domain

import (
	"time"

	"github.com/google/uuid"
)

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
