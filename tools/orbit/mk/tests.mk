COVERAGE_PKG := ./internal/...
COVERAGE_PROFILE := coverage.out

.PHONY: test test-unit test-integration coverage coverage-unit coverage-html help-tests

help-tests:
	@echo "  Tests (mk/tests.mk):"
	@echo "    test              full suite module-wide"
	@echo "    test-unit         the black-box unit tree (tests/unit)"
	@echo "    test-integration  the repository-catalog tree (tests/integration)"
	@echo "    coverage          unit coverage of ./internal/... "
	@echo "    coverage-unit     unit-only coverage report"
	@echo "    coverage-html     write coverage.html"
	@echo ""

test:
	go test ./...

test-unit:
	go test ./tests/unit/...

test-integration:
	go test ./tests/integration/...

coverage: coverage-unit

coverage-unit:
	go test -coverpkg=$(COVERAGE_PKG) -coverprofile=$(COVERAGE_PROFILE) ./tests/unit/...
	bash -o pipefail -c 'go tool cover -func=$(COVERAGE_PROFILE) | tail -1'

coverage-html: coverage-unit
	go tool cover -html=$(COVERAGE_PROFILE) -o coverage.html
