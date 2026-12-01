# StableNet 시험망 배포 절차서 (결제·주문·가스·충전 계약)

2026-12-01 작성, 2026-12-02 충전 출발 체인을 Ethereum Sepolia로 바꿈. 대상 커밋은 이 문서를 담은 `main` 커밋이다. 같은 날 같은 스크립트, 같은 순서, 같은 래퍼(`script/testnet-forge.sh`)로
로컬 Anvil(체인 번호 8283과 11155111)에서 끝까지 배포해 보았고 결과는 8장에 있다. 이 문서는 그 리허설에서 실제로 쓴 명령을
시험망 계정 이름으로 옮긴 것이다. 공개망에서는 아직 아무것도 보내지 않았다.

## 1. 정해진 것과 이 문서가 정한 기본값

- **관리 자리는 키다(2026-12-01 소유자 결정, 시험망만).** governor, arbiter, 스폰서 owner, 토큰 owner를 다중 서명 대신 키가 맡고,
  모든 실행에 `NU54_ALLOW_KEY_SEATS=true`를 준다. [계약 관리 권한 설계](../../../docs/content/commercial/architecture/contract-governance.md)
  13장의 "공개 시험망 배포에는 주지 않는다"는 이 결정으로 시험망에 한해 바뀌었다.
- **키 자리는 "예약 → 서명 → 실행"의 다중 서명 연습을 건너뛴다.** 키 하나가 예약도 실행도 하므로, 24시간 대기와 취소는
  계약에 그대로 있지만 정족수는 없다. 키가 새면 그 키가 혼자 예약하고 24시간 뒤에 적용한다. **운영망은 다중 서명이어야 한다.**
  스크립트는 `NU54_ALLOW_KEY_SEATS` 없이 키 자리를 거절하므로(`<자리> has no code: give the multisig address`), 운영망 실행에서
  이 값을 빼면 키 자리는 배포 전에 막힌다.
- **자리 키는 배포 계정과 다르고, 자리마다 따로다(기본값, 바꿀 수 있음).** 스크립트는 한 주소가 두 계약의 자리를 맡으면
  `one address holds two seats`로 멈춘다(허용하는 겹침은 한 운영자의 두 escrow가 governor와 arbiter를 같이 쓰는 것뿐). 키 모드에서도
  이 검사는 남는다. 키 모드는 배포 계정이 다른 계약의 자리를 갖는 것만 허용하는데, 이 문서는 그것도 쓰지 않는다.
- **원화 토큰은 `tKRW`(`TestKRW3009`, 2자리)다(2026-12-01 소유자 확인, KRWC는 나중).** 원화 주문 escrow와 충전 풀이 모두 `tKRW`를 쓴다.
  근거와 KRWC(`WKRC`, `0x…1000`)를 쓰려면 필요한 것은 2장에 있다.
- **충전의 출발 체인은 Ethereum Sepolia(11155111)다(2026-12-02 소유자 결정).** Base Sepolia는 수도꼭지를 구하기 어려워 바꿨다.
  키는 새로 만들지 않고 `-base`로 끝나는 기존 키(`nu54-deploy-base`, `nu54-sponsor-base`, `nu54-{usdc,usdt,krwc}-owner-base`)를
  Sepolia에서 그대로 쓴다. 이름의 `base`는 만들 때의 체인 이름일 뿐이다. 계약과 스크립트에는 Base를 가정한 곳이 없다(8장 끝).
- **그 밖에 정해진 값(2026-12-01~02 소유자 결정).** 원화 토큰은 `tKRW`, 출발 체인의 달러는 우리 `TestUSDC3009`(`DeployTestTokens`,
  Circle USDC 아님), 충전 환율 `140000`(1 USDC = 1,400.00원), 새 기록 파일은 `deployments/8283-v2.json`이고 v1 `8283.json`은 그대로 둔다.
- **SeatCheck는 배포하지 않는다.** 키 자리에서는 스크립트가 자리 확인을 하지 않는다(`DeployChecks._seat`). 다중 서명으로 옮길 때 배포한다.
- `NU54_V2_DIRECT=false`. 직접 결제는 별도 시험 프로필이고 SDK의 시범 프로필은 거절한다([SettlementV2](../settlement-v2.md)).

---

## 2. 원화 토큰: tKRW와 KRWC

