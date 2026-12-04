// Where the owner's answer to the location agreement is kept: the same protected profile as the other agreements.
import NativeWallet from '../specs/NativeOwnerWallet.ts';
import {withConsent, type Consent} from '../legal/consent.ts';
import {WalletProfileStore} from '../wallet/walletStorage.ts';

/** False when this build has no protected profile, so no agreement can be kept and no location is read. */
export const locationConsentAvailable = () => !!NativeWallet;

/** The agreements kept on this phone. Rejects when the profile cannot be read. */
export async function loadLocationConsents(): Promise<Consent[]> {
  const head = await new WalletProfileStore(NativeWallet!).load();
  return head.consents ?? [];
}

/** Keeps the answer with the notice's present edition and returns every agreement now kept. */
export async function saveLocationAnswer(agreed: boolean, at: number = Date.now()): Promise<Consent[]> {
  const store = new WalletProfileStore(NativeWallet!);
  const head = await store.load();
  const consents = withConsent(head.consents, 'location', agreed, at);
  await store.save(head, {...head, consents});
  return consents;
}
