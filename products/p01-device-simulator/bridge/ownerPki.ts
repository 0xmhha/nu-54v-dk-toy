// Deterministic P-256 PKI, ASN.1 DER X.509 v3 Builder, and Board Enrollment Grant Signer
// for the NU-54V-DK Simulator Owner GATT TLS 1.3 Endpoint.
// Zero external npm dependencies — uses `node:crypto` only.

import {
  createECDH,
  createHash,
  createPrivateKey,
  sign as cryptoSign,
  X509Certificate,
  type KeyObject,
} from "node:crypto";

const P256_ORDER = 0xffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551n;
const P256_SPKI_PREFIX = Buffer.from("3059301306072a8648ce3d020106082a8648ce3d030107034200", "hex");

const OID_ECDSA_WITH_SHA256 = Buffer.from([0x2a, 0x86, 0x48, 0xce, 0x3d, 0x04, 0x03, 0x02]); // 1.2.840.10045.4.3.2
const OID_EC_PUBLIC_KEY = Buffer.from([0x2a, 0x86, 0x48, 0xce, 0x3d, 0x02, 0x01]); // 1.2.840.10045.2.1
const OID_PRIME256V1 = Buffer.from([0x2a, 0x86, 0x48, 0xce, 0x3d, 0x03, 0x01, 0x07]); // 1.2.840.10045.3.1.7
const OID_COMMON_NAME = Buffer.from([0x55, 0x04, 0x03]); // 2.5.4.3
const OID_KEY_USAGE = Buffer.from([0x55, 0x1d, 0x0f]); // 2.5.29.15
const OID_BASIC_CONSTRAINTS = Buffer.from([0x55, 0x1d, 0x13]); // 2.5.29.19
const OID_EXT_KEY_USAGE = Buffer.from([0x55, 0x1d, 0x25]); // 2.5.29.37
const OID_SERVER_AUTH = Buffer.from([0x2b, 0x06, 0x01, 0x05, 0x05, 0x07, 0x03, 0x01]); // 1.3.6.1.5.5.7.3.1

const VALID_FROM_UTC = "250101000000Z";
const VALID_TO_UTC = "491231235959Z";

export interface OwnerPkiBundle {
  readonly devAuthorityPubHex: string;
  readonly boardSpkiHex: string;
  readonly identity65: Uint8Array;
  readonly leafSpkiDer: Uint8Array;
  readonly caDer: Uint8Array;
  readonly leafDer: Uint8Array;
  readonly caPem: string;
  readonly leafCertPem: string;
  readonly leafKeyPem: string;
  readonly buildSignedBoardDocument: (generation: bigint, nowSec: bigint) => Uint8Array;
}

export interface CreateOwnerPkiOptions {
  readonly authorityPrivHex?: string;
}

/* ---- Minimal ASN.1 DER Primitives ---- */

function derLen(length: number): Buffer {
  if (length < 0x80) {
    return Buffer.from([length]);
  }
  const octets: number[] = [];
  let rem = length;
  while (rem > 0) {
    octets.unshift(rem & 0xff);
    rem >>>= 8;
  }
  return Buffer.from([0x80 | octets.length, ...octets]);
}

function derTlv(tag: number, content: Buffer): Buffer {
  return Buffer.concat([Buffer.from([tag]), derLen(content.length), content]);
}

function derSeq(...items: readonly Buffer[]): Buffer {
  return derTlv(0x30, Buffer.concat(items));
}

function derSet(...items: readonly Buffer[]): Buffer {
  return derTlv(0x31, Buffer.concat(items));
}

function derExplicit(tagNumber: number, item: Buffer): Buffer {
  return derTlv(0xa0 | (tagNumber & 0x1f), item);
}

function derInt(value: Buffer | number): Buffer {
  let raw: Buffer;
  if (typeof value === "number") {
    if (value === 0) {
      raw = Buffer.from([0]);
    } else {
      const octets: number[] = [];
      let rem = value;
      while (rem > 0) {
        octets.unshift(rem & 0xff);
        rem >>>= 8;
      }
      raw = Buffer.from(octets);
    }
  } else {
    let start = 0;
    while (start < value.length - 1 && value[start] === 0) start++;
    raw = value.subarray(start);
  }
  if ((raw[0] ?? 0) >= 0x80) {
    raw = Buffer.concat([Buffer.from([0x00]), raw]);
  }
  return derTlv(0x02, raw);
}

