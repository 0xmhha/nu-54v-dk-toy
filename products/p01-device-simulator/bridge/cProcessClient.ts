// Native C-HAL Simulator (`nu54_fw_sim`) Child Process Supervisor & NDJSON RPC Client.
// Strict TypeScript, zero `any`, explicit Promise return types, Zod validation, clean teardown.

import { spawn, type ChildProcessWithoutNullStreams } from "node:child_process";
import { existsSync } from "node:fs";
import { resolve } from "node:path";
import { createInterface, type Interface as ReadlineInterface } from "node:readline";
import { z } from "zod";
import {
  err,
  ok,
  SimBridgeError,
  type ButtonRequest,
  type DeviceMode,
  type FaultRequest,
  type Result,
  type V1NusRequest,
} from "./protocolCodec.ts";

/* ---- Zod Schemas for C-HAL NDJSON Messages ---- */

const CAdvSchema = z.object({
  name: z.string(),
  makerHex: z.string(),
  manufacturerDataHex: z.string().optional(),
  windowOpen: z.boolean(),
  windowRemainingSec: z.number().int().nonnegative(),
  set: z.number().int(),
  advertising: z.boolean(),
  disabled: z.boolean(),
});
export type CAdvSnapshot = z.infer<typeof CAdvSchema>;

const CFlashEntrySchema = z.object({
  uid: z.string(),
  size: z.number().int().nonnegative(),
  secret: z.boolean(),
  sha256: z.string(),
  hex: z.string().nullable(),
});
export type CFlashEntry = z.infer<typeof CFlashEntrySchema>;

const CReadyBannerSchema = z.object({
  bootFailedClosed: z.boolean(),
  recoveredPendingWipe: z.boolean(),
  deviceMode: z.number().int().min(0).max(2),
  hwUidHex: z.string(),
  identityPubHex: z.string(),
  firmwareCoreModules: z.number().int().optional(),
});
export type CReadyBanner = z.infer<typeof CReadyBannerSchema>;

const CHealthReplySchema = z.object({
  ok: z.literal(true),
  version: z.string(),
  engine: z.string(),
  firmwareCoreModules: z.number().int(),
  deviceMode: z.number().int().min(0).max(2),
  hwUid: z.string(),
  bootFailedClosed: z.boolean(),
  wipeJournalPending: z.boolean(),
});
export type CHealthReply = z.infer<typeof CHealthReplySchema>;

const CAccountEntrySchema = z.object({
  chainCode: z.number().int().min(1).max(3),
  index: z.number().int().nonnegative(),
  publicKeyHex: z.string(),
  hashHex: z.string(),
});

const CStateReplySchema = z.object({
  ok: z.literal(true),
  deviceMode: z.number().int().min(0).max(2),
  hwUidHex: z.string(),
  frameHex: z.string(),
  statusHex: z.string().nullable(),
  faultMode: z.string(),
  activeFaults: z.array(z.string()),
  identityPubHex: z.string(),
  operatorPubHex: z.string().nullable(),
  accounts: z.array(CAccountEntrySchema),
  multichain: z.object({
    solanaPubHex: z.string().nullable(),
    xrplHashHex: z.string().nullable(),
  }),
  returnAddresses: z.object({
    evm: z.string().nullable(),
    btcHex: z.string().nullable(),
  }),
  adv: CAdvSchema,
  flash: z.array(CFlashEntrySchema),
  wipeJournalPending: z.boolean(),
  bootFailedClosed: z.boolean(),
  hasWallet: z.boolean(),
  masterFingerprint: z.number().int().nonnegative(),
  rentalGen: z.string(),
  clockSkewSec: z.number().int(),
  engine: z.object({
    kind: z.string(),
    firmwareCoreModules: z.number().int(),
    flashPath: z.string(),
  }),
});
export type CStateReply = z.infer<typeof CStateReplySchema>;

const COpcodeReplySchema = z.object({
  ok: z.literal(true),
  opcode: z.number().int().min(0).max(255),
  replyHex: z.string(),
});
export type COpcodeReply = z.infer<typeof COpcodeReplySchema>;

const CButtonReplySchema = z.object({
  ok: z.literal(true),
  button: z.union([z.literal(1), z.literal(2), z.literal(3), z.literal(4)]),
  action: z.enum(["press", "release", "tap", "chord"]),
  gesture: z.string(),
  frameHex: z.string(),
  adv: CAdvSchema,
});
export type CButtonReply = z.infer<typeof CButtonReplySchema>;

