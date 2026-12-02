/** Shared API base resolution and defensive response helpers so P05 Web works seamlessly on same-origin mTLS, Vite dev proxy, and configurable opsd --dev / P07 origins. */

export const DEFAULT_EXPLORER_BASE = "http://127.0.0.1:8081";

function sanitizeOrigin(raw: string | null | undefined): string {
  if (!raw) return "";
  const trimmed = raw.trim().replace(/\/+$/, "");
  if (!trimmed) return "";
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return "";
    return parsed.origin + (parsed.pathname === "/" ? "" : parsed.pathname.replace(/\/+$/, ""));
  } catch {
    return "";
  }
}

function queryParam(name: string): string | null {
  if (typeof window === "undefined" || !window.location?.search) return null;
  try {
    return new URLSearchParams(window.location.search).get(name);
  } catch {
    return null;
  }
}

function envValue(name: string): string | undefined {
  try {
    const env = (import.meta as unknown as { env?: Record<string, string | undefined> }).env;
    return env?.[name];
  } catch {
    return undefined;
  }
}

export function getApiBase(): string {
  return sanitizeOrigin(queryParam("api")) || sanitizeOrigin(envValue("VITE_API_BASE"));
}

export function getExplorerBase(): string {
  return (
    sanitizeOrigin(queryParam("explorer")) ||
    sanitizeOrigin(envValue("VITE_EXPLORER_BASE")) ||
    DEFAULT_EXPLORER_BASE
  );
}

export function apiUrl(path: string, base = getApiBase()): string {
  const normalizedPath = path.startsWith("/") ? path : `/${path}`;
  return base ? `${base}${normalizedPath}` : normalizedPath;
}

export function apiFetch(path: string, init?: RequestInit, base = getApiBase()): Promise<Response> {
  return fetch(apiUrl(path, base), {
    credentials: "same-origin",
    ...init,
  });
}

/** Parses JSON response safely without throwing on empty or non-JSON gateway bodies. */
export async function safeJson<T>(reply: Response): Promise<T | null> {
  try {
    return (await reply.json()) as T;
  } catch {
    return null;
  }
}

/** Normalizes nullable or missing JSON arrays (e.g. Go nil slices) into empty arrays. */
export function asArray<T>(value: unknown): T[] {
  return Array.isArray(value) ? (value as T[]) : [];
}

/** Runtime guard checking whether a server reply carries a complete branch OrderState payload. */
export function isOrderStateShape(value: unknown): boolean {
  if (!value || typeof value !== "object" || Array.isArray(value)) return false;
  const candidate = value as Record<string, unknown>;
  return (
    (candidate.mode === "open" || candidate.mode === "busy" || candidate.mode === "paused") &&
    typeof candidate.today === "string" &&
    typeof candidate.me === "string" &&
    (candidate.closedDays === undefined || candidate.closedDays === null || Array.isArray(candidate.closedDays)) &&
    (candidate.soldOut === undefined || candidate.soldOut === null || Array.isArray(candidate.soldOut)) &&
    (candidate.log === undefined || candidate.log === null || Array.isArray(candidate.log))
  );
}

/**
 * Executes an order cancellation, refreshes the cancelled order view, and returns the freshly
 * updated branch OrderState from the server instead of reusing a stale React closure snapshot.
 */
export async function refreshOrderStateAfterCancel<T>(deps: {
  postCancel: () => Promise<unknown>;
  refreshOrder: () => Promise<void>;
  fetchFreshState: () => Promise<T>;
  fallbackState: T;
}): Promise<T> {
  const cancelReply = await deps.postCancel();
  await deps.refreshOrder();
  if (isOrderStateShape(cancelReply)) {
    return cancelReply as T;
  }
  try {
    return await deps.fetchFreshState();
  } catch {
    return deps.fallbackState;
  }
}
