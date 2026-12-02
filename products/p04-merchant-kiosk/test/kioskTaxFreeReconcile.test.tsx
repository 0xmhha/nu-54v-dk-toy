import React from 'react';
import Renderer from 'react-test-renderer';
import {
  bindServiceRequestV2 as mockBind,
  namedTokenAbiSha256 as mockNamed,
  toBase64 as mockBase64,
  type CommerceOrderState,
  type CommercePaymentProfile,
  type ServiceRequestV2,
  type TaxBreakdownJSON,
  type TouristTaxDeclaration,
} from '@nu54/protocol';
import { ReceiptPrint } from '../src/kiosk/ReceiptPrint.tsx';
import { MerchantScreen } from '../src/kiosk/MerchantScreen.tsx';

const ref = (n: number) =>
  `f0551c76-7592-4850-a414-54464d24e${n.toString(16).padStart(3, '0')}`;
const mockShop = ref(1);
const mockTerminal = ref(2);
const mockTenant = ref(3);
const mockSale = ref(4);
const mockReceipt = ref(5);
const mockAsset = '0x' + 'a'.repeat(40);
const mockToken = {
  name: 'NU54 Test KRW',
  symbol: 'tKRW',
  label: 'tKRW',
  decimals: 2,
};
const mockWonProfile: CommercePaymentProfile = {
  chain: 8283,
  contract: '0x' + '1'.repeat(40),
  asset: mockAsset,
  beneficiary: '0x' + '2'.repeat(40),
  signer: '0x' + '3'.repeat(40),
  merchantId: 'a'.repeat(64),
  keyVersion: 1,
  beneficiaryVersion: 1,
  maxBaseUnits: '30000000',
  abiSha256: mockNamed,
  token: mockToken,
};

let mockEntropy = 1;
let mockProfileExpiresAt = Math.floor(Date.now() / 1000) + 300;
const mockJournal = new Map<string, string>();
let mockFailFirstCreate = false;
let mockCreateAttempts = 0;
let mockSaleState: 'preview' | 'paid' = 'preview';
let mockSaleAmount = '2000000';
let mockOrderTaxBreakdown: TaxBreakdownJSON | undefined;
let mockCreateTaxBreakdown: TaxBreakdownJSON | undefined;
const mockOrderCreateEnvelopes: Array<{
  command: ServiceRequestV2;
  touristTaxRefund?: TouristTaxDeclaration;
}> = [];

const mockOrderState: CommerceOrderState = {
  mode: 'open',
  taxFreeShop: '123-45-67890-001',
  instantTaxRefund: {
    enabled: true,
    minWon: '15000',
    maxWon: '1000000',
    feeBps: 0,
  },
};

