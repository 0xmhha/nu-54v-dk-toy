import React from 'react';
import Renderer from 'react-test-renderer';
import {TextInput} from 'react-native';
import {addressOfPrivateKey, bytesToHex, hexToBytes, signDigest} from '@nu54/protocol';
import {
  assertSafeEip712Meta,
  boardConfirmationWords,
  ExchangeClient,
  ExchangeError,
  exchangeErrorMessage,
  FAST_PATH_MAX_WON_UNITS,
  formatFxRate,
  formatUsdcUnits,
  formatWonHundredths,
  isFastPathEligible,
  parseUsdcInputToUnits,
  parseWholeWonInputToUnits,
  resolveForwardEip712Meta,
  resolveReverseEip712Meta,
  type ExchangeStatusResponse,
  type ForwardQuoteResponse,
  type ReverseQuoteResponse,
} from '../src/wallet/exchangeClient.ts';
import {
  ChargeSwapScreen,
  createWalletConnectForwardSigner,
  forwardReceiveAuthorizationDigest,
  type ExternalForwardSigner,
  type ExternalForwardTypedData,
} from '../src/wallet/ChargeSwapScreen.tsx';
import {TripEndReturnScreen} from '../src/wallet/TripEndReturnScreen.tsx';
import {
  DEVICE_MODE,
  encodeModeAttestationBody,
  HW_V2_OPCODES,
  MODE_SUBOP,
  PIN_WAIT_LOCKED,
  type ReturnV2Request,
} from '../src/wallet/hwV2Wire.ts';

const BOARD_ADDR = '0x1111111111111111111111111111111111111111';
const PAYER_ADDR = '0x2222222222222222222222222222222222222222';
const VAULT_ADDR = '0x3333333333333333333333333333333333333333';
const KRWC_ADDR = '0x4444444444444444444444444444444444444444';
const DEPOSIT_ID = '0x' + 'aa'.repeat(32);
const REDEEM_ID = '0x' + 'bb'.repeat(32);

function makeForwardQuote(wonAmount: string, usdcAmount: string): ForwardQuoteResponse {
  return {
    depositId: DEPOSIT_ID,
    quote: {
      method: 1,
      usdc: '0x5555555555555555555555555555555555555555',
      payer: PAYER_ADDR,
      usdcAmount,
      wonChainId: 8283,
      pool: '0x6666666666666666666666666666666666666666',
      won: KRWC_ADDR,
      board: BOARD_ADDR,
      wonAmount,
      rate: '140000', // 1,400.00 KRW / USDC (1e6 scale)
      feeWon: '0',
      expiresAt: Math.floor(Date.now() / 1000) + 600,
      payBy: Math.floor(Date.now() / 1000) + 1800,
      number: '1',
    },
    quoterSig: '0x' + 'cc'.repeat(65),
    chargeDepositAddr: '0x7777777777777777777777777777777777777777',
    wonPoolAddr: '0x6666666666666666666666666666666666666666',
    usdcAddr: '0x5555555555555555555555555555555555555555',
    rate: '140000',
    expiresAt: Math.floor(Date.now() / 1000) + 600,
  };
}

function makeReverseQuote(wonAmount: string, usdcAmount: string): ReverseQuoteResponse {
  return {
    redeemId: REDEEM_ID,
    quote: {
      originDepositId: DEPOSIT_ID,
      board: BOARD_ADDR,
      beneficiary: PAYER_ADDR,
      wonAmount,
      usdcAmount,
      rate: '140000',
      quoteExpiry: Math.floor(Date.now() / 1000) + 600,
      salt: '0x' + 'dd'.repeat(32),
    },
    quoterSig: '0x' + 'ee'.repeat(65),
    returnVaultAddr: VAULT_ADDR,
    krwcAddr: KRWC_ADDR,
    chargeDepositAddr: '0x7777777777777777777777777777777777777777',
    wonRedeemAddr: '0x8888888888888888888888888888888888888888',
    rate: '140000',
    expiresAt: Math.floor(Date.now() / 1000) + 600,
  };
}

function findButton(tree: Renderer.ReactTestRenderer, label: string) {
  const btn = tree.root.findAll(
    node => node.props.accessibilityLabel === label && typeof node.props.onPress === 'function',
  )[0];
  if (!btn) throw new Error(`Button not found: ${label}`);
  return btn;
}

