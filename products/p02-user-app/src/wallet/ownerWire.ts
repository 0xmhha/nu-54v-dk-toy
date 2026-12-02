import {p256} from '@noble/curves/p256';
import {sha256} from '@noble/hashes/sha256';
import {accountProofDigest, bigToBytes, bytesToBig, bytesToHex, concat, equalBytes, hexToBytes, recoverSigner, toBase64} from '@nu54/protocol';
import {decodeSpendingStatusV2, HW_V2_OPCODES, SPEND_CAPS, type DeviceMode} from './hwV2Wire.ts';

export const OWNER_GATT = {
  service: '41ba05a0-e0dd-4fd7-901c-4c25d5010000',
  input: '41ba05a0-e0dd-4fd7-901c-4c25d5010001',
  output: '41ba05a0-e0dd-4fd7-901c-4c25d5010002',
} as const;

export type OwnerStatus = {
  /** `released`: a factory reset removed the owner; the board takes a new registration. */
  state: 'new' | 'active' | 'pending' | 'revoked' | 'released';
  generation: bigint;
  device: string;
  owner: string;
  root: number;
  profile: number;
  backedUp: boolean;
  /** Status byte 4 bit 1: the board holds no legacy BLE bond, so no previous phone keeps one. */
  legacyBondsClear?: boolean;
};

export type Enrollment = {
  version: 2;
  device: string;
  boardSPKI: string;
  ca: string;
  certificateChain: string[];
};

const fingerprint = /^[a-f0-9]{64}$/;
const certificate = /^[A-Za-z0-9+/]+={0,2}$/;

export type CommissioningPins = Pick<Enrollment, 'device' | 'boardSPKI'>;

export function readCommissioningQr(uri: string): CommissioningPins | undefined {
  const match = /^nu54:\/\/commissioning\/v1\/([a-f0-9]{64})\/([a-f0-9]{64})$/.exec(uri);
  if (!match || match[0] !== uri || /^0+$/.test(match[1]) || /^0+$/.test(match[2])) return undefined;
  return {device: match[1], boardSPKI: match[2]};
}

// The operator supplies public certificates; the independently displayed board
// fingerprint is entered separately before a session can authenticate.
export function importEnrollment(raw: string, independentDevice: string, independentPin: string): Enrollment {
  if (raw.length > 8000) throw new Error('PROFILE_INVALID');
  const item = JSON.parse(raw) as Enrollment;
  if (!item || Object.keys(item).sort().join() !== 'boardSPKI,ca,certificateChain,device,version' ||
      item.version !== 2 || !fingerprint.test(item.device) || !fingerprint.test(item.boardSPKI) ||
      !fingerprint.test(independentDevice) || !fingerprint.test(independentPin) ||
      item.device !== independentDevice || item.boardSPKI !== independentPin ||
      typeof item.ca !== 'string' || !Array.isArray(item.certificateChain) ||
      item.certificateChain.length < 1 || item.certificateChain.length > 4 ||
      [item.ca, ...item.certificateChain].some(value => typeof value !== 'string' || !certificate.test(value))) {
    throw new Error('PROFILE_NOT_AUTHENTICATED');
  }
  return item;
}

export function readStatus(payload: Uint8Array, device: string): OwnerStatus {
  const status = readStatusOf(payload);
  if (status.device !== device) throw new Error('OWNER_BINDING');
  return status;
}

/**
 * The status of a board the phone does not know yet: the device it names is whatever the board says. Only a session
 * whose TLS peer the operator's signed grant vouches for (readBoardDocument) may take that device as the board's.
 */
