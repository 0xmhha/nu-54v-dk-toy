import React from 'react';
import Renderer from 'react-test-renderer';
import {ed25519} from '@noble/curves/ed25519';
import * as DeviceSim from '@nu54/device-sim';
import {
  activeLedsFromMask,
  activeSwitchesFromMask,
  CHAIN_CODE,
  decodeModeAttestation,
  decodeReturnBtcReply,
  decodeReturnBtcRequest,
  decodeReturnEvmReply,
  decodeReturnEvmRequest,
  decodeReturnV2Reply,
  decodeReturnV2Request,
  decodeSetBtcReturnReply,
  decodeSetBtcReturnRequest,
  decodeSpendingStatusV2,
  decodeTelemetryFrame,
  decodeZeroizeFactoryResetRequest,
  describeDeviceMode,
  describeLedPattern,
  describeNextSwAction,
  DEVICE_MODE,
  encodeModeAttestationBody,
  encodeModeLifecycleRequest,
  encodeReturnBtcReply,
  encodeReturnBtcRequest,
  encodeReturnEvmReply,
  encodeReturnEvmRequest,
  encodeReturnV2Reply,
  encodeReturnV2Request,
  encodeSetBtcReturnReply,
  encodeSetBtcReturnRequest,
  encodeSpendingStatusV2,
  encodeTelemetryFrame,
  encodeTelemetryRequest,
  encodeZeroizeFactoryResetRequest,
  HW_V2_OPCODES,
  isValidBtcReturnScript,
  LED_MASK,
  LED_PATTERN_ID,
  MODE_ATTESTATION_PREIMAGE_SIZE,
  MODE_SUBOP,
  modeAttestationPreimage,
  modeRentalChallengeHash,
  modeRentalWipeDigest,
  PIN_LOCKED_STATE,
  PIN_WAIT_LOCKED,
  PIN_WAIT_LOCKED_RETURNED,
  RETURN_BTC_PSBT_MAX,
  SPEND_CAPS,
  SPEND_CAPS_V2_BASE,
  SW_MASK,
  TELEMETRY_SUBOP,
  verifyModeAttestation,
} from '../src/wallet/hwV2Wire.ts';
import {readSpendingStatus} from '../src/wallet/ownerWire.ts';
import {boardReturnCapabilities, boardSignsFrom} from '../src/wallet/seedAccounts.ts';
import {BoardHardwareMirror} from '../src/wallet/BoardHardwareMirror.tsx';

const PRIMARY_ADDR = '0x' + '11'.repeat(20);
const RETURN_ADDR = '0x' + '22'.repeat(20);
const TOKEN_ADDR = '0x' + '33'.repeat(20);
const VAULT_ADDR = '0x' + '44'.repeat(20);

