// Typed client & domain models for private travel profile, hybrid AI recommender,
// nearby geo-search, real-time AI concierge + operator escalation, and travel memories / recap.
// Matches backend schemas in travel-ai records/{profile,recommendation,concierge,memories}.go.

import {
  computeConsentExpiry,
  configureTravelDevBaseUrl,
  DEFAULT_TRAVEL_CONSENT_RECIPIENT,
  getTravelDevBaseUrl,
  makeTravelRequestUuid,
  privateTravel,
  type Consent,
  type Purpose,
  type TravelPolicy,
} from './privateClient.ts';
import type {Place} from './catalog.ts';

export {configureTravelDevBaseUrl as configureTravelV3DevBaseUrl, getTravelDevBaseUrl as getTravelV3DevBaseUrl};

export type TravelStyle =
  | 'foodie'
  | 'culture'
  | 'shopping'
  | 'nature'
  | 'trendy'
  | 'relaxing'
  | 'nightlife'
  | 'family'
  | 'balanced';

export type TripPurpose =
  | 'leisure'
  | 'honeymoon'
  | 'family'
  | 'solo'
  | 'business'
  | 'medical'
  | 'transit'
  | 'study';

export type Companions = 'solo' | 'couple' | 'family' | 'friends';
export type BudgetTier = 'budget' | 'moderate' | 'premium' | 'luxury';
export type PreferredLang = 'ko' | 'en' | 'ja' | 'zh';

export interface TravelerProfile {
  consentRevision: number;
  travelStyle: TravelStyle;
  tripPurpose: TripPurpose;
  companions?: Companions;
  budgetTier?: BudgetTier;
  dailyBudgetKrw: number;
  homeCountry?: string;
  preferredLang: PreferredLang;
  dietaryTags?: string[];
  accessibilityNeeds?: string[];
  stayRegion?: string;
  stayName?: string;
  stayLat?: number;
  stayLng?: number;
  arrivalAt?: string;
  departureAt?: string;
  mobilityNotes?: string;
  updatedAt?: string;
}

/* ---- Hybrid Recommendation & Nearby Geo Search ---- */

export interface HybridRecommendationRequest {
  id: string;
  region?: string;
  consentRevision: number;
  catalogVersion: number;
  expectedRevision: number;
  expiresAt: string;
  start: string;
  end: string;
  days?: number;
  budgetLimit?: string;
  budgetUnit?: 'KRW' | 'TestUSDC';
  preference?: 'all' | 'restaurant' | 'attraction';
  profile?: TravelerProfile;
  taxFreeBranches?: string[];
  maxResults?: number;
}

export interface ScoreBreakdown {
  distanceScore: number;
  styleAffinity: number;
  budgetFit: number;
  bookingAndHours: number;
  taxFreeAndKrwc: number;
  deterministicRaw: number;
  deterministicPart: number;
  llmRankBoost: number;
  finalScore: number;
}

export interface RankedPlace {
  place: Place;
  distanceKm?: number;
  krwcPrepayReady: boolean;
  taxFreeEligible: boolean;
  score: ScoreBreakdown;
  reasons: string[];
}

export interface DayStop {
  place: string;
  start: string;
  end: string;
}

export interface DayStopDetail {
  name: string;
  category?: string;
  opening?: {timezone: string; opens: string; closes: string};
  estimatedCost?: string;
}

export interface DayItinerary {
  day: number;
  date: string;
  stops: DayStop[];
  details?: DayStopDetail[];
  projectedCost?: string;
}

export interface HybridRecommendationPreview {
  id?: string;
  region?: string;
  sources?: string[];
  warnings?: string[];
  projectedCost?: string;
  details?: DayStopDetail[];
}

export interface HybridRecommendationResponse {
  catalogVersion: number;
  rankingMode: 'hybrid_70_30' | 'deterministic_fallback' | string;
  provider: string;
  ranked: RankedPlace[];
  days?: DayItinerary[];
  preview?: HybridRecommendationPreview;
  confirmation?: string;
}

export interface NearbyPlacesRequest {
  latitude?: number;
  longitude?: number;
  radiusKm?: number;
  region?: string;
  category?: 'restaurant' | 'attraction' | '';
  capability?: 'booking' | 'pickup' | '';
  maxCostKrw?: number;
  taxFreeBranches?: string[];
  limit?: number;
}

