// Full NU-54V-DK V2 Spending Hardware Wallet Software Simulator (Design v3, Section 3.5).
//
// Preserves v1 SoftwareDevice (../device.ts) completely untouched while faithfully implementing:
// - BIP-39 24-word TRNG seed generation inside zero-export HdSeedEngine
// - 3-chain BIP-32/44/84 derivation (StableNet 8283, Sepolia 11155111, Bitcoin testnet) up to 8 accounts/chain
// - 0x7f 75-byte V2 extended status header + capability bitmask
// - 0x7a/0x7b legacy EVM return, 0x80 send, 0x82..0x85 HD accounts & address validity proofs
// - 0x87 multi-chain/multi-account uint256 EIP-3009 return (WonReturnVault + registered return address)
// - 0x88 Sepolia/EVM EIP-1559 return tx validation & signing
// - 0x8b BTC return scriptPubKey registration (set-once) & 0x89 BIP-143 P2WPKH PSBT return sweep
// - 0x8c 24-byte real-time 4-SW / 4-LED hardware telemetry snapshot + live event stream
// - 0x8d Factory / Rental / Personal lifecycle + crash-safe zeroization journal (0x5575) + Ed25519 wipe proof
// - OrderEscrow EIP-3009 payment signing with per-payment & daily caps
// - PIN 5-fail exponential backoff & 10-fail lockout (0x7fffffff) -> SW1-only return (0x7ffffffe) -> button reset
// - Fault Injection: ble_drop_frame, pin_wrong_10x, power_loss_during_wipe, clock_skew

import {
  generateKeyPairSync,
  randomBytes,
  sign as cryptoSign,
  verify as cryptoVerify,
  type KeyObject,
} from "node:crypto";
import { keccak_256 } from "@noble/hashes/sha3";
import {
  bigToBytes,
  bytesToBig,
  bytesToHex,
  concat,
  equalBytes,
  FrameWriter,
  hexToBytes,
  orderLockFor,
  orderTokenName,
  ProtocolError,
  Reassembler,
  walletReturnDigestFor,
} from "@nu54/protocol";
import {
  HardwarePanel,
  isValidPinFormat,
  isWeakPin,
  type TelemetryListener,
} from "./hardwarePanel.ts";
import {
  HdSeedEngine,
  returnV2Preimage,
  serializeSignedEip1559,
  validateEip1559ReturnTx,
  type AccountProofResult,
  type DerivedAccountEntry,
} from "./hdSeedEngine.ts";
import {
  CHAIN_CODE,
  CHAIN_SPECS,
  decodeModeAttestation,
  decodeReturnBtcRequest,
  decodeReturnEvmRequest,
  decodeReturnV2Request,
  decodeSetBtcReturnRequest,
  decodeTelemetryRequest,
  DEVICE_MODE,
  encodeModeAttestationBody,
  encodeReturnBtcReply,
  encodeReturnEvmReply,
  encodeReturnV2Reply,
  encodeSetBtcReturnReply,
  encodeSpendingStatusV2,
  HW_V2_OPCODES,
  isValidBtcReturnScript,
  LED_PATTERN_ID,
  MODE_SUBOP,
  modeAttestationPreimage,
  modeRentalChallengeHash,
  modeRentalStatement,
  modeRentalWipeDigest,
  modeWipeStatement,
  SPEND_CAPS,
  SPEND_CAPS_V2_BASE,
  TELEMETRY_SUBOP,
  type ChainCode,
  type DeviceMode,
  type ModeAttestation,
  type ModeSubOp,
  type SpendingStatusV2,
} from "./wireCodec.ts";

export type FaultInjectionKind =
  | "ble_drop_frame"
  | "pin_wrong_10x"
  | "power_loss_during_wipe"
  | "storage_refuse_erase"
  | "clock_skew";

export interface SpendingDeviceV2Config {
  /** 16-byte immutable hardware UID (random if omitted). */
  hwUid?: Uint8Array;
  /** Firmware version uint32 (default 0x00020000 = v2.0.0). */
  fwVersion?: number;
  /** Immutable board Ed25519 identity keypair (generated if omitted; survives wipes). */
  deviceIdentityKeyPair?: { publicKey: KeyObject; privateKey: KeyObject };
  /** Pinned operator Ed25519 public key for Rental provisioning (0x8d subOp=3) & signed wipe (subOp=4). */
  operatorPublicKey?: KeyObject;
  /** Pre-commissioned WonReturnVault contract on StableNet 8283 (allowed target for 0x87 return). */
  authorizedReturnVault?: string;
  /** Enrolled token contract address for legacy 0x7b return. */
  enrolledToken?: string;
  /** Enrolled token EIP-712 signing name (default "NU54 Test USD"). */
  enrolledTokenName?: string;
  /** Per-payment cap & daily cap (in base units). */
  perPaymentCap?: bigint;
  dailyCap?: bigint;
  /** Max gas fee limit for 0x88 EIP-1559 return (default 0.05 ETH). */
  evmMaxFeeWei?: bigint;
  /** Max fee for 0x89 BTC PSBT return (default 50,000 sats). */
  btcMaxFeeSats?: bigint;
  /** Clock in Unix seconds (injectable for deterministic tests). */
  nowSec?: () => number;
  /** Clock in milliseconds for button/LED/telemetry timestamps. */
  nowMs?: () => number;
  /** TRNG source (injectable for BIP-39 test vectors; defaults to CSPRNG randomBytes). */
  random?: (n: number) => Uint8Array;
  /** Physical confirmation callback (SW1=true, SW2=false). Defaults to pressing SW1 automatically. */
  confirmPhysical?: (action: string) => boolean;
  /** PIN prompt callback returning 4-digit PIN string (or null on timeout). */
  promptPin?: (purpose: string) => string | null;
}

interface WipeJournalRecord {
  pending: boolean;
  prevMode: DeviceMode;
  prevSeedHash: Uint8Array;
  rentalGen: bigint;
  wipeNonce: Uint8Array;
}

export interface SignedOrderEscrowResult {
  preimage: Uint8Array;
  digest: string;
  nonce: string;
  signature: Uint8Array; // 65B r||s||v
}

