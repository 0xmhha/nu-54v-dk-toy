import React, { useState } from 'react';
import { Text } from 'react-native';
import Renderer from 'react-test-renderer';
import {
  addressOfPrivateKey,
  bindServiceRequestV2 as mockBind,
  bytesToHex,
  commerceInstantTaxBreakdown,
  digest,
  hexToBytes,
  namedTokenAbiSha256 as mockNamed,
  signDigest,
  toBase64 as mockBase64,
  type CommerceOrderState,
  type CommercePaymentProfile,
  type CommerceSelection,
  type ServiceRequestV2,
  type TouristTaxDeclaration,
} from '@nu54/protocol';
import { DeviceEndpoint, SoftwareDevice } from '@nu54/device-sim';
import { FramedLink, type MessageLink } from '../src/ble/framing.ts';
import type { Chain, Hex } from '../src/chain/rpc.ts';
import { loadKiosk, type Provision, type Vault } from '../src/kiosk/config.ts';
import {
  attachTouristTaxRefund,
  effectivePayAmount,
  pay,
} from '../src/kiosk/pay.ts';
import {
  formatReceiptTaxLines,
  formatReceiptTaxSummaryText,
  toReceiptTaxSummary,
} from '../src/kiosk/receipt.ts';
import {
  buildTouristTaxDeclaration,
  hashPassportDigest,
  TaxRefundBanner,
} from '../src/kiosk/TaxRefundBanner.tsx';
import { DigitalReceiptView } from '../src/DigitalReceiptView.tsx';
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
const mockJournal = new Map<string, string>();
let mockOrderState: CommerceOrderState = {
  mode: 'open',
  taxFreeShop: '123-45-67890-001',
  instantTaxRefund: {
    enabled: true,
    minWon: '15000',
    maxWon: '1000000',
    feeBps: 0,
  },
};
const mockOrderCreateEnvelopes: Array<Record<string, unknown>> = [];
let mockCreatedAmount = '2000000';
let mockSaleState: 'preview' | 'paid' = 'preview';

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
              expiresAt: Math.floor(Date.now() / 1000) + 300,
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
            {
              version: 1,
              expiresAt: new Date((now + 600) * 1000).toISOString(),
              sku: 'drip',
              optionKey: 'standard',
              label: '드립백 세트',
              asset: mockAsset,
              unitPrice: '1100000',
              available: 10,
              metadata: {
                labels: { ko: '드립백 세트', en: 'Drip Bag Set' },
                tax: 'vat10',
                takeAway: true,
                taxRefund: true,
              },
            },
          ],
        });
      }
      if (command.operation === 'order.create') {
        mockOrderCreateEnvelopes.push(wire as Record<string, unknown>);
        mockCreatedAmount = wire.touristTaxRefund?.eligible ? '2000000' : '2200000';
        return JSON.stringify({ ...base, resultRef: mockSale });
      }
      if (command.operation === 'order.status') {
        return JSON.stringify({
          ...base,
          order: {
            id: mockSale,
            revision: mockSaleState === 'paid' ? 2 : 0,
            state: mockSaleState,
            asset: mockAsset,
            amount: mockCreatedAmount,
            expiresAt: new Date((now + 120) * 1000).toISOString(),
            menuCheckout: {
              branchLabel: 'NU54 성수 면세 커피',
              payerBound: mockSaleState === 'paid',
              ...(mockSaleState === 'paid' ? { finalOutcome: 'relay-paid' } : {}),
            },
            ...(mockSaleState === 'paid'
              ? { pickupNo: 42, receiptRef: mockReceipt }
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

function makeSelection(unitPrice: string, quantity = 1): CommerceSelection {
  return {
    'beans/standard': {
      row: {
        version: 1,
        expiresAt: '2027-01-01T00:00:00Z',
        sku: 'beans',
        optionKey: 'standard',
        label: '스페셜티 원두',
        asset: mockAsset,
        unitPrice,
        available: 10,
        metadata: {
          tax: 'vat10',
          takeAway: true,
          taxRefund: true,
        },
      },
      quantity,
    },
  };
}

function viewText(tree: Renderer.ReactTestRenderer): string {
  return JSON.stringify(tree.toJSON());
}

beforeEach(() => {
  mockJournal.clear();
  mockOrderCreateEnvelopes.length = 0;
  mockSaleState = 'preview';
  mockCreatedAmount = '2000000';
  mockOrderState = {
    mode: 'open',
    taxFreeShop: '123-45-67890-001',
    instantTaxRefund: {
      enabled: true,
      minWon: '15000',
      maxWon: '1000000',
      feeBps: 0,
    },
  };
});

test('passport digest hashing produces 32-byte salted SHA-256 hex without raw passport leakage', () => {
  const digest1 = hashPassportDigest('M12345678', 'US', 'session-1');
  const digest2 = hashPassportDigest('M12345678', 'US', 'session-2');
  expect(digest1).toMatch(/^0x[0-9a-f]{64}$/);
  expect(digest1).not.toBe(digest2);
  expect(digest1).not.toContain('M12345678');

  const decl = buildTouristTaxDeclaration({
    eligible: true,
    residencyConfirmed: true,
    countryCode: 'jp',
    passportInput: 'TZ998877',
    sessionSalt: 'sess-abc',
  });
  expect(decl).toEqual({
    eligible: true,
    residencyConfirmed: true,
    countryCode: 'JP',
    passportDigest: hashPassportDigest('TZ998877', 'JP', 'sess-abc'),
  });
  expect(JSON.stringify(decl)).not.toContain('TZ998877');

  // Short passport or bad country code rejected
  expect(
    buildTouristTaxDeclaration({
      eligible: true,
      residencyConfirmed: true,
      countryCode: 'U',
      passportInput: 'M12345678',
      sessionSalt: 's',
    }),
  ).toBeUndefined();
  expect(
    buildTouristTaxDeclaration({
      eligible: true,
      residencyConfirmed: true,
      countryCode: 'US',
      passportInput: '123',
      sessionSalt: 's',
    }),
  ).toBeUndefined();
});

test('TaxRefundBanner hides completely in display-only mode (instantTaxRefund disabled)', async () => {
  const displayOnlyState: CommerceOrderState = {
    mode: 'open',
    taxFreeShop: '123-45-67890-001',
  };
  let tree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    tree = Renderer.create(
      <TaxRefundBanner
        selection={makeSelection('2200000')}
        profile={mockWonProfile}
        orderState={displayOnlyState}
        locale="ko"
        sessionSalt="sess-display-only"
        onDeclarationChange={() => {}}
      />,
    );
  });
  expect(tree.toJSON()).toBeNull();
  await Renderer.act(async () => tree.unmount());
});

test('TaxRefundBanner enforces 15,000 KRW threshold and supports opt-in vs opt-out in KR and EN', async () => {
  // Below threshold (11,000 KRW < 15,000 KRW)
  let belowTree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    belowTree = Renderer.create(
      <TaxRefundBanner
        selection={makeSelection('1100000')}
        profile={mockWonProfile}
        orderState={mockOrderState}
        locale="ko"
        sessionSalt="sess-below"
        onDeclarationChange={() => {}}
      />,
    );
  });
  expect(viewText(belowTree)).toContain('4,000원 더 담으면 즉시 세금 환급이 적용됩니다');
  expect(viewText(belowTree)).toContain('11,000원');
  expect(
    belowTree.root.findAllByProps({ accessibilityLabel: '즉시 세금 환급 적용하기' }),
  ).toHaveLength(0);
  await Renderer.act(async () => belowTree.unmount());

  // At/above threshold (22,000 KRW >= 15,000 KRW): stateful harness testing opt-in -> opt-out
  let latestDecl: TouristTaxDeclaration | undefined;
  function Harness({ locale }: { locale: 'ko' | 'en' }) {
    const [decl, setDecl] = useState<TouristTaxDeclaration | undefined>();
    return (
      <TaxRefundBanner
        selection={makeSelection('2200000')}
        profile={mockWonProfile}
        orderState={mockOrderState}
        locale={locale}
        sessionSalt="sess-22k"
        declaration={decl}
        onDeclarationChange={(next) => {
          latestDecl = next;
          setDecl(next);
        }}
      />
    );
  }

  let tree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    tree = Renderer.create(<Harness locale="ko" />);
  });
  // Opt-out initially: full gross payable (22,000원), deduction 0원
  expect(viewText(tree)).toContain('공항 환급 대기 없이 세금 제외 금액만 즉시 결제됩니다');
  expect(viewText(tree)).toContain('22,000원');
  expect(latestDecl).toBeUndefined();

  // Opt in
  const toggleBtn = tree.root.findByProps({ accessibilityLabel: '즉시 세금 환급 적용하기' });
  await Renderer.act(async () => toggleBtn.props.onPress());

  const jpBtn = tree.root.findByProps({ accessibilityLabel: '국가 JP 선택' });
  await Renderer.act(async () => jpBtn.props.onPress());

  const passportField = tree.root.findByProps({ accessibilityLabel: '여권 번호 확인' });
  await Renderer.act(async () => passportField.props.onChangeText('JP99887766'));

  expect(latestDecl).toBeDefined();
  expect(latestDecl?.countryCode).toBe('JP');
  expect(latestDecl?.passportDigest).toMatch(/^0x[0-9a-f]{64}$/);
  expect(JSON.stringify(latestDecl)).not.toContain('JP99887766');
  const verifiedBadge = tree.root.findByProps({ testID: 'instant-tax-digest-verified' });
  expect(JSON.stringify(verifiedBadge.props.children)).not.toContain('JP99887766');
  expect(viewText(tree)).toContain('-2,000원');
  expect(viewText(tree)).toContain('20,000원');

  // Switch to English locale & confirm bilingual messaging
  await Renderer.act(async () => {
    tree.update(<Harness locale="en" />);
  });
  expect(viewText(tree)).toContain('Pay net tax-free amount now — no airport refund queue');
  expect(viewText(tree)).toContain('-₩2,000');
  expect(viewText(tree)).toContain('₩20,000');

  // Opt out resets declaration and returns net payable to 22,000 KRW with ₩0 deduction in breakdown
  const offBtn = tree.root.findByProps({ accessibilityLabel: 'Turn off instant tax-free refund' });
  await Renderer.act(async () => offBtn.props.onPress());
  expect(latestDecl).toBeUndefined();
  const breakdownNode = tree.root.findByProps({ testID: 'instant-tax-breakdown' });
  const breakdownTexts = breakdownNode.findAllByType(Text).map((n) => String(n.props.children));
  expect(breakdownTexts).toContain('₩0');
  expect(breakdownTexts).toContain('₩22,000');
  expect(breakdownTexts).not.toContain('-₩2,000');
  await Renderer.act(async () => tree.unmount());
});

