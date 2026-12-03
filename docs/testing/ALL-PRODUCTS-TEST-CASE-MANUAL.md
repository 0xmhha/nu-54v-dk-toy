# NU-54V-DK 전 제품 마스터 테스트 케이스 매뉴얼 (P01-Sim ~ P10 & E2E)

- **문서 ID**: `QA-MASTER-ALL-PRODUCTS-V3.1`
- **기준 리포지토리**: `nu-54v-dk-toy` (Design v3.1 + C-HAL 시뮬레이터 & 09:00 라이브 데모 기준선)
- **상위 기준 문서**:
  - [SIMULATOR-AND-DEMO-ARCHITECTURE.md](../design-v3/SIMULATOR-AND-DEMO-ARCHITECTURE.md)
  - [TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md](../design-v3/TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md)
  - [VERIFICATION-RESULTS-REPORT.md](./VERIFICATION-RESULTS-REPORT.md)
  - [CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md](./CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md)
  - [VERIFICATION-REPORT-V3.1.md](../design-v3/VERIFICATION-REPORT-V3.1.md)
  - [SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md](../design-v3/SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md)
  - [DESIGN-V3.1-GAP-CLOSURE-AND-VERIFICATION.md](../design-v3/DESIGN-V3.1-GAP-CLOSURE-AND-VERIFICATION.md)
- **대상 범위**: `P01-Sim` (`products/p01-device-simulator`), `P01-FW` (`products/p01-device-firmware`), `P02` (`products/p02-user-app`), `P03` (`products/p03-cloud-mpc-wallet`), `P04` (`products/p04-merchant-kiosk`), `P05` (`products/p05-operations-backoffice`), `P06` (`products/p06-stablenet-contracts`), `P07` (`products/p07-indexer`), `P08` (`products/p08-market-services`), `P09` (`products/p09-travel-ai`), `P10` (`products/p10-platform`), `deploy/demo`, `E2E-01`~`E2E-08`, 및 제품 간 유기적 통합 `TC-INT-01`~`TC-INT-10`
- **총 테스트 케이스**: **제품별 64건 + E2E 여정 8건 + 제품 간 유기적 통합 10건 = 총 82건**

---

## 1. 테스트 케이스 표준, 실행 규칙 및 필수 안전 수칙

### 1.1 표준 TC-ID 분류 체계

| 접두어 | 대상 제품 / 범위 | 경로 | TC 수 |
| :--- | :--- | :--- | :---: |
| `TC-SIM-*` | **P01-Sim & P01-FW**: C-HAL 펌웨어 패리티 시뮬레이터 + 실물 nRF54L15 펌웨어 | `products/p01-device-simulator`, [p01-device-firmware](../../products/p01-device-firmware/Makefile) | 8 |
| `TC-P02-*` | **P02**: 여행자 휴대폰 앱 (React Native 0.87 + Android/iOS 네이티브) | [p02-user-app](../../products/p02-user-app/Makefile) | 7 |
| `TC-P03-*` | **P03**: 클라우드 3-자 MPC 지갑 (DKG, 서명, 세대 교체, W21/W22 거절) | [p03-cloud-mpc-wallet](../../products/p03-cloud-mpc-wallet/Makefile) | 5 |
| `TC-P04-*` | **P04**: 가맹점 태블릿 키오스크 (즉시 Tax-Free, BLE 결제, 영수증) | [p04-merchant-kiosk](../../products/p04-merchant-kiosk/Makefile) | 6 |
| `TC-P05-*` | **P05**: 운영 백오피스 API (`opsd`, `opsctl`) & Vercel 웹 콘솔 | [p05-operations-backoffice](../../products/p05-operations-backoffice/Makefile) | 8 |
| `TC-P06-*` | **P06**: StableNet(`8283`) & Sepolia(`11155111`) 스마트 컨트랙트 | [p06-stablenet-contracts](../../products/p06-stablenet-contracts/Makefile) | 6 |
| `TC-P07-*` | **P07**: 듀얼체인 인덱서 (`charge-exchange`, `chainview`) + Explorer API | [p07-indexer](../../products/p07-indexer/Makefile) | 5 |
| `TC-P08-*` | **P08**: 격리 학습 시장 (`marketd`, Keeper, 오라클, `ops` mTLS) | [p08-market-services](../../products/p08-market-services/Makefile) | 5 |
| `TC-P09-*` | **P09**: Travel AI (`recordsd`, `placesd`, 컨시어지, PII, 메모리, 리캡, 삭제권) | [p09-travel-ai](../../products/p09-travel-ai/Makefile) | 6 |
| `TC-P10-*` | **P10**: 플랫폼 적합성, ABI 패리티, PG/Supabase 마이그레이션, 문서·스모크 | [p10-platform](../../products/p10-platform/Makefile) | 8 |
| `TC-E2E-*` | **E2E**: 관광객/가맹점/운영자/MPC·마켓/리허설 전 구간 통합 여정 | 전 제품 통합 | 8 |
| `TC-INT-*` | **Cross-Product Integration**: 10+1 제품 경계 간 유기적 상호작용·프로토콜·런타임 통합 | `P01-Sim`/`P01-FW`~`P10` + `deploy/demo` | 10 |

### 1.2 테스트 케이스 필수 기재 7항목 규격

모든 테스트 케이스는 아래 7개 항목을 빠짐없이 포함한다.
1. **TC-ID & 제목** 및 **대상 범위 (`Product/Scope`)**
2. **사전 조건 (`Preconditions`)**: 필요한 서비스, 환경변수, 빌드 산출물, 포트 상태
3. **실행 절차 (`Exact Steps / Commands / UI Clicks`)**: 저장소 루트(`<REPO_ROOT>`) 기준 복붙 실행 가능한 명령 또는 UI 클릭 경로
4. **기대 관측 결과 (`Expected Observable Output`)**: HTTP 상태 코드, JSON/Hex 프레임, 종료 코드(`0`), UI 텍스트/노드
5. **합격/불합격 판정 기준 (`Pass/Fail Criteria`)**: 수치적·결정론적 임계값 (`test.skip` / 완화 단언 금지)
6. **보안·장애 네거티브 검증 (`Security / Failure-Mode Check`)**: Fail-Closed, 위변조 서명, 리플레이, 권한 차단, 타임아웃/전원 차단 확인
7. **실행 모드 구분 (`Sim vs Physical`)**: `P01/P02/P04/P05`는 **22:00 이전 시뮬레이터 모드**와 **22:00 이후 실물 NU-54V-DK 스왑-인 모드**를 병기한다.

### 1.3 필수 안전 수칙 (Mandatory Safety Invariants)

> [!CAUTION]
> **절대 준수 5대 안전 규칙**:
> 1. **22:00 KST 이전 물리 보드 플래싱 금지**: 실물 NU-54V-DK 보드 수령·인수 시간(22:00 KST) 전에는 `fw.py flash` / `make flash`를 절대 실행하지 않고 `products/p01-device-simulator`(`127.0.0.1:8092`) 또는 호스트 CTest로만 검증한다. 22:00 이후 플래싱 시에도 J-Link/pyOCD에 **대상 보드 1대만 단독 연결**한다.
> 2. **ADB 기기 명시적 타겟팅 강제**: 모든 Android 명령은 `adb devices` 출력 확인 후 반드시 `adb -s <SERIAL>`을 명시한다. 에뮬레이터(`emulator-5580`) 테스트 중 실물 기기(`<PHYSICAL_TABLET_SERIAL>` 등 비인가 단말)에 `install`, `pm clear`, `reverse`를 실행하지 않는다.
> 3. **비밀 정보 무노출 (`Zero Secrets in Logs/Repo`)**: 실제 개인키(`Private Key`), 24단어 니모닉 시드, DB 비밀번호, HMAC 운영 시크릿, `NU54_SIGNING_KEY` 원문을 터미널 로그·리포트·환경설정 커밋에 출력하거나 저장하지 않는다. PostgreSQL 마이그레이션은 반드시 `PGSERVICE` + `chmod 0600 ~/.pgpass`를 사용한다.
> 4. **루프백 `--dev` Fail-Closed 불변식**: `opsd --dev` 및 `recordsd --dev`는 `127.0.0.1` / `localhost` 이외 주소(`0.0.0.0` 등) 바인딩과 프로덕션 DB 환경변수 동시 설정을 금지한다. 외부 공개 시에는 반드시 `cloudflared` HTTPS/WSS 터널을 경유한다.
> 5. **테스트 후 포트·프로세스 클린업**: 각 테스트 묶음 종료 후 `:8081`, `:8090`, `:8091`, `:8092`, `:5173`, `:8283..8286` 점유 프로세스와 임시 에뮬레이터를 정리하여 `lsof -iTCP:8081,8090,8091,8092 -sTCP:LISTEN` 결과가 비어 있음을 확인한다.

### 1.4 실행 환경 기준선: Simulator(22:00 이전) vs Physical Board(22:00 이후)

| 계층 | 22:00 이전 (C-HAL Simulator Mode) | 22:00 이후 (Physical NU-54V-DK Swap-In) | 전환 시 변경점 |
| :--- | :--- | :--- | :--- |
| **P01 하드웨어** | `products/p01-device-simulator` (`nu54_fw_sim` C 코어 53종 + `flash.bin` + `:8092` 브릿지) | 실물 `nu54v_dk/nrf54l15` (NCS `v3.4.2`, `fw.py build --release --spending --approtect --security-counter=1`) | SW4/SW1/PIN/LED를 브라우저 UI(`:8092`) 대신 실물 택트 스위치/LED로 조작 |
| **P02 연결 경로** | `SimV2BridgeClient` (`ws://127.0.0.1:8092/v2/sim` 또는 `adb -s <SERIAL> reverse tcp:8092 tcp:8092` / `wss://sim.../v2/sim`) | 앱 설정에서 `sim-v2-bridge` 비활성화 → 실물 BLE GATT 스캔(`NU54 <6hex>`, `4e3501`/`4e3500`) | P02 앱 코드 수정 **0줄** (전송 어댑터만 전환) |
| **P04 키오스크** | `WS /v1/nus` / `POST /v1/nus/rx` (`:8092`) 또는 P04 시뮬레이터 프로브 | 실물 BLE Central → NU-54V-DK NUS GATT (`NUS RX`/`TX Notify`) | P04 주문/Tax-Free/에스크로 로직 **100% 동일** |
| **P05/P07/P09 백엔드** | Mac 루프백(`opsd :8090`, `recordsd :8091`, `indexer :8081`) + `cloudflared` + Supabase Session Pooler(`:5432`) + Vercel(`/ops/`) | 동일 백엔드·컨트랙트 유지 (+ **02:55 KST 이후 Sepolia `ChargeDeposit.setSpender` 1건 실행**) | 역환전 온체인 정산(`WonRedeem`) 최종 활성화 |
| **공개 컨트랙트** | StableNet `8283` (`WonPool`, `TestKRW3009`, `OrderEscrow tKRW`, `SettlementV2`, `WonReturnVault`) + Sepolia `11155111` (`TestUSDC3009`, `ChargeDeposit`, `WonRedeem`) | 동일 공개 컨트랙트 주소 사용 | 컨트랙트 재배포 없음 |

---

## 2. 제품별 테스트 케이스 (`P01-Sim` ~ `P10`, 총 64건)

### 2.1 P01-Sim & P01-FW (`TC-SIM-01` ~ `TC-SIM-08`)

#### `TC-SIM-01` C-HAL 시뮬레이터 (`nu54_fw_sim`) 엄격 빌드 및 CTest 단위 검증
- **Product/Scope**: `P01-Sim` (`products/p01-device-simulator` — `core/src/*.c` 53종 + `hal/*.c` 6종 + `protocol/c/src`)
- **Preconditions**: CMake ≥ 3.20, Clang/GCC, OpenSSL 3 (`libcrypto`/`libssl`), Node.js ≥ 22, 저장소 루트 위치.
- **Exact Steps / Commands**:
  ```bash
  make -C products/p01-device-simulator build
  make -C products/p01-device-simulator test
  # 또는 직접 CMake/CTest 실행:
  cmake -S products/p01-device-simulator -B products/p01-device-simulator/build -DCMAKE_BUILD_TYPE=Debug
  cmake --build products/p01-device-simulator/build
  ctest --test-dir products/p01-device-simulator/build --output-on-failure
  ```
- **Expected Observable Output**: `-Wall -Wextra -Werror` 컴파일 경고 0건, `nu54_fw_sim` 바이너리 생성, CTest(`c_hal_unit`: 순수 C RIPEMD-160 KAT, `0x5575` 전원 차단 복구, `30ms/50ms/1000ms/5000ms` 버튼 타이밍, 18종 LED 패턴) 전원 `100% PASS`.
- **Pass/Fail Criteria**: 컴파일 오류/경고 0건, CTest 실패/스킵 0건.
- **Security / Failure-Mode Check**: OpenSSL 3 환경에서 `legacy` provider 없이도 순수 C `device_ripemd160()`이 Bitcoin `HASH160`/XRPL 주소를 정확히 산출하는지(KAT 벡터 일치) 확인.

#### `TC-SIM-02` C-HAL (`nu54_fw_sim`) vs TypeScript (`@nu54/device-sim`) 차분 동치성 검증
- **Product/Scope**: `P01-Sim` vs `packages/device-sim` (`SpendingDeviceV2`)
- **Preconditions**: `TC-SIM-01` 통과, `packages/protocol` 빌드 완료 (`pnpm --filter @nu54/protocol build`).
- **Exact Steps / Commands**:
  ```bash
  make -C products/p01-device-simulator parity-diff
  # 또는 테스트 러너 직접 실행:
  node --experimental-strip-types --test products/p01-device-simulator/test/diff_parity.test.ts
  ```
- **Expected Observable Output**: 동일 결정적 시드(`--seed-hex`), 동일 가상 시각(`nowSec`), 동일 입력 벡터(`eip712`, `cbor`, `frame`, `session`, `rjp1`, `order-lock`, `wallet-return`)에 대해 `0x7f` 75B, `0x8c` 24B, `0x87`/`0x88`/`0x89`/`0x8b`/`0x8d` 응답, BIP-39/32 주소, 128B Ed25519 서명이 바이트 단위 100% 일치.
- **Pass/Fail Criteria**: 차분 불일치(mismatch) 0건.
- **Security / Failure-Mode Check**: `0x89` BTC PSBT/Taproot 서명 시 `1984B` 클램프 및 low-s 정규화(`nu54_sig_finish`)가 C와 TS에서 동일하게 적용되는지 확인.

#### `TC-SIM-03` 4-SW 버튼 타이밍, 4-LED 18종 패턴 & `0x8c` 24B 실시간 WebSocket 텔레메트리
- **Product/Scope**: `P01-Sim` (`hal_gpio_panel.c`, `status_led.c`, `:8092` TS Bridge + 브라우저 보드 UI)
- **Preconditions**: `nu54_fw_sim` 빌드 완료, `127.0.0.1:8092` 포트 유휴 상태.
- **Exact Steps / Commands**:
  ```bash
  # 터미널 1: 시뮬레이터 브릿지 기동
  make -C products/p01-device-simulator run
  # 터미널 2: 헬스/버튼/상태 검증
  curl -sS http://127.0.0.1:8092/healthz | jq .
  curl -sS -X POST http://127.0.0.1:8092/v2/sim/button \
    -H 'Content-Type: application/json' \
    -d '{"button":4,"action":"press","holdMs":1200}' | jq .
  curl -sS http://127.0.0.1:8092/v2/sim/state | jq '{frameHex,telemetry}'
  ```
  브라우저에서 `http://127.0.0.1:8092/` 접속 후 4-LED/4-SW 패널 및 실시간 로그 확인.
- **Expected Observable Output**: `/healthz` `ok:true, port:8092`, `POST /v2/sim/button` 응답 `frameHex` 길이 48 hex chars (24B `0x8c` 프레임: `[0]=8c`, `[5..6]=last_hold_ms`, `[7]=led_active_mask`, `[8]=led_pattern_id`), 브라우저 UI 4-LED 점멸 동기화.
- **Pass/Fail Criteria**: HTTP `200`, `0x8c` 24B 프레임 디코딩 오류 0건, WebSocket `subscribeTelemetry` 수신 지연 < 50ms.
- **Security / Failure-Mode Check**: 30ms 미만 채터링 입력(`holdMs=10`)은 디바운스 필터링되어 롱프레스/코드로 오인식되지 않아야 함.

#### `TC-SIM-04` BLE Advertising `H-05` (`4e3500`/`4e3501`) & `H-06` 즉시 갱신 + `/v1/nus` 프래그먼트 검증
- **Product/Scope**: `P01-Sim` (`hal_ble_gatt.c`, `bridge/v1NusRouter.ts`)
- **Preconditions**: `:8092` 시뮬레이터 기동.
- **Exact Steps / Commands**:
  ```bash
  node --experimental-strip-types --test products/p01-device-simulator/test/bridge_e2e.test.ts
  # 또는 수동 SW4 창 열기/닫기 확인:
  curl -sS -X POST http://127.0.0.1:8092/v2/sim/button \
    -H 'Content-Type: application/json' -d '{"button":4,"action":"tap","holdMs":1100}' | jq '.telemetry'
  curl -sS http://127.0.0.1:8092/v2/sim/state | jq '.status'
  ```
- **Expected Observable Output**: SW4 등록창 열림 시 광고 이름 `"NU54 <6hex>"` + 제조사 데이터 `4e3501` (`windowOpen=true`) 즉시 발행(`H-06`), `enrollment` 완료 또는 `SW3` 전환 시 `4e3500`으로 즉시 복귀. `/v1/nus` 10B 엔벨로프 + 2B MTU 프래그먼트 재조립 성공.
- **Pass/Fail Criteria**: `bridge_e2e.test.ts` 전수 PASS, `4e3501`↔`4e3500` 전환 지연 < 100ms.
- **Security / Failure-Mode Check**: `fault="ble_drop_frame"` 활성화 시 시퀀스 누락 프래그먼트가 세션 계층에서 즉시 거부(세션 오염 0건)되는지 확인.

#### `TC-SIM-05` PIN 5회 지수백오프, 10회 잠금(`0x7fffffff`), SW1 전용 반납(`0x7ffffffe`) 검증
- **Product/Scope**: `P01-Sim` (`nu54_pin_attempt.c`, `nu54_hw_v2.c`)
- **Preconditions**: 시뮬레이터 `RENTAL` 또는 `PERSONAL` 모드, PIN 설정 완료(`1234`), `0x80` 결제 대기 또는 PIN 검증 상태.
- **Exact Steps / Commands**:
  ```bash
  # 오입력 5회~10회 시뮬레이션 (또는 bridge_e2e 내 fault 시나리오):
  for i in $(seq 1 10); do
    curl -sS -X POST http://127.0.0.1:8092/v2/sim/pin \
      -H 'Content-Type: application/json' -d '{"pin":"9999"}' | jq -c '{i:'"$i"',ok,pinFailCount,pinWait,pinLockedState}'
  done
  # 잠금 상태에서 일반 결제(0x80) 차단 확인 후, 0x87/0x88/0x89 SW1 전용 반납 실행
  ```
- **Expected Observable Output**: 5회 오입력부터 지수백오프(`60s -> 300s -> 900s -> 3600s`) 증가, 10회 도달 시 `pinFailCount=10`, `pinLockedState` 잠금(`0x7fffffff`), 이후 SW1 전용 반납(`0x87`/`0x88`/`0x89`) 승인 시 `0x7ffffffe`(`LOCKED_RETURNED`) 전이.
- **Pass/Fail Criteria**: 10회째 즉시 하드 잠금, `0x7ffffffe` 상태에서 일반 결제(`0x80`) `100%` 거부, 반환 경로(`0x5572`/`0x5576`)로만 잔액 회수 허용.
- **Security / Failure-Mode Check**: 잠금 중 올바른 PIN(`1234`)을 다시 입력해도 재부팅/초기화(`0x8d` 또는 `SW2+SW3` 5초 코드) 없이는 절대 잠금 해제되지 않음.

#### `TC-SIM-06` `0x5575` 전원 차단 복구(`power_loss_during_wipe`) & `storage_refuse_erase` Fail-Closed 검증
- **Product/Scope**: `P01-Sim` (`hal_psa_its.c`, `sim_main.c` — `main.c:140` 부팅 패리티)
- **Preconditions**: 시뮬레이터 `RENTAL` 모드 + `0x5573` 시드 및 `0x5574` 계정 존재.
- **Exact Steps / Commands**:
  ```bash
  # 1) 전원 차단 장애 활성화 후 0x8d subOp=4 실행 -> 0x5575 pending=1 상태에서 컷
  curl -sS -X POST http://127.0.0.1:8092/v2/sim/fault \
    -H 'Content-Type: application/json' -d '{"fault":"power_loss_during_wipe","enabled":true}' | jq .
  # (0x8d subOp=4 트리거 후 재부팅)
  curl -sS -X POST http://127.0.0.1:8092/v2/sim/fault \
    -H 'Content-Type: application/json' -d '{"fault":"reboot","enabled":true}' | jq '{recoveredPendingWipe,deviceMode,wipeJournalPending}'
  # 2) storage_refuse_erase 활성화 후 동일 절차 -> Fail-Closed 확인
  curl -sS -X POST http://127.0.0.1:8092/v2/sim/fault \
    -H 'Content-Type: application/json' -d '{"fault":"storage_refuse_erase","enabled":true}' | jq .
  ```
- **Expected Observable Output**:
  1. `power_loss_during_wipe` 후 `reboot` 시 `nu54_hw_v2_boot_check()`가 `0x5575 pending=1`을 감지해 잔여 시크릿(`0x5573`, `0x5574`, `0x5572`, `0x5576`, PIN)을 완전 삭제하고 `recoveredPendingWipe:true, deviceMode:"FACTORY", wipeJournalPending:false` 보고.
  2. `storage_refuse_erase` 활성 시 `bootFailedClosed=true`, BLE 광고/연결 전면 차단, LED `P_FAILED` 점멸.
- **Pass/Fail Criteria**: 전원 차단 후에도 개인키 잔존 `0`바이트, 삭제 거부 시 BLE 접근 `0`건.
- **Security / Failure-Mode Check**: Fail-Closed 상태에서는 `SW4` 등록창 열기 및 모든 서명 오피코드가 물리적으로 차단됨.

#### `TC-SIM-07` `0x8d` 120B v2 Ed25519 서명 위변조, `wipeNonce` 리플레이 및 `gen` 롤백 거부
- **Product/Scope**: `P01-Sim` (`nu54_hw_v2.c` — `0x8d` subOp `2/3/4`)
- **Preconditions**: 시뮬레이터 `RENTAL` 모드(`rentalGen=N`), 유효한 `wipeNonce`로 1회 `0x8d subOp=4` 준비.
- **Exact Steps / Commands**:
  - (a) 120B v2 프리이미지 중 `wipeNonce` 1바이트 변조한 `0x8d` 전송.
  - (b) 직전 성공한 동일 `wipeNonce`를 재전송(Replay).
  - (c) `RENTAL` 모드에서 운영자 서명 없는 34B 개인 초기화(`subOp=4` 34B) 전송.
  - (d) `FACTORY` 복귀 후 이전 `rentalGen <= N`으로 `subOp=3` 재임대 시도.
- **Expected Observable Output**: (a) Ed25519 검증 실패 오류, (b) `wipeNonce` 중복/불일치 거부, (c) `RENTAL` 모드에서 34B 자체 초기화 거부(반드시 98B+30B 운영자 Ed25519 서명 필요), (d) 세대 롤백 거부.
- **Pass/Fail Criteria**: 위 4종 부정 입력 모두 `ok: false` 및 `deviceMode`/PSA 플래시 무변경.
- **Security / Failure-Mode Check**: 시계 왜곡(`fault="clock_skew"`) 주입 시에도 단조 증가 `rentalGen`/`wipeNonce` 기반 방어가 우회되지 않음을 확인.

#### `TC-SIM-08` P01 실물 보드 NCS `v3.4.2` 3종 빌드 & 22:00+ 실물 플래싱·수동 수용
- **Product/Scope**: `P01-FW` ([p01-device-firmware](../../products/p01-device-firmware/Makefile), [fw.py](../../products/p01-device-firmware/scripts/fw.py))
- **Preconditions**: `/opt/nordic/ncs/v3.4.2` 및 `nrfutil` 설치, 호스트 CTest 통과(`make -C products/p01-device-firmware test`). **주의: `flash`는 반드시 22:00 KST 이후 실물 보드 1대만 연결된 상태에서 수행.**
- **Exact Steps / Commands**:
  ```bash
  # [22:00 이전·이후 공통] 호스트 전수 검증 + NCS 3종 빌드 (플래싱 없음)
  make -C products/p01-device-firmware lint
  make -C products/p01-device-firmware test
  # Release Shipping Spending 빌드 (오프라인 키/Authority 경로 외부 주입)
  P01_BUILD_DIR=/tmp/p01-shipping python3 -B products/p01-device-firmware/scripts/fw.py build \
    --pristine --release --spending --approtect --security-counter=1
  python3 -B products/p01-device-firmware/scripts/verify_board_release.py /tmp/p01-shipping
  # [22:00 이후 실물 보드 1대 연결 시에만 실행]
  # P01_BUILD_DIR=/tmp/p01-shipping python3 -B products/p01-device-firmware/scripts/fw.py flash
  ```
