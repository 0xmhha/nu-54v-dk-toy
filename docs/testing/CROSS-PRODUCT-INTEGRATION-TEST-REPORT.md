# NU-54V-DK 전 제품 간 유기적 통합 테스트 결과 보고서 (`TC-INT-01` ~ `TC-INT-10`)

- **작성일**: `2026-12-03`
- **기준 커밋 및 수정 패스**: 베이스 커밋 `8b74e26d` + 크로스-프로덕트 결함 수정 패스(`deploy/demo`, `products/p05-operations-backoffice`, `products/p07-indexer`, `products/p10-platform/database/test_owner_migrations.sql`)
- **종합 판정**: **`10 / 10 TC-INT PASS (100%)`** (포트 완전 격리 병렬 4개 스위트 `X1`–`X4` 실측 및 수정 후 전수 재검증 통과)
- **마스터 테스트 매뉴얼 승격 현황**: **`75 / 82` 검증 완료 (`TC-INT` 10건 신규 `[x]` 승격, 하드웨어·일정·클라우드 게이트 7건만 미체크 유지)**
- **연관 문서**:
  - [ALL-PRODUCTS-TEST-CASE-MANUAL.md](./ALL-PRODUCTS-TEST-CASE-MANUAL.md)
  - [VERIFICATION-RESULTS-REPORT.md](./VERIFICATION-RESULTS-REPORT.md)
  - [TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md](../design-v3/TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md)

---

## 1. 총괄 요약 (Executive Summary)

본 보고서는 NU-54V-DK 플랫폼의 `10 + 1` 제품(`P01-Sim`, `P01-FW`, `P02`, `P03`, `P04`, `P05`, `P06`, `P07`, `P08`, `P09`, `P10`, `deploy/demo`)이 **실제 네트워크·단일 오리진 게이트웨이·WebSocket·mTLS·HMAC·Google Chrome CDP·Android 에뮬레이터(`emulator-5580`)·Dual-Anvil(`11155111`/`8283`)·PostgreSQL 15** 경계를 넘나들며 유기적으로 동작하는지 검증한 `TC-INT-01` ~ `TC-INT-10` 실측 결과를 기록한다.

- **포트 격리 병렬 실행 체계**: 상호 간섭 없는 **4개 격리 스위트(`X1`~`X4`)**를 구성하여 실제 데몬, 브라우저, 에뮬레이터, 로컬 블록체인 및 일회용 PostgreSQL 15 인스턴스를 실기동 검증하였다.
- **실행 중 포착 및 완전 종결 내역**: 라이브 크로스-프로덕트 실행 과정에서 **실제 코드 결함 7건**과 **테스트 매뉴얼 스니펫 갭 3건**을 포착하였으며, **10건 모두 코드/매뉴얼 수정 후 독립 재검증까지 `100% PASS`**로 종결하였다. (저위험 비치명적 UI 로그 관측 1건 별도 기록)
- **시크릿·안전 불변식 준수**: 전 구간 검증에서 실물 태블릿 미접촉(`emulator-5580` 격리), 22:00 KST 이전 물리 보드 플래싱 미실행, API 키·개인키·HMAC 시크릿 로그/저장소 유출 **0건**, 테스트 종료 후 고아 리스너·임시 프로세스 **0건**을 확인하였다.

---

## 2. 제품 간 유기적 통합 커버리지 매트릭스 (`P01-Sim` ~ `P10` + `deploy/demo`)

