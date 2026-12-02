# NU-54V-DK Design v3.1 통합 구현 및 독립 검증 결과 보고서

- **작성일**: 2026-12-03
- **마스터 설계 명세**: [SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md](./SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md) (Design v3) 및 [DESIGN-V3.1-GAP-CLOSURE-AND-VERIFICATION.md](./DESIGN-V3.1-GAP-CLOSURE-AND-VERIFICATION.md) (Design v3.1)
- **실행 모델 역할 분리**:
  - **설계·보안 감사 (Carbon 등급 / `pro`)**: 4개 도메인 전수 코드 감사 + Design v3.1 아키텍처·프로토콜·STRIDE·검증 명세 동결
  - **병렬 구현 (Neon 등급 / `inherit`)**: 파일 중복 0건의 6개 배타적 모듈(`G1`–`G6`) 병렬 구현 + `field-purpose.json` 거버넌스 동기화
  - **독립 검증 (Hydrogen 등급 / `flash`)**: Tier 1~5(`V1`–`V4`) 및 공개 시험망 실거래 검증(`V5-Testnet`)

---

## 1. 종합 검증 요약 (Executive Pass/Fail Matrix)

| 검증 계층 | 담당 | 핵심 대상 | 실행 결과 | 비고 / 발견 및 해소 사항 |
| :--- | :---: | :--- | :---: | :--- |
| **Tier 1 (`V1`)** | Hydrogen | C Transport v2 (`-Werror`), P01 펌웨어 호스트 CTest, `@nu54/device-sim` V2, 라이브 `serve-v2.ts` WS/HTTP | **PASS** | C Transport PASS, **71/71 CTest**(+18 파이썬/Go 벡터 스위트) PASS, `device-sim` **28/28 PASS**, 라이브 WS `0x8c` 텔레메트리 **0.80ms/1.13ms**, 120B `0x8d` Ed25519 리플레이 방지 확인 |
| **Tier 2 (`V2`)** | Hydrogen | Foundry 컨트랙트 + 라이브 Dual-Anvil (`11155111`+`8283`) + 라이브 P07 듀얼체인 인덱서 | **PASS** | Foundry **564/564 PASS**(`WonRedeem`/`WonReturnVault`/`DualChainSwapFlow` 24/24 포함), Dual-Anvil 정방향→에스크로→역환전→`WonReturnVault.completeRedeem`(`WonPool` 전액 회수), 라이브 P07 워터마크(`8283@79`, `11155111@12`) + `GET /v2/explorer/exchange` + `?beneficiary=` + `P07_CORS_ORIGIN` 확인 |
| **Tier 3 (`V2`)** | Hydrogen | PostgreSQL 15 전수 마이그레이션(`p03/p05/p07/p08/p09/p10`) + `field-purpose.json` + Go 스위트 | **PASS*** | 6개 제품 전수 마이그레이션(`p05 132`, `p07 023`, `p09 021` 포함) + `assert_field_policy` **100% 일치**, P07 **43/43**, P09 **34/34**, P05 **206+ PASS** (*기존 `customer_limits.go` 맵 무작위 샘플링 기반 `TestRateLimiterKeepsABoundedTable` 1건 간헐성 관찰 — v3.1 외 기존 코드) |
| **Tier 4 (`V3`)** | Hydrogen | 라이브 `opsd --dev` (`:8090`) + `recordsd --dev` (`:8091`) + P05 Ops Web (`:5173`) + **실제 Google Chrome CDP (`:9222`)** | **PASS** | 최초 검증 시 `RentalReturnConsole` `wipeNonce` UI 누락 및 `/favicon.ico` 404 적발 → **즉시 수정 후 재검증 완료**: 신규 프로필 기준 `consoleErrors=0`, `uncaughtExceptions=0`, `http4xx5xx=0`, `favicon404=0`, 15개 탭 전수 렌더링, 즉시 Tax-Free 새로고침 영속성, P09↔P05 양방향 에스컬레이션/운영자 답변 동기화, 120B v2 Ed25519 UI 반납 확정(`200 OK`) 통과 |
| **Tier 5 (`V4`)** | Hydrogen | `@nu54/protocol`, P04 Kiosk, P02 User App, P05 Web, 라이브 P02 `SimV2BridgeClient`↔`serve-v2.ts`, Android Kotlin 빌드, 적합성 및 문서 검사 | **PASS** | `@nu54/protocol` **187/187**, P04 **35/35(281/281)**, P02 **135/135(1,528/1,528)**, P05 Web 빌드+`11/11`, 라이브 WS E2E(**2.09ms/1.39ms**), Android `:app:compileDebugKotlin` **BUILD SUCCESSFUL**, `CommerceHttp.kt`/`CommerceHttp.h` 12개 v3 경로·`PUT`·`404` 확인, 크로스-언어 적합성 **14/14 PASS**, 설계 문서 링크 **57,898건 0오류** |
| **Live Testnet (`V5`)** | Hydrogen | **실제 공개 시험망** StableNet (`8283`) + Ethereum Sepolia (`11155111`) Flow A + Flow B + P07 실이벤트 | **PASS** | 기배포 계약 기반 **10/10 실트랜잭션 전원 `status=1` 채굴**, 정방향 충전(`2 USDC`→`2,800 tKRW`→`ChargeDeposit.complete` WBFT 해시 검증), 즉시 Tax-Free `OrderEscrow tKRW`(`20,000 tKRW` `lock`→`markDelivered`→`release`), **P07 `TestTestnetChainviewSmoke` 실이벤트 3/3 디코딩 통과** (개인키 출력/저장 0건) |

