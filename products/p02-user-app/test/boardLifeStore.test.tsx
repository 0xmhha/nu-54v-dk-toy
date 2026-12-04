import React from 'react';
import Renderer from 'react-test-renderer';
import {Platform} from 'react-native';
import {toBase64 as mockBase64} from '@nu54/protocol';
import {AccountAskError, accountOpenOrders, CustomerEntrance, forgetEntranceWaits, readOpenOrders} from '../src/merchant/customerEntrance';
import {orderRecords, type OpenOrder} from '../src/merchant/orderRecords';
import {ordersWithoutRegistration, routeWords} from '../src/merchant/orderRoute';
import {customerSubject} from '../src/merchant/storeAccess';
import {BoardLife, setupSteps, type BoardLifeProps} from '../src/wallet/BoardLife';
import {readResetBlock, resetBlocked, resetUnknown} from '../src/wallet/boardReturn';
import {boardTurn} from '../src/wallet/boardTurn';
import {faucetFailure} from '../src/wallet/FaucetPage';
import {FaucetPage} from '../src/wallet/FaucetPage';
import {FirstSteps} from '../src/wallet/HomeParts';
import {sendFailure} from '../src/wallet/SendPage';
import {defaultReadState} from '../src/wallet/readProfiles';
import {decodeWalletStorage, type WalletStorage} from '../src/wallet/profile';
import {journalStore} from './fixtures/journal';
import {branch, generation, now, payer, policy as mockPolicy, sale} from './fixtures/order';

// The board pages in a build that orders from a store page without a registration: its customer entrance and its
// order contract are bound. No board is enrolled at a store there, nothing says to register, and an order made
// from a store page holds a reset back like any other. The build of the earlier route is boardLife.test.tsx.

const mockAnchor = {origin: 'https://store.example:8444', ca: mockBase64(new Uint8Array(96).fill(3)), pin: 'ab'.repeat(32)};
let mockPin: object | undefined;
jest.mock('../src/merchant/customerEntranceDeployment.ts', () => ({__esModule: true,
  get approvedCustomerEntrance() { return mockAnchor; }, get approvedOrderPayment() { return mockPin; }}));
const mockJournals = new Map<string, string>();
const mockJournal = journalStore(mockJournals);
const mockCalls: string[] = [];
let mockSeed = 1;
jest.mock('../src/wallet/evmTransfer.ts', () => ({...jest.requireActual('../src/wallet/evmTransfer.ts'),
  readEvmReceiveBalance: async (_rpc: unknown, _chain: string, _genesis: string, _account: string, asset: string, _decimals?: boolean, tag?: string) =>
    ({amount: tag ? '42000000' : '0', block: '1', asset})}));
// The customer entrance and the board that proves the account to it. The entrance answers how many orders of the
// account are unfinished; a test changes what it answers, or takes the board or the server away.
let mockOpenOrders: number | 'busy' | 'silent' | 'odd' = 0;
let mockBoardNear: string | undefined;
const mockAsked: string[] = [];
// Every use of the board's one Bluetooth connection, in order: the connection the open-order question opens and
// ends, and what a test notes for the page's own session. A test makes the board slow to answer the question.
const mockBoardUse: string[] = [];
let mockBoardSlow: Promise<void> | undefined;
jest.mock('../src/merchant/pickupBoard.ts', () => ({__esModule: true, ownerPickupBoard: {open: async () => {
  mockBoardUse.push('question opens');
  await mockBoardSlow;
  if (!mockBoardNear) { mockBoardUse.push('question ends'); throw new Error('BOARD_NOT_FOUND'); }
  return {account: mockBoardNear, generation: '7', prove: async () => ({account: mockBoardNear, signature: '11'.repeat(65)}),
    close() { mockAsked.push('closed'); mockBoardUse.push('question ends'); }};
}}}));
jest.mock('../src/specs/NativeShopQr.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeSubscriptionAlerts.ts', () => ({__esModule: true, default: null}));
// A phone that never registered at a store: no profile, and no registered connection to ask.
jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({__esModule: true, default: {
  loadProfile: async () => '',
  loadJournal: (name: string) => mockJournal.loadJournal(name), saveJournal: (name: string, value: string) => mockJournal.saveJournal(name, value),
  randomBytes: async (length: number) => mockBase64(new Uint8Array(length).fill(mockSeed++ % 250 + 1)),
  exchange: async (_role: string, raw: string) => { mockCalls.push(JSON.parse(raw).command.operation); throw new Error('a registered connection was used'); },
  customerRequest: async (_anchor: string, path: string, session: string, body: string) => {
    mockAsked.push(`${path} ${body}${session}`);
    if (mockOpenOrders === 'silent') throw new Error('no answer');
    if (mockOpenOrders === 'busy') return JSON.stringify({status: 429, body: '{"status":"error","error":"BUSY"}', retryAfter: 1});
    if (path === '/v2/customer/challenge') return JSON.stringify({status: 200, body: JSON.stringify({challenge: 'c4'.repeat(32), expiresAt: 1})});
    return JSON.stringify({status: 200, body: JSON.stringify(mockOpenOrders === 'odd' ? {purpose: 'account', openOrders: 0, orders: []} : {purpose: 'account', openOrders: mockOpenOrders})});
  },
}}));

