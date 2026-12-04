import React from 'react';
import {readFileSync} from 'node:fs';
import {resolve} from 'node:path';
import Renderer from 'react-test-renderer';
import {keccak_256} from '@noble/hashes/sha3';
import {
  addressOfPrivateKey,
  bytesToHex,
  canonicalDeploymentConfigPayload,
  deploymentConfigDigest,
  hexToBytes,
  namedTokenAbiSha256,
  networkListDigest,
  orderEscrowAbiSha256,
  quoteV2Layout as q,
  readDeploymentConfig,
  settlementAbiSha256,
  signDigest,
  stableNetCoin,
  utf8Encode,
  type DeploymentConfig,
  type DeploymentConfigErrorCode,
} from '@nu54/protocol';
import type {OrderPaymentPin} from '../src/merchant/customerEntranceDeployment';
import {ordersWithoutRegistration} from '../src/merchant/orderRoute';
import {
  applySignedDeploymentConfig,
  applySignedDeploymentConfigWithStore,
  orderPaymentEntranceState,
  orderPaymentPin,
  pinnedPolicy,
  readMerchantRecord,
  resetSignedDeploymentConfig,
  resolveOrderPaymentPin,
  verifyPinnedQuote,
  type MerchantRecord,
  type SignedDeploymentConfigResult,
} from '../src/merchant/orderPaymentTrust';
import {NETWORK} from '../src/setup/network';
import {decodeWalletStorage, type WalletStorage} from '../src/wallet/profile';
import {defaultReadState, observationScope, readContact} from '../src/wallet/readProfiles';
import {
  buildAdvice,
  loadDeploymentConfigAdvice,
  unwrapDeploymentConfigRaw,
  useWalletAdvice,
} from '../src/wallet/walletAdvice';
import {
  WalletProfileStore,
  encodeWalletProfile,
  readDeploymentConfigSequence,
  withDeploymentConfigSequence,
  type NativeProfile,
} from '../src/wallet/walletStorage';
import type {WalletAdvice} from '../src/wallet/WalletTab';
import {branch, generation, now as fixtureNow, order, payer, policy as mockPolicy, quoteFor, sale} from './fixtures/order';

type ValidVector = {
  name: string;
  payload: string;
  digest: string;
  signature: string;
  now: number;
  lastSequence: number;
};

type InvalidVector = {
  name: string;
  raw: string;
  operator: string;
  now: number;
  lastSequence: number;
  expectedError: 'SHAPE' | 'SIGNATURE' | 'TIME' | 'ROLLBACK' | 'ABI';
};

type VectorFile = {
  description: string;
  testKeySeed: string;
  operator: string;
  now: number;
  valid: ValidVector[];
  invalid: InvalidVector[];
};

const vectors = JSON.parse(
  readFileSync(resolve(__dirname, '../../../packages/protocol/vectors/deployment-config.vectors.json'), 'utf8'),
) as VectorFile;

const testKey = keccak_256(utf8Encode(vectors.testKeySeed));

let mockEnrolled = false;
let mockNetworkListRaw = '';
jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({
  __esModule: true,
  default: {
    loadProfile: async () => '',
    loadJournal: async () => '',
    saveJournal: async () => {},
  },
}));
jest.mock('../src/specs/NativeSubscriptionAlerts.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/wallet/BoardLife.tsx', () => ({
  credential: async () => {
    if (!mockEnrolled) throw new Error('NO_CREDENTIAL');
    return {
      policy: mockPolicy,
      client: {
        networkList: async () => mockNetworkListRaw,
      },
    };
  },
}));

function expectedCode(code: InvalidVector['expectedError']): DeploymentConfigErrorCode {
  switch (code) {
    case 'SHAPE':
      return 'DEPLOYMENT_CONFIG_SHAPE';
    case 'SIGNATURE':
      return 'DEPLOYMENT_CONFIG_SIGNATURE';
    case 'TIME':
      return 'DEPLOYMENT_CONFIG_TIME';
    case 'ROLLBACK':
      return 'DEPLOYMENT_CONFIG_ROLLBACK';
    case 'ABI':
      return 'DEPLOYMENT_CONFIG_ABI';
  }
}

function envelopeOf(vector: ValidVector): string {
  return JSON.stringify({payload: vector.payload, signature: vector.signature});
}

function signCustomConfig(config: DeploymentConfig): string {
  const payload = canonicalDeploymentConfigPayload(config);
  const signature = bytesToHex(signDigest(deploymentConfigDigest(payload), testKey));
  return JSON.stringify({payload, signature});
}

function signNetworkList(payloadObj: object, key: Uint8Array): string {
  const payload = JSON.stringify(payloadObj);
  const signature = bytesToHex(signDigest(networkListDigest(payload), key));
  return JSON.stringify({payload, signature});
}

function createMemoryProfileBridge(initial: WalletStorage): NativeProfile & {
  readRaw(): string;
  setRaw(raw: string): void;
  failNextSave(reason: string): void;
  failNextLoad(reason: string): void;
  injectConflictOnce(mutate: (current: WalletStorage) => WalletStorage): void;
} {
  let raw = JSON.stringify(initial);
  let saveFailure = '';
  let loadFailure = '';
  let conflictMutator: ((current: WalletStorage) => WalletStorage) | undefined;
  return {
    readRaw: () => raw,
    setRaw: (next: string) => { raw = next; },
    failNextSave: (reason: string) => { saveFailure = reason; },
    failNextLoad: (reason: string) => { loadFailure = reason; },
    injectConflictOnce: (mutate: (current: WalletStorage) => WalletStorage) => { conflictMutator = mutate; },
    loadProfile: async () => {
      if (loadFailure) {
        const message = loadFailure;
        loadFailure = '';
        throw new Error(message);
      }
      return raw;
    },
    compareAndSaveProfile: async (expected: string, value: string) => {
      if (saveFailure) {
        const message = saveFailure;
        saveFailure = '';
        throw new Error(message);
      }
      if (conflictMutator) {
        const mutate = conflictMutator;
        conflictMutator = undefined;
        raw = encodeWalletProfile(mutate(decodeWalletStorage(raw)));
        return false;
      }
      if (raw !== expected) return false;
      raw = value;
      return true;
    },
  };
}

