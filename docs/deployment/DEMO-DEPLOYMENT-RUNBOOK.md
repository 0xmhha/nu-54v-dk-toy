# NU-54V-DK 라이브 데모 배포 및 실기 전환 통합 매뉴얼 (2026-12-03 ~ 12-04 09:00 KST)

이 문서는 **2026-12-03 밤(22:00 KST 실물 보드 수령·플래싱)**부터 **2026-12-04 02:55 KST(Sepolia 타임락 해제)**, 그리고 **2026-12-04 09:00 KST 라이브 데모**까지 그대로 복사·붙여넣기로 따라 실행할 수 있도록 작성한 단계별 운영 매뉴얼이다.

> [!CAUTION]
> **보안 불변식**: 어떠한 단계에서도 실제 개인키(Private Key), 니모닉 시드, 패스프레이즈, DB 비밀번호를 터미널 명령어 인자(`postgresql://user:pass@...`), `.env.example`, Git 커밋, 로그에 남기지 않는다. DB 자격증명은 `PGSERVICEFILE` + `chmod 0600 ~/.pgpass`를, 이더리움 서명은 암호화된 키스토어(`~/.nu54/keystores/`)와 임시 `0600` 비밀번호 파일만 사용한다.

---

## 전체 아키텍처 요약

- **프론트엔드 (운영 백오피스 P05 Web)**: Vercel Free Tier (`base: "/ops/"` + `vercel.json` 리라이트/보안 헤더)
- **데이터베이스**: Supabase Free Tier PostgreSQL (Supavisor **Session Mode Pooler `:5432`**, IPv4 호환, 6개 오너 스키마 + `public` 6개 레거시 테이블 RLS 완전 차단)
- **Go 백엔드 데몬 + C-HAL 시뮬레이터**: Mac 상시 기동 + Cloudflare Tunnel (`0 ms` 콜드 스타트, 루프백 불변식 준수)
  - `127.0.0.1:8081` → `p07-indexer charge-exchange` (Supabase PG + StableNet `8283` / Sepolia `11155111` 실 RPC)
  - `127.0.0.1:8090` → `p05 opsd --dev` (Vercel HTTPS CORS 연동)
  - `127.0.0.1:8091` → `p09 recordsd --dev` (`--p05-url http://127.0.0.1:8090`)
  - `127.0.0.1:8092` → `p01-device-simulator` (22:00 이전 시연/리허설 & BLE 장애 시 폴백)
- **모바일 실기**: Phone `P02` (`com.nu54renter`) + Tablet `P04` (`com.nu54kiosk`) — `adb -s <SERIAL>` 격리 설치
- **블록체인 테스트넷**: StableNet Testnet (`8283`) + Ethereum Sepolia (`11155111`)

---

## Part 1. Supabase Free Tier DB 구축 · 마이그레이션 · PostgREST 격리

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
3. `$HOME/.pgpass`의 `REPLACE_WITH_*` 부분을 실제 비밀번호로 채운다 (`postgres` 비밀번호 + 아래 1.3에서 설정할 앱 롤 7개의 고유 비밀번호).

### 1.3 사전 점검 · 6개 오너 마이그레이션 · PostgREST 잠금 실행

저장소 루트에서 실행한다:

```bash
export PGSERVICEFILE="$HOME/.pg_service.conf"
export PGPASSFILE="$HOME/.pgpass"

./deploy/supabase/migrate-supabase.sh
```

이 스크립트는 다음을 순서대로 자동 수행한다:
1. `service=nu54-supabase-migrator` 연결 및 `PGPASSFILE=0600` 검증
2. `deploy/supabase/00-preflight-and-lockdown.sql` 실행 → `REVOKE CREATE ON SCHEMA public FROM PUBLIC;`
3. `migrate.py`로 `p03`, `p05`, `p07`, `p08`, `p09`, `p10` 전체 마이그레이션 및 `field-purpose.json` 정책 검증
4. `deploy/supabase/00-preflight-and-lockdown.sql` 재실행 →
   - `public` 스키마 레거시 6개 테이블(`merchants`, `rentals`, `attestations`, `audit_log`, `receipts`, `cursor`)에 `REVOKE ALL FROM PUBLIC, anon, authenticated` + `ENABLE ROW LEVEL SECURITY` 적용
   - 7개 최소 권한 로그인 롤(`nu54_p05_app`, `nu54_p07_ingest_app`, `nu54_p07_public_app`, `nu54_p09_app`, `nu54_p03_app`, `nu54_p08_keeper_app`, `nu54_p08_inspector_app`) 생성 및 권한 부여
