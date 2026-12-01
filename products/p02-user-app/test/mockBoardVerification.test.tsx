import React from 'react';
import Renderer from 'react-test-renderer';
import {Platform} from 'react-native';
import {p256} from '@noble/curves/p256';
import {secp256k1} from '@noble/curves/secp256k1';
import {sha256} from '@noble/hashes/sha256';
import {bigToBytes, bytesToHex, concat, hexToBytes, orderTokenName, toBase64, walletReturnDigestFor} from '@nu54/protocol';
import vectors from './fixtures/board-seed-accounts.json';
import {BoardLife, type BoardLifeProps} from '../src/wallet/BoardLife';
import {seedFailure} from '../src/wallet/BoardAccounts';
import {boardFailure} from '../src/wallet/boardReturn';
import {BoardPage} from '../src/wallet/HomeParts';
import {OrderPayment} from '../src/merchant/OrderPayment';
import {OwnerSession} from '../src/wallet/ownerSession';
import {pinLocked, pinLockedReturned, readSpendingStatus, type SeedEntry} from '../src/wallet/ownerWire';
import {decodeWalletStorage, type WalletStorage} from '../src/wallet/profile';
import {seedAddress} from '../src/wallet/seedAccounts';
import {generation, now, payer, payerKey, policy as mockPolicy} from './fixtures/order';

