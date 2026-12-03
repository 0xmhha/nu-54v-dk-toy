import assert from "node:assert/strict";
import {
  buildRedeemWipePayload,
  buildWipeAuthPayload,
  inspectWipeAttestationHex,
  isValidOperatorWipeBundle,
  parseMobileWipeAttestationBundle,
  rentalStateMeta,
} from "../src/rentalReturnLogic.ts";

function makeWipeHex({ opcode = 0x8d, subOp = 0x04, mode = 0x00, zeroized = 0x01, gen = 1n, seedZero = false } = {}) {
  const buf = new Uint8Array(128);
  buf[0] = opcode;
  buf[1] = subOp;
  buf[2] = mode;
  buf[3] = zeroized;
  buf.fill(0xaa, 4, 20); // hwUid
  if (!seedZero) buf.fill(0xbb, 20, 52); // prevSeedDigest
  let g = gen;
  for (let i = 59; i >= 52; i--) {
    buf[i] = Number(g & 0xffn);
    g >>= 8n;
  }
  buf[63] = 3; // fwVersion = 3
  buf.fill(0xcc, 64, 128); // ed25519 sig
  return "0x" + Array.from(buf, (b) => b.toString(16).padStart(2, "0")).join("");
}

// 0x8d 128B wipe attestation inspection
const validHex = makeWipeHex({ gen: 2n });
const ok = inspectWipeAttestationHex(validHex, 2n);
assert.equal(ok.valid, true);
assert.equal(ok.rentalGen, 2n);
assert.equal(ok.fwVersion, 3);

assert.equal(inspectWipeAttestationHex("0x1234", 1n).valid, false);
assert.equal(inspectWipeAttestationHex(makeWipeHex({ opcode: 0x8c }), 1n).valid, false);
assert.equal(inspectWipeAttestationHex(makeWipeHex({ mode: 0x01 }), 1n).valid, false);
assert.equal(inspectWipeAttestationHex(makeWipeHex({ zeroized: 0x00 }), 1n).valid, false);
assert.equal(inspectWipeAttestationHex(makeWipeHex({ seedZero: true }), 1n).valid, false);
assert.equal(inspectWipeAttestationHex(makeWipeHex({ gen: 3n }), 2n).valid, false);

// Rental state badges
assert.equal(rentalStateMeta("closed").tone, "ok");
assert.equal(rentalStateMeta("pending_sweep").tone, "warn");

// Payload builder: zero residual wipe-only
const branchId = "00000000-0000-4000-8000-000000000001";
const deviceId = "00000000-0000-4000-8000-000000000010";
const assignmentId = "00000000-0000-4000-8000-000000000099";
const boardAddr = "0x1111111111111111111111111111111111111111";
const returnEvmAddr = "0x2222222222222222222222222222222222222222";

const wipeNonce = "0x" + "ef".repeat(32);

// Missing or zero wipeNonce rejected fail-closed when wipeAttestationHex is present
const missingNonce = buildRedeemWipePayload({
  branchId,
  deviceId,
  assignmentId,
  generation: "2",
  boardAddr,
  returnEvmAddr,
  residualWonAmount: "0",
  wipeAttestationHex: validHex,
});
assert.ok(missingNonce.error);

const zeroNonce = buildRedeemWipePayload({
  branchId,
  deviceId,
  assignmentId,
  generation: "2",
  boardAddr,
  returnEvmAddr,
  residualWonAmount: "0",
  wipeNonce: "0x" + "00".repeat(32),
  wipeAttestationHex: validHex,
});
assert.ok(zeroNonce.error);

const zeroRes = buildRedeemWipePayload({
  branchId,
  deviceId,
  assignmentId,
  generation: "2",
  boardAddr,
  returnEvmAddr,
  residualWonAmount: "0",
  wipeNonce,
  wipeAttestationHex: validHex,
});
assert.equal(zeroRes.error, undefined);
assert.equal(zeroRes.path, `/v2/operations/rental/${branchId}/${deviceId}/redeem-wipe`);
assert.equal(zeroRes.payload?.generation, 2);
assert.equal(zeroRes.payload?.wipeNonce, wipeNonce);
assert.equal(zeroRes.payload?.wipeAttestationHex, validHex);

// Positive residual requires authNonce and eip3009AuthSig
const missingAuth = buildRedeemWipePayload({
  branchId,
  deviceId,
  assignmentId,
  generation: "2",
  boardAddr,
  returnEvmAddr,
  residualWonAmount: "1400000",
});
assert.ok(missingAuth.error);

