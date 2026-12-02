# NU-54V-DK Design v3.1 Gap-Closure, Protocol Hardening & E2E Verification Specification

- **Status**: Authoritative Architecture, Protocol, Security & E2E Verification Freeze (Design v3.1)
- **Baseline Audited Commit**: `c5bd4da7` (Design v3 — see [SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md](./SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md) & [HANDOFF.md](./HANDOFF.md))
- **Supersedes / Hardens**: Design v3 (`c5bd4da7`) runtime wiring, cryptographic preimages, cross-chain settlement completion, dual-chain indexing, bi-directional concierge escalation, local dev parity, and native/app client integration gaps.
- **Immutability Invariant**: Historical database migrations (`P05: 001–130`, `P07: 001–021`, `P09: 001–019`) and frozen compliance gates remain untouched. All database schema remediations in Design v3.1 are strictly additive (`P05: 132`, `P07: 023`, `P09: 021`).

---

## 1. System Overview & Audit Gap Closure Matrix (As-Is v3.0 vs To-Be v3.1)

Design v3 (`c5bd4da7`) delivered the structural building blocks for hardware V2 opcodes, dual-chain contracts (`WonReturnVault`, `WonRedeem`), instant tax-free math, P09 concierge/memories, P07 exchange indexing, and UI screens. However, the 4-domain line-by-line audit identified **critical P0/P1 wiring, protocol, cryptographic replay, privilege, and E2E integration gaps** across firmware, simulator, backoffice, indexer, travel AI, kiosk, ops web, and mobile app.

### 1.1 Comprehensive Audit Gap Closure Matrix (As-Is v3.0 -> To-Be v3.1)

| ID | Sev | Domain | As-Is v3.0 Audit Finding (`c5bd4da7`) | To-Be v3.1 Frozen Resolution | Module |
| :--- | :---: | :--- | :--- | :--- | :---: |
| **G1-01** | P0 | Firmware Build | `app/Kconfig`, `app/CMakeLists.txt`, `app/spending.conf` omit `CONFIG_NU54_HW_V2`, never compile `core/src/nu54_hw_v2.c`, and omit `core/src/nu54_btc.c` in spending builds. | Add `NU54_HW_V2` Kconfig (`depends on NU54_SPENDING_PROFILE`), compile `core/src/nu54_hw_v2.c` + `core/src/nu54_btc.c` under `CONFIG_NU54_HW_V2`, enable `CONFIG_NU54_HW_V2=y` in `spending.conf`. | **G1** |
| **G1-02** | P0 | Firmware Opcodes | `device_pilot.c` only stubs `0x7f`/`0x87`/`0x8b`/`0x8c`; omits `0x88`, `0x89`, `0x8d`; `0x7f` hardcodes `cap = BASE` and `pin_fail_count = locked ? 10 : 0`; `0x87` skips `nu54_hw_v2_return_v2_policy_check`; `0x89` rejects P2TR (`0x51 0x20`) vs `0x8b`. | Wire `0x7f` honest runtime caps/mode/real `device_recovery_pin_fail_count()`, `0x87` with commissioned `WonReturnVault`, `0x88` EIP-1559 return, `0x89`+`0x8b` aligned on P2WPKH/P2WSH/P2TR, `0x8c` push telemetry, `0x8d` lifecycle + `main.c` `0x5575` fail-closed boot check. | **G1** |
| **G1-03** | P0 | Crypto / Replay (`F-07`, `F-08`) | `0x8d` attestation signs 64B status body without challenge/nonce binding; `0x8d subOp=4` (`ZEROIZE_FACTORY_RESET`) forces 98B shape without differentiating `RENTAL` vs `PERSONAL` auth; `0x85` signs with P-256 `0x54b0` in C while `0x8d`/`device-sim`/P05 use Ed25519; `hwV2Wire.ts` rejects all-zero `primaryAccount` in `FACTORY` mode. | Freeze 120B domain+challenge-bound preimage (`domain[24] \|\| challengeHash[32] \|\| body[64]`) keeping 128B wire reply; enforce `RENTAL` operator sig + `PERSONAL` owner SW1+PIN dual auth; unify `0x85` & `0x8d` on TF-M/PSA Ed25519 identity slot `0x54b1`; accept zero `primaryAccount` in `FACTORY` mode. | **G1** |
| **G1-04** | P1 | Wire Framing (`F-15`) | `NU54_RETURN_BTC_PSBT_MAX` (`4096u`) exceeds `NU54_V2_BODY_MAX` (`2048` - `25B BODY_HEADER` = `2023B` payload limit). | Clamp `NU54_RETURN_BTC_PSBT_MAX` (`nu54_hw_v2.h`, `nu54_btc.h`, `wireCodec.ts`, `hwV2Wire.ts`) to `1984u` (`8B + 1984B = 1992B <= 2023B`), preserving `NU54_V2_BODY_MAX=2048` & `CONFIG_TFM_PS_MAX_ASSET_SIZE=2048`. | **G1** |
| **G1-05** | P0 | Emulator Sim Bridge | `packages/device-sim` lacks V2 WS/HTTP bridge (`serve-v2.ts`); `SpendingDeviceV2Link` lacks `subscribeTelemetry` and live `0x8c` push emissions on button/LED state transitions. | Build `packages/device-sim/scripts/serve-v2.ts` (`ws://127.0.0.1:8092/v2/sim` + HTTP control API on `127.0.0.1:8092`) + `subscribeTelemetry` + live `0x8c subOp=2` push events. | **G1** |
| **G2-01** | P0 | Reverse Swap Completion | `internal/exchange/relayer.go` & `witness.go` never invoke `WonReturnVault.completeRedeem(redeemId, sepoliaBlockHash, validUntil, witnessSig)` on chain `8283`, leaving locked KRWC stranded instead of returning to `WonPool`. | Add `SignRedeemCompleted` (`witness.go`), `SubmitCompleteRedeem` (`relayer.go`), and drive reverse state transition `witnessed -> usdc_redeemed_11155111` (after Sepolia `WonRedeem.redeem`) followed by `WonReturnVault.completeRedeem` receipt finality. | **G2** |
| **G2-02** | P0 | Live EVM RPC & Quotes | `sendTx` returns hash without mining/receipt finality check; `witness.go` maps missing receipt to `ErrReceiptMismatch` instead of `ErrReceiptNotFinal` (HTTP 202); `liquidity` stays `nil` on live RPC path; `settleInFlightForward` hardcodes `round=0`; single-deposit `WonRedeem` skips `redeemFromMultipleDeposits`. | Wait/poll mined receipts & return `ErrReceiptNotFinal` (HTTP 202) while unmined; implement `RPCLiquidityReader`; read `ChargeDeposit.deposits(id).round` + EIP-3009 `version()` dynamically; support `redeemFromMultipleDeposits`; add Reconciler overlap fencing. | **G2** |
| **G2-03** | P0 | P05 Migration `132` & SQL Auth | `131` FK `redeem_swap_order.origin_deposit_id REFERENCES charge_swap_order` blocks reverse redemptions across deposits; `rental_return_settlement` lacks `tx_hash_8283`/`tx_hash_11155111`/`open_orders` & safe `coalesce` upserts; `ledger.customer_hold_check` ignores instant tax-free deduction; `131` over-grants admin `EXECUTE` to `nu54_p05_commerce`. | Ship additive `132_design_v3_1_hardening.sql`: drop blocking FK, extend `rental_return_settlement` + safe upserts, update tax-aware `customer_hold_check`, tighten `REVOKE`/`GRANT EXECUTE` separation between `nu54_p05_commerce` and `nu54_p05_settlement`/`ops`. | **G2** |
| **G2-04** | P0 | P05 Support Ops HMAC & Schema | `support_ops.go` accepts empty `X-NU54-Timestamp` (replay risk), requires `"<ts>.<body>"` matching signature, uses `DisallowUnknownFields()` rejecting P09 payload fields, uses `p09EscalationRef` vs `escalationRef`, and has no `GET /v2/internal/support/tickets/{id}/messages` endpoint for P09 sync. | Enforce mandatory `X-NU54-Timestamp` (`+-300s`), canonical secret loader (`utf8` & `base64:`), unified escalation schema with `contextSnapshot`, add HMAC-protected `GET /v2/internal/support/tickets/{id}/messages`, and harden `opsd --dev` full route parity + prod DSN guard. | **G2** |
| **G3-01** | P0 | Fail-Closed `RentalRedeem` | `cmd/opsd/ops_v3.go` leaves `OpenOrders`, `Balances`, `DeviceKeys` as `nil`; `rental_redeem.go:89-93` silently skips Ed25519 verification when `devicePubKey == nil`; old attestation preimage is replayable without `wipeNonce`. | Wire real `OpenOrders`, `Balances`, `DeviceKeys` in `ops_v3.go`; fail-closed (`ErrInvalidWipeAttestation`) if `len(devicePubKey) != 32`; verify replay-bound 120B v2 preimage with `wipeNonce`; execute `SubmitCompleteRedeem` on reverse leg. | **G3** |
| **G3-02** | P0 | P07 Dual-Chain Indexing | `022` & `exchange.go` share single `generation_id` height gate across chains `8283` and `11155111`, breaking finality visibility when block heights diverge; exchange streams don't auto-bootstrap; `beneficiary_addr` query filters `f.Payer`; missing `P07_CORS_ORIGIN`. | Ship additive `023_charge_exchange_dual_chain.sql`: per-chain `(chain_id, finalized_height)` watermark in `chain_watermark`, auto-bootstrap Sepolia+StableNet exchange streams in `cmd/indexer/exchange.go`, fix `beneficiary` SQL/filter, add configurable `P07_CORS_ORIGIN`. | **G3** |
| **G4-01** | P0 | P09 Escalation Worker & Schema | `concierge.go` signs `"<ts>\n<body>"` (mismatching P05 `"<ts>.<body>"`), sends flat JSON rejected by P05, does not scrub `req.Title`, `cmd/recordsd/main.go` never runs `DispatchPendingEscalations` worker nor polls operator replies, lacks `--dev` parity. | Align HMAC (`"<ts>.<body>"`), mandatory timestamp, shared escalation schema (`contextSnapshot` + valid `bookingRef` UUID), scrub `req.Title`, launch outbox worker + reply poller in `recordsd`, add `cmd/recordsd/devmode.go` (`:8091` -> `opsd --dev :8090`). | **G4** |
| **G4-02** | P0 | P09 SQL `021` & Fences | `020` `latest_trip_recap` omits `consent_purpose` & `top_mood` causing Go `Scan` mismatch; outbox worker role lacks DB `EXECUTE` grants; `restore.go` `Fence.valid()` omits `'profile'`, `'concierge'`, `'memory'`, `'recap'`. | Ship additive `021_concierge_worker_and_recap.sql` fixing `latest_trip_recap` + worker `GRANT EXECUTE` + operator reply table/procs; expand `Fence.valid()` and `erasure.go` across all 4 v3 scopes. | **G4** |
| **G5-01** | P1 | Shared Protocol & Native Allowlist | `@nu54/protocol` `commerce-v2.ts` `reserve()` drops `touristTaxRefund`/`taxBreakdown`; `CommerceHttp.kt` & `CommerceHttp.h` reject `PUT`, `404`, and all 12 P09 v3 paths. | Extend `CommerceClient.reserve` / `ReserveReply` with `touristTaxRefund?` & `taxBreakdown?`; update `CommerceHttp.kt` & `CommerceHttp.h` with `PUT`, `404`, and exact P09 v3 path patterns. | **G5** |
| **G5-02** | P1 | P04 Kiosk & P05 Web | `MerchantScreen.tsx` drops `taxDeclaration` on `reconcile` and skips `taxBreakdown`/`taxSummary` to `ReceiptPrint`; 6 P05 web files bypass `apiFetch`; `StoreState.tsx` returns stale `state` after cancel; `ExchangeOps.tsx` lacks `:8081` P07 default. | Persist `taxDeclaration` in `reconcile`, render `sale.taxBreakdown`, pass `taxSummary` to `<ReceiptPrint />`; replace raw `fetch()` with `apiFetch` across P05 web; return fresh state in `StoreState.tsx` cancel; default `getExplorerBase()` to `:8081`. | **G5** |
| **G6-01** | P0 | P02 Checkout, Wallet & Travel | `CustomerOrders.tsx` `reserve`/`reconcile` omit `touristTaxRefund`; `OpenOrders.tsx` ignores discounted tax receipt totals; `OrderPayment.tsx` leaves `taxBreakdown`/`escrowSettlement` unwired; `BoardLife.tsx` leaves `HwMirrorPage` static, `ChargeSwapLifePage` throwing, `TripReturnLifePage` missing board picker & `onOpenRecap`; Travel screens omit consent discovery, `tel:` dedup, `onNavigate`, `BigInt` guard, `taxFreeBranches`. | Wire end-to-end tax-free reserve/receipt/escrow CTA in `CustomerOrders`, `OpenOrders`, `OrderPayment`; connect `simV2Bridge.ts` + `subscribeTelemetry` + dev/owner forward signer + multi-board selector + `onOpenRecap` in `BoardLife`; fix all Travel v3 gaps + add Jest suites. | **G6** |

