import {keccak_256} from '@noble/hashes/sha3';
import {
  bytesToHex,
  DeploymentConfigError,
  fromBoard,
  namedTokenAbiSha256,
  orderEscrowAbiSha256,
  paymentProfile,
  paymentToken,
  prepareCommercePayment,
  quoteV2Layout,
  readDeploymentConfig,
  stableNetCoin,
  utf8Encode,
  type CommerceOrder,
  type CommercePaymentProfile,
  type CommerceQuote,
  type DeploymentConfig,
  type DeploymentConfigErrorCode,
  type PaymentToken,
  type VerifiedCommercePayment,
} from '@nu54/protocol';
import {NETWORK} from '../setup/network.ts';
import {checkEvmNetwork, type EvmRpc} from '../wallet/evmTransfer.ts';
import type {DeploymentConfigSequenceStore} from '../wallet/walletStorage.ts';
import {approvedOrderPayment, type OrderPaymentPin} from './customerEntranceDeployment.ts';

// What a phone without any store registration trusts when it pays (use-case-review.md chapter 9): the chain, the
// order contract and the token of its own build, and the merchant record that contract holds. The contract's
// governor writes that record (OrderEscrow.configureMerchant; for an existing store a day after it was
// scheduled), and the contract pays an order only when the record's signer signed its quote and the quote names
// the record's beneficiary (OrderEscrow._checkQuote). So the phone asks the contract who may quote for a store
// and where that store's money goes, and checks the quote against
// the answer before the board is asked. The server tells only which merchant number a store has.
//
// What remains: a server that names another registered merchant's number. The quote then verifies, and the money is
// locked in the same contract for that merchant; the buyer's dispute returns it. An operator-signed store profile
// would close this and is the next step before real assets (same chapter).

const address = /^0x[0-9a-f]{40}$/;
const merchantNumber = /^[0-9a-f]{64}$/;
const selector = (signature: string) => bytesToHex(keccak_256(utf8Encode(signature)).subarray(0, 4), false);
const merchantsCall = selector('merchants(bytes32)'), assetCall = selector('asset()');

/** OrderEscrow ABI hashes accepted for customer order payment entrance (excludes non-escrow SettlementV2). */
export const orderPaymentAllowedAbiSha256: readonly string[] = [
  orderEscrowAbiSha256,
  namedTokenAbiSha256,
];

/** Order payment pin backed by a verified operator-signed deployment configuration. */
export type VerifiedOrderPaymentPin = OrderPaymentPin & {
  abiSha256: string;
};

export type DeploymentConfigFailureCode = DeploymentConfigErrorCode;

export type SignedDeploymentConfigOptions = {
  /** Trusted operator address; defaults to NETWORK.operator. */
  operator?: string;
  /** Optional allowlist of 64-char lowercase SHA-256 ABI hashes. Defaults to orderPaymentAllowedAbiSha256. */
  allowedAbiSha256?: readonly string[];
  /** Current unix timestamp in seconds; defaults to Math.floor(Date.now() / 1000). */
  now?: number;
  /** Last accepted deployment config sequence; defaults to the highest sequence accepted by this module. */
  lastSequence?: number;
  /** Optional callback invoked monotonically when a verified config advances the sequence watermark. */
  keepSequence?: (sequence: number) => void;
};

export type SignedDeploymentConfigResult =
  | {
      ok: true;
      entranceOpen: true;
      pin: VerifiedOrderPaymentPin;
      sequence: number;
      issuedAt: number;
      expiresAt: number;
      config: DeploymentConfig;
    }
  | {
      ok: false;
      entranceOpen: false;
      code: DeploymentConfigFailureCode;
      reason: string;
    };

export type ResolveOrderPaymentPinInput = {
  /** Raw operator-signed deployment config envelope JSON string. When omitted/null, falls back to build-time default. */
  signedConfig?: string | null;
  /** Trusted operator address; defaults to NETWORK.operator. */
  operator?: string;
  /** Optional ABI SHA-256 allowlist; defaults to orderPaymentAllowedAbiSha256. */
  allowedAbiSha256?: readonly string[];
  /** Current unix timestamp in seconds; defaults to Math.floor(Date.now() / 1000). */
  now?: number;
  /** Last accepted deployment config sequence; defaults to 0. */
  lastSequence?: number;
  /** Build-time fallback pin used only when signedConfig is undefined/null. Defaults to approvedOrderPayment. */
  fallbackPin?: OrderPaymentPin | undefined;
};