const ZERO_ADDR = "0x" + "00".repeat(20);
const RETURN_MAX_SECONDS = 600n;
const ED25519_SPKI_PREFIX = Uint8Array.of(0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x03, 0x21, 0x00);

/** Extracts the raw 32-byte Ed25519 public key from a Node KeyObject. */
export function exportRawEd25519PublicKey(key: KeyObject): Uint8Array {
  const der = key.export({ type: "spki", format: "der" });
  const bytes = new Uint8Array(der.buffer, der.byteOffset, der.byteLength);
  if (bytes.length !== 44 || !equalBytes(bytes.subarray(0, 12), ED25519_SPKI_PREFIX)) {
    throw new Error("ED25519_SPKI_INVALID");
  }
  return bytes.slice(12, 44);
}

/** Independently verifies a 128-byte 0x8d mode/wipe attestation against its 32B challengeHash & Ed25519 public key. */
export function verifyModeAttestation(
  raw128: Uint8Array,
  challengeHash32: Uint8Array,
  boardIdentityPublicKey: KeyObject,
): { valid: boolean; attestation?: ModeAttestation } {
  try {
    const attestation = decodeModeAttestation(raw128);
    const preimage = modeAttestationPreimage(raw128.subarray(0, 64), challengeHash32);
    const ok = cryptoVerify(null, preimage, boardIdentityPublicKey, attestation.signature);
    return ok ? { valid: true, attestation } : { valid: false };
  } catch {
    return { valid: false };
  }
}

export class SpendingDeviceV2 {
  readonly hwUid: Uint8Array;
  readonly fwVersion: number;
  readonly panel: HardwarePanel;
  readonly #devicePublicKey: KeyObject;
  readonly #devicePrivateKey: KeyObject;
  readonly #operatorPublicKey?: KeyObject;
  readonly #seedEngine = new HdSeedEngine();
  readonly #random: (n: number) => Uint8Array;
  readonly #baseNowSec: () => number;
  readonly #confirmPhysical: (action: string) => boolean;
  readonly #promptPin: (purpose: string) => string | null;

  readonly #authorizedReturnVault?: string;
  readonly #enrolledToken: string;
  readonly #enrolledTokenName: string;
  readonly #perPaymentCap: bigint;
  readonly #dailyCap: bigint;
  readonly #evmMaxFeeWei: bigint;
  readonly #btcMaxFeeSats: bigint;

  // Persistent simulated PSA ITS state (survives reboot, cleared by zeroization)
  #deviceMode: DeviceMode = DEVICE_MODE.FACTORY;
  #zeroizedFlag = false;
  #prevSeedDigest = new Uint8Array(32);
  #rentalGen = 0n;
  #evmReturnAddress: string | null = null;
  #btcReturnScript: Uint8Array | null = null;
  #wipeJournal: WipeJournalRecord | null = null;
  #spentToday = 0n;
  #spentDayBucket = -1n;
  #orderOpen = false;
  #resetNonce: Uint8Array | null = null;
  #bootBlockedByWipe = false;

  // Fault injection state
  readonly #faults = new Set<FaultInjectionKind>();
  #clockSkewSec = 0;

