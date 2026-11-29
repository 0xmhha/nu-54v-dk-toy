import React, {type ComponentProps} from 'react';
import {View} from 'react-native';
import Renderer from 'react-test-renderer';
import {OrderDetail} from '../src/merchant/OpenOrders';
import {OrderPayment, type OrderPaymentActions, type OrderPaymentView} from '../src/merchant/OrderPayment';
import type {IssuedPickup} from '../src/merchant/customerEntrance';
import {PickupQrScreen} from '../src/merchant/PickupQr';
import type {OpenOrder} from '../src/merchant/orderRecords';
import {BoardClockNotice} from '../src/wallet/BoardClockNotice';
import {WalletMaintenance} from '../src/wallet/WalletMaintenance.tsx';
import {boardClockSentences, closeBoardSessions, orderClock, walletClock, type BoardClock, type BoardClockNotice as Notice} from '../src/wallet/boardClock';

// Where the customer reads what to do about the board's clock: on the screen that opened the session it is about,
// while that screen is up, and nowhere else.
const actions = Object.fromEntries(['findBoard', 'checkBoard', 'approve', 'cancel', 'again', 'openBoard', 'check', 'resend', 'close', 'startNew']
  .map(name => [name, () => {}])) as unknown as OrderPaymentActions;
const confirm: OrderPaymentView = {kind: 'confirm', store: '여울 커피', amount: '6.50', items: []};
const waiting: OrderPaymentView = {kind: 'waiting', store: '여울 커피', amount: '6.50', deadline: 4_000_000_000};
const order: OpenOrder = {sale: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', branch: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb', customer: 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
  payer: '0x' + '1'.repeat(40), confirmer: '0x' + '2'.repeat(40), generation: '3', store: '여울 커피',
  asset: '0x' + '3'.repeat(40), amount: '1250000', escrow: '0x' + '4'.repeat(40), merchantId: 'a'.repeat(64), orderKey: 'b'.repeat(64),
  sentAt: 1_764_000_000, pickupNo: 17, stage: 'locked', pickup: 'ready', items: []} as OpenOrder;
const device = {language: 'ko', scope: {mode: 'personal', board: 'd1'.repeat(32), generation: 4}, active: true, signing: false, unsettled: false, approvalHold: 'unknown',
  networkBusy: false, devices: [], scan() {}, read: async () => { throw new Error('unused'); }, campaign: async () => '', back() {}, backup() {}, orders() {}} as ComponentProps<typeof WalletMaintenance>;
let session = {}, other = {};
let tree: Renderer.ReactTestRenderer | undefined;
const text = () => JSON.stringify(tree!.toJSON());
const times = (sentence: string) => text().split(sentence).length - 1;
/** A request of the customer begins: a session that tells the time connects. */
const begin = (clock: BoardClock = orderClock, by: object = session) => Renderer.act(async () => { clock.begin(by); });
const say = (notice: Notice | undefined, clock: BoardClock = orderClock, by: object = session) => Renderer.act(async () => { clock.say(notice, by); });
const show = (node: React.ReactElement) => Renderer.act(async () => { if (tree) tree.update(node); else tree = Renderer.create(node); });
const leave = async () => { await Renderer.act(async () => { tree?.unmount(); }); tree = undefined; };

beforeEach(() => { jest.useFakeTimers(); session = {}; other = {}; });
afterEach(async () => {
  await leave();
  await Renderer.act(async () => { orderClock.begin({}); walletClock.begin({}); closeBoardSessions('orders'); closeBoardSessions('wallet'); });
  jest.useRealTimers();
});

test('nothing is shown while the board\'s clock needs nothing from the customer', async () => {
  await show(<BoardClockNotice host="alone" />);
  expect(tree!.toJSON()).toBeNull();
  await show(<OrderPayment view={confirm} actions={actions} />);
  for (const sentence of Object.values(boardClockSentences)) expect(text()).not.toContain(sentence);
});