jest.mock(
  'react-native-safe-area-context',
  () => require('react-native-safe-area-context/jest/mock').default,
);
jest.mock('../src/specs/NativeNearby.ts', () => ({
  __esModule: true,
  default: {
    onNearby: () => ({ remove() {} }),
    configure: async () => {},
    start: async () => {},
    stop: async () => {},
    close: async () => {},
  },
}));
jest.mock('../src/kiosk/nearbyRelay.ts', () => ({
  NearbyRelay: class {
    close() {}
    activate() {}
    retire() {}
    clearPublic() {}
  },
}));
jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({
  __esModule: true,
  default: {
    loadProfile: async (slot: string) =>
      slot === 'terminal'
        ? JSON.stringify({
            scope: {
              branchRef: mockShop,
              subjectRef: mockTerminal,
              tenantRef: mockTenant,
              role: 'terminal',
              expiresAt: mockProfileExpiresAt,
            },
            pin: 'b'.repeat(64),
            payment: mockWonProfile,
          })
        : '',
    publicIdentity: async () => 'kiosk-native-key',
    loadJournal: async (name: string) => mockJournal.get(name) ?? '',
    saveJournal: async (name: string, value: string) => {
      mockJournal.set(name, value);
    },
    randomBytes: async () => mockBase64(new Uint8Array(16).fill(++mockEntropy)),
    exchangeScoped(_slot: string, _digest: string, raw: string) {
      return this.exchange(_slot, raw);
    },
    exchange: async (_slot: string, raw: string) => {
      const wire = JSON.parse(raw) as {
        command: ServiceRequestV2;
        touristTaxRefund?: TouristTaxDeclaration;
      };
      const { command } = wire;
      const now = Math.floor(Date.now() / 1000);
      const { requestId, requestDigest } = mockBind(
        command,
        {
          subjectRef: mockTerminal,
          tenantRef: mockTenant,
          role: 'terminal',
          expiresAt: now + 300,
          grants: [
            {
              domainRef: command.domainRef,
              objectRef: command.objectRef,
              operations: [`C3/${command.operation}`],
            },
          ],
        },
        now,
      );
      const base = {
        requestId,
        requestDigest,
        status: 'ok',
        resultRef: command.objectRef,
      };
      if (command.operation === 'terminal.device') {
        return JSON.stringify({
          ...base,
          terminalDevice: { revision: 0, language: 'ko', idleSeconds: 60 },
        });
      }
      if (command.operation === 'terminal.state') {
        return JSON.stringify({
          ...base,
          terminal: { mode: 'menu', revision: 1 },
        });
      }
      if (command.operation === 'board.read') {
        return JSON.stringify({
          ...base,
          board: {
            checkedAt: new Date(now * 1000).toISOString().replace(/\.\d+Z$/, 'Z'),
            ready: [],
            making: [],
            received: [],
          },
        });
      }
      if (command.operation === 'catalog.read') {
        return JSON.stringify({
          ...base,
          shop: { branch: mockShop, branchLabel: 'NU54 성수 면세 커피' },
          orderState: mockOrderState,
          catalogVersion: 1,
          catalog: [
            {
              version: 1,
              expiresAt: new Date((now + 600) * 1000).toISOString(),
              sku: 'beans',
              optionKey: 'standard',
              label: '스페셜티 원두 500g',
              asset: mockAsset,
              unitPrice: '2200000',
              available: 10,
              metadata: {
                labels: { ko: '스페셜티 원두 500g', en: 'Specialty Beans 500g' },
                tax: 'vat10',
                takeAway: true,
                taxRefund: true,
              },
            },
          ],
        });
      }
      if (command.operation === 'order.create') {
        mockCreateAttempts += 1;
        mockOrderCreateEnvelopes.push(wire);
        if (mockFailFirstCreate && mockCreateAttempts === 1) {
          throw new Error('COMMERCE_UNAVAILABLE');
        }
        return JSON.stringify({
          ...base,
          resultRef: mockSale,
          ...(mockCreateTaxBreakdown ? { taxBreakdown: mockCreateTaxBreakdown } : {}),
        });
      }
      if (command.operation === 'order.status') {
        return JSON.stringify({
          ...base,
          order: {
            id: mockSale,
            revision: mockSaleState === 'paid' ? 2 : 0,
            state: mockSaleState,
            asset: mockAsset,
            amount: mockSaleAmount,
            expiresAt: new Date((now + 120) * 1000).toISOString(),
            ...(mockOrderTaxBreakdown ? { taxBreakdown: mockOrderTaxBreakdown } : {}),
            menuCheckout: {
              branchLabel: 'NU54 성수 면세 커피',
              payerBound: mockSaleState === 'paid',
              ...(mockSaleState === 'paid' ? { finalOutcome: 'relay-paid' } : {}),
            },
            ...(mockSaleState === 'paid'
              ? { pickupNo: 77, receiptRef: mockReceipt }
              : {}),
          },
        });
      }
      if (command.operation === 'order.cancel-public') {
        return JSON.stringify(base);
      }
      throw new Error(`unexpected op ${command.operation}`);
    },
  },
}));

function viewText(tree: Renderer.ReactTestRenderer): string {
  return JSON.stringify(tree.toJSON());
}

