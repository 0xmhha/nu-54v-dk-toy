# 계약 관리 권한의 예약·지연·교체 · P06

2026-11-30 설계판. 같은 날 소유자가 승인했고 구현했다(16장). **관리 권한으로 바꾸는 설정 가운데 이미 있는 돈이나 주문의 행방을 바꿀 수 있는 것은 예약하고 24시간을 기다린 뒤에야 적용한다. 영향을 받는 당사자는 그 사이에 취소할 수 있다.** 관리 자리(governor·owner)는 교체할 수 있고, 배포 때부터 다중 서명 주소가 맡는다. 계약 안에 다중 서명을 두지 않는다. 대상은 `SettlementV2`, `OrderEscrow`, `GasSponsor`다. v1(`PaymentSettlement`, `MerchantRegistry`)과 P08은 제외한다. 이 문서의 줄 번호는 `origin/main` `72111d3` 기준이다.

## 1. 지금 무엇이 위험한가

세 계약의 관리 주소는 `immutable`이다. 관리 주소가 부른 설정 변경은 그 블록에서 바로 적용된다. 감사에서 Anvil로 다음을 재현했다.

| 계약 | 관리 키 하나로 되는 일 | 증명 |
|---|---|---|
| `SettlementV2` | 가맹점 서명자·수령 주소를 자기 것으로 바꾸고(`rotateMerchant`, `SettlementV2.sol:166`), 환불 서명자도 바꾼 뒤(`rotateRefundSigner`, `:214`) 자기 결제를 만들고 그 가맹점의 환불 적립금에서 환불받아 인출한다. 한 블록에 끝난다 | 감사 작업 `V2GovernorDrainsRefundReserve.t.sol`, `v2_attacks.py` |
| `OrderEscrow` | 기존 가맹점의 서명자를 바꾸면(`configureMerchant`, `OrderEscrow.sol:193`) 열린 주문의 배송 표시와 취소를 새 키가 한다. 행위 서명은 주문 당시가 아니라 **현재** 서명자로 검사한다(`:445`). 중재자를 바꾸면(`setArbiter`, `:186`) 모든 분쟁을 결정한다. 키를 잃으면 교체할 방법이 없다 | 감사 작업 `GovernorSingleKey.t.sol`, `s02_theft.py` |
| `GasSponsor` | 중계자와 허용 행위 목록(`setRelay`, `setActions`, `GasSponsor.sol:82,88`)이 즉시 바뀐다. 소유자는 바꿀 수 없다 | 코드 읽기 |

돈이 관리 키 자신에게 가는 경로는 `SettlementV2`의 환불 적립금 탈취다. `OrderEscrow`에서는 주문의 돈이 그 주문의 지급자 또는 고정된 수령 주소로만 간다(`Order.beneficiary`, `:76`). 대신 관리 키가 구매자와 짜면 물건을 받고 돈도 돌려받게 할 수 있다.

---

## 2. 거래소 계약의 방식을 어디까지 쓰는가

**결정: `ChargeGovernance`의 코드는 재사용하지 않고, 모양만 옮긴 작은 내부 라이브러리를 새로 둔다.** `ChargeGovernance.sol`은 서명자 셋 중 둘, 일시정지 키, 라운드 두 개, 7일 비상 출구를 한 추상 계약에 묶었다(`ChargeGovernance.sol:25-525`). 세 계약의 관리 자리는 주소 하나다. 그 코드를 상속하면 쓰지 않는 서명자·출구 상태가 따라오고, 이미 있는 저장 슬롯이 모두 밀린다.

옮기는 모양은 다음 다섯 가지다.

1. 기다리는 시간 `CHANGE_DELAY = 24 hours`(`:75`)와 적용 기한 `CHANGE_WINDOW = 3 days`(`:77`). 기한이 지난 예약은 무효다. 잊힌 예약이 몇 달 뒤 장전된 채 남지 않는다.
2. 예약 사건에 변경의 종류와 인자 전체를 싣는다(`ChangeProposed`, `:128`). 감시자가 체인만 보고 무엇이 바뀌는지 안다.
3. 넓히는 변경만 기다리고, 좁히거나 멈추는 변경은 바로 적용한다(`:14-15`).
4. 자리를 빼앗기는 키는 자기 교체를 취소할 수 없다(`:17-19`). 새 설계에서는 중재자와 중계자 교체에 적용한다.
5. 취소 서명은 누구나 제출할 수 있다(`cancelProposal`, `:251`). 서명 키에 가스가 없어도 된다.

새 라이브러리 `src/governance/DelayedChanges.sol`은 `internal` 함수만 둔다. 각 계약은 자기 상태 변수 **맨 끝**에 라이브러리의 저장 구조를 선언한다. 그래서 이미 있는 슬롯 번호가 바뀌지 않는다.

```solidity
// 예약 한 건. key = keccak256(abi.encode(kind, 인자...)), 같은 key는 한 번에 하나만 기다린다.
struct Pending { uint64 scheduledAt; uint64 serial; }
// changeId = keccak256(abi.encode(key, serial)): 취소 서명은 이 예약 한 건에만 묶인다.
```

예약은 key 하나에 하나만 기다린다. 기다리는 중에 같은 key를 다시 예약하면 거절한다. 적용·취소·기한 경과 뒤에는 새 `serial`로 다시 예약할 수 있다. `serial`이 바뀌므로 이전 예약에 대한 취소 서명은 새 예약에 쓰이지 않는다. 취소 서명에 만료 시각을 넣지 않는다. 그 서명이 할 수 있는 일은 그 예약 한 건을 멈추는 것뿐이다.

---

## 3. 함수별 결정

### 판정 기준

**이미 있는 돈·주문·서명이 향하는 곳을 바꿀 수 있으면 예약한다. 새 거래를 멈추기만 하거나, 새로 들어오는 대상만 만들면 바로 적용한다.** 예약한 변경은 적용 함수의 이름과 인자를 그대로 쓴다. 적용 함수가 이름을 유지하면 서버의 호출 코드와 이미 있는 시험이 대부분 그대로 남는다.

### SettlementV2

| 함수 | 결정 | 이유 |
|---|---|---|
| `registerMerchant` | 즉시 | 새 `merchantId`만 만든다. 기존 가맹점의 버전·적립금을 건드리지 않는다(`:152`가 기존 id를 거절) |
| `rotateMerchant(merchantId, nextSigner, nextBeneficiary, openDigests)` | **예약**: `scheduleMerchantRotation(merchantId, nextSigner, nextBeneficiary)` → 24h → 같은 이름의 `rotateMerchant`가 적용 | 탈취 1단계다. `openDigests`(유예할 열린 견적 목록)는 예약 key에 넣지 않고 적용 때 받는다. 기다리는 동안에도 견적이 발급되므로 목록은 적용 직전에야 확정된다. 이 목록은 옛 서명자가 서명하고 옛 수령 주소를 적은 견적만 살린다(`:376-381`). 관리 키가 목록을 마음대로 넣어도 돈의 행방은 바뀌지 않는다 |
| `revokeMerchantKey` | 즉시 | 그 버전 키로 서명한 견적을 거절하기만 한다. 돈이 움직이지 않는다 |
| `setMerchantActive` | 즉시(끄기·켜기 모두) | 새 결제만 막거나 다시 연다. `refund`는 `active`를 보지 않으므로(`:305-340`) 끈 뒤에도 환불은 된다. 다시 켜도 가맹점이 서명한 견적만 결제된다 |
| `rotateRefundSigner(merchantId, signer)` | **예약**: `scheduleRefundSignerRotation` → 24h → `rotateRefundSigner` | 탈취 2단계다. 적용 때 `refundKeyVersion`이 올라 옛 환불 승인은 모두 죽는다(`:221`, `:311`). 지금은 사건이 없으므로 `RefundSignerChanged(merchantId, signer, version)`을 추가한다 |
| `registerPayer` | 즉시 | 새 세대는 현재보다 커야 하고(`:230`) 잔액 0에서 시작한다. 이전 세대의 잔액과 인출 주소(`escrowWithdrawalAddress[payer][옛 세대]`)는 다시 쓰이지 않는다. 감사의 `test_governorKeyCannotTakeExistingEscrow`가 확인한 성질이다 |
| `deactivatePayer` | 즉시 | 새 결제만 막는다 |
| `depositEscrow` | 즉시 | 관리 주소 자신의 돈을 넣는다 |
| `withdrawEscrow`, `fundRefundReserve`, `settle`, `refund` | 변경 없음 | 관리 권한이 아니다 |
| 새 함수 | `nominateGovernor`, `acceptGovernor`, `cancelChange`, `cancelChangeBySignature`, `pendingChange`(조회) | 아래 4·5장 |

### OrderEscrow

| 함수 | 결정 | 이유 |
|---|---|---|
| `configureMerchant` — 처음 등록 | 즉시 | 주문이 없는 새 가맹점이다. 지금의 첫 호출(`:206`)과 같다 |
| `configureMerchant` — 기존 가맹점 | **예약**: `scheduleMerchantConfiguration(같은 5개 인자)` → 24h → 같은 인자의 `configureMerchant`가 적용 | 서명자·수령 주소·기간을 모두 묶어 한 건으로 예약한다. 인자 검사(`:200-204`)는 예약 때와 적용 때 모두 한다. 그래서 잘못된 기간은 지금처럼 바로 `InvalidParameters`로 거절된다 |
| `setMerchantActive` | 즉시 | 새 주문만 멈춘다(`:224` 주석) |
| `setArbiter` | **예약**: `scheduleArbiter(next)` → 24h → `setArbiter` | 중재자는 모든 분쟁을 결정한다 |
| `lock` | 바뀜: 주문의 서명자를 고정 | 6장 |
| `markDelivered`, `cancel` | 바뀜: 주문에 고정된 서명자로 검사 | 6장 |
| 그 밖의 주문 함수 | 변경 없음 | — |
| 새 함수 | `nominateGovernor`, `acceptGovernor`, `cancelChange`, `cancelChangeBySignature`, `pendingChange`, `orderSigner`(조회) | — |

### GasSponsor