### 1.2 E2E Runtime & Verification Topology

```mermaid
flowchart TB
    subgraph "Clients & Local Simulators"
        P02["P02 Tourist Mobile App (RN / Emulator / Jest)"]
        P04["P04 Merchant Kiosk (RN / Simulator)"]
        P05WEB["P05 Ops & Merchant Web (Vite :5173 / Chrome CDP :9222)"]
        SIMV2["serve-v2.ts Hardware Simulator Bridge (WS :8092/v2/sim & HTTP :8092)"]
        FW["P01 Firmware Core + Host / nRF54 Hardware"]
    end

    subgraph "Backend Services (Local Dev Parity & Production)"
        OPSD["P05 opsd (:8090 / --dev or PG+RPC) [Quoter, Witness, Relayer, Reconciler, SupportOps]"]
        IDX["P07 indexer (:8081 / Dual-Chain Explorer & Exchange Streamer)"]
        REC["P09 recordsd (:8091 / --dev or PG) [Concierge Outbox Worker, Reply Poller, Memories]"]
    end

    subgraph "Dual-Chain EVM & Persistent Databases"
        SEP["Anvil Chain 11155111 (:8546) [TestUSDC, ChargeDeposit, WonRedeem]"]
        STB["Anvil Chain 8283 (:8545) [KRWC, WonPool, WonReturnVault, OrderEscrow, SettlementV2]"]
        PG["PostgreSQL [P05 132 + P07 023 + P09 021]"]
    end

    P02 -->|"WS 10.0.2.2:8092 or BLE 0x7f..0x8d"| SIMV2
    P02 -->|"GATT / TLS-v2 / 4-SW/4-LED"| FW
    SIMV2 -.->|"Runs deterministic core logic"| FW
    P02 -->|"HTTP/mTLS Commerce + Exchange + Rental Wipe"| OPSD
    P02 -->|"HTTP/mTLS Travel + Concierge + Recap"| REC
    P04 -->|"Reserve Tax-Free Cart + Kiosk Pickup"| OPSD
    P05WEB -->|"apiFetch (:8090)"| OPSD
    P05WEB -->|"GET /v2/explorer/exchange (:8081)"| IDX

    REC -->|"Outbox POST + Reply GET (HMAC X-NU54-Timestamp.Body)"| OPSD
    OPSD -->|"Quote / CompleteRedeem / Payout"| STB
    OPSD -->|"Deposit / Witness / WonRedeem.redeem"| SEP
    OPSD -->|"PL/pgSQL + Advisory Locks"| PG
    REC -->|"Scoped Private Tables & Fences"| PG
    IDX -->|"Log Poll & Finality Watermarks"| SEP
    IDX -->|"Log Poll & Finality Watermarks"| STB
    IDX -->|"Chainview & Exchange Index"| PG
```

---

## 2. Protocol v3.1 Hardening — Hardware Wallet, BLE, 4-SW/4-LED Telemetry & V2 Simulator Bridge (`G1`)

### 2.1 Kconfig, CMake & Build Integration (`products/p01-device-firmware/app/`)
1. **`app/Kconfig`**:
   - Define `config NU54_HW_V2` (`bool "NU-54V Hardware V2 multi-chain return, 4-SW/4-LED telemetry and mode lifecycle"`), `depends on NU54_SPENDING_PROFILE`, `select NU54_SPENDING_HD`, `select PSA_WANT_ECC_TWISTED_EDWARDS_255`, `select PSA_WANT_ALG_PURE_EDDSA`.
   - Allow `nu54_btc.c` compilation without breaking legacy wallet-chains flags.
2. **`app/CMakeLists.txt`**:
   - Add `../core/src/nu54_hw_v2.c` whenever `CONFIG_NU54_HW_V2` is active.
   - Update `nu54_btc.c` guard from `if(CONFIG_NU54_WALLET_CHAINS)` to `if(CONFIG_NU54_WALLET_CHAINS OR CONFIG_NU54_HW_V2)` so `0x89`/`0x8b` PSBT verification links in spending-profile builds.
3. **`app/spending.conf`**:
   - Enable `CONFIG_NU54_HW_V2=y` alongside `CONFIG_NU54_SPENDING_PROFILE=y` and `CONFIG_REBOOT=y` (`CONFIG_NU54_SPENDING_HD=y` is selected transitively and explicitly pinned).

### 2.2 Complete V2 Opcode Dispatch & Alignment (`0x7f`–`0x8d`)
Every opcode executes under mutex protection inside `device_pilot.c` (`pilot_lock`) and mirrors identically in `packages/device-sim/src/v2/spendingDeviceV2.ts`:

| Opcode | Name | Request Constraints | Response & Verification Behavior |
| :--- | :--- | :--- | :--- |
| **`0x7f`** | `NU54_SPEND_STATUS_OP` | Optional 1B legacy or status poll; requires authenticated owner TLS session or allowed factory discovery probe. | Returns 75B `nu54_hw_v2_status` (`71B`/`72B` legacy compatible): honest runtime `capabilities` bitmask (`NU54_SPEND_CAP_V2_BASE` matching compiled features & persisted seed/return state), persisted `hw_v2_mode.device_mode` (`0=FACTORY, 1=RENTAL, 2=PERSONAL`), live `device_recovery_pin_fail_count()` (`0..10`), real `pin_wait`, `pin_locked`, and **`primaryAccount` = `0x00..00` accepted strictly when `device_mode == FACTORY (0)`** across C, `device-sim`, and `hwV2Wire.ts`. |
| **`0x87`** | `NU54_SPEND_RETURN_V2_OP` | `NU54_RETURN_V2_REQ_SIZE` (`uint64 chainId`, `uint32 accountIndex`, token, to, `uint256 amount`, validAfter, validBefore, nonce32). | Replaces legacy check with `nu54_hw_v2_return_v2_policy_check(&req, from, &v2_policy, &v2_crypto)` where `v2_policy.commissioned_vault` equals the 20B provisioned `WonReturnVault` (`8283`) or `0x00..00` when unprovisioned; authorizes `to == registered_return_addr OR to == commissioned_vault`; prompts SW1+PIN and signs `ReceiveWithAuthorization` (`EIP-3009`). |
| **`0x88`** | `NU54_SPEND_RETURN_EIP1559_OP` | `[0x88][chainId(8)][accountIdx(4)][nonce(8)][maxPriority(16)][maxFee(16)][gasLimit(8)][to(20)][value(32)][dataLen(2)][data(<=128)]`. | Wired into `device_pilot.c`: decodes via `nu54_hw_v2_return_eip1559_decode`, requires `device_mode != FACTORY`, `to == registered_return_addr` (or `WonReturnVault` ERC-20 transfer selector+arg check matching `return_address`), checks `value + gasLimit * maxFee` ceiling, prompts SW1+PIN, signs EIP-1559 (`0x02`) preimage via derived HD key, returns `[0x88][v(1)][r(32)][s(32)]`. |
| **`0x89`** | `NU54_SPEND_RETURN_BTC_OP` | `[0x89][chainCode(1)][accountIdx(4)][reserved(1)][psbtLen(2)][psbt(<=1984)]`. | Wired into `device_pilot.c`: decodes via `nu54_hw_v2_return_btc_decode` with **`NU54_RETURN_BTC_PSBT_MAX = 1984u`**; enforces registered BTC return script (`0x8b`); aligns `core/src/nu54_btc.c` `supported_script` so P2WPKH (`0x00 0x14 <20B>`), P2WSH (`0x00 0x20 <32B>`), and **P2TR (`0x51 0x20 <32B>`)** are all accepted consistently for return outputs and verified change; prompts SW1+PIN and signs SegWit/Taproot return PSBT. |
| **`0x8b`** | `NU54_SPEND_SET_BTC_RETURN_OP` | `subOp=0 (QUERY)` (3B) or `subOp=1 (SET)` (`3 + len`, `len in {22,34}`). | Validates `nu54_hw_v2_btc_script_valid`: P2WPKH (`00 14` 22B), P2WSH (`00 20` 34B), P2TR (`51 20` 34B) with non-zero hash/x-only pubkey; requires SW1 confirmation on `SET`; immutable set-once in TF-M ITS `SPEND_BTC_RETURN_UID (0x5576)` until `0x8d` zeroization. |
| **`0x8c`** | `NU54_HW_TELEMETRY_OP` | `subOp=0 (SNAPSHOT)`, `1 (SUBSCRIBE)`, `3 (UNSUBSCRIBE)`. `subOp=2 (PUSH)` is device-originated. | On `SUBSCRIBE`, sets `hw_v2_telemetry_subscribed = true` and replies with 24B telemetry snapshot. Hooks `board_io.c` (SW1–SW4 edge/chord changes) and `status_led.c` (`play`, `set`, `tick` LED mask/pattern transitions) dispatch work to `device_pilot.c`, which transmits unsolicited 24B `0x8c subOp=2 (PUSH)` frames via `NU54_V2_TELEMETRY_NOTIFY (9)` (constrained strictly to `len==24, op==0x8c, subOp==2`). `SpendingDeviceV2Link` exposes `subscribeTelemetry(cb) => () => void`. |
| **`0x8d`** | `NU54_MODE_LIFECYCLE_OP` | `subOp=1..4` (see Section 2.3). | Executes factory/personal/rental mode transitions & crash-safe zeroization (`0x5575`); `app/src/main.c` invokes `nu54_hw_v2_boot_check(&hw_v2_mode, &wipe_ops)` before `pay_link_init()`/`device_pilot_init()`. Fail-closed: if `boot_check < 0` (incomplete pending wipe), BLE advertising remains disabled and fault LED latches permanently. |

