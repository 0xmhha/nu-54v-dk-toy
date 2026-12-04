import {locationAnswer} from '../src/legal/consent';
import {loadLocationConsents, saveLocationAnswer} from '../src/travel/locationConsent';

let mockStored = '';
jest.mock('../src/specs/NativeOwnerWallet.ts', () => ({__esModule: true, default: {loadProfile: async () => mockStored,
  compareAndSaveProfile: async (expected: string, next: string) => { if (expected !== mockStored) return false; mockStored = next; return true; }}}));

beforeEach(() => { mockStored = ''; });

test('keeps the location answer in the profile with the other agreements untouched', async () => {
  expect(await loadLocationConsents()).toEqual([]);
  await saveLocationAnswer(false, 1_700_000_000_000);
  expect(locationAnswer(await loadLocationConsents())).toBe('declined');
  await saveLocationAnswer(true, 1_700_000_000_001);
  const kept = await loadLocationConsents();
  expect(locationAnswer(kept)).toBe('agreed');
  expect(kept.filter(item => item.id === 'location')).toHaveLength(1);
});
