import {p256} from '@noble/curves/p256';
import {secp256k1} from '@noble/curves/secp256k1';
import {keccak_256} from '@noble/hashes/sha3';
import {sha256} from '@noble/hashes/sha256';
import {accountProofDigestOn, bigToBytes, bytesToHex, concat, equalBytes, hexToBytes, recoverSigner, utf8Encode} from '@nu54/protocol';
import {doubleSha256, hash160, segwitAddress} from './chainAccounts.ts';
import {SPEND_CAPS} from './hwV2Wire.ts';
import type {SeedChainCode, SeedChainInfo, SeedEntry} from './ownerWire.ts';

// The app's own table of the board's seed chains (firmware core/src/nu54_spend_accounts.c). What the board reports
// must match it: the chainId in every EVM proof and the path in every statement come from here, not from the board.
// Bitcoin: the firmware's "testnet" path m/84'/1'/0'/0/i gives `tb1…` addresses, which are the same on every Bitcoin
// test network. The app reads Bitcoin on Signet only (readProfiles.ts, the network list's `bitcoin-signet`), so it
// names that network.
export type SeedChain = {
  code: SeedChainCode; kind: 'evm' | 'bitcoin'; chainId: bigint; purpose: number; coin: number; label: string; coinName: string;
};
export const seedChains: Record<SeedChainCode, SeedChain> = {
  1: {code: 1, kind: 'evm', chainId: 8283n, purpose: 44, coin: 60, label: 'StableNet 테스트넷', coinName: 'StableNet 시험 토큰'},
  2: {code: 2, kind: 'evm', chainId: 11155111n, purpose: 44, coin: 60, label: 'Ethereum Sepolia', coinName: 'Sepolia ETH'},
  3: {code: 3, kind: 'bitcoin', chainId: 0n, purpose: 84, coin: 1, label: 'Bitcoin Signet', coinName: 'Signet BTC'},
};
export const seedAccountsPerChain = 8;

/**
 * The accounts the board signs from, by chain: the number of indices from 0. Only these are offered for deposits
 * (owner decision 2026-12-01). Legacy boards (capabilities undefined) sign orders and returns with StableNet account 0
 * alone; V2 boards advertise multi-account / multi-chain return capabilities via 0x7f byte[71].
 */
const signedFrom: Record<SeedChainCode, number> = {1: 1, 2: 0, 3: 0};
export function boardSignsFrom(code: SeedChainCode, index: number, capabilities?: number): boolean {
  if (!Number.isInteger(index) || index < 0 || index >= seedAccountsPerChain) return false;
  if (capabilities === undefined) return index < signedFrom[code];
  if (code === 1) return (capabilities & SPEND_CAPS.RETURN_V2) !== 0 ? true : index < 1;
  if (code === 2) return (capabilities & (SPEND_CAPS.RETURN_V2 | SPEND_CAPS.RETURN_EVM)) !== 0;
  if (code === 3) return (capabilities & SPEND_CAPS.RETURN_BTC) !== 0;
  return false;
}
export function boardReturnCapabilities(capabilities = 0) {
  return {
    send: (capabilities & SPEND_CAPS.SEND) !== 0,
    returnV2: (capabilities & SPEND_CAPS.RETURN_V2) !== 0,
    returnEvm: (capabilities & SPEND_CAPS.RETURN_EVM) !== 0,
    returnBtc: (capabilities & SPEND_CAPS.RETURN_BTC) !== 0,
    hwTelemetry: (capabilities & SPEND_CAPS.HW_TELEMETRY) !== 0,
    modeLifecycle: (capabilities & SPEND_CAPS.MODE_LIFECYCLE) !== 0,
    btcReturnSet: (capabilities & SPEND_CAPS.BTC_RETURN_SET) !== 0,
    extendedV2: (capabilities & SPEND_CAPS.EXTENDED_75) !== 0,
  };
}
export const isSeedChain = (code: number): code is SeedChainCode => code === 1 || code === 2 || code === 3;
const hardened = 0x80000000;

