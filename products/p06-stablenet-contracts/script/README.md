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

다섯 스크립트는 역할 주소를 모두 입력으로 받고, 어떤 역할도 배포 계정으로 채우지 않으며, 배포 뒤 역할을 체인에서 다시 읽어
입력과 다르면 실패한다. 관리 자리(governor, owner, arbiter)에는 다중 서명 주소를 넣는다. 설계는
[계약 관리 권한의 예약·지연·교체](../../../docs/content/commercial/architecture/contract-governance.md)에 있다.

| 스크립트 | 보내는 계정(keystore) | 자리에 들어가는 주소 |
|---|---|---|
| `DeploySeatCheck.s.sol` | `deploy-stablenet` | 없음. 관리 자리 지갑이 거래를 보낼 수 있는지 기록하는 `SeatCheck`를 배포한다 |
| `DeploySettlementV2.s.sol` | `deploy-stablenet` | `NU54_V2_GOVERNOR` 다중 서명 |
| `DeployOrderEscrow.s.sol` | `deploy-stablenet`, 신뢰 등록에는 달러 토큰 owner | `NU54_ESCROW_GOVERNOR`, `NU54_ESCROW_ARBITER`는 서로 다른 다중 서명, `NU54_KRW_OWNER`는 원화 토큰 전용 owner |
| `DeployGasSponsor.s.sol` | `deploy-stablenet`(실행의 송신자) | `NU54_SPONSOR_OWNER` 다중 서명이 생성자에서 바로 소유자다. `NU54_SPONSOR_RELAY(S)`는 `sponsor-stablenet` |
| `DeployCharge.s.sol` | 출발 체인 `deploy-base`, StableNet `deploy-stablenet` | 일곱 키와 금고. 중계는 체인마다 `sponsor-base`, `sponsor-stablenet`. 견적 키는 두 체인에서 같은 주소 |

### 배포 순서

StableNet 시험망에서 키 자리로 배포하는 명령, 점검, 확인은 [시험망 배포 절차서](../deployments/stablenet-testnet-runbook.md)에 있다.
`anvil-rehearsal.sh <작업 폴더>`는 같은 순서를 로컬 Anvil 두 체인에서 `testnet-forge.sh`로 돌리고, `verify-deployment.py`는 배포한
계약을 기록과 이 checkout의 빌드에 대해 읽기만 하며 확인한다.

1. `DeployTestTokens.s.sol`로 시험 토큰 셋을 배포한다. 로그의 tUSDC, tUSDT, tKRWC 주소를 이후 단계의
   `NU54_SYSTEM_TOKENS`에 쉼표로 넣는다.
2. `DeploySeatCheck.s.sol`로 `SeatCheck`를 배포하고 주소를 `NU54_SEAT_CHECK`에 둔다.
3. **자리 확인.** governor, arbiter, 스폰서 owner를 맡을 다중 서명 지갑마다 그 지갑에서 `SeatCheck`로 `confirm()`
   (호출 데이터 `0x7022b58e`)을 한 번 보낸다. 다중 서명에서는 다른 거래처럼 제안하고 정족수로 실행한다.
   `cast call <SeatCheck> 'confirmedAt(address)(uint256)' <지갑>`이 0이 아니면 끝난 것이다.
4. `DeploySettlementV2.s.sol`. `NU54_V2_ASSET`은 1번의 tUSDC이고, `NU54_USDC_OWNER`는 그 토큰의 owner로 기대하는 주소다.
5. `DeployOrderEscrow.s.sol`. `NU54_SYSTEM_SETTLEMENT`에 4번의 SettlementV2를 넣는다. 달러 토큰은 그 SettlementV2가
   정산하는 토큰이어야 한다.
6. `DeployGasSponsor.s.sol`. 5번의 escrow를 `NU54_ORDER_ESCROW(S)`에, 원화 토큰(`TestKRW3009`)을 `NU54_SYSTEM_TOKENS`에 더한다.
   출력된 설정 거래를 소유자 다중 서명에서 보낸다(아래 "중계자 순서").
