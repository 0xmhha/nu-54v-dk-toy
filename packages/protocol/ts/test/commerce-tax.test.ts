import assert from "node:assert/strict";
import test from "node:test";
import {
  commerceCartTax,
  commerceInstantTaxBreakdown,
  commerceRefundGoods,
  commerceLineKey,
  commerceLineTax,
  assertCommerceCatalogPage,
  validTouristTaxDeclaration,
  type CommercePaymentProfile,
  type CommercePrice,
  type InstantTaxRefundPolicy,
  type TouristTaxDeclaration,
} from "../src/index.ts";

const asset = "0x" + "5".repeat(40);
const profile = (token: { name: string; symbol: string; label: string; decimals: number }) =>
  ({ asset, token } as unknown as CommercePaymentProfile);
const won = profile({ name: "NU54 Test KRW", symbol: "tKRW", label: "tKRW", decimals: 2 });
const coin = profile({ name: "WKRC", symbol: "WKRC", label: "KRWC", decimals: 18 });
const row = (unitPrice: string, tax?: "vat10" | "exempt", refund?: true): CommercePrice => ({
  version: 1, expiresAt: "2030-01-01T00:00:00Z", sku: "s" + unitPrice, optionKey: "standard", label: "x", asset, unitPrice, available: 5,
  ...(tax ? { metadata: { tax, ...(refund ? { takeAway: true, taxRefund: refund } : {}) } } : {}),
});

test("a price includes its tax, cut to the whole won on each line", () => {
  assert.deepEqual(commerceLineTax(row("600000", "vat10"), 1, won), { total: 600000n, tax: 54500n, supply: 545500n });
  assert.deepEqual(commerceLineTax(row("650000", "vat10"), 1, won), { total: 650000n, tax: 59100n, supply: 590900n });
  assert.equal(commerceLineTax(row("650000", "vat10"), 3, won)!.tax, 177300n); // 19,500원 → 17,727원 + 1,773원, not 3 × 591원; 6,000원 → 5,455원 + 545원
  assert.equal(commerceLineTax(row(6000n * 10n ** 18n + "", "vat10"), 1, coin)!.tax, 545n * 10n ** 18n);
  assert.deepEqual(commerceLineTax(row("650000", "exempt"), 2, won), { total: 1300000n, tax: 0n, supply: 1300000n });
  assert.equal(commerceLineTax(row("650000"), 1, won), undefined);
  assert.equal(commerceLineTax(row("650000", "vat10"), 1, undefined), undefined);
});

test("a dollar price keeps its tax to the cent", () => {
  const usd = profile({ name: "NU54 Test USD", symbol: "tUSDC", label: "TestUSDC", decimals: 6 });
  assert.equal(commerceLineTax(row("6500000", "vat10"), 1, usd)!.tax, 590000n); // supply 5.909090 → 5.91, tax 0.59
});

test("a basket adds its lines, and says nothing while one line has no tax said", () => {
  const latte = row("600000", "vat10"), cake = row("650000", "vat10");
  const cart = { [commerceLineKey(latte)]: { row: latte, quantity: 1 }, [commerceLineKey(cake)]: { row: cake, quantity: 1 } };
  assert.deepEqual(commerceCartTax(cart, won), { total: 1250000n, tax: 113600n, supply: 1136400n });
  const plain = row("300000");
  assert.equal(commerceCartTax({ ...cart, [commerceLineKey(plain)]: { row: plain, quantity: 1 } }, won), undefined);
  assert.equal(commerceCartTax({}, won), undefined);
});

test("the menu carries the kind of tax and the refund mark, and refuses anything else", () => {
  assertCommerceCatalogPage([row("600000", "vat10", true), row("650000", "exempt")], 0, 4);
  for (const metadata of [{ tax: "vat20" }, { taxRefund: true }, { tax: "vat10", taxRefund: false },
    // A refund needs a taxed good that is taken away.
    { tax: "vat10", taxRefund: true }, { tax: "exempt", takeAway: true, taxRefund: true }, { takeAway: false }])
    assert.throws(() => assertCommerceCatalogPage([{ ...row("1"), metadata } as CommercePrice], 0, 4), /BAD_RESPONSE/);
});

test("the goods a visitor may claim the tax back on are counted only at a designated shop, against 15,000원", () => {
  const beans = row("1800000", "vat10", true), latte = row("500000", "vat10"), mug = row("1000000", "vat10", true);
  const basket = (...lines: [CommercePrice, number][]) => Object.fromEntries(lines.map(([r, quantity]) => [commerceLineKey(r), { row: r, quantity }]));
  assert.equal(commerceRefundGoods(basket([beans, 1]), won, undefined), undefined); // not a designated shop
  assert.equal(commerceRefundGoods(basket([latte, 3]), won, "123-45"), undefined); // nothing eligible
  assert.deepEqual(commerceRefundGoods(basket([beans, 1], [latte, 1]), won, "123-45"), { total: 1800000n, reaches: true, lines: [beans] });
  assert.equal(commerceRefundGoods(basket([mug, 1]), won, "123-45")!.reaches, false); // 10,000원
  assert.equal(commerceRefundGoods(basket([beans, 1]), { asset, token: { name: "TestUSDC", symbol: "TestUSDC", label: "TestUSDC", decimals: 6 } } as unknown as CommercePaymentProfile, "123-45"), undefined);
});

