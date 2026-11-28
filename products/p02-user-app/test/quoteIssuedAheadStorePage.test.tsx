import React from 'react';
import {AppState, type AppStateStatus} from 'react-native';
import Renderer from 'react-test-renderer';
import {keccak_256} from '@noble/hashes/sha3';
import {
  accountProofDigest as mockProofDigest, bigToBytes as mockBig, bindServiceRequestV2 as mockBind, bytesToHex as mockHex,
  quoteV2Layout as mockLayout, signDigest as mockSign, toBase64 as mockBase64, utf8Encode, type CommerceOrder, type ServiceRequestV2,
} from '@nu54/protocol';
import {CustomerOrders} from '../src/merchant/CustomerOrders';
import {forgetEntranceWaits} from '../src/merchant/customerEntrance';
import {customerSubject, forgetOrderRefusals} from '../src/merchant/storeAccess';
import {storeVisits} from '../src/merchant/storeVisit';
import {journalStore} from './fixtures/journal';
import {
  branch as mockBranch, generation as mockGeneration, now, now as mockNow, order as mockIssued, payer as mockPayer, payerKey as mockPayerKey,
  policy as mockPolicy, quoteFor as mockQuoteFor, sale as mockSale,
} from './fixtures/order';

// A phone without a store registration orders from a store page through the customer entrance, and its clock is
// behind the store's server. The quote's issue time is then ahead of the phone. The phone waits for its own clock to
// reach it and checks the quote against the order contract of its build as before, with the time it reads.

// Every time the quote verifier was given, in the order it was asked. The verifier itself is the real one. The list
// is made with the module, because the fixtures verify a quote while they load, before anything here is set.
jest.mock('../../../packages/protocol/ts/src/quote-v2.ts', () => {
  const actual = jest.requireActual('../../../packages/protocol/ts/src/quote-v2.ts') as typeof import('../../../packages/protocol/ts/src/quote-v2');
  const verifiedAt: bigint[] = [];
  return {...actual, verifiedAt, verifyQuote: (signed: Uint8Array, quotePolicy: Parameters<typeof actual.verifyQuote>[1]) => {
    verifiedAt.push(quotePolicy.now);
    return actual.verifyQuote(signed, quotePolicy);
  }};
});
const mockVerifiedAt = (jest.requireMock('../../../packages/protocol/ts/src/quote-v2.ts') as {verifiedAt: bigint[]}).verifiedAt;

const mockTenant = '0fbc54ef-2827-4ab5-bfcd-3a27611c39e0';
const mockSubject = customerSubject(mockPayer);
const mockSelector = (signature: string) => mockHex(keccak_256(utf8Encode(signature)).subarray(0, 4), false);
const mockWord = (value: string | bigint) => typeof value === 'string' ? value.replace(/^0x/, '').padStart(64, '0') : value.toString(16).padStart(64, '0');
const mockAnchor = {origin: 'https://store.example:8444', ca: mockBase64(new Uint8Array(96).fill(3)), pin: 'ab'.repeat(32)};
const mockPin = {chain: 8283, contract: mockPolicy.contract, asset: mockPolicy.asset};
jest.mock('../src/merchant/customerEntranceDeployment.ts', () => ({__esModule: true,
  get approvedCustomerEntrance() { return mockAnchor; }, get approvedOrderPayment() { return mockPin; }}));

const mockSent: string[] = [];
const mockJournals = new Map<string, string>();
const mockJournal = journalStore(mockJournals);
const mockSessions = new Set<string>();
let mockStage: 'none' | 'preview' | 'issued' = 'none';
let mockOrigin = '';
// How far the store's clock is ahead of the phone's when it signs, and how long its quote lives (seconds).
let mockAhead = 0;
let mockLifetime = 110;
const mockQuoteNow = () => mockQuoteFor(mockOrigin, words => {
  words.set(mockBig(BigInt(mockNow + mockAhead), 32), mockLayout.issuedAtOffset);
  words.set(mockBig(BigInt(mockNow + mockAhead + mockLifetime), 32), mockLayout.expiresAtOffset);
});
const mockMenuRow = (available: number) => ({sku: 'latte', optionKey: 'iced', label: '라떼', asset: mockIssued.asset, version: 1, unitPrice: mockIssued.amount,
  available, skuAvailable: available, expiresAt: new Date((mockNow + 3600) * 1000).toISOString()});
