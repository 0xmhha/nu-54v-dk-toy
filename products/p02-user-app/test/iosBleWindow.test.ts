import {readFileSync} from 'node:fs';
import {resolve} from 'node:path';
import {boardName, boardNameSuffix, boardWindowOpen} from '../src/wallet/boardEnrollment';

const appRoot = resolve(__dirname, '..');
const iosBleSource = readFileSync(resolve(appRoot, 'ios/NU54Renter/RenterBle.mm'), 'utf8');
const androidBleSource = readFileSync(
  resolve(appRoot, 'android/app/src/main/java/com/nu54renter/ble/RenterBleModule.kt'),
  'utf8',
);

interface ScanPayload {
  address: string;
  name: string;
  rssi: number;
  maker?: string;
}

interface ParsedScanRow {
  address: string;
  name: string;
  window: boolean | undefined;
}

/**
 * Mirrors `RenterBle.mm` (`nu54OwnerMakerHex`) on raw `CBAdvertisementDataManufacturerDataKey`
 * bytes, where CoreBluetooth includes the 2-byte little-endian company identifier at bytes [0..1].
 */
function encodeIosScanJson(
  address: string,
  localName: string | undefined,
  rssi: number,
  manufacturerData: readonly number[] | undefined,
): string {
  const payload: ScanPayload = {
    address,
    name: localName ?? 'NU54',
    rssi,
  };
  if (
    manufacturerData !== undefined &&
    manufacturerData.length === 5 &&
    manufacturerData[0] === 0xff &&
    manufacturerData[1] === 0xff &&
    manufacturerData[2] === 0x4e &&
    manufacturerData[3] === 0x35
  ) {
    payload.maker = [manufacturerData[2], manufacturerData[3], manufacturerData[4]]
      .map(byte => byte.toString(16).padStart(2, '0'))
      .join('');
  }
  return JSON.stringify(payload);
}

/**
 * Mirrors `RenterBleModule.kt` (`scanCallback.onScanResult`), where Android's
 * `getManufacturerSpecificData(0xFFFF)` strips the 2-byte little-endian company id `0xFFFF`.
 */
function encodeAndroidScanJson(
  address: string,
  deviceName: string | undefined,
  rssi: number,
  manufacturerData: readonly number[] | undefined,
): string {
  const payload: ScanPayload = {
    address,
    name: deviceName ?? '',
    rssi,
  };
  if (
    manufacturerData !== undefined &&
    manufacturerData.length >= 2 &&
    manufacturerData[0] === 0xff &&
    manufacturerData[1] === 0xff
  ) {
    const afterCompanyId = manufacturerData.slice(2);
    if (afterCompanyId.length <= 8) {
      payload.maker = afterCompanyId.map(byte => byte.toString(16).padStart(2, '0')).join('');
    }
  }
  return JSON.stringify(payload);
}

/** Mirrors `WalletHome.tsx` BLE `onScan` consumer parsing a native JSON string. */
function parseOwnerScanJson(raw: string): ParsedScanRow | undefined {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return undefined;
  }
  if (typeof parsed !== 'object' || parsed === null) {
    return undefined;
  }
  const candidate = parsed as Record<string, unknown>;
  if (
    typeof candidate.address !== 'string' ||
    candidate.address.length > 64 ||
    typeof candidate.name !== 'string'
  ) {
    return undefined;
  }
  return {
    address: candidate.address,
    name: candidate.name,
    window: boardWindowOpen(candidate.maker),
  };
}

