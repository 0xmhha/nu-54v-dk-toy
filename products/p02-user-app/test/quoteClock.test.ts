import {bigToBytes, quoteV2Layout as q} from '@nu54/protocol';
import {longestQuoteWait, quoteTimes, quoteWaitLimit, waitForIssue} from '../src/merchant/quoteClock';
import {now, quote, quoteFor} from './fixtures/order';

// A store's server signs a quote with its own clock. A phone a few seconds behind waits for its own clock to reach
// the issue time; it never tells the verifier another time than the one it reads.

const issuedIn = (seconds: number, lifetime = 110) => quoteFor(undefined, words => {
  words.set(bigToBytes(BigInt(now + seconds), 32), q.issuedAtOffset);
  words.set(bigToBytes(BigInt(now + seconds + lifetime), 32), q.expiresAtOffset);
});
const outcome = async (wait: ReturnType<typeof waitForIssue>) => {
  let seen: string | undefined;
  wait.done.then(value => { seen = value; }, () => {});
  await jest.advanceTimersByTimeAsync(0);
  return () => seen;
};

beforeEach(() => { jest.useFakeTimers({now: now * 1000}); });
afterEach(() => { jest.useRealTimers(); });

test('the issue time and the end are read from the signed quote itself', () => {
  expect(quoteTimes(issuedIn(4))).toEqual({issuedAt: now + 4, expiresAt: now + 114});
  // What does not read as a quote, or names another end than its signed bytes, has no times: the verifier refuses it.
  expect(quoteTimes({...quote, signedQuote: 'zz'})).toBeUndefined();
  expect(quoteTimes({...quote, signedQuote: quote.signedQuote.slice(2)})).toBeUndefined();
  expect(quoteTimes({...quote, expiresAt: quote.expiresAt + 1})).toBeUndefined();
});

test('the phone waits at most ten seconds, and less for a quote that lives a short time', () => {
  expect(longestQuoteWait).toBe(10);
  expect(quoteWaitLimit({issuedAt: now, expiresAt: now + 122})).toBe(10);
  expect(quoteWaitLimit({issuedAt: now, expiresAt: now + 40})).toBe(10);
  expect(quoteWaitLimit({issuedAt: now, expiresAt: now + 20})).toBe(5);
  expect(quoteWaitLimit({issuedAt: now, expiresAt: now + 3})).toBe(0);
});

test('a quote issued at or before the phone clock is ready at once', async () => {
  for (const seconds of [0, -2, -100]) {
    const seen = await outcome(waitForIssue(issuedIn(seconds)));
    expect(seen()).toBe('ready');
  }
  expect(jest.getTimerCount()).toBe(0);
});

test('a quote issued four seconds ahead is ready when the phone clock reaches its issue time, not before', async () => {
  const seen = await outcome(waitForIssue(issuedIn(4)));
  await jest.advanceTimersByTimeAsync(3900);
  expect(seen()).toBeUndefined();
  await jest.advanceTimersByTimeAsync(100);
  expect(seen()).toBe('ready');
  expect(Date.now()).toBe((now + 4) * 1000);
  expect(jest.getTimerCount()).toBe(0);
});

test('the bound itself is waited for; one second more is not', async () => {
  const atBound = await outcome(waitForIssue(issuedIn(10)));
  expect(atBound()).toBeUndefined();
  await jest.advanceTimersByTimeAsync(10_000);
  expect(atBound()).toBe('ready');
  jest.setSystemTime(now * 1000);
  const beyond = await outcome(waitForIssue(issuedIn(11)));
  expect(beyond()).toBe('ahead');
  expect(jest.getTimerCount()).toBe(0);
});

test('a short quote is not used up by waiting for it', async () => {
  const seen = await outcome(waitForIssue(issuedIn(4, 8)));
  expect(seen()).toBe('ahead');
});

test('leaving ends the wait at once and leaves no timer behind', async () => {
  const wait = waitForIssue(issuedIn(4));
  const seen = await outcome(wait);
  await jest.advanceTimersByTimeAsync(1500);
  wait.leave();
  await jest.advanceTimersByTimeAsync(0);
  expect(seen()).toBe('left');
  expect(jest.getTimerCount()).toBe(0);
  await jest.advanceTimersByTimeAsync(10_000);
  expect(seen()).toBe('left');
});

test('a clock set right during the wait ends it, and one set back does not let it run on', async () => {
  const corrected = await outcome(waitForIssue(issuedIn(8)));
  jest.setSystemTime((now + 9) * 1000);
  await jest.advanceTimersByTimeAsync(1000);
  expect(corrected()).toBe('ready');
  jest.setSystemTime(now * 1000);
  const setBack = await outcome(waitForIssue(issuedIn(8)));
  await jest.advanceTimersByTimeAsync(2000);
  jest.setSystemTime((now - 600) * 1000);
  await jest.advanceTimersByTimeAsync(1000);
  expect(setBack()).toBe('ahead');
  expect(jest.getTimerCount()).toBe(0);
});

test('what does not read as a quote is not waited for', async () => {
  const seen = await outcome(waitForIssue({...quote, signedQuote: 'zz'}));
  expect(seen()).toBe('ready');
});