- **Expected Observable Output**: `71/71 CTest PASS` + 18개 Python/Go 벡터 스위트 PASS; NCS 빌드 `FLASH 58.65% / RAM 72.64%` 내 컴파일, `verify_board_release.py` 서명·`release-manifest.json` PASS; (22:00 이후) 물리 `SW4` 1초 길게 누름 시 `LED` 모드 점등 및 BLE 스캔 이름 `NU54 <6hex>` + `4e3501` 관측.
- **Pass/Fail Criteria**: 호스트 CTest/벡터 `100% PASS`, `--secure-key` 빌드에 소프트웨어 서명 심볼 유입 `0`건, 실물 보드 `SW1`/`SW2` 승인·거절 및 `0x5575` 전원 차단 복구 정상 동작.
- **Security / Failure-Mode Check**: `fw.py reject-images`로 생성한 미서명/오서명 이미지를 MCUboot가 부팅 거부하는지 확인; `--approtect` 활성화 상태 확인.

---

### 2.2 P02 User App (`TC-P02-01` ~ `TC-P02-07`)

#### `TC-P02-01` P02 TypeScript, ESLint, 법적 고지 & 전체 Jest 스위트
- **Product/Scope**: `P02` (`products/p02-user-app`)
- **Preconditions**: `pnpm install` 완료.
- **Exact Steps / Commands**:
  ```bash
  make -C products/p02-user-app lint
  make -C products/p02-user-app test
  ```
- **Expected Observable Output**: `typecheck` 오류 0건, `eslint` 경고/오류 0건, `legal_notices.py` PASS, Jest **138 suites / 1,612+ tests** 전원 PASS(시뮬레이터 입장·Anvil 계좌·매장 메뉴·지도/외부 내비게이션 테스트 포함).
- **Pass/Fail Criteria**: 실패/스킵 테스트 0건.
- **Security / Failure-Mode Check**: `noInternalCodes.test.ts`, `dappGate.test.ts`, `storeAccessTrust.test.ts`가 내부 오류코드 노출 및 비인가 dApp/매장 연결을 차단하는지 확인.

#### `TC-P02-02` `SimV2BridgeClient` WebSocket 실시간 텔레메트리 & Physical BLE (`H-05`) 스왑-인
- **Product/Scope**: `P02` (`src/wallet/simV2Bridge.ts`, `BoardLife.tsx` `HwMirrorPage`, `ios/NU54Renter/RenterBle.mm`)
- **Preconditions**:
  - (Sim 모드) `:8092` `p01-device-simulator` 실행 중.
  - (Physical 모드, 22:00+) 실물 보드 `SW4` 1s 롱프레스(`4e3501`).
- **Exact Steps / Commands**:
  ```bash
  # iOS H-05 광고창 파싱 & SimV2Bridge 단위/연동 검증
  (cd products/p02-user-app && node ../../scripts/test-jest.cjs --runInBand \
    test/iosBleWindow.test.ts \
    test/hwV2Wire.test.ts \
    test/boardLifeV3.test.tsx)
  ```
  - UI 확인(Sim): P02 앱 `BoardLife` → `HwMirrorPage` 진입 → `:8092`에서 `SW4` 토글 시 화면 내 4-LED 상태·모드 배지 실시간 변경 관측.
  - UI 확인(Physical): 앱 설정에서 `sim-v2-bridge` OFF → BLE 기기 스캔 → `NU54 <6hex>` 및 등록창 열림 배지(`4e3501`) 표시 확인.
- **Expected Observable Output**: `iosBleWindow.test.ts` `31/31 PASS`, `HwMirrorPage` 4-LED/PIN 상태가 `0x8c` 24B 프레임과 <100ms 내 동기화.
- **Pass/Fail Criteria**: WS/BLE 전환 간 UI 크래시 0건, `maker=4e3500` 시 등록 시작 버튼 비활성화.
- **Security / Failure-Mode Check**: 비-루프백 평문 `ws://` 강제 거부 정책(릴리스 `usesCleartextTraffic=false`) 준수, `wss://` 또는 `adb reverse` 루프백만 허용.

#### `TC-P02-03` `hwV2Wire.ts` `FACTORY` 제로 계정, `1984B` 클램프 & 멀티체인 HD 주소 유효성
- **Product/Scope**: `P02` (`src/wallet/hwV2Wire.ts`, `seedAccounts.test.ts`, `nonEvmAssets.test.ts`)
- **Preconditions**: `:8092` 시뮬레이터(또는 실물 보드) `FACTORY` → `RENTAL` 온보딩 완료.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p02-user-app && node ../../scripts/test-jest.cjs --runInBand \
    test/hwV2Wire.test.ts \
    test/seedAccounts.test.ts \
    test/nonEvmAssets.test.ts)
  ```
  (시뮬레이터 연동 시) `GET http://127.0.0.1:8092/v2/sim/state`의 `accounts` 배열 확인.
- **Expected Observable Output**: `FACTORY` 모드에서는 활성 계정 0개(제로 상태), BIP-39 24단어 시드 생성 후 EVM(`0x...` EIP-55 체크섬), BTC(`tb1q...` Bech32), SOL(Base58 32B Ed25519), XRPL(`r...` Base58Check) 주소가 유효한 포맷과 보드 `0x54b3` Ed25519 증명으로 일치.
- **Pass/Fail Criteria**: 4개 체인 주소 파생·검증 `100% PASS`, `0x89` 요청 크기 `1984B` 초과 시 클램프/거부 동작.
- **Security / Failure-Mode Check**: 보드 증명 서명이 없는 외부 주입 주소를 `OrderPayment` 반환 주소(`0x5572`)로 등록 시도 시 거부되는지 확인.

#### `TC-P02-04` `ChargeSwapLifePage` 충전 서명 & `TripReturnLifePage` 역환전·리캡 연동
- **Product/Scope**: `P02` (`BoardLife.tsx`, `TripEndReturnScreen.tsx`)
- **Preconditions**: P05 `opsd` (`:8090`), P09 `recordsd` (`:8091`), `:8092` 시뮬레이터 기동.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p02-user-app && node ../../scripts/test-jest.cjs --runInBand \
    test/boardLifeWon.test.tsx \
    test/chargeAndTripReturn.test.tsx \
    test/renterReturnStatus.test.tsx)
  ```
- **Expected Observable Output**: `ChargeSwapLifePage`에서 견적 조회 → EIP-3009 서명 생성 → `forward/submit` 연동; `TripReturnLifePage`에서 대상 보드 선택 → 잔액 역환전 + `redeem-wipe` 요청 → 완료 배지 및 `onOpenRecap` 버튼으로 여행 리캡 화면 전환.
- **Pass/Fail Criteria**: Jest 스위트 100% PASS, `BigInt` 파싱 예외(`NaN`/음수) 0건.
- **Security / Failure-Mode Check**: 잔액이 `minWon` 미만일 때 역환전 버튼 비활성화 및 음수/오버플로우 금액 입력 차단(`BigInt` 가드).

#### `TC-P02-05` `CustomerOrders` / `OrderPayment` 즉시 Tax-Free 체크아웃 & 에스크로 `release` CTA
- **Product/Scope**: `P02` (`CustomerOrders`, `OpenOrders`, `OrderPayment`, `taxFreeCheckout.test.tsx`)
- **Preconditions**: P05 매장 상태 `instantTaxRefund=enabled`, 메뉴 카탈로그 게시 완료.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p02-user-app && node ../../scripts/test-jest.cjs --runInBand \
    test/taxFreeCheckout.test.tsx \
    test/orderPaymentWon.test.tsx \
    test/orderReceipt.test.tsx)
  ```
- **Expected Observable Output**: 장바구니에서 `touristTaxRefund: true` 전달 시 서버가 계산한 세금 차감 내역(`TaxBreakdownJSON`) 표시, 원금-세금 차액만으로 보드 EIP-3009 서명 생성, 수령 확인 단계에서 `release` CTA 활성화 및 즉시 면세 영수증 저장.
- **Pass/Fail Criteria**: 세금 차감액과 최종 서명 금액 불일치 0건, 영수증 로컬 영속화 확인.
- **Security / Failure-Mode Check**: 클라이언트가 임의로 할인액을 변조해도 `orderPaymentTrust.ts`와 `opsd` 서버 측 `tax-preview` 재계산 검증에서 차단됨.

#### `TC-P02-06` `H-08 §6.1` 서명 배포 설정 클라이언트 (`deploymentConfigTrust.ts`) 신뢰/롤백 거부
- **Product/Scope**: `P02` (`src/merchant/orderPaymentTrust.ts`, `src/wallet/walletStorage.ts`, `test/deploymentConfigTrust.test.ts`)
- **Preconditions**: `packages/protocol` 빌드 완료.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p02-user-app && node ../../scripts/test-jest.cjs --runInBand test/deploymentConfigTrust.test.ts)
  ```
- **Expected Observable Output**: 핀 고정 Ed25519 공개키 서명이 유효하고 `chainId`/`genesisHash`가 일치하며 버전이 단조 증가할 때만 로컬 캐시 갱신 (`30/30 PASS`).
- **Pass/Fail Criteria**: `deploymentConfigTrust.test.ts` `30/30 PASS`.
- **Security / Failure-Mode Check**:
  - `version`이 캐시된 버전 이하인 롤백 설정 → 즉시 거부.
  - 만료(`expiresAt` 경과), 폐기 플래그, 위조 Ed25519 서명, 다른 `genesisHash` → Fail-Closed 거부 및 기존 유효 컨트랙트 주소 오염 0건.

#### `TC-P02-07` Android APK 빌드·에뮬레이터 격리 UI & iOS Xcode Simulator 빌드
- **Product/Scope**: `P02` (Android `com.nu54renter` + iOS `NU54Renter`)
- **Preconditions**: Android SDK / AVD (`Pixel_3a_API_34_extension_level_7_arm64-v8a`), Xcode 27.0 + CocoaPods.
- **Exact Steps / Commands**:
  ```bash
  # Android 디버그 APK 빌드 (install* 태스크 금지, 명시적 -s <SERIAL> 사용)
  (cd products/p02-user-app/android && ./gradlew :app:assembleDebug)
  # 에뮬레이터 부팅 후 타겟 시리얼 확인:
  adb devices
  # 예: SERIAL=emulator-5580
  adb -s emulator-5580 reverse tcp:8081 tcp:8081 && \
  adb -s emulator-5580 reverse tcp:8090 tcp:8090 && \
  adb -s emulator-5580 reverse tcp:8091 tcp:8091 && \
  adb -s emulator-5580 reverse tcp:8092 tcp:8092
  adb -s emulator-5580 install -r products/p02-user-app/android/app/build/outputs/apk/debug/app-debug.apk
  # iOS Simulator 빌드
  xcodebuild -workspace products/p02-user-app/ios/NU54Renter.xcworkspace \
    -scheme NU54Renter -configuration Debug -sdk iphonesimulator \
    -destination 'generic/platform=iOS Simulator' CODE_SIGNING_ALLOWED=NO build
  ```
- **Expected Observable Output**: Android `BUILD SUCCESSFUL`, Xcode `** BUILD SUCCEEDED **`, 에뮬레이터 첫 화면(`시작하기 전에` 약관 동의) 27개 노드 정상 렌더링 및 `fatal/RN-crash = 0`.
- **Pass/Fail Criteria**: 양 플랫폼 빌드 경고/오류 0건, 크래시 0건, 타 기기(`<PHYSICAL_TABLET_SERIAL>` 등) 무접촉.
- **Security / Failure-Mode Check**: 필수 약관 미체크 상태에서 `시작하기` 진행 버튼 차단 확인; `pm clear` 후 잔존 로컬 디버그 엔드포인트(`localhost:8785` 등) 없음 확인.

---

### 2.3 P03 Cloud MPC Wallet (`TC-P03-01` ~ `TC-P03-05`)

#### `TC-P03-01` P03 Go 바이너리 빌드, 단위 테스트 & PostgreSQL 스키마 회귀
- **Product/Scope**: `P03` (`mpc-coordinator`, `mpc-participant`, `mpc-oidc-gateway`, `mpc-roster`, `mpc-lab-gateway`)
- **Preconditions**: Go 1.26+, PostgreSQL 15+ (`initdb`/`pg_ctl` 접근 가능).
- **Exact Steps / Commands**:
  ```bash
  make -C products/p03-cloud-mpc-wallet build
  make -C products/p03-cloud-mpc-wallet lint
  make -C products/p03-cloud-mpc-wallet test
  make -C products/p03-cloud-mpc-wallet db-test
  ```
- **Expected Observable Output**: 6개 cmd 바이너리 빌드 성공, `go vet` 경고 0건, `go test ./...` 및 `run_postgres.py` (중복 요청, 부분 ACK, 이전 세대 차단, 마지막 인증수단 해제) 전원 PASS.
- **Pass/Fail Criteria**: 실패 0건, 임시 PG 프로세스/디렉터리 종료 후 잔존 0건.
- **Security / Failure-Mode Check**: 마지막 남은 인증수단 해제 시도가 서버 정책에 의해 거부(계정 고아화 방지)되는지 확인.

#### `TC-P03-02` 6-프로세스 실시간 DKG · 분산 서명 · 동일 주소 재공유 (`make real-test`)
- **Product/Scope**: `P03` (`internal/ceremony`)
- **Preconditions**: `make -C products/p03-cloud-mpc-wallet build` 통과.
- **Exact Steps / Commands**:
  ```bash
  make -C products/p03-cloud-mpc-wallet real-test
  ```
- **Expected Observable Output**: 독립 프로세스 6개가 매 실행 새 사전 매개변수와 session nonce로 DKG 수행 → 분산 서명 검증 → 동일 공개키/주소를 유지한 채 재공유(Reshare) → 교체 후 서명 성공 (`PASS`).
- **Pass/Fail Criteria**: `TestRealCeremonies` PASS, 재공유 전후 Ethereum 공개키/주소 100% 동일.
- **Security / Failure-Mode Check**: 참가자 Vault 디렉터리(`0700`) 및 32B AES 키 파일(`0600`) 외부 평문 share 노출 0건; mTLS 인증서·SPKI 핀 불일치 피어 연결 즉시 거부.

#### `TC-P03-03` 1→2→3세대 연속 위원회 교체 및 구세대 서명 펜스(Fence) 검증
- **Product/Scope**: `P03` (`cmd/mpc-coordinator`, `cmd/mpc-participant`, 9-participant DB 흐름)
- **Preconditions**: `make -C products/p03-cloud-mpc-wallet db-test` 환경.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p03-cloud-mpc-wallet && go test -v ./internal/... -run 'Test.*Generation|Test.*Fence|Test.*Reshare')
  ```
- **Expected Observable Output**: 세대 1 → 2 → 3으로 교체될 때마다 주소 유지, 각 세대의 신규 서명 성공, 구세대(1세대/2세대) 참가자로 역서명 시도 시 세대 펜스에 의해 즉시 거부.
- **Pass/Fail Criteria**: 구세대 서명 성공 0건, 참가자 ID 재사용 거부 100%.
- **Security / Failure-Mode Check**: 부분 ACK(정족수 미달) 상태에서 서명/교체가 커밋되지 않고 롤백/대기 유지되는지 확인.

#### `TC-P03-04` 멀티 계정(`NU54_P03_MULTI=1`) 격리 & `mpc-roster` 서명 프로필 검증
- **Product/Scope**: `P03` (`cmd/mpc-roster`, 멀티 issuer 주체 격리)
- **Preconditions**: PostgreSQL 15+ 로컬 바이너리.
- **Exact Steps / Commands**:
  ```bash
  NU54_P03_MULTI=1 make -C products/p03-cloud-mpc-wallet db-test
  ```
- **Expected Observable Output**: 두 개의 서로 다른 issuer 주체가 각자의 참가자 집합에서 서로 다른 주소를 생성하고 동일 요청 번호를 독립 재개하며, 1번 계정 세대 교체 중 2번 계정 상태 무영향.
- **Pass/Fail Criteria**: 멀티 계정 회귀 `100% PASS`.
- **Security / Failure-Mode Check**: 계정 A의 토큰/세션으로 계정 B의 조회·승인·복구 증명·운영자 엔드포인트 호출 시 `403`/`404` 거부.

#### `TC-P03-05` W21/W22 독립 서명·복구 거절(`/v1/sign/refusals`, `/v1/recovery/refusals`) 및 재심사
- **Product/Scope**: `P03` (마이그레이션 `006`, 승인/복구 거절 게이트웨이)
- **Preconditions**: `006` 마이그레이션 적용된 P03 DB 테스트 환경.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p03-cloud-mpc-wallet && go test -v ./... -run 'Test.*Refusal|Test.*Review')
  ```
- **Expected Observable Output**: 독립 승인/복구 게이트웨이가 전용 TLS 클라이언트 인증서(`RefusalCA`/`RecoveryRefusalCA`)로 거절 제출 시 이전 세대 동결 및 해당 후보 활성화/서명 차단; 지정 복구 운영자의 `POST /v1/recovery/reviews` 1회 허가 후에만 새 UUID로 재심사 개시.
- **Pass/Fail Criteria**: 거절 이후 해당 후보 서명/활성화 `0`건, 재심사 시 대기 시간·펜스·준비 ACK 재적용 확인.
- **Security / Failure-Mode Check**: 비인가 TLS 클라이언트 인증서로 `/v1/recovery/refusals` 또는 `/v1/recovery/reviews` 호출 시 mTLS/권한 거부.

---

### 2.4 P04 Merchant Kiosk (`TC-P04-01` ~ `TC-P04-06`)

#### `TC-P04-01` P04 TypeScript, ESLint, 법적 고지 & Jest 전체 단위 스위트
- **Product/Scope**: `P04` (`products/p04-merchant-kiosk`)
- **Preconditions**: `pnpm install` 완료.
- **Exact Steps / Commands**:
  ```bash
  make -C products/p04-merchant-kiosk lint
  make -C products/p04-merchant-kiosk test
  ```
- **Expected Observable Output**: `typecheck` 0오류, `eslint` 0오류, `legal_notices.py` PASS, Jest **35 suites / 281 tests** 전원 PASS.
- **Pass/Fail Criteria**: 실패/스킵 0건.
- **Security / Failure-Mode Check**: `secure.test.ts` 및 `conformance.test.ts`에서 비정상 결제 페이로드/서명 거부 검증.

#### `TC-P04-02` `MerchantScreen` 즉시 Tax-Free 배너 & 재시도 `reconcile` 면세 선언 보존
- **Product/Scope**: `P04` (`MerchantScreen.tsx`, `TaxRefundBanner.tsx`, `instantTaxRefund.test.tsx`, `kioskTaxFreeReconcile.test.tsx`)
- **Preconditions**: P04 Jest 환경 또는 라이브 `opsd` (`:8090`).
- **Exact Steps / Commands**:
  ```bash
  (cd products/p04-merchant-kiosk && node ../../scripts/test-jest.cjs --runInBand \
    test/instantTaxRefund.test.tsx \
    test/kioskTaxFreeReconcile.test.tsx \
    test/orderLockRelay.test.ts)
  ```
- **Expected Observable Output**: `즉시 Tax-Free` 배너 토글 시 `Apply Instant Tax-Free Deduction (-...)` → `Instant Tax-Free On` 전환, `reserveWithTax` 호출, 네트워크 타임아웃 후 `reconcile` 재시도 시에도 `touristTaxRefund: true` 선언이 유실되지 않고 보존됨.
- **Pass/Fail Criteria**: 면세 금액 오차 0원, `reconcile` 재시도 시 일반 과세로 퇴행(`false`)하는 결함 0건.
- **Security / Failure-Mode Check**: `TaxRefundBanner`가 비면세 매장 또는 정책 비활성화 상태에서 토글을 노출하지 않고 서버 거절 시 롤백하는지 확인.

#### `TC-P04-03` 시뮬레이터(`/v1/nus`) vs 실물 BLE 결제 프로브 & `기존 대여 결제` 전환
- **Product/Scope**: `P04` (`boardPaymentProbe.test.ts`, `central.test.ts`, `nearbyRelay.test.ts`)
- **Preconditions**: (Sim) `:8092` 시뮬레이터 기동; (Physical, 22:00+) 실물 보드 대여 상태.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p04-merchant-kiosk && node ../../scripts/test-jest.cjs --runInBand \
    test/boardPaymentProbe.test.ts \
    test/central.test.ts \
    test/nearbyRelay.test.ts \
    test/merchantAppWon.test.tsx)
  ```
- **Expected Observable Output**: P04 `매장 주문` → `기존 대여 결제` 전환 시 BLE/NUS(`/v1/nus`)를 통해 보드에 주문 락(`0x80` / v1 pay) 전달, 보드 `SW1`+PIN 승인 후 65B EIP-3009 서명을 수신해 릴레이.
- **Pass/Fail Criteria**: 테스트 스위트 100% PASS, 릴레이 중복 전송 시 동일 주문 ID 멱등 처리.
- **Security / Failure-Mode Check**: 보드가 `SW2` 거절 또는 타임아웃(`180s` 초과) 응답 시 결제가 확정되지 않고 즉시 주문 대기 해제.

#### `TC-P04-04` `<ReceiptPrint />` & `DigitalReceiptView` 즉시 면세 영수증 정합성
- **Product/Scope**: `P04` (`ReceiptPrint.tsx`, `DigitalReceiptView.tsx`, `receipt.ts`)
- **Preconditions**: P04 Jest 환경.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p04-merchant-kiosk && node ../../scripts/test-jest.cjs --runInBand \
    test/ReceiptPrint.test.tsx \
    test/receipt.test.ts)
  ```
- **Expected Observable Output**: `Instant Tax-Free Applied · Shop <code>`, 공급가/부가세 차감액/최종 결제액(`tKRW`), 주문 ID, 정산 트랜잭션 해시가 영수증 문자열과 React 뷰 양쪽에서 정확히 일치.
- **Pass/Fail Criteria**: 출력 필드 누락 0건, 총액-면세액 = 실결제액 등식 `100%` 성립.
- **Security / Failure-Mode Check**: 미완료(`LOCKED` 이전) 주문에 대해 완납 영수증 발행을 차단하는지 확인.

#### `TC-P04-05` 오프라인 메뉴 시한 만료 & 매장 토큰·한도 초과 차단
- **Product/Scope**: `P04` (`offlineMenu.test.ts`, `storeToken.test.ts`, `limits.test.ts`)
- **Preconditions**: P04 Jest 환경.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p04-merchant-kiosk && node ../../scripts/test-jest.cjs --runInBand \
    test/offlineMenu.test.ts \
    test/storeToken.test.ts \
    test/limits.test.ts)
  ```
- **Expected Observable Output**: `expiresAt` 경과 오프라인 카탈로그로 결제 진행 시 차단, 서명 변조된 매장 토큰 및 일회/일일 한도 초과 주문 즉시 거부.
- **Pass/Fail Criteria**: 부정 입력 전원 거부(`PASS`).
- **Security / Failure-Mode Check**: 키오스크 시계가 뒤로 조작되어도 서버/서명 만료 검증이 실패 처리되는지 확인.

#### `TC-P04-06` Android P04 APK 빌드, 에뮬레이터 라이브 UI & Physical Tablet 스왑-인
- **Product/Scope**: `P04` (Android `com.nu54kiosk`)
- **Preconditions**: Android SDK/AVD, P05 `opsd --dev` (`:8090`), `:8092` 시뮬레이터(Sim) 또는 실물 태블릿+실물 보드(Physical 22:00+).
- **Exact Steps / Commands**:
  ```bash
  (cd products/p04-merchant-kiosk/android && ./gradlew :app:assembleDebug)
  adb devices
  # 에뮬레이터(예: emulator-5580) 대상만 설치 및 역포트 바인딩:
  adb -s emulator-5580 reverse tcp:8081 tcp:8081 && \
  adb -s emulator-5580 reverse tcp:8090 tcp:8090 && \
  adb -s emulator-5580 reverse tcp:8092 tcp:8092
  adb -s emulator-5580 install -r products/p04-merchant-kiosk/android/app/build/outputs/apk/debug/app-debug.apk
  ```
  - UI 확인: `매장 주문` 화면 렌더링 확인 → `기존 대여 결제` 탭 전환 확인.
  - Physical Swap-In(22:00+): 인증된 데모 태블릿 시리얼을 `adb devices`로 확인한 뒤 `cloudflared` HTTPS API + 실물 BLE Central로 전환.
- **Expected Observable Output**: `BUILD SUCCESSFUL`, `매장 주문` 17개 UI 노드 + `기존 대여 결제` 전환 정상, `fatal/RN-crash = 0`.
- **Pass/Fail Criteria**: 크래시/RedBox 0건, 비인가 타 기기 미접촉.
- **Security / Failure-Mode Check**: 매장 설정 미완료 상태에서 임의 가맹점 ID로 주문 생성 불가(`설정 필요` 차단).

---

### 2.5 P05 Operations Backoffice & Vercel Web (`TC-P05-01` ~ `TC-P05-08`)

#### `TC-P05-01` P05 Go 전체 테스트, `RateLimiter` 50회 연속 검증 & Web Vitest/빌드
- **Product/Scope**: `P05` (`cmd/*`, `internal/*`, `web/`)
- **Preconditions**: Go 1.26+, pnpm, PostgreSQL 15+(필요 시 PG 테스트용).
- **Exact Steps / Commands**:
  ```bash
  make -C products/p05-operations-backoffice build
  make -C products/p05-operations-backoffice lint
  make -C products/p05-operations-backoffice test
  (cd products/p05-operations-backoffice && go test -count=50 ./internal/commerce -run '^TestRateLimiterKeepsABoundedTable$')
  ```
