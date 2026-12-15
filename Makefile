# constants

AUTH_DB_URL := postgres://shortner:shortner@localhost:5432/auth?sslmode=disable
export AUTH_DB_URL

NOTIFY_DB_URL := postgres://shortner:shortner@localhost:5432/notify?sslmode=disable
export NOTIFY_DB_URL

AUTH_MIGRATIONS_PATH := ./internal/db/auth/migrations
export AUTH_MIGRATIONS_PATH

NOTIFY_MIGRATIONS_PATH := ./internal/db/notify/migrations
export NOTIFY_MIGRATIONS_PATH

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
	@migrate -path $(NOTIFY_MIGRATIONS_PATH) -database $(NOTIFY_DB_URL) version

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

# secrets
.PHONY: gen-auth-keys
gen-auth-keys:
	@mkdir -p secrets/auth
	@test ! -e secrets/auth/ed25519.pem || (echo "secrets/auth/ed25519.pem exists, keeping it" && exit 1)
	@umask 077 && openssl genpkey -algorithm ed25519 -out secrets/auth/ed25519.pem
	@openssl pkey -in secrets/auth/ed25519.pem -pubout -out secrets/auth/ed25519.pub.pem
	@ls -l secrets

# services
PHONY: run-analytics run-auth run-clicks run-notify run-redirecting run-shortening

run-auth:
	@go build -o ./bin/auth ./cmd/auth
	@./bin/auth -env-file=.env.local

run-shortening:
	@go build -o ./bin/shortening ./cmd/shortening
	@./bin/shortening -env-file=.env.local

run-redirecting:
	@go build -o ./bin/redirecting ./cmd/redirecting
	@./bin/redirecting -env-file=.env.local

run-analytics:
	@go build -o ./bin/analytics ./cmd/analytics
	@./bin/analytics -env-file=.env.local

run-clicks:
	@go build -o ./bin/clicks ./cmd/clicks
	@./bin/clicks -env-file=.env.local

run-notify:
	@go build -o ./bin/notify ./cmd/notify
	@./bin/notify -env-file=.env.local

# docker
PHONY: up down

up:
	@docker compose up --build -d --wait

down:
	@docker-compose down -v

# infrastructure
PHONY: auth-exec
auth-exec:
	@docker-compose exec postgres psql -U auth -d auth -c "$(QUERY)"

PHONY: tests
tests:
	@CGO_ENABLED=1 go test -race -count=1 ./internal/repos/urlmappingsrepo ./internal/repos/analyticsrepo ./internal/core/services/redirecting ./internal/core/services/shortening ./internal/core/services/analytics