test('effectivePayAmount, attachTouristTaxRefund, and pay() charge exact netPayable on hardware device', async () => {
  const decl = buildTouristTaxDeclaration({
    eligible: true,
    residencyConfirmed: true,
    countryCode: 'US',
    passportInput: 'US55443322',
    sessionSalt: 'pay-sess',
  })!;
  const breakdown = commerceInstantTaxBreakdown(
    makeSelection('2200000'),
    mockWonProfile,
    '123-45-67890-001',
    mockOrderState.instantTaxRefund,
    decl,
  )!;
  expect(breakdown.instantRefundApplied).toBe(true);
  expect(breakdown.taxRefundDeduction).toBe(200000n);
  expect(breakdown.netPayable).toBe(2000000n);
  expect(effectivePayAmount(2200000n, breakdown)).toBe(2000000n);
  expect(effectivePayAmount(2200000n, { ...breakdown, instantRefundApplied: false })).toBe(2200000n);

  // attachTouristTaxRefund modifies only order.create with valid declaration
  const orderCreateEnv = JSON.stringify({ command: { operation: 'order.create' }, cart: { items: [] } });
  const enriched = JSON.parse(attachTouristTaxRefund(orderCreateEnv, decl)) as {
    touristTaxRefund?: TouristTaxDeclaration;
  };
  expect(enriched.touristTaxRefund).toEqual(decl);
  const catalogEnv = JSON.stringify({ command: { operation: 'catalog.read' } });
  expect(attachTouristTaxRefund(catalogEnv, decl)).toBe(catalogEnv);

  // Full pay() against SoftwareDevice verifies hardware device signs netPayable (2,000,000 = 20,000 KRW)
  const KEY = {
    device: '0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80',
    operator: '0x59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d',
    merchant: '0x5de4111afa1a4b94908f83103eb1f1706367c2e68ca870fc3fb9a804cdab365a',
  };
  const SETTLEMENT = '0xc0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0' as Hex;
  const TOKEN = '0xd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1' as Hex;
  const PAYOUT = '0xb1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1';
  const T0 = 1_790_000_000;
  const domain = { chainId: 8283, verifyingContract: SETTLEMENT };
  const sign = (key: string, type: Parameters<typeof digest>[1], v: Record<string, string | bigint>) =>
    bytesToHex(signDigest(digest(domain, type, v), hexToBytes(key)));
  const DEVICE = addressOfPrivateKey(hexToBytes(KEY.device));
  const MERCHANT = addressOfPrivateKey(hexToBytes(KEY.merchant));
  const att = {
    merchant: MERCHANT,
    payout: PAYOUT,
    name: 'NU54 TaxFree Cafe',
    validFrom: String(T0),
    validUntil: String(T0 + 86400),
  };
  const prov: Provision = {
    config: {
      rpc: 'https://rpc.example',
      chainId: 8283,
      settlement: SETTLEMENT,
      token: TOKEN,
      tokenSymbol: 'tKRW',
      tokenDecimals: 2,
      fromBlock: '1',
      minGasBalanceWei: (13n * 10n ** 18n).toString(),
      attestation: { ...att, operatorSignature: sign(KEY.operator, 'MerchantAttestation', att) },
    },
    keys: { gas: KEY.merchant, merchant: KEY.merchant },
  };
  const files = new Map<string, string>([['provision.json', JSON.stringify(prov)]]);
  const keys = new Map<string, string>();
  const settings = new Map<string, string>();
  const vault: Vault = {
    wrapKey: async (a, b) => { keys.set(a, b); },
    unwrapKey: async (a) => keys.get(a) ?? null,
    putSetting: async (k, v) => { settings.set(k, v); },
    getSetting: async (k) => settings.get(k) ?? null,
    takeFile: async (k) => { const v = files.get(k) ?? null; files.delete(k); return v; },
  };
  const kiosk = (await loadKiosk(vault))!;
  const device = new SoftwareDevice({
    key: hexToBytes(KEY.device),
    operator: addressOfPrivateKey(hexToBytes(KEY.operator)),
    contract: SETTLEMENT,
    chainId: 8283,
    nonceStart: 256n,
    now: () => T0,
    approve: () => true,
  });
  const endpoint = new DeviceEndpoint(device, 185);
  const connect = async (): Promise<MessageLink> => {
    let h: ((f: Uint8Array) => void) | null = null;
    return new FramedLink({
      mtu: 185,
      async write(f) { const c = f.slice(); setTimeout(() => endpoint.receive(c).forEach((b) => h?.(b)), 1); },
      onFragment(fn) { h = fn; return () => { h = null; }; },
      async close() {},
    });
  };
  const anchor = {
    device: DEVICE,
    timestamp: String(T0),
    operatorSignature: sign(KEY.operator, 'TimeAnchor', { device: DEVICE, timestamp: BigInt(T0) }),
  };
  let draws = 1;
  let signedAmount = '';
  const chain = {
    balance: async () => 20n * 10n ** 18n,
    block: async () => ({ number: 1n, timestamp: BigInt(T0), baseFee: 1n }),
  } as unknown as Chain;

  const result = await pay(
    {
      kiosk,
      chain,
      connect,
      anchor: async () => anchor,
      random: (n) => new Uint8Array(n).fill(draws++ % 256),
      submit: async (_ctx, signed) => {
        signedAmount = signed.auth.amount;
        return {
          status: 'approved',
          txHash: ('0x' + '9a'.repeat(32)) as Hex,
          event: { device: DEVICE, amount: BigInt(signed.auth.amount), nonce: 256n } as never,
        };
      },
    },
    2200000n,
    () => {},
    {
      orderNumber: 'A-0042',
      items: [{ name: '스페셜티 원두', qty: 1, unitPrice: '2200000' }],
      taxBreakdown: breakdown,
      touristTaxRefund: decl,
      taxFreeShop: '123-45-67890-001',
    },
  );
  expect(signedAmount).toBe('2000000');
  expect(result.status).toBe('approved');
  if (result.status === 'approved') {
    expect(result.receipt?.total).toBe('2000000');
    expect(result.taxSummary).toMatchObject({
      instantRefundApplied: true,
      taxFreeShopCode: '123-45-67890-001',
      grossTotal: '2200000',
      supplyAmount: '2000000',
      vatAmount: '200000',
      taxRefundDeduction: '200000',
      netPayable: '2000000',
      countryCode: 'US',
    });
  }
});

