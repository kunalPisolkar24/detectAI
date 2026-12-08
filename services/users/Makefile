.DEFAULT_GOAL := run

include mk/local.mk
include mk/secrets.mk
include mk/docker.mk
include mk/migrate.mk
include mk/tests.mk
include mk/load.mk

.PHONY: help
help: help-local help-secrets help-docker help-migrate help-tests help-load
