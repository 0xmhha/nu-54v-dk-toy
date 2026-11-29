import React, {useEffect, useState, useSyncExternalStore} from 'react';
import {AppState, StyleSheet, Text, View} from 'react-native';
import {color, font, radius} from '../ui/theme.ts';
import {
  boardClockSaid, boardClockSentences, boardClockVisit, closeBoardSessions, leaveBoardClock, stayBoardClock, watchBoardClock, type BoardClockPlace,
} from './boardClock.ts';

/**
 * The one sentence a customer reads when the board's clock could not be set without them (boardClock.ts). It stands on
 * every screen that opens a board session, at the `place` of those sessions, and is empty while there is nothing to
 * do. `host` names the screen: it shows what was said while it was up, never what another screen left behind.
 *
 * It is also what ends such a session with its screen: when the screen is left, or the app goes to the background,
 * the sessions that were waiting on it are closed (closeBoardSessions), so none goes on for a screen that is gone.
 */
export function BoardClockNotice({host, place = 'orders', t = text => text}: {host: string; place?: BoardClockPlace; t?: (text: string) => string}) {
  const [since] = useState(() => boardClockVisit(place, host));
  useEffect(() => {
    stayBoardClock(place, host, since);
    const background = AppState.addEventListener('change', state => { if (state !== 'active') closeBoardSessions(place); });
    return () => {
      background.remove();
      leaveBoardClock(place, host);
    };
  }, [place, host, since]);
  const said = useSyncExternalStore(watchBoardClock, () => boardClockSaid(place), () => boardClockSaid(place));
  if (!said || said.serial <= since) return null;
  return <View style={styles.notice} testID="board-clock-notice">
    <Text accessibilityLiveRegion="polite" style={styles.text}>{t(boardClockSentences[said.notice])}</Text>
  </View>;
}

const styles = StyleSheet.create({
  notice: {borderRadius: radius.m, padding: 14, backgroundColor: color.amberBg},
  text: {fontFamily: font, fontSize: 15, lineHeight: 22, color: color.ink},
});