| 기준 | `tKRW` (`TestKRW3009`) | KRWC (`WKRC`, `0x…1000`, 체인의 코인) |
|---|---|---|
| 배포 스크립트 | `DeployOrderEscrow`가 `NU54_KRW_OWNER`로 새 토큰과 그 escrow를 만든다. `DeployCharge` 풀은 `NU54_CHARGE_ASSET`으로 받는다 | escrow는 받을 입력이 없다(새 `TestKRW3009`만 만든다). 풀은 `NU54_CHARGE_ASSET_IS_COIN=true`로 받는다 |
| 서명 이체(EIP-3009) | `receiveWithAuthorization`, `transferWithAuthorization` 있음(코드) | 저장소 문서는 2026-11-25 시험망에서 두 서명을 읽었다고 적는다(`traveller-services.md` 3장). go-stablenet 시스템 계약 소스에 `abstracts/eip/EIP3009.sol`이 있다(`stable-platform/indexer-go` 사건 목록). 오늘 시험망 코드는 다시 읽지 않았다 |
| Anvil 리허설 | 스크립트 그대로 배포·시험함 | 풀은 리허설할 수 없다. 풀 생성자가 배포 계정의 코인 잔액과 `balanceOf`가 같은지로 코인을 알아보는데, Anvil에 둘 수 있는 대역은 자기 장부를 가진 계약이라 둘이 같지 않다. escrow 경로는 주문 흐름 시험(`scripts/test_order_flow.py --token krwc`)이 대역으로 덮는다 |
| 채우는 방법 | `krw-owner`가 발행한다 | 수도꼭지가 주소마다 하루 2,000 WKRC다. 풀 한도 5,000,000원을 채울 수 없고, 같은 코인이 가스로도 나간다 |
| 제품 결정 | 로컬 시험과 금액이 큰 시연용(`traveller-exchange.md` 4장) | 새 원화 매장은 KRWC를 먼저 쓴다(`traveller-services.md` 3장) |

**오늘 밤은 `tKRW`로 배포한다.** 스크립트가 끝까지 배포하고 검사하는 길은 이것뿐이고 Anvil에서 그대로 돌려 보았다. KRWC 매장은
escrow 배포 입력(기존 자산을 받는 길)을 스크립트에 더하는 작업과 그 리허설이 먼저 필요하다. `forge create`로 스크립트 밖에서 배포하면
자리·토큰 검사를 건너뛰므로 권하지 않는다. KRWC 풀은 작은 금액으로 경로만 보이는 용도라 입금 계약이 하나 더 필요하다(풀 주소는 입금
계약이 정한다).

---

## 3. 계정

키 저장 방식은 기존과 같다(`~/.nu54/keystores/nu54-<이름>`, Keychain 서비스 `nu54-<이름>`, 주소는 `~/.nu54/testnet-accounts.env`의
`NU54_ADDR_<이름을 대문자로, -는 _>`). `testnet-forge.sh`는 첫 역할의 `NU54_ADDR_*`를 송신자로 쓰고, 그 파일에서
`NU54_ADDR_OPERATOR`, `NU54_ADDR_REGISTRY_ADMIN`, `NU54_ADDR_TOKEN_OWNER`(v1 역할)도 읽으므로 세 줄이 남아 있어야 한다.

가스는 리허설의 gasUsed에 2026-10-01 관측값(base fee 20,000 gwei, tip 27,600 gwei)을 곱했다. "실제"는 `base + tip`, "상한"은
래퍼의 fee cap(`2 × base + tip`)이다. 거래마다 `gas limit × fee cap`이 잔액에 있어야 보낼 수 있다.

