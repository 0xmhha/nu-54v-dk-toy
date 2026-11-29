import {ownerPickupBoard} from '../src/merchant/pickupBoard';
import {boardClockSaid, claimBoardSessions, closeBoardSessions, closeOwnedBoardSessions, orderClock, phoneClock, walletClock, type BoardSessionOwner} from '../src/wallet/boardClock';
import {account, day, real, settle, shown, stops, world} from './fixtures/clockBoard';

// The board search behind the pickup QR, the store entry proof and the board pages' question about unfinished orders
// (merchant/pickupBoard.ts), with real sessions against the stand-in of the board. Nothing but the screen that asked
// holds such a search, and one search tries several boards.
let mockWorld: ReturnType<typeof world>;
jest.mock('../src/specs/NativeRenterBle.ts', () => ({__esModule: true, default: new Proxy({}, {
  get: (_target, key) => (mockWorld.ble as unknown as Record<string | symbol, unknown>)[key]})}));
jest.mock('../src/specs/NativeOwnerWallet.ts', () => ({__esModule: true, default: new Proxy({}, {
  get: (_target, key) => key === 'loadProfile' ? async () => '' : (mockWorld.native as unknown as Record<string | symbol, unknown>)[key]})}));
jest.mock('../src/wallet/profile.ts', () => ({decodeWalletStorage: () => ({enrollment: mockWorld.profile, spendingBoard: {device: mockWorld.profile.device}})}));

beforeEach(() => {
  jest.useFakeTimers({now: real * 1000});
  phoneClock.network = async () => Date.now();
});
afterEach(() => {
  jest.useRealTimers();
  for (const stop of stops.splice(0)) stop();
  closeBoardSessions('orders');
  closeBoardSessions('wallet');
  orderClock.begin({});
  walletClock.begin({});
  phoneClock.network = undefined;
});

test('what was said about this phone\'s board stays through the other boards the same search tries', async () => {
  // The permit has ended by the phone's time, and the board is too far behind to answer anything else. Two boards of
  // other customers advertise beside it, as in a store.
  mockWorld = world({lag: 1000, end: real - 500, near: ['mine', 'theirs', 'another'], strangers: ['theirs', 'another']});
  const earlier = {};
  orderClock.begin(earlier);
  orderClock.say('button', earlier);
  const mark = boardClockSaid('orders')!.serial;
  await expect(settle(ownerPickupBoard.open(account))).rejects.toThrow('BOARD_NOT_FOUND');
  // What a session of the search says belongs to the search, the request that began when it was asked for: a screen
  // that was up then shows it.
  expect(boardClockSaid('orders')!.began).toBeGreaterThan(mark);
  expect(mockWorld.b.connects).toBe(3);
  expect(mockWorld.heard()).toEqual([['clock:81']]); // the status request after it is one this board does not take
  expect(shown()).toBe('permit-ended');
  // The customer asks again: that is a new request, and it starts clean.
  mockWorld.b.near = [];
  mockWorld.b.away = true;
  await expect(settle(ownerPickupBoard.open(account))).rejects.toThrow('BOARD_NOT_FOUND');
  expect(shown()).toBeUndefined();
});

test('leaving the screen ends the search: its session is closed at once and no other board is tried', async () => {
  mockWorld = world({lag: 3 * day, near: ['mine', 'theirs'], strangers: ['theirs']});
  const searching = ownerPickupBoard.open(account);
  searching.catch(() => {});
  await jest.advanceTimersByTimeAsync(10_000);
  expect(shown()).toBe('button');
  const at = Date.now(), {connects} = mockWorld.b;
  closeBoardSessions('orders');
  await expect(settle(searching)).rejects.toThrow('BOARD_NOT_FOUND');
  expect(Date.now() - at).toBeLessThan(200);
  expect(shown()).toBeUndefined();
  // The other board that the scan had found is not tried.
  expect(mockWorld.b.connects).toBe(connects);
  const {disconnects} = mockWorld.b;
  // The wait for the button would have run out here; the abandoned search would have asked again and written what it found.
  await jest.advanceTimersByTimeAsync(120_000);
  expect(mockWorld.b.connects).toBe(connects);
  expect(mockWorld.b.disconnects).toBe(disconnects);
  expect(mockWorld.b.links).toHaveLength(1);
  expect(shown()).toBeUndefined();
});

