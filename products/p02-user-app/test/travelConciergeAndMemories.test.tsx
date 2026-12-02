import React from 'react';
import {Linking, TextInput} from 'react-native';
import Renderer from 'react-test-renderer';
import {
  activeConsentFor,
  type Consent,
  type Purpose,
} from '../src/travel/privateClient';
import {
  configureTravelV3DevBaseUrl,
  formatKrwInteger,
  parseKrwIntegerBigInt,
  TravelV3Client,
  type ConciergeMessage,
  type ConciergeSession,
  type EscalateConciergeResponse,
  type HybridRecommendationResponse,
  type ListMemoriesResponse,
  type SendConciergeMessageResponse,
  type TravelerProfile,
  type TravelMemory,
  type TripRecap,
} from '../src/travel/travelV3Client';
import {TravelProfileScreen} from '../src/travel/TravelProfileScreen';
import {TravelConciergeScreen} from '../src/travel/TravelConciergeScreen';
import {
  capDeleteAfterToConsent,
  TravelMemoriesScreen,
} from '../src/travel/TravelMemoriesScreen';
import {TravelHome} from '../src/travel/TravelHome';

const mockCalls: {method: string; path: string; body?: unknown}[] = [];
const mockExchangeTravel = jest.fn<Promise<string>, [string, string, string]>();
let mockPrivateEnrollment = JSON.stringify({
  subject: 'traveler-subject-1',
  endpoint: 'https://travel.example',
});

jest.mock('../src/travel/publicDeployment.ts', () => ({
  approvedTravelOrigin: 'https://places.example',
}));

jest.mock('../src/specs/NativeRenterBle.ts', () => ({
  __esModule: true,
  default: {loadDevices: async () => ''},
}));

jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({
  __esModule: true,
  default: {
    loadJournal: async () => '',
    saveJournal: async () => {},
    discardTravelRecording: async () => {},
    loadProfile: async (role: string) => (role === 'travel' ? mockPrivateEnrollment : ''),
    exchangeTravel: (method: string, path: string, body: string) => mockExchangeTravel(method, path, body),
    exchange: async () => JSON.stringify({slots: []}),
  },
}));

const BRANCH_TAX_FREE = '11111111-1111-4111-8111-111111111111';
const BRANCH_CAFE = '22222222-2222-4222-8222-222222222222';
const SESSION_ID = '33333333-3333-4333-8333-333333333333';
const TRIP_ID = '44444444-4444-4444-8444-444444444444';

function makeConsent(purpose: Purpose, revision: number, expiresAt = '2027-12-31T23:59:59Z'): Consent {
  return {
    purpose,
    revision,
    policyVersion: 1,
    recipient: 'travel-recordsd',
    accepted: true,
    expiresAt,
    receipt: `receipt-${purpose}-${revision}`,
  };
}

function makeHybridResponse(projectedCost = 'NaN'): HybridRecommendationResponse {
  return {
    catalogVersion: 1,
    rankingMode: 'hybrid_70_30',
    provider: 'nu54-travel-v3',
    ranked: [
      {
        place: {
          id: 'place-myeongdong-1',
          branchRef: BRANCH_TAX_FREE,
          name: '명동 K-뷰티 면세 플래그십',
          category: 'attraction',
          region: 'seoul',
          address: '서울 중구 명동길 14',
          source: 'public-catalog',
          updatedAt: '2026-12-03T00:00:00Z',
          latitude: 37.5638,
          longitude: 126.9841,
          capabilities: ['booking', 'pickup'],
        },
        distanceKm: 0.22,
        krwcPrepayReady: true,
        taxFreeEligible: true,
        score: {
          distanceScore: 95,
          styleAffinity: 92,
          budgetFit: 90,
          bookingAndHours: 100,
          taxFreeAndKrwc: 100,
          deterministicRaw: 95,
          deterministicPart: 66.5,
          llmRankBoost: 28.5,
          finalScore: 95,
        },
        reasons: ['숙소 도보 3분 · 즉시 Tax-Free 지원'],
      },
    ],
    days: [
      {
        day: 1,
        date: '2026-12-03',
        stops: [{place: 'place-myeongdong-1', start: '10:30', end: '12:00'}],
        details: [
          {
            name: '명동 K-뷰티 면세 플래그십',
            category: 'attraction',
            estimatedCost: '35000',
          },
        ],
        projectedCost,
      },
    ],
    preview: {
      id: 'preview-1',
      region: 'seoul',
      projectedCost,
    },
  };
}

