# NU-54V-DK 통합 차세대 시스템 아키텍처 및 프로토콜 설계 명세서 (Design v3)

> **문서 등급**: Master Engineering & Security Design Specification (Design Freeze for Parallel M1–M6 Execution)
> **대상 저장소**: `nu-54v-dk-toy` (`/Users/wm-it-25_0220/Work/github/references/nu-54v-dk-toy`)
> **작성 기준**: 저장소 내 실제 소스코드·SQL 마이그레이션·Solidity 컨트랙트·ABI·호스트/온체인 테스트 전수 감사 결과에 기반한 Zero-Ambiguity Specification
> **불변 제약 (Non-Negotiable Constraints)**:
> 1. 기존 동결 파일(`docs/content/planning/design-freeze-checkpoint*.json`) 및 과거 이력 SQL 마이그레이션(`P05: 001–130`, `P07: 001–021`, `P09: 001–019`)은 절대 수정하지 않으며, 오직 **Additive Migration**(`P05: 131`, `P07: 022`, `P09: 020`)만 도입한다.
> 2. 기존 펌웨어 Opcode(`0x70`–`0x86`, `0x8a`), HTTP 라우트, TypeScript/Go 공개 계약, Display-Only Tax-Free 테스트 및 v1 `SoftwareDevice` 계약을 100% 보존한다.

---

## 1. 현행 코드베이스 감사 및 갭 분석 (As-Is vs To-Be Matrix)

저장소 전수 감사에서 확인된 실제 코드 근거(파일 경로·라인 번호)와 이에 따른 설계 결정을 명시한다.

### 1.1 핵심 감사 발견 사항 (Critical Codebase Audit Findings)

| 감사 영역 | 검증된 파일 및 라인 | 현행 사실 (As-Is Fact) | 설계상 중대 결정 (Architectural Decision) |
| :--- | :--- | :--- | :--- |
| **BLE Opcode 충돌 방지** | `products/p01-device-firmware/core/include/nu54_owner.h:40`<br>`products/p01-device-firmware/core/include/nu54_spending.h:8-22`<br>`nu54_install.h:111`, `nu54_order.h:56`, `ownerWire.ts:206` | `0x86`은 `NU54_OWNER_DOCUMENT_OP`로 이미 점유됨. `0x8a`는 `NU54_SPEND_PIN_CHANGE_OP`로 이미 점유됨. (`docs/content/commercial/architecture/per-account-return.md:214`의 `0x86` BTC 반납 제안은 현행 코드와 정면 충돌) | 신규 Opcode는 **비충돌 슬롯**으로 확정: `0x87`(다중계정 EIP-3009 반납), `0x88`(Sepolia/EVM EIP-1559 반납), `0x89`(BTC PSBT 반납), `0x8b`(BTC 반납 스크립트 등록), `0x8c`(4-SW/4-LED 텔레메트리), `0x8d`(Rental/Personal/Factory 모드 및 Wipe 증명). |
| **`0x7f` 상태 응답 하위 호환성** | `products/p01-device-firmware/core/include/nu54_spending.h`<br>`products/p02-user-app/src/wallet/ownerWire.ts:217-229` | `NU54_SPEND_STATUS_SIZE = 71`. `ownerWire.ts:219`는 `length !== 71 && length !== 72`, `length === 72 && payload[71] !== 1`을 엄격히 거부(`SPENDING_STATUS` 에러). | Byte `[71]`을 하위 호환 Bitmask(`0x01=CAP_SEND` 유지)로 정의하고, V2 확장 시 `bit 7(0x80)` 세트와 함께 `75 bytes` 고정 헤더를 반환. M6는 `ownerWire.ts`를 `71\|72\|75` 허용으로 확장하되 레거시 71B/72B(`0x01`) 동작을 100% 보존. |
| **다중 계정·멀티체인 반납 한계** | `products/p01-device-firmware/core/include/nu54_spend_accounts.h:1-95`<br>`core/src/nu54_spend_accounts.c:1-182`<br>`core/src/nu54_spending.c:1-167`<br>`app/src/device_spending_hd.c:1-296` | 3개 체인(`1=StableNet 8283`, `2=Sepolia 11155111`, `3=BTC testnet`), 체인당 최대 8계정 파생 및 `0x82`–`0x85` 소유 증명 완료. 그러나 `nu54_spend_return_preimage`와 `device_spending_hd_sign`이 chain 8283 / index 0 / `uint64_t`에 하드코딩됨. | `0x7b`는 레거시 호환을 위해 보존하고, `0x87`에서 임의 `chainCode(1\|2)` + `accountIndex` + `uint256` EIP-3009 서명 지원. `nu54_evm_tx` (`0x88`) 및 `nu54_btc` (`0x8b`/`0x89`) 반납 전용 정책 검증기 추가. |
| **크로스체인 컨트랙트 실배치 상태** | `products/p06-stablenet-contracts/deployments/8283-v2.json:1-177`<br>`deployments/charge-deposit.json:1-21`<br>`src/charge/ChargeDeposit.sol:440-477`<br>`src/charge/WonPool.sol:218-272` | 구형 초안(`per-account-return.md:70`)과 달리 `ChargeDeposit`(`11155111`, `0x5987...`), `WonPool`(`8283`, `0xfEe0...`), `FixedRateProvider`(`8283`, `0x6930...`, `rate=140000`), `OrderEscrow(tKRW)`(`0x7f33...`, asset `TestKRW3009` `0x6cc9...`)가 이미 배포됨. `ChargeDeposit.spender`만 `address(0)` 상태. | 기배포된 `ChargeDeposit`/`WonPool`/`OrderEscrow`를 재배포하지 않고 `WonRedeem.sol`(11155111, `ChargeDeposit.spend` 호출) + `WonReturnVault.sol`(8283, KRWC 반납 수납)만 추가 배포 및 연결. |
| **Tax-Free 표시 전용 한계** | `packages/protocol/ts/src/commerce-tax.ts:1-54`<br>`commerce-v2.ts:478-509`<br>`119_tax_free_shop.sql:1-84`<br>`087_menu_reservation_outcome.sql`<br>`web/src/MenuTax.tsx:1-109` | 현행은 Tax-Free 매장 지정번호와 세금 내역 표시만 수행하며 실제 결제액은 원가(`p.unit_price * x.quantity`) 그대로 청구됨. 또한 `commerce-v2.ts:494`의 `readOrderState`는 알 수 없는 JSON 키를 거부함. | 가맹점 Opt-in(`instant_refund_enabled`) + 관광객 자격 선언(`touristTaxRefund`) 충족 시에만 `netPayable = gross - vatEligible` 즉시 차감을 적용. `reserve_order` 기존 테스트 호환 100% 유지. |
| **Travel AI·P07·P05/web 갭** | `products/p09-travel-ai/internal/records/recommendation.go:1-244`<br>`004_private_consent.sql:1-142`<br>`019_visit_experience.sql:1-358`<br>`products/p07-indexer/migrations/021_order_escrow_credited.sql`<br>`products/p05-operations-backoffice/web/src/App.tsx:277-289` | P09 추천은 단순 `preference`(`all`/`restaurant`/`attraction`) Ollama 정렬만 존재. 실시간 컨시어지, P05 상담원 에스컬레이션, 동선/기억 저널 부재. P07은 `OrderEscrow`까지 인덱싱. P05 Web에 환전·상담·대여회수 콘솔 부재. | P09 `020`으로 프로필·컨시어지·에스컬레이션 아웃박스·여행 기억/리캡 추가. P07 `022`로 Charge/Pool/Vault/Redeem 인덱싱 추가. P05 Web에 Tax-Free 설정, 환전/풀 모니터, 상담원 큐, 대여 회수-역환전 콘솔 추가. |

### 1.2 As-Is vs To-Be 도메인별 요약 매트릭스

| 도메인 / 모듈 | As-Is (현행 구현) | To-Be (Design v3 목표) | 핵심 신규 아티팩트 |
| :--- | :--- | :--- | :--- |
| **P01 & Device-Sim (M1)** | v1 `SoftwareDevice` (`device.ts`). 4-SW/4-LED 하드웨어 입출력은 존재하나 실시간 상태 텔레메트리(`0x8c`), 다중계정/멀티체인 반납(`0x87`–`0x8b`), 모드/Wipe 증명(`0x8d`) 부재. | BIP-39 24단어 TRNG, 3체인 HD, 4-SW/4-LED 실시간 상태 보고(`0x8c`), Rental/Personal/Factory 모드 생명주기 및 Crash-Safe Zeroization(`0x8d`), 10회 PIN 잠금 반납 전용 모드, 완전 동등 **V2 Spending Hardware Simulator**. | `nu54_hw_v2.h/.c`, `nu54_spending.h/.c`, `packages/device-sim/src/v2/*` |
| **P06 & P07 Indexer (M2)** | `ChargeDeposit` + `WonPool` + `FixedRateProvider` 배포됨. `WonRedeem`/`WonReturnVault` 미구현, P07 환전 인덱싱 부재. | `WonRedeem.sol`(Sepolia `ChargeDeposit.spend` 연동), `WonReturnVault.sol`(StableNet KRWC 수납), `contracts-abi` Go/TS/JSON 재생성, P07 `022_charge_exchange_index.sql` 파이널리티 기반 크로스체인 인덱스. | `WonRedeem.sol`, `WonReturnVault.sol`, `DeployRedeem.s.sol`, `022_*.sql` |
| **P05 Backend & Protocol (M3)** | 환전 오프체인 엔진 전무. Tax-Free 표시 전용. 최신 마이그레이션 `130`. | 분리된 키 기반 Quoter/Witness/Relayer/Reconciler + Circuit Breaker, `131_instant_tax_refund_and_ops.sql`, 정수 기반 즉시 Tax Refund 차감 정산, P09 상담 에스컬레이션 수신 API. | `internal/exchange/*`, `tax_refund.go`, `support_ops.go`, `131_*.sql` |
| **P09 Travel AI (M4)** | `consent` 6종(`004`), 방문 기록(`019`), 단순 추천(`recommendation.go`). | 여행자 프로필(`020`), 하이브리드(결정론 70% + PII 제거 Ollama 30%) 추천, 주문·에스크로 연동 AI 실시간 컨시어지 + P05 에스컬레이션 아웃박스, 동선/기억 저널 & Trip Recap. | `020_travel_concierge_and_memories.sql`, `concierge.go`, `profile.go`, `memories.go` |
| **P05/web & P04 Kiosk (M5)** | `MenuTax.tsx`/`StoreState.tsx` 표시 전용. `App.tsx`에 Exchange/Support 탭 부재. | Ops Web에 즉시 Tax-Free 설정, 환전/풀 모니터(`ExchangeOps.tsx`), 상담 큐(`SupportQueue.tsx`), 대여 회수-역환전(`RentalReturnConsole.tsx`) 추가. P04 Kiosk 즉시 차감 결제/영수증 지원. | `ExchangeOps.tsx`, `SupportQueue.tsx`, `RentalReturnConsole.tsx`, `p04` Tax-Free 체크아웃 |
| **P02 Tourist Mobile App (M6)** | `ownerWire.ts` 71/72B 제한. 충전/역환전 UI 없음. `OrderPayment` 일반 결제 중심. | `hwV2Wire.ts` + 4-SW/4-LED 디지털 트윈, Sepolia 충전 & 출국 전액 반납/역환전, 즉시 Tax-Free 체크아웃 & `markDelivered` 즉시 수령확인(`release`), 지도 기반 관광·KRWC 선결제·AI 컨시어지·기억/리캡. | `ChargeSwapScreen.tsx`, `TripEndReturnScreen.tsx`, `TaxFreeCheckoutCard.tsx`, `TravelConcierge.tsx`, `TravelMemoriesScreen.tsx` |

