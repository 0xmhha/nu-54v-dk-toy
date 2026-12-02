/// <reference types="node" />
// A session with a board the phone does not know yet (board-held-enrollment.md 3.2 and 6), on the real OwnerSession
// against a board double: the native side is asked for no pin and no CA, the board is checked against its own document,
// and nothing but its status and its document is asked of it.
import {p256} from '@noble/curves/p256';
import {sha256} from '@noble/hashes/sha256';
import {bigToBytes, bytesToHex, concat, encodeV2StreamFrame, fromBase64, hexToBytes, toBase64, utf8Encode, V2Journal, V2Link, V2StreamDecoder} from '@nu54/protocol';
import type {Spec as Ble} from '../src/specs/NativeRenterBle';
import type {Spec as Native} from '../src/specs/NativeOwnerWallet';
import {OwnerSession} from '../src/wallet/ownerSession';
import {ownerCertificateDer, ownerCertificateTbs} from '../src/wallet/ownerCertificate';
import {spkiPrefix} from '../src/wallet/ownerWire';

const phoneSecret = new Uint8Array(32).fill(3);
const phoneSpki = concat(spkiPrefix, p256.getPublicKey(phoneSecret, false));
const phone = sha256(phoneSpki);
const certificate = (secret = phoneSecret, spki = phoneSpki) => {
  const tbs = ownerCertificateTbs(spki);
  return toBase64(ownerCertificateDer(tbs, p256.sign(sha256(tbs), secret).toDERRawBytes()));
};
const authoritySecret = new Uint8Array(32).fill(41);
const authority = bytesToHex(p256.getPublicKey(authoritySecret, false), false);
const identity = p256.getPublicKey(new Uint8Array(32).fill(43), false);
const boardSPKI = bytesToHex(sha256(concat(spkiPrefix, identity)), false);
const ca = utf8Encode('operator CA'), leaf = utf8Encode('board certificate');
const device = 'd1'.repeat(32);

function grant(generation: bigint) {
  const policy = concat(bigToBytes(7n, 8), bigToBytes(generation, 8), bigToBytes(BigInt(Math.floor(Date.now() / 1000) + 3600), 8),
    bigToBytes(1n, 8), bigToBytes(1n, 8), bigToBytes(1n, 8), Uint8Array.of(1), new Uint8Array(306).fill(5));
  const body = concat(utf8Encode('N54Q'), new Uint8Array(32).fill(1), identity, new Uint8Array(20).fill(2), bigToBytes(1n, 8), policy,
    Uint8Array.of(0, ca.length, 0, leaf.length), ca, leaf);
  const bundle = concat(body, p256.sign(sha256(body), authoritySecret).toCompactRawBytes());
  return concat(Uint8Array.of(0x86, bundle.length >> 8, bundle.length & 255), bundle);
}

function harness(options: {state?: number; generation?: bigint; owner?: Uint8Array; leaf?: Uint8Array; noLeaf?: boolean; certificate?: string} = {}) {
  const epoch = new Uint8Array(16).fill(7);
  const board = new V2Link('management', 'board', epoch, phone, new V2Journal(16));
  const decoder = new V2StreamDecoder();
  const asked: number[] = [];
  const started: unknown[][] = [];
  let next = 0;
  const ble = {
    connectOwner: async () => 247, disconnect: async () => {}, onDisconnect: () => ({remove() {}}), onFragment: () => ({remove() {}}),
    writeFragment: async () => {},
  } as unknown as Ble;
  const native = {
    onTls: () => ({remove() {}}),
    ownerCertificate: async () => options.certificate ?? certificate(),
    publicIdentity: async () => toBase64(phoneSpki),
    startTls: async (...args: unknown[]) => {
      started.push(args);
      return JSON.stringify({out: '', epoch: toBase64(epoch), peer: boardSPKI, ...(options.noLeaf ? {} : {leaf: toBase64(options.leaf ?? leaf)})});
    },
    stopTls: async () => {},
    randomBytes: async () => toBase64(new Uint8Array(16).fill(++next)),
    signChallenge: async () => { throw new Error('a board nobody checked gets no signature'); },
    sendTls: async (value: string) => {
      const replies: Uint8Array[] = [];
      decoder.feed(fromBase64(value), frame => {
        const message = board.receive(frame, BigInt(Math.floor(Date.now() / 1000)));
        if (!message) return;
        const {id, expires, payload} = message.request;
        asked.push(payload[0]);
        const reply = payload[0] === 3
          ? concat(Uint8Array.of(3, options.state ?? 0, 2, 1, 0), bigToBytes(options.generation ?? 0n, 8), hexToBytes(device), options.owner ?? new Uint8Array(32))
          : payload[0] === 0x86 ? grant((options.generation ?? 0n) + (options.state === 1 ? 0n : 1n)) : Uint8Array.of(0);
        for (const response of board.send({command: 'reply', id, expires, payload: reply})) replies.push(encodeV2StreamFrame(response));
      });
      return JSON.stringify({clear: toBase64(concat(...replies))});
    },
  } as unknown as Native;
  return {ble, native, asked, started};
}

test('an unpinned session reads the status and the document, and gives the board the document vouches for', async () => {
  const {ble, native, asked, started} = harness();
  const session = await OwnerSession.discovery(ble, native);
  try {
    const steps: string[] = [];
    const {enrollment, status} = await session.discover('board-1', [authority], false, step => steps.push(step));
    // The owner sees each step: Bluetooth up and TLS starting, then the status and the document asked for.
    expect(steps).toEqual(['secure', 'status', 'document']);
    // No CA and no pin; the phone presents the certificate it signed itself.
    expect(started).toEqual([['', [certificate()], '']]);
    expect(asked).toEqual([3, 0x86]);
    expect(status).toMatchObject({state: 'new', generation: 0n, device});
    expect(enrollment).toEqual({version: 2, device, boardSPKI, ca: toBase64(ca), certificateChain: [certificate()]});
  } finally { session.close(); }
});

