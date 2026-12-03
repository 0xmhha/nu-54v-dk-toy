// NU-54V-DK Hardware Wallet V2 binary wire codec (Design v3, Sections 3 & 9).
// Byte-for-byte compatible with firmware nu54_hw_v2.h/.c and device-sim v2/wireCodec.ts.

import {ed25519} from '@noble/curves/ed25519';
import {sha256} from '@noble/hashes/sha256';
import {bigToBytes, bytesToBig, bytesToHex, concat, hexToBytes, utf8Decode, utf8Encode} from '@nu54/protocol';

export const HW_V2_OPCODES = {
  ACCOUNT_PROOF_LEGACY: 0x79,
  SET_RETURN: 0x7a,
  RETURN_LEGACY: 0x7b,
  RESET: 0x7c,
  RESET_NONCE: 0x7d,
  OPERATOR_RESET: 0x7e,
  SPEND_STATUS: 0x7f,
  SEND: 0x80,
  CLOCK_SET: 0x81,
  CHAINS: 0x82,
  ACCOUNT_ADD: 0x83,
  ACCOUNTS: 0x84,
  ACCOUNT_PROOF: 0x85,
  OWNER_DOCUMENT: 0x86, // Occupied — never reuse
  RETURN_V2: 0x87,
  RETURN_EVM: 0x88,
  RETURN_BTC: 0x89,
  PIN_CHANGE: 0x8a, // Occupied — never reuse
  SET_BTC_RETURN: 0x8b,
  HW_TELEMETRY: 0x8c,
  MODE_LIFECYCLE: 0x8d,
} as const;

export const SPEND_CAPS = {
  SEND: 0x01,
  RETURN_V2: 0x02,
  RETURN_EVM: 0x04,
  RETURN_BTC: 0x08,
  HW_TELEMETRY: 0x10,
  MODE_LIFECYCLE: 0x20,
  BTC_RETURN_SET: 0x40,
  EXTENDED_75: 0x80,
} as const;

export const SPEND_CAPS_V2_BASE =
  SPEND_CAPS.SEND |
  SPEND_CAPS.RETURN_V2 |
  SPEND_CAPS.RETURN_EVM |
  SPEND_CAPS.RETURN_BTC |
  SPEND_CAPS.HW_TELEMETRY |
  SPEND_CAPS.MODE_LIFECYCLE |
  SPEND_CAPS.EXTENDED_75;

export const DEVICE_MODE = {
  FACTORY: 0,
  RENTAL: 1,
  PERSONAL: 2,
} as const;
export type DeviceMode = (typeof DEVICE_MODE)[keyof typeof DEVICE_MODE];

export const PIN_LOCKED_STATE = {
  OK: 0,
  WAIT: 1,
  LOCKED: 2,
  LOCKED_RETURNED: 3,
} as const;
export type PinLockedState = (typeof PIN_LOCKED_STATE)[keyof typeof PIN_LOCKED_STATE];

export const PIN_WAIT_LOCKED = 0x7fffffff;
export const PIN_WAIT_LOCKED_RETURNED = 0x7ffffffe;
export const PIN_MAX_FAILURES = 10;

export const TELEMETRY_SUBOP = {
  SNAPSHOT: 0,
  SUBSCRIBE: 1,
  UNSUBSCRIBE: 2,
} as const;
export type TelemetrySubOp = (typeof TELEMETRY_SUBOP)[keyof typeof TELEMETRY_SUBOP];

export const MODE_SUBOP = {
  GET_MODE_ATTESTATION: 1,
  ENTER_PERSONAL_OWNER: 2,
  ENTER_RENTAL_PROVISION: 3,
  ZEROIZE_FACTORY_RESET: 4,
} as const;
export type ModeSubOp = (typeof MODE_SUBOP)[keyof typeof MODE_SUBOP];

export const SW_MASK = {
  SW1: 0x01,
  SW2: 0x02,
  SW3: 0x04,
  SW4: 0x08,
  CHORD_RESET: 0x06, // SW2 + SW3
  CHORD_MAINT: 0x03, // SW1 + SW2
  ALL: 0x0f,
} as const;

export const LED_MASK = {
  LED1: 0x01,
  LED2: 0x02,
  LED3: 0x04,
  LED4: 0x08,
  ALL: 0x0f,
} as const;

export const LED_PATTERN_ID = {
  OFF: 0,
  P_MODE: 1,
  P_PAIRING: 2,
  P_LOCATE: 3,
  P_BONDED: 4,
  P_WAITING: 5,
  P_SIGNED: 6,
  P_APPROVED: 7,
  P_FAILED: 8,
  P_PIN_START: 9,
  P_PIN_TAP: 10,
  P_PIN_KEEP: 11,
  P_PIN_CLEAR: 12,
  P_PRESSED: 13,
  P_LOCKED: 14,
  P_PIN_LOCKED: 15,
  P_RESET_ARMED: 16,
  P_RESET_DONE: 17,
  P_PIN_CHASE: 18,
} as const;
export type LedPatternId = (typeof LED_PATTERN_ID)[keyof typeof LED_PATTERN_ID];

export const CHAIN_CODE = {
  STABLENET: 1,
  ETHEREUM_SEPOLIA: 2,
  BITCOIN_TESTNET: 3,
} as const;
export type ChainCode = (typeof CHAIN_CODE)[keyof typeof CHAIN_CODE];

export const CHAIN_SPECS = {
  1: {code: 1 as const, kind: 1 as const, chainId: 8283n, purpose: 44, coin: 60, account: 0},
  2: {code: 2 as const, kind: 1 as const, chainId: 11155111n, purpose: 44, coin: 60, account: 0},
  3: {code: 3 as const, kind: 2 as const, chainId: 0n, purpose: 84, coin: 1, account: 0},
} as const;

export const MAX_ACCOUNTS_PER_CHAIN = 8;
export const RETURN_V2_HEADER_SIZE = 136;
export const RETURN_V2_REPLY_SIZE = 67;
export const RETURN_BTC_PSBT_MAX = 1984;
export const TELEMETRY_FRAME_SIZE = 24;
export const MODE_ATTESTATION_SIZE = 128;
export const MODE_ATTESTATION_BODY_SIZE = 64;
export const MODE_ATTESTATION_CHALLENGE_SIZE = 32;
export const MODE_ATTESTATION_PREIMAGE_SIZE = 120;
export const MODE_ZEROIZE_OWNER_REQ_SIZE = 34;
export const MODE_ZEROIZE_RENTAL_REQ_SIZE = 98;