---

## 2. 전체 시스템 아키텍처 및 신뢰 경계 (System Architecture & Trust Boundaries)

### 2.1 전체 통합 아키텍처 다이어그램

```mermaid
flowchart TB
    subgraph HW["Hardware and V2 Simulator Boundary"]
        NU54["NU-54V-DK Firmware (P01 Zephyr C)"]
        SIM["V2 Spending Simulator (packages/device-sim/src/v2)"]
        HWIO["4-SW Buttons and 4-LED Panel (0x8c Telemetry)"]
        NU54 --- HWIO
        SIM --- HWIO
    end

    subgraph EDGE["Tourist and Merchant Client Applications"]
        P02["P02 Tourist Mobile Super-App (React Native)"]
        P04["P04 Merchant Kiosk (React Native)"]
        OPSWEB["P05 Ops and Merchant Web Console (React 19)"]
    end

    subgraph BACKEND["P05 Backoffice and Cross-Chain Exchange (Go + Postgres 17)"]
        COMM["Commerce and Instant Tax Engine (tax_refund.go)"]
        EXCH["Quoter Witness Relayer Reconciler (internal/exchange)"]
        SUPP["Support Escalation and Rental Wipe Ops (support_ops.go)"]
        DB5[("P05 PostgreSQL (ledger + migration 131)")]
        COMM --> DB5
        EXCH --> DB5
        SUPP --> DB5
    end

    subgraph TRAVEL["P09 Travel AI and Memory Engine (Go + Postgres 17)"]
        REC["Hybrid Recommender and Concierge (concierge.go)"]
        MEM["Geo-Route and Memory Journal (memories.go)"]
        LLM["Local Ollama LLM (PII-Scrubbed Context)"]
        DB9[("P09 PostgreSQL (travel + travel_private + migration 020)")]
        REC --> LLM
        REC --> DB9
        MEM --> DB9
    end

    subgraph CHAINS["Blockchains and Multi-Chain Indexer (P06 + P07)"]
        SEP["Ethereum Sepolia 11155111 (ChargeDeposit + WonRedeem)"]
        STB["StableNet 8283 (WonPool + WonReturnVault + OrderEscrow)"]
        BTC["Bitcoin Testnet Signet (BIP-84 P2WPKH Sweep)"]
        P07["P07 Chainview Indexer (ingest + chainview)"]
        DB7[("P07 PostgreSQL (chainview + migration 022)")]
        P07 --> DB7
    end

    NU54 <-->|"C1 C2 BLE Transport v2 (0x70-0x8d)"| P02
    SIM <-->|"Dev Link Reassembler (0x70-0x8d)"| P02
    NU54 <-->|"C2 BLE Merchant Quote"| P04
    P02 <-->|"C3 mTLS + Account Proof"| COMM
    P02 <-->|"C10 Swap Quote + EIP-3009 Auth"| EXCH
    P02 <-->|"C8 C11 mTLS + Scoped Consent"| REC
    P04 <-->|"C3 Terminal mTLS"| COMM
    OPSWEB <-->|"mTLS + Origin + Operator Grant"| SUPP
    OPSWEB <-->|"mTLS + Exchange Control"| EXCH
    REC <-->|"C11 HMAC + mTLS Escalation"| SUPP
    EXCH -->|"C5 Deposit Pay Redeem Tx"| SEP
    EXCH -->|"C5 Pool Vault Escrow Tx"| STB
    P02 -->|"C5 Signed BTC PSBT Broadcast"| BTC
    SEP -->|"C6 Finalized Logs"| P07
    STB -->|"C6 Finalized Logs"| P07
    P07 -->|"C7 Read-Only Verified Evidence"| EXCH
    P07 -->|"C7 Order and Exchange Views"| COMM
```

### 2.2 신뢰 경계(Trust Boundaries) 및 역할/키 격리 원칙

기존 `packages/protocol/v2/interfaces.json`의 **C1–C9** 경계를 유지하면서 크로스체인 환전(**C10**)과 AI 컨시어지·에스컬레이션(**C11**)을 추가한다.

| 경계 | 송신 -> 수신 | 인증·검증 계약 | CISO 보안 불변 원칙 |
| :--- | :--- | :--- | :--- |
| **C1 / C2** | P02 / P04 -> P01 | Owner 세대 + TLS/노이즈 바인딩 + `MerchantQuote` + `0x85` 소유 증명 | Seed(`SEED_UID 0x5573`)는 칩 외부 반출 불가. 모든 가치 이동은 물리 SW1 또는 PIN+SW1 승인 필수. |
| **C3** | P02 / P04 / Web -> P05 | 클라이언트 mTLS + `authority.Scope` + Branch Grant + `Origin` 헤더 검증 | Terminal(`kiosk`) 인증서는 Operator 픽업 스캔·환불·Tax-Free 설정·회수 조작 불가. |
| **C5 / C6 / C7** | P05 / P07 <-> P06 | `abiHash` + `codeHash` Pinning + `generation` Lease Fencing + `read_target` 스냅샷 | P07 Ingest(`nu54_p07_ingest`)는 `read_target` 스위치 권한(`nu54_p07_switch`)과 분리. 미확정 블록은 정산·역환전 근거로 승격 금지. |
| **C10** | P02 / Web -> P05 Exchange | **Quoter Key != Witness Key != Relayer/Gas Key != Arbiter Key != Faucet Key** | Quoter는 견적만 서명, Witness는 소스체인 블록 파이널리티만 검증 서명, Relayer는 가스비 대납 전송만 수행. |
| **C11** | P02 / P09 -> P05 Support | `travel_private.require_consent(..., 'concierge')` + PII 비식별화 + `HMAC-SHA256` 서명 | 여권번호 평문 저장 절대 금지(`passport_digest`만 저장). Ollama 프롬프트에 개인키·서명·실명·여권·정확한 좌표 투입 금지. |

---

## 3. NU-54V-DK 하드월렛 프로토콜 & BLE · 4-SW · 4-LED · 모드 생명주기 & V2 시뮬레이터

### 3.1 비충돌 통합 Opcode 레지스트리 (`0x70`–`0x8d`)

| Opcode | C `#define` 심볼 | 상태 | 방향 | 설명 및 충돌 회피 근거 |
| :--- | :--- | :--- | :--- | :--- |
| `0x70`–`0x78` | locate, `0x73` idle, `0x74` install, `0x75` review, `0x76` progress, `0x77` fw, `0x78` power | 기존 유지 | 양방향 | v2 전송 계층 및 Owner 유휴/설치/전원/진행 상태 |
| `0x79` | `NU54_ACCOUNT_PROOF_OP` | 기존 유지 | 앱 -> 보드 | 단일 계정 Challenge 서명 (`150B`) |
| `0x7a` | `NU54_SPEND_SET_RETURN_OP` | 기존 유지 | 앱 -> 보드 | EVM 반납 주소(20B) 등록 (SW1 + PIN) |
| `0x7b` | `NU54_SPEND_RETURN_OP` | 기존 유지 | 앱 -> 보드 | 레거시 StableNet `uint64` EIP-3009 반납 (하위 호환 유지) |
| `0x7c`–`0x7e` | `RESET_OP`, `RESET_NONCE_OP`, `OPERATOR_RESET_OP` | 기존 유지 | 앱 -> 보드 | 지출 상태 및 운영자 서명 리셋 |
| **`0x7f`** | `NU54_SPEND_STATUS_OP` | **호환 확장** | 앱 -> 보드 | `71B` / `72B(0x01)` 유지 + **V2 `75B` Capability Bitmask 확장** |
| `0x80` | `sendOperation` (`ownerWire.ts:206`) | 기존 유지 | 앱 -> 보드 | 소유자 지정 주소 EVM 토큰 송금 (SW1 + PIN) |
| `0x81` | `NU54_CLOCK_SET_OP` (`nu54_install.h:111`) | 기존 유지 | 앱 -> 보드 | 보드 신뢰 시각 동기화 |
| `0x82`–`0x85` | `CHAINS`, `ACCOUNT_ADD`, `ACCOUNTS`, `ACCOUNT_PROOF` | 기존 유지 | 앱 -> 보드 | 3체인 HD 계정 파생(최대 8계정/체인) 및 `0x85` 주소 유효성 증명 |
| `0x86` | `NU54_OWNER_DOCUMENT_OP` (`nu54_owner.h:40`) | **기존 점유** | 앱 -> 보드 | **절대 재사용 금지 (기존 소유자 문서 등록 전용)** |
| **`0x87`** | **`NU54_SPEND_RETURN_V2_OP`** | **신규(M1)** | 앱 -> 보드 | **다중 체인(`8283`/`11155111`)·다중 계정 `uint256` EIP-3009 반납 서명** |
| **`0x88`** | **`NU54_SPEND_RETURN_EVM_OP`** | **신규(M1)** | 앱 -> 보드 | **Sepolia(`11155111`) / EVM EIP-1559 반납 트랜잭션 서명(`nu54_evm_tx`)** |
| **`0x89`** | **`NU54_SPEND_RETURN_BTC_OP`** | **신규(M1)** | 앱 -> 보드 | **Bitcoin Testnet/Signet PSBT 반납 스윕 서명(`nu54_btc`, P2WPKH)** |
| `0x8a` | `NU54_SPEND_PIN_CHANGE_OP` (`nu54_spending.h:15`) | **기존 점유** | 앱 -> 보드 | **절대 재사용 금지 (기존 PIN 변경 전용)** |
| **`0x8b`** | **`NU54_SPEND_SET_BTC_RETURN_OP`** | **신규(M1)** | 앱 -> 보드 | **Bitcoin P2WPKH(22B)/P2TR(34B) 반납 `scriptPubKey` 등록/조회** |
| **`0x8c`** | **`NU54_HW_TELEMETRY_OP`** | **신규(M1)** | 앱 <-> 보드 | **4-SW 버튼·4-LED 패턴·모드·PIN 카운트 실시간 하드웨어 텔레메트리(24B)** |
| **`0x8d`** | **`NU54_MODE_LIFECYCLE_OP`** | **신규(M1)** | 앱 -> 보드 | **Factory/Rental/Personal 모드 전환 & `device_key` 서명 Wipe 증명** |

### 3.2 바이너리 와이어 포맷 상세 (`packages/protocol/c/include/nu54_hw_v2.h` 동결 레이아웃)

모든 다바이트 정수는 **Big-Endian**이며, `nu54_transport_v2.h`(`NU54_V2_CHUNK_SIZE=192`, `NU54_V2_BODY_MAX=2048`, `NU54_V2_FRAME_MAX=214`) 위에서 전송된다.

1. **`0x7f` `NU54_SPEND_STATUS_OP` 응답 (`71B | 72B | 75B`)**:
   - `[0..70]`: 기존 `nu54_spending.h` 레이아웃 동일 (`[0]=0x7f`, `[1]=evmReturnSet`, `[2..21]=primaryAccount`, `[22..41]=evmReturnAddress`, `[42..49]=perPayment(u64)`, `[50..57]=daily(u64)`, `[58..61]=pinWait(u32)`, `[62]=orderOpen`, `[63..70]=leftToday(u64)`).
   - `[71]` Capability Bitmask: `0x01=CAP_SEND`, `0x02=CAP_RETURN_V2`, `0x04=CAP_RETURN_EVM`, `0x08=CAP_RETURN_BTC`, `0x10=CAP_HW_TELEMETRY`, `0x20=CAP_MODE_LIFECYCLE`, `0x40=CAP_BTC_RETURN_SET`, `0x80=CAP_EXTENDED_75`.
   - `[72..74]` (`bit 7` 세트 시): `[72]=deviceMode(0=factory, 1=rental, 2=personal)`, `[73]=pinFailCount(0..10)`, `[74]=btcReturnScriptLen(0|22|34)`.