const Http = jest.requireMock<{default: Parameters<typeof orderRecords>[0]}>('../src/specs/NativeCommerceHttp.ts').default;
const device = 'ab'.repeat(32), home = '0x' + 'cd'.repeat(20);
const base: WalletStorage = {version: 2, exercised: false, mode: 'personal',
  verified: {boardFingerprint: device, address: payer, generation: Number(generation), network: '8283'},
  spendingBoard: {device, account: payer, generation: Number(generation), testedAt: now, returnAddress: home},
  walletRead: {...defaultReadState, endpoints: {stable: 'https://rpc.example'}}};
/** An order made from a store page: its customer is the board account's own. */
const made: OpenOrder = {payer, generation: generation.toString(), sale, branch, customer: customerSubject(payer), confirmer: '0x' + '2'.repeat(40), store: '그린 카페',
  asset: mockPolicy.asset, amount: '4500000', escrow: mockPolicy.contract, merchantId: mockPolicy.merchantId, orderKey: 'b'.repeat(64), sentAt: now, pickupNo: 17,
  stage: 'locked', pickup: 'preparing'};

let stored: WalletStorage, tree: Renderer.ReactTestRenderer | undefined, message = '', session: Record<string, jest.Mock>;
const went: string[] = [];
let props: BoardLifeProps;
const text = () => tree?.toJSON() ? JSON.stringify(tree.toJSON()) : '';
const flush = () => Renderer.act(async () => { for (let i = 0; i < 40; i++) await Promise.resolve(); });
const render = async () => { await Renderer.act(async () => { const next = <BoardLife {...props} stored={stored} />; if (tree) tree.update(next); else tree = Renderer.create(next); }); await flush(); };
async function open(screen: BoardLifeProps['screen']) {
  if (tree) await Renderer.act(async () => { tree!.unmount(); });
  tree = undefined;
  message = '';
  props = {screen, stored, native: {evmRpc: async () => ''} as never, hasEnrollment: true, found: [{address: 'board', name: 'NU54'}], busy: false,
    scan() {}, go: next => { went.push(next); }, orders() { went.push('orders'); }, say: value => { message = value; }, wait() {}, copy() {}, seen() {},
    seenBoard: {account: payer, generation: Number(generation), at: Date.now()},
    work: (run, failure) => { run().catch(error => { message = failure(error); }); },
    withBoard: async (_handle, run) => run(session as never),
    commit: async change => { stored = decodeWalletStorage(JSON.stringify(change(stored))); }};
  await render();
}
const button = (label: string) => tree!.root.findAll(node => node.props.label === label && typeof node.props.run === 'function')[0];
const press = async (label: string) => {
  expect([label, !!button(label), button(label)?.props.disabled ?? false]).toEqual([label, true, false]);
  await Renderer.act(async () => { button(label).props.run(); });
  await flush();
  await render();
};
const registrationWords = ['매장 등록', '주문 등록', '등록서', '매장에 보드'];
const said = (value: string) => registrationWords.filter(word => value.includes(word));

beforeEach(() => {
  jest.useFakeTimers({now: now * 1000});
  Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true});
  mockJournals.clear(); mockCalls.length = 0; went.length = 0; mockSeed = 1;
  mockOpenOrders = 0; mockBoardNear = payer; mockAsked.length = 0; mockBoardUse.length = 0; mockBoardSlow = undefined;
  forgetEntranceWaits();
  mockPin = {chain: 8283, contract: mockPolicy.contract, asset: mockPolicy.asset, token: {name: 'NU54 Test KRW', symbol: 'tKRW', label: 'tKRW', decimals: 2}};
  stored = base;
  session = {resetBoard: jest.fn(async () => {}), spendingStatus: jest.fn(async () => ({account: payer, orderOpen: false})), status: jest.fn(async () => ({state: 'released'})),
    operatorResetRequest: jest.fn(async () => ({device, generation, nonce: '3c'.repeat(32)})), secondsLeft: jest.fn(() => 110)};
});
afterEach(async () => { await Renderer.act(async () => { tree?.unmount(); }); tree = undefined; jest.useRealTimers(); });

