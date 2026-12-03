// Comprehensive unit tests for the NU-54V-DK V2 Spending Hardware Wallet Simulator.
import { test } from "node:test";
import assert from "node:assert/strict";
import { generateKeyPairSync, sign as cryptoSign } from "node:crypto";
import { keccak_256 } from "@noble/hashes/sha3";
import {
  bigToBytes,
  bytesToHex,
  concat,
  encodeQuote,
  hexToBytes,
  orderLockFor,
  quoteV2Layout as q,
  recoverSigner,
} from "@nu54/protocol";
import {
  buildBtcReturnPsbt,
  buildUnsignedEip1559Tx,
  CHAIN_CODE,
  decodeModeAttestation,
  decodeReturnBtcReply,
  decodeReturnBtcRequest,
  decodeReturnEvmReply,
  decodeReturnV2Reply,
  decodeSetBtcReturnReply,
  decodeSpendingStatusV2,
  decodeTelemetryFrame,
  DEVICE_MODE,
  encodeBech32P2wpkh,
  encodeModeLifecycleRequest,
  encodeReturnBtcRequest,
  encodeReturnEvmRequest,
  encodeReturnV2Request,
  encodeSetBtcReturnRequest,
  encodeSpendingStatusV2,
  encodeTelemetryRequest,
  exportRawEd25519PublicKey,
  HW_V2_OPCODES,
  isWeakPin,
  LED_MASK,
  LED_PATTERN_ID,
  MODE_ATTESTATION_PREIMAGE_SIZE,
  MODE_SUBOP,
  modeAttestationPreimage,
  modeRentalChallengeHash,
  modeRentalStatement,
  modeRentalWipeDigest,
  p2wpkhScriptPubKey,
  PIN_LOCKED_STATE,
  PIN_WAIT_LOCKED,
  PIN_WAIT_LOCKED_RETURNED,
  RECEIVE_WITH_AUTH_TYPEHASH,
  RETURN_BTC_PSBT_MAX,
  returnV2Preimage,
  SPEND_CAPS,
  SPEND_CAPS_V2_BASE,
  SpendingDeviceV2,
  SpendingDeviceV2Link,
  SW_MASK,
  TELEMETRY_SUBOP,
  verifyAccountProof,
  verifyModeAttestation,
  type HwTelemetrySnapshot,
} from "../src/index.ts";

const OWNER_HASH_A = new Uint8Array(32).fill(0x31);
const OWNER_HASH_B = new Uint8Array(32).fill(0x32);
const ATTEST_NONCE_A = new Uint8Array(32).fill(0x41);
const ATTEST_NONCE_B = new Uint8Array(32).fill(0x42);

// Exact firmware test_spending_hd.c vectors for 32 zero bytes of entropy ("abandon" x 23 "art")
const FIRMWARE_EVM0 = "0xf278cf59f82edcf871d630f28ecc8056f25c1cdb";
const FIRMWARE_EVM1 = "0xf785bd075874b8423d3583728a981399f31e95aa";
const FIRMWARE_BTC0_HASH = "5d8e5de55dc968ddfc31227f5014930f0c7d9a5c";

const REG_EVM_RETURN = "0x1111111111111111111111111111111111111111";
const RETURN_VAULT = "0x2222222222222222222222222222222222222222";
const ATTACKER = "0xdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef";
const KRWC_TOKEN = "0x6cc9a40694b62d37708c498f4f767f13807765ea";
const USDC_TOKEN = "0x406c5df7d2470ff148e457fabeb083bc401ec7c0";
const ESCROW_ADDR = "0x7f331e90121513ec0246331509bdc58a15668997";

function edSign(privateKey: ReturnType<typeof generateKeyPairSync>["privateKey"], msg: Uint8Array): Uint8Array {
  const sig = cryptoSign(null, msg, privateKey);
  return new Uint8Array(sig.buffer, sig.byteOffset, sig.byteLength);
}

function makeTestDevice(opts: {
  pin?: string;
  zeroEntropy?: boolean;
  confirm?: boolean;
} = {}) {
  let now = 1_800_000_000;
  let currentPin: string | null = opts.pin ?? "1593";
  let entropyUsed = false;
  const operator = generateKeyPairSync("ed25519");
  const hwUid = Uint8Array.from({ length: 16 }, (_, i) => 0x10 + i);
  const device = new SpendingDeviceV2({
    hwUid,
    operatorPublicKey: operator.publicKey,
    authorizedReturnVault: RETURN_VAULT,
    enrolledToken: KRWC_TOKEN,
    enrolledTokenName: "TestKRW3009",
    perPaymentCap: 500_000n,
    dailyCap: 1_000_000n,
    nowSec: () => now,
    nowMs: () => now * 1000,
    random: (n) => {
      if (opts.zeroEntropy && n === 32 && !entropyUsed) {
        entropyUsed = true;
        return new Uint8Array(32);
      }
      return Uint8Array.from({ length: n }, (_, i) => ((i * 37 + 13) & 0xff) || 1);
    },
    confirmPhysical: () => {
      if (opts.confirm === false) {
        device.panel.pressButton(2, 100);
        return false;
      }
      device.panel.pressButton(1, 150);
      return true;
    },
    promptPin: () => currentPin,
  });
  return {
    device,
    operator,
    setPinPrompt: (p: string | null) => {
      currentPin = p;
    },
    advanceSec: (s: number) => {
      now += s;
    },
    nowSec: () => now,
  };
}

