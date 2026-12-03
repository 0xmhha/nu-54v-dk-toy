// Strict Zod schemas, Result pattern, V2 binary wire codecs, and multichain address formatters
// for the NU-54V-DK C-HAL Simulator Bridge. Zero `any`, erasable TypeScript syntax only.

import { createHash } from "node:crypto";
import { z } from "zod";

/* ---- Result Pattern & Structured Error Hierarchy ---- */

export type Result<T, E = SimBridgeError> =
  | { readonly ok: true; readonly value: T }
  | { readonly ok: false; readonly error: E };

export type SimErrorCode =
  | "INVALID_JSON"
  | "VALIDATION_ERROR"
  | "INVALID_HEX"
  | "IPC_NOT_RUNNING"
  | "IPC_TIMEOUT"
  | "IPC_CLOSED"
  | "IPC_PROTOCOL_ERROR"
  | "C_CORE_ERROR"
  | "REFUSED_NON_LOOPBACK_HOST"
  | "PAYLOAD_TOO_LARGE";

export class SimBridgeError extends Error {
  readonly code: SimErrorCode;
  readonly httpStatus: number;
  readonly retryable: boolean;
  readonly context: Record<string, unknown> | undefined;

  constructor(
    message: string,
    code: SimErrorCode,
    httpStatus = 400,
    retryable = false,
    context?: Record<string, unknown>,
  ) {
    super(message);
    this.name = "SimBridgeError";
    this.code = code;
    this.httpStatus = httpStatus;
    this.retryable = retryable;
    this.context = context;
  }
}

export function ok<T>(value: T): Result<T, SimBridgeError> {
  return { ok: true, value };
}

export function err<T = never>(error: SimBridgeError): Result<T, SimBridgeError> {
  return { ok: false, error };
}

/* ---- Frozen Hardware Wallet V2 Constants ---- */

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
  RETURN_V2: 0x87,
  RETURN_EVM: 0x88,
  RETURN_BTC: 0x89,
  PIN_CHANGE: 0x8a,
  SET_BTC_RETURN: 0x8b,
  HW_TELEMETRY: 0x8c,
  MODE_LIFECYCLE: 0x8d,
} as const;

export const TELEMETRY_SUBOP = {
  SNAPSHOT: 0,
  SUBSCRIBE: 1,
  UNSUBSCRIBE: 2,
} as const;

export const DEVICE_MODE = {
  FACTORY: 0,
  RENTAL: 1,
  PERSONAL: 2,
} as const;

export type DeviceMode = (typeof DEVICE_MODE)[keyof typeof DEVICE_MODE];

export const SIM_FAULT_REQUESTS = [
  "none",
  "power_loss_during_wipe",
  "storage_refuse_erase",
  "pin_lock_trigger",
  "ble_drop_frame",
  "clock_skew",
  "reboot",
] as const;

export type SimFaultRequest = (typeof SIM_FAULT_REQUESTS)[number];

/* ---- Zod Runtime Schemas for External Inputs ---- */

export const ButtonRequestSchema = z.object({
  button: z.union([z.literal(1), z.literal(2), z.literal(3), z.literal(4)]),
  action: z.enum(["press", "release", "tap", "chord"]),
  holdMs: z.number().finite().min(0).max(60_000).optional(),
  buttons: z
    .tuple([
      z.union([z.literal(1), z.literal(2), z.literal(3), z.literal(4)]),
      z.union([z.literal(1), z.literal(2), z.literal(3), z.literal(4)]),
    ])
    .refine(([a, b]) => a !== b, { message: "Chord buttons must be distinct" })
    .optional(),
});
export type ButtonRequest = z.infer<typeof ButtonRequestSchema>;

export const PinRequestSchema = z.object({
  pin: z.string().regex(/^\d{4,8}$/, "INVALID_PIN_FORMAT"),
});
export type PinRequest = z.infer<typeof PinRequestSchema>;

export const FaultRequestSchema = z.object({
  fault: z.enum(SIM_FAULT_REQUESTS),
  clockSkewSec: z.number().finite().int().min(-86400 * 365).max(86400 * 365).optional(),
  writeCutAfter: z.number().finite().int().min(0).max(16).optional(),
});
export type FaultRequest = z.infer<typeof FaultRequestSchema>;

export const OpcodeRequestSchema = z.object({
  hex: z.string().min(2),
});
export type OpcodeRequest = z.infer<typeof OpcodeRequestSchema>;

export const V1NusRequestSchema = z.object({
  action: z.enum(["connect", "disconnect", "rx", "button"]).optional(),
  linkId: z.number().int().min(0).max(1).optional(),
  mtu: z.number().int().min(23).max(517).optional(),
  bonded: z.boolean().optional(),
  listening: z.boolean().optional(),
  fragmentHex: z.string().min(2).optional(),
  cborHex: z.string().min(2).optional(),
  approve: z.boolean().optional(),
});
export type V1NusRequest = z.infer<typeof V1NusRequestSchema>;