#### `NU54_RETURN_BTC_PSBT_MAX` Framing Proof
`packages/protocol/c/include/nu54_transport_v2.h` defines `NU54_V2_BODY_MAX = 2048` and `nu54_transport_v2.c` consumes `BODY_HEADER = 25` bytes (`1 + 16 + 8`), leaving a hard ceiling of **`2023` bytes** per request/reply payload while keeping `CONFIG_TFM_PS_MAX_ASSET_SIZE = 2048` intact for P10 conformance. Clamping `NU54_RETURN_BTC_PSBT_MAX` from `4096u` to **`1984u`** across `packages/protocol/c/include/nu54_hw_v2.h`, `products/p01-device-firmware/core/include/nu54_btc.h`, `packages/device-sim/src/v2/wireCodec.ts`, and `products/p02-user-app/src/wallet/hwV2Wire.ts` yields `8B header + 1984B PSBT = 1992B <= 2023B` (leaving 31B margin) and prevents frame truncation / OOB rejection in live BLE+TLS transport.

### 2.3 CISO Crypto Fixes: Replay-Safe `0x8d` Preimage, Dual-Auth Wipe & Key Unification

#### 1) Replay-Safe `0x8d` Attestation Signing Preimage (Backward-Compatible 128B Wire Format)
The 128-byte wire reply layout remains **unchanged**:
- Bytes `[0..63]`: `body[64] = opcode(0x8d) | subOp(1) | deviceMode(1) | zeroizedFlag(1) | hwUid(16) | prevSeedDigest(32) | rentalGenBE(8) | fwVersionBE(4)` (preserving exact v3.0 byte offsets `[0..63]`)
- Bytes `[64..127]`: `ed25519_sig[64]`

To eliminate cross-session / stale-wipe replay (`F-07`), the signed message digest MUST mix a `32`-byte request-bound `challengeHash[32]`:
- **Preimage Layout (`NU54_MODE_ATTEST_PREIMAGE_SIZE = 120` bytes)**:
  `domain[24] ("NU54 mode attest v2\0\0\0\0\0", 24B zero-padded ASCII) || challengeHash[32] || body[64]`
- **Deterministic `challengeHash[32]` Mapping by `subOp`**:
  - `subOp = 1 (GET_MODE_ATTESTATION)`: `challengeHash = req.nonce[32]`. Remote P05/P02 attestation callers MUST supply a non-zero 32-byte random `nonce` (`34B` request); zero-filled or 2-byte requests are rejected by P05 `rental_redeem.go` and firmware remote sessions.
  - `subOp = 2 (ENTER_PERSONAL_OWNER)`: `challengeHash = req.ownerHash[32]` (`34B` request mandatory in v3.1).
  - `subOp = 3 (ENTER_RENTAL_PROVISION)`: `challengeHash = SHA-256("NU54 rental chal v2" || be64(req.rentalGen) || req.operatorPub[32])`.
  - `subOp = 4 (ZEROIZE_FACTORY_RESET)`: `challengeHash = req.wipeNonce[32]` (`32B` non-zero mandatory).

This exact 120B preimage construction MUST be implemented identically in:
1. C Core: `nu54_hw_v2_mode_attest_preimage_v2(const uint8_t attest[128], const uint8_t challenge_hash[32], uint8_t out[120])` in `products/p01-device-firmware/core/src/nu54_hw_v2.c` & `packages/protocol/c/include/nu54_hw_v2.h` (legacy 88B helper deprecated/removed cleanly from `test_mode_lifecycle.c` and updated to test the 120B preimage).
2. Simulator: `packages/device-sim/src/v2/wireCodec.ts` (`modeAttestationPreimage`) & `spendingDeviceV2.ts`.
3. Mobile Wire: `products/p02-user-app/src/wallet/hwV2Wire.ts` (`modeAttestationPreimage`, `verifyModeAttestation`).
4. Backoffice Settlement: `products/p05-operations-backoffice/internal/settlement/rental_redeem.go` (`VerifyWipeAttestation`).

#### 2) `0x8d subOp=4 (ZEROIZE_FACTORY_RESET)` Dual Authorization Matrix
`nu54_hw_v2_mode_req_decode` (`nu54_hw_v2.c`) accepts **34-byte** owner reset (`[0x8d][0x04][wipeNonce(32)]`) OR **98-byte** operator-signed reset (`[0x8d][0x04][wipeNonce(32)][operatorSig(64)]`), setting `req.has_op_sig = (len == 98)` and rejecting all zero `wipeNonce`:
- **In `RENTAL` mode (`deviceMode == 1`, `NU54_DEVICE_MODE_RENTAL`)**: **98-byte operator-signed request MANDATORY** (`req.has_op_sig == true`). Verifies Ed25519 signature under stored `operator_pub[32]` over `SHA-256("NU54 wipe rental v1\0" || hw_uid[16] || be64(rental_gen) || wipeNonce[32])` BEFORE writing wipe journal `0x5575`. Any unsigned 34B wipe attempt while in `RENTAL` mode fails closed (`RENTAL_WIPE_AUTH_REQUIRED`).
- **In `PERSONAL` mode (`deviceMode == 2`, `NU54_DEVICE_MODE_PERSONAL`)**: Owner-authenticated 34B request (`wipeNonce(32)`) is allowed ONLY AFTER local physical **SW1 hold/confirm + valid user PIN verification** (or operator-signed 98B request when paired with emergency PUK/operator recovery reset policy). Silent remote zeroize without physical presence is forbidden.
- **In `FACTORY` mode (`deviceMode == 0`)**: Rejects `subOp=4` or returns already-zeroized idempotent receipt bound to `wipeNonce` without touching hardware identity keys.

#### 3) Unifying `0x85` / `0x8d` Key Algorithm & TF-M / PSA ITS Trust Boundary
- **Unified Ed25519 Hardware Identity Slot (`PSA_KEY_ID = 0x54b1`)**:
  - Firmware provisions an immutable non-exportable **Ed25519** keypair (`PSA_KEY_TYPE_ECC_KEY_PAIR(PSA_ECC_FAMILY_TWISTED_EDWARDS)`, `255` bits, `PSA_ALG_PURE_EDDSA`, usage `SIGN_MESSAGE`, stored in TF-M ITS slot `0x54b1`) at manufacturing/first setup, distinct from legacy **P-256 `INSTALL_ID (0x54b0)`** (which remains reserved exclusively for mTLS X.509 device certs, `0x79` v1 proof, and `0x75`/`0x76` W10 rental payment review compatibility).
  - BOTH **`0x85`** (`NU54 account address v2` 203B statement trailing 64B hardware signature) and **`0x8d`** (`120B` mode/wipe attestation preimage signature) sign with **Ed25519 slot `0x54b1`** across firmware (`device_install.c`, `device_pilot.c`), `packages/device-sim` (`hdSeedEngine.ts`, `spendingDeviceV2.ts`), P02 (`hwV2Wire.ts`), and P05 (`rental_redeem.go` `ed25519.Verify`).
- **TF-M / PSA ITS Zeroization Trust Boundary**:
  - **Erased on `0x8d subOp=4` (and `0x5575` crash-safe recovery)**: `SEED_UID (0x5573)`, `ACCOUNTS_UID (0x5574)`, `SPEND_ADDRESS_UID (0x5571)`, `SPEND_RETURN_UID (0x5572)`, `SPEND_BTC_RETURN_UID (0x5576)`, `SPEND_RESET_UID (0x5570)`, `PIN_UID (0x5472)`, `PIN_RETURNED_UID (0x5473)`, `PIN_KEY (0x54a0)`, `LEGACY_KEY (0x54b2)`, plus RAM key buffers (`mbedtls_platform_zeroize`).
  - **Preserved (Immutable across Resets)**: Hardware identity keys `0x54b0` (P-256) and `0x54b1` (Ed25519), anti-rollback `hw_v2_mode` (`0x5577`: `rental_gen` monotonically non-decreasing, `prev_seed_digest`, `zeroized_flag=1`), and hardware UID.

### 2.4 V2 Hardware Simulator Bridge (`packages/device-sim/scripts/serve-v2.ts`)
Exposes deterministic `SpendingDeviceV2` over WebSocket + HTTP on **`127.0.0.1:8092`** (accessible as **`ws://10.0.2.2:8092/v2/sim`** / `http://10.0.2.2:8092` on Android Emulator and `127.0.0.1:8092` on iOS Simulator & desktop tools):