  constructor(cfg: SpendingDeviceV2Config = {}) {
    this.#random = cfg.random ?? ((n) => new Uint8Array(randomBytes(n)));
    this.hwUid = cfg.hwUid ? cfg.hwUid.slice() : this.#random(16);
    if (this.hwUid.length !== 16) throw new Error("HW_UID_LEN");
    this.fwVersion = cfg.fwVersion ?? 0x00020000;
    const kp = cfg.deviceIdentityKeyPair ?? generateKeyPairSync("ed25519");
    this.#devicePublicKey = kp.publicKey;
    this.#devicePrivateKey = kp.privateKey;
    this.#operatorPublicKey = cfg.operatorPublicKey;
    this.#authorizedReturnVault = cfg.authorizedReturnVault?.toLowerCase();
    this.#enrolledToken = (cfg.enrolledToken ?? "0x6cc9a40694b62d37708c498f4f767f13807765ea").toLowerCase();
    this.#enrolledTokenName = cfg.enrolledTokenName ?? orderTokenName;
    this.#perPaymentCap = cfg.perPaymentCap ?? 500_000n;
    this.#dailyCap = cfg.dailyCap ?? 2_000_000n;
    this.#evmMaxFeeWei = cfg.evmMaxFeeWei ?? 50_000_000_000_000_000n;
    this.#btcMaxFeeSats = cfg.btcMaxFeeSats ?? 50_000n;
    this.#baseNowSec = cfg.nowSec ?? (() => Math.floor(Date.now() / 1000));
    this.panel = new HardwarePanel({ nowMs: cfg.nowMs ?? (() => this.#baseNowSec() * 1000) });
    this.#confirmPhysical = cfg.confirmPhysical ?? (() => {
      this.panel.pressButton(1, 150);
      return true;
    });
    this.#promptPin = cfg.promptPin ?? (() => null);
  }

  get identityPublicKey(): KeyObject {
    return this.#devicePublicKey;
  }

  get identityPublicKeyRaw(): Uint8Array {
    return exportRawEd25519PublicKey(this.#devicePublicKey);
  }

  get operatorPublicKeyRaw(): Uint8Array | null {
    return this.#operatorPublicKey ? exportRawEd25519PublicKey(this.#operatorPublicKey) : null;
  }

  get deviceMode(): DeviceMode {
    return this.#deviceMode;
  }

  get rentalGen(): bigint {
    return this.#rentalGen;
  }

  get zeroizedFlag(): boolean {
    return this.#zeroizedFlag;
  }

  get hasWallet(): boolean {
    return this.#seedEngine.hasSeed;
  }

  get masterFingerprint(): number {
    return this.#seedEngine.masterFingerprint;
  }

  get primaryAccount(): string {
    return this.#seedEngine.hasSeed ? this.#seedEngine.deriveAccount(CHAIN_CODE.STABLENET, 0).address : ZERO_ADDR;
  }

  get evmReturnAddress(): string | null {
    return this.#evmReturnAddress;
  }

  get btcReturnScript(): Uint8Array | null {
    return this.#btcReturnScript ? this.#btcReturnScript.slice() : null;
  }

  get wipeJournalPending(): boolean {
    return this.#wipeJournal?.pending === true;
  }

  nowSec(): number {
    return this.#baseNowSec() + this.#clockSkewSec;
  }

  /** Subscribes to real-time 24-byte 0x8c telemetry frames pushed to the paired mobile app. */
  onTelemetry(listener: TelemetryListener): () => void {
    return this.panel.onTelemetry(listener);
  }

  setOrderOpen(open: boolean): void {
    this.#orderOpen = open;
  }

  /* ---- Fault Injection API (Section 3.5) ---- */

  injectFault(fault: FaultInjectionKind, clockSkewSeconds = 600): void {
    this.#faults.add(fault);
    if (fault === "clock_skew") this.#clockSkewSec = clockSkewSeconds;
    if (fault === "pin_wrong_10x") {
      const lockable = this.#evmReturnAddress !== null;
      for (let i = 0; i < 10 && !this.panel.isPinLocked; i++) {
        // Bypass wait timer to rapidly inject 10 consecutive wrong PINs for lockout testing
        this.panel.verifyPin("0000", lockable);
        if (this.panel.pinWaitValue() > 0 && !this.panel.isPinLocked) {
          this.#clockSkewSec += this.panel.pinWaitValue() + 1;
        }
      }
    }
  }

  clearFault(fault: FaultInjectionKind): void {
    this.#faults.delete(fault);
    if (fault === "clock_skew") this.#clockSkewSec = 0;
  }

  hasFault(fault: FaultInjectionKind): boolean {
    return this.#faults.has(fault);
  }

  /** Simulates power-cycle / reboot and executes nu54_hw_v2_boot_check crash-safe wipe recovery. */
  reboot(): { recoveredPendingWipe: boolean } {
    this.#resetNonce = null;
    this.panel.onPowerCycle();
    if (this.#wipeJournal?.pending) {
      this.#bootBlockedByWipe = true;
      this.#completePendingWipe();
      this.#bootBlockedByWipe = false;
      return { recoveredPendingWipe: true };
    }
    this.panel.setDeviceMode(this.#deviceMode);
    return { recoveredPendingWipe: false };
  }

  /** Physical SW2+SW3 reset chord -> PIN (or PIN-free if locked-returned) -> SW1 long confirmation -> crash-safe wipe. */
  triggerPhysicalButtonReset(confirmSw1Long = true): ModeAttestation {
    if (this.#deviceMode === DEVICE_MODE.FACTORY || this.#orderOpen) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 21);
      throw new Error("BUTTON_RESET_REFUSED");
    }
    const gesture = this.panel.pressChord([2, 3], 3100);
    if (gesture !== "chord_reset") throw new Error("RESET_CHORD_INCOMPLETE");

    // A locked board that already signed its return needs NO PIN; otherwise verify PIN!
    if (!this.panel.isPinLockedReturned) {
      if (this.panel.isPinLocked) {
        this.panel.setLedPattern(LED_PATTERN_ID.P_PIN_LOCKED, 23);
        throw new Error("PIN_LOCKED_RETURN_REQUIRED_BEFORE_RESET");
      }
      const pin = this.#promptPin("button_reset");
      if (!pin || this.panel.verifyPin(pin, this.#evmReturnAddress !== null) !== "ok") {
        throw new Error("BUTTON_RESET_PIN_FAILED");
      }
    }

    this.panel.setLedPattern(LED_PATTERN_ID.P_RESET_ARMED, 19);
    if (!confirmSw1Long) {
      this.panel.pressButton(2, 100);
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 21);
      throw new Error("BUTTON_RESET_CANCELLED");
    }
    const g = this.panel.pressButton(1, 1200);
    if (g !== "long") throw new Error("BUTTON_RESET_SW1_LONG_REQUIRED");

    const wipeNonce = this.#random(32);
    this.#executeZeroize(wipeNonce);
    this.panel.setLedPattern(LED_PATTERN_ID.P_RESET_DONE, 20);
    return decodeModeAttestation(this.#signModeAttestation(MODE_SUBOP.ZEROIZE_FACTORY_RESET, wipeNonce));
  }

  /** Signs an OrderEscrow EIP-3009 ReceiveWithAuthorization payment (requires EVM return registered, SW1 + PIN, caps). */
  signOrderEscrowPayment(
    unsignedQuote672: Uint8Array,
    confirmerAddress: string,
    tokenName = this.#enrolledTokenName,
  ): SignedOrderEscrowResult {
    this.#ensureReadyForOperation();
    if (!this.#seedEngine.hasSeed) throw new Error("NO_WALLET");
    if (!this.#evmReturnAddress) throw new Error("RETURN_ADDRESS_REQUIRED_BEFORE_PAYMENT");
    if (this.panel.isPinLocked) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_PIN_LOCKED, 15);
      throw new Error("PIN_LOCKED");
    }
    if (unsignedQuote672.length !== 672) throw new Error("ORDER_QUOTE_LEN");
    const payerAddr = bytesToHex(unsignedQuote672.subarray(288 + 12, 320), true);
    if (payerAddr !== this.primaryAccount) throw new Error("ORDER_PAYER_MISMATCH");
    const expiresAt = bytesToBig(unsignedQuote672.subarray(576, 608));
    if (expiresAt <= BigInt(this.nowSec())) throw new Error("ORDER_EXPIRED");
    // Extract amount from quote offset 384..415 (quote-v2 layout)
    const amount = bytesToBig(unsignedQuote672.subarray(384, 416));
    if (amount <= 0n || amount > this.#perPaymentCap) throw new Error("OVER_PER_PAYMENT_CAP");
    if (amount > this.#dailyLeft()) throw new Error("OVER_DAILY_CAP");

    this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
    if (!this.#confirmPhysical("order_escrow_payment")) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 9);
      throw new Error("USER_REJECTED");
    }
    this.panel.setLedPattern(LED_PATTERN_ID.P_PRESSED, 4);
    this.#verifyPinOrThrow("order_escrow_payment");

    const lock = orderLockFor(tokenName, unsignedQuote672, confirmerAddress);
    const sig = this.#seedEngine.signDigestWithAccount(CHAIN_CODE.STABLENET, 0, hexToBytes(lock.digest));
    this.#chargeDaily(amount);
    this.panel.setLedPattern(LED_PATTERN_ID.P_SIGNED, 6);
    return { preimage: lock.preimage, digest: lock.digest, nonce: lock.nonce, signature: sig };
  }

  /** Convenience direct account list helper (zero-export: returns public keys & addresses only). */
  getActiveAccounts(): DerivedAccountEntry[] {
    return this.#seedEngine.listActiveAccounts();
  }

  /** Convenience 0x85 account proof helper returning parsed + wire form. */
  proveAccount(chainCode: ChainCode, index: number, challenge32: Uint8Array): AccountProofResult {
    this.#ensureReadyForOperation();
    return this.#seedEngine.proveAccount(chainCode, index, challenge32, (stmt) =>
      this.#signWithBoardIdentity(stmt),
    );
  }

  /** Main binary opcode dispatcher matching NU-54V-DK firmware wire protocol (0x79..0x8d). */
  handleOpcode(payload: Uint8Array): Uint8Array {
    if (payload.length === 0) throw new Error("EMPTY_OPCODE");
    const op = payload[0];

    // If a crash-safe wipe is pending, block ALL BLE commands until reboot completes it!
    if (this.#bootBlockedByWipe || this.#wipeJournal?.pending) {
      throw new Error("WIPE_PENDING_BLOCKED");
    }

    switch (op) {
      case HW_V2_OPCODES.SPEND_STATUS:
        return this.#handleStatus0x7f(payload);
      case HW_V2_OPCODES.SET_RETURN:
        return this.#handleSetEvmReturn0x7a(payload);
      case HW_V2_OPCODES.RETURN_LEGACY:
        return this.#handleLegacyReturn0x7b(payload);
      case HW_V2_OPCODES.RESET:
        return this.#handleReset0x7c(payload);
      case HW_V2_OPCODES.RESET_NONCE:
        return this.#handleResetNonce0x7d(payload);
      case HW_V2_OPCODES.OPERATOR_RESET:
        return this.#handleOperatorReset0x7e(payload);
      case HW_V2_OPCODES.CHAINS:
        if (payload.length !== 1) throw new Error("BAD_CHAINS_REQ");
        return this.#seedEngine.encodeChainsReply();
      case HW_V2_OPCODES.ACCOUNT_ADD:
        return this.#handleAccountAdd0x83(payload);
      case HW_V2_OPCODES.ACCOUNTS:
        if (payload.length !== 1) throw new Error("BAD_ACCOUNTS_REQ");
        return this.#seedEngine.encodeAccountsReply();
      case HW_V2_OPCODES.ACCOUNT_PROOF:
        return this.#handleAccountProof0x85(payload);
      case HW_V2_OPCODES.PIN_CHANGE:
        return this.#handlePinChange0x8a(payload);
      case HW_V2_OPCODES.RETURN_V2:
        return this.#handleReturnV2_0x87(payload);
      case HW_V2_OPCODES.RETURN_EVM:
        return this.#handleReturnEvm0x88(payload);
      case HW_V2_OPCODES.RETURN_BTC:
        return this.#handleReturnBtc0x89(payload);
      case HW_V2_OPCODES.SET_BTC_RETURN:
        return this.#handleSetBtcReturn0x8b(payload);
      case HW_V2_OPCODES.HW_TELEMETRY:
        return this.#handleTelemetry0x8c(payload);
      case HW_V2_OPCODES.MODE_LIFECYCLE:
        return this.#handleModeLifecycle0x8d(payload);
      default:
        throw new Error(`UNSUPPORTED_OPCODE_0x${op.toString(16)}`);
    }
  }

  /* ---- Individual Opcode Handlers ---- */

  #handleStatus0x7f(payload: Uint8Array): Uint8Array {
    if (payload.length !== 1) throw new Error("BAD_STATUS_REQ");
    const btcLen = this.#btcReturnScript ? this.#btcReturnScript.length : 0;
    const status: SpendingStatusV2 = {
      evmReturnSet: this.#evmReturnAddress !== null,
      primaryAccount: this.primaryAccount,
      evmReturnAddress: this.#evmReturnAddress ?? ZERO_ADDR,
      perPayment: this.#perPaymentCap,
      daily: this.#dailyCap,
      pinWait: this.panel.pinWaitValue(),
      orderOpen: this.#orderOpen,
      leftToday: this.#dailyLeft(),
      capabilities: SPEND_CAPS_V2_BASE | (btcLen > 0 ? SPEND_CAPS.BTC_RETURN_SET : 0),
      deviceMode: this.#deviceMode,
      pinFailCount: this.panel.pinFailCount,
      btcReturnScriptLen: btcLen,
    };
    return encodeSpendingStatusV2(status, true);
  }

  #handleSetEvmReturn0x7a(payload: Uint8Array): Uint8Array {
    if (payload.length !== 21 || !this.#seedEngine.hasSeed) throw new Error("SET_RETURN_BAD");
    const addr = bytesToHex(payload.subarray(1, 21), true);
    if (addr === ZERO_ADDR || addr === this.primaryAccount || this.#evmReturnAddress !== null) {
      throw new Error("SET_RETURN_REFUSED");
    }
    this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
    if (!this.#confirmPhysical("set_evm_return")) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 9);
      return Uint8Array.of(0);
    }
    this.panel.setLedPattern(LED_PATTERN_ID.P_PRESSED, 4);
    this.#verifyPinOrThrow("set_evm_return");
    this.#evmReturnAddress = addr;
    this.panel.clearLeds();
    return concat(Uint8Array.of(HW_V2_OPCODES.SET_RETURN), payload.subarray(1, 21));
  }

  #handleLegacyReturn0x7b(payload: Uint8Array): Uint8Array {
    if (payload.length !== 49 || !this.#seedEngine.hasSeed || !this.#evmReturnAddress || this.#orderOpen) {
      throw new Error("RETURN_LEGACY_REFUSED");
    }
    const view = new DataView(payload.buffer, payload.byteOffset, payload.byteLength);
    const amount = view.getBigUint64(1);
    const validBefore = view.getBigUint64(9);
    const nonce = payload.subarray(17, 49);
    const now = BigInt(this.nowSec());
    if (amount === 0n || !nonce.some(Boolean) || validBefore <= now || validBefore - now > RETURN_MAX_SECONDS) {
      throw new Error("RETURN_LEGACY_BOUNDS");
    }
    this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
    if (!this.#confirmPhysical("return_legacy")) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 9);
      return Uint8Array.of(0);
    }
    const locked = this.panel.isPinLocked;
    this.panel.setLedPattern(LED_PATTERN_ID.P_PRESSED, locked ? 16 : 4);
    if (!locked) this.#verifyPinOrThrow("return_legacy");

    const digest = walletReturnDigestFor(this.#enrolledTokenName, {
      token: this.#enrolledToken,
      from: this.primaryAccount,
      to: this.#evmReturnAddress,
      amount,
      validBefore,
      nonce: bytesToHex(nonce, false),
    });
    const sig = this.#seedEngine.signDigestWithAccount(CHAIN_CODE.STABLENET, 0, digest);
    if (locked) this.panel.markLockedReturned();
    else this.panel.setLedPattern(LED_PATTERN_ID.P_SIGNED, 7);
    return concat(Uint8Array.of(HW_V2_OPCODES.RETURN_LEGACY), hexToBytes(this.#evmReturnAddress), sig);
  }

  #handleReset0x7c(payload: Uint8Array): Uint8Array {
    if (payload.length !== 1 || this.#orderOpen || !this.#seedEngine.hasSeed) throw new Error("RESET_REFUSED");
    this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
    if (!this.#confirmPhysical("owner_reset")) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 9);
      return Uint8Array.of(0);
    }
    this.#verifyPinOrThrow("owner_reset");
    this.#executeZeroize(this.#random(32));
    this.panel.setLedPattern(LED_PATTERN_ID.P_RESET_DONE, 18);
    return Uint8Array.of(HW_V2_OPCODES.RESET);
  }

  #handleResetNonce0x7d(payload: Uint8Array): Uint8Array {
    if (payload.length !== 1) throw new Error("RESET_NONCE_BAD");
    this.#resetNonce = this.#random(32);
    return concat(Uint8Array.of(HW_V2_OPCODES.RESET_NONCE), this.#resetNonce);
  }

  #handleOperatorReset0x7e(payload: Uint8Array): Uint8Array {
    if (payload.length !== 97 || !this.#resetNonce || !this.#operatorPublicKey || this.#orderOpen) {
      throw new Error("OPERATOR_RESET_REFUSED");
    }
    const nonce = payload.subarray(1, 33);
    const sig = payload.subarray(33, 97);
    const expected = this.#resetNonce;
    this.#resetNonce = null; // one-time use
    if (!equalBytes(nonce, expected)) throw new Error("OPERATOR_RESET_NONCE");
    const stmt = modeWipeStatement(this.hwUid, this.#rentalGen, nonce);
    if (!cryptoVerify(null, stmt, this.#operatorPublicKey, sig)) throw new Error("OPERATOR_RESET_SIG");
    this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
    if (!this.#confirmPhysical("operator_reset")) return Uint8Array.of(0);
    this.#executeZeroize(nonce);
    this.panel.setLedPattern(LED_PATTERN_ID.P_RESET_DONE, 18);
    return Uint8Array.of(HW_V2_OPCODES.OPERATOR_RESET);
  }

  #handleAccountAdd0x83(payload: Uint8Array): Uint8Array {
    if (payload.length !== 6 || !this.#seedEngine.hasSeed) throw new Error("ACCOUNT_ADD_BAD");
    const chain = payload[1] as ChainCode;
    if (chain !== 1 && chain !== 2 && chain !== 3) throw new Error("ACCOUNT_ADD_CHAIN");
    const index = new DataView(payload.buffer, payload.byteOffset + 2, 4).getUint32(0);
    if (this.#seedEngine.hasAccount(chain, index)) {
      const e = this.#seedEngine.deriveAccount(chain, index);
      return concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, e.chainCode), bigToBytes(BigInt(e.index), 4), e.publicKey, e.hash);
    }
    this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
    if (!this.#confirmPhysical("account_add")) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 9);
      return Uint8Array.of(0);
    }
    const { entry } = this.#seedEngine.addAccount(chain, index);
    this.panel.setLedPattern(LED_PATTERN_ID.P_SIGNED, 7);
    return concat(
      Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, entry.chainCode),
      bigToBytes(BigInt(entry.index), 4),
      entry.publicKey,
      entry.hash,
    );
  }

  #handleAccountProof0x85(payload: Uint8Array): Uint8Array {
    if (payload.length !== 38 || !this.#seedEngine.hasSeed) throw new Error("ACCOUNT_PROOF_BAD");
    const chain = payload[1] as ChainCode;
    if (chain !== 1 && chain !== 2 && chain !== 3) throw new Error("ACCOUNT_PROOF_CHAIN");
    const index = new DataView(payload.buffer, payload.byteOffset + 2, 4).getUint32(0);
    const challenge = payload.subarray(6, 38);
    return this.proveAccount(chain, index, challenge).wireReply;
  }

  #handlePinChange0x8a(payload: Uint8Array): Uint8Array {
    if (payload.length !== 1 || !this.#seedEngine.hasSeed) throw new Error("PIN_CHANGE_BAD");
    if (this.panel.isPinLocked) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_PIN_LOCKED, 15);
      throw new Error("PIN_LOCKED");
    }
    this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
    if (!this.#confirmPhysical("pin_change")) return Uint8Array.of(0);
    this.#verifyPinOrThrow("pin_change_old");
    const new1 = this.#promptPin("pin_change_new_1");
    const new2 = this.#promptPin("pin_change_new_2");
    if (!new1 || new1 !== new2 || !isValidPinFormat(new1) || isWeakPin(new1)) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 13);
      throw new Error("WEAK_OR_MISMATCHED_NEW_PIN");
    }
    this.panel.setPin(new1);
    return Uint8Array.of(HW_V2_OPCODES.PIN_CHANGE);
  }

  #handleReturnV2_0x87(payload: Uint8Array): Uint8Array {
    if (!this.#seedEngine.hasSeed || this.#orderOpen) throw new Error("RETURN_V2_NOT_READY");
    const req = decodeReturnV2Request(payload);
    if (!this.#seedEngine.hasAccount(req.chainCode, req.accountIndex)) throw new Error("RETURN_V2_INACTIVE_ACCOUNT");
    const now = BigInt(this.nowSec());
    if (req.validBefore <= now || req.validAfter > now || req.validBefore - now > RETURN_MAX_SECONDS) {
      throw new Error("RETURN_V2_TIME_BOUNDS");
    }
    // Chip destination policy: MUST match commissioned WonReturnVault on 8283 OR registered EVM return address (0x7a).
    // Contract A (H-01): matchesVault takes precedence on StableNet when both addresses coincide.
    const toLower = req.toAddress.toLowerCase();
    const matchesVault =
      this.#authorizedReturnVault !== undefined &&
      this.#authorizedReturnVault !== ZERO_ADDR &&
      req.chainCode === CHAIN_CODE.STABLENET &&
      toLower === this.#authorizedReturnVault;
    const matchesRegistered = this.#evmReturnAddress !== null && toLower === this.#evmReturnAddress;
    if (!matchesVault && !matchesRegistered) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 11);
      throw new Error("RETURN_V2_UNAUTHORIZED_DESTINATION");
    }

    this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
    if (!this.#confirmPhysical("return_v2")) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 9);
      return Uint8Array.of(0);
    }

    const locked = this.panel.isPinLocked;
    this.panel.setLedPattern(LED_PATTERN_ID.P_PRESSED, locked ? 16 : 4);
    // PIN-locked board allows SW1 alone to return to registered address / commissioned vault!
    if (!locked) {
      this.#verifyPinOrThrow("return_v2");
    }

    const account = this.#seedEngine.deriveAccount(req.chainCode, req.accountIndex);
    const preimage = returnV2Preimage(req, account.address, matchesVault);
    const digest = keccak_256(preimage);
    const sig = this.#seedEngine.signDigestWithAccount(req.chainCode, req.accountIndex, digest);
    if (locked) this.panel.markLockedReturned();
    else this.panel.setLedPattern(LED_PATTERN_ID.P_SIGNED, 7);
    return encodeReturnV2Reply(0, sig);
  }