export type ResolvedOrderPaymentPin =
  | {
      ok: true;
      source: 'signed';
      entranceOpen: true;
      pin: VerifiedOrderPaymentPin;
      sequence: number;
      issuedAt: number;
      expiresAt: number;
      config: DeploymentConfig;
    }
  | {
      ok: true;
      source: 'fallback';
      entranceOpen: boolean;
      pin: OrderPaymentPin | undefined;
      sequence: number;
    }
  | {
      ok: false;
      source: 'signed';
      entranceOpen: false;
      pin: undefined;
      code: DeploymentConfigFailureCode;
      reason: string;
    };

export type OrderPaymentEntranceState =
  | {status: 'unset'; entranceOpen: boolean; pin?: OrderPaymentPin; sequence: number}
  | {status: 'verified'; entranceOpen: true; pin: VerifiedOrderPaymentPin; sequence: number; issuedAt: number; expiresAt: number}
  | {status: 'closed'; entranceOpen: false; code: DeploymentConfigFailureCode; reason: string; sequence: number};

type ActiveDeploymentConfigState =
  | {status: 'unset'; sequence: number}
  | {status: 'verified'; pin: VerifiedOrderPaymentPin; sequence: number; issuedAt: number; expiresAt: number}
  | {status: 'closed'; code: DeploymentConfigFailureCode; reason: string; sequence: number};

let activeDeploymentConfig: ActiveDeploymentConfigState = {status: 'unset', sequence: 0};

const deploymentConfigReasons: Record<DeploymentConfigFailureCode, string> = {
  DEPLOYMENT_CONFIG_SIGNATURE: 'Signed deployment config signature does not match the trusted operator.',
  DEPLOYMENT_CONFIG_TIME: 'Signed deployment config is expired or outside its valid time window.',
  DEPLOYMENT_CONFIG_ROLLBACK: 'Signed deployment config sequence is older than the last accepted sequence.',
  DEPLOYMENT_CONFIG_ABI: 'Signed deployment config references an unsupported or unknown contract ABI.',
  DEPLOYMENT_CONFIG_SHAPE: 'Signed deployment config has an invalid format, unsupported chain, or unknown field.',
};

/** Explicit user/log-facing reason for why a signed deployment config closed order payment entrance. */
export function deploymentConfigFailureReason(code: DeploymentConfigFailureCode): string {
  return deploymentConfigReasons[code];
}

function isNonNegativeSafeInt(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;
}

function isAllowedOrderPaymentAbi(abiSha256: unknown, hasToken: boolean): abiSha256 is string {
  if (typeof abiSha256 !== 'string') return false;
  if (abiSha256 === orderEscrowAbiSha256) return true;
  if (abiSha256 === namedTokenAbiSha256) return hasToken;
  return false;
}

function validateOrderPaymentPin(
  pin: (OrderPaymentPin & {abiSha256?: string}) | undefined,
): OrderPaymentPin | undefined {
  try {
    if (
      !pin ||
      Object.keys(pin).some(key => !['chain', 'contract', 'asset', 'token', 'rpc', 'abiSha256'].includes(key)) ||
      pin.contract === pin.asset
    ) {
      return undefined;
    }
    if (pin.abiSha256 !== undefined && !isAllowedOrderPaymentAbi(pin.abiSha256, pin.token !== undefined)) {
      return undefined;
    }
    const {abiSha256: providedAbi, ...rest} = pin;
    // The same rules as a store's payment profile: the chain, the address forms, the token and the read server.
    const checked = paymentProfile(JSON.stringify({payment: {...rest, abiSha256: rest.token ? namedTokenAbiSha256 : orderEscrowAbiSha256,
      beneficiary: '0x' + '1'.repeat(40), signer: '0x' + '2'.repeat(40), merchantId: '3'.repeat(64), keyVersion: 1, beneficiaryVersion: 1, maxBaseUnits: '1'}}));
    if (!checked) return undefined;
    return {
      chain: 8283,
      contract: checked.contract,
      asset: checked.asset,
      ...(checked.token ? {token: checked.token} : {}),
      ...(checked.rpc ? {rpc: checked.rpc} : {}),
      ...(providedAbi !== undefined ? {abiSha256: providedAbi} : {}),
    };
  } catch {
    return undefined;
  }
}

