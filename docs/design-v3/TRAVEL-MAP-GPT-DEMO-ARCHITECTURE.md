# NU-54V-DK Travel Map, OpenAI GPT & Demo Integration Architecture Plan

> **Document Status**: `FROZEN ARCHITECTURE & VERIFICATION PLAN`  
> **Target Milestone**: Live Demo — `2026-12-04 09:00 KST` (Tablet Kiosk + Android/iOS P02 User App + P05 Ops + P07 Indexer + P09 Travel AI)  
> **Scope**: External Map Architecture (Question #2), OpenAI GPT Integration in `products/p09-travel-ai`, P02 ↔ P09 & Store Info Blockers, Demo Stack & P05 Web Cleanup, Disjoint Parallel Ownership & End-to-End Verification Plan.

---

## 0. Executive Summary & Architectural Invariants

Tomorrow's `09:00 KST` demo connects a tablet kiosk, phone (`products/p02-user-app`), `p05-operations-backoffice` (`opsd` + Vercel backoffice web), `p07-indexer` (Supabase + StableNet 8283 / Sepolia 11155111), and `p09-travel-ai` (`placesd` + `recordsd`) behind the unified single-origin demo gateway (`deploy/demo/demo-gateway.mjs`).

Every change specified in this plan adheres strictly to these non-negotiable engineering and CISO invariants:

1. **Zero Native Build Disruption (<20h Gate)**: `products/p02-user-app/package.json` uses React Native `0.87.1` and React `19.2.3` with **no** `react-native-webview` and **no** native map SDK (`react-native-maps`, Naver/Kakao SDKs). Adding third-party native SDKs risks Gradle lockfile verification, `scripts/android/legal-notices.gradle`, CocoaPods `Podfile.lock`, and native release build regressions right before the demo.
2. **Privacy & Zero-PII-to-LLM Guarantee (CISO)**: All outbound OpenAI GPT payloads in `products/p09-travel-ai` **must** pass through `ScrubPII()` and an explicit field allowlist before serialization. Passport numbers, phone numbers, emails, payment card numbers, EVM/BTC addresses, mnemonic phrases, hex secrets, internal subject UUIDs, accommodation names, and raw user GPS coordinates **must never** leave NU-54 servers to OpenAI or third-party tile CDNs.
3. **Secret Hygiene**: `OPENAI_API_KEY` is read **exclusively** from `os.Getenv("OPENAI_API_KEY")`. It must never be logged, stored in PostgreSQL or files, included in `/healthz` or API responses, or committed in `demo.env.example` or tests.
4. **Fail-Closed Production Invariants**:
   - Production `recordsd` (without `--dev`) and `opsd` (without `--dev`) keep strict TLS 1.3 mTLS and grant enforcement intact.
   - `--dev` binaries (`recordsd --dev`, `placesd --dev`, `opsd --dev`) refuse to start if any production `*_DATABASE_URL`, `DATABASE_URL`, `PGHOST`, or `PGDSN` environment variable is set, and bind only to loopback (`127.0.0.1` / `::1` / `localhost`).
   - Production release builds of `p02-user-app` with `NU54_P09_DEV_ORIGIN=""` retain strict HTTPS-only `approvedTravelOrigin` (`https://host[:port]`) and native SPKI-pinned mTLS.
5. **Platform & Conformance Integrity**:
   - Existing SQL migrations (`p09 001..021`, `p05 001..132`, etc.) remain **frozen**. Any P09 schema adjustment uses additive migration `022_*` without changing table columns tracked in `products/p10-platform/database/field-purpose.json`.
   - Shared protocol conformance (`products/p10-platform/harness/run_conformance.py`), `p10-platform/database/test_composition.py`, and P02 `test/noInternalCodes.test.ts` remain green.
   - `products/p01-device-firmware/**`, `packages/protocol/**`, `packages/device-sim/**`, `docs/design-v3/SIMULATOR-AND-DEMO-ARCHITECTURE.md`, and `docs/design-v3/SIMULATOR-VERIFICATION-REPORT.md` (reserved by `SIMULATOR-AND-DEMO-ARCHITECTURE.md:383`) are untouched.

---

## 1. External Map Architecture (Answer to User Question #2)

### 1.1 Evaluation of Options for `<20h` Korea Demo

User Question #2: **"지도는 외부지도를 사용하는것이 어때?"**

| Criterion | **Option A (RECOMMENDED): `placesd` Server-Proxied & Disk-Cached External Tiles + Upgraded Pure-RN `TravelMap.tsx` + 1-Tap External Nav Deep-Links** | **Option B: `react-native-webview` + Leaflet** | **Option C: Native Map SDK (`react-native-maps` / Google / Naver / Kakao)** |
| :--- | :--- | :--- | :--- |
| **Native Dependency / `<20h` Build Risk** | **Zero new JS/native deps.** Works on existing Android/iOS JS bundles (Android `<queries>` & iOS `LSApplicationQueriesSchemes` are additive manifest/plist tweaks; HTTPS nav fallback works even on pre-built APKs). | **Medium-High.** `react-native-webview` is absent from `products/p02-user-app/package.json`. Requires Android/iOS autolinking rebuild, CocoaPods/Gradle cache updates, and scroll-gesture arbitration inside `ScrollView`. | **High (Unacceptable <20h).** Requires native pods/Gradle modules, legal-notices/lockfile updates, API keys in manifests, and keystore SHA-1 / Bundle ID registration. |
| **Korea Street-Map Quality** | **High.** CartoDB Voyager (`basemaps.cartocdn.com/rastertiles/voyager/{z}/{x}/{y}.png`) renders crisp streets, transit, buildings, and bilingual Hangul + English labels. OSM Standard acts as secondary upstream. | High when online, but Leaflet scripts/CSS/tiles depend on external CDNs unless bundled cleanly. | Google Maps street detail in Korea is degraded due to Korean map export laws; Naver/Kakao require Korean business verification + domain/app approval. |
| **Shaky Conference Wi-Fi / Offline Resilience** | **Bulletproof.** `placesd` caches validated 256×256 PNG tiles to disk (`P09_MAP_CACHE_DIR`), pre-warms Seoul/Busan/Jeju/Gyeongju zoom `11..15`, and synthesizes a deterministic stylized PNG fallback tile on upstream failure so no blank screen or `404` crash occurs. | Fragile unless a full local WebView tile proxy is also built. | Tile caching limited or subject to proprietary SDK TOS; fails on captive portal / firewall restrictions. |
| **CISO / P10 Privacy & Single-Origin Alignment** | **100% Compliant.** P02 connects **only** to NU-54 single origin (`/v1/map/{z}/{x}/{y}.png`). External CDNs never receive the user's IP address, cookies, user agent, or real-time GPS location. 1-tap external nav triggers only on explicit tap with public destination coords. | WebView exposes browser headers/cookies/viewport directly to third-party CDNs unless proxied. | Proprietary SDKs collect device telemetry, advertising/app IDs, and continuous viewport/location pings to external vendors. |

### 1.2 Decision

**Adopt Option A.** Keep zero native SDK churn while delivering real, legible external street maps (CartoDB Voyager bilingual KR/EN with OSM Standard fallback), interactive pinch/button zoom, taller map viewport, labeled category pins with Tax-Free badges, selected-place quick card, 1-tap launch into real Korean navigation apps (Naver Map, KakaoMap, Google Maps, Apple Maps), and 100% offline/bad-Wi-Fi survivability via `placesd` disk cache + stylized PNG fallback.

### 1.3 `placesd` Server-Proxied Tile Cache, Offline Fallback & `--dev` Mode

Inspecting `products/p09-travel-ai/cmd/placesd/main.go` and `products/p09-travel-ai/internal/places/map.go` revealed two critical gaps today:
1. `placesd` currently requires `P09_DATABASE_URL` and `-trust-key` (no `--dev` flag), whereas `deploy/demo/start-demo-stack.sh` does not launch `placesd` at all even though `deploy/demo/demo-gateway.mjs:238-253` routes `/v1/places`, `/v1/regions`, `/v1/region-options`, and `/v1/map*` to `127.0.0.1:8098`.
2. `places.RegisterMap` only serves pre-placed static files under `os.OpenRoot(*mapDir)` and returns HTTP `404` on any missing tile; `TravelMap.tsx:67,74` calls `fallback()` on any single tile `onError`, destroying the entire map view.

#### Target Design in `products/p09-travel-ai`

1. **Public Tile Proxy + Disk Cache (`internal/places/map.go`)**:
   - Add `MapProxyConfig`:
     - `CacheRoot *os.Root` (directory from `-map-dir` / `P09_MAP_CACHE_DIR`, default `.tmp-demo-map-cache` in `--dev` or temp cache if unset; read-only static mode preserved if `ProxyUpstream == ""`).
     - `Attribution string` (default `"© OpenStreetMap contributors · © CARTO"` when proxy enabled; validated `1..200` chars).
     - `MinZoom int` (default `6` for proxy mode covering Korea; `0..19` supported), `MaxZoom int` (default `18`).
     - `PrimaryUpstream string` (default `https://basemaps.cartocdn.com/rastertiles/voyager/{z}/{x}/{y}.png`).
     - `FallbackUpstream string` (default `https://tile.openstreetmap.org/{z}/{x}/{y}.png`).
     - `HTTPClient *http.Client` (default `Timeout: 3500 * time.Millisecond`, `CheckRedirect: ErrUseLastResponse`).
     - `EnableOfflineFallback bool` (true when proxy enabled).
   - **SSRF & Header Compliance**:
     - Upstream template URLs are validated at startup: must be `https://` (or `http://127.0.0.1` / `http://localhost` / `http://[::1]` **only** when running unit tests / explicit local fixture), must contain `{z}`, `{x}`, `{y}` placeholders, and must resolve cleanly per request.
     - Outbound request sets `User-Agent: NU54-Travel-Placesd/1.0 (+https://nu54.local; demo)` and `Accept: image/png` (OSM Tile Usage Policy compliance). Zero cookies, zero `X-Forwarded-For`, zero auth tokens.
   - **Single-Flight Concurrency & Atomic Disk Cache**:
     - Implement lightweight stdlib `sync.Mutex` + `map[string]*tileFlight` single-flight map in `internal/places/map.go` (no new `go.mod` dependency needed) so 16 simultaneous tiles from mobile scroll never stampede upstream CDNs.
     - Cache hit path: open `{z}/{x}/{y}.png` via `CacheRoot.Open`, validate size `8..1<<20` bytes and `png.DecodeConfig` `Width == 256 && Height == 256`, serve with `Cache-Control: public, max-age=86400`, `X-NU54-Tile-Source: cache`.
     - Cache miss path: fetch `PrimaryUpstream`, then `FallbackUpstream` on non-200 or invalid PNG (`png.DecodeConfig` must return `256x256`). On valid upstream PNG, persist atomically via temp file + `os.Rename` inside cache dir and serve (`X-NU54-Tile-Source: upstream`).
   - **Deterministic Stylized Offline PNG Fallback (`renderOfflineTilePNG(z, x, y int) []byte`)**:
     - If both upstreams fail or `ProxyUpstream == ""` in `--dev`, synthesize an in-memory 256×256 PNG (soft cream land `#F4F1EA` vs ocean/river tint `#DCEBF5`, crisp `1px` street-grid lines `#E2DDD3`, border tick `#CBD5E1`) and return HTTP `200 OK` with `Cache-Control: public, max-age=30` and `X-NU54-Tile-Source: offline-fallback` (do **not** overwrite disk cache with placeholder tiles so a future online retry upgrades seamlessly!).
   - **`placesd` HTTP Timeout (`cmd/placesd/main.go`)**:
     - Raise `server.WriteTimeout` from `5 * time.Second` to `10 * time.Second` (paired with `3.5s` per-upstream timeout -> `<= 7.5s` worst-case primary + secondary + fallback, well inside `demo-gateway.mjs` `PROXY_TIMEOUT_MS = 20000`).

2. **`placesd --dev` Support (`cmd/placesd/main.go` & `internal/places/dev_catalog.go`)**:
   - Add `--dev` flag matching `recordsd --dev` and `opsd --dev`:
     - Fail closed if any `P09_DATABASE_URL`, `P09_APPROVED_CATALOG_DATABASE_URL`, `P09_PUBLIC_REVIEW_DATABASE_URL`, `DATABASE_URL`, `PGHOST`, or `PGDSN` is non-empty, or if `--listen` is non-loopback (`127.0.0.1` / `::1` / `localhost` required).
     - Serves `SeedDevCatalog(time.Now())` (shared Go package helper imported by **both** `placesd --dev` and `recordsd --dev` so place IDs, coordinates, capabilities, and `devOpsBranchID` are guaranteed identical!).
     - Adds `--map-cache-dir` (or `$P09_MAP_CACHE_DIR`), `--map-upstream` (or `$P09_MAP_PROXY_UPSTREAM`), `--map-fallback-upstream`.
     - Registers `catalog.Register(mux)` (`/v1/places`, `/v1/regions`, `/v1/region-options` — plus `"seoul"` virtual/aggregated region match described in Section 3.3), `places.RegisterMapProxy(...)`, and `GET /healthz`.

### 1.4 Upgraded Interactive `TravelMap.tsx` & 1-Tap External Navigation

Inspecting `products/p02-user-app/src/travel/TravelMap.tsx`:
- Currently `height: 230`, calls `fallback()` on **any** tile `<Image onError>`, pan-only `PanResponder`, fixed zoom buttons `+`/`-`/`내 숙소` (`검색 위치`), dot pins (`26×26` unlabeled `●`).

Upgrades in `products/p02-user-app/src/travel/TravelMap.tsx` and new helper `products/p02-user-app/src/travel/externalMapLinks.ts`:
1. **Per-Tile Error Resilience**: Replace global `failed` abort state with `failedTiles: ReadonlySet<string>` (`"${z}/${x}/${y}"`). A single tile error renders a subtle neutral grid placeholder tile inside that 256×256 slot without invoking `fallback()` or hiding the map. Only `/v1/map` metadata failure triggers `fallback()`.
2. **Pinch-to-Zoom & Interactive Viewport**:
   - Two-finger `PanResponder` pinch distance tracking updates live visual scale and commits quantized zoom step `[info.minZoom, info.maxZoom]` on release, alongside crisp `+`, `-`, `숙소/기준점`, and `넓게 보기` (`360px <-> 480px` height toggle) buttons.
   - Clamps viewport pan cleanly and remembers user pan offset across re-renders until explicit recenter or region change.
3. **Labeled Category Pins & Tax-Free Badges**:
   - Each place with `geographicPoint(item)` renders a compact high-contrast pin pill: category icon (`맛집` fork/bowl badge or `명소` landmark badge) + truncated place label (`<= 12` chars) + gold/emerald `면세` tag if `taxFreeBranches?.has(item.branchRef)` or `item.capabilities` includes `tax_free`/`instant_tax_free`.
   - Highlight selected pin (`selectedPlaceId`) with elevated border + scale.
4. **Selected Place Bottom Quick Card & 1-Tap External Navigation**:
   - Tapping a pin selects the place in `TravelMap`'s quick-action sheet (`onFocusPlace`) without immediately losing map context; tapping `"상세·예약 보기"` calls `select(place)` (`TravelHome` detail view).
   - Quick-action sheet displays place name, category, distance from stay anchor (if available), Tax-Free eligibility badge, `"매장 열기"` button (when `place.branchRef && onOpenStore`), and 1-tap external map row:
     - **네이버지도** (`nmap://place?lat=<lat>&lng=<lng>&name=<enc>&appname=com.nu54renter`, HTTPS fallback `https://map.naver.com/v5/search/<enc>`)
     - **카카오맵** (`kakaomap://look?p=<lat>,<lng>`, HTTPS fallback `https://map.kakao.com/link/map/<enc>,<lat>,<lng>`)
     - **Google Maps / Apple Maps** (Android: `https://maps.google.com/?daddr=<lat>,<lng>`, iOS: `https://maps.apple.com/?daddr=<lat>,<lng>&q=<enc>`)
   - Native launcher utility `openExternalNavigation(provider, destination, Linking)` tries native URL scheme via `Linking.openURL(nativeUrl)` inside `try/catch` and falls back to `Linking.openURL(webFallbackUrl)` — never blocking on `canOpenURL` when testing on clean emulators, while **also** adding Android `<queries>` (`nmap`, `kakaomap`, `geo`, `com.nhn.android.nmap`, `net.daum.android.map`) in `products/p02-user-app/android/app/src/main/AndroidManifest.xml` and `LSApplicationQueriesSchemes` (`nmap`, `kakaomap`, `comgooglemaps`) in `products/p02-user-app/ios/NU54Renter/Info.plist`.
5. **Visible Map Attribution Footer**: Always render `info.attribution` cleanly (`© OpenStreetMap contributors · © CARTO`) as a small non-interactive caption below the map viewport.

---

## 2. OpenAI GPT API Integration in `products/p09-travel-ai`

> **Codebase Clarification**: Recap generation lives in `products/p09-travel-ai/internal/records/memories.go` (`GenerateTripRecap`, `generateRecapHandler`). There are no separate `recap.go` or `server.go` files; concierge lives in `internal/records/concierge.go`, hybrid recommendation in `internal/records/recommendation.go`, and wiring in `cmd/recordsd/main.go` + `cmd/recordsd/devmode.go`.

### 2.1 `OpenAIClient` Specification (`products/p09-travel-ai/internal/records/openai.go`)

```go
type OpenAIConfig struct {
    APIKey    string        // os.Getenv("OPENAI_API_KEY"); never logged or exposed
    Model     string        // os.Getenv("OPENAI_MODEL"); default "gpt-4o-mini"
    BaseURL   string        // os.Getenv("OPENAI_BASE_URL"); default "https://api.openai.com/v1"
    Timeout   time.Duration // os.Getenv("OPENAI_TIMEOUT_MS"); default 10000ms (clamped 500..12000ms)
    Client    *http.Client  // optional test injection (e.g. httptest/handlerRoundTripper)
}
```

- **Environment & Startup Rules**:
  - Add `OpenAIClientFromEnv() (*OpenAIClient, error)` in `internal/records/openai.go`:
    - If `strings.TrimSpace(os.Getenv("OPENAI_API_KEY")) == ""`, return `(nil, nil)` — GPT disabled, deterministic / local ranker fallback operates cleanly.
    - Validate `OPENAI_MODEL` matches `^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,80}$` (default `gpt-4o-mini`).
    - Validate `OPENAI_BASE_URL` (default `https://api.openai.com/v1`): **must** use `https://`, OR `http://` **only** when hostname is loopback (`127.0.0.1`, `localhost`, `::1`) for `httptest.NewServer` verification. Reject userinfo, query strings, fragments, and non-loopback HTTP (SSRF & credential leak prevention).
    - Clamp `OPENAI_TIMEOUT_MS` (default `10000`) to `[500, 12000]`. Notice `recordsd/main.go:336` and `recordsd/devmode.go:262` both have `WriteTimeout: 15 * time.Second`, and `demo-gateway.mjs:41` has `PROXY_TIMEOUT_MS = 20000`, giving >= 3s headroom after a worst-case OpenAI timeout + deterministic fallback!
    - **Both** `cmd/recordsd/main.go` and `cmd/recordsd/devmode.go` call `OpenAIClientFromEnv()`; if non-nil, call `svc.EnableOpenAI(openAIClient)`. Log **only** safe boolean/model metadata (`openai_enabled=true model=gpt-4o-mini`), **never** the key or any prefix of the key!
  - **Transport Security**:
    - `CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }` (never follow redirects with `Authorization: Bearer ...` header!).
    - Read bounded response body (`io.LimitReader(res.Body, 128*1024)`).
    - Request JSON always uses `"response_format": {"type": "json_object"}` and `"temperature": 0.3` (bounded `max_tokens`: `500` for recommendations/recap, `700` for concierge).

### 2.2 CISO Privacy & `ScrubPII` Boundary

All text and metadata entering any OpenAI prompt pass through an explicit non-PII serializer + `ScrubPII()` **before** `http.NewRequestWithContext`:

| Field / Source | Sent to OpenAI? | Transform / Scrubbing Rule |
| :--- | :--- | :--- |
| `OPENAI_API_KEY` | Auth header only | **Never** in prompt, logs, DB, errors, or HTTP responses |
| `actor.Subject` / `SubjectRef` / `BranchID` / `SaleID` | **NO** | Never transmitted (not even aliased) |
| `Passport`, `Phone`, `Email`, `Card`, `HexSecret`, `EVM/BTC`, `Mnemonic` | **NO** | Stripped by `ScrubPII()` before prompt assembly |
| `TravelerProfile.StayName`, exact `StayLat`, exact `StayLng` | **NO** | Only coarse `stayRegion` (`"jongno"`, `"seoul"`, etc.) & pre-computed `distanceBand` (`"walkable"`, `"short_transit"`, `"cross_city"`) |
| `TravelerProfile.MobilityNotes` | Scrubbed string | `ScrubPII(mobilityNotes)`, max 200 runes |
| `TravelerProfile.{TravelStyle, TripPurpose, Companions, BudgetTier, PreferredLang, DailyBudgetKRW}` | **YES** (coarse prefs) | Enum-validated strings + integer daily budget tier |
| Candidate `places.Place` list | **YES** (public catalog only) | `{id, name, region, category, costKrw, capabilities, taxFreeEligible, distanceBand}` (max 12 candidates) |
| User concierge message (`req.Body`) | Scrubbed string | `safeUserBody := ScrubPII(req.Body)` (already ran at `concierge.go:1512`), max 1500 runes to GPT |
| `OrderStatusSnapshot` (via `EnableOrderStatusLookup`) | Scrubbed coarse summary | `{orderState, escrowState, pickupState, instantTaxFreeEligible, fulfillmentMode}`; omit raw `SaleID`/`OrderRef` |
| `TravelMemory.{Lat, Lng, BranchID, SaleID, LinkedPaymentRef, PhotoDigest}` | **NO** | Never transmitted |
| `TravelMemory.{Title, Region, Mood, ExpenseKRW, TaxSavedKRW}` (recap) | Scrubbed summary | `ScrubPII(title)`, `region`, `mood`, aggregate trip counts/KRW totals (up to 10 memories) |

### 2.3 Precedence & Endpoint Contracts (100% Backward Compatible)

Provider precedence in `Service` (`internal/records/service.go` or structs in `records`):
`OpenAIClient` (when non-nil) → existing `Ranker` (Ollama local ranker, keeping existing unit tests 100% intact) → deterministic / playbook fallback.

#### Endpoint 1: `POST /v1/private/recommendations/hybrid` (`internal/records/recommendation.go`)
- Refactor `HybridRecommend(ctx, catalog, req, profile, ranker, now)` (or add `HybridRecommendWithAI(ctx, catalog, req, profile, ranker, openAI, now)` preserving the existing `HybridRecommend` signature so no existing callers/tests break!).
- Note existing `recommendHandler` (`recommendation.go:924`) switches to `HybridRecommendWithAI(ctx, catalog, req, profile, s.ranker, s.openAI, now)`.
- **OpenAI Prompt & Strict Decode**:
  - Input: up to top `12` pre-scored deterministic candidates (`ScoredCandidate`) + scrubbed `TravelerProfile`.
  - Expected GPT JSON schema:
    ```json
    {
      "recommendations": [
        { "placeId": "nu54-flagship-cafe", "reasons": ["Short reason 1", "Short reason 2"] }
      ]
    }
    ```
  - Strict validation:
    - Reject malformed JSON or empty `recommendations`.
    - Accept **only** `placeId` values present in the candidate subset; deduplicate by `placeId` (first wins). Any unknown/hallucinated `placeId` is ignored, or if zero valid `placeId`s remain, fail over cleanly to `s.ranker`/deterministic fallback.
    - Cap `reasons` per place at `<= 4` strings, each scrubbed/trimmed and `<= 120` runes; prepend/merge with deterministic safety reasons when needed.
    - Apply existing 70/30 blend math: `detPart = DeterministicRaw * 0.70`, `llmRankBoost = 30.0 * (total - idx) / total` so published budget/hours/capability invariants cannot be bypassed by LLM output!
  - Response metadata:
    - OpenAI succeeded: `rankingMode: "hybrid_70_30"`, `provider: "openai"`.
    - Ollama `s.ranker` succeeded (when OpenAI nil/failed): `rankingMode: "hybrid_70_30"`, `provider: "local/" + ranker.model`.
    - Deterministic fallback: `rankingMode: "deterministic_fallback"`, `provider: "deterministic_fallback"`. (Note: existing `recommendation_test.go` tests `OpenLocalRanker.rank()` directly and never asserts `"deterministic"` verbatim.)

#### Endpoint 2: `POST /v1/private/concierge/messages` (`internal/records/concierge.go`)
- **Emergency Safety Gate FIRST (`concierge.go:682` / `1546`)**:
  - Always run `playbook := EvaluatePlaybook(safeUserBody, sess.Category, lang, orderSnap)` **before** contacting OpenAI.
  - If `sess.Category == "emergency"` OR `playbook.Category == "emergency"` (or `playbook.PlaybookID` is an emergency hotline playbook): **short-circuit immediately**, return deterministic `playbook.Reply` containing verbatim Korea emergency hotlines `112`, `119`, `1330`, set `provider = "playbook_fallback"`, `role = "system_playbook"`, `recommendEscalate = true`. OpenAI latency never delays an emergency!
- **Non-Emergency OpenAI Synthesis**:
  - Build scrubbed prompt context: `lang`, `sess.Category`, `safeUserBody`, scrubbed `orderSnap`, and up to `5` matching public catalog places (`id`, `name`, `region`, `category`, `planningCost`, `taxFreeEligible`) via `s.catalog(ctx)` if available.
  - Expected GPT JSON schema:
    ```json
    {
      "reply": "Localized helpful response in ko/en/ja/zh",
      "actions": [
        { "kind": "open_screen", "label": "View Map", "target": "TravelMap" }
      ],
      "shouldEscalate": false
    }
    ```
  - Strict validation:
    - `reply` must be non-empty (`1..4000` runes) and non-echo; else fall back.
    - Validate every `actions[i]`:
      - `kind` allowlist: `"open_screen"`, `"open_place"`, `"check_order"`, `"open_recap"`, `"open_map"`, `"call"`, `"escalate"`, `"guide"` (mapped cleanly to P02 `StructuredAction` schema).
      - `target` allowlist: `"TravelMap"`, `"CustomerOrders"`, `"OrderPayment"`, `"TripEndReturn"`, `"TravelProfile"`, `"TravelMemories"`, or `"place:<catalogPlaceId>"` / `<catalogPlaceId>` validated against catalog, or `"escalate"` / `""`. Any arbitrary URL (`http://...`, `javascript:...`) from GPT output is stripped!
      - Cap `len(actions) <= 4`, `label <= 60` runes; synthesize stable action `id` (`"gpt_act_1"`, ...).
  - **CRITICAL Role & Fallback Metadata Fix (`concierge.go:1548-1558`)**:
    - PostgreSQL `020_travel_concierge_and_memories.sql:117` enforces `CHECK (role IN ('user','assistant','system_playbook','operator'))`.
    - When OpenAI succeeds: `provider = "openai"`, `role = "assistant"`.
    - When `s.ranker` succeeds (OpenAI nil/failed): `provider = "local/" + s.ranker.model`, `role = "assistant"`.
    - When deterministic playbook fallback runs: `provider = "playbook_fallback"`, `role = "system_playbook"`. (Update `concierge_test.go` only if any assertion checks exact `"deterministic_playbook"` string — verify in tests during Track A; let's preserve `TestConciergeSessionMessagesOllamaFallbackAndHMACEscalation` and check `provider` assertions!).

#### Endpoint 3: `POST /v1/private/recap/generate` (`internal/records/memories.go`)
- All quantitative metrics (`totalPlaces`, `uniqueRegions`, `totalDistanceKm`, `totalSpentKrw`, `totalTaxSavedKrw`, `moodSummary`, `topMood`, `routePolyline`, `highlights`) remain **100% deterministic** from `GenerateTripRecap(...)`.
- When `s.openAI != nil` and `len(memories) > 0`:
  - Send scrubbed stats (`lang`, `len(memories)`, `uniqueRegions`, `totalDistanceKm`, `totalSpentKrw`, `totalTaxSavedKrw`, `topMood`, anonymized highlight `{title: ScrubPII(h.Title), mood: h.Mood, region: h.Region}`) to OpenAI expecting `{"narrativeSummary": "...", "farewellMessage": "..."}`.
  - Validate both strings non-empty (`<= 800` runes, `<= 300` runes for farewell); if valid, replace `recap.NarrativeSummary` and `recap.FarewellMessage`, re-render `recap.ShareableMarkdown = renderRecapMarkdown(...)`, and set `recap.Provider = "openai"`.
  - If `OpenAIClient == nil` or fails/returns invalid JSON: keep deterministic `buildRecapMessages(...)` output untouched and set `recap.Provider = "deterministic_fallback"` (preserving `memories_test.go:182-193` deterministic string assertions!).
  - Add `Provider string \`json:"provider,omitempty"\`` on `TripRecap` (DB `travel_private.trip_recap` stores narrative + markdown; no SQL schema migration needed for `provider` telemetry because `generateRecapHandler` returns `saved` with `Provider` set cleanly in Go memory!).

---

## 3. P02 ↔ P09 & Store Info Fixes

| # | Blocker / Gap | Verified Root Cause in Codebase | Exact Fix Specification |
| :--- | :--- | :--- | :--- |
| **1 & 2** | **Dev / Demo Origin & `devTravelUrl` Never Initialized** | `products/p02-user-app/babel.config.js` only runs `inlineTravelOrigin` (`NU54_P09_PUBLIC_ORIGIN`), which rejects `http://` & paths (`build-tools/public-travel-origin.js:11`). `src/App.tsx` never calls `configureTravelDevBaseUrl` or `configureTravelV3DevBaseUrl`. | Add `export const devTravelOrigin: string = '';` in `src/travel/publicDeployment.ts` and new Babel plugin `build-tools/dev-travel-origin.js` injecting `NU54_P09_DEV_ORIGIN` (allows `https://...` or loopback/emulator `http://10.0.2.2[:port]`, `http://127.0.0.1[:port]`, `http://localhost[:port]`; still rejects non-loopback `http://`!). Declare `inputs.property("nu54DevTravelOrigin", ...)` in `android/app/build.gradle`. On startup in `App.tsx`, if `devTravelOrigin` is non-empty, call `configureTravelDevBaseUrl(devTravelOrigin)` + `configureTravelV3DevBaseUrl(devTravelOrigin)`. In `TravelHome.tsx:workspace()`, resolve `devTravelOrigin || publicOrigin(approvedTravelOrigin)`. Release builds without `NU54_P09_DEV_ORIGIN` stay 100% fail-closed mTLS + HTTPS. |
| **3** | **Region `"seoul"` / `"busan"` / `"jeju"` / `"gyeongju"` Returns 409** | `recordsd/devmode.go:358-485` seeds only `jongno`, `junggu`, `yongsan`, `mapo`, `seongdong`; P02 `TravelProfileScreen.tsx` defaults `stayRegion: 'seoul'` and offers `seoul`/`busan`/`jeju`/`gyeongju`. | Add `RegionMatches(filter, candidate string) bool` so `"seoul"` matches `{"seoul","jongno","junggu","yongsan","mapo","seongdong"}` across `places/catalog.go`, `places/nearby.go`, `records/recommendation.go`, and `devmode.go`. Share `places.SeedDevCatalog(now)` across `placesd --dev` & `recordsd --dev` with Seoul + `busan` + `jeju` + `gyeongju` places, linking `nu54-flagship-cafe` to `devOpsBranchID` (`00000000-0000-4000-8000-000000000001`), and include `"seoul"`, `"busan"`, `"jeju"`, `"gyeongju"` in `/v1/regions` and `/v1/region-options`. |
| **4** | **`handleConciergeNavigate` Misses Canonical Backend Targets** | `TravelHome.tsx:266-322` matches `'recap'`, `'travel_map'`, `'orders'`, `'tax_free'`, etc., missing backend targets `'TripEndReturn'`, `'OrderPayment'`, `'CustomerOrders'`, and `'TravelMap'` (which lowercases to `'travelmap'`, not `'travel_map'`). | Expand `handleConciergeNavigate` case-insensitive switch: `'tripendreturn'`/`'recap'`/`'recap:*'`/`'memories'`/`'open_recap'`/`'trip_recap'`/`'travelmemories'` -> `memories`; `'travelmap'`/`'map'`/`'travel_map'`/`'open_map'` -> close overlay & open Map; `'orderpayment'`/`'customerorders'`/`'check_order'`/`'orders'`/`'order:*'`/`'booking'`/`'tax_free'`/`'checkout'` -> open active pickup/store checkout or booking sheet (`openStore` fallback if `openStore` supplied and store branch known); `'travelprofile'`/`'profile'`/`'recommendations'`/`'travel_profile'` -> `profile`. |
| **5** | **Inline Consent Flow (`POST /v1/private/consents`) Broken** | `consent.go:238` & `devmode.go:941` return `{"receipt": ref}` (not `Consent`). P02 (`TravelHome.tsx:240,259`, `TravelProfileScreen`, `TravelConciergeScreen`, `TravelMemoriesScreen`, `travelV3Client.ts`) expects `Consent` inline, sends recipient `'travel-records'` instead of `'p09'`, and sends `14d` (`30d` in some paths) expiry which can violate `004_private_consent.sql:86` `policy.max_lifetime_seconds` / clock skew. | Unify a shared helper (`ensureTravelConsent`) used by `TravelHome`, `TravelV3Client.grantConsent`, `TravelProfileScreen`, `TravelConciergeScreen`, `TravelMemoriesScreen`: (a) default `recipient` to `'p09'` (matching backend DB/dev policies); (b) set safe expiry `min(7d, policy.maxLifetimeSeconds - 60s)` (minimum `60s`); (c) accept `{receipt}` from `POST /v1/private/consents`, immediately refetch `GET /v1/private/consents` to hydrate the authoritative server `Consent` (`revision`, `expiresAt`, `receipt`), while retaining backward compat if a test mock directly returns `{consent}` or `Consent`. |
| **6** | **`TravelHome` → `StoreFinder` `branchRef` Public Jump** | `App.tsx:706,708` does not pass `openStores` into `<TravelHome>`. `App.tsx:491` `configuredDirectory()` returns `undefined` unless production mTLS/SPKI `approvedCustomerEntrance` is compiled in. Furthermore, `opsd/devmode.go:1666-1704` returns `"branch"` instead of `"branchRef"` and lacks `"status"` required by `storeDirectory.ts:86`. | (a) In `App.tsx`, pass `openStore={branch => openStores(branch)}` to both `<TravelHome>` instances (`marketTravel` & `travel`). (b) Add `configuredDirectory(approvedCustomerEntrance, devTravelOrigin)` in `storeDirectory.ts` + `customerEntrance.ts` (`devEntrance(devTravelOrigin)`) for non-release dev builds when `NU54_P09_DEV_ORIGIN` is configured (release builds without `devTravelOrigin` keep strict SPKI-pinned native mTLS!). Also support `NU54_CUSTOMER_ORDER_BUILD` dev injection if configured so ordering through `StoreFinder` → `CustomerOrders` works seamlessly. (c) In `deploy/demo/demo-gateway.mjs` (Track C), normalize `/v2/customer/stores` and `/v2/customer/stores/{branch}` responses coming from `opsd --dev` (injecting `branchRef` and KST `status: {mode, orderable, weekday, time}` when absent, passing real prod `opsd` responses unmodified). (d) In `TravelHome.tsx`, add `"매장 정보·메뉴 보기"` (`onPress={() => openStore?.(place.branchRef!)}`) whenever `place.branchRef && openStore` is present. |
| **7** | **Single-SKU `<MenuPhoto>` Missing in `CustomerOrders.tsx`** | `CustomerOrders.tsx:3609-3658` renders single-SKU items without `<MenuPhoto>`, whereas `MenuChoices.tsx:67` renders it for multi-choice rows. Note `test/menuChoices.test.tsx:244` asserts `expect(photo(tree)).toEqual([])` on list before tapping a choice row (`latte` has choices, `cookie` has no `photo` in test fixture). | In `CustomerOrders.tsx:3609`, render `<MenuPhoto photo={row.photo} label={names.name} />` inside single-SKU `<View style={s.line}>` **only when `!row.choices && row.photo`**. Verify `test/menuChoices.test.tsx` continues passing 100%, and add new test verifying single-SKU with `photo` renders `<MenuPhoto>`. |
| **8** | **Tax-Free Capability Alignment (`catalog.go` + DB + P10)** | `internal/places/catalog.go:114` & `migrations/001_public_places.sql:28` allow only `booking` & `pickup`, while `TravelHome.tsx:185` checks `tax_free` / `instant_tax_free` / `tax-free`. `p10-platform/database/test_composition.py:171-186` checks `field-purpose.json` column equality (`table_schema.table_name.column_name`). | In `internal/places/catalog.go` and `internal/places/nearby.go`, allow `"booking"`, `"pickup"`, `"tax_free"`, `"instant_tax_free"` (rejecting any other arbitrary strings). Add additive `products/p09-travel-ai/migrations/022_place_tax_free_capabilities.sql` dropping `place_capabilities_check` and re-adding `CHECK (capabilities <@ ARRAY['booking','pickup','tax_free','instant_tax_free']::text[])`. Zero columns added/removed → `field-purpose.json` stays 100% synchronized. Update `IsTaxFreeEligible` in `nearby.go` to check `slices.Contains(p.Capabilities, "tax_free") || slices.Contains(p.Capabilities, "instant_tax_free")`. |
| **9** | **KST Formatting, `reasons`, `provider` Badges, `nearbyPlaces()`, Memories Picker** | `TravelProfileScreen.tsx:277` & `TravelMemoriesScreen.tsx` slice UTC `.slice(11,16)` and `TravelHome.tsx:1012,1021` use un-zoned `toLocaleString()`. `RankedPlace.reasons` & `provider` (`GPT AI` / `Rule Engine`) are hidden. `nearbyPlaces()` is unused in `TravelHome`. `TravelMemoriesScreen` has no place/coord selector when opened directly. | (a) Create `src/travel/kstFormat.ts` (`formatKSTTime`, `formatKSTDateTime`) computing UTC+9 (`Asia/Seoul`) deterministically (safe on Hermes Android regardless of device TZ/ICU) and apply across all 4 travel screens. (b) Render localized `item.reasons` chips + `provider === 'openai' ? 'GPT AI' : 'Rule Engine'` badge in `TravelProfileScreen` and `TravelConciergeScreen` (pass `noInternalCodes.test.ts`!). (c) Wire `v3Client.nearbyPlaces()` in `TravelHome` when stay anchor or focused place exists (display nearby walking/transit ETA badges). (d) Add catalog place selector + Korea city coord presets (`서울 명동/종로`, `부산 해운대`, `제주 애월`, `경주 황리단길`) in `TravelMemoriesScreen` when `initialPlace` is unset. |

---

## 4. Demo Stack (`deploy/demo/**`) & P05 Web Cleanup

### 4.1 `deploy/demo/start-demo-stack.sh`
- Build & launch **5** coordinated local loopback services (plus optional `--cloudflared` / `--quick-tunnel`):
  1. `p01-device-simulator` (`:8092`, unless `--no-sim`)
  2. `opsd --dev` (`:8090`)
  3. `recordsd --dev` (`:8091`) — pass through `OPENAI_API_KEY`, `OPENAI_MODEL`, `OPENAI_BASE_URL`, `OPENAI_TIMEOUT_MS` **exclusively** into `recordsd` env (strip all `P09_*_DATABASE_URL`, `DATABASE_URL`, `PGHOST`, `PGDSN`). Never print `OPENAI_API_KEY` to stdout/logs (log only `OPENAI_MODEL` and `enabled/fallback` boolean).
  4. `placesd --dev` (`:8098`, `P09_PLACES_ADDR`) — strip all `P09_*_DATABASE_URL` / `PG*` envs; launch with `--dev --listen "${P09_PLACES_ADDR}" --map-cache-dir "${P09_MAP_CACHE_DIR}" --map-upstream "${P09_MAP_PROXY_UPSTREAM}"`; wait `/healthz` (`http://${P09_PLACES_ADDR}/healthz`).
  5. `p07-indexer charge-exchange` (`:8081`, when `P07_CHAINVIEW_DATABASE_URL` set).
  6. `demo-gateway.mjs` (`:8080`, unified single-origin entrypoint when `--with-gateway` or default unified demo mode — keeping `--cloudflared` / `--quick-tunnel` pointing to `:8080` gateway so `/v1/places`, `/v1/map/*`, `/v1/private/*`, `/v2/*`, `/ops-api/*`, `/sim/*` ALL work over one public HTTPS origin!). Add optional `--prewarm-maps` flag running `node deploy/demo/prewarm-map-tiles.mjs`.

### 4.2 `deploy/demo/demo-gateway.mjs`, `demo.env.example` & `Caddyfile.example`
- **`demo-gateway.mjs`**:
  - Existing routes already map `/v1/places`, `/v1/regions`, `/v1/region-options`, `/v1/map*` -> `targets.places` (`127.0.0.1:8098`), `/v1/private/*` -> `targets.travel` (`127.0.0.1:8091`), `/v2/*` -> `targets.ops` (`127.0.0.1:8090`).
  - Add targeted dev-store response normalizer for `GET /v2/customer/stores` and `GET /v2/customer/stores/{branch}`: if an upstream JSON payload from `opsd --dev` contains `"branch"` without `"branchRef"` or omits `"status"`, normalize each store entry cleanly in gateway with `branchRef: entry.branch`, `status: deriveKstStoreStatus(entry.mode)`, and safe default `address`/`hours` if omitted, keeping real production `opsd` payloads untouched (`"branchRef" in entry && "status" in entry`).
  - Forward `Range` / conditional headers (`If-None-Match`, `If-Modified-Since`) cleanly for PNG map tiles and enforce `PROXY_TIMEOUT_MS = 20000`.
- **`demo.env.example` & `Caddyfile.example`**:
  - Add `P09_PLACES_ADDR="127.0.0.1:8098"`, `P09_MAP_CACHE_DIR=".tmp-demo-map-cache"`, `P09_MAP_PROXY_UPSTREAM="https://basemaps.cartocdn.com/rastertiles/voyager/{z}/{x}/{y}.png"`, `OPENAI_MODEL="gpt-4o-mini"`, `OPENAI_TIMEOUT_MS="10000"`, and commented `# OPENAI_API_KEY=""` with explicit reminder never to commit keys.
  - Ensure `Caddyfile.example` routes `:8080` unified gateway (so `/v1/map/*`, `/v1/places`, `/v1/private/*`, `/v2/*` work identically via Caddy TLS termination).
- **`deploy/demo/verify-travel-gpt.mjs` & `deploy/demo/prewarm-map-tiles.mjs`**:
  - `verify-travel-gpt.mjs`: Zero-dependency Node CLI smoke script verifying:
    1. `placesd` & `recordsd` health (`GET /healthz`) + `GET /v1/regions` (verifies `seoul`, `busan`, `jeju`, `gyeongju`).
    2. `GET /v1/places?region=seoul` returns non-empty catalog including `nu54-flagship-cafe` (`tax_free` capability).
    3. `GET /v1/map` returns `minZoom`/`maxZoom`/`attribution`; `GET /v1/map/14/13972/6343.png` (central Seoul Jongno tile) returns `200`, `image/png`, and valid PNG magic bytes `89 50 4E 47`.
    4. Full consent check + `POST /v1/private/recommendations/hybrid` (asserts non-empty `ranked` with `reasons`; if `--require-openai`, asserts `provider === "openai"`).
    5. `POST /v1/private/concierge/messages` non-emergency with synthetic PII bait (`"Check order passport M12345678 phone 010-9876-5432 near Myeongdong"`) + emergency `"help 112"` (asserts `112`, `119`, `1330` preserved + `provider === "playbook_fallback"`).
    6. `POST /v1/private/recap/generate` returns valid `recap` with `narrativeSummary` & KRW stats (`--require-openai` checks `provider === "openai"`).
    7. Never logs raw `OPENAI_API_KEY`.
  - `prewarm-map-tiles.mjs`: Pre-fetches center tiles (`zoom 11..15`, small bounding radius around Seoul, Busan, Jeju, Gyeongju) via `placesd` before demo time so cache hit rate at 09:00 KST is 100%.

### 4.3 `p05-operations-backoffice/web/package.json` & Documentation Alignment
- Update `products/p05-operations-backoffice/web/package.json` line 11 (`scripts.test`) to include `&& node --experimental-strip-types test/consoleHardening.mjs` so `pnpm --filter @nu54/p05-backoffice-web test` executes all **11/11** scripts.
- Update `docs/deployment/DEMO-DEPLOYMENT-RUNBOOK.md` with Travel Map cache warm-up, `OPENAI_API_KEY` shell export instructions, `verify-travel-gpt.mjs` smoke check, `adb reverse tcp:8080 tcp:8080` + `NU54_P09_DEV_ORIGIN` Android emulator command, and explicit cross-reference note matching `SIMULATOR-AND-DEMO-ARCHITECTURE.md:383` (`SIMULATOR-VERIFICATION-REPORT.md` remains dedicated solely to simulator verification).

---

## 5. Parallel File Ownership Matrix & Verification Plan

### 5.1 Disjoint File Ownership (ZERO Overlap Across 3 Implementers)

| Track | Subagent Role | Exclusive Owned Paths (Create / Modify) | Forbidden Paths |
| :--- | :--- | :--- | :--- |
| **Track A** | `p09_travel_implementer` | `products/p09-travel-ai/internal/places/{catalog.go,catalog_test.go,nearby.go,nearby_test.go,map.go,map_test.go,dev_catalog.go}`, `products/p09-travel-ai/internal/records/{openai.go,openai_test.go,recommendation.go,recommendation_test.go,concierge.go,concierge_test.go,memories.go,memories_test.go,service.go}`, `products/p09-travel-ai/cmd/placesd/main.go`, `products/p09-travel-ai/cmd/recordsd/{main.go,devmode.go,devmode_test.go}`, `products/p09-travel-ai/migrations/022_place_tax_free_capabilities.sql` | `migrations/001..021`, `products/p02-user-app/**`, `deploy/demo/**`, `products/p05-operations-backoffice/**`, `products/p10-platform/**`, `packages/**`, `products/p01-device-firmware/**` |
| **Track B** | `p02_mobile_implementer` | `products/p02-user-app/babel.config.js`, `products/p02-user-app/build-tools/dev-travel-origin.js`, `products/p02-user-app/android/app/build.gradle`, `products/p02-user-app/android/app/src/main/AndroidManifest.xml`, `products/p02-user-app/ios/NU54Renter/Info.plist`, `products/p02-user-app/src/App.tsx`, `products/p02-user-app/src/travel/{publicDeployment.ts,privateClient.ts,travelV3Client.ts,TravelMap.tsx,externalMapLinks.ts,kstFormat.ts,TravelHome.tsx,TravelProfileScreen.tsx,TravelConciergeScreen.tsx,TravelMemoriesScreen.tsx}`, `products/p02-user-app/src/merchant/{customerEntrance.ts,storeDirectory.ts,StoreFinder.tsx,CustomerOrders.tsx}`, `products/p02-user-app/test/{travelDeployment.test.js,TravelHome.test.tsx,travelConciergeAndMemories.test.tsx,storeFinder.test.tsx,menuChoices.test.tsx,travelMapAndNavigation.test.tsx}` | `products/p02-user-app/build-tools/public-travel-origin.js` (keep strict HTTPS validator untouched), `products/p09-travel-ai/**`, `deploy/demo/**`, `products/p05-operations-backoffice/**`, `packages/**` |
| **Track C** | `deploy_p05_implementer` | `deploy/demo/{start-demo-stack.sh,demo-gateway.mjs,demo.env.example,Caddyfile.example,verify-travel-gpt.mjs,prewarm-map-tiles.mjs}`, `products/p05-operations-backoffice/web/package.json`, `docs/deployment/DEMO-DEPLOYMENT-RUNBOOK.md` | `products/p09-travel-ai/**`, `products/p02-user-app/**`, `products/p05-operations-backoffice/cmd/**`, `products/p05-operations-backoffice/web/src/**`, `docs/design-v3/**` |

---

### 5.2 Complete Verification Plan (TDD First → Automated Gates → Live E2E)

#### Phase 1: TDD Unit & Contract Tests (Write Failing Tests First)

1. **Track A (`products/p09-travel-ai` Go Unit & `-race` Tests — use `handlerRoundTripper` AND `httptest.NewServer` on host)**:
   - `internal/places/map_test.go`:
     - Cache miss fetches primary mocked upstream (`handlerRoundTripper` / `httptest.NewServer`), verifies `User-Agent` & absence of cookies, stores 256×256 PNG atomically on disk, second request serves `X-NU54-Tile-Source: cache` without touching upstream.
     - Primary 503 fails over to secondary upstream; dual upstream failure returns `200 image/png` `X-NU54-Tile-Source: offline-fallback` (valid 256×256 PNG) and does NOT pollute disk cache.
     - Rejects upstream HTML/non-PNG or wrong dimensions (`512x512`) cleanly.
     - Concurrent burst (16 goroutines requesting same tile `z/x/y`) triggers exactly 1 upstream HTTP call (single-flight).
   - `internal/places/catalog_test.go` & `nearby_test.go`:
     - Accepts `tax_free` and `instant_tax_free` capabilities; continues rejecting unknown strings like `delivery`.
     - `RegionMatches("seoul", "jongno") == true`; `SeedDevCatalog` covers `seoul` (`jongno`/`junggu`/`yongsan`/`mapo`/`seongdong`), `busan`, `jeju`, `gyeongju`, with `nu54-flagship-cafe` linked to `devOpsBranchID`.
   - `internal/records/openai_test.go`:
     - Rejects cleartext non-loopback `OPENAI_BASE_URL` (`http://api.example.com/v1`), accepts HTTPS & `http://127.0.0.1:<port>/v1`.
     - Mock `httptest.NewServer` + `handlerRoundTripper` test for **Hybrid Recommendations**: reranks candidates, validates anti-hallucination (drops invented `placeId`), sets `provider: "openai"`, falls back gracefully on 500 / timeout / invalid JSON.
     - **Concierge PII Scrubbing & Emergency Invariant**: verifies outbound JSON to OpenAI contains `[REDACTED_PASSPORT]`, `[REDACTED_PHONE]`, `[REDACTED_EMAIL]`, `[REDACTED_HEX]`, zero `Subject` UUID, zero `StayName`/`StayLat`/`StayLng`, and **never** invokes OpenAI on emergency prompt `"help 112"` while preserving `112`/`119`/`1330` verbatim. Validates non-emergency `actions` allowlist strips `https://evil.test` and keeps valid `TravelMap` / `TripEndReturn` / `OrderPayment` / `CustomerOrders`. Checks `role == "assistant"` when `provider == "openai"`.
     - **Recap**: deterministic `totalDistanceKm` / `totalSpentKrw` / `totalTaxSavedKrw` unchanged; GPT enhances `narrativeSummary` & `farewellMessage` (`provider: "openai"`), falls back cleanly (`provider: "deterministic_fallback"`).
     - Logs/stderr captured during tests assert `OPENAI_API_KEY` test sentinel string never appears anywhere in log output.

2. **Track B (`products/p02-user-app` Jest & Typecheck Tests)**:
   - Run existing tests unmodified (`travelDeployment.test.js` strict HTTPS invariant, `noInternalCodes.test.ts` zero forbidden product/screen codes, `storeFinder.test.tsx` text invariants, `menuChoices.test.tsx` line 244 preserved).
   - `test/travelMapAndNavigation.test.tsx` (new):
     - Single tile `onError` marks only that tile key and keeps `<TravelMap>` rendered (does NOT call `fallback()`).
     - `+/-` zoom controls & pin selection reveal labeled quick card + 1-tap Naver/Kakao/Google navigation buttons invoking `Linking.openURL` with scheme -> HTTPS fallback without leaking user coordinates.
   - `test/travelDeployment.test.js` (extend): `NU54_P09_PUBLIC_ORIGIN` still rejects `http://`, while `NU54_P09_DEV_ORIGIN` accepts `http://10.0.2.2:8080` and rejects `http://evil.example:8080`.
   - `test/travelConciergeAndMemories.test.tsx` (extend):
     - Inline consent sends `recipient: 'p09'`, `POST /v1/private/consents` `{receipt}` reply triggers `GET /v1/private/consents` hydration and updates revision.
     - `handleConciergeNavigate` opens `'memories'` on `'TripEndReturn'`, `'TravelMap'` opens map, `'OrderPayment'` / `'CustomerOrders'` opens store/order flow.
     - `TravelProfileScreen` renders `item.reasons` chips, `'GPT AI'` vs `'Rule Engine'` badge, and KST times (`18:30` for `09:30Z` instead of UTC slice `'09:30'`).
     - `TravelHome` renders `"매장 정보·메뉴 보기"` when `place.branchRef` + `openStore` exist.
   - `test/menuChoices.test.tsx` (extend): Single-SKU row with `photo` renders `<MenuPhoto>` while preserving line 244 on existing list!

3. **Track C (`deploy/demo` & `p05-web`)**:
   - `pnpm --filter @nu54/p05-backoffice-web test` executes all **11/11** tests (including `test/consoleHardening.mjs`).
   - `pnpm --filter @nu54/p05-backoffice-web build` succeeds cleanly.
   - `demo-gateway.mjs` + `verify-travel-gpt.mjs` smoke test passes against live local stack.

#### Phase 2: Post-Edit Verification Gate Commands

```bash
# 1. Track A — Go test suite with race detector (run unsandboxed on host macOS so loopback httptest binds succeed)
(cd products/p09-travel-ai && go test -race ./internal/places/... ./internal/records/... ./cmd/placesd/... ./cmd/recordsd/...)

# 2. Track B — P02 TypeScript strict typecheck + Jest suite
pnpm --filter @nu54/p02-renter typecheck
pnpm --filter @nu54/p02-renter test

# 3. Track C — P05 Web build + 11/11 unit tests
pnpm --filter @nu54/p05-backoffice-web build
pnpm --filter @nu54/p05-backoffice-web test

# 4. Platform conformance & schema policy regression
python3 products/p10-platform/harness/run_conformance.py
# (If PostgreSQL test DB available locally:)
# python3 products/p10-platform/database/test_composition.py
```

#### Phase 3: Live Stack & OpenAI Key Verification Procedure (At Test Time)

When the user supplies their real `OPENAI_API_KEY` at test time (in shell memory only — **never** write to tracked files):

```bash
# Step 1: Export OpenAI key in current terminal session ONLY
read -s "OPENAI_API_KEY?Enter OpenAI API key: " && export OPENAI_API_KEY && echo ""
export OPENAI_MODEL="gpt-4o-mini"

# Step 2: Start full local stack + gateway + pre-warm Korea map tiles
./deploy/demo/start-demo-stack.sh --with-gateway --prewarm-maps &

# Step 3: Run strict Live OpenAI + External Map Tile + PII Scrub verification
node deploy/demo/verify-travel-gpt.mjs --gateway http://127.0.0.1:8080 --require-openai

# Step 4: Verify key never leaked into logs
! grep -F "$OPENAI_API_KEY" .tmp-demo-logs/*.log

# Step 5: Graceful fallback check (start second recordsd --dev test with invalid key / unset key)
# Verify recommendation/concierge/recap still return HTTP 200 with deterministic_fallback / playbook_fallback.
```

#### Phase 4: Android `emulator-5580` Real UI E2E Checklist

```bash
# Terminal 1: Expose single-origin demo gateway (:8080) & Metro (:8081) to emulator-5580
adb -s emulator-5580 reverse tcp:8080 tcp:8080
adb -s emulator-5580 reverse tcp:8081 tcp:8081

# Terminal 2: Build & install dev debug APK with loopback demo origin baked cleanly
NU54_P09_DEV_ORIGIN="http://127.0.0.1:8080" \
  pnpm --filter @nu54/p02-renter android -- --deviceId emulator-5580
```

Interactive E2E walkthrough on `emulator-5580`:
1. **External Map & Discovery**: Open `여행 예약` (`TravelHome`) → select `서울` → tap `지도` → verify real CartoDB street tiles (bilingual KR/EN labels) load inside the taller `360px` viewport without aborting on slow tiles; pinch-zoom and tap `+`/`-` (`zoom 13..16`); tap `NU54 Seoul Flagship Cafe` pin (shows `면세` badge) → tap `네이버지도` / `Google Maps` external nav CTA to verify deep-link/browser handoff, then return to app.
2. **Public Store Jump & Menu Photo**: From `NU54 Seoul Flagship Cafe` place sheet, tap `매장 정보·메뉴 보기` → verify `StoreFinder` opens directly to `NU54 Seoul Flagship Cafe` page via `/v2/customer/stores/{branch}` (no legacy mTLS failure!) → proceed to store menu and verify `<MenuPhoto>` renders on photo-equipped single-SKU rows.
3. **Hybrid GPT Recommendations & KST**: Open `내 취향 추천` (`TravelProfileScreen`) → grant inline consent seamlessly (`recipient: 'p09'`) → switch region `seoul` / `busan` / `jeju` / `gyeongju` → verify `GPT AI` badge, personalized `reasons` chips, Tax-Free badges, and KST (`Asia/Seoul`) itinerary times.
4. **AI Concierge + Emergency Guard + Escalation**: Open `AI 컨시어지` (`TravelConciergeScreen`):
   - Send non-emergency question (`"Recommend a tax-free cafe near Jongno and check my order"`) → verify `GPT AI` badge + action chip (`TravelMap` / `OrderPayment` / `TripEndReturn`) navigates cleanly via `handleConciergeNavigate`.
   - Send emergency prompt (`"Help, lost my bag, emergency 112"`) → verify immediate `112` / `119` / `1330` response with `Rule Engine` (`playbook_fallback`).
   - Tap escalate to operator → confirm P05 escalation ticket creation in `.tmp-demo-logs/opsd.log` / P05 backoffice UI.
5. **Memories & Trip Recap**: Open `여행 기억 & 리캡` (`TravelMemoriesScreen`) → pick a Seoul place or preset coord → add memory with KRW cost/tax-saved → generate recap → verify deterministic KRW totals/distance + GPT-authored warm `narrativeSummary` & farewell card.