const CPinReplySchema = z.object({
  ok: z.literal(true),
  result: z.string(),
  pinFailCount: z.number().int().nonnegative(),
  pinWait: z.number().int().nonnegative(),
  pinLockedState: z.number().int().min(0).max(3),
  frameHex: z.string(),
});
export type CPinReply = z.infer<typeof CPinReplySchema>;

export const CPinEntryStartReplySchema = z.object({
  ok: z.literal(true),
  active: z.literal(true),
  entry: z.union([z.literal(1), z.literal(2)]),
  kept: z.number().int().min(0).max(4),
  frameHex: z.string(),
});
export type CPinEntryStartReply = z.infer<typeof CPinEntryStartReplySchema>;

export const CPinEntryCancelReplySchema = z.object({
  ok: z.literal(true),
  active: z.literal(false),
  entry: z.union([z.literal(1), z.literal(2)]).optional(),
  kept: z.number().int().min(0).max(4).optional(),
  frameHex: z.string(),
});
export type CPinEntryCancelReply = z.infer<typeof CPinEntryCancelReplySchema>;

export type CPinEntryReply = {
  readonly ok: true;
  readonly active: boolean;
  readonly entry?: 1 | 2 | undefined;
  readonly kept?: number | undefined;
  readonly frameHex: string;
};

const CPinProgressEventSchema = z.object({
  state: z.enum(["entering", "done", "error"]),
  entry: z.union([z.literal(1), z.literal(2)]),
  kept: z.number().int().min(0).max(4),
  currentDigit: z.number().int().min(0).max(9).optional(),
  twoPass: z.boolean(),
  notifyV2: z.boolean(),
  action: z.enum(["start", "tap", "next", "clear", "done", "error"]).optional(),
  error: z.string().optional(),
  pin: z.string().optional(),
});

const CFaultReplySchema = z.object({
  ok: z.literal(true),
  faultMode: z.string(),
  activeFaults: z.array(z.string()),
  deviceMode: z.number().int().min(0).max(2),
  wipeJournalPending: z.boolean(),
  bootFailedClosed: z.boolean(),
  recoveredPendingWipe: z.boolean().optional(),
  frameHex: z.string(),
});
export type CFaultReply = z.infer<typeof CFaultReplySchema>;

const CRebootReplySchema = z.object({
  ok: z.literal(true),
  recoveredPendingWipe: z.boolean(),
  bootFailedClosed: z.boolean(),
  deviceMode: z.number().int().min(0).max(2),
  wipeJournalPending: z.boolean(),
  frameHex: z.string(),
});
export type CRebootReply = z.infer<typeof CRebootReplySchema>;

const CAdvReplySchema = z.object({
  ok: z.literal(true),
  adv: CAdvSchema,
});
export type CAdvReply = z.infer<typeof CAdvReplySchema>;

const CFlashReplySchema = z.object({
  ok: z.literal(true),
  flash: z.array(CFlashEntrySchema),
});
export type CFlashReply = z.infer<typeof CFlashReplySchema>;

const CSubscribeReplySchema = z.object({
  ok: z.literal(true),
  subscribed: z.boolean(),
  frameHex: z.string(),
});
export type CSubscribeReply = z.infer<typeof CSubscribeReplySchema>;

const CTickReplySchema = z.object({
  ok: z.literal(true),
  uptimeMs: z.string(),
  nowSec: z.number().int().nonnegative(),
  frameHex: z.string(),
});
export type CTickReply = z.infer<typeof CTickReplySchema>;

const CV1TxFragSchema = z.object({
  linkId: z.number().int(),
  role: z.string(),
  fragmentHex: z.string(),
});
export type CV1TxFrag = z.infer<typeof CV1TxFragSchema>;

const CV1NusReplySchema = z.object({
  ok: z.literal(true),
  action: z.string().optional(),
  linkId: z.number().int().optional(),
  complete: z.boolean().optional(),
  sessionOpen: z.boolean().optional(),
  deviceState: z.number().int().optional(),
  replyCborHex: z.string().optional(),
  tx: z.array(CV1TxFragSchema),
});
export type CV1NusReply = z.infer<typeof CV1NusReplySchema>;

