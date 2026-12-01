import {bytesToHex, hexToBytes, stableNetCoin} from '@nu54/protocol';
import {hash160} from './chainAccounts.ts';
import type {ChainRpc} from './chainTransfer.ts';
import {checkEvmNetwork, normalizeEvmAddress, type EvmChain} from './evmTransfer.ts';
import type {Exchange} from './networks.ts';
import {readEndpoint, readProfiles, walletReadRpc} from './readProfiles.ts';
import {readPublicSignet, signetIndexer} from './signetIndexer.ts';

// The balances and the on-chain transfers of one board seed account, read by this phone straight from a chain node
// (docs/content/commercial/architecture/board-account-assets.md, plan A: no server of ours in between). Nothing here is
// stored: a page is read when the owner asks and is gone when the screen closes.
//
// StableNet's own coin (KRWC, `WKRC` as a token, 18 decimals) has no transfer of its own in eth_getLogs, but go-stablenet
// writes every native value move, top-level or internal, mint or burn, as an ERC-20 `Transfer(from, to, value)` log of
// the NativeCoinAdapter system contract at 0x…1000; a reverted move leaves no log, and fees leave none either. The rule
// is the one indexer-go (stable-platform, Apache-2.0) applies in x/stablenet/accounting.go `nativeTransfer`: the log's
// address is the adapter, it has three topics with the Transfer signature, 32 bytes of data, and a value of zero is
// skipped. Rewritten here in TypeScript; no code was copied. Ethereum Sepolia's coin (ETH) has no such log, so on Ethereum
// Sepolia only token transfers are listed.

export type AssetToken = {
  symbol: string; decimals: number;
  /** The token contract; undefined for the network's own coin. */
  contract?: string;
};

export type HistoryChain = {
  chain: EvmChain; genesis: string; label: string;
  coin: {symbol: string; decimals: number};
  /** The contract whose Transfer logs are the coin's own moves, when the chain writes them (StableNet). */
  coinLog?: string;
  /** Blocks one eth_getLogs call asks for at first. A refused call is asked again over half as many, down to minSpan. */
  span: number; minSpan: number;
  /** eth_getLogs calls one page may spend. */
  calls: number;
};

/** The EVM chains of the board seed (seedAccounts.ts seedChains 1 and 2). */
export const historyChains: Record<1 | 2, HistoryChain> = {
  1: {chain: '8283', genesis: readProfiles.stable.anchor, label: 'StableNet 테스트넷', coin: {symbol: stableNetCoin.label, decimals: 18},
    coinLog: stableNetCoin.asset, span: 10_000, minSpan: 50, calls: 24},
  2: {chain: '11155111', genesis: readProfiles.eth.anchor, label: 'Ethereum Sepolia', coin: {symbol: 'ETH', decimals: 18},
    span: 2_000, minSpan: 50, calls: 24},
};

/** A page stops looking further back once it holds this many transfers. */
export const pageRows = 20;
/** At most this many tokens are asked for in one call, which keeps the request under the phone's 2,048-byte limit. */
export const maxTokens = 13;
/** A call that returns more logs than this is asked again over a shorter range. */
const maxLogs = 1_000;
/** Distinct blocks whose time one page reads. */
const maxTimes = 40;

export const transferTopic = '0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef';
const zeroAddress = '0x' + '0'.repeat(40);
const hash = /^0x[0-9a-f]{64}$/;
const isRecord = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value);
const quantity = (value: unknown, code: string) => {
  if (typeof value !== 'string' || !/^0x(?:0|[1-9a-f][0-9a-f]{0,63})$/.test(value)) throw new Error(code);
  return BigInt(value);
};
const hex = (value: bigint) => '0x' + value.toString(16);
const topicOf = (address: string) => '0x' + '0'.repeat(24) + address.slice(2);

/**
 * The read client of this page: walletReadRpc for what the wallet already asks, and eth_getLogs, which the wallet's list
 * does not hold. Same endpoint rule (https only), same response checks. A refusal of eth_getLogs is told apart from
 * other failures because public nodes refuse a range they find too long.
 */
