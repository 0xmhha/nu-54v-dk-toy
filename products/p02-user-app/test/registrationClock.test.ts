/// <reference types="node" />
// The phone's time sent during its registration (owner decision 2026-12-02, firmware feat/board-held-enrollment
// 0f37830f): begin, then CLOCK in the same session, then the proof. The board answers `button` (5) and applies the
// time when the registration completes; any other answer leaves the registration to go on without the time.
import {p256} from '@noble/curves/p256';
import {sha256} from '@noble/hashes/sha256';
import {bigToBytes, bytesToBig, concat, encodeV2StreamFrame, fromBase64, hexToBytes, toBase64, V2Journal, V2Link, V2StreamDecoder} from '@nu54/protocol';
import type {Spec as Ble} from '../src/specs/NativeRenterBle';
import type {Spec as Native} from '../src/specs/NativeOwnerWallet';
import {OwnerSession} from '../src/wallet/ownerSession';
import {spkiPrefix} from '../src/wallet/ownerWire';

const secret = new Uint8Array(32).fill(3);
const key = concat(spkiPrefix, p256.getPublicKey(secret, false));
const owner = sha256(key);
const device = 'd1'.repeat(32), pin = 'd2'.repeat(32);
const status = (state: number, generation: bigint, who: Uint8Array = new Uint8Array(32)) =>
  concat(Uint8Array.of(3, state, 2, 1, 0), bigToBytes(generation, 8), hexToBytes(device), who);

/**
 * A board that registers this phone; `clockResult` is its answer to CLOCK. It echoes the progress offer (0x76) unless
 * `noProgress` (a board that ends the session on it), and tells the proof's SW1 with one APPROVAL_PROGRESS when it was
 * offered.
 */
function harness(clockResult: number, existingOwner = false, options: {silentSw1?: boolean; pinSteps?: [number, number][]} = {}) {
  const epoch = new Uint8Array(16).fill(7);
  const board = new V2Link('management', 'board', epoch, owner, new V2Journal(16));
  const decoder = new V2StreamDecoder();
  const seen: {command: string; payload: Uint8Array; expires: bigint; at: bigint}[] = [];
  let challenge: Uint8Array = new Uint8Array(), active = existingOwner, next = 0;
  const ble = {connectOwner: async () => 247, disconnect: async () => {}, onDisconnect: () => ({remove() {}}), onFragment: () => ({remove() {}}),
    writeFragment: async () => {}} as unknown as Ble;
  const native = {
    onTls: () => ({remove() {}}), stopTls: async () => {}, publicIdentity: async () => toBase64(key),
    startTls: async () => JSON.stringify({out: '', epoch: toBase64(epoch), peer: pin}),
    randomBytes: async () => toBase64(new Uint8Array(16).fill(++next)),
    signChallenge: async (record: string) => toBase64(p256.sign(sha256(fromBase64(record)), secret).toDERRawBytes()),
    sendTls: async (value: string) => {
      const replies: Uint8Array[] = [];
      decoder.feed(fromBase64(value), frame => {
        const now = BigInt(Math.floor(Date.now() / 1000));
        const message = board.receive(frame, now);
        if (!message) return;
        const {command, id, expires, payload} = message.request;
        seen.push({command, payload: payload.slice(), expires, at: now});
        let reply: Uint8Array;
        if (payload[0] === 0x76 && command === 'manage') {
          reply = payload;
          for (const response of board.send({command: 'reply', id, expires, payload: reply})) replies.push(encodeV2StreamFrame(response));
          board.enableApprovalProgress(bytesToBig(payload.subarray(1)));
          return;
        }
        if (command === 'clock') {
          reply = concat(Uint8Array.of(0x81, clockResult), bigToBytes(now - 480n, 8), bigToBytes(now - 470n, 8), bigToBytes(now + 3000n, 8), new Uint8Array(4));
        } else if (payload[0] === 3) {
          reply = active ? status(1, 1n, owner) : status(0, 0n);
        } else if (payload[0] === 1) {
          challenge = concat(Uint8Array.of(1, payload[1]), hexToBytes(device), bigToBytes(active ? 1n : 0n, 8), owner, new Uint8Array(32).fill(11), id, bigToBytes(expires, 8));
          reply = challenge;
        } else {
          // SW1 taken: the board says so once, with the generation the registration gives, before the PIN.
          if (challenge[1] === 1 && !options.silentSw1)
            for (const response of board.send({command: 'approval.progress', id, expires, payload: concat(Uint8Array.of(1), bigToBytes(1n, 8))}))
              replies.push(encodeV2StreamFrame(response));
          // The PIN entry: which entry and how many digits are kept (firmware 4ce7a320), as often as it changes.
          if (challenge[1] === 1 && !options.silentSw1)
            for (const [entry, kept] of options.pinSteps ?? [])
              for (const response of board.send({command: 'approval.progress', id, expires, payload: concat(Uint8Array.of(2, entry, kept), bigToBytes(1n, 8))}))
                replies.push(encodeV2StreamFrame(response));
          reply = challenge[1] === 1 ? status(1, 1n, owner) : status(3, 2n);
          active = challenge[1] === 1;
        }
        for (const response of board.send({command: 'reply', id, expires, payload: reply})) replies.push(encodeV2StreamFrame(response));
      });
      return JSON.stringify({clear: toBase64(concat(...replies))});
    },
  } as unknown as Native;
  return {session: new OwnerSession(ble, native, {version: 2, device, boardSPKI: pin, ca: 'MA==', certificateChain: ['MA==']}), seen};
}

