import React, {useMemo, useState} from 'react';
import {StyleSheet, Text, View} from 'react-native';
import {bytesToHex, concat} from '@nu54/protocol';
import {Card, Chip, KitButton, Row} from '../ui/kit.tsx';
import {color, font, radius, space, type} from '../ui/theme.ts';
import {BoardHardwareMirror} from './BoardHardwareMirror.tsx';
import {
  exchangeErrorMessage,
  formatFxRate,
  formatUsdcUnits,
  formatWonHundredths,
  isValidEvmAddress,
  resolveReverseEip712Meta,
  type ExchangeClient,
  type ExchangeStatusResponse,
  type ReverseQuoteResponse,
  type ReverseSwapState,
} from './exchangeClient.ts';
import {
  CHAIN_CODE,
  CHAIN_SPECS,
  decodeModeAttestation,
  describeDeviceMode,
  DEVICE_MODE,
  encodeModeAttestationBody,
  encodeReturnV2Request,
  type DeviceMode,
  type HwTelemetrySnapshot,
  type ModeAttestation,
  type ReturnV2Request,
} from './hwV2Wire.ts';
import {pinIsLocked} from './ownerWire.ts';
import {
  operatorWipeAuthErrorMessage,
  type RentalWipeAttestationBundle,
} from './rentalWipe.ts';

export type SignedReturnV2Result = {
  validAfter: number;
  validBefore: number;
  authNonce: string; // 0x + 64 hex
  authSig: string; // 0x + 130 hex (65B)
};

export type TripEndReturnScreenProps = {
  /** Verified StableNet 8283 board address holding leftover KRWC. */
  boardAddress: string;
  /** User's registered original Sepolia 11155111 return address (0x7a). */
  returnBeneficiaryAddress: string;
  /** Optional origin forward depositId to link redemption. */
  originDepositId?: string;
  /** Remaining StableNet KRWC in 0.01 won units (exact integer). */
  remainingWonHundredths: bigint;
  /** Optional raw on-chain KRWC balance in token base units; when provided, bounds 0x87 signing against silent over-signing. */
  remainingWonBaseUnits?: bigint;
  /** Optional remaining Sepolia balance display text (for 0x88 sweep). */
  sepoliaBalanceText?: string;
  /** Optional remaining Bitcoin Signet balance display text (for 0x89 sweep). */
  btcBalanceText?: string;
  /** Count of open/pending OrderEscrow orders (must be 0 before trip-end sweep). */
  openOrderCount: number;
  /** Device lifecycle mode from 0x7f V2 or 0x8c telemetry; undefined when not yet read from board. */
  deviceMode?: DeviceMode;
  /** Optional warning banner shown when deviceMode is unknown while a rental binding is active. */
  modeWarningText?: string;
  /** Board PIN wait state (0x7fffffff / 0x7ffffffe indicates PIN locked return-only mode). */
  pinWait?: number;
  /** Fallback StableNet KRWC token EIP-712 domain name/version for 0x87 signing when omitted by server quote. */
  wonTokenName?: string;
  wonTokenVersion?: string;
  /** Fallback token decimal shift from 0.01 won to on-chain asset base units when omitted by server quote. */
  wonUnitScale?: bigint;
  /** Exchange HTTP client. */
  client: ExchangeClient;
  /** Signs 0x87 multi-account EIP-3009 authorization to WonReturnVault on the NU-54V-DK board. */
  signReturnV2: (req: ReturnV2Request, wireBytes: Uint8Array) => Promise<SignedReturnV2Result>;
  /** Optional Sepolia EIP-1559 sweep handler (0x88). */
  onSweepSepolia?: () => Promise<string>;
  /** Optional Bitcoin PSBT sweep handler (0x89). */
  onSweepBtc?: () => Promise<string>;
  /** Rental mode 0x8d factory zeroization wipe returning raw 128B attestation or decoded ModeAttestation. */
  performRentalWipe?: () => Promise<Uint8Array | ModeAttestation>;
  /** Optional operator wipe authorization input UI rendered inside Step 4 before executing 0x8d. */
  rentalWipeHeader?: React.ReactNode;
  /** Optional complete operator handoff bundle produced after a verified 0x8d wipe. */
  wipeHandoffBundle?: RentalWipeAttestationBundle;
  /** Optional copy callback for exporting the 128B wipe attestation handoff bundle to the operator console. */
  onCopyAttestation?: (text: string) => void;
  /** Optional live 0x8c telemetry snapshot or raw 24B frame for inline hardware mirror. */
  telemetry?: HwTelemetrySnapshot;
  telemetryFrame?: Uint8Array;
  onOpenOrders?: () => void;
  onOpenRecap?: () => void;
  onBack?: () => void;
  language?: 'ko' | 'en';
};