---

## 2. 병렬 구현 요약 (`G1`–`G6` + Coordinator)

| 모듈 | 주요 구현 및 수정 내역 | 검증 수치 |
| :---: | :--- | :--- |
| **`G1`** | `CONFIG_NU54_HW_V2` Kconfig/CMake/spending.conf 연결, `0x7f`/`0x87`(`WonReturnVault` 정책)/`0x88`/`0x89`(P2TR·`1984B` 클램프)/`0x8b`/`0x8c`(`NU54_V2_TELEMETRY_NOTIFY` 실시간 푸시)/`0x8d`(120B 리플레이 방지 프리이미지·`RENTAL`/`PERSONAL` 이중 인증·`main.c` `0x5575` 부팅 Fail-Closed), Ed25519 키 통합, `packages/device-sim/scripts/serve-v2.ts` WS+HTTP 브릿지 | C Transport `-Werror` PASS<br>P01 **71/71 CTest** PASS<br>`device-sim` **28/28** PASS |
| **`G2`** | `WonReturnVault.completeRedeem` 증인/릴레이어 완성, `ErrReceiptNotFinal` HTTP `202` 구분, 동적 가스 추정·`ChargeDeposit.round`·ERC-20 `version()` 조회, `RPCLiquidityReader`, `redeemFromMultipleDeposits`, Reconciler 비중첩 락, 마이그레이션 `132_design_v3_1_hardening.sql`(FK 해제·`tx_hash_*`/`open_orders`·세금 반영 `customer_hold_check`·최소 권한 RBAC), P05 Support HMAC 타임스탬프 강제·`GET /v2/internal/support/tickets/{id}/messages`·`opsd --dev` 전 라우트 패리티 및 Fail-Closed 가드 | `internal/exchange` **11 PASS**<br>`internal/commerce` **PASS**<br>`cmd/opsd` **PASS** |
| **`G3`** | Fail-Closed `RentalRedeemOrchestrator`(키 누락·리플레이·`wipeNonce` 0값 거부, 120B v2 Ed25519 검증), P07 마이그레이션 `023_charge_exchange_dual_chain.sql`(`chainview.chain_watermark` 체인별 독립 파이널리티, `?beneficiary=` 필터 수정, 스트림 자동 부트스트랩, `P07_CORS_ORIGIN` 지원) | `internal/settlement` **38 PASS**<br>`p07-indexer` **43 PASS** |
| **`G4`** | P09↔P05 HMAC 정규화(`"<ts>.<body>"`)·공유 시크릿 로더·엄격 JSON 스키마 일치, `req.Title` PII 마스킹 및 3자리 좌표 마스킹, PG+인메모리 아웃박스 워커 및 운영자 답변 폴러, 마이그레이션 `021_concierge_worker_and_recap.sql`(`external_message_id`, `top_mood`, 오브젝트 삭제/펜스 `profile`/`concierge`/`memory`/`recap` 확장), Fail-Closed `cmd/recordsd/devmode.go` | `p09-travel-ai` **34/34 PASS** (`-race` 포함) |
| **`G5`** | `@nu54/protocol` `commerce-v2.ts` `reserve(..., {touristTaxRefund})`·`reserveWithTax`·`TaxBreakdownJSON` 파싱, Android `CommerceHttp.kt` & iOS `CommerceHttp.h` `PUT`·`404`·12개 P09 v3 경로 허용, P04 Kiosk `MerchantScreen.tsx` 재시도 `reconcile` 면세 선언 보존·`<ReceiptPrint />` 연동, P05 Web 전 화면 `apiFetch` 통일·`StoreState` 취소 갱신·`:8081` 탐색기 기본값·`RentalReturnConsole` `wipeNonce` 입력 및 인라인 파비콘 | `@nu54/protocol` **187/187**<br>`p04-kiosk` **35/35(281/281)**<br>`p05-web` 빌드 + **11/11** |
| **`G6`** | P02 `CustomerOrders`/`OpenOrders`/`OrderPayment` 즉시 Tax-Free 체크아웃·할인 영수증·에스크로 `release` CTA, `hwV2Wire.ts` `FACTORY` 제로 계정·120B 프리이미지·`1984B` 클램프, `simV2Bridge.ts` WS+HTTP 클라이언트, `BoardLife`(`HwMirrorPage` 실시간 스트림, `ChargeSwapLifePage` 서명 연동, `TripReturnLifePage` 보드 선택·`redeem-wipe`·`onOpenRecap`), Travel v3 동의 조회·`tel:` 중복 수정·`onNavigate`·`BigInt` 가드·신규 Jest 3종 | `p02-renter` `tsc`/`eslint` 0오류<br>Jest **135/135 (1,528/1,528)** PASS |
| **Coordinator** | `products/p10-platform/database/field-purpose.json`에 `132`/`023`/`021` 신규 테이블·컬럼 14건(총 274개 규칙) 동기화 | `test_composition.py` **100% PASS** |