| Endpoint | Transport | Method / Protocol | Purpose & Request/Response Schema |
| :--- | :--- | :--- | :--- |
| **`/v2/sim`** | WebSocket | Binary or JSON `{type:"opcode", hex:"..."}` / `{type:"subscribeTelemetry"}` | Sends raw V2 opcode frames (`0x7f`, `0x80..0x8d`), receives V2 reply frames; streams real-time **`{type:"telemetry", frameHex, decoded}`** (24B `0x8c subOp=2`) on every SW/LED transition + **`{type:"pinPrompt", required, mode, pinWait}`** when awaiting SW1/PIN. |
| **`/healthz`** | HTTP | `GET` | `200 OK`: `{ok:true, version:"3.1", port:8092, deviceMode, hwUid}`. |
| **`/v2/sim/state`** | HTTP | `GET` | Full JSON snapshot: `status` (decoded `0x7f`), `telemetry` (`swRawMask`, `swDebouncedMask`, `swChordMask`, `ledActiveMask`, `ledPatternId`), `faultMode`, `identityPubHex`, `accounts`, `returnAddresses`. |
| **`/v2/sim/button`** | HTTP | `POST` | Body `{button: 1\|2\|3\|4, action: "press"\|"release"\|"tap"\|"chord", holdMs?: number}`. Drives physical SW1–SW4 (`SW1` approve / `SW2` cancel / `SW1+SW3` / `SW2+SW4`), emits live `0x8c` telemetry push to all WS subscribers, resolves pending approval prompts. |
| **`/v2/sim/pin`** | HTTP | `POST` | Body `{pin: string}` (`4..8` digits) -> runs board PIN check / increments `pinFailCount` (`0..10`) / triggers lockout LED & pushes updated telemetry. |
| **`/v2/sim/fault`** | HTTP | `POST` | Body `{fault: "none"\|"power_loss_during_wipe"\|"storage_refuse_erase"\|"pin_lock_trigger"}` -> configures deterministic fault injection for testing `0x5575` wipe recovery & fail-closed boot checks. |
| **`/v2/sim/opcode`** | HTTP | `POST` | Body `{hex: string}` -> executes one opcode synchronously (`200 OK {replyHex}`) for headless smoke & curl/integration tests. |

### 2.5 Simulator Telemetry Sequence & Mode/PIN State Machine

```mermaid
sequenceDiagram
    participant App as "P02 App / Emulator (BoardHardwareMirror)"
    participant Bridge as "serve-v2.ts (WS 8092/v2/sim & HTTP)"
    participant Sim as "SpendingDeviceV2 (V2 Core Sim)"
    participant User as "Tester / HTTP Trigger (/v2/sim/button)"

    App->>Bridge: "WS Connect ws://10.0.2.2:8092/v2/sim"
    App->>Bridge: "opcode 0x7f (Get Status)"
    Bridge->>Sim: "handleOpcode(0x7f)"
    Sim-->>App: "75B status (mode, pinFailCount, caps, primaryAccount)"
    App->>Bridge: "opcode 0x8c subOp=1 (SUBSCRIBE_TELEMETRY)"
    Bridge->>Sim: "handleOpcode(0x8c, SUBSCRIBE)"
    Sim-->>App: "24B 0x8c SNAPSHOT (SW=0, LED=IDLE)"

    App->>Bridge: "opcode 0x87 (WonReturnVault EIP-3009 Return)"
    Bridge->>Sim: "nu54_hw_v2_return_v2_policy_check(WonReturnVault)"
    Sim-->>Bridge: "Awaiting SW1 + PIN (LED pattern=WAITING)"
    Bridge-->>App: "WS PUSH: 0x8c subOp=2 (24B LED=WAITING)"

    User->>Bridge: "POST /v2/sim/pin {pin: '4829'}"
    Bridge->>Sim: "verifyPin(4829)"
    User->>Bridge: "POST /v2/sim/button {button: 1, action: 'tap'}"
    Bridge->>Sim: "pressSW1(confirm)"
    Sim-->>Bridge: "PUSH 0x8c (SW1=1, LED=SIGNED) + 65B EIP-3009 Sig"
    Bridge-->>App: "WS PUSH: 24B Telemetry + Reply Frame [0x87, v, r, s]"
```

```mermaid
stateDiagram-v2
    [*] --> FACTORY : "Clean manufacturing / Wipe complete"
    FACTORY --> PERSONAL : "0x8d subOp=2 with ownerHash + SW1 confirm"
    FACTORY --> RENTAL : "0x8d subOp=3 with operatorSig + monotonic rentalGen"
    PERSONAL --> WIPE_JOURNAL_PENDING : "0x8d subOp=4 with wipeNonce + SW1 + PIN (or opSig)"
    RENTAL --> WIPE_JOURNAL_PENDING : "0x8d subOp=4 with wipeNonce + mandatory operatorSig"
    WIPE_JOURNAL_PENDING --> FACTORY : "All ITS secrets erased + 0x5575 journal cleared"
    WIPE_JOURNAL_PENDING --> BOOT_FAIL_CLOSED : "Power cut or erase failure at 0x5575 check in main.c"
    BOOT_FAIL_CLOSED --> FACTORY : "Reboot nu54_hw_v2_boot_check completes erase"
    PERSONAL --> PIN_WAIT : "PIN mismatch count 1..9"
    PIN_WAIT --> PERSONAL : "Valid PIN resets fail count to 0"
    PIN_WAIT --> PIN_LOCKED : "10th consecutive wrong PIN"
    PIN_LOCKED --> WIPE_JOURNAL_PENDING : "Only return/wipe permitted until reset"
```

---

## 3. Dual-Chain Exchange Completion, P07 Finality Indexing & Rental Redeem-Wipe Hardening (`G2` & `G3`)

### 3.1 Completing Reverse Swap (`WonReturnVault.completeRedeem`) & Live EVM RPC Fixes (`G2`)
1. **Reverse Swap Finality Leg (`internal/exchange/{witness.go, relayer.go}`)**:
   - In Design v3.0, reverse orders stopped at Sepolia `WonRedeem.redeem(...)` (`state = usdc_redeemed_11155111`), never calling `WonReturnVault.completeRedeem(bytes32 redeemId, bytes32 sepoliaBlockHash, uint256 validUntil, bytes witnessSignature)` on StableNet (`8283`).
   - Add `SignRedeemCompleted(ctx, redeemID, sepoliaBlockHash, validUntil)` to `witness.go` matching the EIP-712 `RedeemCompleted` typed digest verified by `WonReturnVault.sol`.
   - Add `SubmitCompleteRedeem(ctx, redeemID, sepoliaBlockHash, validUntil, witnessSig)` to `relayer.go` returning `ErrReceiptNotFinal` until the StableNet tx mines with `status == 1`, freeing locked KRWC in `WonReturnVault` back to `WonPool` and recording `tx_hash_8283` completion metadata via `132` safe upserts.
2. **Live EVM RPC Reliability (`internal/exchange/{relayer.go, witness.go, quoter.go, reconciler.go, liquidity.go}`)**:
   - **`sendTx` Receipt Finality**: Never treat `eth_sendRawTransaction` hash return as mined finality. Poll `TransactionReceipt` up to configured timeout/attempts and return `ErrReceiptNotFinal` (HTTP `202 Accepted`) while pending instead of fabricating settlement success.
   - **Witness Missing Receipt**: In `witness.go:213-216`, distinguish `ethereum.NotFound` / nil receipt from log corruption -> return **`ErrReceiptNotFinal`** rather than `ErrReceiptMismatch`.
   - **`RPCLiquidityReader`**: Implement live RPC reader (`internal/exchange/liquidity.go`) reading `WonPool.available()` (`8283`) and `ChargeDeposit.totalHeld()` / vault USDC balance (`11155111`), and wire it in `cmd/opsd/ops_v3.go` instead of `nil`.
   - **Dynamic Contract Parameters**:
     - Read live `ChargeDeposit.deposits(id).round` (`0`..N) before signing/submitting `AttestForwardPaid` (remove hardcoded `round=0` in `relayer.go:199`).
     - Read ERC-20 `version()` (fallback `"1"`/`"2"`) dynamically for EIP-3009 forward `ChargeDeposit.depositWithAuthorization` domain separator.
   - **Multi-Deposit Coverage**: Call `WonRedeem.redeemFromMultipleDeposits(...)` when a single `origin_deposit_id` lacks full USDC capacity across deposited records.
   - **Reconciler Concurrency Fencing**: Guard periodic `reconciler.go` sweeps with PostgreSQL advisory lock / single-runner mutex so overlapping ticks never double-submit completion or refund txns.

### 3.2 P05 Additive Migration `132_design_v3_1_hardening.sql` (`G2`)
Strictly additive migration following `131_instant_tax_refund_and_ops.sql`:
1. **Drop Blocking FK on `redeem_swap_order`**: `ALTER TABLE ledger.redeem_swap_order DROP CONSTRAINT IF EXISTS ...` removing the foreign key from `origin_deposit_id` to `ledger.charge_swap_order(deposit_id)` (since pooled/multi-deposit or board-direct reverse redemptions need not map 1:1 to a single stored forward deposit row).
2. **Extend `ledger.rental_return_settlement`**:
   - `ADD COLUMN IF NOT EXISTS tx_hash_8283 text`,
   - `ADD COLUMN IF NOT EXISTS tx_hash_11155111 text`,
   - `ADD COLUMN IF NOT EXISTS open_orders integer NOT NULL DEFAULT 0`.
   - Update `upsert_rental_return_settlement` with explicit conflict-safe `tx_hash_8283 = coalesce(EXCLUDED.tx_hash_8283, ledger.rental_return_settlement.tx_hash_8283)` (and same for `tx_hash_11155111` and `redeem_id`) so partial updates never null existing chain hashes.
   - Update `upsert_redeem_swap_order` & `update_redeem_swap_state` similarly (`coalesce` on tx hashes and `origin_deposit_id`).
3. **Tax-Aware `ledger.customer_hold_check` Overloading / Hardening**:
   - Create tax-aware `ledger.customer_hold_check(..., instant_tax_refund boolean DEFAULT false)` (or inspect `instant_tax_refund_policy` + menu VAT eligibility inside updated `customer_hold_check` signature preserving 7-arg positional callers via overloaded helper) so customer balance hold checks validate against `net_payable_amount` when tourist tax-free deduction applies rather than over-blocking on gross price.
