import React from 'react';
import Renderer from 'react-test-renderer';
import {addressOfPrivateKey, bigToBytes, concat, hexToBytes} from '@nu54/protocol';
import {OrderPayment, type OrderPaymentActions} from '../src/merchant/OrderPayment';
import {boardFailure} from '../src/wallet/boardReturn';
import {OwnerSession} from '../src/wallet/ownerSession';
import {generation, now, payer, payment} from './fixtures/order';

// The board pays nothing before a return address is stored (firmware device_pilot.c order_request), and it says so
// only by ending the session. The phone reads the return address in the status (0x7f) and stops the payment before it
// asks the board to sign (pay.prepare), with a way to the place where the address is stored. Owner decision 2026-12-01.
jest.mock('../src/specs/NativeShopQr.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeSubscriptionAlerts.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({__esModule: true, default: null}));

const owner = 'ee'.repeat(32), home = '0x' + 'cd'.repeat(20);
const confirmer = addressOfPrivateKey(new Uint8Array(32).fill(9));
const request = new Uint8Array(16).fill(0xc);
/** The spending status 0x7f (71 bytes), with or without a return address. */
const statusBytes = (returnAddress?: string) => concat(Uint8Array.of(0x7f, returnAddress ? 1 : 0), hexToBytes(payer),
  returnAddress ? hexToBytes(returnAddress) : new Uint8Array(20), bigToBytes(30_000_000n, 8), bigToBytes(100_000_000n, 8),
  new Uint8Array(5), bigToBytes(100_000_000n, 8));

/** The real session with the board's answers in place of Bluetooth; `asked` keeps the command and first byte of each request. */
function boardSession(returnAddress?: string) {
  const asked: string[] = [];
  const session = Object.create(OwnerSession.prototype) as OwnerSession;
  Object.assign(session, {
    status: async () => ({state: 'active', generation, device: 'ab'.repeat(32), owner, root: 0, profile: 0, backedUp: false}),
    identity: async () => ({fingerprint: owner}),
    invoke: async (payload: Uint8Array, _ttl: number, _wait: number, command = 'manage') => {
      asked.push(`${command} ${payload[0]}`);
      if (command === 'manage' && payload[0] === 0x7f) return {reply: {payload: statusBytes(returnAddress)}};
      if (command === 'status') return {reply: {payload: Uint8Array.of(0)}}; // no stored answer to this request
      throw new Error('SIGN_ASKED');
    },
  });
  return {session, asked};
}

beforeEach(() => { jest.spyOn(Date, 'now').mockReturnValue(now * 1000); });
afterEach(() => { jest.restoreAllMocks(); });

test('without a return address the order stops before the board is asked to sign, and the owner is told why', async () => {
  const {session, asked} = boardSession();
  const onBoard = jest.fn();
  await expect(session.approveOrder(payment, confirmer, request, onBoard)).rejects.toThrow('ORDER_NO_RETURN_ADDRESS');
  expect(asked).toEqual([`manage ${0x7f}`, 'status 1']);
  expect(onBoard).not.toHaveBeenCalled();
  expect(boardFailure(new Error('ORDER_NO_RETURN_ADDRESS'))).toContain('반납받을 주소를 먼저 저장하세요');
});

test('with a return address the order goes to the board as before', async () => {
  const {session, asked} = boardSession(home);
  const onBoard = jest.fn();
  await expect(session.approveOrder(payment, confirmer, request, onBoard)).rejects.toThrow('SIGN_ASKED');
  expect(asked.map(line => line.split(' ')[0])).toEqual(['manage', 'status', 'pay.prepare']);
  expect(onBoard).toHaveBeenCalledTimes(1);
});

test('the payment page says to store the return address first and opens 내 보드', async () => {
  const actions = Object.fromEntries(['findBoard', 'checkBoard', 'approve', 'cancel', 'again', 'openBoard', 'check', 'resend', 'close', 'startNew']
    .map(name => [name, jest.fn()])) as unknown as OrderPaymentActions & Record<string, jest.Mock>;
  let tree: Renderer.ReactTestRenderer | undefined;
  await Renderer.act(async () => {
    tree = Renderer.create(<OrderPayment view={{kind: 'confirm', store: '카페', amount: '4.50 TestUSDC', items: [], block: 'no-return'}} actions={actions} />);
  });
  const text = JSON.stringify(tree!.toJSON());
  expect(text).toContain('반납받을 주소를 먼저 저장하세요');
  expect(text).toContain('빠져나간 돈은 없습니다');
  // No approval is offered while the board would refuse it.
  expect(tree!.root.findAll(node => node.props.label === '보드로 승인' && typeof node.props.run === 'function')).toHaveLength(0);
  const open = tree!.root.findAll(node => node.props.label === '내 보드 열기' && typeof node.props.run === 'function')[0];
  await Renderer.act(async () => { open.props.run(); });
  expect(actions.openBoard).toHaveBeenCalledTimes(1);
  await Renderer.act(async () => { tree!.unmount(); });
});