describe('setup without a store registration', () => {
  test('has no store step, no enrollment button and no word about registering', async () => {
    expect(ordersWithoutRegistration()).toBe(true);
    await open('setup');
    expect(button('이 매장에 보드 등록')).toBeUndefined();
    expect(button('결제 탭에서 주문 등록하기')).toBeUndefined();
    expect(said(text())).toEqual([]);
    expect(text()).toContain('4. 입금, 지금 할 일');
    expect(button('입금 안내 보기')).toBeDefined();
    // Nobody is asked which board a store has enrolled: there is no such thing here.
    expect(mockCalls).toEqual([]);
    expect(setupSteps(base, true).map(step => step.label)).toEqual(['보드 연결과 PIN', '서명 시험', '반납받을 주소', '입금']);
  });

  test('the first steps of a new phone name no store step either', async () => {
    let first!: Renderer.ReactTestRenderer;
    await Renderer.act(async () => { first = Renderer.create(<FirstSteps t={value => value} connect={() => {}} disabled={false} />); });
    expect(said(JSON.stringify(first.toJSON()))).toEqual([]);
    expect(JSON.stringify(first.toJSON())).toContain('원래 지갑에서 입금');
    await Renderer.act(async () => { first.unmount(); });
  });

  test('even when ordersWithoutRegistration() is false, setupSteps, SetupPage, and FirstSteps show only the 4 steps without store enrollment', async () => {
    mockPin = undefined;
    expect(ordersWithoutRegistration()).toBe(false);
    expect(setupSteps(base, true).map(step => step.label)).toEqual(['보드 연결과 PIN', '서명 시험', '반납받을 주소', '입금']);
    await open('setup');
    expect(button('이 매장에 보드 등록')).toBeUndefined();
    expect(button('결제 탭에서 주문 등록하기')).toBeUndefined();
    expect(text()).not.toContain('매장 등록');
    expect(text()).not.toContain('이 매장에 보드 등록');
    expect(text()).toContain('4. 입금, 지금 할 일');
    expect(button('입금 안내 보기')).toBeDefined();
    let first!: Renderer.ReactTestRenderer;
    await Renderer.act(async () => { first = Renderer.create(<FirstSteps t={value => value} connect={() => {}} disabled={false} />); });
    const firstJson = JSON.stringify(first.toJSON());
    expect(firstJson).not.toContain('매장 등록');
    expect(firstJson).not.toContain('이 매장에 보드 등록');
    expect(firstJson).toContain('보드 연결과 PIN 설정');
    expect(firstJson).toContain('서명 시험');
    expect(firstJson).toContain('반납받을 주소 등록');
    expect(firstJson).toContain('원래 지갑에서 입금');
    await Renderer.act(async () => { first.unmount(); });
  });
});

describe('the words of the two routes', () => {
  const sentences = ['먼저 매장 주문 등록이 필요합니다. 결제 탭에서 매장 담당자가 준 등록서를 입력하세요.',
    '이 매장에 보드 계정이 등록되어 있지 않습니다. 설정에서 매장 등록을 먼저 하세요.', '다른 보드 계정이 이 매장에 등록되어 있습니다. 설정에서 매장 등록을 다시 하세요.',
    '이 매장에 등록된 보드 계정이 아니거나 서버가 서명을 받아들이지 않았습니다. 설정에서 매장 등록을 다시 하세요.',
    '매장 등록을 확인하지 못했습니다. 등록했다면 다시 확인하고, 아니면 결제 탭에서 매장 담당자가 준 등록서를 입력하세요.',
    '이 휴대전화의 주문 등록으로는 받을 수 없습니다. 매장 담당자에게 새 등록서를 받으세요.', '이 휴대전화의 주문 등록으로는 할 수 없습니다. 매장 담당자에게 새 등록서를 받으세요.',
    '주문 등록이 만료되었습니다. 매장 담당자에게 새 등록서를 받으세요.', '매장 등록을 확인하고 있습니다.',
    '네트워크 주소나 매장 등록이 없어 잔액을 읽지 못했습니다. 보낸 돈은 원래 지갑의 거래 기록에서 확인하세요.', '보드 계정의 잔액을 확인할 수 없습니다. 네트워크 주소와 매장 등록을 확인하세요.',
    '서명 시험, 반납 주소, 매장 등록'];

  test('without a registration nothing sends the customer to register; on the earlier route every sentence is as it was', () => {
    for (const sentence of sentences) {
      expect([sentence, said(routeWords(sentence, true))]).toEqual([sentence, []]);
      expect(routeWords(sentence, true)).not.toContain('등록');
      expect(routeWords(sentence, false)).toBe(sentence);
    }
    expect(routeWords('오늘 받을 수 있는 만큼 받았거나 서버가 바쁩니다. 나중에 다시 시도하세요.', true)).toBe('오늘 받을 수 있는 만큼 받았거나 서버가 바쁩니다. 나중에 다시 시도하세요.');
  });

  test('test tokens, sending and returning say they are not in this app yet, not that a registration is missing', async () => {
    for (const reason of ['NO_CREDENTIAL', 'NOT_AUTHORIZED', 'MISMATCHED_EVIDENCE', 'EXPIRED'])
      expect([reason, said(faucetFailure(new Error(reason)))]).toEqual([reason, []]);
    expect(faucetFailure(new Error('NO_CREDENTIAL'))).toBe('이 앱에서는 아직 쓸 수 없는 기능입니다.');
    expect(faucetFailure(new Error('MISMATCHED_EVIDENCE'))).toBe('매장 서버가 이 보드 계정을 알지 못해 진행할 수 없습니다.');
    expect(said(sendFailure(new Error('NO_CREDENTIAL')))).toEqual([]);
    await open('return');
    expect(said(text())).toEqual([]);
    expect(button('반납 시작')).toBeUndefined();
    expect(text()).toContain('이 앱에서는 아직 반납할 수 없습니다');
    mockPin = undefined;
    expect(faucetFailure(new Error('MISMATCHED_EVIDENCE'))).toBe('이 매장에 보드 계정이 등록되어 있지 않습니다. 설정에서 매장 등록을 먼저 하세요.');
    expect(faucetFailure(new Error('NO_CREDENTIAL'))).toBe('먼저 매장 주문 등록이 필요합니다. 결제 탭에서 매장 담당자가 준 등록서를 입력하세요.');
  });

  test('the deposit page names the token of the build\'s order contract and reads its balance, with no registration', async () => {
    await open('deposit');
    await press('확인했습니다. 주소 보기');
    expect(text()).toContain('tKRW만');
    expect(text()).not.toContain('확인 안 됨');
    expect(said(text())).toEqual([]);
    expect(mockCalls).toEqual([]);
  });
});

