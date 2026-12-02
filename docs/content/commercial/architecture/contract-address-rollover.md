# 계약을 다시 배포했을 때 쓰는 쪽 주소 바꾸기: 실행 계획

작성 2026-12-02. 상태: 계획만 있다. 구현하지 않았다(소유자 지시). 다시 배포하는 날 이 문서의 5장을 위에서부터 실행하고, 그 전에 6장의 구현을 끝내 둔다.

이 문서는 [StableNet 시험망 배포 절차서](../../../../products/p06-stablenet-contracts/deployments/stablenet-testnet-runbook.md)의 6장 "배포 뒤 확인과 기록" 3번("서버 설정과 문서의 줄인 주소를 새 기록에 맞춘다")을 실행 가능한 단계로 푼다. 코드에서 가져온 사실에는 `파일:줄`을 붙였다. 줄 번호는 2026-12-02 `feat/testnet-chain-integration` 기준이다. 확인하지 못한 것은 "확인 안 됨"으로 적었다.

## 1. 배경, 목표, 하지 않는 것

### 배경

시험망 계약(SettlementV2, OrderEscrow 둘, GasSponsor, 시험 토큰)은 고칠 수 없다. 결함을 고치거나 설정 자리를 바꾸려면 새로 배포하고 새 주소를 쓴다(절차서 7장). 주소를 읽는 쪽은 넷이다: P07 indexer의 배포 프로필, P05 매장 서버의 지점 설정, P02 폰 앱, 그리고 문서. 지금은 주소가 배포 기록 `products/p06-stablenet-contracts/deployments/8283-v2.json` 한 곳에만 있고, 쓰는 쪽 설정은 `scripts/testnet_consumer_config.py`가 그 기록에서 만든다(`deployments/consumers/8283-v2/`). 앱만 예외로, 주문 결제의 계약 주소를 빌드 상수 `approvedOrderPayment`(`products/p02-user-app/src/merchant/customerEntranceDeployment.ts:29`)로 받게 되어 있다. 이 상수를 쓰면 주소가 바뀔 때마다 앱을 다시 내야 한다.

### 목표

1. **원본은 배포 기록 하나다.** 쓰는 쪽 설정은 모두 생성기로 만들고 손으로 주소를 적지 않는다.
2. **서버는 시작할 때 설정을 읽는다.** P05와 P07은 새 설정 파일을 놓고 다시 시작하면 새 계약을 쓴다. 실행 중 바꾸기는 하지 않는다.
3. **앱은 서명된 설정으로 주소를 받는다.** 운영자 키가 서명하고, 앱에 넣어 둔 운영자 주소로 확인한다. 빌드 상수를 쓰지 않는다.
4. **indexer는 새 계약을 배포 블록부터 새 커서로 읽는다.** 옛 스트림의 커서를 이어 쓰지 않는다.
5. **모르는 ABI 버전은 거절한다.** 설정이 가리키는 계약의 ABI 해시를 쓰는 쪽이 모르면 그 설정을 쓰지 않는다.

### 하지 않는 것

- **옛 계약에 남은 주문은 다루지 않는다(소유자 지시).** 옮기지도, 닫지도, 환불하지도 않는다. 4장 3번의 조회는 막히는지 보려는 것뿐이다.
- 지금 구현하지 않는다. 6장은 구현할 일의 목록과 크기다.
- v1 계약(`8283.json`의 PaymentSettlement)과 기기 셋업 주소(`products/p02-user-app/src/setup/network.ts:10`)는 다루지 않는다. 기기는 셋업 때 적은 주소로만 서명하므로 기기를 다시 셋업하는 별도 절차다(`deployments/README.md` "다시 배포할 때" 5번).
- 충전 계약(Sepolia ChargeDeposit, WonPool, FixedRateProvider)은 다루지 않는다.

---

## 2. 지금 주소가 들어가는 곳

