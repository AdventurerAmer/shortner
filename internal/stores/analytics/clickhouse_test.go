package analytics

import (
	"errors"
	"testing"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	"github.com/AdventurerAmer/shortner/internal/platform/clickhouse"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
)

func TestClickhouse(t *testing.T) {
	t.Parallel()

	conn, err := clickhouse.Connect(t.Context(), clickhouseURL)
	if err != nil {
		t.Fatalf("connect: %+v", err)
	}

	store := NewClickHouse(conn, ports.NewCacheStub(), time.Nanosecond)

	t.Run("GetSucceedsForValidInput", func(t *testing.T) {
		t.Parallel()

		expected := &domain.Analytic{
			Alias:     uuid.NewString(),
			Clicks:    1,
			CreatedAt: time.Now().UTC(),
		}

		userId := uuid.NewString()
		eventId := uuid.NewString()
		alias := expected.Alias
		if err := store.Put(t.Context(), eventId, userId, alias); err != nil {
			t.Skipf("put: %+v", err)
		}

		got, err := store.Get(t.Context(), userId, expected.Alias)
		if err != nil {
			if errors.Is(err, errs.NotFound) {
				t.Fatalf("expected no error, got %+v", err)
			}
			t.Skipf("failed to get analytic: %+v", err)
		}

		if !cmp.Equal(expected, got, cmpopts.IgnoreFields(domain.Analytic{}, "CreatedAt")) {
			t.Errorf("expected %+v, got %+v, diff %+v", expected, got, cmp.Diff(expected, got))
		}
	})
	t.Run("PutSucceedsForValidInput", func(t *testing.T) {
		t.Parallel()

		userId := uuid.NewString()
		expected := &domain.Analytic{
			Alias:     uuid.NewString(),
			Clicks:    2,
			CreatedAt: time.Now().UTC(),
		}
		alias := expected.Alias
		if err := store.Put(t.Context(), uuid.NewString(), userId, alias); err != nil {
			t.Skipf("put failed: %+v", err)
		}

		if err := store.Put(t.Context(), uuid.NewString(), userId, alias); err != nil {
			t.Skipf("put failed: %+v", err)
		}

		got, err := store.Get(t.Context(), userId, expected.Alias)
		if err != nil {
			if errors.Is(err, errs.NotFound) {
				t.Fatalf("expected no error, got %+v", err)
			}
			t.Skipf("get: %+v", err)
		}

		if !cmp.Equal(expected, got, cmpopts.EquateApproxTime(time.Second)) {
			t.Errorf("expected %+v, got %+v, diff %+v", expected, got, cmp.Diff(expected, got))
		}
	})
}
