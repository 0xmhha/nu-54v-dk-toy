# NU-54V-DK 10+1 제품 SaaS · 스테이징 · 라이브 데모 통합 배포 Runbook

이 문서는 모노레포 `products/` 아래 **10개 전체 제품(`P01`~`P10`)과 C-HAL 하드웨어 시뮬레이터(`P01-Sim`)**를 아우르는 **단일 진실 소스(Single Source of Truth) 배포·운영 매뉴얼**이다.  
2026-12-03 밤(22:00 KST 실물 보드 수령·플래싱) → 2026-12-04 02:55 KST(Sepolia 타임락 해제) → 09:00 KST 라이브 데모 시연 절차는 물론, 모든 백엔드 데몬·DB 롤·빌드타임 URL 의존성·사전 게이트 및 무료 티어(Free Tier) 아키텍처 패턴을 100% 실제 소스 코드 기준으로 정리한다.

> [!CAUTION]
> **보안 불변식**: 어떠한 단계에서도 실제 개인키(Private Key), 니모닉 시드, 패스프레이즈, DB 비밀번호를 터미널 명령어 인자(`postgresql://user:pass@...`), `.env.example`, Git 커밋, 로그에 남기지 않는다.
> - PostgreSQL 인증은 **`PGSERVICEFILE` + `PGPASSFILE`(`chmod 0600`)**만 사용한다.
> - 이더리움 서명은 **암호화된 키스토어(`~/.nu54/keystores/`) + Keychain + 임시 `0600` `--password-file`**만 사용한다.
> - `opsd --dev`와 `recordsd --dev`는 프로덕션 DB 환경변수가 하나라도 설정되었거나 비-루프백(`0.0.0.0`) 바인딩이 요청되면 **즉시 기동을 거부(fail-closed)**한다.

---

## 목차