4. **Privilege Separation Tightening (`REVOKE` / `GRANT EXECUTE`)**:
   - Explicitly `REVOKE EXECUTE` on exchange swap mutation/state-transition/relayer functions (`upsert_charge_swap_order`, `update_charge_swap_state`, `upsert_redeem_swap_order`, `update_redeem_swap_state`, `upsert_rental_return_settlement`, `trip_exchange_circuit_breaker`, `reset_exchange_circuit_breaker`) from `nu54_p05_commerce` and `PUBLIC`; grant strictly to `nu54_p05_settlement` / `nu54_p05_ops` while keeping customer read/instant-tax-calculation functions properly scoped.

### 3.3 Fail-Closed `RentalRedeemOrchestrator` (`G3`)
1. **`cmd/opsd/ops_v3.go` Wiring (`G2`)**: Wire concrete Postgres/RPC implementations of `OpenOrders` (counting active open orders for `boardAddr`), `Balances` (querying KRWC balance on `8283`), and `DeviceKeys` (resolving provisioned Ed25519 32B public keys by `(branchID, deviceID)` / `hwUid`) into `RentalRedeemOrchestrator`. Zero fields left `nil` in production startup.
2. **`products/p05-operations-backoffice/internal/settlement/rental_redeem.go` (`G3`)**:
   - **No Silent Bypass**: Replace `if len(devicePubKey) == ed25519.PublicKeySize` with fail-closed validation: if `o.DeviceKeys == nil || len(devicePubKey) != ed25519.PublicKeySize`, return `ErrInvalidWipeAttestation` (dev mode MUST pass explicit configured test Ed25519 keys via `DeviceKeys` rather than `nil`).
   - **Replay-Safe Attestation Verification**: Parse 128B attestation (`body[64] || sig[64]`), enforce non-zero 32B `req.WipeNonce`, construct the **120B Design v3.1 preimage** (`"NU54 mode attest v2\0\0\0\0\0" || wipeNonce[32] || body[64]`), and verify Ed25519 signature + `deviceMode == FACTORY (0)` + `zeroizedFlag == true` + `prevSeedDigest != 0` when wallet was active.
   - **Complete Reverse Leg**: Drive `InitiateReverse -> SignRedeemCompleted -> SubmitCompleteRedeem` through `tx_hash_8283` and `tx_hash_11155111` persistence before closing `rental_return_settlement` as `wiped_factory` / `closed`.

### 3.4 P07 Dual-Chain Finality Indexing `023_charge_exchange_dual_chain.sql` (`G3`)
1. **Per-Chain Finality Decoupling**:
   - Design v3.0 `022_charge_exchange_index.sql` joined `chainview.generation` (`finalized_height`) across BOTH `8283` and `11155111`, stalling visibility whenever Sepolia block heights (`7_000_000+`) and StableNet block heights (`26_000_000+` or Anvil `10+`) diverged.
   - Additive migration **`023_charge_exchange_dual_chain.sql`** introduces:
     - `chainview.chain_watermark (chain_id bigint PRIMARY KEY, rpc_tag text NOT NULL, finalized_height bigint NOT NULL CHECK (finalized_height >= 0), finalized_hash text NOT NULL, updated_at timestamptz NOT NULL DEFAULT now())`
     - `chainview.upsert_chain_watermark(chain_id_, rpc_tag_, finalized_height_, finalized_hash_)`
     - Updated views / `finalized_charge_exchange(...)` RPCs filtering **`8283` deposits/events by `chain_watermark(8283).finalized_height` and `11155111` deposits/redeems by `chain_watermark(11155111).finalized_height`**!
2. **Beneficiary Filter Fix & Auto-Bootstrapping**:
   - Add explicit `beneficiary_addr` column/index propagation in `023` & `internal/chainview/public_charge.go` so `?beneficiary=` filters strictly on **`beneficiary_addr`**, while `?payer=` filters on `payer_addr` (eliminating `beneficiary_addr = f.Payer` confusion).
   - Update `products/p07-indexer/cmd/indexer/exchange.go` & `main.go` to auto-bootstrap exchange stream profiles from `P07_EXCHANGE_8283_RPC` + `P07_EXCHANGE_11155111_RPC` (plus `ChargeDeposit`, `WonPool`, `WonReturnVault`, `WonRedeem` addresses) without requiring manual pre-seeded DB streams.
   - Add configurable **`P07_CORS_ORIGIN`** middleware on P07 public explorer server so `P05/web` (`:5173`) queries `GET /v2/explorer/exchange` cleanly in browser/Chrome CDP.

### 3.5 Complete Dual-Chain + OrderEscrow + `0x8d` Redeem-Wipe Sequence

```mermaid
sequenceDiagram
    participant App as "P02 App / Board"
    participant P05 as "P05 opsd (Exchange + Commerce + RentalRedeem)"
    participant SEP as "Chain 11155111 (ChargeDeposit + WonRedeem)"
    participant STB as "Chain 8283 (WonPool + WonReturnVault + OrderEscrow)"
    participant IDX as "P07 Indexer (Dual-Chain Watermarks)"

    Note over App,SEP: "1. Forward Charge (USDC 11155111 -> KRWC 8283)"
    App->>P05: "POST /v2/exchange/forward/quote"
    P05-->>App: "Quoter EIP-712 Quote (dynamic round)"
    App->>SEP: "ChargeDeposit.depositWithAuthorization (EIP-3009)"
    IDX->>SEP: "Observe Deposited + advance chain_watermark(11155111)"
    P05->>STB: "Relayer.PayForward -> WonPool pays KRWC to Board"
    P05->>SEP: "Witness signs + Relayer submits ChargeDeposit.complete (poll receipt)"

    Note over App,STB: "2. Instant Tax-Free OrderEscrow Checkout (8283)"
    App->>P05: "Reserve + Checkout (touristTaxRefund, netPayable = gross - VAT)"
    App->>STB: "Sign OrderEscrow lock for netPayable KRWC"
    App->>P05: "Buyer confirms delivery -> Escrow release settled"

    Note over App,IDX: "3. Reverse Return + CompleteRedeem + 0x8d Wipe"
    App->>P05: "POST /v2/operations/rental/{b}/{d}/redeem-wipe (tx + wipeNonce + 0x8d Attest)"
    P05->>P05: "Check OpenOrders == 0 + Verify 120B v2 Ed25519 Wipe Attest (Fail-Closed)"
    App->>STB: "Board 0x87 -> WonReturnVault locks residual KRWC (redeemId)"
    P05->>SEP: "WonRedeem.redeem / redeemFromMultipleDeposits -> USDC to Beneficiary (receipt final)"
    P05->>STB: "Witness SignRedeemCompleted + Relayer SubmitCompleteRedeem -> WonReturnVault.completeRedeem"
    IDX->>SEP: "Index USDC Redeemed (11155111)"
    IDX->>STB: "Index ReturnCompleted -> Pool Reclaimed (8283)"
    P05-->>App: "HTTP 200 (state=wiped_factory, txHash8283, txHash11155111, redeemId)"
```

---

## 4. Unified P09 ↔ P05 Bi-Directional Concierge Escalation & Local Dev Parity (`G2` & `G4`)

### 4.1 Canonical HMAC-SHA256 Wire & Key Contract (`P09 -> P05` & `P05 -> P09`)
1. **Mandatory Signature Headers (Zero Replay Bypass)**:
   - `X-NU54-Timestamp`: Unix epoch seconds in ASCII decimal. **MANDATORY** on every request (reject missing, non-numeric, zero, or `|now - ts| > 300s` with HTTP `401` on P05 `support_ops.go`!).
   - `X-NU54-Signature`: `sha256=<lowercase_64_hex>` computed via HMAC-SHA256 over **`"<unixTimestamp>.<rawBody>"`** (`fmt.Sprintf("%s.%s", ts, rawBody)` matching P05 `support_ops.go` AND updating P09 `concierge.go:173` from `"\n"` to `"."`!).
   - For `GET` requests (e.g., operator reply sync), `<rawBody>` is `""`, so HMAC input is `"<unixTimestamp>."`.
2. **Consistent Shared Secret Loader (`P05` & `P09`)**:
   - Both `products/p05-operations-backoffice/internal/commerce/support_ops.go` and `products/p09-travel-ai/internal/records/concierge.go` load `P05_INTERNAL_HMAC_KEY` / `P09_P05_HMAC_KEY` using the identical helper: if prefixed with `base64:`, decode base64 bytes (must be `>= 32B`); otherwise use raw UTF-8 bytes (`>= 32B` required in non-dev mode).

### 4.2 Unified JSON Schemas (`POST /v2/internal/support/escalate` & Reply Pull)
- **P09 -> P05 Escalation (`POST /v2/internal/support/escalate`)**:
  P05 keeps strict `DisallowUnknownFields()` and accepts the exact canonical envelope produced by P09 `concierge.go`:
  ```json
  {
    "escalationRef": "uuid-v4",
    "sourceProduct": "p09",
    "branchId": "optional-branch-slug-or-uuid",
    "saleId": "optional-uuid",
    "bookingRef": "optional-uuid",
    "boardAddr": "optional-0x-40hex",
    "subjectAlias": "anon-subject-ref",
    "category": "order_delay|pickup_missed|escrow_dispute|tax_refund|board_pin_lock|swap_stuck|general",
    "severity": "low|medium|high|critical",
    "message": "PII-scrubbed user message (<= 2000 chars)",
    "summary": "PII-scrubbed escalation summary (<= 500 chars)",
    "contextSnapshot": {
      "sessionId": "uuid-v4",
      "placeId": "string",
      "orderRef": "string",
      "resolutionPlaybook": "string",
      "preferredLang": "ko|en",
      "recentMessages": [],
      "createdAt": "2026-12-03T00:00:00Z"
    }
  }
  ```
  - Validate `bookingRef` as strict UUID (`""` or RFC-4122 UUID) on BOTH P09 insert and P05 accept (`uuid.Parse`).
  - Both `req.Message`, `req.Title`, and `req.Summary` MUST pass `scrubConciergePII(...)` before persisting to PostgreSQL or queuing into `escalation_outbox`.
- **P05 -> P09 Operator Reply Pull (`GET /v2/internal/support/tickets/{id}/messages`)**:
  - New HMAC-protected P05 internal endpoint (`support_ops.go` + `ops_v3.go` + `devmode.go`) returning JSON `{ticketId, status, messages: [{id, senderRole: "operator"|"system", body, createdAt}]}`.
  - P09 `recordsd` runs a background goroutine alongside the outbox dispatcher polling open escalated tickets on interval (`5s` prod / `1s` dev) and appending deduplicated operator messages into the user's P09 concierge session (`save_concierge_reply`) so `TravelConciergeScreen` displays live P05 staff responses.

