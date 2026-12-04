import {sha256} from '@noble/hashes/sha256';
import {bindServiceRequestV2, bytesToHex, CommerceClient, CommerceHoldRefusal, hexToBytes, utf8Encode, type CommerceHoldReason, type CommercePaymentProfile, type CommerceProfile, type ServiceRequestV2} from '@nu54/protocol';
import Http from '../specs/NativeCommerceHttp.ts';
import OwnerWallet from '../specs/NativeOwnerWallet.ts';
import {readEvmReceiveBalance, type EvmRpc} from '../wallet/evmTransfer.ts';
import {serverFor} from '../wallet/networks.ts';
import {decodeWalletStorage} from '../wallet/profile.ts';
import {readProfiles, walletReadRpc} from '../wallet/readProfiles.ts';
import {walletId} from './customerClient.ts';
import {devEntrance, EntranceError, entranceBusy, nativeEntrance, type EntrancePost, type EntranceReply, type PickupBoard} from './customerEntrance.ts';
import {approvedCustomerEntrance, approvedOrderPayment, type OrderPaymentPin} from './customerEntranceDeployment.ts';
import {customerDigest, type CustomerJournal} from './customerJournal.ts';
import {openCustomerSession, SessionEntrance, type CustomerSession, type SessionProblem, type SessionScope} from './customerSession.ts';
import {confirmPolicy, isPinnedPolicy, orderPaymentPin, PaymentTrustError, readMerchantRecord, unconfirmedPolicy, type PaymentTrustCode} from './orderPaymentTrust.ts';
import {ordersWithoutRegistration} from './orderRoute.ts';
import {orderRecords} from './orderRecords.ts';
import {devTravelOrigin} from '../travel/publicDeployment.ts';
import {makeTravelRequestUuid, parseDevTravelOrigin} from '../travel/privateClient.ts';

// One store, ordered from without registering there (traveller-services.md chapter 9 items 2 and 6). The menu and
// its photos are public reads of the customer entrance, so the store page opens them with no board near. The board
// proves its account when the customer asks for the order: once for the cart, the quote and the payment of this
// store, and once for each paid order to follow it, answer for it and dispute it. What may be paid is checked
// against the order contract of this build (orderPaymentTrust.ts) before that first proof.

export type StoreChoice = {branch: string; name: string; merchantId?: string};

/**
 * The store's server has too many requests now. Nothing is known to have changed, and a session stands; the same
 * request is sent again later. `retryAfter`: the seconds the server asked to wait, when it said so.
 */
export class StoreBusy extends Error {
  readonly code = 'CUSTOMER_ENTRANCE_BUSY';
  constructor(readonly retryAfter?: number) { super('BUSY'); }
}

/**
 * What became of an unpaid cart the customer took back (opsd customerCancel). `released`: the hold is gone and the
 * account can hold another cart now. `quote-issued`: a quote was issued, so the order ends with that quote and its
 * stock stays held until then. `paid`: a payment arrived or is being checked; a paid order is not cancelled here.
 * `not-found`: the server knows no such order of this account at this store.
 */
export type CartCancel = 'released' | 'quote-issued' | 'paid' | 'not-found';

/**
 * Reads the server's answer to a cart taken back. A plain not found reads as `not-found`; it is also how a session
 * that ended answers, which the caller tells apart by asking once more with a new session. An answer that is none
 * of these is not the protocol.
 */
export function readCartCancel(reply: EntranceReply, sale: string): CartCancel {
  const body = reply.body as {status?: unknown; saleRef?: unknown; state?: unknown; error?: unknown; reason?: unknown} | null;
  if (reply.status === 200 && body?.status === 'ok' && body.saleRef === sale && body.state === 'closed') return 'released';
  if (reply.status === 409 && body?.error === 'CHECKOUT_CONFLICT' && body.reason === 'quote_issued') return 'quote-issued';
  if (reply.status === 409 && body?.error === 'CHECKOUT_CONFLICT' && body.reason === 'paid') return 'paid';
  if (reply.status === 404) return 'not-found';
  throw new Error('BAD_RESPONSE');
}

/** The request needs the board's account proof first. `scope` says which one. */
export class SessionNeeded extends Error {
  readonly code = 'CUSTOMER_SESSION_NEEDED';
  constructor(readonly scope: SessionScope) { super('CUSTOMER_SESSION_NEEDED'); }
}

