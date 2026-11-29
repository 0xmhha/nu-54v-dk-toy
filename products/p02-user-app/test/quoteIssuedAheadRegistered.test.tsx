import React from 'react';
import {AppState} from 'react-native';
import type {AppStateStatus} from 'react-native';
import Renderer from 'react-test-renderer';
import {
  bigToBytes as mockBig, bindServiceRequestV2 as mockBind, decodeNearbyRequest as mockDecode, encodeOrderLocator, packNearbyPresentation as mockPack,
  quoteV2Layout as mockLayout, toBase64 as mockBase64, utf8Encode as mockUtf8, type CommerceOrder, type NearbyReply, type NearbyRequest, type ServiceRequestV2,
} from '@nu54/protocol';
import {CustomerOrders} from '../src/merchant/CustomerOrders';
import {
  branch as mockBranch, customer as mockCustomer, generation, now, now as mockNow, order, order as mockIssued, payer, policy, quoteFor as mockQuoteFor,
  sale as mockSale, terminal as mockTerminal,
} from './fixtures/order';

// A phone with a store registration whose clock is behind the store's server. The server signs the quote with its
// own clock, so the quote's issue time is ahead of the phone. The phone waits for its own clock to reach that time
// and then checks the quote as before; it never hands the verifier a time it did not read from its clock.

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

const mockProfile = {scope: {role: 'customer', branchRef: mockBranch, subjectRef: mockCustomer, tenantRef: mockBranch, expiresAt: now + 3600},
  pin: 'a'.repeat(64), payment: policy, nearby: {}};
const mockJournals = new Map<string, string>();
const mockNearby: NearbyRequest[] = [];
// How far the store's clock is ahead of the phone's when it signs, and how long its quote lives (seconds).
let mockAhead = 0;
let mockLifetime = 110;
const mockQuoteNow = (origin?: string) => mockQuoteFor(origin, words => {
  words.set(mockBig(BigInt(mockNow + mockAhead), 32), mockLayout.issuedAtOffset);
  words.set(mockBig(BigInt(mockNow + mockAhead + mockLifetime), 32), mockLayout.expiresAtOffset);
});
let mockOrder: CommerceOrder = order;
let mockClaimed = true;
let mockList: object[] = [];
let mockQuotes = 0;
let mockWallet: Record<string, unknown>;
let mockLinkLost: (() => void) | undefined;
// What reached a board: a scan for one, a connection, a status read or an approval.
const mockBoard: string[] = [];

jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({__esModule: true, default: {
  loadProfile: async () => JSON.stringify(mockProfile),
  loadJournal: async (name: string) => mockJournals.get(name) ?? '',
  saveJournal: async (name: string, value: string) => { mockJournals.set(name, value); },
  randomBytes: async (length: number) => mockBase64(new Uint8Array(length).fill(7)),
  exchange: async (_role: string, raw: string) => {
    const {command} = JSON.parse(raw) as {command: ServiceRequestV2};
    const {requestId, requestDigest} = mockBind(command, {...mockProfile.scope,
      grants: [{domainRef: command.domainRef, objectRef: command.objectRef, operations: [`C3/${command.operation}`]}]}, Math.floor(Date.now() / 1000));
    const ok = {requestId, requestDigest, status: 'ok', resultRef: command.objectRef};
    if (command.operation === 'order.list') return JSON.stringify({...ok, orders: mockList});
    if (command.operation === 'invoice.list') return JSON.stringify({...ok, invoices: []});
    if (command.operation === 'order.status') return JSON.stringify({...ok, order: {...mockOrder, quoteDigest: mockQuoteNow().quoteDigest}});
    if (command.operation === 'checkout.claim') return JSON.stringify(!mockClaimed ? ok : {...ok, claim: {claimDigest: 'a'.repeat(64), expiresAt: Math.floor(Date.now() / 1000) + 60}});
    if (command.operation === 'checkout.request') return JSON.stringify({...ok, comparison: {code: '37ea19cd', expiresAt: Math.floor(Date.now() / 1000) + 60}});
    if (command.operation === 'quote.issue') { mockQuotes++; return JSON.stringify({...ok, quote: mockQuoteNow()}); }
    throw new Error('unexpected ' + command.operation);
  },
}}));
jest.mock('../src/specs/NativeShopQr.ts', () => ({__esModule: true, default: {scan: async () => ''}}));
jest.mock('../src/specs/NativeSubscriptionAlerts.ts', () => ({__esModule: true, default: {permission: async () => true, clear: async () => {}, orderReady: async () => true}}));
jest.mock('../src/specs/NativeNearby.ts', () => ({__esModule: true, default: {}}));
jest.mock('../src/merchant/nearbyClient.ts', () => ({CustomerNearby: class {
  constructor(_native: unknown, _branch: string, lost: () => void) { mockLinkLost = lost; }
  close() {}
  disconnect() {}
  async scan() { return [{handle: 'terminal'}]; }
  async connect() {
    return {peer: {principal: mockTerminal}, request: async (request: NearbyRequest): Promise<NearbyReply> => {
      mockDecode(mockUtf8(JSON.stringify(request)), mockBranch);
      mockNearby.push(request);
      if (request.op === 'discover') return {status: 'ok', value: {branch: mockBranch, terminal: mockTerminal, branchLabel: '그린 카페'}};
      if (request.op === 'catalog') return {status: 'ok', value: {rows: [{sku: 'latte', optionKey: 'iced', label: '라떼', asset: mockIssued.asset, version: 1,
        unitPrice: mockIssued.amount, available: 3, expiresAt: mockIssued.expiresAt}]}};
      if (request.op === 'reserve') return {status: 'ok', value: {...mockIssued, state: 'preview', revision: 0, quoteDigest: undefined, orderKey: undefined}};
      if (request.op === 'checkout') {
        const reserved = mockNearby.find(item => item.op === 'reserve') as Extract<NearbyRequest, {op: 'reserve'}>;
        const issued = mockQuoteNow(reserved.cart.originRef);
        return {status: 'ok', value: mockPack({...mockIssued, quoteDigest: issued.quoteDigest}, issued, mockBase64)};
      }
      throw new Error('unexpected ' + request.op);
    }};
  }
}}));
jest.mock('../src/specs/NativeOwnerWallet.ts', () => ({__esModule: true, default: {loadProfile: async () => '', setHomeProtection: async () => {}, evmRpc: async () => { throw new Error('offline'); }}}));
jest.mock('../src/specs/NativeRenterBle.ts', () => ({__esModule: true, default: {
  onScan: () => ({remove() {}}),
  scanOwner: async () => { mockBoard.push('scan'); },
}}));
jest.mock('../src/wallet/profile.ts', () => ({decodeWalletStorage: () => mockWallet}));
jest.mock('../src/wallet/ownerSession.ts', () => ({OwnerSession: class {
  connect = async () => { mockBoard.push('connect'); };
  close = () => {};
  spendingStatus = async () => { mockBoard.push('status'); throw new Error('not asked in these tests'); };
  approveOrder = async () => { mockBoard.push('approve'); throw new Error('not asked in these tests'); };
  approvePayment = async () => { mockBoard.push('approve'); throw new Error('not asked in these tests'); };
}}));

