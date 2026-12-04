import { sha256 } from '@noble/hashes/sha256';
import { makeEntranceQr } from '@nu54/protocol';
import {
  makeLegacyEntranceQr,
  signEntranceQr,
  verifyEntranceQr,
} from '../src/kiosk/entranceQr.ts';
import { constantTimeEqual } from '../src/kiosk/staffAuth.ts';

const BRANCH = '11111111-2222-4333-8444-555555555555';
const OTHER_BRANCH = 'aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee';
const SECRET = 'kiosk-branch-hmac-secret-v1';
const NOW = 1_790_000_000;

describe('signed entrance QR (P04-05)', () => {
  test('makeLegacyEntranceQr stays 100% compatible with @nu54/protocol makeEntranceQr', () => {
    expect(makeLegacyEntranceQr(BRANCH)).toBe(makeEntranceQr(BRANCH));
    expect(makeLegacyEntranceQr(BRANCH)).toBe(`nu54://shop/${BRANCH}`);
  });

  test('signs and verifies a valid entrance QR with HMAC-SHA256', () => {
    const uri = signEntranceQr(BRANCH, SECRET, NOW + 300);
    expect(uri.startsWith(`nu54://shop/${BRANCH}?`)).toBe(true);
    expect(uri).toContain(`exp=${NOW + 300}`);
    expect(uri).toContain('sig=');

    const res = verifyEntranceQr(uri, SECRET, NOW);
    expect(res).toEqual({
      ok: true,
      branch: BRANCH,
      signed: true,
      expiresAtSec: NOW + 300,
    });
  });

  test('supports optional nonce in signed entrance QR', () => {
    const uri = signEntranceQr(BRANCH, new TextEncoder().encode(SECRET), NOW + 120, {
      nonce: 'n-9f8e7d6c',
    });
    expect(uri).toContain('nonce=n-9f8e7d6c');

    const res = verifyEntranceQr(uri, SECRET, NOW + 120);
    expect(res).toEqual({
      ok: true,
      branch: BRANCH,
      signed: true,
      expiresAtSec: NOW + 120,
      nonce: 'n-9f8e7d6c',
    });
  });

  test('rejects expired signed entrance QR', () => {
    const uri = signEntranceQr(BRANCH, SECRET, NOW + 60);
    expect(verifyEntranceQr(uri, SECRET, NOW + 61)).toEqual({
      ok: false,
      reason: 'EXPIRED',
    });
  });

  test('rejects tampered branch, expiry, nonce, or signature', () => {
    const uri = signEntranceQr(BRANCH, SECRET, NOW + 300, { nonce: 'abc123' });

    const tamperedBranch = uri.replace(BRANCH, OTHER_BRANCH);
    expect(verifyEntranceQr(tamperedBranch, SECRET, NOW)).toEqual({
      ok: false,
      reason: 'INVALID_SIGNATURE',
    });

    const tamperedExp = uri.replace(`exp=${NOW + 300}`, `exp=${NOW + 900}`);
    expect(verifyEntranceQr(tamperedExp, SECRET, NOW)).toEqual({
      ok: false,
      reason: 'INVALID_SIGNATURE',
    });

    const tamperedNonce = uri.replace('nonce=abc123', 'nonce=abc124');
    expect(verifyEntranceQr(tamperedNonce, SECRET, NOW)).toEqual({
      ok: false,
      reason: 'INVALID_SIGNATURE',
    });

    const parts = uri.split('sig=');
    const flipped = parts[1][0] === 'A' ? 'B' + parts[1].slice(1) : 'A' + parts[1].slice(1);
    expect(verifyEntranceQr(`${parts[0]}sig=${flipped}`, SECRET, NOW)).toEqual({
      ok: false,
      reason: 'INVALID_SIGNATURE',
    });

    expect(verifyEntranceQr(uri, 'wrong-secret', NOW)).toEqual({
      ok: false,
      reason: 'INVALID_SIGNATURE',
    });
  });

  test('fails closed on unsigned legacy QR by default, and accepts only when allowUnsigned is true', () => {
    const legacy = makeEntranceQr(BRANCH);
    expect(verifyEntranceQr(legacy, SECRET, NOW)).toEqual({
      ok: false,
      reason: 'UNSIGNED_QR',
    });

    expect(verifyEntranceQr(legacy, SECRET, NOW, { allowUnsigned: true })).toEqual({
      ok: true,
      branch: BRANCH,
      signed: false,
    });

    expect(verifyEntranceQr(legacy, undefined, NOW, { allowUnsigned: true })).toEqual({
      ok: true,
      branch: BRANCH,
      signed: false,
    });
  });

  test('never throws on malformed QR input', () => {
    const badInputs = [
      '',
      'https://shop.example/123',
      'nu54://other/' + BRANCH,
      'nu54://shop/',
      'nu54://shop/not-a-uuid',
      `nu54://shop/${BRANCH}/extra`,
      `nu54://shop/${BRANCH}?`,
      `nu54://shop/${BRANCH}?exp=${NOW + 60}`,
      `nu54://shop/${BRANCH}?sig=AAAA`,
      `nu54://shop/${BRANCH}?exp=notanumber&sig=AAAA`,
      `nu54://shop/${BRANCH}?exp=${NOW + 60}&sig=***invalid***`,
      `nu54://shop/${BRANCH}?exp=${NOW + 60}&sig=AAAA&extra=1`,
      `nu54://shop/${BRANCH}?exp=${NOW + 60}&exp=${NOW + 60}&sig=AAAA`,
      `nu54://shop/${BRANCH}#fragment`,
      `nu54://shop/%E0%A4%A`,
    ];
    for (const bad of badInputs) {
      const res = verifyEntranceQr(bad, SECRET, NOW, { allowUnsigned: true });
      expect(res.ok).toBe(false);
    }
  });

  test('supports custom signer and verifier callbacks', () => {
    const signer = {
      sign: (payload: Uint8Array): Uint8Array => sha256(payload),
    };
    const verifier = {
      verify: (payload: Uint8Array, signature: Uint8Array): boolean =>
        constantTimeEqual(sha256(payload), signature),
    };

    const uri = signEntranceQr(BRANCH, signer, NOW + 60);
    expect(verifyEntranceQr(uri, verifier, NOW)).toEqual({
      ok: true,
      branch: BRANCH,
      signed: true,
      expiresAtSec: NOW + 60,
    });
    expect(verifyEntranceQr(uri.replace(BRANCH, OTHER_BRANCH), verifier, NOW)).toEqual({
      ok: false,
      reason: 'INVALID_SIGNATURE',
    });
  });

  test('signEntranceQr rejects invalid branch, expiry, nonce, or empty secret', () => {
    expect(() => signEntranceQr('bad-branch', SECRET, NOW + 60)).toThrow('SHOP_ENTRANCE_QR');
    expect(() => signEntranceQr(BRANCH, '', NOW + 60)).toThrow();
    expect(() => signEntranceQr(BRANCH, new Uint8Array(0), NOW + 60)).toThrow();
    expect(() => signEntranceQr(BRANCH, SECRET, 0)).toThrow();
    expect(() => signEntranceQr(BRANCH, SECRET, -1)).toThrow();
    expect(() => signEntranceQr(BRANCH, SECRET, NOW + 60, { nonce: 'bad\nnonce' })).toThrow();
  });
});