### 4.3 P09 Additive Migration `021_concierge_worker_and_recap.sql` & Fence Fix (`G4`)
1. **Outbox Worker & Reply Persistence**:
   - `GRANT EXECUTE` on `travel_private.pending_concierge_escalations(...)`, `travel_private.mark_concierge_escalation(...)`, and `travel_private.append_concierge_operator_message(uuid, uuid, text, text, timestamptz)` to P09 worker/service roles (`nu54_p09_worker` / `nu54_p09_records`).
   - Add unique index on `(session_id, external_message_id)` so operator reply sync is strictly idempotent.
2. **Fix `travel_private.latest_trip_recap(uuid)` Return Columns**:
   - Extend `latest_trip_recap(subject_ uuid)` (preserving table integrity) or replace view/function signature to include **`consent_purpose text`** and **`top_mood text`** matching `memories.go:645-653` SQL scan + `TripRecap` DTO!
3. **P09 Object Fence Hardening (`restore.go`, `erasure.go`)**:
   - Expand `Fence.valid()` in `products/p09-travel-ai/internal/records/restore.go` from only legacy scopes to include **`"profile"`, `"concierge"`, `"memory"`, `"recap"`**.
   - Update `travel_private.pending_erasure_targets()` / `erasure.go` cleanup paths so selective erasure removes scoped rows cleanly across profile, concierge sessions/messages/outbox, memories, and trip recaps.

### 4.4 Fail-Closed Local Dev Parity (`opsd --dev` & `recordsd --dev`)
- **P05 `cmd/opsd/devmode.go` (`--dev` / `P05_DEV_MODE=1`, loopback `127.0.0.1:8090`)**:
  - Startup refuses to boot (`log.Fatal`) if ANY non-loopback listen address or ANY production PostgreSQL DSN env (`DATABASE_URL`, `P05_DATABASE_URL`, `PGHOST`, `PGDSN`) is present!
  - Full route parity for P05 Web (`SupportQueue`, `ExchangeOps`, `RentalReturnConsole`, `StoreState` instant tax-free/cancel, `Finance`, `Payout`, `DeploymentConsole`, `Experience`, `StorePage`) + `/v2/internal/support/escalate` + `/v2/internal/support/tickets/{id}/messages` (with real HMAC enforcement using `P05_INTERNAL_HMAC_KEY`!).
- **P09 `cmd/recordsd/devmode.go` (`--dev` / `P09_DEV_MODE=1`, loopback `127.0.0.1:8091`)**:
  - Fails closed if non-loopback bind or ANY prod DB DSN (`P09_DATABASE_URL`, `DATABASE_URL`) is set.
  - Exposes all 12 P09 v3 routes + auth grants on loopback (`127.0.0.1:8091`), wires live background outbox dispatch worker & reply sync targeting `P05_OPS_INTERNAL_URL` (`http://127.0.0.1:8090`), sharing in-memory state cleanly for Chrome CDP & mobile E2E testing.

### 4.5 Bi-Directional P09 ↔ P05 Concierge Sequence

```mermaid
sequenceDiagram
    participant P02 as "P02 TravelConciergeScreen"
    participant P09 as "P09 recordsd (Worker + Memory/PG)"
    participant P05 as "P05 opsd (SupportOps)"
    participant Web as "P05 Ops Web (SupportQueue)"

    P02->>P09: "POST /v1/private/concierge/escalate {sessionId, title, message, bookingRef}"
    P09->>P09: "scrubConciergePII(title, message) + insert outbox row (state=pending)"
    P09-->>P02: "200 OK (escalationRef, state=queued)"

    loop "Outbox Worker (5s prod / 1s dev)"
        P09->>P05: "POST /v2/internal/support/escalate (X-NU54-Timestamp, X-NU54-Signature: sha256=HMAC(ts.body))"
        P05->>P05: "Verify |now-ts| <= 300s & HMAC & UUID bookingRef"
        P05-->>P09: "200 OK {ticketId, status: 'open'}"
        P09->>P09: "Mark outbox dispatched + store p05TicketId"
    end

    Web->>P05: "Staff opens ticket + posts operator reply (SupportQueue)"
    P05->>P05: "Persist reply message on ticket"

    loop "Reply Sync Poller"
        P09->>P05: "GET /v2/internal/support/tickets/{id}/messages (HMAC X-NU54-Timestamp.)"
        P05-->>P09: "200 OK {messages: [{senderRole: 'operator', body}]}"
        P09->>P09: "Idempotent insert append_concierge_operator_message"
    end

    P02->>P09: "GET /v1/private/concierge/sessions/{id}"
    P09-->>P02: "200 OK (transcript includes P05 operator reply)"
```

---

## 5. End-to-End Instant Tax-Free Checkout, P04 Kiosk, P05 Ops Web & P02 Super-App Wiring (`G2`, `G5`, `G6`)

### 5.1 Shared TS & Native HTTP Allowlist (`G5`)
1. **`packages/protocol/ts/src/commerce-v2.ts`**:
   - Update `CommerceClient.reserve(cart, asset, idempotencyKey, options?: { touristTaxRefund?: TouristTaxDeclaration })` to serialize `touristTaxRefund` into the request body and return `{ resultRef: string; taxBreakdown?: TaxBreakdownJSON }` (or expose `reserveWithTax` preserving backwards compatibility with existing `reserve()` string callers).
   - Ensure `CommerceOrder` / `status()` parses & retains `taxBreakdown` and `escrowSettlement` state cleanly.
2. **Native HTTP Allowlists (`CommerceHttp.kt` & `CommerceHttp.h`)**:
   - Add **`"PUT"`** to allowed HTTP methods alongside `GET` / `POST`.
   - Allow **`404`** JSON error payloads to surface structured `NOT_FOUND` cleanly rather than throwing generic HTTP transport errors on uninitialized profiles/recaps.
   - Register all **12 P09 Travel v3 paths** in `ALLOWED_PATHS` (`CommerceHttp.kt` + `CommerceHttp.h`):
     1. `/v1/private/profile` (`GET`, `PUT`)
     2. `/v1/private/recommendations/hybrid` (`POST`)
     3. `/v1/private/places/nearby` (`POST`)
     4. `/v1/private/concierge/sessions` (`POST`)
     5. `/v1/private/concierge/sessions/{id}` (`GET`)
     6. `/v1/private/concierge/messages` (`POST`)
     7. `/v1/private/concierge/escalate` (`POST`)
     8. `/v1/private/memories` (`GET`, `POST`)
     9. `/v1/private/recap/generate` (`POST`)
     10. `/v1/private/recap` (`GET`)
     11. `/v1/private/consents` (`GET`, `POST` — ensure query-free strict prefix match)
     12. `/v1/private/erasure` / `/v1/private/erasure/{id}` (`GET`, `POST`)

### 5.2 P04 Kiosk & P05 Operations Web Fixes (`G5`)
- **P04 `products/p04-merchant-kiosk/src/kiosk/MerchantScreen.tsx` & `ReceiptPrint.tsx`**:
  - Pass `taxDeclaration` from `pendingOrderTaxRef.current` directly inside `reconcile` (`inbox.dispatch(...) -> client.reserveWithTax(cart, asset, requestKey, taxDeclaration)`), removing the drop before RPC dispatch!
  - Render authoritative server-returned `sale.taxBreakdown` in the kiosk order review/confirmation UI.
  - Pass `taxSummary={submittedTaxSummary ?? toReceiptTaxSummaryFromOrder(sale)}` to `<ReceiptPrint />` so printed/digital customer & merchant receipts show VAT & Tax-Free net deduction accurately.
- **P05 Web (`products/p05-operations-backoffice/web/src/`)**:
  - Replace all raw `fetch(` calls with `apiFetch(...)` in `ExchangeOps.tsx`, `DeploymentConsole.tsx`, `Experience.tsx`, `Finance.tsx`, `Payout.tsx`, and `StorePage.tsx` (enforcing `apiBase` / credentials / error normalization uniformly).
  - Fix `StoreState.tsx` order-cancel callback (`find(String(order.number), true)` -> return the freshly fetched state/order rather than stale closure `state`, ensuring instant UI state sync after refund cancellation).
  - Update `api.ts` `getExplorerBase()` to fall back cleanly to `"http://127.0.0.1:8081"` when no `?explorer=` query or `VITE_EXPLORER_BASE` is set, matching P07 default port `:8081`.

### 5.3 P02 Tourist Mobile App End-to-End Wiring (`G6`)
1. **Checkout, Receipt & Escrow (`CustomerOrders.tsx`, `OpenOrders.tsx`, `OrderPayment.tsx`)**:
   - `CustomerOrders.tsx`: Wire Tourist Tax-Free declaration state into `reserve()` + `reconcile()`, hydrate `taxBreakdown` returned by `opsd`, preserve on local `OpenOrder` records.
   - `OpenOrders.tsx`: Render instant Tax-Free net paid amount + itemized deduction lines (`grossTotal`, `vatAmount`, `taxRefundDeduction`, `netPayable`) instead of gross sum mismatch!
   - `OrderPayment.tsx`: Wire both `confirm.taxBreakdown` and `done.taxBreakdown` + `done.escrowSettlement` (`stage: 'delivered' -> 'released'`) triggering instant buyer receipt confirmation CTA (`confirmReceipt`) against P05 `order.confirm` / `OrderEscrow`.
2. **Board Wallet, Live Simulator & Cross-Chain Life (`simV2Bridge.ts`, `boardLink.ts`, `BoardHardwareMirror.tsx`, `BoardLife.tsx`, `ChargeSwapScreen.tsx`, `TripEndReturnScreen.tsx`)**:
   - Add `products/p02-user-app/src/wallet/simV2Bridge.ts` implementing the `BoardLinkSession` / `HwV2LinkSession` adapter over WebSocket (`ws://10.0.2.2:8092/v2/sim` on Android Emulator / `ws://127.0.0.1:8092/v2/sim` on iOS/dev) + HTTP trigger helpers, wired into `boardLink.ts` under dev sim discovery.
   - `BoardLife.tsx` (`HwMirrorPage`): Subscribe live to `session.subscribeTelemetry(...)` on mount so `BoardHardwareMirror` updates 4-SW & 4-LED states instantaneously without manual polling.
   - `ChargeSwapLifePage`: Replace the unconditional throwing placeholder signer with real dev-mode/Anvil or wallet EIP-3009 forward `ChargeDeposit` authorization signer (`testUSDC` signer or connected Sepolia signer provider) + `opsd` Exchange endpoint config (`:8090`).
   - `TripReturnLifePage`: Add active board selector when multiple found/cached boards exist, wire real `POST /v2/operations/rental/{branch}/{device}/redeem-wipe` (or return-status coordination) with non-zero `wipeNonce`, and pass live `onOpenRecap={() => navigation.openTravelMemoriesRecap()}` prop to `TripEndReturnScreen`.
