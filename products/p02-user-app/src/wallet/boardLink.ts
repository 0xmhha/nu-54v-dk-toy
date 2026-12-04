// The phone has one Bluetooth link to a board, and the session that connects last has it (ownerSession.ts). Each time
// the link goes to a session that did not hold it, a turn is counted. Whatever opens sessions one after another (a
// search of several boards, pickupBoard.ts) reads the count to learn that another request took the link, after which
// it must open nothing more. Kept apart from the session, so that it is the same count whatever stands in for one.
import {defaultSimV2Endpoints, SimV2BridgeClient, type SimFetch, type SimV2BridgeOptions} from './simV2Bridge.ts';
import {simV2BridgeUrl} from './simV2BridgeDeployment.ts';

const turns = new WeakMap<object, number>();

/** The number of the last time the link of `ble` changed hands; 0 before any session took it. */
export const boardLinkTurn = (ble: object | null | undefined) => (ble && turns.get(ble)) || 0;

/** Counts the turn in which a session takes the link of `ble`, and returns its number. */
export function nextBoardLinkTurn(ble: object) {
  const turn = boardLinkTurn(ble) + 1;
  turns.set(ble, turn);
  return turn;
}

/** Synthetic device handle for the optional dev-mode V2 hardware simulator bridge (`serve-v2.ts`). */
export const SIM_V2_DEVICE_HANDLE = 'sim-v2-bridge';

export type SimV2DevConfig = {
  enabled: boolean;
  wsUrl: string;
  httpBase: string;
};

export type DiscoveredSimV2Board = {
  address: string;
  name: string;
  window?: boolean;
};

const DEV_LOOPBACK_HOSTS = new Set(['127.0.0.1', 'localhost', '[::1]', '::1', '10.0.2.2']);
const DEV_BRIDGE_PROBE_TIMEOUT_MS = 1_500;

interface DevBridgeGlobals {
  __NU54_SIM_V2_BRIDGE_URL__?: unknown;
}

function emptyDevConfig(): SimV2DevConfig {
  return {enabled: false, wsUrl: '', httpBase: ''};
}

let simV2DevConfig: SimV2DevConfig = __DEV__
  ? {enabled: false, ...defaultSimV2Endpoints()}
  : emptyDevConfig();

const DEV_BRIDGE_URL_RE =
  /^(https?|wss?):\/\/(\[[0-9a-f:]+\]|[a-z0-9.-]+)(?::([0-9]{1,5}))?(\/[a-zA-Z0-9/_.-]*)?$/i;

function parseDevBridgeUrl(raw: unknown): {httpBase: string; wsUrl: string} | undefined {
  if (!__DEV__) return undefined;
  if (typeof raw !== 'string') return undefined;
  const candidate = raw.trim();
  if (!candidate) return undefined;
  // Parse with an explicit regex rather than `new URL(...)`: React Native's built-in URL
  // polyfill only matches `^https?://` in `.hostname`, returning `""` for `ws://` / `wss://`.
  const match = DEV_BRIDGE_URL_RE.exec(candidate);
  if (!match) {
    return undefined;
  }
  const scheme = match[1].toLowerCase();
  const rawHost = match[2];
  const hostname = rawHost.toLowerCase();
  if (!DEV_LOOPBACK_HOSTS.has(hostname)) {
    return undefined;
  }
  const portRaw = match[3];
  if (portRaw !== undefined) {
    const portNum = Number(portRaw);
    if (!Number.isInteger(portNum) || portNum < 1 || portNum > 65535) {
      return undefined;
    }
  }
  const isSecure = scheme === 'https' || scheme === 'wss';
  const httpScheme = isSecure ? 'https:' : 'http:';
  const wsScheme = isSecure ? 'wss:' : 'ws:';
  const host = hostname === '::1' ? '[::1]' : rawHost;
  const hostPort = portRaw !== undefined ? `${host}:${portRaw}` : host;
  const httpBase = `${httpScheme}//${hostPort}`;
  const rawPath = match[4];
  const pathPart = rawPath && rawPath !== '/' ? rawPath : '/v2/sim';
  const wsUrl = `${wsScheme}//${hostPort}${pathPart}`;
  return {httpBase, wsUrl};
}

function readDevBridgeEnvEndpoints(): {httpBase: string; wsUrl: string} | undefined {
  if (!__DEV__) return undefined;
  const envRaw =
    typeof process !== 'undefined' && process.env
      ? process.env.NU54_SIM_V2_BRIDGE_URL
      : undefined;
  const globalRaw = (globalThis as DevBridgeGlobals).__NU54_SIM_V2_BRIDGE_URL__;
  return parseDevBridgeUrl(envRaw ?? globalRaw ?? (simV2BridgeUrl || undefined));
}

function resolveDevBridgeClientOptions(options?: SimV2BridgeOptions): SimV2BridgeOptions | undefined {
  if (!__DEV__) return undefined;
  const envEndpoints = readDevBridgeEnvEndpoints();
  if (!simV2DevConfig.enabled && !envEndpoints && !options?.httpBase && !options?.wsUrl) {
    return undefined;
  }
  return {
    ...(envEndpoints ?? {}),
    ...(simV2DevConfig.enabled ? {httpBase: simV2DevConfig.httpBase, wsUrl: simV2DevConfig.wsUrl} : {}),
    ...options,
  };
}

