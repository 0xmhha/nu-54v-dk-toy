import {sha256} from '@noble/hashes/sha256';
import {
  bigToBytes, bytesToBig, concat, encodeV2StreamFrame, fromBase64, hexToBytes, toBase64, V2Journal, V2Link, V2StreamDecoder, type V2Request,
} from '@nu54/protocol';
import type {Spec as Ble} from '../../src/specs/NativeRenterBle';
import type {Spec as Native} from '../../src/specs/NativeOwnerWallet';
import {boardClockSaid, orderClock, watchBoardClock, type BoardClock, type BoardClockNotice, type ClockAgreement} from '../../src/wallet/boardClock';
import {OwnerSession} from '../../src/wallet/ownerSession';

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
export const real = 1_800_000_000, day = 86_400;
export const device = 'd1'.repeat(32), pin = 'd2'.repeat(32), phoneKey = new Uint8Array(91).fill(3), owner = sha256(phoneKey), account = '0x' + 'a7'.repeat(20);
export const seconds = () => Math.floor(Date.now() / 1000);
const pause = (ms: number) => new Promise<void>(resolve => setTimeout(resolve, ms));
export const shown = () => boardClockSaid('orders')?.notice;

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
  /** The phone is an iPhone: its Bluetooth module reports a write the board refused, and a link that is gone, in its own words. */
  ios: boolean;
  /** Other boards near the phone, by the handle a scan gives. They are not this phone's: their TLS key is another. */
  strangers: string[];
  /** The handles a scan finds, how often the phone's Bluetooth was told to let go, and the handle it connected to last. */
  near: string[]; disconnects: number; handle: string;
  /** Seconds a scan for boards takes. */
  scan: number;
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

export const stops: (() => void)[] = [];
export function world(change: Partial<Board> = {}, verdict: ClockAgreement | (() => Promise<ClockAgreement>) = 'agrees', spending = true) {
  const b: Board = {lag: 0, offset: 4, end: real + 10 * day, days: 0, limit: 15, free: day, moved: 0, handshake: [1], takes: true, silent: false, deaf: false,
    bluetooth: 0, connects: 0, radio: false, letGo: 100, away: false, ios: false, strangers: [], near: [], disconnects: 0, handle: '', scan: 0, prompts: 0, results: [], links: [], ...change};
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
    // The spending wallet's status (0x7f): its account, no return address, limits, no PIN wait, no open order.
    if (message.command === 'manage' && body.length === 1 && body[0] === 0x7f)
      return {payload: concat(Uint8Array.of(0x7f, 0), hexToBytes(account), new Uint8Array(20), bigToBytes(30_000_000n, 8), bigToBytes(100_000_000n, 8), new Uint8Array(5), bigToBytes(100_000_000n, 8))};
    return undefined;
  };
  const scans = new Set<(raw: string) => void>();
  const ble = {
    onScan: (run: (raw: string) => void) => { scans.add(run); return {remove: () => { scans.delete(run); }}; },
    scanOwner: async () => { if (b.scan) await pause(b.scan * 1000); for (const address of b.near) for (const run of [...scans]) run(JSON.stringify({address, name: 'NU54DK'})); },
    connectOwner: async (handle: string) => {
      b.connects++;
      b.handle = handle;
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
      b.disconnects++;
      if (b.radio) releasedAt = Date.now() + b.letGo;
      b.radio = false;
      end();
    },
    onDisconnect: (run: () => void) => { lost.add(run); return {remove: () => { lost.delete(run); }}; },
    onFragment: (run: (chunk: string) => void) => { fragments.add(run); return {remove: () => { fragments.delete(run); }}; },
    // receive_bytes: with a session the bytes are its TLS input; without one, bytes that start none are refused.
    writeFragment: async (chunk: string) => {
      if (!b.radio) throw b.ios ? Object.assign(new Error('Board connection closed.'), {code: 'GATT_CLOSED'}) : Object.assign(new Error('link closed'), {code: 'DISCONNECTED'});
      const at = live, out: Uint8Array[] = [];
      if (!at) throw b.ios ? Object.assign(new Error('Bluetooth write failed.'), {code: 'GATT_WRITE'}) : Object.assign(new Error('status 3'), {code: 'WRITE_FAILED'});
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
    publicIdentity: async () => toBase64(phoneKey),
    randomBytes: async (size: number) => toBase64(new Uint8Array(size).fill(1 + ids++ % 250)),
    startTls: async () => {
      const began = Date.now(), epoch = new Uint8Array(16).fill(1 + b.links.length), journal = new V2Journal(16);
      const at: Link = {link: new V2Link('management', 'board', epoch, owner, journal), journal, decoder: new V2StreamDecoder(), began, clockOnly: false, routed: false, heard: []};
      await pause((b.handshake[b.links.length] ?? b.handshake.at(-1)!) * 1000);
      // bind_session: an ended certificate is refused; one that is not valid yet opens a session for the time only.
      if (b.deaf || window() === 'refused') return JSON.stringify({out: '', closed: true});
      // Another board answers the handshake with its own key, which is not the one this phone pinned.
      if (b.strangers.includes(b.handle)) return JSON.stringify({out: '', epoch: toBase64(epoch), peer: 'ee'.repeat(32)});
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
    b, session, said, asked, earliest, latest, ble, native, profile,
    /** A session of the app as it is built: with the comparison and the sentence of boardClock.ts. */
    built: () => new OwnerSession(ble, native, profile, true),
    /** Another session of the same phone, over the same Bluetooth module. */
    another: (clock: Partial<BoardClock> = {}, telling = true) => new OwnerSession(ble, native, profile, telling, {...orderClock, agrees: asked, ...clock}),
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
export async function settle<T>(work: Promise<T>): Promise<T> {
  let over = false;
  const watched = work.finally(() => { over = true; });
  watched.catch(() => {});
  while (!over) await jest.advanceTimersByTimeAsync(50);
  return watched;
}