export interface NearbyPlaceItem {
  place: Place;
  distanceKm: number;
  walkMinutes?: number;
  transitMinutes?: number;
  bookable?: boolean;
  pickupReady?: boolean;
  krwcPrepayReady?: boolean;
  taxFreeEligible?: boolean;
  tags?: string[];
}

export interface NearbyPlacesResponse {
  catalogVersion: number;
  anchorSource: 'explicit' | 'profile_accommodation' | string;
  count: number;
  places: NearbyPlaceItem[];
}

/* ---- Real-Time AI Concierge & Operator Escalation ---- */

export type ConciergeCategory =
  | 'general'
  | 'payment'
  | 'kiosk'
  | 'booking'
  | 'transport'
  | 'lost_device'
  | 'emergency'
  | 'order_delay'
  | 'pickup_missed'
  | 'escrow_dispute'
  | 'tax_refund'
  | 'board_pin_lock'
  | 'swap_stuck';

export type ConciergeSeverity = 'low' | 'medium' | 'high' | 'critical';

export interface StructuredAction {
  id: string;
  label: string;
  kind: 'escalate' | 'call' | 'open_screen' | 'check_order' | 'guide' | string;
  target?: string;
}

export interface ConciergeSession {
  id: string;
  consentRevision: number;
  title: string;
  category: ConciergeCategory;
  severity: ConciergeSeverity;
  preferredLang: PreferredLang;
  linkedSaleId?: string;
  linkedBranchId?: string;
  linkedPlaceId?: string;
  linkedOrderRef?: string;
  linkedBookingRef?: string;
  state: 'active' | 'resolved' | 'escalated' | 'closed' | string;
  escalationTicketId?: string;
  createdAt: string;
  lastMessageAt: string;
}

export interface ConciergeMessage {
  seq: number;
  role: 'user' | 'assistant' | 'system_playbook' | 'operator';
  body: string;
  structuredActions?: StructuredAction[];
  createdAt: string;
}

export interface CreateConciergeSessionRequest {
  id?: string;
  consentRevision: number;
  title: string;
  category?: ConciergeCategory;
  severity?: ConciergeSeverity;
  preferredLang?: PreferredLang;
  linkedSaleId?: string;
  linkedBranchId?: string;
  linkedPlaceId?: string;
  linkedOrderRef?: string;
  linkedBookingRef?: string;
}

export interface SendConciergeMessageRequest {
  sessionId: string;
  consentRevision: number;
  body: string;
  preferredLang?: PreferredLang;
  linkedSaleId?: string;
  linkedOrderRef?: string;
  linkedBookingRef?: string;
}

export interface SendConciergeMessageResponse {
  session: ConciergeSession;
  userMessage: ConciergeMessage;
  assistantMessage: ConciergeMessage;
  playbook: string;
  category: ConciergeCategory;
  severity: ConciergeSeverity;
  recommendEscalate: boolean;
  provider: string;
}

export interface EscalateConciergeRequest {
  sessionId: string;
  escalationId?: string;
  consentRevision: number;
  category?: ConciergeCategory;
  severity?: ConciergeSeverity;
  reason?: string;
}

export interface EscalateConciergeResponse {
  escalationId: string;
  sessionId: string;
  ticketId?: string;
  dispatchState: 'pending' | 'sent' | 'acked' | 'failed' | string;
  category: string;
  severity: ConciergeSeverity;
  dispatchError?: string;
}

/* ---- Travel Memories & Korea Trip Recap ---- */

export type MemoryMood = 'happy' | 'amazed' | 'relaxed' | 'hungry' | 'challenged' | 'grateful' | 'inspired';

export interface TravelMemory {
  id?: string;
  consentRevision: number;
  consentPurpose?: 'memories' | 'memory_journal';
  placeId?: string;
  region?: string;
  branchId?: string;
  saleId?: string;
  linkedPaymentRef?: string;
  title: string;
  note?: string;
  mood: MemoryMood;
  lat?: number;
  lng?: number;
  visitedAt?: string;
  expenseKrw: number;
  taxSavedKrw: number;
  photoDigest?: string;
  deleteAfter?: string;
}

