/* PSA Crypto HAL over OpenSSL 3 libcrypto + standalone pure C RIPEMD-160.
 *
 * Security invariants:
 *   - Ed25519 identity key (0x54b3) private seed is persisted in ITS and NEVER exported.
 *   - Pure C RIPEMD-160 requires NO OpenSSL legacy provider on macOS/Linux/Docker.
 *   - Ephemeral key buffers are scrubbed with volatile writes before returning.
 */
#include "hal_sim.h"
#include <psa/crypto.h>
#include <psa/internal_trusted_storage.h>

#include <openssl/core_names.h>
#include <openssl/evp.h>
#include <openssl/hmac.h>
#include <openssl/kdf.h>
#include <openssl/rand.h>

#include <string.h>

static void secure_zero(void *p, size_t n)
{
	volatile uint8_t *b = (volatile uint8_t *)p;
	while (n--) *b++ = 0;
}

/* ---- Volatile PSA HMAC key slots (used by device_spending_hd.c) ---- */

#define VOL_KEY_MAX 8u
#define VOL_KEY_BASE UINT32_C(0x1000)

typedef struct {
	bool used;
	psa_key_attributes_t attrs;
	uint8_t bytes[128];
	size_t len;
} vol_key_slot_t;

static vol_key_slot_t s_vol_keys[VOL_KEY_MAX];

/* Persistent board Ed25519 identity key (0x54b3) */
static EVP_PKEY *s_identity_key = NULL;
static uint8_t s_identity_pub[32];
static bool s_identity_ready = false;

/* Optional 1-shot deterministic 32-byte BIP-39 entropy for differential parity testing */
static bool s_has_det_entropy = false;
static uint8_t s_det_entropy[32];

int hal_crypto_init(void)
{
	secure_zero(s_vol_keys, sizeof(s_vol_keys));
	return 0;
}

void hal_crypto_shutdown(void)
{
	if (s_identity_key) {
		EVP_PKEY_free(s_identity_key);
		s_identity_key = NULL;
	}
	s_identity_ready = false;
	secure_zero(s_identity_pub, sizeof(s_identity_pub));
	secure_zero(s_vol_keys, sizeof(s_vol_keys));
	secure_zero(s_det_entropy, sizeof(s_det_entropy));
	s_has_det_entropy = false;
}

void hal_crypto_set_next_bip39_entropy(const uint8_t entropy32[32])
{
	if (!entropy32) return;
	memcpy(s_det_entropy, entropy32, 32);
	s_has_det_entropy = true;
}

void hal_crypto_clear_next_bip39_entropy(void)
{
	secure_zero(s_det_entropy, sizeof(s_det_entropy));
	s_has_det_entropy = false;
}

int hal_crypto_sha256(const uint8_t *data, size_t len, uint8_t out[32])
{
	if (!out || (len > 0 && !data)) return -1;
	unsigned int w = 0;
	return EVP_Digest(data, len, out, &w, EVP_sha256(), NULL) == 1 && w == 32u ? 0 : -1;
}

int hal_crypto_sha512(const uint8_t *data, size_t len, uint8_t out[64])
{
	if (!out || (len > 0 && !data)) return -1;
	unsigned int w = 0;
	return EVP_Digest(data, len, out, &w, EVP_sha512(), NULL) == 1 && w == 64u ? 0 : -1;
}

int hal_crypto_hmac_sha512(const uint8_t *key, size_t key_len, const uint8_t *msg, size_t msg_len,
			   uint8_t out[64])
{
	if (!key || !out || (msg_len > 0 && !msg)) return -1;
	unsigned int w = 0;
	return HMAC(EVP_sha512(), key, (int)key_len, msg, msg_len, out, &w) != NULL && w == 64u ? 0 : -1;
}