- [1. 전체 10+1 제품 배포 인벤토리 (Master Inventory)](#1-전체-101-제품-배포-인벤토리-master-inventory)
- [2. 제품 간 배포 URL 의존성 그래프(DAG) 및 빌드타임 주입 매트릭스](#2-제품-간-배포-url-의존성-그래프dag-및-빌드타임-주입-매트릭스)
- [Part 1. Supabase Free Tier DB 구축, 마이그레이션, PostgREST 격리](#part-1-supabase-free-tier-db-구축-마이그레이션-postgrest-격리)
- [Part 2. Vercel Free Tier 배포 (`P05 Operations Backoffice Web`)](#part-2-vercel-free-tier-배포-p05-operations-backoffice-web)
- [Part 3. Go 백엔드 데몬, 단일 오리진 게이트웨이, P06 컨트랙트, 02:55 KST 타임락 해제](#part-3-go-백엔드-데몬-단일-오리진-게이트웨이-p06-컨트랙트-0255-kst-타임락-해제)
- [Part 4. 제품별 상세 운영 가이드 (P07, P09, P05 확장, P08, P03, P10)](#part-4-제품별-상세-운영-가이드-p07-p09-p05-확장-p08-p03-p10)
- [Part 5. Phone (`P02`) 및 Tablet (`P04`) Android 빌드, 프로비저닝, 연결](#part-5-phone-p02-및-tablet-p04-android-빌드-프로비저닝-연결)
- [Part 6. 22:00 KST 실물 보드 플래싱, 08:30 최종 점검, 09:00 라이브 데모 및 폴백](#part-6-2200-kst-실물-보드-플래싱-0830-최종-점검-0900-라이브-데모-및-폴백)
- [Part 7. DevOps 및 SaaS 아키텍처 개선 제안 (Free Tier 및 라이브 데모 안정성)](#part-7-devops-및-saas-아키텍처-개선-제안-free-tier-및-라이브-데모-안정성)

---

## 1. 전체 10+1 제품 배포 인벤토리 (Master Inventory)

아래 표는 [`products/`](../../products/README.md) 아래 **10개 제품 + 1개 시뮬레이터**의 모든 바이너리·포트·DB 스키마/롤·업스트림/다운스트림·데모 우선순위를 정리한 것이다.

| 제품 | 폴더 | 실행 바이너리 / 진입점 | 실행 티어 · 기본 바인드 | DB 스키마 & 최소권한 롤 (Code-Verified) | 필수 외부 / 업스트림 입력 | 다운스트림 소비자 | 데모 우선순위 |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **P01** | [`p01-device-firmware`](../../products/p01-device-firmware/README.md) | Zephyr 앱 (`scripts/fw.py`, `scripts/verify_board_release.py`) | 물리 nRF54L15 DK (`nu54v_dk/nrf54l15/cpuapp`), BLE GATT + NFC/SW1..4 | N/A (PSA ITS 온보드 플래시) | `NU54_SIGNING_KEY`, `NU54_INSTALL_AUTHORITY_HEX`, `NU54_COMMISSIONED_WALLET_CHAINS=1` | `P02` (BLE), `P04` (BLE) | **Core (P0)** (22:00 실기 수령 후) |
| **P01-Sim** | [`p01-device-simulator`](../../products/p01-device-simulator/README.md) | `build/nu54_fw_sim` + `bridge/server.ts` | Mac 루프백 `127.0.0.1:8092` (HTTP + WS `/v2/sim`, `/v1/nus`) | N/A (`build/flash.bin` PSA ITS 에뮬레이션) | CMake C-HAL 빌드 + Node (`--experimental-strip-types`) | `P02` (`SimV2BridgeClient`), 브라우저 보드 UI (`/`) | **Core (P0)** (22:00 전 & 현장 폴백) |
| **P02** | [`p02-user-app`](../../products/p02-user-app/README.md) | Android APK (`com.nu54renter`) / iOS 앱 | 실물 Phone (USB `adb reverse` 또는 HTTPS/WSS + BLE) | 로컬 Keystore / SharedPreferences | `NU54_P09_PUBLIC_ORIGIN`, `NU54_INSTALL_AUTHORITY_HEX`, `NU54_CUSTOMER_ORDER_BUILD`, `nu54P03Profile`, `nu54MarketProfile`, StableNet/Sepolia RPC | 사용자, `P01`, `P04`, `P05`, `P09`, `P08`, `P03` | **Core (P0)** |
| **P03** | [`p03-cloud-mpc-wallet`](../../products/p03-cloud-mpc-wallet/README.md) | `mpc-coordinator`, `mpc-participant`(x3), `mpc-oidc-gateway`, `mpc-lab-gateway`, `mpc-roster`, `mpc-mobile` | Cloud/Staging TLS 1.3 (코디네이터 + 참여자 A/B/C + 4개 분리 HTTPS 오리진) | `wallet_mpc` (`nu54_p03_service` → `nu54_p03_app`) | `P03_DATABASE_URL`, A/B/C mTLS 인증서·SPKI 핀, OIDC IdP (`Google`/`Apple`) 또는 `mpc-lab-gateway` | `P02` (`nu54P03Profile`, `nu54P03Libs`), `P08` 학습 지갑 옵션 | **Extended (P1)** |
| **P04** | [`p04-merchant-kiosk`](../../products/p04-merchant-kiosk/README.md) | Android APK (`com.nu54kiosk`), `scripts/provision-dev.ts`, `scripts/anchor-server.ts` (`:8095`) | 실물 Tablet + 선택 Mac `anchor-server.ts` (`127.0.0.1:8095`) | 로컬 AndroidKeyStore | `provision-dev.ts` (`--attestation`, `--rpc`, `--indexer` v1, `--anchor-url`) | 가맹점 점원, `P01` (BLE), `P05`, `P07` | **Core (P0)** |
| **P05** | [`p05-operations-backoffice`](../../products/p05-operations-backoffice/README.md) | `opsd` (`:8090`), `opsctl`, `rental-collect`, `verify-firmware`, `visit-issuer`, `visit-benefit`, `visit-benefit-read` (`:8108`), `web/` (Vercel `/ops/`) | Go API (`127.0.0.1:8090`, 고객 입구 `P05_CUSTOMER_ADDR`) + Vercel Static SPA (`/ops/`) | `ledger` (`nu54_p05_commerce`, `nu54_p05_exchange`, `nu54_p05_support` → `nu54_p05_app`; 외 15개 분리 롤) | `P05_OPERATOR_ORIGIN`, `P05_STABLENET_RPC_URL`, `P05_SEPOLIA_RPC_URL`, `P05_DEPLOYMENT_CONFIG_FILE`, `P05_SUPPORT_ESCALATION_HMAC_KEY`, (mTLS 시 `P05_*_DATABASE_URL`) | `P05 Web`, `P02`, `P04`, `P09 recordsd`, `P07` | **Core (P0)** (`opsd` + Web) / **Extended (P1)** (`visit-*`, `rental-collect`) |
| **P06** | [`p06-stablenet-contracts`](../../products/p06-stablenet-contracts/deployments/README.md) | Solidity 0.8.39 / Foundry (`8283.json`, `8283-v2.json`, `charge-deposit.json`, `redeem-8283-v2.json`) | 온체인: StableNet (`8283`) + Sepolia (`11155111`) | 온체인 상태 | StableNet RPC (`https://api.test.stablenet.network/`), Sepolia RPC (`https://ethereum-sepolia-rpc.publicnode.com`) | `P05`, `P07`, `P02`, `P04`, `P01` | **Core (P0)** (기배포 완료 + `02:55 setSpender` 실행) |
| **P07** | [`p07-indexer`](../../products/p07-indexer/README.md) | `indexer` 8개 모드: `run`(v1 `:8080`), `charge-exchange`(`:8081`), `chainview`, `public-receipts`(`:8081`), `explorer-operations`(`:8444` mTLS), `evidence`(`:8443` mTLS), `rental-generation`(`:8445` mTLS), `prove-absence` | Go 데몬 (데모는 `charge-exchange` `127.0.0.1:8081`; v1/chainview/mTLS 별도 기동 가능) | `chainview` (`nu54_p07_ingest` → `nu54_p07_ingest_app`, `nu54_p07_public` → `nu54_p07_public_app`, `nu54_p07_explorer` 등) + `public` (`nu54_p07_legacy`) | `P07_CHAINVIEW_DATABASE_URL`, `P07_PUBLIC_DATABASE_URL`, `P07_EXCHANGE_*_RPC`, `P07_CORS_ORIGIN`, (chainview 시 `P07_CHAINVIEW_PROFILES`), (v1 시 `P07_DATABASE_URL`, `P07_DEPLOYMENT`) | `P05 Web` (`VITE_EXPLORER_BASE`), `P04` (`--indexer`), `P05 opsd` | **Core (P0)** (`charge-exchange`) / **Extended (P1)** (`chainview`, v1 `receipts`) |
| **P08** | [`p08-market-services`](../../products/p08-market-services/README.md) | `marketd` 7개 모드: `deploy`, `serve` (`127.0.0.1:8284`), `keeper`, `keeper-once`, `inspect`, `ops` (`127.0.0.1:8286` mTLS), `mobile-profile` | Mac/로컬 루프백 Go 서비스 + 격리 8283 Anvil | `market` (`nu54_p08_keeper` → `nu54_p08_keeper_app`, `nu54_p08_inspector` → `nu54_p08_inspector_app`) | `P08_RPC` (`deploy`는 루프백 8283 필수), `P08_PROFILE`, `P08_QUOTE_KEY`, `P08_KEEPER_KEY`, `P08_OPS_*` | `P02` MarketLab (`nu54MarketProfile`), 운영 브라우저 (`:8286`) | **Extended (P1)** |
| **P09** | [`p09-travel-ai`](../../products/p09-travel-ai/README.md) | `recordsd` (`--dev` `:8091` / mTLS `:8099`), `placesd` (`:8098`), `processor`, `erasured` (`:8101` mTLS), `erase-worker` | Go 마이크로서비스 5종 (데모 핵심은 `recordsd --dev :8091` + 선택 `placesd :8098`) | `travel` (`nu54_p09_public`, `nu54_p09_publisher`), `travel_private` (`nu54_p09_private_user`→`nu54_p09_app`, `nu54_p09_processor` 등), `travel_erasure` (`nu54_p09_erasure_*`) | `recordsd`: `--p05-url`, `--hmac-key`, (`P09_PRIVATE_DATABASE_URL`, `P09_CONTENT_KEY`, `P09_LOCAL_AI_ENDPOINT`); `placesd`: `-trust-key`, `P09_DATABASE_URL`, `P09_MAP_DIR` | `P02` (공개 탐색 `NU54_P09_PUBLIC_ORIGIN`, 컨시어지/메모리/동의), `P05` (HMAC 에스컬레이션) | **Core (P0)** (`recordsd --dev`) / **Extended (P1)** (`placesd`, `processor`, `erasured`, `erase-worker`) |
| **P10** | [`p10-platform`](../../products/p10-platform/Makefile) | `migrate.py`, `run_conformance.py`, `test_abi_manifest_parity.py`, `recover.py`, `cutover.py`, `fleet_portal.py`, `verify_board_release.py` | CLI / CI / 사전 검증 게이트 (상시 웹 데몬 없음; 선택 `fleet_portal.py`/`:8446`) | `platform`, `privacy_ops` (`nu54_p10_recovery_route_only`, `nu54_p10_recovery_worker`, `nu54_p10_fleet_*`) | `PGSERVICEFILE` + `PGPASSFILE`, `field-purpose.json`, `abi/manifest.json` | 모든 제품 스키마·ABI·릴리스·복원 게이트 | **Pre-Deploy Gate** |

---

## 2. 제품 간 배포 URL 의존성 그래프(DAG) 및 빌드타임 주입 매트릭스

모바일 APK(`P02`, `P04`)와 Vercel 프론트엔드(`P05 Web`)는 **빌드 시점에 백엔드 HTTPS 오리진과 신뢰 핀(SPKI/Ed25519/P-256)을 번들에 박아 넣는 항목**이 다수 존재한다. 따라서 **반드시 Wave 0에서 고정 HTTPS 도메인/게이트웨이를 먼저 확정**한 뒤 Wave 1 → 2 → 3 → 4 순서로 배포해야 재빌드 지옥(Chicken-and-Egg URL 문제)을 피할 수 있다.

### 2.1 Ordered Deployment Waves (DAG)

```mermaid
flowchart TD
    W0["Wave 0: P06 On-Chain (8283 / 11155111) + Supabase PG (:5432) + Fixed HTTPS Gateway"]
    W1A["Wave 1A: P07 Indexer (charge-exchange :8081 / chainview / v1 :8080)"]
    W1B["Wave 1B: P05 opsd (:8090) + H-08 Signed Deployment Config"]
    W1C["Wave 1C: P09 placesd (:8098) + recordsd (:8091/:8099) + processor/erasured/erase-worker"]
    W2["Wave 2 (Extended P1): P08 marketd (:8284/:8286) + P03 MPC Cluster (4 origins)"]
    W3["Wave 3: Vercel P05 Web (/ops/) injected with Wave 0/1 URLs"]
    W4["Wave 4: Phone P02 & Tablet P04 APK Build + Install (serial-isolated)"]
    W5["Wave 5: P01-Sim (:8092) Now / P01 Physical Board Flash after 22:00 KST"]
    W6["Wave 6: P10 Verification + Gateway /demo/healthz + 02:55 KST setSpender"]

    W0 --> W1A
    W0 --> W1B
    W0 --> W1C
    W1B --> W1C
    W0 --> W2
    W1A --> W3
    W1B --> W3
    W0 --> W4
    W1A --> W4
    W1B --> W4
    W1C --> W4
    W2 --> W4
    W4 --> W5
    W1A --> W6
    W1B --> W6
    W1C --> W6
    W3 --> W6
    W5 --> W6
```

### 2.2 Master Cross-Product URL & Build-Time Injection Matrix

> [!IMPORTANT]
> **APK / Vercel 빌드 전 반드시 먼저 고정해야 할 URL·핀 체크**:  
> 표에서 **주입 시점 = Build-Time**이고 **경로 제한 = Path 금지 (Origin-Only)** 인 값들(`NU54_P09_PUBLIC_ORIGIN`, `NU54_CUSTOMER_ORDER_BUILD`, `P08_MOBILE_ORIGIN`, `P03` 4개 오리진)은 **빌드 후 URL을 바꾸면 앱을 다시 번들/설치해야 한다!**  
> 이를 해결하기 위해 **Wave 0에서 `deploy/demo/demo-gateway.mjs` + 고정 도메인(Tailscale Funnel / Cloudflare Named Tunnel / ngrok 고정 도메인)을 먼저 세팅**하면 모든 빌드에 단일 불변 오리진을 즉시 주입할 수 있다.

| 소비자 | 필요한 업스트림 대상 | 정확한 env var / CLI flag / Gradle prop / JSON 필드 | 주입 시점 | 경로 Prefix 허용 여부 (코드 검증됨) | 미고정/불일치 시 증상 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **P05 Web (Vercel)** | `P05 opsd` API | `VITE_API_BASE` (또는 URL `?api=...`) | Build-Time + Runtime 오버라이드 | **허용** (`web/src/api.ts` `sanitizeOrigin()`이 경로 보존 → `https://gw/ops-api` OK) | `/ops/` 탭 전체 데이터 로드 실패 |
| **P05 Web (Vercel)** | `P07 indexer` 공개 API | `VITE_EXPLORER_BASE` (또는 URL `?explorer=...`) | Build-Time + Runtime 오버라이드 | **허용** (`https://gw/explorer` → `/explorer/v2/explorer/exchange` OK) | 환전/정산 Explorer 탭 404/네트워크 오류 |
| **P05 opsd** | `P05 Web` 브라우저 Origin | `P05_OPERATOR_ORIGIN` | Runtime | **금지** (단일 Origin 완전 일치 비교 `origin == allowedOrigin`, trailing `/` 금지) | Vercel에서 `opsd` 호출 시 CORS 차단 |
| **P05 opsd** | `P06` 주문 컨트랙트 동적 갱신 (H-08) | `P05_DEPLOYMENT_CONFIG_FILE` (절대경로) + `P05_DEPLOYMENT_CONFIG_OPERATOR` (또는 `P05_NETWORK_LIST_OPERATOR`) | Runtime (매 요청 파일 재독취, 무중단 핫리로드) | N/A (로컬 서명 JSON 파일) | `GET /v2/deployment-config`가 `UNSUPPORTED_CAPABILITY` 반환 |
| **P07 indexer** | `P05 Web` 브라우저 Origin | `P07_CORS_ORIGIN` (쉼표 구분 허용) | Runtime | **금지** (Scheme+Host만 허용, path/trailing `/` 금지) | Vercel에서 `/v2/explorer/exchange` OPTIONS 403 |
| **P07 indexer** | `P05` v1/mTLS 운영 레저 | `P07_LEGACY_OPERATIONS_ORIGIN` (HTTPS only, `public-receipts` 모드) | Runtime | **금지** (`https://host`만 허용) | v1 영수증 응답의 `legacyLedger` 링크 누락 |
| **P09 recordsd** | `P05 opsd` 내부 에스컬레이션 | `--p05-url` (`--dev`) / `P05_OPS_INTERNAL_URL` / `P09_SUPPORT_ESCALATION_ENDPOINT` + `--hmac-key` | Runtime | **허용** (`--p05-url` 뒤에 `/v2/internal/support/escalate` 결합) | 컨시어지 에스컬레이션 Outbox 전송 실패 |
| **P09 processor** | 외부 AI/전사 수신 엔드포인트 | `-endpoint`, `-recipient`, `-pin`, `-ca`, `-cert`, `-key` | Runtime | **허용** (전체 HTTPS work URL) | 음성/전사 처리 작업 pending 누적 |
| **P02 Phone** | `P09 placesd` 공개 카탈로그 | `NU54_P09_PUBLIC_ORIGIN` (**Metro/Gradle 번들 직전 export**) | **Build-Time (APK 재빌드 필요!)** | **절대 금지 (Origin-Only)** (`public-travel-origin.js` & `catalog.ts`가 path 거부! 단, `demo-gateway.mjs` 루트 폴백 `/v1/places`, `/v1/regions`, `/v1/map*`가 단일 오리진 지원) | 여행 탐색 화면 "미구성" 표시 (빈 화면) |
| **P02 Phone** | `P01` 등록 권한 공개키 | `NU54_INSTALL_AUTHORITY_HEX` (`04...` 130hex, 최대 2개 쉼표 구분) | **Build-Time** (`enrollment-authority.js`) | N/A (P-256 공개키) | 보드 스캔은 되나 등록(`0x86`) 서명 검증 거절 |
| **P02 Phone** | `P05` 고객 입구 + `OrderEscrow` 핀 | `NU54_CUSTOMER_ORDER_BUILD` (JSON 파일 경로: `entrance{origin,ca,pin}`, `payment{chain,contract,asset,token,rpc}`) | **Build-Time** (`customer-order-build.js`) | **절대 금지 (`entrance.origin`은 `https://host[:port]`만 허용)** + leaf SPKI SHA-256 핀 검증 | 매장 목록·주문·픽업 QR 비활성 |
| **P02 Phone** | `P05` 런타임 계약 주소 업데이트 (H-08) | `GET /v2/deployment-config` / `GET /v2/customer/deployment-config` 응답 (`walletAdvice.ts` 검증) | Runtime (단조 `deploymentConfigSequence`) | N/A | H-08로 APK 재빌드 없이 새 `OrderEscrow` 롤오버 가능 |
| **P02 Phone** | `P01-Sim` 시뮬레이터 브리지 | `configureSimV2DevBridge({ enabled, wsUrl, httpBase })` (기본 `10.0.2.2:8092` / `adb reverse` 시 `127.0.0.1:8092`) | Runtime (개발 설정) | **허용** (`wss://<gateway>/sim/v2/sim`, `https://<gateway>/sim` OK) | BLE 폴백 시 시뮬레이터 미탐지 |
| **P02 Phone** | `P09 recordsd --dev` | `configureTravelV3DevBaseUrl(url)` | Runtime (개발 설정) | **허용** (`https://<gateway>/travel` OK) | 개발 모드 프라이빗 여행 API 미연결 |
| **P02 Phone** | `P08 marketd` 학습 프로필 | Gradle `-Pnu54MarketProfile=<값>` (`AndroidManifest.xml` `nu54.market.profile`; iOS `NU54_MARKET_PROFILE`) | **Build-Time** (`marketd mobile-profile` 출력) | **절대 금지 (Origin-Only)** (`P08_MOBILE_ORIGIN`은 path 없는 `https://host`만 허용 + `P08_MOBILE_CA_DER` 핀) | MarketLab 지갑 준비 및 요청 차단 |
| **P02 Phone** | `P03` 클라우드 MPC 프로필 | Gradle `-Pnu54P03Profile=<base64>` + `-Pnu54P03Libs=<dir>` (iOS `NU54_P03_PROFILE`) | **Build-Time** (Base64 JSON `{"api","identity","approval","recovery"}`) | **서브도메인 분리 권장** (`api`/`identity` 등 오리진 충돌 금지 규칙 존재) | 클라우드 지갑 프로필 미노출 |
| **P04 Tablet** | `P07` v1 영수증 인덱서 / Anchor / RPC | `provision-dev.ts` `--rpc`, `--indexer`, `--anchor-url` (`provision.json`에 주입) | **Provision-Time** (Debug 빌드 `adb shell run-as`) | **허용** (`--indexer http://127.0.0.1:8082` 또는 `https://<gw>/v1-indexer`) | 영수증 조회 실패 또는 `TIME_ANCHOR_STALE` |

---

## Part 1. Supabase Free Tier DB 구축, 마이그레이션, PostgREST 격리

### 1.1 Supabase 프로젝트 생성 및 Session Mode Pooler 정보 확인

1. [Supabase Dashboard](https://supabase.com/dashboard)에서 **New Project** 생성:
   - **Region**: `Northeast Asia (Seoul) — ap-northeast-2` 권장 (한국 데모 지연 최소화)
   - **Database Password**: 강력한 24자 이상 무작위 비밀번호 생성 후 비밀번호 관리자에 보관
2. 좌측 상단 **Connect** 버튼 → **Connection String** 탭에서 아래 3가지 모드의 차이를 반드시 확인한다:
   - ❌ **Direct connection (`db.<PROJECT_REF>.supabase.co:5432`)**: Free Tier는 **IPv6 전용**이므로 일반 Mac/컨테이너에서 `network is unreachable`로 실패한다.
   - ❌ **Transaction pooler (`aws-0-<REGION>.pooler.supabase.com:6543`)**: `migrate.py`의 `psql \gset`, `pg_advisory_xact_lock`, `SET LOCAL`, Go `pgx` 기본 prepared statement 캐시와 **비호환**이다.
   - ✅ **Session pooler (`aws-0-<REGION>.pooler.supabase.com:5432`)**: **IPv4 호환**이며 트랜잭션/어드바이저리 락/`SET LOCAL`/`pgx`를 100% 지원한다.
3. 연결 문자열에서 아래 2개 값을 메모한다:
   - `<REGION>`: 예) `ap-northeast-2`
   - `<PROJECT_REF>`: 예) `abcdefghijklmnopqrst` (대시보드 URL의 프로젝트 ID 20자리)
   - **중요**: Supavisor Pooler에서는 모든 DB 사용자 이름 뒤에 **`<ROLE>.<PROJECT_REF>`** 접미사가 필수다! (예: `postgres.abcdefghijklmnopqrst`)

### 1.2 `~/.pg_service.conf` 및 `~/.pgpass` (`0600`) 설정

`products/p10-platform/database/migrate.py`는 DSN에 비밀번호가 포함되면 보안상 즉시 실행을 거부한다. 따라서 `PGSERVICEFILE`과 `PGPASSFILE`을 사용한다.

```bash
# 1. 템플릿 복사
cp deploy/supabase/pg_service.conf.example "$HOME/.pg_service.conf"
cp deploy/supabase/pgpass.example "$HOME/.pgpass"

# 2. 권한 즉시 0600 잠금 (0600이 아니면 libpq와 migrate-supabase.sh가 거부함)
chmod 0600 "$HOME/.pg_service.conf" "$HOME/.pgpass"
```

이제 에디터로 `$HOME/.pg_service.conf`와 `$HOME/.pgpass`를 열어:
1. `<REGION>` → 실제 리전(예: `ap-northeast-2`)으로 치환
2. `<PROJECT_REF>` → 실제 20자리 프로젝트 Ref로 치환
3. `$HOME/.pgpass`의 `REPLACE_WITH_*` 부분을 실제 비밀번호로 채운다 (`postgres` 비밀번호 + 아래 1.3에서 설정할 앱 롤들의 고유 비밀번호).

### 1.3 사전 점검 · 6개 오너 마이그레이션 · PostgREST 잠금 실행

저장소 루트에서 실행한다:

```bash
export PGSERVICEFILE="$HOME/.pg_service.conf"
export PGPASSFILE="$HOME/.pgpass"

./deploy/supabase/migrate-supabase.sh
```

이 스크립트는 다음을 순서대로 자동 수행한다:
1. `service=nu54-supabase-migrator` 연결 및 `PGPASSFILE=0600` 검증
2. [`deploy/supabase/00-preflight-and-lockdown.sql`](../../deploy/supabase/00-preflight-and-lockdown.sql) 실행 → `REVOKE CREATE ON SCHEMA public FROM PUBLIC;`
3. `migrate.py`로 `p03`, `p05`, `p07`, `p08`, `p09`, `p10` 전체 마이그레이션 및 `field-purpose.json` 정책 검증
4. `00-preflight-and-lockdown.sql` 재실행 →
   - `public` 스키마 레거시 6개 테이블(`merchants`, `rentals`, `attestations`, `audit_log`, `receipts`, `cursor`)에 `REVOKE ALL FROM PUBLIC, anon, authenticated` + `ENABLE ROW LEVEL SECURITY` 적용
   - 7개 기본 최소 권한 로그인 롤(`nu54_p05_app`, `nu54_p07_ingest_app`, `nu54_p07_public_app`, `nu54_p09_app`, `nu54_p03_app`, `nu54_p08_keeper_app`, `nu54_p08_inspector_app`) 생성 및 권한 부여
5. `public_create_revoked=t | legacy_rls_enabled=6/6 | anon_privs=0` 출력 확인

> [!NOTE]
> **확장 / 프로덕션 mTLS 시 추가 로그인 롤**: 기본 7개 로그인 롤 외에 `placesd`(`nu54_p09_public`, `nu54_p09_publisher`), `processor`(`nu54_p09_processor`), `erasured`/`erase-worker`(`nu54_p09_erasure_export`, `nu54_p09_erasure_append`, `nu54_p09_erasure_worker`, `nu54_p09_erasure_guard`), `p07` 탐색/v1(`nu54_p07_explorer`, `nu54_p07_legacy`, `nu54_p07_reconcile`), `p05` 정산/자격(`nu54_p05_finance`, `nu54_p05_settlement`, `nu54_p05_dispatch`, `nu54_p05_visit_issuer`, `nu54_p05_benefit_worker`, `nu54_p05_benefit_read`), `p10` 복원(`nu54_p10_recovery_route_only`, `nu54_p10_recovery_worker`) 등 모든 `NOLOGIN` 기능 롤은 각 제품의 SQL 마이그레이션이 생성해 둔다. 확장 서비스를 띄울 때는 반드시 기능별로 분리된 전용 `LOGIN` 롤을 만들어 해당 `NOLOGIN` 롤만 `GRANT`하고 상호 배타 제약(예: `nu54_p07_public`에 `nu54_p07_ingest`·`nu54_p07_explorer` 금지)을 준수한다.

### 1.4 앱 로그인 롤 비밀번호 설정 & PostgREST 비노출 검증

`00-preflight-and-lockdown.sql`은 비밀번호를 하드코딩하지 않으므로, `psql` 대화형 `\password` 명령으로 7개 롤의 비밀번호를 설정한다 (`~/.pgpass`에 적은 값과 일치시킨다):

```bash
psql "service=nu54-supabase-migrator"
```

`psql>` 프롬프트에서:
```sql
\password nu54_p05_app
\password nu54_p07_ingest_app
\password nu54_p07_public_app
\password nu54_p09_app
\password nu54_p03_app
\password nu54_p08_keeper_app
\password nu54_p08_inspector_app
\q
```

각 롤 접속이 정상 동작하는지 확인:
```bash
psql "service=nu54-supabase-p07-ingest" -c "SELECT current_user, pg_has_role(current_user,'nu54_p07_ingest','USAGE');"
psql "service=nu54-supabase-p07-public" -c "SELECT current_user, pg_has_role(current_user,'nu54_p07_public','USAGE');"
```

Supabase Data API(PostgREST)가 민감 테이블을 0건 노출하는지 외부 HTTPS로 확인:
```bash
# Supabase Settings -> API 에서 Project URL 및 anon public key 확인 후 실행
curl -sS "https://<PROJECT_REF>.supabase.co/rest/v1/" \
  -H "apikey: <SUPABASE_ANON_KEY>" | grep -E "merchants|rentals|receipts|ledger|chainview" || echo "OK: 0 sensitive tables exposed"
```

### 1.5 Supabase Free Tier 필수 주의사항 (Gotchas)

| 항목 | Free Tier 제한 | 본 구성의 대응책 |
| :--- | :--- | :--- |
| **DB 용량** | `500 MB` | 데모 로그/인덱서는 시작 블록(`26468631` / `12251274`) 이후만 스캔하므로 수 MB 수준 유지 |
| **Session Pool 연결 수** | 약 `15~20` 동시 연결 | `pool_max_conns` 총합 **`10` 이하** 고정 (`p07-ingest=3`, `p07-public=2`, `opsd=4`, `recordsd=1`) |
| **비활성 일시 중지** | **7일간 활동 없으면 자동 Pause** | 데모 직전 헬스체크 + 장기 스테이징 시 5일 주기 GitHub Actions/외부 헬스체크 핑(Part 7 제안 B 참고) |
| **타임아웃/슬립** | 없음 (상시 유지) | 유휴 슬립 없음; 단, Pooler idle timeout 대비 `pgxpool` 자동 재연결 내장 |

---

## Part 2. Vercel Free Tier 배포 (`P05 Operations Backoffice Web`)

[`products/p05-operations-backoffice/web/vite.config.ts`](../../products/p05-operations-backoffice/web/vite.config.ts)는 `base: "/ops/"`로 설정되어 있으며, 이미 생성된 [`products/p05-operations-backoffice/web/vercel.json`](../../products/p05-operations-backoffice/web/vercel.json)이 `/` → `/ops/` 리다이렉트, `/ops/assets/*` → `/assets/*` 리라이트, `/ops/*` SPA 폴백, 그리고 보안 헤더(`nosniff`, `no-referrer`, `DENY`)를 제공한다.

### 2.1 Vercel 프로젝트 설정 값 (웹 대시보드 또는 CLI)

1. [Vercel Dashboard](https://vercel.com/new) → **Import Git Repository** (`0xmhha/nu-54v-dk-toy`)
2. **Project Settings** 입력:
   - **Framework Preset**: `Vite`
   - **Root Directory**: `products/p05-operations-backoffice/web`
   - **Install Command**: `pnpm install` (모노레포 루트 `pnpm-workspace.yaml` 자동 인식)
   - **Build Command**: `pnpm build`
   - **Output Directory**: `dist`
3. **Environment Variables** 설정 ([`.env.example`](../../products/p05-operations-backoffice/web/.env.example) 참고 — **비밀값 입력 금지**):
   - **단일 게이트웨이 사용 시 (권장)**:
     - `VITE_API_BASE` = `https://YOUR-GATEWAY-HOST/ops-api` (`web/src/api.ts`의 `sanitizeOrigin()`이 경로 prefix를 보존함!)
     - `VITE_EXPLORER_BASE` = `https://YOUR-GATEWAY-HOST/explorer`
   - **개별 서브도메인(Cloudflare Named Tunnel 등) 사용 시**:
     - `VITE_API_BASE` = `https://ops.demo.YOUR_DOMAIN.com`
     - `VITE_EXPLORER_BASE` = `https://explorer.demo.YOUR_DOMAIN.com`
   - `VITE_PILOT_ASSETS` = `tKRW,tUSDC` (선택)
4. **Deploy** 클릭.

> [!TIP]
> `VITE_API_BASE` 또는 `VITE_EXPLORER_BASE`를 재빌드 없이 즉석에서 전환해야 할 때는 브라우저 주소창 쿼리 파라미터(`https://<your-app>.vercel.app/ops/?api=https://...&explorer=https://...`)를 사용할 수 있다 ([`web/src/api.ts`](../../products/p05-operations-backoffice/web/src/api.ts) 내장 지원).

### 2.2 배포 후 검증 (404 0건 & 보안 헤더 확인)

```bash
VERCEL_URL="https://YOUR-VERCEL-APP.vercel.app"

# 1. 루트 '/' 가 '/ops/' 로 리다이렉트되는지 확인
curl -sSI "${VERCEL_URL}/" | grep -iE "HTTP/|location:"

# 2. '/ops/' HTML 및 보안 헤더 확인
curl -sSI "${VERCEL_URL}/ops/" | grep -iE "HTTP/|x-content-type-options|referrer-policy|x-frame-options"

# 3. index.html이 참조하는 /ops/assets/*.js 가 200 OK로 내려오는지 확인
ASSET_PATH="$(curl -sS "${VERCEL_URL}/ops/" | grep -oE '/ops/assets/[^"]+\.js' | head -n 1)"
echo "Checking asset: ${ASSET_PATH}"
curl -sSI "${VERCEL_URL}${ASSET_PATH}" | head -n 5
```

### 2.3 CORS 일치 검증 (중요 코드 차이점)

Vercel에서 브라우저가 `opsd` 및 `p07-indexer`를 호출할 수 있도록 `deploy/demo/demo.env`에 **끝 슬래시(`/`) 없이** 정확한 Vercel Origin을 넣는다:
```dotenv
P05_OPERATOR_ORIGIN="https://YOUR-VERCEL-APP.vercel.app"
P07_CORS_ORIGIN="https://YOUR-VERCEL-APP.vercel.app"
```
> [!WARNING]
> **코드 동작 차이 주의**:
> - `opsd --dev`(`cmd/opsd/devmode.go:1784`)는 `origin == allowedOrigin` **단일 문자열 완전 일치**만 검사하므로 `P05_OPERATOR_ORIGIN`에는 쉼표를 넣지 않는다 (비워두면 dev 모드에선 모든 Origin 허용, 프로덕션 mTLS에선 HTTPS origin 필수).
> - `p07-indexer`(`internal/chainview/public_charge.go:86`)는 **쉼표 구분 목록**을 지원하며, `P07_CORS_ORIGIN`이 비어 있으면 fail-closed로 `OPTIONS`에 `403`을 반환한다.

---

## Part 3. Go 백엔드 데몬, 단일 오리진 게이트웨이, P06 컨트랙트, 02:55 KST 타임락 해제

### 3.1 Mac 상시 기동 + 단일 오리진 게이트웨이 (`0 ms` 콜드 스타트)

`opsd --dev`와 `recordsd --dev`는 설계상 루프백 바인딩(`127.0.0.1`)을 강제한다. 로컬 Mac에서 핵심 데몬을 띄우고, 새로 추가한 **`deploy/demo/demo-gateway.mjs`** (`127.0.0.1:8080`) 뒤에 모든 로컬 데몬을 묶은 뒤, **단 하나의 고정 HTTPS 터널**로 노출하면 `trycloudflare.com` 랜덤 URL이 재시작마다 깨지는 문제와 멀티 터널 CORS 혼선을 한 번에 해결할 수 있다.

#### Step 1: `demo.env` 준비
```bash
cp deploy/demo/demo.env.example deploy/demo/demo.env
# 편집기로 P05_OPERATOR_ORIGIN, P07_CORS_ORIGIN, PGSERVICEFILE, PGPASSFILE 확인
```

#### Step 2: 핵심 데몬 스택 기동
```bash
./deploy/demo/start-demo-stack.sh
# 기동 완료 확인:
#   [OK] p01-device-simulator (127.0.0.1:8092)
#   [OK] opsd --dev           (127.0.0.1:8090)
#   [OK] recordsd --dev       (127.0.0.1:8091)
#   [OK] p07-indexer          (127.0.0.1:8081)
```

#### Step 3: 단일 오리진 게이트웨이(`:8080`) 기동 및 영구 HTTPS 터널 연결

별도 터미널에서 게이트웨이를 띄운다:
```bash
node deploy/demo/demo-gateway.mjs
# 기본 바인딩: http://127.0.0.1:8080
# 통합 헬스체크 확인:
curl -sS "http://127.0.0.1:8080/demo/healthz"
```

이제 `http://127.0.0.1:8080` **단 하나**를 아래 무료 영구 HTTPS 터널 중 하나로 노출한다:

1. **방법 A — Tailscale Funnel (도메인 불필요, 무료 고정 `*.ts.net` HTTPS, 최단 설정)**:
   ```bash
   tailscale funnel 8080
   # 출력 예: https://<mac-name>.<tailnet>.ts.net (고정 HTTPS + WSS 자동 지원)
   ```
2. **방법 B — Cloudflare Named Tunnel (커스텀 도메인 보유 시, 고정 URL)**:
   - 단일 호스트(`demo.YOUR_DOMAIN.com` → `http://127.0.0.1:8080`) 또는 [`deploy/demo/cloudflared-config.example.yml`](../../deploy/demo/cloudflared-config.example.yml)처럼 서비스별 서브도메인(`ops.`, `records.`, `explorer.`, `sim.`) 라우팅 가능.
   ```bash
   cloudflared tunnel --url http://127.0.0.1:8080 --hostname demo.YOUR_DOMAIN.com
   ```
3. **방법 C — ngrok Free Static Domain (도메인 없을 때 무료 1개 고정 도메인)**:
   ```bash
   ngrok http --domain=<YOUR-FREE-STATIC>.ngrok-free.app 8080
   ```
4. **방법 D — Quick Tunnel (임시 URL, 긴급 시)**:
   ```bash
   cloudflared tunnel --url http://127.0.0.1:8080
   # 발급된 단일 https://*.trycloudflare.com/ops-api 및 /explorer 를 Vercel ?api=...&explorer=... 로 연결
   ```

> [!TIP]
> **`demo-gateway.mjs`가 경로 없는 모바일 빌드 오리진까지 품는 방식**:  
> `NU54_P09_PUBLIC_ORIGIN`이나 `SimV2BridgeClient`는 경로 Prefix(`/places`)를 허용하지 않지만, 각 데몬의 루트 API 경로(`/v1/places`, `/v1/regions`, `/v1/map*`, `/v1/private/*`, `/v2/explorer/*`, `/v2/sim*`, `/v2/operations/*` 등)는 서로 겹치지 않는다. 따라서 `demo-gateway.mjs`와 [`deploy/demo/Caddyfile.example`](../../deploy/demo/Caddyfile.example)은 `/ops-api/*`·`/explorer/*` 같은 Prefix 라우팅과 루트 API 디스패치를 **동시에** 처리한다. (단, Leaf SPKI 핀닝을 쓰는 `NU54_CUSTOMER_ORDER_BUILD`/`P08_MOBILE_ORIGIN`과 4개 분리 오리진을 강제하는 `P03`은 서브도메인/전용 CA 종단이 필요하다 — Part 4.4·4.5·Part 7 참고.)

### 3.2 대안: Render Free Tier 컨테이너 (`deploy/demo/render.yaml`)

Mac을 데모 중 인터넷에 연결할 수 없는 경우 [`deploy/demo/render.yaml`](../../deploy/demo/render.yaml) Blueprint를 사용할 수 있으나 다음 제약이 있다:
1. **15분 유휴 시 슬립(50초+ 콜드 스타트)** — 08:45 KST부터 5분마다 `/v2/explorer/exchange` 핑 필요.
2. `opsd --dev` / `recordsd --dev`는 `0.0.0.0:$PORT` 바인딩을 거부하므로, Render에서 `opsd`를 띄우려면 **전체 mTLS 모드(`serveCommerce`)** + Supabase `P05_COMMERCE_DATABASE_URL` + 운영자 Chrome PKCS#12 인증서 설치가 필요하다.
3. 따라서 **라이브 데모는 Mac + `demo-gateway.mjs` + 영구 터널을 표준으로 사용한다.**

### 3.3 P06 공개 배포 컨트랙트 주소표 & `02:55 KST` 타임락 해제

출처: `products/p06-stablenet-contracts/deployments/` ([`8283-v2.json`](../../products/p06-stablenet-contracts/deployments/8283-v2.json), [`charge-deposit.json`](../../products/p06-stablenet-contracts/deployments/charge-deposit.json), [`redeem-8283-v2.json`](../../products/p06-stablenet-contracts/deployments/redeem-8283-v2.json), [`8283.json`](../../products/p06-stablenet-contracts/deployments/8283.json))

| 체인 (Chain ID) | 컨트랙트 | 공개 주소 | 배포 블록 / 비고 |
| :--- | :--- | :--- | :--- |
| **StableNet (`8283`)** | `WonPool` | `0xfee0cc1e688f06707810915fc7f946375f5bb0f9` | Block `26468631` (정방향 KRW 풀) |
| **StableNet (`8283`)** | `FixedRateProvider` | `0x6930b628b2dff1181c74b8378038627a9c44d866` | Block `26468632` (`rate=140000` = 1,400.00원) |
| **StableNet (`8283`)** | `TestKRW3009` (`tKRW`) | `0x6cc9a40694b62d37708c498f4f767f13807765ea` | Block `26466646` (EIP-3009 2-decimal KRW) |
| **StableNet (`8283`)** | `OrderEscrow tKRW` | `0x7f331e90121513ec0246331509bdc58a15668997` | Block `26466649` |
| **StableNet (`8283`)** | `OrderEscrow tUSDC` | `0x19470d31730d4e37026b83a699b668abec435acc` | Block `26466644` |
| **StableNet (`8283`)** | `SettlementV2` | `0xdcd7f913463070d5fc468f29b19c514cfc0f16d1` | Block `26466610` (테스트 가맹점 `active=true, keyVer=1` 등록 완료) |
| **StableNet (`8283`)** | `GasSponsor` | `0x5e099a8ab344630237309b17f06bc20accf580e2` | Block `26466686` |
| **StableNet (`8283`)** | `WonReturnVault` | `0x105d94e2690E5d672Fbff63C2fc11117527885Ba` | Block `26561012` (역환전 KRW 금고, `minWon=100000`, `maxWon=100000000`) |
| **StableNet (`8283`) v1** | `PaymentSettlement` / `TestUSDC` | `0xDe7596556D35Fa62F238F074A0f0E59cF730caA4` / `0x500ef69da230E42bFF34487B578eA0cBefbdA2BA` | Block `21129134` / `21129130` (`P04` v1 직접 결제 및 `indexer` 기본 모드용) |
| **Sepolia (`11155111`)** | `TestUSDC3009` | `0x406c5df7d2470ff148e457fabeb083bc401ec7c0` | Block `12251264` |
| **Sepolia (`11155111`)** | `ChargeDeposit` | `0x5987011531b99084b1ff099be55fc53833bf704b` | Block `12251274` (정방향 USDC 예치) |
| **Sepolia (`11155111`)** | `WonRedeem` | `0x8270890C8F2B84785F42a41cCdD695aaC3fb1053` | Block `12258152` (**02:55 KST 이후 `setSpender` 실행 필수**) |

#### `2026-12-04 02:55:00 KST` 이후 `ChargeDeposit.setSpender(...)` 실행

[`redeem-8283-v2.json`](../../products/p06-stablenet-contracts/deployments/redeem-8283-v2.json)의 `setSpenderProposal` 파라미터(`readyAt=1796320500`, `lapsesAt=1796579700`):

> [!IMPORTANT]
> `1796320500` 이전에는 컨트랙트가 revert한다. 반드시 `2026-12-04 02:55:00 KST` 이후(또는 08:30 사전 점검 시) 실행하고, Keychain/keystore(`--keystore` + 임시 `0600` `--password-file`)로 송신한다.

```bash
SRPC="https://ethereum-sepolia-rpc.publicnode.com"
CHARGE_DEPOSIT="0x5987011531B99084b1ff099Be55fC53833bF704b"
WON_REDEEM="0x8270890C8F2B84785F42a41cCdD695aaC3fb1053"
CODEHASH="0xee763103e5a90cf2acbf53bdb6e884fd36a0a1f40755583420a1009e9a401033"
SALT="0xa62b6314fc629b6ceda5b9f37b0e743802903ff10b748cf2c2ef0c3c054ca489"

# 1. 현재 체인 시각 >= 1796320500 (readyAt) 및 현재 spender 확인
cast block latest --field timestamp --rpc-url "$SRPC"
cast call "$CHARGE_DEPOSIT" "spender()(address)" --rpc-url "$SRPC"

# 2. 드라이런(eth_call) 사전 확인
cast call "$CHARGE_DEPOSIT" \
  "setSpender(address,bytes32,bytes32)" \
  "$WON_REDEEM" "$CODEHASH" "$SALT" \
  --rpc-url "$SRPC"

# 3. Keychain 비밀번호 -> 임시 0600 파일로 안전 서명 송신
PW_FILE="$(mktemp)"
chmod 0600 "$PW_FILE"
trap 'rm -f "$PW_FILE"' EXIT
security find-generic-password -s nu54-sponsor-base -w > "$PW_FILE"

cast send "$CHARGE_DEPOSIT" \
  "setSpender(address,bytes32,bytes32)" \
  "$WON_REDEEM" "$CODEHASH" "$SALT" \
  --rpc-url "$SRPC" \
  --keystore "$HOME/.nu54/keystores/nu54-sponsor-base" \
  --password-file "$PW_FILE"

rm -f "$PW_FILE"

# 4. 반영 검증 (반드시 WonRedeem 주소 출력 확인)
cast call "$CHARGE_DEPOSIT" "spender()(address)" --rpc-url "$SRPC"
# 기대 출력: 0x8270890C8F2B84785F42a41cCdD695aaC3fb1053
```

---

## Part 4. 제품별 상세 운영 가이드 (P07, P09, P05 확장, P08, P03, P10)

### 4.1 P07 Indexer 전체 운영 가이드 (`products/p07-indexer`)

[`cmd/indexer/main.go`](../../products/p07-indexer/cmd/indexer/main.go)는 인자(서브커맨드)에 따라 **8가지 실행 모드**를 제공한다.

| 서브커맨드 | 역할 | 기본 리슨 주소 | 필수 DB 능력(Role) | 주요 env var | 소비자 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| *(없음 / `run`)* | **v1 영수증 인덱서** (`PaymentSettled`) | `P07_HTTP_ADDR` (기본 `:8080` — 게이트웨이 `:8080`과 병행 시 `:8082` 권장) | `nu54_p07_legacy` (`public.receipts`, `public.cursor`) | `P07_DATABASE_URL`, `P07_RPC`, `P07_DEPLOYMENT` (기본 `8283.json`), `P07_POLL` | `P04` Tablet (`--indexer`), v1 `curl /receipts/{m}/{o}` |
| `charge-exchange` | **이중 체인(`8283`+`11155111`) 환전/충전 인덱서 + 공개 Explorer** | `P07_PUBLIC_HTTP_ADDR` (기본 `127.0.0.1:8081`) | 수집 `nu54_p07_ingest` (`P07_CHAINVIEW_DATABASE_URL`) + 조회 `nu54_p07_public` (`P07_PUBLIC_DATABASE_URL`) | `P07_EXCHANGE_8283_RPC`, `P07_EXCHANGE_11155111_RPC`, `P07_EXCHANGE_*_START_BLOCK`, `P07_WON_POOL_ADDR`, `P07_WON_RETURN_VAULT_ADDR`, `P07_CHARGE_DEPOSIT_ADDR`, `P07_WON_REDEEM_ADDR`, `P07_CORS_ORIGIN` | `P05 Web` (`VITE_EXPLORER_BASE`), 공개 브라우저 |
| `chainview` | **v2 `SettlementV2` / `OrderEscrow` 세대별 수집 + 부재 증명 응답** | 없음 (수집 워커) | `nu54_p07_ingest` (`P07_CHAINVIEW_DATABASE_URL`) | `P07_RPC`, `P07_CHAINVIEW_PROFILES` (`consumers/8283-v2/deployment-profiles.json`), 선택 `P07_CHAINVIEW_APPROVAL_KEY` + `P07_CHAINVIEW_SIGNATURES`, `P07_POLL` | `chainview` DB 뷰 (후속 Explorer/P05) |
| `public-receipts` | **v2 공개 영수증/Explorer HTTP 서버 단독 실행** | `P07_PUBLIC_HTTP_ADDR` (기본 `127.0.0.1:8081`) | **반드시 `nu54_p07_public` 전용** (`public.go`가 타 7개 롤 동시 보유 시 기동 거부!) | `P07_PUBLIC_DATABASE_URL`, `P07_LEGACY_OPERATIONS_ORIGIN`, `P07_CORS_ORIGIN` | `P05 Web`, `P02`/`P04` v2 영수증 |
| `explorer-operations` | **운영자 mTLS Explorer & 리플레이 요청 서버** | `P07_EXPLORER_HTTP_ADDR` (기본 `127.0.0.1:8444` TLS 1.3 mTLS) | `nu54_p07_explorer` (+ 선택 `nu54_p07_replay_request`) | `P07_EXPLORER_DATABASE_URL`, `P07_EXPLORER_CA/CERT/KEY/GRANTS`, 선택 `P07_QUOTE_ORIGIN_*`, `P07_REPLAY_REQUEST_DATABASE_URL` | P05 재무/운영 mTLS 클라이언트 |
| `evidence` | **C7 확정 증거 mTLS 프로젝션 서버** | `P07_EVIDENCE_HTTP_ADDR` (기본 `127.0.0.1:8443` mTLS) | `nu54_p07_reconcile` (`evidencev2.Open`) | `P07_EVIDENCE_DATABASE_URL`, `P07_EVIDENCE_CA/CERT/KEY/GRANTS` | `P05` 결제/환불 검증 |
| `rental-generation` | **대여 세대 대사 mTLS 서버** | `P07_RENTAL_HTTP_ADDR` (기본 `127.0.0.1:8445` mTLS) | `nu54_p07_rental_reader` | `P07_RENTAL_*` (14개 필수 env: `DATABASE_URL`, `RPC`, `PROFILE*`, `CA/CERT/KEY/GRANTS`, `AUTHORITY_*`) | `P05 rental-collect` |
| `prove-absence` | **부재 증명 CLI 도구** | 1회성 CLI | `nu54_p07_ingest`/`read` | `chainview` 동일 + `<generation> <merchant> <order> <expiry>` | 사고/분쟁 증적 |

#### P07 운영 핵심 규칙
1. **최소 권한 DB 롤 분리 불변식**: `OpenPublic()`(`internal/chainview/public.go:29`)은 로그인 계정이 `nu54_p07_public`을 가지되 `nu54_p07_ingest`, `nu54_p07_explorer`, `nu54_p07_reconcile`, `nu54_p07_switch`, `nu54_p07_legacy`, `nu54_p07_incident`, `nu54_p07_read` 중 **어느 하나라도 함께 가지면 기동을 거부**한다. 따라서 `nu54_p07_ingest_app`과 `nu54_p07_public_app`을 절대 섞지 않는다.
2. **공개 RPC 레이트리밋 튜닝**: `internal/ingest/ingest.go:32`의 `MaxRange = 1000` 블록 청크로 스캔한다. 반드시 `P07_EXCHANGE_8283_START_BLOCK=26468631` 및 `P07_EXCHANGE_11155111_START_BLOCK=12251274`를 고정하고, 공개 RPC(`publicnode.com`)에서 429 발생 시 `P07_POLL=4s`로 완화한다.
3. **v1 인덱서 병행 실행 (`P04` Tablet v1 직접 결제용)**:
   ```bash
   # 게이트웨이(:8080)와 충돌하지 않도록 P07_HTTP_ADDR=127.0.0.1:8082 지정
   P07_DATABASE_URL="service=nu54-supabase-migrator" \
   P07_RPC="https://api.test.stablenet.network/" \
   P07_DEPLOYMENT="products/p06-stablenet-contracts/deployments/8283.json" \
   P07_HTTP_ADDR="127.0.0.1:8082" \
     go run ./products/p07-indexer/cmd/indexer
   ```
   *(주의: `P07_DATABASE_URL`에는 `nu54_p07_legacy` 롤을 가진 전용 로그인을 쓰는 것이 원칙이며, 임시 테스트 시에만 migrator 사용)*
4. **엔드포인트 검증 `curl`**:
   ```bash
   # charge-exchange / public-receipts (:8081)
   curl -sS "http://127.0.0.1:8081/v2/explorer/exchange" | head -c 300
   curl -sS "http://127.0.0.1:8081/v2/explorer/deployments" | head -c 300
   # CORS 프리플라이트 검증
   curl -i -sS -X OPTIONS "http://127.0.0.1:8081/v2/explorer/exchange" \
     -H "Origin: https://YOUR-VERCEL-APP.vercel.app" \
     -H "Access-Control-Request-Method: GET"
   # v1 인덱서 (:8082 기동 시)
   curl -fsS "http://127.0.0.1:8082/healthz"
   ```

---

### 4.2 P09 Travel AI 5-서비스 전체 운영 가이드 (`products/p09-travel-ai`)

P09는 공개 데이터(`travel` 스키마), 프라이빗 사용자 데이터(`travel_private` 스키마), 삭제 장부(`travel_erasure` 스키마)를 물리적·역할적으로 분리한 **5개 바이너리**로 구성된다.

| 바이너리 | 기본 바인드 | DB 롤 & Env Var | 주요 CLI 플래그 / Env Var | 데모 vs 스테이징 실행 방식 |
| :--- | :--- | :--- | :--- | :--- |
| **`placesd`** | `127.0.0.1:8098` (Dockerfile `:8098`) | 발행: `nu54_p09_publisher` / 서빙: `nu54_p09_public` (`-database` 또는 `P09_DATABASE_URL`), 선택 리뷰: `nu54_p09_review_read` (`P09_PUBLIC_REVIEW_DATABASE_URL`) | `-trust-key <hex_pubkey_file>`, `-install <catalog.json>`, `-signature <sig_bin>`, `-map-dir <xyz_dir>`, `-map-attribution "..."`, `-map-min-zoom`, `-map-max-zoom`, `-listen`, `P09_REVIEW_KEY`, `P09_RECOVERY_DATABASE_URL`, `P09_LIVE_ERASURE_GUARD_DATABASE_URL` | `P02`가 `NU54_P09_PUBLIC_ORIGIN`으로 `/v1/region-options`, `/v1/places?region=...`, `/v1/map*` 조회 시 기동 |
| **`recordsd`** | `--dev`: `127.0.0.1:8091`<br/>mTLS: `127.0.0.1:8099` | `--dev`: **DB 금지** (인메모리)<br/>mTLS: `nu54_p09_private_user` (`P09_PRIVATE_DATABASE_URL`), 선택 `P09_VISIT_DATABASE_URL`, `P09_BENEFIT_DATABASE_URL`, `P09_APPROVED_CATALOG_DATABASE_URL`, `P09_RECOVERY_DATABASE_URL`, `P09_LIVE_ERASURE_GUARD_DATABASE_URL` | `--dev`: `--listen`, `--p05-url`, `--hmac-key` (`P09_P05_HMAC_KEY`)<br/>mTLS: `-cert`, `-key`, `-client-ca`, `-grants`, `P09_CONTENT_KEY` (`0600` base64 32B), `P09_LOCAL_AI_ENDPOINT` (`http://127.0.0.1:<port>/api/generate`), `P09_LOCAL_AI_MODEL`, `P05_OPS_INTERNAL_URL`, `P09_SUPPORT_ESCALATION_*` | 라이브 데모는 `--dev` (에스컬레이션 Outbox 1초 폴링), 스테이징은 mTLS |
| **`processor`** | 워커 (300ms 폴링) | `nu54_p09_processor` (`P09_PROCESSOR_DATABASE_URL`) | `-endpoint`, `-recipient`, `-pin` (SPKI SHA-256), `-ca`, `-cert`, `-key`, `P09_CONTENT_KEY` | 음성/전사 외부 공급자 연동 시에만 상시 기동 |
| **`erasured`** | `127.0.0.1:8101` (TLS 1.3 mTLS) | `nu54_p09_erasure_export` (`P09_ERASURE_DATABASE_URL`) | `-listen`, `-cert`, `-key`, `-client-ca`, `-grants`, `-journal-signer` (`0600` base64 Ed25519 시드) | 복원 리허설·삭제 장부(`GET /v1/restore/fences`) 검증 시 기동 |
| **`erase-worker`** | 워커 (1초 폴링) | `nu54_p09_erasure_worker` (`P09_ERASURE_WORKLOAD_DATABASE_URL`) + `nu54_p09_erasure_append` (`P09_ERASURE_WRITE_DATABASE_URL`) | 별도 CLI 플래그 없음 (환경변수만 사용) | 상시 워커; **Free Tier에서는 크론/온디맨드(`timeout 15s`) 실행으로 DB 연결 절약 가능** |

#### `placesd` Ed25519 카탈로그 서명 · 설치 · 서빙 & 무료 지도 타일 CDN 팁
1. **카탈로그 서명 및 발행 (`nu54_p09_publisher`)**:
   - `-trust-key`에는 32바이트 raw Ed25519 공개키의 **64자리 hex** 파일을 전달한다.
   - `-signature`에는 카탈로그 JSON 바이트의 **64바이트 raw Ed25519 detached 서명** 파일을 전달한다.
   ```bash
   # 1. 카탈로그 DB 발행 (1회성, publisher 롤)
   P09_DATABASE_URL="service=nu54-p09-publisher" \
     go run ./products/p09-travel-ai/cmd/placesd \
       -trust-key /path/to/places-pub.hex \
       -install /path/to/catalog.json \
       -signature /path/to/catalog.sig

   # 2. 공개 읽기 서빙 (상시, public read-only 롤, 기본 127.0.0.1:8098)
   P09_DATABASE_URL="service=nu54-p09-public" \
     go run ./products/p09-travel-ai/cmd/placesd \
       -listen 127.0.0.1:8098 \
       -trust-key /path/to/places-pub.hex \
       -map-dir /path/to/xyz-tiles \
       -map-attribution "Natural Earth 5.1.2 (Public Domain)" \
       -map-min-zoom 10 -map-max-zoom 15
   ```
   - `placesd` 검증: `curl -sS "http://127.0.0.1:8098/v1/region-options"` 및 `curl -sS "http://127.0.0.1:8098/v1/map"`
2. **무료 지도 타일 서빙 전략 (Zero-Cost CDN 아이디어)**:
   - 소규모 서울 데모용 256×256 PNG XYZ 타일은 로컬 `placesd -map-dir`로 서빙하거나(수 MB), 정적 자산만 **Supabase Storage Public Bucket / Cloudflare R2 / Vercel Static**에 올리고 `placesd`는 가벼운 JSON API만 담당하게 분리할 수도 있다(단, `P02` 앱의 `NU54_P09_PUBLIC_ORIGIN`은 `/v1/map/{z}/{x}/{tile}`를 같은 오리진에서 호출하므로 게이트웨이/리버스 프록시가 `/v1/map/*`만 정적 버킷으로 프록시하면 앱 수정 없이 0원 CDN 가속이 가능하다!).

#### `recordsd` PII 스크러빙 · 긴급 연락(`112/119/1330`) · HMAC 에스컬레이션
- `recordsd --dev`는 서울/부산/제주/경주 데모 카탈로그(`SeedDevCatalog`)와 `devTravelerSubject`(`11111111-1111-4111-8111-111111111111`) 기본 동의를 메모리 시드하고, `opsd --dev`의 `/v2/internal/support/escalate`와 **동일한 `DEMO_SUPPORT_HMAC_KEY`**(`P05_SUPPORT_ESCALATION_HMAC_KEY` ↔ `--hmac-key`)로 서명 동기화한다.
- 에스컬레이션 컨텍스트 스냅샷 및 컨시어지 메시지는 서버 측에서 `ScrubPII()`를 거치며, 응급 상황(`emergency` / `112` 경찰·`119` 소방·`1330` 관광통역안내) 시나리오 응답은 OpenAI 호출 없이 즉시 결정론적 핫라인으로 응답한다.

#### `placesd` 외부 지도 타일 프록시·캐시 & `OPENAI_API_KEY` GPT Travel AI 런타임 주입
- **외부 지도 타일 프록시 & 디스크 캐시 (`placesd --dev`, `:8098`)**:
  - `start-demo-stack.sh`는 `placesd --dev --listen "${P09_PLACES_ADDR}" --map-cache-dir "${P09_MAP_CACHE_DIR}" --map-upstream "${P09_MAP_PROXY_UPSTREAM}"`로 기동되어 OpenStreetMap Standard(기본)와 OSM Humanitarian(폴백) 256×256 PNG 타일을 단일 오리진(`/v1/map/*`)으로 프록시·디스크 캐싱하며, 오프라인 장애 시에도 결정론적 PNG 폴백을 반환한다.
  - 데모 전 서울·부산·제주·경주 타일을 사전 적재하려면 `--prewarm-maps`를 사용하거나 직접 실행한다:
    ```bash
    ./deploy/demo/start-demo-stack.sh --with-gateway --prewarm-maps
    # 또는 단독 실행:
    node deploy/demo/prewarm-map-tiles.mjs --gateway http://127.0.0.1:8080
    ```
- **`OPENAI_API_KEY` 보안 런타임 주입 (`recordsd` 전용)**:
  - **절대 `demo.env.example`이나 Git 추적 파일에 API 키를 저장하지 않는다.** 현재 터미널 세션 메모리에서만 `export`하면 `start-demo-stack.sh`가 `recordsd` 프로세스에만 안전하게 전달하고(`opsd`/`placesd`/`indexer`/로그에 미노출), 키가 비어 있으면 결정론적/로컬 폴백으로 동작한다.
    ```bash
    read -s "OPENAI_API_KEY?Enter OpenAI API key: " && export OPENAI_API_KEY && echo ""
    export OPENAI_MODEL="gpt-4o-mini"
    export OPENAI_TIMEOUT_MS="10000"
    ```
- **원커맨드 Travel Map & Live OpenAI GPT 스모크 검증**:
  ```bash
  # Live OpenAI GPT 활성 시 (provider === "openai", PII 스크러빙, 119 빠른 응답, 256x256 PNG 타일 검증)
  node deploy/demo/verify-travel-gpt.mjs --gateway http://127.0.0.1:8080 --require-openai

  # 오프라인 / API 키 미설정 시 결정론적 폴백 검증
  node deploy/demo/verify-travel-gpt.mjs --gateway http://127.0.0.1:8080 --allow-fallback
  ```
- *(참고: 시뮬레이터 검증 보고서 경계 — `docs/design-v3/SIMULATOR-VERIFICATION-REPORT.md`는 `SIMULATOR-AND-DEMO-ARCHITECTURE.md`의 시뮬레이터 검증 전용 문서로 유지하며 본 Runbook과 별도 관리한다.)*

---

### 4.3 P05 확장 운영 도구 (`opsctl`, H-08 핫리로드, `rental-collect`, `verify-firmware`, `visit-*`)

[`products/p05-operations-backoffice/cmd/`](../../products/p05-operations-backoffice/cmd)에는 `opsd` 외에도 **6개의 독립 CLI/데몬**이 있다:

1. **`opsctl`** (`cmd/opsctl/main.go`):
   - **H-08 서명된 배포 설정 생성 (`deployment-config sign`) — APK 재빌드 없이 컨트랙트 주소 핫리로드!**  
     `opsd`가 `P05_DEPLOYMENT_CONFIG_FILE`(절대경로) + `P05_DEPLOYMENT_CONFIG_OPERATOR`(또는 `P05_NETWORK_LIST_OPERATOR`)를 설정하고 기동되면, **매 요청마다 파일을 다시 읽고 서명을 검증**(`cmd/opsd/commerce.go:205`)한다. 따라서 컨트랙트 재배포 시 **임시 파일에 써서 원자적 `mv`로 교체**하면 `opsd` 재시작이나 `P02` APK 재빌드 없이 폰 앱이 `GET /v2/deployment-config` / `GET /v2/customer/deployment-config`로 즉시 새 `OrderEscrow` 주소를 수령한다!
     ```bash
     go build -o products/p05-operations-backoffice/bin/opsctl ./products/p05-operations-backoffice/cmd/opsctl
     O="products/p05-operations-backoffice/bin/opsctl"

     # 서명된 deployment-config.json 생성 (원자적 교체)
     "$O" deployment-config sign \
       --in products/p06-stablenet-contracts/deployments/consumers/8283-v2/app-order-payment.json \
       --contract "OrderEscrow tKRW" \
       --last-sequence 0 \
       --out /tmp/nu54-deployment-config.json
     ```
   - 기타 핵심 `opsctl` 명령:
     - `opsctl network-list sign --in .../network-list.json --out ...` → `P05_NETWORK_LIST_FILE`
     - `opsctl deployment-profile sign --in .../deployment-profiles.json --key <ed25519_priv> --out ...` → `P07_CHAINVIEW_SIGNATURES` / `P05_SETTLEMENT_DEPLOYMENT_SIGNATURES`
     - `opsctl attestation issue --merchant <addr> --payout <addr> --name "..."` → `P04` 키오스크 등록서
     - `opsctl anchor sign --device <addr>` → `P04`/`P01` TimeAnchor
     - `opsctl rental deposit|provision|re-anchor|return`, `opsctl merchant register|revoke|payout-change`
2. **`rental-collect`**: `P05_RENTAL_COLLECTOR_ENROLLMENT` JSON을 읽어 BLE 기기(`P01`) 저널을 수집하고 `P07 rental-generation`(`:8445` mTLS)에서 대사하는 1회성 도구.
3. **`verify-firmware`**: MCUboot 카운티드 서명 이미지 측정치 검증 (`--key`, `--image`, `--version`, `--board`, `--counter`; [`verify_board_release.py`](../../products/p01-device-firmware/scripts/verify_board_release.py)가 내부 호출).
4. **`visit-issuer`** (`P05_VISIT_DATABASE_URL` + `P07_VISIT_EVIDENCE_DATABASE_URL`), **`visit-benefit`** (`P05_BENEFIT_DATABASE_URL`, `--authority`, `--campaign`), **`visit-benefit-read`** (`127.0.0.1:8108` mTLS, `P05_BENEFIT_READ_DATABASE_URL`, `--reader-sha256`): P09 방문 인증·혜택 정산 연계용 독립 도구.

---

### 4.4 P08 Market Services 운영 가이드 (`products/p08-market-services`)

[`cmd/marketd/main.go`](../../products/p08-market-services/cmd/marketd/main.go)는 격리 8283 학습 시장(`p08-isolated-8283-v1`)을 위한 **7개 서브커맨드**를 제공한다 (`serve`/`ops`는 코드상 `127.0.0.1` / `::1` 루프백 바인딩만 허용).

1. **초기 배포 (`deploy` — 반드시 루프백 8283 RPC 필요!)**:
   `internal/market/deploy.go:89`는 `http://127.0.0.1:...` 루프백 RPC만 허용한다(공개 StableNet 체인 오배포 방지).
   ```bash
   # 격리 Anvil (--chain-id 8283) 기동 상태에서 실행
   P08_RPC="http://127.0.0.1:8545" \
   P08_ADMIN_KEY="<synthetic_hex>" P08_QUOTE_SIGNER="0x..." \
   P08_PUBLISHER_A="0x..." P08_PUBLISHER_B="0x..." P08_KEEPER="0x..." \
     go run ./products/p08-market-services/cmd/marketd deploy > /tmp/p08-profile.json
   ```
2. **런타임 서비스 기동 (`serve`, `keeper`, `ops`, `inspect`)**:
   - `serve` (`127.0.0.1:8284`, `P08_HTTP_ADDR`): `P08_PROFILE=/tmp/p08-profile.json P08_RPC=... P08_QUOTE_KEY=... go run ./products/p08-market-services/cmd/marketd serve` (P02가 `/v1/profile`, `/v1/quotes`, `/v1/transactions` 호출)
   - `keeper` (DB: **`nu54_p08_keeper_app`**): `P08_DATABASE_URL="service=nu54-supabase-p08-keeper" P08_PROFILE=... P08_RPC=... P08_KEEPER_KEY=... go run ./products/p08-market-services/cmd/marketd keeper` (1초 주기 펀딩/청산)
   - `ops` (`127.0.0.1:8286` mTLS, DB: **`nu54_p08_inspector_app`** — **`nu54_p08_keeper` 보유 시 기동 거부!**): `P08_INSPECT_DATABASE_URL="service=nu54-supabase-p08-inspector" P08_OPS_CA/CERT/KEY/GRANTS=... go run ./products/p08-market-services/cmd/marketd ops`
   - `inspect`: 최근 50건 keeper 작업 JSON 조회 CLI (`P08_INSPECT_DATABASE_URL`)
3. **P02 MarketLab 모바일 프로필 생성 (`mobile-profile`)**:
   `P08_MOBILE_ORIGIN`은 경로 없는 `https://host[:port]` 형식만 허용한다.
   ```bash
   # 디버그/에뮬레이터 QA: -Pnu54MarketProfile=loopback
   # 스테이징 HTTPS 배포:
   P08_PROFILE=/tmp/p08-profile.json P08_RPC="http://127.0.0.1:8545" \
   P08_MOBILE_ORIGIN="https://market.demo.YOUR_DOMAIN.com" \
   P08_MOBILE_CA_DER="/path/to/market-ca.der" \
     go run ./products/p08-market-services/cmd/marketd mobile-profile
   # 출력 문자열(origin|digest|base64CA)을 P02 빌드 시 -Pnu54MarketProfile="..." 로 전달
   ```

---

### 4.5 P03 Cloud MPC Wallet 운영 가이드 (`products/p03-cloud-mpc-wallet`)

P03은 **코디네이터 + 3-자(A/B/C) 참여자 + 신원/승인 게이트웨이 + 모바일 네이티브 라이브러리**로 구성된 분산 서명 지갑이다 ([`products/p03-cloud-mpc-wallet/README.md`](../../products/p03-cloud-mpc-wallet/README.md)).

| 바이너리 | 책임 & 설정 | 연결 및 격리 요구사항 |
| :--- | :--- | :--- |
| **`mpc-participant`** (x3: A, B, C) | 각자의 `0700` 저장소·`0600` 32B AES 키, 독립 TLS 1.3 mTLS 인증서·SPKI 핀 보유 | `-config participant-{a,b,c}.json` |
| **`mpc-coordinator`** | 요청/에포크 조율, A/B/C 대사, 선택적 W24 운영자 콘솔(`OperatorConsole`은 지갑과 **별도 리슨/Origin 필수**) | `P03_DATABASE_URL="service=nu54-supabase-p03"` (`nu54_p03_service`), `-config coord.json` |
| **`mpc-oidc-gateway`** | Google(`query`, `PKCE=true`) / Apple(`form_post`, `PKCE=false`) OIDC 주체를 pairwise P03 토큰으로 변환 | `-config oidc.json` (설정/시드/`ClientSecretFile` `0600`/`0400` 권한 검사), `-subject-digest <provider-id>` |
| **`mpc-lab-gateway`** | 로컬/데모용 합성 `identity` / `approval` / `recovery` / `operator` HTTPS 게이트웨이 | `-config lab-{role}.json` |
| **`mpc-roster`** | 오프라인 모바일 단말(`P02`) 참여자 CSR 서명 명부 및 계정별 프로필 서명 | `-config roster.json` 또는 `-profile-spec ... -profile-seed ... -profile-out ...` |
| **`mpc-mobile`** | `P02` 단말용 `libnu54_p03.so` (Android `arm64-v8a`) / `libnu54_p03.a` (iOS) | `make -C products/p03-cloud-mpc-wallet mobile-android P03_MOBILE_OUT=... ANDROID_NDK_CLANG=...` |

- **P02 연동 방식**: `{"api":"https://mpc-api...","identity":"https://mpc-id...","approval":"https://mpc-approve...","recovery":"https://mpc-recover..."}` 형식의 JSON을 Base64 인코딩하여 Android `-Pnu54P03Profile=<b64>` (+ 네이티브 참여자 시 `-Pnu54P03Libs=<dir>`) 또는 iOS `NU54_P03_PROFILE`에 주입한다. 코디네이터가 `identity`와 `operator` Origin 충돌을 금지하므로 P03은 **반드시 4개의 분리 HTTPS 호스트(서브도메인)** 로 배치한다.

---

### 4.6 P10 Platform 사전 배포 · 정합성 · 복원 게이트 (`products/p10-platform`)

라이브 데모나 스테이징 배포 직전, 아래 **P10 사전 게이트**를 통과하면 컨트랙트 ABI 불일치, 스키마-정책 드리프트, EIP-712 벡터 깨짐을 사전에 100% 차단할 수 있다:

```bash
# 1. 배포된 컨트랙트(8283-v2.json)와 소비자 설정 파일 정합성 검증 (무트랜잭션 읽기 전용)
python3 -B scripts/testnet_consumer_config.py --check

# 2. ABI 매니페스트 SHA-256 <-> P07 / P05 / Protocol TS / Config 생성기 패리티 검증
python3 -B products/p10-platform/harness/test_abi_manifest_parity.py

# 3. 전체 프로토콜 EIP-712 / CBOR / BLE 프레임 적합성 하네스 (--strict 시 도구 누락도 실패)
python3 -B products/p10-platform/harness/run_conformance.py

# 4. Supabase DB 마이그레이션 및 field-purpose.json 컬럼 등록 정합성 (Part 1의 migrate-supabase.sh가 자동 수행)
# python3 products/p10-platform/database/migrate.py p05

# 5. (실기 보드 플래싱 전) P01 릴리스 서명·매니페스트·부트 핑거프린트·카운터 사전 검증
python3 -B products/p01-device-firmware/scripts/verify_board_release.py --help
```

- **격리 복원(`recovery/`) 및 코호트 게이트(`release/`)**: 스테이징/프로덕션 환경에서는 `Pxx_RECOVERY_DATABASE_URL`(`nu54_p10_recovery_route_only`), `Pxx_RECOVERY_SCOPE`, `Pxx_RECOVERY_MANIFEST`를 설정해 `Service.OpenRecoveryGate`가 비활성 세대 입구를 503으로 격리한다. 백업·검증·전환은 [`products/p10-platform/recovery/README.md`](../../products/p10-platform/recovery/README.md) (`recover.py backup|inspect`, `cutover.py`), 릴리스 코호트 포털은 `fleet_portal.py` (`:8446` mTLS)를 사용한다.

---

## Part 5. Phone (`P02`) 및 Tablet (`P04`) Android 빌드, 프로비저닝, 연결

> [!WARNING]
> **다중 기기 안전 규칙**: `./gradlew installDebug`는 연결된 모든 Android 기기에 동시 설치되므로 **절대 실행하지 않는다**. 반드시 `adb devices -l`로 시리얼을 확인한 뒤 [`deploy/mobile/install-android-device.sh`](../../deploy/mobile/install-android-device.sh) `--serial <SERIAL>`만 사용한다.  
> 또한 `products/p04-merchant-kiosk/scripts/provision-dev.ts`는 내부적으로 `adb shell run-as`를 호출하므로, **두 기기가 모두 USB로 연결된 상태에서는 반드시 `ANDROID_SERIAL="$TABLET_SERIAL"`를 지정**해야 Phone에 잘못 들어가는 사고를 막을 수 있다.

### 5.1 연결된 기기 시리얼 식별

```bash
adb devices -l
export PHONE_SERIAL="<예: R3CR80XXXXX>"
export TABLET_SERIAL="<예: R52T40YYYYY>"
```

### 5.2 Phone (`P02`, `com.nu54renter`) 빌드타임 입력 준비 & 설치

[`products/p02-user-app/metro.config.js`](../../products/p02-user-app/metro.config.js)는 `NU54_P09_PUBLIC_ORIGIN`, `NU54_CUSTOMER_ORDER_BUILD`, `NU54_INSTALL_AUTHORITY_HEX`를 Metro 캐시 키로 사용하므로 **값 변경 시 반드시 `--reset-cache` 또는 clean Gradle 빌드**를 수행한다.

```bash
# [필수/권장] Wave 0에서 확정한 단일 HTTPS 오리진 (path 없이 scheme+host만!)
export NU54_P09_PUBLIC_ORIGIN="https://YOUR-GATEWAY-HOST"

# [선택: 로컬 루프백/에뮬레이터 디버그 데모 전용] release APK 빌드 시에는 반드시 비워 둔다
# adb -s emulator-5580 reverse tcp:8080 tcp:8080
# export NU54_P09_DEV_ORIGIN="http://127.0.0.1:8080"

# [필수] 보드 등록(W04) 권한 P-256 공개키 (04 + 128hex)
export NU54_INSTALL_AUTHORITY_HEX="$(python3 -B products/p01-device-firmware/scripts/enroll_board.py authority-pin /path/to/enrollment-authority.pub)"

# [선택: 매장 등록 없는 v2 주문/픽업 QR 활성화 시] 고객 입구 + OrderEscrow JSON 파일 경로
# cat > /tmp/customer-order-build.json <<'EOF'
# {
#   "entrance": {"origin": "https://customer.demo.YOUR_DOMAIN.com", "ca": "<BASE64_CA_DER>", "pin": "<64HEX_SPKI>"},
#   "payment":  {"chain": 8283, "contract": "0x7f331e90121513ec0246331509bdc58a15668997", "asset": "0x6cc9a40694b62d37708c498f4f767f13807765ea", "token": {"name":"NU54 Test KRW","symbol":"tKRW","label":"tKRW","decimals":2}, "rpc": "https://api.test.stablenet.network/"}
# }
# EOF
# export NU54_CUSTOMER_ORDER_BUILD="/tmp/customer-order-build.json"

./deploy/mobile/install-android-device.sh \
  --app p02 \
  --serial "$PHONE_SERIAL" \
  --build \
  --reverse
```

- **Extended P1 (MarketLab / Cloud MPC 포함 APK 빌드 시)**: `products/p02-user-app/android/`에서 직접 `:app:assembleDebug`를 실행할 때 `-Pnu54MarketProfile="..."` (디버그 시 `loopback` 가능) 및 `-Pnu54P03Profile="<b64>"` `-Pnu54P03Libs="/abs/path/to/p03-libs/android"`를 추가한 뒤, `adb -s "$PHONE_SERIAL" install -r products/p02-user-app/android/app/build/outputs/apk/debug/app-debug.apk`로 단독 설치한다.

### 5.3 Tablet (`P04`, `com.nu54kiosk`) 빌드 · 설치 · 개발 프로비저닝

```bash
# 1. Tablet 전용 빌드 & 설치 (8081, 8090, 8091, 8092 adb reverse 포함)
./deploy/mobile/install-android-device.sh \
  --app p04 \
  --serial "$TABLET_SERIAL" \
  --build \
  --reverse

# 2. (기존 v1 대여 결제 화면 테스트 시) P04 provision-dev.ts로 attestation / indexer / anchor-url 주입
O="products/p05-operations-backoffice/bin/opsctl"
"$O" attestation issue --merchant "<KIOSK_ADDR>" --payout "<PAYOUT_ADDR>" --name "NU54 Demo Cafe" > /tmp/p04-att.json

# 주의: 반드시 ANDROID_SERIAL="$TABLET_SERIAL" 지정 + anchor-server(:8095) 사용 시 adb reverse 추가!
adb -s "$TABLET_SERIAL" reverse tcp:8095 tcp:8095
ANDROID_SERIAL="$TABLET_SERIAL" node --experimental-strip-types products/p04-merchant-kiosk/scripts/provision-dev.ts \
  --attestation /tmp/p04-att.json \
  --rpc "https://api.test.stablenet.network/" \
  --indexer "http://127.0.0.1:8082" \
  --anchor-url "http://127.0.0.1:8095/anchor"

# 3. TimeAnchor 자동 서명 서버 (:8095) 별도 터미널에서 기동 (필요 시)
ANDROID_SERIAL="$TABLET_SERIAL" node --experimental-strip-types products/p04-merchant-kiosk/scripts/anchor-server.ts
```

### 5.4 모바일 네트워크 연결 방식 선택 (3-Tier 장애 복구)

| 티어 | 연결 방식 | 명령 / 설정 | 권장 용도 |
| :---: | :--- | :--- | :--- |
| **Tier 1 (주 경로)** | **단일 고정 HTTPS/WSS 터널** (`demo-gateway.mjs` + Tailscale Funnel / Cloudflared) | 앱 내 `SimV2BridgeClient`에 `wss://YOUR-GATEWAY/sim/v2/sim`, `httpBase: https://YOUR-GATEWAY/sim`, Travel v3는 `https://YOUR-GATEWAY/travel` | 케이블 없이 태블릿·보드 들고 이동하며 무선 시연 (`usesCleartextTraffic=false` 준수) |
| **Tier 2 (Wi-Fi 폴백)** | **현장 전용 모바일 핫스팟 / LAN** | Mac 핫스팟 연결 후 `https://<Mac-LAN-IP>` (Caddy 자체 CA 또는 mTLS 필요 — `usesCleartextTraffic=false` 때문에 HTTP LAN IP는 릴리스 빌드에서 차단됨) | 전시장 공용 인터넷 불안정 시 |
| **Tier 3 (최후 보장)** | **USB 유선 `adb reverse`** | `--reverse` (또는 `adb -s <SERIAL> reverse tcp:8080 tcp:8080` + `8081/8090/8091/8092`) → 앱 내 `http://127.0.0.1:8080/...` 또는 `http://127.0.0.1:8092` | Wi-Fi 전면 마비/전파 간섭 시 5초 내 즉시 복구 |

---

## Part 6. 22:00 KST 실물 보드 플래싱, 08:30 최종 점검, 09:00 라이브 데모 및 폴백

### 6.1 오늘 밤 22:00 실물 `nu-54v-dk` 보드 플래싱 및 스왑-인

#### Step 1: 펌웨어 빌드 (Spending + APPROTECT + Release Signing)
실물 보드를 **1대만** USB/J-Link로 연결하고(다수 보드 동시 연결 금지), 오프라인 서명키와 등록 권한 공개키를 지정한다:

```bash
export NU54_SIGNING_KEY="/path/to/offline/nu54-release-signing.pem"
export NU54_INSTALL_AUTHORITY_HEX="<64바이트 또는 65바이트 uncompressed P-256 공개키 hex>"
# 테스트넷 주문 서명 활성화 시:
export NU54_COMMISSIONED_WALLET_CHAINS=1

python3 -B products/p01-device-firmware/scripts/fw.py build \
  --release \
  --spending \
  --approtect \
  --security-counter=1
```

#### Step 2: 릴리스 서명·매니페스트 검증 후 플래싱
```bash
# 1. 플래싱 전 릴리스 아티팩트/부트 핑거프린트/시큐리티 카운터 검증
python3 -B products/p01-device-firmware/scripts/verify_board_release.py --help

# 2. 단독 연결된 보드에 플래싱 및 리셋
python3 -B products/p01-device-firmware/scripts/fw.py flash
python3 -B products/p01-device-firmware/scripts/fw.py reset
```

#### Step 3: 실물 보드 수동 인수 시험 (5분)
1. **기본 광고 확인**: 부팅 후 `LED1..LED4`가 `FACTORY` 패턴을 표시하고 BLE 광고 이름이 `NU54 <6hex>`, 제조사 데이터가 `4e3500`인지 확인
2. **등록 창(`SW4` 1초 홀드)**: `SW4`를 1초 이상 누르면 제조사 데이터가 `4e3501`로 즉시 갱신(`H-06`)되는지 P02 스캔 화면에서 확인
3. **시뮬레이터 → 실물 BLE 스왑-인**:
   - Phone `P02` 개발자 설정에서 `sim-v2-bridge`(`configureSimV2DevBridge({ enabled: false })`)를 **해제**
   - BLE 스캔으로 실물 보드 `NU54 <6hex>` 선택 → `RENTAL` 등록(`0x8d subOp=3`) 완료 → `4e3500` 즉시 복귀 확인
   - 결제 승인(`SW1` + 4자리 PIN) 1건 및 반납 초기화(`0x8d subOp=4` 또는 `SW2+SW3` 5초 코드) 동작 확인
4. **데모 스택 전환**: 실물 보드만 사용할 경우 `--no-sim`으로 데모 스택을 기동할 수 있다. (단, 아래 **폴백 대본**을 위해 `p01-device-simulator`는 켜두는 것을 권장한다!)

---

### 6.2 내일 아침 08:30 – 09:00 KST 최종 프리플라이트 체크리스트

08:30 KST 정각에 아래 순서대로 1회 점검한다:

1. **Sepolia `setSpender` 완료 확인**:
   ```bash
   cast call 0x5987011531B99084b1ff099Be55fC53833bF704b "spender()(address)" \
     --rpc-url https://ethereum-sepolia-rpc.publicnode.com
   # -> 0x8270890C8F2B84785F42a41cCdD695aaC3fb1053 확인
   ```
2. **Mac 데몬 + 단일 게이트웨이 + 영구 터널 기동**:
   ```bash
   # 터미널 1: 4대 핵심 데몬 기동
   ./deploy/demo/start-demo-stack.sh
   # 터미널 2: 단일 오리진 게이트웨이 (:8080)
   node deploy/demo/demo-gateway.mjs
   # 터미널 3: 고정 HTTPS 터널 (예: Tailscale Funnel 또는 Cloudflare Named Tunnel)
   tailscale funnel 8080
   ```
3. **원샷 전체 서비스 헬스 · Travel Map/GPT · Supabase/P07 동기화 확인**:
   ```bash
   curl -fsS "http://127.0.0.1:8080/demo/healthz"
   # -> "ok": true 및 opsd, indexer, recordsd, p01-sim, placesd 모두 true 확인

   node deploy/demo/verify-travel-gpt.mjs --gateway http://127.0.0.1:8080 --require-openai
   ```
4. **Vercel P05 Ops Web 확인**:
   - Chrome에서 `https://YOUR-VERCEL-APP.vercel.app/ops/` 접속 (또는 `?api=https://YOUR-GATEWAY/ops-api&explorer=https://YOUR-GATEWAY/explorer`)
   - DevTools Console 에러 `0건`, Network `4xx/5xx` `0건`, 환전/대여/지원큐 탭 정상 로드 확인
5. **모바일 실기 배터리 & USB 예비 연결 확인**:
   - Phone `P02` & Tablet `P04` 화면 자동 꺼짐 10분 이상 설정, USB `adb reverse` 케이블 대기

---

### 6.3 09:00 KST 라이브 데모 시연 대본 & BLE 장애 시 폴백

| 순서 | 시연 장면 | 조작 주체 | 화면 / 확인 포인트 |
| :---: | :--- | :--- | :--- |
| **1** | **공항/지점 보드 대여 등록** | Phone `P02` + `NU-54V-DK` 보드 | 보드 `SW4` 1s → BLE 광고 `4e3501` → P02 `0x8d subOp=3`(`RENTAL`) 등록 및 128B Ed25519 증명 발급 |
| **2** | **Sepolia USDC → StableNet tKRW 정방향 충전** | Phone `P02` + `opsd` + `p07-indexer` | `ChargeDeposit` (`11155111`) 입금 → `WonPool` (`8283`) 고정환율 `140,000` (`1,400원/USDC`) 지급 → Vercel `/ops/` 및 P07 Explorer 실시간 반영 |
| **3** | **가맹점 즉시 Tax-Free 결제** | Tablet `P04` + 보드 `SW1`/PIN | `OrderEscrow tKRW` 즉시 부가세 차감(`order_tax_summary`) 견적 → 보드 `SW1` + 4자리 PIN 서명 → `SettlementV2` 정산 완료 |
| **4** | **여행자 컨시어지 / 지원 에스컬레이션** | Phone `P02` (`P09`) → Vercel `/ops/` (`P05`) | `recordsd` 에스컬레이션 접수 → Vercel `/ops/` 지원 큐에서 운영자 응답 → `P02` 실시간 동기화 |
| **5** | **반납 · 역환전 · 제로화 증명** | Vercel `/ops/` (`RentalReturnConsole`) + 보드 | 잔여 `tKRW` → `WonReturnVault`(`8283`) → `WonRedeem`(`11155111`) USDC 환급 → `0x8d subOp=4` 128B Wipe Attestation + `P_RESET_DONE` LED 확인 |

> [!CAUTION]
> **긴급 폴백 절차 (현장 BLE 전파 간섭 또는 보드 배터리 문제 발생 시)**:
> 1. Phone `P02` 개발자 토글에서 `sim-v2-bridge`를 **즉시 활성화**한다 (`http://127.0.0.1:8092` via `adb reverse` 또는 `wss://YOUR-GATEWAY/sim/v2/sim`).
> 2. Mac 브라우저(또는 프로젝터 보조 창)에 **`http://127.0.0.1:8080/sim/`** (또는 `http://127.0.0.1:8092/`)을 띄운다.
> 3. 이 UI는 실제 C 펌웨어 53개 소스가 컴파일된 `nu54_fw_sim`을 직접 구동하며, **4-SW 버튼 패드 / 4-LED 실시간 점멸 / 가상 PIN 패드 / `flash.bin` `0x5570..0x5577` 검사기**를 그대로 보여주므로 시연 흐름을 1초의 중단 없이 100% 완주할 수 있다.

---

## Part 7. DevOps 및 SaaS 아키텍처 개선 제안 (Free Tier 및 라이브 데모 안정성)

현재 코드베이스 구조와 무료 SaaS 한계를 분석한 결과, 다음 **3가지 운영 패턴**을 적용하면 데모·스테이징 신뢰성과 개발자 마찰을 대폭 줄일 수 있다.

### Proposal A — 단일 오리진 통합 게이트웨이 ([`deploy/demo/demo-gateway.mjs`](../../deploy/demo/demo-gateway.mjs) & [`deploy/demo/Caddyfile.example`](../../deploy/demo/Caddyfile.example))

- **기존 문제**: `opsd`, `indexer`, `recordsd`, `p01-sim`마다 별도 Quick Tunnel(`*.trycloudflare.com`) 4개를 띄우면 재시작할 때마다 URL이 무작위로 바뀌어 Vercel과 Android APK 설정이 매번 깨진다.
- **개선 패턴**:
  - 로컬 Mac에서 무의존성 Node 게이트웨이 `demo-gateway.mjs`(`127.0.0.1:8080`) 하나만 띄워 `/ops-api/*`, `/explorer/*`, `/travel/*`, `/places/*`, `/market/*`, `/sim/*`(WS 포함) **및** 경로 없는 모바일 빌드 오리진용 루트 API 디스패치를 모두 묶는다.
  - 앞단에 **Tailscale Funnel**(무료 고정 `*.ts.net`), **Cloudflare Named Tunnel**, 또는 **ngrok 무료 고정 도메인** 1개만 연결하면 URL이 영구 고정되고, `GET /demo/healthz` 한 번으로 전 서비스 상태를 JSON으로 관측할 수 있다.
  - 스테이징/프로덕션 Linux 서버에서는 동봉된 `deploy/demo/Caddyfile.example`을 그대로 사용해 자동 Let's Encrypt TLS + zstd/gzip + WebSocket 프록시를 구성할 수 있다.

### Proposal B — Zero-Cold-Start Free-Tier 클라우드 하이브리드 아키텍처

완전 무인(Mac 전원 꺼짐 포함) 상시 스테이징이 필요할 때는 다음 조합이 비용 `$0`으로 콜드 스타트와 DB 일시 중지를 모두 방어한다:
1. **Vercel Edge Rewrites (Same-Origin 프록시)**: `products/p05-operations-backoffice/web/vercel.json`에 `/v2/:path*` → 백엔드 터널/서버, `/v2/explorer/:path*` → P07 익스플로러 리라이트를 추가하면 `VITE_API_BASE=""` 상태로 **완전한 동일 오리진(Zero CORS)** 운영이 가능하다.
2. **Supabase Free Tier + 5일 주기 하트비트 크론**:
   - Free Tier의 최대 함정은 **7일간 DB 쿼리가 없으면 프로젝트가 자동 Pause**된다는 점이다. GitHub Actions 스케줄(`cron: '0 0 */5 * *'`) 또는 무료 UptimeRobot/BetterStack 5분 모니터가 백엔드 `/v2/explorer/exchange`(실제 Supabase `SELECT` 발생!)를 주기적으로 두드리면 영구 활성 상태를 유지할 수 있다.
   - `P09 placesd`의 대용량 XYZ 지도 타일 PNG는 `Supabase Storage Public Bucket` 또는 `Cloudflare R2` 무료 티어(10GB egress 무료)에 오프로드하고 게이트웨이가 `/v1/map/*`만 버킷으로 라우팅한다.
   - `P09 erase-worker`처럼 1초 폴링으로 Supabase 풀 커넥션을 상시 점유하는 보조 워커는 데모/스테이징 시 상시 데몬 대신 15분 간격 크론/온디맨드 실행으로 전환해 Free Tier 커넥션(`<= 10`)을 핵심 API에 양보한다.
3. **Koyeb / Render Free Tier + 5분 `/demo/healthz` 킵얼라이브**: PaaS 무료 티어 컨테이너(15분 슬립)를 쓸 경우에도 무료 외부 헬스체크 모니터가 5분마다 `/v2/explorer/exchange`를 호출해 슬립 진입을 억제할 수 있다.
4. **H-08 서명된 배포 설정 핫리로드(`P05_DEPLOYMENT_CONFIG_FILE`)**: Part 4.3처럼 `opsctl deployment-config sign`으로 새 컨트랙트 주소를 서명해 원자 교체하면 `P02` Phone APK를 재빌드·재설치하지 않고도 즉시 주소를 전환할 수 있다.

### Proposal C — 전시장 네트워크 장애 회복력 & 관측성 팩 (Observability & Failover)

1. **통합 대시보드 (`http://127.0.0.1:8080/`)**: `demo-gateway.mjs` 루트 접속 시 브라우저에서 6개 백엔드 라우트 목록과 `/demo/healthz` 실시간 상태를 즉시 확인할 수 있다. 발표 직전 프로젝터가 아닌 운영자 노트북 탭 하나만 열어두면 어느 프로세스가 죽었는지 1초 만에 식별된다.
2. **3단 네트워크 자동 폴백**: `고정 HTTPS 터널` → `Wi-Fi 핫스팟` → `USB adb reverse` 순으로 준비하고, `install-android-device.sh --reverse`가 이미 4개 포트를 미리 열어두므로 무선 단절 시 앱 설정에서 `127.0.0.1`만 누르면 5초 내 복구된다.
3. **C-HAL 펌웨어 동등 시뮬레이터 1-클릭 전환**: `p01-device-simulator`는 53개 실제 C 펌웨어 코어를 링크하므로, 실기 보드 BLE 전파 간섭 시에도 시연 흐름의 암호·세션·LED 상태 전이를 손실 없이 완주한다.
