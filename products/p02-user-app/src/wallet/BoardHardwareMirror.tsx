import React, {useMemo} from 'react';
import {StyleSheet, Text, View} from 'react-native';
import {Card, Chip, KitButton} from '../ui/kit.tsx';
import {color, font, radius, space, type} from '../ui/theme.ts';
import {
  activeLedsFromMask,
  activeSwitchesFromMask,
  decodeTelemetryFrame,
  describeDeviceMode,
  describeLedPattern,
  describeNextSwAction,
  DEVICE_MODE,
  LED_MASK,
  LED_PATTERN_ID,
  PIN_LOCKED_STATE,
  PIN_MAX_FAILURES,
  PIN_WAIT_LOCKED,
  PIN_WAIT_LOCKED_RETURNED,
  SW_MASK,
  type HwTelemetrySnapshot,
} from './hwV2Wire.ts';
import type {SpendingStatus} from './ownerWire.ts';

const SWITCH_ITEMS = [
  {name: 'SW4', bit: SW_MASK.SW4, roleKo: '연결 창', roleEn: 'Window'},
  {name: 'SW3', bit: SW_MASK.SW3, roleKo: '자리 확정', roleEn: 'Keep'},
  {name: 'SW2', bit: SW_MASK.SW2, roleKo: '거절·취소', roleEn: 'Cancel'},
  {name: 'SW1', bit: SW_MASK.SW1, roleKo: '승인·확인', roleEn: 'Approve'},
] as const;

const LED_ITEMS = [
  {name: 'LED1', bit: LED_MASK.LED1},
  {name: 'LED2', bit: LED_MASK.LED2},
  {name: 'LED3', bit: LED_MASK.LED3},
  {name: 'LED4', bit: LED_MASK.LED4},
] as const;

function fallbackSnapshotFromSpending(spending?: SpendingStatus): HwTelemetrySnapshot {
  const wait = spending?.pinWait ?? 0;
  const pinLockedState =
    wait === PIN_WAIT_LOCKED
      ? PIN_LOCKED_STATE.LOCKED
      : wait === PIN_WAIT_LOCKED_RETURNED
        ? PIN_LOCKED_STATE.LOCKED_RETURNED
        : wait > 0
          ? PIN_LOCKED_STATE.WAIT
          : PIN_LOCKED_STATE.OK;
  const ledPatternId =
    pinLockedState === PIN_LOCKED_STATE.LOCKED
      ? LED_PATTERN_ID.P_PIN_LOCKED
      : pinLockedState === PIN_LOCKED_STATE.WAIT
        ? LED_PATTERN_ID.P_LOCKED
        : LED_PATTERN_ID.OFF;
  return {
    deviceMode: spending?.deviceMode ?? DEVICE_MODE.PERSONAL,
    swRawMask: 0,
    swDebouncedMask: 0,
    swChordMask: 0,
    lastHoldMs: 0,
    ledActiveMask: ledPatternId === LED_PATTERN_ID.OFF ? 0 : LED_MASK.ALL,
    ledPatternId,
    situationId: 0,
    pinFailCount: spending?.pinFailCount ?? 0,
    pinLockedState,
    pinWaitRemSec: pinLockedState === PIN_LOCKED_STATE.WAIT ? Math.min(0xffff, wait) : 0,
    bleEpoch: 0,
    progressPct: 0,
    uptimeMs: 0n,
  };
}

function pinStateLabel(snapshot: HwTelemetrySnapshot, lang: 'ko' | 'en'): {label: string; tone: 'ok' | 'wait' | 'off'; code?: string} {
  if (snapshot.pinLockedState === PIN_LOCKED_STATE.LOCKED) {
    return {
      label: lang === 'ko' ? 'PIN 잠금 (0x7fffffff) · SW1 단독 반납 가능' : 'PIN Locked (0x7fffffff) · SW1 Return Only',
      tone: 'wait',
      code: '0x7fffffff',
    };
  }
  if (snapshot.pinLockedState === PIN_LOCKED_STATE.LOCKED_RETURNED) {
    return {
      label: lang === 'ko' ? 'PIN 잠금 · 반납 완료 (0x7ffffffe)' : 'PIN Locked · Returned (0x7ffffffe)',
      tone: 'wait',
      code: '0x7ffffffe',
    };
  }
  if (snapshot.pinLockedState === PIN_LOCKED_STATE.WAIT) {
    return {
      label:
        lang === 'ko'
          ? `PIN 대기 중 · ${snapshot.pinWaitRemSec}초 (${snapshot.pinFailCount}/${PIN_MAX_FAILURES})`
          : `PIN Wait · ${snapshot.pinWaitRemSec}s (${snapshot.pinFailCount}/${PIN_MAX_FAILURES})`,
      tone: 'wait',
    };
  }
  return {
    label:
      lang === 'ko'
        ? `PIN 정상 (${snapshot.pinFailCount}/${PIN_MAX_FAILURES} 오류)`
        : `PIN OK (${snapshot.pinFailCount}/${PIN_MAX_FAILURES} fails)`,
    tone: 'ok',
  };
}

