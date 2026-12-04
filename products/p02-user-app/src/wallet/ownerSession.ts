import {p256} from '@noble/curves/p256';
import {sha256} from '@noble/hashes/sha256';
import {
  dollarToken, fromBoard, toBoard, type PaymentToken,
  bigToBytes, bytesToBig, bytesToHex, concat, equalBytes, encodeV2StreamFrame, encodeApprovalProgressOffer, encodePaymentReview, readPaymentReview, fromBase64, hexToBytes, toBase64, V2Journal, V2Link, V2StreamDecoder,
  clockRequest, clockSettled, readClock, V2_CLOCK_SECONDS, type V2ClockReply,
  orderBoardRequest, orderLockFor, orderTokenName, quoteV2Layout, recoverSigner, verifyOrderLockFor, walletReturnDigestFor,
  verifyCommerceApproval, type VerifiedCommercePayment, type V2Request,
} from '@nu54/protocol';
import type {Spec as NativeTLS} from '../specs/NativeOwnerWallet.ts';
import type {Spec as NativeBLE} from '../specs/NativeRenterBle.ts';
import {verifyBip48Partial, type Bip48Policy} from './bip48Wallet.ts';
import {orderClock, type BoardClock, type BoardClockNotice, type ClockAgreement} from './boardClock.ts';
import {boardLinkTurn, nextBoardLinkTurn} from './boardLink.ts';
import {resolveOwnerBle} from './simV2BleAdapter.ts';
import {readDirectTransfer,verifySignedTransfer,verifyTransferAuthority} from './evmTransfer.ts';
import {bip48Participant, bitcoinWatchDescriptors, bitcoinXpubCommand, chainPublicCommand, readChainPublic, type ChainAccount} from './chainAccounts.ts';
import {verifyChainSigned, type ChainTransfer} from './chainTransfer.ts';
import type {PhoneReplacementCheckpoint, SigningReservation} from './profile.ts';
import {validateRecovery, type RecoveryContext, type RecoveryTrust} from './recoveryProof.ts';
import {readOwnerIdleLock, ownerIdleLockOperation, readOwnerLimits, ownerLimitChange, ownerLimitChangeApplied, ownerLimitInitialize, ownerFinalityReconcile, ownerFinalityReplacement, ownerFinalityEnrollment, ownerSetActivate, ownerSetCaps, ownerSetChange, ownerSetOps, readOwnerLimitSet, type OwnerLimits} from './ownerLimitsWire.ts';
import {accountProofOperation, operatorResetOperation, OWNER_GATT, pinChangeOperation, pinIsLocked, resetNonceOperation, resetOperation, returnOperation, sendOperation, setReturnOperation, ownerBegin, ownerProof, readAccountProof, readOwnerAddress, readSpendingStatus, readStatus, spendingStatusOperation, validateChallenge, type Enrollment, type OwnerStatus, type SpendingStatus} from './ownerWire.ts';
import {boardDocumentOperation, enrollmentFromDocument, readBoardDocument, readStatusOf} from './ownerWire.ts';
import {checkOwnerCertificate} from './ownerCertificate.ts';
import {readSeedAccountAdded, readSeedAccountProof, readSeedAccounts, readSeedChains, seedAccountAdd, seedAccountProofRequest, seedAccountsOperation, seedChainsOperation, type SeedChainCode, type SeedEntry} from './ownerWire.ts';
import {checkSeedChains, isSeedChain, verifySeedProof, type SeedChainState, type VerifiedSeedAccount} from './seedAccounts.ts';

import {checkLoginSignature,readIssuedLogin} from './dapp/loginWire.ts';
import type {DappScope} from './dapp/gate.ts';
import {readRunningFirmware,runningFirmwareRequest,type RunningFirmware} from './firmwareStatusWire.ts';
import {firmwarePowerRequest,readFirmwareInputPower,type FirmwareInputPower} from './firmwarePowerWire.ts';
import {
  decodeModeAttestation, decodeReturnBtcReply, decodeReturnEvmReply, decodeReturnV2Reply, decodeSetBtcReturnReply, decodeTelemetryFrame,
  encodeModeLifecycleRequest, encodeReturnBtcRequest, encodeReturnEvmRequest, encodeReturnV2Request, encodeSetBtcReturnRequest, encodeTelemetryRequest,
  MODE_SUBOP, TELEMETRY_SUBOP,
  type HwTelemetrySnapshot, type ModeAttestation, type ModeSubOp, type ReturnEvmRequest, type ReturnV2Request, type TelemetrySubOp,
} from './hwV2Wire.ts';

/** `leaf`: the board's certificate (DER, base64), which the native side reports only in a session it did not pin. */
type TLSNotice = {out: string; clear: string; epoch: string; peer: string; leaf?: string; closed?: boolean};
export type OwnerDisplayBinding = {type:'nu54-owner-display-v1'; operation:number; session:string; request:string; expires:string};
export type OwnerApprovalProgress = {
  device: string; owner: string; generation: bigint; request: string; expires: bigint;
};
type OwnershipProof = {publicKey: Uint8Array; fingerprint: string};
/** Where the owner is in setting the PIN: entry 1 the PIN, 2 the same PIN again; digits kept so far (0..4). */
export type PinProgress = {entry: 1 | 2; kept: number};
export type LostPhoneContext = {challenge:string; device:string; replacement:string; generation:bigint; address:string};
const time = () => BigInt(Math.floor(Date.now() / 1000));

/** One owner session on the native pinned TLS adapter. The BLE link grants no trust. */
// The board's idea of the time can run up to 60 seconds ahead, so a request that moves no money lives well past that;
// the session and the reply timeout still bound it. Money requests end with their quote or transfer deadline.
const ownerTtl = 90, actionTtl = 150, returnTtl = 295;
// Another firmware profile refuses these short requests when they live longer than 10 seconds.
const briefTtl = 8;
// Telling the time (packages/protocol/v2/transport.md, "The `clock` command"). The board answers at once, or never:
// when it ends a session it says nothing and keeps the Bluetooth link (device_pilot.c reset_link), so silence for
// this long is the only sign of a request it did not take. No build takes the time from a session older than 60
// seconds (CONFIG_NU54_CLOCK_SESSION_SECONDS).
const clockReplySeconds = 6, clockSessionLimit = 60_000;
// Before the phone connects to the same board again it gives its own Bluetooth this long to let go of the last link.
// Neither platform tells the app when that is done: on iOS the late notice of the old link's end would close the new
// one (RenterBle.mm didDisconnectPeripheral), on Android the old link may still be up when the next is asked for.
const reconnectPause = 600;

/**
 * Whether a Bluetooth write failed because the board did not take it, which is how a session that the board ended
 * shows: the link is still there and the write is answered with an error. Android reports the board's error number
 * (3, write not permitted: device_pilot.c receive_bytes), iOS one code for every write that did not go through. A
 * link that was lost has other codes, and says nothing about whether the board got the bytes.
 */
function boardRefused(error: unknown): boolean {
  const {code, message} = (error ?? {}) as {code?: unknown; message?: unknown};
  return code === 'GATT_WRITE' || (code === 'WRITE_FAILED' && message === 'status 3');
}

const PIN_CHANGE_ERROR_CODES: Readonly<Record<number, string>> = {
  0x01: 'PIN_WRONG',
  0x02: 'ORDER_PIN_WAIT',
  0x03: 'PIN_LOCKED',
  0x04: 'PIN_WEAK',
  0x05: 'PIN_MISMATCH',
  0x06: 'PIN_TIMEOUT',
};

function pinChangeErrorCode(wireCode: number | undefined): string | undefined {
  if (wireCode === undefined) return undefined;
  return PIN_CHANGE_ERROR_CODES[wireCode];
}

/** What a board counts in (a store's token); its wire and limits are in these units. */
type Counts = Pick<PaymentToken,'decimals'|'boardDecimals'>;

/**
 * The session that holds the one link to a board of a Bluetooth module, and with it the one TLS state. The phone has
 * one such module. Only that session may tell the native side to let go: a session that was closed, or that another
 * took the link from, touches nothing any more.
 */
const holders = new WeakMap<object, OwnerSession>();

/** The signer of a 65-byte signature, or '' when none can be recovered from it (an r that is no curve point). */
function signerOf(digest:Uint8Array,signature:Uint8Array):string {
  try {
    return recoverSigner(digest,signature);
  } catch {
    return '';
  }
}

export class OwnerSession {
  private link?: V2Link;
  private linkBle?: NativeBLE;
  private epoch?: Uint8Array;
  private recovery?: RecoveryContext;
  private backup?: RecoveryContext;
  private replacement?: {challenge:Uint8Array; own:OwnershipProof; expires:bigint; previous:LostPhoneContext};
  private writes = Promise.resolve();
  private listeners: {remove(): void}[] = [];
  private decode = new V2StreamDecoder();
  private ended = false;
  /**
   * How far `connect` got. A board without a live operator permit accepts Bluetooth and ends the TLS handshake. Once a
   * link of this session reached the board it stays at that: a later link that fails says nothing about the permit.
   */
  reached: 'none' | 'bluetooth' | 'board' = 'none';
  /**
   * The board accepted Bluetooth and did not take the session, and nothing in the app ended the session first: the
   * board has no live operator permit. A session that its page, its side or the app closed, or that another request
   * took the board from, got no answer about the permit, however far it had come.
   */
  get permitRefused() {
    return this.reached === 'bluetooth' && !this.closed;
  }
  /** How far the link that is being opened got. */
  private stage: 'none' | 'bluetooth' | 'board' = 'none';
  private opened = 0;
  private mtu = 20;
  // The board reads the route from the first BLE write of a link: C1 management is 1. The
  // payment route (C2) prefixes 2 the same way in the kiosk transport.
  private routed = false;
  private ready?: {resolve: () => void; reject: (e: Error) => void};
  private pending?: {
    resolve: (response: V2Request) => void; reject: (error: Error) => void;
    progress?: (active: boolean, payload?: Uint8Array) => void;
  };
  private approvalProgressGeneration?: bigint;
  private telemetryListeners = new Set<(snapshot: HwTelemetrySnapshot) => void>();
  private telemetryTimer?: ReturnType<typeof setInterval>;
  /** The session was closed, by its caller or by a session that took the board: it does nothing further. */
  private closed = false;
  /** Another session took the link from this one: a newer request has the board now. */
  taken = false;
  /** The number of the turn in which this session took the link (boardLinkTurn), 0 before. */
  turn = 0;
  private leave!: () => void;
  /** Settles when the session is closed, so that nothing it waits for outlasts it. */
  private readonly gone = new Promise<void>(resolve => { this.leave = resolve; });
  /** Counts the links of this session, so that nothing queued for an earlier link runs on a later one. */
  private life = 0;
  /** Requests sent on this link. */
  private asked = 0;
  /** Settles when the native side has let go of the link that ended last. */
  private released: Promise<unknown> = Promise.resolve();
  private onEnd?: () => void;
  /** The board answered that it took this phone's time, or that it is at that time or past it. */
  timeTold = false;
  /** What this session last told the customer about the board's clock. */
  private said?: BoardClockNotice;
  /** The board did not take a write of this link. */
  private refused = false;
  /** The board answered about the time on this link and nothing was asked since: where to reach it again. */
  private answered?: string;
  /** The board this session's links go to. */
  private handle?: string;
  /** The TLS peer of a session that was not pinned (discover): what the board's document must name. */
  private seen?: {leaf: Uint8Array; fingerprint: string};
  /** Told when a link of `discover` reached Bluetooth and its TLS starts. */
  private linked?: () => void;

