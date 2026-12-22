package urlmapping

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/cassandra"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
)

func TestCassandraURLMappingRepo(t *testing.T) {
	t.Parallel()

	session, err := cassandra.Connect(t.Context(), cassandraURL)
	if err != nil {
		t.Fatalf("connect: %+v", err)
	}

	store := NewCassandra(session, ports.NewCacheStub())

	exampleURL := "www.example.com/examples"

	t.Run("CreateSucceedsForValidInput", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		expected := &domain.URLMapping{
			Alias:     uuid.NewString(),
			UserId:    uuid.New(),
			LongURL:   exampleURL,
			CreatedAt: time.Now().UTC(),
		}
		if err := store.Create(ctx, expected); err != nil {
			t.Fatalf("expected no error, got %+v", nil)
		}
		got, err := store.Get(ctx, expected.Alias)
		if err != nil {
			if errors.Is(err, errs.NotFound) {
				t.Fatalf("expected no error, got %+v", err)
			} else {
				t.Skipf("failed to get url mapping: %+v", err)
			}
		}

		if !cmp.Equal(expected, got, cmpopts.EquateApproxTime(time.Second)) {
			t.Errorf("expected %+v, got %+v, diff %+v", expected, got, cmp.Diff(expected, got))
		}
	})

	t.Run("GetSucceedsForValidInput", func(t *testing.T) {
		expected := &domain.URLMapping{
			Alias:     uuid.NewString(),
			UserId:    uuid.New(),
			LongURL:   exampleURL,
			CreatedAt: time.Now().UTC(),
		}
		if err := store.Create(t.Context(), expected); err != nil {
			t.Skipf("failed to create url mapping: %+v", err)
		}

		got, err := store.Get(t.Context(), expected.Alias)
		if err != nil {
			t.Fatalf("expected no error, got %+v", err)
		}

		if !cmp.Equal(expected, got, cmpopts.EquateApproxTime(time.Second)) {
			t.Errorf("expected %+v, got %+v, diff %+v", expected, got, cmp.Diff(expected, got))
		}
	})
}