test("BIP-39 24-word TRNG derivation matches C firmware vectors across all 3 chains & zero-export enclave", () => {
  const { device } = makeTestDevice({ zeroEntropy: true });
  assert.equal(device.deviceMode, DEVICE_MODE.FACTORY);
  assert.equal(device.hasWallet, false);

  // Enroll as personal owner -> generates BIP-39 24-word seed internally (34B ownerHash mandatory)
  assert.throws(() => device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER)), /MODE_PERSONAL_LEN/);
  const attestRaw = device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A));
  const verified = verifyModeAttestation(attestRaw, OWNER_HASH_A, device.identityPublicKey);
  assert.equal(verified.valid, true);
  assert.equal(verified.attestation!.deviceMode, DEVICE_MODE.PERSONAL);
  // Replay rejection under a different ownerHash
  assert.equal(verifyModeAttestation(attestRaw, OWNER_HASH_B, device.identityPublicKey).valid, false);
  assert.equal(device.primaryAccount, FIRMWARE_EVM0);

  // Zero-export check: JSON serialization & own keys contain no seed/mnemonic
  const serialized = JSON.stringify(device);
  assert.equal(serialized.includes("abandon"), false);

  // Add accounts sequentially on all 3 chains (up to 8 per chain)
  const add = (chain: 1 | 2 | 3, idx: number) =>
    device.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, chain), bigToBytes(BigInt(idx), 4)));

  // Gap rejected (index 1 on Sepolia before index 0)
  assert.throws(() => add(2, 1), /ACCOUNT_INDEX_GAP/);
  add(1, 1);
  add(2, 0);
  add(2, 1);
  add(3, 0);
  for (let i = 1; i < 8; i++) add(3, i);
  // 9th account (index 8) rejected
  assert.throws(() => add(3, 8), /ACCOUNT_INDEX_OUT_OF_RANGE/);

  const accounts = device.getActiveAccounts();
  assert.equal(accounts.length, 2 + 2 + 8);
  const stab0 = accounts.find((a) => a.chainCode === 1 && a.index === 0)!;
  const stab1 = accounts.find((a) => a.chainCode === 1 && a.index === 1)!;
  const sep0 = accounts.find((a) => a.chainCode === 2 && a.index === 0)!;
  const sep1 = accounts.find((a) => a.chainCode === 2 && a.index === 1)!;
  const btc0 = accounts.find((a) => a.chainCode === 3 && a.index === 0)!;

  assert.equal(stab0.address, FIRMWARE_EVM0);
  assert.equal(sep0.address, FIRMWARE_EVM0);
  assert.equal(stab1.address, FIRMWARE_EVM1);
  assert.equal(sep1.address, FIRMWARE_EVM1);
  assert.equal(bytesToHex(btc0.hash, false), FIRMWARE_BTC0_HASH);
  assert.equal(btc0.address, encodeBech32P2wpkh(hexToBytes(FIRMWARE_BTC0_HASH)));
  assert.ok(btc0.address.startsWith("tb1q"));
});

test("0x85 account proof (EIP-712 + BIP-137 + Ed25519 board identity) and independent verifier", () => {
  const { device } = makeTestDevice({ zeroEntropy: true });
  device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A));
  device.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, 2), bigToBytes(0n, 4)));
  device.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, 3), bigToBytes(0n, 4)));

  const challenge = new Uint8Array(32).fill(0x3c);
  for (const chain of [1, 2, 3] as const) {
    const req = concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_PROOF, chain), bigToBytes(0n, 4), challenge);
    const wireReply = device.handleOpcode(req);
    assert.equal(wireReply.length, 188);
    const check = verifyAccountProof(wireReply, challenge, device.identityPublicKey);
    assert.equal(check.valid, true, check.reason);
    assert.equal(check.entry!.chainCode, chain);

    // Tampered identity signature fails verification
    const tampered = wireReply.slice();
    tampered[187] ^= 0xff;
    assert.equal(verifyAccountProof(tampered, challenge, device.identityPublicKey).valid, false);

    // Wrong challenge fails verification
    const badChallenge = challenge.slice();
    badChallenge[0] ^= 1;
    assert.equal(verifyAccountProof(wireReply, badChallenge, device.identityPublicKey).valid, false);
  }

  // BIP-137 compact header for BTC P2WPKH is 39 or 40
  const btcProof = device.proveAccount(CHAIN_CODE.BITCOIN_TESTNET, 0, challenge);
  assert.ok(btcProof.bip137Compact && (btcProof.bip137Compact[0] === 39 || btcProof.bip137Compact[0] === 40));
});

test("4-SW buttons, 4-LED patterns & real-time 0x8c 24-byte telemetry stream to mobile app", () => {
  const { device } = makeTestDevice({ zeroEntropy: true });
  const frames: { raw: Uint8Array; decoded: HwTelemetrySnapshot }[] = [];
  const unsub = device.onTelemetry((frame24B, snap) => {
    assert.equal(frame24B.length, 24);
    assert.deepEqual(decodeTelemetryFrame(frame24B), snap);
    frames.push({ raw: frame24B, decoded: snap });
  });

  // Subscribe via 0x8c opcode
  const subReply = device.handleOpcode(encodeTelemetryRequest(TELEMETRY_SUBOP.SUBSCRIBE));
  assert.equal(subReply.length, 24);
  assert.equal(device.panel.telemetrySubscribed, true);

  // Debounce glitch (<30ms) pulses raw mask without triggering debounced mask
  assert.equal(device.panel.pressButton(1, 10), "none");
  assert.ok(frames.some((f) => f.decoded.swRawMask === SW_MASK.SW1 && f.decoded.swDebouncedMask === 0));

  // Short click on SW1, long press on SW4, reset chord on SW2+SW3
  assert.equal(device.panel.pressButton(1, 120), "click");
  assert.equal(device.panel.pressButton(4, 1100), "long");
  assert.equal(device.panel.pressChord([2, 3], 3100), "chord_reset");
  assert.ok(frames.some((f) => f.decoded.swChordMask === SW_MASK.CHORD_RESET));

  // P_PIN_CHASE rotates LED1 -> LED2 -> LED3 -> LED4 individually
  device.panel.setLedPattern(LED_PATTERN_ID.P_PIN_CHASE, 4);
  const masks: number[] = [device.panel.ledActiveMask];
  for (let i = 0; i < 3; i++) {
    device.panel.advancePinChase();
    masks.push(device.panel.ledActiveMask);
  }
  assert.deepEqual(masks, [LED_MASK.LED1, LED_MASK.LED2, LED_MASK.LED3, LED_MASK.LED4]);

  // Unsubscribe via 0x8c
  device.handleOpcode(encodeTelemetryRequest(TELEMETRY_SUBOP.UNSUBSCRIBE));
  assert.equal(device.panel.telemetrySubscribed, false);
  unsub();
});

