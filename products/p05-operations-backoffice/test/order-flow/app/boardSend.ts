// What the firmware does not know yet, played between the phone and the board process: the status says the
// board can send, and a transfer to another address (0x80) is answered here with the board's own key.
// The board's enrollment document (0x86) is answered here too (boardDocument.ts), and so is the phone's time sent
// during a registration (CLOCK between the registration's begin and its proof, firmware 0f37830f): the board process
// of this branch does not hold it, so the answer is `button` (5), "applied when the registration completes", and the
// sequence numbers of the rest of that session are moved by the one message the board process never saw. Likewise the
// registration's progress offer (0x76 before its begin) is echoed here, and the SW1 of its proof is told to the phone
// with one APPROVAL_PROGRESS (firmware 0b83272b).
// The real firmware core answers everything else. Remove this when the firmware signs sends.
import {boardDocument} from './boardDocument';
import {bytesToBig, bytesToHex, concat, encodeV2StreamFrame, fromBoard, recoverSigner, type PaymentToken, V2StreamDecoder, walletReturnDigestFor} from '@nu54/protocol';

const clockCommand = 8, clockOperation = 0x81, manageCommand = 1, progressCommand = 6, progressOffer = 0x76;
const statusOperation = 0x7f, sendOperation = 0x80, documentOperation = 0x86, ownerStatusOperation = 3, replyCommand = 5, frameHead = 22, bodyHead = 25, chunk = 192;
type Transfer = {token: string; to: string; amount: bigint; validBefore: bigint; nonce: string};
type Frame = {epoch: Uint8Array; sequence: number; head: Uint8Array; payload: Uint8Array};

/** A frame that carries a whole request or reply. Longer ones are none of the operations played here. */
function whole(frame: Uint8Array): Frame | undefined {
  if (frame[20] !== 0 || frame[21] !== 1 || frame.length < frameHead + bodyHead) return undefined;
  return {epoch: frame.slice(0, 16), sequence: new DataView(frame.buffer, frame.byteOffset).getUint32(16), head: frame.slice(frameHead, frameHead + bodyHead),
    payload: frame.slice(frameHead + bodyHead)};
}
/** The frame with its sequence number moved by `by`. */
function renumber(frame: Uint8Array, by: number) {
  if (!by) return frame;
  const moved = frame.slice();
  const view = new DataView(moved.buffer);
  view.setUint32(16, view.getUint32(16) + by);
  return moved;
}
/** One message of `body` (head and payload) in as many frames as it takes, with one sequence number. */
function message(epoch: Uint8Array, sequence: number, body: Uint8Array) {
  const number = new Uint8Array(4), count = Math.ceil(body.length / chunk);
  new DataView(number.buffer).setUint32(0, sequence);
  return concat(...Array.from({length: count}, (_, index) =>
    encodeV2StreamFrame(concat(epoch, number, Uint8Array.of(index, count), body.subarray(index * chunk, (index + 1) * chunk)))));
}
function build({epoch, sequence, head, payload}: Frame) {
  const number = new Uint8Array(4);
  new DataView(number.buffer).setUint32(0, sequence);
  return encodeV2StreamFrame(concat(epoch, number, Uint8Array.of(0, 1), head, payload));
}

export class SendStandIn {
  constructor(private readonly token: PaymentToken) {}
  /** Whether the board says it can send. */
  able = true;
  private fromPhone = new V2StreamDecoder();
  private fromBoard = new V2StreamDecoder();
  private routed = false;
  private asked = 0;
  private replies = 0;
  private limits = {perPayment: 0n, left: 0n};
  private spent = 0n;
  private waiting?: {frame: Frame; transfer: Transfer};
  /** The board's last owner status (op 3) in this session, which its document is made for. */
  private ownerStatus?: Uint8Array;
  /** A registration began in this session (op 1, operation 1) and its proof has not come yet. */
  private registering = false;
  /** Messages of the phone that the board process never saw (answered here), and messages the phone got from here. */
  private offset = 0;
  private toPhone = 0;
  /** The generation a registration's progress offer named, and the head of its proof while it waits for SW1. */
  private offered?: bigint;
  private proof?: {epoch: Uint8Array; head: Uint8Array};

  reset() {
    this.fromPhone = new V2StreamDecoder();
    this.fromBoard = new V2StreamDecoder();
    this.routed = false;
    this.asked = this.replies = 0;
    this.waiting = undefined;
    this.ownerStatus = undefined;
    this.registering = false;
    this.offset = this.toPhone = 0;
    this.offered = this.proof = undefined;
  }

  /** SW1 of a registration's proof whose progress was offered: the one APPROVAL_PROGRESS [1, generation], or nothing. */
  pinStarted(): Uint8Array | undefined {
    const proof = this.proof, generation = this.offered;
    this.proof = undefined;
    if (!proof || generation === undefined) return undefined;
    const payload = new Uint8Array(9);
    payload[0] = 1;
    new DataView(payload.buffer).setBigUint64(1, generation);
    const sent = message(proof.epoch, this.replies + this.toPhone, concat(Uint8Array.of(progressCommand), proof.head.subarray(1), payload));
    this.toPhone++;
    return sent;
  }
  forget() { this.spent = 0n; }

