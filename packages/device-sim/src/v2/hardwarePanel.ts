// NU-54V-DK physical 4-SW / 4-LED hardware panel, PIN backoff/lockout state machine,
// and real-time 0x8c 24-byte telemetry emitter.
// Matches products/p01-device-firmware/app/{board_io.c,status_led.c,led-patterns.json}
// and core/src/{nu54_button.c,nu54_pin_attempt.c}.

import {
  DEVICE_MODE,
  encodeTelemetryFrame,
  LED_MASK,
  LED_PATTERN_ID,
  PIN_LOCKED_STATE,
  PIN_MAX_FAILURES,
  PIN_WAIT_LOCKED,
  PIN_WAIT_LOCKED_RETURNED,
  SW_MASK,
  type DeviceMode,
  type HwTelemetrySnapshot,
  type LedPatternId,
  type PinLockedState,
} from "./wireCodec.ts";

export type SwitchNumber = 1 | 2 | 3 | 4;
export type ButtonGesture = "none" | "click" | "long" | "chord_reset" | "chord_maint";

export interface LedPatternSpec {
  readonly id: LedPatternId;
  readonly name: string;
  readonly steps: readonly number[];
  readonly repeat: boolean;
  readonly spending: boolean;
}

/** Exact 18 patterns from products/p01-device-firmware/app/led-patterns.json. */
export const LED_PATTERNS: Readonly<Record<LedPatternId, LedPatternSpec>> = {
  [LED_PATTERN_ID.OFF]: { id: LED_PATTERN_ID.OFF, name: "OFF", steps: [], repeat: false, spending: true },
  [LED_PATTERN_ID.P_MODE]: { id: LED_PATTERN_ID.P_MODE, name: "P_MODE", steps: [100, 1900], repeat: true, spending: true },
  [LED_PATTERN_ID.P_PAIRING]: { id: LED_PATTERN_ID.P_PAIRING, name: "P_PAIRING", steps: [100, 150, 100, 1650], repeat: true, spending: false },
  [LED_PATTERN_ID.P_LOCATE]: { id: LED_PATTERN_ID.P_LOCATE, name: "P_LOCATE", steps: [400, 650, 400, 650, 400, 650, 400, 650], repeat: false, spending: false },
  [LED_PATTERN_ID.P_BONDED]: { id: LED_PATTERN_ID.P_BONDED, name: "P_BONDED", steps: [1000, 0], repeat: false, spending: false },
  [LED_PATTERN_ID.P_WAITING]: { id: LED_PATTERN_ID.P_WAITING, name: "P_WAITING", steps: [200, 200], repeat: true, spending: true },
  [LED_PATTERN_ID.P_SIGNED]: { id: LED_PATTERN_ID.P_SIGNED, name: "P_SIGNED", steps: [500, 500], repeat: true, spending: true },
  [LED_PATTERN_ID.P_APPROVED]: { id: LED_PATTERN_ID.P_APPROVED, name: "P_APPROVED", steps: [2000, 0], repeat: false, spending: false },
  [LED_PATTERN_ID.P_FAILED]: { id: LED_PATTERN_ID.P_FAILED, name: "P_FAILED", steps: [100, 150, 100, 150, 100, 0], repeat: false, spending: true },
  [LED_PATTERN_ID.P_PIN_START]: { id: LED_PATTERN_ID.P_PIN_START, name: "P_PIN_START", steps: [300, 200, 300, 0], repeat: false, spending: true },
  [LED_PATTERN_ID.P_PIN_TAP]: { id: LED_PATTERN_ID.P_PIN_TAP, name: "P_PIN_TAP", steps: [80, 0], repeat: false, spending: true },
  [LED_PATTERN_ID.P_PIN_KEEP]: { id: LED_PATTERN_ID.P_PIN_KEEP, name: "P_PIN_KEEP", steps: [500, 0], repeat: false, spending: true },
  [LED_PATTERN_ID.P_PIN_CLEAR]: { id: LED_PATTERN_ID.P_PIN_CLEAR, name: "P_PIN_CLEAR", steps: [80, 200, 300, 0], repeat: false, spending: true },
  [LED_PATTERN_ID.P_PRESSED]: { id: LED_PATTERN_ID.P_PRESSED, name: "P_PRESSED", steps: [600, 0], repeat: false, spending: true },
  [LED_PATTERN_ID.P_LOCKED]: { id: LED_PATTERN_ID.P_LOCKED, name: "P_LOCKED", steps: [60, 100, 60, 100, 60, 100, 60, 100, 60, 0], repeat: false, spending: true },
  [LED_PATTERN_ID.P_PIN_LOCKED]: { id: LED_PATTERN_ID.P_PIN_LOCKED, name: "P_PIN_LOCKED", steps: [1000, 300, 1000, 300, 1000, 0], repeat: false, spending: true },
  [LED_PATTERN_ID.P_RESET_ARMED]: { id: LED_PATTERN_ID.P_RESET_ARMED, name: "P_RESET_ARMED", steps: [80, 80], repeat: true, spending: true },
  [LED_PATTERN_ID.P_RESET_DONE]: { id: LED_PATTERN_ID.P_RESET_DONE, name: "P_RESET_DONE", steps: [1500, 300, 1500, 0], repeat: false, spending: true },
  [LED_PATTERN_ID.P_PIN_CHASE]: { id: LED_PATTERN_ID.P_PIN_CHASE, name: "P_PIN_CHASE", steps: [300, 0], repeat: true, spending: true },
};

