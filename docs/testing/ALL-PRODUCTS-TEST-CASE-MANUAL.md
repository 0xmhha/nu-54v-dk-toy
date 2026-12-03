# NU-54V-DK 전 제품 마스터 테스트 케이스 매뉴얼 (P01-Sim ~ P10 & E2E)

- **문서 ID**: `QA-MASTER-ALL-PRODUCTS-V3.1`
- **기준 리포지토리**: `nu-54v-dk-toy` (Design v3.1 + C-HAL 시뮬레이터 & 09:00 라이브 데모 기준선)
- **상위 기준 문서**:
  - [SIMULATOR-AND-DEMO-ARCHITECTURE.md](../design-v3/SIMULATOR-AND-DEMO-ARCHITECTURE.md)
  - [TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md](../design-v3/TRAVEL-MAP-GPT-DEMO-ARCHITECTURE.md)
  - [VERIFICATION-RESULTS-REPORT.md](./VERIFICATION-RESULTS-REPORT.md)
  - [VERIFICATION-REPORT-V3.1.md](../design-v3/VERIFICATION-REPORT-V3.1.md)
  - [SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md](../design-v3/SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md)
  - [DESIGN-V3.1-GAP-CLOSURE-AND-VERIFICATION.md](../design-v3/DESIGN-V3.1-GAP-CLOSURE-AND-VERIFICATION.md)
- **대상 범위**: `P01-Sim` (`products/p01-device-simulator`), `P01-FW` (`products/p01-device-firmware`), `P02` (`products/p02-user-app`), `P03` (`products/p03-cloud-mpc-wallet`), `P04` (`products/p04-merchant-kiosk`), `P05` (`products/p05-operations-backoffice`), `P06` (`products/p06-stablenet-contracts`), `P07` (`products/p07-indexer`), `P08` (`products/p08-market-services`), `P09` (`products/p09-travel-ai`), `P10` (`products/p10-platform`), 및 `E2E-01`~`E2E-08`
- **총 테스트 케이스**: **제품별 64건 + E2E 통합 8건 = 총 72건**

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

## 3. End-to-End 통합 시나리오 (`TC-E2E-01` ~ `TC-E2E-08`)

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

## 4. 마스터 최종 승인 매트릭스 (Master Sign-Off Matrix)

> **실측 갱신일**: 2026-12-03 · 상세 수치 및 결함 조치 내역은 [VERIFICATION-RESULTS-REPORT.md](./VERIFICATION-RESULTS-REPORT.md) 참조.
> 아래 표는 실제로 실행 완료된 검증만 `[x]`로 체크하며, 미실행된 실물 보드(`TC-SIM-08`)·`02:55 KST` 이후 `setSpender`(`TC-P06-06`)·클라우드 배포(`TC-P05-08`/`TC-P10-05`)·시험망 스모크(`TC-P07-04`/`TC-P10-08`)·`08:30` 리허설(`TC-E2E-08`)은 `[ ]` 미체크 상태로 유지한다.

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
| **합계 (Total)** | **All Teams** | **72** | **`P01-Sim`..`P10` + `E2E`** | **`[x] 65 / 72` (라이브 OpenAI + 로컬·시뮬레이터 포함)** | **`[ ] 7` 잔여 게이트 대기** | **미체크 항목: `TC-SIM-08` 실물 플래싱 · `TC-P05-08` Vercel · `TC-P06-06` `02:55` `setSpender` · `TC-P07-04` · `TC-P10-05` Supabase · `TC-P10-08` · `TC-E2E-08` `08:30` 리허설** | |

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
