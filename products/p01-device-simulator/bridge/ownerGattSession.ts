// V2Link Owner GATT WebSocket Session, TLS 1.3 + EXPORTER-NU54-wire2 Endpoint,
// Persisted Owner State, and Interactive SW1/SW2 + PIN Coordinator.

import { createHash, randomBytes, verify as cryptoVerify, X509Certificate } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, renameSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";
import { Duplex } from "node:stream";
import { TLSSocket } from "node:tls";
import type { CProcessClient } from "./cProcessClient.ts";
import type { OwnerPkiBundle } from "./ownerPki.ts";
import { V2BoardLink, V2StreamDecoder, type V2DecodedRequest } from "./ownerV2Framing.ts";
import { bytesToHex, decodeSpendingStatusHex, HW_V2_OPCODES, parseHexStrict } from "./protocolCodec.ts";

export type OwnerLifecycleState = "new" | "active" | "revoked" | "released";

export interface PersistedOwnerState {
  readonly state: OwnerLifecycleState;
  readonly generation: string;
  readonly ownerFpHex: string;
}

const ZERO_FP_HEX = "0".repeat(64);
const ALPN_MANAGEMENT = "nu54-v2-management";
const EXPORTER_LABEL = "EXPORTER-NU54-wire2";
const TLS_OUT_CHUNK_MAX = 244;
const PIN_LOCKED_RETURNED = 0x7ffffffe;

const STATE_CODE_MAP: Record<OwnerLifecycleState, number> = {
  new: 0,
  active: 1,
  revoked: 3,
  released: 4,
};

function sha256Bytes(data: Uint8Array | string): Buffer {
  return createHash("sha256").update(data).digest();
}

function bytesEqual(a: Uint8Array, b: Uint8Array): boolean {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    if (a[i] !== b[i]) return false;
  }
  return true;
}

function isValidOwnerFpHex(value: unknown): value is string {
  return typeof value === "string" && /^[0-9a-f]{64}$/.test(value);
}

function isValidOwnerStateName(value: unknown): value is OwnerLifecycleState {
  return value === "new" || value === "active" || value === "revoked" || value === "released";
}

/**
 * Persists owner registration state in `<flashPath>.owner.json` (or in-memory if no flashPath),
 * and reconciles against C-HAL factory resets.
 */
export class OwnerStateStore {
  readonly #filePath: string | null;
  #state: PersistedOwnerState;

  constructor(flashPath?: string) {
    this.#filePath = flashPath ? `${flashPath}.owner.json` : null;
    this.#state = this.#loadInitial();
  }

  get current(): PersistedOwnerState {
    return this.#state;
  }

