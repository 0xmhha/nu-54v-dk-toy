package com.nu54renter.ble

import android.content.Context
import android.os.Build
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyInfo
import android.security.keystore.KeyProperties
import android.util.AtomicFile
import com.nu54renter.BuildConfig
import java.io.File
import java.io.FileNotFoundException
import java.security.KeyFactory
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.MessageDigest
import java.security.Signature
import java.security.spec.ECGenParameterSpec
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

internal class OwnerKeys(context: Context) {
    private companion object {
        const val PROFILE_LIMIT = 32768
        const val ENVELOPE_BYTES = 28
        val profileLock = Any()
        // The owner certificate's fixed parts (ownerCertificateTemplate in src/wallet/ownerCertificate.ts):
        // TBS = head, serial (16), middle, SPKI (91), tail.
        const val CERTIFICATE_HEAD = "30820117a0030201020210"
        const val CERTIFICATE_MIDDLE = "300a06082a8648ce3d040302" +
            "30153113301106035504030c0a4e553534206f776e6572" +
            "3020170d3235303130313030303030305a180f32303939313233313233353935395a" +
            "30153113301106035504030c0a4e553534206f776e6572"
        const val CERTIFICATE_TAIL = "a3473045" +
            "300e0603551d0f0101ff040403020780" +
            "30130603551d25040c300a06082b06010505070302" +
            "301e0603551d1104173015861375726e3a6e7535343a726f6c653a6f776e6572"
        const val SIGNATURE_ALGORITHM = "300a06082a8648ce3d040302"
        const val SPKI_PREFIX = "3059301306072a8648ce3d020106082a8648ce3d030107034200"
    }
    private val storage = AtomicFile(File(context.noBackupFilesDir, "nu54-owner-profile.v2"))
    private val provider = "AndroidKeyStore"
    private val signing = "com.nu54renter.owner.identity.v2"
    private val encryption = "com.nu54renter.owner.profile.v2"
    private val aad = "nu54:owner-profile:v2".encodeToByteArray()
    private val store get() = KeyStore.getInstance(provider).apply { load(null) }

