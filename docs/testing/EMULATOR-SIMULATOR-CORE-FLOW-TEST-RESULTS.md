# NU-54V-DK 에뮬레이터·시뮬레이터 9대 핵심 시나리오 E2E 검증 결과 보고서

---

## 1. 문서 메타데이터 및 경영진 요약 (Executive Summary)

### 1.1 문서 메타데이터

| 항목 | 내용 |
| :--- | :--- |
| **작성일** | `2026-12-03` |
| **기준 커밋 (`main`)** | `07758c5` (`fix(demo,p05,p07,p10): resolve cross-product integration defects and publish TC-INT reports (#105)`) |
| **검증 브랜치 / 기준 스냅샷** | `docs/emulator-e2e-test-handoff` (`5d51bb56`) |
| **제품 소스 코드 변경 원칙** | **제품 소스 코드 변경 0건 준수** (`git diff main` 기준 제품 소스·설정 수정 없음, 관측·검증·보고 전용) |
| **검증 범위** | NU-54V-DK 9대 핵심 고객·기기·결제·환전·여행·반납 시나리오 (Track A + Track B + 보조 자동화 스위트 + 5단계 교차 감사) |
| **연관 문서** | - [EMULATOR-SIMULATOR-TEST-HANDOFF.md](./EMULATOR-SIMULATOR-TEST-HANDOFF.md) (1~4단계 실행 인수인계)<br>- [GAPS-VULNERABILITIES-AND-IMPROVEMENTS.md](./GAPS-VULNERABILITIES-AND-IMPROVEMENTS.md) (5단계 CISO·프로토콜·실기기·UX 결함 및 수정 블루프린트)<br>- [ALL-PRODUCTS-TEST-CASE-MANUAL.md](./ALL-PRODUCTS-TEST-CASE-MANUAL.md) (전 제품 82건 마스터 테스트 매뉴얼)<br>- [CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md](./CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md) (`TC-INT-01`~`10` 제품 간 통합 검증)<br>- [VERIFICATION-RESULTS-REPORT.md](./VERIFICATION-RESULTS-REPORT.md) (C-HAL 시뮬레이터·Travel Map/GPT 검증 보고서) |

### 1.2 1~4단계 실행 요약

본 보고서는 실물 `nRF54L15 DK` 하드웨어 플래싱 및 실물 태블릿 접촉 없이 **Android 에뮬레이터(`emulator-5554`, 수정 없는 `com.nu54renter` Debug APK)**, **호스트 C 펌웨어(`board_host.c`)**, **53개 실제 C 펌웨어 코어 모듈을 직접 링크한 `P01-Sim` C-HAL 시뮬레이터(`nu54_fw_sim`)**, 그리고 **실제 PostgreSQL 17 · Dual-Anvil · V3 백엔드 스택(`opsd`/`recordsd`/`placesd`/`demo-gateway`)**을 이용해 9대 핵심 시나리오를 종단간(End-to-End) 검증한 실측 결과를 정리한다.

- **Track A (호스트 C 펌웨어 + 실제 PG17 + Anvil `8283` + P05 + P07 + Android 에뮬레이터)**: **총 38/38 시나리오 PASS**, `logcat` 치명 오류(`FATAL EXCEPTION`) 및 ANR **0건**
  - **Track A-1 (`board_document`)**: **6/6 PASS** (`211s`)
  - **Track A-2 (`mock_board`)**: **16/16 PASS**
  - **Track A-3 (`--token krwc`)**: **16/16 PASS**
- **Track B (`P01-Sim` C-HAL 53개 C 펌웨어 모듈 + V3 통합 스택 + 수정 없는 `com.nu54renter` APK)**:
  - **B-1 (`P01-Sim` C-HAL `:8092`)**: 53/53 C 코어 모듈 `-Werror` 빌드, `0x7a`/`0x7f`/`0x82`~`0x85`/`0x87`/`0x8b`/`0x8d` 프레임 및 정전 내성 복구·플래시 비밀 마스킹(유출 0건) 직접 실증
  - **B-2 (V3 백엔드 스택 `:8090`/`:8091`/`:8098`/`:8080`)**: 정방향/역방향 환전 견적·5만원 첫 페어 캡·OSM 실지도 타일(`38,774B PNG`)·AI 컨시어지·운영자 에스컬레이션(`ticketId: 09642df7-...`) 및 레거시 예약 API 단절 실측
  - **B-3 (수정 없는 `com.nu54renter` APK on `emulator-5554`)**: **23장 스크린샷**, UI 레이아웃 트리(`android layout`) 및 `logcat` 증거 확보 (`FLAG_SECURE` 화면 캡처 차단 실증 포함)
- **보조 자동화 스위트 전수 통과**:
  - `P01-Sim`: CTest `c_hal_unit` **1/1 타깃(세부 6/6 단위 검증)** + `bridge_e2e.test.ts` **6/6 PASS**
  - `P02` 모바일 앱 Jest: **138/138 suites · 1,612/1,612 tests PASS** (`37.85s`)
  - `P06` 스마트 컨트랙트 Forge (`DualChainSwapFlow`, `WonReturnVault`, `WonRedeem`, `ChargeLeakedKeys`): **37/37 tests PASS** (`67.8ms`)
  - `P05` Go 백엔드 (`cmd/opsd`, `internal/exchange`, `internal/commerce`, `internal/settlement`): **4/4 패키지 전수 PASS**
  - `P09↔P05` mTLS 여행 예약 통합: **18/18 PASS** (`P05 TestTravel*` 4/4 + `P09 places` 14/14)

### 1.3 9대 핵심 시나리오 종합 판정 집계

| 종합 판정 분류 | 시나리오 수 | 해당 시나리오 | 핵심 해석 |
| :--- | :---: | :--- | :--- |
| **Pass** | **2** | `#3` 키 랜덤 생성·멀티체인 파생, `#5` 자산 입금·반납 주소 등록 | Track A·Track B·보조 스위트 전 구간 정상 통과, 비밀 마스킹 및 set-once 불변성 확인 |
| **Pass w/ UX·프로토콜 갭** | **1** | `#2` PIN 설정·잠금·변경 (4-SW) | 핵심 잠금·변경 로직은 통과하나, PIN 변경 오입력 시 무응답 세션 종료로 **117초 타임아웃**(`[M-01]`) 실측 |
| **Partial** | **3** | `#1` 기기 등록, `#4` 계정 주소 검증, `#7` 결제·즉시 Tax-Free·에스크로 | Track A 또는 개별 계층은 통과하나 에뮬레이터↔`P01-Sim` 연결 단절(`[H-04]`), `board_host.c` `0x85` 미구현(`[M-02]`), 실기기 `0x85` 알고리즘 불일치(`[HW-02]`) 잔존 |
| **Fail** | **3** | `#6` USD→KRW 환전, `#8` 지도 기반 관광지 예약·예약금 결제, `#9` 기기 반납·출금·KRW→USD 역환전 | V3 운영 종단간 경로에서 치명 결함 다수 실측(`0x87` 정책 거부·KRWC `10^16×` 중복 스케일링·대여 초기화 3중 단절·공개 지도 예약 차단·실기기 정전 복구 브릭 위험) |

> **5단계 교차 감사 중대 보강 주석 (`[HW-01]` · `[HW-02]`)**:
> 1~4단계의 시뮬레이터 실증에서는 `P01-Sim` C-HAL이 시나리오 `#4`(`0x85` 3체인 증명)와 `#9`(`0x8d` 정전 복구)를 모두 통과했으나, **5단계 실기기 펌웨어 소스 교차 감사**에서 두 건의 실물 전환 치명 결함이 추가 확인되었다:
> - **`[HW-02]` (`0x85` Ed25519 vs P-256 알고리즘 불일치)**: 실기기 `CONFIG_NU54_HW_V2=y` 펌웨어(`products/p01-device-firmware/app/src/device_install.c:947-962`)는 `0x85`를 비추출형 **Ed25519(`0x54b3`)**로 서명하지만, 모바일 앱(`products/p02-user-app/src/wallet/seedAccounts.ts:120-164`)은 **P-256(`secp256r1`)** 복구·검증만 수행하므로 실기기 연결 시 `SEED_BOARD_SIGNATURE` 오류로 실패한다.
> - **`[HW-01]` (`0x8d` 정전 복구 시 실기기 영구 브릭 위험)**: 실기기 `products/p01-device-firmware/app/src/main.c:141`의 `device_pilot_hw_v2_boot_check()`가 `pay_link_init()`(`main.c:148`, 내부 `device_setup.c:600`에서 `psa_crypto_init()` 수행) **이전에** `psa_destroy_key`/`psa_get_key_attributes`를 호출하므로, 실기기에서 `0x8d` 초기화 중 정전이 발생하면 재부팅 시 `PSA_ERROR_BAD_STATE`로 실패-닫힘 무한 루프(`main.c:143`)에 영구 고착될 위험이 있다.