  #handleReturnEvm0x88(payload: Uint8Array): Uint8Array {
    if (!this.#seedEngine.hasSeed || this.#orderOpen || !this.#evmReturnAddress) {
      throw new Error("RETURN_EVM_NOT_READY");
    }
    const req = decodeReturnEvmRequest(payload);
    if (!this.#seedEngine.hasAccount(req.chainCode, req.accountIndex)) throw new Error("RETURN_EVM_INACTIVE_ACCOUNT");
    const chainId = CHAIN_SPECS[req.chainCode].chainId;
    const validated = validateEip1559ReturnTx(
      req.unsignedEip1559Rlp,
      chainId,
      this.#evmReturnAddress,
      this.#evmMaxFeeWei,
    );

    this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
    if (!this.#confirmPhysical("return_evm")) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 9);
      return Uint8Array.of(0);
    }
    const locked = this.panel.isPinLocked;
    this.panel.setLedPattern(LED_PATTERN_ID.P_PRESSED, locked ? 16 : 4);
    if (!locked) this.#verifyPinOrThrow("return_evm");

    const sig = this.#seedEngine.signDigestWithAccount(req.chainCode, req.accountIndex, validated.digest);
    const signedTx = serializeSignedEip1559(validated.listBody, sig);
    if (locked) this.panel.markLockedReturned();
    else this.panel.setLedPattern(LED_PATTERN_ID.P_SIGNED, 7);
    return encodeReturnEvmReply(signedTx);
  }

