// W04 and W06 without anything to type (board-held-enrollment.md 6 and 11): the find button looks for boards at once,
// and a board picked from the list is checked by its own document before the phone keeps it or asks anything of it.
import React from 'react';
import Renderer from 'react-test-renderer';
import {Platform, TextInput} from 'react-native';
import {WalletHome} from '../src/wallet/WalletHome';
import {registrationFailureReason, weakPinSentence} from '../src/wallet/boardEnrollment';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
let mockStored = '';
const mockScanOwner = jest.fn(), mockDiscovery = jest.fn(), mockDiscover = jest.fn(), mockPinned = jest.fn(), mockConnect = jest.fn();
const mockRegister = jest.fn(), mockBeginLost = jest.fn(), mockClock = jest.fn();
let mockName = 'NU54V', mockClockAnswer: 'told' | 'none' = 'told';
/** Where a session double waits for the test; by default it does not. */
let mockHold: () => Promise<unknown> = async () => {};
let mockMaker: string | undefined, mockPinSteps: {entry: 1 | 2; kept: number}[] = [];
let mockPinStart = false, mockAfterConfirm: () => Promise<unknown> = async () => {};
let mockConnectFails = false, mockRefuse = false, mockScanHold: () => Promise<unknown> = async () => {}, mockHeard = ['other-111111', 'board-222222'];
const mockDevice = '34'.repeat(29) + 'a1b2c3', mockOwner = 'ab'.repeat(32), mockAuthority = '04' + '5a'.repeat(64);
const mockEnrollment = {version: 2, device: mockDevice, boardSPKI: '24'.repeat(32), ca: 'Q0E=', certificateChain: ['MA==']};
jest.mock('../src/wallet/enrollmentAuthorityDeployment.ts', () => ({approvedEnrollmentAuthorities: undefined}));
const mockLines: string[] = [];
jest.mock('../src/wallet/boardEnrollment.ts', () => {
  const actual = jest.requireActual('../src/wallet/boardEnrollment.ts');
  // Every status line drawn, in order: what the owner saw while each step ran.
  return {...actual, enrollmentAuthorities: () => [mockAuthority],
    boardCheckLine: (state: never) => { const line = actual.boardCheckLine(state); if (mockLines[mockLines.length - 1] !== line) mockLines.push(line); return line; }};
});
jest.mock('../src/specs/NativeOwnerWallet.ts', () => ({__esModule: true, default: {setHomeProtection: async () => {}, loadProfile: async () => mockStored,
  saveProfile: async (value: string) => { mockStored = value; },
  compareAndSaveProfile: async (expected: string, next: string) => { if (expected !== mockStored) return false; mockStored = next; return true; }}}));
jest.mock('../src/specs/NativeRenterBle.ts', () => ({__esModule: true, default: {loadDevices: async () => '[]',
  onScan: (listener: (value: string) => void) => {
    for (const address of mockHeard) listener(JSON.stringify({name: mockName, address, ...(mockMaker === undefined ? {} : {maker: mockMaker})}));
    return {remove() {}};
  },
  scanOwner: async (...args: unknown[]) => { mockScanOwner(...args); await mockScanHold(); }}}));