function chordText(mask: number, lang: 'ko' | 'en'): string | undefined {
  if ((mask & SW_MASK.CHORD_RESET) === SW_MASK.CHORD_RESET) {
    return lang === 'ko' ? '동시 누름 감지: SW2+SW3 공장 초기화 코드' : 'Chord detected: SW2+SW3 factory reset';
  }
  if ((mask & SW_MASK.CHORD_MAINT) === SW_MASK.CHORD_MAINT) {
    return lang === 'ko' ? '동시 누름 감지: SW1+SW2 유지보수 코드' : 'Chord detected: SW1+SW2 maintenance';
  }
  return undefined;
}

export type BoardHardwareMirrorProps = {
  /** Decoded live 0x8c telemetry snapshot. */
  telemetry?: HwTelemetrySnapshot;
  /** Optional raw 24-byte 0x8c telemetry frame; decoded when `telemetry` is not passed. */
  telemetryFrame?: Uint8Array;
  /** Optional fallback 0x7f spending status when live telemetry has not arrived yet. */
  spending?: SpendingStatus;
  /** Whether live 0x8c BLE telemetry stream is active. */
  streaming?: boolean;
  /** Trigger a fresh 0x8c snapshot read. */
  onRefresh?: () => void;
  busy?: boolean;
  language?: 'ko' | 'en';
};

/**
 * Live digital twin mirroring the paired NU-54V-DK physical panel:
 * 4 LEDs (LED1-LED4), 4 switches (SW1-SW4), device lifecycle mode, PIN lockout state, and next-action guide.
 */
