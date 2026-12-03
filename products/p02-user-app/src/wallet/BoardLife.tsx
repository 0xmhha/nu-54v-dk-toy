import React, {useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState} from 'react';
import {Image, Platform, StyleSheet, Text, TextInput, View} from 'react-native';
import {secp256k1} from '@noble/curves/secp256k1';
import {
  boardUnit, bytesToHex, concat, dollarToken, fromBase64, hexToBytes, isWon, payerEnrollChallenge, paymentProfile, paymentToken, paysThroughEscrow, stableNetCoin, tokenAmount, type PayerEnrollment, type PaymentToken,
} from '@nu54/protocol';
import Http from '../specs/NativeCommerceHttp.ts';
import ShopQr from '../specs/NativeShopQr.ts';
import type {Spec as NativeWallet} from '../specs/NativeOwnerWallet.ts';
import {customerClient, walletId} from '../merchant/customerClient.ts';
import {accountOpenOrders, configuredEntrance} from '../merchant/customerEntrance.ts';
import {orderPaymentPin} from '../merchant/orderPaymentTrust.ts';
import {orderRecords} from '../merchant/orderRecords.ts';
import {notHereYet, ordersWithoutRegistration, routeWords} from '../merchant/orderRoute.ts';
import {recentStores} from '../merchant/storeDirectory.ts';
import {AmountLine} from '../merchant/paymentParts.tsx';
import {Card, KitButton, Row} from '../ui/kit.tsx';
import {color, font, inputPlaceholder, radius, type} from '../ui/theme.ts';
import {
  atOtherStore, boardFailure, forgetReturn, newReturn, pendingReset, readResetAnswer, readResetBlock, renewReturn, resetBlocked, resetLifetime, resetRequestText, resetUnknown,
  returnRecord, returnStale, serverFailure, settleReturn, submitReturn, verifyReturn, type PendingReset, type ResetBlock, type ReturnRecord,
} from './boardReturn.ts';
import {forgetSend, type SendRecord} from './boardSend.ts';
import {claimBoardSessions, closeOwnedBoardSessions, walletClock, type BoardSessionOwner} from './boardClock.ts';
import {BoardClockNotice} from './BoardClockNotice.tsx';
import type {BoardWait} from './boardSteps.ts';
import {boardTurn} from './boardTurn.ts';
import {normalizeEvmAddress, readEvmReceiveBalance} from './evmTransfer.ts';
import type {OwnerSession} from './ownerSession.ts';
import {pinIsLocked, type SpendingStatus} from './ownerWire.ts';
import {BoardHardwareMirror} from './BoardHardwareMirror.tsx';
import {createDevSimV2Bridge, getSimV2DevConfig, isSimV2Handle, SIM_V2_DEVICE_HANDLE} from './boardLink.ts';
import {
  ChargeSwapScreen,
  createWalletConnectForwardSigner,
  forwardReceiveAuthorizationDigest,
  type ExternalForwardSigner,
  type ExternalForwardTypedData,
} from './ChargeSwapScreen.tsx';
import {
  ExchangeClient,
  type ExchangeStatusResponse,
  type ForwardQuoteResponse,
} from './exchangeClient.ts';
import {
  DEVICE_MODE,
  encodeModeAttestationBody,
  encodeZeroizeFactoryResetRequest,
  MODE_SUBOP,
  TELEMETRY_SUBOP,
  type DeviceMode,
  type HwTelemetrySnapshot,
  type ModeAttestation,
} from './hwV2Wire.ts';
import {
  formatInitialWipeAuthJson,
  operatorWipeAuthErrorMessage,
  parseOperatorWipeAuthorization,
  type OperatorWipeAuthorizationBundle,
  type RentalWipeAttestationBundle,
  type RentalWipeContext,
} from './rentalWipe.ts';
import type {SimV2BridgeClient} from './simV2Bridge.ts';
import {TripEndReturnScreen} from './TripEndReturnScreen.tsx';

export {
  createWalletConnectForwardSigner,
  parseOperatorWipeAuthorization,
  type ExternalForwardSigner,
  type ExternalForwardTypedData,
  type OperatorWipeAuthorizationBundle,
  type RentalWipeAttestationBundle,
  type RentalWipeContext,
};
import {SendPage} from './SendPage.tsx';
import {AccountsPage} from './BoardAccounts.tsx';
import {testedBoard, withoutBoardAccount, type WalletStorage} from './profile.ts';
import {readProfiles, walletReadRpc} from './readProfiles.ts';
import {networkRows, serverFor} from './networks.ts';
import {registeredStore} from './registeredStore.ts';
import {receiveQr} from './receivePresentation.ts';
import {readToken, sameStore, shownUnits, storeOf, storeToken, tokensOf, unknownAmount, type Store, type ListedToken} from './tokens.ts';

// Setting up, filling, returning and resetting a spending board. WalletHome owns the board link,
// the protected profile and the busy state; these pages only run one step at a time over them.

export type BoardLifeScreen =
  | 'setup'
  | 'return-address'
  | 'deposit'
  | 'send'
  | 'return'
  | 'reset'
  | 'operator-reset'
  | 'pin'
  | 'accounts'
  | 'hw-mirror'
  | 'charge-swap'
  | 'trip-return';
export type BoardLifeProps = {
  screen: BoardLifeScreen; stored: WalletStorage; native: NativeWallet | null | undefined; hasEnrollment: boolean; registered?: boolean; spending?: SpendingStatus;
  found: {address: string; name: string}[]; busy: boolean;
  scan: () => void; go: (screen: BoardLifeScreen | 'owner' | 'board' | 'networks') => void; orders: () => void;
  /** One exclusive step; its message replaces the last one. */
  work: (run: () => Promise<void>, failure: (error: unknown) => string) => void;
  say: (message: string) => void;
  withBoard: <T>(handle: string, run: (session: OwnerSession) => Promise<T>) => Promise<T>;
  /** The board sessions the page on screen started and has to close when it is left; BoardLife sets it. */
  sessions?: BoardSessionOwner;
  wait: (wait?: BoardWait) => void;
  commit: (change: (head: WalletStorage) => WalletStorage) => Promise<unknown>;
  copy: (text: string) => void;
  /** The last time the board account proved itself over a connection, and how to note it. */
  seenBoard?: {account: string; generation: number; at: number};
  seen: (account: string, generation: number, limits?: SpendingStatus) => void;
  /** The board's status read again after a change, for 내 보드; it says nothing about the account's proof. */
  statusRead?: (limits: SpendingStatus) => void;
  /** Shown instead of anything read from a server, a chain or the phone's records (design review only). */
  fixture?: {balance?: Balance; open?: number; record?: ReturnRecord; request?: PendingReset; send?: SendRecord; others?: OtherAsset[]};
  /** The store of this phone's registration; these pages read it themselves unless it is given (design review).
   * Without one nobody knows which token the board signs. */
  store?: Store;
  /** Whether the registration was read; set by BoardLife for its pages. */
  storeRead?: 'loading' | 'done'; readStore?: () => void;
  /**
   * No store registered this phone, in a build that orders from store pages: nothing relays a return or a transfer
   * of the board account's money (orderRoute.ts notHereYet). Set by BoardLife for its pages.
   */
  unrelayed?: boolean;
  /** Tokens the operator lists for StableNet. */
  listed?: ListedToken[];
  /** Tokens the operator lists for Ethereum Sepolia (seed chain 2); its row of the same signed list. */
  listedSepolia?: ListedToken[];
  /** Optional exchange backend base URL override (defaults to local opsd :8090 / 10.0.2.2:8090). */
  exchangeBaseUrl?: string;
  /** Optional injected ExchangeClient (for testing or custom transport). */
  exchangeClient?: ExchangeClient;
  /** Optional injected external Sepolia wallet signer (WalletConnect eth_signTypedData_v4 or test DI signer). */
  externalForwardSigner?: ExternalForwardSigner;
  /** Optional injected EIP-3009 forward authorization signer (verified via ecrecover against quote.quote.payer). */
  signForwardAuthorization?: (quote: ForwardQuoteResponse) => Promise<string>;
  /** Called when forward USDC -> KRWC charge completes. */
  onChargeCompleted?: (status: ExchangeStatusResponse) => void;
  /** Navigates to Korea Trip Memories Recap screen after Trip-End return / wipe. */
  onOpenRecap?: () => void;
  /** Optional V2 hardware simulator bridge client for live 0x8c telemetry mirror. */
  simBridge?: SimV2BridgeClient;
  /** Active rental assignment metadata & optional operator-issued wipe authorization for 98B 0x8d zeroization handoff. */
  rentalContext?: RentalWipeContext;
  /** Optional UI language override (defaults to 'ko'). */
  language?: 'ko' | 'en';
};

const pinNote = 'SW1을 짧게 누른 뒤 보드 버튼으로 PIN을 입력하세요. 거절하려면 SW2를 누르세요.';
/** A board with a locked PIN takes the return on SW1 alone (ownerWire.ts pinLocked). */
const lockedReturnNote = 'PIN이 잠긴 보드입니다. PIN 없이 SW1을 짧게 누르면 반납을 승인합니다. 거절하려면 SW2를 누르세요.';
const pinChangeNote = 'SW1을 짧게 누른 뒤 보드 버튼으로 지금 PIN, 새 PIN, 새 PIN을 한 번 더 차례로 입력하세요.';
const lockedText = 'PIN을 10번 틀려 보드의 PIN이 잠겼습니다. 결제, 보내기, PIN 바꾸기, 앱에서 초기화는 할 수 없습니다. 남은 돈을 반납받을 주소로 보내는 반납만 PIN 없이 SW1로 할 수 있습니다.';
const lockedReset = ['보드의 SW2와 SW3을 함께 5초 동안 누릅니다. PIN은 묻지 않습니다.', 'LED가 아주 빠르게 깜박이면 10초 안에 SW1을 길게 누릅니다.', 'LED가 1.5초씩 두 번 켜지면 끝난 것입니다.'];
const locked = (props: BoardLifeProps) => pinIsLocked(props.spending?.pinWait ?? 0);
const now = () => Math.floor(Date.now() / 1000);
const short = (value: string) => value.slice(0, 8) + '…' + value.slice(-6);
const onlyEscrow = (raw: string) => {
  const policy = paymentProfile(raw);
  if (!policy || !paysThroughEscrow(policy)) throw new Error('NO_CREDENTIAL');
  return policy;
};

/** The store credential of this phone, when there is one for an escrow store. */
export async function credential() {
  const raw = Http ? await Http.loadProfile('customer') : '';
  if (!raw) throw new Error('NO_CREDENTIAL');
  return {client: customerClient(raw), policy: onlyEscrow(raw)};
}
const noCredential = '먼저 매장 주문 등록이 필요합니다. 결제 탭에서 매장 담당자가 준 등록서를 입력하세요.';
const explain = (error: unknown, other: (error: unknown) => string) =>
  routeWords(error instanceof Error && error.message === 'NO_CREDENTIAL' ? noCredential : error instanceof Error && tokenFailures[error.message] || other(error));

/**
 * The order contract of a build that orders without a registration: its token is the one a board of this build
 * signs and holds, and its read server the one to ask. Undefined in a build of the earlier route, where a store's
 * registration says both.
 */
const buildPayment = () => ordersWithoutRegistration() ? orderPaymentPin() : undefined;
const buildStore = (): Store | undefined => {
  const pin = buildPayment();
  return pin && {asset: pin.asset.toLowerCase(), token: paymentToken(pin)};
};

// What the board account holds, loses or gets back: whole won, cut off. What is returned is the exact balance.
const storeText = (units: bigint, store?: Store) => store ? tokenAmount(shownUnits(units, store.token, 'balance'), store.token) : unknownAmount.ko;
const assetText = (units: bigint, asset: string, store?: Store) => store?.asset === asset.toLowerCase() ? storeText(units, store) : unknownAmount.ko;
/** There is money, and the screen shows none of it: less than one won. Buttons follow the exact amount, so the page says why. */
const underOneWon = (units: bigint, store?: Store) => !!store && units > 0n && shownUnits(units, store.token, 'balance') === 0n;

