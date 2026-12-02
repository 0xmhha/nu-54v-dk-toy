// The connection window step names what the four LEDs do (firmware status_led.c P_MODE: all four on for 0.1 s and
// off for 1.9 s while the 120 s window is open), so the owner can tell that SW4 opened it.
import React from 'react';
import Renderer from 'react-test-renderer';
import {BoardStepPanel, pinChase, pinChaseMs} from '../src/wallet/BoardStepPanel';
import {boardSteps} from '../src/wallet/boardSteps';

test('the connection window step says how the LEDs flash', async () => {
  expect(boardSteps.window.led).toBe('네 개가 함께 2초마다 짧게(0.1초) 켜짐 · 120초 동안');
  let tree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => { tree = Renderer.create(<BoardStepPanel wait={{flow: 'register', step: 'window'}} t={text => text} />); });
  try {
    expect(JSON.stringify(tree.toJSON())).toContain('표시등 · 네 개가 함께 2초마다 짧게(0.1초) 켜짐 · 120초 동안');
  } finally { await Renderer.act(async () => tree.unmount()); }
});

test('the PIN chaser lights one LED at a time, LED1 to LED4 and round again, 0.3 s each', () => {
  expect(pinChaseMs).toBe(300);
  expect([0, 1, 2, 3, 4].map(pinChase)).toEqual([[1, 0, 0, 0], [0, 1, 0, 0], [0, 0, 1, 0], [0, 0, 0, 1], [1, 0, 0, 0]]);
  expect(boardSteps.pin.led).toBe('시작할 때 두 번, 입력하는 동안 LED 하나씩 차례로(1→2→3→4, 0.3초씩), 누를 때마다 짧게, 다음 자리로 넘어갈 때 0.5초, SW2로 지우면 짧게 한 번 뒤 0.3초');
});