| 제품 / 계층 | 유기적 연동 대상 | 검증된 경계 계약·메커니즘 | 검증 TC |
| :--- | :--- | :--- | :---: |
| **`P01-Sim`** (`p01-device-simulator`) | `deploy/demo`, `P05 opsd`, `P05 Web`, `@nu54/device-sim` | `nu54_fw_sim` C-HAL 53모듈 ↔ `:8092` WS/HTTP PCB UI, `0x8d` 120B Ed25519 실서명(동일 `devDeviceID` 시드), `0x7f..0x8d` 차분 패리티, 6종 장애 주입 | `TC-INT-01`, `TC-INT-02`, `TC-INT-10` |
| **`P01-FW`** (`p01-device-firmware`) | `P06` Dual-Anvil, `P08 marketd`, `P10` | `order-board` C 코어 3종(`test_order_flow`), 호스트 EVM 서명기 `test_device_evm`, 크로스-언어 적합성 | `TC-INT-06`, `TC-INT-08`, `TC-INT-09`, `TC-INT-10` |
| **`P02`** (`p02-user-app`) | `demo-gateway`, `P09`, `P05`, `P04`, `P06`, `P07` | `emulator-5580` `ConsentGate` → OSM 지도/핀 → 공개 매장 실메뉴·즉시면세, PII 스크러빙·응급 `119`·상담원 실시간 답변 수신, `won-wallet` 6단계 | `TC-INT-03`, `TC-INT-04`, `TC-INT-06`, `TC-INT-10` |
| **`P03`** (`p03-cloud-mpc-wallet`) | `P10` PG15, `mpc-participant`×3, `mpc-coordinator` | 3-자 실 프로세스 mTLS DKG·서명·세대 재공유(`MULTI=1`), W21/W22 거절·동결·1회 재심사, 업그레이드 보존 | `TC-INT-07`, `TC-INT-09` |
| **`P04`** (`p04-merchant-kiosk`) | `P05`, `P06`, `P07`, `P02` (`emulator-5580`) | `usd`/`won`/`krwc` 키오스크 주문 174건(`0` 실패), `com.nu54kiosk` `매장 주문` → `기존 대여 결제` Fail-Closed 전환 | `TC-INT-06`, `TC-INT-10` |
| **`P05`** (`p05-operations-backoffice`) | `P01-Sim`, `P02`, `P04`, `P06`, `P09`, `P10` | `0x8d` `200 OK` & `409` 안티-리플레이, `RentalReturnConsole`/`SupportQueue` Chrome CDP, mTLS 예약 홀드/Last-Seats, HMAC 상담 왕복, mTLS PG15 주문 | `TC-INT-01` ~ `TC-INT-06`, `TC-INT-09`, `TC-INT-10` |
| **`P06`** (`p06-stablenet-contracts`) | `P01-FW`, `P02`, `P04`, `P05`, `P07`, `P10` | Dual-Anvil(`11155111` + `8283`) 7대 컨트랙트 배포·채굴·잔액 0 wei 대사, Foundry 35/35, ABI 매니페스트 패리티 | `TC-INT-06`, `TC-INT-09`, `TC-INT-10` |
| **`P07`** (`p07-indexer`) | `P06` Dual-Anvil, `P10` PG15 (`001..024`), `P05 Web` | `charge-exchange` 동시 기동 3/3(0 레이스), `pg_advisory_xact_lock` 직렬화, `024` Contest 해소, `/v2/explorer/exchange` CORS 허용/차단 | `TC-INT-06`, `TC-INT-09`, `TC-INT-10` |
| **`P08`** (`p08-market-services`) | `P01-FW` `test_device_evm`, Anvil `8283`, `P10` PG15 | `nu54_p08_keeper`/`inspector` 역할 분리, Keeper 강제 종료·재시작 대사 복구, `marketd deploy` + `serve` 라이브 HTTP | `TC-INT-08`, `TC-INT-09` |
| **`P09`** (`p09-travel-ai`) | `P02`, `P05`, `demo-gateway`, `P10` PG15, OpenAI | `placesd` 서울 Z14 OSM 프록시/디스크 캐시/워터마크 차단, mTLS 예약 홀드, `recordsd` PII 스크러빙·라이브 OpenAI·응급 `119`·1s 답변 폴러 | `TC-INT-01`, `TC-INT-03`, `TC-INT-04`, `TC-INT-05`, `TC-INT-09` |
| **`P10`** (`p10-platform`) | `P01-FW`~`P09`, `deploy/supabase` | 크로스-언어 적합성 14/14, ABI 패리티 7/7, 6개 제품 PG15 컴포지션(`p07 024`, `p09 022` 포함), `field-purpose.json` 드리프트 0건 | `TC-INT-05` ~ `TC-INT-09` |
| **`deploy/demo`** (`deploy/supabase`, `deploy/mobile`) | 전 제품 통합 오케스트레이션 | `start-demo-stack.sh --with-gateway` 수명주기·`DEMO_REQUIRED_SERVICES` 자동 계산, `demo-gateway` 정규화, Supabase `anon` RLS 격리, Android 안전 시리얼 가드 | `TC-INT-01`, `TC-INT-03`, `TC-INT-04`, `TC-INT-09`, `TC-INT-10` |

---

## 3. 테스트 케이스별 상세 실행 결과 (`TC-INT-01` ~ `TC-INT-10`)

