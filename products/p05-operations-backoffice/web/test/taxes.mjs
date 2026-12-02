import assert from "node:assert/strict";
import { commerceInstantTaxBreakdown } from "@nu54/protocol";
import {
  DEFAULT_INSTANT_REFUND_MAX_WON,
  DEFAULT_INSTANT_REFUND_MIN_WON,
  includedTax,
  previewInstantTaxRefund,
  validateInstantTaxPolicy,
} from "../src/taxes.ts";

const won = { symbol: "KRW", decimals: 2, token: { name: "NU54 Test KRW", symbol: "tKRW", label: "KRW", decimals: 2 } };
const coin = { symbol: "KRWC", decimals: 18, token: { name: "WKRC", symbol: "WKRC", label: "KRWC", decimals: 18 } };
const usd = { symbol: "TestUSDC", decimals: 6 };

// Existing display-only tax assertions (100% preserved)
// The same counts as the apps: the supply value (10/11) rounded half up to the whole won or the cent, the tax the rest.
assert.equal(includedTax(600000n, "vat10", won), 54500n);
assert.equal(includedTax(650000n, "vat10", won), 59100n);
assert.equal(includedTax(6000n * 10n ** 18n, "vat10", coin), 545n * 10n ** 18n);
assert.equal(includedTax(6500000n, "vat10", usd), 590000n);
assert.equal(includedTax(650000n, "exempt", won), 0n);
assert.equal(includedTax(650000n, undefined, won), 0n);

// Instant Tax-Free deduction exact integer math
const shop = "123-45-67890-001";
const eligibleMeta = { tax: "vat10", takeAway: true, taxRefund: true };
const enabledPolicy = { enabled: true, minWon: DEFAULT_INSTANT_REFUND_MIN_WON, maxWon: DEFAULT_INSTANT_REFUND_MAX_WON, feeBps: 0 };

// 1. 22,000 KRW (tKRW decimals=2) -> supply 20,000, VAT 2,000, deduction 2,000, netPayable 20,000
const p22k = previewInstantTaxRefund(2200000n, eligibleMeta, won, shop, enabledPolicy);
assert.equal(p22k.instantRefundApplied, true);
assert.equal(p22k.grossTotal, 2200000n);
assert.equal(p22k.supplyAmount, 2000000n);
assert.equal(p22k.vatAmount, 200000n);
assert.equal(p22k.feeAmount, 0n);
assert.equal(p22k.taxRefundDeduction, 200000n);
assert.equal(p22k.netPayable, 2000000n);

// Cross-check bit-for-bit parity against @nu54/protocol commerceInstantTaxBreakdown
const protoProfile = {
  chain: 8283,
  contract: "0x" + "1".repeat(40),
  asset: "0x" + "a".repeat(40),
  beneficiary: "0x" + "2".repeat(40),
  signer: "0x" + "3".repeat(40),
  merchantId: "b".repeat(64),
  keyVersion: 1,
  beneficiaryVersion: 1,
  maxBaseUnits: "999999999999",
  token: won.token,
};
const protoBreakdown = commerceInstantTaxBreakdown(
  {
    "beans/standard": {
      row: {
        version: 1,
        expiresAt: "2027-01-01T00:00:00Z",
        sku: "beans",
        optionKey: "standard",
        label: "Coffee Beans",
        asset: protoProfile.asset,
        unitPrice: "2200000",
        available: 10,
        metadata: eligibleMeta,
      },
      quantity: 1,
    },
  },
  protoProfile,
  shop,
  enabledPolicy,
  { eligible: true, countryCode: "US", passportDigest: "0x" + "ab".repeat(32), residencyConfirmed: true }
);
assert.ok(protoBreakdown);
assert.equal(p22k.instantRefundApplied, protoBreakdown.instantRefundApplied);
assert.equal(p22k.grossTotal, protoBreakdown.grossTotal);
assert.equal(p22k.supplyAmount, protoBreakdown.supplyAmount);
assert.equal(p22k.vatAmount, protoBreakdown.vatAmount);
assert.equal(p22k.feeAmount, protoBreakdown.feeAmount);
assert.equal(p22k.taxRefundDeduction, protoBreakdown.taxRefundDeduction);
assert.equal(p22k.netPayable, protoBreakdown.netPayable);

