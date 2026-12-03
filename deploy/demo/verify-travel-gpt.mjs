#!/usr/bin/env node
/**
 * NU-54V-DK 1-Command Travel Map & OpenAI GPT Smoke Verifier (Zero-Dependency Node ESM)
 *
 * Verifies:
 *   1. placesd /v1/regions, /v1/places?region=seoul, /v1/map, and real 256x256 PNG tile
 *   2. recordsd /healthz + POST->GET consent grant + PUT profile
 *   3. POST /v1/private/recommendations/hybrid (region: "seoul", reasons, provider)
 *   4. POST /v1/private/concierge/messages (PII scrubbing, action targets, 119/112/1330 emergency fast-path)
 *   5. POST /v1/private/memories + POST /v1/private/recap/generate (metrics + narrative + provider)
 *
 * NEVER prints or logs any OPENAI_API_KEY.
 */

import crypto from "node:crypto";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { parseArgs } from "node:util";

const PNG_MAGIC = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
const REQUIRED_REGIONS = ["seoul", "busan", "jeju", "gyeongju"];
const ALLOWED_ACTION_KINDS = new Set([
  "open_screen",
  "open_place",
  "check_order",
  "open_recap",
  "open_map",
  "call",
  "escalate",
  "guide",
]);

function sanitizeErrorText(text) {
  return String(text ?? "").replace(/sk-[A-Za-z0-9_-]{8,}/g, "[REDACTED_KEY]");
}

export function isPng256(buf) {
  if (!Buffer.isBuffer(buf) || buf.length < 24) return { ok: false, reason: "response shorter than PNG header" };
  if (!buf.subarray(0, 8).equals(PNG_MAGIC)) return { ok: false, reason: "invalid PNG magic bytes" };
  if (buf.subarray(12, 16).toString("ascii") !== "IHDR") return { ok: false, reason: "missing IHDR chunk" };
  const width = buf.readUInt32BE(16);
  const height = buf.readUInt32BE(20);
  if (width !== 256 || height !== 256) {
    return { ok: false, reason: `unexpected PNG dimensions ${width}x${height} (expected 256x256)` };
  }
  return { ok: true, width, height };
}

async function fetchWithTimeout(fetchImpl, url, options = {}, timeoutMs = 15000) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    return await fetchImpl(url, { ...options, signal: controller.signal });
  } finally {
    clearTimeout(timer);
  }
}

async function fetchJson(fetchImpl, url, options = {}, timeoutMs = 15000) {
  const res = await fetchWithTimeout(fetchImpl, url, options, timeoutMs);
  const rawText = await res.text();
  let json = null;
  if (rawText) {
    try {
      json = JSON.parse(rawText);
    } catch {
      json = null;
    }
  }
  return { status: res.status, headers: res.headers, json, rawText };
}

function checkAiProvider(provider, { requireOpenAI, allowFallback }, endpointName) {
  const normalized = typeof provider === "string" ? provider.trim() : "";
  if (!normalized) {
    return { ok: false, error: `${endpointName}: missing provider field` };
  }
  if (requireOpenAI && normalized !== "openai") {
    return {
      ok: false,
      error: `${endpointName}: expected provider==="openai" (--require-openai), got "${normalized}"`,
    };
  }
  const isOpenAI = normalized === "openai";
  const isKnownFallback =
    normalized.startsWith("local/") ||
    normalized === "deterministic_fallback" ||
    normalized === "deterministic" ||
    normalized === "playbook_fallback" ||
    normalized === "deterministic_playbook";
  if (!isOpenAI && !isKnownFallback) {
    return { ok: false, error: `${endpointName}: unrecognized provider "${normalized}"` };
  }
  if (!isOpenAI && !allowFallback && requireOpenAI) {
    return { ok: false, error: `${endpointName}: fallback "${normalized}" rejected` };
  }
  return { ok: true, provider: normalized, isOpenAI };
}

