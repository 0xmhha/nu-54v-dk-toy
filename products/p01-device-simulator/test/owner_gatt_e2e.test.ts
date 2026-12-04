// Real TLS 1.3 + EXPORTER-NU54-wire2 + V2Link Owner GATT E2E Tests
// against `createSimBridgeServer` (`/v2/owner-gatt`).

import assert from "node:assert/strict";
import {
  createHash,
  generateKeyPairSync,
  randomBytes,
  sign as cryptoSign,
  verify as cryptoVerify,
  X509Certificate,
  type KeyObject,
} from "node:crypto";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { createConnection } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Duplex } from "node:stream";
import { test } from "node:test";
import { connect as tlsConnect, type TLSSocket } from "node:tls";
import {
  bigToBytes,
  bytesToBig,
  bytesToHex,
  clockRequest,
  concat,
  encodeApprovalProgressOffer,
  encodeV2StreamFrame,
  equalBytes,
  hexToBytes,
  readClock,
  V2Journal,
  V2Link,
  V2StreamDecoder,
  type V2Request,
} from "../../../packages/protocol/ts/src/index.ts";
import { decodeSpendingStatusHex } from "../bridge/protocolCodec.ts";
import {
  computeWsAccept,
  createSimBridgeServer,
  decodeWsFrames,
  encodeWsFrame,
  type SimBridgeServerHandle,
} from "../bridge/server.ts";

const MASK_KEY = Uint8Array.of(0x41, 0x9b, 0x22, 0x7e);
const P256_SPKI_PREFIX = hexToBytes("3059301306072a8648ce3d020106082a8648ce3d030107034200");

function sha256(bytes: Uint8Array | string): Uint8Array {
  return new Uint8Array(createHash("sha256").update(bytes).digest());
}

/* ---- Minimal Self-Signed Client P-256 X.509 Helper (for mTLS client cert) ---- */

function derLen(len: number): Buffer {
  if (len < 0x80) return Buffer.from([len]);
  const out: number[] = [];
  for (let n = len; n > 0; n >>>= 8) out.unshift(n & 0xff);
  return Buffer.from([0x80 | out.length, ...out]);
}

function derTlv(tag: number, content: Buffer): Buffer {
  return Buffer.concat([Buffer.from([tag]), derLen(content.length), content]);
}

function derSeq(...items: readonly Buffer[]): Buffer {
  return derTlv(0x30, Buffer.concat(items));
}

function createSelfSignedClientP256(): {
  privateKey: KeyObject;
  keyPem: string;
  certPem: string;
  spkiDer: Uint8Array;
  fingerprintHex: string;
} {
  const { publicKey, privateKey } = generateKeyPairSync("ec", { namedCurve: "P-256" });
  const spkiDer = new Uint8Array(publicKey.export({ format: "der", type: "spki" }));
  const keyPem = privateKey.export({ format: "pem", type: "pkcs8" }).toString();

  const oidEcdsaSha256 = derTlv(0x06, Buffer.from([0x2a, 0x86, 0x48, 0xce, 0x3d, 0x04, 0x03, 0x02]));
  const oidCn = derTlv(0x06, Buffer.from([0x55, 0x04, 0x03]));
  const name = derSeq(derTlv(0x31, derSeq(oidCn, derTlv(0x0c, Buffer.from("P02 Test Owner", "utf8")))));
  const sigAlg = derSeq(oidEcdsaSha256);
  const validity = derSeq(
    derTlv(0x17, Buffer.from("250101000000Z", "ascii")),
    derTlv(0x17, Buffer.from("491231235959Z", "ascii")),
  );
  const tbs = derSeq(
    derTlv(0xa0, derTlv(0x02, Buffer.from([2]))),
    derTlv(0x02, Buffer.from([1])),
    sigAlg,
    name,
    validity,
    name,
    Buffer.from(spkiDer),
  );
  const sig = cryptoSign("sha256", tbs, privateKey);
  const certDer = derSeq(tbs, sigAlg, derTlv(0x03, Buffer.concat([Buffer.from([0]), sig])));
  const b64 = certDer.toString("base64").match(/.{1,64}/g)?.join("\n") ?? "";
  const certPem = `-----BEGIN CERTIFICATE-----\n${b64}\n-----END CERTIFICATE-----\n`;

  return {
    privateKey,
    keyPem,
    certPem,
    spkiDer,
    fingerprintHex: bytesToHex(sha256(spkiDer), false),
  };
}

function createDuplexPair(): { clientEnd: Duplex; serverEnd: Duplex } {
  const serverEnd = new Duplex({
    read() {},
    write(chunk: Buffer, _enc, cb) {
      if (!clientEnd.destroyed) clientEnd.push(Buffer.from(chunk));
      cb();
    },
    final(cb) {
      if (!clientEnd.destroyed) clientEnd.push(null);
      cb();
    },
  });
  const clientEnd = new Duplex({
    read() {},
    write(chunk: Buffer, _enc, cb) {
      if (!serverEnd.destroyed) serverEnd.push(Buffer.from(chunk));
      cb();
    },
    final(cb) {
      if (!serverEnd.destroyed) serverEnd.push(null);
      cb();
    },
  });
  serverEnd.on("close", () => {
    if (!clientEnd.destroyed) clientEnd.destroy();
  });
  clientEnd.on("close", () => {
    if (!serverEnd.destroyed) serverEnd.destroy();
  });
  return { clientEnd, serverEnd };
}

/* ---- WS + TLS 1.3 Owner-GATT Client Harness ---- */

interface RawWsConnection {
  sendBinary: (payload: Uint8Array) => void;
  close: () => void;
  nextBinary: (timeoutMs?: number) => Promise<Uint8Array>;
  waitForClose: (timeoutMs?: number) => Promise<void>;
}