2. **`0x87` `NU54_SPEND_RETURN_V2_OP`**:
   - Request: `[0]=0x87`, `[1]=chainCode(1|2)`, `[2..5]=accountIndex(u32)`, `[6..13]=chainId(u64)`, `[14..33]=tokenVerifyingContract(20B)`, `[34..53]=toAddress(20B)`, `[54..85]=amount(u256)`, `[86..93]=validAfter(u64)`, `[94..101]=validBefore(u64)`, `[102..133]=nonce(32B)`, `[134]=nameLen`, `[135]=verLen`, `[136..]=nameUTF8 || verUTF8`.
   - 보안 강제: `toAddress`는 반드시 등록된 EVM 반납 주소(`0x7a`)이거나 활성 `WonReturnVault` 인가 주소여야 서명한다. 특히 PIN 잠금 상태(`0x7fffffff`)에서는 `0x7a` 반납 주소(또는 사전에 커미셔닝된 `WonReturnVault`)로만 SW1 단독 서명을 허용하며, 완료 시 `pinWait = 0x7ffffffe` (`pinLockedReturned`)로 전이한다.
   - Reply (`67B`): `[0]=0x87`, `[1]=status(0)`, `[2..66]=r(32B)||s(32B)||v(1B)`.
3. **`0x88` `NU54_SPEND_RETURN_EVM_OP`**:
   - Request: `[0]=0x88`, `[1]=chainCode(1|2)`, `[2..5]=accountIndex(u32)`, `[6..7]=rlpLen(u16 <= 256)`, `[8..]=unsignedEip1559Rlp`.
   - 보안 강제: `nu54_evm_tx_decode`가 `chainId` 일치 및 수신자가 `0x7a` 반납 주소(네이티브 ETH 전송 `data.len==0` 또는 ERC-20 `transfer(address,uint256)` selector `0xa9059cbb`의 `toParam`)임을 칩 내부에서 검증.
   - Reply: `[0]=0x88`, `[1..2]=signedLen(u16 <= 324)`, `[3..]=signedEip1559Tx`.
4. **`0x8b` `NU54_SPEND_SET_BTC_RETURN_OP`**:
   - Request: `[0]=0x8b`, `[1]=action(0=query, 1=set)`, `[2]=scriptLen(0|22|34)`, `[3..]=scriptPubKey` (`0x00 0x14 <20B>` P2WPKH 또는 `0x51 0x20 <32B>` P2TR). `set`은 SW1 + PIN 필수.
   - Reply: `[0]=0x8b`, `[1]=isSet(0|1)`, `[2]=scriptLen`, `[3..]=storedScript`.
5. **`0x89` `NU54_SPEND_RETURN_BTC_OP`**:
   - Request: `[0]=0x89`, `[1]=chainCode(3)`, `[2..5]=accountIndex(u32)`, `[6..7]=psbtLen(u16 <= 4096)`, `[8..]=psbt`.
   - 보안 강제 (`nu54_btc.c` 연동): Input `<= 4`, Output `<= 4`. BIP-143 sighash 계산 전 **모든 출력 `scriptPubKey`가 (a) `0x8b` 등록 BTC 반납 스크립트 또는 (b) 동일 시드 BIP-84 change path(`m/84'/1'/0'/1/k`) 중 하나여야만 P2WPKH witness를 생성**한다.
   - Reply: `[0]=0x89`, `[1..2]=txLen(u16 <= 800)`, `[3..]=signedSegWitTx`.
6. **`0x8c` `NU54_HW_TELEMETRY_OP` (고정 24B 텔레메트리)**:
   - Request: `[0]=0x8c`, `[1]=subOp(0=snapshot, 1=subscribe, 2=unsubscribe)`.
   - Reply / Notify (`24B`): `[0]=0x8c`, `[1]=deviceMode(0|1|2)`, `[2]=swRawMask`, `[3]=swDebouncedMask`, `[4]=swChordMask`, `[5..6]=lastHoldMs(u16)`, `[7]=ledActiveMask`, `[8]=ledPatternId`, `[9]=situationId`, `[10]=pinFailCount(0..10)`, `[11]=pinLockedState(0=ok, 1=wait, 2=locked, 3=locked_returned)`, `[12..13]=pinWaitRemSec(u16)`, `[14]=bleEpoch`, `[15]=progressPct(0..100)`, `[16..23]=uptimeMs(u64)`.
7. **`0x8d` `NU54_MODE_LIFECYCLE_OP`**:
   - Request: `[0]=0x8d`, `[1]=subOp(1=GET_MODE_ATTESTATION, 2=ENTER_PERSONAL_OWNER, 3=ENTER_RENTAL_PROVISION, 4=ZEROIZE_FACTORY_RESET)`, `[2..]=subPayload`.
   - Reply (`128B`): `[0]=0x8d`, `[1]=subOp`, `[2]=deviceMode`, `[3]=zeroizedFlag`, `[4..19]=hwUid(16B)`, `[20..51]=prevSeedDigest(32B)`, `[52..59]=rentalGen(u64)`, `[60..63]=fwVersion(u32)`, `[64..127]=deviceKeyEd25519Sig(64B)`.

### 3.3 BIP-39 / BIP-32 / BIP-137 주소 파생 및 유효성 증명 (`0x82`–`0x85`)

- **키 파생**: 펌웨어 TRNG(또는 시뮬레이터 CSPRNG `crypto.randomBytes(32)`) 256-bit 엔트로피 -> BIP-39 24단어 니모닉 -> PBKDF2-HMAC-SHA512 -> 3체인 표준 HD 경로:
  - Chain `1` (StableNet `8283`): `m/44'/60'/0'/0/i` (Keccak-256 하위 20바이트 EVM 주소)
  - Chain `2` (Ethereum Sepolia `11155111`): `m/44'/60'/0'/0/i`
  - Chain `3` (Bitcoin Testnet/Signet): `m/84'/1'/0'/0/i` (`HASH160` -> Bech32 `tb1` / `bcrt1` P2WPKH, change는 `m/84'/1'/0'/1/k`)
- **주소 유효성 증명 (`0x85`)**: `nu54_spend_accounts.c`의 38B Challenge 요청에 대해 보드가 파생 공개키 일치 여부를 재검증한 뒤, EVM은 EIP-191/개인서명, Bitcoin 계정은 BIP-137 compact 65B 서명(`header 39..42` for P2WPKH) + Statement(`NU54_SPEND_STATEMENT_SIZE=203`)을 반환하여 P02 앱과 P05 백엔드가 보드 내부 시드 실존 여부를 위변조 없이 확인한다.

### 3.4 4-SW 버튼 · 4-LED 상태 머신 및 Crash-Safe Zeroization

`board_io.c`(30ms 디바운스, 50ms 폴링, `SW2+SW3` 리셋 코드)와 `led-patterns.json`(18개 패턴, 25+ 상황)을 기반으로 펌웨어와 V2 시뮬레이터가 동일한 상태 머신을 수행한다.

```mermaid
stateDiagram-v2
    [*] --> FACTORY_IDLE : Boot without seed (LED0..3 slow pulse)
    FACTORY_IDLE --> PERSONAL_ACTIVE : 0x8d ENTER_PERSONAL_OWNER + SW1
    FACTORY_IDLE --> RENTAL_ACTIVE : 0x8d ENTER_RENTAL_PROVISION + Operator Sig

    state PERSONAL_ACTIVE {
        [*] --> READY
        READY --> QUOTE_REVIEW : Payment or Return Request (LED0 blink)
        QUOTE_REVIEW --> PIN_ENTRY : SW1 Confirm (LED1 blink)
        QUOTE_REVIEW --> READY : SW0 Cancel or 95s Timeout
        PIN_ENTRY --> SIGNING : PIN Match (LED2 solid)
        PIN_ENTRY --> PIN_WAIT_BACKOFF : Wrong PIN 1..9x (LED3 amber)
        PIN_ENTRY --> PIN_LOCKED_RETURN_ONLY : Wrong PIN 10x (pinWait 0x7fffffff)
        PIN_WAIT_BACKOFF --> READY : Backoff Expired
        PIN_LOCKED_RETURN_ONLY --> RETURN_SW1_SIGNED : SW1 alone signs Return (pinWait 0x7ffffffe)
        SIGNING --> READY : Signature Emitted
    }

    state RENTAL_ACTIVE {
        [*] --> RENTED_READY
        RENTED_READY --> RENTED_SIGNING : Authorized Payment Signing
        RENTED_SIGNING --> RENTED_RETURN_SWEEP : Trip-End Return 0x87 0x88 0x89
    }

    PERSONAL_ACTIVE --> ZEROIZING : SW2+SW3 Chord 3s or Signed Wipe
    RENTAL_ACTIVE --> ZEROIZING : Post-Return Wipe Auth or SW2+SW3 Chord
    ZEROIZING --> FACTORY_IDLE : PSA ITS Journal Complete + Wipe Proof
```

**Crash-Safe Factory Zeroization 프로토콜 (`WIPE_JOURNAL_UID = 0x5575`)**:
1. 소거 시작 직전 `WIPE_JOURNAL_UID`에 `{ pending=1, prevSeedHash, rentalGen, wipeNonce }`를 Sync Flush 기록.
2. 부팅 시(`nu54_hw_v2_boot_check`) `pending == 1`이 감지되면 BLE 광고와 서명을 봉쇄한 채 즉시 3단계 재개.
3. `psa_its_remove(0x5573 SEED_UID)` -> `psa_its_remove(0x5574 ACCOUNTS_UID)` -> `psa_its_remove(0x54b2 LEGACY_KEY)` -> 반납 주소 슬롯(`0x7a`/`0x8b`) 삭제 + RAM 버퍼 `explicit_bzero` / `mbedtls_platform_zeroize`.
4. `WIPE_JOURNAL_UID` 완료 마킹 후 `deviceMode = FACTORY (0x00)` 및 `0x8d` `deviceKeyEd25519Sig` 증명 반환.

```mermaid
sequenceDiagram
    participant Op as P05 Operator Web
    participant P02 as P02 Mobile App
    participant P01 as NU-54V-DK Hardware or Sim
    participant Vault as WonReturnVault and WonRedeem

    Op->>P01: 0x8d ENTER_RENTAL_PROVISION (OperatorSig, RentalGen)
    P01-->>P01: TRNG BIP-39 24-word seed -> Store ITS 0x5573 + Mode RENTAL
    P01-->>P02: 0x82..0x85 Accounts + 0x85 Proof + 0x8c Live Telemetry
    P02->>P01: 0x7a/0x8b Register Tourist Return Addresses (SW1 + PIN)
    Note over P02,Vault: End of Trip Sweep and Reverse Swap
    P02->>P01: 0x87 Sign KRWC EIP-3009 Return to WonReturnVault
    P01-->>P02: 0x87 Signed TransferWithAuthorization
    P02->>Vault: 8283 WonReturnVault deposit -> 11155111 WonRedeem USDC
    Op->>P01: 0x8d ZEROIZE_FACTORY_RESET (Signed Post-Return Wipe Auth)
    P01-->>P01: Write WIPE_JOURNAL pending=1 -> Remove ITS -> bzero
    P01-->>Op: Attested Wipe Proof (Mode FACTORY, zeroized=1, deviceKeySig)
```