int hal_crypto_hkdf_sha256(const uint8_t ikm[32], const uint8_t salt[64], const char *info, uint8_t key[16])
{
	if (!ikm || !salt || !info || !key) return -1;
	EVP_KDF *kdf = EVP_KDF_fetch(NULL, "HKDF", NULL);
	if (!kdf) return -1;
	EVP_KDF_CTX *kctx = EVP_KDF_CTX_new(kdf);
	EVP_KDF_free(kdf);
	if (!kctx) return -1;

	char digest_name[] = "SHA256";
	OSSL_PARAM params[5];
	params[0] = OSSL_PARAM_construct_utf8_string(OSSL_KDF_PARAM_DIGEST, digest_name, 0);
	params[1] = OSSL_PARAM_construct_octet_string(OSSL_KDF_PARAM_KEY, (void *)ikm, 32);
	params[2] = OSSL_PARAM_construct_octet_string(OSSL_KDF_PARAM_SALT, (void *)salt, 64);
	params[3] = OSSL_PARAM_construct_octet_string(OSSL_KDF_PARAM_INFO, (void *)info, strlen(info));
	params[4] = OSSL_PARAM_construct_end();

	int ok = EVP_KDF_derive(kctx, key, 16, params) == 1;
	EVP_KDF_CTX_free(kctx);
	return ok ? 0 : -1;
}

int hal_crypto_aes128_gcm_seal(const uint8_t key[16], const uint8_t iv[12], const uint8_t *in, size_t len,
			       uint8_t *out)
{
	if (!key || !iv || !out || (len > 0 && !in)) return -1;
	EVP_CIPHER_CTX *ctx = EVP_CIPHER_CTX_new();
	if (!ctx) return -1;
	int outl = 0, finl = 0;
	int ok = EVP_EncryptInit_ex(ctx, EVP_aes_128_gcm(), NULL, NULL, NULL) == 1 &&
		 EVP_CIPHER_CTX_ctrl(ctx, EVP_CTRL_GCM_SET_IVLEN, 12, NULL) == 1 &&
		 EVP_EncryptInit_ex(ctx, NULL, NULL, key, iv) == 1 &&
		 (len == 0 || EVP_EncryptUpdate(ctx, out, &outl, in, (int)len) == 1) &&
		 EVP_EncryptFinal_ex(ctx, out + outl, &finl) == 1 &&
		 EVP_CIPHER_CTX_ctrl(ctx, EVP_CTRL_GCM_GET_TAG, 16, out + outl + finl) == 1 &&
		 (size_t)(outl + finl) == len;
	EVP_CIPHER_CTX_free(ctx);
	return ok ? 0 : -1;
}

int hal_crypto_aes128_gcm_open(const uint8_t key[16], const uint8_t iv[12], const uint8_t *in, size_t len,
			       uint8_t *out)
{
	if (!key || !iv || !in || !out || len < 16u) return -1;
	size_t ct_len = len - 16u;
	EVP_CIPHER_CTX *ctx = EVP_CIPHER_CTX_new();
	if (!ctx) return -1;
	int outl = 0, finl = 0;
	uint8_t tag[16];
	memcpy(tag, in + ct_len, 16);
	int ok = EVP_DecryptInit_ex(ctx, EVP_aes_128_gcm(), NULL, NULL, NULL) == 1 &&
		 EVP_CIPHER_CTX_ctrl(ctx, EVP_CTRL_GCM_SET_IVLEN, 12, NULL) == 1 &&
		 EVP_DecryptInit_ex(ctx, NULL, NULL, key, iv) == 1 &&
		 (ct_len == 0 || EVP_DecryptUpdate(ctx, out, &outl, in, (int)ct_len) == 1) &&
		 EVP_CIPHER_CTX_ctrl(ctx, EVP_CTRL_GCM_SET_TAG, 16, tag) == 1 &&
		 EVP_DecryptFinal_ex(ctx, out + outl, &finl) == 1 &&
		 (size_t)(outl + finl) == ct_len;
	EVP_CIPHER_CTX_free(ctx);
	if (!ok && ct_len > 0) secure_zero(out, ct_len);
	return ok ? 0 : -1;
}

