import {execFileSync} from 'node:child_process';
import {readFileSync} from 'node:fs';
import {request} from 'node:https';
import {
  historyChains, historyReadRpc, readAccountBalances, readTransferPage, transferTopic, type Transfer,
} from '../../src/wallet/accountAssets';
import {formatReadAmount} from '../../src/wallet/readProfiles';
import {builtInServers} from '../../src/wallet/networks';

// The account asset reader against the public StableNet test network (chain 8283, KRWC at 0x…1000). It goes on the
// internet, so it never runs by default: testnet.jest.config.cjs refuses to load without NU54_TESTNET_SMOKE=1, and the
// owner approves each run. This file only reads. testnet-scenario.sh sends the scenario's two transactions with the test
// keys first and passes what it did in NU54_SMOKE_EVIDENCE; without that file only the read checks run.
//
// Every result of accountAssets.ts (the module the screen uses) is held against `cast`, which reads the same node on its
// own: `cast chain-id`, `cast balance --block`, `cast logs`, `cast receipt`.

const account = (process.env.NU54_SMOKE_ACCOUNT ?? '').toLowerCase();
const endpoint = process.env.NU54_SMOKE_RPC || builtInServers.stable;
const evidence = process.env.NU54_SMOKE_EVIDENCE
  ? JSON.parse(readFileSync(process.env.NU54_SMOKE_EVIDENCE, 'utf8')) as {
    holder: string; peer: string; amount: string; back: string; sendTx: string; sendBlock: string; fundTx?: string; returnTx: string;
    /** This run's first block and the holder's balance there; the end only when this run sent something. */
    start: string; holderStart: string; end?: string; holderEnd?: string; gasPrice: string;
  }
  : undefined;
const coin = '0x0000000000000000000000000000000000001000';
const chain = historyChains[1];
const krwc = [{symbol: 'KRWC', decimals: 18}];

const exchange = (url: string, packet: string) => new Promise<string>((resolve, reject) => {
  const sent = request(url, {method: 'POST', headers: {'content-type': 'application/json'}, timeout: 15_000}, reply => {
    let text = '';
    reply.on('data', chunk => { text += chunk; });
    reply.on('end', () => reply.statusCode === 200 ? resolve(text) : reject(new Error('HTTP ' + reply.statusCode)));
  });
  sent.on('timeout', () => sent.destroy(new Error('timeout')));
  sent.on('error', reject);
  sent.end(packet);
});
const cast = (...args: string[]) => execFileSync(process.env.CAST ?? 'cast', [...args, '--rpc-url', endpoint], {encoding: 'utf8'}).trim();
/** Newer cast wraps --json output as {schema_version, success, data}; older cast prints the object itself. */
const castJson = (...args: string[]) => {
  const value = JSON.parse(cast(...args, '--json'));
  return value && typeof value === 'object' && 'schema_version' in value && 'data' in value ? value.data : value;
};
const castBalance = (address: string, block: bigint) => BigInt(cast('balance', address, '--block', block.toString()));
/** eth_getLogs sent by cast itself (`cast rpc`), so a null topic position can be asked for. */
const castLogs = (from: bigint, to: bigint, topics: (string | null)[]) => JSON.parse(execFileSync(process.env.CAST ?? 'cast',
  ['rpc', 'eth_getLogs', JSON.stringify({fromBlock: '0x' + from.toString(16), toBlock: '0x' + to.toString(16), address: coin, topics}), '--rpc-url', endpoint],
  {encoding: 'utf8'})) as {topics: string[]; data: string; transactionHash: string; logIndex: string}[];
const topic = (address: string) => '0x' + '0'.repeat(24) + address.toLowerCase().slice(2);
const rpc = historyReadRpc(endpoint, exchange);

/** The module's transfers from `after` + 1 up to the newest block, reading older pages as the screen's button does. */
async function transfersSince(after: bigint) {
  let page = await readTransferPage(rpc, chain, account, krwc);
  const rows: Transfer[] = [...page.rows];
  while (page.from > after + 1n && !page.done) {
    page = await readTransferPage(rpc, chain, account, krwc, {before: page.from, span: page.span});
    rows.push(...page.rows);
  }
  return {rows: rows.filter(row => row.block > after), head: page.head};
}

beforeAll(() => {
  if (!/^0x[0-9a-f]{40}$/.test(account)) throw new Error('Set NU54_SMOKE_ACCOUNT to the account to read (0x…)');
  if (cast('chain-id') !== '8283') throw new Error('The node does not answer chain id 8283');
});

test('the network is StableNet 8283 with the genesis the app pins', async () => {
  expect(BigInt(await rpc('eth_chainId', []) as string)).toBe(8283n);
  expect(castJson('block', '0').hash).toBe(chain.genesis);
});