async function pressBtn(tree: Renderer.ReactTestRenderer, label: string) {
  const find = () =>
    tree.root.findAll(
      n =>
        (n.props.label === label && typeof n.props.run === 'function') ||
        (n.props.accessibilityLabel === label && typeof n.props.onPress === 'function'),
    )[0];
  let btn = find();
  for (let i = 0; !btn && i < 200; i++) {
    await Renderer.act(async () => {
      await new Promise(resolve => setTimeout(resolve, 20));
    });
    btn = find();
  }
  expect(btn).toBeDefined();
  await Renderer.act(async () => {
    (btn.props.run ?? btn.props.onPress)();
  });
}

beforeEach(() => {
  mockProfileExpiresAt = Math.floor(Date.now() / 1000) + 300;
  mockJournal.clear();
  mockOrderCreateEnvelopes.length = 0;
  mockFailFirstCreate = false;
  mockCreateAttempts = 0;
  mockSaleState = 'preview';
  mockSaleAmount = '2000000';
  mockOrderTaxBreakdown = undefined;
  mockCreateTaxBreakdown = undefined;
});

test('reconcile retry preserves touristTaxRefund declaration and idempotencyKey after transient create failure', async () => {
  mockFailFirstCreate = true;
  mockSaleState = 'paid';
  mockSaleAmount = '2000000';
  mockOrderTaxBreakdown = {
    saleId: mockSale,
    instantRefundApplied: true,
    taxFreeShopCode: '123-45-67890-001',
    grossTotal: '2200000',
    eligibleGross: '2200000',
    supplyAmount: '2000000',
    vatAmount: '200000',
    feeAmount: '0',
    taxRefundDeduction: '200000',
    netPayable: '2000000',
    countryCode: 'US',
    passportDigest: '0x' + 'ab'.repeat(32),
    auditStatus: 'deducted',
  };

  let tree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    tree = Renderer.create(<MerchantScreen />);
  });
  try {
    await pressBtn(tree, '새 고객 주문');
    await pressBtn(tree, '스페셜티 원두 500g 추가');
    await pressBtn(tree, '즉시 세금 환급 적용하기');

    const passportInput = tree.root.findByProps({ accessibilityLabel: '여권 번호 확인' });
    await Renderer.act(async () => {
      passportInput.props.onChangeText('PASS-RETRY-777');
    });

    // First attempt fails with transient network error -> stays on pending screen with retry button
    await pressBtn(tree, '하드월렛으로 결제');
    expect(mockOrderCreateEnvelopes).toHaveLength(1);
    expect(mockOrderCreateEnvelopes[0].touristTaxRefund).toMatchObject({
      eligible: true,
      countryCode: 'US',
      residencyConfirmed: true,
    });
    expect(viewText(tree)).toContain('이 주문 다시 확인');

    // Retry reconcile -> must preserve the exact touristTaxRefund declaration & idempotency key!
    await pressBtn(tree, '이 주문 다시 확인');
    expect(mockOrderCreateEnvelopes).toHaveLength(2);
    expect(mockOrderCreateEnvelopes[1].command.idempotencyKey).toBe(
      mockOrderCreateEnvelopes[0].command.idempotencyKey,
    );
    expect(mockOrderCreateEnvelopes[1].touristTaxRefund).toEqual(
      mockOrderCreateEnvelopes[0].touristTaxRefund,
    );
    expect(JSON.stringify(mockOrderCreateEnvelopes)).not.toContain('PASS-RETRY-777');

    // Paid confirmation renders authoritative tax breakdown
    expect(viewText(tree)).toContain('결제 완료');
    expect(viewText(tree)).toContain('즉시 Tax Refund 차감 · -2,000원');
    expect(viewText(tree)).toContain('최종 결제 금액 · 20,000원');
  } finally {
    await Renderer.act(async () => tree.unmount());
  }
});