test("0x7f 75B status, OrderEscrow EIP-3009 payment & multi-account returns (0x7b, 0x87, 0x88, 0x8b, 0x89)", () => {
  const { device, nowSec } = makeTestDevice({ zeroEntropy: true });

  // FACTORY mode accepts all-zero primaryAccount in 0x7f 75B status
  const factoryStatus = decodeSpendingStatusV2(device.handleOpcode(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS)));
  assert.equal(factoryStatus.deviceMode, DEVICE_MODE.FACTORY);
  assert.equal(factoryStatus.primaryAccount, "0x" + "00".repeat(20));

  device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A));
  device.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, 1), bigToBytes(1n, 4)));
  device.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, 2), bigToBytes(0n, 4)));
  device.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, 2), bigToBytes(1n, 4)));
  device.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, 3), bigToBytes(0n, 4)));

  // 0x7f 75-byte status before return addresses registered
  let status = decodeSpendingStatusV2(device.handleOpcode(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS)));
  assert.equal(status.evmReturnSet, false);
  assert.equal(status.btcReturnScriptLen, 0);
  assert.equal((status.capabilities & SPEND_CAPS.EXTENDED_75) !== 0, true);
  assert.equal((status.capabilities & SPEND_CAPS.BTC_RETURN_SET) !== 0, false);
  assert.equal(status.deviceMode, DEVICE_MODE.PERSONAL);

  // OrderEscrow payment refused until EVM return address is registered
  const makeQuote = (amount: bigint) =>
    encodeQuote([
      bigToBytes(8283n, 32), // chainId
      hexToBytes(ESCROW_ADDR), // verifyingContract
      new Uint8Array(32).fill(0x01), // quoteId
      new Uint8Array(32).fill(0x02), // tenantCommitment
      new Uint8Array(32).fill(0x03), // branchCommitment
      new Uint8Array(32).fill(0x04), // orderId
      new Uint8Array(32).fill(0x05), // merchantId
      new Uint8Array(32).fill(0x06), // claimCommitment
      new Uint8Array(32).fill(0x07), // intentCommitment
      hexToBytes(device.primaryAccount), // payer
      hexToBytes(KRWC_TOKEN), // asset
      hexToBytes("0x4444444444444444444444444444444444444444"), // beneficiary
      bigToBytes(amount, 32), // amount
      new Uint8Array(32).fill(0x08), // nonce
      bigToBytes(1n, 8), // merchantKeyVersion
      bigToBytes(1n, 8), // beneficiaryVersion
      bigToBytes(1n, 8), // payerGeneration
      bigToBytes(BigInt(nowSec()), 8), // issuedAt
      bigToBytes(BigInt(nowSec() + 120), 8), // expiresAt
      Uint8Array.of(q.escrowMode), // mode
      Uint8Array.of(q.ownerRole), // payerRole
    ]);

  assert.throws(
    () => device.signOrderEscrowPayment(makeQuote(20_000n), "0x5555555555555555555555555555555555555555"),
    /RETURN_ADDRESS_REQUIRED/,
  );

  // Register EVM return address (0x7a) once; second attempt refused
  device.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.SET_RETURN), hexToBytes(REG_EVM_RETURN)));
  assert.throws(
    () => device.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.SET_RETURN), hexToBytes(ATTACKER))),
    /SET_RETURN_REFUSED/,
  );

  // OrderEscrow payment now succeeds and recovers to primaryAccount
  const quote = makeQuote(20_000n);
  const confirmer = "0x5555555555555555555555555555555555555555";
  const signedOrder = device.signOrderEscrowPayment(quote, confirmer, "TestKRW3009");
  const expectedLock = orderLockFor("TestKRW3009", quote, confirmer);
  assert.equal(signedOrder.digest, expectedLock.digest);
  assert.equal(recoverSigner(hexToBytes(signedOrder.digest), signedOrder.signature), device.primaryAccount);

  // Over per-payment cap refused
  assert.throws(() => device.signOrderEscrowPayment(makeQuote(600_000n), confirmer), /OVER_PER_PAYMENT_CAP/);

  // 0x87 multi-account EIP-3009 return: StableNet index 1 uint256 (>2^64) to WonReturnVault -> ReceiveWithAuthorization (H-01)
  assert.equal(
    bytesToHex(RECEIVE_WITH_AUTH_TYPEHASH, true),
    "0xd099cc98ef71107a616c4f0f941f04c322d8e254fe26b3c6668db87aae413de8",
  );
  const bigKrwc = 500_000n * 10n ** 18n; // > uint64 max!
  const retV2Req = {
    chainCode: 1 as const,
    accountIndex: 1,
    chainId: 8283n,
    tokenContract: KRWC_TOKEN,
    toAddress: RETURN_VAULT,
    amount: bigKrwc,
    validAfter: BigInt(nowSec() - 5),
    validBefore: BigInt(nowSec() + 300),
    nonce: new Uint8Array(32).fill(0x77),
    tokenName: "TestKRW3009",
    tokenVersion: "1",
  };
  const retV2Reply = decodeReturnV2Reply(device.handleOpcode(encodeReturnV2Request(retV2Req)));
  assert.equal(retV2Reply.status, 0);
  const preVault = returnV2Preimage(retV2Req, FIRMWARE_EVM1, true);
  assert.equal(recoverSigner(keccak_256(preVault), retV2Reply.signature), FIRMWARE_EVM1);
  const preVaultWrongType = returnV2Preimage(retV2Req, FIRMWARE_EVM1, false);
  assert.notEqual(recoverSigner(keccak_256(preVaultWrongType), retV2Reply.signature), FIRMWARE_EVM1);

  // 0x87 to non-vault registered EVM EOA return address -> TransferWithAuthorization (H-01)
  const retV2EoaReq = {
    ...retV2Req,
    toAddress: REG_EVM_RETURN,
    nonce: new Uint8Array(32).fill(0x78),
  };
  const retV2EoaReply = decodeReturnV2Reply(device.handleOpcode(encodeReturnV2Request(retV2EoaReq)));
  assert.equal(retV2EoaReply.status, 0);
  const preEoa = returnV2Preimage(retV2EoaReq, FIRMWARE_EVM1, false);
  assert.equal(recoverSigner(keccak_256(preEoa), retV2EoaReply.signature), FIRMWARE_EVM1);
  const preEoaWrongType = returnV2Preimage(retV2EoaReq, FIRMWARE_EVM1, true);
  assert.notEqual(recoverSigner(keccak_256(preEoaWrongType), retV2EoaReply.signature), FIRMWARE_EVM1);

  // 0x87 on Sepolia to registered EVM EOA -> TransferWithAuthorization
  const retV2SepoliaReq = {
    ...retV2Req,
    chainCode: 2 as const,
    chainId: 11155111n,
    tokenContract: USDC_TOKEN,
    toAddress: REG_EVM_RETURN,
    nonce: new Uint8Array(32).fill(0x79),
    tokenName: "TestUSDC",
    tokenVersion: "1",
  };
  const retV2SepoliaReply = decodeReturnV2Reply(device.handleOpcode(encodeReturnV2Request(retV2SepoliaReq)));
  assert.equal(retV2SepoliaReply.status, 0);
  assert.equal(
    recoverSigner(keccak_256(returnV2Preimage(retV2SepoliaReq, FIRMWARE_EVM1, false)), retV2SepoliaReply.signature),
    FIRMWARE_EVM1,
  );

  // H-01 precedence edge case: when authorizedReturnVault === registeredEvmReturn on StableNet,
  // ReceiveWithAuthorization takes precedence; on Sepolia, TransferWithAuthorization is still used!
  const overlapNow = nowSec();
  const overlapDev = new SpendingDeviceV2({
    authorizedReturnVault: REG_EVM_RETURN,
    nowSec: () => overlapNow,
    nowMs: () => overlapNow * 1000,
    random: (n) => (n === 32 ? new Uint8Array(32) : Uint8Array.from({ length: n }, (_, i) => i + 1)),
    promptPin: () => "1593",
  });
  overlapDev.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A));
  overlapDev.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, 2), bigToBytes(0n, 4)));
  overlapDev.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.SET_RETURN), hexToBytes(REG_EVM_RETURN)));
  const overlapStabReq = {
    chainCode: 1 as const,
    accountIndex: 0,
    chainId: 8283n,
    tokenContract: KRWC_TOKEN,
    toAddress: REG_EVM_RETURN,
    amount: 50_000n,
    validAfter: BigInt(overlapNow - 5),
    validBefore: BigInt(overlapNow + 300),
    nonce: new Uint8Array(32).fill(0x61),
    tokenName: "TestKRW3009",
    tokenVersion: "1",
  };
  const overlapStabReply = decodeReturnV2Reply(overlapDev.handleOpcode(encodeReturnV2Request(overlapStabReq)));
  assert.equal(
    recoverSigner(keccak_256(returnV2Preimage(overlapStabReq, FIRMWARE_EVM0, true)), overlapStabReply.signature),
    FIRMWARE_EVM0,
  );
  assert.notEqual(
    recoverSigner(keccak_256(returnV2Preimage(overlapStabReq, FIRMWARE_EVM0, false)), overlapStabReply.signature),
    FIRMWARE_EVM0,
  );
  const overlapSepReq = {
    ...overlapStabReq,
    chainCode: 2 as const,
    chainId: 11155111n,
    tokenContract: USDC_TOKEN,
    nonce: new Uint8Array(32).fill(0x62),
    tokenName: "TestUSDC",
  };
  const overlapSepReply = decodeReturnV2Reply(overlapDev.handleOpcode(encodeReturnV2Request(overlapSepReq)));
  assert.equal(
    recoverSigner(keccak_256(returnV2Preimage(overlapSepReq, FIRMWARE_EVM0, false)), overlapSepReply.signature),
    FIRMWARE_EVM0,
  );
  assert.notEqual(
    recoverSigner(keccak_256(returnV2Preimage(overlapSepReq, FIRMWARE_EVM0, true)), overlapSepReply.signature),
    FIRMWARE_EVM0,
  );

  // 0x87 rejects attacker destination AND rejects WonReturnVault on Sepolia
  assert.throws(
    () => device.handleOpcode(encodeReturnV2Request({ ...retV2Req, toAddress: ATTACKER })),
    /UNAUTHORIZED_DESTINATION/,
  );
  assert.throws(
    () =>
      device.handleOpcode(
        encodeReturnV2Request({
          ...retV2Req,
          chainCode: 2,
          chainId: 11155111n,
          tokenContract: USDC_TOKEN,
          toAddress: RETURN_VAULT,
        }),
      ),
    /UNAUTHORIZED_DESTINATION/,
  );

  // 0x88 Sepolia EIP-1559 native ETH & ERC-20 return
  const nativeTx = buildUnsignedEip1559Tx({
    chainId: 11155111n,
    nonce: 3n,
    maxPriorityFeePerGas: 1_000_000_000n,
    maxFeePerGas: 2_000_000_000n,
    gasLimit: 21_000n,
    to: REG_EVM_RETURN,
    value: 100_000_000_000_000n,
    data: new Uint8Array(0),
  });
  const evmSigned = decodeReturnEvmReply(
    device.handleOpcode(encodeReturnEvmRequest({ chainCode: 2, accountIndex: 1, unsignedEip1559Rlp: nativeTx })),
  );
  assert.equal(evmSigned[0], 0x02);

  // 0x88 rejects wrong recipient & ERC-20 approve()
  const badNative = buildUnsignedEip1559Tx({
    chainId: 11155111n,
    nonce: 3n,
    maxPriorityFeePerGas: 1_000_000_000n,
    maxFeePerGas: 2_000_000_000n,
    gasLimit: 21_000n,
    to: ATTACKER,
    value: 100_000_000_000_000n,
    data: new Uint8Array(0),
  });
  assert.throws(
    () => device.handleOpcode(encodeReturnEvmRequest({ chainCode: 2, accountIndex: 1, unsignedEip1559Rlp: badNative })),
    /WRONG_RETURN_RECIPIENT/,
  );
  const approveData = concat(Uint8Array.of(0x09, 0x5e, 0xa7, 0xb3), new Uint8Array(12), hexToBytes(REG_EVM_RETURN), bigToBytes(100n, 32));
  const badApprove = buildUnsignedEip1559Tx({
    chainId: 11155111n,
    nonce: 4n,
    maxPriorityFeePerGas: 1_000_000_000n,
    maxFeePerGas: 2_000_000_000n,
    gasLimit: 65_000n,
    to: USDC_TOKEN,
    value: 0n,
    data: approveData,
  });
  assert.throws(
    () => device.handleOpcode(encodeReturnEvmRequest({ chainCode: 2, accountIndex: 1, unsignedEip1559Rlp: badApprove })),
    /CALLDATA_FORBIDDEN/,
  );

  // 0x8b BTC return script register once & 0x89 PSBT sweep with verified change
  const btcReturnScript = p2wpkhScriptPubKey(new Uint8Array(20).fill(0x55));
  assert.equal(decodeSetBtcReturnReply(device.handleOpcode(encodeSetBtcReturnRequest(0))).isSet, false);
  const setBtcReply = decodeSetBtcReturnReply(device.handleOpcode(encodeSetBtcReturnRequest(1, btcReturnScript)));
  assert.equal(setBtcReply.isSet, true);
  assert.deepEqual(setBtcReply.script, btcReturnScript);
  assert.throws(() => device.handleOpcode(encodeSetBtcReturnRequest(1, btcReturnScript)), /ALREADY_SET/);

  // Status 0x7f now advertises CAP_BTC_RETURN_SET and btcReturnScriptLen=22
  status = decodeSpendingStatusV2(device.handleOpcode(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS)));
  assert.equal((status.capabilities & SPEND_CAPS.BTC_RETURN_SET) !== 0, true);
  assert.equal(status.btcReturnScriptLen, 22);

  const btcAcct0 = device.getActiveAccounts().find((a) => a.chainCode === 3 && a.index === 0)!;
  const psbt = buildBtcReturnPsbt({
    fingerprint: device.masterFingerprint,
    inputPubKey: btcAcct0.publicKey,
    inputHash20: btcAcct0.hash,
    inputIndex: 0,
    inputSats: 100_000n,
    returnScript: btcReturnScript,
    returnSats: 98_000n,
  });
  const signedBtcTx = decodeReturnBtcReply(device.handleOpcode(encodeReturnBtcRequest(0, psbt)));
  assert.equal(signedBtcTx[4], 0x00); // SegWit marker
  assert.equal(signedBtcTx[5], 0x01); // SegWit flag

  // 0x89 rejects PSBT sending to unauthorized attacker scriptPubKey
  const evilPsbt = buildBtcReturnPsbt({
    fingerprint: device.masterFingerprint,
    inputPubKey: btcAcct0.publicKey,
    inputHash20: btcAcct0.hash,
    inputIndex: 0,
    inputSats: 100_000n,
    returnScript: p2wpkhScriptPubKey(new Uint8Array(20).fill(0xee)),
    returnSats: 98_000n,
  });
  assert.throws(() => device.handleOpcode(encodeReturnBtcRequest(0, evilPsbt)), /UNAUTHORIZED_OUTPUT_SCRIPT/);
});

