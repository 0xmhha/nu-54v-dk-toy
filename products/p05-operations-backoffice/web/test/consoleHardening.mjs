import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import {
  apiFetch,
  apiUrl,
  asArray,
  DEFAULT_EXPLORER_BASE,
  getApiBase,
  getExplorerBase,
  isLoopbackOrigin,
  isOrderStateShape,
  parseAllowlistedOrigins,
  refreshOrderStateAfterCancel,
  safeJson,
} from "../src/api.ts";
import { readOrder, sendPickupScan } from "../src/pickupScan.ts";

const webSrc = resolve(import.meta.dirname, "../src");

// 1. getExplorerBase() defaults cleanly to P07 public-receipts port :8081 (never :8080)
assert.equal(DEFAULT_EXPLORER_BASE, "http://127.0.0.1:8081");
assert.equal(getExplorerBase(), "http://127.0.0.1:8081");
assert.equal(getApiBase(), "");

// Verify ?explorer= and ?api= query param override and invalid scheme rejection
const originalWindow = globalThis.window;
try {
  globalThis.window = { location: { search: "?explorer=http://127.0.0.1:18081/&api=http://127.0.0.1:8090/" } };
  assert.equal(getExplorerBase(), "http://127.0.0.1:18081");
  assert.equal(getApiBase(), "http://127.0.0.1:8090");
  assert.equal(apiUrl("/v2/operations/scopes"), "http://127.0.0.1:8090/v2/operations/scopes");

  // Reject unsafe schemes (javascript:, ftp:) and fall back cleanly to :8081
  globalThis.window = { location: { search: "?explorer=javascript:alert(1)&api=ftp://bad.example" } };
  assert.equal(getExplorerBase(), "http://127.0.0.1:8081");
  assert.equal(getApiBase(), "");

  // P05-04: Reject arbitrary non-loopback / unallowlisted origin hijacks in ALL modes (including dev/test)
  for (const evilOrigin of [
    "https://evil.example",
    "http://attacker.com:8090",
    "http://localhost.evil.com",
    "http://127.0.0.1.nip.io",
    "http://user:pass@127.0.0.1:8090",
    "http://127.0.0.1:8090/extra/path",
    "http://127.0.0.1:8090?nested=1",
  ]) {
    globalThis.window = {
      location: {
        origin: "https://ops.nu54.test",
        search: `?api=${encodeURIComponent(evilOrigin)}&explorer=${encodeURIComponent(evilOrigin)}`,
      },
    };
    assert.equal(getApiBase({ PROD: false }), "", `must reject ${evilOrigin} in dev/test`);
    assert.equal(getExplorerBase({ PROD: false }), DEFAULT_EXPLORER_BASE, `must reject explorer ${evilOrigin} in dev/test`);
    assert.equal(getApiBase({ PROD: true }), "", `must reject ${evilOrigin} in prod`);
    assert.equal(getExplorerBase({ PROD: true }), DEFAULT_EXPLORER_BASE, `must reject explorer ${evilOrigin} in prod`);
  }

  // P05-04: In PROD mode, ignore even loopback ?api=/?explorer= unless explicitly opted in or allowlisted
  globalThis.window = {
    location: {
      origin: "https://ops.nu54.test",
      search: "?api=http://127.0.0.1:8090&explorer=http://localhost:18081",
    },
  };
  assert.equal(getApiBase({ PROD: true, VITE_API_BASE: "https://ops.nu54.test" }), "https://ops.nu54.test");
  assert.equal(getExplorerBase({ PROD: true }), DEFAULT_EXPLORER_BASE);

  // Explicit opt-in VITE_ALLOW_LOOPBACK_OVERRIDE=1 enables validated loopback in PROD
  assert.equal(getApiBase({ PROD: true, VITE_ALLOW_LOOPBACK_OVERRIDE: "1" }), "http://127.0.0.1:8090");
  assert.equal(getExplorerBase({ PROD: true, VITE_ALLOW_LOOPBACK_OVERRIDE: "1" }), "http://localhost:18081");

  // Explicit HTTPS entry in VITE_ALLOWED_ORIGINS is permitted in PROD; non-HTTPS entries in allowlist are ignored
  globalThis.window = {
    location: {
      origin: "https://ops.nu54.test",
      search: "?api=https://ops-staging.nu54.test&explorer=https://explorer.nu54.test",
    },
  };
  const allowEnv = {
    PROD: true,
    VITE_ALLOWED_ORIGINS: "https://ops-staging.nu54.test, http://insecure.example, https://explorer.nu54.test",
  };
  assert.deepEqual(parseAllowlistedOrigins(allowEnv.VITE_ALLOWED_ORIGINS), [
    "https://ops-staging.nu54.test",
    "https://explorer.nu54.test",
  ]);
  assert.equal(getApiBase(allowEnv), "https://ops-staging.nu54.test");
  assert.equal(getExplorerBase(allowEnv), "https://explorer.nu54.test");

  // Same-origin query override is allowed in PROD
  globalThis.window = {
    location: {
      origin: "https://ops.nu54.test",
      search: "?api=https://ops.nu54.test",
    },
  };
  assert.equal(getApiBase({ PROD: true }), "https://ops.nu54.test");

  // Loopback helper checks
  assert.equal(isLoopbackOrigin("http://127.0.0.1:8090"), true);
  assert.equal(isLoopbackOrigin("http://localhost:5173"), true);
  assert.equal(isLoopbackOrigin("http://[::1]:8090"), true);
  assert.equal(isLoopbackOrigin("https://evil.example"), false);
  assert.equal(isLoopbackOrigin("http://localhost.evil.com"), false);
} finally {
  if (originalWindow === undefined) delete globalThis.window;
  else globalThis.window = originalWindow;
}

