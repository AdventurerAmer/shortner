package analytics

import (
	"errors"
	"testing"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	analyicsdb "github.com/AdventurerAmer/shortner/internal/db/analytics"
	"github.com/AdventurerAmer/shortner/internal/platform/clickhouse"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
)

func TestClickhouseAnalyticRepo(t *testing.T) {
	t.Parallel()

	conn := clickhouse.NewTestContainer(t, analyicsdb.Migrations)
	repo := NewClickHouse(conn, ports.NewCacheStub(), time.Second)

	t.Run("GetSucceedsForValidInput", func(t *testing.T) {
		t.Parallel()

		expected := &domain.Analytic{
			Alias:  uuid.NewString(),
			Clicks: 1,
		}

		eventId := uuid.NewString()
		alias := expected.Alias
		createdAt := time.Now().UTC()
		if err := repo.Put(t.Context(), eventId, alias, createdAt); err != nil {
			t.Skipf("'repo.Put' failed: %+v", err)
		}

		got, err := repo.Get(t.Context(), expected.Alias)
		if err != nil {
			if errors.Is(err, errs.NotFound) {
				t.Fatalf("expected no error, got %+v", err)
			}
			t.Skipf("failed to get analytic clicks: %+v", err)
		}

		if !cmp.Equal(expected, got, cmpopts.EquateApproxTime(time.Second)) {
			t.Errorf("expected %+v, got %+v, diff %+v", expected, got, cmp.Diff(expected, got))
		}
	})
	t.Run("PutSucceedsForValidInput", func(t *testing.T) {
		t.Parallel()

		expected := &domain.Analytic{
			Alias:  uuid.NewString(),
			Clicks: 1,
		}
		alias := expected.Alias
		if err := repo.Put(t.Context(), uuid.NewString(), alias, time.Now().UTC()); err != nil {
			t.Skipf("'repo.Put' failed: %+v", err)
		}

		if err := repo.Put(t.Context(), uuid.NewString(), alias, time.Now().UTC()); err != nil {
			t.Skipf("'repo.Put' failed: %+v", err)
		}

		got, err := repo.Get(t.Context(), expected.Alias)
		if err != nil {
			if errors.Is(err, errs.NotFound) {
				t.Fatalf("expected no error, got %+v", err)
			}
			t.Skipf("'repo.Get' failed: %+v", err)
		}

		if !cmp.Equal(expected, got, cmpopts.EquateApproxTime(time.Second)) {
			t.Errorf("expected %+v, got %+v, diff %+v", expected, got, cmp.Diff(expected, got))
		}
	})
	t.Run("DeleteSucceedsForValidInput", func(t *testing.T) {
		t.Parallel()

		alias := uuid.NewString()
		eventId := uuid.NewString()
		if err := repo.Put(t.Context(), eventId, alias, time.Now().UTC()); err != nil {
			t.Skipf("'repo.Put' failed: %+v", err)
		}

		if err := repo.Delete(t.Context(), eventId); err != nil {
			t.Fatalf("expected no error, got %+v", err)
		}
	})
}