| 함수 | 결정 | 이유 |
|---|---|---|
| `setRelay(relay, false)`, `setActions(..., Kind.NONE)` | 즉시 | 좁히기만 한다 |
| `setRelay(relay, true)`, `setActions(..., SIGNED 또는 USER)` | **예약**: `scheduleRelay`, `scheduleActions` → 24h → 같은 함수가 적용 | `SIGNED`로 올린 행위는 calldata 끝의 주소를 덧붙이지 않는다(`:120-125`). 이 계약을 ERC-2771 forwarder로 믿는 대상에 그 행위를 `SIGNED`로 올리면 중계자가 calldata 끝에 아무 사용자 주소나 붙일 수 있다. 저장소 안에는 이 계약을 믿는 대상이 아직 없다(`src/` 검색). `SIGNED`와 `USER` 사이를 바꾸는 것도 넓히기로 본다 |
| 배포 직후 설정 기간 | **새로 둠**: `setupOpen`이 참인 동안 소유자의 넓히기도 즉시 적용 | 중계자와 목록은 배포 때 한 번 정한다(`DeployGasSponsor.s.sol:23-27`). 설정 기간은 `endSetup()`을 부르거나 첫 `sponsor`·`execute`가 성공하면 끝나고, 다시 열 수 없다. 운영 중인 계약이 설정 기간에 머물 수 없다. 서버는 `setupOpen()`이 참인 GasSponsor를 쓰지 않는다 |
| 새 함수 | `nominateOwner`, `acceptOwnership`, `cancelChange`, `endSetup`, `setupOpen`, `pendingChange` | — |

`GasSponsor` 요청은 길어야 10분이다(`MAX_LIFE`, `:38`). 24시간은 이보다 충분히 길다.

### 시험 토큰의 owner

**결정: `TestUSDC`·`TestUSDC3009`·`TestToken3009`/`TestKRW3009`·`TestChargeUSDC`의 owner는 바꾸지 않는다(교체·지연 없음).**

1. 시험 네트워크 전용이고 실제 가치가 없다. owner가 할 수 있는 일은 발행(`mint`), 신뢰 송신자 지정, 보류 이체 반환(`TestUSDC.sol:90,128,162`)이다. 키가 새면 새 토큰을 배포한다.
2. `TestUSDC`는 호환성 기준에 들어 있다(`compiler-compatibility.json`). 바꾸면 `TestUSDC3009` ABI와 바인딩, 보드·앱 시험의 생성자 인코딩까지 따라 바뀐다(9장).
3. 실제 자산을 다루는 배포로 바뀌면 이 결정을 다시 연다.

---

## 4. 관리 자리의 교체

**결정: 지명 → 24시간 → 새 주소가 수락하는 2단계로 바꾼다.** `governor`(SettlementV2·OrderEscrow)와 `owner`(GasSponsor)는 `immutable`에서 저장 변수로 바뀐다. 조회 함수 `governor()`·`owner()`의 selector와 반환형은 같다. 생성자 인자도 바꾸지 않는다.

- `nominateGovernor(next)`: 현재 관리 주소만 부른다. 0 주소와 자기 자신은 거절한다. 예약과 같이 `CHANGE_DELAY` 뒤부터 `CHANGE_WINDOW` 동안 수락할 수 있다.
- `acceptGovernor()`: `msg.sender == 지명된 주소`일 때만 된다. 오타 주소는 수락하지 못하므로 계약이 잠기지 않는다. 다중 서명 주소는 그 지갑의 거래로 수락한다.
- 기다리는 동안에는 지금 관리 주소가 계속 일하고, 지명을 취소할 수 있다.
- 교체 전에 예약된 다른 변경은 무효가 되지 않는다. 새 관리 주소는 `cancelChange`로 그 변경을 멈출 수 있다.
- `GasSponsor`의 설정 기간 안에는 지명이 기다리지 않는다. 배포자 EOA가 설정을 마치고 다중 서명 주소를 지명하면 그 지갑이 바로 수락할 수 있다.

**다중 서명 주소 안의 정족수를 잃으면 계약 수준에서는 되찾을 수 없다.** 지명은 현재 관리 주소만 할 수 있다. 개별 서명 키 분실은 다중 서명 지갑 안에서 서명자를 바꿔 해결한다. 정족수 전체 분실에 대한 별도 복구 자리를 둘지는 소유자 결정 사항이다(12장).

---

## 5. 취소 권한과 끝없는 취소

### 누가 무엇을 취소하는가

| 예약 | 관리 주소 | 영향받는 당사자 | 취소할 수 없는 쪽 |
|---|---|---|---|
| SettlementV2 가맹점 서명자·수령 주소 교체 | 가능 | 그 가맹점의 현재 서명자(`merchantKeys[id][keyVersion].account`), 서명으로 | — |
| SettlementV2 환불 서명자 교체 | 가능 | 그 가맹점의 현재 서명자 | 현재 환불 서명자(교체되는 키) |
| OrderEscrow 기존 가맹점 설정 변경 | 가능 | 그 가맹점의 현재 서명자(`merchants[id].signer`) | — |
| OrderEscrow 중재자 교체 | 가능 | 없음 | 현재 중재자(교체되는 키) |
| GasSponsor 중계자 추가·행위 넓히기 | 가능 | 없음 | 중계자 |
| 관리 주소 지명 | 가능 | 없음 | — |

가맹점 서명자는 EIP-712 `ChangeCancel(bytes32 changeId)`에 서명한다. 이 타입 해시는 견적·행위 타입과 겹치지 않는다. 서명은 누구나 `cancelChangeBySignature(changeId, signature)`로 낼 수 있다. 서명 검사는 기존 `_recover`(low-s, v 27/28)를 그대로 쓴다.

### 끝없는 취소는 막을 수 있는가

관리 주소는 예약한 쪽이다. 자기 예약을 계속 취소해도 자기 변경만 멈춘다. 영향받는 당사자가 계속 취소하는 것은 **설계가 노린 거부권**이다. 거부권이 문제가 되는 경우는 가맹점 서명자 키가 공격자에게 넘어가 자기 교체를 계속 막을 때뿐이다.

**결정(소유자 확인 필요, 12장 1번): 가맹점 거부권은 절대적이다. 키가 넘어가 거부권을 남용하면 그 가맹점을 끄고 새 `merchantId`로 등록해 복구한다.** 끄기와 새 등록은 모두 즉시 된다.

- SettlementV2: 끈 가맹점도 환불은 계속된다. 다만 환불 적립금은 꺼낼 함수가 없어 옛 id에 남는다(`fundRefundReserve`만 있음). 넘어간 서명자 키로는 그 적립금을 가져갈 수 없다. 환불은 원래 지급자에게만 간다(`:325-330`).
- OrderEscrow: 옛 id의 열린 주문은 6장의 고정 서명자를 따른다. 넘어간 키가 할 수 있는 일은 구매자 환불과 배송 표시다. 배송 표시가 거짓이면 구매자가 분쟁을 걸 수 있다.
- 거부권은 하나의 예약에만 묶인다. 다른 가맹점이나 다른 종류의 변경을 막지 못한다.

다른 길도 있다. 관리 주소가 키를 폐기(`revokeMerchantKey`)하면 그 키의 거부권도 없애는 방식이다. 이 길에서는 키가 넘어간 경우에도 가맹점 id를 유지한 채 24시간 안에 복구한다. 대신 관리 주소 혼자서 "폐기 → 24시간 → 교체"로 가맹점을 가져갈 수 있다. 감사가 증명한 탈취가 하루 늦게 다시 열린다.

### 키 하나가 새거나 사라졌을 때

| 자리 | 상태 | 지금 | 바뀐 뒤 | 누가 복구하는가 |
|---|---|---|---|---|
| SettlementV2 governor | 샘 | 한 블록에 환불 적립금 탈취 | 가맹점 변경은 24시간 공개 대기, 가맹점 서명자가 취소한다. 즉시 할 수 있는 일은 새 가맹점·지급자 등록, 끄기, 키 폐기(새 거래 정지)뿐이다 | 다중 서명 지갑이 서명자를 교체하거나 새 주소를 지명한다 |
| 〃 | 잃음 | 영구히 교체 불가 | 다중 서명 지갑 안에서 서명자 교체. 정족수 전체 분실은 복구 불가(12장 5번) | 다중 서명 서명자들 |
| SettlementV2 가맹점 서명자 | 샘 | 관리 주소가 즉시 교체한다. 키는 옛 수령 주소로 가는 견적에만 서명할 수 있다 | 교체를 24시간 뒤에 적용한다. 공격자가 거부하면 새 id로 옮긴다 | 관리 주소 |
| 〃 | 잃음 | 즉시 교체 | 아무도 취소하지 않으므로 24시간 뒤 교체 | 관리 주소 |
| SettlementV2 환불 서명자 | 샘 | 적립금 한도 안에서 원래 지급자에게만 환불 | 같음. 교체는 24시간 뒤. 교체되는 키는 취소할 수 없다 | 관리 주소, 가맹점 서명자가 확인 |
| 〃 | 잃음 | 즉시 교체 | 24시간 뒤 교체. 그동안 환불이 멈춘다 | 관리 주소 |
| OrderEscrow governor | 샘 | 열린 주문의 결과를 바꾸고 모든 분쟁을 결정한다 | 가맹점 변경은 가맹점 서명자가 취소한다. 열린 주문은 서명자가 고정되어 영향이 없다. 중재자 교체는 24시간 공개 대기 뒤 적용된다(남는 위험, 11장) | 다중 서명 지갑 |
| 〃 | 잃음 | 영구히 교체 불가, 가맹점·중재자도 못 바꿈 | 위 SettlementV2 governor와 같음 | 다중 서명 서명자들 |
| OrderEscrow 가맹점 서명자 | 샘 | 관리 주소가 바꾸면 새 키가 열린 주문까지 맡는다 | 새 주문은 새 키가 맡는다. 옛 주문은 옛 키에 남는다(구매자 환불, 거짓 배송 표시 → 분쟁). 공격자가 거부하면 새 id로 옮긴다 | 관리 주소 |
| 〃 | 잃음 | 즉시 교체, 새 키가 열린 주문을 맡는다 | 24시간 뒤 교체. 옛 주문은 배송 표시를 할 수 없다. `deliverBy`가 지나면 누구나 구매자에게 환불한다(`refundUndelivered`) | 관리 주소 |
| OrderEscrow 중재자 | 샘 | 분쟁 주문을 그 지급자나 수령 주소 중 한쪽에 준다 | 같음. 교체는 24시간 뒤. 교체되는 키는 취소할 수 없다 | 관리 주소 |
| 〃 | 잃음 | 즉시 교체 | 24시간 뒤 교체. 그동안 쌓인 분쟁은 14일이 지나면 구매자에게 환불된다(`refundExpiredDispute`) | 관리 주소 |
| GasSponsor owner | 샘 | 목록 즉시 변경. 교체 불가 | 넓히기는 24시간 공개 대기 | 다중 서명 지갑 |
| 〃 | 잃음 | 목록 영구 고정 | 다중 서명 지갑 안에서 서명자 교체 | 다중 서명 서명자들 |
| GasSponsor 중계자 | 샘 | 목록에 있는 행위만 대신 보낸다. 사용자 서명은 위조할 수 없다 | 같음. 끄기는 즉시 | 소유자 |

