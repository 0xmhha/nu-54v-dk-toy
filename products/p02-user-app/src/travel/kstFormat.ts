// Deterministic Asia/Seoul (KST = UTC+9, no DST) time formatting.
// Safe across Hermes Android/iOS runtimes regardless of device timezone or ICU build.

const KST_OFFSET_MS = 9 * 60 * 60 * 1000;
const BARE_HH_MM = /^(?:[01]\d|2[0-3]):[0-5]\d$/;
const BARE_YYYY_MM_DD = /^\d{4}-\d{2}-\d{2}$/;

function pad2(n: number): string {
  return String(n).padStart(2, '0');
}

/**
 * Formats an ISO-8601 timestamp as `HH:MM` in KST (UTC+9).
 * Preserves bare `HH:MM` strings and returns `''` for empty inputs.
 */
export function formatKSTTime(iso?: string): string {
  if (!iso) return '';
  const trimmed = iso.trim();
  if (!trimmed) return '';
  if (BARE_HH_MM.test(trimmed)) return trimmed;
  const ms = Date.parse(trimmed);
  if (!Number.isFinite(ms)) return trimmed;
  const kst = new Date(ms + KST_OFFSET_MS);
  return `${pad2(kst.getUTCHours())}:${pad2(kst.getUTCMinutes())}`;
}

/**
 * Formats an ISO-8601 timestamp as `YYYY-MM-DD HH:MM` (optionally with ` KST`) in Asia/Seoul (UTC+9).
 * Preserves bare `YYYY-MM-DD` date strings and returns `''` for empty inputs.
 */
export function formatKSTDateTime(iso?: string, includeZoneLabel = false): string {
  if (!iso) return '';
  const trimmed = iso.trim();
  if (!trimmed) return '';
  if (BARE_YYYY_MM_DD.test(trimmed)) return trimmed;
  const ms = Date.parse(trimmed);
  if (!Number.isFinite(ms)) return trimmed;
  const kst = new Date(ms + KST_OFFSET_MS);
  const datePart = `${kst.getUTCFullYear()}-${pad2(kst.getUTCMonth() + 1)}-${pad2(kst.getUTCDate())}`;
  const timePart = `${pad2(kst.getUTCHours())}:${pad2(kst.getUTCMinutes())}`;
  return includeZoneLabel ? `${datePart} ${timePart} KST` : `${datePart} ${timePart}`;
}