  #handleSetBtcReturn0x8b(payload: Uint8Array): Uint8Array {
    if (!this.#seedEngine.hasSeed) throw new Error("BTC_RETURN_NO_WALLET");
    const req = decodeSetBtcReturnRequest(payload);
    if (req.action === 0) {
      return encodeSetBtcReturnReply(this.#btcReturnScript !== null, this.#btcReturnScript ?? new Uint8Array(0));
    }
    // Set once per wallet until factory reset
    if (this.#btcReturnScript !== null) throw new Error("BTC_RETURN_ALREADY_SET");
    if (!isValidBtcReturnScript(req.script)) throw new Error("BTC_RETURN_INVALID_SCRIPT");
    this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
    if (!this.#confirmPhysical("set_btc_return")) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 9);
      return Uint8Array.of(0);
    }
    this.panel.setLedPattern(LED_PATTERN_ID.P_PRESSED, 4);
    this.#verifyPinOrThrow("set_btc_return");
    this.#btcReturnScript = req.script.slice();
    this.panel.clearLeds();
    return encodeSetBtcReturnReply(true, this.#btcReturnScript);
  }

  #handleReturnBtc0x89(payload: Uint8Array): Uint8Array {
    if (!this.#seedEngine.hasSeed || this.#orderOpen || !this.#btcReturnScript) {
      throw new Error("RETURN_BTC_NOT_READY");
    }
    const req = decodeReturnBtcRequest(payload);
    // Validate & sign strictly enforcing registered BTC return script or verified BIP-84 change
    // Pre-check before prompting user so unauthorized PSBTs fail immediately!
    this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
    const signedTx = this.#seedEngine.signBtcReturnPsbt(
      req.accountIndex,
      req.psbt,
      this.#btcReturnScript,
      this.#btcMaxFeeSats,
    );
    if (!this.#confirmPhysical("return_btc")) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 9);
      return Uint8Array.of(0);
    }
    const locked = this.panel.isPinLocked;
    this.panel.setLedPattern(LED_PATTERN_ID.P_PRESSED, locked ? 16 : 4);
    if (!locked) this.#verifyPinOrThrow("return_btc");
    if (locked) this.panel.markLockedReturned();
    else this.panel.setLedPattern(LED_PATTERN_ID.P_SIGNED, 7);
    return encodeReturnBtcReply(signedTx);
  }

  #handleTelemetry0x8c(payload: Uint8Array): Uint8Array {
    const subOp = decodeTelemetryRequest(payload);
    if (subOp === TELEMETRY_SUBOP.SUBSCRIBE) this.panel.setTelemetrySubscribed(true);
    else if (subOp === TELEMETRY_SUBOP.UNSUBSCRIBE) this.panel.setTelemetrySubscribed(false);
    return this.panel.encodeTelemetry();
  }

