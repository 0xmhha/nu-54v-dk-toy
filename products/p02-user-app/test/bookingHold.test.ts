import {readHold} from '../src/travel/bookingHold.ts';

const branch = 'd6d10219-1c27-492c-9bdf-ec14d7d092bd';
const requestRef = '92902f3f-51a6-4358-96b5-7f49478d86ae';
const checkpoint = (extra: object) => JSON.stringify({place: 'dining', startsAt: '2026-12-01T12:00:00Z', ...extra,
  intent: {branch, slot: branch, requestKey: requestRef, partySize: 2, termsVersion: 1,
    asset: '0x' + 'a'.repeat(40), deposit: '1', balance: '2'}});

test.each([
  [{}, 'hold'],
  [{mode: 'hold'}, 'hold'],
  [{mode: 'reserve'}, 'reserve'],
])('readHold reads mode %j as %s', (extra, mode) => {
  expect(readHold(checkpoint(extra), branch)?.mode).toBe(mode);
});

test.each([[{mode: 'pay'}], [{mode: 1}], [{mode: null}], [{mode: ''}]])('readHold rejects mode %j', extra => {
  expect(() => readHold(checkpoint(extra), branch)).toThrow('Invalid booking recovery data');
});