  /**
   * A session with a board the phone does not know yet (board-held-enrollment.md 3.2 and 6): its TLS is not pinned
   * and checks no CA, and the phone presents the certificate it signed itself (ownerCertificate.ts). Such a session
   * asks the board for its status and its document and nothing else (request), then `discover` says whether the
   * operator vouches for that board; every later session is pinned to it.
   */
  static async discovery(ble: NativeBLE, native: NativeTLS): Promise<OwnerSession> {
    const [certificate, identity] = await Promise.all([native.ownerCertificate(), native.publicIdentity()]);
    checkOwnerCertificate(certificate, fromBase64(identity));
    return new OwnerSession(ble, native, {version: 2, device: '', boardSPKI: '', ca: '', certificateChain: [certificate]});
  }

  /** The session pins no board: it was made by `discovery`. */
  private get discovering() {
    return !this.profile.boardSPKI;
  }

  /**
   * Opens the unpinned session and checks the board on the other end against its own document: the operator's
   * signed grant (readBoardDocument). Gives what the phone keeps of that board and the board's status. A board with
   * another phone as its owner is refused before its document is asked for, unless `replacing` (a lost phone).
   */
  async discover(handle: string, authorities: readonly string[], replacing = false,
    progress?: (step: 'secure' | 'status' | 'document') => void): Promise<{enrollment: Enrollment; status: OwnerStatus}> {
    if (!this.discovering) throw new Error('OWNER_SESSION_STATE');
    this.linked = () => progress?.('secure');
    await this.connect(handle);
    progress?.('status');
    const seen = this.seen;
    if (!seen) throw new Error('OWNER_TLS_PIN');
    const status = readStatusOf((await this.invoke(Uint8Array.of(3), ownerTtl, 10)).reply.payload);
    if (!replacing && status.state === 'active' && status.owner !== (await this.identity()).fingerprint) throw new Error('OWNER_ALREADY_BOUND');
    progress?.('document');
    const {reply} = await this.invoke(Uint8Array.of(boardDocumentOperation), briefTtl, 10);
    const document = readBoardDocument(reply.payload, {authorities, peer: seen, status, now: time()});
    return {enrollment: enrollmentFromDocument(document, status, this.profile.certificateChain[0]), status};
  }

  constructor(private readonly ble: NativeBLE, private readonly native: NativeTLS, private readonly profile: Enrollment,
    /**
     * The phone knows this board as a spending wallet, which it does once it is the registered owner; a status reply
     * of one settles it too. Only a session that starts with this knowledge tells the board the time.
     */
    private spending = false,
    /** Where the customer reads what to do about the board's clock. A session that names none is of the order screens. */
    private readonly clock: BoardClock = orderClock) {}

  async connect(handle: string): Promise<void> {
    if (!this.spending) return this.open(handle);
    // The comparison with network time runs beside the handshake and is over before the phone reads its clock.
    const agreed = this.clock.agrees().catch((): ClockAgreement => 'unknown');
    this.clock.begin(this);
    // Telling the time can take a minute and a half. Whoever asked for the session can end it meanwhile: the screen
    // whose call this is, when it is one that closes its own (boardClock.ts), and the side it belongs to.
    const release = this.clock.keep(() => this.close());
    try {
      await this.open(handle);
      this.clock.reach(this);
      await this.tellTime(handle, await Promise.race([agreed, this.gone.then((): ClockAgreement => 'unknown')]), true);
    } catch (error) {
      this.fail();
      this.unsay();
      throw error;
    } finally {
      release();
    }
  }

  /** A closed session says nothing more; it may still take back what it said. */
  private say(notice?: BoardClockNotice) {
    if (this.closed && notice) return;
    this.said = notice;
    this.clock.say(notice, this);
  }

  /** The session is over, or its clock handling failed: a request to press the button is no longer true. */
  private unsay() {
    if (this.said === 'button') this.say(undefined);
  }

  /**
   * Tells the board the time, first in its session, and does what its answer asks for (transport.md, "The `clock`
   * command"). Nothing here ends the session for the clock's sake: where the time cannot be told, the session goes
   * on as it did before this command existed. It throws only when no link to the board is left. `first`: this is
   * the session's own telling, not the one after a request the board refused (invoke).
   */
  private async tellTime(handle: string, agreed: ClockAgreement, first: boolean) {
    if (this.closed) throw this.over();
    if (agreed === 'differs') this.say('phone-clock');
    if (agreed !== 'agrees') return;
    let late = false, pressed = false;
    for (;;) {
      const told = await this.sendTime();
      if (told === 'old') return;
      if (!told) {
        // No answer: the board does not take the command, or not now. On as before, in a link without it.
        await this.reopen(handle);
        return;
      }
      const result = told.answer?.result;
      if (result === 'button') {
        if (pressed) {
          // SW1 did not come in time. The board waits again, and any message would end this link.
          this.say('button-missed');
          await this.reopen(handle);
          return;
        }
        pressed = true;
        this.say('button');
        // Nothing is sent while the board waits. It says nothing when SW1 or SW2 comes or when its wait ends, so the
        // phone learns the outcome only by asking again, once the request ran out by its own word.
        await this.ends(Math.max(0, (Number(told.sent + V2_CLOCK_SECONDS) + 2) * 1000 - Date.now()));
        await this.reopen(handle);
        continue;
      }
      if (result === 'late' && !late) {
        late = true;
        await this.reopen(handle);
        continue;
      }
      // A second `late` is a matter of the board's build. The board's times are read for one thing, whether it is
      // at the time sent, and nothing is decided by them: the session goes on whatever they are.
      this.timeTold = !!told.answer && clockSettled(told.sent, told.answer);
      this.say(result === 'past-end' ? 'permit-ended' : undefined);
      // After its answer the board ends a session whose certificate is not valid at the time it has then. Nothing
      // shows that until the next write is refused, so the first request of this link looks for it (invoke).
      if (first) this.answered = handle;
      return;
    }
  }

  /**
   * Sends the time once. Undefined when no answer came, 'old' when this link may not tell the time any more: after
   * another request, or older than any build accepts.
   */
  private async sendTime(): Promise<{sent: bigint; answer?: V2ClockReply} | 'old' | undefined> {
    if (this.asked || Date.now() - this.opened > clockSessionLimit) return 'old';
    try {
      const id = fromBase64(await this.native.randomBytes(16));
      const sent = time(); // read after the handshake, and after everything else this request waited for
      const request = clockRequest(sent, id);
      const {reply} = await this.invoke(request.payload, 0, clockReplySeconds, 'clock', request);
      try {
        return {sent, answer: readClock(reply.payload)};
      } catch {
        return {sent}; // an answer that is not the protocol says nothing
      }
    } catch {
      return undefined;
    }
  }

  /** Whether the link ends within `ms` milliseconds. */
  private ends(ms: number): Promise<boolean> {
    if (this.ended) return Promise.resolve(true);
    return new Promise(resolve => {
      const timer = setTimeout(() => { this.onEnd = undefined; resolve(false); }, ms);
      this.onEnd = () => { clearTimeout(timer); resolve(true); };
    });
  }

  /**
   * Ends this link and opens the next one to the same board. The phone's Bluetooth is given time to let go first, and
   * a link that Bluetooth itself does not open is asked for once more: the first try may have met the end of the old.
   */
  private async reopen(handle: string) {
    this.fail();
    for (let again = false; ; again = true) {
      if (this.closed) throw this.over();
      await this.released;
      await this.rest(reconnectPause);
      if (this.closed) throw this.over();
      this.ended = false;
      this.link = undefined;
      this.decode = new V2StreamDecoder();
      this.routed = false;
      this.asked = 0;
      this.writes = Promise.resolve();
      try {
        await this.open(handle);
        return;
      } catch (error) {
        if (again || this.closed || this.stage !== 'none') throw error;
      }
    }
  }

  /** Waits `ms` milliseconds, or until the session is closed. */
  private rest(ms: number): Promise<void> {
    return new Promise(resolve => {
      const timer = setTimeout(resolve, ms);
      this.gone.then(() => { clearTimeout(timer); resolve(); }).catch(() => {});
    });
  }

  /**
   * Takes the phone's one link to a board. A session that still held it is closed first: it lets go of its own link,
   * and whatever it was waiting for ends. After that it can no longer end the link of this session.
   */
  private async take() {
    // A session that was closed before it began takes the board from nobody.
    if (this.closed) throw this.over();
    // The turn is counted before the holder is closed and before the pause that follows: whatever stood above the
    // holder learns in the same moment that the board went to another request.
    if (holders.get(this.ble) !== this) this.turn = nextBoardLinkTurn(this.ble);
    for (let before = holders.get(this.ble); before && before !== this; before = holders.get(this.ble)) {
      const live = !before.ended;
      before.taken = true;
      before.close();
      await before.released;
      if (live) await this.rest(reconnectPause);
      // A request that came while this one waited for the link to be let go has the board: the later one keeps it.
      if (!this.closed && boardLinkTurn(this.ble) !== this.turn) {
        this.taken = true;
        this.close();
      }
      if (this.closed) throw this.over();
    }
    if (this.closed) throw this.over();
    holders.set(this.ble, this);
  }

  /**
   * Why a session that is over does nothing: its link is gone, or, said apart, another session took the board. Code
   * that tries again after a lost link must not try again after that.
   */
  private over() {
    return new Error(this.taken ? 'BOARD_TAKEN' : 'OWNER_DISCONNECTED');
  }

  private async open(handle: string): Promise<void> {
    this.handle = handle;
    this.life++;
    this.stage = 'none';
    this.refused = false;
    this.answered = undefined;
    try {
      await this.take();
      const transport = resolveOwnerBle(this.ble, handle);
      this.linkBle = transport;
      const mtu = await transport.connectOwner(handle, OWNER_GATT.service, OWNER_GATT.input, OWNER_GATT.output);
      if (this.closed) {
        // Closed while Bluetooth was connecting. The link that just opened is given back, unless another session has
        // taken the board since: then the link is that session's.
        if (!holders.has(this.ble)) transport.disconnect().catch(() => {});
        throw this.over();
      }
      if (!Number.isInteger(mtu) || mtu < 23 || mtu > 517) throw new Error('INVALID_MTU');
      this.mtu = Math.min(mtu - 3, 244);
      this.stage = 'bluetooth';
      if (this.reached === 'none') this.reached = 'bluetooth';
      this.linked?.();
      this.opened = Date.now();
      this.listeners = [
        transport.onFragment(chunk => this.schedule(async () => this.accept(await this.native.feedTls(chunk)))),
        this.native.onTls(notice => this.schedule(() => this.accept(notice))),
        transport.onDisconnect(() => this.schedule(() => this.fail())),
      ];
      const ready = new Promise<void>((resolve,reject) => {this.ready={resolve,reject};});
      const timer = setTimeout(() => this.fail(), 10000);
      this.schedule(async () => this.accept(await this.native.startTls(this.profile.ca, this.profile.certificateChain, this.profile.boardSPKI)));
      try {
        await ready;
        this.stage = this.reached = 'board';
      } finally {
        clearTimeout(timer);
      }
    } catch (error) {
      this.fail();
      throw error;
    }
  }

