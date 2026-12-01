import React from 'react';
import Renderer from 'react-test-renderer';
import {Platform} from 'react-native';
import {BoardLife, type BoardLifeProps} from '../src/wallet/BoardLife';
import {boardFailure, newReturn, type ReturnRecord} from '../src/wallet/boardReturn';
import {OwnerSession} from '../src/wallet/ownerSession';
import {pinChangeOperation, pinIsLocked, pinLocked, pinLockedReturned, type SpendingStatus} from '../src/wallet/ownerWire';
import {decodeWalletStorage, type WalletStorage} from '../src/wallet/profile';
import {defaultReadState} from '../src/wallet/readProfiles';
import {generation, now, payer, policy as mockPolicy} from './fixtures/order';

// A board whose PIN is locked after ten wrong PINs (firmware DEVICE_PIN_LOCKED, 2026-12-01): the app reads the
// lock from the status, still asks for the return (SW1 only), refuses the rest, and after a confirmed return
// guides to the button reset that needs no PIN. The PIN change goes to the board as op 0x8a.
jest.mock('../src/specs/NativeShopQr.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeSubscriptionAlerts.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({__esModule: true, default: null}));

const device = 'ab'.repeat(32), home = '0x' + 'cd'.repeat(20);
const status = (pinWait: number, returnAddress: string | undefined = home): SpendingStatus =>
  ({account: payer, ...(returnAddress ? {returnAddress} : {}), perPayment: 30_000_000n, daily: 100_000_000n, pinWait, orderOpen: false, leftToday: 1n, sends: true});

describe('the lock in the status', () => {
  test('the two values of a locked board, and nothing below them', () => {
    expect([pinLocked, pinLockedReturned]).toEqual([0x7fffffff, 0x7ffffffe]);
    expect([pinIsLocked(pinLocked), pinIsLocked(pinLockedReturned), pinIsLocked(3600), pinIsLocked(0)]).toEqual([true, true, false, false]);
    expect(boardFailure(new Error('PIN_LOCKED'))).toContain('반납');
  });
});

describe('the session before it asks the board', () => {
  const transfer = {token: mockPolicy.asset, payer, to: home, amount: 5n, validBefore: now + 300, nonce: '7'.repeat(64)};
  const make = (pinWait: number) => {
    const session = Object.create(OwnerSession.prototype) as OwnerSession;
    const asked: Uint8Array[] = [];
    Object.assign(session, {
      spendingStatus: jest.fn(async () => status(pinWait)),
      // What the session sends to the board; the test stops there.
      spendingAction: jest.fn(async (payload: Uint8Array) => { asked.push(payload); throw new Error('ASKED'); }),
    });
    return {session, asked};
  };

  test('a locked board is still asked for the return, before and after it signed one', async () => {
    for (const wait of [pinLocked, pinLockedReturned]) {
      const {session, asked} = make(wait);
      await expect(session.signReturn(generation, transfer, () => {})).rejects.toThrow('ASKED');
      expect(asked[0][0]).toBe(0x7b);
    }
  });

  test('every other action of a locked board stops in the app', async () => {
    for (const wait of [pinLocked, pinLockedReturned]) {
      const {session, asked} = make(wait);
      await expect(session.setReturnAddress(generation, payer, home, () => {})).rejects.toThrow('PIN_LOCKED');
      await expect(session.resetBoard(generation, payer, () => {})).rejects.toThrow('PIN_LOCKED');
      await expect(session.changePin(generation, payer, () => {})).rejects.toThrow('PIN_LOCKED');
      await expect(session.signSend(generation, {...transfer, to: '0x' + 'f1'.repeat(20)}, () => {})).rejects.toThrow('PIN_LOCKED');
      expect(asked).toEqual([]);
    }
  });

  test('a PIN wait that ends still stops everything, the return too', async () => {
    const {session, asked} = make(3600);
    await expect(session.signReturn(generation, transfer, () => {})).rejects.toThrow('ORDER_PIN_WAIT');
    await expect(session.changePin(generation, payer, () => {})).rejects.toThrow('ORDER_PIN_WAIT');
    expect(asked).toEqual([]);
  });

  test('the PIN change is one byte to the board, and its answer is the operation alone', async () => {
    const {session, asked} = make(0);
    await expect(session.changePin(generation, payer, () => {})).rejects.toThrow('ASKED');
    expect([...asked[0]]).toEqual([pinChangeOperation]);
    const stand = session as unknown as {spendingAction: jest.Mock};
    stand.spendingAction = jest.fn(async () => Uint8Array.of(pinChangeOperation));
    await expect(session.changePin(generation, payer, () => {})).resolves.toBeUndefined();
    stand.spendingAction = jest.fn(async () => Uint8Array.of(pinChangeOperation, 1));
    await expect(session.changePin(generation, payer, () => {})).rejects.toThrow('BOARD_REPLY');
  });
});

describe('the pages', () => {
  const base: WalletStorage = {version: 2, exercised: false, mode: 'personal',
    verified: {boardFingerprint: device, address: payer, generation: Number(generation), network: '8283'},
    spendingBoard: {device, account: payer, generation: Number(generation), testedAt: now, returnAddress: home},
    walletRead: {...defaultReadState, endpoints: {stable: 'https://rpc.example'}}};
  let tree: Renderer.ReactTestRenderer | undefined, message = '', waits: (string | undefined)[] = [], changed = 0;
  const text = () => JSON.stringify(tree?.toJSON() ?? '');
  const flush = () => Renderer.act(async () => { for (let i = 0; i < 40; i++) await Promise.resolve(); });
  const button = (label: string) => tree!.root.findAll(node => node.props.label === label && typeof node.props.run === 'function')[0];
  async function open(screen: BoardLifeProps['screen'], pinWait: number, record?: ReturnRecord) {
    let stored = base;
    message = '';
    waits = [];
    const session = {changePin: async (_generation: bigint, _account: string, onBoard: () => void) => { onBoard(); changed++; }};
    const props: BoardLifeProps = {screen, stored, native: {evmRpc: async () => ''} as never, hasEnrollment: true, found: [{address: 'board', name: 'NU54'}],
      busy: false, spending: status(pinWait), store: undefined,
      fixture: {balance: {units: 0n, latest: 0n, text: '0.00 TestUSDC'} as never, open: 0, ...(record ? {record} : {})},
      scan() {}, go() {}, orders() {}, say: value => { message = value; }, wait: next => { waits.push(next?.note); }, copy() {}, seen() {},
      work: (run, failure) => { run().catch(error => { message = failure(error); }); },
      withBoard: async (_handle, run) => run(session as never),
      commit: async change => { stored = decodeWalletStorage(JSON.stringify(change(stored))); }};
    if (tree) await Renderer.act(async () => { tree!.unmount(); });
    await Renderer.act(async () => { tree = Renderer.create(<BoardLife {...props} />); });
    await flush();
  }
  beforeEach(() => { Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true}); });
  afterEach(async () => { if (tree) await Renderer.act(async () => { tree!.unmount(); }); tree = undefined; });

  test('the PIN change asks the board and says when it is done', async () => {
    await open('pin', 0);
    expect(text()).toContain('1234, 9876처럼 이어지는 숫자는 새 PIN으로 받지 않습니다');
    await Renderer.act(async () => { button('보드에서 PIN 바꾸기').props.run(); });
    await flush();
    expect([changed, message]).toEqual([1, '보드의 PIN을 바꿨습니다.']);
    expect(waits[0]).toContain('지금 PIN, 새 PIN, 새 PIN을 한 번 더');
  });

  test('a locked board offers no PIN change and no reset in the app, only the return', async () => {
    for (const screen of ['pin', 'reset'] as const) {
      await open(screen, pinLocked);
      expect(text()).toContain('PIN이 잠겼습니다');
      expect([button('보드에서 PIN 바꾸기'), button('앱에서 초기화 계속')]).toEqual([undefined, undefined]);
      expect(button('반납으로')).toBeDefined();
    }
  });

  test('after the return is confirmed, a locked board is reset with its buttons and no PIN', async () => {
    const final = {...newReturn({payer, generation: generation.toString(), device, token: mockPolicy.asset, to: home}, 5n, '7'.repeat(64),
      'dededede-dede-4ede-9ede-dededededede', now), stage: 'final'} as ReturnRecord;
    await open('return', pinLockedReturned, final);
    expect(text()).toContain('PIN은 묻지 않습니다');
    expect(button('보드 초기화')).toBeUndefined();
    expect(button('버튼으로 초기화했어요')).toBeDefined();
    // Before it is confirmed the page shows no reset at all.
    await open('return', pinLockedReturned, {...final, stage: 'sent'});
    expect(text()).not.toContain('PIN은 묻지 않습니다');
    expect(button('버튼으로 초기화했어요')).toBeUndefined();
  });
});
