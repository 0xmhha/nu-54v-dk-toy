/* The spending wallet's seed and accounts: the board's own code (device_spending.c with
 * CONFIG_NU54_SPENDING_HD, device_spending_hd.c, device_order.c and the core) over a fake flash that
 * loses power at every write, with OpenSSL in place of the platform's hashes and MAC.
 *
 * With --vectors it prints the sentence, the seed, the accounts and their proofs of a fixed test
 * entropy for the independent oracle (spend_accounts_vectors.go). */
#define _GNU_SOURCE /* memmem */
#include "device_order.h"
#include "device_spending.h"
#include "device_spending_hd.h"
#include "device_vault.h"
#include "nu54_bip39.h"
#include "nu54_keccak.h"
#include "nu54_order.h"
#include "nu54_sig.h"
#include "nu54_spend_accounts.h"

#include <psa/crypto.h>
#include <psa/internal_trusted_storage.h>

#include <openssl/evp.h>
#include <openssl/hmac.h>
#include <secp256k1.h>
#include <secp256k1_recovery.h>

#include <assert.h>
#include <setjmp.h>
#include <stdio.h>
#include <string.h>

#define SEED_UID 0x5573
#define ACCOUNTS_UID 0x5574
#define ADDRESS_UID 0x5571
#define RESET_UID 0x5570
#define RETURN_UID 0x5572
#define PIN_UID 0x5553       /* what the PIN stub writes and removes */
#define GRANT_UID 0x5480     /* what the grant stub writes and removes */
#define LEGACY_KEY 0x54b2

/* ---- flash and persistent keys; a write either happened or did not when the power goes ---- */
struct item {uint64_t uid; size_t size; uint8_t data[160];};
struct key {psa_key_attributes_t attrs;};
struct flash {struct item items[64]; struct key keys[4];};
static struct flash flash;
static int writes_left = -1; /* -1: power stays on */
static bool power_after;     /* the write lands and then the power goes */
static jmp_buf power;

static bool cut(void)
{
	if (writes_left < 0) return false;
	if (writes_left-- > 0) return false;
	writes_left = -1;
	return true;
}

#define WRITE(action) do { \
		bool dies = cut(); \
		if (dies && !power_after) longjmp(power, 1); \
		action; \
		if (dies) longjmp(power, 1); \
	} while (0)

static struct item *item(uint64_t uid)
{
	for (size_t i = 0; i < 64; ++i)
		if (flash.items[i].uid == uid) return &flash.items[i];
	return NULL;
}

static struct key *persistent(psa_key_id_t id)
{
	for (size_t i = 0; i < 4; ++i)
		if (id && flash.keys[i].attrs.id == id) return &flash.keys[i];
	return NULL;
}

psa_status_t psa_its_get_info(psa_storage_uid_t uid, struct psa_storage_info_t *info)
{
	struct item *found = item(uid);
	if (!found) return PSA_ERROR_DOES_NOT_EXIST;
	info->size = found->size;
	return PSA_SUCCESS;
}
psa_status_t psa_its_get(psa_storage_uid_t uid, size_t offset, size_t size, void *data, size_t *used)
{
	struct item *found = item(uid);
	assert(!offset);
	if (!found) return PSA_ERROR_DOES_NOT_EXIST;
	*used = size < found->size ? size : found->size;
	memcpy(data, found->data, *used);
	return PSA_SUCCESS;
}
psa_status_t psa_its_set(psa_storage_uid_t uid, size_t size, const void *data, uint32_t flags)
{
	assert(!flags && uid && size <= 160);
	struct item *slot = item(uid);
	for (size_t i = 0; !slot && i < 64; ++i)
		if (!flash.items[i].uid) slot = &flash.items[i];
	assert(slot);
	WRITE(slot->uid = uid; slot->size = size; memcpy(slot->data, data, size));
	return PSA_SUCCESS;
}
psa_status_t psa_its_remove(psa_storage_uid_t uid)
{
	struct item *found = item(uid);
	if (!found) return PSA_ERROR_DOES_NOT_EXIST;
	WRITE(memset(found, 0, sizeof(*found)));
	return PSA_SUCCESS;
}

/* ---- volatile HMAC keys: none may outlive the call that imported it ---- */
struct volatile_key {bool used; uint8_t bytes[128]; size_t length;};
static struct volatile_key handles[4];
static unsigned imported, longest_key;

static unsigned live_handles(void)
{
	unsigned live = 0;
	for (size_t i = 0; i < 4; ++i) live += handles[i].used;
	return live;
}

