#!/usr/bin/env node
/**
 * NU-54V-DK Unified Single-Origin Demo Gateway (Zero-Dependency Node.js)
 *
 * Unifies all local loopback demo daemons behind ONE loopback HTTP/WebSocket listener
 * (default: http://127.0.0.1:8080) so a single Tailscale Funnel / Cloudflare Named Tunnel /
 * ngrok static domain / Caddy TLS terminator can expose the entire stack without
 * random per-service quick-tunnel URL churn.
 *
 * Verified upstream defaults against actual product source code:
 *   - P05 opsd               -> http://127.0.0.1:8090  (cmd/opsd/main.go:31)
 *   - P07 indexer (exchange) -> http://127.0.0.1:8081  (cmd/indexer/exchange.go:297)
 *   - P09 recordsd (--dev)   -> http://127.0.0.1:8091  (cmd/recordsd/devmode.go:32)
 *   - P09 placesd            -> http://127.0.0.1:8098  (cmd/placesd/main.go:35 & Dockerfile:14;
 *                               override via DEMO_PLACES_URL=http://127.0.0.1:8093 if custom-bound)
 *   - P08 marketd (serve)    -> http://127.0.0.1:8284  (cmd/marketd/main.go:94)
 *   - P01 device-simulator   -> http://127.0.0.1:8092  (bridge/server.ts:44; HTTP + WS /v2/sim, /v1/nus)
 *   - P07 indexer (v1, opt.) -> unset by default      (set DEMO_INDEXER_V1_URL e.g. http://127.0.0.1:8082;
 *                               note cmd/indexer default is :8080 which collides with gateway :8080)
 *
 * Dual Routing Strategy:
 *   1. Prefix-stripping routes: /ops-api/*, /explorer/*, /travel/*, /places/*, /market/*, /sim/*
 *      (ideal for P05 Web VITE_API_BASE/VITE_EXPLORER_BASE, SimV2BridgeClient, Travel v3 dev URL)
 *   2. Root-path disjoint fallback routes: /v2/sim*, /v1/nus*, /v2/explorer/*, /v2/receipts,
 *      /web/explorer.*, /v1/places, /v1/regions, /v1/region-options, /v1/map*, /v1/reviews/*,
 *      /v1/private/*, /v1/issuer/*, /v1/profile, /v1/wallet/*, /v1/positions/*, /v1/quotes,
 *      /v1/transactions, /v1/executions/*, /v1/approvals/*, and remaining /v2/* -> opsd.
 *      This allows path-less Android/iOS build origins (e.g. NU54_P09_PUBLIC_ORIGIN) to share
 *      the same single HTTPS origin without failing build-tools path validation.
 */

import crypto from "node:crypto";
import http from "node:http";
import https from "node:https";
import net from "node:net";
import path from "node:path";
import tls from "node:tls";
import { pathToFileURL } from "node:url";
import { parseArgs } from "node:util";

const DEFAULT_HOST = "127.0.0.1";
const DEFAULT_PORT = 8080;
const PROBE_TIMEOUT_MS = 1500;
const PROXY_TIMEOUT_MS = 20000;
const SHUTDOWN_GRACE_MS = 3000;
const MAX_NORMALIZED_JSON_BYTES = 2 * 1024 * 1024;
const UUID_V4_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const KST_OFFSET_MS = 9 * 60 * 60 * 1000;
const DEFAULT_REQUIRED_SERVICES = ["opsd", "indexer", "recordsd", "p01-sim"];
const SERVICE_NAME_ALIASES = new Map([
  ["ops", "opsd"],
  ["opsd", "opsd"],
  ["explorer", "indexer"],
  ["indexer", "indexer"],
  ["p07-indexer", "indexer"],
  ["travel", "recordsd"],
  ["recordsd", "recordsd"],
  ["sim", "p01-sim"],
  ["p01-sim", "p01-sim"],
  ["p01-device-simulator", "p01-sim"],
  ["places", "placesd"],
  ["placesd", "placesd"],
  ["market", "marketd"],
  ["marketd", "marketd"],
  ["indexerv1", "indexer-v1"],
  ["indexer-v1", "indexer-v1"],
  ["v1-indexer", "indexer-v1"],
]);

const LOOPBACK_HOSTS = new Set(["127.0.0.1", "::1", "localhost"]);
const HOP_BY_HOP_HEADERS = new Set([
  "connection",
  "keep-alive",
  "proxy-authenticate",
  "proxy-authorization",
  "te",
  "trailers",
  "transfer-encoding",
  "upgrade",
]);

function printUsage() {
  process.stdout.write(
    [
      "Usage: node deploy/demo/demo-gateway.mjs [options]",
      "",
      "Options:",
      "  --host <ip>              Bind host (loopback default: 127.0.0.1)",
      "  --port <port>            Bind port (default: 8080)",
      "  --ops <url>              P05 opsd origin (default: http://127.0.0.1:8090)",
      "  --explorer <url>         P07 charge-exchange/public origin (default: http://127.0.0.1:8081)",
      "  --travel <url>           P09 recordsd origin (default: http://127.0.0.1:8091)",
      "  --places <url>           P09 placesd origin (default: http://127.0.0.1:8098)",
      "  --market <url>           P08 marketd serve origin (default: http://127.0.0.1:8284)",
      "  --sim <url>              P01 simulator origin (default: http://127.0.0.1:8092)",
      "  --v1-indexer <url>       Optional P07 v1 receipts origin (e.g. http://127.0.0.1:8082)",
      "  --required-services <cs> Comma-separated required health services (default: opsd,indexer,recordsd,p01-sim)",
      "  --allow-non-loopback     Explicitly permit non-loopback bind (requires DEMO_GATEWAY_AUTH_TOKEN)",
      "  --public-ingress         Treat all traffic as public ingress (requires auth token, blocks admin/sim routes)",
      "  --auth-token <token>     Bearer token (>= 24 chars) required on protected routes",
      "  --expose-admin           Allow /v2/operations/*, /v2/internal/*, /sim/* on public ingress",
      "  --cors-origins <csv>     Comma-separated allowed origins for places CORS (default: loopback only)",
      "  -h, --help               Show this help",
      "",
      "Environment overrides: DEMO_GATEWAY_HOST, DEMO_GATEWAY_PORT, DEMO_OPS_URL,",
      "DEMO_EXPLORER_URL, DEMO_TRAVEL_URL, PLACESD_URL, DEMO_PLACES_URL,",
      "DEMO_MARKET_URL, DEMO_SIM_URL, DEMO_INDEXER_V1_URL, DEMO_REQUIRED_SERVICES,",
      "DEMO_GATEWAY_ALLOW_NON_LOOPBACK=1, DEMO_GATEWAY_PUBLIC_INGRESS=1, DEMO_GATEWAY_REQUIRE_AUTH=1,",
      "DEMO_GATEWAY_AUTH_TOKEN, DEMO_PUBLIC_ADMIN_ROUTES=1, DEMO_GATEWAY_CORS_ORIGINS",
      "Set any upstream URL env var to \"\" / \"disabled\" / \"none\" to mark that service optional/disabled.",
      "",
    ].join("\n"),
  );
}

function isDisabledOriginValue(raw) {
  if (typeof raw !== "string") return false;
  const normalized = raw.trim().toLowerCase();
  return normalized === "" || normalized === "disabled" || normalized === "none";
}