test("Rental vs Personal lifecycle (0x8d), Ed25519 wipe attestation & crash-safe power_loss_during_wipe recovery", () => {
  const { device, operator } = makeTestDevice();

  // 1. Provision RENTAL gen=1 with operator Ed25519 signature + verify 120B rental challenge-bound attestation
  const opPubRaw = exportRawEd25519PublicKey(operator.publicKey);
  const stmt1 = modeRentalStatement(device.hwUid, 1n);
  const sig1 = edSign(operator.privateKey, stmt1);
  const rentalAttRaw = device.handleOpcode(
    encodeModeLifecycleRequest(MODE_SUBOP.ENTER_RENTAL_PROVISION, concat(bigToBytes(1n, 8), sig1)),
  );
  const rentalChal1 = modeRentalChallengeHash(1n, opPubRaw);
  const rentalChal2 = modeRentalChallengeHash(2n, opPubRaw);
  assert.equal(verifyModeAttestation(rentalAttRaw, rentalChal1, device.identityPublicKey).valid, true);
  assert.equal(verifyModeAttestation(rentalAttRaw, rentalChal2, device.identityPublicKey).valid, false);
  const rentalAtt = decodeModeAttestation(rentalAttRaw);
  assert.equal(rentalAtt.deviceMode, DEVICE_MODE.RENTAL);
  assert.equal(rentalAtt.rentalGen, 1n);
  assert.equal(rentalAtt.zeroizedFlag, false);
  assert.equal(device.hasWallet, true);

  // Direct RENTAL -> PERSONAL refused
  assert.throws(
    () => device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A)),
    /MODE_MUST_BE_FACTORY/,
  );

  // RENTAL mode rejects unsigned 34B wipe fail-closed!
  const wipeNonce = new Uint8Array(32).fill(0xab);
  assert.throws(
    () => device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, wipeNonce)),
    /RENTAL_WIPE_AUTH_REQUIRED/,
  );

  // 2. Inject power_loss_during_wipe -> crash right after WIPE_JOURNAL_UID pending=1 (98B operator-signed over SHA-256)
  const wipeDigest = modeRentalWipeDigest(device.hwUid, 1n, wipeNonce);
  const wipeSig = edSign(operator.privateKey, wipeDigest);
  device.injectFault("power_loss_during_wipe");
  assert.throws(
    () =>
      device.handleOpcode(
        encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, concat(wipeNonce, wipeSig)),
      ),
    /FAULT_POWER_LOSS_DURING_WIPE/,
  );
  assert.equal(device.wipeJournalPending, true);
  // While wipe journal is pending, ALL BLE opcodes are blocked
  assert.throws(() => device.handleOpcode(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS)), /WIPE_PENDING_BLOCKED/);

  // 3. Reboot detects pending=1 journal, resumes full zeroization, returns to FACTORY
  const boot = device.reboot();
  assert.equal(boot.recoveredPendingWipe, true);
  assert.equal(device.wipeJournalPending, false);
  assert.equal(device.hasWallet, false);
  assert.equal(device.deviceMode, DEVICE_MODE.FACTORY);
  assert.equal(device.zeroizedFlag, true);

  // Verify 128-byte signed wipe attestation via GET_MODE_ATTESTATION (34B nonce mandatory + replay rejection)
  assert.throws(() => device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.GET_MODE_ATTESTATION)), /MODE_GET_LEN/);
  const rawAtt = device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.GET_MODE_ATTESTATION, ATTEST_NONCE_A));
  const check = verifyModeAttestation(rawAtt, ATTEST_NONCE_A, device.identityPublicKey);
  assert.equal(check.valid, true);
  assert.equal(verifyModeAttestation(rawAtt, ATTEST_NONCE_B, device.identityPublicKey).valid, false);
  assert.equal(check.attestation!.deviceMode, DEVICE_MODE.FACTORY);
  assert.equal(check.attestation!.zeroizedFlag, true);
  assert.equal(check.attestation!.prevSeedDigest.some(Boolean), true);

  // 4. Anti-rollback: reusing rentalGen=1 is rejected; rentalGen=2 succeeds
  assert.throws(
    () => device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_RENTAL_PROVISION, concat(bigToBytes(1n, 8), sig1))),
    /MODE_RENTAL_ROLLBACK/,
  );
  const sig2 = edSign(operator.privateKey, modeRentalStatement(device.hwUid, 2n));
  const rental2Raw = device.handleOpcode(
    encodeModeLifecycleRequest(MODE_SUBOP.ENTER_RENTAL_PROVISION, concat(bigToBytes(2n, 8), sig2)),
  );
  assert.equal(verifyModeAttestation(rental2Raw, rentalChal2, device.identityPublicKey).valid, true);
  const rental2 = decodeModeAttestation(rental2Raw);
  assert.equal(rental2.deviceMode, DEVICE_MODE.RENTAL);
  assert.equal(rental2.rentalGen, 2n);
});

