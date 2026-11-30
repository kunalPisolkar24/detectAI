.PHONY: build fmt tidy vet run help-local

help-local:
	@echo "Local commands (mk/local.mk):"
	@echo "  build    go build -o orbit ."
	@echo "  fmt      gofmt -w ."
	@echo "  tidy     go mod tidy"
	@echo "  vet      go vet ./..."
	@echo "  run      go run ."
	@echo ""

build:
	go build -o orbit .

fmt:
	gofmt -w .

tidy:
	go mod tidy

vet:
	go vet ./...

run:
	go run .