const genesis = '0x' + '9a'.repeat(32);
const finalized = '0x' + '5c'.repeat(32);
const merchantId = mockPolicy.merchantId;
const merchantRecord: MerchantRecord = {
  signer: mockPolicy.signer,
  beneficiary: mockPolicy.beneficiary,
  keyVersion: mockPolicy.keyVersion,
  beneficiaryVersion: mockPolicy.beneficiaryVersion,
  confirmWindow: 172800,
  deliveryWindow: 604800,
};
const word = (value: string | bigint) =>
  typeof value === 'string' ? value.replace(/^0x/, '').padStart(64, '0') : value.toString(16).padStart(64, '0');
const selector = (signature: string) => bytesToHex(keccak_256(utf8Encode(signature)).subarray(0, 4), false);

function mockChainFor(pin: OrderPaymentPin) {
  return async (method: string, params: readonly unknown[]): Promise<unknown> => {
    if (method === 'eth_chainId') return '0x205b';
    if (method === 'eth_getBlockByNumber') {
      return params[0] === '0x0' ? {hash: genesis} : params[0] === 'finalized' ? {hash: finalized, number: '0x64'} : null;
    }
    if (method !== 'eth_call') throw new Error(`unexpected ${method}`);
    const [{to, data}] = params as [{to: string; data: string}];
    if (to !== pin.contract) return '0x';
    if (data === '0x' + selector('asset()')) return '0x' + word(pin.asset);
    if (data === '0x' + selector('merchants(bytes32)') + merchantId) {
      return (
        '0x' +
        [
          word(merchantRecord.signer),
          word(merchantRecord.beneficiary),
          word(BigInt(merchantRecord.keyVersion)),
          word(BigInt(merchantRecord.beneficiaryVersion)),
          word(172800n),
          word(604800n),
          word(1n),
        ].join('')
      );
    }
    return '0x' + word(0n).repeat(7);
  };
}

function quoteForPin(pin: OrderPaymentPin) {
  const issued = quoteFor(sale, words => {
    words.set(hexToBytes(pin.contract), q.verifyingContractOffset + 12);
    words.set(hexToBytes(pin.asset), q.assetOffset + 12);
  });
  return {
    quote: issued,
    order: {...order, asset: pin.asset, quoteDigest: issued.quoteDigest},
  };
}

beforeEach(() => {
  resetSignedDeploymentConfig();
  mockEnrolled = false;
  mockNetworkListRaw = '';
});

afterEach(() => {
  resetSignedDeploymentConfig();
});

describe('backwards compatibility when no signed deployment config is supplied', () => {
  test('orderPaymentPin and resolveOrderPaymentPin preserve build-time fallback behavior', () => {
    expect(addressOfPrivateKey(testKey).toLowerCase()).toBe(vectors.operator.toLowerCase());
    expect(orderPaymentPin()).toBeUndefined();
    expect(orderPaymentEntranceState()).toEqual({status: 'unset', entranceOpen: false, sequence: 0});

    const fallback: OrderPaymentPin = {
      chain: 8283,
      contract: mockPolicy.contract,
      asset: mockPolicy.asset,
      rpc: 'https://api.test.stablenet.network/',
    };
    const resolvedWithFallback = resolveOrderPaymentPin({fallbackPin: fallback});
    expect(resolvedWithFallback).toEqual({
      ok: true,
      source: 'fallback',
      entranceOpen: true,
      pin: fallback,
      sequence: 0,
    });

    const resolvedEmpty = resolveOrderPaymentPin({fallbackPin: undefined});
    expect(resolvedEmpty).toEqual({
      ok: true,
      source: 'fallback',
      entranceOpen: false,
      pin: undefined,
      sequence: 0,
    });
  });
});

