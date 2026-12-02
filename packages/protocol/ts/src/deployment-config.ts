import { keccak_256 } from "@noble/hashes/sha3";
import { concat, hexToBytes, utf8Encode } from "./bytes.ts";
import {
  namedTokenAbiSha256,
  orderEscrowAbiSha256,
  readServer,
  settlementAbiSha256,
} from "./commerce-payment.ts";
import { validTokenName } from "./order-escrow.ts";
import { recoverSigner } from "./signature.ts";

/** Non-default payment token bound to an operator-signed deployment config. */
export type DeploymentConfigToken = {
  name: string;
  symbol: string;
  label?: string;
  decimals: number;
  boardDecimals?: number;
};

/** Verified operator-signed deployment configuration for order payment contracts. */
export type DeploymentConfig = {
  v: 1;
  issuedAt: number;
  expiresAt: number;
  sequence: number;
  chainId: number;
  contract: string;
  asset: string;
  token?: DeploymentConfigToken;
  rpc?: string;
  abiSha256: string;
};

/** Wire envelope published by P05 and verified by clients. */
export type DeploymentConfigEnvelope = {
  payload: string;
  signature: string;
};

/** Trust anchor for reading a signed deployment config. */
export type DeploymentConfigTrust = {
  /** Operator signing address (0x + 40 hex chars, non-zero). */
  operator: string;
  /** Optional allowlist of 64-char lowercase SHA-256 ABI hashes. Defaults to knownDeploymentAbiSha256. */
  allowedAbiSha256?: readonly string[];
};

export type DeploymentConfigErrorCode =
  | "DEPLOYMENT_CONFIG_SHAPE"
  | "DEPLOYMENT_CONFIG_SIGNATURE"
  | "DEPLOYMENT_CONFIG_TIME"
  | "DEPLOYMENT_CONFIG_ROLLBACK"
  | "DEPLOYMENT_CONFIG_ABI";

export class DeploymentConfigError extends Error {
  readonly code: DeploymentConfigErrorCode;

  constructor(code: DeploymentConfigErrorCode) {
    super(code);
    this.name = "DeploymentConfigError";
    this.code = code;
  }
}

export const deploymentConfigLimit = 24_576;
export const deploymentConfigDomainName = "NU54 Deployment Config";
export const deploymentConfigDomainVersion = "1";

/** ABI SHA-256 hashes known to this protocol version (aligned with packages/contracts-abi/abi/manifest.json). */
export const knownDeploymentAbiSha256: readonly string[] = [
  orderEscrowAbiSha256,
  namedTokenAbiSha256,
  settlementAbiSha256,
];

const longestValidity = 400 * 24 * 3600;
// The operator's clock may run ahead of the client's by this much.
const clockAllowance = 300;

const addressRef = /^0x[0-9a-f]{40}$/;
const operatorRef = /^0x[0-9a-fA-F]{40}$/;
const sha256Ref = /^[0-9a-f]{64}$/;
const sigHexRef = /^0x[0-9a-f]{128}(1b|1c)$/;
const tokenWord = /^[A-Za-z][A-Za-z0-9]{0,15}$/;

function fail(code: DeploymentConfigErrorCode): never {
  throw new DeploymentConfigError(code);
}

/** EIP-712 digest of the exact payload text under domain "NU54 Deployment Config" version "1". */
export function deploymentConfigDigest(payload: string): Uint8Array {
  const text = (value: string): Uint8Array => keccak_256(utf8Encode(value));
  const domain = keccak_256(
    concat(
      text("EIP712Domain(string name,string version)"),
      text(deploymentConfigDomainName),
      text(deploymentConfigDomainVersion),
    ),
  );
  return keccak_256(
    concat(
      Uint8Array.of(0x19, 0x01),
      domain,
      keccak_256(concat(text("DeploymentConfig(string payload)"), text(payload))),
    ),
  );
}