3. **Travel AI Concierge, Profile & Memories (`TravelHome.tsx`, `TravelProfileScreen.tsx`, `TravelConciergeScreen.tsx`, `TravelMemoriesScreen.tsx`, `travelV3Client.ts`)**:
   - Consent discovery banner + inline grant flow in `TravelProfileScreen` & `TravelMemoriesScreen` when `/v1/private/consents` shows missing `recommendation` / `concierge` / `memories` consent revision (`HTTP 403/404`).
   - Deduplicate `tel:` links cleanly & harden `onNavigate` route dispatch (`TravelConciergeScreen.tsx` -> `TravelHome.tsx`) covering map selection, checkout/tax-free branch, and memories recap.
   - Replace floating-point currency math in `travelV3Client.ts` (`Math.trunc(amount)`) and `TravelHome` with strict integer/`BigInt` guards accepting string units without `MAX_SAFE_INTEGER` truncation.
   - Populate live `taxFreeBranches` set from public shop discovery/recommendation payloads so `TravelMap` renders `즉시 Tax-Free` badges accurately.

### 5.4 Additive v3.1 Database Extensions ERD

```mermaid
erDiagram
    RENTAL_RETURN_SETTLEMENT ||--o| REDEEM_SWAP_ORDER : "redeem_id optional FK"
    CHARGE_WATERMARK ||--o{ INDEXED_CHARGE_EVENT : "finality per chain_id"
    CONCIERGE_SESSION ||--o{ CONCIERGE_OUTBOX : "dispatches HMAC"
    CONCIERGE_SESSION ||--o{ CONCIERGE_MESSAGE : "stores user and P05 operator replies"

    RENTAL_RETURN_SETTLEMENT {
        text branch_id PK
        text device_id PK
        bigint generation
        text state
        text tx_hash_8283 "ADDED v3.1 (132)"
        text tx_hash_11155111 "ADDED v3.1 (132)"
        integer open_orders "ADDED v3.1 (132)"
        text redeem_id
    }
    REDEEM_SWAP_ORDER {
        text redeem_id PK
        text origin_deposit_id "FK dropped in 132"
        text board_addr
        text beneficiary_addr
        text state
    }
    CHAIN_WATERMARK {
        bigint chain_id PK "ADDED v3.1 (023)"
        text rpc_tag
        bigint finalized_height
        text finalized_hash
        timestamptz updated_at
    }
    INDEXED_CHARGE_EVENT {
        bigint chain_id PK "8283 or 11155111"
        text tx_hash PK
        integer log_index PK
        text beneficiary_addr "Fixed filter (023)"
        bigint block_height
    }
    CONCIERGE_OUTBOX {
        uuid id PK
        uuid session_id FK
        text p05_ticket_id
        text state
    }
    TRIP_RECAP_VIEW {
        uuid id PK
        text consent_purpose "ADDED v3.1 (021)"
        text top_mood "ADDED v3.1 (021)"
        bigint total_spent_won
        bigint total_tax_saved_won
    }
```

---

## 6. CISO STRIDE Gap-Closure Threat Model

| Finding / Threat | STRIDE | Vulnerable Asset (v3.0) | Attack Scenario | Concrete Design v3.1 Control & Enforcement |
| :--- | :---: | :--- | :--- | :--- |
| **`F-07`** `0x8d` Attestation Replay | **Spoofing / Repudiation** | `nu54_hw_v2.c`, `wireCodec.ts`, `hwV2Wire.ts`, `rental_redeem.go` | Attacker captures a past valid `0x8d` FACTORY attestation from session `t0` and replays it at `t1` to falsely prove device zeroization (`rental_redeem.go`). | `120B` domain+challenge preimage mixes caller's fresh 32B `challengeHash` (`wipeNonce` / `nonce` / `ownerHash` / `rentalChallenge`) into Ed25519 signature while keeping 128B wire layout. Verified identically in C, TS, and Go. |
| **`F-08`** Weak Wipe Auth, Boot Bypass & `0x85`/`0x8d` Algo Split | **EoP / Tampering** | `device_pilot.c`, `main.c`, `device_install.c`, `nu54_hw_v2.c` | (1) Remote unsigned `34B` `0x8d` wipe attempts to wipe `RENTAL` board without operator approval; (2) Power cut during erase boots unlocked wallet; (3) `0x85` signs P-256 while `0x8d`/P05 verify Ed25519. | (1) `RENTAL` mode requires 98B `wipeNonce \|\| operatorSig` over domain-separated SHA-256; `PERSONAL` requires SW1+PIN; (2) `main.c` runs `nu54_hw_v2_boot_check` (`0x5575`) fail-closed before BLE init; (3) Unify `0x85` & `0x8d` onto TF-M ITS Ed25519 key slot `0x54b1`. |
| **`F-15`** Framing Overflow & Cross-Chain Desync | **DoS / Integrity** | `nu54_hw_v2.h`, `nu54_btc.c`, `022_charge_exchange_index.sql`, `relayer.go` | Oversized 4096B PSBT corrupts/aborts 2048B TLS frames; `0x89` rejects P2TR registered via `0x8b`; unmined tx hashes close swaps prematurely; single-chain finality height stalls dual-chain explorer. | Clamp `NU54_RETURN_BTC_PSBT_MAX=1984u`; align `nu54_btc.c` P2WPKH/P2WSH/P2TR; require mined receipts (`ErrReceiptNotFinal` HTTP 202); submit `WonReturnVault.completeRedeem`; P07 `023` per-chain watermarks. |
| **HMAC Replay & Dev Fail-Open** | **Spoofing / EoP** | `support_ops.go`, `concierge.go`, `devmode.go` | Empty `X-NU54-Timestamp` allowed captured `POST /v2/internal/support/escalate` replay indefinitely; mismatched `"."` vs `"\n"` broke prod auth; dev flags risky if prod DSNs present. | Mandatory `X-NU54-Timestamp` (`\|now-ts\| <= 300s`), unified `"<ts>.<body>"` HMAC-SHA256, consistent secret loader (`utf8`/`base64:`), and `--dev` startup hard-abort if any prod DB DSN env var or non-loopback address is configured. |
| **Nil `DeviceKeys` Wipe Bypass** | **Repudiation / EoP** | `ops_v3.go`, `rental_redeem.go:89-93` | Leaving `DeviceKeys` nil skipped `ed25519.Verify` silently, allowing unsigned/forged attestations to close rental settlements and unlock USDC redemptions. | Fail closed in `rental_redeem.go` (`len(devicePubKey) != 32` -> `ErrInvalidWipeAttestation`); wire concrete `OpenOrders`, `Balances`, `DeviceKeys` in `ops_v3.go`. |
| **Over-Broad SQL `GRANT EXECUTE`** | **EoP** | `131_instant_tax_refund_and_ops.sql` | `nu54_p05_commerce` held `EXECUTE` rights on privileged swap/settlement state transition & circuit-breaker SQL functions; `customer_hold_check` diverged from tax-free net amount. | Migration `132` executes strict `REVOKE EXECUTE` from `nu54_p05_commerce` and `PUBLIC`, scoping settlement mutations to `nu54_p05_settlement`/`ops` + tax-aware `customer_hold_check`. |
| **Unscrubbed Concierge `req.Title`** | **Information Disclosure** | `concierge.go` | Passport numbers, card PANs, or phone numbers typed into concierge `title` bypassed `scrubConciergePII` and persisted into DB & P05 support tickets. | Apply `scrubConciergePII` deterministically to `req.Title`, `req.Message`, and `summary` before SQL persistence and outbox dispatch. |
| **P09 Object Fence Bypass** | **Tampering / Info Disclosure** | `restore.go`, `erasure.go` | Missing `'profile'`, `'concierge'`, `'memory'`, `'recap'` cases in `Fence.valid()` allowed restore/erasure operations to leave residual personal travel records accessible. | Expand `Fence.valid()` + `erasure.go` + migration `021` target checks across all 4 v3 data domains (`profile`, `concierge`, `memory`, `recap`). |

---

## 7. Zero-Overlap Parallel Implementation Matrix (`G1`–`G6`)

> [!IMPORTANT]
> Every Neon implementer (`G1`–`G6`) owns a **strictly disjoint set of files**. Zero files appear in two teams.
> **`products/p10-platform/database/field-purpose.json`** is **EXCLUDED** from `G1`–`G6` and reserved strictly for the **Final Coordinator Sync Step** after `G2`, `G3`, and `G4` merge migrations `132`, `023`, and `021`.