function mockOrderNow(): CommerceOrder {
  if (mockStage === 'preview') return {...mockIssued, state: 'preview', revision: 0, quoteDigest: undefined, orderKey: undefined};
  return {...mockIssued, quoteDigest: mockQuoteNow().quoteDigest};
}

jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({__esModule: true, default: {
  loadProfile: async () => '',
  loadJournal: (name: string) => mockJournal.loadJournal(name),
  saveJournal: (name: string, value: string) => mockJournal.saveJournal(name, value),
  randomBytes: async (length: number) => mockBase64(new Uint8Array(length).fill(7)),
  exchange: async () => { throw new Error('a registered connection was used'); },
  // The customer entrance of the store server, as the native module reaches it with this build's anchor.
  customerRequest: async (_anchor: string, path: string, session: string, body: string) => {
    const answer = (status: number, value: unknown) => JSON.stringify({status, body: JSON.stringify(value)});
    if (!body) {
      mockSent.push('menu');
      return path === `/v2/customer/stores/${mockBranch}/menu/0` ? answer(200, {shop: {branch: mockBranch, branchLabel: '그린 카페'}, orderState: {mode: 'open'},
        catalogVersion: 1, catalog: [mockMenuRow(1000)]}) : answer(404, null);
    }
    const sent = JSON.parse(body);
    if (path === '/v2/customer/challenge') { mockSent.push('challenge'); return answer(200, {challenge: 'c1'.repeat(32), expiresAt: mockNow + 120}); }
    if (path === '/v2/customer/proof') {
      mockSent.push('proof');
      const token = '01'.repeat(32);
      mockSessions.add(token);
      return answer(200, {purpose: 'checkout', branchRef: mockBranch, tenantRef: mockTenant, subjectRef: mockSubject, session: token, expiresAt: mockNow + 900});
    }
    const {command} = sent as {command: ServiceRequestV2};
    mockSent.push(command.operation);
    if (!mockSessions.has(session)) return answer(404, null);
    const {requestId, requestDigest} = mockBind(command, {role: 'customer', tenantRef: mockTenant, subjectRef: mockSubject, expiresAt: mockNow + 900,
      grants: [{domainRef: command.domainRef, objectRef: command.objectRef, operations: [`C3/${command.operation}`]}]}, Math.floor(Date.now() / 1000));
    const ok = {requestId, requestDigest, status: 'ok', resultRef: command.objectRef};
    if (command.operation === 'catalog.read') return answer(200, {...ok, shop: {branch: mockBranch, branchLabel: '그린 카페'}, orderState: {mode: 'open'}, catalogVersion: 1,
      catalog: [mockMenuRow(3)]});
    if (command.operation === 'order.create') { mockStage = 'preview'; mockOrigin = command.objectRef; return answer(200, {...ok, resultRef: mockSale}); }
    if (command.operation === 'order.status') return answer(200, {...ok, order: mockOrderNow()});
    if (command.operation === 'checkout.claim') return answer(200, ok);
    if (command.operation === 'checkout.authorize') return answer(200, {...ok, claim: {claimDigest: 'a'.repeat(64), expiresAt: Math.floor(Date.now() / 1000) + 60}});
    if (command.operation === 'quote.issue') { mockStage = 'issued'; return answer(200, {...ok, quote: {...mockQuoteNow(), presentation: undefined}}); }
    return answer(404, null);
  },
}}));

