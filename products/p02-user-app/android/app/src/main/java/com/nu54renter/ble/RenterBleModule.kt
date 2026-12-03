package com.nu54renter.ble

import android.annotation.SuppressLint
import android.bluetooth.BluetoothDevice
import android.bluetooth.BluetoothGatt
import android.bluetooth.BluetoothGattCallback
import android.bluetooth.BluetoothGattCharacteristic
import android.bluetooth.BluetoothGattDescriptor
import android.bluetooth.BluetoothManager
import android.bluetooth.BluetoothProfile
import android.bluetooth.le.ScanCallback
import android.bluetooth.le.ScanFilter
import android.bluetooth.le.ScanResult
import android.bluetooth.le.ScanSettings
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.os.ParcelUuid
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import android.util.Log
import androidx.core.content.ContextCompat
import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import org.json.JSONArray
import org.json.JSONObject
import java.security.KeyStore
import java.security.SecureRandom
import java.util.ArrayDeque
import java.util.UUID
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * The renter app's link to the device (P02 design 1): a scan for devices in pairing mode, LE Secure
 * Connections bonding (Just Works for a device without a key, Passkey Entry after setup), and a
 * GATT connection to bonded devices only (P02-FR-02). The device sends confirm.show and the
 * forwarded payment.outcome over TX notifications; envelope, reassembly and CBOR are in
 * TypeScript. The passkey is used for one bonding and not kept.
 */
@SuppressLint("MissingPermission")
class RenterBleModule(private val context: ReactApplicationContext) : NativeRenterBleSpec(context) {
  private val manager get() = context.getSystemService(Context.BLUETOOTH_SERVICE) as BluetoothManager

  private var gatt: BluetoothGatt? = null
  private var address: String? = null
  private var rx: BluetoothGattCharacteristic? = null
  private var mtu = 23
  private var connecting: Promise? = null
  private var ids: Triple<UUID, UUID, UUID>? = null
  private val writes = ArrayDeque<Pair<ByteArray, Promise>>()
  private var writing: Promise? = null

  // ------------------------------------------------------------------ bonding

  private var bonding: Pair<String, Promise>? = null
  private var passkey: String? = null

  private val pairing = object : BroadcastReceiver() {
    override fun onReceive(c: Context, intent: Intent) {
      val device = deviceOf(intent) ?: return
      when (intent.action) {
        BluetoothDevice.ACTION_PAIRING_REQUEST -> {
          val (target, activePasskey) = synchronized(this@RenterBleModule) {
            bonding?.first to passkey
          }
          if (target == null || !device.address.equals(target, ignoreCase = true)) return
          val variant = intent.getIntExtra(BluetoothDevice.EXTRA_PAIRING_VARIANT, BluetoothDevice.ERROR)
          if (variant != BluetoothDevice.PAIRING_VARIANT_PIN) {
            Log.w(TAG, "Rejected unexpected BLE pairing variant=$variant for ${redactAddress(device.address)}")
            if (isOrderedBroadcast) {
              try {
                abortBroadcast()
              } catch (err: RuntimeException) {
                Log.w(TAG, "abortBroadcast failed for ${redactAddress(device.address)}", err)
              }
            }
            rejectBond("PAIRING_VARIANT_REJECTED", "Unexpected Bluetooth pairing variant ($variant)")
            return
          }
          // Passkey Entry: answer with the passkey the app holds. Without one (or if the stack
          // refuses) the system dialog stays up and the renter confirms or types the code.
          activePasskey?.takeIf { it.isNotEmpty() }?.let { device.setPin(it.toByteArray()) }
        }
        BluetoothDevice.ACTION_BOND_STATE_CHANGED -> {
          val state = intent.getIntExtra(BluetoothDevice.EXTRA_BOND_STATE, BluetoothDevice.ERROR)
          val prev = intent.getIntExtra(BluetoothDevice.EXTRA_PREVIOUS_BOND_STATE, BluetoothDevice.ERROR)
          val (target, connectedAddress) = synchronized(this@RenterBleModule) {
            bonding?.first to address
          }
          if (target != null && device.address.equals(target, ignoreCase = true)) {
            if (state == BluetoothDevice.BOND_BONDED) {
              finishBond(true)
              return
            } else if (state == BluetoothDevice.BOND_NONE && prev == BluetoothDevice.BOND_BONDING) {
              finishBond(false)
              return
            }
          }
          if (state == BluetoothDevice.BOND_NONE &&
              prev == BluetoothDevice.BOND_BONDED &&
              connectedAddress != null &&
              device.address.equals(connectedAddress, ignoreCase = true)) {
            emitOnBondLost(device.address)
          }
        }
      }
    }
  }

