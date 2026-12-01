import React from 'react';
import Renderer from 'react-test-renderer';
import {Platform} from 'react-native';
import {hexToBytes} from '@nu54/protocol';
import vectors from './fixtures/board-seed-accounts.json';
import {BoardLife, boardLifeTitles, type BoardLifeProps} from '../src/wallet/BoardLife';
import {seedFailure} from '../src/wallet/BoardAccounts';
import {readSeedChains, type SeedChainCode} from '../src/wallet/ownerWire';
import {decodeWalletStorage, type WalletStorage} from '../src/wallet/profile';
import {boardSignsFrom, checkSeedChains, seedAddress, seedPathText, type VerifiedSeedAccount} from '../src/wallet/seedAccounts';
import type {BoardWait} from '../src/wallet/boardSteps';
import {generation, now, payer} from './fixtures/order';

// 내 보드 → 체인과 계정: the chains of the board's seed, an account added with SW1, and addresses shown only after
// the session proved them (seedAccounts.test.ts checks the proof itself).
jest.mock('../src/specs/NativeShopQr.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeSubscriptionAlerts.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({__esModule: true, default: null}));

const device = 'ab'.repeat(32);
const base: WalletStorage = {version: 2, exercised: false, mode: 'personal',
  verified: {boardFingerprint: device, address: payer, generation: Number(generation), network: '8283'},
  spendingBoard: {device, account: payer, generation: Number(generation), testedAt: now, returnAddress: '0x' + 'cd'.repeat(20)}};
const entry = (code: number, index: number) => {
  const row = vectors.accounts.find(item => item.code === code && item.index === index)!;
  return {code, index, publicKey: hexToBytes(row.publicKey), hash: hexToBytes(row.hash)};
};
const verified = (code: SeedChainCode, index: number): VerifiedSeedAccount =>
  ({code, index, address: seedAddress(entry(code, index)), publicKey: vectors.accounts.find(row => row.code === code && row.index === index)!.publicKey, path: seedPathText(code, index)});

let stored: WalletStorage, tree: Renderer.ReactTestRenderer | undefined, message = '', props: BoardLifeProps;
let session: Record<string, jest.Mock>;
const waits: BoardWait[] = [], went: string[] = [];
const text = () => JSON.stringify(tree?.toJSON() ?? '');
const flush = () => Renderer.act(async () => { for (let i = 0; i < 40; i++) await Promise.resolve(); });
const button = (label: string) => tree!.root.findAll(node => node.props.label === label && typeof node.props.run === 'function')[0];
const press = async (label: string) => {
  expect([label, !!button(label)]).toEqual([label, true]);
  await Renderer.act(async () => { button(label).props.run(); });
  await flush();
};
async function open() {
  props = {screen: 'accounts', stored, native: null, hasEnrollment: true, found: [{address: 'board', name: 'NU54'}], busy: false,
    scan() {}, go: next => { went.push(next); }, orders() {}, say: value => { message = value; }, wait: wait => { if (wait) waits.push(wait); }, copy() {}, seen() {},
    work: (run, failure) => { run().catch(error => { message = failure(error); }); },
    withBoard: async (_handle, run) => run(session as never),
    commit: async change => { stored = decodeWalletStorage(JSON.stringify(change(stored))); }};
  await Renderer.act(async () => { tree = Renderer.create(<BoardLife {...props} />); });
  await flush();
}

beforeEach(() => {
  jest.useFakeTimers({now: now * 1000});
  Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true});
  stored = base; message = ''; waits.length = 0; went.length = 0;
  session = {
    seedWallet: jest.fn(async () => ({chains: checkSeedChains(readSeedChains(hexToBytes(vectors.chainsReply))), entries: []})),
    proveSeedAccount: jest.fn(async (code: SeedChainCode, index: number) => verified(code, index)),
    // The test seed's vectors stop at StableNet 1; a later account is made up here, its proof is not under test.
    addSeedAccount: jest.fn(async (_generation: bigint, code: SeedChainCode, index: number, onBoard: () => void) => {
      onBoard();
      return {code, index, address: '0x' + '12'.repeat(20), publicKey: '02' + '34'.repeat(32), path: seedPathText(code, index)};
    }),
  };
});
afterEach(async () => { await Renderer.act(async () => { tree?.unmount(); }); tree = undefined; jest.useRealTimers(); });

test('the page is reached from 내 보드 and waits for the signing test', async () => {
  expect(boardLifeTitles.accounts).toBe('체인과 계정');
  stored = {...base, spendingBoard: undefined};
  await open();
  expect(text()).toContain('아직 쓸 수 없습니다');
  expect(session.seedWallet).not.toHaveBeenCalled();
});