export function readStatusOf(payload: Uint8Array): OwnerStatus {
  const states = ['new', 'active', 'pending', 'revoked', 'released'] as const;
  if (payload.length !== 77 || payload[0] !== 3 || !states[payload[1]] || payload[4] > 3) throw new Error('OWNER_BINDING');
  return {
    state: states[payload[1]], root: payload[2], profile: payload[3], backedUp: payload[4] % 2===1, legacyBondsClear: payload[4] >= 2,
    generation: bytesToBig(payload.subarray(5,13)), device: bytesToHex(payload.subarray(13,45), false), owner: bytesToHex(payload.subarray(45), false),
  };
}

/**
 * The board's enrollment document (board op 0x86, board-held-enrollment.md 4.1): the operator's grant the board
 * stores, byte for byte. Reply: op, length (2, big-endian), the grant. The grant (firmware nu54_install.c
 * nu54_install_accept): magic "N54P"/"N54Q" (4), challenge (32), the board's TLS key (65), payer (20), time (8),
 * policy (355: revision, payer generation, not after, two versions, cap (8 each), payer role (1), addresses and keys),
 * the lengths of the CA and board certificates (2 each), the two certificates, and the authority's P-256 signature
 * R || S (64) over the SHA-256 of everything before it.
 */
export const boardDocumentOperation = 0x86;
const grantHeader = 4 + 32 + 65 + 20 + 8 + 355 + 4, grantMax = 1600, policyAt = 129;
export const spkiPrefix = hexToBytes('3059301306072a8648ce3d020106082a8648ce3d030107034200');

export type BoardDocument = {
  /** The authority key (uncompressed point, hex) that signed the grant. */
  authority: string;
  /** SHA-256 of the board's TLS public key (SPKI), the pin of every later session. */
  boardSPKI: string;
  /** The TLS CA certificate (DER) the board's certificate chains to. */
  ca: Uint8Array;
  board: Uint8Array;
  generation: bigint;
  notAfter: bigint;
};

/** Why a board's document was not taken. Each says which of the checks of board-held-enrollment.md 3.2 failed. */
export type BoardDocumentError = 'BOARD_DOCUMENT_AUTHORITY' | 'BOARD_DOCUMENT_SHAPE' | 'BOARD_DOCUMENT_SIGNATURE' |
  'BOARD_DOCUMENT_PROFILE' | 'BOARD_DOCUMENT_EXPIRED' | 'BOARD_DOCUMENT_BOARD' | 'BOARD_DOCUMENT_GENERATION';

const fail = (reason: BoardDocumentError): never => { throw new Error(reason); };

/**
 * Checks the document a board gave in a session the phone did not pin, in the order of board-held-enrollment.md 3.2:
 * one of the authority keys built into the app signed it; it is a commercial test network grant for an owner that has
 * not ended; the session's TLS peer is the board certificate inside it, byte for byte, and its key; and it belongs to
 * the board's generation now (no owner: the next generation, the one the coming owner gets; an owner: that one's).
 */
