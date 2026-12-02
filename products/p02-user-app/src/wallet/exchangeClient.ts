// Typed HTTP client & exact integer currency helpers for cross-chain exchange
// (Sepolia USDC <-> StableNet KRWC forward charge & trip-end reverse swap).

import {hexToBytes} from '@nu54/protocol';

export const FAST_PATH_MAX_WON_UNITS = 5_000_000n; // 50,000.00 KRW in 0.01 won units
export const DEFAULT_MIN_WON_UNITS = 100_000n; // 1,000.00 KRW
export const DEFAULT_MAX_WON_UNITS = 100_000_000n; // 1,000,000.00 KRW

export type ForwardSwapState =
  | 'quoted'
  | 'deposited'
  | 'witnessed'
  | 'won_paid'
  | 'completed'
  | 'contested'
  | 'refunded'
  | 'failed';

export type ReverseSwapState =
  | 'quoted'
  | 'won_locked_8283'
  | 'witnessed'
  | 'usdc_redeemed_11155111'
  | 'failed';

export interface ForwardQuoteRequest {
  board: string;
  payer: string;
  /** 1e-6 USDC base units */
  usdcAmount?: string;
  /** Optional desired KRW in 0.01 won units */
  wonAmount?: string;
}

export interface ForwardQuoteWire {
  method: number;
  usdc: string;
  payer: string;
  usdcAmount: string;
  wonChainId: number;
  pool: string;
  won: string;
  board: string;
  wonAmount: string;
  rate: string;
  feeWon: string;
  expiresAt: number;
  payBy: number;
  number: string;
}

export interface ForwardQuoteResponse {
  depositId: string;
  quote: ForwardQuoteWire;
  quoterSig: string;
  chargeDepositAddr: string;
  wonPoolAddr: string;
  usdcAddr: string;
  rate: string;
  expiresAt: number;
}

export interface ForwardSubmitRequest {
  depositId: string;
  authorization: string;
  fast?: boolean;
}

export interface ForwardSubmitResponse {
  depositId: string;
  state: ForwardSwapState;
  usdcAmount: string;
  wonAmount: string;
  rate: string;
  txHash11155111?: string;
  txHash8283?: string;
  errorReason?: string;
}

export interface ExchangeStatusResponse {
  state: ForwardSwapState | ReverseSwapState;
  depositId: string;
  redeemId?: string;
  boardAddr?: string;
  payerAddr?: string;
  beneficiary?: string;
  usdcAmount: string;
  wonAmount: string;
  rate: string;
  txHash11155111?: string;
  txHash8283?: string;
  errorReason?: string;
}

export interface ReverseQuoteRequest {
  originDepositId?: string;
  board: string;
  beneficiary: string;
  /** KRWC amount in 0.01 won units */
  wonAmount: string;
}

export interface ReverseQuoteWire {
  originDepositId: string;
  board: string;
  beneficiary: string;
  wonAmount: string;
  usdcAmount: string;
  rate: string;
  quoteExpiry: number;
  salt: string;
}

export interface ReverseQuoteResponse {
  redeemId: string;
  quote: ReverseQuoteWire;
  quoterSig: string;
  returnVaultAddr: string;
  krwcAddr: string;
  chargeDepositAddr: string;
  wonRedeemAddr: string;
  rate: string;
  expiresAt: number;
}

export interface ReverseSubmitRequest {
  redeemId: string;
  validAfter: number;
  validBefore: number;
  authNonce: string;
  authSig: string;
}

export interface ReverseSubmitResponse {
  redeemId: string;
  txHash8283?: string;
  txHash11155111?: string;
  state: ReverseSwapState;
  usdcAmount: string;
  wonAmount: string;
  errorReason?: string;
}

export class ExchangeError extends Error {
  readonly status: number;
  readonly code: string;
  readonly detail: string;

  constructor(status: number, code: string, detail: string) {
    super(detail || code);
    this.name = 'ExchangeError';
    this.status = status;
    this.code = code;
    this.detail = detail;
  }
}

export type ExchangeFetch = (
  url: string,
  init: {method: 'GET' | 'POST'; headers: Record<string, string>; body?: string},
) => Promise<{ok: boolean; status: number; json(): Promise<unknown>}>;

const hex32Pattern = /^0x[0-9a-f]{64}$/i;
const evmAddressPattern = /^0x[0-9a-f]{40}$/i;

export function isValidEvmAddress(addr: string): boolean {
  return evmAddressPattern.test(addr.trim());
}

export function isValidHex32(hex: string): boolean {
  return hex32Pattern.test(hex.trim());
}

