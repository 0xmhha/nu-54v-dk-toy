import { readFileSync } from 'fs';
import { join } from 'path';
import {
  STAFF_IDLE_MS,
  STAFF_PIN_ITERATIONS,
  STAFF_PIN_LOCKOUT_MS,
  STAFF_PIN_MAX_FAILURES,
  STAFF_PIN_PREFIX,
  STAFF_PIN_SETTING_KEY,
  StaffPinAttemptTracker,
  constantTimeEqual,
  createPinStorage,
  generateTaxSessionSalt,
  hashStaffPin,
  hashStaffPinWithSalt,
  isValidStaffPinFormat,
  isValidStaffPinHash,
  randomCsprngBytes,
  verifyStaffPinHash,
} from '../src/kiosk/staffAuth.ts';
import { loadKiosk, type Provision, type Vault } from '../src/kiosk/config.ts';
import { addressOfPrivateKey, bytesToHex, digest, hexToBytes, signDigest } from '@nu54/protocol';

describe('staffAuth PIN storage, hashing, and lockout', () => {
  test('validates PIN format (numeric >= 6 digits)', () => {
    expect(isValidStaffPinFormat('123456')).toBe(true);
    expect(isValidStaffPinFormat('00000000')).toBe(true);
    expect(isValidStaffPinFormat('12345')).toBe(false);
    expect(isValidStaffPinFormat('12345a')).toBe(false);
    expect(isValidStaffPinFormat('')).toBe(false);
    expect(isValidStaffPinFormat('1'.repeat(17))).toBe(false);
  });

  test('hashes PIN with 10,000 iterated SHA-256 and CSPRNG salt and verifies in constant time', async () => {
    expect(STAFF_PIN_ITERATIONS).toBe(10_000);
    expect(STAFF_IDLE_MS).toBe(60_000);

    let counter = 1;
    const deterministicRandom = async (n: number) => new Uint8Array(n).fill(counter++);
    const h1 = await hashStaffPin('246810', deterministicRandom);
    const h2 = await hashStaffPin('246810', deterministicRandom);

    expect(h1).toMatch(new RegExp(`^${STAFF_PIN_PREFIX}:[0-9a-f]{32}:[0-9a-f]{64}$`));
    expect(isValidStaffPinHash(h1)).toBe(true);
    expect(h1).not.toBe(h2); // Unique random salts
    expect(verifyStaffPinHash('246810', h1)).toBe(true);
    expect(verifyStaffPinHash('246810', h2)).toBe(true);
    expect(verifyStaffPinHash('246811', h1)).toBe(false);
    expect(verifyStaffPinHash('12345', h1)).toBe(false);
    expect(verifyStaffPinHash('246810', 'invalid-format')).toBe(false);
    expect(verifyStaffPinHash('246810', `${STAFF_PIN_PREFIX}:zz:${'0'.repeat(64)}`)).toBe(false);
  });

  test('hashStaffPinWithSalt rejects invalid PIN or salt and constantTimeEqual handles mismatched lengths', () => {
    expect(() => hashStaffPinWithSalt('123', 'a'.repeat(32))).toThrow('STAFF_PIN_FORMAT');
    expect(() => hashStaffPinWithSalt('123456', 'bad-salt')).toThrow('STAFF_PIN_SALT');
    expect(constantTimeEqual(new Uint8Array([1, 2, 3]), new Uint8Array([1, 2, 3]))).toBe(true);
    expect(constantTimeEqual(new Uint8Array([1, 2, 3]), new Uint8Array([1, 2, 4]))).toBe(false);
    expect(constantTimeEqual(new Uint8Array([1, 2]), new Uint8Array([1, 2, 3]))).toBe(false);
  });

  test('enforces 5-failure 30s lockout and resets on expiry or success', () => {
    let nowMs = 1_000_000;
    const tracker = new StaffPinAttemptTracker(STAFF_PIN_MAX_FAILURES, STAFF_PIN_LOCKOUT_MS, () => nowMs);

    expect(tracker.isLocked()).toBe(false);
    for (let i = 1; i < 5; i++) {
      const res = tracker.recordFailure();
      expect(res.locked).toBe(false);
      expect(res.failures).toBe(i);
      expect(tracker.isLocked()).toBe(false);
    }

    const fifth = tracker.recordFailure();
    expect(fifth.locked).toBe(true);
    expect(fifth.remainingMs).toBe(30_000);
    expect(tracker.isLocked()).toBe(true);

    nowMs += 29_999;
    expect(tracker.isLocked()).toBe(true);
    expect(tracker.remainingLockoutMs()).toBe(1);

    nowMs += 1;
    expect(tracker.isLocked()).toBe(false);
    expect(tracker.failureCount()).toBe(0);

    tracker.recordFailure();
    expect(tracker.failureCount()).toBe(1);
    tracker.recordSuccess();
    expect(tracker.failureCount()).toBe(0);
    expect(tracker.isLocked()).toBe(false);
  });

  test('createPinStorage prefers KioskVault, falls back to Http journal only when Vault is null, and fails closed when both are missing', async () => {
    const vaultMap = new Map<string, string>();
    const httpMap = new Map<string, string>();
    const vault = {
      getSetting: async (k: string) => vaultMap.get(k) ?? null,
      putSetting: async (k: string, v: string) => {
        vaultMap.set(k, v);
      },
      randomBytes: async (n: number) => Buffer.from(new Uint8Array(n).fill(7)).toString('base64'),
    };
    const http = {
      loadJournal: async (k: string) => httpMap.get(k) ?? '',
      saveJournal: async (k: string, v: string) => {
        httpMap.set(k, v);
      },
      randomBytes: async (n: number) => Buffer.from(new Uint8Array(n).fill(9)).toString('base64'),
    };

    const s1 = createPinStorage(vault, http);
    const hash = await hashStaffPin('654321', s1.randomBytes);
    await s1.putPinHash(hash);
    expect(vaultMap.get(STAFF_PIN_SETTING_KEY)).toBe(hash);
    expect(httpMap.size).toBe(0);
    expect(await s1.getPinHash()).toBe(hash);

    const s2 = createPinStorage(null, http);
    await s2.putPinHash(hash);
    expect(await s2.getPinHash()).toBe(hash);

    expect(() => createPinStorage(null, null)).toThrow('PIN_STORAGE_UNAVAILABLE');
  });

  test('CSPRNG helper prefers Vault/Http native SecureRandom and never returns empty or predictable fallback', async () => {
    const salt1 = await generateTaxSessionSalt({
      vault: { randomBytes: async () => '' },
      http: { randomBytes: async () => Buffer.from(new Uint8Array(16).fill(0xab)).toString('base64') },
    });
    expect(salt1).toBe('ab'.repeat(16));

    const bytes = await randomCsprngBytes(16, { vault: null, http: null });
    expect(bytes).toHaveLength(16);
    const salt2 = await generateTaxSessionSalt({ vault: null, http: null });
    expect(salt2).toMatch(/^[0-9a-f]{32}$/);
  });

  test('Provision supports optional staffPinHash and rejects malformed staffPinHash', async () => {
    const KEY_OP = hexToBytes('0x59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d');
    const KEY_MERCHANT = '0x5de4111afa1a4b94908f83103eb1f1706367c2e68ca870fc3fb9a804cdab365a';
    const domain = { chainId: 8283, verifyingContract: '0x' + 'c0'.repeat(20) };
    const att = {
      merchant: addressOfPrivateKey(hexToBytes(KEY_MERCHANT)),
      payout: '0x' + 'b1'.repeat(20),
      name: 'NU54 Cafe',
      validFrom: '1790000000',
      validUntil: '1790086400',
    };
    const operatorSignature = bytesToHex(signDigest(digest(domain, 'MerchantAttestation', att), KEY_OP));
    const pinHash = await hashStaffPin('987654');

    const makeVault = (prov: Provision) => {
      const files = new Map<string, string>([['provision.json', JSON.stringify(prov)]]);
      const keys = new Map<string, string>();
      const settings = new Map<string, string>();
      const vault: Vault = {
        wrapKey: async (a, b) => {
          keys.set(a, b);
        },
        unwrapKey: async (a) => keys.get(a) ?? null,
        putSetting: async (k, v) => {
          settings.set(k, v);
        },
        getSetting: async (k) => settings.get(k) ?? null,
        takeFile: async (k) => {
          const v = files.get(k) ?? null;
          files.delete(k);
          return v;
        },
      };
      return { vault, settings };
    };

    const validProv: Provision = {
      config: {
        rpc: 'https://rpc.example',
        chainId: 8283,
        settlement: ('0x' + 'c0'.repeat(20)) as `0x${string}`,
        token: ('0x' + 'd1'.repeat(20)) as `0x${string}`,
        tokenSymbol: 'tKRW',
        tokenDecimals: 2,
        fromBlock: '1',
        minGasBalanceWei: '1000',
        attestation: { ...att, operatorSignature },
      },
      keys: { gas: KEY_MERCHANT, merchant: KEY_MERCHANT },
      staffPinHash: pinHash,
    };

    const { vault, settings } = makeVault(validProv);
    const loaded = await loadKiosk(vault);
    expect(loaded).not.toBeNull();
    expect(settings.get(STAFF_PIN_SETTING_KEY)).toBe(pinHash);

    const badProv: Provision = { ...validProv, staffPinHash: 'plaintext-123456' };
    const bad = makeVault(badProv);
    await expect(loadKiosk(bad.vault)).rejects.toThrow('provision.json: staffPinHash is invalid');
  });
});