int hal_crypto_random(uint8_t *out, size_t len)
{
	if (!out && len > 0) return -1;
	if (len == 0) return 0;
	return RAND_bytes(out, (int)len) == 1 ? 0 : -1;
}

int hal_crypto_identity_init(const uint8_t *opt_seed32, uint8_t pub32_out[32])
{
	uint8_t seed[32];
	size_t used = 0;

	if (s_identity_key) {
		EVP_PKEY_free(s_identity_key);
		s_identity_key = NULL;
		s_identity_ready = false;
	}

	if (opt_seed32) {
		memcpy(seed, opt_seed32, 32);
		if (psa_its_set(HAL_UID_IDENTITY_KEY, 32, seed, PSA_STORAGE_FLAG_NONE) != PSA_SUCCESS) {
			secure_zero(seed, sizeof(seed));
			return -1;
		}
	} else {
		psa_status_t st = psa_its_get(HAL_UID_IDENTITY_KEY, 0, 32, seed, &used);
		if (st == PSA_ERROR_DOES_NOT_EXIST) {
			if (hal_crypto_random(seed, 32) != 0) {
				secure_zero(seed, sizeof(seed));
				return -1;
			}
			if (psa_its_set(HAL_UID_IDENTITY_KEY, 32, seed, PSA_STORAGE_FLAG_NONE) != PSA_SUCCESS) {
				secure_zero(seed, sizeof(seed));
				return -1;
			}
		} else if (st != PSA_SUCCESS || used != 32u) {
			secure_zero(seed, sizeof(seed));
			return -1;
		}
	}

	s_identity_key = EVP_PKEY_new_raw_private_key(EVP_PKEY_ED25519, NULL, seed, 32);
	secure_zero(seed, sizeof(seed));
	if (!s_identity_key) return -1;

	size_t plen = 32;
	if (EVP_PKEY_get_raw_public_key(s_identity_key, s_identity_pub, &plen) != 1 || plen != 32u) {
		EVP_PKEY_free(s_identity_key);
		s_identity_key = NULL;
		return -1;
	}
	s_identity_ready = true;
	if (pub32_out) memcpy(pub32_out, s_identity_pub, 32);
	return 0;
}

int hal_crypto_identity_pubkey(uint8_t pub32_out[32])
{
	if (!s_identity_ready || !pub32_out) return -1;
	memcpy(pub32_out, s_identity_pub, 32);
	return 0;
}

int hal_crypto_identity_sign(const uint8_t *msg, size_t len, uint8_t sig64[64])
{
	if (!s_identity_ready || !s_identity_key || !sig64 || (len > 0 && !msg)) return -1;
	EVP_MD_CTX *md = EVP_MD_CTX_new();
	if (!md) return -1;
	size_t slen = 64;
	int ok = EVP_DigestSignInit(md, NULL, NULL, NULL, s_identity_key) == 1 &&
		 EVP_DigestSign(md, sig64, &slen, msg, len) == 1 && slen == 64u;
	EVP_MD_CTX_free(md);
	return ok ? 0 : -1;
}

int hal_crypto_ed25519_verify(const uint8_t pub32[32], const uint8_t *msg, size_t len, const uint8_t sig64[64])
{
	if (!pub32 || !sig64 || (len > 0 && !msg)) return -1;
	EVP_PKEY *pk = EVP_PKEY_new_raw_public_key(EVP_PKEY_ED25519, NULL, pub32, 32);
	if (!pk) return -1;
	EVP_MD_CTX *md = EVP_MD_CTX_new();
	int ok = md && EVP_DigestVerifyInit(md, NULL, NULL, NULL, pk) == 1 &&
		 EVP_DigestVerify(md, sig64, 64, msg, len) == 1;
	EVP_MD_CTX_free(md);
	EVP_PKEY_free(pk);
	return ok ? 0 : -1;
}

