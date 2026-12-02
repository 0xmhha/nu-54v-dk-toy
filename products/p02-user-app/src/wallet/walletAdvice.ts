import {useEffect, useRef, useState} from 'react';
import {
  paymentToken,
  readNetworkList,
  type CommercePaymentProfile,
  type DeploymentConfig,
  type NetworkList,
} from '@nu54/protocol';
import type {OrderPaymentPin} from '../merchant/customerEntranceDeployment.ts';
import {
  applySignedDeploymentConfig,
  deploymentConfigToPin,
  orderPaymentEntranceState,
  orderPaymentPin,
  type SignedDeploymentConfigResult,
} from '../merchant/orderPaymentTrust.ts';
import {ordersWithoutRegistration} from '../merchant/orderRoute.ts';
import {NETWORK} from '../setup/network.ts';
import {credential} from './BoardLife.tsx';
import {checkServer, networkRows, type Exchange} from './networks.ts';
import {readEndpoint, readProfiles, type ReadProfileId, type ReadProfileState} from './readProfiles.ts';
import {registeredStore} from './registeredStore.ts';
import {storeOf, storeToken} from './tokens.ts';
import type {WalletAdvice} from './WalletTab.tsx';

/** The operator's names of the networks that have no EVM chain ID. */
const listed: Record<string, ReadProfileId> = {'bitcoin-signet': 'btc', 'solana-devnet': 'sol', 'xrpl-testnet': 'xrp'};

/** What a verified operator list says about the networks this app knows. It cannot add one or change what one is. */
export function fromOperator(list: NetworkList): WalletAdvice {
  const advice: Required<Pick<WalletAdvice, 'operator' | 'pages' | 'listed'>> = {operator: {}, pages: {}, listed: {}};
  const page = (value?: string) => { try { return value && readEndpoint(value); } catch { return undefined; } };
  for (const row of list.networks) {
    const id = row.id ? listed[row.id] : (Object.keys(readProfiles) as ReadProfileId[]).find(key => {
      const profile = readProfiles[key];
      return 'evm' in profile && profile.evm === String(row.chainId);
    });
    const server = page(row.rpc);
    if (!id || !server) continue;
    advice.operator[id] = server;
    const explorer = page(row.explorer), gasCoin = page(row.gasCoinUrl);
    if (explorer || gasCoin) advice.pages[id] = {...(explorer ? {explorer} : {}), ...(gasCoin ? {gasCoin} : {})};
    if (row.tokens?.length) advice.listed[id] = row.tokens.map(({address, symbol, decimals}) => ({address, symbol, decimals}));
  }
  return advice;
}

/** Verified deployment configuration inputs that `buildAdvice` can forward to the wallet. */
export type BuildAdviceInput = OrderPaymentPin | DeploymentConfig | SignedDeploymentConfigResult;

/** Loader and verification options for operator-signed deployment config alongside signed network list. */
export type DeploymentConfigAdviceOptions = {
  /** Fetches either a raw signed envelope JSON or a P05 `deployment.config` HTTP JSON reply. */
  loadDeploymentConfig: () => Promise<string>;
  /** Trusted operator address; defaults to NETWORK.operator. */
  operator?: string;
  /** Optional ABI SHA-256 allowlist; defaults to OrderEscrow ABIs. */
  allowedAbiSha256?: readonly string[];
  /** Last persisted deployment config sequence (defaults to 0). */
  deploymentConfigSequence?: number;
  /** Persists a newly accepted higher deployment config sequence monotonically. */
  keepDeploymentConfigSequence?: (sequence: number) => void;
  /** Optional clock source in unix seconds (defaults to current wall-clock seconds). */
  now?: () => number;
  /** Optional callback notified whenever signed deployment config verification succeeds or fails closed. */
  onDeploymentConfig?: (result: SignedDeploymentConfigResult) => void;
  /** Optional cancellation signal so stale in-flight fetches do not mutate state after unmount. */
  signal?: AbortSignal;
};

export type LoadedDeploymentConfigAdvice = {
  result: SignedDeploymentConfigResult;
  advice: WalletAdvice | undefined;
};

function adviceFromPin(pin: OrderPaymentPin): WalletAdvice {
  return {
    ...(pin.rpc ? {store: pin.rpc} : {}),
    signed: [storeToken(pin as unknown as CommercePaymentProfile)],
    registered: {asset: pin.asset.toLowerCase(), token: paymentToken(pin)},
  };
}

