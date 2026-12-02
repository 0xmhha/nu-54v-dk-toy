// The board's enrollment document (0x86, board-held-enrollment.md 3.2 and 4.1): each check of the app, one at a time.
// Every refused document below is valid in all but the one thing its test names, and signed again where that thing
// is under the signature, so that removing that one check from readBoardDocument makes its test fail.
import {p256} from '@noble/curves/p256';
import {sha256} from '@noble/hashes/sha256';
import {bigToBytes, bytesToHex, concat, fromBase64, hexToBytes, utf8Encode} from '@nu54/protocol';
import {boardDocumentOperation, enrollmentFromDocument, readBoardDocument, spkiPrefix, type OwnerStatus} from '../src/wallet/ownerWire';

const authorityKey = new Uint8Array(32).fill(41), otherKey = new Uint8Array(32).fill(42);
const authority = bytesToHex(p256.getPublicKey(authorityKey, false), false), other = bytesToHex(p256.getPublicKey(otherKey, false), false);
const identity = p256.getPublicKey(new Uint8Array(32).fill(43), false);
const boardSPKI = bytesToHex(sha256(concat(spkiPrefix, identity)), false);
const ca = utf8Encode('the operator TLS CA certificate'), board = utf8Encode('the board certificate of this board');
const device = 'de'.repeat(32), now = 1_800_000_000n;
const status = (state: OwnerStatus['state'], generation: bigint): OwnerStatus =>
  ({state, generation, device, owner: state === 'active' ? 'ab'.repeat(32) : '00'.repeat(32), root: 2, profile: 1, backedUp: false});

type Grant = {magic: string; role: number; generation: bigint; notAfter: bigint; identity: Uint8Array; ca: Uint8Array; board: Uint8Array};
const base: Grant = {magic: 'N54Q', role: 1, generation: 1n, notAfter: now + 3600n, identity, ca, board};

/** A grant as enroll_board.py issue makes it, signed by `key`. */
function grant(change: Partial<Grant> = {}, key = authorityKey) {
  const g = {...base, ...change};
  const policy = concat(bigToBytes(7n, 8), bigToBytes(g.generation, 8), bigToBytes(g.notAfter, 8), bigToBytes(1n, 8), bigToBytes(1n, 8),
    bigToBytes(1_000_000n, 8), Uint8Array.of(g.role), new Uint8Array(20 * 4).fill(5), new Uint8Array(32 * 3).fill(6),
    concat(Uint8Array.of(4), new Uint8Array(64).fill(8)), concat(Uint8Array.of(4), new Uint8Array(64).fill(9)));
  expect(policy.length).toBe(355);
  const body = concat(utf8Encode(g.magic), new Uint8Array(32).fill(1), g.identity, new Uint8Array(20).fill(2), bigToBytes(now - 10n, 8), policy,
    Uint8Array.of(g.ca.length >> 8, g.ca.length & 255, g.board.length >> 8, g.board.length & 255), g.ca, g.board);
  return concat(body, p256.sign(sha256(body), key, {lowS: false}).toCompactRawBytes());
}
const reply = (bundle: Uint8Array) => concat(Uint8Array.of(boardDocumentOperation, bundle.length >> 8, bundle.length & 255), bundle);
const peer = {leaf: board, fingerprint: boardSPKI};
const read = (payload: Uint8Array, expected: Partial<Parameters<typeof readBoardDocument>[1]> = {}) =>
  readBoardDocument(payload, {authorities: [authority], peer, status: status('new', 0n), now, ...expected});

test('a grant of the board in the session, signed by a built-in authority, for the coming owner', () => {
  const document = read(reply(grant()));
  expect(document).toMatchObject({authority, boardSPKI, generation: 1n, notAfter: now + 3600n});
  expect(document.ca).toEqual(ca);
  expect(document.board).toEqual(board);
  // The second key of a list (a change of keys) is as good as the first.
  expect(read(reply(grant({}, otherKey)), {authorities: [authority, other]}).authority).toBe(other);
  // The enrollment the phone keeps, in the shape it always had.
  const enrollment = enrollmentFromDocument(document, status('new', 0n), 'MA==');
  expect(enrollment).toEqual({version: 2, device, boardSPKI, ca: Buffer.from(ca).toString('base64'), certificateChain: ['MA==']});
  expect(fromBase64(enrollment.ca)).toEqual(ca);
});

test('a forged signature is refused', () => {
  const forged = grant();
  forged[forged.length - 1] ^= 1;
  expect(() => read(reply(forged))).toThrow('BOARD_DOCUMENT_SIGNATURE');
  // A byte of the signed part changed after signing.
  const changed = grant();
  changed[200] ^= 1;
  expect(() => read(reply(changed))).toThrow('BOARD_DOCUMENT_SIGNATURE');
});

