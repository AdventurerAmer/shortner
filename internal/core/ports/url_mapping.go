package ports

import (
	"context"
	"fmt"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/google/uuid"
)

var ErrURLMappingAlreadyExists = fmt.Errorf("url mapping %w", errs.AlreadyExists)
var ErrURLMappingNotFound = fmt.Errorf("url mapping %w", errs.NotFound)

type URLMappingsStore interface {
	Create(ctx context.Context, mapping *domain.URLMapping) error
	Get(ctx context.Context, alias string) (*domain.URLMapping, error)
}

type ShorteningService interface {
	Shorten(ctx context.Context, req ShortenURLRequest) (ShortenURLResponse, error)
}

type ShortenURLRequest struct {
	UserId  uuid.UUID `json:"uuid" validate:"required,uuid"`
	LongURL string    `json:"longURL" validate:"required,url"`
}

type ShortenURLResponse struct {
	ShortURL string `json:"shortURL"`
}

type RedirectingService interface {
	Redirect(ctx context.Context, req RedirectRequest) (RedirectResponse, error)
}

type RedirectRequest struct {
	Alias string `json:"alias" validate:"required,len=13"`
}

type RedirectResponse struct {
	LongURL string `json:"longURL"`
}