jest.mock('../src/wallet/ownerSession.ts', () => ({OwnerSession: class {
  permitRefused = false;
  mockProfile: unknown;
  registrationRefused = false;
  registrationClock: boolean | undefined;
  constructor(_ble: unknown, _native: unknown, mockProfile?: unknown) {
    this.mockProfile = mockProfile;
    if (mockProfile) mockPinned(mockProfile);
  }
  static async discovery(...args: unknown[]) { mockDiscovery(...args); return new this(args[0], args[1]); }
  async discover(...args: unknown[]) { return mockDiscover(...args); }
  async connect(handle: string) { mockConnect(handle); if (mockConnectFails) throw new Error('OWNER_TLS_PIN'); }
  close() {}
  async identity() { return {fingerprint: mockOwner}; }
  async status() { return {state: 'new', device: mockDevice, owner: '00'.repeat(32), generation: 0n, root: 2, profile: 1, backedUp: false}; }
  async register(confirm: () => void, onClock?: () => void, onPinStart?: () => void, onPinProgress?: (pin: {entry: 1 | 2; kept: number}) => void) {
    await mockRegister(this.mockProfile);
    if (mockRefuse) { this.registrationRefused = true; throw new Error('OWNER_DISCONNECTED'); }
    // The phone's time, sent in the registration session between the challenge and the proof.
    onClock?.();
    mockClock(this.mockProfile);
    await mockHold();
    this.registrationClock = mockClockAnswer === 'told';
    confirm();
    await mockAfterConfirm();
    if (mockPinStart) { onPinStart?.(); await mockAfterConfirm(); }
    for (const step of mockPinSteps) { onPinProgress?.(step); await mockAfterConfirm(); }
    return {state: 'active', device: mockDevice, owner: mockOwner, generation: 1n, root: 2, profile: 1, backedUp: false};
  }
  async beginLostPhone() {
    mockBeginLost(this.mockProfile);
    return {challenge: '22'.repeat(130), device: mockDevice, replacement: mockOwner, generation: 1n, address: '0x' + '12'.repeat(20)};
  }
}}));

const initialPlatform = Platform.OS;
afterAll(() => Object.defineProperty(Platform, 'OS', {value: initialPlatform, configurable: true}));
const removed = ['발급 등록서', '기기 식별값', '발급 문서의 서버 공개키 지문'];
const app = () => <WalletHome permission={async () => true} honorExistingRental={false} rental={() => {}} orders={() => {}} />;
async function tap(tree: Renderer.ReactTestRenderer, label: string, index = 0) {
  await Renderer.act(async () => {
    const items = tree.root.findAll(node => node.props.accessibilityLabel === label && typeof node.props.onPress === 'function');
    expect(items[index]).toBeDefined();
    items[index].props.onPress();
  });
}
const screen = (tree: Renderer.ReactTestRenderer) => JSON.stringify(tree.toJSON());
const status = (tree: Renderer.ReactTestRenderer) => {
  const line = tree.root.findAll(node => node.props.testID === 'board-check-status' && typeof node.props.children === 'string')[0];
  return line?.props.children as string | undefined;
};
const rows = (tree: Renderer.ReactTestRenderer) => tree.root.findAll(node => typeof node.type === 'string' && /^board-row-\d+$/.test(node.props.testID ?? '') && typeof node.props.children === 'string')
  .map(node => node.props.children as string);
const fields = (tree: Renderer.ReactTestRenderer) => tree.root.findAllByType(TextInput).map(node => node.props.accessibilityLabel as string);
beforeEach(() => {
  mockStored = '';
  mockLines.length = 0;
  mockHold = async () => {};
  mockRefuse = false;
  mockConnectFails = false;
  mockPinStart = false;
  mockMaker = undefined;
  mockPinSteps = [];
  mockAfterConfirm = async () => {};
  mockScanHold = async () => {};
  mockHeard = ['other-111111', 'board-222222'];
  mockName = 'NU54V';
  mockClockAnswer = 'told';
  for (const mock of [mockScanOwner, mockDiscovery, mockDiscover, mockPinned, mockConnect, mockRegister, mockBeginLost, mockClock]) mock.mockReset();
  mockDiscover.mockResolvedValue({enrollment: mockEnrollment, status: {state: 'new', device: mockDevice, generation: 0n}});
  Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true});
});

