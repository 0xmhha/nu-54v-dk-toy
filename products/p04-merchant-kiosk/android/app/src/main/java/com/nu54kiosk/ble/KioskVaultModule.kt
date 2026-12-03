package com.nu54kiosk.ble

import android.content.Context
import android.os.Build
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyInfo
import android.security.keystore.KeyProperties
import android.util.Base64
import android.util.Log
import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import java.io.File
import java.security.KeyStore
import java.security.SecureRandom
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.SecretKeyFactory
import javax.crypto.spec.GCMParameterSpec

/**
 * Key and sensitive setting storage for the kiosk (N32):
 * - secp256k1 gas and merchant keys are wrapped with an Android Keystore AES-256-GCM key bound
 *   via GCM AAD (`key:<alias>`) and versioned with magic `"N2"`.
 * - Sensitive settings (`config`, `orders`, `anchor`, `staff_pin_hash`) are encrypted with a
 *   dedicated Android Keystore AES-256-GCM key (`nu54-kiosk-settings-v1`) bound via AAD (`setting:<name>`).
 */
class KioskVaultModule(private val context: ReactApplicationContext) : NativeKioskVaultSpec(context) {
  private val random = SecureRandom()
  private val vaultLock = Any()
  private val keys get() = context.getSharedPreferences("nu54-keys", Context.MODE_PRIVATE)
  private val settings get() = context.getSharedPreferences("nu54-settings", Context.MODE_PRIVATE)

  private fun ensureAesGcmKey(alias: String): SecretKey {
    val ks = KeyStore.getInstance(ANDROID_KEYSTORE).apply { load(null) }
    val key = (ks.getKey(alias, null) as? SecretKey) ?: KeyGenerator.getInstance(
      KeyProperties.KEY_ALGORITHM_AES,
      ANDROID_KEYSTORE,
    ).run {
      init(
        KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
          .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
          .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
          .setKeySize(256)
          .build(),
      )
      generateKey()
    }
    inspectKeyInfo(alias, key)
    return key
  }

