// In-memory secure enclave HD seed engine for the NU-54V-DK V2 Spending Hardware Wallet Simulator.
//
// Security invariant:
// - The 256-bit TRNG entropy, 24-word BIP-39 mnemonic, 64-byte seed, and derived private keys are
//   strictly confined inside JavaScript hard-private fields (#seed) and zeroed after every use.
// - ZERO export API exists for entropy, mnemonic, seed, or private keys.
//
// Exact derivation paths (matching firmware core/src/nu54_spend_accounts.c):
// - Chain 1 (StableNet 8283):        m/44'/60'/0'/0/i  (i = 0..7)
// - Chain 2 (Ethereum Sepolia):      m/44'/60'/0'/0/i  (i = 0..7)
// - Chain 3 (Bitcoin Testnet/Signet):m/84'/1'/0'/0/i   (receiving) and m/84'/1'/0'/1/k (change)

import { createECDH, randomBytes, verify as cryptoVerify, type KeyObject } from "node:crypto";
import { hmac } from "@noble/hashes/hmac";
import { pbkdf2 } from "@noble/hashes/pbkdf2";
import { ripemd160 } from "@noble/hashes/ripemd160";
import { sha256 } from "@noble/hashes/sha256";
import { sha512 } from "@noble/hashes/sha512";
import { keccak_256 } from "@noble/hashes/sha3";
import {
  accountProofDigestOn,
  addressOfPublicKey,
  bigToBytes,
  bytesToBig,
  bytesToHex,
  concat,
  equalBytes,
  hexToBytes,
  recoverSigner,
  signDigest,
  utf8Encode,
} from "@nu54/protocol";
import { BIP39_ENGLISH_WORDLIST } from "./bip39Wordlist.ts";
import {
  CHAIN_CODE,
  CHAIN_SPECS,
  HW_V2_OPCODES,
  isValidBtcReturnScript,
  MAX_ACCOUNTS_PER_CHAIN,
  RETURN_BTC_PSBT_MAX,
  type ChainCode,
  type ReturnV2Request,
} from "./wireCodec.ts";

const SECP256K1_N = 0xfffffffffffffffffffffffffffffffebaaedce6af48a03bbfd25e8cd0364141n;
const SECP256K1_HALF_N = SECP256K1_N >> 1n;
const HARDENED = 0x80000000;
const BTC_MAX_MONEY = 21_000_000n * 100_000_000n;
const BTC_PROOF_TEXT = "NU54 account proof v1\n";

const EIP712_DOMAIN_TYPEHASH = keccak_256(
  utf8Encode("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"),
);
export const TRANSFER_WITH_AUTH_TYPEHASH = keccak_256(
  utf8Encode("TransferWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"),
);
export const RECEIVE_WITH_AUTH_TYPEHASH = keccak_256(
  utf8Encode("ReceiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"),
);

function secp256k1PublicKey(privKey32: Uint8Array, compressed: boolean): Uint8Array {
  const ecdh = createECDH("secp256k1");
  ecdh.setPrivateKey(privKey32);
  const buf = ecdh.getPublicKey(undefined, compressed ? "compressed" : "uncompressed");
  return new Uint8Array(buf.buffer, buf.byteOffset, buf.byteLength);
}

function hash160(data: Uint8Array): Uint8Array {
  return ripemd160(sha256(data));
}

function doubleSha256(data: Uint8Array): Uint8Array {
  return sha256(sha256(data));
}

function u32be(v: number): Uint8Array {
  const b = new Uint8Array(4);
  new DataView(b.buffer).setUint32(0, v >>> 0);
  return b;
}

function u64be(v: bigint): Uint8Array {
  const b = new Uint8Array(8);
  new DataView(b.buffer).setBigUint64(0, v);
  return b;
}

function u32le(v: number): Uint8Array {
  const b = new Uint8Array(4);
  new DataView(b.buffer).setUint32(0, v >>> 0, true);
  return b;
}

function u64le(v: bigint): Uint8Array {
  const b = new Uint8Array(8);
  new DataView(b.buffer).setBigUint64(0, v, true);
  return b;
}

function readU32le(b: Uint8Array, offset: number): number {
  return new DataView(b.buffer, b.byteOffset + offset, 4).getUint32(0, true);
}

function readU64le(b: Uint8Array, offset: number): bigint {
  return new DataView(b.buffer, b.byteOffset + offset, 8).getBigUint64(0, true);
}

/* ---- Bech32 (BIP-173) witness v0 P2WPKH encoder ---- */
const BECH32_CHARSET = "qpzry9x8gf2tvdw0s3jn54khce6mua7l";

function bech32Polymod(values: number[]): number {
  const GEN = [0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3];
  let chk = 1;
  for (const v of values) {
    const b = chk >>> 25;
    chk = ((chk & 0x1ffffff) << 5) ^ v;
    for (let i = 0; i < 5; i++) if ((b >>> i) & 1) chk ^= GEN[i];
  }
  return chk;
}

function bech32HrpExpand(hrp: string): number[] {
  const ret: number[] = [];
  for (let i = 0; i < hrp.length; i++) ret.push(hrp.charCodeAt(i) >>> 5);
  ret.push(0);
  for (let i = 0; i < hrp.length; i++) ret.push(hrp.charCodeAt(i) & 31);
  return ret;
}

function convertBits(data: Uint8Array, fromBits: number, toBits: number, pad: boolean): number[] {
  let acc = 0;
  let bits = 0;
  const ret: number[] = [];
  const maxv = (1 << toBits) - 1;
  for (const value of data) {
    acc = (acc << fromBits) | value;
    bits += fromBits;
    while (bits >= toBits) {
      bits -= toBits;
      ret.push((acc >>> bits) & maxv);
    }
  }
  if (pad && bits > 0) ret.push((acc << (toBits - bits)) & maxv);
  return ret;
}

export function encodeBech32P2wpkh(hash20: Uint8Array, hrp: "tb" | "bcrt" = "tb"): string {
  if (hash20.length !== 20) throw new Error("BECH32_HASH_LEN");
  const data = [0, ...convertBits(hash20, 8, 5, true)];
  const polymod = bech32Polymod([...bech32HrpExpand(hrp), ...data, 0, 0, 0, 0, 0, 0]) ^ 1;
  const checksum = Array.from({ length: 6 }, (_, i) => (polymod >>> (5 * (5 - i))) & 31);
  return `${hrp}1${[...data, ...checksum].map((v) => BECH32_CHARSET[v]).join("")}`;
}

