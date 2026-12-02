/** Pure integer formatting, daily utilization, and state-mapping logic for ExchangeOps. */

export type CircuitBreakerState = {
  providerAddr: string;
  baselineRate: string;
  currentRate: string;
  deviationBps: number;
  tripped: boolean;
  trippedReason?: string;
  updatedAt: string;
};

export type ChargeSwapOrder = {
  depositId: string;
  boardAddr: string;
  payerAddr: string;
  usdcAmount: string;
  wonAmount: string;
  rate: string;
  quoteExpiry: string;
  quoterSig?: string;
  txHash11155111?: string;
  txHash8283?: string;
  witnessBlockHash?: string;
  state: string;
  errorReason?: string;
  createdAt: string;
  updatedAt: string;
};

export type RedeemSwapOrder = {
  redeemId: string;
  originDepositId?: string;
  boardAddr: string;
  beneficiaryAddr: string;
  wonAmount: string;
  usdcAmount: string;
  rate: string;
  quoteExpiry: string;
  quoterSig?: string;
  txHash8283?: string;
  txHash11155111?: string;
  witnessBlockHash?: string;
  state: string;
  errorReason?: string;
  createdAt: string;
  updatedAt: string;
};

export type Discrepancy = {
  orderId: string;
  direction: string;
  state: string;
  reason: string;
  ageSeconds: number;
  detectedAt: string;
};

export type ExchangeOverview = {
  status: string;
  rate: string;
  rateSource: string;
  rateUpdatedAt: string;
  circuitBreaker: CircuitBreakerState;
  roles: { quoter: string; witness: string; relayer: string };
  contracts: {
    chargeDeposit: string;
    sepoliaUsdc: string;
    wonPool: string;
    wonAsset: string;
    returnVault: string;
    wonRedeem: string;
    rateProvider: string;
  };
  liquidity: { wonPoolWon: string; chargeDepositUsdc: string };
  limits: {
    minWon: string;
    maxWon: string;
    firstPairMaxWon: string;
    accountDailyWon: string;
    totalDailyWon: string;
  };
  forwardOrders: ChargeSwapOrder[];
  reverseOrders: RedeemSwapOrder[];
  discrepancies: Discrepancy[];
};

export type ExplorerExchangeResponse = {
  deposits: Array<{
    depositId: string;
    payer: string;
    board: string;
    usdcAmount: string;
    remainingUsdc?: string;
    wonAmount?: string;
    rate: string;
    state: string;
    txHash: string;
    wonPaidTxHash?: string;
    blockHeight: number;
  }>;
  redeems: Array<{
    redeemId: string;
    originDepositId?: string;
    board: string;
    beneficiary: string;
    wonAmount: string;
    usdcAmount: string;
    rate: string;
    state: string;
    txHash8283?: string;
    txHash11155111?: string;
    blockHeight: number;
  }>;
};

export type SwapBadgeMeta = {
  label: string;
  code: string;
  tone: "ok" | "warn" | "danger" | "neutral";
};

const digitsOnly = /^-?[0-9]+$/;

function groupDigits(raw: string): string {
  return raw.replace(/\B(?=(\d{3})+$)/g, ",");
}

/** Formats 0.01 won integer units (e.g. "2800000" -> "28,000원", "140050" -> "1,400.50원"). */
export function formatWonUnits(units: string | undefined): string {
  if (!units || !digitsOnly.test(units)) return "-";
  const value = BigInt(units);
  const abs = value < 0n ? -value : value;
  const whole = abs / 100n;
  const frac = Number(abs % 100n);
  const sign = value < 0n && abs > 0n ? "-" : "";
  return `${sign}${groupDigits(whole.toString())}${frac > 0 ? `.${String(frac).padStart(2, "0")}` : ""}원`;
}

/** Formats 1e-6 USDC integer units (e.g. "50000000000" -> "50,000.00 USDC"). */
export function formatUsdcUnits(units: string | undefined): string {
  if (!units || !digitsOnly.test(units)) return "-";
  const value = BigInt(units);
  const abs = value < 0n ? -value : value;
  const cents = (abs * 100n) / 1_000_000n;
  const whole = cents / 100n;
  const frac = Number(cents % 100n);
  const sign = value < 0n && cents > 0n ? "-" : "";
  return `${sign}${groupDigits(whole.toString())}.${String(frac).padStart(2, "0")} USDC`;
}

