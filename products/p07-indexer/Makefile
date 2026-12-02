# P07 minimal indexer: Go + PostgreSQL ([N19][N25]).
.PHONY: setup build test lint run docker

setup:
	go mod download

build:
	go build -o bin/indexer ./cmd/indexer

test:
	go test ./...

lint:
	test -z "$$(gofmt -l cmd internal)"
	go vet ./...

run:
	go run ./cmd/indexer

docker:
	docker build -f Dockerfile -t nu54/p07-indexer ../..

.PHONY: migrate
migrate:
	python3 ../p10-platform/database/migrate.py p07

# Read-only check of the deployment profiles that scripts/testnet_consumer_config.py wrote, against the public test
# network: the profiles load, the indexer's pinned start, every log since the deployment block and its receipt. It
# sends nothing and is not part of `make test`. SKIP_PINNED=1 skips the pinned start (see README, StableNet test network).
#   make test-chainview-testnet [RPC=https://…] [PROFILES=<deployment-profiles.json>] [SKIP_PINNED=1]
.PHONY: test-chainview-testnet
test-chainview-testnet:
	NU54_TESTNET_SMOKE=1 P07_SMOKE_RPC="$(or $(RPC),https://api.test.stablenet.network/)" NU54_SMOKE_SKIP_PINNED="$(SKIP_PINNED)" \
		P07_SMOKE_PROFILES="$(abspath $(or $(PROFILES),../p06-stablenet-contracts/deployments/consumers/8283-v2/deployment-profiles.json))" \
		go test -tags testnet ./internal/chainview -run TestTestnetChainviewSmoke -v -count=1
