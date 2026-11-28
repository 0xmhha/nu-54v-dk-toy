import {sha256} from '@noble/hashes/sha256';
import {
  bigToBytes, bytesToBig, concat, encodeClock, encodeV2StreamFrame, fromBase64, hexToBytes, toBase64, V2Journal, V2Link, V2StreamDecoder, type V2Request,
} from '@nu54/protocol';
import type {Spec as Ble} from '../src/specs/NativeRenterBle';
import type {Spec as Native} from '../src/specs/NativeOwnerWallet';
import {
  boardClockAt, boardClockSaid, boardClockSentences, orderClock, phoneClock, phoneClockAgrees, walletClock, watchBoardClock, type BoardClockNotice, type ClockAgreement,
} from '../src/wallet/boardClock';
import {OwnerSession} from '../src/wallet/ownerSession';

// The phone's side of the board's clock command (packages/protocol/v2/transport.md, "The `clock` command").
//
// The board here is a stand-in that follows the firmware's text: nu54_install_clock_set (core/src/nu54_install.c),
// device_install_set_time (app/src/device_install.c) and frame, clock_request, clock_button and bind_session
// (app/src/device_pilot.c). Its transport is the shared one, so a late board refuses what the real one refuses.
//
// How a session ends is the firmware's too. The board ends one with reset_link (device_pilot.c): it drops its TLS
// state and keeps the Bluetooth connection, sends nothing, and disconnects nobody. What the phone can see of it is
// receive_bytes: bytes written without a session that do not start one are answered with "write not permitted".
// The phone's own Bluetooth is played as the native modules behave: `disconnect` returns at once, the link is let go a
// little later, and a connection asked for before that fails when the old link's end arrives (RenterBle.mm).
const real = 1_800_000_000, day = 86_400;
const device = 'd1'.repeat(32), pin = 'd2'.repeat(32), owner = sha256(new Uint8Array(91).fill(3));
const seconds = () => Math.floor(Date.now() / 1000);
const pause = (ms: number) => new Promise<void>(resolve => setTimeout(resolve, ms));
const shown = () => boardClockSaid('orders')?.notice;

type Told = {time: number; expires: number; session: number; received: number};
type Link = {link: V2Link; journal: V2Journal; decoder: V2StreamDecoder; began: number; clockOnly: boolean; routed: boolean; heard: V2Request[]};
type Board = {
  /** Seconds the board's earliest possible time is behind the calendar, and how far its latest one is above it. */
  lag: number; offset: number;
  /** The end of the operator's grant, and how often the phone's time opened a later day under it. */
  end: number; days: number;
  /** CONFIG_NU54_CLOCK_SESSION_SECONDS and CONFIG_NU54_CLOCK_FREE_SECONDS, and what the phone moved since the start. */
  limit: number; free: number; moved: number;
  /** Seconds each handshake takes, link by link; the last one repeats. */
  handshake: number[];
  /** Seconds Bluetooth takes to connect, how often it was asked to, and whether the phone holds a connection now. */
  bluetooth: number; connects: number; radio: boolean;
  /** Milliseconds the phone's Bluetooth needs to let go of a link after `disconnect` returned. */
  letGo: number;
  /** The board is out of reach: Bluetooth connects to nothing. */
  away: boolean;
  /** A board that takes the command: the spending profile, with this phone as its owner. */
  takes: boolean;
  /** It never answers the command and keeps the session. */
  silent: boolean;
  /** It takes no TLS session: the handshake ends, as without a live operator permit. */
  deaf: boolean;
  /** The period of the phone's certificate, by the board's time. */
  certificate?: [number, number];
  wait?: {told: Told; until: number; of: Link};
  prompts: number;
  /** The result of each answer to the command. */
  results: number[];
  links: Link[];
};

