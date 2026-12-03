import React, {useEffect, useMemo, useState} from 'react';
import {Pressable, StyleSheet, Text, TextInput, View} from 'react-native';
import {sha256} from '@noble/hashes/sha256';
import {
  bytesToHex,
  commerceInstantTaxBreakdown,
  commerceRefundMaximumWon,
  commerceRefundMinimumWon,
  fromBase64,
  paymentToken,
  utf8Encode,
  validTouristTaxDeclaration,
  type CommercePaymentProfile,
  type CommerceSelection,
  type InstantTaxRefundPolicy,
  type TaxBreakdown,
  type TouristTaxDeclaration,
} from '@nu54/protocol';
import Http from '../specs/NativeCommerceHttp.ts';
import OwnerWallet from '../specs/NativeOwnerWallet.ts';
import {Card, Chip, Row} from '../ui/kit.tsx';
import {color, font, inputPlaceholder, radius, space, type} from '../ui/theme.ts';

const COUNTRY_PRESETS = ['US', 'JP', 'SG', 'TW', 'GB', 'FR', 'AU'] as const;

interface GlobalCryptoShape {
  crypto?: {
    getRandomValues?: (array: Uint8Array) => Uint8Array;
  };
}

/**
 * Generates a fresh 16-byte (32-hex) cryptographically random salt for a single checkout session.
 * Throws if WebCrypto CSPRNG is unavailable so no weak or fixed salt is ever used silently.
 */
export function generateCsprngSaltHex(): string {
  const cryptoApi = (globalThis as GlobalCryptoShape).crypto;
  if (typeof cryptoApi?.getRandomValues === 'function') {
    const bytes = new Uint8Array(16);
    cryptoApi.getRandomValues(bytes);
    return bytesToHex(bytes, false);
  }
  throw new Error('CSPRNG_UNAVAILABLE');
}

function trySyncCsprngSaltHex(): string | undefined {
  try {
    return generateCsprngSaltHex();
  } catch {
    return undefined;
  }
}

/**
 * Computes a salted 32-byte SHA-256 passport digest on-device.
 * Raw passport strings are never emitted or persisted outside local input state.
 * Callers may pass an explicit non-empty `salt` (e.g., per-checkout session salt or unit test fixture);
 * omitting `salt` generates a fresh 16-byte CSPRNG salt per invocation.
 */
export function derivePassportDigest(passportRef: string, salt?: string): string | undefined {
  const normalized = passportRef.trim().toUpperCase().replace(/\s+/g, '');
  if (normalized.length < 4) return undefined;
  const effectiveSalt = salt !== undefined && salt.trim().length > 0 ? salt.trim() : generateCsprngSaltHex();
  return '0x' + bytesToHex(sha256(utf8Encode(`${effectiveSalt}:${normalized}`)), false);
}

function addCommas(digits: string): string {
  return digits.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
}

/** Exact bigint formatter for KRW base units (whole won display). */
export function formatKrwUnits(units: bigint, decimals: number, lang: 'ko' | 'en' = 'ko'): string {
  const unit = 10n ** BigInt(Math.max(0, decimals));
  const neg = units < 0n;
  const abs = neg ? -units : units;
  const whole = abs / unit;
  const formatted = `${neg ? '-' : ''}${addCommas(whole.toString())}`;
  return lang === 'ko' ? `${formatted}원` : `${formatted} KRW`;
}

function parseBoundWon(raw: bigint | string | undefined, fallback: bigint): bigint {
  if (typeof raw === 'bigint' && raw > 0n) return raw;
  if (typeof raw === 'string' && /^[1-9][0-9]{0,17}$/.test(raw)) return BigInt(raw);
  return fallback;
}

export type TaxFreeCheckoutState = {
  declaration?: TouristTaxDeclaration;
  breakdown?: TaxBreakdown;
};

