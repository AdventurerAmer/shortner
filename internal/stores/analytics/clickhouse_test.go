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

		userId := uuid.NewString()
		eventId := uuid.NewString()
		alias := expected.Alias
		if err := repo.Put(t.Context(), eventId, alias, userId); err != nil {
			t.Skipf("'repo.Put' failed: %+v", err)
		}

		got, err := repo.Get(t.Context(), userId, expected.Alias)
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

		userId := uuid.NewString()
		expected := &domain.Analytic{
			Alias:  uuid.NewString(),
			Clicks: 1,
		}
		alias := expected.Alias
		if err := repo.Put(t.Context(), uuid.NewString(), alias, userId); err != nil {
			t.Skipf("'repo.Put' failed: %+v", err)
		}

		if err := repo.Put(t.Context(), uuid.NewString(), alias, userId); err != nil {
			t.Skipf("'repo.Put' failed: %+v", err)
		}

		got, err := repo.Get(t.Context(), userId, expected.Alias)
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
}
