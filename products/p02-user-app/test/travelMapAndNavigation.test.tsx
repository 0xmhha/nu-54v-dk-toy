import React from 'react';
import {Image, View} from 'react-native';
import Renderer from 'react-test-renderer';
import {
  buildExternalMapLink,
  buildExternalMapLinks,
  openExternalNavigation,
  type ExternalLinkOpener,
} from '../src/travel/externalMapLinks.ts';
import {formatKSTDateTime, formatKSTTime} from '../src/travel/kstFormat.ts';
import {TravelMap} from '../src/travel/TravelMap.tsx';
import type {MapInfo, Place} from '../src/travel/catalog.ts';
import {
  computeConsentExpiry,
  computeRecommendationExpiresAt,
  configureTravelDevBaseUrl,
  getTravelDevBaseUrl,
  parseDevTravelOrigin,
} from '../src/travel/privateClient.ts';
import {getTravelV3DevBaseUrl, type NearbyPlaceItem} from '../src/travel/travelV3Client.ts';

const BRANCH_FLAGSHIP = '00000000-0000-4000-8000-000000000001';

const mapInfo: MapInfo = {
  minZoom: 6,
  maxZoom: 18,
  attribution: '© OpenStreetMap contributors · © CARTO',
};

const places: Place[] = [
  {
    id: 'nu54-flagship-cafe',
    name: 'NU54 Seoul Flagship Cafe',
    region: 'jongno',
    address: '서울 종로구 세종대로 175',
    source: 'public-catalog',
    updatedAt: '2026-12-03T00:00:00Z',
    latitude: 37.5714,
    longitude: 126.9768,
    category: 'restaurant',
    branchRef: BRANCH_FLAGSHIP,
    capabilities: ['booking', 'pickup', 'tax_free'],
  },
  {
    id: 'gyeongbokgung-palace',
    name: '경복궁',
    region: 'jongno',
    address: '서울 종로구 사직로 161',
    source: 'public-catalog',
    updatedAt: '2026-12-03T00:00:00Z',
    latitude: 37.5796,
    longitude: 126.977,
    category: 'attraction',
  },
];

describe('KST deterministic formatting (Asia/Seoul UTC+9)', () => {
  test('formats ISO UTC timestamps in KST regardless of host timezone', () => {
    expect(formatKSTTime('2026-12-03T09:30:00Z')).toBe('18:30');
    expect(formatKSTTime('2026-12-03T16:15:00Z')).toBe('01:15');
    expect(formatKSTTime('10:30')).toBe('10:30');
    expect(formatKSTTime('')).toBe('');
    expect(formatKSTTime(undefined)).toBe('');

    expect(formatKSTDateTime('2026-12-03T09:30:00Z')).toBe('2026-12-03 18:30');
    expect(formatKSTDateTime('2026-12-03T16:15:00Z')).toBe('2026-12-04 01:15');
    expect(formatKSTDateTime('2026-12-03T09:30:00Z', true)).toBe('2026-12-03 18:30 KST');
  });
});