  private fun deviceOf(intent: Intent): BluetoothDevice? =
    if (Build.VERSION.SDK_INT >= 33) intent.getParcelableExtra(BluetoothDevice.EXTRA_DEVICE, BluetoothDevice::class.java)
    else @Suppress("DEPRECATION") intent.getParcelableExtra(BluetoothDevice.EXTRA_DEVICE)

  init {
    val filter = IntentFilter().apply {
      addAction(BluetoothDevice.ACTION_PAIRING_REQUEST)
      addAction(BluetoothDevice.ACTION_BOND_STATE_CHANGED)
      priority = IntentFilter.SYSTEM_HIGH_PRIORITY - 1
    }
    ContextCompat.registerReceiver(context, pairing, filter, ContextCompat.RECEIVER_EXPORTED)
  }

  private fun finishBond(ok: Boolean) {
    val p = synchronized(this) { bonding.also { bonding = null; passkey = null } }
    p?.second?.resolve(ok)
  }

  private fun rejectBond(code: String, message: String) {
    val p = synchronized(this) { bonding.also { bonding = null; passkey = null } }
    p?.second?.reject(code, message)
  }

  private fun redactAddress(raw: String): String {
    val clean = raw.trim()
    return if (clean.length <= 5) "***" else "***:${clean.takeLast(5)}"
  }

  override fun bond(address: String, passkey: String, promise: Promise) {
    val device = try {
      manager.adapter.getRemoteDevice(address)
    } catch (e: IllegalArgumentException) {
      return promise.reject("BAD_ADDRESS", e.message)
    }
    if (device.bondState == BluetoothDevice.BOND_BONDED) return promise.resolve(true)
    synchronized(this) {
      bonding?.second?.reject("REPLACED", "another bonding started")
      bonding = address to promise
      this.passkey = passkey
    }
    if (!device.createBond()) finishBond(false)
  }

  override fun removeBond(address: String, promise: Promise) {
    val device = try {
      manager.adapter.getRemoteDevice(address)
    } catch (e: IllegalArgumentException) {
      return promise.reject("BAD_ADDRESS", e.message)
    }
    if (device.bondState == BluetoothDevice.BOND_NONE) {
      heard.remove(address)
      return promise.resolve(true)
    }
    // No public API removes a bond; the hidden one is what the system settings call. When it is
    // not reachable the app sends the renter to the Bluetooth settings instead.
    val ok = try {
      (device.javaClass.getMethod("removeBond").invoke(device) as? Boolean) ?: false
    } catch (err: Throwable) {
      Log.w(TAG, "removeBond reflection unavailable or failed for ${redactAddress(address)}: ${err.javaClass.simpleName}", err)
      false
    } finally {
      heard.remove(address)
      synchronized(this) {
        if (bonding?.first.equals(address, ignoreCase = true)) {
          bonding?.second?.reject("BOND_REMOVED", "Bond removal requested")
          bonding = null
          passkey = null
        }
      }
    }
    promise.resolve(ok)
  }

  override fun isBonded(address: String, promise: Promise) {
    promise.resolve(try {
      manager.adapter.getRemoteDevice(address).bondState == BluetoothDevice.BOND_BONDED
    } catch (e: IllegalArgumentException) {
      false
    })
  }

  // ------------------------------------------------------------------ scan

  private var scanning: Promise? = null
  private var pairingScan = true
  private val main = Handler(Looper.getMainLooper())
  private val stopLater = Runnable { stopScanning() }
  /** When the list scan last heard each address (elapsed realtime, ms): an address heard just now is still on air. */
  private val heard = java.util.concurrent.ConcurrentHashMap<String, Long>()