/** The token a transfer of this phone was made for. A registration with another store cannot name it. */
export async function signingToken(asset: string): Promise<PaymentToken> {
  const {policy} = await credential();
  if (policy.asset.toLowerCase() !== asset.toLowerCase()) throw new Error('OTHER_STORE');
  return paymentToken(policy);
}
/** Before the board is asked: what it signs must be what this screen shows. */
export async function shownToken(asset: string, shown?: Store): Promise<PaymentToken> {
  const token = await signingToken(asset);
  if (!sameStore(shown, {asset: asset.toLowerCase(), token})) throw new Error('TOKEN_CHANGED');
  return token;
}
export const tokenFailures: Record<string, string> = {
  OTHER_STORE: '다른 매장에 등록되어 있어 이 거래를 이어서 할 수 없습니다. 이 거래를 만든 매장의 등록서가 필요합니다.',
  SENT_AT_OTHER_STORE: '이 거래는 다른 매장을 통해 보냈습니다. 돈이 이미 나갔을 수 있습니다. 그 매장에 다시 등록해 결과를 확인하고, 다시 보내지 마세요.',
  RETURN_SIGNATURE: '이 거래의 서명이 매장 등록의 토큰과 맞지 않아 보내지 않았습니다. 이 거래를 만든 매장의 등록서가 필요합니다.',
  SEND_SIGNATURE: '이 거래의 서명이 매장 등록의 토큰과 맞지 않아 보내지 않았습니다. 이 거래를 만든 매장의 등록서가 필요합니다.',
  TOKEN_CHANGED: '화면의 토큰과 매장 등록의 토큰이 다르거나 확인되지 않았습니다. 이 화면을 닫고 다시 여세요. 빠져나간 돈은 없습니다.',
};

/** Finalized and newest balance of one token (the store's unless named), or undefined when either cannot be read. */
type Balance = {units: bigint; latest: bigint; text: string; /** There is also less than the board can count, which it cannot send. */ dust?: boolean};
async function tokenBalance(props: Pick<BoardLifeProps, 'stored' | 'native' | 'store'>, token?: string): Promise<Balance | undefined> {
  const {verified, walletRead} = props.stored, native = props.native;
  if (!verified || !native) return undefined;
  try {
    const pin = buildPayment();
    const policy = token && walletRead?.endpoints.stable ? undefined
      : await credential().then(value => value.policy, error => { if (token || pin) return undefined; throw error; });
    const asset = token ?? (policy ?? pin)!.asset;
    const rpc = walletReadRpc(serverFor('stable', walletRead, {store: policy?.rpc ?? pin?.rpc}).server, (url, packet) => native.evmRpc(url, packet));
    const read = async (tag: 'finalized' | 'latest') => BigInt((await readEvmReceiveBalance(rpc, '8283', readProfiles.stable.anchor,
      verified.address, asset, false, tag)).amount);
    const store = policy ? storeOf(policy) : props.store ?? buildStore(), unit = store?.asset === asset.toLowerCase() ? boardUnit(store.token) : 1n;
    const held = await read('finalized'), newest = await read('latest');
    const units = held - held % unit;
    return {units, latest: newest - newest % unit, text: assetText(units, asset, store), ...(held % unit || newest % unit ? {dust: true} : {})};
  } catch {
    return undefined;
  }
}
export function useBalance(props: Pick<BoardLifeProps, 'stored' | 'native' | 'fixture' | 'store'>) {
  const [balance, setBalance] = useState<Balance | null | undefined>(props.fixture ? props.fixture.balance ?? null : undefined);
  const latest = useRef(props);
  latest.current = props;
  const read = useCallback(async (token?: string) => {
    if (latest.current.fixture) return latest.current.fixture.balance;
    const value = await tokenBalance(latest.current, token);
    setBalance(value ?? null);
    return value;
  }, []);
  useEffect(() => { read().catch(() => {}); }, [read]);
  return {balance, read};
}

export function Chooser({props, label, run, disabled = false}: {props: BoardLifeProps; label: string; run: (handle: string) => void; disabled?: boolean}) {
  return <View style={styles.group}>
    {props.found.map((item, index) => <KitButton key={item.address} disabled={props.busy || disabled}
      label={`${label}${props.found.length > 1 ? ` · ${item.name || '이름 없는 보드'} ${index + 1}` : ''}`} run={() => run(item.address)} />)}
    <KitButton label={props.found.length ? '내 보드 다시 찾기' : '내 보드 찾기'} run={props.scan} disabled={props.busy || disabled}
      variant={props.found.length ? 'secondary' : 'primary'} />
  </View>;
}

export function Notice({title, body, tone = 'wait', children}: {title?: string; body: string; tone?: 'wait' | 'stop' | 'done'; children?: React.ReactNode}) {
  return <View style={[styles.notice, tone === 'stop' && styles.noticeStop, tone === 'done' && styles.noticeDone]}>
    {!!title && <Text accessibilityRole="header" style={[styles.noticeTitle, tone === 'stop' && styles.stop]}>{title}</Text>}
    <Text style={styles.noticeBody}>{body}</Text>{children}
  </View>;
}

export type SetupStep = {label: string; detail: string; state: 'done' | 'now' | 'later'; optional?: true};
/** The one line of first use. Every step is read from what is stored or reported, so it resumes anywhere. */
/** The step of the earlier route that enrolls the board account at the phone's registered store. */
export const storeEnrollmentStep = '매장 등록';
export function setupSteps(stored: WalletStorage, hasEnrollment: boolean, payer?: PayerEnrollment | null, registered = false,
  withoutRegistration = ordersWithoutRegistration()): SetupStep[] {
  const board = testedBoard(stored);
  const enrolled = !!board && payer?.payer === board.account && payer.generation === String(board.generation) && payer.expiresAt > now();
  const rows: {label: string; detail: string; done: boolean; optional?: true}[] = [
    {label: '보드 연결과 PIN', detail: '보드 버튼으로 이 휴대전화를 승인하고 PIN을 정합니다', done: hasEnrollment && (!!stored.verified || registered)},
    {label: '서명 시험', detail: '보드 계정의 서명을 확인합니다. 버튼은 누르지 않습니다', done: !!board},
    {label: '반납받을 주소', detail: board?.returnAddress ? short(board.returnAddress) : '남은 돈을 돌려받을 원래 지갑 주소를 보드에 저장합니다', done: !!board?.returnAddress},
    // A build that orders without a registration has no such step: a store learns the account from the board's own
    // proof when an order is asked for.
    ...(withoutRegistration ? [] : [{label: storeEnrollmentStep, done: enrolled, optional: true as const,
      detail: payer && board && !enrolled ? '다른 보드 계정이 등록되어 있습니다. 다시 등록하세요' : '결제할 매장에 보드 계정을 등록합니다. 나중에 해도 됩니다'}]),
    {label: '입금', detail: '쓸 만큼만 원래 지갑에서 보냅니다', done: false},
  ];
  const first = rows.findIndex(row => !row.done && !row.optional);
  return rows.map(({label, detail, done, optional}, index) => ({label, detail, state: done ? 'done' : index === first || (optional && !!board) ? 'now' : 'later',
    ...(optional ? {optional} : {})}));
}

export function SetupList({steps}: {steps: SetupStep[]}) {
  return <Card style={styles.steps}>{steps.map((step, index) => <View key={step.label} style={styles.step} accessible
    accessibilityLabel={`${index + 1}. ${step.label}, ${{done: '완료', now: step.optional ? '선택' : '지금 할 일', later: '다음'}[step.state]}. ${step.detail}`}>
    <View style={[styles.number, step.state === 'done' && styles.numberDone, step.state === 'now' && styles.numberNow]}>
      <Text style={[styles.numberText, step.state !== 'later' && styles.numberTextOn]}>{index + 1}</Text></View>
    <View style={styles.words}><Text style={type.label}>{step.label}{step.state === 'done' ? ' · 완료' : step.optional ? ' · 선택' : ''}</Text>
      <Text style={type.small}>{step.detail}</Text></View>
  </View>)}</Card>;
}

/** `undefined` while asking, null when there is none or it cannot be read. */
export function usePayer(active: boolean) {
  const [payer, setPayer] = useState<PayerEnrollment | null>(), [unregistered, setUnregistered] = useState(false);
  const read = useCallback(async () => {
    let missing = false;
    const value = await credential().then(({client}) => client.enrolledPayer())
      .catch(error => { missing = error instanceof Error && error.message === 'NO_CREDENTIAL'; return undefined; });
    setUnregistered(missing);
    setPayer(value ?? null);
    return value;
  }, []);
  useEffect(() => { if (active) read().catch(() => {}); }, [active, read]);
  return {payer, read, unregistered};
}

/** Setup progress on 내 보드. */
export function SetupStatus({stored, hasEnrollment, registered, open, live = true}: {stored: WalletStorage; hasEnrollment: boolean; registered?: boolean; open: () => void; live?: boolean}) {
  const {payer} = usePayer(live && !!testedBoard(stored) && !ordersWithoutRegistration());
  return <View style={styles.group}><Text accessibilityRole="header" style={type.section}>보드 설정</Text>
    <SetupList steps={setupSteps(stored, hasEnrollment, payer, registered)} />
    <KitButton label="설정 열기" run={open} variant="secondary" /></View>;
}

function SetupPage(props: BoardLifeProps) {
  const {stored, work, withBoard, commit, say} = props;
  // Only the earlier route enrolls a board at a store, so only it asks the store which board is enrolled.
  const enrolls = !ordersWithoutRegistration();
  const {payer, read, unregistered} = usePayer(!props.fixture && enrolls);
  const steps = setupSteps(stored, props.hasEnrollment, payer, props.registered);
  const board = testedBoard(stored), verified = stored.verified;
  const test = (handle: string) => work(async () => {
    await withBoard(handle, async session => {
      const status = await session.status(), own = await session.identity();
      if (status.state === 'released' || status.state === 'new') throw new Error('BOARD_NOT_REGISTERED');
      if (status.state !== 'active' || status.owner !== own.fingerprint || status.generation > BigInt(Number.MAX_SAFE_INTEGER)) throw new Error('PAYMENT_BOARD_BINDING');
      const account = await session.spendingAccount(status);
      const generation = Number(status.generation);
      // Same registration, another account: not the board this phone knows. Another registration was cleared on connecting.
      if (verified && verified.generation === generation && verified.address !== account) throw new Error('ACCOUNT_CHANGED');
      const limits = await session.spendingStatus(status.generation);
      await commit(head => ({...(head.verified && head.verified.generation !== generation ? withoutBoardAccount(head) : head),
        verified: {boardFingerprint: status.device, address: account, generation, network: '8283'},
        spendingBoard: {device: status.device, account, generation, testedAt: now(), ...(limits.returnAddress ? {returnAddress: limits.returnAddress} : {})}}));
      props.seen(account, generation, limits);
    });
    say('보드 서명을 확인했습니다. 이제 입금 주소를 볼 수 있습니다.');
  }, boardFailure);
  const enroll = (handle: string) => work(async () => {
    const {client} = await credential();
    const key = await walletId();
    const generation = BigInt(board!.generation);
    const {signature} = await withBoard(handle, async session => {
      const status = await session.maintenanceStatus();
      if (status.generation !== generation) throw new Error('PAYMENT_BOARD_BINDING');
      return session.proveAccount(board!.account, payerEnrollChallenge({tenantRef: client.profile.tenantRef, branchRef: client.profile.branchRef,
        subjectRef: client.profile.subjectRef, payer: board!.account, generation, idempotencyKey: key}));
    }).catch(error => { throw new Error(boardFailure(error)); });
    await client.enrollPayer(board!.account, generation, signature, key).catch(async error => {
      // A lost reply is settled by what the server reports, not by asking the board again.
      const held = await read();
      if (held?.payer !== board!.account || held.generation !== String(board!.generation)) throw new Error(serverFailure(error));
    });
    await read();
    say('이 매장에 보드 계정을 등록했습니다.');
  }, error => error instanceof Error && /[가-힣]/.test(error.message) ? error.message : explain(error, serverFailure));
  const step = steps.find(item => item.state === 'now' && !item.optional)?.label;
  return <>
    <SetupList steps={steps} />
    {step === '보드 연결과 PIN' && !props.hasEnrollment && <KitButton label="보드 연결하기" run={() => props.go('owner')} disabled={props.busy} />}
    {(step === '서명 시험' || (props.hasEnrollment && !board && step === '보드 연결과 PIN')) && <>
      <Text style={type.body}>보드 계정이 정말 이 보드의 것인지 확인합니다. 통과하기 전에는 입금 주소를 보여 주지 않습니다.</Text>
      <Chooser props={props} label="서명 시험 하기" run={test} />
    </>}
    {step === '반납받을 주소' && <KitButton label="반납받을 주소 등록" run={() => props.go('return-address')} disabled={props.busy} />}
    {step === '입금' && <KitButton label="입금 안내 보기" run={() => props.go('deposit')} disabled={props.busy} />}
    {enrolls && board && steps.find(item => item.label === storeEnrollmentStep)?.state !== 'done' && <>
      <Text style={type.section}>매장 등록</Text>
      <Text style={type.body}>이 휴대전화의 주문 등록을 쓰는 매장에 보드 계정을 알립니다. 보드 버튼은 누르지 않습니다.</Text>
      {unregistered && <KitButton label="결제 탭에서 주문 등록하기" run={props.orders} disabled={props.busy} variant="secondary" />}
      <Chooser props={props} label="이 매장에 보드 등록" run={enroll} />
    </>}
  </>;
}

