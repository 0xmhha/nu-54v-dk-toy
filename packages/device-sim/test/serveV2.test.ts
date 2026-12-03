// Comprehensive tests for the NU-54V-DK V2 Hardware Simulator Bridge (scripts/serve-v2.ts).
import { test } from "node:test";
import assert from "node:assert/strict";
import { sign as cryptoSign } from "node:crypto";
import { Duplex } from "node:stream";
import { bigToBytes, bytesToHex, concat, hexToBytes } from "@nu54/protocol";
import {
  decodeSpendingStatusV2,
  decodeTelemetryFrame,
  DEVICE_MODE,
  encodeModeLifecycleRequest,
  encodeTelemetryRequest,
  HW_V2_OPCODES,
  MODE_SUBOP,
  modeRentalChallengeHash,
  modeRentalStatement,
  modeRentalWipeDigest,
  SW_MASK,
  TELEMETRY_SUBOP,
  verifyModeAttestation,
} from "../src/index.ts";
import {
  computeWsAccept,
  createSimV2Server,
  decodeWsFrames,
  encodeWsFrame,
  type WsFrame,
} from "../scripts/serve-v2.ts";

const MASK_KEY = Uint8Array.of(0x37, 0xfa, 0x21, 0x3d);

function createDuplexPair(): { clientEnd: Duplex; serverEnd: Duplex } {
  const serverEnd = new Duplex({
    read() {},
    write(chunk: Buffer, _enc, cb) {
      clientEnd.push(Buffer.from(chunk));
      cb();
    },
  });
  const clientEnd = new Duplex({
    read() {},
    write(chunk: Buffer, _enc, cb) {
      serverEnd.push(Buffer.from(chunk));
      cb();
    },
  });
  return { clientEnd, serverEnd };
}

function parseJson(raw: string): Record<string, unknown> {
  return JSON.parse(raw) as Record<string, unknown>;
}

async function flushStreams(): Promise<void> {
  await new Promise<void>((resolve) => setImmediate(resolve));
}

test("serve-v2 rejects non-loopback host by default & serves /healthz, /v2/sim/state, CORS, 404", async () => {
  assert.throws(() => createSimV2Server({ host: "0.0.0.0" }), /REFUSED_NON_LOOPBACK_HOST/);

  const sim = createSimV2Server({ port: 8092 });
  try {
    const health = sim.handleHttp("GET", "/healthz");
    assert.equal(health.status, 200);
    const hBody = parseJson(health.body);
    assert.equal(hBody.ok, true);
    assert.equal(hBody.version, "3.1");
    assert.equal(hBody.port, 8092);
    assert.equal(hBody.deviceMode, DEVICE_MODE.FACTORY);
    assert.equal(typeof hBody.hwUid, "string");
    assert.equal((hBody.hwUid as string).length, 32);

    const state = sim.handleHttp("GET", "/v2/sim/state");
    assert.equal(state.status, 200);
    const sBody = parseJson(state.body);
    const statusObj = sBody.status as Record<string, unknown>;
    assert.equal(statusObj.deviceMode, DEVICE_MODE.FACTORY);
    assert.equal(statusObj.primaryAccount, "0x" + "00".repeat(20));
    assert.equal(sBody.faultMode, "none");
    assert.equal(typeof sBody.identityPubHex, "string");
    assert.equal((sBody.identityPubHex as string).length, 64);

    assert.equal(sim.handleHttp("OPTIONS", "/v2/sim/state").status, 204);
    assert.equal(sim.handleHttp("GET", "/v2/sim/unknown").status, 404);
  } finally {
    await sim.close();
  }
});

