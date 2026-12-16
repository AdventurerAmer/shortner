package shortening

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
)

type Config struct {
	Store     ports.URLMappingsStore
	NodeId    string
	URLPrefix string
}

type service struct {
	Config
	snowflake *Snowflake
}

func New(cfg Config) ports.ShorteningService {
	return &service{
		Config:    cfg,
		snowflake: NewSnowflake(),
	}
}

func (srv *service) Shorten(ctx context.Context, req ports.ShortenURLRequest) (ports.ShortenURLResponse, error) {
	dctx, span := telemetry.NewSpan(ctx, "shortening service: shorten")
	defer span.End()

	if err := errs.Validate(&req); err != nil {
		span.RecordError(err)
		return ports.ShortenURLResponse{}, err
	}

	m := domain.URLMapping{
		Alias:     srv.NextAlias(),
		UserId:    req.UserId,
		LongURL:   req.LongURL,
		CreatedAt: time.Now().UTC(),
	}
	if err := srv.Store.Create(dctx, &m); err != nil {
		span.RecordError(err)
		return ports.ShortenURLResponse{}, err
	}
	shortURL := fmt.Sprintf("%s/%s", srv.URLPrefix, m.Alias)
	resp := ports.ShortenURLResponse{ShortURL: shortURL}
	return resp, nil
}

func (srv *service) NextAlias() string {
	snowflake := srv.snowflake.NextInt64()
	return srv.NodeId + encode(snowflake)
}

func encode(snowflake uint64) string {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, snowflake)
	return base64.RawURLEncoding.EncodeToString(buf)
}
