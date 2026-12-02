// The tax inside a price, line by line. A price includes its tax; each line's supply value (10/11 of it) is rounded to the
// whole won (or the cent), half up as the tax office recommends, and the tax is the rest, so it is 10% of the supply value.
import type { CommerceSelection } from "./commerce-cart-review.ts";
import { isWon, paymentToken, type CommercePaymentProfile } from "./commerce-payment.ts";
import type { CommercePrice } from "./commerce-v2.ts";

export type CommerceTax = { total: bigint; tax: bigint; supply: bigint };

/** The smallest amount a screen shows: one won, or one cent of a dollar token. */
function shownUnit(profile: CommercePaymentProfile) {
  const token = paymentToken(profile);
  return 10n ** BigInt(isWon(token) ? token.decimals : Math.max(0, token.decimals - 2));
}

/** One line of an order. Undefined when the store has not said what tax its price includes. */
export function commerceLineTax(row: CommercePrice, quantity: number, profile?: CommercePaymentProfile): CommerceTax | undefined {
  const kind = row.metadata?.tax;
  if (!kind || !profile || row.asset !== profile.asset || !Number.isSafeInteger(quantity) || quantity < 1) return undefined;
  const total = BigInt(row.unitPrice) * BigInt(quantity);
  const unit = shownUnit(profile);
  // 10% on top of the supply value: the supply value is 10/11 of the price that includes it.
  // Half up: (2·10·total + 11·unit) / (2·11·unit), in whole units.
  const supply = kind === "vat10" ? (total * 20n + 11n * unit) / (22n * unit) * unit : total;
  return { total, tax: total - supply, supply };
}

/** The least a visitor buys at once from a tax-free shop to claim the tax back, in won (the decree's rule). */
export const commerceRefundMinimumWon = 15_000n;

/**
 * The goods in a basket a foreign visitor may claim the tax back on, while the store is a designated tax-free shop.
 * Only for won prices; reaches says whether they come to the minimum. The refund itself is the store's counter's.
 */
export function commerceRefundGoods(selection: CommerceSelection, profile?: CommercePaymentProfile, taxFreeShop?: string) {
  if (!taxFreeShop || !profile || !isWon(paymentToken(profile))) return undefined;
  const lines = Object.values(selection).filter(({ row }) => row.metadata?.taxRefund && row.metadata.tax === "vat10" && row.metadata.takeAway);
  if (!lines.length) return undefined;
  const total = lines.reduce((sum, { row, quantity }) => sum + BigInt(row.unitPrice) * BigInt(quantity), 0n);
  const unit = 10n ** BigInt(paymentToken(profile).decimals);
  return { total, reaches: total >= commerceRefundMinimumWon * unit, lines: lines.map(({ row }) => row) };
}

/** A basket: the sum of its lines, or undefined while any line has no tax said. */
export function commerceCartTax(selection: CommerceSelection, profile?: CommercePaymentProfile): CommerceTax | undefined {
  const lines = Object.values(selection).map(({ row, quantity }) => commerceLineTax(row, quantity, profile));
  if (!lines.length || lines.some((line) => !line)) return undefined;
  const sum: CommerceTax = { total: 0n, tax: 0n, supply: 0n };
  for (const line of lines as CommerceTax[]) {
    sum.total += line.total;
    sum.tax += line.tax;
    sum.supply += line.supply;
  }
  return sum;
}

/** The default maximum eligible purchase amount in won for on-checkout instant tax refund. */
export const commerceRefundMaximumWon = 1_000_000n;

/** Store-level opt-in configuration for instant VAT deduction at checkout. */
export type InstantTaxRefundPolicy = {
  enabled: boolean;
  /** Minimum eligible gross total in whole won (defaults to 15,000 KRW). */
  minWon?: bigint | string;
  /** Maximum eligible gross total in whole won (optional upper bound). */
  maxWon?: bigint | string;
  /** Refund operator handling fee in basis points of eligible VAT (0..2000, default 0). */
  feeBps?: number;
};

/** Non-resident tourist eligibility declaration (never stores raw passport numbers; only salted digest). */
export type TouristTaxDeclaration = {
  eligible: boolean;
  countryCode: string;
  passportDigest: string;
  residencyConfirmed?: boolean;
};

/** Exact integer tax & instant-refund deduction breakdown in token base units. */
export type TaxBreakdown = {
  instantRefundApplied: boolean;
  grossTotal: bigint;
  eligibleGross: bigint;
  supplyAmount: bigint;
  vatAmount: bigint;
  feeAmount: bigint;
  taxRefundDeduction: bigint;
  netPayable: bigint;
};

const taxFreeDesignation = /^[0-9A-Za-z-]{4,40}$/;
const positiveWholeWon = /^[1-9][0-9]{0,17}$/;
const isoCountryCode = /^[A-Z]{2}$/;
const digestHex32 = /^0x[0-9a-f]{64}$/;

