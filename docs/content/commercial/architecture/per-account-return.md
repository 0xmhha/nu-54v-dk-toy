# 보드 seed의 모든 계정에서 반납하기: 설계

작성 2026-12-01. 상태: 설계 제안. 코드는 바꾸지 않았다. 소유자가 정할 것은 9장에 "결정 필요"로 모았다.

이 문서는 [화면 없는 결제용 하드월렛](spending-wallet.md)의 "보드 seed와 체인별 계정"과 [공통 규격 8장·13장](spending-wallet-wire.md#8-보드-설정-반납-초기화)을 잇는다. 코드에서 가져온 사실에는 `파일:줄`을 붙였다. 줄 번호는 이 문서를 쓴 시점의 `origin/main`(`f3ccdb8a`) 기준이다. 코드로 확인하지 못한 것은 "확인 안 됨"으로 적었다. 빌드와 시험은 실행하지 않았고, 크기 추정 하나(6장)만 컴파일러로 쟀다.

2026-12-02 소유자 결정으로 seed의 체인 코드 2는 Base Sepolia(84532)에서 Ethereum Sepolia(11155111)로 바뀌었다. 이 문서의 체인 코드 2 설명은 그에 맞춰 고쳤다. Ethereum Sepolia에는 L1 수수료가 없으므로 그 체인의 거래는 `l1_fee_bound`가 0이어야 한다(`nu54_evm_tx.c:83`).

## 1. 배경, 목표, 하지 않는 것

### 배경

2026-12-01 소유자 결정은 두 단계다. 첫 단계는 끝났다: 보드가 지금 서명할 수 없는 계정은 입금 주소를 보여 주지 않는다(PR #85). 앱의 표는 StableNet 0번만 연다(`products/p02-user-app/src/wallet/seedAccounts.ts:24-30`의 `signedFrom = {1: 1, 2: 0, 3: 0}`). 이 문서는 둘째 단계 "B"의 설계다: 보드가 seed의 모든 계정에서 반납에 서명하고, 공장 초기화 전 확인이 모든 계정의 잔액을 덮으며, 그 뒤에 그 계정들을 입금용으로 연다.

지금 반납이 되는 것은 한 가지뿐이다.

| 항목 | 지금 | 근거 |
|---|---|---|
| 반납 서명 계정 | StableNet(8283) 0번만. seed 서명 함수가 체인 1, 번호 0으로 고정돼 있다 | `products/p01-device-firmware/app/src/device_spending_hd.c:218-227` |
| 반납 서명 형식 | EIP-3009 `TransferWithAuthorization`, chainId 8283, 토큰 이름 "NU54 Test USD", 버전 "1"이 코드에 고정 | `products/p01-device-firmware/core/src/nu54_spending.c:6-8`, `:110-131` |
| 반납 금액 칸 | 8바이트(`uint64`). 소수 18자리 토큰은 약 18.4개까지만 표현한다 | `nu54_spending.c:66-71`, `core/include/nu54_spending.h:9` |
| 반납 토큰 | 운영자 허가의 토큰 하나(`policy->allowlist.token`) | `products/p01-device-firmware/app/src/device_pilot.c:651-660` |
| 반납 주소 | EVM 주소 하나. 한 번만 저장하고 초기화 전에는 바꾸지 못한다 | `app/src/device_spending.c:238-248`, `device_pilot.c:556-557` |
| 제출과 가스 | 서버(P05)가 매장 가스로 `transferWithAuthorization`을 보낸다. 서버는 등록된 payer(StableNet 0번)만 받는다 | `products/p05-operations-backoffice/internal/settlement/wallet_return.go:99-110`, `:156-187`; [공통 규격 8장](spending-wallet-wire.md#8-보드-설정-반납-초기화) |
| 초기화 전 잔액 확인 | StableNet 0번 계정의 매장 토큰(finalized와 latest 둘 다)과, 같은 계정의 다른 StableNet 토큰 | `products/p02-user-app/src/wallet/BoardLife.tsx:139-157`, `:493-503` |

### 목표

1. **모든 활성 계정에서 반납한다.** StableNet 0~7번, Ethereum Sepolia(11155111) 0~7번, Bitcoin 시험망(`m/84'/1'/0'/0/i`) 0~7번 모두. 받는 곳은 사용자가 등록 때 고정한 주소뿐이다.
2. **초기화 전 확인이 모든 활성 계정과 그 자산을 덮는다.** 읽지 못한 것은 "확인 안 됨"으로 드러내고, 사용자가 이름을 보고 포기해야만 지나간다.
3. **보드가 서명할 수 있음을 알린 계정만 입금용으로 연다.** 앱의 고정 표(`signedFrom`)를 보드가 알리는 능력으로 바꾼다.
4. **보드는 내용을 알지 못하는 값에 서명하지 않는다.** 서명할 digest는 언제나 보드가 파싱한 필드로 직접 만든다.

### 하지 않는 것

- 반납 주소가 아닌 곳으로 보내기. 임의 주소 송금(`0x80`, [공통 규격 11장](spending-wallet-wire.md#11-다른-주소로-보내기))은 별도 작업이다.
- 주문 결제를 StableNet 0번 밖으로 넓히기. 주문(`OrderEscrow`)은 지금처럼 StableNet 0번만 쓴다.
- Bitcoin change 주소(`m/84'/1'/0'/1/i`). 반납은 모두 쓸어 보내므로(sweep) change 출력이 없다.
- TrustZone 빌드(`--secure-key`). 그 빌드는 seed를 쓰지 않는다([spending-wallet.md](spending-wallet.md)의 "보드 seed와 체인별 계정").
- 백업과 복구. 보드를 잃으면 잔액을 잃는다는 전제는 그대로다.
- 운영자 서명 초기화와 버튼 초기화의 절차 자체. 이 문서는 그 앞의 확인만 바꾼다.

## 2. 체인별로 "반납"이 무엇인가

같은 "반납"이라도 체인마다 서명하는 대상, 가스를 내는 쪽, 제출하는 쪽이 다르다. 아래 표가 요약이고, 이어서 체인마다 근거를 적는다.

| 체인 | 서명 대상 | 가스·수수료 | 제출 | 확정 판단 |
|---|---|---|---|---|
| StableNet 8283, 모든 번호 | EIP-3009 `transferWithAuthorization`(토큰별) | 매장 가스 계정(P05 대납) | P05 | P05가 nonce 사용을 확인(기존) |
| Ethereum Sepolia 11155111, 가스 코인(ETH) | EIP-1559 type-2 거래, 값 전송 | 그 계정의 ETH | 앱이 공개 RPC로 | 앱이 finalized 블록의 영수증을 읽음 |
| Ethereum Sepolia 11155111, ERC-20 | EIP-1559 type-2 거래, `transfer(반납 주소, 금액)` | 그 계정의 ETH | 앱 | 앱 |
| Bitcoin 시험망 | PSBT(BIP-174 v0) 하나: 그 계정의 UTXO 전부 → 반납 주소 출력 하나 | 입력 합에서 뺀다 | 앱이 공개 indexer로 | 앱이 N블록 확인 |

### StableNet: EIP-3009을 모든 번호로 넓힌다

StableNet에서는 지금 경로를 그대로 넓힌다. 사용자가 StableNet 계정에 넣는 것은 매장 토큰이고 가스 코인은 없을 가능성이 크다. 그래서 계정이 가스를 내는 거래보다 서버 대납이 맞다. StableNet의 가스 코인도 같은 서명 이동으로 옮길 수 있다는 것은 벡터로 확인했다(`packages/protocol/v2/testdata/wallet-return-coin.vectors`의 토큰 `0x…1000`, `packages/protocol/ts/src/commerce-payment.ts:25`의 `stableNetCoin`). 원화 토큰 벡터도 있다(`wallet-return-won.vectors`).

바꿀 것은 세 가지다.

- **어느 계정이 서명하는가**: 요청에 체인 코드와 번호를 넣고, 보드는 그 번호의 키로 서명한다. 서명 함수는 이미 번호를 받는다(`device_spending_hd.c:150-160`의 `sign_with`). 지금 고정된 곳은 `device_spending_hd_sign` 한 곳이다(`:218-227`).
- **어느 토큰인가**: EIP-712 domain의 이름과 버전을 요청이 해시로 나른다. 지금은 "NU54 Test USD"/"1"만 서명하므로(`nu54_spending.c:116-117`) 원화 토큰과 가스 코인은 보드가 서명하지 못한다. 받는 주소가 보드에 고정돼 있으므로 이름을 앱이 정해도 돈이 다른 곳으로 가지 않는다. 이름이 틀리면 서명이 그 토큰에서 무효일 뿐이다(3장).
- **금액 칸**: 32바이트로 넓힌다. 소수 18자리 토큰을 8바이트로는 다 보내지 못한다(`nu54_spending.c:66-71`).

서버 쪽은 4장에서 다룬다. 지금 서버는 등록된 payer(StableNet 0번)의 서명만 받는다.

TestUSDC3009와 OrderEscrow가 8283에 실제로 배포됐는지는 이 저장소의 배포 기록으로 확인되지 않는다. `products/p06-stablenet-contracts/deployments/8283.json`의 `contracts`에는 `TestUSDC`, `MerchantRegistry`, `PaymentSettlement`만 있다. 확인 안 됨.

### Ethereum Sepolia: 계정이 자기 ETH로 가스를 내는 거래

Ethereum Sepolia에는 이 저장소가 배포한 계약도, 서버 대납 경로도 없다. 배포 기록은 8283 하나다(`products/p06-stablenet-contracts/deployments/`). 서버의 반납 대납은 체인을 8283으로 적어 가스 약정을 확인한다(`wallet_return.go:179`). 충전 계약도 "어느 체인에도 배포하지 않았다"([traveller-exchange-contracts.md](../traveller-exchange-contracts.md) 머리말). Ethereum Sepolia의 USDC와 그 서명 이동은 이 저장소에 기록이 없다(확인 안 됨). 있더라도 그것을 대신 제출해 줄 우리 쪽 계정은 없다.

그래서 Ethereum Sepolia의 반납은 그 계정이 서명한 보통 거래로 한다(결정 1). 이 형식은 펌웨어에 이미 있다.

- `nu54_evm_decode`는 EIP-1559 type-2 거래를 파싱하고 chainId를 8283, 84532, 11155111로만 받는다(`core/src/nu54_evm_tx.c:78-85`).
- L1 수수료 상한(`l1_fee_bound`)은 84532에서만 있어야 하고 다른 체인에서는 0이어야 한다. `gas_limit × max_fee + l1_fee_bound`가 총 수수료 상한을 넘지 못한다(`nu54_evm_tx.c:83-87`). Ethereum Sepolia에서는 `gas_limit × max_fee`가 상한 안이어야 한다.
- 가스 코인 전송은 data가 비고 가스가 정확히 21,000이어야 한다(`:88-91`). ERC-20은 `transfer` selector, 68바이트 data, 가스 150,000 이하여야 한다(`:92-104`).
- 이 파일은 모든 빌드에 들어간다(`products/p01-device-firmware/app/CMakeLists.txt:77`). 결제용 이미지에 이미 링크돼 있다.

가스 코인을 쓸어 보낼 때는 수수료를 남겨야 한다. 앱이 `금액 = 잔액 − gas_limit × max_fee`로 정한다. 실제 수수료는 상한보다 작으므로 쓰지 않은 만큼 ETH가 조금 남는다. 0으로 만들 방법은 없다. 이 나머지는 7장의 확인에서 "잃어도 되는 자산"으로 이름을 보여 주고 사용자가 포기한다. ERC-20이 있으면 토큰을 먼저 보내고 ETH를 마지막에 쓸어 보낸다. ETH가 없는 계정의 ERC-20은 보낼 수 없다. 이 경우도 7장에서 이름으로 드러낸다.

### Bitcoin: 그 계정의 UTXO 전부를 반납 주소로 보내는 PSBT

Bitcoin 반납은 거래 하나다. 입력은 그 계정(`m/84'/1'/0'/0/i`)의 UTXO, 출력은 저장된 반납 script 하나, 수수료는 입력 합에서 뺀다. change 출력은 없다.

**UTXO는 어디서 오는가.** 앱은 이미 공개 Signet indexer(`https://mempool.space/signet/api`, `products/p02-user-app/src/wallet/signetIndexer.ts:4`)에서 주소의 UTXO를 읽는다. 읽는 함수는 UTXO마다 블록 헤더, Merkle 증명, 거래 원문을 받아 txid와 출력 금액·script를 다시 계산한다(`signetIndexer.ts:95-146`). 그 과정에서 witness를 뺀 원문(legacy 직렬화)도 만든다(`:31-78`의 `outputFromTransaction`). PSBT의 `non_witness_utxo`에 넣을 값이 바로 이것이다. 단 이 함수는 확인되지 않은 UTXO와 5블록 미만의 UTXO를 건너뛰고(`:112`, `:117`), UTXO가 64개를 넘으면 거절한다(`:106`).

**누가 PSBT를 만드는가.** 휴대전화가 만든다. HD 빌드의 기존 경로는 게이트웨이 RPC(`nu54_prepareWalletTransfer`)가 PSBT를 만들고 운영자 서명 허가를 붙인다(`products/p02-user-app/src/wallet/chainTransfer.ts:56-78`). 반납은 받는 곳이 보드에 고정돼 있으므로 운영자 허가가 필요 없다. 앱에는 PSBT를 읽고 검증하는 코드가 있다(`chainTransfer.ts:105-135`, `:159-195`). 만드는 코드는 새로 쓴다.

**수수료.** 앱이 수수료율을 정하고 보드가 상한을 강제한다(3장, 결정 5). 앱이 수수료율을 어디서 읽을지는 정하지 않았다. 공개 indexer의 수수료 추천값을 쓸 수 있으나 앱이 지금 읽는지는 확인 안 됨. 입력 합에서 수수료를 뺀 값이 먼지 기준(P2WPKH 출력 294 sat) 아래면 보낼 수 없고, 7장의 확인에서 잃는 자산으로 보여 준다.

**보드가 확인하는 것.** 펌웨어에 PSBT 검토 코드가 있다(`core/src/nu54_btc.c`). 지금은 HD 빌드(`CONFIG_NU54_WALLET_CHAINS`)에만 들어간다(`app/CMakeLists.txt:26-35`). 결제용 프로필은 HD 빌드와 함께 켜지지 않는다(`app/CMakeLists.txt:40`의 주석). 그래서 이 파일을 결제용 seed 빌드에도 넣는다. 이 코드가 이미 하는 일은 다음과 같다.

- PSBT 4,096바이트 이하, 입력과 출력 각 4개 이하(`core/include/nu54_btc.h:8-10`).
- 입력마다 부모 거래 전체(`non_witness_utxo`)를 요구하고, 그 해시가 outpoint의 txid와 같아야 한다. 그래서 금액을 거짓으로 알릴 수 없다(`nu54_btc.c:64-66`, `:119-137`).
- 입력의 파생 경로가 `m/84'/coin'/account'/branch/index`이고 그 키의 HASH160이 script와 같아야 한다(`:102-117`).
- 출력은 v0 witness script(P2WPKH 22바이트, P2WSH 34바이트)만 받는다(`:180-185`). Taproot(`tb1p…`)는 받지 않는다.
- 수수료(입력 합 − 출력 합)가 정책 상한 이하(`:232-233`). sighash는 보드가 BIP-143으로 직접 계산한다(`:145-178`).
- 서명한 거래를 직렬화해 돌려준다(`:252-290`, 최대 800바이트 `nu54_btc.h:12`).

반납에는 여기에 세 가지를 더한다: 출력이 정확히 하나이고 change 표시가 없으며 script가 저장된 반납 script와 같을 것, 모든 입력이 branch 0이고 번호가 요청한 계정 번호일 것, 수수료율 상한. 자세한 목록은 3장이다.

**부모 거래 제한이 사용자에게 보이는 곳.** 이 코드는 부모 거래도 입력·출력 4개 이하만 파싱한다(`nu54_btc.c:67-81`이 입력 거래와 부모 거래에 같은 상한을 쓴다). 거래소처럼 출력 여러 개를 묶어 보낸 입금은 보드가 반납할 수 없다. 또 보드 연결의 한 요청은 2,048바이트까지다(`packages/protocol/c/include/nu54_transport_v2.h:14`). 부모 거래 원문이 크면 입력을 나눠 여러 거래로 보내야 한다. 이 제한을 그대로 둘지는 결정 4다.

**제출과 확정.** 앱이 서명된 거래를 공개 indexer에 보낸다. 지금 앱의 indexer 연결은 읽기 요청만 보낸다(`signetIndexer.ts:18-24`의 `nu54_signetRead`). 거래를 보내는 네이티브 경로는 새로 만든다. 확인 안 됨: 네이티브 모듈이 POST를 지원하는지. 확정은 반납 주소가 아니라 그 계정 주소의 UTXO가 0이 된 것으로 본다.

**네트워크 이름.** 펌웨어는 "Bitcoin testnet"이라 부르고 앱은 Signet으로 읽는다(`seedAccounts.ts:9-21`). `tb1` 주소는 두 시험망에서 같다. PSBT와 서명은 네트워크 이름을 담지 않으므로 보드는 구분하지 않는다. 앱이 Signet 기준 블록(`readProfiles.ts`의 `btc` anchor)을 확인한 뒤에만 읽고 보낸다.

## 3. 반납 주소와 보드가 서명 전에 확인하는 것

### 체인별 반납 주소

| 체인 | 주소 | 저장 | 근거·제안 |
|---|---|---|---|
| StableNet, Ethereum Sepolia | 지금의 EVM 반납 주소 하나를 두 체인에 함께 쓴다(결정 2) | 기존 `0x7a`, 보호 저장소 `0x5572` | `device_spending.c:17`, `:243-248`. 같은 번호의 EVM 계정은 두 체인에서 같은 키다([spending-wallet.md](spending-wallet.md)) |
| Bitcoin | 새로 저장하는 script 하나(P2WPKH 또는 P2WSH, 결정 3) | 새 명령 `0x86`, 새 보호 저장소 항목 | 제안 |

Bitcoin 반납 주소는 EVM 반납 주소와 같은 규칙으로 정한다.

- **한 번만 저장한다.** SW1과 PIN이 필요하다. 바꾸려면 초기화한다. 저장한 뒤 휴대전화가 오염돼도 반납금을 다른 곳으로 돌릴 수 없다.
- **앱이 입금 전에 묻는다.** 앱은 주소를 두 번 입력받아 비교하고(지금 EVM 화면과 같다), bech32 검사 뒤 witness program을 보드에 보낸다. 보드는 주소 글자를 모르고 script만 저장한다.
- **Bitcoin 계정을 열기 전에 저장돼 있어야 한다.** 보드가 계정 추가(`0x83`)에서 Bitcoin 계정을 Bitcoin 반납 주소 없이 열지 않는다. Ethereum Sepolia 계정과 StableNet 1번 이상은 EVM 반납 주소 없이 열지 않는다. 지금 `0x83`은 이 조건을 보지 않는다(`device_pilot.c:740-749`). 새 지갑은 StableNet 0번만 갖고 시작하므로(`spending-wallet-wire.md` 13장) 새 보드에서는 반납 주소 없는 다른 계정이 생기지 않는다.
- **PIN이 잠긴 보드.** 잠긴 보드는 PIN이 필요한 일을 모두 거절한다. 그래서 잠긴 뒤에는 Bitcoin 반납 주소를 새로 저장할 수 없다. 대신 잠긴 보드도 저장된 주소로 보내는 반납은 SW1만으로 서명한다. 지금 `0x7b`의 규칙(`device_pilot.c:611-617`)을 새 반납 명령에 그대로 적용한다.
- **잠그지 않는 조건을 넓힌다.** 지금은 반납 주소가 없는 보드를 잠그지 않는다([spending-wallet.md](spending-wallet.md) 3장 7번). 잔액이 나갈 곳이 없기 때문이다. 같은 이유로 "활성 Bitcoin 계정이 있는데 Bitcoin 반납 주소가 없는 보드"도 잠그지 않고 1시간 대기를 이어 간다. PR #84 펌웨어로 Bitcoin 계정을 이미 연 보드가 이 경우다. 그 보드는 PR #85 이후 앱이 Bitcoin 입금 주소를 보여 주지 않았으므로 잔액이 없을 것으로 본다. 확인 안 됨: 그 사이에 다른 경로로 주소가 공유됐는지.

### 서명 전 확인

모든 반납 요청에 공통으로 적용한다.

1. 등록된 소유자의 휴대전화 세션이고, 복구 창 밖이며, 철회되지 않았다(지금 `spending_request`의 조건, `device_pilot.c:541-553`).
2. 요청한 (체인 코드, 번호)가 활성 계정이다(`nu54_spend_accounts_has`, `device_spending_hd.c:286`에서 증명이 쓰는 것과 같은 확인).
3. chainId는 보드의 체인 표에서 가져온다. 요청의 chainId를 믿지 않는다(코드 1 → 8283, 2 → 11155111, `core/include/nu54_spend_accounts.h:20-22`).
4. 받는 곳은 보드가 저장한 반납 주소다. 요청의 주소는 저장된 값과 같아야 하고, 서명할 digest에는 보드가 저장소에서 읽은 값을 넣는다(지금 `0x7b`가 이렇게 한다, `device_pilot.c:655-658`).
5. 서명할 digest는 보드가 만든다. 앱이 digest를 보내는 명령은 만들지 않는다.
6. 실행될 수 있는 주문 승인이 남아 있으면 거절한다(`device_order_open`, `device_pilot.c:554-555`, `:650`). 주문은 StableNet 0번에서만 나가지만 판정을 단순하게 두려고 모든 반납에 적용한다.
7. 하루 결제 한도에는 넣지 않는다. 받는 곳이 사용자의 주소로 고정이기 때문이다(지금 규칙, [spending-wallet.md](spending-wallet.md)의 "한도 밖의 이체").

형식별로 더 확인하는 것:

| 형식 | 확인 |
|---|---|
| EIP-3009(StableNet) | `validBefore`가 신뢰 시각 기준 600초 이내(`nu54_spending.h:23`, `nu54_spending.c:70-71`). 금액 0 거절. nonce 0 거절. `from`은 그 번호의 키에서 보드가 계산한 주소. domain의 chainId는 표의 값, `verifyingContract`는 요청의 토큰 주소, 이름·버전은 요청의 해시. 받는 곳이 고정이므로 토큰 주소와 이름은 앱이 정해도 돈이 다른 곳으로 가지 않는다(결정 9) |
| EVM 거래(Ethereum Sepolia) | `nu54_evm_decode`를 통과할 것(위 2장). 정책의 총 수수료 상한은 빌드 설정 값이고 요청이 정하지 못한다(결정 5). L1 수수료 상한은 0이어야 한다. 해석한 받는 주소(가스 코인이면 거래의 `to`, ERC-20이면 `transfer`의 첫 인자)가 반납 주소와 같을 것. ERC-20이면 거래의 `to`가 토큰 계약이다. allowance 정책은 비워 `approve`를 받지 않는다(`nu54_evm_tx.c:66-75`, `:96`). 거래 nonce는 보지 않는다. 같은 서명을 다시 내도 체인이 한 번만 받는다 |
| Bitcoin PSBT | `nu54_btc_review`(정책: seed master fingerprint, coin 1, account 0, 수수료 상한)를 통과할 것. 출력이 하나이고 change가 아니며 script가 저장된 반납 script와 같을 것. 모든 입력이 branch 0, 번호가 요청한 번호일 것. 수수료율 = 수수료 ÷ 추정 vsize(입력 68 vB, 출력 31 vB, 고정 11 vB로 보드가 계산)가 상한 이하일 것. RBF 표시는 허용한다. 받는 곳이 같으므로 수수료를 올린 재서명은 위험이 수수료뿐이다 |

**seed의 master fingerprint.** `nu54_btc_review`는 입력 경로의 첫 4바이트를 정책의 fingerprint와 비교한다(`nu54_btc.c:108`). 결제용 seed 빌드에는 이 값을 계산하는 함수가 없다. HD 빌드는 master 공개키의 HASH160 앞 4바이트를 쓴다(`app/src/device_chains.c:228-234`). 같은 계산을 `device_spending_hd.c`에 더한다.

**블라인드 서명을 하지 않는다는 것의 범위.** 보드는 화면이 없으므로 금액을 사람에게 보여 주지 못한다. 금액과 수수료는 앱이 보여 주고 사용자가 SW1을 누른다([spending-wallet.md](spending-wallet.md) 결정 S0). 악성 앱이 할 수 있는 최악은 (1) 일부만 보내 잔액을 남기기(7장의 확인이 잡는다)와 (2) 수수료 상한까지 태우기다. 받는 곳은 바꿀 수 없다.

## 4. 가스와 수수료, 그리고 서버

| 체인 | 누가 내는가 | 서버 변경 |
|---|---|---|
| StableNet | 매장 가스 계정. 지금 `wallet.return`과 같다 | 필요(아래) |
| Ethereum Sepolia | 그 계정의 ETH | 없음. 앱이 공개 RPC로 직접 보낸다 |
| Bitcoin | 입력 합에서 뺀다 | 없음. 앱이 공개 indexer로 직접 보낸다 |

StableNet 대납을 1번 이상과 다른 토큰으로 넓히려면 서버(P05)가 세 가지를 바꿔야 한다.

1. **계정 등록.** 지금 `wallet.return`은 `payer.enroll`로 등록한 StableNet 0번만 받는다([공통 규격 8장](spending-wallet-wire.md#8-보드-설정-반납-초기화)). 1번 이상은 0x85 증명(계정 키 서명과 보드 식별 키 서명)으로 같은 보드의 계정임을 보이고 등록한다. 서버가 보드 식별 키를 어디서 알 수 있는지는 확인 안 됨. 앱은 등록 때 고정한 보드 공개키 지문으로 확인한다(`seedAccounts.ts:102-121`).
2. **토큰.** 서버는 매장 토큰 하나의 이름으로 digest를 만든다(`wallet_return.go:165`의 `target.Token.OrDollar().Name`). 반납은 그 체인의 서명 이동 토큰이면 받도록 넓힌다. 토큰 목록은 운영자 서명 네트워크 목록의 `tokens`(EVM 네트워크마다 8개 이하, [공통 규격 10장](spending-wallet-wire.md#10-운영자가-서명한-네트워크-목록))로 제한한다.
3. **횟수 제한.** 지금은 하루 세 번, 동시에 한 건이다(공통 규격 8장). 계정 8개와 토큰 여럿이면 모자란다. 제한을 (보드, 계정) 단위로 바꾸거나 한 번의 반납에 여러 서명을 묶는 요청을 둔다. 매장 가스를 쓰므로 상한은 남긴다.

P07(인덱서)은 바꾸지 않는다. StableNet 반납의 확정은 지금처럼 P05가 nonce 사용으로 판정한다(`wallet_return.go:212-288`). Ethereum Sepolia와 Bitcoin은 서버를 거치지 않으므로 확정도 앱이 읽는다.

## 5. 초기화 전 확인을 모든 계정으로

### 앱이 읽는 것

초기화 직전에 보드와 연결된 세션에서 활성 계정 목록(`0x84`)을 받고, 그 목록의 계정마다 다음을 읽는다. 지금 앱은 StableNet 0번만 읽는다(`BoardLife.tsx:139-157`의 `tokenBalance`, `:493-503`의 `otherAssets`가 `stable` 줄과 `verified.address`만 쓴다).

| 체인 | 자산 | 읽는 곳 | 0으로 보는 조건 |
|---|---|---|---|
| StableNet | 가스 코인, 네트워크 목록의 토큰, 매장 토큰 | 앱의 StableNet RPC(사용자 지정 또는 매장 등록서의 `payment.rpc`, [공통 규격 5장](spending-wallet-wire.md#5-배포-설정)) | finalized와 latest 모두 0(지금 `BoardLife.tsx:151`과 같다) |
| Ethereum Sepolia | ETH, 네트워크 목록의 Ethereum Sepolia 토큰 | 앱의 Ethereum Sepolia 읽기 서버(`readProfiles.ts`의 `eth`, 첫 블록 해시 확인) | finalized와 latest 모두 0. ETH는 사용자가 포기한 먼지 이하 |
| Bitcoin | 그 계정 주소의 코인 | 공개 Signet indexer | 확인된 UTXO가 없고, mempool에 들어오는 거래도 없다 |

Bitcoin은 지금의 잔액 함수로 판정하면 안 된다. 그 함수는 확인되지 않은 것과 5블록 미만인 UTXO를 건너뛰므로(`signetIndexer.ts:112`, `:117`) 들어오는 중인 돈을 0으로 읽는다. 초기화 확인에는 주소의 확인·미확인 받음 합계를 함께 읽는 함수를 새로 둔다. 반납할 UTXO 목록은 지금 함수처럼 증명을 확인한 것만 쓴다.

서버(P05·P07)는 계정 잔액을 앱에 주지 않는다. 앱의 초기화 확인이 서버에 묻는 것은 끝나지 않은 주문과 반납뿐이다(`products/p02-user-app/src/wallet/boardReturn.ts:147-200`). P05에 잔액을 읽는 함수가 있지만(`products/p05-operations-backoffice/internal/settlement/balance.go:23`) 시험용 토큰 지급에 쓰인다(`cmd/opsd/settlement.go:371`). 이 설계도 잔액은 앱이 체인에서 직접 읽는다.

### 읽지 못할 때

네트워크가 없거나 읽기 서버가 기준 블록 확인에 실패하면 그 계정·자산은 "확인 안 됨"이다. 지금의 규칙(`useLossGate`, `BoardLife.tsx:507-538`)을 그대로 넓힌다: 확인 안 된 것과 0이 아닌 것을 자산마다 이름으로 보여 주고, 사용자가 하나씩 "잃어도 됩니다"를 눌러야 앱 초기화가 열린다. 보드를 부르기 직전에 한 번 더 읽는다. 이 기본을 바꿀지는 결정 8이다.

### 보드는 초기화를 막는가

보드는 잔액을 모른다. 보드가 아는 것은 활성 계정 목록, 반납 서명을 한 적이 있는지, 실행될 수 있는 주문 승인이 있는지뿐이다. 앱이 "잔액 없음"이라고 알려 주는 값은 악성 앱이 거짓으로 만들 수 있으므로 보드의 판정 근거가 되지 못한다. 그래서 이 설계는 보드가 잔액을 이유로 초기화를 거절하지 않는다(결정 7). 지금처럼 주문 승인이 남았을 때만 거절한다(`device_pilot.c:681-683`, `:709-711`).

### PIN이 잠긴 보드의 버튼 초기화

지금 잠긴 보드는 반납 서명을 한 번 하면 보호 저장소에 표시를 남기고, 그 뒤 버튼 초기화를 PIN 없이 받는다(`device_pilot.c:663`, `:687-689`). 계정이 여럿이면 첫 계정을 반납한 순간 버튼 초기화가 열려, 나머지 계정을 반납하기 전에 지울 수 있다. 버튼 초기화는 보드를 가진 사람이 하지만 반납 서명은 소유자의 휴대전화가 있어야 하므로, 이 표시를 만드는 것은 소유자뿐이다. 그러므로 위험은 소유자가 순서를 잘못 밟는 것이다. 표시를 언제 남길지는 결정 6이다.

## 6. 펌웨어 크기 예산

| 항목 | 값 | 근거 |
|---|---|---|
| 지금 결제용 이미지 | 395,372 B / 729,088 B(54.2%), 남는 자리 333,716 B | 작업 요청에 적힌 값. 이 문서를 쓰며 다시 빌드하지 않았다 |
| `nu54_btc.c` | 코드 2,983 B | 2026-12-01 NCS 툴체인 `arm-zephyr-eabi-gcc` 14.3.0, `-Os -mcpu=cortex-m33 -mthumb`로 이 파일만 컴파일한 object의 `text`. 링크하지 않았다 |
| `nu54_evm_tx.c` | 1,640 B, 이미 이미지에 있음 | 같은 방법. `app/CMakeLists.txt:77` |
| RIPEMD-160, secp256k1, BIP-32 | 이미 seed 빌드에 있음 | `app/CMakeLists.txt:41-50` |
| 새 명령 처리·정책·저장(추정) | 3~6 KB | 의견. `nu54_spending.c` 1,631 B, `nu54_order.c` 2,171 B를 같은 방법으로 잰 값에 비춘 추정 |
| 합계(추정) | 6~10 KB, 슬롯의 약 1~1.4% | 의견 |

RAM은 따로 본다. PSBT 한 건은 연결 한 요청의 상한 2,048 B 안이다. `nu54_btc_finalize`는 스택에 800 B 버퍼를 둔다(`nu54_btc.c:267`). 결제용 seed 빌드의 지금 RAM 사용량은 확인 안 됨([board-secure-key-and-advertising.md](board-secure-key-and-advertising.md) 3장의 RAM 값은 2026-11-27 빌드다). 정적 버퍼를 새로 두지 않고 연결의 수신 버퍼를 쓰는 것을 권장한다.

## 7. 바뀌는 것

### 프로토콜 명령(보드)

번호는 제안이다. `0x80`은 계획된 보내기, `0x81`은 시계 명령이 쓴다(`core/include/nu54_spending.h:16-17`). `0x86`~`0x89`는 펌웨어와 프로토콜 헤더에 정의가 없음을 확인했다.

| 명령 | 본문 | 승인 | 답 |
|---|---|---|---|
| Bitcoin 반납 주소 `0x86` | `op, 길이(1), script(22 또는 34)` | SW1과 PIN. 잠긴 보드는 거절. 한 번만 | `0x86, script` |
| 서명 이동 반납 `0x87` | `op, code(1), index(4), token(20), 이름 해시(32), 버전 해시(32), 금액(32), validBefore(8), nonce(32)` | SW1과 PIN. 잠긴 보드는 SW1만 | `0x87, from(20), to(20), 서명(65)` |
| 거래 반납 `0x88` | `op, code(1), index(4), l1 상한(8), 서명 전 type-2 거래(256 이하)` | 같음 | `0x88, 서명한 거래(324 이하)` |
| Bitcoin 반납 `0x89` | `op, index(4), PSBT(본문 상한 안)` | 같음 | `0x89, 서명한 거래(800 이하)` |
| 상태 `0x7f` | 그대로 | 없음 | 끝에 Bitcoin 반납 script 유무와 "반납 가능" 비트(체인별)를 더한다. 이 바이트가 없는 보드에는 앱이 새 명령을 보내지 않는다(`0x80`과 같은 방식, [공통 규격 11장](spending-wallet-wire.md#11-다른-주소로-보내기)) |

`0x7b`는 바꾸지 않는다. 이전 앱과 이 앱 사이의 호환을 위해 남기고, 새 앱은 능력 비트가 있으면 `0x87`을 쓴다. 공통 규격 1장의 서명 표에 `0x87`~`0x89`의 벡터 파일을 더한다.

### 펌웨어(P01)

| 위치 | 변경 |
|---|---|
| `app/src/device_spending_hd.c` | 번호를 받는 서명 함수(지금 `device_spending_hd_sign`은 0번 고정). master fingerprint 계산. Bitcoin 입력용 derive/sign 콜백 |
| `core/src/nu54_spending.c`, `core/include/nu54_spending.h` | `0x87` 파싱과 preimage(chainId, 이름·버전 해시, 32바이트 금액). `nu54_spend_action`에 체인·번호·금액 칸 확장 |
| `core/src/nu54_spend_return.c`(새 파일, 제안) | `0x88`의 받는 주소 비교와 정책 구성, `0x89`의 출력·입력·수수료율 확인. 호스트 시험 대상 |
| `app/src/device_pilot.c` | 명령 분기, 잠긴 보드의 SW1 규칙, `0x83`의 반납 주소 선행 조건, 잠금 예외(Bitcoin 반납 주소 없음), 상태 답 확장, 결정 6의 표시 |
| `app/src/device_spending.c` | Bitcoin 반납 script 저장과 초기화 때 지우기 |
| `app/CMakeLists.txt` | seed 빌드에 `nu54_btc.c` 추가 |
| `app/spending.conf` 또는 Kconfig | 체인별 수수료 상한(결정 5) |

### 앱(P02)

| 위치 | 변경 |
|---|---|
| `src/wallet/seedAccounts.ts` | `signedFrom` 고정 표 대신 보드 상태의 능력 비트로 `boardSignsFrom`을 정한다 |
| `src/wallet/BoardLife.tsx` | 반납 화면을 "계정·자산별 반납 목록"으로. 초기화 확인(`useResetGate`, `useLossGate`)을 모든 활성 계정으로. Bitcoin 반납 주소 등록 화면 |
| `src/wallet/boardReturn.ts` | 반납 기록을 계정·자산 단위 목록으로. 일부만 끝난 반납의 재개 |
| `src/wallet/ownerSession.ts`, `ownerWire.ts` | `0x86`~`0x89`와 상태 확장 |
| 새 모듈(제안 `bitcoinReturn.ts`, `evmReturn.ts`) | PSBT 만들기, Ethereum Sepolia type-2 거래 만들기(nonce·수수료 읽기), 서명 결과 검증, 제출 |
| `src/wallet/signetIndexer.ts` | 미확인 받음까지 보는 확인 함수, 거래 보내기 |

### 서버(P05)

4장의 세 가지: 1번 이상 계정 등록, 토큰 확장, 횟수 제한. `wallet_return.go`, 원장 함수(`ledger.store_wallet_return`), 요청 규격(`packages/protocol/v2/service-contracts.json`). Ethereum Sepolia와 Bitcoin은 서버 변경이 없다.

### 계약(P06)

변경 없음. StableNet의 토큰들은 이미 서명 이동을 지원한다(`src/test-token/TestUSDC3009.sol:42`, `TestToken3009.sol:81`). Ethereum Sepolia에 대납을 두기로 하면(결정 1의 B) `GasSponsor`를 Ethereum Sepolia에 배포해야 한다.

## 8. 시험 계획

| 단계 | 무엇을 | 도구 | 통과 기준 |
|---|---|---|---|
| 호스트 벡터 | `0x87` preimage(체인 2개, 토큰 3종, 32바이트 금액), `0x88` 거래(가스 코인, ERC-20), `0x89` PSBT | `test/test_spending_hd.c`와 같은 방식의 C 호스트 시험, 시험용 entropy(공통 규격 13장의 기준값) | 받는 곳이 다른 것, change 출력, 남의 입력, 다른 번호의 입력, 수수료 상한 초과, P2TR 출력, 부모 출력 5개, 본문 2,048 B 초과, 잠긴 보드의 PIN 요구 명령이 모두 거절된다 |
| 독립 검증 | 보드 코드가 만든 서명을 다른 구현이 확인 | Go(`test/spend_accounts_vectors.go` 방식, go-ethereum의 서명 복원), TypeScript(`@noble/curves`, `packages/protocol`), Python OpenSSL BIP-143 검증(`test/test_btc_vectors.py` 방식) | 세 구현이 같은 주소를 복원하고, Bitcoin 서명이 witness 검증을 통과한다 |
| Anvil | StableNet 대납 반납, Ethereum Sepolia 거래 반납 | `scripts/test_order_flow.py`의 로컬 체인과 서버. `anvil --chain-id 11155111`로 Ethereum Sepolia 거래 | 1번 계정의 원화 토큰과 가스 코인 반납이 확정되고, 거래 반납의 받는 주소 잔액이 금액만큼 는다 |
| Bitcoin regtest | 실제 노드가 서명 거래를 받는지 | Bitcoin Core `regtest`, `testmempoolaccept` | 이 기기에는 `bitcoind`가 없다(`which bitcoind` 결과 없음). 설치 전에는 위 Python 검증으로 대신하고, 그 차이(정책 규칙·표준성 검사 없음)를 기록한다 |
| 앱 시험 | 반납 목록, 초기화 확인, 읽기 실패 | 앱 단위 시험과 대역(fakes). 에뮬레이터와 e2e는 묶음마다 한 번 | 한 계정이라도 0이 아니거나 확인 안 됨이면 이름을 보이고 막는다 |
| 실물 | 보드 1대와 Galaxy 1대 | Signet 소액, Ethereum Sepolia 소액 | 계정 1번 이상에서 세 체인 반납이 확정되고, 초기화 확인이 모두 0을 읽은 뒤에만 초기화가 열린다 |

## 9. 위험과 소유자 결정

### 위험

- **[중요] 수수료를 태우는 악성 앱.** 받는 곳은 못 바꿔도 서명마다 수수료 상한까지 태울 수 있다. 서명마다 SW1이 필요하므로 손실은 상한 × 누른 횟수다. 상한 값이 이 위험의 크기다(결정 5).
- **[중요] 일부만 보낸 반납.** 보드는 잔액을 모른다. 앱이 일부만 보내면 남는다. 7장의 초기화 확인이 막는 유일한 장치다. 확인을 건너뛰는 경로는 버튼 초기화와 운영자 초기화다(둘 다 지금도 같다).
- **[중요] Ethereum Sepolia의 반납 주소가 그 체인에서 사용자 것이 아닐 수 있다.** EVM 반납 주소가 한 체인에만 배포된 계약 지갑이면 Ethereum Sepolia로 보낸 돈은 되찾지 못할 수 있다(결정 2).
- **Bitcoin 부모 거래 제한.** 출력 다섯 개 이상인 거래로 받은 입금은 보드가 반납하지 못한다. 입금 화면이 알려야 한다(결정 4).
- **공개 indexer 하나에 기대는 Bitcoin.** 잔액 확인과 반납 제출이 모두 mempool.space에 기댄다. 그 서버가 없으면 "확인 안 됨"이다. 그 서버가 거짓 UTXO를 주는 것은 Merkle 증명과 원문 해시로 막지만(`signetIndexer.ts:123-134`), UTXO를 숨기는 것은 막지 못한다. 숨긴 UTXO는 반납되지 않고 남는다.
- **reorg.** 확정 판단 전에 초기화하면 되돌려진 반납의 돈을 잃는다. Ethereum Sepolia는 finalized, Bitcoin은 6블록 이상을 기준으로 둔다(6은 앱의 기존 `listunspent` 기준 `chainTransfer.ts:769`에 맞춘 제안).
- **명령 수.** 계정 8개 × 체인 3개 × 자산 여럿이면 SW1과 PIN을 여러 번 눌러야 한다(결정 10).
- **이미 Bitcoin 계정을 연 보드.** PR #84 펌웨어 보드에는 Bitcoin 반납 주소 없이 열린 Bitcoin 계정이 있을 수 있다. 3장의 잠금 예외가 그 보드를 잠그지 않게 한다. 업그레이드 뒤 앱이 Bitcoin 반납 주소 등록을 먼저 요구한다.

### 결정 1. Ethereum Sepolia의 가스를 누가 내는가 (결정 필요)

상황: Ethereum Sepolia에는 우리 대납 경로가 없다. 영향: 반납 형식, 서버 작업, 계정에 ETH가 필요한지가 갈린다.

| 후보 | 고르면 달라지는 것 | 단점 |
|---|---|---|
| A. 계정이 자기 ETH로 낸다 | 보드가 type-2 거래에 서명한다(`nu54_evm_decode` 재사용). 서버·계약 작업이 없다. 가스 코인과 모든 ERC-20을 같은 방식으로 보낸다 | 계정에 ETH가 있어야 한다. ETH 없이 토큰만 있으면 반납하지 못한다. 쓰지 않은 가스만큼 ETH 먼지가 남는다 |
| B. Ethereum Sepolia에 대납을 둔다 | `GasSponsor`를 Ethereum Sepolia에 배포하고 P05가 Ethereum Sepolia에서도 서명 이동을 대신 제출한다. 계정에 ETH가 없어도 USDC를 돌려받는다 | 배포 승인, 대납 계정 운영, 서버의 새 체인 지원이 필요하다. 서명 이동이 없는 토큰과 가스 코인은 여전히 A가 필요하다 |

추천: A. 근거: (1) 사실: Ethereum Sepolia에 배포 기록이 없다(`deployments/`에 8283만). (2) 사실 기반 의견: A는 기존 펌웨어 코드(`nu54_evm_tx.c`, 이미 링크됨)로 모든 자산을 덮지만 B는 서명 이동 토큰만 덮어 A를 대체하지 못한다. 계정에 ETH를 넣기 어려운 사용자가 많다면 B를 나중에 더하는 것이 낫다.

### 결정 2. EVM 반납 주소를 두 체인에 함께 쓰는가 (결정 필요)

| 후보 | 고르면 달라지는 것 | 단점 |
|---|---|---|
| A. 지금 주소 하나를 StableNet과 Ethereum Sepolia에 함께 | 새 명령이 없다. 이미 저장한 보드가 그대로 쓴다. 앱이 "두 체인 모두에서 쓰는 일반 계정 주소"인지 묻는다 | 계약 지갑 주소면 Ethereum Sepolia 반납금을 잃을 수 있다. 보드는 이를 확인하지 못한다 |
| B. 체인별 반납 주소 | Ethereum Sepolia 반납 주소를 따로 저장한다(`0x7a`에 체인 코드) | 명령과 저장 항목이 는다. 이미 등록한 보드는 Ethereum Sepolia 주소를 다시 저장해야 하고, 잠긴 보드는 저장하지 못한다 |

추천: A. 근거: (1) 사실: 같은 번호의 EVM 계정은 두 체인에서 같은 키라는 설계를 이미 정했다([spending-wallet.md](spending-wallet.md) "두 EVM 체인은 주소가 같다"). (2) 의견: 원래 지갑이 일반 계정(EOA)인 경우가 대부분이다. 계약 지갑 사용자가 많다면 B가 낫다.

### 결정 3. Bitcoin 반납 주소로 Taproot를 받는가 (결정 필요)

| 후보 | 고르면 달라지는 것 | 단점 |
|---|---|---|
| A. v0 witness만(`tb1q…`) | 기존 파서 그대로(`nu54_btc.c:180-185`) | Taproot 주소만 쓰는 지갑 사용자는 다른 주소를 만들어야 한다 |
| B. Taproot(`tb1p…`)도 | 출력 script 검사에 v1 34바이트를 더한다. 작은 변경 | 파서와 벡터, 앱의 bech32m 검사가 는다 |

추천: A. 근거: 사실 기반 의견: 기존 파서와 HD 빌드 시험(`test/test_btc_vectors.py`)을 그대로 쓴다. 대부분의 시험망 지갑이 `tb1q`를 준다는 것은 확인 안 됨. 사용자 지갑이 Taproot 전용이라면 B가 낫다.

### 결정 4. Bitcoin 부모 거래 제한을 그대로 두는가 (결정 필요)

| 후보 | 고르면 달라지는 것 | 단점 |
|---|---|---|
| A. 그대로(부모 입력·출력 4개 이하, 요청 2,048 B) | 기존 코드와 시험을 그대로 쓴다. 입금 화면에 "한 번에 한 주소로 보내는 거래만" 안내 | 거래소의 묶음 출금 입금은 반납하지 못한다 |
| B. 부모 거래를 나눠 받아 해시하며 필요한 출력만 읽기 | 묶음 출금도 반납한다 | 펌웨어 파서와 연결 형식을 새로 만든다. 작업이 크게 는다 |
| C. 부모 거래 없이 `witness_utxo`만 | 크기 문제가 사라진다 | 보드가 입력 금액을 확인하지 못해 수수료 상한이 무의미해진다(2020년의 segwit 금액 위장 문제). 추천하지 않는다 |

추천: A. 근거: (1) 사실: 지금 코드가 부모 거래 전체를 요구한다(`nu54_btc.c:64-66`, `:128-129`). (2) 의견: 시험망 입금은 faucet이나 사용자 지갑에서 오며 대개 출력이 적다. 확인 안 됨. 실제 사용자가 거래소에서 입금한다면 B가 낫다.

### 결정 5. 수수료 상한 값 (결정 필요)

상황: 상한이 악성 앱의 최대 손실을 정한다. 지금 HD 빌드의 Bitcoin 상한은 요청이 주되 1,000,000 sat 이하다(`device_chains.c:228`). 반납에는 요청이 상한을 정하지 못하게 빌드 설정으로 둔다.

| 후보 | 고르면 달라지는 것 | 단점 |
|---|---|---|
| A. 낮은 고정 상한(예: Bitcoin 20,000 sat와 50 sat/vB, Ethereum Sepolia 총 0.0005 ETH) | 서명 한 번의 손실이 작다 | 수수료가 오르면 반납이 거절된다. 펌웨어를 다시 빌드해야 바꾼다 |
| B. 높은 고정 상한(예: Bitcoin 200,000 sat와 500 sat/vB, Ethereum Sepolia 0.005 ETH) | 혼잡 때도 반납된다 | 서명 한 번의 손실이 열 배다 |

추천: A. 근거: 의견: 시험망 자산이고 반납은 서두를 필요가 없다. 예시 숫자는 이 문서가 고른 값이 아니라 크기를 보이기 위한 것이다. 소유자가 값을 정한다.

### 결정 6. 잠긴 보드에서 버튼 초기화를 언제 PIN 없이 여는가 (결정 필요)

| 후보 | 고르면 달라지는 것 | 단점 |
|---|---|---|
| A. 지금처럼 첫 반납 서명 뒤 | 변경 없음. 앱이 모든 계정 반납 확정 뒤에만 버튼 초기화를 안내한다 | 소유자가 앱 안내를 건너뛰면 남은 계정을 지운다 |
| B. 활성 계정마다 반납 서명이나 "이 계정은 비었음" SW1 확인이 하나씩 있은 뒤 | 보드가 계정별 표시(최대 24비트)를 저장하고 모두 찼을 때만 연다 | 명령 하나와 저장 항목이 는다. "비었음" 확인은 사용자가 누르는 것이라 잔액을 증명하지 못한다 |

추천: A. 근거: 사실 기반 의견: 이 표시를 만드는 반납 서명은 소유자의 휴대전화 세션이 있어야 하므로(`device_pilot.c:548-553`) 위험한 행위자는 소유자 자신뿐이고, B의 "비었음" 확인도 소유자가 누르므로 막는 것이 같다. 소유자가 보드 쪽 보장을 원하면 B가 낫다.

### 결정 7. 보드가 잔액을 이유로 초기화를 막는가 (결정 필요)

| 후보 | 고르면 달라지는 것 | 단점 |
|---|---|---|
| A. 막지 않는다. 앱이 확인한다 | 지금 구조 그대로. 보드 변경 없음 | 앱을 거치지 않는 버튼 초기화와 운영자 초기화는 잔액을 확인하지 않는다 |
| B. 앱이 낸 "모든 계정 0" 확인이 있어야 앱 초기화(`0x7c`)를 받는다 | 실수로 앱 초기화를 부르는 오류는 줄어든다 | 악성 앱은 거짓으로 낼 수 있어 보안 효과가 없다. 명령이 는다 |

추천: A. 근거: 사실 기반 의견: 보드는 체인을 읽지 못하므로 B의 확인은 앱의 말을 옮길 뿐이다. 서버가 서명한 잔액 증명을 보드가 확인하는 방식은 서버 신뢰를 새로 들이므로 이 범위에서 뺐다.

### 결정 8. 잔액을 읽지 못할 때 앱 초기화를 허용하는가 (결정 필요)

| 후보 | 고르면 달라지는 것 | 단점 |
|---|---|---|
| A. 지금처럼 자산마다 "잃어도 됩니다"를 누르면 허용 | 네트워크가 없어도 초기화할 수 있다 | 사용자가 읽지 않고 누르면 잔액을 잃는다 |
| B. 하나라도 확인 안 됨이면 앱 초기화를 막는다(버튼 초기화는 그대로) | 앱으로는 실수로 잃지 않는다 | 오프라인에서 앱 초기화를 못 한다. 버튼 초기화로 우회하므로 보호가 완전하지 않다 |

추천: A. 근거: 사실: 지금 앱이 이 방식이다(`BoardLife.tsx:476-479`, `:523-525`). 의견: B도 버튼 초기화로 우회되므로 얻는 보호가 작다.

### 결정 9. 어느 토큰을 반납할 수 있게 하는가 (결정 필요)

| 후보 | 고르면 달라지는 것 | 단점 |
|---|---|---|
| A. 보드는 받는 곳만 확인하고 토큰은 묻지 않는다. 앱은 운영자 서명 네트워크 목록의 토큰과 가스 코인만 읽고 보낸다 | 보드에 토큰 표가 필요 없다. 새 토큰이 목록에 오르면 펌웨어 변경 없이 반납된다 | 악성 앱이 아무 계약에 `transfer` 모양의 호출을 시킬 수 있다. 받는 곳이 고정이고 `approve`를 거절하므로 손실은 수수료다 |
| B. 보드에 토큰 허용 목록 | 알려진 계약만 부른다 | 목록을 넣고 바꾸는 경로가 필요하다. 목록 밖 토큰(사용자가 잘못 보낸 것)은 반납하지 못하고 잃는다 |

추천: A. 근거: 사실 기반 의견: 받는 곳 고정이 돈의 방향을 막고(`nu54_evm_tx.c:96`이 `approve`를 정책 없이 거절), B는 잘못 보낸 토큰을 영영 잃게 만든다.

### 결정 10. 여러 번 서명할 때 PIN을 매번 묻는가 (결정 필요)

| 후보 | 고르면 달라지는 것 | 단점 |
|---|---|---|
| A. 매번 SW1과 PIN(지금 `0x7b`와 같다) | 규칙이 하나다 | 계정·자산이 많으면 PIN을 여러 번 넣는다. PIN 입력 시간 제한(20초/90초) 안에 매번 해야 한다 |
| B. 같은 세션의 첫 반납에 PIN, 그 뒤 5분 동안 반납은 SW1만 | 누르는 횟수가 준다 | 상태가 하나 는다. 그 5분 동안 휴대전화와 보드를 함께 가진 사람이 반납을 더 시킬 수 있다(돈은 반납 주소로만 가고 손실은 수수료다) |

추천: B. 근거: (1) 사실: 잠긴 보드는 이미 반납을 SW1만으로 서명한다(`device_pilot.c:611-617`). (2) 사실 기반 의견: 반납은 받는 곳이 사용자 주소로 고정이라 PIN이 막는 손실은 수수료뿐이다. 규칙을 하나로 두는 것이 더 중요하다면 A가 낫다.

## 10. 작업 크기(추정)

모두 의견이다. 한 사람이 하는 일 수로 적었고 리뷰와 실물 시험 대기는 뺐다.

| 부분 | 작업 | 추정 |
|---|---|---|
| 프로토콜·벡터 | 명령 4개 형식, 벡터 3종, 세 언어의 벡터 시험 | 2~3일 |
| 펌웨어 | 번호별 서명, fingerprint, `0x86`~`0x89`, 잠금 예외, `0x83` 선행 조건, 상태 확장, 호스트 시험 | 6~9일 |
| 앱 | 반납 목록과 재개, Ethereum Sepolia 거래·PSBT 만들기와 제출, 초기화 확인 확장, Bitcoin 반납 주소 화면, 능력 비트 | 7~10일 |
| 서버(P05) | 1번 이상 계정 등록, 토큰 확장, 횟수 제한, 원장 함수 | 3~4일 |
| 통합 시험 | Anvil 두 체인, Bitcoin 검증(regtest 설치 시 그것까지), e2e, 실물 1회 | 3~5일 |
| 합계 | | 21~31일 |