export type AccessProblem =
  | SessionProblem
  /**
   * The store's server did not answer about this order although the board proved the paying account for it. The
   * board is not asked again before `until` (seconds); the page shows what the phone wrote down last.
   */
  | {kind: 'order-unread'; until: number}
  /** This phone has no board account yet: the wallet connects and tests a board first. */
  | {kind: 'no-account'}
  /** The store cannot be paid from this build now: it has no number in the order contract, or the chain said no. */
  | {kind: 'payment'; code: PaymentTrustCode | 'NO_MERCHANT'};

/**
 * The customer subject of a board account, as the store server derives it (opsd CustomerSubject): a version 4 UUID
 * from a domain-separated SHA-256. The phone needs it before any proof, to find what it kept for this account.
 */
export function customerSubject(account: string): string {
  if (!/^0x[0-9a-f]{40}$/.test(account)) throw new Error('CUSTOMER_ACCOUNT');
  const sum = sha256(new Uint8Array([...utf8Encode('nu54-customer-account-v1\0'), ...hexToBytes(account)]));
  sum[6] = sum[6] & 0x0f | 0x40;
  sum[8] = sum[8] & 0x3f | 0x80;
  const text = bytesToHex(sum.subarray(0, 16), false);
  return `${text.slice(0, 8)}-${text.slice(8, 12)}-${text.slice(12, 16)}-${text.slice(16, 20)}-${text.slice(20)}`;
}

/**
 * Whether an order was made from a store page: its customer is the board account's own, not one a store issued.
 * Such an order is followed through the customer entrance with the paying account's proof, never with a registration.
 */
export function madeAtStorePage(order: {customer: string; payer: string}): boolean {
  try {
    return order.customer === customerSubject(order.payer);
  } catch {
    return false;
  }
}

type Wallet = {account: string; generation: string; rpc: EvmRpc};
export type AccessParts = {
  post: EntrancePost; origin: string; pin: NonNullable<ReturnType<typeof orderPaymentPin>>; board: PickupBoard;
  /** The board account this phone tested, and how it reads the chain; undefined while it has none. */
  wallet: () => Promise<Wallet | undefined>;
  now: () => number;
  /** Enables opsd --dev menu payload normalization ONLY when NU54_P09_DEV_ORIGIN is bound. */
  devMode?: boolean;
};

// Matches opsd --dev WonAssetAddr (`tKRW`, 2 decimals) for menu price display in dev/demo builds
// when no production order contract is bound. Kept unconfirmed (`isPinnedPolicy === false`).
const DEV_MENU_DISPLAY_PIN: OrderPaymentPin = {
  chain: 8283,
  contract: '0x000000000000000000000000000000000000d301',
  asset: '0x6cc9a40694b62d37708c498f4f767f13807765ea',
  token: {name: 'NU54 Test KRW', symbol: 'tKRW', label: 'tKRW', decimals: 2},
};

const LOWER_EVM_ADDR = /^0x[0-9a-f]{40}$/;

function sanitizeDevMetadata(rawMeta: unknown): Record<string, unknown> | undefined {
  if (!rawMeta || typeof rawMeta !== 'object' || Array.isArray(rawMeta)) return undefined;
  const meta: Record<string, unknown> = {...(rawMeta as Record<string, unknown>)};
  if (meta.takeAway === false) delete meta.takeAway;
  if (meta.taxRefund === false) delete meta.taxRefund;
  if (meta.taxRefund === true && (meta.tax !== 'vat10' || meta.takeAway !== true)) {
    delete meta.taxRefund;
  }
  return meta;
}