describe('verified signed deployment configs from shared cross-language vectors', () => {
  const tusdcVec = vectors.valid.find(v => v.name === 'order-escrow-tusdc')!;
  const tusdcRereadVec = vectors.valid.find(v => v.name === 'order-escrow-tusdc-same-sequence-reread')!;
  const tkrwVec = vectors.valid.find(v => v.name === 'order-escrow-tkrw-with-token')!;
  const namedTokenVec = vectors.valid.find(v => v.name === 'named-token-without-optional-label-or-rpc')!;
  const settlementVec = vectors.valid.find(v => v.name === 'settlement-v2-minimal')!;

  test('valid signed deployment config updates active OrderPaymentPin, advances sequence, and verifies quotes on rolled-over contracts', async () => {
    const kept: number[] = [];
    const res1 = applySignedDeploymentConfig(envelopeOf(tusdcVec), {
      operator: vectors.operator,
      now: tusdcVec.now,
      lastSequence: tusdcVec.lastSequence,
      keepSequence: seq => kept.push(seq),
    });

    expect(res1.ok).toBe(true);
    if (!res1.ok) throw new Error('expected ok');
    expect(res1.entranceOpen).toBe(true);
    expect(res1.sequence).toBe(7);
    expect(res1.pin).toEqual({
      chain: 8283,
      contract: '0x19470d31730d4e37026b83a699b668abec435acc',
      asset: '0x31a89de62bcd75b32f8294c71afb657eb574c35d',
      rpc: 'https://api.test.stablenet.network/',
      abiSha256: orderEscrowAbiSha256,
    });
    expect(kept).toEqual([7]);
    expect(orderPaymentPin()).toEqual(res1.pin);
    expect(orderPaymentEntranceState()).toMatchObject({status: 'verified', entranceOpen: true, sequence: 7, pin: res1.pin});

    // Read merchant record from the verified contract and verify a real quote for that contract.
    const activePin1 = orderPaymentPin()!;
    const onChain1 = await readMerchantRecord(mockChainFor(activePin1), genesis, activePin1, merchantId);
    expect(onChain1).toEqual(merchantRecord);
    const policy1 = pinnedPolicy(activePin1, merchantId, onChain1);
    const validQuote1 = quoteForPin(activePin1);
    const verified1 = verifyPinnedQuote(validQuote1.quote, validQuote1.order, policy1, fixtureNow, {branch, sale});
    expect([verified1.payer, verified1.generation, verified1.payerRole]).toEqual([payer, generation, 'owner']);

    // A quote signed for an old/unpinned contract is rejected against the verified contract.
    const oldQuote = quoteForPin({chain: 8283, contract: mockPolicy.contract, asset: activePin1.asset});
    expect(() => verifyPinnedQuote(oldQuote.quote, oldQuote.order, policy1, fixtureNow, {branch, sale})).toThrow(
      'PAYMENT_QUOTE_MISMATCH',
    );

    // Re-reading the exact same sequence succeeds without advancing keepSequence again.
    const resReread = applySignedDeploymentConfig(envelopeOf(tusdcRereadVec), {
      operator: vectors.operator,
      now: tusdcRereadVec.now,
      lastSequence: tusdcRereadVec.lastSequence,
      keepSequence: seq => kept.push(seq),
    });
    expect(resReread.ok).toBe(true);
    expect(kept).toEqual([7]);

    // Rollover to OrderEscrow tKRW (sequence 8, with token descriptor and orderEscrowAbiSha256).
    const res2 = applySignedDeploymentConfig(envelopeOf(tkrwVec), {
      operator: vectors.operator,
      now: tkrwVec.now,
      lastSequence: tkrwVec.lastSequence,
      keepSequence: seq => kept.push(seq),
    });
    expect(res2.ok).toBe(true);
    if (!res2.ok) throw new Error('expected ok');
    expect(res2.sequence).toBe(8);
    expect(res2.pin).toEqual({
      chain: 8283,
      contract: '0x7f331e90121513ec0246331509bdc58a15668997',
      asset: '0x6cc9a40694b62d37708c498f4f767f13807765ea',
      token: {name: 'NU54 Test KRW', symbol: 'tKRW', label: 'tKRW', decimals: 2},
      rpc: 'https://api.test.stablenet.network/',
      abiSha256: orderEscrowAbiSha256,
    });
    expect(kept).toEqual([7, 8]);
    expect(orderPaymentPin()).toEqual(res2.pin);

    // Verify quote for rolled-over tKRW contract and reject quote targeting old tUSDC contract.
    const activePin2 = orderPaymentPin()!;
    const policy2 = pinnedPolicy(activePin2, merchantId, await readMerchantRecord(mockChainFor(activePin2), genesis, activePin2, merchantId));
    expect(policy2.abiSha256).toBe(namedTokenAbiSha256);
    const validQuote2 = quoteForPin(activePin2);
    expect(verifyPinnedQuote(validQuote2.quote, validQuote2.order, policy2, fixtureNow, {branch, sale}).payer).toBe(payer);
    expect(() => verifyPinnedQuote(validQuote1.quote, validQuote1.order, policy2, fixtureNow, {branch, sale})).toThrow(
      'PAYMENT_QUOTE_MISMATCH',
    );

    // Rollover to namedTokenAbiSha256 without optional label or rpc (sequence 9).
    const res3 = applySignedDeploymentConfig(envelopeOf(namedTokenVec), {
      operator: vectors.operator,
      now: namedTokenVec.now,
      lastSequence: namedTokenVec.lastSequence,
      keepSequence: seq => kept.push(seq),
    });
    expect(res3.ok).toBe(true);
    if (!res3.ok) throw new Error('expected ok');
    expect(res3.sequence).toBe(9);
    expect(res3.pin).toEqual({
      chain: 8283,
      contract: '0x7f331e90121513ec0246331509bdc58a15668997',
      asset: '0x6cc9a40694b62d37708c498f4f767f13807765ea',
      token: {name: 'NU54 Test KRW', symbol: 'tKRW', label: 'tKRW', decimals: 2},
      abiSha256: namedTokenAbiSha256,
    });
    expect(kept).toEqual([7, 8, 9]);
    const policy3 = pinnedPolicy(res3.pin, merchantId, merchantRecord);
    const validQuote3 = quoteForPin(res3.pin);
    expect(verifyPinnedQuote(validQuote3.quote, validQuote3.order, policy3, fixtureNow, {branch, sale}).payer).toBe(payer);
  });

  test('SettlementV2 vector verifies at protocol level but fails closed in OrderEscrow payment trust', () => {
    const raw = envelopeOf(settlementVec);
    const protocolConfig = readDeploymentConfig(raw, {operator: vectors.operator}, settlementVec.now, settlementVec.lastSequence);
    expect(protocolConfig.abiSha256).toBe(settlementAbiSha256);

    const res = applySignedDeploymentConfig(raw, {
      operator: vectors.operator,
      now: settlementVec.now,
      lastSequence: settlementVec.lastSequence,
    });
    expect(res.ok).toBe(false);
    if (res.ok) throw new Error('expected failure');
    expect(res.entranceOpen).toBe(false);
    expect(res.code).toBe('DEPLOYMENT_CONFIG_ABI');
    expect(res.reason.length).toBeGreaterThan(0);
    expect(orderPaymentPin()).toBeUndefined();
    expect(orderPaymentEntranceState()).toMatchObject({
      status: 'closed',
      entranceOpen: false,
      code: 'DEPLOYMENT_CONFIG_ABI',
    });
  });
});