psa_status_t psa_import_key(const psa_key_attributes_t *attrs, const uint8_t *data, size_t length, psa_key_id_t *id)
{
	assert(attrs->type == PSA_KEY_TYPE_HMAC && !attrs->id);
	/* A driver need not take an HMAC key longer than SHA-512's block: the board hashes it first. */
	if (length > 128) return PSA_ERROR_GENERIC_ERROR;
	for (size_t i = 0; i < 4; ++i)
		if (!handles[i].used) {
			handles[i] = (struct volatile_key){.used = true, .length = length};
			memcpy(handles[i].bytes, data, length);
			*id = 0x1000 + (psa_key_id_t)i;
			++imported;
			if (length > longest_key) longest_key = length;
			return PSA_SUCCESS;
		}
	return PSA_ERROR_GENERIC_ERROR;
}

static struct volatile_key *handle(psa_key_id_t id)
{
	return id >= 0x1000 && id < 0x1004 && handles[id - 0x1000].used ? &handles[id - 0x1000] : NULL;
}

psa_status_t psa_get_key_attributes(psa_key_id_t id, psa_key_attributes_t *attrs)
{
	if (!persistent(id)) return PSA_ERROR_INVALID_HANDLE;
	*attrs = persistent(id)->attrs;
	return PSA_SUCCESS;
}
psa_status_t psa_destroy_key(psa_key_id_t id)
{
	struct volatile_key *found = handle(id);
	if (found) {
		memset(found, 0, sizeof(*found));
		return PSA_SUCCESS;
	}
	if (!persistent(id)) return PSA_ERROR_INVALID_HANDLE;
	WRITE(memset(persistent(id), 0, sizeof(struct key)));
	return PSA_SUCCESS;
}
psa_status_t psa_mac_compute(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *data, size_t length, uint8_t *out,
			     size_t size, size_t *used)
{
	struct volatile_key *found = handle(id);
	unsigned int written = 0;
	assert(alg == PSA_ALG_HMAC(PSA_ALG_SHA_512) && size == 64 && found);
	if (!HMAC(EVP_sha512(), found->bytes, (int)found->length, data, length, out, &written) || written != 64)
		return PSA_ERROR_GENERIC_ERROR;
	*used = 64;
	return PSA_SUCCESS;
}
psa_status_t psa_hash_compute(psa_algorithm_t alg, const uint8_t *data, size_t length, uint8_t *out, size_t size,
			      size_t *used)
{
	const EVP_MD *md = alg == PSA_ALG_SHA_256 ? EVP_sha256() : alg == PSA_ALG_SHA_512 ? EVP_sha512() : NULL;
	unsigned int written = 0;
	assert(md && size >= (size_t)EVP_MD_get_size(md));
	if (EVP_Digest(data, length, out, &written, md, NULL) != 1) return PSA_ERROR_GENERIC_ERROR;
	*used = written;
	return PSA_SUCCESS;
}

/* ---- the random generator: the next wallet's entropy, then plain bytes ---- */
static uint8_t next_entropy[32];
static bool entropy_set, random_fails;
static unsigned random_calls;
psa_status_t psa_generate_random(uint8_t *out, size_t length)
{
	if (random_fails) return PSA_ERROR_GENERIC_ERROR;
	if (entropy_set && length == 32) {
		memcpy(out, next_entropy, 32);
		entropy_set = false;
	} else {
		for (size_t i = 0; i < length; ++i) out[i] = (uint8_t)(0xa5 ^ (random_calls + i));
	}
	++random_calls;
	return PSA_SUCCESS;
}

int device_ripemd160(const uint8_t *data, size_t length, uint8_t out[20])
{
	unsigned int written = 0;
	return EVP_Digest(data, length, out, &written, EVP_ripemd160(), NULL) == 1 && written == 20 ? 0 : -1;
}

/* ---- what device_spending.c removes besides the wallet ---- */
int device_recovery_pin_erase(void)
{
	return item(PIN_UID) ? psa_its_remove(PIN_UID) : 0;
}
int device_install_forget(void)
{
	return item(GRANT_UID) ? psa_its_remove(GRANT_UID) : 0;
}
static int64_t uptime = 1000;
int64_t k_uptime_get(void) { return uptime; }

/* ---- vault over the same flash ---- */
static nu54_vault vault;
static int vault_read(void *context, unsigned record, void *data, size_t size)
{
	(void)context;
	struct item *found = item(0x5420 + record);
	if (!found) return NU54_VAULT_ABSENT;
	if (found->size != size) return NU54_VAULT_IO;
	memcpy(data, found->data, size);
	return 0;
}
static int vault_write(void *context, unsigned record, const void *data, size_t size)
{
	(void)context;
	return psa_its_set(0x5420 + record, size, data, 0);
}
static int vault_key(void *context, bool personal, bool create, uint8_t address[20])
{
	(void)context;
	(void)create;
	memset(address, 7, 20);
	return personal ? NU54_VAULT_ABSENT : 0;
}
nu54_vault *device_vault_owner(void) { return &vault; }

