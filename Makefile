# Monorepo entry point ([N25]).
#
# Every product and shared package has a Makefile with the same targets:
#   setup  install tools and dependencies
#   build  compile or generate
#   test   run unit and conformance tests
#   lint   format and static checks
#   run    start the product locally (where it makes sense)
#   docker build the container image (deployable products only)
#
# Usage:
#   make test                # every project
#   make test P=p05          # one product (matches products/p05-*)
#   make build P=protocol    # one shared package (packages/protocol)
#   make sandbox-up          # local docker sandbox (anvil 8283, PostgreSQL)
#   make commercial-integration-test # strict local PostgreSQL and Anvil tests
#   make commercial-integration-test COMMERCIAL_GROUP=settlement # one part of it, as one CI job runs it
#   make commercial-pilot-test PILOT_OUT=/tmp/new-report # local software pilot
#   make docs-check          # design register validators and link check
#   make testnet-consumer-smoke # read-only check of the 8283-v2 consumer settings on the test network

SHELL := /bin/bash

PACKAGES := packages/protocol packages/contracts-abi packages/device-sim
PRODUCTS := products/p01-device-firmware products/p02-user-app products/p03-cloud-mpc-wallet products/p04-merchant-kiosk \
            products/p05-operations-backoffice products/p06-stablenet-contracts \
            products/p07-indexer products/p08-market-services products/p09-travel-ai products/p10-platform
PROJECTS := $(PACKAGES) $(PRODUCTS)

ifdef P
PROJECTS := $(strip $(foreach p,$(PROJECTS),$(if $(filter $(P) $(P)-%,$(notdir $(p))),$(p))))
ifeq ($(PROJECTS),)
$(error no project matches P=$(P))
endif
endif

TARGETS := setup build test lint run docker

.PHONY: $(TARGETS) help sandbox-up sandbox-down docs-check conformance commercial-integration-test commercial-pilot-test \
	testnet-consumer-smoke

help:
	@sed -n '2,20p' Makefile | sed 's/^# \{0,1\}//'
	@echo "projects: $(PROJECTS)"

setup:
	pnpm install
	@for p in $(PROJECTS); do echo "== $$p: setup"; $(MAKE) -C $$p setup || exit 1; done

build lint:
	@for p in $(PROJECTS); do echo "== $$p: $@"; $(MAKE) -C $$p $@ || exit 1; done

test:
	+@python3 -B scripts/run_make_tests.py "$(MAKE)" $(PROJECTS)

run docker:
	@test -n "$(P)" || { echo "make $@ needs P=<product>"; exit 2; }
	@for p in $(PROJECTS); do $(MAKE) -C $$p $@ || exit 1; done

commercial-integration-test:
	python3 -B scripts/test_commercial_integrations.py $(if $(COMMERCIAL_GROUP),--group "$(COMMERCIAL_GROUP)")

commercial-pilot-test:
	python3 -B scripts/test_commercial_integrations.py --human-units --pilot-output "$${PILOT_OUT:?set PILOT_OUT to an empty report directory}"

conformance:
	python3 products/p10-platform/harness/run_conformance.py

# Reads the test network only; not part of `make test` or CI. The committed settings must equal a fresh generation,
# the TEST-ONLY merchant example must pass opsd's start checks, and the indexer profiles are read as P07 reads them.
# SMOKE_DIR receives the generated merchant settings (overwritten each run). SKIP_PINNED=1 passes through to P07
# (products/p07-indexer/README.md, StableNet test network).
SMOKE_DIR ?= $(or $(TMPDIR),/tmp)/nu54-testnet-consumer-smoke
testnet-consumer-smoke:
	python3 -B scripts/testnet_consumer_config.py --check \
		--merchants scripts/testnet_consumer_merchants.TEST-ONLY.json --merchant-out "$(SMOKE_DIR)"
	$(MAKE) -C products/p05-operations-backoffice test-settlement-testnet \
		TARGETS="$(SMOKE_DIR)/settlement-targets.json" COMMERCE="$(SMOKE_DIR)/commerce-profiles.json"
	$(MAKE) -C products/p07-indexer test-chainview-testnet SKIP_PINNED="$(SKIP_PINNED)"

sandbox-up:
	docker compose -f sandbox/compose.yaml up -d

sandbox-down:
	docker compose -f sandbox/compose.yaml down

docs-check:
	python3 docs/content/planning/validate_design_freeze.py >/dev/null
	python3 docs/content/planning/validate_product_wbs.py >/dev/null
	python3 docs/content/planning/validate_design_freeze_02.py --check all
	python3 docs/content/planning/validate_design_freeze_02.py --self-test
	python3 docs/content/commercial/screens/build_book.py --check
	python3 docs/content/commercial/screens/check_journeys.py
	python3 -B docs/content/commercial/screens/test_check_journeys.py
	python3 scripts/check_markdown_links.py
