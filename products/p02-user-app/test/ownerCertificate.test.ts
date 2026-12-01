/// <reference types="node" />
// The phone's self-signed owner certificate (board-held-enrollment.md 3.3): its fixed form, the way the app takes it
// from the native module, and the native modules' copies of the form.
import {X509Certificate, createPublicKey} from 'crypto';
import {readFileSync} from 'fs';
import {join} from 'path';
import {p256} from '@noble/curves/p256';
import {sha256} from '@noble/hashes/sha256';
import {bytesToHex, concat, hexToBytes, toBase64} from '@nu54/protocol';
import {checkOwnerCertificate, ownerCertificateDer, ownerCertificateSerial, ownerCertificateTbs, ownerCertificateTemplate} from '../src/wallet/ownerCertificate';

const spkiOf = (secret: Uint8Array) => concat(hexToBytes('3059301306072a8648ce3d020106082a8648ce3d030107034200'), p256.getPublicKey(secret, false));
const secret = new Uint8Array(32).fill(9), other = new Uint8Array(32).fill(10);
const spki = spkiOf(secret);
const made = (tbs = ownerCertificateTbs(spki), key = secret) => ownerCertificateDer(tbs, p256.sign(sha256(tbs), key).toDERRawBytes());

test('the certificate is X.509 v3 with the fixed name, period, key usage, extended key usage and owner role', () => {
  const certificate = new X509Certificate(Buffer.from(made()));
  expect(certificate.subject).toBe('CN=NU54 owner');
  expect(certificate.issuer).toBe('CN=NU54 owner');
  expect(certificate.subjectAltName).toBe('URI:urn:nu54:role:owner');
  expect(certificate.keyUsage).toEqual(['1.3.6.1.5.5.7.3.2']);
  expect(new Date(certificate.validFrom).toISOString()).toBe('2025-01-01T00:00:00.000Z');
  expect(new Date(certificate.validTo).toISOString()).toBe('2099-12-31T23:59:59.000Z');
  expect(certificate.publicKey.export({type: 'spki', format: 'der'})).toEqual(Buffer.from(spki));
  expect(certificate.verify(createPublicKey({key: Buffer.from(spki), format: 'der', type: 'spki'}))).toBe(true);
  // No keyCertSign: OpenSSL does not count it as its own issuer, and the board checks the self-signature itself
  // (device_tls_v2.c self_signed), as with the firmware's own self-signed fixture (test_mbedtls_peer.sh).
  expect(certificate.checkIssued(certificate)).toBe(false);
  // A positive 16-byte serial from the key's SHA-256: no other key gets the same one by construction.
  const serial = ownerCertificateSerial(spki);
  expect(certificate.serialNumber.toLowerCase()).toBe(bytesToHex(serial, false));
  expect(serial[0] & 0xc0).toBe(0x40);
  expect(bytesToHex(serial.subarray(1), false)).toBe(bytesToHex(sha256(spki).subarray(1, 16), false));
  expect(certificate.toLegacyObject().ext_key_usage).toEqual(['1.3.6.1.5.5.7.3.2']);
});

test('the app takes only the fixed form for its own key, signed by that key', () => {
  expect(() => checkOwnerCertificate(toBase64(made()), spki)).not.toThrow();
  // Signed by another key.
  expect(() => checkOwnerCertificate(toBase64(made(undefined, other)), spki)).toThrow('OWNER_CERTIFICATE');
  // The fixed form, of another key.
  expect(() => checkOwnerCertificate(toBase64(made(ownerCertificateTbs(spkiOf(other)), other)), spki)).toThrow('OWNER_CERTIFICATE');
  // Any byte of the form changed, even with a valid signature over the changed bytes.
  const changed = ownerCertificateTbs(spki);
  changed[changed.length - 1] ^= 1;
  expect(() => checkOwnerCertificate(toBase64(made(changed)), spki)).toThrow('OWNER_CERTIFICATE');
  // A broken signature.
  const broken = made();
  broken[broken.length - 1] ^= 1;
  expect(() => checkOwnerCertificate(toBase64(broken), spki)).toThrow('OWNER_CERTIFICATE');
  // Trailing bytes.
  expect(() => checkOwnerCertificate(toBase64(concat(made(), Uint8Array.of(0))), spki)).toThrow('OWNER_CERTIFICATE');
});

test('the Android and iOS modules build the same form from the same constant parts', () => {
  const root = join(__dirname, '..');
  const android = readFileSync(join(root, 'android/app/src/main/java/com/nu54renter/ble/OwnerKeys.kt'), 'utf8');
  const ios = readFileSync(join(root, 'ios/NU54Renter/OwnerWallet.mm'), 'utf8');
  for (const part of Object.values(ownerCertificateTemplate)) {
    expect(android.replace(/["\s+]/g, '')).toContain(part);
    expect(ios.replace(/[^0-9a-fx,]/gi, '').replace(/0x/g, '').replace(/,/g, '')).toContain(part);
  }
  // The native side signs the template and nothing else: no general signing entry point exists.
  const spec = readFileSync(join(root, 'src/specs/NativeOwnerWallet.ts'), 'utf8');
  expect(spec).toMatch(/ownerCertificate\(\): Promise<string>;/);
  expect(spec).not.toMatch(/\bsign(Data|Bytes|Message|Arbitrary)?\(/);
});