test.each(Object.keys(boardClockSentences) as Notice[])('the payment screen shows the sentence for "%s" once, and it goes when the session takes it back', async notice => {
  await show(<OrderPayment view={confirm} actions={actions} />);
  await begin();
  await say(notice);
  expect(times(boardClockSentences[notice])).toBe(1);
  await say(undefined, orderClock, other);
  expect(times(boardClockSentences[notice])).toBe(1);
  await say(undefined);
  expect(text()).not.toContain(boardClockSentences[notice]);
});

test('a sentence that changes replaces the one before it, and a request that begins forgets it', async () => {
  await show(<OrderPayment view={confirm} actions={actions} />);
  await begin();
  await say('button');
  await say('button-missed');
  expect(text()).not.toContain(boardClockSentences.button);
  expect(times(boardClockSentences['button-missed'])).toBe(1);
  await begin(orderClock, other);
  expect(text()).not.toContain(boardClockSentences['button-missed']);
});

test('a screen that is drawn anew for its next step keeps the sentence of its own request', async () => {
  // CustomerOrders gives each step of the payment a new scroll view, so the whole payment screen is mounted again.
  await show(<View key="confirm"><OrderPayment view={confirm} actions={actions} /></View>);
  await begin();
  await say('permit-ended');
  await show(<View key="waiting"><OrderPayment view={waiting} actions={actions} /></View>);
  expect(times(boardClockSentences['permit-ended'])).toBe(1);
});

test('a screen that comes up later does not show what a request made before it left behind', async () => {
  await begin();
  await say('permit-ended');
  await show(<OrderPayment view={confirm} actions={actions} />);
  expect(text()).not.toContain(boardClockSentences['permit-ended']);
});

test('nor what such a request says later: a search left behind on another screen that runs out a minute and a half after', async () => {
  // The pickup QR asked the board, which wants its button; the customer went back and opened the payment.
  await show(<PickupQrScreen order={order} back={() => {}} />);
  await begin();
  await say('button');
  expect(times(boardClockSentences.button)).toBe(1);
  await leave();
  await show(<OrderPayment view={confirm} actions={actions} />);
  expect(text()).not.toContain(boardClockSentences.button);
  await say('button-missed');
  expect(text()).not.toContain(boardClockSentences['button-missed']);
  // A request made on the payment screen is its own.
  await begin(orderClock, other);
  await say('phone-clock', orderClock, other);
  expect(times(boardClockSentences['phone-clock'])).toBe(1);
});

test('a search of several boards speaks as one request: its sessions say what the customer reads while its screen is up', async () => {
  const search = {}, one = {}, two = {};
  await show(<OrderPayment view={confirm} actions={actions} />);
  await begin(orderClock, search);
  await Renderer.act(async () => { orderClock.say('permit-ended', one, search); });
  expect(times(boardClockSentences['permit-ended'])).toBe(1);
  await Renderer.act(async () => { orderClock.say(undefined, two, search); });
  expect(times(boardClockSentences['permit-ended'])).toBe(1);
  await Renderer.act(async () => { orderClock.say(undefined, one, search); });
  expect(text()).not.toContain(boardClockSentences['permit-ended']);
});

test('the order screens and the wallet screens are up side by side and each shows only its own', async () => {
  await show(<View><OrderPayment view={confirm} actions={actions} /><BoardClockNotice place="wallet" host="board" /></View>);
  await begin(walletClock);
  await say('button', walletClock);
  expect(times(boardClockSentences.button)).toBe(1);
  expect(JSON.stringify(tree!.root.findByProps({testID: 'order-payment'}).findAllByProps({testID: 'board-clock-notice'}))).toBe('[]');
  await begin(orderClock, other);
  await say('permit-ended', orderClock, other);
  expect(tree!.root.findByProps({testID: 'order-payment'}).findAllByProps({testID: 'board-clock-notice'}).length).toBeGreaterThan(0);
  expect(times(boardClockSentences['permit-ended'])).toBe(1);
  expect(times(boardClockSentences.button)).toBe(1);
});

