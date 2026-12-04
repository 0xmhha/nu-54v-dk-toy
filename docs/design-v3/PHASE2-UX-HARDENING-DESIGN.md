# Phase 2 UX, Mobile BLE/Keystore, Indexer, Travel AI, MPC, Market & Firmware Hardening Design and Verification Plan

- **Branch Baseline**: `fix/phase2-ux-hardening-and-polish` (branched from `fix/phase1-security-and-protocol-hardening`)
- **Status**: Frozen Implementation & Independent Verification Specification (5 Disjoint Tracks)
- **Precedence**: Hardens UX feedback, mobile BLE/Keystore/ProGuard reliability, simulator/firmware parity, rate limits, PII redaction, keeper robustness, and production deployment boundaries across [System Architecture](./SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md), [Design v3.1 Hardening](./DESIGN-V3.1-GAP-CLOSURE-AND-VERIFICATION.md), [Phase 0 Hotfixes](./PHASE0-HOTFIX-DESIGN-AND-VERIFICATION.md), [Phase 1 Security Hardening](./PHASE1-SECURITY-HARDENING-DESIGN.md), and [Travel AI & Map Architecture](./TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md).

> [!IMPORTANT]
> Every file path, symbol name, byte layout, PostgreSQL migration constraint, and CI workflow assertion in this document was verified directly against the current repository source and [ci.yml](../../.github/workflows/ci.yml). Parallel implementers MUST NOT edit outside their assigned track directories.

---

## Executive Matrix — All Phase 2 Work Items

| ID | Track | Component(s) | Core Vulnerability / UX Gap Fixed | Key Existing CI / Parity Constraint |
|---|---|---|---|---|
| **M-01** | `P2-FW` + `P2-P02` | P01 `device_recovery_pin.*`, `device_pilot.c`; P02 `ownerSession.ts`, `boardReturn.ts` | PIN change failure hangs phone ~120s without error code and leaves management BLE link open on `failed:` | Preserve `test_recovery_pin_guard.c` (`== -1`), `pinLock.test.tsx` (`[0x8a, 1]` -> `BOARD_REPLY`), `mockBoardVerification.test.tsx` (`[0x8a, 0]` -> `BOARD_REPLY`), untouched `board_host.c`, and `simulate_user_app_mock_board.py:249` (`"보드가 PIN을 바꾸지 않았습니다"`) |
| **M-02** | `P2-FW` | P01 host test suite (`products/p01-device-firmware/test/**`) | Positive `0x85` (`NU54_SPEND_ACCOUNT_PROOF_OP`) wire-path & execution coverage missing in P01 host suite | `board_host.c` MUST stay untouched (`simulate_user_app_mock_board.py:105` asserts `0x85 not in seen()`); add positive `0x85` coverage inside `products/p01-device-firmware/test/` |
| **P01-Sim** | `P2-FW` | `products/p01-device-simulator/**` | Simulator defaults vs firmware (`NU54_CHORD_MS` 5000ms, `0x00030100`, `100000` sats) need documented parity and boundary tests | `bridge_e2e.test.ts` + `c_hal_unit.c` enforce exact parity with `@nu54/device-sim` (`0x00020000`, `50000`, `3000u`); default constants remain lockstep with opt-in config flags |
| **H-04** | `P2-P02` | P02 `boardLink.ts`, `simV2Bridge.ts`, `WalletHome.tsx`, `OwnerKeys.kt`, `build.gradle` | `__DEV__` SimV2 dev-bridge discovery not wired; `OwnerKeys.kt` uses deprecated `isInsideSecureHardware` | Strictly dead-code-eliminate `SimV2DevBridge` in Release (`__DEV__`); upgrade to API 31+ `securityLevel` (`TEE`/`STRONGBOX`) with **Debug-only** opt-in `-Pnu54AllowEmulatorKey=true` |
| **M-03** | `P2-P02` | P02 `RenterBleModule.kt`, `RenterBle.mm` | Android: unguarded pairing variant, dead `emitOnBondLost`, plaintext storage, silent `removeBond` catch; iOS: no `AllowDuplicatesKey`, unsynced writes, stale RPA cache | Keep `iosBleWindow.test.ts`, Android runtime graph, and BLE module JS signatures compatible; throttle iOS scan callbacks (250ms unless `maker` changes) |
| **M-04** | `P2-P02` | P02 `android/app/build.gradle`, `proguard-rules.pro` | Android Release build had R8/ProGuard disabled | Enable `enableProguardInReleaseBuilds = true` with zero new Gradle dependencies so `bash scripts/android/test_release.sh p02` & `check_runtime_graph.py` stay green |
| **M-05** | `P2-P02` | P02 `TravelHome.tsx`, `WalletHome.tsx`, `BoardLife.tsx`, `App.tsx` | Travel viewport misses updates/errors; stale `"SW2를 눌러 거절하세요"` & `"보드 연결하기"` shown after enrollment; `'accounts'` missing in `settingsScreens` | Preserve `boardHeldEnrollmentUi.test.tsx:147-149` (`testID="board-id-suffix"` + `"보드 라벨의 끝 6자리와 같은지 확인하세요"`), `homeTabs.test.tsx:110`, and `orderPaymentUi.test.tsx:458` |
| **M-06** | `P2-P02` | P02 `TaxFreeCheckoutCard.tsx`, `taxFreeCheckout.test.tsx` | Passport field lacked masking/autofill protection; default component salt used fixed `'nu54-taxfree-v3'` | Keep optional explicit `salt` param on `derivePassportDigest` + optional `passportSalt` prop; use CSPRNG 16B default per checkout; update `taxFreeCheckout.test.tsx`; strict TS (no `any`) |
| **P04-05** | `P2-P04` | P04 `products/p04-merchant-kiosk/src/**` | Entrance QR lacked optional signed branch attestation & expiry verification | Add signed entrance QR helper/verifier (`nu54://shop/<branch>?sig=...&exp=...`) inside P04 while staying 100% backward-compatible with `@nu54/protocol` `makeEntranceQr` |
| **P04-06** | `P2-P04` | P04 `App.tsx`, `chain/rpc.ts`, `kiosk/receipt.ts`, `test/**` | Cleartext `http://` endpoints allowed in Release builds on `rpc`, `indexerUrl`, `anchorUrl` | Enforce `https://` in Release (loopback `http://` only in `__DEV__`); update P04 tests (`receipt.test.ts`, etc.) to `https://` + add cleartext rejection tests |
| **P04-07** | `P2-P04` | P04 `NusBleModule.kt` | `onScanFailed` double-rejects promise with `main.postDelayed`; `connecting`/`writing` race across GATT callbacks & JS threads | Single-settlement wrapper cancels timeout runnable; lock `connecting`/`writing` state across threads; verify `bash scripts/android/test_release.sh p04` |
| **P07-M01** | `P2-P07-P09-P03-DEPLOY` | P07 `public.go`, `public_charge.go` | Unthrottled public API endpoints & runtime env parsing/wildcard CORS | Per-IP token-bucket rate limiter on `PublicHandler()` & `ExchangeHandlerWithCORS`; startup-parsed `P07_CORS_ORIGIN`, `Vary: Origin`, wildcard only with `P07_CORS_ALLOW_WILDCARD_DEV=1` |
| **P07-M02** | `P2-P07-P09-P03-DEPLOY` | P07 `migrations/025_charge_exchange_strict_views.sql`, `charge_exchange_test.go` | `023` functions included `pg_temp` in `search_path`; public exchange views did not require secondary chain watermark check when event height exists | Additive view/function-only migration (`025`, zero column edits -> `field-purpose.json` unchanged, `test_composition.py` green, no `BEGIN`/`COMMIT`/`ROLLBACK`); preserve `TestPostgresChargeExchange*` |
| **P09-M01** | `P2-P07-P09-P03-DEPLOY` | P09 `internal/records/concierge.go`, `concierge_test.go` | `ScrubPII` missed unhyphenated intl/KR phones, next-gen/lowercase passports, unmasked RRNs, 64-hex secrets, space/label coords; `DispatchError` leaked internal URLs | Scrub BEFORE any external OpenAI/Ollama/P05 call; preserve existing token labels `[REDACTED_*]` & add `[REDACTED_RRN]`; exclude UUIDs from hex scrubber; sanitize `DispatchError` |
| **P03-02** | `P2-P07-P09-P03-DEPLOY` | P03 `internal/wallet/http.go`, `recovery_review.go` | Wallet HTTP API lacked per-IP rate limiting; refusal-gateway TLS lacked SPKI pinning | Per-IP HTTP rate limiter on `wallet.API.Handler()`; configurable `RefusalAllowedSPKIs` allowlist keeping existing mTLS test certs passing |
| **P03-03** | `P2-P07-P09-P03-DEPLOY` | P03 `cmd/mpc-coordinator/main.go`, `internal/wallet/**` | Production default allowed low `RecoveryDelaySeconds` (60s) without explicit lab opt-in | Raise non-lab minimum `RecoveryDelaySeconds` to `3600` (1h), gating `60..600` behind explicit `AllowLabRecoveryDelay` / `-allow-lab-recovery-delay` while keeping `run_postgres.py` green |
| **P10-L01** | `P2-P07-P09-P03-DEPLOY` | `deploy/demo/Caddyfile.example`, `deploy/supabase/00-preflight-and-lockdown.sql` | Caddy example used `tls_insecure_skip_verify`; Supabase preflight lacked default privilege lockdown on `public` tables | Replace with `tls_trusted_ca_certs /etc/nu54/certs/ca.pem`; revoke `anon, authenticated` privileges + default privileges in `00-preflight-and-lockdown.sql` |
| **M-06-INFRA** | `P2-P07-P09-P03-DEPLOY` | `scripts/android/maven-mirror.init.gradle`, `scripts/simulate_user_app.py` | Maven Central 429 flakiness on CI/local Android builds; single fixed E2E port prevents parallel AVD runs | Opt-in Google Asia mirror init script + `--host-port`, `--bundler-port`, `--control-port` CLI flags defaulting to `8790`/`8785` |
| **P08-01** | `P2-P08` | P08 `cmd/marketd/main.go`, `internal/market/signer.go` (new), `chain.go`, `quote.go`, `deploy.go` | Raw hex private keys only loaded via env vars with no keyfile permission check or byte zeroization | Add `DigestSigner` interface + `0600`-checked `P08_*_KEY_FILE` loaders with explicit key-byte zeroization alongside env fallback for `anvil.sh` |
| **P08-02** | `P2-P08` | P08 `internal/market/keeper.go`, `integration_test.go` | Old stalled finality check blocked independent positions; fixed `< 32` position scan cap; unbounded gas price | Decouple per-position finality rechecks from blocking unrelated jobs; paginate position scan past 32; enforce `P08_KEEPER_MAX_GAS_PRICE_GWEI` (default `100` gwei matching `authorizeRelay`) |
| **P08-03** | `P2-P08` | P08 `internal/market/http.go`, `cmd/marketd/main.go` | `marketd serve` endpoints lacked per-IP rate limiting and optional bearer authentication | Per-IP token-bucket limiter on `POST /v1/quotes` & `POST /v1/transactions` + constant-time `P08_SERVE_AUTH_TOKEN` bearer check (unauthenticated loopback lab default for `anvil.sh`) |

