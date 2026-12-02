import { useId } from "react";
import type { CommerceMenuMetadata } from "@nu54/protocol";
import { tokenMoney } from "./money";
import { assetToken, rowTotal, type CatalogAsset, type PriceRow } from "./prices";
import { includedTax, previewInstantTaxRefund, type InstantTaxPolicy, type TaxKind } from "./taxes";

export type { TaxKind };


const zero = (amount: string) => /^0*(\.0*)?$/.test(amount);
/** An amount typed in the page's own digits, as money. */
const typed = (amount: string, asset: CatalogAsset) => {
  const units = rowTotal({ price: amount, tax: "", discount: "" }, asset);
  return units === undefined ? amount : tokenMoney(units.toString(), assetToken(asset));
};

/** The kind of tax of one product. Choosing one makes the price include it; the old added amount stays only until then. */
export function TaxField({ row, metadata, asset, refundShop, instantPolicy, change }: {
  row: PriceRow;
  metadata?: CommerceMenuMetadata;
  asset: CatalogAsset;
  /** The store's tax-free shop designation number, when it has one. */
  refundShop?: string;
  /** Store-level instant tax-free deduction policy when enabled. */
  instantPolicy?: InstantTaxPolicy;
  change: (metadata: CommerceMenuMetadata, tax: string) => void;
}) {
  const name = useId();
  const kind = metadata?.tax;
  const added = !kind && !zero(row.tax) ? row.tax : "";
  const total = rowTotal(row, asset);
  const money = (units: bigint) => tokenMoney(units.toString(), assetToken(asset));
  // A refund needs a taxed good that is taken away, sold by a designated shop; anything else drops the mark.
  const pick = (next?: TaxKind) => {
    const { tax: _, taxRefund: __, ...rest } = metadata ?? {};
    change(next ? { ...rest, tax: next, ...(metadata?.taxRefund && next === "vat10" ? { taxRefund: true } : {}) } : rest, next ? "0" : added || "0");
  };
  const refundable = !!refundShop && kind === "vat10" && !!metadata?.takeAway;
  return (
    <fieldset>
      <legend>세금</legend>
      <label><input type="radio" name={name} checked={kind === "vat10"} onChange={() => pick("vat10")} />부가세 10% (가격에 포함)</label>
      <label><input type="radio" name={name} checked={kind === "exempt"} onChange={() => pick("exempt")} />면세</label>
      {added && <label><input type="radio" name={name} checked={!kind} onChange={() => pick(undefined)} />세금 {typed(added, asset)}을 가격에 더해 받기 (지금 방식)</label>}
      {kind && total !== undefined && total > 0n && (
        <dl className="totals" aria-label="손님이 낼 금액">
          <dt>정가(세금 포함)</dt><dd className="amount">{money(total)}</dd>
          <dt>공급가액</dt><dd className="amount">{money(total - includedTax(total, kind, asset))}</dd>
          <dt>{kind === "vat10" ? "세금 10%" : "세금"}</dt><dd className="amount">{money(includedTax(total, kind, asset))}</dd>
        </dl>
      )}
      {kind && <p>세금은 주문의 품목 줄마다 계산합니다. 공급가액은 원 단위에서 반올림하고, 남은 금액이 세금입니다. 옵션으로 더하는 금액에도 같은 세율이 들어 있습니다.</p>}
      <fieldset>
        <legend>외국인 세금 환급</legend>
        <label>
          <input type="checkbox" checked={!!metadata?.takeAway}
            onChange={(event) => {
              const { takeAway: _, taxRefund: __, ...rest } = metadata ?? {};
              change(event.target.checked ? { ...rest, takeAway: true, ...(metadata?.taxRefund ? { taxRefund: true } : {}) } : rest, row.tax);
            }} />
          포장해 가져가는 물품입니다 <small>매장에서 먹고 마시는 것은 고르지 마세요.</small>
        </label>
        <label>
          <input type="checkbox" disabled={!refundable} checked={!!metadata?.taxRefund && refundable}
            onChange={(event) => {
              const { taxRefund: _, ...rest } = metadata ?? {};
              change(event.target.checked ? { ...rest, taxRefund: true } : rest, row.tax);
            }} />
          환급 대상 물품으로 알리기
        </label>
        <p>
          {!refundShop ? "면세판매장 지정 번호를 먼저 적어야 고를 수 있습니다(주문 받기 아래 \"외국인 세금 환급\")."
            : kind !== "vat10" ? "부가세가 붙은 상품만 환급 대상으로 알릴 수 있습니다."
            : !metadata?.takeAway ? "포장해 가져가는 물품만 환급 대상으로 알릴 수 있습니다."
            : instantPolicy?.enabled
              ? `지정 번호 ${refundShop} · 즉시 세금 환급 차감 활성 (최소 ${Number(instantPolicy.minWon ?? "15000").toLocaleString("ko-KR")}원${instantPolicy.maxWon ? ` ~ 최대 ${Number(instantPolicy.maxWon).toLocaleString("ko-KR")}원` : ""}, 수수료 ${instantPolicy.feeBps ?? 0} bps)`
              : `지정 번호 ${refundShop} · 결제 금액은 그대로이고, 환급은 매장의 환급 창구에서 합니다.`}
        </p>
        {instantPolicy?.enabled && refundable && metadata?.taxRefund && total !== undefined && total > 0n && (() => {
          const preview = previewInstantTaxRefund(total, metadata, asset, refundShop, instantPolicy, 1);
          const minQty = !preview.meetsThreshold && total > 0n
            ? Number((preview.minEligibleUnits + total - 1n) / total)
            : 0;
          const multiPreview = minQty > 1
            ? previewInstantTaxRefund(total, metadata, asset, refundShop, instantPolicy, minQty)
            : undefined;
          return (
            <div className="tax-preview-card" aria-label="즉시 세금 환급 미리보기">
              <h4>즉시 세금 환급 적용 시 관광객 결제 미리보기 (1개 기준)</h4>
              <dl className="totals">
                <dt>정가(세금 포함)</dt><dd className="amount">{money(preview.grossTotal)}</dd>
                <dt>공급가액</dt><dd className="amount">{money(preview.supplyAmount)}</dd>
                <dt>부가세 10%</dt><dd className="amount">{money(preview.vatAmount)}</dd>
                {preview.feeAmount > 0n && (
                  <>
                    <dt>환급 수수료 ({instantPolicy.feeBps ?? 0} bps)</dt>
                    <dd className="amount">{money(preview.feeAmount)}</dd>
                  </>
                )}
                <dt>즉시 Tax Refund 차감액</dt>
                <dd className="amount">
                  {preview.instantRefundApplied ? `-${money(preview.taxRefundDeduction)}` : money(0n)}
                </dd>
                <dt>관광객 최종 결제액(세금 제외)</dt>
                <dd className="amount"><strong>{money(preview.netPayable)}</strong></dd>
              </dl>
              {!preview.meetsThreshold && (
                <p className="note">
                  1개 정가({money(total)})는 최소 기준({money(preview.minEligibleUnits)}) 미만입니다.
                  {multiPreview?.instantRefundApplied && (
                    <> {minQty}개({money(multiPreview.grossTotal)}) 이상 담으면 즉시 차감액 -{money(multiPreview.taxRefundDeduction)} 적용 → 최종 결제액 <strong>{money(multiPreview.netPayable)}</strong></>
                  )}
                </p>
              )}
              {preview.exceedsMaximum && preview.maxEligibleUnits !== undefined && (
                <p className="problem">
                  단품 정가가 1회 최대 적용 한도({money(preview.maxEligibleUnits)})를 넘어 즉시 차감이 적용되지 않습니다.
                </p>
              )}
            </div>
          );
        })()}
      </fieldset>
    </fieldset>
  );
}