> **참고 — `TC-INT-01`~`10` (`10/10 PASS`) 결과와의 관계**:
> [CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md](./CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md)의 `TC-INT-01`~`10` (`10/10 PASS`, 마스터 매뉴얼 `75/82` 승격)은 각 제품 경계별 통합 계약·데모 스택·하네스 기반 시나리오가 정상 동작함을 입증한 결과이다. 반면 본 보고서는 **수정 없는 최종 사용자 모바일 APK(`com.nu54renter`)를 기준으로 9대 핵심 시나리오를 처음부터 끝까지 끊김 없이 수행할 수 있는가**를 검증하여, 개별 컴포넌트·하네스 단위 통합에서는 가려져 있던 클라이언트 서명·토큰 단위·권한 모델·실기기 전환 갭을 정밀하게 식별한 상호 보완적 검증 결과이다.

---

## 2. 테스트 환경 및 실행 토폴로지

### 2.1 호스트 툴체인 및 에뮬레이터 명세

| 구성 요소 | 버전 / 규격 | 비고 |
| :--- | :--- | :--- |
| **호스트 OS / 아키텍처** | macOS (`arm64`, Apple Silicon) | 로컬 개발 워크스테이션 격리 실행 |
| **JDK** | OpenJDK 17 (`openjdk@17`, Homebrew keg-only) | `JAVA_HOME` 명시 지정 |
| **Android CLI / SDK** | Android CLI `v1.1.16919734`, `platforms/android-34` · `android-37.0`, `build-tools/36.0.0` · `37.0.0` | `platform-tools`, `emulator` 포함 |
| **NDK / CMake** | NDK `27.1.12297006`, CMake `3.22.1` | RN 0.87 네이티브·C-HAL 빌드 |
| **Android 에뮬레이터 (AVD)** | `medium_phone` (`emulator-5554`, API 36 ARM64 PlayStore, `1080×2400`) | API 34/36 ARM64 시스템 이미지 설치, 실물 단말 미접촉 |
| **데이터베이스 / 로컬 체인** | PostgreSQL 17 (`/opt/homebrew/opt/postgresql@17/bin`), Foundry Anvil (`chainId: 8283`) | 일회용 PG17 인스턴스 및 로컬 Anvil 체인 기동 |
| **빌드 아티팩트** | `products/p01-device-simulator/build/nu54_fw_sim` (53 C 모듈 `-Werror`), `com.nu54renter` `app-debug.apk` (+ `app-debug.apk.inputs.json`) | 제품 소스 수정 0건 |

### 2.2 Track A vs Track B 아키텍처 토폴로지 비교

```mermaid
flowchart LR
  subgraph TA["Track A: 상용 호스트 펌웨어 E2E 스택"]
    A_APP["com.nu54renter APK (emulator-5554)"]
    A_DRV["simulate_user_app*.py (8785 / 8790 / 8791)"]
    A_FW["board_host.c (호스트 C 펌웨어)"]
    A_CHAIN["Anvil (8283) + PG17 + P05 + P07"]
    A_APP <-->|"adb reverse"| A_DRV
    A_DRV <--> A_FW
    A_DRV <--> A_CHAIN
  end

  subgraph TB["Track B: V3 통합 스택 + C-HAL 시뮬레이터 + 무수정 APK"]
    B_APP["무수정 com.nu54renter APK (emulator-5554)"]
    B_METRO["표준 Metro (:8081)"]
    B_GW["demo-gateway (:8080, NU54_P09_DEV_ORIGIN)"]
    B_SIM["P01-Sim C-HAL (:8092, 53 C 모듈)"]
    B_OPS["P05 opsd --dev (:8090)"]
    B_REC["P09 recordsd --dev (:8091)"]
    B_PLC["P09 placesd --dev (:8098, OSM 프록시)"]
    B_APP <-->|"adb reverse :8081"| B_METRO
    B_APP <-->|"adb reverse :8080"| B_GW
    B_APP -.->|"차단됨: boardLink enabled=false"| B_SIM
    B_GW --> B_OPS
    B_GW --> B_REC
    B_GW --> B_PLC
    B_GW --> B_SIM
  end
```

| 비교 항목 | Track A (상용 호스트 보드 실구동) | Track B (V3 통합 스택 + C-HAL + 무수정 APK) |
| :--- | :--- | :--- |
| **하드월렛 구현체** | `products/p05-operations-backoffice/test/order-flow/board/board_host.c` (호스트 프로세스) | `products/p01-device-simulator/build/nu54_fw_sim` (53개 실제 C 펌웨어 코어 모듈 직접 링크, `:8092`) |
| **모바일 앱 실행 방식** | 테스트 하네스(`simulate_user_app*.py`)가 브리지/번들러(`8785`/`8790`/`8791`) 주입 | **수정 없는 `com.nu54renter` Debug APK** + 표준 Metro (`:8081`) + `NU54_P09_DEV_ORIGIN=http://127.0.0.1:8080` |
| **백엔드·인프라** | 실제 PostgreSQL 17 + Anvil `8283` + P05 + P07 실기동 | `opsd --dev :8090` + `recordsd --dev :8091` + `placesd --dev :8098` + `demo-gateway :8080` |
| **주요 검증 강점** | BLE/등록·PIN·송금·QR 결제·에스크로·동일체인 반납의 장시간 UI 인터랙션 회귀(38/38) | C-HAL `0x7f..0x8d` V2/V3 펌웨어 규격, 정전 내성, USD↔KRW 환전·OSM 실지도·AI·즉시면세 및 무수정 APK 실단절 포착 |
| **로컬 증거 아티팩트 (비커밋)** | `walk-board-doc/` (8장), `walk-mock-board/` (20+장), `walk-krwc/` (25+장) | `track-b/` (23장 스크린샷 + UI 레이아웃/logcat), `verify_track_b.ts` (B-1/B-2 검증 스크립트) |

> **증적 파일 보관 안내**: 본 문서에 인용된 스크린샷(`walk-board-doc/*.png`, `walk-mock-board/*.png`, `walk-krwc/*.png`, `track-b/*.png`) 및 검증 스크립트(`verify_track_b.ts`)는 저장소 외부의 로컬 비커밋 스크래치 디렉터리에 보관되어 있으며, 공개 저장소 위생 원칙에 따라 로컬 절대 경로는 기재하지 않는다.

### 2.3 빌드 네트워크 워크어라운드 및 종료 클린업

1. **Gradle 빌드 네트워크 워크어라운드 (저장소 미수정)**:
   - `com.facebook.react:react-android:0.87.1` 다운로드 시 Maven Central이 `repo.reactnative.dev`로 `301` 리다이렉트하는 구간에서 타임아웃이 발생하였다.
   - 저장소 내 Gradle 파일을 수정하지 않고, 로컬 스크래치 디렉터리에 임시 init-script(`maven-mirror.gradle`, Google Asia Maven Central 미러 `https://maven-central-asia.storage-download.googleapis.com/maven2`)를 작성해 `--init-script` 인자로 주입함으로써 `:app:assembleDebug` 빌드를 `1m 40s` 만에 완료하였다(`[M-06]` 문서화 권장).
2. **테스트 종료 클린업 및 위생 검증**:
   - 실행 종료 후 `emulator-5554`, `start-demo-stack.sh`, `react-native start`, `nu54_fw_sim` 전 프로세스를 정상 종료하였다.
   - 리스닝 포트 `8080`, `8081`, `8090`, `8091`, `8092`, `8098` 전수 확인 결과 **고아 리스너 0건**, 임시 실행 디렉터리 `.tmp-demo-{logs,bin,map-cache}` 완전 삭제를 확인하였다.

---

## 3. 9대 핵심 시나리오 종합 판정 매트릭스