export async function runTravelGptVerification({
  recordsdUrl,
  placesdUrl,
  requireOpenAI = false,
  allowFallback = false,
  skipPlaces = false,
  timeoutMs = 15000,
  fetchImpl = fetch,
}) {
  if (requireOpenAI && allowFallback) {
    throw new Error("--require-openai and --allow-fallback are mutually exclusive");
  }
  const recBase = recordsdUrl.replace(/\/+$/, "");
  const placesBase = placesdUrl.replace(/\/+$/, "");
  const steps = [];
  const providersObserved = {};

  const recordStep = (name, ok, detail) => {
    steps.push({ name, ok, detail: sanitizeErrorText(detail) });
    if (!ok) {
      throw new Error(`${name} failed: ${sanitizeErrorText(detail)}`);
    }
  };

  let catalogVersion = 1;

  try {
    // 1 & 2. placesd checks
    if (!skipPlaces) {
      const regRes = await fetchJson(fetchImpl, `${placesBase}/v1/regions`, {}, timeoutMs);
      if (regRes.status !== 200 || !Array.isArray(regRes.json)) {
        recordStep("placesd /v1/regions", false, `HTTP ${regRes.status}`);
      }
      const missingRegions = REQUIRED_REGIONS.filter((r) => !regRes.json.includes(r));
      if (missingRegions.length > 0) {
        recordStep(
          "placesd /v1/regions",
          false,
          `missing regions [${missingRegions.join(", ")}], got [${regRes.json.join(", ")}]`,
        );
      }
      recordStep("placesd /v1/regions", true, `regions=[${regRes.json.join(", ")}]`);

      const catRes = await fetchJson(fetchImpl, `${placesBase}/v1/places?region=seoul`, {}, timeoutMs);
      const places = catRes.json?.places;
      if (catRes.status !== 200 || !Array.isArray(places) || places.length === 0) {
        recordStep("placesd /v1/places?region=seoul", false, `HTTP ${catRes.status}, empty places`);
      }
      if (typeof catRes.json?.catalogVersion === "number" && catRes.json.catalogVersion > 0) {
        catalogVersion = catRes.json.catalogVersion;
      } else if (typeof catRes.json?.version === "number" && catRes.json.version > 0) {
        catalogVersion = catRes.json.version;
      }
      const flagship = places.find((p) => p.id === "nu54-flagship-cafe");
      if (!flagship) {
        recordStep("placesd /v1/places?region=seoul", false, "missing nu54-flagship-cafe");
      }
      const caps = Array.isArray(flagship.capabilities) ? flagship.capabilities : [];
      if (!caps.includes("tax_free") && !caps.includes("instant_tax_free")) {
        recordStep(
          "placesd /v1/places?region=seoul",
          false,
          `flagship missing tax_free capability (got [${caps.join(", ")}])`,
        );
      }
      recordStep(
        "placesd /v1/places?region=seoul",
        true,
        `${places.length} places, flagship caps=[${caps.join(", ")}]`,
      );

      const mapMetaRes = await fetchJson(fetchImpl, `${placesBase}/v1/map`, {}, timeoutMs);
      if (
        mapMetaRes.status !== 200 ||
        typeof mapMetaRes.json?.minZoom !== "number" ||
        typeof mapMetaRes.json?.maxZoom !== "number" ||
        mapMetaRes.json.maxZoom < mapMetaRes.json.minZoom ||
        typeof mapMetaRes.json?.attribution !== "string" ||
        !mapMetaRes.json.attribution.trim()
      ) {
        recordStep("placesd /v1/map", false, `HTTP ${mapMetaRes.status} invalid metadata`);
      }
      recordStep(
        "placesd /v1/map",
        true,
        `zoom=${mapMetaRes.json.minZoom}..${mapMetaRes.json.maxZoom}, attr="${mapMetaRes.json.attribution}"`,
      );

      const tileRes = await fetchWithTimeout(fetchImpl, `${placesBase}/v1/map/14/13972/6343.png`, {}, timeoutMs);
      const tileCt = String(tileRes.headers.get("content-type") ?? "");
      const tileBuf = Buffer.from(await tileRes.arrayBuffer());
      const pngCheck = isPng256(tileBuf);
      if (tileRes.status !== 200 || !tileCt.toLowerCase().includes("image/png") || !pngCheck.ok) {
        recordStep(
          "placesd PNG tile 14/13972/6343",
          false,
          `HTTP ${tileRes.status}, ct=${tileCt}, ${pngCheck.reason ?? "invalid"}`,
        );
      }
      const tileSource = tileRes.headers.get("x-nu54-tile-source") ?? "unknown";
      recordStep(
        "placesd PNG tile 14/13972/6343",
        true,
        `256x256 PNG (${tileBuf.length}B, source=${tileSource})`,
      );
    }

    // 3. recordsd health + consents POST -> GET
    const healthRes = await fetchJson(fetchImpl, `${recBase}/healthz`, {}, timeoutMs);
    if (healthRes.status !== 200 || healthRes.json?.ok !== true) {
      recordStep("recordsd /healthz", false, `HTTP ${healthRes.status}`);
    }
    recordStep("recordsd /healthz", true, `mode=${healthRes.json.mode ?? "unknown"}`);

    const consentsBefore = await fetchJson(fetchImpl, `${recBase}/v1/private/consents`, {}, timeoutMs);
    if (consentsBefore.status !== 200 || !Array.isArray(consentsBefore.json?.consents)) {
      recordStep("recordsd GET /v1/private/consents", false, `HTTP ${consentsBefore.status}`);
    }
    const revMap = new Map();
    for (const c of consentsBefore.json.consents) {
      if (c && typeof c.purpose === "string" && typeof c.revision === "number") {
        revMap.set(c.purpose, c.revision);
      }
    }

    const recExpectedRev = revMap.get("recommendation") ?? 0;
    const sevenDaysMs = 7 * 24 * 60 * 60 * 1000;
    const grantRes = await fetchJson(
      fetchImpl,
      `${recBase}/v1/private/consents`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          purpose: "recommendation",
          expectedRevision: recExpectedRev,
          policyVersion: 1,
          recipient: "p09",
          accept: true,
          expiresAt: new Date(Date.now() + sevenDaysMs).toISOString(),
          requestKey: crypto.randomUUID(),
        }),
      },
      timeoutMs,
    );
    if (grantRes.status !== 200 || typeof grantRes.json?.receipt !== "string" || !grantRes.json.receipt) {
      recordStep("recordsd POST /v1/private/consents", false, `HTTP ${grantRes.status} ${grantRes.rawText}`);
    }

    const consentsAfter = await fetchJson(fetchImpl, `${recBase}/v1/private/consents`, {}, timeoutMs);
    const updatedRec = consentsAfter.json?.consents?.find((c) => c.purpose === "recommendation");
    if (!updatedRec || !updatedRec.accepted || updatedRec.revision !== recExpectedRev + 1) {
      recordStep(
        "recordsd consent hydration",
        false,
        `expected recommendation rev=${recExpectedRev + 1}, got ${updatedRec?.revision}`,
      );
    }
    for (const c of consentsAfter.json.consents) {
      if (c && typeof c.purpose === "string" && typeof c.revision === "number") {
        revMap.set(c.purpose, c.revision);
      }
    }
    recordStep("recordsd consent POST->GET", true, `recommendation rev=${updatedRec.revision}`);

    // 4. Profile save
    const profileRev = revMap.get("profile") ?? 1;
    const profileRes = await fetchJson(
      fetchImpl,
      `${recBase}/v1/private/profile`,
      {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          consentRevision: profileRev,
          travelStyle: "foodie",
          tripPurpose: "leisure",
          companions: "couple",
          budgetTier: "moderate",
          dailyBudgetKrw: 150000,
          preferredLang: "en",
          stayRegion: "seoul",
          stayName: "Demo Myeongdong Hotel",
          stayLat: 37.5636,
          stayLng: 126.9826,
        }),
      },
      timeoutMs,
    );
    if (profileRes.status !== 200 || profileRes.json?.profile?.stayRegion !== "seoul") {
      recordStep("recordsd PUT /v1/private/profile", false, `HTTP ${profileRes.status} ${profileRes.rawText}`);
    }
    recordStep("recordsd PUT /v1/private/profile", true, `stayRegion=seoul, rev=${profileRev}`);

    // 5. Hybrid recommendation
    const nowMs = Date.now();
    const recRev = revMap.get("recommendation") ?? 1;
    const hybridRes = await fetchJson(
      fetchImpl,
      `${recBase}/v1/private/recommendations/hybrid`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          id: crypto.randomUUID(),
          region: "seoul",
          consentRevision: recRev,
          catalogVersion,
          expectedRevision: 0,
          expiresAt: new Date(nowMs + 6 * 3600 * 1000).toISOString(),
          start: new Date(nowMs + 10 * 60 * 1000).toISOString(),
          end: new Date(nowMs + 4 * 3600 * 1000).toISOString(),
          days: 1,
          budgetLimit: "200000",
          budgetUnit: "KRW",
          preference: "all",
          maxResults: 5,
        }),
      },
      timeoutMs,
    );
    const ranked = hybridRes.json?.ranked;
    if (hybridRes.status !== 200 || !Array.isArray(ranked) || ranked.length === 0) {
      recordStep(
        "recordsd /v1/private/recommendations/hybrid",
        false,
        `HTTP ${hybridRes.status} ${hybridRes.rawText}`,
      );
    }
    const firstReasons = ranked[0]?.reasons;
    if (!Array.isArray(firstReasons) || firstReasons.length === 0) {
      recordStep("recordsd /v1/private/recommendations/hybrid", false, "top recommendation missing reasons[]");
    }
    const recProviderCheck = checkAiProvider(
      hybridRes.json?.provider,
      { requireOpenAI, allowFallback },
      "recommendations/hybrid",
    );
    if (!recProviderCheck.ok) {
      recordStep("recordsd /v1/private/recommendations/hybrid", false, recProviderCheck.error);
    }
    providersObserved.recommendations = recProviderCheck.provider;
    recordStep(
      "recordsd /v1/private/recommendations/hybrid",
      true,
      `ranked=${ranked.length}, provider=${recProviderCheck.provider}, top=${ranked[0]?.place?.id ?? "n/a"}`,
    );

    // 6. Concierge session + non-emergency PII scrub + emergency 119 fast-path
    const conciergeRev = revMap.get("concierge") ?? 1;
    const sessRes = await fetchJson(
      fetchImpl,
      `${recBase}/v1/private/concierge/sessions`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          consentRevision: conciergeRev,
          title: "Smoke Check Session",
          category: "general",
          preferredLang: "en",
        }),
      },
      timeoutMs,
    );
    const sessionId = sessRes.json?.session?.id;
    if (sessRes.status !== 200 || !sessionId) {
      recordStep("recordsd /v1/private/concierge/sessions", false, `HTTP ${sessRes.status} ${sessRes.rawText}`);
    }

    const piiMsgRes = await fetchJson(
      fetchImpl,
      `${recBase}/v1/private/concierge/messages`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          sessionId,
          consentRevision: conciergeRev,
          preferredLang: "en",
          body: "Recommend a tax-free cafe near Myeongdong. Passport M12345678, phone 010-9876-5432, email traveler@example.com.",
        }),
      },
      timeoutMs,
    );
    if (piiMsgRes.status !== 200 || !piiMsgRes.json?.assistantMessage?.body) {
      recordStep("recordsd concierge (PII + GPT)", false, `HTTP ${piiMsgRes.status} ${piiMsgRes.rawText}`);
    }
    const storedUserBody = String(piiMsgRes.json?.userMessage?.body ?? "");
    const assistantBody = String(piiMsgRes.json?.assistantMessage?.body ?? "");
    for (const bait of ["M12345678", "010-9876-5432", "traveler@example.com"]) {
      if (storedUserBody.includes(bait) || assistantBody.includes(bait)) {
        recordStep("recordsd concierge PII scrub", false, `unscrubbed PII detected (${bait})`);
      }
    }
    const actions = piiMsgRes.json?.assistantMessage?.structuredActions;
    if (Array.isArray(actions)) {
      for (const act of actions) {
        if (act?.kind && !ALLOWED_ACTION_KINDS.has(act.kind)) {
          recordStep("recordsd concierge action allowlist", false, `disallowed action kind "${act.kind}"`);
        }
        const target = String(act?.target ?? "");
        if (/^(https?:|javascript:|data:)/i.test(target)) {
          recordStep("recordsd concierge action target", false, `unsafe action target "${target}"`);
        }
      }
    }
    const conciergeProviderCheck = checkAiProvider(
      piiMsgRes.json?.provider,
      { requireOpenAI, allowFallback },
      "concierge/messages",
    );
    if (!conciergeProviderCheck.ok) {
      recordStep("recordsd concierge (PII + GPT)", false, conciergeProviderCheck.error);
    }
    if (conciergeProviderCheck.isOpenAI && piiMsgRes.json?.assistantMessage?.role !== "assistant") {
      recordStep(
        "recordsd concierge role check",
        false,
        `expected role="assistant" for openai, got "${piiMsgRes.json?.assistantMessage?.role}"`,
      );
    }
    providersObserved.concierge = conciergeProviderCheck.provider;
    recordStep(
      "recordsd concierge (PII + GPT)",
      true,
      `PII scrubbed, provider=${conciergeProviderCheck.provider}, actions=${Array.isArray(actions) ? actions.length : 0}`,
    );

    const emergencyRes = await fetchJson(
      fetchImpl,
      `${recBase}/v1/private/concierge/messages`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          sessionId,
          consentRevision: conciergeRev,
          preferredLang: "en",
          body: "Help, lost my bag, emergency 112",
        }),
      },
      timeoutMs,
    );
    const emergencyBody = String(emergencyRes.json?.assistantMessage?.body ?? "");
    const emergencyProvider = String(emergencyRes.json?.provider ?? "");
    const validEmergencyProvider =
      emergencyProvider === "playbook_fallback" ||
      (!requireOpenAI && emergencyProvider === "deterministic_playbook");
    if (
      emergencyRes.status !== 200 ||
      !emergencyBody.includes("112") ||
      !emergencyBody.includes("119") ||
      !emergencyBody.includes("1330") ||
      emergencyRes.json?.recommendEscalate !== true ||
      !validEmergencyProvider
    ) {
      recordStep(
        "recordsd concierge emergency 119 fast-path",
        false,
        `HTTP ${emergencyRes.status}, provider=${emergencyProvider}, escalate=${emergencyRes.json?.recommendEscalate}`,
      );
    }
    providersObserved.emergency = emergencyProvider;
    recordStep(
      "recordsd concierge emergency 119 fast-path",
      true,
      `112/119/1330 preserved, provider=${emergencyProvider}`,
    );

    // 7. Memories + Recap generate
    const memoriesRev = revMap.get("memories") ?? 1;
    const memRes = await fetchJson(
      fetchImpl,
      `${recBase}/v1/private/memories`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          consentRevision: memoriesRev,
          consentPurpose: "memories",
          placeId: "nu54-flagship-cafe",
          region: "jongno",
          title: "Myeongdong Flagship Cafe",
          note: "Specialty pour-over with instant tax refund",
          mood: "happy",
          lat: 37.5636,
          lng: 126.9826,
          expenseKrw: 22000,
          taxSavedKrw: 2000,
        }),
      },
      timeoutMs,
    );
    if (memRes.status !== 200 || !memRes.json?.memory?.id) {
      recordStep("recordsd POST /v1/private/memories", false, `HTTP ${memRes.status} ${memRes.rawText}`);
    }

    const recapRes = await fetchJson(
      fetchImpl,
      `${recBase}/v1/private/recap/generate`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          consentRevision: memoriesRev,
          consentPurpose: "memories",
          tripTitle: "Seoul Demo Recap",
          preferredLang: "en",
        }),
      },
      timeoutMs,
    );
    const recap = recapRes.json?.recap;
    if (
      recapRes.status !== 200 ||
      !recap?.narrativeSummary ||
      !recap?.farewellMessage ||
      recap.totalPlaces < 1 ||
      recap.totalSpentKrw < 22000 ||
      recap.totalTaxSavedKrw < 2000
    ) {
      recordStep("recordsd POST /v1/private/recap/generate", false, `HTTP ${recapRes.status} ${recapRes.rawText}`);
    }
    const recapProvider = recap.provider ?? (requireOpenAI ? "" : "deterministic_fallback");
    const recapProviderCheck = checkAiProvider(
      recapProvider,
      { requireOpenAI, allowFallback },
      "recap/generate",
    );
    if (!recapProviderCheck.ok) {
      recordStep("recordsd POST /v1/private/recap/generate", false, recapProviderCheck.error);
    }
    providersObserved.recap = recapProviderCheck.provider;
    recordStep(
      "recordsd POST /v1/private/recap/generate",
      true,
      `places=${recap.totalPlaces}, spent=${recap.totalSpentKrw}, taxSaved=${recap.totalTaxSavedKrw}, provider=${recapProviderCheck.provider}`,
    );

    const openAiActive =
      providersObserved.recommendations === "openai" &&
      providersObserved.concierge === "openai" &&
      providersObserved.recap === "openai";

    return {
      ok: true,
      mode: openAiActive ? "openai" : "fallback",
      providers: providersObserved,
      steps,
    };
  } catch (err) {
    return {
      ok: false,
      mode: "error",
      providers: providersObserved,
      steps,
      error: sanitizeErrorText(err instanceof Error ? err.message : String(err)),
    };
  }
}