const stops: (() => void)[] = [];
function world(change: Partial<Board> = {}, verdict: ClockAgreement | (() => Promise<ClockAgreement>) = 'agrees', spending = true) {
  const b: Board = {lag: 0, offset: 4, end: real + 10 * day, days: 0, limit: 15, free: day, moved: 0, handshake: [1], takes: true, silent: false, deaf: false,
    bluetooth: 0, connects: 0, radio: false, letGo: 100, away: false, prompts: 0, results: [], links: [], ...change};
  const earliest = () => seconds() - b.lag, latest = () => earliest() + b.offset;
  const lost = new Set<() => void>(), fragments = new Set<(chunk: string) => void>();
  let live: Link | undefined, releasedAt = 0;
  /** reset_link: the session is over. The Bluetooth connection stays and the phone is told nothing. */
  const end = () => {
    if (b.wait?.of === live) b.wait = undefined;
    live = undefined;
  };
  // nu54_install_certificate_window, at the board's latest possible time.
  const window = () => !b.certificate ? 'current' : latest() >= b.certificate[1] ? 'refused' : b.certificate[0] <= latest() ? 'current' : 'early';
  // nu54_install_clock_set and device_install_set_time: 1 to 5, or -1 for a message that is not answered.
  const take = (told: Told, button: boolean) => {
    const time = told.time + Math.floor((Date.now() - told.received) / 1000), from = earliest();
    if (!time || told.expires <= time || told.expires - time > 95) return -1;
    if (told.session > b.limit) return 4;
    if (time >= b.end) return 3;
    const vouched = told.session + 5;
    if (time <= from + b.offset && (time <= from || time - from < 3)) {
      if (time < from && from - time > 5) return 2;
      const offset = (time > from ? time - from : 0) + vouched;
      if (b.offset < offset || b.offset - offset < 3) return 2;
      b.offset = offset;
      return 1;
    }
    const step = time - from;
    if (!button && (b.moved > b.free || step > b.free - b.moved)) return 5;
    if (Math.floor(time / day) > Math.floor(from / day)) b.days++;
    b.lag -= step;
    b.offset = vouched;
    if (!button) b.moved += step;
    return 1;
  };
  /** After the clock was looked at, the session goes on only with a certificate that is valid at the board's time. */
  const goesOn = (at: Link) => {
    if (window() !== 'current') return false;
    at.clockOnly = false;
    Object.assign(at.journal, {trustedTime: 0n}); // journal_follow_time: the latest possible time may have come down
    return true;
  };
  const answer = (at: Link, message: V2Request): {payload: Uint8Array; close?: boolean} | 'silent' | undefined => {
    const body = message.payload;
    if (b.wait) return undefined; // any message while the board waits for SW1 ends the session
    if (at.clockOnly && message.command !== 'clock') return undefined;
    if (message.command === 'clock') {
      if (!b.takes || body.length !== 9 || body[0] !== 0x81) return undefined;
      if (b.silent) return 'silent';
      const told: Told = {time: Number(bytesToBig(body.subarray(1))), expires: Number(message.expires), session: Math.ceil((Date.now() - at.began) / 1000), received: Date.now()};
      const result = take(told, false);
      if (result < 0) return undefined;
      b.results.push(result);
      if (result === 5) {
        const wait = {told, until: Date.now() + (told.expires - told.time) * 1000, of: at};
        b.wait = wait;
        b.prompts++;
        setTimeout(() => { if (b.wait === wait) end(); }, wait.until - Date.now());
      }
      const payload = concat(Uint8Array.of(0x81, result), bigToBytes(BigInt(earliest()), 8), bigToBytes(BigInt(latest()), 8), bigToBytes(BigInt(b.end), 8), bigToBytes(BigInt(b.days), 4));
      return {payload, close: result !== 5 && !goesOn(at)};
    }
    if (message.command === 'manage' && body.length === 1 && body[0] === 3)
      return {payload: concat(Uint8Array.of(3, 1, 0, 0, 0), bigToBytes(7n, 8), hexToBytes(device), owner)};
    return undefined;
  };
  const ble = {
    connectOwner: async () => {
      b.connects++;
      if (Date.now() < releasedAt) {
        // The end of the link before this one arrives now, and the native module takes it for this connection.
        await pause(releasedAt - Date.now());
        throw Object.assign(new Error('Board connection closed.'), {code: 'GATT_CLOSED'});
      }
      if (b.away) throw Object.assign(new Error('disconnected while connecting (status 133)'), {code: 'CONNECT_FAILED'});
      if (b.bluetooth) await pause(b.bluetooth * 1000);
      b.radio = true;
      return 247;
    },
    // The board sees a link that is gone and ends its session (disconnected, device_pilot.c).
    disconnect: async () => {
      if (b.radio) releasedAt = Date.now() + b.letGo;
      b.radio = false;
      end();
    },
    onDisconnect: (run: () => void) => { lost.add(run); return {remove: () => { lost.delete(run); }}; },
    onFragment: (run: (chunk: string) => void) => { fragments.add(run); return {remove: () => { fragments.delete(run); }}; },
    // receive_bytes: with a session the bytes are its TLS input; without one, bytes that start none are refused.
    writeFragment: async (chunk: string) => {
      if (!b.radio) throw Object.assign(new Error('link closed'), {code: 'DISCONNECTED'});
      const at = live, out: Uint8Array[] = [];
      if (!at) throw Object.assign(new Error('status 3'), {code: 'WRITE_FAILED'});
      let bytes = fromBase64(chunk);
      if (!at.routed) { at.routed = true; bytes = bytes.subarray(1); }
      at.decoder.feed(bytes, frame => {
        let got;
        try { got = at.link.receive(frame, BigInt(latest())); } catch { end(); return; }
        if (!got) return;
        at.heard.push(got.request);
        const reply = answer(at, got.request);
        if (reply === 'silent') return;
        if (reply) for (const part of at.link.send({command: 'reply', id: got.request.id, expires: got.request.expires, payload: reply.payload})) out.push(encodeV2StreamFrame(part));
        if (!reply || reply.close) end();
      });
      if (!out.length) return;
      const hear = [...fragments], notified = toBase64(concat(...out));
      setTimeout(() => { for (const run of hear) if (fragments.has(run)) run(notified); }, 0);
    },
  } as unknown as Ble;
  let ids = 0;
  // In place of TLS, as in the order-flow tests: both ends get the same epoch, and the bytes pass as they are.
  const native = {
    onTls: () => ({remove() {}}), stopTls: async () => {},
    randomBytes: async (size: number) => toBase64(new Uint8Array(size).fill(1 + ids++ % 250)),
    startTls: async () => {
      const began = Date.now(), epoch = new Uint8Array(16).fill(1 + b.links.length), journal = new V2Journal(16);
      const at: Link = {link: new V2Link('management', 'board', epoch, owner, journal), journal, decoder: new V2StreamDecoder(), began, clockOnly: false, routed: false, heard: []};
      await pause((b.handshake[b.links.length] ?? b.handshake.at(-1)!) * 1000);
      // bind_session: an ended certificate is refused; one that is not valid yet opens a session for the time only.
      if (b.deaf || window() === 'refused') return JSON.stringify({out: '', closed: true});
      at.clockOnly = window() === 'early';
      b.links.push(at);
      live = at;
      return JSON.stringify({out: '', epoch: toBase64(epoch), peer: pin});
    },
    sendTls: async (clear: string) => JSON.stringify({out: clear, clear: ''}),
    feedTls: async (chunk: string) => JSON.stringify({out: '', clear: chunk}),
  } as unknown as Native;
  // What stands at the order screens' place, each time it changes.
  const said: (BoardClockNotice | undefined)[] = [];
  stops.push(watchBoardClock(() => { if (said.at(-1) !== shown() || !said.length) said.push(shown()); }));
  const asked = jest.fn(typeof verdict === 'function' ? verdict : async () => verdict);
  const profile = {version: 2 as const, device, boardSPKI: pin, ca: 'MA==', certificateChain: ['MA==']};
  const session = new OwnerSession(ble, native, profile, spending, {...orderClock, agrees: asked});
  return {
    b, session, said, asked, earliest, latest,
    /** A session of the app as it is built: with the comparison and the sentence of boardClock.ts. */
    built: () => new OwnerSession(ble, native, profile, true),
    /** SW1: the message is taken as of its arrival (clock_button). */
    press() {
      const wait = b.wait;
      b.wait = undefined;
      if (!wait || live !== wait.of || Date.now() >= wait.until || take(wait.told, true) !== 1 || !goesOn(wait.of)) end();
    },
    /** SW2. */
    refuse() { b.wait = undefined; end(); },
    /** The board ends the session by itself. */
    end,
    /** The Bluetooth link is lost, and the phone is told. */
    drop() { b.radio = false; end(); for (const run of [...lost]) run(); },
    /** The messages each link heard, by command and first payload byte. */
    heard: () => b.links.map(at => at.heard.map(message => `${message.command}:${message.payload[0].toString(16)}`)),
    clocks: () => b.links.flatMap(at => at.heard).filter(message => message.command === 'clock'),
  };
}