  private schedule(step: () => Promise<void> | void) {
    const life = this.life;
    this.writes = this.writes.then(async () => { if (!this.ended && life === this.life) await step(); })
      .catch(() => { if (life === this.life) this.fail(); });
  }

  private async accept(serialized: string) {
    const data = JSON.parse(serialized) as TLSNotice;
    if (data.out) {
      let encrypted = fromBase64(data.out);
      if (!this.routed && encrypted.length) {
        encrypted = concat(Uint8Array.of(1), encrypted);
        this.routed = true;
      }
      for (let index=0; index<encrypted.length; index+=this.mtu) {
        try {
          await (this.linkBle ?? this.ble).writeFragment(toBase64(encrypted.subarray(index,index+this.mtu)));
        } catch (error) {
          if (boardRefused(error)) this.refused = true;
          throw error;
        }
      }
    }
    if (data.epoch && !this.link) {
      const epoch = fromBase64(data.epoch);
      const discovering = this.discovering;
      if ((discovering ? !/^[0-9a-f]{64}$/.test(data.peer) || !data.leaf : data.peer !== this.profile.boardSPKI) ||
          epoch.length !== 16 || !epoch.some(Boolean)) throw new Error('OWNER_TLS_PIN');
      if (discovering) this.seen = {leaf: fromBase64(data.leaf!), fingerprint: data.peer};
      this.epoch = epoch.slice();
      this.link = new V2Link('management','owner',epoch,hexToBytes(data.peer),new V2Journal(16));
      const notify = this.ready;
      this.ready = undefined;
      notify?.resolve();
    }
    if (data.clear) {
      const link = this.link;
      if (!link) throw new Error('OWNER_TLS_ORDER');
      this.decode.feed(fromBase64(data.clear), frame => {
        const reply = link.receive(frame,time());
        if (reply && reply.request.command === 'approval.progress' && this.pending?.progress) {
          this.pending.progress(true, reply.request.payload);
        } else if (
          reply &&
          reply.request.command === 'reply' &&
          !this.pending &&
          this.telemetryListeners.size > 0 &&
          reply.request.payload.length === 24 &&
          reply.request.payload[0] === 0x8c
        ) {
          try {
            const snap = decodeTelemetryFrame(reply.request.payload);
            for (const listener of [...this.telemetryListeners]) {
              try {
                listener(snap);
              } catch {
                // Keep telemetry stream resilient to subscriber errors.
              }
            }
          } catch {
            // Ignore malformed telemetry frame.
          }
        } else if (reply && reply.request.command === 'reply' && this.pending) {
          const pending = this.pending;
          this.pending = undefined;
          pending.progress?.(false);
          pending.resolve(reply.request);
        } else if (reply) {
          throw new Error('OWNER_REPLY');
        }
      });
    }
    if (data.closed) this.fail();
  }

  private fail() {
    if (this.ended) return;
    this.ended = true;
    this.link?.close();
    this.decode.close();
    this.epoch?.fill(0);
    this.epoch = undefined;
    this.recovery = undefined;
    this.backup = undefined;
    this.replacement = undefined;
    this.approvalProgressGeneration = undefined;
    if (this.telemetryTimer !== undefined) {
      clearInterval(this.telemetryTimer);
      this.telemetryTimer = undefined;
    }
    this.telemetryListeners.clear();
    const error = this.over();
    this.ready?.reject(error);
    this.pending?.progress?.(false);
    this.pending?.reject(error);
    this.ready = undefined;
    this.pending = undefined;
    for (const listener of this.listeners) listener.remove();
    this.listeners = [];
    const linkBle = this.linkBle ?? this.ble;
    this.linkBle = undefined;
    // The native side has one link and one TLS state. Only the session they belong to ends them.
    this.released = holders.get(this.ble) === this ? Promise.all([this.native.stopTls().catch(() => {}), linkBle.disconnect().catch(() => {})]) : Promise.resolve();
    const onEnd = this.onEnd;
    this.onEnd = undefined;
    onEnd?.();
  }

  close() {
    this.closed = true;
    this.leave();
    this.fail();
    if (holders.get(this.ble) === this) holders.delete(this.ble);
    this.unsay();
  }

  private async invoke(payload: Uint8Array, ttl = 10, replyTimeout = ttl,
    command:V2Request['command']='manage', fixed?:{id:Uint8Array;expires:bigint},
    display?:(binding:OwnerDisplayBinding)=>void, progress?:(active:boolean,payload?:Uint8Array)=>void) {
    const handle = this.answered;
    this.answered = undefined;
    try {
      return await this.request(payload, ttl, replyTimeout, command, fixed, display, progress);
    } catch (error) {
      // The first request after the board's answer about the time, and the board did not take its bytes: it had ended
      // the session after that answer, because the certificate was not valid at the time it had then. It may be now.
      // The request reached no session, so one new session is opened, told the time first, and asked the same.
      if (!handle || !this.refused) throw error;
      const release = this.clock.keep(() => this.close());
      try {
        await this.reopen(handle);
        await this.tellTime(handle, 'agrees', false);
      } catch (failure) {
        this.fail();
        this.unsay();
        throw failure;
      } finally {
        release();
      }
      return this.request(payload, ttl, replyTimeout, command, fixed, display, progress);
    }
  }

  private async request(payload: Uint8Array, ttl: number, replyTimeout: number,
    command:V2Request['command'], fixed?:{id:Uint8Array;expires:bigint},
    display?:(binding:OwnerDisplayBinding)=>void, progress?:(active:boolean,payload?:Uint8Array)=>void) {
    if (!this.link || this.ended || this.pending) throw new Error('OWNER_SESSION_STATE');
    // A board nobody vouched for yet is asked for its status and its document alone.
    if (this.discovering && (command !== 'manage' || (payload[0] !== 3 && payload[0] !== boardDocumentOperation) || payload.length !== 1))
      throw new Error('BOARD_NOT_CHECKED');
    const id = fixed?.id ?? fromBase64(await this.native.randomBytes(16));
    const expires = fixed?.expires ?? time()+BigInt(ttl);
    if (this.ended || this.pending) throw new Error('OWNER_SESSION_STATE');
    const frames = this.link.send({command, id, expires, payload});
    this.asked++;
    const result = new Promise<V2Request>((resolve,reject)=>{this.pending={resolve,reject,progress};});
    this.schedule(async () => {
      if (display && this.pending && this.epoch && !this.ended) {
        display({type:'nu54-owner-display-v1',operation:payload[0],session:bytesToHex(this.epoch,false),
          request:bytesToHex(id,false),expires:expires.toString()});
      }
      for (const frame of frames) await this.accept(await this.native.sendTls(toBase64(encodeV2StreamFrame(frame))));
    });
    const timer = setTimeout(() => this.fail(),replyTimeout*1000);
    try {
      return {reply:await result, id, expires};
    } finally {
      clearTimeout(timer);
    }
  }

  /** Opt in before any original approval has been sent. Legacy peers may close this idle session. */
  async negotiateApprovalProgress(): Promise<void> {
    const status = await this.maintenanceStatus();
    const link = this.link;
    if (!link || this.ended || status.state !== 'active') throw new Error('OWNER_MISMATCH');
    const {reply} = await this.invoke(encodeApprovalProgressOffer(status.generation), this.brief(), 6);
    if (this.ended || this.link !== link) throw this.over();
    link.acceptApprovalProgressOffer(reply.payload, status.generation);
    this.approvalProgressGeneration = status.generation;
  }

  async approvePayment(payment:VerifiedCommercePayment,request:Uint8Array,onBoard:()=>void,
    observeProgress?:(progress:OwnerApprovalProgress|undefined)=>void) {
    const current=await this.status();
    const own=await this.identity();
    const remaining=payment.deadline-Number(time());
    if(current.state!=='active'||current.owner!==own.fingerprint||current.generation!==payment.generation||
        remaining<=0||remaining>120) throw new Error('PAYMENT_BOARD_BINDING');
    const original=request.slice();
    const quote=payment.bytes.slice();
    const review=encodePaymentReview(original,quote);
    const evidence=await this.invoke(review,Math.min(remaining,10));
    if(readPaymentReview(review,evidence.reply.payload)==='refused') throw new Error('PAYMENT_REFUSED');
    const live=payment.deadline-Number(time());
    if(live<=0) throw new Error('PAYMENT_BOARD_BINDING');
    onBoard();
    const expires = BigInt(payment.deadline);
    let observed = false;
    const progress = this.approvalProgressGeneration === current.generation ? (active: boolean) => {
      if (active === observed) return;
      observed = active;
      // A view callback cannot interrupt or resolve the board's original approval.
      try {
        observeProgress?.(active ? {device:current.device,owner:current.owner,generation:current.generation,
          request:bytesToHex(original,false),expires} : undefined);
      } catch { /* Ignore a view failure and keep the approval transport intact. */ }
    } : undefined;
    const {reply}=await this.invoke(quote,live,live,'pay.prepare',{id:original,expires},undefined,progress);
    if(reply.payload.length===1&&reply.payload[0]===0) throw new Error('PAYMENT_REFUSED');
    return verifyCommerceApproval(payment,reply.payload,Number(time()));
  }

  /** Limits and state of a spending wallet. A board without that profile ends the session. */
  async spendingStatus(generation: bigint): Promise<SpendingStatus> {
    const current=await this.status();
    const own=await this.identity();
    if(current.state!=='active'||current.owner!==own.fingerprint||current.generation!==generation)
      throw new Error('PAYMENT_BOARD_BINDING');
    const {reply}=await this.invoke(Uint8Array.of(spendingStatusOperation),ownerTtl,8);
    const board=readSpendingStatus(reply.payload);
    this.spending=true;
    return board;
  }

  /** The account key signs a one-time value, so the app never shows an address the board cannot use. */
  async spendingAccount(expected: OwnerStatus): Promise<string> {
    const {account}=await this.spendingStatus(expected.generation);
    const challenge=concat(fromBase64(await this.native.randomBytes(16)),fromBase64(await this.native.randomBytes(16)));
    return (await this.proveAccount(account,challenge)).account;
  }

  /** The account key's signature over a challenge. Needs no button and signs nothing a token or escrow accepts. */
  async proveAccount(account:string,challenge:Uint8Array) {
    const {reply}=await this.invoke(concat(Uint8Array.of(accountProofOperation),challenge),ownerTtl,8);
    const proof=readAccountProof(reply.payload,challenge);
    if(proof.account!==account) throw new Error('ACCOUNT_PROOF');
    return proof;
  }

  /** Every seed request is this phone's, as the registered owner, at the generation the phone knows. */
  private async seedOwner(generation:bigint) {
    const current=await this.status();
    const own=await this.identity();
    if(current.state!=='active'||current.owner!==own.fingerprint||current.generation!==generation) throw new Error('PAYMENT_BOARD_BINDING');
  }

