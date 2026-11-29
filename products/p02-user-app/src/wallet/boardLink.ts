// The phone has one Bluetooth link to a board, and the session that connects last has it (ownerSession.ts). Each time
// the link goes to a session that did not hold it, a turn is counted. Whatever opens sessions one after another (a
// search of several boards, pickupBoard.ts) reads the count to learn that another request took the link, after which
// it must open nothing more. Kept apart from the session, so that it is the same count whatever stands in for one.
const turns = new WeakMap<object, number>();

/** The number of the last time the link of `ble` changed hands; 0 before any session took it. */
export const boardLinkTurn = (ble: object | null | undefined) => (ble && turns.get(ble)) || 0;

/** Counts the turn in which a session takes the link of `ble`, and returns its number. */
export function nextBoardLinkTurn(ble: object) {
  const turn = boardLinkTurn(ble) + 1;
  turns.set(ble, turn);
  return turn;
}