// The phone against the bytes a board of the new firmware sends (#79 PIN lock, #84 seed accounts, #85 체인과 계정), and
// against those bytes changed the ways a broken or hostile board could change them. Unlike seedAccountsUi.test.tsx
// and pinLock.test.tsx, the session here is the real OwnerSession: only its transport (`invoke`) is replaced, so every
// reply goes through the app's own parsers and checks before the page shows anything.
//
// Correct values: test/fixtures/board-seed-accounts.json, printed by the firmware's host code
// (products/p01-device-firmware/test/test_spending_hd.c --vectors; it was compared again with a fresh build of that
// program for this test). The board identity key that signs the 0x85 statement is a test P-256 key: on a board it is
// the TLS key the phone pins at registration. Error values are those bytes changed one at a time.
jest.mock('../src/specs/NativeShopQr.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeSubscriptionAlerts.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({__esModule: true, default: null}));

// ---- the board's bytes ----
const owner = 'ee'.repeat(32), device = 'ab'.repeat(32), home = '0x' + 'cd'.repeat(20);
const identityKey = hexToBytes('6c'.repeat(32));
const spkiOf = (key: Uint8Array) => bytesToHex(sha256(concat(hexToBytes('3059301306072a8648ce3d020106082a8648ce3d030107034200'), p256.getPublicKey(key, false))), false);
const boardSPKI = spkiOf(identityKey);
type Row = {code: number; index: number; publicKey: string; hash: string};
const rowOf = (code: number, index: number) => vectors.accounts.find(row => row.code === code && row.index === index)! as Row;
const proofOf = (code: number, index: number) => vectors.proofs.find(row => row.code === code && row.index === index)!;
const entryOf = (row: Row): SeedEntry => ({code: row.code, index: row.index, publicKey: hexToBytes(row.publicKey), hash: hexToBytes(row.hash)});
const entryBytes = (entry: SeedEntry) => concat(Uint8Array.of(entry.code), bigToBytes(BigInt(entry.index), 4), entry.publicKey, entry.hash);
const chainsReply = () => hexToBytes(vectors.chainsReply);
/** 0x82 with other counts of active accounts: StableNet, Ethereum Sepolia, Bitcoin. */
const chainsWith = (active: [number, number, number]) => {
  const reply = chainsReply();
  active.forEach((count, i) => { reply[2 + i * 24 + 22] = count; });
  return reply;
};
const accountsReply = (rows: Row[] = vectors.accounts as Row[]) => concat(Uint8Array.of(0x84, rows.length), ...rows.map(row => entryBytes(entryOf(row))));
const rowsFor = (active: [number, number, number]) => (vectors.accounts as Row[]).filter(row => row.index < active[row.code - 1]);
const proofReply = (code: number, index: number, change?: {signature?: Uint8Array; identity?: Uint8Array; entry?: Uint8Array}) => {
  const proof = proofOf(code, index);
  return concat(Uint8Array.of(0x85), change?.entry ?? entryBytes(entryOf(rowOf(code, index))), change?.signature ?? hexToBytes(proof.signature),
    change?.identity ?? p256.sign(sha256(hexToBytes(proof.statement)), identityKey).toCompactRawBytes());
};
/** Another value at one byte. */
const other = (value: number) => (value + 1) % 256;
const flip = (bytes: Uint8Array, at: number) => { const out = bytes.slice(); out[at] = other(out[at]); return out; };

/** The spending status 0x7f (71 bytes): op, return set, account, return, per payment, daily, pinWait, order open, left today. */
const statusBytes = (pinWait: number, returnAddress: string | undefined = home) => concat(Uint8Array.of(0x7f, returnAddress ? 1 : 0), hexToBytes(payer),
  returnAddress ? hexToBytes(returnAddress) : new Uint8Array(20), bigToBytes(30_000_000n, 8), bigToBytes(100_000_000n, 8), bigToBytes(BigInt(pinWait), 4),
  Uint8Array.of(0), bigToBytes(100_000_000n, 8));

// ---- the phone's session, with the board's answers in place of Bluetooth ----
type Answer = Uint8Array | Error | ((asked: Uint8Array) => Uint8Array | Error);
/** The challenges the session draws, in the order of the proofs asked for: each is a fixture challenge, in two halves. */
let challenges: Uint8Array[] = [];
let asked: Uint8Array[] = [];
/** New sessions the phone opened to the same board, and whether the next one fails to open. */
let reopened = 0, reopenFails = false;
function boardSession(answers: Record<number, Answer | Answer[]>) {
  const session = Object.create(OwnerSession.prototype) as OwnerSession;
  const queue = new Map(Object.entries(answers).map(([op, answer]) => [Number(op), Array.isArray(answer) ? [...answer] : [answer]]));
  const halves: Uint8Array[] = [];
  Object.assign(session, {
    profile: {version: 2, device, boardSPKI, ca: 'AAAA', certificateChain: ['AAAA']},
    opened: Date.now(),
    handle: 'board',
    reopen: async () => { reopened++; if (reopenFails) throw new Error('OWNER_DISCONNECTED'); },
    status: async () => ({state: 'active', generation, device, owner, root: 0, profile: 0, backedUp: false}),
    identity: async () => ({fingerprint: owner}),
    native: {randomBytes: async () => {
      if (!halves.length) { const next = challenges.shift()!; halves.push(next.slice(0, 16), next.slice(16)); }
      return toBase64(halves.shift()!);
    }},
    invoke: async (payload: Uint8Array) => {
      asked.push(payload.slice());
      const list = queue.get(payload[0]);
      const next = list && (list.length > 1 ? list.shift()! : list[0]);
      if (!next) throw new Error('OWNER_DISCONNECTED'); // a board that does not know the request ends the session
      const answer = typeof next === 'function' ? next(payload) : next;
      if (answer instanceof Error) throw answer;
      return {reply: {payload: answer}};
    },
  });
  return session;
}
const challengeOf = (code: number, index: number) => hexToBytes(proofOf(code, index).challenge);

// ---- the pages ----
const base: WalletStorage = {version: 2, exercised: false, mode: 'personal',
  verified: {boardFingerprint: device, address: payer, generation: Number(generation), network: '8283'},
  spendingBoard: {device, account: payer, generation: Number(generation), testedAt: now, returnAddress: home}};
let tree: Renderer.ReactTestRenderer | undefined, message = '', waits: string[] = [], statusRead: ReturnType<typeof readSpendingStatus>[] = [];
const text = () => JSON.stringify(tree?.toJSON() ?? '');
const flush = () => Renderer.act(async () => { for (let i = 0; i < 60; i++) await Promise.resolve(); });
const button = (label: string) => tree!.root.findAll(node => node.props.label === label && typeof node.props.run === 'function')[0];
const press = async (label: string) => {
  expect([label, !!button(label)]).toEqual([label, true]);
  await Renderer.act(async () => { button(label).props.run(); });
  await flush();
};
const qrs = () => tree!.root.findAll(node => (node.type as unknown) === 'Image' && /QR/.test(node.props.accessibilityLabel ?? '')).map(node => node.props.accessibilityLabel);
const shares = () => tree!.root.findAll(node => typeof node.props.run === 'function' && /공유|복사/.test(node.props.label ?? '')).map(node => node.props.label);

async function open(screen: BoardLifeProps['screen'], session: OwnerSession, spending?: ReturnType<typeof readSpendingStatus>, start: WalletStorage = base) {
  let stored = start;
  message = '';
  waits = [];
  statusRead = [];
  const props: BoardLifeProps = {screen, stored, native: null, hasEnrollment: true, found: [{address: 'board', name: 'NU54'}], busy: false,
    ...(spending ? {spending} : {}),
    fixture: {balance: {units: 0n, latest: 0n, text: '0.00 TestUSDC'} as never, open: 0},
    scan() {}, go() {}, orders() {}, say: value => { message = value; }, wait: wait => { if (wait?.note) waits.push(wait.note); }, copy() {}, seen() {},
    work: (run, failure) => { run().catch(error => { message = failure(error); }); },
    withBoard: async (_handle, run) => run(session as never), statusRead: limits => { statusRead.push(limits); },
    commit: async change => { stored = decodeWalletStorage(JSON.stringify(change(stored))); }};
  if (tree) await Renderer.act(async () => { tree!.unmount(); });
  await Renderer.act(async () => { tree = Renderer.create(<BoardLife {...props} />); });
  await flush();
}

beforeEach(() => {
  jest.useFakeTimers({now: now * 1000, doNotFake: ['nextTick', 'setImmediate', 'queueMicrotask']});
  Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true});
  challenges = []; asked = []; reopened = 0; reopenFails = false;
});
afterEach(async () => { if (tree) await Renderer.act(async () => { tree!.unmount(); }); tree = undefined; jest.useRealTimers(); });

