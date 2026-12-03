import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import { once } from "node:events";

import {
  buildConfig,
  createGatewayServer,
  deriveKstStoreStatus,
  deterministicUuidV4,
  isCustomerMenuPath,
  isCustomerStoresPath,
  normalizeCustomerMenuPayload,
  normalizeCustomerStoresPayload,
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

  // 1. PNG tile streaming + CORS + conditional 304
  const tileRes = await fetch(`${baseUrl}/v1/map/14/13972/6343.png`);
  assert.equal(tileRes.status, 200);
  assert.equal(tileRes.headers.get("content-type"), "image/png");
  assert.equal(tileRes.headers.get("x-nu54-tile-source"), "cache");
  assert.equal(tileRes.headers.get("access-control-allow-origin"), "*");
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
  assert.equal(preflight.headers.get("access-control-allow-origin"), "*");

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