function hasOnlyKeys(
  value: unknown,
  required: readonly string[],
  optional: readonly string[] = [],
): value is Record<string, unknown> {
  if (!value || typeof value !== "object" || Array.isArray(value)) return false;
  return (
    required.every((key) => Object.hasOwn(value, key)) &&
    Object.keys(value).every((key) => required.includes(key) || optional.includes(key))
  );
}

function isPositiveSafeInt(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value > 0;
}

function isNonNegativeSafeInt(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0;
}

function isNonZeroAddress(value: unknown): value is string {
  return typeof value === "string" && addressRef.test(value) && !/^0x0+$/.test(value);
}

function parseToken(value: unknown): DeploymentConfigToken | undefined {
  if (!hasOnlyKeys(value, ["name", "symbol", "decimals"], ["label", "boardDecimals"])) {
    return undefined;
  }
  const { name, symbol, decimals } = value;
  if (!validTokenName(name) || typeof symbol !== "string" || !tokenWord.test(symbol)) {
    return undefined;
  }
  if (typeof decimals !== "number" || !Number.isInteger(decimals) || decimals < 1 || decimals > 18) {
    return undefined;
  }
  let label: string | undefined;
  if (Object.hasOwn(value, "label")) {
    if (typeof value.label !== "string" || !tokenWord.test(value.label)) {
      return undefined;
    }
    label = value.label;
  }
  let boardDecimals: number | undefined;
  if (Object.hasOwn(value, "boardDecimals")) {
    if (
      typeof value.boardDecimals !== "number" ||
      !Number.isInteger(value.boardDecimals) ||
      decimals <= 8 ||
      value.boardDecimals < 2 ||
      value.boardDecimals > 8
    ) {
      return undefined;
    }
    boardDecimals = value.boardDecimals;
  }
  return {
    name,
    symbol,
    ...(label !== undefined ? { label } : {}),
    decimals,
    ...(boardDecimals !== undefined ? { boardDecimals } : {}),
  };
}

function parseCanonicalConfig(body: unknown): DeploymentConfig | undefined {
  if (
    !hasOnlyKeys(
      body,
      ["v", "issuedAt", "expiresAt", "sequence", "chainId", "contract", "asset", "abiSha256"],
      ["token", "rpc"],
    )
  ) {
    return undefined;
  }
  if (
    body.v !== 1 ||
    !isPositiveSafeInt(body.issuedAt) ||
    !isPositiveSafeInt(body.expiresAt) ||
    !isPositiveSafeInt(body.sequence) ||
    !isPositiveSafeInt(body.chainId) ||
    !isNonZeroAddress(body.contract) ||
    !isNonZeroAddress(body.asset) ||
    body.contract === body.asset ||
    typeof body.abiSha256 !== "string" ||
    !sha256Ref.test(body.abiSha256)
  ) {
    return undefined;
  }
  let token: DeploymentConfigToken | undefined;
  if (Object.hasOwn(body, "token")) {
    token = parseToken(body.token);
    if (!token) return undefined;
  }
  let rpc: string | undefined;
  if (Object.hasOwn(body, "rpc")) {
    if (!readServer(body.rpc)) return undefined;
    rpc = body.rpc;
  }
  return {
    v: 1,
    issuedAt: body.issuedAt,
    expiresAt: body.expiresAt,
    sequence: body.sequence,
    chainId: body.chainId,
    contract: body.contract,
    asset: body.asset,
    ...(token !== undefined ? { token } : {}),
    ...(rpc !== undefined ? { rpc } : {}),
    abiSha256: body.abiSha256,
  };
}

/** Encodes a valid DeploymentConfig into the exact compact canonical JSON text signed by the operator. */
export function canonicalDeploymentConfigPayload(config: DeploymentConfig): string {
  const checked = parseCanonicalConfig(config);
  if (!checked) fail("DEPLOYMENT_CONFIG_SHAPE");
  if (checked.expiresAt <= checked.issuedAt || checked.expiresAt - checked.issuedAt > longestValidity) {
    fail("DEPLOYMENT_CONFIG_TIME");
  }
  return JSON.stringify(checked);
}

