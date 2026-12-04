import React from 'react';
import Renderer from 'react-test-renderer';
import {Platform, ScrollView} from 'react-native';
import {WalletHome} from '../src/wallet/WalletHome';
import {KitButton} from '../src/ui/kit';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const mockDevice = '34'.repeat(29) + 'a1b2c3';
const mockOwner = 'ab'.repeat(32);
const mockAuthority = '04' + '5a'.repeat(64);
const mockAccount = '0x' + '42'.repeat(20);
const mockReturnAddress = '0x' + '99'.repeat(20);
const mockEnrollment = {
  version: 2,
  device: mockDevice,
  boardSPKI: '24'.repeat(32),
  ca: 'Q0E=',
  certificateChain: ['MA=='],
};

let mockStored = '';
let mockMaker: string | undefined;
let mockRoot = 1;
let mockStatusState: 'new' | 'active' = 'new';
let mockStatusDevice = mockDevice;
let mockSpendingFails = false;
let mockDiscoverGate: (() => Promise<void>) | undefined;
let mockRegisterHook:
  | ((
      confirm: () => void,
      onClock?: () => void,
      onPinStart?: () => void,
      onPinProgress?: (pin: {entry: 1 | 2; kept: number}) => void,
    ) => Promise<void>)
  | undefined;
let mockSessionSeq = 0;

const mockScanOwner = jest.fn();
const mockDiscover = jest.fn();
const mockConnect = jest.fn();
const mockRegister = jest.fn();
const mockSpendingAccount = jest.fn();
const mockSpendingStatus = jest.fn();

jest.mock('../src/wallet/enrollmentAuthorityDeployment.ts', () => ({approvedEnrollmentAuthorities: undefined}));
jest.mock('../src/wallet/boardEnrollment.ts', () => {
  const actual = jest.requireActual('../src/wallet/boardEnrollment.ts');
  return {...actual, enrollmentAuthorities: () => [mockAuthority]};
});

jest.mock('../src/specs/NativeOwnerWallet.ts', () => ({
  __esModule: true,
  default: {
    setHomeProtection: async () => {},
    loadProfile: async () => mockStored,
    saveProfile: async (value: string) => {
      mockStored = value;
    },
    compareAndSaveProfile: async (expected: string, next: string) => {
      if (expected !== mockStored) return false;
      mockStored = next;
      return true;
    },
  },
}));

jest.mock('../src/specs/NativeRenterBle.ts', () => ({
  __esModule: true,
  default: {
    loadDevices: async () => '[]',
    onScan: (listener: (value: string) => void) => {
      listener(
        JSON.stringify({
          name: 'NU54 a1b2c3',
          address: 'board-222222',
          ...(mockMaker === undefined ? {} : {maker: mockMaker}),
        }),
      );
      return {remove() {}};
    },
    scanOwner: async (...args: unknown[]) => {
      mockScanOwner(...args);
    },
  },
}));

jest.mock('../src/wallet/ownerSession.ts', () => ({
  OwnerSession: class {
    readonly sessionId = ++mockSessionSeq;
    permitRefused = false;
    registrationRefused = false;
    registrationClock: boolean | undefined = true;
    static async discovery() {
      return new this();
    }
    async discover(...args: unknown[]) {
      mockDiscover(...args);
      if (mockDiscoverGate) await mockDiscoverGate();
      return {enrollment: mockEnrollment, status: {state: 'new', device: mockDevice, generation: 0n}};
    }
    async connect(handle: string) {
      mockConnect(handle, this.sessionId);
    }
    close() {}
    async identity() {
      return {fingerprint: mockOwner};
    }
    async status() {
      return {
        state: mockStatusState,
        device: mockStatusDevice,
        owner: mockStatusState === 'active' ? mockOwner : '00'.repeat(32),
        generation: mockStatusState === 'active' ? 1n : 0n,
        root: mockRoot,
        profile: 1,
        backedUp: false,
      };
    }
    async register(
      confirm: () => void,
      onClock?: () => void,
      onPinStart?: () => void,
      onPinProgress?: (pin: {entry: 1 | 2; kept: number}) => void,
    ) {
      mockRegister(this.sessionId);
      onClock?.();
      if (mockRegisterHook) {
        await mockRegisterHook(confirm, onClock, onPinStart, onPinProgress);
      } else {
        confirm();
        onPinStart?.();
        onPinProgress?.({entry: 1, kept: 2});
      }
      return {state: 'active', device: mockDevice, owner: mockOwner, generation: 1n, root: mockRoot, profile: 1, backedUp: false};
    }
    async spendingAccount(expected: {generation: bigint}) {
      mockSpendingAccount(expected, this.sessionId);
      if (mockSpendingFails) throw new Error('SPENDING_UNAVAILABLE');
      return mockAccount;
    }
    async spendingStatus(generation: bigint) {
      mockSpendingStatus(generation, this.sessionId);
      return {
        account: mockAccount,
        perPayment: 1000n,
        daily: 5000n,
        pinWait: 0,
        orderOpen: false,
        leftToday: 5000n,
        returnAddress: mockReturnAddress,
      };
    }
  },
}));

