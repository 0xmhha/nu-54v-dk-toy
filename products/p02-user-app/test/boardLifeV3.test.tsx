import React from 'react';
import {readFileSync} from 'node:fs';
import {resolve} from 'node:path';
import {TextInput} from 'react-native';
import Renderer from 'react-test-renderer';
import {ed25519} from '@noble/curves/ed25519';
import {addressOfPrivateKey, bytesToHex, hexToBytes, utf8Encode} from '@nu54/protocol';
import {
  BoardLife,
  configureExchangeBaseUrl,
  parseOperatorWipeAuthorization,
  resolveExchangeBaseUrl,
  signEip3009ForwardAuthorization,
  type BoardLifeProps,
  type ExternalForwardSigner,
  type RentalWipeAttestationBundle,
} from '../src/wallet/BoardLife';
import {OperatorWipeAuthError} from '../src/wallet/rentalWipe';
import {
  configureSimV2DevBridge,
  discoverSimV2Board,
  isSimV2Handle,
  SIM_V2_DEVICE_HANDLE,
} from '../src/wallet/boardLink';
import {
  ExchangeClient,
  type ExchangeStatusResponse,
  type ForwardQuoteResponse,
} from '../src/wallet/exchangeClient';
import {
  DEVICE_MODE,
  decodeSpendingStatusV2,
  decodeZeroizeFactoryResetRequest,
  encodeModeAttestationBody,
  encodeReturnBtcRequest,
  encodeSpendingStatusV2,
  encodeTelemetryFrame,
  encodeZeroizeFactoryResetRequest,
  HW_V2_OPCODES,
  LED_MASK,
  LED_PATTERN_ID,
  MODE_ATTESTATION_PREIMAGE_SIZE,
  MODE_SUBOP,
  PIN_LOCKED_STATE,
  RETURN_BTC_PSBT_MAX,
  SW_MASK,
  verifyModeAttestation,
  modeAttestationPreimage,
  type HwTelemetrySnapshot,
  type ModeAttestation,
  type ReturnV2Request,
} from '../src/wallet/hwV2Wire';
import {
  SimV2BridgeClient,
  type SimFetch,
  type SimPinPromptEvent,
  type SimWebSocketLike,
} from '../src/wallet/simV2Bridge';
import type {OwnerSession} from '../src/wallet/ownerSession';
import {defaultReadState} from '../src/wallet/readProfiles';
import type {WalletStorage} from '../src/wallet/profile';
import {generation, now, payer, policy as mockPolicy} from './fixtures/order';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
jest.mock('../src/specs/NativeShopQr.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeSubscriptionAlerts.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({
  __esModule: true,
  default: {
    loadProfile: async () => '',
    loadJournal: async () => '',
    saveJournal: async () => {},
    randomBytes: async (len: number) => Buffer.alloc(len, 0x33).toString('base64'),
    exchange: async () => JSON.stringify({status: 'ok'}),
  },
}));
jest.mock('../src/wallet/evmTransfer.ts', () => ({
  ...jest.requireActual('../src/wallet/evmTransfer.ts'),
  readEvmReceiveBalance: async () => ({amount: '0', block: '1'}),
}));

const DEVICE_FP = 'ab'.repeat(32);
const RETURN_HOME = '0x' + 'cd'.repeat(20);
const DEPOSIT_ID = '0x' + 'aa'.repeat(32);
const TEST_SEPOLIA_KEY = '0x' + '11'.repeat(32);
const TEST_SEPOLIA_PAYER = addressOfPrivateKey(hexToBytes(TEST_SEPOLIA_KEY));
const TEST_WRONG_SEPOLIA_KEY = '0x' + '22'.repeat(32);
const TEST_WIPE_NONCE = '0x' + '9a'.repeat(32);
const TEST_OP_WIPE_SIG = '0x' + '66'.repeat(64);

const baseStorage: WalletStorage = {
  version: 2,
  exercised: true,
  mode: 'personal',
  verified: {boardFingerprint: DEVICE_FP, address: payer, generation: Number(generation), network: '8283'},
  spendingBoard: {device: DEVICE_FP, account: payer, generation: Number(generation), testedAt: now, returnAddress: RETURN_HOME},
  walletRead: {...defaultReadState, endpoints: {stable: 'https://rpc.example'}},
};

function makeTelemetrySnapshot(overrides: Partial<HwTelemetrySnapshot> = {}): HwTelemetrySnapshot {
  return {
    deviceMode: DEVICE_MODE.RENTAL,
    swRawMask: SW_MASK.SW1,
    swDebouncedMask: SW_MASK.SW1,
    swChordMask: 0,
    lastHoldMs: 0,
    ledActiveMask: LED_MASK.LED1,
    ledPatternId: LED_PATTERN_ID.P_BONDED,
    situationId: 1,
    pinFailCount: 0,
    pinLockedState: PIN_LOCKED_STATE.OK,
    pinWaitRemSec: 0,
    bleEpoch: 1,
    progressPct: 0,
    uptimeMs: 12345n,
    ...overrides,
  };
}

function makeTelemetryFrameHex(overrides: Partial<HwTelemetrySnapshot> = {}): string {
  return bytesToHex(encodeTelemetryFrame(makeTelemetrySnapshot(overrides)), false);
}

class FakeSimWebSocket implements SimWebSocketLike {
  readyState = 0; // CONNECTING
  onopen: ((event?: unknown) => void) | null = null;
  onmessage: ((event: {data?: unknown}) => void) | null = null;
  onerror: ((event?: unknown) => void) | null = null;
  onclose: ((event?: unknown) => void) | null = null;
  readonly sent: string[] = [];
  closed = false;

  send(data: string): void {
    this.sent.push(data);
  }

  close(): void {
    this.closed = true;
    this.readyState = 3;
    this.onclose?.();
  }

  open(): void {
    this.readyState = 1;
    this.onopen?.();
  }

  emitJson(payload: unknown): void {
    this.onmessage?.({data: JSON.stringify(payload)});
  }
}

function makeForwardQuote(): ForwardQuoteResponse {
  return {
    depositId: DEPOSIT_ID,
    quote: {
      method: 1,
      usdc: '0x5555555555555555555555555555555555555555',
      payer: RETURN_HOME,
      usdcAmount: '25000000',
      wonChainId: 8283,
      pool: '0x6666666666666666666666666666666666666666',
      won: mockPolicy.asset,
      board: payer,
      wonAmount: '3500000',
      rate: '140000',
      feeWon: '0',
      expiresAt: now + 600,
      payBy: now + 1800,
      number: '1',
    },
    quoterSig: '0x' + 'cc'.repeat(65),
    chargeDepositAddr: '0x7777777777777777777777777777777777777777',
    wonPoolAddr: '0x6666666666666666666666666666666666666666',
    usdcAddr: '0x5555555555555555555555555555555555555555',
    rate: '140000',
    expiresAt: now + 600,
  };
}

