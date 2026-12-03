# Phase 0 Critical Hotfix Architecture & Independent Verification Plan

> **Branch:** `fix/phase0-critical-hotfixes` (branched from `main` `07758c5`)  
> **Status:** FROZEN ARCHITECTURE & VERIFICATION SPEC (Pre-Implementation Gate)  
> **Scope:** 6 Phase 0 Code Hotfixes (`HW-01`, `HW-02 / M-02`, `HW-03`, `C-02`, `P05-02`, `H-02`)  
> **Companion Specs:** [SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md](./SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md), [DESIGN-V3.1-GAP-CLOSURE-AND-VERIFICATION.md](./DESIGN-V3.1-GAP-CLOSURE-AND-VERIFICATION.md), [SIMULATOR-AND-DEMO-ARCHITECTURE.md](./SIMULATOR-AND-DEMO-ARCHITECTURE.md), [TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md](./TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md)

---

## Executive Decision Matrix

Every decision below was verified directly against callers, host/device tests, [`.github/workflows/ci.yml`](../../.github/workflows/ci.yml), `packages/protocol`, `products/p10-platform/harness`, and `products/p01-device-simulator` to guarantee **zero breaking side effects across all 15 GitHub CI jobs**.

| ID | Component | Verified Root Cause | Frozen Decision | Side-Effect / CISO Invariant | Track |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **`HW-01`** | `products/p01-device-firmware` | `main.c:141` runs `device_pilot_hw_v2_boot_check()` before `pay_link_init()` -> `psa_crypto_init()` + `device_vault_load()`, leaving `device_vault.enabled == false` (skipping `nu54_vault_release()` and diverging `hw_uid`), and `0x8d` subOp=4 reply paths never close TLS/BLE or reboot. | Load `psa_crypto_init()` + `device_vault_load()` inside `device_pilot_hw_v2_boot_check()`; make `hw_v2_wipe_remove_seed()` fail closed when `!v || !v->enabled || nu54_vault_release(v)`; schedule non-blocking 4000 ms `hw_v2_reboot_work` + `reset_link()` AFTER 128B ATT frame send. | Keeps `spending_erase_and_reboot()` intact for `test_spending_led.c`; keeps `#if defined(CONFIG_NU54_HW_V2)` isolation; halts BLE fail-closed if `0x5575` wipe fails. | **H1** |
| **`HW-02` / `M-02`** | `products/p01-device-firmware` (`board_host.c` unchanged) | `device_install_account_statement()` (`device_install.c:951-957`) signs `0x85` (203B) with Ed25519 `0x54b3` under `CONFIG_NU54_HW_V2`, whereas P02 (`seedAccounts.ts:115-175`) and Enrollment (`0x86`) only pin P-256 `INSTALL_ID` (`0x54b0` `boardSPKI`). | **Option B (Frozen):** Remove `CONFIG_NU54_HW_V2` Ed25519 override on `0x85` in `device_install.c:951-957` so both `0x79` and `0x85` sign `sha256(statement)` with P-256 `0x54b0`. Leave `0x8d` on Ed25519 `0x54b3`. Leave `board_host.c:269-274` untouched (`M-02`). | No unpinned pubkey channel needed in P02; `seedAccounts.test.ts`, `p01-device-simulator` `bridge_e2e.test.ts`, and `scripts/simulate_user_app_mock_board.py:105` remain 100% green. | **H1** |
| **`HW-03`** | `products/p01-device-firmware/scripts/fw.py` | `fw.py` never collects or injects `CONFIG_NU54_HW_V2_RETURN_VAULT_HEX` or `CONFIG_NU54_HW_V2_OPERATOR_PUB_HEX` into release builds or `release-manifest.json`. | Add optional `--return-vault-hex`, `--operator-pub-hex`, `--require-hw-v2-pins` CLI flags + env vars; validate non-zero/non-placeholder hex pairs; inject into existing `enrollment-pin.conf`; verify `.config` readback when pins given; record in `release-manifest.json`. | Existing `ci.yml` (`p01-board-build`) and `test_fw_*.py` pass unchanged when pins are omitted (`enrollment-pin.conf` filename list preserved). | **H1** |
| **`C-02`** | `products/p02-user-app` | `BoardLife.tsx:1329` passes raw `balance?.units ?? 0n` (already scaled by token decimals, e.g. `10^18` for 18-dec KRWC) as `remainingWonHundredths`, then `TripEndReturnScreen.tsx:198` multiplies by `wonUnitScale` (`10^16`) again (`10^32x` bug). | Convert `balance.units / wonUnitScale` inside `TripReturnLifePage` (`BoardLife.tsx:1299-1335`) with `isWon` store-token check; keep `TripEndReturnScreen` prop contract (`0.01 won` + `wonUnitScale`) and guard `wonUnitScale >= 1n` + positive quote amount. | Preserves existing unit tests passing `remainingWonHundredths` directly (`chargeAndTripReturn.test.tsx`); works identically for 2-dec and 18-dec KRWC. | **H2** |
| **`P05-02`** | `products/p05-operations-backoffice` | `RentalReturnConsole.tsx:54` + `rentalReturnLogic.ts:136` default `residualWonAmount` to `"0"`, and `rental_redeem.go:859` skips `o.Balances.ResidualWon()` whenever `req.ResidualWonAmount != ""`, bypassing Step 3 reverse swap. | Go: always query `o.Balances.ResidualWon()` when `o.Balances != nil`; treat non-empty `req.ResidualWonAmount` strictly as expected-balance assertion returning `409 RESIDUAL_BALANCE_MISMATCH` on mismatch. Web: default `""` (omit field so server reads on-chain balance); allow 0x87 fieldset even when omitted; update `devmode_test.go:452-454`. | Never allows client `"0"` to skip on-chain sweep; preserves unit tests with `o.Balances == nil`; fixes `TestDevServerRedeemWipeAntiReplay` expectation cleanly. | **H3** |
| **`H-02`** | `products/p05-operations-backoffice` | `quoter.go:80-81` (`DefaultDeploymentConfig()`) still hardcodes placeholder `0x0000...8283` (`ReturnVaultAddr`) and `0x0000...11155` (`WonRedeemAddr`). | Replace `DefaultDeploymentConfig()` addresses with canonical `redeem-8283-v2.json` addresses (`0x105d94e2690E5d672Fbff63C2fc11117527885Ba` and `0x8270890C8F2B84785F42a41cCdD695aaC3fb1053`); reject zero/placeholder addresses in production `loadExchangeEngine()` (`ops_v3.go`). | Zero existing unit tests assert the old placeholder addresses; `NewDevServer` simulation stays isolated from production startup guard. | **H3** |

---

## Global Architectural & CI Invariants (Verified Against Repository)

1. **`extract_c.py` C Extraction Rules (`products/p01-device-firmware/test/extract_c.py:11-18`)**:
   - Host C tests (`test_pilot_session.c`, `test_spending_led.c`, `test_owner_journal.c`, `spending_operator_host.c`) extract functions from `app/src/device_pilot.c` and `app/src/device_install.c` WITHOUT defining `CONFIG_NU54_HW_V2`.
   - `extract_c.py` matches `^(?:static )?(?:const )?\w+ \*?{name}\([^;{]*\)\n\{\n.*?^\}\n` — every extracted function MUST keep its return type + signature before `\n\{\n`, its opening brace `{` on column 0 of the next line, and its closing `}` on column 0.
   - `spending_erase_and_reboot()`, `spending_button()`, `device_pilot_init()`, `device_pilot_button()`, `reset_link()`, and `poll_tls()` MUST remain compatible with non-`CONFIG_NU54_HW_V2` builds (`test/CMakeLists.txt:339`). All new HW V2 code MUST be enclosed in `#if defined(CONFIG_NU54_HW_V2)`.
2. **Release Overlay Filename Contract (`products/p01-device-firmware/scripts/test_fw_release.py:64-66`)**:
   - `TestFwRelease` asserts exact `.conf` basenames `["release.conf", "pilot-tls.conf", "spending.conf", "approtect.conf", "enrollment-pin.conf", "counted-update.conf"]`.
   - `.github/workflows/ci.yml:501-509` runs `fw.py build --release --spending ...` with ONLY `NU54_INSTALL_AUTHORITY_HEX` set.
   - Therefore, HW V2 Kconfig pins MUST be appended into `enrollment-pin.conf` and MUST remain optional unless `--require-hw-v2-pins` is passed.
3. **Protocol & ABI Parity (`packages/protocol`, `products/p10-platform`)**:
   - No wire opcode numbers, frame lengths, or ABI manifests are modified by Phase 0 hotfixes; `p10-platform` conformance (`14/14`) and ABI parity (`7/7`) remain untouched.