---

## Section 1 — Frozen Cross-Track Contracts & Parity Invariants

### 1.1 Contract A (`M-01`): Explicit PIN Change Error Wire Format & Management Disconnect (`P2-FW` ↔ `P2-P02`)

Existing Jest and host C tests enforce three strict constraints that MUST NOT be violated:
1. `pinLock.test.tsx:77-78` passes 2-byte `Uint8Array.of(0x8a, 1)` to `changePin()` and asserts rejection with `'BOARD_REPLY'`.
2. `mockBoardVerification.test.tsx:466-468` passes 2-byte `Uint8Array.of(0x8a, 0)` to `changePin()` and asserts `'BOARD_REPLY'`.
3. `test_recovery_pin_guard.c:51,56` asserts `device_recovery_pin_guarded(...) == -1` on guard/entry failure, and `board_host.c:307` stubs `device_recovery_pin_replace(...)` returning `-1` without linking `bt_conn_disconnect` or `device_recovery_pin_last_error`.
4. `scripts/simulate_user_app_mock_board.py:249` asserts UI text contains `"보드가 PIN을 바꾸지 않았습니다"` when PIN change fails due to wrong PIN.

To satisfy every existing test while eliminating the ~120s timeout UX hang, **Contract A freezes a 3-byte typed failure frame** on `NU54_SPEND_PIN_CHANGE_OP` (`0x8a`):

```text
Success (unchanged):       [0x8a]                     (1 byte)
SW2 User Cancel (unchanged): [0x00]                   (1 byte)
Legacy Invalid (unchanged):  [0x8a, any]              (2 bytes -> rejected as 'BOARD_REPLY')
Typed PIN Failure (NEW):   [0x8a, 0x01, err_code]     (3 bytes)
```

#### Frozen `nu54_pin_err_t` Wire Codes (`Byte 2`)

| Code | C Enum (`device_recovery_pin.h`) | Firmware Meaning | P02 `ownerSession.ts` Error Code | P02 `boardReturn.ts` Korean Message (`boardFailure`) |
|---|---|---|---|---|
| `0x00` | `NU54_PIN_ERR_NONE` | No error recorded (never emitted as failure code; 3-byte reply with `0x00` maps to `BOARD_REPLY`) | `BOARD_REPLY` | Default board reply fallback |
| `0x01` | `NU54_PIN_ERR_WRONG` | Old PIN verification failed (attempt count incremented, not locked/waiting) | `PIN_WRONG` | `'보드가 PIN을 바꾸지 않았습니다. 지금 입력한 기존 PIN이 틀렸습니다. 틀린 횟수에 들어가니 확인한 뒤 다시 시도하세요.'` |
| `0x02` | `NU54_PIN_ERR_WAIT` | Exponential backoff cooldown active (`wait_left > 0`) | `ORDER_PIN_WAIT` | Existing `'PIN을 여러 번 틀려 보드가 입력을 막았습니다. 내 보드에서 남은 시간을 확인하세요.'` |
| `0x03` | `NU54_PIN_ERR_LOCKED` | 10 consecutive wrong PINs reached permanent lock (`DEVICE_PIN_IS_LOCKED`) | `PIN_LOCKED` | Existing `'PIN을 10번 틀려 보드의 PIN이 잠겼습니다. 남은 돈을 반납받을 주소로 보내는 것만 할 수 있고, 반납이 확정된 뒤 버튼으로 초기화합니다.'` |
| `0x04` | `NU54_PIN_ERR_WEAK` | New PIN rejected by `nu54_pin_is_weak` (e.g., `0000`, `1234`, `9876`) | `PIN_WEAK` | `'보드가 PIN을 바꾸지 않았습니다. 새 PIN이 0000, 1234, 9876처럼 너무 단순합니다. 다른 4자리 숫자를 입력하세요.'` |
| `0x05` | `NU54_PIN_ERR_MISMATCH` | Second confirmation PIN did not match first new PIN | `PIN_MISMATCH` | `'보드가 PIN을 바꾸지 않았습니다. 두 번 입력한 새 PIN이 서로 다릅니다. 같은 4자리 숫자로 다시 시도하세요.'` |
| `0x06` | `NU54_PIN_ERR_TIMEOUT` | Board PIN entry timed out (`NU54_PIN_TIMEOUT`) | `PIN_TIMEOUT` | `'보드가 PIN을 바꾸지 않았습니다. 제한 시간 안에 보드에서 PIN을 모두 입력하지 못했습니다.'` |

> [!NOTE]
> Every new PIN-change message (`PIN_WRONG`, `PIN_WEAK`, `PIN_MISMATCH`, `PIN_TIMEOUT`) preserves the exact prefix `"보드가 PIN을 바꾸지 않았습니다"` required by `scripts/simulate_user_app_mock_board.py:249`, while distinguishing the root cause for real users. Legacy silent disconnects (older firmware before Phase 2) fall back cleanly to `this.pinNotChanged(error, generation)` -> `PIN_LOCKED` / `ORDER_PIN_WAIT` / `PIN_NOT_CHANGED`.

#### BLE Disconnect Ordering Invariant (`device_pilot.c`)
1. `spending_button()` runs under `pilot_lock`. If `op == NU54_SPEND_PIN_CHANGE_OP`, `approved == true`, prompt matches `pending_prompt`, and `connection` + `session_live` hold when `pin != 0` or `changed != 0`: transmit `[0x8a, 0x01, err_code]` via `nu54_v2_link_send(&link, &reply, send_frame, NULL)` BEFORE returning `-1`. (Only suppress sending if `prompt != pending_prompt`, `!connection`, or session already expired).
2. Returning `-1` routes `device_pilot_button()` to `failed:`.
3. Inside `device_pilot_button()` under `pilot_lock`: snapshot `failed_conn = (profile == NU54_V2_MANAGEMENT && connection) ? bt_conn_ref(connection) : NULL;`, call `reset_link();` (clears session state & unrefs `connection`), show refused LED if `!done_well`, **unlock `pilot_lock`**, and THEN call `bt_conn_disconnect(failed_conn, BT_HCI_ERR_REMOTE_USER_TERM_CONN); bt_conn_unref(failed_conn);`. Calling `bt_conn_disconnect` strictly *after* sending `[0x8a, 0x01, err_code]` and *after* releasing `pilot_lock` prevents Zephyr `disconnected()` callback mutex inversion and ensures the phone receives the 3-byte GATT notification before ACL termination.
4. Guard `bt_conn_ref`/`bt_conn_disconnect` in `device_pilot_button()` with `#if defined(__ZEPHYR__) || defined(NU54_TEST_PILOT_DISCONNECT_ON_FAIL)` so untouched `products/p05-operations-backoffice/test/order-flow/board/board_host.c` compiles with zero changes!

---

### 1.2 Simulator ↔ Firmware Parity Lockstep Contract (`P01-Sim`)