export const TickRequestSchema = z.object({
  deltaMs: z.number().int().min(0).max(3_600_000),
});
export type TickRequest = z.infer<typeof TickRequestSchema>;

export const WsJsonMessageSchema = z.discriminatedUnion("type", [
  z.object({ type: z.literal("subscribeTelemetry") }),
  z.object({ type: z.literal("unsubscribeTelemetry") }),
  z.object({
    type: z.literal("opcode"),
    id: z.string().min(1).max(128).optional(),
    hex: z.string().min(2),
  }),
  z.object({
    type: z.literal("button"),
    button: z.union([z.literal(1), z.literal(2), z.literal(3), z.literal(4)]),
    action: z.enum(["press", "release", "tap", "chord"]),
    holdMs: z.number().finite().min(0).max(60_000).optional(),
    buttons: z
      .tuple([
        z.union([z.literal(1), z.literal(2), z.literal(3), z.literal(4)]),
        z.union([z.literal(1), z.literal(2), z.literal(3), z.literal(4)]),
      ])
      .optional(),
  }),
]);
export type WsJsonMessage = z.infer<typeof WsJsonMessageSchema>;

/* ---- Hex Utilities ---- */

export function bytesToHex(bytes: Uint8Array, prefix0x = false): string {
  const hex = Buffer.from(bytes.buffer, bytes.byteOffset, bytes.byteLength).toString("hex");
  return prefix0x ? `0x${hex}` : hex;
}

export function parseHexStrict(input: string): Result<Uint8Array, SimBridgeError> {
  const trimmed = input.trim();
  const clean = trimmed.startsWith("0x") || trimmed.startsWith("0X") ? trimmed.slice(2) : trimmed;
  if (clean.length === 0 || clean.length % 2 !== 0 || !/^[0-9a-fA-F]+$/.test(clean)) {
    return err(new SimBridgeError("INVALID_HEX", "INVALID_HEX", 400));
  }
  const out = new Uint8Array(clean.length / 2);
  for (let i = 0; i < out.length; i++) {
    out[i] = Number.parseInt(clean.slice(i * 2, i * 2 + 2), 16);
  }
  return ok(out);
}

/* ---- 24B 0x8c Telemetry & 75B 0x7f Status Decoders ---- */

export interface DecodedTelemetry {
  readonly deviceMode: DeviceMode;
  readonly swRawMask: number;
  readonly swDebouncedMask: number;
  readonly swChordMask: number;
  readonly lastHoldMs: number;
  readonly ledActiveMask: number;
  readonly ledPatternId: number;
  readonly situationId: number;
  readonly pinFailCount: number;
  readonly pinLockedState: number;
  readonly pinWaitRemSec: number;
  readonly bleEpoch: number;
  readonly progressPct: number;
  readonly uptimeMs: string;
}

export function decodeTelemetryHex(frameHex: string): Result<DecodedTelemetry, SimBridgeError> {
  const parsed = parseHexStrict(frameHex);
  if (!parsed.ok) return parsed;
  const raw = parsed.value;
  if (raw.length !== 24 || raw[0] !== HW_V2_OPCODES.HW_TELEMETRY) {
    return err(new SimBridgeError("INVALID_TELEMETRY_FRAME", "IPC_PROTOCOL_ERROR", 500));
  }
  const view = new DataView(raw.buffer, raw.byteOffset, raw.byteLength);
  const mode = raw[1] ?? 0;
  if (mode > 2) {
    return err(new SimBridgeError("INVALID_TELEMETRY_MODE", "IPC_PROTOCOL_ERROR", 500));
  }
  return ok({
    deviceMode: mode as DeviceMode,
    swRawMask: raw[2] ?? 0,
    swDebouncedMask: raw[3] ?? 0,
    swChordMask: raw[4] ?? 0,
    lastHoldMs: view.getUint16(5),
    ledActiveMask: raw[7] ?? 0,
    ledPatternId: raw[8] ?? 0,
    situationId: raw[9] ?? 0,
    pinFailCount: raw[10] ?? 0,
    pinLockedState: raw[11] ?? 0,
    pinWaitRemSec: view.getUint16(12),
    bleEpoch: raw[14] ?? 0,
    progressPct: raw[15] ?? 0,
    uptimeMs: view.getBigUint64(16).toString(),
  });
}

export interface DecodedSpendingStatus {
  readonly evmReturnSet: boolean;
  readonly primaryAccount: string;
  readonly evmReturnAddress: string;
  readonly perPayment: string;
  readonly daily: string;
  readonly pinWait: number;
  readonly orderOpen: boolean;
  readonly leftToday: string;
  readonly capabilities: number;
  readonly deviceMode: DeviceMode;
  readonly pinFailCount: number;
  readonly btcReturnScriptLen: number;
}

