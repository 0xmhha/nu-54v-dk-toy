import React from 'react';
import {AppState, TextInput} from 'react-native';
import Renderer from 'react-test-renderer';
import {
  bigToBytes,
  bindServiceRequestV2 as mockBind,
  bytesToHex,
  commerceInstantTaxBreakdown,
  hexToBytes,
  namedTokenAbiSha256,
  orderLockFor,
  packNearbyPresentation as mockPack,
  quoteV2Layout,
  signDigest,
  toBase64 as mockBase64,
  type CommerceCart,
  type CommerceOrder,
  type CommercePaymentProfile,
  type CommerceSelection,
  type InstantTaxRefundPolicy,
  type NearbyReply,
  type NearbyRequest,
  type ServiceRequestV2,
  type TaxBreakdownJSON,
  type TouristTaxDeclaration,
} from '@nu54/protocol';
import {CustomerOrders} from '../src/merchant/CustomerOrders';
import {customerJournals} from '../src/merchant/customerJournal';
import {OrderDetail} from '../src/merchant/OpenOrders';
import {OrderPayment, type OrderPaymentActions} from '../src/merchant/OrderPayment';
import {orderRecords, type OpenOrder} from '../src/merchant/orderRecords';
import {
  derivePassportDigest,
  TaxFreeCheckoutCard,
  type TaxFreeCheckoutState,
} from '../src/merchant/TaxFreeCheckoutCard';
import {
  branch as mockBranch,
  customer as mockCustomer,
  escrowStatus as mockEscrowStatus,
  generation,
  now,
  order as baseOrder,
  payer,
  payerKey,
  policy as basePolicy,
  quoteFor as mockQuoteFor,
  sale as mockSale,
  terminal as mockTerminal,
} from './fixtures/order';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const wonName = 'NU54 Test KRW';
const mockWonPolicy: CommercePaymentProfile = {
  ...basePolicy,
  abiSha256: namedTokenAbiSha256,
  token: {name: wonName, symbol: 'tKRW', label: 'tKRW', decimals: 2},
};
const mockInstantPolicy: InstantTaxRefundPolicy = {
  enabled: true,
  minWon: '15000',
  maxWon: '1000000',
};
const mockTaxFreeShopCode = '123-45-67890-001';

// Gross 18,000 KRW (1,800,000 hundredths): whole-won VAT 10% = 1,636원 (163,600); netPayable = 16,364원 (1,636,400).
const mockGross18k = '1800000';
const VAT_18K = '163600';
const NET_18K = '1636400';
const taxBreakdown18k: TaxBreakdownJSON = {
  grossTotal: mockGross18k,
  supplyAmount: NET_18K,
  vatAmount: VAT_18K,
  feeAmount: '0',
  taxRefundDeduction: VAT_18K,
  netPayable: NET_18K,
  eligibleGross: mockGross18k,
  instantRefundApplied: true,
  taxFreeShopCode: mockTaxFreeShopCode,
};

const account = {payer, generation: generation.toString()};
let mockConfirmer = '';

const mockProfile = {
  scope: {role: 'customer' as const, branchRef: mockBranch, subjectRef: mockCustomer, tenantRef: mockBranch, expiresAt: now + 3600},
  pin: 'a'.repeat(64),
  payment: mockWonPolicy,
  nearby: {},
};

const mockJournals = new Map<string, string>();
const mockCreateCalls: {cart?: CommerceCart; touristTaxRefund?: TouristTaxDeclaration}[] = [];
const mockLocks: (ServiceRequestV2 & {approvalSignature?: string})[] = [];
const mockAnswers: {command: ServiceRequestV2; answerSignature?: string}[] = [];
const mockNearbyRequests: NearbyRequest[] = [];

let mockCreateFailRemaining = 0;
let mockServerOrder: CommerceOrder = {...baseOrder, amount: NET_18K, taxBreakdown: taxBreakdown18k};
let mockOrderDelivered = false;
let mockOrderReleased = false;
let mockNearbyRejectExtraKeys = false;
let mockNearbyStatusDenied = true;
let mockNearbyReserveOrder: CommerceOrder | undefined;
let mockWallet: Record<string, unknown> = {};
const mockStatus = jest.fn();
const mockApprove = jest.fn<Promise<string>, [unknown, string, Uint8Array, () => void, string?]>();

const signedWon = (bytes: Uint8Array, phone: string) =>
  bytesToHex(signDigest(hexToBytes(orderLockFor(wonName, bytes.subarray(0, quoteV2Layout.unsignedSize), phone).digest), payerKey), false);

function mockQuoteForAmount(amountUnits: string, originRef?: string) {
  return mockQuoteFor(originRef, words => {
    words.set(bigToBytes(BigInt(amountUnits), 32), quoteV2Layout.amountOffset);
  });
}

