/** Shared API base resolution and defensive response helpers so P05 Web works seamlessly on same-origin mTLS, Vite dev proxy, and configurable opsd --dev / P07 origins. */

export const DEFAULT_EXPLORER_BASE = "http://127.0.0.1:8081";

export type ApiEnvOverrides = {
  PROD?: boolean;
  VITE_API_BASE?: string;
  VITE_EXPLORER_BASE?: string;
  VITE_ALLOWED_ORIGINS?: string;
  VITE_ALLOW_LOOPBACK_OVERRIDE?: string;
};

type ImportMetaEnvShape = Record<string, string | boolean | undefined>;

function sanitizeOrigin(raw: string | null | undefined): string {
  if (!raw) return "";
  const trimmed = raw.trim().replace(/\/+$/, "");
  if (!trimmed) return "";
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return "";
    if (parsed.username !== "" || parsed.password !== "") return "";
    return parsed.origin + (parsed.pathname === "/" ? "" : parsed.pathname.replace(/\/+$/, ""));
  } catch {
    return "";
  }
}

/** Returns true strictly for loopback HTTP/HTTPS origins (127.0.0.1, localhost, [::1]). */
export function isLoopbackOrigin(origin: string): boolean {
  const trimmed = origin.trim();
  if (!trimmed) return false;
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return false;
    if (parsed.username !== "" || parsed.password !== "") return false;
    if (parsed.pathname !== "/" && parsed.pathname !== "") return false;
    if (parsed.search !== "" || parsed.hash !== "") return false;
    const host = parsed.hostname.toLowerCase();
    return host === "127.0.0.1" || host === "localhost" || host === "[::1]" || host === "::1";
  } catch {
    return false;
  }
}

function readImportMetaEnv(): ImportMetaEnvShape {
  try {
    const env = (import.meta as unknown as { env?: ImportMetaEnvShape }).env;
    return env ?? {};
  } catch {
    return {};
  }
}

function readEnvString(name: keyof ApiEnvOverrides, overrides?: ApiEnvOverrides): string | undefined {
  if (overrides && name in overrides) {
    const val = overrides[name];
    return typeof val === "string" ? val : undefined;
  }
  const val = readImportMetaEnv()[name];
  return typeof val === "string" ? val : undefined;
}

function isProdBuild(overrides?: ApiEnvOverrides): boolean {
  if (overrides && overrides.PROD !== undefined) {
    return Boolean(overrides.PROD);
  }
  return Boolean(readImportMetaEnv().PROD);
}

/** Parses VITE_ALLOWED_ORIGINS into normalized HTTPS origins (rejecting non-HTTPS or credentialed entries). */
export function parseAllowlistedOrigins(rawEnv?: string): string[] {
  const source = rawEnv ?? readEnvString("VITE_ALLOWED_ORIGINS");
  if (!source) return [];
  const out: string[] = [];
  for (const part of source.split(",")) {
    const trimmed = part.trim();
    if (!trimmed) continue;
    try {
      const parsed = new URL(trimmed);
      if (parsed.protocol !== "https:") continue;
      if (parsed.username !== "" || parsed.password !== "") continue;
      if (parsed.pathname !== "/" && parsed.pathname !== "") continue;
      if (parsed.search !== "" || parsed.hash !== "") continue;
      out.push(parsed.origin);
    } catch {
      // Ignore malformed origin entries.
    }
  }
  return out;
}

function queryParam(name: string): string | null {
  if (typeof window === "undefined" || !window.location?.search) return null;
  try {
    return new URLSearchParams(window.location.search).get(name);
  } catch {
    return null;
  }
}

function resolveQueryOrigin(paramName: "api" | "explorer", overrides?: ApiEnvOverrides): string {
  const raw = queryParam(paramName);
  if (!raw) return "";
  let parsed: URL;
  try {
    parsed = new URL(raw.trim());
  } catch {
    return "";
  }
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return "";
  if (parsed.username !== "" || parsed.password !== "") return "";
  if (parsed.pathname !== "/" && parsed.pathname !== "") return "";
  if (parsed.search !== "" || parsed.hash !== "") return "";

  const candidate = parsed.origin;
  const sameOrigin =
    typeof window !== "undefined" && typeof window.location?.origin === "string"
      ? sanitizeOrigin(window.location.origin) === candidate
      : false;
  const allowlisted = parseAllowlistedOrigins(readEnvString("VITE_ALLOWED_ORIGINS", overrides)).includes(candidate);
  const loopback = isLoopbackOrigin(candidate);

  // Block arbitrary non-loopback/unallowlisted third-party origins in ALL modes (dev, test, and prod).
  if (!loopback && !sameOrigin && !allowlisted) {
    return "";
  }

  // In production builds, ignore runtime query overrides unless matching same-origin, explicit
  // VITE_ALLOWED_ORIGINS, or loopback when VITE_ALLOW_LOOPBACK_OVERRIDE=1 is explicitly opted in.
  if (isProdBuild(overrides)) {
    const allowLoopbackInProd = readEnvString("VITE_ALLOW_LOOPBACK_OVERRIDE", overrides) === "1";
    if (sameOrigin || allowlisted || (loopback && allowLoopbackInProd)) {
      return candidate;
    }
    return "";
  }

  return candidate;
}

export function getApiBase(overrides?: ApiEnvOverrides): string {
  return resolveQueryOrigin("api", overrides) || sanitizeOrigin(readEnvString("VITE_API_BASE", overrides));
}

export function getExplorerBase(overrides?: ApiEnvOverrides): string {
  return (
    resolveQueryOrigin("explorer", overrides) ||
    sanitizeOrigin(readEnvString("VITE_EXPLORER_BASE", overrides)) ||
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