test("instant tax refund deducts VAT only when all 5 conditions hold, with exact integer math", () => {
  const basket = (...lines: [CommercePrice, number][]) =>
    Object.fromEntries(lines.map(([r, quantity]) => [commerceLineKey(r), { row: r, quantity }]));
  const souvenir = row("2200000", "vat10", true); // 22,000 KRW (20,000 supply + 2,000 VAT)
  const coffee = row("500000", "vat10"); // 5,000 KRW (not take-away/taxRefund)
  const exemptBook = row("1000000", "exempt"); // 10,000 KRW exempt
  const smallGift = row("1000000", "vat10", true); // 10,000 KRW (< 15,000 minWon)
  const luxuryItem = row("120000000", "vat10", true); // 1,200,000 KRW (> 1,000,000 maxWon)
  const policy: InstantTaxRefundPolicy = { enabled: true, minWon: "15000", maxWon: "1000000", feeBps: 0 };
  const tourist: TouristTaxDeclaration = { eligible: true, countryCode: "US", passportDigest: "0x" + "a".repeat(64) };

  // 1. All conditions met: 22,000 KRW -> 20,000 KRW netPayable, 2,000 KRW deduction.
  assert.deepEqual(
    commerceInstantTaxBreakdown(basket([souvenir, 1]), won, "123-45-67890", policy, tourist),
    {
      instantRefundApplied: true,
      grossTotal: 2200000n,
      eligibleGross: 2200000n,
      supplyAmount: 2000000n,
      vatAmount: 200000n,
      feeAmount: 0n,
      taxRefundDeduction: 200000n,
      netPayable: 2000000n,
    },
  );

  // 2. Mixed basket (eligible souvenir + non-eligible vat10 coffee + exempt book): deducts only eligible VAT.
  assert.deepEqual(
    commerceInstantTaxBreakdown(basket([souvenir, 1], [coffee, 1], [exemptBook, 1]), won, "123-45-67890", policy, tourist),
    {
      instantRefundApplied: true,
      grossTotal: 3700000n,
      eligibleGross: 2200000n,
      supplyAmount: 3454500n, // 27,000 vat10 -> 24,545 supply + 2,455 VAT; + 10,000 exempt = 34,545 supply
      vatAmount: 245500n,
      feeAmount: 0n,
      taxRefundDeduction: 200000n,
      netPayable: 3500000n,
    },
  );

  // 3. Fee in bps (500 bps = 5% of 2,000 KRW VAT = 100 KRW fee -> 1,900 KRW deduction -> 20,100 KRW net).
  assert.deepEqual(
    commerceInstantTaxBreakdown(basket([souvenir, 1]), won, "123-45-67890", { ...policy, feeBps: 500 }, tourist),
    {
      instantRefundApplied: true,
      grossTotal: 2200000n,
      eligibleGross: 2200000n,
      supplyAmount: 2000000n,
      vatAmount: 200000n,
      feeAmount: 10000n,
      taxRefundDeduction: 190000n,
      netPayable: 2010000n,
    },
  );

  // 4. 18-decimal KRWC token scales identically in whole won.
  const coinSouvenir = row((22000n * 10n ** 18n).toString(), "vat10", true);
  assert.deepEqual(
    commerceInstantTaxBreakdown(basket([coinSouvenir, 1]), coin, "123-45-67890", policy, tourist),
    {
      instantRefundApplied: true,
      grossTotal: 22000n * 10n ** 18n,
      eligibleGross: 22000n * 10n ** 18n,
      supplyAmount: 20000n * 10n ** 18n,
      vatAmount: 2000n * 10n ** 18n,
      feeAmount: 0n,
      taxRefundDeduction: 2000n * 10n ** 18n,
      netPayable: 20000n * 10n ** 18n,
    },
  );

  // 5. Threshold failures & opt-out cases keep netPayable === grossTotal.
  const belowMin = commerceInstantTaxBreakdown(basket([smallGift, 1]), won, "123-45-67890", policy, tourist)!;
  assert.equal(belowMin.instantRefundApplied, false);
  assert.equal(belowMin.taxRefundDeduction, 0n);
  assert.equal(belowMin.netPayable, 1000000n);

  const aboveMax = commerceInstantTaxBreakdown(basket([luxuryItem, 1]), won, "123-45-67890", policy, tourist)!;
  assert.equal(aboveMax.instantRefundApplied, false);
  assert.equal(aboveMax.netPayable, 120000000n);

  const disabled = commerceInstantTaxBreakdown(basket([souvenir, 1]), won, "123-45-67890", { ...policy, enabled: false }, tourist)!;
  assert.equal(disabled.instantRefundApplied, false);
  assert.equal(disabled.netPayable, 2200000n);

  const noShop = commerceInstantTaxBreakdown(basket([souvenir, 1]), won, undefined, policy, tourist)!;
  assert.equal(noShop.instantRefundApplied, false);

  const notTourist = commerceInstantTaxBreakdown(basket([souvenir, 1]), won, "123-45-67890", policy, { ...tourist, eligible: false })!;
  assert.equal(notTourist.instantRefundApplied, false);

  const nonWon = profile({ name: "TestUSDC", symbol: "tUSDC", label: "TestUSDC", decimals: 6 });
  const usdOrder = commerceInstantTaxBreakdown(basket([souvenir, 1]), nonWon, "123-45-67890", policy, tourist)!;
  assert.equal(usdOrder.instantRefundApplied, false);

  // 6. Strict declaration validator rejects malformed digests and countries.
  assert.equal(validTouristTaxDeclaration(tourist), true);
  assert.equal(validTouristTaxDeclaration({ ...tourist, residencyConfirmed: true }), true);
  assert.equal(validTouristTaxDeclaration({ ...tourist, countryCode: "usa" }), false);
  assert.equal(validTouristTaxDeclaration({ ...tourist, passportDigest: "P12345678" }), false);
  assert.equal(validTouristTaxDeclaration({ ...tourist, extra: 1 }), false);
});
