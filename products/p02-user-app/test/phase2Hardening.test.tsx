import React from 'react';
import {readFileSync} from 'node:fs';
import {resolve} from 'node:path';
import {Platform, ScrollView, TextInput} from 'react-native';
import Renderer from 'react-test-renderer';
import {namedTokenAbiSha256, type CommercePaymentProfile, type CommerceSelection} from '@nu54/protocol';
import App from '../src/App';
import {
  TaxFreeCheckoutCard,
  derivePassportDigest,
  generateCsprngSaltHex,
  type TaxFreeCheckoutState,
} from '../src/merchant/TaxFreeCheckoutCard';
import {TravelHome} from '../src/travel/TravelHome';
import {BoardLife, type BoardLifeProps} from '../src/wallet/BoardLife';
import {
  SIM_V2_DEVICE_HANDLE,
  configureSimV2DevBridge,
  discoverSimV2Board,
  discoverSimV2Devices,
  getSimV2DevConfig,
} from '../src/wallet/boardLink';
import {boardFailure} from '../src/wallet/boardReturn';
import {OwnerSession} from '../src/wallet/ownerSession';
import {pinChangeOperation, type SpendingStatus} from '../src/wallet/ownerWire';
import {defaultReadState} from '../src/wallet/readProfiles';
import type {SimFetch} from '../src/wallet/simV2Bridge';
import {DEVICE_MODE} from '../src/wallet/hwV2Wire';
import {WalletHome} from '../src/wallet/WalletHome';
import type {WalletStorage} from '../src/wallet/profile';
import {generation, now, payer, policy as mockPolicy} from './fixtures/order';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
jest.mock('../src/specs/NativeShopQr.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeSubscriptionAlerts.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({
  __esModule: true,
  default: {
    loadProfile: async () => '',
    loadJournal: async () => '',
    saveJournal: async () => {},
    randomBytes: async (size: number) => Buffer.alloc(size, 0x42).toString('base64'),
    exchange: async () => JSON.stringify({}),
  },
}));
jest.mock('../src/travel/publicDeployment.ts', () => ({
  approvedTravelOrigin: 'https://places.example',
  devTravelOrigin: '',
}));

let mockStored = '';
const mockScanOwner = jest.fn<Promise<void>, [string, number]>(async () => {});
jest.mock('../src/specs/NativeOwnerWallet.ts', () => ({
  __esModule: true,
  default: {
    setHomeProtection: async () => {},
    loadProfile: async () => mockStored,
    saveProfile: async (value: string) => {
      mockStored = value;
    },
    compareAndSaveProfile: async (expected: string, next: string) => {
      if (expected !== mockStored) return false;
      mockStored = next;
      return true;
    },
    randomBytes: async (size: number) => Buffer.alloc(size, 0x55).toString('base64'),
  },
}));
jest.mock('../src/specs/NativeRenterBle.ts', () => ({
  __esModule: true,
  default: {
    loadDevices: async () => '',
    scan: async () => {},
    stopScan: async () => {},
    disconnect: async () => {},
    scanOwner: (service: string, seconds: number) => mockScanOwner(service, seconds),
    onScan: () => ({remove() {}}),
  },
}));

const appRoot = resolve(__dirname, '..');
const DEVICE_FP = 'ab'.repeat(32);
const RETURN_HOME = '0x' + 'cd'.repeat(20);
const ENROLLMENT = {
  version: 2 as const,
  device: '34'.repeat(29) + 'a1b2c3',
  boardSPKI: '24'.repeat(32),
  ca: 'Q0E=',
  certificateChain: ['MA=='],
};

const baseStatus = (pinWait = 0): SpendingStatus => ({
  account: payer,
  returnAddress: RETURN_HOME,
  perPayment: 30_000_000n,
  daily: 100_000_000n,
  pinWait,
  orderOpen: false,
  leftToday: 1n,
  sends: true,
});

const treeText = (tree: Renderer.ReactTestRenderer): string => JSON.stringify(tree.toJSON() ?? '');

async function flushMicrotasks(rounds = 20): Promise<void> {
  await Renderer.act(async () => {
    for (let i = 0; i < rounds; i += 1) {
      await Promise.resolve();
    }
  });
}

