# NU-54V-DK C-HAL 펌웨어 패리티 시뮬레이터 및 내일 09:00 라이브 데모 아키텍처 명세서

- **작성일**: 2026-12-03
- **기준 리포지토리**: `nu-54v-dk-toy` (Design v3.1 기준선 — `VERIFICATION-REPORT-V3.1.md` 후속)
- **목적**:
  1. 오늘 22:00 KST 실물 NU-54V-DK 보드 수령 전까지 실제 P01 C 펌웨어 코어(`53`개 소스)를 호스트에서 직접 컴파일·실행하는 **C-HAL 펌웨어 패리티 시뮬레이터(`products/p01-device-simulator`)** 설계
  2. 내일(2026-12-04) 09:00 KST 라이브 데모용 **무료 티어(Supabase Free Tier PG + Vercel P05 Web + Mac/Tunnel Go 데몬 + Phone P02 + Tablet P04 + StableNet 8283 / Sepolia 11155111)** 배포·전환 아키텍처 확정
  3. 4개 병렬 구현/검증 서브에이전트의 **배타적 파일 소유권** 및 **사후 독립 검증 블루프린트** 고정

> [!CAUTION]
> **보안 불변식**: 이 문서와 후속 구현 산출물은 어떠한 실제 개인키(Private Key), 시드(Seed), 패스프레이즈, DB 비밀번호도 포함하거나 출력하지 않는다. 배포 주소는 공개 컨트랙트 주소만 참조한다.

---

## 1. 통합 아키텍처 및 내일 09:00 라이브 데모 토폴로지

### 1.1 전환 전략 (Now: C-HAL 시뮬레이터 → Tonight 22:00+: 실물 보드 무변경 스왑)

- **현재 ~ 22:00 KST (Simulator Mode)**: `products/p01-device-simulator`가 `127.0.0.1:8092`에서 기존 `packages/device-sim/scripts/serve-v2.ts`와 100% 동일한 WebSocket(`/v2/sim`) 및 HTTP(`/healthz`, `/v2/sim/*`) 계약을 노출한다. 내부 엔진은 TypeScript 모사가 아니라 **실제 `products/p01-device-firmware/core/src/*.c` 바이너리(`nu54_fw_sim`)**를 NDJSON stdio IPC로 구동한다.
- **오늘 22:00+ KST (Physical Swap-In)**: `python3 -B products/p01-device-firmware/scripts/fw.py build --release --spending --approtect --security-counter=N`으로 실물 `nu54v_dk/nrf54l15` 보드를 플래싱한 뒤, Phone P02 및 Tablet P04에서 `sim-v2-bridge` 플래그만 끄고 BLE GATT 스캔(`NU54 <6hex>`, 제조사 데이터 `4e35<flags>`)으로 즉시 전환한다.
- **내일 09:00 KST (Live Demo)**: Vercel(`/ops/`) + Supabase Free Tier PG(Session Mode `:5432`) + Mac 상시 Go 데몬(`cloudflared` HTTPS/WSS 터널, 콜드 스타트 `0ms`) + StableNet `8283`/Sepolia `11155111` 실배포 컨트랙트 조합으로 시연한다.

```mermaid
flowchart LR
    subgraph Clients["Client Layer (Mobile & Browser)"]
        P02["Phone P02 (@nu54/p02-renter)\nSimV2BridgeClient / BLE GATT"]
        P04["Tablet P04 (@nu54/p04-kiosk)\nTax-Free Checkout / BLE Central"]
        OP["Operator Browser\nChrome HTTPS"]
    end

    subgraph P01Now["Hardware Layer A: Now ~ 22:00 (products/p01-device-simulator)"]
        SIMUI["Browser Board UI\nhttp://127.0.0.1:8092/\n(4-SW, 4-LED, PIN Pad, Faults)"]
        TSB["TS Bridge (bridge/server.ts)\nWS /v2/sim + HTTP + /v1/nus"]
        CHAL["Native C Binary (nu54_fw_sim)\n53 core/src/*.c + libsecp256k1 + OpenSSL 3"]
        FLASH[("flash.bin\nAtomic PSA ITS 0x5570..0x5577")]
    end

    subgraph P01Real["Hardware Layer B: 22:00+ Swap-In"]
        BOARD["Physical NU-54V-DK\nnRF54L15 NCS v3.4.2\nBLE GATT + 4-SW/4-LED"]
    end

    subgraph Edge["Free-Tier Edge & Tunnel"]
        VERCEL["Vercel Static Hosting\nP05 Web (/ops/) + Rewrites"]
        CF["cloudflared Named Tunnel\nZero Cold-Start HTTPS/WSS"]
    end

    subgraph Services["Go Daemons (Mac Local or Free-Tier Container)"]
        OPSD["P05 opsd\n127.0.0.1:8090"]
        IDX["P07 indexer charge-exchange\n127.0.0.1:8081"]
        RECD["P09 recordsd\n127.0.0.1:8091"]
    end

    subgraph DataAndChains["Supabase Free Tier & Live Testnets"]
        SUPA[("Supabase PG15/17\nSession Pooler :5432 IPv4\n6 Isolated Owner Schemas")]
        SEP["Ethereum Sepolia (11155111)\nChargeDeposit / WonRedeem / tUSDC"]
        STB["StableNet Testnet (8283)\nWonPool / WonReturnVault / OrderEscrow / SettlementV2"]
    end

    P02 -- "WS /v2/sim or adb reverse" --> TSB
    P04 -- "WS /v1/nus or BLE" --> TSB
    SIMUI -- "WS/HTTP :8092" --> TSB
    TSB <-- "NDJSON stdin/stdout" --> CHAL
    CHAL <-- "fsync + rename" --> FLASH

    P02 -. "22:00+ BLE GATT" .-> BOARD
    P04 -. "22:00+ BLE GATT" .-> BOARD

    OP -- "HTTPS /ops/" --> VERCEL
    VERCEL -- "/v2/* Proxy or CORS" --> CF
    P02 -- "HTTPS API" --> CF
    P04 -- "HTTPS API" --> CF
    CF --> OPSD
    CF --> IDX
    CF --> RECD

    OPSD -- "PG Session Pooler :5432" --> SUPA
    IDX -- "PG Session Pooler :5432" --> SUPA
    RECD -- "PG Session Pooler :5432" --> SUPA

    OPSD -- "JSON-RPC" --> SEP
    OPSD -- "JSON-RPC" --> STB
    IDX -- "Finalized Log Ingest" --> SEP
    IDX -- "WBFT Finalized Ingest" --> STB
```

### 1.2 공개 배포 컨트랙트 레지스트리 (실행 기준선)

아래 주소는 `products/p06-stablenet-contracts/deployments/{8283-v2,charge-deposit,redeem-8283-v2}.json`에 기록된 **공개 컨트랙트 주소**만 정리한 것이다.