/** Whether a forward charge amount qualifies for the ~4 min fast-path (<= 50,000 KRW). */
export function isFastPathEligible(wonAmountHundredths: bigint): boolean {
  return wonAmountHundredths > 0n && wonAmountHundredths <= FAST_PATH_MAX_WON_UNITS;
}

/** Parses human USDC input (up to 6 decimal places) into exact 1e-6 bigint units. */
export function parseUsdcInputToUnits(raw: string): bigint | undefined {
  const trimmed = raw.trim().replace(/,/g, '');
  const match = /^([0-9]+)(?:\.([0-9]{1,6}))?$/.exec(trimmed);
  if (!match) return undefined;
  const whole = BigInt(match[1]);
  const frac = BigInt((match[2] ?? '').padEnd(6, '0'));
  const total = whole * 1_000_000n + frac;
  return total > 0n ? total : undefined;
}

/** Parses whole KRW input (e.g. "50000" or "50,000") into 0.01 won units ("5000000"). */
export function parseWholeWonInputToUnits(raw: string): bigint | undefined {
  const trimmed = raw.trim().replace(/,/g, '');
  if (!/^[1-9][0-9]{0,11}$/.test(trimmed)) return undefined;
  return BigInt(trimmed) * 100n;
}

function addCommas(digits: string): string {
  return digits.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
}

/** Formats 1e-6 USDC bigint units into human-readable USDC string (exact integer formatting). */
export function formatUsdcUnits(units: string | bigint): string {
  const val = typeof units === 'bigint' ? units : BigInt(units);
  const neg = val < 0n;
  const abs = neg ? -val : val;
  const whole = abs / 1_000_000n;
  const fracRaw = (abs % 1_000_000n).toString().padStart(6, '0');
  const frac = fracRaw.slice(2) === '0000' ? fracRaw.slice(0, 2) : fracRaw.replace(/0+$/, '');
  return `${neg ? '-' : ''}${addCommas(whole.toString())}.${frac} USDC`;
}

/** Formats 0.01 won units into whole KRW string (e.g., 5_000_000n -> "50,000원"). */
export function formatWonHundredths(units: string | bigint, lang: 'ko' | 'en' = 'ko'): string {
  const val = typeof units === 'bigint' ? units : BigInt(units);
  const neg = val < 0n;
  const abs = neg ? -val : val;
  const whole = abs / 100n;
  const formatted = `${neg ? '-' : ''}${addCommas(whole.toString())}`;
  return lang === 'ko' ? `${formatted}원` : `${formatted} KRW`;
}

/** Formats rate in 0.01 won per 1 USDC (e.g. 140000 -> "1,400.00 KRW / 1 USDC"). */
export function formatFxRate(rateUnits: string | bigint): string {
  const val = typeof rateUnits === 'bigint' ? rateUnits : BigInt(rateUnits);
  const whole = val / 100n;
  const frac = (val % 100n).toString().padStart(2, '0');
  return `${addCommas(whole.toString())}.${frac} KRW / 1 USDC`;
}

const CONFIRMATION_WORDS = [
  'amber', 'birch', 'cedar', 'coral', 'crane', 'delta', 'ember', 'fjord',
  'grove', 'haven', 'ivory', 'jade', 'kelp', 'lotus', 'maple', 'nori',
  'olive', 'pearl', 'quartz', 'river', 'sage', 'topaz', 'umber', 'vale',
  'willow', 'yuzu', 'zephyr', 'acorn', 'basil', 'cloud', 'dune', 'fern',
] as const;

/**
 * Deterministic 3-word confirmation phrase derived from a verified 20-byte board address
 * so tourists can visually double-check the destination board before signing.
 */
export function boardConfirmationWords(address: string): string {
  if (!isValidEvmAddress(address)) return '—';
  const bytes = hexToBytes(address);
  const w1 = CONFIRMATION_WORDS[bytes[0] % CONFIRMATION_WORDS.length];
  const w2 = CONFIRMATION_WORDS[bytes[10] % CONFIRMATION_WORDS.length];
  const w3 = CONFIRMATION_WORDS[bytes[19] % CONFIRMATION_WORDS.length];
  return `${w1} · ${w2} · ${w3}`;
}