| # | 핵심 시나리오 | Track A (호스트 보드 + PG17 + Anvil `8283`) | Track B (`P01-Sim` C-HAL + V3 API + 무수정 APK) | 보조 자동화 스위트 증적 | 주요 연계 결함 ID | 종합 판정 |
| :---: | :--- | :--- | :--- | :--- | :--- | :---: |
| **1** | **기기 등록** (`0x86` / SW4 / TLS 1.3) | **PASS** (A-1 `6/6`, `211s`: 위조·미지원 거부, SW1+보드ID 6자리, `0x7a`) | **PARTIAL** (C-HAL `0x8d subop=0x01` PASS; 무수정 APK는 `OwnerKeys.kt` TEE 체크 & `boardLink` 비활성으로 차단) | `P01-Sim` `1/1`+`6/6`, `P02` Jest `138/138` | `[H-04]`, `[M-03]`, `[M-04]`, `[M-05]`, `[HW-05]` | **Partial** |
| **2** | **PIN 설정·잠금·변경** (4-SW) | **PASS** (A-2: 5분 대기·`0x7fffffff` 반납전용 잠금·SW2 거절·정상 변경·오입력 거부) | **PARTIAL** (C-HAL `POST /v2/sim/pin` 카운터 정상; PIN 변경 오입력 시 무응답 **117초 타임아웃**) | `P01-Sim` `c_hal_unit` (5회 백오프→10회 잠금·재로드 유지) | `[M-01]` | **Pass w/ UX·프로토콜 갭** |
| **3** | **Private Key 랜덤 생성 및 멀티체인 계정 파생** | **PASS** (A-2: `0x82`/`0x83`/`0x84`·SW2 거절·변조 거부·accounts gap) | **PASS** (C-HAL TRNG BIP-39 시드 + StableNet/Sepolia/Bitcoin 3체인 생성·비밀 슬롯 3개 `hex: null` 마스킹 0유출) | `P01-Sim` `c_hal_unit` + `bridge_e2e` `6/6` | `[M-05]`, `[HW-03]`, `[HW-04]` | **Pass** |
| **4** | **계정 주소 검증** (`0x85` / `0x79`) | **PARTIAL** (`0x79` PASS; `board_host.c` `0x85` 미구현 → 무응답 시 안전 미표시) | **PASS (C-HAL 단독)** (3체인 188B `verifyAccountProof()===true` + 변조 거부; **단 실기기 Ed25519 vs 모바일 P-256 불일치 확인**) | `P01-Sim` `bridge_e2e` `6/6`, `P02` Jest `seedAccounts` | `[HW-02]`, `[M-02]` | **Partial** |
| **5** | **계정에 자산 입금 및 반납 주소 등록** | **PASS** (A-3: StableNet 확인 가드, 900,000원 KRWC 입금·50,000원 송금, `0x7a` 저장) | **PASS** (C-HAL `0x7a` EVM + `0x8b` BTC 22B + `0x7f` 75B set-once 불변성 `400` 재설정 거부) | `TC-INT-10` `won-wallet` `6/6`, `TC-INT-06` 0 wei 대사 | *(핵심 결함 없음)* | **Pass** |
| **6** | **환전** (Sepolia USD → StableNet KRW) | **N/A** (Track A 미포함) | **FAIL** (`opsd` 5만원 캡 `409`·적정액 `200` PASS; **모바일 `BoardLife.tsx` `0x87` → C-HAL `400 RETURN_V2_POLICY_REFUSED`, `__DEV__` Anvil 하드코딩 키, Release `FORWARD_SIGNER_REQUIRED`**) | `P06` Forge `37/37` (`67.8ms`), `P05` Go 4 pkgs, `TC-INT-06` | `[C-01]`, `[C-04]`, `[H-05]`, `[H-06]` | **Fail** |
| **7** | **결제 수행 + 즉시 Tax-Free + 에스크로 정산** | **PASS** (A-3: QR 80,000원→SW1→`OrderEscrow.lock`→수령 즉시정산, SW2/한도초과/연결복구) | **PARTIAL** (무수정 APK 22,000원→`TaxFreeCheckoutCard` 공급가 20,000/VAT 2,000 + `FLAG_SECURE` 블랙아웃 PASS; 에뮬레이터 실서명은 `#1` 차단 영향) | `TC-INT-03`, `TC-INT-06` (`28/28`·174 req 0실패) | `[H-04]`, `[M-06]`, `[P04-02]` | **Partial** |
| **8** | **지도에서 관광지 예약 및 예약금 결제** | **N/A** (`P09↔P05` mTLS 백엔드 `18/18` PASS) | **FAIL** (OSM 실지도·핀·면세배지·AI 실시간 응답·에스컬레이션 PASS; **공개 지도 `예약 가능한 시간` 탭 시 레거시 mTLS 자격 오류로 차단**, `opsd` `400 BAD_REQUEST`) | `P09↔P05` `18/18` (`TC-INT-05`), `TC-INT-03`/`04` | `[H-03]`, `[M-05]`, `[P09-H01]..[P09-H04]` | **Fail** |
| **9** | **기기 반납·남은 자산 출금·자동 역환전** (KRW → USD) | **PASS (동일체인)** (A-3 `give back` `199s`: 820,000원 전액 반납 + `20.00 tUSDT` 손실 동의 + 초기화) | **FAIL (교차체인·대여 초기화)** (C-HAL `0x8d` 정전복구·`opsd` 20,000원→`14.285714 USDC` PASS; **플레이스홀더 Vault `400`, KRWC `10^16×` 중복 스케일링, `rentalContext`/서명/mTLS 3중 단절, 실기기 정전 브릭 위험**) | `P06` Forge `37/37`, `P05` Go 4 pkgs, `TC-INT-02` (`409` 리플레이 차단) | `[C-02]`, `[C-03]`, `[C-04]`, `[H-01]`, `[H-02]`, `[HW-01]`, `[P05-02]` | **Fail** |

> **실기기 전환 및 앱 경화 갭 참조**: 표의 `[HW-01]`~`[HW-05]` 중 `[HW-01]`(정전 복구 브릭)과 `[HW-02]`(`0x85` Ed25519 vs P-256)는 시나리오 `#4`·`#9`에 직접 영향을 미치며, `[HW-03]`·`[HW-04]`·`[HW-05]`(BLE MTU/파편화·물리 버튼 디바운스·CRACEN TRNG/TrustZone/FOTA 전환), `[M-04]`(`products/p02-user-app/android/app/build.gradle:67` Android Release ProGuard/R8 비활성화), `[P04-02]`, `[P05-02]`, `[P09-H01]`~`[P09-H04]`의 코드 수준 분석은 [GAPS-VULNERABILITIES-AND-IMPROVEMENTS.md](./GAPS-VULNERABILITIES-AND-IMPROVEMENTS.md)에 상세 수록되어 있다.

---

## 4. 9대 핵심 시나리오별 상세 실측 결과 및 증적

### 4.1 시나리오 1: 기기 등록 (`0x86` / SW4 / TLS 1.3) — **Partial**

#### 실측 결과 및 증적
- **Track A-1 (`board_document`, 6/6 PASS, 총 211초)**:
  | 하위 시나리오 | 소요 시간 | 실측 결과 및 검증 내용 |
  | :--- | :---: | :--- |
  | `agree` | `31s` | 초기 약관 동의 및 진입 흐름 통과 |
  | `find without input` | `17s` | 미입력 탐색 상태의 안전 대기 동작 확인 |
  | `forged document` | `16s` | 변조된 보드 등록 문서(`0x86`) 제출 시 즉시 거부 확인 |
  | `firmware without document` | `28s` | 문서 없는 구형/미지원 펌웨어 등록 시도 안전 거부 |
  | `register` | `22s` | SW1 승인 및 보드 ID 6자리 표시 확인 (스크린샷: `walk-board-doc/06-registered-board-id.png`) |
  | `signing test and address` | `39s` | 등록 직후 서명 시험 및 `0x7a` 반납 주소 저장 완료 |
- **Track B — C-HAL (`:8092`) 직접 검증**:
  - `GET /healthz`: `engine: "c-hal"`, `firmwareCoreModules: 53`, `bootFailedClosed: false`, `deviceMode: 0 (FACTORY)`.
  - `0x8d subop=0x01` (`FACTORY → PERSONAL` 개인 모드 전환): **`200 OK`**, 랜덤 BIP-39 시드 생성 및 0번 계정 파생 정상 동작.
- **Track B — 수정 없는 `com.nu54renter` APK (`emulator-5554`) 차단 실증**:
  1. `휴대전화의 등록 공개키 보기` 탭 → **`"이 휴대전화에서 보호된 등록 키를 만들 수 없습니다."`** 출력 (증적: `track-b/04-owner-pubkey-check.png`). 원인: `products/p02-user-app/android/app/src/main/java/com/nu54renter/ble/OwnerKeys.kt:64`의 `require(info.isInsideSecureHardware)` 하드 체크가 TEE/StrongBox가 없는 에뮬레이터 및 보급형 안드로이드 단말에서 등록 키 생성 자체를 차단.
  2. `하드월렛 기기 찾기` 탭 → `P01-Sim :8092` 기동 및 `adb reverse` 연결 상태임에도 `sim-v2-bridge` 미발견 (증적: `track-b/05-scan-result.png`). 원인: `products/p02-user-app/src/wallet/boardLink.ts:28-34`의 `simV2DevConfig.enabled` 기본값이 `false`이고, 앱 전체에서 `configureSimV2DevBridge()`를 호출하는 코드가 **0건**.
- **UX 육안 관측**: 보드 등록이 완료된 화면(`walk-board-doc/06-registered-board-id.png`)에서도 `"다르면 SW2를 눌러 거절하세요"` 안내 문구와 `"보드 연결하기"` 카드가 갱신되지 않고 그대로 잔존.

#### 연계 결함
- **`[H-04]`** 에뮬레이터·`P01-Sim` 앱 내 연결 단절 (`boardLink.ts:28-34`, `OwnerKeys.kt:64`)
- **`[M-05]`** 보드 등록 완료 후 잔존 UI 상태 문구/카드 미정리
- **`[M-03]` / `[M-04]`** Android BLE 페어링(`ACTION_PAIRING_REQUEST` `EXTRA_PAIRING_VARIANT` 미확인, `removeBond` hidden API 리플렉션), `SharedPreferences("nu54-renter")` 평문 저장 경화 및 Android Release 빌드 난독화/축소 비활성화(`products/p02-user-app/android/app/build.gradle:67` `enableProguardInReleaseBuilds = false`) 보완 필요