function derBool(val: boolean): Buffer {
  return derTlv(0x01, Buffer.from([val ? 0xff : 0x00]));
}

function derOid(encodedOidBody: Buffer): Buffer {
  return derTlv(0x06, encodedOidBody);
}

function derBitString(bytes: Buffer, unusedBits = 0): Buffer {
  return derTlv(0x03, Buffer.concat([Buffer.from([unusedBits]), bytes]));
}

function derOctetString(bytes: Buffer): Buffer {
  return derTlv(0x04, bytes);
}

function derUtf8String(text: string): Buffer {
  return derTlv(0x0c, Buffer.from(text, "utf8"));
}

function derUtcTime(utcStr: string): Buffer {
  return derTlv(0x17, Buffer.from(utcStr, "ascii"));
}

function derToPem(label: string, der: Buffer): string {
  const b64 = der.toString("base64");
  const lines: string[] = [];
  for (let i = 0; i < b64.length; i += 64) {
    lines.push(b64.slice(i, i + 64));
  }
  return `-----BEGIN ${label}-----\n${lines.join("\n")}\n-----END ${label}-----\n`;
}

/* ---- Deterministic P-256 Key Derivation ---- */

interface P256KeyPair {
  readonly privateKey: KeyObject;
  readonly privatePem: string;
  readonly pub65: Buffer;
  readonly spkiDer: Buffer;
}

function sha256(data: Buffer | Uint8Array | string): Buffer {
  return createHash("sha256").update(data).digest();
}

function normalizeP256Scalar(candidate: Buffer): Buffer {
  let digest = candidate;
  for (let i = 0; i < 64; i++) {
    const scalar = BigInt(`0x${digest.toString("hex")}`);
    if (scalar >= 1n && scalar < P256_ORDER) {
      return digest;
    }
    digest = sha256(digest);
  }
  throw new Error("Failed to derive valid P-256 scalar");
}

function keyPairFromScalar32(scalar32: Buffer): P256KeyPair {
  const ecdh = createECDH("prime256v1");
  ecdh.setPrivateKey(scalar32);
  const pub65 = ecdh.getPublicKey(undefined, "uncompressed");
  if (pub65.length !== 65 || pub65[0] !== 0x04) {
    throw new Error("Unexpected P-256 uncompressed public key length");
  }

  // RFC 5915 ECPrivateKey wrapped in RFC 5958 PrivateKeyInfo (PKCS8)
  const ecPrivateKey = derSeq(
    derInt(1),
    derOctetString(scalar32),
    derExplicit(1, derBitString(pub65, 0)),
  );
  const pkcs8Der = derSeq(
    derInt(0),
    derSeq(derOid(OID_EC_PUBLIC_KEY), derOid(OID_PRIME256V1)),
    derOctetString(ecPrivateKey),
  );
  const privateKey = createPrivateKey({ key: pkcs8Der, format: "der", type: "pkcs8" });
  const privatePem = privateKey.export({ format: "pem", type: "pkcs8" }).toString();
  const spkiDer = Buffer.concat([P256_SPKI_PREFIX, pub65]);
  return { privateKey, privatePem, pub65, spkiDer };
}

function deriveP256FromSeed(label: string): P256KeyPair {
  const scalar32 = normalizeP256Scalar(sha256(label));
  return keyPairFromScalar32(scalar32);
}

function resolveAuthorityKeyPair(explicitPrivHex?: string): P256KeyPair {
  const envHex = explicitPrivHex ?? process.env.NU54_SIM_AUTHORITY_PRIV_HEX;
  if (envHex !== undefined && envHex.trim().length > 0) {
    const clean = envHex.trim().toLowerCase().replace(/^0x/, "");
    if (!/^[0-9a-f]{64}$/.test(clean)) {
      throw new Error("NU54_SIM_AUTHORITY_PRIV_HEX must be 64 hex characters");
    }
    const raw = Buffer.from(clean, "hex");
    const scalar = BigInt(`0x${clean}`);
    if (scalar < 1n || scalar >= P256_ORDER) {
      throw new Error("NU54_SIM_AUTHORITY_PRIV_HEX scalar out of P-256 range");
    }
    return keyPairFromScalar32(raw);
  }
  return deriveP256FromSeed("nu54-p01-sim-dev-enrollment-authority-v1");
}