---

## 6. 지연 시간과 서명·견적의 수명

**판단: 24시간을 유지한다. 옛 설정으로 만든 서명이 새 설정에 쓰이는 경로는 시간이 아니라 버전 대조로 막힌다.** 지연 시간은 감시자가 알아채고 취소할 시간이다. 각 계약의 오래 사는 서명을 하나씩 확인했다.

| 서명·견적 | 계약이 정한 최대 수명 | 바뀐 설정에서 쓸 수 있는가 |
|---|---|---|
| SettlementV2 가맹점 견적 | 없음. `expiresAt`에 상한이 없다(`:353`) | 쓸 수 없다. 견적에 서명자 버전·수령 주소 버전·수령 주소가 들어 있다. 버전이 지난 견적은 유예 목록에 있을 때만, 옛 수령 주소로만 결제된다(`:372-381`) |
| SettlementV2 환불 승인 | 없음(`:308`) | 쓸 수 없다. 적용 때 `refundKeyVersion`이 오르므로 옛 승인은 거절된다. 서버는 적용 전에 남은 환불 승인을 제출하거나 새로 서명해야 한다 |
| OrderEscrow 견적 | 없음(`:425`) | 쓸 수 없다. `lock`이 현재 버전과 수령 주소를 같다고 요구한다(`:428-431`) |
| OrderEscrow 가맹점 행위(배송·취소) | 없음. 타입에 만료가 없다(`:98-99`) | **지금은 쓸 수 있다.** 그래서 아래 결정을 둔다 |
| OrderEscrow 구매자 행위 | 배송 시각에 묶임(`:102-107`) | 주문의 `confirmer`로 검사하므로 가맹점 설정과 무관하다 |
| GasSponsor 요청 | 10분(`MAX_LIFE`) | 24시간 대기보다 짧다 |

### 열린 주문이 잠긴 설정을 지키는 방법

**결정: 주문마다 서명자 주소를 고정한다.** 키 버전을 저장하는 방식은 고르지 않는다. `lock`이 `orderSigner[merchantId][orderId] = merchant.signer`를 적는다. `markDelivered`와 `cancel`은 이 주소로 검사한다. 수령 주소와 기간은 지금도 주문에 고정되어 있다(`Order`, `:76-86`).

1. 주소를 바로 적으면 버전→주소 이력 매핑이 필요 없다. 저장 비용은 둘 다 주문당 새 슬롯 하나다(약 2만 가스).
2. 새 매핑을 `Order` 구조체 밖에 둔다. `orders(bytes32,bytes32)` 조회의 반환 튜플이 그대로이고, 앱이 읽는 `merchants(bytes32)`의 7개 값(`orderPaymentTrust.ts:81`)도 그대로다.
3. 단점: 키를 잃었을 때 옛 주문의 배송 표시를 못 한다. 키가 넘어갔을 때는 옛 주문에 대한 그 키의 권한이 남는다. 둘 다 돈이 주문의 지급자나 수령 주소 밖으로 가지 않는다. 반대로 지금 방식을 유지하면 교체가 적용될 때 열린 주문 전부의 결과가 새 키에 넘어간다. 그래서 최대 후회가 작은 쪽인 고정을 고른다.

OrderEscrow 중재자는 분쟁마다 고정하지 않는다. 중재자를 잃었을 때 쌓인 분쟁이 14일 동안 멈추고, 그 비용에 비해 얻는 것이 작다(11장).

---

## 7. 저장소·사건·ABI

### 저장 변수(각 계약의 맨 끝에 추가)

| 계약 | 추가 | 비고 |
|---|---|---|
| SettlementV2 | `governor`(immutable에서 이동), `pendingGovernor`, `changes`(`DelayedChanges` 구조) | 기존 15개 변수의 슬롯은 그대로 |
| OrderEscrow | `governor`, `pendingGovernor`, `changes`, `orderSigner` | `arbiter`·`totalHeld`·`entered`·매핑 슬롯은 그대로 |
| GasSponsor | `owner`, `pendingOwner`, `changes`, `setupOpen` | — |

### 사건

- 공통: `ChangeScheduled(bytes32 indexed changeId, bytes32 indexed kind, bytes32 indexed subject, bytes arguments, uint64 readyAt, uint64 lapsesAt)`. `subject`는 가맹점 id이고, 가맹점이 없는 변경은 0이다. 가맹점 감시자는 이 topic 하나로 거른다.
- 공통: `ChangeCancelled(bytes32 indexed changeId, address by)`, `ChangeApplied(bytes32 indexed changeId)`, `GovernorNominated`/`GovernorChanged`(GasSponsor는 `OwnerNominated`/`OwnerChanged`).
- SettlementV2: `RefundSignerChanged(bytes32 indexed merchantId, address signer, uint64 version)` 추가.
- GasSponsor: `SetupEnded()` 추가.
- 기존 사건(`MerchantConfigured`, `ArbiterChanged`, `RelaySet`, `ActionSet`, `MerchantKeyRevoked`, 주문 사건)은 이름·인자가 같고 적용 시점에 낸다.

### ABI

기존 함수의 이름·인자·반환형은 모두 같다. 함수와 사건이 **추가만** 된다. 그래도 ABI 파일의 sha256이 바뀐다. 이 값은 이 저장소에서 결제 경로를 고르는 프로토콜 식별자이므로 9장의 모든 곳이 함께 바뀐다.

### 호환성 검사(`scripts/check_contract_compatibility.py`)

이 검사는 `TARGETS`(`:21-30`)에 있는 계약만 비교한다. p06에서는 `MerchantRegistry`·`PaymentSettlement`·`SettlementV2`·`TestUSDC`다. 계약마다 ABI 정규화 sha256(`:82`)과 저장 배치 sha256(`:83`)을 비교하고, 바이트코드는 비교하지 않는다.

- **잡히는 것**: `SettlementV2`의 `abiSha256`과 `storageLayoutSha256`. 변수가 추가되고 `governor`가 슬롯을 갖기 때문이다.
- **잡히지 않는 것**: `OrderEscrow`, `GasSponsor`는 대상이 아니다.
- **고칠 곳**: `products/p06-stablenet-contracts/compiler-compatibility.json`의 `products.p06.SettlementV2` 두 값. 다시 만드는 명령은 없다. 검사가 실패할 때 출력하는 관측값을 손으로 옮긴다. `TestUSDC`는 3장의 결정에 따라 바뀌지 않는다.
- 같은 변경에서 `.gas-snapshot`도 다시 만든다(`make -C products/p06-stablenet-contracts snapshot`).

---

## 8. 영향받는 당사자는 누가 감시하는가

이 저장소에서 가맹점 견적 서명자와 환불 서명자는 P05가 등록해 둔 별도 서명 실행 파일이다(`settlement-v2.md:24,53`). 관리 주소는 다중 서명 지갑이다. 그래서 가맹점의 거부권은 **관리 키와 다른 키**가 막는 구조다. 운영자 한 사람이 두 키를 모두 다루면 같은 사람이 막는 구조가 된다. 매장이 직접 가진 키로 취소하게 할지는 소유자 결정 사항이다(12장 2번).

P05의 감시 작업은 `ChangeScheduled`를 읽는다. 관리 쪽 기록(`ledger.payout_change`)에 없는 예약이 보이면 운영 경보를 내고, 그 가맹점 서명자로 `ChangeCancel`에 서명해 제출한다. 이 작업은 2단계 구현 범위에 넣는다.

---

## 9. 체인 밖 의존처

모든 경로는 저장소 루트 기준이다. 코드 해시를 소스에 박아 둔 곳은 없다. 코드 해시는 운영 설정과 서명된 배포 프로필에서 오고, 새 배포 때 다시 측정한다. selector 리터럴도 생성 바인딩 밖에는 없다. 아래에서 "변경"은 2단계에서 고쳐야 하는 것이다.