function attachWsClientOverStream(stream: Duplex, detachServer: () => void): RawWsConnection {
  let rxBuf = Buffer.alloc(0);
  let closed = false;
  const binaryQueue: Uint8Array[] = [];
  const binaryWaiters: Array<{ resolve: (v: Uint8Array) => void; reject: (e: Error) => void }> = [];
  const closeWaiters: Array<() => void> = [];

  stream.on("data", (chunk: Buffer) => {
    rxBuf = Buffer.concat([rxBuf, chunk]);
    const decoded = decodeWsFrames(rxBuf, false);
    if (!decoded.ok) {
      stream.destroy();
      return;
    }
    rxBuf = Buffer.from(decoded.value.rest);
    for (const f of decoded.value.frames) {
      if (f.opcode === 0x08) {
        stream.end();
        continue;
      }
      if (f.opcode === 0x09) {
        stream.write(encodeWsFrame(0x0a, f.payload, MASK_KEY));
        continue;
      }
      if (f.opcode === 0x02) {
        const waiter = binaryWaiters.shift();
        if (waiter) waiter.resolve(f.payload);
        else binaryQueue.push(f.payload);
      }
    }
  });

  const onClose = (): void => {
    if (closed) return;
    closed = true;
    detachServer();
    while (binaryWaiters.length > 0) {
      binaryWaiters.shift()?.reject(new Error("WS_CLOSED"));
    }
    while (closeWaiters.length > 0) {
      closeWaiters.shift()?.();
    }
  };
  stream.on("close", onClose);
  stream.on("end", onClose);
  stream.on("error", onClose);

  return {
    sendBinary(payload: Uint8Array): void {
      if (!closed && !stream.destroyed) {
        stream.write(encodeWsFrame(0x02, payload, MASK_KEY));
      }
    },
    close(): void {
      if (!closed && !stream.destroyed) {
        stream.write(encodeWsFrame(0x08, new Uint8Array(0), MASK_KEY));
        stream.end();
        detachServer();
      }
    },
    nextBinary(timeoutMs = 5000): Promise<Uint8Array> {
      const queued = binaryQueue.shift();
      if (queued) return Promise.resolve(queued);
      if (closed) return Promise.reject(new Error("WS_CLOSED"));
      return new Promise<Uint8Array>((resolve, reject) => {
        const timer = setTimeout(() => {
          const idx = binaryWaiters.indexOf(entry);
          if (idx >= 0) binaryWaiters.splice(idx, 1);
          reject(new Error("WS_BINARY_TIMEOUT"));
        }, timeoutMs);
        const entry = {
          resolve: (v: Uint8Array) => {
            clearTimeout(timer);
            resolve(v);
          },
          reject: (e: Error) => {
            clearTimeout(timer);
            reject(e);
          },
        };
        binaryWaiters.push(entry);
      });
    },
    waitForClose(timeoutMs = 3000): Promise<void> {
      if (closed) return Promise.resolve();
      return new Promise<void>((resolve, reject) => {
        const timer = setTimeout(() => reject(new Error("WS_CLOSE_TIMEOUT")), timeoutMs);
        closeWaiters.push(() => {
          clearTimeout(timer);
          resolve();
        });
      });
    },
  };
}

function connectBridgeWsOwnerGatt(bridge: SimBridgeServerHandle): RawWsConnection {
  const { clientEnd, serverEnd } = createDuplexPair();
  const detach = bridge.attachWsStream(serverEnd, "owner-gatt");
  return attachWsClientOverStream(clientEnd, detach);
}

interface OwnerTlsClientSession {
  readonly tlsSocket: TLSSocket;
  readonly peerLeafDer: Uint8Array;
  readonly peerSpkiHex: string;
  readonly link: V2Link;
  readonly sendRequest: (
    req: V2Request,
    options?: { readonly onApprovalProgress?: (payload: Uint8Array) => void; readonly nowSec?: bigint },
  ) => Promise<Uint8Array>;
  readonly close: () => Promise<void>;
}

async function openOwnerGattTlsSessionFromWs(
  ws: RawWsConnection,
  clientCreds: ReturnType<typeof createSelfSignedClientP256>,
  pin?: { readonly caPem: string; readonly expectedBoardSpkiHex: string },
): Promise<OwnerTlsClientSession> {
  let firstOutgoing = true;
  let pumping = true;

  const transport = new Duplex({
    read() {},
    write(chunk: Buffer, _enc, cb) {
      const bytes = new Uint8Array(chunk.buffer, chunk.byteOffset, chunk.byteLength);
      if (firstOutgoing) {
        firstOutgoing = false;
        const withRoute = new Uint8Array(1 + bytes.length);
        withRoute[0] = 0x01;
        withRoute.set(bytes, 1);
        ws.sendBinary(withRoute);
      } else {
        ws.sendBinary(bytes);
      }
      cb();
    },
  });

  void (async () => {
    try {
      while (pumping) {
        const chunk = await ws.nextBinary(30_000);
        if (!transport.destroyed) {
          transport.push(Buffer.from(chunk));
        }
      }
    } catch {
      if (!transport.destroyed) {
        transport.destroy();
      }
    }
  })();

  const tlsSocket = tlsConnect({
    socket: transport,
    key: clientCreds.keyPem,
    cert: clientCreds.certPem,
    ALPNProtocols: ["nu54-v2-management"],
    minVersion: "TLSv1.3",
    maxVersion: "TLSv1.3",
    rejectUnauthorized: pin !== undefined,
    ...(pin !== undefined ? { ca: pin.caPem } : {}),
    checkServerIdentity: () => undefined,
  });

  await new Promise<void>((resolve, reject) => {
    tlsSocket.once("secureConnect", () => resolve());
    tlsSocket.once("error", reject);
  });

  assert.equal(tlsSocket.getProtocol(), "TLSv1.3");
  assert.equal(tlsSocket.alpnProtocol, "nu54-v2-management");

  const peerCert = tlsSocket.getPeerCertificate(true);
  const peerLeafDer = new Uint8Array(peerCert.raw);
  const peerSpkiDer = new Uint8Array(
    new X509Certificate(peerLeafDer).publicKey.export({ format: "der", type: "spki" }),
  );
  const peerSpkiHash = sha256(peerSpkiDer);
  const peerSpkiHex = bytesToHex(peerSpkiHash, false);

  if (pin !== undefined) {
    assert.equal(tlsSocket.authorized, true);
    assert.equal(peerSpkiHex, pin.expectedBoardSpkiHex);
  }

  const epoch = tlsSocket.exportKeyingMaterial(16, "EXPORTER-NU54-wire2", Buffer.from("nu54-v2-management", "ascii"));
  assert.equal(epoch.length, 16);

  const link = new V2Link("management", "owner", new Uint8Array(epoch), peerSpkiHash, new V2Journal(64));
  const decoder = new V2StreamDecoder();
  const incomingFrames: Uint8Array[] = [];
  const frameWaiters: Array<{ resolve: (f: Uint8Array) => void; reject: (e: Error) => void }> = [];
  let tlsClosed = false;

  tlsSocket.on("data", (chunk: Buffer) => {
    decoder.feed(new Uint8Array(chunk.buffer, chunk.byteOffset, chunk.byteLength), (frame) => {
      const waiter = frameWaiters.shift();
      if (waiter) waiter.resolve(frame);
      else incomingFrames.push(frame);
    });
  });

  const markClosed = (): void => {
    tlsClosed = true;
    while (frameWaiters.length > 0) {
      frameWaiters.shift()?.reject(new Error("TLS_SESSION_CLOSED"));
    }
  };
  tlsSocket.on("close", markClosed);
  tlsSocket.on("error", markClosed);

  function nextV2Frame(timeoutMs = 10_000): Promise<Uint8Array> {
    const queued = incomingFrames.shift();
    if (queued) return Promise.resolve(queued);
    if (tlsClosed) return Promise.reject(new Error("TLS_SESSION_CLOSED"));
    return new Promise<Uint8Array>((resolve, reject) => {
      const timer = setTimeout(() => {
        const idx = frameWaiters.indexOf(entry);
        if (idx >= 0) frameWaiters.splice(idx, 1);
        reject(new Error("V2_FRAME_TIMEOUT"));
      }, timeoutMs);
      const entry = {
        resolve: (f: Uint8Array) => {
          clearTimeout(timer);
          resolve(f);
        },
        reject: (e: Error) => {
          clearTimeout(timer);
          reject(e);
        },
      };
      frameWaiters.push(entry);
    });
  }

  async function sendRequest(
    req: V2Request,
    options?: { readonly onApprovalProgress?: (payload: Uint8Array) => void; readonly nowSec?: bigint },
  ): Promise<Uint8Array> {
    const callerErr = new Error("sendRequest failed");
    const now = options?.nowSec ?? BigInt(Math.floor(Date.now() / 1000));
    const frags = link.send(req);
    for (const frag of frags) {
      tlsSocket.write(Buffer.from(encodeV2StreamFrame(frag)));
    }

    while (true) {
      let frame: Uint8Array;
      try {
        frame = await nextV2Frame();
      } catch (e) {
        const msg = e instanceof Error ? e.message : String(e);
        callerErr.message = `${msg} (cmd=${req.command}, op=0x${(req.payload[0] ?? 0).toString(16)})`;
        throw callerErr;
      }
      const res = link.receive(frame, now);
      if (res === undefined) continue;
      if (res.request.command === "approval.progress") {
        options?.onApprovalProgress?.(res.request.payload);
        continue;
      }
      assert.equal(res.request.command, "reply");
      assert.equal(equalBytes(res.request.id, req.id), true);
      return res.request.payload;
    }
  }

  async function close(): Promise<void> {
    pumping = false;
    link.close();
    decoder.close();
    if (!tlsSocket.destroyed) tlsSocket.destroy();
    if (!transport.destroyed) transport.destroy();
    ws.close();
    await ws.waitForClose().catch(() => {});
  }

  return { tlsSocket, peerLeafDer, peerSpkiHex, link, sendRequest, close };
}

