import {spawn, type ChildProcess} from 'node:child_process';
import {request} from 'node:http';
import {keccak_256} from '@noble/hashes/sha3';
import {bytesToHex, utf8Encode} from '@nu54/protocol';

// An Anvil chain that stands in for the StableNet test network in the account asset checks (assets.anvil.ts), and the two
// contracts that make it look like one:
//
// - KRWC at 0x…1000. On StableNet the node itself writes every native value move as a Transfer log of the
//   NativeCoinAdapter at that address. Anvil does not, so the stand-in is a contract there: `send(address)` passes the
//   value it was sent on to the address and logs Transfer(caller, to, value); `balanceOf(address)` is the account's
//   native balance, as the app reads the coin through the token too (tokens.ts). A plain value transaction on Anvil
//   leaves no log, unlike StableNet; the check says so.
// - an ERC-20 with two decimals (the shape of tKRW, DeployTestTokens.s.sol): balanceOf, decimals, transfer.
//
// Both are written in EVM assembly below, so the check needs no compiler and no download.

const opcodes: Record<string, number> = {STOP: 0x00, ADD: 0x01, SUB: 0x03, LT: 0x10, EQ: 0x14, ISZERO: 0x15, SHR: 0x1c, BALANCE: 0x31,
  CALLER: 0x33, CALLVALUE: 0x34, CALLDATALOAD: 0x35, MSTORE: 0x52, SLOAD: 0x54, SSTORE: 0x55, JUMPI: 0x57, GAS: 0x5a, JUMPDEST: 0x5b,
  DUP1: 0x80, DUP2: 0x81, DUP3: 0x82, LOG3: 0xa3, CALL: 0xf1, RETURN: 0xf3, REVERT: 0xfd};
type Item = string | {push: string} | {label: string} | {to: string};

/** Two passes: labels become JUMPDEST, `{to}` a PUSH2 of the label's offset, `{push}` the smallest PUSH of the hex value. */
function assemble(items: Item[]): string {
  const size = (item: Item) => typeof item === 'string' || 'label' in item ? 1 : 'to' in item ? 3 : 1 + item.push.length / 2;
  const labels = new Map<string, number>();
  let offset = 0;
  for (const item of items) {
    if (typeof item !== 'string' && 'label' in item) labels.set(item.label, offset);
    offset += size(item);
  }
  return '0x' + items.map(item => {
    if (typeof item === 'string') {
      if (!(item in opcodes)) throw new Error('opcode ' + item);
      return opcodes[item].toString(16).padStart(2, '0');
    }
    if ('label' in item) return '5b';
    if ('to' in item) return '61' + labels.get(item.to)!.toString(16).padStart(4, '0');
    return (0x5f + item.push.length / 2).toString(16) + item.push;
  }).join('');
}

export const selector = (signature: string) => bytesToHex(keccak_256(utf8Encode(signature)).subarray(0, 4), false);
const transferTopic = bytesToHex(keccak_256(utf8Encode('Transfer(address,address,uint256)')), false);
const byte = (value: number) => ({push: value.toString(16).padStart(2, '0')});
const word = (at: number): Item[] => [byte(at), 'CALLDATALOAD'];
const answer = (value: Item[]): Item[] => [...value, byte(0), 'MSTORE', byte(32), byte(0), 'RETURN'];
const dispatch = (routes: Record<string, string>): Item[] => [byte(0), 'CALLDATALOAD', byte(0xe0), 'SHR',
  ...Object.entries(routes).flatMap(([signature, label]) => ['DUP1', {push: selector(signature)}, 'EQ', {to: label}, 'JUMPI'] as Item[]),
  byte(0), 'DUP1', 'REVERT'];
const logTransfer: Item[] = [...word(4), 'CALLER', {push: transferTopic}, byte(32), byte(0), 'LOG3'];
const fail: Item[] = [{label: 'fail'}, byte(0), 'DUP1', 'REVERT'];

