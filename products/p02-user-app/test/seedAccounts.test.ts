import {p256} from '@noble/curves/p256';
import {sha256} from '@noble/hashes/sha256';
import {accountProofDigestOn, bigToBytes, bytesToHex, concat, hexToBytes, toBase64} from '@nu54/protocol';
import vectors from './fixtures/board-seed-accounts.json';
import {OwnerSession} from '../src/wallet/ownerSession';
import {
  readSeedAccountAdded, readSeedAccountProof, readSeedAccounts, readSeedChains, seedAccountAdd, seedAccountProofRequest, type SeedChainCode, type SeedEntry,
} from '../src/wallet/ownerWire';
import {
  bip137Signature, bitcoinProofDigest, bitcoinSignedBy, checkSeedChains, seedAddress, seedPath, seedStatement, signedByBoard, verifySeedProof,
} from '../src/wallet/seedAccounts';

// Byte-for-byte agreement with the board: test/fixtures/board-seed-accounts.json comes from the firmware's own host
// code (products/p01-device-firmware/test/test_spending_hd.c --vectors for the fixed test seed "abandon" x23 "art",
// and nu54_spend_chains_reply / nu54_spend_proof_statement of core/src/nu54_spend_accounts.c).

/** Changes one byte to another value. */
const flip = (bytes: Uint8Array, at: number) => { bytes[at] = 255 - bytes[at]; };
const entryOf = (row: {code: number; index: number; publicKey: string; hash: string}): SeedEntry =>
  ({code: row.code, index: row.index, publicKey: hexToBytes(row.publicKey), hash: hexToBytes(row.hash)});
const entryBytes = (entry: SeedEntry) => concat(Uint8Array.of(entry.code), bigToBytes(BigInt(entry.index), 4), entry.publicKey, entry.hash);
const accountsReply = (rows = vectors.accounts) => concat(Uint8Array.of(0x84, rows.length), ...rows.map(row => entryBytes(entryOf(row))));
const accountOf = (code: number, index: number) => vectors.accounts.find(row => row.code === code && row.index === index)!;

// The board identity key: in the board it is the TLS key the phone pinned at registration (Enrollment.boardSPKI).
const identityKey = hexToBytes('6c'.repeat(32));
const identityPublic = p256.getPublicKey(identityKey, false);
const boardSPKI = bytesToHex(sha256(concat(hexToBytes('3059301306072a8648ce3d020106082a8648ce3d030107034200'), identityPublic)), false);
const boardSigns = (statement: Uint8Array) => p256.sign(sha256(statement), identityKey).toCompactRawBytes();
const proofReply = (proof: typeof vectors.proofs[number], identity?: Uint8Array) => {
  const entry = entryBytes(entryOf(accountOf(proof.code, proof.index)));
  return concat(Uint8Array.of(0x85), entry, hexToBytes(proof.signature), identity ?? boardSigns(hexToBytes(proof.statement)));
};

