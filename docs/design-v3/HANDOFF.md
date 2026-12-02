# NU-54V-DK Design v3 인수인계 문서 (Handoff Document)

> **작성일**: 2026-12-02
> **기준 베이스 커밋**: `6eb869a` (`main`, PR #100)
> **작업 브랜치**: `feat/design-v3-tourist-payments-platform`
> **마스터 설계 문서**: [`docs/design-v3/SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md`](./SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md) (974 lines, Mermaid 다이어그램 8종, STRIDE CISO 위협 모델 및 M1–M6 배타적 소유권 명세 포함)

---

## 1. 완료 범위 요약 (What Is Done)

설계 단계(Pro/Carbon 등급)와 **상호 배타적 6개 모듈 병렬 구현(M1–M6, Neon 등급)** 전 구간이 코드 작성 및 모듈 단위 빌드·테스트 통과까지 완료되었습니다. 기존 동결 체크포인트(`docs/content/planning/design-freeze-checkpoint*.json`)와 과거 이력 SQL 마이그레이션(`P05: 001–130`, `P07: 001–021`, `P09: 001–019`)은 단 한 줄도 수정하지 않았으며 모든 확장은 하위 호환 Additive 방식으로 구현했습니다.

| 모듈 | 담당 범위 | 구현 핵심 요약 | 검증 결과 (실제 실행) | 상태 |
| :--- | :--- | :--- | :--- | :--- |
| **Design** | 통합 아키텍처·프로토콜·CISO·검증 설계 | 비충돌 Opcode(`0x87`–`0x8d`), Dual-Chain 역환전, 즉시 Tax-Free 차감, AI 컨시어지/기억, STRIDE, Mermaid 8종 | 비충돌·문법 감사 통과 (`974` lines) | **완료** |
| **M1** | P01 펌웨어 V2 & `@nu54/device-sim` V2 | `0x87`(다중계정 EIP-3009), `0x88`(Sepolia EIP-1559), `0x89`/`0x8b`(BTC PSBT 반납), `0x8c`(4-SW/4-LED 24B 텔레메트리), `0x8d`(Rental/Personal/Factory 모드 & Crash-Safe Zeroization `0x5575` + 128B 증명), `0x7f` 75B 확장, V2 풀 하드웨어 시뮬레이터(`SpendingDeviceV2`) | CMake `-Werror` 0 경고<br>CTest **69/69 PASS** (macOS PTY 2건 제외)<br>LED 정합성 **8/8 PASS**<br>`device-sim` **22/22 PASS** | **완료** |
| **M2** | P06 역환전 컨트랙트, `contracts-abi`, P07 인덱서 | `RedeemTypes.sol`, `WonReturnVault.sol`(StableNet 8283), `WonRedeem.sol`(Sepolia `ChargeDeposit.spend` 연동), `DeployRedeem.s.sol`, 5종 컨트랙트 Go/TS/JSON ABI, P07 마이그레이션 `022_charge_exchange_index.sql`, 10종 이벤트 디코더 및 `GET /v2/explorer/exchange` | Foundry **149/149 PASS** (신규 24/24 포함, `forge fmt` 0 diff)<br>`contracts-abi` **50파일 검증 PASS**, Go 2/2 & TS 2/2<br>P07 `gofmt`/`go vet`/`go build`/단위테스트 PASS | **완료** |
| **M3** | `@nu54/protocol` & P05 백엔드/환전/즉시 Tax-Free/지원 | TS `commerceInstantTaxBreakdown` & `CommerceOrderState.instantTaxRefund`, Go `protocol/go/charge` EIP-712, 마이그레이션 `131_instant_tax_refund_and_ops.sql`, `internal/exchange`(Quoter/Witness/Relayer/Reconciler + 키 격리 + 6h/1%/120s/5% Circuit Breaker), `internal/commerce/{tax_refund,support_ops}.go`, `internal/settlement/rental_redeem.go`, `opsd --dev` | `@nu54/protocol` **180/180 PASS** (`tsc` 0 오류)<br>`protocol/go` **34/34 PASS**<br>P05 Go **139 PASS** (0 fail)<br>**실제 PostgreSQL 17.10** (`001`–`131` 전수 적용 + 4종 PG 통합테스트 PASS) | **완료** |
| **M4** | P09 Travel AI·컨시어지·추천·동선/기억 | 마이그레이션 `020_travel_concierge_and_memories.sql`, 여행자 프로필(`profile.go`), 하이브리드 추천(70% 결정론 + 30% PII 제거 Ollama 폴백), 이중언어 AI 실시간 컨시어지 및 긴급 플레이북(`112`/`119`/`1330`) + HMAC-SHA256 P05 에스컬레이션 아웃박스(`concierge.go`), Haversine 근거리 탐색(`nearby.go`), 여행 동선/기억 저널 & Trip Recap(`memories.go`) | **실제 PostgreSQL 17** (`001`–`020` 전수 적용)<br>`gofmt`/`go vet`/`go build` 0 오류<br>P09 Go **22 PASS** (places 4 + records 18, 0 fail) | **완료** |
| **M5** | P05 운영 웹 콘솔 & P04 키오스크 앱 | P05 Web: `StoreState`/`MenuTax` 즉시 Tax-Free 정책·실시간 미리보기, `ExchangeOps.tsx`(환전/풀/서킷브레이커), `SupportQueue.tsx`(상담원 에스컬레이션 큐), `RentalReturnConsole.tsx`(대여 반납·역환전·`0x8d` 증명), Vite 프록시/`opsd --dev` 호환.<br>P04 Kiosk: `TaxRefundBanner.tsx`(한/영 즉시 Tax-Free 체크아웃, `passportDigest` 해시, `netPayable` 에스크로 서명·영수증) | P05 Web `tsc` 0 오류, `vite build` PASS, **10/10 테스트 스위트 PASS**<br>P04 Kiosk `tsc` 0 오류, ESLint 0 오류, Jest **34/34 스위트 (277/277 테스트) PASS** | **완료** |
| **M6** | P02 관광객 모바일 슈퍼앱 | `hwV2Wire.ts`(`0x7f` 71/72/75B, `0x87`–`0x8d`), `BoardHardwareMirror.tsx`(4-SW/4-LED 디지털 트윈), `ChargeSwapScreen.tsx`(Sepolia USDC→KRWC 충전), `TripEndReturnScreen.tsx`(출국 잔여 KRWC 역환전 + `0x8d` 반납 초기화), `TaxFreeCheckoutCard.tsx`(즉시 세금 차감 체크아웃 & 수령확인 `release` 안내), `TravelProfileScreen`/`TravelConciergeScreen`/`TravelMemoriesScreen` | P02 `tsc --noEmit` 0 오류<br>Jest **132/132 스위트 (1,510/1,510 테스트) PASS** (0 fail) | **완료** |

---

## 2. 남은 작업 및 우선순위별 인수인계 백로그 (Next Steps)

사용자 요청에 따라 M6 완료 시점에서 인수인계·커밋·PR을 우선 진행했으며, **통합 마감(Integration) 및 독립 검증(Hydrogen Tier E2E + Chrome DevTools CDP + 에뮬레이터/실기)** 이 아래 순서로 남아 있습니다.

### Priority 1: 모노레포 통합 마감 (30분~1시간)
1. **P10 마이그레이션 필드 정책 메타데이터 등록**:
   - `products/p10-platform/database/field-purpose.json`에 신규 마이그레이션(`P05: 131`, `P07: 022`, `P09: 020`)으로 추가된 테이블·컬럼의 목적/민감도 메타데이터를 등록하고 `python3 products/p10-platform/database/migrate.py {p05,p07,p09}` 및 `products/p10-platform/database/test_composition.py` 통과를 확인합니다.
2. **P02 신규 UI 전용 추가 단위 테스트 보강 (선택·권장)**:
   - M6에서 프로덕션 코드와 타입체크는 완료되었으나 즉시 인수인계 요청으로 보류된 2개 테스트 파일을 추가합니다:
     - `products/p02-user-app/test/taxFreeCheckout.test.tsx` (`TaxFreeCheckoutCard` 15,000원 경계값·옵트인/아웃·해시 여권 검증)
     - `products/p02-user-app/test/travelConciergeAndMemories.test.tsx` (`TravelProfileScreen`, `TravelConciergeScreen` 긴급번호/에스컬레이션, `TravelMemoriesScreen` 리캡)
3. **모노레포 전체 게이트 실행**:
   - `make docs-check` (특히 `scripts/check_markdown_links.py`에 `docs/design-v3/` 링크 검증 포함 확인)
   - `make conformance` (`products/p10-platform/harness/run_conformance.py`)
   - `make lint` 및 `make test`
   - 참고: 로컬 Homebrew `forge 1.8.3` 환경에서는 `FOUNDRY_SOLC="$PWD/cache/solc/solc-0.8.39" FOUNDRY_DYNAMIC_TEST_LINKING=false FOUNDRY_ISOLATE=false` 환경변수가 필요합니다(CI의 Foundry 1.5.1과 기본값 차이).

### Priority 2: 독립 검증 — Hydrogen Tier (로컬 서버 + Dual-Anvil + Chrome DevTools CDP)
마스터 설계 문서 제10장([Verification Matrix](./SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md#10-독립-검증-계획-hydrogen-tier-verification-matrix))에 따라 독립 QA 에이전트(`Model: "flash"` / Hydrogen 등급)로 아래 4단계를 수행합니다.

1. **Dual-Anvil 크로스체인 E2E 검증**:
   - Anvil-A (`anvil --chain-id 11155111 --port 18545`) + Anvil-B (`anvil --chain-id 8283 --port 18546`) 기동
   - `DeployRedeem.s.sol` 및 기존 Charge/OrderEscrow 배포 후 `ChargeDeposit.setSpender(WonRedeem, codehash)` 등록
   - 실제 트랜잭션으로 `Sepolia USDC 예치 -> WonPool.pay(KRWC) -> OrderEscrow 즉시 Tax-Free 차감 결제 & markDelivered/release -> WonReturnVault 0x87 역환전 -> Witness -> WonRedeem -> ChargeDeposit.spend(Sepolia USDC 회수)` + P07 `indexer charge-exchange` 인덱싱 0 실패 검증
2. **로컬 실서버 + 실제 Google Chrome (CDP) 운영 웹 검증**:
   - 로컬 서버 기동:
     ```bash
     # 터미널 1: P05 백엔드 (로컬 dev 모드 또는 PostgreSQL 17 연동)
     cd products/p05-operations-backoffice && P05_DEV_MODE=1 go run ./cmd/opsd --dev --listen 127.0.0.1:8090
     # 터미널 2: P05 운영 웹 (Vite dev 서버, /v2 -> 127.0.0.1:8090 프록시)
     corepack pnpm --filter @nu54/p05-backoffice-web dev --port 5173
     ```
   - `/Applications/Google Chrome.app/Contents/MacOS/Google Chrome --remote-debugging-port=9222`로 Chrome DevTools Protocol 연결 후:
     - 콘솔 오류 0건 및 네트워크 4xx/5xx 0건 확인
     - `매장 상태·면세` 탭: 면세판매장 지정 + 즉시 Tax-Free 토글 저장 및 새로고침 영속성 확인
     - `환전·유동성 풀` 탭: 환율/풀 잔액/스왑 이력 조회 및 서킷 브레이커 Trip/Reset 동작 확인
     - `관광객 상담 큐` 탭: `POST /v2/internal/support/escalate`로 P09 에스컬레이션 티켓 주입 후 배정·답변·해결 동작 확인
     - `대여 반납·초기화` 탭: 미결 주문 0건 확인 -> 잔여 KRWC 역환전 -> `0x8d` 128B Wipe 증명 검증 확인
3. **모바일(P02) & 키오스크(P04) 에뮬레이터 검증**:
   - 현재 개발 호스트 macOS에는 **Android Studio/SDK (`adb`, `emulator`) 및 `Xcode.app`이 미설치** 상태입니다(`/Library/Developer/CommandLineTools`만 존재).
   - Android SDK/AVD 또는 Xcode Simulator 설치 후, `packages/device-sim/src/v2` (`SpendingDeviceV2`)와 로컬 `opsd` + `recordsd`를 연결하여 P02/P04 에뮬레이터 E2E 시나리오를 실행합니다.
4. **실물 NU-54V-DK 하드웨어 테스트 (최종 단계)**:
   - nRF Connect SDK v3.4.2 환경에서 `python3 products/p01-device-firmware/scripts/fw.py build --release --spending --approtect --security-counter=N` 빌드 및 플래싱
   - 실물 보드 4-SW/4-LED 텔레메트리(`0x8c`), PIN 10회 잠금(`0x7fffffff`) -> SW1 전용 반납(`0x7ffffffe`), 전원 차단 복구(`WIPE_JOURNAL_UID=0x5575`), 실물 BLE 결제·역환전 검증

---

## 3. 중요 아키텍처 제약 및 주의사항 (Critical Gotchas)

| 항목 | 주의사항 |
| :--- | :--- |
| **BLE Opcode 비충돌 규칙** | `0x86`은 기존 `NU54_OWNER_DOCUMENT_OP`, `0x8a`는 기존 `NU54_SPEND_PIN_CHANGE_OP`가 점유 중입니다. 신규 V2 Opcode는 반드시 `0x87`, `0x88`, `0x89`, `0x8b`, `0x8c`, `0x8d`만 사용합니다(`nu54_hw_v2.c`에 컴파일 타임 `_Static_assert`로 강제됨). |
| **`0x7f` 상태 응답 호환성** | 기존 앱은 `71B` 또는 `72B(payload[71] === 1)`만 허용합니다. V2 확장(`75B`)은 `byte[71]`의 `bit 7(0x80)`이 설정된 경우에만 사용하며, 레거시 보드와 100% 호환됩니다. |
| **즉시 Tax-Free Opt-In 경계** | 가맹점 `taxFreeShop` 지정 + `instant_refund_enabled = true` + 관광객 `touristTaxRefund.eligible = true` + 15,000원 이상 조건을 모두 충족할 때만 `netPayable = gross - vatEligible` 차감이 적용됩니다. 비활성 매장은 기존 Display-Only 동작과 100% 동일합니다. |
| **PostgreSQL 보안 규칙** | P05(`131`), P07(`022`), P09(`020`)의 모든 신규 테이블은 `PUBLIC` 및 런타임 Role의 직접 접근을 `REVOKE`하고 `SECURITY DEFINER SET search_path = pg_catalog, pg_temp` 함수 또는 `security_barrier = true` 뷰로만 노출합니다. |
| **CTest macOS 샌드박스 제한** | `offline_recovery_accessory_transport`, `hd_accessory_independent_backup` 2건은 `os.ttyname` PTY 호출 때문에 샌드박스 내부에서 실패하며, 비샌드박스 호스트에서는 정상 동작합니다. |
| **개발 전용 모드 보안 경고** | `P05_DEV_MODE=1` / `opsd --dev`는 로컬 테스트 및 Chrome DevTools 검증 전용이며, 운영/스테이징 환경에서는 절대 활성화하지 않습니다. |

---

## 4. 주요 변경 파일 인덱스

- **설계·인수인계 문서**: `docs/design-v3/{SYSTEM-ARCHITECTURE-AND-PROTOCOL-DESIGN.md,HANDOFF.md}`
- **M1 (Firmware & V2 Sim)**: `packages/protocol/c/include/nu54_hw_v2.h`, `products/p01-device-firmware/{core,app,test}/*`, `packages/device-sim/src/{index.ts,v2/*}`, `packages/device-sim/test/spendingDeviceV2.test.ts`
- **M2 (Contracts, ABI & P07)**: `products/p06-stablenet-contracts/{src/charge/{RedeemTypes,WonRedeem,WonReturnVault}.sol,script/DeployRedeem.s.sol,test/{WonRedeem,WonReturnVault,DualChainSwapFlow}.t.sol}`, `packages/contracts-abi/{abi,go,ts,tools}/*`, `products/p07-indexer/{migrations/022_charge_exchange_index.sql,internal/ingest/charge_events*,internal/chainview/{charge_exchange*,public_charge.go,public.go,explorer.go},cmd/indexer/*}`
- **M3 (Protocol & P05 Backend)**: `packages/protocol/ts/src/{commerce-tax.ts,commerce-v2.ts}`, `packages/protocol/go/charge/*`, `products/p05-operations-backoffice/{internal/store/migrations/131_instant_tax_refund_and_ops.sql,internal/commerce/{tax_refund*,support_ops*,order_state.go,store.go,http.go,customer_entrance.go},internal/exchange/*,internal/settlement/rental_redeem*,cmd/opsd/*}`
- **M4 (P09 Travel AI)**: `products/p09-travel-ai/{migrations/020_travel_concierge_and_memories.sql,internal/places/nearby*,internal/records/{profile*,concierge*,memories*,recommendation.go,consent.go},cmd/recordsd/main.go}`
- **M5 (P05 Ops Web & P04 Kiosk)**: `products/p05-operations-backoffice/web/{src/{App,BranchPicker,OperatorHome,StoreState,MenuTax,MenuOptions,Fleet,ExchangeOps,SupportQueue,RentalReturnConsole}.tsx,src/{api,taxes,exchangeOpsLogic,supportQueueLogic,rentalReturnLogic}.ts,test/*}`, `products/p04-merchant-kiosk/{src/kiosk/{TaxRefundBanner.tsx,MerchantScreen.tsx,pay.ts,receipt.ts,ReceiptPrint.tsx},src/{App.tsx,DigitalReceiptView.tsx},test/instantTaxRefund.test.tsx}`
- **M6 (P02 Mobile App)**: `products/p02-user-app/{src/wallet/{hwV2Wire.ts,BoardHardwareMirror.tsx,exchangeClient.ts,ChargeSwapScreen.tsx,TripEndReturnScreen.tsx,ownerWire.ts,ownerSession.ts,seedAccounts.ts,BoardLife.tsx,WalletHome.tsx},src/merchant/{TaxFreeCheckoutCard.tsx,CustomerOrders.tsx,OrderPayment.tsx,OpenOrders.tsx},src/travel/{travelV3Client.ts,TravelProfileScreen.tsx,TravelConciergeScreen.tsx,TravelMemoriesScreen.tsx,TravelHome.tsx,TravelMap.tsx,TravelPrivate.tsx,privateClient.ts},test/{hwV2Wire.test.ts,chargeAndTripReturn.test.tsx}}`
