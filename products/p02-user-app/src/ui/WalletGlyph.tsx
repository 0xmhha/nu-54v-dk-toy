import React from 'react';
import {StyleSheet, View} from 'react-native';
import {color} from './theme.ts';

/**
 * A small wallet drawn with Views (no image, no vector library): a body, the flap that holds a card, and its clasp.
 * Decorative: the board's name beside it is what a screen reader reads.
 */
export function WalletGlyph({size = 24}: {size?: number}) {
  const scale = size / 24;
  return <View accessibilityElementsHidden importantForAccessibility="no-hide-descendants" testID="wallet-glyph"
    style={[styles.frame, {width: size, height: size}]}>
    <View style={[styles.body, {width: 22 * scale, height: 16 * scale, borderRadius: 4 * scale, borderWidth: 2 * scale, top: 5 * scale}]} />
    <View style={[styles.flap, {width: 9 * scale, height: 8 * scale, borderRadius: 2.5 * scale, borderWidth: 2 * scale, top: 9 * scale, right: 1 * scale}]} />
    <View style={[styles.clasp, {width: 3 * scale, height: 3 * scale, borderRadius: 1.5 * scale, top: 11.5 * scale, right: 4 * scale}]} />
  </View>;
}

const styles = StyleSheet.create({
  frame: {justifyContent: 'center'},
  body: {position: 'absolute', left: 1, borderColor: color.ink},
  flap: {position: 'absolute', borderColor: color.ink, backgroundColor: color.sheet},
  clasp: {position: 'absolute', backgroundColor: color.ink},
});