const fullReverse = buildRedeemWipePayload({
  branchId,
  deviceId,
  assignmentId,
  generation: "2",
  boardAddr,
  returnEvmAddr,
  residualWonAmount: "1400000",
  authNonce: "0x" + "ab".repeat(32),
  eip3009AuthSig: "0x" + "cd".repeat(65),
  wipeNonce,
  wipeAttestationHex: validHex,
});
assert.equal(fullReverse.error, undefined);
assert.equal(fullReverse.payload?.residualWonAmount, "1400000");
assert.equal(fullReverse.payload?.authNonce, "0x" + "ab".repeat(32));
assert.equal(fullReverse.payload?.eip3009AuthSig, "0x" + "cd".repeat(65));
assert.equal(fullReverse.payload?.wipeNonce, wipeNonce);

// P05-02: empty residualWonAmount omits "residualWonAmount" key from payload (server queries on-chain balance)
const omittedRes = buildRedeemWipePayload({
  branchId,
  deviceId,
  assignmentId,
  generation: "2",
  boardAddr,
  returnEvmAddr,
  residualWonAmount: "",
  wipeNonce,
  wipeAttestationHex: validHex,
});
assert.equal(omittedRes.error, undefined);
assert.equal("residualWonAmount" in (omittedRes.payload ?? {}), false);

// P05-02: empty residualWonAmount + valid 0x87 auth fields attaches 0x87 fields without requiring typed residualWonAmount
const omittedWithAuth = buildRedeemWipePayload({
  branchId,
  deviceId,
  assignmentId,
  generation: "2",
  boardAddr,
  returnEvmAddr,
  residualWonAmount: "",
  authNonce: "0x" + "ab".repeat(32),
  eip3009AuthSig: "0x" + "cd".repeat(65),
  originDepositId: "0x" + "ef".repeat(32),
  validAfter: "0",
  validBefore: "1800000000",
  wipeNonce,
  wipeAttestationHex: validHex,
});
assert.equal(omittedWithAuth.error, undefined);
assert.equal("residualWonAmount" in (omittedWithAuth.payload ?? {}), false);
assert.equal(omittedWithAuth.payload?.authNonce, "0x" + "ab".repeat(32));
assert.equal(omittedWithAuth.payload?.eip3009AuthSig, "0x" + "cd".repeat(65));
assert.equal(omittedWithAuth.payload?.originDepositId, "0x" + "ef".repeat(32));
assert.equal(omittedWithAuth.payload?.validAfter, 0);
assert.equal(omittedWithAuth.payload?.validBefore, 1800000000);

// P05-02: partial authNonce without eip3009AuthSig when residualWonAmount is empty returns validation error
const partialAuth = buildRedeemWipePayload({
  branchId,
  deviceId,
  assignmentId,
  generation: "2",
  boardAddr,
  returnEvmAddr,
  residualWonAmount: "",
  authNonce: "0x" + "ab".repeat(32),
});
assert.ok(partialAuth.error);

// C-03: buildWipeAuthPayload validation and path construction
const hwUidHex = "0x00112233445566778899aabbccddeeff";
const badHwUid = buildWipeAuthPayload({
  branchId,
  deviceId,
  assignmentId,
  generation: "2",
  hwUidHex: "0x" + "00".repeat(16),
});
assert.ok(badHwUid.error);

const validWipeAuth = buildWipeAuthPayload({
  branchId,
  deviceId,
  assignmentId,
  generation: "2",
  hwUidHex,
  boardAddr,
});
assert.equal(validWipeAuth.error, undefined);
assert.equal(validWipeAuth.path, `/v2/operations/rental/${branchId}/${deviceId}/wipe-authorization`);
assert.equal(validWipeAuth.payload?.hwUidHex, hwUidHex);
assert.equal(validWipeAuth.payload?.generation, 2);

// C-03: operator wipe bundle validation & mobile JSON attestation bundle parsing
assert.equal(
  isValidOperatorWipeBundle({
    wipeNonce,
    operatorWipeSigHex: "0x" + "ab".repeat(64),
    expiresAt: "2026-12-04T00:30:00Z",
  }),
  true,
);
assert.equal(
  isValidOperatorWipeBundle({
    wipeNonce: "0x" + "00".repeat(32),
    operatorWipeSigHex: "0x" + "ab".repeat(64),
    expiresAt: "2026-12-04T00:30:00Z",
  }),
  false,
);

const parsedBundle = parseMobileWipeAttestationBundle(
  JSON.stringify({
    assignmentId,
    generation: 2,
    wipeNonce,
    wipeAttestationHex: validHex,
  }),
);
assert.equal(parsedBundle.error, undefined);
assert.equal(parsedBundle.assignmentId, assignmentId);
assert.equal(parsedBundle.generation, "2");
assert.equal(parsedBundle.wipeNonce, wipeNonce);
assert.equal(parsedBundle.wipeAttestationHex, validHex);
assert.ok(parseMobileWipeAttestationBundle("{invalid-json").error);
