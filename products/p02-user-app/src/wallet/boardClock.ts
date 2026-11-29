// The owner's phone tells its spending board the time (packages/protocol/v2/transport.md, "The `clock` command").
// A session does the telling (ownerSession.ts). Here is what lies outside a session: whether this phone's clock may
// be told at all, and what the customer reads when the board's clock could not be set without them.

/** Network time in milliseconds since the epoch, read now. Rejects, or never settles, when it cannot be read. */
export type NetworkTime = () => Promise<number>;

/**
 * Where this build reads network time. Unset until a release binds an approved source. Until then the phone cannot
 * tell whether its clock is right, and so it tells no board the time: a clock that is ahead takes the board with it,
 * and the board does not come back.
 */
export const phoneClock: {network?: NetworkTime} = {};

export type ClockAgreement = 'agrees' | 'differs' | 'unknown';
/** How far the phone's clock may be from network time, in milliseconds. */
const allowance = 5000;

/**
 * Compares the phone's clock with network time. `agrees`: within 5 seconds. `differs`: certainly more than that.
 * `unknown`: no source, no answer within `patience` milliseconds, or an answer that took too long to say which.
 */
export async function phoneClockAgrees(read: NetworkTime | undefined, patience = 4000, now: () => number = Date.now): Promise<ClockAgreement> {
  if (!read) return 'unknown';
  const before = now();
  let network: number;
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    network = await Promise.race([read(), new Promise<never>((_, reject) => { timer = setTimeout(() => reject(new Error('NETWORK_TIME')), patience); })]);
  } catch {
    return 'unknown';
  } finally {
    clearTimeout(timer);
  }
  const after = now();
  if (!Number.isFinite(network) || network <= 0 || after < before) return 'unknown';
  // The reading belongs to some moment between `before` and `after` on the phone's clock.
  if (Math.abs(network - before) <= allowance && Math.abs(network - after) <= allowance) return 'agrees';
  if (network - after > allowance || before - network > allowance) return 'differs';
  return 'unknown';
}

/**
 * What the customer must do before the board's clock can be set, or why it was not set:
 *   button         the board waits for SW1 (it was off for longer than the phone may make up for by itself)
 *   button-missed  SW1 did not come while the board waited
 *   phone-clock    the phone's own clock differs from network time
 *   permit-ended   the operator's permit has ended by the phone's time
 */
export type BoardClockNotice = 'button' | 'button-missed' | 'phone-clock' | 'permit-ended';

/** One sentence each, shown where the board operation is shown (BoardClockNotice.tsx). */
export const boardClockSentences: Record<BoardClockNotice, string> = {
  button: '보드를 오래 꺼 두어 보드의 시간이 맞지 않으니, 보드의 SW1 버튼을 짧게 한 번 누르고 잠시 기다려 주세요.',
  'button-missed': '보드의 SW1 버튼이 제때 눌리지 않아 보드의 시간을 맞추지 못했으니, 처음부터 다시 시도해 주세요.',
  'phone-clock': '휴대전화의 날짜와 시간이 맞지 않으니, 휴대전화 설정에서 날짜와 시간을 자동으로 맞춘 뒤 다시 시도해 주세요.',
  'permit-ended': '이 보드의 운영자 허가 기간이 끝났으니, 운영자에게 새 허가를 받아 주세요.',
};

/**
 * Where a board session is opened and its sentence is read. The order screens and the wallet screens stay mounted side
 * by side, so each has its own: a sentence is about the request made on that side, and is never shown on the other.
 */
export type BoardClockPlace = 'orders' | 'wallet';
/**
 * A sentence, the session it is about, its number among everything said or begun, and the number at which the
 * customer's request it belongs to began.
 */
export type BoardClockSaid = {notice: BoardClockNotice; by: object; serial: number; began: number};

const said = new Map<BoardClockPlace, BoardClockSaid>();
const watchers = new Set<() => void>();
/** When each request began: a session, or the search that tries several boards in sessions of its own. */
const requests = new WeakMap<object, number>();
let serial = 0;
function put(place: BoardClockPlace, next?: BoardClockSaid) {
  if (next) said.set(place, next); else if (!said.delete(place)) return;
  for (const run of [...watchers]) run();
}
/** What stands at a place now. */
export const boardClockSaid = (place: BoardClockPlace) => said.get(place);
export function watchBoardClock(run: () => void) {
  watchers.add(run);
  return () => { watchers.delete(run); };
}