static int boot(void)
{
	const nu54_vault_storage io = {NULL, vault_read, vault_write, vault_key};
	uptime = 1000;
	if (nu54_vault_open(&vault, &io)) return -1;
	return device_spending_init();
}

/* ---- helpers ---- */
static void hex(const char *label, const uint8_t *data, size_t length)
{
	if (label) printf("%s", label);
	for (size_t i = 0; i < length; ++i) printf("%02x", data[i]);
}

static void from_hex(const char *text, uint8_t *out, size_t length)
{
	for (size_t i = 0; i < length; ++i) {
		unsigned value;
		assert(sscanf(text + 2 * i, "%2x", &value) == 1);
		out[i] = (uint8_t)value;
	}
}

static int sha256(const uint8_t *data, size_t length, uint8_t *out)
{
	size_t used;
	return psa_hash_compute(PSA_ALG_SHA_256, data, length, out, 32, &used) == PSA_SUCCESS ? 0 : -1;
}

/* The fixed test wallet: 32 zero bytes of entropy, "abandon" x 23 "art", empty passphrase. */
static const uint8_t test_entropy[32] = {0};
/* StableNet and Ethereum Sepolia index 0 and 1, Bitcoin testnet index 0 and 1, of that wallet; the
 * oracle (spend_accounts_vectors.go) derives the same from the sentence on its own. */
static const char *const evm0 = "f278cf59f82edcf871d630f28ecc8056f25c1cdb";
static const char *const evm1 = "f785bd075874b8423d3583728a981399f31e95aa";
static const char *const btc0 = "5d8e5de55dc968ddfc31227f5014930f0c7d9a5c";

static void assert_no_wallet(void)
{
	uint8_t digest[32] = {0}, signature[64];
	assert(!device_spending_address() && !item(SEED_UID) && !item(ACCOUNTS_UID) && !item(ADDRESS_UID));
	assert(!persistent(LEGACY_KEY) && device_spending_sign(digest, signature));
	assert(!live_handles());
}

/* No stored item holds the seed or a word of the sentence: the reset left nothing of the wallet. */
static void assert_no_trace(const uint8_t seed[64])
{
	for (size_t i = 0; i < 64; ++i) {
		const struct item *at = &flash.items[i];
		for (size_t offset = 0; at->size >= 16 && offset + 16 <= at->size; ++offset)
			assert(memcmp(at->data + offset, seed, 16) && memcmp(at->data + offset, seed + 48, 16));
		assert(!at->size || !memmem(at->data, at->size, "abandon", 7));
	}
}

static void register_owner(const uint8_t entropy[32], uint8_t address[20])
{
	const uint8_t owner[32] = {1};
	assert_no_wallet();
	memcpy(next_entropy, entropy, 32);
	entropy_set = true;
	assert(!device_spending_enroll());
	assert(!entropy_set); /* the wallet came from the generator */
	memcpy(address, device_spending_address(), 20);
	assert(!nu54_vault_rebind(&vault, vault.record.generation, owner));
	assert(!live_handles());
}

static void fresh_board(void)
{
	memset(&flash, 0, sizeof(flash));
	memset(handles, 0, sizeof(handles));
	assert(!boot());
}

/* ---- tests ---- */

static void test_seed_and_first_account(void)
{
	uint8_t address[20], expected[20], seed[64];
	char sentence[NU54_BIP39_SENTENCE_MAX];
	size_t length;
	fresh_board();
	imported = longest_key = 0;
	register_owner(test_entropy, address);
	from_hex(evm0, expected, 20);
	assert(!memcmp(address, expected, 20));
	/* What is stored: the seed of the 24-word sentence and the list, nothing else of the wallet. */
	assert(item(SEED_UID)->size == 64 && item(ACCOUNTS_UID)->size == NU54_SPEND_ACCOUNTS_RECORD_SIZE);
	assert(!memcmp(item(ADDRESS_UID)->data, address, 20));
	assert(!nu54_bip39_sentence(test_entropy, 32, sha256, sentence, sizeof(sentence), &length) && length > 128);
	assert(PKCS5_PBKDF2_HMAC(sentence, (int)length, (const uint8_t *)"mnemonic", 8, 2048, EVP_sha512(), 64, seed) == 1);
	assert(!memcmp(item(SEED_UID)->data, seed, 64));
	for (size_t i = 0; i < 64; ++i) /* no word is stored */
		assert(!flash.items[i].size || !memmem(flash.items[i].data, flash.items[i].size, "abandon", 7));
	/* The sentence is longer than an HMAC block, so the board imported its SHA-512 (64 bytes). */
	assert(longest_key == 64 && imported > 3);
	/* It survives a restart and signs with StableNet index 0. */
	assert(!boot() && !memcmp(device_spending_address(), address, 20));
	uint8_t digest[32] = {1, 2, 3}, raw[64], full[65], signer[20];
	assert(!device_spending_sign(digest, raw));
	assert(nu54_sig_finish(digest, raw, address, full) == NU54_SIG_OK);
	assert(nu54_sig_recover(digest, full, 65, signer) == NU54_SIG_OK && !memcmp(signer, address, 20));
	assert(!live_handles());
	puts("ok seed and first account");
}