### `TC-INT-01` (`X1`) — 통합 데모 스택 수명주기, 단일 오리진 게이트웨이 & 공유 HMAC (`F1` 수정 후 PASS)
- **검증 대상**: `deploy/demo` (`start-demo-stack.sh --with-gateway`, `demo-gateway.mjs`) ↔ `P01-Sim` ↔ `P05 opsd --dev` ↔ `P09 recordsd --dev` ↔ `P09 placesd --dev`
- **실행 및 재검증 결과**:
  - **무수정 순정 실행**: `bash deploy/demo/start-demo-stack.sh --with-gateway` 실행 시 5개 데몬(`p01-device-simulator`, `opsd`, `recordsd`, `placesd`, `demo-gateway`)이 정상 기동되었다.
  - **동적 필수 서비스 계산**: 선택 서비스 `p07-indexer`를 건너뛴 상태(`P07_CHAINVIEW_DATABASE_URL` 미설정)에서도 `start-demo-stack.sh`가 `DEMO_REQUIRED_SERVICES`를 자동 계산하여 `GET /demo/healthz`가 **`200 OK`** (`ok: true`, `indexer.required: false`)를 반환하였다.
  - **전 경로 라우팅 & 타일 캐시**: `/sim/healthz`, `/ops-api/healthz`, `/travel/healthz`, `/v1/map`, `/v1/places?region=seoul`, `/v2/customer/stores`, `/v2/customer/stores/.../menu/0`, `/v1/private/consents` 전 경로가 **`200 OK`**를 반환하였고, 서울 OSM 타일 `14/13972/6343.png`는 **42,363 bytes**로 1차 `X-NU54-Tile-Source: upstream` → 2차 `cache` 전환을 확인하였다.
  - **스모크·단위·보안·종료**: `verify-travel-gpt.mjs` **11/11 PASS**, `node --test` (`demo-gateway.test.mjs` 포함) **15/15 PASS**, 전 데몬 로그 시크릿 스캔 **0건 유출**, `SIGINT` 전송 후 5개 프로세스 역순 종료 및 고아 리스너 **0건** 확인.

### `TC-INT-02` (`X1`) — `P01-Sim` C-HAL `0x8d` 120B Ed25519 ↔ `P05 opsd` ↔ `P05 Web` CDP & 안티-리플레이 (`F2` 수정 후 PASS)
- **검증 대상**: `P01-Sim` (`nu54_fw_sim` C-HAL) ↔ `P05 opsd --dev` ↔ `P05 Web` (`RentalReturnConsole`) ↔ Headless Chrome CDP
- **실행 및 재검증 결과**:
  - **실 C Ed25519 `0x8d` 증명 승인**: `nu54_fw_sim`에 `--identity-seed-hex`를 `opsd --dev`의 `devDeviceID`와 동일하게 정렬하여 생성한 128B `0x8d` Ed25519 증명을 Chrome CDP를 통해 `RentalReturnConsole`에 제출한 결과 **`200 OK`** 및 UI 배지 **`0x8d 증명 검증됨`** 표시를 확인하였다.
  - **PCB UI 동시 검증**: 동일 Chrome CDP 세션에서 `:8092` `P01-Sim` PCB UI가 `WS: LIVE` 상태와 `SW1` 상호작용을 정상 처리하였으며, 양쪽 탭 모두 **`consoleErrors=0`, `httpErrors=0`, `favicon404=0`**을 기록하였다.
  - **5종 안티-리플레이·위변조 네거티브 검증 (`F2` 수정 후 재검증)**:
    1. 새로운 `wipeNonce`로 기존 증명 재제출 → **`400 Bad Request`**
    2. 동일 `assignmentId` + 동일 증명 재제출 → **`409 Conflict` (`WIPE_ATTESTATION_REPLAY`, 기존 `updatedAt` 불변)**
    3. 다른 `assignmentId` + 동일 증명/논스 재제출 → **`409 Conflict` (`WIPE_ATTESTATION_REPLAY`)**
    4. 영(Zero) `wipeNonce` (`0x00..00`) 제출 → **`400 Bad Request`**
    5. 1바이트 변조 서명 제출 → **`400 Bad Request`**
  - **Go `-race` 회귀**: `products/p05-operations-backoffice` 내 `internal/settlement` **42건 PASS** (12-고루틴 동시성 레이스 테스트 포함), `cmd/opsd` **30건 PASS**.

