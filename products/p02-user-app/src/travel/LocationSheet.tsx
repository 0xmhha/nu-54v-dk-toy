import {useState} from 'react';
import {Pressable, StyleSheet, Text, View} from 'react-native';
import {NoticePage} from '../legal/LegalScreens.tsx';
import {notice} from '../legal/notices.ts';
import {useInnerBack} from '../ui/innerBack.ts';

function Button({label, onPress, disabled}: {label: string; onPress: () => void; disabled?: boolean}) {
  return <Pressable accessibilityRole="button" accessibilityLabel={label} accessibilityState={{disabled}} disabled={disabled}
    style={[styles.button, disabled && styles.disabled]} onPress={onPress}><Text>{label}</Text></Pressable>;
}

/** The separate agreement asked before the phone's location is read for the first time. */
export function LocationSheet({agree, decline, busy, failed}: {agree: () => void; decline: () => void; busy: boolean; failed: boolean}) {
  const [reading, setReading] = useState(false);
  useInnerBack(reading, () => setReading(false));
  const document = notice('location', 'ko');
  if (reading && document) return <View style={styles.sheet} testID="travel-location-notice">
    <NoticePage document={document} language="ko" />
    <Button label="돌아가기" onPress={() => setReading(false)} />
  </View>;
  return <View style={styles.sheet} testID="travel-location-sheet">
    <Text accessibilityRole="header" style={styles.title}>가까운 여행지를 위해 위치를 읽어도 될까요?</Text>
    <Text>대략적인 위치만 읽습니다. 정확한 위치(GPS)는 요청하지 않습니다.</Text>
    <Text>여행지 찾기에 들어올 때와 "내 위치로"를 누를 때만 읽습니다.</Text>
    <Text>읽은 위치는 가까운 장소를 찾는 요청에만 실어 보내고, 앱은 저장하지 않습니다.</Text>
    <Text>동의하지 않아도 지역을 골라 장소를 찾을 수 있습니다. 안내의 판이 바뀌면 다시 묻습니다.</Text>
    {failed && <Text accessibilityRole="alert">동의를 저장하지 못했습니다. 다시 시도하세요.</Text>}
    <View style={styles.row}>
      <Button label="동의" disabled={busy} onPress={agree} />
      <Button label="동의 안 함" disabled={busy} onPress={decline} />
      {!!document && <Button label="위치 안내 읽기" onPress={() => setReading(true)} />}
    </View>
  </View>;
}

const styles = StyleSheet.create({
  sheet: {backgroundColor: '#f1f6f3', borderColor: '#cfe0d6', borderWidth: 1, borderRadius: 10, padding: 12, marginVertical: 8, gap: 6},
  title: {fontSize: 17, fontWeight: '700'},
  row: {flexDirection: 'row', flexWrap: 'wrap', gap: 8},
  button: {alignItems: 'center', borderRadius: 5, backgroundColor: '#e5ede9', padding: 12},
  disabled: {opacity: 0.5},
});
