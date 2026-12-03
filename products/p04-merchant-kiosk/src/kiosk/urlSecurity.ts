const SCHEME_AUTHORITY_RE = /^([a-zA-Z][a-zA-Z0-9+.-]*):\/\/([^/?#]+)(.*)$/;

function hasControlOrSpace(value: string): boolean {
  for (let i = 0; i < value.length; i++) {
    const code = value.charCodeAt(i);
    if (code <= 0x20 || code === 0x7f || /\s/.test(value[i])) {
      return true;
    }
  }
  return false;
}
const IPV6_AUTHORITY_RE = /^\[([^\]]+)\](?::(\d{1,5}))?$/;
const HOST_PORT_RE = /^([^:[\]]+)(?::(\d{1,5}))?$/;

const DEV_LOOPBACK_HOSTS = new Set([
  '127.0.0.1',
  'localhost',
  '::1',
  '[::1]',
  '10.0.2.2',
]);

export type EndpointUrlFailureReason = 'INVALID_URL' | 'INSECURE_HTTP';

export type ValidateEndpointUrlResult =
  | { ok: true; url: string }
  | { ok: false; reason: EndpointUrlFailureReason };

export type EndpointFieldName = 'rpc' | 'indexerUrl' | 'anchorUrl';

export type ValidateKioskEndpointsResult =
  | { ok: true }
  | { ok: false; field: EndpointFieldName; reason: EndpointUrlFailureReason };

function isDevRuntime(): boolean {
  return (globalThis as { readonly __DEV__?: unknown }).__DEV__ === true;
}

function isValidPort(portStr: string | undefined): boolean {
  if (portStr === undefined) return true;
  if (!/^\d{1,5}$/.test(portStr)) return false;
  const port = Number(portStr);
  return Number.isInteger(port) && port >= 1 && port <= 65535;
}

function extractHostname(authority: string): string | null {
  if (authority.length === 0 || authority.includes('@')) {
    return null;
  }
  if (authority.startsWith('[')) {
    const m = IPV6_AUTHORITY_RE.exec(authority);
    if (!m || !m[1] || !isValidPort(m[2])) {
      return null;
    }
    return `[${m[1].toLowerCase()}]`;
  }
  const m = HOST_PORT_RE.exec(authority);
  if (!m || !m[1] || !isValidPort(m[2])) {
    return null;
  }
  return m[1].toLowerCase();
}

/**
 * Enforces HTTPS on kiosk endpoints in all builds, permitting loopback cleartext HTTP
 * (`127.0.0.1`, `localhost`, `[::1]`, `10.0.2.2`) strictly when `__DEV__ === true`.
 */
export function validateEndpointUrl(
  rawUrl: string,
  _fieldName: string,
): ValidateEndpointUrlResult {
  if (typeof rawUrl !== 'string') {
    return { ok: false, reason: 'INVALID_URL' };
  }
  const trimmed = rawUrl.trim();
  if (trimmed.length === 0 || trimmed.length > 2048 || hasControlOrSpace(trimmed)) {
    return { ok: false, reason: 'INVALID_URL' };
  }

  const m = SCHEME_AUTHORITY_RE.exec(trimmed);
  if (!m) {
    return { ok: false, reason: 'INVALID_URL' };
  }

  const scheme = m[1].toLowerCase();
  const authority = m[2];
  if (scheme !== 'https' && scheme !== 'http') {
    return { ok: false, reason: 'INVALID_URL' };
  }

  const hostname = extractHostname(authority);
  if (!hostname) {
    return { ok: false, reason: 'INVALID_URL' };
  }

  if (scheme === 'http') {
    if (!isDevRuntime() || !DEV_LOOPBACK_HOSTS.has(hostname)) {
      return { ok: false, reason: 'INSECURE_HTTP' };
    }
  }

  return { ok: true, url: trimmed };
}

/**
 * Validates all configured legacy kiosk HTTP endpoints (`rpc`, optional `indexerUrl`, optional `anchorUrl`).
 */
export function validateKioskEndpoints(config: {
  rpc: string;
  indexerUrl?: string;
  anchorUrl?: string;
}): ValidateKioskEndpointsResult {
  const rpcCheck = validateEndpointUrl(config.rpc, 'rpc');
  if (!rpcCheck.ok) {
    return { ok: false, field: 'rpc', reason: rpcCheck.reason };
  }
  if (config.indexerUrl !== undefined && config.indexerUrl !== '') {
    const indexerCheck = validateEndpointUrl(config.indexerUrl, 'indexerUrl');
    if (!indexerCheck.ok) {
      return { ok: false, field: 'indexerUrl', reason: indexerCheck.reason };
    }
  }
  if (config.anchorUrl !== undefined && config.anchorUrl !== '') {
    const anchorCheck = validateEndpointUrl(config.anchorUrl, 'anchorUrl');
    if (!anchorCheck.ok) {
      return { ok: false, field: 'anchorUrl', reason: anchorCheck.reason };
    }
  }
  return { ok: true };
}