describe('체인과 계정 with the board seed (#84, #85)', () => {
  const correct = {0x82: chainsReply(), 0x84: accountsReply()};
  const stableProofs = () => { challenges = [challengeOf(1, 0), challengeOf(1, 1)]; };

  test('S01 correct: the chains, the counts and the proven addresses; only StableNet 0 has a QR and a share', async () => {
    stableProofs();
    await open('accounts', boardSession({...correct, 0x85: [proofReply(1, 0), proofReply(1, 1)]}));
    await press('보드 연결해 체인 읽기');
    for (const shown of ['StableNet 테스트넷', 'Ethereum Sepolia', 'Bitcoin Signet', '계정 2개 · StableNet 시험 토큰', '계정 3개 · Signet BTC']) expect(text()).toContain(shown);
    await press('StableNet 테스트넷');
    await press('보드 연결해 주소 확인');
    expect(message).toBe('보드의 서명과 주소를 이 휴대전화에서 확인했습니다.');
    expect(text()).toContain(seedAddress(entryOf(rowOf(1, 0))));
    expect(text()).toContain(seedAddress(entryOf(rowOf(1, 1))));
    expect([qrs(), shares()]).toEqual([['StableNet 테스트넷 0번 계정 주소 QR'], ['0번 주소 공유']]);
    expect(text()).toContain('아직 입금할 수 없습니다');
    // The requests on the wire: 0x82, 0x84, then 0x85 for StableNet 0 and 1 with the fixture challenges.
    expect(asked.map(bytes => bytes[0])).toEqual([0x82, 0x84, 0x85, 0x85]);
    expect(bytesToHex(asked[2], false)).toBe('850100000000' + proofOf(1, 0).challenge);
  });

  test('S02 correct: Ethereum Sepolia and Bitcoin accounts are proven but never offered for deposits', async () => {
    challenges = [challengeOf(2, 0), challengeOf(2, 1), challengeOf(3, 0), challengeOf(3, 1), challengeOf(3, 2)];
    await open('accounts', boardSession({...correct, 0x85: [proofReply(2, 0), proofReply(2, 1), proofReply(3, 0), proofReply(3, 1), proofReply(3, 2)]}));
    await press('보드 연결해 체인 읽기');
    await press('Ethereum Sepolia');
    await press('보드 연결해 주소 확인');
    expect([qrs(), shares(), text().includes('아직 입금할 수 없습니다'), text().includes(seedAddress(entryOf(rowOf(2, 0))))]).toEqual([[], [], true, true]);
    await press('체인 목록');
    await press('Bitcoin Signet');
    await press('보드 연결해 주소 확인');
    expect([qrs(), shares(), text().includes('tb1q')]).toEqual([[], [], true]);
  });

  const failsWith = async (answers: Record<number, Answer | Answer[]>, reason: string, chain = 'StableNet 테스트넷') => {
    stableProofs();
    await open('accounts', boardSession({...correct, ...answers}));
    await press('보드 연결해 체인 읽기');
    if (!answers[0x82] && !answers[0x84]) { await press(chain); await press('보드 연결해 주소 확인'); }
    expect(message).toBe(seedFailure(new Error(reason)));
    for (const row of vectors.accounts) expect(text()).not.toContain(seedAddress(entryOf(row as Row)));
    expect(qrs()).toEqual([]);
  };

  test('E01 0x85 with the account signature changed: refused, no address', () =>
    failsWith({0x85: proofReply(1, 0, {signature: flip(hexToBytes(proofOf(1, 0).signature), 5)})}, 'SEED_ACCOUNT_SIGNATURE'));
  test('E02 0x85 with the board identity signature changed: refused, no address', () =>
    failsWith({0x85: proofReply(1, 0, {identity: flip(p256.sign(sha256(hexToBytes(proofOf(1, 0).statement)), identityKey).toCompactRawBytes(), 40)})}, 'SEED_BOARD_SIGNATURE'));
  test('E03 0x85 signed by another board identity (not the pinned key): refused', () =>
    failsWith({0x85: proofReply(1, 0, {identity: p256.sign(sha256(hexToBytes(proofOf(1, 0).statement)), hexToBytes('6d'.repeat(32))).toCompactRawBytes()})}, 'SEED_BOARD_SIGNATURE'));
  test('E04 0x85 with the address hash changed: refused as an address that is not the key', () => {
    const entry = entryBytes(entryOf(rowOf(1, 0)));
    return failsWith({0x85: proofReply(1, 0, {entry: flip(entry, entry.length - 1)})}, 'SEED_ADDRESS');
  });
  test('E05 0x85 with the Ethereum Sepolia signature (other chain id) for StableNet 0: refused', () =>
    failsWith({0x85: proofReply(1, 0, {signature: hexToBytes(proofOf(2, 0).signature)})}, 'SEED_ACCOUNT_SIGNATURE'));
  test('E06 0x85 replayed from another challenge: refused', () =>
    failsWith({0x85: proofReply(1, 1, {entry: entryBytes(entryOf(rowOf(1, 0))), signature: hexToBytes(proofOf(1, 1).signature)})}, 'SEED_ACCOUNT_SIGNATURE'));
  test('E07 0x85 about another account than asked: refused as an unknown reply', () =>
    failsWith({0x85: proofReply(1, 1)}, 'SEED_PROOF'));
  test('E08 0x85 one byte short: refused as an unknown reply', () =>
    failsWith({0x85: proofReply(1, 0).subarray(0, 187)}, 'SEED_PROOF'));

  test('E09 0x82 with a wrong chain id for Ethereum Sepolia: the chain table is refused', () => {
    const reply = chainsReply(); reply[2 + 24 + 9] = other(reply[2 + 24 + 9]);
    return failsWith({0x82: reply}, 'SEED_CHAIN_TABLE');
  });
  test('E10 0x82 without StableNet account 0: refused', () => failsWith({0x82: chainsWith([0, 2, 3]), 0x84: accountsReply(rowsFor([0, 2, 3]))}, 'SEED_CHAIN_TABLE'));
  test('E11 0x82 with active more than most (9 of 8): refused', () => failsWith({0x82: chainsWith([9, 2, 3])}, 'SEED_CHAINS'));
  test('E12 0x84 with a gap (StableNet 1 left out): refused', () => {
    const rows = (vectors.accounts as Row[]).filter(row => !(row.code === 1 && row.index === 1));
    return failsWith({0x84: accountsReply(rows)}, 'SEED_ACCOUNTS');
  });
  test('E13 0x84 that counts other than 0x82 (Bitcoin 2 of 3): refused', () =>
    failsWith({0x84: accountsReply((vectors.accounts as Row[]).filter(row => !(row.code === 3 && row.index === 2)))}, 'SEED_ACCOUNTS'));
  test('E14 0x84 out of order: refused', () => {
    const rows = vectors.accounts as Row[];
    return failsWith({0x84: accountsReply([rows[2], rows[3], rows[0], rows[1], rows[4], rows[5], rows[6]])}, 'SEED_ACCOUNTS');
  });
  test('E15 a reply of another operation (0x84 bytes to 0x82): refused', () => failsWith({0x82: accountsReply()}, 'SEED_CHAINS'));

  // A board of earlier firmware ends the session on 0x82 without a word and keeps the link (device_pilot.c reset_link):
  // the phone sees its reply timeout. It opens a new session, asks the status (op 3) and 0x82 once more.
  const silent = () => { jest.setSystemTime(Date.now() + 8_500); return new Error('OWNER_DISCONNECTED'); };
  test('E16 0x82 unanswered on a board of earlier firmware (link lost at once): status answers, 0x82 again not, so not supported', async () => {
    await open('accounts', boardSession({0x82: [new Error('OWNER_DISCONNECTED'), new Error('OWNER_DISCONNECTED')]}));
    await press('보드 연결해 체인 읽기');
    expect(text()).toContain('이 보드는 체인별 계정을 지원하지 않습니다');
    expect(message).toContain('받기, 결제, 반납은 그대로 쓸 수 있습니다');
    expect([reopened, asked.filter(bytes => bytes[0] === 0x82).length]).toEqual([1, 2]);
    expect(button('보드 연결해 다시 확인')).toBeDefined();
  });
  test('E17 0x82 unanswered for the whole reply time (the firmware\'s silent session end): not supported', async () => {
    await open('accounts', boardSession({0x82: [silent, silent]}));
    await press('보드 연결해 체인 읽기');
    expect(text()).toContain('이 보드는 체인별 계정을 지원하지 않습니다');
    expect(reopened).toBe(1);
  });
  test('E17b no new session opens after 0x82: a connection failure, not "not supported"', async () => {
    reopenFails = true;
    await open('accounts', boardSession({0x82: silent}));
    await press('보드 연결해 체인 읽기');
    expect(text()).not.toContain('이 보드는 체인별 계정을 지원하지 않습니다');
    expect(message).toBe(boardFailure(new Error('OWNER_DISCONNECTED')));
  });
  test('E17c 0x82 answered in the new session (the first link was lost): the chains are read', async () => {
    await open('accounts', boardSession({0x82: [new Error('OWNER_DISCONNECTED'), chainsReply()], 0x84: accountsReply()}));
    await press('보드 연결해 체인 읽기');
    expect([text().includes('계정 3개 · Signet BTC'), message, reopened]).toEqual([true, '', 1]);
  });
  test('E18 a chain code this app does not know (9) is left out, not shown', async () => {
    const later = concat(Uint8Array.of(0x82, 4), chainsReply().subarray(2), Uint8Array.of(9, 1), new Uint8Array(20), Uint8Array.of(0, 8));
    await open('accounts', boardSession({...correct, 0x82: later}));
    await press('보드 연결해 체인 읽기');
    expect(text()).toContain('Bitcoin Signet');
    expect(message).toBe('');
    expect(tree!.root.findAll(node => node.props.variant === 'row' && typeof node.props.run === 'function').map(node => node.props.label))
      .toEqual(['StableNet 테스트넷', 'Ethereum Sepolia', 'Bitcoin Signet']);
  });

  describe('0x83 add an account with SW1', () => {
    const one: [number, number, number] = [1, 2, 3];
    const add = (answer: Answer, proof?: Uint8Array) => {
      const answers: Record<number, Answer> = {0x82: chainsWith(one), 0x84: accountsReply(rowsFor(one)), 0x7f: statusBytes(0), 0x83: answer};
      if (proof) answers[0x85] = proof;
      return boardSession(answers);
    };

    test('A01 correct: SW1 opens StableNet 1, the board entry is proven, shown without QR', async () => {
      challenges = [challengeOf(1, 1)];
      await open('accounts', add(concat(Uint8Array.of(0x83), entryBytes(entryOf(rowOf(1, 1)))), proofReply(1, 1)));
      await press('보드 연결해 체인 읽기');
      await press('StableNet 테스트넷');
      await press('보드에서 1번 계정 열기');
      expect(waits[0]).toContain('PIN은 묻지 않습니다');
      expect(bytesToHex(asked.find(bytes => bytes[0] === 0x83)!, false)).toBe('830100000001');
      expect(message).toBe('StableNet 테스트넷 1번 계정을 열었습니다.');
      expect(text()).toContain('2개 / 8개');
      expect(text()).toContain(seedAddress(entryOf(rowOf(1, 1))));
      expect(tree!.root.findAll(node => node.props.testID === 'seed-account-not-yet-1-1')).not.toHaveLength(0);
    });
    test('A02 SW2: the board answers one zero byte, nothing changes', async () => {
      await open('accounts', add(Uint8Array.of(0)));
      await press('보드 연결해 체인 읽기');
      await press('StableNet 테스트넷');
      await press('보드에서 1번 계정 열기');
      expect(message).toBe('보드에서 거절했습니다. 바뀐 것은 없습니다.');
      expect(text()).toContain('1개 / 8개');
    });
    test('A03 an entry for another index than asked: refused as an unknown reply', async () => {
      await open('accounts', add(concat(Uint8Array.of(0x83), entryBytes(entryOf(rowOf(1, 0))))));
      await press('보드 연결해 체인 읽기');
      await press('StableNet 테스트넷');
      await press('보드에서 1번 계정 열기');
      expect(message).toBe(seedFailure(new Error('SEED_ADD_REPLY')));
      expect(text()).toContain('1개 / 8개');
    });
    test('A04 the add answer and the proof name different keys: refused as an address', async () => {
      challenges = [challengeOf(1, 1)];
      const otherKey = entryBytes({...entryOf(rowOf(1, 1)), publicKey: hexToBytes(rowOf(1, 0).publicKey)});
      await open('accounts', add(concat(Uint8Array.of(0x83), otherKey), proofReply(1, 1)));
      await press('보드 연결해 체인 읽기');
      await press('StableNet 테스트넷');
      await press('보드에서 1번 계정 열기');
      expect(message).toBe(seedFailure(new Error('SEED_ADDRESS')));
      expect(text()).not.toContain(seedAddress(entryOf(rowOf(1, 1))));
    });
    test('A05 the session ends while SW1 is awaited (no answer): a lost link, nothing shown', async () => {
      await open('accounts', add(new Error('OWNER_DISCONNECTED')));
      await press('보드 연결해 체인 읽기');
      await press('StableNet 테스트넷');
      await press('보드에서 1번 계정 열기');
      expect(message).toBe(boardFailure(new Error('OWNER_DISCONNECTED')));
      expect(text()).toContain('1개 / 8개');
    });
  });
});

