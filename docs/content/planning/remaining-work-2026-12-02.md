# 남은 작업: 테스트넷 연동과 보드 등록 (2026-12-02)

[남은 작업 마스터 목록](remaining-work-list.md)은 2026-09-20 설계 동결 기준으로 잠겨 있어(해시 검사), 그 뒤에 생긴 작업은 이 문서에 둔다.

2026-12-02 StableNet 시험망 배포(`products/p06-stablenet-contracts/deployments/8283-v2.json`)를 소비자에 연결하고, 보드가 등록서를 들고 있는 등록(설계 `docs/content/commercial/architecture/board-held-enrollment.md`, PR #96)을 실물 보드와 Android 휴대전화로 확인하면서 나온 작업이다.

- [ ] **H-01 · [치명] P07 chainview가 공개 StableNet RPC에서 v2 계약을 해석하지 못함**: SettlementV2와 OrderEscrow(tUSDC, tKRW) profile이 시작 검사(pinned start)에서 0/3이다. 원인은 둘이다. (1) 노드가 주는 블록 해시와 go-ethereum이 헤더로 계산한 해시가 다르다(예: 26466644 블록 `0x4eedda…cf21` 대 `0xc0a712…5a77`). WBFT 헤더 규칙 차이로 보이나 확인되지 않았다. (2) 노드가 약 1,000블록 전까지의 상태만 답해 배포 블록의 `eth_getCode`가 `missing trie node`로 거절된다. 이 때문에 P05가 P07 증거로 결제를 확정하는 경로도 시험망에서 동작하지 않는다. 할 일: StableNet 헤더 해시 규칙을 확인해 chainview·P05 배포 승인 모드의 해시 비교를 고친다, archive 노드(또는 배포 블록 상태를 주는 RPC)를 정한다, `make testnet-consumer-smoke`를 `SKIP_PINNED` 없이 3/3 통과시킨다. 완료 기준: 시험망에서 대납 `lock` 1건 → chainview `locked` 기록 → opsd receipt 확정.
- [ ] **H-02 · 결제·주문 연동에 필요한 운영 값**: 가맹점 자료(branch, merchantId, 견적 서명자, 수령 주소, v2 환불 서명자)와 체인의 `configureMerchant`·SettlementV2 가맹점 등록, 앱 `approvedCustomerEntrance`(origin, CA, SPKI pin)와 `approvedOrderPayment`(tUSDC 또는 tKRW escrow), 운영자 망 목록의 sequence·서명.
- [ ] **H-03 · 충전(Sepolia ChargeDeposit, WonPool, FixedRateProvider)의 체인 밖 구성**: ABI, 이벤트 수집, quoter·witness·signer 서버가 없다. 범위부터 정한다.
- [ ] **H-04 · 보드 등록 실기 확인**: SW4 → 찾기 → 등록 → SW1(앱 PIN 안내 전환) → PIN 두 번(4칸 진행 표시, LED 1→2→3→4) → 시각 적용 → 서명 시험. 300초 세션 연장과 90초를 넘긴 시각 적용도 실기에서 본다.
- [ ] **H-05 · iOS의 SW4 창 상태 표시**: Android만 scan response 제조사 데이터를 JS로 넘긴다.
- [ ] **H-06 · SW4 창 표시의 지연**: 설치가 끝나 창이 일찍 닫혀도 광고는 다음 광고 재시작(최대 120초 뒤)까지 열림으로 남는다.
- [ ] **H-07 · 입장 에뮬레이터 걸음 재실행**: 호스트 부하(load 약 82) 때 실패했다. 정상 부하에서 다시 돌린다.
- [ ] **H-08 · 계약 재배포 때 주소 교체**: 계획(`docs/content/commercial/architecture/contract-address-rollover.md`, PR #97)대로 재배포가 생기면 구현한다.