export const krwcStandIn = assemble([
  ...dispatch({'balanceOf(address)': 'balance', 'decimals()': 'decimals', 'send(address)': 'send'}),
  {label: 'balance'}, ...answer([...word(4), 'BALANCE']),
  {label: 'decimals'}, ...answer([byte(18)]),
  // call(gas, to, value, 0, 0, 0, 0), then Transfer(caller, to, value) with the value in memory word 0.
  {label: 'send'}, byte(0), byte(0), byte(0), byte(0), 'CALLVALUE', ...word(4), 'GAS', 'CALL', 'ISZERO', {to: 'fail'}, 'JUMPI',
  'CALLVALUE', byte(0), 'MSTORE', ...logTransfer, 'STOP',
  ...fail,
]);

export const tokenStandIn = assemble([
  ...dispatch({'balanceOf(address)': 'balance', 'decimals()': 'decimals', 'transfer(address,uint256)': 'transfer'}),
  {label: 'balance'}, ...answer([...word(4), 'SLOAD']),
  {label: 'decimals'}, ...answer([byte(2)]),
  // Balances live in the slot named by the address. [balance, amount] on the stack; refuse more than the balance.
  {label: 'transfer'}, 'CALLER', 'SLOAD', ...word(0x24), 'DUP1', 'DUP3', 'LT', {to: 'fail'}, 'JUMPI',
  'DUP1', 'DUP3', 'SUB', 'CALLER', 'SSTORE',
  ...word(4), 'SLOAD', 'DUP2', 'ADD', ...word(4), 'SSTORE',
  byte(0), 'MSTORE', ...logTransfer,
  ...answer([byte(1)]),
  ...fail,
]);

export type Anvil = {url: string; call: (method: string, params?: unknown[]) => Promise<any>; stop: () => void};

/** Starts Anvil on a free local port with the StableNet chain id. Nothing leaves the machine. */
export async function startAnvil(chainId = 8283): Promise<Anvil> {
  const child: ChildProcess = spawn(process.env.ANVIL ?? 'anvil', ['--port', '0', '--chain-id', String(chainId), '--host', '127.0.0.1'],
    {stdio: ['ignore', 'pipe', 'pipe']});
  const url = await new Promise<string>((resolve, reject) => {
    let seen = '';
    const timer = setTimeout(() => reject(new Error('anvil did not start: ' + seen)), 20_000);
    child.once('error', error => { clearTimeout(timer); reject(new Error('anvil could not run (install Foundry): ' + error.message)); });
    child.stdout!.on('data', chunk => {
      seen += String(chunk);
      const found = /Listening on (127\.0\.0\.1:\d+)/.exec(seen);
      if (found) { clearTimeout(timer); resolve('http://' + found[1]); }
    });
  });
  child.stdout!.resume();
  let id = 1;
  const post = (body: string) => new Promise<string>((resolve, reject) => {
    const sent = request(url, {method: 'POST', headers: {'content-type': 'application/json'}}, reply => {
      let text = '';
      reply.on('data', chunk => { text += chunk; });
      reply.on('end', () => resolve(text));
    });
    sent.on('error', reject);
    sent.end(body);
  });
  const call = async (method: string, params: unknown[] = []) => {
    const reply = JSON.parse(await post(JSON.stringify({jsonrpc: '2.0', id: id++, method, params})));
    if (reply.error) throw new Error(`${method}: ${reply.error.message}`);
    return reply.result;
  };
  return {url, call, stop: () => { child.kill('SIGTERM'); }};
}

/** The raw POST of a JSON-RPC packet, as the phone's exchange sends it. */
export function forward(anvil: Anvil) {
  return (packet: string) => new Promise<string>((resolve, reject) => {
    const sent = request(anvil.url, {method: 'POST', headers: {'content-type': 'application/json'}}, reply => {
      let text = '';
      reply.on('data', chunk => { text += chunk; });
      reply.on('end', () => resolve(text));
    });
    sent.on('error', reject);
    sent.end(packet);
  });
}