const REVERSE_STEPS: {key: ReverseSwapState; ko: string; en: string}[] = [
  {key: 'quoted', ko: '역환전 견적 확인', en: 'Reverse Quote Ready'},
  {key: 'won_locked_8283', ko: 'StableNet KRWC 0x87 반납 완료', en: 'KRWC Swept to WonReturnVault'},
  {key: 'witnessed', ko: '독립 검증 완료', en: 'Witness Attested'},
  {key: 'usdc_redeemed_11155111', ko: 'Sepolia USDC 반환 완료', en: 'Sepolia USDC Returned'},
];

function reverseStepIndex(state?: ReverseSwapState): number {
  if (!state) return -1;
  if (state === 'usdc_redeemed_11155111') return 3;
  if (state === 'witnessed') return 2;
  if (state === 'won_locked_8283') return 1;
  return 0;
}

function makeNonce32(): Uint8Array {
  const out = new Uint8Array(32);
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(out);
  } else {
    for (let i = 0; i < 32; i++) out[i] = ((Date.now() + i * 37) & 0xff) || 1;
  }
  if (!out.some(Boolean)) out[0] = 1;
  return out;
}

export function TripEndReturnScreen({
  boardAddress,
  returnBeneficiaryAddress,
  originDepositId,
  remainingWonHundredths,
  remainingWonBaseUnits,
  sepoliaBalanceText,
  btcBalanceText,
  openOrderCount,
  deviceMode,
  modeWarningText,
  pinWait = 0,
  wonTokenName = 'NU54 Test KRW',
  wonTokenVersion = '1',
  wonUnitScale = 1n,
  client,
  signReturnV2,
  onSweepSepolia,
  onSweepBtc,
  performRentalWipe,
  rentalWipeHeader,
  wipeHandoffBundle,
  onCopyAttestation,
  telemetry,
  telemetryFrame,
  onOpenOrders,
  onOpenRecap,
  onBack,
  language = 'ko',
}: TripEndReturnScreenProps) {
  const ko = language === 'ko';
  const [quote, setQuote] = useState<ReverseQuoteResponse>();
  const [reverseStatus, setReverseStatus] = useState<ExchangeStatusResponse>();
  const [awaitingBoard, setAwaitingBoard] = useState(false);
  const [sepoliaSweepTx, setSepoliaSweepTx] = useState('');
  const [btcSweepTx, setBtcSweepTx] = useState('');
  const [wipeAttestation, setWipeAttestation] = useState<ModeAttestation>();
  const [wipeAttestationHex, setWipeAttestationHex] = useState('');
  const [busy, setBusy] = useState(false);
  const [errorText, setErrorText] = useState('');

  const isLocked = pinIsLocked(pinWait);
  const isRental = deviceMode === DEVICE_MODE.RENTAL;
  const blockedByOrders = openOrderCount > 0;
  const validUnitScale = wonUnitScale >= 1n;
  const hasConsistentBaseUnits =
    remainingWonBaseUnits === undefined ||
    (remainingWonBaseUnits >= 0n && validUnitScale && remainingWonHundredths * wonUnitScale <= remainingWonBaseUnits);
  const canQuote =
    !blockedByOrders &&
    validUnitScale &&
    hasConsistentBaseUnits &&
    remainingWonHundredths > 0n &&
    isValidEvmAddress(boardAddress) &&
    isValidEvmAddress(returnBeneficiaryAddress);

  const currentState = reverseStatus?.state as ReverseSwapState | undefined;
  const stepIdx = reverseStepIndex(currentState);
  const usdcArrived = currentState === 'usdc_redeemed_11155111';
  const readyForRentalWipe = isRental && (usdcArrived || remainingWonHundredths === 0n) && !blockedByOrders && !wipeAttestation;
  const wipeVerified = !!wipeAttestation && wipeAttestation.zeroizedFlag && wipeAttestation.deviceMode === DEVICE_MODE.FACTORY;
  const modeBadgeLabel =
    deviceMode !== undefined
      ? describeDeviceMode(deviceMode, language)
      : ko
        ? '모드 미확인'
        : 'Mode unverified';
  const modeBadgeTone = isRental || deviceMode === undefined ? 'wait' : 'ok';

  const hwPrompt = useMemo(() => {
    if (isLocked) {
      return ko
        ? 'PIN이 잠긴 상태(0x7fffffff)입니다. PIN 입력 없이 보드의 SW1 버튼만 짧게 눌러 안전하게 반납 서명을 완료하세요.'
        : 'PIN is locked (0x7fffffff). Short-press SW1 alone (no PIN required) to authorize safe return.';
    }
    return ko
      ? '보드의 SW1 버튼을 누른 뒤 기기 버튼으로 PIN을 입력해 WonReturnVault 0x87 반납을 승인하세요.'
      : 'Press SW1 on your hardware wallet and enter your PIN on the board buttons to sign the 0x87 return.';
  }, [isLocked, ko]);

  async function requestReverseQuote() {
    if (!canQuote || busy) return;
    setBusy(true);
    setErrorText('');
    setReverseStatus(undefined);
    try {
      const res = await client.quoteReverse({
        ...(originDepositId ? {originDepositId} : {}),
        board: boardAddress.trim(),
        beneficiary: returnBeneficiaryAddress.trim(),
        wonAmount: remainingWonHundredths.toString(),
      });
      resolveReverseEip712Meta(res, {
        tokenName: wonTokenName,
        tokenVersion: wonTokenVersion,
        unitScale: wonUnitScale,
      });
      setQuote(res);
    } catch (err) {
      setQuote(undefined);
      setErrorText(exchangeErrorMessage(err, language));
    } finally {
      setBusy(false);
    }
  }

  async function signAndSubmitReverse() {
    if (!quote || busy) return;
    let revMeta;
    try {
      revMeta = resolveReverseEip712Meta(quote, {
        tokenName: wonTokenName,
        tokenVersion: wonTokenVersion,
        unitScale: wonUnitScale,
      });
    } catch (err) {
      setErrorText(exchangeErrorMessage(err, language));
      return;
    }
    if (revMeta.unitScale < 1n) {
      setErrorText(ko ? '유효하지 않은 토큰 소수점 배율입니다.' : 'Invalid KRWC unit scale.');
      return;
    }
    const rawWon = quote.quote.wonAmount.trim();
    if (!/^[0-9]+$/.test(rawWon)) {
      setErrorText(ko ? '유효하지 않은 역환전 견적 금액입니다.' : 'Invalid reverse-quote KRWC amount.');
      return;
    }
    const quotedWon = BigInt(rawWon);
    if (quotedWon <= 0n || quotedWon > remainingWonHundredths) {
      setErrorText(ko ? '역환전 견적 금액이 보유 잔액을 초과합니다.' : 'Quoted KRWC amount exceeds available balance.');
      return;
    }
    const assetAmount = quotedWon * revMeta.unitScale;
    if (remainingWonBaseUnits !== undefined && (remainingWonBaseUnits < 0n || assetAmount > remainingWonBaseUnits)) {
      setErrorText(ko ? '서명할 토큰 수량이 보유 잔액을 초과합니다.' : 'Signed token amount exceeds available balance.');
      return;
    }
    setBusy(true);
    setAwaitingBoard(true);
    setErrorText('');
    try {
      const nowSec = BigInt(Math.floor(Date.now() / 1000));
      const nonce = makeNonce32();
      const req: ReturnV2Request = {
        chainCode: CHAIN_CODE.STABLENET,
        accountIndex: 0,
        chainId: CHAIN_SPECS[CHAIN_CODE.STABLENET].chainId,
        tokenContract: quote.krwcAddr,
        toAddress: quote.returnVaultAddr,
        amount: assetAmount,
        validAfter: 0n,
        validBefore: BigInt(quote.expiresAt) > nowSec ? BigInt(quote.expiresAt) : nowSec + 300n,
        nonce,
        tokenName: revMeta.tokenName,
        tokenVersion: revMeta.tokenVersion,
      };
      const wireBytes = encodeReturnV2Request(req);
      const signed = await signReturnV2(req, wireBytes);
      setAwaitingBoard(false);

      const submitted = await client.submitReverse({
        redeemId: quote.redeemId,
        validAfter: signed.validAfter,
        validBefore: signed.validBefore,
        authNonce: signed.authNonce,
        authSig: signed.authSig,
      });
      setReverseStatus({
        state: submitted.state,
        depositId: quote.quote.originDepositId,
        redeemId: submitted.redeemId,
        usdcAmount: submitted.usdcAmount,
        wonAmount: submitted.wonAmount,
        rate: quote.rate,
        txHash8283: submitted.txHash8283,
        txHash11155111: submitted.txHash11155111,
        errorReason: submitted.errorReason,
      });
    } catch (err) {
      setAwaitingBoard(false);
      setErrorText(exchangeErrorMessage(err, language));
    } finally {
      setBusy(false);
    }
  }

  async function refreshReverseStatus() {
    const id = reverseStatus?.redeemId ?? quote?.redeemId;
    if (!id || busy) return;
    setBusy(true);
    setErrorText('');
    try {
      const latest = await client.getStatus(id);
      setReverseStatus(latest);
    } catch (err) {
      setErrorText(exchangeErrorMessage(err, language));
    } finally {
      setBusy(false);
    }
  }

  async function runRentalWipe() {
    if (!performRentalWipe || busy) return;
    setBusy(true);
    setErrorText('');
    try {
      const raw = await performRentalWipe();
      const parsed = raw instanceof Uint8Array ? decodeModeAttestation(raw) : raw;
      if (!parsed.zeroizedFlag || parsed.deviceMode !== DEVICE_MODE.FACTORY) {
        throw new Error('WIPE_NOT_VERIFIED');
      }
      const full128 =
        raw instanceof Uint8Array
          ? raw
          : concat(
              encodeModeAttestationBody({
                subOp: parsed.subOp,
                deviceMode: parsed.deviceMode,
                zeroizedFlag: parsed.zeroizedFlag,
                hwUid: parsed.hwUid,
                prevSeedDigest: parsed.prevSeedDigest,
                rentalGen: parsed.rentalGen,
                fwVersion: parsed.fwVersion,
              }),
              parsed.signature,
            );
      setWipeAttestation(parsed);
      setWipeAttestationHex(bytesToHex(full128, true));
    } catch (err) {
      const authMsg = operatorWipeAuthErrorMessage(err, language);
      setErrorText(
        authMsg ??
          (ko
            ? '대여 기기 공장 초기화 증명을 확인하지 못했습니다. 보드 연결을 확인한 뒤 다시 시도하세요.'
            : 'Could not verify rental factory zeroization attestation. Check the board and retry.'),
      );
    } finally {
      setBusy(false);
    }
  }

  async function sweepSepolia() {
    if (!onSweepSepolia || busy) return;
    setBusy(true);
    setErrorText('');
    try {
      setSepoliaSweepTx(await onSweepSepolia());
    } catch {
      setErrorText(ko ? 'Sepolia 자산 반납(0x88)에 실패했습니다.' : 'Sepolia return sweep (0x88) failed.');
    } finally {
      setBusy(false);
    }
  }

  async function sweepBtc() {
    if (!onSweepBtc || busy) return;
    setBusy(true);
    setErrorText('');
    try {
      setBtcSweepTx(await onSweepBtc());
    } catch {
      setErrorText(ko ? 'Bitcoin 자산 반납(0x89)에 실패했습니다.' : 'Bitcoin PSBT return sweep (0x89) failed.');
    } finally {
      setBusy(false);
    }
  }

  return (
    <View style={styles.root} testID="trip-end-return-screen">
      <Card tone="green">
        <View style={styles.heroHead}>
          <Text accessibilityRole="header" style={styles.heroTitle}>
            {ko ? '출국 전 잔액 전액 반납 · 역환전' : 'Trip-End Full Return & Reverse Swap'}
          </Text>
          <Chip label={modeBadgeLabel} tone={modeBadgeTone} />
        </View>
        <Text style={styles.heroSub}>
          {ko
            ? '남은 KRWC를 원래 등록한 Sepolia USDC 주소로 전액 역환전하고, 대여 기기는 안전하게 공장 초기화합니다.'
            : 'Convert leftover KRWC back to Sepolia USDC to your registered return address, and wipe rental devices cleanly.'}
        </Text>
      </Card>

      {!!modeWarningText && (
        <View style={styles.stopBox} accessibilityRole="alert" testID="trip-return-mode-warning">
          <Text style={styles.stopText}>{modeWarningText}</Text>
        </View>
      )}

      {/* Step 1: Pre-Return Check & Balances */}
      <Card testID="trip-return-step1">
        <Text style={type.section}>{ko ? '1. 미결 주문 및 잔액 점검' : '1. Pre-Return & Balance Check'}</Text>
        <Row
          label={ko ? '진행 중인 에스크로 주문' : 'Open escrow orders'}
          value={blockedByOrders ? (ko ? `${openOrderCount}건 (반납 불가)` : `${openOrderCount} open (blocked)`) : ko ? '0건 · 반납 가능' : '0 · Clear'}
        />
        <Row label={ko ? '남은 StableNet KRWC' : 'Remaining StableNet KRWC'} value={formatWonHundredths(remainingWonHundredths, language)} />
        {!!sepoliaBalanceText && <Row label="Sepolia (0x88)" value={sepoliaBalanceText} />}
        {!!btcBalanceText && <Row label="Bitcoin Signet (0x89)" value={btcBalanceText} />}
        <Text style={type.small}>{ko ? '반환받을 Sepolia 주소 (0x7a 등록됨)' : 'Registered Sepolia return address (0x7a)'}</Text>
        <Text selectable style={styles.mono}>
          {returnBeneficiaryAddress}
        </Text>

        {blockedByOrders && (
          <View style={styles.stopBox} testID="trip-return-blocked-orders">
            <Text style={styles.stopText}>
              {ko
                ? `끝나지 않은 주문 ${openOrderCount}건이 있습니다. 수령 확인 또는 환불이 끝난 뒤 전액 반납할 수 있습니다.`
                : `${openOrderCount} open escrow order(s) remain. Complete or refund them before sweeping the wallet.`}
            </Text>
            {onOpenOrders && (
              <KitButton label={ko ? '진행 중인 주문 확인' : 'View Open Orders'} run={onOpenOrders} variant="secondary" />
            )}
          </View>
        )}

        {!blockedByOrders && !quote && remainingWonHundredths > 0n && (
          <KitButton
            label={busy ? (ko ? '역환전 견적 조회 중...' : 'Requesting Reverse Quote...') : ko ? '잔액 전액 역환전 견적 받기' : 'Get Reverse-Swap Quote'}
            run={() => {
              requestReverseQuote().catch(() => {});
            }}
            disabled={busy || !canQuote}
          />
        )}

        {!blockedByOrders && !!sepoliaBalanceText && onSweepSepolia && !sepoliaSweepTx && (
          <KitButton
            label={ko ? 'Sepolia 잔액 반납 (0x88)' : 'Sweep Sepolia Balance (0x88)'}
            run={() => {
              sweepSepolia().catch(() => {});
            }}
            disabled={busy}
            variant="secondary"
          />
        )}
        {!!sepoliaSweepTx && <Row label="Sepolia 0x88 Tx" value={sepoliaSweepTx} />}

        {!blockedByOrders && !!btcBalanceText && onSweepBtc && !btcSweepTx && (
          <KitButton
            label={ko ? 'Bitcoin 잔액 반납 (0x89)' : 'Sweep Bitcoin Balance (0x89)'}
            run={() => {
              sweepBtc().catch(() => {});
            }}
            disabled={busy}
            variant="secondary"
          />
        )}
        {!!btcSweepTx && <Row label="BTC 0x89 Tx" value={btcSweepTx} />}
      </Card>

      {(telemetry || telemetryFrame) && (
        <BoardHardwareMirror telemetry={telemetry} telemetryFrame={telemetryFrame} language={language} />
      )}

      {!!errorText && (
        <View style={styles.stopBox} accessibilityRole="alert" testID="trip-return-error">
          <Text style={styles.stopText}>{errorText}</Text>
        </View>
      )}

      {/* Step 2 & 3: Reverse-Swap Quote + Hardware 0x87 Approval */}
      {quote && (
        <Card testID="trip-return-quote-card">
          <Text style={type.section}>{ko ? '2. 역환전 견적 및 하드월렛 승인 (0x87)' : '2. Reverse Quote & 0x87 Board Approval'}</Text>
          <Row label={ko ? '반납할 KRWC' : 'KRWC to return'} value={formatWonHundredths(quote.quote.wonAmount, language)} />
          <Row label={ko ? '돌려받을 Sepolia USDC' : 'Sepolia USDC to receive'} value={formatUsdcUnits(quote.quote.usdcAmount)} />
          <Row label={ko ? '적용 환율' : 'Reverse FX rate'} value={formatFxRate(quote.rate)} />
          <Row label="WonReturnVault" value={`${quote.returnVaultAddr.slice(0, 10)}…${quote.returnVaultAddr.slice(-6)}`} />

          <View style={styles.promptBox} testID="trip-return-hw-prompt">
            <Text style={styles.promptTitle}>
              {isLocked
                ? ko
                  ? 'PIN 잠금 반납 전용 안내 (SW1 단독)'
                  : 'PIN-Locked Safe Return (SW1 Only)'
                : ko
                  ? '하드월렛 물리 승인 안내 (SW1 + PIN)'
                  : 'Hardware Approval Guide (SW1 + PIN)'}
            </Text>
            <Text style={styles.promptBody}>{hwPrompt}</Text>
          </View>

          {!reverseStatus && (
            <KitButton
              label={
                awaitingBoard
                  ? ko
                    ? '보드 SW1 승인 대기 중...'
                    : 'Waiting for Board SW1...'
                  : ko
                    ? '보드 0x87 반납 서명 및 역환전 실행'
                    : 'Sign 0x87 Return & Submit Reverse Swap'
              }
              run={() => {
                signAndSubmitReverse().catch(() => {});
              }}
              disabled={busy}
            />
          )}
        </Card>
      )}

      {/* Reverse Swap Live Status */}
      {reverseStatus && (
        <Card testID="trip-return-progress-card">
          <Text style={type.section}>{ko ? '3. Sepolia USDC 반환 현황' : '3. Sepolia USDC Redemption Progress'}</Text>
          <View style={styles.stepList}>
            {REVERSE_STEPS.map((step, index) => {
              const done = stepIdx >= index;
              return (
                <View key={step.key} style={styles.stepRow}>
                  <View style={[styles.stepDot, done && styles.stepDotDone]} />
                  <Text style={[styles.stepLabel, done && styles.stepLabelDone]}>
                    {ko ? step.ko : step.en}
                  </Text>
                </View>
              );
            })}
          </View>
          {!!reverseStatus.txHash8283 && (
            <Row label="StableNet Vault Tx" value={`${reverseStatus.txHash8283.slice(0, 10)}…${reverseStatus.txHash8283.slice(-6)}`} />
          )}
          {!!reverseStatus.txHash11155111 && (
            <Row label="Sepolia USDC Tx" value={`${reverseStatus.txHash11155111.slice(0, 10)}…${reverseStatus.txHash11155111.slice(-6)}`} />
          )}
          {usdcArrived ? (
            <View style={styles.doneBox} testID="trip-return-usdc-arrived">
              <Text style={styles.doneText}>
                {ko
                  ? `${formatUsdcUnits(reverseStatus.usdcAmount)}가 원래 Sepolia 지갑으로 안전하게 반환되었습니다!`
                  : `${formatUsdcUnits(reverseStatus.usdcAmount)} safely returned to your Sepolia wallet!`}
              </Text>
            </View>
          ) : (
            <KitButton
              label={ko ? '반환 상태 새로고침' : 'Refresh Redemption Status'}
              run={() => {
                refreshReverseStatus().catch(() => {});
              }}
              disabled={busy}
              variant="secondary"
            />
          )}
        </Card>
      )}

      {/* Step 4: Rental Mode 0x8d Factory Zeroization Wipe + Wipe Attestation */}
      {readyForRentalWipe && performRentalWipe && (
        <Card testID="trip-return-wipe-card">
          <Text style={type.section}>{ko ? '4. 대여 기기 공장 초기화 (0x8d)' : '4. Rental Device Factory Zeroization (0x8d)'}</Text>
          <Text style={type.body}>
            {ko
              ? '잔액 반납이 완료되었습니다. 운영자 초기화 승인 번들을 적용해 대여 보드의 시드와 키를 소거하고, 생성된 128B 증명을 운영자 콘솔에 전달하세요.'
              : 'All funds are returned. Apply the operator wipe authorization bundle to zeroize your rental board and hand off the signed 128B attestation.'}
          </Text>
          {rentalWipeHeader}
          <KitButton
            label={busy ? (ko ? '보안 소거 실행 중...' : 'Zeroizing Device...') : ko ? '대여 기기 보안 소거(0x8d) 실행' : 'Execute 0x8d Factory Zeroization'}
            run={() => {
              runRentalWipe().catch(() => {});
            }}
            disabled={busy}
          />
        </Card>
      )}

      {wipeVerified && wipeAttestation && (
        <Card testID="trip-return-wipe-verified">
          <View style={styles.heroHead}>
            <Text style={type.section}>{ko ? '공장 초기화 증명 확인 완료' : 'Factory Zeroization Attestation Verified'}</Text>
            <Chip label={ko ? '완전 소거됨 · Factory' : 'Zeroized · Factory'} tone="ok" />
          </View>
          <Row label="HW UID" value={bytesToHex(wipeAttestation.hwUid, false).slice(0, 16) + '…'} />
          <Row label={ko ? '대여 세대' : 'Rental generation'} value={wipeAttestation.rentalGen.toString()} />
          <Row label={ko ? '이전 시드 해시' : 'Prev seed digest'} value={bytesToHex(wipeAttestation.prevSeedDigest, false).slice(0, 16) + '…'} />
          <Row label={ko ? '기기 서명' : 'Device signature'} value={`${bytesToHex(wipeAttestation.signature, false).slice(0, 16)}… (64B)`} />
          {!!(wipeHandoffBundle?.wipeAttestationHex || wipeAttestationHex) && (
            <>
              <Text style={type.small}>
                {ko ? '128B 공장 초기화 증명 (운영자 콘솔 제출용)' : '128B Wipe Attestation Hex (for Operator Console)'}
              </Text>
              <Text selectable style={styles.mono} testID="trip-return-wipe-attestation-hex">
                {wipeHandoffBundle?.wipeAttestationHex ?? wipeAttestationHex}
              </Text>
            </>
          )}
          {wipeHandoffBundle && (
            <>
              <Text style={type.small}>
                {ko ? '운영자 반납 종료 번들 (JSON)' : 'Operator Return Closure Bundle (JSON)'}
              </Text>
              <Text selectable style={styles.mono} testID="trip-return-wipe-bundle-json">
                {JSON.stringify(wipeHandoffBundle, null, 2)}
              </Text>
              {onCopyAttestation && (
                <KitButton
                  label={ko ? '초기화 증명 번들 복사' : 'Copy Wipe Attestation Bundle'}
                  run={() => onCopyAttestation(JSON.stringify(wipeHandoffBundle))}
                  variant="secondary"
                />
              )}
            </>
          )}
        </Card>
      )}

      {/* Warm Farewell & Trip Recap Shortcut */}
      {(usdcArrived || wipeVerified) && (
        <Card style={styles.recapCard} testID="trip-return-farewell">
          <Text style={type.section}>{ko ? '한국 여행을 함께해 주셔서 감사합니다!' : 'Thank You for Visiting Korea!'}</Text>
          <Text style={type.body}>
            {ko
              ? '남은 잔액 정리와 안전한 반납이 마무리되었습니다. 이번 한국 여행의 발자취와 Tax-Free 절약 기록을 여행 리캡 카드로 간직해 보세요.'
              : 'Your trip-end return is complete. Relive your Korea route, favorite stops, and Tax-Free savings in your Trip Memory Card.'}
          </Text>
          {onOpenRecap && (
            <KitButton
              label={ko ? '한국 여행 리캡 보기' : 'View Korea Trip Recap'}
              run={onOpenRecap}
            />
          )}
        </Card>
      )}

      {onBack && <KitButton label={ko ? '돌아가기' : 'Back'} run={onBack} variant="secondary" disabled={busy} />}
    </View>
  );
}