---

### 4.2 시나리오 2: PIN 설정·잠금·변경 (4-SW) — **Pass w/ UX·프로토콜 갭**

#### 실측 결과 및 증적
- **Track A-2 (`mock_board`, 16/16 PASS 중 PIN 관련 전 시나리오 통과)**:
  - `pin wait`: 오입력 누적에 따른 **5분 대기** 백오프 카운트다운 표시 및 서명 차단 확인.
  - `pin locked`: 10회 오입력 도달 시 `0x7fffffff` 영구 잠금 진입, 일반 결제 차단 및 **SW1 기반 반납 전용(`0x7ffffffe`)** 허용 확인.
  - `pin change`: 변경 과정 중 SW2 거절 시 기존 PIN 유지 및 정상 입력 시 신규 PIN 갱신 확인.
  - `pin change wrong`: 오입력 PIN 거부 기능 자체는 통과했으나, **펌웨어가 명시적 실패 상태 코드 없이 무응답으로 세션을 종료해 앱이 `117초` 동안 타임아웃 대기**하는 UX·프로토콜 결함 실측 (아티팩트: `walk-mock-board/38-pin-change-wrong-pin.png`, 스텝 소요 `117s`).
- **Track B — C-HAL (`:8092`) 및 단위 검증**:
  - `POST /v2/sim/pin`: 오입력 `9999` → `{result: "wrong", failCount: 1}`, 정상 `1593` → `{result: "ok", failCount: 0}`.
  - `c_hal_unit` 검증: 5회 지수 백오프(`60/300/900/3600/3600s`) → 10회 잠금(`0x7fffffff`) → SW1 전용 반납(`0x7ffffffe`) 상태가 `flash.bin` 재로드 후에도 무결하게 유지됨을 확인.

#### 연계 결함
- **`[M-01]`** PIN 변경 오입력 시 무응답 세션 종료로 인한 **117초 대기** (`device_recovery_pin.c`, `board_host.c`) — 명시적 실패 상태 코드 반환 및 앱 즉시 복구 필요

---

### 4.3 시나리오 3: Private Key 랜덤 생성 및 멀티체인 계정 파생 — **Pass**

#### 실측 결과 및 증적
- **Track A-2 (`mock_board`)**:
  - `chains correct` (`0x82`/`0x84` 체인 목록·계정 조회), `add refused` (SW2 거절 시 계정 미추가), `add account` (`0x83` 신규 계정 파생), `chains wrong chain id` (변조된 체인 ID 응답 거부), `accounts gap` (인덱스 공백 검증), `no seed link lost/session ended/connection lost` (시드 부재·세션 단절 복구) 전수 PASS.
  - **UX 관측**: `설정 → 내 보드 → 체인과 계정` 진입 시 하단 내비게이션 탭 하이라이트가 `설정` 대신 `지갑`으로 잘못 이동함 (증적: `walk-mock-board/10-chains-correct.png`).
- **Track B — C-HAL (`:8092`) 53개 C 코어 모듈 실증**:
  - `0x8d subop=0x01`로 TRNG BIP-39 시드를 생성하고 `0x82`/`0x83`/`0x84`로 **3개 체인 계정 파생·조회 `200 OK`** 확인:
    - **StableNet (`chainId: 8283`)**: 0번 계정 `0x300e63603066512bf3d7177ae79f5eed8255949c`
    - **Ethereum Sepolia (`chainId: 11155111`)**: 정상 파생·조회 `200 OK`
    - **Bitcoin Testnet/Signet**: `tb1qqzdksh5cs95u9fn3r0l00rpf8zua7ynzj2zx9g`
  - **플래시 보안 격리 검증**: 디버그/상태 조회 API에서 비밀 슬롯 3개(`0x54b3` hardware identity key, BIP-39 seed, PIN secret) 모두 **`hex: null` 마스킹** 확인 (비밀값 유출 **0건**).
- **보조 스위트**: `P01-Sim` `bridge_e2e.test.ts`에서 C-HAL 바이너리와 `@nu54/device-sim` 간 `0x82`/`0x83`/`0x84` 바이트 단위 패리티 일치 확인.

#### 연계 결함
- **`[M-05]`** `설정 → 내 보드 → 체인과 계정` 진입 시 하단 탭 하이라이트 오이동 (`walk-mock-board/10-chains-correct.png`)
- **`[HW-03]` / `[HW-04]`** 실물 `nRF54L15 DK` 전환 시 호스트 OpenSSL RNG 대신 CRACEN 하드웨어 TRNG 및 TrustZone/PSA ITS 경계 검증 필요

---

### 4.4 시나리오 4: 계정 주소 검증 (`0x85` / `0x79`) — **Partial**

#### 실측 결과 및 증적
- **Track A-2 (`mock_board`)**:
  - 레거시 단일 계정 증명 `0x79` PASS.
  - `proof unanswered`: `products/p05-operations-backoffice/test/order-flow/board/board_host.c:269-274`의 `device_install_account_statement()`가 `NU54_ACCOUNT_STATEMENT_SIZE` (`0x79`)만 허용하고 `0x85`를 미구현하여 무응답으로 떨어짐. 앱은 미검증 주소를 화면에 노출하지 않고 안전하게 차단(Fail-Closed)함.
- **Track B — C-HAL (`:8092`) 직접 검증**:
  - StableNet(`8283`), Ethereum Sepolia(`11155111`), Bitcoin Testnet/Signet **3개 체인 전수 `0x85` 188B 응답** 수신.
  - EVM EIP-712 / Bitcoin BIP-137 계정 서명 + 보드 신원 서명에 대해 `verifyAccountProof() === true`, 서명 1바이트 변조 시 `tamperRejected: true` 실증.
- **5단계 교차 감사 중대 보강 (`[HW-02]` 알고리즘 불일치)**:
  - 실기기 펌웨어 `products/p01-device-firmware/app/src/device_install.c:947-962`는 `CONFIG_NU54_HW_V2=y` 활성화 시 `0x85`(`NU54_SPEND_STATEMENT_SIZE`, 203B) 서명을 비추출형 **Ed25519 (`0x54b3`, `device_install_ed25519_sign`)**로 통일하였다.
  - 그러나 모바일 앱 `products/p02-user-app/src/wallet/seedAccounts.ts:120-164` (`signedByBoard` / `verifySeedProof`)는 여전히 `p256Spki` 헤더와 `p256.Signature.fromCompact` 기반 **P-256 (`secp256r1`) 공개키 복구·검증만 구현**되어 있다.
  - 결과적으로 Track B의 단독 검증 스크립트(`verify_track_b.ts`)에서는 Ed25519로 정상 통과했으나, **실물 `nRF54L15 DK` (`CONFIG_NU54_HW_V2=y`)와 모바일 앱을 직접 연동할 경우 `SEED_BOARD_SIGNATURE` 예외로 모든 멀티체인 주소 검증이 실패**한다.

#### 연계 결함
- **`[HW-02]` (Critical / 실기기 전환 차단)** 실기기 `CONFIG_NU54_HW_V2=y` `0x85` Ed25519 (`device_install.c:947-962`) vs 모바일 앱 P-256 (`seedAccounts.ts:120-164`) 서명 알고리즘 불일치
- **`[M-02]`** 호스트 테스트 보드(`board_host.c:269-274`)의 `0x85` 미구현으로 Track A 긍정 경로 공백

---

### 4.5 시나리오 5: 계정에 자산 입금 및 반납 주소 등록 — **Pass**

#### 실측 결과 및 증적
- **Track A-3 (`--token krwc`) 및 Track A-1 (`board_document`)**:
  - `deposit` (`27s`): **900,000원 KRWC** 입금 반영 및 잔액 동기화 + StableNet 네트워크 확인 가드 동작 확인.
  - `tokens` (`70s`): 추가 토큰 경고 표시 및 Sepolia 읽기 전용 상태 안내 확인.
  - `faucet` (`34s`): 테스트 자산 수령 정상 동작.
  - `send` (`86s`): **50,000원 KRWC** 출금·송금 서명 및 온체인 반영 확인.
  - `signing test and address` (A-1, `39s`): `0x7a` 반납 주소 보드 저장 및 앱 동기화 확인.
- **Track B — C-HAL (`:8092`) 직접 검증**:
  - `0x7a` (EVM 반납 주소 20B) + `0x8b` (Bitcoin P2WPKH 반납 주소 22B) + `0x7f` (75B V2 확장 상태 프레임) 모두 **`200 OK`**.
  - **set-once 불변성 검증**: 이미 등록된 `0x7a`/`0x8b` 반납 주소를 재설정하려 시도하면 C-HAL 펌웨어가 **`400`**으로 즉시 거부함을 실측.
- **보조 스위트 정합**:
  - `TC-INT-10` `simulate_user_app.py --token won --part won-wallet` **6/6 PASS** (소수점 입력 거부·정수 원 단위 송금·1원 미만 차단).
  - `TC-INT-06` Dual-Anvil 7개 온체인 ERC-20 잔액 **0 wei 오차** 대사 일치.