### `TC-INT-03` (`X4`) — `P02` (`emulator-5580`) ↔ `demo-gateway` ↔ `P09 placesd` (OSM) ↔ `P05` 공개 매장·즉시면세 (**PASS**)
- **검증 대상**: `P02` (`com.nu54renter` on `emulator-5580`) ↔ `demo-gateway` ↔ `P09 placesd --dev` ↔ `P05 opsd --dev`
- **실행 및 관측 결과**:
  - **에뮬레이터 앱 부팅 & 약관 통과**: `NU54_P09_DEV_ORIGIN`으로 빌드·설치된 디버그 APK가 `emulator-5580`에서 `ConsentGate` 통과 직후 즉시 홈 화면을 렌더링하였다 (`MissingViewState=0`, `FATAL=0`).
  - **실 OSM 서울 지도 & 타일 캐시**: `demo-gateway`를 경유해 `P09 placesd`에서 서울 Z14 OSM 거리 타일 10장(`35KB`~`45KB`, 기준 타일 `42,363B` `upstream`→`cache`)을 로드하였으며, `"© OpenStreetMap contributors"` 표기 및 워터마크 `0`건을 확인하였다.
  - **핀 → 공개 매장 → 실메뉴 → 즉시면세**: `NU54 Seoul Flagship Cafe` 핀 카드(`네이버지도`/`카카오맵`/`Google Maps` 버튼 + `매장 열기`) → `P05 opsd` 정규화 Store Page → `메뉴 보고 주문` 진입 시 레거시 기기 등록 요구 없이 실메뉴(**`22,000원`**, **`5,000원`**)가 로드되었고, `FLAG_SECURE` 활성 상태에서 장바구니 및 `tax-free-checkout-card`(**`15,000원`** 기준 충족 및 토글 활성화)가 정상 동작하였다.

### `TC-INT-04` (`X4`) — `P02` (`emulator-5580`) ↔ `P09` AI/응급`119` ↔ `P05` HMAC ↔ `P05 Web` CDP ↔ `P09` 폴러 라이브 왕복 (**PASS**)
- **검증 대상**: `P02` (`emulator-5580`) ↔ `P09 recordsd` (라이브 OpenAI) ↔ `P05 opsd` ↔ `P05 Web` (`SupportQueue` Chrome CDP)
- **실행 및 관측 결과**:
  - **콜드/웜 칩 & 응급 `119` 0-LLM 단락**: `emulator-5580` 컨시어지에서 콜드 `TravelMap` 이동 칩 및 웜 `CustomerOrders` 이동 칩 정상 동작을 확인하였고, `"119"` 응급 질의 시 OpenAI 외부 호출 **0회**(누적 호출 카운트 `5 -> 5` 유지)로 즉시 응급 안내 배너가 표시되었다.
  - **PII 스크러빙 & 라이브 에스컬레이션**: `"010-1234-5678"`, `"M12345678"` 포함 메시지 전송 후 **`운영자 상담 연결`** 탭 시 `dispatchState=acked`와 함께 티켓(`39f16051-...`)이 생성되었다.
  - **Chrome CDP `SupportQueue` → `P02` 무새로고침 실시간 수신**: 실제 headless Chrome CDP의 `P05 Backoffice Web` `SupportQueue`에서 원문 PII 미노출(`rawPiiLeak: false`, `consoleErrors=0`, `http4xx5xx=0`)을 확인한 뒤 `"운영자 라이브 답변 확인: 명동 매장에서 즉시 Tax-Free 결제 가능합니다!"` 답변을 전송하자, `P09` 1초 폴러를 거쳐 **`emulator-5580`의 `P02` 화면이 수동 새로고침 없이 해당 운영자 답변을 실시간 자동 수신·렌더링**하였다.
  - **자동화·HMAC 위조 방어**: `verify-travel-gpt.mjs --require-openai` **11/11 PASS**, 위조된 HMAC 서명 에스컬레이션 요청은 **`401 Unauthorized`**로 거부되었다.

### `TC-INT-05` (`X1`) — `P09 placesd` ↔ `P05 opsd` mTLS 예약 홀드 & 잔여 좌석 정원 강제 (**PASS**)
- **검증 대상**: `scripts/test_travel_booking_integration.py` (일회용 PG15 + Ed25519 서명 `placesd` + `P05` `internal/commerce` + `P09` `internal/places`)
- **실행 및 관측 결과**:
  - `python3 -B scripts/test_travel_booking_integration.py` **exit `0` PASS**:
  - `p05/internal/commerce -run '^TestTravel'` **4/4 PASS (`0.762s`)** (`TestTravelPublicLookupAndLastSeatsTLS`, `TestTravelHoldAmountsAreWholeWon`, `TestTravelRejectsWrongModeAndMixedCommerceEnvelope`, `TestTravelLegRequestsBindExistingBookingOnly`).
  - `p09/internal/places` **14/14 PASS (`0.583s`)**. 잔여 좌석 초과 예약 및 권한 외 카탈로그 변조 시도가 모두 Fail-Closed 거부되었으며, 종료 후 임시 프로세스 잔존 `0`건을 확인하였다.