const styles = StyleSheet.create({
  root: {gap: space.m},
  heroHead: {flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 8},
  heroTitle: {fontFamily: font, fontSize: 19, fontWeight: '800', color: '#ffffff', flexShrink: 1},
  heroSub: {fontFamily: font, fontSize: 14, lineHeight: 20, color: color.onGreenSoft},
  mono: {fontFamily: 'monospace', fontSize: 13, color: color.ink, backgroundColor: color.ground, padding: 8, borderRadius: radius.s},
  stopBox: {backgroundColor: color.dangerBg, borderRadius: radius.m, padding: 12, gap: 8},
  stopText: {fontFamily: font, fontSize: 14, color: color.danger, lineHeight: 20},
  promptBox: {backgroundColor: color.amberBg, borderRadius: radius.m, padding: 12, gap: 4},
  promptTitle: {fontFamily: font, fontSize: 14, fontWeight: '800', color: '#5a3b05'},
  promptBody: {fontFamily: font, fontSize: 14, lineHeight: 20, color: color.ink},
  stepList: {gap: 8, paddingVertical: 4},
  stepRow: {flexDirection: 'row', alignItems: 'center', gap: 10},
  stepDot: {width: 12, height: 12, borderRadius: 6, backgroundColor: color.line},
  stepDotDone: {backgroundColor: color.green},
  stepLabel: {fontFamily: font, fontSize: 14, color: color.mute},
  stepLabelDone: {color: color.ink, fontWeight: '700'},
  doneBox: {backgroundColor: color.mintSoft, borderRadius: radius.m, padding: 12},
  doneText: {fontFamily: font, fontSize: 14, fontWeight: '700', color: color.deep, lineHeight: 20},
  recapCard: {backgroundColor: color.mintSoft, borderColor: color.green},
});