4. **Documentation Link Hygiene (`scripts/check_markdown_links.py`, `Makefile` `docs-check`)**:
   - Zero relative links to files outside the `fix/phase0-critical-hotfixes` tree; zero absolute workstation paths; zero credentials.

---

## 1. `HW-01`: Boot-Order Brick on Power Loss Mid-`0x8d`-Wipe & Post-Wipe Reboot (`products/p01-device-firmware`)

### 1.1 Verified Root Cause & Call Flow

```mermaid
flowchart TD
  Boot["main.c:141 device_pilot_hw_v2_boot_check() (BEFORE pay_link_init)"]
  PSA["1. NEW: psa_crypto_init() + device_vault_load()"]
  Mode["2. hw_v2_load_mode_state(&hw_v2_mode) -> device_pilot_device_id() succeeds"]
  Journal{"0x5575 journal pending?"}
  Wipe["3. nu54_hw_v2_boot_check() -> execute_wipe_steps()"]
  Seed["hw_v2_wipe_remove_seed(): fail closed if !v || !v->enabled || nu54_vault_release(v)"]
  Fail["Return -1 -> main.c:143 LED REFUSED, infinite halt, BLE disabled"]
  PayLink["4. pay_link_init() -> device_setup_load() (idempotent reload) -> device_pilot_init() -> device_spending_init()"]

  Boot --> PSA --> Mode --> Journal
  Journal -- "Absent" --> PayLink
  Journal -- "Pending & valid" --> Wipe
  Wipe --> Seed
  Seed -- "Failure / vault still active" --> Fail
  Seed -- "Cleared + 0x5574=FACTORY + 0x5575 removed" --> PayLink
```

Three coupled bugs exist in `products/p01-device-firmware/app/src/device_pilot.c`:

1. **Uninitialized PSA & Vault during pre-BLE boot check (`main.c:141`, `device_pilot.c:812-824`, `device_pilot.c:739-748`)**:
   - `main.c:141` invokes `device_pilot_hw_v2_boot_check()` BEFORE `pay_link_init()` (`main.c:148`).
   - `psa_crypto_init()` and `device_vault_load()` are only called later inside `pay_link_init()` -> `device_setup_load()` (`pay_link.c:487`, `device_setup.c:600-610`).
   - Consequently, during boot check:
     - `hw_v2_load_mode_state()` (`device_pilot.c:694-699`) calls `device_pilot_device_id()`, which returns `-1` (`!vault->enabled`), causing `hw_uid` to fall back to `device_install_ed25519_public()`, diverging from `device_pilot_init()` (`device_pilot.c:3318-3321`).
     - `hw_v2_wipe_remove_seed()` (`device_pilot.c:745-746`) checks `if (v && v->enabled && nu54_vault_release(v)) rc = -1;` — when `v->enabled == false`, `nu54_vault_release(v)` is **silently skipped**.
     - `execute_wipe_steps()` (`core/src/nu54_hw_v2.c:751-759`) removes `0x5575` (`NU54_WIPE_JOURNAL_UID`) and saves `FACTORY` to `0x5574`, while PSA ITS `0x5420` still retains the prior owner!
     - Immediately afterward, `device_spending_init()` (`device_spending.c:182-196`) sees `owner_absent(vault) == false` and missing seed/address, returning `-1` and **permanently bricking the DK** (`pay_link_init()` exits in `main.c:149-151` without BLE).
2. **Idempotency when `pay_link_init()` runs immediately after**:
   - `device_vault_load()` (`device_vault.c:40-44`) only accesses PSA ITS (`0x5420..0x5423`) and `device_key_slot_open()` via `nu54_vault_open(&device_vault, &storage)`, without `settings_subsys_init()` or BLE.
   - `device_order_erase()` (`device_order.c`) only uses `psa_its_*` (`0x5550`, `0x5561`), and `device_spending_*` / `device_recovery_pin_*` / `device_install_forget()` only use PSA Crypto + PSA ITS.
   - Calling `psa_crypto_init()` and `device_vault_load()` in `device_pilot_hw_v2_boot_check()` is 100% idempotent when `device_setup_load()` calls `psa_crypto_init()` and `device_vault_load()` again right afterward (loading the updated `NU54_VAULT_REVOKED | NU54_VAULT_RELEASED` vault).
3. **Missing post-wipe TLS/session teardown, BLE notification flush, and reboot on `0x8d` subOp=4 (`device_pilot.c:1064-1087`, `:1160-1178`)**:
   - Both `hw_v2_handle_mode_lifecycle()` (`0x8d` subOp=4 operator-signed, executing inside `poll_tls()` on the **system workqueue** with `pilot_lock` held) and `hw_v2_button()` (`0x8d` subOp=4 owner SW1+PIN, executing inside `device_pilot_button()` on the main/button loop with `pilot_lock` held) return immediately after `nu54_v2_link_send()` + `status_led_reset_done()` WITHOUT invalidating RAM flags (`initialized`, `ready`), closing the active TLS session, or rebooting.
   - Calling `spending_erase_and_reboot()` (`device_pilot.c:1330-1348`) directly from `hw_v2_handle_mode_lifecycle()` would deadlock `status_led_reset_done()` (blocking the system workqueue for `k_msleep(4000)`) and leave `poll_tls()`'s `for (reads = 0; reads < 8; ++reads)` loop calling `mbedtls_ssl_read()` after `reset_link()`, whereas rebooting synchronously before returning from `poll_tls()` / `bt_gatt_notify()` risks dropping the 128B encrypted attestation frame before BLE TX completes.

### 1.2 Exact Changes (`products/p01-device-firmware`)

**Target file:** `products/p01-device-firmware/app/src/device_pilot.c` (and host tests in `products/p01-device-firmware/test/`)

1. **Pre-BLE PSA + Vault Initialization & Consistent `hw_uid` in `device_pilot_hw_v2_boot_check()` (`app/src/device_pilot.c:694-700, 812-824`)**:
   - Inside `#if defined(CONFIG_NU54_HW_V2)`, update `device_pilot_hw_v2_boot_check(void)`:
     ```c
     int device_pilot_hw_v2_boot_check(void)
     {
     	if (psa_crypto_init() != PSA_SUCCESS || device_vault_load() != 0) {
     		status_led_event(NU54_EVENT_REFUSED);
     		return -1;
     	}
     	if (hw_v2_load_mode_state(&hw_v2_mode) != 0) {
     		status_led_event(NU54_EVENT_REFUSED);
     		return -1;
     	}
     	int rc = nu54_hw_v2_boot_check(&hw_v2_mode, &hw_v2_wipe_ops);
     	if (rc < 0) {
     		status_led_event(NU54_EVENT_REFUSED);
     		return -1;
     	}
     	return rc;
     }
     ```
   - In `hw_v2_load_mode_state()` (`app/src/device_pilot.c:690-701`), keep `device_pilot_device_id(id_hash)` primary (which now ALWAYS succeeds because `device_vault_load()` has initialized `device_vault.enabled = true`, matching `device_pilot_init()` lines `3318-3321` identically!). Keep the `device_install_ed25519_public()` fallback only if `device_pilot_device_id()` fails on an uninitialized test stub, or fail closed if `hw_v2_is_zero(st->hw_uid, sizeof(st->hw_uid))` in firmware? Note: keep existing fallback only for safety if unit-tested without vault key, since on real hardware `device_vault_load()` always initializes the identity slot and makes `device_pilot_device_id()` deterministic and identical across `hw_v2_load_mode_state` and `device_pilot_init`.
2. **Fail-Closed Vault Release in `hw_v2_wipe_remove_seed()` (`app/src/device_pilot.c:739-748`)**:
   - Replace line 746:
     ```c
     nu54_vault *v = device_vault_owner();
     if (!v || !v->enabled || nu54_vault_release(v)) rc = -1;
     ```
   - Verify empty/already-released vault case: `nu54_vault_release(v)` (`core/src/nu54_vault.c:117`) explicitly returns `0` when `!v->record.generation || (v->record.flags & NU54_VAULT_RELEASED)` and only fails if `!v->enabled`, `NU54_VAULT_PERSONAL`, generation overflow, or flash write I/O fails.
   - Note: `hw_v2_wipe_remove_seed()` must still attempt `device_spending_remove_seed_and_accounts()`, `device_order_erase()`, `device_install_forget()`, and vault release cleanly so partial failure never short-circuits secret deletion while `rc = -1` guarantees `execute_wipe_steps()` aborts before removing `0x5575`, causing `main.c:141-146` to halt fail-closed with BLE disabled.
