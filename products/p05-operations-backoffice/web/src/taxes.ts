import type { CommerceMenuMetadata } from "@nu54/protocol";
import { isWon } from "./money.ts";
import { assetToken, type CatalogAsset } from "./prices.ts";

export type TaxKind = NonNullable<CommerceMenuMetadata["tax"]>;

export const DEFAULT_INSTANT_REFUND_MIN_WON = "15000";
export const DEFAULT_INSTANT_REFUND_MAX_WON = "1000000";
export const MAX_INSTANT_REFUND_FEE_BPS = 2000;

const taxFreeDesignation = /^[0-9A-Za-z-]{4,40}$/;
const positiveWholeWon = /^[1-9][0-9]{0,17}$/;

export type InstantTaxPolicy = {
  enabled: boolean;
  minWon?: string;
  maxWon?: string;
  feeBps?: number;
};

export type InstantTaxPreview = {
  instantRefundApplied: boolean;
  eligibleItem: boolean;
  meetsThreshold: boolean;
  exceedsMaximum: boolean;
  grossTotal: bigint;
  supplyAmount: bigint;
  vatAmount: bigint;
  feeAmount: bigint;
  taxRefundDeduction: bigint;
  netPayable: bigint;
  minEligibleUnits: bigint;
  maxEligibleUnits?: bigint;
};

/** Smallest displayed unit in base units: 1 whole won for KRW tokens, 1 cent for dollar tokens. */
export function taxShownUnit(asset: CatalogAsset): bigint {
  return 10n ** BigInt(isWon(assetToken(asset)) ? asset.decimals : Math.max(0, asset.decimals - 2));
}

/** The tax inside an amount of base units: for 10%, what is left once the supply value (10/11) is rounded half up to the whole won or the cent. The apps count the same. */
export function includedTax(total: bigint, kind: TaxKind | undefined, asset: CatalogAsset) {
  if (kind !== "vat10") return 0n;
  const unit = taxShownUnit(asset);
  return total - (total * 20n + 11n * unit) / (22n * unit) * unit;
}

function parseWholeWon(raw: string | undefined, fallback?: bigint): bigint | undefined {
  if (raw === undefined || raw === "") return fallback;
  if (!positiveWholeWon.test(raw)) return undefined;
  const value = BigInt(raw);
  return value > 0n ? value : undefined;
}

/** Validates instant tax-free deduction policy fields before calling POST /v2/operations/state/{branch}/instant-tax-refund. */
export function validateInstantTaxPolicy(policy: InstantTaxPolicy, hasTaxFreeShop: boolean): string | undefined {
  if (policy.enabled && !hasTaxFreeShop) {
    return "면세판매장 지정 번호를 먼저 저장해야 즉시 세금 환급 차감을 켤 수 있습니다.";
  }
  const minWon = parseWholeWon(policy.minWon, 15000n);
  if (minWon === undefined) {
    return "최소 적용 금액은 0보다 큰 정수(원)로 입력하세요.";
  }
  const maxWon = parseWholeWon(policy.maxWon, 1000000n);
  if (maxWon === undefined) {
    return "최대 적용 금액은 0보다 큰 정수(원)로 입력하세요.";
  }
  if (maxWon < minWon) {
    return "최대 적용 금액은 최소 적용 금액 이상이어야 합니다.";
  }
  const feeBps = policy.feeBps ?? 0;
  if (!Number.isSafeInteger(feeBps) || feeBps < 0 || feeBps > MAX_INSTANT_REFUND_FEE_BPS) {
    return `환급 수수료는 0부터 ${MAX_INSTANT_REFUND_FEE_BPS} bps (최대 20%) 사이의 정수여야 합니다.`;
  }
  return undefined;
}

/**
 * Exact integer preview matching @nu54/protocol commerceInstantTaxBreakdown, Go tax_refund.go,
 * and PostgreSQL ledger.calculate_instant_tax_refund bit-for-bit.
 */
export function previewInstantTaxRefund(
  unitTotal: bigint,
  metadata: CommerceMenuMetadata | undefined,
  asset: CatalogAsset,
  refundShop: string | undefined,
  policy: InstantTaxPolicy | undefined,
  quantity = 1
): InstantTaxPreview {
  const safeQty = Number.isSafeInteger(quantity) && quantity >= 1 ? BigInt(quantity) : 1n;
  const grossTotal = unitTotal > 0n ? unitTotal * safeQty : 0n;
  const unit = taxShownUnit(asset);
  const won = isWon(assetToken(asset));
  const kind = metadata?.tax;
  const vatAmount = grossTotal > 0n ? includedTax(grossTotal, kind, asset) : 0n;
  const supplyAmount = grossTotal - vatAmount;

  const eligibleItem =
    won &&
    typeof refundShop === "string" &&
    taxFreeDesignation.test(refundShop) &&
    kind === "vat10" &&
    metadata?.takeAway === true &&
    metadata?.taxRefund === true;

  const minWon = parseWholeWon(policy?.minWon, 15000n);
  const maxWon = policy?.maxWon === undefined || policy.maxWon === "" ? undefined : parseWholeWon(policy.maxWon);
  const feeBps = policy?.feeBps ?? 0;
  const boundsValid =
    minWon !== undefined &&
    (policy?.maxWon === undefined || policy.maxWon === "" || (maxWon !== undefined && maxWon >= minWon));
  const feeValid = Number.isSafeInteger(feeBps) && feeBps >= 0 && feeBps <= MAX_INSTANT_REFUND_FEE_BPS;

  const minEligibleUnits = (minWon ?? 15000n) * unit;
  const maxEligibleUnits = maxWon !== undefined ? maxWon * unit : undefined;
  const meetsThreshold = grossTotal >= minEligibleUnits;
  const exceedsMaximum = maxEligibleUnits !== undefined && grossTotal > maxEligibleUnits;

  let instantRefundApplied = false;
  let feeAmount = 0n;
  let taxRefundDeduction = 0n;

  if (
    policy?.enabled === true &&
    eligibleItem &&
    boundsValid &&
    feeValid &&
    grossTotal > 0n &&
    meetsThreshold &&
    !exceedsMaximum
  ) {
    feeAmount = feeBps === 0 ? 0n : ((vatAmount * BigInt(feeBps)) / (10000n * unit)) * unit;
    taxRefundDeduction = vatAmount - feeAmount;
    instantRefundApplied = taxRefundDeduction > 0n;
  }

  return {
    instantRefundApplied,
    eligibleItem,
    meetsThreshold,
    exceedsMaximum,
    grossTotal,
    supplyAmount,
    vatAmount,
    feeAmount,
    taxRefundDeduction,
    netPayable: grossTotal - taxRefundDeduction,
    minEligibleUnits,
    maxEligibleUnits,
  };
}
