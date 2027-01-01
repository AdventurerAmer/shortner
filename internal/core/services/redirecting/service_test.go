package redirecting

import (
	"testing"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	urlmappingdb "github.com/AdventurerAmer/shortner/internal/db/urlmapping"
	"github.com/AdventurerAmer/shortner/internal/platform/cassandra"
	"github.com/AdventurerAmer/shortner/internal/platform/testkit"
	urlmappingstore "github.com/AdventurerAmer/shortner/internal/stores/urlmapping"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
)

var cassandraURL string

func TestMain(m *testing.M) {
	testkit.Main(m, func(k *testkit.Kit) {
		cassandraURL = k.Cassandra(urlmappingdb.Migrations)
	})
}

func TestRedirectingService(t *testing.T) {
	session, err := cassandra.Connect(t.Context(), cassandraURL)
	if err != nil {
		t.Fatalf("connect: %+v", err)
	}

	store := urlmappingstore.NewCassandra(session, ports.NewCacheStub())
	service, shutdown := New(store, ports.NewBusStub(), 128, 1024)
	defer shutdown()

	t.Run("RedirectSucceedsForValidInput", func(t *testing.T) {
		m := domain.URLMapping{
			Alias:   "1234567890123",
			UserId:  uuid.New(),
			LongURL: "www.example.com/example/123",
		}

		if err := store.Create(t.Context(), &m); err != nil {
			t.Skipf("create url mapping: %+v", err)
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
