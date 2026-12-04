import type {CommercePaymentProfile} from '@nu54/protocol';
import OwnerWallet from '../specs/NativeOwnerWallet.ts';
import {readMerchantRecord} from '../merchant/orderPaymentTrust.ts';
import {serverFor} from '../wallet/networks.ts';
import {readProfiles, walletReadRpc} from '../wallet/readProfiles.ts';
import {decodeWalletStorage} from '../wallet/profile.ts';

/** One day, in seconds: a deposit locked in the order contract must outlast the visit by this much. */
export const escrowVisitMarginSeconds = 86_400;

/**
 * Reads the store's delivery window (seconds) from the merchant record of its order contract.
 * Resolves to undefined when the record cannot be read; the caller then offers on-site payment only.
 */
export async function readEscrowDeliveryWindow(policy: CommercePaymentProfile): Promise<number | undefined> {
  try {
    const wallet = OwnerWallet;
    if (!wallet) return undefined;
    const local = decodeWalletStorage(await wallet.loadProfile());
    const endpoint = serverFor('stable', local.walletRead, {store: policy.rpc}).server;
    const rpc = walletReadRpc(endpoint, (url, packet) => wallet.evmRpc(url, packet));
    const pin = {chain: policy.chain, contract: policy.contract, asset: policy.asset, ...(policy.token ? {token: policy.token} : {})};
    return (await readMerchantRecord(rpc, readProfiles.stable.anchor, pin, policy.merchantId)).deliveryWindow;
  } catch {
    return undefined;
  }
}

/** Whether a booking starting at `startsAtMs` fits inside the delivery window of a deposit paid at `nowMs`. */
export const withinDeliveryWindow = (startsAtMs: number, nowMs: number, deliveryWindow: number) =>
  startsAtMs <= nowMs + (deliveryWindow - escrowVisitMarginSeconds) * 1000;