export function readBoardDocument(payload: Uint8Array, expected: {
  authorities: readonly string[]; peer: {leaf: Uint8Array; fingerprint: string}; status: OwnerStatus; now: bigint;
}): BoardDocument {
  const keys = expected.authorities.filter(key => /^04[0-9a-f]{128}$/.test(key));
  if (!keys.length || keys.length !== expected.authorities.length) fail('BOARD_DOCUMENT_AUTHORITY');
  if (payload.length < 3 || payload[0] !== boardDocumentOperation) fail('BOARD_DOCUMENT_SHAPE');
  const grant = payload.subarray(3);
  const length = (payload[1] << 8) | payload[2];
  if (length !== grant.length || length < grantHeader + 64 || length > grantMax) fail('BOARD_DOCUMENT_SHAPE');
  const caLength = (grant[grantHeader - 4] << 8) | grant[grantHeader - 3];
  const boardLength = (grant[grantHeader - 2] << 8) | grant[grantHeader - 1];
  if (!caLength || !boardLength || length !== grantHeader + caLength + boardLength + 64) fail('BOARD_DOCUMENT_SHAPE');
  const body = grant.subarray(0, length - 64), signature = grant.subarray(length - 64);
  const digest = sha256(body);
  const authority = keys.find(key => {
    try {
      return p256.verify(signature, digest, hexToBytes(key), {prehash: false, lowS: false, format: 'compact'});
    } catch {
      return false;
    }
  });
  if (!authority) fail('BOARD_DOCUMENT_SIGNATURE');
  const number = (at: number) => bytesToBig(grant.subarray(at, at + 8));
  const policy = policyAt;
  const generation = number(policy + 8), notAfter = number(policy + 16);
  // The owner's grant of the commercial test network; a renter's grant (role 2) or a pilot grant (N54P) is no owner's.
  if (String.fromCharCode(...grant.subarray(0, 4)) !== 'N54Q' || grant[policy + 48] !== 1) fail('BOARD_DOCUMENT_PROFILE');
  if (notAfter <= expected.now) fail('BOARD_DOCUMENT_EXPIRED');
  const identity = grant.subarray(36, 101);
  const ca = grant.slice(grantHeader, grantHeader + caLength), board = grant.slice(grantHeader + caLength, grantHeader + caLength + boardLength);
  const boardSPKI = bytesToHex(sha256(concat(spkiPrefix, identity)), false);
  if (identity[0] !== 4 || !equalBytes(board, expected.peer.leaf) || boardSPKI !== expected.peer.fingerprint) fail('BOARD_DOCUMENT_BOARD');
  // As the board takes a stored grant back (nu54_install_generation_current, device_install.c no_owner).
  const {state, generation: current} = expected.status;
  const noOwner = state === 'new' || state === 'revoked' || state === 'released' || current === 0n;
  if (state === 'pending' || generation !== (noOwner ? current + 1n : current)) fail('BOARD_DOCUMENT_GENERATION');
  return {authority: authority!, boardSPKI, ca, board, generation, notAfter};
}

/**
 * What the phone keeps of a board it checked (board-held-enrollment.md 3.2 step 6): the board's device from its
 * status in that session, its key and CA from the document, and the phone's own certificate.
 */
export function enrollmentFromDocument(document: BoardDocument, status: OwnerStatus, phoneCertificate: string): Enrollment {
  if (!fingerprint.test(status.device) || /^0+$/.test(status.device) || !certificate.test(phoneCertificate)) throw new Error('PROFILE_NOT_AUTHENTICATED');
  return {version: 2, device: status.device, boardSPKI: document.boardSPKI, ca: toBase64(document.ca), certificateChain: [phoneCertificate]};
}

export function ownerBegin(operation: 1 | 2 | 3 | 5, owner: string): Uint8Array {
  if (!fingerprint.test(owner) || owner === '0'.repeat(64)) throw new Error('OWNER_BINDING');
  return concat(Uint8Array.of(1, operation), hexToBytes(owner));
}

export function validateChallenge(payload: Uint8Array, expected: {
  operation: 1 | 2 | 3 | 5; device: string; owner: string; generation: bigint; id: Uint8Array; expires: bigint; now: bigint;
}): void {
  if (payload.length !== 130 || payload[0] !== 1 || payload[1] !== expected.operation ||
      bytesToHex(payload.subarray(2,34),false) !== expected.device ||
      !equalBytes(payload.subarray(34,42),bigToBytes(expected.generation,8)) ||
      bytesToHex(payload.subarray(42,74),false) !== expected.owner ||
      !payload.subarray(74,106).some(Boolean) || !equalBytes(payload.subarray(106,122),expected.id) ||
      bytesToBig(payload.subarray(122)) !== expected.expires || expected.expires <= expected.now) {
    throw new Error('OWNER_CHALLENGE');
  }
}

export function ownerProof(challenge: Uint8Array, key: Uint8Array, signature: Uint8Array): Uint8Array {
  if (challenge.length !== 130 || key.length !== 91 || signature.length < 64 || signature.length > 80) {
    throw new Error('OWNER_PROOF');
  }
  return concat(Uint8Array.of(2), challenge, Uint8Array.of(key.length), key, Uint8Array.of(signature.length), signature);
}