test("serve-v2 POST /v2/sim/opcode handles 0x7f FACTORY zero account & 0x8d 120B attestations + dual-auth wipe", async () => {
  const sim = createSimV2Server({ defaultPin: "1593" });
  try {
    // 1. 0x7f in FACTORY mode accepts all-zero primaryAccount
    const statusRes = sim.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: "7f" }));
    assert.equal(statusRes.status, 200);
    const statusReply = hexToBytes(parseJson(statusRes.body).replyHex as string);
    const decodedStatus = decodeSpendingStatusV2(statusReply);
    assert.equal(decodedStatus.deviceMode, DEVICE_MODE.FACTORY);
    assert.equal(decodedStatus.primaryAccount, "0x" + "00".repeat(20));

    // 2. 0x8d subOp=1 returns 120B challenge-bound attestation & rejects replay under wrong nonce
    const nonceA = new Uint8Array(32).fill(0x2a);
    const nonceB = new Uint8Array(32).fill(0x2b);
    const attReqHex = bytesToHex(encodeModeLifecycleRequest(MODE_SUBOP.GET_MODE_ATTESTATION, nonceA), false);
    const attRes = sim.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: attReqHex }));
    assert.equal(attRes.status, 200);
    const attBytes = hexToBytes(parseJson(attRes.body).replyHex as string);
    assert.equal(verifyModeAttestation(attBytes, nonceA, sim.device.identityPublicKey).valid, true);
    assert.equal(verifyModeAttestation(attBytes, nonceB, sim.device.identityPublicKey).valid, false);

    // 3. 0x8d subOp=3 RENTAL provisioning + 0x8d subOp=4 dual-auth (34B rejected, 98B accepted)
    assert.ok(sim.operatorKeyPair !== null);
    const opPriv = sim.operatorKeyPair.privateKey;
    const opPubRaw = sim.device.operatorPublicKeyRaw!;
    const rentalSig = new Uint8Array(cryptoSign(null, modeRentalStatement(sim.device.hwUid, 1n), opPriv));
    const rentalReq = encodeModeLifecycleRequest(MODE_SUBOP.ENTER_RENTAL_PROVISION, concat(bigToBytes(1n, 8), rentalSig));
    const rentalRes = sim.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: bytesToHex(rentalReq, false) }));
    assert.equal(rentalRes.status, 200);
    const rentalAtt = hexToBytes(parseJson(rentalRes.body).replyHex as string);
    assert.equal(
      verifyModeAttestation(rentalAtt, modeRentalChallengeHash(1n, opPubRaw), sim.device.identityPublicKey).valid,
      true,
    );

    const wipeNonce = new Uint8Array(32).fill(0x9d);
    const unsignedWipeReq = encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, wipeNonce);
    const deniedWipe = sim.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: bytesToHex(unsignedWipeReq, false) }));
    assert.equal(deniedWipe.status, 400);
    assert.match(parseJson(deniedWipe.body).error as string, /RENTAL_WIPE_AUTH_REQUIRED/);

    const wipeSig = new Uint8Array(cryptoSign(null, modeRentalWipeDigest(sim.device.hwUid, 1n, wipeNonce), opPriv));
    const signedWipeReq = encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, concat(wipeNonce, wipeSig));
    const okWipe = sim.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: bytesToHex(signedWipeReq, false) }));
    assert.equal(okWipe.status, 200);
    const wipeAtt = hexToBytes(parseJson(okWipe.body).replyHex as string);
    assert.equal(verifyModeAttestation(wipeAtt, wipeNonce, sim.device.identityPublicKey).valid, true);
    assert.equal(sim.device.deviceMode, DEVICE_MODE.FACTORY);

    // 4. Malformed opcode inputs return 400
    assert.equal(sim.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: "zz" })).status, 400);
    assert.equal(sim.handleHttp("POST", "/v2/sim/opcode", "{bad-json").status, 400);
  } finally {
    await sim.close();
  }
});