export function historyReadRpc(endpoint: string, exchange: Exchange): ChainRpc {
  const read = walletReadRpc(endpoint, exchange);
  const url = readEndpoint(endpoint);
  return async (method, params) => {
    if (method !== 'eth_getLogs') return read(method, params);
    const raw = await exchange(url, JSON.stringify({jsonrpc: '2.0', method, params, id: 1}));
    if (raw.length > 256000) throw new Error('EVM_LOGS_SIZE');
    const packet = JSON.parse(raw) as unknown;
    if (!isRecord(packet) || packet.id !== 1 || (packet.jsonrpc !== undefined && packet.jsonrpc !== '2.0')) throw new Error('WALLET_READ_RESPONSE');
    if (packet.error !== undefined) throw new Error('EVM_LOGS_REFUSED');
    if (!Object.hasOwn(packet, 'result')) throw new Error('WALLET_READ_RESPONSE');
    return packet.result;
  };
}

type Block = {number: bigint; hash: string; time: number};
function blockOf(value: unknown): Block {
  if (!isRecord(value) || typeof value.hash !== 'string' || !hash.test(value.hash)) throw new Error('EVM_BLOCK');
  const time = quantity(value.timestamp, 'EVM_BLOCK');
  return {number: quantity(value.number, 'EVM_BLOCK'), hash: value.hash, time: Number(time)};
}
const evm = (rpc: ChainRpc) => (method: string, params: readonly unknown[]) => rpc(method, params);

export type BalanceRow = {token: AssetToken; finalized: bigint; latest: bigint};
export type AccountBalances = {rows: BalanceRow[]; finalized: Block; latest: Block};

/**
 * Each token at the finalized block and at the newest one, both named by hash so a node cannot answer from another
 * chain. The coin is the account's balance (eth_getBalance); a token is its balanceOf.
 */
export async function readAccountBalances(rpc: ChainRpc, chain: HistoryChain, account: string, tokens: AssetToken[]): Promise<AccountBalances> {
  await checkEvmNetwork(evm(rpc), chain.chain, chain.genesis);
  const owner = normalizeEvmAddress(account);
  const finalized = blockOf(await rpc('eth_getBlockByNumber', ['finalized', false]));
  const latest = blockOf(await rpc('eth_getBlockByNumber', ['latest', false]));
  if (latest.number < finalized.number) throw new Error('EVM_BLOCK');
  const at = async (block: Block, token: AssetToken) => {
    const scope = {blockHash: block.hash, requireCanonical: true};
    if (!token.contract) return quantity(await rpc('eth_getBalance', [owner, scope]), 'EVM_BALANCE_SCHEMA');
    const word = await rpc('eth_call', [{to: normalizeEvmAddress(token.contract), data: '0x70a08231' + topicOf(owner).slice(2)}, scope]);
    if (typeof word !== 'string' || !hash.test(word)) throw new Error('EVM_BALANCE_SCHEMA');
    return BigInt(word);
  };
  const rows: BalanceRow[] = [];
  for (const token of tokens) rows.push({token, finalized: await at(finalized, token), latest: await at(latest, token)});
  return {rows, finalized, latest};
}

export type Transfer = {
  token: AssetToken; direction: 'in' | 'out' | 'self'; amount: bigint;
  /** The other side; the zero address for coins made or destroyed. */
  counterparty: string;
  block: bigint; blockHash: string; tx: string; logIndex: number;
  /** Seconds, when the page read the block. */
  time?: number;
  /** At or below the finalized block when the page was read. */
  final: boolean;
  /** Blocks from this one to the newest, this one included. */
  confirmations: bigint;
};
export type TransferPage = {
  rows: Transfer[];
  /** The blocks this page covers, both included. The next page starts below `from`. */
  from: bigint; to: bigint;
  head: bigint; finalized: bigint;
  /** Block 0 was reached: there is nothing older. */
  done: boolean;
  /** The range the node accepted last; the next page starts with it. */
  span: number;
};