| 체인 | Chain ID | 컨트랙트 | 공개 주소 | 비고 / 09:00 데모 게이트 |
| :--- | :---: | :--- | :--- | :--- |
| **StableNet** | `8283` | `WonPool` | `0xfee0cc1e688f06707810915fc7f946375f5bb0f9` | `FixedRateProvider`: `0x6930b628b2dff1181c74b8378038627a9c44d866` (`rate=140000`) |
| **StableNet** | `8283` | `TestKRW3009` | `0x6cc9a40694b62d37708c498f4f767f13807765ea` | EIP-3009 KRW 토큰 (`WonReturnVault` 대상 자산) |
| **StableNet** | `8283` | `OrderEscrow tKRW` | `0x7f331e90121513ec0246331509bdc58a15668997` | 즉시 Tax-Free 차감 에스크로 (`OrderEscrow tUSDC`: `0x19470d31730d4e37026b83a699b668abec435acc`) |
| **StableNet** | `8283` | `SettlementV2` | `0xdcd7f913463070d5fc468f29b19c514cfc0f16d1` | 데모 가맹점(`active=true, keyVer=1`) 등록 완료 |
| **StableNet** | `8283` | `WonReturnVault` | `0x105d94e2690E5d672Fbff63C2fc11117527885Ba` | 역환전 KRWC 금고 (`reserveSink=WonPool`, `minWon=100000`, `maxWon=100000000`) |
| **Sepolia** | `11155111` | `TestUSDC3009` | `0x406c5df7d2470ff148e457fabeb083bc401ec7c0` | EIP-3009 USDC (`tUSDT`: `0x5b03...88c0`, `tKRWC`: `0x3d2b...057a`) |
| **Sepolia** | `11155111` | `ChargeDeposit` | `0x5987011531b99084b1ff099be55fc53833bf704b` | 정방향 예치 + `WonRedeem` spender 24h 타임락 등록 완료 |
| **Sepolia** | `11155111` | `WonRedeem` | `0x8270890C8F2B84785F42a41cCdD695aaC3fb1053` | **2026-12-04 02:55 KST (`readyAt=1796320500`) 이후 `setSpender` 실행 필수** |

---

## 2. NU-54V-DK C-HAL 펌웨어 패리티 시뮬레이터 (`products/p01-device-simulator/`)

### 2.1 설계 원칙 및 디렉토리 구조

`products/p01-device-simulator/`는 **기존 `products/p01-device-firmware/**` 및 `packages/device-sim/**`를 단 한 줄도 수정하지 않고**, CMake로 `../p01-device-firmware/core/src/*.c`와 `../../packages/protocol/c/src/*.c`를 `-Wall -Wextra -Werror`로 직접 링크하는 호스트 네이티브 시뮬레이터다.

```text
products/p01-device-simulator/
├── CMakeLists.txt                # nu54_fw_sim(-Wall -Wextra -Werror) + CTest 타깃
├── Makefile                      # build / test / run / parity-diff 단축 명령
├── hal/
│   ├── include/
│   │   ├── hal_sim.h             # 가상 클록, NDJSON 훅, fault_mask 인터페이스
│   │   ├── zephyr/               # k_work, k_spinlock, k_mutex, k_uptime_get, sys_put_be* 심
│   │   └── psa/                  # psa/crypto.h, psa/internal_trusted_storage.h 심
│   ├── hal_clock_timer.c         # 결정적 가상 밀리초/초 클록 + k_work_delayable 스케줄러
│   ├── hal_gpio_panel.c          # 4-SW 디바운스(30ms)/홀드(50ms)/코드(5000ms) & 4-LED 드라이버
│   ├── hal_psa_its.c             # flash.bin 원자적(tmp+fsync+rename) UID 저장소 + 전원차단/삭제거부 장애주입
│   ├── hal_psa_crypto.c          # OpenSSL 3 (Ed25519/SHA256/SHA512/HMAC/HKDF/AES-GCM) + 순수 C RIPEMD-160 + TRNG
│   ├── hal_ble_gatt.c            # 2-슬롯 가상 BLE 컨트롤러, H-05(4e35<flags>)/H-06 즉시 광고갱신, MTU 프래그멘터
│   └── hal_ipc_ndjson.c          # stdin/stdout NDJSON 프레이밍 및 시그널-세이프 플러시
├── sim_main.c                    # main.c 부팅 시퀀스(0x5575 Fail-Closed) + v1/v2 세션/오피코드 디스패처
├── bridge/
│   ├── package.json              # @nu54/p01-device-simulator (Node >=22 --experimental-strip-types)
│   ├── ipcClient.ts              # nu54_fw_sim 자식 프로세스 관리, 재부팅/크래시 복구 핸들링
│   ├── server.ts                 # HTTP(:8092) + RFC 6455 WS(/v2/sim) + Legacy(/v1/nus) + 정적 UI 서빙
│   ├── v1NusRouter.ts            # Protocol v1 GATT NUS 프래그먼트/광고 4e35<flags> 브릿지
│   └── webPanelHtml.ts           # 인터랙티브 브라우저 하드웨어 보드 UI (무빌드 단일 번들/ES 모듈)
└── test/
    ├── c_hal_unit.c              # C-HAL 단위 테스트 (0x5575 전원차단, RIPEMD-160 KAT, LED/버튼 타이밍)
    ├── diff_parity.test.ts       # C-HAL(nu54_fw_sim) vs TS(SpendingDeviceV2) 차분 동치성 검증
    └── bridge_e2e.test.ts        # P02 SimV2BridgeClient 실연동 + /v1/nus + Fault Matrix 검증
```

### 2.2 P01 C 펌웨어 전수 패리티 매핑 테이블 (`core/src/*.c` 53종 + `protocol/c/src` 3종 + `app/src`)

`products/p01-device-firmware/core/src/`의 **실제 C 소스 53개 전수**와 `packages/protocol/c/src/` 3개, `app/src/` 엔트리를 빠짐없이 매핑한다.

#### (A) `products/p01-device-firmware/core/src/*.c` (53/53 직접 컴파일 — `-Wall -Wextra -Werror`)