static void test_random_failure_makes_nothing(void)
{
	fresh_board();
	random_fails = true;
	assert(device_spending_enroll());
	random_fails = false;
	assert(!item(SEED_UID) && !item(ACCOUNTS_UID) && !item(ADDRESS_UID) && !device_spending_address());
	assert(!live_handles());
	puts("ok a failed random generator makes no wallet");
}

static void entry_of(const uint8_t *list, uint8_t chain, uint32_t index, const uint8_t **entry)
{
	*entry = NULL;
	for (unsigned i = 0; i < list[1]; ++i) {
		const uint8_t *at = list + 2 + i * NU54_SPEND_ENTRY_SIZE;
		if (at[0] == chain && at[1] == 0 && at[2] == 0 && at[3] == 0 && at[4] == index) *entry = at;
	}
}

static void test_accounts(void)
{
	uint8_t address[20], list[DEVICE_SPENDING_HD_ACCOUNTS_MAX], chains[NU54_SPEND_CHAINS_REPLY_SIZE],
		entry[NU54_SPEND_ENTRY_SIZE], expected[20];
	size_t used;
	const uint8_t *stable0, *base0, *base1, *btc;
	fresh_board();
	register_owner(test_entropy, address);
	/* A new wallet: StableNet index 0 only. */
	assert(!device_spending_hd_accounts(0x84, list, sizeof(list), &used) && used == 2 + NU54_SPEND_ENTRY_SIZE);
	assert(list[0] == 0x84 && list[1] == 1 && list[2] == NU54_SPEND_CHAIN_STABLENET);
	assert(!memcmp(list + 2 + 38, address, 20));
	assert(!device_spending_hd_chains(chains, 0x82) && chains[0] == 0x82 && chains[1] == 3);
	static const uint8_t base_info[NU54_SPEND_CHAIN_INFO_SIZE] = {2, 1, 0, 0, 0, 0, 0, 0xaa, 0x36, 0xa7, 0, 0, 0, 44,
								      0, 0, 0, 60, 0, 0, 0, 0, 0, 8};
	static const uint8_t btc_info[NU54_SPEND_CHAIN_INFO_SIZE] = {3, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 84,
								     0, 0, 0, 1, 0, 0, 0, 0, 0, 8};
	assert(chains[2 + 22] == 1 && !memcmp(chains + 2 + 24, base_info, 24) && !memcmp(chains + 2 + 48, btc_info, 24));
	/* Indices come in order, on known chains, up to eight. */
	assert(device_spending_hd_check(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 1) == -1);
	assert(device_spending_hd_check(4, 0) == -1 && device_spending_hd_check(0, 0) == -1);
	assert(device_spending_hd_check(NU54_SPEND_CHAIN_STABLENET, 0) == 1);
	assert(device_spending_hd_check(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 0) == 0);
	assert(device_spending_hd_add(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 1, entry));
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 0, entry));
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 1, entry));
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, entry));
	uint8_t raw[NU54_SPEND_ACCOUNTS_RECORD_SIZE];
	memcpy(raw, item(ACCOUNTS_UID)->data, sizeof(raw));
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, entry)); /* again: nothing changes */
	assert(!memcmp(raw, item(ACCOUNTS_UID)->data, sizeof(raw)));
	for (uint32_t index = 1; index < NU54_SPEND_CHAIN_ACCOUNTS; ++index)
		assert(!device_spending_hd_add(NU54_SPEND_CHAIN_BITCOIN_TESTNET, index, entry));
	assert(device_spending_hd_check(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 8) == -1);
	assert(device_spending_hd_add(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 8, entry));
	assert(!device_spending_hd_accounts(0x84, list, sizeof(list), &used) && list[1] == 1 + 2 + 8);
	assert(used == 2 + 11 * NU54_SPEND_ENTRY_SIZE);
	entry_of(list, 1, 0, &stable0);
	entry_of(list, 2, 0, &base0);
	entry_of(list, 2, 1, &base1);
	entry_of(list, 3, 0, &btc);
	assert(stable0 && base0 && base1 && btc);
	/* One key per index on both EVM chains: the same address on StableNet and Ethereum Sepolia. */
	assert(!memcmp(stable0 + 5, base0 + 5, 33 + 20));
	from_hex(evm1, expected, 20);
	assert(!memcmp(base1 + 38, expected, 20));
	from_hex(btc0, expected, 20);
	assert(!memcmp(btc + 38, expected, 20) && (btc[5] == 2 || btc[5] == 3));
	/* The list survives a restart, and a buffer too small for it is refused. */
	assert(!boot() && !device_spending_hd_accounts(0x84, list, sizeof(list), &used) && list[1] == 11);
	assert(device_spending_hd_accounts(0x84, list, 2 + 10 * NU54_SPEND_ENTRY_SIZE, &used));
	assert(!live_handles());
	puts("ok accounts: list, order of indices, shared EVM key, restart");
}

