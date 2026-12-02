import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import test from "node:test";
import {
  bindServiceRequestV2,
  bytesToHex,
  CommerceClient,
  quoteDigest,
  quoteV2Layout,
  readTaxBreakdownJSON,
  validTaxBreakdownJSON,
  type CommerceCart,
  type ServiceRequestV2,
  type TaxBreakdownJSON,
  type TouristTaxDeclaration,
} from "../src/index.ts";

const ref = (digit: number) => `0fbc54ef-2827-4ab5-bfcd-3a27611c300${digit}`;
const now = 1_750_000_000;
const profile = {
  subjectRef: ref(1),
  role: "customer" as const,
  branchRef: ref(2),
  tenantRef: ref(3),
  expiresAt: now + 120,
};
const saleId = ref(4);
const asset = `0x${"a".repeat(40)}`;
const idempotencyKey = ref(5);

const sampleCart: CommerceCart = {
  origin: "menu",
  originRef: ref(7),
  menuVersion: 1,
  items: [{ sku: "beans", option_key: "standard", quantity: 1 }],
};

const validTourist: TouristTaxDeclaration = {
  eligible: true,
  countryCode: "US",
  passportDigest: `0x${"ab".repeat(32)}`,
  residencyConfirmed: true,
};

const sampleTaxBreakdown: TaxBreakdownJSON = {
  saleId,
  instantRefundApplied: true,
  taxFreeShopCode: "123-45-67890-001",
  grossTotal: "2200000",
  eligibleGross: "2200000",
  supplyAmount: "2000000",
  vatAmount: "200000",
  feeAmount: "0",
  taxRefundDeduction: "200000",
  netPayable: "2000000",
  countryCode: "US",
  passportDigest: `0x${"ab".repeat(32)}`,
  auditStatus: "deducted",
};

const sampleNonRefundTaxBreakdown: TaxBreakdownJSON = {
  instantRefundApplied: false,
  grossTotal: "1100000",
  eligibleGross: "0",
  supplyAmount: "1000000",
  vatAmount: "100000",
  feeAmount: "0",
  taxRefundDeduction: "0",
  netPayable: "1100000",
  auditStatus: "none",
};

function makeSignedQuoteHex(): { signedQuote: string; digest: string } {
  const [, raw, , , , , , digest] = readFileSync(
    new URL("../../v2/testdata/quote.vectors", import.meta.url),
    "utf8",
  )
    .split("\n")[1]
    .split("|");
  assert.equal(raw.length, (quoteV2Layout.unsignedSize + quoteV2Layout.signatureSize) * 2);
  assert.equal(
    bytesToHex(quoteDigest(Buffer.from(raw, "hex").subarray(0, quoteV2Layout.unsignedSize)), false),
    digest,
  );
  return { signedQuote: raw, digest };
}

test("CommerceClient.reserve remains backwards-compatible with 3 args and omits touristTaxRefund", async () => {
  const captured: Array<Record<string, unknown>> = [];
  const client = new CommerceClient(
    profile,
    async (raw) => {
      const wire = JSON.parse(raw) as Record<string, unknown> & { command: ServiceRequestV2 };
      captured.push(wire);
      const binding = bindServiceRequestV2(
        wire.command,
        {
          ...profile,
          grants: [{ domainRef: profile.branchRef, objectRef: sampleCart.originRef, operations: ["C3/order.create"] }],
        },
        now,
      );
      return JSON.stringify({ ...binding, status: "ok", resultRef: saleId });
    },
    async () => ref(6),
    () => now,
  );

  const result = await client.reserve(sampleCart, asset, idempotencyKey);
  assert.equal(result, saleId);
  assert.equal(captured.length, 1);
  assert.equal("touristTaxRefund" in captured[0], false);
});