function dv(bytes: Uint8Array): DataView {
  return new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
}

function isAllZero(bytes: Uint8Array): boolean {
  let acc = 0;
  for (let i = 0; i < bytes.length; i++) acc |= bytes[i];
  return acc === 0;
}

export function isValidTokenLabel(text: string, maxLen: number): boolean {
  const bytes = utf8Encode(text);
  if (bytes.length === 0 || bytes.length > maxLen) return false;
  if (bytes[0] < 0x21 || bytes[0] > 0x7e) return false;
  if (bytes[bytes.length - 1] < 0x21 || bytes[bytes.length - 1] > 0x7e) return false;
  for (const b of bytes) if (b < 0x20 || b > 0x7e) return false;
  return true;
}

export function isValidBtcReturnScript(script: Uint8Array): boolean {
  if (script.length === 22) {
    return script[0] === 0x00 && script[1] === 0x14 && !isAllZero(script.subarray(2));
  }
  if (script.length === 34) {
    return (script[0] === 0x00 || script[0] === 0x51) && script[1] === 0x20 && !isAllZero(script.subarray(2));
  }
  return false;
}

/* ---- 0x7f Spending Status (71B / 72B / 75B) ---- */

export interface SpendingStatusV2 {
  evmReturnSet: boolean;
  primaryAccount: string;
  evmReturnAddress: string;
  perPayment: bigint;
  daily: bigint;
  pinWait: number;
  orderOpen: boolean;
  leftToday: bigint;
  capabilities: number;
  deviceMode: DeviceMode;
  pinFailCount: number;
  btcReturnScriptLen: number;
}

export function encodeSpendingStatusV2(st: SpendingStatusV2, extendedV2 = true): Uint8Array {
  const primary = hexToBytes(st.primaryAccount);
  const ret = hexToBytes(st.evmReturnAddress);
  if (primary.length !== 20 || ret.length !== 20) throw new Error('STATUS_ADDRESS_LEN');
  if (st.evmReturnSet === isAllZero(ret)) throw new Error('STATUS_RETURN_CONSISTENCY');

  const size = extendedV2 ? 75 : st.capabilities ? 72 : 71;
  const out = new Uint8Array(size);
  const view = dv(out);
  out[0] = HW_V2_OPCODES.SPEND_STATUS;
  out[1] = st.evmReturnSet ? 1 : 0;
  out.set(primary, 2);
  out.set(ret, 22);
  view.setBigUint64(42, st.perPayment);
  view.setBigUint64(50, st.daily);
  view.setUint32(58, st.pinWait >>> 0);
  out[62] = st.orderOpen ? 1 : 0;
  view.setBigUint64(63, st.leftToday);
  if (size === 71 || size === 72) {
    if (isAllZero(primary)) throw new Error('STATUS_PRIMARY_ZERO');
  }
  if (size === 72) {
    if (st.capabilities !== SPEND_CAPS.SEND) throw new Error('STATUS_LEGACY_CAP');
    out[71] = SPEND_CAPS.SEND;
  } else if (size === 75) {
    if (st.deviceMode > 2 || st.pinFailCount < 0 || st.pinFailCount > PIN_MAX_FAILURES) {
      throw new Error('STATUS_V2_BOUNDS');
    }
    if (st.deviceMode !== DEVICE_MODE.FACTORY && isAllZero(primary)) {
      throw new Error('STATUS_PRIMARY_ZERO');
    }
    if (st.btcReturnScriptLen !== 0 && st.btcReturnScriptLen !== 22 && st.btcReturnScriptLen !== 34) {
      throw new Error('STATUS_BTC_LEN');
    }
    let caps = (st.capabilities | SPEND_CAPS.EXTENDED_75) & 0xff;
    if (st.btcReturnScriptLen > 0) caps |= SPEND_CAPS.BTC_RETURN_SET;
    else caps &= ~SPEND_CAPS.BTC_RETURN_SET;
    out[71] = caps;
    out[72] = st.deviceMode;
    out[73] = st.pinFailCount;
    out[74] = st.btcReturnScriptLen;
  }
  return out;
}

export function decodeSpendingStatusV2(raw: Uint8Array): SpendingStatusV2 {
  if (raw.length !== 71 && raw.length !== 72 && raw.length !== 75) throw new Error('SPENDING_STATUS');
  if (raw[0] !== HW_V2_OPCODES.SPEND_STATUS || raw[1] > 1 || raw[62] > 1) throw new Error('SPENDING_STATUS');
  const primaryZero = isAllZero(raw.subarray(2, 22));
  if (raw.length !== 75 && primaryZero) throw new Error('SPENDING_STATUS');
  const evmReturnSet = raw[1] === 1;
  if (evmReturnSet === isAllZero(raw.subarray(22, 42))) throw new Error('SPENDING_STATUS');
  const view = dv(raw);
  let capabilities = 0;
  let deviceMode: DeviceMode = DEVICE_MODE.FACTORY;
  let pinFailCount = 0;
  let btcReturnScriptLen = 0;

  if (raw.length === 72) {
    if (raw[71] !== SPEND_CAPS.SEND) throw new Error('SPENDING_STATUS');
    capabilities = raw[71];
  } else if (raw.length === 75) {
    if ((raw[71] & SPEND_CAPS.EXTENDED_75) === 0) throw new Error('SPENDING_STATUS');
    if (raw[72] > 2 || raw[73] > PIN_MAX_FAILURES) throw new Error('SPENDING_STATUS');
    if (raw[74] !== 0 && raw[74] !== 22 && raw[74] !== 34) throw new Error('SPENDING_STATUS');
    const capBtc = (raw[71] & SPEND_CAPS.BTC_RETURN_SET) !== 0;
    if (capBtc !== (raw[74] > 0)) throw new Error('SPENDING_STATUS');
    if (raw[72] !== DEVICE_MODE.FACTORY && primaryZero) throw new Error('SPENDING_STATUS');
    capabilities = raw[71];
    deviceMode = raw[72] as DeviceMode;
    pinFailCount = raw[73];
    btcReturnScriptLen = raw[74];
  }

  return {
    evmReturnSet,
    primaryAccount: bytesToHex(raw.subarray(2, 22), true),
    evmReturnAddress: bytesToHex(raw.subarray(22, 42), true),
    perPayment: view.getBigUint64(42),
    daily: view.getBigUint64(50),
    pinWait: view.getUint32(58),
    orderOpen: raw[62] === 1,
    leftToday: view.getBigUint64(63),
    capabilities,
    deviceMode,
    pinFailCount,
    btcReturnScriptLen,
  };
}

