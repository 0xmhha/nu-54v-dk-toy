#include "device_spending_hd.h"

#include <psa/crypto.h>
#include <psa/internal_trusted_storage.h>
#include <string.h>

#include "nu54_bip39.h"
#include "nu54_hd.h"
#include "nu54_sig.h"

#if defined(CONFIG_SECURE_STORAGE)
#include <zephyr/sys/util_macro.h>
#include <zephyr/toolchain.h>
/* The seed is the wallet. Zephyr's ITS must seal it with a key derived from this board's HUK, so a
 * copy of the flash is no copy of the wallet. */
BUILD_ASSERT(IS_ENABLED(CONFIG_SECURE_STORAGE_ITS_TRANSFORM_AEAD_KEY_PROVIDER_HUK_LIBRARY),
	     "The spending seed must be sealed to this board's HUK");
#endif

#define SEED_UID ((psa_storage_uid_t)0x5573)
#define ACCOUNTS_UID ((psa_storage_uid_t)0x5574)
#define LEGACY_KEY ((psa_key_id_t)0x54b2) /* the single wallet key of earlier spending firmware */
#define ENTROPY_SIZE 32                     /* 24 words */

int device_ripemd160(const uint8_t *, size_t, uint8_t [20]);

static void erase(void *data, size_t length)
{
	volatile uint8_t *bytes = data;
	while (length--) *bytes++ = 0;
}

static bool gone(psa_status_t status)
{
	return status == PSA_SUCCESS || status == PSA_ERROR_DOES_NOT_EXIST || status == PSA_ERROR_INVALID_HANDLE;
}

static bool missing(psa_storage_uid_t uid)
{
	struct psa_storage_info_t info;
	return psa_its_get_info(uid, &info) == PSA_ERROR_DOES_NOT_EXIST;
}

/* 1 absent, 0 read with exactly `size` bytes, -1 failure. A failure is never taken for absence. */
static int load(psa_storage_uid_t uid, void *data, size_t size)
{
	struct psa_storage_info_t info;
	size_t used;
	psa_status_t status = psa_its_get_info(uid, &info);
	if (status == PSA_ERROR_DOES_NOT_EXIST) return 1;
	if (status != PSA_SUCCESS || info.size != size) return -1;
	return psa_its_get(uid, 0, size, data, &used) == PSA_SUCCESS && used == size ? 0 : -1;
}

static int sha256(const uint8_t *data, size_t length, uint8_t *digest)
{
	size_t used;
	return psa_hash_compute(PSA_ALG_SHA_256, data, length, digest, 32, &used) == PSA_SUCCESS && used == 32 ? 0 : -1;
}

static int ripemd160(const uint8_t *data, size_t length, uint8_t *digest)
{
	return device_ripemd160(data, length, digest) ? -1 : 0;
}

static const nu54_spend_hashes hashes = {sha256, ripemd160};

static int import_hmac(const uint8_t *key, size_t length, psa_key_id_t *handle)
{
	psa_key_attributes_t attrs = PSA_KEY_ATTRIBUTES_INIT;
	psa_set_key_type(&attrs, PSA_KEY_TYPE_HMAC);
	psa_set_key_algorithm(&attrs, PSA_ALG_HMAC(PSA_ALG_SHA_512));
	psa_set_key_usage_flags(&attrs, PSA_KEY_USAGE_SIGN_MESSAGE);
	psa_status_t status = psa_import_key(&attrs, key, length, handle);
	psa_reset_key_attributes(&attrs);
	return status == PSA_SUCCESS ? 0 : -1;
}

static int mac(psa_key_id_t handle, const uint8_t *data, size_t length, uint8_t digest[64])
{
	size_t used;
	return psa_mac_compute(handle, PSA_ALG_HMAC(PSA_ALG_SHA_512), data, length, digest, 64, &used) == PSA_SUCCESS &&
	       used == 64 ? 0 : -1;
}

/* BIP-32: a new HMAC key each step (the chain code), destroyed right after. */
static int hmac_sha512(const uint8_t *key, size_t length, const uint8_t *data, size_t size, uint8_t digest[64])
{
	psa_key_id_t handle;
	if (import_hmac(key, length, &handle)) return -1;
	int result = mac(handle, data, size, digest);
	return psa_destroy_key(handle) == PSA_SUCCESS ? result : -1;
}

/* BIP-39: one key, the sentence, for all 2048 rounds. */
static int sentence_prf(void *context, const uint8_t *data, size_t length, uint8_t digest[64])
{
	return mac(*(psa_key_id_t *)context, data, length, digest);
}

