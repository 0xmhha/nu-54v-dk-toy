// NU-54V-DK V2 Hardware Simulator Bridge Client (Design v3.1, Section 2.4).
// Connects over WebSocket (`/v2/sim`) + HTTP control API to `packages/device-sim/scripts/serve-v2.ts`
// (ws://10.0.2.2:8092/v2/sim on Android Emulator, ws://127.0.0.1:8092/v2/sim on iOS/local).

import {Platform} from 'react-native';
import {bytesToHex, hexToBytes} from '@nu54/protocol';
import {
  decodeModeAttestation,
  decodeSpendingStatusV2,
  decodeTelemetryFrame,
  encodeModeLifecycleRequest,
  encodeTelemetryRequest,
  HW_V2_OPCODES,
  TELEMETRY_SUBOP,
  type DeviceMode,
  type HwTelemetrySnapshot,
  type ModeAttestation,
  type ModeSubOp,
  type SpendingStatusV2,
  type TelemetrySubOp,
} from './hwV2Wire.ts';

export const DEFAULT_SIM_V2_PORT = 8092;

export function defaultSimV2Endpoints(platformOs: string = Platform.OS): {httpBase: string; wsUrl: string} {
  const host = platformOs === 'android' ? '10.0.2.2' : '127.0.0.1';
  return {
    httpBase: `http://${host}:${DEFAULT_SIM_V2_PORT}`,
    wsUrl: `ws://${host}:${DEFAULT_SIM_V2_PORT}/v2/sim`,
  };
}

export type SimButtonNumber = 1 | 2 | 3 | 4;
export type SimButtonAction = 'press' | 'release' | 'tap' | 'chord';
export type SimFaultMode =
  | 'none'
  | 'power_loss_during_wipe'
  | 'storage_refuse_erase'
  | 'pin_lock_trigger'
  | 'ble_drop_frame'
  | 'clock_skew'
  | 'reboot';

export interface SimHealthResponse {
  ok: boolean;
  version: string;
  port: number;
  deviceMode: DeviceMode;
  hwUid: string;
}

export interface SimStateAccount {
  chainCode: number;
  index: number;
  publicKeyHex: string;
  hashHex: string;
  address: string;
}

export interface SimStateResponse {
  status: Record<string, unknown> | null;
  telemetry: HwTelemetrySnapshot;
  frameHex: string;
  faultMode: SimFaultMode;
  activeFaults: string[];
  identityPubHex: string;
  operatorPubHex: string | null;
  accounts: SimStateAccount[];
  returnAddresses: {evm: string | null; btcHex: string | null};
  wipeJournalPending: boolean;
  hasWallet: boolean;
}

export interface SimButtonResponse {
  ok: boolean;
  button: SimButtonNumber;
  action: SimButtonAction;
  gesture: string;
  telemetry: HwTelemetrySnapshot;
  frameHex: string;
}

export interface SimPinResponse {
  ok: boolean;
  result: string;
  pinFailCount: number;
  pinWait: number;
  pinLockedState: number;
  telemetry: HwTelemetrySnapshot;
  frameHex: string;
}

export interface SimFaultResponse {
  ok: boolean;
  faultMode: SimFaultMode;
  activeFaults: string[];
  deviceMode: DeviceMode;
  wipeJournalPending: boolean;
  recoveredPendingWipe?: boolean;
  telemetry: HwTelemetrySnapshot;
  frameHex: string;
}

export interface SimPinPromptEvent {
  required: boolean;
  mode: DeviceMode;
  pinWait: number;
  pinFailCount: number;
}

export interface SimWebSocketEvent {
  data?: unknown;
}

export interface SimWebSocketLike {
  readonly readyState: number;
  onopen: ((event?: unknown) => void) | null;
  onmessage: ((event: SimWebSocketEvent) => void) | null;
  onerror: ((event?: unknown) => void) | null;
  onclose: ((event?: unknown) => void) | null;
  send(data: string | Uint8Array): void;
  close(code?: number, reason?: string): void;
}

