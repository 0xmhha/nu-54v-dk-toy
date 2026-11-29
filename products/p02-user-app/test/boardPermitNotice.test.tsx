import React from 'react';
import Renderer from 'react-test-renderer';
import {AppState, Platform} from 'react-native';
import Ble from '../src/specs/NativeRenterBle.ts';
import {WalletHome} from '../src/wallet/WalletHome';
import {closeBoardSessions, orderClock, phoneClock, walletClock} from '../src/wallet/boardClock';
import {OwnerSession} from '../src/wallet/ownerSession';
import {account, device, pin, real, stops, world} from './fixtures/clockBoard';

// "운영자 허가가 필요합니다" on the wallet screens (WalletHome.tsx, connectBoard): said only of a board that ended
// the handshake. The whole wallet side with real sessions, against the stand-in of the board; the build has no source
// of network time, as it ships, so no session here tells the time.
let mockWorld: ReturnType<typeof world>;
let mockStored = '';
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
jest.mock('../src/specs/NativeRenterBle.ts', () => ({__esModule: true, default: new Proxy({}, {
  get: (_target, key) => key === 'loadDevices' ? async () => '[]' : (mockWorld.ble as unknown as Record<string | symbol, unknown>)[key]})}));
jest.mock('../src/specs/NativeOwnerWallet.ts', () => ({__esModule: true, default: new Proxy({}, {
  get: (_target, key) => key === 'setHomeProtection' ? async () => {} : key === 'loadProfile' ? async () => mockStored
    : key === 'compareAndSaveProfile' ? async (expected: string, next: string) => { if (expected !== mockStored) return false; mockStored = next; return true; }
    : (mockWorld.native as unknown as Record<string | symbol, unknown>)[key]})}));

const permit = '운영자 허가가 필요합니다', cancelled = '보드의 답을 받지 못했습니다. 다시 연결해 상태를 확인하세요.';
let tree: Renderer.ReactTestRenderer | undefined, nonce = 0;
const text = () => JSON.stringify(tree!.toJSON());
const pass = (ms = 0) => Renderer.act(async () => { await jest.advanceTimersByTimeAsync(ms); });
const go = async (screen: 'board') => {
  const next = <WalletHome permission={async () => true} honorExistingRental={false} rental={() => {}} orders={() => {}} tabbed requestScreen={{screen, nonce: ++nonce}} />;
  await Renderer.act(async () => { if (tree) tree.update(next); else tree = Renderer.create(next); });
  await pass();
};
const tap = async (label: string) => {
  const found = tree!.root.findAll(node => node.props.accessibilityLabel === label && typeof node.props.onPress === 'function')[0];
  expect([label, !!found]).toEqual([label, true]);
  await Renderer.act(async () => { found.props.onPress(); });
  await pass();
};
/** A board page asks the board: the deposit page's check. A second later Bluetooth is up and the handshake runs. */
const ask = async () => {
  await go('board');
  await tap('받기');
  await tap('내 보드 찾기');
  await tap('보드 연결해 확인');
  await pass(1000);
};
const handshaking = () => [mockWorld.b.radio, mockWorld.b.links.length];

// Whatever listens for the app going to the background, as the wallet side does.
const listeners = new Set<(state: string) => void>();
jest.spyOn(AppState, 'addEventListener').mockImplementation(((type: string, run: (state: string) => void) => {
  if (type === 'change') listeners.add(run);
  return {remove() { listeners.delete(run); }};
}) as never);
beforeEach(() => {
  jest.useFakeTimers({now: real * 1000});
  Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true});
  listeners.clear();
  mockStored = JSON.stringify({version: 2, exercised: true, mode: 'personal',
    verified: {boardFingerprint: device, address: account, generation: 7, network: '8283'},
    spendingBoard: {device, account, generation: 7, testedAt: real},
    enrollment: {version: 2, device, boardSPKI: pin, ca: 'MA==', certificateChain: ['MA==']}});
  tree = undefined;
});
afterEach(async () => {
  if (tree) await Renderer.act(async () => { tree!.unmount(); });
  for (const stop of stops.splice(0)) stop();
  closeBoardSessions('orders');
  closeBoardSessions('wallet');
  orderClock.begin({});
  walletClock.begin({});
  phoneClock.network = undefined;
  jest.useRealTimers();
});

test('a board that ends the handshake is one without a permit: the sentence, and the card on the board screen', async () => {
  mockWorld = world({near: ['board'], deaf: true});
  await ask();
  await pass(5000);
  expect(text()).toContain('보드가 연결을 받지 않습니다. 운영자 허가가 필요합니다.');
  await tap('돌아가기');
  expect(text()).toContain(permit);
});

test('a board page that is left while the handshake runs says nothing about a permit', async () => {
  mockWorld = world({near: ['board'], handshake: [3]});
  await ask();
  expect(handshaking()).toEqual([true, 0]);
  await tap('돌아가기');
  await pass(5000);
  expect(text()).not.toContain(permit);
  // What a step that was cut off says on these pages.
  expect(text()).toContain(cancelled);
});

test('nor does a session that another request took the board from while the handshake ran', async () => {
  mockWorld = world({near: ['board'], handshake: [3, 0]});
  await ask();
  expect(handshaking()).toEqual([true, 0]);
  const other = new OwnerSession(Ble as never, mockWorld.native, mockWorld.profile);
  const taking = other.connect('board');
  await pass(5000);
  await taking;
  expect(text()).not.toContain(permit);
  expect(text()).toContain(cancelled);
  await tap('돌아가기');
  expect(text()).not.toContain(permit);
  other.close();
});

test('nor does the app going to the background while the handshake ran', async () => {
  mockWorld = world({near: ['board'], handshake: [3]});
  await ask();
  expect(handshaking()).toEqual([true, 0]);
  expect(listeners.size).toBeGreaterThan(0);
  await Renderer.act(async () => { for (const run of [...listeners]) run('background'); });
  await pass(5000);
  expect(text()).not.toContain(permit);
  expect(text()).toContain(cancelled);
  await tap('돌아가기');
  expect(text()).not.toContain(permit);
});