---

## 3. 실제 공개 시험망 검증 기록 (`V5-Testnet`: StableNet `8283` + Sepolia `11155111`)

> 모든 키는 저장소 외부 경로에서 메모리 내로만 로드되었으며 개인키 출력·로그·복사는 0건입니다. 배포 계정(`deploy-*`)과 가스 대납 계정(`sponsor-*`), 토큰 발행 계정(`*-owner-*`), 거버넌스 계정(`escrow-governor-*`)을 엄격히 분리했습니다.

### 3.1 Flow A — 정방향 크로스체인 충전 (`Sepolia 11155111` → `StableNet 8283`)
- **Deposit ID**: `0x0f893b0a23e5f89d425ef4263c576314df4b10998f6ffc306205ca4ab0e0def8` (`2.000000 tUSDC` → `2,800.00 tKRW`, `rate = 140000`)

| 단계 | 체인 | 실행 계정 | 트랜잭션 해시 | 블록 | 가스 | 결과 |
| :--- | :---: | :--- | :--- | :---: | :---: | :---: |
| A.1 `TestUSDC3009.mint` (`5 tUSDC`) | `11155111` | `usdc-owner-base` | `0xcd168db318aaeb77d61ef83de4c4d04721d2cfcebd2dc47e8c9723eeccd93606` | `12257836` | `240,719` | `status=1` |
| A.2 `TestKRW3009.mint` (`100,000 tKRW` → `WonPool`) | `8283` | `krw-owner-stablenet` | `0x252d0284450da27a5cb01762317d1b532f5c0d51407000d294d8ac7d93e9f7fb` | `26556597` | `68,437` | `status=1` |
| A.4 `ChargeDeposit.depositWithAuthorization` (`2 tUSDC`) | `11155111` | `sponsor-base` | `0x98a28c59e593cb232a086a53f327bf187a5e037537806911f0c5f417d87d411f` | `12257837` | `1,294,480` | `status=1` (`Deposited`) |
| A.5 `WonPool.pay` (`2,800 tKRW` → `test-holder`) | `8283` | `sponsor-stablenet` | `0xa054d36974eef2287a239020e229f819cccba6dab53e9e59b60c307877918746` | `26556609` | `458,086` | `status=1` (`Paid`) |
| A.6 `ChargeDeposit.complete` (WBFT `headerhash` 검증) | `11155111` | `sponsor-base` | `0x054be8f3d1a677eeec8b1e5e4d182305f9d580ab8815385137ae9d92b261dad6` | `12257838` | `55,209` | `status=1` (`Completed`) |

