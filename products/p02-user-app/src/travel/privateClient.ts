import {commerceRequestId, fromBase64} from '@nu54/protocol';
import Native from '../specs/NativeCommerceHttp.ts';

export const opaqueTravelID = /^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/;
export type Purpose =
  | 'location'
  | 'voice'
  | 'transcription'
  | 'recommendation'
  | 'review'
  | 'challenge'
  | 'profile'
  | 'concierge'
  | 'memories'
  | 'memory_journal';
export type TravelPolicy = {
  purpose: Purpose;
  version: number;
  recipient: string;
  maxLifetimeSeconds: number;
  targetRequired: boolean;
};
export type Consent = {
  purpose: Purpose;
  revision: number;
  policyVersion: number;
  recipient: string;
  accepted: boolean;
  object?: string;
  expiresAt: string;
  receipt: string;
};

const limits: Record<Purpose, number> = {
  location: 2592000, voice: 604800, transcription: 2592000,
  recommendation: 1209600, review: 31536000, challenge: 31536000,
  profile: 7776000, concierge: 2592000, memories: 31536000, memory_journal: 31536000,
};

/** Default recipient matching backend DB policies (migration 020) and recordsd --dev. */
export const DEFAULT_TRAVEL_CONSENT_RECIPIENT = 'p09';

const SEVEN_DAYS_SECONDS = 7 * 24 * 3600;
const LOOPBACK_DEV_HOSTS = new Set(['127.0.0.1', 'localhost', '[::1]', '10.0.2.2']);

/**
 * Validates an optional dev/demo origin (`NU54_P09_DEV_ORIGIN`).
 * Accepts HTTPS origins or loopback/Android-emulator HTTP origins only; rejects arbitrary cleartext hosts.
 */
