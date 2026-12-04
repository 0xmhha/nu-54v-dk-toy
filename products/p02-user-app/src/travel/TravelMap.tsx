import React, {useEffect, useMemo, useRef, useState} from 'react';
import {Image, PanResponder, Pressable, StyleSheet, Text, View, type GestureResponderEvent} from 'react-native';
import {actionBranch, geographicPoint, isPlaceTaxFree, type MapInfo, type Place} from './catalog.ts';
import {
  buildExternalMapLinks,
  openExternalNavigation,
  type ExternalLinkOpener,
  type ExternalMapProvider,
} from './externalMapLinks.ts';
import {formatDistanceKm, haversineKm, type NearbyPlaceItem} from './travelV3Client.ts';

const tileSize = 256;
const wrap = (x: number, width: number): number => ((x % width) + width) % width;

export type MapAnchor = {
  latitude: number;
  longitude: number;
  label?: string;
  /** `here` is the phone's own approximate position; the default is a stay chosen by the traveller. */
  kind?: 'stay' | 'here';
};

type PinCategory = 'cafe' | 'food' | 'shop' | 'culture' | 'stay';

type PinVisual = {
  category: PinCategory;
  badge: string;
  bg: string;
  border: string;
  text: string;
};

const PIN_VISUALS: Record<PinCategory, PinVisual> = {
  cafe: {category: 'cafe', badge: '카페', bg: '#fff7ed', border: '#c2410c', text: '#7c2d12'},
  food: {category: 'food', badge: '맛집', bg: '#fef3c7', border: '#b45309', text: '#78350f'},
  shop: {category: 'shop', badge: '쇼핑', bg: '#eef2ff', border: '#4338ca', text: '#312e81'},
  culture: {category: 'culture', badge: '명소', bg: '#ecfdf5', border: '#15803d', text: '#14532d'},
  stay: {category: 'stay', badge: '숙소', bg: '#f1f5f9', border: '#475569', text: '#1e293b'},
};

function classifyPlace(place: Place): PinVisual {
  const lower = `${place.name} ${place.address}`.toLowerCase();
  if (/카페|커피|cafe|coffee|bakery|베이커리|디저트/.test(lower)) return PIN_VISUALS.cafe;
  if (/호텔|스테이|숙소|hotel|stay|guesthouse/.test(lower)) return PIN_VISUALS.stay;
  if (/면세|쇼핑|스토어|뷰티|shop|mall|flagship|duty|market/.test(lower)) return PIN_VISUALS.shop;
  if (place.category === 'restaurant') return PIN_VISUALS.food;
  return PIN_VISUALS.culture;
}

function truncatePinLabel(name: string, maxChars = 12): string {
  const chars = Array.from(name.trim());
  if (chars.length <= maxChars) return chars.join('');
  return `${chars.slice(0, maxChars - 1).join('')}…`;
}

function touchDistance(event: GestureResponderEvent): number | null {
  const touches = event.nativeEvent.touches;
  if (!touches || touches.length < 2) return null;
  const first = touches[0];
  const second = touches[1];
  if (!first || !second) return null;
  const dx = first.pageX - second.pageX;
  const dy = first.pageY - second.pageY;
  const dist = Math.hypot(dx, dy);
  return Number.isFinite(dist) && dist > 0 ? dist : null;
}

export type TravelMapProps = {
  origin: string;
  info: MapInfo;
  places: Place[];
  select: (place: Place) => void;
  fallback: () => void;
  disabled: boolean;
  anchor?: MapAnchor;
  taxFreeBranches?: ReadonlySet<string>;
  onOpenStore?: (branchRef: string) => void;
  onFocusPlace?: (place: Place) => void;
  nearbyItems?: readonly NearbyPlaceItem[];
  externalOpener?: ExternalLinkOpener;
};