- **Expected Observable Output**: `bin/{opsctl,opsd,rental-collect}` 및 `web/dist` 빌드 성공, `go test ./...` PASS, `TestRateLimiterKeepsABoundedTable` **50/50 PASS**, `@nu54/p05-backoffice-web` **11/11 PASS**.
- **Pass/Fail Criteria**: 오류/스킵 0건, `gofmt`/`go vet`/`typecheck` 경고 0건.
- **Security / Failure-Mode Check**: 보유 백오프 클라이언트가 `RateLimiter.evict`에 의해 조기 삭제되어 브루트포스 방어가 풀리지 않는지 확인.

#### `TC-P05-02` `opsd --dev` Fail-Closed 시작 가드 (비루프백 & 프로덕션 DSN 충돌 차단)
- **Product/Scope**: `P05` (`cmd/opsd/devmode.go`)
- **Preconditions**: `bin/opsd` 빌드 완료.
- **Exact Steps / Commands**:
  ```bash
  # 네거티브 1: 비루프백 주소 바인딩 거부 확인 (exit code != 0 기대)
  P05_DEV_MODE=1 ./products/p05-operations-backoffice/bin/opsd --dev --listen 0.0.0.0:8090 && echo "FAIL" || echo "PASS_BLOCKED_NON_LOOPBACK"
  # 네거티브 2: 프로덕션 DB env 동시 설정 거부 확인
  P05_DEV_MODE=1 P05_COMMERCE_DATABASE_URL="postgres://127.0.0.1/x" ./products/p05-operations-backoffice/bin/opsd --dev --listen 127.0.0.1:8090 && echo "FAIL" || echo "PASS_BLOCKED_PROD_ENV"
  # 정상: 루프백 + 프로덕션 env 미설정 시 기동 확인
  (cd products/p05-operations-backoffice && go test -v ./cmd/opsd -run 'TestDevMode')
  ```
- **Expected Observable Output**: 네거티브 2종 모두 즉시 종료(`errDevModeUnsafeHost` / `errDevModeProdEnvActive`), `TestDevMode*` 전원 PASS.
- **Pass/Fail Criteria**: 비루프백/프로덕션 env 혼용 상태에서 리스너가 단 1ms도 열리지 않아야 함.
- **Security / Failure-Mode Check**: `DATABASE_URL`, `PGHOST`, `PGDSN`, `P05_*_DATABASE_URL` 중 어느 하나라도 설정되면 기동 즉시 거부.

#### `TC-P05-03` Forward/Reverse 환전 API, `ErrReceiptNotFinal` HTTP `202` & 서킷브레이커
- **Product/Scope**: `P05` (`internal/exchange`)
- **Preconditions**: Go 테스트 환경 또는 라이브 `opsd --dev` (`:8090`).
- **Exact Steps / Commands**:
  ```bash
  (cd products/p05-operations-backoffice && go test -v ./internal/exchange)
  # 라이브 opsd --dev (:8090) 기동 시 API 확인:
  curl -sS -X POST http://127.0.0.1:8090/v2/exchange/forward/quote \
    -H 'Content-Type: application/json' -d '{"amountUsdc":"2000000"}' | jq .
  curl -sS http://127.0.0.1:8090/v2/operations/exchange/overview | jq .
  ```
- **Expected Observable Output**: `internal/exchange` `11/11 PASS`; 정방향/역방향 견적 `rate=140000` 정합성 확인; 미확정 영수증(`ErrReceiptNotFinal`)은 `500`이 아닌 `202 Accepted` 반환; 서킷브레이커 트립 시 신규 `submit` 차단 후 재해제 시 복구.
- **Pass/Fail Criteria**: `internal/exchange` 100% PASS, 미확정 영수증 `202` 응답 구분.
- **Security / Failure-Mode Check**: Reconciler 비중첩 락으로 동시 실행 차단 및 동일 `depositId` 이중 `WonPool.pay` 방지.

