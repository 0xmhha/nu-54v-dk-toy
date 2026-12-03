import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import net from "node:net";
import { once } from "node:events";

import {
  buildConfig,
  createGatewayServer,
  deriveKstStoreStatus,
  deterministicUuidV4,
  forwardWebSocketUpgrade,
  isCustomerMenuPath,
  isCustomerStoresPath,
  isSensitiveAdminOrSimPath,
  normalizeCustomerMenuPayload,
  normalizeCustomerStoresPayload,
  resolvePlacesCorsOrigin,
  resolveRoute,
} from "./demo-gateway.mjs";

const UUID_V4_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
const CLOCK_RE = /^([01][0-9]|2[0-3]):[0-5][0-9]$/;

// Mirrors products/p02-user-app/src/merchant/storeDirectory.ts status() invariants
function assertValidStoreStatus(st) {
  assert.ok(["open", "busy", "paused", "closed"].includes(st.mode), `unexpected mode: ${st.mode}`);
  assert.ok(Number.isInteger(st.weekday) && st.weekday >= 0 && st.weekday <= 6, `invalid weekday: ${st.weekday}`);
  assert.match(st.time, CLOCK_RE);
  if (st.orderable === true) {
    assert.equal(st.reason, undefined);
    assert.ok(st.mode === "open" || st.mode === "busy");
  } else {
    assert.equal(st.orderable, false);
    if (st.reason === "paused") {
      assert.equal(st.mode, "paused");
    } else {
      assert.ok(["closed_day", "no_menu", "outside_hours"].includes(st.reason));
      assert.equal(st.mode, "closed");
    }
  }
}

test("buildConfig resolves PLACESD_URL and defaults cleanly", () => {
  const originalPlacesd = process.env.PLACESD_URL;
  const originalDemoPlaces = process.env.DEMO_PLACES_URL;
  try {
    delete process.env.PLACESD_URL;
    delete process.env.DEMO_PLACES_URL;
    const def = buildConfig([]);
    assert.equal(def.ok, true);
    assert.equal(def.value.targets.places.origin, "http://127.0.0.1:8098");

    process.env.DEMO_PLACES_URL = "http://127.0.0.1:8099";
    const demoEnv = buildConfig([]);
    assert.equal(demoEnv.ok, true);
    assert.equal(demoEnv.value.targets.places.origin, "http://127.0.0.1:8099");

    process.env.PLACESD_URL = "http://127.0.0.1:8093";
    const placesdEnv = buildConfig([]);
    assert.equal(placesdEnv.ok, true);
    assert.equal(placesdEnv.value.targets.places.origin, "http://127.0.0.1:8093");

    const cliOverride = buildConfig(["--places", "http://127.0.0.1:18098"]);
    assert.equal(cliOverride.ok, true);
    assert.equal(cliOverride.value.targets.places.origin, "http://127.0.0.1:18098");
  } finally {
    if (originalPlacesd === undefined) delete process.env.PLACESD_URL;
    else process.env.PLACESD_URL = originalPlacesd;
    if (originalDemoPlaces === undefined) delete process.env.DEMO_PLACES_URL;
    else process.env.DEMO_PLACES_URL = originalDemoPlaces;
  }
});

test("resolveRoute maps all placesd public paths and customer store paths", () => {
  const cfg = buildConfig([]);
  assert.equal(cfg.ok, true);
  const { targets } = cfg.value;

  const placesPaths = [
    "/v1/map",
    "/v1/map/14/13972/6343.png",
    "/v1/places",
    "/v1/places?region=seoul",
    "/v1/places/nu54-flagship-cafe",
    "/v1/regions",
    "/v1/regions/seoul",
    "/v1/region-options",
    "/v1/reviews/nu54-flagship-cafe",
    "/places/v1/map/14/13972/6343.png",
  ];
  for (const p of placesPaths) {
    const r = resolveRoute(p, targets);
    assert.ok(r, `expected route for ${p}`);
    assert.equal(r.service, "places", `wrong service for ${p}`);
  }

  assert.equal(isCustomerStoresPath("/v2/customer/stores"), true);
  assert.equal(isCustomerStoresPath("/v2/customer/stores?after=00000000-0000-4000-8000-000000000001"), true);
  assert.equal(isCustomerStoresPath("/v2/customer/stores/00000000-0000-4000-8000-000000000001"), true);
  assert.equal(isCustomerStoresPath("/v2/customer/stores/00000000-0000-4000-8000-000000000001/menu/1"), false);
  assert.equal(isCustomerStoresPath("/v2/operations/scopes"), false);

  assert.equal(isCustomerMenuPath("/v2/customer/stores/00000000-0000-4000-8000-000000000001/menu/0"), true);
  assert.equal(isCustomerMenuPath("/v2/customer/stores/00000000-0000-4000-8000-000000000001/menu/1"), true);
  assert.equal(isCustomerMenuPath("/v2/customer/stores/00000000-0000-4000-8000-000000000001"), false);
});