/** Converts a verified protocol DeploymentConfig into a P02 OrderEscrow pin, failing closed on unsupported chain/ABI/shape. */
export function deploymentConfigToPin(
  config: DeploymentConfig,
): {ok: true; pin: VerifiedOrderPaymentPin} | {ok: false; code: DeploymentConfigFailureCode; reason: string} {
  if (config.chainId !== 8283) {
    return {ok: false, code: 'DEPLOYMENT_CONFIG_SHAPE', reason: deploymentConfigFailureReason('DEPLOYMENT_CONFIG_SHAPE')};
  }
  if (config.abiSha256 !== orderEscrowAbiSha256 && config.abiSha256 !== namedTokenAbiSha256) {
    return {ok: false, code: 'DEPLOYMENT_CONFIG_ABI', reason: deploymentConfigFailureReason('DEPLOYMENT_CONFIG_ABI')};
  }
  if (config.abiSha256 === namedTokenAbiSha256 && !config.token) {
    return {ok: false, code: 'DEPLOYMENT_CONFIG_SHAPE', reason: deploymentConfigFailureReason('DEPLOYMENT_CONFIG_SHAPE')};
  }
  const token: PaymentToken | undefined = config.token
    ? {
        name: config.token.name,
        symbol: config.token.symbol,
        label: config.token.label ?? (config.token.symbol === stableNetCoin.symbol ? stableNetCoin.label : config.token.symbol),
        decimals: config.token.decimals,
        ...(config.token.boardDecimals !== undefined ? {boardDecimals: config.token.boardDecimals} : {}),
      }
    : undefined;
  const candidate: VerifiedOrderPaymentPin = {
    chain: 8283,
    contract: config.contract,
    asset: config.asset,
    ...(token ? {token} : {}),
    ...(config.rpc ? {rpc: config.rpc} : {}),
    abiSha256: config.abiSha256,
  };
  const checked = validateOrderPaymentPin(candidate) as VerifiedOrderPaymentPin | undefined;
  if (!checked) {
    return {ok: false, code: 'DEPLOYMENT_CONFIG_SHAPE', reason: deploymentConfigFailureReason('DEPLOYMENT_CONFIG_SHAPE')};
  }
  return {ok: true, pin: checked};
}

/**
 * Pure resolver for the order payment pin:
 * - When `signedConfig` is omitted/null: falls back to `fallbackPin` (defaulting to `approvedOrderPayment`).
 * - When `signedConfig` is provided: verifies via `readDeploymentConfig`; invalid configs FAIL CLOSED
 *   and never fall back to `fallbackPin`.
 */
export function resolveOrderPaymentPin(input: ResolveOrderPaymentPinInput = {}): ResolvedOrderPaymentPin {
  if (input.signedConfig === undefined || input.signedConfig === null) {
    const rawFallback = Object.hasOwn(input, 'fallbackPin') ? input.fallbackPin : approvedOrderPayment;
    const pin = validateOrderPaymentPin(rawFallback);
    const sequence = isNonNegativeSafeInt(input.lastSequence) ? input.lastSequence : 0;
    return {ok: true, source: 'fallback', entranceOpen: Boolean(pin), pin, sequence};
  }
  const operator = input.operator ?? NETWORK.operator;
  const allowedAbiSha256 = input.allowedAbiSha256 ?? orderPaymentAllowedAbiSha256;
  const now = input.now ?? Math.floor(Date.now() / 1000);
  const lastSequence = input.lastSequence ?? 0;

  let config: DeploymentConfig;
  try {
    config = readDeploymentConfig(input.signedConfig, {operator, allowedAbiSha256}, now, lastSequence);
  } catch (error) {
    const code: DeploymentConfigFailureCode = error instanceof DeploymentConfigError ? error.code : 'DEPLOYMENT_CONFIG_SHAPE';
    return {ok: false, source: 'signed', entranceOpen: false, pin: undefined, code, reason: deploymentConfigFailureReason(code)};
  }
  const converted = deploymentConfigToPin(config);
  if (!converted.ok) {
    return {ok: false, source: 'signed', entranceOpen: false, pin: undefined, code: converted.code, reason: converted.reason};
  }
  return {
    ok: true,
    source: 'signed',
    entranceOpen: true,
    pin: converted.pin,
    sequence: config.sequence,
    issuedAt: config.issuedAt,
    expiresAt: config.expiresAt,
    config,
  };
}