export function readOwnerAddress(payload: Uint8Array, device: string) {
  if (payload.length !== 97 || !payload.subarray(77).some(Boolean)) throw new Error('OWNER_ADDRESS_BINDING');
  return {status:readStatus(payload.subarray(0,77),device),address:bytesToHex(payload.subarray(77),true)};
}

/** Spending wallet status (board op 0x7f): what the board will sign for, without asking for a button. */
export type SpendingStatus = {
  account: string; returnAddress?: string; perPayment: bigint; daily: bigint; pinWait: number; orderOpen: boolean;
  /** Left of today's total; 0 also while the board has no trusted time. */
  leftToday: bigint;
  /** The firmware signs transfers to an address the owner chose. */
  sends: boolean;
  /** Present only on V2 extended 75-byte 0x7f replies (bit 7 = 0x80 set). */
  capabilities?: number;
  deviceMode?: DeviceMode;
  pinFailCount?: number;
  btcReturnScriptLen?: number;
  returnV2?: boolean;
  returnEvm?: boolean;
  returnBtc?: boolean;
  hwTelemetry?: boolean;
  modeLifecycle?: boolean;
  btcReturnSet?: boolean;
};
export const spendingStatusOperation = 0x7f;
export const accountProofOperation = 0x79;
export const setReturnOperation = 0x7a, returnOperation = 0x7b, resetOperation = 0x7c, resetNonceOperation = 0x7d, operatorResetOperation = 0x7e;
/** op, token(20), to(20), amount(8), validBefore(8), nonce(32). Boards without it never get one: see `sends`. */
export const sendOperation = 0x80;
/** op: SW1, the old PIN, then the new PIN twice on the board. The board refuses a weak new PIN (0000, 1234, 9876). */
export const pinChangeOperation = 0x8a;
/** V2 non-colliding opcodes (Design v3 Section 3.1; 0x86 and 0x8a remain reserved for document & PIN change). */
export const returnV2Operation = HW_V2_OPCODES.RETURN_V2;
export const returnEvmOperation = HW_V2_OPCODES.RETURN_EVM;
export const returnBtcOperation = HW_V2_OPCODES.RETURN_BTC;
export const setBtcReturnOperation = HW_V2_OPCODES.SET_BTC_RETURN;
export const hwTelemetryOperation = HW_V2_OPCODES.HW_TELEMETRY;
export const modeLifecycleOperation = HW_V2_OPCODES.MODE_LIFECYCLE;
/**
 * `pinWait` of a board whose PIN is locked for good after ten wrong PINs (firmware DEVICE_PIN_LOCKED), and of one
 * that has since signed the return (DEVICE_PIN_LOCKED_RETURNED). A locked board takes no PIN: it only sends what it
 * holds to its stored return address, on SW1 alone, and after that return its buttons reset it without the PIN.
 */
export const pinLocked = 0x7fffffff, pinLockedReturned = 0x7ffffffe;
export const pinIsLocked = (wait: number) => wait >= pinLockedReturned;