export type TaxFreeCheckoutCardProps = {
  selection: CommerceSelection;
  profile: CommercePaymentProfile;
  taxFreeShop: string;
  instantPolicy: InstantTaxRefundPolicy;
  /** Optional controlled initial opt-in state. */
  initialEnabled?: boolean;
  initialCountry?: string;
  /** Optional pre-hashed 32-byte digest (e.g., from verified session profile). */
  initialPassportDigest?: string;
  /** Optional explicit per-checkout salt (defaults to a fresh 16-byte CSPRNG salt per mount). */
  passportSalt?: string;
  onChange?: (state: TaxFreeCheckoutState) => void;
  language?: 'ko' | 'en';
};

/**
 * Reusable Instant Tax-Free checkout card powered by `@nu54/protocol`'s `commerceInstantTaxBreakdown`.
 * Computes exact integer Gross / VAT 10% / Instant Deduction / Net KRWC Payable and hashes passport
 * input strictly into `passportDigest` (never transmitting raw passport text).
 */
export function TaxFreeCheckoutCard({
  selection,
  profile,
  taxFreeShop,
  instantPolicy,
  initialEnabled = false,
  initialCountry = 'US',
  initialPassportDigest,
  passportSalt,
  onChange,
  language = 'ko',
}: TaxFreeCheckoutCardProps) {
  const ko = language === 'ko';
  const [optIn, setOptIn] = useState(initialEnabled);
  const [residencyConfirmed, setResidencyConfirmed] = useState(true);
  const [countryCode, setCountryCode] = useState(initialCountry.toUpperCase());
  const [passportInput, setPassportInput] = useState('');
  const [revealPassport, setRevealPassport] = useState(false);
  const [sessionSalt, setSessionSalt] = useState<string | undefined>(() => passportSalt ?? trySyncCsprngSaltHex());

  // On React Native runtimes without globalThis.crypto.getRandomValues, source 16 CSPRNG bytes natively.
  useEffect(() => {
    if (passportSalt || sessionSalt) return;
    let mounted = true;
    const provider =
      OwnerWallet && typeof OwnerWallet.randomBytes === 'function'
        ? OwnerWallet
        : Http && typeof Http.randomBytes === 'function'
          ? Http
          : undefined;
    if (!provider) return;
    provider
      .randomBytes(16)
      .then(encoded => {
        if (!mounted) return;
        const raw = fromBase64(encoded);
        if (raw.length === 16) {
          setSessionSalt(bytesToHex(raw, false));
        }
      })
      .catch(() => {
        // Fail-closed: remain without a digest rather than falling back to a fixed salt.
      });
    return () => {
      mounted = false;
    };
  }, [passportSalt, sessionSalt]);

  const effectiveSalt = passportSalt ?? sessionSalt;

  const token = paymentToken(profile);
  const unit = 10n ** BigInt(token.decimals);
  const minWon = parseBoundWon(instantPolicy.minWon, commerceRefundMinimumWon);
  const maxWon = instantPolicy.maxWon !== undefined ? parseBoundWon(instantPolicy.maxWon, commerceRefundMaximumWon) : commerceRefundMaximumWon;

  const passportDigest = useMemo(() => {
    if (passportInput.trim().length > 0) {
      return effectiveSalt ? derivePassportDigest(passportInput, effectiveSalt) : undefined;
    }
    return initialPassportDigest;
  }, [passportInput, effectiveSalt, initialPassportDigest]);

  const declaration: TouristTaxDeclaration | undefined = useMemo(() => {
    if (!optIn || !passportDigest) return undefined;
    const candidate: TouristTaxDeclaration = {
      eligible: true,
      countryCode: countryCode.trim().toUpperCase(),
      passportDigest,
      residencyConfirmed,
    };
    return validTouristTaxDeclaration(candidate) ? candidate : undefined;
  }, [optIn, countryCode, passportDigest, residencyConfirmed]);

  const breakdown = useMemo(
    () => commerceInstantTaxBreakdown(selection, profile, taxFreeShop, instantPolicy, declaration),
    [selection, profile, taxFreeShop, instantPolicy, declaration],
  );

  useEffect(() => {
    onChange?.({declaration, breakdown});
  }, [declaration, breakdown, onChange]);

  if (!instantPolicy.enabled || !breakdown) return null;

  const minUnits = minWon * unit;
  const maxUnits = maxWon * unit;
  const meetsMin = breakdown.eligibleGross >= minUnits;
  const exceedsMax = breakdown.eligibleGross > maxUnits;
  const shortfallUnits = meetsMin ? 0n : minUnits - breakdown.eligibleGross;
  const money = (v: bigint) => formatKrwUnits(v, token.decimals, language);

  return (
    <Card style={styles.card} testID="tax-free-checkout-card">
      <View style={styles.header}>
        <View style={styles.titleWrap}>
          <Text accessibilityRole="header" style={type.section}>
            {ko ? '즉시 Tax-Free 차감 결제' : 'Instant Tax-Free Checkout'}
          </Text>
          <Text style={type.small}>
            {ko ? `지정 면세판매장 ${taxFreeShop}` : `Designated Tax-Free Shop ${taxFreeShop}`}
          </Text>
        </View>
        <Chip
          label={
            breakdown.instantRefundApplied
              ? ko
                ? '즉시 차감 적용'
                : 'Instant Deduction ON'
              : optIn
                ? ko
                  ? '조건 확인 중'
                  : 'Checking eligibility'
                : ko
                  ? '즉시 환급 가능'
                  : 'Tax-Free Available'
          }
          tone={breakdown.instantRefundApplied ? 'ok' : optIn ? 'wait' : 'off'}
        />
      </View>

      {/* Tourist Opt-in Toggle */}
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={ko ? '외국인 즉시 Tax-Free 차감 적용' : 'Apply Instant Tax-Free Deduction'}
        accessibilityState={{selected: optIn}}
        onPress={() => setOptIn(prev => !prev)}
        style={[styles.toggle, optIn && styles.toggleOn]}
        testID="tax-free-toggle"
      >
        <Text style={[styles.toggleText, optIn && styles.toggleTextOn]}>
          {optIn
            ? ko
              ? '✓ 외국인 관광객 즉시 Tax-Free 차감 사용 중'
              : '✓ Instant Tax-Free Deduction Enabled'
            : ko
              ? '외국인 관광객 즉시 Tax-Free 차감 적용하기'
              : 'Enable Instant Tax-Free Deduction for Tourists'}
        </Text>
      </Pressable>

      {/* 15,000 KRW Minimum Indicator */}
      <View style={[styles.thresholdBox, meetsMin && !exceedsMax ? styles.thresholdOk : styles.thresholdWait]} testID="tax-free-threshold">
        <Text style={[styles.thresholdText, meetsMin && !exceedsMax && styles.thresholdTextOk]}>
          {exceedsMax
            ? ko
              ? `1회 즉시 환급 한도(${money(maxUnits)})를 초과했습니다.`
              : `Eligible goods exceed single-checkout ceiling (${money(maxUnits)}).`
            : meetsMin
              ? ko
                ? `즉시 환급 기준 충족 (${money(minUnits)} 이상 · 적격 품목 ${money(breakdown.eligibleGross)})`
                : `Meets ${money(minUnits)} minimum (eligible goods: ${money(breakdown.eligibleGross)})`
              : ko
                ? `최소 ${money(minUnits)} 기준까지 적격 품목 ${money(shortfallUnits)} 더 담으면 즉시 차감됩니다.`
                : `Add ${money(shortfallUnits)} more in eligible goods to reach the ${money(minUnits)} minimum.`}
        </Text>
      </View>

      {/* Eligibility & Hashed Passport Digest Form */}
      {optIn && (
        <View style={styles.form} testID="tax-free-tourist-form">
          <Text style={type.label}>{ko ? '여권 발행 국가 (ISO-2)' : 'Passport Country (ISO-2)'}</Text>
          <View style={styles.countryRow}>
            {COUNTRY_PRESETS.map(code => (
              <Pressable
                key={code}
                accessibilityRole="button"
                accessibilityLabel={code}
                accessibilityState={{selected: countryCode === code}}
                onPress={() => setCountryCode(code)}
                style={[styles.countryPill, countryCode === code && styles.countryPillOn]}
              >
                <Text style={[styles.countryText, countryCode === code && styles.countryTextOn]}>{code}</Text>
              </Pressable>
            ))}
          </View>

          <Text style={type.label}>{ko ? '여권 확인 번호 (기기 내 해시 처리)' : 'Passport Reference (Hashed On-Device)'}</Text>
          {/* Paired with MainActivity API 34+ ACCESSIBILITY_DATA_SENSITIVE_YES when screen protection is active. */}
          <View style={styles.passportRow}>
            <TextInput
              accessibilityLabel={ko ? '여권 확인 번호' : 'Passport reference'}
              placeholder={ko ? '예: M12345678 (원문 저장 안 됨)' : 'e.g. M12345678 (never stored raw)'}
              placeholderTextColor={inputPlaceholder}
              value={passportInput}
              onChangeText={setPassportInput}
              secureTextEntry={!revealPassport}
              importantForAutofill="no"
              autoComplete="off"
              textContentType="none"
              autoCapitalize="characters"
              autoCorrect={false}
              maxLength={24}
              style={[styles.input, styles.passportInput]}
            />
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={ko ? (revealPassport ? '숨기기' : '보기') : (revealPassport ? 'Hide' : 'Show')}
              accessibilityState={{selected: revealPassport}}
              onPress={() => setRevealPassport(prev => !prev)}
              style={styles.revealBtn}
              testID="tax-free-passport-reveal-toggle"
            >
              <Text style={styles.revealBtnText}>
                {ko ? (revealPassport ? '숨기기' : '보기') : (revealPassport ? 'Hide' : 'Show')}
              </Text>
            </Pressable>
          </View>
          <Text style={type.small} testID="tax-free-digest-preview">
            {passportDigest
              ? `${ko ? '해시 확인값 (passportDigest)' : 'Hashed passportDigest'}: ${passportDigest.slice(0, 10)}…${passportDigest.slice(-6)}`
              : ko
                ? '여권 번호 4자 이상 입력 시 기기에서 SHA-256 해시만 생성합니다.'
                : 'Enter at least 4 characters to derive a salted SHA-256 digest on-device.'}
          </Text>

          <Pressable
            accessibilityRole="button"
            accessibilityLabel={ko ? '비거주 외국인 자격 확인' : 'Confirm non-resident tourist status'}
            accessibilityState={{selected: residencyConfirmed}}
            onPress={() => setResidencyConfirmed(prev => !prev)}
            style={styles.checkRow}
          >
            <Text style={styles.checkText}>
              {residencyConfirmed ? '☑ ' : '☐ '}
              {ko ? '대한민국 비거주 외국인 관광객이며 출국 시 물품을 반출합니다.' : 'I confirm non-resident tourist status and will export the goods.'}
            </Text>
          </Pressable>
        </View>
      )}

      {/* Exact Integer Tax Breakdown */}
      <View style={styles.breakdown} testID="tax-free-breakdown">
        <Row label={ko ? '총 주문 금액 (부가세 포함)' : 'Gross Total (VAT incl.)'} value={money(breakdown.grossTotal)} />
        <Row label={ko ? '공급가액' : 'Supply Amount'} value={money(breakdown.supplyAmount)} />
        <Row label={ko ? '부가세 (10%)' : 'VAT (10%)'} value={money(breakdown.vatAmount)} />
        {breakdown.feeAmount > 0n && (
          <Row label={ko ? '환급 수수료' : 'Refund Fee'} value={money(breakdown.feeAmount)} />
        )}
        <View style={styles.deductionRow} testID="tax-free-deduction-row">
          <Text style={styles.deductionLabel}>{ko ? '즉시 Tax-Free 차감' : 'Instant Tax Refund Deduction'}</Text>
          <Text style={styles.deductionValue}>
            {breakdown.taxRefundDeduction > 0n ? `-${money(breakdown.taxRefundDeduction)}` : money(0n)}
          </Text>
        </View>
        <View style={styles.netRow} testID="tax-free-net-row">
          <Text style={styles.netLabel}>
            {ko ? '실결제 KRWC (부가세 차감)' : 'Net KRWC Payable (Tax Excluded)'}
          </Text>
          <Text style={styles.netValue}>{money(breakdown.netPayable)}</Text>
        </View>
      </View>
    </Card>
  );
}

