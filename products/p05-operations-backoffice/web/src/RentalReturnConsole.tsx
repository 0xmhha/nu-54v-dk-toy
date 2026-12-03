import { useCallback, useEffect, useMemo, useState } from "react";
import { apiFetch, asArray, safeJson } from "./api";
import { useAuthorizedBranches } from "./BranchPicker";
import { formatUsdcUnits, formatWonUnits, shortHex } from "./exchangeOpsLogic";
import {
  buildRedeemWipePayload,
  buildWipeAuthPayload,
  inspectWipeAttestationHex,
  isValidOperatorWipeBundle,
  parseMobileWipeAttestationBundle,
  rentalStateMeta,
  type RentalRedeemRecord,
  type RentalWipeAuthBundle,
} from "./rentalReturnLogic";

export * from "./rentalReturnLogic";

function formatTime(iso: string | undefined): string {
  if (!iso || !Number.isFinite(Date.parse(iso))) return "-";
  return new Date(iso).toLocaleString("ko-KR");
}

function makeUuid(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  return "00000000-0000-4000-8000-000000000099";
}

function makeRandomHex32(): string {
  const bytes = new Uint8Array(32);
  if (typeof crypto !== "undefined" && typeof crypto.getRandomValues === "function") {
    crypto.getRandomValues(bytes);
  } else {
    bytes.fill(0x5a);
  }
  return "0x" + Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}