export function TravelMap({
  origin,
  info,
  places,
  select,
  fallback,
  disabled,
  anchor,
  taxFreeBranches,
  onOpenStore,
  onFocusPlace,
  nearbyItems,
  externalOpener,
}: TravelMapProps): React.JSX.Element {
  const markers = useMemo(
    () =>
      places.flatMap(place => {
        const point = geographicPoint(place);
        return point ? [{place, ...point}] : [];
      }),
    [places],
  );

  const anchorPoint = useMemo(() => {
    if (!anchor) return undefined;
    return geographicPoint({
      id: 'anchor',
      name: anchor.label ?? '숙소',
      address: '',
      source: '',
      updatedAt: '',
      latitude: anchor.latitude,
      longitude: anchor.longitude,
    });
  }, [anchor]);

  const nearbyRows = useMemo(() => {
    if (nearbyItems && nearbyItems.length > 0) {
      return nearbyItems.slice(0, 4).map(item => ({
        place: item.place,
        distanceKm: item.distanceKm,
        walkMinutes: item.walkMinutes,
        transitMinutes: item.transitMinutes,
        krwcReady: Boolean(item.krwcPrepayReady || actionBranch(item.place, 'booking') || actionBranch(item.place, 'pickup')),
        taxFree: Boolean(item.taxFreeEligible || isPlaceTaxFree(item.place, taxFreeBranches)),
      }));
    }
    if (!anchor) return [];
    return markers
      .flatMap(m => {
        if (typeof m.place.latitude !== 'number' || typeof m.place.longitude !== 'number') return [];
        const distanceKm = haversineKm(anchor.latitude, anchor.longitude, m.place.latitude, m.place.longitude);
        const bookingBranch = actionBranch(m.place, 'booking');
        const pickupBranch = actionBranch(m.place, 'pickup');
        const taxFree = isPlaceTaxFree(m.place, taxFreeBranches);
        return [
          {
            place: m.place,
            distanceKm,
            walkMinutes: undefined as number | undefined,
            transitMinutes: undefined as number | undefined,
            krwcReady: Boolean(bookingBranch || pickupBranch),
            taxFree,
          },
        ];
      })
      .sort((a, b) => a.distanceKm - b.distanceKm)
      .slice(0, 3);
  }, [anchor, markers, nearbyItems, taxFreeBranches]);

  const first = markers[0];
  const initialCenter = anchor?.kind === 'here' && anchorPoint ? {x: anchorPoint.x, y: anchorPoint.y}
    : first ? {x: first.x, y: first.y} : {x: 0.5, y: 0.5};
  const [center, setCenter] = useState<{x: number; y: number}>(initialCenter);
  const [zoom, setZoom] = useState<number>(() => Math.min(info.maxZoom, Math.max(info.minZoom, 14)));
  const [expanded, setExpanded] = useState<boolean>(false);
  const [failedTiles, setFailedTiles] = useState<ReadonlySet<string>>(() => new Set());
  const [focusedPlaceId, setFocusedPlaceId] = useState<string | undefined>(undefined);
  const [navNote, setNavNote] = useState<string>('');
  const [layout, setLayout] = useState<{width: number; height: number}>({width: 0, height: 0});
  const [pinchScale, setPinchScale] = useState<number>(1);

  const startRef = useRef(center);
  const pinchStartDistRef = useRef<number | null>(null);
  const pinchStartZoomRef = useRef<number>(zoom);
  const pinchScaleRef = useRef<number>(1);

  useEffect(() => {
    setFailedTiles(new Set());
  }, [origin]);

  const focusedPlace = useMemo(
    () => places.find(item => item.id === focusedPlaceId),
    [places, focusedPlaceId],
  );

  const clampZoom = (next: number): number => Math.min(info.maxZoom, Math.max(info.minZoom, next));

  const tileCount = 2 ** zoom;
  const world = tileSize * tileCount;

  const pan = useMemo(
    () =>
      PanResponder.create({
        onStartShouldSetPanResponder: event => (event.nativeEvent.touches?.length ?? 0) >= 2,
        onMoveShouldSetPanResponder: (event, state) =>
          (event.nativeEvent.touches?.length ?? 0) >= 2 || Math.abs(state.dx) + Math.abs(state.dy) > 8,
        onPanResponderGrant: event => {
          startRef.current = center;
          const dist = touchDistance(event);
          if (dist !== null) {
            pinchStartDistRef.current = dist;
            pinchStartZoomRef.current = zoom;
            pinchScaleRef.current = 1;
            setPinchScale(1);
          } else {
            pinchStartDistRef.current = null;
          }
        },
        onPanResponderMove: (event, {dx, dy}) => {
          const dist = touchDistance(event);
          if (dist !== null) {
            if (pinchStartDistRef.current === null) {
              pinchStartDistRef.current = dist;
              pinchStartZoomRef.current = zoom;
            }
            const rawScale = dist / pinchStartDistRef.current;
            const clampedScale = Math.max(0.65, Math.min(1.8, rawScale));
            pinchScaleRef.current = clampedScale;
            setPinchScale(clampedScale);
            return;
          }
          if (pinchStartDistRef.current !== null) return;
          setCenter({
            x: wrap(startRef.current.x - dx / world, 1),
            y: Math.max(0, Math.min(1, startRef.current.y - dy / world)),
          });
        },
        onPanResponderRelease: () => {
          if (pinchStartDistRef.current !== null) {
            const zoomDelta = Math.round(Math.log2(Math.max(0.25, pinchScaleRef.current)));
            const nextZoom = Math.min(info.maxZoom, Math.max(info.minZoom, pinchStartZoomRef.current + zoomDelta));
            setZoom(nextZoom);
            pinchStartDistRef.current = null;
            pinchScaleRef.current = 1;
            setPinchScale(1);
          }
        },
        onPanResponderTerminate: () => {
          pinchStartDistRef.current = null;
          pinchScaleRef.current = 1;
          setPinchScale(1);
        },
      }),
    [center, info.maxZoom, info.minZoom, world, zoom],
  );

  const left = center.x * world - layout.width / 2;
  const top = center.y * world - layout.height / 2;

  const tiles: React.JSX.Element[] = [];
  if (layout.width > 0 && layout.height > 0) {
    for (
      let row = Math.max(0, Math.floor(top / tileSize));
      row < tileCount && row * tileSize < top + layout.height;
      row++
    ) {
      for (let col = Math.floor(left / tileSize); col * tileSize < left + layout.width; col++) {
        const wrappedCol = wrap(col, tileCount);
        const tileKey = `${zoom}/${wrappedCol}/${row}`;
        const slotLeft = col * tileSize - left;
        const slotTop = row * tileSize - top;

        if (failedTiles.has(tileKey)) {
          tiles.push(
            <View
              key={`${zoom}/${col}/${row}`}
              testID={`map-tile-placeholder-${tileKey}`}
              style={[styles.tile, styles.tilePlaceholder, {left: slotLeft, top: slotTop}]}
            >
              <View style={styles.tileGridH} />
              <View style={styles.tileGridV} />
            </View>,
          );
        } else {
          tiles.push(
            <Image
              key={`${zoom}/${col}/${row}`}
              style={[styles.tile, {left: slotLeft, top: slotTop}]}
              source={{uri: `${origin}/v1/map/${zoom}/${wrappedCol}/${row}.png`}}
              onError={() => {
                setFailedTiles(prev => {
                  if (prev.has(tileKey)) return prev;
                  const next = new Set(prev);
                  next.add(tileKey);
                  return next;
                });
              }}
            />,
          );
        }
      }
    }
  }

  const equatorialMetersPerPixel = 40075016.686 / world;
  const latitudeScale = Math.cos(Math.atan(Math.sinh(Math.PI * (1 - 2 * center.y))));
  const scale = Math.max(1, Math.round(equatorialMetersPerPixel * latitudeScale * 64));

  if (!first) {
    return (
      <View style={styles.emptyBox}>
        <Text style={styles.emptyText}>공개 지도 좌표가 없습니다.</Text>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="목록 보기"
          style={styles.control}
          onPress={fallback}
        >
          <Text style={styles.controlText}>목록 보기</Text>
        </Pressable>
      </View>
    );
  }

  const handlePinPress = (place: Place): void => {
    setNavNote('');
    setFocusedPlaceId(place.id);
    onFocusPlace?.(place);
  };

  const handleExternalNav = async (provider: ExternalMapProvider, target: Place): Promise<void> => {
    if (typeof target.latitude !== 'number' || typeof target.longitude !== 'number') {
      setNavNote('이 장소의 공개 좌표가 없어 외부 지도를 열 수 없습니다.');
      return;
    }
    setNavNote('');
    const result = await openExternalNavigation(
      provider,
      {
        name: target.name,
        latitude: target.latitude,
        longitude: target.longitude,
        address: target.address,
      },
      externalOpener,
    );
    if (!result.ok) {
      setNavNote('외부 지도 앱을 열지 못했습니다. 주소를 복사해 검색해 주세요.');
    }
  };

  const focusedDistanceKm =
    focusedPlace &&
    anchor &&
    typeof focusedPlace.latitude === 'number' &&
    typeof focusedPlace.longitude === 'number'
      ? haversineKm(anchor.latitude, anchor.longitude, focusedPlace.latitude, focusedPlace.longitude)
      : undefined;

  const focusedNavLinks =
    focusedPlace && typeof focusedPlace.latitude === 'number' && typeof focusedPlace.longitude === 'number'
      ? buildExternalMapLinks({
          name: focusedPlace.name,
          latitude: focusedPlace.latitude,
          longitude: focusedPlace.longitude,
          address: focusedPlace.address,
        })
      : [];

  const viewportHeight = expanded ? 480 : 360;

  return (
    <View style={styles.wrapper}>
      <View
        style={[styles.map, {height: viewportHeight}]}
        {...pan.panHandlers}
        onLayout={event => setLayout(event.nativeEvent.layout)}
        accessibilityLabel="공개 지역 지도"
      >
        <View style={[styles.tileLayer, pinchScale !== 1 && {transform: [{scale: pinchScale}]}]}>
          {tiles}
        </View>

        {anchorPoint && layout.width > 0 && layout.height > 0 && (() => {
          const dx = wrap(anchorPoint.x * world - center.x * world + world / 2, world) - world / 2;
          const x = layout.width / 2 + dx;
          const y = anchorPoint.y * world - top;
          if (x < -16 || x > layout.width + 16 || y < -16 || y > layout.height + 16) return null;
          return (
            <View pointerEvents="none" style={[styles.anchorPin, {left: x - 14, top: y - 14}]}>
              <Text style={styles.anchorPinText}>{anchor?.kind === 'here' ? '내 위치' : '숙소'}</Text>
            </View>
          );
        })()}

        {markers.map(marker => {
          const dx = wrap(marker.x * world - center.x * world + world / 2, world) - world / 2;
          const x = layout.width / 2 + dx;
          const y = marker.y * world - top;
          if (x < -20 || x > layout.width + 20 || y < -20 || y > layout.height + 20) return null;
          const visual = classifyPlace(marker.place);
          const taxFree = isPlaceTaxFree(marker.place, taxFreeBranches);
          const isSelected = focusedPlaceId === marker.place.id;
          return (
            <Pressable
              key={marker.place.id}
              testID={`map-pin-${marker.place.id}`}
              style={[
                styles.markerPill,
                {
                  left: Math.max(4, Math.min(Math.max(4, layout.width - 130), x - 48)),
                  top: Math.max(4, Math.min(Math.max(4, layout.height - 34), y - 16)),
                  backgroundColor: isSelected ? visual.border : visual.bg,
                  borderColor: visual.border,
                },
                isSelected && styles.markerPillSelected,
              ]}
              accessibilityRole="button"
              accessibilityLabel={marker.place.name}
              accessibilityState={{selected: isSelected, disabled}}
              disabled={disabled}
              onPress={() => handlePinPress(marker.place)}
            >
              <Text style={[styles.markerBadge, isSelected ? styles.markerTextSelected : badgeColorStyles[visual.category]]}>
                {visual.badge}
              </Text>
              <Text
                numberOfLines={1}
                style={[styles.markerLabel, isSelected ? styles.markerTextSelected : labelColorStyles[visual.category]]}
              >
                {truncatePinLabel(marker.place.name, 12)}
              </Text>
              {taxFree && (
                <View style={styles.taxFreeTag}>
                  <Text style={styles.taxFreeTagText}>면세</Text>
                </View>
              )}
            </Pressable>
          );
        })}

        <View pointerEvents="none" style={styles.zoomBadge}>
          <Text style={styles.zoomBadgeText}>{`Z${zoom}`}</Text>
        </View>
        <View pointerEvents="none" style={styles.scale}>
          <Text style={styles.scaleText}>{scale >= 1000 ? `${Math.round(scale / 1000)} km` : `${scale} m`}</Text>
        </View>
      </View>

      <View style={styles.row}>
        <Pressable
          style={[styles.control, zoom <= info.minZoom && styles.controlDisabled]}
          accessibilityRole="button"
          accessibilityLabel="지도 축소"
          disabled={zoom <= info.minZoom}
          onPress={() => setZoom(current => clampZoom(current - 1))}
        >
          <Text style={styles.controlText}>−</Text>
        </Pressable>
        <Pressable
          style={[styles.control, zoom >= info.maxZoom && styles.controlDisabled]}
          accessibilityRole="button"
          accessibilityLabel="지도 확대"
          disabled={zoom >= info.maxZoom}
          onPress={() => setZoom(current => clampZoom(current + 1))}
        >
          <Text style={styles.controlText}>+</Text>
        </Pressable>
        <Pressable
          style={styles.control}
          accessibilityRole="button"
          accessibilityLabel={anchorPoint ? (anchor?.kind === 'here' ? '내 위치로 지도 이동' : '내 숙소로') : '검색 위치로'}
          onPress={() => setCenter(anchorPoint ?? {x: first.x, y: first.y})}
        >
          <Text style={styles.controlText}>{anchorPoint ? (anchor?.kind === 'here' ? '내 위치' : '내 숙소') : '검색 위치로'}</Text>
        </Pressable>
        <Pressable
          style={styles.control}
          accessibilityRole="button"
          accessibilityLabel={expanded ? '기본 크기' : '넓게 보기'}
          onPress={() => setExpanded(prev => !prev)}
        >
          <Text style={styles.controlText}>{expanded ? '기본 크기' : '넓게 보기'}</Text>
        </Pressable>
        <Pressable
          style={styles.control}
          accessibilityRole="button"
          accessibilityLabel="목록 보기"
          onPress={fallback}
        >
          <Text style={styles.controlText}>목록 보기</Text>
        </Pressable>
      </View>

      {focusedPlace && (
        <View style={styles.quickCard} testID="travel-map-selected-card">
          <View style={styles.quickHeader}>
            <Text style={styles.quickTitle}>{focusedPlace.name}</Text>
            <View style={styles.quickBadges}>
              <View style={styles.categoryChip}>
                <Text style={styles.categoryChipText}>{classifyPlace(focusedPlace).badge}</Text>
              </View>
              {isPlaceTaxFree(focusedPlace, taxFreeBranches) && (
                <View style={styles.taxFreeChip}>
                  <Text style={styles.taxFreeChipText}>즉시 면세 · Tax-Free</Text>
                </View>
              )}
            </View>
          </View>
          <Text style={styles.quickAddress}>{focusedPlace.address}</Text>
          {focusedDistanceKm !== undefined && (
            <Text style={styles.quickMeta}>
              {`${anchor?.label ?? '기준 위치'}에서 ${formatDistanceKm(focusedDistanceKm)}`}
            </Text>
          )}
          <View style={styles.quickActions}>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="상세·예약 보기"
              disabled={disabled}
              onPress={() => select(focusedPlace)}
              style={styles.primaryCta}
            >
              <Text style={styles.primaryCtaText}>상세·예약 보기</Text>
            </Pressable>
            {focusedPlace.branchRef && onOpenStore && (
              <Pressable
                accessibilityRole="button"
                accessibilityLabel="매장 열기"
                disabled={disabled}
                onPress={() => onOpenStore(focusedPlace.branchRef!)}
                style={styles.secondaryCta}
              >
                <Text style={styles.secondaryCtaText}>매장 열기</Text>
              </Pressable>
            )}
          </View>
          {focusedNavLinks.length > 0 && (
            <View style={styles.navRow} testID="travel-map-external-nav">
              {focusedNavLinks.map(link => (
                <Pressable
                  key={link.provider}
                  accessibilityRole="button"
                  accessibilityLabel={link.label}
                  onPress={() => {
                    handleExternalNav(link.provider, focusedPlace).catch(() => {});
                  }}
                  style={styles.navChip}
                >
                  <Text style={styles.navChipText}>{link.label}</Text>
                </Pressable>
              ))}
            </View>
          )}
          {!!navNote && (
            <Text accessibilityRole="alert" style={styles.navNote}>
              {navNote}
            </Text>
          )}
        </View>
      )}

      {nearbyRows.length > 0 && (
        <View style={styles.nearbyBox} testID="travel-map-nearby">
          <Text style={styles.nearbyHeading}>
            {anchor?.label ? `${anchor.label} 기준 가까운 관광지` : '기준 위치에서 가까운 관광지'}
          </Text>
          {nearbyRows.map(item => (
            <Pressable
              key={item.place.id}
              accessibilityRole="button"
              accessibilityLabel={`${item.place.name} ${formatDistanceKm(item.distanceKm)}`}
              disabled={disabled}
              onPress={() => handlePinPress(item.place)}
              style={styles.nearbyRow}
            >
              <Text style={styles.nearbyName}>{item.place.name}</Text>
              <Text style={styles.nearbyMeta}>
                {[
                  formatDistanceKm(item.distanceKm),
                  item.walkMinutes !== undefined ? `도보 ${item.walkMinutes}분` : '',
                  item.transitMinutes !== undefined ? `대중교통 ${item.transitMinutes}분` : '',
                  item.krwcReady ? 'KRWC 선결제' : '',
                  item.taxFree ? '즉시 면세' : '',
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </Text>
            </Pressable>
          ))}
        </View>
      )}

      <Text style={styles.attribution} testID="travel-map-attribution">
        {info.attribution}
      </Text>
    </View>
  );
}

const styles = StyleSheet.create({
  wrapper: {gap: 6},
  map: {
    height: 360,
    borderColor: '#9fb0a8',
    borderWidth: 1,
    borderRadius: 12,
    overflow: 'hidden',
    backgroundColor: '#eef3ef',
  },
  tileLayer: {position: 'absolute', left: 0, right: 0, top: 0, bottom: 0},
  tile: {position: 'absolute', width: tileSize, height: tileSize},
  tilePlaceholder: {
    backgroundColor: '#f4f1ea',
    borderWidth: 0.5,
    borderColor: '#cbd5e1',
    overflow: 'hidden',
  },
  tileGridH: {
    position: 'absolute',
    left: 0,
    right: 0,
    top: tileSize / 2,
    height: 1,
    backgroundColor: '#e2ddd3',
  },
  tileGridV: {
    position: 'absolute',
    top: 0,
    bottom: 0,
    left: tileSize / 2,
    width: 1,
    backgroundColor: '#e2ddd3',
  },
  anchorPin: {
    position: 'absolute',
    paddingHorizontal: 6,
    paddingVertical: 3,
    borderRadius: 10,
    backgroundColor: '#0f172a',
    borderWidth: 1.5,
    borderColor: '#ffffff',
  },
  anchorPinText: {fontSize: 10, fontWeight: '800', color: '#ffffff'},
  markerPill: {
    position: 'absolute',
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    paddingHorizontal: 8,
    paddingVertical: 4,
    borderRadius: 16,
    borderWidth: 1.5,
    maxWidth: 168,
    elevation: 2,
  },
  markerPillSelected: {
    borderWidth: 2,
    elevation: 4,
  },
  markerBadge: {fontSize: 10, fontWeight: '800'},
  markerLabel: {fontSize: 11, fontWeight: '700', flexShrink: 1},
  markerTextSelected: {color: '#ffffff'},
  taxFreeTag: {
    backgroundColor: '#047857',
    borderRadius: 6,
    paddingHorizontal: 4,
    paddingVertical: 1,
  },
  taxFreeTagText: {fontSize: 9, fontWeight: '800', color: '#ffffff'},
  zoomBadge: {
    position: 'absolute',
    left: 10,
    bottom: 8,
    paddingHorizontal: 8,
    paddingVertical: 3,
    borderRadius: 6,
    backgroundColor: 'rgba(255, 253, 248, 0.92)',
  },
  zoomBadgeText: {fontSize: 11, fontWeight: '700', color: '#182d25'},
  scale: {
    position: 'absolute',
    right: 10,
    bottom: 8,
    width: 64,
    borderBottomWidth: 2,
    borderBottomColor: '#182d25',
    alignItems: 'center',
    backgroundColor: 'rgba(255, 253, 248, 0.92)',
    paddingVertical: 2,
    borderRadius: 4,
  },
  scaleText: {fontSize: 11, fontWeight: '600', color: '#182d25'},
  row: {flexDirection: 'row', flexWrap: 'wrap', gap: 6},
  control: {
    backgroundColor: '#e5ede9',
    paddingHorizontal: 12,
    paddingVertical: 10,
    borderRadius: 8,
  },
  controlDisabled: {opacity: 0.45},
  controlText: {fontSize: 13, fontWeight: '700', color: '#182d25'},
  quickCard: {
    backgroundColor: '#fffefa',
    borderRadius: 12,
    borderWidth: 1,
    borderColor: '#cfe0d6',
    padding: 12,
    gap: 8,
  },
  quickHeader: {flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap'},
  quickTitle: {fontSize: 16, fontWeight: '800', color: '#182d25', flexShrink: 1},
  quickBadges: {flexDirection: 'row', gap: 6, alignItems: 'center'},
  categoryChip: {backgroundColor: '#e5ede9', borderRadius: 10, paddingHorizontal: 8, paddingVertical: 3},
  categoryChipText: {fontSize: 11, fontWeight: '700', color: '#174b38'},
  taxFreeChip: {backgroundColor: '#fef3c7', borderRadius: 10, paddingHorizontal: 8, paddingVertical: 3},
  taxFreeChipText: {fontSize: 11, fontWeight: '800', color: '#92400e'},
  quickAddress: {fontSize: 13, color: '#4f655a'},
  quickMeta: {fontSize: 12, fontWeight: '600', color: '#174b38'},
  quickActions: {flexDirection: 'row', gap: 8, flexWrap: 'wrap'},
  primaryCta: {
    backgroundColor: '#174b38',
    borderRadius: 8,
    paddingHorizontal: 14,
    paddingVertical: 9,
  },
  primaryCtaText: {fontSize: 13, fontWeight: '800', color: '#ffffff'},
  secondaryCta: {
    backgroundColor: '#e5ede9',
    borderRadius: 8,
    paddingHorizontal: 14,
    paddingVertical: 9,
  },
  secondaryCtaText: {fontSize: 13, fontWeight: '700', color: '#174b38'},
  navRow: {flexDirection: 'row', gap: 6, flexWrap: 'wrap'},
  navChip: {
    borderWidth: 1,
    borderColor: '#9fb0a8',
    borderRadius: 16,
    paddingHorizontal: 10,
    paddingVertical: 6,
    backgroundColor: '#f6faf7',
  },
  navChipText: {fontSize: 12, fontWeight: '700', color: '#182d25'},
  navNote: {fontSize: 12, color: '#b91c1c'},
  emptyBox: {gap: 8, paddingVertical: 8},
  emptyText: {fontSize: 14, color: '#4f655a'},
  nearbyBox: {
    backgroundColor: '#f1f6f3',
    borderRadius: 10,
    padding: 10,
    gap: 6,
    borderWidth: 1,
    borderColor: '#cfe0d6',
  },
  nearbyHeading: {fontSize: 13, fontWeight: '700', color: '#174b38'},
  nearbyRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    paddingVertical: 6,
    borderTopWidth: 1,
    borderTopColor: '#dce6df',
    gap: 8,
  },
  nearbyName: {fontSize: 14, fontWeight: '700', color: '#182d25', flexShrink: 1},
  nearbyMeta: {fontSize: 12, fontWeight: '600', color: '#4f655a'},
  attribution: {fontSize: 11, color: '#5c6f65', marginTop: 2},
});

const badgeColorStyles = StyleSheet.create<Record<PinCategory, {color: string}>>({
  cafe: {color: '#c2410c'},
  food: {color: '#b45309'},
  shop: {color: '#4338ca'},
  culture: {color: '#15803d'},
  stay: {color: '#475569'},
});

const labelColorStyles = StyleSheet.create<Record<PinCategory, {color: string}>>({
  cafe: {color: '#7c2d12'},
  food: {color: '#78350f'},
  shop: {color: '#312e81'},
  culture: {color: '#14532d'},
  stay: {color: '#1e293b'},
});