/** Exact backoff table matching firmware core/src/nu54_pin_attempt.c (seconds). */
export const PIN_WAIT_TABLE: readonly number[] = [0, 0, 0, 0, 0, 60, 300, 900, 3600, 3600];

export function pinWaitSecondsForFailures(failures: number): number {
  if (failures <= 0) return 0;
  return failures < PIN_WAIT_TABLE.length ? PIN_WAIT_TABLE[failures] : 3600;
}

export function isValidPinFormat(pin: string): boolean {
  return /^[0-9]{4}$/.test(pin);
}

/** Matches firmware nu54_pin_is_weak: all identical digits or monotonic +-1 run. */
export function isWeakPin(pin: string): boolean {
  if (!isValidPinFormat(pin)) return true;
  const d = Array.from(pin, (c) => c.charCodeAt(0) - 48);
  const allSame = d[0] === d[1] && d[1] === d[2] && d[2] === d[3];
  const stepUp = d[1] === d[0] + 1 && d[2] === d[1] + 1 && d[3] === d[2] + 1;
  const stepDown = d[1] === d[0] - 1 && d[2] === d[1] - 1 && d[3] === d[2] - 1;
  return allSame || stepUp || stepDown;
}

export type TelemetryListener = (frame24B: Uint8Array, snapshot: HwTelemetrySnapshot) => void;

export interface HardwarePanelOptions {
  nowMs?: () => number;
  debounceMs?: number;
  longPressMs?: number;
  resetChordMs?: number;
}

export class HardwarePanel {
  readonly #nowMs: () => number;
  readonly #debounceMs: number;
  readonly #longPressMs: number;
  readonly #resetChordMs: number;
  readonly #listeners = new Set<TelemetryListener>();
  readonly #bootMs: number;

  // 4-SW state
  #swRawMask = 0;
  #swDebouncedMask = 0;
  #swChordMask = 0;
  #lastHoldMs = 0;
  readonly #pressedAt: [number, number, number, number] = [0, 0, 0, 0];

  // 4-LED state
  #ledActiveMask = 0;
  #ledPatternId: LedPatternId = LED_PATTERN_ID.OFF;
  #situationId = 0;
  #chaseIndex = 0;

  // Mode, PIN & session telemetry
  #deviceMode: DeviceMode = DEVICE_MODE.FACTORY;
  #pin: string | null = null;
  #pinFailCount = 0;
  #pinWaitUntilMs = 0;
  #pinLocked = false;
  #pinLockedReturned = false;
  #bleEpoch = 0;
  #progressPct = 0;
  #telemetrySubscribed = false;

  constructor(opts: HardwarePanelOptions = {}) {
    this.#nowMs = opts.nowMs ?? (() => Date.now());
    this.#debounceMs = opts.debounceMs ?? 30;
    this.#longPressMs = opts.longPressMs ?? 1000;
    this.#resetChordMs = opts.resetChordMs ?? 3000;
    this.#bootMs = this.#nowMs();
  }

  get deviceMode(): DeviceMode {
    return this.#deviceMode;
  }

  setDeviceMode(mode: DeviceMode): void {
    this.#deviceMode = mode;
    this.emitTelemetry();
  }