| 도메인 | 직접 컴파일되는 C 소스 파일 (총 53개) | 주요 심볼 / 기능 | 대체되는 HAL 심 |
| :--- | :--- | :--- | :--- |
| **V2 확장·텔레메트리·모드 라이프사이클** (1) | `nu54_hw_v2.c` | `0x7f` 75B, `0x87`/`0x88`/`0x89`/`0x8b`/`0x8c`/`0x8d` 정책, `nu54_hw_v2_boot_check`, `nu54_hw_v2_zeroize` | `hal_psa_its.c`, `hal_psa_crypto.c` |
| **버튼·PIN·광고 스케줄·BLE 링크** (5) | `nu54_button.c`, `nu54_pin_entry.c`, `nu54_pin_attempt.c`, `nu54_adv_schedule.c`, `nu54_links.c` | `SW1..SW4` 클릭/롱(`1000ms`)/코드(`5000ms`), PIN(`20s`/`90s`/`45s`), 5회 지수백오프·10회 잠금(`0x7fffffff`/`0x7ffffffe`), `nu54_adv_owner_state`(`4e35<flags>`), `NU54_LINK_MAX=2` | `hal_gpio_panel.c`, `hal_clock_timer.c`, `hal_ble_gatt.c` |
| **프레임·CBOR·v1 세션 상태머신** (8) | `nu54_frame.c`, `nu54_cbor.c`, `nu54_session.c`, `nu54_session_channel.c`, `nu54_session_setup.c`, `nu54_session_pay.c`, `nu54_session_limit.c`, `nu54_session_util.c` | 10B 엔벨로프+2B 프래그먼트, 결정적 CBOR, `UNPROVISIONED`↔`READY`, HKDF+AES-128-GCM 채널, `paymentMode` | `hal_ble_gatt.c`, `hal_psa_crypto.c`, `hal_psa_its.c` |
| **암호 원시·서명·EIP-712** (4) | `nu54_keccak.c`, `nu54_eip712.c`, `nu54_sig.c`, `nu54_secure.c` | Keccak-256(`0x01`), EIP-712 `0x1901`, `nu54_sig_finish`(low-s), ECDH | `third_party/{secp256k1,keccak}` (직접 링크) |
| **지출·주문·설치·소유자·볼트** (10) | `nu54_spending.c`, `nu54_spend_accounts.c`, `nu54_order.c`, `nu54_local_approval.c`, `nu54_pilot.c`, `nu54_install.c`, `nu54_owner.c`, `nu54_vault.c`, `nu54_running_firmware.c`, `nu54_firmware_power.c` | `0x79`~`0x86`/`0x8a`, `NU54_ORDER_MAX_SECONDS=180`, 일일한도·단조시각, `extract_c.py`/HAL 연동 | `hal_psa_its.c`, `hal_clock_timer.c` |
| **BIP-39/HD·멀티체인 트랜잭션** (13) | `nu54_bip39.c`, `nu54_bip39_english.c`, `nu54_hd.c`, `nu54_hd_slot.c`, `nu54_evm_tx.c`, `nu54_siwe.c`, `nu54_btc.c`, `nu54_btc48.c`, `nu54_solana.c`, `nu54_xrpl.c`, `nu54_accessory.c`, `nu54_recovery.c`, `nu54_market_lab.c` | 24단어 니모닉(`2f5eed53...`), BIP-32/44/84, EIP-1559, PSBT/P2WSH/Solana/XRPL/SIWE, 오프라인 복구 (`nu54_fw_sim` 코어 + 프로파일 라이브러리) | `hal_psa_crypto.c` (`OpenSSL 3` + 순수 C `RIPEMD-160`) |
| **대여 저널(RJP1)·자산 동결/정산** (5) | `nu54_rental_journal.c`, `nu54_rental_freeze.c`, `nu54_rental_credential.c`, `nu54_rental_registration.c`, `nu54_rental_retirement.c` | 8슬롯 원자적 RJP1 저널, 예약/소각, 동결 영수증, `rental-cleanup.vectors` | `hal_psa_its.c` |
| **소유자 한도·최종성 정책** (7) | `nu54_owner_limits.c`, `nu54_owner_limits_store.c`, `nu54_owner_limit_change.c`, `nu54_owner_finality.c`, `nu54_owner_finality_store.c`, `nu54_owner_finality_enroll.c`, `nu54_owner_finality_migrate.c` | 실험적/정책 검증기 모듈 (`NU54_SIM_EXPERIMENTAL_LIMITS` / `FINALITY` 프로파일 빌드 시 링크) | `hal_psa_its.c` (Protected Storage 심) |

#### (B) 공용 C 프로토콜 · 서드파티 · `app/src/*.c` 매핑

| 분류 | 소스 파일 | 시뮬레이터 연동 방식 | 대체 HAL / 비고 |
| :--- | :--- | :--- | :--- |
| **공용 프로토콜 C** | `packages/protocol/c/src/{nu54_quote_v2.c, nu54_transport_v2.c, nu54_transport_v2_openssl.c}` | **직접 컴파일 (`-Werror`)** | `OpenSSL::SSL` / `OpenSSL::Crypto` 직접 링크 |
| **서드파티 암호** | `third_party/secp256k1/src/{secp256k1.c,precomputed_*.c}`, `third_party/keccak/Keccak-readable-and-compact.c` | **직접 컴파일** (`ENABLE_MODULE_RECOVERY=1`, `ENABLE_MODULE_ECDH=1`, `ECMULT_WINDOW_SIZE=4`) | 물리 nRF54L15 CRACEN/Oberon 대신 호스트 네이티브 실행 |
| **`app/src` 직접 재사용** | `status_led.c`, `device_spending.c`, `device_spending_hd.c`, `device_order.c`, `device_recovery_pin.c`, `device_vault.c` | **Zephyr/PSA HAL 심 위에서 직접 컴파일** (`test/CMakeLists.txt` 방식 동일) | `hal/include/{zephyr,psa}/` 헤더 심이 `k_work`/`psa_its_*`/`psa_crypto` 제공 |
| **`app/src` 추출/패리티** | `device_install.c`, `device_pilot.c`, `device_tls_v2.c`, `ble_links.c`, `pay_link.c` | `test/extract_c.py` 또는 `sim_main.c`에서 상태기계/오피코드 디스패치 함수 직접 포함 | `test/order-flow/board/CMakeLists.txt`와 동일 패턴으로 코드 드리프트 0% 보장 |
| **HAL 완전 교체 대상** | `main.c`, `board_io.c`, `device_ripemd160.c`, `device_key.c`, `device_firmware_power.c`, `device_update.c`, `device_setup.c`, `device_hd.c`, `device_chains.c`, `device_evm.c`, `device_owner_*_ps.c`, `device_rental_journal_ps.c` | `sim_main.c` + `hal/*.c`로 대체 (단 `device_ripemd160` 심볼은 `hal_psa_crypto.c`가 순수 C로 구현) | GPIO/MCUboot/UARTE/Nordic SoftDevice Controller 등 물리 주변장치 전담 계층 |

### 2.3 5대 소프트웨어 HAL 서브시스템 상세 명세