function normalizeDevMenuPayload(
  rawBody: Record<string, unknown>,
  branch: string,
  fallbackName: string,
  nowSec: number,
): Record<string, unknown> {
  const defaultExpiry = new Date((nowSec + 3600) * 1000).toISOString();
  const shop =
    rawBody.shop !== undefined
      ? rawBody.shop
      : typeof rawBody.branch === 'string'
        ? {
            branch: rawBody.branch,
            branchLabel:
              typeof rawBody.label === 'string' && rawBody.label.trim() ? rawBody.label.trim() : fallbackName,
          }
        : {branch, branchLabel: fallbackName};

  let orderState = rawBody.orderState;
  if (orderState && typeof orderState === 'object' && !Array.isArray(orderState)) {
    const stateObj = {...(orderState as Record<string, unknown>)};
    if (stateObj.autoKitchen === false) delete stateObj.autoKitchen;
    if (stateObj.instantTaxRefund && typeof stateObj.instantTaxRefund === 'object' && !Array.isArray(stateObj.instantTaxRefund)) {
      const itr = {...(stateObj.instantTaxRefund as Record<string, unknown>)};
      if (typeof itr.minWon === 'number' && Number.isSafeInteger(itr.minWon) && itr.minWon > 0) {
        itr.minWon = String(itr.minWon);
      }
      if (typeof itr.maxWon === 'number' && Number.isSafeInteger(itr.maxWon) && itr.maxWon > 0) {
        itr.maxWon = String(itr.maxWon);
      }
      stateObj.instantTaxRefund = itr;
    }
    orderState = stateObj;
  }

  const catalog = Array.isArray(rawBody.catalog)
    ? rawBody.catalog.map(entry => {
        if (!entry || typeof entry !== 'object' || Array.isArray(entry)) return entry;
        const row = {...(entry as Record<string, unknown>)};
        if (typeof row.expiresAt !== 'string' || !(Date.parse(row.expiresAt) > nowSec * 1000)) {
          row.expiresAt = defaultExpiry;
        }
        if (row.metadata !== undefined) {
          row.metadata = sanitizeDevMetadata(row.metadata);
        }
        return row;
      })
    : rawBody.catalog;

  return {
    ...rawBody,
    shop,
    orderState,
    catalog,
  };
}

const margin = 40; // a request lives 30 seconds and must end before its session does
const sessionsLimit = 32;

// What the server refused about the session of one order, for as long as the app runs. A session that ended is
// proven again once. When the server turns that new session away as well, or does not take the proof for the order,
// another proof would change nothing: the board is left alone for a time that doubles with every such refusal, up
// to half an hour. An answer about the order clears it.
const firstWait = 60, longestWait = 1800;
const unread = new Map<string, {reproven?: string; strikes: number; until: number}>();
/** Forgets what was refused; for tests, which run in one process. */
export function forgetOrderRefusals() { unread.clear(); }

// DEMO ONLY: opsd --dev takes an order without a session and answers no order.status, so the orders this run of the
// app made there are kept here, and marked paid when the phone paid them on the chain (demoPayment.ts).
const devOrders = new Map<string, {asset: string; amount: string; pickupNo: number; expiresAt: string; paid: boolean}>();

/**
 * The sealed journal did not take the order sessions. The board proves again, so nothing is lost but a proof; yet a
 * name the native allow-list does not hold fails the same way on every phone, and did once without anyone seeing
 * it. A development build says so.
 */
function sessionsNotKept(step: 'read' | 'written', error: unknown) {
  if (__DEV__) console.error(`Order sessions were not ${step}: the sealed journal refused the name or the store.`, (error as {code?: string})?.code ?? error);
}

export class StoreAccess {
  readonly client: CommerceClient;
  readonly journals: {read(kind: CustomerJournal): Promise<string>; write(kind: CustomerJournal, value?: object): Promise<void>};
  /** What this access is, for telling one page's state from another's. */
  readonly id: string;
  private readonly profile: CommerceProfile;
  private checkout?: CustomerSession;
  private orders = new Map<string, CustomerSession>();
  private current: CommercePaymentProfile;
  private readonly sessionsName: string;
  private holdWait?: {until: number; reason: CommerceHoldReason};
  private cancelAsked = '';