// 2. apiFetch resolves against explicit base and defaults to credentials: "same-origin"
const originalFetch = globalThis.fetch;
try {
  const calls = [];
  globalThis.fetch = async (url, init) => {
    calls.push([url, init]);
    return new Response(JSON.stringify({ ok: true }), { status: 200 });
  };
  const reply = await apiFetch("/v2/explorer/exchange", undefined, "http://127.0.0.1:8081");
  assert.equal(reply.status, 200);
  assert.deepEqual(calls, [["http://127.0.0.1:8081/v2/explorer/exchange", { credentials: "same-origin" }]]);

  // pickupScan defaults to apiFetch using configured apiBase when no custom fetch is passed
  globalThis.window = { location: { search: "?api=http://127.0.0.1:8090" } };
  calls.length = 0;
  const branch = "11111111-1111-4111-8111-111111111111";
  const sale = "44444444-4444-4444-8444-444444444425";
  const token = "ab".repeat(32);
  globalThis.fetch = async (url, init) => {
    calls.push([url, init]);
    if (String(url).includes("/order?")) {
      return new Response(JSON.stringify({ sale, number: 5, stage: "ready" }), { status: 200 });
    }
    return new Response(JSON.stringify({ saleRef: sale, pickupNo: 5, items: [{ label: "Latte", quantity: 1 }] }), { status: 200 });
  };
  const orderRes = await readOrder(branch, "5");
  assert.equal(orderRes.kind, "found");
  const scanRes = await sendPickupScan(branch, sale, token);
  assert.equal(scanRes.kind, "handed");
  assert.equal(calls[0][0], `http://127.0.0.1:8090/v2/operations/state/${branch}/order?number=5`);
  assert.equal(calls[1][0], `http://127.0.0.1:8090/v2/operations/pickup-scan/${branch}/${sale}`);
} finally {
  globalThis.fetch = originalFetch;
  if (originalWindow === undefined) delete globalThis.window;
  else globalThis.window = originalWindow;
}

// 3. safeJson & asArray prevent uncaught exceptions on empty/HTML/null dev responses
assert.deepEqual(await safeJson(new Response('{"a":1}', { status: 200 })), { a: 1 });
assert.equal(await safeJson(new Response(null, { status: 204 })), null);
assert.equal(await safeJson(new Response("", { status: 200 })), null);
assert.equal(await safeJson(new Response("<html>502 Bad Gateway</html>", { status: 502 })), null);
assert.deepEqual(asArray([1, 2]), [1, 2]);
assert.deepEqual(asArray(null), []);
assert.deepEqual(asArray(undefined), []);
assert.deepEqual(asArray("not-array"), []);

// 4. StoreState order-cancel refresh logic returns freshly updated state instead of stale closure state
const staleState = {
  mode: "open",
  today: "2026-12-03",
  closedDays: [],
  soldOut: [],
  log: [{ by: "op-1", at: "2026-12-03T00:00:00Z", change: { mode: "open" } }],
  me: "op-1",
};
const freshState = {
  ...staleState,
  mode: "busy",
  busyMinutes: 20,
  log: [
    ...staleState.log,
    { by: "op-1", at: "2026-12-03T01:00:00Z", change: { mode: "busy", busyMinutes: 20 } },
  ],
};
assert.equal(isOrderStateShape(staleState), true);
assert.equal(isOrderStateShape({ revision: 3 }), false);
assert.equal(isOrderStateShape(null), false);