/** Strictly validates a tourist declaration before checkout submission. */
export function validTouristTaxDeclaration(value: unknown): value is TouristTaxDeclaration {
  if (!value || typeof value !== "object" || Array.isArray(value)) return false;
  const decl = value as Record<string, unknown>;
  if (Object.keys(decl).some((k) => !["eligible", "countryCode", "passportDigest", "residencyConfirmed"].includes(k))) {
    return false;
  }
  if (typeof decl.eligible !== "boolean") return false;
  if (decl.residencyConfirmed !== undefined && typeof decl.residencyConfirmed !== "boolean") return false;
  if (typeof decl.countryCode !== "string" || !isoCountryCode.test(decl.countryCode)) return false;
  if (typeof decl.passportDigest !== "string" || !digestHex32.test(decl.passportDigest)) return false;
  return true;
}

function parseWholeWonBound(value: bigint | string | undefined, fallback?: bigint): bigint | undefined {
  if (value === undefined) return fallback;
  if (typeof value === "bigint") return value > 0n ? value : undefined;
  if (typeof value === "string" && positiveWholeWon.test(value)) return BigInt(value);
  return undefined;
}

/**
 * Computes exact integer VAT and instant tax-free deduction for a basket in base units of the branch's token.
 * Matches P05 Go (`internal/commerce/tax_refund.go`) and SQL (`ledger.calculate_instant_tax_refund`) bit-for-bit.
 * Only deducts when the store has a valid tax-free designation, opted into instant refund, the tourist declares
 * eligibility, and eligible (`vat10` + `takeAway` + `taxRefund`) won gross total lies within `[minWon, maxWon]`.
 */
export function commerceInstantTaxBreakdown(
  selection: CommerceSelection,
  profile?: CommercePaymentProfile,
  taxFreeShop?: string,
  instantPolicy?: InstantTaxRefundPolicy,
  tourist?: TouristTaxDeclaration,
): TaxBreakdown | undefined {
  if (!profile) return undefined;
  const entries = Object.values(selection);
  if (!entries.length) return undefined;

  let grossTotal = 0n;
  let vat10Gross = 0n;
  let eligibleGross = 0n;

  for (const { row, quantity } of entries) {
    if (!row || row.asset !== profile.asset || !Number.isSafeInteger(quantity) || quantity < 1) {
      return undefined;
    }
    const lineTotal = BigInt(row.unitPrice) * BigInt(quantity);
    grossTotal += lineTotal;
    if (row.metadata?.tax === "vat10") {
      vat10Gross += lineTotal;
      if (row.metadata.takeAway === true && row.metadata.taxRefund === true) {
        eligibleGross += lineTotal;
      }
    }
  }

  const unit = shownUnit(profile);
  const supplyVat10 = ((vat10Gross * 20n + 11n * unit) / (22n * unit)) * unit;
  const vatAmount = vat10Gross - supplyVat10;
  const supplyAmount = grossTotal - vatAmount;

  let instantRefundApplied = false;
  let feeAmount = 0n;
  let taxRefundDeduction = 0n;

  const feeBps = instantPolicy?.feeBps ?? 0;
  const minWon = parseWholeWonBound(instantPolicy?.minWon, commerceRefundMinimumWon);
  const maxWon = instantPolicy?.maxWon === undefined ? undefined : parseWholeWonBound(instantPolicy.maxWon);
  const boundsValid =
    minWon !== undefined &&
    (instantPolicy?.maxWon === undefined || (maxWon !== undefined && maxWon >= minWon));
  const feeValid = Number.isSafeInteger(feeBps) && feeBps >= 0 && feeBps <= 2000;

  if (
    isWon(paymentToken(profile)) &&
    typeof taxFreeShop === "string" &&
    taxFreeDesignation.test(taxFreeShop) &&
    instantPolicy?.enabled === true &&
    tourist?.eligible === true &&
    tourist.residencyConfirmed !== false &&
    boundsValid &&
    feeValid &&
    eligibleGross > 0n &&
    eligibleGross >= minWon! * unit &&
    (maxWon === undefined || eligibleGross <= maxWon * unit)
  ) {
    const supplyEligible = ((eligibleGross * 20n + 11n * unit) / (22n * unit)) * unit;
    const vatEligible = eligibleGross - supplyEligible;
    feeAmount = feeBps === 0 ? 0n : ((vatEligible * BigInt(feeBps)) / (10000n * unit)) * unit;
    taxRefundDeduction = vatEligible - feeAmount;
    instantRefundApplied = taxRefundDeduction > 0n;
  }

  return {
    instantRefundApplied,
    grossTotal,
    eligibleGross,
    supplyAmount,
    vatAmount,
    feeAmount,
    taxRefundDeduction,
    netPayable: grossTotal - taxRefundDeduction,
  };
}