test("serve-v2 HTTP /v2/sim/button, /v2/sim/pin & /v2/sim/fault (power_loss, storage_refuse_erase, pin_lock_trigger)", async () => {
  const sim = createSimV2Server({ defaultPin: "1593" });
  try {
    // Enter personal mode so wallet & PIN are active
    const ownerHash = new Uint8Array(32).fill(0x51);
    const enterReq = encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, ownerHash);
    assert.equal(sim.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: bytesToHex(enterReq, false) })).status, 200);

    // Button tap, chord & validation
    const tapRes = sim.handleHttp("POST", "/v2/sim/button", JSON.stringify({ button: 1, action: "tap", holdMs: 120 }));
    assert.equal(tapRes.status, 200);
    assert.equal(parseJson(tapRes.body).gesture, "click");
    const chordRes = sim.handleHttp(
      "POST",
      "/v2/sim/button",
      JSON.stringify({ button: 2, action: "chord", buttons: [2, 3], holdMs: 3100 }),
    );
    assert.equal(chordRes.status, 200);
    assert.equal(parseJson(chordRes.body).gesture, "chord_reset");
    assert.equal(sim.handleHttp("POST", "/v2/sim/button", JSON.stringify({ button: 9, action: "tap" })).status, 400);
    assert.equal(sim.handleHttp("POST", "/v2/sim/button", JSON.stringify({ button: 1, action: "boom" })).status, 400);

    // PIN wrong increments fail count; valid resets to 0; bad format rejected
    const badPinRes = sim.handleHttp("POST", "/v2/sim/pin", JSON.stringify({ pin: "9999" }));
    assert.equal(badPinRes.status, 200);
    assert.equal(parseJson(badPinRes.body).result, "wrong");
    assert.equal(parseJson(badPinRes.body).pinFailCount, 1);

    const okPinRes = sim.handleHttp("POST", "/v2/sim/pin", JSON.stringify({ pin: "1593" }));
    assert.equal(okPinRes.status, 200);
    assert.equal(parseJson(okPinRes.body).result, "ok");
    assert.equal(parseJson(okPinRes.body).pinFailCount, 0);
    assert.equal(sim.handleHttp("POST", "/v2/sim/pin", JSON.stringify({ pin: "abc" })).status, 400);

    // Fault: storage_refuse_erase blocks wipe & reboot with 409 until cleared
    assert.equal(sim.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "storage_refuse_erase" })).status, 200);
    const wipeReq = encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, new Uint8Array(32).fill(0xaa));
    assert.equal(sim.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: bytesToHex(wipeReq, false) })).status, 400);
    assert.equal(sim.device.wipeJournalPending, true);

    const blockedReboot = sim.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "reboot" }));
    assert.equal(blockedReboot.status, 409);

    assert.equal(sim.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "none" })).status, 200);
    const okReboot = sim.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "reboot" }));
    assert.equal(okReboot.status, 200);
    assert.equal(parseJson(okReboot.body).recoveredPendingWipe, true);
    assert.equal(parseJson(okReboot.body).deviceMode, DEVICE_MODE.FACTORY);
    assert.equal(sim.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "bogus" })).status, 400);
  } finally {
    await sim.close();
  }
});