static void verify_proof(uint8_t chain, uint32_t index, const uint8_t entry[NU54_SPEND_ENTRY_SIZE],
			 const uint8_t signature[65], const uint8_t challenge[32])
{
	uint8_t digest[32];
	secp256k1_ecdsa_recoverable_signature sig;
	secp256k1_pubkey point;
	uint8_t recovered[33];
	size_t length = 33;
	assert(entry[0] == chain && entry[4] == index);
	assert(!nu54_spend_proof_digest(nu54_spend_chain_get(chain), entry + 38, challenge, sha256, digest));
	assert(signature[64] == 27 || signature[64] == 28);
	assert(secp256k1_ecdsa_recoverable_signature_parse_compact(secp256k1_context_static, &sig, signature,
								   signature[64] - 27));
	assert(secp256k1_ecdsa_recover(secp256k1_context_static, &point, &sig, digest));
	assert(secp256k1_ec_pubkey_serialize(secp256k1_context_static, recovered, &length, &point, SECP256K1_EC_COMPRESSED));
	assert(!memcmp(recovered, entry + 5, 33));
}

static void test_proofs(void)
{
	uint8_t address[20], entry[NU54_SPEND_ENTRY_SIZE], signature[65], challenge[32], preimage[66], digest[32];
	uint8_t statement[NU54_SPEND_STATEMENT_SIZE], v1[NU54_SPEND_STATEMENT_SIZE];
	memset(challenge, 0x3c, sizeof(challenge));
	fresh_board();
	register_owner(test_entropy, address);
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 0, entry));
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, entry));
	/* Only active accounts are proven. */
	assert(device_spending_hd_prove(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 1, challenge, entry, signature));
	assert(device_spending_hd_prove(NU54_SPEND_CHAIN_STABLENET, 0, (const uint8_t[32]){0}, entry, signature));
	/* StableNet index 0 signs what the first address test (0x79) signs. */
	assert(!device_spending_hd_prove(NU54_SPEND_CHAIN_STABLENET, 0, challenge, entry, signature));
	verify_proof(NU54_SPEND_CHAIN_STABLENET, 0, entry, signature, challenge);
	assert(nu54_account_preimage(address, challenge, preimage));
	nu54_keccak256(preimage, sizeof(preimage), digest);
	uint8_t signer[20];
	assert(nu54_sig_recover(digest, signature, 65, signer) == NU54_SIG_OK && !memcmp(signer, address, 20));
	/* Ethereum Sepolia: the same key, a proof that names chain 11155111 and so differs. */
	uint8_t stable_signature[65];
	memcpy(stable_signature, signature, 65);
	assert(!device_spending_hd_prove(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 0, challenge, entry, signature));
	verify_proof(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 0, entry, signature, challenge);
	assert(memcmp(signature, stable_signature, 65));
	assert(nu54_sig_recover(digest, signature, 65, signer) != NU54_SIG_OK || memcmp(signer, address, 20));
	/* Bitcoin testnet: a signed-message proof of the P2WPKH key. */
	assert(!device_spending_hd_prove(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, challenge, entry, signature));
	verify_proof(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, entry, signature, challenge);
	/* The identity statement binds the chain, the path and the account. */
	assert(!nu54_spend_proof_statement(3, 0, challenge, entry + 5, entry + 38, signature, statement));
	assert(!memcmp(statement, "NU54 account address v2", 24) && statement[56] == 3);
	static const uint8_t btc_path[20] = {0x80, 0, 0, 84, 0x80, 0, 0, 1, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0};
	assert(!memcmp(statement + 65, btc_path, 20) && !memcmp(statement + 85, entry + 5, 53));
	assert(!memcmp(statement + 138, signature, 65));
	nu54_account_statement(address, challenge, signature, v1);
	assert(memcmp(v1, statement, 24));
	assert(nu54_spend_proof_statement(4, 0, challenge, entry + 5, entry + 38, signature, statement));
	assert(!live_handles());
	puts("ok address proofs: StableNet as 0x79, Ethereum Sepolia, Bitcoin testnet, identity statement");
}