describe('persistent monotonic deploymentConfigSequence across app restarts', () => {
  const tusdcVec = vectors.valid.find(v => v.name === 'order-escrow-tusdc')!;
  const tkrwVec = vectors.valid.find(v => v.name === 'order-escrow-tkrw-with-token')!;
  const initialStorage: WalletStorage = {
    version: 2,
    exercised: true,
    mode: 'personal',
    walletRead: {...defaultReadState, listSequence: 3},
  };

  test('re-reading same sequence across restart succeeds while rollback fails closed, preserving listSequence', async () => {
    const bridge = createMemoryProfileBridge(initialStorage);
    const store1 = new WalletProfileStore(bridge);

    expect(await store1.loadDeploymentConfigSequence()).toBe(0);

    // Session 1: accept sequence 7 and persist monotonically alongside listSequence=3.
    const r1 = await applySignedDeploymentConfigWithStore(envelopeOf(tusdcVec), store1, {
      operator: vectors.operator,
      now: tusdcVec.now,
    });
    expect(r1.ok).toBe(true);
    expect(await store1.loadDeploymentConfigSequence()).toBe(7);
    const persisted1 = await store1.load();
    expect(persisted1.walletRead?.listSequence).toBe(3);
    expect(readDeploymentConfigSequence(persisted1)).toBe(7);

    // Simulate app restart: clear in-memory state and create a fresh WalletProfileStore over the same bridge.
    resetSignedDeploymentConfig();
    const store2 = new WalletProfileStore(bridge);
    expect(await store2.loadDeploymentConfigSequence()).toBe(7);

    // Re-reading the exact same sequence 7 across restart succeeds.
    const r2 = await applySignedDeploymentConfigWithStore(envelopeOf(tusdcVec), store2, {
      operator: vectors.operator,
      now: tusdcVec.now,
    });
    expect(r2.ok).toBe(true);
    expect(orderPaymentPin()?.contract).toBe('0x19470d31730d4e37026b83a699b668abec435acc');

    // Advance to sequence 8 with a concurrent listSequence update causing a CAS retry.
    bridge.injectConflictOnce(current => ({
      ...current,
      walletRead: {...(current.walletRead ?? defaultReadState), listSequence: 5},
    }));
    const r3 = await applySignedDeploymentConfigWithStore(envelopeOf(tkrwVec), store2, {
      operator: vectors.operator,
      now: tkrwVec.now,
    });
    expect(r3.ok).toBe(true);
    const persisted2 = await store2.load();
    expect(persisted2.walletRead?.listSequence).toBe(5);
    expect(readDeploymentConfigSequence(persisted2)).toBe(8);

    // Simulate another app restart and attempt rollback back to sequence 7 -> fails closed!
    resetSignedDeploymentConfig();
    const store3 = new WalletProfileStore(bridge);
    const rollback = await applySignedDeploymentConfigWithStore(envelopeOf(tusdcVec), store3, {
      operator: vectors.operator,
      now: tusdcVec.now,
    });
    expect(rollback.ok).toBe(false);
    if (rollback.ok) throw new Error('expected rollback failure');
    expect(rollback.entranceOpen).toBe(false);
    expect(rollback.code).toBe('DEPLOYMENT_CONFIG_ROLLBACK');
    expect(orderPaymentPin()).toBeUndefined();
    expect(await store3.loadDeploymentConfigSequence()).toBe(8);
  });

  test('monotonicity, corrupt storage detection, and save failure fail closed cleanly', async () => {
    const bridge = createMemoryProfileBridge(initialStorage);
    const store = new WalletProfileStore(bridge);

    expect(await store.keepDeploymentConfigSequence(10)).toBe(10);
    // Attempting to store a lower sequence never downgrades the watermark.
    expect(await store.keepDeploymentConfigSequence(4)).toBe(10);
    expect(await store.loadDeploymentConfigSequence()).toBe(10);

    // Invalid sequences are rejected.
    expect(() => withDeploymentConfigSequence(initialStorage, -1)).toThrow('WALLET_STORAGE_CORRUPT');
    expect(() => withDeploymentConfigSequence(initialStorage, 1.5)).toThrow('WALLET_STORAGE_CORRUPT');
    expect(() => withDeploymentConfigSequence({...initialStorage, mode: 'legacy', walletRead: undefined}, 1)).toThrow(
      'WALLET_STORAGE_CORRUPT',
    );
    await expect(store.keepDeploymentConfigSequence(-1)).rejects.toThrow('WALLET_STORAGE_CORRUPT');

    // Corrupt persisted sequence is refused on load and causes store-backed apply to fail closed.
    bridge.setRaw(JSON.stringify({...initialStorage, walletRead: {...defaultReadState, deploymentConfigSequence: -5}}));
    await expect(store.load()).rejects.toThrow('WALLET_STORAGE_CORRUPT');
    const failedLoad = await applySignedDeploymentConfigWithStore(envelopeOf(tusdcVec), store, {
      operator: vectors.operator,
      now: tusdcVec.now,
    });
    expect(failedLoad.ok).toBe(false);
    expect(orderPaymentPin()).toBeUndefined();

    // Persistence write failure fails closed instead of activating an unpersisted sequence.
    bridge.setRaw(JSON.stringify(initialStorage));
    resetSignedDeploymentConfig();
    bridge.failNextSave('DISK_FULL');
    const failedSave = await applySignedDeploymentConfigWithStore(envelopeOf(tusdcVec), store, {
      operator: vectors.operator,
      now: tusdcVec.now,
    });
    expect(failedSave.ok).toBe(false);
    expect(orderPaymentPin()).toBeUndefined();
    expect(await store.loadDeploymentConfigSequence()).toBe(0);
  });

  test('concurrent higher sequence persisted during verification fails closed as rollback', async () => {
    const bridge = createMemoryProfileBridge(initialStorage);
    const store = new WalletProfileStore(bridge);
    const racingStore = {
      loadDeploymentConfigSequence: async () => 0,
      keepDeploymentConfigSequence: async (seq: number) => Math.max(seq, 12),
    };
    const res = await applySignedDeploymentConfigWithStore(envelopeOf(tusdcVec), racingStore, {
      operator: vectors.operator,
      now: tusdcVec.now,
    });
    expect(res.ok).toBe(false);
    if (res.ok) throw new Error('expected rollback');
    expect(res.code).toBe('DEPLOYMENT_CONFIG_ROLLBACK');
    expect(orderPaymentPin()).toBeUndefined();
    expect(await store.loadDeploymentConfigSequence()).toBe(0);
  });

  test('empty initial profile persists deploymentConfigSequence and survives observation cache trimming', async () => {
    // First-launch empty storage string ("") initializes walletRead cleanly.
    const emptyBridge = createMemoryProfileBridge(initialStorage);
    emptyBridge.setRaw('');
    const emptyStore = new WalletProfileStore(emptyBridge);
    expect(await emptyStore.loadDeploymentConfigSequence()).toBe(0);
    const applied = await applySignedDeploymentConfigWithStore(envelopeOf(tusdcVec), emptyStore, {
      operator: vectors.operator,
      now: tusdcVec.now,
    });
    expect(applied.ok).toBe(true);
    expect(await emptyStore.loadDeploymentConfigSequence()).toBe(7);

    // Observation cache eviction preserves both listSequence and deploymentConfigSequence.
    const contacts = Array.from({length: 30}, (_, i) =>
      readContact('eth', '여행 경비 비상 연락처 ' + i, '0x' + (i + 1).toString(16).padStart(40, '0')),
    );
    const board = 'ba'.repeat(32);
    const account = {id: 'eth' as const, hidden: false, account: 0};
    const observations = Array.from({length: 24}, (_, i) => ({
      address: payer,
      time: 25 - i,
      scope: observationScope(board, 4, {...account, asset: contacts[i].address}),
      unit: 'ETH',
      amount: '1000',
      decimals: 18,
      point: 'Finalized block ' + 'f'.repeat(64),
    }));
    const oversized = withDeploymentConfigSequence(
      {
        version: 2,
        exercised: true,
        mode: 'personal',
        walletRead: {...defaultReadState, listSequence: 9, contacts, observations},
      },
      15,
    );
    const roundTripped = decodeWalletStorage(encodeWalletProfile(oversized));
    expect(roundTripped.walletRead?.observations.length).toBeLessThan(24);
    expect(roundTripped.walletRead?.listSequence).toBe(9);
    expect(readDeploymentConfigSequence(roundTripped)).toBe(15);
  });
});