#### (1) 4-Buttons (`SW1`..`SW4`) & PIN 입력 (`hal_gpio_panel.c`)
- `board_io.c`의 인터럽트·폴링 주기를 동일하게 재현한다: `DEBOUNCE_MS=30`, `HOLD_POLL_MS=50`, `NU54_BUTTON_LONG_MS=1000`, `NU54_CHORD_MS=5000`.
- `SW1`..`SW4` 비트마스크(`0x01..0x08`)와 코드 마스크(`NU54_SW_CHORD_RESET=0x06` [`SW2+SW3`], `NU54_SW_CHORD_MAINT=0x03` [`SW1+SW2`])를 `nu54_button_update`/`tick`/`chord_tick`으로 직접 공급한다.
- PIN 입력 시 `nu54_pin_entry_start_paced(..., 20000, 90000)` 및 `nu54_pin_entry_start(..., 45000)`을 사용하여 `SW1` 탭(`0..9` 순환), `SW3` 자리 확정, `SW2` 초기화 동작을 수행한다.

#### (2) 4-LEDs (`LED1`..`LED4`) & 24바이트 `0x8c` 텔레메트리 (`status_led.c` + `hal_clock_timer.c`)
- `status_led.c`를 그대로 컴파일하여 `app/led-patterns.json`의 18종 패턴(`NU54_LED_PAT_OFF=0` ~ `NU54_LED_PAT_PIN_CHASE=18`)과 우선순위(`pin_active > reset_armed > waiting > signed_wait(30s) > pairing > mode`)를 실시간 가상 타이머로 틱한다.
- `board_led_set()` 및 `nu54_hw_v2_led_set_telemetry_cb()` 변경 시 `nu54_hw_v2_telemetry_encode()`로 **24B 고정 프레임**을 즉시 생성하여 NDJSON으로 브릿지에 푸시한다:
  - `[0]=0x8c`, `[1]=device_mode(0..2)`, `[2]=sw_raw_mask`, `[3]=sw_debounced_mask`, `[4]=sw_chord_mask`, `[5..6]=last_hold_ms(BE)`, `[7]=led_active_mask`, `[8]=led_pattern_id(0..18)`, `[9]=situation_id`, `[10]=pin_fail_count(0..10)`, `[11]=pin_locked_state(0..3)`, `[12..13]=pin_wait_rem_sec(BE)`, `[14]=ble_epoch`, `[15]=progress_pct(0..100)`, `[16..23]=uptime_ms(BE)`.

#### (3) BLE GATT / NUS / Advertising (`H-05` `4e35<flags>` + `H-06` 즉시 갱신)
- `hal_ble_gatt.c`는 `NU54_LINK_MAX=2` 연결 슬롯(세션 링크 vs 폰 승인 링크, `nu54_links.c`)과 GATT 특성(`NUS RX`, `NUS TX Notify`, `Pilot Provision`, `Display Challenge`)을 가상화한다.
- **H-05 (`4e35<flags>`)**: `nu54_adv_owner_name()`(`"NU54 " + deviceId 마지막 6자리 소문자 hex`)과 `nu54_adv_owner_state(windowOpen)`(`company=0xFFFF LE`, `'N'`, `'5'`, `flags` → 제조사 바이트 `4e3500` / `4e3501`)를 생성하여 스캔 응답 이벤트를 발행한다.
- **H-06 (`ble_links_refresh_owner_adv`)**: `SW4` 등록창 열림/조기 종료(`enrollment` 완료, `SW3` 복구창 전환) 시 `ble_links_refresh_owner_adv()`가 즉시 NDJSON `{"type":"adv_state",...}`를 방출하여 P02 스캔 상태와 1:1 동기화된다.

#### (4) 영속 보안 플래시 (`flash.bin`) 및 `0x5575` 전원 차단 복구 (`hal_psa_its.c`)
- **원자적 저장소**: 모든 PSA ITS UID 및 가상 키 슬롯을 단일 상태 이미지 `flash.bin`에 직렬화하고, 쓰기마다 `flash.bin.tmp` → `fsync()` → `rename()`으로 원자적 커밋한다.
- **PSA UID 정합성 테이블**:
  - `0x5570` `SPEND_RESET_UID`, `0x5571` `SPEND_ADDRESS_UID`, `0x5572` `SPEND_RETURN_UID` (EVM 반환 주소)
  - `0x5573` `SEED_UID` (BIP-39 64B 시드), `0x5574` `ACCOUNTS_UID` (3체인 활성 인덱스), `0x5576` `NU54_BTC_RETURN_UID` (BTC 반환 스크립트)
  - `0x5575` `NU54_WIPE_JOURNAL_UID` (80B `"N5WJ"`, `pending`, `prev_mode`, `prev_seed_hash`, `rental_gen`, `wipe_nonce`)
  - `0x5577` `NU54_MODE_STATE_UID` (64B `'V','2'`, `device_mode`, `zeroized_flag`, `hw_uid[16]`, `prev_seed_digest[32]`, `rental_gen`)
  - `0x54b2` 레거시 단일키, `0x54b3` 비내보내기 Ed25519 보드 신원키, `0x5472`/`0x5473` PIN 실패 횟수/값
- **부팅 Fail-Closed 복구 (`main.c:140` 패리티)**: 시뮬레이터 부팅·재부팅(`fault="reboot"`) 시 `ble_links_init` 이전에 반드시 `nu54_hw_v2_boot_check()`를 실행한다. `0x5575`에 `pending=1`이 남아있으면 잔여 제로화를 완수하고, `storage_refuse_erase` 장애가 활성화된 경우 `bootFailedClosed=true` 상태로 BLE를 차단하고 `P_FAILED`만 점멸한다.

#### (5) 암호학 & 멀티체인 HD (`hal_psa_crypto.c`)
- `libsecp256k1` (`secp256k1_ecdsa_sign_recoverable`, `ecdh`) + `Keccak` + **OpenSSL 3 `libcrypto`** (`EVP_PKEY` Ed25519 `0x54b3`, `EVP_Digest` SHA-256/512, `EVP_MAC` HMAC-SHA512, `EVP_KDF` HKDF-SHA256, `EVP_CIPHER` AES-128-GCM, `RAND_bytes`)를 연결한다.
- **중요 구현 세부사항 (OpenSSL 3 RIPEMD-160 회피)**: OpenSSL 3.x는 RIPEMD-160을 `legacy` provider로 분리하여 기본 컨텍스트에서 `EVP_ripemd160()`이 실패할 수 있다. 따라서 `hal_psa_crypto.c`는 `device_ripemd160()`을 약 80줄의 **독립 순수 C RIPEMD-160**으로 내장하여 macOS/Linux/Docker 어디서나 외부 provider 없이 Bitcoin P2WPKH `HASH160` 및 XRPL 주소를 도출한다.

### 2.4 NDJSON Stdio IPC 프로토콜 (`bridge/ipcClient.ts` ↔ `nu54_fw_sim`)

