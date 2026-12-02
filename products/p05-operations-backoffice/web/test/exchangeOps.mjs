import assert from "node:assert/strict";
import { DEFAULT_EXPLORER_BASE, getExplorerBase } from "../src/api.ts";
import {
  buildCircuitBreakerPayload,
  computeDailyUtilization,
  formatFxRate,
  formatUsdcUnits,
  formatWonUnits,
  roleKeysIsolated,
  shortHex,
  swapStateMeta,
} from "../src/exchangeOpsLogic.ts";

// P07 explorer default port aligns with public-receipts (:8081)
assert.equal(DEFAULT_EXPLORER_BASE, "http://127.0.0.1:8081");
assert.equal(getExplorerBase(), "http://127.0.0.1:8081");

// Exact integer money & FX formatting
assert.equal(formatWonUnits("2800000"), "28,000원");
assert.equal(formatWonUnits("500000000"), "5,000,000원");
assert.equal(formatWonUnits("140050"), "1,400.50원");
assert.equal(formatWonUnits("0"), "0원");
assert.equal(formatWonUnits("bad"), "-");

assert.equal(formatUsdcUnits("20000000"), "20.00 USDC");
assert.equal(formatUsdcUnits("50000000000"), "50,000.00 USDC");
assert.equal(formatUsdcUnits("1999999"), "1.99 USDC");
assert.equal(formatUsdcUnits(undefined), "-");

assert.equal(formatFxRate("140000"), "1,400.00 KRW / 1 USDC");
assert.equal(formatFxRate("138550"), "1,385.50 KRW / 1 USDC");

assert.equal(shortHex("0x1234567890abcdef1234567890abcdef12345678"), "0x12345678…345678");
assert.equal(shortHex(undefined), "-");

// State badge coverage (forward & reverse)
assert.deepEqual(swapStateMeta("deposited"), { label: "예치 확인", code: "Deposited", tone: "neutral" });
assert.deepEqual(swapStateMeta("won_paid"), { label: "KRWC 지급됨", code: "Paid", tone: "ok" });
assert.deepEqual(swapStateMeta("completed"), { label: "정산 완료", code: "Completed", tone: "ok" });
assert.deepEqual(swapStateMeta("contested"), { label: "이의 제기", code: "Contested", tone: "warn" });
assert.deepEqual(swapStateMeta("refunded"), { label: "환불 완료", code: "Refunded", tone: "warn" });
assert.deepEqual(swapStateMeta("won_locked_8283"), { label: "KRWC 반납 잠금", code: "RedeemInitiated", tone: "neutral" });
assert.deepEqual(swapStateMeta("usdc_redeemed_11155111"), { label: "USDC 상환 완료", code: "Redeemed", tone: "ok" });
assert.deepEqual(swapStateMeta("failed"), { label: "실패", code: "Failed", tone: "danger" });

// Rolling 24h daily utilization excludes failed, refunded, and orders older than 24h
const now = Date.parse("2026-12-02T12:00:00Z");
const orders = [
  { depositId: "0x1", boardAddr: "0xa", payerAddr: "0xb", usdcAmount: "10000000", wonAmount: "1400000", rate: "140000", quoteExpiry: "", state: "completed", createdAt: "2026-12-02T11:00:00Z", updatedAt: "" },
  { depositId: "0x2", boardAddr: "0xa", payerAddr: "0xb", usdcAmount: "10000000", wonAmount: "1100000", rate: "140000", quoteExpiry: "", state: "won_paid", createdAt: "2026-12-02T06:00:00Z", updatedAt: "" },
  { depositId: "0x3", boardAddr: "0xa", payerAddr: "0xb", usdcAmount: "10000000", wonAmount: "5000000", rate: "140000", quoteExpiry: "", state: "failed", createdAt: "2026-12-02T10:00:00Z", updatedAt: "" },
  { depositId: "0x4", boardAddr: "0xa", payerAddr: "0xb", usdcAmount: "10000000", wonAmount: "5000000", rate: "140000", quoteExpiry: "", state: "refunded", createdAt: "2026-12-02T10:00:00Z", updatedAt: "" },
  { depositId: "0x5", boardAddr: "0xa", payerAddr: "0xb", usdcAmount: "10000000", wonAmount: "5000000", rate: "140000", quoteExpiry: "", state: "completed", createdAt: "2026-12-01T11:59:59Z", updatedAt: "" },
];
const util = computeDailyUtilization(orders, "10000000", now);
assert.equal(util.usedWon, 2500000n);
assert.equal(util.limitWon, 10000000n);
assert.equal(util.utilizationPct, 25);

// Role key isolation
assert.equal(roleKeysIsolated({ quoter: "0x11", witness: "0x22", relayer: "0x33" }), true);
assert.equal(roleKeysIsolated({ quoter: "0x11", witness: "0x11", relayer: "0x33" }), false);

// Strict circuit breaker action payloads
assert.deepEqual(buildCircuitBreakerPayload("trip"), { action: "trip", reason: "manual operator trip" });
assert.deepEqual(buildCircuitBreakerPayload("trip", { reason: "  oracle spike  " }), { action: "trip", reason: "oracle spike" });
assert.deepEqual(buildCircuitBreakerPayload("reset"), { action: "reset" });
assert.deepEqual(buildCircuitBreakerPayload("reset", { baselineRate: "142000" }), { action: "reset", baselineRate: "142000" });
assert.deepEqual(buildCircuitBreakerPayload("reset", { baselineRate: "abc" }), { action: "reset" });