### `TC-INT-06` (`X2`) — Dual-Anvil 28/28 3-토큰 주문 흐름 & 라이브 `P07` 동시 `charge-exchange` 동기화 (`F3` 수정 후 PASS)
- **검증 대상**: `P01-FW` (`order-board` ×3) ↔ `P02` ↔ `P04` ↔ `P05` (mTLS PG15) ↔ `P06` (Dual-Anvil `11155111`+`8283`) ↔ `P07` (`indexer` + `indexer charge-exchange`)
- **실행 및 재검증 결과**:
  - **Part A — 상용 3-토큰 주문·에스크로·반납**: `scripts/test_order_flow.py --token all` **`28/28` flows PASS (`175s`)**, 총 **174건 키오스크 요청 `0` 실패** (`refused` 1/1, `won` 9/9 · 57 req, `usd` 9/9 · 57 req, `krwc` 9/9 · 60 req).
  - **Part A — P06 Foundry & P07 Go `-race` (PG15 `001..024`)**: P06 Foundry 컨트랙트 스위트 **35/35 PASS (`783.80ms`)**; P07 `internal/ingest` **3/3 PASS**, `internal/chainview` **14/14 PASS** (`TestPostgresChargeExchangeConcurrentDualChainMerge` **100/100** 동시 병합 스트레스 라운드 및 `TestPostgresChargeExchangeContestResolution` 포함).
  - **Part B — 라이브 Dual-Anvil + 동시 콜드 스타트 `P07 charge-exchange` (3/3 연속 PASS)**:
    - `11155111` + `8283`에 7대 컨트랙트 배포·채굴(+65 블록 파이널라이즈) 후 동시 콜드 스타트로 `indexer charge-exchange`를 기동한 **3/3 연속 실행 모두 레이스 `0`건, 갱신 유실 `0`건 PASS**.
    - `/v2/explorer/exchange` 병합 결과: `deposits[0]` (`wonPaid: true`, `wonPaidTxHash` 정확 일치, `blockHeight8283: 8`, `blockHeight11155111: 11`, `state: "completed"`, `remainingUsdc: "50000000"`), `redeems[0]` (`state: "completed_8283"`, `blockHeight8283: 14`, `blockHeight11155111: 11`).
    - 7개 온체인 ERC-20 잔액 **0 wei 오차** 일치: `boardKRW=0`, `merchantKRW=7,000,000`, `poolKRW=493,000,000`, `touristUSDC=950,000,000`, `chargeDepositUSDC=50,000,000`.
    - CORS 검증: 허용 오리진 `OPTIONS 204` / `GET 200` (`Access-Control-Allow-Origin` 일치), 비허용 오리진(`https://evil.example`) `OPTIONS 403` 및 `ACAO` 헤더 미반환.

### `TC-INT-07` (`X3`) — `P03` 라이브 3-자 Cloud MPC 클러스터 ↔ PG15 전 수명주기 (**PASS**)
- **검증 대상**: `products/p03-cloud-mpc-wallet/test/run_postgres.py` (일회용 PG15 + `mpc-participant`×3 + `mpc-coordinator`)
- **실행 및 관측 결과** (`193s`, exit `0`):
  - `migrate.py p03` **6/6 PASS**, `test/check_upgrade.py` **2/2 PASS**, `TestPostgresRecoveryRefusalAndReview` **PASS**.
  - `TestPostgresWallet` **16/16 PASS (`14.63s`)**.
  - 실 3-자 mTLS `TestRealCeremonies`: 단건 세레모니 **PASS (`67.20s`)**, `NU54_P03_MULTI=1` 다중 계정·세레모니 동시성 **PASS (`80.76s`)**.

