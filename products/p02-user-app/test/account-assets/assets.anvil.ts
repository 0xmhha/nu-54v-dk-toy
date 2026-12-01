import {hexToBytes} from '@nu54/protocol';
import vectors from '../fixtures/board-seed-accounts.json';
import {historyChains, historyReadRpc, readAccountBalances, readTransferPage, type HistoryChain} from '../../src/wallet/accountAssets';
import {seedAddress} from '../../src/wallet/seedAccounts';
import {forward, krwcStandIn, selector, startAnvil, tokenStandIn, type Anvil} from './anvil';

// The account asset reader against a real EVM node, offline: Anvil with chain id 8283, KRWC as a NativeCoinAdapter
// stand-in at 0x…1000 and a two-decimal token (anvil.ts). Transfers go in and out of the board's StableNet account 0,
// the node refuses eth_getLogs ranges longer than a public node might, and blocks become final as Anvil finalizes them
// (64 behind the newest). Anvil does not reorganize here, so a transfer only moves from not final to final.
//
//   cd products/p02-user-app && node ../../scripts/test-jest.cjs --runInBand --config test/account-assets/anvil.jest.config.cjs

const row = vectors.accounts.find(item => item.code === 1 && item.index === 0)!;
const board = seedAddress({code: 1, index: 0, publicKey: hexToBytes(row.publicKey), hash: hexToBytes(row.hash)});
const coin = '0x0000000000000000000000000000000000001000';
const token = '0x0000000000000000000000000000000000007777';
const shop = '0x' + '22'.repeat(20);
const word = (value: string | bigint) => (typeof value === 'bigint' ? value.toString(16) : value.slice(2)).padStart(64, '0');
const krwc = (whole: bigint) => whole * 10n ** 18n;
const longest = 8;

let anvil: Anvil, chain: HistoryChain, faucet: string;
const send = async (from: string, to: string, data: string, value = 0n) => {
  const hash = await anvil.call('eth_sendTransaction', [{from, to, data, value: '0x' + value.toString(16), gas: '0x30000'}]);
  let receipt = null;
  // Anvil mines each transaction at once, but its receipt can show a moment later.
  for (let tries = 0; !receipt && tries < 100; tries++) {
    receipt = await anvil.call('eth_getTransactionReceipt', [hash]);
    if (!receipt) await new Promise(resolve => setTimeout(resolve, 50));
  }
  expect(receipt?.status).toBe('0x1');
  return receipt;
};
/** The phone's exchange to Anvil, with a public node's limit on eth_getLogs ranges. */
const phone = () => {
  const post = forward(anvil);
  const asked: number[] = [];
  const rpc = historyReadRpc('https://anvil.test/', async (_url, packet) => {
    const request = JSON.parse(packet);
    if (request.method === 'eth_getLogs') {
      const {fromBlock, toBlock} = request.params[0];
      const range = Number(BigInt(toBlock) - BigInt(fromBlock)) + 1;
      asked.push(range);
      if (range > longest) return JSON.stringify({jsonrpc: '2.0', id: request.id, error: {code: -32005, message: `query exceeds max block range ${longest}`}});
    }
    return post(packet);
  });
  return {rpc, asked};
};

beforeAll(async () => {
  anvil = await startAnvil(8283);
  chain = {...historyChains[1], genesis: (await anvil.call('eth_getBlockByNumber', ['0x0', false])).hash, span: 64, minSpan: 4, calls: 200};
  [faucet] = await anvil.call('eth_accounts');
  await anvil.call('anvil_setCode', [coin, krwcStandIn]);
  await anvil.call('anvil_setCode', [token, tokenStandIn]);
  await anvil.call('anvil_setStorageAt', [token, '0x' + word(faucet), '0x' + word(1_000_000n)]);
  await anvil.call('anvil_impersonateAccount', [board]);
  // Thirty empty blocks first, so the history is longer than the node's range limit.
  await anvil.call('anvil_mine', ['0x1e']);
  // In: 2,000 KRWC from the faucet; 123.45 tKRW. Out: 3 KRWC and 0.45 tKRW to a shop. Then a plain value transaction.
  await send(faucet, coin, '0x' + selector('send(address)') + word(board), krwc(2000n));
  await send(faucet, token, '0x' + selector('transfer(address,uint256)') + word(board) + word(12_345n));
  await send(board, coin, '0x' + selector('send(address)') + word(shop), krwc(3n));
  await send(board, token, '0x' + selector('transfer(address,uint256)') + word(shop) + word(45n));
  await send(faucet, board, '0x', 1n);
}, 60_000);
afterAll(() => anvil?.stop());