test('nothing but the status and the document is asked of a board in that session', async () => {
  const {ble, native, asked} = harness();
  const session = await OwnerSession.discovery(ble, native);
  try {
    await session.discover('board-1', [authority]);
    // Any other request in the same session never reaches the board: the phone has pinned nothing.
    await expect(session.proveAccount('0x' + '11'.repeat(20), new Uint8Array(32).fill(1))).rejects.toThrow('BOARD_NOT_CHECKED');
    // A registration does not get past the status either: the session knows no board to hold it against.
    await expect(session.register(() => {})).rejects.toThrow('OWNER_BINDING');
    expect(asked).toEqual([3, 0x86, 3]);
  } finally { session.close(); }
});

test('the board certificate the native side saw is the one held against the document', async () => {
  const {ble, native} = harness({leaf: utf8Encode('another board certificate')});
  const session = await OwnerSession.discovery(ble, native);
  try {
    await expect(session.discover('board-1', [authority])).rejects.toThrow('BOARD_DOCUMENT_BOARD');
  } finally { session.close(); }
  // A native side that names no certificate ends the session before anything is asked of the board.
  for (const options of [{noLeaf: true}, {leaf: new Uint8Array()}]) {
    const silent = harness(options);
    const without = await OwnerSession.discovery(silent.ble, silent.native);
    try {
      await expect(without.discover('board-1', [authority])).rejects.toThrow('OWNER_DISCONNECTED');
      expect(silent.asked).toEqual([]);
    } finally { without.close(); }
  }
});

test('a board of another phone is refused before its document is asked for, unless a lost phone is replaced', async () => {
  const other = harness({state: 1, generation: 2n, owner: new Uint8Array(32).fill(9)});
  const session = await OwnerSession.discovery(other.ble, other.native);
  try {
    await expect(session.discover('board-1', [authority])).rejects.toThrow('OWNER_ALREADY_BOUND');
    expect(other.asked).toEqual([3]);
  } finally { session.close(); }
  const lost = harness({state: 1, generation: 2n, owner: new Uint8Array(32).fill(9)});
  const replacing = await OwnerSession.discovery(lost.ble, lost.native);
  try {
    expect((await replacing.discover('board-1', [authority], true)).status.generation).toBe(2n);
    expect(lost.asked).toEqual([3, 0x86]);
  } finally { replacing.close(); }
});

test('a certificate from the native side that is not the fixed form of the phone key is not presented', async () => {
  const other = new Uint8Array(32).fill(4);
  const {ble, native, started} = harness({certificate: certificate(other, concat(spkiPrefix, p256.getPublicKey(other, false)))});
  await expect(OwnerSession.discovery(ble, native)).rejects.toThrow('OWNER_CERTIFICATE');
  expect(started).toEqual([]);
});

test('a board that ends the session on the registration start is told apart from one that stops answering', async () => {
  // A pinned session whose board ends the session on the request that starts a registration (op 1).
  const run = async (endOn: number, revoke = false) => {
    const epoch = new Uint8Array(16).fill(7);
    const board = new V2Link('management', 'board', epoch, phone, new V2Journal(16));
    const decoder = new V2StreamDecoder();
    let next = 0;
    const ble = {connectOwner: async () => 247, disconnect: async () => {}, onDisconnect: () => ({remove() {}}), onFragment: () => ({remove() {}}),
      writeFragment: async () => {}} as unknown as Ble;
    const native = {
      onTls: () => ({remove() {}}), stopTls: async () => {}, publicIdentity: async () => toBase64(phoneSpki),
      startTls: async () => JSON.stringify({out: '', epoch: toBase64(epoch), peer: boardSPKI}),
      randomBytes: async () => toBase64(new Uint8Array(16).fill(++next)),
      sendTls: async (value: string) => {
        const replies: Uint8Array[] = [];
        let closed = false;
        decoder.feed(fromBase64(value), frame => {
          const message = board.receive(frame, BigInt(Math.floor(Date.now() / 1000)));
          if (!message) return;
          const {id, expires, payload} = message.request;
          if (payload[0] === endOn) { closed = true; return; }
          if (payload[0] === 0x76) { // the registration's progress offer, echoed
            for (const response of board.send({command: 'reply', id, expires, payload})) replies.push(encodeV2StreamFrame(response));
            return;
          }
          const reply = revoke ? concat(Uint8Array.of(3, 1, 2, 1, 0), bigToBytes(1n, 8), hexToBytes(device), phone)
            : concat(Uint8Array.of(3, 0, 2, 1, 0), bigToBytes(0n, 8), hexToBytes(device), new Uint8Array(32));
          for (const response of board.send({command: 'reply', id, expires, payload: reply})) replies.push(encodeV2StreamFrame(response));
        });
        return JSON.stringify({clear: toBase64(concat(...replies)), closed});
      },
    } as unknown as Native;
    const session = new OwnerSession(ble, native, {version: 2, device, boardSPKI, ca: 'MA==', certificateChain: ['MA==']});
    try {
      await session.connect('board-1');
      await expect(revoke ? session.revoke(() => {}) : session.register(() => {})).rejects.toThrow('OWNER_DISCONNECTED');
      return session.registrationRefused;
    } finally { session.close(); }
  };
  expect(await run(1)).toBe(true);
  expect(await run(3)).toBe(false);
  // A revocation the board ends the same way is no refused registration.
  expect(await run(1, true)).toBe(false);
});