export function BoardHardwareMirror({
  telemetry,
  telemetryFrame,
  spending,
  streaming = false,
  onRefresh,
  busy = false,
  language = 'ko',
}: BoardHardwareMirrorProps) {
  const {snapshot, frameError} = useMemo(() => {
    if (telemetry) return {snapshot: telemetry, frameError: false};
    if (telemetryFrame) {
      try {
        return {snapshot: decodeTelemetryFrame(telemetryFrame), frameError: false};
      } catch {
        return {snapshot: fallbackSnapshotFromSpending(spending), frameError: true};
      }
    }
    return {snapshot: fallbackSnapshotFromSpending(spending), frameError: false};
  }, [telemetry, telemetryFrame, spending]);

  const modeLabel = describeDeviceMode(snapshot.deviceMode, language);
  const modeTone: 'ok' | 'wait' | 'off' =
    snapshot.deviceMode === DEVICE_MODE.PERSONAL
      ? 'ok'
      : snapshot.deviceMode === DEVICE_MODE.RENTAL
        ? 'wait'
        : 'off';
  const pinBadge = pinStateLabel(snapshot, language);
  const pattern = describeLedPattern(snapshot.ledPatternId, language);
  const nextGuide = describeNextSwAction(snapshot, language);
  const activeLeds = activeLedsFromMask(snapshot.ledActiveMask);
  const activeSwitches = activeSwitchesFromMask(snapshot.swDebouncedMask || snapshot.swRawMask);
  const chord = chordText(snapshot.swChordMask, language);
  const uptimeSec = Number(snapshot.uptimeMs / 1000n);

  return (
    <Card style={styles.root}>
      <View style={styles.header} testID="hw-mirror-root">
        <View style={styles.titleBlock}>
          <Text accessibilityRole="header" style={type.section}>
            {language === 'ko' ? 'NU-54V-DK 실시간 하드웨어 미러' : 'NU-54V-DK Live Hardware Mirror'}
          </Text>
          <Text style={type.small}>
            {streaming
              ? language === 'ko'
                ? '실시간 텔레메트리 스트림 연결됨'
                : 'Live telemetry stream active'
              : telemetry || (telemetryFrame && !frameError)
                ? language === 'ko'
                  ? '최신 하드웨어 스냅샷 표시 중'
                  : 'Showing latest hardware snapshot'
                : language === 'ko'
                  ? '상태 기반 기본 미러 표시 중'
                  : 'Showing status-based mirror'}
          </Text>
        </View>
        <Chip label={modeLabel} tone={modeTone} />
      </View>

      <View style={styles.badgeRow} testID="hw-mirror-pin-state">
        <Chip label={pinBadge.label} tone={pinBadge.tone} />
      </View>

      {frameError && (
        <Text accessibilityRole="alert" style={styles.errorText}>
          {language === 'ko' ? '수신한 텔레메트리 프레임 형식이 올바르지 않습니다.' : 'Received telemetry frame format is invalid.'}
        </Text>
      )}

      {/* Physical PCB Digital Twin */}
      <View style={styles.pcb} accessible accessibilityLabel={language === 'ko' ? '하드월렛 보드 4-LED 및 4-SW 패널' : 'Hardware wallet 4-LED and 4-SW panel'}>
        <View style={styles.pcbHeader}>
          <Text style={styles.pcbBrand}>NU-54V-DK</Text>
          <Text style={styles.pcbMeta}>
            {`BLE #${snapshot.bleEpoch} · ${uptimeSec}s`}
          </Text>
        </View>

        {/* 4-LED Indicator Bank */}
        <View style={styles.ledSection}>
          <Text style={styles.pcbCaption}>{language === 'ko' ? '4-LED 상태 표시등' : '4-LED Indicators'}</Text>
          <View style={styles.ledRow}>
            {LED_ITEMS.map(item => {
              const lit = (snapshot.ledActiveMask & item.bit) !== 0;
              return (
                <View key={item.name} style={styles.ledCell} testID={`hw-led-${item.name.toLowerCase()}`}>
                  <View style={[styles.ledBulb, lit ? styles.ledLit : styles.ledDim]} />
                  <Text style={[styles.ledName, lit && styles.ledNameLit]}>{item.name}</Text>
                  <Text style={styles.ledStateText}>{lit ? 'ON' : 'OFF'}</Text>
                </View>
              );
            })}
          </View>
          <Text style={styles.patternLine} testID="hw-mirror-led-pattern">
            {`${pattern.name} · ${pattern.text}`}
          </Text>
          <Text style={styles.subMeta}>
            {language === 'ko'
              ? `점등 LED: ${activeLeds.length ? activeLeds.join(', ') : '없음'}`
              : `Lit LEDs: ${activeLeds.length ? activeLeds.join(', ') : 'None'}`}
          </Text>
        </View>

        {/* 4-SW Physical Buttons */}
        <View style={styles.swSection}>
          <Text style={styles.pcbCaption}>{language === 'ko' ? '4-SW 물리 버튼' : '4-SW Physical Buttons'}</Text>
          <View style={styles.swRow}>
            {SWITCH_ITEMS.map(sw => {
              const debounced = (snapshot.swDebouncedMask & sw.bit) !== 0;
              const raw = (snapshot.swRawMask & sw.bit) !== 0;
              const pressed = debounced || raw;
              return (
                <View
                  key={sw.name}
                  style={[styles.swPad, pressed && styles.swPadPressed]}
                  testID={`hw-sw-${sw.name.toLowerCase()}`}
                >
                  <View style={[styles.swCap, pressed && styles.swCapPressed]} />
                  <Text style={[styles.swName, pressed && styles.swNamePressed]}>{sw.name}</Text>
                  <Text style={styles.swRole}>{language === 'ko' ? sw.roleKo : sw.roleEn}</Text>
                  <Text style={styles.swStatus}>
                    {debounced ? (language === 'ko' ? '눌림' : 'HELD') : raw ? (language === 'ko' ? '감지' : 'RAW') : '—'}
                  </Text>
                </View>
              );
            })}
          </View>
          <Text style={styles.subMeta}>
            {language === 'ko'
              ? `눌린 버튼: ${activeSwitches.length ? activeSwitches.join(', ') : '없음'}${snapshot.lastHoldMs > 0 ? ` · 최근 유지 ${snapshot.lastHoldMs}ms` : ''}`
              : `Pressed: ${activeSwitches.length ? activeSwitches.join(', ') : 'None'}${snapshot.lastHoldMs > 0 ? ` · Last hold ${snapshot.lastHoldMs}ms` : ''}`}
          </Text>
          {chord && (
            <View style={styles.chordBanner} testID="hw-mirror-chord">
              <Text style={styles.chordText}>{chord}</Text>
            </View>
          )}
        </View>

        {snapshot.progressPct > 0 && (
          <View style={styles.progressWrap}>
            <View style={styles.progressTrack}>
              <View style={[styles.progressFill, {width: `${snapshot.progressPct}%`}]} />
            </View>
            <Text style={styles.subMeta}>{`${language === 'ko' ? '진행률' : 'Progress'} ${snapshot.progressPct}%`}</Text>
          </View>
        )}
      </View>

      {/* Next-Action Contextual Guide */}
      <View style={styles.guideBox} testID="hw-mirror-guide">
        <Text style={styles.guideTitle}>{language === 'ko' ? '다음 하드웨어 조작 안내' : 'Next Hardware Action'}</Text>
        <Text style={styles.guideBody} accessibilityLiveRegion="polite">
          {nextGuide}
        </Text>
      </View>

      {onRefresh && (
        <KitButton
          label={language === 'ko' ? '하드웨어 상태 새로고침' : 'Refresh Hardware Telemetry'}
          run={onRefresh}
          disabled={busy}
          variant="secondary"
        />
      )}
    </Card>
  );
}

