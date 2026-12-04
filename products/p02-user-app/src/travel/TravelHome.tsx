import {inputPlaceholder} from '../ui/theme.ts';
import {sha256} from '@noble/hashes/sha256';
import {useCallback, useEffect, useMemo, useRef, useState, type ComponentRef} from 'react';
import {AppState, Keyboard, Pressable, ScrollView, StyleSheet, Text, TextInput, View} from 'react-native';
import {commerceProfile, commerceRequestId, fromBase64, formatPickupTime, paymentProfile, paysThroughEscrow, readPickupCustomer, toBase64, utf8Encode, type CommercePaymentProfile, type PickupCustomerOrder} from '@nu54/protocol';

import Http from '../specs/NativeCommerceHttp.ts';
import {configuredEntrance, CustomerEntrance, devEntrance} from '../merchant/customerEntrance.ts';
import {CustomerOrders} from '../merchant/CustomerOrders.tsx';
import {customerDigest} from '../merchant/customerJournal.ts';
import {holdJournal, matchesHold, readHold, type BookingMode, type Hold, type HoldCheckpoint, type HoldRejection} from './bookingHold.ts';
import {BookingPaymentTerms, BookingPolicy, escrowDepositPolicy, type TravelBooking as Booking, type TravelBookingPayment, type TravelBookingScope, type TravelLegKind, type TravelTerms as Terms} from './BookingPaymentTerms.tsx';
import {TravelMap, type MapAnchor} from './TravelMap.tsx';
import {pickupStateLabel} from './TravelPickupDetail.tsx';
import {TravelPrivate, type PrivateTravelScreen} from './TravelPrivate.tsx';
import {TravelConciergeScreen} from './TravelConciergeScreen.tsx';
import {TravelMemoriesScreen} from './TravelMemoriesScreen.tsx';
import {TravelProfileScreen} from './TravelProfileScreen.tsx';
import {
  activeConsentFor,
  configureTravelDevBaseUrl,
  getTravelDevBaseUrl,
  parseDevTravelOrigin,
  privateTravel,
  privateTravelPolicies,
  travelID,
  type Consent,
  type Purpose,
  type TravelPolicy,
} from './privateClient.ts';
import {
  ensureTravelConsent,
  formatDistanceKm,
  TravelV3Client,
  type NearbyPlaceItem,
} from './travelV3Client.ts';
import {approvedTravelOrigin, devTravelOrigin} from './publicDeployment.ts';
import {orderMoney, orderUnits, type Shown} from '../wallet/tokens.ts';
import {
  actionBranch,
  defaultPlaceFilters,
  filterPlaces,
  geographicPoint,
  isPlaceTaxFree,
  publicOrigin,
  publishedOpening,
  readPublicCatalog,
  travelSearchURL,
  type PlaceFilters,
  type Catalog,
  type MapInfo,
  type Place,
  type Region,
} from './catalog.ts';
import {buildExternalMapLinks, openExternalNavigation, type ExternalMapProvider} from './externalMapLinks.ts';
import {formatKSTDateTime} from './kstFormat.ts';
import {locationAnswer, type Consent as AppConsent} from '../legal/consent.ts';
import {locationSupported, readDeviceLocation, type LocationFailure} from './deviceLocation.ts';
import {locationConsentAvailable, loadLocationConsents, saveLocationAnswer} from './locationConsent.ts';
import {LocationSheet} from './LocationSheet.tsx';
import {readEscrowDeliveryWindow, withinDeliveryWindow} from './escrowDeliveryWindow.ts';

export type {TravelBookingScope} from './BookingPaymentTerms.tsx';

type Slot = Terms & {id: string; startsAt: string; remaining: number; payNow?: boolean};
type Leg = {kind: TravelLegKind; saleRef: string; state: string; amount: string; receiptRef?: string; refunded: string;
  lastObservedAt?: string; refundExpected?: string; refundState?: 'not-requested' | 'waiting-payment' | 'not-due' | 'settled' | 'waiting-refund'};
type PickupWindow = {id: string; startsAt: string; endsAt: string; timezone: string};
type CancellationPreview = {canCancel: boolean; cancellationDeadline: string;
  legs: {kind: TravelLegKind; saleRef: string; paymentState: string; refundExpected?: string}[]};
type Reply = {error?: unknown; pickupWindows?: PickupWindow[]; slots?: Slot[]; bookings?: Booking[]; booking?: Booking; saleRef?: string; legs?: Leg[];
  cancellationPreview?: CancellationPreview};

const pickupRef = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
const slotAssetRef = /^0x[0-9a-f]{40}$/i;
const nonNegIntStr = /^(0|[1-9][0-9]{0,77})$/;
/** Places farther than this from the phone are not "near" it; the cloud sorts by distance but may not cut. */
const nearMeRadiusKm = 10;
const nearMeLimit = 20;
const myLocationLabel = '내 위치';
const locationNotes: Record<Exclude<LocationFailure, 'no-consent'>, string> = {
  'permission-denied': '위치 권한이 없어 가까운 여행지를 찾지 못했습니다. 지역을 골라 찾을 수 있습니다.',
  unavailable: '현재 위치를 확인하지 못했습니다. 위치 기능을 켠 뒤 "내 위치로"를 다시 눌러 주세요.',
  timeout: '위치 확인이 오래 걸려 멈췄습니다. 잠시 뒤 "내 위치로"를 다시 눌러 주세요.',
  invalid: '휴대전화가 준 위치를 읽지 못했습니다. 지역을 골라 찾을 수 있습니다.',
};

const onSiteOnly = '이 시간은 현장 결제만 가능합니다';
const windowUnknown = '주문 보관 계약의 보관 기간을 확인하지 못해 현장 결제만 가능합니다';
function payNowGate(slot: Slot, escrow: boolean, deliveryWindow: number | undefined, nowMs: number): string | undefined {
  if (slot.payNow !== true) return onSiteOnly;
  if (!escrow) return undefined;
  if (deliveryWindow === undefined) return windowUnknown;
  return withinDeliveryWindow(Date.parse(slot.startsAt), nowMs, deliveryWindow) ? undefined : onSiteOnly;
}

function parsePublicTravelSlots(body: Record<string, unknown>): Slot[] {
  const rawSlots = body.slots;
  if (!Array.isArray(rawSlots) || rawSlots.length > 200) {
    throw new Error('Missing booking options');
  }
  const validated: Slot[] = [];
  for (const item of rawSlots) {
    if (!item || typeof item !== 'object' || Array.isArray(item)) {
      throw new Error('Invalid booking option');
    }
    const s = item as Record<string, unknown>;
    if (
      typeof s.id !== 'string' ||
      s.id.length === 0 ||
      s.id.length > 128 ||
      typeof s.startsAt !== 'string' ||
      !Number.isFinite(Date.parse(s.startsAt)) ||
      typeof s.remaining !== 'number' ||
      !Number.isInteger(s.remaining) ||
      s.remaining < 0 ||
      typeof s.termsVersion !== 'number' ||
      !Number.isInteger(s.termsVersion) ||
      s.termsVersion < 0 ||
      typeof s.cancellation !== 'string' ||
      typeof s.asset !== 'string' ||
      !slotAssetRef.test(s.asset) ||
      typeof s.deposit !== 'string' ||
      !nonNegIntStr.test(s.deposit) ||
      typeof s.balance !== 'string' ||
      !nonNegIntStr.test(s.balance)
    ) {
      throw new Error('Invalid booking option');
    }
    validated.push({
      id: s.id,
      startsAt: s.startsAt,
      remaining: s.remaining,
      termsVersion: s.termsVersion,
      cancellation: s.cancellation,
      ...(typeof s.cancellationDeadline === 'string' ? {cancellationDeadline: s.cancellationDeadline} : {}),
      ...(typeof s.noShow === 'string' ? {noShow: s.noShow} : {}),
      ...(typeof s.priceVersion === 'number' && Number.isInteger(s.priceVersion) ? {priceVersion: s.priceVersion} : {}),
      ...(typeof s.chainId === 'number' && Number.isInteger(s.chainId) ? {chainId: s.chainId} : {}),
      asset: s.asset,
      deposit: s.deposit,
      balance: s.balance,
      payNow: s.payNow === true,
    });
  }
  return validated;
}

function pickupLabel(window: PickupWindow) {
  if (!pickupRef.test(window.id) || !Number.isFinite(Date.parse(window.startsAt)) ||
      !(Date.parse(window.endsAt) > Date.parse(window.startsAt))) throw new Error('Invalid pickup window');
  return formatPickupTime(window.startsAt, window.timezone);
}

const bookingStates: Record<string, string> = {
  held: '예약 보류', reserved: '예약 확정 · 현장 결제', expired: '보류 만료', pending_payment: '예약 지급',
  cancelling: '취소 처리 중', cancelled: '취소 완료',
};

async function publicJSON(url: string, revalidate = false, signal?: AbortSignal): Promise<unknown> {
  const headers = {Accept: 'application/json', ...(revalidate ? {'Cache-Control': 'no-cache'} : {})};
  const response = await fetch(url, {credentials: 'omit', headers, ...(signal ? {signal} : {})});
  if (!response.ok || (response.url && response.url !== url)) throw new Error('Public catalog unavailable');
  return response.json();
}

function catalogDigest(catalog: Catalog) {
  const stable = JSON.stringify(catalog, (_, value) =>
    value && typeof value === 'object' && !Array.isArray(value)
      ? Object.fromEntries(Object.keys(value).sort().map(key => [key, value[key]]))
      : value);
  return toBase64(sha256(utf8Encode(stable)));
}

function openingLabel(place: Place, clock: number) {
  const status = publishedOpening(place, new Date(clock));
  return status === 'open' ? '게시 시간 기준 영업 중' : status === 'outside' ? '게시 영업시간 외' : '영업시간 미확인';
}

function Action({label, onPress, disabled, selected}: {label: string; onPress: () => void; disabled?: boolean; selected?: boolean}) {
  return <Pressable accessibilityRole="button" accessibilityLabel={label} accessibilityState={{selected, disabled}} disabled={disabled} style={[styles.action, selected && styles.selected, disabled && styles.disabled]} onPress={onPress}><Text>{label}</Text></Pressable>;
}

async function customerEnrollment(branch: string) {
  if (!Http) throw new Error('Customer service unavailable');
  const raw = await Http.loadProfile('customer');
  const profile = commerceProfile(raw, 'customer');
  if (profile.branchRef !== branch || profile.expiresAt <= Math.floor(Date.now() / 1000)) {
    throw new Error('Customer enrollment required for this branch');
  }
  return {raw, scope: profile, payment: paymentProfile(raw)};
}

async function branchProfile(branch: string) {
  return (await customerEnrollment(branch)).payment;
}