### 3.5 V2 Spending Hardware Simulator 아키텍처 (`packages/device-sim/src/v2/`)

- `hdSeedEngine.ts`: BIP-39 24단어 TRNG/테스트 벡터 생성 -> PBKDF2-HMAC-SHA512 -> BIP-32/44/84 파생 (`m/44'/60'/0'/0/i` Chain 1·2, `m/84'/1'/0'/0/i` Chain 3) + BIP-137/EIP-712/BIP-143 서명.
- `hardwarePanel.ts`: 4-SW(`SW0`..`SW3`), 30ms 디바운스, `SW2+SW3` 3초 홀드 리셋 코드, 4-LED(`LED0`..`LED3`) 상태, `pinFailCount(0..10)` -> `0x7fffffff` / `0x7ffffffe` 전이, `0x8c` 24B 실시간 텔레메트리 방출기.
- `wireCodec.ts` & `spendingDeviceV2.ts`: `FrameWriter`/`Reassembler` 위에서 `0x70`–`0x8d` 전 Opcode를 실제 펌웨어와 바이트 단위 동일하게 처리하며, Fault Injection(`ble_drop_frame`, `pin_wrong_10x`, `power_loss_during_wipe`, `clock_skew`) 지원. 기존 v1 `SoftwareDevice`(`device.ts`)와 분리 유지.

---

## 4. 크로스체인 환전 프로토콜 (Sepolia USDC ↔ StableNet KRWC 정방향 충전 & 출국 역환전)

### 4.1 배포 자산 확인 및 아키텍처 전략

- **Ethereum Sepolia (`11155111`)**: `ChargeDeposit` (`0x5987011531B99084b1ff099Be55fC53833bF704b`), `TestUSDC3009` (`0x406c5df7d2470ff148e457fabeb083bc401ec7c0`).
- **StableNet (`8283`)**: `WonPool` (`0xfEe0cc1e688F06707810915FC7F946375F5bB0F9`), `FixedRateProvider` (`0x6930b628b2dff1181c74b8378038627a9c44d866`, `rate=140000`), `OrderEscrow(tKRW)` (`0x7f331e90121513ec0246331509bdc58a15668997`), `TestKRW3009` (`0x6cc9a40694b62D37708C498F4f767F13807765eA`).

기존 `ChargeDeposit`의 `spend(bytes32 id, uint256 amount, address to)` 훅(`ChargeDeposit.sol:440`)에 **코드 해시 Pinning(`spenderCodeHash`)** 으로 연결되는 `WonRedeem.sol`(11155111)과, StableNet `8283` 상에서 관광객 보드의 미사용 KRWC를 `0x87` EIP-3009 서명으로 안전하게 회수·락업하는 `WonReturnVault.sol`(8283)을 추가한다.

### 4.2 신규 스마트 컨트랙트 & EIP-712 구조체 동결 명세 (`RedeemTypes.sol`, `WonReturnVault.sol`, `WonRedeem.sol`)

```solidity
// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

library RedeemTypes {
    struct RedeemOrderQuote {
        bytes32 originDepositId; // Sepolia ChargeDeposit id (or bytes32(0) for pooled redemption)
        address board;           // NU-54V-DK 8283 address paying back KRWC
        address beneficiary;     // Sepolia 11155111 recipient address receiving USDC
        uint256 wonAmount;       // in 0.01 won (matches ChargeTypes.Quote.wonAmount)
        uint256 usdcAmount;      // in 1e-6 USDC
        uint256 rate;            // quoted 0.01 won per 1 USDC
        uint64  quoteExpiry;
        bytes32 salt;
    }

    struct WitnessAttestation {
        bytes32 redeemId;
        uint256 sourceChainId;   // 8283
        address vaultContract;   // WonReturnVault on 8283
        bytes32 sourceBlockHash; // Finalized block hash on 8283 containing RedeemInitiated
        uint64  sourceBlockNumber;
        uint64  validUntil;
    }

    bytes32 internal constant REDEEM_QUOTE_TYPEHASH = keccak256(
        "RedeemOrderQuote(bytes32 originDepositId,address board,address beneficiary,uint256 wonAmount,uint256 usdcAmount,uint256 rate,uint64 quoteExpiry,bytes32 salt)"
    );

    bytes32 internal constant WITNESS_ATTESTATION_TYPEHASH = keccak256(
        "WitnessAttestation(bytes32 redeemId,uint256 sourceChainId,address vaultContract,bytes32 sourceBlockHash,uint64 sourceBlockNumber,uint64 validUntil)"
    );
}
```

#### (1) `WonReturnVault.sol` (StableNet `8283`)
- **상태 & 권한**: `asset` (`TestKRW3009`), `reserveSink` (`WonPool` 또는 금고 주소), `quoter`, `pauser`, `governor`, `minRate`, `maxRate`, `unitScale` (`10^16`), `mapping(bytes32 => bool) public initiated`.
- **핵심 메서드**: `initiateRedeemWithAuthorization(RedeemOrderQuote q, bytes quoterSig, uint256 validAfter, uint256 validBefore, bytes32 authNonce, uint8 v, bytes32 r, bytes32 s)`
  - `!paused`, `block.timestamp <= q.quoteExpiry`, `minRate <= q.rate <= maxRate`, `q.wonAmount > 0`, `q.usdcAmount > 0` 검증.
  - 보수적 역환전 내림 정산 불변식 검사: `q.usdcAmount <= (q.wonAmount * 1_000_000) / q.rate`.
  - `redeemId = keccak256(abi.encode(EIP712Domain(WonReturnVault, 8283), REDEEM_QUOTE_TYPEHASH, q))` 중복 차단 -> `quoterSig` 서명자 `== quoter` 확인.
  - `assetAmount = q.wonAmount * unitScale` 만큼 `IEIP3009Token(asset).transferWithAuthorization(q.board, reserveSink, assetAmount, validAfter, validBefore, authNonce, v, r, s)` 실행.
  - `RedeemInitiated(redeemId, q.originDepositId, q.board, q.beneficiary, q.wonAmount, assetAmount, q.usdcAmount, q.rate, q.salt)` 이벤트 방출.

#### (2) `WonRedeem.sol` (Ethereum Sepolia `11155111`)
- **상태 & 권한**: `chargeDeposit` (immutable), `sourceChainId` (`8283`), `sourceVault` (`WonReturnVault`), `quoter`, `witness`, `pauser`, `governor`, `dailyLimitUsdc`, `perTxMaxUsdc`, `mapping(bytes32 => bool) public redeemed`.
- **핵심 메서드**:
  - `redeem(RedeemOrderQuote q, bytes quoterSig, WitnessAttestation att, bytes witnessSig)`:
    1. `!paused`, `block.chainid == targetChainId`, `!redeemed[att.redeemId]` 검증.
    2. `att.redeemId`가 `q`에서 도출된 `WonReturnVault` 도메인 기반 `redeemId`와 일치하고, `att.sourceChainId == sourceChainId && att.vaultContract == sourceVault && block.timestamp <= att.validUntil` 검증.
    3. `quoterSig == quoter` 및 `witnessSig == witness` 이중 EIP-712 검증.
    4. 일일 한도·건당 한도 차감 + `redeemed[att.redeemId] = true` 선기록(CEI).
    5. `IChargeDeposit(chargeDeposit).spend(q.originDepositId, q.usdcAmount, q.beneficiary)` 호출 및 `UsdcRedeemed` 이벤트 방출.
  - `redeemFromMultipleDeposits(bytes32[] depositIds, uint256[] amounts, ...)`: 개별 예치금 잔여액(`left`)이 부족할 때 복수 완료 예치금에서 합산 `== q.usdcAmount`만큼 분할 `spend()` 실행.

### 4.3 P05 오프체인 환전 엔진 (`internal/exchange/`) & 시퀀스 다이어그램

P05 내부 4개 컴포넌트는 역할·키를 물리적/논리적으로 분리한다:
- `quoter.go` (`K_EXCH_QUOTER`): `FixedRateProvider` 및 오라클 스냅샷 조회. **Circuit Breaker** (`circuit_breaker.go`)가 시세 300초 이상 Stale 또는 직전 기준 대비 `> 300 bps` 급변 시 `tripped = true`로 자동 차단.
- `witness.go` (`K_EXCH_WITNESS`): P07 `chainview` 또는 독립 체인 RPC의 `finalized` 헤더와 로그를 대조하여 `WonPool.Confirmation` 및 `WonRedeem.WitnessAttestation` 서명.
- `relayer.go` (`K_EXCH_RELAYER`): 가스 대납 전용 키로 8283 `WonPool.pay` / `WonReturnVault` 및 11155111 `WonRedeem.redeem` 제출, Nonce/Gas-Bump 관리.
- `reconciler.go`: 5초마다 `ledger.charge_swap_order` / `redeem_swap_order`와 P07 `chainview.active_exchange_summary`를 대조해 누락 건 재제출 또는 알람 생성.

```mermaid
sequenceDiagram
    participant P02 as P02 Tourist App
    participant P01 as NU-54V-DK Hardware or Sim
    participant Q as P05 Quoter and Relayer
    participant W as P05 Independent Witness
    participant CD as Sepolia ChargeDeposit
    participant WP as StableNet WonPool

    Note over P02,WP: Forward Top-Up (Sepolia USDC -> StableNet KRWC)
    P02->>Q: POST /v2/exchange/forward/quote (board, payer, usdcAmount)
    Q->>Q: Check RateCircuitBreaker and FixedRateProvider
    Q-->>P02: ChargeQuote + quoterSig + depositId
    P02->>CD: depositWithAuthorization(depositId, payer, usdcAmount, ...)
    CD-->>W: Observe Deposited event (Fast or Final)
    W->>CD: Verify block finality and balance state
    W-->>Q: Signed Confirmation (sourceBlockHash, witnessSig)
    Q->>WP: WonPool.pay(origin, quote, quoterSig, conf, witnessSig)
    WP-->>P01: Credit TestKRW3009 to board address
```

```mermaid
sequenceDiagram
    participant P02 as P02 Tourist App
    participant P01 as NU-54V-DK Hardware or Sim
    participant Q as P05 Quoter and Relayer
    participant W as P05 Witness and P07
    participant VR as StableNet WonReturnVault
    participant WR as Sepolia WonRedeem
    participant CD as Sepolia ChargeDeposit

    Note over P02,CD: Trip-End Reverse Swap (StableNet KRWC -> Sepolia USDC + Wipe)
    P02->>Q: POST /v2/exchange/reverse/quote (board, beneficiary, wonAmount)
    Q-->>P02: RedeemOrderQuote + quoterSig + redeemId
    P02->>P01: 0x87 NU54_SPEND_RETURN_V2_OP (to=WonReturnVault, amount)
    P01-->>P02: EIP-3009 Authorization Signature (SW1 + PIN)
    P02->>Q: POST /v2/exchange/reverse/submit (quote, quoterSig, authSig)
    Q->>VR: initiateRedeemWithAuthorization(...)
    VR-->>P01: Sweep KRWC out of board (0 KRWC remaining)
    VR-->>W: Emit RedeemInitiated (Finalized on 8283)
    W-->>Q: WitnessAttestation (sourceBlockHash, witnessSig)
    Q->>WR: WonRedeem.redeem(quote, quoterSig, att, witnessSig)
    WR->>CD: ChargeDeposit.spend(originDepositId, usdcAmount, beneficiary)
    CD-->>P02: Send USDC to Tourist Sepolia Address
    opt Device is RENTAL mode
        Q->>P01: 0x8d ZEROIZE_FACTORY_RESET (Signed Post-Return Wipe)
        P01-->>Q: Attested Wipe Proof (Mode FACTORY)
    end
```