jest.mock('../src/wallet/evmTransfer.ts', () => ({
  ...jest.requireActual('../src/wallet/evmTransfer.ts'),
  readEvmReceiveBalance: async (...args: unknown[]) => ({
    amount: '50000000',
    block: '1',
    ...(args[5] ? {decimals: 2} : {}),
  }),
}));

jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({
  __esModule: true,
  default: {
    loadProfile: async () => JSON.stringify(mockProfile),
    loadJournal: async (name: string) => mockJournals.get(name) ?? '',
    saveJournal: async (name: string, value: string) => { mockJournals.set(name, value); },
    randomBytes: async (length: number) => mockBase64(new Uint8Array(length).fill(7)),
    exchange: async (_role: string, raw: string) => {
      const parsed = JSON.parse(raw) as {
        command: ServiceRequestV2;
        cart?: CommerceCart;
        touristTaxRefund?: TouristTaxDeclaration;
        approvalSignature?: string;
        answerSignature?: string;
      };
      const {command} = parsed;
      const {requestId, requestDigest} = mockBind(
        command,
        {
          ...mockProfile.scope,
          grants: [{domainRef: command.domainRef, objectRef: command.objectRef, operations: [`C3/${command.operation}`]}],
        },
        Math.floor(Date.now() / 1000),
      );
      const ok = {requestId, requestDigest, status: 'ok', resultRef: command.objectRef};
      if (command.operation === 'order.list') return JSON.stringify({...ok, orders: []});
      if (command.operation === 'invoice.list') return JSON.stringify({...ok, invoices: []});
      if (command.operation === 'catalog.read') {
        return JSON.stringify({
          ...ok,
          catalogVersion: 1,
          catalog: [{
            sku: 'giftset',
            optionKey: 'standard',
            label: '기념품 세트',
            asset: mockWonPolicy.asset,
            version: 1,
            unitPrice: mockGross18k,
            available: 5,
            expiresAt: new Date((Math.floor(Date.now() / 1000) + 600) * 1000).toISOString(),
            metadata: {tax: 'vat10', takeAway: true, taxRefund: true},
          }],
          shop: {branch: mockBranch, branchLabel: '명동 면세 카페'},
          orderState: {mode: 'open', taxFreeShop: mockTaxFreeShopCode, instantTaxRefund: mockInstantPolicy},
        });
      }
      if (command.operation === 'order.create') {
        mockCreateCalls.push({cart: parsed.cart, touristTaxRefund: parsed.touristTaxRefund});
        if (mockCreateFailRemaining > 0) {
          mockCreateFailRemaining--;
          throw new Error('temporary network drop');
        }
        return JSON.stringify({...ok, resultRef: mockServerOrder.id});
      }
      if (command.operation === 'order.status') {
        const finalizedPayment = {
          stage: 'finalized',
          chainId: 8283,
          txHash: '0x' + '1'.repeat(64),
          includedAt: new Date(Math.floor(Date.now() / 1000) * 1000).toISOString(),
        };
        if (mockOrderReleased) {
          return JSON.stringify({
            ...ok,
            order: {
              ...mockServerOrder,
              quoteDigest: undefined,
              orderKey: undefined,
              receiptRef: mockTerminal,
              state: 'paid',
              pickupNo: 42,
              payment: finalizedPayment,
              escrow: mockEscrowStatus('paid', mockConfirmer),
            },
          });
        }
        if (mockOrderDelivered) {
          return JSON.stringify({
            ...ok,
            order: {
              ...mockServerOrder,
              quoteDigest: undefined,
              orderKey: undefined,
              receiptRef: mockTerminal,
              state: 'paid',
              pickupNo: 42,
              payment: finalizedPayment,
              escrow: mockEscrowStatus('delivered', mockConfirmer),
            },
          });
        }
        return JSON.stringify({...ok, order: mockServerOrder});
      }
      if (command.operation === 'checkout.claim') {
        return JSON.stringify({...ok, claim: {claimDigest: 'a'.repeat(64), expiresAt: Math.floor(Date.now() / 1000) + 60}});
      }
      if (command.operation === 'quote.issue') {
        const originRef = mockCreateCalls[mockCreateCalls.length - 1]?.cart?.originRef;
        return JSON.stringify({...ok, quote: mockQuoteForAmount(mockServerOrder.amount, originRef)});
      }
      if (command.operation === 'order.lock') {
        mockLocks.push({...command, approvalSignature: parsed.approvalSignature});
        mockOrderDelivered = true;
        return JSON.stringify(ok);
      }
      if (command.operation === 'order.answer') {
        mockAnswers.push({command, answerSignature: parsed.answerSignature});
        mockOrderReleased = true;
        return JSON.stringify(ok);
      }
      throw new Error('unexpected ' + command.operation);
    },
  },
}));

