/** Pure priority sorting, label mapping, and strict request payload builders for SupportQueue. */

export type SupportMessage = {
  id: string;
  senderRole: "tourist_ai" | "operator" | "system" | string;
  body: string;
  createdAt: string;
};

export type SupportTicket = {
  id: string;
  sourceProduct: "p09" | "p02" | "p04" | string;
  escalationRef?: string;
  branchId?: string;
  saleId?: string;
  bookingRef?: string;
  boardAddr?: string;
  subjectAlias: string;
  category: string;
  severity: string;
  status: string;
  resolutionPlaybook?: string;
  assignedOperator?: string;
  contextSnapshot?: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
  messages: SupportMessage[];
};

export type SupportAction = "assign" | "triage" | "reply" | "resolve" | "close";

export const SUPPORT_PLAYBOOKS: ReadonlyArray<{ id: string; label: string }> = [
  { id: "instant_tax_refund_verify", label: "즉시 Tax Refund 차감·면세 영수증 검증" },
  { id: "escrow_pickup_reconcile", label: "에스크로 수령확인·픽업 상태 대사" },
  { id: "board_pin_return_guide", label: "보드 PIN 잠금·0x87 반납 모드 안내" },
  { id: "swap_reconcile_retry", label: "크로스체인 스왑 Reconciler 재정산" },
  { id: "order_delay_notice", label: "매장 제조 지연 안내 및 취소·환불 협의" },
];

export function supportCategoryLabel(category: string): string {
  return (
    {
      order_delay: "주문 지연",
      pickup_missed: "픽업 누락",
      escrow_dispute: "에스크로 분쟁",
      tax_refund: "세금 환급",
      board_pin_lock: "보드 PIN 잠금",
      swap_stuck: "환전 지연",
      general: "일반 문의",
    }[category] ?? category
  );
}

export function supportStatusLabel(status: string): string {
  return (
    {
      open: "접수됨 (Open)",
      triaging: "분류 중 (Triaging)",
      in_progress: "처리 중 (In Progress)",
      resolved: "해결 완료 (Resolved)",
      closed: "종료됨 (Closed)",
    }[status] ?? status
  );
}

export function supportSeverityMeta(severity: string): { label: string; emergency: boolean; rank: number; tone: "danger" | "warn" | "neutral" } {
  switch (severity) {
    case "critical":
      return { label: "긴급 (Critical)", emergency: true, rank: 4, tone: "danger" };
    case "high":
      return { label: "높음 (High)", emergency: true, rank: 3, tone: "danger" };
    case "medium":
      return { label: "보통 (Medium)", emergency: false, rank: 2, tone: "warn" };
    default:
      return { label: "낮음 (Low)", emergency: false, rank: 1, tone: "neutral" };
  }
}

export function supportSourceLabel(source: string): string {
  return (
    {
      p09: "P09 Travel AI",
      p02: "P02 관광객 앱",
      p04: "P04 가맹점 키오스크",
    }[source] ?? source.toUpperCase()
  );
}

export function senderRoleLabel(role: string): string {
  return (
    {
      tourist_ai: "관광객 · Travel AI",
      operator: "운영 상담원",
      system: "시스템",
    }[role] ?? role
  );
}

/** Sorts unresolved high/critical tickets first, then newest updated tickets. */
export function sortTicketsByPriority(tickets: SupportTicket[]): SupportTicket[] {
  const isClosed = (s: string) => s === "resolved" || s === "closed";
  return [...tickets].sort((a, b) => {
    const aClosed = isClosed(a.status) ? 1 : 0;
    const bClosed = isClosed(b.status) ? 1 : 0;
    if (aClosed !== bClosed) return aClosed - bClosed;
    const rankDiff = supportSeverityMeta(b.severity).rank - supportSeverityMeta(a.severity).rank;
    if (rankDiff !== 0) return rankDiff;
    const aTime = Date.parse(a.updatedAt || a.createdAt) || 0;
    const bTime = Date.parse(b.updatedAt || b.createdAt) || 0;
    return bTime - aTime;
  });
}

/** Builds strict JSON payload matching Go SupportTicketActionRequest (DisallowUnknownFields). */
export function buildTicketActionPayload(
  action: SupportAction,
  options?: { body?: string; playbook?: string; assignedOperator?: string }
): { payload?: Record<string, string>; error?: string } {
  const body = options?.body?.trim() ?? "";
  const playbook = options?.playbook?.trim() ?? "";
  const assignedOperator = options?.assignedOperator?.trim() ?? "";

  if (action === "reply" && !body) {
    return { error: "답변 내용을 입력하세요." };
  }
  if (body.length > 2000) {
    return { error: "메시지는 2,000자 이하로 입력하세요." };
  }
  if (playbook.length > 120) {
    return { error: "플레이북 식별자는 120자 이하로 입력하세요." };
  }
  if (
    assignedOperator &&
    !/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(assignedOperator)
  ) {
    return { error: "담당 운영자 UUID 형식을 확인하세요." };
  }

  const payload: Record<string, string> = { action };
  if (body) payload.body = body;
  if (playbook) payload.playbook = playbook;
  if (assignedOperator) payload.assignedOperator = assignedOperator;
  return { payload };
}