  private constructor(readonly store: StoreChoice, readonly account: string | undefined, private readonly parts: AccessParts) {
    const {branch} = store;
    // Before the first proof the tenant is not known, and nothing that needs it is sent. The subject is the board
    // account's, or a placeholder while this phone has no board; the server's answer to a proof must name the same.
    this.profile = {role: 'customer', branchRef: branch, tenantRef: branch, subjectRef: account ? customerSubject(account) : branch, expiresAt: 4_102_444_800};
    this.id = customerDigest(JSON.stringify(['entrance', parts.origin, branch, this.profile.subjectRef]));
    this.current = unconfirmedPolicy(parts.pin, store.merchantId);
    this.sessionsName = `customer-sessions-${this.id}`;
    const name = (kind: string) => `customer-${kind}-${this.id}`;
    const memoryJournals = new Map<string, string>();
    this.journals = {
      read: async kind => {
        if (!Http) return memoryJournals.get(name(kind)) ?? '';
        const raw = await Http.loadJournal(name(kind));
        return raw === 'null' ? '' : raw;
      },
      write: async (kind, value) => {
        const serialized = JSON.stringify(value ?? null);
        if (!Http) {
          memoryJournals.set(name(kind), serialized);
          return;
        }
        await Http.saveJournal(name(kind), serialized);
      },
    };
    const nextRequestId = () =>
      Http && typeof Http.randomBytes === 'function' ? walletId() : Promise.resolve(makeTravelRequestUuid());
    this.client = new CommerceClient(this.profile, body => this.exchange(body), nextRequestId, parts.now);
  }

  static async open(store: StoreChoice, parts: AccessParts): Promise<StoreAccess> {
    const wallet = await parts.wallet().catch(() => undefined);
    const access = new StoreAccess(store, wallet?.account, parts);
    await access.restore();
    return access;
  }

  get subject() { return this.profile.subjectRef; }

  /** A build bound to opsd --dev (NU54_P09_DEV_ORIGIN). Never true in a production build. */
  get devMode() { return !!this.parts.devMode; }

  /**
   * What this store is paid by: the unconfirmed policy of the build until the chain confirmed the store, then the
   * pinned one. A confirmation puts a new object here; one handed out before is never changed.
   */
  get policy() { return this.current; }

  /** Order sessions outlive the page: each follows one paid order until it ends. They are kept in the sealed journal. */
  private async restore() {
    if (!Http) return;
    let raw: string;
    try {
      raw = await Http.loadJournal(this.sessionsName);
    } catch (error) {
      sessionsNotKept('read', error);
      return;
    }
    try {
      const rows = raw ? JSON.parse(raw) as CustomerSession[] : [];
      for (const row of Array.isArray(rows) ? rows.slice(0, sessionsLimit) : []) {
        if (row?.purpose === 'order' && row.branch === this.store.branch && row.subject === this.subject && typeof row.sale === 'string' &&
            /^[0-9a-f]{64}$/.test(row.token) && Number.isSafeInteger(row.expiresAt) && row.expiresAt > this.parts.now()) {
          this.orders.set(row.sale, row);
          this.profile.tenantRef = row.tenant;
        }
      }
    } catch { /* what was kept does not read as sessions; the board proves again */ }
  }
  private keep() {
    if (!Http) return Promise.resolve();
    const live = [...this.orders.values()].filter(row => row.expiresAt > this.parts.now()).slice(-sessionsLimit);
    return Http.saveJournal(this.sessionsName, JSON.stringify(live)).catch(error => sessionsNotKept('written', error));
  }

  /**
   * The server ended the session `token` of `sale`, or (without a token) did not take a proof for the order. Only a
   * session that was proven after an earlier refusal, or a refused proof, holds the board back.
   */
  private refused(sale: string, token?: string) {
    const key = `${this.id}/${sale}`, known = unread.get(key);
    if (token !== undefined && known?.reproven !== token) { unread.set(key, {strikes: known?.strikes ?? 0, until: 0}); return; }
    const strikes = (known?.strikes ?? 0) + 1;
    unread.set(key, {strikes, until: this.parts.now() + Math.min(firstWait * 2 ** Math.min(strikes - 1, 10), longestWait)});
  }
  /** Until when the board is not asked about `sale` again; undefined when it may be asked now. */
  private heldBack(sale: string) {
    const until = unread.get(`${this.id}/${sale}`)?.until ?? 0;
    return until > this.parts.now() ? until : undefined;
  }

  private usable(session?: CustomerSession) {
    return session && session.expiresAt - this.parts.now() > margin ? session : undefined;
  }

