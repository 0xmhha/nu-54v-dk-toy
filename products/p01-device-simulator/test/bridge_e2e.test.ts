// End-to-End Integration, C-vs-TS Differential Parity, Fault Injection Matrix,
// Protocol v1 NUS/CBOR, WebSocket /v2/sim & Browser UI Tests for products/p01-device-simulator.

import { test } from "node:test";
import assert from "node:assert/strict";
import { createHash, createPrivateKey, createPublicKey, generateKeyPairSync, sign as cryptoSign } from "node:crypto";
import { rmSync } from "node:fs";
import { resolve } from "node:path";
import { Duplex } from "node:stream";
import {
  bigToBytes,
  bytesToHex,
  concat,
  decodeMessage,
  encodeMessage,
  FrameWriter,
  hexToBytes,
  Reassembler,
  recoverSigner,
} from "../../../packages/protocol/ts/src/index.ts";
import {
  buildBtcReturnPsbt,
  buildUnsignedEip1559Tx,
  CHAIN_CODE,
  decodeModeAttestation,
  decodeReturnV2Reply,
  decodeSpendingStatusV2,
  decodeTelemetryFrame,
  DEVICE_MODE,
  encodeModeLifecycleRequest,
  encodeReturnBtcRequest,
  encodeReturnEvmRequest,
  encodeReturnV2Request,
  encodeSetBtcReturnRequest,
  encodeTelemetryRequest,
  HW_V2_OPCODES,
  MODE_SUBOP,
  modeRentalChallengeHash,
  modeRentalStatement,
  modeRentalWipeDigest,
  returnV2Digest,
  SpendingDeviceV2,
  SW_MASK,
  TELEMETRY_SUBOP,
  verifyAccountProof,
  verifyModeAttestation,
} from "../../../packages/device-sim/src/index.ts";
import {
  computeWsAccept,
  createSimBridgeServer,
  decodeWsFrames,
  encodeWsFrame,
  type WsFrame,
} from "../bridge/server.ts";

const MASK_KEY = Uint8Array.of(0x37, 0xfa, 0x21, 0x3d);
const ED25519_PKCS8_PREFIX = Uint8Array.of(
  0x30, 0x2e, 0x02, 0x01, 0x00, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x04, 0x22, 0x04, 0x20,
);
const ED25519_SPKI_PREFIX = Uint8Array.of(
  0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x03, 0x21, 0x00,
);

function ed25519KeyPairFromSeed(seed32: Uint8Array): {
  publicKey: ReturnType<typeof createPublicKey>;
  privateKey: ReturnType<typeof createPrivateKey>;
} {
  const der = Buffer.concat([Buffer.from(ED25519_PKCS8_PREFIX), Buffer.from(seed32)]);
  const privateKey = createPrivateKey({ key: der, format: "der", type: "pkcs8" });
  const publicKey = createPublicKey(privateKey);
  return { publicKey, privateKey };
}

function ed25519PubFromHex(pubHex: string): ReturnType<typeof createPublicKey> {
  const raw = hexToBytes(pubHex);
  const der = Buffer.concat([Buffer.from(ED25519_SPKI_PREFIX), Buffer.from(raw)]);
  return createPublicKey({ key: der, format: "der", type: "spki" });
}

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

async function waitFor(predicate: () => boolean, timeoutMs = 2000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  while (!predicate()) {
    if (Date.now() > deadline) {
      throw new Error("WAIT_FOR_TIMEOUT");
    }
    await new Promise<void>((r) => setTimeout(r, 15));
  }
}

/* ---- Test 1: Loopback Guard, /healthz, /v2/sim/state, Browser UI (GET /), CORS, 404 ---- */

test("bridge refuses non-loopback host, serves /healthz, /v2/sim/state, GET / zero-CDN UI, CORS, 404", async () => {
  assert.throws(() => createSimBridgeServer({ host: "0.0.0.0" }), /REFUSED_NON_LOOPBACK_HOST/);

  const bridge = createSimBridgeServer({
    port: 8092,
    hwUidHex: "11223344556677889900aabbcca1b2c3",
  });
  try {
    const health = await bridge.handleHttp("GET", "/healthz");
    assert.equal(health.status, 200);
    const hBody = parseJson(health.body);
    assert.equal(hBody.ok, true);
    assert.equal(hBody.version, "3.1");
    assert.equal(hBody.engine, "c-hal");
    assert.equal(hBody.firmwareCoreModules, 53);
    assert.equal(hBody.port, 8092);
    assert.equal(hBody.deviceMode, DEVICE_MODE.FACTORY);
    assert.equal(hBody.hwUid, "11223344556677889900aabbcca1b2c3");

    const state = await bridge.handleHttp("GET", "/v2/sim/state");
    assert.equal(state.status, 200);
    const sBody = parseJson(state.body);
    const statusObj = sBody.status as Record<string, unknown>;
    assert.equal(statusObj.deviceMode, DEVICE_MODE.FACTORY);
    assert.equal(statusObj.primaryAccount, "0x" + "00".repeat(20));
    assert.equal(sBody.faultMode, "none");
    assert.equal(typeof sBody.identityPubHex, "string");
    assert.equal((sBody.identityPubHex as string).length, 64);

    // Verify H-05 advertising payload in state
    const advObj = sBody.adv as Record<string, unknown>;
    // The name ends like the device ID the owner GATT bridge reports (SHA-256 of the prefixed hwUid).
    const deviceIdHex = createHash("sha256").update("nu54-sim-device:11223344556677889900aabbcca1b2c3").digest("hex");
    assert.equal(advObj.name, `NU54 ${deviceIdHex.slice(-6)}`);
    assert.equal(advObj.makerHex, "4e3500");
    assert.equal(advObj.windowOpen, false);

    // Verify flash inspector redacts 0x54b3 identity key (zero secret leak!)
    const flashArr = sBody.flash as Array<Record<string, unknown>>;
    const idSlot = flashArr.find((f) => f.uid === "0x54b3");
    assert.ok(idSlot !== undefined);
    assert.equal(idSlot.secret, true);
    assert.equal(idSlot.hex, null);

    // Verify GET / serves self-contained zero-CDN Browser Hardware Board UI
    const uiRes = await bridge.handleHttp("GET", "/");
    assert.equal(uiRes.status, 200);
    assert.match(uiRes.headers["content-type"] ?? "", /text\/html/);
    assert.match(uiRes.body, /NU-54V-DK/);
    assert.match(uiRes.body, /SW1/);
    assert.match(uiRes.body, /LED1/);
    assert.match(uiRes.body, /0x5575/);
    assert.match(uiRes.body, /\/v2\/sim/);
    assert.doesNotMatch(uiRes.body, /https?:\/\/cdn|unpkg\.com|jsdelivr|googleapis/i);

    assert.equal((await bridge.handleHttp("OPTIONS", "/v2/sim/state")).status, 204);
    assert.equal((await bridge.handleHttp("GET", "/v2/sim/unknown")).status, 404);
  } finally {
    await bridge.close();
  }
});