/* ---- X.509 v3 Certificate Builder ---- */

function buildCnName(commonName: string): Buffer {
  return derSeq(derSet(derSeq(derOid(OID_COMMON_NAME), derUtf8String(commonName))));
}

function buildExtension(oidBody: Buffer, critical: boolean, valueDer: Buffer): Buffer {
  return critical
    ? derSeq(derOid(oidBody), derBool(true), derOctetString(valueDer))
    : derSeq(derOid(oidBody), derOctetString(valueDer));
}

function positiveSerial(seed: string): Buffer {
  const raw = sha256(seed).subarray(0, 16);
  raw[0] = ((raw[0] ?? 0) & 0x7f) | 0x01;
  return raw;
}

interface BuildCertParams {
  readonly serial: Buffer;
  readonly issuerName: Buffer;
  readonly subjectName: Buffer;
  readonly subjectSpkiDer: Buffer;
  readonly extensions: readonly Buffer[];
  readonly signingKey: KeyObject;
}

function buildSignedX509(params: BuildCertParams): Buffer {
  const sigAlg = derSeq(derOid(OID_ECDSA_WITH_SHA256));
  const validity = derSeq(derUtcTime(VALID_FROM_UTC), derUtcTime(VALID_TO_UTC));
  const tbs = derSeq(
    derExplicit(0, derInt(2)), // v3 = 2
    derInt(params.serial),
    sigAlg,
    params.issuerName,
    validity,
    params.subjectName,
    params.subjectSpkiDer,
    derExplicit(3, derSeq(...params.extensions)),
  );
  const sigDer = cryptoSign("sha256", tbs, params.signingKey);
  return derSeq(tbs, sigAlg, derBitString(sigDer, 0));
}

/**
 * Creates deterministic Dev Authority + Root CA + Board TLS Leaf PKI for the simulator.
 */