function ReturnAddressPage(props: BoardLifeProps) {
  const board = testedBoard(props.stored);
  const [first, setFirst] = useState(''), [second, setSecond] = useState(''), [checked, setChecked] = useState('');
  if (!board) return <Notice body="먼저 서명 시험을 마치세요." />;
  if (board.returnAddress) return <><Notice title="반납받을 주소가 저장되어 있습니다" body="보드에 한 번만 저장할 수 있습니다. 바꾸려면 보드를 초기화해야 합니다." />
    <Text selectable style={styles.address}>{board.returnAddress}</Text></>;
  const review = () => {
    try {
      const [a, b] = [normalizeEvmAddress(first.trim()), normalizeEvmAddress(second.trim())];
      if (a !== b) { props.say('두 주소가 서로 다릅니다. 다시 확인하세요.'); return; }
      if (a === board.account || /^0x0+$/.test(a)) { props.say('보드 계정이 아닌 원래 지갑 주소를 입력하세요.'); return; }
      props.say('');
      setChecked(a);
    } catch { props.say('주소 형식이 맞지 않습니다. 원래 지갑에서 주소를 다시 복사하세요.'); }
  };
  const store = (handle: string) => props.work(async () => {
    const limits = await props.withBoard(handle, async session => {
      await session.setReturnAddress(BigInt(board.generation), board.account, checked,
        () => props.wait({flow: 'address', step: 'approve', note: pinNote}));
      // 내 보드 shows the status it read last, from before the address: read it again. The address is stored either way.
      return session.spendingStatus(BigInt(board.generation)).catch(() => undefined);
    });
    if (limits) props.statusRead?.(limits);
    await props.commit(head => head.spendingBoard ? {...head, spendingBoard: {...head.spendingBoard, returnAddress: checked}} : head);
    props.say('보드에 반납받을 주소를 저장했습니다.');
  }, boardFailure);
  const field = (label: string, value: string, change: (text: string) => void) => <TextInput accessibilityLabel={label} placeholder={label} placeholderTextColor={inputPlaceholder}
    value={value} onChangeText={text => { change(text); setChecked(''); }} style={styles.input} maxLength={42} autoCapitalize="none" autoCorrect={false} editable={!props.busy} />;
  return <>
    <Text style={type.body}>반납하면 남은 돈이 이 주소로만 갑니다. 원래 지갑의 주소를 두 번 입력하세요. 한 번 저장하면 초기화하기 전에는 바꿀 수 없습니다.</Text>
    {field('원래 지갑 주소', first, setFirst)}
    {field('원래 지갑 주소 다시', second, setSecond)}
    {!checked ? <KitButton label="주소 확인" run={review} disabled={props.busy || !first || !second} /> : <>
      <Notice title="이 주소가 맞나요?" body="원래 지갑 앱의 주소와 한 글자씩 비교하세요."><Text selectable style={styles.address}>{checked}</Text></Notice>
      <Chooser props={props} label="보드에 저장" run={store} />
    </>}
  </>;
}

/** How long the deposit address stays on screen after the board proved itself. */
const seenFor = 600_000;
function DepositPage(props: BoardLifeProps) {
  const board = testedBoard(props.stored);
  const {balance, read} = useBalance(props);
  const [clock, setClock] = useState(Date.now());
  useEffect(() => {
    const timer = setInterval(() => setClock(Date.now()), 5000);
    return () => clearInterval(timer);
  }, []);
  const [networkSeen, setNetworkSeen] = useState(false);
  if (!board) return <Notice title="아직 입금하지 마세요" body="이 등록에서 서명 시험을 통과해야 입금 주소를 보여 줍니다.">
    <KitButton label="설정 이어서 하기" run={() => props.go('setup')} variant="secondary" /></Notice>;
  const age = props.seenBoard && props.seenBoard.account === board.account && props.seenBoard.generation === board.generation
    ? Math.max(clock, props.seenBoard.at) - props.seenBoard.at : Infinity;
  const warning = <Notice tone="stop" body="보드를 버튼으로 초기화했다면 이 휴대전화가 알던 주소로 보내지 마세요. 그 주소의 열쇠는 지워져 돈을 되찾을 수 없습니다." />;
  if (age >= seenFor) return <>
    {warning}
    <Notice title="주소를 숨겼습니다" body="보드를 다시 연결해 확인하세요. 확인한 뒤 10분 동안 주소를 보여 줍니다." />
    <Chooser props={props} label="보드 연결해 확인" run={handle => props.work(async () => {
      await props.withBoard(handle, async session => {
        const status = await session.status();
        if (status.state === 'released' || status.state === 'new' || status.generation !== BigInt(board.generation)) throw new Error('BOARD_WAS_RESET');
        if (await session.spendingAccount(status) !== board.account) throw new Error('ACCOUNT_CHANGED');
        props.seen(board.account, board.generation);
      });
      setClock(Date.now());
    }, boardFailure)} /></>;
  // The same address exists on every EVM network, and what arrives there on another one cannot be moved.
  const label = props.store?.token.label;
  if (props.storeRead === 'loading') return <Text style={type.body}>{routeWords('매장 등록을 확인하고 있습니다.')}</Text>;
  if (props.store?.token.symbol !== dollarToken.symbol && !networkSeen) return <>
    {warning}
    <Notice tone="stop" title="StableNet 테스트넷으로만 보내세요" body={`${label ? `${label}는 StableNet 테스트넷에만 있습니다.` : '매장 등록을 확인하지 못해 이 보드가 쓰는 토큰을 알 수 없습니다. 확인하기 전에는 보내지 않는 것을 권장합니다.'} 다른 네트워크나 다른 토큰으로 보낸 것은 이 보드가 다시 보낼 수 없습니다. 시험용이며 실제 돈이 아닙니다.`} />
    <KitButton label="확인했습니다. 주소 보기" run={() => setNetworkSeen(true)} disabled={props.busy} /></>;
  return <>
    {warning}
    <Text style={type.body}>원래 지갑에서 아래 주소로 {label ? `${label}만` : '매장이 알려 준 토큰만'} 보내세요. 다른 토큰이나 코인은 쓸 수 없습니다. 보통 송금이면 되고, 다른 승인이나 등록은 필요 없습니다. 쓸 만큼만 보내세요. 보드를 잃어버리면 남은 돈을 되찾을 수 없습니다.</Text>
    <Card><Row label="네트워크" value="StableNet 테스트넷" /><Row label="토큰" value={label ?? unknownAmount.ko} /></Card>
    <View style={styles.qr}><Image accessibilityLabel="입금 주소 QR" source={{uri: receiveQr(board.account)}} style={styles.qrImage} /></View>
    <Text selectable style={styles.address}>{board.account}</Text>
    <KitButton label="주소 공유" run={() => props.copy(board.account)} variant="secondary" disabled={props.busy} />
    <Card><Row label="보드 계정 잔액" value={balance === undefined ? '확인하는 중' : balance?.text ?? '확인 안 됨'} />
      {balance === null && <Text style={type.small}>{routeWords('네트워크 주소나 매장 등록이 없어 잔액을 읽지 못했습니다. 보낸 돈은 원래 지갑의 거래 기록에서 확인하세요.')}</Text>}</Card>
    <KitButton label="잔액 다시 확인" run={() => props.work(async () => { await read(); }, () => '잔액을 확인하지 못했습니다.')} disabled={props.busy} variant="secondary" />
    {balance === null && <KitButton label="네트워크 주소 설정" run={() => props.go('networks')} disabled={props.busy} variant="secondary" />}
    {!board.returnAddress && <Notice body="반납받을 주소를 아직 저장하지 않았습니다. 입금하기 전에 저장하는 것을 권장합니다.">
      <KitButton label="반납받을 주소 등록" run={() => props.go('return-address')} variant="secondary" /></Notice>}
  </>;
}

const unfinished = (stored: WalletStorage) => !!(stored.signing || stored.pendingEvm || stored.pendingChain || stored.pendingBip48);

/** What still needs the key of this account, from this phone's records and the store's server. */
async function askResetBlock(verified: Pick<NonNullable<WalletStorage['verified']>, 'address' | 'generation'> | undefined, owner?: BoardSessionOwner): Promise<ResetBlock> {
  if (!Http || !verified) return {orders: 0, returning: false, unreadable: false, server: 'none'};
  // A build that orders from a store page asks the customer entrance, with the board's own account proof, how many
  // orders of the account are unfinished: a store credential, when the phone holds one, knows only the orders of
  // the customer that store issued. The proof opens a connection to the board, so it waits its turn (boardTurn.ts).
  // The board's Bluetooth is loaded only where it is asked: a build of the earlier route never asks here.
  const entrance = ordersWithoutRegistration()
    ? () => boardTurn(() => accountOpenOrders(configuredEntrance(), {open: (expected: string) =>
      (require('../merchant/pickupBoard.ts') as typeof import('../merchant/pickupBoard.ts')).ownerPickupBoard.open(expected, walletClock, owner)}, verified.address))
    : undefined;
  return readResetBlock(Http, orderRecords(Http), {payer: verified.address, generation: String(verified.generation)}, () =>
    credential().then(({client}) => client, error => {
      if (error instanceof Error && error.message === 'NO_CREDENTIAL') return undefined;
      throw error;
    }), undefined, entrance);
}
function useResetBlock(props: BoardLifeProps) {
  const {fixture} = props, address = props.stored.verified?.address, generation = props.stored.verified?.generation;
  const [block, setBlock] = useState<ResetBlock | undefined>(fixture ? {orders: fixture.open ?? 0, returning: false, unreadable: false, server: 'ok'} : undefined);
  // Asked for the account, not for the profile object: the profile is written while the board is being asked (an
  // erase first withholds the deposit address), and a question asked on that would connect to the board again and
  // end the session that waits for SW1 and the PIN.
  const read = useCallback(async () => {
    const value = await askResetBlock(address === undefined || generation === undefined ? undefined : {address, generation}, props.sessions);
    setBlock(value);
    return value;
  }, [address, generation, props.sessions]);
  useEffect(() => { if (!fixture) read().catch(() => {}); }, [fixture, read]);
  return {block, read};
}