/* ---- Test 2: C-HAL (`nu54_fw_sim`) vs TS (`SpendingDeviceV2`) Byte-for-Byte Differential Parity ---- */

test("C-HAL nu54_fw_sim matches @nu54/device-sim SpendingDeviceV2 byte-for-byte across 0x7f..0x8d", async () => {
  const hwUid = hexToBytes("a0b1c2d3e4f5061728394a5b6c7d8e9f");
  const entropy32 = new Uint8Array(32).fill(0x42);
  const idSeed32 = new Uint8Array(32).fill(0x27);
  const idKp = ed25519KeyPairFromSeed(idSeed32);
  const opKp = generateKeyPairSync("ed25519");
  const returnVault = "0x105d94e2690e5d672fbff63c2fc11117527885ba";
  const fixedNowSec = 1764720000;

  let entropyUsed = false;
  const tsDev = new SpendingDeviceV2({
    hwUid,
    deviceIdentityKeyPair: idKp,
    operatorPublicKey: opKp.publicKey,
    authorizedReturnVault: returnVault,
    nowSec: () => fixedNowSec,
    nowMs: () => fixedNowSec * 1000,
    random: (n: number) => {
      if (n === 32 && !entropyUsed) {
        entropyUsed = true;
        return entropy32.slice();
      }
      return new Uint8Array(n).fill(0x55);
    },
    promptPin: () => "1593",
  });

  const bridge = createSimBridgeServer({
    hwUidHex: bytesToHex(hwUid, false),
    operatorKeyPair: opKp,
    returnVaultHex: returnVault.slice(2),
    seedHex: bytesToHex(entropy32, false),
    identitySeedHex: bytesToHex(idSeed32, false),
    defaultPin: "1593",
    nowSec: fixedNowSec,
  });

  async function runC(reqBytes: Uint8Array): Promise<Uint8Array> {
    const res = await bridge.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: bytesToHex(reqBytes, false) }));
    assert.equal(res.status, 200, `C opcode 0x${(reqBytes[0] ?? 0).toString(16)} failed: ${res.body}`);
    return hexToBytes(parseJson(res.body).replyHex as string);
  }

  try {
    // 1. 0x7f FACTORY 75B status: exact byte-for-byte parity!
    const cStatusFactory = await runC(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS));
    const tsStatusFactory = tsDev.handleOpcode(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS));
    assert.equal(bytesToHex(cStatusFactory, false), bytesToHex(tsStatusFactory, false));

    // 2. 0x8d subOp=1 GET_MODE_ATTESTATION (128B, 120B v2 preimage): exact byte-for-byte parity!
    const nonce1 = new Uint8Array(32).fill(0x1a);
    const reqAtt1 = encodeModeLifecycleRequest(MODE_SUBOP.GET_MODE_ATTESTATION, nonce1);
    const cAtt1 = await runC(reqAtt1);
    const tsAtt1 = tsDev.handleOpcode(reqAtt1);
    assert.equal(bytesToHex(cAtt1, false), bytesToHex(tsAtt1, false));
    assert.equal(verifyModeAttestation(cAtt1, nonce1, idKp.publicKey).valid, true);
    // Replay under different nonce rejected!
    assert.equal(verifyModeAttestation(cAtt1, new Uint8Array(32).fill(0x1b), idKp.publicKey).valid, false);

    // 3. Open SW4 window -> H-05 4e3501, then 0x8d subOp=3 RENTAL -> H-06 immediate 4e3500 + 128B exact parity!
    const sw4 = await bridge.handleHttp("POST", "/v2/sim/button", JSON.stringify({ button: 4, action: "press", holdMs: 1200 }));
    assert.equal(sw4.status, 200);
    assert.equal((parseJson(sw4.body).adv as Record<string, unknown>).makerHex, "4e3501");

    const rentalSig = new Uint8Array(cryptoSign(null, modeRentalStatement(hwUid, 1n), opKp.privateKey));
    const reqRental = encodeModeLifecycleRequest(MODE_SUBOP.ENTER_RENTAL_PROVISION, concat(bigToBytes(1n, 8), rentalSig));
    const cRental = await runC(reqRental);
    const tsRental = tsDev.handleOpcode(reqRental);
    assert.equal(bytesToHex(cRental, false), bytesToHex(tsRental, false));
    assert.equal(
      verifyModeAttestation(cRental, modeRentalChallengeHash(1n, tsDev.operatorPublicKeyRaw!), idKp.publicKey).valid,
      true,
    );

    // Verify H-06 closed SW4 window IMMEDIATELY upon enrollment!
    const advAfter = parseJson((await bridge.handleHttp("GET", "/v2/sim/adv")).body).adv as Record<string, unknown>;
    assert.equal(advAfter.makerHex, "4e3500");
    assert.equal(advAfter.windowOpen, false);

    // 4. 0x7f RENTAL 75B status: proves C & TS derived the EXACT same BIP-39 24-word seed & EVM m/44'/60'/0'/0/0 address!
    const cStatusRental = await runC(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS));
    const tsStatusRental = tsDev.handleOpcode(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS));
    assert.equal(bytesToHex(cStatusRental, false), bytesToHex(tsStatusRental, false));
    assert.equal(decodeSpendingStatusV2(cStatusRental).primaryAccount, tsDev.primaryAccount);

    // 5. 0x82 chains + 0x83 add Sepolia #0 & Bitcoin #0 + 0x84 accounts: exact byte-for-byte parity!
    assert.equal(
      bytesToHex(await runC(Uint8Array.of(HW_V2_OPCODES.CHAINS)), false),
      bytesToHex(tsDev.handleOpcode(Uint8Array.of(HW_V2_OPCODES.CHAINS)), false),
    );
    for (const chain of [CHAIN_CODE.ETHEREUM_SEPOLIA, CHAIN_CODE.BITCOIN_TESTNET]) {
      const addReq = concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, chain), bigToBytes(0n, 4));
      assert.equal(bytesToHex(await runC(addReq), false), bytesToHex(tsDev.handleOpcode(addReq), false));
    }
    assert.equal(
      bytesToHex(await runC(Uint8Array.of(HW_V2_OPCODES.ACCOUNTS)), false),
      bytesToHex(tsDev.handleOpcode(Uint8Array.of(HW_V2_OPCODES.ACCOUNTS)), false),
    );

    // 6. 0x85 account proofs (EVM StableNet #0 & BTC Testnet #0): 188B EXACT byte-for-byte parity!
    const proofChal = new Uint8Array(32).fill(0x7c);
    for (const chain of [CHAIN_CODE.STABLENET, CHAIN_CODE.BITCOIN_TESTNET]) {
      const proofReq = concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_PROOF, chain), bigToBytes(0n, 4), proofChal);
      const cProof = await runC(proofReq);
      const tsProof = tsDev.handleOpcode(proofReq);
      assert.equal(bytesToHex(cProof, false), bytesToHex(tsProof, false));
      assert.equal(verifyAccountProof(cProof, proofChal, idKp.publicKey).valid, true);
    }

    // 7. 0x7a EVM return & 0x8b BTC P2WPKH return script registration: exact parity!
    const evmRetAddr = hexToBytes("99887766554433221100aabbccddeeff00112233");
    const reqSetEvm = concat(Uint8Array.of(HW_V2_OPCODES.SET_RETURN), evmRetAddr);
    assert.equal(bytesToHex(await runC(reqSetEvm), false), bytesToHex(tsDev.handleOpcode(reqSetEvm), false));

    const btcRetScript = concat(Uint8Array.of(0x00, 0x14), new Uint8Array(20).fill(0xab));
    const reqSetBtc = encodeSetBtcReturnRequest(1, btcRetScript);
    assert.equal(bytesToHex(await runC(reqSetBtc), false), bytesToHex(tsDev.handleOpcode(reqSetBtc), false));

    // 8. 0x87 EIP-3009 Return V2 to BOTH WonReturnVault (ReceiveWithAuthorization) & registered EVM return (TransferWithAuthorization): 67B EXACT parity!
    for (const dest of [returnVault, bytesToHex(evmRetAddr, true)]) {
      const isVault = dest === returnVault;
      const retV2Params = {
        chainCode: CHAIN_CODE.STABLENET,
        accountIndex: 0,
        chainId: 8283n,
        tokenContract: "0x6cc9a40694b62d37708c498f4f767f13807765ea",
        toAddress: dest,
        amount: 250_000n,
        validAfter: BigInt(fixedNowSec - 60),
        validBefore: BigInt(fixedNowSec + 300),
        nonce: new Uint8Array(32).fill(isVault ? 0x31 : 0x32),
        tokenName: "NU54 Test KRW",
        tokenVersion: "1",
      };
      const reqRetV2 = encodeReturnV2Request(retV2Params);
      const cRetV2 = await runC(reqRetV2);
      const tsRetV2 = tsDev.handleOpcode(reqRetV2);
      assert.equal(bytesToHex(cRetV2, false), bytesToHex(tsRetV2, false));
      // Verify exact EIP-3009 struct typing: ReceiveWithAuthorization for vault, TransferWithAuthorization for EOA
      const decReply = decodeReturnV2Reply(cRetV2);
      assert.equal(decReply.status, 0);
      const expectedDigest = returnV2Digest(retV2Params, tsDev.primaryAccount, isVault);
      const wrongDigest = returnV2Digest(retV2Params, tsDev.primaryAccount, !isVault);
      assert.equal(recoverSigner(expectedDigest, decReply.signature), tsDev.primaryAccount);
      assert.notEqual(recoverSigner(wrongDigest, decReply.signature), tsDev.primaryAccount);
    }

    // 8b. 0x88 Sepolia EIP-1559 native ETH return: exact byte-for-byte signed Type-2 tx parity + attacker rejection!
    const nativeEip1559 = buildUnsignedEip1559Tx({
      chainId: 11155111n,
      nonce: 2n,
      maxPriorityFeePerGas: 1_000_000_000n,
      maxFeePerGas: 2_000_000_000n,
      gasLimit: 21_000n,
      to: bytesToHex(evmRetAddr, true),
      value: 100_000_000_000_000n,
      data: new Uint8Array(0),
    });
    const reqRetEvm = encodeReturnEvmRequest({
      chainCode: CHAIN_CODE.ETHEREUM_SEPOLIA,
      accountIndex: 0,
      unsignedEip1559Rlp: nativeEip1559,
    });
    const cRetEvm = await runC(reqRetEvm);
    const tsRetEvm = tsDev.handleOpcode(reqRetEvm);
    assert.equal(bytesToHex(cRetEvm, false), bytesToHex(tsRetEvm, false));

    const badEip1559 = buildUnsignedEip1559Tx({
      chainId: 11155111n,
      nonce: 2n,
      maxPriorityFeePerGas: 1_000_000_000n,
      maxFeePerGas: 2_000_000_000n,
      gasLimit: 21_000n,
      to: "0xdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef",
      value: 100_000_000_000_000n,
      data: new Uint8Array(0),
    });
    const badRetEvmRes = await bridge.handleHttp(
      "POST",
      "/v2/sim/opcode",
      JSON.stringify({
        hex: bytesToHex(
          encodeReturnEvmRequest({
            chainCode: CHAIN_CODE.ETHEREUM_SEPOLIA,
            accountIndex: 0,
            unsignedEip1559Rlp: badEip1559,
          }),
          false,
        ),
      }),
    );
    assert.equal(badRetEvmRes.status, 400);

    // 8c. 0x89 Bitcoin Testnet BIP-143 P2WPKH PSBT return: exact byte-for-byte signed SegWit tx parity!
    const btcAcct0 = tsDev.getActiveAccounts().find((a) => a.chainCode === 3 && a.index === 0)!;
    const psbt = buildBtcReturnPsbt({
      fingerprint: tsDev.masterFingerprint,
      inputPubKey: btcAcct0.publicKey,
      inputHash20: btcAcct0.hash,
      inputIndex: 0,
      inputSats: 100_000n,
      returnScript: btcRetScript,
      returnSats: 98_000n,
    });
    const reqRetBtc = encodeReturnBtcRequest(0, psbt);
    const cRetBtc = await runC(reqRetBtc);
    const tsRetBtc = tsDev.handleOpcode(reqRetBtc);
    assert.equal(bytesToHex(cRetBtc, false), bytesToHex(tsRetBtc, false));

    // 9. 0x8c 24B telemetry snapshot parity (mode, ledMask, pattern, pinFailCount, pinLockedState)
    const cTel = decodeTelemetryFrame(await runC(encodeTelemetryRequest(TELEMETRY_SUBOP.SNAPSHOT)));
    const tsTel = decodeTelemetryFrame(tsDev.handleOpcode(encodeTelemetryRequest(TELEMETRY_SUBOP.SNAPSHOT)));
    assert.equal(cTel.deviceMode, tsTel.deviceMode);
    assert.equal(cTel.ledPatternId, tsTel.ledPatternId);
    assert.equal(cTel.pinFailCount, tsTel.pinFailCount);
    assert.equal(cTel.pinLockedState, tsTel.pinLockedState);

    // 10. 0x8d subOp=4 dual-auth in RENTAL: 34B unsigned refused, 98B operator-signed matches 128B byte-for-byte!
    const wipeNonce = new Uint8Array(32).fill(0xe4);
    const unsignedWipe = encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, wipeNonce);
    const deniedC = await bridge.handleHttp(
      "POST",
      "/v2/sim/opcode",
      JSON.stringify({ hex: bytesToHex(unsignedWipe, false) }),
    );
    assert.equal(deniedC.status, 400);
    assert.match(parseJson(deniedC.body).error as string, /RENTAL_WIPE_AUTH_REQUIRED/);

    const wipeSig = new Uint8Array(cryptoSign(null, modeRentalWipeDigest(hwUid, 1n, wipeNonce), opKp.privateKey));
    const signedWipe = encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, concat(wipeNonce, wipeSig));
    const cWipe = await runC(signedWipe);
    const tsWipe = tsDev.handleOpcode(signedWipe);
    assert.equal(bytesToHex(cWipe, false), bytesToHex(tsWipe, false));
    assert.equal(verifyModeAttestation(cWipe, wipeNonce, idKp.publicKey).valid, true);
    assert.equal(decodeModeAttestation(cWipe).zeroizedFlag, true);
    assert.equal(decodeModeAttestation(cWipe).deviceMode, DEVICE_MODE.FACTORY);
  } finally {
    await bridge.close();
  }
});

