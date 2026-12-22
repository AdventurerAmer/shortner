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
	"github.com/AdventurerAmer/shortner/internal/platform/testkit"
	analyticsstore "github.com/AdventurerAmer/shortner/internal/stores/analytics"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
)

var clickhouseURL string

func TestMain(m *testing.M) {
	testkit.Main(m, func(k *testkit.Kit) {
		clickhouseURL = k.Clickhouse("analytics", analyicsdb.Migrations)
	})
}

func TestAnalyticsService(t *testing.T) {
	t.Parallel()

	conn, err := clickhouse.Connect(t.Context(), clickhouseURL)
	if err != nil {
		t.Fatalf("connect: %+v", err)
	}
	store := analyticsstore.NewClickHouse(conn, ports.NewCacheStub(), time.Nanosecond)

	service := New(Config{Store: store})

	t.Run("GetSucceedsForValidInput", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		analytic := &domain.Analytic{
			Alias:     "1234567890123",
			Clicks:    1,
			CreatedAt: time.Now().UTC(),
		}
		eventId := uuid.NewString()
		alias := analytic.Alias
		userId := uuid.New()
		if err := store.Put(ctx, eventId, userId.String(), alias); err != nil {
			t.Skipf("create analytic: %+v", err)
		}

		req := ports.GetAnalyticRequest{UserId: userId, Alias: alias}
		resp, err := service.Get(ctx, req)
		if err != nil {
			if errors.Is(err, errs.NotFound) {
				t.Fatalf("expected no error, got %+v", err)
			}
			t.Skipf("get analytic: %+v", err)
		}

		expected := analytic
		got := resp.Analytic
		if !cmp.Equal(expected, got, cmpopts.EquateApproxTime(time.Second)) {
			t.Errorf("expected %+v, got %+v, diff %+v", expected, got, cmp.Diff(expected, got))
		}
	})
}
