import React, {type ComponentProps} from 'react';
import {AppState, View} from 'react-native';
import Renderer from 'react-test-renderer';
import {OrderDetail} from '../src/merchant/OpenOrders';
import {OrderPayment, type OrderPaymentActions, type OrderPaymentView} from '../src/merchant/OrderPayment';
import {PickupQrScreen} from '../src/merchant/PickupQr';
import type {OpenOrder} from '../src/merchant/orderRecords';
import {BoardClockNotice} from '../src/wallet/BoardClockNotice';
import {WalletMaintenance} from '../src/wallet/WalletMaintenance.tsx';
import {boardClockSentences, closeBoardSessions, leaveBoardClock, orderClock, stayBoardClock, walletClock, type BoardClockNotice as Notice} from '../src/wallet/boardClock';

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
const session = {}, other = {};
let tree: Renderer.ReactTestRenderer | undefined;
const text = () => JSON.stringify(tree!.toJSON());
const times = (sentence: string) => text().split(sentence).length - 1;
const say = (notice: Notice | undefined, clock = orderClock, by: object = session) => Renderer.act(async () => { clock.say(notice, by); });
const show = (node: React.ReactElement) => Renderer.act(async () => { if (tree) tree.update(node); else tree = Renderer.create(node); });
const leave = async () => { await Renderer.act(async () => { tree?.unmount(); }); tree = undefined; };

beforeEach(() => { jest.useFakeTimers(); });
afterEach(async () => { await leave(); await Renderer.act(async () => { orderClock.begin({}); walletClock.begin({}); }); jest.useRealTimers(); });

test('nothing is shown while the board\'s clock needs nothing from the customer', async () => {
  await show(<BoardClockNotice host="alone" />);
  expect(tree!.toJSON()).toBeNull();
  await show(<OrderPayment view={confirm} actions={actions} />);
  for (const sentence of Object.values(boardClockSentences)) expect(text()).not.toContain(sentence);
});

test.each(Object.keys(boardClockSentences) as Notice[])('the payment screen shows the sentence for "%s" once, and it goes when the session takes it back', async notice => {
  await show(<OrderPayment view={confirm} actions={actions} />);
  await say(notice);
  expect(times(boardClockSentences[notice])).toBe(1);
  await say(undefined, orderClock, other);
  expect(times(boardClockSentences[notice])).toBe(1);
  await say(undefined);
  expect(text()).not.toContain(boardClockSentences[notice]);
});

test('a sentence that changes replaces the one before it, and a session that begins forgets it', async () => {
  await show(<OrderPayment view={confirm} actions={actions} />);
  await say('button');
  await say('button-missed');
  expect(text()).not.toContain(boardClockSentences.button);
  expect(times(boardClockSentences['button-missed'])).toBe(1);
  await Renderer.act(async () => { orderClock.begin(other); });
  expect(text()).not.toContain(boardClockSentences['button-missed']);
});

test('a screen that is drawn anew for its next step keeps the sentence of its own request', async () => {
  // CustomerOrders gives each step of the payment a new scroll view, so the whole payment screen is mounted again.
  await show(<View key="confirm"><OrderPayment view={confirm} actions={actions} /></View>);
  await say('permit-ended');
  await show(<View key="waiting"><OrderPayment view={waiting} actions={actions} /></View>);
  expect(times(boardClockSentences['permit-ended'])).toBe(1);
});

test('a screen that comes up later does not show what a request made before it left behind', async () => {
  // Said while no screen of the order side was up, as by a session of another page.
  await say('permit-ended');
  await show(<OrderPayment view={confirm} actions={actions} />);
  expect(text()).not.toContain(boardClockSentences['permit-ended']);
  // Left and opened again: the old sentence is still not its own; a new one is.
  await say('button-missed');
  expect(times(boardClockSentences['button-missed'])).toBe(1);
  await leave();
  await show(<OrderPayment view={confirm} actions={actions} />);
  expect(text()).not.toContain(boardClockSentences['button-missed']);
  await say('phone-clock');
  expect(times(boardClockSentences['phone-clock'])).toBe(1);
});

test('another screen of the same side does not show the sentence either', async () => {
  await show(<OrderPayment view={confirm} actions={actions} />);
  await say('permit-ended');
  await leave();
  await show(<PickupQrScreen order={order} back={() => {}} />);
  expect(text()).not.toContain(boardClockSentences['permit-ended']);
});

test('the order screens and the wallet screens are up side by side and each shows only its own', async () => {
  await show(<View><OrderPayment view={confirm} actions={actions} /><BoardClockNotice place="wallet" host="board" /></View>);
  await say('button', walletClock);
  expect(times(boardClockSentences.button)).toBe(1);
  expect(JSON.stringify(tree!.root.findByProps({testID: 'order-payment'}).findAllByProps({testID: 'board-clock-notice'}))).toBe('[]');
  await say('permit-ended', orderClock);
  expect(tree!.root.findByProps({testID: 'order-payment'}).findAllByProps({testID: 'board-clock-notice'}).length).toBeGreaterThan(0);
  expect(times(boardClockSentences['permit-ended'])).toBe(1);
  expect(times(boardClockSentences.button)).toBe(1);
});

