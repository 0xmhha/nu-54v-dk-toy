import {bytesToBig, hexToBytes, quoteV2Layout, type CommerceQuote} from '@nu54/protocol';

// A store's server signs a quote with its own clock, and the verifier refuses a quote whose issue time is later than
// the time it is given (verifyQuote; the board and the contract do the same). A phone whose clock is a little behind
// the server's would therefore refuse a quote it has just been handed. The verifier is not given another time for
// that. The phone waits until its own clock reaches the issue time and verifies then, with the time it reads.
//
// The times are read from the quote before it is verified, so they decide only how long to wait and what to say,
// never whether the quote is taken: after the wait the quote goes through the same checks as any other.

/**
 * The longest wait, in seconds. A phone that keeps its time from the network can still be some seconds off, and it
 * is not told to change its settings for that; ten seconds is beyond that range. A longer wait would hide a clock
 * that is wrong: the time left to pay is counted by the same clock, and what it shows is too long by as much as the
 * clock is behind, while the board and the contract end the quote by the true time.
 */
export const longestQuoteWait = 10;

type QuoteTimes = {issuedAt: number; expiresAt: number};

/**
 * When the signed quote says it was issued and ends. Undefined when the quote does not read as one, or names another
 * end than its signed bytes; the verifier refuses such a quote, and nothing is waited for.
 */
export function quoteTimes(quote: Pick<CommerceQuote, 'signedQuote' | 'expiresAt'>): QuoteTimes | undefined {
  const size = quoteV2Layout.unsignedSize + quoteV2Layout.signatureSize;
  if (typeof quote.signedQuote !== 'string' || quote.signedQuote.length !== size * 2 || !/^[0-9a-f]+$/.test(quote.signedQuote)) return undefined;
  const bytes = hexToBytes(quote.signedQuote);
  const word = (offset: number) => bytesToBig(bytes.subarray(offset, offset + 32));
  const issued = word(quoteV2Layout.issuedAtOffset), expires = word(quoteV2Layout.expiresAtOffset);
  if (issued <= 0n || expires <= issued || expires > BigInt(Number.MAX_SAFE_INTEGER) || expires !== BigInt(quote.expiresAt)) return undefined;
  return {issuedAt: Number(issued), expiresAt: Number(expires)};
}

/**
 * How many seconds the phone waits for this quote at most: ten, and no more than a quarter of the time the quote
 * lives, so that a quote is not used up by waiting for it.
 */
export function quoteWaitLimit(times: QuoteTimes): number {
  return Math.min(longestQuoteWait, Math.floor((times.expiresAt - times.issuedAt) / 4));
}

/**
 * `ready`: the phone's clock has reached the issue time, or the quote has no times to wait for. `ahead`: the issue
 * time is further ahead than the phone waits, so the phone's clock looks wrong. `left`: the wait was ended.
 */
export type QuoteWaitEnd = 'ready' | 'ahead' | 'left';
export type QuoteWait = {
  done: Promise<QuoteWaitEnd>;
  /** Whether there was anything to wait for: false when the end was known at once. */
  waiting: boolean;
  leave: () => void;
};

/**
 * Waits until the phone's clock reaches the quote's issue time. The clock is read again every second at the latest,
 * so a clock that is set right ends the wait, and one that is set back does not let it run past the limit. `leave`
 * ends the wait at once and leaves no timer behind. Nothing else happens here: no request, no board, no state.
 */
export function waitForIssue(quote: Pick<CommerceQuote, 'signedQuote' | 'expiresAt'>, clock: () => number = Date.now): QuoteWait {
  const times = quoteTimes(quote);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let end: (value: QuoteWaitEnd) => void = () => {};
  let over = false;
  const done = new Promise<QuoteWaitEnd>(resolve => {
    end = value => {
      if (over) return;
      over = true;
      if (timer !== undefined) clearTimeout(timer);
      timer = undefined;
      resolve(value);
    };
  });
  const limit = times ? quoteWaitLimit(times) * 1000 : 0;
  let waited = 0;
  const look = () => {
    timer = undefined;
    const gap = times ? times.issuedAt * 1000 - clock() : 0;
    if (gap <= 0) return end('ready');
    if (gap > limit || waited >= limit) return end('ahead');
    const step = Math.min(gap, 1000);
    waited += step;
    timer = setTimeout(look, step);
  };
  look();
  return {done, waiting: !over, leave: () => end('left')};
}