test("CommerceClient.reserve forwards validated touristTaxRefund when passed in options", async () => {
  const captured: Array<Record<string, unknown>> = [];
  const client = new CommerceClient(
    profile,
    async (raw) => {
      const wire = JSON.parse(raw) as Record<string, unknown> & { command: ServiceRequestV2 };
      captured.push(wire);
      const binding = bindServiceRequestV2(
        wire.command,
        {
          ...profile,
          grants: [{ domainRef: profile.branchRef, objectRef: sampleCart.originRef, operations: ["C3/order.create"] }],
        },
        now,
      );
      return JSON.stringify({ ...binding, status: "ok", resultRef: saleId, taxBreakdown: sampleTaxBreakdown });
    },
    async () => ref(6),
    () => now,
  );

  const result = await client.reserve(sampleCart, asset, idempotencyKey, { touristTaxRefund: validTourist });
  assert.equal(result, saleId);
  assert.equal(captured.length, 1);
  assert.deepEqual(captured[0].touristTaxRefund, validTourist);

  await assert.rejects(
    client.reserve(sampleCart, asset, idempotencyKey, {
      touristTaxRefund: { ...validTourist, countryCode: "usa" },
    }),
    /BAD_REQUEST/,
  );
  await assert.rejects(
    client.reserve(sampleCart, asset, idempotencyKey, {
      touristTaxRefund: { ...validTourist, passportDigest: "RAW_PASSPORT" },
    }),
    /BAD_REQUEST/,
  );
  await assert.rejects(
    client.reserve(sampleCart, asset, idempotencyKey, {
      touristTaxRefund: { ...validTourist, extra: "nope" } as unknown as TouristTaxDeclaration,
    }),
    /BAD_REQUEST/,
  );
});

test("CommerceClient.reserveWithTax returns resultRef and parsed taxBreakdown", async () => {
  let replyBreakdown: unknown = sampleTaxBreakdown;
  const client = new CommerceClient(
    profile,
    async (raw) => {
      const wire = JSON.parse(raw) as { command: ServiceRequestV2; touristTaxRefund?: TouristTaxDeclaration };
      const binding = bindServiceRequestV2(
        wire.command,
        {
          ...profile,
          grants: [{ domainRef: profile.branchRef, objectRef: sampleCart.originRef, operations: ["C3/order.create"] }],
        },
        now,
      );
      return JSON.stringify({
        ...binding,
        status: "ok",
        resultRef: saleId,
        ...(replyBreakdown !== undefined ? { taxBreakdown: replyBreakdown } : {}),
      });
    },
    async () => ref(6),
    () => now,
  );

  const withTax = await client.reserveWithTax(sampleCart, asset, idempotencyKey, validTourist);
  assert.deepEqual(withTax, { resultRef: saleId, taxBreakdown: sampleTaxBreakdown });

  replyBreakdown = undefined;
  const withoutTax = await client.reserveWithTax(sampleCart, asset, idempotencyKey);
  assert.deepEqual(withoutTax, { resultRef: saleId });

  replyBreakdown = { ...sampleTaxBreakdown, extraField: "forbidden" };
  await assert.rejects(client.reserveWithTax(sampleCart, asset, idempotencyKey, validTourist), /BAD_RESPONSE/);

  replyBreakdown = { ...sampleTaxBreakdown, netPayable: "9999999" };
  await assert.rejects(client.reserveWithTax(sampleCart, asset, idempotencyKey, validTourist), /BAD_RESPONSE/);
});

