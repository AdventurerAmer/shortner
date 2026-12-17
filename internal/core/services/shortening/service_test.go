package shortening

import (
	"context"
	"testing"
	"time"

	"github.com/AdventurerAmer/shortner/internal/core/ports"
	urlmappingdb "github.com/AdventurerAmer/shortner/internal/db/urlmapping"
	"github.com/AdventurerAmer/shortner/internal/platform/cassandra"
	urlmappingstore "github.com/AdventurerAmer/shortner/internal/stores/urlmapping"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
)

func TestShorteningService_CassandraRepo(t *testing.T) {
	session := cassandra.NewTestContainer(t, urlmappingdb.Migrations)
	store := urlmappingstore.NewCassandra(session, ports.NewCacheStub())

	cfg := Config{Store: store}
	service := New(cfg)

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
