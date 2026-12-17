package redirecting

import (
	"testing"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	urlmappingdb "github.com/AdventurerAmer/shortner/internal/db/urlmapping"
	"github.com/AdventurerAmer/shortner/internal/platform/cassandra"
	urlmappingstore "github.com/AdventurerAmer/shortner/internal/stores/urlmapping"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
)

func TestRedirectingService_CassandraRepo(t *testing.T) {
	session := cassandra.NewTestContainer(t, urlmappingdb.Migrations)
	store := urlmappingstore.NewCassandra(session, ports.NewCacheStub())

	cfg := Config{Store: store, Bus: ports.NewBusStub()}
	service := New(cfg)

	t.Run("RedirectSucceedsForValidInput", func(t *testing.T) {
		m := domain.URLMapping{
			Alias:     uuid.NewString(),
			UserId:    uuid.New(),
			LongURL:   "www.example.com/example/123",
			CreatedAt: time.Now().UTC(),
		}

		if err := store.Create(t.Context(), &m); err != nil {
			t.Skipf("failed to create url mapping: %+v", err)
		}

		req := ports.RedirectRequest{Alias: m.Alias}
		resp, err := service.Redirect(t.Context(), req)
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
