import React, {useEffect, useState} from 'react';
import {Pressable, ScrollView, StyleSheet, Text, TextInput, View} from 'react-native';
import {Card, Chip, KitButton, Row} from '../ui/kit.tsx';
import {color, font, inputPlaceholder, radius, space, type} from '../ui/theme.ts';
import type {Place} from './catalog.ts';
import {
  activeConsentFor,
  computeRecommendationExpiresAt,
  makeTravelRequestUuid,
  type Consent,
  type Purpose,
} from './privateClient.ts';
import {
  ensureTravelConsent,
  formatDistanceKm,
  formatKrwInteger,
  formatProviderBadge,
  parseKrwIntegerBigInt,
  TravelV3Client,
  type HybridRecommendationResponse,
  type PreferredLang,
  type RankedPlace,
  type TravelerProfile,
  type TravelStyle,
  type TripPurpose,
} from './travelV3Client.ts';
import {formatKSTTime} from './kstFormat.ts';

const STYLE_OPTIONS: {value: TravelStyle; ko: string; en: string}[] = [
  {value: 'foodie', ko: '미식·맛집', en: 'Foodie'},
  {value: 'culture', ko: '문화·역사', en: 'Culture'},
  {value: 'shopping', ko: '쇼핑·면세', en: 'Shopping'},
  {value: 'nature', ko: '자연·힐링', en: 'Nature'},
  {value: 'trendy', ko: '트렌디·핫플', en: 'Trendy'},
  {value: 'relaxing', ko: '여유·휴식', en: 'Relaxing'},
];

const PURPOSE_OPTIONS: {value: TripPurpose; ko: string; en: string}[] = [
  {value: 'leisure', ko: '여가·관광', en: 'Leisure'},
  {value: 'honeymoon', ko: '신혼여행', en: 'Honeymoon'},
  {value: 'family', ko: '가족여행', en: 'Family'},
  {value: 'solo', ko: '혼자 여행', en: 'Solo'},
  {value: 'business', ko: '출장·비즈니스', en: 'Business'},
];

const REGION_OPTIONS: {code: string; ko: string; en: string; lat: number; lng: number}[] = [
  {code: 'seoul', ko: '서울', en: 'Seoul', lat: 37.5665, lng: 126.978},
  {code: 'busan', ko: '부산', en: 'Busan', lat: 35.1796, lng: 129.0756},
  {code: 'jeju', ko: '제주', en: 'Jeju', lat: 33.4996, lng: 126.5312},
  {code: 'gyeongju', ko: '경주', en: 'Gyeongju', lat: 35.8562, lng: 129.2247},
];

const BUDGET_PRESETS = [100_000, 150_000, 300_000] as const;

const REASON_LABELS: Record<string, {ko: string; en: string}> = {
  near_accommodation: {ko: '숙소 근처', en: 'Near your stay'},
  walkable_from_stay: {ko: '숙소에서 도보 이동 가능', en: 'Walkable from stay'},
  matches_travel_style: {ko: '여행 스타일 일치', en: 'Matches travel style'},
  fits_daily_budget: {ko: '일일 예산 적합', en: 'Fits daily budget'},
  open_in_window: {ko: '일정 시간 영업 중', en: 'Open during itinerary'},
  tax_free_eligible: {ko: '즉시 면세 지원', en: 'Instant Tax-Free eligible'},
  krwc_accepted: {ko: 'KRWC 선결제 가능', en: 'KRWC pre-pay ready'},
  booking_available: {ko: '사전 예약 가능', en: 'Booking available'},
  pickup_available: {ko: '픽업 선주문 가능', en: 'Pickup pre-order ready'},
  llm_reranked: {ko: 'AI 맞춤 추천 반영', en: 'AI personalized ranking'},
};

/** Maps deterministic snake_case recommendation keys to natural localized labels while preserving GPT text verbatim. */
export function formatRecommendationReason(reason: string, ko: boolean): string {
  const trimmed = reason.trim();
  const mapped = REASON_LABELS[trimmed.toLowerCase()];
  if (mapped) return ko ? mapped.ko : mapped.en;
  return trimmed;
}