| 위치 | 의존하는 것 | 2단계에서 할 일 |
|---|---|---|
| `products/p05-operations-backoffice/internal/settlement/payout.go:90,108-110,135,139,167-180,186-188` | `rotateMerchant` 한 건으로 끝나는 전환. 적용 블록의 `ValidFrom`, 버전+1, 관리 주소 대조 | 승인 완료 때 `scheduleMerchantRotation`을 보낸다. 기존 서버 24시간 대기(`018_payout_change.sql:109`)와 같은 시점에 시작하므로 전체 지연은 늘지 않는다. 동결 때 지금처럼 `rotateMerchant`를 보낸다. 상태 기계에 예약 거래 해시와 예약 상태를 추가하는 마이그레이션이 필요하다. 적용 뒤 확인은 그대로다 |
| `…/internal/settlement/quote.go:21,24` | `ABIHash`, `EscrowABIHash` 상수 | 새 manifest 값으로 바꾼다 |
| `…/cmd/opsd/commerce.go:162-169`, `cmd/opsd/settlement.go:477` | 위 상수로 프로필 허용 | 상수만 바뀌면 코드는 그대로 |
| `…/internal/settlement/order_actions.go:483`, `order_lock.go:213`, `evidence.go:119`, `operator_deployment.go:100-101`, `operator_evidence.go:15,90`, `order_detail.go:61`, `report.go:103`, `quote_boundary.go:85` | 저장·서명된 ABI 해시 대조 | 코드 변경 없음. 새 배포의 운영 설정과 P07 프로필을 새로 발급한다 |
| `…/internal/settlement/operator_deployment.go:51-52,115-116`, `rental_escrow.go:55`, `refund_console.go:83` | `keccak(eth_getCode)` == 설정 `codeHash` | 코드 변경 없음. 측정값을 갱신한다 |
| `…/internal/settlement/operator_deployment.go:188,198` | `merchants()` 튜플의 `Active`·`BeneficiaryVersion` | 튜플이 그대로이므로 변경 없음. 바인딩은 재생성한다 |
| `…/internal/settlement/order_actions.go:637`, `cmd/opsd/settlement.go:388` | `arbiter()` == `P05_ESCROW_RESOLVER` | 변경 없음. 중재자 교체는 적용 시점에 설정과 함께 바꾼다고 운영 문서에 적는다 |
| `…/internal/settlement/gas_sponsor.go:34,52-56,82,92` | `sponsor`, `relays`, `actions` 조회 | 예약 중인 항목은 `relays`/`actions`에 나타나지 않으므로 변경 없음. `setupOpen()`이 참이면 준비되지 않은 것으로 보는 검사를 추가한다 |
| `…/cmd/opsd/settlement.go:328-331,350-351` | `P05_PAYOUT_GOVERNOR` | 설계 당시에는 변경 없음이었다. 소유자 결정 3B로 없앴다(16장) |
| `…/OPERATIONS-V2.md:9,50`, `settlement-v2.md:54,57,60` | 즉시 전환 설명, 예시 `abiSha256` | 문서 갱신 |
| `…/test/order-flow/testdata/order_flow_anvil_test.go:67` | `namedTokenABI`(OrderEscrow 해시에서 파생) | 다시 계산한다 |
| `packages/protocol/ts/src/commerce-payment.ts:57,58,64` | `settlementAbiSha256`, `orderEscrowAbiSha256`, `namedTokenAbiSha256` | 세 값을 바꾼다. 옛 값만 아는 앱은 새 배포 매장의 결제를 거절한다(`paysThroughEscrow`, `:69`) |
| `packages/contracts-abi/abi/{SettlementV2,OrderEscrow,GasSponsor}.json`, `abi/manifest.json:5,25,29`, `ts/src/*`, `go/{settlementv2,orderescrow,gassponsor}` | 생성 ABI·바인딩 | `python3 tools/generate.py`로 다시 만든다 |
| `packages/contracts-abi/abi/vectors/settlement-v2.json` | 커밋된 Anvil 영수증 | `Paid`/`Refunded` topic은 같다. 다시 만들 필요가 있는지는 확인 안 됨 |
| `products/p07-indexer/internal/chainview/decode.go:26-27` | `v2ABIHash`, `escrowABIHash`; 다른 값은 `ErrUnknownABI` | 두 값을 바꾼다. 새 사건은 주문 사실이 아니므로 무시한다(`order_escrow.go:13-16`) |
| `products/p07-indexer/internal/chainview/rpc.go:64-70`, `generation_rpc.go:24-26`, `pkg/deployment/profile.go:19,21` | 프로필의 코드 해시·ABI 해시 | 코드 변경 없음. 프로필을 다시 발급한다 |
| `products/p02-user-app/src/merchant/orderPaymentTrust.ts:23,81,86-89` | `merchants(bytes32)` 반환이 정확히 7개 값 | `Merchant` 구조체를 바꾸지 않으므로 변경 없음. 주석 `:10-12`와 `README.md:107`(설정 변경 직후 옛 값으로 검증)에 24시간 대기를 반영한다 |
| `products/p02-user-app/src/merchant/customerEntranceDeployment.ts` | `approvedOrderPayment` 주소 고정(현재 비어 있음) | 새 배포를 묶을 때 주소를 넣는다. 코드 해시는 없다 |
| `products/p01-device-firmware/core/src/nu54_install.c:95-113,245-250` | 설치 허가의 `contract`·`merchant_signer`·버전. 견적 버전이 허가와 같아야 함 | 코드 변경 없음. 코드 해시·selector·ABI를 고정하지 않는다. 새 배포 주소와 가맹점 버전 변경 때 보드 허가를 다시 발급하는 것은 지금과 같고, 다만 적용 시점이 24시간 늦다 |
| `products/p10-platform/patches/dependencies/contract-compilers.json:212-222,295-297` | SettlementV2 컴파일러 이전 기록 | 읽는 스크립트가 없다. 갱신 여부는 확인 안 됨(과거 기록으로 둘 것을 권장) |
| `docs/content/commercial/architecture/spending-wallet.md:67-68`, `docs/content/commercial/use-case-review.md:304`, `products/p06-stablenet-contracts/settlement-v2.md:9`, `deployments/README.md:38` | 줄 번호 인용, "관리자만 바꾼다", "역할 키는 고정" | 문서 갱신(`deployments/README.md`는 v1 설명이라 그대로) |

배포 기록 `deployments/8283.json`에는 v1과 `TestUSDC`만 있다. `spending-wallet.md:182`는 OrderEscrow를 "배포하지 않았다"고 적고 있다. 따라서 옛 ABI 해시를 계속 받아 줄 배포는 저장소 기록상 없다. 실제 테스트넷에 기록되지 않은 배포가 있는지는 확인 안 됨이다.

---

## 10. 이미 있는 시험 중 바뀌는 줄

프로젝트 규칙상 아래 줄은 소유자 승인 뒤에만 바꾼다. 줄 수를 줄이도록 설계를 골랐다. 적용 함수 이름을 유지했고, 새 가맹점의 첫 설정을 즉시로 두었고, GasSponsor에 설정 기간을 두었다. 그래서 `setUp`과 픽스처는 모두 그대로다. 바뀌는 것은 **기존 가맹점을 바꾸는 시험 7개**와 Go 시험 1개뿐이다.

| 파일:줄 | 지금 | 깨지는 이유 | 제안 |
|---|---|---|---|
| `products/p06-stablenet-contracts/test/SettlementV2.t.sol:162-175`(`:169`) | `rotateRefundSigner(MERCHANT, vm.addr(123))` 뒤 바로 새 키로 환불 | 예약 없이 적용하면 거절 | 시험 첫 줄 앞에 `settlement.scheduleRefundSignerRotation(MERCHANT, vm.addr(123)); vm.warp(block.timestamp + 24 hours);` 두 줄을 넣는다. `:169` 이하는 그대로 |
| 같은 파일 `:233-259`(`:242`) | `rotateMerchant(MERCHANT, NEXT 키, nextBeneficiary, snapshot)` | 같음 | 시험 첫 줄 앞에 `scheduleMerchantRotation(MERCHANT, vm.addr(NEXT_MERCHANT_KEY), makeAddr("next-beneficiary"))`와 `vm.warp(+24 hours)`를 넣는다. 견적은 그 뒤 시각으로 만들어지고, 나머지 줄은 그대로다 |
| 같은 파일 `:261-274`(`:267`) | 같은 초 전환 | 같음 | 같은 두 줄을 앞에 넣는다. `assertEq(original.issuedAt, block.timestamp)`(`:268`)는 그대로 성립한다 |
| 같은 파일 `:276-291`(`:284`) | 미래 발급 견적 | 같음 | 같은 두 줄을 앞에 넣는다. 이후 warp는 상대 시각이라 그대로다 |
| `products/p06-stablenet-contracts/test/OrderEscrow.t.sol:484-500` | `:490` 서명자를 STRANGER로 바꾸고 `:492-493` 옛 키의 배송 표시가 `InvalidSignature`, `:495` 새 키가 옛 주문을 배송 표시, `:497` 다시 원래 키로 | 예약이 필요하다. 그리고 6장의 고정 때문에 옛 주문은 옛 키가 맡는다 | 앞에 두 예약과 `start += 24 hours; vm.warp(start);`를 넣는다. `:492-495`는 `vm.expectRevert(InvalidSignature)`로 새 키(STRANGER)의 옛 주문 표시가 거절되고, 옛 키의 `oldMark`가 통과한다고 바꾼다. `:490`, `:497`과 `:491`, `:498-499`(옛 견적 거절)는 그대로다. 이름은 `testRotatedStoreKeyTakesNewOrdersAndOpenOrdersKeepTheirKey`로 바꾼다 |
| 같은 파일 `:502-520`(`:505`) | 수령 주소를 바꾸고 바로 새 견적 | 예약이 필요하다 | 앞에 예약과 `start += 24 hours; vm.warp(start);`를 넣는다. `:512` `vm.warp(start + 2 days)`는 옮긴 `start` 기준이라 그대로다 |
| 같은 파일 `:625-635`(`:628`) | 수령 주소·기간 변경 뒤 기존 주문 확인 | 같음 | 같은 앞줄을 넣고 나머지는 그대로 둔다 |
| `products/p06-stablenet-contracts/.gas-snapshot` | 가스 값 | 바이트코드가 바뀐다 | 다시 만든다(`:192-200`, `:223-252`, `:293` 구간이 바뀐다) |
| `products/p05-operations-backoffice/internal/settlement/payout_test.go:234-288`(`TestLoopbackPayoutApprovalAndFinalizedRotation`) | 승인 → 서버 대기 → 한 거래로 `rotateMerchant` → 같은 `txHash`로 버전 2 활성 | 온체인 예약 거래와 24시간 체인 시간이 필요하다 | `:234` 승인 확인 뒤에 예약 거래가 확정됐는지 본다(`pendingChange`). `:250` 서버 대기를 당기는 줄과 짝지어 체인 시간을 24시간 넘긴다. 그런데 `:263`은 "체인 시계가 발급 시계보다 늦은" 경우를 `evm_setNextBlockTimestamp(issuedAt+1)`로 만든다. 체인을 먼저 24시간 앞당기면 이 경우를 만들 수 없다. 이 시험만 쓰는 Anvil을 실제 시각보다 하루 넘게 늦게 띄우고(`--timestamp`), 예약 뒤 `:263`이 앞으로 뛰게 하는 방식을 제안한다. `:275-277`의 `txHash`는 적용 거래를 가리키므로 줄은 그대로다. 다만 이 방식이 공유 픽스처(`anvil_test.go`)와 맞는지는 확인 안 됨 |

깨지지 않는 것으로 확인한 줄은 다음과 같다.

- `OrderEscrow.t.sol:637-648`: 남이 부르면 `Unauthorized`, 기간이 틀리면 `InvalidParameters`. 권한 검사와 인자 검사를 예약 검사보다 먼저 한다.
- `GasSponsor.t.sol` 전체: 설정 기간 안이다. `:219` 끄기는 즉시다.
- `SettlementV2.t.sol:102`의 `governor()`, `TestKRW3009.t.sol:108`과 `TestToken3009.t.sol:137`의 `owner()`.
- Go·TS의 첫 등록 `ConfigureMerchant`와 생성자 호출. 생성자 인자 수는 같다.
- `order_flow_anvil_test.go:306-315`: 설정 기간 안의 즉시 등록이다.
- ABI 해시를 manifest와 비교하는 `order_lock_test.go:33-34`, `order_escrow_test.go:55`, `order-escrow.test.ts:105-106`, `payment-token.test.ts:23`. 시험 줄은 그대로이고 제품 상수만 바뀐다.