int hal_crypto_ed25519_pubkey_from_seed(const uint8_t seed32[32], uint8_t pub32_out[32])
{
	if (!seed32 || !pub32_out) return -1;
	EVP_PKEY *pk = EVP_PKEY_new_raw_private_key(EVP_PKEY_ED25519, NULL, seed32, 32);
	if (!pk) return -1;
	size_t plen = 32;
	int ok = EVP_PKEY_get_raw_public_key(pk, pub32_out, &plen) == 1 && plen == 32u;
	EVP_PKEY_free(pk);
	return ok ? 0 : -1;
}

/* ---- PSA Crypto Shim Functions (backing app/src/device_spending_hd.c) ---- */

psa_status_t psa_crypto_init(void)
{
	return hal_crypto_init() == 0 ? PSA_SUCCESS : PSA_ERROR_GENERIC_ERROR;
}

psa_status_t psa_get_key_attributes(psa_key_id_t id, psa_key_attributes_t *attrs)
{
	if (!attrs) return PSA_ERROR_INVALID_ARGUMENT;
	if (id == (psa_key_id_t)HAL_UID_LEGACY_KEY) {
		if (!hal_its_exists(HAL_UID_LEGACY_KEY)) return PSA_ERROR_DOES_NOT_EXIST;
		memset(attrs, 0, sizeof(*attrs));
		attrs->id = id;
		attrs->lifetime = PSA_KEY_LIFETIME_PERSISTENT;
		attrs->type = PSA_KEY_TYPE_ECC_KEY_PAIR(PSA_ECC_FAMILY_SECP_K1);
		attrs->bits = 256;
		attrs->usage = PSA_KEY_USAGE_SIGN_HASH;
		attrs->algorithm = PSA_ALG_DETERMINISTIC_ECDSA(PSA_ALG_SHA_256);
		return PSA_SUCCESS;
	}
	if (id >= VOL_KEY_BASE && id < VOL_KEY_BASE + VOL_KEY_MAX) {
		vol_key_slot_t *slot = &s_vol_keys[id - VOL_KEY_BASE];
		if (!slot->used) return PSA_ERROR_INVALID_HANDLE;
		*attrs = slot->attrs;
		return PSA_SUCCESS;
	}
	return PSA_ERROR_DOES_NOT_EXIST;
}

psa_status_t psa_generate_key(const psa_key_attributes_t *attrs, psa_key_id_t *id)
{
	(void)attrs;
	(void)id;
	return PSA_ERROR_NOT_SUPPORTED;
}

psa_status_t psa_import_key(const psa_key_attributes_t *attrs, const uint8_t *data, size_t data_len,
			    psa_key_id_t *id)
{
	if (!attrs || !id || (data_len > 0 && !data) || data_len > sizeof(s_vol_keys[0].bytes)) {
		return PSA_ERROR_INVALID_ARGUMENT;
	}
	if (attrs->type != PSA_KEY_TYPE_HMAC) return PSA_ERROR_NOT_SUPPORTED;
	for (size_t i = 0; i < VOL_KEY_MAX; ++i) {
		if (!s_vol_keys[i].used) {
			s_vol_keys[i].used = true;
			s_vol_keys[i].attrs = *attrs;
			s_vol_keys[i].len = data_len;
			if (data_len > 0) memcpy(s_vol_keys[i].bytes, data, data_len);
			*id = VOL_KEY_BASE + (psa_key_id_t)i;
			return PSA_SUCCESS;
		}
	}
	return PSA_ERROR_GENERIC_ERROR;
}

psa_status_t psa_destroy_key(psa_key_id_t id)
{
	if (id == (psa_key_id_t)HAL_UID_LEGACY_KEY) {
		psa_status_t st = psa_its_remove(HAL_UID_LEGACY_KEY);
		return (st == PSA_SUCCESS || st == PSA_ERROR_DOES_NOT_EXIST) ? st : PSA_ERROR_STORAGE_FAILURE;
	}
	if (id >= VOL_KEY_BASE && id < VOL_KEY_BASE + VOL_KEY_MAX) {
		vol_key_slot_t *slot = &s_vol_keys[id - VOL_KEY_BASE];
		if (!slot->used) return PSA_ERROR_INVALID_HANDLE;
		secure_zero(slot, sizeof(*slot));
		return PSA_SUCCESS;
	}
	return PSA_ERROR_DOES_NOT_EXIST;
}

