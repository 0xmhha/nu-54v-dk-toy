import { sha256 } from '@noble/hashes/sha256';
import { bytesToHex, fromBase64, hexToBytes, utf8Encode } from '@nu54/protocol';

export const STAFF_PIN_PREFIX = 'nu54-pin-v1';
export const STAFF_PIN_ITERATIONS = 10_000;
export const STAFF_PIN_MIN_LENGTH = 6;
export const STAFF_PIN_MAX_LENGTH = 16;
export const STAFF_PIN_MAX_FAILURES = 5;
export const STAFF_PIN_LOCKOUT_MS = 30_000;
export const STAFF_IDLE_MS = 60_000;
export const STAFF_PIN_SETTING_KEY = 'staff_pin_hash';
export const STAFF_PIN_FALLBACK_JOURNAL = 'staff-pin-hash-v1';

const PIN_FORMAT_RE = /^\d{6,16}$/;
const PIN_HASH_RE = /^nu54-pin-v1:([0-9a-f]{32}):([0-9a-f]{64})$/;
const SALT_HEX_RE = /^[0-9a-f]{32}$/;

export interface CsprngSources {
  vault?: { randomBytes?: (n: number) => Promise<string> } | null | undefined;
  http?: { randomBytes?: (size: number) => Promise<string> } | null | undefined;
}

export interface PinStorage {
  getPinHash(): Promise<string | null>;
  putPinHash(hash: string): Promise<void>;
  randomBytes(n: number): Promise<Uint8Array>;
}

/** Checks that a raw PIN consists of 6 to 16 decimal digits. */
export function isValidStaffPinFormat(pin: string): boolean {
  return PIN_FORMAT_RE.test(pin);
}

/** Checks that a persisted PIN hash conforms to `nu54-pin-v1:<32-hex-salt>:<64-hex-sha256>`. */
export function isValidStaffPinHash(stored: string): boolean {
  return PIN_HASH_RE.test(stored);
}

/** Constant-time byte array comparison to prevent timing side-channels. */
export function constantTimeEqual(a: Uint8Array, b: Uint8Array): boolean {
  if (a.length !== b.length) return false;
  let diff = 0;
  for (let i = 0; i < a.length; i++) {
    // eslint-disable-next-line no-bitwise
    diff |= (a[i] ?? 0) ^ (b[i] ?? 0);
  }
  return diff === 0;
}

/** Generates `n` cryptographically random bytes using WebCrypto synchronously when available. */
export function syncCsprngBytes(n: number): Uint8Array | null {
  if (!Number.isInteger(n) || n <= 0) return null;
  const cryptoObj = (globalThis as { crypto?: { getRandomValues?: (arr: Uint8Array) => Uint8Array } }).crypto;
  if (!cryptoObj || typeof cryptoObj.getRandomValues !== 'function') return null;
  const buf = new Uint8Array(n);
  cryptoObj.getRandomValues(buf);
  return buf;
}

/** Generates `n` cryptographically random bytes from native SecureRandom or WebCrypto; never falls back to PRNG. */
export async function randomCsprngBytes(n: number, sources: CsprngSources = {}): Promise<Uint8Array> {
  if (!Number.isInteger(n) || n <= 0) throw new Error('CSPRNG_LENGTH_INVALID');

  if (sources.vault && typeof sources.vault.randomBytes === 'function') {
    const b64 = await sources.vault.randomBytes(n);
    if (b64) {
      const decoded = fromBase64(b64);
      if (decoded.length === n) return decoded;
    }
  }

  if (sources.http && typeof sources.http.randomBytes === 'function') {
    const b64 = await sources.http.randomBytes(n);
    if (b64) {
      const decoded = fromBase64(b64);
      if (decoded.length === n) return decoded;
    }
  }

  const webBytes = syncCsprngBytes(n);
  if (webBytes) return webBytes;

  throw new Error('CSPRNG_UNAVAILABLE');
}

/** Generates a dedicated 16-byte (32 hex char) ephemeral salt for a single tax-free checkout session. */
export async function generateTaxSessionSalt(sources: CsprngSources = {}): Promise<string> {
  return bytesToHex(await randomCsprngBytes(16, sources), false);
}

function derivePinDigest(pin: string, saltHex: string): Uint8Array {
  let digest = sha256(utf8Encode(`${STAFF_PIN_PREFIX}:${saltHex}:${pin}`));
  for (let i = 1; i < STAFF_PIN_ITERATIONS; i++) {
    digest = sha256(digest);
  }
  return digest;
}

/** Derives a versioned salted iterated SHA-256 PIN hash for a given 16-byte hex salt. */
export function hashStaffPinWithSalt(pin: string, saltHex: string): string {
  if (!isValidStaffPinFormat(pin)) throw new Error('STAFF_PIN_FORMAT');
  if (!SALT_HEX_RE.test(saltHex)) throw new Error('STAFF_PIN_SALT');
  const digest = derivePinDigest(pin, saltHex);
  return `${STAFF_PIN_PREFIX}:${saltHex}:${bytesToHex(digest, false)}`;
}