export function exchangeErrorMessage(error: unknown, lang: 'ko' | 'en' = 'ko'): string {
  if (error instanceof ExchangeError) {
    switch (error.code) {
      case 'CIRCUIT_BREAKER_TRIPPED':
        return lang === 'ko'
          ? '환율 변동 보호 장치가 작동해 일시적으로 환전이 중단되었습니다. 잠시 후 다시 시도하세요.'
          : 'Exchange is temporarily paused by the rate circuit breaker. Please retry shortly.';
      case 'FIRST_PAIR_CAP_EXCEEDED':
        return lang === 'ko'
          ? '첫 충전은 안전을 위해 최대 50,000원까지 가능합니다. 금액을 줄여 다시 견적을 받으세요.'
          : 'First top-up between this wallet and board is capped at 50,000 KRW. Enter a smaller amount.';
      case 'INSUFFICIENT_LIQUIDITY':
        return lang === 'ko'
          ? '현재 환전 풀 유동성이 부족합니다. 금액을 줄이거나 잠시 후 다시 시도하세요.'
          : 'Pool liquidity is currently insufficient for this amount. Please try a smaller amount.';
      case 'LIMIT_EXCEEDED':
        return lang === 'ko'
          ? '1회 또는 일일 환전 한도를 초과했습니다.'
          : 'Amount is outside the per-transaction or daily exchange limit.';
      case 'EXPIRED':
        return lang === 'ko'
          ? '견적 유효 시간이 지났습니다. 새 견적을 다시 받으세요.'
          : 'Quote has expired. Request a fresh quote.';
      default:
        return error.detail || (lang === 'ko' ? '환전 요청을 처리하지 못했습니다.' : 'Exchange request failed.');
    }
  }
  return lang === 'ko' ? '환전 서버에 연결하지 못했습니다. 네트워크 상태를 확인하세요.' : 'Could not reach the exchange service.';
}

export class ExchangeClient {
  readonly #baseUrl: string;
  readonly #fetch: ExchangeFetch;

  constructor(baseUrl: string, fetchImpl?: ExchangeFetch) {
    const normalized = baseUrl.trim().replace(/\/+$/, '');
    if (!/^https?:\/\/.+/.test(normalized)) {
      throw new Error('INVALID_EXCHANGE_URL');
    }
    this.#baseUrl = normalized;
    this.#fetch =
      fetchImpl ??
      ((url, init) =>
        fetch(url, init).then(res => ({
          ok: res.ok,
          status: res.status,
          json: () => res.json(),
        })));
  }

  async #request<T>(method: 'GET' | 'POST', path: string, body?: object): Promise<T> {
    const res = await this.#fetch(`${this.#baseUrl}${path}`, {
      method,
      headers: {
        Accept: 'application/json',
        ...(body ? {'Content-Type': 'application/json'} : {}),
      },
      ...(body ? {body: JSON.stringify(body)} : {}),
    });
    const parsed = (await res.json()) as Record<string, unknown>;
    if (!res.ok || parsed?.status === 'error') {
      const code = typeof parsed?.error === 'string' ? parsed.error : `HTTP_${res.status}`;
      const detail = typeof parsed?.detail === 'string' ? parsed.detail : code;
      throw new ExchangeError(res.status, code, detail);
    }
    return parsed as T;
  }

  quoteForward(req: ForwardQuoteRequest): Promise<ForwardQuoteResponse> {
    if (!isValidEvmAddress(req.board) || !isValidEvmAddress(req.payer)) {
      return Promise.reject(new ExchangeError(400, 'BAD_REQUEST', 'Invalid board or payer address'));
    }
    return this.#request<ForwardQuoteResponse>('POST', '/v2/exchange/forward/quote', req);
  }

  submitForward(req: ForwardSubmitRequest): Promise<ForwardSubmitResponse> {
    if (!isValidHex32(req.depositId)) {
      return Promise.reject(new ExchangeError(400, 'BAD_REQUEST', 'Invalid depositId'));
    }
    return this.#request<ForwardSubmitResponse>('POST', '/v2/exchange/forward/submit', req);
  }

  getStatus(depositOrRedeemId: string): Promise<ExchangeStatusResponse> {
    if (!isValidHex32(depositOrRedeemId)) {
      return Promise.reject(new ExchangeError(400, 'BAD_REQUEST', 'Invalid swap identifier'));
    }
    return this.#request<ExchangeStatusResponse>('GET', `/v2/exchange/status/${depositOrRedeemId}`);
  }

  quoteReverse(req: ReverseQuoteRequest): Promise<ReverseQuoteResponse> {
    if (!isValidEvmAddress(req.board) || !isValidEvmAddress(req.beneficiary)) {
      return Promise.reject(new ExchangeError(400, 'BAD_REQUEST', 'Invalid board or beneficiary address'));
    }
    return this.#request<ReverseQuoteResponse>('POST', '/v2/exchange/reverse/quote', req);
  }

  submitReverse(req: ReverseSubmitRequest): Promise<ReverseSubmitResponse> {
    if (!isValidHex32(req.redeemId) || !isValidHex32(req.authNonce)) {
      return Promise.reject(new ExchangeError(400, 'BAD_REQUEST', 'Invalid redeemId or authNonce'));
    }
    return this.#request<ReverseSubmitResponse>('POST', '/v2/exchange/reverse/submit', req);
  }
}