// The chain: the build's order contract with the store's merchant record, and the board account's balance.
jest.mock('../src/specs/NativeOwnerWallet.ts', () => ({__esModule: true, default: {
  loadProfile: async () => '', setHomeProtection: async () => {},
  evmRpc: async (_url: string, packet: string) => {
    const {method, params} = JSON.parse(packet) as {method: string; params: unknown[]};
    const result = (() => {
      if (method === 'eth_chainId') return '0x205b';
      if (method === 'eth_getBlockByNumber') return {hash: params[0] === '0x0' ? jest.requireActual('../src/wallet/readProfiles').readProfiles.stable.anchor : '0x' + '5c'.repeat(32), number: '0x64'};
      const [{to, data}] = params as [{to: string; data: string}];
      if (to === mockPolicy.contract && data === '0x' + mockSelector('asset()')) return '0x' + mockWord(mockPolicy.asset);
      if (to === mockPolicy.contract && data === '0x' + mockSelector('merchants(bytes32)') + mockPolicy.merchantId)
        return '0x' + [mockWord(mockPolicy.signer), mockWord(mockPolicy.beneficiary), mockWord(BigInt(mockPolicy.keyVersion)),
          mockWord(BigInt(mockPolicy.beneficiaryVersion)), mockWord(172800n), mockWord(604800n), mockWord(1n)].join('');
      if (to === mockPolicy.asset && data.startsWith('0x70a08231')) return '0x' + mockWord(95_500_000n);
      return '0x' + mockWord(0n).repeat(7);
    })();
    return JSON.stringify({jsonrpc: '2.0', id: 1, result});
  },
}}));
jest.mock('../src/specs/NativeShopQr.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeSubscriptionAlerts.ts', () => ({__esModule: true, default: {permission: async () => true, clear: async () => {}, orderReady: async () => true}}));
jest.mock('../src/specs/NativeNearby.ts', () => ({__esModule: true, default: null}));
// What reached a board: a scan for one, a connection, an account proof, a status read or an approval.
const mockBoard: string[] = [];
jest.mock('../src/specs/NativeRenterBle.ts', () => ({__esModule: true, default: {
  onScan: (receive: (raw: string) => void) => { receive(JSON.stringify({address: 'board-1', name: 'NU54DK'})); return {remove() {}}; },
  scanOwner: async () => { mockBoard.push('scan'); },
}}));
let mockWallet: Record<string, unknown>;
jest.mock('../src/wallet/profile.ts', () => ({decodeWalletStorage: () => mockWallet}));
jest.mock('../src/wallet/ownerSession.ts', () => ({OwnerSession: class {
  connect = async () => { mockBoard.push('connect'); };
  close = () => {};
  status = async () => { mockBoard.push('status'); return {generation: mockGeneration}; };
  spendingStatus = async () => {
    mockBoard.push('spending');
    return {account: mockPayer, perPayment: 30_000_000n, daily: 100_000_000n, pinWait: 0, orderOpen: false, leftToday: 95_500_000n};
  };
  proveAccount = async (account: string, challenge: Uint8Array) => {
    mockBoard.push('proof');
    return {account, signature: mockHex(mockSign(mockProofDigest(account, challenge), mockPayerKey), false)};
  };
  approveOrder = async () => { mockBoard.push('approve'); throw new Error('not asked in these tests'); };
}}));

let tree: Renderer.ReactTestRenderer | undefined;
let appState: ((state: AppStateStatus) => void) | undefined;
const screen = () => JSON.stringify(tree?.toJSON());
const button = (label: string) => tree?.root.findAll(node => (node.props.label === label && typeof node.props.run === 'function'))[0];
const tick = (ms: number) => Renderer.act(async () => { await jest.advanceTimersByTimeAsync(ms); });
async function press(label: string) {
  const found = button(label);
  expect([label, !!found, found?.props.disabled ?? false]).toEqual([label, true, false]);
  await Renderer.act(async () => { found!.props.run(); });
  await tick(0);
}
const store = {branch: mockBranch, name: '그린 카페', merchantId: mockPolicy.merchantId};
/** The order is asked for and held; the board proved its account for it. From here on no board is needed for the review. */
async function toOrder() {
  await Renderer.act(async () => { tree = Renderer.create(<CustomerOrders back={() => {}} openBoard={() => {}} initialLocator="" shopEntry store={store} permission={async () => true} />); });
  await tick(0);
  await press('라떼 iced 추가');
  await press('주문 접수 요청');
  expect(screen()).toContain('주문이 연결되었습니다');
  expect(mockBoard).toContain('proof');
  mockBoard.length = 0;
}
const keptPayment = () => [...mockJournals].filter(([name, value]) => /^customer-payment-/.test(name) && value && value !== 'null');
const quotesAsked = () => mockSent.filter(item => item === 'quote.issue').length;
const issuedAt = () => BigInt(now + mockAhead);
const reviewTitle = '결제 내용을 확인하세요';
const checking = '결제 내용을 확인하고 있습니다.';
const clockSentence = '휴대전화 시각이 맞지 않는 것 같으니, 휴대전화 설정에서 날짜와 시간을 자동으로 맞춘 뒤 결제 내용을 다시 받으세요.';
const oldFailure = '주문, 자산, 보드 주소 또는 독립 복구 상태를 확인할 수 없습니다.';