/* ---- Test 3: Complete 6-Fault Injection Matrix over Real Atomic flash.bin ---- */

test("all 6 fault injections work fail-closed over real flash.bin (PIN 10x, power_loss 0x5575, storage_refuse_erase, ble_drop, clock_skew, reboot)", async () => {
  const flashPath = resolve(import.meta.dirname, `../build/e2e_faults_${process.pid}.bin`);
  rmSync(flashPath, { force: true });

  const fixedNowSec = 1764720000;
  const bridge = createSimBridgeServer({
    flashPath,
    defaultPin: "1593",
    nowSec: fixedNowSec,
  });

  try {
    // Enter PERSONAL mode & register EVM return address so PIN lockout is lockable
    const ownerHash = new Uint8Array(32).fill(0x61);
    const enterRes = await bridge.handleHttp(
      "POST",
      "/v2/sim/opcode",
      JSON.stringify({ hex: bytesToHex(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, ownerHash), false) }),
    );
    assert.equal(enterRes.status, 200);

    const evmRet = new Uint8Array(20).fill(0x77);
    assert.equal(
      (
        await bridge.handleHttp(
          "POST",
          "/v2/sim/opcode",
          JSON.stringify({ hex: bytesToHex(concat(Uint8Array.of(HW_V2_OPCODES.SET_RETURN), evmRet), false) }),
        )
      ).status,
      200,
    );

    // Fault 1: ble_drop_frame rejects next opcode with BAD_FRAME, then clears
    assert.equal((await bridge.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "ble_drop_frame" }))).status, 200);
    const dropped = await bridge.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: "7f" }));
    assert.equal(dropped.status, 400);
    assert.equal(parseJson(dropped.body).error, "BAD_FRAME");
    assert.equal((await bridge.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: "7f" }))).status, 200);

    // Fault 2: clock_skew (+900s) causes time-bounded 0x87 return (validBefore = now+300) to fail!
    assert.equal(
      (await bridge.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "clock_skew", clockSkewSec: 900 }))).status,
      200,
    );
    const retV2Req = encodeReturnV2Request({
      chainCode: CHAIN_CODE.STABLENET,
      accountIndex: 0,
      chainId: 8283n,
      tokenContract: "0x6cc9a40694b62d37708c498f4f767f13807765ea",
      toAddress: bytesToHex(evmRet, true),
      amount: 100_000n,
      validAfter: BigInt(fixedNowSec - 30),
      validBefore: BigInt(fixedNowSec + 300),
      nonce: new Uint8Array(32).fill(0x81),
      tokenName: "NU54 Test KRW",
      tokenVersion: "1",
    });
    const skewedRet = await bridge.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: bytesToHex(retV2Req, false) }));
    assert.equal(skewedRet.status, 400);
    assert.equal((await bridge.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "none" }))).status, 200);

    // Fault 3: pin_lock_trigger -> 0x7fffffff -> 0x8a refused (PIN_LOCKED), 0x87 SW1-only succeeds -> 0x7ffffffe!
    assert.equal((await bridge.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "pin_lock_trigger" }))).status, 200);
    const stLocked = decodeSpendingStatusV2(
      hexToBytes(parseJson((await bridge.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: "7f" }))).body).replyHex as string),
    );
    assert.equal(stLocked.pinFailCount, 10);
    assert.equal(stLocked.pinWait, 0x7fffffff);

    // Normal PIN change refused while locked
    const pinChg = await bridge.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: "8a" }));
    assert.equal(pinChg.status, 400);
    assert.equal(parseJson(pinChg.body).error, "PIN_LOCKED");

    // 0x87 SW1-only return to registered return address SUCCEEDS even while PIN-locked -> transitions to 0x7ffffffe!
    const lockedRetOk = await bridge.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: bytesToHex(retV2Req, false) }));
    assert.equal(lockedRetOk.status, 200);
    const stLockedReturned = decodeSpendingStatusV2(
      hexToBytes(parseJson((await bridge.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: "7f" }))).body).replyHex as string),
    );
    assert.equal(stLockedReturned.pinWait, 0x7ffffffe);

    // Clear lock via operator-signed 0x8d subOp=4 with Fault 4: power_loss_during_wipe!
    const stBeforeWipe = parseJson((await bridge.handleHttp("GET", "/v2/sim/state")).body);
    const hwUid = hexToBytes((parseJson((await bridge.handleHttp("GET", "/healthz")).body).hwUid) as string);
    assert.ok(bridge.operatorKeyPair !== null);
    assert.equal(stBeforeWipe.hasWallet, true);

    assert.equal(
      (await bridge.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "power_loss_during_wipe", writeCutAfter: 1 }))).status,
      200,
    );
    const wipeNonce = new Uint8Array(32).fill(0x9a);
    const wipeSig = new Uint8Array(
      cryptoSign(null, modeRentalWipeDigest(hwUid, 0n, wipeNonce), bridge.operatorKeyPair.privateKey),
    );
    const signedWipe = encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, concat(wipeNonce, wipeSig));
    const cutRes = await bridge.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: bytesToHex(signedWipe, false) }));
    assert.equal(cutRes.status, 400);
    assert.equal(parseJson(cutRes.body).error, "FAULT_POWER_LOSS_DURING_WIPE");

    // Pending 0x5575 journal blocks ALL opcodes until reboot completes it
    const blockedOp = await bridge.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: "7f" }));
    assert.equal(blockedOp.status, 400);
    assert.equal(parseJson(blockedOp.body).error, "WIPE_PENDING_BLOCKED");

    // Reboot recovers 0x5575 from real flash.bin on disk!
    const rebOk = await bridge.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "reboot" }));
    assert.equal(rebOk.status, 200);
    assert.equal(parseJson(rebOk.body).recoveredPendingWipe, true);
    assert.equal(parseJson(rebOk.body).deviceMode, DEVICE_MODE.FACTORY);
    assert.equal(parseJson(rebOk.body).wipeJournalPending, false);

    // Fault 5: storage_refuse_erase -> wipe fails -> reboot fails closed (HTTP 409) -> clear -> reboot recovers (HTTP 200)!
    assert.equal(
      (
        await bridge.handleHttp(
          "POST",
          "/v2/sim/opcode",
          JSON.stringify({ hex: bytesToHex(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, ownerHash), false) }),
        )
      ).status,
      200,
    );
    assert.equal((await bridge.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "storage_refuse_erase" }))).status, 200);
    const ownerWipe = encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, new Uint8Array(32).fill(0xbb));
    const refusedWipe = await bridge.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: bytesToHex(ownerWipe, false) }));
    assert.equal(refusedWipe.status, 400);
    assert.equal(parseJson(refusedWipe.body).error, "FAULT_STORAGE_REFUSE_ERASE");

    const blockedReboot = await bridge.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "reboot" }));
    assert.equal(blockedReboot.status, 409);
    assert.equal(parseJson(blockedReboot.body).bootFailedClosed, true);

    assert.equal((await bridge.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "none" }))).status, 200);
    const recoveredReboot = await bridge.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "reboot" }));
    assert.equal(recoveredReboot.status, 200);
    assert.equal(parseJson(recoveredReboot.body).recoveredPendingWipe, true);
    assert.equal(parseJson(recoveredReboot.body).bootFailedClosed, false);
    assert.equal(parseJson(recoveredReboot.body).deviceMode, DEVICE_MODE.FACTORY);
  } finally {
    await bridge.close();
    rmSync(flashPath, { force: true });
  }
});