  /**
   * The chains of the board's seed (0x82) and its accounts (0x84). A board that ends the session at once on 0x82 has no
   * seed: its firmware is earlier, or it was registered before that firmware. BOARD_NO_SEED says so; the other board
   * pages work as before.
   */
  async seedWallet(generation:bigint):Promise<{chains:SeedChainState[]; entries:SeedEntry[]}> {
    await this.seedOwner(generation);
    const asked=Date.now();
    const {reply}=await this.invoke(Uint8Array.of(seedChainsOperation),ownerTtl,8).catch(error=>this.withoutSeed(error,asked));
    const chains=checkSeedChains(readSeedChains(reply.payload));
    const entries=readSeedAccounts((await this.invoke(Uint8Array.of(seedAccountsOperation),ownerTtl,8)).reply.payload);
    // The list and the counts are two answers of one board; they must tell the same.
    for(const entry of entries) if(!isSeedChain(entry.code)) throw new Error('SEED_ACCOUNTS');
    for(const chain of chains) if(entries.filter(entry=>entry.code===chain.code).length!==chain.active) throw new Error('SEED_ACCOUNTS');
    return {chains,entries};
  }

  /**
   * Why 0x82 got no answer. The firmware ends the session on a request it does not know and says nothing: it keeps the
   * Bluetooth link and sends no TLS close (device_pilot.c reset_link), so the phone sees only its reply timeout. A new
   * session is opened and asked the owner status (op 3), which every firmware answers, and then 0x82 once more. A board
   * that answers the status and again not 0x82 has no seed: BOARD_NO_SEED. A board that answers 0x82 now was a lost
   * link, and its answer is used. When no new session opens or the status gets no answer, the first error stands: a
   * connection failure, not a board without the seed.
   */
  private async withoutSeed(error:unknown,asked:number):Promise<{reply:V2Request}> {
    const handle=this.handle;
    if(!(error instanceof Error)||error.message!=='OWNER_DISCONNECTED'||this.closed||this.taken) throw error;
    // Without a board to ask again, a link that ended at once is read as before: no seed.
    if(!handle) throw Date.now()-asked<3000?new Error('BOARD_NO_SEED'):error;
    try {
      await this.reopen(handle);
      await this.status();
    } catch {
      throw error;
    }
    try {
      return await this.invoke(Uint8Array.of(seedChainsOperation),ownerTtl,8);
    } catch (again) {
      if(again instanceof Error&&again.message==='OWNER_DISCONNECTED'&&!this.closed&&!this.taken) throw new Error('BOARD_NO_SEED');
      throw again;
    }
  }

  /**
   * Opens the next account of a chain (0x83). SW1 alone approves it; the board asks for no PIN. An account that is
   * active already comes back without a button. The address is proven before it is returned (proveSeedAccount).
   */
  async addSeedAccount(generation:bigint,code:SeedChainCode,index:number,onBoard:()=>void):Promise<VerifiedSeedAccount> {
    await this.seedOwner(generation);
    const added=readSeedAccountAdded(await this.spendingAction(seedAccountAdd(code,index),onBoard),code,index);
    if(added==='refused') throw new Error('BOARD_REFUSED');
    const proven=await this.proveSeedAccount(code,index);
    if(proven.publicKey!==bytesToHex(added.publicKey,false)) throw new Error('SEED_ADDRESS');
    return proven;
  }

  /**
   * The account key and the board identity key both sign a fresh challenge (0x85). Nothing is returned that the app did
   * not check on its own: the address from the key, both signatures, and the board key's pin from registration.
   */
  async proveSeedAccount(code:SeedChainCode,index:number):Promise<VerifiedSeedAccount> {
    const challenge=concat(fromBase64(await this.native.randomBytes(16)),fromBase64(await this.native.randomBytes(16)));
    const {reply}=await this.invoke(seedAccountProofRequest(code,index,challenge),ownerTtl,8);
    return verifySeedProof(readSeedAccountProof(reply.payload,code,index),challenge,this.profile.boardSPKI);
  }

  /** Seconds the board keeps this session: device_pilot.c ends it 120 seconds after the first byte. */
  secondsLeft() {return Math.max(0,118-Math.ceil((Date.now()-this.opened)/1000));}

  private brief() {return this.spending?ownerTtl:briefTtl;}

  /** One action that needs SW1 and usually the PIN. */
  private async spendingAction(payload:Uint8Array,onBoard:()=>void,ttl=actionTtl) {
    const wait=Math.min(110,this.secondsLeft());
    if(wait<20) throw new Error('BOARD_SESSION_SHORT');
    onBoard();
    const {reply}=await this.invoke(payload,ttl,wait);
    if(reply.payload.length===1&&reply.payload[0]===0) throw new Error('BOARD_REFUSED');
    if(reply.payload[0]!==payload[0]) throw new Error('BOARD_REPLY');
    return reply.payload;
  }

  /** `returnOnly`: the return, the one action a board with a locked PIN still takes (SW1, no PIN). */
  private async readyForAction(generation:bigint,account:string,returnOnly=false) {
    const board=await this.spendingStatus(generation);
    if(board.account!==account) throw new Error('ACCOUNT_CHANGED');
    if(pinIsLocked(board.pinWait)) { if(!returnOnly) throw new Error('PIN_LOCKED'); }
    else if(board.pinWait>0) throw new Error('ORDER_PIN_WAIT');
    return board;
  }

  /** The board takes the old PIN and a new one twice, all on its buttons; nothing of the PIN travels. */
  async changePin(generation:bigint,account:string,onBoard:()=>void):Promise<void> {
    await this.readyForAction(generation,account);
    const reply=await this.spendingAction(Uint8Array.of(pinChangeOperation),onBoard).catch(error=>this.pinNotChanged(error,generation));
    if(reply.length===1) return;
    if(reply.length===3&&reply[0]===pinChangeOperation&&reply[1]===0x01) {
      const mapped=pinChangeErrorCode(reply[2]);
      if(mapped) throw new Error(mapped);
    }
    throw new Error('BOARD_REPLY');
  }

  /**
   * A PIN change the board ended without an answer. The firmware ends the session silently on a wrong current PIN, on
   * a new PIN it refuses (0000, 1234, 9876) and on two new PINs that differ (device_pilot.c spending_button), and the
   * phone cannot see that before its reply timeout: any write to a session that is still in the PIN entry would end it.
   * A new session reads the status: a PIN wait or a lock says it was the wrong PIN; otherwise PIN_NOT_CHANGED names the
   * likely causes. When the board cannot be reached again, the first error stands.
   */
  private async pinNotChanged(error:unknown,generation:bigint):Promise<Uint8Array> {
    const handle=this.handle;
    if(!(error instanceof Error)||error.message!=='OWNER_DISCONNECTED'||!handle||this.closed||this.taken) throw error;
    let board:SpendingStatus;
    try {
      await this.reopen(handle);
      board=await this.spendingStatus(generation);
    } catch {
      throw error;
    }
    if(pinIsLocked(board.pinWait)) throw new Error('PIN_LOCKED');
    throw new Error(board.pinWait>0?'ORDER_PIN_WAIT':'PIN_NOT_CHANGED');
  }

  /** Stores where returned money goes. The board takes it once per wallet. */
  async setReturnAddress(generation:bigint,account:string,address:string,onBoard:()=>void) {
    const board=await this.readyForAction(generation,account);
    if(board.returnAddress===address) return address;
    if(board.returnAddress) throw new Error('RETURN_ADDRESS_SET');
    if(address===account||!/^0x[0-9a-f]{40}$/.test(address)||/^0x0+$/.test(address)) throw new Error('RETURN_ADDRESS');
    const reply=await this.spendingAction(concat(Uint8Array.of(setReturnOperation),hexToBytes(address)),onBoard);
    if(reply.length!==21||bytesToHex(reply.subarray(1),true)!==address) throw new Error('BOARD_REPLY');
    return address;
  }

  /** The board signs a transfer to an address the owner chose, within the limits it also keeps for payments. */
  async signSend(generation:bigint,transfer:{token:string;payer:string;to:string;amount:bigint;validBefore:number;nonce:string},onBoard:()=>void,tokenName=orderTokenName,counts:Counts=dollarToken) {
    const board=await this.readyForAction(generation,transfer.payer);
    if(!board.sends) throw new Error('BOARD_NO_SEND');
    const units=toBoard(transfer.amount,counts);
    if(units>board.perPayment||units>board.leftToday) throw new Error('SEND_LIMIT');
    const asked=Date.now();
    const reply=await this.spendingAction(concat(Uint8Array.of(sendOperation),hexToBytes(transfer.token),hexToBytes(transfer.to),bigToBytes(units,8),
      bigToBytes(BigInt(transfer.validBefore),8),hexToBytes(transfer.nonce)),onBoard,Math.min(returnTtl,Math.max(1,transfer.validBefore-Number(time())))).catch(error=>{
      if(error instanceof Error&&error.message==='OWNER_DISCONNECTED'&&Date.now()-asked<3000) throw new Error('RETURN_NOT_TAKEN');
      throw error;
    });
    const digest=walletReturnDigestFor(tokenName,{token:transfer.token,from:transfer.payer,to:transfer.to,amount:transfer.amount,
      validBefore:BigInt(transfer.validBefore),nonce:transfer.nonce});
    if(reply.length!==86||bytesToHex(reply.subarray(1,21),true)!==transfer.to||
        signerOf(digest,reply.subarray(21))!==transfer.payer) throw new Error('SEND_SIGNATURE');
    return bytesToHex(reply.subarray(21),false);
  }

  /** The board signs the transfer of `amount` to its stored return address, and to nothing else. */
  async signReturn(generation:bigint,transfer:{token:string;payer:string;to:string;amount:bigint;validBefore:number;nonce:string},onBoard:()=>void,tokenName=orderTokenName,counts:Counts=dollarToken) {
    const board=await this.readyForAction(generation,transfer.payer,true);
    if(board.returnAddress!==transfer.to) throw new Error('RETURN_ADDRESS');
    if(board.orderOpen) throw new Error('BOARD_ORDER_OPEN');
    const asked=Date.now();
    const reply=await this.spendingAction(concat(Uint8Array.of(returnOperation),bigToBytes(toBoard(transfer.amount,counts),8),
      bigToBytes(BigInt(transfer.validBefore),8),hexToBytes(transfer.nonce)),onBoard,Math.min(returnTtl,Math.max(1,transfer.validBefore-Number(time())))).catch(error=>{
      // Ended at once: the board did not stage it, most likely because its clock does not fit the deadline.
      if(error instanceof Error&&error.message==='OWNER_DISCONNECTED'&&Date.now()-asked<3000) throw new Error('RETURN_NOT_TAKEN');
      throw error;
    });
    const digest=walletReturnDigestFor(tokenName,{token:transfer.token,from:transfer.payer,to:transfer.to,amount:transfer.amount,
      validBefore:BigInt(transfer.validBefore),nonce:transfer.nonce});
    if(reply.length!==86||bytesToHex(reply.subarray(1,21),true)!==transfer.to||
        signerOf(digest,reply.subarray(21))!==transfer.payer) throw new Error('RETURN_SIGNATURE');
    return bytesToHex(reply.subarray(21),false);
  }

  /** V2 multi-account uint256 EIP-3009 return (0x87) to registered return address or authorized WonReturnVault. */
  async signReturnV2(generation: bigint, account: string, req: ReturnV2Request, onBoard: () => void): Promise<Uint8Array> {
    const board = await this.readyForAction(generation, account, true);
    if (board.orderOpen) throw new Error('BOARD_ORDER_OPEN');
    const ttl = Math.min(returnTtl, Math.max(1, Number(req.validBefore - time())));
    const reply = await this.spendingAction(encodeReturnV2Request(req), onBoard, ttl);
    const decoded = decodeReturnV2Reply(reply);
    if (decoded.status !== 0) throw new Error('RETURN_V2_REJECTED');
    return decoded.signature;
  }