/** Enables or disables optional local dev V2 hardware simulator discovery. Production BLE path is untouched when disabled. */
export function configureSimV2DevBridge(config: Partial<SimV2DevConfig>): SimV2DevConfig {
  if (!__DEV__) {
    return emptyDevConfig();
  }
  simV2DevConfig = {
    enabled: config.enabled ?? simV2DevConfig.enabled,
    wsUrl: config.wsUrl ?? simV2DevConfig.wsUrl,
    httpBase: config.httpBase ?? simV2DevConfig.httpBase,
  };
  return {...simV2DevConfig};
}

export function getSimV2DevConfig(): SimV2DevConfig {
  if (!__DEV__) {
    return emptyDevConfig();
  }
  const envEndpoints = readDevBridgeEnvEndpoints();
  if (simV2DevConfig.enabled) {
    return {...simV2DevConfig};
  }
  if (envEndpoints) {
    return {enabled: true, ...envEndpoints};
  }
  return {...simV2DevConfig};
}

export function isSimV2Handle(handle: string | undefined): boolean {
  return handle === SIM_V2_DEVICE_HANDLE;
}

export function createDevSimV2Bridge(options?: SimV2BridgeOptions): SimV2BridgeClient {
  const active = getSimV2DevConfig();
  return new SimV2BridgeClient({
    ...(active.wsUrl ? {wsUrl: active.wsUrl} : {}),
    ...(active.httpBase ? {httpBase: active.httpBase} : {}),
    ...options,
  });
}

/**
 * Probes the configured dev simulator bridge (`/healthz`) when dev simulator mode is enabled
 * (via `configureSimV2DevBridge({enabled: true})` or `NU54_SIM_V2_BRIDGE_URL` in `__DEV__`).
 * Returns a discoverable board entry (`{address: SIM_V2_DEVICE_HANDLE, name}`) or `undefined`
 * when disabled, offline, or in Release builds (`__DEV__ === false`).
 */
export async function discoverSimV2Board(
  options?: SimV2BridgeOptions,
): Promise<{address: string; name: string} | undefined> {
  if (!__DEV__) return undefined;
  const clientOptions = resolveDevBridgeClientOptions(options);
  if (!clientOptions) {
    return undefined;
  }
  const client = createDevSimV2Bridge(clientOptions);
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    const timeoutMs = options?.connectTimeoutMs ?? DEV_BRIDGE_PROBE_TIMEOUT_MS;
    const health = await Promise.race([
      client.healthz(),
      new Promise<never>((_resolve, reject) => {
        timer = setTimeout(() => reject(new Error('SIM_V2_PROBE_TIMEOUT')), timeoutMs);
      }),
    ]);
    if (!health.ok) return undefined;
    return {
      address: SIM_V2_DEVICE_HANDLE,
      name: `NU54-SIM-V2 (${health.hwUid.slice(0, 8)})`,
    };
  } catch {
    return undefined;
  } finally {
    if (timer !== undefined) clearTimeout(timer);
    client.close();
  }
}

async function probeSimV2AdvWindow(
  httpBase: string,
  options?: SimV2BridgeOptions,
): Promise<boolean | undefined> {
  if (!__DEV__ || !httpBase) return undefined;
  const fetcher: SimFetch =
    options?.fetchImpl ??
    ((url, init) => fetch(url, init).then(res => ({ok: res.ok, status: res.status, json: () => res.json()})));
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    const timeoutMs = options?.connectTimeoutMs ?? DEV_BRIDGE_PROBE_TIMEOUT_MS;
    const payload = await Promise.race([
      (async () => {
        try {
          const res = await fetcher(`${httpBase.replace(/\/+$/, '')}/v2/sim/adv`, {
            method: 'GET',
            headers: {Accept: 'application/json'},
          });
          if (!res.ok) return undefined;
          return await res.json();
        } catch {
          return undefined;
        }
      })(),
      new Promise<undefined>(resolve => {
        timer = setTimeout(() => resolve(undefined), timeoutMs);
      }),
    ]);
    if (typeof payload !== 'object' || payload === null) return undefined;
    const record = payload as {windowOpen?: unknown; adv?: {windowOpen?: unknown} | null};
    if (typeof record.windowOpen === 'boolean') return record.windowOpen;
    if (record.adv && typeof record.adv === 'object' && typeof record.adv.windowOpen === 'boolean') {
      return record.adv.windowOpen;
    }
    return undefined;
  } catch {
    return undefined;
  } finally {
    if (timer !== undefined) clearTimeout(timer);
  }
}

/**
 * Dev-only convenience wrapper returning simulated BLE advertisement entries for `WalletHome.scan()`.
 * Dead-code-eliminated to an empty list in Release builds (`__DEV__ === false`).
 */
export async function discoverSimV2Devices(
  options?: SimV2BridgeOptions,
): Promise<DiscoveredSimV2Board[]> {
  if (!__DEV__) return [];
  const board = await discoverSimV2Board(options);
  if (!board) return [];
  const clientOptions = resolveDevBridgeClientOptions(options);
  const client = createDevSimV2Bridge(clientOptions);
  try {
    const windowOpen = await probeSimV2AdvWindow(client.httpBase, options);
    return [{...board, window: windowOpen ?? true}];
  } finally {
    client.close();
  }
}