function makeBaseBoardLifeProps(overrides: Partial<BoardLifeProps> = {}): BoardLifeProps {
  return {
    screen: 'hw-mirror',
    stored: baseStorage,
    native: undefined,
    hasEnrollment: true,
    found: [{address: 'ble-board-1', name: 'NU54-V2'}],
    busy: false,
    scan: jest.fn(),
    go: jest.fn(),
    orders: jest.fn(),
    work: (run, failure) => {
      run().catch(failure);
    },
    say: jest.fn(),
    withBoard: jest.fn(async (_handle, run) => run({} as OwnerSession)),
    wait: jest.fn(),
    commit: jest.fn(async () => {}),
    copy: jest.fn(),
    seen: jest.fn(),
    fixture: {balance: {units: 0n, latest: 0n, text: '0원'}, open: 0},
    store: {
      branch: 'branch-1',
      asset: mockPolicy.asset,
      token: {name: 'NU54 Test KRW', symbol: 'tKRW', label: 'tKRW', decimals: 2},
    },
    ...overrides,
  };
}

const treeText = (tree: Renderer.ReactTestRenderer | undefined) => JSON.stringify(tree?.toJSON());

function findControl(tree: Renderer.ReactTestRenderer, match: string) {
  return tree.root.findAll(node =>
    (node.props.testID === match || node.props.label === match || node.props.accessibilityLabel === match) &&
    (typeof node.props.run === 'function' || typeof node.props.onPress === 'function'),
  )[0];
}

async function pressControl(tree: Renderer.ReactTestRenderer, match: string) {
  const found = findControl(tree, match);
  if (!found) throw new Error(`Control "${match}" not found in ${treeText(tree)}`);
  await Renderer.act(async () => {
    const fn = (found.props.run ?? found.props.onPress) as () => void | Promise<void>;
    await fn();
  });
}

async function flushMicrotasks(rounds = 10) {
  await Renderer.act(async () => {
    for (let i = 0; i < rounds; i++) {
      await Promise.resolve();
    }
  });
}

beforeEach(() => {
  configureExchangeBaseUrl(undefined);
  configureSimV2DevBridge({enabled: false});
});

afterEach(() => {
  configureExchangeBaseUrl(undefined);
  configureSimV2DevBridge({enabled: false});
  jest.useRealTimers();
  jest.restoreAllMocks();
});