### `TC-INT-08` (`X3`) — `P08 marketd` ↔ Anvil `8283` ↔ PG15 ↔ `P01` 호스트 서명기 & Keeper 재시작 (**PASS**)
- **검증 대상**: `products/p08-market-services/test/anvil.sh` + `P01` `test_device_evm` + `marketd deploy`/`serve`
- **실행 및 관측 결과**:
  - 일회용 PG15(`nu54_p08_keeper`/`marketkeeper`, `nu54_p08_inspector`/`marketreader` 분리) + Anvil `8283` + 호스트 C `test_device_evm` 연동으로 `TestIsolatedMarketExecutionAndKeeperRestart` **PASS (`6.07s`)**.
  - 라이브 `marketd deploy` 및 `marketd serve` 기동 후 `GET /v1/profile` **`200 OK`** (`chainId: 8283`), `GET /v1/wallet/{addr}` **`200 OK`**, 잘못된 주소 형식 요청 **`400 Bad Request`** 거부 확인.

### `TC-INT-09` (`X3`) — `P10` 적합성 + 6-제품 통합 PG15 (`024`/`022`) + Supabase RLS 드라이런 (`F3` 수정 후 PASS)
- **검증 대상**: `P10` (`run_conformance.py`, `test_abi_manifest_parity.py`, `baseline/verify.py`, `test_migrate.py`, `test_owner_migrations.py`, `test_composition.py`) + `deploy/supabase/migrate-supabase.sh`
- **실행 및 재검증 결과**:
  - `run_conformance.py` **14/14 PASS (`127s`)**, `test_abi_manifest_parity.py` **7/7 PASS**, `baseline/verify.py` **PASS**.
  - `test_migrate.py` **4/4 PASS**, `test_owner_migrations.py` **PASS** (`p07 001..024` + `p10 001..013`), `test_composition.py` **PASS** (전 6개 제품 `p03/p05/p07(024)/p08/p09(022)/p10`, 10건 업그레이드 경로, `field-purpose.json` 패리티, 드리프트 **0건**).
  - **Supabase `anon`/`authenticated` RLS 드라이런**: `PGPASSFILE` `0644` 권한 거부 확인 후 `0600`으로 실행하여 **`public_create_revoked=t | legacy_rls_enabled=6/6 | anon_privs=0`** 달성, `anon`/`authenticated` 역할로 레거시 6개 테이블 대상 `12/12 SELECT` 전원 권한 거부 확인.

### `TC-INT-10` (`X1` + `X4`) — 듀얼 모바일 (`P04` 키오스크 + `P02` `won-wallet`) `emulator-5580` & `P01-Sim` 패리티/6장애 (**PASS**)
- **검증 대상**: `P02` (`won-wallet`), `P04` (`com.nu54kiosk`) on `emulator-5580`, `P01-Sim` (`c_hal_unit` + `bridge_e2e.test.ts`)
- **실행 및 관측 결과**:
  - **Part A (`emulator-5580`)**:
    - `simulate_user_app.py emulator-5580 --token won --part won-wallet` **6/6 PASS** (`agree`, `set up`, `part of a won`, `decimal refused`, `whole won sent`, `below one won`).
    - `P04` 가맹점 키오스크(`com.nu54kiosk`): `매장 주문`(UI 29노드) → `기존 대여 결제` Fail-Closed 화면 전환(`FATAL=0`) 확인.
    - 안전 가드 확인: `install-android-device.sh` `--serial` 누락 거부(`exit 1`) 및 `simulate_user_app.py` 비-에뮬레이터 시리얼 거부 확인.
  - **Part B (`P01-Sim`)**:
    - `make -C products/p01-device-simulator test`: `c_hal_unit` **6/6 PASS (`0.60s`)**, `tsc` **PASS**, `test/bridge_e2e.test.ts` **6/6 PASS (`970.90ms`)** — `0x7f..0x8d` 바이트 단위 차분 패리티 + 6종 장애 주입(`PIN 10x`, `0x5575` 전원 차단 복구, `storage_refuse_erase` `409`, `ble_drop_frame`, `clock_skew`, `reboot`) 전원 통과.

---

## 4. 발견·수정 및 재검증 완료된 결함 대장 (Defect Register)

라이브 크로스-프로덕트 검증 과정에서 발견된 **코드 결함 7건**, **매뉴얼 스니펫 갭 3건**은 모두 즉시 수정 후 독립 재검증까지 **`PASS`로 완전히 종결**되었다.