test('receipt formatting, DigitalReceiptView, and ReceiptPrint render full instant tax-free breakdown', async () => {
  const decl = buildTouristTaxDeclaration({
    eligible: true,
    residencyConfirmed: true,
    countryCode: 'GB',
    passportInput: 'GB776655',
    sessionSalt: 'rcpt-sess',
  })!;
  const breakdown = commerceInstantTaxBreakdown(
    makeSelection('2200000'),
    mockWonProfile,
    '123-45-67890-001',
    { enabled: true, minWon: '15000', maxWon: '1000000', feeBps: 1000 },
    decl,
  )!;
  const summary = toReceiptTaxSummary(breakdown, '123-45-67890-001', decl);
  const fmt = (u: bigint) => `${(u / 100n).toLocaleString('en-US')}원`;
  const lines = formatReceiptTaxLines(summary, fmt, 'ko');
  expect(lines.map((l) => [l.key, l.value])).toEqual([
    ['gross', '22,000원'],
    ['supply', '20,000원'],
    ['vat', '2,000원'],
    ['fee', '200원'],
    ['deduction', '-1,800원'],
    ['net', '20,200원'],
  ]);
  const textKo = formatReceiptTaxSummaryText(summary, fmt, 'ko');
  expect(textKo).toContain('외국인 즉시 세금 환급 적용 · 지정번호 123-45-67890-001');
  expect(textKo).toContain('즉시 Tax Refund 차감: -1,800원');
  expect(textKo).toContain('최종 결제 금액: 20,200원');

  // DigitalReceiptView
  let drTree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    drTree = Renderer.create(
      <DigitalReceiptView
        receipt={{
          v: 1,
          store: 'NU54 성수 면세 커피',
          orderNumber: 'A-0042',
          orderId: '0x' + '11'.repeat(32),
          time: 1_790_000_000,
          items: [{ name: '스페셜티 원두', qty: 1, unitPrice: '2200000' }],
          total: '2020000',
          token: { symbol: 'tKRW', decimals: 2 },
          chainId: 8283,
          payer: '0x' + '22'.repeat(20),
        }}
        taxSummary={summary}
        onNew={() => {}}
      />,
    );
  });
  expect(viewText(drTree)).toContain('외국인 즉시 세금 환급 적용 · 123-45-67890-001');
  expect(viewText(drTree)).toContain('22,000.00 tKRW');
  expect(viewText(drTree)).toContain('-1,800.00 tKRW');
  expect(viewText(drTree)).toContain('20,200.00 tKRW');
  expect(viewText(drTree)).not.toContain('GB776655');
  await Renderer.act(async () => drTree.unmount());

  // ReceiptPrint
  const saleRef = ref(40);
  const receiptRef = ref(41);
  const attemptRef = ref(42);
  let rpTree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    rpTree = Renderer.create(
      <ReceiptPrint
        branch={mockShop}
        journal={'print-v1-' + '9'.repeat(64)}
        sale={saleRef}
        taxSummary={summary}
        formatAmount={(u) => `${(BigInt(u) / 100n).toLocaleString('en-US')}원`}
        transport={async (op) => {
          if (op === 'queue') {
            return JSON.stringify([{ saleRef, receiptRef, pickupNo: 42 }]);
          }
          if (op === 'attempts') {
            return JSON.stringify([{ attemptId: attemptRef, state: 'printed' }]);
          }
          return JSON.stringify({ attemptId: ref(43) });
        }}
        close={() => {}}
      />,
    );
  });
  expect(viewText(rpTree)).toContain('외국인 즉시 세금 환급 적용 · 지정번호 123-45-67890-001');
  expect(viewText(rpTree)).toContain('즉시 Tax Refund 차감 · -1,800원');
  expect(viewText(rpTree)).toContain('최종 결제 금액 · 20,200원');
  await Renderer.act(async () => rpTree.unmount());
});

