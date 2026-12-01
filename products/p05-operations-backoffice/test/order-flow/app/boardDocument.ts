// The board's enrollment document (0x86, board-held-enrollment.md 4.1), played between the phone and the board
// process: the board process keeps a grant without a signature or certificates (board_host.c), so the document the
// phone reads is made here, in the shape enroll_board.py issues it and signed by this simulation's own authority key.
// The board TLS key and certificate it names are the ones the phone's TLS stand-in reports (world.ts). Remove this when
// the board process gives its own signed grant.
//
// The authority key is a fixed test key, known to anyone who reads this file: only this simulation's bundler trusts
// its point (../simulator/enrollmentAuthorityDeployment.ts, put in place by ../simulator/metro.config.js).
import {p256} from '@noble/curves/p256';
import {sha256} from '@noble/hashes/sha256';
import {bigToBytes, bytesToBig, bytesToHex, concat, utf8Encode} from '@nu54/protocol';

const secret = (label: string) => sha256(utf8Encode(label));
const authority = secret('nu54 order-flow simulation enrollment authority');
/** The authority point the simulation's app trusts. */
export const simulationAuthority = bytesToHex(p256.getPublicKey(authority, false), false);
const identity = p256.getPublicKey(secret('nu54 order-flow simulation board TLS key'), false);
const spkiPrefix = Uint8Array.from(Buffer.from('3059301306072a8648ce3d020106082a8648ce3d030107034200', 'hex'));
/** SHA-256 of the board's TLS key (SPKI): what the phone pins. */
export const boardSPKI = bytesToHex(sha256(concat(spkiPrefix, identity)), false);
/** The bytes the phone's TLS stand-in reports as the board's certificate. */
export const boardCertificate = concat(utf8Encode('order-flow board certificate of '), identity);
const ca = utf8Encode('order-flow operator TLS CA');

/**
 * The document of a board whose last status (op 3, 77 bytes) is `status`: the grant for the next generation while the
 * board has no owner (new, revoked, released), for the owner's generation otherwise, as nu54_install_generation_current.
 */
export function boardDocument(status: Uint8Array, now = Math.floor(Date.now() / 1000)): Uint8Array {
  const generation = bytesToBig(status.subarray(5, 13));
  const noOwner = [0, 3, 4].includes(status[1]) || generation === 0n;
  const policy = concat(bigToBytes(1n, 8), bigToBytes(noOwner ? generation + 1n : generation, 8), bigToBytes(BigInt(now + 3000), 8),
    bigToBytes(1n, 8), bigToBytes(1n, 8), bigToBytes(30_000_000n, 8), Uint8Array.of(1), new Uint8Array(306).fill(1));
  const body = concat(utf8Encode('N54Q'), new Uint8Array(32).fill(1), identity, new Uint8Array(20).fill(2), bigToBytes(BigInt(now), 8), policy,
    Uint8Array.of(ca.length >> 8, ca.length & 255, boardCertificate.length >> 8, boardCertificate.length & 255), ca, boardCertificate);
  const grant = concat(body, p256.sign(sha256(body), authority).toCompactRawBytes());
  return concat(Uint8Array.of(0x86, grant.length >> 8, grant.length & 255), grant);
}
