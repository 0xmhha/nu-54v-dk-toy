import { useCallback, useEffect, useMemo, useState } from "react";
import { apiFetch, asArray, safeJson } from "./api";
import {
  buildTicketActionPayload,
  senderRoleLabel,
  sortTicketsByPriority,
  SUPPORT_PLAYBOOKS,
  supportCategoryLabel,
  supportSeverityMeta,
  supportSourceLabel,
  supportStatusLabel,
  type SupportAction,
  type SupportTicket,
} from "./supportQueueLogic";

export * from "./supportQueueLogic";

function formatTime(iso: string | undefined): string {
  if (!iso || !Number.isFinite(Date.parse(iso))) return "-";
  return new Date(iso).toLocaleString("ko-KR");
}

function normalizeTicket(ticket: SupportTicket): SupportTicket {
  return {
    ...ticket,
    subjectAlias: ticket.subjectAlias || "traveler",
    messages: asArray(ticket.messages),
  };
}

export function SupportQueue({ initialBranch = "" }: { initialBranch?: string }) {
  const [tickets, setTickets] = useState<SupportTicket[]>([]);
  const [statusFilter, setStatusFilter] = useState("");
  const [selectedId, setSelectedId] = useState("");
  const [replyBody, setReplyBody] = useState("");
  const [playbook, setPlaybook] = useState(SUPPORT_PLAYBOOKS[0].id);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");

  const loadTickets = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setNotice("");
    try {
      const params = new URLSearchParams();
      if (statusFilter) params.set("status", statusFilter);
      if (initialBranch) params.set("branchId", initialBranch);
      const query = params.toString();
      const reply = await apiFetch(`/v2/operations/support/tickets${query ? `?${query}` : ""}`, { signal });
      if (!reply.ok) {
        throw new Error(reply.status === 404 ? "상담 큐 권한 또는 엔드포인트를 확인할 수 없습니다." : `조회 실패 (HTTP ${reply.status})`);
      }
      const data = await safeJson<{ tickets?: SupportTicket[] }>(reply);
      if (signal?.aborted) return;
      const list = sortTicketsByPriority(asArray<SupportTicket>(data?.tickets).map(normalizeTicket));
      setTickets(list);
      setSelectedId((prev) => (list.some((t) => t.id === prev) ? prev : list[0]?.id ?? ""));
    } catch (error) {
      if (signal?.aborted) return;
      setNotice(error instanceof Error ? error.message : "상담 에스컬레이션 목록을 불러오지 못했습니다.");
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, [initialBranch, statusFilter]);

  useEffect(() => {
    const controller = new AbortController();
    void loadTickets(controller.signal);
    return () => controller.abort();
  }, [loadTickets]);

  const selected = useMemo(
    () => tickets.find((t) => t.id === selectedId),
    [tickets, selectedId]
  );

  useEffect(() => {
    if (selected?.resolutionPlaybook) {
      setPlaybook(selected.resolutionPlaybook);
    }
  }, [selected?.id, selected?.resolutionPlaybook]);

  async function act(action: SupportAction) {
    if (!selected) return;
    const built = buildTicketActionPayload(action, {
      body: action === "reply" || action === "resolve" ? replyBody : undefined,
      playbook: action === "triage" || action === "resolve" || action === "close" ? playbook : undefined,
    });
    if (built.error || !built.payload) {
      setNotice(built.error ?? "요청을 확인하세요.");
      return;
    }
    setBusy(true);
    setNotice("");
    try {
      const reply = await apiFetch(`/v2/operations/support/tickets/${encodeURIComponent(selected.id)}/action`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(built.payload),
      });
      if (!reply.ok) {
        const errBody = await safeJson<{ error?: string }>(reply);
        throw new Error(errBody?.error || `작업 실패 (HTTP ${reply.status})`);
      }
      const data = await safeJson<{ ticket?: SupportTicket }>(reply);
      if (!data?.ticket) {
        await loadTickets();
      } else {
        const updated = normalizeTicket(data.ticket);
        setTickets((prev) =>
          sortTicketsByPriority(prev.map((item) => (item.id === updated.id ? updated : item)))
        );
        setSelectedId(updated.id);
      }
      if (action === "reply" || action === "resolve") setReplyBody("");
      const actionText: Record<SupportAction, string> = {
        assign: "상담원 배정을 완료했습니다.",
        triage: "티켓 분류를 저장했습니다.",
        reply: "관광객에게 답변을 전송했습니다.",
        resolve: "티켓을 해결 완료 처리했습니다.",
        close: "티켓을 종료했습니다.",
      };
      setNotice(actionText[action]);
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "상담 티켓을 갱신하지 못했습니다.");
    } finally {
      setBusy(false);
    }
  }

  const openCount = tickets.filter((t) => t.status === "open").length;
  const emergencyCount = tickets.filter(
    (t) => supportSeverityMeta(t.severity).emergency && t.status !== "resolved" && t.status !== "closed"
  ).length;
  const inProgressCount = tickets.filter((t) => t.status === "triaging" || t.status === "in_progress").length;
  const resolvedCount = tickets.filter((t) => t.status === "resolved" || t.status === "closed").length;

  return (
    <>
      <header className="spread">
        <h1>관광객 실시간 상담·에스컬레이션 큐</h1>
        <div>
          <select
            aria-label="티켓 상태 필터"
            value={statusFilter}
            disabled={loading || busy}
            onChange={(e) => setStatusFilter(e.target.value)}
            style={{ display: "inline-block", width: "auto", marginRight: "0.5rem" }}
          >
            <option value="">전체 상태</option>
            <option value="open">접수됨 (Open)</option>
            <option value="triaging">분류 중 (Triaging)</option>
            <option value="in_progress">처리 중 (In Progress)</option>
            <option value="resolved">해결 완료 (Resolved)</option>
            <option value="closed">종료됨 (Closed)</option>
          </select>
          <button type="button" className="secondary" disabled={loading || busy} onClick={() => void loadTickets()}>
            새로고침
          </button>
        </div>
      </header>

      <div className="metrics-grid" aria-label="상담 큐 요약">
        <div className="metric-card">
          <span className="metric-label">신규 접수 (Open)</span>
          <strong className="metric-value amount">{openCount}건</strong>
        </div>
        <div className="metric-card">
          <span className="metric-label">긴급 (High / Critical)</span>
          <strong className={`metric-value amount ${emergencyCount > 0 ? "text-danger" : ""}`}>{emergencyCount}건</strong>
        </div>
        <div className="metric-card">
          <span className="metric-label">처리 중</span>
          <strong className="metric-value amount">{inProgressCount}건</strong>
        </div>
        <div className="metric-card">
          <span className="metric-label">해결·종료</span>
          <strong className="metric-value amount">{resolvedCount}건</strong>
        </div>
      </div>

      {notice && <p role="status" className="note">{notice}</p>}
      {loading && tickets.length === 0 && <p role="status">상담 티켓을 불러오는 중입니다…</p>}

      <div className="support-layout">
        <section aria-labelledby="ticket-list-heading">
          <h2 id="ticket-list-heading">에스컬레이션 대기열 ({tickets.length}건)</h2>
          {tickets.length === 0 ? (
            <p className="hint-text">표시할 상담 에스컬레이션 티켓이 없습니다.</p>
          ) : (
            <ul className="live ticket-list" aria-label="상담 티켓 목록">
              {tickets.map((ticket) => {
                const sev = supportSeverityMeta(ticket.severity);
                const isSelected = ticket.id === selected?.id;
                const latestMsg = ticket.messages[ticket.messages.length - 1];
                return (
                  <li
                    key={ticket.id}
                    className={`ticket-item ${isSelected ? "selected" : ""} ${sev.emergency && ticket.status !== "resolved" && ticket.status !== "closed" ? "emergency" : ""}`}
                  >
                    <button
                      type="button"
                      className="ticket-select-btn"
                      aria-pressed={isSelected}
                      onClick={() => setSelectedId(ticket.id)}
                    >
                      <div className="spread">
                        <strong>{ticket.subjectAlias}</strong>
                        <span className={`badge ${sev.tone}`}>{sev.label}</span>
                      </div>
                      <div className="badge-row">
                        <span className="badge neutral">{supportCategoryLabel(ticket.category)}</span>
                        <span className="badge neutral">{supportSourceLabel(ticket.sourceProduct)}</span>
                        <span className={`badge ${ticket.status === "resolved" || ticket.status === "closed" ? "ok" : "warn"}`}>
                          {supportStatusLabel(ticket.status)}
                        </span>
                      </div>
                      {latestMsg && <p className="ticket-preview">{latestMsg.body}</p>}
                      <small>{formatTime(ticket.updatedAt)}</small>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </section>

        <section aria-labelledby="ticket-detail-heading">
          <h2 id="ticket-detail-heading">상담 상세 &amp; 운영자 조치</h2>
          {!selected ? (
            <p className="hint-text">왼쪽 대기열에서 티켓을 선택해 상세 내용과 대화 이력을 확인하세요.</p>
          ) : (
            <>
              <div className="spread">
                <div>
                  <strong>{selected.subjectAlias}</strong>{" "}
                  <span className="badge neutral">{supportCategoryLabel(selected.category)}</span>{" "}
                  <span className={`badge ${supportSeverityMeta(selected.severity).tone}`}>
                    {supportSeverityMeta(selected.severity).label}
                  </span>
                </div>
                <span className={`badge ${selected.status === "resolved" || selected.status === "closed" ? "ok" : "warn"}`}>
                  {supportStatusLabel(selected.status)}
                </span>
              </div>

              <dl className="totals" aria-label="연계 정보">
                <dt>티켓 ID</dt><dd><code>{selected.id}</code></dd>
                <dt>유입 채널</dt><dd>{supportSourceLabel(selected.sourceProduct)}</dd>
                {selected.branchId && <><dt>연계 지점</dt><dd><code>{selected.branchId}</code></dd></>}
                {selected.saleId && <><dt>연계 주문 (Sale ID)</dt><dd><code>{selected.saleId}</code></dd></>}
                {selected.bookingRef && <><dt>예약 참조</dt><dd><code>{selected.bookingRef}</code></dd></>}
                {selected.boardAddr && <><dt>보드 주소</dt><dd><code>{selected.boardAddr}</code></dd></>}
                <dt>담당 운영자</dt><dd>{selected.assignedOperator ? <code>{selected.assignedOperator}</code> : "미배정"}</dd>
                {selected.resolutionPlaybook && <><dt>적용 플레이북</dt><dd>{selected.resolutionPlaybook}</dd></>}
              </dl>

              {selected.contextSnapshot && Object.keys(selected.contextSnapshot).length > 0 && (
                <details>
                  <summary>비식별 컨텍스트 스냅샷</summary>
                  <pre className="code-block">{JSON.stringify(selected.contextSnapshot, null, 2)}</pre>
                </details>
              )}

              <h3>대화 내역 ({selected.messages.length}건)</h3>
              <ul className="live chat-thread" aria-label="상담 대화 내역">
                {selected.messages.map((msg) => (
                  <li key={msg.id} className={`chat-msg role-${msg.senderRole}`}>
                    <div className="spread">
                      <strong>{senderRoleLabel(msg.senderRole)}</strong>
                      <small>{formatTime(msg.createdAt)}</small>
                    </div>
                    <p>{msg.body}</p>
                  </li>
                ))}
              </ul>

              <fieldset disabled={busy}>
                <legend>운영자 응답 및 상태 변경</legend>
                <label>
                  대응 플레이북
                  <select value={playbook} onChange={(e) => setPlaybook(e.target.value)}>
                    {SUPPORT_PLAYBOOKS.map((item) => (
                      <option key={item.id} value={item.id}>{item.label}</option>
                    ))}
                  </select>
                </label>
                <label>
                  관광객 답변 / 해결 메모
                  <textarea
                    rows={3}
                    maxLength={2000}
                    placeholder="관광객에게 안내할 조치 내용이나 해결 결과를 입력하세요. (여권번호 등 민감 PII 입력 금지)"
                    value={replyBody}
                    onChange={(e) => setReplyBody(e.target.value)}
                  />
                </label>
                <div className="action-bar">
                  <button type="button" className="secondary" disabled={busy} onClick={() => void act("assign")}>
                    배정 (Assign)
                  </button>
                  <button type="button" className="secondary" disabled={busy} onClick={() => void act("triage")}>
                    분류 (Triage)
                  </button>
                  <button type="button" disabled={busy || !replyBody.trim()} onClick={() => void act("reply")}>
                    답변 전송 (Reply)
                  </button>
                  <button type="button" disabled={busy} onClick={() => void act("resolve")}>
                    해결 완료 (Resolve)
                  </button>
                  <button type="button" className="quiet" disabled={busy} onClick={() => void act("close")}>
                    종료 (Close)
                  </button>
                </div>
              </fieldset>
            </>
          )}
        </section>
      </div>
    </>
  );
}