const initialPlatform = Platform.OS;
afterAll(() => Object.defineProperty(Platform, 'OS', {value: initialPlatform, configurable: true}));

const app = (tabbed = true) => (
  <WalletHome
    permission={async () => true}
    honorExistingRental={false}
    rental={() => {}}
    orders={() => {}}
    tabbed={tabbed}
    requestScreen={{screen: 'owner', nonce: 1}}
  />
);

const flush = () =>
  Renderer.act(async () => {
    for (let i = 0; i < 12; i++) await Promise.resolve();
  });

async function tap(tree: Renderer.ReactTestRenderer, label: string, index = 0) {
  await Renderer.act(async () => {
    const items = tree.root.findAll(node => node.props.accessibilityLabel === label && typeof node.props.onPress === 'function');
    expect(items[index]).toBeDefined();
    items[index].props.onPress();
  });
  await flush();
}

const treeText = (tree: Renderer.ReactTestRenderer) => JSON.stringify(tree.toJSON());

const stepPanelText = (tree: Renderer.ReactTestRenderer) =>
  JSON.stringify(
    tree.root
      .findAll(node => node.props.testID === 'board-step-panel')
      .flatMap(node => node.findAll(child => typeof child.props.children === 'string').map(child => child.props.children)),
  );

beforeEach(() => {
  Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true});
  mockStored = JSON.stringify({version: 2, exercised: true, mode: 'personal'});
  mockMaker = undefined;
  mockRoot = 1;
  mockStatusState = 'new';
  mockStatusDevice = mockDevice;
  mockSpendingFails = false;
  mockDiscoverGate = undefined;
  mockRegisterHook = undefined;
  mockSessionSeq = 0;
  for (const m of [mockScanOwner, mockDiscover, mockConnect, mockRegister, mockSpendingAccount, mockSpendingStatus]) {
    m.mockReset();
  }
});

