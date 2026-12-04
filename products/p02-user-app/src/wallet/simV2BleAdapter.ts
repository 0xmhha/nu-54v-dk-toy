import {fromBase64, toBase64} from '@nu54/protocol';
import type {Spec as NativeBLE} from '../specs/NativeRenterBle.ts';
import {getSimV2DevConfig, isSimV2Handle} from './boardLink.ts';

const DEV_LOOPBACK_HOSTS = new Set(['127.0.0.1', 'localhost', '[::1]', '::1', '10.0.2.2']);
const DEFAULT_CONNECT_TIMEOUT_MS = 5_000;
const SIM_V2_ATT_MTU = 247;
const WS_READY_CONNECTING = 0;
const WS_READY_OPEN = 1;

export interface SimGattWebSocketEvent {
  data?: unknown;
}

export interface SimGattWebSocketLike {
  readonly readyState: number;
  binaryType?: string;
  onopen: ((event?: unknown) => void) | null;
  onmessage: ((event: SimGattWebSocketEvent) => void) | null;
  onerror: ((event?: unknown) => void) | null;
  onclose: ((event?: unknown) => void) | null;
  send(data: ArrayBuffer): void;
  close(code?: number, reason?: string): void;
}

export interface SimV2OwnerBleOptions {
  wsUrl?: string;
  wsFactory?: (url: string) => SimGattWebSocketLike;
  connectTimeoutMs?: number;
}

function defaultWebSocketFactory(url: string): SimGattWebSocketLike {
  const ctor = (globalThis as {WebSocket?: new (target: string) => SimGattWebSocketLike}).WebSocket;
  if (typeof ctor !== 'function') {
    throw new Error('SIM_V2_WEBSOCKET_UNAVAILABLE');
  }
  return new ctor(url);
}

const LOOPBACK_URL_RE =
  /^(https?|wss?):\/\/(\[[0-9a-f:]+\]|[a-z0-9.-]+)(?::([0-9]{1,5}))?(\/[a-zA-Z0-9/_.-]*)?$/i;

function parseLoopbackBase(raw: string): {wsScheme: 'ws:' | 'wss:'; hostPort: string} {
  // Parse with an explicit regex rather than `new URL(...)`: React Native's built-in URL
  // polyfill only matches `^https?://` in `.hostname`, returning `""` for `ws://` / `wss://`.
  const match = LOOPBACK_URL_RE.exec(raw);
  if (!match) {
    throw new Error('SIM_V2_INVALID_HOST');
  }
  const scheme = match[1].toLowerCase();
  const rawHost = match[2];
  const hostname = rawHost.toLowerCase();
  if (!DEV_LOOPBACK_HOSTS.has(hostname)) {
    throw new Error('SIM_V2_INVALID_HOST');
  }
  const portRaw = match[3];
  if (portRaw !== undefined) {
    const portNum = Number(portRaw);
    if (!Number.isInteger(portNum) || portNum < 1 || portNum > 65535) {
      throw new Error('SIM_V2_INVALID_HOST');
    }
  }
  const wsScheme = scheme === 'https' || scheme === 'wss' ? 'wss:' : 'ws:';
  const host = hostname === '::1' ? '[::1]' : rawHost;
  const hostPort = portRaw !== undefined ? `${host}:${portRaw}` : host;
  return {wsScheme, hostPort};
}

/**
 * Derives the `/v2/owner-gatt` WebSocket URL strictly from a loopback/emulator
 * `wsUrl` or `httpBase`, rejecting any non-loopback host.
 */
export function ownerGattWsUrl(config: {wsUrl: string; httpBase: string}): string {
  const wsCandidate = config.wsUrl.trim();
  const httpCandidate = config.httpBase.trim();
  if (!wsCandidate && !httpCandidate) {
    throw new Error('SIM_V2_INVALID_HOST');
  }
  const wsParsed = wsCandidate ? parseLoopbackBase(wsCandidate) : undefined;
  const httpParsed = httpCandidate ? parseLoopbackBase(httpCandidate) : undefined;
  const target = wsParsed ?? httpParsed!;
  return `${target.wsScheme}//${target.hostPort}/v2/owner-gatt`;
}