| keystore | 맡는 것 | 배포 중 거래 | KRWC 가스 |
|---|---|---|---|
| `nu54-deploy-stablenet` (있음) | 모든 StableNet 배포의 송신자. 자리 없음 | 10건, 24,673,305 gas | 실제 1,174.4, 상한 1,667.9 WKRC. 가장 큰 거래(풀, limit 6,229,954)에 421.1 필요. **1,800 WKRC 이상** |
| `nu54-sponsor-stablenet` (있음) | GasSponsor 중계자, WonPool 중계자(지급) | 0건 | 주문 1건(잠금·배송 표시·수령)이 약 473,000 gas(22.5), 풀 지급 1건이 약 389,000 gas(18.5). 주문 20건과 지급 20건이면 약 820. **1,000 이상** |
| `nu54-usdc-owner-stablenet` | tUSDC owner. 발행, escrow를 신뢰 송신자로 등록 | 1건, 45,805 gas | 2.2(상한 3.1). 발행까지 30 |
| `nu54-usdt-owner-stablenet` | tUSDT owner | 0건 | 발행할 때만. 10 |
| `nu54-krwc-owner-stablenet` | tKRWC(18자리 시험 토큰) owner | 0건 | 발행할 때만. 10 |
| `nu54-krw-owner-stablenet` | tKRW owner. 풀과 시험 계정 발행 | 0건 | 발행할 때(gas는 재지 않음). 30 |
| `nu54-v2-governor-stablenet` | SettlementV2 governor | 0건 | 가맹점·지급자 등록, 예약·적용. 50 |
| `nu54-escrow-governor-stablenet` | 두 OrderEscrow의 governor | 0건 | 가맹점 등록(escrow마다), 예약·적용. 50 |
| `nu54-escrow-arbiter-stablenet` | 두 OrderEscrow의 arbiter | 0건 | 분쟁 결정(`resolve` 66,480 gas, 대납 안 됨). 20 |
| `nu54-sponsor-owner-stablenet` | GasSponsor owner. 설정(행위 → 중계자 → `endSetup`)을 보낸다 | 6건, 691,853 gas | 32.9(상한 46.8). **60** |
| `nu54-charge-quoter` | 견적 서명. 두 체인에서 같은 키 | 없음(서명만) | 0 |
| `nu54-charge-witness` | 입금 확인 서명. 두 체인 같은 키 | 없음(서명만) | 0 |
| `nu54-charge-pauser` | 정지·한도 낮추기. 두 체인 같은 키 | 정지할 때 | KRWC 20, Sepolia ETH 0.02(입금함) |
| `nu54-charge-signer-0`, `-1`, `-2` | 셋 중 둘의 서명. 두 체인 같은 키 | 없음(서명만, 제출은 누구나) | 0 |
| `nu54-charge-treasury` | 국고(비상 출구·남은 돈의 수령). 두 체인 같은 주소 | 없음 | 0 |
| `nu54-deploy-base` (있음) | Sepolia 배포 송신자 | 4건(시험 토큰 3 포함), 8,514,413 gas | Sepolia ETH 0.01(입금함). 2026-12-02 관측 11 wei면 0.0000001 ETH. 0.01은 평균 1.17 gwei까지 버틴다 |
| `nu54-sponsor-base` (있음) | ChargeDeposit 중계자 | 0건 | Sepolia ETH 0.01(입금함). 입금 1건 약 325,000 gas |
| `nu54-usdc-owner-base`, `-usdt-`, `-krwc-` | Sepolia의 tUSDC, tUSDT, tKRWC owner | 0건 | Sepolia ETH 0.01씩(입금함). 발행할 때 |

`charge-*` 키는 체인이 둘이라 이름에 체인을 붙이지 않았다. 입금 계약과 풀이 같은 키를 확인하기 때문이다.

---

## 4. 배포 전 점검

`products/p06-stablenet-contracts`에서 실행한다. `RPC`는 `foundry.toml`의 `stablenet_testnet`이다.

```bash
git status --short && git rev-parse HEAD          # 깨끗한 checkout, 기록할 커밋
python3 ../../scripts/contract_forge.py p06 build  # Forge 1.5.1, solc 0.8.39 (래퍼가 다시 확인한다)
ls broadcast deployments/charge-deposit.json 2>/dev/null   # 둘 다 없어야 한다. 있으면 옮긴다
RPC=https://api.test.stablenet.network/
cast chain-id --rpc-url $RPC                       # 8283
cast base-fee --rpc-url $RPC; cast rpc eth_maxPriorityFeePerGas --rpc-url $RPC   # 3장 표의 가정과 비교
set -a; . ~/.nu54/testnet-accounts.env; set +a
for v in DEPLOY_STABLENET SPONSOR_STABLENET USDC_OWNER_STABLENET USDT_OWNER_STABLENET KRWC_OWNER_STABLENET \
         KRW_OWNER_STABLENET V2_GOVERNOR_STABLENET ESCROW_GOVERNOR_STABLENET ESCROW_ARBITER_STABLENET \
         SPONSOR_OWNER_STABLENET CHARGE_QUOTER CHARGE_WITNESS CHARGE_PAUSER CHARGE_SIGNER_0 CHARGE_SIGNER_1 \
         CHARGE_SIGNER_2 CHARGE_TREASURY DEPLOY_BASE SPONSOR_BASE; do
  a="NU54_ADDR_$v"; echo "$v ${!a} $(cast balance "${!a}" --ether --rpc-url $RPC)"
done
cast nonce $NU54_ADDR_DEPLOY_STABLENET --rpc-url $RPC   # 기록해 둔다
SRPC=https://ethereum-sepolia-rpc.publicnode.com
cast chain-id --rpc-url $SRPC                      # 11155111
cast gas-price --rpc-url $SRPC; cast base-fee --rpc-url $SRPC
for v in DEPLOY_BASE SPONSOR_BASE CHARGE_PAUSER USDC_OWNER_BASE USDT_OWNER_BASE KRWC_OWNER_BASE; do
  a="NU54_ADDR_$v"; echo "$v ${!a} $(cast balance "${!a}" --ether --rpc-url $SRPC)"
done
```