static int make_seed(uint8_t seed[NU54_BIP39_SEED_SIZE])
{
	uint8_t entropy[ENTROPY_SIZE], key[64];
	char sentence[NU54_BIP39_SENTENCE_MAX];
	size_t length = 0;
	psa_key_id_t handle = PSA_KEY_ID_NULL;
	int result = -1;
	if (psa_generate_random(entropy, sizeof(entropy)) != PSA_SUCCESS ||
	    nu54_bip39_sentence(entropy, sizeof(entropy), sha256, sentence, sizeof(sentence), &length)) goto done;
	/* HMAC takes a key longer than its block as the hash of it (RFC 2104). A 24-word sentence may
	 * be longer than SHA-512's 128 bytes, and not every driver takes such a key. */
	const uint8_t *material = (const uint8_t *)sentence;
	size_t material_length = length, used;
	if (length > 128) {
		if (psa_hash_compute(PSA_ALG_SHA_512, material, length, key, sizeof(key), &used) != PSA_SUCCESS ||
		    used != sizeof(key)) goto done;
		material = key;
		material_length = sizeof(key);
	}
	if (import_hmac(material, material_length, &handle)) goto done;
	result = nu54_bip39_seed("", sentence_prf, &handle, seed);
done:
	if (handle != PSA_KEY_ID_NULL && psa_destroy_key(handle) != PSA_SUCCESS) result = -1;
	erase(entropy, sizeof(entropy));
	erase(key, sizeof(key));
	erase(sentence, sizeof(sentence));
	if (result) erase(seed, NU54_BIP39_SEED_SIZE);
	return result;
}

static int blinding(uint8_t out[32])
{
	return psa_generate_random(out, 32) == PSA_SUCCESS ? 0 : -1;
}

/* The public key and the address hash of one account of `seed`. */
static int derive(const uint8_t seed[NU54_BIP39_SEED_SIZE], uint8_t chain, uint32_t index,
		  uint8_t public_key[33], uint8_t hash[20])
{
	uint32_t path[NU54_SPEND_PATH_DEPTH];
	uint8_t blind[32];
	int result = nu54_spend_path(chain, index, path) || blinding(blind) ||
		     nu54_hd_bip32_public_from(seed, NU54_BIP39_SEED_SIZE, blind, hmac_sha512, path,
					       NU54_SPEND_PATH_DEPTH, public_key) ||
		     nu54_spend_account_hash(nu54_spend_chain_get(chain), public_key, &hashes, hash) ? -1 : 0;
	erase(blind, sizeof(blind));
	return result;
}

static int sign_with(const uint8_t seed[NU54_BIP39_SEED_SIZE], uint8_t chain, uint32_t index,
		     const uint8_t public_key[33], const uint8_t digest[32], uint8_t signature[64])
{
	uint32_t path[NU54_SPEND_PATH_DEPTH];
	uint8_t blind[32];
	int result = nu54_spend_path(chain, index, path) || blinding(blind) ||
		     nu54_hd_bip32_sign_from(seed, NU54_BIP39_SEED_SIZE, blind, hmac_sha512, path, NU54_SPEND_PATH_DEPTH,
					     public_key, digest, signature) ? -1 : 0;
	erase(blind, sizeof(blind));
	return result;
}

static int read_accounts(nu54_spend_accounts *accounts)
{
	uint8_t raw[NU54_SPEND_ACCOUNTS_RECORD_SIZE];
	return load(ACCOUNTS_UID, raw, sizeof(raw)) || nu54_spend_accounts_read(raw, accounts) ? -1 : 0;
}

static int write_accounts(const nu54_spend_accounts *accounts)
{
	uint8_t raw[NU54_SPEND_ACCOUNTS_RECORD_SIZE];
	nu54_spend_accounts_write(accounts, raw);
	return psa_its_set(ACCOUNTS_UID, sizeof(raw), raw, PSA_STORAGE_FLAG_NONE) == PSA_SUCCESS ? 0 : -1;
}

int device_spending_hd_open(uint8_t address[20])
{
	uint8_t seed[NU54_BIP39_SEED_SIZE], public_key[33];
	nu54_spend_accounts accounts;
	int found = load(SEED_UID, seed, sizeof(seed));
	if (found) return found;
	int result = read_accounts(&accounts) ||
		     derive(seed, NU54_SPEND_CHAIN_STABLENET, 0, public_key, address) ? -1 : 0;
	erase(seed, sizeof(seed));
	return result;
}

int device_spending_hd_create(void)
{
	uint8_t seed[NU54_BIP39_SEED_SIZE];
	nu54_spend_accounts accounts;
	nu54_spend_accounts_first(&accounts);
	/* Seed first, list second: a list without a seed cannot occur, and either one alone is left
	 * only by a registration that did not complete, which the next start removes. */
	int result = !missing(SEED_UID) || make_seed(seed) ||
		     psa_its_set(SEED_UID, sizeof(seed), seed, PSA_STORAGE_FLAG_NONE) != PSA_SUCCESS ||
		     write_accounts(&accounts) ? -1 : 0;
	erase(seed, sizeof(seed));
	return result;
}