/* ---- 0x87 Multi-Account EIP-3009 Return V2 ---- */

export interface ReturnV2Request {
  chainCode: 1 | 2;
  accountIndex: number;
  chainId: bigint;
  tokenContract: string;
  toAddress: string;
  amount: bigint;
  validAfter: bigint;
  validBefore: bigint;
  nonce: Uint8Array;
  tokenName: string;
  tokenVersion: string;
}

export function encodeReturnV2Request(req: ReturnV2Request): Uint8Array {
  if (req.chainCode !== 1 && req.chainCode !== 2) throw new Error('RETURN_V2_CHAIN');
  if (!Number.isInteger(req.accountIndex) || req.accountIndex < 0 || req.accountIndex >= MAX_ACCOUNTS_PER_CHAIN) {
    throw new Error('RETURN_V2_CHAIN_MISMATCH');
  }
  if (req.chainId !== CHAIN_SPECS[req.chainCode].chainId) throw new Error('RETURN_V2_CHAIN_MISMATCH');
  const nameBytes = utf8Encode(req.tokenName);
  const verBytes = utf8Encode(req.tokenVersion);
  if (!isValidTokenLabel(req.tokenName, 64) || !isValidTokenLabel(req.tokenVersion, 16)) {
    throw new Error('RETURN_V2_DOMAIN');
  }
  const token = hexToBytes(req.tokenContract);
  const to = hexToBytes(req.toAddress);
  if (token.length !== 20 || to.length !== 20 || req.nonce.length !== 32) throw new Error('RETURN_V2_SHAPE');
  if (isAllZero(token) || isAllZero(to) || req.amount <= 0n || req.validBefore <= req.validAfter || isAllZero(req.nonce)) {
    throw new Error('RETURN_V2_BOUNDS');
  }
  const out = new Uint8Array(RETURN_V2_HEADER_SIZE + nameBytes.length + verBytes.length);
  const view = dv(out);
  out[0] = HW_V2_OPCODES.RETURN_V2;
  out[1] = req.chainCode;
  view.setUint32(2, req.accountIndex);
  view.setBigUint64(6, req.chainId);
  out.set(token, 14);
  out.set(to, 34);
  out.set(bigToBytes(req.amount, 32), 54);
  view.setBigUint64(86, req.validAfter);
  view.setBigUint64(94, req.validBefore);
  out.set(req.nonce, 102);
  out[134] = nameBytes.length;
  out[135] = verBytes.length;
  out.set(nameBytes, 136);
  out.set(verBytes, 136 + nameBytes.length);
  return out;
}

export function decodeReturnV2Request(raw: Uint8Array): ReturnV2Request {
  if (raw.length < RETURN_V2_HEADER_SIZE || raw[0] !== HW_V2_OPCODES.RETURN_V2) {
    throw new Error('RETURN_V2_MALFORMED');
  }
  const chainCode = raw[1];
  if (chainCode !== 1 && chainCode !== 2) throw new Error('RETURN_V2_CHAIN');
  const view = dv(raw);
  const accountIndex = view.getUint32(2);
  const chainId = view.getBigUint64(6);
  if (accountIndex >= MAX_ACCOUNTS_PER_CHAIN || chainId !== CHAIN_SPECS[chainCode].chainId) {
    throw new Error('RETURN_V2_CHAIN_MISMATCH');
  }
  const nameLen = raw[134];
  const verLen = raw[135];
  if (nameLen < 1 || nameLen > 64 || verLen < 1 || verLen > 16 || raw.length !== RETURN_V2_HEADER_SIZE + nameLen + verLen) {
    throw new Error('RETURN_V2_LEN');
  }
  const token = raw.subarray(14, 34);
  const to = raw.subarray(34, 54);
  const amountBytes = raw.subarray(54, 86);
  const validAfter = view.getBigUint64(86);
  const validBefore = view.getBigUint64(94);
  const nonce = raw.slice(102, 134);
  const tokenName = utf8Decode(raw.subarray(136, 136 + nameLen));
  const tokenVersion = utf8Decode(raw.subarray(136 + nameLen));
  if (
    isAllZero(token) ||
    isAllZero(to) ||
    isAllZero(amountBytes) ||
    isAllZero(nonce) ||
    validBefore <= validAfter ||
    !isValidTokenLabel(tokenName, 64) ||
    !isValidTokenLabel(tokenVersion, 16)
  ) {
    throw new Error('RETURN_V2_INVALID');
  }
  return {
    chainCode,
    accountIndex,
    chainId,
    tokenContract: bytesToHex(token, true),
    toAddress: bytesToHex(to, true),
    amount: bytesToBig(amountBytes),
    validAfter,
    validBefore,
    nonce,
    tokenName,
    tokenVersion,
  };
}

export function encodeReturnV2Reply(status: number, signature65: Uint8Array): Uint8Array {
  if (signature65.length !== 65) throw new Error('RETURN_V2_SIG');
  const out = new Uint8Array(RETURN_V2_REPLY_SIZE);
  out[0] = HW_V2_OPCODES.RETURN_V2;
  out[1] = status & 0xff;
  out.set(signature65, 2);
  return out;
}

export function decodeReturnV2Reply(raw: Uint8Array): {status: number; signature: Uint8Array} {
  if (raw.length !== RETURN_V2_REPLY_SIZE || raw[0] !== HW_V2_OPCODES.RETURN_V2) {
    throw new Error('RETURN_V2_REPLY');
  }
  return {status: raw[1], signature: raw.slice(2, 67)};
}

