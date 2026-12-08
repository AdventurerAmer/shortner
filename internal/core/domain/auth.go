package domain

import (
	"time"

	"github.com/google/uuid"
)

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

type FrontendUser struct {
	Email      string    `json:"email"`
	Handle     string    `json:"handle"`
	IsVerified bool      `json:"isVerified"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	Version    int       `json:"version"`
}

func NewFrontendUser(user *User) *FrontendUser {
	return &FrontendUser{
		Email:      user.Email,
		Handle:     user.Handle,
		IsVerified: user.IsVerified,
		CreatedAt:  user.CreatedAt,
		UpdatedAt:  user.UpdatedAt,
		Version:    user.Version,
	}
}