  /**
   * Bytes of the phone. Returns what the board process gets, whether a button is now awaited, and what the phone gets
   * at once from here (the document).
   */
  phone(bytes: Uint8Array): {forward: Uint8Array; prompt: boolean; answer?: Uint8Array} {
    const out: Uint8Array[] = [];
    let prompt = false, rest = bytes, answer: Uint8Array | undefined;
    if (!this.routed && bytes.length) { this.routed = true; out.push(bytes.slice(0, 1)); rest = bytes.subarray(1); }
    this.fromPhone.feed(rest, frame => {
      const found = whole(frame);
      this.asked = found?.payload[0] ?? 0;
      if (found && this.registering && found.head[0] === clockCommand && found.payload.length === 9 && found.payload[0] === clockOperation) {
        const now = BigInt(Math.floor(Date.now() / 1000));
        const reply = new Uint8Array(30);
        reply.set([clockOperation, 5]);
        const view = new DataView(reply.buffer);
        view.setBigUint64(2, now);
        view.setBigUint64(10, now);
        view.setBigUint64(18, now + 3000n);
        answer = message(found.epoch, this.replies + this.toPhone, concat(Uint8Array.of(replyCommand), found.head.subarray(1), reply));
        this.offset++;
        this.toPhone++;
        return;
      }
      // A registration's progress offer, on a board without an owner: echoed here.
      if (found && found.head[0] === manageCommand && found.payload.length === 9 && found.payload[0] === progressOffer &&
          this.ownerStatus && [0, 3, 4].includes(this.ownerStatus[1])) {
        this.offered = new DataView(found.payload.buffer, found.payload.byteOffset).getBigUint64(1);
        answer = message(found.epoch, this.replies + this.toPhone, concat(Uint8Array.of(replyCommand), found.head.subarray(1), found.payload));
        this.offset++;
        this.toPhone++;
        return;
      }
      // The proof is longer than one frame: its head is in the first one.
      if (frame[20] === 0 && frame.length > frameHead + bodyHead && frame[frameHead] === manageCommand && frame[frameHead + bodyHead] === 2 &&
          this.registering && this.offered !== undefined)
        this.proof = {epoch: frame.slice(0, 16), head: frame.slice(frameHead, frameHead + bodyHead)};
      if (found?.head[0] !== clockCommand && found?.payload[0] === 1 && found.payload.length === 34) this.registering = found.payload[1] === 1;
      if (found?.payload[0] === 2) this.registering = false;
      if (found && this.asked === documentOperation && found.payload.length === 1 && this.ownerStatus) {
        // The phone asks nothing after the document in the session that reads it, so the board's sequence numbers
        // need no change for the request it never saw.
        answer = message(found.epoch, this.replies++, concat(Uint8Array.of(replyCommand), found.head.subarray(1), boardDocument(this.ownerStatus)));
        return;
      }
      if (found && this.able && this.asked === sendOperation && found.payload.length === 89) {
        const body = found.payload;
        const transfer = {token: bytesToHex(body.subarray(1, 21), true), to: bytesToHex(body.subarray(21, 41), true), amount: bytesToBig(body.subarray(41, 49)),
          validBefore: bytesToBig(body.subarray(49, 57)), nonce: bytesToHex(body.subarray(57), false)};
        if (transfer.amount > this.limits.perPayment || transfer.amount > this.limits.left) return; // as the firmware will: no answer
        this.waiting = {frame: found, transfer};
        prompt = true;
      } else out.push(encodeV2StreamFrame(renumber(frame, -this.offset)));
    });
    return {forward: concat(...out), prompt, answer};
  }

  /** Bytes of the board process, as the phone gets them. */
  board(bytes: Uint8Array): Uint8Array {
    const out: Uint8Array[] = [];
    this.fromBoard.feed(bytes, frame => {
      this.replies++;
      frame = renumber(frame, this.toPhone);
      const found = whole(frame);
      if (found && found.head[0] === replyCommand && this.asked === ownerStatusOperation && found.payload.length === 77) this.ownerStatus = found.payload.slice();
      if (!found || !this.able || found.head[0] !== replyCommand || this.asked !== statusOperation || found.payload.length !== 71) { out.push(encodeV2StreamFrame(frame)); return; }
      const payload = concat(found.payload, Uint8Array.of(1)), left = bytesToBig(payload.subarray(63, 71));
      this.limits = {perPayment: bytesToBig(payload.subarray(42, 50)), left: left > this.spent ? left - this.spent : 0n};
      new DataView(payload.buffer).setBigUint64(63, this.limits.left);
      out.push(build({...found, payload}));
    });
    return concat(...out);
  }

  get awaits() { return !!this.waiting; }
  /** SW1 and the PIN, or anything else. `sign` is the board's key over a digest (64 bytes, low s). */
  async answer(approved: boolean, account: string, sign: (digest: Uint8Array) => Promise<Uint8Array>): Promise<Uint8Array | undefined> {
    const held = this.waiting;
    this.waiting = undefined;
    if (!held) return undefined;
    const {frame, transfer} = held;
    const reply = (payload: Uint8Array) => build({epoch: frame.epoch, sequence: this.replies++, head: concat(Uint8Array.of(replyCommand), frame.head.subarray(1)), payload});
    if (!approved) return reply(Uint8Array.of(0));
    const digest = walletReturnDigestFor(this.token.name, {...transfer, amount: fromBoard(transfer.amount, this.token), from: account});
    const raw = await sign(digest);
    const signature = [27, 28].map(v => concat(raw, Uint8Array.of(v))).find(item => recoverSigner(digest, item) === account);
    if (!signature) throw new Error('BOARD_SIGNATURE');
    this.spent += transfer.amount;
    return reply(concat(Uint8Array.of(sendOperation), Buffer.from(transfer.to.slice(2), 'hex'), signature));
  }
}
