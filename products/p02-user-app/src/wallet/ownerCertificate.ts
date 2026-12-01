import {p256} from '@noble/curves/p256';
import {sha256} from '@noble/hashes/sha256';
import {concat, equalBytes, fromBase64, hexToBytes} from '@nu54/protocol';
import {spkiPrefix} from './ownerWire.ts';

/**
 * The phone's owner certificate, which the phone signs itself (board-held-enrollment.md 3.3). Its form is fixed and
 * only the public key varies: X.509 v3, issuer = subject = CN=NU54 owner, ECDSA with SHA-256, valid from
 * 2025-01-01T00:00:00Z to 2099-12-31T23:59:59Z, key usage digitalSignature (critical), extended key usage clientAuth,
 * and one URI SAN urn:nu54:role:owner. The serial number is the first 16 bytes of the SHA-256 of the key's SPKI, with
 * the top bit cleared and the next one set, so that it is a positive DER integer of exactly 16 bytes.
 *
 * The native modules make it (OwnerKeys.kt ownerCertificate, OwnerWallet.mm ownerCertificate) from the same three
 * constant parts, and sign nothing else with this template: test/ownerCertificate.test.ts holds their bytes against
 * these. The TBS is `head`, the serial, `middle`, the SPKI, `tail`.
 */
export const ownerCertificateTemplate = {
  head: '30820117a0030201020210',
  middle: '300a06082a8648ce3d040302' +
    '30153113301106035504030c0a4e553534206f776e6572' +
    '3020170d3235303130313030303030305a180f32303939313233313233353935395a' +
    '30153113301106035504030c0a4e553534206f776e6572',
  tail: 'a3473045' +
    '300e0603551d0f0101ff040403020780' +
    '30130603551d25040c300a06082b06010505070302' +
    '301e0603551d1104173015861375726e3a6e7535343a726f6c653a6f776e6572',
} as const;
const signatureAlgorithm = hexToBytes('300a06082a8648ce3d040302');

export function ownerCertificateSerial(spki: Uint8Array): Uint8Array {
  const serial = sha256(spki).slice(0, 16);
  serial[0] = (serial[0] & 0x7f) | 0x40;
  return serial;
}

/** The to-be-signed part of the phone's certificate for this SPKI (91 bytes, P-256). */
export function ownerCertificateTbs(spki: Uint8Array): Uint8Array {
  if (spki.length !== 91 || !equalBytes(spki.subarray(0, 26), spkiPrefix)) throw new Error('OWNER_CERTIFICATE');
  return concat(hexToBytes(ownerCertificateTemplate.head), ownerCertificateSerial(spki), hexToBytes(ownerCertificateTemplate.middle),
    spki, hexToBytes(ownerCertificateTemplate.tail));
}

/** The whole certificate around a signature (DER ECDSA) of the TBS. */
export function ownerCertificateDer(tbs: Uint8Array, signature: Uint8Array): Uint8Array {
  const bits = concat(Uint8Array.of(0x03, signature.length + 1, 0), signature);
  const length = tbs.length + signatureAlgorithm.length + bits.length;
  return concat(Uint8Array.of(0x30, 0x82, length >> 8, length & 0xff), tbs, signatureAlgorithm, bits);
}

/**
 * Takes the certificate the native module made only when it is the fixed form for the phone's own key, signed by that
 * key: what the app keeps and presents is never anything the native side could have been made to sign otherwise.
 */
export function checkOwnerCertificate(certificate: string, spki: Uint8Array): void {
  const der = fromBase64(certificate);
  const tbs = ownerCertificateTbs(spki);
  const at = 4 + tbs.length + signatureAlgorithm.length;
  if (der.length < at + 3 || der[0] !== 0x30 || der[1] !== 0x82 || ((der[2] << 8) | der[3]) !== der.length - 4 ||
      !equalBytes(der.subarray(4, 4 + tbs.length), tbs) || !equalBytes(der.subarray(4 + tbs.length, at), signatureAlgorithm) ||
      der[at] !== 0x03 || der[at + 1] !== der.length - at - 2 || der[at + 2] !== 0) throw new Error('OWNER_CERTIFICATE');
  let valid = false;
  try {
    valid = p256.verify(der.subarray(at + 3), sha256(tbs), spki.subarray(26), {prehash: false, lowS: false, format: 'der'});
  } catch {
    valid = false;
  }
  if (!valid) throw new Error('OWNER_CERTIFICATE');
}