/** The BIP-32 path of an account, as the firmware writes it in the statement (nu54_spend_path). */
export function seedPath(code: SeedChainCode, index: number): number[] {
  const chain = seedChains[code];
  if (!Number.isInteger(index) || index < 0 || index >= seedAccountsPerChain) throw new Error('SEED_INDEX');
  return [hardened + chain.purpose, hardened + chain.coin, hardened, 0, index];
}

export const seedPathText = (code: SeedChainCode, index: number) =>
  `m/${seedChains[code].purpose}'/${seedChains[code].coin}'/0'/0/${index}`;

/** One chain the app knows, with what the board says is active on it. Chains the app does not know are left out. */
export type SeedChainState = SeedChain & {active: number};

export function checkSeedChains(reported: SeedChainInfo[]): SeedChainState[] {
  const known: SeedChainState[] = [];
  for (const info of reported) {
    if (!isSeedChain(info.code)) continue;
    const chain = seedChains[info.code];
    if (info.kind !== (chain.kind === 'evm' ? 1 : 2) || info.chainId !== chain.chainId || info.purpose !== chain.purpose ||
        info.coin !== chain.coin || info.account !== 0 || info.most !== seedAccountsPerChain) throw new Error('SEED_CHAIN_TABLE');
    known.push({...chain, active: info.active});
  }
  // A wallet always has StableNet index 0, made with the seed.
  if (!known.some(chain => chain.code === 1 && chain.active >= 1)) throw new Error('SEED_CHAIN_TABLE');
  return known;
}

/**
 * The address of an entry, computed here from its public key, never taken from the board: EVM keccak of the
 * uncompressed key, Bitcoin HASH160 of the compressed key as a P2WPKH program written with `tb`. Throws SEED_ADDRESS
 * when the 20 bytes the board sent differ.
 */
export function seedAddress(entry: SeedEntry): string {
  if (!isSeedChain(entry.code) || entry.publicKey.length !== 33 || (entry.publicKey[0] !== 2 && entry.publicKey[0] !== 3))
    throw new Error('SEED_ADDRESS');
  let point;
  try {
    point = secp256k1.ProjectivePoint.fromHex(entry.publicKey);
    point.assertValidity();
  } catch {
    throw new Error('SEED_ADDRESS');
  }
  if (seedChains[entry.code].kind === 'evm') {
    const hash = keccak_256(point.toRawBytes(false).subarray(1)).subarray(12);
    if (!equalBytes(hash, entry.hash)) throw new Error('SEED_ADDRESS');
    return bytesToHex(hash, true);
  }
  if (!equalBytes(hash160(entry.publicKey), entry.hash)) throw new Error('SEED_ADDRESS');
  return segwitAddress('tb', concat(Uint8Array.of(0, 20), entry.hash));
}

/** What a Bitcoin account key signs: "Bitcoin Signed Message" of the proof text and the challenge in lower-case hex. */
export function bitcoinProofDigest(challenge: Uint8Array): Uint8Array {
  const text = utf8Encode('NU54 account proof v1\n' + bytesToHex(challenge, false));
  return doubleSha256(concat(utf8Encode('\x18Bitcoin Signed Message:\n'), Uint8Array.of(text.length), text));
}

/** The 203 bytes the board identity key signs for 0x85 (nu54_spend_proof_statement). */
export function seedStatement(entry: SeedEntry, challenge: Uint8Array, signature: Uint8Array): Uint8Array {
  if (!isSeedChain(entry.code) || challenge.length !== 32 || signature.length !== 65) throw new Error('SEED_STATEMENT');
  const domain = new Uint8Array(24);
  domain.set(utf8Encode('NU54 account address v2'));
  return concat(domain, challenge, Uint8Array.of(entry.code), bigToBytes(seedChains[entry.code].chainId, 8),
    ...seedPath(entry.code, entry.index).map(level => bigToBytes(BigInt(level), 4)), entry.publicKey, entry.hash, signature);
}