test('the find button starts the Bluetooth scan with nothing typed (the reported fault)', async () => {
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    expect(fields(tree).filter(label => removed.includes(label))).toEqual([]);
    await tap(tree, '하드월렛 기기 찾기');
    expect(mockScanOwner).toHaveBeenCalledTimes(1);
    expect(screen(tree)).toContain('기기 목록에서 보드를 선택하세요');
    // One board under rotating addresses: listed once, under the address heard last.
    expect(tree.root.findAll(node => node.props.accessibilityLabel === '기기 등록 시작' && typeof node.props.onPress === 'function')).toHaveLength(1);
    expect(rows(tree)).toEqual(['NU54V · 확인 전']);
    expect(status(tree)).toBe('찾은 보드 1대');
    // Looking for boards writes nothing and opens no session.
    expect(mockStored).toBe('');
    expect(mockDiscovery).not.toHaveBeenCalled();
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('a picked board is checked by its document, kept, shown by its ID suffix and registered in a pinned session', async () => {
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작', 0);
    expect(mockDiscovery).toHaveBeenCalledTimes(1);
    expect(mockDiscover.mock.calls).toEqual([['board-222222', [mockAuthority], false, expect.any(Function)]]);
    // The board the document names is kept before anything is asked of it, and every later session is pinned to it.
    expect(JSON.parse(mockStored)).toMatchObject({mode: 'personal', enrollment: mockEnrollment});
    // Registration in one pinned session, which also carries the phone's time; nothing after it.
    expect(mockPinned.mock.calls).toEqual([[mockEnrollment]]);
    expect(mockConnect.mock.calls).toEqual([['board-222222']]);
    expect(mockRegister.mock.calls).toEqual([[mockEnrollment]]);
    expect(mockClock.mock.calls).toEqual([[mockEnrollment]]);
    expect(status(tree)).toBe('등록 완료 · 보드 시각을 휴대전화 시각으로 맞췄습니다');
    expect(screen(tree)).toContain('이 휴대전화의 소유자 등록을 기기에서 확인했습니다.');
    const suffix = tree.root.findAll(node => node.props.testID === 'board-id-suffix')[0];
    expect(JSON.stringify(suffix.props.children)).toContain('a1b2c3');
    expect(screen(tree)).toContain('보드 라벨의 끝 6자리와 같은지 확인하세요');
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('a board its document does not vouch for is neither kept nor asked anything', async () => {
  mockDiscover.mockRejectedValue(new Error('BOARD_DOCUMENT_SIGNATURE'));
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작', 0);
    expect(screen(tree)).toContain('이 보드는 이 앱이 아는 운영자가 발급하지 않았습니다');
    expect(mockStored).toBe('');
    expect(mockPinned).not.toHaveBeenCalled();
    expect(mockRegister).not.toHaveBeenCalled();
    expect(tree.root.findAll(node => node.props.testID === 'board-id-suffix')).toHaveLength(0);
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('W06 asks for nothing to type: the lost-phone and the restore routes check the board they pick', async () => {
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '분실 복구');
    await tap(tree, '잃어버린 휴대전화 교체');
    expect(fields(tree)).toEqual([]);
    expect(tree.root.findAll(node => /^w06-board-enrollment-/.test(node.props.testID ?? ''))).toHaveLength(0);
    expect(tree.root.findAll(node => node.props.testID === 'w06-board-check-guide').length).toBeGreaterThan(0);
    await tap(tree, '하드월렛 기기 찾기');
    expect(mockScanOwner).toHaveBeenCalledTimes(1);
    await tap(tree, '분실한 휴대전화 교체 요청', 0);
    // The original board has the lost phone as its owner: its document is read all the same.
    expect(mockDiscover.mock.calls).toEqual([['board-222222', [mockAuthority], true, expect.any(Function)]]);
    expect(mockBeginLost.mock.calls).toEqual([[mockEnrollment]]);
    // A recovery keeps its board for itself; the wallet's own enrollment is not written.
    expect(mockStored).toBe('');

    await tap(tree, '복구 방법으로 돌아가기');
    await tap(tree, '분실한 보드 복원');
    expect(fields(tree).filter(label => removed.includes(label))).toEqual([]);
    expect(tree.root.findAll(node => /^w06-board-enrollment-/.test(node.props.testID ?? ''))).toHaveLength(0);
    await tap(tree, '새 기기 찾기');
    expect(mockScanOwner).toHaveBeenCalledTimes(2);
    await Renderer.act(async () => {
      tree.root.findAll(node => node.props.testID === 'w06-recover-candidate-1' && typeof node.props.onPress === 'function')[0].props.onPress();
    });
    expect(mockDiscover.mock.calls[1]).toEqual(['board-222222', [mockAuthority], true, expect.any(Function)]);
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('the status line names each step of the check, and the step a silent board failed at', async () => {
  const seen: string[] = [];
  mockDiscover.mockImplementation(async (_handle: string, _keys: string[], _replacing: boolean, progress: (step: string) => void) => {
    progress('secure');
    progress('status');
    throw new Error('OWNER_DISCONNECTED');
  });
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    seen.push(status(tree)!);
    await tap(tree, '기기 등록 시작', 0);
    seen.push(status(tree)!);
    expect(seen).toEqual(['찾은 보드 1대', '실패 · 상태 요청: 보드가 응답하지 않음(상태 요청)']);
    mockDiscover.mockImplementation(async (_handle: string, _keys: string[], _replacing: boolean, progress: (step: string) => void) => {
      progress('secure');
      progress('status');
      progress('document');
      throw new Error('OWNER_DISCONNECTED');
    });
    await tap(tree, '기기 등록 시작', 0);
    expect(status(tree)).toBe('실패 · 등록서 요청: 보드가 응답하지 않음(등록서 요청)');
    mockDiscover.mockImplementation(async () => { throw new Error('BOARD_DOCUMENT_SIGNATURE'); });
    await tap(tree, '기기 등록 시작', 0);
    expect(status(tree)).toBe('실패 · 연결: 이 보드는 이 앱이 아는 운영자가 발급하지 않았습니다. 보드를 등록하지 않았습니다.');
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('the steps of a check that passes are shown as they come, then the time sent with the registration', async () => {
  // Each step waits for the test, which reads the line the owner sees then.
  const gates: (() => void)[] = [];
  const hold = () => new Promise<void>(resolve => { gates.push(resolve); });
  const next = async () => { await Renderer.act(async () => { gates.shift()!(); await new Promise(resolve => setTimeout(resolve, 0)); }); };
  mockDiscover.mockImplementation(async (_handle: string, _keys: string[], _replacing: boolean, progress: (step: string) => void) => {
    await hold();
    for (const step of ['secure', 'status', 'document']) {
      progress(step);
      await hold();
    }
    return {enrollment: mockEnrollment, status: {state: 'new', device: mockDevice, generation: 0n}};
  });
  mockRegister.mockImplementation(() => hold());
  mockHold = hold;
  let tree!: Renderer.ReactTestRenderer;
  const seen: (string | undefined)[] = [];
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    seen.push(status(tree));
    await tap(tree, '기기 등록 시작', 0);
    seen.push(status(tree));
    for (let step = 0; step < 6; step++) {
      await next();
      seen.push(status(tree));
    }
    expect(seen).toEqual(['찾은 보드 1대', '연결 중', '연결됨 · 보안 연결 중', '보드 확인 중', '보드 확인 중',
      '보드 확인됨 · ID 끝 6자리 a1b2c3', '보드 시각 맞추는 중', '등록 완료 · 보드 시각을 휴대전화 시각으로 맞췄습니다']);
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('a board that does not hold the time still gets registered, and the owner is told the time was not set', async () => {
  mockClockAnswer = 'none';
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작', 0);
    expect(mockRegister).toHaveBeenCalledTimes(1);
    expect(screen(tree)).toContain('이 휴대전화의 소유자 등록을 기기에서 확인했습니다.');
    expect(status(tree)).toBe('등록 완료 · 보드 시각은 등록 뒤 맞추지 못했습니다');
    expect(mockConnect).toHaveBeenCalledTimes(1);
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('a board without an advertised name is listed as a hardware wallet board', async () => {
  mockName = '';
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    expect(screen(tree)).toContain('하드월렛 보드');
    expect(screen(tree)).not.toContain('이름이 표시되지 않는 기기');
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('the search shows a spinner and counts its seconds down, then the boards it found or what to do', async () => {
  let release = () => {};
  mockScanHold = () => new Promise<void>(resolve => { release = resolve; });
  const busy = (tree: Renderer.ReactTestRenderer) => tree.root.findAll(node => node.props.testID === 'board-check-busy' && node.props.accessibilityLabel === '진행 중').length > 0;
  jest.useFakeTimers({doNotFake: ['nextTick', 'setImmediate', 'queueMicrotask']});
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    expect(status(tree)).toBe('하드월렛 기기를 찾는 중… 6초');
    expect(busy(tree)).toBe(true);
    await Renderer.act(async () => { jest.advanceTimersByTime(2100); });
    expect(status(tree)).toBe('하드월렛 기기를 찾는 중… 4초');
    await Renderer.act(async () => { release(); });
    expect(status(tree)).toBe('찾은 보드 1대');
    expect(busy(tree)).toBe(false);
    mockHeard = [];
    mockScanHold = async () => {};
    await tap(tree, '하드월렛 기기 찾기');
    expect(status(tree)).toBe('보드를 찾지 못했습니다. 보드의 SW4를 1초 이상 누른 뒤 다시 찾으세요.');
  } finally {
    jest.useRealTimers();
    await Renderer.act(async () => tree?.unmount());
  }
});

test('a spinner stands beside a step of the check while it runs', async () => {
  let release = () => {};
  mockDiscover.mockImplementation(() => new Promise(resolve => { release = () => resolve({enrollment: mockEnrollment, status: {state: 'new', device: mockDevice, generation: 0n}}); }));
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작', 0);
    expect(status(tree)).toBe('연결 중');
    expect(tree.root.findAll(node => node.props.testID === 'board-check-busy').length).toBeGreaterThan(0);
    await Renderer.act(async () => { release(); });
    expect(tree.root.findAll(node => node.props.testID === 'board-check-busy')).toHaveLength(0);
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('a board that ends the session on the registration start is answered with the SW4 window', async () => {
  mockRefuse = true;
  const sentence = '보드의 SW4를 1초 이상 누른 뒤 120초 안에 다시 찾고 등록을 시작하세요.';
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작', 0);
    expect(screen(tree)).toContain(sentence);
    expect(status(tree)).toBe('실패 · 등록 시작: ' + sentence);
    expect(screen(tree)).not.toContain('기기 확인 결과를 받지 못했습니다');
    expect(mockClock).not.toHaveBeenCalled();
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('a board answering with the NU54 name is listed as NU54 하드월렛, with the wallet icon', async () => {
  mockName = 'NU54-HW-Wallet';
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    expect(rows(tree)).toEqual(['NU54 하드월렛 · 확인 전']);
    expect(tree.root.findAll(node => node.props.testID === 'wallet-glyph').length).toBeGreaterThan(0);
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('with a registered board, its card stands above the list, and a row is its own only after a pinned session reached it', async () => {
  mockName = 'NU54-HW-Wallet';
  mockStored = JSON.stringify({version: 2, exercised: true, mode: 'personal', enrollment: mockEnrollment});
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    const card = () => JSON.stringify(tree.root.findAll(node => node.props.testID === 'my-board-card')[0]?.findAll(node => typeof node.props.children === 'string').map(node => node.props.children));
    expect(card()).toContain('내 보드');
    expect(card()).toContain('NU54 하드월렛');
    expect(card()).toContain('ID 끝 6자리 a1b2c3');
    expect(card()).toContain('등록 상태 확인 전');
    await tap(tree, '하드월렛 기기 찾기');
    // Found, but not checked: the name alone says nothing about which board it is.
    expect(rows(tree).every(row => row === 'NU54 하드월렛 · 확인 전')).toBe(true);
    const index = rows(tree).length - 1;
    await tap(tree, '등록 상태 확인', index);
    expect(mockConnect).toHaveBeenCalledTimes(1);
    expect(rows(tree)[index]).toBe('내 보드 · 확인됨');
    expect(rows(tree).filter(row => row.startsWith('내 보드'))).toHaveLength(1);
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('a pinned session that does not reach the board leaves its row unchecked', async () => {
  mockStored = JSON.stringify({version: 2, exercised: true, mode: 'personal', enrollment: mockEnrollment});
  mockConnectFails = true;
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '등록 상태 확인', rows(tree).length - 1);
    expect(rows(tree).some(row => row.startsWith('내 보드'))).toBe(false);
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('a board naming its ID suffix is one row under the address heard last, named NU54 하드월렛 with the suffix', async () => {
  mockName = 'NU54 0a0b0c';
  mockStored = JSON.stringify({version: 2, exercised: true, mode: 'personal', enrollment: mockEnrollment});
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '하드월렛 기기 찾기');
    expect(rows(tree)).toEqual(['NU54 하드월렛 · 0a0b0c · 확인 전']);
    // The one row carries the address heard last.
    expect(tree.root.findAll(node => node.props.accessibilityLabel === '등록 상태 확인' && typeof node.props.onPress === 'function')).toHaveLength(1);
    await tap(tree, '등록 상태 확인', 0);
    expect(mockConnect.mock.calls).toEqual([['board-222222']]);
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('a board whose name carries the stored board ID suffix is shown as mine before connecting, and confirmed after', async () => {
  mockName = 'NU54 a1b2c3';
  mockStored = JSON.stringify({version: 2, exercised: true, mode: 'personal', enrollment: mockEnrollment});
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '하드월렛 기기 찾기');
    expect(rows(tree)).toEqual(['내 보드 · ID 끝 a1b2c3']);
    expect(mockConnect).not.toHaveBeenCalled();
    await tap(tree, '등록 상태 확인', 0);
    expect(rows(tree)).toEqual(['내 보드 · 확인됨']);
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('the NU54 names: with an ID suffix, the fixed name, and none', () => {
  const {boardName, boardNameSuffix} = jest.requireActual('../src/wallet/boardEnrollment.ts');
  expect(boardName('NU54 e18f0a')).toBe('NU54 하드월렛 · e18f0a');
  expect(boardName('NU54-HW-Wallet')).toBe('NU54 하드월렛');
  expect(boardName('')).toBe('하드월렛 보드');
  for (const name of ['NU54 E18F0A', 'NU54 e18f0', 'NU54  e18f0a', 'xNU54 e18f0a', 'NU54 e18f0a ']) expect(boardNameSuffix(name)).toBeUndefined();
});

test('the board telling SW1 switches the registration to the PIN guide; before it, the approval step stands', async () => {
  const gates: (() => void)[] = [];
  mockAfterConfirm = () => new Promise<void>(resolve => { gates.push(resolve); });
  mockPinStart = true;
  const panel = (tree: Renderer.ReactTestRenderer) => JSON.stringify(tree.root.findAll(node => node.props.testID === 'board-step-panel')
    .flatMap(node => node.findAll(child => typeof child.props.children === 'string').map(child => child.props.children)));
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작', 0);
    expect(screen(tree)).toContain('보드에서 SW1을 눌러 등록을 승인하세요.');
    expect(panel(tree)).toContain('승인하려면 SW1, 거절하려면 SW2를 짧게 누르세요.');
    expect(panel(tree)).not.toContain('보드에서 PIN을 정하세요');
    await Renderer.act(async () => { gates.shift()!(); await new Promise(resolve => setTimeout(resolve, 0)); });
    const guide = panel(tree);
    for (const text of ['보드에서 PIN을 정하세요', '1. 처음 입력', '2. 같은 PIN 한 번 더(확인)', '20초', '90초', 'SW1', 'SW3', 'SW2',
      '보드가 두 번째 입력을 기다리면 같은 PIN을 다시 입력하세요', 'LED 하나씩 차례로(1→2→3→4, 0.3초씩)'])
      expect(guide).toContain(text);
    expect(guide).not.toContain('승인하려면 SW1, 거절하려면 SW2를 짧게 누르세요.');
    await Renderer.act(async () => { gates.shift()!(); });
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('a board that does not tell SW1 keeps the approval step until the registration ends', async () => {
  const gates: (() => void)[] = [];
  mockAfterConfirm = () => new Promise<void>(resolve => { gates.push(resolve); });
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작', 0);
    expect(screen(tree)).not.toContain('보드에서 PIN을 정하세요');
    expect(screen(tree)).toContain('승인하려면 SW1, 거절하려면 SW2를 짧게 누르세요.');
    await Renderer.act(async () => { gates.shift()!(); });
    expect(screen(tree)).not.toContain('보드에서 PIN을 정하세요');
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('the board scan says whether its SW4 window is open; a closed one takes no registration until it is opened', async () => {
  const register = (tree: Renderer.ReactTestRenderer) => tree.root.findAll(node => node.props.accessibilityLabel === '기기 등록 시작' && typeof node.props.onPress === 'function')[0];
  const disabled = (node: Renderer.ReactTestInstance) => node.props.disabled === true || node.props.accessibilityState?.disabled === true;
  let tree!: Renderer.ReactTestRenderer;
  try {
    mockMaker = '4e3500';
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    expect(screen(tree)).toContain('보드의 SW4를 1초 이상 누르세요 (연결 창이 닫혀 있음)');
    expect(disabled(register(tree))).toBe(true);
    mockMaker = '4e3501';
    await tap(tree, '하드월렛 기기 찾기');
    expect(screen(tree)).toContain('연결 창 열림');
    expect(disabled(register(tree))).toBe(false);
    // A board of earlier firmware says nothing of its window: as before.
    mockMaker = undefined;
    await tap(tree, '하드월렛 기기 찾기');
    expect(tree.root.findAll(node => /^board-window-/.test(node.props.testID ?? ''))).toHaveLength(0);
    expect(disabled(register(tree))).toBe(false);
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

test('the PIN guide shows which entry the board is at and how many digits it kept, never a digit', async () => {
  const gates: (() => void)[] = [];
  mockAfterConfirm = () => new Promise<void>(resolve => { gates.push(resolve); });
  mockPinStart = true;
  mockPinSteps = [{entry: 1, kept: 2}, {entry: 1, kept: 4}, {entry: 2, kept: 1}];
  const pin = (tree: Renderer.ReactTestRenderer) => tree.root.findAll(node => node.props.testID === 'board-pin-progress' && typeof node.type === 'string')[0];
  const shown = (tree: Renderer.ReactTestRenderer) => JSON.stringify(tree.toJSON());
  const next = async () => { await Renderer.act(async () => { gates.shift()!(); await new Promise(resolve => setTimeout(resolve, 0)); }); };
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => { tree = Renderer.create(app()); });
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작', 0);
    await next(); // SW1 taken: the guide, no count yet
    expect(pin(tree)).toBeUndefined();
    await next();
    expect(pin(tree).props.accessibilityLabel).toBe('처음 입력 · 4자리 중 2자리 입력');
    expect(shown(tree)).toContain('●●○○');
    expect(shown(tree)).not.toContain('같은 PIN을 한 번 더 입력하세요');
    await next();
    expect(shown(tree)).toContain('●●●●');
    expect(shown(tree)).not.toContain('한 번 더 입력하세요');
    expect(shown(tree)).toContain('너무 단순한 숫자');
    await next();
    expect(pin(tree).props.accessibilityLabel).toBe('확인 입력 · 4자리 중 1자리 입력');
    expect(shown(tree)).toContain('●○○○');
    expect(shown(tree)).toContain('같은 PIN을 한 번 더 입력하세요');
    await next();
  } finally { await Renderer.act(async () => tree?.unmount()); }
});

describe('what the status line says once the board has answered the time request', () => {
  const busy = (tree: Renderer.ReactTestRenderer) => tree.root.findAll(node => node.props.testID === 'board-check-busy').length;
  const start = async (tree: Renderer.ReactTestRenderer) => {
    await tap(tree, '설치된 보드 연결');
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작', 0);
  };
  const failAfter = (calls: number) => {
    let seen = 0;
    mockAfterConfirm = async () => { if (++seen >= calls) throw new Error('OWNER_DISCONNECTED'); };
  };
  const run = async (body: (tree: Renderer.ReactTestRenderer) => Promise<void>) => {
    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => { tree = Renderer.create(app()); });
      await body(tree);
    } finally { await Renderer.act(async () => tree?.unmount()); }
  };

  test('SW1 taken and the PIN pending: no time-sync line, no spinner', async () => {
    mockAfterConfirm = () => new Promise<void>(() => {});
    await run(async tree => {
      await start(tree);
      expect(status(tree)).not.toBe('보드 시각 맞추는 중');
      expect(busy(tree)).toBe(0);
    });
  });

  test('the first PIN refused (board drops the link after entry 1) names the too-simple PIN rule', async () => {
    mockPinSteps = [{entry: 1, kept: 4}];
    failAfter(2);
    await run(async tree => {
      await start(tree);
      expect(status(tree)).toBe('실패 · 등록 시작: ' + registrationFailureReason('pin', {entry: 1, kept: 4}));
      expect(status(tree)).toContain('0000처럼 같은 숫자 넷');
      expect(busy(tree)).toBe(0);
    });
  });

  test('the link dropping after the confirm entry says the two PINs differed', async () => {
    mockPinSteps = [{entry: 1, kept: 4}, {entry: 2, kept: 4}];
    failAfter(3);
    await run(async tree => {
      await start(tree);
      expect(status(tree)).toContain('서로 달랐을 수 있습니다');
      expect(busy(tree)).toBe(0);
    });
  });

  test('a failure that is not a dropped link before the time request is not blamed on the clock', async () => {
    mockRegister.mockRejectedValue(new Error('OWNER_ALREADY_BOUND'));
    await run(async tree => {
      await start(tree);
      expect(status(tree)).not.toContain('시각');
      expect(busy(tree)).toBe(0);
    });
  });

  test('the board not answering after the time request fails at 시각 맞추기', async () => {
    mockHold = async () => { throw new Error('OWNER_DISCONNECTED'); };
    await run(async tree => {
      await start(tree);
      expect(status(tree)).toMatch(/^실패 · 시각 맞추기: /);
      expect(busy(tree)).toBe(0);
    });
  });
});

test.each([
  ['pin', {entry: 1, kept: 4}, '같은 숫자 넷'],
  ['pin', {entry: 2, kept: 4}, '서로 달랐을 수 있습니다'],
  ['pin', {entry: 1, kept: 2}, '입력 제한 시간'],
  ['approve', undefined, 'SW2로 거절'],
] as const)('registrationFailureReason(%s, %j) mentions %s', (reached, last, text) => {
  const reason = registrationFailureReason(reached, last as {entry: 1 | 2; kept: number} | undefined);
  expect(reason).toContain(text);
  if (reached === 'pin' && last?.entry === 1 && last.kept === 4) expect(reason).toContain(weakPinSentence);
});
