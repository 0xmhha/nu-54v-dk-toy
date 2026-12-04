.PHONY: build build-c type-check lint test test-c test-ts run clean

PORT ?= 8092
HOST ?= 127.0.0.1
FLASH_FILE ?= build/flash.bin

build: build-c type-check

build-c:
	cmake -B build
	cmake --build build -j

type-check:
	../../node_modules/.bin/tsc --noEmit
	../../node_modules/.bin/tsc -p tsconfig.test.json --noEmit

lint: type-check

test: test-c test-ts

test-c: build-c
	ctest --test-dir build --output-on-failure

test-ts: build-c type-check
	node --experimental-strip-types --no-warnings --test test/bridge_e2e.test.ts test/owner_gatt_e2e.test.ts

run: build-c
	node --experimental-strip-types --no-warnings bridge/server.ts --host $(HOST) --port $(PORT) --flash-file $(FLASH_FILE)

clean:
	rm -rf build
