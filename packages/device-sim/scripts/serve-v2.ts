// NU-54V-DK V2 Hardware Simulator Bridge (Design v3.1, Section 2.4).
//
// Exposes deterministic SpendingDeviceV2 over:
// - WebSocket `/v2/sim` (RFC 6455 over node:http + node:crypto; zero external deps)
//   accepting binary raw opcodes or JSON `{type:"opcode", hex}` / `{type:"subscribeTelemetry"}`
//   and pushing live `{type:"telemetry", frameHex, decoded}` (24B 0x8c) + `{type:"pinPrompt", ...}`
// - HTTP control & inspection API on loopback `127.0.0.1:8092`:
//   GET  /healthz
//   GET  /v2/sim/state
//   POST /v2/sim/button
//   POST /v2/sim/pin
//   POST /v2/sim/fault
//   POST /v2/sim/opcode

import { createHash, generateKeyPairSync, type KeyObject } from "node:crypto";
import { createServer, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import type { Duplex } from "node:stream";
import { pathToFileURL } from "node:url";
import { bytesToHex, hexToBytes } from "@nu54/protocol";
import {
  decodeSpendingStatusV2,
  decodeTelemetryFrame,
  DEVICE_MODE,
  HW_V2_OPCODES,
  SpendingDeviceV2,
  SpendingDeviceV2Link,
  TELEMETRY_SUBOP,
  type FaultInjectionKind,
  type HwTelemetrySnapshot,
  type SpendingDeviceV2Config,
} from "../src/index.ts";

const WS_GUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11";
const MAX_HTTP_BODY_BYTES = 64 * 1024;
const MAX_WS_FRAME_BYTES = 64 * 1024;
const DEFAULT_HOST = "127.0.0.1";
const DEFAULT_PORT = 8092;
const BRIDGE_VERSION = "3.1";

const LOOPBACK_HOSTS = new Set(["127.0.0.1", "::1", "localhost"]);
const ALL_FAULTS: readonly FaultInjectionKind[] = [
  "ble_drop_frame",
  "pin_wrong_10x",
  "power_loss_during_wipe",
  "storage_refuse_erase",
  "clock_skew",
];

export type SimFaultRequest =
  | "none"
  | "power_loss_during_wipe"
  | "storage_refuse_erase"
  | "pin_lock_trigger"
  | "ble_drop_frame"
  | "clock_skew"
  | "reboot";

export interface SimV2ServerOptions {
  host?: string;
  port?: number;
  allowNonLoopback?: boolean;
  device?: SpendingDeviceV2;
  deviceConfig?: SpendingDeviceV2Config;
  defaultPin?: string;
}

export interface HttpResponseData {
  status: number;
  headers: Record<string, string>;
  body: string;
}

export interface WsFrame {
  fin: boolean;
  opcode: number;
  payload: Uint8Array;
}

export interface SimV2ServerHandle {
  readonly server: Server;
  readonly device: SpendingDeviceV2;
  readonly link: SpendingDeviceV2Link;
  readonly operatorKeyPair: { publicKey: KeyObject; privateKey: KeyObject } | null;
  readonly host: string;
  port: number;
  listen: () => Promise<{ host: string; port: number }>;
  close: () => Promise<void>;
  handleHttp: (method: string, url: string, rawBody?: string) => HttpResponseData;
  attachWsStream: (stream: Duplex) => () => void;
  wsClientsCount: () => number;
}

interface WsClient {
  stream: Duplex;
  telemetrySubscribed: boolean;
  rxBuffer: Buffer;
  closed: boolean;
  cleanup: () => void;
}

/* ---- Strict runtime validation helpers (zero `any`) ---- */

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function parseHexStrict(input: string): Uint8Array {
  const trimmed = input.trim();
  const clean = trimmed.startsWith("0x") || trimmed.startsWith("0X") ? trimmed.slice(2) : trimmed;
  if (clean.length === 0 || clean.length % 2 !== 0 || !/^[0-9a-fA-F]+$/.test(clean)) {
    throw new Error("INVALID_HEX");
  }
  return hexToBytes(clean);
}

function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

function serializeTelemetry(snap: HwTelemetrySnapshot): Record<string, unknown> {
  return {
    deviceMode: snap.deviceMode,
    swRawMask: snap.swRawMask,
    swDebouncedMask: snap.swDebouncedMask,
    swChordMask: snap.swChordMask,
    lastHoldMs: snap.lastHoldMs,
    ledActiveMask: snap.ledActiveMask,
    ledPatternId: snap.ledPatternId,
    situationId: snap.situationId,
    pinFailCount: snap.pinFailCount,
    pinLockedState: snap.pinLockedState,
    pinWaitRemSec: snap.pinWaitRemSec,
    bleEpoch: snap.bleEpoch,
    progressPct: snap.progressPct,
    uptimeMs: snap.uptimeMs.toString(),
  };
}

/* ---- RFC 6455 WebSocket Framing (exported for deterministic tests) ---- */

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
    out[offset] = maskKey[0];
    out[offset + 1] = maskKey[1];
    out[offset + 2] = maskKey[2];
    out[offset + 3] = maskKey[3];
    offset += 4;
    for (let i = 0; i < len; i++) {
      out[offset + i] = payload[i] ^ maskKey[i & 3];
    }
  } else {
    out.set(payload, offset);
  }
  return out;
}