  /** V2 Sepolia / EVM EIP-1559 return transaction signing (0x88). */
  async signReturnEvm(generation: bigint, account: string, req: ReturnEvmRequest, onBoard: () => void): Promise<Uint8Array> {
    const board = await this.readyForAction(generation, account, true);
    if (board.orderOpen) throw new Error('BOARD_ORDER_OPEN');
    const reply = await this.spendingAction(encodeReturnEvmRequest(req), onBoard);
    return decodeReturnEvmReply(reply);
  }

  /** Queries the registered Bitcoin P2WPKH/P2TR return script (0x8b action=0). */
  async queryBtcReturnScript(generation: bigint): Promise<{isSet: boolean; script: Uint8Array}> {
    await this.seedOwner(generation);
    const {reply} = await this.invoke(encodeSetBtcReturnRequest(0), ownerTtl, 8);
    return decodeSetBtcReturnReply(reply.payload);
  }

  /** Registers the Bitcoin P2WPKH/P2TR return script on SW1 + PIN (0x8b action=1). */
  async setBtcReturnScript(generation: bigint, account: string, script: Uint8Array, onBoard: () => void): Promise<{isSet: boolean; script: Uint8Array}> {
    await this.readyForAction(generation, account);
    const reply = await this.spendingAction(encodeSetBtcReturnRequest(1, script), onBoard);
    return decodeSetBtcReturnReply(reply);
  }

  /** Signs a Bitcoin Testnet/Signet PSBT return sweep to the registered 0x8b return script (0x89). */
  async signReturnBtc(generation: bigint, account: string, accountIndex: number, psbt: Uint8Array, onBoard: () => void): Promise<Uint8Array> {
    const board = await this.readyForAction(generation, account, true);
    if (board.orderOpen) throw new Error('BOARD_ORDER_OPEN');
    const reply = await this.spendingAction(encodeReturnBtcRequest(accountIndex, psbt), onBoard);
    return decodeReturnBtcReply(reply);
  }

  /** Reads or subscribes to live 24-byte 4-SW/4-LED hardware telemetry frames (0x8c). */
  async hardwareTelemetry(subOp: TelemetrySubOp = TELEMETRY_SUBOP.SNAPSHOT): Promise<HwTelemetrySnapshot> {
    const {reply} = await this.invoke(encodeTelemetryRequest(subOp), ownerTtl, 8);
    return decodeTelemetryFrame(reply.payload);
  }

  /**
   * Subscribes to live 24-byte 4-SW/4-LED hardware telemetry updates (`0x8c subOp=1`).
   * Emits the initial snapshot immediately, listens for pushed frames, and runs a guarded refresh
   * interval while idle. Returns an unsubscribe function that cleans up timers and sends `UNSUBSCRIBE`.
   */
  async subscribeTelemetry(
    cb: (snapshot: HwTelemetrySnapshot) => void,
    pollIntervalMs = 1500,
  ): Promise<() => void> {
    const initial = await this.hardwareTelemetry(TELEMETRY_SUBOP.SUBSCRIBE);
    try {
      cb(initial);
    } catch {
      // Isolate subscriber errors.
    }
    this.telemetryListeners.add(cb);
    if (this.telemetryTimer === undefined && pollIntervalMs > 0) {
      this.telemetryTimer = setInterval(() => {
        if (this.ended || this.closed || this.pending || this.telemetryListeners.size === 0) return;
        this.hardwareTelemetry(TELEMETRY_SUBOP.SNAPSHOT)
          .then(snap => {
            for (const listener of [...this.telemetryListeners]) {
              try {
                listener(snap);
              } catch {
                // Isolate subscriber errors.
              }
            }
          })
          .catch(() => {
            // Session may have ended; fail() clears the timer.
          });
      }, pollIntervalMs);
    }
    let active = true;
    return () => {
      if (!active) return;
      active = false;
      this.telemetryListeners.delete(cb);
      if (this.telemetryListeners.size === 0) {
        if (this.telemetryTimer !== undefined) {
          clearInterval(this.telemetryTimer);
          this.telemetryTimer = undefined;
        }
        if (!this.ended && !this.closed && !this.pending) {
          this.hardwareTelemetry(TELEMETRY_SUBOP.UNSUBSCRIBE).catch(() => {});
        }
      }
    };
  }

  /** Requests a signed 128-byte mode attestation or executes mode lifecycle transition (0x8d). */
  async modeLifecycle(subOp: ModeSubOp, payload?: Uint8Array, onBoard?: () => void): Promise<ModeAttestation> {
    const wire = encodeModeLifecycleRequest(subOp, payload);
    if (subOp === MODE_SUBOP.GET_MODE_ATTESTATION) {
      const {reply} = await this.invoke(wire, ownerTtl, 8);
      return decodeModeAttestation(reply.payload);
    }
    const reply = await this.spendingAction(wire, onBoard ?? (() => {}));
    return decodeModeAttestation(reply);
  }

  /** Erases the wallet key, the PIN, the owner and every record on the board. */
  async resetBoard(generation:bigint,account:string,onBoard:()=>void) {
    const board=await this.readyForAction(generation,account);
    if(board.orderOpen) throw new Error('BOARD_ORDER_OPEN');
    const reply=await this.spendingAction(Uint8Array.of(resetOperation),onBoard);
    if(reply.length!==1) throw new Error('BOARD_REPLY');
  }

  /** A one-time value for the operator's reset. It outlives this session, but not a restart of the board. */
  async operatorResetRequest() {
    const {generation}=await this.status();
    const {reply}=await this.invoke(Uint8Array.of(resetNonceOperation),ownerTtl,8);
    if(reply.payload.length!==33||reply.payload[0]!==resetNonceOperation||!reply.payload.subarray(1).some(Boolean)) throw new Error('BOARD_REPLY');
    return {device:this.profile.device,generation,nonce:bytesToHex(reply.payload.subarray(1),false)};
  }

  /** SW1 confirms; the PIN is not asked, because this is for a forgotten one. */
  async operatorReset(nonce:string,signature:string,onBoard:()=>void) {
    const reply=await this.spendingAction(concat(Uint8Array.of(operatorResetOperation),hexToBytes(nonce),hexToBytes(signature)),onBoard);
    if(reply.length!==1) throw new Error('BOARD_REPLY');
  }

  /** The stored answer to this exact request (device_pilot.c receipt_status); undefined when there is none. */
  async orderAnswer(payment:VerifiedCommercePayment,confirmer:string,request:Uint8Array,tokenName=orderTokenName):Promise<string|undefined> {
    const lock=orderLockFor(tokenName,payment.bytes.subarray(0,quoteV2Layout.unsignedSize),confirmer);
    const {reply}=await this.invoke(concat(Uint8Array.of(1),request,sha256(lock.preimage)),ownerTtl,8,'status');
    if(reply.payload.length===1&&reply.payload[0]===0) return undefined;
    return verifyOrderLockFor(tokenName,payment,confirmer,reply.payload,Number(time()));
  }

  /** Asks the board to sign one order. A lost reply is read back before the user is asked again. */
  async approveOrder(payment:VerifiedCommercePayment,confirmer:string,request:Uint8Array,onBoard:()=>void,tokenName=orderTokenName,counts:Counts=dollarToken) {
    const original=request.slice();
    const board=await this.spendingStatus(payment.generation);
    const amount=bytesToBig(payment.bytes.subarray(quoteV2Layout.amountOffset,quoteV2Layout.amountOffset+32));
    if(payment.payerRole!=='owner'||board.account!==payment.payer) throw new Error('PAYMENT_BOARD_BINDING');
    const known=await this.orderAnswer(payment,confirmer,original,tokenName);
    if(known) return known;
    if(board.pinWait>0) throw new Error(pinIsLocked(board.pinWait)?'PIN_LOCKED':'ORDER_PIN_WAIT');
    if(amount>fromBoard(board.perPayment,counts)) throw new Error('ORDER_OVER_LIMIT');
    if(amount>fromBoard(board.leftToday,counts)) throw new Error('ORDER_OVER_DAILY');
    const remaining=payment.deadline-Number(time());
    // The board refuses an order with more than this left.
    if(remaining<=0||remaining>120) throw new Error('PAYMENT_BOARD_BINDING');
    // The firmware pays nothing before a return address is stored (device_pilot.c order_request) and says so only by
    // ending the session: the phone stops here and asks for the address first.
    if(!board.returnAddress) throw new Error('ORDER_NO_RETURN_ADDRESS');
    onBoard();
    const {reply}=await this.invoke(orderBoardRequest(confirmer,payment.bytes),remaining,remaining,'pay.prepare',
      {id:original,expires:BigInt(payment.deadline)});
    if(reply.payload.length===1&&reply.payload[0]===0) throw new Error('PAYMENT_REFUSED');
    return verifyOrderLockFor(tokenName,payment,confirmer,reply.payload,Number(time()));
  }

  async status(): Promise<OwnerStatus> {
    const {reply} = await this.invoke(Uint8Array.of(3),ownerTtl,10);
    return readStatus(reply.payload, this.profile.device);
  }

  async ownerLimits(expectedGeneration?:bigint) {
    const before=await this.status();
    const own=await this.identity();
    if(before.state!=='active' || before.owner!==own.fingerprint ||
       (expectedGeneration!==undefined && before.generation!==expectedGeneration)) throw new Error('OWNER_LIMITS_OWNER');
    const {reply}=await this.invoke(Uint8Array.of(23),60,10);
    const limits=readOwnerLimits(reply.payload,this.profile.device,before.generation);
    const after=await this.status();
    if(after.state!=='active' || after.owner!==own.fingerprint || after.generation!==before.generation)
      throw new Error('OWNER_LIMITS_OWNER');
    return limits;
  }

  async ownerLimitsSet(generation:bigint) {
    const before=await this.maintenanceStatus();
    if(before.state!=='active' || before.generation!==generation)throw new Error('OWNER_LIMITS_OWNER');
    const {reply}=await this.invoke(Uint8Array.of(ownerSetOps.read,2),60,10);
    const policy=readOwnerLimitSet(reply.payload,this.profile.device,generation);
    const after=await this.maintenanceStatus();
    if(after.state!=='active' || after.generation!==generation || after.owner!==before.owner)
      throw new Error('OWNER_LIMITS_OWNER');
    return policy;
  }

  async requestOwnerSetChange(expected:OwnerLimits,change:{recipients:string[]}|{per:bigint;daily:bigint},
    onBoard:(binding:OwnerDisplayBinding)=>void) {
    const existing=await this.ownerLimitsSet(expected.generation);
    if(!existing || !expected.recipients || existing.pending || existing.board!==expected.board ||
       existing.revision!==expected.revision || existing.chain!==expected.chain || existing.asset!==expected.asset ||
       existing.recipients?.join(',')!==expected.recipients.join(',') || existing.perTransfer!==expected.perTransfer ||
       existing.daily!==expected.daily)throw new Error('OWNER_LIMITS_UNAVAILABLE');
    const wire='recipients' in change ? ownerSetChange(existing.revision,change.recipients) :
      ownerSetCaps(existing.revision,change.per,change.daily);
    const {reply,expires}=await this.invokeOwnerDisplay(wire,onBoard);
    if(reply.payload.length!==11 || reply.payload[0]!==wire[0] || reply.payload[1]!==2 || reply.payload[2]!==1 ||
       bytesToBig(reply.payload.slice(3))!==expires+86400n)throw new Error('OWNER_LIMITS_CONFIRM');
    return bytesToBig(reply.payload.slice(3));
  }

