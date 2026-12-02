import React from 'react';
import Renderer from 'react-test-renderer';
import {Platform} from 'react-native';
import {hexToBytes} from '@nu54/protocol';
import vectors from './fixtures/board-seed-accounts.json';
import {fakeNode, transferLog} from './account-assets/fakeNode';
import {BoardLife, type BoardLifeProps} from '../src/wallet/BoardLife';
import {builtInServers} from '../src/wallet/networks';
import {readSeedChains, type SeedChainCode} from '../src/wallet/ownerWire';
import type {WalletStorage} from '../src/wallet/profile';
import {readProfiles} from '../src/wallet/readProfiles';
import {operatorListed} from '../src/wallet/SeedAccountAssets';
import {checkSeedChains, seedAddress, seedPathText, type VerifiedSeedAccount} from '../src/wallet/seedAccounts';
import type {ListedToken} from '../src/wallet/tokens';
import {generation, now, payer} from './fixtures/order';

// 체인과 계정 → a proven Ethereum Sepolia account reads the tokens the operator's signed list names for Sepolia, and
// never StableNet's (SeedAccountAssets.tsx operatorListed). Each network takes its own row of the list.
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
const sepoliaUsd = '0x406c5df7d2470ff148e457fabeb083bc401ec7c0';
const stableKrw = '0x6cc9a40694b62d37708c498f4f767f13807765ea';
const faucet = '0x' + '11'.repeat(20);
const account = seedAddress(entry(2, 0));
const sepolia: ListedToken[] = [{address: sepoliaUsd, symbol: 'tUSDC', decimals: 6}];
const stable: ListedToken[] = [{address: stableKrw, symbol: 'tKRW', decimals: 2}];

let tree: Renderer.ReactTestRenderer | undefined;
const node = fakeNode({chainId: 11155111, blocks: {0: {hash: readProfiles.eth.anchor}}, latest: 50, finalized: 40,
  logs: [transferLog(sepoliaUsd, faucet, account, 25_000_000n, 30, 0)],
  balance: key => key === `${sepoliaUsd}/${account.toLowerCase()}` ? 25_000_000n : 0n});
const native = {evmRpc: jest.fn((url: string, packet: string) => url === builtInServers.eth ? node.serve(url, packet) : Promise.reject(new Error('offline')))};
const text = () => JSON.stringify(tree?.toJSON() ?? '');
const flush = () => Renderer.act(async () => { for (let i = 0; i < 1000; i++) await Promise.resolve(); });
const button = (label: string) => tree!.root.findAll(item => item.props.label === label && typeof item.props.run === 'function')[0];
const press = async (label: string) => {
  expect([label, !!button(label)]).toEqual([label, true]);
  await Renderer.act(async () => { button(label).props.run(); });
  await flush();
};
async function openSepolia(lists: Pick<BoardLifeProps, 'listed' | 'listedSepolia'>) {
  const props: BoardLifeProps = {screen: 'accounts', stored: base, native: native as never, hasEnrollment: true, found: [{address: 'board', name: 'NU54'}], busy: false,
    scan() {}, go() {}, orders() {}, say() {}, wait() {}, copy() {}, seen() {},
    work: (run, failure) => { run().catch(failure); },
    withBoard: async (_handle, run) => run({
      seedWallet: async () => ({chains: checkSeedChains(readSeedChains(hexToBytes(vectors.chainsReply))), entries: []}),
      proveSeedAccount: async (chain: SeedChainCode, index: number) => verified(chain, index),
    } as never),
    commit: async () => {}, ...lists};
  await Renderer.act(async () => { tree = Renderer.create(<BoardLife {...props} />); });
  await flush();
  await press('보드 연결해 체인 읽기');
  await press('Ethereum Sepolia');
  await press('보드 연결해 주소 확인');
  await press('0번 잔액과 전송 기록 읽기');
}

beforeEach(() => {
  jest.useFakeTimers({now: now * 1000});
  Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true});
  node.calls.length = 0;
  native.evmRpc.mockClear();
});
afterEach(async () => { await Renderer.act(async () => { tree?.unmount(); }); tree = undefined; jest.useRealTimers(); });

test('each seed chain takes the operator list of its own network', () => {
  expect(operatorListed(1, {listed: stable, listedSepolia: sepolia})).toBe(stable);
  expect(operatorListed(2, {listed: stable, listedSepolia: sepolia})).toBe(sepolia);
  expect(operatorListed(2, {listed: stable})).toEqual([]);
  expect(operatorListed(1, {})).toEqual([]);
});

test('a Sepolia account reads the token the operator lists for Sepolia', async () => {
  await openSepolia({listed: stable, listedSepolia: sepolia});
  expect(native.evmRpc.mock.calls.every(([url]) => url === builtInServers.eth)).toBe(true);
  expect(text()).toContain('25.00');
  expect(text()).toContain('들어옴 +25.00 tUSDC');
  expect(text()).not.toContain('tKRW');
});

test('StableNet tokens are not read on Sepolia', async () => {
  await openSepolia({listed: stable});
  expect(text()).not.toContain('tKRW');
  expect(text()).toContain('이 네트워크에 등록한 토큰이 없어 읽을 기록이 없습니다.');
});