const styles = StyleSheet.create({
  root: {gap: space.m},
  header: {flexDirection: 'row', justifyContent: 'space-between', alignItems: 'flex-start', gap: space.s, flexWrap: 'wrap'},
  titleBlock: {flex: 1, minWidth: 180, gap: 2},
  badgeRow: {flexDirection: 'row', flexWrap: 'wrap', gap: space.s},
  errorText: {fontFamily: font, fontSize: 13, color: color.danger},
  pcb: {
    backgroundColor: '#0e2a1f',
    borderRadius: radius.m,
    borderWidth: 1.5,
    borderColor: '#3f6a54',
    padding: space.m,
    gap: space.m,
  },
  pcbHeader: {flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center'},
  pcbBrand: {fontFamily: font, fontSize: 13, fontWeight: '800', color: color.mint, letterSpacing: 0.6},
  pcbMeta: {fontFamily: 'monospace', fontSize: 12, color: color.onGreenSoft},
  pcbCaption: {fontFamily: font, fontSize: 12, fontWeight: '700', color: color.mint, marginBottom: 4},
  ledSection: {gap: 4},
  ledRow: {flexDirection: 'row', justifyContent: 'space-between', gap: 8},
  ledCell: {
    flex: 1,
    alignItems: 'center',
    backgroundColor: '#16392b',
    borderRadius: radius.s,
    paddingVertical: 8,
    paddingHorizontal: 4,
    gap: 4,
  },
  ledBulb: {width: 14, height: 14, borderRadius: 7},
  ledLit: {backgroundColor: color.mint, borderWidth: 2, borderColor: '#ffffff'},
  ledDim: {backgroundColor: '#365546'},
  ledName: {fontFamily: font, fontSize: 11, fontWeight: '700', color: color.onGreenSoft},
  ledNameLit: {color: '#ffffff'},
  ledStateText: {fontFamily: 'monospace', fontSize: 10, color: color.onGreenSoft},
  patternLine: {fontFamily: font, fontSize: 13, fontWeight: '700', color: '#ffffff', marginTop: 4},
  subMeta: {fontFamily: font, fontSize: 12, color: color.onGreenSoft},
  swSection: {gap: 4},
  swRow: {flexDirection: 'row', justifyContent: 'space-between', gap: 6},
  swPad: {
    flex: 1,
    alignItems: 'center',
    backgroundColor: '#16392b',
    borderRadius: radius.s,
    borderWidth: 1,
    borderColor: '#48745e',
    paddingVertical: 8,
    paddingHorizontal: 4,
    gap: 3,
  },
  swPadPressed: {backgroundColor: '#255a44', borderColor: color.mint, borderWidth: 2},
  swCap: {width: 16, height: 16, borderRadius: 8, backgroundColor: '#5c8770'},
  swCapPressed: {backgroundColor: color.mint},
  swName: {fontFamily: font, fontSize: 12, fontWeight: '800', color: color.onGreenSoft},
  swNamePressed: {color: '#ffffff'},
  swRole: {fontFamily: font, fontSize: 10, color: color.onGreenSoft, textAlign: 'center'},
  swStatus: {fontFamily: 'monospace', fontSize: 10, fontWeight: '700', color: color.mint},
  chordBanner: {backgroundColor: color.amberBg, borderRadius: radius.s, padding: 8, marginTop: 4},
  chordText: {fontFamily: font, fontSize: 12, fontWeight: '700', color: '#5a3b05'},
  progressWrap: {gap: 4},
  progressTrack: {height: 6, borderRadius: 3, backgroundColor: '#274d3d', overflow: 'hidden'},
  progressFill: {height: 6, backgroundColor: color.mint},
  guideBox: {backgroundColor: color.mintSoft, borderRadius: radius.m, padding: space.m, gap: 4},
  guideTitle: {fontFamily: font, fontSize: 13, fontWeight: '800', color: color.deep},
  guideBody: {fontFamily: font, fontSize: 14, lineHeight: 20, color: color.ink},
});
