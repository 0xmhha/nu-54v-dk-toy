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

import http from "node:http";
import https from "node:https";
import net from "node:net";
import tls from "node:tls";
import { parseArgs } from "node:util";

const DEFAULT_HOST = "127.0.0.1";
const DEFAULT_PORT = 8080;
const PROBE_TIMEOUT_MS = 1500;
const PROXY_TIMEOUT_MS = 20000;
const SHUTDOWN_GRACE_MS = 3000;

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
      "  --allow-non-loopback     Explicitly permit non-loopback bind (use behind trusted firewall only)",
      "  -h, --help               Show this help",
      "",
      "Environment overrides: DEMO_GATEWAY_HOST, DEMO_GATEWAY_PORT, DEMO_OPS_URL,",
      "DEMO_EXPLORER_URL, DEMO_TRAVEL_URL, DEMO_PLACES_URL, DEMO_MARKET_URL,",
      "DEMO_SIM_URL, DEMO_INDEXER_V1_URL, DEMO_GATEWAY_ALLOW_NON_LOOPBACK=1",
      "",
    ].join("\n"),
  );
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

function buildConfig() {
  const parsed = parseArgs({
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
      "allow-non-loopback": { type: "boolean", default: false },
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

  const allowNonLoopback =
    parsed.values["allow-non-loopback"] || process.env.DEMO_GATEWAY_ALLOW_NON_LOOPBACK === "1";
  if (!allowNonLoopback && !isLoopbackHost(host)) {
    return {
      ok: false,
      error: `refusing non-loopback bind "${host}" without --allow-non-loopback (use a tunnel/reverse proxy in front of 127.0.0.1)`,
    };
  }

  const targets = {};
  const specs = [
    ["ops", parsed.values.ops ?? process.env.DEMO_OPS_URL ?? "http://127.0.0.1:8090", true],
    ["explorer", parsed.values.explorer ?? process.env.DEMO_EXPLORER_URL ?? "http://127.0.0.1:8081", true],
    ["travel", parsed.values.travel ?? process.env.DEMO_TRAVEL_URL ?? "http://127.0.0.1:8091", true],
    ["places", parsed.values.places ?? process.env.DEMO_PLACES_URL ?? "http://127.0.0.1:8098", true],
    ["market", parsed.values.market ?? process.env.DEMO_MARKET_URL ?? "http://127.0.0.1:8284", true],
    ["sim", parsed.values.sim ?? process.env.DEMO_SIM_URL ?? "http://127.0.0.1:8092", true],
    ["indexerV1", parsed.values["v1-indexer"] ?? process.env.DEMO_INDEXER_V1_URL ?? "", false],
  ];

  for (const [key, rawUrl, required] of specs) {
    if (!rawUrl && !required) {
      targets[key] = null;
      continue;
    }
    const res = parseOrigin(rawUrl, key);
    if (!res.ok) return res;
    targets[key] = res.value;
  }

  return { ok: true, value: { host, port, targets } };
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
function resolveRoute(rawUrl, targets) {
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
    return { service: "sim", target: targets.sim, targetPath: `${pathname}${search}`, wsAllowed: true, mode: "root" };
  }

  if (
    pathname.startsWith("/v2/explorer/") ||
    pathname === "/v2/explorer" ||
    pathname === "/v2/receipts" ||
    pathname === "/web/explorer.js" ||
    pathname === "/web/explorer.css"
  ) {
    return {
      service: "explorer",
      target: targets.explorer,
      targetPath: `${pathname}${search}`,
      wsAllowed: false,
      mode: "root",
    };
  }

  if (
    pathname === "/v1/places" ||
    pathname === "/v1/regions" ||
    pathname === "/v1/region-options" ||
    pathname === "/v1/map" ||
    pathname.startsWith("/v1/map/") ||
    pathname.startsWith("/v1/reviews/")
  ) {
    return {
      service: "places",
      target: targets.places,
      targetPath: `${pathname}${search}`,
      wsAllowed: false,
      mode: "root",
    };
  }

  if (pathname.startsWith("/v1/private/") || pathname.startsWith("/v1/issuer/")) {
    return {
      service: "travel",
      target: targets.travel,
      targetPath: `${pathname}${search}`,
      wsAllowed: false,
      mode: "root",
    };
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
    return {
      service: "market",
      target: targets.market,
      targetPath: `${pathname}${search}`,
      wsAllowed: false,
      mode: "root",
    };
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
    return {
      service: "ops",
      target: targets.ops,
      targetPath: `${pathname}${search}`,
      wsAllowed: false,
      mode: "root",
    };
  }

  return null;
}

async function probeService(spec) {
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

async function collectHealth(targets) {
  const probes = [
    { name: "opsd", required: true, target: targets.ops, probePath: "/healthz" },
    { name: "indexer", required: true, target: targets.explorer, probePath: "/v2/explorer/exchange" },
    { name: "recordsd", required: true, target: targets.travel, probePath: "/healthz" },
    { name: "p01-sim", required: true, target: targets.sim, probePath: "/healthz" },
    { name: "placesd", required: false, target: targets.places, probePath: "/v1/regions" },
    { name: "marketd", required: false, target: targets.market, probePath: "/v1/profile" },
  ];
  if (targets.indexerV1) {
    probes.push({ name: "indexer-v1", required: false, target: targets.indexerV1, probePath: "/healthz" });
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
    ["/ops-api/*", targets.ops.origin, "P05 opsd (Backoffice / Customer / Exchange API)"],
    ["/explorer/*", targets.explorer.origin, "P07 indexer charge-exchange (Explorer UI & API)"],
    ["/travel/*", targets.travel.origin, "P09 recordsd (Private Travel / Concierge / Memories)"],
    ["/places/*", targets.places.origin, "P09 placesd (Signed Public Catalog & Map Tiles)"],
    ["/market/*", targets.market.origin, "P08 marketd serve (MarketLab Quotes & Relay)"],
    ["/sim/*", targets.sim.origin, "P01 C-HAL Simulator UI & WS (/sim/v2/sim)"],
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

function forwardHttp(req, res, route) {
  const target = route.target;
  const isHttps = target.protocol === "https:";
  const transport = isHttps ? https : http;
  const targetPort = Number(target.port) || (isHttps ? 443 : 80);
  const clientAddr = req.socket.remoteAddress ?? "";
  const proto = req.headers["x-forwarded-proto"] ?? "http";
  const headers = buildUpstreamHeaders(req.headers, target.host, clientAddr, String(proto));

  const upstreamReq = transport.request(
    {
      hostname: target.hostname,
      port: targetPort,
      path: route.targetPath,
      method: req.method,
      headers,
      timeout: PROXY_TIMEOUT_MS,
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
      sendJson(res, 502, {
        ok: false,
        error: "BAD_GATEWAY",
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

  req.pipe(upstreamReq);
}

function forwardWebSocketUpgrade(req, clientSocket, head, route, activeSockets) {
  if (!route || !route.wsAllowed) {
    clientSocket.write("HTTP/1.1 404 Not Found\r\nConnection: close\r\n\r\n");
    clientSocket.destroy();
    return;
  }

  const target = route.target;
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

function main() {
  const cfgResult = buildConfig();
  if (!cfgResult.ok) {
    process.stderr.write(`ERROR: ${cfgResult.error}\n`);
    process.exit(1);
  }
  const { host, port, targets } = cfgResult.value;
  const activeSockets = new Set();

  const server = http.createServer((req, res) => {
    const { pathname, search } = splitUrlPathAndSearch(req.url ?? "/");

    if (pathname === "/demo/healthz") {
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
      void collectHealth(targets)
        .then((report) => {
          const healthy = strict ? report.allOk : report.ok;
          sendJson(res, healthy ? 200 : 503, report);
        })
        .catch((err) => {
          sendJson(res, 500, { ok: false, error: err instanceof Error ? err.message : String(err) });
        });
      return;
    }

    if (pathname === "/" && req.method === "GET") {
      const accept = String(req.headers.accept ?? "");
      if (accept.includes("application/json")) {
        sendJson(res, 200, {
          ok: true,
          gateway: "nu54-demo-gateway",
          routes: {
            ops: "/ops-api/* -> " + targets.ops.origin,
            explorer: "/explorer/* -> " + targets.explorer.origin,
            travel: "/travel/* -> " + targets.travel.origin,
            places: "/places/* -> " + targets.places.origin,
            market: "/market/* -> " + targets.market.origin,
            sim: "/sim/* -> " + targets.sim.origin,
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
      sendJson(res, 404, { ok: false, error: "NO_MATCHING_GATEWAY_ROUTE", path: pathname });
      return;
    }
    forwardHttp(req, res, route);
  });

  server.on("connection", (socket) => {
    activeSockets.add(socket);
    socket.on("close", () => activeSockets.delete(socket));
  });

  server.on("upgrade", (req, socket, head) => {
    const route = resolveRoute(req.url ?? "/", targets);
    forwardWebSocketUpgrade(req, socket, head, route, activeSockets);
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
        `  /ops-api/*   -> ${targets.ops.origin}`,
        `  /explorer/*  -> ${targets.explorer.origin}`,
        `  /travel/*    -> ${targets.travel.origin}`,
        `  /places/*    -> ${targets.places.origin}`,
        `  /market/*    -> ${targets.market.origin}`,
        `  /sim/*       -> ${targets.sim.origin} (HTTP + WS /sim/v2/sim)`,
        `  /demo/healthz -> aggregated health check (?strict=1 for optional services)`,
        "",
      ].join("\n"),
    );
  });
}

main();