---

## 5. 즉시 Tax Refund 차감 결제 & Escrow 수령확인 즉시정산

### 5.1 적용 조건 및 비트-정확 정수 산식 (`commerce-tax.ts` <-> PL/pgSQL `131`)

기존 `commerce-tax.ts`와 `119_tax_free_shop.sql`의 표시 전용 동작을 100% 보존하고, 아래 **5대 조건 모두 참**일 때만 즉시 차감 결제를 수행한다:
1. 지점 `tax_free_shop` 지정번호 유효 (`[0-9A-Za-z-]{4,40}`).
2. `ledger.branch_tax_free_policy.instant_refund_enabled = TRUE`.
3. 구매자 요청에 `touristTaxRefund: { eligible: true, residencyConfirmed: true, passportDigest: "0x...", countryCode: "..." }` 포함.
4. 주문 품목 메타데이터 `tax === 'vat10' && takeAway === true && taxRefund === true`.
5. 적격 품목 총합 `eligibleGross >= min_eligible_units` (기본 `15,000` 원) 및 `<= max_eligible_units` (기본 `1,000,000` 원).

**정수 산식 (`unit = 10^decimals` for KRW, else `10^max(0, decimals-2)`)**:
- `supplyAll = ((vat10Gross * 20n + 11n * unit) / (22n * unit)) * unit`
- `vatAmount = vat10Gross - supplyAll`
- 조건 충족 시:
  - `supplyEligible = ((eligibleGross * 20n + 11n * unit) / (22n * unit)) * unit`
  - `vatEligible = eligibleGross - supplyEligible`
  - `feeAmount = ((vatEligible * BigInt(feeBps)) / (10000n * unit)) * unit` (기본 `feeBps = 0`)
  - `taxRefundDeduction = vatEligible - feeAmount`
- 미충족 시: `feeAmount = 0n`, `taxRefundDeduction = 0n`.
- **`netPayable = grossTotal - taxRefundDeduction`** (이 `netPayable`이 `ledger.sale.amount` 및 `OrderEscrow` 잠금 금액이 됨).

### 5.2 Backoffice Migration `131_instant_tax_refund_and_ops.sql`

```sql
-- 131_instant_tax_refund_and_ops.sql (Additive Only; preserves 001-130 and all existing reserve_order signatures)
DO $roles$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'nu54_p05_exchange') THEN
        CREATE ROLE nu54_p05_exchange NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB;
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'nu54_p05_support') THEN
        CREATE ROLE nu54_p05_support NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB;
    END IF;
END
$roles$;

CREATE TABLE ledger.branch_tax_free_policy (
    branch_id uuid PRIMARY KEY REFERENCES ledger.branch,
    instant_refund_enabled boolean NOT NULL DEFAULT false,
    min_eligible_units ledger.units NOT NULL DEFAULT 15000,
    max_eligible_units ledger.units NOT NULL DEFAULT 1000000,
    refund_fee_bps smallint NOT NULL DEFAULT 0 CHECK (refund_fee_bps BETWEEN 0 AND 2000),
    updated_by uuid,
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(updated_at)),
    CHECK (max_eligible_units >= min_eligible_units)
);

CREATE TABLE ledger.order_tax_summary (
    sale_id uuid PRIMARY KEY,
    branch_id uuid NOT NULL,
    instant_refund_applied boolean NOT NULL,
    tax_free_shop_code text,
    gross_amount ledger.units NOT NULL,
    eligible_gross_amount ledger.units NOT NULL,
    supply_amount ledger.units NOT NULL,
    vat_amount ledger.units NOT NULL,
    fee_amount ledger.units NOT NULL DEFAULT 0,
    deduction_amount ledger.units NOT NULL,
    net_payable_amount ledger.units NOT NULL,
    tourist_country text CHECK (tourist_country IS NULL OR tourist_country ~ '^[A-Z]{2}$'),
    passport_digest bytea CHECK (passport_digest IS NULL OR octet_length(passport_digest) = 32),
    audit_status text NOT NULL DEFAULT 'none' CHECK (audit_status IN ('none','deducted','voided','reported')),
    created_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(created_at)),
    FOREIGN KEY (branch_id, sale_id) REFERENCES ledger.sale(branch_id, id),
    CHECK (net_payable_amount = gross_amount - deduction_amount),
    CHECK (deduction_amount <= vat_amount),
    CHECK ((NOT instant_refund_applied) OR (deduction_amount > 0 AND passport_digest IS NOT NULL))
);
CREATE INDEX order_tax_summary_branch_idx ON ledger.order_tax_summary(branch_id, created_at DESC);

CREATE TABLE ledger.charge_swap_order (
    deposit_id text PRIMARY KEY CHECK (deposit_id ~ '^0x[0-9a-f]{64}$'),
    board_addr text NOT NULL CHECK (board_addr ~ '^0x[0-9a-f]{40}$'),
    payer_addr text NOT NULL CHECK (payer_addr ~ '^0x[0-9a-f]{40}$'),
    usdc_amount ledger.units NOT NULL CHECK (usdc_amount > 0),
    won_amount ledger.units NOT NULL CHECK (won_amount > 0),
    rate ledger.units NOT NULL CHECK (rate > 0),
    quote_expiry timestamptz NOT NULL CHECK (isfinite(quote_expiry)),
    quoter_sig text NOT NULL,
    tx_hash_11155111 text,
    tx_hash_8283 text,
    witness_block_hash text,
    state text NOT NULL CHECK (state IN ('quoted','deposited','witnessed','won_paid','contested','refunded','failed')),
    error_reason text,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp()
);
CREATE INDEX charge_swap_board_idx ON ledger.charge_swap_order(board_addr, created_at DESC);

CREATE TABLE ledger.redeem_swap_order (
    redeem_id text PRIMARY KEY CHECK (redeem_id ~ '^0x[0-9a-f]{64}$'),
    origin_deposit_id text REFERENCES ledger.charge_swap_order(deposit_id),
    board_addr text NOT NULL CHECK (board_addr ~ '^0x[0-9a-f]{40}$'),
    beneficiary_addr text NOT NULL CHECK (beneficiary_addr ~ '^0x[0-9a-f]{40}$'),
    won_amount ledger.units NOT NULL CHECK (won_amount > 0),
    usdc_amount ledger.units NOT NULL CHECK (usdc_amount > 0),
    rate ledger.units NOT NULL CHECK (rate > 0),
    quote_expiry timestamptz NOT NULL CHECK (isfinite(quote_expiry)),
    quoter_sig text NOT NULL,
    tx_hash_8283 text,
    tx_hash_11155111 text,
    witness_block_hash text,
    state text NOT NULL CHECK (state IN ('quoted','won_locked_8283','witnessed','usdc_redeemed_11155111','failed')),
    error_reason text,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp()
);
CREATE INDEX redeem_swap_origin_idx ON ledger.redeem_swap_order(origin_deposit_id);
CREATE INDEX redeem_swap_board_idx ON ledger.redeem_swap_order(board_addr, created_at DESC);

CREATE TABLE ledger.rate_circuit_breaker (
    provider_addr text PRIMARY KEY CHECK (provider_addr ~ '^0x[0-9a-f]{40}$'),
    baseline_rate ledger.units NOT NULL CHECK (baseline_rate > 0),
    current_rate ledger.units NOT NULL CHECK (current_rate > 0),
    deviation_bps integer NOT NULL CHECK (deviation_bps >= 0),
    tripped boolean NOT NULL DEFAULT false,
    tripped_reason text,
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp()
);

CREATE TABLE ledger.support_ticket (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    source_product text NOT NULL CHECK (source_product IN ('p09','p02','p04')),
    p09_escalation_ref uuid UNIQUE,
    branch_id uuid REFERENCES ledger.branch,
    sale_id uuid,
    subject_alias text NOT NULL,
    category text NOT NULL CHECK (category IN ('order_delay','pickup_missed','escrow_dispute','tax_refund','board_pin_lock','swap_stuck','general')),
    severity text NOT NULL CHECK (severity IN ('low','medium','high','critical')),
    status text NOT NULL CHECK (status IN ('open','triaging','resolved','closed')) DEFAULT 'open',
    resolution_playbook text,
    assigned_operator uuid,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp()
);
CREATE INDEX support_ticket_status_idx ON ledger.support_ticket(status, created_at DESC);
CREATE INDEX support_ticket_branch_idx ON ledger.support_ticket(branch_id) WHERE branch_id IS NOT NULL;

CREATE TABLE ledger.support_message (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id uuid NOT NULL REFERENCES ledger.support_ticket(id),
    sender_role text NOT NULL CHECK (sender_role IN ('tourist_ai','operator','system')),
    body text NOT NULL CHECK (length(body) BETWEEN 1 AND 2000),
    created_at timestamptz NOT NULL DEFAULT statement_timestamp()
);
CREATE INDEX support_message_ticket_idx ON ledger.support_message(ticket_id, created_at ASC);

CREATE TABLE ledger.rental_return_settlement (
    assignment_id uuid PRIMARY KEY,
    branch_id uuid NOT NULL REFERENCES ledger.branch,
    device_id text NOT NULL,
    generation bigint NOT NULL CHECK (generation > 0),
    return_evm_addr text CHECK (return_evm_addr ~ '^0x[0-9a-f]{40}$'),
    remaining_krwc ledger.units NOT NULL DEFAULT 0,
    usdc_redeemed ledger.units NOT NULL DEFAULT 0,
    redeem_id text REFERENCES ledger.redeem_swap_order(redeem_id),
    wipe_attestation_hex text,
    state text NOT NULL CHECK (state IN ('pending_sweep','swept_8283','redeemed_11155111','wiped_factory','closed')),
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp()
);
CREATE INDEX rental_return_branch_idx ON ledger.rental_return_settlement(branch_id, state);
```
> 추가 PL/pgSQL 함수 (`131` 내부): `ledger.calculate_instant_tax_refund(...)` 및 `ledger.reserve_order_v3(...)`는 모두 `SECURITY DEFINER SET search_path = pg_catalog, pg_temp`로 작성하며, 기존 `reserve_order` 8/9인자 시그니처와 동작은 100% 보존한다.

### 5.3 `OrderEscrow` 수령확인 즉시 정산 시퀀스

```mermaid
sequenceDiagram
    participant P02 as P02 Tourist App
    participant P01 as NU-54V-DK Hardware or Sim
    participant P04 as P04 Merchant Kiosk
    participant P05 as P05 Commerce and Tax Engine
    participant ESC as OrderEscrow (StableNet 8283)

    P02->>P05: POST /v2/customer/commerce (reserve + touristTaxRefund)
    P05->>P05: Compute Instant Tax Deduction (22000 gross -> 20000 netPayable)
    P05-->>P02: MerchantQuote (amount=20000 KRWC) + TaxBreakdown
    P02->>P01: 0x75 0x76 Review and Approve Escrow Lock (20000 KRWC)
    P01-->>P02: Signed Escrow Lock Authorization
    P02->>ESC: OrderEscrow.lock(quote, confirmer, sig)
    Note over P04,ESC: Pickup Handover -> Delivered -> Instant Release
    P04->>P05: Staff Pickup Scan / Mark Handover
    P05->>ESC: OrderEscrow.markDelivered(merchantId, orderId, merchantSig)
    ESC-->>P02: OrderDelivered Event -> Show Instant Confirm Receipt UI
    P02->>ESC: OrderEscrow.release(merchantId, orderId, confirmerSig)
    ESC-->>P04: Instant 20000 KRWC Payout to Merchant Beneficiary
```

