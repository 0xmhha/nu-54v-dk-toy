import recorded from './fixtures/stablenet-native-transfers.json';
import {fakeNode, madeUpHash, transferLog, type NodeLog} from './account-assets/fakeNode';
import {
  historyChains, historyReadRpc, readAccountBalances, readTransferPage, transferOf, transferTopic, transferTime, type HistoryChain,
} from '../src/wallet/accountAssets';
import {assetFailure} from '../src/wallet/SeedAccountAssets';

// The balances and transfers of a board seed account, read straight from a node (accountAssets.ts). The StableNet
// replies are recorded from a local go-stablenet network (chain 8283) by indexer-go; see the fixture's `source`.
// What was not recorded (the finalized tag, balances) is set by each test.

const sender = '0xa3f8a358ce1bd6109aafb1045db035170e8b1581';
const receiver = '0x00000000000000000000000000000000000abcde';
const coin = '0x0000000000000000000000000000000000001000';
const recordedChain: HistoryChain = {...historyChains[1], genesis: recorded.blocks['0'].hash};
const krwc = {symbol: 'KRWC', decimals: 18};
const blocks = Object.fromEntries(Object.values(recorded.blocks).map(block => [Number(BigInt(block.number)), block]));

function node(more: Partial<Parameters<typeof fakeNode>[0]> = {}) {
  const made = fakeNode({chainId: 8283, blocks, latest: 100, finalized: 100, logs: recorded.logs as NodeLog[], ...more});
  return {...made, rpc: historyReadRpc('https://node.test/', made.serve)};
}

test('a StableNet coin transfer is the NativeCoinAdapter Transfer log, as recorded', async () => {
  const {rpc} = node();
  const out = await readTransferPage(rpc, recordedChain, sender, [krwc]);
  expect(out.rows.map(row => [row.direction, row.amount, row.counterparty, row.block, row.logIndex, row.final, row.confirmations, row.time]))
    .toEqual([['out', 2005n, receiver, 33n, 1, true, 68n, 0x6ac0fe3c], ['out', 1005n, receiver, 33n, 0, true, 68n, 0x6ac0fe3c]]);
  expect([out.from, out.to, out.head, out.finalized, out.done]).toEqual([0n, 100n, 100n, 100n, true]);
  expect(out.rows[0].tx).toBe('0xd63d9119486f35bc30dbd02dd3439aae3c8d9bf4ae60511e02ba47660005d638');
  const into = await readTransferPage(rpc, recordedChain, receiver, [krwc]);
  expect(into.rows.map(row => [row.direction, row.amount, row.counterparty])).toEqual([['in', 2005n, sender], ['in', 1005n, sender]]);
});

test('each range is asked once from the account and once to it, for the coin contract and the tokens together', async () => {
  const {rpc, calls} = node();
  const token = '0x' + '77'.repeat(20);
  await readTransferPage(rpc, recordedChain, sender, [krwc, {contract: token, symbol: 'tKRW', decimals: 2}]);
  const logs = calls.filter(call => call.method === 'eth_getLogs').map(call => call.params[0]);
  expect(logs).toEqual([
    {fromBlock: '0x0', toBlock: '0x64', address: [coin, token], topics: [transferTopic, '0x' + '0'.repeat(24) + sender.slice(2)]},
    {fromBlock: '0x0', toBlock: '0x64', address: [coin, token], topics: [transferTopic, null, '0x' + '0'.repeat(24) + sender.slice(2)]},
  ]);
  // The packet stays under the phone's 2,048-byte limit for eth_getLogs.
  expect(Math.max(...calls.map(call => JSON.stringify({jsonrpc: '2.0', method: call.method, params: call.params, id: 1}).length))).toBeLessThan(2048);
});

test('a range the node refuses is asked again over half as many blocks, and the page says how far it read', async () => {
  const {rpc, calls} = node({maxRange: 16});
  const chain = {...recordedChain, span: 64, minSpan: 8, calls: 40};
  const page = await readTransferPage(rpc, chain, sender, [krwc]);
  const ranges = calls.filter(call => call.method === 'eth_getLogs').map(call => {
    const {fromBlock, toBlock} = call.params[0] as {fromBlock: string; toBlock: string};
    return Number(BigInt(toBlock) - BigInt(fromBlock)) + 1;
  });
  expect(ranges.slice(0, 3)).toEqual([64, 32, 16]);
  expect([page.rows.length, page.span, page.from, page.done]).toEqual([2, 16, 0n, true]);
  // The budget of a page stops it before block 0, and the next page goes on below it with the accepted range.
  const short = await readTransferPage(rpc, {...chain, calls: 6}, sender, [krwc]);
  expect([short.rows.length, short.from, short.to, short.done, short.span]).toEqual([0, 69n, 100n, false, 16]);
  const next = await readTransferPage(rpc, {...chain, calls: 40}, sender, [krwc], {before: short.from, span: short.span});
  expect([next.rows.length, next.to, next.from, next.done]).toEqual([2, 68n, 0n, true]);
});

test('a node that refuses even the shortest range is reported, not shown as no transfers', async () => {
  const {rpc} = node({maxRange: 4});
  const failure = await readTransferPage(rpc, {...recordedChain, span: 64, minSpan: 8, calls: 40}, sender, [krwc]).catch(error => error);
  expect(failure.message).toBe('EVM_LOGS_REFUSED');
  expect(assetFailure(failure)).toContain('전송 기록 조회를 받아 주지 않았습니다');
});