test("deriveKstStoreStatus computes KST weekday/time across UTC midnight and enforces mode agreement", () => {
  // 2026-12-03T16:30:00Z = 2026-12-04 01:30 KST (Friday => weekday 4 in 0=Mon..6=Sun)
  const kstMidnightCross = new Date("2026-12-03T16:30:00Z");
  const openStatus = deriveKstStoreStatus("open", kstMidnightCross);
  assert.deepEqual(openStatus, { mode: "open", orderable: true, weekday: 4, time: "01:30" });
  assertValidStoreStatus(openStatus);

  const busyStatus = deriveKstStoreStatus("busy", kstMidnightCross);
  assertValidStoreStatus(busyStatus);
  assert.equal(busyStatus.mode, "busy");
  assert.equal(busyStatus.orderable, true);

  const pausedStatus = deriveKstStoreStatus("paused", kstMidnightCross);
  assertValidStoreStatus(pausedStatus);
  assert.equal(pausedStatus.reason, "paused");

  const closedStatus = deriveKstStoreStatus("closed", kstMidnightCross);
  assertValidStoreStatus(closedStatus);
  assert.equal(closedStatus.reason, "outside_hours");

  const defaultStatus = deriveKstStoreStatus(undefined, kstMidnightCross);
  assertValidStoreStatus(defaultStatus);
  assert.equal(defaultStatus.mode, "open");
});

test("deterministicUuidV4 preserves valid UUIDv4 and hashes non-UUID deterministically", () => {
  const valid = "00000000-0000-4000-8000-000000000001";
  assert.equal(deterministicUuidV4(valid), valid);
  assert.equal(deterministicUuidV4(valid.toUpperCase()), valid);

  const derived1 = deterministicUuidV4("dev-cafe-myeongdong");
  const derived2 = deterministicUuidV4("dev-cafe-myeongdong");
  assert.equal(derived1, derived2);
  assert.match(derived1, UUID_V4_RE);
  assert.notEqual(derived1, deterministicUuidV4("dev-cafe-busan"));
});

test("normalizeCustomerStoresPayload normalizes opsd --dev payloads and leaves production payloads untouched", () => {
  const fixedNow = new Date("2026-12-03T09:30:00Z"); // 18:30 KST Thursday (weekday 3)

  // 1. opsd --dev list payload
  const devList = {
    stores: [
      {
        branch: "00000000-0000-4000-8000-000000000001",
        name: "NU54 Seoul Flagship Cafe",
        kind: "카페",
        intro: "서울 명동 즉시 면세 지원 스페셜티 카페",
        taxFreeShop: "123-45-67890-001",
      },
    ],
  };
  const listRes = normalizeCustomerStoresPayload(Buffer.from(JSON.stringify(devList)), false, fixedNow);
  assert.equal(listRes.modified, true);
  const parsedList = JSON.parse(listRes.body.toString("utf8"));
  assert.equal(parsedList.stores.length, 1);
  assert.equal(parsedList.stores[0].branchRef, "00000000-0000-4000-8000-000000000001");
  assert.equal(parsedList.stores[0].branch, "00000000-0000-4000-8000-000000000001");
  assertValidStoreStatus(parsedList.stores[0].status);
  assert.equal(parsedList.stores[0].status.time, "18:30");
  assert.equal(parsedList.stores[0].status.weekday, 3);

  // 2. opsd --dev single store payload with mode: "paused"
  const devSingle = {
    branch: "00000000-0000-4000-8000-000000000001",
    name: "NU54 Seoul Flagship Cafe",
    kind: "카페",
    address: "서울특별시 중구 명동길 54",
    phone: "02-555-0154",
    mode: "paused",
  };
  const singleRes = normalizeCustomerStoresPayload(Buffer.from(JSON.stringify(devSingle)), true, fixedNow);
  assert.equal(singleRes.modified, true);
  const parsedSingle = JSON.parse(singleRes.body.toString("utf8"));
  assert.equal(parsedSingle.branchRef, "00000000-0000-4000-8000-000000000001");
  assertValidStoreStatus(parsedSingle.status);
  assert.equal(parsedSingle.status.mode, "paused");
  assert.equal(parsedSingle.status.orderable, false);
  assert.equal(parsedSingle.status.reason, "paused");

  // 3. Full production payload must remain untouched
  const prodList = {
    stores: [
      {
        branchRef: "11111111-1111-4111-8111-111111111111",
        name: "Prod Store",
        status: { mode: "busy", orderable: true, busyMinutes: 15, weekday: 3, time: "18:30" },
      },
    ],
  };
  const prodBuf = Buffer.from(JSON.stringify(prodList));
  const prodRes = normalizeCustomerStoresPayload(prodBuf, false, fixedNow);
  assert.equal(prodRes.modified, false);
  assert.equal(prodRes.body, prodBuf);

  const prodSingle = {
    branchRef: "11111111-1111-4111-8111-111111111111",
    name: "Prod Store",
    status: { mode: "open", orderable: true, weekday: 3, time: "18:30" },
  };
  const prodSingleBuf = Buffer.from(JSON.stringify(prodSingle));
  const prodSingleRes = normalizeCustomerStoresPayload(prodSingleBuf, true, fixedNow);
  assert.equal(prodSingleRes.modified, false);
  assert.equal(prodSingleRes.body, prodSingleBuf);
});