function extractBinaryBytes(data: unknown): Uint8Array | undefined {
  if (data instanceof ArrayBuffer || Object.prototype.toString.call(data) === '[object ArrayBuffer]') {
    return new Uint8Array(data as ArrayBuffer);
  }
  if (ArrayBuffer.isView(data)) {
    return new Uint8Array(data.buffer, data.byteOffset, data.byteLength);
  }
  return undefined;
}

/**
 * Creates a `__DEV__`-only virtual BLE GATT adapter over WebSocket (`/v2/owner-gatt`),
 * forwarding all non-owner-link `NativeBLE` operations to `fallbackBle`.
 */
export function createSimV2OwnerBle(
  fallbackBle: NativeBLE,
  options?: SimV2OwnerBleOptions,
): NativeBLE {
  if (!__DEV__) return fallbackBle;

  const targetWsUrl = options?.wsUrl?.trim()
    ? (parseLoopbackBase(options.wsUrl.trim()), options.wsUrl.trim())
    : ownerGattWsUrl(getSimV2DevConfig());
  const wsFactory = options?.wsFactory ?? defaultWebSocketFactory;
  const connectTimeoutMs = options?.connectTimeoutMs ?? DEFAULT_CONNECT_TIMEOUT_MS;

  const fragmentListeners = new Set<(base64: string) => void | Promise<void>>();
  const disconnectListeners = new Set<(reason: string) => void | Promise<void>>();

  let activeSocket: SimGattWebSocketLike | null = null;
  let disconnectFired = false;
  let pendingCancel: ((reason: Error) => void) | null = null;

  const detachSocket = (ws: SimGattWebSocketLike) => {
    ws.onopen = null;
    ws.onmessage = null;
    ws.onerror = null;
    ws.onclose = null;
  };

  const closeSocketQuietly = (ws: SimGattWebSocketLike) => {
    detachSocket(ws);
    if (ws.readyState === WS_READY_CONNECTING || ws.readyState === WS_READY_OPEN) {
      try {
        ws.close();
      } catch {
        // Ignore close errors during teardown.
      }
    }
  };

  const fireDisconnectOnce = () => {
    if (disconnectFired) return;
    disconnectFired = true;
    for (const listener of [...disconnectListeners]) {
      try {
        listener('');
      } catch {
        // Keep disconnect fanout resilient to subscriber errors.
      }
    }
  };

  const teardownActiveSocket = (notifyDisconnect: boolean) => {
    const ws = activeSocket;
    activeSocket = null;
    if (ws) {
      closeSocketQuietly(ws);
    }
    if (notifyDisconnect) {
      fireDisconnectOnce();
    }
  };

  const connectOwner: NativeBLE['connectOwner'] = (_address, _service, _rx, _tx) => {
    if (pendingCancel) {
      pendingCancel(new Error('SIM_V2_CONNECT_FAILED'));
      pendingCancel = null;
    }
    if (activeSocket) {
      teardownActiveSocket(false);
    }

    return new Promise<number>((resolve, reject) => {
      let ws: SimGattWebSocketLike;
      try {
        ws = wsFactory(targetWsUrl);
      } catch {
        reject(new Error('SIM_V2_CONNECT_FAILED'));
        return;
      }

      try {
        ws.binaryType = 'arraybuffer';
      } catch {
        // Some WebSocket mocks may treat binaryType as readonly.
      }

      let settled = false;
      const failConnect = (err: Error) => {
        if (settled) return;
        settled = true;
        cleanupConnect();
        closeSocketQuietly(ws);
        reject(err);
      };

      const timer = setTimeout(() => {
        failConnect(new Error('SIM_V2_CONNECT_FAILED'));
      }, connectTimeoutMs);

      const cleanupConnect = () => {
        clearTimeout(timer);
        if (pendingCancel === failConnect) {
          pendingCancel = null;
        }
      };

      pendingCancel = failConnect;

      ws.onopen = () => {
        if (settled) return;
        settled = true;
        cleanupConnect();

        activeSocket = ws;
        disconnectFired = false;

        ws.onmessage = (event: SimGattWebSocketEvent) => {
          if (activeSocket !== ws) return;
          const bytes = extractBinaryBytes(event?.data);
          if (!bytes || bytes.byteLength === 0) return;
          const encoded = toBase64(bytes);
          for (const listener of [...fragmentListeners]) {
            try {
              listener(encoded);
            } catch {
              // Keep fragment stream resilient to subscriber errors.
            }
          }
        };

        ws.onerror = () => {
          if (activeSocket !== ws) return;
          teardownActiveSocket(true);
        };

        ws.onclose = () => {
          if (activeSocket !== ws) return;
          teardownActiveSocket(true);
        };

        resolve(SIM_V2_ATT_MTU);
      };

      ws.onerror = () => {
        failConnect(new Error('SIM_V2_CONNECT_FAILED'));
      };

      ws.onclose = () => {
        failConnect(new Error('SIM_V2_CONNECT_FAILED'));
      };
    });
  };

  const writeFragment: NativeBLE['writeFragment'] = async (base64: string) => {
    const ws = activeSocket;
    if (!ws || ws.readyState !== WS_READY_OPEN) {
      throw new Error('SIM_V2_NOT_CONNECTED');
    }
    const bytes = fromBase64(base64);
    const payload = new Uint8Array(bytes.byteLength);
    payload.set(bytes);
    ws.send(payload.buffer);
  };

  const disconnect: NativeBLE['disconnect'] = async () => {
    if (pendingCancel) {
      pendingCancel(new Error('SIM_V2_CONNECT_FAILED'));
      pendingCancel = null;
    }
    if (activeSocket) {
      teardownActiveSocket(true);
    }
  };

  const onFragment: NativeBLE['onFragment'] = listener => {
    fragmentListeners.add(listener);
    return {
      remove: () => {
        fragmentListeners.delete(listener);
      },
    };
  };

  const onDisconnect: NativeBLE['onDisconnect'] = listener => {
    disconnectListeners.add(listener);
    return {
      remove: () => {
        disconnectListeners.delete(listener);
      },
    };
  };

  return {
    scan: (service, seconds) => fallbackBle.scan(service, seconds),
    stopScan: () => fallbackBle.stopScan(),
    scanOwner: (service, seconds) => fallbackBle.scanOwner(service, seconds),
    bond: (address, passkey) => fallbackBle.bond(address, passkey),
    isBonded: address => fallbackBle.isBonded(address),
    removeBond: address => fallbackBle.removeBond(address),
    connect: (address, service, rx, tx) => fallbackBle.connect(address, service, rx, tx),
    connectOwner,
    writeFragment,
    disconnect,
    randomBytes: n => fallbackBle.randomBytes(n),
    loadDevices: () => fallbackBle.loadDevices(),
    saveDevices: json => fallbackBle.saveDevices(json),
    onScan: listener => fallbackBle.onScan(listener),
    onFragment,
    onDisconnect,
    onBondLost: listener => fallbackBle.onBondLost(listener),
  };
}

/**
 * Resolves the BLE transport for `OwnerSession`: in `__DEV__`, routes `sim-v2-bridge`
 * handles through the virtual WebSocket GATT adapter when dev sim mode is enabled;
 * otherwise (including all Release builds) returns `ble` untouched.
 */
export function resolveOwnerBle(ble: NativeBLE, handle: string): NativeBLE {
  if (!__DEV__) return ble;
  if (!isSimV2Handle(handle)) return ble;
  const cfg = getSimV2DevConfig();
  if (!cfg.enabled) return ble;
  return createSimV2OwnerBle(ble, {wsUrl: ownerGattWsUrl(cfg)});
}
