import assert from "node:assert/strict";
import test from "node:test";
import { bytesToHex, hexToBytes } from "../src/bytes.ts";
import {
  clockRequest, clockSettled, encodeClock, readClock, V2_CLOCK_OP, V2Journal, V2Link, type V2ClockResult, type V2Request,
} from "../src/transport-v2.ts";

// The values of the C side: packages/protocol/c/test/test_transport_v2.c (clock_reaches_a_late_board) for the request
// and the link, products/p01-device-firmware/test/test_clock_sync.c (test_the_rule) for the reply.
const real = 1_800_000_000n, day = 86_400n;
const epoch = Uint8Array.of(1, ...new Uint8Array(15)), next = Uint8Array.of(2, ...new Uint8Array(15));
const peer = Uint8Array.of(3, ...new Uint8Array(31));
const id = Uint8Array.of(9, ...new Uint8Array(15));
const time = "810000000" + "06b49d200";
const clock = clockRequest(real, id);
const pair = (journal = new V2Journal(4), session = epoch) => ({
  owner: new V2Link("management", "owner", session, peer, new V2Journal(4)),
  board: new V2Link("management", "board", session, peer, journal),
});
const deliver = (board: V2Link, frames: Uint8Array[], now: bigint) => frames.map(frame => board.receive(frame, now)).at(-1);

test("the request body and the command code are those of the C side", () => {
  assert.equal(V2_CLOCK_OP, 0x81);
  assert.equal(bytesToHex(encodeClock(real), false), time);
  assert.deepEqual(clock, { command: "clock", id, expires: real + 90n, payload: hexToBytes(time) });
  const { owner } = pair();
  const frames = owner.send(clock);
  assert.equal(frames.length, 1);
  assert.equal(frames[0][22], 8); // the command code on the wire
  // epoch, sequence 0, fragment 0 of 1, then the body: command, request ID, expiry, payload.
  assert.equal(bytesToHex(frames[0], false),
    "01" + "00".repeat(15) + "00000000" + "0001" + "08" + "09" + "00".repeat(15) + "000000006b49d25a" + time);
  for (const bad of [0n, -1n, 2n ** 64n - 90n, 5 as unknown as bigint]) assert.throws(() => encodeClock(bad), /clock time/);
  assert.doesNotThrow(() => encodeClock(2n ** 64n - 91n));
});

test("the reply is read as the firmware writes it", () => {
  const written = "8101" + "0102030405060708" + "0102030405060718" + "0000000000003039" + "0a0b0c0d";
  assert.deepEqual(readClock(hexToBytes(written)),
    { result: "moved", earliest: 0x0102030405060708n, latest: 0x0102030405060718n, grantEnd: 12345n, laterDays: 0x0a0b0c0d });
  const results: V2ClockResult[] = ["moved", "not-forward", "past-end", "late", "button"];
  results.forEach((result, index) => {
    const reply = hexToBytes(written);
    reply[1] = index + 1;
    assert.equal(readClock(reply).result, result);
  });
  const reply = hexToBytes(written);
  for (const result of [0, 6, 255]) assert.throws(() => readClock(Uint8Array.from(reply, (byte, at) => at === 1 ? result : byte)), /CLOCK_REPLY/);
  assert.throws(() => readClock(Uint8Array.from(reply, (byte, at) => at === 0 ? 0x80 : byte)), /CLOCK_REPLY/);
  assert.throws(() => readClock(reply.subarray(0, 29)), /CLOCK_REPLY/);
  assert.throws(() => readClock(Uint8Array.of(...reply, 0)), /CLOCK_REPLY/);
  assert.throws(() => readClock(new Uint8Array()), /CLOCK_REPLY/);
  // The count stops at its maximum.
  assert.equal(readClock(hexToBytes(written.slice(0, 52) + "ffffffff")).laterDays, 0xffffffff);
});