beforeEach(() => {
  jest.useFakeTimers({now: now * 1000});
  appState = undefined;
  jest.spyOn(AppState, 'addEventListener').mockImplementation((_type, listener) => { appState = listener as (state: AppStateStatus) => void; return {remove() {}} as ReturnType<typeof AppState.addEventListener>; });
  mockSent.length = 0; mockJournals.clear(); mockSessions.clear(); mockBoard.length = 0; mockVerifiedAt.length = 0;
  mockStage = 'none'; mockOrigin = ''; mockAhead = 0; mockLifetime = 110;
  forgetEntranceWaits(); forgetOrderRefusals();
  mockWallet = {mode: 'personal', enrollment: {device: 'pinned'}, verified: {network: '8283', address: mockPayer, generation: Number(mockGeneration), boardFingerprint: 'pinned'}};
});
afterEach(async () => {
  await Renderer.act(async () => { tree?.unmount(); });
  tree = undefined;
  jest.useRealTimers();
  jest.restoreAllMocks();
});

test('phone 4 seconds behind: the review opens after the wait, the verifier never saw an earlier time, and no board was asked', async () => {
  mockAhead = 4;
  await toOrder();
  await press('이 주문의 결제 내용 검토');
  // While its clock is behind the issue time the page only says that it is checking.
  expect(screen()).toContain(checking);
  expect(screen()).not.toContain(reviewTitle);
  expect(screen()).not.toContain(oldFailure);
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  await tick(3900);
  expect(screen()).not.toContain(reviewTitle);
  expect(mockVerifiedAt).toEqual([]);
  await tick(100);
  expect(screen()).toContain(reviewTitle);
  expect(screen()).toContain('그린 카페');
  expect(screen()).not.toContain(checking);
  expect(button('내 보드 확인')).toBeDefined();
  expect(mockVerifiedAt.length).toBeGreaterThan(0);
  expect(mockVerifiedAt.every(at => at >= issuedAt())).toBe(true);
  expect(mockBoard).toEqual([]);
  expect(quotesAsked()).toBe(1);
  expect(keptPayment()).toHaveLength(1);
});

test('phone behind by more than the bound: one sentence about the phone clock, no review, no board, and the server is not asked again', async () => {
  mockAhead = 11;
  await toOrder();
  await press('이 주문의 결제 내용 검토');
  expect(screen()).toContain(clockSentence);
  expect(screen()).not.toContain(checking);
  expect(screen()).not.toContain(oldFailure);
  expect(button('내 보드 확인')).toBeUndefined();
  expect(screen()).not.toContain('결제 기한');
  const sent = mockSent.length;
  // Nothing goes on by itself: not after the bound, not after the issue time, not after a minute.
  await tick(60_000);
  expect(screen()).toContain(clockSentence);
  expect(button('내 보드 확인')).toBeUndefined();
  expect(mockSent).toHaveLength(sent);
  expect(quotesAsked()).toBe(1);
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  expect(mockBoard).toEqual([]);
  // The customer asks again by hand once the clock is right, and the same order goes on.
  mockAhead = -49;
  await press('결제 내용 다시 받기');
  expect(screen()).not.toContain(clockSentence);
  expect(button('내 보드 확인')).toBeDefined();
  expect(quotesAsked()).toBe(2);
  expect(mockBoard).toEqual([]);
});

test('leaving the screen during the wait ends it: nothing is checked, kept or shown later', async () => {
  mockAhead = 4;
  await toOrder();
  await press('이 주문의 결제 내용 검토');
  expect(screen()).toContain(checking);
  const sent = mockSent.length;
  const errors = jest.spyOn(console, 'error').mockImplementation(() => {});
  await Renderer.act(async () => { tree!.unmount(); });
  // The wait's timer is gone with the page: once the renderer's own step has run, none is left.
  await tick(0);
  expect(jest.getTimerCount()).toBe(0);
  await tick(20_000);
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  expect(mockSent).toHaveLength(sent);
  expect(mockBoard).toEqual([]);
  expect(errors).not.toHaveBeenCalled();
  tree = undefined;
});