/* ---- 0x88 EVM EIP-1559 Return ---- */

export interface ReturnEvmRequest {
  chainCode: 1 | 2;
  accountIndex: number;
  unsignedEip1559Rlp: Uint8Array;
}

export function encodeReturnEvmRequest(req: ReturnEvmRequest): Uint8Array {
  if (req.chainCode !== 1 && req.chainCode !== 2) throw new Error('RETURN_EVM_CHAIN');
  if (!Number.isInteger(req.accountIndex) || req.accountIndex < 0 || req.accountIndex >= MAX_ACCOUNTS_PER_CHAIN) {
    throw new Error('RETURN_EVM_BOUNDS');
  }
  if (req.unsignedEip1559Rlp.length < 2 || req.unsignedEip1559Rlp.length > 256) {
    throw new Error('RETURN_EVM_LEN');
  }
  const out = new Uint8Array(8 + req.unsignedEip1559Rlp.length);
  const view = dv(out);
  out[0] = HW_V2_OPCODES.RETURN_EVM;
  out[1] = req.chainCode;
  view.setUint32(2, req.accountIndex);
  view.setUint16(6, req.unsignedEip1559Rlp.length);
  out.set(req.unsignedEip1559Rlp, 8);
  return out;
}

export function decodeReturnEvmRequest(raw: Uint8Array): ReturnEvmRequest {
  if (raw.length < 8 || raw[0] !== HW_V2_OPCODES.RETURN_EVM) throw new Error('RETURN_EVM_MALFORMED');
  const chainCode = raw[1];
  if (chainCode !== 1 && chainCode !== 2) throw new Error('RETURN_EVM_CHAIN');
  const view = dv(raw);
  const accountIndex = view.getUint32(2);
  const rlpLen = view.getUint16(6);
  if (accountIndex >= MAX_ACCOUNTS_PER_CHAIN || rlpLen === 0 || rlpLen > 256 || raw.length !== 8 + rlpLen) {
    throw new Error('RETURN_EVM_BOUNDS');
  }
  return {chainCode, accountIndex, unsignedEip1559Rlp: raw.slice(8)};
}

export function encodeReturnEvmReply(signedTx: Uint8Array): Uint8Array {
  if (signedTx.length === 0 || signedTx.length > 324) throw new Error('RETURN_EVM_SIGNED_LEN');
  const out = new Uint8Array(3 + signedTx.length);
  out[0] = HW_V2_OPCODES.RETURN_EVM;
  dv(out).setUint16(1, signedTx.length);
  out.set(signedTx, 3);
  return out;
}

export function decodeReturnEvmReply(raw: Uint8Array): Uint8Array {
  if (raw.length < 4 || raw[0] !== HW_V2_OPCODES.RETURN_EVM) throw new Error('RETURN_EVM_REPLY');
  const len = dv(raw).getUint16(1);
  if (len === 0 || len > 324 || raw.length !== 3 + len) throw new Error('RETURN_EVM_REPLY');
  return raw.slice(3);
}

/* ---- 0x8b BTC Return Script Registration ---- */

export interface SetBtcReturnRequest {
  action: 0 | 1;
  script: Uint8Array;
}

export function encodeSetBtcReturnRequest(action: 0 | 1, script?: Uint8Array): Uint8Array {
  if (action === 0) return Uint8Array.of(HW_V2_OPCODES.SET_BTC_RETURN, 0, 0);
  if (!script || !isValidBtcReturnScript(script)) throw new Error('BTC_RETURN_SCRIPT_INVALID');
  return concat(Uint8Array.of(HW_V2_OPCODES.SET_BTC_RETURN, 1, script.length), script);
}

export function decodeSetBtcReturnRequest(raw: Uint8Array): SetBtcReturnRequest {
  if (raw.length < 3 || raw[0] !== HW_V2_OPCODES.SET_BTC_RETURN) throw new Error('BTC_RETURN_REQ');
  const action = raw[1];
  const scriptLen = raw[2];
  if (action === 0) {
    if (scriptLen !== 0 || raw.length !== 3) throw new Error('BTC_RETURN_QUERY');
    return {action: 0, script: new Uint8Array(0)};
  }
  if (action === 1) {
    const script = raw.slice(3);
    if (script.length !== scriptLen || !isValidBtcReturnScript(script)) throw new Error('BTC_RETURN_SCRIPT');
    return {action: 1, script};
  }
  throw new Error('BTC_RETURN_ACTION');
}

export function encodeSetBtcReturnReply(isSet: boolean, script: Uint8Array): Uint8Array {
  if (!isSet) return Uint8Array.of(HW_V2_OPCODES.SET_BTC_RETURN, 0, 0);
  if (!isValidBtcReturnScript(script)) throw new Error('BTC_RETURN_SCRIPT');
  return concat(Uint8Array.of(HW_V2_OPCODES.SET_BTC_RETURN, 1, script.length), script);
}

export function decodeSetBtcReturnReply(raw: Uint8Array): {isSet: boolean; script: Uint8Array} {
  if (raw.length < 3 || raw[0] !== HW_V2_OPCODES.SET_BTC_RETURN || raw[1] > 1) throw new Error('BTC_RETURN_REPLY');
  const isSet = raw[1] === 1;
  const len = raw[2];
  if (!isSet) {
    if (len !== 0 || raw.length !== 3) throw new Error('BTC_RETURN_REPLY');
    return {isSet: false, script: new Uint8Array(0)};
  }
  const script = raw.slice(3);
  if (script.length !== len || !isValidBtcReturnScript(script)) throw new Error('BTC_RETURN_REPLY');
  return {isSet: true, script};
}

/* ---- 0x89 BTC PSBT Return ---- */

export interface ReturnBtcRequest {
  chainCode: 3;
  accountIndex: number;
  psbt: Uint8Array;
}