통과 기준: 체인 번호 8283, 모든 주소가 서로 다름(겹치면 스크립트가 멈춘다), `deploy-stablenet` 1,800 WKRC 이상,
`sponsor-owner-stablenet` 60 이상, `usdc-owner-stablenet` 5 이상, Sepolia 체인 번호 11155111과 `deploy-base` 잔액이
`8,514,413 × (2 × base + tip)`보다 큼(0.01 ETH면 약 1.1 gwei까지), `broadcast/`가 비어 있음.
base fee가 20,000 gwei보다 크게 올랐으면 `24,673,305 × (2 × base + tip)`로 필요한 양을 다시 잰다.

---

## 5. 배포 명령

각 단계는 먼저 `--simulate`로 돌리고(전송 없음) 같은 명령을 `--simulate` 없이 다시 돌린다. 단계마다 로그의 주소를 다음 단계 입력에
옮긴다. 리허설 스크립트 `script/anvil-rehearsal.sh`가 같은 입력을 같은 순서로 넣으니, 막히면 그 스크립트와 비교한다.

```bash
export NU54_ALLOW_KEY_SEATS=true                    # 시험망만. 운영망에서는 넣지 않는다
export NU54_USDC_OWNER=$NU54_ADDR_USDC_OWNER_STABLENET NU54_USDT_OWNER=$NU54_ADDR_USDT_OWNER_STABLENET
export NU54_KRWC_OWNER=$NU54_ADDR_KRWC_OWNER_STABLENET

# 1. 시험 토큰 셋 (로그의 tUSDC, tUSDT, tKRWC)
script/testnet-forge.sh script/DeployTestTokens.s.sol deploy-stablenet
export USDC=0x… USDT=0x… KRWC=0x…
export NU54_SYSTEM_TOKENS=$USDC,$USDT,$KRWC

# 2. SettlementV2
NU54_V2_DEPLOYER=$NU54_ADDR_DEPLOY_STABLENET NU54_V2_ASSET=$USDC NU54_V2_GOVERNOR=$NU54_ADDR_V2_GOVERNOR_STABLENET \
NU54_V2_DIRECT=false script/testnet-forge.sh script/DeploySettlementV2.s.sol deploy-stablenet
export NU54_SYSTEM_SETTLEMENT=0x…                   # 로그의 SettlementV2

# 3. OrderEscrow 둘과 tKRW, tUSDC의 신뢰 등록 (두 번째 역할이 tUSDC owner)
NU54_ESCROW_DEPLOYER=$NU54_ADDR_DEPLOY_STABLENET NU54_ESCROW_GOVERNOR=$NU54_ADDR_ESCROW_GOVERNOR_STABLENET \
NU54_ESCROW_ARBITER=$NU54_ADDR_ESCROW_ARBITER_STABLENET NU54_ESCROW_USDC=$USDC NU54_KRW_OWNER=$NU54_ADDR_KRW_OWNER_STABLENET \
script/testnet-forge.sh script/DeployOrderEscrow.s.sol deploy-stablenet usdc-owner-stablenet
export ESCROW_USD=0x… KRW=0x… ESCROW_WON=0x…        # 로그의 OrderEscrow (tUSDC), TestKRW3009, OrderEscrow (tKRW)
export NU54_SYSTEM_TOKENS=$NU54_SYSTEM_TOKENS,$KRW

# 4. GasSponsor. 키 owner가 이번 실행에서 행위 → 중계자 → endSetup()을 보낸다
NU54_SPONSOR_OWNER=$NU54_ADDR_SPONSOR_OWNER_STABLENET NU54_SPONSOR_RELAY=$NU54_ADDR_SPONSOR_STABLENET \
NU54_ORDER_ESCROW=$ESCROW_USD NU54_ORDER_ESCROWS=$ESCROW_WON \
script/testnet-forge.sh script/DeployGasSponsor.s.sol deploy-stablenet sponsor-owner-stablenet

# 5a. Sepolia 시험 토큰. owner를 -base 키로 꼭 다시 준다(위에서 export한 StableNet owner가 그대로 들어가면 안 된다)
NU54_RPC_URL=$SRPC NU54_USDC_OWNER=$NU54_ADDR_USDC_OWNER_BASE NU54_USDT_OWNER=$NU54_ADDR_USDT_OWNER_BASE \
NU54_KRWC_OWNER=$NU54_ADDR_KRWC_OWNER_BASE script/testnet-forge.sh script/DeployTestTokens.s.sol deploy-base
export SOURCE_USDC=0x…                              # 로그의 tUSDC (Sepolia)

# 5b. 충전 입금 계약 (Sepolia). 이 순간부터 6번까지 deploy-stablenet으로 아무것도 보내지 않는다
export NU54_CHARGE_QUOTER=$NU54_ADDR_CHARGE_QUOTER NU54_CHARGE_WITNESS=$NU54_ADDR_CHARGE_WITNESS
export NU54_CHARGE_PAUSER=$NU54_ADDR_CHARGE_PAUSER NU54_CHARGE_SIGNER_0=$NU54_ADDR_CHARGE_SIGNER_0
export NU54_CHARGE_SIGNER_1=$NU54_ADDR_CHARGE_SIGNER_1 NU54_CHARGE_SIGNER_2=$NU54_ADDR_CHARGE_SIGNER_2
export NU54_CHARGE_TREASURY=$NU54_ADDR_CHARGE_TREASURY
export NU54_CHARGE_RATE=140000 NU54_CHARGE_MIN_WON=100000   # 1 USDC = 1,400.00원(결정), 최소 1,000원 (0.01원 단위)
export NU54_CHARGE_POOL_DEPLOYER=$NU54_ADDR_DEPLOY_STABLENET
export NU54_CHARGE_POOL_NONCE=$(cast nonce $NU54_ADDR_DEPLOY_STABLENET --rpc-url $RPC)
NU54_RPC_URL=$SRPC NU54_CHARGE_DEPLOYER=$NU54_ADDR_DEPLOY_BASE NU54_CHARGE_RELAY=$NU54_ADDR_SPONSOR_BASE \
NU54_CHARGE_USDC=$SOURCE_USDC NU54_CHARGE_WON=$KRW NU54_CHARGE_MAX_WON=30000000 \
script/testnet-forge.sh script/DeployCharge.s.sol deploy-base
# deployments/charge-deposit.json이 생긴다. 고치지 않는다

# 6. 충전 풀과 고정 환율 (StableNet). 5b의 파일을 읽고, nonce가 다르면 만들지 않고 멈춘다
NU54_CHARGE_DEPLOYER=$NU54_ADDR_DEPLOY_STABLENET NU54_CHARGE_RELAY=$NU54_ADDR_SPONSOR_STABLENET \
NU54_CHARGE_ASSET=$KRW NU54_CHARGE_ASSET_DECIMALS=2 NU54_CHARGE_ASSET_IS_COIN=false \
NU54_CHARGE_LIMITS=30000000,100000000,300000000,5000000,50000000 NU54_CHARGE_RATE_NAME="USDC/KRW fixed" \
script/testnet-forge.sh script/DeployCharge.s.sol deploy-stablenet
```