type Priced = PriceRow & { sku: string; label: string; metadata?: CommerceMenuMetadata };

/** What publishing changes in the tax of each product, and in what a customer pays. */
export function TaxReview({ before, after, asset }: { before: Priced[]; after: Priced[]; asset: CatalogAsset }) {
  const money = (units?: bigint) => (units === undefined ? "" : tokenMoney(units.toString(), assetToken(asset)));
  const kindName = (row: Priced) => row.metadata?.tax === "vat10" ? "부가세 10% 포함" : row.metadata?.tax === "exempt" ? "면세"
    : zero(row.tax) ? "세금 표시 없음" : `세금 ${typed(row.tax, asset)} 별도`;
  const changes = after.flatMap((row) => {
    const earlier = before.find(({ sku }) => sku === row.sku);
    if (!earlier || (kindName(earlier) === kindName(row) && !!earlier.metadata?.taxRefund === !!row.metadata?.taxRefund)) return [];
    const was = rowTotal(earlier, asset), now = rowTotal(row, asset);
    return [{ row, earlier, was, now }];
  });
  if (!changes.length) return null;
  return (
    <div>
      <h3>세금에서 바뀌는 것</h3>
      <ul aria-label="세금에서 바뀌는 것">
        {changes.map(({ row, earlier, was, now }) => (
          <li key={row.sku}>
            {row.label} · {kindName(earlier)} → {kindName(row)}{row.metadata?.taxRefund ? " · 환급 대상 표시" : ""}
            {was !== now ? ` · 손님이 낼 금액 ${money(was)} → ${money(now)}` : " · 정가 그대로"}
            {was !== undefined && now !== undefined && now < was && <strong className="problem"> 낼 금액이 줄어듭니다. 지금처럼 받으려면 가격을 {money(was)}으로 적어 주세요.</strong>}
          </li>
        ))}
      </ul>
      <p>이미 결제한 주문의 세금은 바뀌지 않습니다.</p>
    </div>
  );
}
