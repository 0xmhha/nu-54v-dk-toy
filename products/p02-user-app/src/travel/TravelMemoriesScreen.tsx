import React, {useCallback, useEffect, useState} from 'react';
import {Pressable, ScrollView, Share, StyleSheet, Text, TextInput, View} from 'react-native';
import {Card, Chip, KitButton, Row} from '../ui/kit.tsx';
import {color, font, inputPlaceholder, radius, space, type} from '../ui/theme.ts';
import type {Place} from './catalog.ts';
import {activeConsentFor, makeTravelRequestUuid, type Consent, type Purpose} from './privateClient.ts';
import {
  ensureTravelConsent,
  formatDistanceKm,
  formatKrwInteger,
  formatProviderBadge,
  TravelV3Client,
  type ListMemoriesResponse,
  type MemoryMood,
  type RouteWaypoint,
  type TravelMemory,
  type TripRecap,
} from './travelV3Client.ts';
import {formatKSTDateTime} from './kstFormat.ts';

export type TravelMemoriesScreenProps = {
  client?: TravelV3Client;
  consentRevision?: number;
  consentExpiresAt?: string;
  consentPurpose?: 'memories' | 'memory_journal';
  consents?: Consent[];
  onGrantConsent?: (purpose: Purpose) => Promise<Consent | undefined>;
  initialPlace?: Place;
  places?: readonly Place[];
  initialLang?: 'ko' | 'en';
  onShareRecap?: (markdown: string) => void;
  onBack?: () => void;
};

type LocationPreset = {
  id: string;
  ko: string;
  en: string;
  region: string;
  lat: number;
  lng: number;
};

const LOCATION_PRESETS: readonly LocationPreset[] = [
  {id: 'preset-seoul-myeongdong', ko: '서울 명동·종로', en: 'Seoul Myeongdong/Jongno', region: 'seoul', lat: 37.5636, lng: 126.9834},
  {id: 'preset-seoul-seongsu', ko: '서울 성수', en: 'Seoul Seongsu', region: 'seoul', lat: 37.5445, lng: 127.056},
  {id: 'preset-busan-haeundae', ko: '부산 해운대', en: 'Busan Haeundae', region: 'busan', lat: 35.1587, lng: 129.1604},
  {id: 'preset-jeju-aewol', ko: '제주 애월', en: 'Jeju Aewol', region: 'jeju', lat: 33.4628, lng: 126.3114},
  {id: 'preset-gyeongju-hwangridan', ko: '경주 황리단길', en: 'Gyeongju Hwangridan-gil', region: 'gyeongju', lat: 35.8375, lng: 129.2096},
];

/** Caps requested memory retention timestamp `deleteAfter` so it never exceeds active consent expiry `consentExpiresAt`. */
export function capDeleteAfterToConsent(desiredIso: string, consentExpiresAt?: string): string {
  const desiredMs = Date.parse(desiredIso);
  const consentMs = consentExpiresAt ? Date.parse(consentExpiresAt) : Number.NaN;
  if (Number.isFinite(consentMs) && (!Number.isFinite(desiredMs) || consentMs < desiredMs)) {
    return new Date(consentMs).toISOString();
  }
  return Number.isFinite(desiredMs) ? new Date(desiredMs).toISOString() : new Date(Date.now() + 30 * 24 * 3600_000).toISOString();
}

const MOOD_OPTIONS: {value: MemoryMood; ko: string; en: string}[] = [
  {value: 'happy', ko: '행복해요', en: 'Happy'},
  {value: 'amazed', ko: '감탄했어요', en: 'Amazed'},
  {value: 'relaxed', ko: '여유로워요', en: 'Relaxed'},
  {value: 'hungry', ko: '맛있어요', en: 'Foodie Joy'},
  {value: 'grateful', ko: '감사해요', en: 'Grateful'},
  {value: 'inspired', ko: '영감받았어요', en: 'Inspired'},
  {value: 'challenged', ko: '도전적이에요', en: 'Adventurous'},
];

function moodLabel(mood: string, ko: boolean): string {
  const found = MOOD_OPTIONS.find(opt => opt.value === mood);
  if (!found) return mood;
  return ko ? found.ko : found.en;
}