test("readTaxBreakdownJSON validates structure, arithmetic invariants, and rejects unknown fields", () => {
  assert.deepEqual(readTaxBreakdownJSON(sampleTaxBreakdown), sampleTaxBreakdown);
  assert.deepEqual(readTaxBreakdownJSON(sampleNonRefundTaxBreakdown), sampleNonRefundTaxBreakdown);
  assert.equal(validTaxBreakdownJSON(sampleTaxBreakdown), true);

  const invalidCases: unknown[] = [
    null,
    undefined,
    [],
    "2000000",
    { ...sampleTaxBreakdown, unexpected: true },
    { ...sampleTaxBreakdown, instantRefundApplied: "true" },
    { ...sampleTaxBreakdown, grossTotal: "-1" },
    { ...sampleTaxBreakdown, grossTotal: "02200000" },
    { ...sampleTaxBreakdown, netPayable: "2200000" }, // gross - deduction != netPayable
    { ...sampleTaxBreakdown, supplyAmount: "1900000" }, // supply + vat != gross
    { ...sampleTaxBreakdown, eligibleGross: "2300000" }, // eligibleGross > gross
    { ...sampleTaxBreakdown, instantRefundApplied: false }, // deduction > 0 while instantRefundApplied=false
    { ...sampleNonRefundTaxBreakdown, instantRefundApplied: true }, // deduction == 0 while instantRefundApplied=true
    { ...sampleTaxBreakdown, countryCode: "us" },
    { ...sampleTaxBreakdown, passportDigest: "0x1234" },
    { ...sampleTaxBreakdown, taxFreeShopCode: "bad space" },
    { ...sampleTaxBreakdown, saleId: "not-a-uuid" },
    { ...sampleTaxBreakdown, auditStatus: "bad status!" },
  ];

  for (const candidate of invalidCases) {
    assert.equal(readTaxBreakdownJSON(candidate), undefined, JSON.stringify(candidate));
    assert.equal(validTaxBreakdownJSON(candidate), false, JSON.stringify(candidate));
  }
});

test("CommerceClient.status parses optional taxBreakdown and rejects invalid or mismatched breakdowns", async () => {
  const baseOrder = {
    id: saleId,
    revision: 2,
    state: "paid" as const,
    asset,
    amount: "2000000",
    expiresAt: new Date((now + 60) * 1000).toISOString(),
    pickupNo: 42,
    receiptRef: ref(8),
  };

  async function readStatus(orderPayload: Record<string, unknown>) {
    const client = new CommerceClient(
      profile,
      async (raw) => {
        const { command } = JSON.parse(raw) as { command: ServiceRequestV2 };
        const binding = bindServiceRequestV2(
          command,
          {
            ...profile,
            grants: [{ domainRef: profile.branchRef, objectRef: saleId, operations: ["C3/order.status"] }],
          },
          now,
        );
        return JSON.stringify({ ...binding, status: "ok", resultRef: saleId, order: orderPayload });
      },
      async () => ref(6),
      () => now,
    );
    return client.status(saleId);
  }

  const withBreakdown = await readStatus({ ...baseOrder, taxBreakdown: sampleTaxBreakdown });
  assert.deepEqual(withBreakdown.taxBreakdown, sampleTaxBreakdown);

  const withoutBreakdown = await readStatus(baseOrder);
  assert.equal(withoutBreakdown.taxBreakdown, undefined);

  await assert.rejects(
    readStatus({ ...baseOrder, taxBreakdown: { ...sampleTaxBreakdown, saleId: ref(9) } }),
    /BAD_RESPONSE/,
  );
  await assert.rejects(
    readStatus({ ...baseOrder, taxBreakdown: { ...sampleTaxBreakdown, extra: 1 } }),
    /BAD_RESPONSE/,
  );
});

test("CommerceClient.quote parses optional taxBreakdown and rejects malformed breakdowns", async () => {
  const { signedQuote, digest } = makeSignedQuoteHex();
  const baseQuote = {
    saleRef: saleId,
    branchRef: profile.branchRef,
    orderKey: "c".repeat(64),
    signedQuote,
    quoteDigest: digest,
    expiresAt: now + 60,
  };

  async function readQuote(quotePayload: Record<string, unknown>) {
    const client = new CommerceClient(
      profile,
      async (raw) => {
        const { command } = JSON.parse(raw) as { command: ServiceRequestV2 };
        const binding = bindServiceRequestV2(
          command,
          {
            ...profile,
            grants: [{ domainRef: profile.branchRef, objectRef: saleId, operations: ["C3/quote.issue"] }],
          },
          now,
        );
        return JSON.stringify({ ...binding, status: "ok", resultRef: saleId, quote: quotePayload });
      },
      async () => ref(6),
      () => now,
    );
    return client.quote(saleId, "d".repeat(64), 0, idempotencyKey);
  }

  const withBreakdown = await readQuote({ ...baseQuote, taxBreakdown: sampleTaxBreakdown });
  assert.deepEqual(withBreakdown.taxBreakdown, sampleTaxBreakdown);

  const withoutBreakdown = await readQuote(baseQuote);
  assert.equal(withoutBreakdown.taxBreakdown, undefined);

  await assert.rejects(
    readQuote({ ...baseQuote, taxBreakdown: { ...sampleTaxBreakdown, saleId: ref(9) } }),
    /BAD_RESPONSE/,
  );
  await assert.rejects(
    readQuote({ ...baseQuote, taxBreakdown: { ...sampleTaxBreakdown, feeAmount: "-1" } }),
    /BAD_RESPONSE/,
  );
});