/** The contract each log address stands for: the coin's log contract, or a token. */
function logContracts(chain: HistoryChain, tokens: AssetToken[]) {
  const byAddress = new Map<string, AssetToken>();
  for (const token of tokens) {
    const address = token.contract ? normalizeEvmAddress(token.contract) : chain.coinLog;
    if (address && !byAddress.has(address)) byAddress.set(address, token);
  }
  if (byAddress.size > maxTokens) throw new Error('EVM_LOGS_TOKENS');
  return byAddress;
}

/** One Transfer log as this account's transfer, or undefined for a log the rule skips (not three topics, not 32 bytes, zero). */
export function transferOf(log: unknown, owner: string, byAddress: Map<string, AssetToken>, from: bigint, to: bigint) {
  if (!isRecord(log) || typeof log.address !== 'string') throw new Error('EVM_LOGS_SCHEMA');
  if (log.removed === true) throw new Error('EVM_LOGS_REORG');
  const token = byAddress.get(log.address.toLowerCase());
  const topics = log.topics;
  if (!token || !Array.isArray(topics) || typeof topics[0] !== 'string' || topics[0].toLowerCase() !== transferTopic) throw new Error('EVM_LOGS_SCOPE');
  if (topics.length !== 3 || typeof log.data !== 'string' || !/^0x[0-9a-fA-F]{64}$/.test(log.data)) return undefined;
  const amount = BigInt(log.data);
  if (amount === 0n) return undefined;
  const [sender, receiver] = topics.slice(1).map(topic => {
    if (typeof topic !== 'string' || !/^0x0{24}[0-9a-f]{40}$/.test(topic.toLowerCase())) throw new Error('EVM_LOGS_SCHEMA');
    return '0x' + topic.toLowerCase().slice(26);
  });
  if (sender !== owner && receiver !== owner) throw new Error('EVM_LOGS_SCOPE');
  const block = quantity(log.blockNumber, 'EVM_LOGS_SCHEMA');
  if (block < from || block > to) throw new Error('EVM_LOGS_SCOPE');
  const blockHash = typeof log.blockHash === 'string' ? log.blockHash.toLowerCase() : '';
  const tx = typeof log.transactionHash === 'string' ? log.transactionHash.toLowerCase() : '';
  if (!hash.test(blockHash) || !hash.test(tx)) throw new Error('EVM_LOGS_SCHEMA');
  const logIndex = Number(quantity(log.logIndex, 'EVM_LOGS_SCHEMA'));
  const direction: Transfer['direction'] = sender === receiver ? 'self' : sender === owner ? 'out' : 'in';
  return {token, direction, amount, counterparty: direction === 'in' ? sender : receiver, block, blockHash, tx, logIndex};
}

/** Block times of finalized blocks, by hash: they never change. Kept while the app runs, never written down. */
const finalTimes = new Map<string, number>();

/**
 * The account's transfers, newest first, from `before - 1` (or the newest block) back until a page is full, the call
 * budget is spent or block 0 is reached. Each range is asked twice, once for logs from the account and once for logs to
 * it. A range the node refuses is asked again over half as many blocks. Transfers above the finalized block are marked as
 * not final; their block is read again and must still have the hash of the log, or the page is refused (EVM_LOGS_REORG).
 */