test('the app going to the background during the wait ends it: the page comes back to the order, not to a review', async () => {
  mockAhead = 4;
  await toOrder();
  await press('이 주문의 결제 내용 검토');
  expect(screen()).toContain(checking);
  await Renderer.act(async () => { appState!('background'); });
  await tick(20_000);
  await Renderer.act(async () => { appState!('active'); });
  await tick(0);
  expect(screen()).not.toContain(reviewTitle);
  expect(screen()).not.toContain(checking);
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  expect(mockBoard).toEqual([]);
  // The order is still there, and its review is asked for again by hand.
  expect(button('이 주문의 결제 내용 검토')).toBeDefined();
});

test('a quote that has really ended is refused as before, with no wait and no word about the phone clock', async () => {
  mockAhead = -200;
  await toOrder();
  await press('이 주문의 결제 내용 검토');
  expect(screen()).toContain(oldFailure);
  expect(screen()).not.toContain(clockSentence);
  expect(screen()).not.toContain(checking);
  expect(screen()).not.toContain(reviewTitle);
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  expect(mockBoard).toEqual([]);
});

test('a review that opened after the wait ends with its quote, as any review does', async () => {
  mockAhead = 4; mockLifetime = 40;
  await toOrder();
  await press('이 주문의 결제 내용 검토');
  await tick(4000);
  expect(screen()).toContain(reviewTitle);
  expect(button('내 보드 확인')).toBeDefined();
  await tick(41_000);
  expect(screen()).toContain('결제 기한이 지났습니다');
  expect(screen()).toContain('매장 화면에서 다시 주문하세요');
  expect(button('내 보드 확인')).toBeUndefined();
  expect(mockBoard).toEqual([]);
});

test('a quote issued at the phone clock or before it opens at once, as before', async () => {
  mockAhead = -2;
  await toOrder();
  await press('이 주문의 결제 내용 검토');
  expect(screen()).toContain(reviewTitle);
  expect(screen()).not.toContain(checking);
  expect(button('내 보드 확인')).toBeDefined();
  expect(mockBoard).toEqual([]);
});

test('the app says it is in front again during the wait, with no word before that it had left: the wait ends there as well', async () => {
  mockAhead = 4;
  await toOrder();
  const timersBefore = jest.getTimerCount();
  await press('이 주문의 결제 내용 검토');
  expect(screen()).toContain(checking);
  expect(jest.getTimerCount()).toBe(timersBefore + 1);
  await Renderer.act(async () => { appState!('active'); });
  await tick(0);
  // The wait's timer is gone at once, the page no longer says that it is checking, and the order can be asked again.
  expect(jest.getTimerCount()).toBe(timersBefore);
  expect(screen()).not.toContain(checking);
  expect(button('이 주문의 결제 내용 검토')?.props.disabled).toBe(false);
  const sent = mockSent.length;
  await tick(20_000);
  expect(screen()).not.toContain(reviewTitle);
  expect(screen()).not.toContain(checking);
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  expect(mockSent).toHaveLength(sent);
  expect(mockBoard).toEqual([]);
});

test('the page is read again during the wait: the wait ends, and the order whose quote was never checked is not put back', async () => {
  mockAhead = 4;
  await toOrder();
  const timersBefore = jest.getTimerCount();
  await press('이 주문의 결제 내용 검토');
  expect(screen()).toContain(checking);
  expect(jest.getTimerCount()).toBe(timersBefore + 1);
  // The app hands the page its record of store visits anew, and the page reads its store again from the start.
  await Renderer.act(async () => {
    tree!.update(<CustomerOrders back={() => {}} openBoard={() => {}} initialLocator="" shopEntry store={store} permission={async () => true} storeVisits={storeVisits()} />);
  });
  await tick(0);
  expect(jest.getTimerCount()).toBe(timersBefore);
  expect(screen()).not.toContain(checking);
  const quotes = quotesAsked();
  await tick(20_000);
  expect(screen()).not.toContain(reviewTitle);
  expect(screen()).not.toContain(checking);
  // The page that was read again holds the request it had kept, to be looked up again by hand. The order that came
  // back with the unchecked quote is not shown on it, and neither is the way from there to a review.
  expect(button('저장한 주문 다시 확인')).toBeDefined();
  expect(screen()).not.toContain('주문이 연결되었습니다');
  expect(button('이 주문의 결제 내용 검토')).toBeUndefined();
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  expect(quotesAsked()).toBe(quotes);
  expect(mockBoard).toEqual([]);
});
