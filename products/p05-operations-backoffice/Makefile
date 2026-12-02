# P05 operations back-office: Go core + opsctl now, opsd mTLS and React operations web ([N20][N25]).
.PHONY: setup build test lint run docker

setup:
	go mod download
	pnpm install

build:
	go build -o bin/opsctl ./cmd/opsctl
	go build -o bin/opsd ./cmd/opsd
	go build -o bin/rental-collect ./cmd/rental-collect
	pnpm --filter @nu54/p05-backoffice-web build

test:
	go test ./...
	pnpm --filter @nu54/p05-backoffice-web test

lint:
	test -z "$$(gofmt -l cmd internal)"
	go vet ./...
	pnpm --filter @nu54/p05-backoffice-web typecheck

run:
	go run ./cmd/opsd

docker:
	docker build -f Dockerfile -t nu54/p05-opsd ../..

.PHONY: migrate
migrate:
	python3 ../p10-platform/database/migrate.py p05

.PHONY: commerce-test

commerce-test:
	@test -n "$$P05_COMMERCE_TEST_DATABASE_URL" || { echo "P05_COMMERCE_TEST_DATABASE_URL must name a local migrated nu54_commerce_* scratch DB"; exit 1; }
	go test -count=1 -v ./internal/commerce

.PHONY: rental-browser-test
rental-browser-test:
	sh test/settlement/anvil.sh --rental-browser

# Read-only: opsd's start checks of generated payment settings against the public test network (code, tokens,
# GasSponsor relay and actions). It sends nothing and is not part of `make test`. RELAY defaults to the
# sponsor-stablenet account of deployments/8283-v2.json. The root target testnet-consumer-smoke supplies the files.
#   make test-settlement-testnet TARGETS=<settlement-targets.json> COMMERCE=<commerce-profiles.json> [RPC=…] [RELAY=0x…]
.PHONY: test-settlement-testnet
test-settlement-testnet:
	NU54_TESTNET_SMOKE=1 P05_SMOKE_RPC="$(or $(RPC),https://api.test.stablenet.network/)" \
		P05_SMOKE_RELAY="$(or $(RELAY),0xa2c9b88db19fae37809041edb8c87275432b04e8)" \
		P05_SMOKE_TARGETS="$(abspath $(TARGETS))" P05_SMOKE_COMMERCE_PROFILES="$(abspath $(COMMERCE))" \
		go test -tags testnet ./cmd/opsd -run TestTestnetSettlementTargetsSmoke -v -count=1
