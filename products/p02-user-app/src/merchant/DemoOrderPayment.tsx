import React, {useEffect, useState} from 'react';
import {StyleSheet, Text, View} from 'react-native';
import {bytesToHex, fromBase64, type CommerceOrder, type PaymentToken} from '@nu54/protocol';
import Http from '../specs/NativeCommerceHttp.ts';
import OwnerWallet from '../specs/NativeOwnerWallet.ts';
import Ble from '../specs/NativeRenterBle.ts';
import {KitButton} from '../ui/kit.tsx';
import {color, radius, type} from '../ui/theme.ts';
import {boardFailure} from '../wallet/boardReturn.ts';
import {httpsEvmRpc} from '../wallet/evmTransfer.ts';
import {serverFor} from '../wallet/networks.ts';
import {OwnerSession} from '../wallet/ownerSession.ts';
import {decodeWalletStorage, type WalletStorage} from '../wallet/profile.ts';
import {demoGasKey, demoStorePayee, gasAccount, payDemoOrder} from './demoPayment.ts';
import {scan} from './pickupBoard.ts';
import type {StoreAccess} from './storeAccess.ts';

// DEMO ONLY: shown on store pages of a build bound to opsd --dev (StoreAccess.devMode), in place of the order review.

type Transfer = Parameters<Parameters<typeof payDemoOrder>[0]['sign']>[0];
const pinNote = '보드에서 SW1을 짧게 누르고 보드 버튼으로 PIN을 입력하세요. 거절하려면 SW2를 누르세요.';

/** The board of this phone's account signs the transfer; another board near the phone is passed by. */
async function signOnBoard(local: WalletStorage, transfer: Transfer, token: PaymentToken, onBoard: () => void) {
  if (!local.enrollment || !OwnerWallet) throw new Error('BOARD_NOT_REGISTERED');
  for (const handle of await scan()) {
    const session = new OwnerSession(Ble, OwnerWallet, local.enrollment, !!local.spendingBoard);
    try {
      let generation: bigint;
      try {
        await session.connect(handle);
        generation = (await session.status()).generation;
        if ((await session.spendingStatus(generation)).account !== transfer.payer) continue;
      } catch {
        continue;
      }
      return await session.signSend(generation, transfer, onBoard, token.name, token);
    } finally {
      session.close();
    }
  }
  throw new Error('BOARD_NOT_FOUND');
}

function failure(error: unknown, atBoard: boolean) {
  const {message: code = '', hash, detail} = (error ?? {}) as {message?: string; hash?: string; detail?: string};
  if (code === 'GAS_SHORT') return '가스 계정의 KRWC 잔액이 모자라 결제 거래를 보내지 않았습니다. 위 가스 계정 주소로 KRWC를 보낸 뒤 다시 시도하세요. 빠져나간 tKRW는 없습니다.';
  if (code === 'TX_REVERTED') return `결제 거래가 체인에서 실패했습니다(receipt status 0). 빠져나간 tKRW는 없습니다. 거래 ${hash}`;
  if (code === 'TX_PENDING') return `결제 거래를 보냈지만 아직 확정되지 않았습니다. 다시 결제하지 말고 탐색기에서 이 거래를 확인하세요. 거래 ${hash}`;
  if (code === 'BOARD_NOT_FOUND') return '이 휴대전화에 등록된 보드를 찾지 못했습니다. 보드 전원과 블루투스를 확인하세요. 빠져나간 돈은 없습니다.';
  if (atBoard) return `보드가 결제에 서명하지 않았습니다. ${boardFailure(error)} (${code || '이유 없음'})`;
  return `결제 거래를 보내지 못했습니다. 빠져나간 tKRW는 없습니다. (${code || '이유 없음'}${detail ? `: ${detail}` : ''})`;
}

export function DemoOrderPayment({access, order, token, paid}: {access: StoreAccess; order: CommerceOrder; token: PaymentToken; paid: () => void}) {
  const [gas, setGas] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState('');
  const [hash, setHash] = useState<string>();
  useEffect(() => {
    let live = true;
    if (Http) demoGasKey(Http).then(key => { if (live) setGas(gasAccount(key)); }, () => { if (live) setNote('가스 계정을 만들지 못했습니다.'); });
    return () => { live = false; };
  }, []);

  async function pay() {
    if (!Http || !OwnerWallet || !access.account) return;
    const native = OwnerWallet, storage = Http;
    let atBoard = false;
    setBusy(true);
    setNote('');
    try {
      const local = decodeWalletStorage(await native.loadProfile());
      const rpc = httpsEvmRpc(serverFor('stable', local.walletRead, {store: access.policy.rpc}).server, (url, packet) => native.evmRpc(url, packet));
      const txHash = await payDemoOrder({
        rpc, key: await demoGasKey(storage), token: access.policy.asset, payer: access.account, amount: BigInt(order.amount),
        nonce: bytesToHex(fromBase64(await storage.randomBytes(32)), false), now: Math.floor(Date.now() / 1000),
        sign: async transfer => {
          atBoard = true;
          const signature = await signOnBoard(local, transfer, token, () => setNote(pinNote));
          atBoard = false;
          setNote('보드가 서명했습니다. 결제 거래를 보내고 확정을 기다립니다.');
          return signature;
        },
      });
      setHash(txHash);
      setNote('');
      access.devPaid(order.id);
      paid();
    } catch (error) {
      setNote(failure(error, atBoard));
    } finally {
      setBusy(false);
    }
  }

  const done = hash || order.state === 'paid';
  return <View style={styles.box}>
    <Text style={type.label}>데모 결제 · 보드가 서명하고 이 휴대전화가 체인에 보냅니다</Text>
    <Text style={type.small}>가스 계정 주소</Text>
    <Text selectable style={styles.address}>{gas ?? '확인하는 중'}</Text>
    <Text style={type.small}>이 주소로 KRWC(StableNet 가스)를 보내 두면 결제 거래의 가스를 이 계정이 냅니다.</Text>
    <Text style={type.small}>받는 매장 주소</Text>
    <Text selectable style={styles.address}>{demoStorePayee}</Text>
    {done ? <>
      <Text accessibilityRole="header" accessibilityLiveRegion="polite" style={type.section}>결제 완료</Text>
      {!!hash && <><Text style={type.small}>거래 해시</Text><Text selectable style={styles.address}>{hash}</Text></>}
    </> : <KitButton label={busy ? '결제하는 중' : '보드로 결제'} run={() => { void pay(); }} disabled={busy || !gas || !access.account} />}
    {!!note && <Text accessibilityLiveRegion="polite" style={type.body}>{note}</Text>}
  </View>;
}

const styles = StyleSheet.create({
  box: {gap: 8, paddingTop: 8, borderTopWidth: 1, borderTopColor: color.line},
  address: {fontFamily: 'monospace', fontSize: 14, lineHeight: 20, color: color.ink, backgroundColor: color.ground, borderRadius: radius.s, padding: 10},
});