// Answers that say nothing was erased. Anything else leaves the result open.
const notErased = ['RESET_BLOCKED', 'RESET_UNKNOWN', 'BOARD_REFUSED', 'BOARD_ORDER_OPEN', 'ORDER_PIN_WAIT', 'ACCOUNT_CHANGED', 'BOARD_PERMIT', 'BOARD_SESSION_SHORT'];
/** Asks for an erase. Until the result is known the deposit address is withheld, since its key may be gone. */
async function erase(props: BoardLifeProps, run: () => Promise<void>) {
  const withhold = (on: boolean) => props.commit(head => {
    if (!head.spendingBoard) return head;
    const board = {...head.spendingBoard};
    if (on) board.withheld = true; else delete board.withheld;
    return {...head, spendingBoard: board};
  });
  const doubted = !!props.stored.spendingBoard?.withheld;
  await withhold(true);
  try {
    await run();
  } catch (error) {
    if (!doubted && error instanceof Error && notErased.includes(error.message)) await withhold(false);
    throw error;
  }
}

/**
 * Clears what the phone kept for the account of a board that was reset, and the stores it opened with it: the board
 * may go to someone else. Orders stay, under their former account.
 */
async function finishReset(props: BoardLifeProps) {
  if (Http) { await forgetReturn(Http); await forgetSend(Http); await pendingReset(Http).save(undefined); await recentStores(Http).forget(); }
  await props.commit(withoutBoardAccount);
  props.go('setup');
  props.say('보드를 초기화했습니다. 다시 쓰려면 운영자 허가를 받은 뒤 처음부터 등록하세요.');
}

const unsettled = '아직 확정되지 않은 입출금이 있습니다. 잠시 뒤 다시 시도하세요.';
const blockedText = '끝나지 않은 주문이나 진행 중인 반납이 있거나, 있는지 확인하지 못했습니다. 주문과 반납을 먼저 확인하세요.';
const resetFailure = (error: unknown) => error instanceof Error && error.message === 'ASSETS_LEFT' ? assetsLeft : error instanceof Error && ['RESET_BLOCKED', 'RESET_UNKNOWN'].includes(error.message) ? blockedText : boardFailure(error);

function OpenOrderNotice({props, orders}: {props: BoardLifeProps; orders: number}) {
  return <Notice tone="stop" title="끝나지 않은 주문이 있습니다" body={`주문 ${orders}건을 먼저 끝내세요. 보드의 키를 지우면 그 주문의 환불금을 받을 수 없습니다.`}>
    <KitButton label="진행 중인 주문 보기" run={props.orders} variant="secondary" /></Notice>;
}

/** What still needs the board key. Drawn instead of the way on; unknown parts need their own confirmation. */
function useResetGate(props: BoardLifeProps) {
  const {block, read} = useResetBlock(props);
  const [accepted, setAccepted] = useState(false);
  const unknown = !!block && resetUnknown(block);
  const open = !!block && !resetBlocked(block) && (!unknown || accepted);
  const gate = !block ? <Text style={type.body}>끝나지 않은 주문과 반납을 확인하고 있습니다.</Text>
    : block.orders > 0 ? <OpenOrderNotice props={props} orders={block.orders} />
    : block.returning ? <Notice tone="stop" title="끝나지 않은 반납이 있습니다" body="반납이 확정되거나 실패할 때까지 초기화할 수 없습니다.">
      <KitButton label="반납 보기" run={() => props.go('return')} variant="secondary" /></Notice>
    // No top-up state exists yet (boardReturn.ts topUpUnfinished); this is said once one does.
    : block.toppingUp ? <Notice tone="stop" title="끝나지 않은 충전이 있습니다" body="충전한 돈이 보드 계정에 들어올 때까지 초기화할 수 없습니다." />
    : unknown && !accepted ? <Notice tone="stop" title="끝나지 않은 주문이 있는지 알 수 없습니다"
      body={`${block.unreadable ? '이 휴대전화의 주문 기록을 읽을 수 없습니다.' : block.boardAway ? '보드가 가까이 없어 매장 서버에 물어보지 못했습니다. 보드를 켜고 가까이 둔 뒤 다시 확인하세요.' : '매장 서버에 확인하지 못했습니다.'} 끝나지 않은 주문이 있으면 그 환불금을 영영 받을 수 없습니다.`}>
      <KitButton label="다시 확인" run={() => { read().catch(() => {}); }} variant="secondary" disabled={props.busy} />
      <KitButton label="환불을 잃을 수 있음을 알고 계속" run={() => setAccepted(true)} variant="secondary" disabled={props.busy} /></Notice>
    : null;
  /** Asked again right before the board is, since an order can appear while the page is open. */
  const verify = async () => {
    if (props.fixture) return;
    const fresh = await read();
    if (resetBlocked(fresh)) throw new Error('RESET_BLOCKED');
    if (resetUnknown(fresh) && !accepted) throw new Error('RESET_UNKNOWN');
  };
  return {open, gate, verify};
}

export type OtherAsset = {key: string; symbol: string; text: string};
/** What the board account holds besides the token it can return. `null` when a balance could not be read. */
async function otherAssets(props: BoardLifeProps, returned?: string): Promise<OtherAsset[] | null> {
  const {stored, native} = props, {verified, walletRead} = stored;
  if (!verified || !native) return [];
  const policy = await credential().then(value => value.policy, () => undefined);
  const row = networkRows(walletRead, {store: policy?.rpc}).find(item => item.key === 'stable')!;
  // Without a return in progress the store's token counts as money the reset page warns of by itself.
  const kept = (returned ?? policy?.asset)?.toLowerCase();
  const tokens = tokensOf(row, verified, walletRead, policy ? [storeToken(policy)] : [], props.listed).filter(token => (token.contract ?? (kept === stableNetCoin.asset ? kept : undefined)) !== kept || kept === undefined);
  const found = await Promise.all(tokens.map(async token => ({token, amount: await readToken(row, token, verified.address, (url, packet) => native.evmRpc(url, packet))})))
    .catch(() => null);
  return found && found.filter(({amount}) => amount.units !== '0').map(({token, amount}) => ({key: token.key, symbol: token.symbol, text: token.won ? amount.text : `${amount.text} ${token.symbol}`}));
}

/** Assets that go with the key when the board is reset. Each one has to be given up by name. */
function useLossGate(props: BoardLifeProps, returned?: string) {
  const {fixture} = props;
  const [others, setOthers] = useState<OtherAsset[] | null | undefined>(fixture ? fixture.others ?? [] : undefined);
  const [given, setGiven] = useState<string[]>([]);
  const latest = useRef(props);
  latest.current = props;
  const read = useCallback(async () => {
    const value = await otherAssets(latest.current, returned);
    setOthers(value);
    return value;
  }, [returned]);
  useEffect(() => { if (!fixture) read().catch(() => setOthers(null)); }, [fixture, read]);
  const unknown = others === null;
  const left = (others ?? []).filter(item => !given.includes(item.text));
  const open = others !== undefined && (unknown ? given.includes('unknown') : !left.length);
  const gate = others === undefined ? <Text style={type.body}>보드 계정의 다른 자산을 확인하고 있습니다.</Text>
    : unknown ? <Notice tone="stop" title="다른 자산이 있는지 확인하지 못했습니다" body="보드 계정에 다른 토큰이나 코인이 있으면 초기화할 때 잃습니다.">
      <KitButton label="다른 자산 다시 확인" run={() => { read().catch(() => {}); }} variant="secondary" disabled={props.busy} />
      {!open && <KitButton label="다른 자산을 잃을 수 있음을 알고 계속" run={() => setGiven(['unknown'])} variant="secondary" disabled={props.busy} />}</Notice>
    : others.length ? <Notice tone="stop" title="보드가 보낼 수 없는 자산이 있습니다" body="초기화하면 되찾을 수 없습니다. 잃어도 되는지 자산마다 확인하세요.">
      {others.map(item => given.includes(item.text) ? <Text key={item.key} style={styles.risk}>{`잃게 될 자산: ${item.text}`}</Text>
        : <KitButton key={item.key} label={`${item.text} · 잃어도 됩니다`} run={() => setGiven([...given, item.text])} variant="secondary" disabled={props.busy} />)}</Notice>
    : null;
  /** Asked again right before the board is: something may have arrived meanwhile. */
  const verify = async () => {
    if (fixture) return;
    const fresh = await read();
    if (fresh ? fresh.some(item => !given.includes(item.text)) : !given.includes('unknown')) throw new Error('ASSETS_LEFT');
  };
  return {open, gate, verify};
}
const assetsLeft = '보드 계정에 남은 다른 자산이 있거나 확인하지 못했습니다. 위 내용을 확인한 뒤 다시 시도하세요.';

