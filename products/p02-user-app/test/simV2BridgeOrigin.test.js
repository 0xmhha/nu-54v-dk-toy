/* eslint-env node, jest */
/* global globalThis */
const {transformFileSync} = require('@babel/core');
const path = require('node:path');
const React = require('react');
const Renderer = require('react-test-renderer');
const {simV2BridgeOrigin} = require('../build-tools/sim-v2-bridge-origin');

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
jest.mock('../src/specs/NativeShopQr.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeSubscriptionAlerts.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({
  __esModule: true,
  default: {
    loadProfile: async () => '',
    loadJournal: async () => '',
    saveJournal: async () => {},
    randomBytes: async size => Buffer.alloc(size, 0x42).toString('base64'),
    exchange: async () => JSON.stringify({}),
  },
}));
jest.mock('../src/travel/publicDeployment.ts', () => ({
  approvedTravelOrigin: 'https://places.example',
  devTravelOrigin: '',
}));
jest.mock('../src/specs/NativeOwnerWallet.ts', () => ({
  __esModule: true,
  default: {
    setHomeProtection: async () => {},
    loadProfile: async () => '',
    saveProfile: async () => {},
    compareAndSaveProfile: async () => true,
    randomBytes: async size => Buffer.alloc(size, 0x55).toString('base64'),
  },
}));

const mockScanOwner = jest.fn(async () => {});
jest.mock('../src/specs/NativeRenterBle.ts', () => ({
  __esModule: true,
  default: {
    loadDevices: async () => '',
    scan: async () => {},
    stopScan: async () => {},
    disconnect: async () => {},
    scanOwner: (service, seconds) => mockScanOwner(service, seconds),
    onScan: () => ({remove() {}}),
  },
}));

const ENV_KEYS = [
  'NU54_SIM_V2_BRIDGE_URL',
  'NU54_P09_PUBLIC_ORIGIN',
  'NU54_P09_DEV_ORIGIN',
  'NU54_CUSTOMER_ORDER_BUILD',
  'NU54_INSTALL_AUTHORITY_HEX',
];

function saveEnv() {
  const snapshot = {};
  for (const key of ENV_KEYS) {
    snapshot[key] = process.env[key];
  }
  return snapshot;
}

function restoreEnv(snapshot) {
  for (const [key, value] of Object.entries(snapshot)) {
    if (value === undefined) delete process.env[key];
    else process.env[key] = value;
  }
}