export function readSpendingStatus(payload: Uint8Array): SpendingStatus {
  // Legacy 71B and 72B (payload[71] === 1) preserve exact shape & strict validation; V2 extended 75B carries bitmask + mode.
  if (payload.length === 75) {
    const v2 = decodeSpendingStatusV2(payload);
    const caps = v2.capabilities;
    return {
      account: v2.primaryAccount,
      ...(v2.evmReturnSet ? {returnAddress: v2.evmReturnAddress} : {}),
      perPayment: v2.perPayment,
      daily: v2.daily,
      pinWait: v2.pinWait,
      orderOpen: v2.orderOpen,
      leftToday: v2.leftToday,
      sends: (caps & SPEND_CAPS.SEND) !== 0,
      capabilities: caps,
      deviceMode: v2.deviceMode,
      pinFailCount: v2.pinFailCount,
      btcReturnScriptLen: v2.btcReturnScriptLen,
      returnV2: (caps & SPEND_CAPS.RETURN_V2) !== 0,
      returnEvm: (caps & SPEND_CAPS.RETURN_EVM) !== 0,
      returnBtc: (caps & SPEND_CAPS.RETURN_BTC) !== 0,
      hwTelemetry: (caps & SPEND_CAPS.HW_TELEMETRY) !== 0,
      modeLifecycle: (caps & SPEND_CAPS.MODE_LIFECYCLE) !== 0,
      btcReturnSet: (caps & SPEND_CAPS.BTC_RETURN_SET) !== 0,
    };
  }
  if ((payload.length !== 71 && payload.length !== 72) || (payload.length === 72 && payload[71] !== 1) || payload[0] !== spendingStatusOperation || payload[1] > 1 || payload[62] > 1 ||
      !payload.subarray(2, 22).some(Boolean) || payload.subarray(22, 42).some(Boolean) !== (payload[1] === 1))
    throw new Error('SPENDING_STATUS');
  return {
    account: bytesToHex(payload.subarray(2, 22), true),
    ...(payload[1] ? {returnAddress: bytesToHex(payload.subarray(22, 42), true)} : {}),
    perPayment: bytesToBig(payload.subarray(42, 50)), daily: bytesToBig(payload.subarray(50, 58)),
    pinWait: Number(bytesToBig(payload.subarray(58, 62))), orderOpen: payload[62] === 1,
    leftToday: bytesToBig(payload.subarray(63, 71)), sends: payload[71] === 1,
  };
}

/** The board account signed this session's one-time value. The pinned TLS peer vouches for the board. */
export function readAccountProof(payload: Uint8Array, challenge: Uint8Array): {account: string; signature: string} {
  if (payload.length !== 150 || payload[0] !== accountProofOperation) throw new Error('ACCOUNT_PROOF');
  const account = bytesToHex(payload.subarray(1, 21), true);
  if (recoverSigner(accountProofDigest(account, challenge), payload.subarray(21, 86)) !== account) throw new Error('ACCOUNT_PROOF');
  return {account, signature: bytesToHex(payload.subarray(21, 86), false)};
}

/**
 * Accounts of the board's own BIP-39 seed (firmware nu54_spending.h and nu54_spend_accounts.h, spending-wallet-wire.md
 * 13). A board of earlier firmware, or one registered before it, ends the session on any of these.
 */
export const seedChainsOperation = 0x82, seedAccountAddOperation = 0x83, seedAccountsOperation = 0x84, seedAccountProofOperation = 0x85;
/** Chain codes of the firmware: 1 StableNet test network, 2 Base Sepolia, 3 Bitcoin test network. */
export type SeedChainCode = 1 | 2 | 3;
/** What the board says of one chain. The app checks it against its own table (seedAccounts.ts) before using it. */
export type SeedChainInfo = {
  code: number; kind: number; chainId: bigint; purpose: number; coin: number; account: number; active: number; most: number;
};
/** One account: chain code, index, compressed secp256k1 key, and the 20 bytes its address is made of. */
export type SeedEntry = {code: number; index: number; publicKey: Uint8Array; hash: Uint8Array};
export const seedEntrySize = 58;
const seedChainInfoSize = 24;

function readEntry(bytes: Uint8Array): SeedEntry {
  if (bytes.length !== seedEntrySize) throw new Error('SEED_ENTRY');
  return {code: bytes[0], index: Number(bytesToBig(bytes.subarray(1, 5))), publicKey: bytes.slice(5, 38), hash: bytes.slice(38, 58)};
}