3. **Non-Blocking 4000 ms Post-Wipe BLE Drain + Delayed Cold Reboot (`app/src/device_pilot.c:29-33, 1068-1087, 1160-1178, 2806-2874, 3115-3118, 3352`)**:
   - Inside `#if defined(CONFIG_NU54_HW_V2)`:
     ```c
     static bool hw_v2_rebooting;

     static void hw_v2_reboot_fn(struct k_work *ignored)
     {
     	(void)ignored;
     	sys_reboot(SYS_REBOOT_COLD);
     }

     static K_WORK_DELAYABLE_DEFINE(hw_v2_reboot_work, hw_v2_reboot_fn);

     static void hw_v2_schedule_factory_reboot(bool attested)
     {
     	initialized = false;
     	ready = false;
     	enrollment_window = 0;
     	recovery_window = 0;
     	hw_v2_rebooting = true;
     	atomic_set(&pending_prompt, 0);
     	board_io_set_prompt(0);
     	status_led_clear();
     	if (attested) {
     		status_led_reset_done();
     	} else {
     		status_led_event(NU54_EVENT_REFUSED);
     	}
     	k_work_reschedule(&hw_v2_reboot_work, K_MSEC(4000));
     }
     ```
   - **Operator-signed `0x8d` subOp=4 (`hw_v2_handle_mode_lifecycle()` lines `1077-1087`, running on system workqueue inside `poll_tls`)**:
     - `nu54_hw_v2_zeroize(...)` + `nu54_hw_v2_mode_attest_encode(...)`.
     - `int sent = nu54_v2_link_send(&link, request, send_frame, NULL);` (pushes encrypted 128B TLS record via `bt_gatt_notify`).
     - `hw_v2_schedule_factory_reboot(sent == 0);` (schedules 4000 ms reboot + LED `P_RESET_DONE`, sets `hw_v2_rebooting = true`, disables `initialized`/`ready` — does NOT block system workqueue!).
     - Return `sent == 0 ? 0 : -1`.
     - In `poll_tls()`:
       - Immediately after `if (!connection) goto done;` (`device_pilot.c:2806`): `#if defined(CONFIG_NU54_HW_V2)` -> `if (hw_v2_rebooting) goto failed;`
       - Immediately after `if (stream(bytes, (size_t)result))` (`device_pilot.c:2863`): `#if defined(CONFIG_NU54_HW_V2)` -> `if (hw_v2_rebooting) goto failed;`
       - Jumping to `failed:` breaks out of `for (reads ...)` BEFORE `mbedtls_ssl_read(&tls, ...)` can run on a freed context, runs `reset_link()` cleanly (`refused` remains `NULL`, so `bt_conn_disconnect` is NOT sent aggressively while the queued ATT notification drains over BLE PHY!), unlocks `pilot_lock`, and lets the phone receive the 128B attestation frame during the 4s `P_RESET_DONE` window before `hw_v2_reboot_work` cold-reboots!
   - **Owner SW1+PIN `0x8d` subOp=4 (`hw_v2_button()` lines `1168-1177` & `device_pilot_button()` lines `3115-3118`)**:
     - Send 128B attestation via `int sent = nu54_v2_link_send(&link, &reply, send_frame, NULL);`.
     - Call `reset_link();` (clears session, keeps BLE PHY up for TX drain, matching `spending_button()` lines `1486-1487`).
     - Call `hw_v2_schedule_factory_reboot(sent == 0);` (sets `pending_prompt=0`, `board_io_set_prompt(0)`, `status_led_clear()`, `status_led_reset_done()`, schedules 4000 ms `hw_v2_reboot_work`).
     - Return `sent == 0 ? 0 : -1`.
     - In `device_pilot_button()` (`device_pilot.c:3115-3118`):
       ```c
       #if defined(CONFIG_NU54_HW_V2)
       	if (hw_v2_pending.pending) {
       		if (hw_v2_button(prompt, approved)) goto failed;
       		if (hw_v2_rebooting) goto done;
       		goto answered;
       	}
       #endif
       ```
       Wait-free `goto done;` avoids overwriting `status_led_reset_done()` with `answered:`'s `status_led_waiting(false)` while STILL cleanly calling `k_mutex_unlock(&pilot_lock);` at `done:`.
   - **Reject new BLE writes post-wipe (`receive_bytes()`, `device_pilot.c:3352`)**:
     - Guard `#if defined(CONFIG_NU54_HW_V2)` -> `if (hw_v2_rebooting) goto done;`.
   - **Preserve `spending_erase_and_reboot()` (`device_pilot.c:1330-1348`) completely unchanged** so `test_spending_led.c` (`test/CMakeLists.txt:339`) compiles and passes with zero delta.

### 1.3 Side-Effect & Conformance Verification for `HW-01`
- Host tests (`test_mode_lifecycle.c`, `test_spending_led.c`, `test_pilot_session.c`, `test_spending_store.c`): `test_spending_led` and `test_pilot_session` do NOT define `CONFIG_NU54_HW_V2`; `extract_c.py` extracts unchanged definitions cleanly.
- Ensure braces in `hw_v2_schedule_factory_reboot` and `hw_v2_reboot_fn` follow `extract_c.py` multiline regex (`)` followed by `\n{\n` and closing `}` at column 0).

### 1.4 Concrete TDD Tests for `HW-01`
1. **New host C test (`test/test_hw_v2_boot_wipe.c`, linked via `test/CMakeLists.txt` with `CONFIG_NU54_SPENDING_PROFILE=1 CONFIG_NU54_SPENDING_HD=1 CONFIG_NU54_HW_V2=1`)** extracting `hw_v2_load_mode_state`, `hw_v2_wipe_remove_seed`, `device_pilot_hw_v2_boot_check`, `hw_v2_schedule_factory_reboot` via `extract_c.py` against fake `psa_crypto_init` / `device_vault_load` / `nu54_vault_release` / `device_spending_init`:
   - **Case 1 (Power loss mid-wipe with active owner vault):** Pending `0x5575` journal + active vault (`generation=2`, `NU54_VAULT_RELEASED` clear) -> `device_pilot_hw_v2_boot_check()` initializes PSA + vault FIRST (`psa_crypto_init_calls == 1`, `vault_load_calls == 1`), releases vault (`vault->record.flags & NU54_VAULT_RELEASED`, `generation == 3`), removes `0x5575`, returns `1`, and subsequent idempotent `device_vault_load()` + `device_spending_init()` succeeds (`owner_absent(vault) == true`, returns `0`).
   - **Case 2 (`hw_uid` boot-order consistency):** Fresh board (`0x5574` absent) calls `device_pilot_hw_v2_boot_check()` -> `hw_v2_mode.hw_uid` equals first 16 bytes of `sha256(vault.record.identity)` (NOT Ed25519 pubkey fallback).
   - **Case 3 (Fail-closed when vault release fails or vault unavailable):** Mock `nu54_vault_release` returning `-1` (or `!v->enabled`) with pending `0x5575` -> `device_pilot_hw_v2_boot_check()` returns `< 0` (`status_led_event(NU54_EVENT_REFUSED)` invoked), keeping `0x5575` intact so `main.c` halts fail-closed with BLE disabled.
   - **Case 4 (Already-factory/released vault tolerance):** Pending `0x5575` with unowned (`generation == 0`) or already-released (`NU54_VAULT_RELEASED`) vault -> `hw_v2_wipe_remove_seed()` succeeds cleanly (`0`).
   - **Case 5 (Post-wipe session/reboot scheduling):** Calling `0x8d` subOp=4 sets `hw_v2_rebooting == true`, `ready == false`, `initialized == false`, arms 4000 ms delayable work AFTER sending 128B attestation via `send_frame`, does NOT call `sys_reboot` inline before timer expires, and invokes `sys_reboot(SYS_REBOOT_COLD)` when `hw_v2_reboot_work` fires.

---

## 2. `HW-02` & `M-02`: Reconcile `0x85` Signature Algorithm (`device_install.c` vs `seedAccounts.ts`) & `board_host.c` Gap

### 2.1 Tradeoff Analysis: Option A vs Option B

