const path = require('node:path');

const LOOPBACK_HOSTS = new Set(['127.0.0.1', 'localhost', '[::1]', '10.0.2.2']);

function devOrigin(raw) {
  if (!raw) return '';
  const candidate = String(raw).trim();
  if (!candidate) return '';
  const match = /^(https?):\/\/((?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)*[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?|\[[0-9a-f:]+\])(?::([0-9]{1,5}))?\/?$/i.exec(candidate);
  if (!match) {
    throw new Error('NU54_P09_DEV_ORIGIN must be an HTTPS origin or a loopback/emulator HTTP origin');
  }
  const scheme = match[1].toLowerCase();
  const host = match[2].toLowerCase();
  const portRaw = match[3];
  if (portRaw !== undefined) {
    const portNum = Number(portRaw);
    if (!Number.isInteger(portNum) || portNum < 1 || portNum > 65535) {
      throw new Error('NU54_P09_DEV_ORIGIN must be an HTTPS origin or a loopback/emulator HTTP origin');
    }
  }
  if (scheme === 'http' && !LOOPBACK_HOSTS.has(host)) {
    throw new Error('NU54_P09_DEV_ORIGIN must be an HTTPS origin or a loopback/emulator HTTP origin');
  }
  try {
    const url = new URL(candidate);
    if (!url.hostname || url.hostname.endsWith('.') || url.port === '0' || url.username || url.password || url.search || url.hash || (url.pathname && url.pathname !== '/')) {
      throw new Error();
    }
    return url.origin;
  } catch {
    throw new Error('NU54_P09_DEV_ORIGIN must be an HTTPS origin or a loopback/emulator HTTP origin');
  }
}

function inlineDevTravelOrigin({types}, {origin}) {
  const target = path.resolve(__dirname, '../src/travel/publicDeployment.ts');
  return {
    visitor: {
      VariableDeclarator(declaration, state) {
        if (state.filename === target && declaration.node.id.name === 'devTravelOrigin') {
          declaration.node.init = types.stringLiteral(origin);
        }
      },
    },
  };
}

module.exports = {devOrigin, inlineDevTravelOrigin};
