package com.nu54kiosk.ble

import android.annotation.SuppressLint
import android.bluetooth.BluetoothDevice
import android.bluetooth.BluetoothGatt
import android.bluetooth.BluetoothGattCallback
import android.bluetooth.BluetoothGattCharacteristic
import android.bluetooth.BluetoothGattDescriptor
import android.bluetooth.BluetoothManager
import android.bluetooth.BluetoothProfile
import android.bluetooth.le.ScanCallback
import android.bluetooth.le.ScanResult
import android.bluetooth.le.ScanSettings
import android.content.Context
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.ParcelUuid
import android.util.Base64
import com.facebook.react.bridge.Arguments
import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import java.util.ArrayDeque
import java.util.UUID
import java.util.concurrent.atomic.AtomicBoolean

/**
 * BLE central for the kiosk (payment-protocol.md 3): scan for the payment service, connect
 * without pairing (N27), negotiate the ATT MTU, subscribe to TX and write RX fragments.
 *
 * This module moves raw fragments only; envelope, reassembly and CBOR are in TypeScript
 * (src/ble/framing.ts). Android allows one GATT operation at a time, so writes are queued.
 * Runtime permissions (BLUETOOTH_SCAN, BLUETOOTH_CONNECT) are requested by the app before use.
 */
@SuppressLint("MissingPermission")
class NusBleModule(private val context: ReactApplicationContext) : NativeNusBleSpec(context) {
  private val main = Handler(Looper.getMainLooper())
  private val manager get() = context.getSystemService(Context.BLUETOOTH_SERVICE) as BluetoothManager
  private val bleLock = Any()

  // All mutable BLE scan, GATT connection, and write queue state is guarded by bleLock.
  private var activeScan: SinglePromise? = null
  private var activeGatt: BluetoothGatt? = null
  private var rxChar: BluetoothGattCharacteristic? = null
  private var mtu = 23
  private var connecting: SinglePromise? = null
  private var ids: Triple<UUID, UUID, UUID>? = null
  private val pendingWriteQueue = ArrayDeque<Pair<ByteArray, SinglePromise>>()
  private var pendingWritePromise: SinglePromise? = null

  /**
   * Thread-safe single-settlement wrapper for React Native Promise instances.
   * Ensures attached cleanup (such as removing timeout runnables and stopping scans) runs
   * at most once and strictly before resolving/rejecting the underlying Promise.
   */
  private class SinglePromise(private val promise: Promise) {
    private val settled = AtomicBoolean(false)
    private var cleanup: (() -> Unit)? = null

    fun attachCleanup(action: () -> Unit) {
      var runImmediately = false
      synchronized(this) {
        if (settled.get()) {
          runImmediately = true
        } else {
          cleanup = action
        }
      }
      if (runImmediately) {
        action()
      }
    }

    fun resolve(value: Any?) {
      if (!settled.compareAndSet(false, true)) return
      runCleanup()
      promise.resolve(value)
    }

    fun reject(code: String, message: String?) {
      if (!settled.compareAndSet(false, true)) return
      runCleanup()
      promise.reject(code, message)
    }

    private fun runCleanup() {
      val action = synchronized(this) {
        cleanup.also { cleanup = null }
      }
      action?.invoke()
    }
  }

  private data class CloseSnapshot(
    val gatt: BluetoothGatt?,
    val writing: SinglePromise?,
    val queued: List<SinglePromise>,
    val connecting: SinglePromise?,
  )