describe('every screen that opens a session which tells the time shows the sentence', () => {
  test('the pickup QR', async () => {
    await show(<PickupQrScreen order={order} back={() => {}} />);
    await begin();
    await say('button');
    expect(times(boardClockSentences.button)).toBe(1);
  });
  test('an order\'s page', async () => {
    await show(<OrderDetail order={order} amount="12,500원" fresh now={1_764_000_100} actions={{answer: () => {}, refresh: () => {}, back: () => {}}} />);
    await begin();
    await say('button');
    expect(times(boardClockSentences.button)).toBe(1);
  });
  test('the device page, at the side it was opened on', async () => {
    await show(<WalletMaintenance {...device} />);
    await begin(walletClock);
    await say('button', walletClock);
    expect(text()).not.toContain(boardClockSentences.button);
    await begin();
    await say('button');
    expect(times(boardClockSentences.button)).toBe(1);
    await leave();
    await show(<WalletMaintenance {...device} clockPlace="wallet" />);
    await begin(orderClock, other);
    await say('button', orderClock, other);
    expect(text()).not.toContain(boardClockSentences.button);
    await begin(walletClock, other);
    await say('button', walletClock, other);
    expect(times(boardClockSentences.button)).toBe(1);
  });
});

describe('who closes a session that is still busy with the board', () => {
  // A session says how to close it (BoardClock.keep) while it is busy with the board's clock, and a search of
  // pickupBoard.ts for all its life.
  test('screens that follow one another on a side close nothing: a request goes on from the store page to the payment and through its steps', async () => {
    const close = jest.fn();
    await show(<BoardClockNotice host="store" />);
    orderClock.keep(close);
    // The payment screen takes the place of the store page, as when the board check starts with it; then its steps.
    await show(<View key="confirm"><OrderPayment view={confirm} actions={actions} /></View>);
    await show(<View key="waiting"><OrderPayment view={waiting} actions={actions} /></View>);
    await show(<OrderDetail order={order} amount="12,500원" fresh now={1_764_000_100} actions={{answer: () => {}, refresh: () => {}, back: () => {}}} />);
    await show(<WalletMaintenance {...device} />);
    await leave();
    expect(close).not.toHaveBeenCalled();
    // Its side closes it, when that goes away or the app goes to the background (CustomerOrders, WalletHome).
    closeBoardSessions('wallet');
    expect(close).not.toHaveBeenCalled();
    closeBoardSessions('orders');
    expect(close).toHaveBeenCalledTimes(1);
  });

  test('the pickup QR closes the searches its own QR asked for when it is left, and no other', async () => {
    const mine = jest.fn(), others = jest.fn();
    orderClock.keep(others);
    // As issuePickupQr does: the board search is asked for in the first step of the call.
    const issue = jest.fn(() => { orderClock.keep(mine); return new Promise<never>(() => {}); });
    await show(<PickupQrScreen order={order} issue={issue} back={() => {}} />);
    expect(issue).toHaveBeenCalledTimes(1);
    orderClock.keep(others);
    expect(mine).not.toHaveBeenCalled();
    await leave();
    expect(mine).toHaveBeenCalledTimes(1);
    expect(others).not.toHaveBeenCalled();
  });

  test('a search that ended before the pickup QR was left is not closed again', async () => {
    const mine = jest.fn();
    await show(<PickupQrScreen order={order} issue={() => { orderClock.keep(mine)(); return new Promise<never>(() => {}); }} back={() => {}} />);
    await leave();
    expect(mine).not.toHaveBeenCalled();
  });

  test('the device page closes the session one of its requests started, and no other', async () => {
    const mine = jest.fn(), others = jest.fn();
    walletClock.keep(others);
    const read = jest.fn(() => { walletClock.keep(mine); return new Promise<never>(() => {}); });
    await show(<WalletMaintenance {...device} approvalHold={undefined} devices={[{address: 'fixture', name: 'NU54'}]} read={read} clockPlace="wallet" />);
    const ask = tree!.root.findAll(node => node.props.accessibilityLabel === '인증된 기기 상태 조회 · NU54' && typeof node.props.onPress === 'function')[0];
    await Renderer.act(async () => { ask.props.onPress(); });
    expect(read).toHaveBeenCalledTimes(1);
    await leave();
    expect(mine).toHaveBeenCalledTimes(1);
    expect(others).not.toHaveBeenCalled();
  });
});