describe('M-01: 3-byte PIN change status decoding (Contract A)', () => {
  function makeSession(replyOrError: Uint8Array | Error, reopenStatus?: SpendingStatus): OwnerSession {
    const session = Object.create(OwnerSession.prototype) as OwnerSession;
    const statusMock = jest.fn(async () => baseStatus(0));
    if (reopenStatus) {
      statusMock.mockResolvedValueOnce(baseStatus(0)).mockResolvedValueOnce(reopenStatus);
    }
    Object.assign(session, {
      handle: 'board-handle',
      closed: false,
      taken: false,
      reopen: jest.fn(async () => {}),
      spendingStatus: statusMock,
      spendingAction: jest.fn(async () => {
        if (replyOrError instanceof Error) throw replyOrError;
        return replyOrError;
      }),
    });
    return session;
  }

  test.each<[number, string, string]>([
    [0x01, 'PIN_WRONG', '보드가 PIN을 바꾸지 않았습니다'],
    [0x02, 'ORDER_PIN_WAIT', 'PIN을 여러 번 틀려'],
    [0x03, 'PIN_LOCKED', 'PIN을 10번 틀려'],
    [0x04, 'PIN_WEAK', '보드가 PIN을 바꾸지 않았습니다'],
    [0x05, 'PIN_MISMATCH', '보드가 PIN을 바꾸지 않았습니다'],
    [0x06, 'PIN_TIMEOUT', '보드가 PIN을 바꾸지 않았습니다'],
  ])('decodes 3-byte [0x8a, 0x01, 0x0%s] -> %s immediately with expected Korean message', async (errCode, expectedCode, expectedSnippet) => {
    const session = makeSession(Uint8Array.of(pinChangeOperation, 0x01, errCode));
    await expect(session.changePin(generation, payer, () => {})).rejects.toThrow(expectedCode);
    const rendered = boardFailure(new Error(expectedCode));
    expect(rendered).toContain(expectedSnippet);
  });

  test('preserves 1-byte success, rejects 2-byte/unknown 3-byte/4-byte frames as BOARD_REPLY, and preserves legacy silent disconnect fallback', async () => {
    await expect(makeSession(Uint8Array.of(pinChangeOperation)).changePin(generation, payer, () => {})).resolves.toBeUndefined();

    for (const invalid of [
      Uint8Array.of(pinChangeOperation, 0x00),
      Uint8Array.of(pinChangeOperation, 0x01),
      Uint8Array.of(pinChangeOperation, 0x01, 0x00),
      Uint8Array.of(pinChangeOperation, 0x01, 0x07),
      Uint8Array.of(pinChangeOperation, 0x02, 0x01),
      Uint8Array.of(pinChangeOperation, 0x01, 0x01, 0x00),
    ]) {
      await expect(makeSession(invalid).changePin(generation, payer, () => {})).rejects.toThrow('BOARD_REPLY');
    }

    const legacySession = makeSession(new Error('OWNER_DISCONNECTED'), baseStatus(0));
    await expect(legacySession.changePin(generation, payer, () => {})).rejects.toThrow('PIN_NOT_CHANGED');
  });
});