describe('H-05 iOS BLE SW4 advertising window state forwarding', () => {
  describe('native iOS RenterBle.mm and Android RenterBleModule.kt parity', () => {
    it('extracts and validates CBAdvertisementDataManufacturerDataKey in RenterBle.mm', () => {
      const discoverMatch =
        /centralManager:\(CBCentralManager \*\)central didDiscoverPeripheral:\(CBPeripheral \*\)peripheral[\s\S]*?\n\}/.exec(
          iosBleSource,
        );
      expect(discoverMatch).not.toBeNull();
      const discoverBody = discoverMatch![0];

      // Reads manufacturer data from CoreBluetooth advertisementData.
      expect(discoverBody).toContain('CBAdvertisementDataManufacturerDataKey');
      // Preserves existing fields and conditionally attaches "maker".
      expect(discoverBody).toContain('@"address"');
      expect(discoverBody).toContain('@"name"');
      expect(discoverBody).toContain('@"rssi"');
      expect(discoverBody).toContain('@"maker"');
      expect(discoverBody).toContain('emitOnScan:');

      // Validates NSData, exact 5-byte NU54 owner state prefix (0xFFFF LE + 'N' '5' + flags),
      // and emits lowercase hex ("%02x") matching Android.
      expect(iosBleSource).toContain('isKindOfClass:NSData.class');
      expect(iosBleSource).toMatch(/manufacturer\.length\s*!=\s*5/);
      expect(iosBleSource).toMatch(/bytes\[0\]\s*!=\s*0xff/);
      expect(iosBleSource).toMatch(/bytes\[1\]\s*!=\s*0xff/);
      expect(iosBleSource).toMatch(/bytes\[2\]\s*!=\s*0x4e/);
      expect(iosBleSource).toMatch(/bytes\[3\]\s*!=\s*0x35/);
      expect(iosBleSource).toContain('%02x%02x%02x');
    });

    it('matches Android RenterBleModule.kt JSON field contract', () => {
      expect(androidBleSource).toContain('.put("address"');
      expect(androidBleSource).toContain('.put("name"');
      expect(androidBleSource).toContain('.put("rssi"');
      expect(androidBleSource).toContain('getManufacturerSpecificData(0xFFFF)');
      expect(androidBleSource).toContain('json.put("maker"');
      expect(androidBleSource).toContain('"%02x"');
      expect(androidBleSource).toContain('emitOnScan(json.toString())');
    });
  });

  describe('JS scan-result parser parity across iOS and Android payloads', () => {
    const iosUuid = 'E621E1F8-C36C-495A-93FC-0C247A3E6E5F';
    const androidMac = 'AA:BB:CC:DD:EE:FF';

    it('reports SW4 window open (0x01) identically for iOS and Android', () => {
      const advOpen = [0xff, 0xff, 0x4e, 0x35, 0x01];
      const iosJson = encodeIosScanJson(iosUuid, 'NU54 a1b2c3', -52, advOpen);
      const androidJson = encodeAndroidScanJson(androidMac, 'NU54 a1b2c3', -52, advOpen);

      const iosRaw = JSON.parse(iosJson) as ScanPayload;
      const androidRaw = JSON.parse(androidJson) as ScanPayload;
      expect(iosRaw).toEqual({
        address: iosUuid,
        name: 'NU54 a1b2c3',
        rssi: -52,
        maker: '4e3501',
      });
      expect(androidRaw.maker).toBe(iosRaw.maker);

      const iosRow = parseOwnerScanJson(iosJson);
      const androidRow = parseOwnerScanJson(androidJson);
      expect(iosRow).toEqual({address: iosUuid, name: 'NU54 a1b2c3', window: true});
      expect(androidRow).toEqual({address: androidMac, name: 'NU54 a1b2c3', window: true});
      expect(boardNameSuffix(iosRow!.name)).toBe('a1b2c3');
      expect(boardName(iosRow!.name)).toBe('NU54 하드월렛 · a1b2c3');
    });

    it('reports SW4 window closed (0x00) identically for iOS and Android', () => {
      const advClosed = [0xff, 0xff, 0x4e, 0x35, 0x00];
      const iosJson = encodeIosScanJson(iosUuid, 'NU54-HW-Wallet', -68, advClosed);
      const androidJson = encodeAndroidScanJson(androidMac, 'NU54-HW-Wallet', -68, advClosed);

      const iosRaw = JSON.parse(iosJson) as ScanPayload;
      const androidRaw = JSON.parse(androidJson) as ScanPayload;
      expect(iosRaw.maker).toBe('4e3500');
      expect(androidRaw.maker).toBe('4e3500');

      expect(parseOwnerScanJson(iosJson)).toEqual({
        address: iosUuid,
        name: 'NU54-HW-Wallet',
        window: false,
      });
      expect(parseOwnerScanJson(androidJson)).toEqual({
        address: androidMac,
        name: 'NU54-HW-Wallet',
        window: false,
      });
    });

    it('preserves all existing fields and returns undefined window when manufacturer data is missing', () => {
      const iosJson = encodeIosScanJson(iosUuid, undefined, -70, undefined);
      const androidJson = encodeAndroidScanJson(androidMac, 'NU54', -70, undefined);

      const iosRaw = JSON.parse(iosJson) as ScanPayload;
      const androidRaw = JSON.parse(androidJson) as ScanPayload;
      expect(iosRaw).toEqual({address: iosUuid, name: 'NU54', rssi: -70});
      expect('maker' in iosRaw).toBe(false);
      expect('maker' in androidRaw).toBe(false);

      expect(parseOwnerScanJson(iosJson)).toEqual({
        address: iosUuid,
        name: 'NU54',
        window: undefined,
      });
      expect(parseOwnerScanJson(androidJson)).toEqual({
        address: androidMac,
        name: 'NU54',
        window: undefined,
      });
    });

    it('matches bit 0 semantics across every possible 8-bit flags value (0x00..0xff)', () => {
      for (let flags = 0; flags <= 0xff; flags += 1) {
        const rawBytes = [0xff, 0xff, 0x4e, 0x35, flags];
        const expectedOpen = flags % 2 === 1;
        const iosRow = parseOwnerScanJson(encodeIosScanJson(iosUuid, 'NU54', -50, rawBytes));
        const androidRow = parseOwnerScanJson(
          encodeAndroidScanJson(androidMac, 'NU54', -50, rawBytes),
        );
        expect(iosRow?.window).toBe(expectedOpen);
        expect(androidRow?.window).toBe(expectedOpen);
      }
    });

    it.each([
      ['wrong company id (Apple 0x004C)', [0x4c, 0x00, 0x4e, 0x35, 0x01]],
      ['wrong company id LSB', [0xfe, 0xff, 0x4e, 0x35, 0x01]],
      ['wrong company id MSB', [0xff, 0xfe, 0x4e, 0x35, 0x01]],
      ['wrong magic first byte', [0xff, 0xff, 0x4d, 0x35, 0x01]],
      ['wrong magic second byte', [0xff, 0xff, 0x4e, 0x34, 0x01]],
      ['lowercase magic n instead of N', [0xff, 0xff, 0x6e, 0x35, 0x01]],
      ['empty manufacturer payload', []],
      ['company id only (2 bytes)', [0xff, 0xff]],
      ['truncated before flags (4 bytes)', [0xff, 0xff, 0x4e, 0x35]],
      ['oversized payload (6 bytes)', [0xff, 0xff, 0x4e, 0x35, 0x01, 0x00]],
      ['oversized payload (11 bytes)', [0xff, 0xff, 0x4e, 0x35, 0x01, 0, 0, 0, 0, 0, 0]],
    ])('ignores non-matching manufacturer data (%s) on both iOS and Android', (_label, bytes) => {
      const iosJson = encodeIosScanJson(iosUuid, 'NU54', -60, bytes);
      const androidJson = encodeAndroidScanJson(androidMac, 'NU54', -60, bytes);

      const iosRaw = JSON.parse(iosJson) as ScanPayload;
      expect(iosRaw).toEqual({address: iosUuid, name: 'NU54', rssi: -60});
      expect('maker' in iosRaw).toBe(false);

      expect(parseOwnerScanJson(iosJson)?.window).toBeUndefined();
      expect(parseOwnerScanJson(androidJson)?.window).toBeUndefined();
    });

    it.each([
      ['undefined', undefined],
      ['null', null],
      ['empty string', ''],
      ['uppercase hex', '4E3501'],
      ['uppercase flags hex', '4e350A'],
      ['non-hex flags', '4e35zz'],
      ['trailing newline', '4e3501\n'],
      ['leading space', ' 4e3501'],
      ['too short', '4e35'],
      ['too long', '4e350100'],
      ['numeric value', 0x4e3501],
      ['boolean value', true],
      ['object value', {flags: 1}],
    ])('boardWindowOpen rejects malformed maker input (%s) without throwing', (_label, input) => {
      expect(boardWindowOpen(input)).toBeUndefined();
    });

    it('rejects malformed scan JSON payloads cleanly', () => {
      expect(parseOwnerScanJson('not-json')).toBeUndefined();
      expect(parseOwnerScanJson('null')).toBeUndefined();
      expect(parseOwnerScanJson(JSON.stringify({name: 'NU54', rssi: -50}))).toBeUndefined();
      expect(
        parseOwnerScanJson(JSON.stringify({address: 'a'.repeat(65), name: 'NU54', rssi: -50})),
      ).toBeUndefined();
      expect(parseOwnerScanJson(JSON.stringify({address: iosUuid, rssi: -50}))).toBeUndefined();
    });
  });
});