describe('externalMapLinks builder & safe fallback opener', () => {
  const dest = {
    name: 'NU54 Seoul Flagship Cafe',
    latitude: 37.5714,
    longitude: 126.9768,
    address: '서울 종로구 세종대로 175',
  };

  test('builds Naver, Kakao, Google, and Apple navigation URLs using only public destination coords', () => {
    const naver = buildExternalMapLink('naver', dest);
    expect(naver?.nativeUrl).toContain('nmap://place?lat=37.571400&lng=126.976800');
    expect(naver?.nativeUrl).toContain('appname=com.nu54renter');
    expect(naver?.webFallbackUrl).toBe('https://map.naver.com/v5/search/NU54%20Seoul%20Flagship%20Cafe');

    const kakao = buildExternalMapLink('kakao', dest);
    expect(kakao?.nativeUrl).toBe('kakaomap://look?p=37.571400,126.976800');
    expect(kakao?.webFallbackUrl).toBe(
      'https://map.kakao.com/link/map/NU54%20Seoul%20Flagship%20Cafe,37.571400,126.976800',
    );

    const google = buildExternalMapLink('google', dest);
    expect(google?.nativeUrl).toContain('https://maps.google.com/?daddr=37.571400,126.976800');
    expect(google?.webFallbackUrl).toContain('https://maps.google.com/?daddr=37.571400,126.976800');

    const apple = buildExternalMapLink('apple', dest);
    expect(apple?.nativeUrl).toContain('https://maps.apple.com/?daddr=37.571400,126.976800');

    expect(buildExternalMapLinks(dest, 'android').map(l => l.provider)).toEqual(['naver', 'kakao', 'google']);
    expect(buildExternalMapLinks(dest, 'ios').map(l => l.provider)).toEqual(['naver', 'kakao', 'apple', 'google']);
  });

  test('rejects invalid coordinates safely without throwing', async () => {
    const bad = {name: 'Bad', latitude: Number.NaN, longitude: 126.9};
    expect(buildExternalMapLink('naver', bad)).toBeUndefined();
    expect(buildExternalMapLinks(bad, 'android')).toEqual([]);
    const opener: ExternalLinkOpener = {openURL: jest.fn()};
    const res = await openExternalNavigation('naver', bad, opener);
    expect(res).toEqual({ok: false, reason: 'invalid_destination'});
    expect(opener.openURL).not.toHaveBeenCalled();
  });

  test('falls back from native app scheme to HTTPS web URL when native map app is unavailable', async () => {
    const opened: string[] = [];
    const opener: ExternalLinkOpener = {
      openURL: jest.fn(async (url: string) => {
        opened.push(url);
        if (url.startsWith('nmap://')) throw new Error('No activity found');
      }),
    };
    const res = await openExternalNavigation('naver', dest, opener);
    expect(res.ok).toBe(true);
    if (res.ok) {
      expect(res.usedFallback).toBe(true);
      expect(res.url).toBe('https://map.naver.com/v5/search/NU54%20Seoul%20Flagship%20Cafe');
    }
    expect(opened).toEqual([
      'nmap://place?lat=37.571400&lng=126.976800&name=NU54%20Seoul%20Flagship%20Cafe&appname=com.nu54renter',
      'https://map.naver.com/v5/search/NU54%20Seoul%20Flagship%20Cafe',
    ]);
  });
});