export function p2wpkhScriptPubKey(hash20: Uint8Array): Uint8Array {
  if (hash20.length !== 20) throw new Error("P2WPKH_HASH_LEN");
  return concat(Uint8Array.of(0x00, 0x14), hash20);
}

/* ---- BIP-39 24-word mnemonic -> 64-byte seed (zero-leak helper) ---- */
function entropy32ToBip39Seed(entropy32: Uint8Array): Uint8Array {
  if (entropy32.length !== 32) throw new Error("BIP39_ENTROPY_LEN");
  const checksum = sha256(entropy32)[0];
  const bits = new Uint8Array(33);
  bits.set(entropy32, 0);
  bits[32] = checksum;
  const words: string[] = [];
  for (let i = 0; i < 24; i++) {
    let idx = 0;
    for (let bit = i * 11; bit < i * 11 + 11; bit++) {
      idx = (idx << 1) | ((bits[bit >> 3] >> (7 - (bit & 7))) & 1);
    }
    words.push(BIP39_ENGLISH_WORDLIST[idx]);
  }
  bits.fill(0);
  const sentenceBytes = utf8Encode(words.join(" "));
  words.fill("");
  const seed = pbkdf2(sha512, sentenceBytes, utf8Encode("mnemonic"), { c: 2048, dkLen: 64 });
  sentenceBytes.fill(0);
  return seed;
}

/* ---- Account Proof (0x85) digest, statement & independent verifier ---- */

export function bitcoinProofDigest(challenge32: Uint8Array): Uint8Array {
  if (challenge32.length !== 32 || !challenge32.some(Boolean)) throw new Error("BTC_PROOF_CHALLENGE");
  const text = `${BTC_PROOF_TEXT}${bytesToHex(challenge32, false)}`;
  const textBytes = utf8Encode(text);
  const prefix = concat(Uint8Array.of(0x18), utf8Encode("Bitcoin Signed Message:\n"), Uint8Array.of(textBytes.length));
  return doubleSha256(concat(prefix, textBytes));
}

export function spendPathOf(chainCode: ChainCode, index: number, branch = 0): number[] {
  if (!Number.isInteger(index) || index < 0 || index >= MAX_ACCOUNTS_PER_CHAIN) throw new Error("ACCOUNT_INDEX");
  if (branch !== 0 && (chainCode !== CHAIN_CODE.BITCOIN_TESTNET || branch !== 1)) throw new Error("ACCOUNT_BRANCH");
  const spec = CHAIN_SPECS[chainCode];
  return [HARDENED | spec.purpose, HARDENED | spec.coin, HARDENED | spec.account, branch, index];
}

export function buildAccountProofStatement(
  chainCode: ChainCode,
  index: number,
  challenge32: Uint8Array,
  compressedPubKey33: Uint8Array,
  addressHash20: Uint8Array,
  accountSig65: Uint8Array,
): Uint8Array {
  const path = spendPathOf(chainCode, index, 0);
  const spec = CHAIN_SPECS[chainCode];
  const domain = new Uint8Array(24);
  domain.set(utf8Encode("NU54 account address v2"), 0);
  const pathBytes = concat(...path.map((p) => u32be(p)));
  return concat(
    domain,
    challenge32,
    Uint8Array.of(chainCode),
    u64be(spec.chainId),
    pathBytes,
    compressedPubKey33,
    addressHash20,
    accountSig65,
  );
}

export interface DerivedAccountEntry {
  chainCode: ChainCode;
  index: number;
  publicKey: Uint8Array; // 33B compressed
  hash: Uint8Array; // 20B EVM address or BTC HASH160
  address: string; // 0x... for EVM, tb1q... for BTC
}

export interface AccountProofResult {
  entry: DerivedAccountEntry;
  accountSignature: Uint8Array; // 65B r||s||v (v=27|28; BIP-137 header = 39 + v - 27)
  bip137Compact?: Uint8Array; // 65B header||r||s for BTC P2WPKH
  identitySignature: Uint8Array; // 64B Ed25519 board identity sig over 203B statement
  wireReply: Uint8Array; // 188B exact 0x85 wire format
}

/** Independent address validation helper: verifies derived hash, account sig, and board identity sig. */
export function verifyAccountProof(
  wireReply: Uint8Array,
  challenge32: Uint8Array,
  boardIdentityPublicKey: KeyObject,
): { valid: boolean; reason?: string; entry?: DerivedAccountEntry } {
  if (wireReply.length !== 1 + 58 + 65 + 64 || wireReply[0] !== HW_V2_OPCODES.ACCOUNT_PROOF) {
    return { valid: false, reason: "BAD_REPLY_LENGTH" };
  }
  const chainCode = wireReply[1] as ChainCode;
  if (chainCode !== 1 && chainCode !== 2 && chainCode !== 3) return { valid: false, reason: "UNKNOWN_CHAIN" };
  const index = new DataView(wireReply.buffer, wireReply.byteOffset + 2, 4).getUint32(0);
  const publicKey = wireReply.slice(6, 39);
  const hash = wireReply.slice(39, 59);
  const accountSig = wireReply.slice(59, 124);
  const identitySig = wireReply.slice(124, 188);
  const spec = CHAIN_SPECS[chainCode];

  // 1. Re-derive address hash from compressed public key
  if (spec.kind === 1) {
    // Recover uncompressed key from signature or verify address via recovery below
    const digest = accountProofDigestOn(spec.chainId, bytesToHex(hash, true), challenge32);
    let recoveredAddr: string;
    try {
      recoveredAddr = recoverSigner(digest, accountSig);
    } catch {
      return { valid: false, reason: "BAD_EVM_SIGNATURE" };
    }
    if (recoveredAddr !== bytesToHex(hash, true)) {
      return { valid: false, reason: "EVM_SIGNER_MISMATCH" };
    }
  } else {
    const expectedHash = hash160(publicKey);
    if (!equalBytes(expectedHash, hash)) return { valid: false, reason: "BTC_HASH160_MISMATCH" };
    const digest = bitcoinProofDigest(challenge32);
    // Recover EVM-style address of compressed pubkey via secp256k1 recovery check:
    // Verify signature is low-s and recovers to a key matching `publicKey`.
    try {
      const recoveredEvm = recoverSigner(digest, accountSig);
      // Independently compute expected EVM address of the compressed publicKey?
      // Wait: without secp256k1 point decompression API from @noble/curves directly,
      // check via node:crypto ECDH? ECDH doesn't decompress raw pubkeys, so let's decompress y^2 = x^3 + 7 mod p in pure BigInt!
      const uncompressed = decompressSecp256k1PublicKey(publicKey);
      if (addressOfPublicKey(uncompressed) !== recoveredEvm) {
        return { valid: false, reason: "BTC_SIGNER_MISMATCH" };
      }
    } catch {
      return { valid: false, reason: "BAD_BTC_SIGNATURE" };
    }
  }

  // Also for EVM, verify compressed publicKey corresponds to hash20!
  if (spec.kind === 1) {
    try {
      const uncompressed = decompressSecp256k1PublicKey(publicKey);
      if (addressOfPublicKey(uncompressed) !== bytesToHex(hash, true)) {
        return { valid: false, reason: "EVM_PUBKEY_HASH_MISMATCH" };
      }
    } catch {
      return { valid: false, reason: "INVALID_COMPRESSED_PUBKEY" };
    }
  }

  // 2. Verify board identity Ed25519 signature over the 203-byte statement
  const statement = buildAccountProofStatement(chainCode, index, challenge32, publicKey, hash, accountSig);
  const idOk = cryptoVerify(null, statement, boardIdentityPublicKey, identitySig);
  if (!idOk) return { valid: false, reason: "BAD_BOARD_IDENTITY_SIGNATURE" };

  return {
    valid: true,
    entry: {
      chainCode,
      index,
      publicKey,
      hash,
      address: spec.kind === 1 ? bytesToHex(hash, true) : encodeBech32P2wpkh(hash),
    },
  };
}

