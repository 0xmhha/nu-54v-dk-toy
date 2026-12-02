// The phone has one Bluetooth link to a board, and the session that connects last has it (ownerSession.ts). Each time
// the link goes to a session that did not hold it, a turn is counted. Whatever opens sessions one after another (a
// search of several boards, pickupBoard.ts) reads the count to learn that another request took the link, after which
// it must open nothing more. Kept apart from the session, so that it is the same count whatever stands in for one.
import {defaultSimV2Endpoints, SimV2BridgeClient, type SimV2BridgeOptions} from './simV2Bridge.ts';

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

let simV2DevConfig: SimV2DevConfig = {
  enabled: false,
  ...defaultSimV2Endpoints(),
};

/** Enables or disables optional local dev V2 hardware simulator discovery. Production BLE path is untouched when disabled. */
export function configureSimV2DevBridge(config: Partial<SimV2DevConfig>): SimV2DevConfig {
  simV2DevConfig = {
    enabled: config.enabled ?? simV2DevConfig.enabled,
    wsUrl: config.wsUrl ?? simV2DevConfig.wsUrl,
    httpBase: config.httpBase ?? simV2DevConfig.httpBase,
  };
  return {...simV2DevConfig};
}

export function getSimV2DevConfig(): SimV2DevConfig {
  return {...simV2DevConfig};
}

export function isSimV2Handle(handle: string | undefined): boolean {
  return handle === SIM_V2_DEVICE_HANDLE;
}

export function createDevSimV2Bridge(options?: SimV2BridgeOptions): SimV2BridgeClient {
  return new SimV2BridgeClient({
    wsUrl: simV2DevConfig.wsUrl,
    httpBase: simV2DevConfig.httpBase,
    ...options,
  });
}

/**
 * Probes the configured dev simulator bridge (`/healthz`) when dev simulator mode is enabled.
 * Returns a discoverable board entry (`{address: SIM_V2_DEVICE_HANDLE, name}`) or `undefined` when disabled/offline.
 */
export async function discoverSimV2Board(
  options?: SimV2BridgeOptions,
): Promise<{address: string; name: string} | undefined> {
  if (!simV2DevConfig.enabled && !options?.httpBase && !options?.wsUrl) return undefined;
  const client = createDevSimV2Bridge(options);
  try {
    const health = await client.healthz();
    if (!health.ok) return undefined;
    return {
      address: SIM_V2_DEVICE_HANDLE,
      name: `NU54-SIM-V2 (${health.hwUid.slice(0, 8)})`,
    };
  } catch {
    return undefined;
  } finally {
    client.close();
  }
}
