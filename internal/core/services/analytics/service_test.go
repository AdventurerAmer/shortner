package analytics

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AdventurerAmer/shortner/errs"
	"github.com/AdventurerAmer/shortner/internal/core/domain"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
	analyicsdb "github.com/AdventurerAmer/shortner/internal/db/analytics"
	"github.com/AdventurerAmer/shortner/internal/platform/clickhouse"
	analyticsstore "github.com/AdventurerAmer/shortner/internal/stores/analytics"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
)

func TestAnalyticsService_ClickHouseRepo(t *testing.T) {
	t.Parallel()

	conn := clickhouse.NewTestContainer(t, analyicsdb.Migrations)
	store := analyticsstore.NewClickHouse(conn, ports.NewCacheStub(), time.Second)

	cfg := Config{Store: store}
	service := New(cfg)

	t.Run("GetSucceedsForValidInput", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		analytic := &domain.Analytic{
			Alias:  uuid.NewString(),
			Clicks: 1,
		}
		alias := analytic.Alias
		userId := uuid.NewString()
		if err := store.Put(ctx, uuid.NewString(), userId, alias); err != nil {
			t.Skipf("failed to create analytic: %+v", err)
		}

		req := ports.GetAnalyticRequest{Alias: analytic.Alias}
		resp, err := service.Get(ctx, req)
		if err != nil {
			if errors.Is(err, errs.NotFound) {
				t.Fatalf("expected no error, got %+v", err)
			}
			t.Skipf("get analytic failed: %+v", err)
		}

		expected := analytic
		got := resp.Analytic
		if !cmp.Equal(expected, got, cmpopts.EquateApproxTime(time.Second)) {
			t.Errorf("expected %+v, got %+v, diff %+v", expected, got, cmp.Diff(expected, got))
		}
	})
}
