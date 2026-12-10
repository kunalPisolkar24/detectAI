.PHONY: build fmt tidy vet run help-local

help-local:
	@echo "Local commands (mk/local.mk) — run make from tools/orbit:"
	@echo "  build    go build -o orbit ./cmd/orbit"
	@echo "  fmt      gofmt -w ."
	@echo "  tidy     go mod tidy"
	@echo "  vet      go vet ./..."
	@echo "  run      go run ./cmd/orbit"
	@echo ""

build:
	go build -o orbit ./cmd/orbit

fmt:
	gofmt -w .

tidy:
	go mod tidy

vet:
	go vet ./...

run:
	go run ./cmd/orbit