async function exchange(branch: string, operation: string, values?: Hold | {booking: string}, journal?: string,
  expected?: TravelBookingScope): Promise<Reply> {
  const enrollment = await customerEnrollment(branch);
  if (expected && (enrollment.scope.subjectRef !== expected.customer || enrollment.scope.tenantRef !== expected.tenant))
    throw new Error('Booking enrollment changed');
  if (journal && holdJournal(enrollment.scope) !== journal) throw new Error('Booking enrollment changed');
  const wire = JSON.stringify({travel: {...values, operation, branch}});
  const reply = expected && typeof Http!.exchangeScoped === 'function'
    ? await Http!.exchangeScoped('customer', customerDigest(enrollment.raw), wire)
    : await Http!.exchange('customer', wire);
  if (expected && await Http!.loadProfile('customer') !== enrollment.raw)
    throw new Error('Booking enrollment changed');
  const response = JSON.parse(reply) as Reply;
  if (!response || typeof response !== 'object') throw new Error('Booking response unavailable');
  const rejectedHold = (operation === 'hold' || operation === 'reserve') && (response.error === 'sold_out' || response.error === 'terms_changed');
  if (response.error !== undefined && !rejectedHold) {
    throw new Error('Booking response unavailable');
  }
  return response;
}

export function TravelHome({
  back,
  backLabel,
  permission,
  bookingScope,
  v3Client,
  initialAnchor,
  initialV3Screen,
  initialTaxFreeBranches,
  openStore,
  publicTravelEntrance,
}: {
  back: () => void;
  backLabel?: string;
  permission: () => Promise<boolean>;
  bookingScope?: TravelBookingScope;
  v3Client?: TravelV3Client;
  initialAnchor?: MapAnchor;
  initialV3Screen?: 'concierge' | 'profile' | 'memories';
  initialTaxFreeBranches?: string[];
  openStore?: (branchRef?: string) => void;
  /** Optional public CustomerEntrance override for read-only travel booking options discovery. */
  publicTravelEntrance?: CustomerEntrance;
}) {
  const [endpoint, setEndpoint] = useState('');
  const [privateTravelOpen, setPrivateTravelOpen] = useState<PrivateTravelScreen>();
  const [v3Screen, setV3Screen] = useState<'concierge' | 'profile' | 'memories' | undefined>(initialV3Screen);
  const [stayAnchor, setStayAnchor] = useState<MapAnchor | undefined>(initialAnchor);
  const [v3Consents, setV3Consents] = useState<Consent[] | undefined>(undefined);
  const [discoveredTaxFreeBranches, setDiscoveredTaxFreeBranches] = useState<string[]>(initialTaxFreeBranches ?? []);
  const [nearbyItems, setNearbyItems] = useState<NearbyPlaceItem[]>([]);
  const [nearbyLoading, setNearbyLoading] = useState(false);
  // undefined: the location feature is off in this build or the agreements could not be read.
  const [locationConsents, setLocationConsents] = useState<AppConsent[]>();
  const [locationAsk, setLocationAsk] = useState(false);
  const [locationAskFailed, setLocationAskFailed] = useState(false);
  const [locationBusy, setLocationBusy] = useState(false);
  const [locationNote, setLocationNote] = useState('');
  const [myTrip, setMyTrip] = useState(false);
  const [myTripBooking, setMyTripBooking] = useState<TravelBookingScope>();
  const [myTripBookingError, setMyTripBookingError] = useState(false);
  const [policy, setPolicy] = useState<CommercePaymentProfile>();
  // Seconds the order contract holds a deposit for this store; undefined until read, or when it cannot be read.
  const [retryRefusal, setRetryRefusal] = useState<string>();
  const [deliveryWindow, setDeliveryWindow] = useState<number>();
  const [regions, setRegions] = useState<Region[]>([]);
  const [region, setRegion] = useState<Region>();
  const [regionText, setRegionText] = useState('');
  const [placeText, setPlaceText] = useState('');
  const [filters, setFilters] = useState<PlaceFilters>(defaultPlaceFilters);
  const [draft, setDraft] = useState<PlaceFilters>();
  const [page, setPage] = useState(0);
  const [clock, setClock] = useState(Date.now);
  const [mapAttempt, setMapAttempt] = useState(0);
  const [retryRegion,setRetryRegion] = useState<Region>();
  const [mapInfo, setMapInfo] = useState<MapInfo>();
  const [loading, setLoading] = useState(true);
  const [catalog, setCatalog] = useState<Catalog>();
  const [mode, setMode] = useState<'list' | 'map'>('list');
  const [place, setPlace] = useState<Place>();
  const [slots, setSlots] = useState<Slot[]>();
  const [publicBookingBrowse, setPublicBookingBrowse] = useState(false);
  const [pickupWindows, setPickupWindows] = useState<PickupWindow[]>();
  const pickupHistory = useRef({generation: 0}).current;
  const [pickupOrders,setPickupOrders] = useState<PickupCustomerOrder[]>();
  const [party, setParty] = useState('1');
  const [bookings, setBookings] = useState<Booking[]>();
  const [bookingLoading, setBookingLoading] = useState(false);
  const bookingRevision = useRef({generation: 0}).current;
  const [pending, setPending] = useState<HoldCheckpoint>();
  const [holdRejected, setHoldRejected] = useState<HoldRejection>();
  const loadedHoldScope = useRef<string>(undefined);
  const [cancelling, setCancelling] = useState<{booking: string; scope: TravelBookingScope; preview: CancellationPreview}>();
  const cancellationRevision = useRef({generation: 0}).current;
  const [legs, setLegs] = useState<Record<string, Leg[]>>({});
  const [paymentReview, setPaymentReview] = useState<TravelBookingPayment>();
  const [checkout, setCheckout] = useState<{branch: string; sale?: string; bookingPayment?: TravelBookingPayment;
    pickup?: true | {window: string; startsAt: string; label: string}}>();
  const [message, setMessage] = useState('');
  const scrollRef = useRef<ComponentRef<typeof ScrollView>>(null);
  const sectionY = useRef<{catalog: number; place: number}>({catalog: 0, place: 0});
  const pendingScrollTarget = useRef<'catalog' | 'place' | undefined>(undefined);
  const mountedRef = useRef(true);
  const pendingScrollFrame = useRef<number | undefined>(undefined);
  const [commerceBusy, setBusy] = useState(false);
  const [searching, setSearching] = useState(false);
  const busy = commerceBusy || searching;
  const running = useRef(false);
  const searchRequest = useRef<AbortController>(undefined);
  const mapRequest = useRef<AbortController>(undefined);
  const publication = useRef<{version: number; digests: Map<string, string>}>(undefined);
  const branch = bookingScope?.branch ?? (place && actionBranch(place, 'booking'));
  const pickup = place && actionBranch(place, 'pickup');

  const taxFreeBranchSet = useMemo(() => {
    const branches = new Set<string>(discoveredTaxFreeBranches);
    for (const item of catalog?.places ?? []) {
      const caps = item.capabilities ?? [];
      if (
        item.branchRef &&
        caps.some(cap => cap === 'tax_free' || cap === 'instant_tax_free' || cap === 'tax-free')
      ) {
        branches.add(item.branchRef);
      }
    }
    return branches;
  }, [catalog?.places, discoveredTaxFreeBranches]);

  const taxFreeBranchList = useMemo(() => [...taxFreeBranchSet], [taxFreeBranchSet]);

  const mergeDiscoveredTaxFree = useCallback((branches: string[]) => {
    if (!branches.length) return;
    setDiscoveredTaxFreeBranches(prev => {
      const merged = new Set(prev);
      let changed = false;
      for (const b of branches) {
        if (b && !merged.has(b)) {
          merged.add(b);
          changed = true;
        }
      }
      return changed ? [...merged] : prev;
    });
  }, []);

  const loadV3Consents = useCallback(async (): Promise<Consent[] | undefined> => {
    try {
      if (v3Client && typeof v3Client.getConsents === 'function') {
        const list = await v3Client.getConsents();
        setV3Consents(list);
        return list;
      }
      const res = await privateTravel<{consents?: Consent[]}>('/consents');
      const list = Array.isArray(res?.consents) ? res.consents : [];
      setV3Consents(list);
      return list;
    } catch {
      return undefined;
    }
  }, [v3Client]);

  useEffect(() => {
    if (!v3Screen) return;
    loadV3Consents().catch(() => {});
  }, [v3Screen, loadV3Consents]);

  const grantV3Consent = useCallback(
    async (purpose: Purpose): Promise<Consent | undefined> => {
      const current = v3Consents?.find(c => c.purpose === purpose);
      const client = v3Client ?? new TravelV3Client();
      let consentPolicy: TravelPolicy | undefined;
      try {
        const policies = await privateTravelPolicies();
        consentPolicy = policies.find(p => p.purpose === purpose);
      } catch {
        // Dev mode or standalone mocks may not expose native policies; fall back to default 'p09' policy.
      }
      let requestKey: string | undefined;
      try {
        if (Http && typeof Http.randomBytes === 'function') {
          requestKey = await travelID();
        }
      } catch {
        requestKey = undefined;
      }
      const granted = await ensureTravelConsent({
        client,
        purpose,
        current,
        policy: consentPolicy,
        requestKey,
      });
      setV3Consents(prev => [...(prev ?? []).filter(c => c.purpose !== granted.purpose), granted]);
      return granted;
    },
    [v3Client, v3Consents],
  );

  const handleConciergeNavigate = useCallback(
    (target: string) => {
      const clean = target.trim();
      const lower = clean.toLowerCase();
      if (
        lower === 'tripendreturn' ||
        lower === 'recap' ||
        lower.startsWith('recap:') ||
        lower === 'memories' ||
        lower === 'open_recap' ||
        lower === 'trip_recap' ||
        lower === 'travelmemories'
      ) {
        setV3Screen('memories');
        return;
      }
      if (
        lower === 'travelprofile' ||
        lower === 'profile' ||
        lower === 'recommendations' ||
        lower === 'travel_profile'
      ) {
        setV3Screen('profile');
        return;
      }
      if (lower === 'travelmap' || lower === 'map' || lower === 'travel_map' || lower === 'open_map') {
        setV3Screen(undefined);
        setMyTrip(false);
        const targetOrigin = endpoint || parseDevTravelOrigin(devTravelOrigin) || '';
        if (targetOrigin) {
          const fallbackRegion = !catalog
            ? (regions.find(r => r.code === 'seoul') ?? regions[0] ?? {code: 'seoul', name: '서울'})
            : undefined;
          run(async () => {
            if (!endpoint && targetOrigin) {
              setEndpoint(targetOrigin);
            }
            if (fallbackRegion) {
              await search(fallbackRegion, false, true, targetOrigin);
            }
            await openMap(targetOrigin);
          }, '지도를 불러오지 못했습니다. 목록에서 같은 장소를 볼 수 있습니다.').catch(() => {});
        }
        return;
      }
      if (lower.startsWith('place:')) {
        const placeId = clean.slice('place:'.length).trim();
        const found = (catalog?.places ?? []).find(item => item.id === placeId);
        setV3Screen(undefined);
        setMyTrip(false);
        if (found) select(found);
        return;
      }
      const directPlace = (catalog?.places ?? []).find(item => item.id === clean);
      if (directPlace) {
        setV3Screen(undefined);
        setMyTrip(false);
        select(directPlace);
        return;
      }
      if (
        lower === 'orderpayment' ||
        lower === 'customerorders' ||
        lower === 'check_order' ||
        lower === 'orders' ||
        lower.startsWith('order:') ||
        lower === 'booking' ||
        lower === 'tax_free' ||
        lower === 'checkout'
      ) {
        setV3Screen(undefined);
        // Only jump directly to a store page when a specific place is currently selected;
        // otherwise pass undefined so StoreFinder opens the live Store Directory list.
        const selectedBranch = place?.branchRef;
        if (
          openStore &&
          lower !== 'booking' &&
          (selectedBranch ||
            lower === 'orderpayment' ||
            lower === 'customerorders' ||
            lower === 'orders' ||
            lower === 'check_order' ||
            lower.startsWith('order:') ||
            lower === 'checkout' ||
            lower === 'tax_free')
        ) {
          openStore(selectedBranch);
          return;
        }
        if (pickup) {
          setCheckout({branch: pickup, pickup: true});
          return;
        }
        if (lower === 'tax_free' || lower === 'checkout') {
          setV3Screen('profile');
          return;
        }
        setMyTrip(true);
        openMyTripBooking().catch(() => {});
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [catalog, endpoint, openStore, pickup, place?.branchRef, regions],
  );
  useEffect(() => {
    setCancelling(undefined);
    return () => { cancellationRevision.generation++; };
  }, [branch, bookingScope, cancellationRevision]);
  useEffect(() => {
    if (!cancelling?.preview.canCancel) return;
    const cutoff = Date.parse(cancelling.preview.cancellationDeadline);
    let timer: ReturnType<typeof setTimeout>;
    function awaitCutoff() {
      const remaining = cutoff - Date.now();
      if (remaining <= 0 && cancelling) {
        setCancelling(current => current === cancelling ?
          {...cancelling,preview:{...cancelling.preview,canCancel:false}} : current);
      } else {
        timer = setTimeout(awaitCutoff, Math.min(remaining, 2_147_483_647));
      }
    }
    awaitCutoff();
    return () => clearTimeout(timer);
  }, [cancelling]);
  const matchingRegions = regions.filter(item => [item.name, item.code].some(value => value.toLowerCase().includes(regionText.trim().toLowerCase())));
  const matchingPlaces = filterPlaces(catalog?.places ?? [], placeText, filters, new Date(clock));
  const pageSize = 24;
  const pageCount = Math.max(1, Math.ceil(matchingPlaces.length / pageSize));
  const visiblePage = Math.min(page, pageCount - 1);
  const pagePlaces = matchingPlaces.slice(visiblePage * pageSize, (visiblePage + 1) * pageSize);
  const filtersActive = filters.category !== 'all' || filters.openNow || filters.booking;
  function applyFilters(next: PlaceFilters) {
    setFilters(next);
    setDraft(undefined);
    setPage(0);
  }
  // Whole won on the phone: what is paid is rounded up and what comes back is cut off. A total is the sum of the rows it stands for.
  const amount = (raw: string, asset: string, shown: Shown = 'charge') => policy?.asset === asset ? orderMoney(raw, asset, policy, shown) : '미등록 자산';
  const paidUnits = (raw: string, asset: string) => orderUnits(raw, asset, policy, 'charge');
  const eligibleForPayment = (booking: Booking) => ['held', 'pending_payment'].includes(booking.state) && policy?.asset === booking.asset &&
    (booking.chainId === undefined || booking.chainId === policy.chain);

  const count = /^(?:[1-9]|1[0-9]|20)$/.test(party) ? Number(party) : 0;
  const slotBlocked = (slot: Slot) => busy || !!pending || !count || count > slot.remaining || slot.asset !== policy?.asset;

  const onEscrowDeposit = (entries?: Leg[]) => !!entries?.some(leg => leg.kind === 'deposit' && leg.state === 'paid');
  const escrowDeposit = !!policy && paysThroughEscrow(policy);
  /** Why "지금 결제" is off for this time, or undefined when it is on. */
  const payNowRefusal = (slot: Slot) => payNowGate(slot, escrowDeposit, deliveryWindow, clock);
  /** The same gate against fresh options, for a deposit that is about to start from a hold or a retry. */
  async function depositRefusal(slotId: string): Promise<string | undefined> {
    if (!branch) return undefined;
    const enrollment = await customerEnrollment(branch);
    const escrow = !!enrollment.payment && paysThroughEscrow(enrollment.payment);
    const slot = (await exchange(branch, 'options')).slots?.find(item => item.id === slotId);
    if (!slot) return escrow ? onSiteOnly : undefined;
    const window = escrow ? await readEscrowDeliveryWindow(enrollment.payment!) : undefined;
    return payNowGate(slot, escrow, window, Date.now());
  }

  async function run(action: () => Promise<void>, error: string) {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setMessage('');
    try {
      await action();
    } catch {
      setMessage(error);
    } finally {
      setBusy(false);
      running.current = false;
    }
  }

  async function workspace() {
    const devOrigin = parseDevTravelOrigin(devTravelOrigin);
    const origin = devOrigin ?? publicOrigin(approvedTravelOrigin);
    if (devOrigin && !getTravelDevBaseUrl()) {
      configureTravelDevBaseUrl(devOrigin);
    }
    const options = await publicJSON(`${origin}/v1/region-options`) as Region[];
    if (!Array.isArray(options) || !options.every(item => item && typeof item.code === 'string' && typeof item.name === 'string')) {
      throw new Error('Invalid published regions');
    }
    setEndpoint(origin);
    setRegions(options);
    return origin;
  }

  /** Clears what the phone's position produced, keeping a stay anchor the traveller chose themselves. */
  function forgetLocation() {
    setStayAnchor(current => current?.kind === 'here' ? initialAnchor : current);
    setNearbyItems([]);
  }

  async function locate(consents: AppConsent[], origin: string) {
    setLocationBusy(true);
    setLocationNote('');
    try {
      const position = await readDeviceLocation(consents);
      if (!mountedRef.current) return;
      if (!position.ok) {
        if (position.reason !== 'no-consent') setLocationNote(locationNotes[position.reason]);
        else setLocationAsk(true);
        return;
      }
      const client = v3Client ?? new TravelV3Client();
      const res = await client.nearbyPlaces({
        latitude: position.latitude,
        longitude: position.longitude,
        radiusKm: nearMeRadiusKm,
        ...(taxFreeBranchList.length > 0 ? {taxFreeBranches: taxFreeBranchList} : {}),
        limit: nearMeLimit,
      });
      if (!mountedRef.current) return;
      const found = (Array.isArray(res?.places) ? res.places : [])
        .filter(item => Number.isFinite(item?.distanceKm) && item.distanceKm <= nearMeRadiusKm);
      if (found.length === 0) {
        forgetLocation();
        setLocationNote('가까운 공개 여행지가 없습니다. 지역을 골라 찾아 주세요.');
        return;
      }
      setStayAnchor({latitude: position.latitude, longitude: position.longitude, label: myLocationLabel, kind: 'here'});
      setNearbyItems(found);
      mergeDiscoveredTaxFree(found.filter(item => item.taxFreeEligible && typeof item.place.branchRef === 'string').map(item => item.place.branchRef as string));
      try {
        await openMap(origin);
      } catch {
        if (mountedRef.current) setLocationNote('지도를 불러오지 못했습니다. 아래 목록에서 가까운 장소를 볼 수 있습니다.');
      }
    } catch {
      if (mountedRef.current) setLocationNote('가까운 여행지를 불러오지 못했습니다. 잠시 뒤 "내 위치로"를 다시 눌러 주세요.');
    } finally {
      if (mountedRef.current) setLocationBusy(false);
    }
  }

  /** On entering: ask once per edition, then read only if the owner agreed. A failure here never blocks the region flow. */
  async function startLocation(origin: string) {
    if (!locationSupported() || !locationConsentAvailable()) return;
    const consents = await loadLocationConsents().catch(() => undefined);
    if (!consents || !mountedRef.current) return;
    setLocationConsents(consents);
    const answer = locationAnswer(consents);
    if (answer === undefined) setLocationAsk(true);
    else if (answer === 'agreed') await locate(consents, origin);
  }

  async function answerLocation(agreed: boolean) {
    setLocationBusy(true);
    setLocationAskFailed(false);
    try {
      const consents = await saveLocationAnswer(agreed);
      if (!mountedRef.current) return;
      setLocationConsents(consents);
      setLocationAsk(false);
      if (agreed) await locate(consents, endpoint);
      else forgetLocation();
    } catch {
      if (mountedRef.current) setLocationAskFailed(true);
    } finally {
      if (mountedRef.current) setLocationBusy(false);
    }
  }

  function refreshLocation() {
    if (locationConsents && locationAnswer(locationConsents) === 'agreed') locate(locationConsents, endpoint).catch(() => {});
    else setLocationAsk(true);
  }

  const loadNearbyPlaces = useCallback(async (): Promise<void> => {
    const anchorTarget =
      stayAnchor ??
      (place && typeof place.latitude === 'number' && typeof place.longitude === 'number'
        ? {latitude: place.latitude, longitude: place.longitude, label: place.name}
        : undefined) ??
      (() => {
        const firstGeo = (catalog?.places ?? []).find(
          item => typeof item.latitude === 'number' && typeof item.longitude === 'number',
        );
        return firstGeo
          ? {latitude: firstGeo.latitude!, longitude: firstGeo.longitude!, label: firstGeo.name}
          : undefined;
      })();
    if (!anchorTarget) {
      setMessage('주변 추천을 조회할 기준 위치 좌표가 없습니다.');
      return;
    }
    setNearbyLoading(true);
    setMessage('');
    try {
      const client = v3Client ?? new TravelV3Client();
      const res = await client.nearbyPlaces({
        latitude: anchorTarget.latitude,
        longitude: anchorTarget.longitude,
        radiusKm: 5,
        ...(region?.code ? {region: region.code} : {}),
        ...(taxFreeBranchList.length > 0 ? {taxFreeBranches: taxFreeBranchList} : {}),
        limit: 6,
      });
      const list = Array.isArray(res?.places) ? res.places : [];
      setNearbyItems(list);
      const discovered = list
        .filter(item => item.taxFreeEligible && typeof item.place.branchRef === 'string')
        .map(item => item.place.branchRef as string);
      if (discovered.length > 0) mergeDiscoveredTaxFree(discovered);
    } catch {
      setMessage('주변 추천 장소를 불러오지 못했습니다. 잠시 후 다시 시도하세요.');
    } finally {
      setNearbyLoading(false);
    }
  }, [catalog?.places, mergeDiscoveredTaxFree, place, region?.code, stayAnchor, taxFreeBranchList, v3Client]);

  const handleOpenExternalNav = useCallback(async (provider: ExternalMapProvider, target: Place): Promise<void> => {
    if (typeof target.latitude !== 'number' || typeof target.longitude !== 'number') {
      setMessage('공개 좌표가 없는 장소입니다.');
      return;
    }
    const res = await openExternalNavigation(provider, {
      name: target.name,
      latitude: target.latitude,
      longitude: target.longitude,
      address: target.address,
    });
    if (!res.ok) {
      setMessage('외부 지도 앱을 열지 못했습니다. 주소를 복사해 검색해 주세요.');
    }
  }, []);

  const loadPaymentBookings = useCallback(async () => {
    if (!bookingScope) return;
    const revision = ++bookingRevision.generation;
    setBookingLoading(true);
    setPaymentReview(undefined);
    setCancelling(undefined);
    setBookings(undefined);
    setLegs({});
    setPolicy(undefined);
    setMessage('');
    try {
      const {scope, payment} = await customerEnrollment(bookingScope.branch);
      if (scope.subjectRef !== bookingScope.customer || scope.tenantRef !== bookingScope.tenant)
        throw new Error('Booking enrollment changed');
      if (revision !== bookingRevision.generation) return;
      const result = await exchange(bookingScope.branch, 'my-bookings', undefined, undefined, bookingScope);
      if (revision !== bookingRevision.generation) return;
      setPolicy(payment);
      setBookings(result.bookings ?? []);
    } catch {
      if (revision === bookingRevision.generation) {
        setCheckout(undefined);
        setMessage('이 계정에서 예약을 열 수 없습니다.');
      }
    } finally {
      if (revision === bookingRevision.generation) setBookingLoading(false);
    }
  }, [bookingRevision, bookingScope]);

  useEffect(() => {
    if (bookingScope) return;
    let origin: string | undefined;
    workspace().then(found => { origin = found; })
      .catch(() => setMessage('승인된 여행 서비스 설정을 확인한 후 다시 시도하세요.'))
      .finally(() => setLoading(false))
      .then(() => origin ? startLocation(origin) : undefined)
      .catch(() => {});
    // Runs once on entering; the handlers it starts use only setters, refs and props.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [bookingScope]);

  useEffect(() => {
    if (!bookingScope) return;
    loadPaymentBookings();
    const subscription = AppState.addEventListener('change', state => {
      if (state === 'active') {
        loadPaymentBookings();
      } else {
        bookingRevision.generation++;
        setBookings(undefined);
        setLegs({});
        setCancelling(undefined);
        setPaymentReview(undefined);
      }
    });
    return () => {
      bookingRevision.generation++;
      subscription?.remove();
    };
  }, [bookingRevision, bookingScope, loadPaymentBookings]);

  useEffect(() => {
    const timer = setInterval(() => setClock(Date.now()), 30_000);
    return () => clearInterval(timer);
  }, []);

  useEffect(() => {
    const subscription = AppState.addEventListener('change', state => {
      if (state !== 'active') {
        pickupHistory.generation++;
        setPickupOrders(undefined);
      }
    });
    return () => {
      pickupHistory.generation++;
      subscription?.remove();
    };
  }, [pickupHistory]);

  const scrollToSection = useCallback((section: 'top' | 'catalog' | 'place') => {
    const runScroll = (): void => {
      if (!mountedRef.current) return;
      const targetY = section === 'top' ? 0 : sectionY.current[section];
      scrollRef.current?.scrollTo({y: Math.max(0, targetY), animated: true});
    };
    if (typeof requestAnimationFrame === 'function') {
      if (pendingScrollFrame.current !== undefined && typeof cancelAnimationFrame === 'function') {
        cancelAnimationFrame(pendingScrollFrame.current);
      }
      pendingScrollFrame.current = requestAnimationFrame(() => {
        pendingScrollFrame.current = undefined;
        runScroll();
      });
    } else {
      runScroll();
    }
  }, []);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      if (pendingScrollFrame.current !== undefined && typeof cancelAnimationFrame === 'function') {
        cancelAnimationFrame(pendingScrollFrame.current);
        pendingScrollFrame.current = undefined;
      }
    };
  }, []);

  useEffect(() => {
    if (message) {
      scrollToSection('top');
    }
  }, [message, scrollToSection]);

  useEffect(() => () => {
    searchRequest.current?.abort();
    mapRequest.current?.abort();
  }, []);

  async function search(next: Region, revalidate = false, bypassRunningGuard = false, originOverride?: string) {
    if (!bypassRunningGuard && running.current && !mapRequest.current) return;
    const activeEndpoint = originOverride ?? endpoint;
    searchRequest.current?.abort();
    mapRequest.current?.abort();
    const request = new AbortController();
    searchRequest.current = request;
    setSearching(true);
    setMessage('');
    setRetryRegion(next);
    try {
      const allowDevOrigin = Boolean(parseDevTravelOrigin(devTravelOrigin));
      const payload = await publicJSON(travelSearchURL(activeEndpoint, next.code, allowDevOrigin), revalidate, request.signal);
      if (request.signal.aborted) return;
      const found = readPublicCatalog(payload, next.code);
      const last = publication.current;
      if (last && (found.version === undefined || found.version < last.version)) throw new Error('Older public catalog');
      if (found.version !== undefined) {
        const digest = catalogDigest(found);
        const digests = last?.version === found.version ? last.digests : new Map<string, string>();
        if (digests.has(next.code) && digests.get(next.code) !== digest) throw new Error('Publication changed at the same version');
        digests.set(next.code, digest);
        publication.current = {version: found.version, digests};
      }
      if (region?.code !== next.code) setPlaceText('');
      setRegion(next);
      setPage(0);
      setDraft(undefined);
      setPlace(undefined);
      setSlots(undefined);
      setPublicBookingBrowse(false);
      setHoldRejected(undefined);
      loadedHoldScope.current = undefined;
      setPickupWindows(undefined);
      pickupHistory.generation++;
      setPickupOrders(undefined);
      setBookings(undefined);
      setLegs({});
      setCatalog(found);
      setRetryRegion(undefined);
      pendingScrollTarget.current = 'catalog';
      scrollToSection('catalog');
    } catch {
      if (!request.signal.aborted) setMessage(catalog
        ? '공개 정보를 갱신하지 못했습니다. 마지막으로 확인한 결과를 표시합니다.'
        : '지역의 공개 장소를 가져오지 못했습니다. 다시 시도하세요.');
    } finally {
      if (!request.signal.aborted) setSearching(false);
    }
  }

  function select(next: Place) {
    setPlace(next);
    setPolicy(undefined);
    setSlots(undefined);
    setPublicBookingBrowse(false);
    setHoldRejected(undefined);
    loadedHoldScope.current = undefined;
    setPickupWindows(undefined);
    pickupHistory.generation++;
    setPickupOrders(undefined);
    setBookings(undefined);
    setLegs({});
    setMessage('');
    pendingScrollTarget.current = 'place';
    scrollToSection('place');
  }

  async function openMap(originOverride?: string) {
    const activeEndpoint = originOverride ?? endpoint;
    const request = new AbortController();
    mapRequest.current = request;
    try {
      const info = await publicJSON(`${activeEndpoint}/v1/map`, false, request.signal) as MapInfo;
      if (request.signal.aborted) return;
      if (!Number.isInteger(info.minZoom) || !Number.isInteger(info.maxZoom) ||
          info.minZoom < 0 || info.maxZoom > 19 || info.minZoom > info.maxZoom ||
          typeof info.attribution !== 'string' || !info.attribution) throw new Error('Invalid public map');
      setMapInfo(info);
      setMapAttempt(current => current + 1);
      setMode('map');
    } catch (error) {
      if (!request.signal.aborted) throw error;
    } finally {
      if (mapRequest.current === request) mapRequest.current = undefined;
    }
  }

  async function loadBookingOptions() {
    if (!branch || !place) return;
    let enrollment: Awaited<ReturnType<typeof customerEnrollment>> | undefined;
    let enrollmentError: unknown;
    if (Http) {
      try {
        enrollment = await customerEnrollment(branch);
      } catch (err) {
        enrollmentError = err;
      }
    }
    if (!enrollment) {
      const devPost = devTravelOrigin ? devEntrance(devTravelOrigin) : undefined;
      const entrance = publicTravelEntrance ?? configuredEntrance() ?? (devPost ? new CustomerEntrance(devPost) : undefined);
      if (!entrance) {
        throw enrollmentError instanceof Error ? enrollmentError : new Error('Customer enrollment required for this branch');
      }
      const body = await entrance.travelOptions(branch);
      const publicSlots = parsePublicTravelSlots(body);
      setPolicy(undefined);
      setPending(undefined);
      setHoldRejected(undefined);
      loadedHoldScope.current = undefined;
      setPublicBookingBrowse(true);
      setSlots(publicSlots);
      return;
    }
    const journal = holdJournal(enrollment.scope);
    const checkpoint = readHold(await Http!.loadJournal(journal), branch);
    setPolicy(enrollment.payment);
    setDeliveryWindow(undefined);
    if (enrollment.payment && paysThroughEscrow(enrollment.payment)) setDeliveryWindow(await readEscrowDeliveryWindow(enrollment.payment));
    setPublicBookingBrowse(false);
    if (checkpoint && checkpoint.place !== place.id) {
      setSlots(undefined);
      setMessage('같은 지점의 다른 장소에서 확인 중인 예약이 있습니다. 처음 요청한 장소에서 확인해 주세요.');
      return;
    }
    loadedHoldScope.current = journal;
    setPending(checkpoint);
    setHoldRejected(undefined);
    if (checkpoint) {
      setSlots(undefined);
      setParty(String(checkpoint.intent.partySize));
      setMessage('이 장소에서 보낸 예약 결과를 확인하고 있습니다. 같은 요청을 다시 시도해 주세요.');
      return;
    }
    const reply = await exchange(branch, 'options', undefined, journal);
    if (!Array.isArray(reply.slots)) throw new Error('Missing booking options');
    setSlots(reply.slots);
  }

  async function book(requested: BookingMode, slot?: Slot, onSite = false) {
    if (!branch || !place || !Http || (!pending && (!slot || slot.asset !== policy?.asset || count < 1 || count > slot.remaining))) return;
    const enrollment = await customerEnrollment(branch);
    const journal = holdJournal(enrollment.scope);
    if (journal !== loadedHoldScope.current) {
      setSlots(undefined);
      setPending(undefined);
      throw new Error('Booking enrollment changed');
    }
    const stored = readHold(await Http.loadJournal(journal), branch);
    if (stored && stored.place !== place.id) throw new Error('Booking place changed');
    if (pending && stored?.intent.requestKey !== pending.intent.requestKey) throw new Error('Booking recovery changed');
    if (!pending && stored) {
      setSlots(undefined);
      setPending(stored);
      setParty(String(stored.intent.partySize));
      setMessage('먼저 보낸 예약 결과를 확인해 주세요.');
      return;
    }
    const intent = stored?.intent ?? {
      branch, slot: slot!.id, requestKey: commerceRequestId(fromBase64(await Http.randomBytes(16))),
      partySize: count, termsVersion: slot!.termsVersion, asset: slot!.asset,
      deposit: (BigInt(slot!.deposit) * BigInt(count)).toString(),
      balance: (BigInt(slot!.balance) * BigInt(count)).toString(),
    };
    // A retry resends the recorded mode; only a fresh request takes the button's mode.
    const mode: BookingMode = onSite ? 'reserve' : stored?.mode ?? requested;
    const checkpoint: HoldCheckpoint = stored ?? {place: place.id, startsAt: slot!.startsAt, mode, intent};
    if (!stored) await Http.saveJournal(journal, JSON.stringify(checkpoint));
    setPending(checkpoint);
    const reply = await exchange(intent.branch, mode, intent, journal);
    // P05 checks the original request key before capacity or terms.
    if (reply.error === 'sold_out' || reply.error === 'terms_changed') {
      await Http.saveJournal(journal, '');
      setSlots(undefined);
      setPending(undefined);
      setHoldRejected(reply.error);
      return;
    }
    if (!reply.booking || !matchesHold(reply.booking, intent)) throw new Error('Missing original booking');
    await Http.saveJournal(journal, '');
    setBookings([reply.booking]);
    setSlots(undefined);
    setPending(undefined);
    // An on-site booking has no payment legs to look up.
    if (mode === 'hold') await refreshLegs(reply.booking);
  }

  async function reviewLeg(booking: Booking, kind: TravelLegKind) {
    if (!branch) return;
    const revision = bookingRevision.generation;
    const {scope} = await customerEnrollment(branch);
    const expected = bookingScope ?? {branch, customer: scope.subjectRef, tenant: scope.tenantRef};
    const reply = await exchange(branch, 'reopen', {booking: booking.id}, undefined, expected);
    if (revision !== bookingRevision.generation) return;
    if (reply.booking?.id !== booking.id) throw new Error('Missing original booking');
    const current = reply.booking;
    const original = await refreshLegs(current, expected);
    if (revision !== bookingRevision.generation) return;
    const leg = original?.find(entry => entry.kind === kind);
    const payment = {booking: current, kind, scope: expected};
    if (leg && leg.state === 'checking') {
      setCheckout({branch, sale: leg.saleRef, bookingPayment: payment});
      return;
    }
    if (!eligibleForPayment(current) || !original || leg && ['paid', 'closed'].includes(leg.state) ||
        kind === 'balance' && !original.some(entry => entry.kind === 'deposit' && entry.state === 'paid' &&
          entry.amount === current.deposit && entry.refunded === '0' && !!entry.receiptRef))
      throw new Error('Booking payment unavailable');
    const refusal = kind === 'deposit' ? await depositRefusal(current.slot) : undefined;
    if (revision !== bookingRevision.generation) return;
    if (refusal !== undefined) throw new Error(refusal);
    setPaymentReview(payment);
  }

  async function startLeg(payment: TravelBookingPayment) {
    const {scope, booking, kind} = payment;
    const revision = bookingRevision.generation;
    const refusal = kind === 'deposit' ? await depositRefusal(booking.slot) : undefined;
    if (refusal !== undefined) { setPaymentReview(undefined); setMessage(refusal); return; }
    const reply = await exchange(scope.branch, `start-${kind}`, {booking: booking.id}, undefined, scope);
    if (revision !== bookingRevision.generation) return;
    if (!reply.saleRef || !pickupRef.test(reply.saleRef)) throw new Error('Missing booking order');
    setCheckout({branch: scope.branch, sale: reply.saleRef, bookingPayment: payment});
    setPaymentReview(undefined);
  }

  async function refreshLegs(booking: Booking, expected = bookingScope) {
    if (!branch) return;
    const revision = bookingRevision.generation;
    const reply = await exchange(branch, 'legs', {booking: booking.id}, undefined, expected);
    if (revision !== bookingRevision.generation) return;
    if (!Array.isArray(reply.legs)) throw new Error('Missing original booking payments');
    const checkedAt = new Date().toISOString();
    const entries = reply.legs.map(leg => ({...leg, lastObservedAt: checkedAt}));
    setLegs(current => ({...current, [booking.id]: entries}));
    return entries;
  }

  async function cancel(booking: Booking, scope: TravelBookingScope) {
    if (!branch || branch !== scope.branch) return;
    const revision = bookingRevision.generation;
    await exchange(branch, 'cancel', {booking: booking.id}, undefined, scope);
    if (revision !== bookingRevision.generation) return;
    // A reserved booking never had payment legs, so there is nothing to look up.
    if (booking.state !== 'reserved') await refreshLegs(booking, scope);
    const result = await exchange(branch, 'my-bookings', undefined, undefined, scope);
    if (revision === bookingRevision.generation) setBookings(result.bookings ?? []);
  }

  async function previewCancellation(booking: Booking) {
    if (!branch) return;
    const revision = bookingRevision.generation;
    const request = ++cancellationRevision.generation;
    setCancelling(undefined);
    const {scope: enrolled} = await customerEnrollment(branch);
    const scope = bookingScope ?? {branch, customer: enrolled.subjectRef, tenant: enrolled.tenantRef};
    if (revision !== bookingRevision.generation || request !== cancellationRevision.generation) return;
    const reply = await exchange(branch, 'cancel-preview', {booking: booking.id}, undefined, scope);
    if (revision !== bookingRevision.generation || request !== cancellationRevision.generation) return;
    const preview = reply.cancellationPreview;
    if (!preview || typeof preview.canCancel !== 'boolean' || !Number.isFinite(Date.parse(preview.cancellationDeadline)) ||
      (booking.cancellationDeadline !== undefined &&
        Date.parse(booking.cancellationDeadline) !== Date.parse(preview.cancellationDeadline)) ||
      !Array.isArray(preview.legs) || preview.legs.length > 2 || preview.legs.some(leg =>
        !leg || !['deposit', 'balance'].includes(leg.kind) || !pickupRef.test(leg.saleRef) ||
        typeof leg.paymentState !== 'string' || (leg.refundExpected !== undefined &&
          (leg.paymentState !== 'paid' || !/^(0|[1-9][0-9]*)$/.test(leg.refundExpected))))) {
      throw new Error('Invalid cancellation preview');
    }
    setCancelling({booking: booking.id, scope, preview: {
      ...preview,
      canCancel: preview.canCancel && Date.parse(preview.cancellationDeadline) > Date.now(),
    }});
  }

  async function loadPickupHistory(pickupBranch: string) {
    const revision = ++pickupHistory.generation;
    setPickupOrders(undefined);
    try {
      const enrollment = await customerEnrollment(pickupBranch);
      if (revision !== pickupHistory.generation) return;
      const wire = JSON.stringify({travel: {operation: 'pickup-orders', branch: pickupBranch}});
      const raw = typeof Http!.exchangeScoped === 'function'
        ? await Http!.exchangeScoped('customer', customerDigest(enrollment.raw), wire)
        : await Http!.exchange('customer', wire);
      if (revision !== pickupHistory.generation) return;
      const current = await customerEnrollment(pickupBranch);
      if (revision !== pickupHistory.generation) return;
      if (current.raw !== enrollment.raw) throw new Error('Pickup enrollment changed');
      setPickupOrders(readPickupCustomer(raw));
    } catch (error) {
      if (revision === pickupHistory.generation) throw error;
    }
  }

  async function openMyTripBooking() {
    setMyTripBookingError(false);
    try {
      if (!Http) throw new Error('Customer service unavailable');
      const enrolled = commerceProfile(await Http.loadProfile('customer'), 'customer');
      if (enrolled.expiresAt <= Math.floor(Date.now() / 1000)) throw new Error('Customer enrollment expired');
      setMyTripBooking({branch: enrolled.branchRef, customer: enrolled.subjectRef, tenant: enrolled.tenantRef});
    } catch {
      setMyTripBookingError(true);
    }
  }

  const activeProfileConsent = v3Consents ? activeConsentFor(v3Consents, 'profile') : undefined;
  const activeRecommendationConsent = v3Consents ? activeConsentFor(v3Consents, 'recommendation') : undefined;
  const activeConciergeConsent = v3Consents ? activeConsentFor(v3Consents, 'concierge') : undefined;
  const activeMemoryConsent = v3Consents ? activeConsentFor(v3Consents, 'memories', 'memory_journal') : undefined;

  if (myTripBooking) return <TravelHome back={() => setMyTripBooking(undefined)} backLabel="내 여행으로 돌아가기"
    bookingScope={myTripBooking} permission={permission} />;
  if (v3Screen === 'concierge') return <TravelConciergeScreen
    client={v3Client}
    consentRevision={activeConciergeConsent?.revision}
    consents={v3Consents}
    onGrantConsent={grantV3Consent}
    linkedOrder={place ? {placeId: place.id, branchId: branch ?? pickup, storeName: place.name} : undefined}
    onNavigate={handleConciergeNavigate}
    onBack={() => setV3Screen(undefined)} />;
  if (v3Screen === 'profile') return <TravelProfileScreen
    client={v3Client}
    consentRevision={activeProfileConsent?.revision}
    recommendationConsentRevision={activeRecommendationConsent?.revision}
    consents={v3Consents}
    onGrantConsent={grantV3Consent}
    taxFreeBranches={taxFreeBranchList}
    onTaxFreeBranchesDiscovered={mergeDiscoveredTaxFree}
    catalogVersion={catalog?.version ?? 1}
    onAnchorChange={setStayAnchor}
    onSelectPlace={picked => { setV3Screen(undefined); setMyTrip(false); select(picked); }}
    onBack={() => setV3Screen(undefined)} />;
  if (v3Screen === 'memories') return <TravelMemoriesScreen
    client={v3Client}
    consentRevision={activeMemoryConsent?.revision}
    consentExpiresAt={activeMemoryConsent?.expiresAt}
    consentPurpose={activeMemoryConsent?.purpose === 'memory_journal' ? 'memory_journal' : 'memories'}
    consents={v3Consents}
    onGrantConsent={grantV3Consent}
    initialPlace={place}
    places={catalog?.places}
    onBack={() => setV3Screen(undefined)} />;
  if (privateTravelOpen) return <TravelPrivate back={() => setPrivateTravelOpen(undefined)}
    backLabel={myTrip ? '내 여행으로 돌아가기' : undefined} initialScreen={privateTravelOpen}
    place={myTrip && privateTravelOpen === 'review' ? undefined : place}
    catalogVersion={catalog?.version} places={catalog?.places ?? []} />;

  if (myTrip) return <ScrollView keyboardShouldPersistTaps="handled">
    <Text accessibilityRole="header" style={styles.title}>나의 여행</Text>
    <Text>선택형 기록과 추천 동의 없이도 장소 탐색은 가능합니다.</Text>
    <Text>예약은 예약 상세에서 확인하세요.</Text>
    <Text>여행 기록은 선택 사항입니다.</Text>
    <Action label="예약" disabled={busy} onPress={() => {run(openMyTripBooking, '예약 상태를 확인할 수 없습니다.');}} />
    {myTripBookingError && <Text accessibilityRole="alert">예약을 열려면 승인된 고객 등록을 확인해 주세요.</Text>}
    <Action label="후기" disabled={busy} onPress={() => setPrivateTravelOpen('review')} />
    <Action label="스탬프" disabled={busy} onPress={() => setPrivateTravelOpen('stamps')} />
    <Action label="기록과 동의" disabled={busy} onPress={() => setPrivateTravelOpen('records')} />
    <Action label="AI 코스" disabled={busy} onPress={() => setPrivateTravelOpen('itinerary')} />
    <Action label="챌린지" disabled={busy} onPress={() => setPrivateTravelOpen('challenge')} />
    <Action label="AI 실시간 상담" disabled={busy} onPress={() => setV3Screen('concierge')} />
    <Action label="맞춤 여행 프로필·추천" disabled={busy} onPress={() => setV3Screen('profile')} />
    <Action label="내 여행 동선·기억" disabled={busy} onPress={() => setV3Screen('memories')} />
    <Action label="탐색" disabled={busy} onPress={() => setMyTrip(false)} />
  </ScrollView>;
  if (checkout) return <CustomerOrders back={() => {
    setCheckout(undefined);
    if (checkout.pickup) setPickupWindows(undefined);
    const booking = checkout.bookingPayment?.booking;
    if (booking) {
      run(async () => { await refreshLegs(booking, checkout.bookingPayment?.scope); }, '예약 지급 상태를 확인할 수 없습니다.');
    }
  }} initialLocator="" permission={permission} travelCheckout={checkout} />;

  if (paymentReview) return <ScrollView keyboardShouldPersistTaps="handled">
    <Action label="원예약으로" onPress={() => setPaymentReview(undefined)} disabled={busy} />
    <BookingPaymentTerms payment={paymentReview} policy={policy} />
    {!!message && <Text accessibilityRole="alert" accessibilityLiveRegion="assertive">{message}</Text>}
    <Action label="이 조건으로 지급 주문 열기" disabled={busy}
      onPress={() => {run(() => startLeg(paymentReview), '응답을 확인하지 못했습니다. 같은 예약의 지급 주문을 다시 여세요.');}} />
  </ScrollView>;

  const bookingDetails = bookings && (bookings.length ? bookings.map(item => {
    const entries = legs[item.id];
    const paid = entries?.filter(leg => leg.state === 'paid') ?? [];
    const paidAmount = paid.reduce((total, leg) => total + BigInt(leg.amount), 0n);
    const fullAmount = BigInt(item.deposit) + BigInt(item.balance);
    const inProgress = entries?.some(leg => leg.refundState === 'waiting-refund' || leg.refundState === 'waiting-payment');
    const hasRefund = paid.some(leg => leg.refunded !== '0');
    const cancellation = cancelling?.booking === item.id && cancelling.scope.branch === branch ? cancelling : undefined;
    const cancellationAvailable = cancellation?.preview.canCancel && Date.parse(cancellation.preview.cancellationDeadline) > Date.now();
    const onSite = item.state === 'reserved';
    // For a reserved booking expiresAt is the slot start; the server refuses cancel from then on.
    const started = onSite && clock >= Date.parse(item.expiresAt);
    const total = amount((paidUnits(item.deposit, item.asset) + paidUnits(item.balance, item.asset)).toString(), item.asset);
    return <View key={item.id} style={styles.item}>
      <Text selectable>{`예약 참조 ${item.id}`}</Text>
      <Text>{bookingStates[item.state] ?? '예약 상태 확인 중'} · {item.partySize}명</Text>
      <Text>{formatKSTDateTime(item.expiresAt, true)}</Text>
      <Text>{`총액 ${total}`}</Text>
      {onSite ? <Text>{`현장에서 결제할 금액 ${total}`}</Text> :
        <Text>예약금 {amount(item.deposit, item.asset)} · 잔금 {amount(item.balance, item.asset)}</Text>}
      {escrowDeposit && onEscrowDeposit(entries) && <>
        <Text>예약금 결제 완료 · 주문 보관 계약에 맡겨졌습니다</Text>
        <Text>잔금 {amount(item.balance, item.asset)}은 현장에서 결제합니다</Text>
        <Text>{`취소 기한 전까지 취소할 수 있습니다. ${escrowDepositPolicy}`}</Text>
      </>}
      {paidAmount === fullAmount && <Text>{item.balance === '0' ? '예약금 지급이 확인됐어요' : '예약금과 잔금이 확인됐어요'}</Text>}
      {inProgress && <Text>{hasRefund ? '부분 환불' : '환불 확인 중'}</Text>}
      {started ? <Text>이용 시각이 지났습니다 · 현장 결제</Text> : <BookingPolicy terms={cancellation && item.cancellationDeadline === undefined ?
        {...item,cancellationDeadline:cancellation.preview.cancellationDeadline} : item} />}
      {!started && ['held', 'pending_payment', 'reserved'].includes(item.state) && (cancellation ? <View>
        {cancellationAvailable ? <>
          <Text>{onSite ? '현장 결제 예약은 미리 결제한 금액이 없어 환불액이 없습니다. 취소하면 예약이 해제됩니다.' : '이 예약을 취소할 때의 예상 환불액입니다.'}</Text>
          {cancellation.preview.legs.map(leg => <View key={leg.saleRef}>
            <Text>{leg.kind === 'deposit' ? '예약금' : '잔금'} {leg.refundExpected === undefined ?
              '지급이 확정되지 않아 예상 환불액을 표시할 수 없습니다.' : `예상 환불 ${amount(leg.refundExpected, item.asset, 'refund')}`}</Text>
          </View>)}
          <Action label="예약 취소 요청 확인" disabled={busy}
            onPress={() => {run(async () => {
              if (Date.parse(cancellation.preview.cancellationDeadline) <= Date.now()) {
                setCancelling(undefined);
                throw new Error('The cancellation deadline has passed');
              }
              await cancel(item, cancellation.scope);
              setCancelling(undefined);
            }, '취소 가능 시간과 예약의 현재 상태를 확인해 주세요.');}} />
        </> : <Text>이 예약은 현재 취소할 수 없습니다.</Text>}
        <Action label="예약 유지" disabled={busy} onPress={() => setCancelling(undefined)} />
      </View> : <Action label="예약 취소 검토" disabled={busy}
        onPress={() => {run(() => previewCancellation(item), '이 예약의 예상 환불액을 확인할 수 없습니다.');}} />)}
      {!onSite && <Action label="예약 지급 및 영수증 조회" disabled={busy}
        onPress={() => {run(async () => { await refreshLegs(item); }, '예약 지급 상태를 확인할 수 없습니다.');}} />}
      {/* A booking has one deposit and one balance at most: each payment is told by its kind and its amount. */}
      {entries?.map(leg => <View key={leg.saleRef} style={styles.item}>
        <Text>{leg.kind === 'deposit' ? '예약금' : '잔금'} {amount(leg.amount, item.asset)}</Text>
        <Text>{leg.state === 'paid' ? '지급 확정' : leg.state === 'closed' ? '지급 종료' :
          leg.state === 'preview' ? '견적 요청 전' : leg.state === 'issued' ? '견적 발행 · 지급 미확정' : '지급 확인 중'}</Text>
        {!!leg.lastObservedAt && <Text>마지막 조회 {formatKSTDateTime(leg.lastObservedAt, true)}</Text>}
        {!!leg.receiptRef && <Text selectable>원 지급 영수증 {leg.receiptRef}</Text>}
        {leg.refunded !== '0' && <Text>{`확정 환불 ${amount(leg.refunded, item.asset, 'refund')}`}</Text>}
        {leg.refundState === 'waiting-payment' && <Text>원 지급 확인 후 환불 여부 조회</Text>}
        {leg.refundState === 'not-due' && leg.state === 'paid' && <Text>해당 지급의 조건상 환불 없음</Text>}
        {leg.refundState === 'waiting-refund' && <Text>{leg.kind === 'deposit' ? '예약금 환불 확인 중' : '잔금 환불 확인 중'}</Text>}
        {leg.refundExpected !== undefined && leg.refundExpected !== '0' &&
          <Text>조건에 따른 환불액 {amount(leg.refundExpected, item.asset, 'refund')}</Text>}
      </View>)}
      {eligibleForPayment(item) && entries && !entries.some(leg => leg.kind === 'deposit' && ['paid', 'closed'].includes(leg.state)) &&
        <Action label={entries.some(leg => leg.kind === 'deposit' && leg.state === 'checking') ? '같은 예약금 주문 조회' : '예약금 결제 검토'} disabled={busy}
          onPress={() => {run(() => reviewLeg(item, 'deposit'), '예약금 지급을 열 수 없습니다.');}} />}
      {eligibleForPayment(item) && !escrowDeposit && item.balance !== '0' && entries?.some(leg => leg.kind === 'deposit' && leg.state === 'paid' && !!leg.receiptRef && leg.refunded === '0') &&
        !entries.some(leg => leg.kind === 'balance' && ['paid', 'closed'].includes(leg.state)) &&
        <Action label={entries.some(leg => leg.kind === 'balance' && leg.state === 'checking') ? '같은 잔금 주문 조회' : '잔금 결제 검토'} disabled={busy}
          onPress={() => {run(() => reviewLeg(item, 'balance'), '잔금 지급을 열 수 없습니다.');}} />}

    </View>;
  }) : <Text>확인할 예약이 없습니다.</Text>);

  if (bookingScope) return <ScrollView keyboardShouldPersistTaps="handled">
    <Action label={backLabel ?? "내 결제로"} onPress={back} />
    <Text style={styles.title}>내 여행 예약</Text>
    {bookingLoading && <Text>예약 상태 확인 중</Text>}
    {!!message && <Text accessibilityRole="alert" accessibilityLiveRegion="assertive">{message}</Text>}
    <Action label="예약 다시 조회" onPress={loadPaymentBookings} disabled={bookingLoading || commerceBusy} />
    {bookingDetails}
  </ScrollView>;

  return <View style={styles.container}>
    {!!message && (
      <View style={styles.alertBanner} testID="travel-error-banner">
        <Text accessibilityRole="alert" accessibilityLiveRegion="assertive" style={styles.alertText}>{message}</Text>
      </View>
    )}
    <ScrollView ref={scrollRef} keyboardShouldPersistTaps="handled" style={styles.scroll}>
    <Action label={backLabel ?? "지갑으로 돌아가기"} disabled={commerceBusy} onPress={back} />
    <Text style={styles.title}>여행지 찾기</Text>
    <Action label="내 여행" disabled={busy} onPress={() => {setMyTripBookingError(false); setMyTrip(true);}} />
    <Action label="여행 기록과 동의" onPress={()=>setPrivateTravelOpen('records')} />
    <View style={styles.row}>
      <Action label="AI 실시간 상담" disabled={busy} onPress={() => setV3Screen('concierge')} />
      <Action label="맞춤 여행 프로필·추천" disabled={busy} onPress={() => setV3Screen('profile')} />
      <Action label="내 여행 동선·기억" disabled={busy} onPress={() => setV3Screen('memories')} />
    </View>
    {locationConsents !== undefined && <>
      {locationAsk ? <LocationSheet busy={locationBusy} failed={locationAskFailed}
        agree={() => {answerLocation(true).catch(() => {});}} decline={() => {answerLocation(false).catch(() => {});}} />
        : <View style={styles.row}>
          <Action label="내 위치로" disabled={locationBusy || busy} onPress={refreshLocation} />
          {locationAnswer(locationConsents) === 'agreed' &&
            <Action label="위치 사용 끄기" disabled={locationBusy} onPress={() => {answerLocation(false).catch(() => {});}} />}
        </View>}
      {locationBusy && !locationAsk && <Text>현재 위치를 확인하는 중입니다.</Text>}
      {!!locationNote && <Text accessibilityRole="alert" testID="travel-location-note">{locationNote}</Text>}
    </>}
    {loading ? <Text>공개 지역을 불러오는 중입니다.</Text> : !endpoint ?
      <Action label="여행 서비스 다시 연결" disabled={busy} onPress={() => {run(async () => {await workspace();}, '승인된 여행 서비스 설정을 확인해 주세요.');}} />
      : <>
        <TextInput placeholderTextColor={inputPlaceholder} accessibilityLabel="지역 이름" placeholder="지역 이름 예시 서울" editable={!busy && !pending}
          value={regionText} onChangeText={setRegionText} style={styles.input} />
        {matchingRegions.map(option => <Action key={option.code} label={option.name} disabled={(commerceBusy && !mapRequest.current) || !!pending}
          onPress={() => {search(option);}} />)}
        {!matchingRegions.length && <Text>일치하는 지역이 없습니다.</Text>}
      </>}
    {retryRegion && !busy && <Action label={`${retryRegion.name} 검색 다시 시도`} disabled={!!pending}
      onPress={() => {search(retryRegion, true);}} />}
    {stayAnchor?.kind === 'here' && nearbyItems.length > 0 && !catalog && <View style={styles.nearbyCard} testID="travel-near-me">
      <Text style={styles.nearbyTitle}>내 위치 주변 여행지</Text>
      {mode === 'map' && mapInfo && <TravelMap key={`here/${mapAttempt}/${stayAnchor.latitude},${stayAnchor.longitude}`}
        origin={endpoint} info={mapInfo} places={nearbyItems.map(item => item.place)} select={select} fallback={() => setMode('list')}
        disabled={busy || !!pending} anchor={stayAnchor} taxFreeBranches={taxFreeBranchSet} onOpenStore={openStore} nearbyItems={nearbyItems} />}
      {nearbyItems.map(item => <View key={item.place.id} style={styles.nearbyRow}>
        <Action label={item.place.name} disabled={busy || !!pending} onPress={() => select(item.place)} />
        <Text style={styles.nearbyMeta}>{[
          formatDistanceKm(item.distanceKm),
          item.place.category === 'attraction' ? '명소' : item.place.category === 'restaurant' ? '맛집' : '',
          item.walkMinutes !== undefined ? `도보 ${item.walkMinutes}분` : '',
          item.taxFreeEligible || isPlaceTaxFree(item.place, taxFreeBranchSet) ? '즉시 면세 · Tax-Free' : '',
        ].filter(Boolean).join(' · ')}</Text>
      </View>)}
    </View>}
    {catalog && <View
      testID="travel-catalog-section"
      onLayout={event => {
        sectionY.current.catalog = event.nativeEvent.layout.y;
        if (pendingScrollTarget.current === 'catalog') {
          pendingScrollTarget.current = undefined;
          scrollToSection('catalog');
        }
      }}
    >
      {catalog.environment === 'synthetic' && <Text>시험용 장소 데이터</Text>}
      <Text style={styles.heading}>{region?.name}</Text>
      <TextInput placeholderTextColor={inputPlaceholder} accessibilityLabel="장소 이름" placeholder="장소 이름 또는 공개 주소" value={placeText}
        editable={!busy && !pending} onChangeText={value => {setPlaceText(value); setPage(0);}} style={styles.input} />
      <View style={styles.row}>
        <Action label="전체" onPress={() => applyFilters({...filters, category: 'all'})} />
        <Action label="맛집" onPress={() => applyFilters({...filters, category: 'restaurant'})} />
        <Action label="명소" onPress={() => applyFilters({...filters, category: 'attraction'})} />
        <Action label="필터" onPress={() => setDraft({...filters})} />
        {filtersActive && <Action label="필터 해제" onPress={() => applyFilters(defaultPlaceFilters)} />}
      </View>
      {draft && <View style={styles.item}>
        <Text style={styles.heading}>찾고 싶은 장소를 선택하세요</Text>
        <View style={styles.row}>
          {([['all', '유형 전체'], ['restaurant', '맛집 유형'], ['attraction', '명소 유형']] as const).map(([value, label]) =>
            <Action key={value} label={label} selected={draft.category === value}
              onPress={() => setDraft({...draft, category: value})} />)}
        </View>
        <Action label="영업 중" selected={draft.openNow} onPress={() => setDraft({...draft, openNow: !draft.openNow})} />
        <Text>현재 시각을 장소의 게시 영업시간과 비교합니다.</Text>
        <Action label="예약 가능" selected={draft.booking} onPress={() => setDraft({...draft, booking: !draft.booking})} />
        <Text>예약 기능이 있는 장소를 찾습니다. 좌석은 날짜와 인원을 선택한 후 확인합니다.</Text>
        <View style={styles.row}>
          <Action label="필터 적용" onPress={() => {setClock(Date.now()); applyFilters(draft);}} />
          <Action label="취소" onPress={() => setDraft(undefined)} />
        </View>
      </View>}
      {filtersActive && <Text>적용한 필터 · {[
        filters.category === 'restaurant' ? '맛집' : filters.category === 'attraction' ? '명소' : '',
        filters.openNow ? '게시 시간 기준 영업 중' : '', filters.booking ? '예약 기능 있음' : '',
      ].filter(Boolean).join(' · ')}</Text>}
      <View style={styles.row}>
        <Action label="목록" selected={mode === 'list'} onPress={() => {mapRequest.current?.abort(); setMode('list');}} />
        <Action label="지도" selected={mode === 'map'} disabled={busy} onPress={() => {run(openMap, '지도를 불러오지 못했습니다. 목록에서 같은 장소를 볼 수 있습니다.');}} />
        <Action label={nearbyLoading ? '주변 추천 조회 중…' : '주변 추천 장소 보기'} disabled={busy || nearbyLoading} onPress={() => {loadNearbyPlaces().catch(() => {});}} />
        {region && <Action label="공개 장소 정보 다시 조회" disabled={busy || !!pending}
          onPress={() => {search(region, true);}} />}
      </View>
      {nearbyItems.length > 0 && mode === 'list' && (
        <View style={styles.nearbyCard} testID="travel-home-nearby-list">
          <Text style={styles.nearbyTitle}>
            {stayAnchor?.label ? `${stayAnchor.label} 주변 추천 장소` : '기준 위치 주변 추천 장소'}
          </Text>
          {nearbyItems.map(item => (
            <View key={item.place.id} style={styles.nearbyRow}>
              <Action label={item.place.name} disabled={busy || !!pending} onPress={() => select(item.place)} />
              <Text style={styles.nearbyMeta}>
                {[
                  formatDistanceKm(item.distanceKm),
                  item.walkMinutes !== undefined ? `도보 ${item.walkMinutes}분` : '',
                  item.transitMinutes !== undefined ? `대중교통 ${item.transitMinutes}분` : '',
                  item.taxFreeEligible || isPlaceTaxFree(item.place, taxFreeBranchSet) ? '즉시 면세 · Tax-Free' : '',
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </Text>
            </View>
          ))}
        </View>
      )}
      {mode === 'map' && mapInfo && pagePlaces.length > 0 && <>
        <TravelMap key={`${region?.code}/${mapAttempt}/${pagePlaces.find(geographicPoint)?.id ?? ''}`}
          origin={endpoint} info={mapInfo} places={pagePlaces} select={select} fallback={() => setMode('list')}
          disabled={busy || !!pending} anchor={stayAnchor} taxFreeBranches={taxFreeBranchSet}
          onOpenStore={openStore} nearbyItems={nearbyItems} />
        {pagePlaces.some(item => !geographicPoint(item)) && <Text>좌표가 공개되지 않은 장소는 목록에서 확인할 수 있습니다.</Text>}
      </>}
      {mode === 'list' && pagePlaces.map(result => <View key={result.id} style={styles.item}>
        <Action label={result.name} disabled={busy || !!pending} onPress={() => select(result)} />
        <Text>{result.address}</Text>
        <Text>{result.source} · {result.updatedAt}</Text>
        <Text>{openingLabel(result, clock)}</Text>
        {isPlaceTaxFree(result, taxFreeBranchSet) && <Text style={styles.taxFreeBadge}>즉시 면세 · Tax-Free 지원</Text>}
        {!!actionBranch(result, 'booking') && <Text>예약 기능 있음 · 좌석 미확인</Text>}
        <View style={styles.row}>
          {result.branchRef && openStore && (
            <Action label={`${result.name} 매장 열기`} disabled={busy || !!pending} onPress={() => openStore(result.branchRef!)} />
          )}
          {typeof result.latitude === 'number' && typeof result.longitude === 'number' && (
            <Action label={`${result.name} 길찾기`} disabled={busy} onPress={() => {handleOpenExternalNav('naver', result).catch(() => {});}} />
          )}
        </View>
      </View>)}
      {pageCount > 1 && <View style={styles.row}>
        <Text>공개 장소 {matchingPlaces.length}곳 · {visiblePage + 1} / {pageCount}쪽</Text>
        <Action label="이전 결과" disabled={visiblePage === 0} onPress={() => setPage(visiblePage - 1)} />
        <Action label="다음 결과" disabled={visiblePage + 1 === pageCount} onPress={() => setPage(visiblePage + 1)} />
      </View>}
      {!matchingPlaces.length && <Text>조건에 맞는 공개 장소가 없습니다.</Text>}
    </View>}
    {place && <View
      style={styles.item}
      testID="travel-place-section"
      onLayout={event => {
        sectionY.current.place = event.nativeEvent.layout.y;
        if (pendingScrollTarget.current === 'place') {
          pendingScrollTarget.current = undefined;
          scrollToSection('place');
        }
      }}
    >
      <Text style={styles.heading}>{place.name}</Text>
      <Text>{place.address}</Text>
      <Text>{place.source} · {place.updatedAt}</Text>
      <Text>{openingLabel(place, clock)}</Text>
      {isPlaceTaxFree(place, taxFreeBranchSet) && <Text style={styles.taxFreeBadge}>즉시 면세 · Tax-Free 지원</Text>}
      {branch && !slots && <Text>예약 기능 있음 · 좌석 미확인</Text>}
      {place.opening?.map(({weekday, opens, closes, timezone}, index) => <Text key={index}>{['일', '월', '화', '수', '목', '금', '토'][weekday]} {opens}–{closes} ({timezone})</Text>)}
      {place.branchRef && openStore && (
        <Action label="매장 정보·메뉴 보기" disabled={busy || !!pending} onPress={() => openStore(place.branchRef!)} />
      )}
      {typeof place.latitude === 'number' && typeof place.longitude === 'number' && (
        <View style={styles.row} testID="travel-place-external-nav">
          {buildExternalMapLinks({
            name: place.name,
            latitude: place.latitude,
            longitude: place.longitude,
            address: place.address,
          }).map(link => (
            <Action
              key={link.provider}
              label={link.label}
              disabled={busy}
              onPress={() => {handleOpenExternalNav(link.provider, place).catch(() => {});}}
            />
          ))}
        </View>
      )}
      <Action label="이 장소의 후기와 이용 자격" onPress={()=>setPrivateTravelOpen('review')} />
      <View style={styles.row}>
        <Action label="이 장소 AI 상담" onPress={() => setV3Screen('concierge')} />
        <Action label="이 장소 기억 남기기" onPress={() => setV3Screen('memories')} />
      </View>
      {pickup && <>
        <Action label="픽업 선주문" disabled={busy || !!pending} onPress={() => {
          run(async () => {
            const options = (await exchange(pickup, 'pickup-options')).pickupWindows;
            if (!Array.isArray(options)) throw new Error('Pickup windows unavailable');
            options.forEach(pickupLabel);
            setPickupWindows(options);
          }, '선택할 수 있는 픽업 시간을 확인하지 못했습니다.');
        }} />
        {pickupWindows && <>
          <Text>픽업 시간을 선택하세요. 좌석 예약은 만들지 않습니다.</Text>
          {pickupWindows.length === 0 && <Text>지금 선택할 수 있는 픽업 시간이 없습니다.</Text>}
          {pickupWindows.map(window => <Action key={window.id} label={`픽업 ${pickupLabel(window)} 선택`}
            disabled={busy} onPress={() => setCheckout({branch: pickup, pickup: {
              window: window.id, startsAt: window.startsAt, label: pickupLabel(window),
            }})} />)}
        </>}
        <Action label="내 픽업 주문" disabled={busy} onPress={() => {
          run(() => loadPickupHistory(pickup), '등록 지점의 픽업 주문을 확인하지 못했습니다.');
        }} />
        {pickupOrders?.length === 0 && <Text>이 지점의 픽업 주문이 없습니다.</Text>}
        {pickupOrders?.map(order => <Action key={order.saleRef} label={`픽업 ${formatPickupTime(order.startsAt,order.timezone)} · ${pickupStateLabel[order.state]}`}
          disabled={busy} onPress={() => setCheckout({branch: pickup, sale: order.saleRef, pickup: true})} />)}
        <Action label="저장한 픽업 주문 열기" disabled={busy} onPress={() => setCheckout({branch: pickup, pickup: true})} />
      </>}
      {branch && <>
        <Action label="예약 가능한 시간" disabled={busy || !!pending} onPress={() => {run(loadBookingOptions, '등록된 고객 자격과 현재 예약 가능 여부를 확인해 주세요.');}} />
        {holdRejected && <>
          <Text accessibilityRole="alert">{holdRejected === 'sold_out' ? '선택한 시간이 마감됐어요. 다른 시간을 선택해 주세요.' :
            '예약 조건이 바뀌었어요. 최신 가격과 취소 조건을 확인해 주세요.'}</Text>
          <Action label={holdRejected === 'sold_out' ? '다른 시간 선택' : '최신 조건 확인'} disabled={busy}
            onPress={() => {run(loadBookingOptions, '예약 시간과 최신 조건을 불러오지 못했습니다.');}} />
        </>}
        <Action label="내 예약 다시 열기" disabled={busy} onPress={() => {run(async () => {setPolicy(await branchProfile(branch)); setBookings((await exchange(branch, 'my-bookings')).bookings ?? []);}, '예약 상태를 확인할 수 없습니다.');}} />
        {slots && <>
          {publicBookingBrowse && (
            <Text testID="travel-public-booking-browse">
              예약 가능한 지점입니다. 공개 예약 시간과 조건을 미리 보고 있으며, 실제 예약 보류를 진행하려면 먼저 이 지점에 고객 등록이 필요합니다.
            </Text>
          )}
          <View style={styles.row}>
            <TextInput placeholderTextColor={inputPlaceholder} accessibilityLabel="인원" keyboardType="number-pad" editable={!busy && !pending} value={party}
              maxLength={2} onChangeText={setParty} onSubmitEditing={Keyboard.dismiss} style={styles.input} />
            <Action label="인원 입력 완료" disabled={busy || !!pending || count === 0} onPress={Keyboard.dismiss} />
          </View>
          {slots.length === 0 && <Text>예약 가능한 시간이 없습니다.</Text>}
          {slots.map(slot => <View key={slot.id} style={styles.item}>
            <Text>{formatKSTDateTime(slot.startsAt, true)} · 잔여 {slot.remaining}석</Text>
            <Text>1인 예약금 {amount(slot.deposit, slot.asset)} · 잔금 {amount(slot.balance, slot.asset)}</Text>
            {count > 0 && <Text>{count}명 합계 {amount(((paidUnits(slot.deposit, slot.asset) + paidUnits(slot.balance, slot.asset)) * BigInt(count)).toString(), slot.asset)}</Text>}
            <BookingPolicy terms={slot} />
            {!publicBookingBrowse && count > 0 && <Text>{`현장에서 결제하면 총 ${amount(((paidUnits(slot.deposit, slot.asset) + paidUnits(slot.balance, slot.asset)) * BigInt(count)).toString(), slot.asset)}을 장소에서 지급합니다.`}</Text>}
            {!publicBookingBrowse && <>
              {escrowDeposit && payNowRefusal(slot) === undefined && <Text>{escrowDepositPolicy}</Text>}
              {payNowRefusal(slot) !== undefined && <Text>{payNowRefusal(slot)}</Text>}
              <Action label="지금 결제" disabled={slotBlocked(slot) || payNowRefusal(slot) !== undefined}
                onPress={() => {run(() => book('hold', slot), '보류 결과를 확인하지 못했습니다. 같은 요청을 재시도하거나 내 예약을 확인하세요.');}} />
              <Action label="현장에서 결제" disabled={slotBlocked(slot)}
                onPress={() => {run(() => book('reserve', slot), '예약 결과를 확인하지 못했습니다. 같은 요청을 재시도하거나 내 예약을 확인하세요.');}} />
            </>}
          </View>)}
        </>}
        {pending && <>
          <Text>{formatKSTDateTime(pending.startsAt, true)} · {pending.intent.partySize}명 · 조건 버전 {pending.intent.termsVersion}</Text>
          <Text>{pending.mode === 'reserve' ? '현장에서 결제하는 예약 요청' : '지금 결제하는 예약 요청'}</Text>
          <Text>예약금 {amount(pending.intent.deposit, pending.intent.asset)} · 잔금 {amount(pending.intent.balance, pending.intent.asset)}</Text>
          <Action label="같은 예약 요청 다시 시도" disabled={busy} onPress={() => {run(async () => {
            setRetryRefusal(undefined);
            if (pending.mode === 'hold') {
              const refusal = await depositRefusal(pending.intent.slot);
              if (refusal !== undefined) { setRetryRefusal(refusal); return; }
            }
            await book(pending.mode);
          }, '예약 결과를 아직 확인하지 못했습니다. 같은 요청을 다시 시도해 주세요.');}} />
          {retryRefusal !== undefined && <>
            <Text accessibilityRole="alert">{retryRefusal}</Text>
            <Action label="현장에서 결제" disabled={busy}
              onPress={() => {run(() => book('reserve', undefined, true), '예약 결과를 확인하지 못했습니다. 같은 요청을 재시도하거나 내 예약을 확인하세요.');}} />
          </>}
        </>}
        {bookingDetails}
      </>}
    </View>}
    </ScrollView>
  </View>;
}

const styles = StyleSheet.create({
  container: {flex: 1},
  scroll: {flex: 1},
  alertBanner: {backgroundColor: '#fef2f2', borderBottomWidth: 1, borderBottomColor: '#fecaca', paddingHorizontal: 12, paddingVertical: 10},
  alertText: {color: '#991b1b', fontSize: 13, fontWeight: '600'},
  title: {fontSize: 26, fontWeight: '600', marginVertical: 12},
  heading: {fontSize: 19, fontWeight: '600'},
  input: {borderColor: '#9daab0', borderBottomWidth: 1, padding: 12, marginVertical: 8},
  action: {alignItems: 'center', borderRadius: 5, backgroundColor: '#e5ede9', marginVertical: 5, padding: 12},
  disabled: {opacity: 0.5},
  row: {flexDirection: 'row', flexWrap: 'wrap', gap: 8},
  selected: {backgroundColor: '#bcdbcc'},
  item: {paddingVertical: 12, borderBottomWidth: 1, borderBottomColor: '#d3dbd8'},
  taxFreeBadge: {fontSize: 12, fontWeight: '700', color: '#92400e', backgroundColor: '#fef3c7', alignSelf: 'flex-start', paddingHorizontal: 8, paddingVertical: 3, borderRadius: 8, marginVertical: 4},
  nearbyCard: {backgroundColor: '#f1f6f3', borderRadius: 10, padding: 10, marginVertical: 6, borderWidth: 1, borderColor: '#cfe0d6'},
  nearbyTitle: {fontSize: 14, fontWeight: '700', color: '#174b38', marginBottom: 4},
  nearbyRow: {paddingVertical: 4, borderTopWidth: 1, borderTopColor: '#dce6df'},
  nearbyMeta: {fontSize: 12, color: '#4f655a'},
});