### 3.2 Flow B — 즉시 Tax-Free `OrderEscrow tKRW` 결제·수령확인 정산 + P07 실이벤트 디코딩
- **Merchant ID**: `0x2ad73090778c41bba9bccd54d59b0df2f928925b2ee62847bd0cff8d728ef67c`
- **Order ID**: `0x1daae7a8b1efd47470740bcc82cdf9ca49a7033dbb1b30080694b027e3036692` (총액 `22,000 tKRW` − 즉시 면세 차감 `2,000 tKRW` = 실결제액 `20,000 tKRW`)

| 단계 | 체인 | 실행 계정 | 트랜잭션 해시 | 블록 | 가스 | 결과 |
| :--- | :---: | :--- | :--- | :---: | :---: | :---: |
| B.1 `OrderEscrow tKRW.configureMerchant` | `8283` | `escrow-governor-stablenet` | `0x2019151c431283ce68f100130fd7f2a1d278220777a3e7daea9c6a4343c71263` | `26556627` | `97,220` | `status=1` |
| B.2 `TestKRW3009.mint` (`30,000 tKRW` → `test-holder`) | `8283` | `krw-owner-stablenet` | `0x7af1c4a9b772e248cad9bee56009d618907536fc29cd2d0ef660dada827a432e` | `26556629` | `34,237` | `status=1` |
| B.4 `OrderEscrow tKRW.lock` (`20,000 tKRW`) | `8283` | `sponsor-stablenet` | `0x568ebf38dabbf4966e6067afdf8d0339508f672c6f74f5f6e89c7cd9c90152ba` | `26556631` | `281,218` | `status=1` (`OrderLocked`) |
| B.5 `OrderEscrow tKRW.markDelivered` | `8283` | `sponsor-stablenet` | `0xc99f3f39063fd4f5f19eace5b5a593526663b251c0fd7e3cc0b788738a372521` | `26556633` | `49,841` | `status=1` (`OrderDelivered`) |
| B.6 `OrderEscrow tKRW.release` (`+20,000 tKRW` 즉시 정산) | `8283` | `sponsor-stablenet` | `0x39c3620a973d06b309c6ec15546127c9c276bf1ceb793242f1817fe7d2894273` | `26556634` | `85,520` | `status=1` (`OrderReleased`) |
| B.7 P07 `test-chainview-testnet` | `8283` | 읽기 전용 | `NU54_TESTNET_SMOKE=1 make -C products/p07-indexer test-chainview-testnet` | `26466649..26556636` | — | **PASS (`3/3` 결제·주문 로그 디코딩)** |

### 3.3 Flow C — 공개 시험망 역환전 계약 배포 · `setSpender` 24h 타임락 제안 · `SettlementV2` 가맹점 · 라이브 P07 듀얼체인 인덱서
- **배포 기록 파일**: `products/p06-stablenet-contracts/deployments/redeem-8283-v2.json`

| 단계 | 체인 | 실행 계정 | 배포 주소 / 식별자 | 트랜잭션 해시 | 블록 | 가스 | 결과 |
| :--- | :---: | :--- | :--- | :--- | :---: | :---: | :---: |
| C.1 `WonReturnVault` 신규 배포 | `8283` | `deploy-stablenet` | `0x105d94e2690E5d672Fbff63C2fc11117527885Ba`<br>(`codehash=0x3cdea4...6e92`) | `0x8880d7dedb58c40019590ada246f799d302ec7e6c22a00ab01e0013a7365e6cf` | `26561012` | `4,769,382` | `status=1` (온체인 키·`reserveSink=WonPool` 일치) |
| C.2 `WonRedeem` 신규 배포 | `11155111` | `deploy-base` | `0x8270890C8F2B84785F42a41cCdD695aaC3fb1053`<br>(`codehash=0xee7631...1033`) | `0x5d030bb27665c6c0036ea1936c5dc9fc87a262acb1f79c372b87a5364b9ffeab` | `12258152` | `29,257,861` | `status=1` (EIP-8037 적용, `sourceVault` 일치) |
| C.3 `ChargeDeposit.propose(setSpender)` | `11155111` | `charge-signer-0`/`1` 서명 + `sponsor-base` 대납 | `action=0x6f5b18...4ce1`<br>`salt=0xa62b63...a489`<br>`readyAt=1796320500` (`lapsesAt=1796579700`) | `0x71dbb457ea3cc7fe438b435408bc1ad904674ed974600b08916e394af8395d3e` | `12258153` | `164,702` | `status=1` (`Waiting`, 24h 타임락 등록 완료) |
| C.4 `SettlementV2.registerMerchant` | `8283` | `v2-governor-stablenet` | `merchantId=0x7ef137...1638` (`active=true, keyVer=1`) | `0x0c3efcd596cc79ea50c3f6a3c695cc0bc48fd5f3b6c769f7b756164d203c7648` | `26561036` | `123,682` | `status=1` (`MerchantConfigured`) |
| C.5 라이브 P07 `charge-exchange` 공개 RPC 동기화 | `8283` + `11155111` | 읽기 전용 (`nu54_p07_ingest` / `nu54_p07_public`) | 워터마크 `8283@26561283`, `11155111@12258102` | `GET/OPTIONS /v2/explorer/exchange` (`200`/`204` + `Access-Control-Allow-Origin`) | `12257837..26556609` | — | **PASS** (Flow A 실예치 `0x0f89...def8` `wonPaid=true`, `state=completed` 두 체인 병합 조회) |

