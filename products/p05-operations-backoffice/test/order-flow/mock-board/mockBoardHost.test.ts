// The simulator host (../simulator/host.test.ts) with one addition: a reply of the board process can be changed on
// its way to the phone, so that the app on the emulator meets the error values of a board as well as its correct ones.
// The board process is the firmware compiled for the host (../board/board_host.c); with no change asked for, every
// byte the phone gets is the board's own. scripts/simulate_user_app_mock_board.py starts this and asks for changes
// over http://127.0.0.1:8791/mock. Nothing here is a check, and nothing here is used by the order flow tests.
import * as http from 'node:http';
import {concat, encodeV2StreamFrame, V2StreamDecoder} from '@nu54/protocol';
import {Board} from '../app/board';
import '../simulator/host.test';

/**
 * One change to the reply to operation `op` (the first payload byte of the phone's request):
 * `flip` xors 1 into payload byte `at` (negative counts from the end), `set` writes `value` at `at`, `replace` sends
 * `value` as the whole payload, `end` ends the board's session without a word and keeps the Bluetooth link (as the
 * firmware's reset_link does), and `drop` ends the Bluetooth link. `once` removes it after one use.
 */
type Change = {op: number; kind: 'flip' | 'set' | 'replace' | 'end' | 'drop'; at?: number; value?: number[]; once?: boolean};
const changes: Change[] = [];
const seen: {asked: number; length: number; change?: string}[] = [];
const frameHead = 22, chunk = 192, replyCommand = 5;

type Mocked = {parts: Uint8Array[]};
const board = Board.prototype as unknown as {speak(bytes: Uint8Array): void; connect(epoch: Buffer, phone: string): Promise<boolean>};
const speak = board.speak, connect = board.connect;
const stateOf = (self: object) => ((self as {mocked?: Mocked}).mocked ??= {parts: []});

/** The fragments of one message again, with the epoch and sequence number of the original. */
function fragments(first: Uint8Array, body: Uint8Array) {
  const count = Math.ceil(body.length / chunk), out: Uint8Array[] = [];
  for (let index = 0; index < count; index++) {
    const part = body.subarray(index * chunk, (index + 1) * chunk);
    const frame = new Uint8Array(frameHead + part.length);
    frame.set(first.subarray(0, 20));
    frame[20] = index;
    frame[21] = count;
    frame.set(part, frameHead);
    out.push(encodeV2StreamFrame(frame));
  }
  return out;
}

function rewrite(self: Board, parts: Uint8Array[]): Uint8Array[] {
  const body = concat(...parts.map(part => part.subarray(frameHead)));
  const asked = (self.sends as unknown as {asked: number}).asked;
  const record: {asked: number; length: number; change?: string} = {asked, length: body.length - 25};
  seen.push(record);
  if (seen.length > 200) seen.shift();
  const found = body[0] === replyCommand ? changes.findIndex(change => change.op === asked) : -1;
  if (found < 0) return parts.map(part => encodeV2StreamFrame(part));
  const change = changes[found];
  if (change.once) changes.splice(found, 1);
  record.change = JSON.stringify(change);
  if (change.kind === 'end') { (self as unknown as {write(line: string): void}).write('close'); return []; }
  if (change.kind === 'drop') { self.drop(); return []; }
  let payload = body.slice(25);
  const at = (change.at ?? 0) < 0 ? payload.length + change.at! : change.at ?? 0;
  if (change.kind === 'flip') payload[at] ^= 1;
  else if (change.kind === 'set') payload.set(change.value!, at);
  else payload = Uint8Array.from(change.value!);
  return fragments(parts[0], concat(body.subarray(0, 25), payload));
}

board.speak = function (this: Board, bytes: Uint8Array) {
  const state = stateOf(this), out: Uint8Array[] = [];
  // Every call carries whole frames (SendStandIn.board); a message of several frames spans calls.
  new V2StreamDecoder().feed(bytes, frame => {
    state.parts.push(frame);
    if (frame[20] + 1 < frame[21]) return;
    out.push(...rewrite(this, state.parts.splice(0)));
  });
  if (out.length) speak.call(this, concat(...out));
};
board.connect = function (this: Board, epoch: Buffer, phone: string) {
  stateOf(this).parts = [];
  return connect.call(this, epoch, phone);
};

const control = http.createServer((request, reply) => {
  let raw = '';
  request.setEncoding('utf8').on('data', text => { raw += text; }).on('end', () => {
    reply.setHeader('Content-Type', 'application/json');
    if (request.headers.origin) { reply.statusCode = 403; reply.end(); return; }
    try {
      if (request.method === 'POST') {
        const asked = JSON.parse(raw || '{}') as {changes?: Change[]};
        changes.splice(0, changes.length, ...(asked.changes ?? []));
        seen.splice(0);
      }
      reply.end(JSON.stringify({changes, seen}));
    } catch (error) {
      reply.end(JSON.stringify({error: (error as Error).message}));
    }
  });
});
control.listen(8791, '127.0.0.1');
afterAll(() => { control.closeAllConnections(); control.close(); });