test("normalizeCustomerMenuPayload normalizes opsd --dev menu to satisfy @nu54/protocol and leaves prod menu untouched", () => {
  const fixedNow = new Date("2026-12-03T09:30:00Z");

  // Mirrors exact output of products/p05-operations-backoffice/cmd/opsd/devmode.go:1719
  const devMenu = {
    branch: "00000000-0000-4000-8000-000000000001",
    label: "NU54 Seoul Flagship Cafe",
    catalogVersion: 1,
    catalog: [
      {
        version: 1,
        sku: "beans",
        optionKey: "standard",
        label: "Single Origin Coffee Beans 250g",
        asset: "0x6cc9a40694b62d37708c498f4f767f13807765ea",
        unitPrice: "2200000",
        available: 25,
        skuAvailable: 25,
        metadata: { tax: "vat10", takeAway: true, taxRefund: true },
      },
      {
        version: 1,
        sku: "americano",
        optionKey: "iced",
        label: "Iced Americano",
        asset: "0x6cc9a40694b62d37708c498f4f767f13807765ea",
        unitPrice: "500000",
        available: 80,
        skuAvailable: 80,
        metadata: { tax: "vat10", takeAway: false, taxRefund: false },
      },
    ],
    orderState: {
      mode: "open",
      autoKitchen: true,
      taxFreeShop: "123-45-67890-001",
      instantTaxRefund: { enabled: true, minWon: 15000, maxWon: 1000000, feeBps: 0 },
    },
  };

  const res = normalizeCustomerMenuPayload(Buffer.from(JSON.stringify(devMenu)), fixedNow);
  assert.equal(res.modified, true);
  const parsed = JSON.parse(res.body.toString("utf8"));

  // 1. shop identity added cleanly (exact keys: branch, branchLabel)
  assert.deepEqual(parsed.shop, {
    branch: "00000000-0000-4000-8000-000000000001",
    branchLabel: "NU54 Seoul Flagship Cafe",
  });

  // 2. expiresAt added in the future on every row
  assert.equal(parsed.catalog.length, 2);
  for (const row of parsed.catalog) {
    assert.equal(typeof row.expiresAt, "string");
    assert.ok(Date.parse(row.expiresAt) > fixedNow.getTime());
  }

  // 3. takeAway:false / taxRefund:false stripped for validMenuMetadata while true flags preserved
  assert.deepEqual(parsed.catalog[0].metadata, { tax: "vat10", takeAway: true, taxRefund: true });
  assert.deepEqual(parsed.catalog[1].metadata, { tax: "vat10" });

  // 4. instantTaxRefund minWon/maxWon coerced to strings for readInstantTaxRefundState
  assert.deepEqual(parsed.orderState.instantTaxRefund, {
    enabled: true,
    minWon: "15000",
    maxWon: "1000000",
    feeBps: 0,
  });

  // 5. Full production menu response must remain untouched
  const prodMenu = {
    shop: { branch: "11111111-1111-4111-8111-111111111111", branchLabel: "Prod Cafe" },
    catalogVersion: 2,
    catalog: [
      {
        version: 2,
        sku: "latte",
        optionKey: "hot",
        label: "Cafe Latte",
        asset: "0x6cc9a40694b62d37708c498f4f767f13807765ea",
        unitPrice: "550000",
        available: 1000,
        skuAvailable: 1000,
        expiresAt: "2026-12-04T00:00:00Z",
        metadata: { tax: "vat10", takeAway: true },
      },
    ],
    orderState: {
      mode: "open",
      taxFreeShop: "123-45-67890-001",
      instantTaxRefund: { enabled: true, minWon: "15000", maxWon: "1000000", feeBps: 0 },
    },
  };
  const prodBuf = Buffer.from(JSON.stringify(prodMenu));
  const prodRes = normalizeCustomerMenuPayload(prodBuf, fixedNow);
  assert.equal(prodRes.modified, false);
  assert.equal(prodRes.body, prodBuf);
});