describe('a reset while an order made from a store page is open', () => {
  test('is not offered by the app, with or without the operator, and the board-button way is warned against', async () => {
    await orderRecords(Http).keep(made);
    await open('reset');
    expect(text()).toContain('끝나지 않은 주문이 있습니다');
    expect(text()).toContain('주문 1건을 먼저 끝내세요. 보드의 키를 지우면 그 주문의 환불금을 받을 수 없습니다.');
    expect(button('앱에서 초기화 계속')).toBeUndefined();
    expect(button('보드 초기화')).toBeUndefined();
    // The buttons of the board cannot be held back by the app, so the page says not to use them now.
    expect(text()).toContain('끝나지 않은 주문이나 반납이 있으면 버튼으로도 초기화하지 마세요.');
    await press('진행 중인 주문 보기');
    expect(went).toEqual(['orders']);
    await open('operator-reset');
    expect(text()).toContain('끝나지 않은 주문이 있습니다');
    expect(button('초기화 요청 만들기')).toBeUndefined();
    await open('return');
    expect(text()).toContain('끝나지 않은 주문이 있습니다');
    expect(button('반납 시작')).toBeUndefined();
    expect(session.resetBoard).not.toHaveBeenCalled();
    expect(mockCalls).toEqual([]); // no registered connection exists to ask; the phone's own record is what holds it
  });

  test('is offered again once that order has ended', async () => {
    await orderRecords(Http).keep({...made, stage: 'paid', payout: 'receipt'});
    await open('reset');
    expect(text()).not.toContain('끝나지 않은 주문이 있습니다');
    expect(button('앱에서 초기화 계속')).toBeDefined();
  });

  test('a reset through the app also empties the stores this phone opened', async () => {
    await mockJournal.saveJournal('customer-stores-v1', JSON.stringify([{branch, name: '그린 카페'}]));
    await open('reset');
    await press('앱에서 초기화 계속');
    await press('보드 초기화');
    expect(session.resetBoard).toHaveBeenCalledTimes(1);
    expect(await mockJournal.loadJournal('customer-stores-v1')).toBe('');
    expect(stored.verified).toBeUndefined();
  });

  test('an unfinished top-up would hold it back the same way, once the app keeps one', async () => {
    const account = {payer, generation: generation.toString()};
    const none = await readResetBlock(Http, orderRecords(Http), account, async () => undefined);
    expect([none.toppingUp, resetBlocked(none)]).toEqual([undefined, false]);
    const held = await readResetBlock(Http, orderRecords(Http), account, async () => undefined, async () => true);
    expect([held.toppingUp, resetBlocked(held)]).toEqual([true, true]);
    const unknown = await readResetBlock(Http, orderRecords(Http), account, async () => undefined, async () => { throw new Error('unreadable'); });
    expect([unknown.unreadable, resetBlocked(unknown)]).toEqual([true, false]);
  });
});

