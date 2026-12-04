const path = require('node:path');

const ERR_MSG = 'NU54_SIM_V2_BRIDGE_URL must be a loopback or emulator origin';
const LOOPBACK_HOSTS = new Set(['127.0.0.1', 'localhost', '[::1]', '::1', '10.0.2.2']);
const ALLOWED_SCHEMES = new Set(['http:', 'https:', 'ws:', 'wss:']);

/**
 * Validates and normalizes `NU54_SIM_V2_BRIDGE_URL` to a loopback/emulator origin (optional `/v2/sim` path).
 * Returns `''` when unset/blank, and throws on non-loopback or malformed URLs.
 */
function simV2BridgeOrigin(raw) {
  if (!raw) return '';
  const candidate = String(raw).trim();
  if (!candidate) return '';
  const match = /^(https?|wss?):\/\/([a-z0-9.-]+|\[[0-9a-f:]+\])(?::([0-9]{1,5}))?(\/|\/v2\/sim)?$/i.exec(candidate);
  if (!match) {
    throw new Error(ERR_MSG);
  }
  const host = match[2].toLowerCase();
  if (!LOOPBACK_HOSTS.has(host)) {
    throw new Error(ERR_MSG);
  }
  const portRaw = match[3];
  if (portRaw !== undefined) {
    const portNum = Number(portRaw);
    if (!Number.isInteger(portNum) || portNum < 1 || portNum > 65535) {
      throw new Error(ERR_MSG);
    }
  }
  try {
    const url = new URL(candidate);
    if (
      !ALLOWED_SCHEMES.has(url.protocol.toLowerCase()) ||
      !LOOPBACK_HOSTS.has(url.hostname.toLowerCase()) ||
      url.port === '0' ||
      url.username ||
      url.password ||
      url.search ||
      url.hash ||
      (url.pathname !== '/' && url.pathname !== '/v2/sim')
    ) {
      throw new Error(ERR_MSG);
    }
    const base = `${url.protocol}//${url.host}`;
    return url.pathname === '/v2/sim' ? `${base}/v2/sim` : base;
  } catch {
    throw new Error(ERR_MSG);
  }
}

/**
 * Babel plugin that binds `simV2BridgeUrl` in `src/wallet/simV2BridgeDeployment.ts` at bundle time.
 */
function inlineSimV2BridgeOrigin({types}, {origin}) {
  const target = path.resolve(__dirname, '../src/wallet/simV2BridgeDeployment.ts');
  return {
    visitor: {
      VariableDeclarator(declaration, state) {
        if (state.filename === target && declaration.node.id.name === 'simV2BridgeUrl') {
          declaration.node.init = types.stringLiteral(origin ?? '');
        }
      },
    },
  };
}

module.exports = {simV2BridgeOrigin, inlineSimV2BridgeOrigin};