/* Pure BigInt secp256k1 compressed pubkey decompression (y^2 = x^3 + 7 mod p, p ≡ 3 mod 4) */
const SECP256K1_P = 0xfffffffffffffffffffffffffffffffffffffffffffffffffffffffefffffc2fn;
const SQRT_EXP = (SECP256K1_P + 1n) >> 2n;

function modPow(base: bigint, exp: bigint, mod: bigint): bigint {
  let result = 1n;
  let b = ((base % mod) + mod) % mod;
  let e = exp;
  while (e > 0n) {
    if (e & 1n) result = (result * b) % mod;
    b = (b * b) % mod;
    e >>= 1n;
  }
  return result;
}

export function decompressSecp256k1PublicKey(compressed33: Uint8Array): Uint8Array {
  if (compressed33.length !== 33 || (compressed33[0] !== 0x02 && compressed33[0] !== 0x03)) {
    throw new Error("INVALID_COMPRESSED_PUBKEY");
  }
  const x = bytesToBig(compressed33.subarray(1));
  if (x >= SECP256K1_P) throw new Error("PUBKEY_X_OUT_OF_RANGE");
  const y2 = (modPow(x, 3n, SECP256K1_P) + 7n) % SECP256K1_P;
  let y = modPow(y2, SQRT_EXP, SECP256K1_P);
  if ((y * y) % SECP256K1_P !== y2) throw new Error("PUBKEY_NOT_ON_CURVE");
  const wantOdd = compressed33[0] === 0x03;
  if (((y & 1n) === 1n) !== wantOdd) y = SECP256K1_P - y;
  return concat(Uint8Array.of(0x04), bigToBytes(x, 32), bigToBytes(y, 32));
}

/* ---- EIP-3009 Return V2 Preimage (matches nu54_hw_v2_return_v2_preimage_for byte-for-byte) ---- */

export function returnV2Preimage(
  req: ReturnV2Request,
  fromAddress: string,
  useReceiveWithAuthorization = false,
): Uint8Array {
  const fromBytes = hexToBytes(fromAddress);
  const toBytes = hexToBytes(req.toAddress);
  const tokenBytes = hexToBytes(req.tokenContract);
  if (fromBytes.length !== 20 || toBytes.length !== 20 || tokenBytes.length !== 20) {
    throw new Error("RETURN_V2_ADDR");
  }
  const domainSep = keccak_256(
    concat(
      EIP712_DOMAIN_TYPEHASH,
      keccak_256(utf8Encode(req.tokenName)),
      keccak_256(utf8Encode(req.tokenVersion)),
      bigToBytes(req.chainId, 32),
      new Uint8Array(12),
      tokenBytes,
    ),
  );
  const authTypeHash = useReceiveWithAuthorization ? RECEIVE_WITH_AUTH_TYPEHASH : TRANSFER_WITH_AUTH_TYPEHASH;
  const structHash = keccak_256(
    concat(
      authTypeHash,
      new Uint8Array(12),
      fromBytes,
      new Uint8Array(12),
      toBytes,
      bigToBytes(req.amount, 32),
      bigToBytes(req.validAfter, 32),
      bigToBytes(req.validBefore, 32),
      req.nonce,
    ),
  );
  return concat(Uint8Array.of(0x19, 0x01), domainSep, structHash);
}

export function returnV2Digest(
  req: ReturnV2Request,
  fromAddress: string,
  useReceiveWithAuthorization = false,
): Uint8Array {
  return keccak_256(returnV2Preimage(req, fromAddress, useReceiveWithAuthorization));
}

/* ---- EIP-1559 Canonical RLP codec & return validator (matches nu54_evm_tx.c + nu54_hw_v2.c) ---- */

interface RlpItem {
  bytes: Uint8Array;
  list: boolean;
}

function rlpDecodeNext(buf: Uint8Array, pos: { offset: number }): RlpItem {
  if (pos.offset >= buf.length) throw new Error("RLP_EOF");
  const tag = buf[pos.offset];
  const list = tag >= 0xc0;
  let prefix = 1;
  let len: number;
  if (tag < 0x80) {
    prefix = 0;
    len = 1;
  } else if (tag <= 0xb7) {
    len = tag - 0x80;
  } else if (tag >= 0xc0 && tag <= 0xf7) {
    len = tag - 0xc0;
  } else {
    const lenSize = tag - (list ? 0xf7 : 0xb7);
    if (lenSize !== 1 || pos.offset + 2 > buf.length || buf[pos.offset + 1] < 56) throw new Error("RLP_LEN");
    prefix = 2;
    len = buf[pos.offset + 1];
  }
  if (pos.offset + prefix + len > buf.length) throw new Error("RLP_BOUNDS");
  if (!list && prefix === 1 && len === 1 && buf[pos.offset + 1] < 0x80) throw new Error("RLP_NONCANONICAL");
  const bytes = buf.subarray(pos.offset + prefix, pos.offset + prefix + len);
  pos.offset += prefix + len;
  return { bytes, list };
}