// A phone that was set up again holds no record of the orders its board account paid. The app then asks the store
// server, with the board's own account proof, how many orders of the account are unfinished, and holds a reset back
// by that number as it does by its own records.
describe('a reset on a phone that kept no record of the account\'s orders', () => {
  const account = {payer, generation: generation.toString()};
  const proofBody = `{"challenge":"${'c4'.repeat(32)}","account":"${payer}","signature":"${'11'.repeat(65)}"}`;

  test('is held back by the orders the server still counts for the account', async () => {
    mockOpenOrders = 2;
    await open('reset');
    expect(text()).toContain('끝나지 않은 주문이 있습니다');
    expect(text()).toContain('주문 2건을 먼저 끝내세요. 보드의 키를 지우면 그 주문의 환불금을 받을 수 없습니다.');
    expect(button('앱에서 초기화 계속')).toBeUndefined();
    expect(button('환불을 잃을 수 있음을 알고 계속')).toBeUndefined(); // known, not unknown: nothing to accept
    expect(text()).toContain('끝나지 않은 주문이나 반납이 있으면 버튼으로도 초기화하지 마세요.');
    // The board proved its account over the server's challenge, and its connection was closed again.
    expect(mockAsked).toEqual(['/v2/customer/challenge {"purpose":"account"}', `/v2/customer/proof ${proofBody}`, 'closed']);
    expect(mockCalls).toEqual([]);
    for (const screen of ['operator-reset', 'return'] as const) {
      await open(screen);
      expect(text()).toContain('끝나지 않은 주문이 있습니다');
    }
    expect(button('초기화 요청 만들기')).toBeUndefined();
    expect(session.resetBoard).not.toHaveBeenCalled();
  });

  test('is offered when the server counts none, and asked again right before the board is', async () => {
    await open('reset');
    expect(text()).not.toContain('끝나지 않은 주문이 있');
    await press('앱에서 초기화 계속');
    // An order appears while the page is open: the question asked again before the erase stops it.
    mockOpenOrders = 1;
    await press('보드 초기화');
    expect(session.resetBoard).not.toHaveBeenCalled();
    expect(message).toBe('끝나지 않은 주문이나 진행 중인 반납이 있거나, 있는지 확인하지 못했습니다. 주문과 반납을 먼저 확인하세요.');
    expect(stored.verified).toBeDefined();
  });

  test.each([
    ['the server gives no answer', () => { mockOpenOrders = 'silent'; }, '매장 서버에 확인하지 못했습니다.'],
    ['the server is busy', () => { mockOpenOrders = 'busy'; }, '매장 서버에 확인하지 못했습니다.'],
    ['the answer is not the protocol', () => { mockOpenOrders = 'odd'; }, '매장 서버에 확인하지 못했습니다.'],
    ['no board is near to prove the account', () => { mockBoardNear = undefined; }, '보드가 가까이 없어 매장 서버에 물어보지 못했습니다. 보드를 켜고 가까이 둔 뒤 다시 확인하세요.'],
    ['another board is near', () => { mockBoardNear = '0x' + '9'.repeat(40); }, '보드가 가까이 없어 매장 서버에 물어보지 못했습니다. 보드를 켜고 가까이 둔 뒤 다시 확인하세요.'],
  ])('is not known when %s: the page says so and asks before going on', async (_name, arrange, said) => {
    arrange();
    await open('reset');
    expect(text()).toContain('끝나지 않은 주문이 있는지 알 수 없습니다');
    expect(text()).toContain(`${said} 끝나지 않은 주문이 있으면 그 환불금을 영영 받을 수 없습니다.`);
    expect(button('앱에서 초기화 계속')).toBeUndefined();
    expect(text()).toContain('끝나지 않은 주문이나 반납이 있으면 버튼으로도 초기화하지 마세요.');
    // Asking again once the server answers clears it without any acceptance. (A busy server named a second to
    // wait, and the phone does not ask before it has passed.)
    mockOpenOrders = 0; mockBoardNear = payer;
    jest.advanceTimersByTime(1100);
    await press('다시 확인');
    expect(text()).not.toContain('끝나지 않은 주문이 있는지 알 수 없습니다');
    expect(button('앱에서 초기화 계속')).toBeDefined();
  });

  test('not known is passed only by saying so, as on the earlier route', async () => {
    mockOpenOrders = 'silent';
    await open('reset');
    await press('환불을 잃을 수 있음을 알고 계속');
    await press('앱에서 초기화 계속');
    await press('보드 초기화');
    expect(session.resetBoard).toHaveBeenCalledTimes(1);
    // The return page takes no such acceptance: with nothing to send it does not start on "not known".
    stored = base;
    await open('return');
    expect(text()).not.toContain('끝나지 않은 주문이 있습니다');
  });

  test('the number held back is the larger of the phone\'s records and the server\'s count, never their sum', async () => {
    const none = async () => undefined;
    const ask = (count: number | Error) => async () => { if (count instanceof Error) throw count; return count; };
    await orderRecords(Http).keep(made);
    const both = await readResetBlock(Http, orderRecords(Http), account, none, undefined, ask(1));
    expect([both.orders, both.server, resetBlocked(both), resetUnknown(both)]).toEqual([1, 'ok', true, false]);
    const more = await readResetBlock(Http, orderRecords(Http), account, none, undefined, ask(3));
    expect([more.orders, more.server]).toEqual([3, 'ok']);
    // The server counts none, the phone still holds one as open: the phone's record holds the reset back.
    const stale = await readResetBlock(Http, orderRecords(Http), account, none, undefined, ask(0));
    expect([stale.orders, resetBlocked(stale)]).toEqual([1, true]);
    const silent = await readResetBlock(Http, orderRecords(Http), account, none, undefined, ask(new AccountAskError('server')));
    expect([silent.orders, silent.server, silent.boardAway, resetUnknown(silent)]).toEqual([1, 'failed', undefined, true]);
    const away = await readResetBlock(Http, orderRecords(Http), account, none, undefined, ask(new AccountAskError('no-board')));
    expect([away.server, away.boardAway, resetUnknown(away)]).toEqual(['failed', true, true]);
    // The earlier route does not ask the entrance: without the question nothing changes.
    const earlier = await readResetBlock(Http, orderRecords(Http), account, none);
    expect([earlier.orders, earlier.server, resetUnknown(earlier)]).toEqual([1, 'none', false]);
  });

  // A phone of a build that orders without a registration may still hold a registration of the earlier route. That
  // route knows only the orders of the customer the store issued, so its "none" is no answer for the account: the
  // entrance is asked whenever it can be, the larger number holds, and either side that did not answer is "not known".
  test('a registration this phone still holds does not answer for the account: the entrance is asked as well', async () => {
    const ask = (count: number | Error) => async () => { if (count instanceof Error) throw count; return count; };
    const registered = (open: string[], down = false) => async () => ({
      walletReturn: async () => undefined,
      orders: async () => { if (down) throw new Error('offline'); return open.map(id => ({id, state: 'checking'})); },
      status: async (id: string) => ({id, state: 'checking'}),
    }) as never;
    const read = (connect: ReturnType<typeof registered>, entrance: ReturnType<typeof ask>) => readResetBlock(Http, orderRecords(Http), account, connect, undefined, entrance);
    const seen = (block: Awaited<ReturnType<typeof read>>) => [block.orders, block.server, resetBlocked(block), resetUnknown(block)];
    // Both answered. The registration knows none; the account has an order made from a store page.
    expect(seen(await read(registered([]), ask(1)))).toEqual([1, 'ok', true, false]);
    expect(seen(await read(registered([]), ask(0)))).toEqual([0, 'ok', false, false]);
    // The larger number holds, whichever side counted it.
    expect(seen(await read(registered([sale]), ask(0)))).toEqual([1, 'ok', true, false]);
    expect(seen(await read(registered([sale]), ask(3)))).toEqual([3, 'ok', true, false]);
    // The registration answered none, the entrance did not answer: not known, not "none".
    expect(seen(await read(registered([]), ask(new AccountAskError('server'))))).toEqual([0, 'failed', false, true]);
    const away = await read(registered([]), ask(new AccountAskError('no-board')));
    expect([...seen(away), away.boardAway]).toEqual([0, 'failed', false, true, true]);
    // The registration did not answer, the entrance did: what it counts holds, and "none" from it alone is not known.
    expect(seen(await read(registered([], true), ask(2)))).toEqual([2, 'failed', true, true]);
    expect(seen(await read(registered([], true), ask(0)))).toEqual([0, 'failed', false, true]);
    // Neither answered.
    expect(seen(await read(registered([], true), ask(new AccountAskError('server'))))).toEqual([0, 'failed', false, true]);
  });

  test('the answer is the number alone, and anything else is not an answer', async () => {
    expect(readOpenOrders({status: 200, body: {purpose: 'account', openOrders: 0}})).toBe(0);
    expect(readOpenOrders({status: 200, body: {purpose: 'account', openOrders: 12}})).toBe(12);
    for (const body of [null, {}, {openOrders: 1}, {purpose: 'checkout', openOrders: 1}, {purpose: 'account', openOrders: '1'}, {purpose: 'account', openOrders: -1},
      {purpose: 'account', openOrders: 1.5}, {purpose: 'account', openOrders: 1, session: 'ab'.repeat(32)}, {purpose: 'account'}])
      expect(() => readOpenOrders({status: 200, body})).toThrow('CUSTOMER_ENTRANCE_UNAVAILABLE');
    expect(() => readOpenOrders({status: 400, body: {error: 'MISMATCHED_EVIDENCE'}})).toThrow('CUSTOMER_ENTRANCE_MISMATCH');
    expect(() => readOpenOrders({status: 429, body: {error: 'BUSY'}, retryAfter: 3})).toThrow('CUSTOMER_ENTRANCE_BUSY');
    // A challenge that ran out before the board answered is asked once more, and only once.
    let proofs = 0;
    const entrance = new CustomerEntrance(async path => path === '/v2/customer/challenge' ? {status: 200, body: {challenge: 'c4'.repeat(32), expiresAt: 1}}
      : ++proofs === 1 ? {status: 400, body: {error: 'EXPIRED'}} : {status: 200, body: {purpose: 'account', openOrders: 4}});
    const board = {open: async () => ({account: payer, generation: '7', prove: async () => ({account: payer, signature: '11'.repeat(65)}), close() {}})};
    await expect(accountOpenOrders(entrance, board, payer)).resolves.toBe(4);
    const expired = new CustomerEntrance(async path => path === '/v2/customer/challenge' ? {status: 200, body: {challenge: 'c4'.repeat(32), expiresAt: 1}} : {status: 400, body: {error: 'EXPIRED'}});
    await expect(accountOpenOrders(expired, board, payer)).rejects.toThrow('ACCOUNT_ASK_SERVER');
    await expect(accountOpenOrders(undefined, board, payer)).rejects.toThrow('ACCOUNT_ASK_SERVER');
  });
});