---

## 6. AI 실시간 상담·개인화 추천·지도 기반 관광·예약 선결제·여행 동선/기억 관리 (P09 + P02 + P05)

### 6.1 P09 Migration `020_travel_concierge_and_memories.sql`

```sql
-- 020_travel_concierge_and_memories.sql (Additive extension over 004..019)
ALTER TABLE travel_private.policy DROP CONSTRAINT policy_purpose_check;
ALTER TABLE travel_private.policy ADD CONSTRAINT policy_purpose_check
    CHECK (purpose IN ('location','voice','transcription','recommendation','review','challenge','profile','concierge','memories'));

ALTER TABLE travel_private.policy DROP CONSTRAINT policy_check;
ALTER TABLE travel_private.policy ADD CONSTRAINT policy_check
    CHECK (max_lifetime_seconds <= CASE purpose
        WHEN 'location' THEN 2592000 WHEN 'voice' THEN 604800
        WHEN 'transcription' THEN 2592000 WHEN 'recommendation' THEN 1209600
        WHEN 'profile' THEN 7776000 WHEN 'concierge' THEN 2592000
        ELSE 31536000 END);

DO $roles$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'nu54_p09_concierge') THEN
        CREATE ROLE nu54_p09_concierge NOLOGIN NOSUPERUSER NOCREATEROLE NOCREATEDB NOBYPASSRLS;
    END IF;
END
$roles$;

CREATE TABLE travel_private.traveler_profile (
    subject_ref uuid PRIMARY KEY,
    consent_revision bigint NOT NULL CHECK (consent_revision > 0),
    travel_style text NOT NULL DEFAULT 'balanced' CHECK (travel_style IN ('foodie','culture','shopping','nature','nightlife','family','balanced')),
    trip_purpose text NOT NULL DEFAULT 'leisure' CHECK (trip_purpose IN ('leisure','business','medical','transit','study')),
    companions text NOT NULL DEFAULT 'solo' CHECK (companions IN ('solo','couple','family','friends')),
    budget_tier text NOT NULL DEFAULT 'moderate' CHECK (budget_tier IN ('budget','moderate','premium','luxury')),
    daily_budget_won bigint NOT NULL DEFAULT 150000 CHECK (daily_budget_won > 0),
    home_country text NOT NULL DEFAULT 'US' CHECK (home_country ~ '^[A-Z]{2}$'),
    preferred_lang text NOT NULL DEFAULT 'en' CHECK (preferred_lang IN ('ko','en','ja','zh')),
    dietary_tags text[] NOT NULL DEFAULT '{}',
    accessibility_needs text[] NOT NULL DEFAULT '{}',
    accommodation_name text,
    accommodation_lat double precision CHECK (accommodation_lat IS NULL OR accommodation_lat BETWEEN -90 AND 90),
    accommodation_lng double precision CHECK (accommodation_lng IS NULL OR accommodation_lng BETWEEN -180 AND 180),
    arrival_at timestamptz,
    departure_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    CHECK ((accommodation_lat IS NULL) = (accommodation_lng IS NULL))
);

CREATE TABLE travel_private.concierge_session (
    subject_ref uuid NOT NULL,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    consent_revision bigint NOT NULL CHECK (consent_revision > 0),
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 160),
    linked_sale_id uuid,
    linked_branch_id uuid,
    linked_place_id text,
    state text NOT NULL DEFAULT 'active' CHECK (state IN ('active','resolved','escalated','closed')),
    escalation_ticket_id uuid,
    last_message_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    PRIMARY KEY (subject_ref, id)
);
CREATE INDEX concierge_session_recent_idx ON travel_private.concierge_session(subject_ref, last_message_at DESC);

CREATE TABLE travel_private.concierge_message (
    subject_ref uuid NOT NULL,
    session_id uuid NOT NULL,
    seq integer NOT NULL CHECK (seq > 0),
    role text NOT NULL CHECK (role IN ('user','assistant','system_playbook','operator')),
    body text NOT NULL CHECK (length(body) BETWEEN 1 AND 4000),
    structured_actions jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    PRIMARY KEY (subject_ref, session_id, seq),
    FOREIGN KEY (subject_ref, session_id) REFERENCES travel_private.concierge_session(subject_ref, id) ON DELETE CASCADE
);

CREATE TABLE travel_private.issue_escalation_outbox (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    subject_ref uuid NOT NULL,
    session_id uuid NOT NULL,
    p05_ticket_id uuid,
    category text NOT NULL,
    severity text NOT NULL,
    context_snapshot jsonb NOT NULL,
    dispatch_state text NOT NULL DEFAULT 'pending' CHECK (dispatch_state IN ('pending','sent','acked','failed')),
    attempts integer NOT NULL DEFAULT 0,
    next_retry_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    FOREIGN KEY (subject_ref, session_id) REFERENCES travel_private.concierge_session(subject_ref, id)
);
CREATE INDEX escalation_outbox_retry_idx ON travel_private.issue_escalation_outbox(dispatch_state, next_retry_at);

CREATE TABLE travel_private.travel_memory (
    subject_ref uuid NOT NULL,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    consent_revision bigint NOT NULL CHECK (consent_revision > 0),
    place_id text,
    branch_id uuid,
    sale_id uuid,
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 160),
    note text NOT NULL DEFAULT '',
    mood text NOT NULL DEFAULT 'happy' CHECK (mood IN ('happy','amazed','relaxed','hungry','challenged')),
    lat double precision CHECK (lat IS NULL OR lat BETWEEN -90 AND 90),
    lng double precision CHECK (lng IS NULL OR lng BETWEEN -180 AND 180),
    visited_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    expense_won bigint NOT NULL DEFAULT 0 CHECK (expense_won >= 0),
    delete_after timestamptz NOT NULL,
    PRIMARY KEY (subject_ref, id),
    CHECK ((lat IS NULL) = (lng IS NULL))
);
CREATE INDEX travel_memory_timeline_idx ON travel_private.travel_memory(subject_ref, visited_at DESC);

CREATE TABLE travel_private.trip_recap (
    subject_ref uuid NOT NULL,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    trip_title text NOT NULL,
    start_at timestamptz NOT NULL,
    end_at timestamptz NOT NULL,
    total_places integer NOT NULL CHECK (total_places >= 0),
    total_spent_won bigint NOT NULL CHECK (total_spent_won >= 0),
    highlights jsonb NOT NULL DEFAULT '[]'::jsonb,
    narrative_summary text NOT NULL,
    generated_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    PRIMARY KEY (subject_ref, id)
);
```

### 6.2 하이브리드 개인화 추천 & 지도 기반 KRWC 예약 선결제 & AI 컨시어지

1. **하이브리드 개인화 추천 엔진 (`recommendation.go`)**:
   - **Stage 1 (Deterministic Score 0..100)**: 숙소 앵커 거리 Haversine(30점) + 여행 스타일/목적 매칭(25점) + 식이/접근성 필터(하드 배제) + 영업시간 & `OrderEscrow` 예약 가능(`+15`) & 즉시 Tax-Free 매장(`+10`) + 일일 예산 적합도(`+20`).
   - **Stage 2 (Ollama Reranker)**: Stage 1 상위 12개 장소의 익명 메타데이터(ID, 카테고리, 거리, 예산 적합)와 익명 취향 태그만 LLM에 전달(개인키/여권/정확한 숙소주소/subjectRef 배제). LLM 타임아웃(1.5초) 또는 불가용 시 Stage 1 점수로 즉시 폴백.
2. **지도 기반 주변 관광·매장 탐색 및 KRWC OrderEscrow 예약 선결제 (`TravelMap.tsx` + `TravelReservationModal.tsx`)**:
   - 지도 핀 선택 시 P09 장소 정보와 P05 매장 정보(`branch_ref`, `capabilities`의 `'booking'`/`'pickup'`, `instantTaxRefund` 지원 여부)를 결합 표시.
   - 관광객은 시간 슬롯·인원 선택 -> P05 `/v2/customer/commerce` `travel_hold` + 즉시 Tax Refund 옵션 선택 -> NU-54V-DK 하드월렛(`0x75`/`0x76`)으로 `OrderEscrow.lock` 예약금/전액 KRWC 선결제 -> 방문 완료 시 P09 `travel_memory`에 자동/수동 방문 기억 및 지출액 연동.
3. **실시간 AI 컨시어지 · 문제 해결 · P05 에스컬레이션**:

```mermaid
sequenceDiagram
    participant P02 as P02 Tourist App
    participant P09 as P09 Travel AI Concierge
    participant LLM as Ollama LLM Local
    participant P05 as P05 Support and Commerce
    participant Ops as P05 Operator Web

    P02->>P09: POST /v1/private/concierge/messages (sessionId, text, saleId?)
    P09->>P09: Enforce require_consent concierge and fenced check
    P09->>P05: Lookup non-PII order or escrow status if saleId linked
    P09->>LLM: PII-scrubbed prompt (status + user question + playbook schemas)
    LLM-->>P09: Answer + Structured Action Playbook
    P09-->>P02: Instant AI Resolution + One-Tap Action Buttons
    alt Needs Human Operator or Tourist taps Escalate
        P02->>P09: POST /v1/private/concierge/escalate
        P09->>P05: POST /v2/internal/support/escalate (Outbox retryable)
        P05-->>P09: ticketId + status=open
        Ops->>P05: Resolve in SupportQueue.tsx (Escrow / Pickup / Refund action)
        P05->>P09: Sync Ticket Resolution Status
        P09-->>P02: Update Concierge Session with Operator Resolution
    end
```

---

## 7. 인덱서(P07) & 운영/가맹점 웹 콘솔(P05/web) 확장 설계

### 7.1 P07 Indexer Migration `022_charge_exchange_index.sql`