test('chains are read from the board, and an address shows only once it was proven', async () => {
  await open();
  expect(text()).not.toContain('Bitcoin Signet');
  await press('보드 연결해 체인 읽기');
  expect(session.seedWallet).toHaveBeenCalledWith(generation);
  expect(text()).toContain('계정 3개 · Signet BTC');
  await press('Bitcoin Signet');
  const address = seedAddress(entry(3, 0));
  expect(text()).toContain('이 앱은 Signet만 읽습니다');
  expect(text()).not.toContain(address);
  await press('보드 연결해 주소 확인');
  expect(session.proveSeedAccount.mock.calls).toEqual([[3, 0], [3, 1], [3, 2]]);
  expect([text().includes(address), text().includes('tb1qgadxe2kacxtw44un284vskrn6w2xgsmm7h2hfg'), message]).toEqual([true, true, '보드의 서명과 주소를 이 휴대전화에서 확인했습니다.']);
  // The board does not send from these accounts yet.
  expect(text()).toContain('아직 입금할 수 없습니다');
  await Renderer.act(async () => { jest.advanceTimersByTime(600_000); });
  expect(text()).not.toContain(address);
});

test('Ethereum Sepolia says its addresses are the StableNet ones', async () => {
  await open();
  await press('보드 연결해 체인 읽기');
  await press('Ethereum Sepolia');
  expect(text()).toContain('같은 번호의 StableNet 계정과 주소가 같습니다');
  await press('보드 연결해 주소 확인');
  expect(text()).toContain('0xf278cf59f82edcf871d630f28ecc8056f25c1cdb');
});

test('the next account opens on SW1 alone', async () => {
  await open();
  await press('보드 연결해 체인 읽기');
  await press('StableNet 테스트넷');
  expect(text()).toContain(seedPathText(1, 2));
  await press('보드에서 2번 계정 열기');
  expect(session.addSeedAccount.mock.calls[0].slice(0, 3)).toEqual([generation, 1, 2]);
  expect(waits).toEqual([expect.objectContaining({flow: 'account', step: 'approve'})]);
  expect(waits[0].note).toContain('PIN은 묻지 않습니다');
  expect(message).toBe('StableNet 테스트넷 2번 계정을 열었습니다.');
  expect(text()).toContain('3개 / 8개');
  expect(text()).toContain('0x' + '12'.repeat(20));
  expect(button('보드에서 3번 계정 열기')).toBeDefined();
});

test('a board without a seed says so and keeps the other pages', async () => {
  session.seedWallet.mockRejectedValueOnce(new Error('BOARD_NO_SEED'));
  await open();
  await press('보드 연결해 체인 읽기');
  expect(text()).toContain('이 보드는 체인별 계정을 지원하지 않습니다');
  expect(message).toContain('받기, 결제, 반납은 그대로 쓸 수 있습니다');
  for (const reason of ['SEED_ADDRESS', 'SEED_ACCOUNT_SIGNATURE', 'SEED_BOARD_SIGNATURE']) expect(seedFailure(new Error(reason))).toContain('보내지 마세요');
  expect(seedFailure(new Error('BOARD_REFUSED'))).toBe('보드에서 거절했습니다. 바뀐 것은 없습니다.');
});

test('only an account the board signs from is offered for deposits', async () => {
  expect([boardSignsFrom(1, 0), boardSignsFrom(1, 1), boardSignsFrom(2, 0), boardSignsFrom(3, 0)]).toEqual([true, false, false, false]);
  const qr = () => tree!.root.findAll(node => (node.type as unknown) === 'Image' && /QR/.test(node.props.accessibilityLabel ?? '')).map(node => node.props.accessibilityLabel);
  const shares = () => tree!.root.findAll(node => typeof node.props.run === 'function' && /공유|복사/.test(node.props.label ?? '')).map(node => node.props.label);
  const selectable = (address: string) => tree!.root.findAll(node => (node.type as unknown) === 'Text' && node.props.children === address).map(node => !!node.props.selectable);
  await open();
  await press('보드 연결해 체인 읽기');
  await press('StableNet 테스트넷');
  await press('보드 연결해 주소 확인');
  // StableNet 0 is the board account of the receive screen: QR and share as before. Account 1 is proven, not offered.
  expect([qr(), shares()]).toEqual([['StableNet 테스트넷 0번 계정 주소 QR'], ['0번 주소 공유']]);
  expect(selectable(seedAddress(entry(1, 0)))).toEqual([true]);
  expect(selectable(seedAddress(entry(1, 1)))).toEqual([false]);
  expect(tree!.root.findAll(node => node.props.testID === 'seed-account-not-yet-1-1')).not.toHaveLength(0);
  await press('체인 목록');
  for (const label of ['Ethereum Sepolia', 'Bitcoin Signet']) {
    await press(label);
    await press('보드 연결해 주소 확인');
    expect([qr(), shares(), text().includes('아직 입금할 수 없습니다'), text().includes('받기')]).toEqual([[], [], true, false]);
    await press('체인 목록');
  }
});