describe('fail-closed handling for all invalid shared vectors and edge cases', () => {
  const tusdcVec = vectors.valid.find(v => v.name === 'order-escrow-tusdc')!;
  const tkrwVec = vectors.valid.find(v => v.name === 'order-escrow-tkrw-with-token')!;

  test.each(vectors.invalid.map(tc => [tc.name, tc] as const))(
    'invalid vector "%s" fails closed and closes previously open order entrance',
    (_name, tc) => {
      // Open entrance with a valid config first to prove invalid configs close it instead of keeping stale trust.
      const opened = applySignedDeploymentConfig(envelopeOf(tusdcVec), {
        operator: vectors.operator,
        now: tusdcVec.now,
        lastSequence: 0,
      });
      expect(opened.ok).toBe(true);
      expect(orderPaymentPin()).toBeDefined();

      const code = expectedCode(tc.expectedError);
      const result = applySignedDeploymentConfig(tc.raw, {
        operator: tc.operator,
        now: tc.now,
        lastSequence: tc.lastSequence,
      });
      expect(result.ok).toBe(false);
      if (result.ok) throw new Error('expected failure');
      expect(result.entranceOpen).toBe(false);
      expect(result.code).toBe(code);
      expect(result.reason.length).toBeGreaterThan(0);

      // Entrance is closed immediately; orderPaymentPin returns undefined.
      expect(orderPaymentPin()).toBeUndefined();
      expect(orderPaymentEntranceState()).toMatchObject({
        status: 'closed',
        entranceOpen: false,
        code,
        reason: result.reason,
      });

      // Pure resolver also refuses to fall back to fallbackPin when signedConfig is invalid.
      const pure = resolveOrderPaymentPin({
        signedConfig: tc.raw,
        operator: tc.operator,
        now: tc.now,
        lastSequence: tc.lastSequence,
        fallbackPin: {chain: 8283, contract: mockPolicy.contract, asset: mockPolicy.asset},
      });
      expect(pure.ok).toBe(false);
      expect(pure.pin).toBeUndefined();
      expect(pure.entranceOpen).toBe(false);
    },
  );

  test('default operator uses NETWORK.operator and rejects test-key-signed config', () => {
    expect(NETWORK.operator.toLowerCase()).not.toBe(vectors.operator.toLowerCase());
    const result = applySignedDeploymentConfig(envelopeOf(tusdcVec), {
      now: tusdcVec.now,
      lastSequence: 0,
    });
    expect(result.ok).toBe(false);
    if (result.ok) throw new Error('expected signature failure');
    expect(result.code).toBe('DEPLOYMENT_CONFIG_SIGNATURE');
    expect(orderPaymentPin()).toBeUndefined();
  });

  test('rejects non-8283 chainId, namedTokenAbiSha256 without token, negative lastSequence, and recovers on valid newer config', () => {
    const wrongChainRaw = signCustomConfig({
      v: 1,
      issuedAt: 1799999000,
      expiresAt: 1802592000,
      sequence: 10,
      chainId: 1,
      contract: '0x19470d31730d4e37026b83a699b668abec435acc',
      asset: '0x31a89de62bcd75b32f8294c71afb657eb574c35d',
      abiSha256: orderEscrowAbiSha256,
    });
    const wrongChain = applySignedDeploymentConfig(wrongChainRaw, {
      operator: vectors.operator,
      now: vectors.now,
      lastSequence: 0,
    });
    expect(wrongChain).toMatchObject({ok: false, entranceOpen: false, code: 'DEPLOYMENT_CONFIG_SHAPE'});
    expect(orderPaymentPin()).toBeUndefined();

    const missingTokenRaw = signCustomConfig({
      v: 1,
      issuedAt: 1799999000,
      expiresAt: 1802592000,
      sequence: 11,
      chainId: 8283,
      contract: '0x19470d31730d4e37026b83a699b668abec435acc',
      asset: '0x31a89de62bcd75b32f8294c71afb657eb574c35d',
      abiSha256: namedTokenAbiSha256,
    });
    const missingToken = applySignedDeploymentConfig(missingTokenRaw, {
      operator: vectors.operator,
      now: vectors.now,
      lastSequence: 0,
    });
    expect(missingToken).toMatchObject({ok: false, entranceOpen: false, code: 'DEPLOYMENT_CONFIG_SHAPE'});
    expect(orderPaymentPin()).toBeUndefined();

    const negativeSeq = applySignedDeploymentConfig(envelopeOf(tusdcVec), {
      operator: vectors.operator,
      now: tusdcVec.now,
      lastSequence: -1,
    });
    expect(negativeSeq).toMatchObject({ok: false, entranceOpen: false, code: 'DEPLOYMENT_CONFIG_SHAPE'});

    // Recovery: a valid signed deployment config re-opens the entrance.
    const recovered = applySignedDeploymentConfig(envelopeOf(tkrwVec), {
      operator: vectors.operator,
      now: tkrwVec.now,
      lastSequence: 0,
    });
    expect(recovered.ok).toBe(true);
    expect(orderPaymentPin()?.contract).toBe('0x7f331e90121513ec0246331509bdc58a15668997');
  });

  test('ordersWithoutRegistration, custom allowedAbiSha256, and StableNet coin token rules enforce fail-closed boundaries', () => {
    const anchor = {origin: 'https://store.example:8444', ca: 'MIIB' + 'A'.repeat(64), pin: 'ab'.repeat(32)};
    const namedTokenVec = vectors.valid.find(v => v.name === 'named-token-without-optional-label-or-rpc')!;
    const settlementVec = vectors.valid.find(v => v.name === 'settlement-v2-minimal')!;

    // Before signed config is applied (approvedOrderPayment is undefined): entrance closed.
    expect(ordersWithoutRegistration(anchor)).toBe(false);

    // Restricting allowedAbiSha256 to orderEscrowAbiSha256 rejects namedTokenAbiSha256.
    const restricted = resolveOrderPaymentPin({
      signedConfig: envelopeOf(namedTokenVec),
      operator: vectors.operator,
      allowedAbiSha256: [orderEscrowAbiSha256],
      now: namedTokenVec.now,
      lastSequence: 0,
    });
    expect(restricted).toMatchObject({ok: false, entranceOpen: false, code: 'DEPLOYMENT_CONFIG_ABI'});

    // Even if caller passes settlementAbiSha256 in allowedAbiSha256, OrderEscrow payment trust refuses SettlementV2.
    const settlementForced = resolveOrderPaymentPin({
      signedConfig: envelopeOf(settlementVec),
      operator: vectors.operator,
      allowedAbiSha256: [settlementAbiSha256],
      now: settlementVec.now,
      lastSequence: 0,
    });
    expect(settlementForced).toMatchObject({ok: false, entranceOpen: false, code: 'DEPLOYMENT_CONFIG_ABI'});

    // Malformed allowlist entry fails closed as SHAPE.
    const badAllowlist = resolveOrderPaymentPin({
      signedConfig: envelopeOf(tusdcVec),
      operator: vectors.operator,
      allowedAbiSha256: ['not-hex'],
      now: tusdcVec.now,
      lastSequence: 0,
    });
    expect(badAllowlist).toMatchObject({ok: false, entranceOpen: false, code: 'DEPLOYMENT_CONFIG_SHAPE'});

    // WKRC on stableNetCoin.asset without explicit label normalizes label to KRWC; WKRC on another address fails closed.
    const wkrcValidRaw = signCustomConfig({
      v: 1,
      issuedAt: 1799999000,
      expiresAt: 1802592000,
      sequence: 12,
      chainId: 8283,
      contract: '0x7f331e90121513ec0246331509bdc58a15668997',
      asset: stableNetCoin.asset,
      token: {name: 'WKRC', symbol: 'WKRC', decimals: 18, boardDecimals: 2},
      abiSha256: orderEscrowAbiSha256,
    });
    const wkrcValid = applySignedDeploymentConfig(wkrcValidRaw, {
      operator: vectors.operator,
      now: vectors.now,
      lastSequence: 0,
    });
    expect(wkrcValid.ok).toBe(true);
    if (!wkrcValid.ok) throw new Error('expected wkrc valid');
    expect(wkrcValid.pin.token?.label).toBe('KRWC');
    expect(ordersWithoutRegistration(anchor)).toBe(true);

    const wkrcSpoofRaw = signCustomConfig({
      v: 1,
      issuedAt: 1799999000,
      expiresAt: 1802592000,
      sequence: 13,
      chainId: 8283,
      contract: '0x7f331e90121513ec0246331509bdc58a15668997',
      asset: '0x' + '9'.repeat(40),
      token: {name: 'WKRC', symbol: 'WKRC', label: 'KRWC', decimals: 18, boardDecimals: 2},
      abiSha256: orderEscrowAbiSha256,
    });
    const wkrcSpoof = applySignedDeploymentConfig(wkrcSpoofRaw, {
      operator: vectors.operator,
      now: vectors.now,
      lastSequence: 12,
    });
    expect(wkrcSpoof).toMatchObject({ok: false, entranceOpen: false, code: 'DEPLOYMENT_CONFIG_SHAPE'});
    // Invalid config closes entrance through ordersWithoutRegistration as well.
    expect(ordersWithoutRegistration(anchor)).toBe(false);
  });
});