> **24시간 타임락 경과 후 실행 방법 (`2026-12-04 02:55:00 KST` 이후 ~ `2026-12-07 02:55:00 KST` 이전)**:
> 누구나 Sepolia `ChargeDeposit`(`0x5987011531B99084b1ff099Be55fC53833bF704b`)의 `setSpender(0x8270890C8F2B84785F42a41cCdD695aaC3fb1053, 0xee763103e5a90cf2acbf53bdb6e884fd36a0a1f40755583420a1009e9a401033, 0xa62b6314fc629b6ceda5b9f37b0e743802903ff10b748cf2c2ef0c3c054ca489)`를 호출하면 `WonRedeem`이 `ChargeDeposit`의 공식 spender로 활성화됩니다.

---

## 4. 잔여 관찰 사항 및 최종 단계(실물 기기·선택 사항)

1. **Android 에뮬레이터 실기동 (`emulator-5580`) — Section 5에서 해소 완료**: 초기 검증 시 미기동 상태였던 `emulator-5580`을 후속 단계에서 직접 부팅해 P02·P04 최신 디버그 APK 설치, Metro(`:8081`) + 라이브 개발 백엔드(`opsd :8090`, `recordsd :8091`, `serve-v2.ts :8092`) `adb reverse` 연동, UI 렌더링·네비게이션·무크래시 검증을 완료했습니다(물리 태블릿 `R83X20CJ5WT` 미접촉).
2. **기존 코드 관찰 사항 해소 (`customer_limits.go` / PG 롤 충돌 / Forge `1.8.3`) — Section 5에서 해소 완료**:
   - `products/p05-operations-backoffice/internal/commerce/customer_limits.go`의 `TestRateLimiterKeepsABoundedTable` 간헐성은 보유 고객 보호 결정론적 eviction으로 수정해 **50/50 연속 통과**를 확인했습니다.
   - `docs/publish/09-build-your-own-hardware-wallet.md:62` 및 `docs/content/series/README.md`는 사용자 기존 로컬 편집 파일이므로 규칙상 수정하지 않았습니다(`docs/publish/` 제외 전체 **57,898**개 문서 링크 0오류).
3. **실물 NU-54V-DK 하드웨어 최종 검증(마지막 단계 — 인적 개입 필요)**:
   - nRF Connect SDK `v3.4.2` 기반 실기 타깃 3종 빌드(`shipping spending`, `TrustZone --secure-key`, `default dev`)는 **Section 5에서 0오류 컴파일·서명 산출물 검증을 완료**했습니다.
   - 물리 보드 플래싱, 실물 4-SW/4-LED 버튼 수용(`H-04`), PIN 10회 잠금(`0x7fffffff`→`0x7ffffffe`), `0x5575` 전원 차단 복구 및 실물 BLE 결제·역환전은 물리 장비 안전 규칙에 따라 실물 보드 앞에서 수동 수행합니다.

---

## 5. Step 3 · Step 4 후속 구현 및 실타깃 검증 (`D1`–`D5` + Android Emulator)

### 5.1 Step 3 — 에뮬레이터 라이브 UI · iOS BLE/Xcode 빌드 · 펌웨어 `H-06`/NCS `v3.4.2` 실타깃 빌드

