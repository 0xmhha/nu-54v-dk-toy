import Renderer from 'react-test-renderer';
import {orderEscrowAbiSha256 as mockEscrowAbi} from '@nu54/protocol';
import {TravelHome} from '../src/travel/TravelHome.tsx';
import {escrowDepositPolicy} from '../src/travel/BookingPaymentTerms.tsx';
import {escrowVisitMarginSeconds, withinDeliveryWindow} from '../src/travel/escrowDeliveryWindow.ts';

const mockBranch = 'd6d10219-1c27-492c-9bdf-ec14d7d092bd';
const mockSlotId = '92902f3f-51a6-4358-96b5-7f49478d86ae';
const mockAsset = '0x' + 'a'.repeat(40);
const mockJournal = new Map<string, string>();
const dayMs = 86_400_000;
const mockWindow = {value: undefined as number | undefined};
const mockSlots = {value: [] as Record<string, unknown>[]};
let mockEscrow = true;
let mockBookingState = 'held';
let mockLegs: Record<string, unknown>[] = [];
const mockOps: string[] = [];

jest.mock('../src/travel/publicDeployment.ts', () => ({approvedTravelOrigin: 'https://places.example'}));
jest.mock('../src/specs/NativeRenterBle.ts', () => ({__esModule: true, default: {loadDevices: async () => ''}}));
jest.mock('../src/travel/escrowDeliveryWindow.ts', () => ({
  ...jest.requireActual('../src/travel/escrowDeliveryWindow.ts'),
  readEscrowDeliveryWindow: async () => mockWindow.value,
}));
jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({
  __esModule: true,
  default: {
    loadJournal: async (name: string) => mockJournal.get(name) ?? '',
    saveJournal: async (name: string, value: string) => {mockJournal.set(name, value);},
    loadProfile: async () => JSON.stringify({
      scope: {role: 'customer', branchRef: mockBranch, subjectRef: mockBranch, tenantRef: mockBranch, expiresAt: Math.floor(Date.now() / 1000) + 120},
      pin: 'a'.repeat(64),
      payment: {chain: 8283, contract: '0x' + 'b'.repeat(40), beneficiary: '0x' + 'c'.repeat(40), signer: '0x' + 'd'.repeat(40), asset: mockAsset,
        merchantId: 'e'.repeat(64), keyVersion: 1, beneficiaryVersion: 1, maxBaseUnits: '30000000',
        ...(mockEscrow ? {abiSha256: mockEscrowAbi} : {})},
    }),
    randomBytes: async () => 'AAAAAAAAAAAAAAAAAAAAAA==',
    exchange: async (_slot: string, command: string) => {
      const {travel} = JSON.parse(command) as {travel: {operation: string}};
      mockOps.push(travel.operation);
      if (travel.operation === 'hold' || travel.operation === 'reserve') throw new Error('native timeout');
      if (travel.operation === 'my-bookings') return JSON.stringify({bookings: [{id: mockBranch, state: mockBookingState, partySize: 1, termsVersion: 1,
        expiresAt: new Date(Date.now() + dayMs).toISOString(), cancellation: '기한 전 취소', asset: mockAsset, deposit: '10000000', balance: '20000000',
        cancellationDeadline: new Date(Date.now() + dayMs / 2).toISOString()}]});
      if (travel.operation === 'legs') return JSON.stringify({legs: mockLegs});
      if (travel.operation === 'cancel-preview') return JSON.stringify({cancellationPreview: {canCancel: true, cancellationDeadline: new Date(Date.now() + 60_000).toISOString(), legs: []}});
      if (travel.operation !== 'options') throw new Error(travel.operation);
      return JSON.stringify({slots: mockSlots.value});
    },
  },
}));

const slot = (id: string, startsInMs: number, extra: Record<string, unknown> = {}) => ({id, termsVersion: 1, remaining: 3,
  startsAt: new Date(Date.now() + startsInMs).toISOString(), cancellation: '기한 전 취소', asset: mockAsset, deposit: '10000000', balance: '20000000', ...extra});

let app: Renderer.ReactTestRenderer | undefined;
let source: jest.SpyInstance;
beforeEach(() => {
  mockJournal.clear();
  mockEscrow = true;
  mockWindow.value = 7 * 86_400;
  mockBookingState = 'held';
  mockLegs = [];
  mockOps.length = 0;
  const place = {region: 'seoul', address: '서울', source: '시험 자료', updatedAt: '2026-11-20T00:00:00Z', branchRef: mockBranch, capabilities: ['booking']};
  source = jest.spyOn(globalThis, 'fetch').mockImplementation(async input => {
    const url = String(input);
    return {ok: true, url, json: async () => url.endsWith('/v1/region-options') ? [{code: 'seoul', name: '서울'}] :
      {environment: 'synthetic', places: [{...place, id: 'dining', name: '한식당'}]}} as Response;
  });
});
afterEach(async () => {
  source.mockRestore();
  if (app) await Renderer.act(async () => {app!.unmount(); app = undefined;});
});

const button = (label: string) => app!.root.findAll(node => node.props.accessibilityLabel === label && typeof node.props.onPress === 'function')[0];
const contents = () => JSON.stringify(app!.toJSON());
async function press(label: string) {
  const target = button(label);
  if (!target) throw new Error("no button " + label);
  expect(target.props.disabled).toBeFalsy();
  await Renderer.act(async () => {target.props.onPress();});
}
async function openPlace() {
  await Renderer.act(async () => {app = Renderer.create(<TravelHome back={() => {}} permission={async () => false} />);});
  await press('서울');
  await press('한식당');
  await press('예약 가능한 시간');
}
const payNowDisabled = () => !!button('지금 결제').props.disabled;

