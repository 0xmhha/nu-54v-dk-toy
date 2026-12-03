# NU-54V-DK C-HAL 시뮬레이터 및 전 제품 통합 코드 검증 결과 보고서

- **작성일**: 2026-12-03
- **기준 설계**: [SIMULATOR-AND-DEMO-ARCHITECTURE.md](../design-v3/SIMULATOR-AND-DEMO-ARCHITECTURE.md)
- **테스트 케이스 매뉴얼**: [ALL-PRODUCTS-TEST-CASE-MANUAL.md](./ALL-PRODUCTS-TEST-CASE-MANUAL.md)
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
| **`P02` (`p02-user-app`)** | Jest(시뮬레이터 브릿지·유선·H-05/H-08), `emulator-5580` 실기동 및 더미 보드 `won-wallet` 6단계 워크스루, Xcode 27.0 iOS 시뮬레이터 빌드 | - 시뮬레이터·지갑 핵심 스위트: **7/7 suites (196/196 tests) PASS** (전체 137/137 suites, 1,589/1,589)<br>- `emulator-5580` 실기동 `simulate_user_app.py --token won --part won-wallet`: **6/6 PASS** (`agree`, `set up`, `part of a won`, `decimal refused`, `whole won sent`, `below one won` — 스크린샷 15장 캡처, 물리 기기 미접촉)<br>- Xcode 27.0 `iphonesimulator`: `** BUILD SUCCEEDED **` | **PASS** |
| **`P03` (`p03-cloud-mpc-wallet`)** | 라이브 PG 15 + 실 3자 임계치 MPC(`mpc-participant` x3 + `mpc-coordinator`) mTLS DKG·서명·복구 세레모니 | - `products/p03-cloud-mpc-wallet/test/run_postgres.py`: 마이그레이션 업그레이드 보존 **PASS**, `TestPostgresRecoveryRefusalAndReview` **PASS**, `TestPostgresWallet` **16/16 PASS (14.27s)**, `TestRealCeremonies` 단건(**60.65s**) & `MULTI=1`(**47.08s**) 모두 **PASS** | **PASS** |
| **`P04` (`p04-merchant-kiosk`)** | Jest 전체 + `test_order_flow.py --token all` 라이브 키오스크 주문 + `emulator-5580` APK 실기동·화면 전환 | - `pnpm -C products/p04-merchant-kiosk test`: **35/35 suites (281/281 tests) PASS**<br>- `test_order_flow.py --token all`: 3종 토큰(`usd`/`won`/`krwc`) 합계 **172건 키오스크 요청 0실패**<br>- `emulator-5580` `com.nu54kiosk` 실기동(`매장 주문` 17노드 → `기존 대여 결제` 전환, `fatal=0`)<br>*(비고: `simulate_kiosk_app.py`의 부가 스크립트 `cafe-menu.cjs`는 호스트 기본 `NODE_PATH`에 `playwright` 패키지 미설치로 중단 — P04 앱 자체 동작과는 무관)* | **PASS*** |
| **`P05` (`p05-operations-backoffice`)** | 라이브 `opsd --dev :8090` + P05 Web `:5173` + 실제 Chrome CDP `:9222` + 라이브 mTLS PG 15 `test_order_flow.py` + Vercel 빌드 | - `p05-backoffice-web` 빌드(`640ms`) + `10/10` 테스트 + `vercel.json` 리라이트 타깃(`assets/index-*.js`, `index.html`) 검증 완료<br>- 실제 Chrome CDP + 신규 C-HAL 시뮬레이터 병렬 기동: `RentalReturnConsole` `wipeNonce` 생성 → 120B `0x8d` 제출 **`200 OK`**, `uiShowsWipeVerifiedBadge=true`, `consoleErrors=0`, `http4xx5xx=0`, `favicon404=0` | **PASS** |
| **`P06` (`p06-stablenet-contracts`)** | 라이브 Dual-Anvil (`11155111` + `8283`) 전 계약 배포·정방향·에스크로·역환전 실행 + 공개 시험망 실트랜잭션 기록 | - Dual-Anvil E2E: `TestUSDC3009`, `TestKRW3009`, `ChargeDeposit`, `WonPool`, `OrderEscrow`, `WonReturnVault`, `WonRedeem` 전 거래 채굴(`boardKRW=0`, `poolKRW=493,000,000`, `merchantKRW=7,000,000`, `touristUSDC=950,000,000`)<br>- `test_order_flow.py --token all`: **28/28 flows PASS (168s)** | **PASS** |
| **`P07` (`p07-indexer`)** | 라이브 PG 15 + Dual-Anvil(`:18545`/`:18546`) 대상 `indexer charge-exchange` 실동기화 및 HTTP/CORS 조회 | - `GET /v2/explorer/exchange` **`200 OK`**, `Access-Control-Allow-Origin: http://127.0.0.1:5173`, `depositId` 및 `redeemId` 두 체인 이벤트 병합 조회 확인 | **PASS** |
| **`P08` (`p08-market-services`)** | 라이브 PG 15 + Anvil `8283` + 더미 호스트 보드 서명기(`test_device_evm`) + `marketd deploy` & `marketd serve` 라이브 HTTP | - `TestIsolatedMarketExecutionAndKeeperRestart`: **PASS (6.38s)**<br>- 라이브 `marketd serve`: `GET /v1/profile` (`chainId: 8283`, `p08-isolated-8283-v1`) **`200 OK`**, `GET /v1/wallet/...` **`200 OK`** | **PASS** |
| **`P09` (`p09-travel-ai`)** | 라이브 `placesd` + `P05` 예약 홀드(`test_travel_booking_integration.py`) + 라이브 `recordsd --dev :8091` ↔ `opsd --dev :8090` 양방향 동기화 | - `placesd` + `P05` 예약: `TestTravelPublicLookupAndLastSeatsTLS` 등 **9/9 PASS**<br>- `recordsd --dev` ↔ `opsd --dev`: 프로필(`200`), PII 마스킹(`[REDACTED_PHONE]`/`[REDACTED_PASSPORT]`/`[REDACTED_COORDS]`), 응급 `112`/`119`/`1330`, HMAC 티켓 에스컬레이션 → P05 운영자 답변 → **`operatorReplySyncedToP09=true`** | **PASS** |
| **`P10` (`p10-platform`)** | 크로스-언어 적합성, ABI 매니페스트 패리티, 베이스라인, PG 15 6개 제품 DB 컴포지션 | - `run_conformance.py`: **14/14 PASS (0 skipped)**<br>- `test_abi_manifest_parity.py`: **7/7 PASS**<br>- `baseline/verify.py`: **PASS**<br>- `test_composition.py` (PG 15): **PASS** (`p03/p05/p07/p08/p09/p10` 스키마·RBAC·`field-purpose.json` 100% 일치) | **PASS** |
| **배포 준비 (`Vercel` / `Supabase` / `Mobile`)** | `vercel.json`·스크립트 정적 검사 + **Supabase PG 15 비-슈퍼유저/`anon` 드라이런** + 24종 시험망 개인키 유출 스캔 | - `deploy/supabase/migrate-supabase.sh` PG 15 드라이런(`anon`/`authenticated` 시뮬레이션): 6개 제품 전 마이그레이션 통과, **`public_create_revoked=t | legacy_rls_enabled=6/6 | anon_privs=0` (`SUPABASE_DRYRUN_ANON_PRIV_LEAKS=0`)**<br>- `bash -n` 3개 스크립트 **PASS**, JSON/YAML 파싱 **PASS**, 신규 문서 4종 로컬 링크 **0오류**, 24종 시험망 개인키 유출 스캔 **`leaks=0`** | **PASS** |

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