    fun identity(): KeyStore.PrivateKeyEntry {
        val keys = store
        if (!keys.containsAlias(signing)) {
            KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC, provider).apply {
                initialize(
                    KeyGenParameterSpec.Builder(signing, KeyProperties.PURPOSE_SIGN or KeyProperties.PURPOSE_VERIFY)
                        .setAlgorithmParameterSpec(ECGenParameterSpec("secp256r1"))
                        // Conscrypt hashes a TLS handshake and uses the platform's raw signing API.
                        .setDigests(KeyProperties.DIGEST_NONE, KeyProperties.DIGEST_SHA256)
                        .build()
                )
            }.generateKeyPair()
        }
        val entry = store.getEntry(signing, null) as KeyStore.PrivateKeyEntry
        val info = KeyFactory.getInstance(entry.privateKey.algorithm, provider)
            .getKeySpec(entry.privateKey, KeyInfo::class.java)
        val hwBacked = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            info.securityLevel == KeyProperties.SECURITY_LEVEL_TRUSTED_ENVIRONMENT ||
                info.securityLevel == KeyProperties.SECURITY_LEVEL_STRONGBOX
        } else {
            @Suppress("DEPRECATION")
            info.isInsideSecureHardware
        }
        val emulatorAllowed = BuildConfig.DEBUG && BuildConfig.ALLOW_SOFTWARE_OWNER_KEY_FOR_EMULATOR
        if (!hwBacked && !emulatorAllowed) {
            try {
                store.deleteEntry(signing)
            } catch (_: Exception) {
                // Best-effort cleanup of unusable software-backed alias.
            }
            throw IllegalArgumentException("hardware-backed owner identity unavailable")
        }
        return entry
    }

    fun sign(record: ByteArray, expected: ByteArray): ByteArray {
        require(record.size == 130 && record[0] == 1.toByte() && record[1] in 1..5 &&
            record.copyOfRange(42, 74).contentEquals(expected))
        return Signature.getInstance("SHA256withECDSA").run {
            initSign(identity().privateKey)
            update(record)
            sign()
        }
    }

    /**
     * The owner certificate the phone signs itself (board-held-enrollment.md 3.3, src/wallet/ownerCertificate.ts):
     * a fixed TBS in which only the public key and the serial made from it vary. Nothing from outside goes into
     * what is signed, so this is no signing service for other data.
     */
    fun ownerCertificate(): ByteArray {
        val entry = identity()
        val spki = entry.certificate.publicKey.encoded
        require(spki.size == 91 && spki.copyOfRange(0, 26).contentEquals(hex(SPKI_PREFIX)))
        val serial = MessageDigest.getInstance("SHA-256").digest(spki).copyOfRange(0, 16)
        serial[0] = ((serial[0].toInt() and 0x7f) or 0x40).toByte()
        val tbs = hex(CERTIFICATE_HEAD) + serial + hex(CERTIFICATE_MIDDLE) + spki + hex(CERTIFICATE_TAIL)
        val signature = Signature.getInstance("SHA256withECDSA").run {
            initSign(entry.privateKey)
            update(tbs)
            sign()
        }
        require(signature.size in 8..72)
        val bits = byteArrayOf(0x03, (signature.size + 1).toByte(), 0) + signature
        val algorithm = hex(SIGNATURE_ALGORITHM)
        val length = tbs.size + algorithm.size + bits.size
        return byteArrayOf(0x30, 0x82.toByte(), (length shr 8).toByte(), length.toByte()) + tbs + algorithm + bits
    }

    private fun hex(text: String) = ByteArray(text.length / 2) { text.substring(it * 2, it * 2 + 2).toInt(16).toByte() }

    private fun secret(create: Boolean): SecretKey {
        val keys = store
        if (!keys.containsAlias(encryption)) {
            require(create && !storage.baseFile.exists()) { "wallet profile key is unavailable" }
            KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, provider).apply {
                init(KeyGenParameterSpec.Builder(encryption, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setKeySize(256).setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build())
            }.generateKey()
        }
        return store.getKey(encryption, null) as SecretKey
    }

    fun load(): String = synchronized(profileLock) { loadProtected() }

    private fun loadProtected(): String {
        val contents = try {
            storage.openRead().use { input ->
                val length = input.channel.size()
                require(length in (ENVELOPE_BYTES + 1L)..(PROFILE_LIMIT + ENVELOPE_BYTES).toLong())
                input.readBytes()
            }
        } catch (error: FileNotFoundException) {
            if (storage.baseFile.exists() || File(storage.baseFile.path + ".bak").exists()) throw error
            return ""
        }
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, secret(false), GCMParameterSpec(128, contents.copyOfRange(0, 12)))
        cipher.updateAAD(aad)
        return cipher.doFinal(contents, 12, contents.size - 12).decodeToString(throwOnInvalidSequence = true)
    }

    fun save(value: String) = synchronized(profileLock) {
        require(loadProtected().isEmpty()) { "wallet profile already exists" }
        writeProtected(value)
    }

    fun compareAndSave(expected: String, value: String): Boolean = synchronized(profileLock) {
        require(expected.encodeToByteArray().size <= PROFILE_LIMIT)
        if (loadProtected() != expected) return@synchronized false
        writeProtected(value)
        true
    }

    private fun writeProtected(value: String) {
        val clear = value.encodeToByteArray()
        require(clear.size in 1..PROFILE_LIMIT)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, secret(true))
        require(cipher.iv.size == 12)
        cipher.updateAAD(aad)
        val record = cipher.iv + cipher.doFinal(clear)
        val out = storage.startWrite()
        try {
            out.write(record)
            out.fd.sync()
        } catch (error: Exception) {
            storage.failWrite(out)
            throw error
        }
        storage.finishWrite(out)
        require(loadProtected() == value) { "wallet profile commit unavailable" }
    }
}