test("gateway streams PNG tiles with CORS and normalizes dev stores over HTTP", async (t) => {
  // 1x1 valid PNG magic bytes + minimal fixture bytes
  const pngBytes = Buffer.from([
    0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
    0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
    0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x00,
    0x08, 0x06, 0x00, 0x00, 0x00, 0x5c, 0x72, 0xa8, 0x66,
  ]);

  const mockPlaces = http.createServer((req, res) => {
    if (req.url === "/v1/map/14/13972/6343.png") {
      if (req.headers["if-none-match"] === '"tile-v1"') {
        res.writeHead(304, { ETag: '"tile-v1"' });
        res.end();
        return;
      }
      res.writeHead(200, {
        "Content-Type": "image/png",
        "Cache-Control": "public, max-age=86400",
        ETag: '"tile-v1"',
        "X-NU54-Tile-Source": "cache",
      });
      res.end(pngBytes);
      return;
    }
    if (req.url === "/v1/regions") {
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(JSON.stringify(["seoul", "busan"]));
      return;
    }
    res.writeHead(404);
    res.end();
  });

  const mockOps = http.createServer((req, res) => {
    if (req.url === "/v2/customer/stores") {
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(
        JSON.stringify({
          stores: [
            {
              branch: "00000000-0000-4000-8000-000000000001",
              name: "NU54 Seoul Flagship Cafe",
              kind: "카페",
            },
          ],
        }),
      );
      return;
    }
    if (req.url === "/v2/customer/stores/00000000-0000-4000-8000-000000000001") {
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(
        JSON.stringify({
          branch: "00000000-0000-4000-8000-000000000001",
          name: "NU54 Seoul Flagship Cafe",
          mode: "open",
        }),
      );
      return;
    }
    if (req.url === "/v2/customer/stores/00000000-0000-4000-8000-000000000001/menu/0") {
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(
        JSON.stringify({
          branch: "00000000-0000-4000-8000-000000000001",
          label: "NU54 Seoul Flagship Cafe",
          catalogVersion: 1,
          catalog: [
            {
              version: 1,
              sku: "americano",
              optionKey: "iced",
              label: "Iced Americano",
              asset: "0x6cc9a40694b62d37708c498f4f767f13807765ea",
              unitPrice: "500000",
              available: 80,
              skuAvailable: 80,
              metadata: { tax: "vat10", takeAway: false, taxRefund: false },
            },
          ],
          orderState: {
            mode: "open",
            autoKitchen: true,
            instantTaxRefund: { enabled: true, minWon: 15000, maxWon: 1000000, feeBps: 0 },
          },
        }),
      );
      return;
    }
    if (req.url === "/v2/slow") {
      // Never responds within test timeout
      return;
    }
    res.writeHead(404);
    res.end();
  });

  const closeServer = (srv) =>
    new Promise((resolve) => {
      if (!srv || !srv.listening) {
        resolve();
        return;
      }
      if (typeof srv.closeAllConnections === "function") srv.closeAllConnections();
      srv.close(() => resolve());
    });

  let gwServer;
  t.after(async () => {
    await Promise.all([closeServer(gwServer), closeServer(mockPlaces), closeServer(mockOps)]);
  });

  const listenLoopback = (srv) =>
    new Promise((resolve, reject) => {
      srv.once("error", reject);
      srv.listen(0, "127.0.0.1", () => {
        srv.removeListener("error", reject);
        resolve();
      });
    });

  await Promise.all([listenLoopback(mockPlaces), listenLoopback(mockOps)]);
  const placesPort = mockPlaces.address().port;
  const opsPort = mockOps.address().port;

  const cfg = buildConfig([
    "--host",
    "127.0.0.1",
    "--port",
    "8080",
    "--places",
    `http://127.0.0.1:${placesPort}`,
    "--ops",
    `http://127.0.0.1:${opsPort}`,
  ]);
  assert.equal(cfg.ok, true);
  const { server } = createGatewayServer({ ...cfg.value, proxyTimeoutMs: 250 });
  gwServer = server;
  await listenLoopback(server);
  const gwPort = server.address().port;
  const baseUrl = `http://127.0.0.1:${gwPort}`;

  // 1. PNG tile streaming + restricted loopback CORS + conditional 304
  const tileRes = await fetch(`${baseUrl}/v1/map/14/13972/6343.png`);
  assert.equal(tileRes.status, 200);
  assert.equal(tileRes.headers.get("content-type"), "image/png");
  assert.equal(tileRes.headers.get("x-nu54-tile-source"), "cache");
  assert.equal(tileRes.headers.get("access-control-allow-origin"), null);
  assert.equal(tileRes.headers.get("vary"), "Origin");
  const gotBytes = Buffer.from(await tileRes.arrayBuffer());
  assert.deepEqual(gotBytes, pngBytes);

  const notModRes = await fetch(`${baseUrl}/v1/map/14/13972/6343.png`, {
    headers: { "If-None-Match": '"tile-v1"' },
  });
  assert.equal(notModRes.status, 304);

  const preflight = await fetch(`${baseUrl}/v1/map/14/13972/6343.png`, {
    method: "OPTIONS",
    headers: { Origin: "http://localhost:3000" },
  });
  assert.equal(preflight.status, 204);
  assert.equal(preflight.headers.get("access-control-allow-origin"), "http://localhost:3000");
  assert.equal(preflight.headers.get("vary"), "Origin");

  const evilPreflight = await fetch(`${baseUrl}/v1/map/14/13972/6343.png`, {
    method: "OPTIONS",
    headers: { Origin: "https://evil.example" },
  });
  assert.equal(evilPreflight.status, 403);
  assert.equal(evilPreflight.headers.get("access-control-allow-origin"), null);

  // 2. Store normalization over HTTP
  const storesRes = await fetch(`${baseUrl}/v2/customer/stores`);
  assert.equal(storesRes.status, 200);
  const storesJson = await storesRes.json();
  assert.equal(storesJson.stores[0].branchRef, "00000000-0000-4000-8000-000000000001");
  assertValidStoreStatus(storesJson.stores[0].status);

  const storeRes = await fetch(`${baseUrl}/v2/customer/stores/00000000-0000-4000-8000-000000000001`);
  assert.equal(storeRes.status, 200);
  const storeJson = await storeRes.json();
  assert.equal(storeJson.branchRef, "00000000-0000-4000-8000-000000000001");
  assertValidStoreStatus(storeJson.status);

  const menuRes = await fetch(`${baseUrl}/v2/customer/stores/00000000-0000-4000-8000-000000000001/menu/0`);
  assert.equal(menuRes.status, 200);
  const menuJson = await menuRes.json();
  assert.deepEqual(menuJson.shop, {
    branch: "00000000-0000-4000-8000-000000000001",
    branchLabel: "NU54 Seoul Flagship Cafe",
  });
  assert.equal(typeof menuJson.catalog[0].expiresAt, "string");
  assert.equal(menuJson.catalog[0].metadata.takeAway, undefined);
  assert.equal(menuJson.orderState.instantTaxRefund.minWon, "15000");

  // 3. Timeout yields 504 GATEWAY_TIMEOUT
  const slowRes = await fetch(`${baseUrl}/v2/slow`);
  assert.equal(slowRes.status, 504);
  const slowJson = await slowRes.json();
  assert.equal(slowJson.error, "GATEWAY_TIMEOUT");
});