// A screen shows what a request that began while it was up has to say, and nothing else: not what was said before it
// came up, and not what a request made on another screen of the same side says later. A screen that is only drawn
// anew, without having been left, goes on. Screens close no session by coming and going: within one side they follow
// one another in the middle of a request (the store page, then the payment), and the request goes on.
const visits = new Map<string, {since: number; left: boolean}>();
const screen = (place: BoardClockPlace, host: string) => `${place}/${host}`;
/** The number after which a request must have begun for screen `host` to show it: that of its visit, or of now. */
export function boardClockVisit(place: BoardClockPlace, host: string) {
  const open = visits.get(screen(place, host));
  return open && !open.left ? open.since : serial;
}
export function stayBoardClock(place: BoardClockPlace, host: string, since: number) {
  const open = visits.get(screen(place, host));
  if (open?.since === since) open.left = false; else visits.set(screen(place, host), {since, left: false});
}
export function leaveBoardClock(place: BoardClockPlace, host: string) {
  const open = visits.get(screen(place, host));
  if (open) open.left = true;
}

// Who closes a board session that is still busy when the customer is gone. A session says how to close it (`keep`)
// for as long as it is busy with the board's clock, which can take a minute and a half, and a search that nothing
// else holds (pickupBoard.ts) for all its life. Two kinds of owner close what was kept:
//   - the root of a side (CustomerOrders, WalletHome), when it goes away or the app goes to the background: all of
//     that side (closeBoardSessions);
//   - a screen whose request does not outlive it (the pickup QR, a board page, the device page), when it is left:
//     only the sessions its own calls started (BoardSessionOwner, claimBoardSessions).
const sessions = new Map<BoardClockPlace, Set<() => void>>();
/** The sessions one screen started and still has to close; `left` once the screen is gone and can start no more. */
export type BoardSessionOwner = Set<() => void> & {left?: boolean};
let claimant: BoardSessionOwner | undefined;
/**
 * Runs `run`; the sessions it starts before it first waits for anything are `owner`'s to close. A session is started
 * in the same step as the call that asks for it, so no session of anyone else can fall to `owner`.
 */
export function claimBoardSessions<T>(owner: BoardSessionOwner, run: () => T): T {
  const before = claimant;
  claimant = owner;
  try {
    return run();
  } finally {
    claimant = before;
  }
}
/**
 * The screen is left: closes the sessions `owner` started that are still kept. What starts in its name after this, as
 * a request that had waited its turn, is closed in the moment it is kept.
 */
export function closeOwnedBoardSessions(owner: BoardSessionOwner) {
  owner.left = true;
  for (const close of [...owner]) close();
}
/** Closes every session kept at a place. */
export function closeBoardSessions(place: BoardClockPlace) {
  for (const close of [...(sessions.get(place) ?? [])]) close();
}

/**
 * What a session needs to tell the time: the comparison with network time, and where the customer reads what to do.
 *   begin  a request of the customer that tells the time starts at this place: what an earlier one left is forgotten
 *   reach  a session of such a request has reached its board (the pinned handshake is done): what an earlier session
 *          said about that board is forgotten, and this one says what it finds
 *   say    what the customer reads about session `by`, which belongs to `request` (itself, when not given); without
 *          a notice, only what `by` itself said is taken back
 *   keep   how to close the session while it is kept; `owner` is the screen that has to, when it is not the screen
 *          whose call is running (claimBoardSessions). Returns how to let go of it
 */
export type BoardClock = {
  place: BoardClockPlace;
  agrees: () => Promise<ClockAgreement>;
  begin: (by: object) => void;
  reach: (by: object) => void;
  say: (notice: BoardClockNotice | undefined, by: object, request?: object) => void;
  keep: (close: () => void, owner?: BoardSessionOwner) => () => void;
};
export function boardClockAt(place: BoardClockPlace): BoardClock {
  return {
    place,
    agrees: () => phoneClockAgrees(phoneClock.network),
    begin: by => {
      requests.set(by, ++serial);
      put(place);
    },
    reach: () => put(place),
    say: (notice, by, request = by) => {
      if (notice) put(place, {notice, by, serial: ++serial, began: requests.get(request) ?? 0});
      else if (said.get(place)?.by === by) put(place);
    },
    keep: (close, owner = claimant) => {
      if (owner?.left) {
        close();
        return () => {};
      }
      const release = () => { sessions.get(place)?.delete(shut); owner?.delete(shut); };
      const shut = () => { release(); close(); };
      if (!sessions.has(place)) sessions.set(place, new Set());
      sessions.get(place)!.add(shut);
      owner?.add(shut);
      return release;
    },
  };
}
/** The order screens. A session that names no place is one of theirs (ownerSession.ts). */
export const orderClock = boardClockAt('orders');
/** The wallet screens: the board pages and the device page. */
export const walletClock = boardClockAt('wallet');