function rlpEncodeBytes(bytes: Uint8Array): Uint8Array {
  if (bytes.length === 1 && bytes[0] < 0x80) return bytes.slice();
  if (bytes.length <= 55) return concat(Uint8Array.of(0x80 + bytes.length), bytes);
  if (bytes.length > 255) throw new Error("RLP_TOO_LONG");
  return concat(Uint8Array.of(0xb8, bytes.length), bytes);
}

function rlpEncodeBigInt(v: bigint): Uint8Array {
  if (v === 0n) return Uint8Array.of(0x80);
  return rlpEncodeBytes(bigToBytes(v));
}

export interface UnsignedEip1559Fields {
  chainId: bigint;
  nonce: bigint;
  maxPriorityFeePerGas: bigint;
  maxFeePerGas: bigint;
  gasLimit: bigint;
  to: string; // 0x + 40 hex
  value: bigint;
  data: Uint8Array;
}

export function buildUnsignedEip1559Tx(f: UnsignedEip1559Fields): Uint8Array {
  const toBytes = hexToBytes(f.to);
  if (toBytes.length !== 20) throw new Error("EIP1559_TO");
  const body = concat(
    rlpEncodeBigInt(f.chainId),
    rlpEncodeBigInt(f.nonce),
    rlpEncodeBigInt(f.maxPriorityFeePerGas),
    rlpEncodeBigInt(f.maxFeePerGas),
    rlpEncodeBigInt(f.gasLimit),
    rlpEncodeBytes(toBytes),
    rlpEncodeBigInt(f.value),
    rlpEncodeBytes(f.data),
    Uint8Array.of(0xc0), // empty accessList
  );
  const prefix = body.length <= 55 ? Uint8Array.of(0x02, 0xc0 + body.length) : Uint8Array.of(0x02, 0xf8, body.length);
  return concat(prefix, body);
}

export interface ValidatedEvmReturnTx {
  chainId: bigint;
  recipient: string;
  token: string | null; // null for native ETH
  amount: bigint;
  digest: Uint8Array;
  listBody: Uint8Array;
}

export function validateEip1559ReturnTx(
  raw: Uint8Array,
  expectedChainId: bigint,
  registeredEvmReturn: string,
  totalFeeLimit: bigint,
): ValidatedEvmReturnTx {
  if (raw.length < 2 || raw.length > 256 || raw[0] !== 0x02) throw new Error("EIP1559_TYPE");
  const outerPos = { offset: 1 };
  const outer = rlpDecodeNext(raw, outerPos);
  if (!outer.list || outerPos.offset !== raw.length) throw new Error("EIP1559_LIST");
  const innerPos = { offset: 0 };
  const parts: RlpItem[] = [];
  for (let i = 0; i < 9; i++) {
    const it = rlpDecodeNext(outer.bytes, innerPos);
    if (it.list !== (i === 8)) throw new Error("EIP1559_FIELD");
    parts.push(it);
  }
  if (innerPos.offset !== outer.bytes.length || parts[8].bytes.length !== 0) throw new Error("EIP1559_TAIL");
  const num = (it: RlpItem): bigint => {
    if (it.bytes.length > 8 || (it.bytes.length > 0 && it.bytes[0] === 0)) throw new Error("EIP1559_NUM");
    return bytesToBig(it.bytes);
  };
  const chainId = num(parts[0]);
  num(parts[1]); // nonce
  const tip = num(parts[2]);
  const maxFee = num(parts[3]);
  const gasLimit = num(parts[4]);
  if (chainId !== expectedChainId || (chainId !== 8283n && chainId !== 11155111n)) throw new Error("EIP1559_CHAIN");
  if (maxFee === 0n || maxFee < tip || gasLimit < 21000n || gasLimit * maxFee > totalFeeLimit) {
    throw new Error("EIP1559_FEE");
  }
  const to = parts[5].bytes;
  if (to.length !== 20 || !to.some(Boolean)) throw new Error("EIP1559_TO");
  if (parts[6].bytes.length > 32 || (parts[6].bytes.length > 0 && parts[6].bytes[0] === 0)) {
    throw new Error("EIP1559_VAL");
  }
  const value = bytesToBig(parts[6].bytes);
  const data = parts[7].bytes;
  const expectedRet = registeredEvmReturn.toLowerCase();

  let recipient: string;
  let token: string | null = null;
  let amount: bigint;

  if (data.length === 0) {
    if (value === 0n || gasLimit !== 21000n) throw new Error("EIP1559_NATIVE_POLICY");
    recipient = bytesToHex(to, true);
    amount = value;
  } else {
    // ERC-20 transfer(address,uint256) selector 0xa9059cbb ONLY
    if (
      value !== 0n ||
      data.length !== 68 ||
      data[0] !== 0xa9 ||
      data[1] !== 0x05 ||
      data[2] !== 0x9c ||
      data[3] !== 0xbb ||
      data.subarray(4, 16).some(Boolean) ||
      gasLimit > 150000n
    ) {
      throw new Error("EIP1559_CALLDATA_FORBIDDEN");
    }
    token = bytesToHex(to, true);
    recipient = bytesToHex(data.subarray(16, 36), true);
    amount = bytesToBig(data.subarray(36, 68));
    if (amount === 0n) throw new Error("EIP1559_ZERO_AMOUNT");
  }

  if (recipient !== expectedRet) throw new Error("EIP1559_WRONG_RETURN_RECIPIENT");
  return { chainId, recipient, token, amount, digest: keccak_256(raw), listBody: outer.bytes };
}

export function serializeSignedEip1559(listBody: Uint8Array, signature65: Uint8Array): Uint8Array {
  const v = signature65[64];
  if (signature65.length !== 65 || (v !== 27 && v !== 28)) throw new Error("EIP1559_SIG_V");
  const r = bytesToBig(signature65.subarray(0, 32));
  const s = bytesToBig(signature65.subarray(32, 64));
  if (r === 0n || s === 0n || s > SECP256K1_HALF_N) throw new Error("EIP1559_SIG_BOUNDS");
  const tail = concat(rlpEncodeBigInt(v === 28 ? 1n : 0n), rlpEncodeBigInt(r), rlpEncodeBigInt(s));
  const payloadLen = listBody.length + tail.length;
  if (payloadLen > 255) throw new Error("EIP1559_SIGNED_OVERFLOW");
  const prefix = payloadLen <= 55 ? Uint8Array.of(0x02, 0xc0 + payloadLen) : Uint8Array.of(0x02, 0xf8, payloadLen);
  return concat(prefix, listBody, tail);
}

