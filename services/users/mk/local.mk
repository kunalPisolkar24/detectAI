SQLC_VERSION := v1.31.1
SQLC_BIN := $(shell go env GOPATH)/bin/sqlc

.PHONY: tidy vet env run sqlc-install sqlc-generate proto-sync help-local

help-local:
	@echo "Local commands (mk/local.mk):"
	@echo "  tidy          resolve and update go.mod/go.sum"
	@echo "  vet           go vet ./..."
	@echo "  env           create infra/environments/.env from infra/environments/.env.example if missing"
	@echo "  run           run the API locally on the selected plane (infra/environments/.env seeds the shell)"
	@echo "  sqlc-install  install the pinned sqlc CLI"
	@echo "  sqlc-generate generate Go code from migrations and queries"
	@echo "  proto-sync    re-copy chats/inference protos and regenerate stubs"
	@echo ""

tidy:
	go mod tidy

vet:
	go vet ./...

env:
	@test -f infra/environments/.env || cp infra/environments/.env.example infra/environments/.env
	@echo "infra/environments/.env ready (edit infra/environments/.env to override)"

run:
	@set -a; if [ -f infra/environments/.env ]; then . infra/environments/.env; fi; set +a; \
	go run ./cmd/api

sqlc-install:
	go install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)

sqlc-generate:
	$(SQLC_BIN) generate -f database/sqlc.yaml

proto-sync:
	cp ../chats/proto/chat_service.proto proto/chats/chat_service.proto
	sed -i 's|services/chats/proto;chatv1|services/users/proto/chats;chatv1|' proto/chats/chat_service.proto
	cp ../inference/proto/ai_service.proto proto/inference/ai_service.proto
	sed -i '/^package inference\.v1;$$/a option go_package = "github.com/kunalPisolkar24/detectAI/services/users/proto/inference;inferencev1";' proto/inference/ai_service.proto
	cd proto && buf generate