/** Hashes a staff PIN with a fresh 16-byte CSPRNG salt and 10,000 SHA-256 iterations. */
export async function hashStaffPin(
  pin: string,
  getRandomBytes: (n: number) => Promise<Uint8Array> = n => randomCsprngBytes(n),
): Promise<string> {
  if (!isValidStaffPinFormat(pin)) throw new Error('STAFF_PIN_FORMAT');
  const salt = await getRandomBytes(16);
  if (salt.length !== 16) throw new Error('STAFF_PIN_SALT');
  return hashStaffPinWithSalt(pin, bytesToHex(salt, false));
}

/** Verifies a candidate PIN against a stored `nu54-pin-v1` hash in constant time. */
export function verifyStaffPinHash(pin: string, stored: string): boolean {
  if (!isValidStaffPinFormat(pin)) return false;
  const match = PIN_HASH_RE.exec(stored);
  if (!match) return false;
  const saltHex = match[1];
  const expectedHex = match[2];
  if (!saltHex || !expectedHex) return false;
  const actual = derivePinDigest(pin, saltHex);
  const expected = hexToBytes(expectedHex);
  return constantTimeEqual(actual, expected);
}

/** Creates encrypted PIN storage backed by KioskVault (with protected Http journal fallback when Vault is absent). */
export function createPinStorage(
  vault:
    | {
        getSetting: (name: string) => Promise<string | null>;
        putSetting: (name: string, value: string) => Promise<void>;
        randomBytes?: (n: number) => Promise<string>;
      }
    | null
    | undefined,
  http:
    | {
        loadJournal: (name: string) => Promise<string>;
        saveJournal: (name: string, value: string) => Promise<void>;
        randomBytes?: (size: number) => Promise<string>;
      }
    | null
    | undefined,
): PinStorage {
  const hasVault = !!vault && typeof vault.getSetting === 'function' && typeof vault.putSetting === 'function';
  const hasHttp = !!http && typeof http.loadJournal === 'function' && typeof http.saveJournal === 'function';
  if (!hasVault && !hasHttp) {
    throw new Error('PIN_STORAGE_UNAVAILABLE');
  }
  return {
    async getPinHash(): Promise<string | null> {
      if (hasVault) {
        const value = await vault.getSetting(STAFF_PIN_SETTING_KEY);
        return value ? value : null;
      }
      const value = await http!.loadJournal(STAFF_PIN_FALLBACK_JOURNAL);
      return value ? value : null;
    },
    async putPinHash(hash: string): Promise<void> {
      if (!isValidStaffPinHash(hash)) throw new Error('STAFF_PIN_HASH_INVALID');
      if (hasVault) {
        await vault.putSetting(STAFF_PIN_SETTING_KEY, hash);
        return;
      }
      await http!.saveJournal(STAFF_PIN_FALLBACK_JOURNAL, hash);
    },
    randomBytes(n: number): Promise<Uint8Array> {
      return randomCsprngBytes(n, { vault, http });
    },
  };
}

/** Tracks consecutive invalid staff PIN attempts and enforces a 30-second lockout at 5 failures. */
export class StaffPinAttemptTracker {
  private failures = 0;
  private lockedUntil = 0;
  private readonly maxFailures: number;
  private readonly lockoutMs: number;
  private readonly now: () => number;

  constructor(
    maxFailures: number = STAFF_PIN_MAX_FAILURES,
    lockoutMs: number = STAFF_PIN_LOCKOUT_MS,
    now: () => number = Date.now,
  ) {
    this.maxFailures = maxFailures;
    this.lockoutMs = lockoutMs;
    this.now = now;
  }

  private expireIfElapsed(): void {
    if (this.lockedUntil > 0 && this.now() >= this.lockedUntil) {
      this.failures = 0;
      this.lockedUntil = 0;
    }
  }

  isLocked(): boolean {
    this.expireIfElapsed();
    return this.lockedUntil > this.now();
  }

  remainingLockoutMs(): number {
    this.expireIfElapsed();
    return this.lockedUntil > this.now() ? this.lockedUntil - this.now() : 0;
  }

  failureCount(): number {
    this.expireIfElapsed();
    return this.failures;
  }

  recordFailure(): { locked: boolean; failures: number; remainingMs: number } {
    this.expireIfElapsed();
    if (this.isLocked()) {
      return { locked: true, failures: this.failures, remainingMs: this.remainingLockoutMs() };
    }
    this.failures += 1;
    if (this.failures >= this.maxFailures) {
      this.lockedUntil = this.now() + this.lockoutMs;
      return { locked: true, failures: this.failures, remainingMs: this.lockoutMs };
    }
    return { locked: false, failures: this.failures, remainingMs: 0 };
  }

  recordSuccess(): void {
    this.failures = 0;
    this.lockedUntil = 0;
  }
}
