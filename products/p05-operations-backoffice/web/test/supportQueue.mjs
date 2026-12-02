import assert from "node:assert/strict";
import {
  buildTicketActionPayload,
  sortTicketsByPriority,
  supportCategoryLabel,
  supportSeverityMeta,
  supportSourceLabel,
  supportStatusLabel,
} from "../src/supportQueueLogic.ts";

assert.equal(supportCategoryLabel("tax_refund"), "세금 환급");
assert.equal(supportCategoryLabel("board_pin_lock"), "보드 PIN 잠금");
assert.equal(supportStatusLabel("open"), "접수됨 (Open)");
assert.equal(supportStatusLabel("resolved"), "해결 완료 (Resolved)");
assert.equal(supportSourceLabel("p09"), "P09 Travel AI");
assert.equal(supportSeverityMeta("critical").emergency, true);
assert.equal(supportSeverityMeta("high").emergency, true);
assert.equal(supportSeverityMeta("medium").emergency, false);

// Priority sorting: unresolved emergencies first, resolved/closed last
const tickets = [
  { id: "t-resolved", sourceProduct: "p09", subjectAlias: "a", category: "general", severity: "critical", status: "resolved", createdAt: "2026-12-02T12:00:00Z", updatedAt: "2026-12-02T12:00:00Z", messages: [] },
  { id: "t-med", sourceProduct: "p09", subjectAlias: "b", category: "tax_refund", severity: "medium", status: "open", createdAt: "2026-12-02T11:00:00Z", updatedAt: "2026-12-02T11:00:00Z", messages: [] },
  { id: "t-crit", sourceProduct: "p09", subjectAlias: "c", category: "escrow_dispute", severity: "critical", status: "open", createdAt: "2026-12-02T10:00:00Z", updatedAt: "2026-12-02T10:00:00Z", messages: [] },
  { id: "t-high", sourceProduct: "p09", subjectAlias: "d", category: "swap_stuck", severity: "high", status: "in_progress", createdAt: "2026-12-02T11:30:00Z", updatedAt: "2026-12-02T11:30:00Z", messages: [] },
];
assert.deepEqual(
  sortTicketsByPriority(tickets).map((t) => t.id),
  ["t-crit", "t-high", "t-med", "t-resolved"]
);

// Strict action payload validation
assert.deepEqual(buildTicketActionPayload("assign"), { payload: { action: "assign" } });
assert.ok(buildTicketActionPayload("reply", { body: "   " }).error);
assert.deepEqual(buildTicketActionPayload("reply", { body: "  세금 환급 확인 완료  " }), {
  payload: { action: "reply", body: "세금 환급 확인 완료" },
});
assert.deepEqual(
  buildTicketActionPayload("resolve", { body: "해결됨", playbook: "instant_tax_refund_verify" }),
  { payload: { action: "resolve", body: "해결됨", playbook: "instant_tax_refund_verify" } }
);
assert.ok(buildTicketActionPayload("assign", { assignedOperator: "not-a-uuid" }).error);
assert.deepEqual(
  buildTicketActionPayload("assign", { assignedOperator: "00000000-0000-4000-8000-000000000002" }),
  { payload: { action: "assign", assignedOperator: "00000000-0000-4000-8000-000000000002" } }
);
