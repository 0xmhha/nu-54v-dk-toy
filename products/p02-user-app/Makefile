# P02 renter phone app: React Native 0.87 + TypeScript, Kotlin and iOS Turbo Modules ([N25]).
.PHONY: setup build test lint run docker

setup:
	pnpm install

build:
	pnpm --filter @nu54/p02-renter typecheck

test:
	python3 -B ../../scripts/test_legal_notices.py
	node --test ../../scripts/test-jest-isolation.test.cjs
	node ../../scripts/test-jest.cjs --runInBand
	# The emulator simulation's own checks: what a run binds and walks, and its stand-in for the phone's requests.
	python3 -B ../../scripts/test_simulate_user_app_entrance.py
	node ../../scripts/test-jest.cjs --runInBand --config ../p05-operations-backoffice/test/order-flow/simulator/checks.jest.config.cjs

lint:
	python3 -B ../../scripts/legal_notices.py --check --app p02-user-app
	pnpm --filter @nu54/p02-renter typecheck
	pnpm exec eslint src test

run:
	npx react-native run-android

docker:
	@echo "P02 is a mobile app; it has no container image"

.PHONY: test-ios-owner-registration
test-ios-owner-registration:
	../../scripts/ios/w0406-smoke/run-registration.sh "$(SIMULATOR_ID)" "$(EVIDENCE_DIR)"

.PHONY: test-ios-owner-backup
test-ios-owner-backup:
	../../scripts/ios/w0406-smoke/run-registration.sh "$(SIMULATOR_ID)" "$(EVIDENCE_DIR)" backup

.PHONY: test-ios-owner-backup-blocked
test-ios-owner-backup-blocked:
	../../scripts/ios/w0406-smoke/run-registration.sh "$(SIMULATOR_ID)" "$(EVIDENCE_DIR)" backup-blocked

.PHONY: test-ios-owner-replacement
test-ios-owner-replacement:
	../../scripts/ios/w0406-smoke/run-registration.sh "$(SIMULATOR_ID)" "$(EVIDENCE_DIR)" replacement

.PHONY: test-ios-owner-board-restore
test-ios-owner-board-restore:
	../../scripts/ios/w0406-smoke/run-registration.sh "$(SIMULATOR_ID)" "$(EVIDENCE_DIR)" board