// Case A: Real opsd POST /cancel returns { revision: 3 } -> refreshes order & fetches fresh OrderState
{
  const events = [];
  const next = await refreshOrderStateAfterCancel({
    postCancel: async () => {
      events.push("cancel");
      return { revision: 3 };
    },
    refreshOrder: async () => {
      events.push("refreshOrder");
    },
    fetchFreshState: async () => {
      events.push("fetchFreshState");
      return freshState;
    },
    fallbackState: staleState,
  });
  assert.deepEqual(events, ["cancel", "refreshOrder", "fetchFreshState"]);
  assert.deepEqual(next, freshState);
  assert.notEqual(next, staleState);
}

// Case B: Endpoint returning full OrderState directly from POST /cancel uses it without extra GET
{
  const events = [];
  const next = await refreshOrderStateAfterCancel({
    postCancel: async () => {
      events.push("cancel");
      return freshState;
    },
    refreshOrder: async () => {
      events.push("refreshOrder");
    },
    fetchFreshState: async () => {
      events.push("fetchFreshState");
      return staleState;
    },
    fallbackState: staleState,
  });
  assert.deepEqual(events, ["cancel", "refreshOrder"]);
  assert.deepEqual(next, freshState);
}

// Case C: Cancel error propagates immediately without calling refreshOrder or fetchFreshState
{
  let touched = false;
  await assert.rejects(
    refreshOrderStateAfterCancel({
      postCancel: async () => {
        throw new Error("DENIED");
      },
      refreshOrder: async () => {
        touched = true;
      },
      fetchFreshState: async () => {
        touched = true;
        return freshState;
      },
      fallbackState: staleState,
    }),
    /DENIED/,
  );
  assert.equal(touched, false);
}

// Case D: Secondary GET /state failure after cancel succeeds falls back gracefully without crashing
{
  const next = await refreshOrderStateAfterCancel({
    postCancel: async () => ({ revision: 4 }),
    refreshOrder: async () => {},
    fetchFreshState: async () => {
      throw new Error("UNKNOWN");
    },
    fallbackState: staleState,
  });
  assert.deepEqual(next, staleState);
}

// 5. Static source audit across ALL P05 web console files: zero raw fetch( calls outside api.ts,
//    StoreState uses refreshOrderStateAfterCancel, ExchangeOps defaults to :8081 (not :8080)
const consoleFiles = [
  "App.tsx",
  "StoreState.tsx",
  "ExchangeOps.tsx",
  "DeploymentConsole.tsx",
  "Experience.tsx",
  "Finance.tsx",
  "Payout.tsx",
  "StorePage.tsx",
  "RentalReturnConsole.tsx",
  "SupportQueue.tsx",
  "pickupScan.ts",
];
for (const file of consoleFiles) {
  const src = readFileSync(resolve(webSrc, file), "utf8");
  assert.doesNotMatch(src, /(?<![A-Za-z0-9_.])fetch\s*\(/, `${file} must route HTTP through apiFetch instead of raw fetch(`);
}
const exchangeSrc = readFileSync(resolve(webSrc, "ExchangeOps.tsx"), "utf8");
assert.doesNotMatch(exchangeSrc, /127\.0\.0\.1:8080/, "ExchangeOps.tsx must use P07 default port 8081, not 8080");
assert.match(exchangeSrc, /127\.0\.0\.1:8081/);

const storeStateSrc = readFileSync(resolve(webSrc, "StoreState.tsx"), "utf8");
assert.match(storeStateSrc, /refreshOrderStateAfterCancel/);
assert.doesNotMatch(storeStateSrc, /return\s+state\s*;/, "StoreState.tsx cancel handler must never return stale closure state");

// 6. P05-04: vercel.json defines strict CSP, HSTS, and X-Frame-Options: DENY
const vercelRaw = JSON.parse(readFileSync(resolve(webSrc, "../vercel.json"), "utf8"));
const allHeaders = vercelRaw.headers?.flatMap((rule) => rule.headers ?? []) ?? [];
const headerMap = new Map(allHeaders.map((h) => [h.key, h.value]));
assert.match(headerMap.get("Content-Security-Policy") ?? "", /default-src 'none'/);
assert.match(headerMap.get("Content-Security-Policy") ?? "", /frame-ancestors 'none'/);
assert.match(headerMap.get("Strict-Transport-Security") ?? "", /max-age=31536000/);
assert.equal(headerMap.get("X-Frame-Options"), "DENY");