// 2. Threshold boundary: 14,999 KRW (< 15,000) does not apply; 15,000 KRW applies
const belowMin = previewInstantTaxRefund(1499900n, eligibleMeta, won, shop, enabledPolicy);
assert.equal(belowMin.instantRefundApplied, false);
assert.equal(belowMin.meetsThreshold, false);
assert.equal(belowMin.taxRefundDeduction, 0n);
assert.equal(belowMin.netPayable, 1499900n);

const atMin = previewInstantTaxRefund(1500000n, eligibleMeta, won, shop, enabledPolicy);
assert.equal(atMin.instantRefundApplied, true);
assert.equal(atMin.supplyAmount, 1363600n);
assert.equal(atMin.vatAmount, 136400n);
assert.equal(atMin.taxRefundDeduction, 136400n);
assert.equal(atMin.netPayable, 1363600n);

// 3. Multi-quantity preview: 6,000 KRW * 3 = 18,000 KRW qualifies
const multi = previewInstantTaxRefund(600000n, eligibleMeta, won, shop, enabledPolicy, 3);
assert.equal(multi.instantRefundApplied, true);
assert.equal(multi.grossTotal, 1800000n);
assert.equal(multi.supplyAmount, 1636400n);
assert.equal(multi.vatAmount, 163600n);
assert.equal(multi.taxRefundDeduction, 163600n);
assert.equal(multi.netPayable, 1636400n);

// 4. Operator fee in bps: 22,000 KRW with 1000 bps (10% of 2,000 VAT = 200 KRW fee -> 1,800 KRW deduction)
const withFee = previewInstantTaxRefund(2200000n, eligibleMeta, won, shop, { ...enabledPolicy, feeBps: 1000 });
assert.equal(withFee.instantRefundApplied, true);
assert.equal(withFee.feeAmount, 20000n);
assert.equal(withFee.taxRefundDeduction, 180000n);
assert.equal(withFee.netPayable, 2020000n);

// 5. 18-decimal WKRC parity
const wkrc = previewInstantTaxRefund(22000n * 10n ** 18n, eligibleMeta, coin, shop, enabledPolicy);
assert.equal(wkrc.instantRefundApplied, true);
assert.equal(wkrc.vatAmount, 2000n * 10n ** 18n);
assert.equal(wkrc.netPayable, 20000n * 10n ** 18n);

// 6. Disabled policy, missing shop, non-won USD, or exceeding maxWon never deducts
assert.equal(previewInstantTaxRefund(2200000n, eligibleMeta, won, shop, { ...enabledPolicy, enabled: false }).taxRefundDeduction, 0n);
assert.equal(previewInstantTaxRefund(2200000n, eligibleMeta, won, undefined, enabledPolicy).taxRefundDeduction, 0n);
assert.equal(previewInstantTaxRefund(22000000n, eligibleMeta, usd, shop, enabledPolicy).taxRefundDeduction, 0n);
const overMax = previewInstantTaxRefund(100010000n, eligibleMeta, won, shop, enabledPolicy);
assert.equal(overMax.exceedsMaximum, true);
assert.equal(overMax.instantRefundApplied, false);
assert.equal(overMax.netPayable, 100010000n);

// 7. Policy validation
assert.ok(validateInstantTaxPolicy({ enabled: true, minWon: "15000", maxWon: "1000000", feeBps: 0 }, false));
assert.equal(validateInstantTaxPolicy({ enabled: true, minWon: "15000", maxWon: "1000000", feeBps: 0 }, true), undefined);
assert.ok(validateInstantTaxPolicy({ enabled: true, minWon: "20000", maxWon: "15000", feeBps: 0 }, true));
assert.ok(validateInstantTaxPolicy({ enabled: true, minWon: "15000", maxWon: "1000000", feeBps: 2500 }, true));
assert.equal(validateInstantTaxPolicy({ enabled: false, minWon: "15000", maxWon: "1000000", feeBps: 0 }, false), undefined);
