#!/usr/bin/env node
/**
 * Pre-warms placesd disk tile cache for Korea demo regions (Seoul, Busan, Jeju, Gyeongju)
 * across zoom levels 11..15 before live demo execution.
 */

import path from "node:path";
import { pathToFileURL } from "node:url";
import { parseArgs } from "node:util";

const PNG_MAGIC = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

export const DEMO_CENTERS = [
  { name: "seoul", lat: 37.5665, lng: 126.985 },
  { name: "busan", lat: 35.1587, lng: 129.1604 },
  { name: "jeju", lat: 33.4996, lng: 126.5312 },
  { name: "gyeongju", lat: 35.838, lng: 129.21 },
];

export function latLngToTile(lat, lng, zoom) {
  const n = 2 ** zoom;
  const x = Math.max(0, Math.min(n - 1, Math.floor(((lng + 180) / 360) * n)));
  const latRad = (lat * Math.PI) / 180;
  const rawY = ((1 - Math.log(Math.tan(latRad) + 1 / Math.cos(latRad)) / Math.PI) / 2) * n;
  const y = Math.max(0, Math.min(n - 1, Math.floor(rawY)));
  return { z: zoom, x, y };
}

export function isValidPng256(buf) {
  if (!Buffer.isBuffer(buf) || buf.length < 24) return false;
  if (!buf.subarray(0, 8).equals(PNG_MAGIC)) return false;
  if (buf.subarray(12, 16).toString("ascii") !== "IHDR") return false;
  const width = buf.readUInt32BE(16);
  const height = buf.readUInt32BE(20);
  return width === 256 && height === 256;
}

export function buildTileList(centers = DEMO_CENTERS, minZoom = 11, maxZoom = 15, radius = 1) {
  const seen = new Set();
  const tiles = [];
  for (let z = minZoom; z <= maxZoom; z++) {
    const n = 2 ** z;
    for (const c of centers) {
      const center = latLngToTile(c.lat, c.lng, z);
      for (let dx = -radius; dx <= radius; dx++) {
        for (let dy = -radius; dy <= radius; dy++) {
          const x = center.x + dx;
          const y = center.y + dy;
          if (x < 0 || y < 0 || x >= n || y >= n) continue;
          const key = `${z}/${x}/${y}`;
          if (seen.has(key)) continue;
          seen.add(key);
          tiles.push({ z, x, y, region: c.name });
        }
      }
    }
  }
  return tiles;
}

export async function prewarmTiles({
  baseUrl,
  minZoom = 11,
  maxZoom = 15,
  radius = 1,
  concurrency = 4,
  timeoutMs = 8000,
  fetchImpl = fetch,
}) {
  const normalizedBase = baseUrl.replace(/\/+$/, "");
  const tiles = buildTileList(DEMO_CENTERS, minZoom, maxZoom, radius);
  const stats = {
    total: tiles.length,
    ok: 0,
    failed: 0,
    sources: { cache: 0, upstream: 0, "offline-fallback": 0, other: 0 },
  };

  let idx = 0;
  async function worker() {
    while (idx < tiles.length) {
      const tile = tiles[idx++];
      const url = `${normalizedBase}/v1/map/${tile.z}/${tile.x}/${tile.y}.png`;
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), timeoutMs);
      try {
        const res = await fetchImpl(url, { signal: controller.signal });
        const buf = Buffer.from(await res.arrayBuffer());
        if (res.status === 200 && isValidPng256(buf)) {
          stats.ok++;
          const src = (res.headers.get("x-nu54-tile-source") ?? "other").toLowerCase();
          if (src === "cache" || src === "upstream" || src === "offline-fallback") {
            stats.sources[src]++;
          } else {
            stats.sources.other++;
          }
        } else {
          stats.failed++;
        }
      } catch {
        stats.failed++;
      } finally {
        clearTimeout(timer);
      }
    }
  }

  const workerCount = Math.max(1, Math.min(concurrency, tiles.length));
  await Promise.all(Array.from({ length: workerCount }, () => worker()));
  return stats;
}

function parseZoomRange(raw) {
  const m = /^(\d+)-(\d+)$/.exec(String(raw).trim());
  if (!m) throw new Error(`invalid zoom range: ${raw} (expected e.g. 11-15)`);
  const minZoom = Number(m[1]);
  const maxZoom = Number(m[2]);
  if (minZoom < 0 || maxZoom > 19 || minZoom > maxZoom) {
    throw new Error(`zoom range out of bounds: ${raw}`);
  }
  return { minZoom, maxZoom };
}

async function main() {
  const { values } = parseArgs({
    options: {
      places: { type: "string" },
      gateway: { type: "string" },
      zooms: { type: "string", default: "11-15" },
      radius: { type: "string", default: "1" },
      concurrency: { type: "string", default: "4" },
      "timeout-ms": { type: "string", default: "8000" },
      help: { type: "boolean", short: "h", default: false },
    },
    strict: true,
  });

  if (values.help) {
    process.stdout.write(
      [
        "Usage: node deploy/demo/prewarm-map-tiles.mjs [options]",
        "",
        "Options:",
        "  --places <url>        placesd base URL (default: PLACESD_URL or http://127.0.0.1:8098)",
        "  --gateway <url>       Optional demo-gateway base URL (overrides --places)",
        "  --zooms <min-max>     Zoom range (default: 11-15)",
        "  --radius <n>          Tile radius around each city center (default: 1)",
        "  --concurrency <n>     Concurrent tile requests (default: 4)",
        "  --timeout-ms <ms>     Per-tile timeout in ms (default: 8000)",
        "",
      ].join("\n"),
    );
    return;
  }

  const baseUrl =
    values.gateway ??
    values.places ??
    process.env.PLACESD_URL ??
    process.env.DEMO_PLACES_URL ??
    "http://127.0.0.1:8098";
  const { minZoom, maxZoom } = parseZoomRange(values.zooms);
  const radius = Math.max(0, Math.min(3, Number(values.radius)));
  const concurrency = Math.max(1, Math.min(8, Number(values.concurrency)));
  const timeoutMs = Math.max(500, Number(values["timeout-ms"]));

  const stats = await prewarmTiles({
    baseUrl,
    minZoom,
    maxZoom,
    radius,
    concurrency,
    timeoutMs,
  });

  process.stdout.write(
    `Map tile prewarm complete: ${stats.ok}/${stats.total} valid 256x256 PNGs ` +
      `(cache=${stats.sources.cache}, upstream=${stats.sources.upstream}, ` +
      `offline_fallback=${stats.sources["offline-fallback"]}, failed=${stats.failed})\n`,
  );

  if (stats.ok === 0 || stats.failed > 0) {
    process.exitCode = 1;
  }
}

const isDirectRun =
  Boolean(process.argv[1]) && pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url;

if (isDirectRun) {
  main().catch((err) => {
    process.stderr.write(`ERROR: ${err instanceof Error ? err.message : String(err)}\n`);
    process.exit(1);
  });
}