test('pressing 기기 등록 시작 scrolls to top, transitions working -> approve -> pin (●●○○), and hides lower scan controls while active', async () => {
  const scrollToSpy = jest.spyOn(ScrollView.prototype, 'scrollTo').mockImplementation(() => {});
  const gates: (() => void)[] = [];
  const hold = () => new Promise<void>(resolve => gates.push(resolve));
  const advance = async () => {
    await Renderer.act(async () => {
      gates.shift()!();
      await Promise.resolve();
    });
    await flush();
  };

  mockDiscoverGate = hold;
  mockRegisterHook = async (confirm, _onClock, onPinStart, onPinProgress) => {
    confirm();
    await hold();
    onPinStart?.();
    await hold();
    onPinProgress?.({entry: 1, kept: 2});
    await hold();
  };

  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => {
      tree = Renderer.create(app());
    });
    await flush();
    await tap(tree, '하드월렛 기기 찾기');
    scrollToSpy.mockClear();

    await tap(tree, '기기 등록 시작');
    // Immediately scrolled to top and entered working step; lower scan controls hidden.
    expect(scrollToSpy).toHaveBeenCalledWith({y: 0, animated: true});
    expect(stepPanelText(tree)).toContain('보드에 보안 연결 중입니다');
    expect(tree.root.findAll(node => node.props.testID === 'board-check-status').length).toBeGreaterThan(0);
    expect(tree.root.findAll(node => node.props.accessibilityLabel === '하드월렛 기기 찾기')).toHaveLength(0);
    expect(tree.root.findAll(node => node.props.testID === 'board-row-1')).toHaveLength(0);

    scrollToSpy.mockClear();
    await advance(); // discover finishes -> approve step
    expect(scrollToSpy).toHaveBeenCalledWith({y: 0, animated: true});
    expect(stepPanelText(tree)).toContain('보드에서 SW1을 짧게 누르세요');
    expect(stepPanelText(tree)).toContain('보드 ID 끝 6자리가 라벨과 같으면 SW1을 짧게 눌러 승인하고');
    expect(tree.root.findAll(node => node.props.testID === 'board-id-suffix').length).toBeGreaterThan(0);
    expect(tree.root.findAll(node => node.props.accessibilityLabel === '하드월렛 기기 찾기')).toHaveLength(0);

    scrollToSpy.mockClear();
    await advance(); // pinStarted
    expect(scrollToSpy).toHaveBeenCalledWith({y: 0, animated: true});
    expect(stepPanelText(tree)).toContain('보드에서 PIN을 정하세요');

    scrollToSpy.mockClear();
    await advance(); // pinProgress {entry: 1, kept: 2}
    expect(scrollToSpy).toHaveBeenCalledWith({y: 0, animated: true});
    expect(treeText(tree)).toContain('●●○○');

    scrollToSpy.mockClear();
    await advance(); // register completes
    expect(scrollToSpy).toHaveBeenCalledWith({y: 0, animated: true});
    expect(tree.root.findAll(node => node.props.testID === 'board-step-panel')).toHaveLength(0);
  } finally {
    scrollToSpy.mockRestore();
    await Renderer.act(async () => tree?.unmount());
  }
});

test('successful spending board registration runs 0x79 and 0x7f on the same session and persists verified + spendingBoard', async () => {
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => {
      tree = Renderer.create(app());
    });
    await flush();
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작');

    expect(mockScanOwner).toHaveBeenCalledTimes(1);
    expect(mockConnect).toHaveBeenCalledTimes(1);
    expect(mockRegister).toHaveBeenCalledTimes(1);
    expect(mockSpendingAccount).toHaveBeenCalledTimes(1);
    expect(mockSpendingStatus).toHaveBeenCalledTimes(1);

    const pinnedSessionId = mockConnect.mock.calls[0][1];
    expect(mockRegister.mock.calls[0][0]).toBe(pinnedSessionId);
    expect(mockSpendingAccount.mock.calls[0][1]).toBe(pinnedSessionId);
    expect(mockSpendingStatus.mock.calls[0][1]).toBe(pinnedSessionId);

    const saved = JSON.parse(mockStored);
    expect(saved.verified).toEqual({
      boardFingerprint: mockDevice,
      address: mockAccount,
      generation: 1,
      network: '8283',
    });
    expect(saved.spendingBoard).toMatchObject({
      device: mockDevice,
      account: mockAccount,
      generation: 1,
      returnAddress: mockReturnAddress,
    });
    expect(typeof saved.spendingBoard.testedAt).toBe('number');
    expect(treeText(tree)).toContain('보드 등록과 주소 서명 검증을 완료했습니다.');
    // Stale discovered board card is cleared after registration succeeds.
    expect(tree.root.findAll(node => node.props.testID === 'board-row-1')).toHaveLength(0);
  } finally {
    await Renderer.act(async () => tree?.unmount());
  }
});

test('spendingAccount failure after registration fails soft without losing registration', async () => {
  mockSpendingFails = true;
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => {
      tree = Renderer.create(app());
    });
    await flush();
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작');

    expect(mockRegister).toHaveBeenCalledTimes(1);
    expect(mockSpendingAccount).toHaveBeenCalledTimes(1);
    const saved = JSON.parse(mockStored);
    expect(saved.enrollment?.device).toBe(mockDevice);
    expect(saved.verified).toBeUndefined();
    expect(saved.spendingBoard).toBeUndefined();
    expect(treeText(tree)).toContain('이 휴대전화의 소유자 등록을 기기에서 확인했습니다.');
  } finally {
    await Renderer.act(async () => tree?.unmount());
  }
});

