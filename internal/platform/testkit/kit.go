package testkit

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	cas "github.com/AdventurerAmer/shortner/internal/platform/cassandra"
	ch "github.com/AdventurerAmer/shortner/internal/platform/clickhouse"
	pg "github.com/AdventurerAmer/shortner/internal/platform/postgres"

	"github.com/testcontainers/testcontainers-go"
	tclog "github.com/testcontainers/testcontainers-go/log"
	"github.com/testcontainers/testcontainers-go/modules/cassandra"
	"github.com/testcontainers/testcontainers-go/modules/clickhouse"
	"github.com/testcontainers/testcontainers-go/modules/nats"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/modules/redis"
)

const (
	postgresImage   = "postgres:18.7-alpine"
	cassandraImage  = "cassandra:5.0.8"
	clickhouseImage = "clickhouse/clickhouse-server:26.8-alpine"
	natsImage       = "nats:2.15.3-alpine"
	redisImage      = "redis:8-alpine"
)

func Main(m *testing.M, start func(*Kit)) {
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run())
	}
	if !testing.Verbose() {
		tclog.SetDefault(tclog.NewNoopLogger())
	}
	k := &Kit{ctx: context.Background()}
	start(k)
	code := 1
	if k.err != nil {
		fmt.Fprintf(os.Stderr, "testkit: %+v", k.err)
	} else {
		code = m.Run()
	}
	for _, c := range k.containers {
		testcontainers.TerminateContainer(c)
	}
	os.Exit(code)
}

type Kit struct {
	ctx        context.Context
	containers []testcontainers.Container
	err        error
}

func (k *Kit) Postgres(service string, migrations embed.FS) string {
	if k.err != nil {
		return ""
	}
	scripts, _ := filepath.Glob(filepath.Join(moduleRoot(), "deploy", "postgres", "*.sql"))
	c, err := postgres.Run(k.ctx, postgresImage,
		postgres.WithUsername("shortner"),
		postgres.WithPassword("shortner"),
		postgres.WithOrderedInitScripts(scripts...),
		postgres.BasicWaitStrategies(),
	)
	if !k.keep(c, err) {
		return ""
	}
	dsn, err := c.ConnectionString(k.ctx, "sslmode=disable")
	if err != nil {
		k.err = err
		return ""
	}
	u, _ := url.Parse(dsn)
	u.Path = "/" + service
	owner := *u
	owner.User = url.UserPassword("shortner", "shortner")
	k.err = pg.Migrate(owner.String(), migrations)
	return u.String()
}

func (k *Kit) Cassandra(migrations embed.FS) string {
	if k.err != nil {
		return ""
	}
	scripts, _ := filepath.Glob(filepath.Join(moduleRoot(), "deploy", "cassandra", "*.cql"))
	c, err := cassandra.Run(k.ctx, cassandraImage,
		cassandra.WithInitScripts(scripts...),
	)
	if !k.keep(c, err) {
		return ""
	}
	hostPort, err := c.ConnectionHost(k.ctx)
	if err != nil {
		k.err = err
		return ""
	}

	dsn := fmt.Sprintf("cassandra://%s/shortner", hostPort)
	k.err = cas.Migrate(dsn, migrations)
	return dsn
}

func (k *Kit) Clickhouse(service string, migrations embed.FS) string {
	if k.err != nil {
		return ""
	}
	scripts, _ := filepath.Glob(filepath.Join(moduleRoot(), "deploy", "clickhouse", "*.sql"))
	c, err := clickhouse.Run(k.ctx, clickhouseImage,
		clickhouse.WithInitScripts(scripts...),
		clickhouse.WithUsername("shortner"),
		clickhouse.WithPassword("shortner"),
		clickhouse.WithDatabase(service),
	)
	if !k.keep(c, err) {
		return ""
	}
	dsn, err := c.ConnectionString(k.ctx)
	if err != nil {
		k.err = err
		return ""
	}

	u, _ := url.Parse(dsn)

	q := u.Query()
	q.Add("username", "shortner")
	q.Add("password", "shortner")
	q.Add("database", service)

	u.RawQuery = q.Encode()

	k.err = ch.Migrate(u.String(), migrations)
	return u.String()
}

func (k *Kit) Nats() string {
	if k.err != nil {
		return ""
	}
	c, err := nats.Run(k.ctx, natsImage)
	if !k.keep(c, err) {
		return ""
	}
	url, err := c.ConnectionString(k.ctx)
	k.err = err
	return url
}

func (k *Kit) Redis() string {
	if k.err != nil {
		return ""
	}
	c, err := redis.Run(k.ctx, redisImage)
	if !k.keep(c, err) {
		return ""
	}
	url, err := c.ConnectionString(k.ctx)
	k.err = err
	return url
}

func (k *Kit) keep(c testcontainers.Container, err error) bool {
	k.containers = append(k.containers, c)
	k.err = err
	return err == nil
}

// moduleRoot finds the directory with go.mod. A test runs in its package's
// directory, somewhere below it.
func moduleRoot() string {
	dir, _ := os.Getwd()
	for dir != filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	return dir
}