  override fun scan(service: String, timeoutMs: Double, promise: Promise) {
    val wanted = try {
      ParcelUuid(UUID.fromString(service))
    } catch (e: IllegalArgumentException) {
      promise.reject("BAD_SERVICE", e.message)
      return
    }
    val scanner = manager.adapter?.bluetoothLeScanner
    if (scanner == null || manager.adapter?.isEnabled != true) {
      promise.reject("BLE_OFF", "Bluetooth is off or unavailable")
      return
    }

    val single = SinglePromise(promise)
    var best: ScanResult? = null
    lateinit var timeoutRunnable: Runnable

    val callback = object : ScanCallback() {
      override fun onScanResult(type: Int, r: ScanResult) {
        // Match on the advertised service, or on the name when the UUID went to the scan
        // response a peripheral (for example macOS) did not fit into the advertisement.
        val uuids = r.scanRecord?.serviceUuids ?: emptyList()
        val name = r.scanRecord?.deviceName ?: ""
        if (wanted in uuids || name.startsWith("NU54")) {
          synchronized(bleLock) {
            if (activeScan === single && (best == null || r.rssi > best!!.rssi)) {
              best = r
            }
          }
        }
      }

      override fun onScanFailed(code: Int) {
        single.reject("SCAN_FAILED", "scan failed ($code)")
      }
    }

    timeoutRunnable = Runnable {
      val r = synchronized(bleLock) { best }
      if (r == null) {
        single.reject("NOT_FOUND", "no device in payment mode nearby")
      } else {
        single.resolve(Arguments.createMap().apply {
          putString("address", r.device.address)
          putString("name", r.scanRecord?.deviceName ?: r.device.name ?: "")
          putInt("rssi", r.rssi)
        })
      }
    }

    single.attachCleanup {
      main.removeCallbacks(timeoutRunnable)
      synchronized(bleLock) {
        if (activeScan === single) {
          activeScan = null
        }
      }
      try {
        scanner.stopScan(callback)
      } catch (_: Throwable) {
        // Scanner may already be stopped if Bluetooth was disabled mid-scan.
      }
    }

    val previousScan = synchronized(bleLock) {
      activeScan.also { activeScan = single }
    }
    previousScan?.reject("SCAN_CANCELLED", "replaced by new scan")

    val settings = ScanSettings.Builder().setScanMode(ScanSettings.SCAN_MODE_LOW_LATENCY).build()
    val delayMs = timeoutMs.toLong().coerceAtLeast(0L)
    main.postDelayed(timeoutRunnable, delayMs)
    try {
      scanner.startScan(null, settings, callback)
    } catch (e: Throwable) {
      single.reject("SCAN_FAILED", e.message ?: "could not start scan")
    }
  }

  override fun connect(address: String, service: String, rx: String, tx: String, promise: Promise) {
    val device: BluetoothDevice = try {
      manager.adapter.getRemoteDevice(address)
    } catch (e: IllegalArgumentException) {
      promise.reject("BAD_ADDRESS", e.message)
      return
    }
    val parsedIds = try {
      Triple(UUID.fromString(service), UUID.fromString(rx), UUID.fromString(tx))
    } catch (e: IllegalArgumentException) {
      promise.reject("BAD_UUID", e.message)
      return
    }

    closeConnection()

    val single = SinglePromise(promise)
    var connectFailedError: String? = null
    synchronized(bleLock) {
      connecting = single
      ids = parsedIds
      mtu = 23
      try {
        val created = device.connectGatt(context, false, callback, BluetoothDevice.TRANSPORT_LE)
        if (created == null) {
          connectFailedError = "connectGatt returned null"
        } else {
          activeGatt = created
        }
      } catch (e: Throwable) {
        connectFailedError = e.message ?: "connectGatt failed"
      }
    }
    if (connectFailedError != null) {
      failConnect(null, connectFailedError!!)
    }
  }

  override fun writeFragment(base64: String, promise: Promise) {
    val data = try {
      Base64.decode(base64, Base64.NO_WRAP)
    } catch (e: IllegalArgumentException) {
      promise.reject("BAD_DATA", e.message)
      return
    }
    val single = SinglePromise(promise)
    val connected = synchronized(bleLock) {
      if (activeGatt == null || rxChar == null) {
        false
      } else {
        pendingWriteQueue.add(data to single)
        true
      }
    }
    if (!connected) {
      single.reject("NOT_CONNECTED", "no device connected")
      return
    }
    pump()
  }

  override fun disconnect(promise: Promise) {
    closeConnection()
    promise.resolve(null)
  }