  private val scanCallback = object : ScanCallback() {
    override fun onScanResult(type: Int, result: ScanResult) {
      val record = result.scanRecord ?: return
      // Pairing mode only: the device sets LE Limited Discoverable there and not in payment mode.
      if (pairingScan && (record.advertiseFlags < 0 || record.advertiseFlags and 0x01 == 0)) return
      heard[result.device.address] = SystemClock.elapsedRealtime()
      val json = JSONObject()
        .put("address", result.device.address)
        .put("name", record.deviceName ?: result.device.name ?: "")
        .put("rssi", result.rssi)
      // The board's state (firmware 4ce7a320): company 0xFFFF, then 'N', '5', flags; Android gives the bytes after the id.
      record.getManufacturerSpecificData(0xFFFF)?.let { data ->
        if (data.size <= 8) json.put("maker", data.joinToString("") { "%02x".format(it) })
      }
      emitOnScan(json.toString())
    }

    override fun onScanFailed(errorCode: Int) {
      val p = synchronized(this@RenterBleModule) { scanning.also { scanning = null } }
      p?.reject("SCAN_FAILED", "scan failed ($errorCode)")
    }
  }

  override fun scan(service: String, seconds: Double, promise: Promise) = scanFor(service, seconds, true, promise)

  override fun scanOwner(service: String, seconds: Double, promise: Promise) = scanFor(service, seconds, false, promise)

  private fun scanFor(service: String, seconds: Double, pairingOnly: Boolean, promise: Promise) {
    val scanner = manager.adapter?.bluetoothLeScanner ?: return promise.reject("NO_BLUETOOTH", "Bluetooth is off")
    stopScanning()
    synchronized(this) { pairingScan = pairingOnly; scanning = promise }
    val filter = ScanFilter.Builder().setServiceUuid(ParcelUuid(UUID.fromString(service))).build()
    val settings = ScanSettings.Builder().setScanMode(ScanSettings.SCAN_MODE_LOW_LATENCY).build()
    scanner.startScan(listOf(filter), settings, scanCallback)
    main.postDelayed(stopLater, (seconds * 1000).toLong())
  }

  override fun stopScan(promise: Promise) {
    stopScanning()
    promise.resolve(null)
  }

  private fun stopScanning() {
    main.removeCallbacks(stopLater)
    val p = synchronized(this) { scanning.also { scanning = null } } ?: return
    try {
      manager.adapter?.bluetoothLeScanner?.stopScan(scanCallback)
    } catch (e: IllegalStateException) {
      // Bluetooth went off: the scan is over anyway
    }
    p.resolve(null)
  }

  // ------------------------------------------------------------------ randomness and storage

  private val random = SecureRandom()

  override fun randomBytes(n: Double, promise: Promise) {
    val b = ByteArray(n.toInt())
    random.nextBytes(b)
    promise.resolve(Base64.encodeToString(b, Base64.NO_WRAP))
  }

  // Encrypted app-private storage for registered device records (AES-256-GCM + AAD in AndroidKeyStore).
  private val storageLock = Any()
  private val prefs get() = context.getSharedPreferences("nu54-renter", Context.MODE_PRIVATE)

