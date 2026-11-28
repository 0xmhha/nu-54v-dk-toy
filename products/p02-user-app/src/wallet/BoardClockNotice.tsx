import React, {useEffect, useSyncExternalStore} from 'react';
import {StyleSheet, Text, View} from 'react-native';
import {color, font, radius} from '../ui/theme.ts';
import {boardClockNotice, boardClockSentences, sayBoardClock, watchBoardClock} from './boardClock.ts';

/**
 * The one sentence a customer reads when the board's clock could not be set without them (boardClock.ts). It stands
 * where the board operation is shown and is empty while there is nothing to do; leaving the page forgets it.
 */
export function BoardClockNotice({t = text => text}: {t?: (text: string) => string}) {
  const notice = useSyncExternalStore(watchBoardClock, boardClockNotice, boardClockNotice);
  useEffect(() => () => sayBoardClock(undefined), []);
  if (!notice) return null;
  return <View style={styles.notice} testID="board-clock-notice">
    <Text accessibilityLiveRegion="polite" style={styles.text}>{t(boardClockSentences[notice])}</Text>
  </View>;
}

const styles = StyleSheet.create({
  notice: {borderRadius: radius.m, padding: 14, backgroundColor: color.amberBg},
  text: {fontFamily: font, fontSize: 15, lineHeight: 22, color: color.ink},
});