describe('TravelMap per-tile resilience, zoom, labeled pins & 1-tap external navigation', () => {
  let tree: Renderer.ReactTestRenderer | undefined;

  afterEach(async () => {
    if (tree) {
      await Renderer.act(async () => {
        tree?.unmount();
      });
      tree = undefined;
    }
  });

  const screen = () => JSON.stringify(tree?.toJSON());
  const button = (label: string) =>
    tree!.root.findAll(
      node => node.props.accessibilityLabel === label && typeof node.props.onPress === 'function',
    )[0];

  const press = async (label: string) => {
    const found = button(label);
    expect(found).toBeDefined();
    await Renderer.act(async () => {
      await found.props.onPress();
    });
  };

  test('single tile onError renders a placeholder only for that tile and never blanks out the map or invokes fallback', async () => {
    const fallback = jest.fn();
    await Renderer.act(async () => {
      tree = Renderer.create(
        <TravelMap
          origin="http://127.0.0.1:8080"
          info={mapInfo}
          places={places}
          select={jest.fn()}
          fallback={fallback}
          disabled={false}
          taxFreeBranches={new Set([BRANCH_FLAGSHIP])}
        />,
      );
    });
    await Renderer.act(async () => {
      tree!.root
        .findAllByType(View)
        .find(view => view.props.accessibilityLabel === '공개 지역 지도')!
        .props.onLayout({nativeEvent: {layout: {width: 360, height: 360}}});
    });

    const initialImages = tree!.root.findAllByType(Image);
    expect(initialImages.length).toBeGreaterThan(1);
    const failedUri = initialImages[0].props.source.uri as string;

    await Renderer.act(async () => {
      initialImages[0].props.onError();
    });

    // Map stays rendered, attribution stays visible, fallback is NOT called, remaining tiles stay as Images
    expect(fallback).not.toHaveBeenCalled();
    expect(screen()).toContain('© OpenStreetMap contributors · © CARTO');
    const remainingImages = tree!.root.findAllByType(Image);
    expect(remainingImages.length).toBe(initialImages.length - 1);
    expect(remainingImages.some(img => img.props.source.uri === failedUri)).toBe(false);
    expect(screen()).toContain('map-tile-placeholder-');
  });

  test('supports +/- zoom, viewport height toggle, pin selection quick card, store jump, and external navigation fallback', async () => {
    const select = jest.fn();
    const onOpenStore = jest.fn();
    const openedUrls: string[] = [];
    const opener: ExternalLinkOpener = {
      openURL: jest.fn(async (url: string) => {
        openedUrls.push(url);
        if (url.startsWith('kakaomap://')) throw new Error('KakaoMap not installed');
      }),
    };

    const nearbyItems: NearbyPlaceItem[] = [
      {
        place: places[0],
        distanceKm: 0.35,
        walkMinutes: 5,
        transitMinutes: 3,
        bookable: true,
        pickupReady: true,
        krwcPrepayReady: true,
        taxFreeEligible: true,
      },
    ];

    await Renderer.act(async () => {
      tree = Renderer.create(
        <TravelMap
          origin="http://127.0.0.1:8080"
          info={mapInfo}
          places={places}
          select={select}
          fallback={jest.fn()}
          disabled={false}
          anchor={{latitude: 37.5665, longitude: 126.978, label: '명동 호텔'}}
          taxFreeBranches={new Set([BRANCH_FLAGSHIP])}
          onOpenStore={onOpenStore}
          nearbyItems={nearbyItems}
          externalOpener={opener}
        />,
      );
    });

    await Renderer.act(async () => {
      tree!.root
        .findAllByType(View)
        .find(view => view.props.accessibilityLabel === '공개 지역 지도')!
        .props.onLayout({nativeEvent: {layout: {width: 360, height: 360}}});
    });

    // Default zoom is 14 -> zoom in to 15, then zoom out to 14
    const uriBeforeZoom = tree!.root.findAllByType(Image)[0].props.source.uri as string;
    expect(uriBeforeZoom).toContain('/v1/map/14/');
    await press('지도 확대');
    const uriAfterZoomIn = tree!.root.findAllByType(Image)[0].props.source.uri as string;
    expect(uriAfterZoomIn).toContain('/v1/map/15/');
    await press('지도 축소');
    expect(tree!.root.findAllByType(Image)[0].props.source.uri as string).toContain('/v1/map/14/');

    // Viewport toggle widens map cleanly
    await press('넓게 보기');
    expect(button('기본 크기')).toBeDefined();

    // Nearby walking & transit ETA shown
    expect(screen()).toContain('도보 5분');
    expect(screen()).toContain('면세');

    // Tapping a pin opens quick card WITHOUT immediately invoking select()
    await press('NU54 Seoul Flagship Cafe');
    expect(select).not.toHaveBeenCalled();
    expect(screen()).toContain('travel-map-selected-card');
    expect(screen()).toContain('매장 열기');

    // Store jump button invokes onOpenStore with branchRef
    await press('매장 열기');
    expect(onOpenStore).toHaveBeenCalledWith(BRANCH_FLAGSHIP);

    // 1-tap KakaoMap navigation tries native scheme then falls back to HTTPS web link
    await press('카카오맵');
    expect(openedUrls).toEqual([
      'kakaomap://look?p=37.571400,126.976800',
      'https://map.kakao.com/link/map/NU54%20Seoul%20Flagship%20Cafe,37.571400,126.976800',
    ]);

    // Tapping "상세·예약 보기" hands place to TravelHome detail view
    await press('상세·예약 보기');
    expect(select).toHaveBeenCalledWith(places[0]);
  });

  test('supports 2-touch pinch-to-zoom gesture cleanly without leaving residual scale', async () => {
    await Renderer.act(async () => {
      tree = Renderer.create(
        <TravelMap
          origin="http://127.0.0.1:8080"
          info={mapInfo}
          places={places}
          select={jest.fn()}
          fallback={jest.fn()}
          disabled={false}
        />,
      );
    });
    const mapView = tree!.root
      .findAllByType(View)
      .find(view => view.props.accessibilityLabel === '공개 지역 지도')!;
    await Renderer.act(async () => {
      mapView.props.onLayout({nativeEvent: {layout: {width: 360, height: 360}}});
    });
    expect(tree!.root.findAllByType(Image)[0].props.source.uri).toContain('/v1/map/14/');

    // Simulate 2-finger pinch-out (distance doubles from 100 -> 200 => +1 zoom step)
    const makeGestureEvent = (
      t1: {pageX: number; pageY: number},
      t2: {pageX: number; pageY: number},
      active: boolean,
    ) => ({
      nativeEvent: {
        touches: active
          ? [
              {...t1, identifier: 1},
              {...t2, identifier: 2},
            ]
          : [],
      },
      touchHistory: {
        numberActiveTouches: active ? 2 : 0,
        indexOfSingleActiveTouch: 0,
        mostRecentTimeStamp: Date.now(),
        touchBank: [
          undefined,
          {
            touchActive: active,
            startPageX: 100,
            startPageY: 100,
            currentPageX: t1.pageX,
            currentPageY: t1.pageY,
            previousPageX: 100,
            previousPageY: 100,
            startTimeStamp: 1,
            currentTimeStamp: 2,
            previousTimeStamp: 1,
          },
          {
            touchActive: active,
            startPageX: 200,
            startPageY: 100,
            currentPageX: t2.pageX,
            currentPageY: t2.pageY,
            previousPageX: 200,
            previousPageY: 100,
            startTimeStamp: 1,
            currentTimeStamp: 2,
            previousTimeStamp: 1,
          },
        ],
      },
    });
    const twoFingerGrant = makeGestureEvent({pageX: 100, pageY: 100}, {pageX: 200, pageY: 100}, true);
    const twoFingerSpread = makeGestureEvent({pageX: 50, pageY: 100}, {pageX: 250, pageY: 100}, true);
    const twoFingerRelease = makeGestureEvent({pageX: 50, pageY: 100}, {pageX: 250, pageY: 100}, false);
    await Renderer.act(async () => {
      mapView.props.onResponderGrant(twoFingerGrant);
      mapView.props.onResponderMove(twoFingerSpread);
      mapView.props.onResponderRelease(twoFingerRelease);
    });
    expect(tree!.root.findAllByType(Image)[0].props.source.uri).toContain('/v1/map/15/');
  });
});

