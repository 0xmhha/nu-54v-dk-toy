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
import {checkSeedChains, seedAddress, seedPathText, type VerifiedSeedAccount} from '../src/wallet/seedAccounts';
import {generation, now, payer} from './fixtures/order';

// 내 보드 → 체인과 계정 → a proven account: its balances and transfers, read from the network's server only when the
// owner asks (SeedAccountAssets.tsx). The servers are fakeNode stand-ins behind the phone's exchange.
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
const coin = '0x0000000000000000000000000000000000001000';
const faucet = '0x' + '11'.repeat(20);
const shop = '0x' + '22'.repeat(20);
const krwc = (whole: bigint) => whole * 10n ** 18n;
const first = seedAddress(entry(1, 0)), second = seedAddress(entry(1, 1));

let stored: WalletStorage, tree: Renderer.ReactTestRenderer | undefined, native: {evmRpc: jest.Mock} | null;
const stable = fakeNode({chainId: 8283, blocks: {0: {hash: readProfiles.stable.anchor}}, latest: 900, finalized: 897,
  logs: [transferLog(coin, faucet, first, krwc(2000n), 100, 0), transferLog(coin, first, shop, krwc(3n), 899, 1)],
  balance: key => key === first ? krwc(1997n) : key === second ? 5n : 0n});
const baseNode = fakeNode({chainId: 11155111, blocks: {0: {hash: readProfiles.eth.anchor}}, latest: 50, finalized: 40, logs: [],
  balance: key => key === first ? 10n ** 15n : 0n});
const text = () => JSON.stringify(tree?.toJSON() ?? '');
const flush = () => Renderer.act(async () => { for (let i = 0; i < 1000; i++) await Promise.resolve(); });
const button = (label: string) => tree!.root.findAll(node => node.props.label === label && typeof node.props.run === 'function')[0];
const press = async (label: string) => {
  expect([label, !!button(label)]).toEqual([label, true]);
  await Renderer.act(async () => { button(label).props.run(); });
  await flush();
};
async function open(code: SeedChainCode, label: string) {
  const props: BoardLifeProps = {screen: 'accounts', stored, native: native as never, hasEnrollment: true, found: [{address: 'board', name: 'NU54'}], busy: false,
    scan() {}, go() {}, orders() {}, say() {}, wait() {}, copy() {}, seen() {},
    work: (run, failure) => { run().catch(failure); },
    withBoard: async (_handle, run) => run({
      seedWallet: async () => ({chains: checkSeedChains(readSeedChains(hexToBytes(vectors.chainsReply))), entries: []}),
      proveSeedAccount: async (chain: SeedChainCode, index: number) => verified(chain, index),
    } as never),
    commit: async () => {}};
  await Renderer.act(async () => { tree = Renderer.create(<BoardLife {...props} />); });
  await flush();
  await press('보드 연결해 체인 읽기');
  await press(label);
  await press('보드 연결해 주소 확인');
  expect(text()).toContain(seedPathText(code, 0));
}

beforeEach(() => {
  jest.useFakeTimers({now: now * 1000});
  Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true});
  stored = base;
  stable.calls.length = 0; baseNode.calls.length = 0;
  native = {evmRpc: jest.fn((url: string, packet: string) => url === builtInServers.stable ? stable.serve(url, packet)
    : url === builtInServers.eth ? baseNode.serve(url, packet) : Promise.reject(new Error('offline')))};
});
afterEach(async () => { await Renderer.act(async () => { tree?.unmount(); }); tree = undefined; jest.useRealTimers(); });

test('nothing is read before the owner asks; then KRWC and its transfers show', async () => {
  await open(1, 'StableNet 테스트넷');
  expect(native!.evmRpc).not.toHaveBeenCalled();
  expect(text()).toContain('이 계정의 주소를 네트워크 설정의 서버에 보내 잔액과 기록을 읽습니다');
  await press('0번 잔액과 전송 기록 읽기');
  expect(native!.evmRpc.mock.calls.every(([url]) => url === builtInServers.stable)).toBe(true);
  expect(text()).toContain('"KRWC"');
  expect(text()).toContain('1,997.00');
  expect(text()).toContain('들어옴 +2,000.00 KRWC');
  expect(text()).toContain('0x1111…1111에서 · 블록 #100');
  expect(text()).toContain('나감 −3.00 KRWC');
  expect(text()).toContain('0x2222…2222으로 · 블록 #899');
  // Block 899 is above the finalized 897: two blocks seen, not final yet.
  expect(text()).toContain('확정 전 · 2블록 확인');
  expect(text()).toContain('블록 #0부터 #900까지 읽었습니다. 첫 블록까지 모두 읽었습니다.');
  expect(text()).toContain('수수료로 나간 KRWC는 기록에 나오지 않아');
  // The address is still shown once, where BoardAccounts shows it.
  const selectable = tree!.root.findAll(node => (node.type as unknown) === 'Text' && node.props.children === first);
  expect(selectable).toHaveLength(1);
});