export function encodeReturnBtcRequest(accountIndex: number, psbt: Uint8Array): Uint8Array {
  if (
    !Number.isInteger(accountIndex) ||
    accountIndex < 0 ||
    accountIndex >= MAX_ACCOUNTS_PER_CHAIN ||
    psbt.length === 0 ||
    psbt.length > RETURN_BTC_PSBT_MAX
  ) {
    throw new Error('RETURN_BTC_BOUNDS');
  }
  const out = new Uint8Array(8 + psbt.length);
  const view = dv(out);
  out[0] = HW_V2_OPCODES.RETURN_BTC;
  out[1] = CHAIN_CODE.BITCOIN_TESTNET;
  view.setUint32(2, accountIndex);
  view.setUint16(6, psbt.length);
  out.set(psbt, 8);
  return out;
}

export function decodeReturnBtcRequest(raw: Uint8Array): ReturnBtcRequest {
  if (raw.length < 8 || raw[0] !== HW_V2_OPCODES.RETURN_BTC || raw[1] !== CHAIN_CODE.BITCOIN_TESTNET) {
    throw new Error('RETURN_BTC_MALFORMED');
  }
  const view = dv(raw);
  const accountIndex = view.getUint32(2);
  const psbtLen = view.getUint16(6);
  if (accountIndex >= MAX_ACCOUNTS_PER_CHAIN || psbtLen === 0 || psbtLen > RETURN_BTC_PSBT_MAX || raw.length !== 8 + psbtLen) {
    throw new Error('RETURN_BTC_BOUNDS');
  }
  return {chainCode: 3, accountIndex, psbt: raw.slice(8)};
}

export function encodeReturnBtcReply(signedSegWitTx: Uint8Array): Uint8Array {
  if (signedSegWitTx.length === 0 || signedSegWitTx.length > 800) throw new Error('RETURN_BTC_SIGNED_LEN');
  const out = new Uint8Array(3 + signedSegWitTx.length);
  out[0] = HW_V2_OPCODES.RETURN_BTC;
  dv(out).setUint16(1, signedSegWitTx.length);
  out.set(signedSegWitTx, 3);
  return out;
}

export function decodeReturnBtcReply(raw: Uint8Array): Uint8Array {
  if (raw.length < 4 || raw[0] !== HW_V2_OPCODES.RETURN_BTC) throw new Error('RETURN_BTC_REPLY');
  const len = dv(raw).getUint16(1);
  if (len === 0 || len > 800 || raw.length !== 3 + len) throw new Error('RETURN_BTC_REPLY');
  return raw.slice(3);
}

/* ---- 0x8c 24-Byte Fixed Hardware Telemetry ---- */

export interface HwTelemetrySnapshot {
  deviceMode: DeviceMode;
  swRawMask: number;
  swDebouncedMask: number;
  swChordMask: number;
  lastHoldMs: number;
  ledActiveMask: number;
  ledPatternId: LedPatternId;
  situationId: number;
  pinFailCount: number;
  pinLockedState: PinLockedState;
  pinWaitRemSec: number;
  bleEpoch: number;
  progressPct: number;
  uptimeMs: bigint;
}

export function encodeTelemetryRequest(subOp: TelemetrySubOp): Uint8Array {
  return Uint8Array.of(HW_V2_OPCODES.HW_TELEMETRY, subOp);
}

export function decodeTelemetryRequest(raw: Uint8Array): TelemetrySubOp {
  if (raw.length !== 2 || raw[0] !== HW_V2_OPCODES.HW_TELEMETRY || raw[1] > 2) {
    throw new Error('TELEMETRY_REQ');
  }
  return raw[1] as TelemetrySubOp;
}

export function encodeTelemetryFrame(t: HwTelemetrySnapshot): Uint8Array {
  if (
    t.deviceMode > 2 ||
    (t.swRawMask & ~0x0f) !== 0 ||
    (t.swDebouncedMask & ~0x0f) !== 0 ||
    (t.swChordMask & ~0x0f) !== 0 ||
    (t.ledActiveMask & ~0x0f) !== 0 ||
    t.ledPatternId > 18 ||
    t.pinFailCount < 0 ||
    t.pinFailCount > PIN_MAX_FAILURES ||
    t.pinLockedState > 3 ||
    t.progressPct < 0 ||
    t.progressPct > 100
  ) {
    throw new Error('TELEMETRY_BOUNDS');
  }
  const out = new Uint8Array(TELEMETRY_FRAME_SIZE);
  const view = dv(out);
  out[0] = HW_V2_OPCODES.HW_TELEMETRY;
  out[1] = t.deviceMode;
  out[2] = t.swRawMask & 0x0f;
  out[3] = t.swDebouncedMask & 0x0f;
  out[4] = t.swChordMask & 0x0f;
  view.setUint16(5, Math.min(0xffff, Math.max(0, t.lastHoldMs)));
  out[7] = t.ledActiveMask & 0x0f;
  out[8] = t.ledPatternId;
  out[9] = t.situationId & 0xff;
  out[10] = t.pinFailCount;
  out[11] = t.pinLockedState;
  view.setUint16(12, Math.min(0xffff, Math.max(0, t.pinWaitRemSec)));
  out[14] = t.bleEpoch & 0xff;
  out[15] = t.progressPct;
  view.setBigUint64(16, t.uptimeMs);
  return out;
}

export function decodeTelemetryFrame(raw: Uint8Array): HwTelemetrySnapshot {
  if (raw.length !== TELEMETRY_FRAME_SIZE || raw[0] !== HW_V2_OPCODES.HW_TELEMETRY) {
    throw new Error('TELEMETRY_FRAME');
  }
  if (
    raw[1] > 2 ||
    (raw[2] & ~0x0f) !== 0 ||
    (raw[3] & ~0x0f) !== 0 ||
    (raw[4] & ~0x0f) !== 0 ||
    (raw[7] & ~0x0f) !== 0 ||
    raw[8] > 18 ||
    raw[10] > PIN_MAX_FAILURES ||
    raw[11] > 3 ||
    raw[15] > 100
  ) {
    throw new Error('TELEMETRY_BOUNDS');
  }
  const view = dv(raw);
  return {
    deviceMode: raw[1] as DeviceMode,
    swRawMask: raw[2],
    swDebouncedMask: raw[3],
    swChordMask: raw[4],
    lastHoldMs: view.getUint16(5),
    ledActiveMask: raw[7],
    ledPatternId: raw[8] as LedPatternId,
    situationId: raw[9],
    pinFailCount: raw[10],
    pinLockedState: raw[11] as PinLockedState,
    pinWaitRemSec: view.getUint16(12),
    bleEpoch: raw[14],
    progressPct: raw[15],
    uptimeMs: view.getBigUint64(16),
  };
}