export interface RouteWaypoint {
  memoryId: string;
  placeId?: string;
  region?: string;
  title: string;
  mood: MemoryMood;
  lat: number;
  lng: number;
  visitedAt: string;
  legDistanceKm: number;
  cumulativeDistanceKm: number;
}

export interface ListMemoriesResponse {
  memories: TravelMemory[];
  routePolyline: RouteWaypoint[];
  totalDistanceKm: number;
  totalSpentKrw: number;
  totalTaxSavedKrw: number;
}

export interface RecapHighlight {
  memoryId: string;
  title: string;
  placeId?: string;
  region?: string;
  mood: MemoryMood;
  visitedAt: string;
  expenseKrw: number;
  taxSavedKrw: number;
  noteExcerpt?: string;
}

export interface TripRecap {
  id: string;
  consentRevision: number;
  consentPurpose?: string;
  tripTitle: string;
  preferredLang: PreferredLang;
  startAt: string;
  endAt: string;
  totalPlaces: number;
  uniqueRegions: string[];
  totalDistanceKm: number;
  totalSpentKrw: number;
  totalTaxSavedKrw: number;
  moodSummary: Record<string, number>;
  topMood: string;
  routePolyline: RouteWaypoint[];
  highlights: RecapHighlight[];
  narrativeSummary: string;
  farewellMessage: string;
  shareableMarkdown: string;
  generatedAt: string;
  provider?: string;
}

export interface GenerateRecapRequest {
  id?: string;
  consentRevision: number;
  consentPurpose?: 'memories' | 'memory_journal';
  tripTitle?: string;
  preferredLang?: PreferredLang;
}

/* ---- Helpers ---- */

export function haversineKm(lat1: number, lng1: number, lat2: number, lng2: number): number {
  const toRad = (deg: number) => (deg * Math.PI) / 180;
  const dLat = toRad(lat2 - lat1);
  const dLng = toRad(lng2 - lng1);
  const a =
    Math.sin(dLat / 2) ** 2 +
    Math.cos(toRad(lat1)) * Math.cos(toRad(lat2)) * Math.sin(dLng / 2) ** 2;
  const km = 6371.0088 * 2 * Math.atan2(Math.sqrt(a), Math.sqrt(1 - a));
  return Math.round(km * 100) / 100;
}

export function formatDistanceKm(km: number, lang: 'ko' | 'en' = 'ko'): string {
  if (!Number.isFinite(km) || km <= 0) {
    return '0 m';
  }
  if (km < 1) {
    const meters = Math.max(10, Math.round(km * 1000));
    return lang === 'ko' ? `${meters} m` : `${meters} m`;
  }
  return `${km.toFixed(1)} km`;
}

/**
 * Strictly parses a non-negative KRW integer amount into `bigint` without floating-point precision loss.
 * Returns `undefined` for NaN, Infinity, negative numbers, or malformed strings.
 */
export function parseKrwIntegerBigInt(amount: number | bigint | string | undefined | null): bigint | undefined {
  if (amount === undefined || amount === null) return undefined;
  if (typeof amount === 'bigint') {
    return amount >= 0n ? amount : undefined;
  }
  if (typeof amount === 'number') {
    if (!Number.isFinite(amount) || amount < 0) return undefined;
    return BigInt(Math.trunc(amount));
  }
  if (typeof amount === 'string') {
    const cleaned = amount.replace(/,/g, '').trim();
    if (!cleaned) return undefined;
    if (/^\d+$/.test(cleaned)) return BigInt(cleaned);
    const decimalMatch = /^(\d+)\.\d+$/.exec(cleaned);
    if (decimalMatch) return BigInt(decimalMatch[1]);
    return undefined;
  }
  return undefined;
}

export function formatKrwInteger(amount: number | bigint | string, lang: 'ko' | 'en' = 'ko'): string {
  const value = parseKrwIntegerBigInt(amount) ?? 0n;
  const formatted = value.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ',');
  return lang === 'ko' ? `${formatted}원` : `${formatted} KRW`;
}

export interface GrantConsentRequest {
  purpose: Purpose;
  expectedRevision: number;
  policyVersion: number;
  recipient: string;
  requestKey: string;
  accept: boolean;
  expiresAt?: string;
  object?: string;
}

