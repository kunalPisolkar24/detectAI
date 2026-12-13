.DEFAULT_GOAL := help

include mk/tests.mk

.PHONY: help
help: help-tests
	@echo "  Publishing (New Relic): run the Orbit TUI from the repo root and"
	@echo "  select plane floci + component observability (check, plan, apply,"
	@echo "  state backup/restore/recover all live there):"
	@echo "    make -C tools/orbit run"