#### 연계 결함
- 핵심 결함 없음 (단, 시나리오 `#6`/`#9`에서 등록된 반납 주소 및 토큰 단위와 연계되는 클라이언트 버그 `[C-01]`, `[C-02]`는 해당 시나리오에 별도 기록).

---

### 4.6 시나리오 6: 환전 (Sepolia USD → StableNet KRW) — **Fail**

#### 실측 결과 및 증적
- **Track A**: 미포함 (`N/A` — Track A는 단일 StableNet 체인 상용 흐름 기준).
- **Track B — 백엔드(`opsd --dev :8090`) 및 온체인(`P06` Forge) 긍정 실증**:
  - **첫 페어 5만원 캡 초과 차단**: `50 USDC` (`70,000원` @ `1400.00`) 견적 요청 → **`409 FIRST_PAIR_CAP_EXCEEDED`** 정상 차단.
  - **적정액 견적 발급**: `25 USDC` (`35,000원` @ `1400.00`) 견적 요청 → **`200 OK`** (`depositId` 발급, `wonAmount: "3500000"` [0.01원 단위]).
  - **보조 스위트**: `P06` Foundry `DualChainSwapFlow` 포함 **37/37 PASS** (`67.8ms`), `P05` Go `internal/exchange` 포함 4개 패키지 PASS, `TC-INT-06` Dual-Anvil 7대 컨트랙트 + `P07 charge-exchange` 3/3 동시 기동 PASS.
- **Track B — 모바일 클라이언트 서명 경로 3중 파손 실증 (Fail 원인)**:
  - `products/p02-user-app/src/wallet/BoardLife.tsx:1217-1253`의 `signForward()`는 보드(`activeHandle`)가 연결되어 있을 때 `session.signReturnV2` (`0x87`)로 `chainCode = ETHEREUM_SEPOLIA (2)`, `toAddress = quote.chargeDepositAddr`를 전송한다.
  - **C-HAL 실측 실패**: 해당 요청을 `P01-Sim` C-HAL(`:8092`)에 전송한 결과, `products/p01-device-firmware/core/src/nu54_hw_v2.c:260-269`의 정책 검증(등록된 반납 주소 또는 StableNet `authorized_return_vault`만 허용)에 걸려 **`400 RETURN_V2_POLICY_REFUSED`** 반환을 직접 확인하였다.
  - **프로토콜·권한 3중 오류**:
    1. `ChargeDeposit` 입금은 하드월렛 보드 키가 아니라 관광객의 **외부 원래 Sepolia 지갑** 서명이 필요함.
    2. `ChargeDeposit.sol:237`은 EIP-3009 **`ReceiveWithAuthorization`**을 요구하나 `0x87`은 **`TransferWithAuthorization`**(`nu54_hw_v2.c:292`)을 서명함.
    3. 보드 미연결 시 `__DEV__` 빌드에서는 사용자가 입력한 `payerAddress`와 무관하게 하드코딩된 **`DEV_ANVIL_TEST_KEY_HEX`**(`BoardLife.tsx:1249-1250`)로 무음 서명하며, **Release 빌드에서는 `FORWARD_SIGNER_REQUIRED`**(`BoardLife.tsx:1252`)를 던져 외부 지갑(WalletConnect / 브라우저 EIP-3009) 서명 경로가 전무함.

#### 연계 결함
- **`[C-01]` (Critical)** USD→KRW 정방향 환전 서명 경로 3중 파손 및 `__DEV__` Anvil 하드코딩 키 (`BoardLife.tsx:930, 1217-1253`)
- **`[C-04]` (Critical)** 운영 `opsd`의 `Quoter`/`Witness`/`Relayer` 3개 비밀키 단일 프로세스 동거 및 RPC 미설정 시 `SimulatedDualChain` 무음 Mock 폴백 (`ops_v3.go:221-232, 300-308, 350-373`)
- **`[H-05]` (High)** 공개 환전 엔드포인트(`/v2/exchange/{forward,reverse}/{quote,submit}`, `/status/{id}`) 무인증·무속도제한 (`internal/exchange/http.go:105-111`)
- **`[H-06]` (High)** EIP-712 `tokenName`/`tokenVersion` 하드코딩 (`BoardLife.tsx:1241`: `'NU54 Test USD'` v1 하드코딩 vs 실제 Circle Sepolia USDC `'USD Coin'` v2)

---

### 4.7 시나리오 7: 결제 수행 + 즉시 Tax-Free + 에스크로 정산 — **Partial**

#### 실측 결과 및 증적
- **Track A-3 (`--token krwc`, 핵심 결제·에스크로·장애복구 전수 PASS)**:
  | 하위 시나리오 | 소요 시간 | 실측 결과 및 검증 내용 |
  | :--- | :---: | :--- |
  | `pay` | `107s` | QR 체크아웃 **80,000원** 스캔 → 보드 SW1 승인 → `OrderEscrow.lock` 잠금 → 준비 완료 알림 수신 → 수령 확인 즉시 가맹점 정산 완료 |
  | `refuse` | `39s` | 보드 SW2 결제 거절 시 정상 취소 및 잔액 불변 |
  | `over limit` | `33s` | 결제 한도 초과 주문 안전 차단 |
  | `no board` | `43s` | 보드 미연결 상태에서 결제 진행 차단 및 안내 표시 |
  | `lost connection` | `87s` | 서명 직후 BLE 연결 단절 후 재개 시 **이중 서명 프롬프트 없이** 안전 복구 |
- **Track B — 수정 없는 `com.nu54renter` APK (`emulator-5554`) 공개 매장 메뉴 + 즉시 Tax-Free + `FLAG_SECURE` 실증**:
  - 경로: `둘러보기 → 매장 찾기 → NU54 Seoul Flagship Cafe → 메뉴 보고 주문`
  - 실메뉴 **`Single Origin Coffee Beans 250g (22,000원)`** 선택 후 장바구니 진입 → **`TaxFreeCheckoutCard`** 정상 렌더링 확인:
    - 면세 기준액 `15,000원` 충족 자동 판정
    - 공급가 **`20,000원`** / 부가세(즉시 환급 대상) **`2,000원`** 정확 산출
    - 외국인 Opt-in 여권 해시 입력 UI 및 적용 상태 전환 확인
  - **Android `FLAG_SECURE` 화면 캡처 차단 실증**: `track-b/22-tax-free-checkout.png` 및 `track-b/23-tax-free-applied.png` 모두 시스템 레벨 보안 블랙아웃(검정 화면)이 정상 작동함을 확인하였으며, 실제 렌더링된 텍스트·금액·토글 상태는 UI 레이아웃 트리(`android layout`) 덤프로 교차 검증하였다.
  - **Partial 판정 사유**: Track A 상용 결제·에스크로와 Track B 무수정 APK의 공개 매장 메뉴·즉시 Tax-Free 계산/`FLAG_SECURE`는 모두 통과했으나, V3 통합 스택의 수정 없는 에뮬레이터 APK에서 실제 보드 서명(`P01-Sim`)까지 이어지는 결제 완결은 시나리오 `#1`의 연결 갭(`[H-04]`)에 가로막혔다.
- **보조 스위트 정합**: `TC-INT-03` 공개 매장 실메뉴·즉시면세 PASS, `TC-INT-06` `test_order_flow.py --token all` **28/28 flows · 174건 키오스크 요청 0 실패** PASS.

#### 연계 결함
- **`[H-04]`** 에뮬레이터↔`P01-Sim` 미연결로 V3 스택 내 무수정 APK 실서명 결제 미완결
- **`[M-06]`** `FLAG_SECURE` 화면 캡처 차단은 정상 작동하나 접근성 트리(`uiautomator`/`android layout`)에서 여권번호 입력 노드 메타데이터가 읽히므로 `setAccessibilityDataSensitive` 보강 권장
- **`[P04-02]`** 가맹점 키오스크(`P04`) 결제·QR·세션 보안 연계 감사 항목 (상세 분석은 문서 2 참조)

---

### 4.8 시나리오 8: 지도에서 관광지 예약 및 예약금 결제 — **Fail**

#### 실측 결과 및 증적
- **백엔드 mTLS 예약 통합 (`P09↔P05`)**:
  - `scripts/test_travel_booking_integration.py` **18/18 PASS** (`P05 TestTravel*` 4/4 + `P09 places` 14/14, `TC-INT-05`와 일치) — 지점별 mTLS 고객 인증서 전제하의 예약 홀드·잔여 좌석 정원 강제는 정상.