| 쓰는 쪽 | 무엇을 읽나 | 어디서 | 바뀌면 |
|---|---|---|---|
| P07 `indexer chainview` | 계약·자산·코드 해시·ABI 해시·배포 블록과 해시 | `P07_CHAINVIEW_PROFILES` 파일, 시작할 때 한 번(`products/p07-indexer/cmd/indexer/chainview.go:30`) | 새 파일로 다시 시작 |
| P05 `opsd` 결제 | 지점별 계약·자산·코드 해시·스트림·GasSponsor·토큰 | `P05_SETTLEMENT_TARGETS`(`products/p05-operations-backoffice/cmd/opsd/settlement.go:93`) | 새 파일로 다시 시작 |
| P05 `opsd` 견적 | 지점별 계약·자산·서명자·수령 주소·merchantId | `P05_COMMERCE_PROFILES`(`products/p05-operations-backoffice/cmd/opsd/commerce.go:222`) | 새 파일로 다시 시작 |
| P05 배포 승인(선택) | 서명된 배포 프로필 | `P05_SETTLEMENT_DEPLOYMENT_PROFILES`·`_SIGNATURES`·`_APPROVAL_KEY`(`settlement.go:453` `checkSettlementDeployments`) | 새 프로필과 서명 |
| P05 망 목록 | 앱이 쓸 RPC와 토큰 목록 | `P05_NETWORK_LIST_FILE`, 요청마다 읽음(`products/p05-operations-backoffice/COMMERCE.md` "Signed network list") | 새 목록 서명, sequence 올림 |
| P02 앱 주문 결제 | 체인·OrderEscrow·토큰·RPC | 빌드 상수 `approvedOrderPayment`(지금 `undefined`) | 앱 다시 빌드 |
| 문서 | 줄인 주소 | `docs/content` 아래(2026-12-02 기준 8283-v2 주소를 적은 문서 없음, `grep`으로 확인) | 고쳐 씀 |

배포 기록 밖에서 8283-v2 계약 주소를 적은 파일은 생성기의 출력(`deployments/consumers/8283-v2/`)뿐이다(2026-12-02 저장소 전체 검색).

---

## 3. 목표 구조

```
deployments/<chainId>-v<N>.json      배포 기록 (사람이 커밋)
        │  scripts/testnet_consumer_config.py  (체인은 읽기만)
        ├─ consumers/<기록>/deployment-profiles.json ──▶ P07 P07_CHAINVIEW_PROFILES, P05 배포 승인
        ├─ consumers/<기록>/network-list.json ─ opsctl 서명 ─▶ P05_NETWORK_LIST_FILE ─▶ 앱(망·토큰)
        ├─ consumers/<기록>/app-order-payment.json ─ opsctl 서명(6.1) ─▶ P05 배포 설정 파일 ─▶ 앱(주문 결제)
        └─ --merchants <가맹점 파일> ─▶ P05_SETTLEMENT_TARGETS, P05_COMMERCE_PROFILES (저장소 밖)
```

- **식별자는 주소와 배포 블록에서 나온다.** `streamId`는 체인과 계약 주소의 UUIDv5, `generationId`는 거기에 배포 블록을 더한 UUIDv5다(`scripts/testnet_consumer_config.py`). 새 주소는 새 스트림이므로 P07이 새 커서를 배포 블록에서 시작한다. 옛 프로필을 목록에서 빼면 옛 스트림은 더 읽지 않고, 이미 쌓인 기록은 DB에 그대로 남는다.
- **앱의 서명 설정은 망 목록과 같은 방식을 쓴다.** 망 목록은 운영자 키가 EIP-712로 서명하고(`packages/protocol/go/networklist/networklist.go` `Digest`), 앱은 빌드에 넣은 운영자 주소(`products/p02-user-app/src/setup/network.ts:8`, 8283-v2 기록의 `operator`와 같음)로 확인하며 sequence가 줄면 거절한다(`packages/protocol/ts/src/network-list.ts` `readNetworkList`). 배포 설정도 별도 도메인 이름으로 같은 봉투를 쓴다. 키는 하나, 확인 코드는 둘로 늘지 않는다.
- **ABI 확인은 이미 세 곳에 있다.** P07은 모르는 `version`·`abiSha256` 조합을 `ErrUnknownABI`로 거절하고(`products/p07-indexer/internal/chainview/decode.go:94`), P05는 지점의 ABI가 SettlementV2나 OrderEscrow가 아니면 시작하지 않으며(`commerce.go:162`), 앱은 결제 프로필의 `abiSha256`가 아는 값이 아니면 거절한다(`packages/protocol/ts/src/commerce-payment.ts:67` `paysThroughEscrow`). 빠진 것은 세 곳의 상수가 `packages/contracts-abi/abi/manifest.json`과 같은지 보는 시험과, 생성기가 모르는 ABI를 미리 거절하는 단계다(6.3).