7. `DeployCharge.s.sol`. 출발 체인에서 입금 단계를, StableNet에서 풀 단계를 돌린다(아래 "입금 단계에서 풀 단계로 넘기는
   파일").

### 입력 검사

- **자리 확인.** 관리·소유·중재 자리는 코드가 있는 주소(다중 서명 계약)이고, 3번에서 `SeatCheck`에 `confirm()`을 보낸
  기록이 있어야 한다. 기록이 없으면 `<자리> has not confirmed`로 멈춘다. 코드가 있어도 거래를 보낼 수 없는 계약(오타로 넣은
  토큰이나 다른 계약)은 이 기록을 남길 수 없다. 이 확인은 특정 지갑 제품에 기대지 않고, 호출을 보낼 수 있는 지갑이면 된다.
  **지갑의 정족수는 확인하지 않는다.** 서명자 하나인 지갑도 통과한다. `NU54_SEAT_CHECK`는 이 저장소의 `SeatCheck` 코드와
  같아야 한다(모든 주소를 확인됐다고 답하는 가짜는 거절).
- **다른 계약의 자리.** 각 스크립트는 앞 단계에서 배포한 계약을 주소로 받아 그 자리를 체인에서 읽는다: `NU54_SYSTEM_TOKENS`
  (토큰 owner), `NU54_SYSTEM_SETTLEMENT`(SettlementV2 governor), `NU54_SYSTEM_ESCROWS`(escrow governor·arbiter·토큰
  owner), `NU54_SYSTEM_SPONSOR`(스폰서 owner)와 `NU54_SYSTEM_RELAYS`(그 스폰서의 `relays(relay)`가 참인지 확인). 이번
  실행의 새 자리와 배포 계정이 그중 하나와 같으면 `one address holds two seats: <자리> and <자리>`로 멈춘다. 허용하는 겹침은
  하나다: 한 운영자의 escrow끼리는 governor와 arbiter를 같이 쓴다. SettlementV2는 토큰을, escrow와 스폰서는 토큰과
  SettlementV2를 반드시 받는다. 스폰서가 이미 있을 때(나중에 escrow를 더 배포할 때 등)는 그 스폰서와 중계자도 넣는다.
- **달러 토큰.** 아무나 같은 코드의 토큰을 배포할 수 있으므로, SettlementV2의 자산은 `NU54_USDC_OWNER`가 owner이고
  `NU54_SYSTEM_TOKENS`에 든 토큰이어야 한다. escrow의 달러 토큰은 owner가 `NU54_USDC_OWNER`이고 `NU54_SYSTEM_SETTLEMENT`의
  자산과 같아야 한다. 토큰은 계약이 쓰는 함수도 답해야 한다: SettlementV2는 6자리 tUSDC(`trustedSender`), 주문 escrow와
  충전 입금 계약은 서명 수령(`receiveWithAuthorization`), GasSponsor의 대상은 `LOCK_TYPEHASH`를 답하는 OrderEscrow다.
- `DeployTestTokens`는 보내는 계정이 토큰 owner이면 배포하지 않는다.
- 로컬·시험 실행만 `NU54_ALLOW_KEY_SEATS=true`를 준다. 그러면 키를 자리로 받고, 자리 확인을 하지 않고, 앞 단계 계약을
  생략할 수 있고, 배포 계정이 다른 계약의 자리를 가져도 된다. 넣은 계약과 이번 실행의 자리 사이의 겹침은 그래도 거절한다.

### 중계자 순서

- `DeployGasSponsor`는 배포 계정이 어느 순간에도 자리를 갖지 않게 한다. 생성자에 소유자 다중 서명을 넣고, 소유자와 배포
  계정이 같으면 멈춘다. 설정(매장마다 행위와 토큰의 서명 이체, 그다음 중계자 추가, 마지막에 `endSetup()`)은 소유자의 거래다.
  소유자가 다중 서명이면 스크립트가 받는 계약과 호출 데이터를 순서대로 출력하고, 사람이 그 순서로 다중 서명에서 보낸다.
  지갑이 여러 호출을 한 거래로 묶을 수 있으면 한 번에 보낸다. 소유자가 키인 로컬·시험 실행에서는 그 키로 이번 실행에서 보낸다.
- **중계자는 모든 행위 뒤에 등록한다.** 중계자의 첫 대납 호출이 성공하면 설정 기간이 끝나기 때문이다. 중계자를 먼저
  등록하면 중계자가 실패하지 않는 호출(모르는 주문의 `claimBatch` 등) 하나로 설정을 반쯤에서 닫을 수 있고, 남은 행위는
  예약과 24시간 대기가 필요해진다. 지금 순서에서도 첫 중계자 등록과 `endSetup()` 사이에 중계자가 설정을 닫을 수는 있다.
  그때 행위는 모두 들어가 있고, `endSetup()`이 실패하며, 중계자가 여럿이면 남은 중계자는 `scheduleRelay`로 24시간 뒤에
  더한다. 묶어 보내면 이 틈이 없다.
- 마지막 `endSetup()`까지 보내야(또는 설정이 닫혀야) 서버가 그 스폰서를 쓴다. 그 뒤로 중계자와 행위를 더하려면
  `scheduleRelay`/`scheduleActions`를 보내고 24시간 뒤에 적용한다. `NU54_ORDER_ESCROWS`, `NU54_SPONSOR_RELAYS`에 쉼표로
  여러 매장을 넣는다.

### 입금 단계에서 풀 단계로 넘기는 파일

- `DeployCharge`는 체인 번호를 보고 할 일을 고른다. 출발 체인에서 입금 계약을 먼저 배포한다. 이때 풀 주소는
  `NU54_CHARGE_POOL_DEPLOYER`와 `NU54_CHARGE_POOL_NONCE`로 계산한다.
- 입금 단계는 배포한 입금 계약을 체인에서 다시 읽어 `deployments/charge-deposit.json`(`NU54_CHARGE_HANDOFF`로 바꿀 수
  있고, `deployments/` 아래여야 한다)에 쓴다: 입금 계약 주소와 체인 번호, 가리키는 풀 주소, 풀 배포 계정과 nonce, 원화
  자산과 그 체인, 견적·입금 확인·정지 키와 서명자 셋, 금고, 환율 범위, 최소 금액. 이 파일을 고치지 않고 풀 단계에 넘긴다.
- 풀 단계는 입금 계약 주소, 출발 체인, 풀 주소를 사람이 입력하지 않고 이 파일에서 읽는다. 자기 입력(키, 금고, 환율, 최소
  금액, 풀 배포 계정과 nonce, `NU54_CHARGE_ASSET`)이 파일과 하나라도 다르면 멈춘다. 두 실행에 같은 틀린 견적 키를 넣어도
  파일의 값은 입금 계약에서 읽은 것이라 걸린다. 금고도 두 체인에서 같은 주소여야 한다.
- 다음에 StableNet에서 풀을 배포한다. 배포 계정의 nonce가 그 값이 아니거나 계산한 주소가 파일의 풀 주소가 아니면 풀을
  만들지 않고 멈춘다. 이때는 입금 계약부터 다시 배포한다.

### 그 밖

- 출발 체인에서는 `NU54_RPC_URL`로 `testnet-forge.sh`에 RPC를 준다. 저장소에는 출발 체인 RPC를 적지 않았다.
- 가맹점과 지급자 등록은 관리 다중 서명이 직접 보낸다. `DeployOrderEscrow`의 `NU54_MERCHANT_*`는 관리 자리가 이번
  실행이 서명할 수 있는 키일 때만 쓴다.
- `DeployTestTokens.s.sol`은 토큰마다 owner를 따로 받는다: `NU54_USDC_OWNER`(tUSDC), `NU54_USDT_OWNER`(tUSDT),
  `NU54_KRWC_OWNER`(tKRWC). 셋이 겹치면 배포하지 않는다. `testnet-forge.sh`는 값이 없으면 `~/.nu54/testnet-accounts.env`의
  `NU54_ADDR_USDC_OWNER`, `NU54_ADDR_USDT_OWNER`, `NU54_ADDR_KRWC_OWNER`를 쓴다. v1의 `Deploy.s.sol`만
  `NU54_TOKEN_OWNER`를 계속 쓴다.
- GasSponsor의 설정 기간이 열려 있으면 서버(`opsd`)가 그 지점의 결제를 켜지 않는다. 배포 스크립트는 마지막 설정 뒤
  `endSetup()`을 부른다.
