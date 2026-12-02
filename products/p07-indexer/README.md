# P07 · Indexer and query frontend

> **DF-20260925-02 기준 (2026-09-25):** 이번 12주 사이클의 범위와 설계는 [기획](../../docs/content/products/p07/plan.md) · [SRS](../../docs/content/products/p07/srs.md) · [유즈케이스](../../docs/content/products/p07/use-cases.md) · [설계](../../docs/content/products/p07/design.md)가 정한다. 아래 원문은 DF-20260920-01 기준이며 충돌하면 위 문서를 따른다.

## 개발 (DF-20260925-02)

| 경로 | 내용 |
|---|---|
| `internal/ingest/` | finalized PaymentSettled 수집 루프: 1000블록 단위 `eth_getLogs`, 정산 컨트랙트와 이벤트 topic0만, 오류면 cursor 유지 |
| `internal/store/` | PostgreSQL 저장: 로그 행과 cursor를 한 트랜잭션에, `(txHash, logIndex)` 중복 무시, 조회는 가장 이른 로그와 `duplicate` 표시 |
| `internal/receipt/` | 읽기 전용 조회 API `GET /receipts/{merchant}/{orderId}`: 200 영수증, 404 `NOT_INDEXED`, cursor가 60블록 넘게 뒤처지면 503 `RPC_STALE` |
| `internal/chain/` | JSON-RPC(finalized 헤더, 로그, 블록 시각) |
| `cmd/indexer/` | 서버 진입점. 환경 변수: `P07_DATABASE_URL`(필수), `P07_RPC`, `P07_DEPLOYMENT`, `P07_HTTP_ADDR`, `P07_POLL` |
| `migrations/` | PostgreSQL 스키마(시작할 때 적용) |
| `Dockerfile` | 저장소 루트를 빌드 컨텍스트로 쓰는 이미지 |

```bash
make test                                                   # PostgreSQL 시험은 P07_TEST_DATABASE_URL이 있을 때만
P07_DATABASE_URL=postgres://... make run                    # :8080, 저장소 루트에서 배포 기록을 읽는다
curl localhost:8080/receipts/<merchant>/<orderId>
make docker
```

2026-10-02 테스트넷 실행: 배포 블록부터 finalized까지 따라잡는 데 45초가 걸리지 않았다. 지금까지의 결제 3건(6주차 게이트, 10/1 키오스크 모듈, 10/1 보드)이 모두 조회되었다. 중지했다가 다시 시작하면 저장된 cursor 다음부터 이어 읽었다. 이벤트가 finalized 된 뒤 조회가 되기까지 걸리는 시간(P07-NFR-01, 목표 10초)은 2026-10-02에 쟀다. 소프트웨어 기기로 testnet 결제 1건(`0x238c31…8df7`, 블록 21276884)을 보내고, 수집 DB를 100 ms마다 보다가 행이 생긴 순간을 블록 시각과 비교했다. 0.12초였다(8283은 finalized가 latest와 같고, 이때 체인과 Mac의 시계 차이는 0초였다). 표본은 1건이며, 폴링 주기가 2초이므로 최악은 약 2초에 RPC 응답 시간을 더한 값이다. 조회 API의 값(블록, merchant, orderId, device, amount, 줄인 tx hash)은 `cast receipt`와 같았다.


StableNet의 canonical event를 업무 projection으로 만드는 제품이다.

- **소유 범위:** 배포 계약 등록, RPC ingest, cursor, deduplication, backfill,
  reorg rollback, decoder, projection, 조회 API와 탐색 프런트엔드
- **주요 경계:** P06에서 C6, P05/P08/P09/P10으로 C7
- **WBS:** `WBS-P07-01`부터 `WBS-P07-06`
- **재사용 후보:** `0xmhha/indexer-go`, `0xmhha/indexer-frontend`

설계 진입점:

- [제품 WBS](../../docs/content/planning/product-wbs-overview.md#p07--indexer조회-프런트엔드)
- [Indexer 통합 계획](../../docs/content/indexer-integration-and-test-token.md)
- [StableNet 기준](../../docs/content/stablenet-testnet-baseline.md)
- [상거래 보정 설계](../../docs/content/specifications/commerce-consumer-repair-design.md)

기존 저장소를 가져오기 전에 commit pin, 라이선스, 이력 보존 방식을 기록한다.

## StableNet 시험망 v2 계약 (2026-12-02)

인자 없이 실행하는 기본 명령(`run`)은 v1 영수증 수집만 한다. `P07_DEPLOYMENT`의 `contracts.PaymentSettlement`와 `PaymentSettled`만 읽으므로 v1 기록 `8283.json`만 받고, `PaymentSettlement`가 없는 v2 기록 `8283-v2.json`은 시작하지 않는다. 동작은 그대로 둔다. v2 계약(SettlementV2, OrderEscrow 두 개)은 `indexer chainview`가 배포 프로필로 읽는다. P04 키오스크의 직접 결제도 v1 계약만 쓴다.

프로필은 배포 기록에서 만든다. 체인을 읽기만 하고 거래는 보내지 않는다.

```bash
python3 -B scripts/testnet_consumer_config.py          # products/p06-stablenet-contracts/deployments/consumers/8283-v2/ 에 쓴다
P07_CHAINVIEW_PROFILES=products/p06-stablenet-contracts/deployments/consumers/8283-v2/deployment-profiles.json \
  P07_CHAINVIEW_DATABASE_URL=... P07_RPC=<아래 조건을 갖춘 노드> bin/indexer chainview
make -C products/p07-indexer test-chainview-testnet    # 읽기 전용 확인, make test에 들어 있지 않다
```

2026-12-02 공개 RPC(`https://api.test.stablenet.network/`, `Gstable/v1.1.0-stable-71e3f820`)에서 `chainview`는 세 프로필 모두 고정 시작을 통과한다. 시작할 때마다 배포 블록을 고정해 확인하는데, 이 노드에서 처음에 막혔던 두 조건은 다음과 같이 처리한다.

- **블록 해시는 StableNet 규칙으로 계산한다.** go-stablenet은 난이도가 1(WBFT)이고 extra-data가 WBFT extra로 읽히는 헤더의 해시를 계산할 때 round를 0으로, prepared seal과 committed seal을 비운 사본을 해시한다(go-stablenet v1.1.0 `core/types/block.go` `Header.Hash`, `core/types/istanbul.go` `WBFTFilteredHeaderWithRound`). 그래서 26466644 블록은 노드가 `0x4eedda…cf21`, go-ethereum이 `0xc0a712…5a77`로 계산했다. `packages/protocol/go/headerhash`가 같은 규칙으로 계산하고, `chainview`, `pkg/finality`, P05의 배포 승인 확인(`P05_SETTLEMENT_DEPLOYMENT_*`)이 이 값을 쓴다. 다른 헤더(Ethereum, Base, Anvil)는 go-ethereum과 같은 해시가 나온다. 해시에서 빠지는 것은 round와 두 seal뿐이고 상태·거래·영수증 루트, 부모 해시, 직전 블록 seal, 에포크 정보는 그대로 해시에 들어간다.
- **배포 블록의 상태가 없으면 생성 거래와 최종 블록으로 확인한다.** 이 노드는 약 1,000블록 전까지의 상태만 답하고 그 전은 `missing trie node … is not available`로 거절한다. 그 오류일 때만 `pkg/deployment.StateAnchor`가 (1) 고정 블록의 성공한 생성 거래(보낸 계정과 nonce로 계약 주소가 나오고, 거래·영수증 루트가 헤더와 맞는 것)를 확인하고, (2) 코드 해시와 토큰 decimals를 현재 최종(finalized) 블록에서 읽는다. 다른 오류는 그대로 실패한다.

두 번째 방식의 대가는 다음과 같다. 배포 블록의 코드를 직접 읽지 않고, 생성 뒤 코드가 바뀌지 않는다는 데 기댄다. StableNet은 EIP-6780을 적용하므로(go-stablenet v1.1.0 `core/vm/jump_table.go` `newAnzeonInstructionSet`) 같은 주소에 다른 코드를 다시 만들 수 없다. decimals처럼 나중에 바뀔 수 있는 값은 배포 시점이 아니라 지금 값으로 확인한다. 공장 계약(factory)이 만든 계약은 생성 거래로 증명하지 못해 시작하지 않는다. 노드가 상태를 거짓으로 답하는 위험은 전과 같다. 배포 블록에서 읽든 최종 블록에서 읽든 상태 증명 없이 노드의 답을 믿는다. 배포 블록에서 그대로 확인하려면 그 상태를 가진 archive 노드(`--gcmode archive`로 띄운 gstable)를 `P07_RPC`로 쓴다. 그러면 위 대체 확인은 쓰이지 않는다.

`make test-chainview-testnet`의 고정 시작 확인은 `Dial` 앞에서 노드 해시가 체인 규칙으로 계산한 해시와 같은지 확인하고, 배포 블록 상태가 없으면 그 사실을 기록한다. 2026-12-02 실행에서 세 프로필 모두 통과했다. 고정 시작을 빼고 돌리려면 `SKIP_PINNED=1`을 쓴다.

## 데이터베이스 배포

공용 v1 영수증과 커서에 마이그레이션 001을 유지하고, 002에서 독립된 `chainview` 스키마를 적용한다. `P07_MIGRATION_DATABASE_URL`을 사용하는 [제품 마이그레이션](../p10-platform/database/README.md)으로 배포한다. 런타임 로그인에는 기능별 그룹을 부여한다.

| 그룹 역할 | 권한 |
|---|---|
| `nu54_p07_legacy` | 기존 인덱서의 영수증 읽기·삽입 및 커서 전진 |
| `nu54_p07_ingest` | 세대별 블록·이벤트·증거 기록과 체크포인트 관리 |
| `nu54_p07_read` | `chainview.active_evidence`에서 활성 정규 체인의 확정 증거 조회 |
| `nu54_p07_switch` | 비교 증적이 있는 전환 요청 등록과 `chainview.apply_switch(request_id)` 실행 |

전환 서비스가 운영자 인증과 비교 증적을 검증한다. DB는 준비된 세대를 잠그고 기대 revision을 대조해 읽기 대상과 적용 영수증을 한 번에 저장한다. 같은 요청을 재시도하면 기존 적용 시각을 반환한다. 신규 읽기 대상의 기대 revision은 0이다. `P07_DATABASE_URL`로 실행하는 기존 인덱서는 `nu54_p07_legacy`를 사용한다.

[버전별 체인 수집·조회·장애 검증](chainview-v2.md)에서 P07 003의 프로필, 운영 명령, 읽기 권한 및 포크 시험을 확인할 수 있다. 주문 에스크로(OrderEscrow) 프로필과 `chainview.escrow_receipt`는 [같은 문서의 해당 절](chainview-v2.md#orderescrow-profile)에 있다.

## 격리 복원 입구

복원 관리 배포는 `P07_RECOVERY_DATABASE_URL`, `P07_RECOVERY_SCOPE`, `P07_RECOVERY_MANIFEST`를 함께 설정합니다. 일반 영수증·C7 조회, 체인 수집 및 부재 증명은 현재 세대의 입구 임대를 확인합니다. [P10 운영 구성과 복원 검증](../p10-platform/recovery/README.md)