  /** The session one request goes with, or the proof it needs first. */
  private async sessionFor(command: ServiceRequestV2): Promise<{session?: CustomerSession; scope: SessionScope}> {
    const branch = this.store.branch, sale = command.objectRef;
    const paid: SessionScope = {purpose: 'order', branch, sale};
    if (command.operation === 'order.answer') return {session: this.usable(this.orders.get(sale)), scope: paid};
    const checkout = this.usable(this.checkout);
    if (command.operation !== 'order.status') return {session: checkout, scope: {purpose: 'checkout', branch}};
    const session = checkout ?? this.usable(this.orders.get(sale));
    if (session) return {session, scope: paid};
    // An order the store's server already reported as paid is followed by its own session; one still being paid
    // belongs to the store's checkout.
    const recorded = (await orderRecords(Http!).list().catch(() => [])).find(row => row.sale === sale && row.branch === branch);
    return {scope: recorded?.stage && recorded.stage !== 'received' && recorded.stage !== 'submitted' && recorded.stage !== 'failed' ? paid : {purpose: 'checkout', branch}};
  }

  /**
   * Too many requests (429, or 503 with BUSY) is no word about the session or the order: nothing is known to have
   * changed, and the same request is sent again later. Only a refusal that names a reason says more (a cart that was
   * not held), and that one is read by whoever asked.
   */
  private static rateRefusal(reply: EntranceReply): StoreBusy | undefined {
    return entranceBusy(reply) && (reply.body as {reason?: unknown} | null)?.reason === undefined ? new StoreBusy(reply.retryAfter) : undefined;
  }

  private async exchange(body: string): Promise<string> {
    const {command} = JSON.parse(body) as {command: ServiceRequestV2};
    const branch = this.store.branch;
    try {
      if (command.operation === 'catalog.read') {
        // With a checkout session the menu is read through it: only that menu tells how many of each row are left.
        // A session that ended, or that the server is too busy to serve, leaves the public menu, which never needs
        // a board.
        const session = this.usable(this.checkout);
        const proven = session && await this.parts.post('/v2/customer/commerce', body, session.token).catch(() => undefined);
        // A store that paused, or is closed today, takes no order, and the menu its session reads has no row to
        // order. Its menu can still be read: the public one shows the rows, with the same state beside them.
        const stopped = ['paused', 'closed'].includes((proven?.body as {orderState?: {mode?: unknown}} | null)?.orderState?.mode as string);
        if (proven?.status === 200 && proven.body !== null && typeof proven.body === 'object' && !stopped) return JSON.stringify(proven.body);
        if (proven?.status === 404 && session === this.checkout) this.checkout = undefined;
      }
      if (command.operation === 'catalog.read' || command.operation === 'catalog.photo') {
        // Public reads: the menu page or the photo part, answered in the words of the same C3 reply.
        const path = command.operation === 'catalog.read' ? `/v2/customer/stores/${branch}/menu/${command.body.page}` as const
          : `/v2/customer/stores/${branch}/photos/${command.body.photo}/${command.body.offset}` as const;
        const reply = await this.parts.post(path, '');
        const busy = StoreAccess.rateRefusal(reply);
        if (busy) throw busy;
        // A store that does not show its page to the public has no menu here either.
        if (reply.status === 404 && command.operation === 'catalog.read') throw new Error('STORE_NOT_PUBLIC');
        if (reply.status !== 200 || reply.body === null || typeof reply.body !== 'object') throw new Error('BAD_RESPONSE');
        const {requestId, requestDigest} = bindServiceRequestV2(command,
          {...this.profile, grants: [{domainRef: command.domainRef, objectRef: command.objectRef, operations: [`C3/${command.operation}`]}]}, this.parts.now());
        const rawBody =
          command.operation === 'catalog.read' && this.parts.devMode
            ? normalizeDevMenuPayload(reply.body as Record<string, unknown>, branch, this.store.name, this.parts.now())
            : (reply.body as Record<string, unknown>);
        const {shop, orderState, catalog, catalogVersion, catalogOptions, catalogPhotos, photo} = rawBody;
        if (
          command.operation === 'catalog.read' &&
          this.parts.devMode &&
          !isPinnedPolicy(this.current) &&
          Array.isArray(catalog)
        ) {
          const firstAsset = catalog.find(
            row => row && typeof row === 'object' && typeof (row as {asset?: unknown}).asset === 'string',
          ) as {asset?: string} | undefined;
          if (
            firstAsset?.asset &&
            LOWER_EVM_ADDR.test(firstAsset.asset) &&
            firstAsset.asset !== this.current.asset
          ) {
            this.current = unconfirmedPolicy({...this.parts.pin, asset: firstAsset.asset}, this.store.merchantId);
          }
        }
        // The public menu tells no count of stock: `available` and `skuAvailable` are 0 (sold out) or 1000 (on sale,
        // the most one order line may ask for). Each row is marked, so no screen shows 1000 as a number left.
        const rows = Array.isArray(catalog) ? catalog.map(row => row && typeof row === 'object' ? {...row, uncounted: true} : row) : catalog;
        return JSON.stringify({requestId, requestDigest, status: 'ok', resultRef: branch,
          ...(command.operation === 'catalog.read' ? {shop, orderState, catalog: rows, catalogVersion, catalogOptions, catalogPhotos} : {photo})});
      }
      if (this.parts.devMode && (command.operation === 'order.create' || command.operation === 'order.status')) return await this.devOrder(command, body);
      const {session, scope} = await this.sessionFor(command);
      if (!session) throw new SessionNeeded(scope);
      // A cart the server did not hold a moment ago is not asked for again before the time it named.
      if (command.operation === 'order.create' && this.holdWait && this.holdWait.until > Date.now())
        throw new CommerceHoldRefusal('BUSY', this.holdWait.reason);
      const reply = await this.parts.post('/v2/customer/commerce', body, session.token);
      if (reply.status === 404) {
        // The session ended, or the request is outside it: the board proves again, once (refused, above).
        if (session === this.checkout) this.checkout = undefined;
        else if (session.sale) { this.orders.delete(session.sale); void this.keep(); this.refused(session.sale, session.token); }
        throw new SessionNeeded(scope);
      }
      const busy = StoreAccess.rateRefusal(reply);
      if (busy) throw busy;
      if (session.sale) unread.delete(`${this.id}/${session.sale}`);
      if (reply.body === null || typeof reply.body !== 'object') throw new Error('BAD_RESPONSE');
      // A cart that was not held because the balance could not be read, or because this account asked for too many,
      // comes with the time to wait; the client reads the reason from the reply.
      const reason = (reply.body as {reason?: unknown}).reason;
      if (command.operation === 'order.create' && reply.retryAfter !== undefined && (reason === 'balance_unavailable' || reason === 'hold_limit'))
        this.holdWait = {until: Date.now() + reply.retryAfter * 1000, reason};
      return JSON.stringify(reply.body);
    } catch (error) {
      // No answer from the entrance reads like any other lost connection to the store.
      if (error instanceof EntranceError && error.code === 'UNAVAILABLE') throw Object.assign(new Error('COMMERCE_NETWORK_OFFLINE'), {code: 'COMMERCE_NETWORK_OFFLINE'});
      // A request held back while the phone waits out the server's Retry-After (customerEntrance.ts) was not sent.
      if (error instanceof EntranceError && error.code === 'BUSY') throw new StoreBusy(error.retryAfter);
      throw error;
    }
  }