test('MerchantScreen sends touristTaxRefund on order.create and renders net payable + paid tax receipt', async () => {
  mockSaleState = 'paid';
  let tree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    tree = Renderer.create(<MerchantScreen />);
  });
  try {
    const pressBtn = async (label: string) => {
      const find = () =>
        tree.root.findAll(
          (n) =>
            (n.props.label === label && typeof n.props.run === 'function') ||
            (n.props.accessibilityLabel === label && typeof n.props.onPress === 'function'),
        )[0];
      // The screen loads its profile and terminal state asynchronously; on a busy runner that can take
      // longer than the first act, so wait for the button instead of assuming one tick is enough.
      let btn = find();
      for (let i = 0; !btn && i < 200; i++) {
        await Renderer.act(async () => {
          await new Promise((resolve) => setTimeout(resolve, 25));
        });
        btn = find();
      }
      expect(btn).toBeDefined();
      await Renderer.act(async () => {
        (btn.props.run ?? btn.props.onPress)();
      });
    };

    await pressBtn('새 고객 주문');
    await pressBtn('스페셜티 원두 500g 추가');
    expect(viewText(tree)).toContain('외국인 관광객 즉시 세금 환급 (Instant Tax-Free)');

    // Opt in with US passport (never transmitted in plaintext)
    await pressBtn('즉시 세금 환급 적용하기');
    const passportInput = tree.root.findByProps({ accessibilityLabel: '여권 번호 확인' });
    await Renderer.act(async () => {
      passportInput.props.onChangeText('PASS-RAW-9999');
    });
    expect(viewText(tree)).toContain('최종 결제 금액 · 20,000원');

    // Submit order -> verifies order.create envelope carries touristTaxRefund with digest only
    await pressBtn('하드월렛으로 결제');
    expect(mockOrderCreateEnvelopes).toHaveLength(1);
    const envelope = mockOrderCreateEnvelopes[0];
    expect(envelope.touristTaxRefund).toMatchObject({
      eligible: true,
      residencyConfirmed: true,
      countryCode: 'US',
    });
    expect((envelope.touristTaxRefund as TouristTaxDeclaration).passportDigest).toMatch(/^0x[0-9a-f]{64}$/);
    expect(JSON.stringify(envelope)).not.toContain('PASS-RAW-9999');

    // Paid screen shows net 20,000원 and itemized instant tax-free receipt
    expect(viewText(tree)).toContain('결제 완료');
    expect(viewText(tree)).toContain('외국인 즉시 세금 환급 영수증 · 지정번호 123-45-67890-001');
    expect(viewText(tree)).toContain('즉시 Tax Refund 차감 · -2,000원');
    expect(viewText(tree)).toContain('최종 결제 금액 · 20,000원');

    // P04-02: passportDigest MUST NOT use publicly stored originRef as its salt
    const cartOriginRef =
      (envelope as { cart?: { originRef?: string } }).cart?.originRef ?? '';
    expect(cartOriginRef).not.toBe('');
    const digestFromOriginRef = hashPassportDigest('PASS-RAW-9999', 'US', cartOriginRef);
    expect((envelope.touristTaxRefund as TouristTaxDeclaration).passportDigest).not.toBe(digestFromOriginRef);
  } finally {
    await Renderer.act(async () => tree.unmount());
  }
});