const styles = StyleSheet.create({
  card: {gap: space.m, borderColor: color.green},
  header: {flexDirection: 'row', justifyContent: 'space-between', alignItems: 'flex-start', gap: 8, flexWrap: 'wrap'},
  titleWrap: {flex: 1, minWidth: 160, gap: 2},
  toggle: {
    borderRadius: radius.m,
    borderWidth: 1.5,
    borderColor: color.green,
    backgroundColor: color.sheet,
    paddingVertical: 11,
    paddingHorizontal: 14,
    alignItems: 'center',
  },
  toggleOn: {backgroundColor: color.green},
  toggleText: {fontFamily: font, fontSize: 14, fontWeight: '700', color: color.green},
  toggleTextOn: {color: '#ffffff'},
  thresholdBox: {borderRadius: radius.s, padding: 10},
  thresholdOk: {backgroundColor: color.mintSoft},
  thresholdWait: {backgroundColor: color.amberBg},
  thresholdText: {fontFamily: font, fontSize: 13, fontWeight: '600', color: '#5a3b05'},
  thresholdTextOk: {color: color.deep},
  form: {gap: 8, paddingTop: 4},
  countryRow: {flexDirection: 'row', flexWrap: 'wrap', gap: 6},
  countryPill: {
    paddingHorizontal: 11,
    paddingVertical: 6,
    borderRadius: radius.pill,
    borderWidth: 1,
    borderColor: color.line,
    backgroundColor: color.ground,
  },
  countryPillOn: {backgroundColor: color.green, borderColor: color.green},
  countryText: {fontFamily: font, fontSize: 13, fontWeight: '700', color: color.ink},
  countryTextOn: {color: '#ffffff'},
  passportRow: {flexDirection: 'row', alignItems: 'center', gap: 8},
  passportInput: {flex: 1},
  revealBtn: {
    borderRadius: radius.m,
    borderWidth: 1,
    borderColor: color.line,
    backgroundColor: color.ground,
    paddingHorizontal: 12,
    minHeight: 44,
    justifyContent: 'center',
    alignItems: 'center',
  },
  revealBtnText: {fontFamily: font, fontSize: 13, fontWeight: '700', color: color.ink},
  input: {
    fontFamily: font,
    fontSize: 15,
    borderWidth: 1,
    borderColor: '#8fa497',
    borderRadius: radius.m,
    padding: 10,
    minHeight: 44,
    color: color.ink,
    backgroundColor: color.sheet,
  },
  checkRow: {paddingVertical: 4},
  checkText: {fontFamily: font, fontSize: 13, lineHeight: 19, color: color.ink},
  breakdown: {borderTopWidth: 1, borderTopColor: color.line, paddingTop: 10, gap: 2},
  deductionRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    paddingVertical: 6,
  },
  deductionLabel: {fontFamily: font, fontSize: 15, fontWeight: '700', color: color.green},
  deductionValue: {fontFamily: font, fontSize: 15, fontWeight: '800', color: color.green},
  netRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    backgroundColor: color.mintSoft,
    borderRadius: radius.s,
    paddingHorizontal: 12,
    paddingVertical: 10,
    marginTop: 4,
  },
  netLabel: {fontFamily: font, fontSize: 15, fontWeight: '800', color: color.deep, flexShrink: 1},
  netValue: {fontFamily: font, fontSize: 18, fontWeight: '800', color: color.green},
});