export function parseRequiredServices(raw, disabledServices = new Set()) {
  if (raw === undefined || raw === null || String(raw).trim() === "") {
    return {
      ok: true,
      value: new Set(DEFAULT_REQUIRED_SERVICES.filter((name) => !disabledServices.has(name))),
    };
  }
  const trimmedRaw = String(raw).trim();
  if (trimmedRaw.toLowerCase() === "none") {
    return { ok: true, value: new Set() };
  }
  const selected = new Set();
  for (const token of trimmedRaw.split(",")) {
    const trimmed = token.trim().toLowerCase();
    if (!trimmed) continue;
    const canonical = SERVICE_NAME_ALIASES.get(trimmed);
    if (!canonical) {
      return { ok: false, error: `unknown service in DEMO_REQUIRED_SERVICES: ${token.trim()}` };
    }
    selected.add(canonical);
  }
  return { ok: true, value: selected };
}

function parseOrigin(raw, name) {
  if (!raw) return { ok: false, error: `${name} is empty` };
  try {
    const parsed = new URL(raw.trim());
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
      return { ok: false, error: `${name} must use http or https` };
    }
    if (!parsed.hostname) {
      return { ok: false, error: `${name} missing hostname` };
    }
    return { ok: true, value: parsed };
  } catch {
    return { ok: false, error: `invalid URL for ${name}: ${raw}` };
  }
}

function isLoopbackHost(host) {
  const normalized = host.trim().toLowerCase().replace(/^\[|\]$/g, "");
  return LOOPBACK_HOSTS.has(normalized) || normalized.startsWith("127.");
}

function parseCorsOrigins(raw) {
  if (raw === undefined || raw === null || String(raw).trim() === "") {
    return { ok: true, value: null };
  }
  const allowed = new Set();
  for (const item of String(raw).split(",")) {
    const trimmed = item.trim();
    if (!trimmed) continue;
    if (trimmed === "*") {
      return { ok: false, error: "wildcard * is forbidden in DEMO_GATEWAY_CORS_ORIGINS" };
    }
    const parsedRes = parseOrigin(trimmed, "DEMO_GATEWAY_CORS_ORIGINS");
    if (!parsedRes.ok) return parsedRes;
    const u = parsedRes.value;
    if (u.pathname !== "/" || u.search !== "" || u.hash !== "" || u.username !== "" || u.password !== "") {
      return { ok: false, error: `CORS origin must not contain path, query, hash, or credentials: ${trimmed}` };
    }
    allowed.add(u.origin);
  }
  if (allowed.size === 0) {
    return { ok: true, value: null };
  }
  return { ok: true, value: allowed };
}

export function buildConfig(argv = process.argv.slice(2)) {
  const parsed = parseArgs({
    args: argv,
    options: {
      host: { type: "string" },
      port: { type: "string" },
      ops: { type: "string" },
      explorer: { type: "string" },
      travel: { type: "string" },
      places: { type: "string" },
      market: { type: "string" },
      sim: { type: "string" },
      "v1-indexer": { type: "string" },
      "required-services": { type: "string" },
      "allow-non-loopback": { type: "boolean", default: false },
      "public-ingress": { type: "boolean", default: false },
      "auth-token": { type: "string" },
      "expose-admin": { type: "boolean", default: false },
      "cors-origins": { type: "string" },
      help: { type: "boolean", short: "h", default: false },
    },
    strict: true,
  });

  if (parsed.values.help) {
    printUsage();
    process.exit(0);
  }

  const host = (parsed.values.host ?? process.env.DEMO_GATEWAY_HOST ?? DEFAULT_HOST).trim();
  const portRaw = parsed.values.port ?? process.env.DEMO_GATEWAY_PORT ?? String(DEFAULT_PORT);
  const port = Number(portRaw);
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    return { ok: false, error: `invalid gateway port: ${portRaw}` };
  }

  const hostIsLoopback = isLoopbackHost(host);
  const allowNonLoopback =
    parsed.values["allow-non-loopback"] || process.env.DEMO_GATEWAY_ALLOW_NON_LOOPBACK === "1";
  if (!allowNonLoopback && !hostIsLoopback) {
    return {
      ok: false,
      error: `refusing non-loopback bind "${host}" without --allow-non-loopback (use a tunnel/reverse proxy in front of 127.0.0.1)`,
    };
  }

  const publicIngress =
    Boolean(parsed.values["public-ingress"]) ||
    process.env.DEMO_GATEWAY_PUBLIC_INGRESS === "1" ||
    allowNonLoopback ||
    !hostIsLoopback;
  const requireAuth = publicIngress || process.env.DEMO_GATEWAY_REQUIRE_AUTH === "1";
  const authToken = (parsed.values["auth-token"] ?? process.env.DEMO_GATEWAY_AUTH_TOKEN ?? "").trim();

  if (requireAuth && (authToken.length < 24 || /[\r\n\s]/.test(authToken))) {
    return {
      ok: false,
      error: "DEMO_GATEWAY_AUTH_TOKEN (>= 24 non-whitespace chars) is required for non-loopback or public-ingress mode",
    };
  }
  if (authToken !== "" && (authToken.length < 24 || /[\r\n\s]/.test(authToken))) {
    return {
      ok: false,
      error: "DEMO_GATEWAY_AUTH_TOKEN must be at least 24 non-whitespace characters",
    };
  }

  const exposeAdmin =
    Boolean(parsed.values["expose-admin"]) ||
    process.env.DEMO_PUBLIC_ADMIN_ROUTES === "1" ||
    process.env.DEMO_GATEWAY_EXPOSE_ADMIN === "1";

  const corsRes = parseCorsOrigins(parsed.values["cors-origins"] ?? process.env.DEMO_GATEWAY_CORS_ORIGINS);
  if (!corsRes.ok) return corsRes;

  const targets = {};
  const specs = [
    ["ops", "opsd", parsed.values.ops ?? process.env.DEMO_OPS_URL ?? "http://127.0.0.1:8090"],
    ["explorer", "indexer", parsed.values.explorer ?? process.env.DEMO_EXPLORER_URL ?? "http://127.0.0.1:8081"],
    ["travel", "recordsd", parsed.values.travel ?? process.env.DEMO_TRAVEL_URL ?? "http://127.0.0.1:8091"],
    [
      "places",
      "placesd",
      parsed.values.places ?? process.env.PLACESD_URL ?? process.env.DEMO_PLACES_URL ?? "http://127.0.0.1:8098",
    ],
    ["market", "marketd", parsed.values.market ?? process.env.DEMO_MARKET_URL ?? "http://127.0.0.1:8284"],
    ["sim", "p01-sim", parsed.values.sim ?? process.env.DEMO_SIM_URL ?? "http://127.0.0.1:8092"],
    ["indexerV1", "indexer-v1", parsed.values["v1-indexer"] ?? process.env.DEMO_INDEXER_V1_URL ?? ""],
  ];

  const disabledServices = new Set();
  for (const [key, healthName, rawUrl] of specs) {
    if (isDisabledOriginValue(rawUrl)) {
      targets[key] = null;
      disabledServices.add(healthName);
      continue;
    }
    const res = parseOrigin(rawUrl, key);
    if (!res.ok) return res;
    targets[key] = res.value;
  }

  const reqServicesRaw = parsed.values["required-services"] ?? process.env.DEMO_REQUIRED_SERVICES;
  const reqServicesRes = parseRequiredServices(reqServicesRaw, disabledServices);
  if (!reqServicesRes.ok) return reqServicesRes;

  return {
    ok: true,
    value: {
      host,
      port,
      targets,
      requiredServices: reqServicesRes.value,
      allowNonLoopback,
      publicIngress,
      enforceAuth: requireAuth || authToken !== "",
      authToken,
      exposeAdmin,
      corsAllowedOrigins: corsRes.value,
    },
  };
}