function makeReq(command: "manage" | "pay.prepare" | "status", payload: Uint8Array, nowSec: bigint): V2Request {
  const id = randomBytes(16);
  id[0] = (id[0] ?? 0) | 1;
  return { command, id, expires: nowSec + 120n, payload };
}

function parseOwnerStatus77(payload: Uint8Array): {
  state: "new" | "active" | "pending" | "revoked" | "released";
  generation: bigint;
  device: string;
  owner: string;
} {
  const states = ["new", "active", "pending", "revoked", "released"] as const;
  assert.equal(payload.length, 77);
  assert.equal(payload[0], 3);
  const st = states[payload[1] ?? 255];
  assert.ok(st !== undefined);
  return {
    state: st,
    generation: bytesToBig(payload.subarray(5, 13)),
    device: bytesToHex(payload.subarray(13, 45), false),
    owner: bytesToHex(payload.subarray(45, 77), false),
  };
}

function verifyBoardDocumentGrant(
  payload: Uint8Array,
  authorityPubHex: string,
  peerLeaf: Uint8Array,
  peerFingerprint: string,
  expectedGen: bigint,
  nowSec: bigint,
): { caDer: Uint8Array; leafDer: Uint8Array; boardSpkiHex: string; generation: bigint } {
  const grantHeader = 488;
  assert.ok(payload.length >= 3);
  assert.equal(payload[0], 0x86);
  const length = ((payload[1] ?? 0) << 8) | (payload[2] ?? 0);
  const grant = payload.subarray(3);
  assert.equal(grant.length, length);
  assert.ok(length >= grantHeader + 64 && length <= 1600);

  const caLen = ((grant[grantHeader - 4] ?? 0) << 8) | (grant[grantHeader - 3] ?? 0);
  const leafLen = ((grant[grantHeader - 2] ?? 0) << 8) | (grant[grantHeader - 1] ?? 0);
  assert.equal(length, grantHeader + caLen + leafLen + 64);

  const body = grant.subarray(0, length - 64);
  const sig = grant.subarray(length - 64);
  const authoritySpki = Buffer.concat([Buffer.from(P256_SPKI_PREFIX), Buffer.from(hexToBytes(authorityPubHex))]);
  const sigOk = cryptoVerify(
    "sha256",
    Buffer.from(body),
    { key: authoritySpki, format: "der", type: "spki", dsaEncoding: "ieee-p1363" },
    Buffer.from(sig),
  );
  assert.equal(sigOk, true, "N54Q board document signature must verify under devAuthorityPubHex");

  assert.equal(String.fromCharCode(...grant.subarray(0, 4)), "N54Q");
  assert.equal(grant[129 + 48], 1); // payerRole = owner (1)
  const generation = bytesToBig(grant.subarray(129 + 8, 129 + 16));
  const notAfter = bytesToBig(grant.subarray(129 + 16, 129 + 24));
  assert.equal(generation, expectedGen);
  assert.ok(notAfter > nowSec);

  const identity65 = grant.subarray(36, 101);
  assert.equal(identity65[0], 0x04);
  const caDer = grant.slice(grantHeader, grantHeader + caLen);
  const leafDer = grant.slice(grantHeader + caLen, grantHeader + caLen + leafLen);
  assert.equal(equalBytes(leafDer, peerLeaf), true);

  const boardSpkiHex = bytesToHex(sha256(concat(P256_SPKI_PREFIX, identity65)), false);
  assert.equal(boardSpkiHex, peerFingerprint);
  return { caDer, leafDer, boardSpkiHex, generation };
}

/* ---- E2E Test Suite ---- */