export async function readTransferPage(rpc: ChainRpc, chain: HistoryChain, account: string, tokens: AssetToken[],
  options: {before?: bigint; span?: number} = {}): Promise<TransferPage> {
  await checkEvmNetwork(evm(rpc), chain.chain, chain.genesis);
  const owner = normalizeEvmAddress(account);
  const byAddress = logContracts(chain, tokens);
  const latest = blockOf(await rpc('eth_getBlockByNumber', ['latest', false]));
  const finalized = blockOf(await rpc('eth_getBlockByNumber', ['finalized', false]));
  if (latest.number < finalized.number) throw new Error('EVM_BLOCK');
  const top = options.before === undefined || options.before > latest.number ? latest.number : options.before - 1n;
  let span = Math.max(chain.minSpan, Math.min(options.span ?? chain.span, chain.span));
  const found = new Map<string, Omit<Transfer, 'final' | 'confirmations' | 'time'>>();
  let to = top, calls = 0, lastError: unknown;
  if (byAddress.size === 0 || top < 0n) {
    return {rows: [], from: top + 1n, to: top, head: latest.number, finalized: finalized.number, done: top < 0n, span};
  }
  const addresses = [...byAddress.keys()];
  const ask = async (from: bigint, end: bigint, topics: (string | null)[]) => {
    calls++;
    const logs = await rpc('eth_getLogs', [{fromBlock: hex(from), toBlock: hex(end), address: addresses, topics}]);
    if (!Array.isArray(logs)) throw new Error('EVM_LOGS_SCHEMA');
    if (logs.length > maxLogs && end > from) throw new Error('EVM_LOGS_SIZE');
    return logs;
  };
  while (to >= 0n && calls < chain.calls && found.size < pageRows) {
    const from = to - BigInt(span) + 1n < 0n ? 0n : to - BigInt(span) + 1n;
    let logs: unknown[];
    try {
      logs = [...await ask(from, to, [transferTopic, topicOf(owner)]), ...await ask(from, to, [transferTopic, null, topicOf(owner)])];
    } catch (error) {
      lastError = error;
      // A reply that broke the rules is not a range problem.
      if (error instanceof Error && /^EVM_LOGS_(SCHEMA|SCOPE|REORG)$/.test(error.message)) throw error;
      if (span <= chain.minSpan) throw error;
      span = Math.max(chain.minSpan, Math.floor(span / 2));
      continue;
    }
    for (const log of logs) {
      const transfer = transferOf(log, owner, byAddress, from, to);
      if (transfer) found.set(transfer.tx + '/' + transfer.logIndex, transfer);
    }
    to = from - 1n;
  }
  if (to === top) throw lastError instanceof Error ? lastError : new Error('EVM_LOGS_REFUSED');
  const rows = [...found.values()].sort((a, b) => a.block === b.block ? b.logIndex - a.logIndex : a.block > b.block ? -1 : 1);
  const times = new Map<string, number>();
  for (const row of rows) {
    if (times.has(row.blockHash)) continue;
    const kept = finalTimes.get(row.blockHash);
    if (kept !== undefined && row.block <= finalized.number) { times.set(row.blockHash, kept); continue; }
    if (times.size >= maxTimes && row.block <= finalized.number) continue;
    const block = blockOf(await rpc('eth_getBlockByNumber', [hex(row.block), false]));
    if (block.hash !== row.blockHash) throw new Error('EVM_LOGS_REORG');
    times.set(row.blockHash, block.time);
    if (row.block <= finalized.number) {
      if (finalTimes.size >= 512) finalTimes.delete(finalTimes.keys().next().value!);
      finalTimes.set(row.blockHash, block.time);
    }
  }
  return {
    rows: rows.map(row => ({...row, final: row.block <= finalized.number, confirmations: latest.number - row.block + 1n,
      ...(times.has(row.blockHash) ? {time: times.get(row.blockHash)} : {})})),
    from: to + 1n, to: top, head: latest.number, finalized: finalized.number, done: to < 0n, span,
  };
}

/**
 * A Bitcoin seed account's balance through the public Signet indexer, with the checks readPublicSignet makes (Merkle
 * proof of every output, five blocks deep). Its transfer history is not read in plan A.
 */
export async function readSignetAccount(exchange: Exchange, account: {address: string; publicKey: string}) {
  const program = '0014' + bytesToHex(hash160(hexToBytes(account.publicKey)), false);
  return readPublicSignet(signetIndexer(exchange), readProfiles.btc.anchor, account.address, program);
}

/** A block time as the phone shows it, in the phone's own time zone. */
export function transferTime(seconds: number) {
  const date = new Date(seconds * 1000);
  const two = (value: number) => String(value).padStart(2, '0');
  return `${date.getFullYear()}-${two(date.getMonth() + 1)}-${two(date.getDate())} ${two(date.getHours())}:${two(date.getMinutes())}`;
}

export const shortAddress = (address: string) => address === zeroAddress ? address : address.slice(0, 6) + '…' + address.slice(-4);
export const isZeroAddress = (address: string) => address === zeroAddress;