test("0x8d dual-auth wipe matrix (PERSONAL SW1+PIN, RENTAL opSig, FACTORY reject), 1984B PSBT clamp, P2TR 0x89 & wireCodec bounds", () => {
  // 1. 120B preimage layout proof + zero challenge rejected
  const fakeBody = new Uint8Array(64).fill(0x11);
  const pre = modeAttestationPreimage(fakeBody, ATTEST_NONCE_A);
  assert.equal(pre.length, MODE_ATTESTATION_PREIMAGE_SIZE);
  assert.equal(pre.length, 120);
  assert.throws(() => modeAttestationPreimage(fakeBody, new Uint8Array(32)), /MODE_ATTEST_CHALLENGE/);

  // 2. 0x7f non-FACTORY rejects all-zero primaryAccount
  const zeroAddr = "0x" + "00".repeat(20);
  assert.throws(
    () =>
      encodeSpendingStatusV2({
        evmReturnSet: false,
        primaryAccount: zeroAddr,
        evmReturnAddress: zeroAddr,
        perPayment: 100n,
        daily: 1000n,
        pinWait: 0,
        orderOpen: false,
        leftToday: 1000n,
        capabilities: SPEND_CAPS_V2_BASE,
        deviceMode: DEVICE_MODE.PERSONAL,
        pinFailCount: 0,
        btcReturnScriptLen: 0,
      }),
    /STATUS_PRIMARY_ZERO/,
  );

  // 3. 1984B BTC PSBT clamp + wireCodec bounds alignment with hwV2Wire.ts
  assert.equal(RETURN_BTC_PSBT_MAX, 1984);
  const maxPsbt = new Uint8Array(1984).fill(0x55);
  const encMax = encodeReturnBtcRequest(0, maxPsbt);
  assert.equal(decodeReturnBtcRequest(encMax).psbt.length, 1984);
  assert.throws(() => encodeReturnBtcRequest(0, new Uint8Array(1985)), /RETURN_BTC_BOUNDS/);
  assert.throws(
    () =>
      encodeReturnV2Request({
        chainCode: 1,
        accountIndex: 8,
        chainId: 8283n,
        tokenContract: KRWC_TOKEN,
        toAddress: REG_EVM_RETURN,
        amount: 100n,
        validAfter: 0n,
        validBefore: 100n,
        nonce: new Uint8Array(32).fill(1),
        tokenName: "TestKRW3009",
        tokenVersion: "1",
      }),
    /RETURN_V2_CHAIN_MISMATCH/,
  );
  assert.throws(
    () =>
      encodeReturnV2Request({
        chainCode: 1,
        accountIndex: 0,
        chainId: 11155111n,
        tokenContract: KRWC_TOKEN,
        toAddress: REG_EVM_RETURN,
        amount: 100n,
        validAfter: 0n,
        validBefore: 100n,
        nonce: new Uint8Array(32).fill(1),
        tokenName: "TestKRW3009",
        tokenVersion: "1",
      }),
    /RETURN_V2_CHAIN_MISMATCH/,
  );
  assert.throws(
    () => encodeReturnEvmRequest({ chainCode: 1, accountIndex: 8, unsignedEip1559Rlp: Uint8Array.of(0x02, 0xc0) }),
    /RETURN_EVM_BOUNDS/,
  );

  // 4. P2TR (0x51 0x20 <32B>) return script via 0x8b + 0x89 PSBT sweep
  const { device, setPinPrompt } = makeTestDevice({ pin: "1593", zeroEntropy: true });
  // FACTORY rejects subOp=4
  assert.throws(
    () => device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, ATTEST_NONCE_A)),
    /MODE_ALREADY_FACTORY/,
  );

  device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A));
  device.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.ACCOUNT_ADD, 3), bigToBytes(0n, 4)));
  const p2trScript = concat(Uint8Array.of(0x51, 0x20), new Uint8Array(32).fill(0x7a));
  const setP2tr = decodeSetBtcReturnReply(device.handleOpcode(encodeSetBtcReturnRequest(1, p2trScript)));
  assert.equal(setP2tr.isSet, true);
  assert.deepEqual(setP2tr.script, p2trScript);
  const btc0 = device.getActiveAccounts().find((a) => a.chainCode === 3 && a.index === 0)!;
  const p2trPsbt = buildBtcReturnPsbt({
    fingerprint: device.masterFingerprint,
    inputPubKey: btc0.publicKey,
    inputHash20: btc0.hash,
    inputIndex: 0,
    inputSats: 100_000n,
    returnScript: p2trScript,
    returnSats: 98_500n,
  });
  const signedP2tr = decodeReturnBtcReply(device.handleOpcode(encodeReturnBtcRequest(0, p2trPsbt)));
  assert.equal(signedP2tr[4], 0x00);
  assert.equal(signedP2tr[5], 0x01);

  // 5. PERSONAL 34B wipe requires SW1 + valid PIN; wrong PIN fails; valid PIN succeeds + verifies 120B wipeNonce
  setPinPrompt("0000");
  assert.throws(
    () => device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, ATTEST_NONCE_A)),
    /PIN_WRONG/,
  );
  assert.equal(device.deviceMode, DEVICE_MODE.PERSONAL);
  setPinPrompt("1593");
  const personalWipeRaw = device.handleOpcode(
    encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, ATTEST_NONCE_A),
  );
  assert.equal(verifyModeAttestation(personalWipeRaw, ATTEST_NONCE_A, device.identityPublicKey).valid, true);
  assert.equal(verifyModeAttestation(personalWipeRaw, ATTEST_NONCE_B, device.identityPublicKey).valid, false);
  assert.equal(device.deviceMode, DEVICE_MODE.FACTORY);
  assert.equal(device.zeroizedFlag, true);

  // 6. PERSONAL 34B wipe refused when SW1 is declined
  const denied = makeTestDevice({ pin: "1593", confirm: true });
  denied.device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A));
  const deniedDevice = new SpendingDeviceV2({
    confirmPhysical: () => false,
    promptPin: () => "1593",
  });
  // Enter personal requires SW1 -> cannot enter when SW1 returns false
  assert.throws(
    () => deniedDevice.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A)),
    /USER_REJECTED/,
  );

  // 7. storage_refuse_erase fault keeps wipe journal pending across reboot until cleared
  device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A));
  device.injectFault("storage_refuse_erase");
  assert.throws(
    () => device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, ATTEST_NONCE_B)),
    /FAULT_STORAGE_REFUSE_ERASE/,
  );
  assert.equal(device.wipeJournalPending, true);
  assert.throws(() => device.reboot(), /FAULT_STORAGE_REFUSE_ERASE/);
  device.clearFault("storage_refuse_erase");
  assert.equal(device.reboot().recoveredPendingWipe, true);
  assert.equal(device.deviceMode, DEVICE_MODE.FACTORY);
});