  get pinSet(): boolean {
    return this.#pin !== null;
  }

  get pinFailCount(): number {
    return this.#pinFailCount;
  }

  get isPinLocked(): boolean {
    return this.#pinLocked;
  }

  get isPinLockedReturned(): boolean {
    return this.#pinLocked && this.#pinLockedReturned;
  }

  get telemetrySubscribed(): boolean {
    return this.#telemetrySubscribed;
  }

  setTelemetrySubscribed(subscribed: boolean): void {
    this.#telemetrySubscribed = subscribed;
  }

  setBleEpoch(epochByte: number): void {
    this.#bleEpoch = epochByte & 0xff;
  }

  setProgress(pct: number): void {
    this.#progressPct = Math.max(0, Math.min(100, Math.floor(pct)));
    this.emitTelemetry();
  }

  get swRawMask(): number {
    return this.#swRawMask;
  }

  get swDebouncedMask(): number {
    return this.#swDebouncedMask;
  }

  get swChordMask(): number {
    return this.#swChordMask;
  }

  get ledActiveMask(): number {
    return this.#ledActiveMask;
  }

  get ledPatternId(): LedPatternId {
    return this.#ledPatternId;
  }

  /** Registers a real-time 24-byte telemetry listener. Returns unsubscribe function. */
  onTelemetry(listener: TelemetryListener): () => void {
    this.#listeners.add(listener);
    return () => {
      this.#listeners.delete(listener);
    };
  }

  /** Remaining PIN wait seconds (or 0x7fffffff locked / 0x7ffffffe locked-returned). */
  pinWaitValue(): number {
    if (this.#pinLocked) {
      return this.#pinLockedReturned ? PIN_WAIT_LOCKED_RETURNED : PIN_WAIT_LOCKED;
    }
    const remMs = this.#pinWaitUntilMs - this.#nowMs();
    if (remMs <= 0) return 0;
    return Math.ceil(remMs / 1000);
  }

  pinLockedState(): PinLockedState {
    if (this.#pinLocked) {
      return this.#pinLockedReturned ? PIN_LOCKED_STATE.LOCKED_RETURNED : PIN_LOCKED_STATE.LOCKED;
    }
    return this.pinWaitValue() > 0 ? PIN_LOCKED_STATE.WAIT : PIN_LOCKED_STATE.OK;
  }

  /** Sets a fresh non-weak 4-digit PIN. */
  setPin(newPin: string): void {
    if (!isValidPinFormat(newPin) || isWeakPin(newPin)) throw new Error("WEAK_OR_INVALID_PIN");
    this.#pin = newPin;
    this.#pinFailCount = 0;
    this.#pinWaitUntilMs = 0;
    this.#pinLocked = false;
    this.#pinLockedReturned = false;
    this.emitTelemetry();
  }

  /** Clears PIN and lockout counters (used during factory reset / zeroization). */
  erasePin(): void {
    this.#pin = null;
    this.#pinFailCount = 0;
    this.#pinWaitUntilMs = 0;
    this.#pinLocked = false;
    this.#pinLockedReturned = false;
    this.emitTelemetry();
  }

