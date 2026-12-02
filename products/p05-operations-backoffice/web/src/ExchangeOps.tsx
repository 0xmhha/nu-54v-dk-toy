import { useCallback, useEffect, useState } from "react";
import { apiFetch, asArray, DEFAULT_EXPLORER_BASE, getExplorerBase, safeJson } from "./api";
import {
  buildCircuitBreakerPayload,
  computeDailyUtilization,
  formatFxRate,
  formatUsdcUnits,
  formatWonUnits,
  roleKeysIsolated,
  shortHex,
  swapStateMeta,
  type ExchangeOverview,
  type ExplorerExchangeResponse,
} from "./exchangeOpsLogic";

export * from "./exchangeOpsLogic";

function formatTime(iso: string | undefined): string {
  if (!iso || !Number.isFinite(Date.parse(iso))) return "-";
  return new Date(iso).toLocaleString("ko-KR");
}

function normalizeExchangeOverview(raw: Partial<ExchangeOverview> | null): ExchangeOverview {
  return {
    status: raw?.status ?? "ok",
    rate: raw?.rate ?? "0",
    rateSource: raw?.rateSource ?? "Oracle",
    rateUpdatedAt: raw?.rateUpdatedAt ?? "",
    circuitBreaker: {
      providerAddr: raw?.circuitBreaker?.providerAddr ?? "",
      baselineRate: raw?.circuitBreaker?.baselineRate ?? "0",
      currentRate: raw?.circuitBreaker?.currentRate ?? "0",
      deviationBps: raw?.circuitBreaker?.deviationBps ?? 0,
      tripped: Boolean(raw?.circuitBreaker?.tripped),
      ...(raw?.circuitBreaker?.trippedReason ? { trippedReason: raw.circuitBreaker.trippedReason } : {}),
      updatedAt: raw?.circuitBreaker?.updatedAt ?? "",
    },
    roles: {
      quoter: raw?.roles?.quoter ?? "",
      witness: raw?.roles?.witness ?? "",
      relayer: raw?.roles?.relayer ?? "",
    },
    contracts: {
      chargeDeposit: raw?.contracts?.chargeDeposit ?? "",
      sepoliaUsdc: raw?.contracts?.sepoliaUsdc ?? "",
      wonPool: raw?.contracts?.wonPool ?? "",
      wonAsset: raw?.contracts?.wonAsset ?? "",
      returnVault: raw?.contracts?.returnVault ?? "",
      wonRedeem: raw?.contracts?.wonRedeem ?? "",
      rateProvider: raw?.contracts?.rateProvider ?? "",
    },
    liquidity: {
      wonPoolWon: raw?.liquidity?.wonPoolWon ?? "0",
      chargeDepositUsdc: raw?.liquidity?.chargeDepositUsdc ?? "0",
    },
    limits: {
      minWon: raw?.limits?.minWon ?? "0",
      maxWon: raw?.limits?.maxWon ?? "0",
      firstPairMaxWon: raw?.limits?.firstPairMaxWon ?? "0",
      accountDailyWon: raw?.limits?.accountDailyWon ?? "0",
      totalDailyWon: raw?.limits?.totalDailyWon ?? "0",
    },
    forwardOrders: asArray(raw?.forwardOrders),
    reverseOrders: asArray(raw?.reverseOrders),
    discrepancies: asArray(raw?.discrepancies),
  };
}

function normalizeExplorerExchange(raw: Partial<ExplorerExchangeResponse> | null): ExplorerExchangeResponse {
  return {
    deposits: asArray(raw?.deposits),
    redeems: asArray(raw?.redeems),
  };
}

