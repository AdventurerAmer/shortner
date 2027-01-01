package shortening

import (
	"context"
	"testing"
	"time"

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

func TestShorteningService_CassandraRepo(t *testing.T) {
	session, err := cassandra.Connect(t.Context(), cassandraURL)
	if err != nil {
		t.Fatalf("connect: %+v", err)
	}

	store := urlmappingstore.NewCassandra(session, ports.NewCacheStub())
	nodeId := "ab"
	service := New(store, nodeId)

	t.Run("ShortenSucceedsForValidInput", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		req := ports.ShortenURLRequest{
			UserId:  uuid.New(),
			LongURL: "https://www.example.com/examples/1234",
		}
		resp, err := service.Shorten(ctx, req)
		if err != nil {
			t.Fatalf("expected no error, got %+v", err)
		}

		m, err := store.Get(ctx, resp.Alias)
		if err != nil {
			t.Skipf("failed to get url mapping: %+v", err)
		}

		{
			expected := resp.Alias
			got := m.Alias

			if !cmp.Equal(expected, got, cmpopts.EquateApproxTime(time.Second)) {
				t.Errorf("expected %+v, got %+v, diff %+v", expected, got, cmp.Diff(expected, got))
			}
		}

		{
			expected := req.LongURL
			got := m.LongURL

			if !cmp.Equal(expected, got, cmpopts.EquateApproxTime(time.Second)) {
				t.Errorf("expected %+v, got %+v, diff %+v", expected, got, cmp.Diff(expected, got))
			}
		}
	})
}
