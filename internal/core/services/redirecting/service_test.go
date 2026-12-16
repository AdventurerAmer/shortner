package redirecting

import (
	"context"
	"testing"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	urlmappingstore "github.com/AdventurerAmer/shortner/internal/stores/urlmapping"
	"github.com/AdventurerAmer/shortner/test"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
)

func TestRedirectingService_CassandraRepo(t *testing.T) {
	ctx := context.Background()
	session := test.Cassandra(ctx, t)
	defer session.Close()

	// if err := cassandraMigratorV1.Run(ctx, &cassandra); err != nil {
	// 	t.Fatal(err)
	// }

	// TODO: add migrations here

	store := urlmappingstore.NewCassandra(session, ports.NewCacheStub())

	cfg := Config{Store: store}
	service := New(cfg)

	t.Run("RedirectSucceedsForValidInput", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		m := domain.URLMapping{
			Alias:     uuid.NewString(),
			UserId:    uuid.New(),
			LongURL:   "www.example.com/example/123",
			CreatedAt: time.Now().UTC(),
		}

		if err := store.Create(ctx, &m); err != nil {
			t.Skipf("failed to create url mapping: %+v", err)
		}

		req := ports.RedirectRequest{Alias: m.Alias}
		resp, err := service.Redirect(ctx, req)
		if err != nil {
			t.Errorf("expected no error, got %+v", err)
		}

		expected := m.LongURL
		got := resp.LongURL

		if !cmp.Equal(expected, got, cmpopts.EquateApproxTime(time.Second)) {
			t.Errorf("expected %+v, got %+v, diff %+v", expected, got, cmp.Diff(expected, got))
		}
	})
}
