/// <reference types="node" />
import {concat, fromBase64, toBase64} from '@nu54/protocol';
import type {Spec as NativeOwnerWallet} from '../src/specs/NativeOwnerWallet';
import type {Spec as NativeBLE} from '../src/specs/NativeRenterBle';
import {
  configureSimV2DevBridge,
  SIM_V2_DEVICE_HANDLE,
} from '../src/wallet/boardLink';
import {OwnerSession} from '../src/wallet/ownerSession';
import {
  createSimV2OwnerBle,
  ownerGattWsUrl,
  resolveOwnerBle,
  type SimGattWebSocketEvent,
  type SimGattWebSocketLike,
} from '../src/wallet/simV2BleAdapter';

class MockGattWebSocket implements SimGattWebSocketLike {
  readyState = 0; // CONNECTING
  binaryType?: string;
  onopen: ((event?: unknown) => void) | null = null;
  onmessage: ((event: SimGattWebSocketEvent) => void) | null = null;
  onerror: ((event?: unknown) => void) | null = null;
  onclose: ((event?: unknown) => void) | null = null;

  readonly url: string;
  readonly sent: ArrayBuffer[] = [];
  closeCount = 0;

  constructor(url: string) {
    this.url = url;
  }

  send(data: ArrayBuffer): void {
    this.sent.push(data);
  }

  close(): void {
    this.closeCount += 1;
    this.readyState = 3; // CLOSED
  }

  triggerOpen(): void {
    this.readyState = 1; // OPEN
    this.onopen?.({});
  }

  triggerMessage(data: unknown): void {
    this.onmessage?.({data});
  }

  triggerError(): void {
    this.onerror?.({});
  }

  triggerClose(): void {
    this.readyState = 3; // CLOSED
    this.onclose?.({});
  }
}

function makeFallbackBle() {
  return {
    scan: jest.fn(async (_service: string, _seconds: number) => {}),
    stopScan: jest.fn(async () => {}),
    scanOwner: jest.fn(async (_service: string, _seconds: number) => {}),
    bond: jest.fn(async (_address: string, _passkey: string) => true),
    isBonded: jest.fn(async (_address: string) => true),
    removeBond: jest.fn(async (_address: string) => true),
    connect: jest.fn(async (_address: string, _service: string, _rx: string, _tx: string) => 247),
    connectOwner: jest.fn(async (_address: string, _service: string, _rx: string, _tx: string) => 23),
    writeFragment: jest.fn(async (_base64: string) => {}),
    disconnect: jest.fn(async () => {}),
    randomBytes: jest.fn(async (_n: number) => 'AAAA'),
    loadDevices: jest.fn(async () => '[]'),
    saveDevices: jest.fn(async (_json: string) => {}),
    onScan: jest.fn((_listener: (event: string) => void | Promise<void>) => ({remove: jest.fn()})),
    onFragment: jest.fn((_listener: (event: string) => void | Promise<void>) => ({remove: jest.fn()})),
    onDisconnect: jest.fn((_listener: (event: string) => void | Promise<void>) => ({remove: jest.fn()})),
    onBondLost: jest.fn((_listener: (event: string) => void | Promise<void>) => ({remove: jest.fn()})),
  } satisfies NativeBLE;
}