// The board keeps one Bluetooth connection: a second one ends the first (RenterBleModule closes the connection it
// holds when it connects). The open-order question opens a connection of its own for the account proof, so it must
// never be asked while a session of these pages runs, nor while an earlier question is still on its way.
describe('one connection to the board at a time', () => {
  /** WalletHome hands the page a new profile object after every commit, at once. */
  const profileChanged = () => Renderer.act(() => { tree!.update(<BoardLife {...props} stored={stored} />); });

  test('the profile written during a reset asks no question: no second connection ends the one waiting for SW1 and the PIN', async () => {
    await open('reset');
    await press('앱에서 초기화 계속');
    props = {...props, commit: async change => {
      mockBoardUse.push('profile written');
      stored = decodeWalletStorage(JSON.stringify(change(stored)));
      if (stored.verified) profileChanged();
    }};
    session.resetBoard = jest.fn(async () => {
      mockBoardUse.push('reset session opens');
      // The customer presses SW1 and enters the PIN: up to 110 seconds. Meanwhile the profile is written once more
      // for something else (the wallet tab keeps what it read).
      for (let i = 0; i < 60; i++) await Promise.resolve();
      stored = {...stored, walletRead: {...stored.walletRead!, listSequence: 3}};
      profileChanged();
      for (let i = 0; i < 60; i++) await Promise.resolve();
      mockBoardUse.push('reset session ends');
    });
    await render();
    mockBoardUse.length = 0;
    await press('보드 초기화');
    expect(session.resetBoard).toHaveBeenCalledTimes(1);
    // Asked once right before the board is, and not again until the reset is over.
    expect(mockBoardUse).toEqual(['question opens', 'question ends', 'profile written', 'reset session opens', 'reset session ends', 'profile written']);
    expect(stored.verified).toBeUndefined();
  });

  test('a question still on its way ends before the next is asked, and before the page talks to the board', async () => {
    mockOpenOrders = 'silent';
    await open('reset');
    let answer!: () => void;
    mockBoardSlow = new Promise(resolve => { answer = resolve; });
    mockBoardUse.length = 0;
    await press('다시 확인'); // the board is slow to answer: this question is still on its way
    await press('환불을 잃을 수 있음을 알고 계속');
    await press('앱에서 초기화 계속');
    session.resetBoard = jest.fn(async () => { mockBoardUse.push('reset session'); });
    await press('보드 초기화'); // asks again right before the board is
    expect(mockBoardUse).toEqual(['question opens']);
    expect(session.resetBoard).not.toHaveBeenCalled();
    answer();
    await flush(); await flush();
    expect(mockBoardUse).toEqual(['question opens', 'question ends', 'question opens', 'question ends', 'reset session']);
  });

  test('whatever asks for the board waits for what asked before it, also when that failed', async () => {
    const order: string[] = [];
    let end!: () => void;
    const first = boardTurn(() => new Promise<void>(resolve => { order.push('first opens'); end = () => { order.push('first ends'); resolve(); }; }));
    const second = boardTurn(async () => { order.push('second'); throw new Error('BOARD_REFUSED'); });
    const third = boardTurn(async () => { order.push('third'); return 3; });
    await flush();
    expect(order).toEqual(['first opens']);
    end();
    await expect(second).rejects.toThrow('BOARD_REFUSED');
    await expect(third).resolves.toBe(3);
    await first;
    expect(order).toEqual(['first opens', 'first ends', 'second', 'third']);
  });
});