function stripPrefix(pathname, prefix) {
  if (pathname === prefix || pathname === `${prefix}/`) return "/";
  if (pathname.startsWith(`${prefix}/`)) return pathname.slice(prefix.length);
  return pathname;
}

function splitUrlPathAndSearch(rawUrl) {
  const qIndex = rawUrl.indexOf("?");
  if (qIndex === -1) return { pathname: rawUrl || "/", search: "" };
  return {
    pathname: rawUrl.slice(0, qIndex) || "/",
    search: rawUrl.slice(qIndex),
  };
}

/**
 * Resolves incoming request URL into an upstream service target + rewritten path.
 * Supports BOTH explicit path prefixes (/ops-api/*, /explorer/*, etc.) AND
 * disjoint root-path API routes so path-less mobile origins can share one host.
 */
export function resolveRoute(rawUrl, targets) {
  const { pathname, search } = splitUrlPathAndSearch(rawUrl || "/");

  const prefixMap = [
    { prefix: "/ops-api", service: "ops", url: targets.ops, ws: false },
    { prefix: "/explorer", service: "explorer", url: targets.explorer, ws: false },
    { prefix: "/travel", service: "travel", url: targets.travel, ws: false },
    { prefix: "/places", service: "places", url: targets.places, ws: false },
    { prefix: "/market", service: "market", url: targets.market, ws: false },
    { prefix: "/sim", service: "sim", url: targets.sim, ws: true },
    ...(targets.indexerV1 ? [{ prefix: "/v1-indexer", service: "indexerV1", url: targets.indexerV1, ws: false }] : []),
  ];

  for (const entry of prefixMap) {
    if (pathname === entry.prefix || pathname.startsWith(`${entry.prefix}/`)) {
      if (!entry.url) return null;
      const stripped = stripPrefix(pathname, entry.prefix);
      return {
        service: entry.service,
        target: entry.url,
        targetPath: `${stripped}${search}`,
        wsAllowed: entry.ws,
        mode: "prefix",
      };
    }
  }

  // Root-path fallback routing for path-less clients (e.g. NU54_P09_PUBLIC_ORIGIN, SimV2Bridge)
  if (
    pathname === "/v2/sim" ||
    pathname.startsWith("/v2/sim/") ||
    pathname === "/v1/nus" ||
    pathname.startsWith("/v1/nus/")
  ) {
    return targets.sim
      ? { service: "sim", target: targets.sim, targetPath: `${pathname}${search}`, wsAllowed: true, mode: "root" }
      : null;
  }

  if (
    pathname.startsWith("/v2/explorer/") ||
    pathname === "/v2/explorer" ||
    pathname === "/v2/receipts" ||
    pathname === "/web/explorer.js" ||
    pathname === "/web/explorer.css"
  ) {
    return targets.explorer
      ? {
          service: "explorer",
          target: targets.explorer,
          targetPath: `${pathname}${search}`,
          wsAllowed: false,
          mode: "root",
        }
      : null;
  }

  if (
    pathname === "/v1/places" ||
    pathname.startsWith("/v1/places/") ||
    pathname === "/v1/regions" ||
    pathname.startsWith("/v1/regions/") ||
    pathname === "/v1/region-options" ||
    pathname === "/v1/map" ||
    pathname.startsWith("/v1/map/") ||
    pathname.startsWith("/v1/reviews/")
  ) {
    return targets.places
      ? {
          service: "places",
          target: targets.places,
          targetPath: `${pathname}${search}`,
          wsAllowed: false,
          mode: "root",
        }
      : null;
  }

  if (pathname.startsWith("/v1/private/") || pathname.startsWith("/v1/issuer/")) {
    return targets.travel
      ? {
          service: "travel",
          target: targets.travel,
          targetPath: `${pathname}${search}`,
          wsAllowed: false,
          mode: "root",
        }
      : null;
  }

  if (
    pathname === "/v1/profile" ||
    pathname.startsWith("/v1/wallet/") ||
    pathname.startsWith("/v1/positions/") ||
    pathname === "/v1/quotes" ||
    pathname === "/v1/transactions" ||
    pathname.startsWith("/v1/executions/") ||
    pathname.startsWith("/v1/approvals/")
  ) {
    return targets.market
      ? {
          service: "market",
          target: targets.market,
          targetPath: `${pathname}${search}`,
          wsAllowed: false,
          mode: "root",
        }
      : null;
  }

  if (targets.indexerV1 && pathname.startsWith("/receipts/")) {
    return {
      service: "indexerV1",
      target: targets.indexerV1,
      targetPath: `${pathname}${search}`,
      wsAllowed: false,
      mode: "root",
    };
  }

  if (pathname.startsWith("/v2/")) {
    return targets.ops
      ? {
          service: "ops",
          target: targets.ops,
          targetPath: `${pathname}${search}`,
          wsAllowed: false,
          mode: "root",
        }
      : null;
  }

  return null;
}

/**
 * Matches GET /v2/customer/stores and GET /v2/customer/stores/:branch (excluding /menu/* subpaths).
 */
export function isCustomerStoresPath(rawPath) {
  const { pathname } = splitUrlPathAndSearch(rawPath || "/");
  if (pathname === "/v2/customer/stores") return true;
  if (!pathname.startsWith("/v2/customer/stores/")) return false;
  const remainder = pathname.slice("/v2/customer/stores/".length);
  return remainder.length > 0 && !remainder.includes("/");
}

/**
 * Matches GET /v2/customer/stores/:branch/menu/:page.
 */
export function isCustomerMenuPath(rawPath) {
  const { pathname } = splitUrlPathAndSearch(rawPath || "/");
  return /^\/v2\/customer\/stores\/[^/]+\/menu\/[^/]+$/.test(pathname);
}

/**
 * Returns a valid lowercase UUIDv4 string: preserves valid UUIDv4 inputs and derives a
 * deterministic UUIDv4 via SHA-256 for non-UUID dev branch identifiers.
 */