psa_status_t psa_export_public_key(psa_key_id_t id, uint8_t *out, size_t size, size_t *used)
{
	if (id == (psa_key_id_t)HAL_UID_IDENTITY_KEY && s_identity_ready) {
		if (!out || !used || size < 32u) return PSA_ERROR_INVALID_ARGUMENT;
		memcpy(out, s_identity_pub, 32);
		*used = 32;
		return PSA_SUCCESS;
	}
	return PSA_ERROR_NOT_SUPPORTED;
}

psa_status_t psa_sign_hash(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *hash, size_t hash_len,
			   uint8_t *sig, size_t sig_size, size_t *sig_len)
{
	(void)id;
	(void)alg;
	(void)hash;
	(void)hash_len;
	(void)sig;
	(void)sig_size;
	(void)sig_len;
	return PSA_ERROR_NOT_SUPPORTED;
}

psa_status_t psa_mac_compute(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *data, size_t data_len,
			     uint8_t *mac, size_t mac_size, size_t *mac_len)
{
	if (!mac || !mac_len || (data_len > 0 && !data)) return PSA_ERROR_INVALID_ARGUMENT;
	if (id < VOL_KEY_BASE || id >= VOL_KEY_BASE + VOL_KEY_MAX) return PSA_ERROR_INVALID_HANDLE;
	vol_key_slot_t *slot = &s_vol_keys[id - VOL_KEY_BASE];
	if (!slot->used) return PSA_ERROR_INVALID_HANDLE;

	const EVP_MD *md = NULL;
	size_t expect = 0;
	if (alg == PSA_ALG_HMAC(PSA_ALG_SHA_512)) {
		md = EVP_sha512();
		expect = 64u;
	} else if (alg == PSA_ALG_HMAC(PSA_ALG_SHA_256)) {
		md = EVP_sha256();
		expect = 32u;
	} else {
		return PSA_ERROR_NOT_SUPPORTED;
	}
	if (mac_size < expect) return PSA_ERROR_INVALID_ARGUMENT;

	unsigned int w = 0;
	if (!HMAC(md, slot->bytes, (int)slot->len, data, data_len, mac, &w) || w != expect) {
		return PSA_ERROR_GENERIC_ERROR;
	}
	*mac_len = expect;
	return PSA_SUCCESS;
}

psa_status_t psa_mac_verify(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *data, size_t data_len,
			    const uint8_t *mac, size_t mac_len)
{
	uint8_t expected[64];
	size_t used = 0;
	psa_status_t st = psa_mac_compute(id, alg, data, data_len, expected, sizeof(expected), &used);
	if (st != PSA_SUCCESS) return st;
	if (used != mac_len) return PSA_ERROR_INVALID_SIGNATURE;
	uint8_t diff = 0;
	for (size_t i = 0; i < used; ++i) diff |= (uint8_t)(expected[i] ^ mac[i]);
	secure_zero(expected, sizeof(expected));
	return diff == 0 ? PSA_SUCCESS : PSA_ERROR_INVALID_SIGNATURE;
}

psa_status_t psa_hash_compute(psa_algorithm_t alg, const uint8_t *data, size_t data_len,
			      uint8_t *hash, size_t hash_size, size_t *hash_len)
{
	if (!hash || !hash_len || (data_len > 0 && !data)) return PSA_ERROR_INVALID_ARGUMENT;
	if (alg == PSA_ALG_SHA_256) {
		if (hash_size < 32u) return PSA_ERROR_INVALID_ARGUMENT;
		if (hal_crypto_sha256(data, data_len, hash) != 0) return PSA_ERROR_GENERIC_ERROR;
		*hash_len = 32u;
		return PSA_SUCCESS;
	}
	if (alg == PSA_ALG_SHA_512) {
		if (hash_size < 64u) return PSA_ERROR_INVALID_ARGUMENT;
		if (hal_crypto_sha512(data, data_len, hash) != 0) return PSA_ERROR_GENERIC_ERROR;
		*hash_len = 64u;
		return PSA_SUCCESS;
	}
	return PSA_ERROR_NOT_SUPPORTED;
}