test('transfers in and out show with their counterparty, block and state; a plain value send has no log', async () => {
  const {rpc, asked} = phone();
  const tokens = [{symbol: 'KRWC', decimals: 18}, {contract: token, symbol: 'tKRW', decimals: 2}];
  const page = await readTransferPage(rpc, chain, board, tokens);
  expect(page.rows.map(item => [item.direction, item.token.symbol, item.amount, item.counterparty, item.final])).toEqual([
    ['out', 'tKRW', 45n, shop, false], ['out', 'KRWC', krwc(3n), shop, false],
    ['in', 'tKRW', 12_345n, faucet.toLowerCase(), false], ['in', 'KRWC', krwc(2000n), faucet.toLowerCase(), false]]);
  expect(page.rows.map(item => item.block)).toEqual([34n, 33n, 32n, 31n]);
  expect([page.head, page.finalized, page.from, page.done]).toEqual([35n, 0n, 0n, true]);
  // The node refused the first ranges; the reader came down to what it accepts.
  expect(asked.slice(0, 4)).toEqual([36, 32, 16, 8]);
  expect(Math.max(...asked.slice(4))).toBeLessThanOrEqual(longest);
  for (const item of page.rows) {
    expect((await anvil.call('eth_getBlockByNumber', ['0x' + item.block.toString(16), false])).hash).toBe(item.blockHash);
    expect(item.time).toEqual(expect.any(Number));
  }
});

test('blocks the node has finalized make the transfers final, counted from the newest block', async () => {
  await anvil.call('anvil_mine', ['0x46']);
  const {rpc} = phone();
  const page = await readTransferPage(rpc, chain, board, [{symbol: 'KRWC', decimals: 18}]);
  const head = BigInt((await anvil.call('eth_getBlockByNumber', ['latest', false])).number);
  const finalized = BigInt((await anvil.call('eth_getBlockByNumber', ['finalized', false])).number);
  expect(finalized).toBeGreaterThanOrEqual(33n);
  expect(page.rows.map(item => [item.amount, item.final, item.confirmations])).toEqual([[krwc(3n), true, head - 33n + 1n], [krwc(2000n), true, head - 31n + 1n]]);
});

test('KRWC is the account balance, and the token at 0x…1000 reads the same; fees are why it is not 1,997', async () => {
  const {rpc} = phone();
  const read = await readAccountBalances(rpc, chain, board, [{symbol: 'KRWC', decimals: 18}, {contract: coin, symbol: 'WKRC', decimals: 18},
    {contract: token, symbol: 'tKRW', decimals: 2}]);
  const [native, asToken, tkrw] = read.rows;
  expect(asToken.finalized).toBe(native.finalized);
  expect(tkrw.latest).toBe(12_300n);
  // 2,000 in, 3 out, 1 wei by a plain send that left no log, less the gas of the two transactions the account paid.
  const logged = krwc(1997n) + 1n;
  expect(native.latest).toBeLessThan(logged);
  expect(logged - native.latest).toBeLessThan(10n ** 16n);
});

test('a page below the last one goes on where it stopped', async () => {
  const {rpc} = phone();
  const first = await readTransferPage(rpc, {...chain, calls: 6}, board, [{symbol: 'KRWC', decimals: 18}]);
  expect(first.done).toBe(false);
  const rest = await readTransferPage(rpc, chain, board, [{symbol: 'KRWC', decimals: 18}], {before: first.from, span: first.span});
  expect(rest.to).toBe(first.from - 1n);
  expect([...first.rows, ...rest.rows].map(item => item.amount)).toEqual([krwc(3n), krwc(2000n)]);
});
