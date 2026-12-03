/* PSA Crypto API shim for host-native NU-54V-DK C-HAL simulator.
 * Implemented by hal/hal_psa_crypto.c over OpenSSL 3 libcrypto + pure C RIPEMD-160.
 */
#ifndef NU54_SIM_PSA_CRYPTO_H
#define NU54_SIM_PSA_CRYPTO_H

#include <stddef.h>
#include <stdint.h>

typedef int psa_status_t;
typedef uint32_t psa_key_id_t;
typedef uint32_t psa_algorithm_t;
typedef uint32_t psa_key_type_t;
typedef uint32_t psa_key_usage_t;
typedef uint32_t psa_key_lifetime_t;

typedef struct {
	psa_key_id_t id;
	psa_key_lifetime_t lifetime;
	psa_key_type_t type;
	size_t bits;
	psa_key_usage_t usage;
	psa_algorithm_t algorithm;
} psa_key_attributes_t;

#define PSA_KEY_ATTRIBUTES_INIT {0, 0, 0, 0, 0, 0}

#define PSA_SUCCESS               0
#define PSA_ERROR_GENERIC_ERROR   (-132)
#define PSA_ERROR_NOT_SUPPORTED   (-134)
#define PSA_ERROR_INVALID_ARGUMENT (-135)
#define PSA_ERROR_INVALID_HANDLE  (-136)
#define PSA_ERROR_ALREADY_EXISTS  (-139)
#define PSA_ERROR_DOES_NOT_EXIST  (-140)
#define PSA_ERROR_STORAGE_FAILURE (-146)
#define PSA_ERROR_INVALID_SIGNATURE (-149)

#define PSA_KEY_ID_NULL 0u

#define PSA_ALG_SHA_256 1u
#define PSA_ALG_SHA_512 64u
#define PSA_ALG_HMAC(hash) (2u | (hash))
#define PSA_ALG_DETERMINISTIC_ECDSA(hash) (4u | (hash))
#define PSA_ALG_PURE_EDDSA 0x06000800u

#define PSA_ECC_FAMILY_SECP_K1 1u
#define PSA_ECC_FAMILY_TWISTED_EDWARDS 2u
#define PSA_KEY_TYPE_ECC_KEY_PAIR(family) (16u | (family))
#define PSA_KEY_TYPE_HMAC 32u

#define PSA_KEY_LIFETIME_VOLATILE   0u
#define PSA_KEY_LIFETIME_PERSISTENT 1u

#define PSA_KEY_USAGE_EXPORT         1u
#define PSA_KEY_USAGE_COPY           2u
#define PSA_KEY_USAGE_SIGN_HASH      4u
#define PSA_KEY_USAGE_SIGN_MESSAGE   8u
#define PSA_KEY_USAGE_VERIFY_MESSAGE 16u

#define psa_set_key_id(a, v)          ((a)->id = (v))
#define psa_set_key_lifetime(a, v)    ((a)->lifetime = (v))
#define psa_set_key_type(a, v)        ((a)->type = (v))
#define psa_set_key_bits(a, v)        ((a)->bits = (v))
#define psa_set_key_usage_flags(a, v) ((a)->usage = (v))
#define psa_set_key_algorithm(a, v)   ((a)->algorithm = (v))

#define psa_get_key_lifetime(a)       ((a)->lifetime)
#define psa_get_key_type(a)           ((a)->type)
#define psa_get_key_bits(a)           ((a)->bits)
#define psa_get_key_usage_flags(a)    ((a)->usage)
#define psa_get_key_algorithm(a)      ((a)->algorithm)
#define psa_reset_key_attributes(a)   ((void)(a))

psa_status_t psa_crypto_init(void);
psa_status_t psa_get_key_attributes(psa_key_id_t id, psa_key_attributes_t *attrs);
psa_status_t psa_generate_key(const psa_key_attributes_t *attrs, psa_key_id_t *id);
psa_status_t psa_destroy_key(psa_key_id_t id);
psa_status_t psa_export_public_key(psa_key_id_t id, uint8_t *out, size_t size, size_t *used);
psa_status_t psa_sign_hash(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *hash, size_t hash_len,
			   uint8_t *sig, size_t sig_size, size_t *sig_len);
psa_status_t psa_mac_compute(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *data, size_t data_len,
			     uint8_t *mac, size_t mac_size, size_t *mac_len);
psa_status_t psa_mac_verify(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *data, size_t data_len,
			    const uint8_t *mac, size_t mac_len);
psa_status_t psa_import_key(const psa_key_attributes_t *attrs, const uint8_t *data, size_t data_len,
			    psa_key_id_t *id);
psa_status_t psa_hash_compute(psa_algorithm_t alg, const uint8_t *data, size_t data_len,
			      uint8_t *hash, size_t hash_size, size_t *hash_len);
psa_status_t psa_generate_random(uint8_t *out, size_t size);

#endif /* NU54_SIM_PSA_CRYPTO_H */