function ReturnPage(props: BoardLifeProps) {
  const {stored, work, withBoard, say} = props;
  const {verified} = stored, board = testedBoard(stored);
  const {balance, read} = useBalance(props);
  const {block} = useResetBlock(props);
  const [record, setRecord] = useState<ReturnRecord | null | undefined>(props.fixture ? props.fixture.record ?? null : undefined);
  const keep = useCallback(async (next?: ReturnRecord) => { await returnRecord(Http!).save(next); setRecord(next ?? null); }, []);
  useEffect(() => {
    let live = true;
    if (props.fixture) return;
    if (!Http) { setRecord(null); return; }
    returnRecord(Http).load().then(value => { if (live) setRecord(value ?? null); }).catch(() => { if (live) say('반납 기록을 읽을 수 없습니다. 지원을 요청하세요.'); });
    return () => { live = false; };
  }, [say, props.fixture]);
  const check = useCallback(async () => {
    const {client} = await credential();
    const next = await settleReturn(Http!, client, now);
    setRecord(next ?? null);
    if (!next) say('반납이 실행되지 않은 것을 확인했습니다. 돈은 보드 계정에 그대로 있습니다. 다시 시작할 수 있습니다.');
  }, [say]);
  const loss = useLossGate(props, record?.token);
  const waiting = record?.stage === 'sent' && !props.fixture;
  useEffect(() => {
    if (!waiting) return;
    const timer = setInterval(() => { check().catch(() => {}); }, 10_000);
    return () => clearInterval(timer);
  }, [waiting, check]);
  if (record === undefined || block === undefined) return <Text style={type.body}>반납 상태를 확인하고 있습니다.</Text>;
  if (!record) {
    if (!verified || !board) return <Notice body="이 휴대전화에 등록된 보드 계정이 없습니다." />;
    if (block.unreadable) return <Notice tone="stop" title="반납할 수 없습니다" body="주문 기록을 읽을 수 없어 끝나지 않은 주문이 있는지 알 수 없습니다. 지원을 요청하세요." />;
    if (block.orders > 0) return <OpenOrderNotice props={props} orders={block.orders} />;
    if (block.returning) return <Notice title="진행 중인 반납이 있습니다" body="매장 서버가 이 계정의 반납을 처리하고 있습니다. 끝난 뒤 다시 확인하세요." />;
    if (block.toppingUp) return <Notice tone="stop" title="끝나지 않은 충전이 있습니다" body="충전한 돈이 보드 계정에 들어올 때까지 반납할 수 없습니다." />;
    if (unfinished(stored)) return <Notice tone="stop" title="반납할 수 없습니다" body="결과를 모르는 다른 전송이나 서명이 있습니다. 먼저 그 결과를 확인하세요." />;
    // Said in place of the amount to get back and the button to start: neither would lead anywhere in this build.
    if (props.unrelayed) return <>
      <Notice tone="stop" title={notHereYet.return.title} body={notHereYet.return.body} />
      <Card><AmountLine amount={balance === undefined ? '확인하는 중' : balance?.text ?? '확인 안 됨'} label="보드 계정에 남은 돈" /></Card>
    </>;
    if (!board.returnAddress) return <Notice title="반납받을 주소가 없습니다" body="원래 지갑 주소를 보드에 먼저 저장하세요.">
      <KitButton label="반납받을 주소 등록" run={() => props.go('return-address')} variant="secondary" /></Notice>;
    const start = () => work(async () => {
      const money = await read();
      if (!money) { say('보드 계정의 잔액을 확인하지 못해 반납을 시작하지 않았습니다.'); return; }
      if (money.latest !== money.units) { say(unsettled); return; }
      const fresh = await askResetBlock(verified, props.sessions);
      // With nothing to send the server is not asked to accept anything, so its silence counts against it.
      if (resetBlocked(fresh) || fresh.unreadable || (money.units === 0n && resetUnknown(fresh))) throw new Error('RESET_BLOCKED');
      const {client, policy} = await credential();
      const payer = await client.enrolledPayer();
      if (money.units > 0n && (payer?.payer !== verified.address || payer.generation !== String(verified.generation)))
        throw new Error('PAYER_NOT_ENROLLED');
      if (money.units > 0n) await shownToken(policy.asset, props.store);
      const nonce = bytesToHex(fromBase64(await Http!.randomBytes(32)), false);
      await keep(newReturn({payer: verified.address, generation: String(verified.generation), device: board.device, token: policy.asset, to: board.returnAddress!},
        money.units, nonce, await walletId(), now()));
    }, error => error instanceof Error && error.message === 'PAYER_NOT_ENROLLED' ? routeWords('이 매장에 보드 계정이 등록되어 있지 않습니다. 설정에서 매장 등록을 먼저 하세요.')
      : error instanceof Error && error.message === 'RESET_BLOCKED' ? blockedText : explain(error, serverFailure));
    return <>
      <Text style={type.body}>남은 돈을 모두 원래 지갑으로 보내고, 확정된 뒤에 보드를 초기화합니다.</Text>
      <Card><AmountLine amount={balance === undefined ? '확인하는 중' : balance?.text ?? '확인 안 됨'} label="돌려받을 금액" />
        {balance && underOneWon(balance.units, props.store) && <Text style={type.small}>1원보다 적은 금액이 남아 있습니다. 화면에는 0원으로 보이지만 남은 금액을 그대로 보냅니다.</Text>}
        {balance?.dust && <Text style={type.small}>보드가 셀 수 있는 가장 작은 금액보다 작은 나머지는 보내지 못하고 남습니다.</Text>}
        <Text style={type.small}>받는 주소 (보드에 저장된 원래 지갑)</Text><Text selectable style={styles.address}>{board.returnAddress}</Text></Card>
      {balance === null && <Notice body={routeWords('보드 계정의 잔액을 확인할 수 없습니다. 네트워크 주소와 매장 등록을 확인하세요.')}>
        <KitButton label="잔액 다시 확인" run={() => work(async () => { await read(); }, () => '잔액을 확인하지 못했습니다.')} variant="secondary" /></Notice>}
      <KitButton label={balance?.units === 0n ? '잔액 없이 초기화로 진행' : '반납 시작'} run={start} disabled={props.busy || !balance} />
    </>;
  }
  const summary = record.amount !== '0' && <Card><AmountLine amount={assetText(BigInt(record.amount), record.token, props.store)} label="돌려받을 금액" />
    <Text style={type.small}>받는 주소</Text><Text selectable style={styles.address}>{record.to}</Text></Card>;
  const restart = () => work(async () => { await keep(undefined); await read(); say('반납을 처음부터 다시 시작합니다. 빠져나간 돈은 없습니다.'); }, () => '반납 기록을 바꾸지 못했습니다.');
  const former = !verified || verified.address !== record.payer || String(verified.generation) !== record.generation;
  if (former && record.stage === 'final') return <>{summary}<Notice title="반납이 확정되었습니다" body="이 반납을 한 보드는 이미 초기화되었습니다." />
    <KitButton label="확인" disabled={props.busy} run={() => work(() => keep(undefined), () => '반납 기록을 바꾸지 못했습니다.')} /></>;
  if (returnStale(record, now())) return <>{summary}<Notice body="승인할 수 있는 시간이 지났습니다. 이 반납은 보내지 않았고 빠져나간 돈도 없습니다." />
    <KitButton label="다시 시작" run={restart} disabled={props.busy} /></>;
  if (record.stage === 'signing') return <>{summary}
    <Text style={type.body}>보드에서 위 금액과 주소의 송금을 승인하세요.</Text>
    <Chooser props={props} label="보드로 승인" run={handle => work(async () => {
      const token = await shownToken(record.token, props.store), {name} = token;
      const signed = await withBoard(handle, async session => {
        const asked = renewReturn(record, now());
        await keep(asked);
        const signature = await session.signReturn(BigInt(asked.generation), {...asked, amount: BigInt(asked.amount)},
          () => props.wait({flow: 'return', step: 'approve', note: locked(props) ? lockedReturnNote : pinNote}), name, token);
        const next = verifyReturn(asked, signature, name);
        await keep(next);
        return next;
      }).catch(error => { throw new Error(boardFailure(error)); });
      // The signature is written down and lives for minutes only, so it is sent at once.
      const {client} = await credential();
      await submitReturn(client, signed, async next => keep(next), now(), (await signingToken(record.token)).name);
      await check();
    }, error => error instanceof Error && /[가-힣]/.test(error.message) ? error.message : explain(error, serverFailure))} />
    <KitButton label="반납 취소" run={restart} disabled={props.busy} variant="secondary" /></>;
  if (record.stage === 'signed') return <>{summary}
    <Text style={type.body}>보드가 승인한 반납을 아직 보내지 않았습니다. 수수료는 매장이 냅니다.</Text>
    <KitButton label="반납 보내기" disabled={props.busy} run={() => work(async () => {
      const {client} = await credential();
      await submitReturn(client, record, async next => keep(next), now(), (await signingToken(record.token)).name);
      await check();
    }, error => explain(error, serverFailure))} />
    {record.sentAt === undefined && <KitButton label="반납 취소" run={restart} disabled={props.busy} variant="secondary" />}</>;
  if (record.stage === 'sent' && atOtherStore(record, props.store?.branch)) return <>{summary}
    <Notice tone="stop" title="결과 확인 안 됨" body={tokenFailures.SENT_AT_OTHER_STORE} /></>;
  if (record.stage === 'sent') return <>{summary}
    <Notice title="반납을 확인하고 있습니다" body="거래가 확정될 때까지 기다립니다. 두 번 보내지 않습니다. 앱을 열어 두면 다른 화면에서도 이어서 확인합니다." />
    <KitButton label="지금 확인" run={() => work(check, error => explain(error, serverFailure))} disabled={props.busy} />
    <KitButton label="같은 반납 다시 보내기" variant="secondary" disabled={props.busy || record.validBefore <= now()} run={() => work(async () => {
      const {client} = await credential();
      await submitReturn(client, record, async next => keep(next), now(), (await signingToken(record.token)).name);
      await check();
    }, error => explain(error, serverFailure))} /></>;
  const reset = (handle: string) => work(async () => {
    // Money that arrived after the transfer would be lost with the key.
    const money = await read(record.token);
    if (!money) throw new Error('BALANCE_UNKNOWN');
    if (money.units > 0n && money.latest > 0n) { await keep(undefined); say('새로 들어온 돈이 있어 초기화하지 않았습니다. 그 돈도 반납하세요.'); return; }
    if (money.units > 0n || money.latest > 0n) { say(unsettled); return; }
    const fresh = await askResetBlock(verified, props.sessions);
    if (resetBlocked(fresh)) throw new Error('RESET_BLOCKED');
    if (resetUnknown(fresh)) throw new Error('RESET_UNKNOWN');
    await loss.verify();
    await keep({...record, stage: 'resetting'});
    await erase(props, () => withBoard(handle, session => session.resetBoard(BigInt(record.generation), record.payer,
      () => props.wait({flow: 'reset', step: 'approve', note: pinNote})))).catch(async error => {
      if (error instanceof Error && notErased.includes(error.message)) await keep({...record, stage: 'final'});
      throw error;
    });
    await finishReset(props);
  }, error => error instanceof Error && error.message === 'BALANCE_UNKNOWN' ? '남은 돈이 없는지 확인하지 못해 초기화하지 않았습니다. 다시 시도하세요.' : resetFailure(error));
  if (record.stage === 'final' && locked(props)) return <>
    {summary}
    <Notice title={record.amount === '0' ? '보낼 돈이 없습니다' : '반납이 확정되었습니다'} body="PIN이 잠긴 보드는 앱에서 초기화할 수 없습니다. 보드 버튼으로 PIN 없이 초기화하세요. 반납 뒤에 새로 들어온 돈이 있으면 먼저 그 돈도 반납하세요." />
    <Card><Text style={type.section}>버튼으로 초기화</Text>
      {lockedReset.map((text, index) => <Text key={text} style={type.body}>{`${index + 1}. ${text}`}</Text>)}</Card>
    <KitButton label="버튼으로 초기화했어요" disabled={props.busy} run={() => work(() => keep({...record, stage: 'resetting'}), () => '반납 기록을 바꾸지 못했습니다.')} /></>;
  if (record.stage === 'final') return <>
    {summary}
    <Notice title={record.amount === '0' ? '보낼 돈이 없습니다' : '반납이 확정되었습니다'} body="이제 보드를 초기화하면 끝납니다. 보드의 키, PIN, 등록이 지워집니다. 끝난 주문 기록은 이 휴대전화에 남습니다." />
    {loss.gate}
    {loss.open && <Chooser props={props} label="보드 초기화" run={reset} />}</>;
  return <>
    <Notice title="초기화 결과를 확인하고 있습니다" body="보드의 LED가 1.5초씩 두 번 켜졌다면 초기화가 끝난 것입니다. 보드는 블루투스로는 연결되지만, 운영자 허가를 다시 받을 때까지 이 앱의 요청에 답하지 않습니다." />
    <Chooser props={props} label="보드 상태 확인" run={handle => work(async () => {
      const state = await withBoard(handle, async session => (await session.status()).state);
      if (state === 'released' || state === 'new') await finishReset(props);
      else { await keep({...record, stage: 'final'}); say('보드가 아직 초기화되지 않았습니다. 다시 시도하세요.'); }
    }, boardFailure)} />
    <KitButton label="LED로 초기화를 확인했어요" run={() => work(() => finishReset(props), () => '기록을 정리하지 못했습니다.')} disabled={props.busy} variant="secondary" /></>;
}

const buttonReset = ['보드의 SW2와 SW3을 함께 5초 동안 누릅니다.', '보드 버튼으로 PIN을 입력합니다.', 'LED가 아주 빠르게 깜박이면 10초 안에 SW1을 길게 누릅니다.', 'LED가 1.5초씩 두 번 켜지면 끝난 것입니다.'];