test("Workstream A: /v2/owner-gatt TLS 1.3 + EXPORTER-NU54-wire2 + V2Link discovery, registration, and C-HAL opcodes", async () => {
  const tmpDir = mkdtempSync(join(tmpdir(), "nu54-owner-gatt-"));
  const flashPath = join(tmpDir, "flash.bin");
  const clientCreds = createSelfSignedClientP256();
  const hwUidHex = "11223344556677889900aabbcca1b2c3";
  const bridge = createSimBridgeServer({
    host: "127.0.0.1",
    port: 0,
    flashPath,
    hwUidHex,
  });

  try {
    // 1. /healthz exposes valid 130-hex devAuthorityPubHex starting with 04
    const health = await bridge.handleHttp("GET", "/healthz");
    assert.equal(health.status, 200);
    const hJson = JSON.parse(health.body) as Record<string, unknown>;
    const devAuthorityPubHex = hJson.devAuthorityPubHex;
    assert.equal(typeof devAuthorityPubHex, "string");
    assert.match(devAuthorityPubHex as string, /^04[0-9a-f]{128}$/);

    // 1b. Route byte !== 0x01 closes WS immediately
    {
      const badWs = connectBridgeWsOwnerGatt(bridge);
      badWs.sendBinary(Uint8Array.of(0x02, 0x16, 0x03, 0x01));
      await badWs.waitForClose(2000);
    }

    // 2. Unpinned discovery over /v2/owner-gatt: 0x03 status & 0x86 N54Q signed board document
    let caPem = "";
    let boardSpkiHex = "";
    let deviceIdHex = "";
    {
      const session = await openOwnerGattTlsSessionFromWs(connectBridgeWsOwnerGatt(bridge), clientCreds);
      try {
        const nowSec = BigInt(Math.floor(Date.now() / 1000));
        const stReply = await session.sendRequest(makeReq("manage", Uint8Array.of(0x03), nowSec), { nowSec });
        const st = parseOwnerStatus77(stReply);
        assert.equal(st.state, "new");
        assert.equal(st.generation, 0n);
        assert.equal(st.owner, "0".repeat(64));
        assert.notEqual(st.device, "0".repeat(64));
        deviceIdHex = st.device;
        // The advertised name ends like the device ID the app shows for the board label check.
        const advNow = await bridge.handleHttp("GET", "/v2/sim/adv");
        assert.equal(
          ((JSON.parse(advNow.body) as Record<string, unknown>).adv as Record<string, unknown>).name,
          `NU54 ${deviceIdHex.slice(-6)}`,
        );

        const docReply = await session.sendRequest(makeReq("manage", Uint8Array.of(0x86), nowSec), { nowSec });
        const doc = verifyBoardDocumentGrant(
          docReply,
          devAuthorityPubHex as string,
          session.peerLeafDer,
          session.peerSpkiHex,
          1n,
          nowSec,
        );
        boardSpkiHex = doc.boardSpkiHex;
        const caB64 = Buffer.from(doc.caDer).toString("base64").match(/.{1,64}/g)?.join("\n") ?? "";
        caPem = `-----BEGIN CERTIFICATE-----\n${caB64}\n-----END CERTIFICATE-----\n`;
      } finally {
        await session.close();
      }
    }

    // 3. SW4 closed blocks ownerBegin(1) (server closes session immediately)
    {
      const session = await openOwnerGattTlsSessionFromWs(connectBridgeWsOwnerGatt(bridge), clientCreds, {
        caPem,
        expectedBoardSpkiHex: boardSpkiHex,
      });
      try {
        const nowSec = BigInt(Math.floor(Date.now() / 1000));
        const beginPayload = concat(Uint8Array.of(1, 1), hexToBytes(clientCreds.fingerprintHex));
        await assert.rejects(
          () => session.sendRequest(makeReq("manage", beginPayload, nowSec), { nowSec }),
          /TLS_SESSION_CLOSED/,
        );
      } finally {
        await session.close();
      }
    }

    // 4. Open SW4 window, reconnect with pinned CA & leaf SPKI, run full registration
    const sw4 = await bridge.handleHttp(
      "POST",
      "/v2/sim/button",
      JSON.stringify({ button: 4, action: "press", holdMs: 1200 }),
    );
    assert.equal(sw4.status, 200);
    assert.equal(((JSON.parse(sw4.body) as Record<string, unknown>).adv as Record<string, unknown>).windowOpen, true);

    const pinnedSession = await openOwnerGattTlsSessionFromWs(connectBridgeWsOwnerGatt(bridge), clientCreds, {
      caPem,
      expectedBoardSpkiHex: boardSpkiHex,
    });

    try {
      const nowSec = BigInt(Math.floor(Date.now() / 1000));

      // 4a. 0x76 approval progress offer
      const offer = encodeApprovalProgressOffer(1n);
      const offerReply = await pinnedSession.sendRequest(makeReq("manage", offer, nowSec), { nowSec });
      assert.equal(equalBytes(offerReply, offer), true);
      pinnedSession.link.acceptApprovalProgressOffer(offerReply, 1n);

      // 4b. 0x01 ownerBegin(1) -> validate 130B challenge
      const beginReq = makeReq("manage", concat(Uint8Array.of(1, 1), hexToBytes(clientCreds.fingerprintHex)), nowSec);
      const challenge = await pinnedSession.sendRequest(beginReq, { nowSec });
      assert.equal(challenge.length, 130);
      assert.equal(challenge[0], 1);
      assert.equal(challenge[1], 1);
      assert.equal(bytesToHex(challenge.subarray(2, 34), false), deviceIdHex);
      assert.equal(bytesToBig(challenge.subarray(34, 42)), 0n);
      assert.equal(bytesToHex(challenge.subarray(42, 74), false), clientCreds.fingerprintHex);
      assert.equal(challenge.subarray(74, 106).some(Boolean), true);
      assert.equal(equalBytes(challenge.subarray(106, 122), beginReq.id), true);
      assert.equal(bytesToBig(challenge.subarray(122, 130)), beginReq.expires);

      // 4c. clock (0x81) while registration challenge pending -> resultCode 5 ('button')
      const clkId = randomBytes(16);
      clkId[0] = (clkId[0] ?? 0) | 1;
      const clkReply = await pinnedSession.sendRequest(clockRequest(nowSec, clkId), { nowSec });
      const parsedClk = readClock(clkReply);
      assert.equal(parsedClk.result, "button");
      assert.equal(parsedClk.earliest, nowSec);

      // 4d. Sign challenge & send 0x02 ownerProof while concurrently posting SW1 + PIN 1593 + PIN 1593
      const sig = new Uint8Array(cryptoSign("sha256", Buffer.from(challenge), clientCreds.privateKey));
      const proofPayload = concat(
        Uint8Array.of(2),
        challenge,
        Uint8Array.of(clientCreds.spkiDer.length),
        clientCreds.spkiDer,
        Uint8Array.of(sig.length),
        sig,
      );

      const progressEvents: Uint8Array[] = [];
      const proofPromise = pinnedSession.sendRequest(makeReq("manage", proofPayload, nowSec), {
        nowSec,
        onApprovalProgress: (p) => progressEvents.push(p),
      });

      const interactionPromise = (async () => {
        await new Promise((r) => setTimeout(r, 20));
        const b1 = await bridge.handleHttp("POST", "/v2/sim/button", JSON.stringify({ button: 1, action: "tap" }));
        assert.equal(b1.status, 200);
        await new Promise((r) => setTimeout(r, 15));
        const p1 = await bridge.handleHttp("POST", "/v2/sim/pin", JSON.stringify({ pin: "1593" }));
        assert.equal(p1.status, 200);
        await new Promise((r) => setTimeout(r, 15));
        const p2 = await bridge.handleHttp("POST", "/v2/sim/pin", JSON.stringify({ pin: "1593" }));
        assert.equal(p2.status, 200);
      })();

      const [proofReply] = await Promise.all([proofPromise, interactionPromise]);
      assert.equal(progressEvents.length, 5);
      assert.equal(equalBytes(progressEvents[0]!, concat(Uint8Array.of(1), bigToBytes(1n, 8))), true);
      assert.equal(equalBytes(progressEvents[1]!, concat(Uint8Array.of(2, 1, 0), bigToBytes(1n, 8))), true);
      assert.equal(equalBytes(progressEvents[2]!, concat(Uint8Array.of(2, 1, 4), bigToBytes(1n, 8))), true);
      assert.equal(equalBytes(progressEvents[3]!, concat(Uint8Array.of(2, 2, 0), bigToBytes(1n, 8))), true);
      assert.equal(equalBytes(progressEvents[4]!, concat(Uint8Array.of(2, 2, 4), bigToBytes(1n, 8))), true);

      const activeSt = parseOwnerStatus77(proofReply);
      assert.equal(activeSt.state, "active");
      assert.equal(activeSt.generation, 1n);
      assert.equal(activeSt.owner, clientCreds.fingerprintHex);

      // Verify persisted owner JSON file & SW4 window closed
      const persisted = JSON.parse(readFileSync(`${flashPath}.owner.json`, "utf8")) as Record<string, unknown>;
      assert.equal(persisted.state, "active");
      assert.equal(persisted.generation, "1");
      assert.equal(persisted.ownerFpHex, clientCreds.fingerprintHex);

      const advAfter = await bridge.handleHttp("GET", "/v2/sim/adv");
      assert.equal(
        ((JSON.parse(advAfter.body) as Record<string, unknown>).adv as Record<string, unknown>).windowOpen,
        false,
      );

      // 5. Real C-HAL opcodes over pinned TLS 1.3 session: 0x7f, 0x79, 0x82, 0x84, 0x85, 0x8c
      const r7f = await pinnedSession.sendRequest(makeReq("manage", Uint8Array.of(0x7f), nowSec), { nowSec });
      assert.equal(r7f.length, 75);
      const decoded7f = decodeSpendingStatusHex(bytesToHex(r7f, false));
      assert.equal(decoded7f.ok, true);
      if (decoded7f.ok) {
        assert.equal(decoded7f.value.deviceMode, 2); // PERSONAL mode
        assert.notEqual(decoded7f.value.primaryAccount, `0x${"00".repeat(20)}`);
      }

      const acctChal = randomBytes(32);
      acctChal[0] = 0x42;
      const r79 = await pinnedSession.sendRequest(
        makeReq("manage", concat(Uint8Array.of(0x79), acctChal), nowSec),
        { nowSec },
      );
      assert.equal(r79.length, 150);
      assert.equal(r79[0], 0x79);

      const r82 = await pinnedSession.sendRequest(makeReq("manage", Uint8Array.of(0x82), nowSec), { nowSec });
      assert.equal(r82[0], 0x82);
      assert.equal(r82[1], 3); // 3 chains (StableNet, Sepolia, Bitcoin Testnet)

      const r84 = await pinnedSession.sendRequest(makeReq("manage", Uint8Array.of(0x84), nowSec), { nowSec });
      assert.equal(r84[0], 0x84);
      const acctCount = r84[1] ?? 0;
      assert.ok(acctCount >= 1);
      assert.equal(r84.length, 2 + acctCount * 58);

      const seedProofReq = concat(Uint8Array.of(0x85, 1), bigToBytes(0n, 4), acctChal);
      const r85 = await pinnedSession.sendRequest(makeReq("manage", seedProofReq, nowSec), { nowSec });
      assert.equal(r85.length, 188);
      assert.equal(r85[0], 0x85);

      const r8c = await pinnedSession.sendRequest(makeReq("manage", Uint8Array.of(0x8c, 0x00), nowSec), { nowSec });
      assert.equal(r8c.length, 24);
      assert.equal(r8c[0], 0x8c);
      assert.equal(r8c[1], 2); // PERSONAL mode

      // 6. Interactive C-HAL opcode (0x7a set return address) over pinned TLS 1.3
      const retAddr = hexToBytes("abcdef0123456789abcdef0123456789abcdef01");
      const r7aPromise = pinnedSession.sendRequest(
        makeReq("manage", concat(Uint8Array.of(0x7a), retAddr), nowSec),
        { nowSec },
      );
      await new Promise((r) => setTimeout(r, 15));
      await bridge.handleHttp("POST", "/v2/sim/button", JSON.stringify({ button: 1, action: "tap" }));
      await new Promise((r) => setTimeout(r, 15));
      await bridge.handleHttp("POST", "/v2/sim/pin", JSON.stringify({ pin: "1593" }));
      const r7a = await r7aPromise;
      assert.equal(r7a.length, 21);
      assert.equal(r7a[0], 0x7a);
      assert.equal(equalBytes(r7a.subarray(1), retAddr), true);
    } finally {
      await pinnedSession.close();
    }

    // 6b. Rogue client cert after activation: discovery (0x03, 0x86) succeeds, privileged opcodes (0x7f) close session
    {
      const rogueCreds = createSelfSignedClientP256();
      const rogueSession = await openOwnerGattTlsSessionFromWs(connectBridgeWsOwnerGatt(bridge), rogueCreds, {
        caPem,
        expectedBoardSpkiHex: boardSpkiHex,
      });
      try {
        const nowSec = BigInt(Math.floor(Date.now() / 1000));
        const stRogue = parseOwnerStatus77(
          await rogueSession.sendRequest(makeReq("manage", Uint8Array.of(0x03), nowSec), { nowSec }),
        );
        assert.equal(stRogue.state, "active");
        assert.equal(stRogue.owner, clientCreds.fingerprintHex);

        const docRogue = await rogueSession.sendRequest(makeReq("manage", Uint8Array.of(0x86), nowSec), { nowSec });
        verifyBoardDocumentGrant(
          docRogue,
          devAuthorityPubHex as string,
          rogueSession.peerLeafDer,
          rogueSession.peerSpkiHex,
          1n,
          nowSec,
        );

        await assert.rejects(
          () => rogueSession.sendRequest(makeReq("manage", Uint8Array.of(0x7f), nowSec), { nowSec }),
          /TLS_SESSION_CLOSED/,
        );
      } finally {
        await rogueSession.close();
      }
    }

    // 6c. Expired V2 request rejected by V2BoardLink.receive (expires <= server nowSec)
    {
      const expSession = await openOwnerGattTlsSessionFromWs(connectBridgeWsOwnerGatt(bridge), clientCreds, {
        caPem,
        expectedBoardSpkiHex: boardSpkiHex,
      });
      try {
        const nowSec = BigInt(Math.floor(Date.now() / 1000));
        const expiredId = randomBytes(16);
        expiredId[0] = (expiredId[0] ?? 0) | 1;
        await assert.rejects(
          () =>
            expSession.sendRequest(
              { command: "manage", id: expiredId, expires: nowSec - 10n, payload: Uint8Array.of(0x7f) },
              { nowSec },
            ),
          /TLS_SESSION_CLOSED/,
        );
      } finally {
        await expSession.close();
      }
    }
  } finally {
    await bridge.close();
    assert.equal(bridge.wsClientsCount(), 0);
  }

  // 7. Restart simulator with same flashPath + hwUidHex -> verify pinned CA/SPKI & active owner persist!
  const bridge2 = createSimBridgeServer({
    host: "127.0.0.1",
    port: 0,
    flashPath,
    hwUidHex,
  });
  try {
    const h2 = await bridge2.handleHttp("GET", "/healthz");
    assert.equal(h2.status, 200);
    const session2 = await openOwnerGattTlsSessionFromWs(connectBridgeWsOwnerGatt(bridge2), clientCreds);
    try {
      const nowSec = BigInt(Math.floor(Date.now() / 1000));
      const st2 = parseOwnerStatus77(
        await session2.sendRequest(makeReq("manage", Uint8Array.of(0x03), nowSec), { nowSec }),
      );
      assert.equal(st2.state, "active");
      assert.equal(st2.generation, 1n);
      assert.equal(st2.owner, clientCreds.fingerprintHex);
    } finally {
      await session2.close();
    }
  } finally {
    await bridge2.close();
    rmSync(tmpDir, { recursive: true, force: true });
  }
});