describe('H-04: Dev-only SimV2DevBridge discovery & OwnerKeys API 31+ securityLevel', () => {
  const originalDev = (globalThis as {__DEV__?: boolean}).__DEV__;
  const originalEnv = process.env.NU54_SIM_V2_BRIDGE_URL;
  const originalFetch = global.fetch;

  afterEach(() => {
    (globalThis as {__DEV__?: boolean}).__DEV__ = originalDev;
    if (originalEnv === undefined) {
      delete process.env.NU54_SIM_V2_BRIDGE_URL;
    } else {
      process.env.NU54_SIM_V2_BRIDGE_URL = originalEnv;
    }
    global.fetch = originalFetch;
    configureSimV2DevBridge({enabled: false});
    mockStored = '';
    mockScanOwner.mockClear();
  });

  test('discovers SimV2 bridge via NU54_SIM_V2_BRIDGE_URL in __DEV__ and stays completely disabled when __DEV__ is false', async () => {
    const fakeFetch: SimFetch = async url => {
      expect(url).toBe('http://127.0.0.1:8092/healthz');
      return {
        ok: true,
        status: 200,
        json: async () => ({
          ok: true,
          version: '2.0.0',
          port: 8092,
          deviceMode: DEVICE_MODE.RENTAL,
          hwUid: 'a1b2c3d4'.repeat(4),
        }),
      };
    };

    // Disabled by default when no env var and no explicit configureSimV2DevBridge({enabled: true})
    delete process.env.NU54_SIM_V2_BRIDGE_URL;
    expect(await discoverSimV2Board({fetchImpl: fakeFetch})).toBeUndefined();
    expect(await discoverSimV2Devices({fetchImpl: fakeFetch})).toEqual([]);

    // Enabled automatically via NU54_SIM_V2_BRIDGE_URL in __DEV__
    (globalThis as {__DEV__?: boolean}).__DEV__ = true;
    process.env.NU54_SIM_V2_BRIDGE_URL = 'http://127.0.0.1:8092';
    const found = await discoverSimV2Board({fetchImpl: fakeFetch});
    expect(found).toEqual({
      address: SIM_V2_DEVICE_HANDLE,
      name: 'NU54-SIM-V2 (a1b2c3d4)',
    });
    const list = await discoverSimV2Devices({fetchImpl: fakeFetch});
    expect(list).toHaveLength(1);
    expect(list[0]?.address).toBe(SIM_V2_DEVICE_HANDLE);

    // Rejects non-loopback remote URLs even in __DEV__
    process.env.NU54_SIM_V2_BRIDGE_URL = 'http://evil.example:8092';
    expect(await discoverSimV2Board({fetchImpl: fakeFetch})).toBeUndefined();

    // Release build (__DEV__ = false): completely disabled even when env or config set
    process.env.NU54_SIM_V2_BRIDGE_URL = 'http://127.0.0.1:8092';
    configureSimV2DevBridge({enabled: true, httpBase: 'http://127.0.0.1:8092'});
    (globalThis as {__DEV__?: boolean}).__DEV__ = false;
    expect(getSimV2DevConfig().enabled).toBe(false);
    expect(await discoverSimV2Board({fetchImpl: fakeFetch})).toBeUndefined();
    expect(await discoverSimV2Devices({fetchImpl: fakeFetch})).toEqual([]);
  });

  test('WalletHome.scan() merges SimV2 dev bridge board when NU54_SIM_V2_BRIDGE_URL is set in __DEV__', async () => {
    Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true});
    (globalThis as {__DEV__?: boolean}).__DEV__ = true;
    process.env.NU54_SIM_V2_BRIDGE_URL = 'http://127.0.0.1:8092';
    global.fetch = jest.fn(async () => ({
      ok: true,
      status: 200,
      json: async () => ({
        ok: true,
        version: '2.0.0',
        port: 8092,
        deviceMode: DEVICE_MODE.RENTAL,
        hwUid: 'deadbeef'.repeat(4),
      }),
    })) as unknown as typeof fetch;

    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(
          <WalletHome permission={async () => true} honorExistingRental={false} rental={() => {}} orders={() => {}} />,
        );
      });
      await flushMicrotasks();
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
      await flushMicrotasks();
      expect(mockScanOwner).toHaveBeenCalledTimes(1);
      expect(treeText(tree)).toContain('NU54-SIM-V2 (deadbeef)');
    } finally {
      await Renderer.act(async () => {
        tree?.unmount();
      });
    }
  });

  test('OwnerKeys.kt uses API 31+ securityLevel and build.gradle hardcodes Release ALLOW_SOFTWARE_OWNER_KEY_FOR_EMULATOR=false', () => {
    const ownerKeysSrc = readFileSync(
      resolve(appRoot, 'android/app/src/main/java/com/nu54renter/ble/OwnerKeys.kt'),
      'utf8',
    );
    const buildGradleSrc = readFileSync(resolve(appRoot, 'android/app/build.gradle'), 'utf8');

    expect(ownerKeysSrc).toContain('Build.VERSION.SDK_INT >= Build.VERSION_CODES.S');
    expect(ownerKeysSrc).toContain('SECURITY_LEVEL_TRUSTED_ENVIRONMENT');
    expect(ownerKeysSrc).toContain('SECURITY_LEVEL_STRONGBOX');
    expect(ownerKeysSrc).toContain('BuildConfig.DEBUG && BuildConfig.ALLOW_SOFTWARE_OWNER_KEY_FOR_EMULATOR');
    expect(ownerKeysSrc).toContain('deleteEntry(signing)');

    expect(buildGradleSrc).toContain('ALLOW_SOFTWARE_OWNER_KEY_FOR_EMULATOR');
    expect(buildGradleSrc).toContain('nu54AllowEmulatorKey');
    const releaseBlock = /release\s*\{[\s\S]*?\}/.exec(buildGradleSrc)?.[0] ?? '';
    expect(releaseBlock).toContain('buildConfigField "boolean", "ALLOW_SOFTWARE_OWNER_KEY_FOR_EMULATOR", "false"');
  });
});

