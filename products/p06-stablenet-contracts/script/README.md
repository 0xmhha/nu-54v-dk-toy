# 배포 스크립트

Foundry 배포 스크립트(`*.s.sol`)와 테스트넷 계정 도구를 둔다. `Deploy.s.sol`은 시험 토큰, registry, 정산 컨트랙트를
배포하고, `SoftwareSettle.s.sol`은 소프트웨어 서명으로 결제 1건을 처리한다(WBS2-P06-02). 개인키는 저장소에 두지 않고,
아래 역할 계정 도구로 만든 암호화 keystore를 secretRef(keystore 경로와 Keychain에 둔 암호)로 연다 [N32].

## 테스트넷 역할 계정

`testnet-accounts.sh`가 역할 계정 6개를 암호화 keystore로 만든다: 배포자(deployer), 운영자(operator), registry 관리자(registry-admin), 시험 토큰 owner(token-owner), 키오스크 가스(kiosk), 소프트웨어 기기 키(device, 6주차 게이트 전용).

- keystore는 저장소 밖 `~/.nu54/keystores/`에 두고, 폴더와 파일 권한을 본인만 읽게 한다.
- keystore 암호는 역할마다 무작위로 만들어 macOS 로그인 Keychain(서비스 `nu54-<role>`)에만 둔다. 암호를 외우거나 입력하지 않는다.
- 공개 주소는 `~/.nu54/testnet-accounts.env`에 `NU54_ADDR_<ROLE>=0x…` 형식으로 모은다.
- 이미 있는 keystore는 덮어쓰지 않는다. `--dry-run`으로 만들 목록만 볼 수 있다.

```bash
script/testnet-accounts.sh --dry-run   # 만들 계정 확인
script/testnet-accounts.sh             # 만들기
script/testnet-accounts.sh --list      # 주소 보기
```

## 테스트넷에서 forge 스크립트 실행

`testnet-forge.sh`로 실행한다. 스크립트는 역할마다 Keychain의 암호를 본인만 읽을 수 있는 임시 파일(`~/.nu54/run.*`)에
써서 `--password-file`로 넘기고, 끝나면(실패해도) 지운다. `~/.nu54/testnet-accounts.env`의 공개 주소도 읽어 들인다.
forge는 `/dev/fd` 경로와 FIFO를 암호 파일로 받지 않으므로 `--password-file <(security ...)` 형태는 쓰지 않는다.

```bash
script/testnet-forge.sh --simulate script/Deploy.s.sol deployer    # 전송 없이 모의 실행
script/testnet-forge.sh script/Deploy.s.sol deployer               # 배포
NU54_SETTLEMENT=0x... script/testnet-forge.sh script/TrustSettlement.s.sol token-owner  # 정산 컨트랙트를 시험 토큰 신뢰 송신자로 등록
NU54_SETTLEMENT=0x... script/testnet-forge.sh script/SoftwareSettle.s.sol \
  kiosk registry-admin token-owner operator device                 # 소프트웨어 서명 정산
```

첫 번째 역할이 기본 송신자다. `SoftwareSettle.s.sol`은 개인키를 읽지 않고 주소로 송신자와 서명자를 고른다
(`vm.broadcast(address)`, `vm.sign(address, digest)`). 가맹점이 이미 등록되어 있고 기기 잔액이 남아 있으면 등록과
입금을 건너뛰고, 정산한 서명을 다시 제출하면 `OrderAlreadyPaid`로 거절되는지 로컬에서 확인한다.

로컬 sandbox(anvil)에서는 같은 스크립트를 anvil 시험 키로 돌린다. `NU54_ADDR_*`를 anvil 계정 주소로 두고
`--private-keys`를 역할 수만큼 넘긴다.

keystore 파일과 Keychain 항목을 잃으면 그 계정의 WKRC와 역할을 되찾을 수 없다. 백업이 필요하면 keystore 폴더를 암호화한 저장 매체에 따로 둔다.

## 결제·주문·가스·충전 계약 배포

네 스크립트는 역할 주소를 모두 입력으로 받고, 어떤 역할도 배포 계정으로 채우지 않으며, 배포 뒤 역할을 체인에서 다시 읽어
입력과 다르면 실패한다. 관리 자리(governor, owner, arbiter)에는 다중 서명 주소를 넣는다. 설계는
[계약 관리 권한의 예약·지연·교체](../../../docs/content/commercial/architecture/contract-governance.md)에 있다.