export function parseDevTravelOrigin(raw?: string): string | undefined {
  if (typeof raw !== 'string') return undefined;
  const candidate = raw.trim();
  if (!candidate) return undefined;
  const match = /^(https?):\/\/((?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)*[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?|\[[a-f0-9:]+\])(?::([0-9]{1,5}))?\/?$/i.exec(candidate);
  if (!match) return undefined;
  const scheme = match[1].toLowerCase();
  const host = match[2].toLowerCase();
  const portRaw = match[3];
  if (portRaw !== undefined) {
    const portNum = Number(portRaw);
    if (!Number.isInteger(portNum) || portNum < 1 || portNum > 65535) return undefined;
  }
  if (scheme === 'http' && !LOOPBACK_DEV_HOSTS.has(host)) return undefined;
  const defaultPort = scheme === 'https' ? 443 : 80;
  const port = portRaw !== undefined && Number(portRaw) !== defaultPort ? `:${Number(portRaw)}` : '';
  return `${scheme}://${host}${port}`;
}

/** Caps consent lifetime cleanly to `min(7d, maxLifetimeSeconds - 60s)` (minimum 60s). */
export function computeConsentExpiry(maxLifetimeSeconds?: number, nowMs: number = Date.now()): string {
  const safeMax =
    typeof maxLifetimeSeconds === 'number' && Number.isFinite(maxLifetimeSeconds) && maxLifetimeSeconds > 0
      ? Math.max(60, Math.floor(maxLifetimeSeconds) - 60)
      : SEVEN_DAYS_SECONDS;
  const lifetimeSec = Math.max(60, Math.min(SEVEN_DAYS_SECONDS, safeMax));
  return new Date(nowMs + lifetimeSec * 1000).toISOString();
}

/**
 * Computes a recommendation expiry timestamp that is guaranteed strictly earlier than the active consent's
 * `expiresAt`, preventing server-side clock-skew / equal-boundary rejections.
 */
export function computeRecommendationExpiresAt(consentExpiresAt?: string, nowMs: number = Date.now()): string {
  const desiredMs = nowMs + 24 * 3600_000;
  if (!consentExpiresAt) return new Date(desiredMs).toISOString();
  const consentMs = Date.parse(consentExpiresAt);
  if (!Number.isFinite(consentMs)) return new Date(desiredMs).toISOString();
  const strictCeiling = consentMs - 60_000;
  if (strictCeiling > nowMs + 1000) {
    return new Date(Math.min(desiredMs, strictCeiling)).toISOString();
  }
  return new Date(Math.max(nowMs + 1000, consentMs - 1000)).toISOString();
}

/** Generates a standards-compliant UUIDv4 request key without requiring native transport. */
export function makeTravelRequestUuid(): string {
  const bytes = new Uint8Array(16);
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(bytes);
  } else {
    for (let i = 0; i < 16; i++) {
      bytes[i] = Math.floor(Math.random() * 256);
    }
  }
  bytes[6] = 64 + (bytes[6] % 16);
  bytes[8] = 128 + (bytes[8] % 64);
  const h = Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('');
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

let devTravelBaseUrl: string | undefined;

/** Configures an optional local dev HTTP base URL (`recordsd --dev`, e.g. http://127.0.0.1:8091). */
export function configureTravelDevBaseUrl(url?: string): void {
  devTravelBaseUrl = url ? url.trim().replace(/\/+$/, '') : undefined;
}

export function getTravelDevBaseUrl(): string | undefined {
  return devTravelBaseUrl;
}

/** Finds the first accepted, non-expired consent matching any of `purposes` in priority order. */
export function activeConsentFor(consents: readonly Consent[], ...purposes: Purpose[]): Consent | undefined {
  const now = Date.now();
  for (const purpose of purposes) {
    const found = consents.find(
      c => c.purpose === purpose && c.accepted === true && Number.isFinite(Date.parse(c.expiresAt)) && Date.parse(c.expiresAt) > now,
    );
    if (found) return found;
  }
  return undefined;
}

export async function privateTravelPolicies(): Promise<TravelPolicy[]> {
  const raw = await Native?.loadProfile('travel');
  if (!raw) return [];
  const {scope, policies} = JSON.parse(raw);
  if (scope?.role !== 'private-user' || scope.expiresAt <= Date.now() / 1000 || !Array.isArray(policies)) return [];
  return policies.filter((value: TravelPolicy) => value && typeof value === 'object' &&
    Object.hasOwn(limits, value.purpose) && Number.isSafeInteger(value.version) && value.version > 0 &&
    typeof value.recipient === 'string' && /^[a-z0-9][a-z0-9_-]{0,63}$/.test(value.recipient) &&
    Number.isSafeInteger(value.maxLifetimeSeconds) && value.maxLifetimeSeconds > 0 &&
    value.maxLifetimeSeconds <= limits[value.purpose] && typeof value.targetRequired === 'boolean',
  );
}

export async function travelID() {
  if (!Native) throw new Error('Private transport unavailable');
  return commerceRequestId(fromBase64(await Native.randomBytes(16)));
}

export const erasureInstallationProof = /^[a-f0-9]{64}$/;

export async function newErasureInstallationProof() {
  if (!Native) throw new Error('Private transport unavailable');
  const bytes = fromBase64(await Native.randomBytes(32));
  if (bytes.length !== 32) throw new Error('Private randomness unavailable');
  return Array.from(bytes, value => value.toString(16).padStart(2, '0')).join('');
}

export class TravelAuthorityError extends Error {
  constructor(readonly reason: string) { super('Travel authority unavailable'); }
}

export async function privateTravel<T>(path: string, body?: object, method?: 'GET' | 'POST' | 'PUT'): Promise<T> {
  const verb = method ?? (body ? 'POST' : 'GET');
  if (devTravelBaseUrl) {
    const fullPath = path.startsWith('/v1/private') ? path : `/v1/private${path.startsWith('/') ? path : `/${path}`}`;
    const res = await fetch(`${devTravelBaseUrl}${fullPath}`, {
      method: verb,
      headers: {
        Accept: 'application/json',
        ...(body ? {'Content-Type': 'application/json'} : {}),
      },
      ...(body ? {body: JSON.stringify(body)} : {}),
    });
    const answer = (await res.json()) as Record<string, unknown>;
    if (!answer || typeof answer !== 'object') throw new Error('Travel authority unavailable');
    if (typeof answer.error === 'string') throw new TravelAuthorityError(answer.error);
    if (!res.ok) throw new TravelAuthorityError(`http_${res.status}`);
    return answer as T;
  }
  if (!Native) throw new Error('Private transport unavailable');
  const answer = JSON.parse(await Native.exchangeTravel(verb, path, body ? JSON.stringify(body) : ''));
  if (!answer || typeof answer !== 'object') throw new Error('Travel authority unavailable');
  if (typeof answer.error === 'string') throw new TravelAuthorityError(answer.error);
  return answer as T;
}

export function consentScope(
  policy: TravelPolicy, current: Consent | undefined, target: string,
  requestKey: string, accept: boolean, now = Date.now(),
) {
  if (!opaqueTravelID.test(requestKey)) throw new Error('Invalid consent request');
  if (!accept) {
    if (!current?.accepted || current.purpose !== policy.purpose) throw new Error('No active purpose to withdraw');
    return {purpose: current.purpose, expectedRevision: current.revision,
      policyVersion: current.policyVersion, recipient: current.recipient, object: current.object, requestKey, accept};
  }
  if (policy.targetRequired && !opaqueTravelID.test(target)) throw new Error('Exact consent target is required');
  return {purpose: policy.purpose, expectedRevision: current?.revision ?? 0,
    policyVersion: policy.version, recipient: policy.recipient,
    object: policy.targetRequired ? target : undefined, requestKey, accept,
    expiresAt: new Date(now + Math.max(1, policy.maxLifetimeSeconds - 5) * 1000).toISOString()};
}