describe('every screen that opens a session which tells the time shows the sentence', () => {
  test('the pickup QR', async () => {
    await show(<PickupQrScreen order={order} back={() => {}} />);
    await say('button');
    expect(times(boardClockSentences.button)).toBe(1);
  });
  test('an order\'s page', async () => {
    await show(<OrderDetail order={order} amount="12,500원" fresh now={1_764_000_100} actions={{answer: () => {}, refresh: () => {}, back: () => {}}} />);
    await say('button');
    expect(times(boardClockSentences.button)).toBe(1);
  });
  test('the device page, at the side it was opened on', async () => {
    await show(<WalletMaintenance {...device} />);
    await say('button', walletClock);
    expect(text()).not.toContain(boardClockSentences.button);
    await say('button', orderClock);
    expect(times(boardClockSentences.button)).toBe(1);
    await leave();
    await Renderer.act(async () => { orderClock.begin({}); walletClock.begin({}); });
    await show(<WalletMaintenance {...device} clockPlace="wallet" />);
    await say('button', orderClock);
    expect(text()).not.toContain(boardClockSentences.button);
    await say('button', walletClock);
    expect(times(boardClockSentences.button)).toBe(1);
  });
});

describe('the screen ends the sessions that wait on it', () => {
  // A session registers how to close it (BoardClock.keep) while it is busy with the board's clock, and a search of
  // pickupBoard.ts for all its life.
  afterEach(() => { closeBoardSessions('orders'); closeBoardSessions('wallet'); });

  test('a screen that is left closes them, and one that is only drawn anew for its next step does not', async () => {
    const close = jest.fn();
    await show(<View key="confirm"><OrderPayment view={confirm} actions={actions} /></View>);
    orderClock.keep(close);
    await show(<View key="waiting"><OrderPayment view={waiting} actions={actions} /></View>);
    expect(close).not.toHaveBeenCalled();
    await leave();
    expect(close).toHaveBeenCalledTimes(1);
  });

  test('the pickup QR, an order\'s page and the device page close them when the customer goes back', async () => {
    for (const page of [
      <PickupQrScreen order={order} back={() => {}} />,
      <OrderDetail order={order} amount="12,500원" fresh now={1_764_000_100} actions={{answer: () => {}, refresh: () => {}, back: () => {}}} />,
      <WalletMaintenance {...device} />,
    ]) {
      const close = jest.fn();
      await show(page);
      orderClock.keep(close);
      await leave();
      expect(close).toHaveBeenCalledTimes(1);
    }
  });

  test('a screen closes the sessions of its own side only', async () => {
    const orders = jest.fn(), wallet = jest.fn();
    await show(<WalletMaintenance {...device} clockPlace="wallet" />);
    orderClock.keep(orders);
    walletClock.keep(wallet);
    await leave();
    expect(wallet).toHaveBeenCalledTimes(1);
    expect(orders).not.toHaveBeenCalled();
  });

  test('the app going to the background closes them, and coming back does not', async () => {
    const heard: ((state: 'active' | 'background') => void)[] = [];
    jest.spyOn(AppState, 'addEventListener').mockImplementation((name, run) => {
      if (name === 'change') heard.push(run as (state: string) => void);
      return {remove() {}} as ReturnType<typeof AppState.addEventListener>;
    });
    const close = jest.fn();
    await show(<OrderPayment view={confirm} actions={actions} />);
    orderClock.keep(close);
    expect(heard.length).toBeGreaterThan(0);
    await Renderer.act(async () => { for (const run of heard) run('active'); });
    expect(close).not.toHaveBeenCalled();
    await Renderer.act(async () => { for (const run of heard) run('background'); });
    expect(close).toHaveBeenCalledTimes(1);
  });

  test('a session that started after the screen was left belongs to the next screen and stays', async () => {
    const before = jest.fn(), after = jest.fn();
    stayBoardClock('orders', 'gone', 0);
    orderClock.keep(before);
    leaveBoardClock('orders', 'gone');
    orderClock.keep(after);
    await Renderer.act(async () => {});
    expect(before).toHaveBeenCalledTimes(1);
    expect(after).not.toHaveBeenCalled();
  });

  test('a session that let go of the screen is not closed by it', async () => {
    const close = jest.fn();
    await show(<OrderPayment view={confirm} actions={actions} />);
    orderClock.keep(close)();
    await leave();
    expect(close).not.toHaveBeenCalled();
  });
});