describe('HW-04 iOS BLE ATT MTU cap in RenterBle.mm', () => {
  it('computes ATT MTU from CBCharacteristicWriteWithoutResponse clamped to [23, 247]', () => {
    const notifyMatch =
      /peripheral:\(CBPeripheral \*\)p didUpdateNotificationStateForCharacteristic:\(CBCharacteristic \*\)c error:\(NSError \*\)error\s*\{[\s\S]*?\n\}/.exec(
        iosBleSource,
      );
    expect(notifyMatch).not.toBeNull();
    const notifyBody = notifyMatch![0];

    expect(notifyBody).toContain('CBCharacteristicWriteWithoutResponse');
    expect(notifyBody).not.toContain('CBCharacteristicWriteWithResponse');
    expect(notifyBody).toContain('247');
    expect(notifyBody).toContain('23');
    expect(notifyBody).toMatch(/MIN\([\s\S]*maxPayload\s*\+\s*3[\s\S]*247\)/);
  });
});

describe('M-03 iOS BLE hardening in RenterBle.mm', () => {
  it('enables CBCentralManagerScanOptionAllowDuplicatesKey with 250ms throttle unless maker changes', () => {
    expect(iosBleSource).toContain('CBCentralManagerScanOptionAllowDuplicatesKey');
    expect(iosBleSource).toMatch(/CBCentralManagerScanOptionAllowDuplicatesKey\s*:\s*@YES/);
    expect(iosBleSource).toContain('_scanThrottle');
    expect(iosBleSource).toContain('250.0');
    expect(iosBleSource).toContain('makerChanged');
  });

  it('queues GATT writes serially with NSMutableArray and drains on didWriteValueForCharacteristic', () => {
    expect(iosBleSource).toContain('NSMutableArray');
    expect(iosBleSource).toContain('_writeQueue');
    expect(iosBleSource).toContain('_writeInFlight');
    expect(iosBleSource).toContain('pumpWriteQueue');
    expect(iosBleSource).toContain('failQueuedWrites');
  });

  it('supports retrievePeripheralsWithIdentifiers and bounded rotating-RPA rescan fallback in connectOwner', () => {
    expect(iosBleSource).toContain('retrievePeripheralsWithIdentifiers');
    expect(iosBleSource).toContain('_connectRescanning');
    expect(iosBleSource).toContain('finishConnectRescanWithPeripheral');
  });
});