| 방향 | `type` | 주요 필드 | 목적 |
| :--- | :--- | :--- | :--- |
| **Bridge → C** | `init` | `flashPath`, `hwUidHex`, `operatorPubHex`, `returnVaultHex`, `seedHex?`, `nowMs`, `nowSec` | 플래시 로드 + `nu54_hw_v2_boot_check` 실행 |
| **Bridge → C** | `opcode` | `id`, `hex` | V2 바이너리 오피코드(`0x79..0x8d`) 실행 |
| **Bridge → C** | `v1_rx` | `linkId`, `fragmentHex` | Protocol v1 GATT RX 프래그먼트 주입 |
| **Bridge → C** | `button` | `button(1..4)`, `action("press"\|"release"\|"tap"\|"chord")`, `holdMs`, `buttons?` | 물리 스위치 입력 및 코드 시뮬레이션 |
| **Bridge → C** | `pin` | `pin` (4~8자리 숫자 문자열) | 로컬 버튼 PIN 엔트리/검증/큐잉 |
| **Bridge → C** | `fault` | `fault`, `enabled`, `clockSkewSec?`, `writeCutAfter?` | 장애 주입 토글 (`power_loss_during_wipe` 등) |
| **Bridge → C** | `tick` | `deltaMs` (또는 wall-clock 25ms 주기) | LED 패턴/버튼 롱프레스/PIN 타임아웃 틱 |
| **Bridge → C** | `reboot` | `preserveFlash: true` | RAM 제로화 후 `sim_main` 재부팅 및 `0x5575` 복구 검증 |
| **C → Bridge** | `ready` | `bootFailedClosed`, `recoveredPendingWipe`, `deviceMode`, `hwUidHex`, `identityPubHex` | 부팅 결과 보고 |
| **C → Bridge** | `opcode_reply` | `id`, `ok`, `replyHex?`, `error?` | 오피코드 응답(예: `0x7f` 75B, `0x8d` 128B) |
| **C → Bridge** | `telemetry` | `frameHex` (24B `0x8c`), `pinPromptRequired?` | LED/SW/PIN 실시간 상태 변화 푸시 |
| **C → Bridge** | `adv_state` | `set`, `name("NU54 xxxxxx")`, `makerHex("4e3500"\|"4e3501")`, `windowOpen` | `H-05`/`H-06` 광고 상태 즉시 푸시 |
| **C → Bridge** | `v1_tx` | `linkId`, `fragmentHex` | Protocol v1 GATT TX 알림 프래그먼트 |

### 2.5 TypeScript Bridge (`bridge/server.ts`) 및 인터랙티브 보드 UI

1. **100% Drop-In `/v2/sim` API (`127.0.0.1:8092`)**:
   - `products/p02-user-app/src/wallet/simV2Bridge.ts`의 `SimV2BridgeClient`를 한 글자도 바꾸지 않고 수용한다:
   - `GET /healthz`, `GET /v2/sim/state`, `POST /v2/sim/button`, `POST /v2/sim/pin`, `POST /v2/sim/fault`, `POST /v2/sim/opcode`, `WS /v2/sim` (Binary raw opcode + JSON `subscribeTelemetry`/`unsubscribeTelemetry`/`opcode`).
2. **Protocol v1 / NUS 호환 엔드포인트 (`/v1/nus`)**:
   - `WS /v1/nus` 및 `POST /v1/nus/rx`: Kiosk(P04) 및 레거시 CBOR/AES-GCM 세션을 위해 `linkId`, `mtu`, `bonded`, `listening` 파라미터를 받아 `nu54_fw_sim`의 `v1_rx`/`v1_tx`/`adv_state`로 중계한다.
3. **브라우저 하드웨어 보드 UI (`GET http://127.0.0.1:8092/`)**:
   - **4-LED 패널**: `0x8c`의 `ledActiveMask` + `ledPatternId`를 실시간 점등/점멸로 시각화
   - **4-SW 버튼 패드**: Click / 1s Long-press(`SW3`/`SW4`) / 5s Chord(`SW2+SW3` 초기화) + 가상 PIN 키패드
   - **BLE & Flash 검사기**: 현재 광고 패킷(`NU54 xxxxxx`, `4e3500`/`4e3501`), `flash.bin` 내 `0x5570`~`0x5577` 슬롯 hex 뷰어, 장애 주입 토글 스위치 6종, 실시간 opcode/telemetry hex 로그

### 2.6 동작 시퀀스 및 상태 머신 다이어그램

```mermaid
sequenceDiagram
    autonumber
    participant P02 as "Phone P02 / Client"
    participant TSB as "TS Bridge (:8092)"
    participant CHAL as "nu54_fw_sim (C-HAL)"
    participant FLASH as "flash.bin (PSA ITS)"

    Note over CHAL,FLASH: "Boot: nu54_hw_v2_boot_check() (0x5575 Fail-Closed)"
    CHAL->>TSB: "adv_state (NU54 xxxxxx, maker=4e3500)"
    P02->>TSB: "POST /v2/sim/button (SW4, holdMs=1200)"
    TSB->>CHAL: "button SW4 long"
    CHAL-->>TSB: "adv_state (maker=4e3501 windowOpen=true)"
    CHAL-->>TSB: "telemetry (0x8c P_MODE)"

    P02->>TSB: "WS /v2/sim opcode 0x8d subOp=3 (Enter RENTAL + opSig)"
    TSB->>CHAL: "opcode 0x8d03..."
    CHAL->>FLASH: "write 0x5577 (mode=RENTAL, gen=N)"
    CHAL-->>TSB: "adv_state (H-06 immediate maker=4e3500)"
    CHAL-->>P02: "128B Ed25519 Attestation (120B v2 preimage)"

    P02->>TSB: "Setup + BIP-39 Seed + 0x83/0x84/0x85 HD Accounts"
    TSB->>CHAL: "generate 24-word BIP-39 & m/44'/60'/0'/0/0, m/84'/1'/0'/0/0"
    CHAL->>FLASH: "atomic write 0x5573 (seed) + 0x5574 (accounts)"
    CHAL-->>P02: "Account Proofs (ECDSA + Ed25519 0x54b3)"

    P02->>TSB: "opcode 0x80 (OrderEscrow ReceiveWithAuthorization)"
    TSB->>CHAL: "nu54_order_stage + nu54_hw_v2_led(P_WAITING)"
    Note over P02,CHAL: "User approves SW1 + 4-digit PIN (or fault pin_wrong_10x)"
    CHAL->>FLASH: "commit daily spend & nonce before sign"
    CHAL-->>P02: "65B EIP-3009 Signature + telemetry P_SIGNED"

    P02->>TSB: "opcode 0x8d subOp=4 (98B operator wipeNonce + opSig)"
    TSB->>CHAL: "nu54_hw_v2_authorize_wipe()"
    CHAL->>FLASH: "1) write 0x5575 pending=1 BEFORE secret erase"
    CHAL->>FLASH: "2) erase 0x5573,0x5574,0x5572,0x5576,PIN -> verify_all_absent"
    CHAL->>FLASH: "3) save 0x5577 (FACTORY, zeroized=1) -> remove 0x5575"
    CHAL-->>P02: "128B Wipe Attestation + telemetry P_RESET_DONE"
```