---

## 11. 남는 위험

- **관리 주소 혼자 중재자를 24시간 뒤에 바꿀 수 있다.** 교체되는 중재자가 거부하면 넘어간 중재자 키를 영영 못 바꾸므로, 거부권을 주지 않았다. 중재자는 분쟁 주문을 그 주문의 지급자나 수령 주소에만 줄 수 있다. 예약 사건을 본 매장은 열린 주문을 스스로 취소해 구매자에게 돌려줄 수 있다.
- **가맹점 서명자와 관리 주소를 같은 사람이 다루면 거부권이 의미가 없다**(8장).
- **다중 서명 정족수 전체 분실은 복구할 수 없다**(4장).
- **SettlementV2 환불 적립금은 꺼낼 함수가 없다.** 이번 범위 밖이다. 가맹점을 새 id로 옮기면 옛 적립금은 옛 id의 환불에만 쓰인다.
- **OrderEscrow `lock`이 주문당 약 2만 가스 더 쓴다.** GasSponsor나 서버의 가스 상한에 걸리는지는 확인 안 됨이다.

---

## 12. 소유자가 정할 것

| 번호 | 주제 | 선택지 | 권장 |
|---|---|---|---|
| 1 | 넘어간 가맹점 키의 거부권 | A. 거부권 절대, 새 id로 복구 / B. 관리 주소가 키를 폐기하면 거부권도 사라짐 | A. B는 관리 주소 혼자 하는 탈취를 하루 늦게 다시 연다 |
| 2 | 가맹점 쪽 취소 키 | A. 현재 가맹점 서명자(P05가 보관하는 별도 키) / B. 매장이 직접 가진 주소를 가맹점별로 따로 등록 | 2단계는 A. 운영자 내부자가 두 키를 모두 다룰 수 있는 위협까지 막으려면 B를 후속으로 한다. B는 등록 함수와 매장 앱 기능이 늘어난다 |
| 3 | 열린 주문의 서명자 | A. 주문마다 고정(시험 `OrderEscrow.t.sol:492-495` 변경) / B. 지금처럼 현재 서명자 | A. 키를 잃었을 때의 복구는 B가 낫지만, 잘못 적용된 교체가 열린 주문 전부를 넘기지 않는다 |
| 4 | 시험 토큰 owner | A. 그대로 / B. 2단계 교체만(지연 없음) / C. 예약·지연 포함 | A. 가치가 없고, 바꾸면 호환성 기준·바인딩·여러 제품 시험이 같이 바뀐다 |
| 5 | 정족수 전체 분실 | A. 받아들이고 다중 서명 지갑의 서명자 교체에 맡김 / B. 별도 복구 자리(예: 7일 대기 지명) 추가 | A. B는 자리가 하나 더 생기고 그 자리의 유출이 새 위험이 된다 |
| 6 | 옛 ABI 해시 | A. 상수를 새 값으로 교체 / B. 전환 기간에 옛 값과 새 값을 모두 허용 | A. 저장소 기록상 옛 해시로 운영 중인 배포가 없다(9장). 기록되지 않은 배포가 있으면 B |

**2026-11-30 소유자 결정.** 1은 A(관리 주소가 키를 폐기해도 거부권은 남는다), 3은 A, 5는 A, 6은 A다. 2는 지금은 A(가맹점의 현재 서명자)이고, 매장이 직접 가진 취소 주소를 가맹점별로 따로 등록하는 것은 **다음 단계로 미룬다**. 4는 토큰 코드를 바꾸지 않되 배포 스크립트가 토큰마다 owner를 따로 받게 한다(공유하는 `NU54_TOKEN_OWNER`를 없앤다).

---

## 13. 배포 스크립트(2단계, 같은 브랜치)

지금은 `DeployGasSponsor.s.sol`만 있고, 그마저 매장 하나를 다룬다. SettlementV2, OrderEscrow, TestKRW3009, 거래소 계약의 배포 스크립트는 없다. 계약 묶음마다 하나씩 둔다. 역할 주소는 환경 변수로 받고, 겹치는 역할과 0 주소는 거절하고, 배포 뒤 역할을 읽어 기대값과 비교한다.

| 스크립트 | 입력 | 배포 뒤 읽어 확인할 것 |
|---|---|---|
| `script/DeploySettlementV2.s.sol` | `NU54_V2_ASSET`, `NU54_V2_GOVERNOR`(다중 서명), `NU54_V2_DIRECT` | `governor()`, `pendingGovernor() == 0`, `asset()`, `directEnabled()`, 체인 8283 |
| `script/DeployOrderEscrow.s.sol` | `NU54_ESCROW_ASSET`(TestUSDC3009 또는 TestKRW3009), `NU54_ESCROW_GOVERNOR`(다중 서명), `NU54_ESCROW_ARBITER`(다중 서명 또는 분리된 키) | `governor()`, `arbiter()`, 두 역할이 다름 |
| `script/DeployGasSponsor.s.sol`(수정) | 지금 입력에 `NU54_SPONSOR_OWNER`(다중 서명)를 최종 소유자로 받음. 브로드캐스트는 배포자 | 목록 설정 → `nominateOwner(다중 서명)` → `endSetup()`. 그 뒤 `setupOpen() == false`, `pendingOwner()`, 목록을 확인한다. 다중 서명 지갑은 따로 `acceptOwnership()`을 보낸다 |
| `script/DeployTestTokens.s.sol`(수정) | `TestKRW3009` 추가 | `owner()` |
| `script/DeployCharge.s.sol` | `ChargeGovernance`의 `Keys`(일곱 키), 국고 주소, 환율 범위 | 일곱 키와 국고 주소가 서로 다름, `signers(i)` |

가맹점 등록은 스크립트가 하지 않는다. 관리 주소가 다중 서명 지갑이기 때문이다. 스크립트는 보낼 calldata만 출력한다.

### 배포 전에 스크립트가 거절하는 것(2026-11-30, Anvil 재시험 뒤)

`61bf992`를 Anvil에서 다시 시험했더니 다섯 가지 잘못된 입력이 통과했다. 스크립트가 이제 각각을 배포 전에 거절한다. 절차는 [`script/README.md`](../../../../products/p06-stablenet-contracts/script/README.md)의 "배포 순서"에 있다.

| 통과했던 것 | 이제 하는 일 |
|---|---|
| 중계자를 행위보다 먼저 등록해, 중계자의 대납 호출 하나가 설정 기간을 반쯤에서 닫았다(4건 중 2건 뒤) | 출력하는 설정 거래가 행위 → 중계자 → `endSetup()` 순서다. 다중 서명은 이 순서로, 묶을 수 있으면 한 거래로 보낸다. 첫 중계자 등록과 `endSetup()` 사이에 중계자가 설정을 닫는 틈은 남지만, 그때 행위는 모두 들어가 있다 |
| 다른 계약의 자리와 겹치는 주소(escrow governor = SettlementV2 governor, 스폰서 소유자 = SettlementV2 governor, 중계자 = 달러 토큰 owner, 원화 토큰 owner = tKRWC owner, 달러 토큰 owner = 배포 계정) | 앞 단계 계약을 주소로 받아(`NU54_SYSTEM_*`) 그 자리를 체인에서 읽고, 새 자리와 겹치면 멈춘다. 허용하는 겹침은 한 운영자의 escrow끼리 governor와 arbiter를 같이 쓰는 것뿐이다. 시험 토큰 스크립트는 보내는 계정이 owner이면 멈춘다 |
| 코드만 있고 아무 거래도 보낼 수 없는 계약을 governor로 받았다 | 자리 확인. 배포자가 `SeatCheck`(`src/governance/SeatCheck.sol`)를 먼저 배포하고, 자리를 맡을 지갑마다 그 지갑에서 `confirm()`을 보낸다. 스크립트는 `confirmed(seat)`가 거짓이면 멈춘다. 특정 지갑 제품에 기대지 않는다. **지갑의 정족수는 확인하지 않는다(서명자 하나인 지갑도 통과한다).** 확인하는 것은 "이 자리가 거래를 보내는 것이 관찰됐다"뿐이다 |
| 다른 사람이 배포한 같은 코드의 TestUSDC3009를 SettlementV2 자산으로 받았다 | 자산의 owner가 `NU54_USDC_OWNER`이고 `NU54_SYSTEM_TOKENS`에 든 토큰이어야 한다. escrow의 달러 토큰은 owner를 배포 전에 확인하고, SettlementV2의 자산과 같아야 한다 |
| 충전 풀 단계가 운영자의 두 입력(자기 키와 `NU54_CHARGE_DEPOSIT_KEYS`)을 비교해, 같은 틀린 견적 키를 두 곳에 넣으면 통과했다 | 입금 단계가 입금 계약을 체인에서 다시 읽어 `deployments/charge-deposit.json`에 쓴다. 풀 단계는 입금 계약 주소·체인·풀 주소를 이 파일에서 읽고, 키·금고·환율·최소 금액·풀 배포 계정과 nonce·원화 자산이 다르면 멈춘다. 사람이 다시 입력하는 값이 없다 |

`NU54_ALLOW_KEY_SEATS=true`(로컬·시험 실행)는 키 자리를 받고, 자리 확인을 하지 않고, 앞 단계 계약을 생략하게 하고, 배포 계정이 다른 계약의 자리를 갖는 것을 허용한다. 공개 시험망 배포에는 주지 않는다. 2026-12-01 소유자 결정으로 StableNet 시험망 배포에 한해 이 값을 주고 자리마다 따로 둔 키를 쓴다([시험망 배포 절차서](../../../../products/p06-stablenet-contracts/deployments/stablenet-testnet-runbook.md)). 운영망은 다중 서명이다.

---

## 14. 2단계 시험 계획

### 단위 시험(새 파일 `test/DelayedGovernance.t.sol`, 계약마다 같은 틀)

