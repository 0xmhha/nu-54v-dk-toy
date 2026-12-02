import React, {useMemo, useState} from 'react';
import {Pressable, StyleSheet, Text, TextInput, View} from 'react-native';
import {Card, Chip, KitButton, Row} from '../ui/kit.tsx';
import {color, font, inputPlaceholder, radius, space, type} from '../ui/theme.ts';
import {
  boardConfirmationWords,
  exchangeErrorMessage,
  formatFxRate,
  formatUsdcUnits,
  formatWonHundredths,
  isFastPathEligible,
  isValidEvmAddress,
  parseUsdcInputToUnits,
  parseWholeWonInputToUnits,
  type ExchangeClient,
  type ExchangeStatusResponse,
  type ForwardQuoteResponse,
  type ForwardSwapState,
} from './exchangeClient.ts';

export type ChargeSwapScreenProps = {
  /** Verified StableNet 8283 board address receiving KRWC. */
  boardAddress: string;
  /** Default Sepolia 11155111 payer wallet address holding USDC. */
  defaultPayerAddress?: string;
  /** Exchange HTTP client. */
  client: ExchangeClient;
  /** Signs the EIP-3009 ReceiveWithAuthorization payload for ChargeDeposit on Sepolia (returns 0x + 65B sig). */
  signForwardAuthorization: (quote: ForwardQuoteResponse) => Promise<string>;
  /** Called once KRWC arrives (`won_paid` or `completed`). */
  onCompleted?: (status: ExchangeStatusResponse) => void;
  onBack?: () => void;
  language?: 'ko' | 'en';
};

const FORWARD_STEPS: {key: ForwardSwapState; ko: string; en: string}[] = [
  {key: 'quoted', ko: '견적 확정', en: 'Quoted'},
  {key: 'deposited', ko: 'Sepolia USDC 예치', en: 'Sepolia USDC Deposited'},
  {key: 'witnessed', ko: '독립 검증 완료', en: 'Witness Verified'},
  {key: 'won_paid', ko: 'WonPool KRWC 지급', en: 'WonPool.pay Sent'},
  {key: 'completed', ko: 'KRWC 도착 완료', en: 'KRWC Arrived'},
];

function forwardStepIndex(state?: ForwardSwapState): number {
  if (!state) return -1;
  if (state === 'completed') return 4;
  if (state === 'won_paid') return 3;
  if (state === 'witnessed') return 2;
  if (state === 'deposited') return 1;
  return 0;
}

const USDC_PRESETS = ['10', '25', '35', '100'] as const;
const KRW_PRESETS = ['20000', '50000', '100000'] as const;