describe('dev origin parser & consent/recommendation expiry boundaries', () => {
  afterEach(() => {
    configureTravelDevBaseUrl(undefined);
  });

  test('parseDevTravelOrigin allows HTTPS & loopback/emulator HTTP and rejects insecure remote hosts', () => {
    expect(parseDevTravelOrigin('')).toBeUndefined();
    expect(parseDevTravelOrigin(undefined)).toBeUndefined();
    expect(parseDevTravelOrigin('http://127.0.0.1:8080/')).toBe('http://127.0.0.1:8080');
    expect(parseDevTravelOrigin('http://10.0.2.2:8080')).toBe('http://10.0.2.2:8080');
    expect(parseDevTravelOrigin('http://localhost:8080')).toBe('http://localhost:8080');
    expect(parseDevTravelOrigin('https://demo.example:8443/')).toBe('https://demo.example:8443');
    expect(parseDevTravelOrigin('http://evil.example:8080')).toBeUndefined();
    expect(parseDevTravelOrigin('http://127.0.0.1:8080/api')).toBeUndefined();
    expect(parseDevTravelOrigin('http://127.0.0.1:0')).toBeUndefined();
  });

  test('computeConsentExpiry caps at min(7d, maxLifetimeSeconds - 60s) and computeRecommendationExpiresAt is strictly before consent expiry', () => {
    const now = Date.parse('2026-12-03T12:00:00Z');
    // Unspecified max -> 7 days
    expect(Date.parse(computeConsentExpiry(undefined, now)) - now).toBe(7 * 24 * 3600_000);
    // Policy max 30d -> capped at 7 days
    expect(Date.parse(computeConsentExpiry(30 * 24 * 3600, now)) - now).toBe(7 * 24 * 3600_000);
    // Short policy max 1800s -> 1800 - 60 = 1740s
    expect(Date.parse(computeConsentExpiry(1800, now)) - now).toBe(1740 * 1000);
    // Very short policy max 90s -> clamped >= 60s
    expect(Date.parse(computeConsentExpiry(90, now)) - now).toBe(60 * 1000);

    // Recommendation expiry strictly earlier than short consent expiry
    const shortConsent = new Date(now + 600_000).toISOString();
    const recExpiry = computeRecommendationExpiresAt(shortConsent, now);
    expect(Date.parse(recExpiry)).toBeLessThan(Date.parse(shortConsent));
    expect(Date.parse(recExpiry)).toBe(Date.parse(shortConsent) - 60_000);

    // Recommendation expiry against 7-day consent stays within 24h (strictly < 7d)
    const sevenDayConsent = new Date(now + 7 * 24 * 3600_000).toISOString();
    expect(Date.parse(computeRecommendationExpiresAt(sevenDayConsent, now))).toBe(now + 24 * 3600_000);
  });

  test('configureTravelDevBaseUrl keeps privateClient and v3Client dev origin synchronized', () => {
    expect(getTravelDevBaseUrl()).toBeUndefined();
    expect(getTravelV3DevBaseUrl()).toBeUndefined();
    configureTravelDevBaseUrl('http://127.0.0.1:8080/');
    expect(getTravelDevBaseUrl()).toBe('http://127.0.0.1:8080');
    expect(getTravelV3DevBaseUrl()).toBe('http://127.0.0.1:8080');
  });

  test('Defect #2: openStoreAccess opens opsd --dev public menu via devEntrance while keeping production builds fail-closed', async () => {
    const {openStoreAccess} = require('../src/merchant/storeAccess.ts') as typeof import('../src/merchant/storeAccess.ts');
    const wonAsset = '0x6cc9a40694b62d37708c498f4f767f13807765ea';

    // Production build (no anchor, empty devOrigin) MUST remain fail-closed (undefined)
    expect(await openStoreAccess({branch: BRANCH_FLAGSHIP, name: 'NU54 Seoul Flagship Cafe'}, undefined, undefined, undefined, '')).toBeUndefined();
    expect(
      await openStoreAccess({branch: BRANCH_FLAGSHIP, name: 'NU54 Seoul Flagship Cafe'}, undefined, undefined, undefined, 'http://evil.example:8080'),
    ).toBeUndefined();

    // Dev build with loopback origin reads opsd --dev /v2/customer/stores/{branch}/menu/0 cleanly
    const fetchSpy = jest.spyOn(globalThis, 'fetch').mockImplementation(async input => {
      const url = String(input);
      if (url === `http://127.0.0.1:8080/v2/customer/stores/${BRANCH_FLAGSHIP}/menu/0`) {
        return {
          ok: true,
          status: 200,
          headers: new Headers(),
          json: async () => ({
            branch: BRANCH_FLAGSHIP,
            label: 'NU54 Seoul Flagship Cafe',
            catalogVersion: 1,
            catalog: [
              {
                version: 1,
                sku: 'beans',
                optionKey: 'standard',
                label: 'Single Origin Coffee Beans 250g',
                asset: wonAsset,
                unitPrice: '2200000',
                available: 25,
                skuAvailable: 25,
                metadata: {tax: 'vat10', takeAway: true, taxRefund: true},
              },
              {
                version: 1,
                sku: 'americano',
                optionKey: 'iced',
                label: 'Iced Americano',
                asset: wonAsset,
                unitPrice: '500000',
                available: 80,
                skuAvailable: 80,
                metadata: {tax: 'vat10', takeAway: false, taxRefund: false},
              },
            ],
            orderState: {
              mode: 'open',
              autoKitchen: false,
              taxFreeShop: '123-45-67890-001',
              instantTaxRefund: {enabled: true, minWon: 15000, maxWon: 1000000, feeBps: 0},
            },
          }),
        } as Response;
      }
      return {ok: false, status: 404, headers: new Headers(), json: async () => null} as Response;
    });

    try {
      const access = await openStoreAccess(
        {branch: BRANCH_FLAGSHIP, name: 'NU54 Seoul Flagship Cafe'},
        undefined,
        undefined,
        undefined,
        'http://127.0.0.1:8080',
      );
      expect(access).toBeDefined();
      const menu = await access!.client.publishedMenu();
      expect(menu.shop).toEqual({branch: BRANCH_FLAGSHIP, branchLabel: 'NU54 Seoul Flagship Cafe'});
      expect(menu.catalog).toHaveLength(2);
      expect(menu.catalog.map(r => r.label)).toEqual(['Single Origin Coffee Beans 250g', 'Iced Americano']);
      expect(menu.orderState?.mode).toBe('open');
      expect(menu.orderState?.instantTaxRefund).toEqual({enabled: true, minWon: '15000', maxWon: '1000000', feeBps: 0});
      expect(access!.policy.asset).toBe(wonAsset);
      expect(access!.policy.token?.symbol).toBe('tKRW');
    } finally {
      fetchSpy.mockRestore();
    }
  });
});