```sql
-- 022_charge_exchange_index.sql (Additive over 001..021)
ALTER TABLE chainview.observed_event DROP CONSTRAINT observed_event_kind_check;
ALTER TABLE chainview.observed_event ADD CONSTRAINT observed_event_kind_check
    CHECK (kind IN ('paid','refunded','invalidated','cashout','rental',
                    'locked','delivered','disputed','released','cancelled','claim-skipped',
                    'charge_deposited','won_paid','redeem_initiated','usdc_redeemed'));

CREATE TABLE chainview.exchange_deposit_fact (
    generation_id uuid NOT NULL REFERENCES chainview.generation,
    deposit_id text NOT NULL CHECK (deposit_id ~ '^0x[0-9a-f]{64}$'),
    payer_addr text NOT NULL,
    board_addr text NOT NULL,
    usdc_amount numeric NOT NULL CHECK (usdc_amount > 0),
    rate numeric NOT NULL CHECK (rate > 0),
    state text NOT NULL CHECK (state IN ('open','contested','completed','refunded','spent')),
    contest_until bigint NOT NULL CHECK (contest_until >= 0),
    tx_hash text NOT NULL,
    block_height bigint NOT NULL CHECK (block_height >= 0),
    PRIMARY KEY (generation_id, deposit_id)
);
CREATE INDEX exchange_deposit_board_idx ON chainview.exchange_deposit_fact(generation_id, board_addr);

CREATE TABLE chainview.exchange_redeem_fact (
    generation_id uuid NOT NULL REFERENCES chainview.generation,
    redeem_id text NOT NULL CHECK (redeem_id ~ '^0x[0-9a-f]{64}$'),
    origin_deposit_id text,
    board_addr text NOT NULL,
    beneficiary_addr text NOT NULL,
    won_amount numeric NOT NULL CHECK (won_amount > 0),
    asset_amount numeric NOT NULL CHECK (asset_amount > 0),
    usdc_amount numeric NOT NULL CHECK (usdc_amount > 0),
    rate numeric NOT NULL CHECK (rate > 0),
    state text NOT NULL CHECK (state IN ('initiated_8283','attested','redeemed_11155111')),
    tx_hash_8283 text,
    tx_hash_11155111 text,
    block_height bigint NOT NULL CHECK (block_height >= 0),
    PRIMARY KEY (generation_id, redeem_id)
);
CREATE INDEX exchange_redeem_board_idx ON chainview.exchange_redeem_fact(generation_id, board_addr);

CREATE VIEW chainview.active_exchange_summary WITH (security_barrier = true) AS
SELECT s.chain_ref, d.deposit_id, d.board_addr, d.payer_addr, d.usdc_amount, d.rate, d.state, d.block_height
FROM chainview.exchange_deposit_fact d
JOIN chainview.read_target t ON t.generation_id = d.generation_id
JOIN chainview.generation g ON g.id = d.generation_id
JOIN chainview.stream s ON s.id = t.stream_id
WHERE g.state = 'ready' AND d.block_height <= g.finalized_height;

GRANT SELECT ON chainview.exchange_deposit_fact, chainview.exchange_redeem_fact, chainview.active_exchange_summary
    TO nu54_p07_reconcile, nu54_p07_explorer;
```

### 7.2 통합 데이터베이스 ERD (P05 `131` + P07 `022` + P09 `020`)

```mermaid
erDiagram
    LEDGER_BRANCH ||--o| BRANCH_TAX_FREE_POLICY : "configures"
    LEDGER_SALE ||--o| ORDER_TAX_SUMMARY : "records"
    BRANCH_TAX_FREE_POLICY {
        uuid branch_id PK
        boolean instant_refund_enabled
        numeric min_eligible_units
        numeric max_eligible_units
        smallint refund_fee_bps
    }
    ORDER_TAX_SUMMARY {
        uuid sale_id PK
        uuid branch_id FK
        boolean instant_refund_applied
        numeric gross_amount
        numeric vat_amount
        numeric deduction_amount
        numeric net_payable_amount
        bytea passport_digest
    }
    CHARGE_SWAP_ORDER ||--o{ REDEEM_SWAP_ORDER : "redeemed_by"
    CHARGE_SWAP_ORDER {
        text deposit_id PK
        text board_addr
        text payer_addr
        numeric usdc_amount
        numeric won_amount
        text state
    }
    REDEEM_SWAP_ORDER {
        text redeem_id PK
        text origin_deposit_id FK
        text beneficiary_addr
        numeric won_amount
        numeric usdc_amount
        text state
    }
    EXCHANGE_DEPOSIT_FACT {
        uuid generation_id PK
        text deposit_id PK
        numeric usdc_amount
        text state
        bigint block_height
    }
    EXCHANGE_REDEEM_FACT {
        uuid generation_id PK
        text redeem_id PK
        text origin_deposit_id
        numeric usdc_amount
        text state
    }
    TRAVELER_PROFILE ||--o{ CONCIERGE_SESSION : "opens"
    CONCIERGE_SESSION ||--o{ CONCIERGE_MESSAGE : "contains"
    CONCIERGE_SESSION ||--o| ISSUE_ESCALATION_OUTBOX : "dispatches"
    ISSUE_ESCALATION_OUTBOX ||--o| SUPPORT_TICKET : "opens"
    TRAVELER_PROFILE ||--o{ TRAVEL_MEMORY : "logs"
    TRAVELER_PROFILE ||--o{ TRIP_RECAP : "creates"
    TRAVELER_PROFILE {
        uuid subject_ref PK
        text travel_style
        text trip_purpose
        bigint daily_budget_won
        float8 accommodation_lat
        float8 accommodation_lng
    }
    CONCIERGE_SESSION {
        uuid subject_ref PK
        uuid id PK
        uuid linked_sale_id
        text state
    }
    SUPPORT_TICKET {
        uuid id PK
        uuid p09_escalation_ref
        uuid sale_id
        text category
        text status
    }
    TRAVEL_MEMORY {
        uuid subject_ref PK
        uuid id PK
        text place_id
        bigint expense_won
        timestamptz visited_at
    }
```

### 7.3 P05 Web (`products/p05-operations-backoffice/web/`) & P04 Kiosk UX 확장

- **P05 Web 콘솔 (`App.tsx` + 신규 컴포넌트)**:
  1. `StoreState.tsx` & `MenuTax.tsx` 확장: 지점별 **즉시 Tax Refund 차감 활성화(`instantTaxRefund`)**, 최소(15,000원)/최대(1,000,000원) 한도, 수수료(`0~2000 bps`) 설정 및 메뉴별 예상 차감액·실결제액 프리뷰.
  2. `ExchangeOps.tsx` (`exchange` 탭): `ChargeDeposit` / `WonPool` / `WonReturnVault` 실시간 풀 잔액, `FixedRateProvider` 환율 및 괴리 bps, 서킷 브레이커 토글, Forward/Reverse 스왑 및 Reconciler 불일치 테이블.
  3. `SupportQueue.tsx` (`support` 탭): P09 에스컬레이션 큐, 연계 주문·에스크로 상세 패널, 원클릭 해결 플레이북 및 응답 전송.
  4. `RentalReturnConsole.tsx` (`rental` 탭 통합/연장): 대여 기기 잔여액 스윕 상태(`0x87`/`0x88`/`0x89`) -> `WonRedeem` 상환 상태 -> `0x8d` 서명된 `wipeProof` 검증 -> 최종 대여 정산 종결.
- **P04 Kiosk (`products/p04-merchant-kiosk/`)**:
  - `TaxRefundBanner.tsx` [NEW] + `MerchantScreen.tsx` / `pay.ts` / `ReceiptPrint.tsx` 확장: 관광객 QR/옵트인 선언 시 즉시 차감 내역(`공급가액 / 부가세 / 즉시환급 차감 / 실결제액`)을 화면과 영수증에 동시 출력하고 `netPayable` 금액으로 `MerchantQuote` 생성.

---

## 8. CISO 보안 위협 모델 (STRIDE · 키 격리 · 권한 분리 · 장애 복구)

### 8.1 STRIDE 위협 모델 매트릭스

| STRIDE | 위협 시나리오 | 핵심 방어 통제 (Defense-in-Depth) |
| :--- | :--- | :--- |
| **Spoofing** | 가짜 BLE 기기 또는 위조 시뮬레이터가 정상 보드 사칭 | C1/C2 상호 인증 + `0x85` Per-Account Ownership Proof + `0x8d` 제조사 불변 `device_key` 서명 증명 |
| **Tampering** | Relayer가 `WonRedeem` 시 환율/수취주소/수량 변조 | `WonRedeem.sol` 내부 EIP-712 `quoterSig` + `witnessSig` 이중 검증 + `ChargeDeposit.spenderCodeHash` 코드해시 강제 검증 |
| **Tampering** | 잠금 보드(`0x7fffffff`) 또는 변조 앱이 공격자 주소로 `0x87`–`0x89` 스윕 시도 | **칩 내부 정책 강제**: `0x87`/`0x88`은 `0x7a` 기등록 주소로만, `0x89`는 `0x8b` 기등록 BTC 스크립트/자기 Change로만 서명 |
| **Repudiation** | 가맹점이 즉시 Tax Refund 차감 후 원가/면세 증빙 부인 | `ledger.order_tax_summary`에 불변 원가·VAT·차감액·실결제액·`passport_digest`를 `sale_id`와 원자적으로 락인 기록 |
| **Info Disclosure** | 여권번호·숙소 위치·AI 상담내역 LLM/DB 유출 | Salted SHA-256 `passport_digest`만 저장. Ollama 호출 전 PII Scrubber 적용. P09 동의 철회 시 `fenced()` 즉시 차단 및 파기 |
| **DoS** | 오라클 급등락·LLM 장애·가스 급등으로 서비스 중단 | `RateCircuitBreaker`(5분 Stale / 3% 괴리 자동 중단), `WonRedeem` 일일/건당 한도, Ollama 1.5s 타임아웃 시 Stage 1 결정론적 폴백 |
| **Elevation** | Kiosk 인증서·P07 Read Role이 Operator/Exchange/Support 권한 침탈 | DB Role 엄격 분리(`nu54_p05_commerce`, `nu54_p05_staff`, `nu54_p05_exchange`, `nu54_p05_support`), `authority.Scope` 이중 검사 |

### 8.2 키 격리 및 권한 분리 매트릭스

| 키 / 권한 식별자 | 보관 위치 | 허용 권한 | 절대 금지 사항 |
| :--- | :--- | :--- | :--- |
| **`K_DEVICE_HW`** | NU-54V-DK 하드웨어 보안 영역 | `0x8d` 기기 신원 및 Wipe 증명 서명 | 지출/토큰 트랜잭션 서명 금지, 공장 초기화로도 소거 불가 |
| **`K_USER_BIP39`** | PSA ITS (`0x5573`) | 사용자 핀+SW1 승인 시 파생 서명 | 칩 외부 평문 반출 절대 금지, Rental 반납 시 `0x8d` 완전 파기 |
| **`K_EXCH_QUOTER`** | P05 Quoter Signer (격리 프로세스) | `ChargeQuote`/`RedeemOrderQuote` EIP-712 서명 | 온체인 가스비 보유 및 `Witness`/`Relayer` 역할 겸임 금지 |
| **`K_EXCH_WITNESS`** | P05 Witness Signer (SHA-256 고정) | 소스체인 블록 파이널리티 검증 `WitnessAttestation` 서명 | P05 내부 미확정 DB만 보고 서명 금지 (반드시 온체인 finalized 검증) |
| **`K_EXCH_RELAYER`** | P05 Relayer Gas Account | `WonPool.pay` / `WonReturnVault` / `WonRedeem` 브로드캐스트 | Arbiter/Faucet/Quoter/Witness 키와 절대 동일 주소 금지 |
| **`K_ESCROW_ARBITER`** | P05 Dispute Resolver (`settlement.go:377`) | `OrderEscrow.resolve` 분쟁 중재 | GasAccount/Faucet과 분리(`settlement.go:383` 강제) |

**장애 복구 매트릭스**:
- *Wipe 도중 전원 상실*: `WIPE_JOURNAL_UID.pending == 1` 탐지 -> 부팅 즉시 BLE/결제 봉쇄 후 재소거 완료.
- *Sepolia Fast 예치 Reorg*: `WonPool` 미지급 또는 `ChargeDeposit` 컨테스트 기간 환불 + P07 `chainview.incident` 자동 세대 격리(`held`).
- *8283 반납 후 Sepolia `WonRedeem` Tx 실패*: 8283 이벤트는 불변이므로 P05 `Reconciler`가 5초 주기 자동 재제출, 수동 복구는 Ops Web `ExchangeOps` 지원.

---