  async activateOwnerSet(expected:OwnerLimits) {
    const existing=await this.ownerLimitsSet(expected.generation),pending=expected.pending;
    if(!existing || !pending?.request || !existing.pending || existing.board!==expected.board ||
       existing.revision!==expected.revision || existing.chain!==expected.chain || existing.asset!==expected.asset ||
       existing.recipients?.join(',')!==expected.recipients?.join(',') || existing.perTransfer!==expected.perTransfer ||
       existing.daily!==expected.daily || existing.pending.request!==pending.request ||
       existing.pending.notBefore!==pending.notBefore || existing.pending.kind!==pending.kind ||
       existing.pending.recipients?.join(',')!==pending.recipients?.join(',') ||
       existing.pending.perTransfer!==pending.perTransfer || existing.pending.daily!==pending.daily)
      throw new Error('OWNER_LIMITS_UNAVAILABLE');
    const {reply}=await this.invoke(ownerSetActivate(expected),60,10);
    if(reply.payload.length!==3 || reply.payload[0]!==ownerSetOps.activate || reply.payload[1]!==2 || reply.payload[2]!==1)
      throw new Error('OWNER_LIMITS_ACTIVATE');
    const applied=await this.ownerLimitsSet(expected.generation);
    if(!applied || !ownerLimitChangeApplied(expected,applied))throw new Error('OWNER_LIMITS_READBACK');
    return applied;
  }

  async ownerIdleLock(generation:bigint) {
    const current=await this.maintenanceStatus();
    if(current.state!=='active' || current.generation!==generation)throw new Error('OWNER_LIMITS_OWNER');
    const {reply}=await this.invoke(Uint8Array.of(ownerIdleLockOperation),8,6);
    return readOwnerIdleLock(reply.payload);
  }

  private invokeOwnerDisplay(payload:Uint8Array, onBoard:(binding:OwnerDisplayBinding)=>void) {
    return this.invoke(payload,110,110,'manage',undefined,onBoard);
  }

  async initializeOwnerLimits(generation:bigint,chain:string,asset:string,destination:string,per:string,daily:string,onBoard:(binding:OwnerDisplayBinding)=>void) {
    if(await this.ownerLimits(generation)!=='fresh')throw new Error('OWNER_LIMITS_UNAVAILABLE');
    const wire=ownerLimitInitialize(chain,asset,destination,per,daily);
    const {reply}=await this.invokeOwnerDisplay(wire,onBoard);
    if(reply.payload.length!==2 || reply.payload[0]!==26 || reply.payload[1]!==1)
      throw new Error('OWNER_LIMITS_CONFIRM');
  }

  async requestOwnerLimitChange(expected:OwnerLimits,per:string,daily:string,destination:string,onBoard:(binding:OwnerDisplayBinding)=>void) {
    const existing=await this.ownerLimits(expected.generation);
    if(!existing || existing==='fresh' || (existing==='finality-fresh' || existing==='finality-pending') || existing.mode==='finality' || existing.pending || existing.board!==expected.board ||
       existing.generation!==expected.generation || existing.revision!==expected.revision || existing.chain!==expected.chain ||
       existing.asset!==expected.asset || existing.destination!==expected.destination || existing.perTransfer!==expected.perTransfer ||
       existing.daily!==expected.daily || existing.spent!==expected.spent)throw new Error('OWNER_LIMITS_UNAVAILABLE');
    const wire=ownerLimitChange(per,daily,destination);
    const {reply,expires}=await this.invokeOwnerDisplay(wire,onBoard);
    if(reply.payload.length!==10 || reply.payload[0]!==24 || reply.payload[1]!==1 ||
       bytesToBig(reply.payload.slice(2))<expires+86400n)throw new Error('OWNER_LIMITS_CONFIRM');
    return bytesToBig(reply.payload.slice(2));
  }

  /** The delegated verifier key still requires the board display and physical approval. */
  async enrollOwnerFinality(generation:bigint,grant:Uint8Array,signature:Uint8Array,onBoard:(binding:OwnerDisplayBinding)=>void) {
    const before=await this.status();const own=await this.identity();
    if(before.state!=='active' || before.owner!==own.fingerprint || before.generation!==generation)throw new Error('OWNER_LIMITS_OWNER');
    const signer=await this.ownerAddress();
    const wire=ownerFinalityEnrollment(grant,signature,this.profile.device,generation,signer.address);
    const {reply}=await this.invokeOwnerDisplay(wire,onBoard);
    if(reply.payload.length!==2 || reply.payload[0]!==28 || ![1,2].includes(reply.payload[1]))throw new Error('OWNER_FINALITY_CONFIRM');
    return reply.payload[1]===2?'already':'applied';
  }

  /** Completes only a previously approved and durably prepared enrollment. */
  async resumeOwnerFinality(generation:bigint) {
    const before=await this.status();const own=await this.identity();
    if(before.state!=='active' || before.owner!==own.fingerprint || before.generation!==generation)throw new Error('OWNER_LIMITS_OWNER');
    const {reply}=await this.invoke(Uint8Array.of(29),60,10);
    if(reply.payload.length!==2 || reply.payload[0]!==29 || ![1,2].includes(reply.payload[1]))throw new Error('OWNER_FINALITY_CONFIRM');
    return reply.payload[1]===2?'already':'applied';
  }

  /** A finalized claim is verified by the board, never trusted from phone RPC. */
  async reconcileOwnerFinality(generation:bigint,body:Uint8Array,signature:Uint8Array,raw:Uint8Array) {
    const before=await this.status();const own=await this.identity();
    if(before.state!=='active' || before.owner!==own.fingerprint || before.generation!==generation)throw new Error('OWNER_LIMITS_OWNER');
    const wire=ownerFinalityReconcile(body,signature,raw,this.profile.device,generation);
    const {reply}=await this.invoke(wire,60,10);
    if(reply.payload.length!==2 || reply.payload[0]!==27 || ![1,2].includes(reply.payload[1]))throw new Error('OWNER_FINALITY_CONFIRM');
    return reply.payload[1]===2?'already':'applied';
  }

  async reconcileOwnerReplacement(generation:bigint,body:Uint8Array,signature:Uint8Array,raw:Uint8Array,replacement:Uint8Array) {
    const before=await this.status();const own=await this.identity();
    if(before.state!=='active' || before.owner!==own.fingerprint || before.generation!==generation)throw new Error('OWNER_LIMITS_OWNER');
    const wire=ownerFinalityReplacement(body,signature,raw,replacement,this.profile.device,generation);
    const {reply}=await this.invoke(wire,60,10);
    if(reply.payload.length!==2 || reply.payload[0]!==31 || ![1,2].includes(reply.payload[1]))throw new Error('OWNER_FINALITY_CONFIRM');
    return reply.payload[1]===2?'already':'applied';
  }

  async activateOwnerLimitChange(expected:OwnerLimits) {
    const pending=expected.pending;
    const existing=await this.ownerLimits(expected.generation);
    if(!pending || !existing || typeof existing==='string' || existing.mode==='finality' ||
       existing.board!==expected.board || existing.revision!==expected.revision ||
       existing.chain!==expected.chain || existing.asset!==expected.asset ||
       existing.destination!==expected.destination || existing.perTransfer!==expected.perTransfer ||
       existing.daily!==expected.daily || !existing.pending || existing.pending.notBefore!==pending.notBefore ||
       existing.pending.destination!==pending.destination || existing.pending.perTransfer!==pending.perTransfer ||
       existing.pending.daily!==pending.daily) throw new Error('OWNER_LIMITS_UNAVAILABLE');
    const {reply}=await this.invoke(Uint8Array.of(25),60,10);
    if(reply.payload.length!==2 || reply.payload[0]!==25 || reply.payload[1]!==1)
      throw new Error('OWNER_LIMITS_ACTIVATE');
    const applied=await this.ownerLimits(expected.generation);
    if(!applied || typeof applied==='string' || !ownerLimitChangeApplied(expected,applied))
      throw new Error('OWNER_LIMITS_READBACK');
    return applied;
  }

  private async ownerAddress() {
    const {reply} = await this.invoke(Uint8Array.of(7),60,10);
    return readOwnerAddress(reply.payload,this.profile.device);
  }

  async beginLostPhone(): Promise<LostPhoneContext> {
    if (this.replacement || this.recovery || this.backup) throw new Error('RECOVERY_SESSION_REQUIRED');
    const own = await this.identity();
    const current = await this.ownerAddress();
    if (current.status.state !== 'active' || current.status.owner === own.fingerprint) throw new Error('OWNER_MISMATCH');
    const {reply,id,expires} = await this.invoke(ownerBegin(5,own.fingerprint),110,10);
    validateChallenge(reply.payload,{operation:5,device:this.profile.device,owner:own.fingerprint,
      generation:current.status.generation,id,expires,now:time()});
    const previous = {challenge:bytesToHex(reply.payload,false),device:this.profile.device,
      replacement:own.fingerprint,generation:current.status.generation,address:current.address};
    this.replacement = {challenge:reply.payload.slice(),own,expires,previous};
    return previous;
  }

  async proveLostPhone(onConfirm:() => void) {
    const replacement = this.replacement;
    if (!replacement || replacement.expires <= time() || this.ended) throw new Error('RECOVERY_SESSION_REQUIRED');
    this.replacement = undefined;
    const {challenge,own,expires,previous} = replacement;
    const signed = fromBase64(await this.native.signChallenge(toBase64(challenge)));
    const remaining = Number(expires-time());
    if (remaining <= 0) throw new Error('OWNER_CHALLENGE_EXPIRED');
    onConfirm();
    const {reply} = await this.invoke(ownerProof(challenge,own.publicKey,signed),remaining);
    const changed = readStatus(reply.payload,this.profile.device);
    if (changed.state !== 'active' || changed.owner !== own.fingerprint || changed.generation !== previous.generation + 1n) {
      throw new Error('OWNER_PHYSICAL_CONFIRMATION');
    }
  }

  async verifyLostPhone(previous:PhoneReplacementCheckpoint): Promise<OwnerStatus> {
    const own = await this.identity();
    const current = await this.ownerAddress();
    const oldGeneration = BigInt(previous.generation);
    if (previous.device !== this.profile.device || previous.replacement !== own.fingerprint ||
        current.status.state !== 'active' || current.address !== previous.address) {
      throw new Error('OWNER_REPLACEMENT_UNVERIFIED');
    }
    if (current.status.generation === oldGeneration && current.status.owner !== own.fingerprint) {
      throw new Error('OWNER_REPLACEMENT_NOT_COMMITTED');
    }
    if (current.status.owner !== own.fingerprint || current.status.generation !== oldGeneration + 1n) {
      throw new Error('OWNER_REPLACEMENT_UNVERIFIED');
    }
    return current.status;
  }

  async beginRecovery(expected?:OwnerStatus) {
    const active = await this.beginOffline(5,expected);
    this.recovery = active;
    return {challenge:bytesToHex(active.challenge,false),requestId:bytesToHex(active.id,false),expires:active.expires.toString()};
  }