- 예약한 변경마다: 예약 → 즉시 적용 거절(`InvalidTime`) → `readyAt - 1`초에 거절 → `readyAt`초에 적용 → `lapsesAt`초에 적용 → `lapsesAt + 1`초에 거절.
- 예약과 다른 인자로 적용하면 거절. 같은 key를 기다리는 중에 다시 예약하면 거절. 적용 뒤 같은 예약을 두 번 적용하면 거절.
- 취소: 관리 주소, 가맹점 서명자의 서명(다른 사람이 제출)은 통과한다. 다른 가맹점 서명자, 교체되는 환불 서명자, 교체되는 중재자, 중계자, 제3자는 `Unauthorized`. 이전 예약에 대한 취소 서명은 새 `serial`에 쓸 수 없다.
- 관리 주소 교체: 지명 → 24시간 전 수락 거절 → 다른 주소의 수락 거절 → 수락 → 옛 주소의 모든 관리 함수 거절. 지명 취소. 기한 지난 지명 수락 거절.
- GasSponsor: 설정 기간에는 즉시 적용. `endSetup` 뒤와 첫 `sponsor` 성공 뒤에는 넓히기가 예약을 요구하고, 좁히기는 즉시. 설정 기간은 다시 열리지 않는다.
- OrderEscrow 고정 서명자: 교체 뒤 옛 주문은 옛 키만, 새 주문은 새 키만 배송·취소한다. 첫 등록은 즉시다.
- 즉시로 남긴 함수(`registerMerchant`, `registerPayer`, `deactivatePayer`, `setMerchantActive`, `revokeMerchantKey`)가 예약 없이 동작하는지 확인한다.
- 불변식: 기존 `Invariant.t.sol`·`EscrowInvariant` 계열에 "예약 없이 서명자·수령 주소·환불 서명자·중재자가 바뀌지 않는다"를 추가한다.

### 감사 증명 다시 돌리기

| 증명 | 기대 결과 |
|---|---|
| `V2GovernorDrainsRefundReserve.t.sol` | 같은 블록의 `rotateMerchant`·`rotateRefundSigner`가 거절되고 적립금이 그대로다. 예약 뒤 가맹점 서명자가 취소하면 24시간 뒤에도 적용이 거절된다 |
| `v2_attacks.py`(Anvil) | 같은 결과를 거래 영수증으로 확인한다. `evm_increaseTime`으로 24시간을 넘긴다 |
| `GovernorSingleKey.t.sol` | 기존 가맹점 설정 변경과 `setArbiter`가 즉시 거절된다. 예약이 적용돼도 열린 주문은 옛 서명자를 따른다. 중재자 교체는 24시간 공개 대기를 거친다 |
| `s02_theft.py`(Anvil) | 같은 결과. `ChangeScheduled` 사건이 가맹점 id topic으로 걸러지는지도 확인한다 |

### 체인 밖

- P05: 예약 거래 → 체인·서버 대기 → 동결과 적용 → 확정 뒤 활성. 예약이 취소된 경우와 기한이 지난 경우는 보류 상태로 둔다.
- 감시 작업: 관리 쪽 기록에 없는 예약을 경보하고 취소 서명을 낸다.
- `make -C packages/contracts-abi test`, P07 `decode`·`order_escrow` 시험, P02 `orderPaymentTrust` 시험, `scripts/test_order_flow.py`를 돌린다. 에뮬레이터 e2e는 묶음마다 한 번 돌린다.

## 15. 2단계 규모 추정

| 영역 | 파일 | 대략의 줄 |
|---|---|---|
| 계약(라이브러리 1, 계약 3) | 4 | +350 |
| 새 Forge 시험·감사 증명 이식 | 3 | +800 |
| 기존 Forge 시험(10장) | 2 + 스냅샷 | 약 ±30 |
| 배포 스크립트(새 3, 수정 2)와 그 시험 | 6 | +400 |
| 생성 ABI·바인딩 | 약 10 | 재생성 |
| P05 전환 작업·마이그레이션·감시·상수 | 약 6 | +350 |
| P07·protocol·P02 상수·주석 | 약 5 | ±20 |
| 문서 | 약 6 | ±80 |

합계는 약 40개 파일, 사람이 쓰는 줄 약 2,000줄이다. 새 시험은 약 60개다. 추정이며 확인 안 됨이다.

---

## 16. 구현한 것과 설계에서 달라진 것 (2026-11-30)

**계약 셋과 라이브러리, 배포 스크립트, P05 전환 작업을 같은 브랜치에 구현했다.** 3장의 함수별 결정과 5장의 취소 권한은 그대로다. 아래는 구현하면서 정하거나 바꾼 것이다.

| 항목 | 구현 | 이유 |
|---|---|---|
| 라이브러리 | `src/governance/DelayedChanges.sol`. 각 계약이 상태 변수 맨 끝에 `Book`을 둔다. 오류는 `ChangeWaiting`, `ChangeNotScheduled`, `ChangeNotReady`, `ChangeLapsed` | 2장 |
| 조회 | 세 계약 모두 `pendingChange(kind, arguments)`가 기다리는 변경의 id와 적용 가능 시각을 준다. `kind`는 `ROTATE_MERCHANT` 같은 공개 상수다 | P05가 예약을 확인할 때 쓴다 |
| 취소 서명 | `changeCancelDigest(changeId)`. 폐기된 키도 그 가맹점의 현재 버전이면 취소한다(12장 결정 1) | — |
| GasSponsor 설정 기간 | 첫 `sponsor`/`execute`가 성공하거나 `endSetup()`을 부르면 닫힌다. 설정 기간의 소유자 지명은 기다리지 않는다 | 목록을 넣은 뒤 바로 닫을 수 있게 |
| P05 전환(소유자 결정 3B) | 서버는 관리 거래에 서명하지 않는다. 두 번째 승인 뒤 `scheduleMerchantRotation`의 받는 계약·호출 데이터·금액 0·체인 번호·설명을 준비해 운영 웹과 `/v2/operations/payout`의 `onChain.schedule`에 보이고, 사람이 다중 서명에서 보낸다. 서버는 확정 블록에서 같은 인자의 `pendingChange`를 읽어 `chain_ready_at`을 적는다. 동결은 서버의 `ready_at`과 `chain_ready_at`이 모두 지나야 한다. 동결한 견적 다이제스트를 넣은 `rotateMerchant`를 `onChain.cutover`로 준비하고, 보낸 거래는 그 예약의 `ChangeApplied`로 찾는다. 다중 서명이 다른 유예 목록을 보냈으면 동결한 견적이 모두 유예됐는지 확인해 거절한다. `P05_PAYOUT_GOVERNOR`, `P05_PAYOUT_SIGNER`는 없앴고, 키 하나로 보내는 운영 모드는 두지 않았다(종단 시험대가 쓰지 않는다). 마이그레이션 `129_payout_onchain_schedule.sql` | 소유자 결정 3B |
| P05 감시와 자동 취소(소유자 결정 4A) | `ChangeScheduled`(그 가맹점과 관리 자리)를 최신 블록까지 읽고, 서버가 준비한 것(종류와 인자가 같은 열린 요청)이 아니면 `ledger.payout_unknown_change`에 (계약, 변경 id)로 남긴다. 가맹점 변경은 서버가 가진 가맹점의 현재 견적 서명자로 `ChangeCancel`에 서명해 전용 계정 `P05_PAYOUT_CANCEL_ACCOUNT`로 바로 보낸다. 중계 경로를 쓰지 않은 것은 중계 계정의 nonce·임대와 결제 대기열에 취소가 묶이지 않게 하려는 것이다. 다섯 번까지 시도하고, 적용·만료·다른 사람의 취소는 각각 기록하며, 단계마다 `ALERT` 로그를 낸다. 적용 가능 시각 1시간 안에 보낸 취소는 `LATE`로 알린다(그 시각에는 적용 거래가 먼저 들어갈 수 있다). 관리 자리의 변경은 가맹점이 취소할 수 없어 알림만 남긴다. 감시 커서는 계약마다 하나라서, 2026-12-01부터 계약의 예약을 가맹점 구분 없이 읽고 그 가맹점을 쓰는 지점에 기록한다(전에는 같은 계약의 두 번째 지점이 첫 지점이 읽은 범위의 자기 예약을 놓쳤다) | 소유자 결정 4A |
| GasSponsor 설정 확인 | `opsd`는 설정 기간이 열린 GasSponsor를 쓰는 지점을 켜지 않고, 소유자가 `endSetup()`을 불러야 한다고 기록한다(`CheckSponsor`) | 소유자 결정 2A |
| 배포 스크립트 | `DeploySettlementV2`, `DeployOrderEscrow`(TestKRW3009, 신뢰 등록, 가맹점 등록 포함), `DeployCharge`(체인 번호로 입금 계약 또는 풀, 풀은 입금 계약의 키 목록과 같아야 한다), `DeployGasSponsor`(생성자에서 소유자 다중 서명, 설정은 소유자의 거래로 출력하거나 키 소유자가 보냄, 배포 계정은 어느 순간에도 자리가 없다), `DeployTestTokens`(토큰마다 owner). 공통 입력 검사는 `script/DeployChecks.sol`. 시험은 `test/DeployScripts.t.sol` | 13장, 독립 Anvil 검증의 지적 |

남은 것: `DeployGasSponsor`의 소유자 자리도 다른 자리와 같은 검사(코드가 있고 `SeatCheck`에 확인한 지갑)를 한다. 기존 시험 `GasSponsor.t.sol:263-282`는 `NU54_ALLOW_KEY_SEATS`를 주고 키 소유자로 돌린다. 배포 전 검사는 13장 끝에 있다. 매장이 직접 가진 취소 주소는 다음 단계다(12장 결정 2). OrderEscrow 가맹점의 예약은 아직 감시하지 않는다(P05 전환 작업이 SettlementV2 지점만 다룬다).

---

## 17. 돈이 나갈 길이 없던 세 곳 (2026-11-30)

감사가 증명한 결함 셋을 고친다. **이미 되는 경로는 그대로 두고, 새 동작은 새 함수나 지금 되돌려지는(또는 돈이 멈추는) 경로에서만 일어나게 한다.** 그래서 기존 함수를 직접 부르는 서버·앱·시험은 같은 결과를 받는다. 이 장의 줄 번호는 `origin/main` `d6e048d` 기준이다.

### A. SettlementV2 환불 적립금과 직접 보낸 토큰

**결함.** 적립금은 `fundRefundReserve`(`SettlementV2.sol:361`)로만 늘고 `refund`(`:408`)로만 준다. 환불은 결제액 안에서만 되므로(`:419`) 쓰이지 않은 적립금은 영영 남는다. 키가 새어 새 `merchantId`로 옮긴 가맹점(12장 결정 1)의 옛 적립금도 같다. 계약 주소로 직접 보낸 토큰은 어느 장부에도 없고 꺼낼 함수도 없다(감사 `V2RefundReserveNoExit.t.sol`).