`products/p01-device-simulator/test/bridge_e2e.test.ts` and `c_hal_unit.c` test exact parity between C-HAL `nu54_fw_sim` and TS `@nu54/device-sim` (`packages/device-sim/**`, which is **outside** Track 1's write scope):

| Constant | Firmware Value (`core/include/` & `app/`) | Current Simulator & `@nu54/device-sim` Value | Phase 2 Frozen Decision |
|---|---|---|---|
| `fw_version` | `0x00030100` | `0x00020000` (`sim_main.c:39`, `c_hal_unit.c:251,497`, `spendingDeviceV2.ts:217`) | **Keep default `0x00020000`** for `@nu54/device-sim` parity; add opt-in CLI/env `NU54_SIM_FW_VERSION` in `sim_main.c` to allow runtime override to `0x00030100` |
| `btc_max_fee_sats` | `100000` | `50000` (`sim_main.c:43`, `spendingDeviceV2.ts:228`) | **Keep default `50000`** for `@nu54/device-sim` parity; add opt-in `NU54_SIM_BTC_MAX_FEE_SATS` override |
| Reset Chord Threshold | `NU54_CHORD_MS = 5000u` (`nu54_button.h`) | `3000u` (`hal_gpio_panel.c:378`, `sim_main.c:2060` default `3100`, `hardwarePanel.ts:123`) | **Keep default `3000u`** (`hal_gpio_panel.c` & `sim_main.c:2060`) for `@nu54/device-sim` parity; support `hal_panel_set_reset_chord_ms(uint32_t ms)` / `NU54_SIM_RESET_CHORD_MS` override (validated `>= NU54_BUTTON_LONG_MS`) and test both `3000u` and `5000u` (`NU54_CHORD_MS`) in `c_hal_unit.c` |

---

### 1.3 Database Migration & `field-purpose.json` Zero-Delta Contract (`P07-M02`)

1. `products/p10-platform/database/test_migrate.py:28-41` requires migration filenames to be **strictly contiguous** (`023` -> `024` -> **`025_charge_exchange_strict_views.sql`**) and forbids `BEGIN;`, `COMMIT;`, `ROLLBACK;`, or psql `\...` directives (`migrate.py` owns transactions).
2. `products/p10-platform/database/test_composition.py` enforces `field-purpose.json` coverage across every table column in all 6 products.
3. **Frozen Invariant**: `025_charge_exchange_strict_views.sql` modifies **ONLY SQL functions (`ALTER FUNCTION` / `CREATE OR REPLACE FUNCTION`) and SQL views (`CREATE OR REPLACE VIEW`)** — adding/altering **ZERO** base table columns so `products/p10-platform/database/field-purpose.json` remains 100% unchanged with ZERO cross-track merge conflicts.

---

## Section 2 — Strict 5-Track Disjoint File Ownership & 15-Job CI Compatibility Map

### 2.1 File Ownership Matrix (Zero Overlap Guaranteed)

| Track | Branch / Role | Exclusive Write Scope (Directory / File Globs) | Explicitly Forbidden Paths |
|---|---|---|---|
| **Track 1** | `P2-FW` | `products/p01-device-firmware/**`<br>`products/p01-device-simulator/**` | `packages/device-sim/**`, `products/p05-operations-backoffice/**` (especially `board_host.c`!), `scripts/**`, all other `products/**` |
| **Track 2** | `P2-P02` | `products/p02-user-app/**` | `scripts/android/**`, `scripts/ios/**`, `packages/**`, `products/p05-operations-backoffice/**` |
| **Track 3** | `P2-P04` | `products/p04-merchant-kiosk/**` | `scripts/android/**`, `scripts/ios/**`, `packages/**`, `products/p02-user-app/**` |
| **Track 4** | `P2-P07-P09-P03-DEPLOY` | `products/p07-indexer/**`<br>`products/p09-travel-ai/**`<br>`products/p03-cloud-mpc-wallet/**`<br>`deploy/**`<br>`scripts/android/maven-mirror.init.gradle` (new)<br>`scripts/simulate_user_app.py` | `products/p10-platform/**` (`field-purpose.json`, `harness/**`, `baseline/**`), `scripts/android/test_release.sh`, `scripts/simulate_user_app_mock_board.py`, all other `products/**` |
| **Track 5** | `P2-P08` | `products/p08-market-services/**` | `products/p10-platform/database/field-purpose.json`, `products/p07-indexer/**`, all other `products/**` |

> [!CAUTION]
> Zero overlapping write paths exist across Tracks 1–5. Shared packages (`packages/protocol`, `packages/device-sim`, `packages/contracts-abi`), `products/p05-operations-backoffice/**`, `products/p06-stablenet-contracts/**`, and `products/p10-platform/**` are strictly **READ-ONLY** in Phase 2.

### 2.2 Explicit Non-Code / Operations-Only Out-of-Scope Items

The following production infrastructure / governance tasks are **infra/ops milestones** outside code PR tracks and MUST NOT trigger ad-hoc stubs or fake credentials in code:
1. External AWS KMS / CloudHSM hardware key provisioning & rotation policies (code consumes clean `DigestSigner` / keyfile boundaries added in `P08-01`).
2. On-chain 24-hour Timelock + Multi-sig governance contract deployment for mainnet admin keys.
3. Physical 3-host separation (`quoterd`, `witnessd`, `relayerd`) topology & firewall provisioning (code adds rate limiting, auth tokens, TLS verification, and refusal SPKI pins so isolated services compose cleanly).

### 2.3 15-Job CI Compatibility Matrix (`.github/workflows/ci.yml`)

| CI Job Name (15 Total) | Affected Track(s) | Preservation Rule |
|---|---|---|
| `docs` | Doc Gate | Zero local home-directory paths, zero physical serials, zero real secrets, zero broken relative links (`make docs-check`) |
| `build-test` | Tracks 1, 2, 3, 4, 5 | Root `make lint` & `make test` (`test_recovery_pin_guard`, `test_spending_store`, `test_spending_led`, `test_hw_v2_boot_wipe`, P01-Sim `ctest` + `bridge_e2e`, P02/P04 `tsc` + `jest`, P07/P08/P09 Go tests, P10 release/migration unit tests) MUST stay 100% green |
| `commercial-integration-workspace` | Track 4 (`P03`) | `make -C products/p03-cloud-mpc-wallet db-test` & binary builds must compile and pass with `-allow-lab-recovery-delay` / test config |
| 5× `commercial-integration` (`settlement`, `reclaim`, `recovery`, `market`, `misc`) | Track 1 (`board_host` unchanged), Track 4 (`p07/025`, `p03`), Track 5 (`p08`) | `board_host.c` compiles untouched with `device_pilot.c`; PG15 `test_composition.py` passes with `p07/025`; Anvil + `p08` market integration uses env keys / unauthenticated lab loopback by default |
| `commercial-integration-result` | Aggregator | Depends on 5 matrix jobs above |
| `baseline` | Read-only check | `products/p10-platform` baseline regression passes cleanly (PG15 + view-only `025`) |
| 2× `android-signing` (`p02`, `p04`) | Track 2 (`P02`), Track 3 (`P04`) | `bash scripts/android/test_release.sh p02` & `p04` + `check_runtime_graph.py` + `legal-notices.gradle` pass with ZERO new Gradle dependencies, R8 enabled on `p02`, `OwnerKeys.kt` Release strictly HW-backed |
| `p01-board-build` | Track 1 (`P2-FW`) | NCS `v3.4.2` cross-build (`make -C products/p01-device-firmware fw`), `test_fw_release.py`, `test_mcuboot_tlv_bounds.py`, `test_mbedtls_peer.sh` compile cleanly without new Kconfig warnings |
| 2× `ios-simulator` (`p02`, `p04`) | Track 2 (`P02` `RenterBle.mm`) | Objective-C++ (`-fobjc-arc`) compiles cleanly with Xcode (`release.py simulator`); `iosBleWindow.test.ts` stays green |

---

## Section 3 — Track 1 (`P2-FW`): Firmware & Simulator Hardening

**Exclusive Files**:
- `products/p01-device-firmware/app/src/device_recovery_pin.h`
- `products/p01-device-firmware/app/src/device_recovery_pin.c`
- `products/p01-device-firmware/app/src/device_pilot.c`
- `products/p01-device-firmware/test/CMakeLists.txt`
- `products/p01-device-firmware/test/test_spending_store.c`
- `products/p01-device-firmware/test/test_spending_led.c`
- `products/p01-device-firmware/test/test_hw_v2_boot_wipe.c`
- `products/p01-device-firmware/test/test_spending_hd.c` (for `M-02` positive `0x85` test)
- `products/p01-device-simulator/hal/include/hal_sim.h`
- `products/p01-device-simulator/hal/hal_gpio_panel.c`
- `products/p01-device-simulator/sim_main.c`
- `products/p01-device-simulator/test/c_hal_unit.c`

### 3.1 `M-01`: Typed PIN Error Codes, Status Reply, and Management BLE Disconnect

1. **`products/p01-device-firmware/app/src/device_recovery_pin.h`**:
   - Define:
     ```c
     typedef enum {
     	NU54_PIN_ERR_NONE = 0x00,
     	NU54_PIN_ERR_WRONG = 0x01,
     	NU54_PIN_ERR_WAIT = 0x02,
     	NU54_PIN_ERR_LOCKED = 0x03,
     	NU54_PIN_ERR_WEAK = 0x04,
     	NU54_PIN_ERR_MISMATCH = 0x05,
     	NU54_PIN_ERR_TIMEOUT = 0x06,
     } nu54_pin_err_t;

     #if defined(CONFIG_NU54_SPENDING_PROFILE)
     nu54_pin_err_t device_recovery_pin_last_error(void);
     #endif
     ```
   - Keep `device_recovery_pin`, `device_recovery_pin_guarded`, `device_recovery_pin_replace` signatures and `0` / `-1` return values 100% unchanged!

2. **`products/p01-device-firmware/app/src/device_recovery_pin.c`**:
   - Add file-local `static nu54_pin_err_t last_pin_err;` (guarded/initialized to `NU54_PIN_ERR_NONE` at entry to `device_recovery_pin_guarded` and `device_recovery_pin_replace`).
   - Expose `device_recovery_pin_last_error(void)` returning `last_pin_err` under `CONFIG_NU54_SPENDING_PROFILE`.
   - Record exact failure causes without changing return semantics (`0` / `-1`):
     - In `entry(...)`: if `nu54_pin_entry_poll(&local, k_uptime_get_32()) == NU54_PIN_TIMEOUT`, set `last_pin_err = NU54_PIN_ERR_TIMEOUT` (leaving non-timeout cancels untouched as `WRONG`/default unless overwritten).
     - In `enroll(...)`: after `entry(confirmation, ...)` succeeds and `memcmp(first, confirmation, NU54_PIN_LEN) != 0`, set `last_pin_err = NU54_PIN_ERR_MISMATCH`.
     - In `device_recovery_pin_guarded(...)`:
       - `nu54_pin_locked(...)` -> `last_pin_err = NU54_PIN_ERR_LOCKED`
       - `wait_left(record.count) > 0` -> `last_pin_err = NU54_PIN_ERR_WAIT`
       - Virgin weak PIN (`nu54_pin_is_weak(...)`) -> `last_pin_err = NU54_PIN_ERR_WEAK`
       - `nu54_pin_attempt_lockable(...) != NU54_PIN_OK` -> `last_pin_err = nu54_pin_locked(record.count, can_lock) ? NU54_PIN_ERR_LOCKED : NU54_PIN_ERR_WRONG`
     - In `device_recovery_pin_replace(...)`:
       - `record.count != 0` -> `last_pin_err = nu54_pin_locked(record.count, lockable()) ? NU54_PIN_ERR_LOCKED : (wait_left(record.count) > 0 ? NU54_PIN_ERR_WAIT : NU54_PIN_ERR_WRONG)`
       - `entry(pin, ...)` ok + `nu54_pin_is_weak(...)` -> `last_pin_err = NU54_PIN_ERR_WEAK`
       - Note: `test_recovery_pin_guard.c` compiles `device_recovery_pin.c` WITHOUT `CONFIG_NU54_SPENDING_PROFILE`; ensure `last_pin_err` assignment compiles cleanly with zero unused-variable warnings under `-Wall -Wextra -Werror` regardless of `CONFIG_NU54_SPENDING_PROFILE`!

3. **`products/p01-device-firmware/app/src/device_pilot.c`** (preserve **Allman brace style** for `extract_c.py`!):
   - Define helper macro/block inside `spending_button(uint32_t prompt, bool approved)`:
     - Keep extracting `spending_button` & `device_pilot_button` compatible with `board_host.c` (`p05`)! Do **NOT** reference `device_recovery_pin_last_error()` unless `#if defined(__ZEPHYR__) || defined(NU54_TEST_PIN_ERR_REASON)`; in the fallback `#else` branch (`board_host.c` & `test_spending_led.c`), compute `err_code` cleanly from `device_recovery_pin_wait()`:
       `int32_t wait_now = device_recovery_pin_wait(); uint8_t err_code = DEVICE_PIN_IS_LOCKED(wait_now) ? 0x03u : (wait_now > 0 ? 0x02u : 0x01u);`
     - Notice: if `spend_action.op == NU54_SPEND_PIN_CHANGE_OP` and `pin != 0` (old PIN check at `:1435` failed), check `prompt == (uint32_t)atomic_get(&pending_prompt) && connection && !pay_link_waiting() && (!owner_idle.generation || session_live(k_uptime_get()))`. Only when true, compose:
       ```c
       uint8_t pin_err[3] = {NU54_SPEND_PIN_CHANGE_OP, 0x01u, err_code};
       reply.payload = pin_err;
       reply.payload_length = sizeof(pin_err);
       (void)nu54_v2_link_send(&link, &reply, send_frame, NULL);
       ```
       and return `-1`.
     - Similarly at `:1466` (`changed != 0` after `device_recovery_pin_replace`), if `connection && (!guarded || session_live(k_uptime_get()))`, send `[NU54_SPEND_PIN_CHANGE_OP, 0x01u, err_code]` before returning `-1`.
   - In `device_pilot_button(uint32_t prompt, bool approved)` at `failed:` (`device_pilot.c:3251-3263`):
     - Under `pilot_lock`:
       ```c
       failed:
       #if defined(__ZEPHYR__) || defined(NU54_TEST_PILOT_DISCONNECT_ON_FAIL)
       	struct bt_conn *failed_conn = (profile == NU54_V2_MANAGEMENT && connection) ? bt_conn_ref(connection) : NULL;
       #endif
       	reset_link();
       #if defined(CONFIG_NU54_SPENDING_PROFILE)
       	if (!done_well) status_led_event(NU54_EVENT_REFUSED);
       #endif
       #if defined(__ZEPHYR__) || defined(NU54_TEST_PILOT_DISCONNECT_ON_FAIL)
       	if (unowned_pin) device_spending_withdraw();
       	k_mutex_unlock(&pilot_lock);
       	if (failed_conn) {
       		bt_conn_disconnect(failed_conn, BT_HCI_ERR_REMOTE_USER_TERM_CONN);
       		bt_conn_unref(failed_conn);
       	}
       	return;
       #endif
       ```
     - Remember to also guard any `done:` `device_spending_withdraw()` / `k_mutex_unlock(&pilot_lock)` path carefully (no double-withdraw and no double-unlock! Cleaner: declare `struct bt_conn *failed_conn = NULL;` at top of `device_pilot_button`, set `failed_conn` inside `failed:` before `reset_link()`, and disconnect `if (failed_conn)` right **after** `k_mutex_unlock(&pilot_lock);` at the very end of `device_pilot_button()`!). That single-unlock structure avoids ANY control-flow duplication!

### 3.2 `M-02`: Positive `0x85` (`NU54_SPEND_ACCOUNT_PROOF_OP`) Host Test

- **Confirmed**: `products/p05-operations-backoffice/test/order-flow/board/board_host.c` MUST stay **100% untouched** (`scripts/simulate_user_app_mock_board.py:105` asserts `0x85 not in seen()`).
- Add positive `0x85` test coverage inside `products/p01-device-firmware/test/test_spending_hd.c` (or `test_hw_v2_boot_wipe.c`):
  - Exercise `nu54_spend_stage` / `nu54_spend_consume` or full `device_spending_hd_prove(chain, index, challenge, entry, sig)` with `NU54_SPEND_ACCOUNT_PROOF_OP` (`0x85`), verifying the 65-byte ECDSA recoverable signature against `nu54_spend_proof_digest(chain, address, challenge, sha256, digest)` and verifying malformed length/invalid chain rejection.

### 3.3 `P01-Sim` Parity & Boundary Alignment

- Keep default `SIM_FW_VERSION = 0x00020000`, `SIM_BTC_MAX_FEE_SATS = 50000`, and `hal_gpio_panel.c` default reset chord threshold `3000u` (`sim_main.c:2060` default `3100ms`) strictly aligned with `@nu54/device-sim` (`bridge_e2e.test.ts` parity).
- Add runtime configurability in `sim_main.c` + `hal_gpio_panel.c`:
  - `hal_panel_set_reset_chord_ms(uint32_t chord_ms)` (clamped `>= NU54_BUTTON_LONG_MS`, default `3000u`) and `NU54_SIM_RESET_CHORD_MS` env var (`5000` allowed cleanly for real-board chord parity testing).
  - `NU54_SIM_FW_VERSION` (hex/uint32) and `NU54_SIM_BTC_MAX_FEE_SATS` env overrides in `sim_main.c` (validating bounds `> 0`, falling back to `SIM_FW_VERSION` / `SIM_BTC_MAX_FEE_SATS`).
- Expand `products/p01-device-simulator/test/c_hal_unit.c` with explicit boundary tests for `2999ms` vs `3000ms` (default chord) AND `4999ms` vs `5000ms` (`NU54_CHORD_MS` strict chord mode).

### 3.4 Track 1 TDD Cases (Write Failing Tests First)

1. `test_spending_store.c`: `device_recovery_pin_last_error()` returns `NU54_PIN_ERR_WEAK` on `"0000"`/`"1234"`, `NU54_PIN_ERR_MISMATCH` on confirm mismatch, `NU54_PIN_ERR_WAIT` during cooldown, `NU54_PIN_ERR_WRONG` on wrong PIN, `NU54_PIN_ERR_LOCKED` after 10th wrong PIN, and `NU54_PIN_ERR_TIMEOUT` on timeout; existing `test_recovery_pin_guard.c` (`== -1`) still passes unchanged.
2. `test_hw_v2_boot_wipe.c` / `test_spending_led.c` (with `-DNU54_TEST_PILOT_DISCONNECT_ON_FAIL -DNU54_TEST_PIN_ERR_REASON`): failing `spending_button()` on `NU54_SPEND_PIN_CHANGE_OP` emits 3-byte `[0x8a, 0x01, err_code]`, and `device_pilot_button()` calls `bt_conn_disconnect(failed_conn, BT_HCI_ERR_REMOTE_USER_TERM_CONN)` once **after** `pilot_lock` unlock (`references > 0`) for `NU54_V2_MANAGEMENT` ONLY (NOT when already disconnected / prompt mismatch).
3. `test_spending_hd.c`: positive `0x85` (`NU54_SPEND_ACCOUNT_PROOF_OP`) proof digest + recoverable secp256k1 verification test.
4. `c_hal_unit.c`: chord boundary test at both `3000ms` default and `5000ms` configured threshold + env override sanity.

---

## Section 4 — Track 2 (`P2-P02`): User App Security, BLE/Keystore Hardening & Senior UX/UI Polish

**Exclusive Files**: `products/p02-user-app/**` ONLY (strict TypeScript — **zero `any`**, Zod/type guards for external data, all listeners/timers cleaned up in `finally` / cleanup hooks).

### 4.1 `H-04`: Dev-Only `SimV2DevBridge` Discovery & `OwnerKeys.kt` API 31+ `securityLevel`

1. **`src/wallet/boardLink.ts` + `src/wallet/simV2Bridge.ts` + `src/wallet/WalletHome.tsx`**:
   - Gate `SimV2DevBridge` discovery strictly inside `if (__DEV__)` (`process.env.NU54_SIM_V2_BRIDGE_URL` or global dev config helper typed without `any`), so Metro/Hermes tree-shakes all HTTP bridge URLs out of Release bundles (`test_release.sh p02` static checks!).
   - In `WalletHome.tsx` (`scan()`), when `__DEV__` and `NU54_SIM_V2_BRIDGE_URL` is configured, merge simulated BLE advertisement entries from `discoverSimV2Devices(...)` alongside native BLE results without altering Release `scan()` behavior. Keep existing `test/boardLifeV3.test.tsx` passing 100%.

2. **`android/app/build.gradle` + `android/app/src/main/java/com/nu54renter/ble/OwnerKeys.kt`**:
   - In `android/app/build.gradle`, define typed `buildConfigField "boolean", "ALLOW_SOFTWARE_OWNER_KEY_FOR_EMULATOR", ...`:
     - **Release buildType**: hardcode `false` (`buildConfigField "boolean", "ALLOW_SOFTWARE_OWNER_KEY_FOR_EMULATOR", "false"`), ignoring any Gradle project property so Release APKs NEVER accept software keys!
     - **Debug buildType**: set to `(project.findProperty("nu54AllowEmulatorKey")?.toString()?.toBoolean() == true)` (default `false`), requiring explicit `-Pnu54AllowEmulatorKey=true` at build time.
   - In `OwnerKeys.kt:60-70`:
     - Replace deprecated `info.isInsideSecureHardware` on Android API 31+ (`Build.VERSION.SDK_INT >= Build.VERSION_CODES.S`) with:
       ```kotlin
       val hwBacked = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
           info.securityLevel == KeyProperties.SECURITY_LEVEL_TRUSTED_ENVIRONMENT ||
               info.securityLevel == KeyProperties.SECURITY_LEVEL_STRONGBOX
       } else {
           @Suppress("DEPRECATION")
           info.isInsideSecureHardware
       }
       val emulatorAllowed = BuildConfig.DEBUG && BuildConfig.ALLOW_SOFTWARE_OWNER_KEY_FOR_EMULATOR
       if (!hwBacked && !emulatorAllowed) {
           // delete unusable key & reject hardware attestation error
       }
       ```

### 4.2 `M-01`: Mobile PIN Change Status Decoding (`src/wallet/ownerSession.ts`, `src/wallet/boardReturn.ts`)

1. **`src/wallet/ownerSession.ts:774-800` (`changePin`)**:
   - Inspect `reply: Uint8Array`:
     - `reply.length === 1 && reply[0] === pinChangeOperation` -> success (unchanged).
     - `reply.length === 3 && reply[0] === pinChangeOperation && reply[1] === 0x01`:
       Map `reply[2]`:
       - `1` -> throw `new Error('PIN_WRONG')`
       - `2` -> throw `new Error('ORDER_PIN_WAIT')`
       - `3` -> throw `new Error('PIN_LOCKED')`
       - `4` -> throw `new Error('PIN_WEAK')`
       - `5` -> throw `new Error('PIN_MISMATCH')`
       - `6` -> throw `new Error('PIN_TIMEOUT')`
       - any other value -> throw `new Error('BOARD_REPLY')`
     - Any other length (including 2-byte `[0x8a, 0]` / `[0x8a, 1]`!) -> throw `new Error('BOARD_REPLY')` (**preserves `pinLock.test.tsx:77` & `mockBoardVerification.test.tsx:466`!**).
   - Keep `.catch(error => this.pinNotChanged(error, generation))` around `this.spendingAction(...)` so legacy firmware disconnects without a 3-byte reply still resolve `ORDER_PIN_WAIT` / `PIN_LOCKED` / `PIN_NOT_CHANGED` safely without breaking older boards! (Crucial: do NOT catch typed errors thrown *after* `spendingAction` resolves with the 3-byte status frame — inspect `reply` *after* `.catch(...)` resolves!).
2. **`src/wallet/boardReturn.ts:254-275`**:
   - Add `PIN_WRONG`, `PIN_WEAK`, `PIN_MISMATCH`, `PIN_TIMEOUT` keys to `boardFailure()` with messages starting with `'보드가 PIN을 바꾸지 않았습니다. ...'` (per Section 1.1 Table).

### 4.3 `M-03`: Android & iOS BLE / Storage Hardening (`RenterBleModule.kt`, `RenterBle.mm`)

1. **Android `RenterBleModule.kt`**:
   - **Pairing variant validation (`ACTION_PAIRING_REQUEST`)**: Check `val variant = intent.getIntExtra(BluetoothDevice.EXTRA_PAIRING_VARIANT, BluetoothDevice.ERROR)` equals `BluetoothDevice.PAIRING_VARIANT_PIN` before calling `device.setPin(...)`. If any unexpected variant arrives (e.g., consent/passkey spoofing), cancel/abort cleanly (`abortBroadcast()` only if ordered broadcast, log structured warning, clear bonding state, reject pending bond promise with `PAIRING_VARIANT_REJECTED`) instead of calling `setPin` blindly.
   - **Fix dead `emitOnBondLost` bug (`RenterBleModule.kt:58-78`)**: Remove the premature `val target = bonding?.first ?: return` early exit *before* handling `BOND_NONE` (`previousState == BOND_BONDED`), so an already-bonded device transitioning `BOND_BONDED -> BOND_NONE` outside an active `pair()` call ALWAYS invokes `emitOnBondLost(device.address)`.
   - **Encrypted `nu54-renter` legacy storage**: Encrypt SharedPreferences / JSON wallet blobs under a dedicated non-hardware-attestation-locked AES-256-GCM key in AndroidKeyStore (`KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT`, `BLOCK_MODE_GCM`, `ENCRYPTION_PADDING_NONE`, alias `"nu54-renter-storage-aes256"` with explicit AAD `"nu54-renter:v1:${key}"` and 12-byte random IV prefixed `[version=0x01][12B IV][ciphertext+16B tag]`). On read, if value lacks `v1:` encrypted envelope and parses as legacy JSON, decrypt fallback -> re-encrypt & atomically migrate in place! Never leave plaintext fallback once migrated.
   - **Structured warning on `removeBond` reflection failure**: Log `Log.w(TAG, "removeBond reflection unavailable or failed for ${redactedAddress}", err)` (redacted MAC tail) + surface structured warning flag rather than silent `catch (_: Throwable) {}`, and clean up local bond cache cleanly.

2. **iOS `ios/NU54Renter/RenterBle.mm`** (preserve `test/iosBleWindow.test.ts` invariants!):
   - **Live advertisement updates (`H-06` `4e3500↔4e3501`)**: Pass `@{CBCentralManagerScanOptionAllowDuplicatesKey: @YES}` in `scanForPeripheralsWithServices:nil options:...` AND implement a native throttle cache (`NSMutableDictionary<NSString *, NSDictionary *>`) recording `{@"ts": @(nowMs), @"maker": makerData}`: emit immediately when `maker` payload changed OR `>= 250ms` elapsed since last emission for that peripheral UUID. Note: inspect `test/iosBleWindow.test.ts` to verify its regex/source assertions remain 100% satisfied!
   - **Serial write queue (`NSMutableArray`)**: Enqueue `{characteristic, payload, resolve, reject}` writes per peripheral/session (`BOOL writeInFlight`), dispatching next item strictly on `didWriteValueForCharacteristic:` (or failure/disconnect clearing & rejecting all queued items), matching Android's serialized GATT write pipeline.
   - **RPA rescan fallback in `connectOwner`**: If cached `CBPeripheral` for `targetIdentifier` fails `retrievePeripheralsWithIdentifiers` or times out/fails due to stale RPA rotation, run a bounded short filtered scan (matching service UUID / device hint) within the connect timeout window before failing cleanly.

### 4.4 `M-04`: P02 Android Release ProGuard / R8 (`build.gradle`, `proguard-rules.pro`)

- In `products/p02-user-app/android/app/build.gradle`: set `def enableProguardInReleaseBuilds = true`.
- In `products/p02-user-app/android/app/proguard-rules.pro`: add targeted `-keep` rules ONLY (zero new Maven/Gradle dependencies!):
  - `-keep class com.nu54renter.** { *; }`
  - `-keep class com.nu54.** { *; }`
  - `-keepattributes *Annotation*,Signature,InnerClasses,EnclosingMethod`
  - `-keep @com.facebook.proguard.annotations.DoNotStrip class * { *; }`
  - `-keepclassmembers class * { @com.facebook.proguard.annotations.DoNotStrip <fields>; @com.facebook.proguard.annotations.DoNotStrip <methods>; @com.facebook.react.bridge.ReactMethod <methods>; }`
  - `-keep class * implements com.facebook.react.bridge.NativeModule { *; }`
  - `-keep class * implements com.facebook.react.turbomodule.core.interfaces.TurboModule { *; }`
  - Keep camera / QR scanner classes used by P02 (verify exact package names via `bash scripts/android/test_release.sh p02` & APK dex verification without adding any external library!).

### 4.5 `M-05`: Senior UX/UI Polish (4 Mobile UX Bugs)

1. **`src/travel/TravelHome.tsx` (Viewport scroll + top/sticky error banner)**:
   - Attach `scrollRef = useRef<ScrollView>(null)` to `TravelHome`'s root `ScrollView` and track `onLayout` Y-offsets (`sectionY.current = { map, results, booking, ... }`) with helper `scrollToSection(key)` invoked cleanly when region/pin selection opens detail/results or concierge returns actionable updates (using `requestAnimationFrame` with cleanup / mounted ref guard).
   - Move / mirror the active error banner (`accessibilityRole="alert"`, `accessibilityLiveRegion="assertive"`) at a persistent top/sticky header inside `TravelHome` AND call `scrollRef.current?.scrollTo({y: 0, animated: true})` on error transitions so errors NEVER hide off-screen below the fold.
2. **`src/wallet/WalletHome.tsx:1878-1880` (Stale SW2 rejection hint after registration)**:
   - Keep `<Text style={styles.body} testID="board-id-suffix">` rendered whenever `isOwner && profile && !stored?.verified` (required by `boardHeldEnrollmentUi.test.tsx:147-149`!), and conditionally render the rejection tail ONLY while active unconfirmed registration is in flight (`!boardRegistered && status?.state !== 'active'`):
     ```tsx
     {isOwner && profile && !stored?.verified && <Text style={styles.body} testID="board-id-suffix">
       {t('보드 ID 끝자리')} {boardIdSuffix(profile.device)}. {t('보드 라벨의 끝 6자리와 같은지 확인하세요.')}
       {!boardRegistered && status?.state !== 'active' ? ` ${t('다르면 보드에서 SW2를 눌러 거절하세요.')}` : ''}
     </Text>}
     ```
     Update `src/wallet/walletEnglish.ts` translation keys cleanly so both full and split strings translate identically.
3. **`src/wallet/WalletHome.tsx:2093-2101` & `src/wallet/BoardLife.tsx:368` (Hide stale `"보드 연결하기"` once enrolled)**:
   - In `WalletHome.tsx:2093`: change `{!stored.verified && ...}` to `{!stored.verified && status?.state !== 'active' && !boardRegistered && ...}` (matching `:2117`!). Note: `homeTabs.test.tsx:110` tests `mockStored = ''` (`!status && !boardRegistered`) -> passes untouched.
   - In `BoardLife.tsx:368`: gate `{step === '보드 연결과 PIN' && !props.hasEnrollment && <KitButton label="보드 연결하기" ... />}` (`props.hasEnrollment` already hides it once enrolled, revealing `:369`'s `'서명 시험 하기'` panel directly!). Note: `OrderPayment.tsx:55` & `orderPaymentUi.test.tsx:458` are untouched.
4. **`src/App.tsx:661` (Missing `'accounts'` in `settingsScreens`)**:
   - Add `'accounts'` to `const settingsScreens = [...]` in `App.tsx:661` so navigating to multi-chain board accounts preserves Settings bottom-tab highlight & back stack consistency.

### 4.6 `M-06`: `TaxFreeCheckoutCard` Privacy & CSPRNG Salt (`src/merchant/TaxFreeCheckoutCard.tsx`)

1. **Strict `TextInput` Privacy Controls (no `any` casts!)**:
   - Add state `const [revealPassport, setRevealPassport] = useState(false);` and a toggle chip/button (`accessibilityRole="button"`, `ko ? (revealPassport ? '숨기기' : '보기') : (revealPassport ? 'Hide' : 'Show')`).
   - On `TextInput`:
     - `secureTextEntry={!revealPassport}`
     - `importantForAutofill="no"`
     - `autoComplete="off"`
     - `textContentType="none"`
     - For Android API 34+ `accessibilityDataSensitive`: inspect installed RN `TextInputProps` typings during implementation; if present in `.d.ts` set `accessibilityDataSensitive="yes"` directly cleanly, otherwise expose `setAccessibilityDataSensitive` via native Android `RenterBleModule`/view helper or document platform property without ever casting `as any`!
2. **Per-Checkout CSPRNG Salt (no hardcoded default `'nu54-taxfree-v3'`)**:
   - Change `derivePassportDigest(passportRef: string, salt?: string): string | undefined`:
     - Explicit non-empty `salt` parameter remains supported for deterministic unit checks and caller-provided session salts!
     - Inside `TaxFreeCheckoutCard`: accept optional `passportSalt?: string` on `TaxFreeCheckoutCardProps`, defaulting via `useState<string>(() => props.passportSalt ?? generateCsprngSaltHex())` where `generateCsprngSaltHex()` reads 16 random bytes from `globalThis.crypto.getRandomValues(new Uint8Array(16))` (`bytesToHex(..., false)`). Never embed `'nu54-taxfree-v3'` anywhere in production runtime paths!
     - Update `test/taxFreeCheckout.test.tsx` (lines 537, 574, etc.) to pass deterministic `passportSalt` when checking known digest equality AND add a new test verifying two independent `<TaxFreeCheckoutCard />` instances with the same passport produce distinct salted SHA-256 digests.

---

## Section 5 — Track 3 (`P2-P04`): Merchant Kiosk Hardening

**Exclusive Files**: `products/p04-merchant-kiosk/**` ONLY (`packages/protocol/**` untouched!).

### 5.1 `P04-05`: Optional Signed Entrance QR Helper & Verifier
- Add `src/kiosk/entranceQr.ts` (and `test/entranceQr.test.ts`):
  - Wrap `@nu54/protocol` `makeEntranceQr(branch)` (`nu54://shop/<branch>`):
    - `signEntranceQr(branch, secretOrSigner, expiresAtSec)` returns `nu54://shop/<encodeURIComponent(branch)>?sig=<base64url/hex>&exp=<unix>`.
    - `verifyEntranceQr(uri, secretOrVerifier, nowSec)` validates scheme `nu54://shop/`, parses `branch`, `sig`, `exp`, enforces `nowSec <= exp`, and verifies constant-time HMAC-SHA256 / Ed25519 signature. Returns structured Result `{ ok: true; branch: string; signed: boolean } | { ok: false; reason: ... }` (NO throw on malformed QR input!).
    - Unsigned legacy `nu54://shop/<branch>` remains accepted ONLY when caller sets `{ allowUnsigned: true }` (default fail-closed when verifier key is configured), preserving full backward compatibility with `makeEntranceQr` and `MerchantScreen.tsx`.

### 5.2 `P04-06`: HTTPS Enforcement (`src/App.tsx`, `src/chain/rpc.ts`, `src/kiosk/receipt.ts`)
- Add `src/kiosk/urlSecurity.ts`:
  - `validateEndpointUrl(rawUrl: string, fieldName: string): { ok: true; url: string } | { ok: false; reason: 'INVALID_URL' | 'INSECURE_HTTP' }`:
    - Require `https:` scheme in all builds.
    - Allow `http:` ONLY when `__DEV__ === true` AND `url.hostname` is strictly loopback (`127.0.0.1`, `localhost`, `::1`, `[::1]`). Reject remote cleartext `http://` even in `__DEV__`!
- Enforce in:
  - `src/App.tsx:100` (validating merchant config `rpc`, `indexerUrl`, `anchorUrl` cleanly with UI error state instead of connecting over cleartext)
  - `src/chain/rpc.ts:52` (reject/return typed error if `rpc` fails `validateEndpointUrl`)
  - `src/kiosk/receipt.ts:39` (`fetchReceipt(indexerUrl, ...)`: return `{ status: 'unavailable', reason: 'INSECURE_URL' }` instead of calling `fetch` on cleartext non-dev/non-loopback URLs).
- Update `products/p04-merchant-kiosk/test/receipt.test.ts` (and `pay.test.ts`, `instantTaxRefund.test.tsx` if passing `http://` URLs) to use `https://indexer.example/` and add explicit unit tests confirming `http://remote.example` throws/returns unavailable in Release mode while `http://127.0.0.1:8080` is permitted only when `__DEV__ = true`.

### 5.3 `P04-07`: `NusBleModule.kt` Single-Settlement Promise & GATT Concurrency Lock
- In `products/p04-merchant-kiosk/android/app/src/main/java/com/nu54kiosk/ble/NusBleModule.kt`:
  - Wrap active scan / connect / write Promises in a thread-safe `AtomicBoolean settled = new AtomicBoolean(false)` helper (`SinglePromise`) that cancels `main.removeCallbacks(timeoutRunnable)` inside `resolve`/`reject` BEFORE settling the RN `Promise`, preventing `onScanFailed` + timeout `postDelayed` double-rejection crashes (`ObjectAlreadyConsumedException` / RN `PromiseImpl` crash).
  - Guard `connecting`, `writing`, `activeGatt`, `pendingWriteQueue`, and `pendingWritePromise` under a dedicated lock object (`@GuardedBy("bleLock")`), synchronizing Binder `BluetoothGattCallback` events (`onConnectionStateChange`, `onServicesDiscovered`, `onCharacteristicWrite`) with React Native JS thread methods (`@ReactMethod`). Always close/disconnect stale `BluetoothGatt` safely outside callbacks or post to handler cleanly without leaks.

---

## Section 6 — Track 4 (`P2-P07-P09-P03-DEPLOY`): Backend, Indexer, Travel AI, MPC, Deploy & E2E Infra

**Exclusive Files**: `products/p07-indexer/**`, `products/p09-travel-ai/**`, `products/p03-cloud-mpc-wallet/**`, `deploy/**`, `scripts/android/maven-mirror.init.gradle` (new), `scripts/simulate_user_app.py`.

### 6.1 `P07-M01`: Public API Rate Limiting & Startup CORS Hardening (`products/p07-indexer/internal/chainview/public.go`, `public_charge.go`)
- Add clean per-IP token-bucket middleware (`sync.Mutex` + bounded LRU/map cleanup of expired IP buckets so memory stays bounded under flood) protecting `PublicStore.PublicHandler()` and `ExchangeHandlerWithCORS` (e.g., configurable `P07_PUBLIC_RATE_LIMIT_RPS` / `P07_PUBLIC_RATE_LIMIT_BURST`, safe generous default like 30 req/s, burst 60, returning HTTP `429 Too Many Requests` + `Retry-After`).
- Parse `P07_CORS_ORIGIN` ONCE into immutable handler config (`NewPublicCORSConfig(...)`) at server construction rather than calling `os.Getenv` per request:
  - Support comma-separated allowlisted origins (`https://...`), emit exact matching `Access-Control-Allow-Origin: <origin>` AND always set `Vary: Origin`.
  - Reject `*` wildcard at startup / disable wildcard ACAO unless `P07_CORS_ALLOW_WILDCARD_DEV=1` is explicitly set (and log structured warning when active).

### 6.2 `P07-M02`: View/Function-Only Migration `025_charge_exchange_strict_views.sql` (`products/p07-indexer/migrations/`)
- Create **contiguous** `products/p07-indexer/migrations/025_charge_exchange_strict_views.sql` (NO `BEGIN;`, NO `COMMIT;`, NO `ROLLBACK;`, NO `\...`, ZERO base table column changes -> `field-purpose.json` untouched!).
- Remove `pg_temp` from `search_path`:
  - `ALTER FUNCTION chainview.upsert_chain_watermark(...) SET search_path = pg_catalog;`
  - `ALTER FUNCTION chainview.bootstrap_exchange_stream(...) SET search_path = pg_catalog;` (ensure internal references use `chainview.*` qualified names in `025` if `CREATE OR REPLACE FUNCTION` is needed).
- Tighten dual-chain finality views (`chainview.active_exchange_summary` & `chainview.active_exchange_redeem_summary`):
  - Require secondary chain watermark confirmation when secondary block height is present (`d.block_height_8283 IS NULL OR (w8283.finalized_height IS NOT NULL AND w8283.finalized_height >= d.block_height_8283)` AND for redeem views `r.block_height_11155111 IS NULL OR (w11155111.finalized_height IS NOT NULL AND w11155111.finalized_height >= r.block_height_11155111)` — and when a stream requires dual-chain watermark presence, fail closed if no watermark exists for recorded secondary event!).
  - Verify `products/p07-indexer/internal/chainview/charge_exchange_test.go` (`TestPostgresChargeExchangeIngestAndPublicAPI` & `TestPostgresChargeExchangeContestResolution` — update test fixture watermark setup ONLY if needed inside Track 4, and add explicit unit/PG test verifying unconfirmed secondary height does NOT mark finalized!).

### 6.3 `P09-M01`: Expanded `ScrubPII` & Sanitized `DispatchError` (`products/p09-travel-ai/internal/records/concierge.go`, `concierge_test.go`)
- Ensure `ScrubPII` runs **strictly BEFORE** any outbound HTTP call to OpenAI / Ollama / P05 and BEFORE error propagation:
  1. **Phone numbers (unhyphenated + intl + KR)**: `\b(?:\+?82[-.\s]?0?(?:1[016789]|2|70|[3-6]\d)|(?:\+?1[-.\s]?)?\(?[2-9]\d{2}\)?|\+\d{1,3})[-.\s]?\d{3,4}[-.\s]?\d{4}\b` (plus `02\d{7,8}`, `070\d{7,8}` without separators!) -> `[REDACTED_PHONE]`. Verify non-phone integers (e.g., prices `"15000"`, timestamps) are NOT false-positived!
  2. **Passports (case-insensitive & next-gen KR)**: `(?i)\b(?:[msrgod]\d{8}|[ms]\d{3}[a-z]\d{4}|[a-z]{2}\d{6,7}|[a-z]\d{7}[a-z])\b` (excluding known hex/order prefixes or validating word boundaries so `0x...` hex isn't mislabeled!) -> `[REDACTED_PASSPORT]`.
  3. **Korean RRN**: `\b\d{6}[-/.]?[1-4]\d{6}\b` -> `[REDACTED_RRN]`.
  4. **Unprefixed 64-hex secrets/digests**: `\b[0-9a-fA-F]{64}\b` -> `[REDACTED_SECRET]` (explicitly does NOT match hyphenated 36-char UUIDs `8-4-4-4-12`!).
  5. **Coordinates (comma, space, or `lat`/`lng` label-separated)**: `(?i)(?:(?:lat(?:itude)?|lng|lon(?:gitude)?)\s*[:=]\s*[-+]?\d{1,2}\.\d{3,8}[\s,;]+(?:lat(?:itude)?|lng|lon(?:gitude)?)\s*[:=]\s*[-+]?\d{1,3}\.\d{3,8}|[-+]?(?:[1-8]?\d\.\d{4,8})[\s,]+[-+]?(?:1[0-7]\d|[1-9]?\d)\.\d{4,8})` -> `[REDACTED_COORDS]`.
- **Sanitize `DispatchError` (`concierge.go:1868, 1894`)**: Log internal target host/port/dial error only in structured server log (`slog`), and return opaque public error string to HTTP client (`"concierge dispatch unavailable"` / `"payment confirmation service unavailable"`) with ZERO internal URL/IP/port exposure!

### 6.4 `P03-02` & `P03-03`: MPC Wallet Rate Limiter, SPKI Pinning & Production Recovery Delay (`products/p03-cloud-mpc-wallet/`)
- **`P03-02` Rate Limiter + Refusal Gateway SPKI Pinning**:
  - Wrap `wallet.API.Handler()` (`internal/wallet/http.go`) with bounded per-IP token-bucket middleware (`429 Too Many Requests`).
  - Add `RefusalAllowedSPKIs []string` config (Base64 SHA-256 SPKI pins) in `cmd/mpc-coordinator/main.go` + `internal/wallet/recovery_review.go` (or transport TLS `VerifyPeerCertificate` hook) verifying presented refusal-gateway leaf/intermediate SPKI against allowlist whenever configured (`VerifyConnection` fail-closed on mismatch). Keep empty/flag-free lab test suites compatible while adding positive + mismatch unit tests!
- **`P03-03` Production Recovery Delay Minimum**:
  - Raise default non-lab `RecoveryDelaySeconds` minimum in `cmd/mpc-coordinator/main.go:82` from `60` to **`3600`** (1 hour).
  - Add explicit boolean flag `-allow-lab-recovery-delay` / `AllowLabRecoveryDelay` permitting `60..600` ONLY when explicitly enabled for lab/CI integration tests (`test/run_postgres.py`, `internal/ceremony/browser_lab_test.go` — inspect callers of `mpc-coordinator` in `products/p03-cloud-mpc-wallet/**` and pass `-allow-lab-recovery-delay` ONLY in explicit lab harnesses!).

### 6.5 `P10-L01`, Maven Mirror & Parallel E2E Sharding
- **`deploy/demo/Caddyfile.example:119-122`**: Replace `tls_insecure_skip_verify` with:
  ```caddyfile
  transport http {
      tls
      tls_trusted_ca_certs /etc/nu54/certs/ca.pem
  }
  ```
- **`deploy/supabase/00-preflight-and-lockdown.sql`**: Append fail-closed lockdown at schema boundary:
  ```sql
  REVOKE ALL ON ALL TABLES IN SCHEMA public FROM anon, authenticated;
  ALTER DEFAULT PRIVILEGES FOR ROLE postgres IN SCHEMA public REVOKE ALL ON TABLES FROM anon, authenticated;
  ```
- **`scripts/android/maven-mirror.init.gradle` (New)**: Opt-in Gradle init script (`gradle -I .../maven-mirror.init.gradle`) routing Central lookups through Google Asia mirror `https://maven-central-asia.storage-download.googleapis.com/maven2` without modifying `test_release.sh` or `fetch_dependencies.init.gradle`.
- **`scripts/simulate_user_app.py`**: Add optional argparse CLI flags `--host-port` (default `8790`), `--bundler-port` (default `8785`), and `--control-port` (default `8791`) replacing module globals when passed, preserving 100% backward compatibility with zero-arg runs while enabling multi-AVD parallel E2E sharding.

---

## Section 7 — Track 5 (`P2-P08`): Market Services Hardening

**Exclusive Files**: `products/p08-market-services/**` ONLY.

### 7.1 `P08-01`: Keyfile Signer Boundary & Key Zeroization
- Add `internal/market/signer.go`:
  - Define clean `DigestSigner` interface (`Address() common.Address`, `SignHash(digest []byte) ([]byte, error)`).
  - Support `0600`-permission-verified keyfile paths via `P08_ADMIN_KEY_FILE`, `P08_QUOTE_KEY_FILE`, and `P08_KEEPER_KEY_FILE` (reject group/world-readable/executable file modes, validate key parses cleanly, explicitly zeroize raw hex/secret byte buffers immediately in `defer` after `crypto.HexToECDSA` / `ecdsa.PrivateKey` conversion — and add `Close()` zeroization helper for private key big-int `D` words where feasible!).
  - Preserve existing `P08_ADMIN_KEY`, `P08_QUOTE_KEY`, `P08_KEEPER_KEY` env loading when keyfile env vars are unset so `test/anvil.sh` and CI pass unmodified.

### 7.2 `P08-02`: Keeper Finality Decoupling, Pagination & Gas Price Ceiling (`internal/market/keeper.go`)
1. **Finality decoupling**: Refactor `Step()` so rechecking pending/historical `keeper_attempt` rows isolates failures/pending finality per `position` (never letting one stalled/reorged historical position prevent inspecting and liquidating/funding other independent positions!). Only block a *second* tx for the *same* `position` if it still has an in-flight `prepared`/`submitted`/`unknown`/`reorged` attempt.
2. **Position pagination beyond 32**: Replace hardcoded `min(count-1, 32)` ceiling in `keeper.go:168` with paginated cursor/batch scanning across all active position IDs (`1..count-1` in bounded chunks of 32 per step or stateful cursor stored per step, wrapping cleanly so >32 positions are guaranteed full coverage!).
3. **Max gas price cap**: Add `MaxGasPrice *big.Int` configured via `P08_KEEPER_MAX_GAS_PRICE_GWEI` (default **`100`** gwei, aligned with `authorizeRelay`!). Reject/defer keeper submission if suggested gas price / baseFee+tip exceeds `MaxGasPrice` before inserting/broadcasting attempt.

### 7.3 `P08-03`: `marketd serve` Rate Limiting & Optional Bearer Auth (`internal/market/http.go`, `cmd/marketd/main.go`)
- Wrap `POST /v1/quotes` and `POST /v1/transactions` in a per-IP token-bucket rate limiter returning `429 Too Many Requests` + `Retry-After`.
- Support optional `P08_SERVE_AUTH_TOKEN` (validated via `subtle.ConstantTimeCompare` against `Authorization: Bearer <token>` on mutating/serve routes when non-empty). Preserve unauthenticated loopback default when `P08_SERVE_AUTH_TOKEN` is unset (emitting startup warning only when binding non-loopback address without auth token, or explicit `P08_SERVE_ALLOW_UNAUTHENTICATED_LOOPBACK`), keeping `test/anvil.sh` 100% green!

---

## Section 8 — Independent Verification Plan (Separate Verifier Subagents)

Separate verifier subagents execute each gate **independently** against the merged/track commits without trusting implementer summaries.

| Verifier Role | Target Scope | Exact Verification Commands & Pass Oracles |
|---|---|---|
| **Ver-FW** | `P01-FW` & `P01-Sim` & `P05 board_host` | 1. C host tests: `make -C products/p01-device-firmware test` (confirm `test_spending_store`, `test_recovery_pin_guard`, `test_spending_led`, `test_hw_v2_boot_wipe`, `test_spending_hd`, `test_pilot_session` all exit 0 with `-Wall -Wextra -Werror`).<br>2. P05 cross-compat: build `products/p05-operations-backoffice/test/order-flow/board` (`cmake` + `ctest`) confirming `board_host.c` compiles untouched.<br>3. Zephyr NCS `v3.4.2` cross-build (if NCS toolchain installed): `make -C products/p01-device-firmware fw`, `python3 products/p01-device-firmware/scripts/test_fw_release.py`, `sh products/p01-device-firmware/test/test_mbedtls_peer.sh`.<br>4. Simulator parity: `make -C products/p01-device-simulator test` (C-HAL `ctest` + TS `bridge_e2e.test.ts`), PLUS `NU54_SIM_RESET_CHORD_MS=5000` C-HAL / sim smoke. |
| **Ver-Mobile** | `P02` (`P2-P02`) | 1. Strict TypeScript & Jest: `make -C products/p02-user-app lint` (`tsc --noEmit` with zero `any`) && `make -C products/p02-user-app test` (confirming `pinLock.test.tsx`, `mockBoardVerification.test.tsx`, `boardLifeV3.test.tsx`, `boardHeldEnrollmentUi.test.tsx`, `homeTabs.test.tsx`, `TravelHome.test.tsx`, `taxFreeCheckout.test.tsx`, `iosBleWindow.test.ts`, and new `M-01`/`M-05`/`M-06`/`H-04` TDD suites ALL pass 100%).<br>2. Android Release R8/ProGuard & Graph: `bash scripts/android/test_release.sh p02` && `python3 scripts/android/check_runtime_graph.py` && verify `ALLOW_SOFTWARE_OWNER_KEY_FOR_EMULATOR == false` in Release `BuildConfig`.<br>3. iOS Simulator (macOS): `python3 scripts/ios/test_release.py` && `python3 scripts/ios/release.py simulator custom <tmp-dir> --product p02`.<br>4. Mock-Board & App E2E (if Android emulator running): `python3 scripts/simulate_user_app_mock_board.py` confirming `pin_change_wrong` succeeds in **<5s** with `"보드가 PIN을 바꾸지 않았습니다"`. |
| **Ver-Kiosk** | `P04` (`P2-P04`) | 1. Strict TS & Jest: `make -C products/p04-merchant-kiosk lint` && `make -C products/p04-merchant-kiosk test` (verifying `receipt.test.ts`, `pay.test.ts`, signed entrance QR tests, and HTTPS release / loopback dev URL policy tests).<br>2. Android Release Kotlin (`NusBleModule.kt`): `bash scripts/android/test_release.sh p04`.<br>3. iOS Simulator (macOS): `python3 scripts/ios/release.py simulator custom <tmp-dir> --product p04`. |
| **Ver-Backend-DB** | `P07`, `P09`, `P03`, `deploy/`, `scripts/` | 1. P07 Go + PG15: `make -C products/p07-indexer lint` && `go test -race ./...` inside `products/p07-indexer` (including new rate-limit, CORS `Vary: Origin`, and PG15 `025` watermark view tests).<br>2. P09 Go + Live/Mock OpenAI: `make -C products/p09-travel-ai lint` && `go test -race ./...` inside `products/p09-travel-ai` (confirming `ScrubPII` handles KR/intl unhyphenated phones, next-gen/lowercase passports, RRNs, 64-hex secrets while preserving UUIDs, coordinates, and sanitized `DispatchError` responses; optional live check with `OPENAI_API_KEY` from env only).<br>3. P03 Go + PG15: `make -C products/p03-cloud-mpc-wallet lint` && `go test -race ./...` && `make -C products/p03-cloud-mpc-wallet db-test` (and verify default `RecoveryDelaySeconds < 3600` rejects without `-allow-lab-recovery-delay` + SPKI pin mismatch test).<br>4. 6-Product PG15 Schema & Policy Composition: `python3 products/p10-platform/database/test_migrate.py` && PG15 `python3 products/p10-platform/database/test_composition.py` (confirming `p07/025` applies cleanly and `field-purpose.json` passes 100%).<br>5. Supabase RLS dry-run: load `deploy/supabase/00-preflight-and-lockdown.sql` on PG15 and assert `anon`/`authenticated` have zero privileges on `public` tables (existing & newly created via `DEFAULT PRIVILEGES`).<br>6. Parallel E2E flags check: `python3 scripts/simulate_user_app.py --help` shows `--host-port`, `--bundler-port`, `--control-port`. |
| **Ver-Market** | `P08` (`P2-P08`) | 1. Foundry + Go lint & unit tests: `make -C products/p08-market-services lint` && `make -C products/p08-market-services test` (`go test -race ./...`).<br>2. Anvil Full Integration: `make -C products/p08-market-services market-integration` (`bash products/p08-market-services/test/anvil.sh`), plus new tests for `0600` keyfile check/rejection, keeper >32 position pagination, stalled finality non-blocking behavior, `P08_KEEPER_MAX_GAS_PRICE_GWEI` cap, rate limit `429`, and `P08_SERVE_AUTH_TOKEN` bearer auth. |
| **Ver-Conformance-Docs** | Full System & Docs | 1. `make conformance` (`products/p10-platform/harness/run_conformance.py`: **14/14** vectors & **ABI 7/7** parity).<br>2. `make -C products/p10-platform release-test`.<br>3. `make docs-check` (link integrity, design registers, journey checks).<br>4. Hygiene scan across diff: zero absolute home paths, zero device serials, zero real secrets (`git grep` for home-path prefixes, API token prefixes, and PEM key headers). |