/**
 * Verifies and activates an operator-signed deployment config for customer order payments.
 * When valid: updates the active pin returned by `orderPaymentPin()` and reports monotonic sequence advances.
 * When invalid: fails closed (closes `orderPaymentPin()` to undefined) and records the explicit failure reason.
 */
export function applySignedDeploymentConfig(
  raw: string,
  options: SignedDeploymentConfigOptions = {},
): SignedDeploymentConfigResult {
  const effectiveLastSequence =
    options.lastSequence === undefined
      ? activeDeploymentConfig.sequence
      : isNonNegativeSafeInt(options.lastSequence)
        ? Math.max(options.lastSequence, activeDeploymentConfig.sequence)
        : options.lastSequence;

  const resolved = resolveOrderPaymentPin({
    signedConfig: raw,
    operator: options.operator,
    allowedAbiSha256: options.allowedAbiSha256,
    now: options.now,
    lastSequence: effectiveLastSequence,
  });

  if (!resolved.ok || resolved.source !== 'signed') {
    const code: DeploymentConfigFailureCode = resolved.ok ? 'DEPLOYMENT_CONFIG_SHAPE' : resolved.code;
    const reason = resolved.ok ? deploymentConfigFailureReason('DEPLOYMENT_CONFIG_SHAPE') : resolved.reason;
    const keptSequence = isNonNegativeSafeInt(effectiveLastSequence)
      ? Math.max(activeDeploymentConfig.sequence, effectiveLastSequence)
      : activeDeploymentConfig.sequence;
    activeDeploymentConfig = {status: 'closed', code, reason, sequence: keptSequence};
    return {ok: false, entranceOpen: false, code, reason};
  }

  activeDeploymentConfig = {
    status: 'verified',
    pin: resolved.pin,
    sequence: resolved.sequence,
    issuedAt: resolved.issuedAt,
    expiresAt: resolved.expiresAt,
  };
  if (resolved.sequence > effectiveLastSequence) {
    options.keepSequence?.(resolved.sequence);
  }
  return {
    ok: true,
    entranceOpen: true,
    pin: resolved.pin,
    sequence: resolved.sequence,
    issuedAt: resolved.issuedAt,
    expiresAt: resolved.expiresAt,
    config: resolved.config,
  };
}

/**
 * Verifies an operator-signed deployment config against durable monotonic `deploymentConfigSequence` storage,
 * persisting sequence advances before opening/updating the active order payment pin. Fails closed on any
 * verification error, storage read/write error, or concurrent higher-sequence rollback race.
 */