| Dimension | Option A: Change P02 `seedAccounts.ts` + P02 Tests to Accept Ed25519 `0x54b3` | Option B **(FROZEN)**: Revert `device_install.c:951-957` to P-256 `0x54b0` for `0x85` |
| :--- | :--- | :--- |
| **Cryptographic Chain of Trust on Real `nRF54L15 DK`** | **BROKEN WITHOUT PROTOCOL EXTENSION:** On real `nRF54L15 DK`, `Enrollment` (`0x86` / `N54Q` grant / TLS 1.3 peer pinning) ONLY pins `boardSPKI` = SHA-256 of P-256 `0x54b0` SPKI (`enroll_board.py:190-197`, `ownerWire.ts:25-31`). P02 has NO authenticated channel carrying the raw `0x54b3` Ed25519 pubkey (`SpendingBoardRecord` in `profile.ts` only stores `boardPublicKey` SPKI + `device` = `boardSPKI`). | **100% CRYPTOGRAPHICALLY SOUND TODAY:** `0x85` returns a 64-byte raw `(r \|\| s)` P-256 signature from `INSTALL_ID` (`0x54b0`) over `sha256(statement)`, verified directly in `seedAccounts.ts:115-175` against the enrolled `boardSPKI`-pinned P-256 `boardPublicKey`. Matches [spending-wallet-wire.md:232](../../docs/content/commercial/architecture/spending-wallet-wire.md#L227-L236). |
| **Firmware & Protocol Parity (`0x79` vs `0x85` vs `0x8d`)** | Splits `0x79` (P-256) and `0x85` (Ed25519) even though P02 uses the exact same `boardPublicKey` (`0x54b0`) for both. | Unifies `0x79` and `0x85` on P-256 `0x54b0`; preserves `0x8d` (and `0x8c` / mode attestations verified by P05 `DeviceKeys` / Ed25519 device identity) on non-exportable Ed25519 `0x54b3`. |
| **CI / Test / Ownership Blast Radius** | Forces edits across Track H2 (`seedAccounts.ts`, `ownerSession.ts`, `profile.ts`, `test/seedAccounts.test.ts`, `test/mockBoardVerification.test.tsx`), `p01-device-simulator`, and `enroll_board.py`. | **1-file surgical fix in Track H1 (`products/p01-device-firmware/app/src/device_install.c:951-957`) + unit test.** Zero changes in P02, P05, P10, or `p01-device-simulator`. |

### 2.2 Exact Changes for `HW-02` (`products/p01-device-firmware/app/src/device_install.c:947-963`)

Remove lines `951-957` (`#if defined(CONFIG_NU54_HW_V2) ... if (length == NU54_SPEND_STATEMENT_SIZE) return device_install_ed25519_sign(...); #endif`):

```c
#if defined(CONFIG_NU54_SPENDING_PROFILE)
int device_install_account_statement(const uint8_t *statement, size_t length, uint8_t signature[64])
{
	uint8_t digest[32];
	if (!device_install_policy()) return -1;
	/* The first account (0x79) or any account of the seed (0x85); their domains differ. */
	return (length == NU54_ACCOUNT_STATEMENT_SIZE || length == NU54_SPEND_STATEMENT_SIZE) &&
	       !hash(statement, length, digest) ?
	       sign_installation_review(digest, signature) : -1;
}
#endif
```

- Notice `device_install_ed25519_sign` / `device_install_ed25519_verify` / `device_install_ed25519_public` (`device_install.c`) MUST remain completely untouched because `device_pilot.c` `0x8d` mode lifecycle (`hw_v2_sign_ed25519`) uses them.

### 2.3 Disposition of Simulator Parity (`products/p01-device-simulator`) & `M-02` (`board_host.c`)

1. **`products/p01-device-simulator` & `@nu54/device-sim`**: Leave **100% untouched** (zero file overlap for Track H1). `sim_main.c` and `SpendingDeviceV2` in `@nu54/device-sim` model Ed25519 simulator identity (`hal_psa_crypto.c`) and are verified by `test/bridge_e2e.test.ts` (self-contained C-vs-TS parity test that does not go through P02's `OwnerSession.proveSeedAccount` `boardSPKI` check). Do NOT alter `sim_main.c` or `bridge_e2e.test.ts`.
2. **`M-02` (`products/p05-operations-backoffice/test/order-flow/board/board_host.c:265-280`)**: **DO NOT CHANGE `board_host.c`.**
   - `scripts/simulate_user_app_mock_board.py:95-129` (`proof_unanswered()` and `add_account()`) **explicitly asserts** that `board_host.c` leaves `0x85` unanswered (`assert 0x85 not in [entry["asked"] for entry in seen()], "the board answered 0x85"` and expects `"보드의 답을 받지 못했습니다"`).
   - Adding a `0x85` reply to `board_host.c` would immediately break `scripts/simulate_user_app_mock_board.py` and the `commercial-integration` CI job. Leave `board_host.c` completely untouched.

### 2.4 Concrete TDD Tests for `HW-02`
- **Host C extraction test (`test/test_spending_v2_return.c` or `test/test_hw_v2_boot_wipe.c`)**: Extract `device_install_account_statement` from `app/src/device_install.c` with `CONFIG_NU54_SPENDING_PROFILE=1` and `CONFIG_NU54_HW_V2=1`:
  - **Positive (`0x85` & `0x79`)**: Pass a 203-byte (`NU54_SPEND_STATEMENT_SIZE`) statement AND a legacy `NU54_ACCOUNT_STATEMENT_SIZE` statement -> both invoke `hash(statement, length, digest)` + `sign_installation_review(digest, signature)` (P-256 `INSTALL_ID` `0x54b0`), NOT `device_install_ed25519_sign` (assert Ed25519 sign spy call count == `0`!), and P-256 ECDSA verify over `sha256(statement)` passes (`mbedtls`/`OpenSSL` `P-256`).
  - **Negative**: Invalid statement length (e.g., `202` or `204` bytes) or missing `device_install_policy()` returns `-1` cleanly without signing.

---

## 3. `HW-03`: Firmware Commissioning Pins in `fw.py` (`products/p01-device-firmware`)

### 3.1 Verified Constraints (`Kconfig`, `device_pilot.c`, `fw.py`, `.github/workflows/ci.yml`)

- [app/Kconfig:116-130](../../products/p01-device-firmware/app/Kconfig#L116-L130) defines:
  - `CONFIG_NU54_HW_V2_RETURN_VAULT_HEX` (`string`, 40 hex chars)
  - `CONFIG_NU54_HW_V2_OPERATOR_PUB_HEX` (`string`, 64 hex chars)
- `device_pilot.c:635-650` checks exact string length (`sizeof(hex) - 1 == 40u` / `64u`, i.e., **lowercase/hex WITHOUT `0x` prefix**), `hex2bin`, and `!hw_v2_is_zero(...)`.
- `.github/workflows/ci.yml:507-508`, `test_fw_release.py:64-66`, `test_fw_standby.py:29-32`, `test_fw_secure_key.py`, and `test_fw_shipping.py` invoke `fw.py build --release --spending ...` WITHOUT HW V2 pins and assert exact `.conf` filenames (`"enrollment-pin.conf"`).

### 3.2 Exact Changes (`products/p01-device-firmware/scripts/fw.py`)

1. **CLI Arguments & Environment Resolution (`fw.py:703-723` `main()`, `fw.py:280-311` `build()`)**:
   - Support optional `--return-vault-hex=<hex>` / `--return-vault-hex <hex>` (env fallback: `NU54_HW_V2_RETURN_VAULT_HEX`), `--operator-pub-hex=<hex>` / `--operator-pub-hex <hex>` (env fallback: `NU54_HW_V2_OPERATOR_PUB_HEX`), and `--require-hw-v2-pins`.
   - CLI flag overrides env var if provided; reject duplicate flags cleanly via `sys.exit(...)`.
2. **Strict Validation Helper `validate_hw_v2_pins(return_vault_raw, operator_pub_raw, *, spending, official, rental, require_pins)`**:
   - Normalize each value if non-empty (`val.strip()`, strip optional `0x`/`0X` prefix, lowercase).
   - If neither is provided and `require_pins == False`: return `(None, None)` — **preserves 100% of existing CI & unit tests untouched**.
   - If `require_pins == True` and either is missing/empty: `sys.exit("HW V2 commissioning pins required (--return-vault-hex / --operator-pub-hex)")`.
   - Reject partial pin provisioning: if `bool(return_vault_raw) != bool(operator_pub_raw)`: `sys.exit("Provide both --return-vault-hex and --operator-pub-hex together")`.
   - Profile guard: reject if `not spending or official or rental`: `sys.exit("HW V2 pins require --release --spending without --official or --rental")`.
   - Return vault validation: must match `^[0-9a-f]{40}$` and MUST NOT be `"0" * 40` or placeholder `"0000000000000000000000000000000000008283"`.
   - Operator pubkey validation: must match `^[0-9a-f]{64}$` and MUST NOT be `"0" * 64`.
3. **CMake/Kconfig Injection into `enrollment-pin.conf` (`fw.py:362-368`)**:
   - Write into the existing temporary `pin_conf = Path(tmp) / "enrollment-pin.conf"` file (so `-Dapp_EXTRA_CONF_FILE` keeps the exact basename `"enrollment-pin.conf"` asserted by `test_fw_release.py` and `test_fw_standby.py`!):
     ```python
     pin_lines: list[str] = []
     if enrollment_pin:
         ...
         pin_lines.append(f'CONFIG_NU54_INSTALL_AUTHORITY_HEX="{enrollment_pin.lower()}"')
     if hw_v2_vault_hex and hw_v2_op_pub_hex:
         pin_lines.append(f'CONFIG_NU54_HW_V2_RETURN_VAULT_HEX="{hw_v2_vault_hex}"')
         pin_lines.append(f'CONFIG_NU54_HW_V2_OPERATOR_PUB_HEX="{hw_v2_op_pub_hex}"')
     if pin_lines:
         pin_conf = Path(tmp) / "enrollment-pin.conf"
         pin_conf.write_text("\n".join(pin_lines) + "\n")
         app_conf.append(pin_conf)
     ```
4. **Generated `.config` Readback (`hw_v2_evidence(hw_v2_vault_hex, hw_v2_op_pub_hex)`)**:
   - When `rc == 0` and `(hw_v2_vault_hex and hw_v2_op_pub_hex)` (mirroring `standby_evidence()` at `fw.py:412-422`), read `(BUILD_DIR / "app/zephyr/.config")` and assert lines `CONFIG_NU54_HW_V2=y`, `CONFIG_NU54_HW_V2_RETURN_VAULT_HEX="{hw_v2_vault_hex}"`, and `CONFIG_NU54_HW_V2_OPERATOR_PUB_HEX="{hw_v2_op_pub_hex}"` are all present; `sys.exit(...)` otherwise.
   - Skip readback when pins were not requested so `TestFwRelease` mocks without `app/zephyr/.config` continue passing untouched.
5. **Manifest Provenance (`fw.py:252-274` `release_manifest(...)`)**:
   - Record three provenance keys in `release-manifest.json` (`None` when unpinned):
     - `"hwV2ReturnVaultHex": hw_v2_vault_hex` (40 lowercase hex chars or `None`)
     - `"hwV2OperatorPubHex": hw_v2_op_pub_hex` (64 lowercase hex chars or `None`)
     - `"hwV2OperatorPubSha256": hashlib.sha256(bytes.fromhex(hw_v2_op_pub_hex)).hexdigest() if hw_v2_op_pub_hex else None`
   - Never log or persist any operator **private** key anywhere in `fw.py` or `release-manifest.json` (only the public Ed25519 key & public contract address).

### 3.3 Concrete TDD Tests for `HW-03` (`products/p01-device-firmware/scripts/test_fw_release.py`)
1. **CLI + Env Injection**: Pass `--release --spending --approtect --security-counter=1 --return-vault-hex 0x105d94e2690E5d672Fbff63C2fc11117527885Ba --operator-pub-hex <64-hex>` -> `enrollment-pin.conf` contains lowercase 40/64-hex lines without `0x`, `app_conf` basenames equal existing `["release.conf", "pilot-tls.conf", "spending.conf", "approtect.conf", "enrollment-pin.conf", "counted-update.conf"]`, and `release-manifest.json` records `hwV2ReturnVaultHex`, `hwV2OperatorPubHex`, and `hwV2OperatorPubSha256`.
2. **Negative Validation**: Reject partial pair (only vault or only op-pub), `--require-hw-v2-pins` without values, all-zero `0x0000...`, placeholder `0x0000...8283`, wrong lengths (38/42/62/66 hex), non-hex chars, and `--official` / `--rental` / non-`--spending` combinations with `SystemExit` before invoking toolchain.
3. **`.config` Readback Guard**: Assert `hw_v2_evidence()` rejects missing/mismatched `CONFIG_NU54_HW_V2*` entries in `app/zephyr/.config`.
4. **CI Backward Compatibility**: Verify `fw.main(["build", "--release", "--spending", "--standby"])` with only `NU54_INSTALL_AUTHORITY_HEX` produces identical config & manifest (`hwV2* == None`).

---

## 4. `C-02`: 18-Decimal KRWC Reverse-Swap `10^16x` Double-Scaling Bug (`products/p02-user-app`)

### 4.1 Verified Root Cause & Exact Arithmetic

In [`BoardLife.tsx:212-215`](../../products/p02-user-app/src/wallet/BoardLife.tsx#L212-L215), `useBalance(props)` returns `balance.units` in **raw ERC-20 base units** (already scaled by `10^decimals`, rounded down to a multiple of `boardUnit(store.token)`):
- For a 2-decimal token (`TestKRW3009`, `decimals = 2`, `boardDecimals = undefined`): `14,000.00 KRWC` -> `balance.units = 1_400_000n`, `wonUnitScale = 10n ** (2 - 2) = 1n`.
- For an 18-decimal token (`WKRC` / `tKRWC`, `decimals = 18`, `boardDecimals = 2`): `14,000.00 KRWC` -> `balance.units = 1_400_000n * 10n ** 16n = 14_000_000_000_000_000_000_000n`, `wonUnitScale = 10n ** (18 - 2) = 10n ** 16n`.

Previously:
1. `TripReturnLifePage` ([`BoardLife.tsx:1301, 1329`](../../products/p02-user-app/src/wallet/BoardLife.tsx#L1299-L1335)) passed `remainingWonHundredths={balance?.units ?? 0n}` WITHOUT dividing by `wonUnitScale`!
2. `TripEndReturnScreen` ([`TripEndReturnScreen.tsx:179`](../../products/p02-user-app/src/wallet/TripEndReturnScreen.tsx#L179)) quoted `wonAmount: remainingWonHundredths.toString()` (`14_000_000_000_000_000_000_000`, `10^16x` too large for the `0.01 won` backend API), AND line `198` multiplied AGAIN: `assetAmount = BigInt(quote.quote.wonAmount) * wonUnitScale` (`10^32x` total!).

### 4.2 Exact Changes (`products/p02-user-app`)

1. **`products/p02-user-app/src/wallet/BoardLife.tsx` (`import` L6 & `TripReturnLifePage` L1299-1335)**:
   - Add `isWon` to the `@nu54/protocol` import at line `6`.
   - Replace lines `1300-1301` and `1329`:
     ```ts
     const storeToken = props.store?.token;
     const wonSupported = !storeToken || isWon(storeToken);
     const wonTokenName = wonSupported ? (storeToken?.name ?? 'KRWC') : 'KRWC';
     const wonDecimals = wonSupported ? (storeToken?.decimals ?? 2) : 2;
     const wonUnitScale = 10n ** BigInt(Math.max(0, wonDecimals - 2));
     const remainingWonHundredths = wonSupported && balance ? balance.units / wonUnitScale : 0n;
     ```
   - Wait: verify when `props.store` is `undefined` (as in `boardLifeV3.test.tsx`'s `makeBaseBoardLifeProps`): `wonSupported` is `true`, `wonDecimals` defaults to `2`, `wonUnitScale` is `1n`, `remainingWonHundredths = balance ? balance.units / 1n : 0n` — 100% backward compatible!
   - When `props.store.token` is an 18-decimal KRWC token (`symbol: 'WKRC'` or `'tKRW'`, `isWon(storeToken) === true`, `decimals: 18`): `wonUnitScale = 10n ** 16n`, `remainingWonHundredths = 1_400_000n` (`14,000.00 KRWC` in `0.01 won`), and `TripEndReturnScreen` line `198` scales `1_400_000n * 10n**16n = 14_000_000_000_000_000_000_000n` cleanly for EIP-3009 `0x87`!
   - When `props.store.token` is a non-won token (`!isWon(storeToken)`, e.g. USDC/dollar store): `wonSupported = false`, `remainingWonHundredths = 0n` (prevents misinterpreting non-KRWC balance as KRWC reverse-swap input; render a clear `<Notice>` or let `remainingWonHundredths = 0n` avoid bogus quote while still allowing rental wipe if applicable — wait: if `!wonSupported`, showing an explicit notice OR passing `0n` prevents any wrong-asset quote; passing `remainingWonHundredths = 0n` is completely safe and keeps component tree consistent).
2. **`products/p02-user-app/src/wallet/TripEndReturnScreen.tsx` (`:169-215`)**:
   - Keep `remainingWonHundredths: bigint` (`0.01 won` semantics) and `wonUnitScale?: bigint` (`= 1n`) props untouched so `test/chargeAndTripReturn.test.tsx:306-395` compiles and passes unchanged.
   - Add defensive runtime guards before quoting/signing:
     - `const validUnitScale = wonUnitScale >= 1n ? wonUnitScale : 1n;` (or set `errorText` if `wonUnitScale < 1n`).
     - In `signAndSubmitReverse()` (`:198`), validate `const quotedWon = BigInt(quote.quote.wonAmount);` -> fail cleanly (`throw new Error('INVALID_WON_QUOTE_AMOUNT')` / set `errorText`) if `quotedWon <= 0n` or `wonUnitScale < 1n`, then `const assetAmount = quotedWon * wonUnitScale;`.

### 4.3 Concrete TDD Tests for `C-02`
- **In `products/p02-user-app/test/boardLifeV3.test.tsx`**:
  1. **18-decimal KRWC (`WKRC`, `decimals: 18`, `boardDecimals: 2`)**: Render `TripReturnLifePage` with `store: {chain: 8283, contract: '0x'+'11'.repeat(20), asset: '0x'+'22'.repeat(20), beneficiary: '0x'+'33'.repeat(20), merchantId: '0x'+'44'.repeat(32), signer: '0x'+'55'.repeat(20), keyVersion: 1, beneficiaryVersion: 1, maxBaseUnits: '0', token: {name: 'WKRC', symbol: 'WKRC', label: 'KRWC', decimals: 18, boardDecimals: 2}}` and `fixture.balance = {units: 1_400_000n * 10n ** 16n, latest: 1_400_000n * 10n ** 16n, text: '14,000원'}`:
     - Assert UI displays `₩14,000` / `14,000원` (NOT `1,400,000,000,000,000,000,000`!).
     - Assert `client.quoteReverse` receives `wonAmount: "1400000"` (`0.01 won`).
     - Assert `signReturnV2` receives `req.amount === 1_400_000n * 10n ** 16n` (`10^18` base units, NOT `10^34`!) and `req.tokenName === 'WKRC'`.
  2. **2-decimal KRWC (`decimals: 2`)**: Assert `quoteReverse` receives `wonAmount: "1400000"` and `signReturnV2` receives `req.amount === 1_400_000n`.
  3. **Non-won token guard (`!isWon`, e.g. `tUSDC`, `decimals: 6`)**: Render `TripReturnLifePage` with non-won `store.token` and non-zero USD `fixture.balance` -> assert `remainingWonHundredths` is treated as `0n` and reverse quote is disabled (`quoteReverse` NOT called).

---

## 5. `P05-02`: Authoritative On-Chain Balance Check & Reverse-Swap Enforcement (`products/p05-operations-backoffice`)

### 5.1 Verified Root Cause & Compatibility Hazard

1. **Client UI & Builder ([`RentalReturnConsole.tsx:54, 343, 414`](../../products/p05-operations-backoffice/web/src/RentalReturnConsole.tsx#L54), [`rentalReturnLogic.ts:136, 154`](../../products/p05-operations-backoffice/web/src/rentalReturnLogic.ts#L136))**:
   - Console initializes `useState("0")` and `buildRedeemWipePayload()` coerces empty input to `"0"`, always sending `"residualWonAmount": "0"` and hiding the `0x87 EIP-3009` `<fieldset>` whenever `residualWonAmount === "0"`.
2. **Backend Orchestrator ([`rental_redeem.go:857-873`](../../products/p05-operations-backoffice/internal/settlement/rental_redeem.go#L857-L873))**:
   - `if req.ResidualWonAmount != ""` skips calling `o.Balances.ResidualWon(ctx, board)` completely! Sending `"0"` therefore zeroes `residual` and bypasses Step 3 reverse swap (`:989`) even when the board holds KRWC on StableNet 8283.
3. **Existing Test Interaction (`cmd/opsd/devmode_test.go:449-463`)**:
   - `TestDevServerRedeemWipeAntiReplay` posts `BoardAddr: ds.DevBoardAddr.Hex()` with `ResidualWonAmount: "0"` and NO `EIP3009AuthSig`, even though `devmode.go:344` seeds `ds.DevBoardAddr` with `1,400,000` (`14,000.00 KRWC`) in `StaticBoardBalanceReader`! Once Step 2 authoritatively queries `o.Balances`, sending `"0"` for `ds.DevBoardAddr` MUST return `409 Conflict` (`RESIDUAL_BALANCE_MISMATCH`), NOT `200 OK`!

### 5.2 Exact Changes (`products/p05-operations-backoffice`)

#### Backend (`internal/settlement/rental_redeem.go`)
1. **Sentinel Error & HTTP Mapping (`rental_redeem.go` top errors + `HandleRedeemWipe` `:1115-1134`)**:
   - Define `ErrResidualBalanceMismatch = errors.New("rental redeem: client residualWonAmount does not match authoritative on-chain balance")`.
   - Map `errors.Is(err, ErrResidualBalanceMismatch)` in `HandleRedeemWipe()` to `http.StatusConflict` (`409`) with `"error": "RESIDUAL_BALANCE_MISMATCH"`.
2. **Authoritative Step 2 Balance Query (`rental_redeem.go:857-873`)**:
   ```go
   // Step 2: Determine authoritative residual KRWC balance (in 0.01 won).
   var clientExpected *big.Int
   if trimmed := strings.TrimSpace(req.ResidualWonAmount); trimmed != "" {
   	parsed, ok := new(big.Int).SetString(trimmed, 10)
   	if !ok || parsed.Sign() < 0 {
   		return RentalRedeemRecord{}, ErrInvalidRedeemWipeInput
   	}
   	clientExpected = parsed
   }
   residual := new(big.Int)
   if o.Balances != nil {
   	bal, err := o.Balances.ResidualWon(ctx, board)
   	if err != nil {
   		return RentalRedeemRecord{}, err
   	}
   	if bal != nil && bal.Sign() > 0 {
   		residual = new(big.Int).Set(bal)
   	}
   	if clientExpected != nil && clientExpected.Cmp(residual) != 0 {
   		return RentalRedeemRecord{
   			AssignmentID:  req.AssignmentID,
   			BranchID:      branch,
   			DeviceID:      device,
   			Generation:    req.Generation,
   			BoardAddr:     strings.ToLower(board.Hex()),
   			ReturnEvmAddr: strings.ToLower(req.ReturnEvmAddr),
   			RemainingKRWC: residual.String(),
   			USDCRedeemed:  "0",
   			State:         "pending_sweep",
   		}, fmt.Errorf("%w: client=%s onchain=%s", ErrResidualBalanceMismatch, clientExpected.String(), residual.String())
   	}
   } else if clientExpected != nil {
   	residual = clientExpected
   }
   ```
   - Security property: Whenever `o.Balances != nil` (both production `ops_v3.go` and `devmode.go` ALWAYS populate `o.Balances`!), on-chain balance is **authoritative**. A client-supplied `"0"` can NEVER bypass Step 3; instead it fails closed with `409 RESIDUAL_BALANCE_MISMATCH` and surfaces the true `settlement.remainingKRWC` in the JSON body.
   - Unit-test backward compatibility: Unit tests in `rental_redeem_test.go` that set `o.Balances = nil` continue using `clientExpected` unchanged.

#### DevMode Test Update (`cmd/opsd/devmode_test.go:449-473`)
- Update `TestDevServerRedeemWipeAntiReplay` to use a zero-balance board address (e.g., `common.HexToAddress("0x000000000000000000000000000000000000beef").Hex()`) for the zero-residual anti-replay assertion, AND add new regression assertions in `devmode_test.go` covering `ds.DevBoardAddr` (`1,400,000` seeded balance):
  1. Posting `ds.DevBoardAddr` + `ResidualWonAmount: "0"` returns `409 Conflict` with `"error": "RESIDUAL_BALANCE_MISMATCH"` and `settlement.remainingKRWC == "1400000"`.
  2. Posting `ds.DevBoardAddr` with omitted `ResidualWonAmount: ""` and no `EIP3009AuthSig` fails closed (`400`) requiring `0x87 EIP-3009` authorization.
  3. Posting `ds.DevBoardAddr` with omitted `ResidualWonAmount: ""` + valid `0x87 EIP-3009` signature sweeps `1,400,000` -> `usdc_redeemed_11155111` / `closed`.

#### Web Console (`web/src/rentalReturnLogic.ts`, `web/src/RentalReturnConsole.tsx`, `web/test/rentalReturnConsole.mjs`)
1. **`web/src/rentalReturnLogic.ts:136-184`**:
   - Trim `const residualRaw = input.residualWonAmount.trim();` WITHOUT defaulting empty string to `"0"`.
   - Build `payload` WITHOUT `residualWonAmount` when `residualRaw === ""`; only set `payload.residualWonAmount = residualRaw` when operator explicitly entered a non-empty non-negative integer assertion.
   - Support optional `0x87 EIP-3009` fields whenever `residualRaw !== ""` with `BigInt(residualRaw) > 0n` **OR** when any `0x87` field (`authNonce`, `eip3009AuthSig`, `originDepositId`, `validAfter`, `validBefore`) is non-empty! (If `BigInt(residualRaw || "0") > 0n` OR either `authNonce`/`eip3009AuthSig` is non-empty, require `returnEvmAddr`, valid 32B `authNonce`, valid 65B `eip3009AuthSig`, and valid `originDepositId`/`validAfter`/`validBefore`).
2. **`web/src/RentalReturnConsole.tsx:54, 333-370, 414`**:
   - Change line `54` from `useState("0")` to `useState("")`.
   - Update residual input label/placeholder (`"잔여 KRWC 예상치 검증 (선택, 비워두면 서버가 온체인 잔액 조회)"`, `placeholder="비워두면 서버 온체인 조회"`).
   - Render the `0x87 EIP-3009` `<fieldset>` when `residualWonAmount.trim() === ""` OR `BigInt(residualWonAmount) > 0n` (clearly labeled that `0x87` fields are required if authoritative on-chain KRWC `> 0`, optional if `0`).
   - Confirm dialog (`:414`): display `residualWonAmount.trim() ? formatWonUnits(residualWonAmount) : "서버 온체인 잔액 조회"` instead of hardcoded `"0"`. When `lastResult` is populated (including on `409 RESIDUAL_BALANCE_MISMATCH`), highlight `lastResult.remainingKRWC` (`formatWonUnits(lastResult.remainingKRWC)`).

### 5.3 Concrete TDD Tests for `P05-02`
1. **Go Settlement Tests (`internal/settlement/rental_redeem_test.go`)**:
   - `Balances` returns `1400000`, client sends `ResidualWonAmount: "0"` -> `Execute()` returns `ErrResidualBalanceMismatch`, `HandleRedeemWipe` responds `409 Conflict` (`error == "RESIDUAL_BALANCE_MISMATCH"`, `settlement.remainingKRWC == "1400000"`), `Swapper` not left bypassed and `0x8d` wipe NOT marked `closed`.
   - `Balances` returns `1400000`, client omits `ResidualWonAmount: ""` + no 0x87 auth -> `ErrInvalidRedeemWipeInput` (`400`); with valid 0x87 auth -> sweeps `1400000` (`RemainingKRWC == "1400000"`).
   - `Balances` returns `0`, client sends `"100"` -> `ErrResidualBalanceMismatch` (`409`).
   - `Balances` returns `1400000`, client sends matching `"1400000"` + valid 0x87 auth -> proceeds cleanly.
2. **Web Logic Tests (`web/test/rentalReturnConsole.mjs`)**:
   - Empty `residualWonAmount: ""` omits `"residualWonAmount"` key from `payload` (`!("residualWonAmount" in res.payload)`).
   - Empty `residualWonAmount: ""` + valid `authNonce`/`eip3009AuthSig` + `returnEvmAddr` includes `0x87` auth fields in `payload` without requiring typed `residualWonAmount`.
   - Partial `authNonce` without `eip3009AuthSig` when `residualWonAmount: ""` returns validation error.

---

## 6. `H-02`: Replace Placeholder `0x0000...8283` / `0x0000...11155` Defaults (`products/p05-operations-backoffice`)

### 6.1 Verified Root Cause & Deployment Source of Truth

In [`internal/exchange/quoter.go:71-84`](../../products/p05-operations-backoffice/internal/exchange/quoter.go#L71-L84), `DefaultDeploymentConfig()` contains:
- `ReturnVaultAddr: common.HexToAddress("0x0000000000000000000000000000000000008283")` (placeholder)
- `WonRedeemAddr: common.HexToAddress("0x0000000000000000000000000000000000011155")` (placeholder)

Meanwhile, [`products/p06-stablenet-contracts/deployments/redeem-8283-v2.json`](../../products/p06-stablenet-contracts/deployments/redeem-8283-v2.json#L4-L50) records the canonical deployed addresses (already matching `ChargeDepositAddr`, `WonPoolAddr`, `WonAssetAddr` in `quoter.go`):
- `stableNet.wonReturnVault.address`: **`0x105d94e2690E5d672Fbff63C2fc11117527885Ba`**
- `sepolia.wonRedeem.address`: **`0x8270890C8F2B84785F42a41cCdD695aaC3fb1053`**

Repository-wide `git grep` confirmed ZERO tests in `p05`, `p02`, or `p01` hardcode or assert `0x0000...8283` or `0x0000...11155`.

### 6.2 Exact Changes (`products/p05-operations-backoffice`)

1. **`internal/exchange/quoter.go:70-85`**:
   - Replace lines `80-81`:
     ```go
     ReturnVaultAddr:   common.HexToAddress("0x105d94e2690E5d672Fbff63C2fc11117527885Ba"),
     WonRedeemAddr:     common.HexToAddress("0x8270890C8F2B84785F42a41cCdD695aaC3fb1053"),
     ```
   - Export `ValidateProductionDeploymentConfig(cfg DeploymentConfig) error` checking every address (`ChargeDepositAddr`, `SepoliaUSDCAddr`, `WonPoolAddr`, `WonAssetAddr`, `ReturnVaultAddr`, `WonRedeemAddr`, `RateProviderAddr`): reject zero address (`common.Address{}`) AND known placeholders (`0x0000...8283`, `0x0000...11155`).
2. **`cmd/opsd/ops_v3.go:234-250`**:
   - Make env overrides (`P05_EXCHANGE_RETURN_VAULT`, `P05_EXCHANGE_WON_REDEEM`, `P05_EXCHANGE_CHARGE_DEPOSIT`, `P05_EXCHANGE_WON_POOL`, `P05_EXCHANGE_RATE_PROVIDER`) fail closed if a non-empty value is NOT a valid hex address (instead of silently ignoring invalid strings!), and call `if err := exchange.ValidateProductionDeploymentConfig(deploy); err != nil { return nil, nil, func() {}, err }` immediately after overrides in `loadExchangeEngine()`.
   - Leave `cmd/opsd/devmode.go` (`NewDevServer` local simulated chain) free to run offline without production RPC URLs while inheriting the clean `DefaultDeploymentConfig()` addresses.

### 6.3 Concrete TDD Tests for `H-02`
1. **`internal/exchange/exchange_test.go`**: Assert `DefaultDeploymentConfig()` equals canonical `redeem-8283-v2.json` addresses (`0x105d94e2690E5d672Fbff63C2fc11117527885Ba`, `0x8270890C8F2B84785F42a41cCdD695aaC3fb1053`), passes `ValidateProductionDeploymentConfig()`, and rejects zero/placeholder `0x0000...8283` / `0x0000...11155`.
2. **`cmd/opsd/ops_v3_test.go`** (or `devmode_test.go` helper test): Assert `loadExchangeEngine()` rejects `P05_EXCHANGE_RETURN_VAULT=0x0000000000000000000000000000000000008283` and malformed env addresses fail-closed before RPC dial.

---

## 7. Parallel Implementation File Ownership Matrix (Zero Overlap)

To guarantee zero merge conflicts when running 3 parallel implementer subagents after plan sign-off:

| Track | Subagent Model | Hotfixes Owned | Exclusive Writable Paths | Forbidden Paths (Do Not Touch) |
| :--- | :--- | :--- | :--- | :--- |
| **Track H1** | `inherit` | `HW-01`, `HW-02`, `HW-03` | `products/p01-device-firmware/app/src/device_pilot.c`<br>`products/p01-device-firmware/app/src/device_install.c`<br>`products/p01-device-firmware/scripts/fw.py`<br>`products/p01-device-firmware/scripts/test_fw_release.py`<br>`products/p01-device-firmware/test/CMakeLists.txt`<br>`products/p01-device-firmware/test/test_hw_v2_boot_wipe.c` (new) | `products/p01-device-simulator/**`<br>`products/p02-user-app/**`<br>`products/p05-operations-backoffice/**`<br>`products/p10-platform/**`<br>`packages/**`<br>`app/src/device_pilot.c` (`spending_erase_and_reboot` body) |
| **Track H2** | `flash` | `C-02` | `products/p02-user-app/src/wallet/BoardLife.tsx`<br>`products/p02-user-app/src/wallet/TripEndReturnScreen.tsx`<br>`products/p02-user-app/test/boardLifeV3.test.tsx`<br>`products/p02-user-app/test/chargeAndTripReturn.test.tsx` (if extra unit tests added) | `products/p02-user-app/src/wallet/seedAccounts.ts`<br>`products/p02-user-app/src/wallet/ownerSession.ts`<br>`products/p01-device-firmware/**`<br>`products/p05-operations-backoffice/**`<br>`packages/**` |
| **Track H3** | `flash` | `P05-02`, `H-02` | `products/p05-operations-backoffice/internal/settlement/rental_redeem.go`<br>`products/p05-operations-backoffice/internal/settlement/rental_redeem_test.go`<br>`products/p05-operations-backoffice/internal/exchange/quoter.go`<br>`products/p05-operations-backoffice/internal/exchange/exchange_test.go`<br>`products/p05-operations-backoffice/cmd/opsd/ops_v3.go`<br>`products/p05-operations-backoffice/cmd/opsd/ops_v3_test.go` (new)<br>`products/p05-operations-backoffice/cmd/opsd/devmode_test.go`<br>`products/p05-operations-backoffice/web/src/RentalReturnConsole.tsx`<br>`products/p05-operations-backoffice/web/src/rentalReturnLogic.ts`<br>`products/p05-operations-backoffice/web/test/rentalReturnConsole.mjs` | `products/p05-operations-backoffice/test/order-flow/board/board_host.c` (**M-02 stays untouched**)<br>`products/p01-device-firmware/**`<br>`products/p02-user-app/**`<br>`products/p06-stablenet-contracts/**`<br>`products/p10-platform/**` |

---

## 8. Independent Verification Plan (Copy-Paste Commands)

Run ALL checks below **after** all 3 tracks merge to `fix/phase0-critical-hotfixes` (and run per-track checks inside each implementer track prior to completion).

### 8.1 Environment Prerequisites Check

Verify host toolchains on macOS before running firmware hardware builds:

```bash
for t in python3 make go node pnpm cmake ctest nrfutil adb; do
  printf "%-10s %s\n" "$t" "$(command -v "$t" || echo missing)"
done
ls -d /opt/nordic/ncs/v3.4.2 2>/dev/null || echo "NCS v3.4.2 not installed on this host (skip hardware west build or run on NCS builder)"
```

*(Host check at design freeze: `python3`, `make`, `go`, `node`, `pnpm`, `cmake`, `ctest`, `nrfutil`, and `adb` are present on PATH; `west` / NCS `v3.4.2` SDK is an optional hardware-build dependency and must be clearly reported as skipped if absent on the local workstation.)*

### 8.2 Track-Level & CI-Equivalent Test Commands

1. **Track H1 (`products/p01-device-firmware` Host Lint + CTest + Python CLI Tests)**:
   ```bash
   make -C products/p01-device-firmware lint
   make -C products/p01-device-firmware test
   cmake -S products/p01-device-firmware/test -B /tmp/nu54-p01-test
   cmake --build /tmp/nu54-p01-test --parallel
   ctest --test-dir /tmp/nu54-p01-test --output-on-failure
   python3 -m unittest discover -s products/p01-device-firmware/scripts -p "test_*.py" -v
   ```
   **Optional Real NCS `v3.4.2` Firmware Build (Compile-Only, No Flashing)**:
   ```bash
   # Requires /opt/nordic/ncs/v3.4.2 installed on builder host
   NU54_INSTALL_AUTHORITY_HEX="04$(python3 -c 'print(\"11\"*64)')" \
   python3 products/p01-device-firmware/scripts/fw.py build \
     --release --spending --standby \
     --return-vault-hex 0x105d94e2690E5d672Fbff63C2fc11117527885Ba \
     --operator-pub-hex "$(python3 -c 'print(\"22\"*32)')" \
     --require-hw-v2-pins
   ```

2. **`products/p01-device-simulator` Parity Regression Check**:
   ```bash
   make -C products/p01-device-simulator lint
   make -C products/p01-device-simulator test
   ```

3. **Track H2 (`products/p02-user-app` Strict TypeScript + ESLint + Jest)**:
   ```bash
   make -C products/p02-user-app lint
   pnpm --dir products/p02-user-app exec tsc --noEmit
   pnpm --dir products/p02-user-app test -- test/boardLifeV3.test.tsx test/chargeAndTripReturn.test.tsx test/seedAccounts.test.ts test/mockBoardVerification.test.tsx
   make -C products/p02-user-app test
   ```

4. **Track H3 (`products/p05-operations-backoffice` Go `-race` + Lint + Web `11/11` + `vite build`)**:
   ```bash
   make -C products/p05-operations-backoffice lint
   (cd products/p05-operations-backoffice && go test -race ./internal/exchange/... ./internal/settlement/... ./cmd/opsd/...)
   make -C products/p05-operations-backoffice test
   pnpm --dir products/p05-operations-backoffice/web test
   pnpm --dir products/p05-operations-backoffice/web build
   ```
   *(Verify `products/p05-operations-backoffice/web` reports `11/11` / full pass in node test suite plus clean `vite build`)*

5. **Mock-Board `0x85` Unanswered Compatibility (`M-02` Regression Gate)**:
   ```bash
   cmake -S products/p05-operations-backoffice/test/order-flow/board -B /tmp/nu54-mock-board
   cmake --build /tmp/nu54-mock-board --parallel
   pnpm --dir products/p05-operations-backoffice/test/order-flow/mock-board test
   python3 -B scripts/simulate_user_app_mock_board.py
   ```

6. **Platform Conformance (`14/14`), ABI Parity (`7/7`), & Documentation Check**:
   ```bash
   python3 products/p10-platform/harness/run_conformance.py
   make -C products/p10-platform test
   make docs-check
   python3 scripts/check_markdown_links.py
   ```

7. **Live Local `opsd --dev` + Simulator `0x8d` / `P05-02` End-to-End Smoke Verification**:
   ```bash
   # Ephemeral port & fail-closed P05-02 smoke (starts opsd --dev, tests 409 mismatch when sending "0" for seeded DevBoardAddr, kills PID cleanly)
   bash -c '
     set -euo pipefail
     TMP_DIR=$(mktemp -d)
     trap "rm -rf $TMP_DIR; [[ -n \${OPSD_PID:-} ]] && kill \$OPSD_PID 2>/dev/null || true" EXIT
     (cd products/p05-operations-backoffice && \
       P05_HTTP_ADDR=127.0.0.1:18090 \
       P05_OPERATOR_ORIGIN=http://127.0.0.1:15173 \
       go run ./cmd/opsd --dev) >"$TMP_DIR/opsd.log" 2>&1 &
     OPSD_PID=$!
     for i in $(seq 1 40); do
       if curl -sf http://127.0.0.1:18090/healthz >/dev/null 2>&1; then break; fi
       sleep 0.25
     done
     curl -sf http://127.0.0.1:18090/v2/operations/dev/info >"$TMP_DIR/dev-info.json"
     BRANCH_ID=$(python3 -c "import json,sys; print(json.load(open(sys.argv[1]))['branchId'])" "$TMP_DIR/dev-info.json")
     DEVICE_ID=$(python3 -c "import json,sys; print(json.load(open(sys.argv[1]))['deviceId'])" "$TMP_DIR/dev-info.json")
     BOARD_ADDR=$(python3 -c "import json,sys; print(json.load(open(sys.argv[1]))['boardAddr'])" "$TMP_DIR/dev-info.json")
     # Expect 409 RESIDUAL_BALANCE_MISMATCH when sending residualWonAmount="0" for seeded 1,400,000 KRWC DevBoardAddr
     STATUS=$(curl -s -o "$TMP_DIR/resp.json" -w "%{http_code}" -X POST \
       -H "Content-Type: application/json" \
       -d "{\"assignmentId\":\"11111111-1111-4111-8111-111111111111\",\"generation\":1,\"boardAddr\":\"${BOARD_ADDR}\",\"returnEvmAddr\":\"0x1234567890abcdef1234567890abcdef12345678\",\"residualWonAmount\":\"0\"}" \
       "http://127.0.0.1:18090/v2/operations/rental/${BRANCH_ID}/${DEVICE_ID}/redeem-wipe")
     cat "$TMP_DIR/resp.json"
     test "$STATUS" = "409"
   '
   ```

---

## 9. Completion Acceptance Checklist

- [ ] Zero overlapping file modifications across Tracks H1, H2, and H3.
- [ ] All new negative/regression TDD tests fail before the fix and pass after.
- [ ] `make -C products/p01-device-firmware test`, `make -C products/p02-user-app test`, `make -C products/p05-operations-backoffice test` (plus `go test -race` and `web` build), `make -C products/p01-device-simulator test`, `make conformance`, and `make docs-check` all exit `0`.
- [ ] `git grep` shows zero occurrences of `0x0000000000000000000000000000000000008283` or `0x0000000000000000000000000000000000011155` outside historical/negative-test assertions.
- [ ] On a workstation with NCS `v3.4.2`, `--require-hw-v2-pins` build succeeds cleanly with verified `.config` readback and `release-manifest.json` provenance (or missing NCS `v3.4.2` SDK is explicitly noted if verifying on a host without Nordic toolchain).
