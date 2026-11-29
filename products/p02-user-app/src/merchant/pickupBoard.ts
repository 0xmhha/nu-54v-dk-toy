import OwnerWallet from '../specs/NativeOwnerWallet.ts';
import Ble from '../specs/NativeRenterBle.ts';
import {orderClock, type BoardClock} from '../wallet/boardClock.ts';
import {OwnerSession} from '../wallet/ownerSession.ts';
import {OWNER_GATT} from '../wallet/ownerWire.ts';
import {decodeWalletStorage} from '../wallet/profile.ts';
import type {BoardLink, PickupBoard} from './customerEntrance.ts';

// The board this phone is registered with, reached over Bluetooth for one account proof per pickup QR or session. The board ends
// a session about two minutes after it starts, so each QR opens a new one; the last board that answered is tried
// first, and a scan finds it again when it does not answer.

async function scan(seconds = 6): Promise<string[]> {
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

/** `clock`: where the customer reads what to do about the board's clock; the order screens when not given. */
export const ownerPickupBoard: PickupBoard & {open(expected: string, clock?: BoardClock): Promise<BoardLink>} = {
  async open(expected, clock: BoardClock = orderClock) {
    if (!OwnerWallet) throw new Error('BOARD_NOT_FOUND');
    const local = decodeWalletStorage(await OwnerWallet.loadProfile());
    if (!local.enrollment) throw new Error('BOARD_NOT_FOUND');
    const enrollment = local.enrollment, native = OwnerWallet;
    // One search is one request of the customer. What an earlier request left to read is forgotten when the search
    // starts, not with every board it tries: another board near the phone must not wipe what was said about this one.
    const search: BoardClock = {...clock, begin: () => {}};
    clock.begin(search);
    // Nothing but the screen that asked holds the search and its session. When that screen is left, or the app goes to
    // the background, the session is closed and no further board is tried.
    let left = false, trying: OwnerSession | undefined;
    const release = clock.keep(() => { left = true; trying?.close(); });
    const tryHandle = async (handle: string): Promise<BoardLink | undefined> => {
      if (left) return undefined;
      const session = trying = new OwnerSession(Ble, native, enrollment, !!local.spendingBoard, search);
      try {
        await session.connect(handle);
        const status = await session.status();
        const {account} = await session.spendingStatus(status.generation);
        return {account, generation: String(status.generation), prove: challenge => session.proveAccount(account, challenge), close: () => session.close()};
      } catch {
        session.close();
        return undefined;
      }
    };
    try {
      // Another board's account is kept only to say which board is near; its session is closed at once.
      let other: string | undefined;
      const handles = lastHandle ? [lastHandle] : [];
      for (let round = 0; round < 2 && !left; round++) {
        for (const handle of handles) {
          const link = await tryHandle(handle);
          if (!link) continue;
          if (link.account === expected) { lastHandle = handle; return {...link, close: () => { release(); link.close(); }}; }
          other ??= link.account;
          link.close();
        }
        if (round === 0 && !left) handles.splice(0, handles.length, ...(await scan()).filter(handle => handle !== lastHandle));
      }
      // No board of this account answered; the first other one says which board is near.
      if (other && !left) {
        release();
        return {account: other, generation: '', prove: async () => { throw new Error('ACCOUNT_PROOF'); }, close: () => {}};
      }
      throw new Error('BOARD_NOT_FOUND');
    } catch (error) {
      release();
      throw error;
    }
  },
};