---

## 4. 교체 전에 확인할 것

1. **새 배포의 확인이 통과했다.** `python3 script/verify-deployment.py --record deployments/<새 기록>.json --rpc-url $RPC --source-rpc-url $SRPC`가 `0 failed`(절차서 6장 2번).
2. **P07이 시작할 수 있는 노드가 있다.** 2026-12-02 공개 RPC에서는 `chainview`가 시작하지 못했다: 노드의 블록 해시와 go-ethereum이 계산한 해시가 다르고, 배포 블록의 상태가 남아 있지 않다([P07 안내](../../../../products/p07-indexer/README.md#stablenet-시험망-v2-계약-2026-12-02)). 이 두 문제가 풀리기 전에는 5장 4번을 건너뛰고 P05·앱만 바꾼다.
3. **옛 계약에 열린 주문이 없는지 조회만 한다.** `opsd`는 지점에 다른 결제 계약의 열린 주문이 있으면 시작하지 않는다(`products/p05-operations-backoffice/internal/settlement/order_actions.go:720`). 남은 주문을 다루지 않는다는 지시와 이 검사가 부딪치므로, 지점마다 `SELECT count(*) FROM ledger.open_payment_contracts('<branch uuid>')`(읽기 전용)를 돌려 0이 아니면 교체를 미루고 소유자에게 묻는다. 검사 자체는 바꾸지 않는다.

---

## 5. 다시 배포한 날 실행할 단계

각 단계는 앞 단계의 출력만 입력으로 받는다. 중간에 멈추면 그 단계부터 다시 한다.

| 순서 | 할 일 | 명령 또는 파일 | 통과 기준 |
|---|---|---|---|
| 1 | 새 배포 기록을 커밋한다 | `deployments/<chainId>-v<N>.json`(절차서 6장 1번). 기록 이름이 바뀌면 출력 폴더도 바뀐다 | 4장 1번 통과 |
| 2 | 쓰는 쪽 설정을 만든다 | `python3 -B scripts/testnet_consumer_config.py --record deployments/<새 기록>.json` | `consumers/<새 기록>/`에 파일 3개. 다시 돌린 `--check`가 통과 |
| 3 | 가맹점 설정을 만든다 | `... --merchants <운영 가맹점 파일> --merchant-out <서버 설정 폴더>` | `settlement-targets.json`, `commerce-profiles.json` |
| 4 | P07 프로필을 바꾼다 | 새 `deployment-profiles.json`을 `P07_CHAINVIEW_PROFILES`로. 승인 서명을 쓰면 6.2의 도구로 서명해 `P07_CHAINVIEW_SIGNATURES`도 함께 교체. 다시 시작 | `make -C products/p07-indexer test-chainview-testnet PROFILES=<새 파일>` 통과, 로그에 새 generation |
| 5 | P05를 바꾼다 | 3번 파일 둘을 원자적 이름 바꾸기로 놓고 `opsd` 다시 시작 | `make -C products/p05-operations-backoffice test-settlement-testnet TARGETS=… COMMERCE=…` 통과, 시작 로그에 거절된 지점 없음 |
| 6 | 망 목록을 다시 서명한다 | `bin/opsctl network-list sign --in consumers/<새 기록>/network-list.json --last-sequence <직전>` (`--list-sequence`, `--list-issued-at`으로 만든 파일) | 서명 확인 통과, `P05_NETWORK_LIST_FILE` 교체 |
| 7 | 앱 배포 설정을 서명해 놓는다 | 6.1의 `opsctl deployment-config sign --in consumers/<새 기록>/app-order-payment.json --contract "OrderEscrow tUSDC" --last-sequence <직전>` | `P05_DEPLOYMENT_CONFIG_FILE` 교체. 앱이 다음 읽기에서 새 계약을 보임 |
| 8 | 문서를 고친다 | `deployments/README.md`의 표, 줄인 주소를 쓴 `docs/content` 문서 | `make docs-check` 통과 |
| 9 | 끝 확인 | `make testnet-consumer-smoke` | 모두 통과 |

앱은 다시 빌드하지 않는다(6.1이 끝난 뒤의 이야기다). 6.1 전이라면 7번 대신 `approvedOrderPayment`에 `app-order-payment.json`의 한 항목을 넣고 앱을 다시 낸다.

---

## 6. 미리 구현할 일

5장을 그대로 실행하려면 아래가 먼저 있어야 한다. 크기는 비슷한 기존 코드(망 목록, 배포 승인)를 보고 어림한 값이며 확인 안 됨이다.

### 6.1 앱이 받는 서명된 배포 설정

- **형식.** `{v, issuedAt, expiresAt, sequence, chainId, contract, asset, token?, rpc?, abiSha256}`. 필드 이름은 `OrderPaymentPin`(`customerEntranceDeployment.ts:27`)과 같게 둔다. 서명은 망 목록과 같은 EIP-712 봉투에 도메인 이름 `NU54 Deployment Config`.
- **바꿀 파일.**
  - `packages/protocol/go/deploymentconfig/`(새로): `Parse`, `Payload`, `Digest`, `Read`. 망 목록 패키지를 본뜬다.
  - `packages/protocol/ts/src/deployment-config.ts`(새로)와 `index.ts` 내보내기: `readDeploymentConfig(raw, {operator}, now, lastSequence)`.
  - 두 언어가 같이 쓰는 시험 벡터 `packages/protocol/vectors/deployment-config.vectors.json`(새로).
  - `products/p05-operations-backoffice/cmd/opsctl/main.go`: `deployment-config sign` 명령(망 목록 서명 `networkListSign`을 본뜸).
  - `products/p05-operations-backoffice/cmd/opsd/commerce.go`: `P05_DEPLOYMENT_CONFIG_FILE`을 요청마다 읽어 `deployment.config`로 돌려준다(`network.list`와 같은 자리).
  - `products/p02-user-app/src/merchant/orderPaymentTrust.ts`: `orderPaymentPin()`이 빌드 상수 대신 확인한 설정을 받는다. 마지막 sequence는 `walletRead.listSequence`처럼 앱 저장소에 둔다. 빌드 상수는 첫 실행의 기본값으로만 남기거나 지운다(소유자 결정).
  - `products/p02-user-app/src/wallet/walletAdvice.ts`: 설정을 읽어 `buildAdvice`에 넘긴다.
- **시험.** Go와 TS가 같은 벡터를 통과(서명자 다름, 만료, sequence 감소, 모르는 필드, 모르는 `abiSha256` 거절). 앱: 서명이 맞으면 새 계약으로 견적을 확인하고, 틀리면 주문 입구를 닫고 그 사실을 말한다. opsd: 파일이 없거나 틀리면 `UNSUPPORTED_CAPABILITY`.
- **크기.** 새 코드 약 600줄, 시험 약 500줄.

### 6.2 P07 프로필 승인 서명 도구

- `P07_CHAINVIEW_SIGNATURES`는 `NU54-chainview-profile-v1\x00` + Go `json.Marshal(Profile)`에 Ed25519로 서명한 값이다(`products/p07-indexer/pkg/deployment/profile.go:26`). 이 서명을 만드는 명령이 저장소에 없다.
- 바꿀 파일: `products/p05-operations-backoffice/cmd/opsctl/main.go`에 `deployment-profile sign --in deployment-profiles.json --key <승인 키 파일>`. 출력은 generation UUID → 서명 hex 맵. 같은 출력이 P05 `P05_SETTLEMENT_DEPLOYMENT_SIGNATURES`에도 맞는다.
- 시험: 만든 서명을 `deployment.Verify`가 받아들이고, 필드 하나를 바꾸면 거절한다. 약 120줄.

### 6.3 ABI 버전 확인을 한 곳에 묶기

- 생성기: 배포 기록의 결제 계약마다 `manifest.json`의 해시를 쓰고, 세 쓰는 쪽이 아는 해시 집합(아래 상수)에 없으면 파일을 쓰지 않고 멈춘다.
- 상수가 `manifest.json`과 같은지 보는 시험을 둔다: `products/p07-indexer/internal/chainview/decode.go:25-27`, `products/p05-operations-backoffice/internal/settlement/quote.go:21,24`, `packages/protocol/ts/src/commerce-payment.ts:57,58,64`의 `settlementAbiSha256`·`orderEscrowAbiSha256`·`namedTokenAbiSha256`. 지금은 OrderEscrow 하나만 P07 시험이 확인한다(`order_escrow_test.go:55`).
- 새 ABI로 다시 배포하면 이 시험이 먼저 실패한다. 그때는 세 곳의 디코더·검증을 새 버전에 맞추는 코드 변경이 먼저이고, 이 계획만으로는 끝나지 않는다.
- 크기: 생성기 약 30줄, 시험 약 80줄.

### 6.4 P07이 StableNet을 고정할 수 있게 하기

4장 2번의 두 문제다. 블록 해시는 StableNet 헤더의 해시 규칙을 따르는 계산이 필요하고(규칙은 확인 안 됨), 상태는 archive 노드나 상태를 오래 남기는 노드가 필요하다. 체인 신뢰 모델을 바꾸는 일이라 이 계획과 따로 설계한다. 크기는 정하지 않았다.

### 6.5 예상 변경량

| 일 | 새 파일 | 고칠 파일 | 줄(어림) |
|---|---|---|---|
| 6.1 서명된 배포 설정 | 4 | 4 | 1,100 |
| 6.2 프로필 서명 도구 | 0 | 1(+시험 1) | 120 |
| 6.3 ABI 확인 | 1(시험) | 1 | 110 |
| 5장 실행(구현 뒤, 교체 한 번) | 0 | 배포 기록 1, 생성 파일 3, `deployments/README.md` | 손으로 고치는 줄 10 미만 |

---

## 7. 단점과 남는 위험

- **운영자 키 하나에 무게가 실린다.** 망 목록과 배포 설정을 같은 키가 서명하므로, 그 키가 새면 앱이 다른 계약으로 돈을 보내게 할 수 있다. 앱은 계약의 merchant 기록으로 견적을 다시 확인하지만(`orderPaymentTrust.ts`), 계약 자체가 공격자 것이면 그 확인도 공격자 것이다. 빌드 상수는 이 위험이 없다. 운영망 전에는 다중 서명이나 지연 적용이 필요하다.
- **서버를 다시 시작해야 한다.** 실행 중 바꾸기를 하지 않으므로 교체 동안 결제가 잠시 멈춘다. P05 시작은 지점마다 체인을 읽으므로 지점 수에 비례해 늦어진다(`settlement.go:470`, 동시 8개).
- **남은 주문이 교체를 막을 수 있다.** 4장 3번. 이 계획은 막히면 멈춘다.
- **결정적 식별자는 주소를 재사용하는 배포를 구분하지 못한다.** 같은 주소에 다시 배포되는 일(CREATE2 재배포)은 배포 블록이 달라 generation은 바뀌지만 stream은 같다. `script/*.s.sol`에 `salt`로 배포하는 곳은 없었다(2026-12-02 검색). 주소가 같은 재배포가 생기면 스트림 식별자에 배포 블록을 넣도록 생성기를 바꾼다.
