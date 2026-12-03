import { sha256 } from '@noble/hashes/sha256';
import { useEffect, useMemo, useState } from 'react';
import { Pressable, StyleSheet, Text, TextInput, View } from 'react-native';
import {
  bytesToHex,
  commerceAmount,
  commerceInstantTaxBreakdown,
  commerceRefundMinimumWon,
  isWon,
  paymentToken,
  utf8Encode,
  validTouristTaxDeclaration,
  type CommerceOrderState,
  type CommercePaymentProfile,
  type CommerceSelection,
  type TaxBreakdown,
  type TouristTaxDeclaration,
} from '@nu54/protocol';
import Http from '../specs/NativeCommerceHttp.ts';
import Vault from '../specs/NativeKioskVault.ts';
import { generateTaxSessionSalt, syncCsprngBytes } from './staffAuth.ts';

export const TAX_FREE_COUNTRY_CODES = ['US', 'JP', 'TW', 'SG', 'CN', 'GB', 'FR', 'DE'] as const;

const ISO_COUNTRY = /^[A-Z]{2}$/;
const DEMO_SYNTHETIC_DIGEST = '0x' + '11'.repeat(32);

/**
 * Computes a salted 32-byte SHA-256 digest of the tourist passport verification code.
 * Raw passport numbers are NEVER persisted or transmitted — only this 0x-prefixed 64-hex digest.
 */
export function hashPassportDigest(
  passportInput: string,
  countryCode: string,
  sessionSalt: string,
): string {
  const normalizedCountry = countryCode.trim().toUpperCase();
  const normalizedDoc = passportInput.trim().toUpperCase();
  const material = `nu54-passport-v3:${sessionSalt}:${normalizedCountry}:${normalizedDoc}`;
  return '0x' + bytesToHex(sha256(utf8Encode(material)), false);
}

/** Builds and strictly validates a TouristTaxDeclaration without retaining raw passport text. */
export function buildTouristTaxDeclaration(input: {
  eligible: boolean;
  residencyConfirmed: boolean;
  countryCode: string;
  passportInput: string;
  sessionSalt: string;
}): TouristTaxDeclaration | undefined {
  if (!input.eligible || !input.residencyConfirmed) return undefined;
  const sessionSalt = input.sessionSalt.trim();
  const countryCode = input.countryCode.trim().toUpperCase();
  const passport = input.passportInput.trim();
  if (!sessionSalt || !ISO_COUNTRY.test(countryCode) || passport.length < 4) return undefined;
  const declaration: TouristTaxDeclaration = {
    eligible: true,
    residencyConfirmed: true,
    countryCode,
    passportDigest: hashPassportDigest(passport, countryCode, sessionSalt),
  };
  return validTouristTaxDeclaration(declaration) ? declaration : undefined;
}

export interface TaxRefundBannerProps {
  selection: CommerceSelection;
  profile?: CommercePaymentProfile;
  orderState?: CommerceOrderState;
  locale: 'ko' | 'en';
  sessionSalt: string;
  declaration?: TouristTaxDeclaration;
  onDeclarationChange: (declaration?: TouristTaxDeclaration) => void;
  disabled?: boolean;
}

function minWonUnit(profile: CommercePaymentProfile, minWon?: string): bigint {
  const won = minWon && /^[1-9][0-9]{0,17}$/.test(minWon) ? BigInt(minWon) : commerceRefundMinimumWon;
  return won * 10n ** BigInt(paymentToken(profile).decimals);
}

function maxWonUnit(profile: CommercePaymentProfile, maxWon?: string): bigint | undefined {
  if (!maxWon || !/^[1-9][0-9]{0,17}$/.test(maxWon)) return undefined;
  return BigInt(maxWon) * 10n ** BigInt(paymentToken(profile).decimals);
}