/** Lets the time pass until `work` has ended, however it ended. */
async function settle<T>(work: Promise<T>): Promise<T> {
  let over = false;
  const watched = work.finally(() => { over = true; });
  watched.catch(() => {});
  while (!over) await jest.advanceTimersByTimeAsync(50);
  return watched;
}

beforeEach(() => { jest.useFakeTimers({now: real * 1000}); });
afterEach(() => {
  jest.useRealTimers();
  for (const stop of stops.splice(0)) stop();
  orderClock.begin({});
  walletClock.begin({});
  phoneClock.network = undefined;
});

describe('the time is sent once, first, and read after the handshake', () => {
  test('the first message of the session carries the time the phone read after the handshake, and 90 seconds to run', async () => {
    const w = world({lag: 3 * 3600, handshake: [4]});
    await settle(w.session.connect('board'));
    const [sent] = w.clocks();
    expect(w.heard()).toEqual([['clock:81']]);
    expect(sent.payload).toEqual(encodeClock(BigInt(real + 4)));
    expect(sent.expires).toBe(BigInt(real + 4 + 90));
    // Result 1: the board is at the phone's time, and the interval is the phone's: the session's age and 5 seconds.
    expect(w.earliest()).toBe(seconds());
    expect(w.latest() - w.earliest()).toBe(4 + 5);
    expect(w.session.timeTold).toBe(true);
    expect(w.said).toEqual([]);
  });

  test('a board that was off for hours answers its owner again once it was told the time', async () => {
    // Before this command, and without it: the board ends the session at its first request (210 seconds is the most).
    const without = world({lag: 3 * 3600}, 'unknown');
    await settle(without.session.connect('board'));
    await expect(settle(without.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
    const w = world({lag: 3 * 3600});
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81', 'manage:3']]);
  });

  test('it is never sent again later in the session', async () => {
    const w = world({lag: 600});
    await settle(w.session.connect('board'));
    for (let n = 0; n < 5; n++) await settle(w.session.status());
    await jest.advanceTimersByTimeAsync(30_000);
    await settle(w.session.status());
    expect(w.clocks()).toHaveLength(1);
    expect(w.heard()[0][0]).toBe('clock:81');
  });

  test('a session that is already older than any board accepts does not send it', async () => {
    const w = world({}, () => new Promise(resolve => setTimeout(() => resolve('agrees'), 70_000)));
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.clocks()).toHaveLength(0);
  });
});

describe('the phone does not send what it must not', () => {
  test('nothing is sent while the phone cannot compare its clock with network time', async () => {
    const w = world({}, 'unknown');
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['manage:3']]);
    expect(w.said).toEqual([]);
    expect(w.session.timeTold).toBe(false);
  });

  test('a failing comparison counts as one that cannot tell', async () => {
    const w = world({}, async () => { throw new Error('offline'); });
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.clocks()).toHaveLength(0);
  });

  test('a phone whose clock differs from network time sends nothing and says so, and the session goes on', async () => {
    const w = world({}, 'differs');
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.clocks()).toHaveLength(0);
    expect(w.said).toEqual(['phone-clock']);
  });

  test('a session that is not the registered owner\'s of a spending board never asks and never sends', async () => {
    // Registration, recovery, and every board this phone does not hold as its spending wallet.
    const w = world({}, 'agrees', false);
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.asked).not.toHaveBeenCalled();
    expect(w.heard()).toEqual([['manage:3']]);
    expect(w.said).toEqual([]);
  });

  test('this build has no source of network time, so by itself it tells no board the time', async () => {
    expect(phoneClock.network).toBeUndefined();
    const w = world(), session = w.built();
    await settle(session.connect('board'));
    expect((await settle(session.status())).state).toBe('active');
    expect(w.clocks()).toHaveLength(0);
  });
});