/** 0x82: op, count, then per chain code, kind, chainId(8), purpose(4), coin(4), account(4), active(1), most(1). */
export function readSeedChains(payload: Uint8Array): SeedChainInfo[] {
  const count = payload[1];
  if (payload[0] !== seedChainsOperation || !count || payload.length !== 2 + count * seedChainInfoSize) throw new Error('SEED_CHAINS');
  const chains = Array.from({length: count}, (_, i) => {
    const at = payload.subarray(2 + i * seedChainInfoSize, 2 + (i + 1) * seedChainInfoSize);
    const word = (offset: number) => Number(bytesToBig(at.subarray(offset, offset + 4)));
    return {code: at[0], kind: at[1], chainId: bytesToBig(at.subarray(2, 10)), purpose: word(10), coin: word(14), account: word(18),
      active: at[22], most: at[23]};
  });
  if (chains.some((chain, i) => chain.active > chain.most || (i && chain.code <= chains[i - 1].code))) throw new Error('SEED_CHAINS');
  return chains;
}

/** 0x83: op, chain code, index(4). The board waits for SW1 unless the account is active already. */
export function seedAccountAdd(code: SeedChainCode, index: number): Uint8Array {
  if (!Number.isInteger(index) || index < 0 || index > 7) throw new Error('SEED_INDEX');
  return concat(Uint8Array.of(seedAccountAddOperation, code), bigToBytes(BigInt(index), 4));
}

/** The reply of 0x83: the new entry, or `refused` for SW2 (one zero byte). */
export function readSeedAccountAdded(payload: Uint8Array, code: SeedChainCode, index: number): SeedEntry | 'refused' {
  if (payload.length === 1 && payload[0] === 0) return 'refused';
  if (payload.length !== 1 + seedEntrySize || payload[0] !== seedAccountAddOperation) throw new Error('SEED_ADD_REPLY');
  const entry = readEntry(payload.subarray(1));
  if (entry.code !== code || entry.index !== index) throw new Error('SEED_ADD_REPLY');
  return entry;
}

/** 0x84: op, n, entries in chain code order and index order. Each chain's indices start at 0 and leave no gap. */
export function readSeedAccounts(payload: Uint8Array): SeedEntry[] {
  const count = payload[1];
  if (payload[0] !== seedAccountsOperation || payload.length !== 2 + count * seedEntrySize) throw new Error('SEED_ACCOUNTS');
  const entries = Array.from({length: count}, (_, i) => readEntry(payload.subarray(2 + i * seedEntrySize, 2 + (i + 1) * seedEntrySize)));
  entries.forEach((entry, i) => {
    const before = entries[i - 1];
    const next = before && before.code === entry.code ? before.index + 1 : 0;
    if ((before && entry.code < before.code) || entry.index !== next) throw new Error('SEED_ACCOUNTS');
  });
  return entries;
}

/** 0x85: op, chain code, index(4), challenge(32). */
export function seedAccountProofRequest(code: SeedChainCode, index: number, challenge: Uint8Array): Uint8Array {
  if (challenge.length !== 32 || !challenge.some(Boolean)) throw new Error('ACCOUNT_CHALLENGE');
  const request = seedAccountAdd(code, index);
  request[0] = seedAccountProofOperation;
  return concat(request, challenge);
}

/** The reply of 0x85: op, entry, the account key's signature (65), the board identity's signature (64). */
export function readSeedAccountProof(payload: Uint8Array, code: SeedChainCode, index: number) {
  if (payload.length !== 1 + seedEntrySize + 65 + 64 || payload[0] !== seedAccountProofOperation) throw new Error('SEED_PROOF');
  const entry = readEntry(payload.subarray(1, 1 + seedEntrySize));
  if (entry.code !== code || entry.index !== index) throw new Error('SEED_PROOF');
  return {entry, signature: payload.slice(1 + seedEntrySize, 1 + seedEntrySize + 65), identity: payload.slice(1 + seedEntrySize + 65)};
}
