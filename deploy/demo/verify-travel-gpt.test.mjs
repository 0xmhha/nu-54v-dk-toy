import test from "node:test";
import assert from "node:assert/strict";

import { isPng256, resolveTargetUrls, runTravelGptVerification } from "./verify-travel-gpt.mjs";
import { buildTileList, latLngToTile, prewarmTiles } from "./prewarm-map-tiles.mjs";

function makePng256Buffer(width = 256, height = 256) {
  const buf = Buffer.alloc(33);
  Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]).copy(buf, 0);
  buf.writeUInt32BE(13, 8);
  buf.write("IHDR", 12, "ascii");
  buf.writeUInt32BE(width, 16);
  buf.writeUInt32BE(height, 20);
  return buf;
}

function createMockFetch({
  provider = "openai",
  leakPii = false,
  unsafeAction = false,
  badPng = false,
  dropEmergencyHotline = false,
} = {}) {
  const png256 = makePng256Buffer(badPng ? 512 : 256, badPng ? 512 : 256);
  const consents = {
    profile: 1,
    recommendation: 1,
    concierge: 1,
    memories: 1,
  };

  return async (url, init = {}) => {
    const u = new URL(url);
    const p = u.pathname + u.search;

    if (p === "/v1/regions") {
      return new Response(JSON.stringify(["seoul", "busan", "jeju", "gyeongju"]), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }
    if (p === "/v1/places?region=seoul") {
      return new Response(
        JSON.stringify({
          version: 1,
          places: [{ id: "nu54-flagship-cafe", capabilities: ["booking", "pickup", "tax_free"] }],
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    }
    if (p === "/v1/map") {
      return new Response(
        JSON.stringify({ minZoom: 6, maxZoom: 18, attribution: "© OpenStreetMap contributors · © CARTO" }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    }
    if (p.startsWith("/v1/map/") && p.endsWith(".png")) {
      return new Response(png256, {
        status: 200,
        headers: { "Content-Type": "image/png", "X-NU54-Tile-Source": "upstream" },
      });
    }
    if (p === "/healthz") {
      return new Response(JSON.stringify({ ok: true, mode: "dev" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }
    if (p === "/v1/private/consents") {
      if ((init.method ?? "GET") === "GET") {
        const list = Object.entries(consents).map(([purpose, revision]) => ({
          purpose,
          revision,
          accepted: true,
        }));
        return new Response(JSON.stringify({ consents: list }), { status: 200 });
      }
      const body = JSON.parse(String(init.body));
      consents[body.purpose] = (consents[body.purpose] ?? 0) + 1;
      return new Response(JSON.stringify({ receipt: "rcpt-1" }), { status: 200 });
    }
    if (p === "/v1/private/profile") {
      const body = JSON.parse(String(init.body));
      return new Response(JSON.stringify({ profile: body }), { status: 200 });
    }
    if (p === "/v1/private/recommendations/hybrid") {
      return new Response(
        JSON.stringify({
          provider,
          ranked: [{ place: { id: "nu54-flagship-cafe" }, reasons: ["Matches foodie preference"] }],
        }),
        { status: 200 },
      );
    }
    if (p === "/v1/private/concierge/sessions") {
      return new Response(JSON.stringify({ session: { id: "11111111-1111-4111-8111-111111111111" } }), {
        status: 200,
      });
    }
    if (p === "/v1/private/concierge/messages") {
      const body = JSON.parse(String(init.body));
      if (String(body.body).includes("112")) {
        const reply = dropEmergencyHotline
          ? "Call police 112 and tourist line 1330."
          : "Call 112 police, 119 fire/ambulance, 1330 Korea Travel Hotline.";
        return new Response(
          JSON.stringify({
            provider: "playbook_fallback",
            recommendEscalate: true,
            userMessage: { body: body.body },
            assistantMessage: { role: "system_playbook", body: reply },
          }),
          { status: 200 },
        );
      }
      return new Response(
        JSON.stringify({
          provider,
          recommendEscalate: false,
          userMessage: {
            body: leakPii
              ? body.body
              : "Recommend a tax-free cafe near Myeongdong. Passport [REDACTED_PASSPORT], phone [REDACTED_PHONE], email [REDACTED_EMAIL].",
          },
          assistantMessage: {
            role: provider === "openai" ? "assistant" : "system_playbook",
            body: "Try NU54 Seoul Flagship Cafe in Myeongdong.",
            structuredActions: [
              unsafeAction
                ? { id: "a1", kind: "open_screen", label: "Evil", target: "https://evil.test" }
                : { id: "a1", kind: "open_screen", label: "Map", target: "TravelMap" },
            ],
          },
        }),
        { status: 200 },
      );
    }
    if (p === "/v1/private/memories") {
      return new Response(JSON.stringify({ memory: { id: "mem-1" } }), { status: 200 });
    }
    if (p === "/v1/private/recap/generate") {
      return new Response(
        JSON.stringify({
          recap: {
            provider,
            totalPlaces: 1,
            totalSpentKrw: 22000,
            totalTaxSavedKrw: 2000,
            narrativeSummary: "Wonderful Seoul visit.",
            farewellMessage: "Safe travels!",
          },
        }),
        { status: 200 },
      );
    }
    return new Response("not found", { status: 404 });
  };
}

test("isPng256 validates magic bytes and 256x256 IHDR", () => {
  assert.equal(isPng256(makePng256Buffer(256, 256)).ok, true);
  assert.equal(isPng256(makePng256Buffer(512, 512)).ok, false);
  assert.equal(isPng256(Buffer.from("<html>error</html>")).ok, false);
});

test("verify-travel-gpt passes with --require-openai when provider is openai", async () => {
  const res = await runTravelGptVerification({
    recordsdUrl: "http://127.0.0.1:8091",
    placesdUrl: "http://127.0.0.1:8098",
    requireOpenAI: true,
    fetchImpl: createMockFetch({ provider: "openai" }),
  });
  assert.equal(res.ok, true);
  assert.equal(res.mode, "openai");
  assert.equal(res.providers.recommendations, "openai");
  assert.equal(res.providers.concierge, "openai");
  assert.equal(res.providers.recap, "openai");
});

test("verify-travel-gpt fails under --require-openai on fallback and passes under --allow-fallback", async () => {
  const strictFail = await runTravelGptVerification({
    recordsdUrl: "http://127.0.0.1:8091",
    placesdUrl: "http://127.0.0.1:8098",
    requireOpenAI: true,
    fetchImpl: createMockFetch({ provider: "deterministic_fallback" }),
  });
  assert.equal(strictFail.ok, false);
  assert.match(strictFail.error, /provider==="openai"/);

  const fallbackOk = await runTravelGptVerification({
    recordsdUrl: "http://127.0.0.1:8091",
    placesdUrl: "http://127.0.0.1:8098",
    allowFallback: true,
    fetchImpl: createMockFetch({ provider: "deterministic_fallback" }),
  });
  assert.equal(fallbackOk.ok, true);
  assert.equal(fallbackOk.mode, "fallback");
});

test("verify-travel-gpt catches PII leak, unsafe action target, invalid PNG, and missing 119", async () => {
  const piiRes = await runTravelGptVerification({
    recordsdUrl: "http://127.0.0.1:8091",
    placesdUrl: "http://127.0.0.1:8098",
    requireOpenAI: true,
    fetchImpl: createMockFetch({ leakPii: true }),
  });
  assert.equal(piiRes.ok, false);
  assert.match(piiRes.error, /unscrubbed PII/);

  const actionRes = await runTravelGptVerification({
    recordsdUrl: "http://127.0.0.1:8091",
    placesdUrl: "http://127.0.0.1:8098",
    requireOpenAI: true,
    fetchImpl: createMockFetch({ unsafeAction: true }),
  });
  assert.equal(actionRes.ok, false);
  assert.match(actionRes.error, /unsafe action target/);

  const pngRes = await runTravelGptVerification({
    recordsdUrl: "http://127.0.0.1:8091",
    placesdUrl: "http://127.0.0.1:8098",
    requireOpenAI: true,
    fetchImpl: createMockFetch({ badPng: true }),
  });
  assert.equal(pngRes.ok, false);
  assert.match(pngRes.error, /256x256/);

  const emergencyRes = await runTravelGptVerification({
    recordsdUrl: "http://127.0.0.1:8091",
    placesdUrl: "http://127.0.0.1:8098",
    requireOpenAI: true,
    fetchImpl: createMockFetch({ dropEmergencyHotline: true }),
  });
  assert.equal(emergencyRes.ok, false);
  assert.match(emergencyRes.error, /emergency 119/);
});

test("verify-travel-gpt --gateway mode routes recordsd via /travel and passes when root /healthz is 404", async () => {
  const urls = resolveTargetUrls({ gateway: "http://127.0.0.1:28080/", env: {} });
  assert.equal(urls.recordsdUrl, "http://127.0.0.1:28080/travel");
  assert.equal(urls.placesdUrl, "http://127.0.0.1:28080");

  const innerFetch = createMockFetch({ provider: "openai" });
  const gatewayFetch = async (url, init = {}) => {
    const u = new URL(url);
    if (u.pathname === "/healthz") {
      return new Response(
        JSON.stringify({ ok: false, error: "NO_MATCHING_GATEWAY_ROUTE", path: "/healthz" }),
        { status: 404, headers: { "Content-Type": "application/json" } },
      );
    }
    if (u.pathname.startsWith("/travel/")) {
      const rewritten = new URL(url);
      rewritten.pathname = u.pathname.slice("/travel".length);
      return innerFetch(rewritten.toString(), init);
    }
    return innerFetch(url, init);
  };

  const res = await runTravelGptVerification({
    ...urls,
    requireOpenAI: true,
    fetchImpl: gatewayFetch,
  });
  assert.equal(res.ok, true);
  assert.equal(res.mode, "openai");
  assert.equal(res.steps.length, 11);
});

test("prewarm-map-tiles computes Seoul z14 tile coordinates and aggregates tile sources", async () => {
  const seoul14 = latLngToTile(37.5665, 126.985, 14);
  assert.equal(seoul14.z, 14);
  assert.ok(seoul14.x >= 13970 && seoul14.x <= 13973);
  assert.ok(seoul14.y >= 6340 && seoul14.y <= 6346);

  const tiles = buildTileList([{ name: "seoul", lat: 37.5665, lng: 126.985 }], 14, 14, 1);
  assert.equal(tiles.length, 9);

  const png256 = makePng256Buffer(256, 256);
  const stats = await prewarmTiles({
    baseUrl: "http://127.0.0.1:8098",
    minZoom: 14,
    maxZoom: 14,
    radius: 0,
    fetchImpl: async () =>
      new Response(png256, { status: 200, headers: { "X-NU54-Tile-Source": "cache" } }),
  });
  assert.equal(stats.total, 4);
  assert.equal(stats.ok, 4);
  assert.equal(stats.failed, 0);
  assert.equal(stats.sources.cache, 4);
});