describe('result 2: not ahead', () => {
  test.each([
    ['the board is at the phone\'s time', 0, 5],
    ['the phone is less than 3 seconds ahead of the board', 2, 8],
    ['the phone is behind the board', -30, 5],
  ])('%s: nothing moves, the phone does not send again, and the session goes on', async (_, lag, offset) => {
    const w = world({lag, offset, handshake: [0]});
    const before = w.earliest();
    await settle(w.session.connect('board'));
    expect(w.b.results.at(-1)).toBe(2);
    expect(w.earliest() - seconds()).toBe(before - real);
    expect(w.session.timeTold).toBe(true);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81', 'manage:3']]);
    expect(shown()).toBeUndefined();
  });

  test('a time that is not ahead still brings a wide interval down, which is result 1', async () => {
    const w = world({lag: 0, offset: 60});
    await settle(w.session.connect('board'));
    expect(w.b.results.at(-1)).toBe(1);
    expect(w.earliest()).toBe(seconds());
    expect(w.latest() - w.earliest()).toBe(1 + 5); // the session's age and the phone's 5 seconds
    expect((await settle(w.session.status())).state).toBe('active');
  });
});

describe('result 3: the time is at or after the end of the permit', () => {
  test('the customer reads that the permit has ended, nothing moves, and the session goes on', async () => {
    const w = world({lag: 100, end: real - 50});
    await settle(w.session.connect('board'));
    expect(w.b.results.at(-1)).toBe(3);
    expect(w.earliest()).toBe(seconds() - 100);
    expect(w.said).toEqual(['permit-ended']);
    expect(w.session.timeTold).toBe(false);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81', 'manage:3']]);
    // The sentence is for the customer to read: it stays when the session is closed, until the next one begins.
    w.session.close();
    expect(shown()).toBe('permit-ended');
    await settle(world({}, 'unknown').session.connect('board'));
    expect(shown()).toBeUndefined();
  });
});