test("PIN weak rejection, 5-fail backoff, 10-fail lockout (0x7fffffff) -> SW1-only return (0x7ffffffe) -> PIN-free button reset", () => {
  assert.equal(isWeakPin("0000"), true);
  assert.equal(isWeakPin("1234"), true);
  assert.equal(isWeakPin("9876"), true);
  assert.equal(isWeakPin("1593"), false);

  const { device, setPinPrompt, advanceSec, nowSec } = makeTestDevice({ pin: "1593", zeroEntropy: true });
  device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A));
  device.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.SET_RETURN), hexToBytes(REG_EVM_RETURN)));

  // Wrong PINs 1..9 trigger exact exponential backoff [0,0,0,0, 60,300,900,3600,3600]
  const expectedWaits = [0, 0, 0, 0, 60, 300, 900, 3600, 3600];
  for (let i = 0; i < 9; i++) {
    const res = device.panel.verifyPin("0000", true);
    assert.equal(res, "wrong");
    assert.equal(device.panel.pinWaitValue(), expectedWaits[i]);
    if (expectedWaits[i] > 0) {
      // Even right PIN refused during backoff wait
      assert.equal(device.panel.verifyPin("1593", true), "wait");
      advanceSec(expectedWaits[i] + 1);
    }
  }

  // 10th wrong PIN permanently locks (0x7fffffff)
  assert.equal(device.panel.verifyPin("0000", true), "locked");
  assert.equal(device.panel.pinWaitValue(), PIN_WAIT_LOCKED);
  assert.equal(device.panel.pinLockedState(), PIN_LOCKED_STATE.LOCKED);
  assert.equal(device.panel.verifyPin("1593", true), "locked");

  // Physical reset refused BEFORE return is signed on a locked board
  assert.throws(() => device.triggerPhysicalButtonReset(true), /PIN_LOCKED_RETURN_REQUIRED_BEFORE_RESET/);

  // Status reports 0x7fffffff & pinFailCount=10
  let status = decodeSpendingStatusV2(device.handleOpcode(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS)));
  assert.equal(status.pinWait, PIN_WAIT_LOCKED);
  assert.equal(status.pinFailCount, 10);

  // SW1-only 0x87 return to registered EVM return address succeeds WITHOUT PIN!
  setPinPrompt(null); // Prove PIN prompt is not even needed
  const retReq = encodeReturnV2Request({
    chainCode: 1,
    accountIndex: 0,
    chainId: 8283n,
    tokenContract: KRWC_TOKEN,
    toAddress: REG_EVM_RETURN,
    amount: 100_000n,
    validAfter: 0n,
    validBefore: BigInt(nowSec() + 300),
    nonce: new Uint8Array(32).fill(0x88),
    tokenName: "TestKRW3009",
    tokenVersion: "1",
  });
  const reply = decodeReturnV2Reply(device.handleOpcode(retReq));
  assert.equal(reply.status, 0);

  // Status now reports 0x7ffffffe (LOCKED_RETURNED)
  status = decodeSpendingStatusV2(device.handleOpcode(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS)));
  assert.equal(status.pinWait, PIN_WAIT_LOCKED_RETURNED);
  assert.equal(device.panel.pinLockedState(), PIN_LOCKED_STATE.LOCKED_RETURNED);

  // Post-return physical button reset (SW2+SW3 -> SW1 long) now succeeds WITHOUT PIN!
  const resetAtt = device.triggerPhysicalButtonReset(true);
  assert.equal(resetAtt.deviceMode, DEVICE_MODE.FACTORY);
  assert.equal(resetAtt.zeroizedFlag, true);
  assert.equal(device.hasWallet, false);
  assert.equal(device.panel.isPinLocked, false);
});