export function decodeSpendingStatusHex(statusHex: string): Result<DecodedSpendingStatus, SimBridgeError> {
  const parsed = parseHexStrict(statusHex);
  if (!parsed.ok) return parsed;
  const raw = parsed.value;
  if (raw.length !== 75 || raw[0] !== HW_V2_OPCODES.SPEND_STATUS) {
    return err(new SimBridgeError("INVALID_STATUS_V2_FRAME", "IPC_PROTOCOL_ERROR", 500));
  }
  const view = new DataView(raw.buffer, raw.byteOffset, raw.byteLength);
  const mode = raw[72] ?? 0;
  return ok({
    evmReturnSet: raw[1] === 1,
    primaryAccount: bytesToHex(raw.subarray(2, 22), true),
    evmReturnAddress: bytesToHex(raw.subarray(22, 42), true),
    perPayment: view.getBigUint64(42).toString(),
    daily: view.getBigUint64(50).toString(),
    pinWait: view.getUint32(58),
    orderOpen: raw[62] === 1,
    leftToday: view.getBigUint64(63).toString(),
    capabilities: raw[71] ?? 0,
    deviceMode: (mode <= 2 ? mode : 0) as DeviceMode,
    pinFailCount: raw[73] ?? 0,
    btcReturnScriptLen: raw[74] ?? 0,
  });
}

/* ---- Multichain Address Formatters (BTC Bech32 tb1q..., Solana Base58, XRPL r...) ---- */

const BECH32_CHARSET = "qpzry9x8gf2tvdw0s3jn54khce6mua7l";
const BASE58_BTC = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz";
const BASE58_XRPL = "rpshnaf39wBUDNEGHJKLM4PQRST7VWXYZ2bcdeCg65jkm8oFqi1tuvAxyz";

function bech32Polymod(values: readonly number[]): number {
  const gen = [0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3] as const;
  let chk = 1;
  for (const v of values) {
    const b = chk >>> 25;
    chk = ((chk & 0x1ffffff) << 5) ^ v;
    for (let i = 0; i < 5; i++) {
      const g = gen[i];
      if (g !== undefined && ((b >>> i) & 1) !== 0) chk ^= g;
    }
  }
  return chk;
}

function bech32HrpExpand(hrp: string): number[] {
  const out: number[] = [];
  for (let i = 0; i < hrp.length; i++) out.push(hrp.charCodeAt(i) >>> 5);
  out.push(0);
  for (let i = 0; i < hrp.length; i++) out.push(hrp.charCodeAt(i) & 31);
  return out;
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
  const data = [0, ...convertBits(hash20, 8, 5, true)];
  const polymod = bech32Polymod([...bech32HrpExpand(hrp), ...data, 0, 0, 0, 0, 0, 0]) ^ 1;
  const checksum: number[] = [];
  for (let i = 0; i < 6; i++) checksum.push((polymod >>> (5 * (5 - i))) & 31);
  return `${hrp}1${[...data, ...checksum].map((v) => BECH32_CHARSET[v] ?? "").join("")}`;
}

function encodeBase58(bytes: Uint8Array, alphabet: string): string {
  let zeros = 0;
  while (zeros < bytes.length && bytes[zeros] === 0) zeros++;
  let n = 0n;
  for (const b of bytes) n = (n << 8n) | BigInt(b);
  const chars: string[] = [];
  while (n > 0n) {
    const rem = Number(n % 58n);
    n /= 58n;
    chars.push(alphabet[rem] ?? "");
  }
  for (let i = 0; i < zeros; i++) chars.push(alphabet[0] ?? "");
  return chars.reverse().join("");
}

export function encodeSolanaAddress(pub32: Uint8Array): string {
  return encodeBase58(pub32, BASE58_BTC);
}

export function encodeXrplAddress(hash20: Uint8Array): string {
  const payload = new Uint8Array(21);
  payload[0] = 0x00;
  payload.set(hash20, 1);
  const h1 = createHash("sha256").update(payload).digest();
  const h2 = createHash("sha256").update(h1).digest();
  const full = new Uint8Array(25);
  full.set(payload, 0);
  full.set(h2.subarray(0, 4), 21);
  return encodeBase58(full, BASE58_XRPL);
}

export function formatAccountAddress(chainCode: number, hashHex: string): string {
  const parsed = parseHexStrict(hashHex);
  if (!parsed.ok || parsed.value.length !== 20) return `0x${hashHex}`;
  if (chainCode === 3) return encodeBech32P2wpkh(parsed.value, "tb");
  return `0x${hashHex.toLowerCase()}`;
}