const EMERGENCY_KEYWORDS = [
  'emergency', 'ambulance', 'hospital', 'doctor', 'injured', 'bleeding', 'police',
  'stolen', 'robbed', 'fire', 'embassy', 'lost passport', 'passport stolen', 'passport lost',
  '112', '119', '1330', '응급', '구급', '병원', '경찰', '소방', '화재', '도난',
  '여권 분실', '여권분실', '여권 잃어', '대사관', '위급',
];

/** Immediately flags urgent/safety queries client-side so 112/119/1330 appear with zero latency. */
export function isUrgentEmergencyQuery(text: string): boolean {
  const lower = text.toLowerCase();
  return EMERGENCY_KEYWORDS.some(keyword => lower.includes(keyword));
}

/** User-facing AI vs deterministic rule-engine badge (contains zero internal product/screen codes). */
export function formatProviderBadge(
  provider: string | undefined,
  ko: boolean,
): {label: string; isAi: boolean} | undefined {
  if (!provider || !provider.trim()) return undefined;
  const lower = provider.trim().toLowerCase();
  if (lower === 'openai' || lower.startsWith('openai/') || lower.startsWith('local/')) {
    return {label: ko ? 'GPT AI 추천' : 'GPT AI', isAi: true};
  }
  return {label: ko ? '규칙 추천 · Rule Engine' : 'Rule Engine', isAi: false};
}

/**
 * Shared consent grant helper used across TravelHome, TravelProfileScreen, TravelConciergeScreen,
 * and TravelMemoriesScreen. Unifies recipient `'p09'`, caps lifetime cleanly (`min(7d, maxLifetime - 60s)`),
 * and hydrates the authoritative Consent record from `GET /v1/private/consents` when POST returns `{receipt}`.
 */
export async function ensureTravelConsent(options: {
  client: Pick<TravelV3Client, 'grantConsent'>;
  purpose: Purpose;
  current?: Consent;
  policy?: TravelPolicy;
  requestKey?: string;
  nowMs?: number;
}): Promise<Consent> {
  const {client, purpose, current, policy, nowMs = Date.now()} = options;
  const recipient = current?.recipient ?? policy?.recipient ?? DEFAULT_TRAVEL_CONSENT_RECIPIENT;
  const expiresAt = computeConsentExpiry(policy?.maxLifetimeSeconds, nowMs);
  return client.grantConsent({
    purpose,
    expectedRevision: current?.revision ?? 0,
    policyVersion: policy?.version ?? current?.policyVersion ?? 1,
    recipient,
    requestKey: options.requestKey ?? makeTravelRequestUuid(),
    accept: true,
    expiresAt,
  });
}

/* ---- Transport & Client ---- */

export type TravelV3Transport = <T>(method: 'GET' | 'POST' | 'PUT', path: string, body?: object) => Promise<T>;

export class TravelV3Client {
  readonly #transport: TravelV3Transport;

  constructor(transport?: TravelV3Transport) {
    this.#transport =
      transport ??
      ((method, path, body) => {
        const cleanPath = path.startsWith('/v1/private') ? path.slice('/v1/private'.length) : path;
        return privateTravel(cleanPath, body, method);
      });
  }

  async getProfile(): Promise<TravelerProfile> {
    const res = await this.#transport<{profile: TravelerProfile}>('GET', '/v1/private/profile');
    return res.profile;
  }

  async saveProfile(profile: TravelerProfile): Promise<TravelerProfile> {
    const res = await this.#transport<{profile: TravelerProfile}>('PUT', '/v1/private/profile', profile);
    return res.profile;
  }

  hybridRecommend(req: HybridRecommendationRequest): Promise<HybridRecommendationResponse> {
    return this.#transport<HybridRecommendationResponse>('POST', '/v1/private/recommendations/hybrid', req);
  }

  nearbyPlaces(req: NearbyPlacesRequest): Promise<NearbyPlacesResponse> {
    return this.#transport<NearbyPlacesResponse>('POST', '/v1/private/places/nearby', req);
  }

  async createConciergeSession(req: CreateConciergeSessionRequest): Promise<ConciergeSession> {
    const res = await this.#transport<{session: ConciergeSession}>('POST', '/v1/private/concierge/sessions', req);
    return res.session;
  }