export async function applySignedDeploymentConfigWithStore(
  raw: string,
  store: DeploymentConfigSequenceStore,
  options: Omit<SignedDeploymentConfigOptions, 'lastSequence' | 'keepSequence'> = {},
): Promise<SignedDeploymentConfigResult> {
  let storedSequence: number;
  try {
    storedSequence = await store.loadDeploymentConfigSequence();
  } catch {
    const code: DeploymentConfigFailureCode = 'DEPLOYMENT_CONFIG_SHAPE';
    const reason = 'Failed to load persisted deployment config sequence.';
    activeDeploymentConfig = {status: 'closed', code, reason, sequence: activeDeploymentConfig.sequence};
    return {ok: false, entranceOpen: false, code, reason};
  }
  if (!isNonNegativeSafeInt(storedSequence)) {
    const code: DeploymentConfigFailureCode = 'DEPLOYMENT_CONFIG_SHAPE';
    const reason = 'Persisted deployment config sequence is invalid.';
    activeDeploymentConfig = {status: 'closed', code, reason, sequence: activeDeploymentConfig.sequence};
    return {ok: false, entranceOpen: false, code, reason};
  }

  const effectiveLastSequence = Math.max(storedSequence, activeDeploymentConfig.sequence);
  const resolved = resolveOrderPaymentPin({
    signedConfig: raw,
    operator: options.operator,
    allowedAbiSha256: options.allowedAbiSha256,
    now: options.now,
    lastSequence: effectiveLastSequence,
  });

  if (!resolved.ok || resolved.source !== 'signed') {
    const code: DeploymentConfigFailureCode = resolved.ok ? 'DEPLOYMENT_CONFIG_SHAPE' : resolved.code;
    const reason = resolved.ok ? deploymentConfigFailureReason('DEPLOYMENT_CONFIG_SHAPE') : resolved.reason;
    activeDeploymentConfig = {status: 'closed', code, reason, sequence: effectiveLastSequence};
    return {ok: false, entranceOpen: false, code, reason};
  }

  if (resolved.sequence > storedSequence) {
    let persistedSequence: number;
    try {
      persistedSequence = await store.keepDeploymentConfigSequence(resolved.sequence);
    } catch {
      const code: DeploymentConfigFailureCode = 'DEPLOYMENT_CONFIG_ROLLBACK';
      const reason = 'Failed to persist deployment config sequence.';
      activeDeploymentConfig = {status: 'closed', code, reason, sequence: effectiveLastSequence};
      return {ok: false, entranceOpen: false, code, reason};
    }
    if (!isNonNegativeSafeInt(persistedSequence) || persistedSequence > resolved.sequence) {
      const code: DeploymentConfigFailureCode = 'DEPLOYMENT_CONFIG_ROLLBACK';
      const reason = deploymentConfigFailureReason(code);
      const watermark = isNonNegativeSafeInt(persistedSequence)
        ? Math.max(effectiveLastSequence, persistedSequence)
        : effectiveLastSequence;
      activeDeploymentConfig = {status: 'closed', code, reason, sequence: watermark};
      return {ok: false, entranceOpen: false, code, reason};
    }
  }

  activeDeploymentConfig = {
    status: 'verified',
    pin: resolved.pin,
    sequence: resolved.sequence,
    issuedAt: resolved.issuedAt,
    expiresAt: resolved.expiresAt,
  };
  return {
    ok: true,
    entranceOpen: true,
    pin: resolved.pin,
    sequence: resolved.sequence,
    issuedAt: resolved.issuedAt,
    expiresAt: resolved.expiresAt,
    config: resolved.config,
  };
}

/** Current status of the signed deployment config trust anchor (including explicit closed reason when rejected). */
export function orderPaymentEntranceState(): OrderPaymentEntranceState {
  if (activeDeploymentConfig.status === 'verified') {
    return {
      status: 'verified',
      entranceOpen: true,
      pin: activeDeploymentConfig.pin,
      sequence: activeDeploymentConfig.sequence,
      issuedAt: activeDeploymentConfig.issuedAt,
      expiresAt: activeDeploymentConfig.expiresAt,
    };
  }
  if (activeDeploymentConfig.status === 'closed') {
    return {
      status: 'closed',
      entranceOpen: false,
      code: activeDeploymentConfig.code,
      reason: activeDeploymentConfig.reason,
      sequence: activeDeploymentConfig.sequence,
    };
  }
  const fallback = validateOrderPaymentPin(approvedOrderPayment);
  return {
    status: 'unset',
    entranceOpen: Boolean(fallback),
    ...(fallback ? {pin: fallback} : {}),
    sequence: activeDeploymentConfig.sequence,
  };
}

/** Resets in-memory signed deployment config state back to unset (for tests or clean session teardown). */
export function resetSignedDeploymentConfig(): void {
  activeDeploymentConfig = {status: 'unset', sequence: 0};
}

/** The pin as the app uses it, or undefined when a part is not what a release may bind or signed config failed closed. */
export function orderPaymentPin(pin: OrderPaymentPin | undefined = approvedOrderPayment): OrderPaymentPin | undefined {
  if (pin === approvedOrderPayment) {
    if (activeDeploymentConfig.status === 'closed') return undefined;
    if (activeDeploymentConfig.status === 'verified') return activeDeploymentConfig.pin;
  }
  return validateOrderPaymentPin(pin);
}