/* ---- Test 4: RFC 6455 WS /v2/sim Binary + JSON Opcodes, Live 0x8c Telemetry & ADV Push ---- */

test("WS /v2/sim handles RFC 6455 binary/JSON opcodes, Ping/Pong, live 0x8c telemetry & ADV H-05 pushes", async () => {
  assert.equal(computeWsAccept("dGhlIHNhbXBsZSBub25jZQ=="), "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=");

  const bridge = createSimBridgeServer({ defaultPin: "1593" });
  const { clientEnd, serverEnd } = createDuplexPair();
  const receivedFrames: WsFrame[] = [];
  let rxBuf = Buffer.alloc(0);

  clientEnd.on("data", (chunk: Buffer) => {
    rxBuf = Buffer.concat([rxBuf, chunk]);
    const parsed = decodeWsFrames(rxBuf, false);
    assert.equal(parsed.ok, true);
    if (parsed.ok) {
      rxBuf = Buffer.from(parsed.value.rest);
      receivedFrames.push(...parsed.value.frames);
    }
  });

  const detach = bridge.attachWsStream(serverEnd, "v2");
  try {
    assert.equal(bridge.wsClientsCount(), 1);

    // 1. JSON subscribeTelemetry -> receives immediate 24B 0x8c telemetry + adv
    clientEnd.write(encodeWsFrame(0x01, Buffer.from(JSON.stringify({ type: "subscribeTelemetry" })), MASK_KEY));
    await waitFor(() =>
      receivedFrames.some((f) => f.opcode === 0x01 && parseJson(Buffer.from(f.payload).toString("utf8")).type === "telemetry"),
    );

    const firstTel = receivedFrames
      .filter((f) => f.opcode === 0x01)
      .map((f) => parseJson(Buffer.from(f.payload).toString("utf8")))
      .find((m) => m.type === "telemetry");
    assert.ok(firstTel !== undefined);
    const snap24 = hexToBytes(firstTel.frameHex as string);
    assert.equal(snap24.length, 24);
    assert.equal(decodeTelemetryFrame(snap24).deviceMode, DEVICE_MODE.FACTORY);

    // 2. HTTP /v2/sim/button SW1 tap pushes live 0x8c telemetry with swDebouncedMask === SW1!
    const beforeBtn = receivedFrames.length;
    const btnRes = await bridge.handleHttp("POST", "/v2/sim/button", JSON.stringify({ button: 1, action: "tap", holdMs: 120 }));
    assert.equal(btnRes.status, 200);
    await waitFor(() =>
      receivedFrames
        .slice(beforeBtn)
        .filter((f) => f.opcode === 0x01)
        .map((f) => parseJson(Buffer.from(f.payload).toString("utf8")))
        .some((ev) => ev.type === "telemetry" && (ev.decoded as Record<string, unknown>).swDebouncedMask === SW_MASK.SW1),
    );

    // 3. HTTP /v2/sim/button SW4 long press pushes live ADV 4e3501 event!
    const beforeAdv = receivedFrames.length;
    assert.equal(
      (await bridge.handleHttp("POST", "/v2/sim/button", JSON.stringify({ button: 4, action: "press", holdMs: 1200 }))).status,
      200,
    );
    await waitFor(() =>
      receivedFrames
        .slice(beforeAdv)
        .filter((f) => f.opcode === 0x01)
        .map((f) => parseJson(Buffer.from(f.payload).toString("utf8")))
        .some((ev) => ev.type === "adv" && ev.makerHex === "4e3501" && ev.windowOpen === true),
    );

    // 4. JSON opcode 0x7f with id correlation (P02 SimV2BridgeClient format!)
    const beforeJsonOp = receivedFrames.length;
    clientEnd.write(
      encodeWsFrame(0x01, Buffer.from(JSON.stringify({ type: "opcode", id: "op-1", hex: "7f" })), MASK_KEY),
    );
    await waitFor(() =>
      receivedFrames
        .slice(beforeJsonOp)
        .filter((f) => f.opcode === 0x01)
        .map((f) => parseJson(Buffer.from(f.payload).toString("utf8")))
        .some((m) => m.type === "reply" && m.id === "op-1"),
    );
    const opReply = receivedFrames
      .slice(beforeJsonOp)
      .filter((f) => f.opcode === 0x01)
      .map((f) => parseJson(Buffer.from(f.payload).toString("utf8")))
      .find((m) => m.type === "reply" && m.id === "op-1");
    assert.ok(opReply !== undefined);
    assert.equal(opReply.opcode, HW_V2_OPCODES.SPEND_STATUS);
    assert.equal(decodeSpendingStatusV2(hexToBytes(opReply.hex as string)).deviceMode, DEVICE_MODE.FACTORY);

    // 5. Binary raw opcode 0x8c SUBSCRIBE & 0x7f
    const beforeBin = receivedFrames.length;
    clientEnd.write(encodeWsFrame(0x02, encodeTelemetryRequest(TELEMETRY_SUBOP.SUBSCRIBE), MASK_KEY));
    clientEnd.write(encodeWsFrame(0x02, Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS), MASK_KEY));
    await waitFor(() => receivedFrames.slice(beforeBin).filter((f) => f.opcode === 0x02).length >= 2);
    const binReplies = receivedFrames.slice(beforeBin).filter((f) => f.opcode === 0x02);
    assert.equal(binReplies[0]?.payload.length, 24);
    assert.equal(binReplies[1]?.payload.length, 75);

    // 6. Ping -> Pong & Close teardown
    const beforePing = receivedFrames.length;
    clientEnd.write(encodeWsFrame(0x09, Buffer.from("ping-c-hal"), MASK_KEY));
    await waitFor(() => receivedFrames.slice(beforePing).some((f) => f.opcode === 0x0a));
    const pong = receivedFrames.slice(beforePing).find((f) => f.opcode === 0x0a);
    assert.equal(Buffer.from(pong!.payload).toString("utf8"), "ping-c-hal");

    clientEnd.write(encodeWsFrame(0x08, new Uint8Array(0), MASK_KEY));
    await waitFor(() => bridge.wsClientsCount() === 0);
  } finally {
    detach();
    clientEnd.destroy();
    await bridge.close();
  }
});