// Returning, sending and test tokens go through a store's registered connection, which a build that orders from
// store pages does not set up. Its pages say so before anything is pressed, offer no action that cannot work, and
// never tell the customer to return money first.
describe('what this app cannot do yet is said in place of the action', () => {
  const cannotReturn = '이 앱에서는 아직 반납할 수 없습니다';
  const noWayBack = '보드 계정의 돈을 원래 지갑으로 돌려보내는 기능이 이 앱에는 아직 없습니다. 남은 돈은 매장 주문에 쓸 수 있습니다.';

  test('the return page shows what the account holds, and neither an amount to get back nor a button to start', async () => {
    await open('return');
    expect(text()).toContain(cannotReturn);
    expect(text()).toContain(noWayBack);
    expect(text()).toContain('420,000원');
    for (const dead of ['반납 시작', '잔액 없이 초기화로 진행', '잔액 다시 확인']) expect([dead, !!button(dead)]).toEqual([dead, false]);
    expect(text()).not.toContain('돌려받을 금액');
    expect(text()).not.toContain('원래 지갑으로 보내고, 확정된 뒤에 보드를 초기화합니다');
    expect(message).toBe('');
    expect(mockCalls).toEqual([]);
  });

  test('the reset page says the money is lost with no way to return it here, and does not say to return first', async () => {
    await open('reset');
    expect(text()).toContain('보드의 키와 PIN, 등록을 지웁니다. 되돌릴 수 없고, 남은 돈은 되찾을 수 없습니다. 이 앱에서는 아직 반납할 수 없어, 남은 돈을 원래 지갑으로 돌려받을 방법이 없습니다.');
    expect(text()).toContain('남은 돈 420,000원을 잃습니다.');
    expect(text()).not.toContain('먼저 반납하세요');
    expect(button('먼저 반납하기')).toBeUndefined();
    // The reset itself stays possible: the customer is told what it costs, not held back.
    expect(button('앱에서 초기화 계속')).toBeDefined();
  });

  test('the send page says it before any field is shown, and offers no check that cannot succeed', async () => {
    await open('send');
    expect(text()).toContain('이 앱에서는 아직 보낼 수 없습니다');
    expect(text()).toContain('보드 계정의 돈을 다른 주소로 보내는 기능이 이 앱에는 아직 없습니다. 남은 돈은 매장 주문에 쓸 수 있습니다.');
    expect(button('다시 확인')).toBeUndefined();
    expect(button('다음')).toBeUndefined();
    expect(said(text())).toEqual([]);
  });

  test('the test token page says where the money comes from instead', async () => {
    let page!: Renderer.ReactTestRenderer;
    await Renderer.act(async () => { page = Renderer.create(<FaucetPage t={value => value} account={payer} sends={[mockPolicy.asset]} />); });
    await flush();
    const shown = JSON.stringify(page.toJSON());
    expect(shown).toContain('이 앱에서는 아직 시험 토큰을 받을 수 없습니다');
    expect(shown).toContain('원래 지갑에서 보드 계정 주소로 입금하세요. 주소는 지갑 탭의 받기에서 볼 수 있습니다.');
    expect(page.root.findAll(node => node.props.label === '다시 확인')).toHaveLength(0);
    expect(shown).not.toContain('반납');
    expect(said(shown)).toEqual([]);
    await Renderer.act(async () => { page.unmount(); });
  });

  test('a build of the earlier route keeps its return page and its way to return first', async () => {
    mockPin = undefined;
    await open('reset');
    expect(text()).toContain('돈이 남아 있으면 먼저 반납하세요.');
    expect(button('먼저 반납하기')).toBeDefined();
    await open('return');
    expect(text()).not.toContain(cannotReturn);
  });
});