describe('Hardware Wallet V2 Wire Codecs & 4-SW/4-LED Telemetry', () => {
  test('0x7f decodes legacy 71B, 72B (0x01), rejects invalid 72B/73B/74B, and cross-verifies 75B V2 frame with device-sim', () => {
    const legacy71 = encodeSpendingStatusV2(
      {
        evmReturnSet: true,
        primaryAccount: PRIMARY_ADDR,
        evmReturnAddress: RETURN_ADDR,
        perPayment: 10_000_000n,
        daily: 50_000_000n,
        pinWait: 0,
        orderOpen: false,
        leftToday: 48_500_000n,
        capabilities: 0,
        deviceMode: DEVICE_MODE.FACTORY,
        pinFailCount: 0,
        btcReturnScriptLen: 0,
      },
      false,
    );
    expect(legacy71.length).toBe(71);
    const parsed71 = readSpendingStatus(legacy71);
    expect(parsed71).toEqual({
      account: PRIMARY_ADDR,
      returnAddress: RETURN_ADDR,
      perPayment: 10_000_000n,
      daily: 50_000_000n,
      pinWait: 0,
      orderOpen: false,
      leftToday: 48_500_000n,
      sends: false,
    });
    expect('deviceMode' in parsed71).toBe(false);

    const legacy72 = encodeSpendingStatusV2(
      {
        evmReturnSet: true,
        primaryAccount: PRIMARY_ADDR,
        evmReturnAddress: RETURN_ADDR,
        perPayment: 10_000_000n,
        daily: 50_000_000n,
        pinWait: 0,
        orderOpen: false,
        leftToday: 48_500_000n,
        capabilities: SPEND_CAPS.SEND,
        deviceMode: DEVICE_MODE.FACTORY,
        pinFailCount: 0,
        btcReturnScriptLen: 0,
      },
      false,
    );
    expect(legacy72.length).toBe(72);
    expect(legacy72[71]).toBe(1);
    const parsed72 = readSpendingStatus(legacy72);
    expect(parsed72.sends).toBe(true);
    expect('deviceMode' in parsed72).toBe(false);

    // Invalid 72B values & intermediate lengths refused
    for (const bad72 of [0, 2, 0xff]) {
      const b = new Uint8Array(72);
      b.set(legacy71);
      b[71] = bad72;
      expect(() => readSpendingStatus(b)).toThrow('SPENDING_STATUS');
    }
    expect(() => readSpendingStatus(new Uint8Array(73))).toThrow('SPENDING_STATUS');
    expect(() => readSpendingStatus(new Uint8Array(74))).toThrow('SPENDING_STATUS');

    // Cross-verify 75B V2 payload produced directly by @nu54/device-sim
    const sim75 = DeviceSim.encodeSpendingStatusV2(
      {
        evmReturnSet: true,
        primaryAccount: PRIMARY_ADDR,
        evmReturnAddress: RETURN_ADDR,
        perPayment: 20_000_000n,
        daily: 100_000_000n,
        pinWait: 60,
        orderOpen: true,
        leftToday: 80_000_000n,
        capabilities: SPEND_CAPS_V2_BASE | SPEND_CAPS.BTC_RETURN_SET,
        deviceMode: DEVICE_MODE.RENTAL,
        pinFailCount: 5,
        btcReturnScriptLen: 22,
      },
      true,
    );
    expect(sim75.length).toBe(75);
    const decoded = decodeSpendingStatusV2(sim75);
    expect(decoded.deviceMode).toBe(DEVICE_MODE.RENTAL);
    expect(decoded.pinFailCount).toBe(5);
    expect(decoded.btcReturnScriptLen).toBe(22);
    expect((decoded.capabilities & SPEND_CAPS.RETURN_V2) !== 0).toBe(true);

    const viaOwnerWire = readSpendingStatus(sim75);
    expect(viaOwnerWire.sends).toBe(true);
    expect(viaOwnerWire.deviceMode).toBe(DEVICE_MODE.RENTAL);
    expect(viaOwnerWire.pinFailCount).toBe(5);
    expect(viaOwnerWire.btcReturnScriptLen).toBe(22);
    expect(viaOwnerWire.capabilities).toBe(SPEND_CAPS_V2_BASE | SPEND_CAPS.BTC_RETURN_SET);

    // Inconsistent btcReturnScriptLen vs BTC_RETURN_SET bit must be rejected
    const badBtcLen = new Uint8Array(sim75);
    badBtcLen[74] = 0; // cap bit 0x40 set, len = 0
    expect(() => decodeSpendingStatusV2(badBtcLen)).toThrow('SPENDING_STATUS');

    // Invalid pinFailCount > 10 rejected
    const badFails = new Uint8Array(sim75);
    badFails[73] = 11;
    expect(() => decodeSpendingStatusV2(badFails)).toThrow('SPENDING_STATUS');
  });

  test('0x87 multi-account StableNet EIP-3009 return matches device-sim codec byte-for-byte', () => {
    const req = {
      chainCode: CHAIN_CODE.STABLENET,
      accountIndex: 2,
      chainId: 8283n,
      tokenContract: TOKEN_ADDR,
      toAddress: VAULT_ADDR,
      amount: 35_000_000n,
      validAfter: 1_700_000_000n,
      validBefore: 1_700_003_600n,
      nonce: new Uint8Array(32).fill(0x42),
      tokenName: 'NU54 Test KRW',
      tokenVersion: '1',
    };
    const encoded = encodeReturnV2Request(req);
    const simEncoded = DeviceSim.encodeReturnV2Request(req);
    expect(encoded).toEqual(simEncoded);

    const simDecoded = DeviceSim.decodeReturnV2Request(encoded);
    expect(simDecoded).toEqual(decodeReturnV2Request(encoded));
    expect(simDecoded.accountIndex).toBe(2);
    expect(simDecoded.amount).toBe(35_000_000n);

    const sig = new Uint8Array(65).fill(0x66);
    sig[64] = 27;
    const replyBytes = encodeReturnV2Reply(0, sig);
    expect(replyBytes.length).toBe(67);
    expect(decodeReturnV2Reply(replyBytes)).toEqual({status: 0, signature: sig});

    // Reject invalid bounds
    expect(() => encodeReturnV2Request({...req, accountIndex: 8})).toThrow('RETURN_V2_CHAIN_MISMATCH');
    expect(() => encodeReturnV2Request({...req, amount: 0n})).toThrow('RETURN_V2_BOUNDS');
    expect(() => encodeReturnV2Request({...req, chainId: 1n})).toThrow('RETURN_V2_CHAIN_MISMATCH');
    expect(() => decodeReturnV2Reply(new Uint8Array(66))).toThrow('RETURN_V2_REPLY');
  });

  test('0x88 Sepolia EIP-1559 return matches device-sim codec byte-for-byte', () => {
    const rlp = Uint8Array.from([0x02, 0xf8, 0x40, 0x83, 0xaa, 0x36, 0xa7, 0x01, 0x02, 0x03]);
    const req = {
      chainCode: CHAIN_CODE.ETHEREUM_SEPOLIA,
      accountIndex: 1,
      unsignedEip1559Rlp: rlp,
    };
    const encoded = encodeReturnEvmRequest(req);
    expect(encoded).toEqual(DeviceSim.encodeReturnEvmRequest(req));
    expect(decodeReturnEvmRequest(encoded)).toEqual(req);

    const signed = new Uint8Array(120).fill(0xab);
    const reply = encodeReturnEvmReply(signed);
    expect(decodeReturnEvmReply(reply)).toEqual(signed);

    expect(() => encodeReturnEvmRequest({...req, accountIndex: 9})).toThrow('RETURN_EVM_BOUNDS');
    expect(() => encodeReturnEvmRequest({...req, unsignedEip1559Rlp: new Uint8Array(1)})).toThrow('RETURN_EVM_LEN');
  });

  test('0x8b BTC return script register/query & 0x89 BTC PSBT return match device-sim codecs', () => {
    const queryBytes = encodeSetBtcReturnRequest(0);
    expect(queryBytes).toEqual(new Uint8Array([0x8b, 0x00, 0x00]));
    expect(decodeSetBtcReturnRequest(queryBytes)).toEqual({action: 0, script: new Uint8Array(0)});

    // Valid P2WPKH (22B: 0x00 0x14 <20B>) and P2TR (34B: 0x51 0x20 <32B>)
    const p2wpkh = new Uint8Array(22);
    p2wpkh[0] = 0x00;
    p2wpkh[1] = 0x14;
    p2wpkh.fill(0x77, 2);
    expect(isValidBtcReturnScript(p2wpkh)).toBe(true);

    const p2tr = new Uint8Array(34);
    p2tr[0] = 0x51;
    p2tr[1] = 0x20;
    p2tr.fill(0x88, 2);
    expect(isValidBtcReturnScript(p2tr)).toBe(true);

    const setBytes = encodeSetBtcReturnRequest(1, p2wpkh);
    expect(setBytes).toEqual(DeviceSim.encodeSetBtcReturnRequest(1, p2wpkh));
    expect(decodeSetBtcReturnRequest(setBytes)).toEqual({action: 1, script: p2wpkh});

    const replyBytes = encodeSetBtcReturnReply(true, p2tr);
    expect(decodeSetBtcReturnReply(replyBytes)).toEqual({isSet: true, script: p2tr});

    // Reject invalid script lengths (legacy 25B P2PKH rejected)
    expect(() => encodeSetBtcReturnRequest(1, new Uint8Array(25))).toThrow('BTC_RETURN_SCRIPT_INVALID');

    // 0x89 BTC PSBT return
    const psbt = Uint8Array.from([0x70, 0x73, 0x62, 0x74, 0xff, 0x01, 0x02, 0x03]);
    const btcReqBytes = encodeReturnBtcRequest(0, psbt);
    expect(btcReqBytes).toEqual(DeviceSim.encodeReturnBtcRequest(0, psbt));
    expect(decodeReturnBtcRequest(btcReqBytes)).toEqual({chainCode: 3, accountIndex: 0, psbt});

    const signedSegWit = new Uint8Array(190).fill(0x5a);
    const btcReply = encodeReturnBtcReply(signedSegWit);
    expect(decodeReturnBtcReply(btcReply)).toEqual(signedSegWit);

    expect(() => encodeReturnBtcRequest(8, psbt)).toThrow('RETURN_BTC_BOUNDS');
  });

  test('0x8c 24B live 4-SW/4-LED telemetry frame decodes HardwarePanel output accurately', () => {
    expect(encodeTelemetryRequest(TELEMETRY_SUBOP.SUBSCRIBE)).toEqual(new Uint8Array([0x8c, 0x01]));

    let clockMs = 1_000;
    const panel = new DeviceSim.HardwarePanel({nowMs: () => clockMs});
    panel.setDeviceMode(DEVICE_MODE.RENTAL);
    panel.setLedPattern(LED_PATTERN_ID.P_PIN_CHASE, 4);
    clockMs = 12_500;
    panel.setButtonLevel(1, true, 120);

    const frame24 = panel.encodeTelemetry();
    expect(frame24.length).toBe(24);
    const decoded = decodeTelemetryFrame(frame24);
    expect(decoded.deviceMode).toBe(DEVICE_MODE.RENTAL);
    expect(decoded.ledPatternId).toBe(LED_PATTERN_ID.P_PIN_CHASE);
    expect(decoded.swDebouncedMask & SW_MASK.SW1).toBe(SW_MASK.SW1);
    expect(decoded.uptimeMs).toBe(11_500n);

    expect(activeSwitchesFromMask(SW_MASK.SW2 | SW_MASK.SW3)).toEqual(['SW2', 'SW3']);
    expect(activeLedsFromMask(LED_MASK.LED1 | LED_MASK.LED4)).toEqual(['LED1', 'LED4']);
    expect(describeDeviceMode(DEVICE_MODE.RENTAL, 'ko')).toContain('대여');
    expect(describeLedPattern(LED_PATTERN_ID.P_PIN_CHASE, 'ko').text).toContain('PIN');
    expect(describeNextSwAction(decoded, 'ko')).toContain('SW1');

    expect(() => decodeTelemetryFrame(new Uint8Array(23))).toThrow('TELEMETRY_FRAME');
  });

  test('0x8d mode lifecycle & Rental factory wipe attestation round-trips with device-sim', () => {
    const wipeNonce = new Uint8Array(32).fill(0x9e);
    const wipeReq = encodeModeLifecycleRequest(MODE_SUBOP.ZEROIZE_FACTORY_RESET, wipeNonce);
    expect(wipeReq[0]).toBe(HW_V2_OPCODES.MODE_LIFECYCLE);
    expect(wipeReq[1]).toBe(MODE_SUBOP.ZEROIZE_FACTORY_RESET);
    expect(wipeReq.length).toBe(34);

    const hwUid = new Uint8Array(16).fill(0x12);
    const prevSeedDigest = new Uint8Array(32).fill(0x34);
    const sig = new Uint8Array(64).fill(0xcd);
    const body = encodeModeAttestationBody({
      subOp: MODE_SUBOP.ZEROIZE_FACTORY_RESET,
      deviceMode: DEVICE_MODE.FACTORY,
      zeroizedFlag: true,
      hwUid,
      prevSeedDigest,
      rentalGen: 3n,
      fwVersion: 0x020000,
    });
    expect(body).toEqual(
      DeviceSim.encodeModeAttestationBody({
        subOp: MODE_SUBOP.ZEROIZE_FACTORY_RESET,
        deviceMode: DEVICE_MODE.FACTORY,
        zeroizedFlag: true,
        hwUid,
        prevSeedDigest,
        rentalGen: 3n,
        fwVersion: 0x020000,
      }),
    );

    const full128 = new Uint8Array(128);
    full128.set(body, 0);
    full128.set(sig, 64);
    const decoded = decodeModeAttestation(full128);
    expect(decoded.subOp).toBe(MODE_SUBOP.ZEROIZE_FACTORY_RESET);
    expect(decoded.deviceMode).toBe(DEVICE_MODE.FACTORY);
    expect(decoded.zeroizedFlag).toBe(true);
    expect(decoded.rentalGen).toBe(3n);
    expect(decoded.signature).toEqual(sig);
    expect(() => decodeModeAttestation(new Uint8Array(127))).toThrow('MODE_ATTESTATION');
  });

  test('seedAccounts preserves legacy boardSignsFrom defaults and enables V2 capabilities when advertised', () => {
    // Legacy call without capabilities must preserve pre-V2 behavior 100%
    expect([boardSignsFrom(1, 0), boardSignsFrom(1, 1), boardSignsFrom(2, 0), boardSignsFrom(3, 0)]).toEqual([
      true,
      false,
      false,
      false,
    ]);

    // With V2 capability flags
    expect(boardSignsFrom(1, 3, SPEND_CAPS.SEND)).toBe(false);
    expect(boardSignsFrom(1, 3, SPEND_CAPS.RETURN_V2)).toBe(true);
    expect(boardSignsFrom(2, 0, SPEND_CAPS.SEND)).toBe(false);
    expect(boardSignsFrom(2, 0, SPEND_CAPS.RETURN_EVM)).toBe(true);
    expect(boardSignsFrom(3, 1, SPEND_CAPS.RETURN_V2)).toBe(false);
    expect(boardSignsFrom(3, 1, SPEND_CAPS.RETURN_BTC)).toBe(true);

    const caps = boardReturnCapabilities(SPEND_CAPS_V2_BASE | SPEND_CAPS.BTC_RETURN_SET);
    expect(caps.send).toBe(true);
    expect(caps.returnV2).toBe(true);
    expect(caps.returnEvm).toBe(true);
    expect(caps.returnBtc).toBe(true);
    expect(caps.btcReturnSet).toBe(true);
    expect(caps.hwTelemetry).toBe(true);
    expect(caps.modeLifecycle).toBe(true);
    expect(caps.extendedV2).toBe(true);
  });

  test('BoardHardwareMirror renders Rental mode, 4-LEDs, 4-SWs, reset chord, PIN wait, and PIN locked (0x7fffffff / 0x7ffffffe)', async () => {
    const rawLockedFrame = encodeTelemetryFrame({
      deviceMode: DEVICE_MODE.RENTAL,
      swRawMask: SW_MASK.CHORD_RESET,
      swDebouncedMask: SW_MASK.CHORD_RESET,
      swChordMask: SW_MASK.CHORD_RESET,
      lastHoldMs: 3000,
      ledActiveMask: LED_MASK.LED1 | LED_MASK.LED3,
      ledPatternId: LED_PATTERN_ID.P_PIN_LOCKED,
      situationId: 14,
      pinFailCount: 10,
      pinLockedState: PIN_LOCKED_STATE.LOCKED,
      pinWaitRemSec: 0,
      bleEpoch: 2,
      progressPct: 0,
      uptimeMs: 42_000n,
    });

    let tree!: Renderer.ReactTestRenderer;
    await Renderer.act(async () => {
      tree = Renderer.create(
        React.createElement(BoardHardwareMirror, {
          telemetryFrame: rawLockedFrame,
          streaming: true,
        }),
      );
    });
    try {
      const text = JSON.stringify(tree.toJSON());
      expect(text).toContain('대여 모드 (Rental)');
      expect(text).toContain('0x7fffffff');
      expect(text).toContain('SW2+SW3 공장 초기화 코드');
      expect(text).toContain('LED1');
      expect(text).toContain('LED4');
      expect(text).toContain('SW1');
      expect(text).toContain('SW4');
    } finally {
      await Renderer.act(async () => tree.unmount());
    }

    // Fallback from SpendingStatus with PIN_WAIT_LOCKED_RETURNED (0x7ffffffe)
    await Renderer.act(async () => {
      tree = Renderer.create(
        React.createElement(BoardHardwareMirror, {
          spending: {
            account: PRIMARY_ADDR,
            returnAddress: RETURN_ADDR,
            perPayment: 10_000_000n,
            daily: 50_000_000n,
            pinWait: PIN_WAIT_LOCKED_RETURNED,
            orderOpen: false,
            leftToday: 0n,
            sends: true,
            deviceMode: DEVICE_MODE.PERSONAL,
            pinFailCount: 10,
          },
        }),
      );
    });
    try {
      const text = JSON.stringify(tree.toJSON());
      expect(text).toContain('개인 모드 (Personal)');
      expect(text).toContain('0x7ffffffe');
    } finally {
      await Renderer.act(async () => tree.unmount());
    }

    // PIN wait backoff state + PIN_WAIT_LOCKED constant check
    expect(PIN_WAIT_LOCKED).toBe(0x7fffffff);
    expect(PIN_WAIT_LOCKED_RETURNED).toBe(0x7ffffffe);
  });

  test('Design v3.1 hardening: FACTORY zero primaryAccount, RETURN_BTC_PSBT_MAX=1984, 120B v2 preimage & 34B/98B wipe', () => {
    const ZERO_ADDR = '0x' + '00'.repeat(20);
    // 1. All-zero primaryAccount accepted strictly in 75B FACTORY mode (cross-verified with @nu54/device-sim)
    const factory75 = DeviceSim.encodeSpendingStatusV2(
      {
        evmReturnSet: false,
        primaryAccount: ZERO_ADDR,
        evmReturnAddress: ZERO_ADDR,
        perPayment: 0n,
        daily: 0n,
        pinWait: 0,
        orderOpen: false,
        leftToday: 0n,
        capabilities: SPEND_CAPS_V2_BASE,
        deviceMode: DEVICE_MODE.FACTORY,
        pinFailCount: 0,
        btcReturnScriptLen: 0,
      },
      true,
    );
    const decodedFactory = decodeSpendingStatusV2(factory75);
    expect(decodedFactory.deviceMode).toBe(DEVICE_MODE.FACTORY);
    expect(decodedFactory.primaryAccount).toBe(ZERO_ADDR);

    // Non-FACTORY modes MUST reject all-zero primaryAccount
    const personalZero = new Uint8Array(factory75);
    personalZero[72] = DEVICE_MODE.PERSONAL;
    expect(() => decodeSpendingStatusV2(personalZero)).toThrow('SPENDING_STATUS');
    const rentalZero = new Uint8Array(factory75);
    rentalZero[72] = DEVICE_MODE.RENTAL;
    expect(() => decodeSpendingStatusV2(rentalZero)).toThrow('SPENDING_STATUS');

    // 2. RETURN_BTC_PSBT_MAX clamped to 1984 (1984 passes, 1985 rejected)
    expect(RETURN_BTC_PSBT_MAX).toBe(1984);
    expect(encodeReturnBtcRequest(0, new Uint8Array(1984).fill(0xaa)).length).toBe(8 + 1984);
    expect(() => encodeReturnBtcRequest(0, new Uint8Array(1985).fill(0xaa))).toThrow('RETURN_BTC_BOUNDS');

    // 3. Frozen 120B domain + challenge-bound 0x8d preimage matches @nu54/device-sim byte-for-byte
    const hwUid = new Uint8Array(16).fill(0x21);
    const prevSeedDigest = new Uint8Array(32).fill(0x43);
    const challengeHash = new Uint8Array(32).fill(0x7a);
    const body = encodeModeAttestationBody({
      subOp: MODE_SUBOP.ZEROIZE_FACTORY_RESET,
      deviceMode: DEVICE_MODE.FACTORY,
      zeroizedFlag: true,
      hwUid,
      prevSeedDigest,
      rentalGen: 9n,
      fwVersion: 0x030100,
    });
    const preimage = modeAttestationPreimage(body, challengeHash);
    expect(preimage.length).toBe(MODE_ATTESTATION_PREIMAGE_SIZE);
    expect(preimage.length).toBe(120);
    expect(preimage).toEqual(DeviceSim.modeAttestationPreimage(body, challengeHash));

    // Ed25519 verification via verifyModeAttestation passes with matching challengeHash & fails on replay/tamper
    const priv = new Uint8Array(32).fill(0x55);
    const pub = ed25519.getPublicKey(priv);
    const sig = ed25519.sign(preimage, priv);
    const attest128 = new Uint8Array(128);
    attest128.set(body, 0);
    attest128.set(sig, 64);

    expect(verifyModeAttestation(attest128, challengeHash, pub)).toBe(true);
    expect(verifyModeAttestation(decodeModeAttestation(attest128), challengeHash, pub)).toBe(true);
    expect(verifyModeAttestation(attest128, new Uint8Array(32).fill(0x7b), pub)).toBe(false);
    expect(verifyModeAttestation(attest128, new Uint8Array(32), pub)).toBe(false);

    // Rental challenge & wipe digest match device-sim byte-for-byte
    const opPub = new Uint8Array(32).fill(0x61);
    expect(modeRentalChallengeHash(5n, opPub)).toEqual(DeviceSim.modeRentalChallengeHash(5n, opPub));
    expect(modeRentalWipeDigest(hwUid, 5n, challengeHash)).toEqual(
      DeviceSim.modeRentalWipeDigest(hwUid, 5n, challengeHash),
    );

    // 4. Both 34B (PERSONAL) and 98B (RENTAL) ZEROIZE_FACTORY_RESET wire shapes
    const req34 = encodeZeroizeFactoryResetRequest(challengeHash);
    expect(req34.length).toBe(34);
    expect(decodeZeroizeFactoryResetRequest(req34)).toEqual({wipeNonce: challengeHash, hasOpSig: false});

    const opSig = new Uint8Array(64).fill(0xab);
    const req98 = encodeZeroizeFactoryResetRequest(challengeHash, opSig);
    expect(req98.length).toBe(98);
    expect(decodeZeroizeFactoryResetRequest(req98)).toEqual({
      wipeNonce: challengeHash,
      operatorSig: opSig,
      hasOpSig: true,
    });
    expect(() => encodeZeroizeFactoryResetRequest(new Uint8Array(32))).toThrow('MODE_ZEROIZE_NONCE');
  });
});