describe('result 4: too late in the session', () => {
  test('one new session is opened and the time is sent first there', async () => {
    const w = world({lag: 600, limit: 3, handshake: [5, 1]});
    await settle(w.session.connect('board'));
    expect(w.heard()).toEqual([['clock:81'], ['clock:81']]);
    expect(w.earliest()).toBe(seconds());
    expect(w.session.timeTold).toBe(true);
    expect((await settle(w.session.status())).state).toBe('active');
  });

  test('a second one is the board\'s matter: no third session, and the operation is tried as before', async () => {
    const w = world({lag: 100, limit: 3, handshake: [5]});
    await settle(w.session.connect('board'));
    expect(w.heard()).toEqual([['clock:81'], ['clock:81']]);
    expect(w.earliest()).toBe(seconds() - 100);
    expect(w.session.timeTold).toBe(false);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.said).toEqual([]);
  });
});

describe('result 5: the board waits for its button', () => {
  test('the customer is asked to press, nothing is sent while the board waits, and a new session confirms the time', async () => {
    const w = world({lag: 3 * day});
    const connecting = w.session.connect('board');
    await jest.advanceTimersByTimeAsync(10_000);
    expect(w.said).toEqual(['button']);
    expect(w.b.prompts).toBe(1);
    w.press();
    expect(w.earliest()).toBe(seconds());
    // The board says nothing of the press. The phone keeps still until the request has run out by its own word.
    await jest.advanceTimersByTimeAsync(60_000);
    expect(w.heard()).toEqual([['clock:81']]);
    await settle(connecting);
    expect(w.heard()).toEqual([['clock:81'], ['clock:81']]);
    expect(w.b.results.at(-1)).toBe(2);
    expect(w.session.timeTold).toBe(true);
    expect(w.said).toEqual(['button', undefined]);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.b.prompts).toBe(1);
  });

  test('without the press the board ends its wait, the phone asks once more and then says the button did not come', async () => {
    const w = world({lag: 3 * day});
    await settle(w.session.connect('board'));
    // The second answer is 5 again. The board waits again, so the session that goes on is a third one, without the time.
    expect(w.heard()).toEqual([['clock:81'], ['clock:81'], []]);
    expect(w.said).toEqual(['button', 'button-missed']);
    expect(w.earliest()).toBe(seconds() - 3 * day);
    // The operation is tried as before this command existed. On a board this late it ends as it did then.
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
  });

  test('a board that asks for its button for every move still serves the session when the button never comes', async () => {
    const w = world({lag: 30, free: 0});
    await settle(w.session.connect('board'));
    expect(w.said).toEqual(['button', 'button-missed']);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81'], ['clock:81'], ['manage:3']]);
  });

  test('SW2 ends the board\'s wait without a word, so the phone waits the request out and then says the button did not come', async () => {
    const w = world({lag: 30, free: 0});
    const connecting = w.session.connect('board');
    await jest.advanceTimersByTimeAsync(5000);
    w.refuse();
    // The board ended its session; its Bluetooth link stays, and nothing tells the phone. It must not write to find out.
    await jest.advanceTimersByTimeAsync(60_000);
    expect(w.heard()).toEqual([['clock:81']]);
    expect(shown()).toBe('button');
    await settle(connecting);
    expect(seconds() - real).toBeGreaterThan(90);
    expect(w.said).toEqual(['button', 'button-missed']);
    expect((await settle(w.session.status())).state).toBe('active');
  });

  test('a Bluetooth link that is lost during the wait is seen, and the phone asks again at once', async () => {
    const w = world({lag: 30, free: 0});
    const connecting = w.session.connect('board');
    await jest.advanceTimersByTimeAsync(5000);
    w.drop();
    await settle(connecting);
    expect(seconds() - real).toBeLessThan(15);
    expect(w.heard()).toEqual([['clock:81'], ['clock:81'], []]);
    expect(w.said).toEqual(['button', 'button-missed']);
  });

  test('closing the session during the wait ends it, opens no other, and takes the sentence back', async () => {
    const w = world({lag: 3 * day});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    expect(shown()).toBe('button');
    // As when the app leaves the foreground while the customer walks to the board.
    w.session.close();
    expect(shown()).toBeUndefined();
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.links).toHaveLength(1);
    expect(w.b.wait).toBeUndefined();
    expect(w.said).toEqual(['button', undefined]);
  });

  test('closing the session while the next link is still connecting gives that link back and opens no session', async () => {
    const w = world({lag: 3 * day, bluetooth: 3});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    w.drop();
    await jest.advanceTimersByTimeAsync(1500);
    expect(w.b.connects).toBe(2);
    w.session.close();
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.links).toHaveLength(1);
    expect(w.b.radio).toBe(false);
    expect(shown()).toBeUndefined();
  });

  test('when no session can be opened after the wait, the sentence is gone and the failure is not that of a missing permit', async () => {
    const w = world({lag: 3 * day});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    expect(shown()).toBe('button');
    w.b.deaf = true;
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(shown()).toBeUndefined();
    expect(w.said).toEqual(['button', undefined]);
    // WalletHome reads `reached === 'bluetooth'` as "the operator's permit is missing". This board had answered.
    expect(w.session.reached).toBe('board');
  });

  test('a board that takes no session at the first try still reads as one without a permit', async () => {
    const w = world({deaf: true});
    await expect(settle(w.session.connect('board'))).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.session.reached).toBe('bluetooth');
  });
});

