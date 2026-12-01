// A JSON-RPC node in memory for the account asset tests: the methods accountAssets.ts asks, answered from recorded blocks
// and logs. eth_getLogs filters as a node does (block range, address list, topic positions with null as any), and can be
// told to refuse ranges longer than a public node allows. Blocks that were not recorded get a made-up hash and time.

export type NodeLog = {address: string; topics: string[]; data: string; blockNumber: string; blockHash: string;
  transactionHash: string; transactionIndex: string; logIndex: string; removed: boolean};
export type NodeBlock = {number: string; hash: string; timestamp: string};

export type FakeNodeOptions = {
  chainId: number;
  /** Recorded blocks by height; block 0 is how the network is recognized. */
  blocks: Record<number, Partial<NodeBlock> & {hash: string}>;
  latest: number; finalized: number;
  logs: NodeLog[];
  /** The longest eth_getLogs range answered; longer ones get the error public nodes send. */
  maxRange?: number;
  /** Balances by address (lower case) and block hash; tokens by `${token}/${address}`. */
  balance?: (key: string, blockHash: string) => bigint;
};

const hex = (value: number | bigint) => '0x' + value.toString(16);
export const madeUpHash = (height: number) => '0x' + 'f'.repeat(8) + height.toString(16).padStart(56, '0');

export function fakeNode(options: FakeNodeOptions) {
  const calls: {method: string; params: unknown[]}[] = [];
  const block = (height: number): NodeBlock => {
    const recorded = options.blocks[height];
    return {number: hex(height), hash: recorded?.hash ?? madeUpHash(height), timestamp: recorded?.timestamp ?? hex(1_800_000_000 + height)};
  };
  const heightOf = (tag: unknown) => tag === 'latest' ? options.latest : tag === 'finalized' ? options.finalized : Number(BigInt(tag as string));
  const byHash = (hash: string) => {
    const recorded = Object.entries(options.blocks).find(([, value]) => value.hash === hash);
    const height = recorded ? Number(recorded[0]) : hash.startsWith('0x' + 'f'.repeat(8)) ? parseInt(hash.slice(10), 16) : -1;
    if (height < 0 || height > options.latest || block(height).hash !== hash) throw new Error('unknown block');
    return height;
  };
  const answer = (method: string, params: unknown[]): unknown => {
    switch (method) {
      case 'eth_chainId': return hex(options.chainId);
      case 'eth_getBlockByNumber': {
        const height = heightOf(params[0]);
        return height > options.latest ? null : block(height);
      }
      case 'eth_getBalance': {
        const scope = params[1] as {blockHash: string};
        byHash(scope.blockHash);
        return hex(options.balance?.((params[0] as string).toLowerCase(), scope.blockHash) ?? 0n);
      }
      case 'eth_call': {
        const [call, scope] = params as [{to: string; data: string}, {blockHash: string}];
        byHash(scope.blockHash);
        if (!call.data.startsWith('0x70a08231')) throw new Error('unknown call');
        const owner = '0x' + call.data.slice(-40);
        return '0x' + (options.balance?.(`${call.to.toLowerCase()}/${owner}`, scope.blockHash) ?? 0n).toString(16).padStart(64, '0');
      }
      case 'eth_getLogs': {
        const filter = params[0] as {fromBlock: string; toBlock: string; address: string | string[]; topics: (string | null)[]};
        const from = heightOf(filter.fromBlock), to = heightOf(filter.toBlock);
        if (options.maxRange !== undefined && to - from + 1 > options.maxRange) throw Object.assign(new Error('range'), {rpc: {code: -32005, message: `block range is too large, max ${options.maxRange}`}});
        const addresses = (Array.isArray(filter.address) ? filter.address : [filter.address]).map(item => item.toLowerCase());
        return options.logs.filter(log => {
          const height = Number(BigInt(log.blockNumber));
          return height >= from && height <= to && addresses.includes(log.address.toLowerCase()) &&
            filter.topics.every((topic, index) => topic === null || log.topics[index]?.toLowerCase() === topic.toLowerCase());
        });
      }
      default: throw Object.assign(new Error('method'), {rpc: {code: -32601, message: 'method not found'}});
    }
  };
  /** The node as the phone's exchange sees it: a JSON-RPC packet in, a JSON reply out. */
  const serve = async (_url: string, packet: string) => {
    const request = JSON.parse(packet) as {id: number; method: string; params: unknown[]};
    calls.push({method: request.method, params: request.params});
    try {
      return JSON.stringify({jsonrpc: '2.0', id: request.id, result: answer(request.method, request.params)});
    } catch (error) {
      const rpc = (error as {rpc?: unknown}).rpc ?? {code: -32000, message: (error as Error).message};
      return JSON.stringify({jsonrpc: '2.0', id: request.id, error: rpc});
    }
  };
  return {serve, calls, block};
}

export const transferTopic = '0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef';
export const addressTopic = (address: string) => '0x' + '0'.repeat(24) + address.toLowerCase().slice(2);

/** A Transfer log as a node returns it. */
export function transferLog(token: string, from: string, to: string, amount: bigint, height: number, index: number, blockHash = madeUpHash(height)): NodeLog {
  return {address: token, topics: [transferTopic, addressTopic(from), addressTopic(to)], data: '0x' + amount.toString(16).padStart(64, '0'),
    blockNumber: hex(height), blockHash, transactionHash: '0x' + 'a'.repeat(8) + (height * 100 + index).toString(16).padStart(56, '0'),
    transactionIndex: hex(index), logIndex: hex(index), removed: false};
}