- **Track B — OSM 실지도 + AI 컨시어지 + 운영 에스컬레이션 긍정 실증**:
  - `placesd --dev (:8098)` API: `/v1/regions` **9개 지역**, `/v1/places?region=seoul` **8개 장소**(예약 가능 3곳), 실 OSM 거리 타일 `/v1/map/14/13965/6346.png` **`200 OK` (`38,774B PNG`)**.
  - 무수정 APK (`emulator-5554`): `둘러보기 → 여행지 찾기 → Jung-gu, Seoul → 지도` 진입 시 워터마크 없는 서울 OpenStreetMap 실지도 타일 및 `맛집 Myeongdong ... [면세]` 핀 렌더링 성공 (증적: `track-b/10-osm-map.png`, `track-b/12-map-pin-scrolled.png`).
  - AI 컨시어지 & 에스컬레이션: `이 장소 AI 상담` → `즉시 Tax-Free` 빠른 질문 전송 시 실시간 AI 응답 렌더링 성공 (`track-b/18-ai-concierge-reply.png`), `recordsd` 세션 생성 `200 OK` 및 운영자 에스컬레이션 `200 OK` (`ticketId: 09642df7-44cd-4e17-8430-7647a11b0abc`, `TC-INT-04`의 PII 스크러빙·응급 `119` 0-LLM 단락·운영자 라이브 답변 무새로고침 수신과 정합).
- **Track B — 공개 지도 → 예약 및 예약금 결제 단절 실증 (Fail 원인)**:
  1. **무수정 APK UI 차단**: 지도 핀 → `상세·예약 보기` → `예약 가능한 시간` 탭 시 **`"등록된 고객 자격과 현재 예약 가능 여부를 확인해 주세요."`** 오류 배너 출력 및 예약 불가 (증적: `track-b/16-booking-error-bottom.png`). 원인: `products/p02-user-app/src/travel/TravelHome.tsx:105-138, 692-794`가 공개 관광객 세션 대신 지점별 레거시 mTLS `customer` 프로필(`Http.loadProfile('customer')`)을 강제하며, 결제도 신규 `OrderEscrow` KRWC가 아닌 레거시 `SettlementV2`에 결합되어 있음.
  2. **`opsd --dev` API 실패 실측**: `POST /v2/customer/commerce`에 `{travel: {operation: "options", branch}}` 전송 시 **`400 BAD_REQUEST`** 반환 확인.
  3. **UX 자동 스크롤 결함**: 지역 선택·지도 핀 탭·`상세·예약 보기`·예약 오류 배너가 모두 현재 뷰포트 하단에 렌더링되나 자동 스크롤이 없어 사용자가 버튼을 눌러도 무반응으로 오인함 (`track-b/08`, `11`, `13`, `15`).

#### 연계 결함
- **`[H-03]` (High)** 공개 지도 기반 관광지 예약·예약금 결제 경로 단절 및 `OrderEscrow` KRWC 미연동 (`TravelHome.tsx:105-138, 692-794`)
- **`[M-05]` (Medium)** `TravelHome` 하단 렌더 콘텐츠 자동 스크롤 누락
- **`[P09-H01]`~`[P09-H04]`** `P09` AI 컨시어지·동의 강제·프롬프트/PII 보호·예약 연계 감사 항목 (상세 분석은 문서 2 참조)

---

### 4.9 시나리오 9: 기기 반납·남은 자산 출금·자동 역환전 (KRW→USD) — **Fail**

#### 실측 결과 및 증적
- **Track A-3 (`--token krwc`, 동일체인 반납) — PASS**:
  - `give back` (`199s`): **820,000원** 전액 반납 + 미지원 토큰 **`20.00 tUSDT`** 손실 동의 절차 + 보드 초기화 완료.
- **Track B — C-HAL 정전 내성 & `opsd` 견적 긍정 실증**:
  - **C-HAL 정전 내성 `0x8d` (`power_loss_during_wipe` → `reboot`)**: 초기화 도중 전원 차단 주입 시 `wipeJournalPending: true` (`0x5575` 저널 기록) → 재부팅 시 `recoveredPendingWipe: true`, `deviceMode: 0 (FACTORY)`, `hasWallet: false`, `wipeJournalPending: false` **100% 복구** 실측. (또한 `TC-INT-02`에서 C-HAL 128B `0x8d` Ed25519 증명의 `P05` `200 OK` 승인 및 5종 안티-리플레이 `409 Conflict` 검증 완료.)
  - **`opsd --dev` 역환전 견적**: `20,000원` 역환전 요청 → **`200 OK`** (`usdcAmount: "14285714"`, 즉 `14.285714 USDC`).
- **Track B & 5단계 교차 감사 — 교차체인 역환전·대여 초기화 다중 치명 실패 실증 (Fail 원인)**:
  1. **플레이스홀더 Vault 주소 거부 (`[H-02]`)**: `products/p05-operations-backoffice/internal/exchange/quoter.go:80-81`의 `DefaultDeploymentConfig()`가 플레이스홀더 `returnVaultAddr: 0x0000...8283` / `WonRedeemAddr: 0x0000...11155`를 반환하여, 해당 주소로 `0x87` 서명 요청 시 C-HAL이 **`400 RETURN_V2_POLICY_REFUSED`** 반환 실측. 또한 `deployments/redeem-8283-v2.json`의 Sepolia `ChargeDeposit.setSpender` 제안이 24시간 타임락 `Waiting` 상태(`readyAt: 1796320500`)이며 온체인 환율 허용 폭이 `minRate == maxRate == 140000` (0 bps)으로 고정되어 실시간 환율 변동 시 리버트됨.
  2. **KRWC `10^16×` 중복 스케일링 (`[C-02]`)**: `products/p02-user-app/src/wallet/BoardLife.tsx:1301, 1329`가 18소수점 wei 단위인 `balance.units`를 `remainingWonHundredths`(0.01원 단위 기대)로 전달하면서 동시에 `wonUnitScale = 10^16`을 넘겨 `products/p02-user-app/src/wallet/TripEndReturnScreen.tsx:179, 198`에서 다시 `10^16`을 곱함 → 견적 요청액 및 `0x87` 서명액이 **`10^16`배 왜곡/초과**.
  3. **대여 기기 초기화(`0x8d`) 3중 권한·프로토콜 단절 (`[C-03]`)**:
     - `WalletHome.tsx` → `BoardLife`로 `rentalContext`를 전달하는 호출자가 **0건**이며 `deviceMode`가 `DEVICE_MODE.PERSONAL`로 폴백되어 대여 초기화 UI 자체가 미노출(`BoardLife.tsx:1299`).
     - `nu54_hw_v2.c:829`는 `RENTAL` 모드 초기화에 **64B 운영자 Ed25519 서명(`operator_sig`)**을 필수 요구하나, 앱은 `operatorSig = undefined`로 전송하며 `P05`에도 발급 API 부재(`BoardLife.tsx:1365-1368`).
     - `BoardLife.tsx:1378-1392`가 일반 모바일 `fetch()`로 mTLS 운영자 전용 엔드포인트(`POST /v2/operations/rental/{branch}/{device}/redeem-wipe`, `ops_v3.go:424` `authority.Protect`)를 직접 호출해 운영 환경에서 반드시 거부됨.
  4. **`0x87` `TransferWithAuthorization` 프론트러닝 미아 자금 고착 (`[H-01]`)**: `nu54_hw_v2.c:26-27, 292`가 `ReceiveWithAuthorization` 대신 `TransferWithAuthorization`을 서명하므로 멤풀 선행 실행 시 `RedeemInitiated` 이벤트 없이 KRWC가 `WonReturnVault`로 유입되어 릴레이어가 리버트되고 관광객 자금이 고착될 위험 (`WonReturnVault.sol:227`에 방어용 `initiateRedeemWithReceiveAuthorization` 존재하나 미연동).
  5. **실기기 `0x8d` 정전 복구 영구 브릭 위험 (`[HW-01]`)**: C-HAL 시뮬레이터에서는 `psa_crypto_init()` 선행 제약이 없어 `power_loss_during_wipe → reboot`가 통과했으나, 실기기 `products/p01-device-firmware/app/src/main.c:141`의 `device_pilot_hw_v2_boot_check()`가 `pay_link_init()`(`main.c:148`, `device_setup.c:600` `psa_crypto_init()` 수행) 이전에 `device_spending_remove_seed_and_accounts()` / `device_spending_secrets_absent()`를 호출하여 `PSA_ERROR_BAD_STATE`로 `while (true)` 무한 루프(`main.c:143`)에 진입할 위험.
  6. **`P05` `residualWonAmount="0"` 잔액 검사 우회 (`[P05-02]`)**: `products/p05-operations-backoffice/internal/settlement/rental_redeem.go:859-873`에서 호출자가 `residualWonAmount: "0"`을 명시하면 온체인 `o.Balances.ResidualWon()` 조회를 건너뛰어 잔액이 남은 대여 보드의 역환전을 스킵하고 초기화를 진행할 위험 (`[C-04]`의 `stbClient == nil` 시 `staticBoardBalanceReader`/`staticOpenOrdersChecker` 0-값 폴백과 중첩).