test('resumed or server-adjusted order displays authoritative server sale.taxBreakdown on review and paid screens', async () => {
  // Server applies 1000 bps fee (200 KRW fee -> 1,800 KRW deduction -> 20,200 KRW net) even without local submittedTaxSummary
  mockSaleState = 'preview';
  mockSaleAmount = '2020000';
  mockOrderTaxBreakdown = {
    saleId: mockSale,
    instantRefundApplied: true,
    taxFreeShopCode: '999-88-77777-002',
    grossTotal: '2200000',
    eligibleGross: '2200000',
    supplyAmount: '2000000',
    vatAmount: '200000',
    feeAmount: '20000',
    taxRefundDeduction: '180000',
    netPayable: '2020000',
    countryCode: 'JP',
    passportDigest: '0x' + 'cd'.repeat(32),
    auditStatus: 'deducted',
  };

  let tree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    tree = Renderer.create(<MerchantScreen />);
  });
  try {
    await pressBtn(tree, '새 고객 주문');
    await pressBtn(tree, '스페셜티 원두 500g 추가');
    // Submit WITHOUT toggling local tax-free banner (simulating server/handoff authoritative breakdown)
    await pressBtn(tree, '하드월렛으로 결제');

    const reviewText = viewText(tree);
    expect(reviewText).toContain('외국인 즉시 세금 환급 적용 · 999-88-77777-002');
    expect(reviewText).toContain('환급 수수료 · 200원');
    expect(reviewText).toContain('즉시 Tax Refund 차감 · -1,800원');
    expect(reviewText).toContain('최종 결제 금액 · 20,200원');

    // Transition order to paid and re-check -> paid confirmation also uses server sale.taxBreakdown
    mockSaleState = 'paid';
    await pressBtn(tree, '이 주문 다시 확인');
    const paidText = viewText(tree);
    expect(paidText).toContain('결제 완료');
    expect(paidText).toContain('외국인 즉시 세금 환급 영수증 · 지정번호 999-88-77777-002');
    expect(paidText).toContain('부가세 10% · 2,000원');
    expect(paidText).toContain('즉시 Tax Refund 차감 · -1,800원');
    expect(paidText).toContain('최종 결제 금액 · 20,200원');
  } finally {
    await Renderer.act(async () => tree.unmount());
  }
});