  async beginBackup() {
    const active = await this.beginOffline(6);
    this.backup = active;
    return {requestId:bytesToHex(active.id,false),expires:active.expires.toString(),
      checkpoint:{device:active.target,owner:active.owner,generation:active.generation.toString()}};
  }

  async checkBackup() {
    const active = this.backup;
    if (!active || active.expires <= time() || this.ended) throw new Error('BACKUP_SESSION_REQUIRED');
    const checked = await this.status();
    if (this.ended || checked.state !== 'active' || checked.owner !== active.owner ||
        checked.generation !== active.generation || checked.device !== active.target) throw new Error('OWNER_MISMATCH');
    if (checked.root!==2 || checked.profile!==1 || !checked.backedUp) return {verified:false} as const;
    const address = await this.backedUpAddress(checked);
    if (this.ended || active.expires <= time()) throw new Error('BACKUP_SESSION_REQUIRED');
    return {verified:true,status:checked,address} as const;
  }

  async backedUpAddress(expected:OwnerStatus) {
    const {status,address} = await this.ownerAddress();
    if (this.ended || status.state !== 'active' || status.device !== expected.device ||
        status.owner !== expected.owner || status.generation !== expected.generation ||
        status.root !== 2 || status.profile !== 1 || !status.backedUp) {
      throw new Error('OWNER_BACKUP_ADDRESS_BINDING');
    }
    return address;
  }

  private async beginOffline(operation:5 | 6, expected?:OwnerStatus): Promise<RecoveryContext> {
    const own = await this.identity();
    const current = await this.status();
    if(current.state!=='active'||current.owner!==own.fingerprint||expected&&
        (current.device!==expected.device||current.owner!==expected.owner||current.generation!==expected.generation)) {
      throw new Error('OWNER_MISMATCH');
    }
    const epoch = this.epoch;
    if (!epoch || this.ended || this.recovery || this.backup) throw new Error('RECOVERY_SESSION_REQUIRED');
    const {reply,id,expires} = await this.invoke(Uint8Array.of(operation),300,10);
    const packet = reply.payload;
    if (packet.length === 1 && packet[0] === operation) throw new Error(operation===6 ? 'BACKUP_UNAVAILABLE' : 'RECOVERY_UNAVAILABLE');
    if (packet.length !== 145 || packet[0] !== operation) throw new Error('RECOVERY_CONTEXT');
    const expiry = bytesToBig(packet.subarray(137));
    if (this.ended || !packet.subarray(1,33).some(Boolean) ||
        !equalBytes(packet.subarray(33,49),id) ||
        bytesToHex(packet.subarray(49,81),false) !== current.device ||
        bytesToHex(packet.subarray(81,113),false) !== current.owner ||
        !equalBytes(packet.subarray(113,129),epoch) ||
        bytesToBig(packet.subarray(129,137)) !== current.generation || expiry > expires || expiry <= time()) {
      throw new Error('RECOVERY_CONTEXT');
    }
    return {
      challenge:packet.slice(1,33),id,target:current.device,owner:current.owner,
      epoch:epoch.slice(),generation:current.generation,expires:expiry,
    };
  }

  async checkRecovery(trust: RecoveryTrust) {
    const active = this.recovery;
    if (!active || active.expires <= time() || this.ended) throw new Error('RECOVERY_SESSION_REQUIRED');
    const {reply} = await this.invoke(Uint8Array.of(4));
    if (this.ended || reply.payload[0] !== 4) throw new Error('RECOVERY_RECEIPT');
    if (reply.payload.length === 1) return undefined;
    const result = validateRecovery(reply.payload.subarray(1),active,trust,time());
    this.recovery = undefined;
    return result;
  }

  async identity(): Promise<OwnershipProof> {
    const publicKey = fromBase64(await this.native.publicIdentity());
    if (publicKey.length !== 91) throw new Error('OWNER_IDENTITY_SHAPE');
    return {publicKey, fingerprint:bytesToHex(sha256(publicKey),false)};
  }

  async verifiedEvmAddress(expectedAddress:string, generation:bigint) {
    const {status,address} = await this.ownerAddress();
    const own = await this.identity();
    if (status.state !== 'active' || status.owner !== own.fingerprint || status.generation !== generation ||
        status.root !== 2 || status.profile !== 1 || !status.backedUp || address !== expectedAddress)
      throw new Error('EVM_ACCOUNT_BINDING');
    return address;
  }

  async confirmSigningExpiry(reservation: SigningReservation, expectedAddress: string) {
    if (reservation.kind==='evm')throw new Error('EVM_SIGNING_FINALITY_REQUIRED');
    if (reservation.board !== this.profile.device) throw new Error('WALLET_SIGNING_BINDING');
    const fields = concat(hexToBytes(reservation.digest), bigToBytes(BigInt(reservation.expires), 8));
    const own = await this.identity();
    const {reply} = await this.invoke(concat(Uint8Array.of(7), fields), 60, 10);
    const payload = reply.payload;
    if (payload.length !== 145 || !equalBytes(payload.subarray(97, 137), fields) ||
        bytesToBig(payload.subarray(137)) < BigInt(reservation.expires))
      throw new Error('WALLET_SIGNING_UNRESOLVED');
    const {status, address} = readOwnerAddress(payload.subarray(0, 97), reservation.board);
    if (status.state !== 'active' || status.owner !== own.fingerprint || status.generation !== BigInt(reservation.generation) ||
        status.root !== 2 || status.profile !== 1 || !status.backedUp || address !== expectedAddress)
      throw new Error('WALLET_SIGNING_BINDING');
  }

  async evmAuthority() {
    const {reply} = await this.invoke(Uint8Array.of(12),60,10);
    if (reply.payload.length !== 74 || reply.payload[0] !== 12) throw new Error('EVM_TRANSFER_AUTHORITY');
    return {key:reply.payload.slice(1,66),revision:bytesToBig(reply.payload.subarray(66))};
  }

  async newSigningRequestId() {
    const id=fromBase64(await this.native.randomBytes(16));
    if(id.length!==16 || !id.some(Boolean))throw new Error('EVM_REQUEST_ID');
    return bytesToHex(id,false);
  }

  async signDirectTransfer(wire:string, expectedAddress:string, generation:bigint, onBoard:()=>void,requestId:string) {
    const transfer = readDirectTransfer(wire,time());
    const address = await this.verifiedEvmAddress(expectedAddress,generation);
    const trust = await this.evmAuthority();
    verifyTransferAuthority(transfer,trust.key,this.profile.device,generation,address,trust.revision);
    const ttl = Number(transfer.expires-time());
    if (ttl <= 0) throw new Error('EVM_TRANSFER_EXPIRED');
    if(!/^[a-f0-9]{32}$/.test(requestId) || !/[1-9a-f]/.test(requestId))throw new Error('EVM_REQUEST_ID');
    onBoard();
    const {reply,id} = await this.invoke(transfer.body,ttl,ttl,'manage',{id:hexToBytes(requestId),expires:transfer.expires});
    if (reply.payload.length === 1 && reply.payload[0] === 0) throw new Error('EVM_REFUSED');
    if(generation>BigInt(Number.MAX_SAFE_INTEGER))throw new Error('EVM_GENERATION');
    return {...verifySignedTransfer(transfer,reply.payload,address),evidence:{board:this.profile.device,generation:Number(generation),
      request:bytesToHex(id,false),unsigned:bytesToHex(transfer.raw,true)}};
  }

  async marketAddress(expectedAddress:string,generation:bigint) {
    await this.verifiedEvmAddress(expectedAddress,generation);
    const {reply}=await this.invoke(Uint8Array.of(22));
    if(reply.payload.length!==21 || reply.payload[0]!==22 || !reply.payload.slice(1).some(Boolean)) throw new Error('MARKET_BOARD_ADDRESS');
    return bytesToHex(reply.payload.slice(1),true);
  }

  async signMarket(wire:Uint8Array, expectedOwner:string, account:string, generation:bigint, onBoard:()=>void) {
    if(wire.length!==746 && wire.length!==814 && wire.length!==846) throw new Error('MARKET_BOARD_PACKET');
    const actual=await this.marketAddress(expectedOwner,generation);
    const trust=await this.evmAuthority();
    const deadline=bytesToBig(wire.slice(1,9));
    const ttl=deadline-time();
    if (actual!==account || wire[0]!==21 || ttl<=0n || ttl>60n || bytesToBig(wire.slice(9,17))!==trust.revision) throw new Error('MARKET_BOARD_LEASE');
    const signed=concat(Uint8Array.of(78,53,52,74),hexToBytes(this.profile.device),bigToBytes(generation,8),
      hexToBytes(actual.slice(2)),wire.slice(0,-64));
    if(!p256.verify(wire.slice(-64),sha256(signed),trust.key,{lowS:false})) throw new Error('MARKET_BOARD_AUTHORITY');
    onBoard();
    const {reply}=await this.invoke(wire,Number(ttl),Number(ttl));
    if(reply.payload.length===1 && reply.payload[0]===0) throw new Error('MARKET_BOARD_REFUSED');
    return reply.payload;
  }

  async signDappLogin(issued:unknown,message:string,origin:string,scope:DappScope) {
    if (scope.board!==this.profile.device) throw new Error('DAPP_ACCOUNT');
    await this.verifiedEvmAddress(scope.account,BigInt(scope.generation));
    const trust=await this.evmAuthority();
    const login=readIssuedLogin(issued,message,origin,scope,trust.revision,trust.key,Number(time()));
    const ttl=login.expires-Number(time());
    if (ttl<=0) throw new Error('DAPP_LOGIN_EXPIRED');
    const {reply}=await this.invoke(login.body,ttl,ttl);
    return checkLoginSignature(reply.payload,login.digest,scope.account);
  }

  async verifiedChainAccount(account: ChainAccount, expectedAddress: string, generation: bigint, branch: 0 | 1 = 0, index = 0) {
    await this.verifiedEvmAddress(expectedAddress, generation);
    const {reply} = await this.invoke(chainPublicCommand(account, branch, index));
    return readChainPublic(reply.payload, account, branch, index);
  }

  async exportBip48Participant(account: number, onBoard: () => void, network:1|2=1) {
    const profile = {chain: 1 as const, network, account};
    onBoard();
    const {reply} = await this.invoke(Uint8Array.of(...bitcoinXpubCommand(profile), 48), 60, 60);
    return bip48Participant(reply.payload, profile);
  }

  async bip48Status(policy: Bip48Policy) {
    const {reply} = await this.invoke(Uint8Array.of(19, 1, policy.bytes[2], 0, 0, 0, policy.account));
    const bytes = reply.payload;
    if (bytes.length !== 68 || bytes[0] !== 19 || bytes.subarray(33).some(Boolean)) throw new Error('BIP48_STATUS');
    if (!bytes.subarray(1, 33).some(Boolean)) return false;
    if (!equalBytes(bytes.subarray(1, 33), policy.hash)) throw new Error('BIP48_REGISTERED_DIFFERENT');
    return true;
  }

  async registerBip48(policy: Bip48Policy, onBoard: () => void) {
    if (await this.bip48Status(policy)) return;
    onBoard();
    const {reply} = await this.invoke(policy.bytes, 60, 60);
    if (reply.payload.length === 1 && reply.payload[0] === 0) throw new Error('CHAIN_USER_REFUSED');
    if (reply.payload.length !== 33 || reply.payload[0] !== 17 ||
        !equalBytes(reply.payload.subarray(1), policy.hash)) throw new Error('BIP48_REGISTRATION_RECEIPT');
  }