#### 연계 결함
- **`[C-02]`** KRWC `10^16×` 중복 스케일링 (`BoardLife.tsx:1301, 1329`, `TripEndReturnScreen.tsx:179, 198`)
- **`[C-03]`** 대여 초기화(`0x8d`) `rentalContext`/`operator_sig`/mTLS 3중 단절 (`BoardLife.tsx:1299, 1357-1399`, `nu54_hw_v2.c:811-832`, `ops_v3.go:424`)
- **`[C-04]`** `opsd` 3키 동거 및 `stbClient == nil` 무음 0-잔액/0-주문 폴백
- **`[H-01]`** `0x87` `TransferWithAuthorization` 멤풀 프론트러닝 미아 자금 고착
- **`[H-02]`** 플레이스홀더 Vault `0x0000...8283`, Sepolia `setSpender` 타임락 대기, 온체인 환율 0 bps 고정
- **`[HW-01]`** 실기기 `main.c:141` `psa_crypto_init()` 이전 정전 복구 호출로 인한 영구 브릭 위험
- **`[P05-02]`** `rental_redeem.go:859-873` `residualWonAmount="0"` 입력 시 온체인 잔액 조회 스킵

---

## 5. Track A · Track B · 보조 스위트 실행 명령 및 수치 요약표

### 5.1 Track A · Track B 실행 요약

| 구분 | 스위트 / 대상 | 실행 명령 / 기동 구성 | 소요 시간 | 통과 수치 | 비고 |
| :--- | :--- | :--- | :---: | :---: | :--- |
| **Track A-1** | `board_document` | `python3 scripts/simulate_user_app_board_document.py emulator-5554 --postgres-bin /opt/homebrew/opt/postgresql@17/bin` | `211s` (~3.5m) | **6 / 6 PASS** | `logcat` 치명/ANR 0건, 스크린샷 `walk-board-doc/` 8장 |
| **Track A-2** | `mock_board` | `python3 scripts/simulate_user_app_mock_board.py emulator-5554 --postgres-bin /opt/homebrew/opt/postgresql@17/bin` | ~`15m` | **16 / 16 PASS** | `pin change wrong` `117s` 타임아웃 실측, `walk-mock-board/` 20+장 |
| **Track A-3** | `--token krwc` | `python3 scripts/simulate_user_app.py emulator-5554 --postgres-bin /opt/homebrew/opt/postgresql@17/bin --token krwc` | ~`20m` | **16 / 16 PASS** | `pay` `107s`, `give back` `199s`, `walk-krwc/` 25+장 |
| **Track A 합계** | **에뮬레이터 실구동 3종** | 호스트 C 펌웨어 + PG17 + Anvil `8283` + P05 + P07 | **~`38.5m`** | **38 / 38 PASS** | 치명 오류/ANR **0건** |
| **Track B-1** | `P01-Sim` C-HAL (`:8092`) | `products/p01-device-simulator/build/nu54_fw_sim` + `verify_track_b.ts` | <`1m` | 53 C 모듈 실증 | `0x85` 3체인 PASS, `0x87` 정책 거부 2종·정전 복구·비밀 마스킹 실증 |
| **Track B-2** | V3 백엔드 스택 (`:8080`/`:8090`/`:8091`/`:8098`) | `start-demo-stack.sh --with-gateway` + `verify_track_b.ts` | <`1m` | API 실증 완료 | 환전 `409`/`200`, OSM `38,774B PNG`, AI/티켓 `200`, 예약 `400` 실측 |
| **Track B-3** | 무수정 `com.nu54renter` APK | `emulator-5554` + 표준 Metro `:8081` + `NU54_P09_DEV_ORIGIN=http://127.0.0.1:8080` | 인터랙티브 | **23장** 증적 확보 | `OwnerKeys`/`boardLink`/예약 차단 및 OSM·AI·`TaxFreeCheckoutCard`·`FLAG_SECURE` 실증 |

### 5.2 보조 자동화 스위트 실행 결과

| 대상 | 실행 명령 | 소요 시간 | 결과 |
| :--- | :--- | :---: | :--- |
| **`P01-Sim` C-HAL 유닛 + 브리지 E2E** | `make -C products/p01-device-simulator build && make -C products/p01-device-simulator test` | <`2s` | **PASS** (`c_hal_unit` **1/1** 타깃 [세부 6/6], `bridge_e2e` **6/6**) |
| **`P02` 모바일 앱 전체 Jest** | `cd products/p02-user-app && npx jest --no-cache` | `37.85s` | **PASS** (**138/138 suites · 1,612/1,612 tests**) |
| **`P06` 스마트 컨트랙트 스왑·보안** | `FOUNDRY_SOLC="$PWD/cache/solc/solc-0.8.39" FOUNDRY_DYNAMIC_TEST_LINKING=false forge test --root products/p06-stablenet-contracts --match-path "test/{DualChainSwapFlow,WonReturnVault,WonRedeem,ChargeLeakedKeys}.t.sol" -v` | `67.8ms` | **PASS** (**37/37 tests**) |
| **`P05` Go 백엔드 4개 패키지** | `go test -count=1 ./products/p05-operations-backoffice/{cmd/opsd,internal/exchange,internal/commerce,internal/settlement}` | <`5s` | **PASS** (**4/4 패키지 전수 통과**) |
| **`P09↔P05` mTLS 여행 예약 통합** | `POSTGRES_BIN=/opt/homebrew/opt/postgresql@17/bin python3 scripts/test_travel_booking_integration.py` | <`5s` | **PASS** (**18/18**: `P05 TestTravel*` 4/4 + `P09 places` 14/14) |

### 5.3 베이스 커밋 `07758c5` `TC-INT-01`~`10` 상호 참조 매트릭스

[CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md](./CROSS-PRODUCT-INTEGRATION-TEST-REPORT.md)에서 `10/10 PASS` (마스터 매뉴얼 [ALL-PRODUCTS-TEST-CASE-MANUAL.md](./ALL-PRODUCTS-TEST-CASE-MANUAL.md) `75/82` 승격)를 달성한 `TC-INT` 항목과 본 9대 핵심 시나리오 E2E 검증의 대응 관계는 아래와 같다.

| `TC-INT` ID | `07758c5` 통합 결과 | 연계 9대 핵심 시나리오 | 상호 보완 해석 |
| :---: | :---: | :---: | :--- |
| **`TC-INT-01`** | **PASS** (`demo-gateway`·`start-demo-stack.sh`·`15/15`) | `#1`, `#7`, `#8` | 단일 오리진 게이트웨이·동적 필수 서비스·타일 캐시 정상 동작 확인 |
| **`TC-INT-02`** | **PASS** (`0x8d` 128B 증명 `200` + 5종 리플레이 `409`) | `#9` | C-HAL ↔ `P05 opsd` ↔ `P05 Web` 백엔드·운영 콘솔 경로는 정상; 단 모바일 `BoardLife.tsx` 호출 단절(`[C-03]`) 및 실기기 정전 브릭(`[HW-01]`) 추가 발굴 |
| **`TC-INT-03`** | **PASS** (OSM 서울 지도 + 공개 매장 실메뉴 + 즉시면세) | `#7`, `#8` | Track B 무수정 APK의 `NU54 Seoul Flagship Cafe` 22,000원·`TaxFreeCheckoutCard`·`FLAG_SECURE` 실측과 100% 일치 |
| **`TC-INT-04`** | **PASS** (AI 컨시어지·PII 스크러빙·응급 `119`·운영자 라이브 답변) | `#8` | Track B AI 실시간 응답·에스컬레이션 티켓 생성과 정합; 예약 버튼 클릭 이후 레거시 mTLS 차단(`[H-03]`) 별도 포착 |
| **`TC-INT-05`** | **PASS** (`P09↔P05` mTLS 예약 홀드 `18/18`) | `#8` | 백엔드 mTLS 계약은 통과하나 일반 관광객 공개 지도 UI와의 브리지 부재(`[H-03]`) 확인 |
| **`TC-INT-06`** | **PASS** (Dual-Anvil `28/28`·174 req + `P07` 3/3 동시 기동) | `#5`, `#6`, `#7`, `#9` | 온체인 컨트랙트·인덱서·호스트 키오스크 흐름은 무결(0 wei 오차); 단 모바일 환전/역환전 클라이언트 서명·스케일링 결함(`[C-01]`, `[C-02]`) 추가 발굴 |
| **`TC-INT-07`** | **PASS** (`P03` 3-자 Cloud MPC + PG15 `16/16` + 실 세레모니) | *(백엔드 수탁 계층)* | 클라우드 MPC 수탁·복구 계층 정상 (본 보고서의 단말 9대 시나리오 외곽 보증) |
| **`TC-INT-08`** | **PASS** (`P08 marketd` + Anvil `8283` + Keeper 재시작) | *(시장·유동성 계층)* | 격리 마켓 서비스 및 DB 역할 분리 정상 |
| **`TC-INT-09`** | **PASS** (`P10` 적합성 `14/14` + 6-제품 PG15 + Supabase RLS) | 전 시나리오 기반 | 크로스-언어 스키마·ABI 패리티·RLS 격리(`anon_privs=0`) 보증 |
| **`TC-INT-10`** | **PASS** (`P04` 키오스크 + `P02 won-wallet` `6/6` + `P01-Sim` `6/6`) | `#2`, `#3`, `#4`, `#5`, `#7` | `won-wallet`·키오스크 UI·C-HAL 바이트 패리티·6종 장애 주입 정합 확인 |

