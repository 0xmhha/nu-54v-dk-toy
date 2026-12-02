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

1. **Android 에뮬레이터 실기동 참고**: 현재 호스트의 `emulator-5562`가 `offline` 상태이고 `emulator-5580`이 미기동 상태여서 물리 태블릿(`R83X20CJ5WT`)은 규칙상 건드리지 않았으며, `:app:compileDebugKotlin`(`BUILD SUCCESSFUL`) + 네이티브 브릿지(`CommerceHttp.kt`/`CommerceHttp.h`) 검증 + 실제 `SimV2BridgeClient`↔`serve-v2.ts` 실시간 WS E2E(`2.09ms`)로 검증을 완료했습니다. 에뮬레이터 부팅 후 `adb -s emulator-5580 reverse tcp:8092 tcp:8092`로 `serve-v2.ts`와 즉시 연동할 수 있습니다.
2. **기존 코드 관찰 사항(Design v3.1 범위 외)**:
   - `products/p05-operations-backoffice/internal/commerce/customer_limits.go`의 `TestRateLimiterKeepsABoundedTable`은 Go 맵 무작위 순회 샘플링으로 인한 간헐성(Run A 통과, Run B 1회 실패)이 관찰되었습니다.
   - `docs/publish/09-build-your-own-hardware-wallet.md:62` 및 `docs/content/series/README.md`는 사용자 기존 로컬 편집 파일이므로 규칙상 수정하지 않았습니다(`docs/publish/` 제외 전체 **57,898**개 문서 링크 0오류).
3. **실물 NU-54V-DK 하드웨어 최종 검증(마지막 단계)**:
   - nRF Connect SDK v3.4.2 환경에서 `CONFIG_NU54_HW_V2=y`가 활성화된 `spending.conf` 릴리스 빌드 플래싱 후 실물 4-SW/4-LED 텔레메트리(`0x8c`), PIN 10회 잠금(`0x7fffffff`→`0x7ffffffe`), `0x5575` 전원 차단 복구, 실물 BLE 결제·역환전을 수행하면 전체 하드웨어 수용이 마무리됩니다.