describe('simV2BleAdapter', () => {
  const originalDev = (globalThis as {__DEV__?: boolean}).__DEV__;
  const originalEnv = process.env.NU54_SIM_V2_BRIDGE_URL;
  const originalWebSocket = (globalThis as {WebSocket?: unknown}).WebSocket;

  afterEach(() => {
    (globalThis as {__DEV__?: boolean}).__DEV__ = originalDev;
    if (originalEnv === undefined) {
      delete process.env.NU54_SIM_V2_BRIDGE_URL;
    } else {
      process.env.NU54_SIM_V2_BRIDGE_URL = originalEnv;
    }
    if (originalWebSocket === undefined) {
      delete (globalThis as {WebSocket?: unknown}).WebSocket;
    } else {
      (globalThis as {WebSocket?: unknown}).WebSocket = originalWebSocket;
    }
    configureSimV2DevBridge({
      enabled: false,
      wsUrl: 'ws://127.0.0.1:8092/v2/sim',
      httpBase: 'http://127.0.0.1:8092',
    });
    jest.useRealTimers();
  });

  describe('ownerGattWsUrl', () => {
    test('derives /v2/owner-gatt from loopback httpBase and wsUrl', () => {
      expect(ownerGattWsUrl({wsUrl: '', httpBase: 'http://127.0.0.1:8092'})).toBe(
        'ws://127.0.0.1:8092/v2/owner-gatt',
      );
      expect(ownerGattWsUrl({wsUrl: 'ws://10.0.2.2:8092/v2/sim', httpBase: ''})).toBe(
        'ws://10.0.2.2:8092/v2/owner-gatt',
      );
      expect(ownerGattWsUrl({wsUrl: '', httpBase: 'https://localhost:8443/custom'})).toBe(
        'wss://localhost:8443/v2/owner-gatt',
      );
      expect(ownerGattWsUrl({wsUrl: 'http://[::1]:8092/v2/sim', httpBase: ''})).toBe(
        'ws://[::1]:8092/v2/owner-gatt',
      );
    });

    test('rejects non-loopback hosts and invalid URLs', () => {
      expect(() =>
        ownerGattWsUrl({wsUrl: '', httpBase: 'https://evil.example.com'}),
      ).toThrow('SIM_V2_INVALID_HOST');
      expect(() =>
        ownerGattWsUrl({wsUrl: 'ws://192.168.1.50:8092/v2/sim', httpBase: ''}),
      ).toThrow('SIM_V2_INVALID_HOST');
      expect(() =>
        ownerGattWsUrl({wsUrl: 'ws://127.0.0.1.evil.com:8092/v2/sim', httpBase: ''}),
      ).toThrow('SIM_V2_INVALID_HOST');
      expect(() =>
        ownerGattWsUrl({wsUrl: 'ws://127.0.0.1:8092/v2/sim', httpBase: 'https://evil.example.com'}),
      ).toThrow('SIM_V2_INVALID_HOST');
      expect(() =>
        ownerGattWsUrl({wsUrl: 'http://user:pass@127.0.0.1:8092', httpBase: ''}),
      ).toThrow('SIM_V2_INVALID_HOST');
      expect(() =>
        ownerGattWsUrl({wsUrl: 'ftp://127.0.0.1:8092', httpBase: ''}),
      ).toThrow('SIM_V2_INVALID_HOST');
      expect(() => ownerGattWsUrl({wsUrl: '', httpBase: ''})).toThrow('SIM_V2_INVALID_HOST');
    });
  });

  describe('resolveOwnerBle', () => {
    test('returns original ble for real BLE handles even when sim bridge is enabled', () => {
      (globalThis as {__DEV__?: boolean}).__DEV__ = true;
      configureSimV2DevBridge({enabled: true, httpBase: 'http://127.0.0.1:8092'});
      const fallback = makeFallbackBle();

      expect(resolveOwnerBle(fallback, 'AA:BB:CC:DD:EE:FF')).toBe(fallback);
    });

    test('returns original ble for SIM_V2_DEVICE_HANDLE when simV2DevConfig.enabled is false', () => {
      (globalThis as {__DEV__?: boolean}).__DEV__ = true;
      delete process.env.NU54_SIM_V2_BRIDGE_URL;
      configureSimV2DevBridge({enabled: false});
      const fallback = makeFallbackBle();

      expect(resolveOwnerBle(fallback, SIM_V2_DEVICE_HANDLE)).toBe(fallback);
    });

    test('returns original ble for SIM_V2_DEVICE_HANDLE when __DEV__ is false', () => {
      (globalThis as {__DEV__?: boolean}).__DEV__ = true;
      configureSimV2DevBridge({enabled: true, httpBase: 'http://127.0.0.1:8092'});
      process.env.NU54_SIM_V2_BRIDGE_URL = 'http://127.0.0.1:8092';
      (globalThis as {__DEV__?: boolean}).__DEV__ = false;
      const fallback = makeFallbackBle();

      expect(resolveOwnerBle(fallback, SIM_V2_DEVICE_HANDLE)).toBe(fallback);
    });

    test('returns virtual adapter for SIM_V2_DEVICE_HANDLE when __DEV__ and simV2DevConfig.enabled are true', () => {
      (globalThis as {__DEV__?: boolean}).__DEV__ = true;
      configureSimV2DevBridge({
        enabled: true,
        wsUrl: 'ws://127.0.0.1:8092/v2/sim',
        httpBase: 'http://127.0.0.1:8092',
      });
      const fallback = makeFallbackBle();

      const resolved = resolveOwnerBle(fallback, SIM_V2_DEVICE_HANDLE);
      expect(resolved).not.toBe(fallback);
    });
  });

  describe('createSimV2OwnerBle', () => {
    test('connectOwner opens WS with binaryType arraybuffer and returns MTU 247', async () => {
      (globalThis as {__DEV__?: boolean}).__DEV__ = true;
      const fallback = makeFallbackBle();
      let socket: MockGattWebSocket | undefined;
      const ble = createSimV2OwnerBle(fallback, {
        wsUrl: 'ws://127.0.0.1:8092/v2/owner-gatt',
        wsFactory: url => {
          socket = new MockGattWebSocket(url);
          return socket;
        },
      });

      const mtuPromise = ble.connectOwner(SIM_V2_DEVICE_HANDLE, 'svc', 'rx', 'tx');
      expect(socket).toBeDefined();
      expect(socket!.url).toBe('ws://127.0.0.1:8092/v2/owner-gatt');
      expect(socket!.binaryType).toBe('arraybuffer');

      socket!.triggerOpen();
      await expect(mtuPromise).resolves.toBe(247);
      expect(fallback.connectOwner).not.toHaveBeenCalled();

      await ble.disconnect();
    });

    test('writeFragment sends exact ArrayBuffer bytes and rejects when closed', async () => {
      (globalThis as {__DEV__?: boolean}).__DEV__ = true;
      const fallback = makeFallbackBle();
      let socket!: MockGattWebSocket;
      const ble = createSimV2OwnerBle(fallback, {
        wsUrl: 'ws://127.0.0.1:8092/v2/owner-gatt',
        wsFactory: url => {
          socket = new MockGattWebSocket(url);
          return socket;
        },
      });

      await expect(ble.writeFragment(toBase64(Uint8Array.of(1, 2, 3)))).rejects.toThrow(
        'SIM_V2_NOT_CONNECTED',
      );

      const connectPromise = ble.connectOwner(SIM_V2_DEVICE_HANDLE, 'svc', 'rx', 'tx');
      socket.triggerOpen();
      await connectPromise;

      const payload = Uint8Array.of(0x01, 0x16, 0x03, 0x01, 0xff, 0x80);
      await ble.writeFragment(toBase64(payload));

      expect(socket.sent).toHaveLength(1);
      expect(socket.sent[0]).toBeInstanceOf(ArrayBuffer);
      expect(new Uint8Array(socket.sent[0]!)).toEqual(payload);

      await ble.disconnect();
      await expect(ble.writeFragment(toBase64(payload))).rejects.toThrow('SIM_V2_NOT_CONNECTED');
    });

    test('onFragment emits exact Base64 for ArrayBuffer and Uint8Array and ignores text/empty frames', async () => {
      (globalThis as {__DEV__?: boolean}).__DEV__ = true;
      const fallback = makeFallbackBle();
      let socket!: MockGattWebSocket;
      const ble = createSimV2OwnerBle(fallback, {
        wsUrl: 'ws://127.0.0.1:8092/v2/owner-gatt',
        wsFactory: url => {
          socket = new MockGattWebSocket(url);
          return socket;
        },
      });

      const received: string[] = [];
      const sub = ble.onFragment(b64 => {
        received.push(b64);
      });

      const connectPromise = ble.connectOwner(SIM_V2_DEVICE_HANDLE, 'svc', 'rx', 'tx');
      socket.triggerOpen();
      await connectPromise;

      const first = Uint8Array.of(10, 20, 30, 40);
      const backing = Uint8Array.of(99, 99, 50, 60, 70, 99);
      const secondView = backing.subarray(2, 5);

      socket.triggerMessage(first.buffer);
      socket.triggerMessage(secondView);
      socket.triggerMessage('non-binary-text-frame');
      socket.triggerMessage(new ArrayBuffer(0));
      socket.triggerMessage(new Uint8Array(0));

      expect(received).toEqual([toBase64(first), toBase64(Uint8Array.of(50, 60, 70))]);

      sub.remove();
      socket.triggerMessage(first.buffer);
      expect(received).toHaveLength(2);

      await ble.disconnect();
    });

    test('disconnect() and remote onclose fire onDisconnect exactly once (idempotent)', async () => {
      (globalThis as {__DEV__?: boolean}).__DEV__ = true;
      const fallback = makeFallbackBle();
      let socket!: MockGattWebSocket;
      const ble = createSimV2OwnerBle(fallback, {
        wsUrl: 'ws://127.0.0.1:8092/v2/owner-gatt',
        wsFactory: url => {
          socket = new MockGattWebSocket(url);
          return socket;
        },
      });

      let disconnectCount = 0;
      ble.onDisconnect(() => {
        disconnectCount += 1;
      });

      // Local disconnect() -> fires once even if disconnect() called again or socket closes later
      let connectPromise = ble.connectOwner(SIM_V2_DEVICE_HANDLE, 'svc', 'rx', 'tx');
      socket.triggerOpen();
      await connectPromise;

      await ble.disconnect();
      await ble.disconnect();
      socket.triggerClose();
      expect(disconnectCount).toBe(1);
      expect(socket.closeCount).toBe(1);
      expect(socket.onopen).toBeNull();
      expect(socket.onmessage).toBeNull();
      expect(socket.onerror).toBeNull();
      expect(socket.onclose).toBeNull();

      // Remote onclose -> fires once even if disconnect() called afterwards
      connectPromise = ble.connectOwner(SIM_V2_DEVICE_HANDLE, 'svc', 'rx', 'tx');
      socket.triggerOpen();
      await connectPromise;

      socket.triggerClose();
      await ble.disconnect();
      expect(disconnectCount).toBe(2);
    });

    test('connection timeout rejects cleanly with SIM_V2_CONNECT_FAILED and closes WS', async () => {
      jest.useFakeTimers();
      (globalThis as {__DEV__?: boolean}).__DEV__ = true;
      const fallback = makeFallbackBle();
      let socket!: MockGattWebSocket;
      const ble = createSimV2OwnerBle(fallback, {
        wsUrl: 'ws://127.0.0.1:8092/v2/owner-gatt',
        connectTimeoutMs: 250,
        wsFactory: url => {
          socket = new MockGattWebSocket(url);
          return socket;
        },
      });

      let disconnected = 0;
      ble.onDisconnect(() => {
        disconnected += 1;
      });

      const connectPromise = ble.connectOwner(SIM_V2_DEVICE_HANDLE, 'svc', 'rx', 'tx');
      jest.advanceTimersByTime(250);

      await expect(connectPromise).rejects.toThrow('SIM_V2_CONNECT_FAILED');
      expect(socket.closeCount).toBe(1);
      expect(disconnected).toBe(0);
    });

    test('forwards non-owner NativeBLE methods cleanly to fallbackBle', async () => {
      (globalThis as {__DEV__?: boolean}).__DEV__ = true;
      const fallback = makeFallbackBle();
      const ble = createSimV2OwnerBle(fallback, {
        wsUrl: 'ws://127.0.0.1:8092/v2/owner-gatt',
      });

      const scanCb = jest.fn();
      const bondLostCb = jest.fn();

      await ble.scan('svc', 5);
      await ble.stopScan();
      await ble.scanOwner('owner-svc', 3);
      await expect(ble.bond('AA:BB', '123456')).resolves.toBe(true);
      await expect(ble.isBonded('AA:BB')).resolves.toBe(true);
      await expect(ble.removeBond('AA:BB')).resolves.toBe(true);
      await expect(ble.connect('AA:BB', 'svc', 'rx', 'tx')).resolves.toBe(247);
      await expect(ble.randomBytes(16)).resolves.toBe('AAAA');
      await expect(ble.loadDevices()).resolves.toBe('[]');
      await ble.saveDevices('[{"id":1}]');
      ble.onScan(scanCb);
      ble.onBondLost(bondLostCb);

      expect(fallback.scan).toHaveBeenCalledWith('svc', 5);
      expect(fallback.stopScan).toHaveBeenCalled();
      expect(fallback.scanOwner).toHaveBeenCalledWith('owner-svc', 3);
      expect(fallback.bond).toHaveBeenCalledWith('AA:BB', '123456');
      expect(fallback.isBonded).toHaveBeenCalledWith('AA:BB');
      expect(fallback.removeBond).toHaveBeenCalledWith('AA:BB');
      expect(fallback.connect).toHaveBeenCalledWith('AA:BB', 'svc', 'rx', 'tx');
      expect(fallback.randomBytes).toHaveBeenCalledWith(16);
      expect(fallback.loadDevices).toHaveBeenCalled();
      expect(fallback.saveDevices).toHaveBeenCalledWith('[{"id":1}]');
      expect(fallback.onScan).toHaveBeenCalledWith(scanCb);
      expect(fallback.onBondLost).toHaveBeenCalledWith(bondLostCb);
    });
  });

  describe('OwnerSession integration', () => {
    test('OwnerSession routes sim-v2-bridge through virtual WS transport in __DEV__ and releases cleanly', async () => {
      (globalThis as {__DEV__?: boolean}).__DEV__ = true;
      configureSimV2DevBridge({
        enabled: true,
        wsUrl: 'ws://127.0.0.1:8092/v2/sim',
        httpBase: 'http://127.0.0.1:8092',
      });

      const sockets: MockGattWebSocket[] = [];
      (globalThis as {WebSocket?: unknown}).WebSocket = class extends MockGattWebSocket {
        constructor(url: string) {
          super(url);
          sockets.push(this);
          queueMicrotask(() => this.triggerOpen());
        }
      };

      const fallback = makeFallbackBle();
      const epoch = new Uint8Array(16).fill(5);
      const boardSPKI = 'ab'.repeat(32);
      const tlsOutbound = Uint8Array.of(0x16, 0x03, 0x01, 0x00, 0x05);
      const tlsReply = Uint8Array.of(0x16, 0x03, 0x03, 0x00, 0x02);
      const fedChunks: Uint8Array[] = [];

      const native = {
        onTls: () => ({remove: () => {}}),
        startTls: jest.fn(async () => JSON.stringify({out: toBase64(tlsOutbound)})),
        feedTls: jest.fn(async (b64: string) => {
          fedChunks.push(fromBase64(b64));
          return JSON.stringify({
            out: '',
            epoch: toBase64(epoch),
            peer: boardSPKI,
          });
        }),
        stopTls: jest.fn(async () => {}),
      } as unknown as NativeOwnerWallet;

      const session = new OwnerSession(fallback, native, {
        version: 2,
        device: 'd1'.repeat(32),
        boardSPKI,
        ca: 'MA==',
        certificateChain: ['MA=='],
      });

      const connectPromise = session.connect(SIM_V2_DEVICE_HANDLE);
      await new Promise(resolve => setTimeout(resolve, 20));

      expect(fallback.connectOwner).not.toHaveBeenCalled();
      expect(sockets).toHaveLength(1);
      expect(sockets[0]!.url).toBe('ws://127.0.0.1:8092/v2/owner-gatt');
      // First BLE write from OwnerSession prepends route byte 0x01
      expect(sockets[0]!.sent).toHaveLength(1);
      expect(new Uint8Array(sockets[0]!.sent[0]!)).toEqual(concat(Uint8Array.of(1), tlsOutbound));

      sockets[0]!.triggerMessage(tlsReply.buffer);
      await connectPromise;

      expect(fedChunks).toEqual([tlsReply]);

      session.close();
      expect(sockets[0]!.closeCount).toBe(1);
      expect(native.stopTls).toHaveBeenCalled();
    });

    test('OwnerSession falls back to real BLE even for sim-v2-bridge when __DEV__ is false', async () => {
      (globalThis as {__DEV__?: boolean}).__DEV__ = true;
      configureSimV2DevBridge({
        enabled: true,
        wsUrl: 'ws://127.0.0.1:8092/v2/sim',
        httpBase: 'http://127.0.0.1:8092',
      });
      (globalThis as {__DEV__?: boolean}).__DEV__ = false;

      const wsCtorSpy = jest.fn();
      (globalThis as {WebSocket?: unknown}).WebSocket = wsCtorSpy;

      const fallback = makeFallbackBle();
      fallback.connectOwner.mockRejectedValueOnce(new Error('REAL_BLE_CALLED'));
      const native = {
        onTls: () => ({remove: () => {}}),
        stopTls: jest.fn(async () => {}),
      } as unknown as NativeOwnerWallet;

      const session = new OwnerSession(fallback, native, {
        version: 2,
        device: 'd1'.repeat(32),
        boardSPKI: 'ab'.repeat(32),
        ca: 'MA==',
        certificateChain: ['MA=='],
      });

      await expect(session.connect(SIM_V2_DEVICE_HANDLE)).rejects.toThrow('REAL_BLE_CALLED');
      expect(fallback.connectOwner).toHaveBeenCalledTimes(1);
      expect(wsCtorSpy).not.toHaveBeenCalled();
      session.close();
    });
  });
});