/* ---- 0x8d Mode Lifecycle & Wipe Attestation ---- */

export interface ModeAttestation {
  subOp: ModeSubOp;
  deviceMode: DeviceMode;
  zeroizedFlag: boolean;
  hwUid: Uint8Array;
  prevSeedDigest: Uint8Array;
  rentalGen: bigint;
  fwVersion: number;
  signature: Uint8Array;
}

export function modeRentalStatement(hwUid: Uint8Array, rentalGen: bigint): Uint8Array {
  if (hwUid.length !== 16 || rentalGen <= 0n) throw new Error('MODE_RENTAL_STMT');
  const out = new Uint8Array(48);
  out.set(utf8Encode('NU54 rental prov v2'), 0);
  out.set(hwUid, 24);
  dv(out).setBigUint64(40, rentalGen);
  return out;
}

export function modeWipeStatement(hwUid: Uint8Array, rentalGen: bigint, wipeNonce: Uint8Array): Uint8Array {
  if (hwUid.length !== 16 || wipeNonce.length !== 32 || isAllZero(wipeNonce)) throw new Error('MODE_WIPE_STMT');
  const out = new Uint8Array(80);
  out.set(utf8Encode('NU54 factory wipe v2'), 0);
  out.set(hwUid, 24);
  dv(out).setBigUint64(40, rentalGen);
  out.set(wipeNonce, 48);
  return out;
}

/** Challenge hash for 0x8d subOp=3 (ENTER_RENTAL_PROVISION): SHA-256("NU54 rental chal v2" || be64(rentalGen) || operatorPub32). */
export function modeRentalChallengeHash(rentalGen: bigint, operatorPub32: Uint8Array): Uint8Array {
  if (rentalGen <= 0n || operatorPub32.length !== 32 || isAllZero(operatorPub32)) {
    throw new Error('MODE_RENTAL_CHAL');
  }
  return sha256(concat(utf8Encode('NU54 rental chal v2'), bigToBytes(rentalGen, 8), operatorPub32));
}

/** Operator authorization digest for 0x8d subOp=4 (98B): SHA-256("NU54 wipe rental v1\0" || hwUid(16) || be64(rentalGen) || wipeNonce(32)). */
export function modeRentalWipeDigest(hwUid: Uint8Array, rentalGen: bigint, wipeNonce: Uint8Array): Uint8Array {
  if (hwUid.length !== 16 || wipeNonce.length !== 32 || isAllZero(wipeNonce)) {
    throw new Error('MODE_RENTAL_WIPE_DIGEST');
  }
  const domain = concat(utf8Encode('NU54 wipe rental v1'), Uint8Array.of(0));
  return sha256(concat(domain, hwUid, bigToBytes(rentalGen, 8), wipeNonce));
}

/**
 * Frozen Design v3.1 120-byte replay-safe 0x8d attestation preimage:
 * domain[24] ("NU54 mode attest v2\0\0\0\0\0") || challengeHash[32] || body[64].
 */
export function modeAttestationPreimage(body64: Uint8Array, challengeHash32: Uint8Array): Uint8Array {
  if (body64.length !== MODE_ATTESTATION_BODY_SIZE) throw new Error('MODE_ATTEST_BODY');
  if (challengeHash32.length !== MODE_ATTESTATION_CHALLENGE_SIZE || isAllZero(challengeHash32)) {
    throw new Error('MODE_ATTEST_CHALLENGE');
  }
  const out = new Uint8Array(MODE_ATTESTATION_PREIMAGE_SIZE);
  out.set(utf8Encode('NU54 mode attest v2'), 0);
  out.set(challengeHash32, 24);
  out.set(body64, 56);
  return out;
}

/**
 * Verifies a 128-byte 0x8d mode attestation (raw or decoded) against the replay-bound 120-byte v2 preimage
 * using the hardware's Ed25519 identity public key (PSA slot 0x54b1). Fails closed on any malformed input.
 */
export function verifyModeAttestation(
  attestation: Uint8Array | ModeAttestation,
  challengeHash32: Uint8Array,
  deviceEd25519Pub32: Uint8Array,
): boolean {
  if (
    deviceEd25519Pub32.length !== 32 ||
    isAllZero(deviceEd25519Pub32) ||
    challengeHash32.length !== MODE_ATTESTATION_CHALLENGE_SIZE ||
    isAllZero(challengeHash32)
  ) {
    return false;
  }
  try {
    const body64 =
      attestation instanceof Uint8Array
        ? (() => {
            decodeModeAttestation(attestation);
            return attestation.subarray(0, MODE_ATTESTATION_BODY_SIZE);
          })()
        : encodeModeAttestationBody(attestation);
    const sig64 = attestation instanceof Uint8Array ? attestation.subarray(MODE_ATTESTATION_BODY_SIZE, MODE_ATTESTATION_SIZE) : attestation.signature;
    if (sig64.length !== 64) return false;
    const preimage = modeAttestationPreimage(body64, challengeHash32);
    return ed25519.verify(sig64, preimage, deviceEd25519Pub32);
  } catch {
    return false;
  }
}

/**
 * Encodes 0x8d subOp=4 (ZEROIZE_FACTORY_RESET) request:
 * - PERSONAL owner reset (34B): `[0x8d, 0x04, wipeNonce(32)]`
 * - RENTAL operator-authorized reset (98B): `[0x8d, 0x04, wipeNonce(32), opSig(64)]`
 */
export function encodeZeroizeFactoryResetRequest(wipeNonce32: Uint8Array, operatorSig64?: Uint8Array): Uint8Array {
  if (wipeNonce32.length !== 32 || isAllZero(wipeNonce32)) {
    throw new Error('MODE_ZEROIZE_NONCE');
  }
  if (operatorSig64 === undefined) {
    return encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, wipeNonce32);
  }
  if (operatorSig64.length !== 64) {
    throw new Error('MODE_ZEROIZE_SIG');
  }
  return encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, concat(wipeNonce32, operatorSig64));
}