function ResetPage(props: BoardLifeProps) {
  const {stored, work, withBoard} = props;
  const {verified} = stored;
  const {balance} = useBalance(props);
  const {open: ordersDone, gate, verify} = useResetGate(props);
  const loss = useLossGate(props);
  const open = ordersDone && loss.open;
  const [sure, setSure] = useState(false);
  const wait = props.spending?.pinWait ?? 0;
  const rentalProtected = props.rentalContext !== undefined || props.spending?.deviceMode === DEVICE_MODE.RENTAL;
  if (rentalProtected) {
    return (
      <Notice
        tone="stop"
        title="대여 보드 초기화 안내"
        body="대여 보드는 개인 보드 초기화(34B)를 사용할 수 없습니다. 출국 전액 반납·역환전 화면에서 운영자 초기화 승인 번들을 적용해 초기화하세요."
      >
        <KitButton label="출국 반납·대여 초기화로 이동" run={() => props.go('trip-return')} disabled={props.busy} />
      </Notice>
    );
  }
  const risk = [
    balance && (balance.units > 0n || balance.latest > 0n) ? props.store ? underOneWon(balance.units > balance.latest ? balance.units : balance.latest, props.store) ? '1원보다 적은 돈이 남아 있습니다. 초기화하면 잃습니다.'
      : `남은 돈 ${storeText(balance.units > balance.latest ? balance.units : balance.latest, props.store)}을 잃습니다.` : '보드 계정에 돈이 남아 있습니다. 금액은 확인하지 못했고, 초기화하면 모두 잃습니다.' : balance === null ? '남은 돈이 있는지 확인하지 못했습니다. 있으면 잃습니다.' : '',
    unfinished(stored) ? '결과를 모르는 다른 전송이나 서명이 있습니다.' : '',
  ].filter(Boolean);
  return <>
    <Notice tone="stop" title="공장 초기화" body={`보드의 키와 PIN, 등록을 지웁니다. 되돌릴 수 없고, 남은 돈은 되찾을 수 없습니다. ${props.unrelayed ? notHereYet.reset : '돈이 남아 있으면 먼저 반납하세요.'}`}>
      {risk.map(text => <Text key={text} style={styles.risk}>{text}</Text>)}
      {!props.unrelayed && <KitButton label="먼저 반납하기" run={() => props.go('return')} variant="secondary" disabled={props.busy} />}</Notice>
    {pinIsLocked(wait) ? <Notice tone="stop" title="PIN이 잠겼습니다" body={`${lockedText} 반납이 확정된 뒤 반납 화면이 버튼 초기화를 안내합니다.`}>
      <KitButton label="반납으로" run={() => props.go('return')} variant="secondary" disabled={props.busy} /></Notice>
      : wait > 0 && <Notice title="PIN 입력을 기다려야 합니다" body={`약 ${Math.ceil(wait / 60)}분 뒤에 다시 입력할 수 있습니다. 전원을 껐다 켜면 처음부터 다시 기다립니다.`} />}
    {gate}
    {verified && loss.gate}
    {verified && open && !pinIsLocked(wait) && (!sure ? <KitButton label="앱에서 초기화 계속" run={() => setSure(true)} disabled={props.busy || balance === undefined} variant="secondary" /> : <>
      <Text style={styles.risk}>{risk.length ? '위 내용을 모두 알고 초기화합니다.' : '보드를 초기화합니다.'}</Text>
      <Chooser props={props} label="보드 초기화" run={handle => work(async () => {
        await verify();
        await loss.verify();
        await erase(props, () => withBoard(handle, session => session.resetBoard(BigInt(verified.generation), verified.address,
          () => props.wait({flow: 'reset', step: 'approve', note: pinNote}))));
        await finishReset(props);
      }, resetFailure)} />
      <KitButton label="초기화하지 않기" run={() => setSure(false)} disabled={props.busy} variant="secondary" /></>)}
    <Card><Text style={type.section}>앱 없이 버튼으로 초기화</Text>
      {buttonReset.map((text, index) => <Text key={text} style={type.body}>{`${index + 1}. ${text}`}</Text>)}
      <Text style={type.small}>끝나지 않은 주문이나 반납이 있으면 버튼으로도 초기화하지 마세요.</Text></Card>
    <Card><Text style={type.section}>PIN을 잊었을 때</Text><Text style={type.body}>운영자가 서명한 초기화로 지웁니다. 남은 돈은 잃습니다.</Text>
      <KitButton label="운영자 초기화" run={() => props.go('operator-reset')} variant="secondary" disabled={props.busy} /></Card>
  </>;
}

/** The board keeps a request for 15 minutes and over reconnects; the phone keeps the same one, and only one. */
function OperatorResetPage(props: BoardLifeProps) {
  const {work, withBoard, fixture} = props;
  const {open: ordersDone, gate: ordersGate, verify: ordersVerify} = useResetGate(props);
  const loss = useLossGate(props);
  const known = !!props.stored.verified;
  const open = ordersDone && (!known || loss.open), gate = <>{ordersGate}{known && loss.gate}</>;
  const verify = async () => { await ordersVerify(); if (known) await loss.verify(); };
  const [request, setRequest] = useState<PendingReset | null | undefined>(fixture ? fixture.request ?? null : undefined);
  const [answer, setAnswer] = useState('');
  const [left, setLeft] = useState(0);
  useEffect(() => {
    let live = true;
    if (fixture) return;
    if (!Http) { setRequest(null); return; }
    pendingReset(Http).load().then(value => { if (live) setRequest(value ?? null); }).catch(() => { if (live) setRequest(null); });
    return () => { live = false; };
  }, [fixture]);
  useEffect(() => {
    if (!request) return;
    const tick = () => setLeft(Math.max(0, request.until - now()));
    tick();
    const timer = setInterval(tick, 1000);
    return () => clearInterval(timer);
  }, [request]);
  const keep = async (next?: PendingReset) => { await pendingReset(Http!).save(next); setRequest(next ?? null); };
  const start = (handle: string) => work(async () => {
    await verify();
    const asked = await withBoard(handle, session => session.operatorResetRequest());
    setAnswer('');
    await keep({...asked, until: now() + resetLifetime});
  }, resetFailure);
  const send = (handle: string) => work(async () => {
    const signature = readResetAnswer(answer, request!.nonce);
    await verify();
    let asked = false, waitKnown = false;
    await withBoard(handle, async session => {
      const status = await session.status();
      if (status.device !== request!.device || status.generation !== request!.generation) throw new Error('PAYMENT_BOARD_BINDING');
      // Only the enrolled phone can read whether an approved payment still holds the board.
      const board = await session.spendingStatus(status.generation).catch(error => {
        if (error instanceof Error && error.message === 'PAYMENT_BOARD_BINDING') return undefined;
        throw error;
      });
      if (board?.orderOpen) throw new Error('BOARD_ORDER_OPEN');
      waitKnown = !!board;
      await erase(props, () => session.operatorReset(request!.nonce, signature, () => {
        asked = true;
        props.wait({flow: 'reset', step: 'approve', note: '운영자 초기화를 승인하려면 SW1을 짧게 누르세요. PIN은 묻지 않습니다.'});
      }));
    }).catch(async error => {
      // The board takes one try per request. A dropped link could also be its wait for an approved payment, which takes none.
      if (asked && (waitKnown || (error instanceof Error && error.message === 'BOARD_REFUSED'))) await keep(undefined);
      throw error;
    });
    await finishReset(props);
  }, error => error instanceof Error && error.message === 'RESET_ANSWER_OTHER' ? '이전 요청의 답입니다. 지금 요청의 답을 받으세요.'
    : error instanceof Error && error.message === 'RESET_ANSWER' ? '운영자의 답 형식이 맞지 않습니다.'
    // The same when another request of this phone took the board from this one: what the board did is not known.
    : error instanceof Error && ['OWNER_DISCONNECTED', 'BOARD_TAKEN'].includes(error.message) ? '보드가 답하지 않았습니다. 답이 틀렸거나 요청이 끝났을 수 있습니다. 보드의 LED를 확인하고, 초기화되지 않았다면 새 요청을 만드세요.' : resetFailure(error));
  const scan = async () => {
    if (!ShopQr) return;
    try { const raw = await ShopQr.scan(); if (raw) setAnswer(raw); } catch { props.say('QR을 읽지 못했습니다. 답을 붙여 넣으세요.'); }
  };
  // The countdown redraws this page every second; the QR must not be drawn again with it.
  const text = request ? resetRequestText(request) : '';
  const qr = useMemo(() => text ? receiveQr(text) : '', [text]);
  if (request === undefined) return <Text style={type.body}>초기화 요청을 확인하고 있습니다.</Text>;
  const intro = <Text style={type.body}>PIN을 잊은 보드를 운영자의 서명으로 지웁니다. 남은 돈은 되찾을 수 없습니다. 요청은 15분 동안 쓸 수 있고, 보드를 껐다 켜면 새로 만들어야 합니다.</Text>;
  if (!open) return <>{intro}{gate}</>;
  if (!request) return <>{intro}<Chooser props={props} label="초기화 요청 만들기" run={start} /></>;
  if (left === 0 && request.until <= now()) return <>{intro}<Notice body="이전 요청의 시간이 끝났습니다. 새 요청을 만드세요." />
    <Chooser props={props} label="초기화 요청 만들기" run={start} /></>;
  const shown = remainingTime(left);
  return <>
    <View style={styles.left} accessible accessibilityLabel={`남은 시간 ${shown}`}><Text style={styles.leftLabel}>운영자의 답을 쓸 수 있는 시간</Text><Text style={styles.leftTime}>{shown}</Text></View>
    <Text style={type.body}>운영자에게 아래 QR이나 글을 보내세요. 이 화면을 닫아도 요청은 남습니다.</Text>
    <View style={styles.qr}><Image accessibilityLabel="운영자 초기화 요청 QR" source={{uri: qr}} style={styles.qrImage} /></View>
    <Text selectable testID="reset-request" style={styles.mono}>{text}</Text>
    <KitButton label="요청 공유" run={() => props.copy(text)} variant="secondary" />
    <Text style={type.section}>운영자의 답</Text>
    <TextInput accessibilityLabel="운영자의 답" placeholder="NU54-RESET1-OK:…" placeholderTextColor={inputPlaceholder} value={answer} onChangeText={setAnswer}
      style={[styles.input, styles.multi]} multiline maxLength={260} autoCapitalize="none" autoCorrect={false} />
    {ShopQr && <KitButton label="카메라로 답 QR 읽기" run={() => { scan().catch(() => {}); }} variant="secondary" disabled={props.busy} />}
    <Chooser props={props} label="이 답으로 보드 초기화" run={send} disabled={!answer} />
    <KitButton label="새 요청 만들기" run={() => work(() => keep(undefined), () => '요청을 지우지 못했습니다.')} variant="secondary" disabled={props.busy} />
  </>;
}
function PinPage(props: BoardLifeProps) {
  const {stored, work, withBoard, say} = props;
  const {verified} = stored;
  if (!verified || !testedBoard(stored)) return <Notice body="이 휴대전화에 등록된 보드 계정이 없습니다." />;
  if (locked(props)) return <Notice tone="stop" title="PIN이 잠겼습니다" body={lockedText}>
    <KitButton label="반납으로" run={() => props.go('return')} variant="secondary" disabled={props.busy} /></Notice>;
  return <>
    <Text style={type.body}>보드에서 SW1을 누른 뒤 지금 PIN, 새 PIN, 새 PIN을 한 번 더 입력합니다. PIN은 이 휴대전화로 오지 않습니다.</Text>
    <Card><Text style={type.body}>0000처럼 같은 숫자 넷이나 1234, 9876처럼 이어지는 숫자는 새 PIN으로 받지 않습니다.</Text>
      <Text style={type.small}>지금 PIN을 틀리면 틀린 횟수에 들어갑니다. 10번 연속 틀리면 PIN이 잠겨 반납만 할 수 있습니다.</Text></Card>
    <Chooser props={props} label="보드에서 PIN 바꾸기" run={handle => work(async () => {
      await withBoard(handle, session => session.changePin(BigInt(verified.generation), verified.address,
        () => props.wait({flow: 'reset', step: 'approve', note: pinChangeNote})));
      say('보드의 PIN을 바꿨습니다.');
    }, boardFailure)} />
  </>;
}

const remainingTime = (seconds: number) => seconds >= 60 ? `${Math.floor(seconds / 60)}분 ${seconds % 60}초` : `${seconds}초`;

let configuredExchangeUrl: string | undefined;

/** Configures the default P05 exchange base URL for ChargeSwap & TripEndReturn screens. */
export function configureExchangeBaseUrl(url?: string): void {
  configuredExchangeUrl = url ? url.trim().replace(/\/+$/, '') : undefined;
}

/** Resolves the P05 opsd exchange base URL (never hardcoded to an unresolvable host). */
export function resolveExchangeBaseUrl(explicit?: string, platformOs: string = Platform.OS): string {
  const candidate = explicit?.trim() || configuredExchangeUrl;
  if (candidate && /^https?:\/\/.+/.test(candidate)) {
    return candidate.replace(/\/+$/, '');
  }
  const host = platformOs === 'android' ? '10.0.2.2' : '127.0.0.1';
  return `http://${host}:8090`;
}

/**
 * Pure crypto helper for tests/tooling: signs an EIP-3009 `ReceiveWithAuthorization` digest for Sepolia
 * using an explicitly provided 32-byte secp256k1 private key and validated quote EIP-712 domain metadata.
 * Never embeds or falls back to any hardcoded key.
 */
export function signEip3009ForwardAuthorization(
  quote: ForwardQuoteResponse,
  privateKey32: Uint8Array,
  tokenName?: string,
  tokenVersion?: string,
): `0x${string}` {
  if (privateKey32.length !== 32 || !privateKey32.some(Boolean)) {
    throw new Error('INVALID_SIGNER_KEY');
  }
  const digest = forwardReceiveAuthorizationDigest(quote, undefined, {
    ...(tokenName !== undefined ? {tokenName} : {}),
    ...(tokenVersion !== undefined ? {tokenVersion} : {}),
  });
  const sig = secp256k1.sign(digest, privateKey32, {lowS: true});
  const compact = sig.toCompactRawBytes();
  const recovery = (sig.recovery ?? 0) + 27;
  return bytesToHex(concat(compact, Uint8Array.of(recovery)), true).toLowerCase() as `0x${string}`;
}