한도는 0.01원 단위로 1건 300,000원, 계정 하루 1,000,000원, 풀 하루 3,000,000원, 빠른 경로 1건 50,000원, 빠른 경로 하루 500,000원이다
(`traveller-exchange.md` 1장). 5a·5b의 `--simulate`는 Sepolia에서 돌리고, 6번의 `--simulate`는 5b를 실제로 보낸 뒤에만 의미가 있다. 1~4번과 6번은
`foundry.toml`의 StableNet RPC(`https://api.test.stablenet.network/`)로 가고, 4장의 `RPC`, `SRPC` 변수를 같은 셸에서 쓴다.

배포 뒤 운영 준비(배포의 일부는 아니다): `krw-owner-stablenet`이 풀에 `tKRW`를 발행하고(`mint(address,uint256)`, 5,000,000원은
500,000,000단위), `escrow-governor-stablenet`이 가맹점을 escrow마다 `configureMerchant`로 등록하고, `v2-governor-stablenet`이
SettlementV2의 가맹점과 지급자를 등록한다. `cast send`에는 `testnet-forge.sh`처럼 Keychain 암호를 본인만 읽는 임시 파일로 넘기고
(`--keystore ~/.nu54/keystores/nu54-<이름> --password-file <파일>`) 끝나면 지운다.