  /** Verifies a PIN entry with exact firmware exponential backoff & 10-failure lockout semantics. */
  verifyPin(candidate: string, lockable: boolean): "ok" | "wait" | "wrong" | "locked" {
    if (this.#pinLocked) {
      this.setLedPattern(LED_PATTERN_ID.P_PIN_LOCKED, 15);
      return "locked";
    }
    if (!this.#pin) return "wrong";
    if (this.pinWaitValue() > 0) {
      this.setLedPattern(LED_PATTERN_ID.P_LOCKED, 12);
      return "wait";
    }
    // Durable-before-compare increment (matches nu54_pin_attempt.c)
    const nextFails = Math.min(PIN_MAX_FAILURES, this.#pinFailCount + 1);
    if (candidate === this.#pin) {
      this.#pinFailCount = 0;
      this.#pinWaitUntilMs = 0;
      this.emitTelemetry();
      return "ok";
    }
    this.#pinFailCount = nextFails;
    if (lockable && this.#pinFailCount >= PIN_MAX_FAILURES) {
      this.#pinLocked = true;
      this.#pinLockedReturned = false;
      this.#pinWaitUntilMs = 0;
      this.setLedPattern(LED_PATTERN_ID.P_PIN_LOCKED, 14);
      return "locked";
    }
    const waitSec = pinWaitSecondsForFailures(this.#pinFailCount);
    this.#pinWaitUntilMs = waitSec > 0 ? this.#nowMs() + waitSec * 1000 : 0;
    this.setLedPattern(waitSec > 0 ? LED_PATTERN_ID.P_LOCKED : LED_PATTERN_ID.P_FAILED, 10);
    return "wrong";
  }

  /** Called when a PIN-locked board signs a return to its registered fixed return address on SW1 alone. */
  markLockedReturned(): void {
    if (!this.#pinLocked) throw new Error("NOT_LOCKED");
    this.#pinLockedReturned = true;
    this.setLedPattern(LED_PATTERN_ID.P_SIGNED, 16);
  }

  /** Simulates power-cycle on RAM-only state while preserving persistent PIN failure/lockout counters. */
  onPowerCycle(): void {
    this.#swRawMask = 0;
    this.#swDebouncedMask = 0;
    this.#swChordMask = 0;
    this.#lastHoldMs = 0;
    this.#ledActiveMask = 0;
    this.#ledPatternId = LED_PATTERN_ID.OFF;
    this.#situationId = 0;
    this.#progressPct = 0;
    this.#telemetrySubscribed = false;
    // Matches firmware device_recovery_pin.c: reboot restarts wait from boot, never shorter!
    if (!this.#pinLocked && this.#pinFailCount >= 5) {
      const waitSec = pinWaitSecondsForFailures(this.#pinFailCount);
      this.#pinWaitUntilMs = this.#nowMs() + waitSec * 1000;
    }
    this.emitTelemetry();
  }

  /* ---- 4-LED Control ---- */

  setLedPattern(patternId: LedPatternId, situationId = this.#situationId): void {
    this.#ledPatternId = patternId;
    this.#situationId = situationId & 0xff;
    if (patternId === LED_PATTERN_ID.OFF) {
      this.#ledActiveMask = 0;
    } else if (patternId === LED_PATTERN_ID.P_PIN_CHASE) {
      this.#ledActiveMask = (1 << this.#chaseIndex) & LED_MASK.ALL;
      this.#chaseIndex = (this.#chaseIndex + 1) % 4;
    } else {
      this.#ledActiveMask = LED_MASK.ALL;
    }
    this.emitTelemetry();
  }

  advancePinChase(): void {
    if (this.#ledPatternId === LED_PATTERN_ID.P_PIN_CHASE) {
      this.#ledActiveMask = (1 << this.#chaseIndex) & LED_MASK.ALL;
      this.#chaseIndex = (this.#chaseIndex + 1) % 4;
      this.emitTelemetry();
    }
  }

  clearLeds(): void {
    this.#ledActiveMask = 0;
    this.#ledPatternId = LED_PATTERN_ID.OFF;
    this.#situationId = 0;
    this.#chaseIndex = 0;
    this.emitTelemetry();
  }

  /* ---- 4-SW Physical Button Simulation ---- */

  /** Low-level physical button transition with 30ms debounce model. */
  setButtonLevel(sw: SwitchNumber, pressed: boolean, heldMs = this.#debounceMs): ButtonGesture {
    const bit = 1 << (sw - 1);
    const idx = sw - 1;
    let gesture: ButtonGesture = "none";

    if (pressed) {
      this.#swRawMask |= bit;
      if (heldMs >= this.#debounceMs) {
        this.#swDebouncedMask |= bit;
        this.#pressedAt[idx] = this.#nowMs();
        this.#lastHoldMs = Math.min(0xffff, heldMs);
      }
      // Update active chord mask
      if ((this.#swDebouncedMask & SW_MASK.CHORD_RESET) === SW_MASK.CHORD_RESET) {
        this.#swChordMask = SW_MASK.CHORD_RESET;
        if (heldMs >= this.#resetChordMs) gesture = "chord_reset";
      } else if ((this.#swDebouncedMask & SW_MASK.CHORD_MAINT) === SW_MASK.CHORD_MAINT) {
        this.#swChordMask = SW_MASK.CHORD_MAINT;
        if (heldMs >= this.#longPressMs) gesture = "chord_maint";
      } else if (heldMs >= this.#longPressMs) {
        gesture = "long";
      }
    } else {
      const wasDebounced = (this.#swDebouncedMask & bit) !== 0;
      const inChord = (this.#swChordMask & bit) !== 0;
      this.#swRawMask &= ~bit;
      this.#swDebouncedMask &= ~bit;
      if (inChord) {
        this.#swChordMask = 0;
      } else if (wasDebounced) {
        this.#lastHoldMs = Math.min(0xffff, heldMs);
        gesture = heldMs >= this.#longPressMs ? "long" : "click";
      }
    }

    this.emitTelemetry();
    return gesture;
  }

  /** Convenience helper simulating a complete single-button press & release. */
  pressButton(sw: SwitchNumber, holdMs = 120): ButtonGesture {
    if (holdMs < this.#debounceMs) {
      // Bounce glitch below 30ms debounce: raw blips, debounced stays 0
      const bit = 1 << (sw - 1);
      this.#swRawMask |= bit;
      this.emitTelemetry();
      this.#swRawMask &= ~bit;
      this.emitTelemetry();
      return "none";
    }
    const downGesture = this.setButtonLevel(sw, true, holdMs);
    const upGesture = this.setButtonLevel(sw, false, holdMs);
    return downGesture !== "none" ? downGesture : upGesture;
  }

  /** Convenience helper simulating simultaneous multi-button chord press (e.g. SW2+SW3 reset). */
  pressChord(switches: readonly SwitchNumber[], holdMs: number): ButtonGesture {
    let gesture: ButtonGesture = "none";
    for (const sw of switches) {
      const g = this.setButtonLevel(sw, true, holdMs);
      if (g !== "none") gesture = g;
    }
    for (const sw of switches) {
      this.setButtonLevel(sw, false, holdMs);
    }
    return gesture;
  }

  /** Drives physical SW1 (digit taps) + SW3 (keep digit) LED chase sequence matching firmware nu54_pin_entry.c. */
  simulatePinEntryButtons(pin: string): void {
    this.#chaseIndex = 0;
    this.setLedPattern(LED_PATTERN_ID.P_PIN_START, 4);
    for (let pos = 0; pos < pin.length; pos++) {
      const digit = pin.charCodeAt(pos) - 48;
      this.setLedPattern(LED_PATTERN_ID.P_PIN_CHASE, 4);
      for (let t = 0; t < digit; t++) {
        this.pressButton(1, 80);
        this.setLedPattern(LED_PATTERN_ID.P_PIN_TAP, 4);
        this.setLedPattern(LED_PATTERN_ID.P_PIN_CHASE, 4);
      }
      this.pressButton(3, 120);
      this.setLedPattern(LED_PATTERN_ID.P_PIN_KEEP, 4);
    }
    this.clearLeds();
  }

  /* ---- 0x8c 24-Byte Live Telemetry Snapshot & Emission ---- */

  snapshot(): HwTelemetrySnapshot {
    const waitVal = this.pinWaitValue();
    const waitRem = waitVal === PIN_WAIT_LOCKED || waitVal === PIN_WAIT_LOCKED_RETURNED ? 0 : Math.min(0xffff, waitVal);
    return {
      deviceMode: this.#deviceMode,
      swRawMask: this.#swRawMask & SW_MASK.ALL,
      swDebouncedMask: this.#swDebouncedMask & SW_MASK.ALL,
      swChordMask: this.#swChordMask & SW_MASK.ALL,
      lastHoldMs: this.#lastHoldMs,
      ledActiveMask: this.#ledActiveMask & LED_MASK.ALL,
      ledPatternId: this.#ledPatternId,
      situationId: this.#situationId,
      pinFailCount: this.#pinFailCount,
      pinLockedState: this.pinLockedState(),
      pinWaitRemSec: waitRem,
      bleEpoch: this.#bleEpoch,
      progressPct: this.#progressPct,
      uptimeMs: BigInt(Math.max(0, this.#nowMs() - this.#bootMs)),
    };
  }

  encodeTelemetry(): Uint8Array {
    return encodeTelemetryFrame(this.snapshot());
  }

  emitTelemetry(): Uint8Array {
    const snap = this.snapshot();
    const frame = encodeTelemetryFrame(snap);
    for (const listener of this.#listeners) {
      listener(frame, snap);
    }
    return frame;
  }
}