test('ReceiptPrint renders VAT, instant tax-free deduction, net payable, respects sale scoping, and tolerates malformed rows', async () => {
  const saleA = ref(40);
  const saleB = ref(41);
  const receiptA = ref(42);
  const receiptB = ref(43);
  const attemptA = ref(44);
  const attemptB = ref(45);

  const fallbackSummary = {
    instantRefundApplied: true,
    taxFreeShopCode: '123-45-67890-001',
    grossTotal: '2200000',
    eligibleGross: '2200000',
    supplyAmount: '2000000',
    vatAmount: '200000',
    feeAmount: '0',
    taxRefundDeduction: '200000',
    netPayable: '2000000',
  };
  const serverBreakdownA = {
    instantRefundApplied: true,
    taxFreeShopCode: 'SRV-TAX-001',
    grossTotal: '2200000',
    eligibleGross: '2200000',
    supplyAmount: '2000000',
    vatAmount: '200000',
    feeAmount: '20000',
    taxRefundDeduction: '180000',
    netPayable: '2020000',
  };

  const fmt = (u: string) => `${(BigInt(u) / 100n).toLocaleString('en-US')}원`;

  // 1. Server taxBreakdown takes precedence over fallback prop, rendering VAT + fee + deduction + net payable
  let tree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    tree = Renderer.create(
      <ReceiptPrint
        branch={mockShop}
        journal={'print-v1-' + '1'.repeat(64)}
        sale={saleA}
        taxSummary={fallbackSummary}
        formatAmount={fmt}
        locale="ko"
        transport={async op => {
          if (op === 'queue') {
            return JSON.stringify([
              { saleRef: saleA, receiptRef: receiptA, pickupNo: 10, taxBreakdown: serverBreakdownA },
            ]);
          }
          if (op === 'attempts') {
            return JSON.stringify([{ attemptId: attemptA, state: 'printed' }]);
          }
          return JSON.stringify({ attemptId: ref(46) });
        }}
        close={() => {}}
      />,
    );
  });
  const textA = viewText(tree);
  expect(textA).toContain('외국인 즉시 세금 환급 적용 · 지정번호 SRV-TAX-001');
  expect(textA).toContain('부가세 10% · 2,000원');
  expect(textA).toContain('환급 수수료 · 200원');
  expect(textA).toContain('즉시 Tax Refund 차감 · -1,800원');
  expect(textA).toContain('최종 결제 금액 · 20,200원');
  await Renderer.act(async () => tree.unmount());

  // 2. Fallback taxSummary scoped to saleA is NOT leaked onto saleB when queue lists another receipt
  let queueTree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    queueTree = Renderer.create(
      <ReceiptPrint
        branch={mockShop}
        journal={'print-v1-' + '2'.repeat(64)}
        taxSummary={{ ...fallbackSummary, saleId: saleA }}
        formatAmount={fmt}
        locale="en"
        transport={async op => {
          if (op === 'queue') {
            return JSON.stringify([
              { saleRef: saleB, receiptRef: receiptB, pickupNo: 11, taxBreakdown: { grossTotal: 'corrupt' } },
            ]);
          }
          if (op === 'attempts') {
            return JSON.stringify([{ attemptId: attemptB, state: 'printed' }]);
          }
          return JSON.stringify({ attemptId: ref(47) });
        }}
        close={() => {}}
      />,
    );
  });
  await pressBtn(queueTree, '픽업 11 영수증 열기');
  const textB = viewText(queueTree);
  expect(textB).toContain('픽업 번호');
  expect(textB).not.toContain('Instant Tax-Free Applied');
  expect(textB).not.toContain('123-45-67890-001');
  await Renderer.act(async () => queueTree.unmount());

  // 3. English locale ReceiptPrint with fallbackSummary matching sale renders VAT + deduction + net payable
  let enTree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    enTree = Renderer.create(
      <ReceiptPrint
        branch={mockShop}
        journal={'print-v1-' + '3'.repeat(64)}
        sale={saleA}
        taxSummary={{ ...fallbackSummary, saleId: saleA }}
        formatAmount={u => `₩${(BigInt(u) / 100n).toLocaleString('en-US')}`}
        locale="en"
        transport={async op => {
          if (op === 'queue') {
            return JSON.stringify([{ saleRef: saleA, receiptRef: receiptA, pickupNo: 12 }]);
          }
          if (op === 'attempts') {
            return JSON.stringify([{ attemptId: attemptA, state: 'printed' }]);
          }
          return JSON.stringify({ attemptId: ref(48) });
        }}
        close={() => {}}
      />,
    );
  });
  const textEn = viewText(enTree);
  expect(textEn).toContain('Instant Tax-Free Applied · Shop 123-45-67890-001');
  expect(textEn).toContain('VAT (10%) · ₩2,000');
  expect(textEn).toContain('Instant Tax Refund Deduction · -₩2,000');
  expect(textEn).toContain('Net Payable · ₩20,000');
  await Renderer.act(async () => enTree.unmount());
});

test('order.create taxBreakdown hydrates kiosk review screen even when order.status omits taxBreakdown', async () => {
  mockSaleState = 'preview';
  mockSaleAmount = '2000000';
  mockOrderTaxBreakdown = undefined;
  mockCreateTaxBreakdown = {
    saleId: mockSale,
    instantRefundApplied: true,
    taxFreeShopCode: 'CREATE-TAX-007',
    grossTotal: '2200000',
    eligibleGross: '2200000',
    supplyAmount: '2000000',
    vatAmount: '200000',
    feeAmount: '0',
    taxRefundDeduction: '200000',
    netPayable: '2000000',
    countryCode: 'US',
    passportDigest: '0x' + 'ee'.repeat(32),
    auditStatus: 'deducted',
  };

  let tree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    tree = Renderer.create(<MerchantScreen />);
  });
  try {
    await pressBtn(tree, '새 고객 주문');
    await pressBtn(tree, '스페셜티 원두 500g 추가');
    await pressBtn(tree, '하드월렛으로 결제');
    const text = viewText(tree);
    expect(text).toContain('외국인 즉시 세금 환급 적용 · CREATE-TAX-007');
    expect(text).toContain('즉시 Tax Refund 차감 · -2,000원');
    expect(text).toContain('최종 결제 금액 · 20,000원');
  } finally {
    await Renderer.act(async () => tree.unmount());
  }
});