export function TaxRefundBanner({
  selection,
  profile,
  orderState,
  locale,
  sessionSalt,
  declaration,
  onDeclarationChange,
  disabled = false,
}: TaxRefundBannerProps) {
  const [optedIn, setOptedIn] = useState(Boolean(declaration?.eligible));
  const [countryCode, setCountryCode] = useState(declaration?.countryCode ?? 'US');
  const [passportInput, setPassportInput] = useState('');
  const [residencyConfirmed, setResidencyConfirmed] = useState(true);
  const trimmedPropSalt = sessionSalt.trim();
  const [fallbackSalt, setFallbackSalt] = useState<string>(() => {
    if (trimmedPropSalt) return '';
    const bytes = syncCsprngBytes(16);
    return bytes ? bytesToHex(bytes, false) : '';
  });

  useEffect(() => {
    if (trimmedPropSalt) {
      if (fallbackSalt) setFallbackSalt('');
      return;
    }
    if (fallbackSalt) return;
    const syncBytes = syncCsprngBytes(16);
    if (syncBytes) {
      setFallbackSalt(bytesToHex(syncBytes, false));
      return;
    }
    let alive = true;
    generateTaxSessionSalt({ vault: Vault, http: Http })
      .then(salt => {
        if (alive) setFallbackSalt(salt);
      })
      .catch(() => {
        if (alive) setFallbackSalt('');
      });
    return () => {
      alive = false;
    };
  }, [trimmedPropSalt, fallbackSalt]);

  const effectiveSalt = trimmedPropSalt || fallbackSalt;

  const policy = orderState?.instantTaxRefund;
  const shopCode = orderState?.taxFreeShop;
  const enabled = Boolean(shopCode && policy?.enabled && profile && isWon(paymentToken(profile)));

  const asset = useMemo(() => Object.values(selection)[0]?.row.asset ?? profile?.asset ?? '', [selection, profile]);

  const previewBreakdown: TaxBreakdown | undefined = useMemo(() => {
    if (!enabled || !profile) return undefined;
    return commerceInstantTaxBreakdown(selection, profile, shopCode, policy, {
      eligible: true,
      countryCode: 'US',
      passportDigest: DEMO_SYNTHETIC_DIGEST,
      residencyConfirmed: true,
    });
  }, [enabled, selection, profile, shopCode, policy]);

  const activeBreakdown: TaxBreakdown | undefined = useMemo(() => {
    if (!enabled || !profile) return undefined;
    return commerceInstantTaxBreakdown(selection, profile, shopCode, policy, declaration);
  }, [enabled, selection, profile, shopCode, policy, declaration]);

  // Clear ephemeral raw passport input and emitted declaration when toggled off or session resets.
  useEffect(() => {
    if (!enabled || !optedIn || !effectiveSalt) {
      if (declaration !== undefined) onDeclarationChange(undefined);
      return;
    }
    const next = buildTouristTaxDeclaration({
      eligible: optedIn,
      residencyConfirmed,
      countryCode,
      passportInput,
      sessionSalt: effectiveSalt,
    });
    if (
      next?.passportDigest !== declaration?.passportDigest ||
      next?.countryCode !== declaration?.countryCode ||
      next?.eligible !== declaration?.eligible ||
      next?.residencyConfirmed !== declaration?.residencyConfirmed
    ) {
      onDeclarationChange(next);
    }
  }, [
    enabled,
    optedIn,
    residencyConfirmed,
    countryCode,
    passportInput,
    effectiveSalt,
    declaration,
    onDeclarationChange,
  ]);

  // Wipe raw input when session changes or component unmounts.
  useEffect(() => {
    setPassportInput('');
    setOptedIn(false);
  }, [trimmedPropSalt]);

  if (!enabled || !profile || !policy || !shopCode || !previewBreakdown || !activeBreakdown) {
    return null;
  }

  const ko = locale === 'ko';
  const money = (units: bigint) => commerceAmount(units.toString(), asset, profile, locale);
  const minUnits = minWonUnit(profile, policy.minWon);
  const maxUnits = maxWonUnit(profile, policy.maxWon);
  const hasEligibleGoods = previewBreakdown.eligibleGross > 0n;
  const reachesMin = previewBreakdown.eligibleGross >= minUnits;
  const exceedsMax = maxUnits !== undefined && previewBreakdown.eligibleGross > maxUnits;
  const shortfall = reachesMin ? 0n : minUnits - previewBreakdown.eligibleGross;
  const qualifies = hasEligibleGoods && reachesMin && !exceedsMax;

  return (
    <View style={styles.card} testID="instant-tax-refund-banner" accessibilityLabel={ko ? '외국인 관광객 즉시 세금 환급' : 'Instant Tax-Free Refund'}>
      <View style={styles.headerRow}>
        <Text style={styles.badge}>{ko ? '즉시 Tax-Free' : 'Instant Tax-Free'}</Text>
        <Text style={styles.shopCode}>{ko ? `지정번호 ${shopCode}` : `Shop ${shopCode}`}</Text>
      </View>
      <Text style={styles.title}>
        {ko ? '외국인 관광객 즉시 세금 환급 (Instant Tax-Free)' : 'Instant Tax-Free for Foreign Visitors'}
      </Text>
      <Text style={styles.subtitle}>
        {ko
          ? '공항 환급 대기 없이 세금 제외 금액만 즉시 결제됩니다.'
          : 'Pay net tax-free amount now — no airport refund queue.'}
      </Text>

      {!hasEligibleGoods && (
        <Text style={styles.info}>
          {ko
            ? `포장·부가세 10% 환급 대상 상품을 ${money(minUnits)} 이상 담으면 즉시 세금 환급이 가능합니다.`
            : `Add ${money(minUnits)} or more of eligible take-away VAT 10% goods for instant tax deduction.`}
        </Text>
      )}

      {hasEligibleGoods && !reachesMin && (
        <Text style={styles.warn} testID="instant-tax-threshold-notice">
          {ko
            ? `환급 대상 물품 ${money(previewBreakdown.eligibleGross)} · ${money(shortfall)} 더 담으면 즉시 세금 환급이 적용됩니다 (최소 ${money(minUnits)}).`
            : `Eligible goods ${money(previewBreakdown.eligibleGross)} · Add ${money(shortfall)} more to unlock instant tax refund (min ${money(minUnits)}).`}
        </Text>
      )}

      {hasEligibleGoods && exceedsMax && maxUnits !== undefined && (
        <Text style={styles.warn} testID="instant-tax-max-notice">
          {ko
            ? `환급 대상 금액(${money(previewBreakdown.eligibleGross)})이 1회 즉시 환급 상한(${money(maxUnits)})을 초과했습니다.`
            : `Eligible total (${money(previewBreakdown.eligibleGross)}) exceeds the single-checkout instant refund limit (${money(maxUnits)}).`}
        </Text>
      )}

      {qualifies && (
        <>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={
              optedIn
                ? ko
                  ? '즉시 세금 환급 적용 해제'
                  : 'Turn off instant tax-free refund'
                : ko
                  ? '즉시 세금 환급 적용하기'
                  : 'Apply instant tax-free refund'
            }
            accessibilityState={{ selected: optedIn, disabled }}
            disabled={disabled}
            onPress={() => {
              if (optedIn) {
                setOptedIn(false);
                setPassportInput('');
                onDeclarationChange(undefined);
              } else {
                setOptedIn(true);
              }
            }}
            style={[styles.toggleButton, optedIn && styles.toggleButtonActive, disabled && styles.disabled]}
          >
            <Text style={[styles.toggleText, optedIn && styles.toggleTextActive]}>
              {optedIn
                ? ko
                  ? `즉시 세금 환급 적용 중 · ${money(previewBreakdown.taxRefundDeduction)} 차감 (해제)`
                  : `Instant Tax-Free On · Save ${money(previewBreakdown.taxRefundDeduction)} (Turn Off)`
                : ko
                  ? `외국인 관광객 즉시 세금 환급 적용 (-${money(previewBreakdown.taxRefundDeduction)})`
                  : `Apply Instant Tax-Free Deduction (-${money(previewBreakdown.taxRefundDeduction)})`}
            </Text>
          </Pressable>

          {optedIn && (
            <View style={styles.form} testID="instant-tax-optin-form">
              <Text style={styles.fieldLabel}>
                {ko ? '여권 발급 국가 코드 (ISO 2자리)' : 'Passport Country Code (2-letter ISO)'}
              </Text>
              <View style={styles.countryRow}>
                {TAX_FREE_COUNTRY_CODES.map((code) => (
                  <Pressable
                    key={code}
                    accessibilityRole="button"
                    accessibilityLabel={ko ? `국가 ${code} 선택` : `Select country ${code}`}
                    accessibilityState={{ selected: countryCode === code, disabled }}
                    disabled={disabled}
                    onPress={() => setCountryCode(code)}
                    style={[styles.countryChip, countryCode === code && styles.countryChipActive]}
                  >
                    <Text style={[styles.countryChipText, countryCode === code && styles.countryChipTextActive]}>
                      {code}
                    </Text>
                  </Pressable>
                ))}
              </View>
              <TextInput
                accessibilityLabel={ko ? '여권 국가 코드 입력' : 'Passport country code input'}
                placeholder="US"
                maxLength={2}
                autoCapitalize="characters"
                autoCorrect={false}
                editable={!disabled}
                value={countryCode}
                onChangeText={(text) => setCountryCode(text.replace(/[^a-zA-Z]/g, '').toUpperCase())}
                style={styles.input}
              />

              <Text style={styles.fieldLabel}>
                {ko
                  ? '여권 번호 확인 (해시만 전송되며 원문은 저장되지 않습니다)'
                  : 'Passport Number Check (salted hash only — never stored)'}
              </Text>
              <TextInput
                accessibilityLabel={ko ? '여권 번호 확인' : 'Passport number verification'}
                placeholder={ko ? '여권 번호 4자 이상 입력' : 'Enter passport no. (4+ chars)'}
                maxLength={20}
                autoCapitalize="characters"
                autoCorrect={false}
                secureTextEntry
                editable={!disabled}
                value={passportInput}
                onChangeText={setPassportInput}
                style={styles.input}
              />

              <Pressable
                accessibilityRole="checkbox"
                accessibilityLabel={
                  ko
                    ? '비거주 외국인 관광객 자격 및 3개월 내 반출 확인'
                    : 'Confirm non-resident tourist eligibility and 3-month export'
                }
                accessibilityState={{ checked: residencyConfirmed, disabled }}
                disabled={disabled}
                onPress={() => setResidencyConfirmed((prev) => !prev)}
                style={styles.checkRow}
              >
                <Text style={styles.checkMark}>{residencyConfirmed ? '[✓]' : '[ ]'}</Text>
                <Text style={styles.checkLabel}>
                  {ko
                    ? '비거주 외국인 관광객이며 구입 후 3개월 내 미개봉 반출에 동의합니다.'
                    : 'I confirm non-resident tourist eligibility and export within 3 months.'}
                </Text>
              </Pressable>

              {declaration ? (
                <Text style={styles.verified} testID="instant-tax-digest-verified">
                  {ko
                    ? `자격 확인 완료 (${declaration.countryCode} · 해시 ${declaration.passportDigest.slice(0, 10)}…${declaration.passportDigest.slice(-4)})`
                    : `Verified (${declaration.countryCode} · hash ${declaration.passportDigest.slice(0, 10)}…${declaration.passportDigest.slice(-4)})`}
                </Text>
              ) : (
                <Text style={styles.info}>
                  {ko
                    ? '국가 코드(2자리), 여권 번호(4자 이상), 비거주 확인을 완료하면 즉시 차감이 적용됩니다.'
                    : 'Enter country code (2 letters), passport no. (4+ chars), and confirm residency to apply.'}
                </Text>
              )}
            </View>
          )}
        </>
      )}

      <View style={styles.breakdown} testID="instant-tax-breakdown">
        <View style={styles.row}>
          <Text style={styles.rowLabel}>{ko ? '정가 (Gross Total)' : 'Gross Total'}</Text>
          <Text style={styles.rowValue}>{money(activeBreakdown.grossTotal)}</Text>
        </View>
        <View style={styles.row}>
          <Text style={styles.rowLabel}>{ko ? '공급가액 (Supply)' : 'Supply Value'}</Text>
          <Text style={styles.rowValue}>{money(activeBreakdown.supplyAmount)}</Text>
        </View>
        <View style={styles.row}>
          <Text style={styles.rowLabel}>{ko ? '부가세 10% (VAT)' : 'VAT (10%)'}</Text>
          <Text style={styles.rowValue}>{money(activeBreakdown.vatAmount)}</Text>
        </View>
        {activeBreakdown.feeAmount > 0n && (
          <View style={styles.row}>
            <Text style={styles.rowLabel}>{ko ? '환급 수수료 (Fee)' : 'Handling Fee'}</Text>
            <Text style={styles.rowValue}>{money(activeBreakdown.feeAmount)}</Text>
          </View>
        )}
        <View style={styles.row}>
          <Text style={[styles.rowLabel, activeBreakdown.instantRefundApplied && styles.deductionText]}>
            {ko ? '즉시 Tax Refund 차감' : 'Instant Tax Refund Deduction'}
          </Text>
          <Text style={[styles.rowValue, activeBreakdown.instantRefundApplied && styles.deductionText]}>
            {activeBreakdown.instantRefundApplied
              ? `-${money(activeBreakdown.taxRefundDeduction)}`
              : money(0n)}
          </Text>
        </View>
        <View style={[styles.row, styles.netRow]}>
          <Text style={styles.netLabel}>{ko ? '최종 결제 금액 (Net Payable)' : 'Net KRWC Payable'}</Text>
          <Text style={styles.netValue}>{money(activeBreakdown.netPayable)}</Text>
        </View>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    backgroundColor: '#eef6f0',
    borderColor: '#174b38',
    borderWidth: 1.5,
    borderRadius: 16,
    padding: 14,
    gap: 8,
  },
  headerRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    gap: 8,
  },
  badge: {
    backgroundColor: '#174b38',
    color: '#f4f8ed',
    fontSize: 12,
    fontWeight: '800',
    paddingHorizontal: 10,
    paddingVertical: 4,
    borderRadius: 999,
    overflow: 'hidden',
  },
  shopCode: {
    fontSize: 12,
    color: '#4f655a',
    fontWeight: '600',
  },
  title: {
    fontSize: 16,
    fontWeight: '800',
    color: '#182d25',
  },
  subtitle: {
    fontSize: 13,
    color: '#2e5143',
    lineHeight: 19,
  },
  info: {
    fontSize: 13,
    color: '#4f655a',
    lineHeight: 18,
  },
  warn: {
    fontSize: 13,
    color: '#5a3b05',
    backgroundColor: '#f6e3bf',
    borderRadius: 10,
    padding: 10,
    lineHeight: 18,
  },
  toggleButton: {
    backgroundColor: '#fffefa',
    borderWidth: 1.5,
    borderColor: '#174b38',
    borderRadius: 12,
    paddingVertical: 12,
    paddingHorizontal: 14,
    alignItems: 'center',
  },
  toggleButtonActive: {
    backgroundColor: '#174b38',
  },
  toggleText: {
    color: '#174b38',
    fontSize: 14,
    fontWeight: '800',
    textAlign: 'center',
  },
  toggleTextActive: {
    color: '#f4f8ed',
  },
  form: {
    backgroundColor: '#fffefa',
    borderRadius: 12,
    borderWidth: 1,
    borderColor: '#c7d3ca',
    padding: 12,
    gap: 8,
  },
  fieldLabel: {
    fontSize: 13,
    fontWeight: '700',
    color: '#182d25',
  },
  countryRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 6,
  },
  countryChip: {
    borderWidth: 1,
    borderColor: '#71897d',
    borderRadius: 8,
    paddingHorizontal: 10,
    paddingVertical: 6,
    backgroundColor: '#f7faf6',
  },
  countryChipActive: {
    backgroundColor: '#174b38',
    borderColor: '#174b38',
  },
  countryChipText: {
    fontSize: 13,
    fontWeight: '700',
    color: '#182d25',
  },
  countryChipTextActive: {
    color: '#fffefa',
  },
  input: {
    borderWidth: 1,
    borderColor: '#71897d',
    borderRadius: 10,
    paddingHorizontal: 10,
    paddingVertical: 8,
    minHeight: 42,
    color: '#182d25',
    backgroundColor: '#fff',
    fontSize: 15,
  },
  checkRow: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: 8,
    paddingVertical: 4,
  },
  checkMark: {
    fontSize: 14,
    fontWeight: '800',
    color: '#174b38',
  },
  checkLabel: {
    flex: 1,
    fontSize: 13,
    color: '#182d25',
    lineHeight: 18,
  },
  verified: {
    fontSize: 13,
    fontWeight: '700',
    color: '#123a2b',
    backgroundColor: '#d4efa7',
    borderRadius: 8,
    paddingHorizontal: 10,
    paddingVertical: 6,
  },
  breakdown: {
    backgroundColor: '#fffefa',
    borderRadius: 12,
    borderWidth: 1,
    borderColor: '#c7d3ca',
    padding: 12,
    gap: 6,
  },
  row: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    gap: 8,
  },
  rowLabel: {
    fontSize: 14,
    color: '#4f655a',
  },
  rowValue: {
    fontSize: 14,
    fontWeight: '600',
    color: '#182d25',
  },
  deductionText: {
    color: '#0e6245',
    fontWeight: '800',
  },
  netRow: {
    borderTopWidth: 1,
    borderTopColor: '#d5dfd3',
    paddingTop: 8,
    marginTop: 4,
  },
  netLabel: {
    fontSize: 15,
    fontWeight: '800',
    color: '#182d25',
  },
  netValue: {
    fontSize: 18,
    fontWeight: '800',
    color: '#174b38',
  },
  disabled: {
    opacity: 0.5,
  },
});