let tree: Renderer.ReactTestRenderer | undefined;
const screen = () => JSON.stringify(tree?.toJSON());
const button = (label: string) => tree?.root.findAll(node => (node.props.label === label || node.props.testID === label) && typeof node.props.run === 'function')[0];
const tick = (ms: number) => Renderer.act(async () => { await jest.advanceTimersByTimeAsync(ms); });
async function press(label: string) {
  const found = button(label);
  expect([label, !!found, found?.props.disabled ?? false]).toEqual([label, true, false]);
  await Renderer.act(async () => { found!.props.run(); });
  await tick(0);
}
async function open(props: Partial<React.ComponentProps<typeof CustomerOrders>> = {}) {
  await Renderer.act(async () => { tree = Renderer.create(<CustomerOrders back={() => {}} initialLocator="" permission={async () => true} {...props} />); });
  await tick(0);
}
/** The order in the list of a registered phone, opened; its review is asked for with the button under it. */
async function openOrder() {
  mockList = [{id: mockSale, amount: order.amount, asset: order.asset, state: 'issued'}];
  mockOrder = {...order, cafeReview: {branchLabel: '그린 카페', payerBound: true}};
  await open();
  await press('매장 주문 ' + mockSale);
}
/** An order made next to the kiosk: the quote comes through the kiosk as soon as the order is held. */
async function orderAtKiosk() {
  await open({shopEntry: true});
  await press('근처 단말 찾기');
  await press('근거리 단말 후보 1 인증');
  await press('이 매장 메뉴 열기');
  await press('라떼 iced 추가');
  await press('주문 접수 요청');
}
const keptPayment = () => [...mockJournals].filter(([name, value]) => /^customer-payment-/.test(name) && value && value !== 'null');
const issuedAt = () => BigInt(now + mockAhead);
const reviewTitle = '결제 내용을 확인하세요';
const checking = '결제 내용을 확인하고 있습니다.';
const clockSentence = '휴대전화 시각이 맞지 않는 것 같으니, 휴대전화 설정에서 날짜와 시간을 자동으로 맞춘 뒤 결제 내용을 다시 받으세요.';
const oldFailure = '주문, 자산, 보드 주소 또는 독립 복구 상태를 확인할 수 없습니다.';

beforeEach(() => {
  jest.useFakeTimers({now: now * 1000});
  jest.spyOn(AppState, 'addEventListener').mockReturnValue({remove() {}});
  mockJournals.clear(); mockNearby.length = 0; mockBoard.length = 0; mockVerifiedAt.length = 0;
  mockAhead = 0; mockLifetime = 110; mockOrder = order; mockClaimed = true; mockList = []; mockQuotes = 0; mockLinkLost = undefined;
  mockProfile.payment = policy;
  mockWallet = {mode: 'personal', enrollment: {device: 'pinned'}, verified: {network: '8283', address: payer, generation: generation.toString(), boardFingerprint: 'pinned'}};
});
afterEach(async () => {
  await Renderer.act(async () => { tree?.unmount(); });
  tree = undefined;
  jest.useRealTimers();
  jest.restoreAllMocks();
});

test('phone 4 seconds behind: the review opens after the wait, the verifier never saw an earlier time, and no board was asked', async () => {
  mockAhead = 4;
  await openOrder();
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
  expect(mockQuotes).toBe(1);
  expect(keptPayment()).toHaveLength(1);
});

test('phone 4 seconds behind, kiosk code: the review still opens by itself once the store confirms the number', async () => {
  // The phone asks for the quote three seconds from now, and the store's clock is four seconds ahead then as well.
  mockAhead = 7;
  mockOrder = {...order, cafeReview: {branchLabel: '그린 카페', payerBound: true}};
  mockClaimed = false;
  await open({initialCounterQr: encodeOrderLocator({branchRef: mockBranch, orderRef: mockSale, expiresAt: now + 50}, now), openPayments() {}, tabbed: true});
  await press('QR 주문 연결');
  expect(screen()).toContain('37ea19cd');
  mockClaimed = true;
  await tick(3100);
  expect(screen()).toContain(checking);
  expect(screen()).not.toContain(reviewTitle);
  expect(mockVerifiedAt).toEqual([]);
  await tick(4000);
  expect(screen()).toContain(reviewTitle);
  expect(mockVerifiedAt.length).toBeGreaterThan(0);
  expect(mockVerifiedAt.every(at => at >= issuedAt())).toBe(true);
  expect(mockBoard).toEqual([]);
  expect(mockQuotes).toBe(1);
});

test('phone 4 seconds behind, next to the kiosk: the quote the kiosk hands over is waited for the same way', async () => {
  mockAhead = 4;
  await orderAtKiosk();
  expect(screen()).toContain(checking);
  expect(screen()).not.toContain(reviewTitle);
  expect(mockVerifiedAt).toEqual([]);
  await tick(4000);
  expect(screen()).toContain(reviewTitle);
  expect(mockVerifiedAt.every(at => at >= issuedAt())).toBe(true);
  expect(mockBoard).toEqual([]);
});