describe('the delivery window rule', () => {
  test('a visit must start a day before the window ends', () => {
    const now = 1_000_000;
    const window = 3 * 86_400;
    expect(escrowVisitMarginSeconds).toBe(86_400);
    expect(withinDeliveryWindow(now + 2 * dayMs, now, window)).toBe(true);
    expect(withinDeliveryWindow(now + 2 * dayMs + 1, now, window)).toBe(false);
  });
});

describe('pay now for an escrow store', () => {
  test('is off when the server did not offer it, and says so', async () => {
    mockSlots.value = [slot(mockSlotId, dayMs, {payNow: false})];
    await openPlace();
    expect(payNowDisabled()).toBe(true);
    expect(contents()).toContain('이 시간은 현장 결제만 가능합니다');
    expect(button('현장에서 결제').props.disabled).toBeFalsy();
  });

  test('treats a missing payNow as false', async () => {
    mockSlots.value = [slot(mockSlotId, dayMs)];
    await openPlace();
    expect(payNowDisabled()).toBe(true);
    expect(button('현장에서 결제').props.disabled).toBeFalsy();
  });

  test('is off when the visit is beyond the delivery window minus one day', async () => {
    mockWindow.value = 3 * 86_400;
    mockSlots.value = [slot(mockSlotId, 2 * dayMs + 3_600_000, {payNow: true})];
    await openPlace();
    expect(payNowDisabled()).toBe(true);
    expect(contents()).toContain('이 시간은 현장 결제만 가능합니다');
    expect(button('현장에서 결제').props.disabled).toBeFalsy();
  });

  test('is on within the window, and the escrow policy is shown', async () => {
    mockWindow.value = 3 * 86_400;
    mockSlots.value = [slot(mockSlotId, dayMs, {payNow: true})];
    await openPlace();
    expect(payNowDisabled()).toBe(false);
    expect(contents()).toContain(escrowDepositPolicy);
    expect(contents()).not.toContain('이 시간은 현장 결제만 가능합니다');
  });

  test('is off with a reason when the merchant record cannot be read', async () => {
    mockWindow.value = undefined;
    mockSlots.value = [slot(mockSlotId, dayMs, {payNow: true})];
    await openPlace();
    expect(payNowDisabled()).toBe(true);
    expect(contents()).toContain('보관 기간을 확인하지 못해');
    expect(button('현장에서 결제').props.disabled).toBeFalsy();
  });

  test('a store without escrow needs only payNow, not the window', async () => {
    mockEscrow = false;
    mockWindow.value = undefined;
    mockSlots.value = [slot(mockSlotId, 30 * dayMs, {payNow: true})];
    await openPlace();
    expect(payNowDisabled()).toBe(false);
    expect(contents()).not.toContain(escrowDepositPolicy);
  });
});

describe('a booking whose deposit is in escrow', () => {
  test('shows the deposit paid, the balance due on site and no balance payment', async () => {
    mockSlots.value = [slot(mockSlotId, dayMs, {payNow: true})];
    mockBookingState = 'pending_payment';
    mockLegs = [{kind: 'deposit', saleRef: mockBranch, amount: '10000000', state: 'paid', receiptRef: mockBranch, refunded: '0', refundState: 'not-due'}];
    await openPlace();
    await press('내 예약 다시 열기');
    await press('예약 지급 및 영수증 조회');
    expect(contents()).toContain('예약금 결제 완료');
    expect(contents()).toContain('은 현장에서 결제합니다');
    expect(contents()).toContain('취소 기한 전까지 취소할 수 있습니다');
    expect(button('잔금 결제 검토')).toBeUndefined();
    expect(button('예약 취소 검토')).toBeDefined();
  });
});

describe('a retried pay-now request meets the gate again', () => {
  async function lostHold(extra: Record<string, unknown>, legacy = false) {
    mockSlots.value = [slot(mockSlotId, dayMs, {payNow: true, ...extra})];
    await openPlace();
    await press('지금 결제');
    const [name, raw] = [...mockJournal.entries()][0];
    if (legacy) {const old = JSON.parse(raw); delete old.mode; mockJournal.set(name, JSON.stringify(old));}
    await Renderer.act(async () => {app!.unmount(); app = undefined;});
    await openPlace();
  }
  const sent = () => mockOps.filter(op => op === 'hold' || op === 'reserve');

  test('a checkpoint without a mode is not resumed when the slot no longer takes pay now', async () => {
    await lostHold({}, true);
    mockSlots.value = [slot(mockSlotId, dayMs, {payNow: false})];
    await press('같은 예약 요청 다시 시도');
    expect(sent()).toEqual(['hold']);
    expect(contents()).toContain('이 시간은 현장 결제만 가능합니다');
    expect(button('현장에서 결제')).toBeDefined();
  });

  test('a saved checkpoint is blocked once the delivery window has closed', async () => {
    mockWindow.value = 3 * 86_400;
    await lostHold({});
    mockWindow.value = 86_400 - 1;
    await press('같은 예약 요청 다시 시도');
    expect(sent()).toEqual(['hold']);
    expect(contents()).toContain('이 시간은 현장 결제만 가능합니다');
  });

  test('the offered on-site action sends reserve for the same request', async () => {
    await lostHold({}, true);
    mockSlots.value = [slot(mockSlotId, dayMs, {payNow: false})];
    await press('같은 예약 요청 다시 시도');
    await press('현장에서 결제');
    expect(sent()).toEqual(['hold', 'reserve']);
  });
});
