import { PermissionsAndroid, Platform } from 'react-native';

export type KioskBlePurpose = 'nearby' | 'scanBoards';

/**
 * Requests Android runtime permissions required for kiosk BLE operations.
 * Android API >= 31 requires BLUETOOTH_* permissions; API < 31 requires ACCESS_FINE_LOCATION.
 */
export async function requestKioskBlePermissions(
  purpose: KioskBlePurpose,
): Promise<boolean> {
  if (Platform.OS !== 'android') {
    return true;
  }
  const required =
    Number(Platform.Version) >= 31
      ? purpose === 'nearby'
        ? [
            PermissionsAndroid.PERMISSIONS.BLUETOOTH_ADVERTISE,
            PermissionsAndroid.PERMISSIONS.BLUETOOTH_CONNECT,
          ]
        : [
            PermissionsAndroid.PERMISSIONS.BLUETOOTH_SCAN,
            PermissionsAndroid.PERMISSIONS.BLUETOOTH_CONNECT,
          ]
      : [PermissionsAndroid.PERMISSIONS.ACCESS_FINE_LOCATION];
  const grants = await PermissionsAndroid.requestMultiple(required);
  return required.every(
    permission => grants[permission] === PermissionsAndroid.RESULTS.GRANTED,
  );
}