test("buildConfig handles optional/disabled targets and DEMO_REQUIRED_SERVICES", () => {
  const saved = {
    DEMO_EXPLORER_URL: process.env.DEMO_EXPLORER_URL,
    DEMO_SIM_URL: process.env.DEMO_SIM_URL,
    DEMO_REQUIRED_SERVICES: process.env.DEMO_REQUIRED_SERVICES,
  };
  try {
    delete process.env.DEMO_EXPLORER_URL;
    delete process.env.DEMO_SIM_URL;
    delete process.env.DEMO_REQUIRED_SERVICES;

    // 1. Default config keeps backward-compatible required services
    const def = buildConfig([]);
    assert.equal(def.ok, true);
    assert.deepEqual(
      [...def.value.requiredServices].sort(),
      ["indexer", "opsd", "p01-sim", "recordsd"],
    );

    // 2. Empty/disabled DEMO_EXPLORER_URL disables target and marks indexer optional
    process.env.DEMO_EXPLORER_URL = "";
    const noExplorer = buildConfig([]);
    assert.equal(noExplorer.ok, true);
    assert.equal(noExplorer.value.targets.explorer, null);
    assert.deepEqual(
      [...noExplorer.value.requiredServices].sort(),
      ["opsd", "p01-sim", "recordsd"],
    );
    assert.equal(resolveRoute("/explorer/v2/explorer/exchange", noExplorer.value.targets), null);
    assert.equal(resolveRoute("/v2/explorer/exchange", noExplorer.value.targets), null);

    // 3. Explicit DEMO_REQUIRED_SERVICES normalizes aliases (sim -> p01-sim, etc.)
    process.env.DEMO_EXPLORER_URL = "disabled";
    process.env.DEMO_REQUIRED_SERVICES = "opsd,recordsd,placesd,sim";
    const explicit = buildConfig([]);
    assert.equal(explicit.ok, true);
    assert.deepEqual(
      [...explicit.value.requiredServices].sort(),
      ["opsd", "p01-sim", "placesd", "recordsd"],
    );

    // 4. Empty DEMO_REQUIRED_SERVICES falls back to default minus disabled targets
    process.env.DEMO_REQUIRED_SERVICES = "";
    const emptyReq = buildConfig([]);
    assert.equal(emptyReq.ok, true);
    assert.deepEqual(
      [...emptyReq.value.requiredServices].sort(),
      ["opsd", "p01-sim", "recordsd"],
    );

    // 5. Unknown service name fails validation cleanly
    process.env.DEMO_REQUIRED_SERVICES = "opsd,nonexistent-svc";
    const badReq = buildConfig([]);
    assert.equal(badReq.ok, false);
    assert.match(badReq.error, /DEMO_REQUIRED_SERVICES/);
  } finally {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete process.env[k];
      else process.env[k] = v;
    }
  }
});