test('a grant of another authority key is refused, and so is a build without any', () => {
  expect(() => read(reply(grant({}, otherKey)))).toThrow('BOARD_DOCUMENT_SIGNATURE');
  expect(() => read(reply(grant()), {authorities: []})).toThrow('BOARD_DOCUMENT_AUTHORITY');
  expect(() => read(reply(grant()), {authorities: [authority, 'zz']})).toThrow('BOARD_DOCUMENT_AUTHORITY');
});

test('a session whose TLS peer is not the board certificate of the grant is refused', () => {
  expect(() => read(reply(grant()), {peer: {leaf: utf8Encode('the board certificate of another board'), fingerprint: boardSPKI}}))
    .toThrow('BOARD_DOCUMENT_BOARD');
  // The same certificate bytes, but the grant names another board key.
  const another = p256.getPublicKey(new Uint8Array(32).fill(44), false);
  expect(() => read(reply(grant({identity: another})))).toThrow('BOARD_DOCUMENT_BOARD');
});

test('a TLS peer key whose fingerprint is not the grant board key is refused', () => {
  expect(() => read(reply(grant()), {peer: {leaf: board, fingerprint: 'ee'.repeat(32)}})).toThrow('BOARD_DOCUMENT_BOARD');
});

test('a grant one generation off is refused, without an owner and with one', () => {
  // No owner (new, reset, revoked): the grant names the next generation.
  for (const [state, generation] of [['new', 0n], ['released', 3n], ['revoked', 2n]] as const) {
    expect(read(reply(grant({generation: generation + 1n})), {status: status(state, generation)}).generation).toBe(generation + 1n);
    for (const off of [generation, generation + 2n])
      expect(() => read(reply(grant({generation: off})), {status: status(state, generation)})).toThrow('BOARD_DOCUMENT_GENERATION');
  }
  // An owner: the grant names the owner's generation.
  expect(read(reply(grant({generation: 4n})), {status: status('active', 4n)}).generation).toBe(4n);
  for (const off of [3n, 5n]) expect(() => read(reply(grant({generation: off})), {status: status('active', 4n)})).toThrow('BOARD_DOCUMENT_GENERATION');
  // A registration in progress says nothing certain about the owner: no grant fits it.
  for (const off of [1n, 2n]) expect(() => read(reply(grant({generation: off})), {status: status('pending', 1n)})).toThrow('BOARD_DOCUMENT_GENERATION');
});

test('an expired grant is refused', () => {
  expect(() => read(reply(grant({notAfter: now})))).toThrow('BOARD_DOCUMENT_EXPIRED');
  expect(() => read(reply(grant({notAfter: now - 1n})))).toThrow('BOARD_DOCUMENT_EXPIRED');
  expect(read(reply(grant({notAfter: now + 1n}))).notAfter).toBe(now + 1n);
});

test('a pilot grant or a renter grant is no owner grant', () => {
  expect(() => read(reply(grant({magic: 'N54P'})))).toThrow('BOARD_DOCUMENT_PROFILE');
  expect(() => read(reply(grant({role: 2})))).toThrow('BOARD_DOCUMENT_PROFILE');
});

test('a reply of another shape is refused before anything is read from it', () => {
  const bundle = grant();
  expect(() => read(reply(bundle).subarray(0, 100))).toThrow('BOARD_DOCUMENT_SHAPE');
  expect(() => read(concat(Uint8Array.of(0x85), reply(bundle).subarray(1)))).toThrow('BOARD_DOCUMENT_SHAPE');
  expect(() => read(concat(reply(bundle), Uint8Array.of(0)))).toThrow('BOARD_DOCUMENT_SHAPE');
  // Certificate lengths that do not add up to the grant.
  expect(() => read(reply(grant({board: new Uint8Array()})))).toThrow('BOARD_DOCUMENT_SHAPE');
  const long = grant({ca: new Uint8Array(1200).fill(1)});
  expect(long.length).toBeGreaterThan(1600);
  expect(() => read(reply(long))).toThrow('BOARD_DOCUMENT_SHAPE');
});

test('the enrollment takes the device of the board status and a certificate of the phone', () => {
  const document = read(reply(grant()));
  expect(() => enrollmentFromDocument(document, {...status('new', 0n), device: '00'.repeat(32)}, 'MA==')).toThrow('PROFILE_NOT_AUTHENTICATED');
  expect(() => enrollmentFromDocument(document, status('new', 0n), 'not base64!')).toThrow('PROFILE_NOT_AUTHENTICATED');
  expect(hexToBytes(enrollmentFromDocument(document, status('new', 0n), 'MA==').boardSPKI)).toEqual(sha256(concat(spkiPrefix, identity)));
});