test('phone behind by more than the bound: one sentence about the phone clock, no review, no board, and the server is not asked again', async () => {
  mockAhead = 11;
  await openOrder();
  await press('이 주문의 결제 내용 검토');
  expect(screen()).toContain(clockSentence);
  expect(screen()).not.toContain(checking);
  expect(screen()).not.toContain(oldFailure);
  expect(button('내 보드 확인')).toBeUndefined();
  expect(screen()).not.toContain('결제 기한');
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  // Nothing goes on by itself: not after the bound, not after the issue time, not after a minute.
  await tick(60_000);
  expect(screen()).toContain(clockSentence);
  expect(button('내 보드 확인')).toBeUndefined();
  expect(mockQuotes).toBe(1);
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  expect(mockBoard).toEqual([]);
  // The customer asks again by hand once the clock is right, and the same order goes on.
  mockAhead = -49;
  await press('결제 내용 다시 받기');
  expect(screen()).not.toContain(clockSentence);
  expect(button('내 보드 확인')).toBeDefined();
  expect(mockQuotes).toBe(2);
});

test('leaving the screen during the wait ends it: nothing is checked, kept or shown later', async () => {
  mockAhead = 4;
  await openOrder();
  const timersBefore = jest.getTimerCount();
  await press('이 주문의 결제 내용 검토');
  expect(screen()).toContain(checking);
  expect(jest.getTimerCount()).toBe(timersBefore + 1);
  const errors = jest.spyOn(console, 'error').mockImplementation(() => {});
  await Renderer.act(async () => { tree!.unmount(); });
  // The wait's timer is gone with the page: once the renderer's own step has run, none is left.
  await tick(0);
  expect(jest.getTimerCount()).toBe(0);
  await tick(20_000);
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  expect(mockBoard).toEqual([]);
  expect(errors).not.toHaveBeenCalled();
  tree = undefined;
});

test('losing the kiosk during the wait ends it: the review does not open on a store that is gone', async () => {
  mockAhead = 4;
  await orderAtKiosk();
  expect(screen()).toContain(checking);
  expect(mockLinkLost).toBeDefined();
  await Renderer.act(async () => { mockLinkLost!(); });
  await tick(20_000);
  expect(screen()).not.toContain(reviewTitle);
  expect(screen()).not.toContain(checking);
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  expect(mockBoard).toEqual([]);
  // The page stays on the request it had sent through the kiosk. The order the kiosk handed over with the quote was
  // never checked, so its page, with the way from there to a review, does not open.
  expect(screen()).toContain('같은 견적을 조회하고 있습니다');
  expect(button('원래 요청 재조회')).toBeDefined();
  expect(screen()).not.toContain('주문이 연결되었습니다');
  expect(button('이 주문의 결제 내용 검토')).toBeUndefined();
});

test('a quote that has really ended is refused as before, with no wait and no word about the phone clock', async () => {
  // From the kiosk: the page says that the time to pay is over.
  mockAhead = -200;
  await orderAtKiosk();
  expect(screen()).toContain('결제 기한이 지났습니다');
  expect(screen()).not.toContain(clockSentence);
  expect(screen()).not.toContain(checking);
  expect(button('내 보드 확인')).toBeUndefined();
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  expect(mockBoard).toEqual([]);
  await Renderer.act(async () => { tree!.unmount(); });
  mockJournals.clear(); mockNearby.length = 0;
  // From the store's server: the connection refuses an answer that has already ended, and the page says what it said before.
  await openOrder();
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
  await openOrder();
  await press('이 주문의 결제 내용 검토');
  await tick(4000);
  expect(screen()).toContain(reviewTitle);
  expect(button('내 보드 확인')).toBeDefined();
  await tick(41_000);
  expect(screen()).toContain('결제 기한이 지났습니다');
  expect(button('내 보드 확인')).toBeUndefined();
  expect(mockBoard).toEqual([]);
});