test('discovered cards collapse onboarding clutter, place 기기 등록 시작 before secondary 등록 상태 확인, and move 공개키 보기 below scan', async () => {
  mockMaker = '4e3501';
  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => {
      tree = Renderer.create(app());
    });
    await flush();

    // Before scan, verbose onboarding card and pre-scan BoardStepPanel are visible.
    expect(treeText(tree)).toContain('보드 연결하기');
    expect(tree.root.findAll(node => typeof node.type === 'string' && node.props.testID === 'board-step-panel')).toHaveLength(1);

    await tap(tree, '하드월렛 기기 찾기');

    // After finding a board, onboarding card and pre-scan BoardStepPanel collapse.
    expect(treeText(tree)).not.toContain('보드 연결하기');
    expect(tree.root.findAll(node => typeof node.type === 'string' && node.props.testID === 'board-step-panel')).toHaveLength(0);

    const buttons = tree.root.findAllByType(KitButton);
    const labels = buttons.map(b => b.props.label);

    const scanIdx = labels.indexOf('하드월렛 기기 찾기');
    const registerIdx = labels.indexOf('기기 등록 시작');
    const statusIdx = labels.indexOf('등록 상태 확인');
    const pubKeyIdx = labels.indexOf('휴대전화의 등록 공개키 보기');

    expect(scanIdx).toBeGreaterThanOrEqual(0);
    expect(registerIdx).toBeGreaterThan(scanIdx);
    expect(statusIdx).toBeGreaterThan(registerIdx);
    expect(pubKeyIdx).toBeGreaterThan(statusIdx);

    expect(buttons[registerIdx].props.variant ?? 'primary').toBe('primary');
    expect(buttons[statusIdx].props.variant).toBe('secondary');
    expect(buttons[pubKeyIdx].props.variant).toBe('row');
  } finally {
    await Renderer.act(async () => tree?.unmount());
  }
});

test('ACCOUNT_CHANGED mismatch during auto-proof propagates as an error and is not silently swallowed', async () => {
  const originalVerified = {
    boardFingerprint: mockDevice,
    address: '0x' + '11'.repeat(20),
    generation: 1,
    network: '8283',
  };
  mockStored = JSON.stringify({
    version: 2,
    exercised: true,
    mode: 'personal',
    enrollment: mockEnrollment,
    verified: originalVerified,
  });
  mockStatusState = 'active';

  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => {
      tree = Renderer.create(app());
    });
    await flush();
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '등록 상태 확인');

    expect(mockSpendingAccount).toHaveBeenCalledTimes(1);
    const saved = JSON.parse(mockStored);
    expect(saved.verified).toEqual(originalVerified);
    expect(saved.spendingBoard).toBeUndefined();
    expect(treeText(tree)).toContain('기기 확인 결과를 받지 못했습니다. 다시 연결해 등록 상태를 확인하세요.');
    expect(treeText(tree)).not.toContain('이 휴대전화의 소유자 등록을 기기에서 확인했습니다.');
  } finally {
    await Renderer.act(async () => tree?.unmount());
  }
});

test('OWNER_BACKUP_ADDRESS_BINDING mismatch during auto-proof propagates as an error and does not persist unverified state', async () => {
  const otherDevice = '99'.repeat(32);
  mockRegisterHook = async confirm => {
    confirm();
  };
  let tree!: Renderer.ReactTestRenderer;
  const origRegister = jest.spyOn(require('../src/wallet/ownerSession.ts').OwnerSession.prototype, 'register').mockResolvedValue({
    state: 'active',
    device: otherDevice,
    owner: mockOwner,
    generation: 1n,
    root: mockRoot,
    profile: 1,
    backedUp: false,
  });
  try {
    await Renderer.act(async () => {
      tree = Renderer.create(app());
    });
    await flush();
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작');

    expect(mockSpendingAccount).toHaveBeenCalledTimes(1);
    const saved = JSON.parse(mockStored);
    expect(saved.verified).toBeUndefined();
    expect(saved.spendingBoard).toBeUndefined();
    expect(treeText(tree)).toContain('기기 확인 결과를 받지 못했습니다. 다시 연결해 등록 상태를 확인하세요.');
    expect(treeText(tree)).not.toContain('보드 등록과 주소 서명 검증을 완료했습니다.');
  } finally {
    origRegister.mockRestore();
    await Renderer.act(async () => tree?.unmount());
  }
});