export function ExchangeOps() {
  const [overview, setOverview] = useState<ExchangeOverview>();
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [tripReason, setTripReason] = useState("");
  const [resetBaseline, setResetBaseline] = useState("");
  const [explorerBase, setExplorerBase] = useState(() => getExplorerBase());
  const [explorerData, setExplorerData] = useState<ExplorerExchangeResponse>();
  const [explorerNotice, setExplorerNotice] = useState("");

  const loadOverview = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setNotice("");
    try {
      const reply = await apiFetch("/v2/operations/exchange/overview", { signal });
      if (!reply.ok) {
        throw new Error(reply.status === 404 ? "환전 운영 권한 또는 엔드포인트를 확인할 수 없습니다." : `조회 실패 (HTTP ${reply.status})`);
      }
      const data = await safeJson<Partial<ExchangeOverview>>(reply);
      if (signal?.aborted) return;
      if (!data) throw new Error("환전 현황 응답 형식을 확인할 수 없습니다.");
      setOverview(normalizeExchangeOverview(data));
    } catch (error) {
      if (signal?.aborted) return;
      setNotice(error instanceof Error ? error.message : "환전 현황을 불러오지 못했습니다.");
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void loadOverview(controller.signal);
    return () => controller.abort();
  }, [loadOverview]);

  async function toggleCircuitBreaker(action: "trip" | "reset") {
    setBusy(true);
    setNotice("");
    try {
      const payload = buildCircuitBreakerPayload(action, {
        reason: tripReason,
        baselineRate: resetBaseline,
      });
      const reply = await apiFetch("/v2/operations/exchange/circuit-breaker", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      if (!reply.ok) {
        const errBody = await safeJson<{ detail?: string; error?: string }>(reply);
        throw new Error(errBody?.detail || errBody?.error || `요청 실패 (HTTP ${reply.status})`);
      }
      setTripReason("");
      setResetBaseline("");
      await loadOverview();
      setNotice(action === "trip" ? "서킷 브레이커를 정지(Trip)했습니다. 신규 견적과 예치가 중단됩니다." : "서킷 브레이커를 해제(Reset)했습니다. 환전 견적이 재개됩니다.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "서킷 브레이커 상태를 바꾸지 못했습니다.");
    } finally {
      setBusy(false);
    }
  }

  async function loadExplorer() {
    const base = explorerBase.trim().replace(/\/+$/, "");
    if (!base) {
      setExplorerNotice(`P07 인덱서 주소를 입력한 뒤 조회해 주세요. (예: ${DEFAULT_EXPLORER_BASE})`);
      return;
    }
    setBusy(true);
    setExplorerNotice("");
    try {
      const reply = await apiFetch("/v2/explorer/exchange", undefined, base);
      if (!reply.ok) throw new Error(`P07 조회 실패 (HTTP ${reply.status})`);
      const data = normalizeExplorerExchange(await safeJson<Partial<ExplorerExchangeResponse>>(reply));
      setExplorerData(data);
      setExplorerNotice(`P07 확정 인덱스 조회 완료 · 예치 ${data.deposits.length}건, 역환전 ${data.redeems.length}건`);
    } catch (error) {
      setExplorerData(undefined);
      setExplorerNotice(error instanceof Error ? error.message : "P07 인덱서에 연결할 수 없습니다.");
    } finally {
      setBusy(false);
    }
  }

  const utilization = overview
    ? computeDailyUtilization(overview.forwardOrders, overview.limits.totalDailyWon)
    : undefined;
  const isolated = overview ? roleKeysIsolated(overview.roles) : false;

  return (
    <>
      <header className="spread">
        <h1>환전·유동성 풀 운영</h1>
        <button type="button" className="secondary" disabled={busy || loading} onClick={() => void loadOverview()}>
          새로고침
        </button>
      </header>
      {notice && <p role="status" className="note">{notice}</p>}
      {loading && !overview && <p role="status">환전·유동성 풀 현황을 불러오는 중입니다…</p>}

      {overview && (
        <>
          <section aria-labelledby="fx-breaker-heading">
            <div className="spread">
              <h2 id="fx-breaker-heading">환율 오라클 &amp; 서킷 브레이커</h2>
              <span className={`badge ${overview.circuitBreaker.tripped ? "danger" : "ok"}`}>
                {overview.circuitBreaker.tripped ? "서킷 브레이커 정지됨 (TRIPPED)" : "정상 운영 중 (ACTIVE)"}
              </span>
            </div>
            <div className="metrics-grid">
              <div className="metric-card">
                <span className="metric-label">활성 환율 ({overview.rateSource || "Oracle"})</span>
                <strong className="metric-value amount">{formatFxRate(overview.rate)}</strong>
                <small>갱신: {formatTime(overview.rateUpdatedAt)}</small>
              </div>
              <div className="metric-card">
                <span className="metric-label">기준 환율 / 괴리율</span>
                <strong className="metric-value amount">{formatFxRate(overview.circuitBreaker.baselineRate)}</strong>
                <small>현재 괴리: {overview.circuitBreaker.deviationBps} bps · 공급자 {shortHex(overview.circuitBreaker.providerAddr)}</small>
              </div>
              <div className="metric-card">
                <span className="metric-label">StableNet WonPool 가용 유동성</span>
                <strong className="metric-value amount">{formatWonUnits(overview.liquidity.wonPoolWon)}</strong>
                <small>컨트랙트: {shortHex(overview.contracts.wonPool)}</small>
              </div>
              <div className="metric-card">
                <span className="metric-label">Sepolia ChargeDeposit USDC 잔액</span>
                <strong className="metric-value amount">{formatUsdcUnits(overview.liquidity.chargeDepositUsdc)}</strong>
                <small>컨트랙트: {shortHex(overview.contracts.chargeDeposit)}</small>
              </div>
            </div>

            {utilization && (
              <div className="utilization-box" aria-label="일일 한도 사용률">
                <div className="spread">
                  <span>24시간 누적 환전 사용량: <strong className="amount">{formatWonUnits(utilization.usedWon.toString())}</strong> / <span className="amount">{formatWonUnits(utilization.limitWon.toString())}</span></span>
                  <strong className="amount">{utilization.utilizationPct.toFixed(2)}%</strong>
                </div>
                <progress max={100} value={utilization.utilizationPct} />
                <p className="hint-text">
                  1회 최소 {formatWonUnits(overview.limits.minWon)} · 최대 {formatWonUnits(overview.limits.maxWon)} · 첫 페어 상한 {formatWonUnits(overview.limits.firstPairMaxWon)} · 계정 일일 한도 {formatWonUnits(overview.limits.accountDailyWon)}
                </p>
              </div>
            )}

            {overview.circuitBreaker.tripped && (
              <p role="alert" className="problem">
                <strong>서킷 브레이커 작동 중</strong> · 사유: {overview.circuitBreaker.trippedReason || "운영자 수동 정지"} · 시각: {formatTime(overview.circuitBreaker.updatedAt)}.
                진행 중인 지급은 계속 정산되지만 신규 견적과 예치는 차단됩니다.
              </p>
            )}

            <fieldset>
              <legend>서킷 브레이커 제어</legend>
              {!overview.circuitBreaker.tripped ? (
                <div className="grid">
                  <label>
                    정지 사유 (선택)
                    <input
                      value={tripReason}
                      maxLength={160}
                      placeholder="예: 시세 급변 점검"
                      disabled={busy}
                      onChange={(e) => setTripReason(e.target.value)}
                    />
                  </label>
                  <div className="action-align">
                    <button
                      type="button"
                      className="danger"
                      disabled={busy}
                      onClick={() => void toggleCircuitBreaker("trip")}
                    >
                      서킷 브레이커 정지
                    </button>
                  </div>
                </div>
              ) : (
                <div className="grid">
                  <label>
                    새 기준 환율 (0.01원 단위, 선택 · 예: 140000)
                    <input
                      inputMode="numeric"
                      pattern="[0-9]*"
                      value={resetBaseline}
                      placeholder={overview.circuitBreaker.baselineRate}
                      disabled={busy}
                      onChange={(e) => setResetBaseline(e.target.value.replace(/[^0-9]/g, ""))}
                    />
                  </label>
                  <div className="action-align">
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => void toggleCircuitBreaker("reset")}
                    >
                      서킷 브레이커 해제
                    </button>
                  </div>
                </div>
              )}
            </fieldset>
          </section>

          <section aria-labelledby="forward-swaps-heading">
            <h2 id="forward-swaps-heading">정방향 충전 스왑 (Sepolia USDC → StableNet KRWC) · {overview.forwardOrders.length}건</h2>
            <div className="scroll" tabIndex={0} role="region" aria-label="정방향 스왑 내역">
              <table>
                <thead>
                  <tr>
                    <th scope="col">상태</th>
                    <th scope="col">Deposit ID</th>
                    <th scope="col">보드 주소</th>
                    <th scope="col" className="amount">USDC</th>
                    <th scope="col" className="amount">KRWC</th>
                    <th scope="col">Sepolia Tx</th>
                    <th scope="col">StableNet Tx</th>
                    <th scope="col">갱신 시각</th>
                  </tr>
                </thead>
                <tbody>
                  {overview.forwardOrders.length === 0 ? (
                    <tr><td colSpan={8}>아직 정방향 충전 스왑 내역이 없습니다.</td></tr>
                  ) : (
                    overview.forwardOrders.map((order) => {
                      const badge = swapStateMeta(order.state);
                      return (
                        <tr key={order.depositId}>
                          <td><span className={`badge ${badge.tone}`}>{badge.code} · {badge.label}</span></td>
                          <td title={order.depositId}><code>{shortHex(order.depositId)}</code></td>
                          <td title={order.boardAddr}><code>{shortHex(order.boardAddr)}</code></td>
                          <td className="amount">{formatUsdcUnits(order.usdcAmount)}</td>
                          <td className="amount">{formatWonUnits(order.wonAmount)}</td>
                          <td title={order.txHash11155111 || ""}><code>{shortHex(order.txHash11155111)}</code></td>
                          <td title={order.txHash8283 || ""}><code>{shortHex(order.txHash8283)}</code></td>
                          <td>{formatTime(order.updatedAt)}</td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
          </section>

          <section aria-labelledby="reverse-swaps-heading">
            <h2 id="reverse-swaps-heading">역방향 출국 환전 스왑 (StableNet KRWC → Sepolia USDC) · {overview.reverseOrders.length}건</h2>
            <div className="scroll" tabIndex={0} role="region" aria-label="역방향 스왑 내역">
              <table>
                <thead>
                  <tr>
                    <th scope="col">상태</th>
                    <th scope="col">Redeem ID</th>
                    <th scope="col">수취 주소 (Sepolia)</th>
                    <th scope="col" className="amount">반납 KRWC</th>
                    <th scope="col" className="amount">상환 USDC</th>
                    <th scope="col">StableNet Tx</th>
                    <th scope="col">Sepolia Tx</th>
                    <th scope="col">갱신 시각</th>
                  </tr>
                </thead>
                <tbody>
                  {overview.reverseOrders.length === 0 ? (
                    <tr><td colSpan={8}>아직 역방향 출국 환전 내역이 없습니다.</td></tr>
                  ) : (
                    overview.reverseOrders.map((order) => {
                      const badge = swapStateMeta(order.state);
                      return (
                        <tr key={order.redeemId}>
                          <td><span className={`badge ${badge.tone}`}>{badge.code} · {badge.label}</span></td>
                          <td title={order.redeemId}><code>{shortHex(order.redeemId)}</code></td>
                          <td title={order.beneficiaryAddr}><code>{shortHex(order.beneficiaryAddr)}</code></td>
                          <td className="amount">{formatWonUnits(order.wonAmount)}</td>
                          <td className="amount">{formatUsdcUnits(order.usdcAmount)}</td>
                          <td title={order.txHash8283 || ""}><code>{shortHex(order.txHash8283)}</code></td>
                          <td title={order.txHash11155111 || ""}><code>{shortHex(order.txHash11155111)}</code></td>
                          <td>{formatTime(order.updatedAt)}</td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
          </section>

          <section aria-labelledby="reconciler-roles-heading">
            <h2 id="reconciler-roles-heading">키 격리 상태 &amp; Reconciler 불일치 감지</h2>
            <p>
              역할 키 격리 검증:{" "}
              <strong className={`badge ${isolated ? "ok" : "danger"}`}>
                {isolated ? "격리됨 (Quoter ≠ Witness ≠ Relayer)" : "키 격리 확인 필요"}
              </strong>
            </p>
            <dl className="totals">
              <dt>Quoter</dt><dd><code>{overview.roles.quoter}</code></dd>
              <dt>Witness</dt><dd><code>{overview.roles.witness}</code></dd>
              <dt>Relayer</dt><dd><code>{overview.roles.relayer}</code></dd>
              <dt>WonReturnVault (8283)</dt><dd><code>{overview.contracts.returnVault}</code></dd>
              <dt>WonRedeem (11155111)</dt><dd><code>{overview.contracts.wonRedeem}</code></dd>
            </dl>
            {overview.discrepancies.length === 0 ? (
              <p className="hint-text">현재 감지된 정산 불일치(Discrepancy)가 없습니다.</p>
            ) : (
              <ul className="live" aria-label="Reconciler 불일치 목록">
                {overview.discrepancies.map((d) => (
                  <li key={`${d.direction}-${d.orderId}`}>
                    <span className="badge danger">{d.direction} · {d.state}</span>
                    <code>{shortHex(d.orderId)}</code>
                    <span>{d.reason}</span>
                    <small>지연 {d.ageSeconds}초</small>
                  </li>
                ))}
              </ul>
            )}
          </section>

          <section aria-labelledby="p07-explorer-heading">
            <h2 id="p07-explorer-heading">P07 체인뷰 확정 환전 인덱스 (선택)</h2>
            <div className="grid">
              <label>
                P07 인덱서 URL (선택)
                <input
                  value={explorerBase}
                  placeholder="http://127.0.0.1:8081"
                  disabled={busy}
                  onChange={(e) => setExplorerBase(e.target.value)}
                />
              </label>
              <div className="action-align">
                <button type="button" className="secondary" disabled={busy} onClick={() => void loadExplorer()}>
                  P07 확정 인덱스 조회
                </button>
              </div>
            </div>
            {explorerNotice && <p role="status">{explorerNotice}</p>}
            {explorerData && (
              <p>
                확정 예치 <strong>{explorerData.deposits.length}건</strong> · 확정 역환전 <strong>{explorerData.redeems.length}건</strong>
              </p>
            )}
          </section>
        </>
      )}
    </>
  );
}
