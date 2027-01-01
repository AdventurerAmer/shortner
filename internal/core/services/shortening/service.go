package shortening

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
)

type Service struct {
	Store     ports.URLMappingsStore
	NodeId    string
	snowflake *Snowflake
}

func New(store ports.URLMappingsStore, nodeId string) *Service {
	return &Service{
		Store:     store,
		NodeId:    nodeId,
		snowflake: NewSnowflake(),
	}
}

func (srv *Service) Shorten(ctx context.Context, req ports.ShortenURLRequest) (ports.ShortenURLResponse, error) {
	if err := errs.Validate(&req); err != nil {
		return ports.ShortenURLResponse{}, err
	}

	m := domain.URLMapping{
		Alias:     srv.NextAlias(),
		UserId:    req.UserId,
		LongURL:   req.LongURL,
		CreatedAt: time.Now().UTC(),
	}
	if err := srv.Store.Create(ctx, &m); err != nil {
		return ports.ShortenURLResponse{}, err
	}
	resp := ports.ShortenURLResponse{Alias: m.Alias}
	return resp, nil
}

func (srv *Service) NextAlias() string {
	snowflake := srv.snowflake.NextInt64()
	return srv.NodeId + encode(snowflake)
}

func encode(snowflake uint64) string {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, snowflake)
	return base64.RawURLEncoding.EncodeToString(buf)
}
