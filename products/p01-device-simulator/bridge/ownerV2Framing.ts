// Board-side V2Link Wire Framing & Stream Decoder matching `packages/protocol/ts/src/transport-v2.ts` byte-for-byte.
// Strict TypeScript, erasableSyntaxOnly, zero external npm dependencies.

export const FRAME = 22;
export const HEADER = 25;
export const CHUNK = 192;
export const MAX_BODY = 2048;

const EPOCH_LEN = 16;
const ID_LEN = 16;
const MAX_SEQUENCE = 0xffffffff;
const MAX_TTL = 300n;
const MAX_TIME = 0xffffffffffffffffn;

export const V2_COMMANDS = [
  "manage",
  "pay.prepare",
  "status",
  "nearby.submit",
  "reply",
  "approval.progress",
  "rental.review",
  "clock",
] as const;

export type V2Command = (typeof V2_COMMANDS)[number];
export type V2IncomingOwnerCommand = "manage" | "pay.prepare" | "status" | "clock";
export type V2OutgoingBoardCommand = "reply" | "approval.progress";

export interface V2DecodedRequest {
  readonly command: V2IncomingOwnerCommand;
  readonly id: Uint8Array;
  readonly expires: bigint;
  readonly payload: Uint8Array;
}

const OWNER_MANAGEMENT_COMMANDS = new Set<V2Command>(["manage", "pay.prepare", "status", "clock"]);

function bytesEqual(a: Uint8Array, b: Uint8Array): boolean {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    if (a[i] !== b[i]) return false;
  }
  return true;
}

function hasNonZeroByte(bytes: Uint8Array): boolean {
  for (let i = 0; i < bytes.length; i++) {
    if ((bytes[i] ?? 0) !== 0) return true;
  }
  return false;
}

function viewOf(bytes: Uint8Array): DataView {
  return new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
}

/**
 * Delimits 2-byte big-endian length-prefixed V2 fragments from an ordered TLS byte stream.
 */
export class V2StreamDecoder {
  readonly #buffer = new Uint8Array(2 + FRAME + CHUNK);
  #have = 0;
  #wanted = 2;
  #closed = false;