describe('Hardware Wallet V2 Wire, Simulator Bridge & BoardLife V3 Screens (P02)', () => {
  test('hwV2Wire enforces FACTORY zero primaryAccount, 120B v2 attestation preimage, RETURN_BTC_PSBT_MAX=1984 & 34B/98B wipe', () => {
    // 1. FACTORY 75B accepts all-zero primaryAccount; RENTAL/PERSONAL reject all-zero
    const zeroAddr = '0x' + '00'.repeat(20);
    const factoryFrame = encodeSpendingStatusV2({
      evmReturnSet: false,
      primaryAccount: zeroAddr,
      evmReturnAddress: zeroAddr,
      perPayment: 0n,
      daily: 0n,
      pinWait: 0,
      orderOpen: false,
      leftToday: 0n,
      capabilities: 0x0f,
      deviceMode: DEVICE_MODE.FACTORY,
      pinFailCount: 0,
      btcReturnScriptLen: 0,
    });
    expect(factoryFrame.length).toBe(75);
    const decodedFactory = decodeSpendingStatusV2(factoryFrame);
    expect(decodedFactory.deviceMode).toBe(DEVICE_MODE.FACTORY);
    expect(decodedFactory.primaryAccount).toBe(zeroAddr);

    // Mutate mode byte to RENTAL with zero primaryAccount -> MUST throw
    const badRental = new Uint8Array(factoryFrame);
    badRental[72] = DEVICE_MODE.RENTAL;
    expect(() => decodeSpendingStatusV2(badRental)).toThrow();
    const badPersonal = new Uint8Array(factoryFrame);
    badPersonal[72] = DEVICE_MODE.PERSONAL;
    expect(() => decodeSpendingStatusV2(badPersonal)).toThrow();

    // 2. RETURN_BTC_PSBT_MAX === 1984 boundary
    expect(RETURN_BTC_PSBT_MAX).toBe(1984);
    expect(encodeReturnBtcRequest(0, new Uint8Array(1984)).length).toBe(1992);
    expect(() => encodeReturnBtcRequest(0, new Uint8Array(1985))).toThrow();

    // 3. Frozen 120B v2 preimage & Ed25519 verifyModeAttestation
    const deviceSeed = new Uint8Array(32).fill(0x5a);
    const devicePub = ed25519.getPublicKey(deviceSeed);
    const challengeHash = new Uint8Array(32).fill(0x77);
    const body64 = encodeModeAttestationBody({
      subOp: MODE_SUBOP.ZEROIZE_FACTORY_RESET,
      deviceMode: DEVICE_MODE.FACTORY,
      zeroizedFlag: true,
      hwUid: new Uint8Array(16).fill(0x12),
      prevSeedDigest: new Uint8Array(32).fill(0x34),
      rentalGen: 3n,
      fwVersion: 0x020001,
    });
    const preimage = modeAttestationPreimage(body64, challengeHash);
    expect(preimage.length).toBe(MODE_ATTESTATION_PREIMAGE_SIZE);
    expect(preimage.length).toBe(120);
    expect(Array.from(preimage.subarray(0, 19))).toEqual(Array.from(utf8Encode('NU54 mode attest v2')));
    expect(Array.from(preimage.subarray(19, 24))).toEqual([0, 0, 0, 0, 0]);
    expect(Array.from(preimage.subarray(24, 56))).toEqual(Array.from(challengeHash));
    expect(Array.from(preimage.subarray(56, 120))).toEqual(Array.from(body64));

    const sig = ed25519.sign(preimage, deviceSeed);
    const attestation: ModeAttestation = {
      subOp: MODE_SUBOP.ZEROIZE_FACTORY_RESET,
      deviceMode: DEVICE_MODE.FACTORY,
      zeroizedFlag: true,
      hwUid: new Uint8Array(16).fill(0x12),
      prevSeedDigest: new Uint8Array(32).fill(0x34),
      rentalGen: 3n,
      fwVersion: 0x020001,
      signature: sig,
    };
    expect(verifyModeAttestation(attestation, challengeHash, devicePub)).toBe(true);
    // Replay with different challengeHash MUST fail closed
    expect(verifyModeAttestation(attestation, new Uint8Array(32).fill(0x88), devicePub)).toBe(false);

    // 4. 34B (PERSONAL) & 98B (RENTAL) ZEROIZE_FACTORY_RESET encoding/decoding
    const nonce = new Uint8Array(32).fill(0x99);
    const opSig = new Uint8Array(64).fill(0x44);
    const personalReq = encodeZeroizeFactoryResetRequest(nonce);
    expect(personalReq.length).toBe(34);
    expect(decodeZeroizeFactoryResetRequest(personalReq)).toEqual({wipeNonce: nonce, hasOpSig: false});

    const rentalReq = encodeZeroizeFactoryResetRequest(nonce, opSig);
    expect(rentalReq.length).toBe(98);
    expect(decodeZeroizeFactoryResetRequest(rentalReq)).toEqual({wipeNonce: nonce, hasOpSig: true, operatorSig: opSig});
  });

  test('HwMirrorPage subscribes to live telemetry over simBridge, updates 4-SW/4-LED instantly, refreshes, and cleans up on unmount', async () => {
    let telemetryListener: ((snap: HwTelemetrySnapshot) => void) | undefined;
    const unsubscribeMock = jest.fn(() => {
      telemetryListener = undefined;
    });
    const getTelemetryMock = jest.fn<Promise<HwTelemetrySnapshot>, []>().mockResolvedValue(
      makeTelemetrySnapshot({
        swRawMask: SW_MASK.SW2,
        swDebouncedMask: SW_MASK.SW2,
        ledActiveMask: LED_MASK.LED2,
        ledPatternId: LED_PATTERN_ID.P_BONDED,
      }),
    );

    const fakeSimBridge = {
      connect: jest.fn(async () => {}),
      close: jest.fn(),
      subscribeTelemetry: jest.fn((cb: (snap: HwTelemetrySnapshot) => void) => {
        telemetryListener = cb;
        return unsubscribeMock;
      }),
      hardwareTelemetry: getTelemetryMock,
    } as unknown as SimV2BridgeClient;

    const props = makeBaseBoardLifeProps({
      screen: 'hw-mirror',
      found: [{address: SIM_V2_DEVICE_HANDLE, name: 'NU54-V2 Simulator'}],
      simBridge: fakeSimBridge,
    });

    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(<BoardLife {...props} />);
      });
      await flushMicrotasks();

      expect(fakeSimBridge.connect).toHaveBeenCalledTimes(1);
      expect(fakeSimBridge.subscribeTelemetry).toHaveBeenCalledTimes(1);
      // Streaming badge active
      expect(treeText(tree)).toContain('실시간');

      // Push live 0x8c telemetry frame: SW2+SW3 factory reset chord & LED1+LED4 armed!
      await Renderer.act(async () => {
        telemetryListener?.(
          makeTelemetrySnapshot({
            swRawMask: SW_MASK.CHORD_RESET,
            swDebouncedMask: SW_MASK.CHORD_RESET,
            swChordMask: SW_MASK.CHORD_RESET,
            lastHoldMs: 1500,
            ledActiveMask: LED_MASK.LED1 + LED_MASK.LED4,
            ledPatternId: LED_PATTERN_ID.P_RESET_ARMED,
            pinFailCount: 1,
            progressPct: 30,
          }),
        );
      });

      // Reset chord banner & live SW2+SW3 state rendered instantaneously!
      expect(treeText(tree)).toContain('hw-mirror-chord');

      // Manual refresh button calls hardwareTelemetry(SNAPSHOT)
      await pressControl(tree, '하드웨어 상태 새로고침');
      await flushMicrotasks();
      expect(getTelemetryMock).toHaveBeenCalledTimes(1);
    } finally {
      await Renderer.act(async () => { tree?.unmount(); });
    }
    // Unmount cleanly unsubscribes live telemetry stream!
    expect(unsubscribeMock).toHaveBeenCalledTimes(1);
  });

  test('C-01 ChargeSwapLifePage removes Anvil fallback & 0x87 misuse, enforces externalForwardSigner + ecrecover match', async () => {
    // 0. Source code MUST NOT contain hardcoded Anvil private key fallback
    const boardLifeSrc = readFileSync(resolve(__dirname, '../src/wallet/BoardLife.tsx'), 'utf8');
    expect(boardLifeSrc).not.toContain('DEV_ANVIL_TEST_KEY_HEX');
    expect(boardLifeSrc).not.toContain('ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80');

    // 1. Default exchange URL is local opsd (NEVER https://exchange.nu54.local)
    const defaultUrl = resolveExchangeBaseUrl();
    expect(defaultUrl).not.toContain('exchange.nu54.local');
    expect(defaultUrl).toMatch(/^http:\/\/(127\.0\.0\.1|10\.0\.2\.2):8090$/);

    configureExchangeBaseUrl('http://127.0.0.1:9090/');
    expect(resolveExchangeBaseUrl()).toBe('http://127.0.0.1:9090');

    // 2. Direct real secp256k1 EIP-3009 signer produces valid 65-byte hex signature (r || s || v) with dynamic domain
    const quote: ForwardQuoteResponse = {
      ...makeForwardQuote(),
      quote: {...makeForwardQuote().quote, payer: TEST_SEPOLIA_PAYER},
      usdcTokenName: 'TestUSDC',
      usdcTokenVersion: '1',
      usdcDecimals: 6,
    };
    const realSig = signEip3009ForwardAuthorization(quote, hexToBytes(TEST_SEPOLIA_KEY));
    expect(realSig).toMatch(/^0x[0-9a-f]{130}$/);

    const submitPayloads: Record<string, unknown>[] = [];
    const onChargeCompleted = jest.fn();
    const completedStatus: ExchangeStatusResponse = {
      state: 'completed',
      depositId: DEPOSIT_ID,
      usdcAmount: '25000000',
      wonAmount: '3500000',
      rate: '140000',
      txHash11155111: '0x' + '11'.repeat(32),
      txHash8283: '0x' + '22'.repeat(32),
    };
    const mockExchangeClient = new ExchangeClient('http://127.0.0.1:8090', async (url, init) => {
      if (url.endsWith('/v2/exchange/forward/quote')) {
        return {ok: true, status: 200, json: async () => quote};
      }
      if (url.endsWith('/v2/exchange/forward/submit')) {
        submitPayloads.push(JSON.parse(init.body ?? '{}') as Record<string, unknown>);
        return {ok: true, status: 200, json: async () => completedStatus};
      }
      if (url.includes('/v2/exchange/status/')) {
        return {ok: true, status: 200, json: async () => completedStatus};
      }
      throw new Error(`unexpected exchange url ${url}`);
    });

    const payerStorage: WalletStorage = {
      ...baseStorage,
      spendingBoard: {...baseStorage.spendingBoard!, returnAddress: TEST_SEPOLIA_PAYER},
    };

    // 3A. Without externalForwardSigner, even with a discovered BLE board, MUST fail closed (NO 0x87 board call, NO Anvil key!)
    const signReturnV2Spy = jest.fn();
    const withBoardSpy = jest.fn(async (_handle: string, run: (session: OwnerSession) => Promise<unknown>) =>
      run({signReturnV2: signReturnV2Spy} as unknown as OwnerSession),
    );
    let noSignerTree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        noSignerTree = Renderer.create(
          <BoardLife
            {...makeBaseBoardLifeProps({
              screen: 'charge-swap',
              stored: payerStorage,
              found: [{address: 'ble-board-1', name: 'NU54-V2'}],
              withBoard: withBoardSpy as BoardLifeProps['withBoard'],
              exchangeClient: mockExchangeClient,
            })}
          />,
        );
      });
      await flushMicrotasks();
      await pressControl(noSignerTree, '실시간 환율 견적 받기');
      await flushMicrotasks();
      await pressControl(noSignerTree, 'EIP-3009 서명 후 충전 시작');
      await flushMicrotasks();

      expect(withBoardSpy).not.toHaveBeenCalled();
      expect(signReturnV2Spy).not.toHaveBeenCalled();
      expect(submitPayloads).toHaveLength(0);
      expect(treeText(noSignerTree)).toContain('charge-swap-error');
    } finally {
      await Renderer.act(async () => { noSignerTree?.unmount(); });
    }

    // 3B. Mismatched externalForwardSigner (wrong private key -> ecrecover !== quote.quote.payer) MUST be rejected!
    const badSigner: ExternalForwardSigner = async q =>
      signEip3009ForwardAuthorization(q, hexToBytes(TEST_WRONG_SEPOLIA_KEY)) as `0x${string}`;
    let badSignerTree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        badSignerTree = Renderer.create(
          <BoardLife
            {...makeBaseBoardLifeProps({
              screen: 'charge-swap',
              stored: payerStorage,
              found: [],
              exchangeClient: mockExchangeClient,
              externalForwardSigner: badSigner,
            })}
          />,
        );
      });
      await flushMicrotasks();
      await pressControl(badSignerTree, '실시간 환율 견적 받기');
      await flushMicrotasks();
      await pressControl(badSignerTree, 'EIP-3009 서명 후 충전 시작');
      await flushMicrotasks();

      expect(submitPayloads).toHaveLength(0);
      expect(treeText(badSignerTree)).toContain('charge-swap-error');
    } finally {
      await Renderer.act(async () => { badSignerTree?.unmount(); });
    }

    // 3C. Full ChargeSwapLifePage flow with matching injected externalForwardSigner passes ecrecover & completes
    const matchingSigner: ExternalForwardSigner = async q =>
      signEip3009ForwardAuthorization(q, hexToBytes(TEST_SEPOLIA_KEY)) as `0x${string}`;
    const props = makeBaseBoardLifeProps({
      screen: 'charge-swap',
      stored: payerStorage,
      found: [],
      exchangeClient: mockExchangeClient,
      externalForwardSigner: matchingSigner,
      onChargeCompleted,
    });

    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(<BoardLife {...props} />);
      });
      await flushMicrotasks();

      await pressControl(tree, '실시간 환율 견적 받기');
      await flushMicrotasks();
      expect(treeText(tree)).toContain('charge-quote-card');

      await pressControl(tree, 'EIP-3009 서명 후 충전 시작');
      await flushMicrotasks();

      expect(submitPayloads).toHaveLength(1);
      expect(String(submitPayloads[0]?.authorization ?? '')).toMatch(/^0x[0-9a-f]{130}$/);
      expect(onChargeCompleted).toHaveBeenCalledWith(expect.objectContaining({state: 'completed', depositId: DEPOSIT_ID}));
      expect(treeText(tree)).toContain('charge-done-banner');
    } finally {
      await Renderer.act(async () => { tree?.unmount(); });
    }
  });

  test('C-03 TripReturnLifePage enforces operator-authorized 98B 0x8d wipe without direct /redeem-wipe fetch and renders copyable 128B attestation', async () => {
    // 0. Source code MUST NOT fetch mTLS /v2/operations/rental/.../redeem-wipe directly from mobile!
    const boardLifeSrc = readFileSync(resolve(__dirname, '../src/wallet/BoardLife.tsx'), 'utf8');
    expect(boardLifeSrc).not.toContain('/v2/operations/rental/');
    expect(boardLifeSrc).not.toContain('/redeem-wipe');

    // Case A: Empty found=[] MUST NOT crash; renders scan CTA!
    const scanMock = jest.fn();
    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(
          <BoardLife
            {...makeBaseBoardLifeProps({
              screen: 'trip-return',
              found: [],
              scan: scanMock,
            })}
          />,
        );
      });
      await flushMicrotasks();
      expect(treeText(tree)).toContain('연결할 보드를 찾아 주세요');
      await pressControl(tree, '내 보드 찾기');
      expect(scanMock).toHaveBeenCalledTimes(1);

      // Case B: Multiple boards -> board picker renders cleanly
      await Renderer.act(async () => {
        tree.update(
          <BoardLife
            {...makeBaseBoardLifeProps({
              screen: 'trip-return',
              found: [
                {address: 'ble-board-1', name: 'NU54-A'},
                {address: 'ble-board-2', name: 'NU54-B'},
              ],
            })}
          />,
        );
      });
      await flushMicrotasks();
      expect(treeText(tree)).toContain('trip-return-board-picker');
      expect(treeText(tree)).toContain('NU54-A 1 · 선택됨');
      expect(treeText(tree)).toContain('NU54-B 2');
    } finally {
      await Renderer.act(async () => { tree?.unmount(); });
    }

    // Case C: Unknown spending.deviceMode while rentalContext is active MUST warn & refuse wipe without operator auth!
    const modeLifecycleCalls: {subOp: number; payload: Uint8Array}[] = [];
    const wipeAttestation: ModeAttestation = {
      subOp: MODE_SUBOP.ZEROIZE_FACTORY_RESET,
      deviceMode: DEVICE_MODE.FACTORY,
      zeroizedFlag: true,
      hwUid: new Uint8Array(16).fill(0x22),
      prevSeedDigest: new Uint8Array(32).fill(0x44),
      rentalGen: 2n,
      fwVersion: 0x020001,
      signature: new Uint8Array(64).fill(0x55),
    };
    const withBoardMock = jest.fn(async (_handle: string, run: (session: OwnerSession) => Promise<unknown>) => {
      const fakeSession = {
        modeLifecycle: async (subOp: number, payload: Uint8Array) => {
          modeLifecycleCalls.push({subOp, payload});
          return wipeAttestation;
        },
      } as unknown as OwnerSession;
      return run(fakeSession);
    });

    const fetchSpy = jest.fn();
    const originalFetch = global.fetch;
    global.fetch = fetchSpy as unknown as typeof fetch;

    const copyMock = jest.fn();
    const onOpenRecap = jest.fn();
    let rentalTree!: Renderer.ReactTestRenderer;
    try {
      // C1. spending is undefined, rentalContext lacks wipeNonce/operatorWipeSigHex -> shows warning, blocks wipe!
      await Renderer.act(async () => {
        rentalTree = Renderer.create(
          <BoardLife
            {...makeBaseBoardLifeProps({
              screen: 'trip-return',
              found: [{address: 'ble-rental-1', name: 'NU54-Rental'}],
              spending: undefined,
              rentalContext: {
                branchId: 'incheon-t2',
                deviceId: 'dk-0042',
                assignmentId: 'assign-99',
                generation: 2,
              },
              withBoard: withBoardMock as BoardLifeProps['withBoard'],
              copy: copyMock,
              onOpenRecap,
            })}
          />,
        );
      });
      await flushMicrotasks();

      expect(treeText(rentalTree)).toContain('trip-return-mode-warning');
      await pressControl(rentalTree, '대여 기기 보안 소거(0x8d) 실행');
      await flushMicrotasks();
      expect(modeLifecycleCalls).toHaveLength(0);
      expect(fetchSpy).not.toHaveBeenCalled();
      expect(treeText(rentalTree)).toContain('trip-return-error');

      // C2. Paste expired operator wipe authorization -> MUST reject without calling board!
      const authInput = rentalTree.root
        .findAllByType(TextInput)
        .find(node => node.props.testID === 'rental-wipe-auth-input');
      expect(authInput).toBeDefined();
      await Renderer.act(async () => {
        authInput!.props.onChangeText(
          JSON.stringify({
            branchId: 'incheon-t2',
            deviceId: 'dk-0042',
            assignmentId: 'assign-99',
            generation: 2,
            wipeNonce: TEST_WIPE_NONCE,
            operatorWipeSigHex: TEST_OP_WIPE_SIG,
            expiresAt: '2020-01-01T00:00:00Z',
          }),
        );
      });
      await pressControl(rentalTree, '대여 기기 보안 소거(0x8d) 실행');
      await flushMicrotasks();
      expect(modeLifecycleCalls).toHaveLength(0);
      expect(treeText(rentalTree)).toContain('trip-return-error');

      // C3. Paste valid operator wipe authorization -> executes 98B 0x8d with EXACT operator wipeNonce, ZERO fetch(), copyable 128B bundle!
      const futureExpiry = new Date(Date.now() + 10 * 60 * 1000).toISOString();
      await Renderer.act(async () => {
        authInput!.props.onChangeText(
          JSON.stringify({
            branchId: 'incheon-t2',
            deviceId: 'dk-0042',
            assignmentId: 'assign-99',
            generation: 2,
            wipeNonce: TEST_WIPE_NONCE,
            operatorWipeSigHex: TEST_OP_WIPE_SIG,
            expiresAt: futureExpiry,
          }),
        );
      });
      await pressControl(rentalTree, '대여 기기 보안 소거(0x8d) 실행');
      await flushMicrotasks();

      expect(modeLifecycleCalls).toHaveLength(1);
      expect(modeLifecycleCalls[0]?.subOp).toBe(MODE_SUBOP.ZEROIZE_FACTORY_RESET);
      // Payload = exact wipeNonce(32) || operatorSig(64) = 96 bytes (98B total frame with opcode+subOp)!
      expect(modeLifecycleCalls[0]?.payload.length).toBe(96);
      expect(bytesToHex(modeLifecycleCalls[0]!.payload.subarray(0, 32), true)).toBe(TEST_WIPE_NONCE);
      expect(bytesToHex(modeLifecycleCalls[0]!.payload.subarray(32, 96), true)).toBe(TEST_OP_WIPE_SIG);

      // ZERO direct mobile fetch to mTLS /redeem-wipe!
      expect(fetchSpy).not.toHaveBeenCalled();

      // Renders verified 128B attestation + copyable JSON handoff bundle for operator RentalReturnConsole
      const rendered = treeText(rentalTree);
      expect(rendered).toContain('공장 초기화 증명 확인 완료');
      expect(rendered).toContain('trip-return-wipe-attestation-hex');
      expect(rendered).toContain('trip-return-wipe-bundle-json');

      await pressControl(rentalTree, '초기화 증명 번들 복사');
      expect(copyMock).toHaveBeenCalledTimes(1);
      const copiedBundle = JSON.parse(copyMock.mock.calls[0][0] as string) as RentalWipeAttestationBundle;
      expect(copiedBundle.assignmentId).toBe('assign-99');
      expect(copiedBundle.branchId).toBe('incheon-t2');
      expect(copiedBundle.deviceId).toBe('dk-0042');
      expect(copiedBundle.generation).toBe(2);
      expect(copiedBundle.wipeNonce).toBe(TEST_WIPE_NONCE);
      expect(copiedBundle.wipeAttestationHex).toMatch(/^0x[0-9a-f]{256}$/);

      // Tap Trip Recap button -> invokes onOpenRecap cleanly
      await pressControl(rentalTree, '한국 여행 리캡 보기');
      expect(onOpenRecap).toHaveBeenCalledTimes(1);
    } finally {
      global.fetch = originalFetch;
      await Renderer.act(async () => { rentalTree?.unmount(); });
    }
  });

  test('TripReturnLifePage scales 18-dec KRWC, 2-dec TestKRW3009, 6-dec won without double-scaling, blocks non-won tokens, and handles dust balances', async () => {
    const runReverseReturnFlow = async (params: {
      token: {name: string; symbol: string; label: string; decimals: number; boardDecimals?: number};
      balanceUnits: bigint;
      balanceText: string;
      expectedDisplay: string;
      expectedQuoteWonAmount: string;
      expectedSignedAssetAmount: bigint;
    }) => {
      const quoteRequests: {board: string; beneficiary: string; wonAmount: string}[] = [];
      const signedRequests: ReturnV2Request[] = [];
      const mockClient = {
        quoteReverse: jest.fn(async (req: {board: string; beneficiary: string; wonAmount: string}) => {
          quoteRequests.push(req);
          return {
            redeemId: '0x' + 'bb'.repeat(32),
            quote: {
              originDepositId: DEPOSIT_ID,
              board: req.board,
              beneficiary: req.beneficiary,
              wonAmount: req.wonAmount,
              usdcAmount: '10000000',
              rate: '140000',
              quoteExpiry: now + 600,
              salt: '0x' + 'dd'.repeat(32),
            },
            quoterSig: '0x' + 'ee'.repeat(65),
            returnVaultAddr: '0x' + '33'.repeat(20),
            krwcAddr: mockPolicy.asset,
            chargeDepositAddr: '0x' + '77'.repeat(20),
            wonRedeemAddr: '0x' + '88'.repeat(20),
            rate: '140000',
            expiresAt: now + 600,
          };
        }),
        submitReverse: jest.fn(async () => ({
          redeemId: '0x' + 'bb'.repeat(32),
          state: 'won_locked_8283' as const,
          usdcAmount: '10000000',
          wonAmount: params.expectedQuoteWonAmount,
          txHash8283: '0x' + '3c'.repeat(32),
        })),
        getStatus: jest.fn(async () => ({
          state: 'usdc_redeemed_11155111' as const,
          depositId: DEPOSIT_ID,
          redeemId: '0x' + 'bb'.repeat(32),
          usdcAmount: '10000000',
          wonAmount: params.expectedQuoteWonAmount,
          rate: '140000',
        })),
      } as unknown as ExchangeClient;

      const withBoardMock = jest.fn(async (_handle: string, run: (session: OwnerSession) => Promise<unknown>) => {
        const fakeSession = {
          signReturnV2: async (_generation: bigint, _account: string, req: ReturnV2Request) => {
            signedRequests.push(req);
            return new Uint8Array(65).fill(0x77);
          },
        } as unknown as OwnerSession;
        return run(fakeSession);
      });

      let tree!: Renderer.ReactTestRenderer;
      try {
        await Renderer.act(async () => {
          tree = Renderer.create(
            <BoardLife
              {...makeBaseBoardLifeProps({
                screen: 'trip-return',
                fixture: {balance: {units: params.balanceUnits, latest: params.balanceUnits, text: params.balanceText}, open: 0},
                store: {branch: 'branch-1', asset: mockPolicy.asset, token: params.token},
                exchangeClient: mockClient,
                withBoard: withBoardMock as BoardLifeProps['withBoard'],
              })}
            />,
          );
        });
        await flushMicrotasks();

        expect(treeText(tree)).toContain(params.expectedDisplay);
        await pressControl(tree, '잔액 전액 역환전 견적 받기');
        await flushMicrotasks();
        expect(quoteRequests).toHaveLength(1);
        expect(quoteRequests[0]?.wonAmount).toBe(params.expectedQuoteWonAmount);

        await pressControl(tree, '보드 0x87 반납 서명 및 역환전 실행');
        await flushMicrotasks();
        expect(signedRequests).toHaveLength(1);
        expect(signedRequests[0]?.amount).toBe(params.expectedSignedAssetAmount);
        expect(signedRequests[0]?.tokenName).toBe(params.token.name);
      } finally {
        await Renderer.act(async () => { tree?.unmount(); });
      }
    };

    // 1. 18-decimal KRWC (WKRC, decimals: 18, boardDecimals: 2): 10,000 KRW = 10_000n * 10n**18n wei
    await runReverseReturnFlow({
      token: {name: 'WKRC', symbol: 'WKRC', label: 'KRWC', decimals: 18, boardDecimals: 2},
      balanceUnits: 10_000n * 10n ** 18n,
      balanceText: '10,000원',
      expectedDisplay: '10,000원',
      expectedQuoteWonAmount: '1000000',
      expectedSignedAssetAmount: 10_000n * 10n ** 18n,
    });

    // 2. 18-decimal KRWC (14,000 KRW = 1_400_000n * 10n**16n wei)
    await runReverseReturnFlow({
      token: {name: 'WKRC', symbol: 'WKRC', label: 'KRWC', decimals: 18, boardDecimals: 2},
      balanceUnits: 1_400_000n * 10n ** 16n,
      balanceText: '14,000원',
      expectedDisplay: '14,000원',
      expectedQuoteWonAmount: '1400000',
      expectedSignedAssetAmount: 1_400_000n * 10n ** 16n,
    });

    // 3. 2-decimal TestKRW3009 (decimals: 2, wonUnitScale: 1n): 20,000 KRW = 2_000_000n
    await runReverseReturnFlow({
      token: {name: 'TestKRW3009', symbol: 'tKRW', label: 'tKRW', decimals: 2},
      balanceUnits: 2_000_000n,
      balanceText: '20,000원',
      expectedDisplay: '20,000원',
      expectedQuoteWonAmount: '2000000',
      expectedSignedAssetAmount: 2_000_000n,
    });

    // 4. 6-decimal won token (decimals: 6, wonUnitScale: 10_000n): 10,000 KRW = 10_000n * 10n**6n
    await runReverseReturnFlow({
      token: {name: 'NU54 KRW 6', symbol: 'tKRW', label: 'KRWC', decimals: 6},
      balanceUnits: 10_000n * 10n ** 6n,
      balanceText: '10,000원',
      expectedDisplay: '10,000원',
      expectedQuoteWonAmount: '1000000',
      expectedSignedAssetAmount: 10_000n * 10n ** 6n,
    });

    // 5. Non-won token (tUSDC) is blocked from reverse-won swap even with non-zero balance
    const quoteReverseSpy = jest.fn();
    const nonWonClient = {quoteReverse: quoteReverseSpy} as unknown as ExchangeClient;
    let nonWonTree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        nonWonTree = Renderer.create(
          <BoardLife
            {...makeBaseBoardLifeProps({
              screen: 'trip-return',
              fixture: {balance: {units: 25_000_000n, latest: 25_000_000n, text: '25.00 TestUSDC'}, open: 0},
              store: {
                branch: 'branch-1',
                asset: mockPolicy.asset,
                token: {name: 'NU54 Test USDC', symbol: 'tUSDC', label: 'TestUSDC', decimals: 6},
              },
              exchangeClient: nonWonClient,
            })}
          />,
        );
      });
      await flushMicrotasks();
      expect(treeText(nonWonTree)).toContain('0원');
      expect(treeText(nonWonTree)).toContain('KRWC 역환전 미지원 토큰');
      expect(findControl(nonWonTree, '잔액 전액 역환전 견적 받기')).toBeUndefined();
      expect(quoteReverseSpy).not.toHaveBeenCalled();
    } finally {
      await Renderer.act(async () => { nonWonTree?.unmount(); });
    }

    // 6. Dust balance (< wonUnitScale on 18-dec KRWC and < 1 won = 0.50 KRWC) handled without underflow or crash
    for (const dustUnits of [0n, 10n ** 15n, 50n * 10n ** 16n]) {
      let dustTree!: Renderer.ReactTestRenderer;
      try {
        await Renderer.act(async () => {
          dustTree = Renderer.create(
            <BoardLife
              {...makeBaseBoardLifeProps({
                screen: 'trip-return',
                fixture: {balance: {units: dustUnits, latest: dustUnits, text: '0원'}, open: 0},
                store: {
                  branch: 'branch-1',
                  asset: mockPolicy.asset,
                  token: {name: 'WKRC', symbol: 'WKRC', label: 'KRWC', decimals: 18, boardDecimals: 2},
                },
                exchangeClient: nonWonClient,
              })}
            />,
          );
        });
        await flushMicrotasks();
        expect(treeText(dustTree)).toContain('0원');
      } finally {
        await Renderer.act(async () => { dustTree?.unmount(); });
      }
    }
  });

  test('SimV2BridgeClient handles WS opcode RPC, live 0x8c telemetry subscribe/unsubscribe, pinPrompt, HTTP helpers, boardLink discovery, and close() cleanup', async () => {
    const sockets: FakeSimWebSocket[] = [];
    const httpRequests: {url: string; method: string; body?: string}[] = [];
    const frameHex = makeTelemetryFrameHex({
      swRawMask: SW_MASK.SW1,
      swDebouncedMask: SW_MASK.SW1,
      ledActiveMask: LED_MASK.LED1,
      ledPatternId: LED_PATTERN_ID.P_WAITING,
    });

    const fakeFetch: SimFetch = async (url, init) => {
      httpRequests.push({url, method: init?.method ?? 'GET', body: init?.body});
      if (url.endsWith('/healthz')) {
        return {ok: true, status: 200, json: async () => ({ok: true, version: '2.0.0', port: 8092, deviceMode: DEVICE_MODE.RENTAL, hwUid: '11'.repeat(16)})};
      }
      if (url.endsWith('/v2/sim/state')) {
        return {
          ok: true,
          status: 200,
          json: async () => ({
            status: null,
            frameHex,
            faultMode: 'none',
            activeFaults: [],
            identityPubHex: 'aa'.repeat(32),
            operatorPubHex: null,
            accounts: [],
            returnAddresses: {evm: null, btcHex: null},
            wipeJournalPending: false,
            hasWallet: true,
          }),
        };
      }
      if (url.endsWith('/v2/sim/button')) {
        return {
          ok: true,
          status: 200,
          json: async () => ({ok: true, button: 1, action: 'tap', gesture: 'approve', frameHex}),
        };
      }
      if (url.endsWith('/v2/sim/pin')) {
        return {
          ok: true,
          status: 200,
          json: async () => ({ok: true, result: 'verified', pinFailCount: 0, pinWait: 0, pinLockedState: 0, frameHex}),
        };
      }
      if (url.endsWith('/v2/sim/fault')) {
        return {
          ok: true,
          status: 200,
          json: async () => ({ok: true, faultMode: 'none', activeFaults: [], deviceMode: 1, wipeJournalPending: false, frameHex}),
        };
      }
      if (url.endsWith('/v2/sim/opcode')) {
        return {ok: true, status: 200, json: async () => ({opcode: HW_V2_OPCODES.HW_TELEMETRY, replyHex: frameHex})};
      }
      throw new Error(`unexpected sim http url ${url}`);
    };

    const bridge = new SimV2BridgeClient({
      httpBase: 'http://127.0.0.1:8092',
      wsUrl: 'ws://127.0.0.1:8092/v2/sim',
      opcodeTimeoutMs: 500,
      fetchImpl: fakeFetch,
      webSocketFactory: () => {
        const ws = new FakeSimWebSocket();
        sockets.push(ws);
        queueMicrotask(() => ws.open());
        return ws;
      },
    });

    try {
      // 1. HTTP helpers
      const health = await bridge.healthz();
      expect(health.ok).toBe(true);
      expect(health.deviceMode).toBe(DEVICE_MODE.RENTAL);
      const state = await bridge.fetchState();
      expect(state.hasWallet).toBe(true);
      const btn = await bridge.triggerButton(1, 'tap');
      expect(btn.gesture).toBe('approve');
      const pin = await bridge.enterPin('123456');
      expect(pin.result).toBe('verified');
      const fault = await bridge.setFault('none');
      expect(fault.ok).toBe(true);
      const httpOp = await bridge.sendOpcodeHttp(new Uint8Array([HW_V2_OPCODES.HW_TELEMETRY, 1]));
      expect(httpOp.length).toBe(24);
      expect(httpRequests.map(r => r.method)).toEqual(['GET', 'GET', 'POST', 'POST', 'POST', 'POST']);

      // 2. WebSocket live telemetry subscribe/unsubscribe & pinPrompt
      const receivedTelemetry: HwTelemetrySnapshot[] = [];
      const receivedPins: SimPinPromptEvent[] = [];
      const unsubTelemetry = bridge.subscribeTelemetry(snap => receivedTelemetry.push(snap));
      const unsubPin = bridge.onPinPrompt(ev => receivedPins.push(ev));

      await bridge.connect();
      const ws = sockets[0]!;
      expect(ws.sent.some(msg => msg.includes('"subscribeTelemetry"'))).toBe(true);

      // Push live 24B 0x8c telemetry frame & pinPrompt event from serve-v2
      ws.emitJson({type: 'telemetry', frameHex});
      ws.emitJson({type: 'pinPrompt', required: true, mode: DEVICE_MODE.RENTAL, pinWait: 0, pinFailCount: 0});
      expect(receivedTelemetry).toHaveLength(1);
      expect(receivedTelemetry[0]?.swDebouncedMask).toBe(SW_MASK.SW1);
      expect(receivedTelemetry[0]?.ledActiveMask).toBe(LED_MASK.LED1);
      expect(receivedPins).toEqual([{required: true, mode: DEVICE_MODE.RENTAL, pinWait: 0, pinFailCount: 0}]);

      // 3. WebSocket opcode request/reply
      const opPromise = bridge.sendOpcode(new Uint8Array([HW_V2_OPCODES.HW_TELEMETRY, 1]));
      await Promise.resolve();
      const opMsg = JSON.parse(ws.sent[ws.sent.length - 1]!) as {type: string; id: string; hex: string};
      expect(opMsg.type).toBe('opcode');
      ws.emitJson({type: 'reply', id: opMsg.id, opcode: HW_V2_OPCODES.HW_TELEMETRY, hex: frameHex});
      const replyBytes = await opPromise;
      expect(replyBytes.length).toBe(24);

      // Server error reply rejects cleanly
      const errPromise = bridge.sendOpcode(new Uint8Array([0x99]));
      await Promise.resolve();
      const errMsg = JSON.parse(ws.sent[ws.sent.length - 1]!) as {id: string};
      ws.emitJson({type: 'error', id: errMsg.id, error: 'UNKNOWN_OPCODE'});
      await expect(errPromise).rejects.toThrow('UNKNOWN_OPCODE');

      // Unsubscribing last telemetry listener sends unsubscribeTelemetry
      unsubTelemetry();
      unsubPin();
      expect(ws.sent.some(msg => msg.includes('"unsubscribeTelemetry"'))).toBe(true);

      // 4. boardLink dev discovery (disabled by default; returns synthetic board when enabled & healthy)
      expect(isSimV2Handle(SIM_V2_DEVICE_HANDLE)).toBe(true);
      expect(await discoverSimV2Board({fetchImpl: fakeFetch})).toBeUndefined();
      configureSimV2DevBridge({enabled: true, httpBase: 'http://127.0.0.1:8092'});
      const discovered = await discoverSimV2Board({fetchImpl: fakeFetch});
      expect(discovered?.address).toBe(SIM_V2_DEVICE_HANDLE);

      // 5. close() rejects in-flight opcode & closes WebSocket cleanly
      const pendingPromise = bridge.sendOpcode(new Uint8Array([HW_V2_OPCODES.HW_TELEMETRY, 1]));
      await Promise.resolve();
      bridge.close();
      await expect(pendingPromise).rejects.toThrow('SIM_V2_CLOSED');
      expect(ws.closed).toBe(true);
    } finally {
      bridge.close();
    }
  });

  test('C-03 parseOperatorWipeAuthorization enforces fail-closed validation and ResetPage blocks personal reset on rental boards', async () => {
    const activeCtx = {
      branchId: 'incheon-t2',
      deviceId: 'dk-0042',
      assignmentId: 'assign-99',
      generation: 2,
    };
    const nowMs = Date.parse('2026-12-04T00:00:00Z');
    const validFuture = '2026-12-04T00:15:00Z';

    // Rejects missing/empty/malformed/zero-nonce/bad-sig/expired/context-mismatch
    expect(() => parseOperatorWipeAuthorization(undefined, nowMs, activeCtx)).toThrow(OperatorWipeAuthError);
    expect(() => parseOperatorWipeAuthorization('   ', nowMs, activeCtx)).toThrow(
      expect.objectContaining({code: 'OPERATOR_WIPE_AUTH_REQUIRED'}),
    );
    expect(() => parseOperatorWipeAuthorization('not-json', nowMs, activeCtx)).toThrow(
      expect.objectContaining({code: 'OPERATOR_WIPE_AUTH_INVALID'}),
    );
    expect(() =>
      parseOperatorWipeAuthorization(
        JSON.stringify({wipeNonce: '0x' + '00'.repeat(32), operatorWipeSigHex: TEST_OP_WIPE_SIG}),
        nowMs,
        activeCtx,
      ),
    ).toThrow(expect.objectContaining({code: 'OPERATOR_WIPE_NONCE_INVALID'}));
    expect(() =>
      parseOperatorWipeAuthorization(
        JSON.stringify({wipeNonce: TEST_WIPE_NONCE, operatorWipeSigHex: '0x1234'}),
        nowMs,
        activeCtx,
      ),
    ).toThrow(expect.objectContaining({code: 'OPERATOR_WIPE_SIG_INVALID'}));
    expect(() =>
      parseOperatorWipeAuthorization(
        JSON.stringify({
          wipeNonce: TEST_WIPE_NONCE,
          operatorWipeSigHex: TEST_OP_WIPE_SIG,
          expiresAt: '2026-12-03T23:59:59Z',
        }),
        nowMs,
        activeCtx,
      ),
    ).toThrow(expect.objectContaining({code: 'OPERATOR_WIPE_AUTH_EXPIRED'}));
    expect(() =>
      parseOperatorWipeAuthorization(
        JSON.stringify({
          assignmentId: 'assign-OTHER',
          wipeNonce: TEST_WIPE_NONCE,
          operatorWipeSigHex: TEST_OP_WIPE_SIG,
          expiresAt: validFuture,
        }),
        nowMs,
        activeCtx,
      ),
    ).toThrow(expect.objectContaining({code: 'OPERATOR_WIPE_CONTEXT_MISMATCH'}));

    // Normalizes uppercase/unprefixed hex and inherits missing context fields cleanly
    const parsed = parseOperatorWipeAuthorization(
      JSON.stringify({
        wipeNonce: '9A'.repeat(32),
        operatorWipeSigHex: '0X' + '66'.repeat(64),
        expiresAt: validFuture,
      }),
      nowMs,
      activeCtx,
    );
    expect(parsed).toEqual({
      wipeNonce: TEST_WIPE_NONCE,
      operatorWipeSigHex: TEST_OP_WIPE_SIG,
      branchId: 'incheon-t2',
      deviceId: 'dk-0042',
      assignmentId: 'assign-99',
      generation: 2,
      expiresAt: validFuture,
    });

    // ResetPage blocks personal reset when rentalContext is active and routes to trip-return
    const goMock = jest.fn();
    let resetTree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        resetTree = Renderer.create(
          <BoardLife
            {...makeBaseBoardLifeProps({
              screen: 'reset',
              rentalContext: activeCtx,
              go: goMock,
            })}
          />,
        );
      });
      await flushMicrotasks();
      expect(treeText(resetTree)).toContain('대여 보드 초기화 안내');
      expect(findControl(resetTree, '앱에서 초기화 계속')).toBeUndefined();
      await pressControl(resetTree, '출국 반납·대여 초기화로 이동');
      expect(goMock).toHaveBeenCalledWith('trip-return');
    } finally {
      await Renderer.act(async () => { resetTree?.unmount(); });
    }
  });
});
