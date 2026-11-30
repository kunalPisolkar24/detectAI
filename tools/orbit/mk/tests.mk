.PHONY: test help-tests

help-tests:
	@echo "  Tests (mk/tests.mk):"
	@echo "    test    go test ./..."
	@echo ""

test:
	go test ./...
