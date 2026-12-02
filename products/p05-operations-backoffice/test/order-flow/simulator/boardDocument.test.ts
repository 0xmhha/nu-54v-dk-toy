// The board document stand-in (../app/boardDocument.ts and its place in SendStandIn): the simulation's app takes it as
// the app takes a real board's document, the simulation's bundler alone trusts its authority, and the phone's link
// reads the reply the stand-in makes as one message after the board's own status.
import {execFileSync} from 'node:child_process';
import {join, resolve} from 'node:path';
import {bigToBytes, concat, encodeV2StreamFrame, hexToBytes, paymentToken, V2Journal, V2Link, V2StreamDecoder} from '@nu54/protocol';
import {readBoardDocument, readStatusOf} from '../../../../p02-user-app/src/wallet/ownerWire';
import {enrollmentAuthorities} from '../../../../p02-user-app/src/wallet/boardEnrollment';
import {boardCertificate, boardDocument, boardSPKI, simulationAuthority} from '../app/boardDocument';
import {SendStandIn} from '../app/boardSend';
import {approvedEnrollmentAuthorities} from './enrollmentAuthorityDeployment';

const app = resolve(__dirname, '../../../../p02-user-app');
const device = 'd1'.repeat(32);
const status = (state: number, generation: bigint) =>
  concat(Uint8Array.of(3, state, 2, 1, 0), bigToBytes(generation, 8), hexToBytes(device), new Uint8Array(32).fill(state === 1 ? 9 : 0));
const now = BigInt(Math.floor(Date.now() / 1000));

test("the simulation's bundle trusts the stand-in's authority, and the app takes its documents", () => {
  expect(approvedEnrollmentAuthorities).toEqual([simulationAuthority]);
  expect(enrollmentAuthorities(approvedEnrollmentAuthorities)).toEqual([simulationAuthority]);
  for (const [state, generation] of [[0, 0n], [1, 1n], [4, 2n]] as const) {
    const raw = status(state, generation);
    const document = readBoardDocument(boardDocument(raw), {authorities: [simulationAuthority], peer: {leaf: boardCertificate, fingerprint: boardSPKI},
      status: readStatusOf(raw), now});
    expect(document.generation).toBe(state === 1 ? generation : generation + 1n);
  }
});

test("only the simulation's bundler puts the stand-in authority in place of the app's file", () => {
  const ask = (config: string) => execFileSync(process.execPath, ['-e', `
    const config = require(${JSON.stringify(config)});
    const context = {originModulePath: ${JSON.stringify(join(app, 'src/wallet/boardEnrollment.ts'))}, resolveRequest: () => "the app's own file"};
    const found = config.resolver.resolveRequest(context, './enrollmentAuthorityDeployment.ts', 'android');
    process.stdout.write(typeof found === 'string' ? found : found.filePath);`], {cwd: app, encoding: 'utf8'});
  expect(ask(join(app, 'metro.config.js'))).toBe("the app's own file");
  expect(ask(join(__dirname, 'metro.config.js'))).toBe(join(__dirname, 'enrollmentAuthorityDeployment.ts'));
});

test('the stand-in answers the document after the board status as the next message of the session', () => {
  const epoch = new Uint8Array(16).fill(7), phone = new Uint8Array(32).fill(5);
  const toBoard = new V2Link('management', 'owner', epoch, hexToBytes(boardSPKI), new V2Journal(16));
  const board = new V2Link('management', 'board', epoch, phone, new V2Journal(16));
  const sends = new SendStandIn(paymentToken({contract: '0x' + '3'.repeat(40), asset: '0x' + '2'.repeat(40)} as never));
  const at = () => now;
  const ask = (payload: Uint8Array) => {
    const frames = toBoard.send({command: 'manage', id: new Uint8Array(16).fill(payload[0]), expires: now + 8n, payload});
    return sends.phone(concat(...frames.map(frame => encodeV2StreamFrame(frame))));
  };
  const read = (bytes: Uint8Array) => {
    const replies: Uint8Array[] = [];
    new V2StreamDecoder().feed(bytes, frame => { const reply = toBoard.receive(frame, at()); if (reply) replies.push(reply.request.payload); });
    return replies;
  };
  sends.phone(Uint8Array.of(1)); // the route byte of the link
  // The board's own status goes through.
  const asked = ask(Uint8Array.of(3));
  expect(asked.answer).toBeUndefined();
  let request: {id: Uint8Array; expires: bigint} | undefined;
  new V2StreamDecoder().feed(asked.forward, frame => { const got = board.receive(frame, at()); if (got) request = got.request; });
  const reply = board.send({command: 'reply', id: request!.id, expires: request!.expires, payload: status(0, 0n)});
  expect(read(sends.board(concat(...reply.map(frame => encodeV2StreamFrame(frame)))))).toEqual([status(0, 0n)]);
  // The document is answered here, in several frames, and never reaches the board process.
  const document = ask(Uint8Array.of(0x86));
  expect(document.forward).toHaveLength(0);
  const [payload] = read(document.answer!);
  expect(readBoardDocument(payload, {authorities: [simulationAuthority], peer: {leaf: boardCertificate, fingerprint: boardSPKI},
    status: readStatusOf(status(0, 0n)), now}).generation).toBe(1n);
});