export function decodeZeroizeFactoryResetRequest(raw: Uint8Array): {
  wipeNonce: Uint8Array;
  operatorSig?: Uint8Array;
  hasOpSig: boolean;
} {
  if (
    (raw.length !== MODE_ZEROIZE_OWNER_REQ_SIZE && raw.length !== MODE_ZEROIZE_RENTAL_REQ_SIZE) ||
    raw[0] !== HW_V2_OPCODES.MODE_LIFECYCLE ||
    raw[1] !== MODE_SUBOP.ZEROIZE_FACTORY_RESET
  ) {
    throw new Error('MODE_ZEROIZE_REQ');
  }
  const wipeNonce = raw.slice(2, 34);
  if (isAllZero(wipeNonce)) throw new Error('MODE_ZEROIZE_NONCE');
  if (raw.length === MODE_ZEROIZE_RENTAL_REQ_SIZE) {
    return {wipeNonce, operatorSig: raw.slice(34, 98), hasOpSig: true};
  }
  return {wipeNonce, hasOpSig: false};
}

export function encodeModeAttestationBody(att: Omit<ModeAttestation, 'signature'>): Uint8Array {
  if (att.hwUid.length !== 16 || att.prevSeedDigest.length !== 32) throw new Error('MODE_ATTEST_SHAPE');
  const out = new Uint8Array(MODE_ATTESTATION_BODY_SIZE);
  const view = dv(out);
  out[0] = HW_V2_OPCODES.MODE_LIFECYCLE;
  out[1] = att.subOp;
  out[2] = att.deviceMode;
  out[3] = att.zeroizedFlag ? 1 : 0;
  out.set(att.hwUid, 4);
  out.set(att.prevSeedDigest, 20);
  view.setBigUint64(52, att.rentalGen);
  view.setUint32(60, att.fwVersion >>> 0);
  return out;
}

export function decodeModeAttestation(raw: Uint8Array): ModeAttestation {
  if (
    raw.length !== MODE_ATTESTATION_SIZE ||
    raw[0] !== HW_V2_OPCODES.MODE_LIFECYCLE ||
    raw[1] < 1 ||
    raw[1] > 4 ||
    raw[2] > 2 ||
    raw[3] > 1
  ) {
    throw new Error('MODE_ATTESTATION');
  }
  const view = dv(raw);
  return {
    subOp: raw[1] as ModeSubOp,
    deviceMode: raw[2] as DeviceMode,
    zeroizedFlag: raw[3] === 1,
    hwUid: raw.slice(4, 20),
    prevSeedDigest: raw.slice(20, 52),
    rentalGen: view.getBigUint64(52),
    fwVersion: view.getUint32(60),
    signature: raw.slice(64, 128),
  };
}

export function encodeModeLifecycleRequest(subOp: ModeSubOp, payload?: Uint8Array): Uint8Array {
  const extra = payload ?? new Uint8Array(0);
  return concat(Uint8Array.of(HW_V2_OPCODES.MODE_LIFECYCLE, subOp), extra);
}

/* ---- Human-Readable Descriptions for Digital Twin UI ---- */

export type LedPatternDescription = {
  name: string;
  ko: string;
  en: string;
};

export const LED_PATTERN_DESCRIPTIONS: Readonly<Record<LedPatternId, LedPatternDescription>> = {
  [LED_PATTERN_ID.OFF]: {name: 'OFF', ko: '대기 (꺼짐)', en: 'Idle (Off)'},
  [LED_PATTERN_ID.P_MODE]: {name: 'P_MODE', ko: '연결 창 열림 (2초 간격 짧은 점멸)', en: 'Connection window open (brief pulse every 2 s)'},
  [LED_PATTERN_ID.P_PAIRING]: {name: 'P_PAIRING', ko: '페어링 대기 (2회 점멸 반복)', en: 'Pairing mode (double blink)'},
  [LED_PATTERN_ID.P_LOCATE]: {name: 'P_LOCATE', ko: '기기 찾기 점멸', en: 'Locate board blinking'},
  [LED_PATTERN_ID.P_BONDED]: {name: 'P_BONDED', ko: '연결 완료 (1초 점등)', en: 'Bonded (1 s solid)'},
  [LED_PATTERN_ID.P_WAITING]: {name: 'P_WAITING', ko: '승인 대기 (빠르게 깜박임)', en: 'Waiting for approval (fast blink)'},
  [LED_PATTERN_ID.P_SIGNED]: {name: 'P_SIGNED', ko: '서명 완료 (느리게 깜박임)', en: 'Signed (slow blink)'},
  [LED_PATTERN_ID.P_APPROVED]: {name: 'P_APPROVED', ko: '승인 완료 (2초 점등)', en: 'Approved (2 s solid)'},
  [LED_PATTERN_ID.P_FAILED]: {name: 'P_FAILED', ko: '거절 또는 실패 (짧게 3회)', en: 'Declined or failed (3 short flashes)'},
  [LED_PATTERN_ID.P_PIN_START]: {name: 'P_PIN_START', ko: 'PIN 입력 시작 (길게 2회)', en: 'PIN entry started (2 long flashes)'},
  [LED_PATTERN_ID.P_PIN_TAP]: {name: 'P_PIN_TAP', ko: 'PIN 숫자 올림 (짧게 1회)', en: 'PIN digit incremented (short flash)'},
  [LED_PATTERN_ID.P_PIN_KEEP]: {name: 'P_PIN_KEEP', ko: 'PIN 자리 확정 (0.5초 점등)', en: 'PIN digit confirmed (0.5 s flash)'},
  [LED_PATTERN_ID.P_PIN_CLEAR]: {name: 'P_PIN_CLEAR', ko: 'PIN 처음부터 재입력', en: 'PIN cleared to start over'},
  [LED_PATTERN_ID.P_PRESSED]: {name: 'P_PRESSED', ko: '버튼 누름 접수 (0.6초)', en: 'Button press accepted (0.6 s)'},
  [LED_PATTERN_ID.P_LOCKED]: {name: 'P_LOCKED', ko: 'PIN 입력 대기 중 (짧게 5회)', en: 'PIN backoff active (5 short flashes)'},
  [LED_PATTERN_ID.P_PIN_LOCKED]: {name: 'P_PIN_LOCKED', ko: 'PIN 영구 잠금 · 반납 전용', en: 'PIN locked · Return-only mode'},
  [LED_PATTERN_ID.P_RESET_ARMED]: {name: 'P_RESET_ARMED', ko: '초기화 확인 대기 (아주 빠르게)', en: 'Factory reset armed (rapid blink)'},
  [LED_PATTERN_ID.P_RESET_DONE]: {name: 'P_RESET_DONE', ko: '초기화 완료 (1.5초 2회)', en: 'Factory reset complete (2 long flashes)'},
  [LED_PATTERN_ID.P_PIN_CHASE]: {name: 'P_PIN_CHASE', ko: 'PIN 입력 중 (LED 순차 점등)', en: 'Entering PIN (LED chase)'},
};

