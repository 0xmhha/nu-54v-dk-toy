import type {TurboModule} from 'react-native';
import {TurboModuleRegistry} from 'react-native';

export interface Spec extends TurboModule {
  /**
   * Reads the phone's approximate position once, from the network provider first and GPS second.
   * Resolves with JSON `{"latitude":number,"longitude":number,"accuracyMeters":number,"at":number}`
   * (`at` is epoch milliseconds). Rejects with code PERMISSION_DENIED, UNAVAILABLE or TIMEOUT.
   */
  getCurrentPosition(timeoutMs: number): Promise<string>;
}

export default TurboModuleRegistry.get<Spec>('DeviceLocation');