export function deterministicUuidV4(seed) {
  const raw = typeof seed === "string" ? seed.trim() : "";
  if (UUID_V4_RE.test(raw)) {
    return raw.toLowerCase();
  }
  const digest = crypto.createHash("sha256").update(`nu54-dev-branch:${raw}`).digest();
  digest[6] = (digest[6] & 0x0f) | 0x40;
  digest[8] = (digest[8] & 0x3f) | 0x80;
  const hex = digest.subarray(0, 16).toString("hex");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20, 32)}`;
}

/**
 * Computes a validated StoreStatus object in Asia/Seoul (KST, UTC+9) matching
 * products/p02-user-app/src/merchant/storeDirectory.ts invariants.
 */
export function deriveKstStoreStatus(rawMode, now = new Date()) {
  const kst = new Date(now.getTime() + KST_OFFSET_MS);
  // JS getUTCDay(): 0=Sun..6=Sat -> storeDirectory weekday: 0=Mon..6=Sun
  const weekday = (kst.getUTCDay() + 6) % 7;
  const time = `${String(kst.getUTCHours()).padStart(2, "0")}:${String(kst.getUTCMinutes()).padStart(2, "0")}`;
  const mode = typeof rawMode === "string" ? rawMode.trim().toLowerCase() : "open";

  if (mode === "busy") {
    return { mode: "busy", orderable: true, weekday, time };
  }
  if (mode === "paused") {
    return { mode: "paused", orderable: false, reason: "paused", weekday, time };
  }
  if (mode === "closed") {
    return { mode: "closed", orderable: false, reason: "outside_hours", weekday, time };
  }
  return { mode: "open", orderable: true, weekday, time };
}

/**
 * Normalizes a single store entry ONLY when opsd --dev fields are incomplete (missing
 * branchRef or status). Full production entries containing both branchRef and status
 * are returned untouched.
 */
export function normalizeCustomerStoreEntry(entry, now = new Date()) {
  if (!entry || typeof entry !== "object" || Array.isArray(entry)) {
    return { entry, modified: false };
  }
  const hasBranchRef = typeof entry.branchRef === "string" && UUID_V4_RE.test(entry.branchRef);
  const hasStatus = Boolean(entry.status && typeof entry.status === "object" && !Array.isArray(entry.status));
  if (hasBranchRef && hasStatus) {
    return { entry, modified: false };
  }
  if (!("branch" in entry) && !hasBranchRef) {
    return { entry, modified: false };
  }

  const branchRef = hasBranchRef
    ? entry.branchRef.toLowerCase()
    : deterministicUuidV4(typeof entry.branch === "string" ? entry.branch : String(entry.name ?? ""));
  const status = hasStatus ? entry.status : deriveKstStoreStatus(entry.mode, now);

  return {
    modified: true,
    entry: {
      ...entry,
      branchRef,
      status,
    },
  };
}

/**
 * Normalizes opsd --dev /v2/customer/stores and /v2/customer/stores/:branch JSON payloads.
 * Leaves full production responses and non-store payloads completely untouched.
 */
export function normalizeCustomerStoresPayload(rawBody, isSingleStore, now = new Date()) {
  let parsed;
  try {
    parsed = JSON.parse(rawBody.toString("utf8"));
  } catch {
    return { body: rawBody, modified: false };
  }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
    return { body: rawBody, modified: false };
  }

  if (isSingleStore) {
    const res = normalizeCustomerStoreEntry(parsed, now);
    if (!res.modified) {
      return { body: rawBody, modified: false };
    }
    return { body: Buffer.from(JSON.stringify(res.entry), "utf8"), modified: true };
  }

  if (!Array.isArray(parsed.stores)) {
    return { body: rawBody, modified: false };
  }

  let anyModified = false;
  const nextStores = parsed.stores.map((item) => {
    const res = normalizeCustomerStoreEntry(item, now);
    if (res.modified) anyModified = true;
    return res.entry;
  });
  if (!anyModified) {
    return { body: rawBody, modified: false };
  }
  return {
    body: Buffer.from(JSON.stringify({ ...parsed, stores: nextStores }), "utf8"),
    modified: true,
  };
}

/**
 * Normalizes opsd --dev /v2/customer/stores/:branch/menu/:page JSON payloads so
 * @nu54/protocol assertCommerceCatalogPage, readOrderState, and readShopIdentity succeed.
 * Leaves full production responses completely untouched.
 */
export function normalizeCustomerMenuPayload(rawBody, now = new Date()) {
  let parsed;
  try {
    parsed = JSON.parse(rawBody.toString("utf8"));
  } catch {
    return { body: rawBody, modified: false };
  }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed) || !Array.isArray(parsed.catalog)) {
    return { body: rawBody, modified: false };
  }

  let modified = false;
  const defaultExpiresAt = new Date(now.getTime() + 24 * 60 * 60 * 1000).toISOString();

  const nextCatalog = parsed.catalog.map((row) => {
    if (!row || typeof row !== "object" || Array.isArray(row)) return row;
    let rowModified = false;
    const nextRow = { ...row };

    if (typeof nextRow.expiresAt !== "string" || !Number.isFinite(Date.parse(nextRow.expiresAt))) {
      nextRow.expiresAt = defaultExpiresAt;
      rowModified = true;
    }

    if (nextRow.metadata && typeof nextRow.metadata === "object" && !Array.isArray(nextRow.metadata)) {
      const meta = { ...nextRow.metadata };
      let metaModified = false;
      if ("takeAway" in meta && meta.takeAway !== true) {
        delete meta.takeAway;
        metaModified = true;
      }
      if ("taxRefund" in meta && (meta.taxRefund !== true || meta.tax !== "vat10" || meta.takeAway !== true)) {
        delete meta.taxRefund;
        metaModified = true;
      }
      if (metaModified) {
        nextRow.metadata = meta;
        rowModified = true;
      }
    }

    if (rowModified) modified = true;
    return rowModified ? nextRow : row;
  });

  let nextOrderState = parsed.orderState;
  if (nextOrderState && typeof nextOrderState === "object" && !Array.isArray(nextOrderState)) {
    const itr = nextOrderState.instantTaxRefund;
    if (itr && typeof itr === "object" && !Array.isArray(itr)) {
      const nextItr = { ...itr };
      let itrModified = false;
      if (typeof nextItr.minWon === "number" && Number.isFinite(nextItr.minWon)) {
        nextItr.minWon = String(Math.trunc(nextItr.minWon));
        itrModified = true;
      }
      if (typeof nextItr.maxWon === "number" && Number.isFinite(nextItr.maxWon)) {
        nextItr.maxWon = String(Math.trunc(nextItr.maxWon));
        itrModified = true;
      }
      if (itrModified) {
        nextOrderState = { ...nextOrderState, instantTaxRefund: nextItr };
        modified = true;
      }
    }
  }

  let nextShop = parsed.shop;
  if (
    nextShop === undefined &&
    typeof parsed.branch === "string" &&
    typeof parsed.label === "string" &&
    parsed.label.trim().length > 0
  ) {
    nextShop = {
      branch: deterministicUuidV4(parsed.branch),
      branchLabel: parsed.label.trim(),
    };
    modified = true;
  }

  if (!modified) {
    return { body: rawBody, modified: false };
  }

  const nextPayload = {
    ...parsed,
    catalog: nextCatalog,
    ...(nextOrderState !== undefined ? { orderState: nextOrderState } : {}),
    ...(nextShop !== undefined ? { shop: nextShop } : {}),
  };
  return {
    body: Buffer.from(JSON.stringify(nextPayload), "utf8"),
    modified: true,
  };
}

async function probeService(spec) {
  if (!spec.target) {
    return {
      name: spec.name,
      required: spec.required,
      ok: false,
      status: null,
      latencyMs: 0,
      target: null,
      probePath: spec.probePath,
      disabled: true,
    };
  }

  const startedAt = Date.now();
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), PROBE_TIMEOUT_MS);
  const probeUrl = new URL(spec.probePath, spec.target);

  try {
    const res = await fetch(probeUrl, {
      method: "GET",
      signal: controller.signal,
      redirect: "manual",
    });
    // Consume/cancel body to prevent open socket retention.
    await res.body?.cancel();
    return {
      name: spec.name,
      required: spec.required,
      ok: res.status >= 200 && res.status < 400,
      status: res.status,
      latencyMs: Date.now() - startedAt,
      target: spec.target.origin,
      probePath: spec.probePath,
    };
  } catch (err) {
    return {
      name: spec.name,
      required: spec.required,
      ok: false,
      status: null,
      latencyMs: Date.now() - startedAt,
      target: spec.target.origin,
      probePath: spec.probePath,
      error: err instanceof Error ? err.message : String(err),
    };
  } finally {
    clearTimeout(timer);
  }
}

function defaultRequiredServicesForTargets(targets) {
  const disabled = new Set();
  if (!targets.ops) disabled.add("opsd");
  if (!targets.explorer) disabled.add("indexer");
  if (!targets.travel) disabled.add("recordsd");
  if (!targets.sim) disabled.add("p01-sim");
  return new Set(DEFAULT_REQUIRED_SERVICES.filter((name) => !disabled.has(name)));
}

export async function collectHealth(targets, requiredServices) {
  const reqSet = requiredServices ?? defaultRequiredServicesForTargets(targets);
  const probes = [
    { name: "opsd", required: reqSet.has("opsd"), target: targets.ops, probePath: "/healthz" },
    { name: "indexer", required: reqSet.has("indexer"), target: targets.explorer, probePath: "/v2/explorer/exchange" },
    { name: "recordsd", required: reqSet.has("recordsd"), target: targets.travel, probePath: "/healthz" },
    { name: "p01-sim", required: reqSet.has("p01-sim"), target: targets.sim, probePath: "/healthz" },
    { name: "placesd", required: reqSet.has("placesd"), target: targets.places, probePath: "/v1/regions" },
    { name: "marketd", required: reqSet.has("marketd"), target: targets.market, probePath: "/v1/profile" },
  ];
  if (targets.indexerV1 || reqSet.has("indexer-v1")) {
    probes.push({ name: "indexer-v1", required: reqSet.has("indexer-v1"), target: targets.indexerV1, probePath: "/healthz" });
  }

  const results = await Promise.all(probes.map((spec) => probeService(spec)));
  const services = {};
  for (const item of results) {
    services[item.name] = item;
  }
  const coreOk = results.filter((r) => r.required).every((r) => r.ok);
  const allOk = results.every((r) => r.ok);
  return {
    ok: coreOk,
    allOk,
    gateway: "nu54-demo-gateway",
    checkedAt: new Date().toISOString(),
    services,
  };
}

function sendJson(res, status, payload) {
  if (res.writableEnded) return;
  const body = JSON.stringify(payload, null, 2);
  res.writeHead(status, {
    "Content-Type": "application/json; charset=utf-8",
    "Cache-Control": "no-store",
    "X-Content-Type-Options": "nosniff",
  });
  res.end(body);
}

function renderIndexHtml(targets) {
  const rows = [
    ["/ops-api/*", targets.ops?.origin ?? "(disabled)", "P05 opsd (Backoffice / Customer / Exchange API)"],
    ["/explorer/*", targets.explorer?.origin ?? "(disabled)", "P07 indexer charge-exchange (Explorer UI & API)"],
    ["/travel/*", targets.travel?.origin ?? "(disabled)", "P09 recordsd (Private Travel / Concierge / Memories)"],
    ["/places/*", targets.places?.origin ?? "(disabled)", "P09 placesd (Signed Public Catalog & Map Tiles)"],
    ["/market/*", targets.market?.origin ?? "(disabled)", "P08 marketd serve (MarketLab Quotes & Relay)"],
    ["/sim/*", targets.sim?.origin ?? "(disabled)", "P01 C-HAL Simulator UI & WS (/sim/v2/sim)"],
  ];
  if (targets.indexerV1) {
    rows.push(["/v1-indexer/*", targets.indexerV1.origin, "P07 v1 receipts indexer"]);
  }
  const tableRows = rows
    .map(
      ([prefix, origin, desc]) =>
        `<tr><td><code>${prefix}</code></td><td><code>${origin}</code></td><td>${desc}</td></tr>`,
    )
    .join("\n");

  return `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>NU-54V-DK Unified Demo Gateway</title>
  <style>
    body { font-family: ui-sans-serif, system-ui, -apple-system, sans-serif; margin: 2rem auto; max-width: 900px; padding: 0 1rem; color: #0f172a; background: #f8fafc; }
    h1 { font-size: 1.4rem; margin-bottom: 0.25rem; }
    .meta { color: #475569; margin-bottom: 1.5rem; font-size: 0.9rem; }
    .card { background: #fff; border: 1px solid #cbd5e1; border-radius: 10px; padding: 1rem 1.25rem; margin-bottom: 1rem; }
    table { width: 100%; border-collapse: collapse; font-size: 0.9rem; }
    th, td { text-align: left; padding: 0.5rem 0.6rem; border-bottom: 1px solid #e2e8f0; }
    code { background: #f1f5f9; padding: 0.15rem 0.35rem; border-radius: 4px; font-size: 0.85em; }
    a { color: #2563eb; text-decoration: none; font-weight: 600; }
    a:hover { text-decoration: underline; }
    pre { background: #0f172a; color: #e2e8f0; padding: 0.85rem; border-radius: 8px; overflow-x: auto; font-size: 0.8rem; }
    button { background: #0f172a; color: #fff; border: 0; border-radius: 6px; padding: 0.45rem 0.85rem; cursor: pointer; font-weight: 600; }
  </style>
</head>
<body>
  <h1>NU-54V-DK Unified Single-Origin Demo Gateway</h1>
  <p class="meta">Quick links: <a href="/sim/">P01 Board Simulator UI</a> · <a href="/explorer/">P07 Exchange Explorer</a> · <a href="/demo/healthz">JSON Health Probe</a></p>
  <div class="card">
    <table>
      <thead><tr><th>Gateway Prefix</th><th>Upstream Target</th><th>Service</th></tr></thead>
      <tbody>${tableRows}</tbody>
    </table>
  </div>
  <div class="card">
    <button id="refresh" type="button">Refresh /demo/healthz</button>
    <pre id="health">Loading /demo/healthz...</pre>
  </div>
  <script>
    async function load() {
      const el = document.getElementById("health");
      try {
        const res = await fetch("/demo/healthz");
        const data = await res.json();
        el.textContent = JSON.stringify(data, null, 2);
      } catch (err) {
        el.textContent = "Health probe failed: " + (err && err.message ? err.message : String(err));
      }
    }
    document.getElementById("refresh").addEventListener("click", load);
    load();
  </script>
</body>
</html>`;
}

function buildUpstreamHeaders(reqHeaders, targetHost, clientAddr, proto) {
  const out = {};
  for (const [key, value] of Object.entries(reqHeaders)) {
    if (value === undefined) continue;
    const lower = key.toLowerCase();
    if (HOP_BY_HOP_HEADERS.has(lower) || lower === "host") continue;
    out[key] = value;
  }
  out.host = targetHost;
  const priorFor = typeof reqHeaders["x-forwarded-for"] === "string" ? reqHeaders["x-forwarded-for"] : "";
  if (clientAddr) {
    out["x-forwarded-for"] = priorFor ? `${priorFor}, ${clientAddr}` : clientAddr;
  }
  out["x-forwarded-host"] = reqHeaders.host ?? targetHost;
  out["x-forwarded-proto"] = reqHeaders["x-forwarded-proto"] ?? proto;
  return out;
}

export function resolvePlacesCorsOrigin(originHeader, corsAllowedOrigins = null) {
  if (typeof originHeader !== "string" || originHeader.trim() === "") {
    return null;
  }
  let parsed;
  try {
    parsed = new URL(originHeader.trim());
  } catch {
    return null;
  }
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
    return null;
  }
  if (
    parsed.username !== "" ||
    parsed.password !== "" ||
    parsed.pathname !== "/" ||
    parsed.search !== "" ||
    parsed.hash !== ""
  ) {
    return null;
  }
  if (corsAllowedOrigins instanceof Set) {
    return corsAllowedOrigins.has(parsed.origin) ? parsed.origin : null;
  }
  const hostname = parsed.hostname.toLowerCase().replace(/^\[|\]$/g, "");
  if (hostname === "localhost" || hostname === "127.0.0.1" || hostname === "::1") {
    return parsed.origin;
  }
  return null;
}

function normalizePathname(rawPathname) {
  if (typeof rawPathname !== "string" || rawPathname.includes("\\")) {
    return null;
  }
  let decoded;
  try {
    decoded = decodeURIComponent(rawPathname);
  } catch {
    return null;
  }
  if (decoded.includes("\0") || decoded.includes("\\")) {
    return null;
  }
  const normalized = path.posix.normalize(decoded.startsWith("/") ? decoded : `/${decoded}`);
  return normalized.startsWith("/") ? normalized : `/${normalized}`;
}

export function isSensitiveAdminOrSimPath(rawPathname) {
  const normalized = normalizePathname(rawPathname);
  if (!normalized) return true;
  const prefixes = [
    "/v2/operations",
    "/ops-api/v2/operations",
    "/v2/internal",
    "/ops-api/v2/internal",
    "/sim",
    "/v2/sim",
    "/v1/nus",
  ];
  return prefixes.some((prefix) => normalized === prefix || normalized.startsWith(`${prefix}/`));
}

function parseHostnameFromHeader(rawHeader) {
  if (typeof rawHeader !== "string") return "";
  const first = rawHeader.split(",")[0].trim();
  if (!first) return "";
  try {
    return new URL(`http://${first}`).hostname;
  } catch {
    return "";
  }
}

function isRequestNonLoopback(req) {
  const remoteAddr = req.socket?.remoteAddress;
  if (remoteAddr && !isLoopbackHost(remoteAddr)) {
    return true;
  }
  if (req.headers["cf-connecting-ip"]) {
    return true;
  }
  const xffHost = parseHostnameFromHeader(req.headers["x-forwarded-host"]);
  if (xffHost && !isLoopbackHost(xffHost)) {
    return true;
  }
  const hostHeader = parseHostnameFromHeader(req.headers.host);
  if (hostHeader && !isLoopbackHost(hostHeader)) {
    return true;
  }
  return false;
}

function constantTimeEqual(a, b) {
  const ha = crypto.createHash("sha256").update(String(a), "utf8").digest();
  const hb = crypto.createHash("sha256").update(String(b), "utf8").digest();
  return crypto.timingSafeEqual(ha, hb);
}

function isAuthorizedRequest(req, authToken) {
  if (!authToken) return false;
  const authHeader = req.headers.authorization;
  if (typeof authHeader === "string") {
    const spaceIdx = authHeader.indexOf(" ");
    if (spaceIdx > 0 && authHeader.slice(0, spaceIdx).toLowerCase() === "bearer") {
      const candidate = authHeader.slice(spaceIdx + 1).trim();
      if (candidate.length > 0 && constantTimeEqual(candidate, authToken)) {
        return true;
      }
    }
  }
  const altToken = req.headers["x-demo-gateway-token"];
  if (typeof altToken === "string" && altToken.trim().length > 0) {
    return constantTimeEqual(altToken.trim(), authToken);
  }
  return false;
}

function forwardHttp(req, res, route, proxyTimeoutMs = PROXY_TIMEOUT_MS, corsAllowedOrigins = null) {
  if (route.service === "places" && req.method === "OPTIONS") {
    const allowedOrigin = resolvePlacesCorsOrigin(req.headers.origin, corsAllowedOrigins);
    if (req.headers.origin && !allowedOrigin) {
      res.writeHead(403, {
        "Content-Type": "application/json; charset=utf-8",
        "Cache-Control": "no-store",
        "X-Content-Type-Options": "nosniff",
        Vary: "Origin",
      });
      res.end(JSON.stringify({ ok: false, error: "CORS_ORIGIN_FORBIDDEN" }));
      return;
    }
    const headers = {
      Vary: "Origin",
      "Access-Control-Allow-Methods": "GET, HEAD, OPTIONS",
      "Access-Control-Allow-Headers": "Content-Type, If-None-Match, If-Modified-Since, Range",
      "Access-Control-Max-Age": "600",
    };
    if (allowedOrigin) {
      headers["Access-Control-Allow-Origin"] = allowedOrigin;
    }
    res.writeHead(204, headers);
    res.end();
    return;
  }

  const target = route.target;
  if (!target) {
    sendJson(res, 503, { ok: false, error: "SERVICE_DISABLED", service: route.service });
    return;
  }
  const isHttps = target.protocol === "https:";
  const transport = isHttps ? https : http;
  const targetPort = Number(target.port) || (isHttps ? 443 : 80);
  const clientAddr = req.socket.remoteAddress ?? "";
  const proto = req.headers["x-forwarded-proto"] ?? "http";
  const headers = buildUpstreamHeaders(req.headers, target.host, clientAddr, String(proto));

  const isStoreLookup =
    route.service === "ops" && req.method === "GET" && isCustomerStoresPath(route.targetPath);
  const isMenuLookup =
    route.service === "ops" && req.method === "GET" && isCustomerMenuPath(route.targetPath);
  if (isStoreLookup || isMenuLookup) {
    // Request uncompressed JSON only on dev store/menu endpoints so normalization never corrupts gzip.
    delete headers["accept-encoding"];
  }

  const upstreamReq = transport.request(
    {
      hostname: target.hostname,
      port: targetPort,
      path: route.targetPath,
      method: req.method,
      headers,
      timeout: proxyTimeoutMs,
    },
    (upstreamRes) => {
      if (res.writableEnded) {
        upstreamRes.resume();
        return;
      }
      const replyHeaders = {};
      for (const [k, v] of Object.entries(upstreamRes.headers)) {
        if (v === undefined || HOP_BY_HOP_HEADERS.has(k.toLowerCase())) continue;
        replyHeaders[k] = v;
      }
      if (route.service === "places") {
        for (const k of Object.keys(replyHeaders)) {
          const lower = k.toLowerCase();
          if (
            lower === "access-control-allow-origin" ||
            lower === "access-control-allow-methods" ||
            lower === "access-control-allow-headers" ||
            lower === "access-control-allow-credentials" ||
            lower === "access-control-expose-headers"
          ) {
            delete replyHeaders[k];
          }
        }
        replyHeaders.Vary = "Origin";
        const allowedOrigin = resolvePlacesCorsOrigin(req.headers.origin, corsAllowedOrigins);
        if (allowedOrigin) {
          replyHeaders["Access-Control-Allow-Origin"] = allowedOrigin;
          replyHeaders["Access-Control-Expose-Headers"] = "X-NU54-Tile-Source, ETag, Cache-Control";
        }
      }

      const contentType = String(upstreamRes.headers["content-type"] ?? "").toLowerCase();
      if ((isStoreLookup || isMenuLookup) && upstreamRes.statusCode === 200 && contentType.includes("application/json")) {
        const isSingleStore =
          isStoreLookup && splitUrlPathAndSearch(route.targetPath).pathname !== "/v2/customer/stores";
        const chunks = [];
        let totalBytes = 0;
        let overflowed = false;

        upstreamRes.on("data", (chunk) => {
          if (overflowed) return;
          totalBytes += chunk.length;
          if (totalBytes > MAX_NORMALIZED_JSON_BYTES) {
            overflowed = true;
            if (!res.headersSent) {
              res.writeHead(upstreamRes.statusCode ?? 200, replyHeaders);
            }
            for (const prev of chunks) res.write(prev);
            chunks.length = 0;
            res.write(chunk);
            upstreamRes.pipe(res);
            return;
          }
          chunks.push(chunk);
        });

        upstreamRes.on("end", () => {
          if (overflowed || res.writableEnded) return;
          const raw = Buffer.concat(chunks);
          const normalized = isMenuLookup
            ? normalizeCustomerMenuPayload(raw)
            : normalizeCustomerStoresPayload(raw, isSingleStore);
          if (normalized.modified) {
            for (const k of Object.keys(replyHeaders)) {
              if (k.toLowerCase() === "content-length") delete replyHeaders[k];
            }
            replyHeaders["Content-Length"] = String(normalized.body.length);
          }
          res.writeHead(upstreamRes.statusCode ?? 200, replyHeaders);
          res.end(normalized.body);
        });

        upstreamRes.on("error", () => {
          if (!res.destroyed) res.destroy();
        });
        return;
      }

      res.writeHead(upstreamRes.statusCode ?? 502, replyHeaders);
      upstreamRes.pipe(res);
      upstreamRes.on("error", () => {
        if (!res.destroyed) res.destroy();
      });
    },
  );

  upstreamReq.on("timeout", () => {
    upstreamReq.destroy(new Error("UPSTREAM_TIMEOUT"));
  });

  upstreamReq.on("error", (err) => {
    if (!res.headersSent && !res.writableEnded) {
      const timedOut = err.message === "UPSTREAM_TIMEOUT";
      sendJson(res, timedOut ? 504 : 502, {
        ok: false,
        error: timedOut ? "GATEWAY_TIMEOUT" : "BAD_GATEWAY",
        service: route.service,
        target: target.origin,
        detail: err.message,
      });
    } else if (!res.destroyed) {
      res.destroy();
    }
  });

  req.on("aborted", () => {
    if (!upstreamReq.destroyed) upstreamReq.destroy();
  });
  res.on("close", () => {
    if (!res.writableEnded && !upstreamReq.destroyed) upstreamReq.destroy();
  });

  req.pipe(upstreamReq);
}

function writeSocketErrorResponse(clientSocket, statusCode, statusText, payload) {
  if (!clientSocket || clientSocket.destroyed) return;
  const body = payload ? JSON.stringify(payload) : "";
  const headers = [
    `HTTP/1.1 ${statusCode} ${statusText}`,
    "Connection: close",
    "Cache-Control: no-store",
    "X-Content-Type-Options: nosniff",
  ];
  if (body) {
    headers.push("Content-Type: application/json; charset=utf-8");
    headers.push(`Content-Length: ${Buffer.byteLength(body)}`);
  }
  const raw = `${headers.join("\r\n")}\r\n\r\n${body}`;
  if (clientSocket.writable) {
    clientSocket.end(raw, () => {
      if (!clientSocket.destroyed) clientSocket.destroy();
    });
  } else {
    clientSocket.destroy();
  }
}

export function forwardWebSocketUpgrade(req, clientSocket, head, route, activeSockets) {
  if (!route || !route.wsAllowed) {
    writeSocketErrorResponse(clientSocket, 404, "Not Found", {
      ok: false,
      error: "NO_MATCHING_WS_ROUTE",
    });
    return;
  }

  const target = route.target;
  if (!target) {
    writeSocketErrorResponse(clientSocket, 503, "Service Unavailable", {
      ok: false,
      error: "SERVICE_DISABLED",
      service: route.service,
    });
    return;
  }
  const isHttps = target.protocol === "https:";
  const upstreamPort = Number(target.port) || (isHttps ? 443 : 80);
  const connectEvent = isHttps ? "secureConnect" : "connect";
  const upstreamSocket = isHttps
    ? tls.connect({ host: target.hostname, port: upstreamPort, servername: target.hostname })
    : net.connect({ host: target.hostname, port: upstreamPort });
  activeSockets.add(clientSocket);
  activeSockets.add(upstreamSocket);

  let cleaned = false;
  const cleanup = () => {
    if (cleaned) return;
    cleaned = true;
    activeSockets.delete(clientSocket);
    activeSockets.delete(upstreamSocket);
    if (!clientSocket.destroyed) clientSocket.destroy();
    if (!upstreamSocket.destroyed) upstreamSocket.destroy();
  };

  upstreamSocket.setTimeout(PROXY_TIMEOUT_MS, () => {
    if (!clientSocket.destroyed && clientSocket.writable) {
      clientSocket.write("HTTP/1.1 504 Gateway Timeout\r\nConnection: close\r\n\r\n");
    }
    cleanup();
  });

  upstreamSocket.on(connectEvent, () => {
    upstreamSocket.setTimeout(0);
    const lines = [`${req.method ?? "GET"} ${route.targetPath} HTTP/1.1`];
    for (let i = 0; i < req.rawHeaders.length; i += 2) {
      const k = req.rawHeaders[i];
      const v = req.rawHeaders[i + 1];
      if (!k || v === undefined) continue;
      if (k.toLowerCase() === "host") {
        lines.push(`Host: ${target.host}`);
      } else {
        lines.push(`${k}: ${v}`);
      }
    }
    lines.push("", "");
    upstreamSocket.write(lines.join("\r\n"));
    if (head && head.length > 0) {
      upstreamSocket.write(head);
    }
    upstreamSocket.pipe(clientSocket);
    clientSocket.pipe(upstreamSocket);
  });

  upstreamSocket.on("error", () => {
    if (!clientSocket.destroyed && clientSocket.writable) {
      clientSocket.write("HTTP/1.1 502 Bad Gateway\r\nConnection: close\r\n\r\n");
    }
    cleanup();
  });
  clientSocket.on("error", cleanup);
  clientSocket.on("close", cleanup);
  upstreamSocket.on("close", cleanup);
}

export function createGatewayServer({
  targets,
  requiredServices,
  proxyTimeoutMs = PROXY_TIMEOUT_MS,
  publicIngress = false,
  enforceAuth = false,
  authToken = "",
  exposeAdmin = false,
  corsAllowedOrigins = null,
}) {
  const activeSockets = new Set();

  const server = http.createServer((req, res) => {
    const { pathname, search } = splitUrlPathAndSearch(req.url ?? "/");
    const normalizedPath = normalizePathname(pathname);
    if (!normalizedPath) {
      sendJson(res, 400, { ok: false, error: "INVALID_PATH" });
      return;
    }

    const isPublicRequest = publicIngress || isRequestNonLoopback(req);
    if (isPublicRequest && !exposeAdmin && isSensitiveAdminOrSimPath(normalizedPath)) {
      sendJson(res, 403, { ok: false, error: "FORBIDDEN_ON_PUBLIC_INGRESS", path: normalizedPath });
      return;
    }

    const requiresAuth = enforceAuth || (isPublicRequest && authToken !== "");
    const authorized = !requiresAuth || isAuthorizedRequest(req, authToken);

    if (normalizedPath === "/demo/healthz") {
      if (req.method === "OPTIONS") {
        res.writeHead(204, { "Access-Control-Allow-Methods": "GET, OPTIONS" });
        res.end();
        return;
      }
      if (req.method !== "GET") {
        sendJson(res, 405, { ok: false, error: "METHOD_NOT_ALLOWED" });
        return;
      }
      const strict = new URLSearchParams(search).get("strict") === "1";
      void collectHealth(targets, requiredServices)
        .then((report) => {
          const healthy = strict ? report.allOk : report.ok;
          if (!authorized) {
            sendJson(res, healthy ? 200 : 503, {
              ok: healthy,
              gateway: report.gateway,
              checkedAt: report.checkedAt,
            });
            return;
          }
          sendJson(res, healthy ? 200 : 503, report);
        })
        .catch((err) => {
          sendJson(res, 500, { ok: false, error: err instanceof Error ? err.message : String(err) });
        });
      return;
    }

    if (!authorized) {
      res.writeHead(401, {
        "Content-Type": "application/json; charset=utf-8",
        "Cache-Control": "no-store",
        "X-Content-Type-Options": "nosniff",
        "WWW-Authenticate": "Bearer",
      });
      res.end(JSON.stringify({ ok: false, error: "UNAUTHORIZED" }));
      return;
    }

    if (normalizedPath === "/" && req.method === "GET") {
      const accept = String(req.headers.accept ?? "");
      if (accept.includes("application/json")) {
        sendJson(res, 200, {
          ok: true,
          gateway: "nu54-demo-gateway",
          routes: {
            ops: "/ops-api/* -> " + (targets.ops?.origin ?? "(disabled)"),
            explorer: "/explorer/* -> " + (targets.explorer?.origin ?? "(disabled)"),
            travel: "/travel/* -> " + (targets.travel?.origin ?? "(disabled)"),
            places: "/places/* -> " + (targets.places?.origin ?? "(disabled)"),
            market: "/market/* -> " + (targets.market?.origin ?? "(disabled)"),
            sim: "/sim/* -> " + (targets.sim?.origin ?? "(disabled)"),
            healthz: "/demo/healthz",
          },
        });
        return;
      }
      res.writeHead(200, {
        "Content-Type": "text/html; charset=utf-8",
        "Cache-Control": "no-store",
        "X-Content-Type-Options": "nosniff",
        "Content-Security-Policy":
          "default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'",
      });
      res.end(renderIndexHtml(targets));
      return;
    }

    const route = resolveRoute(req.url ?? "/", targets);
    if (!route) {
      sendJson(res, 404, { ok: false, error: "NO_MATCHING_GATEWAY_ROUTE", path: normalizedPath });
      return;
    }
    forwardHttp(req, res, route, proxyTimeoutMs, corsAllowedOrigins);
  });

  server.on("connection", (socket) => {
    activeSockets.add(socket);
    socket.on("close", () => activeSockets.delete(socket));
  });

  server.on("upgrade", (req, socket, head) => {
    const { pathname } = splitUrlPathAndSearch(req.url ?? "/");
    const normalizedPath = normalizePathname(pathname);
    if (!normalizedPath) {
      writeSocketErrorResponse(socket, 400, "Bad Request", { ok: false, error: "INVALID_PATH" });
      return;
    }
    const isPublicRequest = publicIngress || isRequestNonLoopback(req);
    if (isPublicRequest && !exposeAdmin && isSensitiveAdminOrSimPath(normalizedPath)) {
      writeSocketErrorResponse(socket, 403, "Forbidden", {
        ok: false,
        error: "FORBIDDEN_ON_PUBLIC_INGRESS",
      });
      return;
    }
    const requiresAuth = enforceAuth || (isPublicRequest && authToken !== "");
    if (requiresAuth && !isAuthorizedRequest(req, authToken)) {
      writeSocketErrorResponse(socket, 401, "Unauthorized", { ok: false, error: "UNAUTHORIZED" });
      return;
    }
    const route = resolveRoute(req.url ?? "/", targets);
    forwardWebSocketUpgrade(req, socket, head, route, activeSockets);
  });

  return { server, activeSockets };
}

function main() {
  const cfgResult = buildConfig();
  if (!cfgResult.ok) {
    process.stderr.write(`ERROR: ${cfgResult.error}\n`);
    process.exit(1);
  }
  const {
    host,
    port,
    targets,
    requiredServices,
    publicIngress,
    enforceAuth,
    authToken,
    exposeAdmin,
    corsAllowedOrigins,
  } = cfgResult.value;
  const { server, activeSockets } = createGatewayServer({
    targets,
    requiredServices,
    publicIngress,
    enforceAuth,
    authToken,
    exposeAdmin,
    corsAllowedOrigins,
  });

  server.on("error", (err) => {
    process.stderr.write(`ERROR: gateway listener failed: ${err.message}\n`);
    process.exit(1);
  });

  let shuttingDown = false;
  const shutdown = (sig) => {
    if (shuttingDown) return;
    shuttingDown = true;
    process.stderr.write(`\n==> Stopping demo-gateway (${sig})...\n`);
    const forceTimer = setTimeout(() => {
      for (const sock of activeSockets) {
        if (!sock.destroyed) sock.destroy();
      }
      process.exit(0);
    }, SHUTDOWN_GRACE_MS);
    forceTimer.unref();

    server.close(() => {
      clearTimeout(forceTimer);
      process.exit(0);
    });
    if (typeof server.closeIdleConnections === "function") {
      server.closeIdleConnections();
    }
    for (const sock of activeSockets) {
      sock.end();
    }
  };

  process.on("SIGINT", () => shutdown("SIGINT"));
  process.on("SIGTERM", () => shutdown("SIGTERM"));

  server.listen(port, host, () => {
    process.stdout.write(
      [
        `nu54 demo-gateway listening on http://${host}:${port}`,
        `  /ops-api/*   -> ${targets.ops?.origin ?? "(disabled)"}`,
        `  /explorer/*  -> ${targets.explorer?.origin ?? "(disabled)"}`,
        `  /travel/*    -> ${targets.travel?.origin ?? "(disabled)"}`,
        `  /places/*    -> ${targets.places?.origin ?? "(disabled)"}`,
        `  /market/*    -> ${targets.market?.origin ?? "(disabled)"}`,
        `  /sim/*       -> ${targets.sim?.origin ?? "(disabled)"} (HTTP + WS /sim/v2/sim)`,
        `  /demo/healthz -> aggregated health check (required: ${[...requiredServices].join(",") || "none"}; ?strict=1 for all)`,
        "",
      ].join("\n"),
    );
  });
}

const isDirectRun =
  Boolean(process.argv[1]) && pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url;

if (isDirectRun) {
  main();
}