jest.mock('../src/specs/NativeShopQr.ts', () => ({__esModule: true, default: {scan: async () => ''}}));
jest.mock('../src/specs/NativeSubscriptionAlerts.ts', () => ({
  __esModule: true,
  default: {permission: async () => true, clear: async () => {}, orderReady: async () => true},
}));
jest.mock('../src/specs/NativeNearby.ts', () => ({__esModule: true, default: {}}));
jest.mock('../src/merchant/nearbyClient.ts', () => ({
  CustomerNearby: class {
    close() {}
    disconnect() {}
    async scan() { return [{handle: 'terminal'}]; }
    async connect() {
      return {
        peer: {principal: mockTerminal},
        request: async (request: NearbyRequest): Promise<NearbyReply> => {
          mockNearbyRequests.push(request);
          if (request.op === 'discover') {
            return {status: 'ok', value: {branch: mockBranch, terminal: mockTerminal, branchLabel: '명동 면세 카페'}};
          }
          if (request.op === 'catalog') {
            return {
              status: 'ok',
              value: {
                rows: [{
                  sku: 'giftset',
                  optionKey: 'standard',
                  label: '기념품 세트',
                  asset: mockWonPolicy.asset,
                  version: 1,
                  unitPrice: mockGross18k,
                  available: 5,
                  expiresAt: new Date((Math.floor(Date.now() / 1000) + 600) * 1000).toISOString(),
                  metadata: {tax: 'vat10', takeAway: true, taxRefund: true},
                }],
              },
            };
          }
          if (request.op === 'reserve') {
            if (mockNearbyRejectExtraKeys && 'touristTaxRefund' in (request as Record<string, unknown>)) {
              throw new Error('NEARBY_COMMAND');
            }
            const returned = mockNearbyReserveOrder ?? {
              ...mockServerOrder,
              state: 'preview' as const,
              revision: 0,
              quoteDigest: undefined,
              orderKey: undefined,
            };
            return {status: 'ok', value: returned};
          }
          if (request.op === 'checkout') {
            const reserved = mockNearbyRequests.find(item => item.op === 'reserve') as Extract<NearbyRequest, {op: 'reserve'}> | undefined;
            const issued = mockQuoteForAmount(mockServerOrder.amount, reserved?.cart.originRef);
            return {status: 'ok', value: mockPack({...mockServerOrder, quoteDigest: issued.quoteDigest}, issued, mockBase64)};
          }
          if (request.op === 'status') {
            if (mockNearbyStatusDenied) return {status: 'denied'};
            return {status: 'ok', value: mockServerOrder};
          }
          if (request.op === 'lock') return {status: 'ok', value: {submitted: mockSale}};
          throw new Error('unexpected nearby ' + request.op);
        },
      };
    }
  },
}));
jest.mock('../src/specs/NativeOwnerWallet.ts', () => ({
  __esModule: true,
  default: {loadProfile: async () => '', setHomeProtection: async () => {}, evmRpc: async () => { throw new Error('offline'); }},
}));
jest.mock('../src/specs/NativeRenterBle.ts', () => ({
  __esModule: true,
  default: {
    onScan: (receive: (raw: string) => void) => {
      receive(JSON.stringify({address: 'board-1', name: 'NU54DK'}));
      return {remove() {}};
    },
    scanOwner: async () => {},
  },
}));
jest.mock('../src/wallet/profile.ts', () => ({decodeWalletStorage: () => mockWallet}));
jest.mock('../src/wallet/ownerSession.ts', () => ({
  OwnerSession: class {
    connect = async () => {};
    close = () => {};
    spendingStatus = mockStatus;
    approveOrder = mockApprove;
  },
}));

beforeAll(async () => {
  const Http = jest.requireMock('../src/specs/NativeCommerceHttp.ts') as {default: Parameters<typeof orderRecords>[0]};
  mockConfirmer = await orderRecords(Http.default).confirmer(account);
});

