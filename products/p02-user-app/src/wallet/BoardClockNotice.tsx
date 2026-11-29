import React, {useEffect, useState, useSyncExternalStore} from 'react';
import {StyleSheet, Text, View} from 'react-native';
import {color, font, radius} from '../ui/theme.ts';
import {boardClockSaid, boardClockSentences, boardClockVisit, leaveBoardClock, stayBoardClock, watchBoardClock, type BoardClockPlace} from './boardClock.ts';

/**
 * The one sentence a customer reads when the board's clock could not be set without them (boardClock.ts). It stands on
 * every screen that opens a board session, at the `place` of those sessions, and is empty while there is nothing to
 * do. `host` names the screen: it shows what a request that began while it was up has to say, never what a request
 * made before it came up, or on another screen, says.
 */
export function BoardClockNotice({host, place = 'orders', t = text => text}: {host: string; place?: BoardClockPlace; t?: (text: string) => string}) {
  const [since] = useState(() => boardClockVisit(place, host));
  useEffect(() => {
    stayBoardClock(place, host, since);
    return () => leaveBoardClock(place, host);
  }, [place, host, since]);
  const said = useSyncExternalStore(watchBoardClock, () => boardClockSaid(place), () => boardClockSaid(place));
  if (!said || said.began <= since) return null;
  return <View style={styles.notice} testID="board-clock-notice">
    <Text accessibilityLiveRegion="polite" style={styles.text}>{t(boardClockSentences[said.notice])}</Text>
  </View>;
}

const styles = StyleSheet.create({
  notice: {borderRadius: radius.m, padding: 14, backgroundColor: color.amberBg},
  text: {fontFamily: font, fontSize: 15, lineHeight: 22, color: color.ink},
});