export function decodeWsFrames(
  chunk: Buffer,
  requireMasked: boolean,
): { frames: WsFrame[]; rest: Buffer } {
  const frames: WsFrame[] = [];
  let offset = 0;

  while (offset + 2 <= chunk.length) {
    const b0 = chunk[offset];
    const b1 = chunk[offset + 1];
    const fin = (b0 & 0x80) !== 0;
    const opcode = b0 & 0x0f;
    const masked = (b1 & 0x80) !== 0;
    if (requireMasked && !masked) {
      throw new Error("WS_CLIENT_UNMASKED");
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
      if (bigLen > BigInt(MAX_WS_FRAME_BYTES)) throw new Error("WS_FRAME_TOO_LARGE");
      len = Number(bigLen);
      pos += 8;
    }
    if (len > MAX_WS_FRAME_BYTES) throw new Error("WS_FRAME_TOO_LARGE");

    const maskLen = masked ? 4 : 0;
    if (pos + maskLen + len > chunk.length) break;

    const payload = new Uint8Array(len);
    if (masked) {
      const m0 = chunk[pos];
      const m1 = chunk[pos + 1];
      const m2 = chunk[pos + 2];
      const m3 = chunk[pos + 3];
      pos += 4;
      const m = [m0, m1, m2, m3];
      for (let i = 0; i < len; i++) {
        payload[i] = chunk[pos + i] ^ m[i & 3];
      }
    } else {
      payload.set(chunk.subarray(pos, pos + len));
    }
    offset = pos + len;
    frames.push({ fin, opcode, payload });
  }

  return { frames, rest: chunk.subarray(offset) };
}

/* ---- Server Factory ---- */