function serializeModeAttestation128(att: ModeAttestation): Uint8Array {
  const body = encodeModeAttestationBody({
    subOp: att.subOp,
    deviceMode: att.deviceMode,
    zeroizedFlag: att.zeroizedFlag,
    hwUid: att.hwUid,
    prevSeedDigest: att.prevSeedDigest,
    rentalGen: att.rentalGen,
    fwVersion: att.fwVersion,
  });
  return concat(body, att.signature);
}

function HwMirrorPage(props: BoardLifeProps) {
  const [telemetry, setTelemetry] = useState<HwTelemetrySnapshot>();
  const [streaming, setStreaming] = useState(false);
  const [activeHandle, setActiveHandle] = useState<string | undefined>(() =>
    props.simBridge || getSimV2DevConfig().enabled ? SIM_V2_DEVICE_HANDLE : props.found[0]?.address,
  );
  const liveUnsubRef = useRef<(() => void) | undefined>(undefined);
  const ownedBridgeRef = useRef<SimV2BridgeClient | undefined>(undefined);
  const pollTimerRef = useRef<ReturnType<typeof setInterval> | undefined>(undefined);
  const mountedRef = useRef(true);

  const stopLiveStream = useCallback(() => {
    if (pollTimerRef.current !== undefined) {
      clearInterval(pollTimerRef.current);
      pollTimerRef.current = undefined;
    }
    if (liveUnsubRef.current) {
      liveUnsubRef.current();
      liveUnsubRef.current = undefined;
    }
    if (ownedBridgeRef.current) {
      ownedBridgeRef.current.close();
      ownedBridgeRef.current = undefined;
    }
    if (mountedRef.current) setStreaming(false);
  }, []);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      stopLiveStream();
    };
  }, [stopLiveStream]);

  // Auto-connect live WebSocket telemetry stream when a simulator bridge is injected or enabled in dev mode.
  useEffect(() => {
    const devConfig = getSimV2DevConfig();
    if (!props.simBridge && !devConfig.enabled) return;
    let active = true;
    const bridge = props.simBridge ?? createDevSimV2Bridge();
    if (!props.simBridge) ownedBridgeRef.current = bridge;

    const unsub = bridge.subscribeTelemetry(snap => {
      if (active && mountedRef.current) {
        setTelemetry(snap);
        setStreaming(true);
      }
    });
    liveUnsubRef.current = unsub;

    bridge
      .connect()
      .then(() => {
        if (active && mountedRef.current) {
          setStreaming(true);
          setActiveHandle(SIM_V2_DEVICE_HANDLE);
        }
      })
      .catch(() => {
        if (active && mountedRef.current) setStreaming(false);
      });

    return () => {
      active = false;
      if (liveUnsubRef.current === unsub) {
        liveUnsubRef.current = undefined;
        unsub();
      }
      if (!props.simBridge) {
        bridge.close();
        if (ownedBridgeRef.current === bridge) ownedBridgeRef.current = undefined;
      }
    };
  }, [props.simBridge]);

  const readAndStreamBoard = useCallback(
    (handle: string) => {
      setActiveHandle(handle);
      if (isSimV2Handle(handle) && (props.simBridge || ownedBridgeRef.current)) {
        const bridge = props.simBridge ?? ownedBridgeRef.current!;
        props.work(async () => {
          const snap = await bridge.hardwareTelemetry(TELEMETRY_SUBOP.SNAPSHOT);
          if (mountedRef.current) setTelemetry(snap);
          props.say('시뮬레이터 4-SW/4-LED 텔레메트리를 갱신했습니다.');
        }, boardFailure);
        return;
      }
      props.work(async () => {
        stopLiveStream();
        const snap = await props.withBoard(handle, async session => {
          if (typeof session.subscribeTelemetry === 'function') {
            let latest: HwTelemetrySnapshot | undefined;
            const unsub = await session.subscribeTelemetry(frame => {
              latest = frame;
              if (mountedRef.current) {
                setTelemetry(frame);
                setStreaming(true);
              }
            });
            liveUnsubRef.current = unsub;
            return latest ?? (await session.hardwareTelemetry(TELEMETRY_SUBOP.SNAPSHOT));
          }
          return session.hardwareTelemetry(TELEMETRY_SUBOP.SUBSCRIBE);
        });
        if (!mountedRef.current) return;
        setTelemetry(snap);
        setStreaming(true);
        // Keep refreshing periodically while viewing the mirror if session closed after withBoard.
        if (!liveUnsubRef.current) {
          pollTimerRef.current = setInterval(() => {
            if (!mountedRef.current) return;
            props
              .withBoard(handle, session => session.hardwareTelemetry(TELEMETRY_SUBOP.SNAPSHOT))
              .then(next => {
                if (mountedRef.current) setTelemetry(next);
              })
              .catch(() => {
                // Keep last known snapshot on transient poll miss.
              });
          }, 2000);
        }
        props.say('보드의 실시간 4-SW/4-LED 텔레메트리 스트림을 연결했습니다.');
      }, boardFailure);
    },
    [props, stopLiveStream],
  );

  // Auto-subscribe to the first discovered BLE board when opening the mirror without a simBridge.
  useEffect(() => {
    if (props.simBridge || getSimV2DevConfig().enabled) return;
    const first = props.found[0]?.address;
    if (!first || telemetry || streaming) return;
    let active = true;
    props
      .withBoard(first, session => session.hardwareTelemetry(TELEMETRY_SUBOP.SUBSCRIBE))
      .then(snap => {
        if (!active || !mountedRef.current) return;
        setActiveHandle(first);
        setTelemetry(snap);
        setStreaming(true);
        pollTimerRef.current = setInterval(() => {
          if (!mountedRef.current) return;
          props
            .withBoard(first, session => session.hardwareTelemetry(TELEMETRY_SUBOP.SNAPSHOT))
            .then(next => {
              if (mountedRef.current) setTelemetry(next);
            })
            .catch(() => {});
        }, 2000);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
    // Run once when a first board becomes available.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.found[0]?.address]);

  const refreshHandle = activeHandle ?? props.found[0]?.address;

  return (
    <>
      <BoardHardwareMirror
        telemetry={telemetry}
        spending={props.spending}
        streaming={streaming}
        busy={props.busy}
        language={props.language}
        onRefresh={refreshHandle ? () => readAndStreamBoard(refreshHandle) : undefined}
      />
      <Chooser props={props} label="보드 텔레메트리 읽기" run={readAndStreamBoard} />
    </>
  );
}

function ChargeSwapLifePage(props: BoardLifeProps) {
  const board = testedBoard(props.stored);
  const exchangeUrl = resolveExchangeBaseUrl(props.exchangeBaseUrl);
  const client = useMemo(
    () => props.exchangeClient ?? new ExchangeClient(exchangeUrl),
    [props.exchangeClient, exchangeUrl],
  );
  const externalSigner = useMemo<ExternalForwardSigner | undefined>(() => {
    if (props.externalForwardSigner) {
      return props.externalForwardSigner;
    }
    if (props.signForwardAuthorization) {
      const custom = props.signForwardAuthorization;
      return async quote => (await custom(quote)) as `0x${string}`;
    }
    return undefined;
  }, [props.externalForwardSigner, props.signForwardAuthorization]);

  if (!board) return <Notice body="먼저 서명 시험을 마친 뒤 USDC → KRWC 충전을 시작하세요." />;

  return (
    <ChargeSwapScreen
      boardAddress={board.account}
      defaultPayerAddress={board.returnAddress ?? ''}
      client={client}
      externalForwardSigner={externalSigner}
      onCompleted={status => {
        props.onChargeCompleted?.(status);
        props.say('Sepolia USDC → StableNet KRWC 충전이 완료되었습니다.');
      }}
      onBack={() => props.go('board')}
      language={props.language}
    />
  );
}

function TripReturnLifePage(props: BoardLifeProps) {
  const board = testedBoard(props.stored);
  const {balance} = useBalance(props);
  const {block} = useResetBlock(props);
  const exchangeUrl = resolveExchangeBaseUrl(props.exchangeBaseUrl);
  const client = useMemo(
    () => props.exchangeClient ?? new ExchangeClient(exchangeUrl),
    [props.exchangeClient, exchangeUrl],
  );
  const [selectedHandle, setSelectedHandle] = useState<string | undefined>(() => props.found[0]?.address);
  const [wipeAuthText, setWipeAuthText] = useState<string>(() => formatInitialWipeAuthJson(props.rentalContext));
  const [wipeHandoffBundle, setWipeHandoffBundle] = useState<RentalWipeAttestationBundle>();

  useEffect(() => {
    if (selectedHandle && props.found.some(item => item.address === selectedHandle)) return;
    setSelectedHandle(props.found[0]?.address);
  }, [props.found, selectedHandle]);

  useEffect(() => {
    const prefilled = formatInitialWipeAuthJson(props.rentalContext);
    if (prefilled && !wipeAuthText.trim()) {
      setWipeAuthText(prefilled);
    }
  }, [props.rentalContext, wipeAuthText]);

  const ko = (props.language ?? 'ko') === 'ko';
  const knownDeviceMode = props.spending?.deviceMode;
  const hasRentalContext = props.rentalContext !== undefined;
  const isRentalMode = knownDeviceMode === DEVICE_MODE.RENTAL || hasRentalContext;
  const deviceModeForScreen: DeviceMode | undefined = isRentalMode ? DEVICE_MODE.RENTAL : knownDeviceMode;
  const modeWarningText =
    knownDeviceMode === undefined && hasRentalContext
      ? ko
        ? '보드의 현재 모드가 아직 확인되지 않았지만 활성 대여 정보가 연결되어 있습니다. 개인 보드 초기화(34B)는 차단되며 운영자 승인 번들(98B)로만 초기화할 수 있습니다.'
        : 'Board mode has not been read yet while an active rental binding is present. Personal 34B reset is blocked; use an operator-signed 98B wipe authorization bundle.'
      : undefined;

  const wipeAuthStatus = useMemo<{ready: boolean; summary: string}>(() => {
    if (!isRentalMode) return {ready: false, summary: ''};
    try {
      const parsed = parseOperatorWipeAuthorization(
        wipeAuthText.trim() ? wipeAuthText : props.rentalContext,
        Date.now(),
        props.rentalContext,
      );
      return {
        ready: true,
        summary: ko
          ? `운영자 승인 확인됨 · Nonce ${parsed.wipeNonce.slice(0, 10)}…${parsed.expiresAt ? ` · 만료 ${parsed.expiresAt}` : ''}`
          : `Operator authorization ready · Nonce ${parsed.wipeNonce.slice(0, 10)}…${parsed.expiresAt ? ` · Expires ${parsed.expiresAt}` : ''}`,
      };
    } catch (err) {
      return {
        ready: false,
        summary:
          operatorWipeAuthErrorMessage(err, props.language ?? 'ko') ??
          (ko ? '운영자 초기화 승인 번들을 입력하세요.' : 'Paste the operator wipe authorization bundle.'),
      };
    }
  }, [isRentalMode, ko, props.language, props.rentalContext, wipeAuthText]);

  if (!board) return <Notice body="먼저 서명 시험을 마치세요." />;
  if (!board.returnAddress) {
    return (
      <Notice title="반납받을 주소가 필요합니다" body="출국 역환전을 진행하려면 먼저 원래 Sepolia 지갑 주소를 등록하세요.">
        <KitButton label="반납받을 주소 등록" run={() => props.go('return-address')} variant="secondary" />
      </Notice>
    );
  }

  const handle =
    (selectedHandle && props.found.some(item => item.address === selectedHandle) ? selectedHandle : props.found[0]?.address) ??
    undefined;
  const activeToken = props.store?.token;
  const wonSupported = !activeToken || isWon(activeToken);
  const wonTokenName = wonSupported ? (activeToken?.name ?? 'KRWC') : 'KRWC';
  const wonDecimals = wonSupported ? (activeToken?.decimals ?? 2) : 2;
  const wonUnitScale = 10n ** BigInt(Math.max(0, wonDecimals - 2));
  const remainingWonBaseUnits = wonSupported && balance && balance.units > 0n ? balance.units : 0n;
  const remainingWonHundredths = remainingWonBaseUnits / wonUnitScale;

  const scanWipeAuthQr = async (): Promise<void> => {
    if (!ShopQr) return;
    try {
      const raw = await ShopQr.scan();
      if (raw) setWipeAuthText(raw);
    } catch {
      props.say(ko ? 'QR을 읽지 못했습니다. 운영자 승인 JSON을 붙여 넣으세요.' : 'Could not scan QR. Paste the operator JSON bundle.');
    }
  };

  const rentalWipeHeader = isRentalMode ? (
    <View style={styles.group} testID="rental-wipe-auth-card">
      <Text style={type.label}>
        {ko ? '운영자 초기화 승인 번들 (JSON)' : 'Operator Wipe Authorization Bundle (JSON)'}
      </Text>
      <Text style={type.small}>{wipeAuthStatus.summary}</Text>
      <TextInput
        testID="rental-wipe-auth-input"
        accessibilityLabel={ko ? '운영자 초기화 승인 번들 JSON' : 'Operator wipe authorization JSON'}
        placeholder='{"wipeNonce":"0x...","operatorWipeSigHex":"0x..."}'
        placeholderTextColor={inputPlaceholder}
        value={wipeAuthText}
        onChangeText={setWipeAuthText}
        style={[styles.input, styles.multi]}
        multiline
        maxLength={1024}
        autoCapitalize="none"
        autoCorrect={false}
        editable={!props.busy}
      />
      {ShopQr && (
        <KitButton
          label={ko ? '카메라로 운영자 승인 QR 읽기' : 'Scan Operator Authorization QR'}
          run={() => {
            scanWipeAuthQr().catch(() => {});
          }}
          variant="secondary"
          disabled={props.busy}
        />
      )}
    </View>
  ) : undefined;

  return (
    <>
      {!wonSupported && (
        <Notice
          title="KRWC 역환전 미지원 토큰"
          body="현재 매장의 결제 토큰은 KRWC가 아니므로 KRWC 역환전은 진행하지 않습니다."
        />
      )}
      {props.found.length === 0 ? (
        <Notice
          title="연결할 보드를 찾아 주세요"
          body="0x87 역환전 서명과 대여 기기 초기화를 진행하려면 보드를 켜고 가까이 둔 뒤 보드를 찾아 주세요."
        >
          <KitButton label="내 보드 찾기" run={props.scan} disabled={props.busy} variant="secondary" />
        </Notice>
      ) : props.found.length > 1 ? (
        <Card testID="trip-return-board-picker">
          <Text style={type.label}>서명할 보드 선택</Text>
          {props.found.map((item, idx) => (
            <KitButton
              key={item.address}
              label={`${item.name || '이름 없는 보드'} ${idx + 1}${item.address === handle ? ' · 선택됨' : ''}`}
              run={() => setSelectedHandle(item.address)}
              variant={item.address === handle ? 'primary' : 'secondary'}
              disabled={props.busy}
            />
          ))}
        </Card>
      ) : null}
      <TripEndReturnScreen
        boardAddress={board.account}
        returnBeneficiaryAddress={board.returnAddress}
        remainingWonHundredths={remainingWonHundredths}
        remainingWonBaseUnits={remainingWonBaseUnits}
        openOrderCount={block?.orders ?? 0}
        deviceMode={deviceModeForScreen}
        modeWarningText={modeWarningText}
        pinWait={props.spending?.pinWait ?? 0}
        wonTokenName={wonTokenName}
        wonUnitScale={wonUnitScale}
        client={client}
        rentalWipeHeader={rentalWipeHeader}
        wipeHandoffBundle={wipeHandoffBundle}
        onCopyAttestation={props.copy}
        onOpenOrders={props.orders}
        onOpenRecap={props.onOpenRecap ?? (() => props.go('board'))}
        onBack={() => props.go('board')}
        language={props.language}
        signReturnV2={async req => {
          if (!handle) {
            props.scan();
            throw new Error('BOARD_NOT_FOUND');
          }
          const sig = await props.withBoard(handle, session =>
            session.signReturnV2(BigInt(board.generation), board.account, req, () =>
              props.wait({flow: 'return', step: 'approve', note: locked(props) ? lockedReturnNote : pinNote}),
            ),
          );
          return {
            validAfter: Number(req.validAfter),
            validBefore: Number(req.validBefore),
            authNonce: bytesToHex(req.nonce, true),
            authSig: bytesToHex(sig, true),
          };
        }}
        performRentalWipe={
          isRentalMode
            ? async () => {
                if (!handle) {
                  props.scan();
                  throw new Error('BOARD_NOT_FOUND');
                }
                const auth = parseOperatorWipeAuthorization(
                  wipeAuthText.trim() ? wipeAuthText : props.rentalContext,
                  Date.now(),
                  props.rentalContext,
                );
                const wipeNonce = hexToBytes(auth.wipeNonce);
                const operatorSig = hexToBytes(auth.operatorWipeSigHex);
                const wipeRequest = encodeZeroizeFactoryResetRequest(wipeNonce, operatorSig);
                const payload = wipeRequest.subarray(2);
                const attestation = await props.withBoard(handle, session =>
                  session.modeLifecycle(MODE_SUBOP.ZEROIZE_FACTORY_RESET, payload, () =>
                    props.wait({flow: 'reset', step: 'approve', note: pinNote}),
                  ),
                );
                if (!attestation.zeroizedFlag || attestation.deviceMode !== DEVICE_MODE.FACTORY) {
                  throw new Error('WIPE_NOT_VERIFIED');
                }
                const raw128 = serializeModeAttestation128(attestation);
                setWipeHandoffBundle({
                  ...(auth.assignmentId ? {assignmentId: auth.assignmentId} : {}),
                  ...(auth.branchId ? {branchId: auth.branchId} : {}),
                  ...(auth.deviceId ? {deviceId: auth.deviceId} : {}),
                  generation: Number(attestation.rentalGen || BigInt(auth.generation ?? board.generation)),
                  boardAddr: board.account,
                  returnEvmAddr: board.returnAddress!,
                  wipeNonce: auth.wipeNonce,
                  wipeAttestationHex: bytesToHex(raw128, true).toLowerCase() as `0x${string}`,
                });
                return attestation;
              }
            : undefined
        }
      />
    </>
  );
}

export const boardLifeTitles: Record<BoardLifeScreen, string> = {
  setup: '보드 설정', 'return-address': '반납받을 주소', deposit: '받기', send: '보내기', return: '반납', reset: '공장 초기화', 'operator-reset': '운영자 초기화', pin: 'PIN 바꾸기', accounts: '체인과 계정',
  'hw-mirror': '하드웨어 4-SW/4-LED 미러', 'charge-swap': 'USDC → KRWC 충전', 'trip-return': '출국 전액 반납·역환전',
};

/** Read when these pages open, and again on request. `undefined` while it is read, without one, or when it cannot be read. */
function useStore(fixture?: Store) {
  const [store, setStore] = useState(fixture), [storeRead, setRead] = useState<'loading' | 'done'>(fixture ? 'done' : 'loading');
  const [unrelayed, setUnrelayed] = useState(false);
  const live = useRef(true);
  const readStore = useCallback(() => {
    // Without a registration, a build that orders without one still knows its token: its order contract's. It has
    // no store to relay a return or a transfer, though, and the pages say so in place of those actions.
    registeredStore().catch(() => undefined).then(value => {
      if (!live.current) return;
      setStore(value ?? buildStore());
      setUnrelayed(!value && !!buildPayment());
      setRead('done');
    });
  }, []);
  useEffect(() => {
    live.current = true;
    if (!fixture) readStore();
    return () => { live.current = false; };
  }, [fixture, readStore]);
  return {store, storeRead, readStore, unrelayed};
}

export function BoardLife(given: BoardLifeProps) {
  // What a board page asks of the board is of no use once the page is left: the sessions its requests started, and
  // that are still telling the time or searching then, are closed with it (boardClock.ts). Each page is one screen.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const sessions = useMemo<BoardSessionOwner>(() => new Set(), [given.screen]);
  useLayoutEffect(() => {
    sessions.left = false;
    return () => closeOwnedBoardSessions(sessions);
  }, [sessions]);
  // Every session of these pages takes its turn with the open-order question (boardTurn.ts).
  const withBoard: BoardLifeProps['withBoard'] = (handle, run) => boardTurn(() => claimBoardSessions(sessions, () => given.withBoard(handle, run)));
  const props = {...given, ...useStore(given.store), withBoard, sessions};
  const Page = {
    setup: SetupPage, 'return-address': ReturnAddressPage, deposit: DepositPage, send: SendPage, return: ReturnPage,
    reset: ResetPage, 'operator-reset': OperatorResetPage, pin: PinPage, accounts: AccountsPage,
    'hw-mirror': HwMirrorPage, 'charge-swap': ChargeSwapLifePage, 'trip-return': TripReturnLifePage,
  }[props.screen];
  return <View style={styles.page} testID={'board-life-' + props.screen}>
    <BoardClockNotice key={props.screen} place="wallet" host={'board-' + props.screen} />
    <Page {...props} />
    <KitButton label={props.screen === 'operator-reset' ? '초기화 안내로' : '돌아가기'} run={() => props.go(props.screen === 'operator-reset' ? 'reset' : props.screen === 'return-address' ? 'setup' : 'board')} variant="secondary" />
  </View>;
}

const styles = StyleSheet.create({
  page: {gap: 14}, group: {gap: 10},
  steps: {gap: 0, paddingVertical: 4}, step: {flexDirection: 'row', alignItems: 'center', gap: 14, paddingVertical: 12},
  number: {minWidth: 30, height: 30, borderRadius: 15, backgroundColor: color.line, alignItems: 'center', justifyContent: 'center'},
  numberDone: {backgroundColor: '#2f7a55'}, numberNow: {backgroundColor: color.green},
  numberText: {fontFamily: font, fontSize: 14, fontWeight: '800', color: color.ink}, numberTextOn: {color: color.onGreen},
  words: {flex: 1, gap: 2},
  notice: {gap: 8, borderRadius: radius.m, padding: 14, backgroundColor: color.amberBg}, noticeStop: {backgroundColor: color.dangerBg}, noticeDone: {backgroundColor: color.mintSoft},
  noticeTitle: {fontFamily: font, fontSize: 17, fontWeight: '800', color: '#5a3b05'}, stop: {color: color.danger},
  noticeBody: {fontFamily: font, fontSize: 15, lineHeight: 22, color: color.ink},
  risk: {fontFamily: font, fontSize: 15, lineHeight: 22, fontWeight: '700', color: color.danger},
  address: {fontFamily: 'monospace', fontSize: 14, lineHeight: 20, color: color.ink, backgroundColor: color.sheet, borderRadius: 8, padding: 10},
  mono: {fontFamily: 'monospace', fontSize: 12, lineHeight: 18, color: color.ink, backgroundColor: color.sheet, borderRadius: 8, padding: 10},
  qr: {alignItems: 'center'}, qrImage: {width: 240, height: 240},
  input: {fontFamily: font, fontSize: 15, borderWidth: 1, borderColor: '#8fa497', borderRadius: radius.m, padding: 12, minHeight: 50, color: color.ink, backgroundColor: color.sheet},
  multi: {minHeight: 90, textAlignVertical: 'top'},
  left: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 12, backgroundColor: color.amberBg, borderRadius: radius.m, paddingHorizontal: 14, paddingVertical: 10},
  leftLabel: {fontFamily: font, fontSize: 14, fontWeight: '600', color: '#5a3b05', flexShrink: 1},
  leftTime: {fontFamily: font, fontSize: 18, fontWeight: '800', color: '#5a3b05', fontVariant: ['tabular-nums']},
});
