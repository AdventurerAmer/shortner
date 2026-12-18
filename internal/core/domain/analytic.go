package domain

import (
	"time"

	"github.com/google/uuid"
)

const (
	RedirectedV1 string = "shortner.redirecting.redirected.v1"
)

type RedirectedV1Payload struct {
	Alias string `json:"alias"`
}

func NewURedirectedV1(userId uuid.UUID, alias string) (Event, error) {
	payload := RedirectedV1Payload{Alias: alias}
	return NewEvent(userId, RedirectedV1, payload)
}

type Analytic struct {
	Alias     string    `json:"alias"`
	Clicks    uint64    `json:"clicks"`
	CreatedAt time.Time `json:"createdAt"`
}
