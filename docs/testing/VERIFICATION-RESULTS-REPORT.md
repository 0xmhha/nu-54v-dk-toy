# NU-54V-DK C-HAL 시뮬레이터 및 전 제품 통합 코드 검증 결과 보고서

- **작성일**: 2026-12-03
- **기준 설계**:
  - [SIMULATOR-AND-DEMO-ARCHITECTURE.md](../design-v3/SIMULATOR-AND-DEMO-ARCHITECTURE.md)
  - [TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md](../design-v3/TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md)
- **테스트 케이스 매뉴얼**: [ALL-PRODUCTS-TEST-CASE-MANUAL.md](./ALL-PRODUCTS-TEST-CASE-MANUAL.md)
- **제품 간 통합 테스트 보고서**: [CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md](./CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md)
- **배포 런북**: [DEMO-DEPLOYMENT-RUNBOOK.md](../deployment/DEMO-DEPLOYMENT-RUNBOOK.md)
- **검증 체계(역할·모델 분리)**:
  - **설계 (`fw_sim_architect` / `pro`)**: 53/53 C 코어 매핑, 6종 HAL 명세, 검증 계획, Vercel/Supabase 배포 아키텍처 동결
  - **구현 (`fw_sim_implementer` / `inherit`)**: `products/p01-device-simulator/` C-HAL 네이티브 바이너리 + `:8092` WS/HTTP/브라우저 보드 UI 구현
  - **배포 준비 (`demo_deploy_engineer` / `flash`)**: Vercel `vercel.json`, Supabase 프리플라이트/RLS 격리, 데모 런처, 모바일 안전 설치 스크립트, 배포 매뉴얼 작성
  - **테스트 매뉴얼 (`qa_manual_writer` / `flash`)**: 전 제품 72건 표준 테스트 케이스 매뉴얼 작성
  - **독립 검증 (`fw_sim_verifier` / `flash` + 라이브 통합 검증)**: 시뮬레이터 클린 재빌드, 바이트 차분 패리티, 6종 장애 주입, Chrome CDP, 전 제품(`P01`~`P10`) 라이브 실행 및 Supabase PG 15 드라이런

---

## 1. 종합 검증 결과 매트릭스 (All Products + Deployment Readiness)

