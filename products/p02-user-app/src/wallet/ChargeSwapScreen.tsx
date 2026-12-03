import React, {useMemo, useState} from 'react';
import {Pressable, StyleSheet, Text, TextInput, View} from 'react-native';
import {keccak_256} from '@noble/hashes/sha3';
import {bigToBytes, bytesToHex, concat, hexToBytes, recoverSigner, utf8Encode} from '@nu54/protocol';
import {Card, Chip, KitButton, Row} from '../ui/kit.tsx';
import {color, font, inputPlaceholder, radius, space, type} from '../ui/theme.ts';
import {
  boardConfirmationWords,
  ExchangeError,
  exchangeErrorMessage,
  formatFxRate,
  formatUsdcUnits,
  formatWonHundredths,
  isFastPathEligible,
  isValidEvmAddress,
  isValidHex32,
  parseUsdcInputToUnits,
  parseWholeWonInputToUnits,
  resolveForwardEip712Meta,
  type ExchangeClient,
  type ExchangeStatusResponse,
  type ForwardQuoteResponse,
  type ForwardSwapState,
  type SafeForwardEip712Meta,
} from './exchangeClient.ts';
import {CHAIN_CODE, CHAIN_SPECS} from './hwV2Wire.ts';

export interface ExternalForwardTypedData {
  domain: {name: string; version: string; chainId: number; verifyingContract: `0x${string}`};
  types: {
    EIP712Domain: readonly {name: string; type: string}[];
    ReceiveWithAuthorization: readonly {name: string; type: string}[];
  };
  primaryType: 'ReceiveWithAuthorization';
  message: {
    from: `0x${string}`;
    to: `0x${string}`;
    value: string;
    validAfter: string;
    validBefore: string;
    nonce: `0x${string}`;
  };
}

export type ExternalForwardSigner = (
  quote: ForwardQuoteResponse,
  typedData: ExternalForwardTypedData,
) => Promise<`0x${string}`>;

export interface WalletConnectTypedDataTransport {
  request(args: {
    method: 'eth_signTypedData_v4';
    params: readonly [string, string];
    chainId: string;
  }): Promise<unknown>;
}

const EIP712_DOMAIN_FIELDS = [
  {name: 'name', type: 'string'},
  {name: 'version', type: 'string'},
  {name: 'chainId', type: 'uint256'},
  {name: 'verifyingContract', type: 'address'},
] as const;

const RECEIVE_WITH_AUTHORIZATION_FIELDS = [
  {name: 'from', type: 'address'},
  {name: 'to', type: 'address'},
  {name: 'value', type: 'uint256'},
  {name: 'validAfter', type: 'uint256'},
  {name: 'validBefore', type: 'uint256'},
  {name: 'nonce', type: 'bytes32'},
] as const;

const EIP712_DOMAIN_TYPEHASH = keccak_256(
  utf8Encode('EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)'),
);
const RECEIVE_WITH_AUTHORIZATION_TYPEHASH = keccak_256(
  utf8Encode(
    'ReceiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)',
  ),
);

function padAddress32(addrHex: string): Uint8Array {
  const raw = hexToBytes(addrHex);
  if (raw.length !== 20) {
    throw new ExchangeError(400, 'BAD_REQUEST', 'Invalid EVM address in forward quote');
  }
  const out = new Uint8Array(32);
  out.set(raw, 12);
  return out;
}

function padBytes32(hex: string): Uint8Array {
  const raw = hexToBytes(hex);
  if (raw.length !== 32) {
    throw new ExchangeError(400, 'BAD_REQUEST', 'Invalid bytes32 nonce in forward quote');
  }
  return raw;
}

/**
 * Builds the canonical EIP-712 `ReceiveWithAuthorization` typed-data payload for Sepolia USDC -> ChargeDeposit
 * using validated server-supplied domain metadata (`usdcTokenName`, `usdcTokenVersion`) when provided.
 */