describe('the questions a board page asks of the board are the page\'s', () => {
  const mockBoard = jest.requireMock<{ownerPickupBoard: {open: (...given: unknown[]) => Promise<unknown>}}>('../src/merchant/pickupBoard.ts').ownerPickupBoard;
  const plain = mockBoard.open;
  const asked: unknown[][] = [];
  beforeEach(() => { asked.length = 0; mockBoard.open = (...given: unknown[]) => { asked.push(given); return plain(...given); }; });
  afterEach(() => { mockBoard.open = plain; });

  test('each names the page as the one that closes it, and a page that was left has closed them', async () => {
    await open('reset');
    await press('앱에서 초기화 계속');
    await press('보드 초기화'); // asks again right before the board is
    expect(asked.length).toBeGreaterThanOrEqual(2);
    const owners = asked.map(given => given[2] as Set<unknown> & {left?: boolean});
    for (const owner of owners) expect(owner).toBeInstanceOf(Set);
    expect(new Set(owners).size).toBe(1);
    expect(owners[0].left).toBeFalsy();
    await Renderer.act(async () => { tree!.unmount(); });
    tree = undefined;
    expect(owners[0].left).toBe(true);
  });

  test('no question of a board page is asked without it', () => {
    // The return's start and the reset after a return ask the same question from inside their own steps.
    const source = jest.requireActual<typeof import('fs')>('fs').readFileSync(jest.requireActual<typeof import('path')>('path').join(__dirname, '../src/wallet/BoardLife.tsx'), 'utf8');
    const calls = source.split('\n').filter(line => /await askResetBlock\(/.test(line));
    expect(calls.length).toBeGreaterThanOrEqual(3);
    for (const line of calls) expect(line).toMatch(/props\.sessions\)/);
  });
});