function isSignedDeploymentConfigResult(value: BuildAdviceInput): value is SignedDeploymentConfigResult {
  return 'ok' in value && typeof value.ok === 'boolean';
}

function isDeploymentConfig(value: BuildAdviceInput): value is DeploymentConfig {
  return 'chainId' in value && 'abiSha256' in value && 'sequence' in value;
}

/**
 * Unwraps either a P05 `deployment.config` HTTP reply (`{"status":"ok","deploymentConfig":{"payload":...,"signature":...}}`)
 * or returns a raw signed envelope JSON unchanged. Malformed wrappers are rejected so verification fails closed.
 */
export function unwrapDeploymentConfigRaw(raw: string): string {
  if (typeof raw !== 'string') return '';
  try {
    const parsed: unknown = JSON.parse(raw);
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed) && Object.hasOwn(parsed, 'deploymentConfig')) {
      const record = parsed as Record<string, unknown>;
      const keys = Object.keys(record);
      if (
        keys.length === 2 &&
        record.status === 'ok' &&
        record.deploymentConfig &&
        typeof record.deploymentConfig === 'object' &&
        !Array.isArray(record.deploymentConfig)
      ) {
        return JSON.stringify(record.deploymentConfig);
      }
      return '{}';
    }
  } catch {
    // Non-JSON raw text is passed through so readDeploymentConfig fails closed with DEPLOYMENT_CONFIG_SHAPE.
  }
  return raw;
}

/**
 * What a build that orders from store pages knows without any registration: the token of the verified order contract
 * (signed deployment config or build default) is the one a board pays in, and the contract's read server is where
 * its chain is asked. Undefined when no contract is bound or when a signed deployment config failed closed.
 */
export function buildAdvice(deployment?: BuildAdviceInput): WalletAdvice | undefined {
  if (deployment !== undefined) {
    if (isSignedDeploymentConfigResult(deployment)) {
      return deployment.ok ? adviceFromPin(deployment.pin) : undefined;
    }
    if (isDeploymentConfig(deployment)) {
      const converted = deploymentConfigToPin(deployment);
      return converted.ok ? adviceFromPin(converted.pin) : undefined;
    }
    const checked = orderPaymentPin(deployment);
    return checked ? adviceFromPin(checked) : undefined;
  }
  const state = orderPaymentEntranceState();
  if (state.status === 'closed') return undefined;
  if (state.status === 'verified') return adviceFromPin(state.pin);
  const pin = ordersWithoutRegistration() ? orderPaymentPin() : undefined;
  return pin ? adviceFromPin(pin) : undefined;
}

/**
 * Loads, verifies, and applies an operator-signed deployment config and builds wallet advice from it.
 * Any fetch error or verification error fails closed (closes `orderPaymentPin()` and returns `advice: undefined`).
 */
export async function loadDeploymentConfigAdvice(
  options: DeploymentConfigAdviceOptions,
): Promise<LoadedDeploymentConfigAdvice> {
  let raw: string;
  try {
    raw = await options.loadDeploymentConfig();
  } catch {
    if (options.signal?.aborted) {
      return {
        result: {
          ok: false,
          entranceOpen: false,
          code: 'DEPLOYMENT_CONFIG_SHAPE',
          reason: 'Deployment config load was cancelled.',
        },
        advice: undefined,
      };
    }
    const result = applySignedDeploymentConfig('', {
      operator: options.operator,
      allowedAbiSha256: options.allowedAbiSha256,
      now: options.now ? options.now() : Math.floor(Date.now() / 1000),
      lastSequence: options.deploymentConfigSequence,
    });
    options.onDeploymentConfig?.(result);
    return {result, advice: undefined};
  }
  if (options.signal?.aborted) {
    return {
      result: {
        ok: false,
        entranceOpen: false,
        code: 'DEPLOYMENT_CONFIG_SHAPE',
        reason: 'Deployment config load was cancelled.',
      },
      advice: undefined,
    };
  }
  const unwrapped = unwrapDeploymentConfigRaw(raw);
  const result = applySignedDeploymentConfig(unwrapped, {
    operator: options.operator,
    allowedAbiSha256: options.allowedAbiSha256,
    now: options.now ? options.now() : Math.floor(Date.now() / 1000),
    lastSequence: options.deploymentConfigSequence,
    keepSequence: options.keepDeploymentConfigSequence,
  });
  options.onDeploymentConfig?.(result);
  return {result, advice: result.ok ? buildAdvice(result) : undefined};
}