describe('M-03 & M-04: Android BLE/storage hardening & Release ProGuard/R8 contracts', () => {
  test('RenterBleModule.kt validates PAIRING_VARIANT_PIN, fixes emitOnBondLost, encrypts nu54-renter storage, and logs removeBond warning', () => {
    const src = readFileSync(
      resolve(appRoot, 'android/app/src/main/java/com/nu54renter/ble/RenterBleModule.kt'),
      'utf8',
    );
    expect(src).toContain('EXTRA_PAIRING_VARIANT');
    expect(src).toContain('PAIRING_VARIANT_PIN');
    expect(src).toContain('PAIRING_VARIANT_REJECTED');
    expect(src).toContain('abortBroadcast()');

    // emitOnBondLost must NOT be gated by `val target = bonding?.first ?: return` before ACTION_BOND_STATE_CHANGED
    const receiverBlock = /private val pairing = object : BroadcastReceiver\(\) \{[\s\S]*?\n {2}\}/.exec(src)?.[0] ?? '';
    expect(receiverBlock).not.toMatch(/val target = bonding\?\.first \?: return[\s\S]*ACTION_BOND_STATE_CHANGED/);
    expect(receiverBlock).toContain('emitOnBondLost(device.address)');
    expect(receiverBlock).toContain('BluetoothDevice.BOND_BONDED');

    // Encrypted nu54-renter storage with AES-256-GCM + AAD + migration
    expect(src).toContain('nu54-renter-storage-aes256');
    expect(src).toContain('AES/GCM/NoPadding');
    expect(src).toContain('updateAAD');
    expect(src).toContain('nu54-renter:v1:');
    expect(src).toContain('v1:');

    // Structured warning on removeBond reflection failure
    expect(src).toContain('Log.w(');
    expect(src).toContain('removeBond reflection');
  });

  test('Android build.gradle enables Release ProGuard/R8 and proguard-rules.pro preserves RN/NU54/ZXing classes', () => {
    const gradleSrc = readFileSync(resolve(appRoot, 'android/app/build.gradle'), 'utf8');
    const proguardSrc = readFileSync(resolve(appRoot, 'android/app/proguard-rules.pro'), 'utf8');

    expect(gradleSrc).toMatch(/def\s+enableProguardInReleaseBuilds\s*=\s*true/);
    expect(proguardSrc).toContain('-keep class com.nu54renter.** { *; }');
    expect(proguardSrc).toContain('-keep class com.nu54.** { *; }');
    expect(proguardSrc).toContain('@com.facebook.proguard.annotations.DoNotStrip');
    expect(proguardSrc).toContain('@com.facebook.react.bridge.ReactMethod');
    expect(proguardSrc).toContain('com.facebook.react.bridge.NativeModule');
    expect(proguardSrc).toContain('com.facebook.react.turbomodule.core.interfaces.TurboModule');
    expect(proguardSrc).toContain('com.google.zxing.**');
  });
});