const COrderOpenReplySchema = z.object({
  ok: z.literal(true),
  orderOpen: z.boolean(),
});

/* ---- Async Event Payloads ---- */

export interface CPinPromptEvent {
  readonly required: boolean;
  readonly mode: DeviceMode;
  readonly pinWait: number;
  readonly pinFailCount: number;
}

export interface CPinProgressEvent {
  readonly state: "entering" | "done" | "error";
  readonly entry: 1 | 2;
  readonly kept: number; // 0..4
  readonly currentDigit?: number; // 0..9 (for simulator Web UI ONLY — NEVER send to P02!)
  readonly twoPass: boolean;
  readonly notifyV2: boolean;
  readonly action?: "start" | "tap" | "next" | "clear" | "done" | "error";
  readonly error?: string; // "PIN_WEAK" | "PIN_MISMATCH" | "PIN_TIMEOUT"
  readonly pin?: string; // 4-digit ASCII string ONLY when state === "done"
}

export interface CLedChangedEvent {
  readonly ledMask: number;
  readonly patternId: number;
}

export interface CProcessClientOptions {
  readonly binaryPath?: string;
  readonly flashPath?: string;
  readonly hwUidHex?: string;
  readonly operatorPubHex?: string;
  readonly returnVaultHex?: string;
  readonly seedHex?: string;
  readonly identitySeedHex?: string;
  readonly defaultPin?: string;
  readonly nowSec?: number;
  readonly requestTimeoutMs?: number;
  readonly tickIntervalMs?: number;
}

interface PendingRequest {
  readonly resolve: (raw: Record<string, unknown>) => void;
  readonly reject: (error: SimBridgeError) => void;
  readonly timer: ReturnType<typeof setTimeout>;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function defaultSimBinaryPath(): string {
  return resolve(import.meta.dirname, "../build/nu54_fw_sim");
}

export class CProcessClient {
  readonly #options: CProcessClientOptions;
  readonly #binaryPath: string;
  readonly #requestTimeoutMs: number;

  #proc: ChildProcessWithoutNullStreams | null = null;
  #rl: ReadlineInterface | null = null;
  #tickTimer: ReturnType<typeof setInterval> | null = null;
  #tickInFlight = false;
  #ready: CReadyBanner | null = null;
  #closing = false;
  #seq = 0;

  readonly #pending = new Map<string, PendingRequest>();
  readonly #telemetryListeners = new Set<(frameHex: string) => void>();
  readonly #advListeners = new Set<(adv: CAdvSnapshot) => void>();
  readonly #pinPromptListeners = new Set<(ev: CPinPromptEvent) => void>();
  readonly #pinProgressListeners = new Set<(ev: CPinProgressEvent) => void>();
  readonly #ledListeners = new Set<(ev: CLedChangedEvent) => void>();
  readonly #v1TxListeners = new Set<(ev: CV1TxFrag) => void>();
  readonly #exitListeners = new Set<(code: number | null, signal: NodeJS.Signals | null) => void>();

  constructor(options: CProcessClientOptions = {}) {
    this.#options = options;
    this.#binaryPath = options.binaryPath ?? defaultSimBinaryPath();
    this.#requestTimeoutMs = options.requestTimeoutMs ?? 10_000;
  }

  get running(): boolean {
    return this.#proc !== null && !this.#closing && this.#proc.exitCode === null;
  }

  get readyBanner(): CReadyBanner | null {
    return this.#ready;
  }

