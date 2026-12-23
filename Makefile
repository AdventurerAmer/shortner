# constants
VERSION ?= $(shell git describe --always --dirty)

AUTH_DB_URL := postgres://shortner:shortner@localhost:5432/auth?sslmode=disable
export AUTH_DB_URL

AUTH_MIGRATIONS_PATH := ./internal/db/auth/migrations
export AUTH_MIGRATIONS_PATH

NOTIFY_DB_URL := postgres://shortner:shortner@localhost:5432/notify?sslmode=disable
export NOTIFY_DB_URL

NOTIFY_MIGRATIONS_PATH := ./internal/db/notify/migrations
export NOTIFY_MIGRATIONS_PATH

URL_MAPPINGS_URL := cassandra://localhost:9042/shortner
export URL_MAPPINGS_URL

URL_MAPPINGS_MIGRATIONS_PATH := ./internal/db/urlmapping/migrations
export URL_MAPPINGS_MIGRATIONS_PATH

ANALYTICS_URL := clickhouse://localhost:9000?username=shortner&password=shortner&database=analytics
export ANALYTICS_URL

ANALYTICS_MIGRATIONS_PATH := ./internal/db/analytics/migrations
export ANALYTICS_MIGRATIONS_PATH

# migrations
PHONY: auth-migrate-create auth-migrate-up auth-migrate-down\
auth-migrate-force auth-migrate-version

auth-migrate-create:
	@migrate create -ext sql -dir $(AUTH_MIGRATIONS_PATH) -seq $(NAME)

auth-migrate-up:
	@migrate -path $(AUTH_MIGRATIONS_PATH) -database $(AUTH_DB_URL) up

auth-migrate-down:
	@migrate -path $(AUTH_MIGRATIONS_PATH) -database $(AUTH_DB_URL) down 1

auth-migrate-force:
	@migrate -path $(AUTH_MIGRATIONS_PATH) -database $(AUTH_DB_URL) force $(VERSION)

auth-migrate-version:
	@migrate -path $(NOTIFY_MIGRATIONS_PATH) -database $(AUTH_DB_URL) version

PHONY: notify-migrate-create notify-migrate-up notify-migrate-down\
notify-migrate-version notify-migrate-force

notify-migrate-create:
	@migrate create -ext sql -dir $(NOTIFY_MIGRATIONS_PATH) -seq $(NAME)

notify-migrate-up:
	@migrate -path $(NOTIFY_MIGRATIONS_PATH) -database $(NOTIFY_DB_URL) up

notify-migrate-down:
	@migrate -path $(NOTIFY_MIGRATIONS_PATH) -database $(NOTIFY_DB_URL) down 1

notify-migrate-force:
	@migrate -path $(NOTIFY_MIGRATIONS_PATH) -database $(NOTIFY_DB_URL) force $(VERSION)

notify-migrate-version:
	@migrate -path $(NOTIFY_MIGRATIONS_PATH) -database $(NOTIFY_DB_URL) version

PHONY: urlmapping-migrate-create urlmapping-migrate-up urlmapping-migrate-down\
urlmapping-migrate-version urlmapping-migrate-force

urlmapping-migrate-create:
	@migrate create -ext cql -dir $(URL_MAPPINGS_MIGRATIONS_PATH) -seq $(NAME)

urlmapping-migrate-up:
	@migrate -path $(URL_MAPPINGS_MIGRATIONS_PATH) -database $(URL_MAPPINGS_URL) up

urlmapping-migrate-down:
	@migrate -path $(URL_MAPPINGS_MIGRATIONS_PATH) -database $(URL_MAPPINGS_URL) down 1

urlmapping-migrate-force:
	@migrate -path $(URL_MAPPINGS_MIGRATIONS_PATH) -database $(URL_MAPPINGS_URL) force $(VERSION)

urlmapping-migrate-version:
	@migrate -path $(URL_MAPPINGS_MIGRATIONS_PATH) -database $(URL_MAPPINGS_URL) version

PHONY: analytics-migrate-create analytics-migrate-up analytics-migrate-down\
analytics-migrate-version analytics-migrate-force

analytics-migrate-create:
	@migrate create -ext sql -dir $(ANALYTICS_MIGRATIONS_PATH) -seq $(NAME)

analytics-migrate-up:
	@migrate -path $(ANALYTICS_MIGRATIONS_PATH) -database $(ANALYTICS_URL) up

analytics-migrate-down:
	@migrate -path $(ANALYTICS_MIGRATIONS_PATH) -database $(ANALYTICS_URL) down 1

analytics-migrate-force:
	@migrate -path $(ANALYTICS_MIGRATIONS_PATH) -database $(ANALYTICS_URL) force $(VERSION)
	
analytics-migrate-version:
	@migrate -path $(ANALYTICS_MIGRATIONS_PATH) -database $(ANALYTICS_URL) version


# secrets
.PHONY: gen-auth-keys
gen-auth-keys:
	@mkdir -p secrets/auth
	@test ! -e secrets/auth/ed25519.pem || (echo "secrets/auth/ed25519.pem exists, keeping it" && exit 1)
	@umask 077 && openssl genpkey -algorithm ed25519 -out secrets/auth/ed25519.pem
	@openssl pkey -in secrets/auth/ed25519.pem -pubout -out secrets/auth/ed25519.pub.pem
	@ls -l secrets

run-%: export OTEL_EXPORTER_OTLP_ENDPOINT = http://localhost:4318

# utilties
PHONY: run-migrate
run-migrate:
	@go build -o "-X main.version=$(VERSION)" ./bin/migrate ./cmd/migrate
	@./bin/migrate -env-file=.env.development

# services
PHONY: run-analytics run-auth run-clicks run-notify run-redirecting run-shortening

run-auth:
	@go build -ldflags "-X main.version=$(VERSION)" -o ./bin/auth ./cmd/auth
	@./bin/auth -env-file=.env.development

run-shortening:
	@go build -ldflags "-X main.version=$(VERSION)" -o ./bin/shortening ./cmd/shortening
	@./bin/shortening -env-file=.env.development

run-redirecting:
	@go build -ldflags "-X main.version=$(VERSION)" -o ./bin/redirecting ./cmd/redirecting
	@./bin/redirecting -env-file=.env.development

run-analytics:
	@go build -ldflags "-X main.version=$(VERSION)" -o ./bin/analytics ./cmd/analytics
	@./bin/analytics -env-file=.env.development

run-worker:
	@go build -ldflags "-X main.version=$(VERSION)" -o ./bin/worker ./cmd/worker
	@./bin/worker -env-file=.env.development

run-notify:
	@go build -ldflags "-X main.version=$(VERSION)" -o ./bin/notify ./cmd/notify
	@./bin/notify -env-file=.env.development

# docker
PHONY: up down

up:
	@docker compose up --build -d --wait

down:
	@docker-compose down -v

# infrastructure
PHONY: auth-exec
auth-exec:
	@docker-compose exec postgres psql -U shortner -d auth -c "$(QUERY)"

PHONY: test test-race
test:
	@go test -count=1 ./...

test-race:
	@CGO_ENABLED=1 go test -count=1 -race ./...