test("live TCP HTTP upgrade on /v2/owner-gatt serves TLS 1.3 + 0x03 status when loopback TCP is permitted", async () => {
  const clientCreds = createSelfSignedClientP256();
  const bridge = createSimBridgeServer({ host: "127.0.0.1", port: 0 });
  try {
    let bound: { host: string; port: number };
    try {
      bound = await bridge.listen();
    } catch (err) {
      const code = (err as NodeJS.ErrnoException).code;
      if (code === "EPERM" || code === "EACCES") return;
      throw err;
    }

    const sock = createConnection({ host: "127.0.0.1", port: bound.port });
    try {
      await new Promise<void>((resolve, reject) => {
        sock.once("connect", resolve);
        sock.once("error", reject);
      });
    } catch (err) {
      const code = (err as NodeJS.ErrnoException).code;
      sock.destroy();
      if (code === "EPERM" || code === "EACCES") return;
      throw err;
    }

    const wsKey = randomBytes(16).toString("base64");
    const expectedAccept = computeWsAccept(wsKey);
    sock.write(
      `GET /v2/owner-gatt HTTP/1.1\r\n` +
        `Host: 127.0.0.1:${bound.port}\r\n` +
        "Upgrade: websocket\r\n" +
        "Connection: Upgrade\r\n" +
        `Sec-WebSocket-Key: ${wsKey}\r\n` +
        "Sec-WebSocket-Version: 13\r\n\r\n",
    );

    let initialRest = Buffer.alloc(0);
    await new Promise<void>((resolve, reject) => {
      let buf = Buffer.alloc(0);
      const onData = (chunk: Buffer): void => {
        buf = Buffer.concat([buf, chunk]);
        const idx = buf.indexOf("\r\n\r\n");
        if (idx === -1) return;
        sock.off("data", onData);
        const header = buf.subarray(0, idx).toString("utf8");
        initialRest = buf.subarray(idx + 4);
        if (!header.includes("101 Switching Protocols") || !header.includes(expectedAccept)) {
          reject(new Error(`Unexpected upgrade response: ${header}`));
          return;
        }
        resolve();
      };
      sock.on("data", onData);
      sock.once("error", reject);
    });

    const ws = attachWsClientOverStream(sock, () => sock.destroy());
    if (initialRest.length > 0) sock.emit("data", initialRest);
    const session = await openOwnerGattTlsSessionFromWs(ws, clientCreds);
    try {
      const nowSec = BigInt(Math.floor(Date.now() / 1000));
      const st = parseOwnerStatus77(
        await session.sendRequest(makeReq("manage", Uint8Array.of(0x03), nowSec), { nowSec }),
      );
      assert.equal(st.state, "new");
      assert.equal(st.generation, 0n);
    } finally {
      await session.close();
    }
  } finally {
    await bridge.close();
  }
});