test('an account the board does not send from warns when it holds money', async () => {
  await open(1, 'StableNet 테스트넷');
  await press('1번 잔액과 전송 기록 읽기');
  expect(text()).toContain('이 계정에 돈이 있습니다');
  expect(text()).toContain('이 범위에 들어오고 나간 기록이 없습니다.');
});

test('Ethereum Sepolia shows its ETH balance and says why ETH sends are not listed', async () => {
  await open(2, 'Ethereum Sepolia');
  await press('0번 잔액과 전송 기록 읽기');
  expect(native!.evmRpc.mock.calls.every(([url]) => url === builtInServers.eth)).toBe(true);
  expect(text()).toContain('"ETH"');
  expect(text()).toContain('0.001');
  expect(text()).toContain('Ethereum Sepolia의 ETH 송금은 체인에 기록이 남지 않아 여기에 나오지 않습니다');
  expect(text()).toContain('이 네트워크에 등록한 토큰이 없어 읽을 기록이 없습니다.');
  // Not a deposit page: no wording that offers it, and the money of an account the board cannot send from is called out.
  expect(text().includes('받기')).toBe(false);
  expect(text()).toContain('이 계정에 돈이 있습니다');
});

test('a server that fails, a network turned off, Bitcoin through an own server and an app without the chain reader', async () => {
  native = {evmRpc: jest.fn(async () => { throw new Error('offline'); })};
  await open(1, 'StableNet 테스트넷');
  await press('0번 잔액과 전송 기록 읽기');
  expect(text()).toContain('서버에서 읽지 못했습니다. 인터넷 연결과 네트워크 설정의 서버를 확인하세요.');
  await Renderer.act(async () => { tree!.unmount(); });
  tree = undefined;

  stored = {...base, walletRead: {selection: {id: 'stable', account: 0, hidden: false}, endpoints: {btc: 'https://bitcoin.example/'}, contacts: [], observations: [], disabled: ['eth']}};
  await open(2, 'Ethereum Sepolia');
  await press('0번 잔액과 전송 기록 읽기');
  expect(text()).toContain('네트워크 설정에서 꺼 둔 네트워크입니다');
  await press('체인 목록');
  await press('Bitcoin Signet');
  await press('보드 연결해 주소 확인');
  await press('0번 잔액과 전송 기록 읽기');
  expect(text()).toContain('Bitcoin은 공개 Signet 조회 서비스로만 읽습니다');
  expect(text()).toContain('Bitcoin 계정의 전송 기록은 아직 보여 주지 않습니다.');
  await Renderer.act(async () => { tree!.unmount(); });
  tree = undefined;

  stored = base;
  native = null;
  await open(1, 'StableNet 테스트넷');
  await press('0번 잔액과 전송 기록 읽기');
  expect(text()).toContain('이 앱에서는 체인을 읽을 수 없습니다.');
});

test('an older page is read on request, below the last one', async () => {
  const far = fakeNode({chainId: 8283, blocks: {0: {hash: readProfiles.stable.anchor}}, latest: 300_000, finalized: 300_000,
    logs: [transferLog(coin, faucet, first, krwc(7n), 10, 0)]});
  native = {evmRpc: jest.fn((url: string, packet: string) => far.serve(url, packet))};
  await open(1, 'StableNet 테스트넷');
  await press('0번 잔액과 전송 기록 읽기');
  // Twelve ranges of 10,000 blocks fit in one page's 24 calls.
  expect(text()).toContain('블록 #180001부터 #300000까지 읽었습니다.');
  await press('이전 기록 더 읽기');
  expect(text()).toContain('블록 #60001부터 #300000까지 읽었습니다.');
  await press('이전 기록 더 읽기');
  expect(text()).toContain('들어옴 +7.00 KRWC');
  expect(text()).toContain('첫 블록까지 모두 읽었습니다.');
  expect(button('이전 기록 더 읽기')).toBeUndefined();
});