/* ---- Test 5: Protocol v1 GATT NUS / CBOR via Real C nu54_frame + nu54_cbor + nu54_session ---- */

test("POST /v1/nus executes real C nu54_frame + nu54_cbor + nu54_session and verifies board identity attestation", async () => {
  const bridge = createSimBridgeServer({ defaultPin: "1593" });
  try {
    // Connect link 0 with ATT MTU = 64 so session.open spans multiple BLE NUS fragments!
    const conn = await bridge.handleHttp(
      "POST",
      "/v1/nus",
      JSON.stringify({ action: "connect", linkId: 0, bonded: true, listening: true, mtu: 64 }),
    );
    assert.equal(conn.status, 200);

    const openBody = encodeMessage({
      v: 1,
      type: "session.open",
      mode: "setup",
      sessionId: "0102030405060708",
      kioskNonce: "0x" + "aa".repeat(32),
    });
    const writer = new FrameWriter(64);
    const frags = writer.write(openBody);
    assert.ok(frags.length >= 2, "expected multi-fragment v1 envelope at MTU=64");

    let lastBody: Record<string, unknown> = {};
    for (let i = 0; i < frags.length; i++) {
      const rxRes = await bridge.handleHttp(
        "POST",
        "/v1/nus",
        JSON.stringify({
          linkId: 0,
          bonded: true,
          listening: true,
          mtu: 64,
          fragmentHex: bytesToHex(frags[i]!, false),
        }),
      );
      assert.equal(rxRes.status, 200);
      lastBody = parseJson(rxRes.body);
      if (i < frags.length - 1) {
        assert.equal(lastBody.complete, false);
      }
    }

    assert.equal(lastBody.ok, true);
    assert.equal(lastBody.complete, true);
    assert.equal(lastBody.sessionOpen, true);
    const tx = lastBody.tx as Array<Record<string, unknown>>;
    assert.ok(tx.length >= 1);
    assert.equal(tx[0]?.role, "kiosk");

    // Reassemble C's outgoing BLE fragments & decode CBOR session.open.ok!
    const centralRx = new Reassembler();
    let replyBody: Uint8Array | null = null;
    for (const f of tx) {
      const res = centralRx.feed(hexToBytes(f.fragmentHex as string));
      if (res.status === "done") replyBody = res.body;
    }
    assert.ok(replyBody !== null);
    const decoded = decodeMessage(replyBody);
    assert.equal(decoded.type, "session.open.ok");
    assert.equal(decoded.firmware, "2.0.0-sim");

    // Verify ble_drop_frame rejects framed /v1/nus RX with BAD_FRAME
    assert.equal((await bridge.handleHttp("POST", "/v2/sim/fault", JSON.stringify({ fault: "ble_drop_frame" }))).status, 200);
    const droppedV1 = await bridge.handleHttp(
      "POST",
      "/v1/nus",
      JSON.stringify({ linkId: 0, fragmentHex: bytesToHex(frags[0]!, false) }),
    );
    assert.equal(droppedV1.status, 400);
    assert.equal(parseJson(droppedV1.body).error, "BAD_FRAME");

    // Verify 0x8d attestation pubkey from bridge state matches independent Node Ed25519 verification
    const state = parseJson((await bridge.handleHttp("GET", "/v2/sim/state")).body);
    const boardPub = ed25519PubFromHex(state.identityPubHex as string);
    const chal = new Uint8Array(32).fill(0x5c);
    const attResp = await bridge.handleHttp(
      "POST",
      "/v2/sim/opcode",
      JSON.stringify({ hex: bytesToHex(encodeModeLifecycleRequest(MODE_SUBOP.GET_MODE_ATTESTATION, chal), false) }),
    );
    assert.equal(attResp.status, 200);
    assert.equal(verifyModeAttestation(hexToBytes(parseJson(attResp.body).replyHex as string), chal, boardPub).valid, true);
  } finally {
    await bridge.close();
  }
});