/** Formats rate in 0.01 won per 1 USDC (e.g. "140000" -> "1,400.00 KRW / 1 USDC"). */
export function formatFxRate(rateUnits: string | undefined): string {
  if (!rateUnits || !digitsOnly.test(rateUnits)) return "-";
  const value = BigInt(rateUnits);
  const whole = value / 100n;
  const frac = Number(value % 100n);
  return `${groupDigits(whole.toString())}.${String(frac).padStart(2, "0")} KRW / 1 USDC`;
}

export function shortHex(hex: string | undefined, head = 10, tail = 6): string {
  if (!hex) return "-";
  if (hex.length <= head + tail + 2) return hex;
  return `${hex.slice(0, head)}…${hex.slice(-tail)}`;
}

/** Maps forward/reverse swap state strings to bilingual operator badge metadata. */
export function swapStateMeta(state: string): SwapBadgeMeta {
  switch (state) {
    case "quoted":
      return { label: "견적 발급", code: "Quoted", tone: "neutral" };
    case "deposited":
      return { label: "예치 확인", code: "Deposited", tone: "neutral" };
    case "witnessed":
      return { label: "파이널리티 검증", code: "Witnessed", tone: "neutral" };
    case "won_paid":
      return { label: "KRWC 지급됨", code: "Paid", tone: "ok" };
    case "completed":
      return { label: "정산 완료", code: "Completed", tone: "ok" };
    case "contested":
      return { label: "이의 제기", code: "Contested", tone: "warn" };
    case "refunded":
      return { label: "환불 완료", code: "Refunded", tone: "warn" };
    case "won_locked_8283":
      return { label: "KRWC 반납 잠금", code: "RedeemInitiated", tone: "neutral" };
    case "usdc_redeemed_11155111":
      return { label: "USDC 상환 완료", code: "Redeemed", tone: "ok" };
    case "failed":
      return { label: "실패", code: "Failed", tone: "danger" };
    default:
      return { label: state || "알 수 없음", code: state || "Unknown", tone: "neutral" };
  }
}

export type DailyUtilization = {
  usedWon: bigint;
  limitWon: bigint;
  utilizationPct: number;
};

/** Exact BigInt rolling 24h utilization matching P05 exchange Store.DailyForwardUsage. */
export function computeDailyUtilization(
  orders: ChargeSwapOrder[],
  totalDailyLimitWon: string | undefined,
  nowMs = Date.now()
): DailyUtilization {
  const cutoff = nowMs - 24 * 60 * 60 * 1000;
  let usedWon = 0n;
  for (const order of orders) {
    if (order.state === "failed" || order.state === "refunded") continue;
    const created = Date.parse(order.createdAt);
    if (Number.isFinite(created) && created < cutoff) continue;
    if (digitsOnly.test(order.wonAmount)) {
      const amt = BigInt(order.wonAmount);
      if (amt > 0n) usedWon += amt;
    }
  }
  const limitWon = totalDailyLimitWon && digitsOnly.test(totalDailyLimitWon) ? BigInt(totalDailyLimitWon) : 0n;
  const pct = limitWon > 0n ? Number((usedWon * 10000n) / limitWon) / 100 : 0;
  return {
    usedWon,
    limitWon,
    utilizationPct: Math.min(100, Math.max(0, pct)),
  };
}

/** Verifies Quoter != Witness != Relayer key isolation invariants. */
export function roleKeysIsolated(roles: ExchangeOverview["roles"]): boolean {
  const q = roles.quoter.toLowerCase();
  const w = roles.witness.toLowerCase();
  const r = roles.relayer.toLowerCase();
  return Boolean(q && w && r && q !== w && q !== r && w !== r);
}

/** Builds strict JSON body for POST /v2/operations/exchange/circuit-breaker. */
export function buildCircuitBreakerPayload(
  action: "trip" | "reset",
  options?: { reason?: string; baselineRate?: string }
): { action: "trip" | "reset"; reason?: string; baselineRate?: string } {
  if (action === "trip") {
    const reason = options?.reason?.trim();
    return reason ? { action: "trip", reason } : { action: "trip", reason: "manual operator trip" };
  }
  const baseline = options?.baselineRate?.trim();
  if (baseline && /^[1-9][0-9]{0,17}$/.test(baseline)) {
    return { action: "reset", baselineRate: baseline };
  }
  return { action: "reset" };
}