| 제품 / 영역 | 검증 방식 (실물 보드 대체 기준) | 실행 수치 및 증적 | 판정 |
| :--- | :--- | :--- | :---: |
| **`P01-Sim` (`p01-device-simulator`)** | 실제 `p01-device-firmware/core/src/*.c` **53/53** + `protocol/c` 3개 직접 링크, `-Wall -Wextra -Werror`, CTest, Node 차분·장애·WS·`/v1/nus` E2E, 실제 Chrome CDP 브라우저 보드 UI | - CMake 클린 빌드: **0 warnings, 0 errors** (AppleClang 21 / OpenSSL 3.6.5)<br>- TypeScript strict: **0 errors, `any` 0건**<br>- CTest `c_hal_unit`: **6/6 PASS (0.32s)**<br>- `bridge_e2e.test.ts`: **6/6 PASS (0.56s)** — `@nu54/device-sim`과 `0x7f`..`0x8d` 바이트 단위 일치, 6종 장애(`PIN 10x`, `0x5575` 전원 차단 복구, `storage_refuse_erase` HTTP 409, `ble_drop`, `clock_skew`, `reboot`) 전원 통과<br>- 실제 Chrome CDP(`http://127.0.0.1:8092/`): `WS: LIVE`, `subLatency=1.66ms`, `SW1` 클릭 확인, **`consoleErrors=0`, `exceptions=0`, `httpErrors=0`** | **PASS** |
| **`P01-FW` (`p01-device-firmware`)** | 호스트 린트/테스트 회귀 + 실제 NCS `v3.4.2` `nu54v_dk/nrf54l15` 3종 빌드 (물리 플래싱 미실행) | - `make -C products/p01-device-firmware lint`: **PASS** (`[100%] Built target unit-test`, 71/71 CTest)<br>- NCS `v3.4.2` 3종 빌드(`shipping spending` FLASH 58.65%, `TrustZone --secure-key`, `dev`) 0오류 | **PASS** |
| **`P02` (`p02-user-app`)** | Jest 전체(시뮬레이터·지갑·내부코드 차단·매장메뉴·지도/외부내비), `emulator-5580` 실기동(`won-wallet` + Travel Map/Store Menu/GPT E2E), Xcode 27.0 iOS 시뮬레이터 빌드 | - `typecheck`: **0 errors, `any` 0건**, ESLint: **0 errors/warnings**<br>- Jest 전체: **138/138 suites · 1,612/1,612 tests PASS** (`noInternalCodes.test.ts`, `menuChoices.test.tsx`, `storeFinder.test.tsx`, `storeFinderApp.test.tsx`, `travelMapAndNavigation.test.tsx` 포함; 시뮬레이터·지갑 핵심 7/7 suites 196/196 tests 포함)<br>- `emulator-5580` (API 34 arm64, 실물 태블릿 미접촉): `simulate_user_app.py --token won --part won-wallet` **6/6 PASS** + Travel Map·Public Store Menu·GPT 전체 E2E 워크스루 PASS (`MissingViewState=0`, `FATAL EXCEPTION=0`, `AndroidRuntime FATAL=0`, `RedBox=0`, `OPENAI_API_KEY` 로그 유출 `0`)<br>- Xcode 27.0 `iphonesimulator`: `** BUILD SUCCEEDED **` | **PASS** |
| **`P03` (`p03-cloud-mpc-wallet`)** | 라이브 PG 15 + 실 3자 임계치 MPC(`mpc-participant` x3 + `mpc-coordinator`) mTLS DKG·서명·복구 세레모니 | - `products/p03-cloud-mpc-wallet/test/run_postgres.py`: 마이그레이션 업그레이드 보존 **PASS**, `TestPostgresRecoveryRefusalAndReview` **PASS**, `TestPostgresWallet` **16/16 PASS (14.27s)**, `TestRealCeremonies` 단건(**60.65s**) & `MULTI=1`(**47.08s**) 모두 **PASS** | **PASS** |
| **`P04` (`p04-merchant-kiosk`)** | Jest 전체 + `test_order_flow.py --token all` 라이브 키오스크 주문 + `emulator-5580` APK 실기동·화면 전환 | - `pnpm -C products/p04-merchant-kiosk test`: **35/35 suites (281/281 tests) PASS**<br>- `test_order_flow.py --token all`: 3종 토큰(`usd`/`won`/`krwc`) 합계 **172건 키오스크 요청 0실패**<br>- `emulator-5580` `com.nu54kiosk` 실기동(`매장 주문` 17노드 → `기존 대여 결제` 전환, `fatal=0`)<br>*(비고: `simulate_kiosk_app.py`의 부가 스크립트 `cafe-menu.cjs`는 호스트 기본 `NODE_PATH`에 `playwright` 패키지 미설치로 중단 — P04 앱 자체 동작과는 무관)* | **PASS*** |
| **`P05` (`p05-operations-backoffice`)** | 라이브 `opsd --dev :8090` + P05 Web `:5173` + 실제 Chrome CDP `:9222` + 라이브 mTLS PG 15 `test_order_flow.py` + `vite build` & Vercel 정적 검증 | - `p05-backoffice-web`: `vite build` **PASS** + `scripts.test` **11/11 PASS** (`consoleHardening.mjs` 포함) + `vercel.json` 리라이트 타깃(`assets/index-*.js`, `index.html`) 검증 완료<br>- 실제 Chrome CDP + 신규 C-HAL 시뮬레이터 병렬 기동: `RentalReturnConsole` `wipeNonce` 생성 → 120B `0x8d` 제출 **`200 OK`**, `uiShowsWipeVerifiedBadge=true`, `consoleErrors=0`, `http4xx5xx=0`, `favicon404=0` | **PASS** |
| **`P06` (`p06-stablenet-contracts`)** | 라이브 Dual-Anvil (`11155111` + `8283`) 전 계약 배포·정방향·에스크로·역환전 실행 + 공개 시험망 실트랜잭션 기록 | - Dual-Anvil E2E: `TestUSDC3009`, `TestKRW3009`, `ChargeDeposit`, `WonPool`, `OrderEscrow`, `WonReturnVault`, `WonRedeem` 전 거래 채굴(`boardKRW=0`, `poolKRW=493,000,000`, `merchantKRW=7,000,000`, `touristUSDC=950,000,000`)<br>- `test_order_flow.py --token all`: **28/28 flows PASS (168s)** | **PASS** |
| **`P07` (`p07-indexer`)** | 라이브 PG 15 + Dual-Anvil(`:18545`/`:18546`) 대상 `indexer charge-exchange` 실동기화 및 HTTP/CORS 조회 | - `GET /v2/explorer/exchange` **`200 OK`**, `Access-Control-Allow-Origin: http://127.0.0.1:5173`, `depositId` 및 `redeemId` 두 체인 이벤트 병합 조회 확인 | **PASS** |
| **`P08` (`p08-market-services`)** | 라이브 PG 15 + Anvil `8283` + 더미 호스트 보드 서명기(`test_device_evm`) + `marketd deploy` & `marketd serve` 라이브 HTTP | - `TestIsolatedMarketExecutionAndKeeperRestart`: **PASS (6.38s)**<br>- 라이브 `marketd serve`: `GET /v1/profile` (`chainId: 8283`, `p08-isolated-8283-v1`) **`200 OK`**, `GET /v1/wallet/...` **`200 OK`** | **PASS** |
| **`P09` (`p09-travel-ai`)** | `go test -race -count=1 ./...` + **라이브 OpenAI GPT (`gpt-4o-mini`)** + OSM 타일 프록시/디스크 캐시(`placesd --dev`) + `P05` 예약·양방향 에스컬레이션 + PG 15 `022` 마이그레이션 | - Go 빌드/검증: `go build ./...`, `go vet ./...`, `go test -race -count=1 ./...` (전체 4개 패키지 `cmd/placesd`, `cmd/recordsd`, `internal/places`, `internal/records`) **PASS (exit 0)**<br>- **라이브 OpenAI API (`https://api.openai.com/v1`, `gpt-4o-mini`, `OPENAI_TIMEOUT_MS=12000`)**: `verify-travel-gpt.mjs --gateway http://127.0.0.1:18180 --require-openai` **11/11 PASS (`exit 0`, `provider: "openai"`)** — `seoul` 추천(`200`, `4,583 ms`, `hybrid_70_30`), 컨시어지 PII+GPT(`200`, `2,324 ms`, `piiLeakDetected: false`, `[REDACTED_PHONE]`/`[REDACTED_PASSPORT]`), 응급 `119`(`200`, **`2 ms`**, `playbook_fallback`, OpenAI 호출 `0`), 트립 리캡(`200`, `1,694 ms`, `provider: "openai"` + 결정론적 통계 보존), 4개 데몬 로그 키 유출 **`0`건**<br>- OSM 지도 프록시(`placesd --dev`): OSM Standard + Humanitarian 폴백 + Carto `ETag: "wm-*"` 거부 + 원자적 PNG 디스크 캐시 + 오프라인 폴백(서울 `14/13972/6343.png` **42,363 bytes**, `X-NU54-Tile-Source: upstream` → `cache`, `"© OpenStreetMap contributors"`)<br>- 추가 `migrations/022_place_tax_free_capabilities.sql` PG 15 `test_composition.py` **PASS**, `TestTravelPublicLookupAndLastSeatsTLS` **9/9 PASS**, `recordsd --dev` ↔ `opsd --dev` 양방향 에스컬레이션·답변(`operatorReplySyncedToP09=true`) **PASS** | **PASS** |
| **`P10` (`p10-platform`)** | 크로스-언어 적합성, ABI 매니페스트 패리티, 베이스라인, PG 15 6개 제품 DB 컴포지션(`p09` `022` 포함) | - `run_conformance.py`: **14/14 PASS (0 skipped)**<br>- `test_abi_manifest_parity.py`: **7/7 PASS**<br>- `baseline/verify.py`: **PASS**<br>- `test_composition.py` (PG 15): **PASS** (`p03/p05/p07/p08/p09(022 포함)/p10` 스키마·RBAC·`field-purpose.json` 100% 일치) | **PASS** |
| **배포 준비 (`Vercel` / `Supabase` / `Mobile` / `deploy/demo`)** | `vercel.json`·스크립트 정적 검사 + Supabase PG 15 드라이런 + `deploy/demo` 게이트웨이/**라이브 OpenAI Travel-GPT E2E** 검증 + 개인키 유출 스캔 | - `deploy/supabase/migrate-supabase.sh` PG 15 드라이런(`anon`/`authenticated` 시뮬레이션): 6개 제품 전 마이그레이션 통과, **`public_create_revoked=t \| legacy_rls_enabled=6/6 \| anon_privs=0` (`SUPABASE_DRYRUN_ANON_PRIV_LEAKS=0`)**<br>- `deploy/demo`: **라이브 OpenAI API** `verify-travel-gpt.mjs --gateway http://127.0.0.1:18180 --require-openai` **exit 0 (`11/11 PASS`)** (모의 `:18080` `11/11 PASS` 포함), `demo-gateway` 매장+메뉴 정규화 & `node --test` **13/13 PASS**, `bash -n start-demo-stack.sh` **PASS**, 커스텀 `P05_SUPPORT_HMAC_SECRET` 에스컬레이션 + 운영자 답변 동기화 **PASS**, 4개 데몬 로그 API 키 노출 **`0`건**<br>- `bash -n` 3개 스크립트 **PASS**, JSON/YAML 파싱 **PASS**, 24종 시험망 개인키 유출 스캔 **`leaks=0`** | **PASS** |

---

## 2. C-HAL 시뮬레이터(`p01-device-simulator`) 상세 검증 근거

### 2.1 C 펌웨어 코어 소스 100% 링크 감사
- `products/p01-device-firmware/core/src/*.c` 실제 파일 수: **53개**
- `products/p01-device-simulator/CMakeLists.txt` 직접 컴파일·링크 수: **53개** (`0 missing, 0 extra`) + `packages/protocol/c/src/*.c` 3개 + `app/src/{status_led.c, device_spending_hd.c}` 2개 + `libsecp256k1` + `keccak` + OpenSSL 3.6.5.
- `-Wall -Wextra -Werror` 컴파일 경고 **0건**, 오류 **0건**.

### 2.2 C-HAL 단위 테스트 (`c_hal_unit` — 6/6 PASS, 0.32s)
1. 순수 C `RIPEMD-160` KAT 8개 벡터 일치 (`device_ripemd160` 독립 구현, OpenSSL legacy 프로바이더 비의존)
2. 4-SW 디바운스(30ms)·장기누름(1000ms)·5초 조합키(SW2+SW3) + `status_led.c` 18개 LED 패턴 + 24B `0x8c` 텔레메트리 인코딩
3. PIN 5회 백오프(`60/300/900/3600/3600s`) → 10회 잠금(`0x7fffffff`) → SW1 전용 반납(`0x7ffffffe`) + 실제 `flash.bin` 재로드 유지
4. 원자적 `flash.bin`(`tmp + fsync + rename`) `0x5575` 초기화 도중 전원 차단 복구(cut 0..3) + `storage_refuse_erase` Fail-Closed + `0x54b3` 기기 신원 키 보존 및 조회 마스킹
5. BLE `H-05`(`NU54 <6hex>` / `4e35<flags>`) + `H-06` SW4 창 종료 즉시 `4e3501 → 4e3500` 갱신 + 다중 분할 프레임 + `ble_drop_frame`
6. BIP-39/BIP-32 HD 파생 + EIP-712 + 120B Ed25519 `0x8d` 증명 및 리플레이 거부 + `clock_skew` + HKDF/AES-128-GCM

### 2.3 C-HAL vs TS 차분 패리티 & 프로토콜 E2E (`bridge_e2e.test.ts` — 6/6 PASS, 0.56s)
- 실제 C 바이너리(`build/nu54_fw_sim`)와 `@nu54/device-sim`(`SpendingDeviceV2`)의 응답 바이트를 비교하여 `0x7a`, `0x7f`(75B FACTORY/RENTAL), `0x82`, `0x83`(Sepolia/BTC), `0x84`, `0x85`(188B EVM/BTC 증명), `0x87`(67B `WonReturnVault` & EVM 반납), `0x88`(Sepolia EIP-1559 Type-2 서명 + 공격자 주소 거부), `0x89`(BTC Testnet BIP-143 P2WPKH SegWit 서명), `0x8b`, `0x8c`(24B 텔레메트리), `0x8d`(128B subOp 1/3/4 및 이중인증 거부) 전원 **바이트 단위 일치** 확인.
- 6종 장애 주입(`ble_drop_frame`, `clock_skew`, `pin_lock_trigger`, `power_loss_during_wipe`, `storage_refuse_erase` HTTP 409, `reboot`) 및 Protocol v1 `POST /v1/nus` (`nu54_frame` + `nu54_cbor` + `nu54_session` `session.open → session.open.ok`) 통과.
- 실 브라우저 Chrome CDP(`http://127.0.0.1:8092/`)에서 4-LED/4-SW PCB 보드 UI 정상 렌더링·`SW1` 클릭·실시간 WS `0x8c` 콘솔 출력 확인(초기 실행 시 발견한 `/favicon.ico` 404를 인라인 SVG 파비콘으로 즉시 수정 후 재검증에서 `httpErrors=0` 확인).

---

## 3. 발견·수정 사항 및 시연 전 잔여 체크포인트

1. **검증 중 즉시 발견 및 수정 완료한 사항**:
   - `products/p01-device-simulator/bridge/ui.html`: 실제 Chrome CDP 검증에서 `/favicon.ico` 404 검출 → 인라인 SVG `<link rel="icon">` 추가 후 재검증 `httpErrors=0` 완료.
   - `opsd --dev`와 `recordsd --dev` 동시 기동 시 기본 HMAC 문자열 길이가 다르므로 `deploy/demo/start-demo-stack.sh` 및 `demo.env.example`에서 동일한 공유 시크릿(`P05_SUPPORT_ESCALATION_HMAC_KEY` / `--hmac-key`)을 명시 주입하도록 정합화.
2. **오늘 밤(22:00) 및 내일 오전(09:00) 수동 진행 체크포인트**:
   - **22:00 이후 실물 보드 플래싱**: [DEMO-DEPLOYMENT-RUNBOOK.md](../deployment/DEMO-DEPLOYMENT-RUNBOOK.md) Part 6 절차에 따라 `fw.py build --release --spending --approtect --security-counter=1` 빌드 검증 후 실물 1대 단독 연결 플래싱 및 4-SW/4-LED 수동 인수(`TC-SIM-08`).
   - **2026-12-04 02:55 KST 이후**: Sepolia `ChargeDeposit`(`0x5987011531B99084b1ff099Be55fC53833bF704b`)의 `setSpender(...)` 1건 트랜잭션 실행으로 `WonRedeem` 공식 spender 활성화.
   - **내일 08:30 리허설**: [ALL-PRODUCTS-TEST-CASE-MANUAL.md](./ALL-PRODUCTS-TEST-CASE-MANUAL.md)의 `TC-E2E-08` 15분 체크리스트 실행(BLE 간섭 시 즉시 `http://127.0.0.1:8092/` C-HAL 보드 시뮬레이터로 무중단 폴백 가능).

---

## 4. Travel Map (OpenStreetMap Proxy), Public Store Menu & OpenAI GPT 통합 검증

### 4.1 아키텍처 및 검증 기준 (`pro`)
- **설계 기준**: [TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md](../design-v3/TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md)
- **채택 구조**: Option A(`placesd` 서버 프록시 + 원자적 PNG 디스크 캐시 + 순수 RN `TravelMap` 업그레이드 + 원탭 네이버지도/카카오맵/Google Maps/Apple Maps 외부 내비게이션 딥링크) 및 CISO PII 스크러빙 기반 `OpenAIClient`(결정론적 폴백 포함).

### 4.2 `P09` (`p09-travel-ai`) 백엔드 · OpenAI GPT · OSM 타일 프록시
- **빌드·정적·레이스 회귀**:
  - `go build ./...`, `go vet ./...`, `go test -race -count=1 ./...` (전체 4개 패키지: `cmd/placesd`, `cmd/recordsd`, `internal/places`, `internal/records`) → **PASS (exit 0)**.
- **OpenAI GPT 통합 및 CISO PII 보호**:
  - 운영 모드(`recordsd`) 및 개발 모드(`recordsd --dev`) 모두에서 `OpenAIClient` 연결 완료 (`OPENAI_API_KEY`, `OPENAI_MODEL=gpt-4o-mini`, `OPENAI_BASE_URL`, `OPENAI_TIMEOUT_MS`).
  - 아웃바운드 LLM 페이로드 직렬화 전 `ScrubPII` 적용 검증: 캡처된 **9개 요청 중 0건(0/9)**에서 전화번호, 여권번호, 좌표, 숙소명, API 키 유출 없음 확인.
  - 응급 상황(`112`, `119`, `1330`) 결정론적 단락 처리: **OpenAI API 호출 0회**로 즉시 응답.
  - 4개 지역(`seoul`, `busan`, `jeju`, `gyeongju`) 추천 요청 모두 HTTP `200`, `provider: "openai"` 및 `reasons[]` 반환 확인.
  - 트립 리캡(`recap/generate`) 요청: `provider: "openai"` 응답과 결정론적 통계(`장소 수`, `이동 거리`, `소비/절약 금액`) 보존 확인.
- **OpenStreetMap 타일 프록시 (`placesd --dev`)**:
  - OSM Standard 주 업스트림(`tile.openstreetmap.org`) + OSM Humanitarian 폴백(`tile.openstreetmap.fr/hot`) + Carto `ETag: "wm-*"` 워터마크 타일 거부 + 원자적 PNG 디스크 캐시 + 스타일 오프라인 폴백 동작 확인.
  - 서울 실타일 `14/13972/6343.png`: **42,363 bytes** 수신, 응답 헤더 `X-NU54-Tile-Source: upstream` → 재요청 시 `cache` 전환 확인, 저작권 표기 `"© OpenStreetMap contributors"` 검증 완료.
- **DB 마이그레이션 & `P10` 정책 정합성**:
  - 추가 마이그레이션 `products/p09-travel-ai/migrations/022_place_tax_free_capabilities.sql` (기존 테이블 컬럼 변경 0건)에 대해 PostgreSQL 15 `test_composition.py` 및 `field-purpose.json` 정책 대조 실행 → **PASS**.

### 4.3 `P02` (`p02-user-app`) 단위 테스트 & 실 Android 에뮬레이터(`emulator-5580`) E2E 워크스루
- **정적 분석 & Jest**:
  - `typecheck`: **0 errors**, `any` **0건**; ESLint: **0 errors/warnings**.
  - Jest 전체: **138/138 suites · 1,612/1,612 tests PASS** (`noInternalCodes.test.ts`, `menuChoices.test.tsx`, `storeFinder.test.tsx`, `storeFinderApp.test.tsx`, `travelMapAndNavigation.test.tsx` 포함).
- **Android 에뮬레이터 (`emulator-5580`, API 34 arm64, 실물 태블릿 미접촉) 실기동 E2E**:
  - **초기 약관 → 홈 진입**: 신규 `ConsentGate` 동의 직후 즉시 홈 화면 렌더링(`MissingViewState=0`, 백지 화면 0건).
  - **외부 OpenStreetMap 서울 지도**: 워터마크 없는 OSM 서울 거리 지도 및 카테고리/`면세` 핀 라벨(`01-map.png`), 선택 핀 시트 및 `네이버지도`/`카카오맵`/`Google Maps` 1탭 내비게이션 링크(`02-map-pin-sheet.png`) 확인.
  - **공개 매장 페이지 → 실메뉴 주문**: 공개 Store Page(`03-store-page.png`) → `메뉴 보고 주문` 클릭 시 레거시 기기 등록 없이 실메뉴(`22,000원`, `5,000원`)·장바구니 및 `tax-free-checkout-card` (`15,000원` 면세 기준 충족) 정상 표시.
  - **Travel AI 프로필 추천**: `'p09'` 인라인 동의 부여 → `seoul` HTTP `200`, `● GPT AI 추천` 배지, 한국어 현지화 추천 사유 칩 및 KST 일정 시각 렌더링(`05-ai-profile-recs.png`).
  - **AI 컨시어지**: 콜드 상태 `TravelMap` 이동 칩(`07a-cold-map-nav.png`), `CustomerOrders` 매장 디렉터리 이동 칩(`07b-concierge-store-dir.png`, HTTP 404 `0건`), 응급 키워드 `119` 입력 시 즉시 적색 배너 노출(`08-concierge-emergency.png`, OpenAI 호출 `0회`).
  - **Travel Memories & GPT 트립 리캡**: `0 m` 초기 빈 상태 → 프리셋 2건 등록 → GPT 트립 리캡 생성(`09-memories-recap.png`: `2곳`, `6.7 km`, `60,000원`, `5,500원`).
  - **런타임 안전 지표**: `FATAL EXCEPTION=0`, `AndroidRuntime FATAL=0`, `RedBox=0`, `OPENAI_API_KEY` 로그 유출 **0건**.

### 4.4 `P05` Web · `P10` 적합성/DB 컴포지션 · `deploy/demo` 검증
- **`P05` Web**: `scripts.test`에 `consoleHardening.mjs` 포함 **11/11 PASS** + `vite build` **PASS**.
- **`P10` Conformance & DB**: `run_conformance.py` **14/14 PASS**, `test_abi_manifest_parity.py` **7/7 PASS**, `baseline/verify.py` **PASS**, PostgreSQL 15 `test_composition.py` (`p09` `022` 마이그레이션 포함) **PASS**.
- **`deploy/demo` & 라이브 OpenAI GPT (`https://api.openai.com/v1`, `gpt-4o-mini`, `OPENAI_TIMEOUT_MS=12000`) E2E 검증**:
  - **라이브 OpenAI API 검증**: `node deploy/demo/verify-travel-gpt.mjs --gateway http://127.0.0.1:18180 --require-openai` → **exit 0 (`11/11 PASS`, `provider === "openai"`)** (모의 업스트림 `:18080` `11/11 PASS`와 함께 양쪽 모두 통과):
    - **하이브리드 추천 (`region: "seoul"`, `ko`)**: HTTP `200`, **`4,583 ms`**, `provider: "openai"`, `rankingMode: "hybrid_70_30"`, 한국어 자연어 추천 사유 반환 (`NU54 Seoul Flagship Cafe` `97.92`, `Jongno Hanwoo Galbi House` `91.82`, `Bukchon Hanok Tea House` `81.54`).
    - **컨시어지 PII + GPT (`010-1234-5678`, `M12345678`)**: HTTP `200`, **`2,324 ms`**, `provider: "openai"`, `role: "assistant"`, `piiLeakDetected: false` (`[REDACTED_PHONE]` / `[REDACTED_PASSPORT]` 마스킹), 검증된 `TravelMap` 액션 칩 포함.
    - **컨시어지 응급 (`"불이 났어요 119 도와주세요"`)**: HTTP `200`, **`2 ms`**, `provider: "playbook_fallback"`, `role: "system_playbook"`, `recommendEscalate: true`, `112`/`119`/`1330` 안내 보존 (**OpenAI 호출 `0`회**).
    - **트립 리캡 (`ko`)**: HTTP `200`, **`1,694 ms`**, `provider: "openai"`, 결정론적 통계(`1`곳 방문, `22,000 KRW` 소비, `2,000 KRW` 세금 절감) + 한국어 GPT 서사 및 작별 인사 생성.
    - **보안 감사**: 4개 데몬(`opsd`, `placesd`, `recordsd`, `demo-gateway`) 로그 전체에서 API 키 문자열 노출 **`0`건**, 환경변수로만 전달되며 디스크 비저장 확인.
  - `demo-gateway.mjs` 매장·메뉴 정규화 포함 `node --test`: **13/13 PASS**.
  - `bash -n deploy/demo/start-demo-stack.sh`: **PASS**.
  - 커스텀 `P05_SUPPORT_HMAC_SECRET` 기반 상담 에스컬레이션 → P05 운영자 답변 동기화 **PASS**.

### 4.5 독립 검증(V1 + V2)에서 포착·조치 완료된 결함 7건
1. **V1 #1 (`verify-travel-gpt.mjs`)**: `--gateway` 모드에서 `/travel/healthz` 경로 불일치 검출 → 게이트웨이 프리픽스 라우팅 정합화 후 11/11 PASS.
2. **V1 #2 (`P05_SUPPORT_HMAC_SECRET`)**: `start-demo-stack.sh`에서 `opsd --dev`와 `recordsd --dev` 간 커스텀 `P05_SUPPORT_HMAC_SECRET` 전달 불일치 → 동일 시크릿 주입으로 에스컬레이션·답변 양방향 동기화 복구.
3. **V2 #1 (지도 타일 워터마크)**: Carto 업스트림의 `ETag: "wm-*"` 워터마크 타일 응답 포착 → OpenStreetMap Standard 주 업스트림 + Humanitarian 폴백 전환 및 `placesd`의 `wm-*` / `W/"wm-*"` 워터마크 응답 거부 로직 추가.
4. **V2 #2 (공개 매장 메뉴 경로·정규화)**: `--dev` 공개 메뉴 조회 경로 및 `demo-gateway` 메뉴 응답 스키마 정규화 누락 수정 → P02 `메뉴 보고 주문`에서 `22,000원`/`5,000원` 실메뉴 정상 로드.
5. **V2 #3 (콜드 `TravelMap` 이동 칩 데드락)**: 컨시어지 등에서 초기 상태 `TravelMap` 이동 시 동작 정지 결함 수정(`07a-cold-map-nav.png` 검증).
6. **V2 #4 (`CustomerOrders` 매장 디렉터리 404)**: 컨시어지 `CustomerOrders` 매장 디렉터리 전환 시 404 발생 결함 수정(`07b-concierge-store-dir.png`, 404 0건).
7. **V2 #5 (RN 0.87 Fabric `SafeAreaProvider` 마운트 전환)**: `ConsentGate` 통과 직후 홈 전환 시 화면 누락(`MissingViewState`) 위험 → `App.tsx` 루트 최상위로 `SafeAreaProvider` 승격 후 즉시 홈 렌더링 확인.

### 4.6 시연 전 잔여 체크포인트 (일정 게이트 기반 3건)
1. **22:00 KST 이후 실물 보드 플래싱 (`TC-SIM-08`)**: [DEMO-DEPLOYMENT-RUNBOOK.md](../deployment/DEMO-DEPLOYMENT-RUNBOOK.md) Part 6 절차에 따라 `fw.py build --release --spending --approtect --security-counter=1` 및 실물 1대 단독 플래싱·수동 인수.
2. **2026-12-04 02:55 KST 이후 Sepolia `setSpender`**: `ChargeDeposit`(`0x5987011531B99084b1ff099Be55fC53833bF704b`)의 `setSpender` 1건 트랜잭션 실행으로 `WonRedeem` 공식 spender 활성화.
3. **클라우드 Supabase/Vercel 운영 배포 및 08:30 리허설**: Supabase Session Pooler(`:5432`) 마이그레이션, Vercel `/ops/` 배포 및 `TC-E2E-08` 15분 리허설 수행.

---

## 5. 전 제품 간 유기적 통합 검증 요약 (`TC-INT-01` ~ `TC-INT-10`, `10/10 PASS`)

- **상세 통합 보고서**: [CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md](./CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md)
- **마스터 매뉴얼 승격 현황**: 독립 4개 병렬 스위트(`X1`~`X4`)에서 `TC-INT-01` ~ `TC-INT-10` **10/10 PASS (100%)**를 달성하여, [ALL-PRODUCTS-TEST-CASE-MANUAL.md](./ALL-PRODUCTS-TEST-CASE-MANUAL.md) 기준 전체 승인 수치가 `65 / 82`에서 **`75 / 82`**로 승격되었다(실물 보드 플래싱 `TC-SIM-08`, `02:55 KST` `setSpender`, 클라우드 배포·`08:30` 리허설 등 일정/하드웨어 게이트 7건만 미체크 유지).
- **통합 실행 중 포착·종결된 신규 결함 7건 (전수 재검증 PASS)**:
  1. **`deploy/demo` (`start-demo-stack.sh` / `demo-gateway.mjs`)**: `wait_http`의 `set -e` 환경 `((i++))` 초기 종료 결함 수정(`i=$((i + 1))`), `DEMO_REQUIRED_SERVICES` 동적 계산 및 비활성 업스트림(`p07-indexer` 미기동 시 `indexer.required: false`로 `/demo/healthz` `200 OK`) 정합화 (`demo-gateway.test.mjs` **15/15 PASS**).
  2. **`P05` (`internal/settlement/rental_redeem.go` + `cmd/opsd`)**: 소비된 `0x8d` 128B 증명 및 `wipeNonce`의 동일/타 `assignmentId` 재제출에 대해 `WipeReplayStore`와 인플라이트 락으로 **`409 Conflict` (`WIPE_ATTESTATION_REPLAY`)** 차단 및 `updatedAt` 불변 보장 (`internal/settlement` **42 PASS**, `cmd/opsd` **30 PASS**).
  3. **`P07` (`internal/chainview/charge_exchange.go` + `internal/ingest/charge_events.go` + `migrations/024_charge_exchange_contest_resolution.sql`)**: Dual-Anvil 동시 인제스트 시 `pg_advisory_xact_lock(pg_catalog.hashtextextended($1, 0))` 기반 전역 순서 잠금으로 `depositId`/`redeemId` 경합 제거(`100/100` 스트레스 & 라이브 동시 콜드 스타트 `3/3` PASS) 및 `ChargeDeposit.ContestAnswered`/`CompletionRejected` 디코더·`024` 마이그레이션 추가.
  4. **`P10` (`products/p10-platform/database/test_owner_migrations.sql`)**: `chainview.evidence` 테스트 픽스처의 `log_index` 불일치 수정으로 `test_owner_migrations.py` (`p07 001..024` + `p10 001..013`) 통과.
