import {secp256k1} from '@noble/curves/secp256k1';
import {keccak_256} from '@noble/hashes/sha3';
import {bytesToBig, bytesToHex, hexToBytes, type CommerceCart} from '@nu54/protocol';
import {demoGasKey, demoStorePayee, gasAccount, payDemoOrder, signLegacyTransaction, transferWithAuthorizationData} from '../src/merchant/demoPayment';
import {SessionNeeded, StoreAccess, type AccessParts} from '../src/merchant/storeAccess';

jest.mock('../src/specs/NativeCommerceHttp.ts', () => ({__esModule: true, default: null}));
jest.mock('../src/specs/NativeOwnerWallet.ts', () => ({__esModule: true, default: null}));

const tKRW = '0x6cc9a40694b62d37708c498f4f767f13807765ea';
const board = '0x' + '11'.repeat(20);
const nonce = 'ab'.repeat(32);
const boardSignature = '22'.repeat(32) + '33'.repeat(32) + '1c';

// An RLP reader of its own, so the encoder is checked by something it does not share.
function rlp(bytes: Uint8Array): Uint8Array[] {
  const read = (at: number): [Uint8Array | Uint8Array[], number] => {
    const tag = bytes[at];
    if (tag < 0x80) return [bytes.subarray(at, at + 1), at + 1];
    const list = tag >= 0xc0, base = list ? 0xc0 : 0x80;
    let size = tag - base, start = at + 1;
    if (size > 55) {
      const width = size - 55;
      size = Number(bytesToBig(bytes.subarray(start, start + width)));
      start += width;
    }
    if (!list) return [bytes.subarray(start, start + size), start + size];
    const items: Uint8Array[] = [];
    for (let next = start; next < start + size;) {
      const [item, after] = read(next);
      items.push(item as Uint8Array);
      next = after;
    }
    return [items, start + size];
  };
  return read(0)[0] as Uint8Array[];
}
const int = (field: Uint8Array) => field.length ? bytesToBig(field) : 0n;

describe('transferWithAuthorization call', () => {
  test('is the EIP-3009 selector and nine words in the order of the ABI', () => {
    const data = transferWithAuthorizationData({from: board, to: demoStorePayee, value: 2200000n, validBefore: 1_800_000_170, nonce, signature: boardSignature});
    const selector = bytesToHex(keccak_256(new TextEncoder().encode(
      'transferWithAuthorization(address,address,uint256,uint256,uint256,bytes32,uint8,bytes32,bytes32)')).subarray(0, 4), false);
    expect(selector).toBe('e3ee160e');
    expect(data.slice(0, 10)).toBe('0x' + selector);
    const words = data.slice(10).match(/.{64}/g)!;
    expect(words).toHaveLength(9);
    expect(words[0]).toBe(board.slice(2).padStart(64, '0'));
    expect(words[1]).toBe(demoStorePayee.slice(2).padStart(64, '0'));
    expect(BigInt('0x' + words[2])).toBe(2200000n);
    expect(BigInt('0x' + words[3])).toBe(0n);
    expect(BigInt('0x' + words[4])).toBe(1_800_000_170n);
    expect(words[5]).toBe(nonce);
    expect(BigInt('0x' + words[6])).toBe(28n);
    expect(words[7]).toBe('22'.repeat(32));
    expect(words[8]).toBe('33'.repeat(32));
  });
});