| ID | 분류 | 영향 범위 (`TC-INT-*`) | 발견된 결함 / 갭 내용 | 수정 조치 내역 | 재검증 상태 |
| :--- | :--- | :--- | :--- | :--- | :---: |
| **`DEFECT-X1-01`** | 코드 결함 | `TC-INT-01` (`deploy/demo/start-demo-stack.sh`) | `wait_http()` 내 `((i++))`가 `set -e` 환경에서 초기값 `0` 평가로 인해 첫 헬스체크 재시도 시 스크립트가 즉시 비정상 종료되던 결함 | `i=$((i + 1))` 산술 치환으로 교체하여 `set -euo pipefail` 하에서 정상 재시도 루프 보장 | **FIXED & PASS** |
| **`DEFECT-X1-02`** | 코드 결함 | `TC-INT-01` (`start-demo-stack.sh` + `demo-gateway.mjs`) | 선택 서비스 `p07-indexer`를 건너뛰거나(`P07_CHAINVIEW_DATABASE_URL` 미설정) 일부 데몬 미기동 시에도 게이트웨이가 `indexer`를 필수로 간주해 `/demo/healthz`가 `503`을 반환하던 결함 | `start-demo-stack.sh`가 실제 기동 데몬 기준으로 `DEMO_REQUIRED_SERVICES`를 자동 계산하고, `demo-gateway.mjs`가 `parseRequiredServices` 및 빈/`disabled`/`none` 업스트림을 비필수 처리 (`indexer.required: false`, `200 OK`) | **FIXED & PASS** |
| **`DEFECT-X1-03`** | 코드 결함 | `TC-INT-01` (`start-demo-stack.sh` + `demo-gateway.mjs`) | 격리/선택 실행 시 비활성 업스트림 라우팅(`resolveRoute`의 `null` 가드) 및 `P09_MAP_PROXY_UPSTREAM`/프로브 호스트 바인딩 정합성 부족 | 비활성 업스트림에 대해 `resolveRoute`가 `null`(Fail-Closed `404`) 반환하도록 보강하고, `GATEWAY_PROBE_HOST` 및 OSM 업스트림 기본값 가드 보완 (`demo-gateway.test.mjs` `15/15 PASS`) | **FIXED & PASS** |
| **`DEFECT-X1-04`** | 코드 결함 (보안) | `TC-INT-02` (`p05` `internal/settlement/rental_redeem.go`, `cmd/opsd`) | 소비된 `0x8d` 128B 증명 또는 `wipeNonce`를 동일 `assignmentId` 혹은 다른 `assignmentId`로 재제출 시 리플레이 차단(`409 Conflict`) 및 `updatedAt` 불변성이 불완전하던 결함 | `WipeReplayStore`(`HasConsumedWipe`, `HasAssignmentConflict`, `RecordConsumedWipe`) 및 인플라이트 락을 구현해 리플레이 시 **`409 Conflict` (`WIPE_ATTESTATION_REPLAY`)** 반환 및 `updatedAt` 무변경 보장 (`settlement` `42 PASS`, `opsd` `30 PASS`) | **FIXED & PASS** |
| **`DEFECT-X2-01`** | 코드 결함 (동시성) | `TC-INT-06` (`p07-indexer` `internal/chainview/charge_exchange.go`) | Dual-Anvil(`11155111`+`8283`) 동시 인제스트 시 동일 `depositId`/`redeemId` 경합 업데이트, `won_paid`의 `block_height_8283` 조인 조건 및 완료 후 `contest_until` 정리 누락 | `exchangeSubjectLockKeys` 기반 `pg_advisory_xact_lock(pg_catalog.hashtextextended($1, 0))` 전역 순서 잠금 도입 및 `wp.chain_id = 8283`·`contest_until = 0` 보정 (`100/100` 동시 병합 스트레스 & 라이브 `3/3` PASS) | **FIXED & PASS** |
| **`DEFECT-X2-03`** | 코드 결함 (프로토콜) | `TC-INT-06`, `TC-INT-09` (`p07-indexer` `charge_events.go`, `024_*.sql`) | `ChargeDeposit.ContestAnswered` 및 `ChargeDeposit.CompletionRejected` 이벤트 토픽/디코더 및 DB 체크 제약 누락 | `024_charge_exchange_contest_resolution.sql` 추가 및 `TopicChargeContestAnswered`/`TopicChargeCompletionRejected` 디코더·상태 전이 구현 (`TestPostgresChargeExchangeContestResolution` PASS) | **FIXED & PASS** |
| **`DEFECT-X3-02`** | 코드 결함 (테스트 SQL) | `TC-INT-09` (`p10-platform/database/test_owner_migrations.sql`) | `chainview.evidence` 픽스처의 `other-merchant` 행이 `observed_event` 키와 불일치하는 `log_index=0`을 참조하던 결함 | `observed_event` `(active, tx, 1)` 추가 및 `evidence` `log_index=1` 정합화 (`test_owner_migrations.py` PASS) | **FIXED & PASS** |
| **`DEFECT-X2-02`** | 매뉴얼 스니펫 갭 | `TC-INT-06` (`ALL-PRODUCTS-TEST-CASE-MANUAL.md`) | `go test -run '^TestChargeExchange'`가 일부 신규/리팩토링 테스트와 불일치하고, `jq`가 존재하지 않는 `.items` 필드를 참조 | 필터를 `'^TestExchange\|^TestContractsAndTopics\|^TestMigration02[234]\|^TestPostgresChargeExchange'`로, `jq`를 `.deposits`/`.redeems` 조회로 갱신 | **FIXED & PASS** |
| **`DEFECT-X3-01`** | 매뉴얼 스니펫 갭 | `TC-INT-08` (`ALL-PRODUCTS-TEST-CASE-MANUAL.md`) | `make -C products/p08-market-services market-integration` 실행 예시에 필수 `P08_TEST_INSPECT_DATABASE_URL` 누락 | `P08_TEST_INSPECT_DATABASE_URL` (`marketreader` / `nu54_p08_inspector` 역할) 추가 | **FIXED & PASS** |
| **`DEFECT-X3-03`** | 매뉴얼 스니펫 갭 | `TC-INT-09` (`ALL-PRODUCTS-TEST-CASE-MANUAL.md`) | 드라이런 사전 SQL의 더미 `CREATE TABLE public.*`가 실제 `p05`/`p07` `001_*` 마이그레이션과 충돌 및 `p07` 범위(`001..023`) 구버전 표기 | `CREATE ROLE anon/authenticated` + `ALTER DEFAULT PRIVILEGES ... GRANT SELECT` 시뮬레이션으로 교체 및 `p07` `001..024` 갱신 | **FIXED & PASS** |