const p256Spki = hexToBytes('3059301306072a8648ce3d020106082a8648ce3d030107034200');

/**
 * Whether the board identity key signed `digest`: the key is recovered from the signature and must be the one whose
 * SPKI fingerprint the phone pinned at registration (the TLS peer, Enrollment.boardSPKI).
 */
export function signedByBoard(digest: Uint8Array, signature: Uint8Array, boardSPKI: string): boolean {
  if (signature.length !== 64 || !/^[a-f0-9]{64}$/.test(boardSPKI)) return false;
  let parsed;
  try {
    parsed = p256.Signature.fromCompact(signature);
  } catch {
    return false;
  }
  for (const bit of [0, 1, 2, 3]) {
    try {
      const key = parsed.addRecoveryBit(bit).recoverPublicKey(digest).toRawBytes(false);
      if (bytesToHex(sha256(concat(p256Spki, key)), false) === boardSPKI && p256.verify(signature, digest, key, {lowS: false})) return true;
    } catch { /* no key for this bit */ }
  }
  return false;
}

export type VerifiedSeedAccount = {code: SeedChainCode; index: number; address: string; publicKey: string; path: string};

/**
 * Checks a 0x85 answer before any address is shown: the address from the key, the account key's signature over this
 * challenge (EVM: EIP-712 AccountProof with the chain's own chainId; Bitcoin: BIP-137 with header 39 + v - 27), and
 * the board identity's signature over the statement. Throws SEED_ADDRESS, SEED_ACCOUNT_SIGNATURE or SEED_BOARD_SIGNATURE.
 */
export function verifySeedProof(proof: {entry: SeedEntry; signature: Uint8Array; identity: Uint8Array},
  challenge: Uint8Array, boardSPKI: string): VerifiedSeedAccount {
  const {entry, signature, identity} = proof;
  const address = seedAddress(entry);
  const code = entry.code as SeedChainCode;
  const chain = seedChains[code];
  if (chain.kind === 'evm') {
    let signer = '';
    try { signer = recoverSigner(accountProofDigestOn(chain.chainId, address, challenge), signature); } catch { /* below */ }
    if (signer !== address) throw new Error('SEED_ACCOUNT_SIGNATURE');
  } else if (!bitcoinSignedBy(bitcoinProofDigest(challenge), signature, entry.publicKey)) {
    throw new Error('SEED_ACCOUNT_SIGNATURE');
  }
  if (!signedByBoard(sha256(seedStatement(entry, challenge, signature)), identity, boardSPKI)) throw new Error('SEED_BOARD_SIGNATURE');
  return {code, index: entry.index, address, publicKey: bytesToHex(entry.publicKey, false), path: seedPathText(code, entry.index)};
}

/** The account signature as a BIP-137 verifier reads it: header 39 + recovery id (P2WPKH), then r and s. */
export function bip137Signature(signature: Uint8Array): Uint8Array {
  if (signature.length !== 65 || (signature[64] !== 27 && signature[64] !== 28)) throw new Error('SEED_ACCOUNT_SIGNATURE');
  return concat(Uint8Array.of(39 + signature[64] - 27), signature.subarray(0, 64));
}

/** BIP-137 check of a P2WPKH signature: low-s, header 39 or 40, and the recovered compressed key is the account's. */
export function bitcoinSignedBy(digest: Uint8Array, signature: Uint8Array, publicKey: Uint8Array): boolean {
  try {
    const bip137 = bip137Signature(signature);
    const recovery = bip137[0] - 39;
    const parsed = secp256k1.Signature.fromCompact(bip137.subarray(1));
    if (parsed.hasHighS()) return false;
    const key = parsed.addRecoveryBit(recovery).recoverPublicKey(digest).toRawBytes(true);
    return equalBytes(key, publicKey) && secp256k1.verify(bip137.subarray(1), digest, publicKey, {lowS: true});
  } catch {
    return false;
  }
}