  decodeStreamChunk(bytes: Uint8Array, onFrame: (frame: Uint8Array) => void): void {
    if (this.#closed) {
      throw new Error("v2 stream is closed");
    }
    for (let cursor = 0; cursor < bytes.length; ) {
      const size = Math.min(this.#wanted - this.#have, bytes.length - cursor);
      this.#buffer.set(bytes.subarray(cursor, cursor + size), this.#have);
      this.#have += size;
      cursor += size;
      if (this.#have !== this.#wanted) continue;
      if (this.#wanted === 2) {
        const length = viewOf(this.#buffer).getUint16(0, false);
        if (length <= FRAME || length > FRAME + CHUNK) {
          this.close();
          throw new Error(`invalid v2 frame length: ${length}`);
        }
        this.#wanted += length;
      } else {
        const frame = this.#buffer.slice(2, this.#wanted);
        this.#have = 0;
        this.#wanted = 2;
        try {
          onFrame(frame);
        } catch (err: unknown) {
          this.close();
          throw err;
        }
      }
    }
  }

  close(): void {
    this.#buffer.fill(0);
    this.#closed = true;
  }
}

export function decodeStreamChunk(
  decoder: V2StreamDecoder,
  bytes: Uint8Array,
  onFrame: (frame: Uint8Array) => void,
): void {
  decoder.decodeStreamChunk(bytes, onFrame);
}

interface PendingRequestState {
  readonly id: Uint8Array;
  readonly expires: bigint;
  readonly command: V2IncomingOwnerCommand;
}

/**
 * Board-side V2 management link framing (`epoch`, `seq`, fragment reassembly, and reply encoding).
 */
export class V2BoardLink {
  readonly #epoch: Uint8Array;
  readonly #body = new Uint8Array(MAX_BODY);
  #closed = false;
  #sentSeq = 0;
  #receivedSeq = 0;
  #part = 0;
  #count = 0;
  #size = 0;
  #pending: PendingRequestState | undefined;

  constructor(epoch: Uint8Array) {
    if (epoch.length !== EPOCH_LEN) {
      throw new Error(`invalid TLS exporter epoch length: ${epoch.length}`);
    }
    this.#epoch = epoch.slice();
  }

  receive(frame: Uint8Array, nowSec: bigint): V2DecodedRequest | undefined {
    if (this.#closed) {
      throw new Error("V2BoardLink is closed");
    }
    const payloadLen = frame.length - FRAME;
    if (payloadLen <= 0 || payloadLen > CHUNK || !bytesEqual(frame.subarray(0, EPOCH_LEN), this.#epoch)) {
      return this.#fail("invalid frame or TLS epoch");
    }
    const frameSeq = viewOf(frame).getUint32(EPOCH_LEN, false);
    if (this.#receivedSeq === MAX_SEQUENCE || frameSeq !== this.#receivedSeq) {
      return this.#fail("invalid frame sequence");
    }
    const part = frame[20] ?? 0;
    const count = frame[21] ?? 0;
    const maxFragments = Math.ceil(MAX_BODY / CHUNK);
    if (
      count < 1 ||
      count > maxFragments ||
      part >= count ||
      part !== this.#part ||
      (part > 0 && count !== this.#count) ||
      (part + 1 < count && payloadLen !== CHUNK) ||
      this.#size + payloadLen > MAX_BODY
    ) {
      return this.#fail("invalid fragment order or bounds");
    }

    this.#count = count;
    this.#part++;
    this.#body.set(frame.subarray(FRAME), this.#size);
    this.#size += payloadLen;
    if (this.#part < count) {
      return undefined;
    }

    const body = this.#body.subarray(0, this.#size);
    if (body.length < HEADER) {
      return this.#fail("request body shorter than 25-byte header");
    }
    const cmdByte = body[0] ?? 0;
    const command = cmdByte >= 1 && cmdByte <= V2_COMMANDS.length ? V2_COMMANDS[cmdByte - 1] : undefined;
    const id = body.slice(1, 1 + ID_LEN);
    if (!command || !OWNER_MANAGEMENT_COMMANDS.has(command) || !hasNonZeroByte(id)) {
      return this.#fail("invalid request or authenticated role");
    }
    const expires = viewOf(body).getBigUint64(17, false);
    if (
      nowSec < 0n ||
      expires <= nowSec ||
      expires > MAX_TIME ||
      (command !== "clock" && expires - nowSec > MAX_TTL)
    ) {
      return this.#fail("invalid request expiry");
    }
    if (this.#pending !== undefined) {
      return this.#fail("an outstanding request already exists");
    }

    const payload = body.slice(HEADER);
    this.#body.fill(0);
    this.#count = 0;
    this.#part = 0;
    this.#size = 0;
    this.#receivedSeq++;

    const ownerCommand = command as V2IncomingOwnerCommand;
    this.#pending = { id: id.slice(), expires, command: ownerCommand };
    return { command: ownerCommand, id, expires, payload };
  }

  encodeSend(
    command: V2OutgoingBoardCommand,
    id: Uint8Array,
    expires: bigint,
    payload: Uint8Array,
  ): Uint8Array[] {
    if (this.#closed) {
      throw new Error("V2BoardLink is closed");
    }
    if (
      this.#pending === undefined ||
      this.#pending.expires !== expires ||
      !bytesEqual(this.#pending.id, id)
    ) {
      throw new Error("reply does not match the outstanding request");
    }
    if (id.length !== ID_LEN || !hasNonZeroByte(id) || expires <= 0n || expires > MAX_TIME) {
      throw new Error("invalid response header bounds");
    }
    if (payload.length > MAX_BODY - HEADER) {
      throw new Error(`response payload exceeds limit: ${payload.length}`);
    }
    if (this.#sentSeq === MAX_SEQUENCE) {
      return this.#fail("send sequence exhausted");
    }

    const body = new Uint8Array(HEADER + payload.length);
    body[0] = V2_COMMANDS.indexOf(command) + 1;
    body.set(id, 1);
    viewOf(body).setBigUint64(17, expires, false);
    body.set(payload, HEADER);

    const fragCount = Math.ceil(body.length / CHUNK);
    const wirePackets: Uint8Array[] = [];
    for (let partIdx = 0; partIdx < fragCount; partIdx++) {
      const partBytes = body.subarray(partIdx * CHUNK, (partIdx + 1) * CHUNK);
      const frameLen = FRAME + partBytes.length;
      const packet = new Uint8Array(2 + frameLen);
      const pv = viewOf(packet);
      pv.setUint16(0, frameLen, false);
      packet.set(this.#epoch, 2);
      pv.setUint32(2 + EPOCH_LEN, this.#sentSeq, false);
      packet[2 + 20] = partIdx;
      packet[2 + 21] = fragCount;
      packet.set(partBytes, 2 + FRAME);
      wirePackets.push(packet);
    }

    this.#sentSeq++;
    if (command === "reply") {
      this.#pending = undefined;
    }
    return wirePackets;
  }

  close(): void {
    this.#body.fill(0);
    this.#epoch.fill(0);
    this.#pending = undefined;
    this.#closed = true;
  }

  #fail(reason: string): never {
    this.close();
    throw new Error(reason);
  }
}
