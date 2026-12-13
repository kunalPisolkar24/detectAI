.DEFAULT_GOAL := help

# Offline terraform checks; nothing here needs a New Relic key. init clears
# the recorded backend first: a plane run (Floci or real AWS) leaves an S3
# record in .terraform/ that -backend=false init would still consult.

.PHONY: env fmt init validate test help help-tests

TF_DIR := terraform

help: help-tests
	@echo "  Publishing (New Relic): run the Orbit TUI from the repo root and"
	@echo "  select plane floci + component observability (check, plan, apply,"
	@echo "  state backup/restore/recover all live there):"
	@echo "    make -C tools/orbit run"

help-tests:
	@echo "  Tests (Makefile):"
	@echo "    env        create envs/.env from envs/.env.example if missing"
	@echo "    fmt        terraform fmt -check -recursive -diff"
	@echo "    init       terraform init -backend=false (offline, for validate/test)"
	@echo "    validate   terraform validate"
	@echo "    test       terraform test (mocked, no network, no key)"
	@echo ""

env:
	@test -f envs/.env || cp envs/.env.example envs/.env
	@echo "envs/.env ready (edit envs/.env to fill NEW_RELIC_API_KEY)"

fmt:
	terraform -chdir=$(TF_DIR) fmt -check -recursive -diff

init:
	rm -f $(TF_DIR)/.terraform/terraform.tfstate
	terraform -chdir=$(TF_DIR) init -backend=false -input=false

validate:
	terraform -chdir=$(TF_DIR) validate

test:
	terraform -chdir=$(TF_DIR) test
