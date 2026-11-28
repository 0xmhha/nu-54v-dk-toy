import React from 'react';
import Renderer from 'react-test-renderer';
import {OrderPayment, type OrderPaymentActions, type OrderPaymentView} from '../src/merchant/OrderPayment';
import {BoardClockNotice} from '../src/wallet/BoardClockNotice';
import {boardClockNotice, boardClockSentences, sayBoardClock, type BoardClockNotice as Notice} from '../src/wallet/boardClock';

// Where the customer reads what to do about the board's clock: on the screen of the operation that needs it.
const actions = Object.fromEntries(['findBoard', 'checkBoard', 'approve', 'cancel', 'again', 'openBoard', 'check', 'resend', 'close', 'startNew']
  .map(name => [name, () => {}])) as unknown as OrderPaymentActions;
const confirm: OrderPaymentView = {kind: 'confirm', store: '여울 커피', amount: '6.50', items: []};
const waiting: OrderPaymentView = {kind: 'waiting', store: '여울 커피', amount: '6.50', deadline: 4_000_000_000};
let tree: Renderer.ReactTestRenderer | undefined;
const text = () => JSON.stringify(tree!.toJSON());
const say = (notice?: Notice) => Renderer.act(async () => { sayBoardClock(notice); });
const show = (node: React.ReactElement) => Renderer.act(async () => { if (tree) tree.update(node); else tree = Renderer.create(node); });

beforeEach(() => { jest.useFakeTimers(); });
afterEach(async () => { await Renderer.act(async () => { tree?.unmount(); }); tree = undefined; sayBoardClock(undefined); jest.useRealTimers(); });

test('nothing is shown while the board\'s clock needs nothing from the customer', async () => {
  await show(<BoardClockNotice />);
  expect(tree!.toJSON()).toBeNull();
  await show(<OrderPayment view={confirm} actions={actions} />);
  for (const sentence of Object.values(boardClockSentences)) expect(text()).not.toContain(sentence);
});

test.each(Object.keys(boardClockSentences) as Notice[])('the payment screen shows the sentence for "%s" once, while paying and while the board is asked', async notice => {
  await show(<OrderPayment view={confirm} actions={actions} />);
  await say(notice);
  expect(text().split(boardClockSentences[notice])).toHaveLength(2);
  await show(<OrderPayment view={waiting} actions={actions} />);
  expect(text().split(boardClockSentences[notice])).toHaveLength(2);
  await say(undefined);
  expect(text()).not.toContain(boardClockSentences[notice]);
});

test('a sentence that changes replaces the one before it, and leaving the screen forgets it', async () => {
  await show(<OrderPayment view={confirm} actions={actions} />);
  await say('button');
  await say('button-missed');
  expect(text()).not.toContain(boardClockSentences.button);
  expect(text()).toContain(boardClockSentences['button-missed']);
  await Renderer.act(async () => { tree!.unmount(); });
  tree = undefined;
  expect(boardClockNotice()).toBeUndefined();
});