export function buildForwardReceiveAuthorizationTypedData(
  quote: ForwardQuoteResponse,
  fallbackMeta?: Partial<SafeForwardEip712Meta>,
): ExternalForwardTypedData {
  const meta = resolveForwardEip712Meta(quote, fallbackMeta);
  if (
    !isValidEvmAddress(quote.usdcAddr) ||
    !isValidEvmAddress(quote.quote.payer) ||
    !isValidEvmAddress(quote.chargeDepositAddr) ||
    !isValidHex32(quote.depositId)
  ) {
    throw new ExchangeError(400, 'BAD_REQUEST', 'Invalid forward quote addresses or depositId');
  }
  const usdcAmountStr = quote.quote.usdcAmount.trim();
  if (!/^[0-9]+$/.test(usdcAmountStr)) {
    throw new ExchangeError(400, 'BAD_REQUEST', 'Invalid forward quote usdcAmount');
  }
  if (!Number.isSafeInteger(quote.expiresAt) || quote.expiresAt <= 0) {
    throw new ExchangeError(400, 'BAD_REQUEST', 'Invalid forward quote expiresAt');
  }

  return {
    domain: {
      name: meta.tokenName,
      version: meta.tokenVersion,
      chainId: Number(CHAIN_SPECS[CHAIN_CODE.ETHEREUM_SEPOLIA].chainId),
      verifyingContract: quote.usdcAddr.trim().toLowerCase() as `0x${string}`,
    },
    types: {
      EIP712Domain: EIP712_DOMAIN_FIELDS,
      ReceiveWithAuthorization: RECEIVE_WITH_AUTHORIZATION_FIELDS,
    },
    primaryType: 'ReceiveWithAuthorization',
    message: {
      from: quote.quote.payer.trim().toLowerCase() as `0x${string}`,
      to: quote.chargeDepositAddr.trim().toLowerCase() as `0x${string}`,
      value: usdcAmountStr,
      validAfter: '0',
      validBefore: String(quote.expiresAt),
      nonce: quote.depositId.trim().toLowerCase() as `0x${string}`,
    },
  };
}

/** Computes the 32-byte EIP-712 signing digest for a forward Sepolia `ReceiveWithAuthorization`. */
export function forwardReceiveAuthorizationDigest(
  quote: ForwardQuoteResponse,
  typedData?: ExternalForwardTypedData,
  fallbackMeta?: Partial<SafeForwardEip712Meta>,
): Uint8Array {
  const td = typedData ?? buildForwardReceiveAuthorizationTypedData(quote, fallbackMeta);
  const domainSeparator = keccak_256(
    concat(
      EIP712_DOMAIN_TYPEHASH,
      keccak_256(utf8Encode(td.domain.name)),
      keccak_256(utf8Encode(td.domain.version)),
      bigToBytes(BigInt(td.domain.chainId), 32),
      padAddress32(td.domain.verifyingContract),
    ),
  );
  const structHash = keccak_256(
    concat(
      RECEIVE_WITH_AUTHORIZATION_TYPEHASH,
      padAddress32(td.message.from),
      padAddress32(td.message.to),
      bigToBytes(BigInt(td.message.value), 32),
      bigToBytes(BigInt(td.message.validAfter), 32),
      bigToBytes(BigInt(td.message.validBefore), 32),
      padBytes32(td.message.nonce),
    ),
  );
  return keccak_256(concat(Uint8Array.of(0x19, 0x01), domainSeparator, structHash));
}

/**
 * Verifies that `signatureHex` is a valid 65-byte secp256k1 signature over the forward EIP-712 digest
 * and that `ecrecover(digest, sig) === quote.quote.payer` (case-insensitive). Fails closed otherwise.
 */
export function verifyForwardAuthorizationSignature(
  quote: ForwardQuoteResponse,
  signatureHex: string,
  typedData?: ExternalForwardTypedData,
): `0x${string}` {
  const trimmed = signatureHex.trim();
  if (!/^0x[0-9a-f]{130}$/i.test(trimmed)) {
    throw new ExchangeError(400, 'FORWARD_SIGNER_MISMATCH', 'Forward authorization signature must be 65 bytes');
  }
  const sigBytes = new Uint8Array(hexToBytes(trimmed));
  if (sigBytes[64] === 0 || sigBytes[64] === 1) {
    sigBytes[64] += 27;
  }
  if (sigBytes[64] !== 27 && sigBytes[64] !== 28) {
    throw new ExchangeError(400, 'FORWARD_SIGNER_MISMATCH', 'Forward authorization signature has invalid recovery byte');
  }
  const digest = forwardReceiveAuthorizationDigest(quote, typedData);
  let recovered: string;
  try {
    recovered = recoverSigner(digest, sigBytes);
  } catch {
    throw new ExchangeError(400, 'FORWARD_SIGNER_MISMATCH', 'Forward authorization signature failed recovery');
  }
  const expectedPayer = quote.quote.payer.trim().toLowerCase();
  if (recovered.toLowerCase() !== expectedPayer) {
    throw new ExchangeError(
      400,
      'FORWARD_SIGNER_MISMATCH',
      'Recovered forward authorization signer does not match quoted payer',
    );
  }
  return bytesToHex(sigBytes, true).toLowerCase() as `0x${string}`;
}