/* ---- Helpers for Pure Button-Driven PIN E2E Tests ---- */

function attachSimV2TextWs(bridge: SimBridgeServerHandle): {
  readonly messages: Array<Record<string, unknown>>;
  readonly close: () => void;
} {
  const { clientEnd, serverEnd } = createDuplexPair();
  const detach = bridge.attachWsStream(serverEnd, "v2");
  const messages: Array<Record<string, unknown>> = [];
  let rxBuf = Buffer.alloc(0);

  clientEnd.on("data", (chunk: Buffer) => {
    rxBuf = Buffer.concat([rxBuf, chunk]);
    const decoded = decodeWsFrames(rxBuf, false);
    if (!decoded.ok) return;
    rxBuf = Buffer.from(decoded.value.rest);
    for (const f of decoded.value.frames) {
      if (f.opcode === 0x01) {
        try {
          messages.push(JSON.parse(Buffer.from(f.payload).toString("utf8")) as Record<string, unknown>);
        } catch {
          // Ignore malformed JSON
        }
      }
    }
  });

  return {
    messages,
    close(): void {
      if (!clientEnd.destroyed) {
        clientEnd.write(encodeWsFrame(0x08, new Uint8Array(0), MASK_KEY));
        clientEnd.end();
      }
      detach();
    },
  };
}