describe('P04-03 / P04-04 Android native security hardening contracts', () => {
  test('KioskVaultModule.kt enforces N2 magic, alias AAD binding, KeyInfo check, and encrypted sensitive settings', () => {
    const kt = readFileSync(
      join(__dirname, '../android/app/src/main/java/com/nu54kiosk/ble/KioskVaultModule.kt'),
      'utf8',
    );
    expect(kt).toContain('updateAAD');
    expect(kt).toContain('"key:" + alias');
    expect(kt).toContain('"setting:" + name');
    expect(kt).toContain('0x4e.toByte()');
    expect(kt).toContain('0x32.toByte()');
    expect(kt).toContain('nu54-kiosk-settings-v1');
    expect(kt).toContain('"staff_pin_hash"');
    expect(kt).toContain('"config"');
    expect(kt).toContain('"orders"');
    expect(kt).toContain('"anchor"');
    expect(kt).toContain('KeyInfo');
  });

  test('build.gradle, proguard-rules.pro, and MainActivity.kt enforce release hardening', () => {
    const gradle = readFileSync(join(__dirname, '../android/app/build.gradle'), 'utf8');
    expect(gradle).toMatch(/def\s+enableProguardInReleaseBuilds\s*=\s*true/);
    expect(gradle).toContain('manifestPlaceholders = [usesCleartextTraffic: "false"]');
    expect(gradle).toContain('manifestPlaceholders.usesCleartextTraffic = "true"');

    const proguard = readFileSync(join(__dirname, '../android/app/proguard-rules.pro'), 'utf8');
    expect(proguard).toContain('-keep class com.nu54kiosk.** { *; }');
    expect(proguard).toContain('TurboModule');
    expect(proguard).toContain('NativeModule');
    expect(proguard).toContain('com.google.zxing.**');

    const mainActivity = readFileSync(
      join(__dirname, '../android/app/src/main/java/com/nu54kiosk/MainActivity.kt'),
      'utf8',
    );
    expect(mainActivity).toContain('WindowManager.LayoutParams.FLAG_SECURE');
  });
});
