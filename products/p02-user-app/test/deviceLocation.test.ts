import {locationAnswer, editionOf, validConsents, withConsent, missingConsents, type Consent} from '../src/legal/consent';
import {readDeviceLocation, type LocationDeps} from '../src/travel/deviceLocation';
import type {Notice} from '../src/legal/notices';

const agreed = (): Consent[] => withConsent([], 'location', true, 1_700_000_000_000);
const good = JSON.stringify({latitude: 37.57, longitude: 126.98, accuracyMeters: 120, at: 1_700_000_000_000});
const deps = (over: {json?: string; reject?: string; granted?: boolean} = {}): LocationDeps & {calls: string[]} => {
  const calls: string[] = [];
  return {
    calls,
    permissions: {request: async () => { calls.push('permission'); return over.granted ?? true; }},
    module: {getCurrentPosition: async (ms: number) => {
      calls.push(`read:${ms}`);
      if (over.reject) throw Object.assign(new Error('native'), {code: over.reject});
      return over.json ?? good;
    }},
  };
};

describe('readDeviceLocation', () => {
  test('does nothing without an agreement in the present edition', async () => {
    for (const given of [undefined, [], withConsent([], 'location', false, 1_700_000_000_000)]) {
      const d = deps();
      expect(await readDeviceLocation(given, d)).toEqual({ok: false, reason: 'no-consent'});
      expect(d.calls).toEqual([]);
    }
  });
  test('stops when the phone permission is denied and never calls the module', async () => {
    const d = deps({granted: false});
    expect(await readDeviceLocation(agreed(), d)).toEqual({ok: false, reason: 'permission-denied'});
    expect(d.calls).toEqual(['permission']);
  });
  test('reports an absent native module as unavailable', async () => {
    expect(await readDeviceLocation(agreed(), {module: null, permissions: {request: async () => true}})).toEqual({ok: false, reason: 'unavailable'});
  });
  test.each([
    ['not json', 'nope'],
    ['latitude out of range', JSON.stringify({latitude: 91, longitude: 0, accuracyMeters: 1, at: 1})],
    ['longitude out of range', JSON.stringify({latitude: 0, longitude: -181, accuracyMeters: 1, at: 1})],
    ['non-finite latitude', '{"latitude":"x","longitude":0,"accuracyMeters":1,"at":1}'],
    ['missing field', JSON.stringify({latitude: 1, longitude: 2})],
    ['negative accuracy', JSON.stringify({latitude: 1, longitude: 2, accuracyMeters: -1, at: 1})],
  ])('refuses an invalid result: %s', async (_name, json) => {
    expect(await readDeviceLocation(agreed(), deps({json}))).toEqual({ok: false, reason: 'invalid'});
  });
  test.each([
    ['TIMEOUT', 'timeout'], ['PERMISSION_DENIED', 'permission-denied'], ['UNAVAILABLE', 'unavailable'], ['SOMETHING', 'unavailable'],
  ])('maps native code %s to %s', async (code, reason) => {
    expect(await readDeviceLocation(agreed(), deps({reject: code}))).toEqual({ok: false, reason});
  });
  test('returns the position with a bounded timeout', async () => {
    const d = deps();
    expect(await readDeviceLocation(agreed(), d)).toEqual({ok: true, latitude: 37.57, longitude: 126.98, accuracyMeters: 120, at: 1_700_000_000_000});
    expect(d.calls).toEqual(['permission', 'read:10000']);
  });
  test('gives up when the module never answers', async () => {
    jest.useFakeTimers();
    try {
      const hang: LocationDeps = {permissions: {request: async () => true}, module: {getCurrentPosition: () => new Promise<string>(() => {})}, timeoutMs: 500};
      const pending = readDeviceLocation(agreed(), hang);
      await jest.advanceTimersByTimeAsync(2_000);
      expect(await pending).toEqual({ok: false, reason: 'timeout'});
    } finally { jest.useRealTimers(); }
  });
});

describe('location consent edition', () => {
  const doc = (edition: string): Notice[] => [{id: 'location', language: 'ko', title: 't', edition, status: 'draft', effective: null, sections: []}];
  test('is optional, valid with declined, and not required', () => {
    expect(validConsents([{id: 'location', edition: 'a', at: 1, declined: true}])).toBe(true);
    expect(validConsents([{id: 'terms', edition: 'a', at: 1, declined: true}])).toBe(false);
    expect(missingConsents([])).not.toContain('location');
  });
  test('takes its edition from the location notice', () => {
    expect(editionOf('location', doc('draft-9'))).toBe('draft-9');
  });
  test('records agree and decline and asks again only when the edition changes', () => {
    const yes = withConsent([], 'location', true, 5, doc('e1'));
    const no = withConsent([], 'location', false, 5, doc('e1'));
    expect(locationAnswer(yes, doc('e1'))).toBe('agreed');
    expect(locationAnswer(no, doc('e1'))).toBe('declined');
    expect(locationAnswer(undefined, doc('e1'))).toBeUndefined();
    expect(locationAnswer(yes, doc('e2'))).toBeUndefined();
    expect(locationAnswer(no, doc('e2'))).toBeUndefined();
  });
  test('keeps the other agreements when location is answered', () => {
    const given = withConsent(withConsent([], 'terms', true, 1), 'location', false, 2);
    expect(given.map(item => item.id).sort()).toEqual(['location', 'terms']);
  });
});
