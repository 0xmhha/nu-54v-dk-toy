// NU-54V-DK C-HAL Firmware-Parity Simulator HTTP + RFC 6455 WebSocket + Browser UI Bridge.
//
// 100% drop-in wire-compatible with `packages/device-sim/scripts/serve-v2.ts` AND P02 `SimV2BridgeClient`,
// backed by the ACTUAL compiled P01 C firmware core binary (`build/nu54_fw_sim`) over NDJSON stdio!

import { createHash, generateKeyPairSync, type KeyObject } from "node:crypto";
import { readFileSync } from "node:fs";
import { createServer, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import { resolve } from "node:path";
import type { Duplex } from "node:stream";
import { pathToFileURL } from "node:url";
import { parseArgs } from "node:util";
import {
  CProcessClient,
  type CAdvSnapshot,
  type CProcessClientOptions,
  type CStateReply,
} from "./cProcessClient.ts";
import {
  ButtonRequestSchema,
  bytesToHex,
  decodeSpendingStatusHex,
  decodeTelemetryHex,
  encodeSolanaAddress,
  encodeXrplAddress,
  FaultRequestSchema,
  formatAccountAddress,
  HW_V2_OPCODES,
  OpcodeRequestSchema,
  parseHexStrict,
  PinRequestSchema,
  SimBridgeError,
  TELEMETRY_SUBOP,
  TickRequestSchema,
  WsJsonMessageSchema,
  type Result,
} from "./protocolCodec.ts";
import {
  attachOwnerGattWs,
  OwnerInteractionHub,
  OwnerStateStore,
  type OwnerGattWsHandle,
} from "./ownerGattSession.ts";
import { createOwnerPki, type OwnerPkiBundle } from "./ownerPki.ts";
import { handleV1NusPayload } from "./v1NusRouter.ts";

const WS_GUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11";
const MAX_HTTP_BODY_BYTES = 64 * 1024;
const MAX_WS_FRAME_BYTES = 64 * 1024;
const DEFAULT_HOST = "127.0.0.1";
const DEFAULT_PORT = 8092;
const BRIDGE_VERSION = "3.1";
const LOOPBACK_HOSTS = new Set(["127.0.0.1", "::1", "localhost"]);
const ED25519_SPKI_PREFIX = Uint8Array.of(0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x03, 0x21, 0x00);

export interface WsFrame {
  readonly fin: boolean;
  readonly opcode: number;
  readonly payload: Uint8Array;
}

export interface HttpResponseData {
  readonly status: number;
  readonly headers: Record<string, string>;
  readonly body: string;
}

export interface SimBridgeServerOptions {
  readonly host?: string;
  readonly port?: number;
  readonly allowNonLoopback?: boolean;
  readonly binaryPath?: string;
  readonly flashPath?: string;
  readonly hwUidHex?: string;
  readonly operatorKeyPair?: { publicKey: KeyObject; privateKey: KeyObject };
  readonly operatorPubHex?: string;
  readonly returnVaultHex?: string;
  readonly seedHex?: string;
  readonly identitySeedHex?: string;
  readonly defaultPin?: string;
  readonly nowSec?: number;
  readonly tickIntervalMs?: number;
  readonly requestTimeoutMs?: number;
}

export interface SimBridgeServerHandle {
  readonly server: Server;
  readonly client: CProcessClient;
  readonly operatorKeyPair: { publicKey: KeyObject; privateKey: KeyObject } | null;
  readonly operatorPubHex: string;
  readonly ownerPki: OwnerPkiBundle | null;
  readonly host: string;
  readonly port: number;
  start: () => Promise<Result<{ host: string; port: number }, SimBridgeError>>;
  listen: () => Promise<{ host: string; port: number }>;
  close: () => Promise<void>;
  handleHttp: (method: string, url: string, rawBody?: string) => Promise<HttpResponseData>;
  attachWsStream: (stream: Duplex, channel?: "v2" | "v1" | "owner-gatt") => () => void;
  wsClientsCount: () => number;
}

interface WsClient {
  readonly stream: Duplex;
  readonly channel: "v2" | "v1" | "owner-gatt";
  telemetrySubscribed: boolean;
  rxBuffer: Buffer;
  closed: boolean;
  ownerGattHandle: OwnerGattWsHandle | null;
  cleanup: () => void;
}

function exportRawEd25519PubHex(pubKey: KeyObject): string {
  const der = pubKey.export({ type: "spki", format: "der" });
  const bytes = new Uint8Array(der.buffer, der.byteOffset, der.byteLength);
  if (bytes.length !== 44) return "";
  for (let i = 0; i < ED25519_SPKI_PREFIX.length; i++) {
    if (bytes[i] !== ED25519_SPKI_PREFIX[i]) return "";
  }
  return bytesToHex(bytes.subarray(12, 44), false);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function safeParseJsonObject(rawBody: string): Result<Record<string, unknown>, SimBridgeError> {
  if (!rawBody.trim()) return { ok: true, value: {} };
  let parsed: unknown;
  try {
    parsed = JSON.parse(rawBody);
  } catch {
    return { ok: false, error: new SimBridgeError("INVALID_JSON", "INVALID_JSON", 400) };
  }
  if (!isRecord(parsed)) {
    return { ok: false, error: new SimBridgeError("JSON_OBJECT_REQUIRED", "VALIDATION_ERROR", 400) };
  }
  return { ok: true, value: parsed };
}

function jsonResp(status: number, body: Record<string, unknown>): HttpResponseData {
  return {
    status,
    headers: {
      "content-type": "application/json; charset=utf-8",
      "access-control-allow-origin": "*",
      "access-control-allow-methods": "GET, POST, OPTIONS",
      "access-control-allow-headers": "content-type",
      "cache-control": "no-store",
    },
    body: JSON.stringify(body),
  };
}

function loadUiHtml(): string {
  const uiPath = resolve(import.meta.dirname, "ui.html");
  return readFileSync(uiPath, "utf8");
}

/* ---- RFC 6455 WebSocket Framing (exported for tests) ---- */

export function computeWsAccept(secWebSocketKey: string): string {
  return createHash("sha1").update(secWebSocketKey.trim() + WS_GUID).digest("base64");
}

export function encodeWsFrame(opcode: number, payload: Uint8Array, maskKey?: Uint8Array): Buffer {
  const len = payload.length;
  const masked = maskKey !== undefined && maskKey.length === 4;
  let headerLen = 2;
  if (len >= 126 && len <= 0xffff) headerLen += 2;
  else if (len > 0xffff) headerLen += 8;
  if (masked) headerLen += 4;

  const out = Buffer.allocUnsafe(headerLen + len);
  out[0] = 0x80 | (opcode & 0x0f);
  let offset = 2;
  if (len < 126) {
    out[1] = (masked ? 0x80 : 0x00) | len;
  } else if (len <= 0xffff) {
    out[1] = (masked ? 0x80 : 0x00) | 126;
    out.writeUInt16BE(len, 2);
    offset = 4;
  } else {
    out[1] = (masked ? 0x80 : 0x00) | 127;
    out.writeBigUInt64BE(BigInt(len), 2);
    offset = 10;
  }

  if (masked && maskKey) {
    out[offset] = maskKey[0] ?? 0;
    out[offset + 1] = maskKey[1] ?? 0;
    out[offset + 2] = maskKey[2] ?? 0;
    out[offset + 3] = maskKey[3] ?? 0;
    offset += 4;
    for (let i = 0; i < len; i++) {
      out[offset + i] = (payload[i] ?? 0) ^ (maskKey[i & 3] ?? 0);
    }
  } else {
    out.set(payload, offset);
  }
  return out;
}

export function decodeWsFrames(
  chunk: Buffer,
  requireMasked: boolean,
): Result<{ frames: WsFrame[]; rest: Buffer }, SimBridgeError> {
  const frames: WsFrame[] = [];
  let offset = 0;

  while (offset + 2 <= chunk.length) {
    const b0 = chunk[offset] ?? 0;
    const b1 = chunk[offset + 1] ?? 0;
    const fin = (b0 & 0x80) !== 0;
    const opcode = b0 & 0x0f;
    const masked = (b1 & 0x80) !== 0;
    if (requireMasked && !masked) {
      return { ok: false, error: new SimBridgeError("WS_CLIENT_UNMASKED", "VALIDATION_ERROR", 400) };
    }

    let len = b1 & 0x7f;
    let pos = offset + 2;
    if (len === 126) {
      if (pos + 2 > chunk.length) break;
      len = chunk.readUInt16BE(pos);
      pos += 2;
    } else if (len === 127) {
      if (pos + 8 > chunk.length) break;
      const bigLen = chunk.readBigUInt64BE(pos);
      if (bigLen > BigInt(MAX_WS_FRAME_BYTES)) {
        return { ok: false, error: new SimBridgeError("WS_FRAME_TOO_LARGE", "PAYLOAD_TOO_LARGE", 413) };
      }
      len = Number(bigLen);
      pos += 8;
    }
    if (len > MAX_WS_FRAME_BYTES) {
      return { ok: false, error: new SimBridgeError("WS_FRAME_TOO_LARGE", "PAYLOAD_TOO_LARGE", 413) };
    }

    const maskLen = masked ? 4 : 0;
    if (pos + maskLen + len > chunk.length) break;

    const payload = new Uint8Array(len);
    if (masked) {
      const m = [chunk[pos] ?? 0, chunk[pos + 1] ?? 0, chunk[pos + 2] ?? 0, chunk[pos + 3] ?? 0];
      pos += 4;
      for (let i = 0; i < len; i++) {
        payload[i] = (chunk[pos + i] ?? 0) ^ (m[i & 3] ?? 0);
      }
    } else {
      payload.set(chunk.subarray(pos, pos + len));
    }
    offset = pos + len;
    frames.push({ fin, opcode, payload });
  }

  return { ok: true, value: { frames, rest: chunk.subarray(offset) } };
}

/* ---- State Formatter (100% compatible with serve-v2.ts + P02 SimV2BridgeClient + Browser UI) ---- */

function formatStatePayload(cState: CStateReply): Record<string, unknown> {
  const telRes = decodeTelemetryHex(cState.frameHex);
  const tel = telRes.ok ? telRes.value : null;

  let statusObj: Record<string, unknown> | null = null;
  if (cState.statusHex !== null) {
    const stRes = decodeSpendingStatusHex(cState.statusHex);
    if (stRes.ok) {
      statusObj = { ...stRes.value };
    }
  }

  const accounts = cState.accounts.map((a) => ({
    chainCode: a.chainCode,
    index: a.index,
    publicKeyHex: a.publicKeyHex,
    hashHex: a.hashHex,
    address: formatAccountAddress(a.chainCode, a.hashHex),
  }));

  let solanaAddress: string | null = null;
  if (cState.multichain.solanaPubHex !== null) {
    const parsed = parseHexStrict(cState.multichain.solanaPubHex);
    if (parsed.ok && parsed.value.length === 32) {
      solanaAddress = encodeSolanaAddress(parsed.value);
    }
  }

  let xrplAddress: string | null = null;
  if (cState.multichain.xrplHashHex !== null) {
    const parsed = parseHexStrict(cState.multichain.xrplHashHex);
    if (parsed.ok && parsed.value.length === 20) {
      xrplAddress = encodeXrplAddress(parsed.value);
    }
  }

  const evmAcct = accounts.find((a) => a.chainCode === 1 && a.index === 0)?.address ?? null;
  const sepoliaAcct = accounts.find((a) => a.chainCode === 2 && a.index === 0)?.address ?? evmAcct;
  const btcAcct = accounts.find((a) => a.chainCode === 3 && a.index === 0)?.address ?? null;

  return {
    status: statusObj,
    telemetry: tel,
    frameHex: cState.frameHex,
    faultMode: cState.faultMode,
    activeFaults: cState.activeFaults,
    identityPubHex: cState.identityPubHex,
    operatorPubHex: cState.operatorPubHex,
    accounts,
    returnAddresses: cState.returnAddresses,
    wipeJournalPending: cState.wipeJournalPending,
    bootFailedClosed: cState.bootFailedClosed,
    hasWallet: cState.hasWallet,
    adv: cState.adv,
    flash: cState.flash,
    multichain: {
      stablenet8283: evmAcct,
      sepolia11155111: sepoliaAcct,
      bitcoinTestnet: btcAcct,
      solana: solanaAddress,
      xrpl: xrplAddress,
    },
    masterFingerprint: cState.masterFingerprint,
    rentalGen: cState.rentalGen,
    clockSkewSec: cState.clockSkewSec,
    engine: cState.engine,
  };
}

/* ---- Bridge Server Factory ---- */

export function createSimBridgeServer(options: SimBridgeServerOptions = {}): SimBridgeServerHandle {
  const host = options.host ?? DEFAULT_HOST;
  if (!options.allowNonLoopback && !LOOPBACK_HOSTS.has(host)) {
    throw new SimBridgeError(`REFUSED_NON_LOOPBACK_HOST:${host}`, "REFUSED_NON_LOOPBACK_HOST", 400);
  }
  let boundPort = options.port ?? DEFAULT_PORT;

  let operatorKeyPair: { publicKey: KeyObject; privateKey: KeyObject } | null = options.operatorKeyPair ?? null;
  let operatorPubHex = options.operatorPubHex ?? "";
  if (!operatorPubHex) {
    if (!operatorKeyPair) {
      operatorKeyPair = generateKeyPairSync("ed25519");
    }
    operatorPubHex = exportRawEd25519PubHex(operatorKeyPair.publicKey);
  }

  const clientOpts: CProcessClientOptions = {
    operatorPubHex,
    defaultPin: options.defaultPin ?? "1593",
    ...(options.binaryPath !== undefined ? { binaryPath: options.binaryPath } : {}),
    ...(options.flashPath !== undefined ? { flashPath: options.flashPath } : {}),
    ...(options.hwUidHex !== undefined ? { hwUidHex: options.hwUidHex } : {}),
    ...(options.returnVaultHex !== undefined ? { returnVaultHex: options.returnVaultHex } : {}),
    ...(options.seedHex !== undefined ? { seedHex: options.seedHex } : {}),
    ...(options.identitySeedHex !== undefined ? { identitySeedHex: options.identitySeedHex } : {}),
    ...(options.nowSec !== undefined ? { nowSec: options.nowSec } : {}),
    ...(options.tickIntervalMs !== undefined ? { tickIntervalMs: options.tickIntervalMs } : {}),
    ...(options.requestTimeoutMs !== undefined ? { requestTimeoutMs: options.requestTimeoutMs } : {}),
  };

  const client = new CProcessClient(clientOpts);
  const wsClients = new Set<WsClient>();
  const ownerInteractionHub = new OwnerInteractionHub();
  const ownerStateStore = new OwnerStateStore(options.flashPath);
  let ownerPki: OwnerPkiBundle | null = null;
  let cachedUiHtml: string | null = null;

  function sendWsText(wsClient: WsClient, obj: Record<string, unknown>): void {
    if (wsClient.closed || wsClient.stream.destroyed || !wsClient.stream.writable) return;
    const buf = Buffer.from(JSON.stringify(obj), "utf8");
    wsClient.stream.write(encodeWsFrame(0x01, buf));
  }

  function sendWsBinary(wsClient: WsClient, bytes: Uint8Array): void {
    if (wsClient.closed || wsClient.stream.destroyed || !wsClient.stream.writable) return;
    wsClient.stream.write(encodeWsFrame(0x02, bytes));
  }

  function broadcastV2Json(msg: Record<string, unknown>, telemetryOnly: boolean): void {
    for (const c of wsClients) {
      if (c.channel !== "v2") continue;
      if (telemetryOnly && !c.telemetrySubscribed) continue;
      sendWsText(c, msg);
    }
  }

  function broadcastV1Json(msg: Record<string, unknown>): void {
    for (const c of wsClients) {
      if (c.channel !== "v1") continue;
      sendWsText(c, msg);
    }
  }

  function syncTelemetrySubscription(): void {
    let anySubscribed = false;
    for (const c of wsClients) {
      if (c.channel === "v2" && c.telemetrySubscribed) {
        anySubscribed = true;
        break;
      }
    }
    if (client.running) {
      void client.subscribeTelemetry(anySubscribed).catch(() => {
        // Ignore transient disconnect error.
      });
    }
  }

  const unsubTel = client.onTelemetry((frameHex) => {
    const decoded = decodeTelemetryHex(frameHex);
    if (!decoded.ok) return;
    broadcastV2Json(
      {
        type: "telemetry",
        frameHex,
        decoded: decoded.value,
      },
      true,
    );
  });

  const unsubAdv = client.onAdvChanged((adv: CAdvSnapshot) => {
    const msg: Record<string, unknown> = {
      type: "adv",
      name: adv.name,
      makerHex: adv.makerHex,
      windowOpen: adv.windowOpen,
      windowRemainingSec: adv.windowRemainingSec,
      set: adv.set,
      advertising: adv.advertising,
      disabled: adv.disabled,
    };
    broadcastV2Json(msg, false);
    broadcastV1Json(msg);
  });

  const unsubPin = client.onPinPrompt((ev) => {
    broadcastV2Json(
      {
        type: "pinPrompt",
        required: ev.required,
        mode: ev.mode,
        pinWait: ev.pinWait,
        pinFailCount: ev.pinFailCount,
      },
      true,
    );
  });

  const unsubPinProgress = client.onPinProgress((ev) => {
    broadcastV2Json(
      {
        type: "pin_progress",
        state: ev.state,
        entry: ev.entry,
        kept: ev.kept,
        twoPass: ev.twoPass,
        notifyV2: ev.notifyV2,
        ...(ev.currentDigit !== undefined ? { currentDigit: ev.currentDigit } : {}),
        ...(ev.action !== undefined ? { action: ev.action } : {}),
        ...(ev.error !== undefined ? { error: ev.error } : {}),
      },
      false,
    );
  });

  const unsubLed = client.onLedChanged((ev) => {
    broadcastV2Json(
      {
        type: "ledChanged",
        ledMask: ev.ledMask,
        patternId: ev.patternId,
      },
      true,
    );
  });

  const unsubV1Tx = client.onV1Tx((tx) => {
    broadcastV1Json({
      type: "v1_tx",
      linkId: tx.linkId,
      role: tx.role,
      fragmentHex: tx.fragmentHex,
    });
  });

  async function ensureStarted(): Promise<Result<void, SimBridgeError>> {
    if (!client.running) {
      const booted = await client.start();
      if (!booted.ok) return booted;
    }
    if (ownerPki === null) {
      const uid = client.readyBanner?.hwUidHex ?? options.hwUidHex ?? "00".repeat(16);
      ownerPki = createOwnerPki(uid);
    }
    return { ok: true, value: undefined };
  }

  function ensureOwnerGattSession(wsClient: WsClient): OwnerGattWsHandle | null {
    if (wsClient.ownerGattHandle !== null) return wsClient.ownerGattHandle;
    if (ownerPki === null) return null;
    const uid = client.readyBanner?.hwUidHex ?? options.hwUidHex ?? "00".repeat(16);
    const handle = attachOwnerGattWs(
      wsClient.stream,
      (chunk) => sendWsBinary(wsClient, chunk),
      () => {
        if (!wsClient.closed && !wsClient.stream.destroyed && wsClient.stream.writable) {
          wsClient.stream.write(encodeWsFrame(0x08, new Uint8Array(0)));
        }
        wsClient.cleanup();
      },
      {
        client,
        pki: ownerPki,
        hwUidHex: uid,
        ownerStore: ownerStateStore,
        interactionHub: ownerInteractionHub,
      },
    );
    wsClient.ownerGattHandle = handle;
    return handle;
  }

  async function handleHttp(method: string, url: string, rawBody = ""): Promise<HttpResponseData> {
    const pathname = (url.split("?")[0] ?? "/").trim();

    if (method === "OPTIONS") {
      return {
        status: 204,
        headers: {
          "access-control-allow-origin": "*",
          "access-control-allow-methods": "GET, POST, OPTIONS",
          "access-control-allow-headers": "content-type",
        },
        body: "",
      };
    }

    if (method === "GET" && (pathname === "/" || pathname === "/index.html")) {
      if (cachedUiHtml === null) {
        cachedUiHtml = loadUiHtml();
      }
      return {
        status: 200,
        headers: {
          "content-type": "text/html; charset=utf-8",
          "cache-control": "no-store",
          "x-content-type-options": "nosniff",
        },
        body: cachedUiHtml,
      };
    }

    const started = await ensureStarted();
    if (!started.ok) {
      return jsonResp(started.error.httpStatus, { ok: false, error: started.error.message });
    }

    if (method === "GET" && pathname === "/healthz") {
      const h = await client.health();
      if (!h.ok) return jsonResp(h.error.httpStatus, { ok: false, error: h.error.message });
      return jsonResp(200, {
        ok: true,
        version: BRIDGE_VERSION,
        port: boundPort,
        deviceMode: h.value.deviceMode,
        hwUid: h.value.hwUid,
        engine: h.value.engine,
        firmwareCoreModules: h.value.firmwareCoreModules,
        bootFailedClosed: h.value.bootFailedClosed,
        wipeJournalPending: h.value.wipeJournalPending,
        devAuthorityPubHex: ownerPki?.devAuthorityPubHex ?? "",
      });
    }

    if (method === "GET" && pathname === "/v2/sim/state") {
      const st = await client.state();
      if (!st.ok) return jsonResp(st.error.httpStatus, { ok: false, error: st.error.message });
      return jsonResp(200, formatStatePayload(st.value));
    }

    if (method === "GET" && pathname === "/v2/sim/adv") {
      const adv = await client.advState();
      if (!adv.ok) return jsonResp(adv.error.httpStatus, { ok: false, error: adv.error.message });
      return jsonResp(200, { ok: true, adv: adv.value.adv });
    }

    if (method === "GET" && pathname === "/v2/sim/flash") {
      const fl = await client.flashInspect();
      if (!fl.ok) return jsonResp(fl.error.httpStatus, { ok: false, error: fl.error.message });
      return jsonResp(200, { ok: true, flash: fl.value.flash });
    }

    if (method === "POST" && pathname === "/v2/sim/button") {
      const parsedJson = safeParseJsonObject(rawBody);
      if (!parsedJson.ok) return jsonResp(400, { ok: false, error: parsedJson.error.message });
      const check = ButtonRequestSchema.safeParse(parsedJson.value);
      if (!check.success) {
        const rawAction = parsedJson.value.action;
        const rawBtn = parsedJson.value.button;
        let code = "INVALID_BUTTON_REQUEST";
        if (rawBtn !== 1 && rawBtn !== 2 && rawBtn !== 3 && rawBtn !== 4) code = "INVALID_BUTTON";
        else if (rawAction !== "press" && rawAction !== "release" && rawAction !== "tap" && rawAction !== "chord") {
          code = "INVALID_ACTION";
        }
        return jsonResp(400, { ok: false, error: code });
      }
      const res = await client.button(check.data);
      if (!res.ok) return jsonResp(res.error.httpStatus, { ok: false, error: res.error.message });
      ownerInteractionHub.notifyButton(res.value.button, res.value.action, res.value.gesture);
      const tel = decodeTelemetryHex(res.value.frameHex);
      return jsonResp(200, {
        ok: true,
        button: res.value.button,
        action: res.value.action,
        gesture: res.value.gesture,
        telemetry: tel.ok ? tel.value : null,
        frameHex: res.value.frameHex,
        adv: res.value.adv,
      });
    }

    if (method === "POST" && pathname === "/v2/sim/pin") {
      const parsedJson = safeParseJsonObject(rawBody);
      if (!parsedJson.ok) return jsonResp(400, { ok: false, error: parsedJson.error.message });
      const check = PinRequestSchema.safeParse(parsedJson.value);
      if (!check.success) return jsonResp(400, { ok: false, error: "INVALID_PIN_FORMAT" });
      const res = await client.pin(check.data.pin);
      if (!res.ok) return jsonResp(res.error.httpStatus, { ok: false, error: res.error.message });
      ownerInteractionHub.notifyPin(check.data.pin, res.value.result);
      const tel = decodeTelemetryHex(res.value.frameHex);
      return jsonResp(200, {
        ok: true,
        result: res.value.result,
        pinFailCount: res.value.pinFailCount,
        pinWait: res.value.pinWait,
        pinLockedState: res.value.pinLockedState,
        telemetry: tel.ok ? tel.value : null,
        frameHex: res.value.frameHex,
      });
    }

    if (method === "POST" && pathname === "/v2/sim/fault") {
      const parsedJson = safeParseJsonObject(rawBody);
      if (!parsedJson.ok) return jsonResp(400, { ok: false, error: parsedJson.error.message });
      const check = FaultRequestSchema.safeParse(parsedJson.value);
      if (!check.success) return jsonResp(400, { ok: false, error: "INVALID_FAULT" });
      const res = await client.fault(check.data);
      if (!res.ok) {
        return jsonResp(res.error.httpStatus, {
          ok: false,
          error: res.error.message,
          ...(res.error.context ?? {}),
        });
      }
      const tel = decodeTelemetryHex(res.value.frameHex);
      return jsonResp(200, {
        ok: true,
        faultMode: res.value.faultMode,
        activeFaults: res.value.activeFaults,
        deviceMode: res.value.deviceMode,
        wipeJournalPending: res.value.wipeJournalPending,
        bootFailedClosed: res.value.bootFailedClosed,
        ...(res.value.recoveredPendingWipe !== undefined
          ? { recoveredPendingWipe: res.value.recoveredPendingWipe }
          : {}),
        telemetry: tel.ok ? tel.value : null,
        frameHex: res.value.frameHex,
      });
    }

    if (method === "POST" && pathname === "/v2/sim/opcode") {
      const parsedJson = safeParseJsonObject(rawBody);
      if (!parsedJson.ok) return jsonResp(400, { ok: false, error: parsedJson.error.message });
      const check = OpcodeRequestSchema.safeParse(parsedJson.value);
      if (!check.success) return jsonResp(400, { ok: false, error: "HEX_REQUIRED" });
      const hexCheck = parseHexStrict(check.data.hex);
      if (!hexCheck.ok) return jsonResp(400, { ok: false, error: "INVALID_HEX" });
      const res = await client.opcode(bytesToHex(hexCheck.value, false));
      if (!res.ok) return jsonResp(res.error.httpStatus, { ok: false, error: res.error.message });
      return jsonResp(200, {
        ok: true,
        opcode: res.value.opcode,
        replyHex: res.value.replyHex,
      });
    }

    if (method === "POST" && pathname === "/v2/sim/tick") {
      const parsedJson = safeParseJsonObject(rawBody);
      if (!parsedJson.ok) return jsonResp(400, { ok: false, error: parsedJson.error.message });
      const check = TickRequestSchema.safeParse(parsedJson.value);
      if (!check.success) return jsonResp(400, { ok: false, error: "INVALID_TICK" });
      const res = await client.tick(check.data.deltaMs);
      if (!res.ok) return jsonResp(res.error.httpStatus, { ok: false, error: res.error.message });
      const tel = decodeTelemetryHex(res.value.frameHex);
      return jsonResp(200, {
        ok: true,
        uptimeMs: res.value.uptimeMs,
        nowSec: res.value.nowSec,
        telemetry: tel.ok ? tel.value : null,
        frameHex: res.value.frameHex,
      });
    }

    if (method === "POST" && (pathname === "/v1/nus" || pathname === "/v1/nus/rx")) {
      const parsedJson = safeParseJsonObject(rawBody);
      if (!parsedJson.ok) return jsonResp(400, { ok: false, error: parsedJson.error.message });
      const v1Res = await handleV1NusPayload(client, parsedJson.value);
      return jsonResp(v1Res.status, v1Res.body);
    }

    return jsonResp(404, { ok: false, error: "NOT_FOUND" });
  }

  async function handleWsFrame(wsClient: WsClient, frame: WsFrame): Promise<void> {
    if (frame.opcode === 0x08) {
      if (!wsClient.closed && !wsClient.stream.destroyed && wsClient.stream.writable) {
        wsClient.stream.write(encodeWsFrame(0x08, new Uint8Array(0)));
      }
      wsClient.cleanup();
      return;
    }
    if (frame.opcode === 0x09) {
      if (!wsClient.closed && !wsClient.stream.destroyed && wsClient.stream.writable) {
        wsClient.stream.write(encodeWsFrame(0x0a, frame.payload));
      }
      return;
    }
    if (frame.opcode === 0x0a) return;

    const started = await ensureStarted();
    if (!started.ok) {
      sendWsText(wsClient, { type: "error", error: started.error.message });
      return;
    }

    if (wsClient.channel === "owner-gatt") {
      if (frame.opcode === 0x02) {
        const handle = ensureOwnerGattSession(wsClient);
        if (handle === null) {
          wsClient.cleanup();
          return;
        }
        handle.feedBinaryFrame(frame.payload);
      } else {
        wsClient.cleanup();
      }
      return;
    }

    if (wsClient.channel === "v1") {
      if (frame.opcode === 0x01) {
        const parsedJson = safeParseJsonObject(Buffer.from(frame.payload).toString("utf8"));
        if (!parsedJson.ok) {
          sendWsText(wsClient, { type: "error", error: parsedJson.error.message });
          return;
        }
        const v1 = await handleV1NusPayload(client, parsedJson.value);
        sendWsText(wsClient, { type: "v1_reply", ...v1.body });
      } else if (frame.opcode === 0x02) {
        const v1 = await handleV1NusPayload(client, { fragmentHex: bytesToHex(frame.payload, false) });
        sendWsText(wsClient, { type: "v1_reply", ...v1.body });
      }
      return;
    }

    if (frame.opcode === 0x02) {
      // Binary raw V2 opcode payload
      if (frame.payload.length === 2 && frame.payload[0] === HW_V2_OPCODES.HW_TELEMETRY) {
        if (frame.payload[1] === TELEMETRY_SUBOP.SUBSCRIBE) wsClient.telemetrySubscribed = true;
        else if (frame.payload[1] === TELEMETRY_SUBOP.UNSUBSCRIBE) wsClient.telemetrySubscribed = false;
      }
      const res = await client.opcode(bytesToHex(frame.payload, false));
      syncTelemetrySubscription();
      if (!res.ok) {
        sendWsText(wsClient, { type: "error", error: res.error.message });
        return;
      }
      const replyBytes = parseHexStrict(res.value.replyHex);
      if (!replyBytes.ok) {
        sendWsText(wsClient, { type: "error", error: "BAD_C_REPLY_HEX" });
        return;
      }
      sendWsBinary(wsClient, replyBytes.value);
      return;
    }

    if (frame.opcode === 0x01) {
      const text = Buffer.from(frame.payload).toString("utf8");
      const parsedJson = safeParseJsonObject(text);
      if (!parsedJson.ok) {
        sendWsText(wsClient, { type: "error", error: parsedJson.error.message });
        return;
      }
      const check = WsJsonMessageSchema.safeParse(parsedJson.value);
      if (!check.success) {
        const rawId = typeof parsedJson.value.id === "string" ? parsedJson.value.id : undefined;
        const msgType = parsedJson.value.type;
        const errCode = msgType === "opcode" ? "HEX_REQUIRED" : "UNKNOWN_WS_MESSAGE_TYPE";
        sendWsText(wsClient, { type: "error", ...(rawId ? { id: rawId } : {}), error: errCode });
        return;
      }

      const msg = check.data;
      if (msg.type === "subscribeTelemetry") {
        wsClient.telemetrySubscribed = true;
        const sub = await client.subscribeTelemetry(true);
        if (sub.ok) {
          const decoded = decodeTelemetryHex(sub.value.frameHex);
          if (decoded.ok) {
            sendWsText(wsClient, {
              type: "telemetry",
              frameHex: sub.value.frameHex,
              decoded: decoded.value,
            });
          }
        }
        const adv = await client.advState();
        if (adv.ok) {
          sendWsText(wsClient, { type: "adv", ...adv.value.adv });
        }
        return;
      }

      if (msg.type === "unsubscribeTelemetry") {
        wsClient.telemetrySubscribed = false;
        syncTelemetrySubscription();
        sendWsText(wsClient, { type: "unsubscribed" });
        return;
      }

      if (msg.type === "button") {
        const bRes = await client.button(msg);
        if (!bRes.ok) {
          sendWsText(wsClient, { type: "error", error: bRes.error.message });
        } else {
          ownerInteractionHub.notifyButton(bRes.value.button, bRes.value.action, bRes.value.gesture);
        }
        return;
      }

      // msg.type === "opcode"
      const hexCheck = parseHexStrict(msg.hex);
      if (!hexCheck.ok) {
        sendWsText(wsClient, {
          type: "error",
          ...(msg.id ? { id: msg.id } : {}),
          error: "INVALID_HEX",
        });
        return;
      }
      const reqBytes = hexCheck.value;
      if (reqBytes.length === 2 && reqBytes[0] === HW_V2_OPCODES.HW_TELEMETRY) {
        if (reqBytes[1] === TELEMETRY_SUBOP.SUBSCRIBE) wsClient.telemetrySubscribed = true;
        else if (reqBytes[1] === TELEMETRY_SUBOP.UNSUBSCRIBE) wsClient.telemetrySubscribed = false;
      }
      const res = await client.opcode(bytesToHex(reqBytes, false));
      syncTelemetrySubscription();
      if (!res.ok) {
        sendWsText(wsClient, {
          type: "error",
          ...(msg.id ? { id: msg.id } : {}),
          error: res.error.message,
        });
        return;
      }
      sendWsText(wsClient, {
        type: "reply",
        ...(msg.id ? { id: msg.id } : {}),
        opcode: res.value.opcode,
        hex: res.value.replyHex,
      });
    }
  }

  function attachWsStream(stream: Duplex, channel: "v2" | "v1" | "owner-gatt" = "v2"): () => void {
    const wsClient: WsClient = {
      stream,
      channel,
      telemetrySubscribed: false,
      rxBuffer: Buffer.alloc(0),
      closed: false,
      ownerGattHandle: null,
      cleanup: () => {},
    };
    if (channel === "owner-gatt" && ownerPki !== null) {
      ensureOwnerGattSession(wsClient);
    }

    // Serialize frame processing per WS client to preserve strict protocol ordering!
    let frameQueue: Promise<void> = Promise.resolve();

    const onData = (chunk: Buffer | string): void => {
      if (wsClient.closed) return;
      const buf = typeof chunk === "string" ? Buffer.from(chunk) : chunk;
      wsClient.rxBuffer = wsClient.rxBuffer.length === 0 ? buf : Buffer.concat([wsClient.rxBuffer, buf]);
      if (wsClient.rxBuffer.length > MAX_WS_FRAME_BYTES * 2) {
        wsClient.cleanup();
        return;
      }
      const decoded = decodeWsFrames(wsClient.rxBuffer, true);
      if (!decoded.ok) {
        sendWsText(wsClient, { type: "error", error: decoded.error.message });
        wsClient.cleanup();
        return;
      }
      wsClient.rxBuffer = Buffer.from(decoded.value.rest);
      for (const frame of decoded.value.frames) {
        frameQueue = frameQueue
          .then(async () => {
            if (!wsClient.closed) {
              await handleWsFrame(wsClient, frame);
            }
          })
          .catch(() => {
            // Isolate per-frame errors so zero unhandled rejections occur.
          });
      }
    };

    const onClose = (): void => {
      wsClient.cleanup();
    };

    wsClient.cleanup = () => {
      if (wsClient.closed) return;
      wsClient.closed = true;
      wsClients.delete(wsClient);
      if (wsClient.ownerGattHandle !== null) {
        const handle = wsClient.ownerGattHandle;
        wsClient.ownerGattHandle = null;
        handle.close();
      }
      stream.off("data", onData);
      stream.off("close", onClose);
      stream.off("end", onClose);
      stream.off("error", onClose);
      if (!stream.destroyed) stream.destroy();
      syncTelemetrySubscription();
    };

    wsClients.add(wsClient);
    stream.on("data", onData);
    stream.on("close", onClose);
    stream.on("end", onClose);
    stream.on("error", onClose);

    return wsClient.cleanup;
  }

  const server = createServer((req: IncomingMessage, res: ServerResponse) => {
    const method = req.method ?? "GET";
    const url = req.url ?? "/";
    const chunks: Buffer[] = [];
    let totalBytes = 0;
    let aborted = false;

    req.on("data", (chunk: Buffer | string) => {
      if (aborted) return;
      const buf = typeof chunk === "string" ? Buffer.from(chunk) : chunk;
      totalBytes += buf.length;
      if (totalBytes > MAX_HTTP_BODY_BYTES) {
        aborted = true;
        const r = jsonResp(413, { ok: false, error: "PAYLOAD_TOO_LARGE" });
        res.writeHead(r.status, r.headers);
        res.end(r.body);
        req.destroy();
        return;
      }
      chunks.push(buf);
    });

    req.on("end", () => {
      if (aborted) return;
      const rawBody = chunks.length > 0 ? Buffer.concat(chunks).toString("utf8") : "";
      void handleHttp(method, url, rawBody)
        .then((r) => {
          if (!res.writableEnded) {
            res.writeHead(r.status, r.headers);
            res.end(r.body);
          }
        })
        .catch(() => {
          if (!res.writableEnded) {
            const r = jsonResp(500, { ok: false, error: "INTERNAL_BRIDGE_ERROR" });
            res.writeHead(r.status, r.headers);
            res.end(r.body);
          }
        });
    });

    req.on("error", () => {
      aborted = true;
      if (!res.writableEnded) {
        res.writeHead(400, { "content-type": "application/json; charset=utf-8" });
        res.end(JSON.stringify({ ok: false, error: "REQUEST_STREAM_ERROR" }));
      }
    });
  });

  server.on("upgrade", (req: IncomingMessage, socket: Duplex, head: Buffer) => {
    const pathname = (req.url ?? "/").split("?")[0] ?? "/";
    const upgradeHeader = req.headers.upgrade?.toLowerCase();
    const secKey = req.headers["sec-websocket-key"];
    const channel: "v2" | "v1" | "owner-gatt" | null =
      pathname === "/v2/sim"
        ? "v2"
        : pathname === "/v1/nus"
          ? "v1"
          : pathname === "/v2/owner-gatt"
            ? "owner-gatt"
            : null;

    if (channel === null || upgradeHeader !== "websocket" || typeof secKey !== "string" || secKey.length < 16) {
      socket.write("HTTP/1.1 400 Bad Request\r\nConnection: close\r\n\r\n");
      socket.destroy();
      return;
    }

    const accept = computeWsAccept(secKey);
    socket.write(
      "HTTP/1.1 101 Switching Protocols\r\n" +
        "Upgrade: websocket\r\n" +
        "Connection: Upgrade\r\n" +
        `Sec-WebSocket-Accept: ${accept}\r\n\r\n`,
    );
    attachWsStream(socket, channel);
    if (head.length > 0) {
      socket.emit("data", head);
    }
  });

  async function listen(): Promise<{ host: string; port: number }> {
    const started = await ensureStarted();
    if (!started.ok) {
      throw started.error;
    }
    return new Promise<{ host: string; port: number }>((resolveListen, rejectListen) => {
      const onError = (err: Error): void => {
        server.off("listening", onListening);
        rejectListen(err);
      };
      const onListening = (): void => {
        server.off("error", onError);
        const addr = server.address();
        if (addr && typeof addr === "object") boundPort = addr.port;
        resolveListen({ host, port: boundPort });
      };
      server.once("error", onError);
      server.once("listening", onListening);
      server.listen(boundPort, host);
    });
  }

  async function start(): Promise<Result<{ host: string; port: number }, SimBridgeError>> {
    try {
      const bound = await listen();
      return { ok: true, value: bound };
    } catch (e: unknown) {
      if (e instanceof SimBridgeError) return { ok: false, error: e };
      const msg = e instanceof Error ? e.message : String(e);
      return { ok: false, error: new SimBridgeError(msg, "IPC_NOT_RUNNING", 500) };
    }
  }

  async function close(): Promise<void> {
    unsubTel();
    unsubAdv();
    unsubPin();
    unsubPinProgress();
    unsubLed();
    unsubV1Tx();
    for (const c of [...wsClients]) {
      if (!c.closed && !c.stream.destroyed && c.stream.writable) {
        c.stream.write(encodeWsFrame(0x08, new Uint8Array(0)));
      }
      c.cleanup();
    }
    if (server.listening) {
      await new Promise<void>((resolveClose) => {
        server.close(() => resolveClose());
      });
    }
    await client.close();
  }

  return {
    server,
    client,
    operatorKeyPair,
    operatorPubHex,
    get ownerPki(): OwnerPkiBundle | null {
      return ownerPki;
    },
    host,
    get port(): number {
      return boundPort;
    },
    start,
    listen,
    close,
    handleHttp,
    attachWsStream,
    wsClientsCount: () => wsClients.size,
  };
}

/* ---- Standalone CLI Entrypoint ---- */

async function runCli(): Promise<void> {
  const { values } = parseArgs({
    options: {
      host: { type: "string" },
      port: { type: "string" },
      "flash-file": { type: "string" },
      seed: { type: "string" },
      "hw-uid": { type: "string" },
      "operator-pub": { type: "string" },
      "return-vault": { type: "string" },
      "default-pin": { type: "string" },
      "tick-ms": { type: "string" },
    },
    strict: true,
  });

  const host = values.host ?? process.env.NU54_SIM_HOST ?? process.env.NU54_SIM_V2_HOST ?? DEFAULT_HOST;
  const rawPort =
    values.port ?? process.env.NU54_SIM_PORT ?? process.env.NU54_SIM_V2_PORT ?? process.env.PORT ?? String(DEFAULT_PORT);
  const port = Number.parseInt(rawPort, 10);
  if (!Number.isInteger(port) || port < 0 || port > 65535) {
    process.stderr.write(`[p01-sim] invalid port: ${rawPort}\n`);
    process.exit(1);
  }

  const rawTick = values["tick-ms"] ?? process.env.NU54_SIM_TICK_MS ?? "100";
  const tickMs = Number.parseInt(rawTick, 10);

  const flashFile = values["flash-file"] ?? process.env.NU54_SIM_FLASH_FILE;
  const seed = values.seed ?? process.env.NU54_SIM_SEED;
  const hwUid = values["hw-uid"] ?? process.env.NU54_SIM_HW_UID;
  const opPub = values["operator-pub"] ?? process.env.NU54_SIM_OPERATOR_PUB;
  const vault = values["return-vault"] ?? process.env.NU54_SIM_RETURN_VAULT;
  const defaultPin = values["default-pin"] ?? process.env.NU54_SIM_DEFAULT_PIN ?? "1593";

  const bridge = createSimBridgeServer({
    host,
    port,
    defaultPin,
    tickIntervalMs: Number.isInteger(tickMs) && tickMs >= 0 ? tickMs : 100,
    ...(flashFile !== undefined ? { flashPath: flashFile } : {}),
    ...(seed !== undefined ? { seedHex: seed } : {}),
    ...(hwUid !== undefined ? { hwUidHex: hwUid } : {}),
    ...(opPub !== undefined ? { operatorPubHex: opPub } : {}),
    ...(vault !== undefined ? { returnVaultHex: vault } : {}),
  });

  const started = await bridge.start();
  if (!started.ok) {
    process.stderr.write(`[p01-sim] failed to start: ${started.error.message}\n`);
    await bridge.close();
    process.exit(1);
  }

  const banner = bridge.client.readyBanner;
  process.stdout.write(
    `[p01-sim] C-HAL Firmware-Parity Simulator listening on http://${started.value.host}:${started.value.port} ` +
      `(ws://${started.value.host}:${started.value.port}/v2/sim, ws://${started.value.host}:${started.value.port}/v2/owner-gatt, UI: http://${started.value.host}:${started.value.port}/) ` +
      `hwUid=${banner?.hwUidHex ?? "unknown"} authority=${bridge.ownerPki?.devAuthorityPubHex ?? "unknown"} coreModules=53\n`,
  );

  let shuttingDown = false;
  const shutdown = (signal: string): void => {
    if (shuttingDown) return;
    shuttingDown = true;
    process.stdout.write(`[p01-sim] received ${signal}, shutting down...\n`);
    void bridge
      .close()
      .then(() => {
        process.off("SIGINT", onSigInt);
        process.off("SIGTERM", onSigTerm);
        process.exit(0);
      })
      .catch((err: unknown) => {
        process.stderr.write(`[p01-sim] shutdown error: ${err instanceof Error ? err.message : String(err)}\n`);
        process.exit(1);
      });
  };

  const onSigInt = (): void => shutdown("SIGINT");
  const onSigTerm = (): void => shutdown("SIGTERM");
  process.on("SIGINT", onSigInt);
  process.on("SIGTERM", onSigTerm);
}

const isDirectEntry =
  typeof process.argv[1] === "string" && import.meta.url === pathToFileURL(process.argv[1]).href;

if (isDirectEntry) {
  void runCli().catch((err: unknown) => {
    process.stderr.write(`[p01-sim] fatal: ${err instanceof Error ? err.message : String(err)}\n`);
    process.exit(1);
  });
}