bool device_spending_hd_destroy(void)
{
	/* Each goes even when an earlier one failed. */
	const bool list = gone(psa_its_remove(ACCOUNTS_UID)), seed = gone(psa_its_remove(SEED_UID)),
		   legacy = gone(psa_destroy_key(LEGACY_KEY));
	return list && seed && legacy;
}

bool device_spending_hd_absent(void)
{
	psa_key_attributes_t attrs = PSA_KEY_ATTRIBUTES_INIT;
	psa_status_t status = psa_get_key_attributes(LEGACY_KEY, &attrs);
	psa_reset_key_attributes(&attrs);
	return missing(SEED_UID) && missing(ACCOUNTS_UID) &&
	       (status == PSA_ERROR_DOES_NOT_EXIST || status == PSA_ERROR_INVALID_HANDLE);
}

int device_spending_hd_sign(const uint8_t address[20], const uint8_t digest[32], uint8_t signature[64])
{
	uint8_t seed[NU54_BIP39_SEED_SIZE], public_key[33], actual[20];
	int result = load(SEED_UID, seed, sizeof(seed)) ||
		     derive(seed, NU54_SPEND_CHAIN_STABLENET, 0, public_key, actual) ||
		     memcmp(actual, address, sizeof(actual)) ||
		     sign_with(seed, NU54_SPEND_CHAIN_STABLENET, 0, public_key, digest, signature) ? -1 : 0;
	erase(seed, sizeof(seed));
	return result;
}

int device_spending_hd_chains(uint8_t out[NU54_SPEND_CHAINS_REPLY_SIZE], uint8_t op)
{
	nu54_spend_accounts accounts;
	if (read_accounts(&accounts)) return -1;
	nu54_spend_chains_reply(&accounts, op, out);
	return 0;
}

int device_spending_hd_accounts(uint8_t op, uint8_t *out, size_t size, size_t *used)
{
	uint8_t seed[NU54_BIP39_SEED_SIZE], public_key[33], hash[20];
	nu54_spend_accounts accounts;
	size_t at = 2;
	int result = -1;
	if (!out || !used || size < 2 || read_accounts(&accounts) || load(SEED_UID, seed, sizeof(seed))) return -1;
	out[0] = op;
	out[1] = 0;
	for (uint8_t chain = 1; chain <= NU54_SPEND_CHAINS; ++chain)
		for (uint32_t index = 0; index < accounts.counts[chain - 1]; ++index) {
			if (at + NU54_SPEND_ENTRY_SIZE > size || derive(seed, chain, index, public_key, hash)) goto done;
			nu54_spend_entry(chain, index, public_key, hash, out + at);
			at += NU54_SPEND_ENTRY_SIZE;
			out[1]++;
		}
	*used = at;
	result = 0;
done:
	erase(seed, sizeof(seed));
	return result;
}

int device_spending_hd_check(uint8_t chain, uint32_t index)
{
	nu54_spend_accounts accounts;
	return read_accounts(&accounts) ? -1 : nu54_spend_accounts_add(&accounts, chain, index);
}

int device_spending_hd_add(uint8_t chain, uint32_t index, uint8_t entry[NU54_SPEND_ENTRY_SIZE])
{
	uint8_t seed[NU54_BIP39_SEED_SIZE], public_key[33], hash[20];
	nu54_spend_accounts accounts;
	int added = read_accounts(&accounts) ? -1 : nu54_spend_accounts_add(&accounts, chain, index);
	/* The key is derived before the list grows, so a listed account always has an entry. One
	 * write of the whole list: a power cut leaves it before or after. */
	int result = added < 0 || load(SEED_UID, seed, sizeof(seed)) || derive(seed, chain, index, public_key, hash) ||
		     (added == 0 && write_accounts(&accounts)) ? -1 : 0;
	erase(seed, sizeof(seed));
	if (!result) nu54_spend_entry(chain, index, public_key, hash, entry);
	return result;
}

int device_spending_hd_prove(uint8_t chain, uint32_t index, const uint8_t challenge[32],
			     uint8_t entry[NU54_SPEND_ENTRY_SIZE], uint8_t signature[65])
{
	uint8_t seed[NU54_BIP39_SEED_SIZE], public_key[33], hash[20], evm[20], digest[32], raw[64];
	nu54_spend_accounts accounts;
	const nu54_spend_chain *spec = nu54_spend_chain_get(chain);
	if (!spec || read_accounts(&accounts) || !nu54_spend_accounts_has(&accounts, chain, index)) return -1;
	/* v is found from the key's EVM address for every chain; a Bitcoin verifier takes 39 + v - 27. */
	int result = load(SEED_UID, seed, sizeof(seed)) || derive(seed, chain, index, public_key, hash) ||
		     nu54_spend_proof_digest(spec, hash, challenge, sha256, digest) ||
		     sign_with(seed, chain, index, public_key, digest, raw) || nu54_spend_evm_address(public_key, evm) ||
		     nu54_sig_finish(digest, raw, evm, signature) != NU54_SIG_OK ? -1 : 0;
	erase(seed, sizeof(seed));
	erase(raw, sizeof(raw));
	if (!result) nu54_spend_entry(chain, index, public_key, hash, entry);
	return result;
}