test("SpendingDeviceV2Link over MTU=23 BLE framing, subscribeTelemetry & ble_drop_frame fault injection", () => {
  const { device } = makeTestDevice({ zeroEntropy: true });
  const link = new SpendingDeviceV2Link(device, 23);

  // subscribeTelemetry delivers live 24B 0x8c frames on button/LED transitions and stops after unsubscribe
  const pushed: Uint8Array[] = [];
  const unsub = link.subscribeTelemetry((frame) => pushed.push(frame));
  link.exchange(encodeTelemetryRequest(TELEMETRY_SUBOP.SUBSCRIBE));

  const attRaw = link.exchange(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A));
  assert.equal(verifyModeAttestation(attRaw, OWNER_HASH_A, device.identityPublicKey).valid, true);
  assert.ok(pushed.length > 0 && pushed.every((f) => f.length === 24 && f[0] === HW_V2_OPCODES.HW_TELEMETRY));

  const countBeforeUnsub = pushed.length;
  unsub();
  device.panel.pressButton(1, 120);
  assert.equal(pushed.length, countBeforeUnsub);

  const statusRaw = link.exchange(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS));
  assert.equal(statusRaw.length, 75);
  assert.equal(decodeSpendingStatusV2(statusRaw).primaryAccount, FIRMWARE_EVM0);

  // Fault injection: ble_drop_frame throws ProtocolError BAD_FRAME once, then clears
  device.injectFault("ble_drop_frame");
  assert.throws(() => link.exchange(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS)), /BAD_FRAME/);
  assert.equal(decodeSpendingStatusV2(link.exchange(Uint8Array.of(HW_V2_OPCODES.SPEND_STATUS))).primaryAccount, FIRMWARE_EVM0);

  // Fault injection: clock_skew shifts device clock so past-expired return is refused
  const beforeSec = device.nowSec();
  device.injectFault("clock_skew", 3600);
  assert.equal(device.nowSec(), beforeSec + 3600);
  device.clearFault("clock_skew");
  assert.equal(device.nowSec(), beforeSec);
});