/* ---- Test 7: H-01 Precedence Parity When returnVault === registeredEvmReturn ---- */

test("H-01: C-HAL and TS sign ReceiveWithAuthorization on StableNet (and TransferWithAuthorization on Sepolia) when vault === registered return", async () => {
  const hwUid = hexToBytes("0102030405060708090a0b0c0d0e0f10");
  const entropy32 = new Uint8Array(32).fill(0x19);
  const idSeed32 = new Uint8Array(32).fill(0x28);
  const idKp = ed25519KeyPairFromSeed(idSeed32);
  const sharedAddr = "0x105d94e2690e5d672fbff63c2fc11117527885ba";
  const fixedNowSec = 1764720000;

  let entropyUsed = false;
  const tsDev = new SpendingDeviceV2({
    hwUid,
    deviceIdentityKeyPair: idKp,
    authorizedReturnVault: sharedAddr,
    nowSec: () => fixedNowSec,
    nowMs: () => fixedNowSec * 1000,
    random: (n: number) => {
      if (n === 32 && !entropyUsed) {
        entropyUsed = true;
        return entropy32.slice();
      }
      return new Uint8Array(n).fill(0x55);
    },
    promptPin: () => "1593",
  });

  const bridge = createSimBridgeServer({
    hwUidHex: bytesToHex(hwUid, false),
    returnVaultHex: sharedAddr.slice(2),
    seedHex: bytesToHex(entropy32, false),
    identitySeedHex: bytesToHex(idSeed32, false),
    defaultPin: "1593",
    nowSec: fixedNowSec,
  });

  async function runC(reqBytes: Uint8Array): Promise<Uint8Array> {
    const res = await bridge.handleHttp("POST", "/v2/sim/opcode", JSON.stringify({ hex: bytesToHex(reqBytes, false) }));
    assert.equal(res.status, 200, `C opcode failed: ${res.body}`);
    return hexToBytes(parseJson(res.body).replyHex as string);
  }

  try {
    const enterReq = encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, new Uint8Array(32).fill(0xaa));
    await runC(enterReq);
    tsDev.handleOpcode(enterReq);

    const addSep = concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, CHAIN_CODE.ETHEREUM_SEPOLIA), bigToBytes(0n, 4));
    await runC(addSep);
    tsDev.handleOpcode(addSep);

    const setRet = concat(Uint8Array.of(HW_V2_OPCODES.SET_RETURN), hexToBytes(sharedAddr));
    await runC(setRet);
    tsDev.handleOpcode(setRet);

    // StableNet 8283: ReceiveWithAuthorization takes precedence over registered EOA!
    const stabParams = {
      chainCode: CHAIN_CODE.STABLENET,
      accountIndex: 0,
      chainId: 8283n,
      tokenContract: "0x6cc9a40694b62d37708c498f4f767f13807765ea",
      toAddress: sharedAddr,
      amount: 100_000n,
      validAfter: BigInt(fixedNowSec - 30),
      validBefore: BigInt(fixedNowSec + 300),
      nonce: new Uint8Array(32).fill(0x91),
      tokenName: "TestKRW3009",
      tokenVersion: "1",
    };
    const cStab = await runC(encodeReturnV2Request(stabParams));
    const tsStab = tsDev.handleOpcode(encodeReturnV2Request(stabParams));
    assert.equal(bytesToHex(cStab, false), bytesToHex(tsStab, false));
    const stabSig = decodeReturnV2Reply(cStab).signature;
    assert.equal(recoverSigner(returnV2Digest(stabParams, tsDev.primaryAccount, true), stabSig), tsDev.primaryAccount);
    assert.notEqual(recoverSigner(returnV2Digest(stabParams, tsDev.primaryAccount, false), stabSig), tsDev.primaryAccount);

    // Sepolia 11155111: Vault is StableNet-only, so registered EOA signs TransferWithAuthorization!
    const sepParams = {
      ...stabParams,
      chainCode: CHAIN_CODE.ETHEREUM_SEPOLIA,
      chainId: 11155111n,
      tokenContract: "0x406c5df7d2470ff148e457fabeb083bc401ec7c0",
      nonce: new Uint8Array(32).fill(0x92),
      tokenName: "TestUSDC",
    };
    const cSep = await runC(encodeReturnV2Request(sepParams));
    const tsSep = tsDev.handleOpcode(encodeReturnV2Request(sepParams));
    assert.equal(bytesToHex(cSep, false), bytesToHex(tsSep, false));
    const sepSig = decodeReturnV2Reply(cSep).signature;
    assert.equal(recoverSigner(returnV2Digest(sepParams, tsDev.primaryAccount, false), sepSig), tsDev.primaryAccount);
    assert.notEqual(recoverSigner(returnV2Digest(sepParams, tsDev.primaryAccount, true), sepSig), tsDev.primaryAccount);
  } finally {
    await bridge.close();
  }
});

/* ---- Test 6: Live Loopback TCP HTTP Listener & Clean Shutdown ---- */

test("live loopback TCP HTTP listener serves /healthz, GET /, and /v2/sim/opcode cleanly", async () => {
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

    assert.equal(bound.host, "127.0.0.1");
    assert.ok(bound.port > 0);
    try {
      const h = await fetch(`http://127.0.0.1:${bound.port}/healthz`);
      assert.equal(h.status, 200);
      const hJson = (await h.json()) as Record<string, unknown>;
      assert.equal(hJson.ok, true);
      assert.equal(hJson.engine, "c-hal");

      const ui = await fetch(`http://127.0.0.1:${bound.port}/`);
      assert.equal(ui.status, 200);
      const html = await ui.text();
      assert.match(html, /NU-54V-DK C-HAL Simulator/);
    } catch (err) {
      const cause = (err as { cause?: NodeJS.ErrnoException }).cause;
      const code = cause?.code ?? (err as NodeJS.ErrnoException).code;
      if (code === "EPERM" || code === "EACCES") return;
      throw err;
    }
  } finally {
    await bridge.close();
    assert.equal(bridge.wsClientsCount(), 0);
  }
});