psa_status_t psa_generate_random(uint8_t *out, size_t size)
{
	if (!out && size > 0) return PSA_ERROR_INVALID_ARGUMENT;
	if (s_has_det_entropy && size == 32u) {
		memcpy(out, s_det_entropy, 32);
		secure_zero(s_det_entropy, sizeof(s_det_entropy));
		s_has_det_entropy = false;
		return PSA_SUCCESS;
	}
	return hal_crypto_random(out, size) == 0 ? PSA_SUCCESS : PSA_ERROR_GENERIC_ERROR;
}

/* ---- Standalone Pure C RIPEMD-160 (Dobbertin, Bosselaers, Preneel 1996) ----
 * Avoids OpenSSL 3 legacy provider dependency completely on macOS / Linux / Docker.
 */

static uint32_t rol32(uint32_t x, unsigned n)
{
	return (x << n) | (x >> (32u - n));
}

static uint32_t rmd_f(unsigned j, uint32_t x, uint32_t y, uint32_t z)
{
	if (j < 16u) return x ^ y ^ z;
	if (j < 32u) return (x & y) | (~x & z);
	if (j < 48u) return (x | ~y) ^ z;
	if (j < 64u) return (x & z) | (y & ~z);
	return x ^ (y | ~z);
}

static void ripemd160_compress(uint32_t state[5], const uint8_t block[64])
{
	static const uint8_t rl[80] = {
		0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15,
		7, 4, 13, 1, 10, 6, 15, 3, 12, 0, 9, 5, 2, 14, 11, 8,
		3, 10, 14, 4, 9, 15, 8, 1, 2, 7, 0, 6, 13, 11, 5, 12,
		1, 9, 11, 10, 0, 8, 12, 4, 13, 3, 7, 15, 14, 5, 6, 2,
		4, 0, 5, 9, 7, 12, 2, 10, 14, 1, 3, 8, 11, 6, 15, 13,
	};
	static const uint8_t rr[80] = {
		5, 14, 7, 0, 9, 2, 11, 4, 13, 6, 15, 8, 1, 10, 3, 12,
		6, 11, 3, 7, 0, 13, 5, 10, 14, 15, 8, 12, 4, 9, 1, 2,
		15, 5, 1, 3, 7, 14, 6, 9, 11, 8, 12, 2, 10, 0, 4, 13,
		8, 6, 4, 1, 3, 11, 15, 0, 5, 12, 2, 13, 9, 7, 10, 14,
		12, 15, 10, 4, 1, 5, 8, 7, 6, 2, 13, 14, 0, 3, 9, 11,
	};
	static const uint8_t sl[80] = {
		11, 14, 15, 12, 5, 8, 7, 9, 11, 13, 14, 15, 6, 7, 9, 8,
		7, 6, 8, 13, 11, 9, 7, 15, 7, 12, 15, 9, 11, 7, 13, 12,
		11, 13, 6, 7, 14, 9, 13, 15, 14, 8, 13, 6, 5, 12, 7, 5,
		11, 12, 14, 15, 14, 15, 9, 8, 9, 14, 5, 6, 8, 6, 5, 12,
		9, 15, 5, 11, 6, 8, 13, 12, 5, 12, 13, 14, 11, 8, 5, 6,
	};
	static const uint8_t sr[80] = {
		8, 9, 9, 11, 13, 15, 15, 5, 7, 7, 8, 11, 14, 14, 12, 6,
		9, 13, 15, 7, 12, 8, 9, 11, 7, 7, 12, 7, 6, 15, 13, 11,
		9, 7, 15, 11, 8, 6, 6, 14, 12, 13, 5, 14, 13, 13, 7, 5,
		15, 5, 8, 11, 14, 14, 6, 14, 6, 9, 12, 9, 12, 5, 15, 8,
		8, 5, 12, 9, 12, 5, 14, 6, 8, 13, 6, 5, 15, 13, 11, 11,
	};
	static const uint32_t kl[5] = {
		UINT32_C(0x00000000), UINT32_C(0x5a827999), UINT32_C(0x6ed9eba1),
		UINT32_C(0x8f1bbcdc), UINT32_C(0xa953fd4e),
	};
	static const uint32_t kr[5] = {
		UINT32_C(0x50a28be6), UINT32_C(0x5c4dd124), UINT32_C(0x6d703ef3),
		UINT32_C(0x7a6d76e9), UINT32_C(0x00000000),
	};

	uint32_t x[16];
	for (unsigned i = 0; i < 16u; ++i) {
		x[i] = (uint32_t)block[4u * i] |
		       ((uint32_t)block[4u * i + 1u] << 8) |
		       ((uint32_t)block[4u * i + 2u] << 16) |
		       ((uint32_t)block[4u * i + 3u] << 24);
	}

	uint32_t al = state[0], bl = state[1], cl = state[2], dl = state[3], el = state[4];
	uint32_t ar = state[0], br = state[1], cr = state[2], dr = state[3], er = state[4];

	for (unsigned j = 0; j < 80u; ++j) {
		uint32_t tl = rol32(al + rmd_f(j, bl, cl, dl) + x[rl[j]] + kl[j / 16u], sl[j]) + el;
		al = el;
		el = dl;
		dl = rol32(cl, 10u);
		cl = bl;
		bl = tl;

		uint32_t tr = rol32(ar + rmd_f(79u - j, br, cr, dr) + x[rr[j]] + kr[j / 16u], sr[j]) + er;
		ar = er;
		er = dr;
		dr = rol32(cr, 10u);
		cr = br;
		br = tr;
	}

	uint32_t t = state[1] + cl + dr;
	state[1] = state[2] + dl + er;
	state[2] = state[3] + el + ar;
	state[3] = state[4] + al + br;
	state[4] = state[0] + bl + cr;
	state[0] = t;
}