/* ---- BIP-174 PSBT & BIP-143 SegWit P2WPKH signer (matches nu54_btc.c + nu54_hw_v2.c) ---- */

function readCompactSize(buf: Uint8Array, pos: { offset: number }): number {
  if (pos.offset >= buf.length) throw new Error("BTC_EOF");
  const first = buf[pos.offset++];
  if (first < 253) return first;
  if (first !== 253 || pos.offset + 2 > buf.length) throw new Error("BTC_COMPACT");
  const v = buf[pos.offset] | (buf[pos.offset + 1] << 8);
  pos.offset += 2;
  if (v < 253) throw new Error("BTC_COMPACT_NONCANON");
  return v;
}

function writeVarBytes(data: Uint8Array): Uint8Array {
  const len = data.length;
  const hdr = len < 253 ? Uint8Array.of(len) : Uint8Array.of(253, len & 0xff, (len >> 8) & 0xff);
  return concat(hdr, data);
}

function readVarBytes(buf: Uint8Array, pos: { offset: number }): Uint8Array {
  const len = readCompactSize(buf, pos);
  if (pos.offset + len > buf.length) throw new Error("BTC_VARBYTES");
  const out = buf.subarray(pos.offset, pos.offset + len);
  pos.offset += len;
  return out;
}

interface ParsedBtcTx {
  version: Uint8Array;
  inputs: { outpoint: Uint8Array; sequence: Uint8Array }[];
  outputs: { wire: Uint8Array; amount: bigint; script: Uint8Array }[];
  locktime: Uint8Array;
}

function parseBtcTx(raw: Uint8Array, requireEmptyScriptSig: boolean): ParsedBtcTx {
  const pos = { offset: 0 };
  if (raw.length < 10) throw new Error("BTC_TX_SHORT");
  const version = raw.subarray(0, 4);
  pos.offset = 4;
  const ni = readCompactSize(raw, pos);
  if (ni === 0 || ni > 4) throw new Error("BTC_TX_INPUTS");
  const inputs: { outpoint: Uint8Array; sequence: Uint8Array }[] = [];
  for (let i = 0; i < ni; i++) {
    if (pos.offset + 36 > raw.length) throw new Error("BTC_IN_EOF");
    const outpoint = raw.subarray(pos.offset, pos.offset + 36);
    pos.offset += 36;
    const scriptSig = readVarBytes(raw, pos);
    if (requireEmptyScriptSig && scriptSig.length !== 0) throw new Error("BTC_SCRIPTSIG");
    if (pos.offset + 4 > raw.length) throw new Error("BTC_SEQ_EOF");
    const sequence = raw.subarray(pos.offset, pos.offset + 4);
    pos.offset += 4;
    inputs.push({ outpoint, sequence });
  }
  const no = readCompactSize(raw, pos);
  if (no === 0 || no > 4) throw new Error("BTC_TX_OUTPUTS");
  const outputs: { wire: Uint8Array; amount: bigint; script: Uint8Array }[] = [];
  for (let i = 0; i < no; i++) {
    const start = pos.offset;
    if (pos.offset + 8 > raw.length) throw new Error("BTC_OUT_EOF");
    const amount = readU64le(raw, pos.offset);
    pos.offset += 8;
    const script = readVarBytes(raw, pos);
    if (amount > BTC_MAX_MONEY) throw new Error("BTC_OUT_MONEY");
    outputs.push({ wire: raw.subarray(start, pos.offset), amount, script });
  }
  if (pos.offset + 4 !== raw.length) throw new Error("BTC_TX_TAIL");
  const locktime = raw.subarray(pos.offset, pos.offset + 4);
  return { version, inputs, outputs, locktime };
}

function readPsbtMap(buf: Uint8Array, pos: { offset: number }, allowedMask: number, derivKeyType: number) {
  let seen = 0;
  const values = new Map<number, Uint8Array>();
  let pubkey: Uint8Array | undefined;
  for (;;) {
    const key = readVarBytes(buf, pos);
    if (key.length === 0) return { values, pubkey };
    const type = key[0];
    if (type >= 8 || (allowedMask & (1 << type)) === 0 || (seen & (1 << type)) !== 0) {
      throw new Error("PSBT_MAP_KEY");
    }
    if (key.length !== (type === derivKeyType ? 34 : 1)) throw new Error("PSBT_KEY_LEN");
    seen |= 1 << type;
    values.set(type, readVarBytes(buf, pos));
    if (type === derivKeyType) pubkey = key.subarray(1, 34);
  }
}

function encodeDerInt(val32: Uint8Array): Uint8Array {
  let skip = 0;
  while (skip < 31 && val32[skip] === 0) skip++;
  const pad = (val32[skip] & 0x80) !== 0;
  const slice = val32.subarray(skip);
  return pad
    ? concat(Uint8Array.of(0x02, slice.length + 1, 0x00), slice)
    : concat(Uint8Array.of(0x02, slice.length), slice);
}

