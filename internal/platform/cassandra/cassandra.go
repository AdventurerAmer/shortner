package cassandra

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"testing"
	"time"

	gocql "github.com/apache/cassandra-gocql-driver/v2"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/cassandra"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/cassandra"
)

const Image = "cassandra:5.0.8"

func Connect(ctx context.Context, dsn string) (*gocql.Session, error) {
	url, err := url.Parse(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse url: %w", err)
	}

	var port int
	if url.Port() != "" {
		port, err = strconv.Atoi(url.Port())
		if err != nil {
			return nil, fmt.Errorf("parse port: %w", err)
		}
	}

	cluster := gocql.NewCluster(url.Host)
	cluster.Keyspace = "shortner"
	cluster.Port = port
	cluster.Consistency = gocql.One
	cluster.ProtoVersion = 4
	cluster.Timeout = 5 * time.Second
	cluster.ConnectTimeout = 5 * time.Second

	session, err := cluster.CreateSession()
	if err != nil {
		return nil, fmt.Errorf("session: %w", err)
	}

	if err := Ping(ctx, session); err != nil {
		return nil, fmt.Errorf("ping: %w", err)
	}

	return session, nil
}

func Migrate(url string, fs embed.FS) error {
	src, err := iofs.New(fs, "migrations")
	if err != nil {
		return err
	}

	m, err := migrate.NewWithSourceInstance("iofs", src, url)
	if err != nil {
		return err
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}

	return nil
}

func Ping(ctx context.Context, session *gocql.Session) error {
	stmt := `SELECT release_version FROM system.local`
	// system.local is always accessible by any authenticated user
	query := session.Query(stmt).Consistency(gocql.One)
	var releaseVersion string
	return query.ScanContext(ctx, &releaseVersion)
}

func NewTestContainer(t *testing.T, migrations embed.FS) *gocql.Session {
	t.Helper()

	ctr, err := cassandra.Run(t.Context(), Image, cassandra.WithInitScripts("./deploy/cassandra/init.cql"))
	if err != nil {
		t.Fatalf("cassandra container run: %+v", err)
	}

	testcontainers.CleanupContainer(t, ctr)
	dsn, err := ctr.ConnectionHost(t.Context())
	if err != nil {
		t.Fatalf("cassandra container conn host: %+v", err)
	}

	session, err := Connect(t.Context(), dsn)
	if err != nil {
		t.Fatalf("cassandra container conn host: %+v", err)
	}

	if err := Migrate(dsn, migrations); err != nil {
		t.Fatalf("cassandra container migrate: %+v", err)
	}

	return session
}