export function createSimV2Server(options: SimV2ServerOptions = {}): SimV2ServerHandle {
  const host = options.host ?? DEFAULT_HOST;
  if (!options.allowNonLoopback && !LOOPBACK_HOSTS.has(host)) {
    throw new Error(`REFUSED_NON_LOOPBACK_HOST:${host}`);
  }
  let boundPort = options.port ?? DEFAULT_PORT;

  let queuedPin: string | null = options.defaultPin ?? "1593";
  let nextPhysicalApprove = true;

  let operatorKeyPair: { publicKey: KeyObject; privateKey: KeyObject } | null = null;
  let device: SpendingDeviceV2;
  if (options.device) {
    device = options.device;
  } else {
    const cfg: SpendingDeviceV2Config = { ...options.deviceConfig };
    if (!cfg.operatorPublicKey) {
      operatorKeyPair = generateKeyPairSync("ed25519");
      cfg.operatorPublicKey = operatorKeyPair.publicKey;
    }
    if (!cfg.confirmPhysical) {
      cfg.confirmPhysical = () => {
        const approve = nextPhysicalApprove;
        nextPhysicalApprove = true;
        device.panel.pressButton(approve ? 1 : 2, 150);
        return approve;
      };
    }
    if (!cfg.promptPin) {
      cfg.promptPin = () => queuedPin;
    }
    device = new SpendingDeviceV2(cfg);
  }

  const link = new SpendingDeviceV2Link(device);
  const wsClients = new Set<WsClient>();
  let primaryFault: SimFaultRequest = "none";

  function sendWsText(client: WsClient, obj: Record<string, unknown>): void {
    if (client.closed || client.stream.destroyed || !client.stream.writable) return;
    const buf = Buffer.from(JSON.stringify(obj), "utf8");
    client.stream.write(encodeWsFrame(0x01, buf));
  }

  function sendWsBinary(client: WsClient, bytes: Uint8Array): void {
    if (client.closed || client.stream.destroyed || !client.stream.writable) return;
    client.stream.write(encodeWsFrame(0x02, bytes));
  }

  function buildTelemetryEvent(frame24: Uint8Array): Record<string, unknown> {
    const decoded = decodeTelemetryFrame(frame24);
    return {
      type: "telemetry",
      frameHex: bytesToHex(frame24, false),
      decoded: serializeTelemetry(decoded),
    };
  }

  function buildPinPromptEvent(required: boolean): Record<string, unknown> {
    return {
      type: "pinPrompt",
      required,
      mode: device.deviceMode,
      pinWait: device.panel.pinWaitValue(),
      pinFailCount: device.panel.pinFailCount,
    };
  }

  function broadcastJson(msg: Record<string, unknown>, telemetryOnly: boolean): void {
    for (const client of wsClients) {
      if (telemetryOnly && !client.telemetrySubscribed) continue;
      sendWsText(client, msg);
    }
  }

  function syncPanelSubscription(): void {
    let anySubscribed = false;
    for (const client of wsClients) {
      if (client.telemetrySubscribed) {
        anySubscribed = true;
        break;
      }
    }
    device.panel.setTelemetrySubscribed(anySubscribed);
  }

  // Subscribe once to live 0x8c telemetry frames via SpendingDeviceV2Link.subscribeTelemetry
  const unsubscribeDeviceTelemetry = link.subscribeTelemetry((frame24) => {
    broadcastJson(buildTelemetryEvent(frame24), true);
  });

  function activeFaultList(): FaultInjectionKind[] {
    return ALL_FAULTS.filter((f) => device.hasFault(f));
  }

  function snapshotState(): Record<string, unknown> {
    const frame24 = device.panel.encodeTelemetry();
    const tel = decodeTelemetryFrame(frame24);
    let statusObj: Record<string, unknown> | null = null;
    if (!device.wipeJournalPending) {
      const raw75 = device.handleOpcode(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS));
      const st = decodeSpendingStatusV2(raw75);
      statusObj = {
        evmReturnSet: st.evmReturnSet,
        primaryAccount: st.primaryAccount,
        evmReturnAddress: st.evmReturnAddress,
        perPayment: st.perPayment.toString(),
        daily: st.daily.toString(),
        pinWait: st.pinWait,
        orderOpen: st.orderOpen,
        leftToday: st.leftToday.toString(),
        capabilities: st.capabilities,
        deviceMode: st.deviceMode,
        pinFailCount: st.pinFailCount,
        btcReturnScriptLen: st.btcReturnScriptLen,
      };
    }

    const accounts = device.getActiveAccounts().map((a) => ({
      chainCode: a.chainCode,
      index: a.index,
      publicKeyHex: bytesToHex(a.publicKey, false),
      hashHex: bytesToHex(a.hash, false),
      address: a.address,
    }));

    const btcScript = device.btcReturnScript;
    const opPub = device.operatorPublicKeyRaw;

    return {
      status: statusObj,
      telemetry: serializeTelemetry(tel),
      frameHex: bytesToHex(frame24, false),
      faultMode: primaryFault,
      activeFaults: activeFaultList(),
      identityPubHex: bytesToHex(device.identityPublicKeyRaw, false),
      operatorPubHex: opPub ? bytesToHex(opPub, false) : null,
      accounts,
      returnAddresses: {
        evm: device.evmReturnAddress,
        btcHex: btcScript ? bytesToHex(btcScript, false) : null,
      },
      wipeJournalPending: device.wipeJournalPending,
      hasWallet: device.hasWallet,
    };
  }

  function jsonResp(status: number, body: Record<string, unknown>): HttpResponseData {
    return {
      status,
      headers: {
        "content-type": "application/json; charset=utf-8",
        "access-control-allow-origin": "*",
        "access-control-allow-methods": "GET, POST, OPTIONS",
        "access-control-allow-headers": "content-type",
      },
      body: JSON.stringify(body),
    };
  }

  function parseJsonObject(rawBody: string): Record<string, unknown> {
    if (!rawBody.trim()) return {};
    let parsed: unknown;
    try {
      parsed = JSON.parse(rawBody);
    } catch {
      throw new Error("INVALID_JSON");
    }
    if (!isRecord(parsed)) throw new Error("JSON_OBJECT_REQUIRED");
    return parsed;
  }

  function handleHttp(method: string, url: string, rawBody = ""): HttpResponseData {
    const pathname = url.split("?")[0] ?? "/";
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

    if (method === "GET" && pathname === "/healthz") {
      return jsonResp(200, {
        ok: true,
        version: BRIDGE_VERSION,
        port: boundPort,
        deviceMode: device.deviceMode,
        hwUid: bytesToHex(device.hwUid, false),
      });
    }

    if (method === "GET" && pathname === "/v2/sim/state") {
      return jsonResp(200, snapshotState());
    }

    if (method === "POST" && pathname === "/v2/sim/button") {
      let body: Record<string, unknown>;
      try {
        body = parseJsonObject(rawBody);
      } catch (err) {
        return jsonResp(400, { ok: false, error: errorMessage(err) });
      }
      const btn = body.button;
      const action = body.action;
      const holdMsRaw = body.holdMs;
      if (btn !== 1 && btn !== 2 && btn !== 3 && btn !== 4) {
        return jsonResp(400, { ok: false, error: "INVALID_BUTTON" });
      }
      if (action !== "press" && action !== "release" && action !== "tap" && action !== "chord") {
        return jsonResp(400, { ok: false, error: "INVALID_ACTION" });
      }
      const holdMs =
        holdMsRaw === undefined
          ? action === "chord"
            ? 3100
            : 150
          : typeof holdMsRaw === "number" && Number.isFinite(holdMsRaw) && holdMsRaw >= 0 && holdMsRaw <= 60_000
            ? Math.trunc(holdMsRaw)
            : -1;
      if (holdMs < 0) return jsonResp(400, { ok: false, error: "INVALID_HOLD_MS" });

      let gesture: string = "none";
      if (action === "chord") {
        let pair: [1 | 2 | 3 | 4, 1 | 2 | 3 | 4] = btn === 1 ? [1, 2] : [2, 3];
        if (Array.isArray(body.buttons) && body.buttons.length === 2) {
          const [a, b] = body.buttons;
          if ((a === 1 || a === 2 || a === 3 || a === 4) && (b === 1 || b === 2 || b === 3 || b === 4) && a !== b) {
            pair = [a, b];
          } else {
            return jsonResp(400, { ok: false, error: "INVALID_CHORD_BUTTONS" });
          }
        }
        gesture = device.panel.pressChord(pair, holdMs);
      } else if (action === "release") {
        // Explicit release leaves button masks at 0 and emits a fresh telemetry frame if subscribed.
        gesture = "release";
        const frame = device.panel.encodeTelemetry();
        broadcastJson(buildTelemetryEvent(frame), true);
      } else {
        if (btn === 1) nextPhysicalApprove = true;
        else if (btn === 2) nextPhysicalApprove = false;
        gesture = device.panel.pressButton(btn, holdMs);
      }

      const frame24 = device.panel.encodeTelemetry();
      return jsonResp(200, {
        ok: true,
        button: btn,
        action,
        gesture,
        telemetry: serializeTelemetry(decodeTelemetryFrame(frame24)),
        frameHex: bytesToHex(frame24, false),
      });
    }

    if (method === "POST" && pathname === "/v2/sim/pin") {
      let body: Record<string, unknown>;
      try {
        body = parseJsonObject(rawBody);
      } catch (err) {
        return jsonResp(400, { ok: false, error: errorMessage(err) });
      }
      const pin = body.pin;
      if (typeof pin !== "string" || !/^\d{4,8}$/.test(pin)) {
        return jsonResp(400, { ok: false, error: "INVALID_PIN_FORMAT" });
      }
      queuedPin = pin;

      let result: string;
      if (device.deviceMode === DEVICE_MODE.FACTORY && !device.hasWallet) {
        result = "queued";
      } else {
        const pin4 = pin.slice(0, 4);
        device.panel.simulatePinEntryButtons(pin4);
        result = device.panel.verifyPin(pin4, device.evmReturnAddress !== null);
      }

      broadcastJson(buildPinPromptEvent(result !== "ok" && result !== "queued"), true);
      const frame24 = device.panel.encodeTelemetry();
      return jsonResp(200, {
        ok: true,
        result,
        pinFailCount: device.panel.pinFailCount,
        pinWait: device.panel.pinWaitValue(),
        pinLockedState: device.panel.pinLockedState(),
        telemetry: serializeTelemetry(decodeTelemetryFrame(frame24)),
        frameHex: bytesToHex(frame24, false),
      });
    }

    if (method === "POST" && pathname === "/v2/sim/fault") {
      let body: Record<string, unknown>;
      try {
        body = parseJsonObject(rawBody);
      } catch (err) {
        return jsonResp(400, { ok: false, error: errorMessage(err) });
      }
      const fault = body.fault;
      if (
        fault !== "none" &&
        fault !== "power_loss_during_wipe" &&
        fault !== "storage_refuse_erase" &&
        fault !== "pin_lock_trigger" &&
        fault !== "ble_drop_frame" &&
        fault !== "clock_skew" &&
        fault !== "reboot"
      ) {
        return jsonResp(400, { ok: false, error: "INVALID_FAULT" });
      }

      let recoveredPendingWipe: boolean | undefined;
      if (fault === "none") {
        for (const f of ALL_FAULTS) device.clearFault(f);
        primaryFault = "none";
      } else if (fault === "pin_lock_trigger") {
        device.injectFault("pin_wrong_10x");
        primaryFault = "pin_lock_trigger";
        broadcastJson(buildPinPromptEvent(true), true);
      } else if (fault === "reboot") {
        try {
          const boot = device.reboot();
          recoveredPendingWipe = boot.recoveredPendingWipe;
        } catch (err) {
          return jsonResp(409, {
            ok: false,
            error: errorMessage(err),
            wipeJournalPending: device.wipeJournalPending,
          });
        }
      } else {
        const skew =
          typeof body.clockSkewSec === "number" && Number.isFinite(body.clockSkewSec)
            ? Math.trunc(body.clockSkewSec)
            : 600;
        device.injectFault(fault, skew);
        primaryFault = fault;
      }

      const frame24 = device.panel.encodeTelemetry();
      return jsonResp(200, {
        ok: true,
        faultMode: primaryFault,
        activeFaults: activeFaultList(),
        deviceMode: device.deviceMode,
        wipeJournalPending: device.wipeJournalPending,
        ...(recoveredPendingWipe !== undefined ? { recoveredPendingWipe } : {}),
        telemetry: serializeTelemetry(decodeTelemetryFrame(frame24)),
        frameHex: bytesToHex(frame24, false),
      });
    }

    if (method === "POST" && pathname === "/v2/sim/opcode") {
      let body: Record<string, unknown>;
      try {
        body = parseJsonObject(rawBody);
      } catch (err) {
        return jsonResp(400, { ok: false, error: errorMessage(err) });
      }
      if (typeof body.hex !== "string") {
        return jsonResp(400, { ok: false, error: "HEX_REQUIRED" });
      }
      try {
        const reqBytes = parseHexStrict(body.hex);
        const reply = device.handleOpcode(reqBytes);
        return jsonResp(200, {
          ok: true,
          opcode: reply[0],
          replyHex: bytesToHex(reply, false),
        });
      } catch (err) {
        return jsonResp(400, { ok: false, error: errorMessage(err) });
      }
    }

    return jsonResp(404, { ok: false, error: "NOT_FOUND" });
  }

  function handleWsMessage(client: WsClient, frame: WsFrame): void {
    if (frame.opcode === 0x08) {
      // Close frame
      if (!client.closed && !client.stream.destroyed && client.stream.writable) {
        client.stream.write(encodeWsFrame(0x08, new Uint8Array(0)));
      }
      client.cleanup();
      return;
    }
    if (frame.opcode === 0x09) {
      // Ping -> Pong
      if (!client.closed && !client.stream.destroyed && client.stream.writable) {
        client.stream.write(encodeWsFrame(0x0a, frame.payload));
      }
      return;
    }
    if (frame.opcode === 0x0a) {
      return; // Pong
    }

    if (frame.opcode === 0x02) {
      // Binary raw V2 opcode payload
      try {
        if (frame.payload.length === 2 && frame.payload[0] === HW_V2_OPCODES.HW_TELEMETRY) {
          if (frame.payload[1] === TELEMETRY_SUBOP.SUBSCRIBE) client.telemetrySubscribed = true;
          else if (frame.payload[1] === TELEMETRY_SUBOP.UNSUBSCRIBE) client.telemetrySubscribed = false;
        }
        const reply = device.handleOpcode(frame.payload);
        syncPanelSubscription();
        sendWsBinary(client, reply);
      } catch (err) {
        sendWsText(client, { type: "error", error: errorMessage(err) });
      }
      return;
    }

    if (frame.opcode === 0x01) {
      // JSON text control/opcode message
      const text = Buffer.from(frame.payload).toString("utf8");
      let parsed: Record<string, unknown>;
      try {
        parsed = parseJsonObject(text);
      } catch (err) {
        sendWsText(client, { type: "error", error: errorMessage(err) });
        return;
      }

      const msgType = parsed.type;
      if (msgType === "subscribeTelemetry") {
        client.telemetrySubscribed = true;
        syncPanelSubscription();
        sendWsText(client, buildTelemetryEvent(device.panel.encodeTelemetry()));
        return;
      }
      if (msgType === "unsubscribeTelemetry") {
        client.telemetrySubscribed = false;
        syncPanelSubscription();
        sendWsText(client, { type: "unsubscribed" });
        return;
      }
      if (msgType === "opcode") {
        const id = typeof parsed.id === "string" ? parsed.id : undefined;
        if (typeof parsed.hex !== "string") {
          sendWsText(client, { type: "error", ...(id ? { id } : {}), error: "HEX_REQUIRED" });
          return;
        }
        try {
          const reqBytes = parseHexStrict(parsed.hex);
          if (reqBytes.length === 2 && reqBytes[0] === HW_V2_OPCODES.HW_TELEMETRY) {
            if (reqBytes[1] === TELEMETRY_SUBOP.SUBSCRIBE) client.telemetrySubscribed = true;
            else if (reqBytes[1] === TELEMETRY_SUBOP.UNSUBSCRIBE) client.telemetrySubscribed = false;
          }
          const reply = device.handleOpcode(reqBytes);
          syncPanelSubscription();
          sendWsText(client, {
            type: "reply",
            ...(id ? { id } : {}),
            opcode: reply[0],
            hex: bytesToHex(reply, false),
          });
        } catch (err) {
          sendWsText(client, { type: "error", ...(id ? { id } : {}), error: errorMessage(err) });
        }
        return;
      }
      sendWsText(client, { type: "error", error: "UNKNOWN_WS_MESSAGE_TYPE" });
    }
  }

  function attachWsStream(stream: Duplex): () => void {
    const client: WsClient = {
      stream,
      telemetrySubscribed: false,
      rxBuffer: Buffer.alloc(0),
      closed: false,
      cleanup: () => {},
    };

    const onData = (chunk: Buffer | string): void => {
      if (client.closed) return;
      const buf = typeof chunk === "string" ? Buffer.from(chunk) : chunk;
      client.rxBuffer = client.rxBuffer.length === 0 ? buf : Buffer.concat([client.rxBuffer, buf]);
      if (client.rxBuffer.length > MAX_WS_FRAME_BYTES * 2) {
        client.cleanup();
        return;
      }
      try {
        const { frames, rest } = decodeWsFrames(client.rxBuffer, true);
        client.rxBuffer = Buffer.from(rest);
        for (const frame of frames) {
          if (client.closed) break;
          handleWsMessage(client, frame);
        }
      } catch (err) {
        sendWsText(client, { type: "error", error: errorMessage(err) });
        client.cleanup();
      }
    };

    const onClose = (): void => {
      client.cleanup();
    };

    client.cleanup = () => {
      if (client.closed) return;
      client.closed = true;
      wsClients.delete(client);
      stream.off("data", onData);
      stream.off("close", onClose);
      stream.off("end", onClose);
      stream.off("error", onClose);
      if (!stream.destroyed) stream.destroy();
      syncPanelSubscription();
    };

    wsClients.add(client);
    stream.on("data", onData);
    stream.on("close", onClose);
    stream.on("end", onClose);
    stream.on("error", onClose);

    return client.cleanup;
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
      const r = handleHttp(method, url, rawBody);
      res.writeHead(r.status, r.headers);
      res.end(r.body);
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
    const pathname = (req.url ?? "/").split("?")[0];
    const upgradeHeader = req.headers.upgrade?.toLowerCase();
    const secKey = req.headers["sec-websocket-key"];
    if (pathname !== "/v2/sim" || upgradeHeader !== "websocket" || typeof secKey !== "string" || secKey.length < 16) {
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
    attachWsStream(socket);
    if (head.length > 0) {
      socket.emit("data", head);
    }
  });

  async function listen(): Promise<{ host: string; port: number }> {
    return new Promise<{ host: string; port: number }>((resolve, reject) => {
      const onError = (err: Error): void => {
        server.off("listening", onListening);
        reject(err);
      };
      const onListening = (): void => {
        server.off("error", onError);
        const addr = server.address();
        if (addr && typeof addr === "object") boundPort = addr.port;
        resolve({ host, port: boundPort });
      };
      server.once("error", onError);
      server.once("listening", onListening);
      server.listen(boundPort, host);
    });
  }

  async function close(): Promise<void> {
    unsubscribeDeviceTelemetry();
    for (const client of [...wsClients]) {
      if (!client.closed && !client.stream.destroyed && client.stream.writable) {
        client.stream.write(encodeWsFrame(0x08, new Uint8Array(0)));
      }
      client.cleanup();
    }
    if (!server.listening) return;
    await new Promise<void>((resolve, reject) => {
      server.close((err) => (err ? reject(err) : resolve()));
    });
  }

  return {
    server,
    device,
    link,
    operatorKeyPair,
    host,
    get port(): number {
      return boundPort;
    },
    set port(v: number) {
      boundPort = v;
    },
    listen,
    close,
    handleHttp,
    attachWsStream,
    wsClientsCount: () => wsClients.size,
  };
}