---

## 6. 배포 뒤 확인과 기록

1. `broadcast/<스크립트>/8283/run-latest.json`(5a·5b는 `11155111`)에서 계약 주소, 거래, 블록, gasUsed를 모아 새 기록을 만든다. 모양은
   리허설이 만든 초안과 같다(`roles`는 keystore 이름 → 주소, `contracts`는 이름 → `address`·`block`, 입금 계약은 `sourceChain`).
   기록 파일은 `deployments/8283-v2.json`이다. v1 기록 `8283.json`은 고치지 않는다.
2. 읽기만 하는 확인을 돌린다. 키가 필요 없다.
   ```bash
   python3 script/verify-deployment.py --record deployments/8283-v2.json --rpc-url $RPC --source-rpc-url $SRPC
   ```
   통과 기준은 `0 failed`다. 확인하는 것: 체인 번호, 계약마다 체인의 코드가 이 커밋의 빌드와 같음(immutable 칸 제외), 토큰 owner,
   governor·arbiter·owner가 기록과 같음, 지명된 governor·owner 없음, 예약만 되고 적용·취소·만료되지 않은 변경 없음(배포 블록부터의
   `ChangeScheduled` 대 `ChangeApplied`·`ChangeCancelled`, 그리고 `lapsesAt`), tUSDC가 tUSDC escrow를 신뢰함, GasSponsor 설정이 닫힘,
   `sponsor-stablenet`이 중계자이고 배포 계정과 owner는 아님, escrow마다 `lock`은 대납 행위이고 `resolve`는 아님, 풀과 입금 계약의 키 여덟,
   풀의 자산이 `tKRW`, 풀의 출발지가 입금 계약, 입금 계약이 그 풀과 `tKRW`를 가리킴.
3. `deployments/charge-deposit.json`과 새 기록을 커밋하고, 서버 설정(`opsd`의 escrow·스폰서·토큰 주소)과
   `docs/content` 아래 줄인 주소를 새 기록에 맞춘다. 서버는 설정이 열린 스폰서를 거절하므로 2번이 통과한 뒤에 넣는다.

---

## 7. 막혔을 때

계약은 지울 수 없다. "되돌리기"는 쓰지 않는 것이다: 기록과 서버 설정에 넣지 않고, 충전은 `charge-pauser`가 `pauseDeposits()`(입금
계약)와 `pausePays()`(풀)로 멈춘다.

- **Sepolia에서 배포 거래가 가스를 다 쓰고 실패함**(2026-12-02, 5a 두 번): Sepolia는 코드 저장에 바이트당 약 1,530 gas를 받는다
  (EIP-8037, 바이트당 200 gas였다). Forge 1.5.1은 이 규칙을 몰라 약 7배 적게 추정하고, 생성자는 끝까지 돌지만 코드 저장에서 가스가
  떨어진다. 5a·5b는 `NU54_GAS_ESTIMATE_MULTIPLIER=800`을 붙여 돌린다(`testnet-forge.sh`가 `--gas-estimate-multiplier`로 넘긴다).
  노드의 `eth_estimateGas`로 필요한 양을 먼저 본다: `ChargeDeposit`은 39,012,508 gas를 썼다. 거래당 상한 2^24를 넘지만 받아들여졌다.
  StableNet은 바이트당 200 gas라 배수가 필요 없다.
- **스크립트가 보내기 전에 멈춤**(`require` 메시지): 아무것도 보내지 않았다. 입력을 고치고 같은 단계를 다시 돌린다.
- **한 단계 안에서 일부만 보냄**(가스 부족, 노드 오류): 이미 들어간 계약은 그대로 둔다. 같은 단계를 다시 돌리면 새 주소로 다시
  배포하므로, 버린 주소를 기록의 `abandoned`에 적는다. 3번에서 escrow는 들어가고 신뢰 등록만 실패했으면 `usdc-owner-stablenet`이
  `setTrustedSender(<escrow>, true)`만 보낸다.
- **4번 설정이 반만 들어감**: `setupOpen()`이 참이면 출력된 순서의 남은 호출을 `sponsor-owner-stablenet`이 보낸다. 중계자가 이미
  대납 호출로 설정을 닫았으면 남은 행위는 `scheduleActions` 뒤 24시간에 적용한다(행위를 먼저 넣으므로 이 경우는 중계자 등록과
  `endSetup()` 사이뿐이다).