**환불을 낼 수 있는 기간의 한도.** 계약에는 없다. `refund`는 승인의 `expiresAt`만 보고(`:411`) 상한을 두지 않으며, 지난 결제도 언제든 환불할 수 있다. 이 저장소에서 환불 승인에 서명하는 곳은 P05 작업자뿐이고, 승인 하나의 수명은 90초다(`products/p05-operations-backoffice/internal/settlement/worker.go:368`). 계약에 수명 상한을 넣으면 지금 받아들이는 긴 `expiresAt` 승인을 거절하게 되므로 넣지 않는다. 대신 인출 대기를 **7일**(`RESERVE_WITHDRAWAL_DELAY`)로 둔다. 정직한 환불이 깨지지 않는 이유는 셋이다.

1. 인출 요청 전에 서명된 서버 승인은 90초 뒤 만료되므로 7일 대기 안에 끝난다.
2. 대기 중에 들어오는 환불은 그대로 지급된다. 인출은 실행 때 적립금이 요청액 이상이어야 하므로 환불이 먼저다.
3. 실행 뒤에 서명할 환불은 서버가 서명 전에 적립금을 읽고, 모자라면 서명하지 않고 보류한다(`worker.go:375-381`). 지금 적립금이 모자랄 때와 같은 경로다. 7일은 요청 사건을 본 운영자가 승인 대기열을 비우거나 인출을 취소할 시간이다.

**(a) 가맹점의 미사용 적립금 인출.** 그 가맹점의 현재 수령 주소가 `requestReserveWithdrawal(merchantId, amount)`를 직접 부른다. 받는 곳은 부른 수령 주소로 고정되고 수령 주소 버전을 함께 적는다. 7일 뒤부터 3일(`CHANGE_WINDOW`) 안에 누구나 `withdrawRefundReserve(merchantId)`를 보낼 수 있다. 실행 때 수령 주소 버전이 그대로이고 적립금이 요청액 이상이어야 한다. 요청한 수령 주소와 governor가 `cancelReserveWithdrawal(merchantId)`로 취소한다. 새 요청은 기다리는 요청을 대체한다.

- **governor 혼자 가져갈 수 없다.** 요청은 수령 주소만 할 수 있다. governor가 수령 주소가 되려면 24시간 공개 예약(`scheduleMerchantRotation`)을 거쳐야 하고 가맹점 서명자가 취소한다(5장). 그 뒤에도 7일 공개 대기가 더 있다. 서명자 키를 잃어 아무도 취소하지 않는 가맹점은 지금도 24시간 뒤 서명자·환불 서명자 교체로 적립금이 위험하다(11장). 이 경로는 그보다 길고 공개적이다.
- **기존 예약 책(`changes`)을 쓰지 않는다.** 같은 책에 넣으면 `cancelChangeBySignature`(`:304`)로 가맹점 서명자가 인출을 막을 수 있고, P05 감시 작업이 서버가 준비하지 않은 가맹점 변경을 그 서명자로 자동 취소한다(`payout.go:321`, `:460`). 별도 기록(`reserveWithdrawals`)을 둔다.

**(b) 키가 새어 버려진 가맹점.** 옛 id의 수령 주소는 그대로 남는다(서명자 교체를 넘어간 키가 거부했으므로). 그 수령 주소가 (a)와 같은 함수로 꺼낸다. 넘어간 서명자 키는 요청·취소·실행 어디에도 쓰이지 않으므로 새 권한이 생기지 않는다. 수령 주소 키까지 샌 경우는 governor 취소로 멈추고, 수령 주소 교체가 적용되면 버전이 달라 실행이 거절된다.

**(c) 직접 보낸 토큰.** 잉여 = 잔액 − (`totalEscrow` + `totalRefundReserve`). governor가 `scheduleSurplusRecovery(to, amount)`로 예약하고 24시간 뒤 `recoverSurplus(to, amount)`로 보낸다. 받는 주소와 금액은 예약 인자에 고정되고, 적용 때 잉여 이상이면 거절한다. 기존 책을 쓰므로 `cancelChange`로 취소하고 `pendingChange`로 조회한다. 가맹점 subject가 0이라 `cancelChangeBySignature`는 지금처럼 `Unauthorized`이고, P05 감시는 이 변경을 사람에게 알리기만 한다(`payout.go:460`의 `CanSign`이 거짓). 받는 곳을 계약에 하나로 고정하는 대신 예약 인자에 둔 것은 생성자 인자를 바꾸지 않기 위해서다(12장 다음 결정).

### B. OrderEscrow 가맹점 행위 서명

**결함.** `OrderDelivered`·`OrderCancel` 타입은 가맹점 id와 주문 id만 담는다(`OrderEscrow.sol:106-107`). 버려진 취소 거래의 서명을 누구나 나중에 쓸 수 있다. 배송이 끝난 주문이나 분쟁 중 주문을 구매자에게 돌려준다(감사 `ActionSignaturesNeverExpire.t.sol`, Anvil `s04_yesterday.py`).

**해결: 서명이 주문의 상태를 담는다.** 타입을 `OrderDelivered(bytes32 merchantId,bytes32 orderId,uint8 state)`, `OrderCancel(bytes32 merchantId,bytes32 orderId,uint8 state)`로 바꾸고, 계약은 저장된 주문 상태로 다이제스트를 만든다. 주문 상태는 Locked → Delivered → Disputed로 한 방향으로만 가고 각 상태에 한 번만 있으므로, 앞 상태에서 만든 서명은 다음 상태에서 쓸 수 없다. 함수 인자와 이름은 그대로다. 옛 형식 서명은 다이제스트가 달라 `InvalidSignature`로 거절된다.

- 주문이 아직 없을 때(`None`) 계약의 `actionDigest`는 Locked로 계산한다. 공유 벡터 시험(`OrderLockVector.t.sol:107-108`)이 주문 없이 다이제스트를 읽고, Go·TypeScript 기본값(Locked)과 같은 파일을 비교하기 때문이다. 그래서 매장 키 보유자가 주문 전에 미리 만든 서명은 그 주문이 Locked인 동안 유효하다.
- **시간 만료는 넣지 않는다(2026-11-30 소유자 결정).** 만료 시각은 서명자가 정하는 값이라 호출 인자나 서명 바이트에 실려야 하고, 그러면 `markDelivered`·`cancel`을 부르는 기존 시험 줄이 모두 바뀐다(아래 "바꿔야 했을 시험 줄"). 상태 결속만으로 증명된 두 공격(배송 뒤 옛 취소, 분쟁 중 옛 취소)은 막힌다. 같은 상태 안에서의 늦은 사용은 남는다(남는 위험).
- **체인 밖.** 가맹점 행위에 서명하는 곳은 P05 서버뿐이다. 보드(`nu54_order.c`)와 휴대전화는 잠금과 구매자 행위만 만든다. Go `orderescrow.ActionDigest`는 가맹점 행위를 Locked 상태로 계산하고, 새 `StoreActionDigest`가 상태를 받는다. 서버(`order_actions.go:279-327`)는 취소에 서명할 때 체인의 주문 상태를 읽어 넣고, 저장된 호출을 다시 검사할 때는 Locked·Delivered·Disputed 중 하나로 서명됐으면 받는다. TypeScript `orderMerchantDigest`는 선택 인자 `state`를 받는다(기본 Locked). 벡터 `order-actions.vectors`를 다시 만든다.

### C. OrderEscrow 출구 없는 상태와 직접 보낸 토큰

**결함.** 주문의 돈은 지급자나 고정된 수령 주소로 송금(push)해야만 나간다(`_push`, `:649`). 토큰이 그 주소를 막으면(코인의 차단 계정, 신뢰가 풀린 거절 모드 수신자) 그 주소로 가는 모든 경로가 되돌려지고, 어떤 상태는 다른 출구가 없다(감사 `BlockedAccountLocksMoney.t.sol`). 직접 보낸 토큰은 꺼낼 함수가 없다(`StrayTokens.t.sol`).

**기존 함수는 지금처럼 되돌린다.** 기존 시험이 "막히면 기다리고 풀리면 같은 호출이 된다"를 확인한다(`OrderEscrowCoin.t.sol:43-71`, `OrderEscrow.t.sol:583-592`, `:661-673`). 기존 함수가 송금 실패 때 적립하면 이 줄들이 깨진다. 그래서 새 진입점 하나를 둔다.

- `closeOrCredit(bytes call)`: 종료 함수 여덟 개(`release`, `withdrawDispute`, `resolve`, `refundExpiredDispute`, `cancel`, `refundUndelivered`, `claim`, `claimBatch`) 중 하나의 호출 데이터를 받아 같은 계약에서 `delegatecall`로 실행한다. 검사·서명·호출자(`resolve`의 중재자)는 그 함수 그대로다. 송금을 먼저 시도하고, 토큰이 거절하면 주문은 닫히고 금액을 `claimable[account]`에 적는다. 송금이 되는 경우 결과는 직접 부른 것과 같다.
- **거절 판정.** 송금과 잔액 확인은 자기 호출 `pushOut`에서 하고, 되돌림 데이터가 있는 실패만 적립한다. 보류 이체(`TestUSDC` 거절 모드)는 `pushOut`이 되돌리므로 토큰에 묶인 돈이 없다. 빈 되돌림(가스 부족 등)은 거래 전체를 되돌리므로 가스를 줄여 적립을 강요할 수 없다.
- **인출은 그 계정 자신에게만 간다(2026-11-30 소유자 결정).** `withdrawClaimable(account)`는 누구나 보낼 수 있고(가스가 없는 보드 계정도 서버나 중계가 대신 보낸다), 돈은 `account`로만 간다. 다른 주소로 보내는 서명 경로는 두지 않는다. 거래소 계약과 같은 규칙이다. 이유는 둘이다. 토큰 발행자가 막은 계정이 다른 주소를 지정할 수 있으면 이 계약이 발행자의 동결을 피해 가는 길이 된다. 그러면 발행자가 이 계약 자체를 막을 수 있고, 그 순간 모든 매장의 열린 주문이 멈춘다. 막힌 계정의 돈은 발행자가 풀 때까지 계약에 남는다. 이 송금은 실패하면 되돌린다.
- **가스 대납 목록에는 넣지 않는다.** `closeOrCredit`과 `withdrawClaimable`은 사용자 서명 없이 누구나 보낼 수 있고, 돈은 그 주문의 당사자에게만 간다. 그래서 보드가 서명할 것이 없고, 운영 서버나 중계 계정이 자기 가스로 바로 보내면 된다. `GasSponsor`의 `SIGNED` 목록(`DeployGasSponsor.s.sol:146-154`)은 보드·휴대전화·매장의 서명이 호출을 허가하는 행위를 위한 것이다. 누구나 부를 수 있는 함수를 넣으면 아무나 매장의 대납 예산을 쓰게 할 수 있고, 이미 배포된 대납 계약에는 넓히기 예약이 필요하다.
- **사건.** `OrderCredited(bytes32 indexed merchantId, bytes32 indexed orderId, address account, uint256 amount)`를 `OrderReleased`/`OrderCancelled` 바로 뒤에 낸다. `ClaimableWithdrawn(account, to, amount)`. P07은 `credited` 사실을 기록하고, P05는 이를 지급 결과로 읽지 않는다(묶음 청구의 결과는 `released`로 정하고, 적립은 경보로 남긴다).
- **직접 보낸 토큰.** A(c)와 같은 규칙이다. 잉여 = 잔액 − (`totalHeld` + `totalClaimable`).