  async signBip48(policy: Bip48Policy, grant: import('./chainTransfer.ts').ChainTransfer, onBoard: () => void) {
    if (!(await this.bip48Status(policy))) throw new Error('BIP48_REGISTRATION_REQUIRED');
    const ttl = grant.expires - Number(time());
    if (ttl < 1 || ttl > 60) throw new Error('CHAIN_TRANSFER_EXPIRED');
    onBoard();
    const {reply} = await this.invoke(grant.body, ttl, ttl);
    const {count} = verifyBip48Partial(grant.raw, reply.payload, policy);
    return {psbt: toBase64(reply.payload), count};
  }

  async exportBitcoinWatchAccount(account: ChainAccount, expectedAddress: string, generation: bigint, onBoard: () => void) {
    await this.verifiedEvmAddress(expectedAddress, generation);
    onBoard();
    const {reply} = await this.invoke(bitcoinXpubCommand(account), 60, 60);
    const exported = bitcoinWatchDescriptors(reply.payload, account);
    const receive = await this.verifiedChainAccount(account, expectedAddress, generation, 0);
    const change = await this.verifiedChainAccount(account, expectedAddress, generation, 1);
    if (receive.address !== exported.firstReceive || change.address !== exported.firstChange ||
        receive.fingerprint !== exported.masterFingerprint || change.fingerprint !== exported.masterFingerprint) throw new Error('BTC_XPUB_SCOPE');
    return {...exported,proof:bytesToHex(reply.payload,false)};
  }

  async signChainTransfer(transfer: ChainTransfer, expectedAddress: string, generation: bigint, onBoard: () => void) {
    const publicAccount = await this.verifiedChainAccount(transfer, expectedAddress, generation);
    const ttl = transfer.expires - Number(time());
    if (ttl < 1 || ttl > 60) throw new Error('CHAIN_TRANSFER_EXPIRED');
    onBoard();
    const {reply} = await this.invoke(transfer.body, ttl, ttl);
    return verifyChainSigned(transfer, publicAccount, reply.payload);
  }

  async maintenanceStatus():Promise<OwnerStatus> {
    const owner=await this.identity();
    const status=await this.status();
    if(status.owner!==owner.fingerprint||status.generation<=0n||!['active','pending'].includes(status.state)) {
      throw new Error('OWNER_MISMATCH');
    }
    return status;
  }

  async deviceTool(expected:OwnerStatus, operation:'read'|'find'|'cancel'):Promise<boolean> {
    const current=await this.maintenanceStatus();
    if(current.state!=='active'||expected.state!=='active'||current.device!==expected.device||
        current.owner!==expected.owner||current.generation!==expected.generation||this.ended)
      throw new Error('OWNER_MISMATCH');
    const op=operation==='read'?0x70:operation==='find'?0x71:0x72;
    const {reply}=await this.invoke(Uint8Array.of(op),this.brief(),6);
    if(this.ended||reply.payload.length!==2||reply.payload[0]!==op||reply.payload[1]>1)
      throw new Error('DEVICE_TOOL_REPLY');
    return reply.payload[1]===1;
  }

  private async currentFirmwareOwner(expected:OwnerStatus):Promise<OwnerStatus> {
    const status=await this.maintenanceStatus();
    if (this.ended || status.state!=='active' || expected.state!=='active' ||
        status.device!==expected.device || status.owner!==expected.owner || status.generation!==expected.generation)
      throw new Error('OWNER_MISMATCH');
    return status;
  }

  async runningFirmware(expected:OwnerStatus):Promise<RunningFirmware|undefined> {
    const before=await this.currentFirmwareOwner(expected);
    const {reply}=await this.invoke(runningFirmwareRequest(before.generation),this.brief(),7);
    const firmware=readRunningFirmware(reply.payload,before.device,before.generation);
    await this.currentFirmwareOwner(expected);
    return firmware;
  }

  async firmwareInputPower(expected:OwnerStatus):Promise<FirmwareInputPower> {
    const before=await this.currentFirmwareOwner(expected);
    const {reply}=await this.invoke(firmwarePowerRequest(before.generation),this.brief(),7);
    const observation=readFirmwareInputPower(reply.payload,before.device,before.generation);
    await this.currentFirmwareOwner(expected);
    return observation;
  }

  async firmwareProof(command: string, expected?:OwnerStatus): Promise<string> {
    if (!/^10[0-9a-f]{96}$/.test(command)) throw new Error('FIRMWARE_CHALLENGE_SHAPE');
    const owner = await this.identity();
    const status = await this.status();
    if (status.state !== 'active' || status.owner !== owner.fingerprint || expected&&
        (expected.state!=='active'||status.device!==expected.device||status.owner!==expected.owner||status.generation!==expected.generation)) {
      throw new Error('OWNER_MISMATCH');
    }
    const body = hexToBytes(command);
    const { reply } = await this.invoke(body, 30, 15);
    const payload = reply.payload;
    if (payload.length !== 181 || payload[0] !== 16 ||
        bytesToHex(payload.subarray(1, 5), false) !== '4e353446' ||
        !equalBytes(payload.subarray(5, 53), body.subarray(1))) {
      throw new Error('FIRMWARE_PROOF_BINDING');
    }
    if(expected) {
      const after=await this.maintenanceStatus();
      if(after.state!=='active'||after.owner!==status.owner||after.generation!==status.generation)throw new Error('OWNER_MISMATCH');
    }
    return bytesToHex(payload.subarray(1), false);
  }

  async reclaimPaymentReceipt(raw: string): Promise<'reclaimed' | 'absent'> {
    if (!/^08[0-9a-f]{1506}$/.test(raw)) throw new Error('RECEIPT_DISPOSITION_SHAPE');
    const owner = await this.identity();
    const status = await this.status();
    if (status.state !== 'active' || status.owner !== owner.fingerprint) throw new Error('OWNER_MISMATCH');
    const {reply} = await this.invoke(hexToBytes(raw), 60, 10);
    if (reply.payload.length !== 1 || reply.payload[0] > 1) throw new Error('RECEIPT_DISPOSITION_REPLY');
    return reply.payload[0] ? 'reclaimed' : 'absent';
  }

  /**
   * What the board said to the time the phone sent during its registration: true when it holds the time for the
   * registration to apply (`button`), false for any other answer or none; undefined before a registration sent one.
   */
  registrationClock?: boolean;

  /**
   * The phone's time, sent in the registration's own session right after the board's challenge (board-held-enrollment,
   * firmware 0f37830f): the board answers `button` (5) and applies the time when the registration completes. Any other
   * answer leaves the registration to go on; only the time is not set.
   */
  private async sendRegistrationTime(onClock?: () => void) {
    onClock?.();
    this.registrationClock = false;
    const id = fromBase64(await this.native.randomBytes(16));
    const request = clockRequest(time(), id);
    const {reply} = await this.invoke(request.payload, 0, clockReplySeconds, 'clock', request);
    try {
      this.registrationClock = readClock(reply.payload).result === 'button';
    } catch {
      this.registrationClock = false; // an answer that is not the protocol says nothing about the time
    }
  }

  /**
   * Asks the board, before a registration begins, to say when SW1 starts the PIN (firmware 0b83272b): MANAGE
   * [0x76, the generation the registration gives], echoed by the board. After it, the proof's SW1 comes as one
   * APPROVAL_PROGRESS [1, that generation].
   */
  private async offerRegistrationProgress(generation: bigint) {
    const link = this.link;
    const {reply} = await this.invoke(encodeApprovalProgressOffer(generation), this.brief(), 6);
    if (this.ended || this.link !== link || !link) throw this.over();
    link.acceptApprovalProgressOffer(reply.payload, generation);
  }

  async register(onConfirm: () => void, onClock?: () => void, onPinStart?: () => void,
    onPinProgress?: (progress: PinProgress) => void): Promise<OwnerStatus> {
    const own = await this.identity();
    const status = await this.status();
    if (status.state === 'active' && status.owner === own.fingerprint) return status;
    // A reset board keeps counting generations, so an answer of the former owner never fits again.
    if (status.state !== 'released' && (status.state !== 'new' || status.generation !== 0n)) throw new Error('OWNER_ALREADY_BOUND');
    await this.offerRegistrationProgress(status.generation + 1n);
    return this.proveOwner(1,own,status,onConfirm,onClock,onPinStart,onPinProgress);
  }

  async revoke(onConfirm: () => void): Promise<OwnerStatus> {
    const own = await this.identity();
    const status = await this.status();
    if (status.state !== 'active' || status.owner !== own.fingerprint) throw new Error('OWNER_MISMATCH');
    return this.proveOwner(3,own,status,onConfirm);
  }

  /**
   * The board ended the session on the request that starts a registration: it takes that request only in a session
   * opened while its SW4 window was open (board-held-enrollment.md 4.3).
   */
  registrationRefused = false;

  private async proveOwner(operation: 1 | 3, own: OwnershipProof, previous: OwnerStatus, onConfirm: () => void, onClock?: () => void,
    onPinStart?: () => void, onPinProgress?: (progress: PinProgress) => void) {
    let begun;
    try {
      // A registration waits for SW1 and two PIN entries: its begin and proof live as long as a request may (295 s).
      begun = await this.invoke(ownerBegin(operation,own.fingerprint),operation === 1 ? returnTtl : actionTtl,60);
    } catch (error) {
      if (operation === 1 && error instanceof Error && error.message === 'OWNER_DISCONNECTED' && !this.closed) this.registrationRefused = true;
      throw error;
    }
    const {reply,id,expires} = begun;
    validateChallenge(reply.payload, {operation, device:this.profile.device, owner:own.fingerprint,
      generation:previous.generation, id, expires, now:time()});
    if (operation === 1) await this.sendRegistrationTime(onClock);
    const signed = fromBase64(await this.native.signChallenge(toBase64(reply.payload)));
    const remaining = Number(expires - time());
    if (remaining <= 0) throw new Error('OWNER_CHALLENGE_EXPIRED');
    onConfirm();
    // The board says once, while the proof waits, that SW1 was pressed and the PIN begins.
    // Taken whether or not the caller listens: a progress nobody waits for would end the session.
    // Tag 1: SW1 taken; tag 2: the PIN entry's progress, the count of digits kept and never a digit (firmware 4ce7a320).
    const pinStarted = operation === 1 ? (active: boolean, payload?: Uint8Array) => {
      if (!active) return;
      if (payload?.length === 11 && payload[0] === 2) onPinProgress?.({entry: payload[1] as 1 | 2, kept: payload[2]});
      else onPinStart?.();
    } : undefined;
    const proven = await this.invoke(ownerProof(reply.payload,own.publicKey,signed),remaining,remaining,'manage',undefined,undefined,pinStarted);
    const final = readStatus(proven.reply.payload,this.profile.device);
    const expectedState = operation === 1 ? 'active' : 'revoked';
    const expectedOwner = operation === 1 ? own.fingerprint : '0'.repeat(64);
    if (final.state !== expectedState || final.generation !== previous.generation+1n || final.owner !== expectedOwner) {
      throw new Error('OWNER_PHYSICAL_CONFIRMATION');
    }
    return final;
  }
}
