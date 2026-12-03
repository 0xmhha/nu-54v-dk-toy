import { hmac } from '@noble/hashes/hmac';
import { sha256 } from '@noble/hashes/sha256';
import {
  fromBase64,
  makeEntranceQr,
  toBase64,
  utf8Encode,
} from '@nu54/protocol';
import { constantTimeEqual } from './staffAuth.ts';

const ENTRANCE_PREFIX = 'nu54://shop/';
const BRANCH_UUID_V4_RE =
  /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
const NONCE_RE = /^[A-Za-z0-9._-]{1,128}$/;
const BASE64URL_RE = /^[A-Za-z0-9_-]{1,256}$/;
const EXP_RE = /^[1-9]\d{0,14}$/;

function hasControlOrSpace(value: string): boolean {
  for (let i = 0; i < value.length; i++) {
    const code = value.charCodeAt(i);
    if (code <= 0x20 || code === 0x7f || /\s/.test(value[i])) {
      return true;
    }
  }
  return false;
}

export type EntranceQrSigner =
  | string
  | Uint8Array
  | { sign(payload: Uint8Array): Uint8Array | string };

export type EntranceQrVerifier =
  | string
  | Uint8Array
  | { verify(payload: Uint8Array, signature: Uint8Array): boolean };

export interface SignEntranceQrOptions {
  nonce?: string;
}

export interface VerifyEntranceQrOptions {
  allowUnsigned?: boolean;
}

export type EntranceQrFailureReason =
  | 'MALFORMED_QR'
  | 'INVALID_SCHEME'
  | 'INVALID_BRANCH'
  | 'UNSIGNED_QR'
  | 'MISSING_SIGNATURE'
  | 'INVALID_EXPIRY'
  | 'MISSING_VERIFIER'
  | 'INVALID_SIGNATURE'
  | 'EXPIRED';

export type VerifyEntranceQrResult =
  | { ok: true; branch: string; signed: true; expiresAtSec: number; nonce?: string }
  | { ok: true; branch: string; signed: false }
  | { ok: false; reason: EntranceQrFailureReason };