test("moved is done, and not-forward is done when the board is not more than 2 seconds below the time sent", () => {
  const answer = (result: V2ClockResult, earliest: bigint) => ({ result, earliest, latest: earliest + 5n, grantEnd: real + day, laterDays: 0 });
  assert(clockSettled(real, answer("moved", real)));
  assert(clockSettled(real, answer("not-forward", real + 3600n)));
  assert(clockSettled(real, answer("not-forward", real)));
  assert(clockSettled(real, answer("not-forward", real - 2n)));
  assert(!clockSettled(real, answer("not-forward", real - 3n)));
  for (const result of ["past-end", "late", "button"] as const) assert(!clockSettled(real, answer(result, real + 3600n)));
});

test("the time command reaches a board however late its clock is, and no other command does", () => {
  const manage: V2Request = { ...clock, command: "manage" };
  for (const late of [0n, 5n, 600n, 3n * 3600n, 3n * day, 31n * day]) {
    const taken = pair();
    const got = deliver(taken.board, taken.owner.send(clock), real - late);
    assert.equal(got?.disposition, "new");
    assert.deepEqual(got?.request, clock);
    // The same bytes as an ordinary management request are refused once the board is 211 s late.
    const other = pair();
    const frames = other.owner.send(manage);
    if (late <= 210n) assert.equal(deliver(other.board, frames, real - late)?.disposition, "new");
    else assert.throws(() => deliver(other.board, frames, real - late), /expiry/);
  }
  // The answer carries the request's ID and expiry, and the owner takes it at its own time.
  const { owner, board } = pair();
  deliver(board, owner.send(clock), real - 3n * day);
  const reply: V2Request = { ...clock, command: "reply", payload: new Uint8Array(30) };
  assert.deepEqual(owner.receive(board.send(reply)[0], real + 1n)?.request, reply);
  assert.doesNotThrow(() => owner.send({ ...clock, command: "manage", id: Uint8Array.of(8, ...new Uint8Array(15)) }));
});

test("a time command that has ended, or is replayed, is refused like any other request", () => {
  const ended = pair();
  assert.throws(() => deliver(ended.board, ended.owner.send(clock), real + 90n), /expiry/);
  // Its frame is bound to its session and its place in it: refused a second time there and in a later session.
  const journal = new V2Journal(4);
  const first = pair(journal);
  const frames = first.owner.send(clock);
  assert.equal(deliver(first.board, frames, real - 3n * day)?.disposition, "new");
  assert.throws(() => first.board.receive(frames[0], real - 3n * day));
  assert.throws(() => pair(journal, next).board.receive(frames[0], real - 3n * day), /epoch/);
});

test("only the owner sends the time command, and only on the management route", () => {
  assert.throws(() => pair().board.send(clock), /role/);
  assert.throws(() => new V2Link("payment", "terminal", epoch, peer, new V2Journal(1)).send(clock), /role/);
  assert.throws(() => new V2Link("nearby", "customer", epoch, peer, new V2Journal(1)).send(clock), /role/);
  // A terminal that writes the command code into a frame of its own is refused by the board.
  const terminal = new V2Link("payment", "terminal", epoch, peer, new V2Journal(1));
  const board = new V2Link("payment", "board", epoch, peer, new V2Journal(4));
  const [frame] = terminal.send({ ...clock, command: "pay.prepare" });
  frame[22] = 8;
  assert.throws(() => board.receive(frame, real), /role/);
});

test("however far ahead it ends, its record leaves the journal as early as any other's", () => {
  const journal = new V2Journal(4);
  const far = (index: number): V2Request => ({ ...clock, id: Uint8Array.of(9, index, ...new Uint8Array(14)), expires: 2n ** 64n - 1n });
  // More of them than the journal has places, ten minutes apart, are all taken.
  for (let index = 0; index < 6; index++) {
    const { owner, board } = pair(journal);
    assert.equal(deliver(board, owner.send(far(index + 1)), real - 3n * day + BigInt(index) * 601n)?.disposition, "new");
  }
  // Within that time the same request is still known: the same bytes again are a retry.
  const { owner, board } = pair(journal);
  assert.equal(deliver(board, owner.send(far(6)), real - 3n * day + 5n * 601n + 599n)?.disposition, "resume");
});