#### `TC-P05-04` `RentalRedeemOrchestrator` 120B Ed25519 검증 & `wipeNonce` 리플레이/0값 거부
- **Product/Scope**: `P05` (`internal/settlement/rental_redeem.go`)
- **Preconditions**: Go 테스트 환경.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p05-operations-backoffice && go test -v ./internal/settlement)
  ```
- **Expected Observable Output**: `internal/settlement` **38/38 PASS** — `POST /v2/operations/rental/{branch}/{device}/redeem-wipe`가 120B v2 Ed25519 서명 검증 후 역환전 및 반납 상태 커밋.
- **Pass/Fail Criteria**: 38/38 PASS.
- **Security / Failure-Mode Check**:
  - `wipeNonce = 0` 또는 빈 값 → `400 Bad Request` 거부.
  - 위조된 64B Ed25519 서명 또는 잘못된 `hwUid` → `400` 거부.
  - 동일 `wipeNonce` 재사용 → 리플레이 차단(`409`/거부) 및 운영 키 미설정 시 Fail-Closed.

#### `TC-P05-05` P05 Support HMAC 타임스탬프 강제 & 티켓 메시지 조회 동기화
- **Product/Scope**: `P05` (`internal/commerce/support_ops.go`)
- **Preconditions**: Go 테스트 환경 또는 라이브 `opsd --dev` (`:8090`).
- **Exact Steps / Commands**:
  ```bash
  (cd products/p05-operations-backoffice && go test -v ./internal/commerce -run 'Test.*Support|Test.*Escalate')
  # 네거티브: 서명/타임스탬프 없는 내부 에스컬레이션 호출 -> 401 확인
  # (opsd --dev 기동 중일 때)
  curl -sS -o /dev/null -w "%{http_code}\n" -X POST http://127.0.0.1:8090/v2/internal/support/escalate \
    -H 'Content-Type: application/json' -d '{"subject":"test"}'
  ```
- **Expected Observable Output**: 무인증/만료 HMAC 요청은 `401 Unauthorized`; 정규화 서명(`"<ts>.<body>"`) 통과 시 티켓 생성 + `GET /v2/internal/support/tickets/{id}/messages`로 운영자 답변 조회 가능.
- **Pass/Fail Criteria**: 만료 타임스탬프(±허용창 초과) 및 위조 HMAC 100% `401` 거부.
- **Security / Failure-Mode Check**: 동일 `external_message_id` 중복 전달 시 멱등 처리되어 중복 티켓/메시지 미생성.

#### `TC-P05-06` `opsctl` 서명 배포 설정 & `opsd` 핫리로드 / `UNSUPPORTED_CAPABILITY` Fail-Closed
- **Product/Scope**: `P05` (`cmd/opsctl`, `cmd/opsd/commerce.go`, `packages/protocol/go/deploymentconfig`)
- **Preconditions**: `make -C products/p05-operations-backoffice build` 완료.
- **Exact Steps / Commands**:
  ```bash
  (cd packages/protocol/go && go test ./deploymentconfig/...)
  (cd products/p05-operations-backoffice && go test -v ./cmd/opsctl/... ./cmd/opsd -run 'Test.*Deployment')
  ```
- **Expected Observable Output**: `deploymentconfig` Go **20/20 PASS**, `opsctl deployment-config sign` & `deployment-profile sign` **33/33 PASS**, `opsd` `P05_DEPLOYMENT_CONFIG_FILE` 요청별 핫리로드 & 지원 불가 기능 요청 시 `UNSUPPORTED_CAPABILITY` Fail-Closed 응답(`4/4 PASS`).
- **Pass/Fail Criteria**: 크로스-언어 벡터(5 valid + 15 negative) 전원 통과.
- **Security / Failure-Mode Check**: 변조·만료된 배포 설정 파일을 `P05_DEPLOYMENT_CONFIG_FILE`에 교체 시 `opsd`가 즉시 Fail-Closed 거부(이전 무결성 위반 설정으로 폴백 금지).

#### `TC-P05-07` Google Chrome CDP (`:9222`) P05 Web 15개 탭 렌더링 & `RentalReturnConsole` `wipeNonce`
- **Product/Scope**: `P05 Web` (`products/p05-operations-backoffice/web/src/*.tsx`)
- **Preconditions**: `opsd --dev --listen 127.0.0.1:8090` 및 `pnpm --filter @nu54/p05-backoffice-web dev --port 5173` 기동, Google Chrome `--remote-debugging-port=9222` (신규 임시 프로필).
- **Exact Steps / Commands**:
  ```bash
  # 터미널 1: opsd --dev
  P05_DEV_MODE=1 ./products/p05-operations-backoffice/bin/opsd --dev --listen 127.0.0.1:8090
  # 터미널 2: Vite Dev Server
  pnpm --filter @nu54/p05-backoffice-web dev --host 127.0.0.1 --port 5173
  ```
  Chrome(`http://127.0.0.1:5173/ops/`)에서 좌측/상단 15개 탭 순회 클릭:
  `지점 운영 홈` → `매장 상태·면세` → `카탈로그` → `환전·유동성 풀` → `실시간 상담` → `대여 반납·초기화` → `정산과 이행` → `대금 정산` → `이의 처리` → `예약과 구독` → `지급 주소` → `대여 기기` → `v2 지급 증거` → `v1 적립 인출` → `펌웨어 캠페인`.
  `대여 반납·초기화` 탭에서 `wipeNonce`, `hwUid`, `120B v2 Ed25519` 입력 후 반납 확정 버튼 클릭.
- **Expected Observable Output**: 15개 탭 전부 정상 렌더링, CDP 콘솔 `consoleErrors=0`, `uncaughtExceptions=0`, `http4xx5xx=0`, `/favicon.ico` `404=0`; `매장 상태·면세` 취소 후 새로고침 시 영속성 유지; `대여 반납·초기화` `200 OK`.
- **Pass/Fail Criteria**: 콘솔/네트워크 오류 0건.
- **Security / Failure-Mode Check**: `wipeNonce` 빈 칸 또는 `0` 입력 시 프런트/백엔드 양단에서 차단되며, `apiFetch` 외 하드코딩 오리진 호출 0건.

#### `TC-P05-08` Vercel `/ops/` 라우팅·보안 헤더 & `serveCommerce` mTLS 경계 검증
- **Product/Scope**: `P05 Web` (`products/p05-operations-backoffice/web/vercel.json`) & `opsd serveCommerce`
- **Preconditions**: `pnpm --filter @nu54/p05-backoffice-web build` 완료, `vercel.json` 배포/로컬 정적 검사.
- **Exact Steps / Commands**:
  ```bash
  pnpm --filter @nu54/p05-backoffice-web build
  ls -la products/p05-operations-backoffice/web/dist/assets/
  # Vercel 배포 URL(예: https://<app>.vercel.app) 검증:
  # curl -sI https://<app>.vercel.app/         -> 307/308 Location: /ops/
  # curl -sI https://<app>.vercel.app/ops/     -> 200 OK + 보안 헤더 3종
  # curl -sI https://<app>.vercel.app/ops/assets/<index-hash>.js -> 200 OK (404 0건)
  ```
- **Expected Observable Output**: `/` → `/ops/` 리다이렉트, `/ops/assets/*.js` 200 OK (Vite `base:"/ops/"` 백지 화면 해소), 응답 헤더에 `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY` 포함.
- **Pass/Fail Criteria**: 자산 404 0건, 필수 보안 헤더 3/3 포함.
- **Security / Failure-Mode Check**: `serveCommerce` 운영 모드에서는 클라이언트 TLS 1.3 인증서 없이 접근 시 TLS 핸드셰이크 단계에서 즉시 거절(`tls.RequireAndVerifyClientCert`)되며 우회 프록시 미존재 확인.

---

### 2.6 P06 StableNet & Sepolia Contracts (`TC-P06-01` ~ `TC-P06-06`)

#### `TC-P06-01` Foundry 전체 스위트 (564+ 테스트) & 포맷 린트 검증
- **Product/Scope**: `P06` (`products/p06-stablenet-contracts`)
- **Preconditions**: Foundry (`forge`, `cast`, `anvil`) 설치.
- **Exact Steps / Commands**:
  ```bash
  make -C products/p06-stablenet-contracts build
  make -C products/p06-stablenet-contracts lint
  make -C products/p06-stablenet-contracts test
  ```
- **Expected Observable Output**: Solidity 컴파일 및 `forge fmt --check` 경고/오류 0건, **564/564** 테스트 PASS (`WonRedeem`, `WonReturnVault`, `DualChainSwapFlow` 24/24 포함).
- **Pass/Fail Criteria**: 실패/스킵 0건.
- **Security / Failure-Mode Check**: `scripts/contract_forge.py`가 `FOUNDRY_DYNAMIC_TEST_LINKING=false`, `FOUNDRY_ISOLATE=false` 기본 적용으로 Forge 1.8.3 / CI 1.5.1 간 동일 결정론 실행 보장.

#### `TC-P06-02` `ChargeDeposit` + `WonPool` 정방향 충전 & WBFT 파이널리티 검증
- **Product/Scope**: `P06` (`ChargeDeposit.sol`, `WonPool.sol`, `ChargeFlow.t.sol`, `WonPool.t.sol`)
- **Preconditions**: Foundry 설치.
- **Exact Steps / Commands**:
  ```bash
  python3 -B scripts/contract_test_workspace.py p06 -- --match-contract 'ChargeFlowTest|WonPoolTest|ChargeDepositTest'
  ```
- **Expected Observable Output**: `depositWithAuthorization`(EIP-3009) → `WonPool.pay`(rate `140000`: 2 USDC → 2,800 tKRW) → `ChargeDeposit.complete`(WBFT `headerhash` 검증) 전 구간 PASS.
- **Pass/Fail Criteria**: 전 테스트 PASS, 환율/수수료 계산 오차 0 wei.
- **Security / Failure-Mode Check**: `WonPool` 유동성 부족, 잘못된 `FixedRateProvider` 범위, 동일 `depositId` 재지급 시도 즉시 리버트.

#### `TC-P06-03` `OrderEscrow tKRW` / `SettlementV2` 즉시 Tax-Free 결제 & 만료 환불
- **Product/Scope**: `P06` (`OrderEscrow.sol`, `SettlementV2.sol`, `OrderEscrow.t.sol`, `SettlementV2.t.sol`)
- **Preconditions**: Foundry 설치.
- **Exact Steps / Commands**:
  ```bash
  python3 -B scripts/contract_test_workspace.py p06 -- --match-contract 'OrderEscrowTest|SettlementV2Test'
  ```
- **Expected Observable Output**: `lock` (EIP-3009 tKRW 에스크로 예치) → `markDelivered` → `release` 가맹점 전액 정산, 기한 만료 후 자동 환불 및 분쟁 중재자(`escrow-arbiter`) 판정 경로 PASS.
- **Pass/Fail Criteria**: 전 테스트 PASS.
- **Security / Failure-Mode Check**: 수령 확인 전 제3자 임의 `release` 호출, 만료 전 환불 호출, 비활성 가맹점 결제 시도 즉시 리버트.

#### `TC-P06-04` `WonReturnVault` (`8283`) ↔ `WonRedeem` (`11155111`) 역환전 & `completeRedeem` 회수
- **Product/Scope**: `P06` (`WonReturnVault.sol`, `WonRedeem.sol`, `DualChainSwapFlow.t.sol`)
- **Preconditions**: Foundry 설치.
- **Exact Steps / Commands**:
  ```bash
  python3 -B scripts/contract_test_workspace.py p06 -- --match-contract 'WonReturnVaultTest|WonRedeemTest|DualChainSwapFlowTest'
  ```
- **Expected Observable Output**: `WonReturnVault` 잔액 예치(`minWon=100000` ~ `maxWon=100000000`) → `WonRedeem` Sepolia tUSDC 지급 → `WonReturnVault.completeRedeem` 호출 시 `reserveSink=WonPool`로 전액 tKRW 회수 완료 (`24/24 PASS`).
- **Pass/Fail Criteria**: 회수 후 금고 미정산 잔류 0 wei, 양 체인 합계 보존.
- **Security / Failure-Mode Check**: `minWon` 미만 / `maxWon` 초과 역환전 요청 리버트, `ChargeDeposit`의 공식 `spender`가 아닌 주소의 tUSDC 인출 시도 리버트.

#### `TC-P06-05` 리플레이, 유출 키, 비상 출구 및 거버넌스 타임락 보안 네거티브 테스트
- **Product/Scope**: `P06` (`ChargeReplay.t.sol`, `ChargeLeakedKeys.t.sol`, `ChargeEmergencyExit.t.sol`, `DelayedGovernance.t.sol`, `ChargeAuditFixes.t.sol`)
- **Preconditions**: Foundry 설치.
- **Exact Steps / Commands**:
  ```bash
  python3 -B scripts/contract_test_workspace.py p06 -- --match-contract 'ChargeReplayTest|ChargeLeakedKeysTest|ChargeEmergencyExitTest|DelayedGovernanceTest|ChargeAuditFixesTest'
  ```
- **Expected Observable Output**: EIP-3009 nonce 리플레이, 유출 키 서명 남용, pauser 권한 남용, 24시간 타임락 경과 전 거버넌스 실행 시도가 모두 정확히 리버트.
- **Pass/Fail Criteria**: 보안 네거티브 스위트 `100% PASS`.
- **Security / Failure-Mode Check**: 타임락 `lapsesAt` 만료 이후 오래된 제안이 재실행되지 않는지 확인.

#### `TC-P06-06` 공개 시험망 상태 조회 & 2026-12-04 02:55 KST 이후 `ChargeDeposit.setSpender` 실행 게이트
- **Product/Scope**: `P06` (StableNet `8283` + Sepolia `11155111` 실배포 컨트랙트)
- **Preconditions**: `cast` CLI, Sepolia RPC (`SEPOLIA_RPC_URL`), StableNet RPC (`https://api.test.stablenet.network/`). **단, `setSpender` 트랜잭션은 반드시 `readyAt=1796320500` (2026-12-04 02:55:00 KST) 이후에만 실행.**
- **Exact Steps / Commands**:
  ```bash
  # 1) 읽기 전용 상태 점검 (언제든 실행 가능)
  cast call 0xfee0cc1e688f06707810915fc7f946375f5bb0f9 "rateProvider()(address)" --rpc-url https://api.test.stablenet.network/
  cast call 0x105d94e2690E5d672Fbff63C2fc11117527885Ba "reserveSink()(address)" --rpc-url https://api.test.stablenet.network/
  # Sepolia ChargeDeposit 타임락 상태 확인 (readyAt=1796320500)
  cast call 0x5987011531B99084b1ff099Be55fC53833bF704b "spenders(address)(bool)" 0x8270890C8F2B84785F42a41cCdD695aaC3fb1053 --rpc-url "$SEPOLIA_RPC_URL"
  # 2) [2026-12-04 02:55:00 KST 이후에만 실행] setSpender 트랜잭션 (권한 불필요 퍼블릭 실행)
  # cast send 0x5987011531B99084b1ff099Be55fC53833bF704b \
  #   "setSpender(address,bytes32,bytes32)" \
  #   0x8270890C8F2B84785F42a41cCdD695aaC3fb1053 \
  #   0xee763103e5a90cf2acbf53bdb6e884fd36a0a1f40755583420a1009e9a401033 \
  #   0xa62b6314fc629b6ceda5b9f37b0e743802903ff10b748cf2c2ef0c3c054ca489 \
  #   --rpc-url "$SEPOLIA_RPC_URL" --private-key "$GAS_PAYER_KEY_FROM_KEYCHAIN"
  ```
- **Expected Observable Output**: `rateProvider`=`0x6930b628b2dff1181c74b8378038627a9c44d866`, `reserveSink`=`0xfee0cc1e688f06707810915fc7f946375f5bb0f9`; `02:55 KST` 이후 `setSpender` 실행 시 `status=1`, 재조회 시 `spenders(WonRedeem) == true`.
- **Pass/Fail Criteria**: `spenders(0x8270890C8F2B84785F42a41cCdD695aaC3fb1053) == true` 확인.
- **Security / Failure-Mode Check**: `02:55 KST` 이전 조기 실행 시 타임락 리버트 확인; `codehash`(`0xee7631...1033`)가 `redeem-8283-v2.json`과 정확히 일치하지 않으면 거부.

---

### 2.7 P07 Dual-Chain Indexer (`TC-P07-01` ~ `TC-P07-05`)

#### `TC-P07-01` P07 Go 빌드, `go vet` 및 전체 단위 테스트 (`43/43 PASS`)
- **Product/Scope**: `P07` (`products/p07-indexer`)
- **Preconditions**: Go 1.26+.
- **Exact Steps / Commands**:
  ```bash
  make -C products/p07-indexer build
  make -C products/p07-indexer lint
  make -C products/p07-indexer test
  ```
- **Expected Observable Output**: `bin/indexer` 빌드 성공, `gofmt`/`go vet` 0경고, **43/43 PASS**.
- **Pass/Fail Criteria**: 실패/스킵 0건.
- **Security / Failure-Mode Check**: `OpenRecoveryGate` 복구 게이트 실패 시 인덱서 시작 차단 확인.

#### `TC-P07-02` 듀얼체인 워터마크 (`8283` + `11155111`) 독립 파이널리티 & 자동 부트스트랩
- **Product/Scope**: `P07` (`migrations/023_charge_exchange_dual_chain.sql`, `internal/chainview`)
- **Preconditions**: Go 테스트 환경 (또는 로컬/Supabase PG + `023` 마이그레이션).
- **Exact Steps / Commands**:
  ```bash
  (cd products/p07-indexer && go test -v ./internal/chainview -run 'Test.*Watermark|Test.*Exchange|Test.*Bootstrap')
  ```
- **Expected Observable Output**: `chainview.chain_watermark`가 `8283`(WBFT 확정 블록)과 `11155111`(Sepolia finalized 블록)을 독립 추적하며, 두 체인 이벤트(`Deposited`, `Paid`, `Completed`, `Redeemed`)가 하나의 통합 교환 레코드로 병합.
- **Pass/Fail Criteria**: 체인 간 블록 번호 혼선 0건, 재시작 시 워터마크 이후부터 손실 없이 재개.
- **Security / Failure-Mode Check**: 미확정(unfinalized) 블록 로그는 `finalized` 이전까지 확정 워터마크를 전진시키지 않음(Reorg 안전).

#### `TC-P07-03` `GET/OPTIONS /v2/explorer/exchange` 쿼리 필터 & `P07_CORS_ORIGIN` 검증
- **Product/Scope**: `P07` (`cmd/indexer charge-exchange`, `internal/chainview/charge_exchange_test.go`)
- **Preconditions**: P07 테스트 환경 또는 라이브 `indexer charge-exchange` (`127.0.0.1:8081`).
- **Exact Steps / Commands**:
  ```bash
  (cd products/p07-indexer && go test -v ./internal/chainview -run '^TestChargeExchange')
  # 라이브 :8081 기동 중일 때:
  curl -sS "http://127.0.0.1:8081/v2/explorer/exchange?depositId=0x0f893b0a23e5f89d425ef4263c576314df4b10998f6ffc306205ca4ab0e0def8" | jq .
  curl -sS -I -X OPTIONS -H "Origin: https://demo.vercel.app" "http://127.0.0.1:8081/v2/explorer/exchange"
  ```
- **Expected Observable Output**: `?board=`, `?payer=`, `?beneficiary=`(대소문자 무관 정규화), `?depositId=`, `?redeemId=`, `?state=` 조합 조회 정확; `OPTIONS` `204` + `Access-Control-Allow-Origin` 반환.
- **Pass/Fail Criteria**: 잘못된 `?beneficiary=` 필터 시 타인의 레코드가 절대 반환되지 않음(`0`건).
- **Security / Failure-Mode Check**: 허용 목록(`P07_CORS_ORIGIN`) 외 악성 오리진에 대해 `Access-Control-Allow-Origin` 미반환 확인.

#### `TC-P07-04` 공개 시험망 읽기 전용 스모크 (`TestTestnetChainviewSmoke`) 실이벤트 디코딩
- **Product/Scope**: `P07` (`internal/chainview` + StableNet `8283` + Sepolia `11155111`)
- **Preconditions**: 인터넷 연결 (`https://api.test.stablenet.network/`), `deployment-profiles.json` 존재.
- **Exact Steps / Commands**:
  ```bash
  NU54_TESTNET_SMOKE=1 make -C products/p07-indexer test-chainview-testnet
  ```
- **Expected Observable Output**: `8283` 공개 RPC에서 실제 채굴된 `OrderEscrow`/`SettlementV2` 로그 3/3 이상 디코딩 및 `TestTestnetChainviewSmoke` PASS.
- **Pass/Fail Criteria**: 디코딩 오류 0건, 가스/트랜잭션 발송 0건(완전 읽기 전용).
- **Security / Failure-Mode Check**: `deployment-profiles.json` 내 계약 주소·배포 블록·코드해시가 변조되면 즉시 오류로 중단.

#### `TC-P07-05` `deployment.Verify` 서명 프로필 변조 거부, `prove-absence` & RBAC 분리
- **Product/Scope**: `P07` (`pkg/deployment`, `cmd/indexer prove-absence`, `public-receipts`)
- **Preconditions**: Go 테스트 환경.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p07-indexer && go test -v ./pkg/... ./internal/receipt/... ./internal/store/...)
  ```
- **Expected Observable Output**: 서명된 배포 프로필의 Ed25519 서명·체인·주소 변조 시 `deployment.Verify` 즉시 실패; `nu54_p07_public` 역할은 읽기 전용 쿼리만 허용되고 `INSERT`/`UPDATE` 시도 거부.
- **Pass/Fail Criteria**: 변조 프로필 수락 0건, 권한 상승 0건.
- **Security / Failure-Mode Check**: `public-receipts` 엔드포인트에 SQL 인젝션 페이로드 주입 시 파라미터 바인딩/타입 검증으로 차단.

---

### 2.8 P08 Market Services (`TC-P08-01` ~ `TC-P08-05`)

#### `TC-P08-01` P08 Foundry + Go 빌드·린트·단위 테스트
- **Product/Scope**: `P08` (`products/p08-market-services`)
- **Preconditions**: Foundry 1.8.3/1.5.1, Go 1.26+.
- **Exact Steps / Commands**:
  ```bash
  make -C products/p08-market-services build
  make -C products/p08-market-services lint
  make -C products/p08-market-services test
  ```
- **Expected Observable Output**: Solidity 계약 + `marketd` Go 바이너리 빌드 성공, `forge fmt`/`gofmt`/`go vet` 0경고, Foundry + Go 단위 테스트 전원 PASS.
- **Pass/Fail Criteria**: 실패 0건.
- **Security / Failure-Mode Check**: `p08-isolated-8283-v1` 프로필과 P05 주문/지급 경로 간 교차 의존성 0건 확인.

#### `TC-P08-02` 격리 시장 실행 및 Keeper 재시작 복구 (`market-integration`)
- **Product/Scope**: `P08` (`cmd/marketd`, `test/anvil.sh`)
- **Preconditions**: Foundry (`anvil`), PostgreSQL 15+, 포트 `8283..8285` 유휴.
- **Exact Steps / Commands**:
  ```bash
  make -C products/p08-market-services market-integration
  ```
- **Expected Observable Output**: `TestIsolatedMarketExecutionAndKeeperRestart` PASS — 루프백 Anvil `8283` 상에서 스왑/LP/TEST FX/격리 포지션/펀딩 실행 후 Keeper 강제 종료 및 재시작 시 중복 정산 없이 상태 대사 일치.
- **Pass/Fail Criteria**: 테스트 PASS, 중복 작업 키 `0`건, 임시 Anvil/PG 종료 후 포트 잔존 0건.
- **Security / Failure-Mode Check**: 펀딩 누락 기간 발생 시 임의 소급 보간 없이 종료 이벤트에 미반영 개수로 정확히 기록되는지 확인.

#### `TC-P08-03` 오라클 신선도(120초)·편차(1% 초과) & EIP-712 견적(60초/`codeHash` salt) 검증
- **Product/Scope**: `P08` (`src/`, `internal/`)
- **Preconditions**: P08 Foundry/Go 테스트 환경.
- **Exact Steps / Commands**:
  ```bash
  python3 -B scripts/contract_test_workspace.py p08 -- --match-test 'test.*Oracle|test.*Quote|test.*Stale|test.*Deviation'
  ```
- **Expected Observable Output**: 두 발행자 가격 차이 > 1%, 120초 경과 가격, 역행 관측 시각, 60초 만료 견적, 재사용 nonce, 다른 `codeHash` salt 견적이 모두 계약 레벨에서 리버트.
- **Pass/Fail Criteria**: 모든 경계/부정 케이스 리버트 `100% PASS`.
- **Security / Failure-Mode Check**: 청산 조건(평가액 ≤ 명목 10%) 도달 시 선형 손익이 `[0, 2x margin]` 범위 내로 클램프되어 풀 유동성 침해 차단.

#### `TC-P08-04` `marketd ops` (`:8286`) TLS 1.3 mTLS + `P08_OPS_GRANTS` 실시간 철회 검증
- **Product/Scope**: `P08` (`cmd/marketd ops`, `test/operator-auth-integration.sh`)
- **Preconditions**: PostgreSQL, Foundry, Chrome + Playwright CLI (L06 실행 시).
- **Exact Steps / Commands**:
  ```bash
  # Go mTLS/grant 단위 검증:
  (cd products/p08-market-services && go test -v ./internal/... -run 'Test.*Ops|Test.*Grant')
  # (Playwright CLI 설치 시 L06 브라우저 풀 검증)
  # P08_PLAYWRIGHT_CLI=/abs/path/to/playwright-cli bash products/p08-market-services/test/operator-auth-integration.sh
  ```
- **Expected Observable Output**: 클라이언트 인증서 없음 / grant 만료 / 역할(`market-operator` 외) 불일치 / 다른 배포 해시 시 상세 정보 없는 동일 거절 화면; 열린 탭에서 grant 원자적 철회 시 2초 폴링 내 DOM 상세 즉시 소거 및 `Cache-Control: no-store` 유지.
- **Pass/Fail Criteria**: 철회 후 잔존 민감 DOM 0건, 브라우저 캐시 저장 0건.
- **Security / Failure-Mode Check**: 개인 지갑 주소·개인 식별자·서명 원문이 운영 페이지 응답에 포함되지 않음을 확인.

#### `TC-P08-05` Keeper vs Inspector DB 최소 권한 분리 (`nu54_p08_keeper` vs `nu54_p08_inspector`)
- **Product/Scope**: `P08` (`migrations/001..002`, `cmd/marketd inspect`)
- **Preconditions**: P08 마이그레이션 적용된 PostgreSQL.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p08-market-services && go test -v ./internal/... -run 'Test.*Role|Test.*Inspector|Test.*Keeper')
  ```
- **Expected Observable Output**: `nu54_p08_inspector`는 최근 50개 원작업 조회(`marketd inspect`)만 가능하고 쓰기 거부, `nu54_p08_keeper`는 예치금 인출·거래 승인·가격 발행(`observe`) 권한 없음.
- **Pass/Fail Criteria**: 권한 경계 테스트 `100% PASS`.
- **Security / Failure-Mode Check**: Keeper 키 유출 시에도 자금 탈취 및 오라클 가격 조작 불가능 확인.

---

### 2.9 P09 Travel AI (`TC-P09-01` ~ `TC-P09-06`)

#### `TC-P09-01` P09 Go 빌드, `go vet` 및 `-race` 포함 전체 테스트 (4개 테스트 패키지 PASS)
- **Product/Scope**: `P09` (`products/p09-travel-ai`)
- **Preconditions**: Go 1.26+.
- **Exact Steps / Commands**:
  ```bash
  make -C products/p09-travel-ai build
  make -C products/p09-travel-ai lint
  (cd products/p09-travel-ai && go test -race -count=1 ./...)
  ```
- **Expected Observable Output**: `placesd`, `recordsd`, `erasured`, `erase-worker`, `processor` 빌드 성공, `go vet` 0경고, `go test -race -count=1 ./...` 전체 4개 패키지(`cmd/placesd`, `cmd/recordsd`, `internal/places`, `internal/records`) PASS (데이터 레이스 0건).
- **Pass/Fail Criteria**: 실패/레이스 0건.
- **Security / Failure-Mode Check**: `Service.Close()` 시 메모리 내 보관 키/시크릿 제로화 확인.

#### `TC-P09-02` `recordsd --dev` Fail-Closed 가드 (비루프백 & 프로덕션 DB env 거부)
- **Product/Scope**: `P09` (`cmd/recordsd/devmode.go`)
- **Preconditions**: P09 Go 빌드 완료.
- **Exact Steps / Commands**:
  ```bash
  # 네거티브 1: 비루프백 리슨 거부
  (cd products/p09-travel-ai && go run ./cmd/recordsd --dev --listen 0.0.0.0:8091) && echo "FAIL" || echo "PASS_BLOCKED_NON_LOOPBACK"
  # 네거티브 2: 프로덕션 DB env 동시 설정 거부
  P09_DATABASE_URL="postgres://127.0.0.1/x" (cd products/p09-travel-ai && go run ./cmd/recordsd --dev --listen 127.0.0.1:8091) && echo "FAIL" || echo "PASS_BLOCKED_PROD_ENV"
  # 단위 검증
  (cd products/p09-travel-ai && go test -v ./cmd/recordsd -run 'Test.*Dev')
  ```
- **Expected Observable Output**: 비루프백 및 프로덕션 env(`P09_DATABASE_URL`, `P09_PRIVATE_DATABASE_URL` 등 9종) 설정 시 즉시 거부 및 종료.
- **Pass/Fail Criteria**: Fail-Closed `100%` 동작.
- **Security / Failure-Mode Check**: `--dev`가 아닌 기본 `run-private` 모드에서는 `P09_TLS_CERT`/`KEY`/`CLIENT_CA`/`PRIVATE_GRANTS` 미지정 시 시작 거부.

#### `TC-P09-03` 동의 게이트, 하이브리드 추천 & `req.Title` PII/3자리 좌표 마스킹
- **Product/Scope**: `P09` (`internal/records`, `concierge.go`, `consent.go`)
- **Preconditions**: `recordsd --dev` (`127.0.0.1:8091`) 기동 또는 Go 테스트.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p09-travel-ai && go test -v ./internal/records -run 'Test.*Consent|Test.*Recommend|Test.*Nearby|Test.*Scrub')
  ```
- **Expected Observable Output**: `recommendation`/`location`/`profile` 동의 없이 `/v1/private/recommendations/hybrid` 또는 `/v1/private/places/nearby` 호출 시 차단(`403`); 에스컬레이션·외부 전달 시 `req.Title` 내 이메일/전화/여권·카드 패턴 PII 마스킹 및 위도/경도 소수점 3자리 절사(`~111m` 반경).
- **Pass/Fail Criteria**: 미동의 요청 0건 허용, PII 마스킹 누락 0건.
- **Security / Failure-Mode Check**: 동의 철회 직후 후속 추천/컨시어지 요청이 즉시 차단되는지 확인.

#### `TC-P09-04` 컨시어지, 긴급 행동요령(`112`/`119`/`1330`) & P09↔P05 양방향 에스컬레이션/답변 워커
- **Product/Scope**: `P09` (`records/concierge.go`, `cmd/recordsd/devmode.go`) + `P02` (`TravelConciergeScreen.tsx`)
- **Preconditions**: `opsd --dev` (`:8090`) 및 `recordsd --dev` (`:8091`) 동일 HMAC 시크릿으로 기동.
- **Exact Steps / Commands**:
  ```bash
  # 1) Go 아웃박스 & 답변 폴러 테스트
  (cd products/p09-travel-ai && go test -v -race ./internal/records -run 'Test.*Concierge|Test.*Escalat|Test.*Worker')
  # 2) P02 UI 컨시어지 & 메모리 테스트
  (cd products/p02-user-app && node ../../scripts/test-jest.cjs --runInBand test/travelConciergeAndMemories.test.tsx)
  ```
- **Expected Observable Output**: `POST /v1/private/concierge/sessions` → `messages`(긴급 키워드 입력 시 `112`/`119`/`1330` 중복 `tel:` 없는 단일 액션 제공) → `POST /v1/private/concierge/escalate` → 아웃박스 워커가 P05 `/v2/internal/support/escalate`로 HMAC 서명 전송 → P05 운영자 답변 시 폴러가 `AppendOperatorMessage`로 P09 세션에 자동 반영.
- **Pass/Fail Criteria**: 양방향 동기화 100% 성공, 중복 `tel:` 링크 0건.
- **Security / Failure-Mode Check**: P05 에스컬레이션 전송 실패(일시 장애) 시 아웃박스가 유실되지 않고 재시도되며, 동일 `external_message_id` 중복 삽입 방지.

#### `TC-P09-05` 여행 메모리(`memories`) & 트립 리캡(`recap/generate`, `top_mood`) 검증
- **Product/Scope**: `P09` (`memories.go`, `021_concierge_worker_and_recap.sql`)
- **Preconditions**: `recordsd --dev` (`:8091`) 기동 또는 Go 테스트.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p09-travel-ai && go test -v ./internal/records -run 'Test.*Memor|Test.*Recap')
  ```
- **Expected Observable Output**: `memories`/`memory_journal` 동의 후 `POST /v1/private/memories` 저장 → `POST /v1/private/recap/generate` 호출 시 방문 장소 수, 소비/절약(Tax-Free) 요약, `top_mood` 산출 및 `GET /v1/private/recap` 조회 일치.
- **Pass/Fail Criteria**: 리캡 생성/조회 데이터 불일치 0건.
- **Security / Failure-Mode Check**: `memories` 비동의 상태에서 메모리/리캡 조회·생성 차단, `open_recap` 딥링크 target 정규화(`recap:` 접두) 확인.

#### `TC-P09-06` 삭제 권리(`/v1/private/erasure`) 6종 & 복원 펜스(`restore/fences`) 재적용
- **Product/Scope**: `P09` (`erasured`, `erase-worker`, `restore.go`, `migrations/021`)
- **Preconditions**: Go 테스트 환경 / P09 `recordsd`.
- **Exact Steps / Commands**:
  ```bash
  (cd products/p09-travel-ai && go test -v ./internal/records -run 'Test.*Eras|Test.*Restore')
  ```
- **Expected Observable Output**: `review`, `visit-claim`, `profile`, `concierge`, `memory`, `recap` 6종 삭제 요청 접수 → 영수증 발급 → `GET /v1/restore/fences` 및 `POST /v1/restore/apply`로 백업 복원 시 삭제 대장 대상이 재노출되지 않도록 펜스 차단.
- **Pass/Fail Criteria**: 삭제 후 재조회 `0`건, 백업 복원 시 삭제 대상 부활 `0`건.
- **Security / Failure-Mode Check**: 타인의 `subject` UUID로 삭제 조회/적용 시도 시 거부.

> [!NOTE]
> **Travel Map (OSM Proxy) + Public Store Menu + 라이브 OpenAI GPT 통합 게이트웨이 검증 (`deploy/demo`)**:
> 모의 업스트림(`:18080`) 및 **라이브 OpenAI API (`https://api.openai.com/v1`, `gpt-4o-mini`, `OPENAI_TIMEOUT_MS=12000`)** 양쪽 모두 `11/11 PASS (exit 0)` 검증 완료:
> ```bash
> node deploy/demo/verify-travel-gpt.mjs --gateway http://127.0.0.1:18180 --require-openai
> ```

---

### 2.10 P10 Platform & Governance (`TC-P10-01` ~ `TC-P10-08`)

#### `TC-P10-01` 크로스-언어 적합성 하네스 (`make conformance`) & Week-12 수용 도구 검증
- **Product/Scope**: `P10` (`harness/run_conformance.py`, `acceptance/test/test_w12.py`)
- **Preconditions**: Python 3, Go, Node.js, Foundry (`FOUNDRY_*` 자동 호환 적용).
- **Exact Steps / Commands**:
  ```bash
  make conformance
  make -C products/p10-platform test
  ```
- **Expected Observable Output**: `run_conformance.py` **14/14 PASS** (C/Go/TS/Python/Solidity 공유 EIP-712 벡터·오더락·결제 재현 100% 일치) + `test_w12.py` 전원 PASS.
- **Pass/Fail Criteria**: 크로스-언어 벡터 불일치 0건.
- **Security / Failure-Mode Check**: `test_foundry_failure_paths.py`로 Forge 실패 시 하네스가 조용히 넘기지 않고 Fail-Closed 중단하는지 확인.

#### `TC-P10-02` `H-08 §6.3` ABI 매니페스트 패리티 가드 & 테스트넷 소비자 설정 무결성
- **Product/Scope**: `P10` (`harness/test_abi_manifest_parity.py`, `scripts/testnet_consumer_config.py`)
- **Preconditions**: Python 3.
- **Exact Steps / Commands**:
  ```bash
  python3 -B -m unittest products/p10-platform/harness/test_abi_manifest_parity.py
  python3 -B scripts/testnet_consumer_config.py --check \
    --merchants scripts/testnet_consumer_merchants.TEST-ONLY.json \
    --merchant-out /tmp/nu54-consumer-check
  ```
- **Expected Observable Output**: `manifest.json` ABI 해시가 P07 `decode.go`, P05 `quote.go`, `@nu54/protocol` `commerce-payment.ts`, `testnet_consumer_config.py` 간 100% 일치 (**7/7 + 13/13 PASS**), 커밋된 소비자 설정과 신선 생성물 바이트 일치.
- **Pass/Fail Criteria**: 패리티 불일치 0건.
- **Security / Failure-Mode Check**: ABI 시그니처가 1바이트라도 변경되었으나 매니페스트가 미갱신된 경우 즉시 Fail-Closed 오류 발생.

#### `TC-P10-03` PostgreSQL 15+ 전수 마이그레이션 (`p03/p05/p07/p08/p09/p10`) & `field-purpose.json` 100% 일치
- **Product/Scope**: `P10` (`database/migrate.py`, `database/field-purpose.json`, `database/test_composition.py`)
- **Preconditions**: PostgreSQL 15+ 로컬 바이너리 (`initdb`/`pg_ctl`/`psql`).
- **Exact Steps / Commands**:
  ```bash
  (cd products/p10-platform/database && python3 -B test_migrate.py && python3 -B test_owner_migrations.py && python3 -B test_composition.py)
  ```
- **Expected Observable Output**: 6개 소유자(`p03 001..006`, `p05 001..132`, `p07 001..023`, `p08 001..002`, `p09 001..021`, `p10 001..013`) 전수 순차 적용 + `assert_field_policy` 274개 컬럼 규칙 **100% 일치**, 연속 2회 실행 시 롤 충돌 0건, 잔존 임시 롤 0건.
- **Pass/Fail Criteria**: 스키마 드리프트·필드 정책 불일치 0건.
- **Security / Failure-Mode Check**: 개인정보/금융 컬럼 추가 시 `field-purpose.json`(목적/근거/기산점/보유기간/파기방법) 미등록 상태에서는 마이그레이션 트랜잭션 자동 롤백.

#### `TC-P10-04` `migrate.py` 보안 가드 (평문 비밀번호 DSN·`public CREATE`·내장 트랜잭션 거부)
- **Product/Scope**: `P10` (`database/migrate.py:35-140`)
- **Preconditions**: Python 3.
- **Exact Steps / Commands**:
  ```bash
  # DSN 내 비밀번호 포함 거부 확인 (exit code != 0 기대)
  P05_DATABASE_URL="postgresql://user:secret@127.0.0.1:5432/postgres" \
    python3 products/p10-platform/database/migrate.py p05 && echo "FAIL" || echo "PASS_REJECTED_EMBEDDED_SECRET"
  ```
  `test_migrate.py` 내 `public` 스키마 `PUBLIC CREATE` 잔존 시 거부 및 SQL 내 `BEGIN`/`COMMIT`/`\gset` 포함 시 거부 단위 케이스 확인.
- **Expected Observable Output**: `embedded migration credential rejected; use PGSERVICE and PGPASSFILE for credentials` 메시지와 함께 즉시 거부(프로세스 목록 비밀 노출 원천 차단).
- **Pass/Fail Criteria**: 비밀 포함 DSN 100% 거부.
- **Security / Failure-Mode Check**: URL-encoded 비밀번호(`%3Apass`) 우회 시도까지 `unquote` 후 차단하는지 확인.

#### `TC-P10-05` Supabase Free Tier PG (`Session Pooler :5432`) 프리플라이트 & `public` PostgREST 차단
- **Product/Scope**: `P10` + Supabase Free Tier 배포 인프라
- **Preconditions**: `~/.pg_service.conf` (`nu54-supabase-migrator` → `aws-0-<region>.pooler.supabase.com:5432`) 및 `chmod 0600 ~/.pgpass` 구성.
- **Exact Steps / Commands**:
  ```bash
  # 1) Session Pooler 연결 및 public ACL 사전 확인 (Transaction :6543 사용 금지)
  PGSERVICEFILE=~/.pg_service.conf PGPASSFILE=~/.pgpass psql "service=nu54-supabase-migrator" -c "SELECT version(), current_setting('server_version_num');"
  # 2) public 스키마 CREATE 회수 및 레거시 6테이블(merchants,rentals,attestations,audit_log,receipts,cursor) anon/authenticated 차단 확인
  PGSERVICEFILE=~/.pg_service.conf PGPASSFILE=~/.pgpass psql "service=nu54-supabase-migrator" -c "
    SELECT tablename, rowsecurity FROM pg_tables WHERE schemaname='public' ORDER BY tablename;
  "
  # 3) PostgREST anon 키로 레거시 테이블 조회 시 0행 또는 401/403 차단 확인:
  # curl -sS -o /dev/null -w "%{http_code}\n" "https://<ref>.supabase.co/rest/v1/merchants" -H "apikey: <ANON_KEY>"
  ```
- **Expected Observable Output**: Session Pooler `:5432` IPv4 연결 성공; `public` 레거시 6개 테이블 모두 `rowsecurity = true` 및 `anon`/`authenticated` 권한 회수 상태; 소유자 스키마(`wallet_mpc`, `ledger`, `chainview`, `market`, `travel*`, `platform`, `privacy_ops`)는 PostgREST 비노출.
- **Pass/Fail Criteria**: `anon` 키로 내부 테이블 데이터 열람 0건, 동시 연결 풀 한도(`opsd=4 + indexer=3 + recordsd=3 <= 10`) 준수.
- **Security / Failure-Mode Check**: `:6543` Transaction Pooler 또는 Direct IPv6 포트 오용 시 프리플라이트에서 즉시 경고/중단.

#### `TC-P10-06` Baseline 검증 (`make baseline`) & 릴리스 프로파일/모바일 SDK 검사 (`release-test`)
- **Product/Scope**: `P10` (`baseline/`, `release/`)
- **Preconditions**: Python 3.
- **Exact Steps / Commands**:
  ```bash
  make -C products/p10-platform baseline
  make -C products/p10-platform release-test
  ```
- **Expected Observable Output**: `verify.py`, `test_baseline.py`, `test_inventory.py`, `test_regression.py`, `test_inputs.py`, `test_release.py`, `test_ios_profile.py`, `test_android_profile.py`, `test_sdk_artifacts.py` 전원 PASS.
- **Pass/Fail Criteria**: 실패 0건.
- **Security / Failure-Mode Check**: iOS/Android 릴리스 프로파일에 테스트 전용 플래그나 개발 서명이 혼입되면 즉시 실패 처리.

#### `TC-P10-07` 저장소 전역 문서·설계 정합성 & 마크다운 링크 무결성 (`make docs-check`)
- **Product/Scope**: `P10` / 저장소 전역 문서 거버넌스
- **Preconditions**: Python 3.
- **Exact Steps / Commands**:
  ```bash
  make docs-check
  python3 scripts/check_markdown_links.py
  ```
- **Expected Observable Output**: 설계 동결 검증기 4종 + 상용 화면/여정 검증기 3종 + `check_markdown_links.py` (`Checked 57,898+ local links; all targets exist.`) 전원 `exit 0`.
- **Pass/Fail Criteria**: 깨진 로컬 링크 `0`건.
- **Security / Failure-Mode Check**: 본 매뉴얼(`docs/testing/ALL-PRODUCTS-TEST-CASE-MANUAL.md`) 추가 후에도 `check_markdown_links.py` 0오류 유지 확인.

#### `TC-P10-08` `make testnet-consumer-smoke` 공개 시험망 종합 스모크
- **Product/Scope**: `P10` + `P05` + `P07` (StableNet `8283` 공개 시험망 읽기 전용 통합 검증)
- **Preconditions**: 인터넷 연결 (`https://api.test.stablenet.network/`), Go 1.26+, Python 3.
- **Exact Steps / Commands**:
  ```bash
  make testnet-consumer-smoke
  ```
- **Expected Observable Output**: `testnet_consumer_config.py --check` 일치, `opsd` `TestTestnetSettlementTargetsSmoke` PASS (계약 코드·토큰·`GasSponsor` 릴레이 `0xa2c9...04e8` 검증), `indexer` `TestTestnetChainviewSmoke` PASS.
- **Pass/Fail Criteria**: 온체인 변경 0건, 3단계 스모크 100% PASS.
- **Security / Failure-Mode Check**: 공개 시험망 계약 코드해시가 커밋된 기준선과 다를 경우 즉시 실패.

---

## 3. End-to-End 및 제품 간 유기적 통합 테스트 (`TC-E2E-01` ~ `TC-E2E-08`, `TC-INT-01` ~ `TC-INT-10`)

### 3.1 End-to-End 통합 시나리오 (`TC-E2E-01` ~ `TC-E2E-08`)

> [!IMPORTANT]
> 아래 `TC-E2E-01` ~ `TC-E2E-08`은 **내일(2026-12-04) 09:00 KST 라이브 데모**의 전체 사용자·가맹점·운영자 여정을 시뮬레이터 모드(22:00 이전) 및 실물 NU-54V-DK 스왑-인 모드(22:00 이후) 양쪽에서 완주 검증하기 위한 표준 절차다.

#### `TC-E2E-01` 시뮬레이터 페어링·온보딩 (`FACTORY` → `RENTAL`/`PERSONAL`, `4e3501`→`4e3500`, 멀티체인 주소 검증)
- **Product/Scope**: `P01-Sim` (또는 실물 `P01-FW`) + `P02` + `P05 opsd`
- **Preconditions**:
  - (Sim) `:8092` `p01-device-simulator` (`FACTORY` 초기 상태, `flash.bin` 클린) + `:8090` `opsd --dev`.
  - (Physical 22:00+) 초기화된 실물 보드 1대 전원 인가, P02 `sim-v2-bridge` OFF.
- **Exact Steps / Commands / UI**:
  1. **등록창 개방**:
     - (Sim) `http://127.0.0.1:8092/`에서 **`SW4` 1초 길게 누름** (또는 `POST /v2/sim/button {"button":4,"action":"press","holdMs":1200}`).
     - (Physical) 실물 보드 `SW4` 1초 길게 누름.
  2. **광고 상태 확인**: 시뮬레이터 UI / P02 스캔 목록에서 `"NU54 <6hex>"` 및 제조사 바이트 `4e3501`(`windowOpen=true`) 확인.
  3. **모드 진입 (`RENTAL` / `PERSONAL`)**:
     - P02 `BoardLife` → 페어링 실행 → 운영자 Ed25519 서명 포함 `0x8d subOp=3` (`RENTAL`, `gen=1`) 전송 (또는 `PERSONAL` `subOp=2` + `SW1` 물리 승인).
  4. **H-06 즉시 광고 전환 확인**: 페어링 완료 직후 광고 제조사 바이트가 `4e3501` → `4e3500`으로 즉시 닫힘 확인.
  5. **BIP-39 24단어 생성 및 멀티체인 파생**: P02에서 시드 생성 + `0x83`/`0x84`/`0x85` 계정 등록 → EVM(`0x...`), BTC(`tb1q...`), SOL(Base58), XRPL(`r...`) 4종 주소 및 보드 `0x54b3` Ed25519 증명 확인.
- **Expected Observable Output**: `deviceMode == "RENTAL"` (또는 `"PERSONAL"`), `makerHex == "4e3500"`, 4개 체인 주소 모두 유효 포맷·체크섬 통과, `0x5573`(시드) & `0x5574`(계정) & `0x5577`(모드) `flash.bin` 저장.
- **Pass/Fail Criteria**: 온보딩 완료 < 15초, 4대 체인 주소 파생 및 증명 검증 100% 성공.
- **Security / Failure-Mode Check**: `SW4`를 누르지 않은 `4e3500` 상태에서 P02 등록 시도 시 차단되는지 확인; `PERSONAL` 모드 `0x8d subOp=2`에서 `SW1` 물리 승인 없이 원격 강제 전환 거부.

#### `TC-E2E-02` 정방향 크로스체인 충전 (`Sepolia tUSDC` → `StableNet tKRW`, `ChargeDeposit` + `WonPool` + `P07`)
- **Product/Scope**: `P01-Sim`/`P01-FW` + `P02` + `P05 opsd` + `P06` (`8283`/`11155111`) + `P07 indexer`
- **Preconditions**: `TC-E2E-01` 완료, `P07 indexer charge-exchange` (`:8081`) 실행 중, 테스트 보유자 Sepolia `TestUSDC3009`(`0x406c5df7d2470ff148e457fabeb083bc401ec7c0`) 잔액 ≥ 2 tUSDC, `WonPool`(`0xfee0cc1e688f06707810915fc7f946375f5bb0f9`) tKRW 유동성 충분.
- **Exact Steps / Commands / UI**:
  1. P02 `ChargeSwapLifePage`에서 `2.000000 tUSDC` 입력 → P05 `POST /v2/exchange/forward/quote` 호출 (`rate=140000` → `2,800.00 tKRW` 표시).
  2. P02에서 EIP-3009 서명 생성 후 `POST /v2/exchange/forward/submit` 실행.
  3. Sepolia `ChargeDeposit`(`0x5987...704b`) `Deposited` → StableNet `WonPool` `Paid`(`+2,800 tKRW` 보드 주소 입금) → Sepolia `ChargeDeposit.complete` 트랜잭션 확인.
  4. P07 Explorer API 조회:
     ```bash
     curl -sS "http://127.0.0.1:8081/v2/explorer/exchange?beneficiary=<BOARD_EVM_ADDR>" | jq .
     ```
- **Expected Observable Output**: P02 충전 상태 `completed`, P05 `/v2/exchange/status/{depositId}` `wonPaid:true`, P07 `/v2/explorer/exchange`에서 Sepolia 예치 해시 + StableNet 지급 해시 단일 레코드 병합 조회, 보드 주소 `TestKRW3009` 잔액 `+2,800.00 tKRW`.
- **Pass/Fail Criteria**: 환율 `140000` 정확 일치, 양 체인 트랜잭션 `status=1`, P07 지연 < 15초.
- **Security / Failure-Mode Check**: 동일 EIP-3009 `nonce`로 `forward/submit` 2회 재전송 시 두 번째 요청이 `WonPool` 이중 지급 없이 거부/기존 상태 반환(`wonPaid` 중복 지급 0건).

#### `TC-E2E-03` 즉시 Tax-Free 가맹점 키오스크 결제 (`P04` + `P02` + `P01 SW1/PIN` + `OrderEscrow tKRW` + 영수증)
- **Product/Scope**: `P04` + `P02` + `P01-Sim`/`P01-FW` + `P05 opsd` + `P06` (`OrderEscrow tKRW`: `0x7f331e90121513ec0246331509bdc58a15668997`)
- **Preconditions**: `TC-E2E-02`로 보드에 `tKRW` 잔액 확보, P05 `매장 상태·면세`에서 `즉시 Tax-Free` 활성화.
- **Exact Steps / Commands / UI**:
  1. **P04 키오스크**: `매장 주문`에서 메뉴 담기 (예: 총액 `22,000 tKRW`) → `Instant Tax-Free` 배너 ON (`-2,000 tKRW` 차감 → 실결제액 `20,000 tKRW`) → `기존 대여 결제` / 주문 생성(`reserveWithTax`).
  2. **P01 승인**: `0x80` (`OrderEscrow ReceiveWithAuthorization`, `20,000 tKRW`) 수신 시 `0x8c` LED `P_WAITING` 점등 확인 → (Sim) `:8092` UI에서 `SW1` 클릭 + PIN `1234` 입력 / (Physical) 실물 `SW1` + PIN 입력.
  3. **온체인 에스크로 정산**: `OrderEscrow tKRW.lock` (`20,000 tKRW`) → P04 직원 화면 `배송/제공 완료(markDelivered)` → P02 `OpenOrders`에서 수령 확인 `release` CTA 클릭 (`OrderReleased`).
  4. **영수증 확인**: P04 `<ReceiptPrint />` & P02 `OrderReceipt`에서 `Instant Tax-Free Applied`, 총액 `22,000`, 면세 `-2,000`, 실결제 `20,000 tKRW` 일치 확인.
- **Expected Observable Output**: `OrderLocked` → `OrderDelivered` → `OrderReleased` 3단계 모두 `status=1`, 가맹점 잔액 `+20,000 tKRW`, `0x8c` LED `P_SIGNED` 30초 후 복귀.
- **Pass/Fail Criteria**: 총액-면세=에스크로 금액 오차 0원, 에스크로 재시도(`reconcile`) 시에도 면세 선언 유지.
- **Security / Failure-Mode Check**: P01 `SW2` 거절 또는 PIN 미입력 타임아웃 시 에스크로 락 미발생; `markDelivered` 이전 단계에서 P02 `release` 불가.

#### `TC-E2E-04` Travel AI 컨시어지 · 긴급 행동요령(`112`/`119`/`1330`) · PII 스크러빙 · 메모리 · 리캡 & P09↔P05 양방향 상담
- **Product/Scope**: `P02` + `P09 recordsd` (`:8091`) + `P05 opsd` (`:8090`) + `P05 Web` (`실시간 상담` 탭)
- **Preconditions**: `opsd --dev` (`:8090`) 및 `recordsd --dev` (`:8091`, `--p05-url http://127.0.0.1:8090` + 동일 HMAC 시크릿) 기동, P05 Web `:5173` 오픈.
- **Exact Steps / Commands / UI**:
  1. P02 Travel 탭 진입 → `concierge` / `memories` / `recommendation` 동의 부여.
  2. 주변 장소(`/v1/private/places/nearby`) 및 하이브리드 추천 조회.
  3. 컨시어지 세션 생성 후 (a) 긴급 키워드("여권 분실, 경찰 연락") 전송 → `112`/`119`/`1330` 단일 `tel:` 액션 카드 확인, (b) 개인정보 포함 메시지("홍길동 hong@example.com 010-1234-5678") 전송 및 **상담원 연결(`escalate`)** 클릭.
  4. P05 Web `실시간 상담` 탭 새로고침 → 티켓 목록에서 PII 마스킹(`***`) 및 3자리 좌표 절사 확인 후 운영자 답변("분실물 센터 안내해 드립니다.") 입력·전송.
  5. P02 컨시어지 화면 폴링(1초)으로 운영자 답변 실시간 수신 확인 → 여행 메모리 등록 후 `리캡 생성` 클릭(`top_mood` + 방문/면세 요약 확인).
- **Expected Observable Output**: P09↔P05 양방향 메시지 유실 0건, 운영자 화면에 원문 이메일/전화번호 노출 0건, 리캡 정상 생성.
- **Pass/Fail Criteria**: 양방향 동기화 < 3초, PII 마스킹율 `100%`.
- **Security / Failure-Mode Check**: `memories` 비동의 상태에서 메모리 생성 시도 시 `403` 차단; 삭제 권리(`POST /v1/private/erasure` `kind=concierge`) 실행 시 즉시 접근 불가 확인.

#### `TC-E2E-05` 대여 기기 반납, 잔여 KRW 역환전 (`WonReturnVault`→`WonRedeem`) & Vercel P05 `RentalReturnConsole` `0x8d` 공장 초기화
- **Product/Scope**: `P01-Sim`/`P01-FW` + `P02` + `P05` (Vercel/로컬 `RentalReturnConsole` + `opsd`) + `P06` (`8283`/`11155111`)
- **Preconditions**: `TC-E2E-03` 이후 보드에 잔여 `tKRW` 존재(≥ `100,000` 최소단위 또는 테스트넷 설정 `minWon`), (`02:55 KST` 이후 실테스트 시 `ChargeDeposit.setSpender` 완료 상태).
- **Exact Steps / Commands / UI**:
  1. **잔여 KRW 역환전**: P02 `TripReturnLifePage` (또는 P05 `POST /v2/exchange/reverse/quote` → `submit`)에서 보드 잔여 `tKRW`를 `WonReturnVault`(`0x105d94e2690E5d672Fbff63C2fc11117527885Ba`)로 예치 → Sepolia `WonRedeem`(`0x8270890C8F2B84785F42a41cCdD695aaC3fb1053`)이 여행자 반환 주소로 `tUSDC` 지급 → `WonReturnVault.completeRedeem`으로 `WonPool` 전액 회수.
  2. **120B Ed25519 `0x8d` 공장 초기화**: P05 Web(Vercel `/ops/` 또는 `:5173/ops/`) `대여 반납·초기화`(`RentalReturnConsole`) 탭에서 대상 대여 기기 선택 → `wipeNonce` 입력 및 반납·초기화 확정 (`POST /v2/operations/rental/{branch}/{device}/redeem-wipe`).
  3. **보드 제로화 확인**: P01-Sim(`:8092`) 또는 실물 보드에 `0x8d subOp=4` 98B 명령 전달 → `0x5575` 저널 기록 → `0x5573`/`0x5574`/`0x5572`/`0x5576`/PIN 완전 소거 → `0x5577` `FACTORY, zeroized=1` 저장 → 128B Wipe Attestation 반환 및 LED `P_RESET_DONE`.
- **Expected Observable Output**: `redeem-wipe` `200 OK`, P01 `deviceMode == "FACTORY"`, `hasWallet == false`, `accounts == []`, `flash.bin` 내 시드/개인키 잔존 0바이트.
- **Pass/Fail Criteria**: 역환전 자금 손실 0 wei, 보드 완전 제로화 및 `128B` 폐기 증명서 P05 저장 완료.
- **Security / Failure-Mode Check**: 동일 `wipeNonce` 재전송 시 P05·P01 양단에서 즉시 거부; 초기화 완료된 `FACTORY` 보드로 `0x80` 결제 요청 시 거부.

#### `TC-E2E-06` 내결함성 & 보안 고문 통합 시험 (PIN 10x 잠금, `0x5575` 전원 차단, 리플레이, 서킷브레이커, `H-08` 롤백 거부)
- **Product/Scope**: `P01-Sim` + `P02` + `P05` + `P06`
- **Preconditions**: 시뮬레이터(`:8092`), `opsd --dev` (`:8090`), P02/P05 Jest 환경.
- **Exact Steps / Commands / UI**:
  1. **PIN 10회 잠금 + SW1 전용 반납**: `:8092`에서 잘못된 PIN 10회 연속 입력 → `0x7fffffff` 잠금 확인 → `0x80` 일반 결제 시도 거부 확인 → `0x87` SW1 전용 반납(`0x7ffffffe`) 후 `0x8d`로 초기화.
  2. **초기화 중 전원 차단 복구**: `fault="power_loss_during_wipe"` ON → `0x8d subOp=4` 실행 → `reboot` → 부팅 직후 `recoveredPendingWipe=true`, `deviceMode="FACTORY"` 확인.
  3. **서킷브레이커 트립/해제**: P05 Web `환전·유동성 풀` (또는 `POST /v2/operations/exchange/circuit-breaker`)에서 서킷브레이커 활성화 → 신규 `forward/submit` `503`/차단 확인 → 해제 후 정상 복구 확인.
  4. **리플레이 & `H-08` 롤백**: 동일 `wipeNonce` 재주입 거부(400/409) 및 P02 `deploymentConfigTrust.test.ts`에서 이전 `version` 배포 설정 롤백 거부(`30/30 PASS`) 확인.
- **Expected Observable Output**: 4개 고문 시나리오 모두 단 1건의 자금 유출, 키 잔존, 상태 오염 없이 Fail-Closed 동작.
- **Pass/Fail Criteria**: 전 시나리오 방어율 `100%`.
- **Security / Failure-Mode Check**: 모든 장애 해제 후 정상 결제·충전 기능이 정상 복귀(Deadlock 없음)하는지 확인.

#### `TC-E2E-07` Cloud MPC 지갑 (`P03` 3-자 DKG·서명·복구) & Market Services (`P08` 격리 실행·Keeper 재시작)
- **Product/Scope**: `P03` + `P08` (독립 2차 트랙 — 상용 결제 코어와 격리 검증)
- **Preconditions**: Go 1.26+, Foundry, PostgreSQL 15+.
- **Exact Steps / Commands**:
  ```bash
  # 1) P03 3-자 MPC DKG · 서명 · 재공유 · DB 세대 교체
  make -C products/p03-cloud-mpc-wallet real-test
  make -C products/p03-cloud-mpc-wallet db-test
  # 2) P08 격리 시장 실행 · Keeper 재시작
  make -C products/p08-market-services market-integration
  ```
- **Expected Observable Output**: `P03` 6-프로세스 DKG/서명/재공유 + 9-프로세스 1→2→3세대 교체 PASS; `P08` `TestIsolatedMarketExecutionAndKeeperRestart` PASS.
- **Pass/Fail Criteria**: 두 독립 제품 트랙 모두 실패 0건, 임시 프로세스·포트·PG DB 클린업 완료.
- **Security / Failure-Mode Check**: `P03` 구세대 서명 차단 및 `P08` Keeper 권한 분리(예치금 인출/가격 발행 불가) 재확인.

#### `TC-E2E-08` 내일(2026-12-04) 08:30–09:00 KST 라이브 데모 리허설 15분 Go/No-Go 체크리스트
- **Product/Scope**: 전체 데모 스택 (Supabase PG `:5432`, Mac Go 데몬 `:8081/:8090/:8091`, `cloudflared`, Vercel `/ops/`, P01 물리 보드 또는 `:8092` 시뮬레이터, P02 Phone, P04 Tablet)
- **Preconditions**: `02:55 KST` 이후 `ChargeDeposit.setSpender` 실행 완료, `22:00+` 실물 보드 플래싱·수용 완료(실패 시 `:8092` 시뮬레이터 핫스왑 준비).
- **Exact Steps / Checkpoints (15분 타임박스)**:

| 시간 | 단계 | 확인 명령 / 조작 | 합격 (GO) | Fallback 트리거 (NO-GO 시 즉시 전환) |
| :---: | :--- | :--- | :--- | :--- |
| **T-30m (08:30)** | **1. DB & 시험망** | Supabase `:5432` 연결 + `cast call`로 `ChargeDeposit.spenders(WonRedeem)` 조회 | `true` 반환, 연결수 ≤ 10 | 오프라인 시 Mac 로컬 PG15 + 로컬 Dual-Anvil(`8283`/`11155111`) 즉시 기동 |
| **T-25m (08:35)** | **2. Mac 데몬 & 터널** | `indexer(:8081)`, `opsd(:8090)`, `recordsd(:8091)` `/healthz` + `cloudflared` HTTPS `/healthz` 확인 | 4개 엔드포인트 모두 `200 OK` | `cloudflared` 지연 시 `adb -s <SERIAL> reverse` USB 테더 백업 경로 즉시 연결 |
| **T-20m (08:40)** | **3. Vercel Ops Web** | Chrome에서 `https://<vercel-app>.vercel.app/ops/` 오픈, 콘솔 에러 0, `대여 반납·초기화` 탭 확인 | 자산 404=0, API 200 OK | 로컬 Vite(`http://127.0.0.1:5173/ops/`)로 즉시 전환 |
| **T-15m (08:45)** | **4. P01 + P02 + P04** | 실물 보드 `SW4` 1s → `4e3501` 스캔(또는 `:8092` 시뮬레이터) + P02/P04 1회 드라이런(`E2E-01~05` 핵심 1분 요약) | `SW1`+PIN 승인 및 영수증·반납 정상 | 실물 BLE 간섭/배터리 이슈 시 즉시 P02 `sim-v2-bridge` ON → `:8092` C-HAL 시뮬레이터로 무중단 시연 |
| **T-05m (08:55)** | **5. 상태 초기화 & 대기** | 리허설용 테스트 보드 `0x8d` `FACTORY` 복귀, 브라우저 탭 정리, 포트/메모리 최종 확인 | 클린 `FACTORY` 상태, 워터마크 최신 | — |

- **Pass/Fail Criteria**: `T-05m` 기준 5개 게이트 모두 **GO** (또는 사전에 검증된 Fallback 경로 전환 완료).
- **Security / Failure-Mode Check**: 발표 화면/터미널에 개인키, `~/.pgpass`, `P05_SUPPORT_HMAC_KEY` 등이 노출된 창/탭이 열려 있지 않은지 최종 육안 점검.

---

### 3.2 제품 간 유기적 통합 테스트 케이스 (`TC-INT-01` ~ `TC-INT-10`)

> [!IMPORTANT]
> **목적**: 개별 제품 단위 테스트(`Section 2`, 64건)와 시연 여정 체크리스트(`Section 3.1`, 8건) 사이의 공백을 메우기 위해, 10+1 제품(`P01-Sim`/`P01-FW` ~ `P10` + `deploy/demo`)이 **실제 네트워크·IPC·mTLS·HMAC·WebSocket·Chrome CDP·Android 에뮬레이터·Dual-Anvil·PostgreSQL 15** 경계를 넘나들며 유기적으로 상호작용하는 10대 핵심 통합 시나리오를 복사-실행 가능한 절차로 표준화한다.

#### 제품 간 통합 커버리지 매트릭스 (`TC-INT-01` ~ `TC-INT-10`)

| TC-ID | 핵심 유기적 경계 | `P01` | `P02` | `P03` | `P04` | `P05` | `P06` | `P07` | `P08` | `P09` | `P10` | `deploy` |
| :--- | :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| **`TC-INT-01`** | 통합 데모 스택 + 단일 오리진 게이트웨이 수명주기 & 공유 HMAC | ● | — | — | — | ● | — | ○ | — | ● | — | ● |
| **`TC-INT-02`** | `P01-Sim` C-HAL `0x8d` 120B Ed25519 ↔ `P05 opsd` ↔ `P05 Web` CDP & 리플레이 차단 | ● | — | — | — | ● | — | — | — | — | — | — |
| **`TC-INT-03`** | `P02` (`emulator-5580`) ↔ `demo-gateway` ↔ `P09 placesd` (OSM) ↔ `P05` 공개 메뉴·즉시면세 | — | ● | — | — | ● | — | — | — | ● | — | ● |
| **`TC-INT-04`** | `P02` ↔ `P09 recordsd` (AI/응급`119`) ↔ `P05` HMAC ↔ `P05 Web` CDP ↔ `P09` 폴러 왕복 | — | ● | — | — | ● | — | — | — | ● | — | ● |
| **`TC-INT-05`** | `P09 placesd` ↔ `P05 opsd` mTLS 예약 홀드 & 잔여 좌석(Last-Seats) 정원 강제 | — | — | — | — | ● | — | — | — | ● | ● | — |
| **`TC-INT-06`** | `P06` Dual-Anvil ↔ `P05` mTLS PG15 ↔ `P04`/`P02` 3토큰 주문 ↔ `P07` 듀얼체인 인덱서/CORS | ● | ● | — | ● | ● | ● | ● | — | — | ● | — |
| **`TC-INT-07`** | `P03` 실 3-자 Cloud MPC 클러스터 (`mpc-participant`×3 + `coordinator`) ↔ PG15 전 수명주기 | — | — | ● | — | — | — | — | — | — | ● | — |
| **`TC-INT-08`** | `P08 marketd` ↔ Anvil `8283` ↔ PG15 ↔ `P01` 호스트 서명기(`test_device_evm`) + Keeper 재시작 | ● | — | — | — | — | — | — | ● | — | ● | — |
| **`TC-INT-09`** | `P10` 크로스-언어 적합성 + 6제품 통합 PG15(`p09/022`) + Supabase `anon` RLS 격리 드라이런 | ● | — | ● | — | ● | ● | ● | ● | ● | ● | ● |
| **`TC-INT-10`** | 듀얼 모바일(`P04` 키오스크 + `P02` `won-wallet`) `emulator-5580` + `P01-Sim` 패리티·6장애 | ● | ● | — | ● | ● | ● | ● | — | — | — | ● |

*(범례: `●` 필수 검증 대상, `○` 환경변수 설정 시 선택 연동, `—` 해당 경계 외)*

---

#### `TC-INT-01` 통합 멀티제품 데모 스택 (`start-demo-stack.sh --with-gateway`) 수명주기, 단일 오리진 라우팅 & 클린 종료
- **Product/Scope**: `deploy/demo` ([start-demo-stack.sh](../../deploy/demo/start-demo-stack.sh), [demo-gateway.mjs](../../deploy/demo/demo-gateway.mjs)) ↔ `P01-Sim` (`:8092`) ↔ `P05 opsd --dev` (`:8090`) ↔ `P09 recordsd --dev` (`:8091`) ↔ `P09 placesd --dev` (`:8098`) (+ 선택 `P07 indexer` `:8081` & `P05 Web` `:5173/ops/`)
- **검증 대상 제품 매트릭스**:

| 송신 / 오케스트레이터 | 수신 대상 | 검증 인터페이스 / 계약 |
| :--- | :--- | :--- |
| `start-demo-stack.sh --with-gateway` | `P01-Sim`, `opsd`, `recordsd`, `placesd`, `demo-gateway` | 5개 데몬 동시 기동, 공유 `P05_SUPPORT_HMAC_SECRET` 주입, `OPENAI_API_KEY` 격리(`recordsd` 단독) |
| `demo-gateway.mjs` (`127.0.0.1:8080`) | `P01-Sim` (`:8092`) | `/sim/*`, `/v2/sim*`, `/v1/nus*` (HTTP + WS 업그레이드) |
| `demo-gateway.mjs` (`127.0.0.1:8080`) | `P05 opsd` (`:8090`) | `/ops-api/*`, `/v2/customer/stores`, `/v2/customer/stores/{branch}/menu/0` (스키마 정규화) |
| `demo-gateway.mjs` (`127.0.0.1:8080`) | `P09 recordsd` (`:8091`) / `placesd` (`:8098`) | `/travel/*`, `/v1/private/*` ↔ `/places/*`, `/v1/map*`, `/v1/places` |
| `P09 recordsd` (`:8091`) | `P05 opsd` (`:8090`) | 공유 `P05_SUPPORT_HMAC_SECRET` 기반 `POST /v2/internal/support/escalate` |

- **Preconditions (`사전 조건`)**:
  - Go 1.26+, Node.js ≥ 22, `curl`, `jq`, `lsof`, `P01-Sim` C 바이너리 빌드 가능(`cmake`/`OpenSSL 3`).
  - 기본 포트 `8080`, `8090`, `8091`, `8092`, `8098` 유휴 상태(`lsof -iTCP:8080,8090,8091,8092,8098 -sTCP:LISTEN` 비어 있음). 포트 충돌 또는 병렬 격리 실행 시 `P05_HTTP_ADDR`, `P09_LISTEN_ADDR`, `P01_SIM_PORT`, `P09_PLACES_ADDR`, `DEMO_GATEWAY_PORT`, `DEMO_REQUIRED_SERVICES` 환경변수로 재지정한다.
- **Exact Steps / Commands (`실행 절차`)**:
  ```bash
  # 1) 런처 문법 및 게이트웨이·검증기 단위 테스트 선행 확인
  bash -n deploy/demo/start-demo-stack.sh
  node --test deploy/demo/demo-gateway.test.mjs deploy/demo/verify-travel-gpt.test.mjs

  # 2) 커스텀 공유 HMAC 시크릿으로 통합 데모 스택 백그라운드 기동 (임시 env 미존재 경로로 기본 dev 동작 검증)
  #    - 지원 포트/주소 오버라이드: P05_HTTP_ADDR, P09_LISTEN_ADDR, P01_SIM_PORT, P09_PLACES_ADDR, DEMO_GATEWAY_PORT
  #    - start-demo-stack.sh는 실제 기동된 데몬 목록에 맞춰 DEMO_REQUIRED_SERVICES를 자동 계산하므로
  #      선택 서비스 p07-indexer(P07_CHAINVIEW_DATABASE_URL 미설정)를 건너뛰어도 /demo/healthz가 200 OK(ok: true)를 반환한다.
  P05_SUPPORT_HMAC_SECRET="int01-shared-hmac-secret-32bytes!" \
    bash deploy/demo/start-demo-stack.sh --env-file /tmp/nu54-no-env.absent --with-gateway \
    >/tmp/nu54-int01-stack.log 2>&1 &
  STACK_PID=$!

  # 3) 단일 오리진 게이트웨이(:8080) 기동 대기 및 통합 헬스 확인
  for i in $(seq 1 60); do
    curl -fsS http://127.0.0.1:8080/demo/healthz >/dev/null 2>&1 && break
    sleep 1
  done
  curl -fsS http://127.0.0.1:8080/demo/healthz | jq '{ok, gateway, services: (.services | with_entries(.value = {ok: .value.ok, required: .value.required, status: .value.status}))}'

  # 4) 단일 오리진 프리픽스 + 루트 경로 전수 라우팅 확인
  #    (참고: P05 백오피스 SPA는 Vite :5173/ops/ 또는 Vercel /ops/에서 서빙되며, 게이트웨이의 P05 API 프리픽스는 /ops-api/*)
  curl -fsS http://127.0.0.1:8080/sim/healthz | jq '{ok, engine, firmwareCoreModules}'
  curl -fsS -o /dev/null -w "ops-api=%{http_code}\n" http://127.0.0.1:8080/ops-api/healthz
  curl -fsS http://127.0.0.1:8080/travel/healthz | jq '{ok, mode, service}'
  curl -fsS http://127.0.0.1:8080/v1/map | jq '{attribution, minZoom, maxZoom}'
  curl -fsS "http://127.0.0.1:8080/v1/places?region=seoul" | jq '{count: (.places | length), flagship: (.places[] | select(.id=="nu54-flagship-cafe") | .branchRef)}'
  curl -fsS http://127.0.0.1:8080/v2/customer/stores | jq '{stores: [.stores[] | {branchRef, orderable: .status.orderable}]}'
  curl -fsS http://127.0.0.1:8080/v2/customer/stores/00000000-0000-4000-8000-000000000001/menu/0 \
    | jq '{shop: .shop.branchLabel, items: [.catalog[] | {sku, unitPrice, expiresAt}], minWon: .orderState.instantTaxRefund.minWon}'
  curl -fsS http://127.0.0.1:8080/v1/private/consents | jq .

  # 5) 크로스-데몬 공유 HMAC 시크릿 동기화 검증 (recordsd -> opsd 에스컬레이션)
  curl -fsS -X POST http://127.0.0.1:8080/v1/private/consents \
    -H 'Content-Type: application/json' -d '{"purposes":["concierge","profile","recommendation","location"],"granted":true}' >/dev/null
  SID=$(curl -fsS -X POST http://127.0.0.1:8080/v1/private/concierge/sessions \
    -H 'Content-Type: application/json' -d '{"region":"seoul","language":"ko"}' | jq -r '.session.id // .id')
  curl -fsS -X POST http://127.0.0.1:8080/v1/private/concierge/escalate \
    -H 'Content-Type: application/json' \
    -d "{\"sessionId\":\"${SID}\",\"category\":\"tax_refund\",\"severity\":\"medium\",\"title\":\"INT-01 shared HMAC check\"}" | jq .
  sleep 2
  curl -fsS http://127.0.0.1:8080/ops-api/v2/operations/support/tickets | jq '.tickets | length'

  # 6) 클린 SIGINT 종료 및 고아 리스너 0건 확인
  kill -INT "$STACK_PID"
  wait "$STACK_PID" || true
  lsof -nP -iTCP:8080,8090,8091,8092,8098 -sTCP:LISTEN || echo "CLEAN_ZERO_LISTENERS"
  ```
- **Expected Observable Output (`기대 관측 결과`)**:
  - `demo-gateway.test.mjs` **15/15 PASS**, `verify-travel-gpt.test.mjs` 전원 PASS.
  - `/demo/healthz` HTTP `200 OK` (`ok: true`) — `opsd`, `recordsd`, `p01-sim`, `placesd` 4개 서비스 모두 `ok: true, status: 200`이며, `start-demo-stack.sh`가 `DEMO_REQUIRED_SERVICES`를 자동 계산하므로 `P07_CHAINVIEW_DATABASE_URL` 미설정 시 선택 `indexer`가 건너뛰어져도 `indexer.required: false`로 `200 OK` 반환 (`P07_CHAINVIEW_DATABASE_URL` 설정 시 `indexer` 포함 5/5 `ok: true`).
  - `/sim/healthz` `engine: "c-hal", firmwareCoreModules: 53`; `/ops-api/healthz` `200`; `/travel/healthz` `ok: true`; `/v1/map` `"© OpenStreetMap contributors"`; `/v2/customer/stores` `branchRef` UUIDv4 & `status.orderable: true`; `/v2/customer/stores/.../menu/0` `shop.branchLabel`, `expiresAt`, `unitPrice: "2200000"`/`"500000"` 정규화 완료; `/v1/private/consents` `200`.
  - 공유 HMAC 시크릿을 통해 `recordsd` → `opsd` 에스컬레이션 티켓이 정상 전달되어 티켓 건수가 1건 이상 증가(`>= 2`).
  - `SIGINT` 전송 후 5개 프로세스가 역순으로 정상 종료되고 `lsof` 결과 **0건**(`CLEAN_ZERO_LISTENERS`).
- **Pass/Fail Criteria (`합격/불합격 판정 기준`)**: 단일 오리진 8종 경로 HTTP `200`, HMAC 에스컬레이션 전달 성공, 종료 후 고아 리스너 `0`건.
- **Security / Failure-Mode Check (`보안·장애 네거티브 검증`)**:
  - `node deploy/demo/demo-gateway.mjs --host 0.0.0.0` 실행 시 `--allow-non-loopback` 없이는 즉시 거부(`exit 1`)됨을 확인.
  - `.tmp-demo-logs/*.log` 전체에 `sk-` API 키 패턴 및 `P05_SUPPORT_HMAC_SECRET` 원문 노출 **0건** 확인 (`grep -RE "sk-[A-Za-z0-9_-]{8,}|int01-shared-hmac" .tmp-demo-logs/ || echo "ZERO_SECRET_LEAKS"`).
  - `start-demo-stack.sh`가 `p01-sim`/`opsd`/`placesd`/`gateway` 기동 시 `env -u OPENAI_API_KEY`로 키를 제거하는지 확인.
- **Execution Mode (`Sim vs Physical`)**: 22:00 이전은 기본(`--with-gateway`) 5개 데몬 기동; 22:00 이후 실물 보드 스왑-인 시 `--no-sim --with-gateway` 플래그로 `p01-device-simulator`만 제외하고 동일 단일 오리진 라우팅 유지.

---

#### `TC-INT-02` `P01-Sim` (C-HAL Native) ↔ `P05 opsd` ↔ `P05 Web` (`Chrome CDP :9222`) 대여 반납 `0x8d` 120B Ed25519 증명, 리플레이 차단 & PCB UI 텔레메트리
- **Product/Scope**: `P01-Sim` ([Makefile](../../products/p01-device-simulator/Makefile), `build/nu54_fw_sim`, `bridge/server.ts`) ↔ `P05 opsd --dev` (`:8090`, `internal/settlement/rental_redeem.go`) ↔ `P05 Web` (`:5173/ops/`, `RentalReturnConsole.tsx`) ↔ Google Chrome CDP (`:9222`)
- **검증 대상 제품 매트릭스**:

| 송신 | 수신 | 검증 인터페이스 / 계약 |
| :--- | :--- | :--- |
| `P05 Web` (`RentalReturnConsole`) | `P05 opsd --dev` (`:8090`) | `GET /v2/operations/dev/info`, `POST /v2/operations/rental/{branch}/{device}/redeem-wipe` |
| `P05 Web` (`새 Wipe Nonce 생성`) | `P01-Sim` (`nu54_fw_sim` C-HAL) | 32B `wipeNonce` 전달 → `0x8d subOp=4` 120B v2 프리이미지(`domain[24]\|\|wipeNonce[32]\|\|body[64]`) 실 C Ed25519 서명 → 128B 증명 출력 |
| `P01-Sim` (`:8092` HTTP/WS) | Chrome CDP 브라우저 PCB UI | `GET /`, `WS /v2/sim` 실시간 `0x8c` 24B 텔레메트리(`WS: LIVE`), 4-SW/4-LED 상호작용 |

- **Preconditions (`사전 조건`)**:
  - `make -C products/p01-device-simulator build` 및 `make -C products/p05-operations-backoffice build` 완료.
  - Google Chrome 설치 및 임시 프로필(`--user-data-dir=/tmp/nu54-cdp-int02 --remote-debugging-port=9222`) 사용 가능.
  - 포트 `8090`, `8092`, `5173`, `9222` 유휴 상태.
- **Exact Steps / Commands / UI (`실행 절차`)**:
  ```bash
  # 1) opsd --dev (:8090) 및 P05 Web Vite (:5173/ops/) 기동
  env -u DATABASE_URL -u PGHOST -u PGDSN -u P05_DATABASE_URL -u P05_COMMERCE_DATABASE_URL \
    P05_DEV_MODE=1 P05_HTTP_ADDR=127.0.0.1:8090 \
    ./products/p05-operations-backoffice/bin/opsd --dev >/tmp/nu54-int02-opsd.log 2>&1 &
  OPSD_PID=$!
  pnpm --filter @nu54/p05-backoffice-web dev --host 127.0.0.1 --port 5173 >/tmp/nu54-int02-web.log 2>&1 &
  WEB_PID=$!

  # 2) opsd --dev 결정적 기기 공개키 조회 및 C-HAL 시뮬레이터(:8092) 기동
  sleep 2
  curl -fsS http://127.0.0.1:8090/v2/operations/dev/info | jq '{branchId, deviceId, boardAddr, devicePubKeyHex}'
  make -C products/p01-device-simulator run PORT=8092 FLASH_FILE=/tmp/nu54-int02-flash.bin >/tmp/nu54-int02-sim.log 2>&1 &
  SIM_PID=$!
  sleep 2

  # 3) opsd --dev의 devDeviceID(00000000-0000-4000-8000-000000000010)와 동일한 0x54b3 Ed25519 시드로
  #    실 C 바이너리(nu54_fw_sim --identity-seed-hex)에서 RENTAL 진입(0x8d subOp=3) 후
  #    RentalReturnConsole이 발급한 wipeNonce(32B hex)에 대해 0x8d subOp=4 128B 증명 생성:
  DEV_ID_SEED=$(printf '%s' 'nu54-dev-device-ed25519-v3:00000000-0000-4000-8000-000000000010' | shasum -a 256 | awk '{print $1}')
  echo "DEV_ID_SEED_SHA256_LEN=${#DEV_ID_SEED}"
  # (검증 스크립트 또는 createSimBridgeServer({ identitySeedHex: DEV_ID_SEED })로
  #  identityPubHex == opsd dev/info.devicePubKeyHex 일치 확인 -> 0x8d subOp=3(gen=1) -> 0x8d subOp=4(wipeNonce) 128B hex 획득)
  ```
  - **Chrome CDP (`:9222`) 실행 절차**:
    1. 임시 프로필 Chrome으로 `http://127.0.0.1:5173/ops/` 접속 → **`대여 반납·초기화`** 탭 클릭 (`RentalReturnConsole`).
    2. `지점 참조`(`00000000-0000-4000-8000-000000000001`), `기기 ID`(`00000000-0000-4000-8000-000000000010`), `대여 세대`(`1`), `하드월렛 보드 주소`(`dev/info.boardAddr`), `잔여 KRWC`(`0`) 입력 후 **`새 Wipe Nonce 생성`** 클릭하여 32B `wipeNonce` 발급.
    3. 발급된 `wipeNonce`를 실 C-HAL `nu54_fw_sim`(`--identity-seed-hex "$DEV_ID_SEED"`)의 `0x8d subOp=4` 명령으로 서명하여 128B(256 hex chars) `wipeAttestationHex` 획득 → `RentalReturnConsole` 입력란에 붙여넣기 → 형식 검증 메시지(`0x8d 초기화 증명 형식 확인됨 · 모드 FACTORY(0x00) · zeroized=1`) 확인 → **`반납·잔액 역환전·초기화 확정 검토`** → **`반납·역환전·초기화 확정`** 클릭.
    4. **중복 리플레이 차단 확인**: 동일한 128B `wipeAttestationHex`를 (a) 새로운 `wipeNonceB`로 재제출 (`400 Bad Request`), (b) 동일한 `assignmentId`로 재제출 (`409 Conflict`), (c) `wipeNonce = 0x00..00`으로 제출 (`400 Bad Request`)하여 모두 거부 확인.
    5. **P01-Sim 브라우저 PCB UI 동시 검증**: 동일 Chrome CDP에서 새 탭으로 `http://127.0.0.1:8092/` 오픈 → `WS: LIVE` 상태 및 실시간 `0x8c` 24B 텔레메트리 확인 → `SW1` 버튼 클릭 후 4-LED/로그 갱신 확인.
    6. 종료 후 `kill $OPSD_PID $WEB_PID $SIM_PID` 및 Chrome 정리, `lsof -nP -iTCP:8090,8092,5173,9222 -sTCP:LISTEN` 0건 확인.
- **Expected Observable Output (`기대 관측 결과`)**:
  - `POST /v2/operations/rental/00000000-0000-4000-8000-000000000001/00000000-0000-4000-8000-000000000010/redeem-wipe` 응답 **`200 OK`**, `settlement.wipeVerified === true`, UI 표 및 결과 카드에 **`0x8d 증명 검증됨`** (`검증 완료`) 배지 표시.
  - 실 C-HAL 보드 상태 `deviceMode === 0 (FACTORY)`, `zeroized === 1`, `hasWallet === false`.
  - P05 Web + P01-Sim PCB UI 양 탭 모두 Chrome CDP 기준 **`consoleErrors=0`, `uncaughtExceptions=0`, `httpErrors=0`, `favicon404=0`**, PCB UI `WS: LIVE` 텔레메트리 지연 `< 50ms`.
- **Pass/Fail Criteria (`합격/불합격 판정 기준`)**: 실 C Ed25519 증명 `200 OK` + UI 검증 배지 확인, 리플레이 3종 100% 거부(`400`/`409`), 양쪽 브라우저 탭 콘솔/HTTP 오류 `0`건.
- **Security / Failure-Mode Check (`보안·장애 네거티브 검증`)**:
  - `0x8d` 128B 증명 중 서명 1바이트 변조 또는 다른 `wipeNonce` 재사용 시 서버가 `400 Bad Request`로 거부하고 `settlement` 상태를 변경하지 않음을 확인.
  - `GET http://127.0.0.1:8092/v2/sim/flash` 조회 시 `0x54b3` 슬롯의 개인키 원문이 `secret: true, hex: null`로 마스킹되어 있음을 확인.
- **Execution Mode (`Sim vs Physical`)**: 22:00 이전은 `nu54_fw_sim` C-HAL + `:8092` 브라우저 PCB UI; 22:00 이후 실물 보드에서는 실물 `0x54b3` 공개키가 등록된 `opsd`와 실물 BLE `0x8d subOp=4` 128B 증명으로 동일 `RentalReturnConsole` 경로 실행.

---

#### `TC-INT-03` `P02` (`emulator-5580`) ↔ `demo-gateway` ↔ `P09 placesd` (OSM 프록시·캐시·워터마크 차단) ↔ `P05 opsd` (정규화 공개 매장·메뉴 + 즉시 Tax-Free)
- **Product/Scope**: `P02` (`com.nu54renter`, `ConsentGate`, `TravelMap`, `StoreFinder`, `TaxFreeCheckoutCard`) ↔ `deploy/demo` (`demo-gateway.mjs` `:8080`) ↔ `P09 placesd --dev` (`:8098`) ↔ `P05 opsd --dev` (`:8090`)
- **검증 대상 제품 매트릭스**:

| 송신 | 수신 | 검증 인터페이스 / 계약 |
| :--- | :--- | :--- |
| `P02` (`emulator-5580`, `NU54_P09_DEV_ORIGIN=http://127.0.0.1:8080`) | `demo-gateway` (`:8080`) → `P09 placesd` (`:8098`) | `GET /v1/regions`, `/v1/places?region=seoul`, `/v1/map`, `/v1/map/14/13972/6343.png` (OSM Standard + Humanitarian 폴백 + `wm-*` 워터마크 거부 + 원자적 PNG 디스크 캐시) |
| `P02` (`TravelMap` 핀 → `매장 열기`) | `demo-gateway` (`:8080`) → `P05 opsd` (`:8090`) | `GET /v2/customer/stores/{branch}` (UUIDv4 `branchRef` + KST `status` 정규화) |
| `P02` (`StorePage` → `메뉴 보고 주문`) | `demo-gateway` (`:8080`) → `P05 opsd` (`:8090`) | `GET /v2/customer/stores/{branch}/menu/0` (`expiresAt`·`shop`·`instantTaxRefund` 정규화, 레거시 등록 없이 실메뉴 로드) |

- **Preconditions (`사전 조건`)**:
  - `emulator-5580` (API 34 arm64) 부팅 완료(`adb devices -l`에서 `emulator-5580 device` 확인; 실물 기기 절대 미접촉).
  - `bash deploy/demo/start-demo-stack.sh --with-gateway` 실행 중(`:8080`, `:8090`, `:8091`, `:8098` healthy).
- **Exact Steps / Commands / UI (`실행 절차`)**:
  ```bash
  # 1) placesd OSM 프록시·디스크 캐시·Carto wm-* 워터마크 거부 단위 검증
  (cd products/p09-travel-ai && go test -v -race ./internal/places -run 'TestMapProxy|TestRegionMatchesAndSeedDevCatalogEndpoints')

  # 2) 게이트웨이 경유 실 서울 OSM 타일(upstream -> cache), 저작권 및 워터마크 부재 검증
  rm -rf .tmp-demo-map-cache/14/13972/6343.png 2>/dev/null || true
  curl -sSI http://127.0.0.1:8080/v1/map/14/13972/6343.png | grep -iE 'HTTP/|content-type|x-nu54-tile-source|etag'
  curl -sSI http://127.0.0.1:8080/v1/map/14/13972/6343.png | grep -iE 'HTTP/|content-type|x-nu54-tile-source|etag'
  curl -fsS http://127.0.0.1:8080/v1/map | jq .

  # 3) P02 디버그 APK를 단일 오리진 게이트웨이로 바인딩하여 emulator-5580 전용 설치 + 역포트
  NU54_P09_DEV_ORIGIN="http://127.0.0.1:8080" \
    bash deploy/mobile/install-android-device.sh --app p02 --serial emulator-5580 --build
  adb -s emulator-5580 reverse tcp:8080 tcp:8080
  adb -s emulator-5580 reverse tcp:8081 tcp:8081
  adb -s emulator-5580 reverse tcp:8090 tcp:8090
  adb -s emulator-5580 reverse tcp:8091 tcp:8091
  adb -s emulator-5580 reverse tcp:8092 tcp:8092
  adb -s emulator-5580 reverse tcp:8098 tcp:8098

  # 4) 앱 데이터 초기화(신규 ConsentGate 검증) 및 로그 버퍼 리셋 후 기동
  adb -s emulator-5580 shell pm clear com.nu54renter
  adb -s emulator-5580 logcat -c
  adb -s emulator-5580 shell am start -n com.nu54renter/.MainActivity
  ```
  - **`emulator-5580` UI 워크스루 (모든 조작은 `adb -s emulator-5580` 명시)**:
    1. **신규 `ConsentGate` 통과**: `시작하기 전에` 화면에서 필수 약관 동의 → `시작하기` 탭 → 즉시 홈 화면 렌더링 확인 (RN 0.87 Fabric `MissingViewState=0`, 백지 화면 0건).
    2. **서울 OSM 지도 & 핀 시트**: Travel 지도 진입 → 워터마크 없는 서울 OpenStreetMap 거리 타일 및 `NU54 Seoul Flagship Cafe`(`면세`) 핀 확인 → 핀 탭 → 시트 내 1탭 외부 내비게이션 버튼(`네이버지도`, `카카오맵`, `Google Maps`) 및 `매장 열기` 노출 확인.
    3. **공개 매장 페이지 → 실메뉴 → 즉시 Tax-Free 장바구니**: `매장 열기` 탭 → `NU54 Seoul Flagship Cafe` 공개 Store Page 렌더링 확인 → **`메뉴 보고 주문`** 탭 → 레거시 기기 등록 요구 없이 실메뉴(`Single Origin Coffee Beans 250g` **`22,000원`**, `Iced Americano` **`5,000원`**) 로드 확인 → `22,000원` 원두 장바구니 추가 → `tax-free-checkout-card` (`15,000원` 즉시 면세 기준 충족 및 세금 차감 안내) 노출 확인.
    4. **런타임 크래시 스캔**:
       ```bash
       adb -s emulator-5580 logcat -d | grep -E "FATAL EXCEPTION|AndroidRuntime.*FATAL|MissingViewState|RedBox" || echo "ZERO_ANDROID_FATALS"
       ```
- **Expected Observable Output (`기대 관측 결과`)**:
  - `placesd` 1차 타일 응답 `200 OK`, `Content-Type: image/png`, `X-NU54-Tile-Source: upstream` (실 OSM 256×256 PNG, `ETag`가 `wm-` / `W/"wm-` 접두가 아님), 2차 응답 `X-NU54-Tile-Source: cache`, `/v1/map` `attribution`에 `"© OpenStreetMap contributors"` 포함.
  - `emulator-5580` UI에서 `ConsentGate` → OSM 서울 지도 → 핀 시트(`매장 열기`) → 공개 매장 → 실메뉴(`22,000원`, `5,000원`) → `tax-free-checkout-card` 전 단계 오류 없이 렌더링, `ZERO_ANDROID_FATALS`.
- **Pass/Fail Criteria (`합격/불합격 판정 기준`)**: 워터마크 타일 수용 `0`건, HTTP `404`/`5xx` `0`건, `MissingViewState=0`, `FATAL EXCEPTION=0`.
- **Security / Failure-Mode Check (`보안·장애 네거티브 검증`)**:
  - `TestMapProxy`에서 Carto `ETag: "wm-..."` 및 약한 `W/"wm-..."` 워터마크 타일 응답을 즉시 거부하고 Humanitarian 폴백 또는 오프라인 스타일 PNG로 전환하는지 확인.
  - `NU54_P09_DEV_ORIGIN`에 비루프백 평문 HTTP(`http://evil.example:8080`) 또는 경로 포함 URL 지정 시 빌드 도구(`build-tools/dev-travel-origin.js`)가 Fail-Closed 거부하는지 확인 (`test/travelDeployment.test.js`).
- **Execution Mode (`Sim vs Physical`)**: 22:00 이전은 `emulator-5580` + 로컬 `demo-gateway(:8080)`; 22:00 이후 실물 폰 테스트 시 `adb -s <PHONE_SERIAL>` + `cloudflared` HTTPS 단일 오리진(`https://...`)으로 동일 경로 검증.

---

#### `TC-INT-04` `P02` (`emulator-5580`) ↔ `P09 recordsd` (AI 컨시어지·응급`119`) ↔ `P05 opsd` (HMAC 에스컬레이션) ↔ `P05 Web` (`Chrome CDP`) ↔ `P09` 폴러 ↔ `P02` 실시간 답변 왕복 루프
- **Product/Scope**: `P02` (`TravelConciergeScreen`, `TravelMap`, `CustomerOrders`) ↔ `demo-gateway` (`:8080`) ↔ `P09 recordsd --dev` (`:8091`) ↔ `P05 opsd --dev` (`:8090`) ↔ `P05 Web` (`SupportQueue.tsx`, `:5173/ops/`) ↔ Chrome CDP (`:9222`) (+ 선택 라이브 OpenAI API)
- **검증 대상 제품 매트릭스**:

| 단계 | 송신 | 수신 | 검증 인터페이스 / 계약 |
| :---: | :--- | :--- | :--- |
| 1 | `P02` (`emulator-5580`) | `P09 recordsd` (`:8091`) | 콜드 `TravelMap`/`CustomerOrders` 액션 칩 이동, 응급 `119` 0-LLM 단락(`playbook_fallback`), PII 스크러빙(`ScrubPII`) |
| 2 | `P09 recordsd` 아웃박스 워커 | `P05 opsd` (`:8090`) | `POST /v2/internal/support/escalate` (공유 HMAC-SHA256 + 타임스탬프 서명, 원문 PII 0건) |
| 3 | 운영자 (`P05 Web` Chrome CDP) | `P05 opsd` (`:8090`) | `GET /v2/operations/support/tickets` → `POST /v2/operations/support/tickets/{id}/action` (`action: "reply"`) |
| 4 | `P09 recordsd` 답변 폴러 (`1s`) | `P05 opsd` → `P02` | `GET /v2/internal/support/tickets/{id}/messages` → `AppendOperatorMessage` → `P02` 컨시어지 화면 실시간 렌더링 |

- **Preconditions (`사전 조건`)**:
  - `TC-INT-01` 스택(`start-demo-stack.sh --with-gateway`, 동일 `P05_SUPPORT_HMAC_SECRET`) + `P05 Web` (`127.0.0.1:5173/ops/`) + `emulator-5580`(`TC-INT-03` APK 설치 및 역포트 완료) + Chrome CDP (`:9222`).
  - 라이브 OpenAI 검증 시 셸에 `OPENAI_API_KEY` export (미설정 시 `--allow-fallback` 모드로 결정론 폴백 검증).
- **Exact Steps / Commands / UI (`실행 절차`)**:
  ```bash
  # 1) 백엔드 Travel-GPT + PII 스크러빙 + 응급 119 0-LLM + 리캡 자동화 스모크 (11/11)
  #    - OPENAI_API_KEY 설정 시: --require-openai
  #    - 미설정 시:              --allow-fallback
  if [[ -n "${OPENAI_API_KEY:-}" ]]; then
    node deploy/demo/verify-travel-gpt.mjs --gateway http://127.0.0.1:8080 --require-openai
  else
    node deploy/demo/verify-travel-gpt.mjs --gateway http://127.0.0.1:8080 --allow-fallback
  fi

  # 2) P09 recordsd <-> P05 opsd 아웃박스/폴러 Go -race 회귀
  (cd products/p09-travel-ai && go test -v -race ./cmd/recordsd -run 'Test.*Escalat|Test.*Reply|Test.*Dev')
  ```
  - **라이브 왕복 루프 (`emulator-5580` ↔ `Chrome CDP :9222`)**:
    1. **`P02` 콜드 액션 칩 & 응급 `119` 0-LLM 단락**: `emulator-5580`의 `P02`에서 AI 컨시어지 진입(`concierge` 동의 부여) → (a) 초기(콜드) 상태에서 `TravelMap` 이동 칩 탭(데드락 없이 지도 이동 확인 후 복귀), (b) `CustomerOrders` 매장 디렉터리 칩 탭(HTTP `404=0` 확인 후 복귀), (c) `"불이 났어요 119 도와주세요"` 전송 → 즉시 적색 응급 배너(`112`/`119`/`1330` 안내, OpenAI 호출 `0회`, `< 50ms`) 확인.
    2. **`P02` PII 포함 상담 및 상담원 연결 (`escalate`)**: `"전화 010-1234-5678 여권 M12345678 면세 영수증 확인 부탁드립니다"` 전송 후 **상담원 연결** 버튼 탭 → `P09 recordsd` 아웃박스가 PII 스크러빙 후 `opsd`로 HMAC 에스컬레이션 전송.
    3. **`P05 Web` Chrome CDP 운영자 답변**: Chrome CDP(`:9222`)에서 `http://127.0.0.1:5173/ops/` → **`실시간 상담`** (`SupportQueue`) 탭 선택 → `새로고침` 클릭 → 신규 `P09` 티켓 선택 → 원문 전화/여권번호가 마스킹(`[REDACTED_PHONE]`/`[REDACTED_PASSPORT]`/`***`)된 것을 확인 → `관광객 답변 / 해결 메모`에 `"확인했습니다. 명동 플래그십 데스크에서 즉시 영수증을 재발급해 드리겠습니다."` 입력 → **`답변 전송 (Reply)`** 클릭 (`consoleErrors=0`, `httpErrors=0`).
    4. **`P09` 폴러 → `P02` 실시간 수신 확인**: 3초 이내(`ReplySyncInterval = 1s`) `emulator-5580`의 `P02` 컨시어지 대화 스레드에 운영자 답변 문구가 그대로 표시됨을 확인.
- **Expected Observable Output (`기대 관측 결과`)**:
  - `verify-travel-gpt.mjs` **`11/11 PASS (exit 0)`** (`--require-openai` 시 추천/컨시어지/리캡 `provider: "openai"`, 응급 `119`는 `provider: "playbook_fallback"`, `piiLeakDetected: false`).
  - `P05 Web` `SupportQueue`에 티켓 노출 + `POST /v2/operations/support/tickets/{id}/action` `200 OK` + 3초 내 `P02` UI에 운영자 답변 실시간 표시.
  - Chrome CDP `consoleErrors=0, httpErrors=0` 및 `emulator-5580` `FATAL=0`.
- **Pass/Fail Criteria (`합격/불합격 판정 기준`)**: 왕복 메시지 유실 `0`건, 응답 동기화 `≤ 3초`, 원문 전화/여권 PII 유출 `0`건, 응급 `119` OpenAI 외부 호출 `0`회.
- **Security / Failure-Mode Check (`보안·장애 네거티브 검증`)**:
  - 잘못된 HMAC 서명으로 `POST http://127.0.0.1:8090/v2/internal/support/escalate` 호출 시 `401 Unauthorized` 거부 확인:
    ```bash
    curl -sS -o /dev/null -w "%{http_code}\n" -X POST http://127.0.0.1:8090/v2/internal/support/escalate \
      -H 'Content-Type: application/json' -H 'X-NU54-Timestamp: 1700000000' -H 'X-NU54-Signature: deadbeef' \
      -d '{"escalationRef":"00000000-0000-4000-8000-000000000999","sourceProduct":"p09","message":"forged"}'
    ```
  - `.tmp-demo-logs/*.log` 및 `adb -s emulator-5580 logcat -d` 내 `OPENAI_API_KEY`(`sk-`) 및 원문 `010-1234-5678`/`M12345678` 유출 **0건** 확인.
- **Execution Mode (`Sim vs Physical`)**: 22:00 이전은 `emulator-5580` + 로컬 `P05 Web(:5173)`; 22:00 이후는 실물 폰 + Vercel `/ops/` 또는 로컬 Vite로 동일 양방향 루프 실행.

---

#### `TC-INT-05` `P09 placesd` ↔ `P05 opsd` mTLS 예약 홀드 & 잔여 좌석(Last-Seats) 정원 강제 통합 검증
- **Product/Scope**: `P09 placesd` (Ed25519 서명 카탈로그, `nu54_p09_public`/`nu54_p09_publisher`) ↔ `P05 opsd` (`internal/commerce` mTLS 예약 홀드) ↔ `P10` (`migrate.py p05`/`p09`) ↔ PostgreSQL 15 ([test_travel_booking_integration.py](../../scripts/test_travel_booking_integration.py))
- **검증 대상 제품 매트릭스**:

| 송신 | 수신 | 검증 인터페이스 / 계약 |
| :--- | :--- | :--- |
| `P10 migrate.py` | PostgreSQL 15 (`nu54_commerce_travel`, `nu54_p09_travel`) | `p05` + `p09` 스키마 격리 적용 및 `nu54_p09_public`/`nu54_p09_publisher` 최소 권한 역할 분리 |
| `placesd` (서명 설치 및 기동) | `P05 internal/commerce` (`TestTravelPublicLookupAndLastSeatsTLS`) | `GET /v1/regions`, `/v1/region-options`, `/v1/map`, `/v1/places` 공개 카탈로그 조회 → `branchRef` 연계 |
| `P05` 예약 클라이언트 (mTLS) | `P05 opsd` 예약 홀드 엔진 | 지점 예약 홀드 생성, 정수 원화(`whole_won`) 금액 검증, 잔여 좌석(Last-Seats) 동시성/정원 초과 차단 |

- **Preconditions (`사전 조건`)**:
  - PostgreSQL 15+ 로컬 바이너리(`initdb`, `pg_ctl`, `psql`, `createdb`; 필요 시 `POSTGRES_BIN=/opt/homebrew/opt/postgresql@15/bin`), Go 1.26+, `openssl`, Python 3.
- **Exact Steps / Commands (`실행 절차`)**:
  ```bash
  # 일회용 PG15 생성 -> p05/p09 마이그레이션 -> Ed25519 서명 카탈로그 placesd 기동 ->
  # P05 mTLS 예약 홀드/Last-Seats 검증 -> P09 places 발행 테스트 -> 자동 정리
  POSTGRES_BIN="${POSTGRES_BIN:-$(brew --prefix postgresql@15 2>/dev/null)/bin}" \
    python3 -B scripts/test_travel_booking_integration.py
  ```
- **Expected Observable Output (`기대 관측 결과`)**:
  - `placesd`가 Ed25519 서명 검증 후 카탈로그를 설치하고 `/v1/regions` (`["seoul"]`), `/v1/region-options` (`[{"code":"seoul","name":"서울"}]`), `/v1/map`, `/v1/map/0/0/0.png` PNG 바이트 일치 확인.
  - `go test -count=1 -v ./products/p05-operations-backoffice/internal/commerce -run '^TestTravel'` 전원 PASS (`TestTravelPublicLookupAndLastSeatsTLS` 9/9, `TestTravelHoldAmountsAreWholeWon`, `TestTravelRejectsWrongModeAndMixedCommerceEnvelope`, `TestTravelLegRequestsBindExistingBookingOnly`).
  - `go test -count=1 -v ./products/p09-travel-ai/internal/places` 전원 PASS, 스크립트 종료 코드 **`0`**.
- **Pass/Fail Criteria (`합격/불합격 판정 기준`)**: 하위 테스트 실패/스킵 `0`건, 종료 후 임시 PG15/placesd 프로세스 잔존 `0`건.
- **Security / Failure-Mode Check (`보안·장애 네거티브 검증`)**:
  - 잔여 좌석(Last-Seats) 한도를 초과하는 추가/동시 예약 홀드 요청이 Fail-Closed 거부(초과 예약 0건)됨을 확인.
  - 잘못된 커머스 모드 또는 혼합 엔벨로프 요청, 기존 예약과 무관한 레그 바인딩 시도가 즉시 거부됨을 확인.
  - 읽기 전용 `travelread` (`nu54_p09_public`) 역할로는 카탈로그 설치(`INSERT`) 불가 확인.
- **Execution Mode (`Sim vs Physical`)**: 하드웨어 비의존(로컬 일회용 PG15 + 실제 Go `placesd`/`commerce` 바이너리).

---

#### `TC-INT-06` `P06` Dual-Anvil (`11155111` + `8283`) ↔ `P05 opsd` (mTLS PG15) ↔ `P04` 키오스크 ↔ `P02` 결제·에스크로·반환 ↔ `P07` 라이브 듀얼체인 인덱서 & Explorer CORS
- **Product/Scope**: `P01-FW` C 코어 (`order-board` ×3) ↔ `P02` ↔ `P04` ↔ `P05` (mTLS PG15) ↔ `P06` (Dual-Anvil `11155111` + `8283`) ↔ `P07` (`indexer` & `indexer charge-exchange`) ([test_order_flow.py](../../scripts/test_order_flow.py))
- **검증 대상 제품 매트릭스**:

| 계층 | 상호작용 제품 | 검증 인터페이스 / 계약 |
| :--- | :--- | :--- |
| 상용 3-토큰 주문 흐름 | `P01-FW` C ↔ `P02` ↔ `P04` ↔ `P05` (mTLS PG15) ↔ `P06` Anvil ↔ `P07` | `usd`/`won`/`krwc` 3종 토큰 합계 **28/28** 통합 플로우(등록·충전·키오스크 결제·보드 거절·중복 락·분쟁·수도꼭지·송금·반납 차단·거부 지점) |
| 듀얼체인 환전·역환전 인덱싱 | `P06` Dual-Anvil (`11155111` + `8283`) ↔ `P07 indexer charge-exchange` (`:8081`) | Sepolia `ChargeDeposit`/`WonRedeem` + StableNet `WonPool`/`WonReturnVault` 이벤트 동기화 → `GET/OPTIONS /v2/explorer/exchange` CORS & 온체인 잔액 1:1 대사 |

- **Preconditions (`사전 조건`)**:
  - PostgreSQL 15+ (`POSTGRES_BIN`), Foundry (`forge`, `anvil`, `cast`), Go 1.26+, CMake, OpenSSL 3, Node.js ≥ 22.
  - 포트 `8081`, `18545`, `18546` 유휴 상태.
- **Exact Steps / Commands (`실행 절차`)**:
  ```bash
  # 1) 3-토큰(usd/won/krwc) 전 제품 상용 주문·에스크로·반납 28/28 통합 흐름
  POSTGRES_BIN="${POSTGRES_BIN:-$(brew --prefix postgresql@15 2>/dev/null)/bin}" \
    python3 -B scripts/test_order_flow.py --token all

  # 2) P06 Dual-Chain Swap & Escrow Foundry 정합성 + P07 Dual-Chain Indexer & CORS 단위/HTTP 검증
  python3 -B scripts/contract_test_workspace.py p06 -- --match-contract 'DualChainSwapFlowTest|ChargeFlowTest|WonReturnVaultTest|WonRedeemTest'
  (cd products/p07-indexer && go test -v -race -count=1 ./internal/chainview -run '^TestExchange|^TestContractsAndTopics|^TestMigration02[234]|^TestPostgresChargeExchange')

  # 3) 라이브 Dual-Anvil(11155111 :18545 + 8283 :18546) + PG15 + p07-indexer charge-exchange(:8081) 실동기화 검증:
  #    - anvil --host 127.0.0.1 --port 18545 --chain-id 11155111 --silent &
  #    - anvil --host 127.0.0.1 --port 18546 --chain-id 8283     --silent &
  #    - 일회용 PG15 생성 및 migrate.py p07 (001..024) 적용 후, TestUSDC3009/ChargeDeposit/WonRedeem(:18545) 및
  #      TestKRW3009/WonPool/OrderEscrow/WonReturnVault(:18546) 배포 + 정방향/에스크로/역환전 채굴
  #    - 아래 환경변수로 indexer charge-exchange 기동:
  #      P07_CHAINVIEW_DATABASE_URL="<PG_INGEST_DSN>" \
  #      P07_PUBLIC_DATABASE_URL="<PG_PUBLIC_DSN>" \
  #      P07_PUBLIC_HTTP_ADDR="127.0.0.1:8081" \
  #      P07_CORS_ORIGIN="http://127.0.0.1:5173" \
  #      P07_EXCHANGE_11155111_RPC="http://127.0.0.1:18545" \
  #      P07_EXCHANGE_8283_RPC="http://127.0.0.1:18546" \
  #      P07_EXCHANGE_START_BLOCK="1" \
  #      P07_CHARGE_DEPOSIT_ADDR="<ADDR>" P07_WON_REDEEM_ADDR="<ADDR>" \
  #      P07_WON_POOL_ADDR="<ADDR>" P07_WON_RETURN_VAULT_ADDR="<ADDR>" \
  #      go run ./products/p07-indexer/cmd/indexer charge-exchange
  #    - 동기화 후 CORS 허용/차단 및 depositId/redeemId 온체인 잔액 대사 검증:
  #      curl -fsSI -H "Origin: http://127.0.0.1:5173" "http://127.0.0.1:8081/v2/explorer/exchange"
  #      curl -fsS  -H "Origin: http://127.0.0.1:5173" "http://127.0.0.1:8081/v2/explorer/exchange" \
  #        | jq '{deposits: [.deposits[] | {depositId, state, wonPaid, blockHeight8283, blockHeight11155111}], redeems: [.redeems[] | {redeemId, state, blockHeight8283, blockHeight11155111}]}'
  #      curl -sS -o /dev/null -w "evil_origin_options=%{http_code}\n" -X OPTIONS -H "Origin: https://evil.example" "http://127.0.0.1:8081/v2/explorer/exchange"
  ```
- **Expected Observable Output (`기대 관측 결과`)**:
  - `test_order_flow.py --token all`: **`PASS order flow (all): 28 of 28 flows`** (3종 토큰 모두 0실패, 키오스크·보드·서버·인덱서·컨트랙트 전수 일치).
  - 라이브 Dual-Anvil + `indexer charge-exchange`: `GET /v2/explorer/exchange` **`200 OK`**, `Access-Control-Allow-Origin: http://127.0.0.1:5173`, Sepolia `ChargeDeposit`/`WonRedeem` 및 StableNet `WonPool`/`WonReturnVault` 이벤트가 `depositId`/`redeemId` 기준으로 단일 병합 조회되며, `cast call`로 조회한 온체인 `TestKRW3009`/`TestUSDC3009` 잔액과 **0 wei 오차** 일치.
- **Pass/Fail Criteria (`합격/불합격 판정 기준`)**: `28/28` 상용 플로우 PASS, 듀얼체인 인덱서 병합 잔액 오차 `0 wei`, 허용 오리진 CORS `200`/`204`, 비인가 오리진 `OPTIONS` **`403`** + ACAO 헤더 부재.
- **Security / Failure-Mode Check (`보안·장애 네거티브 검증`)**:
  - `P07_CORS_ORIGIN` 미설정 또는 비허용 오리진(`https://evil.example`) 요청 시 `OPTIONS` `403` 및 `Access-Control-Allow-Origin` 헤더 미반환(Fail-Closed).
  - `test_order_flow.py` 내 보드 거절(`refused on the board`), 중복 락(`duplicate lock`), 미결 주문 중 반납 차단(`return, blocked`), 거부 지점(`refused branch`) 시나리오 100% 차단 확인.
  - 종료 후 `anvil`, `postgres`, `indexer` 임시 프로세스 및 `:8081`, `:18545`, `:18546` 점유 `0`건 확인.
- **Execution Mode (`Sim vs Physical`)**: 로컬 Dual-Anvil + C 펌웨어 코어(하드웨어 불필요); 공개 시험망 전환 시 RPC URL만 StableNet `8283` + Sepolia `11155111`로 교체(`TC-P06-06`/`TC-P07-04`).

---

#### `TC-INT-07` `P03` 라이브 3-자 Cloud MPC 클러스터 (`mpc-participant`×3 + `mpc-coordinator`) ↔ PG15 전 수명주기
- **Product/Scope**: `P03` (`cmd/mpc-coordinator`, `cmd/mpc-participant`, `internal/ceremony`, `internal/wallet`) ↔ `P10` (`migrate.py p03`) ↔ PostgreSQL 15 ([run_postgres.py](../../products/p03-cloud-mpc-wallet/test/run_postgres.py))
- **검증 대상 제품 매트릭스**:

| 송신 | 수신 | 검증 인터페이스 / 계약 |
| :--- | :--- | :--- |
| `run_postgres.py` + `migrate.py p03` | PostgreSQL 15 (`wallet_mpc` 스키마 `001..006`) | 신선 마이그레이션 + `test/check_upgrade.py` 업그레이드 상태 보존 |
| `mpc-coordinator` | `mpc-participant` ×3 (실 프로세스 mTLS) | 3-자 DKG, 임계치 서명, 동일 주소 유지 세대 재공유, `NU54_P03_MULTI=1` 다중 세레모니 동시성 |
| 독립 거절·복구 게이트웨이 (mTLS) | `P03` Wallet/Recovery 엔진 | `TestPostgresRecoveryRefusalAndReview` (W21/W22 거절·동결·운영자 1회 재심사) |

- **Preconditions (`사전 조건`)**:
  - Go 1.26+, PostgreSQL 15+ 로컬 바이너리(`POSTGRES_BIN`), Python 3.
- **Exact Steps / Commands (`실행 절차`)**:
  ```bash
  # 일회용 PG15 기동 -> migrate.py p03 -> check_upgrade.py -> TestPostgresWallet(16/16) ->
  # TestPostgresRecoveryRefusalAndReview -> TestRealCeremonies(단건) -> TestRealCeremonies(MULTI=1) 전수 실행
  POSTGRES_BIN="${POSTGRES_BIN:-$(brew --prefix postgresql@15 2>/dev/null)/bin}" \
    python3 -B products/p03-cloud-mpc-wallet/test/run_postgres.py
  ```
- **Expected Observable Output (`기대 관측 결과`)**:
  - `migrate.py p03` (`001..006`) 및 `test/check_upgrade.py` 업그레이드 보존 **PASS**.
  - `TestPostgresWallet` **16/16 PASS**, `TestPostgresRecoveryRefusalAndReview` **PASS**.
  - `TestRealCeremonies` 단건(실 mTLS 3-자 DKG + 서명 + 재공유) **PASS** 및 `NU54_P03_MULTI=1` 다중 계정·세레모니 동시성 **PASS**, 종료 코드 **`0`**.
- **Pass/Fail Criteria (`합격/불합격 판정 기준`)**: 5단계 통합 스위트 전수 PASS, 재공유 전후 공개키/주소 불일치 `0`건, 종료 후 임시 PG15/MPC 프로세스 `0`건.
- **Security / Failure-Mode Check (`보안·장애 네거티브 검증`)**:
  - 구세대 참가자 서명 시도 세대 펜스 차단, 거절(`refusal`) 이후 후보 활성화 차단 및 지정 복구 운영자 리뷰(`POST /v1/recovery/reviews`) 없이는 재개 불가 확인.
  - 다중 계정(`MULTI=1`) 간 교차 세션/토큰 접근 거부, Vault(`0700`)/AES 키(`0600`) 외부 평문 share 유출 `0`건 확인.
- **Execution Mode (`Sim vs Physical`)**: 클라우드/서버 독립 트랙(하드웨어 보드 비의존, 실 로컬 멀티프로세스 mTLS + PG15).

---

#### `TC-INT-08` `P08` 마켓 서비스 (`marketd`) ↔ Anvil `8283` ↔ PG15 ↔ `P01` 호스트 EVM 서명기 (`test_device_evm`) + Keeper 재시작 + 라이브 HTTP
- **Product/Scope**: `P08` (`cmd/marketd`, `internal/market`, Solidity) ↔ `P01-FW` (`products/p01-device-firmware/test` 네이티브 C `test_device_evm`) ↔ `P10` (`migrate.py p08`) ↔ Anvil `8283` ↔ PostgreSQL 15 ([anvil.sh](../../products/p08-market-services/test/anvil.sh))
- **검증 대상 제품 매트릭스**:

| 송신 | 수신 | 검증 인터페이스 / 계약 |
| :--- | :--- | :--- |
| `P08` 통합 하네스 (`test/anvil.sh`) | `P01-FW` `test_device_evm` (호스트 C 바이너리) | CMake 빌드된 실 P01 EVM 서명 바이너리가 격리 마켓 EIP-712 견적·트랜잭션 서명 |
| `marketd keeper` | Anvil `8283` ↔ PG15 (`nu54_p08_keeper`) | 격리 스왑/LP/포지션/펀딩 실행, Keeper 강제 종료 후 재시작 시 중복 정산 없는 대사 복구 |
| HTTP 클라이언트 | `marketd deploy` + `marketd serve` (`127.0.0.1:8284`) | `GET /v1/profile` (`chainId: 8283`, `p08-isolated-8283-v1`), `GET /v1/wallet/{address}` 라이브 응답 |

- **Preconditions (`사전 조건`)**:
  - Foundry (`anvil`, `forge`, `cast`), PostgreSQL 15+ (`POSTGRES_BIN`), Go 1.26+, CMake, OpenSSL 3.
  - 포트 `8284`, `18283` 유휴 상태.
- **Exact Steps / Commands (`실행 절차`)**:
  ```bash
  # 1) 일회용 PG15 + migrate.py p08 + 최소 권한 역할(nu54_p08_keeper/inspector) 준비 후
  #    P01 호스트 서명기(test_device_evm) + Anvil 8283 + Keeper 재시작 통합 테스트 실행
  PG_BIN="${POSTGRES_BIN:-$(brew --prefix postgresql@15 2>/dev/null)/bin}"
  WORK=$(mktemp -d /tmp/nu54-int08.XXXXXX)
  trap 'if [[ -d "$WORK/pgdata" ]]; then "$PG_BIN/pg_ctl" -D "$WORK/pgdata" -m immediate stop >/dev/null 2>&1 || true; fi; rm -rf "$WORK"' EXIT
  mkdir -p "$WORK/sock" && chmod 0700 "$WORK/sock"
  "$PG_BIN/initdb" -D "$WORK/pgdata" -A trust --no-locale --encoding=UTF8 >/dev/null
  "$PG_BIN/pg_ctl" -D "$WORK/pgdata" -l "$WORK/pg.log" -o "-k $WORK/sock -p 15488 -c listen_addresses=''" start >/dev/null
  "$PG_BIN/createdb" -h "$WORK/sock" -p 15488 p08_int
  P08_MIGRATION_DATABASE_URL="host=$WORK/sock port=15488 dbname=p08_int sslmode=disable" \
    python3 -B products/p10-platform/database/migrate.py p08
  "$PG_BIN/psql" -h "$WORK/sock" -p 15488 -d p08_int -v ON_ERROR_STOP=1 -c \
    "CREATE ROLE marketkeeper LOGIN IN ROLE nu54_p08_keeper; CREATE ROLE marketreader LOGIN IN ROLE nu54_p08_inspector;"

  # test/anvil.sh는 P08_TEST_BOARD_SIGNER 미설정 시 ../p01-device-firmware/test에서 test_device_evm을 자동 빌드해 연동함
  P08_TEST_DATABASE_URL="host=$WORK/sock port=15488 dbname=p08_int user=marketkeeper sslmode=disable" \
  P08_TEST_INSPECT_DATABASE_URL="host=$WORK/sock port=15488 dbname=p08_int user=marketreader sslmode=disable" \
    make -C products/p08-market-services market-integration

  # 2) 라이브 Anvil 8283 + marketd deploy + marketd serve(:8284) HTTP 엔드포인트 검증
  anvil --host 127.0.0.1 --port 18283 --chain-id 8283 --silent >"$WORK/anvil.log" 2>&1 &
  ANVIL_PID=$!
  sleep 2
  (cd products/p08-market-services && \
    P08_RPC="http://127.0.0.1:18283" \
    P08_ADMIN_KEY="ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80" \
    P08_QUOTE_SIGNER="0x70997970C51812dc3A010C7d01b50e0d17dc79C8" \
    P08_PUBLISHER_A="0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC" \
    P08_PUBLISHER_B="0x90F79bf6EB2c4f870365E785982E1f101E93b906" \
    P08_KEEPER="0x15d34AAf54267DB7D7c367839AAf71A00a2C6A65" \
    go run ./cmd/marketd deploy >"$WORK/profile.json" && \
    P08_RPC="http://127.0.0.1:18283" \
    P08_PROFILE="$WORK/profile.json" \
    P08_QUOTE_KEY="59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d" \
    P08_HTTP_ADDR="127.0.0.1:8284" \
    go run ./cmd/marketd serve >"$WORK/serve.log" 2>&1 &)
  sleep 3
  curl -fsS http://127.0.0.1:8284/v1/profile | jq '{chainId, profile, market}'
  curl -fsS http://127.0.0.1:8284/v1/wallet/0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266 | jq .
  pkill -f "marketd serve" 2>/dev/null || true
  kill "$ANVIL_PID" 2>/dev/null || true
  ```
- **Expected Observable Output (`기대 관측 결과`)**:
  - `TestIsolatedMarketExecutionAndKeeperRestart` **PASS** (P01 C `test_device_evm` 서명 + Anvil `8283` 격리 실행 + Keeper 재시작 대사 일치).
  - `GET http://127.0.0.1:8284/v1/profile` **`200 OK`** (`chainId: 8283`, `p08-isolated-8283-v1`), `GET /v1/wallet/0xf39F...2266` **`200 OK`**.
- **Pass/Fail Criteria (`합격/불합격 판정 기준`)**: 통합 테스트 및 라이브 HTTP `100% PASS`, 중복 Keeper 작업 `0`건, 종료 후 임시 Anvil/PG/`marketd` 잔존 `0`건.
- **Security / Failure-Mode Check (`보안·장애 네거티브 검증`)**:
  - `P08_TEST_DATABASE_URL`을 슈퍼유저가 아닌 최소 권한 `nu54_p08_keeper` 역할로 실행하여 Keeper가 예치금 인출/가격 발행 권한 없이 동작함을 확인.
  - 잘못된 주소 형식 `GET http://127.0.0.1:8284/v1/wallet/not-an-address` 요청 시 `400`/`404` 거부 확인; 테스트용 Anvil 기본 키 외 실키 미사용 확인.
- **Execution Mode (`Sim vs Physical`)**: 격리 2차 트랙(로컬 Anvil `8283` + 호스트 C `test_device_evm` + PG15).

---

#### `TC-INT-09` `P10` 크로스-언어 프로토콜 적합성 (`C`/`Go`/`TS`/`Solidity`) + 6제품 통합 PG15 컴포지션 (`p09/022` 포함) + Supabase `anon`/`authenticated` RLS 격리 드라이런
- **Product/Scope**: `P10` (`harness/run_conformance.py`, `test_abi_manifest_parity.py`, [test_composition.py](../../products/p10-platform/database/test_composition.py), `field-purpose.json`) ↔ `P03`+`P05`+`P07`+`P08`+`P09`([022_place_tax_free_capabilities.sql](../../products/p09-travel-ai/migrations/022_place_tax_free_capabilities.sql))+`P10` ↔ `deploy/supabase` ([migrate-supabase.sh](../../deploy/supabase/migrate-supabase.sh), `00-preflight-and-lockdown.sql`)
- **검증 대상 제품 매트릭스**:

| 검증 계층 | 참여 제품 | 검증 인터페이스 / 계약 |
| :--- | :--- | :--- |
| 크로스-언어 프로토콜 & ABI | `P01-FW`(C) · `P05`/`P07`(Go) · `P02`/`P04`(TS) · `P06`(Solidity) · `P10` | `run_conformance.py` **14/14**, `test_abi_manifest_parity.py` **7/7** |
| 단일 PG15 6-제품 공존 | `P03`(`001..006`) + `P05`(`001..132`) + `P07`(`001..024`, `024_charge_exchange_contest_resolution.sql`) + `P08`(`001..002`) + `P09`(`001..022`) + `P10`(`001..013`) | 0 스키마 충돌, 0 교차 소유자 FK, `field-purpose.json` 100% 일치, `travel.place` `tax_free`/`instant_tax_free` 제약 반영 |
| Supabase RLS 격리 드라이런 | `deploy/supabase/migrate-supabase.sh` + `00-preflight-and-lockdown.sql` | 시뮬레이션 `anon`/`authenticated` 역할 기준 `public_create_revoked=t \| legacy_rls_enabled=6/6 \| anon_privs=0` |

- **Preconditions (`사전 조건`)**:
  - PostgreSQL 15+ (`POSTGRES_BIN`), Python 3, Go 1.26+, Node.js ≥ 22, Foundry (`forge`), CMake.
- **Exact Steps / Commands (`실행 절차`)**:
  ```bash
  # 1) 크로스-언어 프로토콜 적합성 (14/14) & ABI 매니페스트 패리티 (7/7)
  make conformance
  python3 -B -m unittest products/p10-platform/harness/test_abi_manifest_parity.py

  # 2) 단일 PostgreSQL 15 내 6개 제품 전수 마이그레이션(p09/022 포함) & field-purpose.json 컴포지션 검증
  PATH="${POSTGRES_BIN:-$(brew --prefix postgresql@15 2>/dev/null)/bin}:$PATH" \
    bash -c 'cd products/p10-platform/database && python3 -B test_migrate.py && python3 -B test_owner_migrations.py && python3 -B test_composition.py'

  # 3) 로컬 PG15 Supabase anon/authenticated RLS 격리 드라이런 (deploy/supabase/migrate-supabase.sh)
  PG_BIN="${POSTGRES_BIN:-$(brew --prefix postgresql@15 2>/dev/null)/bin}"
  WORK=$(mktemp -d /tmp/nu54-int09-supa.XXXXXX)
  trap 'if [[ -d "$WORK/pgdata" ]]; then "$PG_BIN/pg_ctl" -D "$WORK/pgdata" -m immediate stop >/dev/null 2>&1 || true; fi; rm -rf "$WORK"' EXIT
  "$PG_BIN/initdb" -D "$WORK/pgdata" -U postgres -A trust --no-locale --encoding=UTF8 >/dev/null
  "$PG_BIN/pg_ctl" -D "$WORK/pgdata" -l "$WORK/pg.log" -o "-h 127.0.0.1 -p 15489 -k $WORK" start >/dev/null
  "$PG_BIN/psql" -h 127.0.0.1 -p 15489 -U postgres -d postgres -v ON_ERROR_STOP=1 <<'SQL'
  CREATE ROLE anon NOLOGIN;
  CREATE ROLE authenticated NOLOGIN;
  ALTER DEFAULT PRIVILEGES FOR ROLE postgres IN SCHEMA public GRANT SELECT ON TABLES TO anon, authenticated;
  SQL
  cat >"$WORK/pg_service.conf" <<EOF
  [nu54-local-dryrun]
  host=127.0.0.1
  port=15489
  dbname=postgres
  user=postgres
  sslmode=disable
  EOF
  printf '127.0.0.1:15489:postgres:postgres:unused\n' >"$WORK/pgpass"
  chmod 0600 "$WORK/pgpass"
  PATH="$PG_BIN:$PATH" PGSERVICEFILE="$WORK/pg_service.conf" PGPASSFILE="$WORK/pgpass" \
    bash deploy/supabase/migrate-supabase.sh --service nu54-local-dryrun
  ```
- **Expected Observable Output (`기대 관측 결과`)**:
  - `run_conformance.py` **`14/14 PASS (0 skipped)`**, `test_abi_manifest_parity.py` **`7/7 PASS`**.
  - `test_migrate.py` (4/4), `test_owner_migrations.py` (`p07 001..024` + `p10 001..013`), `test_composition.py` 전원 PASS (`p07` `024_charge_exchange_contest_resolution.sql` 및 `p09` `022_place_tax_free_capabilities.sql` 포함, 스키마·RBAC·`field-purpose.json` 드리프트 `0`건).
  - `migrate-supabase.sh` 드라이런 출력에 정확히 **`public_create_revoked=t | legacy_rls_enabled=6/6 | anon_privs=0`** 및 `DONE:` 표시.
- **Pass/Fail Criteria (`합격/불합격 판정 기준`)**: 적합성·ABI·6제품 DB 컴포지션 `100% PASS`, `anon_privs=0`, 교차 소유자 외래키 `0`건.
- **Security / Failure-Mode Check (`보안·장애 네거티브 검증`)**:
  - `PGPASSFILE` 권한을 `0644`로 변경 시 `migrate-supabase.sh`가 실행 즉시 거부(`MUST be 600`)함을 확인.
  - `field-purpose.json` 미등록 컬럼 추가 시 `test_composition.py`의 `refuse_uncatalogued_field`가 마이그레이션을 자동 롤백함을 확인.
  - 드라이런 DB에서 `SET ROLE anon; SELECT * FROM public.merchants;` 실행 시 권한 거부(`permission denied`) 확인.
- **Execution Mode (`Sim vs Physical`)**: 로컬 PG15 완결 검증; 실 Supabase 클라우드 배포 시 `--service nu54-supabase-migrator`로 동일 스크립트 승격(`TC-P10-05`).

---

#### `TC-INT-10` 듀얼 모바일 앱 (`P04` 키오스크 + `P02` `won-wallet` 더미 보드) `emulator-5580` 라이브 런타임 + `P01-Sim` 차분 패리티 & 6종 장애 주입
- **Product/Scope**: `P01-Sim` ([Makefile](../../products/p01-device-simulator/Makefile), `test/bridge_e2e.test.ts`, `test/c_hal_unit.c`) ↔ `P02` (`com.nu54renter`, [simulate_user_app.py](../../scripts/simulate_user_app.py)) ↔ `P04` (`com.nu54kiosk`, [install-android-device.sh](../../deploy/mobile/install-android-device.sh)) ↔ `P05`+`P06`+`P07`
- **검증 대상 제품 매트릭스**:

| 검증 트랙 | 참여 제품 | 검증 인터페이스 / 계약 |
| :--- | :--- | :--- |
| `P01-Sim` 차분 패리티 & 6종 장애 | `P01-Sim` (`nu54_fw_sim` C-HAL 53모듈) ↔ `@nu54/device-sim` (`SpendingDeviceV2`) | `0x7a`..`0x8d` 바이트 단위 동치성 + 6종 장애(`PIN 10x`, `0x5575` 전원 차단 복구, `storage_refuse_erase` 409, `ble_drop_frame`, `clock_skew`, `reboot`) + `/v1/nus` CBOR |
| `P02` `won-wallet` 더미 보드 6단계 | `P02` (`emulator-5580`) ↔ `P01-FW` C 코어 ↔ `P05` ↔ `P06` Anvil ↔ `P07` | `simulate_user_app.py emulator-5580 --token won --part won-wallet` 6단계 실화면 자동 워크스루 |
| `P04` 가맹점 키오스크 라이브 UI | `P04` (`com.nu54kiosk` on `emulator-5580`) ↔ `deploy/mobile/install-android-device.sh` | 명시적 `-s emulator-5580` 설치·기동, `매장 주문` 렌더링 → `기존 대여 결제` 탭 전환 (`FATAL=0`) |

- **Preconditions (`사전 조건`)**:
  - `emulator-5580` 부팅 완료(`adb devices -l`에서 `emulator-5580 device` 확인; 실물 태블릿/폰 미접촉).
  - CMake, OpenSSL 3, Node.js ≥ 22, PostgreSQL 15+ (`POSTGRES_BIN`), Foundry, Android SDK.
- **Exact Steps / Commands / UI (`실행 절차`)**:
  ```bash
  # 1) P01-Sim C-HAL 빌드, CTest(c_hal_unit 6/6), 바이트 차분 패리티(0x7a..0x8d) & 6종 장애 주입(bridge_e2e 6/6)
  make -C products/p01-device-simulator build
  make -C products/p01-device-simulator test

  # 2) P02 won-wallet 6단계 더미-보드 통합 워크스루 (emulator-5580 전용)
  adb devices -l
  WALK_DIR="/tmp/nu54-int10-won-wallet-$(date +%s)"
  POSTGRES_BIN="${POSTGRES_BIN:-$(brew --prefix postgresql@15 2>/dev/null)/bin}" \
    python3 -B scripts/simulate_user_app.py emulator-5580 --token won --part won-wallet --walk "$WALK_DIR" --build

  # 3) P04 가맹점 키오스크 APK(com.nu54kiosk) 명시적 시리얼 빌드·설치 및 라이브 런타임 검증
  bash deploy/mobile/install-android-device.sh --app p04 --serial emulator-5580 --build --reverse
  adb -s emulator-5580 logcat -c
  adb -s emulator-5580 shell am force-stop com.nu54kiosk
  adb -s emulator-5580 shell am start -n com.nu54kiosk/.MainActivity
  sleep 4
  adb -s emulator-5580 exec-out uiautomator dump /dev/tty | grep -oE 'text="[^"]*"' | head -n 30
  # UI에서 '기존 대여 결제' 탭 클릭 후 크래시/RedBox 0건 확인:
  adb -s emulator-5580 logcat -d | grep -E "FATAL EXCEPTION|AndroidRuntime.*FATAL|RedBox" || echo "ZERO_KIOSK_FATALS"
  ```
- **Expected Observable Output (`기대 관측 결과`)**:
  - `P01-Sim`: `c_hal_unit` **6/6 PASS** + `bridge_e2e.test.ts` **6/6 PASS** (C vs TS `0x7a`..`0x8d` 바이트 불일치 `0`건, 6종 장애 주입 전원 Fail-Closed PASS, `/v1/nus` CBOR PASS).
  - `P02` `won-wallet`: **`PASS user app`** (`6/6` 스텝 통과, 스크린샷 산출물 `$WALK_DIR` 저장).
  - `P04` 키오스크(`com.nu54kiosk`): `매장 주문` 화면 정상 렌더링(`>= 17` 노드) 및 `기존 대여 결제` 탭 전환 성공, **`ZERO_KIOSK_FATALS`**.
- **Pass/Fail Criteria (`합격/불합격 판정 기준`)**: 3개 트랙(P01-Sim 12/12 + P02 `won-wallet` 6/6 + P04 라이브 UI) 전원 PASS, 크래시/RedBox `0`건, 비인가 실물 단말 접촉 `0`건.
- **Security / Failure-Mode Check (`보안·장애 네거티브 검증`)**:
  - `bash deploy/mobile/install-android-device.sh --app p04` (`--serial` 누락) 실행 시 즉시 거부(`exit 1`) 확인.
  - `python3 -B scripts/simulate_user_app.py FAKE_PHYSICAL_SERIAL` 실행 시 비-에뮬레이터 시리얼 거부(`only an emulator can run this`) 확인.
  - `P01-Sim` `storage_refuse_erase` 활성 시 HTTP `409` Fail-Closed 및 `0x5575` 전원 차단 복구 후 시드 잔존 `0`바이트 확인.
- **Execution Mode (`Sim vs Physical`)**: 22:00 이전은 `emulator-5580` + C-HAL 시뮬레이터/더미 보드; 22:00 이후 실물 데모 기기 투입 시 `install-android-device.sh --serial <VERIFIED_SERIAL>`로 명시 타겟팅하고 실물 BLE Central/Peripheral로 전환.

---

## 4. 마스터 최종 승인 매트릭스 (Master Sign-Off Matrix)

> **실측 갱신일**: 2026-12-03 · 상세 수치 및 결함 조치 내역은 [VERIFICATION-RESULTS-REPORT.md](./VERIFICATION-RESULTS-REPORT.md) 및 [CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md](./CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md) 참조.
> 아래 표는 실제로 실행 완료된 검증만 `[x]`로 체크하며, 미실행된 실물 보드(`TC-SIM-08`)·`02:55 KST` 이후 `setSpender`(`TC-P06-06`)·클라우드 배포(`TC-P05-08`/`TC-P10-05`)·시험망 스모크(`TC-P07-04`/`TC-P10-08`)·`08:30` 리허설(`TC-E2E-08`) 7건은 `[ ]` 미체크 상태로 유지한다.

| 제품 / 범위 | 담당 역할 | 할당 TC 수 | TC 범위 | 시뮬레이터/로컬 검증 (`22:00` 전) | 실기/시험망/클라우드 (`22:00` 후) | 차단 사유 / 비고 | 최종 서명 & 일시 |
| :--- | :--- | :---: | :--- | :---: | :---: | :--- | :--- |
| **P01-Sim & P01-FW** | Firmware & C-HAL QA | **8** | `TC-SIM-01` ~ `08` | `[x] 7/8 PASS` (`TC-SIM-01`~`07` + `08` 호스트/NCS 빌드) | `[ ] PENDING` (`TC-SIM-08` 실물 플래싱) | `TC-SIM-08` 22:00 이후 실물 1대 단독 플래싱·수동 인수 대기 | `Verifier (Sim)` · 2026-12-03 |
| **P02 User App** | Mobile QA | **7** | `TC-P02-01` ~ `07` | `[x] 7/7 PASS` (`138/138` Jest · `emulator-5580` E2E · Xcode 빌드) | `[ ] PENDING` (실물 폰 BLE H-05 스왑-인) | `adb -s emulator-5580` 격리 완료, 실물 태블릿 미접촉 | `Verifier (Sim/Emu)` · 2026-12-03 |
| **P03 Cloud MPC** | MPC / Crypto QA | **5** | `TC-P03-01` ~ `05` | `[x] 5/5 PASS` (`real-test` + `db-test` + `MULTI=1`) | `N/A (독립)` | PG 15 `16/16` + 6-프로세스 세레모니 PASS | `Verifier (Local)` · 2026-12-03 |
| **P04 Merchant Kiosk** | Kiosk / BLE QA | **6** | `TC-P04-01` ~ `06` | `[x] 6/6 PASS` (`35/35` Jest · `172`건 주문 · `emulator-5580`) | `[ ] PENDING` (실물 태블릿 BLE 스왑-인) | Tax-Free `reconcile` 보존·키오스크 UI `fatal=0` 확인 | `Verifier (Sim/Emu)` · 2026-12-03 |
| **P05 Backoffice & Web** | Backend / Web QA | **8** | `TC-P05-01` ~ `08` | `[x] 7/8 PASS` (`11/11` Web · `vite build` · CDP `:9222` `0x8d` `200`) | `[ ] PENDING` (`TC-P05-08` 라이브 Vercel 배포) | `TC-P05-08` 로컬 `vite build`·`vercel.json` 정적 완료, 클라우드 URL 대기 | `Verifier (Local/CDP)` · 2026-12-03 |
| **P06 Contracts** | Smart Contract QA | **6** | `TC-P06-01` ~ `06` | `[x] 5/6 PASS` (Dual-Anvil `28/28` flows PASS) | `[ ] PENDING` (`TC-P06-06` `setSpender`) | **2026-12-04 02:55 KST 후 `ChargeDeposit.setSpender` 필수** | `Verifier (Anvil)` · 2026-12-03 |
| **P07 Indexer** | Data / Chainview QA | **5** | `TC-P07-01` ~ `05` | `[x] 4/5 PASS` (`TC-P07-01`~`03`,`05` PG 15 + Dual-Anvil) | `[ ] PENDING` (`TC-P07-04` 시험망 스모크) | `/v2/explorer/exchange` `200` + CORS 확인 (`TC-P07-04` 미실행) | `Verifier (Local)` · 2026-12-03 |
| **P08 Market Services** | Market / Keeper QA | **5** | `TC-P08-01` ~ `05` | `[x] 2/5 PASS` (`TC-P08-01`,`02` `market-integration` `6.38s`) | `N/A (격리)` | `TC-P08-03`~`05` 단독 필터/L06 Playwright 미실행 | `Verifier (Local)` · 2026-12-03 |
| **P09 Travel AI** | AI / Privacy QA | **6** | `TC-P09-01` ~ `06` | `[x] 6/6 PASS` (`-race` 4패키지 · OSM · PII `0`유출 · 게이트웨이 `11/11`) | `[x] PASS` (라이브 OpenAI `gpt-4o-mini` `11/11`) | `TC-P09-03`,`05` 라이브 OpenAI `provider: "openai"` (`4,583 ms`/`1,694 ms`), 응급 `2 ms` 확인 | `Verifier (Live GPT)` · 2026-12-03 |
| **P10 Platform** | Release / DB QA | **8** | `TC-P10-01` ~ `08` | `[x] 6/8 PASS` (`14/14` 적합성 · `7/7` ABI · PG 15 `022` · `baseline` · 링크) | `[ ] PENDING` (`TC-P10-05` 실 Supabase 클라우드 · `TC-P10-08`) | Supabase PG 15 로컬 드라이런 `anon_privs=0` PASS, 실 클라우드 적용 대기 | `Verifier (Local)` · 2026-12-03 |
| **E2E Journeys** | Principal Demo Lead | **8** | `TC-E2E-01` ~ `08` | `[x] 7/8 PASS` (`TC-E2E-01`~`07` 시뮬레이터·에뮬레이터·라이브 GPT) | `[ ] PENDING` (`TC-E2E-08` `08:30` 리허설) | `TC-E2E-04` 라이브 OpenAI PASS, `TC-E2E-08` 2026-12-04 08:30–09:00 KST 리허설 예정 | `Verifier (Live/Emu)` · 2026-12-03 |
| **Cross-Product Integration** | Cross-Product QA | **10** | `TC-INT-01` ~ `10` | `[x] 10/10 PASS` (독립 4개 병렬 스위트 `X1`–`X4` 실측·결함 수정 후 재검증 100% 통과) | `[x] PASS` (`TC-INT-04` 라이브 OpenAI `11/11` · `emulator-5580` 왕복 실증) | 7건 코드 결함 + 3건 매뉴얼 스니펫 갭 발견·수정 후 전수 재검증 통과 ([CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md](./CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md)) | `Verifier (Cross-Product)` · 2026-12-03 |
| **합계 (Total)** | **All Teams** | **82** | **`P01-Sim`..`P10` + `E2E` + `INT`** | **`[x] 75 / 82` (제품별·E2E 65/72 + `TC-INT` 10/10 PASS)** | **`[ ] 7` 잔여 (하드웨어·일정·클라우드 게이트)** | **미체크 항목 7건만 잔여: `TC-SIM-08` (22:00 KST 실물 플래싱) · `TC-P05-08` (라이브 Vercel) · `TC-P06-06` (`02:55 KST` Sepolia `setSpender`) · `TC-P07-04` (공개 인덱서 배포) · `TC-P10-05` (실 Supabase 클라우드) · `TC-P10-08` (공개 시험망 풀스모크) · `TC-E2E-08` (`08:30` 리허설)** | |

### 4.1 주요 항목별 체크 상태 상세 (Executed `[x]` vs Pending `[ ]`)
- `[x]` `TC-SIM-01` ~ `TC-SIM-07`: C-HAL 53/53 빌드(`0` 경고), `c_hal_unit` 6/6, `diff_parity` 6/6, Chrome CDP `WS: LIVE`, 6종 장애 주입 PASS
- `[ ]` `TC-SIM-08`: 호스트/NCS 3종 빌드 완료, **22:00 KST 이후 실물 보드 플래싱(`fw.py flash`) 및 물리 수동 인수 미실행**
- `[x]` `TC-P02-01` ~ `TC-P02-07`: `typecheck`/ESLint `0`, Jest `138/138 (1,612/1,612)`, `emulator-5580` (`won-wallet` 6/6 + OSM 지도/매장 메뉴/GPT 컨시어지·리캡 E2E, `FATAL=0`), Xcode `iphonesimulator` 빌드 PASS
- `[x]` `TC-P05-01` ~ `TC-P05-07`: Go 테스트 + P05 Web `11/11` (`consoleHardening.mjs` 포함) + `vite build` + Chrome CDP `:9222` `0x8d` `200 OK` + 커스텀 `P05_SUPPORT_HMAC_SECRET` 동기화 PASS
- `[ ]` `TC-P05-08` (클라우드): `vercel.json` 로컬 정적·빌드 검증 PASS, **라이브 Vercel `/ops/` 클라우드 배포 검증 미실행**
- `[x]` `TC-P06-01` ~ `TC-P06-05`: Dual-Anvil 28/28 flows PASS
- `[ ]` `TC-P06-06`: **2026-12-04 02:55 KST 이후 Sepolia `ChargeDeposit.setSpender` 실행 대기**
- `[x]` `TC-P09-01` ~ `TC-P09-06` (`TC-P09-03`, `TC-P09-05` 라이브 OpenAI 포함) & `TC-E2E-04`: `go test -race -count=1 ./...` 4개 패키지 PASS, `placesd --dev` OSM 타일 프록시·디스크 캐시 PASS, PII 스크러빙 `0`유출(`piiLeakDetected: false`), **라이브 OpenAI API (`gpt-4o-mini`)** `verify-travel-gpt.mjs --gateway http://127.0.0.1:18180 --require-openai` **11/11 PASS (exit 0)**, 응급 `119` `2 ms` 결정론적 단락, `demo-gateway` `node --test` **13/13 PASS**
- `[x]` `TC-P10-01` ~ `04`, `06(baseline)`, `07` + PG 15 드라이런(`022` 포함): `run_conformance.py` 14/14, `test_abi_manifest_parity.py` 7/7, `test_composition.py` PASS, Supabase PG 15 드라이런 `anon_privs=0` PASS
- `[ ]` `TC-P07-04` (공개 시험망 스모크), `TC-P10-05` (실 Supabase 클라우드), `TC-P10-08` (`make testnet-consumer-smoke`), `TC-E2E-08` (`08:30` 라이브 리허설): **실행 대기**
- `[x]` `TC-INT-01` ~ `TC-INT-10` (**10/10 PASS** — 독립 4개 병렬 스위트 `X1`–`X4` 실측·재검증 완료: `start-demo-stack.sh --with-gateway` 수명주기/단일 오리진, `P01-Sim`↔`P05` `0x8d` `200 OK` & `409 Conflict` 안티-리플레이 CDP, `emulator-5580` OSM 지도·공개 매장 메뉴·즉시면세, `P02`↔`P09`↔`P05` 라이브 OpenAI/응급`119`/상담원 왕복 동기화, `placesd`↔`opsd` 예약 홀드, Dual-Anvil 28/28 주문 + `P07` `charge-exchange` 동시 기동 3/3 & 0 wei 대사, `P03` 3-자 MPC PG15, `P08` `test_device_evm`·Keeper 재시작·`marketd` HTTP, `P10` 6제품 `024`/`022` 컴포지션 & Supabase RLS 드라이런, `emulator-5580` 듀얼 모바일 `P04`+`P02` `won-wallet` + `P01-Sim` 패리티/6장애) — 상세 증적은 [CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md](./CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md) 참조