function parseNonNegativeInt(raw: string): number {
  const cleaned = raw.replace(/,/g, '').trim();
  if (!cleaned) return 0;
  if (!/^\d+$/.test(cleaned)) return 0;
  const parsed = Number.parseInt(cleaned, 10);
  return Number.isSafeInteger(parsed) && parsed >= 0 ? parsed : 0;
}

function shortDate(iso?: string): string {
  return formatKSTDateTime(iso);
}

export function TravelMemoriesScreen({
  client: providedClient,
  consentRevision: explicitConsentRevision,
  consentExpiresAt: explicitConsentExpiresAt,
  consentPurpose: explicitConsentPurpose,
  consents: providedConsents,
  onGrantConsent,
  initialPlace,
  places: catalogPlaces,
  initialLang = 'ko',
  onShareRecap,
  onBack,
}: TravelMemoriesScreenProps) {
  const [client] = useState(() => providedClient ?? new TravelV3Client());
  const [consents, setConsents] = useState<Consent[]>(providedConsents ?? []);
  const [consentsChecked, setConsentsChecked] = useState(providedConsents !== undefined);
  const [lang, setLang] = useState<'ko' | 'en'>(initialLang);
  const [summary, setSummary] = useState<ListMemoriesResponse>({
    memories: [],
    routePolyline: [],
    totalDistanceKm: 0,
    totalSpentKrw: 0,
    totalTaxSavedKrw: 0,
  });
  const [recap, setRecap] = useState<TripRecap>();
  const [title, setTitle] = useState(initialPlace?.name ?? '');
  const [region, setRegion] = useState(initialPlace?.region ?? 'seoul');
  const [selectedPlaceId, setSelectedPlaceId] = useState<string | undefined>(initialPlace?.id);
  const [selectedLat, setSelectedLat] = useState<number | undefined>(initialPlace?.latitude);
  const [selectedLng, setSelectedLng] = useState<number | undefined>(initialPlace?.longitude);
  const [selectedPresetId, setSelectedPresetId] = useState<string | undefined>(undefined);
  const [note, setNote] = useState('');
  const [mood, setMood] = useState<MemoryMood>('happy');
  const [expenseText, setExpenseText] = useState('');
  const [taxSavedText, setTaxSavedText] = useState('');
  const [tripTitle, setTripTitle] = useState('');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const [errorText, setErrorText] = useState('');

  const ko = lang === 'ko';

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
        // Standalone mocks may not expose /consents.
      });
    return () => {
      active = false;
    };
  }, [client, providedConsents]);

  const activeMemoryConsent = activeConsentFor(consents, 'memories', 'memory_journal');
  const effectiveConsentRevision = explicitConsentRevision ?? activeMemoryConsent?.revision;
  const effectiveConsentExpiresAt = explicitConsentExpiresAt ?? activeMemoryConsent?.expiresAt;
  const effectiveConsentPurpose: 'memories' | 'memory_journal' =
    explicitConsentPurpose ?? (activeMemoryConsent?.purpose === 'memory_journal' ? 'memory_journal' : 'memories');
  const missingConsent = consentsChecked && effectiveConsentRevision === undefined;

  async function grantMemoryConsent(): Promise<void> {
    if (busy) return;
    setBusy(true);
    setErrorText('');
    try {
      let granted: Consent | undefined;
      if (onGrantConsent) {
        granted = await onGrantConsent('memories');
      } else if (typeof client.grantConsent === 'function') {
        const prev = consents.find(c => c.purpose === 'memories' || c.purpose === 'memory_journal');
        granted = await ensureTravelConsent({
          client,
          purpose: 'memories',
          current: prev,
          requestKey: makeTravelRequestUuid(),
        });
      }
      if (granted) {
        setConsents(prev => [...prev.filter(c => c.purpose !== granted!.purpose), granted!]);
        setConsentsChecked(true);
        setNotice(ko ? '여행 동선·기억 저장 동의를 완료했습니다.' : 'Travel memories consent granted.');
      }
    } catch {
      setErrorText(ko ? '기억 저장 동의를 완료하지 못했습니다.' : 'Could not grant travel memories consent.');
    } finally {
      setBusy(false);
    }
  }

  const refresh = useCallback(async () => {
    const listed = await client.listMemories();
    setSummary(listed);
  }, [client]);

  useEffect(() => {
    let active = true;
    client
      .listMemories()
      .then(listed => {
        if (active) setSummary(listed);
      })
      .catch(() => {
        // Keep empty list until user logs first memory or grants consent.
      });
    client
      .getLatestRecap()
      .then(latest => {
        if (active) setRecap(latest);
      })
      .catch(() => {
        // No recap generated yet.
      });
    return () => {
      active = false;
    };
  }, [client]);

  async function saveMemory() {
    const trimmedTitle = title.trim();
    if (!trimmedTitle || busy) return;
    if (missingConsent) {
      setErrorText(ko ? '먼저 여행 기억 저장 동의가 필요합니다.' : 'Memories consent is required before saving.');
      return;
    }
    setBusy(true);
    setErrorText('');
    setNotice('');
    try {
      const desiredDeleteAfter = new Date(Date.now() + 90 * 24 * 3600_000).toISOString();
      const deleteAfter = capDeleteAfterToConsent(desiredDeleteAfter, effectiveConsentExpiresAt);
      const payload: TravelMemory = {
        consentRevision: effectiveConsentRevision ?? 1,
        consentPurpose: effectiveConsentPurpose,
        ...(selectedPlaceId ? {placeId: selectedPlaceId} : {}),
        region: region.trim() || 'seoul',
        title: trimmedTitle,
        ...(note.trim() ? {note: note.trim()} : {}),
        mood,
        ...(selectedLat !== undefined ? {lat: selectedLat} : {}),
        ...(selectedLng !== undefined ? {lng: selectedLng} : {}),
        visitedAt: new Date().toISOString(),
        expenseKrw: parseNonNegativeInt(expenseText),
        taxSavedKrw: parseNonNegativeInt(taxSavedText),
        deleteAfter,
      };
      await client.addMemory(payload);
      await refresh();
      setTitle('');
      setNote('');
      setExpenseText('');
      setTaxSavedText('');
      setNotice(ko ? '여행 동선과 기억을 저장했습니다.' : 'Saved your travel stop & memory.');
    } catch {
      setErrorText(ko ? '기억을 저장하지 못했습니다. 기록 동의 상태를 확인해 주세요.' : 'Could not save travel memory.');
    } finally {
      setBusy(false);
    }
  }

  async function generateKoreaRecap() {
    if (busy) return;
    if (missingConsent) {
      setErrorText(ko ? '먼저 여행 기억 저장 동의가 필요합니다.' : 'Memories consent is required before generating recap.');
      return;
    }
    setBusy(true);
    setErrorText('');
    setNotice('');
    try {
      const generated = await client.generateRecap({
        consentRevision: effectiveConsentRevision ?? 1,
        consentPurpose: effectiveConsentPurpose,
        ...(tripTitle.trim() ? {tripTitle: tripTitle.trim()} : {}),
        preferredLang: lang,
      });
      setRecap(generated);
      setNotice(ko ? '한국 여행 리캡 카드를 완성했습니다!' : 'Your Korea Trip Memory Card is ready!');
    } catch {
      setErrorText(
        ko
          ? '여행 리캡을 만들지 못했습니다. 먼저 방문한 장소 기억을 하나 이상 기록해 주세요.'
          : 'Could not generate recap. Please log at least one visited place memory first.',
      );
    } finally {
      setBusy(false);
    }
  }

  function shareRecapCard() {
    if (!recap) return;
    if (onShareRecap) {
      onShareRecap(recap.shareableMarkdown);
      return;
    }
    Share.share({
      title: recap.tripTitle,
      message: recap.shareableMarkdown,
    }).catch(() => {});
  }

  const waypointByMemory = new Map<string, RouteWaypoint>();
  for (const wp of summary.routePolyline) {
    waypointByMemory.set(wp.memoryId, wp);
  }

  return (
    <ScrollView contentContainerStyle={styles.root} keyboardShouldPersistTaps="handled" testID="travel-memories-screen">
      {onBack && <KitButton label={ko ? '여행으로 돌아가기' : 'Back to Travel'} run={onBack} variant="secondary" />}

      <Card tone="green">
        <View style={styles.rowBetween}>
          <Text accessibilityRole="header" style={styles.heroTitle}>
            {ko ? '내 여행 동선 · 기억 & 리캡' : 'Travel Route, Memories & Korea Recap'}
          </Text>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={ko ? '언어 전환' : 'Switch language'}
            onPress={() => setLang(prev => (prev === 'ko' ? 'en' : 'ko'))}
            style={styles.langPill}
          >
            <Text style={styles.langText}>{ko ? 'EN' : '한국어'}</Text>
          </Pressable>
        </View>
        <Text style={styles.heroSub}>
          {ko
            ? '방문한 장소와 순간의 기분, KRWC 결제와 즉시 Tax-Free 절약 내역을 한눈에 모으고 나만의 한국 여행 리캡 카드로 간직하세요.'
            : 'Keep your visited stops, moods, KRWC spend, and Instant Tax-Free savings in a timeline and create a Korea Trip Memory Card.'}
        </Text>
      </Card>

      {missingConsent && (
        <Card style={styles.consentBanner} testID="memories-consent-banner">
          <Text style={type.label}>
            {ko ? '여행 동선·기억 저장 동의가 필요합니다' : 'Consent Required for Travel Memories'}
          </Text>
          <Text style={type.small}>
            {ko
              ? '방문 기록과 한국 여행 리캡 카드를 저장하려면 아래 버튼으로 동의를 완료해 주세요.'
              : 'Grant memories consent below to log visited stops and generate your Korea Trip Recap.'}
          </Text>
          <KitButton
            label={busy ? (ko ? '동의 처리 중...' : 'Granting Consent...') : ko ? '기억 저장 동의하고 시작하기' : 'Grant Memories Consent'}
            run={() => {
              grantMemoryConsent().catch(() => {});
            }}
            disabled={busy}
            testID="memories-grant-consent-btn"
          />
        </Card>
      )}

      {/* Travel Stats Summary */}
      <View testID="memories-stats">
        <Card>
          <Text style={type.section}>{ko ? '나의 한국 여행 요약' : 'Your Korea Journey Stats'}</Text>
          <Row label={ko ? '기록한 장소' : 'Visited Places'} value={ko ? `${summary.memories.length}곳` : `${summary.memories.length} stops`} />
          <Row label={ko ? '누적 이동 거리' : 'Total Route Distance'} value={formatDistanceKm(summary.totalDistanceKm, lang)} />
          <Row label={ko ? '총 KRWC 지출' : 'Total KRWC Spent'} value={formatKrwInteger(summary.totalSpentKrw, lang)} />
          <Row label={ko ? '즉시 Tax-Free 절약' : 'Instant Tax-Free Saved'} value={formatKrwInteger(summary.totalTaxSavedKrw, lang)} />
        </Card>
      </View>

      {/* Add Memory Form */}
      <Card>
        <Text style={type.section}>{ko ? '방문 장소 기억 남기기' : 'Log a Visited Place Memory'}</Text>
        <Text style={type.label}>{ko ? '빠른 한국 위치 선택 (동선 좌표 자동 입력)' : 'Quick Korea Spot & Coordinates'}</Text>
        <View style={styles.chipWrap} testID="memories-location-presets">
          {LOCATION_PRESETS.map(preset => {
            const on = selectedPresetId === preset.id;
            const label = ko ? preset.ko : preset.en;
            return (
              <Pressable
                key={preset.id}
                accessibilityRole="button"
                accessibilityLabel={label}
                accessibilityState={{selected: on}}
                onPress={() => {
                  setSelectedPresetId(preset.id);
                  setSelectedPlaceId(undefined);
                  setRegion(preset.region);
                  setSelectedLat(preset.lat);
                  setSelectedLng(preset.lng);
                  if (!title.trim() || LOCATION_PRESETS.some(p => p.ko === title.trim() || p.en === title.trim())) {
                    setTitle(label);
                  }
                }}
                style={[styles.pill, on && styles.pillOn]}
              >
                <Text style={[styles.pillText, on && styles.pillTextOn]}>{label}</Text>
              </Pressable>
            );
          })}
          {(catalogPlaces ?? [])
            .filter(p => typeof p.latitude === 'number' && typeof p.longitude === 'number')
            .slice(0, 4)
            .map(placeItem => {
              const on = selectedPlaceId === placeItem.id;
              return (
                <Pressable
                  key={placeItem.id}
                  accessibilityRole="button"
                  accessibilityLabel={placeItem.name}
                  accessibilityState={{selected: on}}
                  onPress={() => {
                    setSelectedPresetId(undefined);
                    setSelectedPlaceId(placeItem.id);
                    setRegion(placeItem.region ?? 'seoul');
                    setSelectedLat(placeItem.latitude);
                    setSelectedLng(placeItem.longitude);
                    setTitle(placeItem.name);
                  }}
                  style={[styles.pill, on && styles.pillOn]}
                >
                  <Text style={[styles.pillText, on && styles.pillTextOn]}>{placeItem.name}</Text>
                </Pressable>
              );
            })}
        </View>
        {selectedLat !== undefined && selectedLng !== undefined && (
          <Text style={type.small}>
            {ko
              ? `좌표 설정됨: ${selectedLat.toFixed(4)}, ${selectedLng.toFixed(4)} (${region})`
              : `Coordinates set: ${selectedLat.toFixed(4)}, ${selectedLng.toFixed(4)} (${region})`}
          </Text>
        )}
        <TextInput
          accessibilityLabel={ko ? '장소 제목' : 'Place or memory title'}
          placeholder={ko ? '예: 북촌 한옥마을 석양 산책' : 'e.g. Sunset walk in Bukchon Hanok Village'}
          placeholderTextColor={inputPlaceholder}
          value={title}
          onChangeText={setTitle}
          style={styles.input}
          maxLength={80}
        />
        <TextInput
          accessibilityLabel={ko ? '지역 코드' : 'Region'}
          placeholder={ko ? '지역 (예: seoul, busan, jeju)' : 'Region (e.g. seoul, busan, jeju)'}
          placeholderTextColor={inputPlaceholder}
          value={region}
          onChangeText={setRegion}
          style={styles.input}
          maxLength={40}
        />

        <Text style={type.label}>{ko ? '그 순간의 기분' : 'Mood'}</Text>
        <View style={styles.chipWrap}>
          {MOOD_OPTIONS.map(opt => {
            const on = mood === opt.value;
            return (
              <Pressable
                key={opt.value}
                accessibilityRole="button"
                accessibilityLabel={ko ? opt.ko : opt.en}
                accessibilityState={{selected: on}}
                onPress={() => setMood(opt.value)}
                style={[styles.pill, on && styles.pillOn]}
              >
                <Text style={[styles.pillText, on && styles.pillTextOn]}>{ko ? opt.ko : opt.en}</Text>
              </Pressable>
            );
          })}
        </View>

        <TextInput
          accessibilityLabel={ko ? '여행 메모' : 'Memory note'}
          placeholder={ko ? '음식 맛, 풍경, 함께한 이야기를 짧게 남겨보세요' : 'Write a short note about this stop'}
          placeholderTextColor={inputPlaceholder}
          value={note}
          onChangeText={setNote}
          multiline
          style={[styles.input, styles.multiline]}
          maxLength={300}
        />

        <View style={styles.twoCol}>
          <View style={styles.col}>
            <Text style={type.small}>{ko ? 'KRWC 지출 (원)' : 'KRWC Spent'}</Text>
            <TextInput
              accessibilityLabel={ko ? 'KRWC 지출 금액' : 'KRWC expense'}
              placeholder="22000"
              placeholderTextColor={inputPlaceholder}
              keyboardType="number-pad"
              value={expenseText}
              onChangeText={setExpenseText}
              style={styles.input}
              maxLength={9}
            />
          </View>
          <View style={styles.col}>
            <Text style={type.small}>{ko ? 'Tax-Free 절약 (원)' : 'Tax-Free Saved'}</Text>
            <TextInput
              accessibilityLabel={ko ? 'Tax-Free 절약 금액' : 'Tax-Free saved'}
              placeholder="2000"
              placeholderTextColor={inputPlaceholder}
              keyboardType="number-pad"
              value={taxSavedText}
              onChangeText={setTaxSavedText}
              style={styles.input}
              maxLength={8}
            />
          </View>
        </View>

        <KitButton
          label={busy ? (ko ? '저장 중...' : 'Saving...') : ko ? '기억 기록하기' : 'Save Memory'}
          run={() => {
            saveMemory().catch(() => {});
          }}
          disabled={busy || !title.trim()}
          testID="save-memory-btn"
        />
      </Card>

      {!!notice && (
        <View style={styles.noticeBox} testID="memories-notice">
          <Text style={styles.noticeText}>{notice}</Text>
        </View>
      )}
      {!!errorText && (
        <View style={styles.errorBox} accessibilityRole="alert">
          <Text style={styles.errorText}>{errorText}</Text>
        </View>
      )}

      {/* Chronological Route Timeline */}
      <View testID="memories-timeline">
        <Card>
          <Text style={type.section}>{ko ? '시간순 여행 동선 타임라인' : 'Chronological Route Timeline'}</Text>
          {summary.memories.length === 0 ? (
            <Text style={type.small}>
              {ko
                ? '아직 기록된 여행 기억이 없습니다. 위에서 첫 번째 장소를 남겨보세요.'
                : 'No travel memories logged yet. Add your first visited spot above.'}
            </Text>
          ) : (
            <View style={styles.timeline}>
              {summary.memories.map((item, idx) => {
                const wp = item.id ? waypointByMemory.get(item.id) : undefined;
                return (
                  <View key={item.id ?? `${item.title}-${idx}`} style={styles.timelineItem}>
                    <View style={styles.rowBetween}>
                      <Text style={type.label}>{`${idx + 1}. ${item.title}`}</Text>
                      <Chip label={moodLabel(item.mood, ko)} tone="ok" />
                    </View>
                    <Text style={type.small}>
                      {[item.region, shortDate(item.visitedAt)].filter(Boolean).join(' · ')}
                    </Text>
                    {!!item.note && <Text style={type.body}>{item.note}</Text>}
                    <View style={styles.chipWrap}>
                      {item.expenseKrw > 0 && (
                        <Chip label={formatKrwInteger(item.expenseKrw, lang)} tone="off" />
                      )}
                      {item.taxSavedKrw > 0 && (
                        <Chip
                          label={`${ko ? '절약' : 'Saved'} ${formatKrwInteger(item.taxSavedKrw, lang)}`}
                          tone="wait"
                        />
                      )}
                      {wp && wp.legDistanceKm > 0 && (
                        <Chip
                          label={`+${formatDistanceKm(wp.legDistanceKm, lang)} (${ko ? '누적' : 'total'} ${formatDistanceKm(wp.cumulativeDistanceKm, lang)})`}
                          tone="off"
                        />
                      )}
                    </View>
                  </View>
                );
              })}
            </View>
          )}
        </Card>
      </View>

      {/* Generate Korea Trip Memory Card */}
      <Card>
        <Text style={type.section}>{ko ? '한국 여행 리캡 만들기' : 'Create Korea Trip Memory Card'}</Text>
        <TextInput
          accessibilityLabel={ko ? '여행 리캡 제목' : 'Trip recap title'}
          placeholder={ko ? '리캡 제목 (선택, 예: 2026 가을 서울·부산 여행)' : 'Optional trip title (e.g. Autumn in Korea 2026)'}
          placeholderTextColor={inputPlaceholder}
          value={tripTitle}
          onChangeText={setTripTitle}
          style={styles.input}
          maxLength={80}
        />
        <KitButton
          label={busy ? (ko ? '리캡 생성 중...' : 'Generating Recap...') : ko ? '한국 여행 리캡 생성' : 'Generate Korea Trip Memory Card'}
          run={() => {
            generateKoreaRecap().catch(() => {});
          }}
          disabled={busy}
          testID="generate-recap-btn"
        />
      </Card>

      {/* Rendered Korea Trip Memory Card */}
      {recap && (
        <View testID="trip-recap-card">
          <Card tone="green">
            <View style={styles.rowBetween}>
              <Chip label={ko ? '한국 여행 리캡 카드' : 'Korea Trip Memory Card'} tone="ok" />
              {(() => {
                const badge = formatProviderBadge(recap.provider, ko);
                return badge ? (
                  <View testID="recap-provider-badge">
                    <Chip label={badge.label} tone={badge.isAi ? 'ok' : 'off'} />
                  </View>
                ) : null;
              })()}
            </View>
            <Text accessibilityRole="header" style={styles.recapTitle}>
              {recap.tripTitle}
            </Text>
            <Text style={styles.heroSub}>
              {`${shortDate(recap.startAt)} ~ ${shortDate(recap.endAt)}`}
            </Text>
            <View style={styles.chipWrap}>
              {recap.uniqueRegions.map(reg => (
                <Chip key={reg} label={reg} tone="ok" />
              ))}
              {!!recap.topMood && (
                <Chip label={`${ko ? '대표 기분' : 'Top Mood'}: ${moodLabel(recap.topMood, ko)}`} tone="wait" />
              )}
            </View>
          </Card>

          <Card style={styles.recapBodyCard}>
            <Row label={ko ? '방문 장소' : 'Places Visited'} value={ko ? `${recap.totalPlaces}곳` : `${recap.totalPlaces}`} />
            <Row label={ko ? '총 이동 거리' : 'Distance Covered'} value={formatDistanceKm(recap.totalDistanceKm, lang)} />
            <Row label={ko ? '총 지출' : 'Total Spent'} value={formatKrwInteger(recap.totalSpentKrw, lang)} />
            <Row label={ko ? 'Tax-Free 절약' : 'Tax-Free Saved'} value={formatKrwInteger(recap.totalTaxSavedKrw, lang)} />

            {!!recap.narrativeSummary && (
              <View style={styles.narrativeBox}>
                <Text style={type.label}>{ko ? '여정 스토리' : 'Journey Story'}</Text>
                <Text style={type.body}>{recap.narrativeSummary}</Text>
              </View>
            )}

            {recap.highlights.length > 0 && (
              <View style={styles.highlightsBox}>
                <Text style={type.label}>{ko ? '기억에 남는 순간' : 'Highlights'}</Text>
                {recap.highlights.map(hl => (
                  <View key={hl.memoryId} style={styles.highlightRow}>
                    <Text style={type.label}>{hl.title}</Text>
                    {!!hl.noteExcerpt && <Text style={type.small}>{hl.noteExcerpt}</Text>}
                  </View>
                ))}
              </View>
            )}

            {!!recap.farewellMessage && (
              <View style={styles.farewellBox} testID="recap-farewell">
                <Text style={styles.farewellText}>{recap.farewellMessage}</Text>
              </View>
            )}

            <KitButton
              label={ko ? '한국 여행 리캡 공유하기' : 'Share Korea Trip Memory Card'}
              run={shareRecapCard}
              variant="secondary"
              testID="share-recap-btn"
            />
          </Card>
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
    paddingVertical: 7,
    borderRadius: radius.pill,
    borderWidth: 1,
    borderColor: color.line,
    backgroundColor: color.ground,
  },
  pillOn: {backgroundColor: color.green, borderColor: color.green},
  pillText: {fontFamily: font, fontSize: 13, fontWeight: '700', color: color.ink},
  pillTextOn: {color: '#ffffff'},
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
  multiline: {minHeight: 68, textAlignVertical: 'top'},
  twoCol: {flexDirection: 'row', gap: 10},
  col: {flex: 1, gap: 4},
  noticeBox: {backgroundColor: color.mintSoft, borderRadius: radius.m, padding: 12},
  noticeText: {fontFamily: font, fontSize: 14, fontWeight: '700', color: color.deep},
  errorBox: {backgroundColor: color.dangerBg, borderRadius: radius.m, padding: 12},
  errorText: {fontFamily: font, fontSize: 14, color: color.danger},
  consentBanner: {backgroundColor: color.amberBg, borderColor: color.amber},
  timeline: {gap: 10},
  timelineItem: {
    borderLeftWidth: 3,
    borderLeftColor: color.green,
    paddingLeft: 12,
    paddingVertical: 6,
    gap: 4,
  },
  recapTitle: {fontFamily: font, fontSize: 21, fontWeight: '800', color: '#ffffff'},
  recapBodyCard: {marginTop: space.s},
  narrativeBox: {gap: 4, paddingTop: 6},
  highlightsBox: {gap: 6, paddingTop: 6},
  highlightRow: {borderBottomWidth: 1, borderBottomColor: color.line, paddingBottom: 6, gap: 2},
  farewellBox: {backgroundColor: color.mintSoft, borderRadius: radius.m, padding: 14, marginTop: 4},
  farewellText: {fontFamily: font, fontSize: 15, fontWeight: '700', lineHeight: 22, color: color.deep},
});