test('clock check spinner clears as soon as onConfirm fires into approve/pin steps', async () => {
  const gates: (() => void)[] = [];
  const hold = () => new Promise<void>(resolve => gates.push(resolve));
  const advance = async () => {
    await Renderer.act(async () => {
      gates.shift()!();
      await Promise.resolve();
    });
    await flush();
  };

  mockDiscoverGate = hold;
  mockRegisterHook = async (confirm, _onClock, onPinStart, onPinProgress) => {
    await hold(); // stay in clock stage (working)
    confirm();
    await hold(); // stay in approve stage
    onPinStart?.();
    await hold(); // stay in pin stage
    onPinProgress?.({entry: 1, kept: 2});
  };

  const checkStatusText = (tree: Renderer.ReactTestRenderer) =>
    tree.root
      .findAll(node => typeof node.type === 'string' && node.props.testID === 'board-check-status' && typeof node.props.children === 'string')
      .map(node => node.props.children as string);

  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => {
      tree = Renderer.create(app());
    });
    await flush();
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작');

    await advance(); // discover finishes -> onClock active (step: 'working')
    expect(stepPanelText(tree)).toContain('보드에 보안 연결 중입니다');
    expect(checkStatusText(tree)).toEqual(['보드 시각 맞추는 중']);
    expect(tree.root.findAll(node => node.props.testID === 'board-check-busy').length).toBeGreaterThan(0);

    await advance(); // onConfirm fires -> step: 'approve'
    expect(stepPanelText(tree)).toContain('보드에서 SW1을 짧게 누르세요');
    expect(treeText(tree)).not.toContain('보드 시각 맞추는 중');
    expect(tree.root.findAll(node => node.props.testID === 'board-check-busy')).toHaveLength(0);

    await advance(); // pinStarted -> step: 'pin'
    expect(stepPanelText(tree)).toContain('보드에서 PIN을 정하세요');
    expect(treeText(tree)).not.toContain('보드 시각 맞추는 중');
    expect(tree.root.findAll(node => node.props.testID === 'board-check-busy')).toHaveLength(0);

    await advance(); // finish registration
    expect(tree.root.findAll(node => node.props.testID === 'board-check-busy')).toHaveLength(0);
    expect(checkStatusText(tree)).toEqual(['등록 완료 · 보드 시각을 휴대전화 시각으로 맞췄습니다']);
  } finally {
    await Renderer.act(async () => tree?.unmount());
  }
});

test('register rejection during clock stage stops spinner and shows clock failure status', async () => {
  mockRegisterHook = async () => {
    throw new Error('OWNER_DISCONNECTED');
  };

  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => {
      tree = Renderer.create(app());
    });
    await flush();
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작');

    expect(tree.root.findAll(node => node.props.testID === 'board-check-busy')).toHaveLength(0);
    const statuses = tree.root
      .findAll(node => typeof node.type === 'string' && node.props.testID === 'board-check-status' && typeof node.props.children === 'string')
      .map(node => node.props.children as string);
    expect(statuses).toEqual(['실패 · 시각 맞추기: 보드가 시각 맞추기에 응답하지 않음']);
    expect(treeText(tree)).not.toContain('보드 시각 맞추는 중');
  } finally {
    await Renderer.act(async () => tree?.unmount());
  }
});

test('register rejection after onConfirm does not leave board-check-busy spinning', async () => {
  mockRegisterHook = async confirm => {
    confirm();
    throw new Error('OWNER_DISCONNECTED');
  };

  let tree!: Renderer.ReactTestRenderer;
  try {
    await Renderer.act(async () => {
      tree = Renderer.create(app());
    });
    await flush();
    await tap(tree, '하드월렛 기기 찾기');
    await tap(tree, '기기 등록 시작');

    expect(tree.root.findAll(node => node.props.testID === 'board-check-busy')).toHaveLength(0);
    expect(treeText(tree)).not.toContain('보드 시각 맞추는 중');
    expect(treeText(tree)).toContain('기기 확인 결과를 받지 못했습니다. 다시 연결해 등록 상태를 확인하세요.');
  } finally {
    await Renderer.act(async () => tree?.unmount());
  }
});