describe('simV2BridgeOrigin validation & Babel injection', () => {
  test('accepts valid loopback/emulator URLs and empty/unset values', () => {
    expect(simV2BridgeOrigin(undefined)).toBe('');
    expect(simV2BridgeOrigin('')).toBe('');
    expect(simV2BridgeOrigin('   ')).toBe('');
    expect(simV2BridgeOrigin('http://127.0.0.1:8092')).toBe('http://127.0.0.1:8092');
    expect(simV2BridgeOrigin('http://127.0.0.1:8092/')).toBe('http://127.0.0.1:8092');
    expect(simV2BridgeOrigin('http://10.0.2.2:8092')).toBe('http://10.0.2.2:8092');
    expect(simV2BridgeOrigin('ws://localhost:8092/v2/sim')).toBe('ws://localhost:8092/v2/sim');
    expect(simV2BridgeOrigin('wss://[::1]:8092/v2/sim')).toBe('wss://[::1]:8092/v2/sim');
    expect(simV2BridgeOrigin('https://LOCALHOST:8443')).toBe('https://localhost:8443');
  });

  test('rejects non-loopback hosts, credentials, queries, hashes, bad paths, bad schemes, and invalid ports', () => {
    const rejected = [
      'http://example.com',
      'https://evil.com:8092',
      'http://192.168.1.50:8092',
      'http://user:pass@127.0.0.1:8092',
      'http://user@127.0.0.1:8092',
      'http://127.0.0.1:8092?foo=1',
      'http://127.0.0.1:8092?',
      'http://127.0.0.1:8092#frag',
      'http://127.0.0.1:8092#',
      'http://127.0.0.1:8092/other',
      'http://127.0.0.1:8092/v2/sim/',
      'http://127.0.0.1:0',
      'http://127.0.0.1:65536',
      'http://127.0.0.1:999999',
      'http://127.0.0.1:',
      'ftp://127.0.0.1:8092',
    ];
    for (const candidate of rejected) {
      expect(() => simV2BridgeOrigin(candidate)).toThrow('NU54_SIM_V2_BRIDGE_URL must be a loopback or emulator origin');
    }
  });

  test('babel.config.js binds simV2BridgeUrl in simV2BridgeDeployment.ts and rejects remote origins', () => {
    const target = path.resolve(__dirname, '../src/wallet/simV2BridgeDeployment.ts');
    const compileSim = url => {
      const saved = saveEnv();
      try {
        delete process.env.NU54_P09_PUBLIC_ORIGIN;
        delete process.env.NU54_P09_DEV_ORIGIN;
        delete process.env.NU54_CUSTOMER_ORDER_BUILD;
        delete process.env.NU54_INSTALL_AUTHORITY_HEX;
        if (url === undefined) delete process.env.NU54_SIM_V2_BRIDGE_URL;
        else process.env.NU54_SIM_V2_BRIDGE_URL = url;
        return transformFileSync(target, {configFile: path.resolve(__dirname, '../babel.config.js')}).code;
      } finally {
        restoreEnv(saved);
      }
    };

    expect(compileSim(undefined).replace(/\s/g, '')).toContain('simV2BridgeUrl=""');
    expect(compileSim('http://10.0.2.2:8092')).toContain('http://10.0.2.2:8092');
    expect(compileSim('ws://localhost:8092/v2/sim')).toContain('ws://localhost:8092/v2/sim');
    expect(() => compileSim('https://evil.com:8092')).toThrow('NU54_SIM_V2_BRIDGE_URL must be a loopback or emulator origin');
  });

  test('metro.config.js cacheVersion changes when NU54_SIM_V2_BRIDGE_URL changes', () => {
    const loadMetroCacheVersion = simUrl => {
      const saved = saveEnv();
      try {
        delete process.env.NU54_P09_PUBLIC_ORIGIN;
        delete process.env.NU54_P09_DEV_ORIGIN;
        delete process.env.NU54_CUSTOMER_ORDER_BUILD;
        delete process.env.NU54_INSTALL_AUTHORITY_HEX;
        if (simUrl === undefined) delete process.env.NU54_SIM_V2_BRIDGE_URL;
        else process.env.NU54_SIM_V2_BRIDGE_URL = simUrl;
        let version;
        jest.isolateModules(() => {
          version = require('../metro.config.js').cacheVersion;
        });
        return version;
      } finally {
        restoreEnv(saved);
      }
    };

    const unsetVersion = loadMetroCacheVersion(undefined);
    const emulatorVersion = loadMetroCacheVersion('http://10.0.2.2:8092');
    const emulatorTrailingSlash = loadMetroCacheVersion('http://10.0.2.2:8092/');
    const wsVersion = loadMetroCacheVersion('ws://localhost:8092/v2/sim');

    expect(emulatorVersion).not.toBe(unsetVersion);
    expect(emulatorTrailingSlash).toBe(emulatorVersion);
    expect(wsVersion).not.toBe(emulatorVersion);
    expect(wsVersion).not.toBe(unsetVersion);
    expect(() => loadMetroCacheVersion('http://evil.com:8092')).toThrow(
      'NU54_SIM_V2_BRIDGE_URL must be a loopback or emulator origin',
    );
  });
});