  private fun storageKey(): SecretKey {
    val ks = KeyStore.getInstance(ANDROID_KEYSTORE).apply { load(null) }
    if (!ks.containsAlias(STORAGE_KEY_ALIAS)) {
      KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, ANDROID_KEYSTORE).apply {
        init(
          KeyGenParameterSpec.Builder(
            STORAGE_KEY_ALIAS,
            KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
          )
            .setKeySize(256)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .build(),
        )
      }.generateKey()
    }
    return ks.getKey(STORAGE_KEY_ALIAS, null) as SecretKey
  }

  private fun encryptStorageValue(key: String, plaintext: String): String {
    val cipher = Cipher.getInstance("AES/GCM/NoPadding")
    cipher.init(Cipher.ENCRYPT_MODE, storageKey())
    val iv = cipher.iv
    require(iv != null && iv.size == STORAGE_IV_BYTES) { "unexpected GCM IV length" }
    cipher.updateAAD("nu54-renter:v1:$key".toByteArray(Charsets.UTF_8))
    val ciphertext = cipher.doFinal(plaintext.toByteArray(Charsets.UTF_8))
    val payload = ByteArray(1 + iv.size + ciphertext.size)
    payload[0] = STORAGE_ENVELOPE_VERSION
    System.arraycopy(iv, 0, payload, 1, iv.size)
    System.arraycopy(ciphertext, 0, payload, 1 + iv.size, ciphertext.size)
    return STORAGE_PREFIX + Base64.encodeToString(payload, Base64.NO_WRAP)
  }

  private fun decryptStorageValue(key: String, encoded: String): String {
    val payload = Base64.decode(encoded.removePrefix(STORAGE_PREFIX), Base64.NO_WRAP)
    require(payload.size > 1 + STORAGE_IV_BYTES + STORAGE_TAG_BYTES) { "truncated storage envelope" }
    require(payload[0] == STORAGE_ENVELOPE_VERSION) { "unsupported storage envelope version" }
    val iv = payload.copyOfRange(1, 1 + STORAGE_IV_BYTES)
    val cipher = Cipher.getInstance("AES/GCM/NoPadding")
    cipher.init(Cipher.DECRYPT_MODE, storageKey(), GCMParameterSpec(STORAGE_TAG_BYTES * 8, iv))
    cipher.updateAAD("nu54-renter:v1:$key".toByteArray(Charsets.UTF_8))
    val clear = cipher.doFinal(payload, 1 + STORAGE_IV_BYTES, payload.size - 1 - STORAGE_IV_BYTES)
    return clear.toString(Charsets.UTF_8)
  }

  override fun loadDevices(promise: Promise) {
    try {
      val value = synchronized(storageLock) {
        val raw = prefs.getString(DEVICES_KEY, "") ?: ""
        if (raw.isEmpty()) return@synchronized ""
        if (raw.startsWith(STORAGE_PREFIX)) {
          decryptStorageValue(DEVICES_KEY, raw)
        } else {
          // Transparent one-time migration from legacy plaintext JSON to AES-256-GCM.
          val trimmed = raw.trim()
          if (trimmed.startsWith("[")) JSONArray(trimmed) else JSONObject(trimmed)
          val encrypted = encryptStorageValue(DEVICES_KEY, raw)
          val committed = prefs.edit().putString(DEVICES_KEY, encrypted).commit()
          if (!committed) {
            Log.w(TAG, "Legacy devices storage migration commit returned false")
          }
          raw
        }
      }
      promise.resolve(value)
    } catch (err: Exception) {
      Log.w(TAG, "Failed to read encrypted devices storage", err)
      promise.reject("STORAGE_READ_FAILED", "Could not read encrypted device storage", err)
    }
  }

  override fun saveDevices(json: String, promise: Promise) {
    try {
      synchronized(storageLock) {
        if (json.isEmpty()) {
          prefs.edit().remove(DEVICES_KEY).commit()
        } else {
          val encrypted = encryptStorageValue(DEVICES_KEY, json)
          val committed = prefs.edit().putString(DEVICES_KEY, encrypted).commit()
          if (!committed) throw IllegalStateException("SharedPreferences commit failed")
        }
      }
      promise.resolve(null)
    } catch (err: Exception) {
      Log.w(TAG, "Failed to write encrypted devices storage", err)
      promise.reject("STORAGE_WRITE_FAILED", "Could not persist encrypted device storage", err)
    }
  }

  // ------------------------------------------------------------------ link

  override fun connect(address: String, service: String, rx: String, tx: String, promise: Promise) =
    openGatt(address, service, rx, tx, true, promise)

  // A board advertises from a private address that changes, so the address a list scan found can be gone
  // by the time the user taps (GATT 133). Scan the owner service again for up to FRESH_MS and connect to
  // the address on air now: the listed one if it is still advertising, otherwise the strongest advertiser
  // of the service. Which board answered is settled afterwards by TLS and its grant, not by the address.
  // Android throttles scanning (five starts in 30 s, then silent empty results), so an address the list scan
  // heard within FRESH_MS is connected to at once without another scan.
  override fun connectOwner(address: String, service: String, rx: String, tx: String, promise: Promise) {
    val last = heard[address]
    if (last != null && SystemClock.elapsedRealtime() - last <= FRESH_MS) {
      stopScanning()
      return openGatt(address, service, rx, tx, false, promise)
    }
    val scanner = manager.adapter?.bluetoothLeScanner
      ?: return openGatt(address, service, rx, tx, false, promise)
    stopScanning()
    val lock = Any()
    var best: ScanResult? = null
    var done = false
    lateinit var fresh: ScanCallback
    lateinit var timeout: Runnable
    fun finish(listed: ScanResult?) {
      synchronized(lock) { if (done) return; done = true }
      main.removeCallbacks(timeout)
      try { scanner.stopScan(fresh) } catch (e: IllegalStateException) { /* Bluetooth went off */ }
      val target = listed?.device?.address ?: synchronized(lock) { best?.device?.address } ?: address
      main.post { openGatt(target, service, rx, tx, false, promise) }
    }
    fresh = object : ScanCallback() {
      override fun onScanResult(callbackType: Int, result: ScanResult) {
        if (result.device.address == address) return finish(result)
        synchronized(lock) { if (best == null || result.rssi > best!!.rssi) best = result }
      }
      override fun onScanFailed(errorCode: Int) = finish(null)
    }
    timeout = Runnable { finish(null) }
    val filter = ScanFilter.Builder().setServiceUuid(ParcelUuid(UUID.fromString(service))).build()
    val settings = ScanSettings.Builder().setScanMode(ScanSettings.SCAN_MODE_LOW_LATENCY).build()
    main.postDelayed(timeout, FRESH_MS)
    scanner.startScan(listOf(filter), settings, fresh)
  }

  private fun openGatt(address: String, service: String, rx: String, tx: String, legacy: Boolean, promise: Promise) {
    val device = try {
      manager.adapter.getRemoteDevice(address)
    } catch (e: IllegalArgumentException) {
      return promise.reject("BAD_ADDRESS", e.message)
    }
    if (legacy && device.bondState != BluetoothDevice.BOND_BONDED) return promise.reject("NOT_BONDED", "bond with the device first")
    close()
    connecting = promise
    this.address = address
    ids = Triple(UUID.fromString(service), UUID.fromString(rx), UUID.fromString(tx))
    gatt = device.connectGatt(context, legacy, callback, BluetoothDevice.TRANSPORT_LE) // auto-reconnect
  }

  override fun writeFragment(base64: String, promise: Promise) {
    val data = Base64.decode(base64, Base64.NO_WRAP)
    synchronized(this) {
      if (gatt == null || rx == null) return promise.reject("NOT_CONNECTED", "no device connected")
      writes.add(data to promise)
    }
    pump()
  }

  override fun disconnect(promise: Promise) {
    close()
    promise.resolve(null)
  }

  private fun pump() {
    val (data, promise) = synchronized(this) {
      if (writing != null || writes.isEmpty()) return
      writes.poll()!!.also { writing = it.second }
    }
    val g = gatt
    val c = rx
    val started = when {
      g == null || c == null -> false
      Build.VERSION.SDK_INT >= 33 -> g.writeCharacteristic(c, data, BluetoothGattCharacteristic.WRITE_TYPE_DEFAULT) == BluetoothGatt.GATT_SUCCESS
      else -> {
        @Suppress("DEPRECATION")
        c.value = data
        @Suppress("DEPRECATION")
        g.writeCharacteristic(c)
      }
    }
    if (!started) {
      synchronized(this) { writing = null }
      promise.reject("WRITE_FAILED", "could not start the write")
      pump()
    }
  }

  @Synchronized
  private fun close() {
    gatt?.disconnect()
    gatt?.close()
    gatt = null
    rx = null
    writing?.reject("DISCONNECTED", "link closed")
    writing = null
    while (writes.isNotEmpty()) writes.poll()!!.second.reject("DISCONNECTED", "link closed")
    connecting?.reject("DISCONNECTED", "link closed")
    connecting = null
  }

  private fun failConnect(reason: String) {
    val p = synchronized(this) { connecting.also { connecting = null } }
    close()
    p?.reject("CONNECT_FAILED", reason)
  }

  private val callback = object : BluetoothGattCallback() {
    override fun onConnectionStateChange(g: BluetoothGatt, status: Int, state: Int) {
      if (state == BluetoothProfile.STATE_CONNECTED && status == BluetoothGatt.GATT_SUCCESS) {
        g.requestMtu(247)
      } else if (state == BluetoothProfile.STATE_DISCONNECTED) {
        if (connecting != null) failConnect("disconnected while connecting (status $status)")
        else emitOnDisconnect("status $status") // connectGatt(autoConnect) reconnects by itself
      }
    }

    override fun onMtuChanged(g: BluetoothGatt, value: Int, status: Int) {
      mtu = if (status == BluetoothGatt.GATT_SUCCESS) value else 23
      if (!g.discoverServices()) failConnect("service discovery did not start")
    }

    override fun onServicesDiscovered(g: BluetoothGatt, status: Int) {
      val (s, r, t) = ids ?: return failConnect("no ids")
      val service = g.getService(s) ?: return failConnect("payment service not found")
      rx = service.getCharacteristic(r) ?: return failConnect("RX characteristic not found")
      val txChar = service.getCharacteristic(t) ?: return failConnect("TX characteristic not found")
      g.setCharacteristicNotification(txChar, true)
      val cccd = txChar.getDescriptor(CCCD) ?: return failConnect("TX has no notification descriptor")
      val ok = if (Build.VERSION.SDK_INT >= 33) {
        g.writeDescriptor(cccd, BluetoothGattDescriptor.ENABLE_NOTIFICATION_VALUE) == BluetoothGatt.GATT_SUCCESS
      } else {
        @Suppress("DEPRECATION")
        cccd.value = BluetoothGattDescriptor.ENABLE_NOTIFICATION_VALUE
        @Suppress("DEPRECATION")
        g.writeDescriptor(cccd)
      }
      if (!ok) failConnect("could not subscribe to TX")
    }

    override fun onDescriptorWrite(g: BluetoothGatt, d: BluetoothGattDescriptor, status: Int) {
      if (status != BluetoothGatt.GATT_SUCCESS) return failConnect("TX subscription refused ($status)")
      val p = synchronized(this@RenterBleModule) { connecting.also { connecting = null } }
      p?.resolve(mtu)
    }

    override fun onCharacteristicWrite(g: BluetoothGatt, c: BluetoothGattCharacteristic, status: Int) {
      val p = synchronized(this@RenterBleModule) { writing.also { writing = null } }
      if (status == BluetoothGatt.GATT_SUCCESS) p?.resolve(null) else p?.reject("WRITE_FAILED", "status $status")
      pump()
    }

    override fun onCharacteristicChanged(g: BluetoothGatt, c: BluetoothGattCharacteristic, value: ByteArray) {
      emitOnFragment(Base64.encodeToString(value, Base64.NO_WRAP))
    }

    @Deprecated("Called before API 33")
    override fun onCharacteristicChanged(g: BluetoothGatt, c: BluetoothGattCharacteristic) {
      @Suppress("DEPRECATION")
      if (Build.VERSION.SDK_INT < 33) emitOnFragment(Base64.encodeToString(c.value, Base64.NO_WRAP))
    }
  }

  override fun invalidate() {
    stopScanning()
    close()
    try {
      context.unregisterReceiver(pairing)
    } catch (e: IllegalArgumentException) {
      // not registered
    }
    super.invalidate()
  }

  companion object {
    private const val TAG = "RenterBleModule"
    private const val ANDROID_KEYSTORE = "AndroidKeyStore"
    private const val STORAGE_KEY_ALIAS = "nu54-renter-storage-aes256"
    private const val STORAGE_PREFIX = "v1:"
    private const val STORAGE_ENVELOPE_VERSION: Byte = 0x01
    private const val STORAGE_IV_BYTES = 12
    private const val STORAGE_TAG_BYTES = 16
    private const val DEVICES_KEY = "devices"
    private const val FRESH_MS = 3000L
    private val CCCD: UUID = UUID.fromString("00002902-0000-1000-8000-00805f9b34fb")
  }
}
