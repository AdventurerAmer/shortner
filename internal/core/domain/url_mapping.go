package domain

import (
	"time"

	"github.com/google/uuid"
)

const (
	redirectedV1 string = "shortner.redirecting.redirected.v1"
)

type redirectedV1Payload struct {
	Alias string `json:"alias"`
}

type URLMapping struct {
	Alias     string    `json:"alias"`
	LongURL   string    `json:"longURL"`
	CreatedAt time.Time `json:"createdAt"`
	UserId    uuid.UUID `json:"userId"`
}