export type TravelProfileScreenProps = {
  client?: TravelV3Client;
  consentRevision?: number;
  recommendationConsentRevision?: number;
  consents?: Consent[];
  onGrantConsent?: (purpose: Purpose) => Promise<Consent | undefined>;
  taxFreeBranches?: string[];
  onTaxFreeBranchesDiscovered?: (branches: string[]) => void;
  catalogVersion?: number;
  initialProfile?: Partial<TravelerProfile>;
  onSelectPlace?: (place: Place) => void;
  onAnchorChange?: (anchor: {latitude: number; longitude: number; label?: string}) => void;
  onBack?: () => void;
};

export function TravelProfileScreen({
  client: providedClient,
  consentRevision: explicitProfileConsentRevision,
  recommendationConsentRevision: explicitRecommendationConsentRevision,
  consents: providedConsents,
  onGrantConsent,
  taxFreeBranches,
  onTaxFreeBranchesDiscovered,
  catalogVersion = 1,
  initialProfile,
  onSelectPlace,
  onAnchorChange,
  onBack,
}: TravelProfileScreenProps) {
  const [client] = useState(() => providedClient ?? new TravelV3Client());
  const [consents, setConsents] = useState<Consent[]>(providedConsents ?? []);
  const [consentsChecked, setConsentsChecked] = useState(providedConsents !== undefined);
  const [travelStyle, setTravelStyle] = useState<TravelStyle>(initialProfile?.travelStyle ?? 'foodie');
  const [tripPurpose, setTripPurpose] = useState<TripPurpose>(initialProfile?.tripPurpose ?? 'leisure');
  const [stayRegion, setStayRegion] = useState(initialProfile?.stayRegion ?? 'seoul');
  const [stayName, setStayName] = useState(initialProfile?.stayName ?? '명동 스테이 호텔');
  const [stayLat, setStayLat] = useState<number>(initialProfile?.stayLat ?? 37.5636);
  const [stayLng, setStayLng] = useState<number>(initialProfile?.stayLng ?? 126.9834);
  const [arrivalDate, setArrivalDate] = useState(initialProfile?.arrivalAt?.slice(0, 10) ?? '2026-12-03');
  const [departureDate, setDepartureDate] = useState(initialProfile?.departureAt?.slice(0, 10) ?? '2026-12-05');
  const [dailyBudgetText, setDailyBudgetText] = useState(String(initialProfile?.dailyBudgetKrw ?? 150000));
  const [preferredLang, setPreferredLang] = useState<PreferredLang>(initialProfile?.preferredLang ?? 'ko');
  const [days, setDays] = useState(2);

  const [savedProfile, setSavedProfile] = useState<TravelerProfile>();
  const [recommendation, setRecommendation] = useState<HybridRecommendationResponse>();
  const [selectedDay, setSelectedDay] = useState(1);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const [errorText, setErrorText] = useState('');

  const ko = preferredLang === 'ko';

  useEffect(() => {
    if (providedConsents !== undefined) {
      setConsents(providedConsents);
      setConsentsChecked(true);
    }
  }, [providedConsents]);

  useEffect(() => {
    if (providedConsents !== undefined || typeof client.getConsents !== 'function') return;
    let active = true;
    client
      .getConsents()
      .then(list => {
        if (!active) return;
        setConsents(list);
        setConsentsChecked(true);
      })
      .catch(() => {
        // Leave unchecked if backend consent endpoint is unreachable in standalone mocks.
      });
    return () => {
      active = false;
    };
  }, [client, providedConsents]);

  const activeProfileConsent = activeConsentFor(consents, 'profile');
  const activeRecommendationConsent = activeConsentFor(consents, 'recommendation');
  const effectiveProfileConsentRevision = explicitProfileConsentRevision ?? activeProfileConsent?.revision;
  const effectiveRecommendationConsentRevision =
    explicitRecommendationConsentRevision ?? activeRecommendationConsent?.revision ?? effectiveProfileConsentRevision;
  const missingConsentPurposes: Purpose[] = consentsChecked
    ? [
        ...(effectiveProfileConsentRevision === undefined ? (['profile'] as Purpose[]) : []),
        ...(effectiveRecommendationConsentRevision === undefined ? (['recommendation'] as Purpose[]) : []),
      ]
    : [];

  async function grantMissingConsents(): Promise<void> {
    if (busy) return;
    setBusy(true);
    setErrorText('');
    try {
      const targets: Purpose[] =
        missingConsentPurposes.length > 0 ? missingConsentPurposes : ['profile', 'recommendation'];
      const updated = [...consents];
      for (const purpose of targets) {
        let granted: Consent | undefined;
        if (onGrantConsent) {
          granted = await onGrantConsent(purpose);
        } else if (typeof client.grantConsent === 'function') {
          const prev = updated.find(c => c.purpose === purpose);
          granted = await ensureTravelConsent({
            client,
            purpose,
            current: prev,
            requestKey: makeTravelRequestUuid(),
          });
        }
        if (granted) {
          const idx = updated.findIndex(c => c.purpose === granted!.purpose);
          if (idx >= 0) updated[idx] = granted;
          else updated.push(granted);
        }
      }
      setConsents(updated);
      setConsentsChecked(true);
      setNotice(ko ? '맞춤 여행 프로필 및 추천 동의를 완료했습니다.' : 'Travel profile & recommendation consent granted.');
    } catch {
      setErrorText(ko ? '동의를 저장하지 못했습니다. 잠시 후 다시 시도하세요.' : 'Could not save consent. Please retry.');
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    if (initialProfile) return;
    let active = true;
    client
      .getProfile()
      .then(profile => {
        if (!active) return;
        setSavedProfile(profile);
        setTravelStyle(profile.travelStyle);
        setTripPurpose(profile.tripPurpose);
        if (profile.stayRegion) setStayRegion(profile.stayRegion);
        if (profile.stayName) setStayName(profile.stayName);
        if (profile.stayLat !== undefined) setStayLat(profile.stayLat);
        if (profile.stayLng !== undefined) setStayLng(profile.stayLng);
        if (profile.arrivalAt) setArrivalDate(profile.arrivalAt.slice(0, 10));
        if (profile.departureAt) setDepartureDate(profile.departureAt.slice(0, 10));
        setDailyBudgetText(String(profile.dailyBudgetKrw));
        setPreferredLang(profile.preferredLang);
      })
      .catch(() => {
        // Profile not created yet — use defaults cleanly.
      });
    return () => {
      active = false;
    };
  }, [client, initialProfile]);

  function buildProfilePayload(revisionOverride?: number): TravelerProfile {
    const budgetInt = Number.parseInt(dailyBudgetText.replace(/,/g, '').trim(), 10);
    const safeBudget = Number.isFinite(budgetInt) && budgetInt > 0 ? budgetInt : 150000;
    const arrivalIso = /^\d{4}-\d{2}-\d{2}$/.test(arrivalDate) ? `${arrivalDate}T00:00:00Z` : undefined;
    const departureIso = /^\d{4}-\d{2}-\d{2}$/.test(departureDate) ? `${departureDate}T23:59:59Z` : undefined;
    return {
      consentRevision: revisionOverride ?? effectiveProfileConsentRevision ?? 1,
      travelStyle,
      tripPurpose,
      companions: tripPurpose === 'honeymoon' ? 'couple' : tripPurpose === 'family' ? 'family' : 'solo',
      budgetTier: safeBudget >= 300000 ? 'premium' : safeBudget <= 100000 ? 'budget' : 'moderate',
      dailyBudgetKrw: safeBudget,
      homeCountry: 'US',
      preferredLang,
      stayRegion,
      stayName: stayName.trim(),
      stayLat,
      stayLng,
      ...(arrivalIso ? {arrivalAt: arrivalIso} : {}),
      ...(departureIso ? {departureAt: departureIso} : {}),
    };
  }

  async function saveProfile() {
    if (busy) return;
    if (consentsChecked && effectiveProfileConsentRevision === undefined) {
      setErrorText(ko ? '먼저 맞춤 여행 프로필 저장 동의가 필요합니다.' : 'Profile consent is required before saving.');
      return;
    }
    setBusy(true);
    setErrorText('');
    setNotice('');
    try {
      const payload = buildProfilePayload(effectiveProfileConsentRevision);
      const saved = await client.saveProfile(payload);
      setSavedProfile(saved);
      if (saved.stayLat !== undefined && saved.stayLng !== undefined) {
        onAnchorChange?.({latitude: saved.stayLat, longitude: saved.stayLng, label: saved.stayName || saved.stayRegion});
      }
      setNotice(ko ? '맞춤 여행 프로필을 저장했습니다.' : 'Travel profile saved.');
    } catch {
      setErrorText(ko ? '여행 프로필을 저장하지 못했습니다. 동의 상태와 입력값을 확인하세요.' : 'Could not save travel profile.');
    } finally {
      setBusy(false);
    }
  }

  async function runHybridRecommendations() {
    if (busy) return;
    if (consentsChecked && effectiveRecommendationConsentRevision === undefined) {
      setErrorText(ko ? '먼저 맞춤 AI 추천 동의가 필요합니다.' : 'Recommendation consent is required first.');
      return;
    }
    setBusy(true);
    setErrorText('');
    setNotice('');
    try {
      const profile = buildProfilePayload(effectiveProfileConsentRevision ?? effectiveRecommendationConsentRevision);
      const nowMs = Date.now();
      const start = new Date(nowMs + 3600_000).toISOString();
      const end = new Date(nowMs + 9 * 3600_000).toISOString();
      const expiresAt = computeRecommendationExpiresAt(
        activeRecommendationConsent?.expiresAt ?? activeProfileConsent?.expiresAt,
        nowMs,
      );
      const res = await client.hybridRecommend({
        id: makeTravelRequestUuid(),
        region: stayRegion,
        consentRevision: effectiveRecommendationConsentRevision ?? 1,
        catalogVersion,
        expectedRevision: 0,
        expiresAt,
        start,
        end,
        days,
        budgetLimit: String(profile.dailyBudgetKrw),
        budgetUnit: 'KRW',
        preference: 'all',
        profile,
        ...(taxFreeBranches && taxFreeBranches.length > 0 ? {taxFreeBranches} : {}),
        maxResults: 12,
      });
      setRecommendation(res);
      setSelectedDay(res.days?.[0]?.day ?? 1);
      if (onTaxFreeBranchesDiscovered) {
        const discovered = res.ranked
          .filter(item => item.taxFreeEligible && typeof item.place.branchRef === 'string')
          .map(item => item.place.branchRef as string);
        if (discovered.length > 0) onTaxFreeBranchesDiscovered(discovered);
      }
      setNotice(
        ko
          ? `개인화 AI 추천 ${res.ranked.length}곳을 찾았습니다 (${res.rankingMode === 'hybrid_70_30' ? '하이브리드 AI' : '결정론 추천'}).`
          : `Found ${res.ranked.length} personalized spots (${res.rankingMode}).`,
      );
    } catch {
      setErrorText(ko ? '맞춤 AI 추천을 불러오지 못했습니다. 잠시 후 다시 시도하세요.' : 'Could not load personalized recommendations.');
    } finally {
      setBusy(false);
    }
  }

  const activeDayPlan = recommendation?.days?.find(d => d.day === selectedDay);
  const safeProjectedCost = parseKrwIntegerBigInt(activeDayPlan?.projectedCost);
  const providerBadge = formatProviderBadge(recommendation?.provider, ko);

  return (
    <ScrollView contentContainerStyle={styles.root} keyboardShouldPersistTaps="handled" testID="travel-profile-screen">
      {onBack && <KitButton label={ko ? '여행으로 돌아가기' : 'Back to Travel'} run={onBack} variant="secondary" />}

      <Card tone="green">
        <View style={styles.rowBetween}>
          <Text accessibilityRole="header" style={styles.heroTitle}>
            {ko ? '맞춤 여행 프로필 & AI 추천' : 'Personalized Travel Profile & AI Recommender'}
          </Text>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={ko ? '언어 전환' : 'Switch language'}
            onPress={() => setPreferredLang(prev => (prev === 'ko' ? 'en' : 'ko'))}
            style={styles.langPill}
          >
            <Text style={styles.langText}>{ko ? 'EN' : '한국어'}</Text>
          </Pressable>
        </View>
        <Text style={styles.heroSub}>
          {ko
            ? '여행 스타일, 숙소 위치, 일일 KRW 예산을 설정하면 가까운 KRWC 예약·즉시 Tax-Free 추천 코스를 제안해 드립니다.'
            : 'Set your style, stay anchor, and daily KRW budget to get nearby KRWC booking & Instant Tax-Free itineraries.'}
        </Text>
      </Card>

      {missingConsentPurposes.length > 0 && (
        <Card style={styles.consentBanner} testID="travel-profile-consent-banner">
          <Text style={type.label}>
            {ko ? '맞춤 여행 프로필·AI 추천 동의가 필요합니다' : 'Consent Required for Profile & AI Recommendations'}
          </Text>
          <Text style={type.small}>
            {ko
              ? `활성 동의가 없는 항목(${missingConsentPurposes.join(', ')})을 아래 버튼으로 바로 동의하면 프로필 저장과 개인화 추천을 사용할 수 있습니다.`
              : `Grant consent (${missingConsentPurposes.join(', ')}) below to save your travel profile and generate personalized recommendations.`}
          </Text>
          <KitButton
            label={busy ? (ko ? '동의 처리 중...' : 'Granting Consent...') : ko ? '프로필·추천 동의하고 시작하기' : 'Grant Consent & Continue'}
            run={() => {
              grantMissingConsents().catch(() => {});
            }}
            disabled={busy}
            testID="travel-profile-grant-consent-btn"
          />
        </Card>
      )}

      {/* Travel Style & Purpose */}
      <Card>
        <Text style={type.label}>{ko ? '여행 스타일' : 'Travel Style'}</Text>
        <View style={styles.chipWrap}>
          {STYLE_OPTIONS.map(opt => {
            const on = travelStyle === opt.value;
            return (
              <Pressable
                key={opt.value}
                accessibilityRole="button"
                accessibilityLabel={ko ? opt.ko : opt.en}
                accessibilityState={{selected: on}}
                onPress={() => setTravelStyle(opt.value)}
                style={[styles.pill, on && styles.pillOn]}
              >
                <Text style={[styles.pillText, on && styles.pillTextOn]}>{ko ? opt.ko : opt.en}</Text>
              </Pressable>
            );
          })}
        </View>

        <Text style={type.label}>{ko ? '여행 목적' : 'Trip Purpose'}</Text>
        <View style={styles.chipWrap}>
          {PURPOSE_OPTIONS.map(opt => {
            const on = tripPurpose === opt.value;
            return (
              <Pressable
                key={opt.value}
                accessibilityRole="button"
                accessibilityLabel={ko ? opt.ko : opt.en}
                accessibilityState={{selected: on}}
                onPress={() => setTripPurpose(opt.value)}
                style={[styles.pill, on && styles.pillOn]}
              >
                <Text style={[styles.pillText, on && styles.pillTextOn]}>{ko ? opt.ko : opt.en}</Text>
              </Pressable>
            );
          })}
        </View>
      </Card>

      {/* Stay Anchor, Dates & Daily KRW Budget */}
      <Card>
        <Text style={type.label}>{ko ? '체류 지역 및 숙소 기준점' : 'Stay Region & Accommodation Anchor'}</Text>
        <View style={styles.chipWrap}>
          {REGION_OPTIONS.map(opt => {
            const on = stayRegion === opt.code;
            return (
              <Pressable
                key={opt.code}
                accessibilityRole="button"
                accessibilityLabel={ko ? opt.ko : opt.en}
                accessibilityState={{selected: on}}
                onPress={() => {
                  setStayRegion(opt.code);
                  setStayLat(opt.lat);
                  setStayLng(opt.lng);
                }}
                style={[styles.pill, on && styles.pillOn]}
              >
                <Text style={[styles.pillText, on && styles.pillTextOn]}>{ko ? opt.ko : opt.en}</Text>
              </Pressable>
            );
          })}
        </View>

        <TextInput
          accessibilityLabel={ko ? '숙소 이름' : 'Accommodation name'}
          placeholder={ko ? '예: 명동 호텔' : 'e.g. Myeongdong Hotel'}
          placeholderTextColor={inputPlaceholder}
          value={stayName}
          onChangeText={setStayName}
          style={styles.input}
          maxLength={80}
        />

        <View style={styles.twoCol}>
          <View style={styles.col}>
            <Text style={type.small}>{ko ? '입국일' : 'Arrival'}</Text>
            <TextInput
              accessibilityLabel={ko ? '입국일' : 'Arrival date'}
              value={arrivalDate}
              onChangeText={setArrivalDate}
              placeholder="2026-12-03"
              placeholderTextColor={inputPlaceholder}
              style={styles.input}
            />
          </View>
          <View style={styles.col}>
            <Text style={type.small}>{ko ? '출국일' : 'Departure'}</Text>
            <TextInput
              accessibilityLabel={ko ? '출국일' : 'Departure date'}
              value={departureDate}
              onChangeText={setDepartureDate}
              placeholder="2026-12-05"
              placeholderTextColor={inputPlaceholder}
              style={styles.input}
            />
          </View>
        </View>

        <Text style={type.label}>{ko ? '일일 예산 (KRW)' : 'Daily Budget (KRW)'}</Text>
        <TextInput
          accessibilityLabel={ko ? '일일 예산 원' : 'Daily budget KRW'}
          value={dailyBudgetText}
          onChangeText={setDailyBudgetText}
          keyboardType="number-pad"
          placeholder="150000"
          placeholderTextColor={inputPlaceholder}
          style={styles.input}
          maxLength={9}
        />
        <View style={styles.chipWrap}>
          {BUDGET_PRESETS.map(b => (
            <Pressable
              key={b}
              accessibilityRole="button"
              accessibilityLabel={formatKrwInteger(b, preferredLang === 'ko' ? 'ko' : 'en')}
              onPress={() => setDailyBudgetText(String(b))}
              style={styles.presetChip}
            >
              <Text style={styles.presetText}>{formatKrwInteger(b, preferredLang === 'ko' ? 'ko' : 'en')}</Text>
            </Pressable>
          ))}
        </View>

        <View style={styles.rowBetween}>
          <Text style={type.small}>{ko ? `추천 일정 기간: ${days}일` : `Itinerary days: ${days}`}</Text>
          <View style={styles.chipWrap}>
            {[1, 2, 3].map(d => (
              <Pressable
                key={d}
                accessibilityRole="button"
                accessibilityLabel={ko ? `${d}일 코스` : `${d} day(s)`}
                onPress={() => setDays(d)}
                style={[styles.pill, days === d && styles.pillOn]}
              >
                <Text style={[styles.pillText, days === d && styles.pillTextOn]}>{ko ? `${d}일` : `${d}D`}</Text>
              </Pressable>
            ))}
          </View>
        </View>

        <View style={styles.buttonStack}>
          <KitButton
            label={busy ? (ko ? '저장 중...' : 'Saving...') : ko ? '여행 프로필 저장' : 'Save Travel Profile'}
            run={() => {
              saveProfile().catch(() => {});
            }}
            disabled={busy}
            variant="secondary"
          />
          <KitButton
            label={busy ? (ko ? 'AI 추천 계산 중...' : 'Generating AI Recommendations...') : ko ? '맞춤 다일 AI 추천 받기' : 'Get Personalized Multi-Day Recommendations'}
            run={() => {
              runHybridRecommendations().catch(() => {});
            }}
            disabled={busy}
          />
        </View>
      </Card>

      {!!notice && (
        <View style={styles.noticeBox} testID="travel-profile-notice">
          <Text style={styles.noticeText}>{notice}</Text>
        </View>
      )}
      {!!savedProfile && (
        <Text style={type.small} testID="travel-profile-saved-meta">
          {ko
            ? `저장됨: ${savedProfile.travelStyle} · ${savedProfile.tripPurpose} · ${formatKrwInteger(savedProfile.dailyBudgetKrw, 'ko')}`
            : `Saved: ${savedProfile.travelStyle} · ${savedProfile.tripPurpose} · ${formatKrwInteger(savedProfile.dailyBudgetKrw, 'en')}`}
        </Text>
      )}
      {!!errorText && (
        <View style={styles.errorBox} accessibilityRole="alert">
          <Text style={styles.errorText}>{errorText}</Text>
        </View>
      )}

      {/* Multi-Day Recommended Itinerary */}
      {recommendation?.days && recommendation.days.length > 0 && (
        <View testID="travel-profile-multiday">
          <Card>
            <View style={styles.rowBetween}>
              <Text style={type.section}>{ko ? '다일 맞춤 추천 일정' : 'Multi-Day Suggested Itinerary'}</Text>
              {providerBadge && (
                <View testID="travel-profile-provider-badge">
                  <Chip label={providerBadge.label} tone={providerBadge.isAi ? 'ok' : 'off'} />
                </View>
              )}
            </View>
            <View style={styles.chipWrap}>
              {recommendation.days.map(d => (
                <Pressable
                  key={d.day}
                  accessibilityRole="button"
                  accessibilityLabel={`Day ${d.day}`}
                  onPress={() => setSelectedDay(d.day)}
                  style={[styles.pill, selectedDay === d.day && styles.pillOn]}
                >
                  <Text style={[styles.pillText, selectedDay === d.day && styles.pillTextOn]}>
                    {`Day ${d.day} · ${d.date}`}
                  </Text>
                </Pressable>
              ))}
            </View>
            {activeDayPlan && (
              <View style={styles.dayStops}>
                {activeDayPlan.stops.map((stop, idx) => (
                  <View key={`${stop.place}-${idx}`} style={styles.stopItem}>
                    <Text style={type.label}>
                      {`${idx + 1}. ${activeDayPlan.details?.[idx]?.name ?? stop.place}`}
                    </Text>
                    <Text style={type.small}>
                      {`${formatKSTTime(stop.start)} – ${formatKSTTime(stop.end)} KST`}
                    </Text>
                  </View>
                ))}
                {safeProjectedCost !== undefined && (
                  <Row label={ko ? '예상 비용' : 'Estimated Cost'} value={formatKrwInteger(safeProjectedCost, ko ? 'ko' : 'en')} />
                )}
              </View>
            )}
          </Card>
        </View>
      )}

      {/* Ranked Places List */}
      {recommendation && recommendation.ranked.length > 0 && (
        <View style={styles.rankedList} testID="travel-profile-ranked">
          <View style={styles.rowBetween}>
            <Text style={type.section}>{ko ? '맞춤 추천 장소' : 'Top Recommended Places'}</Text>
            {providerBadge && (!recommendation.days || recommendation.days.length === 0) && (
              <View testID="travel-profile-provider-badge">
                <Chip label={providerBadge.label} tone={providerBadge.isAi ? 'ok' : 'off'} />
              </View>
            )}
          </View>
          {recommendation.ranked.map((item: RankedPlace) => (
            <Card key={item.place.id}>
              <View style={styles.rowBetween}>
                <Text style={type.label}>{item.place.name}</Text>
                <Chip label={`${Math.round(item.score.finalScore)}점`} tone="ok" />
              </View>
              <Text style={type.small}>{item.place.address}</Text>
              <View style={styles.chipWrap}>
                {item.distanceKm !== undefined && (
                  <Chip label={formatDistanceKm(item.distanceKm, ko ? 'ko' : 'en')} tone="off" />
                )}
                {item.krwcPrepayReady && <Chip label={ko ? 'KRWC 예약 선결제' : 'KRWC Pre-pay'} tone="ok" />}
                {item.taxFreeEligible && <Chip label={ko ? '즉시 Tax-Free' : 'Instant Tax-Free'} tone="wait" />}
              </View>
              {Array.isArray(item.reasons) && item.reasons.length > 0 && (
                <View style={styles.reasonsWrap} testID={`ranked-reasons-${item.place.id}`}>
                  {item.reasons.map((reason, rIdx) => (
                    <View key={`${item.place.id}-reason-${rIdx}`} style={styles.reasonChip}>
                      <Text style={styles.reasonText}>{formatRecommendationReason(reason, ko)}</Text>
                    </View>
                  ))}
                </View>
              )}
              {onSelectPlace && (
                <KitButton
                  label={ko ? '장소 보기 · KRWC 예약' : 'Open Place & Pre-pay'}
                  run={() => onSelectPlace(item.place)}
                  variant="secondary"
                />
              )}
            </Card>
          ))}
        </View>
      )}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  root: {gap: space.m, paddingBottom: 28},
  heroTitle: {fontFamily: font, fontSize: 19, fontWeight: '800', color: '#ffffff', flex: 1},
  heroSub: {fontFamily: font, fontSize: 14, lineHeight: 20, color: color.onGreenSoft},
  rowBetween: {flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap'},
  langPill: {backgroundColor: color.mint, borderRadius: radius.pill, paddingHorizontal: 12, paddingVertical: 5},
  langText: {fontFamily: font, fontSize: 12, fontWeight: '800', color: color.deep},
  chipWrap: {flexDirection: 'row', flexWrap: 'wrap', gap: 8},
  pill: {
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: radius.pill,
    borderWidth: 1,
    borderColor: color.line,
    backgroundColor: color.ground,
  },
  pillOn: {backgroundColor: color.green, borderColor: color.green},
  pillText: {fontFamily: font, fontSize: 13, fontWeight: '700', color: color.ink},
  pillTextOn: {color: '#ffffff'},
  presetChip: {backgroundColor: color.mintSoft, borderRadius: radius.pill, paddingHorizontal: 10, paddingVertical: 6},
  presetText: {fontFamily: font, fontSize: 12, fontWeight: '700', color: color.deep},
  input: {
    fontFamily: font,
    fontSize: 15,
    borderWidth: 1,
    borderColor: '#8fa497',
    borderRadius: radius.m,
    padding: 10,
    minHeight: 44,
    color: color.ink,
    backgroundColor: color.sheet,
  },
  twoCol: {flexDirection: 'row', gap: 10},
  col: {flex: 1, gap: 4},
  buttonStack: {gap: 8, marginTop: 4},
  noticeBox: {backgroundColor: color.mintSoft, borderRadius: radius.m, padding: 12},
  noticeText: {fontFamily: font, fontSize: 14, fontWeight: '700', color: color.deep},
  consentBanner: {backgroundColor: color.amberBg, borderColor: color.amber},
  errorBox: {backgroundColor: color.dangerBg, borderRadius: radius.m, padding: 12},
  errorText: {fontFamily: font, fontSize: 14, color: color.danger},
  dayStops: {gap: 8, paddingTop: 6},
  stopItem: {paddingVertical: 6, borderBottomWidth: 1, borderBottomColor: color.line},
  rankedList: {gap: 10},
  reasonsWrap: {flexDirection: 'row', flexWrap: 'wrap', gap: 6, marginTop: 2},
  reasonChip: {backgroundColor: color.mintSoft, borderRadius: radius.m, paddingHorizontal: 10, paddingVertical: 5},
  reasonText: {fontFamily: font, fontSize: 12, fontWeight: '600', color: color.deep},
});