/**
 * Servers and tokens others named for this phone: the store registration's StableNet server and the one token
 * the board's firmware signs, the operator's signed network list, and optionally the operator's signed
 * deployment config. `round` changes when the registration or config may have.
 */
export function useWalletAdvice(
  active: boolean,
  round: unknown,
  sequence: number,
  keepSequence: (value: number) => void,
  deploymentConfig?: DeploymentConfigAdviceOptions,
): WalletAdvice | undefined {
  const [store, setStore] = useState<WalletAdvice>(), [operator, setOperator] = useState<WalletAdvice>();
  const latest = useRef({sequence, keepSequence, deploymentConfig});
  latest.current = {sequence, keepSequence, deploymentConfig};
  const asked = useRef(0);
  useEffect(() => {
    if (!active) return;
    let live = true;
    const controller = new AbortController();
    const same = (next: WalletAdvice) => (old?: WalletAdvice) => JSON.stringify(old) === JSON.stringify(next) ? old : next;
    const run = async (): Promise<void> => {
      let enrolled: Awaited<ReturnType<typeof credential>> | undefined;
      try {
        enrolled = await credential();
      } catch {
        enrolled = undefined;
      }
      if (!live) return;
      if (enrolled) {
        const {client, policy} = enrolled;
        setStore(same({...(policy.rpc ? {store: policy.rpc} : {}), signed: [storeToken(policy)], registered: storeOf(policy)}));
        if (Date.now() - asked.current >= 600_000) {
          asked.current = Date.now();
          try {
            // A list that is missing, unsigned, expired or older than one seen before leaves the other servers in use.
            const list = readNetworkList(
              await client.networkList(),
              {operator: NETWORK.operator},
              Math.floor(Date.now() / 1000),
              latest.current.sequence,
            );
            if (live) setOperator(same(fromOperator(list)));
            if (list.sequence > latest.current.sequence) latest.current.keepSequence(list.sequence);
          } catch {
            // An unreadable, unsigned, expired, or older network list leaves the other servers in use.
          }
        }
        const configOpts = latest.current.deploymentConfig;
        if (configOpts && live) {
          await loadDeploymentConfigAdvice({...configOpts, signal: controller.signal});
        }
        return;
      }
      // A store with another contract still names the token of its amounts.
      const registered = await registeredStore().catch(() => undefined);
      if (!live) return;
      const configOpts = latest.current.deploymentConfig;
      if (registered) {
        if (configOpts) {
          await loadDeploymentConfigAdvice({...configOpts, signal: controller.signal});
        }
        if (live) setStore(old => old ?? {registered});
        return;
      }
      if (configOpts) {
        const {result, advice} = await loadDeploymentConfigAdvice({...configOpts, signal: controller.signal});
        if (!live) return;
        if (result.ok && advice) {
          setStore(same(advice));
        } else {
          // Fail closed: clear any stale advice when signed deployment config verification fails.
          setStore(same({}));
        }
        return;
      }
      if (orderPaymentEntranceState().status === 'closed') {
        if (live) setStore(same({}));
      } else {
        const build = buildAdvice();
        if (live) setStore(old => build ? same(build)(old) : old ?? {});
      }
    };
    run().catch(() => {});
    return () => {
      live = false;
      controller.abort();
    };
  }, [active, round]);
  const [merged, setMerged] = useState<WalletAdvice>();
  useEffect(() => { if (store) setMerged({...operator, ...store}); }, [store, operator]);
  return merged;
}

/** Whether the server of the board's network answers, asked while `active`. */
export function useBoardServer(active: boolean, state: ReadProfileState | undefined, advice: WalletAdvice | undefined, exchange: Exchange | undefined) {
  const row = networkRows(state, advice).find(item => item.key === 'stable')!;
  const [health, setHealth] = useState<{server: string; ok: boolean}>();
  const server = row.server;
  useEffect(() => {
    if (!active || !exchange) return;
    let live = true;
    const ask = () => checkServer({key: 'stable'}, server, exchange).then(() => true, () => false).then(ok => { if (live) setHealth({server, ok}); });
    ask();
    const timer = setInterval(ask, 60_000);
    return () => { live = false; clearInterval(timer); };
  }, [active, server, exchange]);
  return health?.server === server ? (health.ok ? 'ok' : 'failed') : undefined;
}