| Team | Domain Scope | Exclusive Disjoint File Ownership | Frozen Contracts Consumed (Read-Only) |
| :---: | :--- | :--- | :--- |
| **`G1`** | Firmware, C Protocol Core & V2 Hardware Simulator Bridge | `packages/protocol/c/include/nu54_hw_v2.h`, `packages/protocol/c/include/nu54_transport_v2.h`, `packages/protocol/c/test/test_transport_v2.c`, `products/p01-device-firmware/core/include/{nu54_hw_v2.h, nu54_btc.h}`, `products/p01-device-firmware/core/src/{nu54_hw_v2.c, nu54_btc.c, nu54_spending.c}`, `products/p01-device-firmware/app/{Kconfig, CMakeLists.txt, spending.conf}`, `products/p01-device-firmware/app/src/{main.c, board_io.h, board_io.c, status_led.h, status_led.c, device_recovery_pin.h, device_recovery_pin.c, device_install.h, device_install.c, device_spending.h, device_spending.c, device_pilot.c}`, `products/p01-device-firmware/test/{test_mode_lifecycle.c, test_spending_v2_return.c}`, `packages/device-sim/{package.json, src/v2/wireCodec.ts, src/v2/hdSeedEngine.ts, src/v2/spendingDeviceV2.ts, scripts/serve-v2.ts, test/spendingDeviceV2.test.ts, test/serveV2.test.ts}` | `nu54_transport_v2.c` (`2023B` ceiling), `deployments/8283-v2.json` |
| **`G2`** | P05 Exchange Completion, Support Ops HMAC, Migration `132` & `opsd --dev` | `products/p05-operations-backoffice/internal/exchange/{quoter.go, rate_provider.go, witness.go, relayer.go, reconciler.go, store.go, http.go, liquidity.go, exchange_test.go}`, `products/p05-operations-backoffice/internal/commerce/{support_ops.go, support_ops_test.go, customer_funds.go, http.go, store.go, tax_refund.go, tax_refund_test.go}`, `products/p05-operations-backoffice/internal/store/migrations/132_design_v3_1_hardening.sql`, `products/p05-operations-backoffice/cmd/opsd/{main.go, ops_v3.go, devmode.go}` | `WonReturnVault.sol`, `WonRedeem.sol`, `ChargeDeposit.sol`, G3's `settlement` interfaces |
| **`G3`** | P05 `RentalRedeemOrchestrator` & P07 Dual-Chain Exchange Indexer | `products/p05-operations-backoffice/internal/settlement/{rental_redeem.go, rental_redeem_test.go}`, `products/p07-indexer/migrations/023_charge_exchange_dual_chain.sql`, `products/p07-indexer/cmd/indexer/{main.go, exchange.go}`, `products/p07-indexer/internal/chainview/{charge_exchange.go, public_charge.go, public.go, explorer.go, charge_exchange_test.go}` | `120B` `0x8d` v2 preimage spec (§2.3), `P07_CORS_ORIGIN`, `WonReturnVault` ABI |
| **`G4`** | P09 Travel Concierge Outbox Worker, Migration `021`, Fences & `recordsd --dev` | `products/p09-travel-ai/migrations/021_concierge_worker_and_recap.sql`, `products/p09-travel-ai/internal/records/{concierge.go, memories.go, erasure.go, restore.go, concierge_test.go, memories_test.go}`, `products/p09-travel-ai/cmd/recordsd/{main.go, devmode.go}` | Canonical HMAC `"<ts>.<body>"` & escalation JSON (§4.1–§4.2) |
| **`G5`** | Shared `@nu54/protocol` TS/Native Allowlist, P04 Kiosk & P05 Ops Web | `packages/protocol/ts/src/commerce-v2.ts`, `packages/protocol/ts/test/commerce-v2.test.ts`, `packages/protocol/platform/android/com/nu54/protocol/CommerceHttp.kt`, `packages/protocol/platform/ios/CommerceHttp.h`, `products/p04-merchant-kiosk/src/kiosk/{MerchantScreen.tsx, ReceiptPrint.tsx}`, `products/p04-merchant-kiosk/test/kioskTaxFreeReconcile.test.tsx`, `products/p05-operations-backoffice/web/src/{api.ts, App.tsx, StoreState.tsx, ExchangeOps.tsx, DeploymentConsole.tsx, Experience.tsx, Finance.tsx, Payout.tsx, StorePage.tsx, RentalReturnConsole.tsx, SupportQueue.tsx}` | `opsd` `/v2/*` routes, `recordsd` 12 v3 routes, P07 `:8081` explorer API |
| **`G6`** | P02 Tourist Mobile App Super-App Integration & V2 Sim Client | `products/p02-user-app/src/wallet/{hwV2Wire.ts, boardLink.ts, simV2Bridge.ts, BoardHardwareMirror.tsx, BoardLife.tsx, ChargeSwapScreen.tsx, TripEndReturnScreen.tsx}`, `products/p02-user-app/src/merchant/{CustomerOrders.tsx, OpenOrders.tsx, OrderPayment.tsx}`, `products/p02-user-app/src/travel/{TravelHome.tsx, TravelProfileScreen.tsx, TravelConciergeScreen.tsx, TravelMemoriesScreen.tsx, travelV3Client.ts}`, `products/p02-user-app/test/{taxFreeCheckout.test.tsx, travelConciergeAndMemories.test.tsx, boardLifeV3.test.tsx}` | `serve-v2.ts` WS/HTTP contract (§2.4), `commerce-v2.ts` `touristTaxRefund`, §2.3 preimage |
| **Coordinator** | Final Field-Purpose Governance Sync (Runs **after** G2/G3/G4 merge) | `products/p10-platform/database/field-purpose.json` | Final columns introduced by `132`, `023`, `021` |

---

## 8. Hydrogen-Tier Independent Verification Matrix

Every implementation wave MUST clear all 5 independent verification tiers in exact order.

| Tier | Scope | Exact Executable Verification Commands | Pass Criteria |
| :---: | :--- | :--- | :--- |
| **Tier 1** | Firmware CMake/CTest + Device-Sim V2 + Live `serve-v2.ts` Smoke | 1. `cmake -S packages/protocol/c/test -B build/c && cmake --build build/c && ctest --test-dir build/c --output-on-failure`<br>2. `make -C products/p01-device-firmware test`<br>3. `pnpm --filter @nu54/device-sim run typecheck && pnpm --filter @nu54/device-sim test`<br>4. Start `node --experimental-strip-types packages/device-sim/scripts/serve-v2.ts` + smoke script hitting `GET /healthz`, `GET /v2/sim/state`, `POST /v2/sim/opcode` (`0x7f` zero primaryAccount in `FACTORY`, `0x8d` 120B v2 attest), WS `/v2/sim` live `0x8c` telemetry on `POST /v2/sim/button`. | 100% CTests pass (`test_mode_lifecycle`, `test_spending_v2_return`, `test_transport_v2`); zero type errors; `serve-v2.ts` pushes 24B `0x8c subOp=2` frames over WS within 200ms of button/PIN mutations. |
| **Tier 2** | Foundry + Live Dual-Anvil (`11155111` + `8283`) + Live P07 Indexer | 1. `make -C products/p06-stablenet-contracts test`<br>2. Launch Anvil `11155111` (`:8546`) & `8283` (`:8545`), deploy `ChargeDeposit`, `WonRedeem`, `WonPool`, `WonReturnVault`, `OrderEscrow`, run E2E script: forward USDC->KRWC -> `OrderEscrow` tax-free netPayable release -> reverse KRWC->`WonReturnVault` -> `WonRedeem.redeem` -> `WonReturnVault.completeRedeem` -> verify `WonPool` balance reclaimed.<br>3. Run live P07 `indexer` against Dual-Anvil + query `GET http://127.0.0.1:8081/v2/explorer/exchange?beneficiary=...`. | All Foundry assertions pass; forward, escrow release, reverse, and `completeRedeem` transactions mine cleanly; P07 `GET /v2/explorer/exchange` returns finalized records from BOTH chains with CORS headers. |
| **Tier 3** | PostgreSQL (`132`, `023`, `021`) + `field-purpose.json` + Go Suites + P10 Conformance | 1. Apply migrations cleanly in order on fresh Postgres instances (`P05 001..132`, `P07 001..023`, `P09 001..021`).<br>2. Sync `products/p10-platform/database/field-purpose.json` (Coordinator) & run `python3 products/p10-platform/harness/run_conformance.py`.<br>3. `cd products/p05-operations-backoffice && go test ./internal/exchange/... ./internal/settlement/... ./internal/commerce/...`<br>4. `cd products/p07-indexer && go test ./...`<br>5. `cd products/p09-travel-ai && go test ./...` | Zero SQL migration or privilege errors; `run_conformance.py` reports 0 unmapped columns; all Go tests pass including replay rejection (`0x8d`, HMAC missing/expired ts), `nil DeviceKeys` fail-closed test, tax-aware `customer_hold_check`, and operator reply roundtrip. |
| **Tier 4** | Live `opsd --dev` + `recordsd --dev` + `P05/web` + Chrome CDP E2E | 1. Start `P05_DEV_MODE=1 P05_INTERNAL_HMAC_KEY=... go run ./cmd/opsd --dev` (`:8090`) and `P09_DEV_MODE=1 P09_P05_HMAC_KEY=... P05_OPS_INTERNAL_URL=http://127.0.0.1:8090 go run ./cmd/recordsd --dev` (`:8091`).<br>2. Start `pnpm --filter @nu54/p05-backoffice-web run build && pnpm --filter @nu54/p05-backoffice-web run dev --port 5173`.<br>3. Launch headless **Google Chrome (`--remote-debugging-port=9222`)** automated CDP runner exercising all tabs (`StoreState` tax-free setting reload persistence + cancel refresh, `ExchangeOps` `:8081` P07 explorer query, `RentalReturnConsole`, `SupportQueue` receiving live P09->P05 escalation + posting operator reply visible in P09 `GET /v1/private/concierge/sessions/{id}`). | **0 uncaught console errors**, **0 unexpected HTTP 4xx/5xx**, tax-free designation/policy survives reload, live HMAC escalation & operator reply roundtrip confirmed end-to-end. |
| **Tier 5** | P02 & P04 Typecheck/Lint/Jest + Native Allowlist + Android Emulator Bridge | 1. `pnpm --filter @nu54/protocol run typecheck && pnpm --filter @nu54/protocol test`<br>2. `pnpm --filter @nu54/p04-kiosk run typecheck && pnpm --filter @nu54/p04-kiosk run lint && pnpm --filter @nu54/p04-kiosk test -- test/kioskTaxFreeReconcile.test.tsx`<br>3. `pnpm --filter @nu54/p02-renter run typecheck && pnpm --filter @nu54/p02-renter run lint && pnpm --filter @nu54/p02-renter test -- test/taxFreeCheckout.test.tsx test/travelConciergeAndMemories.test.tsx test/boardLifeV3.test.tsx`<br>4. Verify `CommerceHttp.kt` & `CommerceHttp.h` allowlists (`PUT`, `404`, all 12 P09 v3 routes); build & launch P02 Android Emulator APK connecting live to `ws://10.0.2.2:8092/v2/sim` (`serve-v2.ts`) and verifying `BoardHardwareMirror` updates on simulated button/LED events + `make docs-check` / `python3 scripts/check_markdown_links.py`. | 0 TS/ESLint errors; all 4 new E2E Jest suites + full P02/P04 suites pass; Android Emulator launches and receives live `0x8c` telemetry from `serve-v2.ts`; `check_markdown_links.py` exits `0`. |