test("serve-v2 WS /v2/sim RFC 6455 binary/JSON opcodes, Ping/Pong & live 0x8c telemetry push", async () => {
  // Verify RFC 6455 Sec-WebSocket-Accept canonical test vector (RFC 6455 Section 1.3)
  assert.equal(computeWsAccept("dGhlIHNhbXBsZSBub25jZQ=="), "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=");

  const sim = createSimV2Server({ defaultPin: "1593" });
  const { clientEnd, serverEnd } = createDuplexPair();
  const receivedFrames: WsFrame[] = [];
  let rxBuf = Buffer.alloc(0);

  clientEnd.on("data", (chunk: Buffer) => {
    rxBuf = Buffer.concat([rxBuf, chunk]);
    const parsed = decodeWsFrames(rxBuf, false);
    rxBuf = Buffer.from(parsed.rest);
    receivedFrames.push(...parsed.frames);
  });

  const detach = sim.attachWsStream(serverEnd);
  try {
    assert.equal(sim.wsClientsCount(), 1);

    // 1. JSON subscribeTelemetry -> receives immediate 24B 0x8c telemetry snapshot
    clientEnd.write(encodeWsFrame(0x01, Buffer.from(JSON.stringify({ type: "subscribeTelemetry" })), MASK_KEY));
    await flushStreams();
    const snapFrames = receivedFrames.filter((f) => f.opcode === 0x01).map((f) => parseJson(Buffer.from(f.payload).toString("utf8")));
    assert.equal(snapFrames.length, 1);
    assert.equal(snapFrames[0].type, "telemetry");
    const snap24 = hexToBytes(snapFrames[0].frameHex as string);
    assert.equal(snap24.length, 24);
    assert.equal(decodeTelemetryFrame(snap24).deviceMode, DEVICE_MODE.FACTORY);

    // 2. HTTP /v2/sim/button triggers LIVE 0x8c push over WS with SW1 mask!
    const beforePush = receivedFrames.length;
    const btnRes = sim.handleHttp("POST", "/v2/sim/button", JSON.stringify({ button: 1, action: "tap", holdMs: 120 }));
    assert.equal(btnRes.status, 200);
    await flushStreams();
    const pushedEvents = receivedFrames
      .slice(beforePush)
      .filter((f) => f.opcode === 0x01)
      .map((f) => parseJson(Buffer.from(f.payload).toString("utf8")));
    assert.ok(pushedEvents.length >= 1);
    assert.ok(
      pushedEvents.some(
        (ev) => ev.type === "telemetry" && ((ev.decoded as Record<string, unknown>).swDebouncedMask as number) === SW_MASK.SW1,
      ),
    );

    // 3. JSON opcode 0x7f over WS
    const beforeJsonOp = receivedFrames.length;
    clientEnd.write(
      encodeWsFrame(0x01, Buffer.from(JSON.stringify({ type: "opcode", id: "req-1", hex: "7f" })), MASK_KEY),
    );
    await flushStreams();
    const jsonOpReplies = receivedFrames
      .slice(beforeJsonOp)
      .filter((f) => f.opcode === 0x01)
      .map((f) => parseJson(Buffer.from(f.payload).toString("utf8")));
    const opReply = jsonOpReplies.find((m) => m.type === "reply" && m.id === "req-1");
    assert.ok(opReply !== undefined);
    assert.equal(opReply.opcode, HW_V2_OPCODES.SPEND_STATUS);
    assert.equal(decodeSpendingStatusV2(hexToBytes(opReply.hex as string)).deviceMode, DEVICE_MODE.FACTORY);

    // 4. Binary raw opcode 0x8c SUBSCRIBE & 0x7f over WS
    const beforeBin = receivedFrames.length;
    clientEnd.write(encodeWsFrame(0x02, encodeTelemetryRequest(TELEMETRY_SUBOP.SUBSCRIBE), MASK_KEY));
    clientEnd.write(encodeWsFrame(0x02, Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS), MASK_KEY));
    await flushStreams();
    const binReplies = receivedFrames.slice(beforeBin).filter((f) => f.opcode === 0x02);
    assert.equal(binReplies.length, 2);
    assert.equal(binReplies[0].payload.length, 24);
    assert.equal(binReplies[1].payload.length, 75);

    // 5. Ping -> Pong
    const beforePing = receivedFrames.length;
    clientEnd.write(encodeWsFrame(0x09, Buffer.from("ping-v2"), MASK_KEY));
    await flushStreams();
    const pong = receivedFrames.slice(beforePing).find((f) => f.opcode === 0x0a);
    assert.ok(pong !== undefined);
    assert.equal(Buffer.from(pong.payload).toString("utf8"), "ping-v2");

    // 6. Unsubscribe stops telemetry pushes
    clientEnd.write(encodeWsFrame(0x01, Buffer.from(JSON.stringify({ type: "unsubscribeTelemetry" })), MASK_KEY));
    await flushStreams();
    const afterUnsub = receivedFrames.length;
    sim.handleHttp("POST", "/v2/sim/button", JSON.stringify({ button: 3, action: "tap", holdMs: 120 }));
    await flushStreams();
    assert.equal(receivedFrames.length, afterUnsub);

    // 7. Close frame cleanly tears down WS client
    clientEnd.write(encodeWsFrame(0x08, new Uint8Array(0), MASK_KEY));
    await flushStreams();
    assert.equal(sim.wsClientsCount(), 0);
  } finally {
    detach();
    clientEnd.destroy();
    await sim.close();
  }
});

test("serve-v2 live loopback HTTP listener & clean shutdown (when TCP loopback is permitted)", async () => {
  const sim = createSimV2Server({ host: "127.0.0.1", port: 0 });
  try {
    let bound: { host: string; port: number };
    try {
      bound = await sim.listen();
    } catch (err) {
      const code = (err as NodeJS.ErrnoException).code;
      if (code === "EPERM" || code === "EACCES") {
        // Strict sandboxed environment prohibits loopback bind; in-process suites already verified all routes & WS.
        return;
      }
      throw err;
    }

    assert.equal(bound.host, "127.0.0.1");
    assert.ok(bound.port > 0);
    try {
      const resp = await fetch(`http://127.0.0.1:${bound.port}/healthz`);
      assert.equal(resp.status, 200);
      const data = (await resp.json()) as Record<string, unknown>;
      assert.equal(data.ok, true);
      assert.equal(data.version, "3.1");
    } catch (err) {
      const cause = (err as { cause?: NodeJS.ErrnoException }).cause;
      const code = cause?.code ?? (err as NodeJS.ErrnoException).code;
      if (code === "EPERM" || code === "EACCES") return;
      throw err;
    }
  } finally {
    await sim.close();
    assert.equal(sim.wsClientsCount(), 0);
  }
});