| 스크립트 | 보내는 계정(keystore) | 자리에 들어가는 주소 |
|---|---|---|
| `DeploySettlementV2.s.sol` | `deploy-stablenet` | `NU54_V2_GOVERNOR` 다중 서명 |
| `DeployOrderEscrow.s.sol` | `deploy-stablenet`, 신뢰 등록에는 달러 토큰 owner | `NU54_ESCROW_GOVERNOR`, `NU54_ESCROW_ARBITER`는 서로 다른 다중 서명, `NU54_KRW_OWNER`는 원화 토큰 전용 owner |
| `DeployGasSponsor.s.sol` | `deploy-stablenet`(실행의 송신자) | `NU54_SPONSOR_OWNER` 다중 서명이 생성자에서 바로 소유자다. `NU54_SPONSOR_RELAY(S)`는 `sponsor-stablenet` |
| `DeployCharge.s.sol` | 출발 체인 `deploy-base`, StableNet `deploy-stablenet` | 일곱 키와 금고. 중계는 체인마다 `sponsor-base`, `sponsor-stablenet`. 견적 키는 두 체인에서 같은 주소 |

- 입력 검사: 관리·소유·중재 자리는 코드가 있는 주소(다중 서명 계약)여야 한다. 로컬·시험 실행만 `NU54_ALLOW_KEY_SEATS=true`로
  키를 받는다(`DeployGasSponsor`의 소유자는 아직 이 검사를 하지 않는다. 아래). 토큰은 계약이 쓰는 함수를 답해야 한다:
  SettlementV2는 6자리 tUSDC(`trustedSender`), 주문 escrow와 충전 입금 계약은 서명 수령(`receiveWithAuthorization`),
  GasSponsor의 대상은 `LOCK_TYPEHASH`를 답하는 OrderEscrow다. 한 주소가 두 자리를 맡으면(관리자와 토큰 owner, 스폰서
  소유자와 escrow의 관리자·중재자 등) 배포하지 않는다.
- `DeployGasSponsor`는 배포 계정이 어느 순간에도 자리를 갖지 않게 한다. 생성자에 소유자 다중 서명을 넣고, 소유자와 배포
  계정이 같으면 멈춘다. 설정(중계자 추가, 매장마다 행위와 토큰의 서명 이체, 마지막에 `endSetup()`)은 소유자의 거래다.
  소유자가 다중 서명이면 스크립트가 받는 계약과 호출 데이터를 순서대로 출력하고, 사람이 그 순서로 다중 서명에서 보낸다.
  마지막 `endSetup()`까지 보내야 서버가 그 스폰서를 쓴다. 소유자가 키인 로컬·시험 실행에서는 그 키로 이번 실행에서 보낸다.
  그 뒤로 중계자와 행위를 더하려면 `scheduleRelay`/`scheduleActions`를 보내고 24시간 뒤에 적용한다.
  `NU54_ORDER_ESCROWS`, `NU54_SPONSOR_RELAYS`에 쉼표로 여러 매장을 넣는다.
- `DeployCharge`의 입금 단계는 풀 단계에 넘길 `NU54_CHARGE_DEPOSIT_KEYS`(견적·입금 확인·정지·서명자 셋)를 출력한다. 풀
  단계는 그 목록과 자기 키가 다르면 멈춘다. 견적 키는 두 체인에서 같아야 한다.
- `DeployCharge`는 체인 번호를 보고 할 일을 고른다. 출발 체인에서 입금 계약을 먼저 배포한다. 이때 풀 주소는
  `NU54_CHARGE_POOL_DEPLOYER`와 `NU54_CHARGE_POOL_NONCE`로 계산한다. 다음에 StableNet에서 풀을 배포한다. 배포 계정의
  nonce가 그 값이 아니거나 계산한 주소가 `NU54_CHARGE_EXPECTED_POOL`이 아니면 풀을 만들지 않고 멈춘다. 이때는 입금
  계약부터 다시 배포한다.
- 출발 체인에서는 `NU54_RPC_URL`로 `testnet-forge.sh`에 RPC를 준다. 저장소에는 출발 체인 RPC를 적지 않았다.
- 가맹점과 지급자 등록은 관리 다중 서명이 직접 보낸다. `DeployOrderEscrow`의 `NU54_MERCHANT_*`는 관리 자리가 이번
  실행이 서명할 수 있는 키일 때만 쓴다.
- `DeployTestTokens.s.sol`은 토큰마다 owner를 따로 받는다: `NU54_USDC_OWNER`(tUSDC), `NU54_USDT_OWNER`(tUSDT),
  `NU54_KRWC_OWNER`(tKRWC). 셋이 겹치면 배포하지 않는다. `testnet-forge.sh`는 값이 없으면 `~/.nu54/testnet-accounts.env`의
  `NU54_ADDR_USDC_OWNER`, `NU54_ADDR_USDT_OWNER`, `NU54_ADDR_KRWC_OWNER`를 쓴다. v1의 `Deploy.s.sol`만
  `NU54_TOKEN_OWNER`를 계속 쓴다.
- GasSponsor의 설정 기간이 열려 있으면 서버(`opsd`)가 그 지점의 결제를 켜지 않는다. 배포 스크립트는 마지막 설정 뒤
  `endSetup()`을 부른다.