test('a store paid without the order contract: the same wait, and the sentence is said at the top of the order', async () => {
  // A registration whose payment profile names no order contract: its review is a part of the order's own page.
  mockProfile.payment = {...policy, abiSha256: undefined};
  mockAhead = 4;
  await openOrder();
  await press('이 주문의 결제 내용 검토');
  expect(screen()).toContain(checking);
  expect(screen()).not.toContain('검토한 주문');
  expect(mockVerifiedAt).toEqual([]);
  await tick(4000);
  expect(screen()).toContain('검토한 주문');
  expect(screen()).not.toContain(checking);
  expect(mockVerifiedAt.length).toBeGreaterThan(0);
  expect(mockVerifiedAt.every(at => at >= issuedAt())).toBe(true);
  expect(mockBoard).toEqual([]);
  await Renderer.act(async () => { tree!.unmount(); });
  mockJournals.clear(); mockVerifiedAt.length = 0;
  jest.setSystemTime(now * 1000);
  mockAhead = 11;
  await openOrder();
  await press('이 주문의 결제 내용 검토');
  expect(screen()).toContain(clockSentence);
  expect(screen()).not.toContain('검토한 주문');
  await tick(60_000);
  expect(screen()).not.toContain('검토한 주문');
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  expect(mockBoard).toEqual([]);
  expect(mockQuotes).toBe(2);
});

test('a quote issued at the phone clock or before it opens at once, as before', async () => {
  for (const ahead of [0, -2]) {
    mockAhead = ahead;
    await openOrder();
    await press('이 주문의 결제 내용 검토');
    expect(screen()).toContain(reviewTitle);
    expect(screen()).not.toContain(checking);
    expect(button('내 보드 확인')).toBeDefined();
    await Renderer.act(async () => { tree!.unmount(); });
    mockJournals.clear();
  }
});

beforeEach(() => { mockProfile.pin = 'a'.repeat(64); });

test('a registration that changed is read again during the wait: the wait ends with the page it belonged to', async () => {
  // The app is told that it is in front, with no word before that it had left, and reads its registration. The
  // answer comes late, after the customer asked for the review, and it is another registration: the page is read
  // again for it. Told first that it had left, the page would have ended the wait then (the store page's test).
  let appState: ((state: AppStateStatus) => void) | undefined;
  jest.spyOn(AppState, 'addEventListener').mockImplementation((_type, listener) => {
    appState = listener as (state: AppStateStatus) => void;
    return {remove() {}} as ReturnType<typeof AppState.addEventListener>;
  });
  const Http = (jest.requireMock('../src/specs/NativeCommerceHttp.ts') as {default: {loadProfile: (slot: string) => Promise<string>}}).default;
  mockAhead = 4;
  await openOrder();
  let answer: (raw: string) => void = () => {};
  jest.spyOn(Http, 'loadProfile').mockImplementationOnce(() => new Promise<string>(resolve => { answer = resolve; }));
  await Renderer.act(async () => { appState!('active'); });
  await tick(0);
  const timersBefore = jest.getTimerCount();
  await press('이 주문의 결제 내용 검토');
  expect(screen()).toContain(checking);
  expect(jest.getTimerCount()).toBe(timersBefore + 1);
  mockProfile.pin = 'b'.repeat(64);
  await Renderer.act(async () => { answer(JSON.stringify(mockProfile)); });
  await tick(0);
  // The wait's timer went with the page that was read again, at once and not when its seconds were over.
  expect(jest.getTimerCount()).toBe(timersBefore);
  expect(screen()).not.toContain(checking);
  await tick(20_000);
  expect(screen()).not.toContain(reviewTitle);
  expect(screen()).not.toContain(checking);
  // The new registration's page shows its list. The order of the page before, whose quote was never checked, is
  // not put back on it.
  expect(button('매장 주문 ' + mockSale)).toBeDefined();
  expect(screen()).not.toContain('주문이 연결되었습니다');
  expect(button('이 주문의 결제 내용 검토')).toBeUndefined();
  expect(mockVerifiedAt).toEqual([]);
  expect(keptPayment()).toEqual([]);
  expect(mockBoard).toEqual([]);
  expect(mockQuotes).toBe(1);
});