  /**
   * Takes back the unpaid cart `sale` with the checkout session, so its stock is released at once and the account
   * can hold another cart (one unpaid cart for each account). It cancels nothing that was paid. Without a checkout
   * session it throws SessionNeeded: the board proves the account first.
   */
  async cancelCart(sale: string): Promise<CartCancel> {
    const scope: SessionScope = {purpose: 'checkout', branch: this.store.branch};
    const session = this.usable(this.checkout);
    if (!session) throw new SessionNeeded(scope);
    let reply: EntranceReply;
    try {
      reply = await this.parts.post('/v2/customer/checkout/cancel', JSON.stringify({saleRef: sale}), session.token);
    } catch (error) {
      if (error instanceof EntranceError && error.code === 'BUSY') throw new StoreBusy(error.retryAfter);
      if (error instanceof EntranceError && error.code === 'UNAVAILABLE') throw Object.assign(new Error('COMMERCE_NETWORK_OFFLINE'), {code: 'COMMERCE_NETWORK_OFFLINE'});
      throw error;
    }
    const busy = StoreAccess.rateRefusal(reply);
    if (busy) throw busy;
    const outcome = readCartCancel(reply, sale);
    // Not found is a session that ended as well as an order that is not this account's. The board proves once more;
    // the same answer to a new session is about the order.
    if (outcome === 'not-found' && this.cancelAsked !== sale) {
      this.cancelAsked = sale;
      if (session === this.checkout) this.checkout = undefined;
      throw new SessionNeeded(scope);
    }
    this.cancelAsked = '';
    return outcome;
  }