describe('discoverSimV2Devices & WalletHome.scan simulator hardening', () => {
  const originalDev = globalThis.__DEV__;
  const originalEnv = process.env.NU54_SIM_V2_BRIDGE_URL;
  const originalGlobalBridge = globalThis.__NU54_SIM_V2_BRIDGE_URL__;
  const originalFetch = global.fetch;

  afterEach(() => {
    globalThis.__DEV__ = originalDev;
    if (originalEnv === undefined) delete process.env.NU54_SIM_V2_BRIDGE_URL;
    else process.env.NU54_SIM_V2_BRIDGE_URL = originalEnv;
    if (originalGlobalBridge === undefined) delete globalThis.__NU54_SIM_V2_BRIDGE_URL__;
    else globalThis.__NU54_SIM_V2_BRIDGE_URL__ = originalGlobalBridge;
    global.fetch = originalFetch;
    mockScanOwner.mockReset();
    mockScanOwner.mockImplementation(async () => {});
    const {configureSimV2DevBridge} = require('../src/wallet/boardLink');
    configureSimV2DevBridge({enabled: false});
  });

  function makeHealthzAdvFetch(advHandler) {
    return async url => {
      if (url === 'http://127.0.0.1:8092/healthz') {
        return {
          ok: true,
          status: 200,
          json: async () => ({
            ok: true,
            version: '2.0.0',
            port: 8092,
            deviceMode: 2,
            hwUid: 'a1b2c3d4'.repeat(4),
          }),
        };
      }
      if (url === 'http://127.0.0.1:8092/v2/sim/adv') {
        return advHandler();
      }
      throw new Error(`Unexpected URL: ${url}`);
    };
  }

  test('discoverSimV2Devices reads windowOpen from /v2/sim/adv, falls back to window:true on 404/error, and returns [] when __DEV__ is false', async () => {
    const {
      SIM_V2_DEVICE_HANDLE,
      configureSimV2DevBridge,
      discoverSimV2Devices,
    } = require('../src/wallet/boardLink');

    globalThis.__DEV__ = true;
    process.env.NU54_SIM_V2_BRIDGE_URL = 'http://127.0.0.1:8092';

    const closedList = await discoverSimV2Devices({
      fetchImpl: makeHealthzAdvFetch(async () => ({
        ok: true,
        status: 200,
        json: async () => ({ok: true, windowOpen: false}),
      })),
    });
    expect(closedList).toEqual([
      {address: SIM_V2_DEVICE_HANDLE, name: 'NU54-SIM-V2 (a1b2c3d4)', window: false},
    ]);

    const openNestedList = await discoverSimV2Devices({
      fetchImpl: makeHealthzAdvFetch(async () => ({
        ok: true,
        status: 200,
        json: async () => ({ok: true, adv: {windowOpen: true}}),
      })),
    });
    expect(openNestedList).toEqual([
      {address: SIM_V2_DEVICE_HANDLE, name: 'NU54-SIM-V2 (a1b2c3d4)', window: true},
    ]);

    const notFoundList = await discoverSimV2Devices({
      fetchImpl: makeHealthzAdvFetch(async () => ({
        ok: false,
        status: 404,
        json: async () => ({ok: false}),
      })),
    });
    expect(notFoundList).toEqual([
      {address: SIM_V2_DEVICE_HANDLE, name: 'NU54-SIM-V2 (a1b2c3d4)', window: true},
    ]);

    const networkErrorList = await discoverSimV2Devices({
      fetchImpl: makeHealthzAdvFetch(async () => {
        throw new Error('ECONNREFUSED');
      }),
    });
    expect(networkErrorList).toEqual([
      {address: SIM_V2_DEVICE_HANDLE, name: 'NU54-SIM-V2 (a1b2c3d4)', window: true},
    ]);

    globalThis.__DEV__ = false;
    configureSimV2DevBridge({enabled: true, httpBase: 'http://127.0.0.1:8092'});
    expect(
      await discoverSimV2Devices({
        fetchImpl: makeHealthzAdvFetch(async () => ({
          ok: true,
          status: 200,
          json: async () => ({ok: true, windowOpen: true}),
        })),
      }),
    ).toEqual([]);
  });

  test('boardLink uses Babel-injected simV2BridgeUrl only in __DEV__ when env and global are unset', async () => {
    delete process.env.NU54_SIM_V2_BRIDGE_URL;
    delete globalThis.__NU54_SIM_V2_BRIDGE_URL__;

    let isolatedBoardLink;
    jest.isolateModules(() => {
      jest.doMock('../src/wallet/simV2BridgeDeployment.ts', () => ({
        simV2BridgeUrl: 'http://127.0.0.1:8092',
      }));
      isolatedBoardLink = require('../src/wallet/boardLink');
    });

    globalThis.__DEV__ = true;
    const devResult = await isolatedBoardLink.discoverSimV2Devices({
      fetchImpl: makeHealthzAdvFetch(async () => ({
        ok: true,
        status: 200,
        json: async () => ({ok: true, windowOpen: false}),
      })),
    });
    expect(devResult).toEqual([
      {address: isolatedBoardLink.SIM_V2_DEVICE_HANDLE, name: 'NU54-SIM-V2 (a1b2c3d4)', window: false},
    ]);

    globalThis.__DEV__ = false;
    expect(await isolatedBoardLink.discoverSimV2Devices({
      fetchImpl: makeHealthzAdvFetch(async () => ({
        ok: true,
        status: 200,
        json: async () => ({ok: true, windowOpen: true}),
      })),
    })).toEqual([]);
  });

  test('WalletHome.scan() still discovers simulator board when Ble.scanOwner rejects with NO_BLUETOOTH in __DEV__', async () => {
    const {WalletHome} = require('../src/wallet/WalletHome');
    globalThis.__DEV__ = true;
    process.env.NU54_SIM_V2_BRIDGE_URL = 'http://127.0.0.1:8092';
    mockScanOwner.mockRejectedValue(new Error('NO_BLUETOOTH'));

    global.fetch = jest.fn(async url => {
      if (String(url).endsWith('/healthz')) {
        return {
          ok: true,
          status: 200,
          json: async () => ({
            ok: true,
            version: '2.0.0',
            port: 8092,
            deviceMode: 2,
            hwUid: 'deadbeef'.repeat(4),
          }),
        };
      }
      return {
        ok: true,
        status: 200,
        json: async () => ({ok: true, windowOpen: true}),
      };
    });

    const flush = async () => {
      await Renderer.act(async () => {
        for (let i = 0; i < 20; i += 1) await Promise.resolve();
      });
    };

    let tree;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(
          React.createElement(WalletHome, {
            permission: async () => true,
            honorExistingRental: false,
            rental: () => {},
            orders: () => {},
          }),
        );
      });
      await flush();
      const connectBtn = tree.root.findAll(
        n => n.props.accessibilityLabel === '설치된 보드 연결' && typeof n.props.onPress === 'function',
      )[0];
      await Renderer.act(async () => {
        connectBtn.props.onPress();
      });
      const findBtn = tree.root.findAll(
        n => n.props.accessibilityLabel === '하드월렛 기기 찾기' && typeof n.props.onPress === 'function',
      )[0];
      await Renderer.act(async () => {
        findBtn.props.onPress();
      });
      await flush();

      const text = JSON.stringify(tree.toJSON() ?? '');
      expect(mockScanOwner).toHaveBeenCalledTimes(1);
      expect(text).toContain('NU54-SIM-V2 (deadbeef)');
      expect(text).not.toContain('블루투스 권한을 확인하고 다시 검색하세요.');

      // When no simulator board is available and Ble.scanOwner fails, the BLE error still surfaces.
      delete process.env.NU54_SIM_V2_BRIDGE_URL;
      await Renderer.act(async () => {
        findBtn.props.onPress();
      });
      await flush();
      expect(JSON.stringify(tree.toJSON() ?? '')).toContain('블루투스 권한을 확인하고 다시 검색하세요.');
    } finally {
      await Renderer.act(async () => {
        tree?.unmount();
      });
    }
  });
});