/** A store's record in the order contract, as the chain holds it. */
export type MerchantRecord = {signer: string; beneficiary: string; keyVersion: number; beneficiaryVersion: number;
  /** Seconds the store has to confirm an order (`confirmWindow` of the contract's merchant record). */
  confirmWindow: number;
  /** Seconds after payment within which the store must deliver, else the buyer may take the order back (`deliveryWindow`). */
  deliveryWindow: number};

export type PaymentTrustCode =
  /** The chain could not be read, or what it answered is not this contract. Nothing can be paid now. */
  | 'CHAIN_UNREADABLE'
  /** The contract of this build is not for the token of this build. */
  | 'CONTRACT_MISMATCH'
  /** The contract holds no such merchant, or the governor switched it off. */
  | 'MERCHANT_UNKNOWN';
export class PaymentTrustError extends Error {
  constructor(readonly code: PaymentTrustCode) { super(`ORDER_PAYMENT_${code}`); }
}

function words(result: unknown, count: number): string[] {
  if (typeof result !== 'string' || !new RegExp(`^0x[0-9a-f]{${count * 64}}$`).test(result)) throw new PaymentTrustError('CHAIN_UNREADABLE');
  return Array.from({length: count}, (_, index) => result.slice(2 + index * 64, 66 + index * 64));
}
const addressWord = (word: string) => {
  if (!/^0{24}/.test(word)) throw new PaymentTrustError('CHAIN_UNREADABLE');
  return '0x' + word.slice(24);
};
const windowWord = (word: string) => {
  const value = BigInt('0x' + word);
  if (value > 0xffffffffn) throw new PaymentTrustError('CHAIN_UNREADABLE');
  return Number(value);
};
const versionWord = (word: string) => {
  const value = BigInt('0x' + word);
  if (value > BigInt(Number.MAX_SAFE_INTEGER)) throw new PaymentTrustError('CHAIN_UNREADABLE');
  return Number(value);
};

/**
 * Reads `merchants[merchantId]` and the contract's token from the pinned contract, at one finalized block of the
 * chain whose genesis block is `genesis`. The server chooses nothing here but the merchant number.
 */
export async function readMerchantRecord(rpc: EvmRpc, genesis: string, pin: OrderPaymentPin, merchantId: string): Promise<MerchantRecord> {
  if (!merchantNumber.test(merchantId) || /^0+$/.test(merchantId) || !address.test(pin.contract) || !address.test(pin.asset))
    throw new PaymentTrustError('MERCHANT_UNKNOWN');
  let token: string[], merchant: string[];
  try {
    await checkEvmNetwork(rpc, String(pin.chain) as '8283', genesis);
    const block = await rpc('eth_getBlockByNumber', ['finalized', false]) as {hash?: unknown} | null;
    if (typeof block?.hash !== 'string' || !/^0x[0-9a-f]{64}$/.test(block.hash)) throw new PaymentTrustError('CHAIN_UNREADABLE');
    const at = {blockHash: block.hash, requireCanonical: true};
    token = words(await rpc('eth_call', [{to: pin.contract, data: '0x' + assetCall}, at]), 1);
    merchant = words(await rpc('eth_call', [{to: pin.contract, data: '0x' + merchantsCall + merchantId}, at]), 7);
  } catch (error) {
    throw error instanceof PaymentTrustError ? error : new PaymentTrustError('CHAIN_UNREADABLE');
  }
  if (addressWord(token[0]) !== pin.asset) throw new PaymentTrustError('CONTRACT_MISMATCH');
  const [signer, beneficiary] = [addressWord(merchant[0]), addressWord(merchant[1])];
  const [keyVersion, beneficiaryVersion] = [versionWord(merchant[2]), versionWord(merchant[3])];
  const active = BigInt('0x' + merchant[6]);
  if (active > 1n) throw new PaymentTrustError('CHAIN_UNREADABLE');
  if (active !== 1n || /^0x0+$/.test(signer) || /^0x0+$/.test(beneficiary) || keyVersion < 1 || beneficiaryVersion < 1)
    throw new PaymentTrustError('MERCHANT_UNKNOWN');
  return {signer, beneficiary, keyVersion, beneficiaryVersion, confirmWindow: windowWord(merchant[4]), deliveryWindow: windowWord(merchant[5])};
}