test("/demo/healthz returns 200 when optional indexer is not running and 503 when any required service is down", async (t) => {
  const makeHealthyMock = (handler) =>
    http.createServer((req, res) => {
      if (handler(req, res)) return;
      res.writeHead(404);
      res.end();
    });

  let opsHealthy = true;
  let placesHealthy = true;

  const mockOps = makeHealthyMock((req, res) => {
    if (req.url === "/healthz") {
      res.writeHead(opsHealthy ? 200 : 503, { "Content-Type": "application/json" });
      res.end(JSON.stringify({ ok: opsHealthy }));
      return true;
    }
    return false;
  });
  const mockRecords = makeHealthyMock((req, res) => {
    if (req.url === "/healthz") {
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(JSON.stringify({ ok: true }));
      return true;
    }
    return false;
  });
  const mockPlaces = makeHealthyMock((req, res) => {
    if (req.url === "/v1/regions") {
      res.writeHead(placesHealthy ? 200 : 503, { "Content-Type": "application/json" });
      res.end(JSON.stringify(["seoul"]));
      return true;
    }
    return false;
  });
  const mockSim = makeHealthyMock((req, res) => {
    if (req.url === "/healthz") {
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(JSON.stringify({ ok: true }));
      return true;
    }
    return false;
  });

  // Closed port to simulate unstarted indexer/marketd
  const closedServer = http.createServer();
  const listenLoopback = (srv) =>
    new Promise((resolve, reject) => {
      srv.once("error", reject);
      srv.listen(0, "127.0.0.1", () => {
        srv.removeListener("error", reject);
        resolve();
      });
    });
  const closeServer = (srv) =>
    new Promise((resolve) => {
      if (!srv || !srv.listening) {
        resolve();
        return;
      }
      if (typeof srv.closeAllConnections === "function") srv.closeAllConnections();
      srv.close(() => resolve());
    });

  await Promise.all([
    listenLoopback(mockOps),
    listenLoopback(mockRecords),
    listenLoopback(mockPlaces),
    listenLoopback(mockSim),
    listenLoopback(closedServer),
  ]);
  const unusedPort = closedServer.address().port;
  await closeServer(closedServer);

  const servers = [mockOps, mockRecords, mockPlaces, mockSim];
  t.after(async () => {
    await Promise.all(servers.map((s) => closeServer(s)));
  });

  const savedEnv = {
    DEMO_REQUIRED_SERVICES: process.env.DEMO_REQUIRED_SERVICES,
    DEMO_EXPLORER_URL: process.env.DEMO_EXPLORER_URL,
  };

  try {
    // Scenario A: indexer is excluded from DEMO_REQUIRED_SERVICES and URL points to closed port
    process.env.DEMO_REQUIRED_SERVICES = "opsd,recordsd,placesd,sim";
    const cfgA = buildConfig([
      "--ops",
      `http://127.0.0.1:${mockOps.address().port}`,
      "--travel",
      `http://127.0.0.1:${mockRecords.address().port}`,
      "--places",
      `http://127.0.0.1:${mockPlaces.address().port}`,
      "--sim",
      `http://127.0.0.1:${mockSim.address().port}`,
      "--explorer",
      `http://127.0.0.1:${unusedPort}`,
      "--market",
      `http://127.0.0.1:${unusedPort}`,
    ]);
    assert.equal(cfgA.ok, true);
    const gwA = createGatewayServer({ ...cfgA.value });
    servers.push(gwA.server);
    await listenLoopback(gwA.server);
    const baseA = `http://127.0.0.1:${gwA.server.address().port}`;

    const resOk = await fetch(`${baseA}/demo/healthz`);
    assert.equal(resOk.status, 200);
    const bodyOk = await resOk.json();
    assert.equal(bodyOk.ok, true);
    assert.equal(bodyOk.allOk, false);
    assert.equal(bodyOk.services.indexer.required, false);
    assert.equal(bodyOk.services.indexer.ok, false);
    assert.equal(bodyOk.services.opsd.required, true);
    assert.equal(bodyOk.services.opsd.ok, true);
    assert.equal(bodyOk.services.placesd.required, true);
    assert.equal(bodyOk.services.placesd.ok, true);
    assert.equal(bodyOk.services["p01-sim"].required, true);
    assert.equal(bodyOk.services["p01-sim"].ok, true);

    // ?strict=1 still fails with 503 when optional service is down
    const resStrict = await fetch(`${baseA}/demo/healthz?strict=1`);
    assert.equal(resStrict.status, 503);

    // Required service (placesd) goes down -> 503
    placesHealthy = false;
    const resPlacesDown = await fetch(`${baseA}/demo/healthz`);
    assert.equal(resPlacesDown.status, 503);
    const bodyPlacesDown = await resPlacesDown.json();
    assert.equal(bodyPlacesDown.ok, false);
    assert.equal(bodyPlacesDown.services.placesd.required, true);
    assert.equal(bodyPlacesDown.services.placesd.ok, false);
    placesHealthy = true;

    // Required service (opsd) goes down -> 503
    opsHealthy = false;
    const resOpsDown = await fetch(`${baseA}/demo/healthz`);
    assert.equal(resOpsDown.status, 503);
    opsHealthy = true;

    // Scenario B: DEMO_EXPLORER_URL="" with default DEMO_REQUIRED_SERVICES -> 200 & disabled target safe
    delete process.env.DEMO_REQUIRED_SERVICES;
    process.env.DEMO_EXPLORER_URL = "";
    const cfgB = buildConfig([
      "--ops",
      `http://127.0.0.1:${mockOps.address().port}`,
      "--travel",
      `http://127.0.0.1:${mockRecords.address().port}`,
      "--places",
      `http://127.0.0.1:${mockPlaces.address().port}`,
      "--sim",
      `http://127.0.0.1:${mockSim.address().port}`,
      "--market",
      `http://127.0.0.1:${unusedPort}`,
    ]);
    assert.equal(cfgB.ok, true);
    const gwB = createGatewayServer({ ...cfgB.value });
    servers.push(gwB.server);
    await listenLoopback(gwB.server);
    const baseB = `http://127.0.0.1:${gwB.server.address().port}`;

    const resB = await fetch(`${baseB}/demo/healthz`);
    assert.equal(resB.status, 200);
    const bodyB = await resB.json();
    assert.equal(bodyB.ok, true);
    assert.equal(bodyB.services.indexer.required, false);
    assert.equal(bodyB.services.indexer.ok, false);

    // Index page & disabled explorer route must not crash when explorer target is null
    const indexHtmlRes = await fetch(`${baseB}/`);
    assert.equal(indexHtmlRes.status, 200);
    const indexJsonRes = await fetch(`${baseB}/`, { headers: { Accept: "application/json" } });
    assert.equal(indexJsonRes.status, 200);
    const disabledRouteRes = await fetch(`${baseB}/v2/explorer/exchange`);
    assert.equal(disabledRouteRes.status, 404);

    // Scenario C: Default config with indexer down (not disabled) still returns 503
    delete process.env.DEMO_EXPLORER_URL;
    const cfgC = buildConfig([
      "--ops",
      `http://127.0.0.1:${mockOps.address().port}`,
      "--travel",
      `http://127.0.0.1:${mockRecords.address().port}`,
      "--places",
      `http://127.0.0.1:${mockPlaces.address().port}`,
      "--sim",
      `http://127.0.0.1:${mockSim.address().port}`,
      "--explorer",
      `http://127.0.0.1:${unusedPort}`,
      "--market",
      `http://127.0.0.1:${unusedPort}`,
    ]);
    assert.equal(cfgC.ok, true);
    const gwC = createGatewayServer({ ...cfgC.value });
    servers.push(gwC.server);
    await listenLoopback(gwC.server);
    const baseC = `http://127.0.0.1:${gwC.server.address().port}`;

    const resC = await fetch(`${baseC}/demo/healthz`);
    assert.equal(resC.status, 503);
    const bodyC = await resC.json();
    assert.equal(bodyC.ok, false);
    assert.equal(bodyC.services.indexer.required, true);
    assert.equal(bodyC.services.indexer.ok, false);
  } finally {
    for (const [k, v] of Object.entries(savedEnv)) {
      if (v === undefined) delete process.env[k];
      else process.env[k] = v;
    }
  }
});