  getConciergeSession(sessionId: string): Promise<{session: ConciergeSession; messages: ConciergeMessage[]}> {
    return this.#transport<{session: ConciergeSession; messages: ConciergeMessage[]}>('GET', `/v1/private/concierge/sessions/${sessionId}`);
  }

  sendConciergeMessage(req: SendConciergeMessageRequest): Promise<SendConciergeMessageResponse> {
    return this.#transport<SendConciergeMessageResponse>('POST', '/v1/private/concierge/messages', req);
  }

  escalateConcierge(req: EscalateConciergeRequest): Promise<EscalateConciergeResponse> {
    return this.#transport<EscalateConciergeResponse>('POST', '/v1/private/concierge/escalate', req);
  }

  listMemories(): Promise<ListMemoriesResponse> {
    return this.#transport<ListMemoriesResponse>('GET', '/v1/private/memories');
  }

  async addMemory(memory: TravelMemory): Promise<TravelMemory> {
    const res = await this.#transport<{memory: TravelMemory}>('POST', '/v1/private/memories', memory);
    return res.memory;
  }

  async generateRecap(req: GenerateRecapRequest): Promise<TripRecap> {
    const res = await this.#transport<{recap: TripRecap}>('POST', '/v1/private/recap/generate', req);
    return res.recap;
  }

  async getLatestRecap(): Promise<TripRecap> {
    const res = await this.#transport<{recap: TripRecap}>('GET', '/v1/private/recap');
    return res.recap;
  }

  async getConsents(): Promise<Consent[]> {
    const res = await this.#transport<{consents?: Consent[]}>('GET', '/v1/private/consents');
    return Array.isArray(res?.consents) ? res.consents : [];
  }

  async grantConsent(req: GrantConsentRequest): Promise<Consent> {
    const res = await this.#transport<{consent?: Consent; receipt?: string} & Partial<Consent>>(
      'POST',
      '/v1/private/consents',
      req,
    );
    if (res?.consent && typeof res.consent.revision === 'number') {
      return res.consent;
    }
    if (
      typeof res?.purpose === 'string' &&
      typeof res?.revision === 'number' &&
      typeof res?.accepted === 'boolean'
    ) {
      return res as Consent;
    }
    // Canonical backend (`consent.go:238` / `devmode.go:941`) returns `{"receipt": ref}`.
    // Refetch authoritative consent state from `GET /v1/private/consents`.
    const latest = await this.getConsents();
    const matched =
      latest.find(c => c.purpose === req.purpose && (!res?.receipt || c.receipt === res.receipt)) ??
      latest.find(c => c.purpose === req.purpose);
    if (matched) return matched;
    return {
      purpose: req.purpose,
      revision: req.expectedRevision + 1,
      policyVersion: req.policyVersion,
      recipient: req.recipient,
      accepted: req.accept,
      ...(req.object ? {object: req.object} : {}),
      expiresAt: req.expiresAt ?? computeConsentExpiry(),
      receipt: typeof res?.receipt === 'string' ? res.receipt : req.requestKey,
    };
  }
}

export function createHttpTravelV3Client(
  baseUrl: string,
  fetchImpl?: (url: string, init: {method: string; headers: Record<string, string>; body?: string}) => Promise<{ok: boolean; status: number; json(): Promise<unknown>}>,
): TravelV3Client {
  const origin = baseUrl.trim().replace(/\/+$/, '');
  const doFetch =
    fetchImpl ??
    ((url, init) =>
      fetch(url, init).then(res => ({
        ok: res.ok,
        status: res.status,
        json: () => res.json(),
      })));
  return new TravelV3Client(async <T,>(method: 'GET' | 'POST' | 'PUT', path: string, body?: object): Promise<T> => {
    const res = await doFetch(`${origin}${path}`, {
      method,
      headers: {
        Accept: 'application/json',
        ...(body ? {'Content-Type': 'application/json'} : {}),
      },
      ...(body ? {body: JSON.stringify(body)} : {}),
    });
    const parsed = (await res.json()) as Record<string, unknown>;
    if (!res.ok || typeof parsed?.error === 'string') {
      throw new Error(typeof parsed?.error === 'string' ? parsed.error : `TRAVEL_HTTP_${res.status}`);
    }
    return parsed as T;
  });
}
