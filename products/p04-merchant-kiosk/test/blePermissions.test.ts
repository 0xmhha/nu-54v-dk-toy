import { PermissionsAndroid, Platform } from 'react-native';
import { requestKioskBlePermissions } from '../src/kiosk/blePermissions.ts';

type RequestMultipleResult = Awaited<
  ReturnType<typeof PermissionsAndroid.requestMultiple>
>;
type PermissionStatus = RequestMultipleResult[keyof RequestMultipleResult];

function makeGrantResult(
  entries: Partial<Record<keyof RequestMultipleResult, PermissionStatus>>,
): RequestMultipleResult {
  return entries as RequestMultipleResult;
}

describe('requestKioskBlePermissions', () => {
  const originalOS = Platform.OS;
  const originalVersion = Platform.Version;

  function setPlatform(os: typeof Platform.OS, version: number | string): void {
    Object.defineProperty(Platform, 'OS', { value: os, configurable: true });
    Object.defineProperty(Platform, 'Version', { value: version, configurable: true });
  }

  afterEach(() => {
    setPlatform(originalOS, originalVersion);
    jest.restoreAllMocks();
  });

  test('Android API 34 requests BLUETOOTH_ADVERTISE and BLUETOOTH_CONNECT for nearby', async () => {
    setPlatform('android', 34);
    const requestMultiple = jest
      .spyOn(PermissionsAndroid, 'requestMultiple')
      .mockResolvedValue(
        makeGrantResult({
          [PermissionsAndroid.PERMISSIONS.BLUETOOTH_ADVERTISE]:
            PermissionsAndroid.RESULTS.GRANTED,
          [PermissionsAndroid.PERMISSIONS.BLUETOOTH_CONNECT]:
            PermissionsAndroid.RESULTS.GRANTED,
        }),
      );

    await expect(requestKioskBlePermissions('nearby')).resolves.toBe(true);
    expect(requestMultiple).toHaveBeenCalledTimes(1);
    expect(requestMultiple).toHaveBeenCalledWith([
      PermissionsAndroid.PERMISSIONS.BLUETOOTH_ADVERTISE,
      PermissionsAndroid.PERMISSIONS.BLUETOOTH_CONNECT,
    ]);
  });

  test('Android API 34 requests BLUETOOTH_SCAN and BLUETOOTH_CONNECT for scanBoards and returns false if denied', async () => {
    setPlatform('android', 34);
    const requestMultiple = jest
      .spyOn(PermissionsAndroid, 'requestMultiple')
      .mockResolvedValue(
        makeGrantResult({
          [PermissionsAndroid.PERMISSIONS.BLUETOOTH_SCAN]:
            PermissionsAndroid.RESULTS.GRANTED,
          [PermissionsAndroid.PERMISSIONS.BLUETOOTH_CONNECT]:
            PermissionsAndroid.RESULTS.DENIED,
        }),
      );

    await expect(requestKioskBlePermissions('scanBoards')).resolves.toBe(false);
    expect(requestMultiple).toHaveBeenCalledTimes(1);
    expect(requestMultiple).toHaveBeenCalledWith([
      PermissionsAndroid.PERMISSIONS.BLUETOOTH_SCAN,
      PermissionsAndroid.PERMISSIONS.BLUETOOTH_CONNECT,
    ]);
  });

  test('Android API 31 uses API 31+ Bluetooth permissions', async () => {
    setPlatform('android', 31);
    const requestMultiple = jest
      .spyOn(PermissionsAndroid, 'requestMultiple')
      .mockResolvedValue(
        makeGrantResult({
          [PermissionsAndroid.PERMISSIONS.BLUETOOTH_SCAN]:
            PermissionsAndroid.RESULTS.GRANTED,
          [PermissionsAndroid.PERMISSIONS.BLUETOOTH_CONNECT]:
            PermissionsAndroid.RESULTS.GRANTED,
        }),
      );

    await expect(requestKioskBlePermissions('scanBoards')).resolves.toBe(true);
    expect(requestMultiple).toHaveBeenCalledWith([
      PermissionsAndroid.PERMISSIONS.BLUETOOTH_SCAN,
      PermissionsAndroid.PERMISSIONS.BLUETOOTH_CONNECT,
    ]);
  });

  test('Android API 30 requests ACCESS_FINE_LOCATION and returns true when granted', async () => {
    setPlatform('android', 30);
    const requestMultiple = jest
      .spyOn(PermissionsAndroid, 'requestMultiple')
      .mockResolvedValue(
        makeGrantResult({
          [PermissionsAndroid.PERMISSIONS.ACCESS_FINE_LOCATION]:
            PermissionsAndroid.RESULTS.GRANTED,
        }),
      );

    await expect(requestKioskBlePermissions('nearby')).resolves.toBe(true);
    await expect(requestKioskBlePermissions('scanBoards')).resolves.toBe(true);
    expect(requestMultiple).toHaveBeenCalledTimes(2);
    expect(requestMultiple).toHaveBeenNthCalledWith(1, [
      PermissionsAndroid.PERMISSIONS.ACCESS_FINE_LOCATION,
    ]);
    expect(requestMultiple).toHaveBeenNthCalledWith(2, [
      PermissionsAndroid.PERMISSIONS.ACCESS_FINE_LOCATION,
    ]);
  });

  test('Android API 30 returns false when ACCESS_FINE_LOCATION is denied', async () => {
    setPlatform('android', '30');
    const requestMultiple = jest
      .spyOn(PermissionsAndroid, 'requestMultiple')
      .mockResolvedValue(
        makeGrantResult({
          [PermissionsAndroid.PERMISSIONS.ACCESS_FINE_LOCATION]:
            PermissionsAndroid.RESULTS.DENIED,
        }),
      );

    await expect(requestKioskBlePermissions('nearby')).resolves.toBe(false);
    await expect(requestKioskBlePermissions('scanBoards')).resolves.toBe(false);
    expect(requestMultiple).toHaveBeenCalledTimes(2);
  });

  test('non-Android platforms return true without calling PermissionsAndroid', async () => {
    setPlatform('ios', '18.0');
    const requestMultiple = jest.spyOn(PermissionsAndroid, 'requestMultiple');

    await expect(requestKioskBlePermissions('nearby')).resolves.toBe(true);
    await expect(requestKioskBlePermissions('scanBoards')).resolves.toBe(true);
    expect(requestMultiple).not.toHaveBeenCalled();
  });
});