test("forwardWebSocketUpgrade writes HTTP 503 onto socket when target service is disabled", async (t) => {
  const receivedChunks = [];
  let clientClosed = false;

  const tcpServer = net.createServer((serverSideSocket) => {
    forwardWebSocketUpgrade(
      { method: "GET", rawHeaders: ["Host", "127.0.0.1:8080"] },
      serverSideSocket,
      Buffer.alloc(0),
      { service: "sim", target: null, targetPath: "/v2/sim", wsAllowed: true, mode: "prefix" },
      new Set(),
    );
  });

  t.after(async () => {
    await new Promise((resolve) => tcpServer.close(() => resolve()));
  });

  await new Promise((resolve, reject) => {
    tcpServer.once("error", reject);
    tcpServer.listen(0, "127.0.0.1", () => {
      tcpServer.removeListener("error", reject);
      resolve();
    });
  });

  const client = net.connect({ host: "127.0.0.1", port: tcpServer.address().port });
  await new Promise((resolve, reject) => {
    client.on("data", (chunk) => receivedChunks.push(chunk));
    client.on("error", reject);
    client.on("close", () => {
      clientClosed = true;
      resolve();
    });
  });

  const rawResp = Buffer.concat(receivedChunks).toString("utf8");
  assert.equal(clientClosed, true);
  assert.match(rawResp, /^HTTP\/1\.1 503 Service Unavailable\r\n/);
  assert.match(rawResp, /"error":"SERVICE_DISABLED"/);
  assert.match(rawResp, /"service":"sim"/);
});

test("buildConfig fails closed on non-loopback or public-ingress without strong auth token and rejects wildcard CORS", () => {
  const saved = {
    DEMO_GATEWAY_AUTH_TOKEN: process.env.DEMO_GATEWAY_AUTH_TOKEN,
    DEMO_GATEWAY_ALLOW_NON_LOOPBACK: process.env.DEMO_GATEWAY_ALLOW_NON_LOOPBACK,
    DEMO_GATEWAY_PUBLIC_INGRESS: process.env.DEMO_GATEWAY_PUBLIC_INGRESS,
    DEMO_GATEWAY_REQUIRE_AUTH: process.env.DEMO_GATEWAY_REQUIRE_AUTH,
    DEMO_GATEWAY_CORS_ORIGINS: process.env.DEMO_GATEWAY_CORS_ORIGINS,
  };
  try {
    delete process.env.DEMO_GATEWAY_AUTH_TOKEN;
    delete process.env.DEMO_GATEWAY_ALLOW_NON_LOOPBACK;
    delete process.env.DEMO_GATEWAY_PUBLIC_INGRESS;
    delete process.env.DEMO_GATEWAY_REQUIRE_AUTH;
    delete process.env.DEMO_GATEWAY_CORS_ORIGINS;

    const noTokenNonLoopback = buildConfig(["--allow-non-loopback", "--host", "0.0.0.0"]);
    assert.equal(noTokenNonLoopback.ok, false);
    assert.match(noTokenNonLoopback.error, /DEMO_GATEWAY_AUTH_TOKEN/);

    const shortToken = buildConfig(["--allow-non-loopback", "--host", "0.0.0.0", "--auth-token", "too-short"]);
    assert.equal(shortToken.ok, false);

    const noTokenPublicIngress = buildConfig(["--public-ingress"]);
    assert.equal(noTokenPublicIngress.ok, false);

    const wildcardCors = buildConfig(["--cors-origins", "*"]);
    assert.equal(wildcardCors.ok, false);
    assert.match(wildcardCors.error, /wildcard/);

    const validNonLoopback = buildConfig([
      "--allow-non-loopback",
      "--host",
      "0.0.0.0",
      "--auth-token",
      "a1b2c3d4e5f6g7h8i9j0k1l2m3n4o5p6",
      "--cors-origins",
      "https://demo.example.com",
    ]);
    assert.equal(validNonLoopback.ok, true);
    assert.equal(validNonLoopback.value.publicIngress, true);
    assert.equal(validNonLoopback.value.enforceAuth, true);
    assert.equal(validNonLoopback.value.exposeAdmin, false);
    assert.equal(validNonLoopback.value.corsAllowedOrigins.has("https://demo.example.com"), true);
  } finally {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete process.env[k];
      else process.env[k] = v;
    }
  }
});