function toBase64Url(bytes: Uint8Array): string {
  return toBase64(bytes).replace(/\+/g, '-').replace(/\//g, '_').replace(/[=]+$/g, '');
}

function fromBase64Url(encoded: string): Uint8Array | null {
  if (!BASE64URL_RE.test(encoded) || encoded.length % 4 === 1) {
    return null;
  }
  const paddedLength = encoded.length + ((4 - (encoded.length % 4)) % 4);
  const standard = encoded.replace(/-/g, '+').replace(/_/g, '/').padEnd(paddedLength, '=');
  try {
    const decoded = fromBase64(standard);
    if (decoded.length === 0 || toBase64Url(decoded) !== encoded) {
      return null;
    }
    return decoded;
  } catch {
    return null;
  }
}

function canonicalPayload(branch: string, expStr: string, nonce?: string): Uint8Array {
  return utf8Encode(`nu54-entrance-qr-v1\nbranch=${branch}\nexp=${expStr}\nnonce=${nonce ?? ''}`);
}

function secretBytes(secret: string | Uint8Array): Uint8Array {
  return typeof secret === 'string' ? utf8Encode(secret) : secret;
}

/** Wraps `@nu54/protocol` `makeEntranceQr(branch)` for legacy unsigned entrance QR codes. */
export function makeLegacyEntranceQr(branch: string): string {
  return makeEntranceQr(branch);
}

/**
 * Creates a signed entrance QR URI (`nu54://shop/<branch>?exp=...&[nonce=...]&sig=...`)
 * wrapping `@nu54/protocol`'s `makeEntranceQr(branch)`.
 */
export function signEntranceQr(
  branch: string,
  secretOrSigner: EntranceQrSigner,
  expiresAtSec: number,
  options: SignEntranceQrOptions = {},
): string {
  const base = makeEntranceQr(branch);
  if (!Number.isSafeInteger(expiresAtSec) || expiresAtSec <= 0) {
    throw new Error('ENTRANCE_QR_EXPIRY_INVALID');
  }
  if (options.nonce !== undefined && !NONCE_RE.test(options.nonce)) {
    throw new Error('ENTRANCE_QR_NONCE_INVALID');
  }

  const expStr = String(expiresAtSec);
  const payload = canonicalPayload(branch, expStr, options.nonce);
  let sigBytes: Uint8Array;

  if (typeof secretOrSigner === 'string' || secretOrSigner instanceof Uint8Array) {
    const key = secretBytes(secretOrSigner);
    if (key.length === 0) {
      throw new Error('ENTRANCE_QR_SECRET_EMPTY');
    }
    sigBytes = hmac(sha256, key, payload);
  } else {
    const rawSig = secretOrSigner.sign(payload);
    if (typeof rawSig === 'string') {
      const decoded = fromBase64Url(rawSig);
      if (!decoded) throw new Error('ENTRANCE_QR_SIGNATURE_INVALID');
      sigBytes = decoded;
    } else {
      if (rawSig.length === 0) throw new Error('ENTRANCE_QR_SIGNATURE_EMPTY');
      sigBytes = rawSig;
    }
  }

  const params = [`exp=${expStr}`];
  if (options.nonce !== undefined) {
    params.push(`nonce=${encodeURIComponent(options.nonce)}`);
  }
  params.push(`sig=${toBase64Url(sigBytes)}`);
  return `${base}?${params.join('&')}`;
}

function parseQuery(
  query: string,
): { ok: true; expStr: string; sigStr: string; nonce?: string } | { ok: false; reason: EntranceQrFailureReason } {
  if (query.length === 0) {
    return { ok: false, reason: 'MISSING_SIGNATURE' };
  }
  const seen = new Set<string>();
  let expStr: string | undefined;
  let sigStr: string | undefined;
  let nonce: string | undefined;

  for (const part of query.split('&')) {
    if (!part) return { ok: false, reason: 'MALFORMED_QR' };
    const eqIdx = part.indexOf('=');
    if (eqIdx <= 0) return { ok: false, reason: 'MALFORMED_QR' };
    const key = part.slice(0, eqIdx);
    const rawVal = part.slice(eqIdx + 1);
    if (seen.has(key)) return { ok: false, reason: 'MALFORMED_QR' };
    seen.add(key);

    let val: string;
    try {
      val = decodeURIComponent(rawVal);
    } catch {
      return { ok: false, reason: 'MALFORMED_QR' };
    }

    if (key === 'exp') {
      expStr = val;
    } else if (key === 'sig') {
      sigStr = val;
    } else if (key === 'nonce') {
      if (!NONCE_RE.test(val)) return { ok: false, reason: 'MALFORMED_QR' };
      nonce = val;
    } else {
      return { ok: false, reason: 'MALFORMED_QR' };
    }
  }

  if (!sigStr) return { ok: false, reason: 'MISSING_SIGNATURE' };
  if (!expStr || !EXP_RE.test(expStr)) return { ok: false, reason: 'INVALID_EXPIRY' };
  const expNum = Number(expStr);
  if (!Number.isSafeInteger(expNum) || expNum <= 0) {
    return { ok: false, reason: 'INVALID_EXPIRY' };
  }
  return { ok: true, expStr, sigStr, ...(nonce !== undefined ? { nonce } : {}) };
}

/**
 * Verifies a signed (or optionally unsigned legacy) entrance QR URI without throwing on malformed inputs.
 */
export function verifyEntranceQr(
  uri: string,
  secretOrVerifier: EntranceQrVerifier | undefined,
  nowSec: number = Math.floor(Date.now() / 1000),
  options: VerifyEntranceQrOptions = {},
): VerifyEntranceQrResult {
  if (typeof uri !== 'string' || uri.length === 0 || uri.length > 1024 || hasControlOrSpace(uri)) {
    return { ok: false, reason: 'MALFORMED_QR' };
  }
  if (!Number.isFinite(nowSec) || nowSec < 0) {
    return { ok: false, reason: 'INVALID_EXPIRY' };
  }
  if (uri.includes('#')) {
    return { ok: false, reason: 'MALFORMED_QR' };
  }
  if (!uri.startsWith(ENTRANCE_PREFIX)) {
    return { ok: false, reason: 'INVALID_SCHEME' };
  }

  const rest = uri.slice(ENTRANCE_PREFIX.length);
  const qIdx = rest.indexOf('?');
  const rawBranch = qIdx === -1 ? rest : rest.slice(0, qIdx);
  const query = qIdx === -1 ? undefined : rest.slice(qIdx + 1);
  if (query !== undefined && query.includes('?')) {
    return { ok: false, reason: 'MALFORMED_QR' };
  }
  if (rawBranch.includes('/')) {
    return { ok: false, reason: 'MALFORMED_QR' };
  }

  let branch: string;
  try {
    branch = decodeURIComponent(rawBranch);
  } catch {
    return { ok: false, reason: 'MALFORMED_QR' };
  }
  if (!BRANCH_UUID_V4_RE.test(branch)) {
    return { ok: false, reason: 'INVALID_BRANCH' };
  }

  if (query === undefined) {
    if (options.allowUnsigned === true) {
      return { ok: true, branch, signed: false };
    }
    return { ok: false, reason: 'UNSIGNED_QR' };
  }

  const parsed = parseQuery(query);
  if (!parsed.ok) {
    return parsed;
  }

  if (secretOrVerifier === undefined) {
    return { ok: false, reason: 'MISSING_VERIFIER' };
  }

  const sigBytes = fromBase64Url(parsed.sigStr);
  if (!sigBytes) {
    return { ok: false, reason: 'INVALID_SIGNATURE' };
  }

  const payload = canonicalPayload(branch, parsed.expStr, parsed.nonce);
  let signatureValid = false;

  if (typeof secretOrVerifier === 'string' || secretOrVerifier instanceof Uint8Array) {
    const key = secretBytes(secretOrVerifier);
    if (key.length === 0) {
      return { ok: false, reason: 'MISSING_VERIFIER' };
    }
    const expected = hmac(sha256, key, payload);
    signatureValid = constantTimeEqual(sigBytes, expected);
  } else {
    try {
      signatureValid = secretOrVerifier.verify(payload, sigBytes) === true;
    } catch {
      signatureValid = false;
    }
  }

  if (!signatureValid) {
    return { ok: false, reason: 'INVALID_SIGNATURE' };
  }

  const expiresAtSec = Number(parsed.expStr);
  if (nowSec > expiresAtSec) {
    return { ok: false, reason: 'EXPIRED' };
  }

  return {
    ok: true,
    branch,
    signed: true,
    expiresAtSec,
    ...(parsed.nonce !== undefined ? { nonce: parsed.nonce } : {}),
  };
}