export type SimWebSocketFactory = (url: string) => SimWebSocketLike;

export type SimFetch = (
  url: string,
  init: {method: 'GET' | 'POST'; headers: Record<string, string>; body?: string},
) => Promise<{ok: boolean; status: number; json(): Promise<unknown>}>;

export interface SimV2BridgeOptions {
  wsUrl?: string;
  httpBase?: string;
  platformOs?: string;
  webSocketFactory?: SimWebSocketFactory;
  fetchImpl?: SimFetch;
  connectTimeoutMs?: number;
  opcodeTimeoutMs?: number;
}

const WS_READY_OPEN = 1;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function parseHexField(hex: unknown): Uint8Array {
  if (typeof hex !== 'string') throw new Error('SIM_V2_INVALID_HEX');
  const clean = hex.trim().replace(/^0x/i, '');
  if (clean.length === 0 || clean.length % 2 !== 0 || !/^[0-9a-f]+$/i.test(clean)) {
    throw new Error('SIM_V2_INVALID_HEX');
  }
  return hexToBytes(clean);
}

function defaultWebSocketFactory(url: string): SimWebSocketLike {
  const ctor = (globalThis as {WebSocket?: new (target: string) => SimWebSocketLike}).WebSocket;
  if (typeof ctor !== 'function') {
    throw new Error('SIM_V2_WEBSOCKET_UNAVAILABLE');
  }
  return new ctor(url);
}

function defaultFetchImpl(
  url: string,
  init: {method: 'GET' | 'POST'; headers: Record<string, string>; body?: string},
): Promise<{ok: boolean; status: number; json(): Promise<unknown>}> {
  return fetch(url, init).then(res => ({
    ok: res.ok,
    status: res.status,
    json: () => res.json(),
  }));
}

interface PendingOpcode {
  resolve: (reply: Uint8Array) => void;
  reject: (err: Error) => void;
  timer: ReturnType<typeof setTimeout>;
}

/**
 * Deterministic client for `packages/device-sim/scripts/serve-v2.ts`.
 * Supports WS opcode request/reply, live pushed 24B `0x8c` telemetry subscriptions,
 * pinPrompt notifications, and HTTP simulator controls with deterministic resource cleanup.
 */
export class SimV2BridgeClient {
  readonly wsUrl: string;
  readonly httpBase: string;
  readonly #wsFactory: SimWebSocketFactory;
  readonly #fetch: SimFetch;
  readonly #connectTimeoutMs: number;
  readonly #opcodeTimeoutMs: number;

  #socket: SimWebSocketLike | null = null;
  #connectPromise: Promise<void> | null = null;
  #pending = new Map<string, PendingOpcode>();
  #telemetryListeners = new Set<(snapshot: HwTelemetrySnapshot, rawFrame: Uint8Array) => void>();
  #pinPromptListeners = new Set<(event: SimPinPromptEvent) => void>();
  #seq = 0;
  #closed = false;

  constructor(options: SimV2BridgeOptions = {}) {
    const defaults = defaultSimV2Endpoints(options.platformOs);
    this.wsUrl = (options.wsUrl ?? defaults.wsUrl).trim();
    this.httpBase = (options.httpBase ?? defaults.httpBase).trim().replace(/\/+$/, '');
    this.#wsFactory = options.webSocketFactory ?? defaultWebSocketFactory;
    this.#fetch = options.fetchImpl ?? defaultFetchImpl;
    this.#connectTimeoutMs = options.connectTimeoutMs ?? 5_000;
    this.#opcodeTimeoutMs = options.opcodeTimeoutMs ?? 8_000;
  }

  get connected(): boolean {
    return !this.#closed && this.#socket !== null && this.#socket.readyState === WS_READY_OPEN;
  }

  get telemetrySubscriberCount(): number {
    return this.#telemetryListeners.size;
  }