```mermaid
stateDiagram-v2
    [*] --> BOOT_CHECK : "Power-On / Reboot"
    BOOT_CHECK --> FAIL_CLOSED : "0x5575 pending=1 & erase fails"
    BOOT_CHECK --> FACTORY : "Clean or 0x5575 resumed & wiped"
    BOOT_CHECK --> RENTAL : "0x5577 mode=RENTAL (no pending wipe)"
    BOOT_CHECK --> PERSONAL : "0x5577 mode=PERSONAL (no pending wipe)"

    FACTORY --> RENTAL : "0x8d subOp=3 (gen > prev & opSig ok)"
    FACTORY --> PERSONAL : "0x8d subOp=2 (SW1 physical approve)"

    RENTAL --> PIN_LOCKED : "10 consecutive wrong PINs (0x7fffffff)"
    PERSONAL --> PIN_LOCKED : "10 consecutive wrong PINs (0x7fffffff)"
    PIN_LOCKED --> LOCKED_RETURNED : "0x87/0x88/0x89 SW1-only return (0x7ffffffe)"

    RENTAL --> WIPE_PENDING_0x5575 : "0x8d subOp=4 (98B opSig only; 34B refused)"
    PERSONAL --> WIPE_PENDING_0x5575 : "0x8d subOp=4 (34B SW1+PIN or 98B opSig)"
    LOCKED_RETURNED --> WIPE_PENDING_0x5575 : "SW2+SW3 5s chord (SW1 long confirm) or 0x8d subOp=4"

    WIPE_PENDING_0x5575 --> BOOT_CHECK : "Fault: power_loss_during_wipe + reboot"
    WIPE_PENDING_0x5575 --> FAIL_CLOSED : "Fault: storage_refuse_erase"
    WIPE_PENDING_0x5575 --> FACTORY : "verify_all_absent() ok & 0x5575 removed"
```

---

## 3. 구현 후 독립 검증 계획 (`sim_code_verifier` 필수 블루프린트)

독립 검증 서브에이전트(`sim_code_verifier`)는 구현 완료 후 아래 **5개 계층 검증 매트릭스**를 실측 실행하고 PASS/FAIL 증적을 남겨야 한다. (`test.skip` / 완화 단언 금지)

| 계층 | 검증 범위 | 구체적 테스트 방법 및 명령 | 합격 기준 (Fail-Closed) |
| :--- | :--- | :--- | :--- |
| **V1. C-HAL 빌드 & 단위** | `products/p01-device-simulator` C 코어 53종 + HAL 6종 | `cmake -B build && cmake --build build && ctest --test-dir build --output-on-failure` | 컴파일 경고 **0건**(`-Werror`), C-HAL 단위 테스트(RIPEMD-160 KAT, `0x5575` 전원차단 지점별 복구, `30ms/50ms/1000ms/5000ms` 버튼 타이밍, 18종 LED 패턴) **100% PASS** |
| **V2. C-vs-TS 차분 패리티** | `nu54_fw_sim` vs `@nu54/device-sim` (`SpendingDeviceV2`) | 동일 결정적 시드(`--seed-hex`), 시간(`nowSec`), 벡터(`eip712`, `cbor`, `frame`, `session`, `rjp1`, `order-lock`, `wallet-return`) 동시 주입 비교 | `0x7f` 75B, `0x8c` 24B, `0x87`/`0x88`/`0x89`/`0x8b`/`0x8d` 응답, BIP-39/32 주소, 128B Ed25519 서명 **바이트 100% 일치** |
| **V3. 장애 주입(Fault) 매트릭스** | 6대 보안/복구 시나리오 | (1) PIN 5회 백오프(`60/300/900/3600s`)→10회(`0x7fffffff`)→SW1 전용 반납(`0x7ffffffe`)→리셋<br>(2) `power_loss_during_wipe` 단계별 컷+`reboot`<br>(3) `storage_refuse_erase`→`bootFailedClosed`+BLE 차단<br>(4) `ble_drop_frame` 시퀀스 거부<br>(5) `clock_skew` 클램프(`600s`/`180s`)<br>(6) `0x8d` 120B Ed25519 `nonce`/`hw_uid`/`gen` 리플레이 차단 + `H-05`/`H-06` `4e3501→4e3500` 전환 | 전 장애 시나리오 기대 에러코드·상태 전이 **100% 일치**, 잠금 중 일반 결제(`0x80`)·개인키 잔존 **0건** |
| **V4. 브릿지 & UI & 크로스프로덕트** | `:8092` WS/HTTP + `/v1/nus` + Chrome CDP + P02/P04/P05/P06/P07/P09 + P03/P08/P10 | 1) `SimV2BridgeClient` 실소켓 E2E(`subscribeTelemetry` `0x8c`, `button`, `pin`, `fault`, `opcode`)<br>2) `http://127.0.0.1:8092/` Chrome CDP 기동(`consoleErrors=0`, `http4xx5xx=0`)<br>3) P02/P04 Jest + `opsd`/`indexer`/`recordsd` 연동 흐름에서 `@nu54/device-sim` 대신 `p01-device-simulator` 기동 후 충전→Tax-Free 결제→역환전·`0x8d` 반납 완주<br>4) `pnpm --filter @nu54/p05-backoffice-web build` 및 `make docs-check` / `conformance` | WS 레이턴시/프로토콜 오류 **0건**, Chrome CDP 오류 **0건**, 전체 제품 회귀 **0 fail** |
| **V5. Supabase PG15 & Vercel Dry-Run** | `migrate.py` 6개 소유자 + Vercel `/ops/` 라우팅 | 1) 로컬/임시 PG15+ 클러스터에서 비-슈퍼유저(`CREATEROLE`+`BYPASSRLS` 등 Supabase 동등 권한)로 `p03/p05/p07/p08/p09/p10` 전수 `migrate.py` + `test_composition.py` 실행<br>2) `vercel build` 또는 정적 서버로 `/`, `/ops/`, `/ops/assets/*.js`, `/ops/deep-link` HTTP `200`/`302` 검증 | `assert_field_policy` **100% 일치**, PG 권한/락 오류 **0건**, `/ops/assets/*` **404 0건** |

---

## 4. 내일 09:00 라이브 데모 배포 아키텍처 (CISO-Grade Free-Tier 설계)

### 4.1 Supabase Free Tier PostgreSQL (`p03/p05/p07/p08/p09/p10`)

`products/p10-platform/database/migrate.py` 및 전 마이그레이션 SQL 감사 결과 확인된 Supabase Free Tier 핵심 제약과 해결책:

1. **포트 및 풀러 선택 (치명적 함정 회피)**:
   - **Direct Connection (`db.<ref>.supabase.co:5432`)**: Supabase Free Tier에서는 **IPv6 전용**이므로 일반 IPv4 환경/컨테이너에서 `network is unreachable`로 실패한다.
   - **Transaction Pooler (`aws-0-<region>.pooler.supabase.com:6543`)**: `migrate.py`의 `psql` 다중 명령(`\gset`), `pg_advisory_xact_lock` 트랜잭션 경계, `SET` 세션 상태, `pgxpool` 기본 바이너리 prepared statement 캐시와 **비호환**이다.
   - **해결책 — Supavisor Session Mode Pooler (`aws-0-<region>.pooler.supabase.com:5432`)**: **IPv4 호환**이면서 트랜잭션·어드바이저리 락·`SET LOCAL`·`pgx` prepared statement를 100% 지원한다.
   - **동시 연결 예산**: Free Tier Session Pool 한도(~15~20 연결)를 넘지 않도록 `opsd`(`MaxConns=4`), `indexer`(`MaxConns=3`), `recordsd`(`MaxConns=3`)로 합계 **10 연결 이하**로 제한한다.
2. **`migrate.py` 자격증명 위생 (`PGSERVICE` / `PGPASSFILE`)**:
   - `migrate.py:53-70`은 DSN에 비밀번호가 포함(`:pass@`, `?password=`)되면 즉시 거부한다. 따라서 `deploy_prep_engineer`는 `~/.pg_service.conf`(`PGSERVICEFILE`)와 `chmod 0600 ~/.pgpass`(`PGPASSFILE`) 템플릿만 생성하고 `Pxx_MIGRATION_DATABASE_URL="service=nu54-supabase-migrator"` 형태로 호출한다.
3. **`public` 스키마 ACL, `CREATE ROLE ... NOLOGIN`, PostgREST 격리**:
   - `migrate.py:135`는 `public`에 `PUBLIC CREATE`가 남아 있으면 실패한다. 마이그레이션 전 `REVOKE CREATE ON SCHEMA public FROM PUBLIC;`를 선행한다.
   - 각 소유자 스키마(`wallet_mpc`, `ledger`, `chainview`, `market`, `travel`, `travel_private`, `travel_erasure`, `platform`, `privacy_ops`)는 이미 `REVOKE ALL FROM PUBLIC`이므로 Supabase Data API(`anon`/`authenticated`)가 접근할 수 없다. 단, `p05/001_backoffice.sql`과 `p07/001_receipts.sql`이 `public` 스키마에 생성한 레거시 6개 테이블(`merchants`, `rentals`, `attestations`, `audit_log`, `receipts`, `cursor`)에는 **반드시 `REVOKE ALL ON TABLE public.<tbl> FROM anon, authenticated;` 및 `ENABLE ROW LEVEL SECURITY`를 적용**해 PostgREST 노출을 완전 차단한다.
   - `CREATE ROLE nu54_* NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB` 구문은 Supabase `postgres` 계정(`CREATEROLE` 권한 보유)에서 정상 실행된다.

### 4.2 Vercel P05 운영 웹 (`products/p05-operations-backoffice/web/vercel.json`)

- **Vite `base: "/ops/"` 경로 함정 해결**: `products/p05-operations-backoffice/web/vite.config.ts`가 `base: "/ops/"`로 고정되어 있어 `dist/index.html`은 `/ops/assets/index-*.js`를 요청하지만 실제 빌드 파일은 `dist/assets/index-*.js`에 생성된다. `vercel.json`이 없으면 배포 직후 백지 화면(404)이 발생한다.
- **`vercel.json` 필수 라우팅 & 보안 헤더 계약**:
  - `redirects`: `"/"` → `"/ops/"` (HTTP 307/308)
  - `rewrites`:
    1. `"/ops/assets/:path*"` → `"/assets/:path*"`
    2. `"/v2/:path*"` → `"${NU54_OPS_TUNNEL_ORIGIN}/v2/:path*"` (또는 빌드/실행 시 `?api=` / `VITE_API_BASE` + `VITE_EXPLORER_BASE` 지정)
    3. `"/healthz"` → `"${NU54_OPS_TUNNEL_ORIGIN}/healthz"`
    4. `"/ops/:path*"` → `"/index.html"` (SPA fallback)
  - `headers`: `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`.
- **CISO mTLS vs Demo Tunnel 경계 (`commerce.go` vs `devmode.go`)**:
  - `opsd`의 프로덕션 모드(`serveCommerce`)는 TLS 1.3 상호 인증(`tls.RequireAndVerifyClientCert`)을 강제한다. Vercel 브라우저에서 직접 호출할 수 없으므로 데모 시나리오는 둘 중 하나를 명시 선택한다:
    - **Demo Mode 1 (Live Demo 권장 — 무마찰 시연)**: Mac 루프백에서 `opsd --dev --listen 127.0.0.1:8090`(CORS `P05_OPERATOR_ORIGIN=https://<vercel-app>.vercel.app`) + `recordsd --dev --listen 127.0.0.1:8091` + `indexer charge-exchange`(`P07_DATABASE_URL=Supabase`, `:8081`)를 구동하고 `cloudflared`로 HTTPS 공개.
    - **Demo Mode 2 (Full Supabase `serveCommerce`)**: `opsd`에 `P05_CUSTOMER_ADDR` HTTPS 리스너를 병행 오픈하고, 운영자 데모 Chrome에는 사설 CA로 발급한 P05 Operator PKCS#12 클라이언트 인증서를 설치하여 `serveCommerce` mTLS와 직접 통신한다(백엔드 mTLS 우회 프록시 금지).

### 4.3 Go 데몬 호스팅 선택: Mac + Named `cloudflared` 터널 vs Render/Fly 무료 티어

| 기준 | **옵션 A: Mac 호스트 + Named `cloudflared` 터널 (권장)** | **옵션 B: Render / Fly.io 무료 티어** |
| :--- | :--- | :--- |
| **콜드 스타트** | **0 ms (상시 기동)** — 09:00 발표 직전 지연 없음 | Render 15분 유휴 시 **50s+ 슬립**, Fly 256MB RAM OOM 위험 |
| **시뮬레이터 통합** | `p01-device-simulator(:8092)`와 동일 호스트 공유 (`adb reverse` + Wi-Fi 동시 지원) | 별도 호스팅/터널 이중 구성 필요 |
| **`opsd --dev` 호환** | 루프백 바인딩(`127.0.0.1:8090`) 불변식 100% 유지한 채 HTTPS 종단 | 비루프백 리슨 금지 가드(`errDevModeUnsafeHost`) 충돌 |
| **사전 설치 확인** | `/opt/homebrew/bin/cloudflared` 이미 설치됨 | 별도 계정·신용카드·컨테이너 빌드 시간 소요 |