describe('a session the board ends, which the phone sees only at its next write or by silence', () => {
  test('without an answer: a board that does not take the command gets a session without it, after 6 seconds of silence', async () => {
    const w = world({takes: false});
    await settle(w.session.connect('board'));
    expect(seconds() - real).toBeGreaterThanOrEqual(6);
    expect(seconds() - real).toBeLessThan(10);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81'], ['manage:3']]);
    expect(w.said).toEqual([]);
  });

  test('without an answer: a phone more than 90 seconds behind the board is cut off and goes on without the time', async () => {
    const w = world({lag: -200});
    await settle(w.session.connect('board'));
    expect(w.heard()).toEqual([[], []]);
    expect(w.b.links).toHaveLength(2);
    expect(w.said).toEqual([]);
    // The session is there for the operation. Its 90-second request has ended by this board's time, as it had before.
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
  });

  test('a board that neither answers nor ends the session is left after 6 seconds', async () => {
    const w = world({silent: true});
    await settle(w.session.connect('board'));
    expect(seconds() - real).toBeLessThan(10);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81'], ['manage:3']]);
  });

  test('after the answer: the board ended the session for a certificate not valid yet, the first request is refused, and one new session takes it', async () => {
    // Issued two seconds after the board's latest possible time: the session may tell the time and nothing else.
    const w = world({lag: 0, offset: 1, certificate: [real + 2, real + day], handshake: [0, 2]});
    await settle(w.session.connect('board'));
    // The board answered and ended its session. Its Bluetooth link is up and it said nothing more: the phone knows nothing yet.
    expect(w.heard()).toEqual([['clock:81']]);
    expect(w.b.radio).toBe(true);
    expect((await settle(w.session.status())).state).toBe('active');
    // The request reached no session the first time. The new one was told the time first, then asked the same.
    expect(w.heard()).toEqual([['clock:81'], ['clock:81', 'manage:3']]);
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.b.links).toHaveLength(2);
  });

  test('after the answer, twice: one new session and no more, and the request fails as it does without a session', async () => {
    const w = world({lag: 0, offset: 1, certificate: [real + 1000, real + day], handshake: [0]});
    await settle(w.session.connect('board'));
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.heard()).toEqual([['clock:81'], ['clock:81']]);
    await expect(settle(w.session.status())).rejects.toThrow();
    expect(w.b.links).toHaveLength(2);
  });

  test('only the first request after the answer is asked again: a session that ends later stays ended', async () => {
    const w = world({lag: 600});
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    w.end();
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.links).toHaveLength(1);
  });

  test('a first request that fails with a lost link, not a refusal, is not asked again: the board may have had it', async () => {
    const w = world({lag: 600});
    await settle(w.session.connect('board'));
    w.b.radio = false;
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.links).toHaveLength(1);
    expect(w.b.connects).toBe(1);
  });

  test('a session that told no time is not opened again when its first request is refused', async () => {
    const w = world({}, 'unknown');
    await settle(w.session.connect('board'));
    w.end();
    await expect(settle(w.session.status())).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.links).toHaveLength(1);
  });

  test('a certificate issued while the board was off opens the session once the board has the time', async () => {
    const w = world({lag: 2 * 3600, certificate: [real - 3600, real + day]});
    await settle(w.session.connect('board'));
    expect((await settle(w.session.status())).state).toBe('active');
    expect(w.heard()).toEqual([['clock:81', 'manage:3']]);
  });
});