  async connect(): Promise<void> {
    if (this.connected) return;
    if (this.#connectPromise) return this.#connectPromise;
    this.#closed = false;

    const promise = new Promise<void>((resolve, reject) => {
      let settled = false;
      let socket: SimWebSocketLike;
      try {
        socket = this.#wsFactory(this.wsUrl);
      } catch (err) {
        reject(err instanceof Error ? err : new Error(String(err)));
        return;
      }
      this.#socket = socket;

      const finish = (err?: Error): void => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        if (err) {
          this.#detachSocket(socket);
          reject(err);
        } else {
          if (this.#telemetryListeners.size > 0) {
            this.#sendJsonSafe({type: 'subscribeTelemetry'});
          }
          resolve();
        }
      };

      const timer = setTimeout(() => {
        finish(new Error('SIM_V2_CONNECT_TIMEOUT'));
      }, this.#connectTimeoutMs);

      socket.onopen = () => {
        finish();
      };
      socket.onmessage = (event: SimWebSocketEvent) => {
        this.#handleMessage(event.data);
      };
      socket.onerror = () => {
        if (!settled) {
          finish(new Error('SIM_V2_CONNECT_ERROR'));
        } else {
          this.#failPending(new Error('SIM_V2_SOCKET_ERROR'));
        }
      };
      socket.onclose = () => {
        if (!settled) {
          finish(new Error('SIM_V2_CLOSED'));
        } else {
          this.#detachSocket(socket);
          this.#failPending(new Error('SIM_V2_CLOSED'));
        }
      };

      if (socket.readyState === WS_READY_OPEN) {
        finish();
      }
    });

    this.#connectPromise = promise;
    try {
      await promise;
    } finally {
      if (this.#connectPromise === promise) {
        this.#connectPromise = null;
      }
    }
  }

  close(): void {
    this.#closed = true;
    this.#connectPromise = null;
    if (this.#socket) {
      const sock = this.#socket;
      if (this.#telemetryListeners.size > 0 && sock.readyState === WS_READY_OPEN) {
        try {
          sock.send(JSON.stringify({type: 'unsubscribeTelemetry'}));
        } catch {
          // Best-effort unsubscribe during teardown.
        }
      }
      this.#detachSocket(sock);
    }
    this.#failPending(new Error('SIM_V2_CLOSED'));
    this.#telemetryListeners.clear();
    this.#pinPromptListeners.clear();
  }

  #detachSocket(socket: SimWebSocketLike): void {
    socket.onopen = null;
    socket.onmessage = null;
    socket.onerror = null;
    socket.onclose = null;
    if (this.#socket === socket) {
      this.#socket = null;
    }
    try {
      socket.close();
    } catch {
      // Socket may already be closed.
    }
  }