  /** Starts the next queued write when none is in flight. */
  private fun pump() {
    while (true) {
      var nextData: ByteArray? = null
      var nextPromise: SinglePromise? = null
      var g: BluetoothGatt? = null
      var c: BluetoothGattCharacteristic? = null

      synchronized(bleLock) {
        if (pendingWritePromise != null || pendingWriteQueue.isEmpty()) return
        val item = pendingWriteQueue.poll()!!
        nextData = item.first
        nextPromise = item.second
        g = activeGatt
        c = rxChar
        if (g != null && c != null) {
          pendingWritePromise = nextPromise
        }
      }

      val data = nextData!!
      val writePromise = nextPromise!!
      val currentGatt = g
      val currentChar = c
      if (currentGatt == null || currentChar == null) {
        writePromise.reject("NOT_CONNECTED", "no device connected")
        continue
      }

      val started = try {
        if (Build.VERSION.SDK_INT >= 33) {
          currentGatt.writeCharacteristic(
            currentChar,
            data,
            BluetoothGattCharacteristic.WRITE_TYPE_DEFAULT,
          ) == BluetoothGatt.GATT_SUCCESS
        } else {
          @Suppress("DEPRECATION")
          currentChar.writeType = BluetoothGattCharacteristic.WRITE_TYPE_DEFAULT
          @Suppress("DEPRECATION")
          currentChar.value = data
          @Suppress("DEPRECATION")
          currentGatt.writeCharacteristic(currentChar)
        }
      } catch (_: Throwable) {
        false
      }

      if (started) {
        return
      }

      synchronized(bleLock) {
        if (pendingWritePromise === writePromise) {
          pendingWritePromise = null
        }
      }
      writePromise.reject("WRITE_FAILED", "could not start the write")
    }
  }

  private fun detachConnectionLocked(): CloseSnapshot {
    val g = activeGatt
    activeGatt = null
    rxChar = null
    ids = null
    mtu = 23
    val w = pendingWritePromise
    pendingWritePromise = null
    val q = ArrayList<SinglePromise>(pendingWriteQueue.size)
    while (pendingWriteQueue.isNotEmpty()) {
      q.add(pendingWriteQueue.poll()!!.second)
    }
    val c = connecting
    connecting = null
    return CloseSnapshot(g, w, q, c)
  }

  private fun closeConnection() {
    val snapshot = synchronized(bleLock) { detachConnectionLocked() }
    settleAndClose(snapshot)
  }

  private fun failConnect(expectedGatt: BluetoothGatt?, reason: String) {
    val snapshot = synchronized(bleLock) {
      if (expectedGatt != null && activeGatt !== expectedGatt) {
        return
      }
      detachConnectionLocked()
    }
    settleAndClose(snapshot, connectErrorReason = reason)
  }

  private fun settleAndClose(snapshot: CloseSnapshot, connectErrorReason: String? = null) {
    snapshot.writing?.reject("DISCONNECTED", "link closed")
    for (q in snapshot.queued) {
      q.reject("DISCONNECTED", "link closed")
    }
    if (connectErrorReason != null) {
      snapshot.connecting?.reject("CONNECT_FAILED", connectErrorReason)
    } else {
      snapshot.connecting?.reject("DISCONNECTED", "link closed")
    }
    closeGattSafely(snapshot.gatt)
  }

  private fun closeGattSafely(g: BluetoothGatt?) {
    if (g == null) return
    try {
      g.disconnect()
    } catch (_: Throwable) {
      // Ignore disconnect errors on already-torn-down GATT handles.
    }
    try {
      g.close()
    } catch (_: Throwable) {
      // Ignore close errors on already-closed GATT handles.
    }
  }

