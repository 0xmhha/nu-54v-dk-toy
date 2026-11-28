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

let shown: BoardClockNotice | undefined;
const watchers = new Set<() => void>();
export const boardClockNotice = () => shown;
export function sayBoardClock(notice?: BoardClockNotice) {
  if (notice === shown) return;
  shown = notice;
  for (const run of [...watchers]) run();
}
export function watchBoardClock(run: () => void) {
  watchers.add(run);
  return () => { watchers.delete(run); };
}

/** What a session needs to tell the time: the comparison with network time, and where to say what the customer must do. */
export type BoardClock = {agrees: () => Promise<ClockAgreement>; say: (notice?: BoardClockNotice) => void};
export const boardClock: BoardClock = {agrees: () => phoneClockAgrees(phoneClock.network), say: sayBoardClock};
