// W04 and W06 without anything to type (board-held-enrollment.md 6 and 11): the find button looks for boards at once,
// and a board picked from the list is checked by its own document before the phone keeps it or asks anything of it.
import React from 'react';
import Renderer from 'react-test-renderer';
import {Platform, TextInput} from 'react-native';
import {WalletHome} from '../src/wallet/WalletHome';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
let mockStored = '';
const mockScanOwner = jest.fn(), mockDiscovery = jest.fn(), mockDiscover = jest.fn(), mockPinned = jest.fn(), mockConnect = jest.fn();
const mockRegister = jest.fn(), mockBeginLost = jest.fn();
const mockDevice = '34'.repeat(31) + 'a1b2c3', mockOwner = 'ab'.repeat(32), mockAuthority = '04' + '5a'.repeat(64);
const mockEnrollment = {version: 2, device: mockDevice, boardSPKI: '24'.repeat(32), ca: 'Q0E=', certificateChain: ['MA==']};
jest.mock('../src/wallet/enrollmentAuthorityDeployment.ts', () => ({approvedEnrollmentAuthorities: undefined}));
jest.mock('../src/wallet/boardEnrollment.ts', () => ({...jest.requireActual('../src/wallet/boardEnrollment.ts'), enrollmentAuthorities: () => [mockAuthority]}));
jest.mock('../src/specs/NativeOwnerWallet.ts', () => ({__esModule: true, default: {setHomeProtection: async () => {}, loadProfile: async () => mockStored,
  saveProfile: async (value: string) => { mockStored = value; },
  compareAndSaveProfile: async (expected: string, next: string) => { if (expected !== mockStored) return false; mockStored = next; return true; }}}));
jest.mock('../src/specs/NativeRenterBle.ts', () => ({__esModule: true, default: {loadDevices: async () => '[]',
  onScan: (listener: (value: string) => void) => {
    for (const address of ['other-111111', 'board-222222']) listener(JSON.stringify({name: 'NU54V', address}));
    return {remove() {}};
  },
  scanOwner: async (...args: unknown[]) => mockScanOwner(...args)}}));
jest.mock('../src/wallet/ownerSession.ts', () => ({OwnerSession: class {
  permitRefused = false;
  mockProfile: unknown;
  constructor(_ble: unknown, _native: unknown, mockProfile?: unknown) { this.mockProfile = mockProfile; if (mockProfile) mockPinned(mockProfile); }
  static async discovery(...args: unknown[]) { mockDiscovery(...args); return new this(args[0], args[1]); }
  async discover(...args: unknown[]) { return mockDiscover(...args); }
  async connect(handle: string) { mockConnect(handle); }
  close() {}
  async identity() { return {fingerprint: mockOwner}; }
  async status() { return {state: 'new', device: mockDevice, owner: '00'.repeat(32), generation: 0n, root: 2, profile: 1, backedUp: false}; }
  async register(confirm: () => void) {
    mockRegister(this.mockProfile);
    confirm();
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
const fields = (tree: Renderer.ReactTestRenderer) => tree.root.findAllByType(TextInput).map(node => node.props.accessibilityLabel as string);
beforeEach(() => {
  mockStored = '';
  for (const mock of [mockScanOwner, mockDiscovery, mockDiscover, mockPinned, mockConnect, mockRegister, mockBeginLost]) mock.mockReset();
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
    expect(tree.root.findAll(node => node.props.accessibilityLabel === '기기 등록 시작' && typeof node.props.onPress === 'function')).toHaveLength(2);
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
    await tap(tree, '기기 등록 시작', 1);
    expect(mockDiscovery).toHaveBeenCalledTimes(1);
    expect(mockDiscover.mock.calls).toEqual([['board-222222', [mockAuthority], false]]);
    // The board the document names is kept before anything is asked of it, and every later session is pinned to it.
    expect(JSON.parse(mockStored)).toMatchObject({mode: 'personal', enrollment: mockEnrollment});
    expect(mockPinned.mock.calls).toEqual([[mockEnrollment]]);
    expect(mockConnect.mock.calls).toEqual([['board-222222']]);
    expect(mockRegister.mock.calls).toEqual([[mockEnrollment]]);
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
    await tap(tree, '기기 등록 시작', 1);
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
    await tap(tree, '분실한 휴대전화 교체 요청', 1);
    // The original board has the lost phone as its owner: its document is read all the same.
    expect(mockDiscover.mock.calls).toEqual([['board-222222', [mockAuthority], true]]);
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
      tree.root.findAll(node => node.props.testID === 'w06-recover-candidate-2' && typeof node.props.onPress === 'function')[0].props.onPress();
    });
    expect(mockDiscover.mock.calls[1]).toEqual(['board-222222', [mockAuthority], true]);
  } finally { await Renderer.act(async () => tree?.unmount()); }
});