const treeText = (tree: Renderer.ReactTestRenderer | undefined) => JSON.stringify(tree?.toJSON());

function findControl(tree: Renderer.ReactTestRenderer, match: string) {
  return tree.root.findAll(node =>
    ((node.props.testID === match || node.props.label === match || node.props.accessibilityLabel === match) &&
      (typeof node.props.run === 'function' || typeof node.props.onPress === 'function')),
  )[0];
}

async function pressControl(tree: Renderer.ReactTestRenderer, match: string) {
  const found = findControl(tree, match);
  if (!found) throw new Error(`Control "${match}" not found in ${treeText(tree)}`);
  await Renderer.act(async () => {
    const fn = (found.props.run ?? found.props.onPress) as () => void | Promise<void>;
    await fn();
  });
}

async function flushMicrotasks(rounds = 10) {
  await Renderer.act(async () => {
    for (let i = 0; i < rounds; i++) {
      await Promise.resolve();
    }
  });
}

beforeEach(() => {
  mockCalls.length = 0;
  mockExchangeTravel.mockReset();
  mockPrivateEnrollment = JSON.stringify({
    subject: 'traveler-subject-1',
    endpoint: 'https://travel.example',
  });
  configureTravelV3DevBaseUrl(undefined);
});

afterEach(() => {
  configureTravelV3DevBaseUrl(undefined);
  jest.useRealTimers();
  jest.restoreAllMocks();
});