  #failPending(err: Error): void {
    for (const [id, entry] of this.#pending) {
      clearTimeout(entry.timer);
      this.#pending.delete(id);
      entry.reject(err);
    }
  }

  #sendJsonSafe(msg: Record<string, unknown>): boolean {
    if (!this.#socket || this.#socket.readyState !== WS_READY_OPEN) return false;
    try {
      this.#socket.send(JSON.stringify(msg));
      return true;
    } catch {
      return false;
    }
  }

  #handleMessage(raw: unknown): void {
    if (raw instanceof Uint8Array) {
      this.#handleBinaryReply(raw);
      return;
    }
    if (raw instanceof ArrayBuffer) {
      this.#handleBinaryReply(new Uint8Array(raw));
      return;
    }
    if (typeof raw !== 'string') return;
    let parsed: unknown;
    try {
      parsed = JSON.parse(raw);
    } catch {
      return;
    }
    if (!isRecord(parsed) || typeof parsed.type !== 'string') return;

    if (parsed.type === 'telemetry') {
      try {
        const frame24 = parseHexField(parsed.frameHex);
        const decoded = decodeTelemetryFrame(frame24);
        for (const cb of [...this.#telemetryListeners]) {
          try {
            cb(decoded, frame24);
          } catch {
            // Isolate individual subscriber failures so the stream stays alive.
          }
        }
      } catch {
        // Ignore malformed telemetry frame.
      }
      return;
    }

    if (parsed.type === 'pinPrompt') {
      if (
        typeof parsed.required === 'boolean' &&
        typeof parsed.mode === 'number' &&
        (parsed.mode === 0 || parsed.mode === 1 || parsed.mode === 2) &&
        typeof parsed.pinWait === 'number' &&
        typeof parsed.pinFailCount === 'number'
      ) {
        const event: SimPinPromptEvent = {
          required: parsed.required,
          mode: parsed.mode as DeviceMode,
          pinWait: parsed.pinWait,
          pinFailCount: parsed.pinFailCount,
        };
        for (const cb of [...this.#pinPromptListeners]) {
          try {
            cb(event);
          } catch {
            // Isolate subscriber callback errors.
          }
        }
      }
      return;
    }

    if (parsed.type === 'reply') {
      const id = typeof parsed.id === 'string' ? parsed.id : this.#firstPendingId();
      if (!id) return;
      const pending = this.#pending.get(id);
      if (!pending) return;
      clearTimeout(pending.timer);
      this.#pending.delete(id);
      try {
        pending.resolve(parseHexField(parsed.hex));
      } catch (err) {
        pending.reject(err instanceof Error ? err : new Error('SIM_V2_BAD_REPLY'));
      }
      return;
    }

    if (parsed.type === 'error') {
      const id = typeof parsed.id === 'string' ? parsed.id : this.#firstPendingId();
      if (!id) return;
      const pending = this.#pending.get(id);
      if (!pending) return;
      clearTimeout(pending.timer);
      this.#pending.delete(id);
      const code = typeof parsed.error === 'string' ? parsed.error : 'SIM_V2_ERROR';
      pending.reject(new Error(code));
    }
  }

  #handleBinaryReply(bytes: Uint8Array): void {
    if (bytes.length === 24 && bytes[0] === HW_V2_OPCODES.HW_TELEMETRY && this.#pending.size === 0) {
      try {
        const decoded = decodeTelemetryFrame(bytes);
        for (const cb of [...this.#telemetryListeners]) {
          try {
            cb(decoded, bytes);
          } catch {
            // Isolate callback errors.
          }
        }
      } catch {
        // Ignore invalid frame.
      }
      return;
    }
    const id = this.#firstPendingId();
    if (!id) return;
    const pending = this.#pending.get(id);
    if (!pending) return;
    clearTimeout(pending.timer);
    this.#pending.delete(id);
    pending.resolve(bytes);
  }

  #firstPendingId(): string | undefined {
    const first = this.#pending.keys().next();
    return first.done ? undefined : first.value;
  }

  /**
   * Sends a raw V2 opcode payload over the open WebSocket and awaits its matching reply frame.
   */
  async sendOpcode(payload: Uint8Array, timeoutMs = this.#opcodeTimeoutMs): Promise<Uint8Array> {
    if (payload.length === 0) throw new Error('SIM_V2_EMPTY_OPCODE');
    if (!this.connected) {
      await this.connect();
    }
    const id = `op-${++this.#seq}`;
    return new Promise<Uint8Array>((resolve, reject) => {
      const timer = setTimeout(() => {
        this.#pending.delete(id);
        reject(new Error('SIM_V2_OPCODE_TIMEOUT'));
      }, timeoutMs);
      this.#pending.set(id, {resolve, reject, timer});
      const sent = this.#sendJsonSafe({
        type: 'opcode',
        id,
        hex: bytesToHex(payload, false),
      });
      if (!sent) {
        clearTimeout(timer);
        this.#pending.delete(id);
        reject(new Error('SIM_V2_NOT_CONNECTED'));
      }
    });
  }

  /**
   * Subscribes to live pushed 24-byte `0x8c` telemetry frames over WebSocket.
   * Returns a deterministic unsubscribe function that cleans up listener & sends `unsubscribeTelemetry`
   * when no subscribers remain.
   */
  subscribeTelemetry(cb: (snapshot: HwTelemetrySnapshot, rawFrame: Uint8Array) => void): () => void {
    const wasEmpty = this.#telemetryListeners.size === 0;
    this.#telemetryListeners.add(cb);
    if (wasEmpty && this.connected) {
      this.#sendJsonSafe({type: 'subscribeTelemetry'});
    }
    let active = true;
    return () => {
      if (!active) return;
      active = false;
      this.#telemetryListeners.delete(cb);
      if (this.#telemetryListeners.size === 0 && this.connected) {
        this.#sendJsonSafe({type: 'unsubscribeTelemetry'});
      }
    };
  }

  onPinPrompt(cb: (event: SimPinPromptEvent) => void): () => void {
    this.#pinPromptListeners.add(cb);
    let active = true;
    return () => {
      if (!active) return;
      active = false;
      this.#pinPromptListeners.delete(cb);
    };
  }

  /* ---- Typed V2 Opcode Helpers ---- */

  async spendingStatusV2(): Promise<SpendingStatusV2> {
    const reply = await this.sendOpcode(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS));
    return decodeSpendingStatusV2(reply);
  }

  async hardwareTelemetry(subOp: TelemetrySubOp = TELEMETRY_SUBOP.SNAPSHOT): Promise<HwTelemetrySnapshot> {
    const reply = await this.sendOpcode(encodeTelemetryRequest(subOp));
    return decodeTelemetryFrame(reply);
  }

  async modeLifecycle(subOp: ModeSubOp, payload?: Uint8Array): Promise<ModeAttestation> {
    const reply = await this.sendOpcode(encodeModeLifecycleRequest(subOp, payload));
    return decodeModeAttestation(reply);
  }

  /* ---- HTTP Control & Inspection API (`serve-v2.ts`) ---- */

  async #httpJson(method: 'GET' | 'POST', path: string, body?: Record<string, unknown>): Promise<Record<string, unknown>> {
    const res = await this.#fetch(`${this.httpBase}${path}`, {
      method,
      headers: {
        Accept: 'application/json',
        ...(body ? {'Content-Type': 'application/json'} : {}),
      },
      ...(body ? {body: JSON.stringify(body)} : {}),
    });
    const parsed = await res.json();
    if (!isRecord(parsed)) throw new Error(`SIM_V2_HTTP_${res.status}`);
    if (!res.ok || parsed.ok === false) {
      const code = typeof parsed.error === 'string' ? parsed.error : `SIM_V2_HTTP_${res.status}`;
      throw new Error(code);
    }
    return parsed;
  }

  async healthz(): Promise<SimHealthResponse> {
    const parsed = await this.#httpJson('GET', '/healthz');
    if (
      typeof parsed.ok !== 'boolean' ||
      typeof parsed.version !== 'string' ||
      typeof parsed.port !== 'number' ||
      typeof parsed.deviceMode !== 'number' ||
      typeof parsed.hwUid !== 'string'
    ) {
      throw new Error('SIM_V2_BAD_HEALTH');
    }
    return {
      ok: parsed.ok,
      version: parsed.version,
      port: parsed.port,
      deviceMode: parsed.deviceMode as DeviceMode,
      hwUid: parsed.hwUid,
    };
  }

  async fetchState(): Promise<SimStateResponse> {
    const parsed = await this.#httpJson('GET', '/v2/sim/state');
    const frame24 = parseHexField(parsed.frameHex);
    const telemetry = decodeTelemetryFrame(frame24);
    const ret = isRecord(parsed.returnAddresses) ? parsed.returnAddresses : {};
    return {
      status: isRecord(parsed.status) ? parsed.status : null,
      telemetry,
      frameHex: bytesToHex(frame24, false),
      faultMode: (typeof parsed.faultMode === 'string' ? parsed.faultMode : 'none') as SimFaultMode,
      activeFaults: Array.isArray(parsed.activeFaults) ? parsed.activeFaults.filter((v): v is string => typeof v === 'string') : [],
      identityPubHex: typeof parsed.identityPubHex === 'string' ? parsed.identityPubHex : '',
      operatorPubHex: typeof parsed.operatorPubHex === 'string' ? parsed.operatorPubHex : null,
      accounts: Array.isArray(parsed.accounts) ? (parsed.accounts as SimStateAccount[]) : [],
      returnAddresses: {
        evm: typeof ret.evm === 'string' ? ret.evm : null,
        btcHex: typeof ret.btcHex === 'string' ? ret.btcHex : null,
      },
      wipeJournalPending: parsed.wipeJournalPending === true,
      hasWallet: parsed.hasWallet === true,
    };
  }

  async triggerButton(
    button: SimButtonNumber,
    action: SimButtonAction = 'tap',
    holdMs?: number,
    buttons?: [SimButtonNumber, SimButtonNumber],
  ): Promise<SimButtonResponse> {
    const parsed = await this.#httpJson('POST', '/v2/sim/button', {
      button,
      action,
      ...(holdMs !== undefined ? {holdMs} : {}),
      ...(buttons !== undefined ? {buttons} : {}),
    });
    const frame24 = parseHexField(parsed.frameHex);
    return {
      ok: true,
      button,
      action,
      gesture: typeof parsed.gesture === 'string' ? parsed.gesture : action,
      telemetry: decodeTelemetryFrame(frame24),
      frameHex: bytesToHex(frame24, false),
    };
  }

  async enterPin(pin: string): Promise<SimPinResponse> {
    if (!/^\d{4,8}$/.test(pin)) {
      throw new Error('INVALID_PIN_FORMAT');
    }
    const parsed = await this.#httpJson('POST', '/v2/sim/pin', {pin});
    const frame24 = parseHexField(parsed.frameHex);
    return {
      ok: true,
      result: typeof parsed.result === 'string' ? parsed.result : 'ok',
      pinFailCount: typeof parsed.pinFailCount === 'number' ? parsed.pinFailCount : 0,
      pinWait: typeof parsed.pinWait === 'number' ? parsed.pinWait : 0,
      pinLockedState: typeof parsed.pinLockedState === 'number' ? parsed.pinLockedState : 0,
      telemetry: decodeTelemetryFrame(frame24),
      frameHex: bytesToHex(frame24, false),
    };
  }

  async setFault(fault: SimFaultMode, clockSkewSec?: number): Promise<SimFaultResponse> {
    const parsed = await this.#httpJson('POST', '/v2/sim/fault', {
      fault,
      ...(clockSkewSec !== undefined ? {clockSkewSec} : {}),
    });
    const frame24 = parseHexField(parsed.frameHex);
    return {
      ok: true,
      faultMode: (typeof parsed.faultMode === 'string' ? parsed.faultMode : fault) as SimFaultMode,
      activeFaults: Array.isArray(parsed.activeFaults) ? parsed.activeFaults.filter((v): v is string => typeof v === 'string') : [],
      deviceMode: (typeof parsed.deviceMode === 'number' ? parsed.deviceMode : 0) as DeviceMode,
      wipeJournalPending: parsed.wipeJournalPending === true,
      ...(typeof parsed.recoveredPendingWipe === 'boolean' ? {recoveredPendingWipe: parsed.recoveredPendingWipe} : {}),
      telemetry: decodeTelemetryFrame(frame24),
      frameHex: bytesToHex(frame24, false),
    };
  }

  async sendOpcodeHttp(payload: Uint8Array): Promise<Uint8Array> {
    if (payload.length === 0) throw new Error('SIM_V2_EMPTY_OPCODE');
    const parsed = await this.#httpJson('POST', '/v2/sim/opcode', {
      hex: bytesToHex(payload, false),
    });
    return parseHexField(parsed.replyHex);
  }
}