- **포트 배치표 (단일 Mac 호스트 기준)**:
  - `127.0.0.1:8081` → `p07-indexer charge-exchange` (Supabase PG + StableNet 8283 / Sepolia 11155111 실 RPC)
  - `127.0.0.1:8090` → `p05 opsd` (`--dev` 또는 mTLS `serveCommerce`)
  - `127.0.0.1:8091` → `p09 recordsd` (`--dev` 또는 mTLS)
  - `127.0.0.1:8092` → `p01-device-simulator` (`bridge/server.ts`: `/v2/sim` + `/v1/nus` + 브라우저 보드 UI)

### 4.4 Mobile P02 (Phone) & Tablet P04 실기 연결

- **APK 빌드 & 격리 설치**: 반드시 `adb devices`로 대상 시리얼을 특정하여 `adb -s <SERIAL> install -r`만 수행한다(미인가 타 기기 접근 금지). P02(`products/p02-user-app/android/app/build.gradle`) 빌드 시 `NU54_P09_PUBLIC_ORIGIN`, `NU54_INSTALL_AUTHORITY_HEX` 환경변수를 정확히 주입한다.
- **엔드포인트 연결 방식**:
  - **USB 테더 (백업/유선)**: `adb -s <SERIAL> reverse tcp:8081 tcp:8081 && adb -s <SERIAL> reverse tcp:8090 tcp:8090 && adb -s <SERIAL> reverse tcp:8091 tcp:8091 && adb -s <SERIAL> reverse tcp:8092 tcp:8092` → 앱 내 기본 `127.0.0.1` / `10.0.2.2` 오버라이드 사용.
  - **Wi-Fi / LTE 무선 시연 (주 경로)**: `cloudflared` HTTPS/WSS URL(`https://ops...`, `wss://sim.../v2/sim`)을 앱 설정/`SimV2BridgeClient`에 주입하면 릴리스 `usesCleartextTraffic=false` 정책을 위반하지 않고 동작한다.

### 4.5 오늘 22:00 실물 보드 스왑-인 & 플래싱 안전 게이트

1. **24시간 타임락 해제 (체크포인트)**: `2026-12-04 02:55:00 KST` 이후(`readyAt=1796320500`) Sepolia `ChargeDeposit`(`0x5987...704b`)의 `setSpender(...)` 1건 트랜잭션을 실행해 `WonRedeem`을 공식 spender로 활성화한다.
2. **실물 보드 빌드·검증 게이트 (`fw.py`)**:
   - `NU54_INSTALL_AUTHORITY_HEX` 및 오프라인 `NU54_SIGNING_KEY` 검증 후:
   - `python3 -B products/p01-device-firmware/scripts/fw.py build --release --spending --approtect --security-counter=1`
   - `verify_board_release.py` 서명/매니페스트 확인 후 `fw.py flash` (J-Link/pyOCD 연결 시 실물 보드 1대만 단독 연결).
3. **실기 수동 인수 시험**: 물리 4-SW/4-LED 버튼(`SW4` 1s 등록창 `4e3501`, `SW1`/`SW2` 승인/거절, PIN 10회 잠금 `0x7fffffff`→`0x7ffffffe`, 전원 차단 `0x5575` 복구) 확인 후 Phone P02에서 `SimV2BridgeClient` dev 모드를 해제하고 BLE 실기 연결로 즉시 전환한다.

---

## 5. 서브에이전트 배타적 파일 소유권 매트릭스

모든 구현·검증 서브에이전트는 아래 **상호 배타적(Disjoint)** 파일 경로만 작성/수정할 수 있다. 타 에이전트 소유 파일 및 동결 파일 수정은 엄격히 금지한다.

| 서브에이전트 | 배타적 쓰기 소유 경로 (Create / Modify) | 핵심 책임 |
| :--- | :--- | :--- |
| **`sim_c_implementer`** | `products/p01-device-simulator/**` (단, `test/c_hal_unit.c`, `test/diff_parity.test.ts`, `test/bridge_e2e.test.ts`, `README.md` 제외 — 또는 `hal/`, `bridge/`, `sim_main.c`, `CMakeLists.txt`, `Makefile`) | 53개 `core/src/*.c` + `protocol/c/src/*.c` 직접 빌드 `nu54_fw_sim`, 5대 HAL 구현(`flash.bin` `0x5575`, 순수 C `RIPEMD-160`, `4e35<flags>` `H-05`/`H-06`), NDJSON IPC, `:8092` TS 브릿지(`/v2/sim`, `/v1/nus`, 브라우저 UI) 완성 |
| **`deploy_prep_engineer`** | `products/p05-operations-backoffice/web/vercel.json`, `scripts/demo/**` (`supabase-preflight.sh`, `pg-service-template.conf`, `cloudflared-demo.yml`, `start-demo-daemons.sh`, `deploy-check.sh`) | Supabase Session Pooler `:5432` 프리플라이트(비-비밀번호 `PGSERVICE` + `public` RLS 격리 SQL 템플릿), Vercel `/ops/` `vercel.json`, `cloudflared` 데모 스크립트, `WonRedeem setSpender` 실행 커맨드 준비 |
| **`testcase_doc_writer`** | `products/p01-device-simulator/test/**`, `products/p01-device-simulator/README.md`, `docs/design-v3/DEMO-RUNBOOK-AND-CHECKLIST.md` | C-HAL 단위 테스트(`c_hal_unit.c`), C-vs-TS 차분 패리티 테스트(`diff_parity.test.ts`), P02 `SimV2BridgeClient` + `/v1/nus` + 장애주입 E2E 스위트(`bridge_e2e.test.ts`), 22:00 스왑-인/09:00 데모 런북 작성 |
| **`sim_code_verifier`** | **읽기 전용(코드 수정 금지)** · 최종 검증 리포트 1개만 작성: [VERIFICATION-RESULTS-REPORT.md](../testing/VERIFICATION-RESULTS-REPORT.md) | Section 3의 V1~V5 전 계층 실제 실행(CMake `-Werror`, CTest, C-vs-TS 차분, Fault 6종, Chrome CDP `:9222`, PG15 Supabase dry-run, Vercel build, P02/P04/P05/P07/P09 통합) 및 Pass/Fail 증적 보고 |

> [!IMPORTANT]
> **전 에이전트 공통 금지 경로 (절대 수정 금지)**:
> - `products/p01-device-firmware/**`, `packages/device-sim/**`, `packages/protocol/**`
> - 기존 동결 SQL 마이그레이션(`p03 001..006`, `p05 001..132`, `p07 001..023`, `p08 001..002`, `p09 001..021`, `p10 001..013`)
> - 사용자 기존 편집 파일(`docs/content/series/README.md`, `docs/publish/**`, `.claude/`, `.impeccable/`)
> - 본 설계 문서(`docs/design-v3/SIMULATOR-AND-DEMO-ARCHITECTURE.md`)