  /** DEMO ONLY: an order sent to opsd --dev without a session, and its status as this phone knows it. */
  private async devOrder(command: ServiceRequestV2, body: string): Promise<string> {
    const {requestId, requestDigest} = bindServiceRequestV2(command,
      {...this.profile, grants: [{domainRef: command.domainRef, objectRef: command.objectRef, operations: [`C3/${command.operation}`]}]}, this.parts.now());
    if (command.operation === 'order.create') {
      const reply = await this.parts.post('/v2/customer/commerce', JSON.stringify({...JSON.parse(body), branch: this.store.branch}));
      const answer = reply.body as {status?: unknown; resultRef?: unknown; amount?: unknown; pickupNo?: unknown} | null;
      if (!answer || typeof answer !== 'object') throw new Error('BAD_RESPONSE');
      if (answer.status === 'ok' && typeof answer.resultRef === 'string')
        devOrders.set(answer.resultRef, {asset: command.body.asset, amount: String(answer.amount), pickupNo: Number(answer.pickupNo),
          expiresAt: new Date((this.parts.now() + 600) * 1000).toISOString(), paid: false});
      return JSON.stringify({...answer, requestId, requestDigest});
    }
    const sale = command.objectRef, kept = devOrders.get(sale);
    // An order another run of the app made is not known here: it reads as closed, and the page starts over.
    const order = kept ? {id: sale, revision: 1, state: kept.paid ? 'paid' : 'preview', asset: kept.asset, amount: kept.amount, expiresAt: kept.expiresAt,
      ...(kept.paid ? {pickupNo: kept.pickupNo, receiptRef: sale} : {})}
      : {id: sale, revision: 1, state: 'closed', asset: this.current.asset, amount: '1', expiresAt: new Date(this.parts.now() * 1000).toISOString()};
    return JSON.stringify({requestId, requestDigest, status: 'ok', resultRef: sale, order});
  }

  /** DEMO ONLY: the order `sale` was paid on the chain (demoPayment.ts). */
  devPaid(sale: string) {
    const kept = devOrders.get(sale);
    if (kept) devOrders.set(sale, {...kept, paid: true});
  }

  /** Whether the next request of this kind would go out without asking the board. */
  live(scope: SessionScope) {
    return !!this.usable(scope.purpose === 'order' ? this.orders.get(scope.sale) : this.checkout);
  }

  /** Reads the store's merchant record from the order contract of this build and makes the policy the pinned one. */
  private async confirmBy(rpc: EvmRpc): Promise<AccessProblem | undefined> {
    if (isPinnedPolicy(this.current)) return undefined;
    if (!this.store.merchantId) return {kind: 'payment', code: 'NO_MERCHANT'};
    try {
      this.current = confirmPolicy(this.current, this.parts.pin, await readMerchantRecord(rpc, readProfiles.stable.anchor, this.parts.pin, this.store.merchantId));
      return undefined;
    } catch (error) {
      return {kind: 'payment', code: error instanceof PaymentTrustError ? error.code : 'CHAIN_UNREADABLE'};
    }
  }

  /**
   * Confirms the policy from the chain alone: no board is asked and nothing goes to the store's server. A page that
   * comes back to a payment it kept needs the same policy that payment was checked against, before any board is near.
   */
  async confirm(): Promise<AccessProblem | undefined> {
    if (isPinnedPolicy(this.current)) return undefined;
    const wallet = await this.parts.wallet().catch(() => undefined);
    if (!wallet || !this.account || wallet.account !== this.account) return {kind: 'no-account'};
    return this.confirmBy(wallet.rpc);
  }

