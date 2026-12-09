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