  save(next: PersistedOwnerState): void {
    this.#state = next;
    if (this.#filePath === null) return;
    mkdirSync(dirname(this.#filePath), { recursive: true });
    const tmpPath = `${this.#filePath}.tmp.${process.pid}`;
    writeFileSync(tmpPath, JSON.stringify(next, null, 2), "utf8");
    renameSync(tmpPath, this.#filePath);
  }

  async syncWithCState(client: CProcessClient): Promise<PersistedOwnerState> {
    const st = await client.state();
    if (
      st.ok &&
      !st.value.hasWallet &&
      st.value.deviceMode === 0 &&
      (this.#state.state === "active" || this.#state.state === "revoked")
    ) {
      const gen = BigInt(this.#state.generation);
      this.save({
        state: gen > 0n ? "released" : "new",
        generation: this.#state.generation,
        ownerFpHex: ZERO_FP_HEX,
      });
    }
    return this.#state;
  }

  #loadInitial(): PersistedOwnerState {
    const fallback: PersistedOwnerState = { state: "new", generation: "0", ownerFpHex: ZERO_FP_HEX };
    if (this.#filePath === null || !existsSync(this.#filePath)) {
      return fallback;
    }
    try {
      const raw = JSON.parse(readFileSync(this.#filePath, "utf8")) as Record<string, unknown>;
      if (
        typeof raw === "object" &&
        raw !== null &&
        isValidOwnerStateName(raw.state) &&
        typeof raw.generation === "string" &&
        /^\d+$/.test(raw.generation) &&
        isValidOwnerFpHex(raw.ownerFpHex)
      ) {
        return {
          state: raw.state,
          generation: raw.generation,
          ownerFpHex: raw.ownerFpHex,
        };
      }
    } catch {
      // Fall back to fresh owner state on corrupted file.
    }
    return fallback;
  }
}

interface Waiter<T> {
  readonly resolve: (value: T) => void;
  readonly reject: (err: Error) => void;
  readonly cleanup: () => void;
}

export interface PinNotification {
  readonly pin: string;
  readonly result: string;
}

/**
 * Coordinates physical SW1/SW2 button confirmations and PIN entries between HTTP/WS simulator
 * endpoints and active TLS 1.3 Owner GATT sessions.
 */
export class OwnerInteractionHub {
  readonly #buttonWaiters: Waiter<"approve" | "reject">[] = [];
  readonly #pinWaiters: Waiter<PinNotification>[] = [];
  readonly #bufferedButtons: ("approve" | "reject")[] = [];
  readonly #bufferedPins: PinNotification[] = [];
  #interactiveDepth = 0;
  #pinEntryActive = false;

  setPinEntryActive(active: boolean): void {
    this.#pinEntryActive = active;
  }

  isPinEntryActive(): boolean {
    return this.#pinEntryActive;
  }

  enterInteractive(): () => void {
    this.#interactiveDepth++;
    let released = false;
    return () => {
      if (released) return;
      released = true;
      this.#interactiveDepth = Math.max(0, this.#interactiveDepth - 1);
      if (this.#interactiveDepth === 0) {
        this.#pinEntryActive = false;
        this.#bufferedButtons.length = 0;
        this.#bufferedPins.length = 0;
      }
    };
  }

  notifyButton(button: 1 | 2 | 3 | 4, action: string, _gesture: string): void {
    if (this.#pinEntryActive) {
      return;
    }
    if ((button !== 1 && button !== 2) || (action !== "tap" && action !== "press")) {
      return;
    }
    const decision = button === 1 ? "approve" : "reject";
    const waiter = this.#buttonWaiters.shift();
    if (waiter !== undefined) {
      waiter.cleanup();
      waiter.resolve(decision);
      return;
    }
    if (this.#interactiveDepth > 0) {
      this.#bufferedButtons.push(decision);
    }
  }

  notifyPin(pin: string, result = "queued"): void {
    const entry: PinNotification = { pin, result };
    const waiter = this.#pinWaiters.shift();
    if (waiter !== undefined) {
      waiter.cleanup();
      waiter.resolve(entry);
      return;
    }
    if (this.#interactiveDepth > 0) {
      this.#bufferedPins.push(entry);
    }
  }

  waitForButtonDecision(timeoutMs: number, signal?: AbortSignal): Promise<"approve" | "reject"> {
    const buffered = this.#bufferedButtons.shift();
    if (buffered !== undefined) {
      return Promise.resolve(buffered);
    }
    return this.#enqueueWaiter(this.#buttonWaiters, timeoutMs, "Button confirmation timed out", signal);
  }

  waitForPin(timeoutMs: number, signal?: AbortSignal): Promise<PinNotification> {
    const buffered = this.#bufferedPins.shift();
    if (buffered !== undefined) {
      return Promise.resolve(buffered);
    }
    return this.#enqueueWaiter(this.#pinWaiters, timeoutMs, "PIN entry timed out", signal);
  }

  #enqueueWaiter<T>(
    queue: Waiter<T>[],
    timeoutMs: number,
    timeoutMsg: string,
    signal?: AbortSignal,
  ): Promise<T> {
    if (signal?.aborted) {
      return Promise.reject(new Error("Owner session aborted"));
    }
    return new Promise<T>((resolve, reject) => {
      let settled = false;
      const removeWaiter = (): void => {
        const idx = queue.indexOf(entry);
        if (idx >= 0) queue.splice(idx, 1);
      };
      const cleanup = (): void => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        signal?.removeEventListener("abort", onAbort);
      };
      const onAbort = (): void => {
        removeWaiter();
        cleanup();
        reject(new Error("Owner session aborted"));
      };
      const timer = setTimeout(() => {
        removeWaiter();
        cleanup();
        reject(new Error(timeoutMsg));
      }, Math.max(100, timeoutMs));

      const entry: Waiter<T> = { resolve, reject, cleanup };
      signal?.addEventListener("abort", onAbort, { once: true });
      queue.push(entry);
    });
  }
}

export interface OwnerGattSessionDeps {
  readonly client: CProcessClient;
  readonly pki: OwnerPkiBundle;
  readonly hwUidHex: string;
  readonly ownerStore: OwnerStateStore;
  readonly interactionHub: OwnerInteractionHub;
}

export interface OwnerGattWsHandle {
  readonly feedBinaryFrame: (payload: Uint8Array) => void;
  readonly close: () => void;
}

interface PendingOwnerChallenge {
  readonly op: number;
  readonly challenge: Uint8Array;
  readonly ownerFpHex: string;
  readonly generation: bigint;
}

function encodeOwnerStatus77(state: PersistedOwnerState, deviceId32: Uint8Array): Uint8Array {
  const out = new Uint8Array(77);
  const view = new DataView(out.buffer, out.byteOffset, out.byteLength);
  out[0] = 3;
  out[1] = STATE_CODE_MAP[state.state];
  out[2] = 1; // root
  out[3] = 1; // profile
  out[4] = 2; // flags: legacyBondsClear=true, backedUp=false
  view.setBigUint64(5, BigInt(state.generation), false);
  out.set(deviceId32, 13);
  out.set(Buffer.from(state.ownerFpHex, "hex"), 45);
  return out;
}

function encodeApprovalSw1Progress(generation: bigint): Uint8Array {
  const out = new Uint8Array(9);
  out[0] = 1;
  new DataView(out.buffer, out.byteOffset, out.byteLength).setBigUint64(1, generation, false);
  return out;
}

function encodeApprovalPinProgress(entry: 1 | 2, kept: number, generation: bigint): Uint8Array {
  const out = new Uint8Array(11);
  out[0] = 2;
  out[1] = entry;
  out[2] = kept;
  new DataView(out.buffer, out.byteOffset, out.byteLength).setBigUint64(3, generation, false);
  return out;
}

function encodeClockReply30(
  resultCode: 1 | 2 | 3 | 4 | 5,
  earliest: bigint,
  latest: bigint,
  grantEnd: bigint,
  laterDays: number,
): Uint8Array {
  const out = new Uint8Array(30);
  const view = new DataView(out.buffer, out.byteOffset, out.byteLength);
  out[0] = 0x81;
  out[1] = resultCode;
  view.setBigUint64(2, earliest, false);
  view.setBigUint64(10, latest, false);
  view.setBigUint64(18, grantEnd, false);
  view.setUint32(26, laterDays, false);
  return out;
}

function detectEcdsaSigEncoding(sig: Uint8Array): "der" | "ieee-p1363" | null {
  if (sig.length >= 8 && sig[0] === 0x30) {
    const contentLen = sig[1] ?? -1;
    if (contentLen >= 0 && contentLen < 0x80 && 2 + contentLen === sig.length) {
      return "der";
    }
  }
  if (sig.length === 64) {
    return "ieee-p1363";
  }
  return null;
}

/**
 * Attaches a real TLS 1.3 + EXPORTER-NU54-wire2 + V2Link Owner GATT session to a WebSocket stream.
 */
export function attachOwnerGattWs(
  wsClientStream: Duplex,
  sendBinaryChunk: (chunk: Uint8Array) => void,
  closeWs: () => void,
  deps: OwnerGattSessionDeps,
): OwnerGattWsHandle {
  void wsClientStream;
  const deviceId32 = sha256Bytes(`nu54-sim-device:${deps.hwUidHex.trim().toLowerCase()}`);
  const sessionAbort = new AbortController();

  let routeByteVerified = false;
  let closed = false;
  let v2Link: V2BoardLink | null = null;
  let peerClientFpHex: string | null = null;
  const streamDecoder = new V2StreamDecoder();
  let reqQueue: Promise<void> = Promise.resolve();

  let pendingChallenge: PendingOwnerChallenge | null = null;
  let approvalProgressGen: bigint | null = null;

  const transport = new Duplex({
    read() {},
    write(chunk: Buffer, _encoding, callback) {
      if (!closed) {
        const bytes = new Uint8Array(chunk.buffer, chunk.byteOffset, chunk.byteLength);
        for (let off = 0; off < bytes.length; off += TLS_OUT_CHUNK_MAX) {
          sendBinaryChunk(bytes.subarray(off, Math.min(off + TLS_OUT_CHUNK_MAX, bytes.length)));
        }
      }
      callback();
    },
  });

  const tlsSocket = new TLSSocket(transport, {
    isServer: true,
    key: deps.pki.leafKeyPem,
    cert: deps.pki.leafCertPem,
    ca: deps.pki.caPem,
    requestCert: true,
    rejectUnauthorized: false,
    minVersion: "TLSv1.3",
    maxVersion: "TLSv1.3",
    ALPNProtocols: [ALPN_MANAGEMENT],
  });

  function closeSession(): void {
    if (closed) return;
    closed = true;
    pendingChallenge = null;
    sessionAbort.abort();
    streamDecoder.close();
    if (v2Link !== null) {
      v2Link.close();
      v2Link = null;
    }
    if (!tlsSocket.destroyed) tlsSocket.destroy();
    if (!transport.destroyed) transport.destroy();
    closeWs();
  }

  async function getNowSec(): Promise<bigint> {
    const wallSec = BigInt(Math.floor(Date.now() / 1000));
    const st = await deps.client.state();
    if (st.ok && st.value.clockSkewSec !== 0) {
      return wallSec + BigInt(st.value.clockSkewSec);
    }
    const t = await deps.client.tick(0);
    if (t.ok) {
      const simSec = BigInt(t.value.nowSec);
      return simSec > wallSec ? simSec : wallSec;
    }
    return wallSec;
  }

  function writeV2Packets(packets: readonly Uint8Array[]): void {
    if (closed || tlsSocket.destroyed || !tlsSocket.writable) return;
    for (const pkt of packets) {
      tlsSocket.write(Buffer.from(pkt));
    }
  }

  function sendReply(req: V2DecodedRequest, payload: Uint8Array): void {
    if (closed || v2Link === null) return;
    writeV2Packets(v2Link.encodeSend("reply", req.id, req.expires, payload));
  }

  function sendApprovalProgress(req: V2DecodedRequest, payload: Uint8Array): void {
    if (closed || v2Link === null) return;
    writeV2Packets(v2Link.encodeSend("approval.progress", req.id, req.expires, payload));
  }

  async function handleClockRequest(req: V2DecodedRequest): Promise<void> {
    if (req.payload.length !== 9 || req.payload[0] !== 0x81) {
      closeSession();
      return;
    }
    const view = new DataView(req.payload.buffer, req.payload.byteOffset, req.payload.byteLength);
    const sentTime = view.getBigUint64(1, false);
    const nowSec = await getNowSec();
    const resultCode: 1 | 5 = pendingChallenge?.op === 1 ? 5 : 1;
    if (resultCode === 1 && sentTime > nowSec) {
      await deps.client.opcode(bytesToHex(req.payload, false));
    }
    const reply = encodeClockReply30(resultCode, sentTime, sentTime + 1n, nowSec + 86400n * 30n, 0);
    sendReply(req, reply);
  }

  async function handleOwnerBegin(req: V2DecodedRequest): Promise<void> {
    if (req.payload.length !== 34) {
      closeSession();
      return;
    }
    const op = req.payload[1] ?? 0;
    const ownerFp = req.payload.subarray(2, 34);
    const ownerFpHex = bytesToHex(ownerFp, false);
    if (ownerFpHex === ZERO_FP_HEX || (op !== 1 && op !== 3)) {
      closeSession();
      return;
    }
    if (peerClientFpHex !== null && peerClientFpHex !== ownerFpHex) {
      closeSession();
      return;
    }

    const ownerState = await deps.ownerStore.syncWithCState(deps.client);
    const currentGen = BigInt(ownerState.generation);

    if (op === 1) {
      const adv = await deps.client.advState();
      if (!adv.ok || !adv.value.adv.windowOpen) {
        closeSession();
        return;
      }
      const canRegister = (ownerState.state === "new" && currentGen === 0n) || ownerState.state === "released";
      if (!canRegister) {
        closeSession();
        return;
      }
    } else {
      if (ownerState.state !== "active" || ownerFpHex !== ownerState.ownerFpHex) {
        closeSession();
        return;
      }
    }

    const challenge = new Uint8Array(130);
    const cv = new DataView(challenge.buffer, challenge.byteOffset, challenge.byteLength);
    challenge[0] = 1;
    challenge[1] = op;
    challenge.set(deviceId32, 2);
    cv.setBigUint64(34, currentGen, false);
    challenge.set(ownerFp, 42);
    const nonce = randomBytes(32);
    if (!nonce.some(Boolean)) nonce[0] = 1;
    challenge.set(nonce, 74);
    challenge.set(req.id, 106);
    cv.setBigUint64(122, req.expires, false);

    pendingChallenge = { op, challenge, ownerFpHex, generation: currentGen };
    sendReply(req, challenge);
  }

  async function acquireRegistrationPin(req: V2DecodedRequest, timeoutMs: number): Promise<string | null> {
    const pinAbort = new AbortController();
    const onSessionAbort = (): void => pinAbort.abort();
    sessionAbort.signal.addEventListener("abort", onSessionAbort, { once: true });

    let unsubPinProgress: () => void = () => {};
    try {
      return await new Promise<string>((resolvePin, rejectPin) => {
        let settled = false;
        const finishResolve = (pin: string): void => {
          if (settled) return;
          settled = true;
          resolvePin(pin);
        };
        const finishReject = (err: Error): void => {
          if (settled) return;
          settled = true;
          rejectPin(err);
        };

        if (pinAbort.signal.aborted) {
          finishReject(new Error("Owner session aborted"));
          return;
        }
        pinAbort.signal.addEventListener(
          "abort",
          () => finishReject(new Error("Owner session aborted")),
          { once: true },
        );

        // Register listener BEFORE startPinEntry so the immediate (1, 0) event is forwarded once cleanly.
        unsubPinProgress = deps.client.onPinProgress((ev) => {
          if (settled || pinAbort.signal.aborted) return;
          if (ev.notifyV2 && approvalProgressGen !== null) {
            sendApprovalProgress(req, encodeApprovalPinProgress(ev.entry, ev.kept, approvalProgressGen));
          }
          if (ev.state === "done" && typeof ev.pin === "string") {
            finishResolve(ev.pin);
            return;
          }
          if (ev.state === "error") {
            finishReject(new Error(ev.error ?? "PIN_ENTRY_ERROR"));
          }
        });

        deps.interactionHub.setPinEntryActive(true);
        void (async () => {
          const startRes = await deps.client.startPinEntry({ virgin: true, twoPass: true });
          if (settled || pinAbort.signal.aborted) return;
          if (!startRes.ok) {
            finishReject(new Error(startRes.error.message));
            return;
          }

          while (!settled && !pinAbort.signal.aborted) {
            const pin1Entry = await deps.interactionHub.waitForPin(timeoutMs, pinAbort.signal);
            if (settled || pinAbort.signal.aborted) return;
            if (approvalProgressGen !== null) {
              sendApprovalProgress(req, encodeApprovalPinProgress(1, 4, approvalProgressGen));
              sendApprovalProgress(req, encodeApprovalPinProgress(2, 0, approvalProgressGen));
            }
            const pin2Entry = await deps.interactionHub.waitForPin(timeoutMs, pinAbort.signal);
            if (settled || pinAbort.signal.aborted) return;
            if (pin2Entry.pin !== pin1Entry.pin) {
              if (approvalProgressGen !== null) {
                sendApprovalProgress(req, encodeApprovalPinProgress(1, 0, approvalProgressGen));
              }
              continue;
            }
            if (approvalProgressGen !== null) {
              sendApprovalProgress(req, encodeApprovalPinProgress(2, 4, approvalProgressGen));
            }
            finishResolve(pin1Entry.pin);
            return;
          }
        })().catch((err: unknown) => {
          finishReject(err instanceof Error ? err : new Error(String(err)));
        });
      });
    } catch {
      return null;
    } finally {
      unsubPinProgress();
      pinAbort.abort();
      sessionAbort.signal.removeEventListener("abort", onSessionAbort);
      deps.interactionHub.setPinEntryActive(false);
      await deps.client.cancelPinEntry().catch(() => {});
    }
  }

  async function acquireSinglePassPin(
    timeoutMs: number,
  ): Promise<{ readonly source: "buttons" | "api"; readonly pin: string; readonly result: string } | null> {
    const pinAbort = new AbortController();
    const onSessionAbort = (): void => pinAbort.abort();
    sessionAbort.signal.addEventListener("abort", onSessionAbort, { once: true });

    let unsubPinProgress: () => void = () => {};
    try {
      return await new Promise<{
        readonly source: "buttons" | "api";
        readonly pin: string;
        readonly result: string;
      }>((resolvePin, rejectPin) => {
        let settled = false;
        const finishResolve = (val: {
          readonly source: "buttons" | "api";
          readonly pin: string;
          readonly result: string;
        }): void => {
          if (settled) return;
          settled = true;
          resolvePin(val);
        };
        const finishReject = (err: Error): void => {
          if (settled) return;
          settled = true;
          rejectPin(err);
        };

        if (pinAbort.signal.aborted) {
          finishReject(new Error("Owner session aborted"));
          return;
        }
        pinAbort.signal.addEventListener(
          "abort",
          () => finishReject(new Error("Owner session aborted")),
          { once: true },
        );

        unsubPinProgress = deps.client.onPinProgress((ev) => {
          if (settled || pinAbort.signal.aborted) return;
          if (ev.state === "done" && typeof ev.pin === "string") {
            finishResolve({ source: "buttons", pin: ev.pin, result: "queued" });
            return;
          }
          if (ev.state === "error") {
            finishReject(new Error(ev.error ?? "PIN_ENTRY_ERROR"));
          }
        });

        deps.interactionHub.setPinEntryActive(true);
        void (async () => {
          const startRes = await deps.client.startPinEntry({ virgin: false, twoPass: false });
          if (settled || pinAbort.signal.aborted) return;
          if (!startRes.ok) {
            finishReject(new Error(startRes.error.message));
            return;
          }
          const pinEntry = await deps.interactionHub.waitForPin(timeoutMs, pinAbort.signal);
          if (settled || pinAbort.signal.aborted) return;
          finishResolve({ source: "api", pin: pinEntry.pin, result: pinEntry.result });
        })().catch((err: unknown) => {
          finishReject(err instanceof Error ? err : new Error(String(err)));
        });
      });
    } catch {
      return null;
    } finally {
      unsubPinProgress();
      pinAbort.abort();
      sessionAbort.signal.removeEventListener("abort", onSessionAbort);
      deps.interactionHub.setPinEntryActive(false);
      await deps.client.cancelPinEntry().catch(() => {});
    }
  }

  async function handleOwnerProof(req: V2DecodedRequest, timeoutMs: number): Promise<void> {
    const active = pendingChallenge;
    if (active === null || req.payload.length < 133) {
      closeSession();
      return;
    }
    const challenge = req.payload.subarray(1, 131);
    const keyLen = req.payload[131] ?? 0;
    const sigLenPos = 132 + keyLen;
    if (keyLen !== 91 || req.payload.length < sigLenPos + 1) {
      closeSession();
      return;
    }
    const pubKey = req.payload.subarray(132, sigLenPos);
    const sigLen = req.payload[sigLenPos] ?? 0;
    if (sigLen < 64 || sigLen > 80 || req.payload.length !== sigLenPos + 1 + sigLen) {
      closeSession();
      return;
    }
    const sig = req.payload.subarray(sigLenPos + 1, sigLenPos + 1 + sigLen);

    if (!bytesEqual(challenge, active.challenge)) {
      closeSession();
      return;
    }
    if (sha256Bytes(pubKey).toString("hex") !== active.ownerFpHex) {
      closeSession();
      return;
    }
    if (peerClientFpHex !== null && peerClientFpHex !== active.ownerFpHex) {
      closeSession();
      return;
    }
    const dsaEncoding = detectEcdsaSigEncoding(sig);
    if (dsaEncoding === null) {
      closeSession();
      return;
    }

    let verified = false;
    try {
      verified = cryptoVerify(
        "sha256",
        Buffer.from(challenge),
        {
          key: Buffer.from(pubKey),
          format: "der",
          type: "spki",
          dsaEncoding,
        },
        Buffer.from(sig),
      );
    } catch {
      verified = false;
    }
    if (!verified) {
      closeSession();
      return;
    }

    // One-time challenge consumption.
    pendingChallenge = null;

    const releaseInteractive = deps.interactionHub.enterInteractive();
    try {
      if (active.op === 1) {
        const btn = await deps.interactionHub.waitForButtonDecision(timeoutMs, sessionAbort.signal);
        if (btn !== "approve") {
          closeSession();
          return;
        }
        if (approvalProgressGen !== null) {
          sendApprovalProgress(req, encodeApprovalSw1Progress(approvalProgressGen));
        }

        const confirmedPin = await acquireRegistrationPin(req, timeoutMs);
        if (confirmedPin === null) {
          closeSession();
          return;
        }

        const pinRes = await deps.client.pin(confirmedPin);
        if (!pinRes.ok) {
          closeSession();
          return;
        }
        const btnRes = await deps.client.button({ button: 1, action: "tap" });
        if (!btnRes.ok) {
          closeSession();
          return;
        }
        const modeRes = await deps.client.opcode(`8d02${active.ownerFpHex}`);
        if (!modeRes.ok) {
          closeSession();
          return;
        }

        const nextState: PersistedOwnerState = {
          state: "active",
          generation: (active.generation + 1n).toString(),
          ownerFpHex: active.ownerFpHex,
        };
        deps.ownerStore.save(nextState);
        sendReply(req, encodeOwnerStatus77(nextState, deviceId32));
        return;
      }

      // op === 3 (revoke)
      const btn = await deps.interactionHub.waitForButtonDecision(timeoutMs, sessionAbort.signal);
      if (btn !== "approve") {
        closeSession();
        return;
      }
      const nextState: PersistedOwnerState = {
        state: "revoked",
        generation: (active.generation + 1n).toString(),
        ownerFpHex: ZERO_FP_HEX,
      };
      deps.ownerStore.save(nextState);
      sendReply(req, encodeOwnerStatus77(nextState, deviceId32));
    } finally {
      releaseInteractive();
    }
  }

  async function isCHalPinLocked(): Promise<boolean> {
    const st = await deps.client.state();
    if (!st.ok || st.value.statusHex === null) return false;
    const decoded = decodeSpendingStatusHex(st.value.statusHex);
    return decoded.ok && decoded.value.pinWait >= PIN_LOCKED_RETURNED;
  }

  async function isAccountAlreadyActive(payload: Uint8Array): Promise<boolean> {
    if (payload.length !== 6) return false;
    const chain = payload[1] ?? 0;
    const idx = new DataView(payload.buffer, payload.byteOffset, payload.byteLength).getUint32(2, false);
    const st = await deps.client.state();
    if (!st.ok) return false;
    return st.value.accounts.some((a) => a.chainCode === chain && a.index === idx);
  }

  async function handleCHalOpcode(req: V2DecodedRequest, timeoutMs: number): Promise<void> {
    const op = req.payload[0] ?? 0;
    const subop = req.payload[1] ?? 0;

    const isBtcQuery = op === HW_V2_OPCODES.SET_BTC_RETURN && req.payload.length <= 3 && subop === 0;
    const isModeReadOnly =
      op === HW_V2_OPCODES.MODE_LIFECYCLE && (subop === 0x01 || (subop === 0x04 && req.payload.length > 34));

    const isDirectNonConfirm =
      op === HW_V2_OPCODES.ACCOUNT_PROOF_LEGACY ||
      op === HW_V2_OPCODES.RESET_NONCE ||
      op === HW_V2_OPCODES.SPEND_STATUS ||
      op === HW_V2_OPCODES.CLOCK_SET ||
      op === HW_V2_OPCODES.CHAINS ||
      op === HW_V2_OPCODES.ACCOUNTS ||
      op === HW_V2_OPCODES.ACCOUNT_PROOF ||
      op === HW_V2_OPCODES.HW_TELEMETRY ||
      isBtcQuery ||
      isModeReadOnly;

    let needsButton = !isDirectNonConfirm;
    let needsPin =
      op === HW_V2_OPCODES.SET_RETURN ||
      op === HW_V2_OPCODES.RETURN_LEGACY ||
      op === HW_V2_OPCODES.RESET ||
      op === HW_V2_OPCODES.SEND ||
      op === HW_V2_OPCODES.RETURN_V2 ||
      op === HW_V2_OPCODES.RETURN_EVM ||
      op === HW_V2_OPCODES.RETURN_BTC ||
      op === HW_V2_OPCODES.PIN_CHANGE ||
      (op === HW_V2_OPCODES.SET_BTC_RETURN && !isBtcQuery) ||
      (op === HW_V2_OPCODES.MODE_LIFECYCLE && subop === 0x04 && req.payload.length === 34);

    if (op === HW_V2_OPCODES.ACCOUNT_ADD) {
      needsButton = !(await isAccountAlreadyActive(req.payload));
      needsPin = false;
    } else if (
      op === HW_V2_OPCODES.RETURN_LEGACY ||
      op === HW_V2_OPCODES.RETURN_V2 ||
      op === HW_V2_OPCODES.RETURN_EVM ||
      op === HW_V2_OPCODES.RETURN_BTC
    ) {
      if (await isCHalPinLocked()) {
        needsPin = false;
      }
    }

    if (needsButton) {
      const releaseInteractive = deps.interactionHub.enterInteractive();
      try {
        const btn = await deps.interactionHub.waitForButtonDecision(timeoutMs, sessionAbort.signal);
        if (btn === "reject") {
          await deps.client.button({ button: 2, action: "tap" });
          sendReply(req, Uint8Array.of(0x00));
          return;
        }
        if (needsPin) {
          const pinOutcome = await acquireSinglePassPin(timeoutMs);
          if (pinOutcome === null) {
            closeSession();
            return;
          }
          if (pinOutcome.source === "buttons") {
            const pinRes = await deps.client.pin(pinOutcome.pin);
            if (!pinRes.ok || (pinRes.value.result !== "ok" && pinRes.value.result !== "queued")) {
              closeSession();
              return;
            }
          } else if (pinOutcome.result !== "ok" && pinOutcome.result !== "queued") {
            closeSession();
            return;
          }
        }
        await deps.client.button({ button: 1, action: "tap" });
      } finally {
        releaseInteractive();
      }
    }

    const res = await deps.client.opcode(bytesToHex(req.payload, false));
    if (!res.ok) {
      closeSession();
      return;
    }
    const parsed = parseHexStrict(res.value.replyHex);
    if (!parsed.ok) {
      closeSession();
      return;
    }
    const replyBytes = parsed.value;
    if (
      (op === HW_V2_OPCODES.RESET ||
        op === HW_V2_OPCODES.OPERATOR_RESET ||
        (op === HW_V2_OPCODES.MODE_LIFECYCLE && subop === 0x04)) &&
      replyBytes[0] === op
    ) {
      const cur = deps.ownerStore.current;
      deps.ownerStore.save({
        state: "released",
        generation: cur.generation,
        ownerFpHex: ZERO_FP_HEX,
      });
    }
    sendReply(req, replyBytes);
  }

  async function handleV2Request(req: V2DecodedRequest): Promise<void> {
    if (closed) return;
    const ownerState = await deps.ownerStore.syncWithCState(deps.client);
    const op = req.command === "clock" ? 0x81 : (req.payload[0] ?? 0);
    const isDiscovery = req.command !== "clock" && (op === 0x03 || op === 0x86) && req.payload.length === 1;
    if (ownerState.state === "active" && !isDiscovery && peerClientFpHex !== ownerState.ownerFpHex) {
      closeSession();
      return;
    }

    if (req.command === "clock") {
      await handleClockRequest(req);
      return;
    }

    if (req.payload.length < 1) {
      closeSession();
      return;
    }

    const nowSec = await getNowSec();
    const remSec = req.expires > nowSec ? req.expires - nowSec : 1n;
    const timeoutMs = Number(remSec > 300n ? 300_000 : remSec * 1000n);

    if (op === 0x03 && req.payload.length === 1) {
      sendReply(req, encodeOwnerStatus77(ownerState, deviceId32));
      return;
    }

    if (op === 0x86 && req.payload.length === 1) {
      const gen = BigInt(ownerState.generation);
      const noOwner = ownerState.state !== "active" || gen === 0n;
      const doc = deps.pki.buildSignedBoardDocument(noOwner ? gen + 1n : gen, nowSec);
      sendReply(req, doc);
      return;
    }

    if (op === 0x76 && req.payload.length === 9) {
      const gen = new DataView(req.payload.buffer, req.payload.byteOffset, req.payload.byteLength).getBigUint64(
        1,
        false,
      );
      if (gen <= 0n) {
        closeSession();
        return;
      }
      approvalProgressGen = gen;
      sendReply(req, req.payload);
      return;
    }

    if (op === 0x01) {
      await handleOwnerBegin(req);
      return;
    }

    if (op === 0x02) {
      await handleOwnerProof(req, timeoutMs);
      return;
    }

    if (op >= 0x79 && op <= 0x8d) {
      await handleCHalOpcode(req, timeoutMs);
      return;
    }

    closeSession();
  }

  tlsSocket.on("secure", () => {
    if (closed) return;
    if (tlsSocket.getProtocol() !== "TLSv1.3" || tlsSocket.alpnProtocol !== ALPN_MANAGEMENT) {
      closeSession();
      return;
    }
    const peerCert = tlsSocket.getPeerCertificate(true);
    if (peerCert && Buffer.isBuffer(peerCert.raw) && peerCert.raw.length > 0) {
      try {
        const x509 = new X509Certificate(peerCert.raw);
        const spkiDer = x509.publicKey.export({ type: "spki", format: "der" });
        peerClientFpHex = sha256Bytes(new Uint8Array(spkiDer)).toString("hex");
      } catch {
        closeSession();
        return;
      }
    }
    const epochBuf = tlsSocket.exportKeyingMaterial(16, EXPORTER_LABEL, Buffer.from(ALPN_MANAGEMENT, "ascii"));
    if (epochBuf.length !== 16) {
      closeSession();
      return;
    }
    v2Link = new V2BoardLink(new Uint8Array(epochBuf));

    tlsSocket.on("data", (chunk: Buffer) => {
      if (closed || v2Link === null) return;
      const copy = new Uint8Array(chunk.buffer, chunk.byteOffset, chunk.byteLength).slice();
      reqQueue = reqQueue
        .then(async () => {
          if (closed || v2Link === null) return;
          const nowSec = await getNowSec();
          const decodedRequests: V2DecodedRequest[] = [];
          streamDecoder.decodeStreamChunk(copy, (frame) => {
            if (v2Link === null) return;
            const decoded = v2Link.receive(frame, nowSec);
            if (decoded !== undefined) {
              decodedRequests.push(decoded);
            }
          });
          for (const req of decodedRequests) {
            if (closed) break;
            await handleV2Request(req);
          }
        })
        .catch(() => {
          closeSession();
        });
    });
  });

  tlsSocket.on("error", () => {
    closeSession();
  });

  tlsSocket.on("close", () => {
    closeSession();
  });

  return {
    feedBinaryFrame(payload: Uint8Array): void {
      if (closed) return;
      if (!routeByteVerified) {
        if (payload.length === 0 || payload[0] !== 0x01) {
          closeSession();
          return;
        }
        routeByteVerified = true;
        const rest = payload.subarray(1);
        if (rest.length > 0) {
          transport.push(Buffer.from(rest));
        }
        return;
      }
      if (payload.length > 0) {
        transport.push(Buffer.from(payload));
      }
    },
    close(): void {
      closeSession();
    },
  };
}