### 기존 함수 중 동작이 바뀌는 것

| 함수 | 바뀌는 입력 | 그 입력이 전에 어떻게 됐나 |
|---|---|---|
| SettlementV2·OrderEscrow `cancelChange`, `pendingChange` | 새 종류 `RECOVER_SURPLUS`의 변경 id·인자 | `ChangeNotScheduled`로 되돌림, 0 반환 |
| OrderEscrow `markDelivered`, `cancel` | 옛 형식 서명 | **받아들였다. 이것이 결함 B다.** 새 형식은 같은 상태에서만 받는다 |
| OrderEscrow `actionDigest`, `DELIVERY_TYPEHASH`, `CANCEL_TYPEHASH` | 모든 입력(반환값) | 서명 타입이 바뀐 결과다(규칙 3) |

그 밖의 기존 함수는 모든 입력에서 같다. 저장 변수는 각 계약 끝에만 붙인다. OrderEscrow의 적립 표시는 transient 변수라 저장 슬롯을 차지하지 않는다.

### 바꿔야 했을 시험 줄(시간 만료, 구현하지 않음)

가맹점 행위에 만료 시각을 넣으면 다음 줄이 바뀐다. 모두 `escrow.actionDigest(typehash, MERCHANT, order)`로 서명하고 `markDelivered`/`cancel(merchantId, orderId, signature)`로 보내는 줄이다. 바뀐 뒤는 `actionDigest(typehash, MERCHANT, order, validUntil)`로 서명하고 `markDelivered(MERCHANT, order, validUntil, signature)`처럼 만료 시각을 함께 보낸다.

- `products/p06-stablenet-contracts/test/OrderEscrow.t.sol:107-108, 115-116, 226-228, 405-407, 419-420, 463, 494-500, 546-548, 586-590, 721`
- `products/p06-stablenet-contracts/test/OrderEscrowCoin.t.sol:60-61`
- `products/p06-stablenet-contracts/test/DelayedGovernance.t.sol:358-359, 415-423, 446-448`
- `products/p06-stablenet-contracts/test/OrderLockVector.t.sol:107-108`
- `packages/protocol/go/orderescrow/orderescrow_test.go:63, 71`, `packages/protocol/ts/test/order-escrow.test.ts:41`

### 남는 위험

- **같은 상태 안의 늦은 사용(시간 만료를 넣지 않기로 한 결정의 대가).** 같은 상태에서 만든 서명은 그 상태가 끝날 때까지 유효하다. Locked에서 서명한 취소가 버려진 뒤, 매장이 물건을 건네고 배송 표시를 보내기 직전에 그 취소가 먼저 들어갈 수 있다. Delivered에서 서명한 취소는 확인 기간이 끝나도 청구 전까지 쓰일 수 있다. 어느 경우든 돈은 그 주문의 지급자에게만 가고, 서명은 매장 키가 그 주문에 만든 것이어야 한다. 서버는 취소 서명을 만든 주문의 배송 표시를 보내기 전에 취소 거래의 결과를 확인해야 한다.
- **적립금 인출이 환불 승인 대기열보다 먼저 실행될 수 있다.** 7일 안에 처리하지 못한 승인은 적립금 부족으로 보류된다. P05가 요청을 감시하고 알리지만(아래 "P05 적립금 인출 감시"), 취소는 사람이 한다.
- **막힌 계정의 적립금은 발행자가 풀 때까지 나가지 않는다.** 소유자 결정이다.
- **토큰이 계약 자신을 막으면** 적립한 돈도 인출되지 않는다. 주문은 닫힌다.
- **잉여의 받는 주소는 governor가 정한다.** 24시간 공개 대기와 취소가 있지만 받는 곳을 고르는 것은 한 자리다.

### P05 적립금 인출 감시 (2026-12-01)

**지급 작업이 요청을 기록하고 단계마다 알린다. 취소는 하지 않는다.** 소유자는 governor의 취소 권한을 남겼지만 자동화를 요청하지 않았고, governor 자리는 다중 서명이라 서버가 그 키를 갖지 않는다. 그래서 서버는 취소 거래를 준비만 하고 보내는 결정은 사람에게 둔다.

- **읽는 곳.** 변경 예약 감시(16장)와 같은 작업, 같은 블록 범위에서 읽는다. 계약의 `ReserveWithdrawalRequested`·`ReserveWithdrawalCancelled`·`RefundReserveWithdrawn`을 가맹점 구분 없이 최신 블록까지 체인 순서대로 읽는다. 키가 새어 버려진 옛 가맹점 id의 적립금도 같은 경로로 나가기 때문이다. P07을 거치지 않은 것은 이 사건이 영수증 사실이 아니고, 같은 계약을 이미 같은 커서(`ledger.payout_watch`)로 읽고 있어서다.
- **기록.** `ledger.payout_reserve_withdrawal`(마이그레이션 `130_payout_reserve_withdrawal.sql`)에 (계약, 거래, 로그 위치)로 계약·가맹점 id·받는 주소·금액·`readyAt`·`lapsesAt`과 지점을 남긴다. 설정된 지점이 쓰지 않는 가맹점 id면 지점은 비운다. 상태는 `waiting` → `due`(인출 가능 24시간 전) → `ready`(누구나 보낼 수 있음)로 가고, `withdrawn`·`cancelled`(취소한 계정을 함께 적는다)·`replaced`(새 요청이 대체)·`lapsed`(기한 경과)·`gone`(재편성으로 사라짐)으로 끝난다.
- **알림.** 새 요청, `due`, `ready`, 끝난 상태마다 `ALERT` 로그를 낸다. `due`와 `ready`는 `LATE`로 시작한다. 하루 전 알림을 둔 것은 다중 서명이 모이는 시간을 남기기 위해서다.
- **화면.** `/v2/operations/payout` 응답의 `reserveWithdrawals`(지점의 최근 20건)와 운영 웹의 지급 주소 변경 화면에 보인다. 기다리는 요청에는 `cancelReserveWithdrawal(merchantId)`의 받는 계약·호출 데이터·금액 0·체인 번호를 `cancel`로 준다.
- **시험.** `TestLoopbackReserveWithdrawalsAreWatched`가 로컬 Anvil과 PostgreSQL에서 기록·알림·화면 응답, 하루 전과 인출 가능 시점의 `LATE`, 인출·준비된 호출로 보낸 governor 취소·대체·기한 경과·재편성, 지점이 없는 가맹점 id를 확인하고, 그동안 취소 계정이 거래를 하나도 보내지 않았는지 본다.

### 구현과 확인(같은 날)

설계대로 구현했다. 줄 번호는 이 브랜치 기준이다.

- **SettlementV2.** `requestReserveWithdrawal`·`cancelReserveWithdrawal`·`withdrawRefundReserve`(`SettlementV2.sol:393-429`), `surplus`·`scheduleSurplusRecovery`·`recoverSurplus`(`:431-450`). 저장 변수는 `reserveWithdrawals` 하나를 끝(슬롯 20)에 붙였다. 슬롯 0-17은 그대로다. 호환성 기록 `products.p06.SettlementV2`의 두 값을 검사가 관측한 값으로 바꿨다.
- **OrderEscrow.** 타입 해시(`OrderEscrow.sol:108-110`), `actionDigest`·`storeActionDigest`(`:373-384`), `closeOrCredit`·`pushOut`·`withdrawClaimable`·`surplus`·`scheduleSurplusRecovery`·`recoverSurplus`(`:566-624`), `_payOut`(`:732`). 적립 표시 `crediting`은 transient 변수다.
- **ABI 해시.** OrderEscrow `88b08ff3…` → `59373002…`, SettlementV2 `ea47b8b9…` → `c1d46923…`, 이름 붙은 토큰 표시 `86151f6a…` → `a6addef8…`. 바꾼 곳은 `quote.go`, `commerce-payment.ts`, P07 `decode.go`, 문서, 그리고 종단 시험대의 `order_flow_anvil_test.go:67`(`namedTokenABI`)이다. 이 기존 시험 줄은 2026-11-30 소유자가 승인했고, 주문 계약의 ABI가 바뀔 때마다 같은 줄을 바꾸는 것도 승인했다(기록은 [traveller-services.md](../traveller-services.md) 9장 1번).
- **P07.** 마이그레이션 `021_order_escrow_credited.sql`이 `credited` 사실을 받고, `escrow_receipt`·`escrow_transaction`이 함께 돌려준다. 재무 일자는 그대로다.
- **Anvil.** `origin/main`과 이 브랜치를 같은 배포 스크립트로 각각 배포하고 같은 증명을 거래로 보냈다. main에서는 결함 일곱 가지가 모두 재현됐고(적립금 10 tUSDC와 직접 보낸 3·2 tUSDC가 남음, 버려진 취소가 배송된 주문과 분쟁 주문을 돌려줌, 막힌 계정의 주문 세 건과 거절하는 구매자의 주문이 닫히지 않음), 브랜치에서는 모두 출구가 열리거나 거절됐다. 이전 재시험 드라이버 네 개는 브랜치에서 결함 A의 판정 한 줄("적립금을 꺼내는 함수가 없다")만 달라졌다.