describe('Sepolia USDC <-> StableNet KRWC Exchange & Trip-End Return', () => {
  test('exchangeClient exact integer helpers & HTTP endpoint serialization', async () => {
    expect(parseUsdcInputToUnits('25')).toBe(25_000_000n);
    expect(parseUsdcInputToUnits('12.345678')).toBe(12_345_678n);
    expect(parseUsdcInputToUnits('0')).toBeUndefined();
    expect(parseUsdcInputToUnits('-5')).toBeUndefined();
    expect(parseUsdcInputToUnits('1.1234567')).toBeUndefined();

    expect(parseWholeWonInputToUnits('50000')).toBe(5_000_000n);
    expect(parseWholeWonInputToUnits('100,000')).toBe(10_000_000n);
    expect(parseWholeWonInputToUnits('0')).toBeUndefined();
    expect(parseWholeWonInputToUnits('12.5')).toBeUndefined();

    expect(isFastPathEligible(FAST_PATH_MAX_WON_UNITS)).toBe(true);
    expect(isFastPathEligible(FAST_PATH_MAX_WON_UNITS + 1n)).toBe(false);
    expect(formatUsdcUnits('25000000')).toBe('25.00 USDC');
    expect(formatWonHundredths('3500000', 'ko')).toBe('35,000원');
    expect(formatFxRate('140000')).toContain('1,400');

    const words1 = boardConfirmationWords(BOARD_ADDR);
    const words2 = boardConfirmationWords(BOARD_ADDR);
    expect(words1).toEqual(words2);
    expect(words1.split(' · ').length).toBe(3);

    // Mock HTTP exchange transport
    const calls: {url: string; method: string; body?: string}[] = [];
    const client = new ExchangeClient('https://ops.example.test', async (url, init) => {
      calls.push({url, method: init.method, body: init.body});
      if (url.endsWith('/v2/exchange/forward/quote')) {
        return {ok: true, status: 200, json: async () => makeForwardQuote('3500000', '25000000')};
      }
      if (url.endsWith('/v2/exchange/reverse/quote')) {
        return {ok: false, status: 503, json: async () => ({error: 'CIRCUIT_BREAKER_TRIPPED', detail: 'Paused'})};
      }
      return {ok: true, status: 200, json: async () => ({state: 'completed', depositId: DEPOSIT_ID, usdcAmount: '25000000', wonAmount: '3500000', rate: '140000'})};
    });

    const quote = await client.quoteForward({board: BOARD_ADDR, payer: PAYER_ADDR, usdcAmount: '25000000'});
    expect(quote.depositId).toBe(DEPOSIT_ID);
    expect(calls[0].url).toBe('https://ops.example.test/v2/exchange/forward/quote');

    const status = await client.getStatus(DEPOSIT_ID);
    expect(status.state).toBe('completed');
    expect(calls[1].url).toBe(`https://ops.example.test/v2/exchange/status/${DEPOSIT_ID}`);

    await expect(
      client.quoteReverse({board: BOARD_ADDR, beneficiary: PAYER_ADDR, wonAmount: '3500000'}),
    ).rejects.toBeInstanceOf(ExchangeError);

    expect(exchangeErrorMessage(new ExchangeError(503, 'CIRCUIT_BREAKER_TRIPPED', ''), 'ko')).toContain('일시적으로 환전이 중단');
    expect(exchangeErrorMessage(new ExchangeError(400, 'FIRST_PAIR_CAP_EXCEEDED', ''), 'en')).toContain('50,000');
  });

  test('ChargeSwapScreen fast-path (<= 50,000 KRW ~4m) vs finality (> 50,000 KRW ~20m) & settlement completion', async () => {
    let statusStep: ExchangeStatusResponse = {
      state: 'deposited',
      depositId: DEPOSIT_ID,
      usdcAmount: '25000000',
      wonAmount: '3500000',
      rate: '140000',
      txHash11155111: '0x' + '1a'.repeat(32),
    };
    const mockClient = {
      quoteForward: jest.fn(async (req: {wonAmount?: string}) => {
        if (req.wonAmount === '10000000') {
          return makeForwardQuote('10000000', '71428571');
        }
        return makeForwardQuote('3500000', '25000000');
      }),
      submitForward: jest.fn(async () => ({
        depositId: DEPOSIT_ID,
        state: 'deposited' as const,
        usdcAmount: '25000000',
        wonAmount: '3500000',
        rate: '140000',
        txHash11155111: '0x' + '1a'.repeat(32),
      })),
      getStatus: jest.fn(async () => statusStep),
    } as unknown as ExchangeClient;

    const signAuth = jest.fn(async () => '0x' + '77'.repeat(65));
    const onCompleted = jest.fn();

    let tree!: Renderer.ReactTestRenderer;
    await Renderer.act(async () => {
      tree = Renderer.create(
        <ChargeSwapScreen
          boardAddress={BOARD_ADDR}
          defaultPayerAddress={PAYER_ADDR}
          client={mockClient}
          signForwardAuthorization={signAuth}
          onCompleted={onCompleted}
        />,
      );
    });

    try {
      // Verified board confirmation words rendered
      const initial = JSON.stringify(tree.toJSON());
      expect(initial).toContain(boardConfirmationWords(BOARD_ADDR));

      // Request fast-path quote (25 USDC -> 35,000 KRW <= 50,000 KRW)
      await Renderer.act(async () => {
        findButton(tree, '실시간 환율 견적 받기').props.onPress();
      });
      const quotedText = JSON.stringify(tree.toJSON());
      expect(quotedText).toContain('빠른 경로 · 약 4분');
      expect(quotedText).toContain('35,000원');
      expect(quotedText).toContain('0원');

      // Switch to KRWC mode & request 100,000 KRW -> finality path (~20 min)
      await Renderer.act(async () => {
        findButton(tree, 'KRWC 기준 입력').props.onPress();
      });
      const amountField = tree.root
        .findAllByType(TextInput)
        .find(n => n.props.accessibilityLabel === '원하는 KRWC 금액')!;
      await Renderer.act(async () => {
        amountField.props.onChangeText('100000');
      });
      await Renderer.act(async () => {
        findButton(tree, '실시간 환율 견적 받기').props.onPress();
      });
      expect(JSON.stringify(tree.toJSON())).toContain('최종 확정 경로 · 약 20분');

      // Back to 25 USDC fast-path, sign EIP-3009 & submit
      await Renderer.act(async () => {
        findButton(tree, 'USDC 기준 입력').props.onPress();
      });
      await Renderer.act(async () => {
        findButton(tree, '실시간 환율 견적 받기').props.onPress();
      });
      await Renderer.act(async () => {
        findButton(tree, 'EIP-3009 서명 후 충전 시작').props.onPress();
      });
      expect(signAuth).toHaveBeenCalledTimes(1);
      expect(mockClient.submitForward).toHaveBeenCalledWith(
        expect.objectContaining({depositId: DEPOSIT_ID, fast: true}),
      );

      // Refresh status -> completed (WonPool.pay arrived)
      statusStep = {
        ...statusStep,
        state: 'completed',
        txHash8283: '0x' + '2b'.repeat(32),
      };
      await Renderer.act(async () => {
        findButton(tree, '진행 상태 새로고침').props.onPress();
      });
      expect(onCompleted).toHaveBeenCalledWith(expect.objectContaining({state: 'completed'}));
      expect(JSON.stringify(tree.toJSON())).toContain('KRWC가 보드 주소에 도착했습니다');
    } finally {
      await Renderer.act(async () => tree.unmount());
    }
  });

  test('TripEndReturnScreen blocks when open orders exist, executes 0x87 reverse swap + Rental 0x8d factory wipe + recap shortcut', async () => {
    const onOpenOrders = jest.fn();
    const onOpenRecap = jest.fn();
    const mockClient = {
      quoteReverse: jest.fn(async () => makeReverseQuote('2100000', '15000000')),
      submitReverse: jest.fn(async () => ({
        redeemId: REDEEM_ID,
        state: 'won_locked_8283' as const,
        usdcAmount: '15000000',
        wonAmount: '2100000',
        txHash8283: '0x' + '3c'.repeat(32),
      })),
      getStatus: jest.fn(async () => ({
        state: 'usdc_redeemed_11155111' as const,
        depositId: REDEEM_ID,
        redeemId: REDEEM_ID,
        usdcAmount: '15000000',
        wonAmount: '2100000',
        rate: '140000',
        txHash8283: '0x' + '3c'.repeat(32),
        txHash11155111: '0x' + '4d'.repeat(32),
      })),
    } as unknown as ExchangeClient;

    const signReturnV2 = jest.fn(async (_req, wireBytes: Uint8Array) => {
      expect(wireBytes[0]).toBe(HW_V2_OPCODES.RETURN_V2);
      return {
        validAfter: 0,
        validBefore: Math.floor(Date.now() / 1000) + 3600,
        authNonce: '0x' + '99'.repeat(32),
        authSig: '0x' + '88'.repeat(65),
      };
    });

    const performRentalWipe = jest.fn(async () => {
      const body = encodeModeAttestationBody({
        subOp: MODE_SUBOP.ZEROIZE_FACTORY_RESET,
        deviceMode: DEVICE_MODE.FACTORY,
        zeroizedFlag: true,
        hwUid: new Uint8Array(16).fill(0x55),
        prevSeedDigest: new Uint8Array(32).fill(0x66),
        rentalGen: 4n,
        fwVersion: 0x020000,
      });
      const full128 = new Uint8Array(128);
      full128.set(body, 0);
      full128.set(new Uint8Array(64).fill(0xaa), 64);
      return full128;
    });

    // 1. Blocked when openOrderCount > 0
    let tree!: Renderer.ReactTestRenderer;
    await Renderer.act(async () => {
      tree = Renderer.create(
        <TripEndReturnScreen
          boardAddress={BOARD_ADDR}
          returnBeneficiaryAddress={PAYER_ADDR}
          remainingWonHundredths={2_100_000n}
          openOrderCount={2}
          deviceMode={DEVICE_MODE.RENTAL}
          client={mockClient}
          signReturnV2={signReturnV2}
          onOpenOrders={onOpenOrders}
        />,
      );
    });
    try {
      expect(JSON.stringify(tree.toJSON())).toContain('끝나지 않은 주문 2건이 있습니다');
      await Renderer.act(async () => {
        findButton(tree, '진행 중인 주문 확인').props.onPress();
      });
      expect(onOpenOrders).toHaveBeenCalledTimes(1);
    } finally {
      await Renderer.act(async () => tree.unmount());
    }

    // 2. Full Rental mode reverse swap (0x87) + 0x8d factory zeroization wipe + farewell recap
    await Renderer.act(async () => {
      tree = Renderer.create(
        <TripEndReturnScreen
          boardAddress={BOARD_ADDR}
          returnBeneficiaryAddress={PAYER_ADDR}
          remainingWonHundredths={2_100_000n}
          sepoliaBalanceText="0.05 ETH"
          btcBalanceText="0.001 sBTC"
          openOrderCount={0}
          deviceMode={DEVICE_MODE.RENTAL}
          client={mockClient}
          signReturnV2={signReturnV2}
          performRentalWipe={performRentalWipe}
          onOpenRecap={onOpenRecap}
        />,
      );
    });
    try {
      // Step 1 -> Request reverse quote
      await Renderer.act(async () => {
        findButton(tree, '잔액 전액 역환전 견적 받기').props.onPress();
      });
      const quoteView = JSON.stringify(tree.toJSON());
      expect(quoteView).toContain('15.00 USDC');
      expect(quoteView).toContain('하드월렛 물리 승인 안내 (SW1 + PIN)');

      // Step 2 -> Sign 0x87 & submit reverse swap
      await Renderer.act(async () => {
        findButton(tree, '보드 0x87 반납 서명 및 역환전 실행').props.onPress();
      });
      expect(signReturnV2).toHaveBeenCalledTimes(1);
      expect(mockClient.submitReverse).toHaveBeenCalledTimes(1);

      // Step 3 -> Refresh status until Sepolia USDC arrives
      await Renderer.act(async () => {
        findButton(tree, '반환 상태 새로고침').props.onPress();
      });
      expect(JSON.stringify(tree.toJSON())).toContain('원래 Sepolia 지갑으로 안전하게 반환되었습니다');

      // Step 4 -> Rental mode 0x8d factory zeroization wipe
      await Renderer.act(async () => {
        findButton(tree, '대여 기기 보안 소거(0x8d) 실행').props.onPress();
      });
      expect(performRentalWipe).toHaveBeenCalledTimes(1);
      const wipedView = JSON.stringify(tree.toJSON());
      expect(wipedView).toContain('공장 초기화 증명 확인 완료');
      expect(wipedView).toContain('완전 소거됨 · Factory');

      // Open Korea Trip Recap shortcut
      await Renderer.act(async () => {
        findButton(tree, '한국 여행 리캡 보기').props.onPress();
      });
      expect(onOpenRecap).toHaveBeenCalledTimes(1);
    } finally {
      await Renderer.act(async () => tree.unmount());
    }

    // 3. PIN-locked board (0x7fffffff) shows SW1-only prompt (no PIN required)
    await Renderer.act(async () => {
      tree = Renderer.create(
        <TripEndReturnScreen
          boardAddress={BOARD_ADDR}
          returnBeneficiaryAddress={PAYER_ADDR}
          remainingWonHundredths={2_100_000n}
          openOrderCount={0}
          deviceMode={DEVICE_MODE.PERSONAL}
          pinWait={PIN_WAIT_LOCKED}
          client={mockClient}
          signReturnV2={signReturnV2}
        />,
      );
    });
    try {
      await Renderer.act(async () => {
        findButton(tree, '잔액 전액 역환전 견적 받기').props.onPress();
      });
      expect(JSON.stringify(tree.toJSON())).toContain('PIN 잠금 반납 전용 안내 (SW1 단독)');
    } finally {
      await Renderer.act(async () => tree.unmount());
    }
  });

  test('TripEndReturnScreen prevents silent over-signing when quote exceeds balance or remainingWonBaseUnits and rejects invalid wonUnitScale', async () => {
    const signReturnV2 = jest.fn();

    // 1. Inconsistent remainingWonBaseUnits (e.g. caller forgot to divide by 10^16) blocks quoting at Step 1
    const quoteSpy = jest.fn(async () => makeReverseQuote('1000000', '7142857'));
    const blockedClient = {
      quoteReverse: quoteSpy,
      submitReverse: jest.fn(),
      getStatus: jest.fn(),
    } as unknown as ExchangeClient;

    let tree!: Renderer.ReactTestRenderer;
    await Renderer.act(async () => {
      tree = Renderer.create(
        <TripEndReturnScreen
          boardAddress={BOARD_ADDR}
          returnBeneficiaryAddress={PAYER_ADDR}
          remainingWonHundredths={10_000n * 10n ** 18n}
          remainingWonBaseUnits={10_000n * 10n ** 18n}
          wonUnitScale={10n ** 16n}
          openOrderCount={0}
          deviceMode={DEVICE_MODE.PERSONAL}
          client={blockedClient}
          signReturnV2={signReturnV2}
        />,
      );
    });
    try {
      const btn = findButton(tree, '잔액 전액 역환전 견적 받기');
      expect(btn.props.disabled).toBe(true);
      await Renderer.act(async () => {
        btn.props.onPress();
      });
      expect(quoteSpy).not.toHaveBeenCalled();
    } finally {
      await Renderer.act(async () => tree.unmount());
    }

    // 2. Backend returns inflated quote.quote.wonAmount (> remainingWonHundredths) -> refuses 0x87 signing
    const inflatedClient = {
      quoteReverse: jest.fn(async () => makeReverseQuote('2000000', '14285714')),
      submitReverse: jest.fn(),
      getStatus: jest.fn(),
    } as unknown as ExchangeClient;

    await Renderer.act(async () => {
      tree = Renderer.create(
        <TripEndReturnScreen
          boardAddress={BOARD_ADDR}
          returnBeneficiaryAddress={PAYER_ADDR}
          remainingWonHundredths={1_000_000n}
          remainingWonBaseUnits={10_000n * 10n ** 18n}
          wonUnitScale={10n ** 16n}
          openOrderCount={0}
          deviceMode={DEVICE_MODE.PERSONAL}
          client={inflatedClient}
          signReturnV2={signReturnV2}
        />,
      );
    });
    try {
      await Renderer.act(async () => {
        findButton(tree, '잔액 전액 역환전 견적 받기').props.onPress();
      });
      await Renderer.act(async () => {
        findButton(tree, '보드 0x87 반납 서명 및 역환전 실행').props.onPress();
      });
      expect(signReturnV2).not.toHaveBeenCalled();
      expect(JSON.stringify(tree.toJSON())).toContain('trip-return-error');
    } finally {
      await Renderer.act(async () => tree.unmount());
    }

    // 3. Invalid wonUnitScale (0n) blocks quoting cleanly
    await Renderer.act(async () => {
      tree = Renderer.create(
        <TripEndReturnScreen
          boardAddress={BOARD_ADDR}
          returnBeneficiaryAddress={PAYER_ADDR}
          remainingWonHundredths={1_000_000n}
          wonUnitScale={0n}
          openOrderCount={0}
          deviceMode={DEVICE_MODE.PERSONAL}
          client={blockedClient}
          signReturnV2={signReturnV2}
        />,
      );
    });
    try {
      const btn = findButton(tree, '잔액 전액 역환전 견적 받기');
      expect(btn.props.disabled).toBe(true);
      expect(quoteSpy).not.toHaveBeenCalled();
    } finally {
      await Renderer.act(async () => tree.unmount());
    }
  });

  test('H-06 validates dynamic EIP-712 domain metadata and rejects malformed server overrides', async () => {
    // 1. Valid server-supplied metadata takes precedence over hardcoded defaults
    const fwdMeta = resolveForwardEip712Meta({
      ...makeForwardQuote('3500000', '25000000'),
      usdcTokenName: 'TestUSDC',
      usdcTokenVersion: '2',
      usdcDecimals: 6,
    });
    expect(fwdMeta).toEqual({tokenName: 'TestUSDC', tokenVersion: '2', decimals: 6});

    const revMeta = resolveReverseEip712Meta({
      ...makeReverseQuote('2100000', '15000000'),
      krwcTokenName: 'TestKRW3009',
      krwcTokenVersion: '3',
      krwcDecimals: 18,
      krwcUnitScale: '10000000000000000',
    });
    expect(revMeta).toEqual({
      tokenName: 'TestKRW3009',
      tokenVersion: '3',
      decimals: 18,
      unitScale: 10_000_000_000_000_000n,
    });

    // 2. Omitted optional metadata safely falls back to defaults
    expect(resolveForwardEip712Meta(makeForwardQuote('3500000', '25000000'))).toEqual({
      tokenName: 'NU54 Test USD',
      tokenVersion: '1',
      decimals: 6,
    });
    expect(resolveReverseEip712Meta(makeReverseQuote('2100000', '15000000'))).toEqual({
      tokenName: 'KRWC',
      tokenVersion: '1',
      decimals: 2,
      unitScale: 1n,
    });

    // 3. Rejects empty string, control chars, >64 chars, out-of-range decimals, non-positive unitScale
    const defaults = {tokenName: 'KRWC', tokenVersion: '1', decimals: 2, unitScale: 1n};
    expect(() => assertSafeEip712Meta({tokenName: ''}, defaults)).toThrow(ExchangeError);
    expect(() => assertSafeEip712Meta({tokenName: '   '}, defaults)).toThrow(ExchangeError);
    expect(() => assertSafeEip712Meta({tokenName: 'Bad\u0000Name'}, defaults)).toThrow(ExchangeError);
    expect(() => assertSafeEip712Meta({tokenName: 'Bad\nName'}, defaults)).toThrow(ExchangeError);
    expect(() => assertSafeEip712Meta({tokenName: 'A'.repeat(65)}, defaults)).toThrow(ExchangeError);
    expect(() => assertSafeEip712Meta({tokenVersion: ''}, defaults)).toThrow(ExchangeError);
    expect(() => assertSafeEip712Meta({decimals: -1}, defaults)).toThrow(ExchangeError);
    expect(() => assertSafeEip712Meta({decimals: 19}, defaults)).toThrow(ExchangeError);
    expect(() => assertSafeEip712Meta({decimals: 6.5}, defaults)).toThrow(ExchangeError);
    expect(() => assertSafeEip712Meta({unitScale: '0'}, defaults)).toThrow(ExchangeError);
    expect(() => assertSafeEip712Meta({unitScale: '-10'}, defaults)).toThrow(ExchangeError);
    expect(() => assertSafeEip712Meta({unitScale: '01'}, defaults)).toThrow(ExchangeError);

    // 4. ExchangeClient rejects malformed metadata returned by server
    const badClient = new ExchangeClient('https://ops.example.test', async url => {
      if (url.endsWith('/v2/exchange/forward/quote')) {
        return {
          ok: true,
          status: 200,
          json: async () => ({...makeForwardQuote('3500000', '25000000'), usdcTokenName: 'bad\u0007token'}),
        };
      }
      return {
        ok: true,
        status: 200,
        json: async () => ({...makeReverseQuote('2100000', '15000000'), krwcUnitScale: '0'}),
      };
    });
    await expect(badClient.quoteForward({board: BOARD_ADDR, payer: PAYER_ADDR, usdcAmount: '25000000'})).rejects.toMatchObject({
      code: 'INVALID_EIP712_META',
    });
    await expect(badClient.quoteReverse({board: BOARD_ADDR, beneficiary: PAYER_ADDR, wonAmount: '2100000'})).rejects.toMatchObject({
      code: 'INVALID_EIP712_META',
    });
  });

  test('C-01 + H-06 ChargeSwapScreen verifies ecrecover(digest, sig) === quote.quote.payer with dynamic EIP-712 domain and WalletConnect eth_signTypedData_v4', async () => {
    const payerPriv = hexToBytes('0x' + '22'.repeat(32));
    const wrongPriv = hexToBytes('0x' + '33'.repeat(32));
    const payerAddr = addressOfPrivateKey(payerPriv);

    const dynamicQuote: ForwardQuoteResponse = {
      ...makeForwardQuote('3500000', '25000000'),
      usdcTokenName: 'TestUSDC',
      usdcTokenVersion: '2',
      usdcDecimals: 6,
    };
    dynamicQuote.quote.payer = payerAddr;

    const submitForward = jest.fn(async () => ({
      depositId: DEPOSIT_ID,
      state: 'deposited' as const,
      usdcAmount: '25000000',
      wonAmount: '3500000',
      rate: '140000',
    }));
    const mockClient = {
      quoteForward: jest.fn(async () => dynamicQuote),
      submitForward,
      getStatus: jest.fn(),
    } as unknown as ExchangeClient;

    // 1. Wrong signer (mismatched ecrecover) MUST be rejected before submitForward!
    const capturedTypedData: ExternalForwardTypedData[] = [];
    const mismatchedSigner: ExternalForwardSigner = jest.fn(async (q, td) => {
      capturedTypedData.push(td);
      const digest = forwardReceiveAuthorizationDigest(q, td);
      return bytesToHex(signDigest(digest, wrongPriv), true) as `0x${string}`;
    });

    let tree!: Renderer.ReactTestRenderer;
    await Renderer.act(async () => {
      tree = Renderer.create(
        <ChargeSwapScreen
          boardAddress={BOARD_ADDR}
          defaultPayerAddress={payerAddr}
          client={mockClient}
          externalForwardSigner={mismatchedSigner}
        />,
      );
    });
    try {
      await Renderer.act(async () => {
        findButton(tree, '실시간 환율 견적 받기').props.onPress();
      });
      await Renderer.act(async () => {
        findButton(tree, 'EIP-3009 서명 후 충전 시작').props.onPress();
      });
      expect(capturedTypedData).toHaveLength(1);
      expect(capturedTypedData[0]?.domain).toEqual({
        name: 'TestUSDC',
        version: '2',
        chainId: 11155111,
        verifyingContract: dynamicQuote.usdcAddr,
      });
      expect(submitForward).not.toHaveBeenCalled();
      expect(JSON.stringify(tree.toJSON())).toContain('charge-swap-error');
    } finally {
      await Renderer.act(async () => tree.unmount());
    }

    // 2. WalletConnect eth_signTypedData_v4 adapter with matching payer key passes ecrecover & submits cleanly
    const wcRequests: {method: string; params: readonly [string, string]; chainId: string}[] = [];
    const wcSigner = createWalletConnectForwardSigner({
      request: async args => {
        wcRequests.push(args);
        const parsed = JSON.parse(args.params[1]) as ExternalForwardTypedData;
        const digest = forwardReceiveAuthorizationDigest(dynamicQuote, parsed);
        return bytesToHex(signDigest(digest, payerPriv), true);
      },
    });

    await Renderer.act(async () => {
      tree = Renderer.create(
        <ChargeSwapScreen
          boardAddress={BOARD_ADDR}
          defaultPayerAddress={payerAddr}
          client={mockClient}
          externalForwardSigner={wcSigner}
        />,
      );
    });
    try {
      await Renderer.act(async () => {
        findButton(tree, '실시간 환율 견적 받기').props.onPress();
      });
      await Renderer.act(async () => {
        findButton(tree, 'EIP-3009 서명 후 충전 시작').props.onPress();
      });
      expect(wcRequests).toHaveLength(1);
      expect(wcRequests[0]?.method).toBe('eth_signTypedData_v4');
      expect(wcRequests[0]?.chainId).toBe('eip155:11155111');
      expect(wcRequests[0]?.params[0]).toBe(payerAddr.toLowerCase());
      expect(submitForward).toHaveBeenCalledTimes(1);
    } finally {
      await Renderer.act(async () => tree.unmount());
    }

    // 3. No signer attached fails closed (FORWARD_SIGNER_REQUIRED) without calling submitForward
    submitForward.mockClear();
    await Renderer.act(async () => {
      tree = Renderer.create(
        <ChargeSwapScreen
          boardAddress={BOARD_ADDR}
          defaultPayerAddress={payerAddr}
          client={mockClient}
        />,
      );
    });
    try {
      await Renderer.act(async () => {
        findButton(tree, '실시간 환율 견적 받기').props.onPress();
      });
      await Renderer.act(async () => {
        findButton(tree, 'EIP-3009 서명 후 충전 시작').props.onPress();
      });
      expect(submitForward).not.toHaveBeenCalled();
      expect(JSON.stringify(tree.toJSON())).toContain('charge-swap-error');
    } finally {
      await Renderer.act(async () => tree.unmount());
    }
  });

  test('H-06 TripEndReturnScreen prefers validated server krwcTokenName/Version/UnitScale over fallback props', async () => {
    const signedReqs: ReturnV2Request[] = [];
    const serverQuote: ReverseQuoteResponse = {
      ...makeReverseQuote('1000000', '7142857'),
      krwcTokenName: 'TestKRW3009',
      krwcTokenVersion: '2',
      krwcDecimals: 6,
      krwcUnitScale: '10000',
    };
    const mockClient = {
      quoteReverse: jest.fn(async () => serverQuote),
      submitReverse: jest.fn(async () => ({
        redeemId: REDEEM_ID,
        state: 'won_locked_8283' as const,
        usdcAmount: '7142857',
        wonAmount: '1000000',
      })),
      getStatus: jest.fn(),
    } as unknown as ExchangeClient;

    const signReturnV2 = jest.fn(async (req: ReturnV2Request) => {
      signedReqs.push(req);
      return {
        validAfter: 0,
        validBefore: Math.floor(Date.now() / 1000) + 600,
        authNonce: '0x' + '99'.repeat(32),
        authSig: '0x' + '88'.repeat(65),
      };
    });

    let tree!: Renderer.ReactTestRenderer;
    await Renderer.act(async () => {
      tree = Renderer.create(
        <TripEndReturnScreen
          boardAddress={BOARD_ADDR}
          returnBeneficiaryAddress={PAYER_ADDR}
          remainingWonHundredths={1_000_000n}
          remainingWonBaseUnits={10_000n * 10n ** 6n}
          wonTokenName="FallbackKRW"
          wonTokenVersion="1"
          wonUnitScale={1n}
          openOrderCount={0}
          deviceMode={DEVICE_MODE.PERSONAL}
          client={mockClient}
          signReturnV2={signReturnV2}
        />,
      );
    });
    try {
      await Renderer.act(async () => {
        findButton(tree, '잔액 전액 역환전 견적 받기').props.onPress();
      });
      await Renderer.act(async () => {
        findButton(tree, '보드 0x87 반납 서명 및 역환전 실행').props.onPress();
      });
      expect(signedReqs).toHaveLength(1);
      expect(signedReqs[0]?.tokenName).toBe('TestKRW3009');
      expect(signedReqs[0]?.tokenVersion).toBe('2');
      expect(signedReqs[0]?.amount).toBe(1_000_000n * 10_000n);
    } finally {
      await Renderer.act(async () => tree.unmount());
    }
  });
});