beforeEach(() => {
  jest.useFakeTimers({now: now * 1000});
  jest.spyOn(AppState, 'addEventListener').mockReturnValue({remove() {}});
  mockJournals.clear();
  mockCreateCalls.length = 0;
  mockLocks.length = 0;
  mockAnswers.length = 0;
  mockNearbyRequests.length = 0;
  mockCreateFailRemaining = 0;
  mockOrderDelivered = false;
  mockOrderReleased = false;
  mockNearbyRejectExtraKeys = false;
  mockNearbyStatusDenied = true;
  mockNearbyReserveOrder = undefined;
  mockServerOrder = {
    ...baseOrder,
    amount: NET_18K,
    quoteDigest: mockQuoteForAmount(NET_18K).quoteDigest,
    taxBreakdown: taxBreakdown18k,
  };
  mockWallet = {
    mode: 'personal',
    enrollment: {device: 'pinned'},
    verified: {network: '8283', address: payer, generation: generation.toString(), boardFingerprint: 'pinned'},
  };
  mockStatus.mockReset().mockResolvedValue({
    account: payer,
    perPayment: 30_000_000n,
    daily: 100_000_000n,
    pinWait: 0,
    orderOpen: false,
    leftToday: 95_500_000n,
    returnAddress: '0x' + 'cd'.repeat(20),
  });
  mockApprove.mockReset().mockImplementation(async (payment, phone, _request, onBoard) => {
    onBoard();
    return signedWon((payment as {bytes: Uint8Array}).bytes, phone);
  });
});

afterEach(() => {
  jest.useRealTimers();
  jest.restoreAllMocks();
});

const wonPolicy = mockWonPolicy;
const instantPolicy = mockInstantPolicy;
const taxFreeShopCode = mockTaxFreeShopCode;
const GROSS_18K = mockGross18k;

function makeSelection(unitPriceUnits: string): CommerceSelection {
  return {
    'giftset::standard': {
      row: {
        sku: 'giftset',
        optionKey: 'standard',
        label: '기념품 세트',
        asset: wonPolicy.asset,
        version: 1,
        unitPrice: unitPriceUnits,
        available: 5,
        expiresAt: new Date((now + 600) * 1000).toISOString(),
        metadata: {tax: 'vat10', takeAway: true, taxRefund: true},
      },
      quantity: 1,
    },
  };
}

const treeText = (tree: Renderer.ReactTestRenderer | undefined) => JSON.stringify(tree?.toJSON());

function findPressable(tree: Renderer.ReactTestRenderer, match: string) {
  return tree.root.findAll(node =>
    ((node.props.label === match || node.props.testID === match || node.props.accessibilityLabel === match) &&
      (typeof node.props.run === 'function' || typeof node.props.onPress === 'function')) ||
    (node.props.title === match && typeof node.props.onPress === 'function'),
  )[0];
}

async function pressControl(tree: Renderer.ReactTestRenderer, match: string) {
  const found = findPressable(tree, match);
  if (!found) throw new Error(`Control "${match}" not found in ${treeText(tree)}`);
  expect(found.props.disabled ?? false).toBe(false);
  await Renderer.act(async () => {
    const fn = (found.props.run ?? found.props.onPress) as () => void | Promise<void>;
    await fn();
  });
}