- **6번이 `the pool nonce was used`로 멈춤**: 5b와 6번 사이에 `deploy-stablenet`이 거래를 보냈다. 입금 계약을 지금 nonce로 다시
  배포하고(5b), 옛 입금 계약은 `charge-pauser`가 `pauseDeposits()`로 멈추고 기록에서 뺀다.
- **자리 주소를 잘못 넣음**: 즉시 바꾸는 함수가 없다. governor는 `nominateGovernor` 뒤 24시간, arbiter는 `scheduleArbiter` 뒤
  24시간이다. 시험망에서는 그 계약부터 다시 배포하는 편이 빠르다.
- **자리 키가 샘**: 키 자리에는 정족수가 없다. 새 키로 지명·예약하고 24시간을 기다린다. 샌 키도 같은 시간에 예약할 수 있으므로
  취소 경쟁이 된다. 시험망에서는 다시 배포한다. 운영망이 다중 서명이어야 하는 이유다.
- **fee가 올라 거래가 걸림**: `forge --slow`가 기다린다. 끊겼으면 nonce를 보고 이미 들어간 거래를 확인한 뒤 남은 단계부터 이어 간다.
  각 단계는 앞 단계의 주소를 입력으로만 받으므로 처음부터 다시 할 필요가 없다.

---

## 8. Anvil 리허설 (2026-12-01)

`script/anvil-rehearsal.sh <작업 폴더>`가 Anvil 둘을 띄우고, Anvil의 공개 개발 니모닉으로 keystore를 작업 폴더에 만들고, Keychain
대신 작업 폴더의 암호를 읽는 `security` 대역을 PATH에 두고, 위 1~6번을 `testnet-forge.sh`로 같은 순서로 실행한다. broadcast 파일과
충전 인계 파일은 작업 폴더로 옮겨 제품 폴더에 로컬 체인 기록이 남지 않게 한다. 이어서 `script/verify-deployment.py`를 돌린다.

| 단계 | 송신자 | 거래 | gasUsed |
|---|---|---|---|
| 1. 시험 토큰 | deploy-stablenet | 3 | 2,927,141 |
| 2. SettlementV2 | deploy-stablenet | 1 | 4,699,687 |
| 3. OrderEscrow 둘, tKRW | deploy-stablenet | 3 | 9,948,311 |
| 3. tUSDC 신뢰 등록 | usdc-owner-stablenet | 1 | 45,805 |
| 4. GasSponsor | deploy-stablenet | 1 | 1,963,329 |
| 4. 설정 6건(행위 4, 중계자 1, endSetup) | sponsor-owner-stablenet | 6 | 691,853 |
| 5a. Sepolia 시험 토큰 | deploy-base | 3 | 2,927,153 |
| 5b. ChargeDeposit | deploy-base | 1 | 5,587,260 |
| 6. WonPool, FixedRateProvider | deploy-stablenet | 2 | 5,134,837 |

결과: StableNet 대역에 계약 10개, 출발 체인 대역에 3개가 배포됐고 `verify-deployment.py` 확인 65개가 모두 통과했다. 같은 스크립트를
새 포트에서 두 번 더 돌려 같은 결과를 얻었다. 변경 하나를 예약하면 확인이 "no change waiting"으로 실패하고, 취소하거나 기한(3일)이
지나면 다시 통과하는 것도 보았다. 풀은 입금
계약이 계산한 주소(`deploy-stablenet` nonce 8)에 만들어졌다. 리허설과 시험망의 차이: Anvil의 fee는 시험망과 다르므로 위 표에는
gasUsed만 옮겼다. StableNet의 가스 규칙이 Prague와 같다고 가정했다(배포는 코인을 옮기지 않으므로 코인 이동 로그도 없다).

### 배포한 계약 위의 시나리오