describe('the gas account transaction', () => {
  test('is a legacy EIP-155 transaction of chain 8283 signed by the gas account', () => {
    const key = new Uint8Array(32).fill(7);
    const data = transferWithAuthorizationData({from: board, to: demoStorePayee, value: 1n, validBefore: 9, nonce, signature: boardSignature});
    const {raw, hash} = signLegacyTransaction({nonce: 5n, gasPrice: 1_000_000_000n, gas: 120_000n, to: tKRW, data}, key);
    const bytes = hexToBytes(raw.slice(2));
    expect(hash).toBe(bytesToHex(keccak_256(bytes), true));
    const [n, price, gas, to, value, input, v, r, s] = rlp(bytes);
    expect([int(n), int(price), int(gas), int(value)]).toEqual([5n, 1_000_000_000n, 120_000n, 0n]);
    expect(bytesToHex(to, true)).toBe(tKRW);
    expect(bytesToHex(input, true)).toBe(data);
    const recovery = int(v) - 8283n * 2n - 35n;
    expect([0n, 1n]).toContain(recovery);
    // The signed payload is the nine fields with the chain ID, 0 and 0 in place of v, r and s.
    const encode = (items: Uint8Array[]) => {
      const head = (length: number, base: number) => length < 56 ? [base + length] : (() => {
        const size = hexToBytes(length.toString(16).padStart(length > 255 ? 4 : 2, '0'));
        return [base + 55 + size.length, ...size];
      })();
      const parts = items.map(item => item.length === 1 && item[0] < 0x80 ? [...item] : [...head(item.length, 0x80), ...item]).flat();
      return Uint8Array.from([...head(parts.length, 0xc0), ...parts]);
    };
    const unsigned = encode([n, price, gas, to, value, input, hexToBytes('205b'), new Uint8Array(), new Uint8Array()]);
    const signer = new secp256k1.Signature(int(r), int(s)).addRecoveryBit(Number(recovery)).recoverPublicKey(keccak_256(unsigned)).toRawBytes(false);
    expect(bytesToHex(keccak_256(signer.subarray(1)).subarray(12), true)).toBe(gasAccount(key));
  });

  test('the gas key is made once and kept in the sealed journal', async () => {
    const kept = new Map<string, string>();
    const random = jest.fn(async () => Buffer.from(new Uint8Array(32).fill(9)).toString('base64'));
    const storage = {loadJournal: async (name: string) => kept.get(name) ?? '', saveJournal: async (name: string, value: string) => { kept.set(name, value); }, randomBytes: random};
    const first = await demoGasKey(storage), again = await demoGasKey(storage);
    expect(bytesToHex(first, false)).toBe('09'.repeat(32));
    expect(again).toEqual(first);
    expect(random).toHaveBeenCalledTimes(1);
    expect([...kept.keys()][0]).toMatch(/^customer-order-[0-9a-f]{64}$/);
  });
});

describe('paying a demo order', () => {
  const key = new Uint8Array(32).fill(7);
  function chain(answers: Record<string, unknown> = {}) {
    const sent: string[] = [];
    const rpc = jest.fn(async (method: string, params: readonly unknown[]) => {
      if (method === 'eth_sendRawTransaction') { sent.push(params[0] as string); return bytesToHex(keccak_256(hexToBytes((params[0] as string).slice(2))), true); }
      return ({eth_getBalance: '0xde0b6b3a7640000', eth_gasPrice: '0x3b9aca00', eth_getTransactionCount: '0x5', eth_estimateGas: '0x186a0',
        eth_getTransactionReceipt: {status: '0x1'}, ...answers} as Record<string, unknown>)[method];
    });
    return {rpc, sent};
  }
  const order = (rpc: ReturnType<typeof chain>['rpc'], sign = jest.fn(async () => boardSignature)) => ({
    payment: payDemoOrder({rpc, key, token: tKRW, payer: board, amount: BigInt('2200000'), nonce, now: 1_800_000_000, sign, pause: async () => {}}),
    sign,
  });

  test('the board signs the order total in tKRW units to the store, and the gas account sends it', async () => {
    const {rpc, sent} = chain();
    const {payment, sign} = order(rpc);
    const hash = await payment;
    // 22,000 won is 2,200,000 units of tKRW (two decimals): the amount the server gave is signed as it is.
    expect(sign).toHaveBeenCalledWith({token: tKRW, payer: board, to: demoStorePayee, amount: 2200000n, validBefore: 1_800_000_170, nonce});
    expect(sent).toHaveLength(1);
    expect(hash).toBe(bytesToHex(keccak_256(hexToBytes(sent[0].slice(2))), true));
    const fields = rlp(hexToBytes(sent[0].slice(2)));
    expect(bytesToHex(fields[3], true)).toBe(tKRW);
    expect(bytesToHex(fields[5], true)).toBe(transferWithAuthorizationData({from: board, to: demoStorePayee, value: 2200000n, validBefore: 1_800_000_170, nonce, signature: boardSignature}));
    expect(rpc).toHaveBeenCalledWith('eth_estimateGas', [{from: gasAccount(key), to: tKRW, data: bytesToHex(fields[5], true)}]);
  });

  test('a gas account with nothing is said before the board is asked', async () => {
    const {rpc, sent} = chain({eth_getBalance: '0x0'});
    const {payment, sign} = order(rpc);
    await expect(payment).rejects.toThrow('GAS_SHORT');
    expect(sign).not.toHaveBeenCalled();
    expect(sent).toHaveLength(0);
  });

  test('a gas account with less than the gas is not sent from', async () => {
    const {rpc, sent} = chain({eth_getBalance: '0x1'});
    await expect(order(rpc).payment).rejects.toThrow('GAS_SHORT');
    expect(sent).toHaveLength(0);
  });

  test('a transaction the chain reverted is a failure with its hash', async () => {
    const {rpc} = chain({eth_getTransactionReceipt: {status: '0x0'}});
    await expect(order(rpc).payment).rejects.toMatchObject({message: 'TX_REVERTED', hash: expect.stringMatching(/^0x[0-9a-f]{64}$/)});
  });

  test('the board refusing sends nothing', async () => {
    const {rpc, sent} = chain();
    await expect(order(rpc, jest.fn(async () => { throw new Error('BOARD_REFUSED'); })).payment).rejects.toThrow('BOARD_REFUSED');
    expect(sent).toHaveLength(0);
  });
});