function formatReport(result) {
  const lines = ["NU-54V-DK Travel Map & GPT Smoke Verification"];
  lines.push("------------------------------------------------------------");
  for (const s of result.steps) {
    lines.push(`${s.ok ? "[PASS]" : "[FAIL]"} ${s.name}: ${s.detail}`);
  }
  lines.push("------------------------------------------------------------");
  if (result.ok) {
    const modeLabel =
      result.mode === "openai"
        ? 'Live OpenAI GPT (provider === "openai")'
        : `Deterministic/Local Fallback (rec=${result.providers.recommendations ?? "n/a"}, concierge=${result.providers.concierge ?? "n/a"}, recap=${result.providers.recap ?? "n/a"})`;
    lines.push(`RESULT: PASS (${result.steps.length}/${result.steps.length} checks) — ${modeLabel}`);
  } else {
    lines.push(`RESULT: FAIL — ${result.error}`);
  }
  return lines.join("\n") + "\n";
}

export function resolveTargetUrls({ recordsd, places, gateway, env = process.env } = {}) {
  const normalizedGateway = gateway ? String(gateway).trim().replace(/\/+$/, "") : "";
  const recordsdUrl =
    recordsd ??
    env.RECORDSD_URL ??
    env.DEMO_TRAVEL_URL ??
    (normalizedGateway ? `${normalizedGateway}/travel` : "http://127.0.0.1:8091");
  const placesdUrl =
    places ??
    env.PLACESD_URL ??
    env.DEMO_PLACES_URL ??
    (normalizedGateway || "http://127.0.0.1:8098");
  return { recordsdUrl, placesdUrl };
}

