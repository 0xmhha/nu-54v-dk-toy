import {Text} from 'react-native';
import Renderer from 'react-test-renderer';
import {withConsent, type Consent} from '../src/legal/consent';
import {TravelHome} from '../src/travel/TravelHome.tsx';
import {TravelMap} from '../src/travel/TravelMap.tsx';
import type {TravelV3Client} from '../src/travel/travelV3Client.ts';

jest.mock('../src/travel/publicDeployment.ts', () => ({approvedTravelOrigin: 'https://places.example'}));

jest.mock('../src/specs/NativeRenterBle.ts', () => ({__esModule: true, default: {loadDevices: async () => ''}}));

let mockConsents: Consent[] = [];
const mockSave = jest.fn();
const mockRead = jest.fn();
jest.mock('../src/travel/locationConsent.ts', () => ({
  locationConsentAvailable: () => true,
  loadLocationConsents: async () => mockConsents,
  saveLocationAnswer: async (agreed: boolean) => {
    const {withConsent: keep} = jest.requireActual('../src/legal/consent');
    mockSave(agreed);
    mockConsents = keep(mockConsents, 'location', agreed, 1_700_000_000_000);
    return mockConsents;
  },
}));
jest.mock('../src/travel/deviceLocation.ts', () => ({
  locationSupported: () => true,
  readDeviceLocation: (...args: unknown[]) => mockRead(...args),
}));

const park = {id: 'park', name: '서울공원', region: 'seoul', address: '서울 어딘가', source: '시험', updatedAt: '2026-12-03T00:00:00Z',
  latitude: 37.57, longitude: 126.98, category: 'attraction' as const};
const palace = {...park, id: 'palace', name: '경복궁', latitude: 37.579, longitude: 126.977};
const here = {ok: true as const, latitude: 37.5701, longitude: 126.9801, accuracyMeters: 300, at: 1_700_000_000_000};
const nearbyReply = (items: {place: typeof park; distanceKm: number}[]) => ({catalogVersion: 1, anchorSource: 'explicit', count: items.length, places: items});

const nearbyPlaces = jest.fn();
const client = {nearbyPlaces, getConsents: async () => []} as unknown as TravelV3Client;

const label = (app: Renderer.ReactTestRenderer, text: string) =>
  app.root.findAll(node => node.props.accessibilityLabel === text && typeof node.props.onPress === 'function');
const everything = (app: Renderer.ReactTestRenderer) => app.root.findAllByType(Text).map(node => [node.props.children].flat(9).filter(part => typeof part === 'string').join('')).join('\n');
const press = async (app: Renderer.ReactTestRenderer, text: string) => {
  const found = label(app, text)[0];
  expect([text, !!found]).toEqual([text, true]);
  await Renderer.act(async () => { found.props.onPress(); });
};
const settle = () => Renderer.act(async () => { for (let i = 0; i < 20; i++) await Promise.resolve(); });

let app: Renderer.ReactTestRenderer | undefined;
async function enter() {
  await Renderer.act(async () => { app = Renderer.create(<TravelHome back={() => {}} permission={async () => false} v3Client={client} />); });
  await settle();
  return app!;
}

beforeEach(() => {
  mockConsents = [];
  mockSave.mockReset(); mockRead.mockReset(); nearbyPlaces.mockReset();
  jest.spyOn(globalThis, 'fetch').mockImplementation(async input => {
    const url = String(input);
    if (url.endsWith('/v1/region-options')) return {ok: true, url, json: async () => [{code: 'seoul', name: '서울'}]} as Response;
    if (url.endsWith('/v1/map')) return {ok: true, url, json: async () => ({minZoom: 6, maxZoom: 18, attribution: '© 시험 지도'})} as Response;
    return {ok: true, url, json: async () => ({environment: 'synthetic', places: [park]})} as Response;
  });
});
afterEach(async () => { await Renderer.act(async () => app?.unmount()); app = undefined; jest.restoreAllMocks(); });

test('asks before the first read, reads nothing while asking, and keeps the region list', async () => {
  const screen = await enter();
  expect(label(screen, '동의').length).toBe(1);
  expect(label(screen, '동의 안 함').length).toBe(1);
  expect(label(screen, '위치 안내 읽기').length).toBe(1);
  expect(label(screen, '서울').length).toBe(1);
  expect(mockRead).not.toHaveBeenCalled();
  expect(nearbyPlaces).not.toHaveBeenCalled();
});