test('KRWC: the module, the token at 0x…1000 and cast balance agree at the same blocks', async () => {
  const read = await readAccountBalances(rpc, chain, account, [...krwc, {contract: coin, symbol: 'WKRC', decimals: 18}]);
  const [native, asToken] = read.rows;
  console.log(`KRWC ${formatReadAmount(native.finalized.toString(), 18)} at finalized block ${read.finalized.number}, ` +
    `${formatReadAmount(native.latest.toString(), 18)} at block ${read.latest.number}`);
  expect(native.finalized).toBe(castBalance(account, read.finalized.number));
  expect(native.latest).toBe(castBalance(account, read.latest.number));
  expect(asToken.finalized).toBe(native.finalized);
});

test('the first page of KRWC transfers is what cast logs finds over the same blocks', async () => {
  const page = await readTransferPage(rpc, chain, account, krwc);
  console.log(`read blocks ${page.from}..${page.to} (finalized ${page.finalized}, range ${page.span}), ${page.rows.length} transfers\n` +
    page.rows.map(row => `  ${row.direction} ${formatReadAmount(row.amount.toString(), 18)} KRWC ${row.counterparty} block ${row.block} ${row.final ? 'final' : 'not final'} ${row.tx}`).join('\n'));
  const keys = new Set<string>();
  for (let from = page.from; from <= page.to; from += BigInt(page.span)) {
    const to = from + BigInt(page.span) - 1n < page.to ? from + BigInt(page.span) - 1n : page.to;
    for (const position of [1, 2]) {
      const logs = castLogs(from, to, position === 1 ? [transferTopic, topic(account)] : [transferTopic, null, topic(account)]);
      for (const log of logs) if (log.topics[position].toLowerCase() === topic(account) && BigInt(log.data) !== 0n)
        keys.add(`${log.transactionHash.toLowerCase()}/${Number(BigInt(log.logIndex))}`);
    }
  }
  expect(new Set(page.rows.map(row => `${row.tx}/${row.logIndex}`))).toEqual(keys);
});

(evidence ? test : test.skip)('scenario: holder sends to peer, tops peer up for gas, peer sends half back; history and gas explain the balance', async () => {
  const e = evidence!;
  expect(e.holder.toLowerCase()).toBe(account);
  const {rows} = await transfersSince(BigInt(e.sendBlock) - 1n);
  const row = (tx: string) => rows.find(item => item.tx === tx.toLowerCase());
  const send = row(e.sendTx), back = row(e.returnTx);
  // Step 1 may come from an earlier run; it has to be in the history all the same.
  expect([send?.direction, send?.amount, send?.counterparty]).toEqual(['out', BigInt(e.amount), e.peer.toLowerCase()]);
  if (e.fundTx) expect([row(e.fundTx)?.direction, row(e.fundTx)?.counterparty]).toEqual(['out', e.peer.toLowerCase()]);
  expect([back?.direction, back?.amount, back?.counterparty]).toEqual(['in', BigInt(e.back), e.peer.toLowerCase()]);
  const stepGas = (() => { const r = castJson('receipt', e.sendTx); return BigInt(r.gasUsed) * BigInt(r.effectiveGasPrice); })();
  console.log(`gas price ${e.gasPrice} wei; step 1 cost the holder ${stepGas} wei of gas besides ${e.amount} wei`);
  // The peer's side, as cast sees it.
  const returned = castJson('receipt', e.returnTx);
  const logs = castLogs(BigInt(returned.blockNumber), BigInt(returned.blockNumber), [transferTopic, topic(e.peer)]);
  expect(logs.map(log => log.transactionHash.toLowerCase())).toContain(e.returnTx.toLowerCase());

  if (!e.end || !e.holderEnd) {
    console.log('every step was already on chain, so this run sent nothing and has no balance change to explain; NU54_SMOKE_FRESH=1 runs a new round');
    return;
  }
  // Over this run: every KRWC move of the holder is a Transfer log; gas is not, so it comes from the receipts of the
  // transactions the holder sent (no fee delegation here: type 0x16 would be paid by another account). The two balances
  // were read by cast when the run started and ended.
  const start = BigInt(e.start), end = BigInt(e.end);
  const window = rows.filter(item => item.block > start && item.block <= end);
  const moved = window.reduce((sum, item) => sum + (item.direction === 'in' ? item.amount : item.direction === 'out' ? -item.amount : 0n), 0n);
  let gas = 0n;
  for (const tx of new Set(window.map(item => item.tx))) {
    const paid = castJson('receipt', tx);
    if (paid.from.toLowerCase() !== account) continue;
    expect(paid.type).not.toBe('0x16');
    gas += BigInt(paid.gasUsed) * BigInt(paid.effectiveGasPrice);
  }
  const change = BigInt(e.holderEnd) - BigInt(e.holderStart);
  console.log(`holder over blocks ${start + 1n}..${end}: transfers ${moved} wei, gas ${gas} wei, balance change ${change} wei`);
  expect(change).toBe(moved - gas);
});