describe('a store page of a demo build', () => {
  const branch = '7d0c1e7a-2b7e-4d8a-9c55-0f6a2b1c3d4e';
  const sale = '3f6c2a1b-9d8e-4c7b-8a6f-1e2d3c4b5a69';
  const cart: CommerceCart = {origin: 'menu', originRef: '0b1c2d3e-4f50-4a6b-8c7d-9e0f1a2b3c4d', menuVersion: 1,
    items: [{sku: 'beans', option_key: 'standard', quantity: 1}]};
  const parts = (devMode: boolean, post: AccessParts['post']): AccessParts => ({
    post, origin: 'http://127.0.0.1:8080', board: {open: async () => { throw new Error('BOARD_NOT_FOUND'); }},
    pin: {chain: 8283, contract: '0x000000000000000000000000000000000000d301', asset: tKRW, token: {name: 'NU54 Test KRW', symbol: 'tKRW', label: 'tKRW', decimals: 2}},
    wallet: async () => ({account: board, generation: '1', rpc: async () => { throw new Error('CHAIN'); }}),
    now: () => 1_800_000_000, devMode,
  });

  test('a production build still needs the store in the order contract, and orders nothing without a session', async () => {
    const post = jest.fn(async () => ({status: 404, body: null}));
    const access = await StoreAccess.open({branch, name: 'Cafe'}, parts(false, post));
    expect(access.devMode).toBe(false);
    expect(await access.ensure({purpose: 'checkout', branch})).toEqual({kind: 'payment', code: 'NO_MERCHANT'});
    await expect(access.client.reserve(cart, tKRW, '5a6b7c8d-9e0f-4a1b-8c2d-3e4f5a6b7c8d')).rejects.toBeInstanceOf(SessionNeeded);
    expect(post).not.toHaveBeenCalled();
  });

  test('a demo build orders on the demo server without a board proof, and the order turns paid after its payment', async () => {
    const post = jest.fn(async (path: string, _body: string, _session?: string) => path === '/v2/customer/commerce'
      ? {status: 200, body: {status: 'ok', resultRef: sale, saleId: sale, pickupNo: 7, amount: '2200000'}}
      : {status: 404, body: null});
    const access = await StoreAccess.open({branch, name: 'Cafe'}, parts(true, post));
    expect(access.devMode).toBe(true);
    expect(await access.ensure({purpose: 'checkout', branch})).toBeUndefined();
    expect(post).not.toHaveBeenCalled();
    expect(await access.client.reserve(cart, tKRW, '5a6b7c8d-9e0f-4a1b-8c2d-3e4f5a6b7c8d')).toBe(sale);
    expect(post).toHaveBeenCalledTimes(1);
    const [path, body, session] = post.mock.calls[0];
    expect(path).toBe('/v2/customer/commerce');
    expect(session).toBeUndefined();
    expect(JSON.parse(body)).toMatchObject({branch, cart: {items: [{sku: 'beans', option_key: 'standard', quantity: 1}]}});
    expect(await access.client.status(sale)).toMatchObject({id: sale, state: 'preview', asset: tKRW, amount: '2200000'});
    access.devPaid(sale);
    expect(await access.client.status(sale)).toMatchObject({id: sale, state: 'paid', amount: '2200000', pickupNo: 7});
  });
});