export function buildBtcReturnPsbt(params: {
  fingerprint: number;
  inputPubKey: Uint8Array;
  inputHash20: Uint8Array;
  inputIndex: number;
  inputSats: bigint;
  returnScript: Uint8Array;
  returnSats: bigint;
  change?: { pubKey: Uint8Array; hash20: Uint8Array; index: number; sats: bigint };
}): Uint8Array {
  const inScript = p2wpkhScriptPubKey(params.inputHash20);
  const parentTx = concat(
    u32le(2),
    Uint8Array.of(1),
    new Uint8Array(32).fill(0xaa),
    u32le(0),
    Uint8Array.of(0),
    u32le(0xffffffff),
    Uint8Array.of(1),
    u64le(params.inputSats),
    writeVarBytes(inScript),
    u32le(0),
  );
  const parentTxid = doubleSha256(parentTx);
  const outParts = [concat(u64le(params.returnSats), writeVarBytes(params.returnScript))];
  if (params.change) {
    outParts.push(concat(u64le(params.change.sats), writeVarBytes(p2wpkhScriptPubKey(params.change.hash20))));
  }
  const unsignedTx = concat(
    u32le(2),
    Uint8Array.of(1),
    parentTxid,
    u32le(0),
    Uint8Array.of(0),
    u32le(0xfffffffd),
    Uint8Array.of(outParts.length),
    ...outParts,
    u32le(0),
  );
  const inDeriv = concat(
    u32le(params.fingerprint),
    u32le(HARDENED | 84),
    u32le(HARDENED | 1),
    u32le(HARDENED | 0),
    u32le(0),
    u32le(params.inputIndex),
  );
  const maps: Uint8Array[] = [
    Uint8Array.of(0x70, 0x73, 0x62, 0x74, 0xff), // magic
    // global map
    Uint8Array.of(1, 0),
    writeVarBytes(unsignedTx),
    Uint8Array.of(0),
    // input 0 map
    Uint8Array.of(1, 0),
    writeVarBytes(parentTx),
    concat(Uint8Array.of(34, 6), params.inputPubKey),
    writeVarBytes(inDeriv),
    Uint8Array.of(0),
    // output 0 map (external return)
    Uint8Array.of(0),
  ];
  if (params.change) {
    const chgDeriv = concat(
      u32le(params.fingerprint),
      u32le(HARDENED | 84),
      u32le(HARDENED | 1),
      u32le(HARDENED | 0),
      u32le(1),
      u32le(params.change.index),
    );
    maps.push(concat(Uint8Array.of(34, 2), params.change.pubKey), writeVarBytes(chgDeriv), Uint8Array.of(0));
  }
  return concat(...maps);
}

/* ---- Secure Enclave HD Seed Engine ---- */

export class HdSeedEngine {
  #seed: Uint8Array | null = null;
  readonly #counts: [number, number, number] = [0, 0, 0];
  #masterFingerprint = 0;

  get hasSeed(): boolean {
    return this.#seed !== null;
  }

