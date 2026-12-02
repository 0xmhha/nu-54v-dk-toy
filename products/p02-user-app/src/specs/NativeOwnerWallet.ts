import type {CodegenTypes, TurboModule} from 'react-native';
import {TurboModuleRegistry} from 'react-native';

export interface Spec extends TurboModule {
  getNetworkLink(): Promise<string>;
  readonly onNetworkLink: CodegenTypes.EventEmitter<string>;
  setHomeProtection(enabled: boolean): Promise<void>;
  /** True only in a QA build made with the demo wallet switch; release and store builds return false. */
  demoWallet(): Promise<boolean>;
  loadProfile(): Promise<string>;
  saveProfile(value: string): Promise<void>;
  compareAndSaveProfile(expected: string, value: string): Promise<boolean>;
  publicIdentity(): Promise<string>;
  /**
   * The phone's owner certificate (DER, base64), signed by the protected key itself in a fixed form where only the
   * public key varies (ownerCertificate.ts). It signs that form and nothing else.
   */
  ownerCertificate(): Promise<string>;
  signChallenge(record: string): Promise<string>;
  randomBytes(size: number): Promise<string>;
  installationClock(): Promise<string>;
  pickInstallationFile(): Promise<string>;
  pickPsbtFile(): Promise<string>;
  speak(text: string, language: string): Promise<void>;
  /**
   * `caDer` and `boardSPKI` empty: a session with a board the phone does not know yet. The board's certificate is then
   * checked against no CA and no pin; the notices name its key's fingerprint (`peer`) and its certificate (`leaf`),
   * and the app checks both against the board's signed document before it trusts the board. signChallenge refuses
   * such a session.
   */
  startTls(caDer: string, clientChain: ReadonlyArray<string>, boardSPKI: string): Promise<string>;
  feedTls(input: string): Promise<string>;
  sendTls(cleartext: string): Promise<string>;
  stopTls(): Promise<void>;
  evmRpc(endpoint: string, packet: string): Promise<string>;
  readonly onTls: CodegenTypes.EventEmitter<string>;
}

export default TurboModuleRegistry.get<Spec>('OwnerWallet');