test('the stand-in echoes the registration progress offer and tells the proof SW1 once, in line with the session', () => {
  const epoch = new Uint8Array(16).fill(9), phone = new Uint8Array(32).fill(5), at = () => now;
  const toBoard = new V2Link('management', 'owner', epoch, hexToBytes(boardSPKI), new V2Journal(16));
  const board = new V2Link('management', 'board', epoch, phone, new V2Journal(16));
  const sends = new SendStandIn(paymentToken({contract: '0x' + '3'.repeat(40), asset: '0x' + '2'.repeat(40)} as never));
  sends.phone(Uint8Array.of(1));
  const toPhone = (payload: Uint8Array, request: {id: Uint8Array; expires: bigint}) =>
    sends.board(concat(...board.send({command: 'reply', id: request.id, expires: request.expires, payload}).map(frame => encodeV2StreamFrame(frame))));
  const read = (bytes: Uint8Array) => {
    const got: {command: string; payload: Uint8Array}[] = [];
    new V2StreamDecoder().feed(bytes, frame => { const reply = toBoard.receive(frame, at()); if (reply) got.push({command: reply.request.command, payload: reply.request.payload}); });
    return got;
  };
  const ask = (command: 'manage' | 'clock', payload: Uint8Array, n: number) => {
    const out = sends.phone(concat(...toBoard.send({command, id: new Uint8Array(16).fill(n), expires: now + 8n, payload}).map(frame => encodeV2StreamFrame(frame))));
    let request: {id: Uint8Array; expires: bigint} | undefined;
    new V2StreamDecoder().feed(out.forward, frame => { const got = board.receive(frame, at()); if (got) request = got.request; });
    return {out, request};
  };
  const asked = ask('manage', Uint8Array.of(3), 1);
  expect(read(toPhone(status(0, 0n), asked.request!))).toHaveLength(1);
  const offer = concat(Uint8Array.of(0x76), bigToBytes(1n, 8));
  const offered = ask('manage', offer, 2);
  expect(offered.out.forward).toHaveLength(0);
  const [echo] = read(offered.out.answer!);
  expect(echo.payload).toEqual(offer);
  toBoard.acceptApprovalProgressOffer(echo.payload, 1n);
  const begin = ask('manage', concat(Uint8Array.of(1, 1), phone), 3);
  expect(read(toPhone(new Uint8Array(130).fill(1), begin.request!))).toHaveLength(1);
  const clock = ask('clock', concat(Uint8Array.of(0x81), bigToBytes(now, 8)), 4);
  expect(read(clock.out.answer!)[0].payload[1]).toBe(5);
  const proof = ask('manage', concat(Uint8Array.of(2), new Uint8Array(295).fill(7)), 5);
  expect(proof.request).toBeDefined();
  const [progress] = read(sends.pinStarted()!);
  expect(progress).toEqual({command: 'approval.progress', payload: concat(Uint8Array.of(1), bigToBytes(1n, 8))});
  expect(sends.pinStarted()).toBeUndefined();
  expect(read(toPhone(new Uint8Array(77).fill(3), proof.request!)).map(entry => entry.command)).toEqual(['reply']);
});

test('the stand-in answers the time sent during a registration, and the rest of the session lines up again', () => {
  const epoch = new Uint8Array(16).fill(8), phone = new Uint8Array(32).fill(5), at = () => now;
  const toBoard = new V2Link('management', 'owner', epoch, hexToBytes(boardSPKI), new V2Journal(16));
  const board = new V2Link('management', 'board', epoch, phone, new V2Journal(16));
  const sends = new SendStandIn(paymentToken({contract: '0x' + '3'.repeat(40), asset: '0x' + '2'.repeat(40)} as never));
  sends.phone(Uint8Array.of(1));
  const toPhone = (payload: Uint8Array, request: {id: Uint8Array; expires: bigint}) =>
    sends.board(concat(...board.send({command: 'reply', id: request.id, expires: request.expires, payload}).map(frame => encodeV2StreamFrame(frame))));
  const read = (bytes: Uint8Array) => {
    const replies: Uint8Array[] = [];
    new V2StreamDecoder().feed(bytes, frame => { const reply = toBoard.receive(frame, at()); if (reply) replies.push(reply.request.payload); });
    return replies;
  };
  const ask = (command: 'manage' | 'clock', payload: Uint8Array, n: number) => {
    const out = sends.phone(concat(...toBoard.send({command, id: new Uint8Array(16).fill(n), expires: now + 8n, payload}).map(frame => encodeV2StreamFrame(frame))));
    let request: {id: Uint8Array; expires: bigint} | undefined;
    new V2StreamDecoder().feed(out.forward, frame => { const got = board.receive(frame, at()); if (got) request = got.request; });
    return {out, request};
  };
  const begin = ask('manage', concat(Uint8Array.of(1, 1), phone), 1);
  expect(read(toPhone(new Uint8Array(130).fill(1), begin.request!))).toHaveLength(1);
  const clock = ask('clock', concat(Uint8Array.of(0x81), bigToBytes(now, 8)), 2);
  expect(clock.out.forward).toHaveLength(0);
  const [answer] = read(clock.out.answer!);
  expect([answer.length, answer[0], answer[1]]).toEqual([30, 0x81, 5]);
  // The proof reaches the board process as its next message, and its reply reaches the phone as the next one.
  const proof = ask('manage', Uint8Array.of(2, 0), 3);
  expect(proof.request).toBeDefined();
  expect(read(toPhone(new Uint8Array(77).fill(3), proof.request!))).toHaveLength(1);
});