| 항목 | 대상 및 변경 파일 | 검증 실행 및 실측 결과 | 판정 |
| :--- | :--- | :--- | :---: |
| **Android Emulator (`emulator-5580`) 라이브 UI 검증** | `p02-user-app` (`com.nu54renter`)<br>`p04-merchant-kiosk` (`com.nu54kiosk`)<br>라이브 `opsd --dev` (`:8090`), `recordsd --dev` (`:8091`), `serve-v2.ts` (`:8092`) | - `./gradlew :app:assembleDebug` 신규 빌드: **P02 BUILD SUCCESSFUL (25s)**, **P04 BUILD SUCCESSFUL (10s)** (`install*` 태스크 미사용)<br>- `Pixel_3a_API_34_extension_level_7_arm64-v8a` `-port 5580` 격리 부팅(물리 태블릿 `R83X20CJ5WT` 완전 미접촉)<br>- `adb -s emulator-5580 reverse` (`8081`/`8090`/`8091`/`8092`) 및 백엔드 `/healthz`·`/v2/sim/state` 확인<br>- **P02**(`pid=2855`): 최초 실행 시 AVD 잔존 `localhost:8785` 디버그 설정으로 인한 RedBox를 UI 덤프로 검출 → `pm clear` 초기화 후 재검증에서 `시작하기 전에` 약관 동의 화면 **27개 UI 노드 정상 렌더링**, 필수 미체크 차단 확인, `fatal/RN-crash = 0`<br>- **P04**(`pid=4633`): `매장 주문` 화면 **17개 UI 노드 정상 렌더링** + `기존 대여 결제` 탭 네비게이션(`NU54 키오스크 / 설정 필요` 5노드 전환) 확인, `fatal/RN-crash = 0`<br>- 종료 후 `emulator-5580` 정지 및 `8081/8090/8091/8092` **ALL_PORTS_FREE** 확인 | **PASS** |
| **iOS BLE `H-05` + Xcode 27.0 시뮬레이터 빌드 (`D4`)** | `products/p02-user-app/ios/NU54Renter/RenterBle.mm`<br>`products/p02-user-app/test/iosBleWindow.test.ts` | - `CBAdvertisementDataManufacturerDataKey` 파싱을 Android(`maker: "4e35<flags>"`)와 동일 포맷으로 구현하여 iOS 스캔 중 SW4 광고 창 상태(열림/닫힘) 판별 패리티 확보<br>- `iosBleWindow.test.ts` **31/31 PASS**<br>- **실제 Xcode 27.0 (`iphonesimulator27.0`)** `xcodebuild -workspace NU54Renter.xcworkspace -scheme NU54Renter -configuration Debug -sdk iphonesimulator -destination 'generic/platform=iOS Simulator' CODE_SIGNING_ALLOWED=NO build`: **`** BUILD SUCCEEDED **`** (`RenterBle.mm`, `CommerceHttp.mm`/`CommerceHttp.h` `arm64`/`x86_64` 경고·오류 0건) | **PASS** |
| **펌웨어 `H-06` + 실제 NCS `v3.4.2` `nu54v_dk` 빌드 (`D3`)** | `products/p01-device-firmware/app/src/{ble_links.h, ble_links.c, device_pilot.c}`<br>`app/CMakeLists.txt`<br>`test/{CMakeLists.txt, test_owner_wait_links.c, test_pilot_session.c}` | - SW4 창 종료(`owner_wait` / `pilot_session`) 시 BLE 광고 데이터를 즉시 갱신하도록 구현 + 호스트 단위 테스트 보강<br>- `app/CMakeLists.txt` 헤더 인클루드 순서 수정(`../core/include` 우선)으로 Zephyr 빌드 시 `nu54_hw_v2.h` 섀도잉 해결<br>- `make -C products/p01-device-firmware lint` 및 `test`: **71/71 CTest PASS** + 18개 Python/Go 스위트 PASS<br>- **`/opt/nordic/ncs/v3.4.2` 실제 `nu54v_dk/nrf54l15` 3종 빌드 0오류 성공 (플래싱 미실행)**:<br>  1) Shipping Spending (`--release --spending --approtect --security-counter=1`, `CONFIG_NU54_HW_V2=y`): `FLASH 417,884/712,560 B (58.65%)`, `RAM 187,436/252 KB (72.64%)`, MCUboot 서명 산출물 확인<br>  2) TrustZone Secure-Key (`--release --spending --secure-key`, `CONFIG_BUILD_WITH_TFM=y`): TF-M `81,016 B (62.79%)`, NS App `317,040 B (24.89%)`, `secure_key_evidence()` PASS<br>  3) Default Dev: `FLASH 19.07%`, `RAM 37.83%` | **PASS** |