const pinned = new WeakSet<CommercePaymentProfile>();
/** Whether this policy came from the build and the chain, not from a store registration. */
export const isPinnedPolicy = (policy: CommercePaymentProfile | undefined): boolean => !!policy && pinned.has(policy);

/**
 * The payment policy of one store for a phone without a registration: the pin of this build and the merchant
 * record read from its contract. The cap of one payment is the board's own (30,000,000 of its units).
 */
export function pinnedPolicy(pin: OrderPaymentPin, merchantId: string, record: MerchantRecord): CommercePaymentProfile {
  const abi = (pin as OrderPaymentPin & {abiSha256?: unknown}).abiSha256;
  if (abi !== undefined && !isAllowedOrderPaymentAbi(abi, pin.token !== undefined)) {
    throw new PaymentTrustError('CONTRACT_MISMATCH');
  }
  const policy = paymentProfile(JSON.stringify({payment: {
    chain: pin.chain, contract: pin.contract, asset: pin.asset, ...(pin.token ? {token: pin.token} : {}), ...(pin.rpc ? {rpc: pin.rpc} : {}),
    abiSha256: pin.token ? namedTokenAbiSha256 : orderEscrowAbiSha256, merchantId, ...record,
    maxBaseUnits: fromBoard(30_000_000n, paymentToken(pin)).toString(),
  }}));
  if (!policy) throw new PaymentTrustError('MERCHANT_UNKNOWN');
  pinned.add(policy);
  return policy;
}

/**
 * What a store's menu is shown with before the chain is read: the contract and token of the build, and nobody to pay.
 * It is not a pinned policy, so no quote verifies against it. `confirmPolicy` makes the pinned policy of the same
 * store from it; this object stays as it is.
 */
export function unconfirmedPolicy(pin: OrderPaymentPin, merchantId: string | undefined): CommercePaymentProfile {
  const nobody = '0x' + '0'.repeat(40);
  return {chain: pin.chain, contract: pin.contract, asset: pin.asset, ...(pin.token ? {token: pin.token} : {}), ...(pin.rpc ? {rpc: pin.rpc} : {}),
    abiSha256: pin.token ? namedTokenAbiSha256 : orderEscrowAbiSha256, merchantId: merchantId ?? '0'.repeat(64), signer: nobody, beneficiary: nobody,
    keyVersion: 0, beneficiaryVersion: 0, maxBaseUnits: fromBoard(30_000_000n, paymentToken(pin)).toString()};
}

/**
 * The pinned policy of an unconfirmed policy's merchant, with the record the contract holds. It is a new object: the
 * unconfirmed one is not changed, so a screen that holds it is drawn again with the new one, not altered under it.
 */
export function confirmPolicy(policy: CommercePaymentProfile, pin: OrderPaymentPin, record: MerchantRecord): CommercePaymentProfile {
  // The placeholder number of a store that named none is nobody's.
  if (/^0+$/.test(policy.merchantId)) throw new PaymentTrustError('MERCHANT_UNKNOWN');
  const checked = pinnedPolicy(pin, policy.merchantId, record);
  if (checked.contract !== policy.contract || checked.asset !== policy.asset) throw new PaymentTrustError('CONTRACT_MISMATCH');
  return checked;
}

/**
 * Checks a quote from the entrance against a pinned policy before any screen or board uses it: the merchant
 * signature of the on-chain signer, and the chain, contract, token, beneficiary, merchant number and versions.
 * It must be an order-contract quote for the board's own account (not a rented payer).
 */
export function verifyPinnedQuote(quote: CommerceQuote, order: CommerceOrder, policy: CommercePaymentProfile, now: number,
  expected: {branch: string; sale: string}): VerifiedCommercePayment {
  if (!isPinnedPolicy(policy)) throw new Error('PAYMENT_PROFILE');
  if (quote.saleRef !== expected.sale || order.id !== expected.sale || quote.branchRef !== expected.branch) throw new Error('PAYMENT_ORDER_STATE');
  const payment = prepareCommercePayment(quote, order, policy, now, expected.branch);
  if (payment.bytes[quoteV2Layout.modeOffset + 31] !== quoteV2Layout.escrowMode || payment.payerRole !== 'owner')
    throw new Error('PAYMENT_QUOTE_MISMATCH');
  return payment;
}