test('a pickup QR whose board another request took asks for no further QR by itself; the customer asks for the next', async () => {
  let clock = 1_764_000_000_000;
  const now = () => clock;
  const advance = async (seconds: number) => {
    for (let i = 0; i < seconds; i++) await Renderer.act(async () => { clock += 1000; jest.advanceTimersByTime(1000); });
  };
  const qr = (): IssuedPickup => ({kind: 'qr', qr: 'nu54://pickup/' + '07'.repeat(32), expiresAt: Math.floor(clock / 1000) + 60});
  const issue = jest.fn<Promise<IssuedPickup>, []>(async () => qr());
  await show(<PickupQrScreen order={order} issue={issue} back={() => {}} now={now} />);
  expect(issue).toHaveBeenCalledTimes(1);
  // The renewal's search loses the board to a request made elsewhere in the app.
  issue.mockImplementation(async () => ({kind: 'no-board', taken: true}));
  await advance(46);
  expect(issue).toHaveBeenCalledTimes(2);
  // The QR that stands runs out; nothing is asked of the board meanwhile or after.
  await advance(120);
  expect(issue).toHaveBeenCalledTimes(2);
  const again = tree!.root.findAll(node => node.props.label === '새 QR 받기' && typeof node.props.run === 'function')[0];
  expect(again).toBeDefined();
  issue.mockImplementation(async () => qr());
  await Renderer.act(async () => { again.props.run(); });
  expect(issue).toHaveBeenCalledTimes(3);
});

test('a pickup QR whose board is only not found keeps asking as before', async () => {
  let clock = 1_764_000_000_000;
  const now = () => clock;
  const advance = async (seconds: number) => {
    for (let i = 0; i < seconds; i++) await Renderer.act(async () => { clock += 1000; jest.advanceTimersByTime(1000); });
  };
  const issue = jest.fn<Promise<IssuedPickup>, []>(async () => ({kind: 'qr', qr: 'nu54://pickup/' + '07'.repeat(32), expiresAt: Math.floor(clock / 1000) + 60}));
  await show(<PickupQrScreen order={order} issue={issue} back={() => {}} now={now} />);
  issue.mockImplementationOnce(async () => ({kind: 'no-board'}));
  await advance(46);
  expect(issue).toHaveBeenCalledTimes(2);
  await advance(20);
  expect(issue.mock.calls.length).toBeGreaterThan(2);
});

describe('a screen whose effects React sets up, takes down and sets up again is not a screen that was left', () => {
  test('the pickup QR: the search of its next QR is not closed as it begins', async () => {
    let clock = 1_764_000_000_000;
    const kept: jest.Mock[] = [];
    const issue = jest.fn(async (): Promise<IssuedPickup> => {
      const close = jest.fn();
      kept.push(close);
      orderClock.keep(close);
      return {kind: 'qr', qr: 'nu54://pickup/' + '07'.repeat(32), expiresAt: Math.floor(clock / 1000) + 60};
    });
    await show(<React.StrictMode><PickupQrScreen order={order} issue={issue} back={() => {}} now={() => clock} /></React.StrictMode>);
    const before = kept.length;
    for (let i = 0; i < 46; i++) await Renderer.act(async () => { clock += 1000; jest.advanceTimersByTime(1000); });
    expect(kept.length).toBeGreaterThan(before);
    expect(kept.at(-1)).not.toHaveBeenCalled();
    await leave();
    expect(kept.at(-1)).toHaveBeenCalledTimes(1);
  });

  test('the device page: the session of its request is not closed as it begins', async () => {
    const mine = jest.fn();
    const read = jest.fn(() => { walletClock.keep(mine); return new Promise<never>(() => {}); });
    await show(<React.StrictMode><WalletMaintenance {...device} approvalHold={undefined} devices={[{address: 'fixture', name: 'NU54'}]} read={read} clockPlace="wallet" /></React.StrictMode>);
    const ask = tree!.root.findAll(node => node.props.accessibilityLabel === '인증된 기기 상태 조회 · NU54' && typeof node.props.onPress === 'function')[0];
    await Renderer.act(async () => { ask.props.onPress(); });
    expect(read).toHaveBeenCalledTimes(1);
    expect(mine).not.toHaveBeenCalled();
    await leave();
    expect(mine).toHaveBeenCalledTimes(1);
  });
});