async function main() {
  const { values } = parseArgs({
    options: {
      gateway: { type: "string" },
      recordsd: { type: "string" },
      places: { type: "string" },
      "require-openai": { type: "boolean", default: false },
      "allow-fallback": { type: "boolean", default: false },
      "skip-places": { type: "boolean", default: false },
      "timeout-ms": { type: "string", default: "15000" },
      help: { type: "boolean", short: "h", default: false },
    },
    strict: true,
  });

  if (values.help) {
    process.stdout.write(
      [
        "Usage: node deploy/demo/verify-travel-gpt.mjs [options]",
        "",
        "Options:",
        "  --gateway <url>       Single-origin demo-gateway URL (sets default for recordsd (/travel) & placesd)",
        "  --recordsd <url>      recordsd URL (default: RECORDSD_URL or <gateway>/travel or http://127.0.0.1:8091)",
        "  --places <url>        placesd URL (default: PLACESD_URL or <gateway> or http://127.0.0.1:8098)",
        "  --require-openai      Fail unless recommendations, concierge, and recap return provider==='openai'",
        "  --allow-fallback      Explicitly allow deterministic/local fallback when OPENAI_API_KEY is unset",
        "  --skip-places         Skip placesd map/catalog checks",
        "  --timeout-ms <ms>     Per-request HTTP timeout in ms (default: 15000)",
        "",
      ].join("\n"),
    );
    return;
  }

  const { recordsdUrl, placesdUrl } = resolveTargetUrls({
    recordsd: values.recordsd,
    places: values.places,
    gateway: values.gateway,
  });
  const timeoutMs = Math.max(500, Number(values["timeout-ms"]));

  const result = await runTravelGptVerification({
    recordsdUrl,
    placesdUrl,
    requireOpenAI: values["require-openai"],
    allowFallback: values["allow-fallback"],
    skipPlaces: values["skip-places"],
    timeoutMs,
  });

  process.stdout.write(formatReport(result));
  if (!result.ok) {
    process.exitCode = 1;
  }
}

const isDirectRun =
  Boolean(process.argv[1]) && pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url;

if (isDirectRun) {
  main().catch((err) => {
    process.stderr.write(`ERROR: ${sanitizeErrorText(err instanceof Error ? err.message : String(err))}\n`);
    process.exit(1);
  });
}