test("Android and iOS CommerceHttp allow PUT, 404 on travel, and all 12 P09 v3 routes with strict boundaries", () => {
  const platformDir = resolve(import.meta.dirname, "../../platform");
  const kt = readFileSync(resolve(platformDir, "android/com/nu54/protocol/CommerceHttp.kt"), "utf8");
  const objc = readFileSync(resolve(platformDir, "ios/CommerceHttp.h"), "utf8");

  // 1. PUT body write support on both platforms
  assert.match(kt, /method=="POST"\s*\|\|\s*method=="PUT"/);
  assert.match(kt, /connection\.doOutput\s*=\s*hasBody/);
  assert.match(kt, /if\s*\(\s*hasBody\s*\)\s*connection\.outputStream\.use/);
  assert.match(objc, /\[method isEqual:@"POST"\]\s*\|\|\s*\[method isEqual:@"PUT"\]/);
  assert.match(objc, /if\s*\(\s*hasBody\s*\)\s*request\.HTTPBody\s*=\s*body;/);

  // 2. HTTP 404 allowed strictly on travel slot on both platforms
  assert.match(kt, /status in setOf\(200,400,409,503\)\s*\|\|\s*\(slot=="travel"\s*&&\s*status==404\)/);
  assert.match(objc, /self\.allowNotFound\s*&&\s*code==404/);
  assert.match(objc, /delegate\.allowNotFound\s*=\s*\[slot isEqual:@"travel"\]/);

  // 3. Objective-C never ends regex with `$` (must use `\\z`)
  assert.doesNotMatch(objc, /\$"\s*options:NSRegularExpressionSearch/);

  // 4. Extract and validate exact Kotlin & Objective-C exchangeTravel allowlist matchers
  const ktFn = /fun exchangeTravel\(method:String, path:String, envelope:String\):String \{([\s\S]*?)\n    \}/.exec(kt)?.[1];
  assert.ok(ktFn, "Kotlin exchangeTravel function found");
  const ktLegacyRe = new RegExp(`^(?:${/legacy=.*Regex\(\s*"([^"]+)"\)/.exec(ktFn)?.[1] ?? ""})$`);
  const ktGetRe = new RegExp(`^(?:${/"GET"\s*->\s*path\.matches\(Regex\("([^"]+)"\)\)/.exec(ktFn)?.[1] ?? ""})$`);
  const ktPostRe = new RegExp(`^(?:${/"POST"\s*->\s*path\.matches\(Regex\("([^"]+)"\)\)/.exec(ktFn)?.[1] ?? ""})$`);
  assert.match(ktFn, /"PUT"\s*->\s*path=="\/profile"/);

  const objcFn = /- \(void\)exchangeTravel:\(NSString \*\)method path:\(NSString \*\)path envelope:\(NSString \*\)envelope([\s\S]*?)\n\}/.exec(objc)?.[1];
  assert.ok(objcFn, "ObjC exchangeTravel method found");
  const extractObjcRe = (anchor: RegExp) => {
    const raw = anchor.exec(objcFn)?.[1];
    assert.ok(raw, `ObjC regex found for ${anchor}`);
    assert.ok(raw.startsWith("^") && raw.endsWith("\\\\z"), `ObjC regex strictly anchored: ${raw}`);
    return new RegExp(`^${raw.slice(1, -3)}$`);
  };
  const objcLegacyRe = extractObjcRe(/BOOL legacy=[\s\S]*?rangeOfString:@"([^"]+)"/);
  const objcGetRe = extractObjcRe(/\[method isEqual:@"GET"\][\s\S]*?rangeOfString:@"([^"]+)"/);
  const objcPostRe = extractObjcRe(/\[method isEqual:@"POST"\][\s\S]*?rangeOfString:@"([^"]+)"/);
  assert.match(objcFn, /\[method isEqual:@"PUT"\][\s\S]*?\[path isEqual:@"\/profile"\]/);

  const matchKt = (method: string, path: string): boolean => {
    if (path.includes("\n")) return false;
    const legacy = (method === "GET" || method === "POST") && ktLegacyRe.test(path);
    const v3 =
      method === "GET"
        ? ktGetRe.test(path)
        : method === "PUT"
          ? path === "/profile"
          : method === "POST"
            ? ktPostRe.test(path)
            : false;
    return legacy || v3;
  };
  const matchObjc = (method: string, path: string): boolean => {
    if (path.includes("\n")) return false;
    const legacy = (method === "GET" || method === "POST") && objcLegacyRe.test(path);
    const v3 =
      method === "GET"
        ? objcGetRe.test(path)
        : method === "PUT"
          ? path === "/profile"
          : method === "POST"
            ? objcPostRe.test(path)
            : false;
    return legacy || v3;
  };

  const sessionUuid = "0fbc54ef-2827-4ab5-bfcd-3a27611c3001";
  const allowed: Array<[string, string]> = [
    // P09 v3 routes
    ["GET", "/profile"],
    ["PUT", "/profile"],
    ["POST", "/recommendations/hybrid"],
    ["POST", "/places/nearby"],
    ["POST", "/concierge/sessions"],
    ["GET", `/concierge/sessions/${sessionUuid}`],
    ["POST", "/concierge/messages"],
    ["POST", "/concierge/escalate"],
    ["GET", "/memories"],
    ["POST", "/memories"],
    ["POST", "/recap/generate"],
    ["GET", "/recap"],
    // Preserved legacy routes
    ["GET", "/consents"],
    ["POST", "/consents"],
    ["GET", "/records"],
    ["POST", "/records"],
    ["GET", `/records/${sessionUuid}`],
    ["GET", "/visits"],
    ["POST", "/visits"],
    ["POST", "/reviews"],
    ["POST", "/transcriptions"],
    ["GET", "/erasure"],
    ["POST", "/erasure"],
    ["GET", `/erasure/${sessionUuid}`],
    ["POST", `/erasure/${sessionUuid}`],
    ["POST", "/itineraries/preview"],
    ["POST", "/itineraries/apply"],
    ["POST", "/itineraries/generate"],
    ["GET", `/itineraries/${sessionUuid}`],
  ];

  for (const [method, path] of allowed) {
    assert.equal(matchKt(method, path), true, `Kotlin should allow ${method} ${path}`);
    assert.equal(matchObjc(method, path), true, `ObjC should allow ${method} ${path}`);
  }

  const forbidden: Array<[string, string]> = [
    ["DELETE", "/profile"],
    ["PATCH", "/profile"],
    ["POST", "/profile"],
    ["PUT", "/memories"],
    ["PUT", "/consents"],
    ["GET", "/recap/generate"],
    ["POST", "/recap"],
    ["GET", "/recommendations/hybrid"],
    ["GET", "/places/nearby"],
    ["GET", "/concierge/messages"],
    ["GET", "/concierge/escalate"],
    ["POST", `/concierge/sessions/${sessionUuid}`],
    ["GET", "/concierge/sessions"],
    ["GET", "/concierge/sessions/short-id"],
    ["GET", "/profile?foo=bar"],
    ["GET", "/consents?foo=bar"],
    ["GET", "/memories?limit=10"],
    ["GET", "/profile/../consents"],
    ["GET", `/concierge/sessions/${sessionUuid}/messages`],
    ["GET", "/profile\n"],
    ["POST", "/v1/private/profile"],
    ["GET", "/admin"],
  ];

  for (const [method, path] of forbidden) {
    assert.equal(matchKt(method, path), false, `Kotlin should reject ${method} ${path}`);
    assert.equal(matchObjc(method, path), false, `ObjC should reject ${method} ${path}`);
  }
});