describe('connecting to the same board again', () => {
  test('the phone waits for its Bluetooth to let go of the old link before it asks for the next', async () => {
    const w = world({lag: 600, limit: 3, handshake: [5, 1], letGo: 400});
    await settle(w.session.connect('board'));
    expect(w.b.connects).toBe(2);
    expect(w.heard()).toEqual([['clock:81'], ['clock:81']]);
    expect((await settle(w.session.status())).state).toBe('active');
  });

  test('a first try that meets the end of the old link is made once more', async () => {
    const w = world({lag: 600, limit: 3, handshake: [5, 1], letGo: 900});
    await settle(w.session.connect('board'));
    expect(w.b.connects).toBe(3);
    expect(w.heard()).toEqual([['clock:81'], ['clock:81']]);
    expect((await settle(w.session.status())).state).toBe('active');
  });

  test('and only once more: a board that went away fails the connection after two tries, not as a missing permit', async () => {
    const w = world({lag: 3 * day});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    w.b.away = true;
    await expect(settle(connecting)).rejects.toThrow('status 133');
    expect(w.b.connects).toBe(3);
    expect(w.session.reached).toBe('board');
    expect(shown()).toBeUndefined();
  });

  test('a link that Bluetooth opened and the board then refused is not asked for a second time', async () => {
    const w = world({lag: 3 * day});
    const connecting = w.session.connect('board');
    connecting.catch(() => {});
    await jest.advanceTimersByTimeAsync(10_000);
    w.b.deaf = true;
    await expect(settle(connecting)).rejects.toThrow('OWNER_DISCONNECTED');
    expect(w.b.connects).toBe(2);
  });
});