describe('the wire of the board seed', () => {
  test('the chain list is the firmware table, and the app checks it against its own', () => {
    const chains = checkSeedChains(readSeedChains(hexToBytes(vectors.chainsReply)));
    expect(chains.map(chain => [chain.code, chain.label, String(chain.chainId), chain.active])).toEqual([
      [1, 'StableNet 테스트넷', '8283', 2], [2, 'Ethereum Sepolia', '11155111', 2], [3, 'Bitcoin Signet', '0', 3]]);
    const reply = hexToBytes(vectors.chainsReply);
    const otherChain = reply.slice(); flip(otherChain, 2 + 24 + 9); // Ethereum Sepolia's chainId
    const otherCoin = reply.slice(); otherCoin[2 + 48 + 17] = 0; // Bitcoin coin type 1 → 0
    for (const bad of [otherChain, otherCoin]) expect(() => checkSeedChains(readSeedChains(bad))).toThrow('SEED_CHAIN_TABLE');
    const noFirst = reply.slice(); noFirst[2 + 22] = 0; // a wallet always has StableNet 0
    expect(() => checkSeedChains(readSeedChains(noFirst))).toThrow('SEED_CHAIN_TABLE');
    for (const bad of [reply.subarray(0, reply.length - 1), concat(Uint8Array.of(0x84), reply.subarray(1))])
      expect(() => readSeedChains(bad)).toThrow('SEED_CHAINS');
    // A chain this app does not know yet is left out, not trusted.
    const later = concat(Uint8Array.of(0x82, 4), reply.subarray(2), Uint8Array.of(9, 1), new Uint8Array(20), Uint8Array.of(0, 8));
    expect(checkSeedChains(readSeedChains(later)).map(chain => chain.code)).toEqual([1, 2, 3]);
  });

  test('requests are the bytes the firmware reads', () => {
    expect(bytesToHex(seedAccountAdd(3, 2), false)).toBe('830300000002');
    const challenge = hexToBytes(vectors.proofs[0].challenge);
    expect(bytesToHex(seedAccountProofRequest(2, 1, challenge), false)).toBe('85020000000' + '1' + vectors.proofs[0].challenge);
    expect(() => seedAccountAdd(1, 8)).toThrow('SEED_INDEX');
    expect(() => seedAccountProofRequest(1, 0, new Uint8Array(32))).toThrow('ACCOUNT_CHALLENGE');
  });

  test('an add answer is the entry asked for, or the refusal of SW2', () => {
    const entry = entryOf(accountOf(3, 1));
    expect(readSeedAccountAdded(Uint8Array.of(0), 3, 1)).toBe('refused');
    expect(readSeedAccountAdded(concat(Uint8Array.of(0x83), entryBytes(entry)), 3, 1)).toEqual(entry);
    expect(() => readSeedAccountAdded(concat(Uint8Array.of(0x83), entryBytes(entry)), 3, 2)).toThrow('SEED_ADD_REPLY');
    expect(() => readSeedAccountAdded(Uint8Array.of(0x83), 3, 1)).toThrow('SEED_ADD_REPLY');
  });

  test('the account list is in chain and index order without a gap', () => {
    expect(readSeedAccounts(accountsReply()).map(entry => `${entry.code}/${entry.index}`)).toEqual(['1/0', '1/1', '2/0', '2/1', '3/0', '3/1', '3/2']);
    const rows = vectors.accounts;
    for (const bad of [[rows[1], rows[0]], [rows[0], rows[2], rows[1]], [rows[0], rows[5]]])
      expect(() => readSeedAccounts(accountsReply(bad))).toThrow('SEED_ACCOUNTS');
    expect(() => readSeedAccounts(accountsReply().subarray(1))).toThrow('SEED_ACCOUNTS');
  });
});

describe('addresses come from the key, not from the board', () => {
  test('the known addresses of the test seed', () => {
    const address = (code: number, index: number) => seedAddress(entryOf(accountOf(code, index)));
    expect([address(1, 0), address(2, 0)]).toEqual(['0xf278cf59f82edcf871d630f28ecc8056f25c1cdb', '0xf278cf59f82edcf871d630f28ecc8056f25c1cdb']);
    expect([address(1, 1), address(2, 1)]).toEqual(['0xf785bd075874b8423d3583728a981399f31e95aa', '0xf785bd075874b8423d3583728a981399f31e95aa']);
    expect([address(3, 0), address(3, 1)]).toEqual(['tb1qtk89me2ae95dmlp3yfl4q9ynpux8mxjujuf2fr', 'tb1qgadxe2kacxtw44un284vskrn6w2xgsmm7h2hfg']);
  });

  test('a hash that is not the key\'s, or a key that is not on the curve, is refused', () => {
    for (const [code, index] of [[1, 0], [3, 0]]) {
      const entry = entryOf(accountOf(code, index));
      const hash = entry.hash.slice(); flip(hash, 19);
      expect(() => seedAddress({...entry, hash})).toThrow('SEED_ADDRESS');
      const key = entry.publicKey.slice(); key[0] = 4;
      expect(() => seedAddress({...entry, publicKey: key})).toThrow('SEED_ADDRESS');
      // The other kind's hash of the same key: an EVM hash on Bitcoin, or the other way round.
      const other = entryOf(accountOf(code === 1 ? 3 : 1, 0));
      expect(() => seedAddress({...entry, hash: other.hash})).toThrow('SEED_ADDRESS');
    }
    expect(() => seedAddress({...entryOf(accountOf(1, 0)), code: 4})).toThrow('SEED_ADDRESS');
  });
});