static void test_reset_removes_wallet(void)
{
	uint8_t address[20], entry[NU54_SPEND_ENTRY_SIZE], seed[64];
	fresh_board();
	register_owner(test_entropy, address);
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, entry));
	memcpy(seed, item(SEED_UID)->data, 64);
	assert(!psa_its_set(PIN_UID, 4, "1234", 0) && !psa_its_set(GRANT_UID, 1, "g", 0));
	assert(!device_spending_erase());
	assert(!item(SEED_UID) && !item(ACCOUNTS_UID) && !item(ADDRESS_UID) && !item(RESET_UID) && !item(PIN_UID) &&
	       !item(GRANT_UID));
	assert_no_trace(seed);
	assert(!boot());
	assert_no_wallet();
	assert(vault.record.flags & NU54_VAULT_RELEASED);
	/* The next owner gets a new seed. */
	const uint8_t other[32] = {9};
	uint8_t second[20];
	register_owner(other, second);
	assert(memcmp(second, address, 20) && memcmp(item(SEED_UID)->data, seed, 64));
	puts("ok a reset removes the seed, the list and the address");
}

static void test_reset_survives_power_loss_everywhere(void)
{
	unsigned cuts = 0;
	for (int after = 0; after < 2; ++after) {
		for (int step = 0;; ++step) {
			uint8_t before[20], seed[64];
			fresh_board();
			register_owner(test_entropy, before);
			memcpy(seed, item(SEED_UID)->data, 64);
			uint64_t generation = vault.record.generation;
			power_after = after;
			writes_left = step;
			volatile bool finished = false;
			if (!setjmp(power)) {
				assert(!device_spending_erase());
				finished = true;
			}
			writes_left = -1;
			/* Power comes back; a second loss during the repair is repaired as well. */
			writes_left = 1;
			if (!setjmp(power)) (void)boot();
			writes_left = -1;
			memset(handles, 0, sizeof(handles)); /* RAM is gone at a power cut */
			assert(!boot());
			if (device_spending_address()) {
				/* Nothing was erased: only when even the mark was not written. */
				assert(!after && step == 0 && !(vault.record.flags & NU54_VAULT_RELEASED));
				assert(!memcmp(device_spending_address(), before, 20));
			} else {
				assert_no_wallet();
				assert_no_trace(seed);
				assert(!item(RESET_UID) && vault.record.generation == generation + 1);
			}
			++cuts;
			if (finished) break;
			assert(step < 40);
		}
	}
	printf("ok reset: %u power cuts, each resumed to an empty wallet\n", cuts);
}

static void test_registration_survives_power_loss_everywhere(void)
{
	unsigned cuts = 0;
	for (int after = 0; after < 2; ++after) {
		for (int step = 0;; ++step) {
			uint8_t address[20];
			const uint8_t owner[32] = {1};
			fresh_board();
			memcpy(next_entropy, test_entropy, 32);
			entropy_set = true;
			power_after = after;
			writes_left = step;
			volatile bool finished = false;
			if (!setjmp(power)) {
				assert(!device_spending_enroll());
				memcpy(address, device_spending_address(), 20);
				assert(!nu54_vault_rebind(&vault, vault.record.generation, owner));
				finished = true;
			}
			writes_left = -1;
			entropy_set = false;
			memset(handles, 0, sizeof(handles));
			assert(!boot());
			if (finished) {
				assert(!memcmp(device_spending_address(), address, 20));
				break;
			}
			/* Before the owner was stored nothing stays: no seed, no list, no address. */
			if (!device_spending_address()) assert_no_wallet();
			++cuts;
			assert(step < 40);
		}
	}
	printf("ok registration: %u power cuts leave no seed without an owner\n", cuts);
}

static void test_account_add_survives_power_loss(void)
{
	for (int after = 0; after < 2; ++after) {
		uint8_t address[20], entry[NU54_SPEND_ENTRY_SIZE], list[DEVICE_SPENDING_HD_ACCOUNTS_MAX];
		size_t used;
		fresh_board();
		register_owner(test_entropy, address);
		power_after = after;
		writes_left = 0; /* adding writes the list once, and the power goes at that write */
		if (!setjmp(power)) {
			(void)device_spending_hd_add(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, entry);
			assert(!"the write of the list was not reached");
		}
		writes_left = -1;
		memset(handles, 0, sizeof(handles));
		assert(!boot() && !device_spending_hd_accounts(0x84, list, sizeof(list), &used));
		assert(list[1] == (after ? 2 : 1)); /* the list as it was before, or with the new account */
	}
	puts("ok adding an account: a power cut leaves the list before or after");
}