describe('the comparison with network time', () => {
  const at = (network: number, took = 0) => {
    let now = real * 1000;
    return phoneClockAgrees(async () => { now += took; return network; }, 4000, () => now);
  };
  test('within 5 seconds the phone\'s clock agrees', async () => {
    for (const off of [0, 5000, -5000, 1234]) expect(await at(real * 1000 + off)).toBe('agrees');
  });
  test('more than 5 seconds ahead or behind it differs', async () => {
    for (const off of [5001, -5001, 60_000, -3 * day * 1000]) expect(await at(real * 1000 + off)).toBe('differs');
    expect(await at(real * 1000 + 9000, 3000)).toBe('differs');
  });
  test('an answer that took too long to say which, a silent source and no source cannot tell', async () => {
    expect(await at(real * 1000 - 4000, 3000)).toBe('unknown');
    expect(await at(real * 1000 + 6000, 3000)).toBe('unknown');
    expect(await at(real * 1000 + 4000, 3000)).toBe('agrees');
    expect(await at(Number.NaN)).toBe('unknown');
    expect(await phoneClockAgrees(undefined)).toBe('unknown');
    expect(await phoneClockAgrees(async () => { throw new Error('offline'); })).toBe('unknown');
    const waiting = phoneClockAgrees(() => new Promise(() => {}), 4000);
    await jest.advanceTimersByTimeAsync(4000);
    expect(await waiting).toBe('unknown');
  });
  test('a source bound to the build is the one a session asks', async () => {
    phoneClock.network = async () => Date.now() + 9000;
    const w = world();
    await settle(w.built().connect('board'));
    expect(w.clocks()).toHaveLength(0);
    expect(shown()).toBe('phone-clock');
    phoneClock.network = async () => Date.now() + 1000;
    const next = world({lag: 600});
    await settle(next.built().connect('board'));
    expect(next.clocks()).toHaveLength(1);
    expect(shown()).toBeUndefined();
  });
});

describe('what the customer reads', () => {
  test('each sentence is one Korean sentence without a code, a number of a command or a result', () => {
    for (const sentence of Object.values(boardClockSentences)) {
      expect(sentence).toMatch(/[가-힣]/);
      expect(sentence.match(/[.!?]/g)).toHaveLength(1);
      expect(sentence).not.toMatch(/0x|[A-Z_]{4,}|clock|result|[0-9]{2}/i);
    }
  });

  test('a sentence belongs to the session it is about and to the side that session was opened on', () => {
    const orders = boardClockAt('orders'), wallet = boardClockAt('wallet'), first = {}, second = {};
    orders.say('button', first);
    expect(boardClockSaid('orders')).toMatchObject({notice: 'button', by: first});
    expect(boardClockSaid('wallet')).toBeUndefined();
    // Another session takes nothing back that it did not say; the one that said it does.
    orders.say(undefined, second);
    expect(boardClockSaid('orders')?.notice).toBe('button');
    orders.say(undefined, first);
    expect(boardClockSaid('orders')).toBeUndefined();
    // A session that begins forgets what an earlier one left at its own side, and only there.
    orders.say('permit-ended', first);
    wallet.say('phone-clock', first);
    wallet.begin(second);
    expect(boardClockSaid('wallet')).toBeUndefined();
    expect(boardClockSaid('orders')?.notice).toBe('permit-ended');
    orders.begin(second);
    expect(boardClockSaid('orders')).toBeUndefined();
  });

  test('a session that names no place speaks at the order screens, and one of the wallet screens speaks there', async () => {
    phoneClock.network = async () => Date.now() + 9000;
    const w = world();
    await settle(w.built().connect('board'));
    expect(boardClockSaid('orders')?.notice).toBe('phone-clock');
    expect(boardClockSaid('wallet')).toBeUndefined();
    orderClock.begin({});
    const session = w.session as unknown as {ble: Ble; native: Native; profile: ConstructorParameters<typeof OwnerSession>[2]};
    await settle(new OwnerSession(session.ble, session.native, session.profile, true, walletClock).connect('board'));
    expect(boardClockSaid('wallet')?.notice).toBe('phone-clock');
    expect(boardClockSaid('orders')).toBeUndefined();
  });
});