describe('the proof of an address', () => {
  test('digests and statements are the board\'s, for every account of the test seed', () => {
    expect(vectors.proofs).toHaveLength(7);
    for (const proof of vectors.proofs) {
      const entry = entryOf(accountOf(proof.code, proof.index));
      const challenge = hexToBytes(proof.challenge);
      const digest = proof.code === 3 ? bitcoinProofDigest(challenge) : accountProofDigestOn(proof.code === 1 ? 8283n : 11155111n, seedAddress(entry), challenge);
      expect(bytesToHex(digest, false)).toBe(proof.digest);
      const statement = seedStatement(entry, challenge, hexToBytes(proof.signature));
      expect([statement.length, bytesToHex(statement, false)]).toEqual([203, proof.statement]);
    }
    expect(seedPath(3, 2)).toEqual([0x80000054, 0x80000001, 0x80000000, 0, 2]);
  });

  test('every account of the test seed is proven: the account key, then the board', () => {
    for (const proof of vectors.proofs) {
      const code = proof.code as SeedChainCode;
      const verified = verifySeedProof(readSeedAccountProof(proofReply(proof), code, proof.index), hexToBytes(proof.challenge), boardSPKI);
      expect([verified.address, verified.path]).toEqual([seedAddress(entryOf(accountOf(code, proof.index))),
        code === 3 ? `m/84'/1'/0'/0/${proof.index}` : `m/44'/60'/0'/0/${proof.index}`]);
    }
  });

  test('Bitcoin: BIP-137 with header 39 + v - 27 and the account\'s compressed key', () => {
    const proof = vectors.proofs.find(row => row.code === 3 && row.index === 0)!;
    const signature = hexToBytes(proof.signature);
    expect(bip137Signature(signature)[0]).toBe(39 + signature[64] - 27);
    const digest = bitcoinProofDigest(hexToBytes(proof.challenge));
    expect(bitcoinSignedBy(digest, signature, hexToBytes(accountOf(3, 0).publicKey))).toBe(true);
    expect(bitcoinSignedBy(digest, signature, hexToBytes(accountOf(3, 1).publicKey))).toBe(false);
    const flipped = signature.slice(); flipped[64] = flipped[64] === 27 ? 28 : 27;
    expect(bitcoinSignedBy(digest, flipped, hexToBytes(accountOf(3, 0).publicKey))).toBe(false);
  });

  test('a wrong challenge, another chain, another account or another board is refused', () => {
    for (const proof of vectors.proofs) {
      const code = proof.code as SeedChainCode;
      const read = (reply = proofReply(proof)) => readSeedAccountProof(reply, code, proof.index);
      const other = hexToBytes(proof.challenge); flip(other, 0);
      expect(() => verifySeedProof(read(), other, boardSPKI)).toThrow('SEED_ACCOUNT_SIGNATURE');
      const sig = proofReply(proof); flip(sig, 1 + 58 + 40);
      expect(() => verifySeedProof(read(sig), hexToBytes(proof.challenge), boardSPKI)).toThrow(/SEED_ACCOUNT_SIGNATURE|SEED_BOARD_SIGNATURE/);
      expect(() => verifySeedProof(read(), hexToBytes(proof.challenge), 'ab'.repeat(32))).toThrow('SEED_BOARD_SIGNATURE');
      const stranger = p256.sign(sha256(hexToBytes(proof.statement)), hexToBytes('5d'.repeat(32))).toCompactRawBytes();
      expect(() => verifySeedProof(read(proofReply(proof, stranger)), hexToBytes(proof.challenge), boardSPKI)).toThrow('SEED_BOARD_SIGNATURE');
    }
    // StableNet's proof of account 0 does not pass as Ethereum Sepolia's: the chainId is in the digest.
    const stable = vectors.proofs.find(row => row.code === 1 && row.index === 0)!;
    const asBase = concat(Uint8Array.of(0x85, 2), proofReply(stable).subarray(2));
    expect(() => verifySeedProof(readSeedAccountProof(asBase, 2, 0), hexToBytes(stable.challenge), boardSPKI)).toThrow('SEED_ACCOUNT_SIGNATURE');
    expect(() => readSeedAccountProof(proofReply(stable), 1, 1)).toThrow('SEED_PROOF');
    expect(signedByBoard(new Uint8Array(32), new Uint8Array(64), boardSPKI)).toBe(false);
  });
});