int device_spending_hd_derive_account(uint8_t chain, uint32_t index, uint8_t public_key[33], uint8_t hash[20])
{
	uint8_t seed[NU54_BIP39_SEED_SIZE];
	nu54_spend_accounts accounts;
	if (!public_key || !hash || read_accounts(&accounts) || !nu54_spend_accounts_has(&accounts, chain, index))
		return -1;
	int result = load(SEED_UID, seed, sizeof(seed)) || derive(seed, chain, index, public_key, hash) ? -1 : 0;
	erase(seed, sizeof(seed));
	return result;
}

int device_spending_hd_sign_account(uint8_t chain, uint32_t index, const uint8_t digest[32],
				    uint8_t public_key[33], uint8_t hash[20], uint8_t signature[64])
{
	uint8_t seed[NU54_BIP39_SEED_SIZE];
	nu54_spend_accounts accounts;
	if (!digest || !public_key || !hash || !signature || read_accounts(&accounts) ||
	    !nu54_spend_accounts_has(&accounts, chain, index))
		return -1;
	int result = load(SEED_UID, seed, sizeof(seed)) || derive(seed, chain, index, public_key, hash) ||
		     sign_with(seed, chain, index, public_key, digest, signature) ? -1 : 0;
	erase(seed, sizeof(seed));
	return result;
}

int device_spending_hd_btc_derive(uint32_t branch, uint32_t index, uint8_t public_key[33], uint8_t hash[20])
{
	uint8_t seed[NU54_BIP39_SEED_SIZE], blind[32];
	uint32_t path[NU54_SPEND_PATH_DEPTH];
	nu54_spend_accounts accounts;
	const nu54_spend_chain *btc = nu54_spend_chain_get(NU54_SPEND_CHAIN_BITCOIN_TESTNET);
	if (!public_key || !hash || !btc || read_accounts(&accounts)) return -1;
	if (branch == 0u && !nu54_spend_accounts_has(&accounts, NU54_SPEND_CHAIN_BITCOIN_TESTNET, index)) return -1;
	if (branch > 1u || index >= NU54_SPEND_CHAIN_ACCOUNTS) return -1;
	int result = nu54_spend_btc_path(branch, index, path) || load(SEED_UID, seed, sizeof(seed)) ||
		     blinding(blind) ||
		     nu54_hd_bip32_public_from(seed, NU54_BIP39_SEED_SIZE, blind, hmac_sha512, path,
					       NU54_SPEND_PATH_DEPTH, public_key) ||
		     nu54_spend_account_hash(btc, public_key, &hashes, hash) ? -1 : 0;
	erase(seed, sizeof(seed));
	erase(blind, sizeof(blind));
	return result;
}

int device_spending_hd_btc_sign(uint32_t branch, uint32_t index, const uint8_t expected_pubkey[33],
				const uint8_t digest[32], uint8_t signature[64])
{
	uint8_t seed[NU54_BIP39_SEED_SIZE], blind[32];
	uint32_t path[NU54_SPEND_PATH_DEPTH];
	nu54_spend_accounts accounts;
	if (!expected_pubkey || !digest || !signature || read_accounts(&accounts)) return -1;
	if (branch == 0u && !nu54_spend_accounts_has(&accounts, NU54_SPEND_CHAIN_BITCOIN_TESTNET, index)) return -1;
	if (branch > 1u || index >= NU54_SPEND_CHAIN_ACCOUNTS) return -1;
	int result = nu54_spend_btc_path(branch, index, path) || load(SEED_UID, seed, sizeof(seed)) ||
		     blinding(blind) ||
		     nu54_hd_bip32_sign_from(seed, NU54_BIP39_SEED_SIZE, blind, hmac_sha512, path,
					     NU54_SPEND_PATH_DEPTH, expected_pubkey, digest, signature) ? -1 : 0;
	erase(seed, sizeof(seed));
	erase(blind, sizeof(blind));
	return result;
}

int device_spending_hd_seed_digest(uint8_t digest[32])
{
	uint8_t seed[NU54_BIP39_SEED_SIZE];
	if (!digest) return -1;
	int result = load(SEED_UID, seed, sizeof(seed)) || sha256(seed, sizeof(seed), digest) ? -1 : 0;
	erase(seed, sizeof(seed));
	return result;
}