  /**
   * Makes sure the session of `scope` stands, asking the board for one account proof when it does not. Before a
   * checkout proof the store's merchant record is read from the order contract of this build; a store that cannot
   * be paid is said before the board is asked.
   */
  async ensure(scope: SessionScope): Promise<AccessProblem | undefined> {
    if (scope.branch !== this.store.branch) return {kind: 'unavailable'};
    if (this.live(scope)) return undefined;
    // The server already turned a new proof for this order away: the board is not asked again for a while.
    const waiting = scope.purpose === 'order' ? this.heldBack(scope.sale) : undefined;
    if (waiting) return {kind: 'order-unread', until: waiting};
    const wallet = await this.parts.wallet().catch(() => undefined);
    if (!wallet || !this.account || wallet.account !== this.account) return {kind: 'no-account'};
    // DEMO ONLY: opsd --dev has no merchant record and no account proof; its orders go without a session (devOrder).
    if (this.parts.devMode) return undefined;
    if (scope.purpose === 'checkout') {
      const unpaid = await this.confirmBy(wallet.rpc);
      if (unpaid) return unpaid;
    }
    const opened = await openCustomerSession(new SessionEntrance(this.parts.post), this.parts.board, this.account, scope, wallet.generation);
    // The board proved the paying account and the server still gave no session for the order: asking again would
    // only use the board again.
    if (scope.purpose === 'order' && (opened.kind === 'mismatch' || opened.kind === 'refused')) this.refused(scope.sale);
    if (opened.kind !== 'session') return opened;
    const {session} = opened;
    // The server must speak of the customer this phone derived from the same account.
    if (session.subject !== this.subject) return {kind: 'unavailable'};
    this.profile.tenantRef = session.tenant;
    if (session.purpose === 'order' && session.sale) {
      // A session proven after the server ended the one before: when this one is refused too, the board rests.
      const known = unread.get(`${this.id}/${session.sale}`);
      if (known) known.reproven = session.token;
      this.orders.set(session.sale, session);
      await this.keep();
    } else this.checkout = session;
    return undefined;
  }

  /** The board account's balance of the store's token at the newest block, or undefined when it cannot be read. */
  async balance(): Promise<bigint | undefined> {
    try {
      const wallet = await this.parts.wallet();
      if (!wallet || wallet.account !== this.account) return undefined;
      return BigInt((await readEvmReceiveBalance(wallet.rpc, '8283', readProfiles.stable.anchor, wallet.account, this.parts.pin.asset, false, 'latest')).amount);
    } catch {
      return undefined;
    }
  }
}

/** The board account this phone tested, and the chain server its owner chose or the build names. */
async function testedWallet(rpc?: string): Promise<Wallet | undefined> {
  const native = OwnerWallet;
  if (!native) return undefined;
  const local = decodeWalletStorage(await native.loadProfile());
  if (local.mode !== 'personal' || !local.enrollment || !local.verified) return undefined;
  const server = serverFor('stable', local.walletRead, {store: rpc}).server;
  return {account: local.verified.address, generation: String(local.verified.generation), rpc: walletReadRpc(server, (url, packet) => native.evmRpc(url, packet))};
}

/** For a reader that only follows orders with the sessions it already holds: it never asks a board. */
const noBoard: PickupBoard = {open: async () => { throw new Error('BOARD_NOT_FOUND'); }};

/**
 * The access of this build to one store, or undefined while the build has no entrance anchor or no order contract
 * bound (customerEntranceDeployment.ts). Opening it asks nothing of a board or a server. `board` is how the account
 * proof is asked for; without one the access only uses the sessions it kept.
 */
export async function openStoreAccess(
  store: StoreChoice,
  board: PickupBoard = noBoard,
  anchor = approvedCustomerEntrance,
  payment = approvedOrderPayment,
  devOrigin: string | undefined = devTravelOrigin,
): Promise<StoreAccess | undefined> {
  const pin = orderPaymentPin(payment);
  if (anchor && ordersWithoutRegistration(anchor, payment) && pin && Http) {
    return StoreAccess.open(store, {
      post: nativeEntrance(anchor),
      origin: anchor.origin,
      pin,
      board,
      wallet: () => testedWallet(pin.rpc),
      now: () => Math.floor(Date.now() / 1000),
    });
  }
  // Dev/demo gateway path: active ONLY when NU54_P09_DEV_ORIGIN is bound.
  // Production builds leave devTravelOrigin === '' and remain strictly fail-closed.
  const parsedDevOrigin = parseDevTravelOrigin(devOrigin);
  const devPost = devEntrance(parsedDevOrigin);
  if (!parsedDevOrigin || !devPost) return undefined;
  const devPin = pin ?? DEV_MENU_DISPLAY_PIN;
  return StoreAccess.open(store, {
    post: devPost,
    origin: parsedDevOrigin,
    pin: devPin,
    board,
    wallet: () => testedWallet(devPin.rpc),
    now: () => Math.floor(Date.now() / 1000),
    devMode: true,
  });
}