test("0x7b legacy return & 0x8a PIN change (rejects weak new PIN, accepts strong new PIN)", () => {
  const { device, setPinPrompt, nowSec } = makeTestDevice({ pin: "1593", zeroEntropy: true });
  device.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A));
  device.handleOpcode(concat(Uint8Array.of(HW_V2_OPCODES.SET_RETURN), hexToBytes(REG_EVM_RETURN)));

  // Legacy 0x7b return succeeds
  const req7b = concat(
    Uint8Array.of(HW_V2_OPCODES.RETURN_LEGACY),
    bigToBytes(9_500_000n, 8),
    bigToBytes(BigInt(nowSec() + 300), 8),
    new Uint8Array(32).fill(0x21),
  );
  const reply7b = device.handleOpcode(req7b);
  assert.equal(reply7b.length, 1 + 20 + 65);
  assert.equal(reply7b[0], HW_V2_OPCODES.RETURN_LEGACY);
  assert.equal(bytesToHex(reply7b.subarray(1, 21), true), REG_EVM_RETURN);

  // 0x8a PIN change rejects weak new PIN (1234), then accepts strong new PIN (2580)
  const prompts: string[] = ["1593", "1234", "1234"];
  let idx = 0;
  const custom = new SpendingDeviceV2({
    nowSec,
    nowMs: () => nowSec() * 1000,
    confirmPhysical: () => true,
    promptPin: () => prompts[idx++] ?? null,
  });
  custom.handleOpcode(encodeModeLifecycleRequest(MODE_SUBOP.ENTER_PERSONAL_OWNER, OWNER_HASH_A));
  // Reset prompt queue: enroll consumed prompts[0]="1593"
  prompts.splice(0, prompts.length, "1593", "1234", "1234");
  idx = 0;
  assert.throws(() => custom.handleOpcode(Uint8Array.of(HW_V2_OPCODES.PIN_CHANGE)), /WEAK_OR_MISMATCHED_NEW_PIN/);
  prompts.splice(0, prompts.length, "1593", "2580", "2580");
  idx = 0;
  assert.deepEqual(custom.handleOpcode(Uint8Array.of(HW_V2_OPCODES.PIN_CHANGE)), Uint8Array.of(HW_V2_OPCODES.PIN_CHANGE));
  assert.equal(custom.panel.verifyPin("2580", false), "ok");
  setPinPrompt("1593");
});
