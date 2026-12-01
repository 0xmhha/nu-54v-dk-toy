/* PSA's random bytes, hashes and HMAC keys for the spending wallet's seed on the host board, by OpenSSL
 * (see seed_host.h). An HMAC key lives only from its import to its destruction, as on the board. */
#include "seed_host.h"

#include <assert.h>
#include <stdbool.h>
#include <openssl/evp.h>
#include <openssl/hmac.h>
#include <openssl/rand.h>
#include <string.h>

#define HMAC_HANDLE 0x7000u

static struct {bool used; uint8_t bytes[128]; size_t length;} keys[4];

psa_status_t seed_import_key(const psa_key_attributes_t *attributes, const uint8_t *data, size_t length, psa_key_id_t *id)
{
	assert(attributes->type == PSA_KEY_TYPE_HMAC && length <= sizeof(keys[0].bytes));
	for (unsigned i = 0; i < 4; ++i)
		if (!keys[i].used) {
			keys[i].used = true;
			keys[i].length = length;
			memcpy(keys[i].bytes, data, length);
			*id = HMAC_HANDLE + i;
			return PSA_SUCCESS;
		}
	return PSA_ERROR_GENERIC_ERROR;
}

#undef psa_destroy_key
psa_status_t seed_destroy_key(psa_key_id_t id)
{
	if (id >= HMAC_HANDLE && id < HMAC_HANDLE + 4 && keys[id - HMAC_HANDLE].used) {
		memset(&keys[id - HMAC_HANDLE], 0, sizeof(keys[0]));
		return PSA_SUCCESS;
	}
	return psa_destroy_key(id); /* the single key of earlier firmware: board_host.c keeps it */
}

psa_status_t seed_mac_compute(psa_key_id_t id, psa_algorithm_t algorithm, const uint8_t *data, size_t length,
			      uint8_t *out, size_t size, size_t *used)
{
	unsigned int written = 0;
	(void)algorithm;
	if (id < HMAC_HANDLE || id >= HMAC_HANDLE + 4 || !keys[id - HMAC_HANDLE].used || size < 64)
		return PSA_ERROR_INVALID_HANDLE;
	if (!HMAC(EVP_sha512(), keys[id - HMAC_HANDLE].bytes, (int)keys[id - HMAC_HANDLE].length, data, length, out,
		  &written) || written != 64) return PSA_ERROR_GENERIC_ERROR;
	*used = 64;
	return PSA_SUCCESS;
}

psa_status_t seed_hash_compute(psa_algorithm_t algorithm, const uint8_t *data, size_t length, uint8_t *out, size_t size,
			       size_t *used)
{
	const EVP_MD *md = algorithm == PSA_ALG_SHA_256 ? EVP_sha256() : algorithm == PSA_ALG_SHA_512 ? EVP_sha512() : NULL;
	unsigned int written = 0;
	if (!md || size < (size_t)EVP_MD_get_size(md) || EVP_Digest(data, length, out, &written, md, NULL) != 1)
		return PSA_ERROR_GENERIC_ERROR;
	*used = written;
	return PSA_SUCCESS;
}

psa_status_t seed_generate_random(uint8_t *out, size_t length)
{
	return RAND_bytes(out, (int)length) == 1 ? PSA_SUCCESS : PSA_ERROR_GENERIC_ERROR;
}

int device_ripemd160(const uint8_t *data, size_t length, uint8_t out[20])
{
	unsigned int written = 0;
	return EVP_Digest(data, length, out, &written, EVP_ripemd160(), NULL) == 1 && written == 20 ? 0 : -1;
}