export function createOwnerPki(hwUidHex: string, options: CreateOwnerPkiOptions = {}): OwnerPkiBundle {
  const normalizedUid = hwUidHex.trim().toLowerCase();
  const authority = resolveAuthorityKeyPair(options.authorityPrivHex);
  const ca = deriveP256FromSeed(`nu54-p01-sim-tls-ca-v1:${normalizedUid}`);
  const leaf = deriveP256FromSeed(`nu54-p01-sim-tls-leaf-v1:${normalizedUid}`);

  const caName = buildCnName("NU54 Sim Dev CA");
  const leafName = buildCnName("NU54 Sim Board");

  const caDer = buildSignedX509({
    serial: positiveSerial(`nu54-p01-sim-ca-serial-v1:${normalizedUid}`),
    issuerName: caName,
    subjectName: caName,
    subjectSpkiDer: ca.spkiDer,
    extensions: [
      buildExtension(OID_BASIC_CONSTRAINTS, true, derSeq(derBool(true))),
      // keyCertSign (bit 5 = 0x04) | cRLSign (bit 6 = 0x02) => 0x06 with 1 unused bit
      buildExtension(OID_KEY_USAGE, true, derBitString(Buffer.from([0x06]), 1)),
    ],
    signingKey: ca.privateKey,
  });

  const leafDer = buildSignedX509({
    serial: positiveSerial(`nu54-p01-sim-leaf-serial-v1:${normalizedUid}`),
    issuerName: caName,
    subjectName: leafName,
    subjectSpkiDer: leaf.spkiDer,
    extensions: [
      buildExtension(OID_BASIC_CONSTRAINTS, true, derSeq()),
      // digitalSignature (bit 0 = 0x80) => 0x80 with 7 unused bits
      buildExtension(OID_KEY_USAGE, true, derBitString(Buffer.from([0x80]), 7)),
      buildExtension(OID_EXT_KEY_USAGE, false, derSeq(derOid(OID_SERVER_AUTH))),
    ],
    signingKey: ca.privateKey,
  });

  // Self-verify generated X.509 certificates immediately on creation.
  const caX509 = new X509Certificate(caDer);
  const leafX509 = new X509Certificate(leafDer);
  if (!caX509.verify(caX509.publicKey)) {
    throw new Error("Generated Dev TLS Root CA failed self-verification");
  }
  if (!leafX509.verify(caX509.publicKey) || !leafX509.checkIssued(caX509)) {
    throw new Error("Generated Board TLS Leaf failed CA verification");
  }

  const devAuthorityPubHex = authority.pub65.toString("hex");
  if (!/^04[0-9a-f]{128}$/.test(devAuthorityPubHex)) {
    throw new Error("Invalid devAuthorityPubHex format");
  }

  const leafSpkiDer = new Uint8Array(leaf.spkiDer);
  if (leafSpkiDer.length !== 91) {
    throw new Error(`Expected 91-byte P-256 SPKI, got ${leafSpkiDer.length}`);
  }
  const identity65 = leafSpkiDer.slice(26);
  const boardSpkiHex = sha256(leafSpkiDer).toString("hex");
  const caPem = derToPem("CERTIFICATE", caDer);
  const leafCertPem = derToPem("CERTIFICATE", leafDer);
  const leafKeyPem = leaf.privatePem;

  const payer20 = sha256(`nu54-p01-sim-payer-v1:${normalizedUid}`).subarray(0, 20);
  if (!payer20.some(Boolean)) {
    payer20[0] = 1;
  }

  function buildSignedBoardDocument(generation: bigint, nowSec: bigint): Uint8Array {
    // Matches products/p02-user-app/src/wallet/ownerWire.ts `readBoardDocument` byte-for-byte.
    const grantHeader = 4 + 32 + 65 + 20 + 8 + 355 + 4; // 488
    const bodyLen = grantHeader + caDer.length + leafDer.length;
    const body = new Uint8Array(bodyLen);
    const view = new DataView(body.buffer, body.byteOffset, body.byteLength);

    // Magic 'N54Q' (4B)
    body[0] = 0x4e;
    body[1] = 0x35;
    body[2] = 0x34;
    body[3] = 0x51;

    // Challenge (32B non-zero)
    const challenge = sha256(`nu54-p01-sim-grant-chal:${normalizedUid}:${generation.toString()}:${nowSec.toString()}`);
    if (!challenge.some(Boolean)) challenge[0] = 1;
    body.set(challenge, 4);

    // Board TLS identity65 (65B uncompressed P-256 public key)
    body.set(identity65, 36);

    // Payer (20B non-zero)
    body.set(payer20, 101);

    // Timestamp (8B BE)
    view.setBigUint64(121, nowSec, false);

    // Policy (355B starting at offset 129)
    const policyAt = 129;
    view.setBigUint64(policyAt, 1n, false); // revision = 1
    view.setBigUint64(policyAt + 8, generation, false);
    view.setBigUint64(policyAt + 16, nowSec + 86400n * 30n, false); // notAfter
    view.setBigUint64(policyAt + 24, 1n, false); // v1
    view.setBigUint64(policyAt + 32, 1n, false); // v2
    view.setBigUint64(policyAt + 40, 30_000_000n, false); // cap
    body[policyAt + 48] = 1; // payerRole = 1 (owner)
    body.fill(0x01, policyAt + 49, policyAt + 355);

    // Certificate lengths (2B BE each) and DER bytes
    view.setUint16(grantHeader - 4, caDer.length, false);
    view.setUint16(grantHeader - 2, leafDer.length, false);
    body.set(caDer, grantHeader);
    body.set(leafDer, grantHeader + caDer.length);

    // 64-byte compact R || S signature over sha256(body)
    const sig = cryptoSign("sha256", body, {
      key: authority.privateKey,
      dsaEncoding: "ieee-p1363",
    });
    if (sig.length !== 64) {
      throw new Error(`Expected 64-byte compact P-256 signature, got ${sig.length}`);
    }

    const grantLen = body.length + sig.length;
    if (grantLen > 1600) {
      throw new Error(`Board document grant exceeds 1600B limit: ${grantLen}`);
    }

    const reply = new Uint8Array(3 + grantLen);
    reply[0] = 0x86;
    reply[1] = (grantLen >> 8) & 0xff;
    reply[2] = grantLen & 0xff;
    reply.set(body, 3);
    reply.set(sig, 3 + body.length);
    return reply;
  }

  return {
    devAuthorityPubHex,
    boardSpkiHex,
    identity65,
    leafSpkiDer,
    caDer: new Uint8Array(caDer),
    leafDer: new Uint8Array(leafDer),
    caPem,
    leafCertPem,
    leafKeyPem,
    buildSignedBoardDocument,
  };
}