describe('walletAdvice.ts integration with signed deployment config and network list', () => {
  const tusdcVec = vectors.valid.find(v => v.name === 'order-escrow-tusdc')!;
  const tkrwVec = vectors.valid.find(v => v.name === 'order-escrow-tkrw-with-token')!;
  const namedTokenVec = vectors.valid.find(v => v.name === 'named-token-without-optional-label-or-rpc')!;
  const settlementVec = vectors.valid.find(v => v.name === 'settlement-v2-minimal')!;
  const wrongSignerVec = vectors.invalid.find(v => v.name === 'wrong-signer')!;

  test('buildAdvice forwards verified signed deployment configs and fails closed on invalid configs', () => {
    expect(buildAdvice()).toBeUndefined();

    const tusdcRes = applySignedDeploymentConfig(envelopeOf(tusdcVec), {
      operator: vectors.operator,
      now: tusdcVec.now,
      lastSequence: 0,
    });
    expect(tusdcRes.ok).toBe(true);
    expect(buildAdvice()).toMatchObject({
      store: 'https://api.test.stablenet.network/',
      signed: [{address: '0x31a89de62bcd75b32f8294c71afb657eb574c35d', symbol: 'TestUSDC', decimals: 6}],
      registered: {asset: '0x31a89de62bcd75b32f8294c71afb657eb574c35d', token: expect.objectContaining({symbol: 'tUSDC', decimals: 6})},
    });

    const tkrwRes = applySignedDeploymentConfig(envelopeOf(tkrwVec), {
      operator: vectors.operator,
      now: tkrwVec.now,
      lastSequence: 7,
    });
    expect(buildAdvice(tkrwRes)).toMatchObject({
      store: 'https://api.test.stablenet.network/',
      signed: [{address: '0x6cc9a40694b62d37708c498f4f767f13807765ea', symbol: 'tKRW', decimals: 2, won: true}],
      registered: {
        asset: '0x6cc9a40694b62d37708c498f4f767f13807765ea',
        token: {name: 'NU54 Test KRW', symbol: 'tKRW', label: 'tKRW', decimals: 2},
      },
    });

    const namedRes = applySignedDeploymentConfig(envelopeOf(namedTokenVec), {
      operator: vectors.operator,
      now: namedTokenVec.now,
      lastSequence: 8,
    });
    const namedAdvice = buildAdvice(namedRes);
    expect(namedAdvice?.store).toBeUndefined();
    expect(namedAdvice?.signed).toEqual([
      {address: '0x6cc9a40694b62d37708c498f4f767f13807765ea', symbol: 'tKRW', decimals: 2, won: true},
    ]);

    // SettlementV2 config passed directly to buildAdvice is rejected.
    const settlementConfig = readDeploymentConfig(envelopeOf(settlementVec), {operator: vectors.operator}, settlementVec.now, 0);
    expect(buildAdvice(settlementConfig)).toBeUndefined();

    // Failed result closes buildAdvice.
    const badRes = applySignedDeploymentConfig(wrongSignerVec.raw, {
      operator: wrongSignerVec.operator,
      now: wrongSignerVec.now,
      lastSequence: 0,
    });
    expect(buildAdvice(badRes)).toBeUndefined();
    expect(buildAdvice()).toBeUndefined();
  });

  test('unwrapDeploymentConfigRaw and loadDeploymentConfigAdvice handle P05 HTTP reply and transport errors', async () => {
    const p05Reply = JSON.stringify({
      status: 'ok',
      deploymentConfig: {payload: tusdcVec.payload, signature: tusdcVec.signature},
    });
    expect(unwrapDeploymentConfigRaw(p05Reply)).toBe(envelopeOf(tusdcVec));
    expect(unwrapDeploymentConfigRaw(envelopeOf(tusdcVec))).toBe(envelopeOf(tusdcVec));
    // Malformed P05 reply with extra field fails closed.
    expect(
      unwrapDeploymentConfigRaw(
        JSON.stringify({status: 'ok', deploymentConfig: {payload: tusdcVec.payload, signature: tusdcVec.signature}, extra: true}),
      ),
    ).toBe('{}');

    const kept: number[] = [];
    const seen: SignedDeploymentConfigResult[] = [];
    const loaded = await loadDeploymentConfigAdvice({
      loadDeploymentConfig: async () => p05Reply,
      operator: vectors.operator,
      now: () => tusdcVec.now,
      deploymentConfigSequence: 0,
      keepDeploymentConfigSequence: seq => kept.push(seq),
      onDeploymentConfig: res => seen.push(res),
    });
    expect(loaded.result.ok).toBe(true);
    expect(kept).toEqual([7]);
    expect(seen).toHaveLength(1);
    expect(loaded.advice?.store).toBe('https://api.test.stablenet.network/');

    // Server returning UNSUPPORTED_CAPABILITY or throwing fails closed.
    const unsupported = await loadDeploymentConfigAdvice({
      loadDeploymentConfig: async () => JSON.stringify({status: 'error', error: 'UNSUPPORTED_CAPABILITY'}),
      operator: vectors.operator,
      now: () => tusdcVec.now,
      deploymentConfigSequence: 7,
    });
    expect(unsupported.result).toMatchObject({ok: false, entranceOpen: false, code: 'DEPLOYMENT_CONFIG_SHAPE'});
    expect(unsupported.advice).toBeUndefined();
    expect(orderPaymentPin()).toBeUndefined();

    const networkErr = await loadDeploymentConfigAdvice({
      loadDeploymentConfig: async () => {
        throw new Error('offline');
      },
      operator: vectors.operator,
      now: () => tusdcVec.now,
      deploymentConfigSequence: 7,
    });
    expect(networkErr.result).toMatchObject({ok: false, entranceOpen: false, code: 'DEPLOYMENT_CONFIG_SHAPE'});
    expect(networkErr.advice).toBeUndefined();
  });

  test('useWalletAdvice forwards verified deployment config, clears stale advice on invalid config, and cleans up on unmount', async () => {
    let advice: WalletAdvice | undefined;
    let currentRaw = JSON.stringify({
      status: 'ok',
      deploymentConfig: {payload: tkrwVec.payload, signature: tkrwVec.signature},
    });
    let currentSeq = 0;
    const events: SignedDeploymentConfigResult[] = [];
    let pendingResolve: ((raw: string) => void) | undefined;

    function Harness({round, defer = false}: {round: number; defer?: boolean}) {
      advice = useWalletAdvice(true, round, 0, () => {}, {
        loadDeploymentConfig: () =>
          defer ? new Promise<string>(res => { pendingResolve = res; }) : Promise.resolve(currentRaw),
        operator: vectors.operator,
        now: () => tkrwVec.now,
        deploymentConfigSequence: currentSeq,
        keepDeploymentConfigSequence: seq => {
          currentSeq = Math.max(currentSeq, seq);
        },
        onDeploymentConfig: res => {
          events.push(res);
        },
      });
      return null;
    }

    const flush = () =>
      Renderer.act(async () => {
        for (let i = 0; i < 60; i++) await Promise.resolve();
      });

    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(React.createElement(Harness, {round: 1}));
      });
      await flush();

      expect(currentSeq).toBe(8);
      expect(events).toHaveLength(1);
      expect(events[0].ok).toBe(true);
      expect(advice).toMatchObject({
        store: 'https://api.test.stablenet.network/',
        signed: [{address: '0x6cc9a40694b62d37708c498f4f767f13807765ea', symbol: 'tKRW', decimals: 2, won: true}],
        registered: {asset: '0x6cc9a40694b62d37708c498f4f767f13807765ea', token: expect.objectContaining({symbol: 'tKRW'})},
      });

      // Round 2: rollback to sequence 7 -> fails closed and clears stale advice!
      currentRaw = envelopeOf(tusdcVec);
      await Renderer.act(async () => {
        tree.update(React.createElement(Harness, {round: 2}));
      });
      await flush();

      expect(events).toHaveLength(2);
      expect(events[1]).toMatchObject({ok: false, entranceOpen: false, code: 'DEPLOYMENT_CONFIG_ROLLBACK'});
      expect(orderPaymentPin()).toBeUndefined();
      expect(advice).toEqual({});

      // Round 3: unmount while deployment config fetch is still pending -> no post-unmount callback.
      await Renderer.act(async () => {
        tree.update(React.createElement(Harness, {round: 3, defer: true}));
      });
      await Renderer.act(async () => {
        tree.unmount();
      });
      pendingResolve?.(envelopeOf(tkrwVec));
      await flush();
      expect(events).toHaveLength(2);
    } finally {
      await Renderer.act(async () => {
        tree?.unmount();
      });
    }
  });

  test('useWalletAdvice verifies deployment config alongside signed network list on registered route', async () => {
    mockEnrolled = true;
    // Signed network list with an unrecognized signer (ignored gracefully) while deployment config verifies with test operator.
    const nowSec = Math.floor(Date.now() / 1000);
    mockNetworkListRaw = signNetworkList(
      {
        v: 1,
        issuedAt: nowSec - 60,
        expiresAt: nowSec + 3600,
        sequence: 2,
        networks: [{chainId: 11155111, name: 'Sepolia', rpc: 'https://eth.example'}],
      },
      testKey,
    );
    let advice: WalletAdvice | undefined;
    const events: SignedDeploymentConfigResult[] = [];
    let depSeq = 0;

    function RegisteredHarness() {
      advice = useWalletAdvice(true, 1, 0, () => {}, {
        loadDeploymentConfig: async () => envelopeOf(tusdcVec),
        operator: vectors.operator,
        now: () => tusdcVec.now,
        deploymentConfigSequence: depSeq,
        keepDeploymentConfigSequence: seq => {
          depSeq = Math.max(depSeq, seq);
        },
        onDeploymentConfig: res => events.push(res),
      });
      return null;
    }

    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(React.createElement(RegisteredHarness));
      });
      await Renderer.act(async () => {
        for (let i = 0; i < 60; i++) await Promise.resolve();
      });
      expect(advice?.registered?.asset).toBe(mockPolicy.asset.toLowerCase());
      expect(depSeq).toBe(7);
      expect(events).toHaveLength(1);
      expect(events[0].ok).toBe(true);
      expect(orderPaymentPin()?.contract).toBe('0x19470d31730d4e37026b83a699b668abec435acc');
    } finally {
      await Renderer.act(async () => {
        tree?.unmount();
      });
    }
  });

  test('legacy 4-argument useWalletAdvice picks up externally verified config and clears advice when entrance closes', async () => {
    let advice: WalletAdvice | undefined;

    function LegacyHarness({round}: {round: number}) {
      advice = useWalletAdvice(true, round, 0, () => {});
      return null;
    }

    const flush = () =>
      Renderer.act(async () => {
        for (let i = 0; i < 60; i++) await Promise.resolve();
      });

    applySignedDeploymentConfig(envelopeOf(tusdcVec), {
      operator: vectors.operator,
      now: tusdcVec.now,
      lastSequence: 0,
    });

    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(React.createElement(LegacyHarness, {round: 1}));
      });
      await flush();
      expect(advice?.store).toBe('https://api.test.stablenet.network/');
      expect(advice?.registered?.asset).toBe('0x31a89de62bcd75b32f8294c71afb657eb574c35d');

      // Externally closing the entrance causes the next round to clear stale advice.
      applySignedDeploymentConfig(wrongSignerVec.raw, {
        operator: wrongSignerVec.operator,
        now: wrongSignerVec.now,
        lastSequence: 7,
      });
      await Renderer.act(async () => {
        tree.update(React.createElement(LegacyHarness, {round: 2}));
      });
      await flush();
      expect(advice).toEqual({});
    } finally {
      await Renderer.act(async () => {
        tree?.unmount();
      });
    }
  });
});