/* ---- Standalone CLI entrypoint ---- */

async function runCli(): Promise<void> {
  const host = process.env.NU54_SIM_V2_HOST ?? DEFAULT_HOST;
  const rawPort = process.env.NU54_SIM_V2_PORT ?? process.env.PORT ?? String(DEFAULT_PORT);
  const port = Number.parseInt(rawPort, 10);
  if (!Number.isInteger(port) || port < 0 || port > 65535) {
    throw new Error(`INVALID_PORT:${rawPort}`);
  }

  const sim = createSimV2Server({ host, port });
  const bound = await sim.listen();
  process.stdout.write(
    `[nu54-sim-v2] listening on http://${bound.host}:${bound.port} (ws://${bound.host}:${bound.port}/v2/sim) hwUid=${bytesToHex(sim.device.hwUid, false)}\n`,
  );

  let shuttingDown = false;
  const shutdown = (signal: string): void => {
    if (shuttingDown) return;
    shuttingDown = true;
    process.stdout.write(`[nu54-sim-v2] received ${signal}, shutting down...\n`);
    void sim
      .close()
      .then(() => {
        process.off("SIGINT", onSigInt);
        process.off("SIGTERM", onSigTerm);
        process.exit(0);
      })
      .catch((err: unknown) => {
        process.stderr.write(`[nu54-sim-v2] shutdown error: ${errorMessage(err)}\n`);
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
    process.stderr.write(`[nu54-sim-v2] fatal: ${errorMessage(err)}\n`);
    process.exit(1);
  });
}