  #handleModeLifecycle0x8d(payload: Uint8Array): Uint8Array {
    if (payload.length < 2) throw new Error("MODE_REQ_SHORT");
    const subOp = payload[1] as ModeSubOp;

    switch (subOp) {
      case MODE_SUBOP.GET_MODE_ATTESTATION: {
        if (payload.length !== 34) throw new Error("MODE_GET_LEN");
        const nonce = payload.subarray(2, 34);
        if (!nonce.some(Boolean)) throw new Error("MODE_GET_NONCE");
        return this.#signModeAttestation(MODE_SUBOP.GET_MODE_ATTESTATION, nonce);
      }
      case MODE_SUBOP.ENTER_PERSONAL_OWNER: {
        if (payload.length !== 34) throw new Error("MODE_PERSONAL_LEN");
        const ownerHash = payload.subarray(2, 34);
        if (!ownerHash.some(Boolean)) throw new Error("MODE_PERSONAL_OWNER_HASH");
        if (this.#deviceMode !== DEVICE_MODE.FACTORY) throw new Error("MODE_MUST_BE_FACTORY");
        this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
        if (!this.#confirmPhysical("enter_personal_owner")) {
          this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 9);
          throw new Error("USER_REJECTED");
        }
        const initialPin = this.#promptPin("enroll_pin") ?? "2580";
        this.panel.setPin(initialPin);
        this.#seedEngine.createFromTrng(this.#random);
        this.#deviceMode = DEVICE_MODE.PERSONAL;
        this.#zeroizedFlag = false;
        this.panel.setDeviceMode(DEVICE_MODE.PERSONAL);
        this.panel.clearLeds();
        return this.#signModeAttestation(MODE_SUBOP.ENTER_PERSONAL_OWNER, ownerHash);
      }
      case MODE_SUBOP.ENTER_RENTAL_PROVISION: {
        if (payload.length !== 74 || !this.#operatorPublicKey) throw new Error("MODE_RENTAL_REQ");
        if (this.#deviceMode !== DEVICE_MODE.FACTORY) throw new Error("MODE_MUST_BE_FACTORY");
        const rentalGen = new DataView(payload.buffer, payload.byteOffset + 2, 8).getBigUint64(0);
        const opSig = payload.subarray(10, 74);
        if (rentalGen <= this.#rentalGen) throw new Error("MODE_RENTAL_ROLLBACK");
        const stmt = modeRentalStatement(this.hwUid, rentalGen);
        if (!cryptoVerify(null, stmt, this.#operatorPublicKey, opSig)) throw new Error("MODE_RENTAL_BAD_SIG");
        const initialPin = this.#promptPin("rental_pin") ?? "2580";
        this.panel.setPin(initialPin);
        this.#seedEngine.createFromTrng(this.#random);
        this.#rentalGen = rentalGen;
        this.#deviceMode = DEVICE_MODE.RENTAL;
        this.#zeroizedFlag = false;
        this.panel.setDeviceMode(DEVICE_MODE.RENTAL);
        this.panel.clearLeds();
        const challengeHash = modeRentalChallengeHash(rentalGen, exportRawEd25519PublicKey(this.#operatorPublicKey));
        return this.#signModeAttestation(MODE_SUBOP.ENTER_RENTAL_PROVISION, challengeHash);
      }
      case MODE_SUBOP.ZEROIZE_FACTORY_RESET: {
        if (this.#orderOpen) throw new Error("MODE_WIPE_ORDER_OPEN");
        if (this.#deviceMode === DEVICE_MODE.FACTORY) throw new Error("MODE_ALREADY_FACTORY");
        const hasOpSig = payload.length === 98;
        if (payload.length !== 34 && !hasOpSig) throw new Error("MODE_WIPE_REQ");
        const wipeNonce = payload.subarray(2, 34);
        if (!wipeNonce.some(Boolean)) throw new Error("MODE_WIPE_NONCE");
        if (hasOpSig) {
          if (!this.#operatorPublicKey) throw new Error("MODE_WIPE_NO_OPERATOR_KEY");
          const authSig = payload.subarray(34, 98);
          const wipeDigest = modeRentalWipeDigest(this.hwUid, this.#rentalGen, wipeNonce);
          if (!cryptoVerify(null, wipeDigest, this.#operatorPublicKey, authSig)) throw new Error("MODE_WIPE_BAD_SIG");
        } else if (this.#deviceMode === DEVICE_MODE.RENTAL) {
          throw new Error("RENTAL_WIPE_AUTH_REQUIRED");
        } else {
          // PERSONAL mode: 34-byte owner wipe strictly requires physical SW1 + PIN verification!
          this.panel.setLedPattern(LED_PATTERN_ID.P_WAITING, 3);
          if (!this.#confirmPhysical("zeroize_factory_reset")) {
            this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 9);
            throw new Error("USER_REJECTED");
          }
          this.panel.setLedPattern(LED_PATTERN_ID.P_PRESSED, 4);
          this.#verifyPinOrThrow("zeroize_factory_reset");
        }
        this.#executeZeroize(wipeNonce);
        this.panel.setLedPattern(LED_PATTERN_ID.P_RESET_DONE, 18);
        return this.#signModeAttestation(MODE_SUBOP.ZEROIZE_FACTORY_RESET, wipeNonce);
      }
      default:
        throw new Error("MODE_UNKNOWN_SUBOP");
    }
  }

  /* ---- Internal Helpers ---- */

  #ensureReadyForOperation(): void {
    if (this.#bootBlockedByWipe || this.#wipeJournal?.pending) throw new Error("WIPE_PENDING_BLOCKED");
  }

  #verifyPinOrThrow(purpose: string): void {
    const candidate = this.#promptPin(purpose);
    if (candidate === null) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 10);
      throw new Error("PIN_TIMEOUT");
    }
    this.panel.simulatePinEntryButtons(candidate);
    const res = this.panel.verifyPin(candidate, this.#evmReturnAddress !== null);
    if (res !== "ok") throw new Error(`PIN_${res.toUpperCase()}`);
  }

  #executeZeroize(wipeNonce: Uint8Array): void {
    const prevSeedHash = this.#seedEngine.seedDigest();
    // Step 1: Sync-flush crash-safe WIPE_JOURNAL_UID (0x5575) pending=1 BEFORE erasing any slot
    this.#wipeJournal = {
      pending: true,
      prevMode: this.#deviceMode,
      prevSeedHash: prevSeedHash.slice(),
      rentalGen: this.#rentalGen,
      wipeNonce: wipeNonce.slice(),
    };
    // Fault Injection: simulate abrupt power loss right after journal commit!
    if (this.#faults.has("power_loss_during_wipe")) {
      this.#faults.delete("power_loss_during_wipe");
      throw new Error("FAULT_POWER_LOSS_DURING_WIPE");
    }
    this.#completePendingWipe();
  }

  #completePendingWipe(): void {
    if (!this.#wipeJournal) return;
    if (this.#faults.has("storage_refuse_erase")) {
      this.panel.setLedPattern(LED_PATTERN_ID.P_FAILED, 25);
      throw new Error("FAULT_STORAGE_REFUSE_ERASE");
    }
    const j = this.#wipeJournal;
    // Step 3: Wipe seed (0x5573), accounts (0x5574), EVM return (0x5572), BTC return (0x5576), PIN, RAM
    this.#seedEngine.zeroize();
    this.#evmReturnAddress = null;
    this.#btcReturnScript = null;
    this.#spentToday = 0n;
    this.#spentDayBucket = -1n;
    this.#orderOpen = false;
    this.#resetNonce = null;
    this.panel.erasePin();
    // Step 4: Mark FACTORY + zeroizedFlag=1 + clear journal
    this.#prevSeedDigest = j.prevSeedHash.slice();
    this.#deviceMode = DEVICE_MODE.FACTORY;
    this.#zeroizedFlag = true;
    this.#wipeJournal = null;
    this.panel.setDeviceMode(DEVICE_MODE.FACTORY);
  }

  #signWithBoardIdentity(msg: Uint8Array): Uint8Array {
    const sig = cryptoSign(null, msg, this.#devicePrivateKey);
    return new Uint8Array(sig.buffer, sig.byteOffset, sig.byteLength);
  }

  #signModeAttestation(subOp: ModeSubOp, challengeHash32: Uint8Array): Uint8Array {
    const body = encodeModeAttestationBody({
      subOp,
      deviceMode: this.#deviceMode,
      zeroizedFlag: this.#zeroizedFlag,
      hwUid: this.hwUid,
      prevSeedDigest: this.#prevSeedDigest,
      rentalGen: this.#rentalGen,
      fwVersion: this.fwVersion,
    });
    const sig = this.#signWithBoardIdentity(modeAttestationPreimage(body, challengeHash32));
    return concat(body, sig);
  }

  #dayBucket(): bigint {
    return BigInt(Math.floor(this.nowSec() / 86400));
  }

  #dailyLeft(): bigint {
    const bucket = this.#dayBucket();
    const spent = bucket === this.#spentDayBucket ? this.#spentToday : 0n;
    return spent >= this.#dailyCap ? 0n : this.#dailyCap - spent;
  }

  #chargeDaily(amount: bigint): void {
    const bucket = this.#dayBucket();
    if (bucket !== this.#spentDayBucket) {
      this.#spentDayBucket = bucket;
      this.#spentToday = 0n;
    }
    this.#spentToday += amount;
  }
}

/** Framed BLE link wrapper over @nu54/protocol FrameWriter/Reassembler for SpendingDeviceV2. */
export class SpendingDeviceV2Link {
  readonly device: SpendingDeviceV2;
  readonly #deviceRx = new Reassembler();
  readonly #deviceTx: FrameWriter;
  readonly #centralRx = new Reassembler();
  readonly #centralTx: FrameWriter;

  constructor(device: SpendingDeviceV2, attMtu = 185) {
    this.device = device;
    this.#deviceTx = new FrameWriter(attMtu);
    this.#centralTx = new FrameWriter(attMtu);
  }

  /** Subscribes to live 24-byte 0x8c hardware telemetry frames emitted on SW/LED/PIN transitions. */
  subscribeTelemetry(cb: (frame: Uint8Array) => void): () => void {
    return this.device.onTelemetry((frame) => cb(frame.slice()));
  }

  /** Sends one raw opcode payload over fragmented BLE frames and returns the reassembled reply payload. */
  exchange(payload: Uint8Array): Uint8Array {
    const fragments = this.#centralTx.write(payload);
    let replyBody: Uint8Array | null = null;
    for (let i = 0; i < fragments.length; i++) {
      if (this.device.hasFault("ble_drop_frame") && i === 0) {
        this.device.clearFault("ble_drop_frame");
        throw new ProtocolError("BAD_FRAME", "injected ble_drop_frame fault");
      }
      const res = this.#deviceRx.feed(fragments[i]);
      if (res.status === "done") {
        const reply = this.device.handleOpcode(res.body);
        for (const back of this.#deviceTx.write(reply)) {
          const backRes = this.#centralRx.feed(back);
          if (backRes.status === "done") replyBody = backRes.body;
        }
      }
    }
    if (!replyBody) throw new Error("NO_REPLY_FROM_DEVICE");
    return replyBody;
  }
}