/** Adapts a WalletConnect `eth_signTypedData_v4` JSON-RPC transport to `ExternalForwardSigner`. */
export function createWalletConnectForwardSigner(
  transport: WalletConnectTypedDataTransport,
): ExternalForwardSigner {
  return async (quote, typedData) => {
    const payer = quote.quote.payer.trim().toLowerCase();
    const raw = await transport.request({
      method: 'eth_signTypedData_v4',
      params: [payer, JSON.stringify(typedData)],
      chainId: `eip155:${typedData.domain.chainId}`,
    });
    if (typeof raw !== 'string' || !/^0x[0-9a-f]{130}$/i.test(raw.trim())) {
      throw new ExchangeError(400, 'FORWARD_SIGNER_MISMATCH', 'WalletConnect returned an invalid signature');
    }
    return raw.trim().toLowerCase() as `0x${string}`;
  };
}

export type ChargeSwapScreenProps = {
  /** Verified StableNet 8283 board address receiving KRWC. */
  boardAddress: string;
  /** Default Sepolia 11155111 payer wallet address holding USDC. */
  defaultPayerAddress?: string;
  /** Exchange HTTP client. */
  client: ExchangeClient;
  /** External Sepolia wallet signer (WalletConnect eth_signTypedData_v4 or DI signer) verified via ecrecover. */
  externalForwardSigner?: ExternalForwardSigner;
  /** Optional direct authorization signer override for unit tests; externalForwardSigner takes precedence. */
  signForwardAuthorization?: (quote: ForwardQuoteResponse) => Promise<string>;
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
  externalForwardSigner,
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
  const [quoteMeta, setQuoteMeta] = useState<SafeForwardEip712Meta>();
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
  const hasSigner = Boolean(externalForwardSigner || signForwardAuthorization);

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
      const validatedMeta = resolveForwardEip712Meta(res);
      setQuote(res);
      setQuoteMeta(validatedMeta);
    } catch (err) {
      setQuote(undefined);
      setQuoteMeta(undefined);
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
      let authorization: string;
      if (externalForwardSigner) {
        const typedData = buildForwardReceiveAuthorizationTypedData(quote);
        const rawSig = await externalForwardSigner(quote, typedData);
        authorization = verifyForwardAuthorizationSignature(quote, rawSig, typedData);
      } else if (signForwardAuthorization) {
        authorization = await signForwardAuthorization(quote);
      } else {
        throw new ExchangeError(
          400,
          'FORWARD_SIGNER_REQUIRED',
          'External Sepolia wallet signer is required for forward USDC deposit',
        );
      }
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
          <Row
            label={ko ? '보낼 금액' : 'You pay'}
            value={formatUsdcUnits(quote.quote.usdcAmount, quoteMeta?.decimals)}
          />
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
          {!hasSigner && (
            <View style={styles.signerWarnBox} testID="charge-signer-required-notice">
              <Text style={styles.signerWarnText}>
                {ko
                  ? 'Sepolia USDC 출금 서명을 위한 외부 지갑(WalletConnect eth_signTypedData_v4)이 연결되지 않았습니다.'
                  : 'Connect an external Sepolia wallet signer (WalletConnect eth_signTypedData_v4) to sign this deposit.'}
              </Text>
            </View>
          )}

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
  signerWarnBox: {backgroundColor: color.amberBg, borderRadius: radius.m, padding: 10},
  signerWarnText: {fontFamily: font, fontSize: 13, color: '#5a3b05', lineHeight: 19},
});