async function tapButton(bridge: SimBridgeServerHandle, button: 1 | 2 | 3 | 4): Promise<void> {
  const res = await bridge.handleHttp("POST", "/v2/sim/button", JSON.stringify({ button, action: "tap" }));
  assert.equal(res.status, 200);
}

async function enterDigitViaButtons(bridge: SimBridgeServerHandle, digit: number): Promise<void> {
  for (let i = 0; i < digit; i++) {
    await tapButton(bridge, 1);
  }
  await tapButton(bridge, 3);
}

async function enterPinViaButtons(bridge: SimBridgeServerHandle, pin4: string): Promise<void> {
  for (const ch of pin4) {
    await enterDigitViaButtons(bridge, Number.parseInt(ch, 10));
  }
}

async function waitForCondition(predicate: () => boolean, timeoutMs = 2000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  while (!predicate()) {
    if (Date.now() > deadline) {
      throw new Error("WAIT_FOR_CONDITION_TIMEOUT");
    }
    await new Promise((r) => setTimeout(r, 10));
  }
}

async function prepareProofSession(
  bridge: SimBridgeServerHandle,
  clientCreds: ReturnType<typeof createSelfSignedClientP256>,
): Promise<{
  readonly session: OwnerTlsClientSession;
  readonly proofPayload: Uint8Array;
  readonly nowSec: bigint;
}> {
  const health = await bridge.handleHttp("GET", "/healthz");
  assert.equal(health.status, 200);
  const devAuthorityPubHex = (JSON.parse(health.body) as Record<string, unknown>).devAuthorityPubHex as string;

  const discovery = await openOwnerGattTlsSessionFromWs(connectBridgeWsOwnerGatt(bridge), clientCreds);
  let caPem = "";
  let boardSpkiHex = "";
  try {
    const nowSec = BigInt(Math.floor(Date.now() / 1000));
    const docReply = await discovery.sendRequest(makeReq("manage", Uint8Array.of(0x86), nowSec), { nowSec });
    const doc = verifyBoardDocumentGrant(
      docReply,
      devAuthorityPubHex,
      discovery.peerLeafDer,
      discovery.peerSpkiHex,
      1n,
      nowSec,
    );
    boardSpkiHex = doc.boardSpkiHex;
    const caB64 = Buffer.from(doc.caDer).toString("base64").match(/.{1,64}/g)?.join("\n") ?? "";
    caPem = `-----BEGIN CERTIFICATE-----\n${caB64}\n-----END CERTIFICATE-----\n`;
  } finally {
    await discovery.close();
  }

  const sw4 = await bridge.handleHttp(
    "POST",
    "/v2/sim/button",
    JSON.stringify({ button: 4, action: "press", holdMs: 1200 }),
  );
  assert.equal(sw4.status, 200);

  const session = await openOwnerGattTlsSessionFromWs(connectBridgeWsOwnerGatt(bridge), clientCreds, {
    caPem,
    expectedBoardSpkiHex: boardSpkiHex,
  });

  const nowSec = BigInt(Math.floor(Date.now() / 1000));
  const offer = encodeApprovalProgressOffer(1n);
  const offerReply = await session.sendRequest(makeReq("manage", offer, nowSec), { nowSec });
  assert.equal(equalBytes(offerReply, offer), true);
  session.link.acceptApprovalProgressOffer(offerReply, 1n);

  const beginReq = makeReq("manage", concat(Uint8Array.of(1, 1), hexToBytes(clientCreds.fingerprintHex)), nowSec);
  const challenge = await session.sendRequest(beginReq, { nowSec });
  assert.equal(challenge.length, 130);

  const clkId = randomBytes(16);
  clkId[0] = (clkId[0] ?? 0) | 1;
  const clkReply = await session.sendRequest(clockRequest(nowSec, clkId), { nowSec });
  assert.equal(readClock(clkReply).result, "button");

  const sig = new Uint8Array(cryptoSign("sha256", Buffer.from(challenge), clientCreds.privateKey));
  const proofPayload = concat(
    Uint8Array.of(2),
    challenge,
    Uint8Array.of(clientCreds.spkiDer.length),
    clientCreds.spkiDer,
    Uint8Array.of(sig.length),
    sig,
  );
  return { session, proofPayload, nowSec };
}

