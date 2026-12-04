import OwnerWallet from '../specs/NativeOwnerWallet.ts';
import Ble from '../specs/NativeRenterBle.ts';
import {orderClock, type BoardClock, type BoardSessionOwner} from '../wallet/boardClock.ts';
import {boardLinkTurn} from '../wallet/boardLink.ts';
import {OwnerSession} from '../wallet/ownerSession.ts';
import {OWNER_GATT} from '../wallet/ownerWire.ts';
import {decodeWalletStorage} from '../wallet/profile.ts';
import type {BoardLink, PickupBoard} from './customerEntrance.ts';

// The board this phone is registered with, reached over Bluetooth for one account proof per pickup QR or session. The board ends
// a session about two minutes after it starts, so each QR opens a new one; the last board that answered is tried
// first, and a scan finds it again when it does not answer.

export async function scan(seconds = 6): Promise<string[]> {
  const found = new Set<string>();
  const receipt = Ble.onScan(json => {
    try {
      const value = JSON.parse(json);
      if (typeof value.address === 'string' && value.address.length <= 64) found.add(value.address);
    } catch {}
  });
  try {
    await Ble.scanOwner(OWNER_GATT.service, seconds);
  } finally {
    receipt.remove();
  }
  return [...found];
}

let lastHandle: string | undefined;

/**
 * `clock`: where the customer reads what to do about the board's clock; the order screens when not given. `owner`: the
 * screen that closes the search when it is left, when that is not the screen whose call this is (boardClock.ts).
 */
export const ownerPickupBoard: PickupBoard & {open(expected: string, clock?: BoardClock, owner?: BoardSessionOwner): Promise<BoardLink>} = {
  open(expected, clock: BoardClock = orderClock, owner?: BoardSessionOwner) {
    // Nothing else holds the search and its session, so it is kept from the first step of the call that asks for it
    // and for all its life: its side closes it when it goes away or the app goes to the background, and so does the
    // screen that asked, when its request does not outlive it. Once closed, no further board is tried.
    const held: Held = {left: false, taken: false, turn: boardLinkTurn(Ble)};
    const release = clock.keep(() => { held.left = true; held.trying?.close(); }, owner);
    return search(expected, clock, held, release).catch(error => {
      release();
      throw error;
    });
  },
};

/**
 * `left`: the search is over for good. `turn`: the last time the phone's link changed hands that the search knows of,
 * its own sessions' included; any other means that another request took the board (`taken`).
 */
type Held = {left: boolean; taken: boolean; turn: number; trying?: OwnerSession};
/** A request that came after the search has the board: the search ends, as when its screen is left. */
function lost(held: Held) {
  if (!held.left && boardLinkTurn(Ble) !== held.turn) held.left = held.taken = true;
  return held.left;
}
async function search(expected: string, clock: BoardClock, held: Held, release: () => void): Promise<BoardLink> {
  if (held.left) throw new Error('BOARD_NOT_FOUND');
  if (!OwnerWallet) throw new Error('BOARD_NOT_FOUND');
  const local = decodeWalletStorage(await OwnerWallet.loadProfile());
  if (!local.enrollment) throw new Error('BOARD_NOT_FOUND');
  const enrollment = local.enrollment, native = OwnerWallet;
  // One search is one request of the customer. What an earlier request left to read is forgotten when the search
  // starts, not with every board it tries: another board near the phone must not wipe what was said about this one.
  const request: BoardClock = {...clock, begin: () => {}, say: (notice, by) => clock.say(notice, by, request)};
  clock.begin(request);
  const tryHandle = async (handle: string): Promise<BoardLink | undefined> => {
    if (lost(held)) return undefined;
    const session = held.trying = new OwnerSession(Ble, native, enrollment, !!local.spendingBoard, request);
    try {
      await session.connect(handle);
      const status = await session.status();
      const {account} = await session.spendingStatus(status.generation);
      return {account, generation: String(status.generation), prove: challenge => session.proveAccount(account, challenge), close: () => session.close()};
    } catch {
      session.close();
      return undefined;
    } finally {
      // Where the link stands once this session has taken it. A board that does not answer, another customer's board
      // and a wrong key leave it there, and the next board is tried. A session of a later request moves it on.
      if (session.turn) held.turn = session.turn;
      lost(held);
    }
  };
  // Another board's account is kept only to say which board is near; its session is closed at once.
  let other: string | undefined;
  const handles = lastHandle ? [lastHandle] : [];
  for (let round = 0; round < 2 && !held.left; round++) {
    for (const handle of handles) {
      const link = await tryHandle(handle);
      if (!link) continue;
      if (link.account === expected) { lastHandle = handle; return {...link, close: () => { release(); link.close(); }}; }
      other ??= link.account;
      link.close();
    }
    if (round === 0 && !lost(held)) handles.splice(0, handles.length, ...(await scan()).filter(handle => handle !== lastHandle));
  }
  // No board of this account answered; the first other one says which board is near.
  if (other && !held.left) {
    release();
    return {account: other, generation: '', prove: async () => { throw new Error('ACCOUNT_PROOF'); }, close: () => {}};
  }
  // Said apart from a board that was not found: whoever asks for boards again by itself must not after this.
  throw new Error(held.taken ? 'BOARD_TAKEN' : 'BOARD_NOT_FOUND');
}