describe('Instant Tax-Free Checkout & Escrow Settlement (P02)', () => {
  test('TaxFreeCheckoutCard enforces 15,000 KRW min / 1,000,000 KRW max boundaries, opt-in/out, and SHA-256 passportDigest', async () => {
    const testSalt = 'deterministic-unit-test-salt';
    // 1. Passport digest unit checks: <4 chars rejected, deterministic with explicit salt, normalized, 32B hex
    expect(derivePassportDigest('M12', testSalt)).toBeUndefined();
    const digestA = derivePassportDigest('  m1234 5678 ', testSalt);
    const digestB = derivePassportDigest('M12345678', testSalt);
    expect(digestA).toMatch(/^0x[0-9a-f]{64}$/);
    expect(digestA).toBe(digestB);
    expect(digestA).not.toContain('M12345678');

    const latest: TaxFreeCheckoutState[] = [];
    const onChange = (state: TaxFreeCheckoutState) => { latest.push(state); };

    let tree!: Renderer.ReactTestRenderer;
    try {
      // Boundary 1: 14,999 KRW (1,499,900 hundredths) -> below minimum
      await Renderer.act(async () => {
        tree = Renderer.create(
          <TaxFreeCheckoutCard
            selection={makeSelection('1499900')}
            profile={wonPolicy}
            taxFreeShop={taxFreeShopCode}
            instantPolicy={instantPolicy}
            initialEnabled
            initialPassportDigest={digestA}
            onChange={onChange}
          />,
        );
      });
      expect(latest[latest.length - 1]?.breakdown?.instantRefundApplied).toBe(false);
      expect(latest[latest.length - 1]?.breakdown?.taxRefundDeduction).toBe(0n);
      expect(treeText(tree)).toContain('1원 더 담으면');

      // Boundary 2: 15,000 KRW (1,500,000 hundredths) -> exact minimum applied
      await Renderer.act(async () => {
        tree.update(
          <TaxFreeCheckoutCard
            selection={makeSelection('1500000')}
            profile={wonPolicy}
            taxFreeShop={taxFreeShopCode}
            instantPolicy={instantPolicy}
            initialEnabled
            initialPassportDigest={digestA}
            onChange={onChange}
          />,
        );
      });
      const atMin = latest[latest.length - 1]?.breakdown;
      expect(atMin?.instantRefundApplied).toBe(true);
      expect(atMin?.grossTotal).toBe(1_500_000n);
      expect(atMin?.vatAmount).toBe(136_400n);
      expect(atMin?.taxRefundDeduction).toBe(136_400n);
      expect(atMin?.netPayable).toBe(1_363_600n);
      expect(treeText(tree)).toContain('즉시 차감 적용');

      // Boundary 3: 1,000,000 KRW (100,000,000 hundredths) -> exact ceiling applied
      await Renderer.act(async () => {
        tree.update(
          <TaxFreeCheckoutCard
            selection={makeSelection('100000000')}
            profile={wonPolicy}
            taxFreeShop={taxFreeShopCode}
            instantPolicy={instantPolicy}
            initialEnabled
            initialPassportDigest={digestA}
            onChange={onChange}
          />,
        );
      });
      expect(latest[latest.length - 1]?.breakdown?.instantRefundApplied).toBe(true);

      // Boundary 4: 1,000,001 KRW (100,000,100 hundredths) -> exceeds single-checkout ceiling
      await Renderer.act(async () => {
        tree.update(
          <TaxFreeCheckoutCard
            selection={makeSelection('100000100')}
            profile={wonPolicy}
            taxFreeShop={taxFreeShopCode}
            instantPolicy={instantPolicy}
            initialEnabled
            initialPassportDigest={digestA}
            onChange={onChange}
          />,
        );
      });
      expect(latest[latest.length - 1]?.breakdown?.instantRefundApplied).toBe(false);
      expect(treeText(tree)).toContain('1회 즉시 환급 한도');

      // Interactive passport entry & opt-out at 18,000 KRW: raw passport never stored in declaration
      await Renderer.act(async () => {
        tree.update(
          <TaxFreeCheckoutCard
            selection={makeSelection(GROSS_18K)}
            profile={wonPolicy}
            taxFreeShop={taxFreeShopCode}
            instantPolicy={instantPolicy}
            initialEnabled
            passportSalt={testSalt}
            onChange={onChange}
          />,
        );
      });
      const input = tree.root.findByType(TextInput);
      await Renderer.act(async () => {
        input.props.onChangeText('P99887766');
      });
      await pressControl(tree, 'JP');
      const withInput = latest[latest.length - 1];
      expect(withInput?.declaration).toEqual({
        eligible: true,
        countryCode: 'JP',
        passportDigest: derivePassportDigest('P99887766', testSalt),
        residencyConfirmed: true,
      });
      expect(withInput?.declaration?.passportDigest).not.toContain('P99887766');
      expect(withInput?.breakdown?.instantRefundApplied).toBe(true);
      expect(withInput?.breakdown?.netPayable).toBe(BigInt(NET_18K));

      // Opt-out clears declaration and reverts to gross payable
      await pressControl(tree, 'tax-free-toggle');
      const optedOut = latest[latest.length - 1];
      expect(optedOut?.declaration).toBeUndefined();
      expect(optedOut?.breakdown?.instantRefundApplied).toBe(false);
      expect(optedOut?.breakdown?.netPayable).toBe(BigInt(GROSS_18K));
    } finally {
      await Renderer.act(async () => { tree?.unmount(); });
    }
  });

  test('CustomerOrders persists touristTaxRefund across reserve() retry reconcile(), completes discounted payment, and triggers instant escrow release', async () => {
    mockCreateFailRemaining = 1; // First reserve fails -> user retries via reconcile()
    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(
          <CustomerOrders back={() => {}} initialLocator="" shopEntry permission={async () => true} />,
        );
      });
      await pressControl(tree, '온라인으로 매장 확인');
      await pressControl(tree, '이 매장 메뉴 열기');
      await pressControl(tree, '기념품 세트 추가');

      // Opt-in on TaxFreeCheckoutCard rendered inside CustomerOrders
      await pressControl(tree, 'tax-free-toggle');
      const passportInput = tree.root.findByType(TextInput);
      await Renderer.act(async () => {
        passportInput.props.onChangeText('M87654321');
      });

      // First reserve attempt fails over network, but checkpoint persists touristTaxRefund
      await pressControl(tree, '주문 접수 요청');
      expect(mockCreateCalls).toHaveLength(1);
      const emittedDigest = mockCreateCalls[0]?.touristTaxRefund?.passportDigest;
      expect(emittedDigest).toMatch(/^0x[0-9a-f]{64}$/);
      expect(emittedDigest).not.toContain('M87654321');
      expect(mockCreateCalls[0]?.touristTaxRefund).toEqual({
        eligible: true,
        countryCode: 'US',
        passportDigest: emittedDigest,
        residencyConfirmed: true,
      });

      // Verify checkpoint journal persisted touristTaxRefund with the exact same per-checkout salted digest
      const checkpointRaw = [...mockJournals.values()].find(v => v.includes(emittedDigest!));
      expect(checkpointRaw).toBeDefined();
      expect(checkpointRaw).toContain('"touristTaxRefund"');

      // Retry reconcile() forwards the persisted touristTaxRefund to order.create
      await pressControl(tree, '저장한 주문 다시 확인');
      expect(mockCreateCalls).toHaveLength(2);
      expect(mockCreateCalls[1]?.touristTaxRefund).toEqual({
        eligible: true,
        countryCode: 'US',
        passportDigest: emittedDigest,
        residencyConfirmed: true,
      });

      // Review & approve discounted quote on hardware board
      await pressControl(tree, '이 주문의 결제 내용 검토');
      expect(treeText(tree)).toContain('즉시 Tax-Free 차감 내역');
      await pressControl(tree, '내 보드 확인');
      await pressControl(tree, '보드로 승인');

      expect(mockLocks).toHaveLength(1);
      // Advance fake timer so pollOrder polls order.status -> observeOrder populates done screen
      await Renderer.act(async () => {
        await jest.advanceTimersByTimeAsync(3000);
      });
      // Done screen shows taxBreakdown AND delivered escrow release CTA
      expect(treeText(tree)).toContain('즉시 Tax-Free 차감 적용');
      expect(treeText(tree)).toContain('수령 확인 및 즉시 정산 (release)');

      // Buyer confirms receipt -> sends order.answer('receipt') -> released
      await pressControl(tree, '수령 확인 및 즉시 정산 (release)');
      expect(mockAnswers).toHaveLength(1);
      expect(mockAnswers[0]?.command.operation).toBe('order.answer');
      expect(treeText(tree)).toContain('OrderEscrow.release');

      // Persisted orderRecords kept taxBreakdown and taxFreeShop
      const Http = jest.requireMock('../src/specs/NativeCommerceHttp.ts') as {default: Parameters<typeof orderRecords>[0]};
      const kept = (await orderRecords(Http.default).list()).find(row => row.sale === mockServerOrder.id);
      expect(kept?.amount).toBe(NET_18K);
      expect(kept?.taxFreeShop).toBe(taxFreeShopCode);
      expect(kept?.taxBreakdown).toEqual(taxBreakdown18k);
    } finally {
      await Renderer.act(async () => { tree?.unmount(); });
    }
  });

  test('CustomerOrders nearby reconcile() sends touristTaxRefund, accepts discounted netPayable, rejects tampered amount, and falls back on NEARBY_COMMAND', async () => {
    const declaration: TouristTaxDeclaration = {
      eligible: true,
      countryCode: 'US',
      passportDigest: derivePassportDigest('M11223344')!,
      residencyConfirmed: true,
    };

    // Seed a pending nearby checkpoint carrying touristTaxRefund (simulating resume/reconcile on nearby route)
    const seededSelection = makeSelection(GROSS_18K);
    const seedKey = '99999999-9999-4999-8999-999999999999';
    const checkpointPayload = {
      version: 2,
      branch: mockBranch,
      subject: mockCustomer,
      key: seedKey,
      asset: wonPolicy.asset,
      cart: {
        origin: 'menu' as const,
        originRef: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
        menuVersion: 1,
        items: [{sku: 'giftset', option_key: 'standard', quantity: 1}],
      },
      route: 'nearby' as const,
      terminal: mockTerminal,
      deadline: now + 300,
      selection: seededSelection,
      touristTaxRefund: declaration,
    };

    const journals = customerJournals(JSON.stringify(mockProfile), mockProfile.scope);

    // Case A: v3-capable nearby terminal accepts touristTaxRefund & returns discounted netPayable
    mockNearbyReserveOrder = {
      ...baseOrder,
      state: 'preview',
      revision: 0,
      quoteDigest: undefined,
      orderKey: undefined,
      amount: NET_18K,
      taxBreakdown: taxBreakdown18k,
    };

    let tree!: Renderer.ReactTestRenderer;
    try {
      await journals.write('order', checkpointPayload);
      await Renderer.act(async () => {
        tree = Renderer.create(
          <CustomerOrders back={() => {}} initialLocator="" shopEntry permission={async () => true} />,
        );
      });
      await pressControl(tree, '근처 단말 찾기');
      await pressControl(tree, '근거리 단말 후보 1 인증');
      await pressControl(tree, '이 매장 메뉴 열기');
      await pressControl(tree, '원래 요청 재조회');

      const nearbyReserve = mockNearbyRequests.find(r => r.op === 'reserve') as
        | (Extract<NearbyRequest, {op: 'reserve'}> & {touristTaxRefund?: TouristTaxDeclaration})
        | undefined;
      expect(nearbyReserve).toBeDefined();
      expect(nearbyReserve?.touristTaxRefund).toEqual(declaration);
      // Accepted discounted netPayable without rejecting as amount mismatch!
      expect(treeText(tree)).not.toContain('장바구니 합계와 다릅니다');

      // Case B: Strict v2 relay throws NEARBY_COMMAND -> falls back directly to HTTP client.reserve with touristTaxRefund
      await Renderer.act(async () => { tree.unmount(); });
      mockJournals.clear();
      mockCreateCalls.length = 0;
      mockNearbyRequests.length = 0;
      mockNearbyRejectExtraKeys = true;
      await journals.write('order', checkpointPayload);

      await Renderer.act(async () => {
        tree = Renderer.create(
          <CustomerOrders back={() => {}} initialLocator="" shopEntry permission={async () => true} />,
        );
      });
      await pressControl(tree, '근처 단말 찾기');
      await pressControl(tree, '근거리 단말 후보 1 인증');
      await pressControl(tree, '이 매장 메뉴 열기');
      await pressControl(tree, '원래 요청 재조회');

      expect(mockCreateCalls).toHaveLength(1);
      expect(mockCreateCalls[0]?.touristTaxRefund).toEqual(declaration);

      // Case C: Tampered amount (matches neither gross nor taxBreakdown.netPayable) is rejected
      await Renderer.act(async () => { tree.unmount(); });
      mockJournals.clear();
      mockNearbyRejectExtraKeys = false;
      mockNearbyRequests.length = 0;
      mockNearbyReserveOrder = {
        ...baseOrder,
        state: 'preview',
        revision: 0,
        quoteDigest: undefined,
        orderKey: undefined,
        amount: '1500000', // tampered: != GROSS_18K and != NET_18K
        taxBreakdown: taxBreakdown18k,
      };
      await journals.write('order', checkpointPayload);

      await Renderer.act(async () => {
        tree = Renderer.create(
          <CustomerOrders back={() => {}} initialLocator="" shopEntry permission={async () => true} />,
        );
      });
      await pressControl(tree, '근처 단말 찾기');
      await pressControl(tree, '근거리 단말 후보 1 인증');
      await pressControl(tree, '이 매장 메뉴 열기');
      await pressControl(tree, '원래 요청 재조회');
      // Checkout must NOT have succeeded for tampered amount (order ID remains unset / not checked out)
      expect(mockNearbyRequests.some(r => r.op === 'checkout')).toBe(false);
    } finally {
      await Renderer.act(async () => { tree?.unmount(); });
    }
  });

  test('OpenOrders OrderDetail renders discounted instant tax-free Receipt with 뺀 금액 and rejects non-tax-free amount corruption', async () => {
    const money = (units: string) => `${Math.round(Number(units) / 100).toLocaleString('en-US')}원`;
    const discountedOrder: OpenOrder = {
      payer,
      generation: generation.toString(),
      sale: '0fbc54ef-2827-4ab5-bfcd-3a27611c3099',
      branch: mockBranch,
      customer: mockCustomer,
      confirmer: mockConfirmer,
      store: '명동 면세 카페',
      asset: wonPolicy.asset,
      amount: NET_18K, // < sum(items.total) === GROSS_18K due to instant tax-free deduction
      escrow: wonPolicy.contract,
      merchantId: wonPolicy.merchantId,
      orderKey: 'b'.repeat(64),
      sentAt: now,
      pickupNo: 42,
      stage: 'delivered',
      taxFreeShop: taxFreeShopCode,
      taxBreakdown: taxBreakdown18k,
      items: [{
        name: '기념품 세트',
        quantity: 1,
        total: GROSS_18K,
        tax: VAT_18K,
        taxKind: 'vat10',
        refund: true,
      }],
    };

    let tree!: Renderer.ReactTestRenderer;
    try {
      await Renderer.act(async () => {
        tree = Renderer.create(
          <OrderDetail
            order={discountedOrder}
            amount="16,364원"
            money={money}
            token={wonPolicy.token}
            fresh
            now={now + 10}
            actions={{answer: () => {}, refresh: () => {}, back: () => {}}}
          />,
        );
      });
      const rendered = treeText(tree);
      for (const expected of [
        '영수증',
        '총 주문 금액',
        '18,000원',
        '공급가액 합계',
        '세금 합계',
        '뺀 금액',
        '-1,636원',
        '낸 금액',
        '16,364원',
        '외국인 즉시 Tax-Free 차감',
        taxFreeShopCode,
      ]) {
        expect(rendered).toContain(expected);
      }

      // Non-tax-free order with amount < sum(items.total) must NOT fabricate a receipt
      const corruptedNonTaxFree: OpenOrder = {
        ...discountedOrder,
        taxBreakdown: undefined,
        taxFreeShop: undefined,
        items: [{name: '아메리카노', quantity: 1, total: GROSS_18K, tax: VAT_18K, taxKind: 'vat10'}],
      };
      await Renderer.act(async () => {
        tree.update(
          <OrderDetail
            order={corruptedNonTaxFree}
            amount="16,364원"
            money={money}
            token={wonPolicy.token}
            fresh
            now={now + 10}
            actions={{answer: () => {}, refresh: () => {}, back: () => {}}}
          />,
        );
      });
      expect(treeText(tree)).not.toContain('영수증');
    } finally {
      await Renderer.act(async () => { tree?.unmount(); });
    }
  });

  test('OrderPayment renders taxBreakdown and live escrowSettlement delivered CTA -> released banner', async () => {
    const onConfirmReceipt = jest.fn();
    const actions: OrderPaymentActions = {
      findBoard: () => {},
      checkBoard: () => {},
      approve: () => {},
      cancel: () => {},
      again: () => {},
      openBoard: () => {},
      check: () => {},
      resend: () => {},
      close: () => {},
      startNew: () => {},
    };
    const summary = {
      instantRefundApplied: true,
      grossTotal: '18,000원',
      vatAmount: '1,636원',
      taxRefundDeduction: '1,636원',
      netPayable: '16,364원',
      taxFreeShop: taxFreeShopCode,
    };

    let tree!: Renderer.ReactTestRenderer;
    try {
      // 1. Confirm view with taxBreakdown
      await Renderer.act(async () => {
        tree = Renderer.create(
          <OrderPayment
            busy={false}
            actions={actions}
            view={{
              kind: 'confirm',
              store: '명동 면세 카페',
              amount: '16,364원',
              items: [{label: '기념품 세트 ×1', amount: '18,000원'}],
              taxBreakdown: summary,
            }}
          />,
        );
      });
      expect(treeText(tree)).toContain('즉시 Tax-Free 차감 내역');
      expect(treeText(tree)).toContain('-1,636원');

      // 2. Done view with taxBreakdown + delivered escrow release CTA
      await Renderer.act(async () => {
        tree.update(
          <OrderPayment
            busy={false}
            actions={actions}
            view={{
              kind: 'done',
              store: '명동 면세 카페',
              amount: '16,364원',
              number: 42,
              taxBreakdown: summary,
              escrowSettlement: {stage: 'delivered', onConfirmReceipt},
            }}
          />,
        );
      });
      expect(treeText(tree)).toContain('즉시 Tax-Free 차감 적용');
      expect(treeText(tree)).toContain('원가 18,000원');
      expect(treeText(tree)).toContain('부가세 1,636원');
      expect(treeText(tree)).toContain('실결제 16,364원');
      await pressControl(tree, '수령 확인 및 즉시 정산 (release)');
      expect(onConfirmReceipt).toHaveBeenCalledTimes(1);

      // 3. Done view after release -> completion banner, no release button
      await Renderer.act(async () => {
        tree.update(
          <OrderPayment
            busy={false}
            actions={actions}
            view={{
              kind: 'done',
              store: '명동 면세 카페',
              amount: '16,364원',
              number: 42,
              taxBreakdown: summary,
              escrowSettlement: {stage: 'released'},
            }}
          />,
        );
      });
      expect(treeText(tree)).toContain('OrderEscrow.release');
      expect(findPressable(tree, '수령 확인 및 즉시 정산 (release)')).toBeUndefined();
    } finally {
      await Renderer.act(async () => { tree?.unmount(); });
    }
  });

  test('protocol commerceInstantTaxBreakdown sanity alignment with 15,000 KRW threshold', () => {
    const decl: TouristTaxDeclaration = {
      eligible: true,
      countryCode: 'US',
      passportDigest: derivePassportDigest('M12345678')!,
      residencyConfirmed: true,
    };
    const below = commerceInstantTaxBreakdown(makeSelection('1499900'), wonPolicy, taxFreeShopCode, instantPolicy, decl);
    const exact = commerceInstantTaxBreakdown(makeSelection('1500000'), wonPolicy, taxFreeShopCode, instantPolicy, decl);
    expect(below?.instantRefundApplied).toBe(false);
    expect(exact?.instantRefundApplied).toBe(true);
    expect(exact?.netPayable).toBe(1_363_600n);
  });
});
