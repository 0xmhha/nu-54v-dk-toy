/** Shared API base resolution so P05 Web works seamlessly on same-origin mTLS, Vite dev proxy, and configurable opsd --dev origins. */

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
  return sanitizeOrigin(queryParam("explorer")) || sanitizeOrigin(envValue("VITE_EXPLORER_BASE"));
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