test('declining keeps the region flow, is remembered, and the button can still opt in', async () => {
  const screen = await enter();
  await press(screen, '동의 안 함');
  await settle();
  expect(mockSave).toHaveBeenCalledWith(false);
  expect(label(screen, '동의').length).toBe(0);
  expect(label(screen, '서울').length).toBe(1);
  expect(mockRead).not.toHaveBeenCalled();
  await Renderer.act(async () => screen.unmount());
  const again = await enter();
  expect(label(again, '동의').length).toBe(0);
  expect(mockRead).not.toHaveBeenCalled();
  mockRead.mockResolvedValue(here);
  nearbyPlaces.mockResolvedValue(nearbyReply([{place: park, distanceKm: 0.1}]));
  await press(again, '내 위치로');
  expect(label(again, '동의').length).toBe(1);
});

test('asks again when the notice edition changed since the answer', async () => {
  mockConsents = [{id: 'location', edition: 'an-older-edition', at: 1, declined: true}];
  const screen = await enter();
  expect(label(screen, '동의').length).toBe(1);
});

test('agreeing reads the location, anchors the map on it and lists nearby places including attractions', async () => {
  mockRead.mockResolvedValue(here);
  nearbyPlaces.mockResolvedValue(nearbyReply([{place: park, distanceKm: 0.1}, {place: palace, distanceKm: 1.2}]));
  const screen = await enter();
  await press(screen, '동의');
  await settle();
  expect(mockSave).toHaveBeenCalledWith(true);
  expect(mockRead).toHaveBeenCalledTimes(1);
  const request = nearbyPlaces.mock.calls[0][0];
  expect([request.latitude, request.longitude]).toEqual([here.latitude, here.longitude]);
  expect(request.radiusKm).toBeGreaterThan(0);
  const map = screen.root.findByType(TravelMap);
  expect(map.props.anchor).toMatchObject({latitude: here.latitude, longitude: here.longitude, label: '내 위치'});
  expect(map.props.places.map((item: {id: string}) => item.id)).toEqual(['park', 'palace']);
  expect(label(screen, '경복궁').length).toBeGreaterThan(0);
  expect(label(screen, '서울').length).toBe(1);
  await press(screen, '경복궁');
  expect(screen.root.findAll(node => node.props.testID === 'travel-place-section').length).toBeGreaterThan(0);
});

test('an agreed owner is read on entering without being asked again, and 내 위치로 reads again', async () => {
  mockConsents = withConsent([], 'location', true, 1);
  mockRead.mockResolvedValue(here);
  nearbyPlaces.mockResolvedValue(nearbyReply([{place: park, distanceKm: 0.1}]));
  const screen = await enter();
  expect(label(screen, '동의').length).toBe(0);
  expect(mockRead).toHaveBeenCalledTimes(1);
  await press(screen, '내 위치로');
  await settle();
  expect(mockRead).toHaveBeenCalledTimes(2);
  expect(nearbyPlaces).toHaveBeenCalledTimes(2);
});

test.each([
  ['nothing is returned', []],
  ['only far places are returned', [{place: palace, distanceKm: 8_500}]],
])('far from every published place: %s, so it says so and keeps the region list', async (_name, items) => {
  mockConsents = withConsent([], 'location', true, 1);
  mockRead.mockResolvedValue({...here, latitude: 37.4, longitude: -122.1});
  nearbyPlaces.mockResolvedValue(nearbyReply(items));
  const screen = await enter();
  expect(everything(screen)).toContain('가까운 공개 여행지가 없습니다');
  expect(screen.root.findAllByType(TravelMap).length).toBe(0);
  expect(label(screen, '서울').length).toBe(1);
});

test.each([
  ['permission-denied', '위치 권한'],
  ['timeout', '오래 걸'],
  ['unavailable', '현재 위치를 확인하지 못했습니다'],
])('a failed read (%s) shows a message and the region list', async (reason, words) => {
  mockConsents = withConsent([], 'location', true, 1);
  mockRead.mockResolvedValue({ok: false, reason});
  const screen = await enter();
  expect(everything(screen)).toContain(words);
  expect(nearbyPlaces).not.toHaveBeenCalled();
  expect(label(screen, '서울').length).toBe(1);
});

test('a failing nearby request is reported and does not blank the screen', async () => {
  mockConsents = withConsent([], 'location', true, 1);
  mockRead.mockResolvedValue(here);
  nearbyPlaces.mockRejectedValue(new Error('down'));
  const screen = await enter();
  expect(everything(screen)).toContain('가까운 여행지를 불러오지 못했습니다');
  expect(label(screen, '서울').length).toBe(1);
});
