import { validateEndpointUrl } from "./urlSecurity.ts";

// Receipt lookup from the P07 indexer (P07 design 4). The receipt is a convenience for the
// screen: "paid" was already decided on the chain ([N08]), so a slow or missing indexer never
// changes the payment result.

export interface Receipt {
  merchant: string;
  orderId: string;
  device: string;
  amount: string;
  blockNumber: number;
  blockTime: number;
  txHashShort: string;
  duplicate: boolean;
}

export type ReceiptResult =
  | { status: "found"; receipt: Receipt }
  | { status: "notIndexed" }
  | { status: "stale"; cursor: number }
  | { status: "unavailable"; reason: string };

export interface ReceiptOptions {
  fetch?: typeof fetch;
  sleep?: (ms: number) => Promise<void>;
  /** The indexer catches up within about 10 s of finalization (P07-NFR-01): poll that long. */
  tries?: number;
  intervalMs?: number;
}

export async function fetchReceipt(indexer: string, merchant: string, orderId: string, o: ReceiptOptions = {}): Promise<ReceiptResult> {
  const checked = validateEndpointUrl(indexer, "indexerUrl");
  if (!checked.ok) {
    return { status: "unavailable", reason: "INSECURE_URL" };
  }
  const get = o.fetch ?? fetch;
  const sleep = o.sleep ?? ((ms: number) => new Promise<void>((r) => setTimeout(r, ms)));
  const tries = o.tries ?? 6;
  const url = `${checked.url.replace(/\/+$/, "")}/receipts/${merchant.toLowerCase()}/${orderId.toLowerCase()}`;
  let last: ReceiptResult = { status: "notIndexed" };
  for (let i = 0; i < tries; i++) {
    if (i > 0) await sleep(o.intervalMs ?? 2000);
    try {
      const res = await get(url);
      const body = (await res.json()) as Record<string, unknown>;
      if (res.status === 200) return { status: "found", receipt: body as unknown as Receipt };
      if (res.status === 503 && body.error === "RPC_STALE") last = { status: "stale", cursor: Number(body.cursor) };
      else if (res.status === 404) last = { status: "notIndexed" };
      else return { status: "unavailable", reason: `HTTP ${res.status}` };
    } catch (e) {
      last = { status: "unavailable", reason: e instanceof Error ? e.message : String(e) };
    }
  }
  return last;
}

import type { TaxBreakdown, TouristTaxDeclaration } from "@nu54/protocol";

export interface ReceiptTaxSummary {
  instantRefundApplied: boolean;
  taxFreeShopCode?: string;
  grossTotal: string;
  eligibleGross: string;
  supplyAmount: string;
  vatAmount: string;
  feeAmount: string;
  taxRefundDeduction: string;
  netPayable: string;
  countryCode?: string;
  passportDigest?: string;
}

export interface ReceiptTaxLine {
  key: "gross" | "supply" | "vat" | "fee" | "deduction" | "net";
  label: string;
  value: string;
  highlight?: boolean;
}

/** Converts an exact integer TaxBreakdown into its serializable receipt/print summary. */
export function toReceiptTaxSummary(
  breakdown: TaxBreakdown,
  taxFreeShopCode?: string,
  declaration?: TouristTaxDeclaration,
): ReceiptTaxSummary {
  return {
    instantRefundApplied: breakdown.instantRefundApplied,
    ...(taxFreeShopCode ? { taxFreeShopCode } : {}),
    grossTotal: breakdown.grossTotal.toString(),
    eligibleGross: breakdown.eligibleGross.toString(),
    supplyAmount: breakdown.supplyAmount.toString(),
    vatAmount: breakdown.vatAmount.toString(),
    feeAmount: breakdown.feeAmount.toString(),
    taxRefundDeduction: breakdown.taxRefundDeduction.toString(),
    netPayable: breakdown.netPayable.toString(),
    ...(declaration?.countryCode ? { countryCode: declaration.countryCode } : {}),
    ...(declaration?.passportDigest ? { passportDigest: declaration.passportDigest } : {}),
  };
}

function asSummary(input: ReceiptTaxSummary | TaxBreakdown): ReceiptTaxSummary {
  if (typeof input.grossTotal === "bigint") {
    return toReceiptTaxSummary(input as TaxBreakdown);
  }
  return input as ReceiptTaxSummary;
}

/** Formats itemized gross / supply / VAT / instant tax refund deduction / net payable lines for receipts. */
export function formatReceiptTaxLines(
  input: ReceiptTaxSummary | TaxBreakdown,
  formatAmount: (units: bigint) => string,
  locale: "ko" | "en" = "ko",
): ReceiptTaxLine[] {
  const s = asSummary(input);
  const ko = locale === "ko";
  const gross = BigInt(s.grossTotal);
  const supply = BigInt(s.supplyAmount);
  const vat = BigInt(s.vatAmount);
  const fee = BigInt(s.feeAmount);
  const deduction = BigInt(s.taxRefundDeduction);
  const net = BigInt(s.netPayable);

  const lines: ReceiptTaxLine[] = [
    { key: "gross", label: ko ? "정가 (세금 포함)" : "Gross Total", value: formatAmount(gross) },
    { key: "supply", label: ko ? "공급가액" : "Supply Value", value: formatAmount(supply) },
    { key: "vat", label: ko ? "부가세 10%" : "VAT (10%)", value: formatAmount(vat) },
  ];
  if (fee > 0n) {
    lines.push({ key: "fee", label: ko ? "환급 수수료" : "Handling Fee", value: formatAmount(fee) });
  }
  lines.push({
    key: "deduction",
    label: ko ? "즉시 Tax Refund 차감" : "Instant Tax Refund Deduction",
    value: deduction > 0n ? `-${formatAmount(deduction)}` : formatAmount(0n),
    highlight: s.instantRefundApplied,
  });
  lines.push({
    key: "net",
    label: ko ? "최종 결제 금액" : "Net Payable",
    value: formatAmount(net),
    highlight: true,
  });
  return lines;
}

/** Renders a plain-text receipt breakdown block suitable for thermal receipt printing or digital export. */
export function formatReceiptTaxSummaryText(
  input: ReceiptTaxSummary | TaxBreakdown,
  formatAmount: (units: bigint) => string,
  locale: "ko" | "en" = "ko",
): string {
  const s = asSummary(input);
  const ko = locale === "ko";
  const lines = formatReceiptTaxLines(s, formatAmount, locale).map((l) => `${l.label}: ${l.value}`);
  if (s.instantRefundApplied) {
    const header = ko
      ? `[외국인 즉시 세금 환급 적용${s.taxFreeShopCode ? ` · 지정번호 ${s.taxFreeShopCode}` : ""}]`
      : `[Instant Tax-Free Applied${s.taxFreeShopCode ? ` · Shop ${s.taxFreeShopCode}` : ""}]`;
    const footer = ko
      ? "공항 환급 대기 없이 세금 제외 금액으로 즉시 결제되었습니다."
      : "Paid net tax-free amount immediately — no airport refund queue.";
    return [header, ...lines, footer].join("\n");
  }
  return lines.join("\n");
}

/** "2026-10-01 20:27:03" in the tablet's local time. */
export function blockTimeText(unixSeconds: number): string {
  const d = new Date(unixSeconds * 1000);
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}