/**
 * Verifies an operator-signed deployment config envelope. Throws DeploymentConfigError with code
 * DEPLOYMENT_CONFIG_SHAPE, DEPLOYMENT_CONFIG_SIGNATURE, DEPLOYMENT_CONFIG_ABI,
 * DEPLOYMENT_CONFIG_TIME, or DEPLOYMENT_CONFIG_ROLLBACK.
 *
 * `lastSequence` is the newest sequence previously accepted (0 for none); the same sequence may be
 * read again, while any decrease is refused as a rollback.
 */
export function readDeploymentConfig(
  raw: string,
  trust: DeploymentConfigTrust,
  now: number,
  lastSequence: number,
): DeploymentConfig {
  if (
    typeof raw !== "string" ||
    utf8Encode(raw).length > deploymentConfigLimit ||
    !trust ||
    typeof trust !== "object" ||
    typeof trust.operator !== "string" ||
    !operatorRef.test(trust.operator) ||
    /^0x0+$/i.test(trust.operator) ||
    !isPositiveSafeInt(now) ||
    !isNonNegativeSafeInt(lastSequence)
  ) {
    fail("DEPLOYMENT_CONFIG_SHAPE");
  }

  let allowedAbi: readonly string[];
  if (trust.allowedAbiSha256 !== undefined) {
    if (
      !Array.isArray(trust.allowedAbiSha256) ||
      !trust.allowedAbiSha256.every((hash) => typeof hash === "string" && sha256Ref.test(hash))
    ) {
      fail("DEPLOYMENT_CONFIG_SHAPE");
    }
    allowedAbi = trust.allowedAbiSha256;
  } else {
    allowedAbi = knownDeploymentAbiSha256;
  }

  let payload: string;
  let signature: string;
  try {
    const envelope: unknown = JSON.parse(raw);
    if (
      !hasOnlyKeys(envelope, ["payload", "signature"]) ||
      typeof envelope.payload !== "string" ||
      envelope.payload.length === 0 ||
      typeof envelope.signature !== "string" ||
      !sigHexRef.test(envelope.signature)
    ) {
      fail("DEPLOYMENT_CONFIG_SHAPE");
    }
    payload = envelope.payload;
    signature = envelope.signature;
  } catch (error) {
    if (error instanceof DeploymentConfigError) throw error;
    fail("DEPLOYMENT_CONFIG_SHAPE");
  }

  let signer: string;
  try {
    signer = recoverSigner(deploymentConfigDigest(payload), hexToBytes(signature));
  } catch {
    fail("DEPLOYMENT_CONFIG_SIGNATURE");
  }
  if (signer.toLowerCase() !== trust.operator.toLowerCase()) {
    fail("DEPLOYMENT_CONFIG_SIGNATURE");
  }

  let parsedBody: unknown;
  try {
    parsedBody = JSON.parse(payload);
  } catch {
    fail("DEPLOYMENT_CONFIG_SHAPE");
  }

  const config = parseCanonicalConfig(parsedBody);
  if (!config || JSON.stringify(config) !== payload) {
    fail("DEPLOYMENT_CONFIG_SHAPE");
  }
  if (!allowedAbi.includes(config.abiSha256)) {
    fail("DEPLOYMENT_CONFIG_ABI");
  }
  if (
    config.expiresAt <= config.issuedAt ||
    config.expiresAt - config.issuedAt > longestValidity ||
    config.issuedAt > now + clockAllowance ||
    config.expiresAt <= now
  ) {
    fail("DEPLOYMENT_CONFIG_TIME");
  }
  if (config.sequence < lastSequence) {
    fail("DEPLOYMENT_CONFIG_ROLLBACK");
  }
  return config;
}