export function describeDeviceMode(mode: DeviceMode, lang: 'ko' | 'en' = 'ko'): string {
  if (mode === DEVICE_MODE.RENTAL) return lang === 'ko' ? '대여 모드 (Rental)' : 'Rental mode';
  if (mode === DEVICE_MODE.PERSONAL) return lang === 'ko' ? '개인 모드 (Personal)' : 'Personal mode';
  return lang === 'ko' ? '공장 초기 상태 (Factory)' : 'Factory idle';
}

export function describeLedPattern(patternId: LedPatternId, lang: 'ko' | 'en' = 'ko'): LedPatternDescription & {text: string} {
  const entry = LED_PATTERN_DESCRIPTIONS[patternId] ?? LED_PATTERN_DESCRIPTIONS[LED_PATTERN_ID.OFF];
  return {...entry, text: lang === 'ko' ? entry.ko : entry.en};
}

export function describeNextSwAction(telemetry: HwTelemetrySnapshot, lang: 'ko' | 'en' = 'ko'): string {
  if (telemetry.pinLockedState === PIN_LOCKED_STATE.LOCKED) {
    return lang === 'ko'
      ? 'PIN이 잠겼습니다. PIN 없이 SW1만 짧게 눌러 등록된 반납 주소로 잔액을 회수할 수 있습니다.'
      : 'PIN is locked. Press SW1 alone (no PIN) to safely sweep remaining funds to your registered return address.';
  }
  if (telemetry.pinLockedState === PIN_LOCKED_STATE.LOCKED_RETURNED) {
    return lang === 'ko'
      ? '잔액 반납이 완료되었습니다. SW2+SW3을 함께 3초 길게 누른 뒤 SW1로 초기화할 수 있습니다.'
      : 'Return completed. Hold SW2+SW3 together for 3 s, then confirm with SW1 to reset.';
  }
  if (telemetry.pinLockedState === PIN_LOCKED_STATE.WAIT) {
    return lang === 'ko'
      ? `PIN 대기 시간(${telemetry.pinWaitRemSec}초)이 끝난 뒤 다시 시도하세요.`
      : `Wait ${telemetry.pinWaitRemSec}s for PIN backoff to clear before retrying.`;
  }
  if (telemetry.ledPatternId === LED_PATTERN_ID.P_WAITING) {
    return lang === 'ko'
      ? '금액과 주소를 확인한 뒤 승인하려면 SW1, 거절하려면 SW2를 짧게 누르세요.'
      : 'Verify amount and recipient, then short-press SW1 to approve or SW2 to decline.';
  }
  if (
    telemetry.ledPatternId === LED_PATTERN_ID.P_PIN_START ||
    telemetry.ledPatternId === LED_PATTERN_ID.P_PIN_CHASE ||
    telemetry.ledPatternId === LED_PATTERN_ID.P_PIN_TAP ||
    telemetry.ledPatternId === LED_PATTERN_ID.P_PIN_KEEP
  ) {
    return lang === 'ko'
      ? 'SW1로 숫자를 올리고, SW3으로 자릿수를 확정하며, SW2로 처음부터 다시 입력합니다.'
      : 'Tap SW1 to raise digit, SW3 to confirm digit, or SW2 to restart PIN entry.';
  }
  if (telemetry.ledPatternId === LED_PATTERN_ID.P_RESET_ARMED) {
    return lang === 'ko'
      ? '초기화가 준비되었습니다. 계속하려면 SW1을 길게 누르고, 취소하려면 SW2를 누르세요.'
      : 'Factory reset armed. Hold SW1 to confirm zeroization, or press SW2 to cancel.';
  }
  if (telemetry.deviceMode === DEVICE_MODE.FACTORY) {
    return lang === 'ko'
      ? '공장 초기 상태입니다. SW4를 길게 눌러 연결 창을 열고 대여 또는 개인 설정을 시작하세요.'
      : 'Factory state. Hold SW4 to open the connection window and begin rental or personal setup.';
  }
  return lang === 'ko'
    ? '정상 대기 중입니다. 새 요청이 오면 LED가 안내하고 SW1(승인)·SW2(거절)로 조작합니다.'
    : 'Ready. When a request arrives, follow the LEDs and use SW1 (approve) or SW2 (decline).';
}

export function activeSwitchesFromMask(mask: number): ('SW1' | 'SW2' | 'SW3' | 'SW4')[] {
  const out: ('SW1' | 'SW2' | 'SW3' | 'SW4')[] = [];
  if (mask & SW_MASK.SW1) out.push('SW1');
  if (mask & SW_MASK.SW2) out.push('SW2');
  if (mask & SW_MASK.SW3) out.push('SW3');
  if (mask & SW_MASK.SW4) out.push('SW4');
  return out;
}

export function activeLedsFromMask(mask: number): ('LED1' | 'LED2' | 'LED3' | 'LED4')[] {
  const out: ('LED1' | 'LED2' | 'LED3' | 'LED4')[] = [];
  if (mask & LED_MASK.LED1) out.push('LED1');
  if (mask & LED_MASK.LED2) out.push('LED2');
  if (mask & LED_MASK.LED3) out.push('LED3');
  if (mask & LED_MASK.LED4) out.push('LED4');
  return out;
}
