# NU-54V-DK C-HAL Firmware-Parity Simulator (`products/p01-device-simulator`)

Host-native simulator that directly compiles and links **all 53 actual P01 C firmware core modules** (`../p01-device-firmware/core/src/*.c`), protocol C sources (`../../packages/protocol/c/src/*.c`), `app/src/{status_led.c,device_spending_hd.c}`, `third_party/{secp256k1,keccak}`, and OpenSSL 3 `libcrypto`/`libssl` over 6 software HAL modules — exposed over a 100% drop-in `127.0.0.1:8092` HTTP + RFC 6455 WebSocket + Interactive Browser Board UI bridge.

## Architecture

```text
Browser Board UI (GET /) / Phone P02 (SimV2BridgeClient) / Tablet P04 (/v1/nus)
        │  HTTP + WS /v2/sim + WS /v1/nus (127.0.0.1:8092)
        ▼
TypeScript Bridge (bridge/server.ts + bridge/cProcessClient.ts + bridge/v1NusRouter.ts)
        │  NDJSON JSON-RPC over stdin/stdout
        ▼
Native C Binary (build/nu54_fw_sim)
  ├── 53/53 core/src/*.c + 3/3 protocol/c/src/*.c (-Wall -Wextra -Werror)
  ├── app/src/status_led.c + app/src/device_spending_hd.c
  ├── 6 HAL Modules (hal/hal_{clock_timer,gpio_panel,psa_its,psa_crypto,ble_gatt,ipc_ndjson}.c)
  └── Atomic flash.bin (tmp + fsync + rename; UIDs 0x5570..0x5577, 0x54b2, 0x54b3, 0x5472..0x5473)
```

### Key Hardware-Parity Guarantees
- **Zero Firmware Drift**: Links unmodified `../p01-device-firmware/core/src/*.c` directly with `-Wall -Wextra -Werror` (`core/include` precedes `packages/protocol/c/include` to prevent `nu54_hw_v2.h` shadowing).
- **Standalone Pure C RIPEMD-160**: `device_ripemd160()` is built directly in `hal/hal_psa_crypto.c` with zero dependency on OpenSSL 3's legacy provider.
- **Fail-Closed Boot Recovery (`0x5575`)**: Executes `nu54_hw_v2_boot_check()` BEFORE initializing BLE. Interrupted wipes (`power_loss_during_wipe`) recover automatically on reboot; persistent erase errors (`storage_refuse_erase`) fail closed (`bootFailedClosed=true`, BLE disabled, HTTP `409` on reboot).
- **BLE H-05 & H-06 Parity**: Generates `"NU54 <last6hex>"` (`nu54_adv_owner_name`) and `4e3500` / `4e3501` (`nu54_adv_owner_state`), and immediately pushes `4e3500` on SW4 window close when enrollment completes.
- **Zero Key Leakage**: Seed (`0x5573`), board Ed25519 identity key (`0x54b3`), legacy key (`0x54b2`), and PIN secret (`0x5473`) are never exported or displayed in `flash_inspect` or API responses.

## Quick Start

```bash
cd products/p01-device-simulator

# Build native C binary (-Wall -Wextra -Werror) + strict TypeScript type-check
make build

# Run ALL CTest C-HAL unit tests + Node TS E2E / Differential Parity / Fault Matrix tests
make test

# Start HTTP + WS + Interactive Browser Board UI on http://127.0.0.1:8092/
make run
```

### CLI Options (`bridge/server.ts`)
- `--port <port>` / `NU54_SIM_PORT` (default `8092`)
- `--host <host>` / `NU54_SIM_HOST` (loopback-only default `127.0.0.1`)
- `--flash-file <path>` / `NU54_SIM_FLASH_FILE` (atomic PSA ITS flash image path)
- `--seed <64hex>` / `NU54_SIM_SEED` (optional deterministic 32B BIP-39 entropy for testing)
- `--hw-uid <32hex>` / `--operator-pub <64hex>` / `--return-vault <40hex>` / `--default-pin <4digits>`

## HTTP & WebSocket API (`127.0.0.1:8092`)

| Endpoint | Method / Protocol | Purpose |
| :--- | :--- | :--- |
| `/` | `GET` | Self-contained zero-CDN NU-54V-DK visual hardware board UI |
| `/healthz` | `GET` | Health, `version: "3.1"`, `engine: "c-hal"`, `deviceMode`, `hwUid` |
| `/v2/sim/state` | `GET` | 75B `0x7f` status, 24B `0x8c` telemetry, accounts, multichain addresses, H-05 adv, redacted flash UIDs |
| `/v2/sim/button` | `POST` | Physical `SW1`..`SW4` `press`/`release`/`tap`/`chord` (`buttons`, `holdMs`) |
| `/v2/sim/pin` | `POST` | Physical PIN entry (`nu54_pin_entry.c`) & durable-before-compare verify (`nu54_pin_attempt.c`) |
| `/v2/sim/fault` | `POST` | Fault injection: `none`, `power_loss_during_wipe`, `storage_refuse_erase`, `pin_lock_trigger`, `ble_drop_frame`, `clock_skew`, `reboot` |
| `/v2/sim/opcode` | `POST` | Execute binary hex V2 opcode (`0x79`–`0x8d`) directly in C core |
| `/v1/nus` | `POST` / `WS` | Protocol v1 GATT NUS framing + CBOR session (`nu54_frame.c` + `nu54_cbor.c` + `nu54_session.c`) |
| `/v2/sim` | `WS` | RFC 6455 WebSocket accepting binary raw opcodes & JSON (`opcode`, `subscribeTelemetry`, `unsubscribeTelemetry`) and pushing live `telemetry` (24B `0x8c`), `adv`, `pinPrompt`, `ledChanged` |