test("non-loopback public ingress enforces bearer auth, blocks admin/sim routes, and enforces CORS allowlist", async (t) => {
  const token = "nu54-test-gateway-token-0123456789abcdef";

  const mockOps = http.createServer((req, res) => {
    if (req.url === "/healthz") {
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(JSON.stringify({ ok: true }));
      return;
    }
    if (req.url === "/v2/customer/stores") {
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(
        JSON.stringify({
          stores: [
            {
              branchRef: "11111111-1111-4111-8111-111111111111",
              name: "Public Store",
              status: { mode: "open", orderable: true, weekday: 3, time: "12:00" },
            },
          ],
        }),
      );
      return;
    }
    if (req.url === "/v2/operations/scopes") {
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end(JSON.stringify({ ok: true, scopes: ["admin"] }));
      return;
    }
    res.writeHead(404);
    res.end();
  });

  const mockPlaces = http.createServer((req, res) => {
    if (req.url === "/v1/regions") {
      res.writeHead(200, {
        "Content-Type": "application/json",
        // Ensure upstream wildcard is stripped by gateway
        "Access-Control-Allow-Origin": "*",
      });
      res.end(JSON.stringify(["seoul"]));
      return;
    }
    res.writeHead(404);
    res.end();
  });

  const mockSim = http.createServer((req, res) => {
    res.writeHead(200, { "Content-Type": "application/json" });
    res.end(JSON.stringify({ ok: true }));
  });

  const listenLoopback = (srv) =>
    new Promise((resolve, reject) => {
      srv.once("error", reject);
      srv.listen(0, "127.0.0.1", () => {
        srv.removeListener("error", reject);
        resolve();
      });
    });
  const closeServer = (srv) =>
    new Promise((resolve) => {
      if (!srv || !srv.listening) {
        resolve();
        return;
      }
      if (typeof srv.closeAllConnections === "function") srv.closeAllConnections();
      srv.close(() => resolve());
    });

  await Promise.all([listenLoopback(mockOps), listenLoopback(mockPlaces), listenLoopback(mockSim)]);
  const servers = [mockOps, mockPlaces, mockSim];
  t.after(async () => {
    await Promise.all(servers.map((s) => closeServer(s)));
  });

  const cfg = buildConfig([
    "--host",
    "127.0.0.1",
    "--public-ingress",
    "--auth-token",
    token,
    "--cors-origins",
    "https://travel.nu54.example",
    "--ops",
    `http://127.0.0.1:${mockOps.address().port}`,
    "--places",
    `http://127.0.0.1:${mockPlaces.address().port}`,
    "--sim",
    `http://127.0.0.1:${mockSim.address().port}`,
    "--explorer",
    "disabled",
    "--travel",
    "disabled",
    "--market",
    "disabled",
    "--required-services",
    "opsd",
  ]);
  assert.equal(cfg.ok, true);

  const gw = createGatewayServer({ ...cfg.value });
  servers.push(gw.server);
  await listenLoopback(gw.server);
  const gwPort = gw.server.address().port;
  const base = `http://127.0.0.1:${gwPort}`;

  // 1. Unauthenticated request to protected route returns 401.
  const noAuth = await fetch(`${base}/v2/customer/stores`);
  assert.equal(noAuth.status, 401);

  const wrongAuth = await fetch(`${base}/v2/customer/stores`, {
    headers: { Authorization: "Bearer wrong-token-value-1234567890" },
  });
  assert.equal(wrongAuth.status, 401);

  // 2. Authenticated request to customer route succeeds 200.
  const okAuth = await fetch(`${base}/v2/customer/stores`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  assert.equal(okAuth.status, 200);

  // 3. Sensitive admin & simulator routes are blocked (403) even with valid bearer token.
  for (const blockedPath of [
    "/v2/operations/scopes",
    "/ops-api/v2/operations/scopes",
    "/v2/internal/status",
    "/ops-api/v2/internal/status",
    "/sim/",
    "/sim/v2/sim",
    "/v2/sim",
    "/ops-api/v2/foo/../operations/scopes",
  ]) {
    const blockedRes = await fetch(`${base}${blockedPath}`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    assert.equal(blockedRes.status, 403, `expected 403 for ${blockedPath}, got ${blockedRes.status}`);
  }

  // 4. WS upgrade to blocked /sim/v2/sim on public ingress returns 403.
  const wsResp = await new Promise((resolve, reject) => {
    const sock = net.connect({ host: "127.0.0.1", port: gwPort }, () => {
      sock.write(
        `GET /sim/v2/sim HTTP/1.1\r\nHost: 127.0.0.1:${gwPort}\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nAuthorization: Bearer ${token}\r\n\r\n`,
      );
    });
    const chunks = [];
    sock.on("data", (c) => chunks.push(c));
    sock.on("error", reject);
    sock.on("close", () => resolve(Buffer.concat(chunks).toString("utf8")));
  });
  assert.match(wsResp, /^HTTP\/1\.1 403 Forbidden\r\n/);

  // 5. Places CORS reflects ONLY configured allowlisted origin (strips upstream * and rejects loopback/evil).
  const allowedCors = await fetch(`${base}/v1/regions`, {
    headers: {
      Authorization: `Bearer ${token}`,
      Origin: "https://travel.nu54.example",
    },
  });
  assert.equal(allowedCors.status, 200);
  assert.equal(allowedCors.headers.get("access-control-allow-origin"), "https://travel.nu54.example");
  assert.equal(allowedCors.headers.get("vary"), "Origin");

  const rejectedCors = await fetch(`${base}/v1/regions`, {
    headers: {
      Authorization: `Bearer ${token}`,
      Origin: "https://evil.example",
    },
  });
  assert.equal(rejectedCors.status, 200);
  assert.equal(rejectedCors.headers.get("access-control-allow-origin"), null);

  // 6. When exposeAdmin is explicitly enabled (--expose-admin / DEMO_PUBLIC_ADMIN_ROUTES=1), admin route works with auth.
  const gwAdmin = createGatewayServer({ ...cfg.value, exposeAdmin: true });
  servers.push(gwAdmin.server);
  await listenLoopback(gwAdmin.server);
  const adminBase = `http://127.0.0.1:${gwAdmin.server.address().port}`;
  const adminOk = await fetch(`${adminBase}/v2/operations/scopes`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  assert.equal(adminOk.status, 200);

  // 7. Helper unit checks for prefix normalization & loopback CORS spoofing.
  assert.equal(isSensitiveAdminOrSimPath("/ops-api/v2/customer/../operations/scopes"), true);
  assert.equal(isSensitiveAdminOrSimPath("/v2/customer/stores"), false);
  assert.equal(resolvePlacesCorsOrigin("http://localhost:8080.evil.com"), null);
  assert.equal(resolvePlacesCorsOrigin("http://127.0.0.1:5173"), "http://127.0.0.1:5173");
  assert.equal(resolvePlacesCorsOrigin("http://[::1]:5173"), "http://[::1]:5173");
});