5. `public_create_revoked=t | legacy_rls_enabled=6/6 | anon_privs=0` 출력 확인

### 1.4 앱 로그인 롤 비밀번호 설정 & PostgREST 비노출 검증

`00-preflight-and-lockdown.sql`은 비밀번호를 하드코딩하지 않으므로, `psql` 대화형 `\password` 명령으로 7개 롤의 비밀번호를 설정한다 (`~/.pgpass`에 적은 값과 일치시킨다):

```bash
psql "service=nu54-supabase-migrator" <<'EOF'
-- 또는 대화형 psql에서 각각 \password <role> 실행 권장 (셸 히스토리 미기록)
EOF

# 대화형 세션 진입 후 아래를 한 줄씩 입력:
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
| **비활성 일시 중지** | **7일간 활동 없으면 자동 Pause** | 오늘(12/03) 밤 마이그레이션 + 내일(12/04) 08:30 헬스체크로 활성 유지 |
| **타임아웃/슬립** | 없음 (상시 유지) | 유휴 슬립 없음; 단, Pooler idle timeout 대비 `pgxpool` 자동 재연결 내장 |

---

## Part 2. Vercel Free Tier 배포 (`P05 Operations Backoffice Web`)

`products/p05-operations-backoffice/web/vite.config.ts`는 `base: "/ops/"`로 설정되어 있으며, 이미 생성된 `products/p05-operations-backoffice/web/vercel.json`이 `/` → `/ops/` 리다이렉트, `/ops/assets/*` → `/assets/*` 리라이트, `/ops/*` SPA 폴백, 그리고 보안 헤더(`nosniff`, `no-referrer`, `DENY`)를 제공한다.

### 2.1 Vercel 프로젝트 설정 값 (웹 대시보드 또는 CLI)

1. [Vercel Dashboard](https://vercel.com/new) → **Import Git Repository** (`0xmhha/nu-54v-dk-toy`)
2. **Project Settings** 입력:
   - **Framework Preset**: `Vite`
   - **Root Directory**: `products/p05-operations-backoffice/web`
   - **Install Command**: `pnpm install` (모노레포 루트 `pnpm-workspace.yaml` 자동 인식)
   - **Build Command**: `pnpm build`
   - **Output Directory**: `dist`
3. **Environment Variables** 설정 (`.env.example` 참고 — **비밀값 입력 금지**):
   - `VITE_API_BASE` = `https://ops.demo.YOUR_DOMAIN.com` (Part 3에서 만든 `opsd` Cloudflare Tunnel HTTPS 도메인; Quick Tunnel 사용 시 발급된 `https://*.trycloudflare.com` URL 입력 후 재배포)
   - `VITE_EXPLORER_BASE` = `https://explorer.demo.YOUR_DOMAIN.com` (Part 3의 `p07-indexer` 공개 익스플로러 HTTPS 도메인)
   - `VITE_PILOT_ASSETS` = `tKRW,tUSDC` (선택)
4. **Deploy** 클릭.

> [!TIP]
> `VITE_API_BASE` 또는 `VITE_EXPLORER_BASE`를 재빌드 없이 즉석에서 전환해야 할 때는 브라우저 주소창 쿼리 파라미터(`https://<your-app>.vercel.app/ops/?api=https://...&explorer=https://...`)를 사용할 수도 있다 (`src/api.ts` 내장 지원).

### 2.2 배포 후 검증 (404 0건 & 보안 헤더 확인)

배포 URL(예: `https://nu54-ops.vercel.app`) 확인 후:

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

### 2.3 CORS 일치 검증

Vercel에서 브라우저가 `opsd` 및 `p07-indexer`를 호출할 수 있도록, Part 3의 `demo.env`에 **끝 슬래시(`/`) 없이** 정확한 Vercel Origin을 넣는다:
```dotenv
P05_OPERATOR_ORIGIN="https://YOUR-VERCEL-APP.vercel.app"
P07_CORS_ORIGIN="https://YOUR-VERCEL-APP.vercel.app"
```

---

## Part 3. Go 백엔드 데몬 호스팅 & 테스트넷/Supabase 연결

### 3.1 옵션 A (강력 권장): Mac 상시 기동 + `cloudflared` 터널 (`0 ms` 콜드 스타트)

`opsd --dev`와 `recordsd --dev`는 설계상 루프백 바인딩(`127.0.0.1`)을 강제한다. 로컬 Mac에서 데몬을 띄우고 `cloudflared`로 HTTPS/WSS를 종단하면:
- **콜드 스타트 `0 ms`** (Render 무료 티어 15분 슬립 위험 제거)
- `p01-device-simulator` (`:8092`)와 동일 호스트 공유 (`adb reverse` + 무선 `wss://` 동시 지원)
- `cloudflared` 바이너리 사전 확인: `which cloudflared` (`/opt/homebrew/bin/cloudflared`)

#### Step 1: `demo.env` 준비
```bash
cp deploy/demo/demo.env.example deploy/demo/demo.env
# 편집기로 P05_OPERATOR_ORIGIN, P07_CORS_ORIGIN, PGSERVICEFILE, PGPASSFILE 확인
```

#### Step 2: Cloudflare Tunnel 설정 (Named Tunnel 또는 Quick Tunnel)

- **방법 1 — Named Tunnel (커스텀 도메인 보유 시 권장, 고정 URL)**:
  ```bash
  cloudflared tunnel login
  cloudflared tunnel create nu54-demo
  cloudflared tunnel route dns nu54-demo ops.demo.YOUR_DOMAIN.com
  cloudflared tunnel route dns nu54-demo records.demo.YOUR_DOMAIN.com
  cloudflared tunnel route dns nu54-demo explorer.demo.YOUR_DOMAIN.com
  cloudflared tunnel route dns nu54-demo sim.demo.YOUR_DOMAIN.com

  cp deploy/demo/cloudflared-config.example.yml "$HOME/.cloudflared/nu54-demo.yml"
  # ~/.cloudflared/nu54-demo.yml 내 credentials-file UUID 및 hostname 수정
  ```
  `deploy/demo/demo.env`에 `CLOUDFLARED_CONFIG="$HOME/.cloudflared/nu54-demo.yml"` 활성화 후:
  ```bash
  ./deploy/demo/start-demo-stack.sh --cloudflared
  ```

- **방법 2 — Quick Tunnel (도메인 없을 때 즉시 HTTPS URL 발급)**:
  터미널 1에서 데몬 스택 기동:
  ```bash
  ./deploy/demo/start-demo-stack.sh
  ```
  별도 터미널에서 필요한 서비스별 Quick Tunnel 실행 (무작위 `https://*.trycloudflare.com` 발급):
  ```bash
  cloudflared tunnel --url http://127.0.0.1:8090   # -> VITE_API_BASE
  cloudflared tunnel --url http://127.0.0.1:8081   # -> VITE_EXPLORER_BASE
  cloudflared tunnel --url http://127.0.0.1:8091   # -> P09 (필요 시)
  cloudflared tunnel --url http://127.0.0.1:8092   # -> P01 Sim WSS (무선 시연 시)
  ```
  > Quick Tunnel URL은 재시작 시 바뀌므로, 발급 후 Vercel 환경변수(`VITE_API_BASE`, `VITE_EXPLORER_BASE`) 또는 `?api=...&explorer=...` 쿼리를 맞춘다.

#### Step 3: 기동 확인 및 추가 선택 데몬 (필요 시)
`start-demo-stack.sh`가 기본적으로 기동하는 4개 핵심 서비스 외에 아래 Go 데몬이 시연에 필요할 경우 별도 터미널에서 실행한다:
- `placesd` (P09 공개 장소/리뷰): `go run ./products/p09-travel-ai/cmd/placesd --listen 127.0.0.1:8098 --trust-key <PUBKEY_HEX_FILE>`
- `marketd` (P08 마켓 키퍼): `go run ./products/p08-market-services/cmd/marketd` (`nu54_p08_keeper_app` 사용)
- `mpc-coordinator` (P03 클라우드 MPC): `go run ./products/p03-cloud-mpc-wallet/cmd/mpc-coordinator` (`nu54_p03_app` 사용)

### 3.2 옵션 B (대안): Render Free Tier 컨테이너 (`deploy/demo/render.yaml`)

Mac을 데모 중 인터넷에 연결할 수 없는 경우 `deploy/demo/render.yaml` Blueprint를 사용할 수 있으나 다음 제약이 있다:
1. **15분 유휴 시 슬립(50초+ 콜드 스타트)** — 08:45 KST부터 5분마다 `/v2/explorer/exchange` 핑 필요.
2. `opsd --dev` / `recordsd --dev`는 `0.0.0.0:$PORT` 바인딩을 거부하므로, Render에서 `opsd`를 띄우려면 **전체 mTLS 모드(`serveCommerce`)** + Supabase `P05_COMMERCE_DATABASE_URL` + 운영자 Chrome PKCS#12 인증서 설치가 필요하다.
3. 따라서 **내일 09:00 라이브 데모는 옵션 A(Mac + `cloudflared`)를 표준으로 사용한다.**

---

## Part 4. Phone (`P02`) & Tablet (`P04`) Android 빌드 · 설치 · 연결

> [!WARNING]
> **다중 기기 안전 규칙**: `./gradlew installDebug`는 연결된 모든 Android 기기에 동시 설치되므로 **절대 실행하지 않는다**. 반드시 `adb devices -l`로 시리얼을 확인한 뒤 `deploy/mobile/install-android-device.sh --serial <SERIAL>`만 사용한다.

### 4.1 연결된 기기 시리얼 식별

```bash
adb devices -l
```
예시 출력에서 Phone(`P02`) 시리얼과 Tablet(`P04`) 시리얼을 각각 메모한다:
- `PHONE_SERIAL=<예: R3CR80XXXXX>`
- `TABLET_SERIAL=<예: R52T40YYYYY>`

### 4.2 빌드 및 명시적 시리얼 설치

P02(`com.nu54renter`)와 P04(`com.nu54kiosk`)는 각각 독립 빌드 및 설치한다:

```bash
# P02 Phone 빌드 (필요 시 P09 origin 및 enrollment authority 주입)
# export NU54_P09_PUBLIC_ORIGIN="https://records.demo.YOUR_DOMAIN.com"
# export NU54_INSTALL_AUTHORITY_HEX="<64byte_uncompressed_P256_or_130hex_pubkey>"

./deploy/mobile/install-android-device.sh \
  --app p02 \
  --serial "$PHONE_SERIAL" \
  --build \
  --reverse

# P04 Tablet 빌드 & 설치
./deploy/mobile/install-android-device.sh \
  --app p04 \
  --serial "$TABLET_SERIAL" \
  --build \
  --reverse
```

### 4.3 네트워크 연결 방식 선택

| 방식 | 명령 / 설정 | 권장 용도 |
| :--- | :--- | :--- |
| **USB 유선 테더 (가장 안정적 백업)** | `--reverse` 옵션(또는 `adb -s <SERIAL> reverse tcp:8090 tcp:8090` 등 4개 포트 `8081/8090/8091/8092`) → 앱 내 `http://127.0.0.1:<port>` 사용 | 데모 현장 Wi-Fi 불안정 시 즉시 전환용. `AndroidManifest`의 릴리스 `usesCleartextTraffic=false`에서도 `127.0.0.1` 루프백/리버스는 개발 디버그 빌드에서 즉시 동작 |
| **Wi-Fi / LTE 무선 (주 시연 경로)** | 앱 설정 또는 `SimV2BridgeClient`에 Cloudflare Tunnel의 **`https://`** / **`wss://`** URL 입력 | 케이블 없이 손에 들고 태블릿·보드와 시연할 때 사용 (TLS 종단으로 `usesCleartextTraffic=false` 준수) |

---

## Part 5. StableNet `8283` & Sepolia `11155111` 컨트랙트 레퍼런스 및 02:55 KST 타임락 해제

### 5.1 공개 배포 컨트랙트 주소표 (실행 기준선)

출처: `products/p06-stablenet-contracts/deployments/{8283-v2,charge-deposit,redeem-8283-v2}.json`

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
| **Sepolia (`11155111`)** | `TestUSDC3009` | `0x406c5df7d2470ff148e457fabeb083bc401ec7c0` | Block `12251264` |
| **Sepolia (`11155111`)** | `ChargeDeposit` | `0x5987011531b99084b1ff099be55fc53833bf704b` | Block `12251274` (정방향 USDC 예치) |
| **Sepolia (`11155111`)** | `WonRedeem` | `0x8270890C8F2B84785F42a41cCdD695aaC3fb1053` | Block `12258152` (**02:55 KST 이후 `setSpender` 실행 필수**) |

### 5.2 `2026-12-04 02:55:00 KST` 이후 `ChargeDeposit.setSpender(...)` 실행

`deployments/redeem-8283-v2.json`에 기록된 `setSpenderProposal` 파라미터:
- `chargeDeposit`: `0x5987011531B99084b1ff099Be55fC53833bF704b`
- `spenderTarget` (`to`): `0x8270890C8F2B84785F42a41cCdD695aaC3fb1053` (`WonRedeem`)
- `spenderCodehash` (`codeHash`): `0xee763103e5a90cf2acbf53bdb6e884fd36a0a1f40755583420a1009e9a401033`
- `salt`: `0xa62b6314fc629b6ceda5b9f37b0e743802903ff10b748cf2c2ef0c3c054ca489`
- `readyAt`: `1796320500` (**2026-12-04 02:55:00 KST**)
- `lapsesAt`: `1796579700`

> [!IMPORTANT]
> **타임락 검증**: `1796320500` 이전에는 컨트랙트가 revert한다. 반드시 `2026-12-04 02:55 KST` 이후(또는 내일 아침 08:30 사전 점검 시) 실행하고, **개인키를 명령행이나 환경변수에 평문으로 넣지 않고** Keychain/keystore(`--keystore` + 임시 `0600` `--password-file`)로 전송한다.

```bash
SRPC="https://ethereum-sepolia-rpc.publicnode.com"
CHARGE_DEPOSIT="0x5987011531B99084b1ff099Be55fC53833bF704b"
WON_REDEEM="0x8270890C8F2B84785F42a41cCdD695aaC3fb1053"
CODEHASH="0xee763103e5a90cf2acbf53bdb6e884fd36a0a1f40755583420a1009e9a401033"
SALT="0xa62b6314fc629b6ceda5b9f37b0e743802903ff10b748cf2c2ef0c3c054ca489"

# 1. 현재 체인 시각 >= 1796320500 (readyAt) 및 현재 spender 확인 (읽기 전용)
cast block latest --field timestamp --rpc-url "$SRPC"
cast call "$CHARGE_DEPOSIT" "spender()(address)" --rpc-url "$SRPC"

# 2. 드라이런(eth_call 시뮬레이션)으로 성공 여부 사전 확인
cast call "$CHARGE_DEPOSIT" \
  "setSpender(address,bytes32,bytes32)" \
  "$WON_REDEEM" "$CODEHASH" "$SALT" \
  --rpc-url "$SRPC"

# 3. 안전하게 Keychain 비밀번호를 임시 파일(0600)로 읽어 송신 (relayer: sponsor-base 또는 임의의 Sepolia ETH 보유 계정)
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

# 4. 반영 검증 (반드시 WonRedeem 주소가 출력되어야 함)
cast call "$CHARGE_DEPOSIT" "spender()(address)" --rpc-url "$SRPC"
# 기대 출력: 0x8270890C8F2B84785F42a41cCdD695aaC3fb1053
```

---

## Part 6. 오늘 밤 22:00 실물 보드 플래싱 & 내일 09:00 라이브 데모 Runbook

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
2. **Mac 데몬 + 터널 기동**:
   ```bash
   ./deploy/demo/start-demo-stack.sh --cloudflared
   # [OK] p01-device-simulator (:8092), opsd (:8090), recordsd (:8091), p07-indexer (:8081) 확인
   ```
3. **Supabase 연결 수 & P07 인덱서 동기화 확인**:
   ```bash
   curl -sS "http://127.0.0.1:8081/v2/explorer/exchange" | head -c 300
   ```
4. **Vercel P05 Ops Web 확인**:
   - Chrome에서 `https://YOUR-VERCEL-APP.vercel.app/ops/` 접속
   - DevTools Console 에러 `0건`, Network `4xx/5xx` `0건`, 환전/대여/지원큐 탭 정상 로드 확인
5. **모바일 실기 배터리 & 연결 확인**:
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
> 1. Phone `P02` 개발자 토글에서 `sim-v2-bridge`를 **즉시 활성화**한다 (`http://127.0.0.1:8092` via `adb reverse` 또는 `wss://sim.demo.YOUR_DOMAIN.com/v2/sim`).
> 2. Mac 브라우저(또는 프로젝터 보조 창)에 **`http://127.0.0.1:8092/`** (`p01-device-simulator` 브라우저 보드 UI)를 띄운다.
> 3. 이 UI는 실제 C 펌웨어 53개 소스가 컴파일된 `nu54_fw_sim`을 직접 구동하며, **4-SW 버튼 패드 / 4-LED 실시간 점멸 / 가상 PIN 패드 / `flash.bin` `0x5570..0x5577` 검사기**를 그대로 보여주므로 시연 흐름을 1초의 중단 없이 100% 완주할 수 있다.