---

## 6. 테스트 실행 병목 분석 및 70%+ 병렬화 가속 전략

### 6.1 현재 직렬 실행 병목 (~38.5분)

Track A 3종(`board_document` 3.5분 + `mock_board` 15분 + `krwc` 20분 ≈ **38.5분**)이 직렬로 장시간 소요된 근본 원인은 다음 세 가지다:

1. **단일 AVD(`emulator-5554`) 및 고정 포트 경합**: `scripts/simulate_user_app.py`가 단일 에뮬레이터와 하드코딩된 고정 포트(`HOST=8790`, `BUNDLER=8785`, `CONTROL=8791`)를 점유하여 스위트 간 동시 실행이 불가능함.
2. **하드코딩된 장시간 대기(`sleep`) 및 무응답 타임아웃**: `simulate_user_app_walk.py:509`의 고정 `time.sleep(100)`(최대 견적 만료 대기)과 `pin_change_wrong`의 `117초` 무응답 타임아웃(`[M-01]`)이 전체 실행 시간의 상당 부분을 소모함.
3. **비-UI 스위트와의 직렬 파이프라인**: 서로 완전히 독립적인 `P01-Sim`, `P02` Jest, `P06` Forge, `P05` Go, `P09↔P05` 통합 스위트가 UI 테스트와 분리·팬아웃되지 않음.

### 6.2 3단계 병렬화 가속 전략 (38.5분 → 10분 이내, 70%+ 단축)

| 가속 단계 | 핵심 구현 전략 | 예상 소요 시간 | 단축 효과 |
| :--- | :--- | :---: | :--- |
| **1단계: 비-UI 5-way 병렬 팬아웃** | `P01-Sim` (`make test`), `P02` Jest (`--maxWorkers=50%`), `P06` Forge, `P05` Go, `P09↔P05` 통합을 5개 독립 프로세스로 동시 실행 | **1~2분** (동시 완료) | 비-UI 전체 검증 병목 제거 |
| **2단계: 멀티 AVD 4-way 샤딩 + 포트 파라미터화** | 동일 AVD를 `-read-only`로 3~4대(`emulator-5554`, `5556`, `5558`, `5560`) 동시 부팅(Apple Silicon RAM 16GB+ 안정 가동), `simulate_user_app.py`에 `--host-port`/`--bundler-port`/`--control-port` CLI 옵션 도입 및 에뮬레이터별 독립 `adb -s <serial> reverse` 바인딩으로 Track A-1/A-2/A-3/Track B 동시 실행 | **~10분 이내** (최장 샤드 `krwc` 기준) | UI E2E 직렬 38.5분 → 4-way 병렬 축소 |
| **3단계: 가상 시계 점프 + 명시 오류 코드** | `[M-01]` 펌웨어 명시 오류 코드 반환으로 `117s` 타임아웃 제거 + 시뮬레이터 가상 시계 점프(`POST /v2/sim/tick`)로 `time.sleep(100)` 구간을 10초 이내로 단축 | **추가 3~4분 절감** (최종 **6~8분대** 목표) | 전체 스위트 **75%+ 시간 단축** |

> 구체적인 CLI 플래그 변경안, 포트 격리 래퍼 스크립트 설계 및 CI 병렬 매트릭스 블루프린트는 [GAPS-VULNERABILITIES-AND-IMPROVEMENTS.md](./GAPS-VULNERABILITIES-AND-IMPROVEMENTS.md)를 참조한다.

---

## 7. 최종 체크리스트 및 다음 행동 가이드

모든 결함의 상세 위협 모델(STRIDE), 정확한 코드 패치 설계안 및 검증 기준은 [GAPS-VULNERABILITIES-AND-IMPROVEMENTS.md](./GAPS-VULNERABILITIES-AND-IMPROVEMENTS.md)의 **Phase 0 / Phase 1 / Phase 2** 로드맵과 1:1로 연계된다.

### Phase 0 — 즉시 수정 필수 (출시·실기기 전환 차단 해제 / Critical)
- [ ] **`[HW-01]` 실기기 정전 복구 브릭 차단**: `main.c:141` `device_pilot_hw_v2_boot_check()` 실행 전 `psa_crypto_init()` 선행 보장 또는 안전한 초기화 순서 재정렬.
- [ ] **`[HW-02]` `0x85` 서명 알고리즘 정합화**: `seedAccounts.ts:120-164`에 Ed25519(`0x54b3`) 검증 경로를 추가하거나 실기기(`device_install.c:947-962`)·모바일 간 단일 알고리즘 규격 확정 및 크로스-언어 테스트 추가.
- [ ] **`[C-01]` USD→KRW 정방향 환전 서명 경로 재설계**: `BoardLife.tsx:1217-1253`에서 `0x87` 오용 및 `DEV_ANVIL_TEST_KEY_HEX` 무음 서명 제거, 외부 Sepolia 지갑 EIP-3009 `ReceiveWithAuthorization` 서명 연동 구현.
- [ ] **`[C-02]` KRWC `10^16×` 중복 스케일링 수정**: `BoardLife.tsx:1301, 1329` ↔ `TripEndReturnScreen.tsx:179, 198` 간 금액 단위를 명확한 타입(wei vs 0.01원)으로 분리하고 경계값 회귀 테스트 추가.
- [ ] **`[C-03]` 대여 반납·초기화(`0x8d`) 3중 단절 해소**: `WalletHome`→`BoardLife` `rentalContext` 전달, `P05` 운영자 `operator_sig` 발급·위임 워크플로우 정리, 모바일의 mTLS 운영자 엔드포인트 직접 호출 제거.
- [ ] **`[C-04]` `opsd` 3키 프로세스 분리 및 Fail-Closed 강제**: `Quoter`/`Witness`/`Relayer` 키 격리(별도 프로세스/KMS/HSM), RPC 미설정·`stbClient == nil` 시 무음 Mock 및 0-잔액/0-주문 폴백 금지.

### Phase 1 — 운영 전환 전 필수 (High)
- [ ] **`[H-01]` `0x87` → `WonReturnVault` `ReceiveWithAuthorization` 전환**: 펌웨어(`nu54_hw_v2.c:292`)·릴레이어·컨트랙트(`WonReturnVault.sol:227`)를 `initiateRedeemWithReceiveAuthorization`으로 통일하여 멤풀 프론트러닝 차단.
- [ ] **`[H-02]` 역환전 배포 주소·타임락·환율 밴드 정합화**: `quoter.go:80-81` 플레이스홀더 주소 교체, **`2026-12-04 02:55 KST` 이후** Sepolia `ChargeDeposit.setSpender` 실행(`TC-P06-06`), 온체인 환율 허용 폭(`minRate`/`maxRate`) 현실화.
- [ ] **`[H-03]` 공개 지도→관광지 예약·`OrderEscrow` KRWC 연동**: `TravelHome.tsx`에서 레거시 mTLS 고객 자격 없이 공개 예약 조회·홀드·KRWC 예약금 결제 완결.
- [ ] **`[H-04]` 에뮬레이터·`P01-Sim` 개발 브리지 및 보급형 단말 등록 정책 정립**: `__DEV__` 빌드에서 `configureSimV2DevBridge` 활성화 경로 제공 및 `OwnerKeys.kt:64` TEE 미지원 단말 정책 결정.
- [ ] **`[H-05]` / `[H-06]` / `[P05-02]` / `[P09-H01..H04]`**: 공개 환전 API 인증·Rate Limit 적용, EIP-712 `tokenName`/`tokenVersion` 동적 주입, `rental_redeem.go:859-873` `residualWonAmount="0"` 온체인 잔액 검증 우회 차단, `P09` AI·동의 경화 완료.

### Phase 2 — 품질·보안 경화·UX 개선 및 E2E 가속 (Medium & 일정 게이트)
- [ ] **`[M-01]`~`[M-06]` / `[P04-02]` / `[HW-03..05]`**: PIN 변경 오입력 명시 오류 코드(`117s` 제거), `board_host.c` `0x85` 구현, Android BLE/저장소 경화 및 ProGuard/R8 활성화, `TravelHome`/`WalletHome` 스크롤·상태 표시 UX 수정, 여권 입력 필드 접근성 보호(`setAccessibilityDataSensitive`), Gradle 미러 폴백 문서화.
- [ ] **4-way AVD 병렬화 적용**: `simulate_user_app.py` 포트 파라미터화 및 5-way 비-UI 팬아웃으로 회귀 검증 시간을 `38.5분 → 10분 이내`로 단축.
- [ ] **잔여 일정 게이트 이행 (`7/82` 미체크 항목 종결)**: `22:00 KST` 이후 실물 `nRF54L15 DK` 플래싱(`TC-SIM-08`, Phase 0 `[HW-01]`·`[HW-02]` 조치 반영 후 진행 권장), `2026-12-04 02:55 KST` Sepolia `setSpender` (`TC-P06-06`), 클라우드 Supabase/Vercel 배포 및 `08:30 KST` 최종 리허설(`TC-E2E-08`).