int device_ripemd160(const uint8_t *data, size_t len, uint8_t out[20])
{
	if (!out || (len > 0 && !data)) return -1;

	uint32_t state[5] = {
		UINT32_C(0x67452301), UINT32_C(0xefcdab89), UINT32_C(0x98badcfe),
		UINT32_C(0x10325476), UINT32_C(0xc3d2e1f0),
	};

	size_t off = 0;
	while (len - off >= 64u) {
		ripemd160_compress(state, data + off);
		off += 64u;
	}

	uint8_t tail[128];
	memset(tail, 0, sizeof(tail));
	size_t rem = len - off;
	if (rem > 0) memcpy(tail, data + off, rem);
	tail[rem] = 0x80u;

	size_t pad_len = rem < 56u ? 64u : 128u;
	uint64_t bit_len = (uint64_t)len * UINT64_C(8);
	for (unsigned i = 0; i < 8u; ++i) {
		tail[pad_len - 8u + i] = (uint8_t)((bit_len >> (i * 8u)) & 0xffu);
	}

	ripemd160_compress(state, tail);
	if (pad_len == 128u) ripemd160_compress(state, tail + 64u);

	for (unsigned i = 0; i < 5u; ++i) {
		out[4u * i] = (uint8_t)(state[i] & 0xffu);
		out[4u * i + 1u] = (uint8_t)((state[i] >> 8) & 0xffu);
		out[4u * i + 2u] = (uint8_t)((state[i] >> 16) & 0xffu);
		out[4u * i + 3u] = (uint8_t)((state[i] >> 24) & 0xffu);
	}
	return 0;
}
