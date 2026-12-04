// One read of the phone's approximate position for the travel finder. The position is returned to
// the caller and kept nowhere: not here, not in storage.
import {PermissionsAndroid, Platform} from 'react-native';
import {locationAnswer, type Consent} from '../legal/consent.ts';
import DeviceLocation, {type Spec} from '../specs/NativeDeviceLocation.ts';

export type LocationFailure = 'no-consent' | 'permission-denied' | 'unavailable' | 'timeout' | 'invalid';
export type DevicePosition = {latitude: number; longitude: number; accuracyMeters: number; at: number};
export type LocationResult = ({ok: true} & DevicePosition) | {ok: false; reason: LocationFailure};

/** The native module and the phone's permission prompt, injectable so tests need no device. */
export type LocationDeps = {
  module?: Pick<Spec, 'getCurrentPosition'> | null;
  permissions?: {request(): Promise<boolean>};
  timeoutMs?: number;
};

/** How long a read may take before the app stops waiting. */
export const locationTimeoutMs = 10_000;
/** The JS side waits a little longer than the native side so the typed native error wins. */
const nativeGraceMs = 1_000;

const nativeCodes: Record<string, LocationFailure> = {
  TIMEOUT: 'timeout', PERMISSION_DENIED: 'permission-denied', UNAVAILABLE: 'unavailable',
};

const androidPermissions = {
  async request() {
    if (Platform.OS !== 'android') return false;
    const answer = await PermissionsAndroid.request(PermissionsAndroid.PERMISSIONS.ACCESS_COARSE_LOCATION);
    return answer === PermissionsAndroid.RESULTS.GRANTED;
  },
};

/** True when this build has the native reader at all. */
export const locationSupported = (deps: LocationDeps = {}) => (deps.module === undefined ? DeviceLocation : deps.module) != null;

function readPosition(raw: unknown): DevicePosition | undefined {
  if (typeof raw !== 'string') return undefined;
  let value: Partial<Record<keyof DevicePosition, unknown>>;
  try { value = JSON.parse(raw); } catch { return undefined; }
  const {latitude, longitude, accuracyMeters, at} = value ?? {};
  if (typeof latitude !== 'number' || typeof longitude !== 'number' || typeof accuracyMeters !== 'number' || typeof at !== 'number') return undefined;
  if (!Number.isFinite(latitude) || !Number.isFinite(longitude) || !Number.isFinite(accuracyMeters) || !Number.isFinite(at)) return undefined;
  if (latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 || accuracyMeters < 0) return undefined;
  return {latitude, longitude, accuracyMeters, at};
}

/**
 * Reads the current position once. Nothing is asked of the phone unless the location agreement
 * is present in its current edition in `consents`. Never throws; every failure is a typed result.
 */
export async function readDeviceLocation(consents: Consent[] | undefined, deps: LocationDeps = {}): Promise<LocationResult> {
  if (locationAnswer(consents) !== 'agreed') return {ok: false, reason: 'no-consent'};
  const native = deps.module === undefined ? DeviceLocation : deps.module;
  if (!native) return {ok: false, reason: 'unavailable'};
  const timeoutMs = deps.timeoutMs ?? locationTimeoutMs;
  try {
    if (!await (deps.permissions ?? androidPermissions).request()) return {ok: false, reason: 'permission-denied'};
  } catch {
    return {ok: false, reason: 'permission-denied'};
  }
  let timer: ReturnType<typeof setTimeout> | undefined;
  const stalled = new Promise<'timeout'>(resolve => { timer = setTimeout(() => resolve('timeout'), timeoutMs + nativeGraceMs); });
  try {
    const answer = await Promise.race([native.getCurrentPosition(timeoutMs), stalled]);
    if (answer === 'timeout') return {ok: false, reason: 'timeout'};
    const position = readPosition(answer);
    return position ? {ok: true, ...position} : {ok: false, reason: 'invalid'};
  } catch (error) {
    const code = (error as {code?: unknown} | null)?.code;
    return {ok: false, reason: (typeof code === 'string' && nativeCodes[code]) || 'unavailable'};
  } finally {
    clearTimeout(timer);
  }
}
