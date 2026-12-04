.PHONY: tidy vet env run help-local

help-local:
	@echo "Local commands (mk/local.mk):"
	@echo "  tidy      resolve and update go.mod/go.sum"
	@echo "  vet       go vet ./..."
	@echo "  env       create infra/.env from .env.example if missing"
	@echo "  run       run the dev scheduler against the local users service"
	@echo ""

tidy:
	go mod tidy

vet:
	go vet ./...

env:
	@test -f infra/.env || cp infra/.env.example infra/.env
	@echo "infra/.env ready (edit infra/.env to override)"

run:
	@set -a; if [ -f infra/.env ]; then . infra/.env; fi; set +a; \
	USERS_BASE_URL=`echo "$$USERS_BASE_URL" | sed 's/host\.docker\.internal/localhost/'`; \
	go run ./cmd/api