## 9. 중복 없는 병렬 구현 모듈 소유권 매트릭스 (M1 ~ M6) & 동결 공유 계약

6개 구현 에이전트(M1–M6)가 **단 하나의 파일도 공동 수정하지 않고** 완전 병렬로 개발할 수 있도록 배타적 파일 소유권을 아래와 같이 동결한다.

### 9.1 배타적 모듈 파일 소유권 (Zero-Overlap Disjoint File Matrix)

| 모듈 | 담당 도메인 | 독점 소유 파일 및 디렉터리 (Exclusive File Ownership) | 수정 금지 영역 |
| :--- | :--- | :--- | :--- |
| **M1** | **Firmware & V2 Sim** | • `products/p01-device-firmware/core/include/{nu54_spending.h,nu54_spend_accounts.h,nu54_hw_v2.h}`<br>• `products/p01-device-firmware/core/src/{nu54_spending.c,nu54_spend_accounts.c,nu54_hw_v2.c}`<br>• `products/p01-device-firmware/app/src/{device_spending_hd.c,device_spending_hd.h,device_spending.c,device_pilot.c,board_io.c,status_led.c}`<br>• `products/p01-device-firmware/test/{CMakeLists.txt,test_spending_v2_return.c,test_hw_telemetry.c,test_mode_lifecycle.c}`<br>• `packages/protocol/c/include/nu54_hw_v2.h`<br>• `packages/device-sim/src/index.ts`, `packages/device-sim/src/v2/*`, `packages/device-sim/test/spendingDeviceV2.test.ts` | `packages/protocol/ts/**`, `p02-user-app/**` |
| **M2** | **Contracts, ABI & P07 Indexer** | • `products/p06-stablenet-contracts/src/charge/{RedeemTypes.sol,WonRedeem.sol,WonReturnVault.sol}`<br>• `products/p06-stablenet-contracts/script/DeployRedeem.s.sol`<br>• `products/p06-stablenet-contracts/test/{WonRedeem.t.sol,WonReturnVault.t.sol,DualChainSwapFlow.t.sol}`<br>• `packages/contracts-abi/tools/generate.py`, `packages/contracts-abi/{abi,ts,go}/**`<br>• `products/p07-indexer/**` (`migrations/022_charge_exchange_index.sql`, `internal/ingest/charge_events.go`, `internal/chainview/charge_exchange.go`, `public_charge.go`, `cmd/indexer/*`) | 기배포 `.sol` 원본, `P05/**`, `P09/**` |
| **M3** | **P05 Backend & Shared Protocol** | • `packages/protocol/ts/src/{commerce-tax.ts,commerce-v2.ts,v2.ts,index.ts}`<br>• `packages/protocol/go/charge/*`, `packages/protocol/v2/service-contracts.json`<br>• `products/p05-operations-backoffice/internal/store/migrations/131_instant_tax_refund_and_ops.sql`<br>• `products/p05-operations-backoffice/internal/commerce/*` (`order_state.go`, `operator_catalog.go`, `quote.go`, `customer_entrance.go`, `tax_refund.go`, `support_ops.go`)<br>• `products/p05-operations-backoffice/internal/exchange/*`<br>• `products/p05-operations-backoffice/internal/settlement/{wallet_return.go,rental_redeem.go}`<br>• `products/p05-operations-backoffice/cmd/opsd/*` | `products/p05-operations-backoffice/web/**`, `001–130` 과거 마이그레이션 |
| **M4** | **P09 Travel AI & Memories** | • `products/p09-travel-ai/**` (`migrations/020_travel_concierge_and_memories.sql`, `internal/records/{recommendation.go,consent.go,concierge.go,profile.go,memories.go}`, `cmd/recordsd/main.go`, `*_test.go`) | `P05/**`, `P02/**`, `001–019` 과거 마이그레이션 |
| **M5** | **P05 Ops Web & P04 Kiosk** | • `products/p05-operations-backoffice/web/**` (`src/App.tsx`, `StoreState.tsx`, `MenuTax.tsx`, `taxes.ts`, `Fleet.tsx`, `ExchangeOps.tsx`, `SupportQueue.tsx`, `RentalReturnConsole.tsx`, `test/*`, `e2e/*`)<br>• `products/p04-merchant-kiosk/**` (`src/kiosk/{MerchantScreen.tsx,pay.ts,receipt.ts,ReceiptPrint.tsx,TaxRefundBanner.tsx}`, `test/*`) | `P05` Go 백엔드, `packages/protocol/**`, `P02/**` |
| **M6** | **P02 Tourist Mobile Super-App** | • `products/p02-user-app/**` (`src/App.tsx`, `src/wallet/{hwV2Wire.ts,ownerWire.ts,ownerSession.ts,BoardLife.tsx,RenterReturnStatus.tsx,ChargeSwapScreen.tsx,TripEndReturnScreen.tsx}`, `src/merchant/{CustomerOrders.tsx,OrderPayment.tsx,TaxFreeCheckoutCard.tsx}`, `src/travel/*`, `test/*`) | `packages/device-sim/**`, `packages/protocol/**`, `P04`, `P05`, `P09` |

### 9.2 동결 공유 인터페이스 계약 (Frozen Shared Contracts)

- **Shared Firmware Opcodes & Wire (`M1` 제공 <-> `M6` 구현 `hwV2Wire.ts`)**:
  - `0x87` (`NU54_SPEND_RETURN_V2_OP`), `0x88` (`NU54_SPEND_RETURN_EVM_OP`), `0x89` (`NU54_SPEND_RETURN_BTC_OP`), `0x8b` (`NU54_SPEND_SET_BTC_RETURN_OP`), `0x8c` (`NU54_HW_TELEMETRY_OP`), `0x8d` (`NU54_MODE_LIFECYCLE_OP`), `0x7f` `75B` bitmask (`0x01|0x02|0x04|0x08|0x10|0x20|0x40|0x80`).
- **Shared TypeScript (`packages/protocol/ts/src/commerce-tax.ts` & `commerce-v2.ts`)**:
  - `TouristTaxDeclaration`: `{ eligible: boolean; countryCode: string; passportDigest: string }`
  - `TaxBreakdown`: `{ instantRefundApplied: boolean; grossTotal: bigint; eligibleGross: bigint; supplyAmount: bigint; vatAmount: bigint; feeAmount: bigint; taxRefundDeduction: bigint; netPayable: bigint }`
  - `CommerceOrderState` 추가 필드: `instantTaxRefund?: { enabled: true; minWon?: string; maxWon?: string; feeBps?: number }`
- **Shared P05 Exchange & Support HTTP API (`M3` 제공 -> `M4`/`M5`/`M6` 호출)**:
  - `POST /v2/exchange/forward/quote` -> `{ depositId, quote, quoterSig, chargeDepositAddr, wonPoolAddr, usdcAddr, rate, expiresAt }`
  - `GET /v2/exchange/status/{depositId}` -> `{ state, depositId, redeemId?, usdcAmount, wonAmount, txHash11155111?, txHash8283?, errorReason? }`
  - `POST /v2/exchange/reverse/quote` -> `{ redeemId, quote, quoterSig, returnVaultAddr, krwcAddr, chargeDepositAddr }`
  - `POST /v2/exchange/reverse/submit` -> `{ redeemId, txHash8283, txHash11155111?, state }`
  - `GET /v2/operations/exchange/overview` / `POST /v2/operations/exchange/circuit-breaker`
  - `POST /v2/internal/support/escalate` / `GET /v2/operations/support/tickets` / `POST /v2/operations/support/tickets/{id}/action`
  - `POST /v2/operations/rental/{branch}/{device}/redeem-wipe`
- **Shared P07 Chainview API (`M2` 제공 -> `M3`/`M5` 조회)**:
  - `GET /v2/explorer/exchange` -> `{ deposits: ExchangeDepositFact[], redeems: ExchangeRedeemFact[] }`
- **Shared P09 Private Travel API (`M4` 제공 -> `M6` 호출)**:
  - `GET /v1/private/profile`, `PUT /v1/private/profile`
  - `POST /v1/private/concierge/sessions`, `POST /v1/private/concierge/messages`, `POST /v1/private/concierge/escalate`, `GET /v1/private/concierge/sessions/{id}`
  - `GET /v1/private/memories`, `POST /v1/private/memories`, `POST /v1/private/recap/generate`, `GET /v1/private/recap`

---

## 10. 독립 검증 계획 (Hydrogen Tier Verification Matrix)

실제 로컬 체인(Dual-Anvil), PostgreSQL 17, C 호스트 테스트, live HTTP 서버, Jest 및 **실제 Google Chrome (Chrome DevTools Protocol, CDP)** 으로 End-to-End 검증을 수행한다.

| 검증 계층 | 대상 | 실행 도구 및 구체적 검증 시나리오 | 합격 기준 (Pass Criteria) |
| :--- | :--- | :--- | :--- |
| **1. Foundry & Dual-Anvil** | M2, M3 | `forge test` (`WonRedeem.t.sol`, `WonReturnVault.t.sol`, `DualChainSwapFlow.t.sol`) + Anvil-A(`11155111`) / Anvil-B(`8283`) 실트랜잭션 E2E | Forward USDC 예치 -> `WonPool.pay` KRWC 지급 -> `WonReturnVault` `0x87` 반납 -> Witness -> `WonRedeem` -> `ChargeDeposit.spend` USDC 회수 전 과정 0 실패 |
| **2. Firmware & V2 Sim** | M1 | `make -C products/p01-device-firmware test` + `pnpm --filter @nu54/device-sim test` | `0x87`–`0x8d` 바이너리 코덱/정책, 미등록 반납주소 거절, PIN 10회 잠금(`0x7fffffff`)->SW1 반납(`0x7ffffffe`), Wipe 중 전원차단 복구 및 서명 증명 통과 |
| **3. Go + Postgres 17** | M2, M3, M4 | `psql`로 마이그레이션 `131`, `022`, `020` 실적용 후 P05/P07/P09 `go test ./...` | 최소 권한 Role 격리, 기존 `reserve_order` Display-Only 테스트 100% 통과, 즉시 Tax-Free `netPayable` 원자성, Circuit Breaker 트립 검증 |
| **4. RN Jest & Typecheck** | M5, M6 | `p02-user-app` 및 `p04-merchant-kiosk` Jest + `tsc --noEmit` | 즉시 차감 영수증 일치, `markDelivered` -> `OrderEscrow.release` 즉시 정산, 4-SW/4-LED 텔레메트리 UI 및 AI 컨시어지/기억 저널 상태 전이 통과 |
| **5. Real Chrome via CDP** | M3, M4, M5 | 실제 `opsd` + `indexer` + `recordsd` + `P05/web` 기동 후 Google Chrome CDP(`Page`, `Runtime`, `Network`, `DOM`) 기반 라이브 E2E | 콘솔 에러 0건, `StoreState`/`MenuTax` 즉시 Tax-Free 설정 저장 및 새로고침 영속성, `ExchangeOps` 실시간 풀/환율/서킷브레이커 표시, `SupportQueue` P09 티켓 수신·해결, `RentalReturnConsole` 반납->역환전->Wipe 검증 통과 |

---
> **설계 동결 서명 (Design Freeze Ready)**: 본 문서는 M1–M6 병렬 구현의 유일한 단일 진실 원천(Single Source of Truth)이며, 모든 구현 에이전트는 본 명세서 제3장·제4장·제5장·제9장의 바이너리/Solidity/SQL/HTTP 계약을 엄격히 준수해야 한다.