describe('M-05: Senior UX/UI Polish (4 mobile UX fixes)', () => {
  const originalFetch = global.fetch;

  afterEach(() => {
    global.fetch = originalFetch;
    mockStored = '';
  });

  test('TravelHome renders top sticky alert banner and smoothly scrolls to catalog/place/top', async () => {
    const scrollToSpy = jest.spyOn(ScrollView.prototype, 'scrollTo').mockImplementation(() => {});
    const origRaf = global.requestAnimationFrame;
    const origCancelRaf = global.cancelAnimationFrame;
    global.requestAnimationFrame = (cb: (time: number) => void): number => {
      cb(0);
      return 1;
    };
    global.cancelAnimationFrame = () => {};

    const catalogPayload = {
      version: 1,
      environment: 'public' as const,
      places: [
        {
          id: 'place-1',
          name: '한옥 카페',
          region: 'seoul',
          category: 'restaurant',
          address: '서울 종로구 1',
          source: 'public',
          updatedAt: '2026-12-01',
          latitude: 37.57,
          longitude: 126.98,
        },
      ],
    };

    let failNext = false;
    global.fetch = jest.fn(async (url: string) => {
      if (url.endsWith('/v1/region-options')) {
        return {ok: true, url, json: async () => [{code: 'seoul', name: '서울'}]};
      }
      if (failNext) {
        return {ok: false, url, json: async () => ({})};
      }
      return {ok: true, url, json: async () => catalogPayload};
    }) as unknown as typeof fetch;

    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(<TravelHome back={() => {}} permission={async () => true} />);
      });
      await flushMicrotasks();

      // Trigger region search -> mounts catalog section with onLayout anchor and scrolls
      const seoulBtn = tree.root.findAll(
        n => n.props.accessibilityLabel === '서울' && typeof n.props.onPress === 'function',
      )[0];
      await Renderer.act(async () => {
        seoulBtn.props.onPress();
      });
      await flushMicrotasks();

      const catalogSection = tree.root.findAll(n => n.props.testID === 'travel-catalog-section')[0];
      expect(catalogSection).toBeDefined();
      await Renderer.act(async () => {
        catalogSection.props.onLayout({nativeEvent: {layout: {y: 240}}});
      });
      expect(scrollToSpy).toHaveBeenCalledWith({y: 240, animated: true});

      // Select place -> mounts place section with onLayout anchor and scrolls
      const placeBtn = tree.root.findAll(
        n => n.props.accessibilityLabel === '한옥 카페' && typeof n.props.onPress === 'function',
      )[0];
      await Renderer.act(async () => {
        placeBtn.props.onPress();
      });
      await flushMicrotasks();

      const placeSection = tree.root.findAll(n => n.props.testID === 'travel-place-section')[0];
      expect(placeSection).toBeDefined();
      await Renderer.act(async () => {
        placeSection.props.onLayout({nativeEvent: {layout: {y: 620}}});
      });
      expect(scrollToSpy).toHaveBeenCalledWith({y: 620, animated: true});

      // Trigger search failure -> top sticky error banner appears immediately with alert role and scrolls to top
      scrollToSpy.mockClear();
      failNext = true;
      const refreshBtn = tree.root.findAll(
        n => n.props.accessibilityLabel === '공개 장소 정보 다시 조회' && typeof n.props.onPress === 'function',
      )[0];
      await Renderer.act(async () => {
        refreshBtn.props.onPress();
      });
      await flushMicrotasks();
      expect(scrollToSpy).toHaveBeenCalledWith({y: 0, animated: true});

      const banner = tree.root.findAll(n => n.props.testID === 'travel-error-banner')[0];
      expect(banner).toBeDefined();
      const alertNode = banner.findAll(n => n.props.accessibilityRole === 'alert')[0];
      expect(alertNode).toBeDefined();
      expect(alertNode.props.accessibilityLiveRegion).toBe('assertive');
      expect(alertNode.props.children).toContain('공개 정보를 갱신하지 못했습니다');

      // Ensure banner is rendered BEFORE ScrollView (top/sticky) and not duplicated at bottom
      const rootJson = tree.toJSON() as {children?: Array<{props?: {testID?: string}}>};
      expect(rootJson.children?.[0]?.props?.testID).toBe('travel-error-banner');
      const allHostAlerts = tree.root.findAll(
        n => typeof n.type === 'string' && n.props.accessibilityRole === 'alert',
      );
      expect(allHostAlerts).toHaveLength(1);
    } finally {
      scrollToSpy.mockRestore();
      global.requestAnimationFrame = origRaf;
      global.cancelAnimationFrame = origCancelRaf;
      await Renderer.act(async () => {
        tree?.unmount();
      });
    }
  });

  test('WalletHome hides stale SW2 rejection tail and "보드 연결하기" card once active/registered, and BoardLife hides "보드 연결하기" when hasEnrollment=true', async () => {
    Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true});
    mockStored = JSON.stringify({version: 2, exercised: true, mode: 'personal', enrollment: ENROLLMENT});
    const connectSpy = jest.spyOn(OwnerSession.prototype, 'connect').mockResolvedValue(undefined);
    const closeSpy = jest.spyOn(OwnerSession.prototype, 'close').mockImplementation(() => {});
    const identitySpy = jest.spyOn(OwnerSession.prototype, 'identity').mockResolvedValue({
      publicKey: new Uint8Array(65),
      fingerprint: 'ab'.repeat(32),
    });
    const statusSpy = jest.spyOn(OwnerSession.prototype, 'status').mockResolvedValue({
      state: 'active',
      device: ENROLLMENT.device,
      owner: 'ab'.repeat(32),
      generation: 1n,
      root: 2,
      profile: 1,
      backedUp: false,
    });
    const scanListenerSpy = jest.spyOn(
      require('../src/specs/NativeRenterBle.ts').default,
      'onScan',
    ).mockImplementation((cb: unknown) => {
      (cb as (value: string) => void)(JSON.stringify({name: 'NU54 a1b2c3', address: 'board-active-1'}));
      return {remove() {}};
    });

    let walletTree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        walletTree = Renderer.create(
          <WalletHome
            tabbed
            requestScreen={{screen: 'owner', nonce: 1}}
            permission={async () => true}
            honorExistingRental={false}
            rental={() => {}}
            orders={() => {}}
          />,
        );
      });
      await flushMicrotasks();

      // Before board status is confirmed active: shows label guidance + SW2 rejection tail + "보드 연결하기"
      const before = treeText(walletTree);
      expect(before).toContain('보드 라벨의 끝 6자리와 같은지 확인하세요.');
      expect(before).toContain('다르면 보드에서 SW2를 눌러 거절하세요.');
      expect(before).toContain('보드 연결하기');

      // Scan & check board status -> status.state === 'active' (boardRegistered === true)
      const findBtn = walletTree.root.findAll(
        n => n.props.accessibilityLabel === '하드월렛 기기 찾기' && typeof n.props.onPress === 'function',
      )[0];
      await Renderer.act(async () => {
        findBtn.props.onPress();
      });
      await flushMicrotasks();

      const checkBtn = walletTree.root.findAll(
        n => n.props.accessibilityLabel === '등록 상태 확인' && typeof n.props.onPress === 'function',
      )[0];
      expect(checkBtn).toBeDefined();
      await Renderer.act(async () => {
        checkBtn.props.onPress();
      });
      await flushMicrotasks();

      const after = treeText(walletTree);
      // Preserves testID="board-id-suffix" and label confirmation sentence
      const suffix = walletTree.root.findAll(n => n.props.testID === 'board-id-suffix')[0];
      expect(suffix).toBeDefined();
      expect(after).toContain('보드 라벨의 끝 6자리와 같은지 확인하세요.');
      // Hides stale SW2 rejection tail and stale "보드 연결하기" card once active/registered
      expect(after).not.toContain('다르면 보드에서 SW2를 눌러 거절하세요.');
      expect(after).not.toContain('보드 연결하기');
    } finally {
      connectSpy.mockRestore();
      closeSpy.mockRestore();
      identitySpy.mockRestore();
      statusSpy.mockRestore();
      scanListenerSpy.mockRestore();
      await Renderer.act(async () => {
        walletTree?.unmount();
      });
    }

    // BoardLife setup screen: hides "보드 연결하기" when hasEnrollment=true, shows it when hasEnrollment=false
    const baseStorage: WalletStorage = {
      version: 2,
      exercised: false,
      mode: 'personal',
      walletRead: {...defaultReadState, endpoints: {stable: 'https://rpc.example'}},
    };
    const makeProps = (hasEnrollment: boolean): BoardLifeProps => ({
      screen: 'setup',
      stored: baseStorage,
      native: null,
      hasEnrollment,
      found: hasEnrollment ? [{address: 'board-1', name: 'NU54'}] : [],
      busy: false,
      scan: () => {},
      go: () => {},
      orders: () => {},
      work: () => {},
      say: () => {},
      withBoard: async () => undefined as never,
      wait: () => {},
      commit: async () => {},
      copy: () => {},
      seen: () => {},
    });

    let enrolledLife!: Renderer.ReactTestRenderer;
    let freshLife!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        enrolledLife = Renderer.create(<BoardLife {...makeProps(true)} />);
        freshLife = Renderer.create(<BoardLife {...makeProps(false)} />);
      });
      expect(treeText(enrolledLife)).not.toContain('보드 연결하기');
      expect(treeText(enrolledLife)).toContain('서명 시험 하기');
      expect(treeText(freshLife)).toContain('보드 연결하기');
    } finally {
      await Renderer.act(async () => {
        enrolledLife?.unmount();
        freshLife?.unmount();
      });
    }
  });

  test('App.tsx keeps "설정" tab highlighted on settings -> 내 보드 -> 체인과 계정 (accounts screen)', async () => {
    Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true});
    mockStored = JSON.stringify({
      version: 2,
      exercised: true,
      mode: 'personal',
      verified: {boardFingerprint: DEVICE_FP, address: payer, generation: Number(generation), network: '8283'},
      spendingBoard: {device: DEVICE_FP, account: payer, generation: Number(generation), testedAt: now, returnAddress: RETURN_HOME},
    });
    let tree!: Renderer.ReactTestRenderer;
    const selectedTabs = (): string[] => [
      ...new Set(
        tree.root
          .findAll(n => n.props.accessibilityRole === 'tab' && n.props.accessibilityState?.selected)
          .map(n => n.props.accessibilityLabel as string),
      ),
    ];
    const pressBtn = async (label: string, role?: string): Promise<void> => {
      const btn = tree.root.findAll(
        n => n.props.accessibilityLabel === label && typeof n.props.onPress === 'function' && (!role || n.props.accessibilityRole === role),
      )[0];
      expect(btn).toBeDefined();
      await Renderer.act(async () => {
        btn.props.onPress();
      });
      await flushMicrotasks();
    };
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(<App />);
      });
      await flushMicrotasks();
      await pressBtn('설정', 'tab');
      await pressBtn('내 보드', 'button');
      await pressBtn('체인과 계정', 'button');
      expect(selectedTabs()).toEqual(['설정']);
    } finally {
      await Renderer.act(async () => {
        tree?.unmount();
      });
    }
  });
});