  async start(): Promise<Result<CReadyBanner, SimBridgeError>> {
    if (this.running && this.#ready !== null) {
      return ok(this.#ready);
    }
    if (!existsSync(this.#binaryPath)) {
      return err(
        new SimBridgeError(
          `Native C-HAL binary not found at ${this.#binaryPath}. Run 'make build' first.`,
          "IPC_NOT_RUNNING",
          500,
        ),
      );
    }

    this.#closing = false;
    const args: string[] = [];
    if (this.#options.flashPath) args.push("--flash", this.#options.flashPath);
    if (this.#options.hwUidHex) args.push("--hw-uid", this.#options.hwUidHex);
    if (this.#options.operatorPubHex) args.push("--operator-pub", this.#options.operatorPubHex);
    if (this.#options.returnVaultHex) args.push("--return-vault", this.#options.returnVaultHex);
    if (this.#options.seedHex) args.push("--seed-hex", this.#options.seedHex);
    if (this.#options.identitySeedHex) args.push("--identity-seed-hex", this.#options.identitySeedHex);
    if (this.#options.defaultPin) args.push("--default-pin", this.#options.defaultPin);
    if (this.#options.nowSec !== undefined) args.push("--now-sec", String(Math.trunc(this.#options.nowSec)));

    const child = spawn(this.#binaryPath, args, {
      stdio: ["pipe", "pipe", "pipe"],
    });
    this.#proc = child;

    const rl = createInterface({ input: child.stdout, crlfDelay: Infinity });
    this.#rl = rl;

    const readyResult = await new Promise<Result<CReadyBanner, SimBridgeError>>((resolveReady) => {
      let settled = false;
      const finish = (res: Result<CReadyBanner, SimBridgeError>): void => {
        if (settled) return;
        settled = true;
        clearTimeout(readyTimer);
        resolveReady(res);
      };

      const readyTimer = setTimeout(() => {
        finish(err(new SimBridgeError("C-HAL simulator boot timed out", "IPC_TIMEOUT", 504, true)));
      }, this.#requestTimeoutMs);

      const onLine = (line: string): void => {
        const trimmed = line.trim();
        if (!trimmed) return;
        let parsed: unknown;
        try {
          parsed = JSON.parse(trimmed);
        } catch {
          return;
        }
        if (!isRecord(parsed)) return;

        if (!settled && (parsed.event === "ready" || parsed.type === "ready")) {
          const check = CReadyBannerSchema.safeParse(parsed);
          if (check.success) {
            this.#ready = check.data;
            finish(ok(check.data));
          } else {
            finish(err(new SimBridgeError("Malformed ready banner from C-HAL", "IPC_PROTOCOL_ERROR", 500)));
          }
          return;
        }

        this.#handleMessage(parsed);
      };

      rl.on("line", onLine);

      child.stderr.on("data", () => {
        // Drain stderr so the child never blocks on pipe backpressure.
      });

      child.once("error", (spawnErr: Error) => {
        const bridgeErr = new SimBridgeError(spawnErr.message, "IPC_NOT_RUNNING", 500);
        this.#failAllPending(bridgeErr);
        finish(err(bridgeErr));
      });

      child.once("exit", (code: number | null, signal: NodeJS.Signals | null) => {
        const exitErr = new SimBridgeError(
          `C-HAL simulator exited (code=${String(code)}, signal=${String(signal)})`,
          "IPC_CLOSED",
          503,
        );
        this.#stopTickTimer();
        this.#failAllPending(exitErr);
        if (this.#proc === child) this.#proc = null;
        for (const cb of [...this.#exitListeners]) {
          try {
            cb(code, signal);
          } catch {
            // Isolate listener error.
          }
        }
        finish(err(exitErr));
      });
    });

    if (!readyResult.ok) {
      await this.close();
      return readyResult;
    }

    const tickMs = this.#options.tickIntervalMs ?? 0;
    if (tickMs > 0) {
      this.#startTickTimer(tickMs);
    }

    return readyResult;
  }

  async close(): Promise<void> {
    this.#closing = true;
    this.#stopTickTimer();

    const child = this.#proc;
    this.#proc = null;

    if (child && child.exitCode === null) {
      try {
        if (!child.stdin.destroyed && child.stdin.writable) {
          child.stdin.write(`${JSON.stringify({ id: `bye-${++this.#seq}`, cmd: "shutdown" })}\n`);
          child.stdin.end();
        }
      } catch {
        // Proceed to signal-based termination.
      }

      await new Promise<void>((resolveExit) => {
        let done = false;
        const finish = (): void => {
          if (done) return;
          done = true;
          clearTimeout(termTimer);
          clearTimeout(killTimer);
          resolveExit();
        };

        child.once("exit", finish);
        const termTimer = setTimeout(() => {
          if (child.exitCode === null) {
            try {
              child.kill("SIGTERM");
            } catch {
              finish();
            }
          }
        }, 300);
        const killTimer = setTimeout(() => {
          if (child.exitCode === null) {
            try {
              child.kill("SIGKILL");
            } catch {
              // Already dead
            }
          }
          finish();
        }, 1200);
      });
    }

    if (this.#rl) {
      this.#rl.removeAllListeners();
      this.#rl.close();
      this.#rl = null;
    }

    this.#failAllPending(new SimBridgeError("C-HAL simulator closed", "IPC_CLOSED", 503));
    this.#telemetryListeners.clear();
    this.#advListeners.clear();
    this.#pinPromptListeners.clear();
    this.#pinProgressListeners.clear();
    this.#ledListeners.clear();
    this.#v1TxListeners.clear();
    this.#exitListeners.clear();
  }

  /* ---- Event Subscriptions (Deterministic Unsubscribe) ---- */

  onTelemetry(cb: (frameHex: string) => void): () => void {
    this.#telemetryListeners.add(cb);
    return () => {
      this.#telemetryListeners.delete(cb);
    };
  }

  onAdvChanged(cb: (adv: CAdvSnapshot) => void): () => void {
    this.#advListeners.add(cb);
    return () => {
      this.#advListeners.delete(cb);
    };
  }

  onPinPrompt(cb: (ev: CPinPromptEvent) => void): () => void {
    this.#pinPromptListeners.add(cb);
    return () => {
      this.#pinPromptListeners.delete(cb);
    };
  }

  onPinProgress(cb: (ev: CPinProgressEvent) => void): () => void {
    this.#pinProgressListeners.add(cb);
    return () => {
      this.#pinProgressListeners.delete(cb);
    };
  }

  onLedChanged(cb: (ev: CLedChangedEvent) => void): () => void {
    this.#ledListeners.add(cb);
    return () => {
      this.#ledListeners.delete(cb);
    };
  }

  onV1Tx(cb: (ev: CV1TxFrag) => void): () => void {
    this.#v1TxListeners.add(cb);
    return () => {
      this.#v1TxListeners.delete(cb);
    };
  }

  onExit(cb: (code: number | null, signal: NodeJS.Signals | null) => void): () => void {
    this.#exitListeners.add(cb);
    return () => {
      this.#exitListeners.delete(cb);
    };
  }

  /* ---- Typed NDJSON RPC Methods ---- */

  async health(): Promise<Result<CHealthReply, SimBridgeError>> {
    return this.#rpc("health", {}, CHealthReplySchema);
  }

  async state(): Promise<Result<CStateReply, SimBridgeError>> {
    return this.#rpc("state", {}, CStateReplySchema);
  }

  async opcode(hex: string): Promise<Result<COpcodeReply, SimBridgeError>> {
    return this.#rpc("opcode", { hex }, COpcodeReplySchema);
  }

  async button(req: ButtonRequest): Promise<Result<CButtonReply, SimBridgeError>> {
    const payload: Record<string, unknown> = {
      button: req.button,
      action: req.action,
    };
    if (req.holdMs !== undefined) payload.holdMs = Math.trunc(req.holdMs);
    if (req.buttons !== undefined) payload.buttons = req.buttons;
    return this.#rpc("button", payload, CButtonReplySchema);
  }

  async pin(pin: string): Promise<Result<CPinReply, SimBridgeError>> {
    return this.#rpc("pin", { pin }, CPinReplySchema);
  }

  async startPinEntry(opts?: { virgin?: boolean; twoPass?: boolean }): Promise<Result<CPinEntryReply, SimBridgeError>> {
    const payload: Record<string, unknown> = {
      virgin: opts?.virgin ?? true,
      twoPass: opts?.twoPass ?? true,
    };
    return this.#rpc("pin_entry_start", payload, CPinEntryStartReplySchema);
  }

  async cancelPinEntry(): Promise<Result<CPinEntryReply, SimBridgeError>> {
    return this.#rpc("pin_entry_cancel", {}, CPinEntryCancelReplySchema);
  }

  async fault(req: FaultRequest): Promise<Result<CFaultReply, SimBridgeError>> {
    const payload: Record<string, unknown> = { fault: req.fault };
    if (req.clockSkewSec !== undefined) payload.clockSkewSec = req.clockSkewSec;
    if (req.writeCutAfter !== undefined) payload.writeCutAfter = req.writeCutAfter;
    return this.#rpc("fault", payload, CFaultReplySchema);
  }

  async reboot(): Promise<Result<CRebootReply, SimBridgeError>> {
    return this.#rpc("reboot", { preserveFlash: true }, CRebootReplySchema);
  }

  async advState(): Promise<Result<CAdvReply, SimBridgeError>> {
    return this.#rpc("adv_state", {}, CAdvReplySchema);
  }

  async flashInspect(): Promise<Result<CFlashReply, SimBridgeError>> {
    return this.#rpc("flash_inspect", {}, CFlashReplySchema);
  }

  async subscribeTelemetry(enabled: boolean): Promise<Result<CSubscribeReply, SimBridgeError>> {
    return this.#rpc("subscribe_telemetry", { enabled }, CSubscribeReplySchema);
  }

  async tick(deltaMs: number): Promise<Result<CTickReply, SimBridgeError>> {
    return this.#rpc("tick", { deltaMs: Math.trunc(deltaMs) }, CTickReplySchema);
  }

  async setOrderOpen(open: boolean): Promise<Result<{ ok: true; orderOpen: boolean }, SimBridgeError>> {
    return this.#rpc("set_order_open", { open }, COrderOpenReplySchema);
  }

  async v1Nus(req: V1NusRequest): Promise<Result<CV1NusReply, SimBridgeError>> {
    const payload: Record<string, unknown> = {};
    if (req.action !== undefined) payload.action = req.action;
    if (req.linkId !== undefined) payload.linkId = req.linkId;
    if (req.mtu !== undefined) payload.mtu = req.mtu;
    if (req.bonded !== undefined) payload.bonded = req.bonded;
    if (req.listening !== undefined) payload.listening = req.listening;
    if (req.fragmentHex !== undefined) payload.fragmentHex = req.fragmentHex;
    if (req.cborHex !== undefined) payload.cborHex = req.cborHex;
    if (req.approve !== undefined) payload.approve = req.approve;
    return this.#rpc("v1_nus", payload, CV1NusReplySchema);
  }

  /* ---- Internal NDJSON Framing & Dispatch ---- */

  async #rpc<T>(
    cmd: string,
    body: Record<string, unknown>,
    schema: z.ZodType<T>,
  ): Promise<Result<T, SimBridgeError>> {
    const rawResult = await this.#sendRaw(cmd, body);
    if (!rawResult.ok) return rawResult;
    const raw = rawResult.value;
    if (raw.ok === false) {
      const codeStr = typeof raw.error === "string" ? raw.error : "C_CORE_ERROR";
      const status = typeof raw.httpStatus === "number" ? raw.httpStatus : 400;
      const ctx: Record<string, unknown> = {};
      if (typeof raw.wipeJournalPending === "boolean") ctx.wipeJournalPending = raw.wipeJournalPending;
      if (typeof raw.bootFailedClosed === "boolean") ctx.bootFailedClosed = raw.bootFailedClosed;
      return err(new SimBridgeError(codeStr, "C_CORE_ERROR", status, false, ctx));
    }
    const parsed = schema.safeParse(raw);
    if (!parsed.success) {
      return err(
        new SimBridgeError(
          `Invalid IPC reply for ${cmd}: ${parsed.error.message}`,
          "IPC_PROTOCOL_ERROR",
          500,
        ),
      );
    }
    return ok(parsed.data);
  }

  async #sendRaw(cmd: string, body: Record<string, unknown>): Promise<Result<Record<string, unknown>, SimBridgeError>> {
    const child = this.#proc;
    if (!child || !this.running || child.stdin.destroyed || !child.stdin.writable) {
      return err(new SimBridgeError("C-HAL simulator process is not running", "IPC_NOT_RUNNING", 503));
    }

    const id = `rpc-${++this.#seq}`;
    const line = `${JSON.stringify({ id, cmd, ...body })}\n`;

    return new Promise<Result<Record<string, unknown>, SimBridgeError>>((resolveRpc) => {
      const timer = setTimeout(() => {
        this.#pending.delete(id);
        resolveRpc(err(new SimBridgeError(`C-HAL RPC '${cmd}' timed out`, "IPC_TIMEOUT", 504, true)));
      }, this.#requestTimeoutMs);

      this.#pending.set(id, {
        resolve: (raw) => resolveRpc(ok(raw)),
        reject: (e) => resolveRpc(err(e)),
        timer,
      });

      child.stdin.write(line, "utf8", (writeErr) => {
        if (writeErr) {
          const entry = this.#pending.get(id);
          if (entry) {
            clearTimeout(entry.timer);
            this.#pending.delete(id);
            resolveRpc(err(new SimBridgeError(writeErr.message, "IPC_CLOSED", 503)));
          }
        }
      });
    });
  }

  #handleMessage(msg: Record<string, unknown>): void {
    if (typeof msg.id === "string" && msg.id.length > 0) {
      const entry = this.#pending.get(msg.id);
      if (entry) {
        clearTimeout(entry.timer);
        this.#pending.delete(msg.id);
        entry.resolve(msg);
      }
      return;
    }

    const evName = typeof msg.event === "string" ? msg.event : typeof msg.type === "string" ? msg.type : "";
    if (evName === "telemetry" && typeof msg.frameHex === "string") {
      for (const cb of [...this.#telemetryListeners]) {
        try {
          cb(msg.frameHex);
        } catch {
          // Isolate subscriber errors.
        }
      }
      return;
    }

    if (evName === "adv_changed" || evName === "adv_state") {
      const parsed = CAdvSchema.safeParse(msg);
      if (parsed.success) {
        for (const cb of [...this.#advListeners]) {
          try {
            cb(parsed.data);
          } catch {
            // Isolate subscriber errors.
          }
        }
      }
      return;
    }

    if (evName === "pin_prompt" || evName === "pinPrompt") {
      if (
        typeof msg.required === "boolean" &&
        typeof msg.mode === "number" &&
        (msg.mode === 0 || msg.mode === 1 || msg.mode === 2) &&
        typeof msg.pinWait === "number" &&
        typeof msg.pinFailCount === "number"
      ) {
        const ev: CPinPromptEvent = {
          required: msg.required,
          mode: msg.mode as DeviceMode,
          pinWait: msg.pinWait,
          pinFailCount: msg.pinFailCount,
        };
        for (const cb of [...this.#pinPromptListeners]) {
          try {
            cb(ev);
          } catch {
            // Isolate subscriber errors.
          }
        }
      }
      return;
    }

    if (evName === "pin_progress") {
      const parsed = CPinProgressEventSchema.safeParse(msg);
      if (parsed.success) {
        const d = parsed.data;
        const ev: CPinProgressEvent = {
          state: d.state,
          entry: d.entry,
          kept: d.kept,
          twoPass: d.twoPass,
          notifyV2: d.notifyV2,
          ...(d.currentDigit !== undefined ? { currentDigit: d.currentDigit } : {}),
          ...(d.action !== undefined ? { action: d.action } : {}),
          ...(d.error !== undefined ? { error: d.error } : {}),
          ...(d.pin !== undefined ? { pin: d.pin } : {}),
        };
        for (const cb of [...this.#pinProgressListeners]) {
          try {
            cb(ev);
          } catch {
            // Isolate subscriber errors.
          }
        }
      }
      return;
    }

    if (evName === "led_changed") {
      if (typeof msg.ledMask === "number" && typeof msg.patternId === "number") {
        const ev: CLedChangedEvent = { ledMask: msg.ledMask, patternId: msg.patternId };
        for (const cb of [...this.#ledListeners]) {
          try {
            cb(ev);
          } catch {
            // Isolate subscriber errors.
          }
        }
      }
      return;
    }

    if (evName === "v1_tx") {
      const parsed = CV1TxFragSchema.safeParse(msg);
      if (parsed.success) {
        for (const cb of [...this.#v1TxListeners]) {
          try {
            cb(parsed.data);
          } catch {
            // Isolate subscriber errors.
          }
        }
      }
    }
  }

  #failAllPending(error: SimBridgeError): void {
    for (const [id, entry] of this.#pending) {
      clearTimeout(entry.timer);
      this.#pending.delete(id);
      entry.reject(error);
    }
  }

  #startTickTimer(intervalMs: number): void {
    this.#stopTickTimer();
    this.#tickTimer = setInterval(() => {
      if (this.#tickInFlight || !this.running) return;
      this.#tickInFlight = true;
      void this.tick(intervalMs)
        .catch(() => {
          // Swallow transient tick error during shutdown.
        })
        .finally(() => {
          this.#tickInFlight = false;
        });
    }, intervalMs);
    this.#tickTimer.unref();
  }

  #stopTickTimer(): void {
    if (this.#tickTimer !== null) {
      clearInterval(this.#tickTimer);
      this.#tickTimer = null;
    }
  }
}