### 저위험 비치명적 관측 사항 (Low Non-Fatal Observation — 1건)
- **`OBS-X4-01` (`TC-INT-04`, `emulator-5580`, 심각도: Low / Non-Fatal)**: React Native 0.87 Fabric 환경의 `P02` 컨시어지 화면에서 텍스트 입력 및 소프트 키보드(IME) 전환 시 비치명적 Fabric IME soft-exception 로그가 1건 관측되었다. 앱 프로세스 강제 종료(`FATAL EXCEPTION=0`, `AndroidRuntime FATAL=0`), `RedBox=0`, 백지 화면 `0`건이며, PII 스크러빙·상담원 에스컬레이션·운영자 실시간 답변 수신까지 전 흐름이 중단 없이 완주됨을 확인하였다.

---

## 5. 잔여 일정 게이트 체크포인트 (`7 / 82` 미체크 항목)

`TC-INT-01` ~ `TC-INT-10` 10건이 모두 `PASS`로 전환됨에 따라 마스터 매뉴얼(`82`건) 중 **75건이 검증 완료**되었으며, 아래 **일정·실물 하드웨어·클라우드 배포 게이트에 종속된 7건**만 미체크(`[ ]`) 상태로 남아 있다.

1. **`22:00 KST` 이후 실물 보드 플래싱 (`TC-SIM-08`)**: 실물 `nu54v_dk/nrf54l15` 1대 단독 연결 상태에서 `fw.py build --release --spending --approtect --security-counter=1` 빌드 검증 및 실물 플래싱·4-SW/4-LED 수동 인수.
2. **`2026-12-04 02:55 KST` 이후 Sepolia `setSpender` (`TC-P06-06`)**: 공개 Sepolia `ChargeDeposit` 컨트랙트의 `setSpender` 1건 트랜잭션 실행으로 `WonRedeem` 공식 spender 활성화.
3. **클라우드 운영 배포 & 최종 리허설 (`TC-P05-08`, `TC-P07-04`, `TC-P10-05`, `TC-P10-08`, `TC-E2E-08`)**:
   - 클라우드 Supabase Session Pooler(`:5432`) 마이그레이션 및 RLS 적용 (`TC-P10-05`)
   - 라이브 Vercel `/ops/` 배포 검증 (`TC-P05-08`) 및 공개 시험망 `p07-indexer` / 소비자 스모크 (`TC-P07-04`, `TC-P10-08`)
   - `2026-12-04 08:30 KST` 라이브 데모 15분 리허설 (`TC-E2E-08`)