  private fun inspectKeyInfo(alias: String, key: SecretKey) {
    val factory = SecretKeyFactory.getInstance(key.algorithm, ANDROID_KEYSTORE)
    val info = factory.getKeySpec(key, KeyInfo::class.java) as? KeyInfo
      ?: throw IllegalStateException("KeyInfo unavailable for $alias")
    require(info.keySize == 256) { "Unexpected key size for $alias: ${info.keySize}" }
    require(KeyProperties.BLOCK_MODE_GCM in info.blockModes) { "GCM mode required for $alias" }
    require(KeyProperties.ENCRYPTION_PADDING_NONE in info.encryptionPaddings) { "NoPadding required for $alias" }
    val hardwareBacked = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
      info.securityLevel == KeyProperties.SECURITY_LEVEL_TRUSTED_ENVIRONMENT ||
        info.securityLevel == KeyProperties.SECURITY_LEVEL_STRONGBOX
    } else {
      @Suppress("DEPRECATION")
      info.isInsideSecureHardware
    }
    if (!hardwareBacked) {
      Log.w(TAG, "Keystore key '$alias' is software-backed on this device")
    }
  }

  private fun wrappingKey(): SecretKey = ensureAesGcmKey(WRAP_ALIAS)

  private fun settingsKey(): SecretKey = ensureAesGcmKey(SETTINGS_ALIAS)

  private fun keyAad(alias: String): ByteArray = ("key:" + alias).toByteArray(Charsets.UTF_8)

  private fun settingAad(name: String): ByteArray = ("setting:" + name).toByteArray(Charsets.UTF_8)

  private fun hasV2Magic(blob: ByteArray): Boolean =
    blob.size > MAGIC_V2.size + IV_LEN &&
      blob[0] == MAGIC_V2[0] &&
      blob[1] == MAGIC_V2[1]

  private fun sealV2(key: SecretKey, plaintext: ByteArray, aad: ByteArray): ByteArray {
    val cipher = Cipher.getInstance(AES_GCM_TRANSFORMATION)
    cipher.init(Cipher.ENCRYPT_MODE, key)
    require(cipher.iv.size == IV_LEN) { "Unexpected GCM IV length: ${cipher.iv.size}" }
    cipher.updateAAD(aad)
    val ciphertext = cipher.doFinal(plaintext)
    return MAGIC_V2 + cipher.iv + ciphertext
  }

  private fun openV2(key: SecretKey, sealed: ByteArray, aad: ByteArray): ByteArray {
    require(hasV2Magic(sealed)) { "Invalid V2 ciphertext envelope" }
    val cipher = Cipher.getInstance(AES_GCM_TRANSFORMATION)
    cipher.init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(GCM_TAG_BITS, sealed, MAGIC_V2.size, IV_LEN))
    cipher.updateAAD(aad)
    return cipher.doFinal(sealed, MAGIC_V2.size + IV_LEN, sealed.size - MAGIC_V2.size - IV_LEN)
  }

  override fun randomBytes(n: Double, promise: Promise) {
    if (!n.isFinite() || n < 0.0 || n > MAX_RANDOM_BYTES) {
      return promise.reject("BAD_LENGTH", "Requested random byte length is out of bounds")
    }
    val out = ByteArray(n.toInt())
    random.nextBytes(out)
    promise.resolve(Base64.encodeToString(out, Base64.NO_WRAP))
  }

  override fun wrapKey(alias: String, base64: String, promise: Promise) {
    if (alias.isBlank()) return promise.reject("BAD_ALIAS", "Key alias must not be blank")
    var raw: ByteArray? = null
    try {
      raw = Base64.decode(base64, Base64.NO_WRAP)
      synchronized(vaultLock) {
        val sealed = sealV2(wrappingKey(), raw, keyAad(alias))
        if (!keys.edit().putString(alias, Base64.encodeToString(sealed, Base64.NO_WRAP)).commit()) {
          throw IllegalStateException("Wrapped key could not be saved")
        }
      }
      promise.resolve(null)
    } catch (e: Exception) {
      promise.reject("WRAP_FAILED", e.message, e)
    } finally {
      raw?.fill(0)
    }
  }

  override fun unwrapKey(alias: String, promise: Promise) {
    if (alias.isBlank()) return promise.reject("BAD_ALIAS", "Key alias must not be blank")
    var raw: ByteArray? = null
    try {
      val result = synchronized(vaultLock) {
        val stored = keys.getString(alias, null) ?: return@synchronized null
        val sealed = Base64.decode(stored, Base64.NO_WRAP)
        raw = if (hasV2Magic(sealed)) {
          openV2(wrappingKey(), sealed, keyAad(alias))
        } else {
          // Legacy unprefixed blob fallback: decrypt without AAD and immediately re-wrap with N2 + AAD.
          require(sealed.size > IV_LEN) { "Malformed legacy wrapped key" }
          val cipher = Cipher.getInstance(AES_GCM_TRANSFORMATION)
          cipher.init(Cipher.DECRYPT_MODE, wrappingKey(), GCMParameterSpec(GCM_TAG_BITS, sealed, 0, IV_LEN))
          val legacyRaw = cipher.doFinal(sealed, IV_LEN, sealed.size - IV_LEN)
          val upgraded = sealV2(wrappingKey(), legacyRaw, keyAad(alias))
          keys.edit().putString(alias, Base64.encodeToString(upgraded, Base64.NO_WRAP)).commit()
          legacyRaw
        }
        Base64.encodeToString(raw, Base64.NO_WRAP)
      }
      promise.resolve(result)
    } catch (e: Exception) {
      promise.reject("UNWRAP_FAILED", e.message, e)
    } finally {
      raw?.fill(0)
    }
  }

  override fun putSetting(name: String, value: String, promise: Promise) {
    if (name.isBlank()) return promise.reject("BAD_NAME", "Setting name must not be blank")
    try {
      val storedValue = if (name in SENSITIVE_SETTINGS) {
        val sealed = sealV2(settingsKey(), value.toByteArray(Charsets.UTF_8), settingAad(name))
        SETTING_V2_PREFIX + Base64.encodeToString(sealed, Base64.NO_WRAP)
      } else {
        value
      }
      val saved = synchronized(vaultLock) {
        settings.edit().putString(name, storedValue).commit()
      }
      if (!saved) return promise.reject("SAVE_FAILED", "Settings could not be saved")
      promise.resolve(null)
    } catch (e: Exception) {
      promise.reject("SAVE_FAILED", e.message, e)
    }
  }

  override fun getSetting(name: String, promise: Promise) {
    if (name.isBlank()) return promise.reject("BAD_NAME", "Setting name must not be blank")
    try {
      val resolved = synchronized(vaultLock) {
        val stored = settings.getString(name, null) ?: return@synchronized null
        if (name !in SENSITIVE_SETTINGS) return@synchronized stored
        if (stored.startsWith(SETTING_V2_PREFIX)) {
          val sealed = Base64.decode(stored.removePrefix(SETTING_V2_PREFIX), Base64.NO_WRAP)
          return@synchronized openV2(settingsKey(), sealed, settingAad(name)).toString(Charsets.UTF_8)
        }
        val trimmed = stored.trimStart()
        val isLegacyJsonOrEmpty = stored.isEmpty() || trimmed.startsWith("{") || trimmed.startsWith("[")
        if (!isLegacyJsonOrEmpty) {
          throw IllegalStateException("Corrupted encrypted setting for $name")
        }
        // Transparent migration from pre-upgrade plaintext JSON setting to N2 AES-GCM.
        val upgraded = sealV2(settingsKey(), stored.toByteArray(Charsets.UTF_8), settingAad(name))
        settings.edit().putString(name, SETTING_V2_PREFIX + Base64.encodeToString(upgraded, Base64.NO_WRAP)).commit()
        stored
      }
      promise.resolve(resolved)
    } catch (e: Exception) {
      promise.reject("SETTING_DECRYPT_FAILED", e.message, e)
    }
  }

  override fun takeFile(name: String, promise: Promise) {
    // Only plain names inside the private files directory.
    if (!name.matches(Regex("[a-z0-9-]+\\.json"))) return promise.reject("BAD_NAME", name)
    val f = File(context.filesDir, name)
    if (!f.exists()) return promise.resolve(null)
    val text = f.readText()
    f.delete()
    promise.resolve(text)
  }

  companion object {
    private const val TAG = "KioskVaultModule"
    private const val ANDROID_KEYSTORE = "AndroidKeyStore"
    private const val AES_GCM_TRANSFORMATION = "AES/GCM/NoPadding"
    private const val WRAP_ALIAS = "nu54-kiosk-wrap"
    private const val SETTINGS_ALIAS = "nu54-kiosk-settings-v1"
    private const val SETTING_V2_PREFIX = "N2:"
    private const val IV_LEN = 12
    private const val GCM_TAG_BITS = 128
    private const val MAX_RANDOM_BYTES = 65536.0
    private val MAGIC_V2 = byteArrayOf(0x4e.toByte(), 0x32.toByte())
    private val SENSITIVE_SETTINGS = setOf("config", "orders", "anchor", "staff_pin_hash")
  }
}
