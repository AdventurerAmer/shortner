package test

import (
	"context"
	"testing"

	"github.com/AdventurerAmer/shortner/internal/clickhouse"
	clickhousedriver "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/testcontainers/testcontainers-go"

	testclickhouse "github.com/testcontainers/testcontainers-go/modules/clickhouse"
)

func ClickHouse(ctx context.Context, t *testing.T) clickhousedriver.Conn {
	t.Helper()

	user, password, dbname := "clickhouse", "password", "default"
	ctr, err := testclickhouse.Run(ctx, "clickhouse/clickhouse-server:25.8",
		testclickhouse.WithUsername(user),
		testclickhouse.WithPassword(password),
		testclickhouse.WithDatabase(dbname),
	)
	testcontainers.CleanupContainer(t, ctr)

	dsn, err := ctr.ConnectionString(ctx)
	if err != nil {
		t.Fatal(err)
	}

	conn, err := clickhouse.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}