describe('Travel AI v3 Screens, Consents, Concierge & Memories (P02)', () => {
  test('parseKrwIntegerBigInt & formatKrwInteger safely guard non-finite values and preserve large integers', () => {
    expect(parseKrwIntegerBigInt('NaN')).toBeUndefined();
    expect(parseKrwIntegerBigInt('Infinity')).toBeUndefined();
    expect(parseKrwIntegerBigInt('-100')).toBeUndefined();
    expect(parseKrwIntegerBigInt('bad-cost')).toBeUndefined();
    expect(parseKrwIntegerBigInt(Number.NaN)).toBeUndefined();
    expect(parseKrwIntegerBigInt(Number.POSITIVE_INFINITY)).toBeUndefined();
    expect(parseKrwIntegerBigInt('12.34')).toBe(12n);
    expect(parseKrwIntegerBigInt(18000)).toBe(18000n);
    expect(parseKrwIntegerBigInt('9007199254740993')).toBe(9007199254740993n);

    expect(formatKrwInteger('NaN', 'ko')).toBe('0원');
    expect(formatKrwInteger('Infinity', 'en')).toBe('0 KRW');
    expect(formatKrwInteger('9007199254740993', 'ko')).toBe('9,007,199,254,740,993원');
    expect(formatKrwInteger(35000, 'en')).toBe('35,000 KRW');
  });

  test('TravelProfileScreen handles missing consents with inline CTA, forwards active consent revisions & taxFreeBranches, and guards non-finite projectedCost', async () => {
    const consentsStore: Consent[] = [];
    const savedProfiles: unknown[] = [];
    const hybridPayloads: unknown[] = [];
    const discoveredBranches: string[][] = [];

    mockExchangeTravel.mockImplementation(async (method, path, rawBody) => {
      const body = rawBody ? JSON.parse(rawBody) : undefined;
      mockCalls.push({method, path, body});
      if (method === 'GET' && path === '/consents') {
        return JSON.stringify({consents: consentsStore});
      }
      if (method === 'POST' && path === '/consents') {
        const purpose = (body as {purpose: Purpose}).purpose;
        const nextRev = purpose === 'profile' ? 4 : 7;
        const granted = makeConsent(purpose, nextRev);
        consentsStore.push(granted);
        return JSON.stringify({consent: granted});
      }
      if (method === 'GET' && path === '/profile') {
        return JSON.stringify({});
      }
      if (method === 'PUT' && path === '/profile') {
        savedProfiles.push(body);
        const profile: TravelerProfile = {
          consentRevision: 4,
          travelStyle: 'foodie',
          tripPurpose: 'leisure',
          stayRegion: 'seoul',
          stayName: '명동 스테이 호텔',
          stayLat: 37.5636,
          stayLng: 126.9834,
          dailyBudgetKrw: 150000,
          preferredLang: 'ko',
          updatedAt: '2026-12-03T01:00:00Z',
        };
        return JSON.stringify({profile});
      }
      if (method === 'POST' && path === '/recommendations/hybrid') {
        hybridPayloads.push(body);
        // Inject non-finite projectedCost string "NaN" to prove zero BigInt crash!
        return JSON.stringify(makeHybridResponse('NaN'));
      }
      throw new Error(`unexpected ${method} ${path}`);
    });

    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(
          <TravelProfileScreen
            taxFreeBranches={[BRANCH_CAFE]}
            onTaxFreeBranchesDiscovered={branches => discoveredBranches.push(branches)}
          />,
        );
      });
      await flushMicrotasks();

      // Missing consents -> inline consent grant banner shown
      expect(treeText(tree)).toContain('travel-profile-consent-banner');

      // Grant missing consents via inline CTA
      await pressControl(tree, 'travel-profile-grant-consent-btn');
      await flushMicrotasks();
      expect(consentsStore.map(c => `${c.purpose}:${c.revision}`)).toEqual(['profile:4', 'recommendation:7']);
      expect(treeText(tree)).not.toContain('travel-profile-consent-banner');

      // Save profile -> must send active consentRevision = 4 (NOT hardcoded 1)
      await pressControl(tree, '여행 프로필 저장');
      await flushMicrotasks();
      expect(savedProfiles).toHaveLength(1);
      expect((savedProfiles[0] as {consentRevision: number}).consentRevision).toBe(4);

      // Generate hybrid recommendation -> must send active recommendation consentRevision = 7 AND taxFreeBranches
      await pressControl(tree, '맞춤 다일 AI 추천 받기');
      await flushMicrotasks();
      expect(hybridPayloads).toHaveLength(1);
      expect((hybridPayloads[0] as {consentRevision: number}).consentRevision).toBe(7);
      expect((hybridPayloads[0] as {taxFreeBranches?: string[]}).taxFreeBranches).toEqual([BRANCH_CAFE]);

      // Ranked places & multi-day itinerary render cleanly despite projectedCost: "NaN"
      const rendered = treeText(tree);
      expect(rendered).toContain('명동 K-뷰티 면세 플래그십');
      expect(rendered).toContain('즉시 Tax-Free');
      expect(discoveredBranches.some(list => list.includes(BRANCH_TAX_FREE))).toBe(true);
    } finally {
      await Renderer.act(async () => { tree?.unmount(); });
    }
  });

  test('TravelConciergeScreen normalizes emergency tel: URIs (no tel:tel:), dispatches onNavigate actions, polls operator replies, and cleans up timers', async () => {
    jest.useFakeTimers();
    const openUrlSpy = jest.spyOn(Linking, 'openURL').mockResolvedValue(undefined);
    const onNavigate = jest.fn();

    let sessionPollCount = 0;
    const baseSession: ConciergeSession = {
      id: SESSION_ID,
      consentRevision: 5,
      title: '여권 분실 긴급 문의',
      category: 'emergency',
      severity: 'critical',
      preferredLang: 'ko',
      state: 'active',
      createdAt: '2026-12-03T01:00:00Z',
      lastMessageAt: '2026-12-03T01:00:05Z',
    };
    const userMsg: ConciergeMessage = {
      seq: 1,
      role: 'user',
      body: '응급 상황 또는 여권·지갑 분실 시 긴급 연락처와 대처 방법을 알려주세요.',
      createdAt: '2026-12-03T01:00:00Z',
    };
    const assistantMsg: ConciergeMessage = {
      seq: 2,
      role: 'assistant',
      body: '즉시 112에 신고하시고 아래 바로가기를 이용하세요.',
      createdAt: '2026-12-03T01:00:05Z',
      structuredActions: [
        {id: 'a1', kind: 'call', label: '경찰 112 전화', target: 'tel:112'},
        {id: 'a2', kind: 'open_screen', label: '지갑 충전 열기', target: 'charge-swap'},
        {id: 'a3', kind: 'check_order', label: '주문 상태 확인', target: 'sale-123'},
        {id: 'a4', kind: 'open_place', label: '명동 지점 보기', target: BRANCH_TAX_FREE},
        {id: 'a5', kind: 'open_recap', label: '여행 리캡 보기', target: TRIP_ID},
      ],
    };

    mockExchangeTravel.mockImplementation(async (method, path, rawBody) => {
      const body = rawBody ? JSON.parse(rawBody) : undefined;
      mockCalls.push({method, path, body});
      if (method === 'GET' && path === '/consents') {
        return JSON.stringify({consents: [makeConsent('concierge', 5)]});
      }
      if (method === 'POST' && path === '/concierge/sessions') {
        expect((body as {consentRevision: number}).consentRevision).toBe(5);
        return JSON.stringify({session: baseSession});
      }
      if (method === 'POST' && path === '/concierge/messages') {
        expect((body as {consentRevision: number}).consentRevision).toBe(5);
        const reply: SendConciergeMessageResponse = {
          session: baseSession,
          userMessage: userMsg,
          assistantMessage: assistantMsg,
          playbook: 'emergency_lost_passport',
          category: 'emergency',
          severity: 'critical',
          recommendEscalate: true,
          provider: 'nu54-concierge-v3',
        };
        return JSON.stringify(reply);
      }
      if (method === 'POST' && path === '/concierge/escalate') {
        expect((body as {consentRevision: number}).consentRevision).toBe(5);
        const esc: EscalateConciergeResponse = {
          escalationId: 'esc-1',
          sessionId: SESSION_ID,
          ticketId: 'TKT-9001',
          dispatchState: 'acked',
          category: 'emergency',
          severity: 'critical',
        };
        return JSON.stringify(esc);
      }
      if (method === 'GET' && path === `/concierge/sessions/${SESSION_ID}`) {
        sessionPollCount++;
        return JSON.stringify({
          session: {...baseSession, state: 'escalated', escalationTicketId: 'TKT-9001'},
          messages: [
            userMsg,
            assistantMsg,
            {
              seq: 3,
              role: 'operator',
              body: '운영자입니다. 가까운 명동 파출소 위치를 안내해 드립니다.',
              createdAt: '2026-12-03T01:02:00Z',
            },
          ],
        });
      }
      throw new Error(`unexpected ${method} ${path}`);
    });

    const clearIntervalSpy = jest.spyOn(global, 'clearInterval');
    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(
          <TravelConciergeScreen onNavigate={onNavigate} />,
        );
      });
      await flushMicrotasks();

      // Send emergency quick-topic prompt
      await pressControl(tree, '응급·분실');
      await flushMicrotasks();

      // Emergency banner hotlines 112 / 119 / 1330 MUST call tel:112 / tel:119 / tel:1330
      await pressControl(tree, '112 경찰 신고');
      await pressControl(tree, '119 구급 · 소방');
      await pressControl(tree, '1330 한국관광안내 24시간');
      // Structured action carrying target: "tel:112" MUST normalize to "tel:112" (NEVER "tel:tel:112"!)
      await pressControl(tree, '경찰 112 전화');

      expect(openUrlSpy.mock.calls.map(c => c[0])).toEqual([
        'tel:112',
        'tel:119',
        'tel:1330',
        'tel:112',
      ]);
      for (const [url] of openUrlSpy.mock.calls) {
        expect(url).not.toContain('tel:tel:');
      }

      // Structured actions dispatch onNavigate with exact kind & target
      await pressControl(tree, '지갑 충전 열기');
      await pressControl(tree, '주문 상태 확인');
      await pressControl(tree, '명동 지점 보기');
      await pressControl(tree, '여행 리캡 보기');
      expect(onNavigate.mock.calls).toEqual([
        ['charge-swap'],
        ['sale-123'],
        [`place:${BRANCH_TAX_FREE}`],
        [`recap:${TRIP_ID}`],
      ]);

      // Escalate to operator -> ticket card appears with manual refresh & automatic polling
      await pressControl(tree, 'concierge-escalate-btn');
      await flushMicrotasks();
      expect(treeText(tree)).toContain('TKT-9001');

      // Manual refresh button fetches operator reply
      await pressControl(tree, 'concierge-refresh-btn');
      await flushMicrotasks();
      expect(sessionPollCount).toBe(1);
      expect(treeText(tree)).toContain('운영자입니다. 가까운 명동 파출소 위치를 안내해 드립니다.');

      // Automatic polling interval ticks once after 10s
      await Renderer.act(async () => {
        await jest.advanceTimersByTimeAsync(10_500);
      });
      expect(sessionPollCount).toBeGreaterThanOrEqual(2);
    } finally {
      await Renderer.act(async () => { tree?.unmount(); });
    }
    // Unmount cleans up the polling interval
    expect(clearIntervalSpy).toHaveBeenCalled();
  });

  test('TravelMemoriesScreen caps deleteAfter to consent expiresAt, logs memories with active memory_journal revision, and renders Trip Recap', async () => {
    const consentExpires = '2026-12-10T12:00:00Z';
    expect(capDeleteAfterToConsent('2027-02-01T00:00:00Z', consentExpires)).toBe('2026-12-10T12:00:00.000Z');
    expect(capDeleteAfterToConsent('2026-12-05T00:00:00Z', consentExpires)).toBe('2026-12-05T00:00:00.000Z');
    expect(capDeleteAfterToConsent('2026-12-05T00:00:00Z', undefined)).toBe('2026-12-05T00:00:00.000Z');

    const addedMemories: Record<string, unknown>[] = [];
    const consentsStore: Consent[] = [];
    const onShareRecap = jest.fn();

    const recapResponse: TripRecap = {
      id: TRIP_ID,
      consentRevision: 6,
      consentPurpose: 'memory_journal',
      tripTitle: '서울 미식 & 즉시 Tax-Free 여행',
      preferredLang: 'ko',
      startAt: '2026-12-03T09:00:00Z',
      endAt: '2026-12-05T18:00:00Z',
      totalPlaces: 1,
      uniqueRegions: ['seoul'],
      totalDistanceKm: 4.2,
      totalSpentKrw: 52000,
      totalTaxSavedKrw: 4727,
      moodSummary: {happy: 1},
      topMood: 'happy',
      routePolyline: [
        {
          memoryId: 'mem-1',
          title: '성수 브런치 카페',
          mood: 'happy',
          lat: 37.5445,
          lng: 127.056,
          visitedAt: '2026-12-03T11:00:00Z',
          legDistanceKm: 0,
          cumulativeDistanceKm: 4.2,
        },
      ],
      highlights: [
        {
          memoryId: 'mem-1',
          title: '성수 브런치 카페',
          mood: 'happy',
          visitedAt: '2026-12-03T11:00:00Z',
          expenseKrw: 52000,
          taxSavedKrw: 4727,
          noteExcerpt: '즉시 Tax-Free로 커피 원두 세트 구매!',
        },
      ],
      narrativeSummary: '성수와 명동을 둘러본 알찬 서울 여행이었습니다.',
      farewellMessage: '즐거운 한국 여행이었습니다! 출국 전 공항에서 보드를 반납하세요.',
      shareableMarkdown: '# 서울 여행 리캡 · 52,000원 (Tax-Free 4,727원 절약)',
      generatedAt: '2026-12-05T18:00:00Z',
    };

    const memoriesState: ListMemoriesResponse = {
      memories: [],
      routePolyline: [],
      totalDistanceKm: 0,
      totalSpentKrw: 0,
      totalTaxSavedKrw: 0,
    };

    mockExchangeTravel.mockImplementation(async (method, path, rawBody) => {
      const body = rawBody ? JSON.parse(rawBody) : undefined;
      mockCalls.push({method, path, body});
      if (method === 'GET' && path === '/consents') {
        return JSON.stringify({consents: consentsStore});
      }
      if (method === 'POST' && path === '/consents') {
        const purpose = (body as {purpose: Purpose}).purpose;
        const granted = makeConsent(purpose, 6, consentExpires);
        consentsStore.push(granted);
        return JSON.stringify({consent: granted});
      }
      if (method === 'GET' && path === '/memories') {
        return JSON.stringify(memoriesState);
      }
      if (method === 'GET' && path === '/recap') {
        return JSON.stringify({});
      }
      if (method === 'POST' && path === '/memories') {
        addedMemories.push(body as Record<string, unknown>);
        const req = body as TravelMemory;
        const created: TravelMemory = {
          ...req,
          id: 'mem-1',
          visitedAt: '2026-12-03T11:00:00Z',
        };
        memoriesState.memories = [created];
        memoriesState.totalSpentKrw = 52000;
        memoriesState.totalTaxSavedKrw = 4727;
        memoriesState.totalDistanceKm = 4.2;
        return JSON.stringify({memory: created});
      }
      if (method === 'POST' && path === '/recap/generate') {
        expect((body as {consentRevision: number}).consentRevision).toBe(6);
        return JSON.stringify({recap: recapResponse});
      }
      throw new Error(`unexpected ${method} ${path}`);
    });

    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(
          <TravelMemoriesScreen onShareRecap={onShareRecap} />,
        );
      });
      await flushMicrotasks();

      // Missing memory_journal consent -> inline grant banner shown
      expect(treeText(tree)).toContain('memories-consent-banner');
      await pressControl(tree, 'memories-grant-consent-btn');
      await flushMicrotasks();
      expect(activeConsentFor(consentsStore, 'memory_journal', 'memories')?.revision).toBe(6);

      // Fill title & note and save memory
      const inputs = tree.root.findAllByType(TextInput);
      const titleInput = inputs.find(n => n.props.accessibilityLabel === '장소 제목');
      const noteInput = inputs.find(n => n.props.accessibilityLabel === '여행 메모');
      const spendInput = inputs.find(n => n.props.accessibilityLabel === 'KRWC 지출 금액');
      const taxInput = inputs.find(n => n.props.accessibilityLabel === 'Tax-Free 절약 금액');
      await Renderer.act(async () => {
        titleInput?.props.onChangeText('성수 브런치 카페');
        noteInput?.props.onChangeText('즉시 Tax-Free로 원두 구매!');
        spendInput?.props.onChangeText('52000');
        taxInput?.props.onChangeText('4727');
      });

      await pressControl(tree, 'save-memory-btn');
      await flushMicrotasks();

      expect(addedMemories).toHaveLength(1);
      expect(addedMemories[0]?.consentRevision).toBe(6);
      const sentDeleteAfter = String(addedMemories[0]?.deleteAfter ?? '');
      expect(Date.parse(sentDeleteAfter)).toBeLessThanOrEqual(Date.parse(consentExpires));

      // Timeline displays logged memory
      expect(treeText(tree)).toContain('성수 브런치 카페');

      // Generate Trip Recap & verify rendering + sharing
      await pressControl(tree, 'generate-recap-btn');
      await flushMicrotasks();
      const rendered = treeText(tree);
      expect(rendered).toContain('서울 미식 & 즉시 Tax-Free 여행');
      expect(rendered).toContain('즐거운 한국 여행이었습니다!');
      expect(rendered).toContain('4,727원');

      await pressControl(tree, 'share-recap-btn');
      expect(onShareRecap).toHaveBeenCalledWith(recapResponse.shareableMarkdown);
    } finally {
      await Renderer.act(async () => { tree?.unmount(); });
    }
  });

  test('TravelHome wires concierge onNavigate to memories recap and passes live taxFreeBranches', async () => {
    const baseSession: ConciergeSession = {
      id: SESSION_ID,
      consentRevision: 3,
      title: 'Tax-Free 문의',
      category: 'tax_refund',
      severity: 'low',
      preferredLang: 'ko',
      state: 'active',
      createdAt: '2026-12-03T01:00:00Z',
      lastMessageAt: '2026-12-03T01:00:01Z',
    };
    const userMsg: ConciergeMessage = {
      seq: 1,
      role: 'user',
      body: '리캡 보여줘',
      createdAt: '2026-12-03T01:00:00Z',
    };
    const assistantMsg: ConciergeMessage = {
      seq: 2,
      role: 'assistant',
      body: '여행 리캡으로 바로 이동합니다.',
      createdAt: '2026-12-03T01:00:01Z',
      structuredActions: [{id: 'r1', kind: 'open_recap', label: '여행 리캡 열기', target: TRIP_ID}],
    };

    mockExchangeTravel.mockImplementation(async (method, path) => {
      if (method === 'GET' && path === '/consents') {
        return JSON.stringify({
          consents: [
            makeConsent('concierge', 3),
            makeConsent('memory_journal', 4),
            makeConsent('profile', 2),
            makeConsent('recommendation', 2),
          ],
        });
      }
      if (method === 'POST' && path === '/concierge/sessions') {
        return JSON.stringify({session: baseSession});
      }
      if (method === 'POST' && path === '/concierge/messages') {
        const reply: SendConciergeMessageResponse = {
          session: baseSession,
          userMessage: userMsg,
          assistantMessage: assistantMsg,
          playbook: 'tax_refund_guide',
          category: 'tax_refund',
          severity: 'low',
          recommendEscalate: false,
          provider: 'nu54-concierge-v3',
        };
        return JSON.stringify(reply);
      }
      if (method === 'GET' && path === '/memories') {
        return JSON.stringify({
          memories: [],
          routePolyline: [],
          totalDistanceKm: 0,
          totalSpentKrw: 0,
          totalTaxSavedKrw: 0,
        });
      }
      return JSON.stringify({});
    });

    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(
          <TravelHome
            back={() => {}}
            permission={async () => false}
            initialV3Screen="concierge"
            initialTaxFreeBranches={[BRANCH_TAX_FREE]}
          />,
        );
      });
      await flushMicrotasks();

      expect(treeText(tree)).toContain('travel-concierge-screen');
      await pressControl(tree, '즉시 Tax-Free');
      await flushMicrotasks();
      await pressControl(tree, '여행 리캡 열기');
      await flushMicrotasks();

      // Structured action open_recap navigated TravelHome directly to TravelMemoriesScreen!
      expect(treeText(tree)).toContain('travel-memories-screen');
    } finally {
      await Renderer.act(async () => { tree?.unmount(); });
    }
  });

  test('TravelV3Client supports local dev HTTP recordsd base URL cleanly alongside mTLS', async () => {
    const fetchMock = jest.fn().mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({consents: [makeConsent('profile', 9)]}),
    });
    const originalFetch = global.fetch;
    global.fetch = fetchMock as unknown as typeof fetch;
    try {
      configureTravelV3DevBaseUrl('http://127.0.0.1:8091');
      const client = new TravelV3Client();
      const consents = await client.getConsents();
      expect(consents).toHaveLength(1);
      expect(consents[0]?.revision).toBe(9);
      expect(fetchMock).toHaveBeenCalledWith(
        'http://127.0.0.1:8091/v1/private/consents',
        expect.objectContaining({method: 'GET'}),
      );
    } finally {
      global.fetch = originalFetch;
    }
  });
});
