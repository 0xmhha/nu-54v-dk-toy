# 보드가 등록서를 들고 있는 소유자 등록: 설계

작성 2026-12-02. 상태: 설계. 코드는 바꾸지 않았다. 소유자 결정은 11장에 기록했다.

이 문서는 2026-12-02 소유자 결정 두 가지(A, 2)를 코드로 옮기기 전의 설계다. 관련 문서는 [대여 보드의 보안 영역 키 보관·초기화·소유자 대기 광고](board-secure-key-and-advertising.md), [화면 없는 결제용 하드월렛](spending-wallet.md), [지출 지갑 공통 규격](spending-wallet-wire.md), [행위자별 유즈케이스](spending-wallet-use-cases.md)의 S04, [P01 README](../../../../products/p01-device-firmware/README.md#install-and-enroll-a-runtime-board)다. 코드에서 가져온 사실에는 `파일:줄`을 붙였다. 줄 번호는 `main`의 `85ceaeb0` 기준이다. 빌드와 시험은 실행하지 않았다. 코드로 확인하지 못한 것은 "확인 안 됨"으로 적었다.

## 1. 배경, 목표, 하지 않는 것

### 배경

지금 앱은 보드를 찾기 전에 세 값을 사용자에게 입력받는다. "발급 등록서"(JSON), "기기 식별값", "발급 문서의 서버 공개키 지문"이다(`products/p02-user-app/src/wallet/WalletHome.tsx:1718-1730`). 찾기 버튼이 부르는 `scan()`은 BLE 검색보다 먼저 `importEnrollment(raw, board, pin)`을 부른다(`WalletHome.tsx:507`, 검색은 `:533`). 그래서 칸이 비어 있으면 검색을 시작하지도 못하고 오류로 끝난다. 보드가 SW4 창에 있어도 "찾지 못한다"는 신고(2026-12-02)의 원인이 이것이다.

등록서는 운영자가 휴대전화마다 만든다. 11월 22일 실기에서는 앱이 휴대전화 보호 키의 공개키를 보여 주고, 시험 CA가 그 키로 owner 인증서와 등록서를 발급했다([runtime-acceptance.md](../screens/runtime-acceptance.md)의 "실물 보드 설치와 휴대전화 owner 등록"). 운영자 허가(grant)의 정책에는 등록할 휴대전화의 지문 `owner`가 들어 있고(`products/p01-device-firmware/scripts/enroll_board.py:253`), 보드는 소유자가 없는 동안 그 휴대전화만 들여보낸다(`core/src/nu54_owner.c:31-37`, `app/src/device_pilot.c:1849-1855`). 설계서 W04는 "기기 지문과 페어링 코드 대조"를, 유즈케이스 S04는 "앱에서 '보드 연결 시작' → SW4 길게 → PIN 두 번"을 말한다. 이 차이는 [conformance-demo.md](../screens/conformance-demo.md)의 W04 행에 남아 있다.

### 소유자 결정 (2026-12-02)

- **A. 보드가 등록서를 들고 있다.** 운영자가 허가를 넣을 때 보드가 등록서를 저장하고, 허가와 함께 모든 공장 초기화 경로에서 지운다. 등록서는 보드 신원과 세대에 묶인다. 보드는 소유자 연결에서 등록서를 앱에 준다. 앱은 앱 릴리스에 들어 있는 운영자 공개키로 서명을 확인하고(사용자 입력 없음), 등록서 안의 보드 신원·지문을 보드의 신원 증명과 견주고, 세대를 보드 상태와 견준다. 정상 흐름에는 입력 칸이 남지 않는다.
- **2. 허가는 휴대전화를 지정하지 않는다.** 소유자가 없는 보드에서는 SW4 창 안에 연결해 소유자의 SW1 누름과 새 PIN 두 번을 받은 첫 휴대전화가 소유자가 된다. 받아들인 위험: 보드를 가진 사람은 누구든 등록할 수 있다. 지키는 것은 SW1의 물리적 누름이다. 나머지는 그대로다. 등록 뒤에는 그 휴대전화만 소유자 세션을 연다. 초기화는 소유자를 풀어 준다.
- **같은 날 추가 입력.** 앱은 입력 없이 먼저 검색하고, 보드 목록에서 고른 보드에게서 등록서를 읽는다. 버튼 이름 "개인 기기 찾기"를 "하드월렛 기기 찾기"(영어 "Find personal boards" → "Find hardware wallets")로 바꾼다(승인됨, 9장).

### 목표

1. 정상 등록 흐름에 입력 칸이 없다. 화면은 "보드 연결 시작" → SW4 → 목록에서 보드 선택 → SW1 → 보드에서 PIN 두 번이다.
2. 앱은 지금처럼 진짜 보드와 말하고 있음을 스스로 확인한다. 중간자(MITM)가 끼어들 수 없다.
3. 운영자는 휴대전화를 몰라도 허가를 만든다. `enroll_board.py`의 정책에서 `owner`가 빠진다.
4. 등록 뒤의 소유자 세션, 철회, 초기화, 분실 휴대전화 교체, 운영자 서명 초기화의 규칙은 바뀌지 않는다. 바뀌는 것은 "소유자가 없는 동안 누가 들어오는가"뿐이다.

### 하지 않는 것

- 보드에 화면을 붙이거나, 페어링 코드를 대조하는 단계를 만들지 않는다. 결정 2가 그 위험을 받아들였다.
- 운영자 허가를 넣는 절차(SW4 설치 창, 스테이션 TLS, 유선 지문)는 바꾸지 않는다. 바뀌는 것은 정책의 `owner` 한 칸이다.
- 결제(C2, 단말) 프로필의 인증서 규칙은 바꾸지 않는다.

---

## 2. 위협 모델

가정: 운영자는 선의로 행동하고, 등록 기관(authority) 키와 TLS CA 키는 저장소 밖에 있다(`enroll_board.py:54, :101`). 공격자는 BLE 범위 안에서 광고·연결·중계를 할 수 있고, 보드를 잠깐 손에 쥘 수도 있다. 공격자는 진짜 보드의 TLS 개인키(보드 안 `INSTALL_ID`)를 꺼낼 수 없다.

| 위협 | 지금 | 이 설계에서 | 남는 위험 |
|---|---|---|---|
| 등록 전 보드를 잃거나 도난당함 | 허가에 적힌 휴대전화만 등록할 수 있어 훔친 사람은 등록하지 못한다 | 훔친 사람이 SW4·SW1을 누르고 자기 휴대전화로 등록할 수 있다(결정 2가 받아들인 위험) | 하드웨어와 남은 허가 기간(최장 31일, `NU54_INSTALL_MAX_LEASE`)을 잃는다. 등록 전 보드에는 지갑 키가 없어 잔액 손실은 없다(지갑 키는 소유자 등록 때 생긴다, `app/src/device_spending.c:181-186`). 운영자는 다음 허가를 내주지 않을 수 있다 |
| 가짜 보드 | 앱이 사용자가 입력한 지문으로 TLS 상대를 고정한다 | 가짜 보드는 등록 기관이 서명한 등록서를 만들 수 없다. 진짜 보드의 등록서를 되풀이해 보내도 그 등록서의 보드 키로 TLS를 마칠 수 없다. 앱은 TLS 상대의 인증서가 등록서 안의 보드 인증서와 바이트까지 같아야 진행한다(5장) | 없음 |
| 초기화 뒤 옛 등록서의 재사용 | 해당 없음(등록서는 휴대전화에 있다) | 초기화는 허가와 등록서를 함께 지운다(`device_spending_erase` → `device_install_forget`, `device_spending.c:163`, `device_install.c:275-285`). 허가가 없는 보드는 TLS를 시작하지 않는다. 앱은 등록서의 세대가 "지금 세대 + 1"(소유자 없음) 또는 "지금 세대"(소유자 있음)인지 다시 본다. 보드가 저장된 허가를 되살릴 때 쓰는 규칙과 같다(`core/src/nu54_install.c`의 `nu54_install_generation_current`) | 없음 |
| SW4 창 안의 중간자 | 앱이 보드를, 보드가 휴대전화를 각각 고정 지문으로 인증한다 | 앱 → 보드 방향은 그대로 막힌다(위 "가짜 보드"). 보드 → 휴대전화 방향은 소유자가 없는 동안 고정하지 않으므로, 중간자는 "중계"만 할 수 있고 세션 내용을 읽거나 바꾸지 못한다. TLS 1.3 상호 인증에서 휴대전화의 키 소유는 CertificateVerify가, 등록 대상 키의 소유는 등록 증명(`0x02`)의 서명이 각각 증명한다(`nu54_owner.c:126-145`) | 중계 공격으로 사용자를 **다른 진짜 보드**에 등록시키는 경우(아래 "보드 바꿔치기") |
| 두 번째 휴대전화의 경쟁 | 허가에 적힌 휴대전화만 들어온다 | 보드는 등록 진행을 한 번에 하나만 갖는다(`enrollment.issued`이면 새 시작을 거절, `nu54_owner.c:63`). 등록 진행은 그 TLS 세션의 epoch와 상대 키에 묶인다(`nu54_owner.c:117-124`). 먼저 시작한 휴대전화가 SW1을 받는다. 새로 넣는 규칙: 등록 시작은 SW4 창이 열려 있는 동안 연 세션에서만 받는다(4장) | 사용자가 연 120초 창 안에 근처의 다른 휴대전화가 먼저 시작하면, 사용자의 SW1과 PIN이 그 휴대전화를 소유자로 만든다. 사용자의 앱은 "다른 휴대전화가 먼저 연결했거나 등록했습니다"를 보여 준다(6장). 되돌리는 길은 운영자 서명 초기화다(SW3 창의 다른 휴대전화 경로, [board-secure-key 6장](board-secure-key-and-advertising.md#6-반납-때의-초기화)) |
| 보드 바꿔치기(중계) | 같은 위험이 있다. 사용자가 입력한 지문이 진짜 보드 Y의 것이면 막을 수 없다 | 공격자가 손에 든 진짜 보드 Y의 BLE를 사용자 휴대전화에 중계하고 Y의 SW4·SW1을 직접 누르면, 사용자 휴대전화가 Y의 소유자가 된다 | 사용자가 Y에 입금하기 전에 알아차리게 하는 장치가 필요하다. 이 설계는 등록 화면과 완료 화면에 보드 ID 뒤 6자리를 보이고, 보드 뒷면 라벨과 같은지 보라고 안내한다(입력은 없다). 11장 질문 2 |

---

## 3. 등록서와 휴대전화 인증서

### 3.1 등록서는 저장된 운영자 허가 그 자체다

결정: **새 문서를 만들지 않고, 보드가 이미 저장하는 운영자 허가 묶음(`N54Q`/`N54P`)을 등록서로 쓴다.**

근거:

1. `사실` 허가는 이미 등록 기관 키로 서명되어 있고(`enroll_board.py:272`), 보드 TLS 공개키(`identity`, 65바이트), 보드 인증서 DER, TLS CA 인증서 DER, `payer_generation`, `not_after`를 담는다(`core/src/nu54_install.c:60-110`, 묶음 머리는 `core/include/nu54_install.h:12`의 `NU54_INSTALL_HEADER_SIZE`). 결정 A가 요구하는 "보드 신원과 세대에 묶인 운영자 서명 문서"가 이미 이것이다.
2. `사실` 결제용 프로필은 허가를 보호 저장소에 저장하고(`device_install.c:247-256`의 `grant_store`), 세 초기화 경로가 모두 지운다(`device_spending.c:156-168`, [board-secure-key 7장](board-secure-key-and-advertising.md#7-운영자-허가를-재시작-뒤에도-유지하기)). 결정 A의 "허가와 함께 저장·삭제"가 추가 코드 없이 성립한다.
3. `사실 기반 의견` 별도 문서를 만들면 저장 항목(현재 남은 ITS 자리 5개, board-secure-key 3장), 운영 도구의 두 번째 서명, 둘이 어긋날 때의 규칙이 늘어난다.

단점: 허가에는 가맹점 ID, 단말 지문, 표시·복구 키, 한도, 지급자 주소가 들어 있다. 보드는 이 묶음을 소유자 연결(TLS 안)에서만 준다. 소유자가 없는 동안에는 연결한 누구든 받을 수 있다. 이 값들은 비밀이 아니지만 보드를 매장과 지급자 주소에 잇는다. 11장 질문 3.

등록서에 `device`(상태 응답의 보드 식별값, `SHA-256(vault identity)`)는 들어 있지 않다(`device_install.c:325-334`에서 offer에는 있지만 허가는 offer의 4~121바이트만 복사한다, `enroll_board.py:268`). 앱은 `device`를 TLS로 인증된 보드의 상태 응답(`0x03`)에서 받는다. 진짜 보드가 인증된 채널로 말하는 자기 식별값이므로 따로 서명받을 필요가 없다. 운영자는 허가를 만들 때 offer의 보드 서명으로 `device`와 보드 키의 묶음을 이미 확인했다(`enroll_board.py:73-77`).

### 3.2 앱이 등록서를 확인하는 순서

1. 앱 릴리스에 등록 기관 공개키(P-256 점, 65바이트)를 넣는다. 펌웨어의 `CONFIG_NU54_INSTALL_AUTHORITY_HEX`(`device_install.c:58`)와 같은 값이고 `enroll_board.py authority-pin`이 출력한다. 시험 빌드와 상용 빌드는 다른 값을 쓴다. 회전에 대비해 목록(최대 2개)으로 둔다.
2. 서명: 묶음 끝 64바이트(R‖S)가 앞부분의 SHA-256에 대한 그 키의 서명인지 본다.
3. 형식: `N54Q`(상용 시험망)이고 `payer_role`이 1(소유자)이며 `not_after`가 앱 시각보다 뒤다.
4. 보드: TLS 상대의 leaf 인증서 DER이 묶음 안의 보드 인증서 DER과 같고, `SHA-256(SPKI(identity))`가 TLS 상대의 공개키 지문과 같다.
5. 세대: 상태 응답의 세대를 `g`라 할 때, 소유자가 없으면 `payer_generation == g + 1`, 소유자가 있으면 `== g`.
6. 통과하면 앱은 지금의 `Enrollment` 형태 `{version: 2, device, boardSPKI, ca, certificateChain}`(`ownerWire.ts:22-28`)를 만들어 저장한다. `ca`와 `boardSPKI`는 등록서에서, `device`는 상태 응답에서, `certificateChain`은 3.3의 휴대전화 인증서다. 이후의 연결은 지금과 같은 고정 지문 TLS를 쓴다.

### 3.3 휴대전화 인증서: 자기 서명

허가가 휴대전화를 지정하지 않으면 운영자 CA가 휴대전화 인증서를 미리 발급할 이유도 사라진다. 두 가지를 견줬다.

| | 가. 휴대전화 인증서도 운영자 CA가 발급(온라인) | 나. 휴대전화가 자기 서명한 owner 인증서(결정) |
|---|---|---|
| 필요한 것 | 휴대전화마다 CA에 공개키를 보내 인증서를 받는 온라인 발급 서비스와 통신망 | 앱이 휴대전화 보호 키로 고정 양식의 인증서를 만든다 |
| CA 키의 위치 | 온라인. 같은 CA가 보드 인증서도 서명하므로(README "Owner and terminal client certificates use the same TLS CA") 이 키가 새면 가짜 보드를 만들 수 있다 | 오프라인 그대로 |
| 보안상 얻는 것 | 발급 서비스가 누구에게나 발급한다면 없다. 보드를 쥔 사람이 등록할 수 있다는 결정 2와 같은 결과다 | 없음과 같다. 휴대전화가 누구인지는 SW1과 PIN을 거친 등록이 정하고, 그 뒤 보드가 그 키의 지문을 고정한다(`nu54_vault_rebind`) |
| 단점 | 서버, 계정 인증, 통신망 의존이 새로 생긴다 | 보드가 관리 프로필에서 CA를 거치지 않은 인증서를 받아야 한다(4.2). 휴대전화 인증서의 유효 기간은 의미가 없어진다 |

결정: **나.** 근거:

1. `사실 기반 의견` 결정 2 이후 휴대전화 인증서가 증명하는 것은 "이 키를 가졌다"뿐이다. TLS 1.3 CertificateVerify가 이것을 증명한다. CA 서명은 아무것도 더하지 않는다.
2. `사실` 보드는 등록 뒤 휴대전화를 CA가 아니라 지문으로 고정한다(`device_tls_v2.c:154-155`의 `peer_pin`, 기대값은 `vault->record.owner`).
3. `의견` 온라인 CA는 보드 인증서를 서명하는 키를 노출시킨다. 앱이 보드를 확인하는 근거가 약해진다.

MITM 저항은 앱 → 보드 방향에서 유지된다. 앱은 등록 기관이 서명한 등록서로 보드를 확인하고, 그 보드 키로 TLS를 마친 상대하고만 말한다(3.2의 4단계).

인증서 양식(고정): X.509 v3, 발급자 = 주체 = `CN=NU54 owner`, 공개키는 휴대전화 보호 키(P-256), URI SAN 하나 `urn:nu54:role:owner`, 키 용도 digitalSignature, EKU clientAuth, 유효 기간 2025-01-01T00:00:00Z ~ 2099-12-31T23:59:59Z, 일련번호는 공개키 SHA-256의 앞 16바이트(최상위 비트 0). 유효 기간을 넓게 잡는 이유: 보드의 시계는 꺼져 있던 시간만큼 늦고, "아직 유효하지 않은" owner 인증서는 시계 명령만 받는 세션이 된다(`device_pilot.c:1805-1813`). 기간에는 보안상 뜻이 없으므로 보드 시계와 다툴 일을 없앤다.

네이티브 쪽은 범용 서명 함수를 열지 않는다. 지금 `signChallenge`는 130바이트 등록 challenge만 서명한다(iOS `OwnerWallet.mm:248-250`). 새 함수 `ownerCertificate()`는 위 양식의 TBS를 네이티브가 직접 만들고 그것만 서명해 DER를 돌려준다. 바뀔 수 있는 칸이 공개키뿐이므로 서명 오라클이 되지 않는다.

---

## 4. 펌웨어 변경

### 4.1 새 요청 `0x86` 등록서 읽기

빈 번호 확인: 관리 요청은 1~8, 12, 16, 21~29, 31~35, `0x70`~`0x85`, `0x8a`를 쓴다(`device_pilot.c:172-179`, `core/include/nu54_spending.h:8-21`, `nu54_install.h:111`, `nu54_order.h:56`, `nu54_firmware_power.h:8`, `nu54_running_firmware.h:8`, `nu54_owner_idle.h:8`, 렌탈 `0x74`). `0x86`~`0x89`, `0x8b` 이후는 비어 있다. 열려 있는 다른 브랜치가 같은 번호를 잡았는지는 확인 안 됨.

| 항목 | 값 |
|---|---|
| 요청 | `0x86` 한 바이트. 요청 만료는 `NU54_PILOT_BRIEF_SECONDS` 안 |
| 답 | `0x86`, 길이(2, big-endian), 저장된 허가 묶음 그대로(최대 `NU54_INSTALL_BUNDLE_MAX` = 1600). 최대 1603바이트로 v2 본문 한도 2048 안이다(`packages/protocol/c/include/nu54_transport_v2.h:14`) |
| 받는 조건 | 관리 프로필, 복구 창 밖, 허가가 살아 있음. 소유자가 있으면 그 소유자만, 없으면 세션을 연 누구나 |
| 거절 | 위 조건이 아니면 지금의 모르는 요청처럼 `-1`(세션 종료) |
| 저장 | 새 저장 항목 없음. RAM의 허가를 쓰거나 `grant_read`로 읽는다. 결제용 외 프로필은 허가를 RAM에만 둔다(board-secure-key 7장). 그 프로필에서도 같은 요청이 RAM의 허가를 준다 |

상태 응답(`0x03`, 77바이트)은 바꾸지 않는다. 바이트 4에 "등록서를 준다" 비트를 더하면 지금 앱의 `readStatus`가 `payload[4] > 3`을 거절하므로(`ownerWire.ts:57`) 기존 앱이 깨진다. 새 앱은 `0x86`을 보내 보고, 예전 펌웨어는 이 휴대전화와의 TLS부터 거절하므로(4.2) 그 실패가 곧 신호다.

### 4.2 소유자가 없는 동안의 세션: 휴대전화를 고정하지 않는다

| 지금 | 바꾼 뒤 |
|---|---|
| `nu54_owner_session_pin`: 소유자가 없으면(새 보드, 초기화된 보드) 허가의 `owner`로 고정(`nu54_owner.c:31-37`) | 소유자가 없으면 `pin = NULL`(고정하지 않음)을 돌려준다. 철회만 된 보드(`REVOKED`이고 `RELEASED`가 아님)는 지금처럼 아무도 들이지 않는다 |
| 관리 프로필 TLS: `MBEDTLS_SSL_VERIFY_REQUIRED`, CA 체인 필수(`device_tls_v2.c:62-80`) | 관리 프로필만 `VERIFY_OPTIONAL`. `peer_pin`이 검증 결과를 직접 본다: 0(CA 체인 통과)이거나, `MBEDTLS_X509_BADCERT_NOT_TRUSTED` 하나만 있고 인증서가 정확히 한 장이며 자기 서명이 그 자신의 키로 검증될 때만 받는다. 역할 SAN `urn:nu54:role:owner`, P-256 검사는 그대로. 결제·복구 프로필은 `REQUIRED` 그대로 |
| `device_tls_v2_bind`는 기대 지문이 없으면 관리 프로필에서만 허용(`device_tls_v2.c:174`) | 같다. 이미 `expected_peer == NULL`을 관리 프로필에 허용한다 |

TLS 1.3에서 `VERIFY_OPTIONAL`이어도 클라이언트가 인증서를 보내면 CertificateVerify를 검사하는지는 mbedTLS 소스로 확인해야 한다(확인 안 됨). 4.6의 시험 "다른 키로 서명한 CertificateVerify는 실패"가 판정한다.

**소유자 없는 세션에서 열리는 요청.** 지금은 허가의 휴대전화만 들어오므로 "소유자 없는 세션"을 따로 막을 필요가 적었다. 이제 아무 휴대전화나 들어오므로 요청 처리기 전체를 다시 본다. 대부분은 이미 `vault->record.generation` 또는 `memcmp(vault->record.owner, link.peer_identity)`를 본다(예: `device_pilot.c:1173-1175`, `:1438`, `:1538`). 초기화와 철회는 `owner`를 0으로 지우므로(`core/src/nu54_vault.c:108`, `:122`) 이 비교는 소유자 없는 동안 누구에게도 맞지 않는다. 허용 목록을 코드에 하나 두고 시험한다.

| 소유자 없는 세션에서 받는 것 | 근거 |
|---|---|
| 상태 `0x03`, 등록서 `0x86` | 등록 전에 앱이 보드를 확인해야 한다 |
| 등록 시작 `0x01`(operation 1)과 증명 `0x02` | 등록 그 자체. SW1과 PIN이 지킨다 |
| 운영자 서명 초기화 `0x7d`, `0x7e`(초기화된 보드) | 운영자 서명과 SW1이 지킨다. 지금은 "허가에 적힌 휴대전화만"이던 것이 "누구나"가 된다 |
| 그 밖의 모든 요청 | 거절. 새 host 시험이 요청 번호 0~255를 돌며 확인한다 |

### 4.3 등록 시작의 규칙

`nu54_owner_begin`의 마지막 인자 `enrollment_peer`(허가의 휴대전화)를 없앤다. `REGISTER`의 조건 `memcmp(peer, enrollment_peer, 32)`가 빠지고 `peer == target`(세션의 키 = 등록할 키)만 남는다(`nu54_owner.c:74-76`). 표시·복구 키와 같은 키는 지금처럼 거절한다(`device_install_independent_peer`, `device_install.c:140-145`).

새 규칙: **등록 시작은 SW4 창이 열려 있는 동안 TLS를 마친 세션에서만 받는다.** 세션을 묶을 때 창이 열려 있었는지를 `link`와 함께 기록한다. 결정 2의 "SW4 창 안에 연결한 첫 휴대전화"를 그대로 옮긴 것이고, 초기화 뒤 3시간 동안 이어지는 대기 광고(board-secure-key 5장) 동안 근처의 아무 휴대전화나 등록을 시작해 두는 일을 막는다. 단점: SW4 창(120초)이 지난 뒤 연결한 앱은 SW4를 다시 눌러야 한다. 앱이 그렇게 안내한다.

SW1 대기, PIN 두 번, 세대 증가, 지갑 키 생성은 바꾸지 않는다(`device_pilot.c:1246-1255`, `nu54_owner_confirm`).

### 4.4 허가 형식

`owner` 칸(32바이트, 정책 오프셋 `raw + 49` 이후 `merchant` 다음, `nu54_install.c:100-113`)은 형식에 남긴다. 새 허가는 이 칸을 0으로 채운다. 펌웨어는:

- `!nonzero(decoded.owner, 32)` 거절을 없앤다(`nu54_install.c:122`). `owner == terminal` 거절은 `owner`가 0이 아닐 때만 본다(`:123`).
- 0이 아닌 `owner`(예전 허가)도 받아들이되 등록에는 쓰지 않는다. 결정 2의 "허가는 휴대전화를 지정하지 않는다"를 한 규칙으로 지킨다.
- `separate()`의 `memcmp(fingerprint, owner, 32)`(`device_install.c:130`)는 0과의 비교가 되어 사실상 효과가 없다. 그대로 둔다.

예전 펌웨어는 `owner`가 0인 새 허가를 거절한다(위 `:122`). 설치 도구는 "Board did not confirm the installation commit"으로 끝난다. 안전한 쪽의 실패다.

### 4.5 저장과 초기화

새 저장 항목은 없다. 등록서 = 저장된 허가이므로 결정 A의 저장·삭제 규칙은 board-secure-key 7장의 규칙 그대로다: 설치 때 저장(`grant_store`), `floor`가 확정, 세 초기화 경로의 `device_install_forget`, 되살릴 때의 세대 규칙. 바뀌는 것은 4.1의 읽기뿐이다.

### 4.6 크기

추정이다(빌드하지 않았다). `0x86` 처리기 약 120 B, 관리 프로필의 검증 결과 판정과 자기 서명 확인 약 200~300 B(`mbedtls_x509_crt_verify`는 이미 링크되어 있다고 보지만 확인 안 됨), SW4 창 기록 약 40 B, 소유자 없는 세션의 허용 목록 약 80 B, `enrollment_peer` 제거 약 -40 B. 합계 **플래시 +400~+600 B, RAM +8 B 안팎**. 구현 PR에서 세 프로필(기본, 보안 영역, `--standby`)을 빌드해 실제 값을 board-secure-key 3장의 표 형식으로 적는다.

---

## 5. 운영 도구 변경 (`enroll_board.py`)

| 지금 | 바꾼 뒤 |
|---|---|
| `issue`의 정책 JSON에 `owner`(32바이트 hex) 필수(`enroll_board.py:253`) | `owner`를 받지 않는다. 있으면 "the grant no longer names a phone" 오류. 묶음에는 0 32바이트를 쓴다 |
| `wired-pins`가 `device`, `boardSPKI` QR(`nu54://commissioning/v1/...`)을 만든다 | 운영자의 설치 기록 대조용으로 남긴다. 앱 사용자에게 주는 절차에서는 뺀다 |
| 휴대전화마다 owner 인증서·등록서 발급(시험 CA, 저장소 밖 절차) | 없어진다 |
| README "First enrollment"의 "the phone's fingerprint as `owner`" | "the grant names no phone" 로 고친다 |

`issue-hd`, `operator-reset`, `issue-reclaim`은 바꾸지 않는다.

---

## 6. 앱 흐름

### 화면

1. **보드 연결 시작**(W03/W04). 안내: "보드의 SW4를 길게 누르세요. 그다음 아래 버튼을 누르세요." 버튼 **하드월렛 기기 찾기**. 입력 칸 없음.
2. **검색.** `scan()`은 먼저 BLE 권한과 검색만 한다. `importEnrollment`를 부르지 않는다. 6초 검색 뒤 목록.
3. **보드 선택 → 확인.** 고정하지 않은 TLS로 연결 → 상태(`0x03`) → 등록서(`0x86`) → 3.2의 확인. 통과하면 "운영자가 발급한 진짜 보드입니다. 보드 ID 끝자리 `a1b2c3`"을 보인다. 실패하면 이유별 문구: 허가 없음("운영자가 보드를 아직 준비하지 않았습니다"), 서명 불일치("이 보드는 이 앱이 아는 운영자가 발급하지 않았습니다"), 세대 불일치, 예전 펌웨어(TLS 거절: "보드 펌웨어를 업데이트해야 합니다").
4. **등록 시작.** 확인한 `Enrollment`를 저장한 뒤(지금처럼 변경 요청 전에 저장, `WalletHome.tsx:510-521`) `register()`(`ownerSession.ts:1328-1335`). 보드가 SW1을 기다린다. 안내: "보드의 LED가 깜박이면 SW1을 누르세요."
5. **PIN 두 번**(보드 버튼). 지금과 같다.
6. **완료.** 세대 1(또는 초기화 뒤 다음 세대), 보드 ID 끝자리를 다시 보인다.

이미 소유자가 있는 보드를 고르면 상태의 `owner`가 이 휴대전화와 다르므로 "다른 휴대전화에 등록된 보드입니다"를 보이고 멈춘다. 앞선 세션이 SW4 창 밖에서 열렸으면 보드가 등록 시작을 거절하고, 앱은 "SW4를 다시 길게 누르고 다시 찾으세요"를 보인다.

### 코드

| 파일 | 변경 |
|---|---|
| `src/wallet/ownerWire.ts` | `boardDocumentOperation = 0x86`, `readBoardDocument(payload, authorities, peer, status, now)`(3.2의 1~5), `enrollmentFromDocument(...)`. `importEnrollment`와 `readCommissioningQr`는 숨은 시험 경로에서만 쓰도록 남긴다(아래) |
| `src/wallet/ownerSession.ts` | 고정하지 않은 연결 모드: `startTls`에 빈 지문을 주면 네이티브가 상대 leaf DER과 지문을 알려 준다. 그 뒤 `0x86`을 읽어 확인하기 전에는 등록서·상태 외의 요청을 보내지 않는다 |
| `src/wallet/WalletHome.tsx` | `scan()`에서 `importEnrollment` 제거, 선택 뒤 확인 단계. W04의 세 입력 칸 제거. W06(분실 휴대전화 교체·복구)의 같은 세 칸(`:1718-1730`)도 같은 방식으로 바꾼다(11장 질문 1) |
| 네이티브(Android `OwnerTls.kt`, `OwnerWalletModule.kt`; iOS `OwnerWallet.mm`) | 빈 지문 모드: 서버 인증서를 CA로 검증하지 않고 leaf DER과 지문을 JS에 돌려준다. JS는 3.2의 확인을 마치기 전에 상태·등록서 외의 요청을 보내지 않는다. `ownerCertificate()` 추가(3.3) |
| 앱 설정 | 등록 기관 공개키 목록(빌드 채널별) |
| `boardSteps` | "보드 확인" 단계 문구 추가 |

숨은 경로: `importEnrollment`를 쓰는 기존 시험(`test/App.test.tsx:78-79`)과 iOS 등록 픽스처(`scripts/ios/w0406-smoke/fixture/Registration.mm`, `run-registration.sh`)가 있다. 화면에서는 칸을 없애고, 함수와 시험용 QA 빌드 진입점(`OwnerRegistrationQA.h`)만 남긴다. 구현 PR에서 이 시험들이 새 흐름으로 옮겨지면 함수도 지운다.

---

## 7. 이전(migration)

| 보드 상태 | 펌웨어를 올리지 않음 | 새 펌웨어 |
|---|---|---|
| 소유자 있음(예전 CA 발급 휴대전화 인증서) | 지금 그대로. 새 앱은 저장된 `Enrollment`로 연결한다 | 그대로. CA 체인이 통과하는 인증서도 받으므로 예전 휴대전화가 계속 들어온다. 소유자 고정 지문은 바뀌지 않는다 |
| 소유자 없음, 예전 허가(`owner` 지정) | 그 휴대전화만 등록할 수 있다. 새 앱의 자기 서명 인증서는 CA 체인을 통과하지 못해 TLS가 실패한다. 새 앱은 "펌웨어 업데이트 필요"를 보인다 | 허가의 `owner`를 무시하고 SW4 창 안의 첫 휴대전화를 받는다 |
| 새 허가(`owner` = 0)를 예전 펌웨어에 설치 | 설치가 거절된다(4.4) | 해당 없음 |

순서: 펌웨어 먼저, 그다음 운영 도구, 그다음 앱. 예전 앱(입력 칸)은 새 펌웨어의 소유자 없는 보드에 CA 발급 인증서로 연결할 수 있지만 `0x86`을 쓰지 않으므로 지금과 같이 사용자가 등록서를 입력해야 한다. 이미 출고한 시험 보드 수와 그 상태는 확인 안 됨.

---

## 8. 시험 계획

| 층 | 시험 | 통과 기준 |
|---|---|---|
| 펌웨어 host (`test_owner.c`) | 소유자 없는 보드에서 아무 키나 `REGISTER` 시작 가능, `peer != target` 거절, 진행 중 두 번째 시작 거절, 철회만 된 보드는 아무도 못 들어옴, 초기화 뒤 다시 누구나 | 모든 assert 통과 |
| 펌웨어 host (`test_mbedtls_peer.c`) | 관리 프로필: CA 발급 owner 통과, 자기 서명 owner 통과, 자기 서명이지만 역할 없음·역할 terminal·두 장 체인·자기 서명 불일치·CertificateVerify 키 불일치 거절. 결제 프로필: 자기 서명 거절 | 각 경우 기대대로 |
| 펌웨어 host (새) | 소유자 없는 세션에서 요청 0~255 중 허용 목록 외 전부 거절. SW4 창 밖에서 연 세션의 등록 시작 거절 | 허용 4종 외 0건 |
| 펌웨어 host (`test_install*.c`) | `owner` 0 허가 수락, 예전 0 아닌 `owner` 허가 수락, `0x86` 답이 저장된 묶음과 바이트까지 같음, 초기화 뒤 `0x86` 없음(허가 없음) | 통과 |
| 운영 도구 (`test_runtime_enrollment.py`) | 정책에 `owner`가 있으면 거절, 묶음의 `owner` 칸이 0 | 통과 |
| 앱 (Jest) | `readBoardDocument`: 정상, 서명 위조, 다른 기관 키, 보드 인증서 불일치, 지문 불일치, 세대 ±1, 만료, `N54P`, `payer_role` 2 각각 거절. `scan()`이 입력 없이 `Ble.scanOwner`를 부른다(신고된 결함의 회귀 시험) | 통과 |
| 앱 + 시뮬레이터 보드 | `scripts/simulate_user_app_mock_board.py`에 `0x86`을 더해 W04 전체 흐름 | 화면 6단계 통과 |
| 실기 (발표 뒤, 별도 승인) | 키오스크 외 보드 1대, Android 실기 1대: SW4 → 찾기 → 확인 → SW1 → PIN×2 → 세대 1. 다른 휴대전화 동시 시도 1회 | 첫 휴대전화만 소유자 |

---

## 9. 바뀔 기존 시험 줄 (승인 필요)

시험 기대값을 바꾸는 줄이다. 구현 PR에서 줄마다 바꾸기 전·후를 남긴다.

### 9.1 버튼 이름 변경 (2026-12-02 사용자 승인)

"개인 기기 찾기" → "하드월렛 기기 찾기", "Find personal boards" → "Find hardware wallets". 이름만 바꾼다. `git grep -n "개인 기기 찾기\|Find personal boards"`로 64줄, 22개 파일이다(앱 소스 14줄, 시험·스크립트 50줄).

| 파일 | 줄 수 |
|---|---|
| `products/p02-user-app/src/wallet/WalletHome.tsx` | 7 |
| `src/wallet/ChainWalletScreen.tsx` 3, `Bip48WalletScreen.tsx` 1, `WalletCustomNetworkScreen.tsx` 1, `WalletReadProfilesScreen.tsx` 1, `walletEnglish.ts` 1 | 7 |
| `test/w04W06OwnerUi.test.tsx` 10, `boardReset.test.tsx` 4, `evmWalletUi.test.tsx`·`setupRoutes.test.tsx`·`w15AllowanceUi.test.tsx`·`w28EvmResumeUi.test.tsx`·`walletHomeWon.test.tsx` 각 1 | 19 |
| `test/dapp-browser/WalletSendNative.swift` 8, `WalletConnectNative.swift` 1, `WalletReceiveNative.swift` 1, `w17AndroidDocuments.py` 1 | 11 |
| `scripts/ios/w0406-smoke/SceneSmoke.swift` 15, `scripts/android/w04-smoke/permissions.py` 2 | 17 |
| `scripts/simulate_user_app_walk.py`, `_entrance_walk.py`, `_mock_board.py` 각 1 | 3 |

구현할 때 바꾼 줄마다 전·후를 [traveller-services.md](../traveller-services.md) 9장 1번에 "2026-12-02 사용자 승인"으로 적는다.

### 9.2 등록 방식 변경으로 바뀔 줄 (승인 대기)

| 파일 | 줄 | 바뀌는 이유 |
|---|---|---|
| `products/p01-device-firmware/test/test_owner.c` | 99, 160-161, 187, 200, 205, 208, 213, 216, 218, 220, 222, 225 | `nu54_owner_begin`의 인자 제거, `nu54_owner_session_pin`이 소유자 없을 때 `NULL` |
| `test/owner_core_host_bridge.c` | 28 | 같은 인자 제거 |
| `test/owner_registration_host.c` | 681 | 같은 인자 제거 |
| `test/test_clock_sync.c` | 269 외 `grant_phone`·`policy.owner` 4줄 | 세션 고정 규칙 |
| `test/test_pilot_session.c` | `policy.owner`를 쓰는 3줄 | 소유자 없는 세션의 고정 없음 |
| `test/test_mbedtls_peer.c` | 133-151 부근 | 관리 프로필 `VERIFY_OPTIONAL`과 자기 서명 경우 추가 |
| `test/test_runtime_enrollment.py` | 90 | 정책의 `owner` 제거 |
| `test/test_operator_reset.py`, `test/run_bip48_node.py`, `test/run_wallet_chain_nodes.py`, `scripts/make_pilot_fixture.ts`, `scripts/wallet_chain_lab.py` | 정책 `"owner"` 각 1~3줄 | 정책 형식 |
| `products/p02-user-app/test/App.test.tsx` | 9, 78-79 | `importEnrollment`가 숨은 경로로 바뀜 |
| `products/p02-user-app/test/w04W06OwnerUi.test.tsx` | 입력 칸 testID 1줄과 등록 흐름 단언 | 칸 제거 |
| `scripts/ios/w0406-smoke/SceneSmoke.swift`, `run-registration.sh`, `run-policy.sh`, `fixture/Registration.mm` | 등록서 칸 2+9+2+2줄 | 칸 제거 |
| `scripts/android/w04-smoke/permissions.py` | 등록서 칸 2줄 | 칸 제거 |
| `scripts/android/w10-smoke/isolated.py`, `scripts/ios/scene-smoke/fixtures/travel_board_owner.sh` | 정책 `"owner"` | 정책 형식 |

줄 수는 이 문서를 쓸 때 `git grep`으로 센 값이다. 구현 중 더 나오면 같은 표에 더한다.

---

## 10. 예상 변경량

추정이다. 줄 수는 시험 제외 순증가.

| 제품 | 파일 | 추정 |
|---|---|---|
| P01 펌웨어 | `core/src/nu54_owner.c`·`.h`(인자 제거, 고정 규칙), `core/src/nu54_install.c`(0 `owner` 허용), `app/src/device_tls_v2.c`(관리 프로필 검증), `app/src/device_pilot.c`(`0x86`, 허용 목록, SW4 창 기록), `app/src/device_install.c`(묶음 읽기 접근자) | 약 120~180줄, 플래시 +400~600 B |
| P01 운영 도구 | `scripts/enroll_board.py`, README 두 절 | 약 10줄 |
| P02 앱 | `ownerWire.ts`, `ownerSession.ts`, `WalletHome.tsx`, `boardSteps.ts`, 앱 설정, Android `OwnerTls.kt`·`OwnerWalletModule.kt`, iOS `OwnerWallet.mm`, `NativeOwnerWallet.ts` | TS 약 200줄(칸 제거로 약 -60줄), 네이티브 각 약 80~120줄(인증서 양식 포함) |
| 문서 | `spending-wallet-wire.md`(`0x86`), `board-secure-key-and-advertising.md` 6장 표의 "허가에 소유자로 적힌 휴대전화", `conformance-demo.md` W04, `spending-wallet-use-cases.md` S04 | 문단 단위 |
| 시험 | 8장, 9장 | 새 시험 약 300줄, 기존 줄 변경은 9장 |

---

## 11. 소유자 결정 (2026-12-02)

설계 제안 뒤 소유자가 정했다. 아래 네 가지는 확정이다.

1. **W06(분실 휴대전화 교체·지갑 복구)의 세 입력 칸도 없앤다.** 원래 보드와 새 보드의 등록서를 같은 `0x86`으로 읽는다. 6장의 W06 행이 이 결정을 따른다.
2. **보드 ID 끝 6자리(hex)를 보이고 보드 라벨과 견주라고 안내한다.** 입력이나 확인 버튼은 없다. 출고·운영 절차 문서(P01 README의 설치 절차와 반납 창구 절차)에 "보드에 ID 끝 6자리 라벨을 붙인다" 단계를 더한다.
3. **소유자가 없는 동안 `0x86`은 허가 묶음 전체를 준다.** 3.1의 단점(가맹점 ID, 지급자 주소 노출)을 받아들인다.
4. **등록 시작은 SW4 창 안에서 연 세션에서만 받는다(4.3).**

기존 시험 줄: 이미 승인된 버튼 이름 변경(64줄) 말고는 구현을 먼저 하고, 바꿔야 하는 줄을 바꾸기 전·후와 함께 보고한 뒤 승인을 받아 바꾼다(9.2장).

---

## 12. 구현 진행과 구현 뒤 확인할 것

구현은 단계마다 멈추고 소유자 검토를 받는다. 이 장은 진행 상태와, 구현이 끝난 뒤 반드시 확인할 것을 한곳에 모은다. 항목을 끝내면 날짜와 근거(커밋, 시험 출력)를 적고 지우지 않는다.

### 12.1 단계

| 단계 | 내용 | 상태 |
|---|---|---|
| 1 | 관리 route의 자기 서명 휴대전화 인증서 수용과 그 안전성 시험 | 끝남(2026-12-02). 브랜치 `feat/board-held-enrollment` 커밋 `7276f5e3`, push 전 |
| 2 | 펌웨어: `0x86` 등록서 읽기, 허가에서 휴대전화 칸 제거, 소유자 없는 세션 허용 목록, SW4 창 제한 | 끝남(2026-12-02). 커밋 `c2d1d854`, `277a0c70`, 승인된 기존 시험 줄 `f70c92ef`, 기록 `2e43b58a`, push 전. 펌웨어 host 시험 64/64, `test_mbedtls_peer.sh` 통과 |
| 2a | SW3 복구 세션에서도 `0x86`을 준다(분실 휴대전화 교체 W06, 2026-12-02 결정 A) | 끝남(2026-12-02). 커밋 `687a3f97`, push 전. 지출 요청은 복구 세션에서 계속 거절(12.5의 6번) |
| 3 | 운영 도구: `enroll_board.py` 정책에서 `owner` 제거 | 끝남(2026-12-02). 커밋 `6eec7973`, 승인된 기존 시험 4줄 `a8e9f209`, 기록 `7bcf3825`, push 전. 펌웨어 `make test` 끝까지 통과(ctest 65/65와 Python 시험들) |
| 4 | 앱: 입력 칸 제거(W04, W06), 입력 없이 먼저 검색, `0x86` 읽기와 확인, 보드 ID 끝 6자리 안내, 버튼 이름 "하드월렛 기기 찾기", 자기 서명 휴대전화 인증서 | 대기 |
| 5 | 문서와 절차: wire 문서, S04·W04, P01 README 설치·반납 절차에 라벨 단계 | 대기 |
| 6 | 실기: 보드 1대와 Android 휴대전화 1대로 등록 흐름 | 대기, 보드 쓰기는 별도 승인 |

### 12.2 결정

- **대여 보드(payer_role 2, W10)도 허가의 휴대전화에 고정하지 않는다(A, 2026-12-02 결정).** 소유자가 없는 동안의 세션 고정 해제는 프로필을 가리지 않는 지금 동작 그대로다. 코드 변경 없음.
- **SW3 복구 세션에 자기 서명 휴대전화를 받는다(A, 2026-12-02 결정).** 이 세션은 휴대전화를 고정하지 않고 묶인다(`device_pilot.c` 복구 창). SW3를 누를 수 있는 사람이 상태(3)와 보드 계정 주소(7)를 읽을 수 있는 것을 받아들였다. 분실 교체는 독립 복구 키가, 운영자 초기화는 운영자 서명과 SW1이 계속 지킨다.

### 12.3 1단계에서 찾아 고친 약점 (회귀 감시)

1. `NOT_TRUSTED` 표시는 "부모 CA 없음"과 "CA 서명 틀림"을 구별하지 않고, mbedTLS는 자기 서명의 서명을 검사하지 않는다. 보드가 `self_signed()`에서 직접 검증한다.
2. `VERIFY_OPTIONAL`에서는 용도·EKU·기간 오류로도 핸드셰이크가 끝까지 간다. `peer_pin`은 검증 결과가 정확히 `NOT_TRUSTED`일 때만 자기 서명을 받는다.
3. 자기 서명 키는 P-256만 받는다.

세 규칙은 각각 빼면 `test_mbedtls_peer.c`의 해당 단언이 실패한다. 이 시험을 지우거나 약하게 바꾸려면 소유자 승인이 필요하다.

### 12.4 구현 뒤 확인할 것

| 항목 | 왜 | 통과 기준 |
|---|---|---|
| 바뀐 기존 시험 줄 보고와 승인 | 결정 5(B): 구현 뒤 실제 줄로 승인 | 줄마다 전후를 보고하고, 승인 뒤 `traveller-services.md` 9장 1번에 기록. 3단계: `test/test_runtime_enrollment.py` 90행, `test/test_operator_reset.py` 204·223·224행, 2026-12-02 사용자 승인, 바꿈(`a8e9f209`), 기록(`7bcf3825`). 2단계: `test/test_pilot_session.c` 원래 388행(`asked_pin == policy.owner` → `!asked_pin`)과 주석 384행, 2026-12-02 사용자 승인, 바꿈(`f70c92ef`), `traveller-services.md` 9장 1번에 기록(`2e43b58a`) |
| 버튼 이름 변경 기록 | 2026-12-02 승인 | `traveller-services.md` 9장 1번에 전후 기록 |
| 운영자 공개키 교체·복수 키 | 앱이 등록 기관 공개키를 내장한다. 키를 바꾸거나 운영자가 여럿이면 앱 배포가 필요하다 | 앱이 키 목록을 받을지 한 개만 받을지 정하고 설계에 적음 |
| 옛 허가가 남은 보드의 펌웨어 갱신 | 새 펌웨어는 허가의 `owner`를 무시하므로, 옛 허가가 남은 보드는 갱신 즉시 "SW4 창의 첫 휴대전화" 상태가 된다 | 갱신 절차(초기화 뒤 재설치 또는 그대로 수용)를 7장에 적음. 출고된 시험 보드 수와 상태 확인. 2026-12-02 확인: 새 펌웨어는 0이 아닌 `owner`의 허가를 그대로 설치하고 되살린다(`test_board_document.c`). 소유자가 있는 보드는 바뀌지 않는다. 소유자가 없는 보드는 SW4 창 안의 아무 휴대전화나 등록할 수 있고, 허가에 적힌 휴대전화도 그중 하나다. 제안: 그대로 수용(새 허가와 위험이 같다). 보드 수는 확인 안 됨 |
| 실제 앱의 TLS | 1단계 시험은 mbedTLS 클라이언트로 대신했다. Android Conscrypt와 iOS SecTrust가 자기 서명 클라이언트 인증서를 보내고 보드 인증서를 확인하는지 | 에뮬레이터와 실기에서 등록 성공, 다른 CA 보드 거절 |
| `0x86` 전송 시간 | 등록서가 최대 1,603바이트 | 실기 BLE에서 재어 SW4 창 120초 안에 충분히 끝남 |
| 보드 빌드 크기 | 1단계는 host 시험만 했다 | NCS 빌드가 플래시 한도 안. 2026-12-02 확인(NCS v3.4.2, `--release --spending --approtect --security-counter=1`, 버리는 키): 앱 FLASH 395,896 B / 712,560 B(55.56%), RAM 166,104 B / 252 KB. `origin/main`(`85ceaeb0`) 같은 빌드 대비 FLASH +740 B, RAM +1,608 B(대부분 `0x86` 답 버퍼 1,603 B). 기준 빌드는 git 밖에서 해 APP_VERSION의 git 값이 빠졌다 |
| `MBEDTLS_HAVE_TIME_DATE` | 펌웨어 빌드에서 켜져 있으면 기간 플래그가 자기 서명 판정에 섞인다 | 설정을 확인하고, 켜져 있으면 휴대전화 인증서 기간 규칙을 정함. 2026-12-02 확인: 위 빌드의 `.config`에 `# CONFIG_MBEDTLS_HAVE_TIME_DATE is not set`, 실제 쓰는 `nrf-config.h`에 `MBEDTLS_HAVE_TIME`·`MBEDTLS_HAVE_TIME_DATE` 정의 없음. mbedTLS는 기간 플래그를 내지 않고, 기간은 보드의 `certificate_window`가 본다. 규칙 추가 불필요 |
| 소유자 없는 세션 허용 목록 | 아무 휴대전화나 들어오므로 허용 명령 밖은 모두 거절해야 한다 | 요청 0~255 전수 시험. 2026-12-02: `nu54_owner_session_admits` 전수(`test_owner_unnamed.c`)와 `frame` 경로 전수(`test_clock_sync.c`의 `test_a_stranger_asks_only_the_list`) 통과. 변이 시험: 목록 확장·창 검사 제거·`frame`의 호출 제거가 각각 실패로 잡힘 |
| 동시 등록 | 두 휴대전화가 같은 SW4 창에서 시도 | 첫 휴대전화만 소유자. 2026-12-02: core 시험(`test_owner_unnamed.c`)에서 두 번째 시작 거절, 첫 휴대전화의 challenge를 다른 키나 같은 epoch로 증명해도 거절, 등록 뒤 두 번째 휴대전화 등록 거절 확인. 보드는 BLE 연결을 하나만 받는다(`receive_bytes`). 실기 동시 시도는 6단계 |
| 보드 라벨 절차 | 결정 2 | P01 README 설치·반납 절차에 단계가 있음 |
| P01 README의 운영자 초기화 문구 | 5단계 문서 작업. README의 운영자 서명 초기화 절차가 아직 "같은 CA의 owner 인증서를 가진 다른 휴대전화", "허가에 소유자로 적힌 휴대전화"를 말한다(board-secure-key 6장 표도 같다). 자기 서명 휴대전화와 휴대전화를 지정하지 않는 허가로 바뀌었다 | README와 board-secure-key 6장의 해당 문장을 고침 |
| 대여(payer_role 2) 프로필의 세션 | 2단계의 고정 해제(`nu54_owner_session_pin`에 NULL)는 프로필을 가리지 않는다. 대여 보드도 소유자가 없는 동안 허가의 휴대전화에 고정되지 않는다 | 결정됨(2026-12-02, A): 지금 동작을 유지한다. 12.2 |
| 화면 검토 | 입력 칸이 없어진 W04·W06 | 에뮬레이터 걸음과 e2e 통과, 화면 캡처 검토 |
| 주문 흐름 종단 시험 | 호스트 보드(`p05 .../order-flow/board/board_host.c`)는 SW4가 없다. 2단계에서 세션을 SW4 창 안에서 연 것으로 두는 줄을 더했다 | `scripts/test_order_flow.py` 통과. 2단계에서는 실행하지 못했다(작업 트리에 `node_modules`가 없고 통신망을 쓰지 않음). 앱 작업(4단계) 뒤 조정자가 실행한다 |

### 12.5 2단계에서 정한 것

1. **`0x86`은 결제용 프로필에서만 답한다.** 그 프로필만 허가를 저장한다. 4.1의 "다른 프로필은 RAM의 허가"는 구현하지 않았다. 다른 프로필은 상용 소유자 경로가 아니다.
2. **답은 저장된 허가를 읽고, 확정된 `floor`와 다시 맞춘 뒤에만 준다**(`device_install_document`, `nu54_install_restore`). 쓰다가 실패한 사본이나 예전 허가는 주지 않는다.
3. **답 버퍼는 따로 둔다(RAM 1,603 B).** 설치 티켓을 받는 `install_bundle`을 다시 쓰면, SW4 창에서 다른 연결이 티켓을 올리는 동안 휴대전화의 `0x86`이 그 내용을 덮어 설치를 망칠 수 있다.
4. **core 함수의 모양은 유지했다.** `nu54_owner_session_pin`과 `nu54_owner_begin`은 휴대전화 인자에 NULL을 받으면 "지정 없음"으로 동작하고, 보드는 항상 NULL을 넘긴다. 기존 시험이 넘기는 값의 뜻은 그대로다.
5. **허용 목록은 `frame`에서 모든 명령 앞에 둔다**(`nu54_owner_session_admits`). 복구 세션(SW3)은 자기 목록을 따로 가진다.
6. **복구 세션(SW3)의 목록에 `0x86`을 더했다**(2026-12-02 결정 A). 지출 요청(`0x7a`, `0x7b`, `0x7c`, `0x83`, `0x8a`)과 결제는 계속 거절한다. 거절은 두 겹이다: 복구 목록(`manage`)과 각 처리기의 `recovering` 검사(`spending_request`, `frame`의 결제 경로). 시험 `p05 .../order-flow/board/recovery_test.py`가 휴대전화를 실제로 등록한 뒤 확인한다. 변이 시험: `0x86`의 `recovering` 거절을 되살리거나 목록에서 빼면 실패, 목록만 열면 지갑 상태(`0x7f`) 읽기에서 실패(이 처리기는 목록이 유일한 방어다), 목록과 `spending_request`를 함께 열면 `0x7a`에서 실패. 결제 경로의 `recovering` 검사만 빼는 변이는 잡지 못한다(유효한 견적 없이 보내는 요청은 견적 검사에서 이미 거절된다).
7. **운영 도구는 `owner`가 있는 정책을 거절한다**(0이어도). 무시하고 넘어가면 운영자는 보드가 그 휴대전화에 묶였다고 믿을 수 있다.
8. **대여 보드도 같은 규칙이다**(2026-12-02 결정 A). 펌웨어는 프로필을 가리지 않고 소유자 없는 세션을 고정하지 않으며, 운영 도구도 대여 허가(`payer_role` 2)에 휴대전화를 적지 않는다.
