# constants

AUTH_DB_URL := postgres://auth:auth@localhost:5432/auth?sslmode=disable
export AUTH_DB_URL

AUTH_MIGRATIONS_PATH := ./internal/db/auth/migrations
export AUTH_MIGRATIONS_PATH

# migrations

PHONY: auth-migrate-create auth-migrate-up auth-migrate-down

auth-migrate-create:
	@migrate create -ext sql -dir $(AUTH_MIGRATIONS_PATH) -seq $(NAME)

auth-migrate-up:
	@migrate -path $(AUTH_MIGRATIONS_PATH) -database $(AUTH_DB_URL) up

auth-migrate-down:
	@migrate -path $(AUTH_MIGRATIONS_PATH) -database $(AUTH_DB_URL) down 1

auth-migrate-version:
	@migrate -path $(AUTH_MIGRATIONS_PATH) -database $(AUTH_DB_URL) version

# secrets
.PHONY: gen-auth-keys
gen-auth-keys:
	@mkdir -p secrets/auth
	@test ! -e secrets/auth/ed25519.pem || (echo "secrets/auth/ed25519.pem exists, keeping it" && exit 1)
	@umask 077 && openssl genpkey -algorithm ed25519 -out secrets/auth/ed25519.pem
	@openssl pkey -in secrets/auth/ed25519.pem -pubout -out secrets/auth/ed25519.pub.pem
	@ls -l secrets

# services

PHONY: run-auth run-users run-shortening run-redirecting run-analytics run-clicks run-email

run-auth:
	@go build -o ./bin/auth ./cmd/services/auth
	@./bin/auth -env-file=.env.local

run-users:
	@go build -o ./bin/users ./cmd/services/users
	@./bin/users -env-file=.env.local

run-shortening:
	@go build -o ./bin/shortening ./cmd/services/shortening
	@./bin/shortening -env-file=.env.local

run-redirecting:
	@go build -o ./bin/redirecting ./cmd/services/redirecting
	@./bin/redirecting -env-file=.env.local

run-analytics:
	@go build -o ./bin/analytics ./cmd/services/analytics
	@./bin/analytics -env-file=.env.local

run-clicks:
	@go build -o ./bin/clicks ./cmd/workers/clicks
	@./bin/clicks -env-file=.env.local

run-email:
	@go build -o ./bin/email ./cmd/workers/email
	@./bin/email -env-file=.env.local

# docker
PHONY: up down downv

up:
	@docker compose up -d --build --wait

down:
	@docker-compose down

downv:
	@docker-compose down -v

# infrastructure
PHONY: auth-exec
auth-exec:
	@docker-compose exec postgres psql -U auth -d auth -c "$(QUERY)"

PHONY: test_url_mapping_repo
test_url_mapping_repo:
	@CGO_ENABLED=1 go test -race -count=1 ./internal/repos/urlmappingsrepo

PHONY: test_analytics_repo
test_analytics_repo:
	@CGO_ENABLED=1 go test -race -count=1 ./internal/repos/analyticsrepo

PHONY: test_redirecting
test_redirecting:
	@CGO_ENABLED=1 go test -race -count=1 ./internal/repos/urlmappings ./internal/core/services/redirecting

PHONY: test_shortening
test_shortening:
	@CGO_ENABLED=1 go test -race -count=1 ./internal/repos/urlmappings ./internal/core/services/shortening

PHONY: test_analytics
test_analytics:
	@CGO_ENABLED=1 go test -race -count=6 ./internal/repos/analyticsrepo ./internal/core/services/analytics

PHONY: tests
tests:
	@CGO_ENABLED=1 go test -race -count=1 ./internal/repos/urlmappingsrepo ./internal/repos/analyticsrepo ./internal/core/services/redirecting ./internal/core/services/shortening ./internal/core/services/analytics