describe('the PIN lock in the status bytes (#79)', () => {
  const amount = (units: bigint) => `${units}`;
  const boardPage = async (pinWait: number, returnAddress?: string) => {
    if (tree) await Renderer.act(async () => { tree!.unmount(); });
    const spending = readSpendingStatus(statusBytes(pinWait, returnAddress));
    await Renderer.act(async () => {
      tree = Renderer.create(<BoardPage t={value => value} connected spending={spending} amount={amount} actions={[]} back={() => {}} />);
    });
    return spending;
  };

  test('P01 the waits before the lock: 60, 300, 900 and 3600 s show as minutes left', async () => {
    for (const [wait, shown] of [[60, '1분'], [300, '5분'], [900, '15분'], [3600, '60분']] as const) {
      const spending = await boardPage(wait);
      expect(spending.pinWait).toBe(wait);
      expect(text()).toContain(`PIN 입력 대기 중 · ${shown}`);
      expect(text()).not.toContain('PIN 잠김 ·');
    }
    await boardPage(0);
    expect(text()).not.toContain('PIN 입력 대기 중 ·');
  });
  test('P02 0x7fffffff and 0x7ffffffe: locked, return only', async () => {
    for (const wait of [pinLocked, pinLockedReturned]) {
      await boardPage(wait);
      expect(text()).toContain('PIN 잠김 · 반납만 할 수 있습니다');
      expect(text()).not.toContain('PIN 입력 대기 중 ·');
    }
  });
  test('P03 a status without a return address says so', async () => {
    await boardPage(0, '');
    expect(text()).toContain('반납받을 주소 없음');
  });
  test('P04 the LED guide lists the patterns the PIN lock added (P_PIN_LOCKED "1초씩 세 번", P_PIN_CLEAR "짧게 한 번 뒤 0.3초")', async () => {
    await boardPage(pinLocked);
    const guide = text();
    expect(guide).toContain('아주 짧게 다섯 번');
    expect({lock: guide.includes('"PIN 잠김"') && guide.includes('1초씩 세 번'), clear: guide.includes('PIN 처음부터') && guide.includes('짧게 한 번 뒤 0.3초')})
      .toEqual({lock: true, clear: true});
  });
  test('P05 the payment review of a locked board and of a waiting one', async () => {
    const actions = new Proxy({}, {get: () => () => {}}) as never;
    for (const [wait, title, detail] of [[pinLocked, 'PIN이 잠겼습니다', '반납받을 주소로 보내세요'], [300, 'PIN 입력을 기다려야 합니다', '약 5분 남았습니다']] as const) {
      if (tree) await Renderer.act(async () => { tree!.unmount(); });
      const spending = readSpendingStatus(statusBytes(wait));
      await Renderer.act(async () => {
        tree = Renderer.create(<OrderPayment view={{kind: 'confirm', store: '카페', amount: '4.50 TestUSDC', items: [], block: 'pin-wait', pinWait: spending.pinWait}} actions={actions} />);
      });
      expect([text().includes(title), text().includes(detail)]).toEqual([true, true]);
    }
  });

  const transfer = {token: mockPolicy.asset, payer, to: home, amount: 5n, validBefore: now + 300, nonce: '7'.repeat(64)};
  const returnReply = () => {
    const digest = walletReturnDigestFor(orderTokenName, {token: transfer.token, from: payer, to: home, amount: transfer.amount, validBefore: BigInt(transfer.validBefore), nonce: transfer.nonce});
    const signature = secp256k1.sign(digest, payerKey);
    return concat(Uint8Array.of(0x7b), hexToBytes(home), signature.toCompactRawBytes(), Uint8Array.of(27 + signature.recovery));
  };

  test('P06 a locked board (both values) is asked for the return 0x7b with SW1, and its signature is checked', async () => {
    for (const wait of [pinLocked, pinLockedReturned]) {
      asked = [];
      const session = boardSession({0x7f: statusBytes(wait), 0x7b: returnReply()});
      let prompted = 0;
      await expect(session.signReturn(generation, transfer, () => { prompted++; })).resolves.toMatch(/^[0-9a-f]{130}$/);
      expect([prompted, asked.map(bytes => bytes[0])]).toEqual([1, [0x7f, 0x7b]]);
    }
    // s changed: another signer, refused as the return signature.
    const otherS = flip(returnReply(), 70);
    await expect(boardSession({0x7f: statusBytes(pinLocked), 0x7b: otherS}).signReturn(generation, transfer, () => {})).rejects.toThrow('RETURN_SIGNATURE');
    // r changed to an x with no curve point: the recovery cannot even run, and that too is a return signature refused.
    const otherR = flip(returnReply(), 30);
    const error = await boardSession({0x7f: statusBytes(pinLocked), 0x7b: otherR}).signReturn(generation, transfer, () => {}).catch(caught => caught as Error);
    expect([(error as Error).message, boardFailure(error)]).toEqual(['RETURN_SIGNATURE', boardFailure(new Error('RETURN_SIGNATURE'))]);
  });
  test('P06b a send (0x80) whose signature has an r with no curve point: SEND_SIGNATURE', async () => {
    const to = '0x' + 'f1'.repeat(20), sendTransfer = {...transfer, to};
    const digest = walletReturnDigestFor(orderTokenName, {token: transfer.token, from: payer, to, amount: transfer.amount, validBefore: BigInt(transfer.validBefore), nonce: transfer.nonce});
    const signature = secp256k1.sign(digest, payerKey);
    const reply = concat(Uint8Array.of(0x80), hexToBytes(to), signature.toCompactRawBytes(), Uint8Array.of(27 + signature.recovery));
    const sending = concat(statusBytes(0), Uint8Array.of(1));
    await expect(boardSession({0x7f: sending, 0x80: reply}).signSend(generation, sendTransfer, () => {})).resolves.toMatch(/^[0-9a-f]{130}$/);
    await expect(boardSession({0x7f: sending, 0x80: flip(reply, 30)}).signSend(generation, sendTransfer, () => {})).rejects.toThrow('SEND_SIGNATURE');
  });
  test('P07 a locked board: PIN change, reset, return address and send stop in the app; nothing is sent', async () => {
    for (const wait of [pinLocked, pinLockedReturned]) {
      asked = [];
      const session = boardSession({0x7f: statusBytes(wait)});
      await expect(session.changePin(generation, payer, () => {})).rejects.toThrow('PIN_LOCKED');
      await expect(session.resetBoard(generation, payer, () => {})).rejects.toThrow('PIN_LOCKED');
      await expect(session.signSend(generation, {...transfer, to: '0x' + 'f1'.repeat(20)}, () => {})).rejects.toThrow('PIN_LOCKED');
      expect(asked.every(bytes => bytes[0] === 0x7f)).toBe(true);
    }
  });
  test('P08 a waiting board (3600 s): PIN change and return stop with the wait message', async () => {
    const session = boardSession({0x7f: statusBytes(3600)});
    await expect(session.changePin(generation, payer, () => {})).rejects.toThrow('ORDER_PIN_WAIT');
    await expect(session.signReturn(generation, transfer, () => {})).rejects.toThrow('ORDER_PIN_WAIT');
  });

  test('C01 PIN change 0x8a correct: one byte out, the operation back, the page says it changed', async () => {
    const session = boardSession({0x7f: statusBytes(0), 0x8a: Uint8Array.of(0x8a)});
    await open('pin', session, readSpendingStatus(statusBytes(0)));
    expect(text()).toContain('1234, 9876처럼 이어지는 숫자는 새 PIN으로 받지 않습니다');
    await press('보드에서 PIN 바꾸기');
    expect(message).toBe('보드의 PIN을 바꿨습니다.');
    expect(asked.filter(bytes => bytes[0] === 0x8a).map(bytes => [...bytes])).toEqual([[0x8a]]);
    expect(waits[0]).toContain('지금 PIN, 새 PIN, 새 PIN을 한 번 더');
  });
  test('C02 PIN change refused with SW2 (zero byte): nothing changed', async () => {
    await open('pin', boardSession({0x7f: statusBytes(0), 0x8a: Uint8Array.of(0)}), readSpendingStatus(statusBytes(0)));
    await press('보드에서 PIN 바꾸기');
    expect(message).toBe('보드에서 거절했습니다. 바뀐 것은 없습니다.');
  });
  // A wrong current PIN, a weak new PIN or two new PINs that differ: the board ends the session without an answer
  // (device_pilot.c spending_button). The phone reads the status in a new session and says what it can.
  const pinSilent = (after: number) => boardSession({0x7f: [statusBytes(0), statusBytes(after)], 0x8a: new Error('OWNER_DISCONNECTED')});
  test('C03 PIN change ended silently, no wait after it: the likely causes, not "no answer"', async () => {
    await open('pin', pinSilent(0), readSpendingStatus(statusBytes(0)));
    await press('보드에서 PIN 바꾸기');
    expect(message).toBe(boardFailure(new Error('PIN_NOT_CHANGED')));
    expect(message).toContain('지금 PIN이 틀렸거나');
    expect(message).toContain('보드가 받지 않는 숫자');
    expect([reopened, asked.filter(bytes => bytes[0] === 0x7f).length]).toEqual([1, 2]);
  });
  test('C03b PIN change ended silently, a PIN wait after it: the wrong PIN is named by the wait', async () => {
    await open('pin', pinSilent(60), readSpendingStatus(statusBytes(0)));
    await press('보드에서 PIN 바꾸기');
    expect(message).toBe(boardFailure(new Error('ORDER_PIN_WAIT')));
  });
  test('C03c PIN change ended silently, locked after it: the lock is said', async () => {
    await open('pin', pinSilent(pinLocked), readSpendingStatus(statusBytes(0)));
    await press('보드에서 PIN 바꾸기');
    expect(message).toBe(boardFailure(new Error('PIN_LOCKED')));
  });
  test('C03d PIN change ended silently and the board cannot be reached again: the connection failure stands', async () => {
    reopenFails = true;
    await open('pin', pinSilent(0), readSpendingStatus(statusBytes(0)));
    await press('보드에서 PIN 바꾸기');
    expect(message).toBe('보드의 답을 받지 못했습니다. 다시 연결해 상태를 확인하세요.');
  });
  test('C04 PIN change on a board whose status says locked: the page offers only the return', async () => {
    await open('pin', boardSession({0x7f: statusBytes(pinLocked)}), readSpendingStatus(statusBytes(pinLocked)));
    expect(text()).toContain('PIN이 잠겼습니다');
    expect([button('보드에서 PIN 바꾸기'), !!button('반납으로')]).toEqual([undefined, true]);
  });
  test('C05 PIN change with a reply longer than the operation: refused', async () => {
    await open('pin', boardSession({0x7f: statusBytes(0), 0x8a: Uint8Array.of(0x8a, 0)}), readSpendingStatus(statusBytes(0)));
    await press('보드에서 PIN 바꾸기');
    expect(message).toBe(boardFailure(new Error('BOARD_REPLY')));
  });

  test('R02 after the return address is stored, 내 보드 gets the status read again (address saved)', async () => {
    const withoutAddress: WalletStorage = {...base, spendingBoard: {...base.spendingBoard!, returnAddress: undefined}};
    const session = boardSession({0x7f: [statusBytes(0, ''), statusBytes(0)], 0x7a: concat(Uint8Array.of(0x7a), hexToBytes(home))});
    await open('return-address', session, readSpendingStatus(statusBytes(0, '')), withoutAddress);
    for (const label of ['원래 지갑 주소', '원래 지갑 주소 다시'])
      await Renderer.act(async () => { tree!.root.findAll(node => node.props.accessibilityLabel === label && typeof node.props.onChangeText === 'function')[0].props.onChangeText(home); });
    await press('주소 확인');
    await press('보드에 저장');
    expect(message).toBe('보드에 반납받을 주소를 저장했습니다.');
    expect(statusRead.map(limits => limits.returnAddress)).toEqual([home]);
    if (tree) await Renderer.act(async () => { tree!.unmount(); });
    await Renderer.act(async () => {
      tree = Renderer.create(<BoardPage t={value => value} connected spending={statusRead[0]} amount={units => `${units}`} actions={[]} back={() => {}} />);
    });
    expect(text()).toContain('반납받을 주소 저장됨');
  });
  test('R01 status bytes the app must not read: a third state byte, a 72nd byte other than 1, an empty account', () => {
    const bad = [flip(statusBytes(0), 1).map((value, i) => i === 1 ? 2 : value), concat(statusBytes(0), Uint8Array.of(2)),
      concat(Uint8Array.of(0x7f, 0), new Uint8Array(69))];
    for (const bytes of bad) expect(() => readSpendingStatus(bytes)).toThrow('SPENDING_STATUS');
  });
});