/* A board that registered its owner under the firmware of one PSA key. */
static void test_board_of_earlier_firmware(void)
{
	uint8_t address[20] = {0x11}, digest[32] = {0}, signature[64];
	const uint8_t owner[32] = {1};
	fresh_board();
	flash.keys[0].attrs = (psa_key_attributes_t){.id = LEGACY_KEY, .type = PSA_KEY_TYPE_ECC_KEY_PAIR(PSA_ECC_FAMILY_SECP_K1)};
	assert(!psa_its_set(ADDRESS_UID, 20, address, 0));
	assert(!nu54_vault_rebind(&vault, vault.record.generation, owner));
	/* The owner was given an address no seed makes: the board does not start its wallet. */
	assert(boot() && !device_spending_address() && device_spending_sign(digest, signature));
	/* A reset (the owner's PIN on the buttons, or the operator) removes the old key with the rest. */
	assert(!device_spending_erase());
	assert(!persistent(LEGACY_KEY) && !item(ADDRESS_UID));
	assert(!boot());
	assert_no_wallet();
	uint8_t fresh[20];
	register_owner(test_entropy, fresh);
	puts("ok a board of earlier firmware: refused until reset, then a new seed");
}

/* The phone's request to add an account is kept, like the other actions, until SW1. */
static void test_add_request_staging(void)
{
	const uint64_t now = 1800000000;
	nu54_v2_link link = {.profile = NU54_V2_MANAGEMENT, .local = NU54_V2_BOARD, .peer = NU54_V2_OWNER,
			     .pending_expiry = now + 60};
	memset(link.pending_id, 5, sizeof(link.pending_id));
	memset(link.epoch, 6, sizeof(link.epoch));
	uint8_t body[7] = {NU54_SPEND_ACCOUNT_ADD_OP, NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, 0, 0, 3};
	nu54_v2_request request = {.command = NU54_V2_MANAGE, .expires = now + 60, .payload = body, .payload_length = 6};
	memset(request.id, 5, sizeof(request.id));
	nu54_spend_action action = {0}, out;
	assert(!nu54_spend_stage(&action, &link, &request, now, now - 2, 3, 9));
	assert(action.pending && action.chain == 3 && action.index == 3);
	assert(nu54_spend_consume(&action, &link, now + 1, 3, 9, &out) && out.op == NU54_SPEND_ACCOUNT_ADD_OP &&
	       out.chain == 3 && out.index == 3);
	assert(!nu54_spend_consume(&action, &link, now + 1, 3, 9, &out)); /* one use */
	request.payload_length = 5;
	assert(nu54_spend_stage(&action, &link, &request, now, now - 2, 3, 9));
	request.payload_length = 7;
	assert(nu54_spend_stage(&action, &link, &request, now, now - 2, 3, 9));
	body[1] = 0;
	request.payload_length = 6;
	assert(nu54_spend_stage(&action, &link, &request, now, now - 2, 3, 9));
	/* The other codes stay what they were. */
	static const uint8_t ops[] = {NU54_SPEND_CHAINS_OP, NU54_SPEND_ACCOUNT_ADD_OP, NU54_SPEND_ACCOUNTS_OP,
				      NU54_SPEND_ACCOUNT_PROOF_OP};
	for (size_t i = 0; i < sizeof(ops); ++i)
		assert(ops[i] == 0x82 + i && ops[i] != NU54_ACCOUNT_PROOF_OP && ops[i] > NU54_SPEND_STATUS_OP + 2);
	puts("ok an add request is staged for SW1 and used once");
}

/* M-02: Positive 0x85 (NU54_SPEND_ACCOUNT_PROOF_OP) proof digest, recoverable signature, and
 * malformed chain/index/length rejection coverage. */