describe('M-06: TaxFreeCheckoutCard privacy controls, CSPRNG salt, and Android API 34+ sensitivity', () => {
  const wonProfile: CommercePaymentProfile = {
    ...mockPolicy,
    abiSha256: namedTokenAbiSha256,
    asset: mockPolicy.asset,
    token: {name: 'NU54 Test KRW', symbol: 'tKRW', label: 'tKRW', decimals: 2},
  };
  const selection: CommerceSelection = {
    'gift::standard': {
      row: {
        sku: 'gift',
        optionKey: 'standard',
        label: '기념품',
        asset: mockPolicy.asset,
        version: 1,
        unitPrice: '2000000',
        available: 5,
        expiresAt: new Date((now + 600) * 1000).toISOString(),
        metadata: {tax: 'vat10', takeAway: true, taxRefund: true},
      },
      quantity: 1,
    },
  };
  const instantPolicy = {enabled: true, minWon: '15000', maxWon: '1000000'};

  test('uses fresh per-checkout 16-byte CSPRNG salt by default and masks passport input with reveal toggle', async () => {
    const salt1 = generateCsprngSaltHex();
    const salt2 = generateCsprngSaltHex();
    expect(salt1).toMatch(/^[0-9a-f]{32}$/);
    expect(salt2).toMatch(/^[0-9a-f]{32}$/);
    expect(salt1).not.toBe(salt2);

    // Explicit salt remains deterministic
    expect(derivePassportDigest('M12345678', 'fixed-unit-salt')).toBe(
      derivePassportDigest('  m1234 5678 ', 'fixed-unit-salt'),
    );

    const statesA: TaxFreeCheckoutState[] = [];
    const statesB: TaxFreeCheckoutState[] = [];
    let treeA!: Renderer.ReactTestRenderer;
    let treeB!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        treeA = Renderer.create(
          <TaxFreeCheckoutCard
            selection={selection}
            profile={wonProfile}
            taxFreeShop="TF-SEOUL-01"
            instantPolicy={instantPolicy}
            initialEnabled
            onChange={s => statesA.push(s)}
          />,
        );
        treeB = Renderer.create(
          <TaxFreeCheckoutCard
            selection={selection}
            profile={wonProfile}
            taxFreeShop="TF-SEOUL-01"
            instantPolicy={instantPolicy}
            initialEnabled
            onChange={s => statesB.push(s)}
          />,
        );
      });

      const inputA = treeA.root.findByType(TextInput);
      const inputB = treeB.root.findByType(TextInput);

      // Privacy props enabled by default
      expect(inputA.props.secureTextEntry).toBe(true);
      expect(inputA.props.importantForAutofill).toBe('no');
      expect(inputA.props.autoComplete).toBe('off');
      expect(inputA.props.textContentType).toBe('none');

      // Reveal / hide toggle flips secureTextEntry
      const showBtn = treeA.root.findAll(
        n => n.props.accessibilityRole === 'button' && n.props.accessibilityLabel === '보기',
      )[0];
      expect(showBtn).toBeDefined();
      await Renderer.act(async () => {
        showBtn.props.onPress();
      });
      expect(treeA.root.findByType(TextInput).props.secureTextEntry).toBe(false);

      const hideBtn = treeA.root.findAll(
        n => n.props.accessibilityRole === 'button' && n.props.accessibilityLabel === '숨기기',
      )[0];
      expect(hideBtn).toBeDefined();
      await Renderer.act(async () => {
        hideBtn.props.onPress();
      });
      expect(treeA.root.findByType(TextInput).props.secureTextEntry).toBe(true);

      // Same passport entered in two separate checkout cards produces distinct salted SHA-256 digests
      await Renderer.act(async () => {
        inputA.props.onChangeText('M12345678');
        inputB.props.onChangeText('M12345678');
      });
      const digestA = statesA[statesA.length - 1]?.declaration?.passportDigest;
      const digestB = statesB[statesB.length - 1]?.declaration?.passportDigest;
      expect(digestA).toMatch(/^0x[0-9a-f]{64}$/);
      expect(digestB).toMatch(/^0x[0-9a-f]{64}$/);
      expect(digestA).not.toBe(digestB);
    } finally {
      await Renderer.act(async () => {
        treeA?.unmount();
        treeB?.unmount();
      });
    }
  });

  test('removes hardcoded nu54-taxfree-v3 salt and enforces Android API 34+ accessibilityDataSensitive in MainActivity.kt', () => {
    const cardSrc = readFileSync(resolve(appRoot, 'src/merchant/TaxFreeCheckoutCard.tsx'), 'utf8');
    const mainActivitySrc = readFileSync(
      resolve(appRoot, 'android/app/src/main/java/com/nu54renter/MainActivity.kt'),
      'utf8',
    );
    expect(cardSrc).not.toContain('nu54-taxfree-v3');
    expect(cardSrc).not.toContain('as any');
    expect(mainActivitySrc).toContain('UPSIDE_DOWN_CAKE');
    expect(mainActivitySrc).toContain('ACCESSIBILITY_DATA_SENSITIVE_YES');
  });
});
