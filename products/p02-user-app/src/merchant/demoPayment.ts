import {secp256k1} from '@noble/curves/secp256k1';
import {keccak_256} from '@noble/hashes/sha3';
import {bytesToHex, fromBase64, hexToBytes, utf8Encode} from '@nu54/protocol';
import {bigintBytes, rlpBytes, rlpList} from '../wallet/cloud/client.ts';
import type {EvmRpc} from '../wallet/evmTransfer.ts';
import {customerDigest} from './customerJournal.ts';

// DEMO ONLY (opsd --dev builds, StoreAccess.devMode). An order of a store page is paid on the chain with no server in
// between: the board signs an EIP-3009 transfer of the order total from the board account to the store, and the phone
// sends tKRW.transferWithAuthorization itself from a gas account it made, which its owner funds with KRWC.

/** Where the demo store is paid (chosen by the owner for the demo). */
export const demoStorePayee = '0xf92a32ceb9d940057be7b76bf4e2eb76409f61a4';
const chainId = 8283n;
const selector = bytesToHex(keccak_256(utf8Encode(
  'transferWithAuthorization(address,address,uint256,uint256,uint256,bytes32,uint8,bytes32,bytes32)')).subarray(0, 4), false);
const word = (value: bigint) => value.toString(16).padStart(64, '0');
const addressWord = (address: string) => address.slice(2).padStart(64, '0');

type Transfer = {token: string; payer: string; to: string; amount: bigint; validBefore: number; nonce: string};

/** The call data of tKRW.transferWithAuthorization with the board's 65-byte signature (r, s, v). */
export function transferWithAuthorizationData(t: {from: string; to: string; value: bigint; validBefore: number; nonce: string; signature: string}) {
  const r = t.signature.slice(0, 64), s = t.signature.slice(64, 128), v = BigInt(parseInt(t.signature.slice(128, 130), 16));
  return '0x' + selector + addressWord(t.from) + addressWord(t.to) + word(t.value) + word(0n) + word(BigInt(t.validBefore)) + t.nonce + word(v) + r + s;
}

/** A legacy EIP-155 transaction of chain 8283 that sends nothing but the call. */
export function signLegacyTransaction(tx: {nonce: bigint; gasPrice: bigint; gas: bigint; to: string; data: string}, key: Uint8Array) {
  const fields = [...[tx.nonce, tx.gasPrice, tx.gas].map(value => rlpBytes(bigintBytes(value))), rlpBytes(hexToBytes(tx.to.slice(2))),
    rlpBytes(new Uint8Array()), rlpBytes(hexToBytes(tx.data.slice(2)))];
  const signature = secp256k1.sign(keccak_256(rlpList([...fields, rlpBytes(bigintBytes(chainId)), rlpBytes(new Uint8Array()), rlpBytes(new Uint8Array())])), key);
  const raw = rlpList([...fields, rlpBytes(bigintBytes(BigInt(signature.recovery) + chainId * 2n + 35n)), rlpBytes(bigintBytes(signature.r)), rlpBytes(bigintBytes(signature.s))]);
  return {raw: bytesToHex(raw, true), hash: bytesToHex(keccak_256(raw), true)};
}

export const gasAccount = (key: Uint8Array) => bytesToHex(keccak_256(secp256k1.getPublicKey(key, false).subarray(1)).subarray(12), true);

type Storage = {loadJournal(name: string): Promise<string>; saveJournal(name: string, value: string): Promise<void>; randomBytes(size: number): Promise<string>};
const keyName = `customer-order-${customerDigest('order-gas-key-v1')}`;

/** The gas account's key: made once from the phone's random source and kept in the sealed journal. */
export async function demoGasKey(storage: Storage): Promise<Uint8Array> {
  const kept = await storage.loadJournal(keyName);
  if (kept) return hexToBytes((JSON.parse(kept) as {key: string}).key);
  const key = fromBase64(await storage.randomBytes(32));
  await storage.saveJournal(keyName, JSON.stringify({key: bytesToHex(key, false)}));
  return key;
}

const failed = (code: string, hash?: string) => Object.assign(new Error(code), hash ? {hash} : {});

/**
 * Pays `amount` (tKRW units, as the order holds it) from the board account `payer` to the demo store and waits for the
 * receipt. `sign` is the board. Returns the transaction hash. GAS_SHORT: the gas account cannot pay the gas.
 * TX_REVERTED: the chain ran it and it failed. TX_PENDING: no receipt yet.
 */
export async function payDemoOrder(p: {
  rpc: EvmRpc; key: Uint8Array; token: string; payer: string; amount: bigint; nonce: string; now: number;
  sign: (transfer: Transfer) => Promise<string>; pause?: (ms: number) => Promise<void>;
}): Promise<string> {
  const from = gasAccount(p.key);
  const balance = BigInt(await p.rpc('eth_getBalance', [from, 'latest']) as string);
  if (!balance) throw failed('GAS_SHORT');
  const transfer: Transfer = {token: p.token, payer: p.payer, to: demoStorePayee, amount: p.amount, validBefore: p.now + 170, nonce: p.nonce};
  const signature = await p.sign(transfer);
  const data = transferWithAuthorizationData({from: p.payer, to: demoStorePayee, value: p.amount, validBefore: transfer.validBefore, nonce: p.nonce, signature});
  const gas = BigInt(await p.rpc('eth_estimateGas', [{from, to: p.token, data}]) as string) * 12n / 10n;
  const gasPrice = BigInt(await p.rpc('eth_gasPrice', []) as string);
  if (balance < gas * gasPrice) throw failed('GAS_SHORT');
  const nonce = BigInt(await p.rpc('eth_getTransactionCount', [from, 'pending']) as string);
  const {raw, hash} = signLegacyTransaction({nonce, gasPrice, gas, to: p.token, data}, p.key);
  await p.rpc('eth_sendRawTransaction', [raw]);
  const pause = p.pause ?? (ms => new Promise<void>(done => setTimeout(done, ms)));
  for (let round = 0; round < 60; round++) {
    const receipt = await p.rpc('eth_getTransactionReceipt', [hash]) as {status?: string} | null;
    if (receipt) {
      if (BigInt(receipt.status ?? '0x0') !== 1n) throw failed('TX_REVERTED', hash);
      return hash;
    }
    await pause(2000);
  }
  throw failed('TX_PENDING', hash);
}
