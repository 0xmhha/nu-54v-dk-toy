import { JsonRpcChain, RpcError } from '../src/chain/rpc.ts';
import { fetchReceipt } from '../src/kiosk/receipt.ts';
import {
  validateEndpointUrl,
  validateKioskEndpoints,
} from '../src/kiosk/urlSecurity.ts';

const M = '0xF92a32CEB9d940057be7b76BF4e2Eb76409F61A4';
const O = '0xea4ff5e9d9680b14c5a0209810062e6612c0814522ab2e8d84caa97e70e7eaa0';

function setDev(value: boolean): () => void {
  const g = globalThis as { __DEV__?: boolean };
  const prev = g.__DEV__;
  g.__DEV__ = value;
  return () => {
    g.__DEV__ = prev;
  };
}

describe('endpoint URL security policy (P04-06)', () => {
  test('accepts valid HTTPS URLs in both dev and release modes', () => {
    for (const dev of [true, false]) {
      const restore = setDev(dev);
      try {
        expect(validateEndpointUrl('https://rpc.example', 'rpc')).toEqual({
          ok: true,
          url: 'https://rpc.example',
        });
        expect(validateEndpointUrl(' https://indexer.example:8443/api ', 'indexerUrl')).toEqual({
          ok: true,
          url: 'https://indexer.example:8443/api',
        });
      } finally {
        restore();
      }
    }
  });

  test('rejects remote cleartext http:// URLs even in __DEV__ mode', () => {
    for (const dev of [true, false]) {
      const restore = setDev(dev);
      try {
        expect(validateEndpointUrl('http://remote.example', 'rpc')).toEqual({
          ok: false,
          reason: 'INSECURE_HTTP',
        });
        expect(validateEndpointUrl('http://indexer.example:8080/', 'indexerUrl')).toEqual({
          ok: false,
          reason: 'INSECURE_HTTP',
        });
        expect(validateEndpointUrl('http://localhost.evil.com', 'rpc')).toEqual({
          ok: false,
          reason: 'INSECURE_HTTP',
        });
        expect(validateEndpointUrl('http://127.0.0.1.evil.com', 'rpc')).toEqual({
          ok: false,
          reason: 'INSECURE_HTTP',
        });
      } finally {
        restore();
      }
    }
  });

  test('allows loopback http:// URLs ONLY when __DEV__ is true', () => {
    const loopbacks = [
      'http://127.0.0.1:8545',
      'http://localhost:8080/',
      'http://[::1]:8545',
      'http://10.0.2.2:8080/anchor',
    ];

    const restoreDev = setDev(true);
    try {
      for (const u of loopbacks) {
        expect(validateEndpointUrl(u, 'rpc')).toEqual({ ok: true, url: u });
      }
    } finally {
      restoreDev();
    }

    const restoreRelease = setDev(false);
    try {
      for (const u of loopbacks) {
        expect(validateEndpointUrl(u, 'rpc')).toEqual({
          ok: false,
          reason: 'INSECURE_HTTP',
        });
      }
    } finally {
      restoreRelease();
    }
  });

  test('rejects malformed URLs, credentials in URL, non-http schemes, and invalid ports', () => {
    const invalid = [
      '',
      '   ',
      'ftp://rpc.example',
      'https://',
      'https://user:pass@rpc.example',
      'https://rpc.example:99999',
      'https://rpc.example:0',
      'not-a-url',
      'https://rpc.example/bad path',
    ];
    for (const u of invalid) {
      expect(validateEndpointUrl(u, 'rpc')).toEqual({
        ok: false,
        reason: 'INVALID_URL',
      });
    }
  });

  test('JsonRpcChain blocks insecure endpoints before calling fetch', async () => {
    const origFetch = globalThis.fetch;
    const mockFetch = jest.fn(async () => ({
      json: async () => ({ jsonrpc: '2.0', id: 1, result: '0x1' }),
    })) as unknown as typeof fetch;
    globalThis.fetch = mockFetch;

    try {
      const remoteHttp = new JsonRpcChain('http://remote.example');
      await expect(remoteHttp.balance('0x1111111111111111111111111111111111111111')).rejects.toThrow(
        RpcError,
      );
      expect(mockFetch).not.toHaveBeenCalled();

      const restoreRelease = setDev(false);
      try {
        const loopbackRelease = new JsonRpcChain('http://127.0.0.1:8545');
        await expect(
          loopbackRelease.balance('0x1111111111111111111111111111111111111111'),
        ).rejects.toThrow(RpcError);
        expect(mockFetch).not.toHaveBeenCalled();
      } finally {
        restoreRelease();
      }

      const restoreDev = setDev(true);
      try {
        const loopbackDev = new JsonRpcChain('http://127.0.0.1:8545');
        await expect(
          loopbackDev.balance('0x1111111111111111111111111111111111111111'),
        ).resolves.toBe(1n);
        expect(mockFetch).toHaveBeenCalledTimes(1);
      } finally {
        restoreDev();
      }

      const httpsRpc = new JsonRpcChain('https://rpc.example');
      await expect(
        httpsRpc.balance('0x1111111111111111111111111111111111111111'),
      ).resolves.toBe(1n);
      expect(mockFetch).toHaveBeenCalledTimes(2);
    } finally {
      globalThis.fetch = origFetch;
    }
  });

  test('fetchReceipt returns INSECURE_URL without calling fetch for cleartext non-loopback or release loopback', async () => {
    const called: string[] = [];
    const mockFetch = (async (url: string) => {
      called.push(url);
      return { status: 404, json: async () => ({ error: 'NOT_INDEXED' }) } as Response;
    }) as unknown as typeof fetch;

    expect(
      await fetchReceipt('http://remote.example/', M, O, { fetch: mockFetch, tries: 1 }),
    ).toEqual({
      status: 'unavailable',
      reason: 'INSECURE_URL',
    });
    expect(called).toHaveLength(0);

    const restoreRelease = setDev(false);
    try {
      expect(
        await fetchReceipt('http://127.0.0.1:8080/', M, O, { fetch: mockFetch, tries: 1 }),
      ).toEqual({
        status: 'unavailable',
        reason: 'INSECURE_URL',
      });
      expect(called).toHaveLength(0);
    } finally {
      restoreRelease();
    }

    const restoreDev = setDev(true);
    try {
      expect(
        await fetchReceipt('http://127.0.0.1:8080/', M, O, { fetch: mockFetch, tries: 1 }),
      ).toEqual({
        status: 'notIndexed',
      });
      expect(called).toHaveLength(1);
    } finally {
      restoreDev();
    }
  });

  test('validateKioskEndpoints checks rpc, indexerUrl, and anchorUrl', () => {
    expect(
      validateKioskEndpoints({
        rpc: 'https://rpc.example',
        indexerUrl: 'https://indexer.example',
        anchorUrl: 'https://anchor.example',
      }),
    ).toEqual({ ok: true });

    expect(
      validateKioskEndpoints({
        rpc: 'https://rpc.example',
        indexerUrl: 'http://remote.example',
      }),
    ).toEqual({ ok: false, field: 'indexerUrl', reason: 'INSECURE_HTTP' });

    expect(
      validateKioskEndpoints({
        rpc: 'https://rpc.example',
        anchorUrl: 'http://remote.example/anchor',
      }),
    ).toEqual({ ok: false, field: 'anchorUrl', reason: 'INSECURE_HTTP' });

    expect(
      validateKioskEndpoints({
        rpc: 'http://remote.example',
      }),
    ).toEqual({ ok: false, field: 'rpc', reason: 'INSECURE_HTTP' });
  });
});