  private val callback = object : BluetoothGattCallback() {
    override fun onConnectionStateChange(g: BluetoothGatt, status: Int, state: Int) {
      var isCurrent = false
      var isConnecting = false
      var disconnectSnapshot: CloseSnapshot? = null
      val failedOrDisconnected =
        state == BluetoothProfile.STATE_DISCONNECTED || status != BluetoothGatt.GATT_SUCCESS

      synchronized(bleLock) {
        if (g !== activeGatt) {
          isCurrent = false
        } else {
          isCurrent = true
          isConnecting = connecting != null
          if (failedOrDisconnected && !isConnecting) {
            disconnectSnapshot = detachConnectionLocked()
          }
        }
      }

      if (!isCurrent) {
        if (state == BluetoothProfile.STATE_CONNECTED) {
          closeGattSafely(g)
        }
        return
      }

      if (state == BluetoothProfile.STATE_CONNECTED && status == BluetoothGatt.GATT_SUCCESS) {
        val requested = try {
          g.requestMtu(247) // the largest the protocol uses (payment-protocol.md 4)
        } catch (_: Throwable) {
          false
        }
        if (!requested) {
          failConnect(g, "MTU request did not start")
        }
      } else if (failedOrDisconnected) {
        if (isConnecting) {
          failConnect(g, "disconnected while connecting (status $status)")
        } else {
          disconnectSnapshot?.let { settleAndClose(it) }
          emitOnDisconnect("status $status")
        }
      }
    }

    override fun onMtuChanged(g: BluetoothGatt, value: Int, status: Int) {
      synchronized(bleLock) {
        if (g !== activeGatt) return
        mtu = if (status == BluetoothGatt.GATT_SUCCESS) value else 23
      }
      val started = try {
        g.discoverServices()
      } catch (_: Throwable) {
        false
      }
      if (!started) failConnect(g, "service discovery did not start")
    }

    override fun onServicesDiscovered(g: BluetoothGatt, status: Int) {
      if (status != BluetoothGatt.GATT_SUCCESS) {
        failConnect(g, "service discovery failed ($status)")
        return
      }
      val idTuple = synchronized(bleLock) {
        if (g !== activeGatt) return
        ids
      } ?: return failConnect(g, "no ids")

      val (s, r, t) = idTuple
      val service = g.getService(s) ?: return failConnect(g, "payment service not found")
      val rxFound = service.getCharacteristic(r) ?: return failConnect(g, "RX characteristic not found")
      val txFound = service.getCharacteristic(t) ?: return failConnect(g, "TX characteristic not found")

      synchronized(bleLock) {
        if (g !== activeGatt) return
        rxChar = rxFound
      }

      g.setCharacteristicNotification(txFound, true)
      val cccd = txFound.getDescriptor(CCCD) ?: return failConnect(g, "TX has no notification descriptor")
      val ok = try {
        if (Build.VERSION.SDK_INT >= 33) {
          g.writeDescriptor(cccd, BluetoothGattDescriptor.ENABLE_NOTIFICATION_VALUE) == BluetoothGatt.GATT_SUCCESS
        } else {
          @Suppress("DEPRECATION")
          cccd.value = BluetoothGattDescriptor.ENABLE_NOTIFICATION_VALUE
          @Suppress("DEPRECATION")
          g.writeDescriptor(cccd)
        }
      } catch (_: Throwable) {
        false
      }
      if (!ok) failConnect(g, "could not subscribe to TX")
    }

    override fun onDescriptorWrite(g: BluetoothGatt, d: BluetoothGattDescriptor, status: Int) {
      if (status != BluetoothGatt.GATT_SUCCESS) return failConnect(g, "TX subscription refused ($status)")
      val (p, negotiatedMtu) = synchronized(bleLock) {
        if (g !== activeGatt) return
        connecting.also { connecting = null } to mtu
      }
      p?.resolve(negotiatedMtu)
    }

    override fun onCharacteristicWrite(g: BluetoothGatt, c: BluetoothGattCharacteristic, status: Int) {
      val p = synchronized(bleLock) {
        if (g !== activeGatt) return
        pendingWritePromise.also { pendingWritePromise = null }
      }
      if (status == BluetoothGatt.GATT_SUCCESS) p?.resolve(null) else p?.reject("WRITE_FAILED", "status $status")
      pump()
    }

    override fun onCharacteristicChanged(g: BluetoothGatt, c: BluetoothGattCharacteristic, value: ByteArray) {
      val isCurrent = synchronized(bleLock) { g === activeGatt }
      if (isCurrent) emitOnFragment(Base64.encodeToString(value, Base64.NO_WRAP))
    }

    @Deprecated("Called before API 33")
    override fun onCharacteristicChanged(g: BluetoothGatt, c: BluetoothGattCharacteristic) {
      @Suppress("DEPRECATION")
      if (Build.VERSION.SDK_INT < 33) {
        val isCurrent = synchronized(bleLock) { g === activeGatt }
        if (isCurrent) emitOnFragment(Base64.encodeToString(c.value, Base64.NO_WRAP))
      }
    }
  }

  override fun invalidate() {
    val scanToCancel = synchronized(bleLock) {
      activeScan.also { activeScan = null }
    }
    scanToCancel?.reject("DISCONNECTED", "module invalidated")
    closeConnection()
    super.invalidate()
  }

  companion object {
    private val CCCD: UUID = UUID.fromString("00002902-0000-1000-8000-00805f9b34fb")
  }
}