export function ChargeSwapScreen({
  boardAddress,
  defaultPayerAddress = '',
  client,
  signForwardAuthorization,
  onCompleted,
  onBack,
  language = 'ko',
}: ChargeSwapScreenProps) {
  const ko = language === 'ko';
  const [inputMode, setInputMode] = useState<'usdc' | 'krw'>('usdc');
  const [amountInput, setAmountInput] = useState('25');
  const [payerAddress, setPayerAddress] = useState(defaultPayerAddress);
  const [quote, setQuote] = useState<ForwardQuoteResponse>();
  const [swapStatus, setSwapStatus] = useState<ExchangeStatusResponse>();
  const [busy, setBusy] = useState(false);
  const [errorText, setErrorText] = useState('');

  const confirmationWords = useMemo(() => boardConfirmationWords(boardAddress), [boardAddress]);
  const parsedUsdc = inputMode === 'usdc' ? parseUsdcInputToUnits(amountInput) : undefined;
  const parsedWon = inputMode === 'krw' ? parseWholeWonInputToUnits(amountInput) : undefined;
  const inputValid = (inputMode === 'usdc' ? parsedUsdc !== undefined : parsedWon !== undefined) && isValidEvmAddress(payerAddress) && isValidEvmAddress(boardAddress);

  const quotedWon = quote ? BigInt(quote.quote.wonAmount) : undefined;
  const fastPath = quotedWon !== undefined ? isFastPathEligible(quotedWon) : false;
  const currentState = swapStatus?.state as ForwardSwapState | undefined;
  const stepIdx = forwardStepIndex(currentState);
  const finished = currentState === 'won_paid' || currentState === 'completed';

  async function requestQuote() {
    if (!inputValid || busy) return;
    setBusy(true);
    setErrorText('');
    setSwapStatus(undefined);
    try {
      const req =
        inputMode === 'usdc'
          ? {board: boardAddress.trim(), payer: payerAddress.trim(), usdcAmount: parsedUsdc!.toString()}
          : {board: boardAddress.trim(), payer: payerAddress.trim(), wonAmount: parsedWon!.toString()};
      const res = await client.quoteForward(req);
      setQuote(res);
    } catch (err) {
      setQuote(undefined);
      setErrorText(exchangeErrorMessage(err, language));
    } finally {
      setBusy(false);
    }
  }

  async function signAndSubmit() {
    if (!quote || busy) return;
    setBusy(true);
    setErrorText('');
    try {
      const authorization = await signForwardAuthorization(quote);
      const submitted = await client.submitForward({
        depositId: quote.depositId,
        authorization,
        fast: fastPath,
      });
      const next: ExchangeStatusResponse = {
        state: submitted.state,
        depositId: submitted.depositId,
        usdcAmount: submitted.usdcAmount,
        wonAmount: submitted.wonAmount,
        rate: submitted.rate,
        txHash11155111: submitted.txHash11155111,
        txHash8283: submitted.txHash8283,
        errorReason: submitted.errorReason,
      };
      setSwapStatus(next);
      if (submitted.state === 'won_paid' || submitted.state === 'completed') {
        onCompleted?.(next);
      }
    } catch (err) {
      setErrorText(exchangeErrorMessage(err, language));
    } finally {
      setBusy(false);
    }
  }

  async function refreshStatus() {
    const id = swapStatus?.depositId ?? quote?.depositId;
    if (!id || busy) return;
    setBusy(true);
    setErrorText('');
    try {
      const latest = await client.getStatus(id);
      setSwapStatus(latest);
      if (latest.state === 'won_paid' || latest.state === 'completed') {
        onCompleted?.(latest);
      }
    } catch (err) {
      setErrorText(exchangeErrorMessage(err, language));
    } finally {
      setBusy(false);
    }
  }

  return (
    <View style={styles.root} testID="charge-swap-screen">
      <Card tone="green">
        <Text accessibilityRole="header" style={styles.heroTitle}>
          {ko ? 'Sepolia USDC → StableNet KRWC 충전' : 'Charge Sepolia USDC → StableNet KRWC'}
        </Text>
        <Text style={styles.heroSub}>
          {ko
            ? '보드의 검증된 StableNet 주소로 KRWC를 수수료 0원으로 충전합니다.'
            : 'Top up KRWC onto your verified StableNet board address with 0 KRW fee.'}
        </Text>
      </Card>

      {/* Target Verified Board & Confirmation Words */}
      <Card>
        <Text style={type.label}>{ko ? '입금 대상 보드 주소 (검증됨)' : 'Verified Target Board Address'}</Text>
        <Text selectable style={styles.mono} testID="charge-board-addr">
          {boardAddress}
        </Text>
        <View style={styles.wordsRow} testID="charge-confirm-words">
          <Text style={type.small}>{ko ? '확인 단어' : 'Confirmation words'}</Text>
          <Chip label={confirmationWords} tone="ok" />
        </View>
      </Card>

      {/* Payer & Amount Input */}
      <Card>
        <Text style={type.label}>{ko ? '출금할 Sepolia USDC 지갑 주소' : 'Sepolia USDC Payer Address'}</Text>
        <TextInput
          accessibilityLabel={ko ? 'Sepolia 지갑 주소' : 'Sepolia payer address'}
          placeholder="0x..."
          placeholderTextColor={inputPlaceholder}
          value={payerAddress}
          onChangeText={val => {
            setPayerAddress(val);
            setQuote(undefined);
            setSwapStatus(undefined);
          }}
          style={styles.input}
          autoCapitalize="none"
          autoCorrect={false}
          maxLength={42}
          editable={!busy}
        />

        <View style={styles.modeRow}>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={ko ? 'USDC 기준 입력' : 'Enter in USDC'}
            onPress={() => {
              setInputMode('usdc');
              setAmountInput('25');
              setQuote(undefined);
            }}
            style={[styles.modePill, inputMode === 'usdc' && styles.modePillOn]}
          >
            <Text style={[styles.modeText, inputMode === 'usdc' && styles.modeTextOn]}>
              {ko ? 'USDC 기준 입력' : 'Input USDC'}
            </Text>
          </Pressable>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={ko ? 'KRWC 기준 입력' : 'Enter in KRWC'}
            onPress={() => {
              setInputMode('krw');
              setAmountInput('50000');
              setQuote(undefined);
            }}
            style={[styles.modePill, inputMode === 'krw' && styles.modePillOn]}
          >
            <Text style={[styles.modeText, inputMode === 'krw' && styles.modeTextOn]}>
              {ko ? 'KRWC 기준 입력' : 'Input KRWC'}
            </Text>
          </Pressable>
        </View>

        <TextInput
          accessibilityLabel={inputMode === 'usdc' ? (ko ? '충전할 USDC 금액' : 'USDC amount') : ko ? '원하는 KRWC 금액' : 'Desired KRWC amount'}
          placeholder={inputMode === 'usdc' ? '25' : '50000'}
          placeholderTextColor={inputPlaceholder}
          keyboardType="decimal-pad"
          value={amountInput}
          onChangeText={val => {
            setAmountInput(val);
            setQuote(undefined);
          }}
          style={styles.input}
          editable={!busy}
        />

        <View style={styles.presetRow}>
          {(inputMode === 'usdc' ? USDC_PRESETS : KRW_PRESETS).map(preset => (
            <Pressable
              key={preset}
              accessibilityRole="button"
              accessibilityLabel={inputMode === 'usdc' ? `${preset} USDC` : `${Number(preset).toLocaleString('en-US')}원`}
              onPress={() => {
                setAmountInput(preset);
                setQuote(undefined);
              }}
              style={styles.presetChip}
            >
              <Text style={styles.presetText}>
                {inputMode === 'usdc' ? `${preset} USDC` : `${Number(preset).toLocaleString('en-US')}원`}
              </Text>
            </Pressable>
          ))}
        </View>

        <KitButton
          label={busy && !quote ? (ko ? '견적 조회 중...' : 'Fetching Quote...') : ko ? '실시간 환율 견적 받기' : 'Get Live FX Quote'}
          run={() => {
            requestQuote().catch(() => {});
          }}
          disabled={busy || !inputValid}
        />
      </Card>

      {!!errorText && (
        <View style={styles.errorBox} accessibilityRole="alert" testID="charge-swap-error">
          <Text style={styles.errorText}>{errorText}</Text>
        </View>
      )}

      {/* Quoted FX Details + Fast vs Final Path */}
      {quote && (
        <Card testID="charge-quote-card">
          <View style={styles.quoteHead}>
            <Text style={type.section}>{ko ? '환전 견적 확인' : 'Exchange Quote'}</Text>
            <Chip
              label={
                fastPath
                  ? ko
                    ? '빠른 경로 · 약 4분'
                    : 'Fast-path · ~4 min'
                  : ko
                    ? '최종 확정 경로 · 약 20분'
                    : 'Finality path · ~20 min'
              }
              tone={fastPath ? 'ok' : 'wait'}
            />
          </View>
          <Row label={ko ? '보낼 금액' : 'You pay'} value={formatUsdcUnits(quote.quote.usdcAmount)} />
          <Row label={ko ? '받을 금액 (KRWC)' : 'You receive (KRWC)'} value={formatWonHundredths(quote.quote.wonAmount, language)} />
          <Row label={ko ? '적용 환율' : 'Live FX rate'} value={formatFxRate(quote.rate)} />
          <Row label={ko ? '환전 수수료' : 'Exchange fee'} value={formatWonHundredths(quote.quote.feeWon, language)} />
          <Row
            label={ko ? '예상 도착 시간' : 'Estimated arrival'}
            value={
              fastPath
                ? ko
                  ? '약 4분 (50,000원 이하 빠른 정산)'
                  : '~4 minutes (fast-path <= 50,000 KRW)'
                : ko
                  ? '약 20분 (Sepolia 최종 확정 후 지급)'
                  : '~20 minutes (Sepolia finality)'
            }
          />
          <Text style={type.small}>
            {`${ko ? '견적 만료' : 'Quote expires'}: ${new Date(quote.expiresAt * 1000).toLocaleTimeString()}`}
          </Text>

          {!swapStatus && (
            <KitButton
              label={busy ? (ko ? 'EIP-3009 서명 및 제출 중...' : 'Signing & Submitting...') : ko ? 'EIP-3009 서명 후 충전 시작' : 'Sign EIP-3009 & Deposit'}
              run={() => {
                signAndSubmit().catch(() => {});
              }}
              disabled={busy}
            />
          )}
        </Card>
      )}

      {/* Live Progress Tracker */}
      {swapStatus && (
        <Card testID="charge-progress-card">
          <Text style={type.section}>{ko ? '충전 진행 현황' : 'Swap Settlement Progress'}</Text>
          <View style={styles.stepList}>
            {FORWARD_STEPS.map((step, index) => {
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
          {!!swapStatus.txHash11155111 && (
            <Row label="Sepolia Tx" value={`${swapStatus.txHash11155111.slice(0, 10)}…${swapStatus.txHash11155111.slice(-6)}`} />
          )}
          {!!swapStatus.txHash8283 && (
            <Row label="StableNet Tx" value={`${swapStatus.txHash8283.slice(0, 10)}…${swapStatus.txHash8283.slice(-6)}`} />
          )}
          {finished ? (
            <View style={styles.doneBanner} testID="charge-done-banner">
              <Text style={styles.doneText}>
                {ko
                  ? `${formatWonHundredths(swapStatus.wonAmount, 'ko')} KRWC가 보드 주소에 도착했습니다! 이제 가맹점에서 바로 결제할 수 있습니다.`
                  : `${formatWonHundredths(swapStatus.wonAmount, 'en')} KRWC arrived on your board! Ready to spend.`}
              </Text>
            </View>
          ) : (
            <KitButton
              label={ko ? '진행 상태 새로고침' : 'Refresh Settlement Status'}
              run={() => {
                refreshStatus().catch(() => {});
              }}
              disabled={busy}
              variant="secondary"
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
  heroTitle: {fontFamily: font, fontSize: 20, fontWeight: '800', color: '#ffffff'},
  heroSub: {fontFamily: font, fontSize: 14, lineHeight: 20, color: color.onGreenSoft},
  mono: {fontFamily: 'monospace', fontSize: 13, color: color.ink, backgroundColor: color.ground, padding: 8, borderRadius: radius.s},
  wordsRow: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', marginTop: 4},
  modeRow: {flexDirection: 'row', gap: space.s, marginTop: 4},
  modePill: {
    flex: 1,
    paddingVertical: 10,
    borderRadius: radius.m,
    borderWidth: 1,
    borderColor: color.line,
    backgroundColor: color.ground,
    alignItems: 'center',
  },
  modePillOn: {backgroundColor: color.green, borderColor: color.green},
  modeText: {fontFamily: font, fontSize: 14, fontWeight: '700', color: color.ink},
  modeTextOn: {color: '#ffffff'},
  input: {
    fontFamily: font,
    fontSize: 16,
    borderWidth: 1,
    borderColor: '#8fa497',
    borderRadius: radius.m,
    padding: 12,
    minHeight: 48,
    color: color.ink,
    backgroundColor: color.sheet,
  },
  presetRow: {flexDirection: 'row', flexWrap: 'wrap', gap: 8},
  presetChip: {
    backgroundColor: color.mintSoft,
    borderRadius: radius.pill,
    paddingHorizontal: 12,
    paddingVertical: 7,
  },
  presetText: {fontFamily: font, fontSize: 13, fontWeight: '700', color: color.deep},
  quoteHead: {flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 8},
  errorBox: {backgroundColor: color.dangerBg, borderRadius: radius.m, padding: 12},
  errorText: {fontFamily: font, fontSize: 14, color: color.danger, lineHeight: 20},
  stepList: {gap: 8, paddingVertical: 4},
  stepRow: {flexDirection: 'row', alignItems: 'center', gap: 10},
  stepDot: {width: 12, height: 12, borderRadius: 6, backgroundColor: color.line},
  stepDotDone: {backgroundColor: color.green},
  stepLabel: {fontFamily: font, fontSize: 14, color: color.mute},
  stepLabelDone: {color: color.ink, fontWeight: '700'},
  doneBanner: {backgroundColor: color.mintSoft, borderRadius: radius.m, padding: 12},
  doneText: {fontFamily: font, fontSize: 14, fontWeight: '700', color: color.deep, lineHeight: 20},
});