static void test_0x85_account_proof_boundaries(void)
{
	uint8_t address[20], entry[NU54_SPEND_ENTRY_SIZE], signature[65], challenge[32], statement[NU54_SPEND_STATEMENT_SIZE];
	uint8_t digest[32];
	assert(NU54_SPEND_ACCOUNT_PROOF_OP == 0x85);
	assert(NU54_SPEND_PROOF_REQUEST_SIZE == 38);
	assert(NU54_SPEND_PROOF_REPLY_SIZE == 188);
	memset(challenge, 0x9d, sizeof(challenge));

	fresh_board();
	register_owner(test_entropy, address);
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_STABLENET, 1, entry));
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 0, entry));
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 1, entry));
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, entry));

	/* Positive proofs on non-zero index & across all 3 supported chains. */
	static const struct {
		uint8_t chain;
		uint32_t index;
	} cases[] = {
		{NU54_SPEND_CHAIN_STABLENET, 0},
		{NU54_SPEND_CHAIN_STABLENET, 1},
		{NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 0},
		{NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 1},
		{NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0},
	};
	for (size_t i = 0; i < sizeof(cases) / sizeof(cases[0]); ++i) {
		challenge[0] = (uint8_t)(0x20 + i);
		assert(!device_spending_hd_prove(cases[i].chain, cases[i].index, challenge, entry, signature));
		verify_proof(cases[i].chain, cases[i].index, entry, signature, challenge);
		assert(!nu54_spend_proof_statement(cases[i].chain, cases[i].index, challenge, entry + 5, entry + 38,
						   signature, statement));
		assert(statement[56] == cases[i].chain);
	}

	/* Negative rejections: invalid chains, out-of-range index, unadded index, zero challenge, staging refusal. */
	assert(device_spending_hd_prove(0, 0, challenge, entry, signature) != 0);
	assert(device_spending_hd_prove(4, 0, challenge, entry, signature) != 0);
	assert(device_spending_hd_prove(NU54_SPEND_CHAIN_STABLENET, NU54_SPEND_CHAIN_ACCOUNTS, challenge, entry,
					signature) != 0);
	assert(device_spending_hd_prove(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 1, challenge, entry, signature) != 0);
	assert(device_spending_hd_prove(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, (const uint8_t[32]){0}, entry, signature) != 0);
	assert(nu54_spend_proof_digest(NULL, entry + 38, challenge, sha256, digest) != 0);
	assert(nu54_spend_proof_statement(0, 0, challenge, entry + 5, entry + 38, signature, statement) != 0);
	assert(nu54_spend_proof_statement(NU54_SPEND_CHAIN_STABLENET, NU54_SPEND_CHAIN_ACCOUNTS, challenge, entry + 5,
					  entry + 38, signature, statement) != 0);

	/* 0x85 is an immediate management query, never staged via nu54_spend_stage (even with 38B payload). */
	nu54_v2_link link = {.profile = NU54_V2_MANAGEMENT, .local = NU54_V2_BOARD, .peer = NU54_V2_OWNER,
			     .pending_expiry = 1800000060};
	uint8_t req85[NU54_SPEND_PROOF_REQUEST_SIZE] = {NU54_SPEND_ACCOUNT_PROOF_OP, NU54_SPEND_CHAIN_STABLENET};
	memcpy(req85 + 6, challenge, 32);
	nu54_v2_request request = {.command = NU54_V2_MANAGE, .expires = 1800000060, .payload = req85,
				   .payload_length = sizeof(req85)};
	nu54_spend_action action = {0};
	assert(nu54_spend_stage(&action, &link, &request, 1800000000, 1800000000, 1, 9) != 0);
	assert(!live_handles());
	puts("ok 0x85 account proof: multi-chain/index positive proofs & negative boundary rejections");
}

static void print_vectors(void)
{
	char sentence[NU54_BIP39_SENTENCE_MAX + 1];
	size_t length;
	uint8_t address[20], entry[NU54_SPEND_ENTRY_SIZE], list[DEVICE_SPENDING_HD_ACCOUNTS_MAX], signature[65],
		digest[32], challenge[32];
	size_t used;
	fresh_board();
	register_owner(test_entropy, address);
	assert(!nu54_bip39_sentence(test_entropy, 32, sha256, sentence, sizeof(sentence) - 1, &length));
	sentence[length] = 0;
	printf("sentence %s\n", sentence);
	hex("seed ", item(SEED_UID)->data, 64);
	puts("");
	static const uint8_t add[][2] = {{2, 0}, {2, 1}, {1, 1}, {3, 0}, {3, 1}, {3, 2}};
	for (size_t i = 0; i < sizeof(add) / sizeof(add[0]); ++i) assert(!device_spending_hd_add(add[i][0], add[i][1], entry));
	assert(!device_spending_hd_accounts(0x84, list, sizeof(list), &used));
	for (unsigned i = 0; i < list[1]; ++i) {
		const uint8_t *at = list + 2 + i * NU54_SPEND_ENTRY_SIZE;
		printf("account %u %u ", at[0], at[4]);
		hex(NULL, at + 5, 33);
		hex(" ", at + 38, 20);
		puts("");
		for (size_t c = 0; c < 32; ++c) challenge[c] = (uint8_t)(i * 32 + c + 1);
		assert(!device_spending_hd_prove(at[0], at[4], challenge, entry, signature));
		assert(!nu54_spend_proof_digest(nu54_spend_chain_get(at[0]), entry + 38, challenge, sha256, digest));
		printf("proof %u %u ", at[0], at[4]);
		hex(NULL, entry + 5, 33);
		hex(" ", entry + 38, 20);
		hex(" ", challenge, 32);
		hex(" ", digest, 32);
		hex(" ", signature, 65);
		puts("");
	}
}

int main(int argc, char **argv)
{
	if (argc == 2 && !strcmp(argv[1], "--vectors")) {
		print_vectors();
		return 0;
	}
	test_seed_and_first_account();
	test_random_failure_makes_nothing();
	test_accounts();
	test_proofs();
	test_reset_removes_wallet();
	test_reset_survives_power_loss_everywhere();
	test_registration_survives_power_loss_everywhere();
	test_account_add_survives_power_loss();
	test_board_of_earlier_firmware();
	test_add_request_staging();
	test_0x85_account_proof_boundaries();
	puts("spending HD: all passed");
	return 0;
}