test('a search of the wallet screens is theirs to close, not the order screens\'', async () => {
  mockWorld = world({lag: 3 * day, near: ['mine']});
  const searching = ownerPickupBoard.open(account, walletClock);
  searching.catch(() => {});
  await jest.advanceTimersByTimeAsync(10_000);
  closeBoardSessions('orders');
  await jest.advanceTimersByTimeAsync(1000);
  expect(mockWorld.b.radio).toBe(true);
  closeBoardSessions('wallet');
  await expect(settle(searching)).rejects.toThrow('BOARD_NOT_FOUND');
  expect(mockWorld.b.radio).toBe(false);
});

test('the link a search hands over is still only the screen\'s: leaving closes it, and closing it lets go', async () => {
  mockWorld = world({lag: 600, near: ['mine']});
  const link = await settle(ownerPickupBoard.open(account));
  expect(link.account).toBe(account);
  expect(mockWorld.b.radio).toBe(true);
  closeBoardSessions('orders');
  expect(mockWorld.b.radio).toBe(false);
  await expect(settle(link.prove(new Uint8Array(32)))).rejects.toThrow();
  // A link that was closed by whoever asked for it is no longer kept: leaving later closes nothing of the next search.
  mockWorld = world({lag: 600, near: ['mine']});
  const next = await settle(ownerPickupBoard.open(account));
  next.close();
  const {disconnects} = mockWorld.b;
  closeBoardSessions('orders');
  expect(mockWorld.b.disconnects).toBe(disconnects);
});

test('the screen whose call asked for a search closes that search, and not one that another call asked for', async () => {
  mockWorld = world({lag: 3 * day, near: ['mine']});
  const screen: BoardSessionOwner = new Set(), other: BoardSessionOwner = new Set();
  // As the pickup QR does: the search is asked for inside the screen's own call.
  const searching = claimBoardSessions(screen, () => ownerPickupBoard.open(account));
  searching.catch(() => {});
  await jest.advanceTimersByTimeAsync(10_000);
  expect(shown()).toBe('button');
  expect(screen.size).toBe(1);
  closeOwnedBoardSessions(other);
  await jest.advanceTimersByTimeAsync(1000);
  expect(mockWorld.b.radio).toBe(true);
  const at = Date.now();
  closeOwnedBoardSessions(screen);
  await expect(settle(searching)).rejects.toThrow('BOARD_NOT_FOUND');
  expect(Date.now() - at).toBeLessThan(200);
  expect(mockWorld.b.radio).toBe(false);
  expect(shown()).toBeUndefined();
  expect(screen.size).toBe(0);
});

test('a board page names itself as the one that closes the search it asked for', async () => {
  mockWorld = world({lag: 3 * day, near: ['mine']});
  const page: BoardSessionOwner = new Set();
  const searching = ownerPickupBoard.open(account, walletClock, page);
  searching.catch(() => {});
  await jest.advanceTimersByTimeAsync(10_000);
  expect(page.size).toBe(1);
  closeOwnedBoardSessions(page);
  await expect(settle(searching)).rejects.toThrow('BOARD_NOT_FOUND');
  expect(mockWorld.b.radio).toBe(false);
});

test('a search that found its board and was closed by whoever asked is no longer any screen\'s to close', async () => {
  mockWorld = world({lag: 600, near: ['mine']});
  const screen: BoardSessionOwner = new Set();
  const link = await settle(claimBoardSessions(screen, () => ownerPickupBoard.open(account)));
  expect(screen.size).toBe(1);
  link.close();
  expect(screen.size).toBe(0);
});