### 5.2 Step 4 — 기술 부채 해소 및 `H-08` 계약 주소 롤오버 (`§6.1`–`§6.3`)

| 항목 | 대상 및 변경 파일 | 검증 실행 및 실측 결과 | 판정 |
| :--- | :--- | :--- | :---: |
| **P05 기술 부채 2건 (`D1`)** | `products/p05-operations-backoffice/internal/commerce/customer_limits.go`<br>`rental_close_candidate_test.go`, `rental_collector_test.go`<br>`cmd/opsd/rental_authority_read_test.go` | - `RateLimiter.evict` 결정론적 정리(보유 백오프 클라이언트 보호): `go test -count=50 -run TestRateLimiterKeepsABoundedTable` **50/50 PASS**<br>- PG 클러스터 전역 롤 테스트 고유 접미사 + LIFO `DROP ROLE IF EXISTS` 정리: PG 15 연속 2회 재실행 **충돌 0건, 잔존 롤 0건** | **PASS** |
| **Forge `1.8.3` / CI `1.5.1` 호환 (`D1`)** | `scripts/contract_forge.py` | - `foundry.toml` 미설정 시 `FOUNDRY_DYNAMIC_TEST_LINKING=false`, `FOUNDRY_ISOLATE=false` 자동 적용(`env.setdefault`)<br>- 환경변수 수동 지정 없이 `python3 -B products/p10-platform/harness/run_conformance.py`: **14/14 PASS** (`test_foundry_failure_paths.py`, `test_contract_test_workspace.py`, `test_run_conformance.py` 전원 PASS) | **PASS** |
| **`H-08 §6.3` ABI 매니페스트 패리티 가드 (`D1`)** | `scripts/testnet_consumer_config.py`<br>`products/p10-platform/harness/test_abi_manifest_parity.py` | - `manifest.json` ABI 해시 Fail-Closed 검증 + P07 `decode.go`, P05 `quote.go`, `@nu54/protocol` `commerce-payment.ts`, `testnet_consumer_config.py` 간 크로스-리포 패리티 검사 (**7/7 + 13/13 PASS**) | **PASS** |
| **`H-08 §6.1`·`§6.2` 서명 배포 설정·서명기·서버 (`D2`)** | `packages/protocol/go/deploymentconfig/`<br>`packages/protocol/ts/src/deployment-config.ts`<br>`packages/protocol/vectors/deployment-config.vectors.json`<br>`products/p05-operations-backoffice/cmd/opsctl/main.go`<br>`products/p05-operations-backoffice/cmd/opsd/commerce.go` | - Ed25519 서명 배포 설정 스키마·검증기(Go **20/20 PASS**, TS `@nu54/protocol` **191/191 PASS**, 크로스-언어 테스트 벡터 5 valid + 15 negative)<br>- `opsctl deployment-config sign` & `opsctl deployment-profile sign` (`p07-indexer/pkg/deployment.Verify` 상호 검증 포함 **33/33 PASS**)<br>- `opsd` `P05_DEPLOYMENT_CONFIG_FILE` 요청별 핫리로드 및 Fail-Closed `UNSUPPORTED_CAPABILITY` 응답 (**4/4 PASS**) | **PASS** |
| **`H-08 §6.1` P02 서명 배포 설정 클라이언트 (`D5`)** | `products/p02-user-app/src/merchant/orderPaymentTrust.ts`<br>`products/p02-user-app/src/wallet/{walletStorage.ts, walletAdvice.ts}`<br>`products/p02-user-app/test/deploymentConfigTrust.test.ts` | - 핀 고정 Ed25519 공개키 검증, `version` 롤백 거부, 체인/제네시스 일치 검증, 만료·폐기 Fail-Closed 처리 및 로컬 캐시 저장<br>- `deploymentConfigTrust.test.ts` **30/30 PASS**, P02 전체 Jest **137/137 suites (1,589/1,589 tests) PASS**, `tsc`/`eslint` 오류 0건 | **PASS** |