describe('the session', () => {
  const owner = 'ee'.repeat(32);
  const make = (answer: (payload: Uint8Array) => Uint8Array | Error, random: Uint8Array[] = []) => {
    const session = Object.create(OwnerSession.prototype) as OwnerSession;
    const asked: Uint8Array[] = [];
    Object.assign(session, {
      profile: {boardSPKI},
      native: {randomBytes: async () => toBase64(random.shift() ?? new Uint8Array(16).fill(9))},
      status: jest.fn(async () => ({state: 'active', owner, generation: 7n})),
      identity: jest.fn(async () => ({fingerprint: owner})),
      secondsLeft: () => 100,
      invoke: jest.fn(async (payload: Uint8Array) => {
        asked.push(payload);
        const reply = answer(payload);
        if (reply instanceof Error) throw reply;
        return {reply: {payload: reply}};
      }),
    });
    return {session, asked};
  };
  const halves = (challenge: string) => [hexToBytes(challenge.slice(0, 32)), hexToBytes(challenge.slice(32))];

  test('chains and accounts are read and must agree', async () => {
    const {session} = make(payload => payload[0] === 0x82 ? hexToBytes(vectors.chainsReply) : accountsReply());
    const wallet = await session.seedWallet(7n);
    expect([wallet.chains.map(chain => chain.active), wallet.entries.length]).toEqual([[2, 2, 3], 7]);
    await expect(session.seedWallet(8n)).rejects.toThrow('PAYMENT_BOARD_BINDING');
    const {session: short} = make(payload => payload[0] === 0x82 ? hexToBytes(vectors.chainsReply) : accountsReply(vectors.accounts.slice(0, 6)));
    await expect(short.seedWallet(7n)).rejects.toThrow('SEED_ACCOUNTS');
  });

  test('a board that ends the session on 0x82 at once has no seed', async () => {
    const {session} = make(() => new Error('OWNER_DISCONNECTED'));
    await expect(session.seedWallet(7n)).rejects.toThrow('BOARD_NO_SEED');
    const {session: lost} = make(() => new Error('BOARD_TAKEN'));
    await expect(lost.seedWallet(7n)).rejects.toThrow('BOARD_TAKEN');
  });

  test('an account is opened on SW1 and proven before it is shown', async () => {
    const proof = vectors.proofs.find(row => row.code === 3 && row.index === 2)!;
    const added = concat(Uint8Array.of(0x83), entryBytes(entryOf(accountOf(3, 2))));
    const {session, asked} = make(payload => payload[0] === 0x83 ? added : proofReply(proof), halves(proof.challenge));
    let shown = 0;
    const account = await session.addSeedAccount(7n, 3, 2, () => { shown++; });
    expect([shown, account.address, bytesToHex(asked[0], false), asked[1][0]]).toEqual([1, seedAddress(entryOf(accountOf(3, 2))), '830300000002', 0x85]);
    expect(bytesToHex(asked[1].subarray(6), false)).toBe(proof.challenge);
    const {session: refused} = make(() => Uint8Array.of(0));
    await expect(refused.addSeedAccount(7n, 3, 2, () => {})).rejects.toThrow('BOARD_REFUSED');
  });

  test('a proof for another challenge than the one sent is refused', async () => {
    const proof = vectors.proofs[0];
    const {session} = make(() => proofReply(proof), [new Uint8Array(16).fill(1), new Uint8Array(16).fill(2)]);
    await expect(session.proveSeedAccount(1, 0)).rejects.toThrow('SEED_ACCOUNT_SIGNATURE');
  });
});