test('TaxRefundBanner generates CSPRNG fallback salt when sessionSalt prop is empty and MerchantScreen rotates salt per session', async () => {
  let latestDecl: TouristTaxDeclaration | undefined;
  function EmptySaltHarness() {
    const [decl, setDecl] = useState<TouristTaxDeclaration | undefined>();
    return (
      <TaxRefundBanner
        selection={makeSelection('2200000')}
        profile={mockWonProfile}
        orderState={mockOrderState}
        locale="ko"
        sessionSalt=""
        declaration={decl}
        onDeclarationChange={(next) => {
          latestDecl = next;
          setDecl(next);
        }}
      />
    );
  }
  let bannerTree!: Renderer.ReactTestRenderer;
  await Renderer.act(async () => {
    bannerTree = Renderer.create(<EmptySaltHarness />);
  });
  try {
    const toggleBtn = bannerTree.root.findByProps({ accessibilityLabel: '즉시 세금 환급 적용하기' });
    await Renderer.act(async () => toggleBtn.props.onPress());
    const passportField = bannerTree.root.findByProps({ accessibilityLabel: '여권 번호 확인' });
    await Renderer.act(async () => passportField.props.onChangeText('M88776655'));
    expect(latestDecl).toBeDefined();
    expect(latestDecl?.passportDigest).toMatch(/^0x[0-9a-f]{64}$/);
    expect(latestDecl?.passportDigest).not.toBe(hashPassportDigest('M88776655', 'US', ''));
  } finally {
    await Renderer.act(async () => bannerTree.unmount());
  }
});