  get masterFingerprint(): number {
    if (!this.#seed) throw new Error("NO_SEED");
    return this.#masterFingerprint;
  }

  get activeCounts(): readonly [number, number, number] {
    return [this.#counts[0], this.#counts[1], this.#counts[2]];
  }

  /** Generates a fresh 24-word BIP-39 seed from 256-bit TRNG entropy inside the enclave. Never exports seed. */
  createFromTrng(random: (n: number) => Uint8Array = (n) => new Uint8Array(randomBytes(n))): void {
    if (this.#seed) throw new Error("SEED_ALREADY_EXISTS");
    const entropy = random(32);
    if (entropy.length !== 32) throw new Error("TRNG_FAILED");
    const seed = entropy32ToBip39Seed(entropy);
    entropy.fill(0);
    this.#seed = seed;
    this.#counts[0] = 1; // StableNet index 0 active on creation
    this.#counts[1] = 0;
    this.#counts[2] = 0;
    const masterPub = this.#derivePublicKey([]);
    const fp = hash160(masterPub);
    this.#masterFingerprint = readU32le(fp, 0);
  }

  /** Computes SHA-256 digest of current seed (for wipe attestation ONLY; never reveals seed). */
  seedDigest(): Uint8Array {
    if (!this.#seed) return new Uint8Array(32);
    return sha256(this.#seed);
  }

  /** Permanently zeroes the in-memory seed and resets active accounts. Returns prevSeedDigest (SHA-256). */
  zeroize(): Uint8Array {
    const digest = this.seedDigest();
    if (this.#seed) {
      this.#seed.fill(0);
      this.#seed = null;
    }
    this.#counts[0] = 0;
    this.#counts[1] = 0;
    this.#counts[2] = 0;
    this.#masterFingerprint = 0;
    return digest;
  }

  hasAccount(chainCode: ChainCode, index: number): boolean {
    return this.#seed !== null && index >= 0 && index < this.#counts[chainCode - 1];
  }

  /** Sequential activation (matches nu54_spend_accounts_add). Returns 'added' | 'already'. */
  addAccount(chainCode: ChainCode, index: number): { status: "added" | "already"; entry: DerivedAccountEntry } {
    if (!this.#seed) throw new Error("NO_SEED");
    if (!Number.isInteger(index) || index < 0 || index >= MAX_ACCOUNTS_PER_CHAIN) {
      throw new Error("ACCOUNT_INDEX_OUT_OF_RANGE");
    }
    const cur = this.#counts[chainCode - 1];
    if (index < cur) return { status: "already", entry: this.deriveAccount(chainCode, index) };
    if (index !== cur) throw new Error("ACCOUNT_INDEX_GAP");
    this.#counts[chainCode - 1] = cur + 1;
    return { status: "added", entry: this.deriveAccount(chainCode, index) };
  }

  deriveAccount(chainCode: ChainCode, index: number, branch = 0): DerivedAccountEntry {
    if (!this.#seed) throw new Error("NO_SEED");
    if (branch === 0 && !this.hasAccount(chainCode, index)) throw new Error("ACCOUNT_INACTIVE");
    const path = spendPathOf(chainCode, index, branch);
    const compressed = this.#derivePublicKey(path);
    const spec = CHAIN_SPECS[chainCode];
    if (spec.kind === 1) {
      const uncompressed = decompressSecp256k1PublicKey(compressed);
      const addrHex = addressOfPublicKey(uncompressed);
      return { chainCode, index, publicKey: compressed, hash: hexToBytes(addrHex), address: addrHex };
    }
    const h = hash160(compressed);
    return { chainCode, index, publicKey: compressed, hash: h, address: encodeBech32P2wpkh(h) };
  }

  listActiveAccounts(): DerivedAccountEntry[] {
    if (!this.#seed) return [];
    const list: DerivedAccountEntry[] = [];
    for (const code of [1, 2, 3] as const) {
      for (let i = 0; i < this.#counts[code - 1]; i++) {
        list.push(this.deriveAccount(code, i));
      }
    }
    return list;
  }

  /** Encodes 0x82 chains reply (74B) matching firmware nu54_spend_chains_reply. */
  encodeChainsReply(): Uint8Array {
    if (!this.#seed) throw new Error("NO_SEED");
    const out = new Uint8Array(2 + 3 * 24);
    out[0] = HW_V2_OPCODES.CHAINS;
    out[1] = 3;
    for (let i = 0; i < 3; i++) {
      const code = (i + 1) as ChainCode;
      const spec = CHAIN_SPECS[code];
      const off = 2 + i * 24;
      const view = new DataView(out.buffer, off, 24);
      out[off] = spec.code;
      out[off + 1] = spec.kind;
      view.setBigUint64(2, spec.chainId);
      view.setUint32(10, spec.purpose);
      view.setUint32(14, spec.coin);
      view.setUint32(18, spec.account);
      out[off + 22] = this.#counts[i];
      out[off + 23] = MAX_ACCOUNTS_PER_CHAIN;
    }
    return out;
  }

  /** Encodes 0x84 active accounts reply matching firmware device_spending_hd_accounts. */
  encodeAccountsReply(): Uint8Array {
    const entries = this.listActiveAccounts();
    const parts: Uint8Array[] = [Uint8Array.of(HW_V2_OPCODES.ACCOUNTS, entries.length)];
    for (const e of entries) {
      parts.push(concat(Uint8Array.of(e.chainCode), u32be(e.index), e.publicKey, e.hash));
    }
    return concat(...parts);
  }

  /** Signs a 32-byte digest with the derived key and zeroes the ephemeral private key immediately. */
  signDigestWithAccount(chainCode: ChainCode, index: number, digest32: Uint8Array, branch = 0): Uint8Array {
    if (!this.#seed) throw new Error("NO_SEED");
    if (branch === 0 && !this.hasAccount(chainCode, index)) throw new Error("ACCOUNT_INACTIVE");
    if (digest32.length !== 32) throw new Error("DIGEST_LEN");
    const path = spendPathOf(chainCode, index, branch);
    const priv = this.#derivePrivateKey(path);
    try {
      return signDigest(digest32, priv);
    } finally {
      priv.fill(0);
    }
  }

  /** Produces 0x85 account proof (EIP-712 for EVM, BIP-137 for BTC + Ed25519 board identity signature). */
  proveAccount(
    chainCode: ChainCode,
    index: number,
    challenge32: Uint8Array,
    signBoardIdentity: (statement: Uint8Array) => Uint8Array,
  ): AccountProofResult {
    if (challenge32.length !== 32 || !challenge32.some(Boolean)) throw new Error("PROOF_CHALLENGE");
    const entry = this.deriveAccount(chainCode, index, 0);
    const spec = CHAIN_SPECS[chainCode];
    const digest =
      spec.kind === 1
        ? accountProofDigestOn(spec.chainId, entry.address, challenge32)
        : bitcoinProofDigest(challenge32);
    const accountSig = this.signDigestWithAccount(chainCode, index, digest, 0);
    const statement = buildAccountProofStatement(chainCode, index, challenge32, entry.publicKey, entry.hash, accountSig);
    const identitySig = signBoardIdentity(statement);
    if (identitySig.length !== 64) throw new Error("BOARD_IDENTITY_SIG_LEN");
    const entryWire = concat(Uint8Array.of(entry.chainCode), u32be(entry.index), entry.publicKey, entry.hash);
    const wireReply = concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_PROOF), entryWire, accountSig, identitySig);
    const result: AccountProofResult = {
      entry,
      accountSignature: accountSig,
      identitySignature: identitySig,
      wireReply,
    };
    if (spec.kind === 2) {
      // BIP-137 compact 65B format: header (39 + recId for P2WPKH) || r(32) || s(32)
      const header = 39 + (accountSig[64] - 27);
      result.bip137Compact = concat(Uint8Array.of(header), accountSig.subarray(0, 64));
    }
    return result;
  }

  /** Reviews & signs a 0x89 BTC P2WPKH PSBT sweep strictly enforcing registered return script or verified change. */
  signBtcReturnPsbt(
    accountIndex: number,
    psbt: Uint8Array,
    registeredBtcReturnScript: Uint8Array,
    maxFeeSats = 50_000n,
  ): Uint8Array {
    if (!this.#seed) throw new Error("NO_SEED");
    if (!this.hasAccount(CHAIN_CODE.BITCOIN_TESTNET, accountIndex)) throw new Error("BTC_ACCOUNT_INACTIVE");
    if (!isValidBtcReturnScript(registeredBtcReturnScript)) throw new Error("BTC_RETURN_UNSET");
    if (
      psbt.length > RETURN_BTC_PSBT_MAX ||
      !equalBytes(psbt.subarray(0, 5), Uint8Array.of(0x70, 0x73, 0x62, 0x74, 0xff))
    ) {
      throw new Error("PSBT_MAGIC");
    }
    const pos = { offset: 5 };
    const global = readPsbtMap(psbt, pos, 0x01, 0xff);
    const rawUnsigned = global.values.get(0);
    if (!rawUnsigned) throw new Error("PSBT_NO_TX");
    const tx = parseBtcTx(rawUnsigned, true);
    if (readU32le(tx.version, 0) !== 2) throw new Error("PSBT_TX_VERSION");

    const inKeys: { branch: number; index: number; pubkey: Uint8Array; hash20: Uint8Array; amount: bigint }[] = [];
    let totalIn = 0n;

    for (let i = 0; i < tx.inputs.length; i++) {
      for (let j = 0; j < i; j++) {
        if (equalBytes(tx.inputs[i].outpoint, tx.inputs[j].outpoint)) throw new Error("PSBT_DUP_INPUT");
      }
      if (readU32le(tx.inputs[i].sequence, 0) < 0xfffffffd) throw new Error("PSBT_SEQUENCE");
      const inMap = readPsbtMap(psbt, pos, 0x4b, 6);
      const parentRaw = inMap.values.get(0);
      const deriv = inMap.values.get(6);
      const sighash = inMap.values.get(3);
      if (sighash && (sighash.length !== 4 || readU32le(sighash, 0) !== 1)) throw new Error("PSBT_SIGHASH");
      if (!parentRaw || !deriv || !inMap.pubkey) throw new Error("PSBT_INPUT_FIELDS");
      const parent = parseBtcTx(parentRaw, false);
      const vout = readU32le(tx.inputs[i].outpoint, 32);
      const txid = doubleSha256(parentRaw);
      if (vout >= parent.outputs.length || !equalBytes(txid, tx.inputs[i].outpoint.subarray(0, 32))) {
        throw new Error("PSBT_PREVOUT_MISMATCH");
      }
      const prevout = parent.outputs[vout];
      const owned = this.#verifyOwnedBtcPath(prevout.script, inMap.pubkey, deriv);
      if (owned.branch === 0 && owned.index !== accountIndex) throw new Error("PSBT_INPUT_ACCOUNT_MISMATCH");
      inKeys.push({ ...owned, amount: prevout.amount });
      totalIn += prevout.amount;
    }

    let totalOut = 0n;
    let returnOutputCount = 0;
    for (let i = 0; i < tx.outputs.length; i++) {
      const out = tx.outputs[i];
      if (out.amount === 0n) throw new Error("PSBT_ZERO_OUTPUT");
      const outMap = readPsbtMap(psbt, pos, 0x04, 2);
      const changeDeriv = outMap.values.get(2);
      if (changeDeriv) {
        if (!outMap.pubkey) throw new Error("PSBT_CHANGE_PUBKEY");
        const chg = this.#verifyOwnedBtcPath(out.script, outMap.pubkey, changeDeriv);
        if (chg.branch !== 1) throw new Error("PSBT_CHANGE_BRANCH");
      } else {
        if (!equalBytes(out.script, registeredBtcReturnScript)) {
          throw new Error("PSBT_UNAUTHORIZED_OUTPUT_SCRIPT");
        }
        returnOutputCount++;
      }
      totalOut += out.amount;
    }

    if (pos.offset !== psbt.length || returnOutputCount < 1) throw new Error("PSBT_NO_RETURN_OUTPUT");
    if (totalIn > BTC_MAX_MONEY || totalOut > totalIn || totalIn - totalOut > maxFeeSats) {
      throw new Error("PSBT_FEE_POLICY");
    }

    // BIP-143 sighash computation & SegWit v0 serialization
    const hashPrevouts = doubleSha256(concat(...tx.inputs.map((inp) => inp.outpoint)));
    const hashSequence = doubleSha256(concat(...tx.inputs.map((inp) => inp.sequence)));
    const hashOutputs = doubleSha256(concat(...tx.outputs.map((o) => o.wire)));
    const witnesses: Uint8Array[] = [];

    for (let i = 0; i < tx.inputs.length; i++) {
      const k = inKeys[i];
      const scriptCode = concat(Uint8Array.of(25, 0x76, 0xa9, 20), k.hash20, Uint8Array.of(0x88, 0xac));
      const preimage = concat(
        tx.version,
        hashPrevouts,
        hashSequence,
        tx.inputs[i].outpoint,
        scriptCode,
        u64le(k.amount),
        tx.inputs[i].sequence,
        hashOutputs,
        tx.locktime,
        u32le(1), // SIGHASH_ALL
      );
      const sigHash = doubleSha256(preimage);
      const sig65 = this.signDigestWithAccount(CHAIN_CODE.BITCOIN_TESTNET, k.index, sigHash, k.branch);
      const derR = encodeDerInt(sig65.subarray(0, 32));
      const derS = encodeDerInt(sig65.subarray(32, 64));
      const derSig = concat(Uint8Array.of(0x30, derR.length + derS.length), derR, derS, Uint8Array.of(0x01));
      witnesses.push(concat(Uint8Array.of(2, derSig.length), derSig, Uint8Array.of(33), k.pubkey));
    }

    return concat(
      rawUnsigned.subarray(0, 4),
      Uint8Array.of(0x00, 0x01), // SegWit marker & flag
      rawUnsigned.subarray(4, rawUnsigned.length - 4),
      ...witnesses,
      rawUnsigned.subarray(rawUnsigned.length - 4),
    );
  }

  #verifyOwnedBtcPath(
    script: Uint8Array,
    pubkey33: Uint8Array,
    deriv24: Uint8Array,
  ): { branch: number; index: number; pubkey: Uint8Array; hash20: Uint8Array } {
    if (script.length !== 22 || script[0] !== 0x00 || script[1] !== 0x14 || pubkey33.length !== 33 || deriv24.length !== 24) {
      throw new Error("BTC_OWNED_SHAPE");
    }
    const fp = readU32le(deriv24, 0);
    const purpose = readU32le(deriv24, 4);
    const coin = readU32le(deriv24, 8);
    const acct = readU32le(deriv24, 12);
    const branch = readU32le(deriv24, 16);
    const index = readU32le(deriv24, 20);
    if (
      fp !== this.#masterFingerprint ||
      purpose !== ((HARDENED | 84) >>> 0) ||
      coin !== ((HARDENED | 1) >>> 0) ||
      acct !== ((HARDENED | 0) >>> 0) ||
      branch > 1 ||
      index >= MAX_ACCOUNTS_PER_CHAIN
    ) {
      throw new Error("BTC_OWNED_PATH");
    }
    const derived = this.deriveAccount(CHAIN_CODE.BITCOIN_TESTNET, index, branch);
    if (!equalBytes(derived.publicKey, pubkey33) || !equalBytes(derived.hash, script.subarray(2, 22))) {
      throw new Error("BTC_OWNED_KEY_MISMATCH");
    }
    return { branch, index, pubkey: derived.publicKey, hash20: derived.hash };
  }

  #derivePrivateKey(path: readonly number[]): Uint8Array {
    if (!this.#seed) throw new Error("NO_SEED");
    const master = hmac(sha512, utf8Encode("Bitcoin seed"), this.#seed);
    let key: Uint8Array = master.slice(0, 32);
    let chainCode: Uint8Array = master.slice(32, 64);
    master.fill(0);
    let kNum = bytesToBig(key);
    if (kNum === 0n || kNum >= SECP256K1_N) {
      key.fill(0);
      chainCode.fill(0);
      throw new Error("BIP32_INVALID_MASTER");
    }
    for (const idx of path) {
      const data = new Uint8Array(37);
      if ((idx & HARDENED) !== 0) {
        data[0] = 0x00;
        data.set(key, 1);
      } else {
        data.set(secp256k1PublicKey(key, true), 0);
      }
      data.set(u32be(idx), 33);
      const child = hmac(sha512, chainCode, data);
      data.fill(0);
      const il = bytesToBig(child.subarray(0, 32));
      const nextK = (il + kNum) % SECP256K1_N;
      if (il >= SECP256K1_N || nextK === 0n) {
        key.fill(0);
        chainCode.fill(0);
        child.fill(0);
        throw new Error("BIP32_INVALID_CHILD");
      }
      key.fill(0);
      chainCode.fill(0);
      key = bigToBytes(nextK, 32);
      chainCode = child.slice(32, 64);
      kNum = nextK;
      child.fill(0);
    }
    chainCode.fill(0);
    return key;
  }

  #derivePublicKey(path: readonly number[]): Uint8Array {
    const priv = this.#derivePrivateKey(path);
    try {
      return secp256k1PublicKey(priv, true);
    } finally {
      priv.fill(0);
    }
  }
}