배포 뒤 같은 체인에서 시나리오 1,298개를 돌려 모두 통과했다. 2026-11-29 리허설의 시나리오(달러·원화 주문, 대납, SettlementV2, 시험 토큰,
충전, 재진입 등)를 이 배포에 맞춰 다시 쓰고, 새로 122개를 더했다: 세 계약의 예약 → 24시간 → 적용, 이른 적용·중복 예약 거절, 자리 주인의
취소와 가맹점 키의 서명 취소, 3일 뒤 만료, 자리 넘기기와 되돌리기, 잉여 회수, SettlementV2 환불 적립금 인출(요청, 이른 인출 거절, 취소,
7일 뒤 인출), `tKRW` 주문의 모든 끝(수령, 매장 취소, 분쟁 후 환불, 기한 뒤 `claimBatch`, 미배송 환불, 보드 잔액 반납), 키 자리로 한
가맹점 등록. 계약의 결함으로 보이는 실패는 없었다. 옛 시나리오의 실패는 모두 의도한 계약 변경(지연 관리, 주문 상태를 담은 매장 서명,
열린 주문의 고정 서명자, 충전 서명자의 자리 수락)이나 이 배포의 차이(SettlementV2 하나, 직접 결제 꺼짐, 환율 140000) 때문이었고
시나리오를 고쳤다.

| 대납 행위 (`sponsor-stablenet`) | gasUsed |
|---|---|
| `lock` (tKRW / tUSDC) | 약 296,200 / 296,371 |
| `markDelivered` | 77,316 |
| `release` (tKRW / tUSDC) | 99,315 / 101,231 |
| `cancel` | 99,490 |
| `dispute` | 77,135 |
| `claimBatch` 1건 | 94,248 |
| `refundUndelivered` | 92,295 |
| 반납(`transferWithAuthorization`) | 82,260 |
| 풀 지급 `pay` | 첫 건 458,082, 이후 약 389,300 |
| 출발 체인 입금 / 완료 / 서명 환불 / 스스로 환불 (`sponsor-base`, 마지막은 지급자) | 290,772~324,972 / 46,797 / 85,654 / 71,731 |

`scripts/test_order_flow.py --token krwc`(KRWC 매장, `0x…1000`에 코인 대역)도 21개 흐름이 모두 통과했다. 이 시험은 자기 Anvil에 계약을
직접 배포한다: 키 owner, 중계자를 행위보다 먼저 등록, 자리·`NU54_SYSTEM_*` 검사 없음, SettlementV2와 충전 계약 없음. 그래서 스크립트
배포를 대신하지 못하고 KRWC escrow 경로만 덮는다.

### 출발 체인을 Sepolia로 바꾼 리허설 (2026-12-02)

두 번째 Anvil을 체인 번호 11155111로 두고 1~6번을 다시 돌렸다. 7단계가 모두 통과했고, 계약 주소와 계정별 gasUsed는 위 표와 같으며,
인계 파일의 출발 체인 번호는 11155111, 풀 nonce는 8이고, `verify-deployment.py`는 0 failed였다. 위 시나리오 1,298개는 출발 체인을
84532로 둔 첫 리허설에서 돌린 것이고 이번에는 다시 돌리지 않았다.

Base를 가정한 곳을 찾아보았다. `ChargeDeposit`은 설정의 `chainId`가 배포한 체인과 같은지만 보고(`WrongChain`), 체인 번호를 고정하지
않는다. `DeployCharge`는 8283이면 풀, 아니면 입금 단계를 고르고, `DeployTestTokens`는 11155111을 받는다. L1 수수료를 다루는 코드는
계약·배포 스크립트·`verify-deployment.py`에 없다. 저장소에서 84532를 고정한 곳은 보드 펌웨어의 서명 정책(Base에서만 L1 수수료
한도를 요구하고 11155111도 받는다)과 프로토콜 시험 벡터다. 충전 서버와 환전 페이지의 체인 설정은 이 문서의 범위 밖이라 보지 않았다.

참고: 아직 병합하지 않은 앱의 잔액·내역 작업(`feat/user-app-account-assets`)은 KRWC만 읽고 `tKRW`는 읽지 않는다.

---

## 9. 정해진 것과 남은 것

2026-12-01~02에 소유자가 정했다: 원화 토큰 `tKRW`(KRWC는 나중), 출발 체인 Ethereum Sepolia와 그 체인의 우리 `TestUSDC3009`,
충전 환율 140000, 새 기록 파일 `deployments/8283-v2.json`, 자리 키 18개 생성과 입금(StableNet 배포 계정과 중계자 4,000 KRWC, 나머지
2,000), Sepolia의 `-base` 키 입금. 최소·최대 금액과 한도 다섯은 `traveller-exchange.md` 1장의 값을 쓴다.

남은 것은 배포 직전에 4장 점검으로 확인할 값뿐이다: 오늘 fee(3장의 KRWC 수치는 2026-10-01 관측값), Sepolia 가스 가격과 잔액.