test('the registration sends the phone time between the board challenge and the proof', async () => {
  const {session, seen} = harness(5);
  const steps: string[] = [];
  try {
    await session.connect('board-1');
    const final = await session.register(() => steps.push('confirm'), () => steps.push('clock'));
    expect(final).toMatchObject({state: 'active', generation: 1n});
    expect(seen.map(entry => entry.command === 'clock' ? 'clock' : entry.payload[0])).toEqual([3, 0x76, 1, 'clock', 2]);
    expect(steps).toEqual(['clock', 'confirm']);
    expect(session.registrationClock).toBe(true);
    // CLOCK: op 0x81 and the phone's UNIX seconds (8, big-endian), expiring 90 s after that time.
    const clock = seen[3];
    expect(clock.payload.length).toBe(9);
    expect(clock.payload[0]).toBe(0x81);
    const sent = bytesToBig(clock.payload.subarray(1));
    expect(sent >= clock.at - 2n && sent <= clock.at + 2n).toBe(true);
    expect(clock.expires).toBe(sent + 90n);
    expect(clock.expires - clock.at <= 95n).toBe(true);
  } finally { session.close(); }
});

test('any other answer to the time leaves the registration to complete, without the time', async () => {
  for (const result of [1, 2, 3, 4]) {
    const {session, seen} = harness(result);
    try {
      await session.connect('board-1');
      expect(await session.register(() => {})).toMatchObject({state: 'active', generation: 1n});
      expect(session.registrationClock).toBe(false);
      expect(seen.map(entry => entry.command === 'clock' ? 'clock' : entry.payload[0])).toEqual([3, 0x76, 1, 'clock', 2]);
    } finally { session.close(); }
  }
});

test('a revocation sends no time', async () => {
  const {session, seen} = harness(5, true);
  try {
    await session.connect('board-1');
    await session.revoke(() => {});
    expect(seen.some(entry => entry.command === 'clock')).toBe(false);
    expect(session.registrationClock).toBeUndefined();
  } finally { session.close(); }
});

test('before it begins, the registration offers progress with the generation it gives; the board then tells SW1 once', async () => {
  const {session, seen} = harness(5);
  const steps: string[] = [];
  try {
    await session.connect('board-1');
    await session.register(() => steps.push('confirm'), () => steps.push('clock'), () => steps.push('pin'));
    const offer = seen[1];
    expect(offer.command).toBe('manage');
    expect([...offer.payload]).toEqual([0x76, 0, 0, 0, 0, 0, 0, 0, 1]);
    expect(steps).toEqual(['clock', 'confirm', 'pin']);
  } finally { session.close(); }
});

test('a board that never tells SW1 still completes the registration, and no PIN step is announced', async () => {
  const {session} = harness(5, false, {silentSw1: true});
  const steps: string[] = [];
  try {
    await session.connect('board-1');
    expect(await session.register(() => steps.push('confirm'), undefined, () => steps.push('pin'))).toMatchObject({state: 'active'});
    expect(steps).toEqual(['confirm']);
  } finally { session.close(); }
});

test('a revocation offers no progress', async () => {
  const {session, seen} = harness(5, true);
  try {
    await session.connect('board-1');
    await session.revoke(() => {});
    expect(seen.some(entry => entry.payload[0] === 0x76)).toBe(false);
  } finally { session.close(); }
});

test('the PIN entry progress reaches the caller as entry and digits kept, as often as the board sends it', async () => {
  const steps: [number, number][] = [[1, 0], [1, 1], [1, 4], [2, 0], [2, 2], [2, 0], [2, 4]];
  const {session} = harness(5, false, {pinSteps: steps});
  const seen: string[] = [];
  try {
    await session.connect('board-1');
    await session.register(() => {}, undefined, () => seen.push('sw1'), pin => seen.push(`${pin.entry}:${pin.kept}`));
    expect(seen).toEqual(['sw1', ...steps.map(([entry, kept]) => `${entry}:${kept}`)]);
  } finally { session.close(); }
});

test('the registration begin lives 295 seconds, so its proof waits for SW1 and both PIN entries; a revocation keeps 150', async () => {
  const registration = harness(5);
  try {
    await registration.session.connect('board-1');
    await registration.session.register(() => {});
    const begin = registration.seen.find(entry => entry.command === 'manage' && entry.payload[0] === 1)!;
    expect(begin.expires - begin.at >= 293n && begin.expires - begin.at <= 295n).toBe(true);
    const proof = registration.seen.find(entry => entry.payload[0] === 2)!;
    expect(proof.expires).toBe(begin.expires);
  } finally { registration.session.close(); }
  const revocation = harness(5, true);
  try {
    await revocation.session.connect('board-1');
    await revocation.session.revoke(() => {});
    const begin = revocation.seen.find(entry => entry.command === 'manage' && entry.payload[0] === 1)!;
    expect(begin.expires - begin.at <= 150n).toBe(true);
  } finally { revocation.session.close(); }
});
