// The connection window step names what the four LEDs do (firmware status_led.c P_MODE: all four on for 0.1 s and
// off for 1.9 s while the 120 s window is open), so the owner can tell that SW4 opened it.
import React from 'react';
import Renderer from 'react-test-renderer';
import {BoardStepPanel} from '../src/wallet/BoardStepPanel';
import {boardSteps} from '../src/wallet/boardSteps';

test('the connection window step says how the LEDs flash', async () => {
  expect(boardSteps.window.led).toBe('네 개가 함께 2초마다 짧게(0.1초) 켜짐 · 120초 동안');
  let tree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => { tree = Renderer.create(<BoardStepPanel wait={{flow: 'register', step: 'window'}} t={text => text} />); });
  try {
    expect(JSON.stringify(tree.toJSON())).toContain('표시등 · 네 개가 함께 2초마다 짧게(0.1초) 켜짐 · 120초 동안');
  } finally { await Renderer.act(async () => tree.unmount()); }
});
