package urlmapping

import (
	"context"
	"errors"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
	"github.com/AdventurerAmer/shortner/logging"
	gocql "github.com/apache/cassandra-gocql-driver/v2"
	"github.com/google/uuid"
)

type Cassandra struct {
	session *gocql.Session
	cache   ports.Cache
}

func NewCassandra(session *gocql.Session, cache ports.Cache) *Cassandra {
	return &Cassandra{session: session, cache: cache}
}

func (repo *Cassandra) Create(ctx context.Context, m *domain.URLMapping) error {
	dctx, span := telemetry.NewSpan(ctx, "cassandra url mapping: create",
		telemetry.StrAttr("longURL", m.LongURL))
	defer span.End()

	stmt := `
		INSERT INTO shortner.url_mappings (alias, user_id, long_url, created_at)
		VALUES (?, ?, ?, ?)`

	q := repo.session.Query(stmt, m.Alias, gocql.UUID(m.UserId), m.LongURL, m.CreatedAt)
	if err := q.ExecContext(dctx); err != nil {
		span.RecordError(err)

		var alreadyExists gocql.RequestErrAlreadyExists
		switch {
		case errors.As(err, &alreadyExists):
			return ports.ErrURLMappingAlreadyExists
		}
		return err
	}

	return nil
}

func (repo *Cassandra) Get(ctx context.Context, alias string) (*domain.URLMapping, error) {
	dctx, span := telemetry.NewSpan(ctx,
		"Cassandra URL Mapping: Get",
		telemetry.StrAttr("alias", alias),
	)
	defer span.End()

	m := domain.URLMapping{Alias: alias}
	cacheErr := repo.cache.Get(dctx, alias, &m)
	if cacheErr == nil {
		return &m, nil
	}
	var userId gocql.UUID
	stmt := `
		SELECT long_url, user_id, created_at 
		FROM shortner.url_mappings
		WHERE alias = ?`
	query := repo.session.Query(stmt, alias).Consistency(gocql.One)
	if err := query.ScanContext(dctx, &m.LongURL, &userId, &m.CreatedAt); err != nil {
		span.RecordError(err)

		switch {
		case errors.Is(err, gocql.ErrNotFound):
			return nil, ports.ErrURLMappingNotFound
		}
		return nil, err
	}
	m.UserId = uuid.UUID(userId)
	if errors.Is(cacheErr, errs.NotFound) {
		// value of zero here indication a no TTL
		if err := repo.cache.Put(dctx, alias, m, 0); err != nil {
			logger := logging.Get(dctx)
			logger.Warn("failed to set cache entry", "key", alias, "error", err)
		}
	}
	return &m, nil
}