test('another network, a reply about another account or a removed log is refused', async () => {
  const other = node({blocks: {...blocks, 0: {hash: madeUpHash(0)}}});
  await expect(readTransferPage(other.rpc, recordedChain, sender, [krwc])).rejects.toThrow('EVM_RPC_CHAIN');
  const stranger = transferLog(coin, '0x' + '11'.repeat(20), '0x' + '22'.repeat(20), 5n, 40, 0);
  const lying = node({logs: [...recorded.logs as NodeLog[], {...stranger, topics: [transferTopic, stranger.topics[1], '0x' + '0'.repeat(24) + sender.slice(2)]}]});
  // The node answers the "to the account" question with a log the account is in: accepted.
  expect((await readTransferPage(lying.rpc, recordedChain, sender, [krwc])).rows).toHaveLength(3);
  const scope = new Map([[coin, krwc]]);
  expect(() => transferOf(stranger, sender, scope, 0n, 100n)).toThrow('EVM_LOGS_SCOPE');
  expect(() => transferOf({...recorded.logs[0], removed: true}, sender, scope, 0n, 100n)).toThrow('EVM_LOGS_REORG');
  expect(() => transferOf(recorded.logs[0], sender, scope, 34n, 100n)).toThrow('EVM_LOGS_SCOPE');
  expect(() => transferOf({...recorded.logs[0], address: '0x' + '99'.repeat(20)}, sender, scope, 0n, 100n)).toThrow('EVM_LOGS_SCOPE');
  // indexer-go's rule: not three topics, not 32 bytes of data, or a value of zero is not a transfer.
  expect(transferOf({...recorded.logs[0], topics: [...recorded.logs[0].topics, recorded.logs[0].topics[1]]}, sender, scope, 0n, 100n)).toBeUndefined();
  expect(transferOf({...recorded.logs[0], data: '0x'}, sender, scope, 0n, 100n)).toBeUndefined();
  expect(transferOf({...recorded.logs[0], data: '0x' + '0'.repeat(64)}, sender, scope, 0n, 100n)).toBeUndefined();
});

test('a transfer above the finalized block is shown as not final, and a changed block refuses the page', async () => {
  const {rpc} = node({finalized: 20});
  const page = await readTransferPage(rpc, recordedChain, sender, [krwc]);
  expect(page.rows.map(row => [row.final, row.confirmations])).toEqual([[false, 68n], [false, 68n]]);
  const moved = node({finalized: 20, blocks: {...blocks, 33: {hash: madeUpHash(33), timestamp: '0x1'}}});
  await expect(readTransferPage(moved.rpc, recordedChain, sender, [krwc])).rejects.toThrow('EVM_LOGS_REORG');
  expect(assetFailure(new Error('EVM_LOGS_REORG'))).toBe('읽는 동안 블록이 바뀌었습니다. 다시 읽으세요.');
});

test('balances are read at the finalized and the newest block, by block hash', async () => {
  const token = '0x' + '77'.repeat(20);
  const {rpc, calls} = node({finalized: 33, balance: (key, blockHash) =>
    key === sender ? (blockHash === recorded.blocks['33'].hash ? 7n * 10n ** 18n : 6n * 10n ** 18n) : key === `${token}/${sender}` ? 12_345n : 0n});
  const read = await readAccountBalances(rpc, recordedChain, sender, [krwc, {contract: token, symbol: 'tKRW', decimals: 2}]);
  expect(read.rows.map(row => [row.token.symbol, row.finalized, row.latest])).toEqual([['KRWC', 7n * 10n ** 18n, 6n * 10n ** 18n], ['tKRW', 12_345n, 12_345n]]);
  expect([read.finalized.number, read.latest.number]).toEqual([33n, 100n]);
  expect(calls.filter(call => call.method === 'eth_getBalance').map(call => call.params[1]))
    .toEqual([{blockHash: recorded.blocks['33'].hash, requireCanonical: true}, {blockHash: recorded.blocks['100'].hash, requireCanonical: true}]);
});

test('the read client keeps the wallet endpoint rule and tells a refused log query apart', async () => {
  expect(() => historyReadRpc('http://node.test/', async () => '')).toThrow('WALLET_READ_HTTPS');
  const refused = historyReadRpc('https://node.test/', async () => JSON.stringify({jsonrpc: '2.0', id: 1, error: {code: -32005, message: 'too many'}}));
  await expect(refused('eth_getLogs', [{}])).rejects.toThrow('EVM_LOGS_REFUSED');
  await expect(refused('eth_chainId', [])).rejects.toThrow('WALLET_READ_RESPONSE');
  const other = historyReadRpc('https://node.test/', async () => JSON.stringify({jsonrpc: '2.0', id: 2, result: []}));
  await expect(other('eth_getLogs', [{}])).rejects.toThrow('WALLET_READ_RESPONSE');
  // Methods outside the wallet's list stay closed.
  await expect(other('eth_sendRawTransaction', ['0x00'])).rejects.toThrow('WALLET_READ_METHOD');
});

test('a block time is written in the phone time zone', () => {
  const seconds = 0x6ac0fe3c;
  const date = new Date(seconds * 1000);
  expect(transferTime(seconds)).toBe(`${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')} ` +
    `${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`);
});