export function RentalReturnConsole({
  initialBranch = "",
  initialDevice = "",
  initialGeneration = "1",
  embedded = false,
}: {
  initialBranch?: string;
  initialDevice?: string;
  initialGeneration?: string;
  embedded?: boolean;
}) {
  const branches = useAuthorizedBranches("operator");
  const [branchId, setBranchId] = useState(initialBranch);
  const [deviceId, setDeviceId] = useState(initialDevice || "00000000-0000-4000-8000-000000000010");
  const [assignmentId, setAssignmentId] = useState(() => makeUuid());
  const [generation, setGeneration] = useState(initialGeneration || "1");
  const [boardAddr, setBoardAddr] = useState("");
  const [returnEvmAddr, setReturnEvmAddr] = useState("");
  const [residualWonAmount, setResidualWonAmount] = useState("");
  const [originDepositId, setOriginDepositId] = useState("");
  const [validAfter, setValidAfter] = useState("");
  const [validBefore, setValidBefore] = useState("");
  const [authNonce, setAuthNonce] = useState("");
  const [eip3009AuthSig, setEip3009AuthSig] = useState("");
  const [hwUidHex, setHwUidHex] = useState("");
  const [issuedWipeAuth, setIssuedWipeAuth] = useState<RentalWipeAuthBundle>();
  const [wipeAuthBusy, setWipeAuthBusy] = useState(false);
  const [wipeAuthCopied, setWipeAuthCopied] = useState(false);
  const [wipeNonce, setWipeNonce] = useState("");
  const [wipeAttestationHex, setWipeAttestationHex] = useState("");

  const [settlements, setSettlements] = useState<RentalRedeemRecord[]>([]);
  const [lastResult, setLastResult] = useState<RentalRedeemRecord>();
  const [confirming, setConfirming] = useState<{ path: string; payload: Record<string, unknown> }>();
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [errorText, setErrorText] = useState("");

  useEffect(() => {
    if (!branchId && branches.length > 0) {
      setBranchId(branches[0].id);
    }
  }, [branchId, branches]);

  const loadSettlements = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setErrorText("");
    try {
      const query = branchId ? `?branchId=${encodeURIComponent(branchId)}` : "";
      const reply = await apiFetch(`/v2/operations/rental/redeem-wipes${query}`, { signal });
      if (!reply.ok) {
        throw new Error(reply.status === 404 ? "대여 반납 정산 권한 또는 엔드포인트를 확인할 수 없습니다." : `조회 실패 (HTTP ${reply.status})`);
      }
      const data = await safeJson<{ settlements?: RentalRedeemRecord[] }>(reply);
      if (signal?.aborted) return;
      setSettlements(asArray<RentalRedeemRecord>(data?.settlements));
    } catch (error) {
      if (signal?.aborted) return;
      setErrorText(error instanceof Error ? error.message : "대여 반납 정산 목록을 불러오지 못했습니다.");
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, [branchId]);

  useEffect(() => {
    const controller = new AbortController();
    void loadSettlements(controller.signal);
    return () => controller.abort();
  }, [loadSettlements]);

  const wipeInspection = useMemo(() => {
    if (!wipeAttestationHex.trim()) return undefined;
    const genNum = /^[1-9][0-9]*$/.test(generation.trim()) ? BigInt(generation.trim()) : undefined;
    return inspectWipeAttestationHex(wipeAttestationHex, genNum);
  }, [wipeAttestationHex, generation]);

  const builtWipeAuth = useMemo(
    () =>
      buildWipeAuthPayload({
        branchId,
        deviceId,
        assignmentId,
        generation,
        hwUidHex,
        boardAddr,
      }),
    [branchId, deviceId, assignmentId, generation, hwUidHex, boardAddr]
  );

  const built = useMemo(
    () =>
      buildRedeemWipePayload({
        branchId,
        deviceId,
        assignmentId,
        generation,
        boardAddr,
        returnEvmAddr,
        residualWonAmount,
        originDepositId,
        validAfter,
        validBefore,
        authNonce,
        eip3009AuthSig,
        wipeNonce,
        wipeAttestationHex,
      }),
    [
      branchId,
      deviceId,
      assignmentId,
      generation,
      boardAddr,
      returnEvmAddr,
      residualWonAmount,
      originDepositId,
      validAfter,
      validBefore,
      authNonce,
      eip3009AuthSig,
      wipeNonce,
      wipeAttestationHex,
    ]
  );

  async function issueWipeAuthorization() {
    setErrorText("");
    setNotice("");
    setWipeAuthCopied(false);
    if (builtWipeAuth.error || !builtWipeAuth.path || !builtWipeAuth.payload) {
      setErrorText(builtWipeAuth.error ?? "초기화 권한 발급 입력값을 확인하세요.");
      return;
    }
    setWipeAuthBusy(true);
    try {
      const reply = await apiFetch(builtWipeAuth.path, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(builtWipeAuth.payload),
      });
      const data = await safeJson<{
        status?: string;
        error?: string;
        detail?: string;
        branchId?: string;
        deviceId?: string;
        assignmentId?: string;
        generation?: number;
        hwUidHex?: string;
        wipeNonce?: string;
        operatorWipeSigHex?: string;
        expiresAt?: string;
      }>(reply);
      if (!reply.ok || !isValidOperatorWipeBundle(data)) {
        throw new Error(data?.detail || data?.error || `초기화 권한 발급 실패 (HTTP ${reply.status})`);
      }
      setIssuedWipeAuth(data);
      setWipeNonce(data.wipeNonce);
      setNotice("운영자 0x8d 초기화 서명 번들이 발급되었습니다. 모바일 앱으로 전달 후 128B 증명을 붙여넣으세요.");
    } catch (error) {
      setErrorText(error instanceof Error ? error.message : "초기화 권한을 발급하지 못했습니다.");
    } finally {
      setWipeAuthBusy(false);
    }
  }

  async function copyIssuedWipeAuth() {
    if (!issuedWipeAuth) return;
    const bundleJson = JSON.stringify(
      {
        assignmentId: issuedWipeAuth.assignmentId ?? assignmentId,
        generation: issuedWipeAuth.generation ?? Number(generation),
        hwUidHex: issuedWipeAuth.hwUidHex ?? hwUidHex,
        wipeNonce: issuedWipeAuth.wipeNonce,
        operatorWipeSigHex: issuedWipeAuth.operatorWipeSigHex,
        expiresAt: issuedWipeAuth.expiresAt,
      },
      null,
      2
    );
    try {
      if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(bundleJson);
        setWipeAuthCopied(true);
      } else {
        setErrorText("클립보드 API를 사용할 수 없습니다. 아래 JSON을 직접 복사하세요.");
      }
    } catch {
      setErrorText("클립보드 복사에 실패했습니다. 아래 JSON을 직접 복사하세요.");
    }
  }

  function handleWipeAttestationInput(rawValue: string) {
    if (rawValue.trim().startsWith("{")) {
      const parsed = parseMobileWipeAttestationBundle(rawValue);
      if (parsed.error) {
        setErrorText(parsed.error);
        setWipeAttestationHex(rawValue);
        return;
      }
      setErrorText("");
      if (parsed.assignmentId) setAssignmentId(parsed.assignmentId);
      if (parsed.generation) setGeneration(parsed.generation);
      if (parsed.wipeNonce) setWipeNonce(parsed.wipeNonce);
      if (parsed.wipeAttestationHex) setWipeAttestationHex(parsed.wipeAttestationHex);
      return;
    }
    setWipeAttestationHex(rawValue);
  }

  async function executeRedeemWipe() {
    if (!confirming) return;
    setBusy(true);
    setNotice("");
    setErrorText("");
    try {
      const reply = await apiFetch(confirming.path, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(confirming.payload),
      });
      const data = await safeJson<{
        status?: string;
        error?: string;
        detail?: string;
        settlement?: RentalRedeemRecord;
      }>(reply);
      if (!reply.ok) {
        if (data?.settlement) setLastResult(data.settlement);
        throw new Error(data?.detail || data?.error || `반납·초기화 실패 (HTTP ${reply.status})`);
      }
      if (data?.settlement) setLastResult(data.settlement);
      setConfirming(undefined);
      setNotice("대여 기기 반납·잔액 역환전·초기화 확정이 기록되었습니다.");
      await loadSettlements();
    } catch (error) {
      setErrorText(error instanceof Error ? error.message : "반납·초기화 확정을 처리하지 못했습니다.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <header className="spread">
        {embedded ? <h2>v3 대여 기기 반납·역환전·초기화 콘솔</h2> : <h1>대여 기기 반납·역환전·초기화 콘솔</h1>}
        <button type="button" className="secondary" disabled={busy || loading} onClick={() => void loadSettlements()}>
          목록 새로고침
        </button>
      </header>

      {notice && <p role="status" className="handed">{notice}</p>}
      {errorText && <p role="alert" className="problem">{errorText}</p>}

      <section aria-labelledby="rental-return-list-heading">
        <h2 id="rental-return-list-heading">반납·역환전·초기화 정산 현황 ({settlements.length}건)</h2>
        {loading && settlements.length === 0 ? (
          <p role="status">정산 현황을 불러오는 중입니다…</p>
        ) : settlements.length === 0 ? (
          <p className="hint-text">아직 기록된 v3 대여 기기 반납·역환전·초기화 정산이 없습니다. 아래에서 반납 확정을 실행하세요.</p>
        ) : (
          <div className="scroll" tabIndex={0} role="region" aria-label="대여 반납 정산 표">
            <table>
              <thead>
                <tr>
                  <th scope="col">상태</th>
                  <th scope="col">기기 / 세대</th>
                  <th scope="col">미결 주문</th>
                  <th scope="col" className="amount">잔여 KRWC</th>
                  <th scope="col" className="amount">상환 USDC</th>
                  <th scope="col">반환 Sepolia 주소</th>
                  <th scope="col">역환전 Tx (8283 / 11155111)</th>
                  <th scope="col">0x8d 초기화 증명</th>
                  <th scope="col">갱신 시각</th>
                </tr>
              </thead>
              <tbody>
                {settlements.map((rec) => {
                  const st = rentalStateMeta(rec.state);
                  return (
                    <tr key={rec.assignmentId}>
                      <td><span className={`badge ${st.tone}`}>{st.label}</span></td>
                      <td>
                        <code>{shortHex(rec.deviceId, 8, 6)}</code> · G-{rec.generation}
                        <br />
                        <small title={rec.boardAddr}>보드 {shortHex(rec.boardAddr)}</small>
                      </td>
                      <td>
                        <span className={`badge ${rec.openOrders === 0 ? "ok" : "danger"}`}>
                          {rec.openOrders === 0 ? "미결 0건 확인" : `미결 ${rec.openOrders}건`}
                        </span>
                      </td>
                      <td className="amount">{formatWonUnits(rec.remainingKrwc)}</td>
                      <td className="amount">{formatUsdcUnits(rec.usdcRedeemed)}</td>
                      <td title={rec.returnEvmAddr || ""}><code>{shortHex(rec.returnEvmAddr)}</code></td>
                      <td>
                        <small>8283: <code>{shortHex(rec.txHash8283)}</code></small>
                        <br />
                        <small>Sepolia: <code>{shortHex(rec.txHash11155111)}</code></small>
                      </td>
                      <td>
                        <span className={`badge ${rec.wipeVerified ? "ok" : "warn"}`}>
                          {rec.wipeVerified ? "0x8d 증명 검증됨" : "증명 대기"}
                        </span>
                        {rec.wipeProofDigest && (
                          <>
                            <br />
                            <small title={rec.wipeProofDigest}><code>{shortHex(rec.wipeProofDigest)}</code></small>
                          </>
                        )}
                      </td>
                      <td>{formatTime(rec.updatedAt)}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {lastResult && (
        <section aria-label="최근 반납·초기화 실행 결과" className={lastResult.wipeVerified ? "handed" : "note"}>
          <h3>최근 반납·초기화 결과 · {rentalStateMeta(lastResult.state).label}</h3>
          <dl className="totals">
            <dt>배정 ID</dt><dd><code>{lastResult.assignmentId}</code></dd>
            <dt>미결 주문 수</dt><dd>{lastResult.openOrders}건</dd>
            <dt>서버 검증 잔여 KRWC</dt><dd className="amount"><strong>{formatWonUnits(lastResult.remainingKrwc)}</strong> (<code>{lastResult.remainingKrwc}</code>)</dd>
            <dt>상환 USDC</dt><dd className="amount">{formatUsdcUnits(lastResult.usdcRedeemed)}</dd>
            <dt>0x8d 초기화 검증</dt><dd>{lastResult.wipeVerified ? `검증 완료 (${shortHex(lastResult.wipeProofDigest)})` : "미검증"}</dd>
          </dl>
        </section>
      )}

      <section aria-labelledby="redeem-wipe-form-heading">
        <h2 id="redeem-wipe-form-heading">반납·잔액 역환전·초기화 확정 요청</h2>
        <p>미결 주문이 0건인 반납 기기에 대해 잔여 KRWC 역환전 및 보드 <code>0x8d</code> 128바이트 공장 초기화 증명을 검증·기록합니다.</p>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setErrorText("");
            if (built.error || !built.path || !built.payload) {
              setErrorText(built.error ?? "입력값을 확인하세요.");
              return;
            }
            setConfirming({ path: built.path, payload: built.payload });
          }}
        >
          <fieldset disabled={busy}>
            <legend>반납 대상 기기 정보</legend>
            <div className="grid">
              <label>
                지점 참조 (Branch UUID)
                <input value={branchId} maxLength={36} required onChange={(e) => setBranchId(e.target.value)} />
              </label>
              <label>
                기기 ID (Device ID)
                <input value={deviceId} maxLength={120} required onChange={(e) => setDeviceId(e.target.value)} />
              </label>
              <label>
                대여 세대 (Generation)
                <input
                  inputMode="numeric"
                  pattern="[1-9][0-9]*"
                  value={generation}
                  required
                  onChange={(e) => setGeneration(e.target.value.replace(/[^0-9]/g, ""))}
                />
              </label>
              <label>
                대여 배정 ID (Assignment UUID)
                <input value={assignmentId} maxLength={36} required onChange={(e) => setAssignmentId(e.target.value)} />
              </label>
            </div>
            <button type="button" className="quiet" onClick={() => setAssignmentId(makeUuid())}>
              새 배정 ID 생성
            </button>

            <div className="grid">
              <label>
                하드월렛 보드 주소 (0x...)
                <input
                  value={boardAddr}
                  maxLength={42}
                  required
                  placeholder="0x..."
                  onChange={(e) => setBoardAddr(e.target.value)}
                />
              </label>
              <label>
                반환 목적지 Sepolia 주소 (0x...)
                <input
                  value={returnEvmAddr}
                  maxLength={42}
                  placeholder="0x..."
                  onChange={(e) => setReturnEvmAddr(e.target.value)}
                />
              </label>
              <label>
                잔여 KRWC 예상치 검증 (선택, 비워두면 서버가 온체인 잔액 조회)
                <input
                  inputMode="numeric"
                  pattern="[0-9]*"
                  placeholder="비워두면 서버 온체인 조회"
                  value={residualWonAmount}
                  onChange={(e) => setResidualWonAmount(e.target.value.replace(/[^0-9]/g, ""))}
                />
              </label>
            </div>

            {(residualWonAmount.trim() === "" || (/^[0-9]+$/.test(residualWonAmount.trim()) && BigInt(residualWonAmount.trim()) > 0n)) && (
              <fieldset>
                <legend>
                  {residualWonAmount.trim() === ""
                    ? "0x87 EIP-3009 역환전 승인 정보 (온체인 잔여 KRWC > 0이면 필수, 0이면 선택)"
                    : "0x87 EIP-3009 역환전 승인 정보 (잔여 KRWC > 0)"}
                </legend>
                <p className="hint-text">
                  {residualWonAmount.trim() === ""
                    ? "비워두면 서버가 온체인 잔여 KRWC를 조회합니다. 온체인 잔액이 0보다 크면 0x87 EIP-3009 승인이 필수이며, 0이면 비워둘 수 있습니다."
                    : `잔여액 ${formatWonUnits(residualWonAmount.trim())}을(를) Sepolia USDC로 역환전합니다.`}
                </p>
                <div className="grid">
                  <label>
                    원본 예치 ID (선택, 32B hex)
                    <input value={originDepositId} placeholder="0x..." onChange={(e) => setOriginDepositId(e.target.value)} />
                  </label>
                  <label>
                    authNonce (32B hex)
                    <input value={authNonce} placeholder="0x..." onChange={(e) => setAuthNonce(e.target.value)} />
                  </label>
                  <label>
                    validAfter (Unix 초, 선택)
                    <input inputMode="numeric" value={validAfter} onChange={(e) => setValidAfter(e.target.value.replace(/[^0-9]/g, ""))} />
                  </label>
                  <label>
                    validBefore (Unix 초, 선택)
                    <input inputMode="numeric" value={validBefore} onChange={(e) => setValidBefore(e.target.value.replace(/[^0-9]/g, ""))} />
                  </label>
                </div>
                <label>
                  0x87 EIP-3009 서명 (65B hex)
                  <textarea rows={2} value={eip3009AuthSig} placeholder="0x..." onChange={(e) => setEip3009AuthSig(e.target.value)} />
                </label>
              </fieldset>
            )}

            <label>
              하드웨어 UID (16B hex, 운영자 0x8d 초기화 권한 발급용)
              <input
                value={hwUidHex}
                maxLength={34}
                placeholder="0x00112233445566778899aabbccddeeff"
                onChange={(e) => setHwUidHex(e.target.value)}
              />
            </label>
            <button
              type="button"
              className="secondary"
              disabled={busy || wipeAuthBusy || Boolean(builtWipeAuth.error)}
              onClick={() => void issueWipeAuthorization()}
            >
              {wipeAuthBusy ? "초기화 권한 발급 중…" : "운영자 0x8d 초기화 권한 발급 (Wipe Auth)"}
            </button>
            {issuedWipeAuth && (
              <div className="handed" role="region" aria-label="발급된 0x8d 초기화 권한 번들">
                <p>
                  <strong>0x8d 초기화 권한 발급 완료</strong> · 만료 <code>{formatTime(issuedWipeAuth.expiresAt)}</code>
                </p>
                <textarea
                  readOnly
                  rows={4}
                  aria-label="운영자 초기화 서명 JSON 번들"
                  value={JSON.stringify(
                    {
                      assignmentId: issuedWipeAuth.assignmentId ?? assignmentId,
                      generation: issuedWipeAuth.generation ?? Number(generation),
                      hwUidHex: issuedWipeAuth.hwUidHex ?? hwUidHex,
                      wipeNonce: issuedWipeAuth.wipeNonce,
                      operatorWipeSigHex: issuedWipeAuth.operatorWipeSigHex,
                      expiresAt: issuedWipeAuth.expiresAt,
                    },
                    null,
                    2
                  )}
                />
                <button type="button" className="quiet" onClick={() => void copyIssuedWipeAuth()}>
                  {wipeAuthCopied ? "서명 번들 복사됨" : "서명 번들 JSON 복사"}
                </button>
              </div>
            )}

            <label>
              0x8d Wipe Nonce (32B hex, 초기화 증명 검증 시 리플레이 방지 필수)
              <input
                value={wipeNonce}
                maxLength={66}
                placeholder="0x..."
                onChange={(e) => setWipeNonce(e.target.value)}
              />
            </label>
            <button type="button" className="quiet" onClick={() => setWipeNonce(makeRandomHex32())}>
              새 Wipe Nonce 생성
            </button>

            <label>
              0x8d 128바이트 공장 초기화 증명 Hex 또는 모바일 JSON 번들
              <textarea
                rows={3}
                value={wipeAttestationHex}
                placeholder="0x8d040001... 또는 {&quot;wipeNonce&quot;:...,&quot;wipeAttestationHex&quot;:...}"
                onChange={(e) => handleWipeAttestationInput(e.target.value)}
              />
            </label>
            {wipeInspection && (
              <p className={wipeInspection.valid ? "handed" : "problem"} role="status">
                {wipeInspection.valid
                  ? `0x8d 초기화 증명 형식 확인됨 · 모드 FACTORY(0x00) · zeroized=1 · 세대 G-${wipeInspection.rentalGen?.toString()} · HW UID ${shortHex(wipeInspection.hwUidHex)}`
                  : wipeInspection.error}
              </p>
            )}

            <button type="submit" disabled={busy || Boolean(built.error)}>
              반납·잔액 역환전·초기화 확정 검토
            </button>
            {built.error && <p className="hint-text">{built.error}</p>}
          </fieldset>
        </form>

        {confirming && (
          <section role="alertdialog" aria-label="반납·초기화 최종 확인" className="confirm">
            <h3>반납·잔액 역환전·초기화를 확정할까요?</h3>
            <p>
              지점 <code>{branchId}</code> · 기기 <code>{deviceId}</code> (G-{generation}) · 잔여 KRWC{" "}
              <strong>{residualWonAmount.trim() ? formatWonUnits(residualWonAmount.trim()) : "서버 온체인 잔액 조회"}</strong>
              {wipeAttestationHex.trim() ? " · 0x8d 공장 초기화 증명 포함" : ""}
            </p>
            <button type="button" disabled={busy} onClick={() => void executeRedeemWipe()}>
              반납·역환전·초기화 확정
            </button>
            <button type="button" className="secondary" disabled={busy} onClick={() => setConfirming(undefined)}>
              취소
            </button>
          </section>
        )}
      </section>
    </>
  );
}