test("Pure button-driven 4-digit x 2-pass PIN registration with Tag 2 APPROVAL_PROGRESS & SW2 clear", async () => {
  const tmpDir = mkdtempSync(join(tmpdir(), "nu54-btn-pin-"));
  const flashPath = join(tmpDir, "flash.bin");
  const clientCreds = createSelfSignedClientP256();
  const bridge = createSimBridgeServer({
    host: "127.0.0.1",
    port: 0,
    flashPath,
    hwUidHex: "223344556677889900aabbccddeeff01",
  });

  const simWs = attachSimV2TextWs(bridge);
  try {
    const { session, proofPayload, nowSec } = await prepareProofSession(bridge, clientCreds);
    try {
      const progressEvents: Uint8Array[] = [];
      const proofPromise = session.sendRequest(makeReq("manage", proofPayload, nowSec), {
        nowSec,
        onApprovalProgress: (p) => progressEvents.push(p),
      });

      const genBytes = bigToBytes(1n, 8);
      const tag1 = concat(Uint8Array.of(1), genBytes);
      const tag2 = (entry: number, kept: number): Uint8Array => concat(Uint8Array.of(2, entry, kept), genBytes);

      // 1. SW1 approval -> Tag 1 [1, gen] AND immediately Tag 2 [2, 1, 0, gen]
      await new Promise((r) => setTimeout(r, 20));
      await tapButton(bridge, 1);
      await waitForCondition(() => progressEvents.length >= 2);
      assert.equal(equalBytes(progressEvents[0]!, tag1), true);
      assert.equal(equalBytes(progressEvents[1]!, tag2(1, 0)), true);

      // 2. Partial entry (digits 1, 5) then SW2 clear -> [2, 1, 1], [2, 1, 2], [2, 1, 0]
      await enterDigitViaButtons(bridge, 1);
      await waitForCondition(() => progressEvents.length >= 3);
      assert.equal(equalBytes(progressEvents[2]!, tag2(1, 1)), true);

      await enterDigitViaButtons(bridge, 5);
      await waitForCondition(() => progressEvents.length >= 4);
      assert.equal(equalBytes(progressEvents[3]!, tag2(1, 2)), true);

      await tapButton(bridge, 2);
      await waitForCondition(() => progressEvents.length >= 5);
      assert.equal(equalBytes(progressEvents[4]!, tag2(1, 0)), true);

      // 3. Complete Pass 1 ("1593") -> [2, 1, 1..4] and [2, 2, 0]
      const beforePass1 = progressEvents.length;
      await enterPinViaButtons(bridge, "1593");
      await waitForCondition(() => progressEvents.some((p, i) => i >= beforePass1 && equalBytes(p, tag2(2, 0))));
      for (let k = 1; k <= 4; k++) {
        assert.equal(
          progressEvents.slice(beforePass1).some((p) => equalBytes(p, tag2(1, k))),
          true,
          `Expected Tag 2 (1, ${k}) during pass 1`,
        );
      }

      // 4. Complete Pass 2 ("1593") -> [2, 2, 1..4] and final 77-byte active status reply
      const beforePass2 = progressEvents.length;
      await enterPinViaButtons(bridge, "1593");
      const proofReply = await proofPromise;
      for (let k = 1; k <= 4; k++) {
        assert.equal(
          progressEvents.slice(beforePass2).some((p) => equalBytes(p, tag2(2, k))),
          true,
          `Expected Tag 2 (2, ${k}) during pass 2`,
        );
      }

      const activeSt = parseOwnerStatus77(proofReply);
      assert.equal(activeSt.state, "active");
      assert.equal(activeSt.generation, 1n);
      assert.equal(activeSt.owner, clientCreds.fingerprintHex);

      // Verify /v2/sim WS received pin_progress updates and NEVER received raw `pin`
      const wsPinEvents = simWs.messages.filter((m) => m.type === "pin_progress");
      assert.ok(wsPinEvents.length >= 10);
      assert.equal(wsPinEvents.some((m) => "pin" in m), false, "WS pin_progress must strip raw pin");
      assert.equal(wsPinEvents.some((m) => m.state === "done"), true);

      // Verify post-registration opcodes (0x79, 0x7f) succeed on the newly registered board
      const r7f = await session.sendRequest(makeReq("manage", Uint8Array.of(0x7f), nowSec), { nowSec });
      assert.equal(r7f.length, 75);
      const decoded7f = decodeSpendingStatusHex(bytesToHex(r7f, false));
      assert.equal(decoded7f.ok, true);
      if (decoded7f.ok) {
        assert.equal(decoded7f.value.deviceMode, 2);
      }

      const acctChal = randomBytes(32);
      acctChal[0] = 0x55;
      const r79 = await session.sendRequest(
        makeReq("manage", concat(Uint8Array.of(0x79), acctChal), nowSec),
        { nowSec },
      );
      assert.equal(r79.length, 150);
      assert.equal(r79[0], 0x79);
    } finally {
      await session.close();
    }
  } finally {
    simWs.close();
    await bridge.close();
    rmSync(tmpDir, { recursive: true, force: true });
  }
});

test("Button-driven registration rejects weak PIN (1111) and closes session without registering", async () => {
  const tmpDir = mkdtempSync(join(tmpdir(), "nu54-btn-weak-"));
  const flashPath = join(tmpDir, "flash.bin");
  const clientCreds = createSelfSignedClientP256();
  const bridge = createSimBridgeServer({
    host: "127.0.0.1",
    port: 0,
    flashPath,
    hwUidHex: "3344556677889900aabbccddeeff0102",
  });

  try {
    const { session, proofPayload, nowSec } = await prepareProofSession(bridge, clientCreds);
    try {
      const progressEvents: Uint8Array[] = [];
      const proofPromise = session.sendRequest(makeReq("manage", proofPayload, nowSec), {
        nowSec,
        onApprovalProgress: (p) => progressEvents.push(p),
      });
      await new Promise((r) => setTimeout(r, 20));
      await tapButton(bridge, 1);
      await waitForCondition(() => progressEvents.length >= 2);
      await enterPinViaButtons(bridge, "1111");

      await assert.rejects(() => proofPromise, /TLS_SESSION_CLOSED/);
    } finally {
      await session.close();
    }

    // Verify board remained unregistered (state === "new", generation === 0)
    const verifySession = await openOwnerGattTlsSessionFromWs(connectBridgeWsOwnerGatt(bridge), clientCreds);
    try {
      const stReply = await verifySession.sendRequest(makeReq("manage", Uint8Array.of(0x03), nowSec), { nowSec });
      const st = parseOwnerStatus77(stReply);
      assert.equal(st.state, "new");
      assert.equal(st.generation, 0n);
    } finally {
      await verifySession.close();
    }
  } finally {
    await bridge.close();
    rmSync(tmpDir, { recursive: true, force: true });
  }
});

test("Button-driven registration rejects mismatched 2nd pass PIN and closes session without registering", async () => {
  const tmpDir = mkdtempSync(join(tmpdir(), "nu54-btn-mismatch-"));
  const flashPath = join(tmpDir, "flash.bin");
  const clientCreds = createSelfSignedClientP256();
  const bridge = createSimBridgeServer({
    host: "127.0.0.1",
    port: 0,
    flashPath,
    hwUidHex: "44556677889900aabbccddeeff010203",
  });

  try {
    const { session, proofPayload, nowSec } = await prepareProofSession(bridge, clientCreds);
    try {
      const progressEvents: Uint8Array[] = [];
      const proofPromise = session.sendRequest(makeReq("manage", proofPayload, nowSec), {
        nowSec,
        onApprovalProgress: (p) => progressEvents.push(p),
      });
      await new Promise((r) => setTimeout(r, 20));
      await tapButton(bridge, 1);
      await waitForCondition(() => progressEvents.length >= 2);
      await enterPinViaButtons(bridge, "1593");
      await waitForCondition(() =>
        progressEvents.some((p) => equalBytes(p, concat(Uint8Array.of(2, 2, 0), bigToBytes(1n, 8)))),
      );
      await enterPinViaButtons(bridge, "1594");

      await assert.rejects(() => proofPromise, /TLS_SESSION_CLOSED/);
    } finally {
      await session.close();
    }

    const verifySession = await openOwnerGattTlsSessionFromWs(connectBridgeWsOwnerGatt(bridge), clientCreds);
    try {
      const stReply = await verifySession.sendRequest(makeReq("manage", Uint8Array.of(0x03), nowSec), { nowSec });
      const st = parseOwnerStatus77(stReply);
      assert.equal(st.state, "new");
      assert.equal(st.generation, 0n);
    } finally {
      await verifySession.close();
    }
  } finally {
    await bridge.close();
    rmSync(tmpDir, { recursive: true, force: true });
  }
});
