/* V2 Spending Hardware Wallet multi-account & multi-chain return tests (0x7f, 0x87, 0x88, 0x89, 0x8b)
 * plus PIN 10-failure lockout -> SW1-only fixed return address policy verification. */
#include "../core/include/nu54_hw_v2.h"
#include "device_order.h"
#include "device_spending.h"
#include "device_spending_hd.h"
#include "device_vault.h"
#include "nu54_bip39.h"
#include "nu54_btc.h"
#include "nu54_evm_tx.h"
#include "nu54_keccak.h"
#include "nu54_pin_attempt.h"
#include "nu54_sig.h"
#include "nu54_spend_accounts.h"
#include "nu54_spending.h"

#include <openssl/evp.h>
#include <openssl/hmac.h>
#include <psa/crypto.h>
#include <psa/internal_trusted_storage.h>
#include <secp256k1.h>

#include <assert.h>
#include <stdio.h>
#include <string.h>

/* ---- Minimal fake PSA ITS + Crypto backed by OpenSSL for host HD tests ---- */
struct flash_item { uint64_t uid; size_t size; uint8_t data[160]; };
static struct flash_item flash[64];
struct vol_key { bool used; uint8_t bytes[128]; size_t len; };
static struct vol_key vol_keys[4];
static uint8_t fixed_entropy[32];
static bool use_fixed_entropy;
static int64_t fake_uptime = 1000;

static struct flash_item *find_item(uint64_t uid)
{
	for (size_t i = 0; i < 64; ++i)
		if (flash[i].uid == uid) return &flash[i];
	return NULL;
}

psa_status_t psa_its_get_info(psa_storage_uid_t uid, struct psa_storage_info_t *info)
{
	struct flash_item *it = find_item(uid);
	if (!it) return PSA_ERROR_DOES_NOT_EXIST;
	info->size = it->size;
	return PSA_SUCCESS;
}

psa_status_t psa_its_get(psa_storage_uid_t uid, size_t offset, size_t size, void *data, size_t *used)
{
	struct flash_item *it = find_item(uid);
	assert(!offset);
	if (!it) return PSA_ERROR_DOES_NOT_EXIST;
	*used = size < it->size ? size : it->size;
	memcpy(data, it->data, *used);
	return PSA_SUCCESS;
}

psa_status_t psa_its_set(psa_storage_uid_t uid, size_t size, const void *data, uint32_t flags)
{
	assert(!flags && uid && size <= 160);
	struct flash_item *slot = find_item(uid);
	for (size_t i = 0; !slot && i < 64; ++i)
		if (!flash[i].uid) slot = &flash[i];
	assert(slot);
	slot->uid = uid;
	slot->size = size;
	memcpy(slot->data, data, size);
	return PSA_SUCCESS;
}

psa_status_t psa_its_remove(psa_storage_uid_t uid)
{
	struct flash_item *it = find_item(uid);
	if (!it) return PSA_ERROR_DOES_NOT_EXIST;
	memset(it, 0, sizeof(*it));
	return PSA_SUCCESS;
}

psa_status_t psa_import_key(const psa_key_attributes_t *attrs, const uint8_t *data, size_t len, psa_key_id_t *id)
{
	assert(attrs->type == PSA_KEY_TYPE_HMAC && len <= 128);
	for (size_t i = 0; i < 4; ++i)
		if (!vol_keys[i].used) {
			vol_keys[i].used = true;
			vol_keys[i].len = len;
			memcpy(vol_keys[i].bytes, data, len);
			*id = 0x1000u + (psa_key_id_t)i;
			return PSA_SUCCESS;
		}
	return PSA_ERROR_GENERIC_ERROR;
}

psa_status_t psa_get_key_attributes(psa_key_id_t id, psa_key_attributes_t *attrs)
{
	(void)id; (void)attrs;
	return PSA_ERROR_INVALID_HANDLE;
}

psa_status_t psa_destroy_key(psa_key_id_t id)
{
	if (id >= 0x1000u && id < 0x1004u && vol_keys[id - 0x1000u].used) {
		memset(&vol_keys[id - 0x1000u], 0, sizeof(vol_keys[0]));
		return PSA_SUCCESS;
	}
	return PSA_ERROR_INVALID_HANDLE;
}

psa_status_t psa_mac_compute(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *data, size_t len,
			     uint8_t *out, size_t size, size_t *used)
{
	unsigned int w = 0;
	assert(alg == PSA_ALG_HMAC(PSA_ALG_SHA_512) && size == 64 && id >= 0x1000u && id < 0x1004u);
	struct vol_key *k = &vol_keys[id - 0x1000u];
	assert(k->used);
	if (!HMAC(EVP_sha512(), k->bytes, (int)k->len, data, len, out, &w) || w != 64)
		return PSA_ERROR_GENERIC_ERROR;
	*used = 64;
	return PSA_SUCCESS;
}

psa_status_t psa_hash_compute(psa_algorithm_t alg, const uint8_t *data, size_t len, uint8_t *out, size_t size,
			      size_t *used)
{
	const EVP_MD *md = alg == PSA_ALG_SHA_256 ? EVP_sha256() : alg == PSA_ALG_SHA_512 ? EVP_sha512() : NULL;
	unsigned int w = 0;
	assert(md && size >= (size_t)EVP_MD_get_size(md));
	if (EVP_Digest(data, len, out, &w, md, NULL) != 1) return PSA_ERROR_GENERIC_ERROR;
	*used = w;
	return PSA_SUCCESS;
}

psa_status_t psa_generate_random(uint8_t *out, size_t len)
{
	if (use_fixed_entropy && len == 32) {
		memcpy(out, fixed_entropy, 32);
		use_fixed_entropy = false;
		return PSA_SUCCESS;
	}
	for (size_t i = 0; i < len; ++i) out[i] = (uint8_t)(0x5a ^ i);
	return PSA_SUCCESS;
}

int device_ripemd160(const uint8_t *data, size_t len, uint8_t out[20])
{
	unsigned int w = 0;
	return EVP_Digest(data, len, out, &w, EVP_ripemd160(), NULL) == 1 && w == 20 ? 0 : -1;
}

int device_recovery_pin_erase(void) { return 0; }
int device_install_forget(void) { return 0; }
int64_t k_uptime_get(void) { return fake_uptime; }

static nu54_vault vault;
static int v_read(void *ctx, unsigned rec, void *data, size_t size)
{
	(void)ctx;
	struct flash_item *it = find_item(0x5420u + rec);
	if (!it) return NU54_VAULT_ABSENT;
	if (it->size != size) return NU54_VAULT_IO;
	memcpy(data, it->data, size);
	return 0;
}
static int v_write(void *ctx, unsigned rec, const void *data, size_t size)
{
	(void)ctx;
	return psa_its_set(0x5420u + rec, size, data, 0);
}
static int v_key(void *ctx, bool personal, bool create, uint8_t addr[20])
{
	(void)ctx; (void)create;
	memset(addr, 7, 20);
	return personal ? NU54_VAULT_ABSENT : 0;
}
nu54_vault *device_vault_owner(void) { return &vault; }

bool device_spending_btc_return(uint8_t script[NU54_BTC_RETURN_SCRIPT_MAX], uint8_t *len);
int device_spending_set_btc_return(const uint8_t *script, uint8_t len);

static void boot_with_seed(void)
{
	memset(flash, 0, sizeof(flash));
	memset(vol_keys, 0, sizeof(vol_keys));
	const nu54_vault_storage io = {NULL, v_read, v_write, v_key};
	assert(!nu54_vault_open(&vault, &io));
	assert(!device_spending_init());
	memset(fixed_entropy, 0, 32); /* "abandon" x 23 "art" */
	use_fixed_entropy = true;
	assert(!device_spending_enroll());
	const uint8_t owner[32] = {0x42};
	assert(!nu54_vault_rebind(&vault, vault.record.generation, owner));
	uint8_t entry[NU54_SPEND_ENTRY_SIZE];
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_STABLENET, 1, entry));
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 0, entry));
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 1, entry));
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, entry));
	assert(!device_spending_hd_add(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 1, entry));
}

static void put16(uint8_t *p, uint16_t v) { p[0] = (uint8_t)(v >> 8); p[1] = (uint8_t)v; }
static void put32(uint8_t *p, uint32_t v)
{
	p[0] = (uint8_t)(v >> 24); p[1] = (uint8_t)(v >> 16); p[2] = (uint8_t)(v >> 8); p[3] = (uint8_t)v;
}
static void put64(uint8_t *p, uint64_t v)
{
	for (int i = 7; i >= 0; --i, v >>= 8) p[i] = (uint8_t)v;
}

static void test_status_v1_v2_compat(void)
{
	nu54_hw_v2_status st = {0}, decoded = {0};
	uint8_t buf[80];
	size_t used = 0;

	st.evm_return_set = true;
	memset(st.primary_account, 0x11, 20);
	memset(st.evm_return_address, 0x22, 20);
	st.per_payment = 50000;
	st.daily = 500000;
	st.pin_wait = 0;
	st.order_open = false;
	st.left_today = 450000;

	/* Legacy 71B */
	assert(!nu54_hw_v2_status_encode(&st, false, buf, sizeof(buf), &used) && used == 71);
	assert(!nu54_hw_v2_status_decode(buf, used, &decoded));
	assert(decoded.evm_return_set && decoded.per_payment == 50000 && decoded.capabilities == 0);

	/* Legacy 72B with CAP_SEND=0x01 */
	st.capabilities = NU54_SPEND_CAP_SEND;
	assert(!nu54_hw_v2_status_encode(&st, false, buf, sizeof(buf), &used) && used == 72 && buf[71] == 0x01);
	assert(!nu54_hw_v2_status_decode(buf, used, &decoded) && decoded.capabilities == 0x01);
	buf[71] = 0x02; /* Invalid for 72B legacy */
	assert(nu54_hw_v2_status_decode(buf, 72, &decoded) == -1);

	/* V2 75B extended header */
	st.capabilities = NU54_SPEND_CAP_V2_BASE;
	st.device_mode = NU54_DEVICE_MODE_RENTAL;
	st.pin_fail_count = 3;
	st.btc_return_script_len = 22;
	assert(!nu54_hw_v2_status_encode(&st, true, buf, sizeof(buf), &used) && used == 75);
	assert((buf[71] & NU54_SPEND_CAP_EXTENDED_75) && (buf[71] & NU54_SPEND_CAP_BTC_RETURN_SET));
	assert(buf[72] == NU54_DEVICE_MODE_RENTAL && buf[73] == 3 && buf[74] == 22);
	assert(!nu54_hw_v2_status_decode(buf, used, &decoded));
	assert(decoded.device_mode == NU54_DEVICE_MODE_RENTAL && decoded.pin_fail_count == 3 &&
	       decoded.btc_return_script_len == 22);

	/* Reject inconsistent CAP_BTC_RETURN_SET vs scriptLen, invalid mode, invalid pinFailCount */
	buf[74] = 0;
	assert(nu54_hw_v2_status_decode(buf, 75, &decoded) == -1);
	buf[74] = 22;
	buf[72] = 3;
	assert(nu54_hw_v2_status_decode(buf, 75, &decoded) == -1);
	buf[72] = 2;
	buf[73] = 11;
	assert(nu54_hw_v2_status_decode(buf, 75, &decoded) == -1);

	/* FACTORY mode accepts all-zero primary_account; RENTAL/PERSONAL reject all-zero primary_account */
	nu54_hw_v2_status factory_st = {0};
	factory_st.capabilities = NU54_SPEND_CAP_V2_BASE;
	factory_st.device_mode = NU54_DEVICE_MODE_FACTORY;
	assert(!nu54_hw_v2_status_encode(&factory_st, true, buf, sizeof(buf), &used) && used == 75);
	assert(!nu54_hw_v2_status_decode(buf, used, &decoded) && decoded.device_mode == NU54_DEVICE_MODE_FACTORY);
	factory_st.device_mode = NU54_DEVICE_MODE_PERSONAL;
	assert(nu54_hw_v2_status_encode(&factory_st, true, buf, sizeof(buf), &used) == -1);
	buf[72] = NU54_DEVICE_MODE_RENTAL;
	assert(nu54_hw_v2_status_decode(buf, 75, &decoded) == -1);
	puts("ok 0x7f status v1 (71B/72B) & v2 (75B) compatibility + FACTORY zero account rule");
}

static size_t build_return_v2_req(uint8_t *out, uint8_t chain_code, uint32_t account_index, uint64_t chain_id,
				  const uint8_t token[20], const uint8_t to[20], const uint8_t amount[32],
				  uint64_t valid_after, uint64_t valid_before, const uint8_t nonce[32],
				  const char *name, const char *ver)
{
	size_t nlen = strlen(name), vlen = strlen(ver);
	out[0] = NU54_SPEND_RETURN_V2_OP;
	out[1] = chain_code;
	put32(out + 2, account_index);
	put64(out + 6, chain_id);
	memcpy(out + 14, token, 20);
	memcpy(out + 34, to, 20);
	memcpy(out + 54, amount, 32);
	put64(out + 86, valid_after);
	put64(out + 94, valid_before);
	memcpy(out + 102, nonce, 32);
	out[134] = (uint8_t)nlen;
	out[135] = (uint8_t)vlen;
	memcpy(out + 136, name, nlen);
	memcpy(out + 136 + nlen, ver, vlen);
	return 136 + nlen + vlen;
}

static void test_return_v2_0x87(void)
{
	boot_with_seed();
	nu54_spend_accounts accounts = {{2, 2, 2}};
	const uint8_t token[20] = {0x6c, 0xc9, 0xa4, 0x06, 0x94, 0xb6, 0x2d, 0x37, 0x70, 0x8c,
				   0x49, 0x8f, 0x4f, 0x76, 0x7f, 0x13, 0x80, 0x77, 0x65, 0xea};
	const uint8_t reg_ret[20] = {0xaa, 0xbb, 0xcc, 0xdd, 0x01};
	const uint8_t vault_addr[20] = {0xde, 0xad, 0xbe, 0xef, 0x02};
	const uint8_t attacker[20] = {0xba, 0xad, 0xf0, 0x0d, 0x03};
	const uint8_t nonce[32] = {0x99, 0x01};
	const uint64_t now = UINT64_C(1800000000);

	/* 1. Exact preimage equivalence with legacy nu54_spend_return_preimage */
	uint8_t amt_u64[32] = {0};
	put64(amt_u64 + 24, 9500000);
	uint8_t wire[NU54_RETURN_V2_REQ_MAX];
	size_t wlen = build_return_v2_req(wire, NU54_SPEND_CHAIN_STABLENET, 0, 8283, token, reg_ret, amt_u64,
					  0, now + 300, nonce, "NU54 Test USD", "1");
	nu54_hw_v2_return_v2_req req;
	assert(!nu54_hw_v2_return_v2_decode(wire, wlen, &req));
	uint8_t pub[33], from[20], pre_legacy[66], pre_v2[66], pre_spend_v2[66];
	assert(!device_spending_hd_derive_account(NU54_SPEND_CHAIN_STABLENET, 0, pub, from));
	nu54_spend_return_preimage(token, from, reg_ret, 9500000, now + 300, nonce, pre_legacy);
	assert(!nu54_hw_v2_return_v2_preimage(&req, from, pre_v2));
	assert(!nu54_spend_return_preimage_v2(8283, token, (const uint8_t *)"NU54 Test USD", 13,
					      (const uint8_t *)"1", 1, from, reg_ret, amt_u64, 0, now + 300, nonce,
					      pre_spend_v2));
	assert(!memcmp(pre_legacy, pre_v2, 66) && !memcmp(pre_legacy, pre_spend_v2, 66));

	/* 2. Policy checks: unregistered return rejected, wrong destination rejected, registered & vault accepted */
	assert(nu54_hw_v2_return_v2_policy_check(&req, &accounts, reg_ret, false, vault_addr, false, false, now, now) == -1);
	assert(!nu54_hw_v2_return_v2_policy_check(&req, &accounts, reg_ret, true, vault_addr, false, false, now, now));

	/* Attacker destination rejected both unlocked & PIN-locked */
	wlen = build_return_v2_req(wire, NU54_SPEND_CHAIN_STABLENET, 1, 8283, token, attacker, amt_u64,
				   0, now + 300, nonce, "TestKRW3009", "1");
	assert(!nu54_hw_v2_return_v2_decode(wire, wlen, &req));
	assert(nu54_hw_v2_return_v2_policy_check(&req, &accounts, reg_ret, true, vault_addr, true, false, now, now) == -1);
	assert(nu54_hw_v2_return_v2_policy_check(&req, &accounts, reg_ret, true, vault_addr, true, true, now, now) == -1);

	/* WonReturnVault accepted on StableNet 8283 with >uint64 uint256 amount (18 decimals KRWC) */
	uint8_t big_krwc[32] = {0};
	big_krwc[20] = 0x05; /* >> 2^64 */
	big_krwc[31] = 0x01;
	wlen = build_return_v2_req(wire, NU54_SPEND_CHAIN_STABLENET, 1, 8283, token, vault_addr, big_krwc,
				   now - 10, now + 300, nonce, "TestKRW3009", "1");
	assert(!nu54_hw_v2_return_v2_decode(wire, wlen, &req));
	assert(!nu54_hw_v2_return_v2_policy_check(&req, &accounts, reg_ret, true, vault_addr, true, true, now, now));
	assert(nu54_hw_v2_return_v2_is_vault(&req, vault_addr, true));
	assert(!nu54_hw_v2_return_v2_is_vault(&req, vault_addr, false));
	const uint8_t zero20[20] = {0};
	assert(!nu54_hw_v2_return_v2_is_vault(&req, zero20, true));

	/* H-01: Verify ReceiveWithAuthorization typehash constant matches Contract A (0xd099cc...3de8),
	 * vault destination preimage uses ReceiveWithAuthorization, and EOA preimage uses TransferWithAuthorization. */
	static const char recv_type[] =
		"ReceiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)";
	static const uint8_t expected_recv_typehash[32] = {
		0xd0, 0x99, 0xcc, 0x98, 0xef, 0x71, 0x10, 0x7a, 0x61, 0x6c, 0x4f, 0x0f, 0x94, 0x1f, 0x04, 0xc3,
		0x22, 0xd8, 0xe2, 0x54, 0xfe, 0x26, 0xb3, 0xc6, 0x66, 0x8d, 0xb8, 0x7a, 0xae, 0x41, 0x3d, 0xe8,
	};
	uint8_t got_recv_typehash[32];
	nu54_keccak256((const uint8_t *)recv_type, strlen(recv_type), got_recv_typehash);
	assert(!memcmp(got_recv_typehash, expected_recv_typehash, 32));
	/* Sign with derived account index 1 on StableNet targeting WonReturnVault -> ReceiveWithAuthorization */
	uint8_t digest[32], raw_sig[64], sig65[65], recovered[20], reply[NU54_RETURN_V2_REPLY_SIZE];
	uint8_t pre_vault[66], pre_eoa_type[66], wrong_digest[32], wrong_rec[20];
	assert(!device_spending_hd_derive_account(NU54_SPEND_CHAIN_STABLENET, 1, pub, from));
	assert(!nu54_hw_v2_return_v2_preimage_for(&req, from, true, pre_vault));
	assert(!nu54_hw_v2_return_v2_preimage_for(&req, from, false, pre_eoa_type));
	assert(!nu54_hw_v2_return_v2_preimage(&req, from, pre_v2));
	assert(!memcmp(pre_eoa_type, pre_v2, 66)); /* Wrapper defaults to TransferWithAuthorization */
	assert(!memcmp(pre_vault, pre_eoa_type, 34)); /* Identical 0x1901 || domainSeparator */
	assert(memcmp(pre_vault + 34, pre_eoa_type + 34, 32) != 0); /* Distinct structHash */

	/* Independently construct ReceiveWithAuthorization structHash and confirm byte-for-byte parity */
	uint8_t recv_fields[224];
	memset(recv_fields, 0, sizeof(recv_fields));
	memcpy(recv_fields, got_recv_typehash, 32);
	memcpy(recv_fields + 32 + 12, from, 20);
	memcpy(recv_fields + 64 + 12, vault_addr, 20);
	memcpy(recv_fields + 96, big_krwc, 32);
	put64(recv_fields + 128 + 24, now - 10);
	put64(recv_fields + 160 + 24, now + 300);
	memcpy(recv_fields + 192, nonce, 32);
	uint8_t expected_struct_hash[32];
	nu54_keccak256(recv_fields, sizeof(recv_fields), expected_struct_hash);
	assert(!memcmp(pre_vault + 34, expected_struct_hash, 32));

	nu54_keccak256(pre_vault, sizeof(pre_vault), digest);
	nu54_keccak256(pre_eoa_type, sizeof(pre_eoa_type), wrong_digest);
	assert(!device_spending_hd_sign_account(NU54_SPEND_CHAIN_STABLENET, 1, digest, pub, from, raw_sig));
	assert(nu54_sig_finish(digest, raw_sig, from, sig65) == NU54_SIG_OK);
	assert(nu54_sig_recover(digest, sig65, 65, recovered) == NU54_SIG_OK && !memcmp(recovered, from, 20));
	assert(nu54_sig_recover(wrong_digest, sig65, 65, wrong_rec) != NU54_SIG_OK || memcmp(wrong_rec, from, 20) != 0);
	assert(!nu54_hw_v2_return_v2_encode_reply(0, sig65, reply) && reply[0] == 0x87 && reply[1] == 0);

	/* Precedence edge case: when authorized_return_vault == registered_evm_return on StableNet,
	 * nu54_hw_v2_return_v2_is_vault returns true (ReceiveWithAuthorization takes precedence);
	 * on Sepolia, nu54_hw_v2_return_v2_is_vault returns false (TransferWithAuthorization). */
	assert(nu54_hw_v2_return_v2_is_vault(&req, vault_addr, true));
	assert(!nu54_hw_v2_return_v2_policy_check(&req, &accounts, vault_addr, true, vault_addr, true, false, now, now));

	/* Sepolia 11155111 account index 1: vault (StableNet-only) rejected, registered EVM return accepted */
	wlen = build_return_v2_req(wire, NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 1, 11155111, token, vault_addr, amt_u64,
				   0, now + 300, nonce, "TestUSDC3009", "2");
	assert(!nu54_hw_v2_return_v2_decode(wire, wlen, &req));
	assert(!nu54_hw_v2_return_v2_is_vault(&req, vault_addr, true));
	assert(nu54_hw_v2_return_v2_policy_check(&req, &accounts, reg_ret, true, vault_addr, true, false, now, now) == -1);
	wlen = build_return_v2_req(wire, NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 1, 11155111, token, reg_ret, amt_u64,
				   0, now + 300, nonce, "TestUSDC3009", "2");
	assert(!nu54_hw_v2_return_v2_decode(wire, wlen, &req));
	assert(!nu54_hw_v2_return_v2_is_vault(&req, vault_addr, true));
	assert(!nu54_hw_v2_return_v2_policy_check(&req, &accounts, reg_ret, true, vault_addr, true, false, now, now));

	/* Wrong chainCode (3 = BTC) or chainId mismatch (chainCode 1 with 11155111) rejected at decode */
	wlen = build_return_v2_req(wire, NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, 8283, token, reg_ret, amt_u64,
				   0, now + 300, nonce, "TestUSDC3009", "2");
	assert(nu54_hw_v2_return_v2_decode(wire, wlen, &req) == -1);
	wlen = build_return_v2_req(wire, NU54_SPEND_CHAIN_STABLENET, 0, 11155111, token, reg_ret, amt_u64,
				   0, now + 300, nonce, "TestUSDC3009", "2");
	assert(nu54_hw_v2_return_v2_decode(wire, wlen, &req) == -1);

	/* Inactive account index 3 rejected by policy */
	wlen = build_return_v2_req(wire, NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 3, 11155111, token, reg_ret, amt_u64,
				   0, now + 300, nonce, "TestUSDC3009", "2");
	assert(!nu54_hw_v2_return_v2_decode(wire, wlen, &req));
	assert(nu54_hw_v2_return_v2_policy_check(&req, &accounts, reg_ret, true, vault_addr, false, false, now, now) == -1);

	/* Staging & one-time consume via nu54_spend_stage/consume */
	wlen = build_return_v2_req(wire, NU54_SPEND_CHAIN_STABLENET, 1, 8283, token, reg_ret, big_krwc,
				   0, now + 200, nonce, "TestKRW3009", "1");
	nu54_v2_link link = {.profile = NU54_V2_MANAGEMENT, .local = NU54_V2_BOARD, .peer = NU54_V2_OWNER,
			     .pending_expiry = now + 60};
	memset(link.pending_id, 7, sizeof(link.pending_id));
	memset(link.epoch, 8, sizeof(link.epoch));
	nu54_v2_request v2req = {.command = NU54_V2_MANAGE, .expires = now + 60, .payload = wire, .payload_length = wlen};
	memcpy(v2req.id, link.pending_id, 16);
	nu54_spend_action staged = {0}, out = {0};
	assert(!nu54_spend_stage(&staged, &link, &v2req, now, now, 1, 99));
	assert(staged.pending && staged.op == 0x87 && staged.chain == 1 && staged.index == 1 && staged.chain_id == 8283);
	assert(nu54_spend_consume(&staged, &link, now + 5, 1, 99, &out));
	assert(!memcmp(out.amount_u256, big_krwc, 32));
	assert(!nu54_spend_consume(&staged, &link, now + 5, 1, 99, &out));
	puts("ok 0x87 multi-account uint256 EIP-3009 return preimage, policy, signing & staging");
}

/* Minimal canonical RLP encoder for EIP-1559 type-2 unsigned transactions */
static size_t rlp_bytes(uint8_t *out, const uint8_t *in, size_t len)
{
	if (len == 1 && in[0] < 0x80) {
		out[0] = in[0];
		return 1;
	}
	if (len <= 55) {
		out[0] = (uint8_t)(0x80 + len);
		memcpy(out + 1, in, len);
		return 1 + len;
	}
	out[0] = 0xb8;
	out[1] = (uint8_t)len;
	memcpy(out + 2, in, len);
	return 2 + len;
}

static size_t rlp_u64(uint8_t *out, uint64_t v)
{
	if (!v) { out[0] = 0x80; return 1; }
	uint8_t tmp[8];
	size_t n = 0;
	for (uint64_t t = v; t; t >>= 8) ++n;
	for (size_t i = n; i; --i, v >>= 8) tmp[i - 1] = (uint8_t)v;
	return rlp_bytes(out, tmp, n);
}

static size_t build_eip1559(uint8_t out[NU54_EVM_TX_MAX], uint64_t chain_id, uint64_t nonce,
			    uint64_t tip, uint64_t max_fee, uint64_t gas, const uint8_t to[20],
			    uint64_t value, const uint8_t *data, size_t data_len)
{
	uint8_t body[NU54_EVM_TX_MAX];
	size_t at = 0;
	at += rlp_u64(body + at, chain_id);
	at += rlp_u64(body + at, nonce);
	at += rlp_u64(body + at, tip);
	at += rlp_u64(body + at, max_fee);
	at += rlp_u64(body + at, gas);
	at += rlp_bytes(body + at, to, 20);
	at += rlp_u64(body + at, value);
	at += rlp_bytes(body + at, data, data_len);
	body[at++] = 0xc0; /* empty access list */
	size_t hdr = 0;
	out[hdr++] = 0x02;
	if (at <= 55) {
		out[hdr++] = (uint8_t)(0xc0 + at);
	} else {
		out[hdr++] = 0xf8;
		out[hdr++] = (uint8_t)at;
	}
	memcpy(out + hdr, body, at);
	return hdr + at;
}

static void test_return_evm_0x88(void)
{
	boot_with_seed();
	nu54_spend_accounts accounts = {{2, 2, 2}};
	const uint8_t reg_ret[20] = {0xaa, 0xbb, 0xcc, 0xdd, 0x01};
	const uint8_t attacker[20] = {0xde, 0xad, 0x00, 0x00, 0x99};
	const uint8_t usdc[20] = {0x40, 0x6c, 0x5d, 0xf7, 0xd2, 0x47, 0x0f, 0xf1, 0x48, 0xe4,
				  0x57, 0xfa, 0xbe, 0xb0, 0x83, 0xbc, 0x40, 0x1e, 0xc7, 0xc0};

	/* 1. Valid Sepolia native ETH return */
	uint8_t rlp[NU54_EVM_TX_MAX];
	size_t rlp_len = build_eip1559(rlp, 11155111, 7, 1000000000ULL, 2000000000ULL, 21000, reg_ret,
				       1000000000000000ULL, NULL, 0);
	uint8_t req_buf[NU54_RETURN_EVM_HEADER_SIZE + NU54_EVM_TX_MAX];
	req_buf[0] = NU54_SPEND_RETURN_EVM_OP;
	req_buf[1] = NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA;
	put32(req_buf + 2, 1);
	put16(req_buf + 6, (uint16_t)rlp_len);
	memcpy(req_buf + 8, rlp, rlp_len);

	nu54_hw_v2_return_evm_req req;
	nu54_evm_intent intent;
	assert(!nu54_hw_v2_return_evm_decode(req_buf, 8 + rlp_len, &req));
	/* Reject if return address not registered */
	assert(nu54_hw_v2_validate_evm_return(&req, &accounts, reg_ret, false, NULL, UINT64_C(100000000000000), &intent) == -1);
	/* Accept when registered */
	assert(!nu54_hw_v2_validate_evm_return(&req, &accounts, reg_ret, true, NULL, UINT64_C(100000000000000), &intent));
	assert(intent.chain == 11155111 && !memcmp(intent.recipient, reg_ret, 20));

	/* Sign & serialize */
	uint8_t pub[33], from[20], raw_sig[64], sig65[65], signed_tx[NU54_EVM_SIGNED_MAX];
	size_t signed_len = 0, reply_len = 0;
	uint8_t reply[NU54_RETURN_EVM_REPLY_HEADER_SIZE + NU54_EVM_SIGNED_MAX];
	assert(!device_spending_hd_sign_account(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 1, intent.digest, pub, from, raw_sig));
	assert(nu54_sig_finish(intent.digest, raw_sig, from, sig65) == NU54_SIG_OK);
	nu54_evm_policy pol = {.chain = 11155111, .total_fee_limit = UINT64_C(100000000000000)};
	assert(!nu54_evm_serialize(req.rlp, req.rlp_len, &pol, sig65, signed_tx, &signed_len));
	assert(!nu54_hw_v2_return_evm_encode_reply(signed_tx, signed_len, reply, sizeof(reply), &reply_len));
	assert(reply[0] == 0x88 && reply_len == 3 + signed_len);

	/* 2. Reject wrong native destination */
	rlp_len = build_eip1559(rlp, 11155111, 7, 1000000000ULL, 2000000000ULL, 21000, attacker,
				1000000000000000ULL, NULL, 0);
	put16(req_buf + 6, (uint16_t)rlp_len);
	memcpy(req_buf + 8, rlp, rlp_len);
	assert(!nu54_hw_v2_return_evm_decode(req_buf, 8 + rlp_len, &req));
	assert(nu54_hw_v2_validate_evm_return(&req, &accounts, reg_ret, true, NULL, UINT64_C(100000000000000), &intent) == -1);

	/* 3. Valid ERC-20 transfer(address,uint256) to registered return */
	uint8_t calldata[68] = {0xa9, 0x05, 0x9c, 0xbb};
	memcpy(calldata + 16, reg_ret, 20);
	put64(calldata + 60, 5000000);
	rlp_len = build_eip1559(rlp, 11155111, 8, 1000000000ULL, 2000000000ULL, 65000, usdc, 0, calldata, 68);
	put16(req_buf + 6, (uint16_t)rlp_len);
	memcpy(req_buf + 8, rlp, rlp_len);
	assert(!nu54_hw_v2_return_evm_decode(req_buf, 8 + rlp_len, &req));
	assert(!nu54_hw_v2_validate_evm_return(&req, &accounts, reg_ret, true, usdc, UINT64_C(1000000000000000), &intent));

	/* 4. Reject ERC-20 transfer to attacker & reject approve() selector */
	memcpy(calldata + 16, attacker, 20);
	rlp_len = build_eip1559(rlp, 11155111, 8, 1000000000ULL, 2000000000ULL, 65000, usdc, 0, calldata, 68);
	put16(req_buf + 6, (uint16_t)rlp_len);
	memcpy(req_buf + 8, rlp, rlp_len);
	assert(!nu54_hw_v2_return_evm_decode(req_buf, 8 + rlp_len, &req));
	assert(nu54_hw_v2_validate_evm_return(&req, &accounts, reg_ret, true, usdc, UINT64_C(1000000000000000), &intent) == -1);

	calldata[0] = 0x09; calldata[1] = 0x5e; calldata[2] = 0xa7; calldata[3] = 0xb3; /* approve */
	memcpy(calldata + 16, reg_ret, 20);
	rlp_len = build_eip1559(rlp, 11155111, 8, 1000000000ULL, 2000000000ULL, 65000, usdc, 0, calldata, 68);
	put16(req_buf + 6, (uint16_t)rlp_len);
	memcpy(req_buf + 8, rlp, rlp_len);
	assert(!nu54_hw_v2_return_evm_decode(req_buf, 8 + rlp_len, &req));
	assert(nu54_hw_v2_validate_evm_return(&req, &accounts, reg_ret, true, usdc, UINT64_C(1000000000000000), &intent) == -1);

	/* 5. Reject wrong chainCode (BTC=3) and chainId mismatch (Sepolia tx under StableNet chainCode=1) */
	req_buf[1] = NU54_SPEND_CHAIN_BITCOIN_TESTNET;
	assert(nu54_hw_v2_return_evm_decode(req_buf, 8 + rlp_len, &req) == -1);
	rlp_len = build_eip1559(rlp, 11155111, 7, 1000000000ULL, 2000000000ULL, 21000, reg_ret,
				1000000000000000ULL, NULL, 0);
	req_buf[1] = NU54_SPEND_CHAIN_STABLENET;
	put16(req_buf + 6, (uint16_t)rlp_len);
	memcpy(req_buf + 8, rlp, rlp_len);
	assert(!nu54_hw_v2_return_evm_decode(req_buf, 8 + rlp_len, &req));
	assert(nu54_hw_v2_validate_evm_return(&req, &accounts, reg_ret, true, NULL, UINT64_C(100000000000000), &intent) == -1);
	puts("ok 0x88 Sepolia/EVM EIP-1559 native & ERC-20 return validation & signing");
}

/* ---- Helpers for 0x8b & 0x89 BTC PSBT tests ---- */
static int btc_hash256(const uint8_t *data, size_t len, uint8_t out[32])
{
	uint8_t first[32];
	unsigned int w = 0;
	if (EVP_Digest(data, len, first, &w, EVP_sha256(), NULL) != 1 || w != 32) return -1;
	return EVP_Digest(first, 32, out, &w, EVP_sha256(), NULL) == 1 && w == 32 ? 0 : -1;
}

static int btc_derive_cb(void *wallet, uint32_t branch, uint32_t index, uint8_t pub[33], uint8_t hash[20])
{
	(void)wallet;
	return device_spending_hd_btc_derive(branch, index, pub, hash);
}

static int btc_sign_cb(void *wallet, const nu54_btc_input *in, uint8_t rs[64])
{
	(void)wallet;
	return device_spending_hd_btc_sign(in->branch, in->index, in->pubkey, in->digest, rs);
}

static void put32_le(uint8_t *p, uint32_t v)
{
	p[0] = (uint8_t)v; p[1] = (uint8_t)(v >> 8); p[2] = (uint8_t)(v >> 16); p[3] = (uint8_t)(v >> 24);
}
static void put64_le(uint8_t *p, uint64_t v)
{
	for (int i = 0; i < 8; ++i) p[i] = (uint8_t)(v >> (8 * i));
}

static size_t append_varbytes(uint8_t *dst, const uint8_t *src, size_t len)
{
	size_t at = 0;
	if (len < 253) {
		dst[at++] = (uint8_t)len;
	} else {
		dst[at++] = 253;
		dst[at++] = (uint8_t)len;
		dst[at++] = (uint8_t)(len >> 8);
	}
	memcpy(dst + at, src, len);
	return at + len;
}

static size_t build_btc_psbt(uint8_t *out, uint32_t fp, const uint8_t in_pub[33], const uint8_t in_hash[20],
			     uint32_t in_index, uint64_t in_sats,
			     const uint8_t *out0_script, uint8_t out0_len, uint64_t out0_sats,
			     bool has_change, const uint8_t chg_pub[33], const uint8_t chg_hash[20],
			     uint32_t chg_index, uint64_t chg_sats)
{
	/* Parent tx (stripped legacy encoding) with 1 output paying in_hash P2WPKH */
	uint8_t parent[128];
	size_t plen = 0;
	put32_le(parent + plen, 2); plen += 4;
	parent[plen++] = 1; /* 1 input */
	memset(parent + plen, 0xaa, 32); plen += 32;
	put32_le(parent + plen, 0); plen += 4;
	parent[plen++] = 0; /* empty scriptSig */
	put32_le(parent + plen, 0xffffffffu); plen += 4;
	parent[plen++] = 1; /* 1 output */
	put64_le(parent + plen, in_sats); plen += 8;
	uint8_t in_script[22];
	assert(!nu54_spend_btc_p2wpkh_script(in_hash, in_script));
	plen += append_varbytes(parent + plen, in_script, 22);
	put32_le(parent + plen, 0); plen += 4;

	uint8_t parent_txid[32];
	assert(!btc_hash256(parent, plen, parent_txid));

	/* Unsigned spending tx */
	uint8_t utx[256];
	size_t ulen = 0;
	put32_le(utx + ulen, 2); ulen += 4;
	utx[ulen++] = 1;
	memcpy(utx + ulen, parent_txid, 32); ulen += 32;
	put32_le(utx + ulen, 0); ulen += 4;
	utx[ulen++] = 0; /* empty scriptSig */
	put32_le(utx + ulen, 0xfffffffdu); ulen += 4;
	utx[ulen++] = has_change ? 2 : 1;
	put64_le(utx + ulen, out0_sats); ulen += 8;
	ulen += append_varbytes(utx + ulen, out0_script, out0_len);
	if (has_change) {
		uint8_t chg_script[22];
		assert(!nu54_spend_btc_p2wpkh_script(chg_hash, chg_script));
		put64_le(utx + ulen, chg_sats); ulen += 8;
		ulen += append_varbytes(utx + ulen, chg_script, 22);
	}
	put32_le(utx + ulen, 0); ulen += 4;

	/* Assemble PSBT */
	size_t at = 0;
	static const uint8_t magic[5] = {'p', 's', 'b', 't', 0xff};
	memcpy(out + at, magic, 5); at += 5;
	/* Global map: key 0x00 = unsigned tx */
	out[at++] = 1; out[at++] = 0;
	at += append_varbytes(out + at, utx, ulen);
	out[at++] = 0; /* end global */

	/* Input 0 map: key 0x00 (non_witness_utxo), key 0x06 || pubkey (bip32 derivation) */
	out[at++] = 1; out[at++] = 0;
	at += append_varbytes(out + at, parent, plen);
	out[at++] = 34; out[at++] = 6;
	memcpy(out + at, in_pub, 33); at += 33;
	uint8_t deriv[24];
	put32_le(deriv + 0, fp);
	put32_le(deriv + 4, 0x80000000u | 84u);
	put32_le(deriv + 8, 0x80000000u | 1u);
	put32_le(deriv + 12, 0x80000000u | 0u);
	put32_le(deriv + 16, 0u);
	put32_le(deriv + 20, in_index);
	at += append_varbytes(out + at, deriv, 24);
	out[at++] = 0; /* end input 0 */

	/* Output 0 map (external return) */
	out[at++] = 0;

	/* Output 1 map (change derivation) */
	if (has_change) {
		out[at++] = 34; out[at++] = 2;
		memcpy(out + at, chg_pub, 33); at += 33;
		put32_le(deriv + 16, 1u); /* branch 1 = change */
		put32_le(deriv + 20, chg_index);
		at += append_varbytes(out + at, deriv, 24);
		out[at++] = 0;
	}
	return at;
}

static void test_btc_return_0x8b_and_0x89(void)
{
	boot_with_seed();
	nu54_spend_accounts accounts = {{2, 2, 2}};

	/* 1. 0x8b BTC script validation & set-once storage */
	uint8_t p2wpkh[22] = {0x00, 0x14, 0x11, 0x22, 0x33, 0x44, 0x55};
	uint8_t p2wsh[34] = {0x00, 0x20, 0xaa, 0xbb, 0xcc};
	uint8_t p2tr[34] = {0x51, 0x20, 0xdd, 0xee, 0xff};
	uint8_t bad_zero[22] = {0x00, 0x14};
	uint8_t bad_opret[22] = {0x6a, 0x14, 0x01};
	assert(nu54_hw_v2_btc_script_valid(p2wpkh, 22));
	assert(nu54_hw_v2_btc_script_valid(p2wsh, 34));
	assert(nu54_hw_v2_btc_script_valid(p2tr, 34));
	assert(!nu54_hw_v2_btc_script_valid(bad_zero, 22));
	assert(!nu54_hw_v2_btc_script_valid(bad_opret, 22));
	assert(!nu54_hw_v2_btc_script_valid(p2wpkh, 21));

	/* Query unset, set once, reject second set */
	uint8_t stored[34], slen = 0;
	assert(!device_spending_btc_return(stored, &slen));
	assert(!device_spending_set_btc_return(p2wpkh, 22));
	assert(device_spending_set_btc_return(p2wsh, 34) == -1); /* set-once! */
	assert(device_spending_btc_return(stored, &slen) && slen == 22 && !memcmp(stored, p2wpkh, 22));

	/* Decode 0x8b query & set wire payloads */
	uint8_t qwire[3] = {NU54_SPEND_SET_BTC_RETURN_OP, NU54_BTC_RETURN_QUERY, 0};
	nu54_hw_v2_btc_return_req breq;
	assert(!nu54_hw_v2_btc_return_decode(qwire, 3, &breq) && breq.action == 0);
	uint8_t swire[25] = {NU54_SPEND_SET_BTC_RETURN_OP, NU54_BTC_RETURN_SET, 22};
	memcpy(swire + 3, p2wpkh, 22);
	assert(!nu54_hw_v2_btc_return_decode(swire, 25, &breq) && breq.action == 1 && breq.script_len == 22);
	uint8_t breply[40];
	size_t breply_len = 0;
	assert(!nu54_hw_v2_btc_return_encode_reply(true, stored, slen, breply, sizeof(breply), &breply_len));
	assert(breply_len == 25 && breply[0] == 0x8b && breply[1] == 1 && breply[2] == 22);

	/* 2. 0x89 PSBT return validation & SegWit signing with change output */
	uint8_t in_pub[33], in_hash[20], chg_pub[33], chg_hash[20];
	assert(!device_spending_hd_btc_derive(0, 0, in_pub, in_hash));
	assert(!device_spending_hd_btc_derive(1, 0, chg_pub, chg_hash));
	const uint32_t fp = 0x12345678u;
	const nu54_btc_policy btc_pol = {.hash256 = btc_hash256, .derive = btc_derive_cb, .wallet = NULL,
					 .fingerprint = fp, .coin = 1, .account = 0, .max_fee = 5000};

	uint8_t psbt[1024];
	size_t psbt_len = build_btc_psbt(psbt, fp, in_pub, in_hash, 0, 100000, p2wpkh, 22, 80000,
					 true, chg_pub, chg_hash, 0, 19000);
	uint8_t req89[NU54_RETURN_BTC_HEADER_SIZE + 1024];
	req89[0] = NU54_SPEND_RETURN_BTC_OP;
	req89[1] = NU54_SPEND_CHAIN_BITCOIN_TESTNET;
	put32(req89 + 2, 0);
	put16(req89 + 6, (uint16_t)psbt_len);
	memcpy(req89 + 8, psbt, psbt_len);

	nu54_hw_v2_return_btc_req rbtc;
	nu54_btc_intent bintent;
	assert(!nu54_hw_v2_return_btc_decode(req89, 8 + psbt_len, &rbtc));
	/* Reject if no BTC return script registered */
	assert(nu54_hw_v2_validate_btc_return(&rbtc, &accounts, NULL, 0, &btc_pol, &bintent) == -1);
	/* Accept valid return + verified change */
	assert(!nu54_hw_v2_validate_btc_return(&rbtc, &accounts, stored, slen, &btc_pol, &bintent));
	assert(bintent.fee == 1000 && bintent.output_count == 2 && !bintent.outputs[0].change && bintent.outputs[1].change);

	/* Finalize SegWit tx */
	uint8_t signed_tx[NU54_BTC_SIGNED_MAX], btc_reply[NU54_RETURN_BTC_REPLY_HEADER_SIZE + NU54_BTC_SIGNED_MAX];
	size_t signed_len = 0, btc_reply_len = 0;
	assert(!nu54_btc_finalize(rbtc.psbt, rbtc.psbt_len, &btc_pol, bintent.commitment, btc_sign_cb,
				  signed_tx, sizeof(signed_tx), &signed_len));
	assert(signed_len > 100 && signed_tx[4] == 0x00 && signed_tx[5] == 0x01); /* SegWit marker & flag */
	assert(!nu54_hw_v2_return_btc_encode_reply(signed_tx, signed_len, btc_reply, sizeof(btc_reply), &btc_reply_len));
	assert(btc_reply[0] == 0x89 && btc_reply_len == 3 + signed_len);

	/* 3. Reject PSBT paying an attacker scriptPubKey */
	uint8_t evil_script[22] = {0x00, 0x14, 0xde, 0xad, 0xbe, 0xef};
	psbt_len = build_btc_psbt(psbt, fp, in_pub, in_hash, 0, 100000, evil_script, 22, 80000,
				  true, chg_pub, chg_hash, 0, 19000);
	put16(req89 + 6, (uint16_t)psbt_len);
	memcpy(req89 + 8, psbt, psbt_len);
	assert(!nu54_hw_v2_return_btc_decode(req89, 8 + psbt_len, &rbtc));
	assert(nu54_hw_v2_validate_btc_return(&rbtc, &accounts, stored, slen, &btc_pol, &bintent) == -1);

	/* 4. Reject wrong chainCode (EVM chain 1) */
	req89[1] = NU54_SPEND_CHAIN_STABLENET;
	assert(nu54_hw_v2_return_btc_decode(req89, 8 + psbt_len, &rbtc) == -1);

	/* 5. Enforce 1984B PSBT framing ceiling (accept 1984, reject 1985) */
	assert(NU54_RETURN_BTC_PSBT_MAX == 1984u && NU54_BTC_PSBT_MAX == 1984u);
	static uint8_t max_req[NU54_RETURN_BTC_HEADER_SIZE + 1985];
	memset(max_req, 0xaa, sizeof(max_req));
	max_req[0] = NU54_SPEND_RETURN_BTC_OP;
	max_req[1] = NU54_SPEND_CHAIN_BITCOIN_TESTNET;
	put32(max_req + 2, 0);
	put16(max_req + 6, 1984u);
	assert(!nu54_hw_v2_return_btc_decode(max_req, NU54_RETURN_BTC_HEADER_SIZE + 1984u, &rbtc) && rbtc.psbt_len == 1984u);
	put16(max_req + 6, 1985u);
	assert(nu54_hw_v2_return_btc_decode(max_req, NU54_RETURN_BTC_HEADER_SIZE + 1985u, &rbtc) == -1);

	/* 6. P2TR (0x51 0x20 <32B>) and P2WSH (0x00 0x20 <32B>) return outputs accepted consistently across 0x8b & 0x89 */
	psbt_len = build_btc_psbt(psbt, fp, in_pub, in_hash, 0, 100000, p2tr, 34, 80000,
				  true, chg_pub, chg_hash, 0, 19000);
	req89[1] = NU54_SPEND_CHAIN_BITCOIN_TESTNET;
	put16(req89 + 6, (uint16_t)psbt_len);
	memcpy(req89 + 8, psbt, psbt_len);
	assert(!nu54_hw_v2_return_btc_decode(req89, 8 + psbt_len, &rbtc));
	assert(!nu54_hw_v2_validate_btc_return(&rbtc, &accounts, p2tr, 34, &btc_pol, &bintent));
	assert(bintent.fee == 1000 && bintent.outputs[0].length == 34 && bintent.outputs[0].script[0] == 0x51u);
	assert(!nu54_btc_finalize(rbtc.psbt, rbtc.psbt_len, &btc_pol, bintent.commitment, btc_sign_cb,
				  signed_tx, sizeof(signed_tx), &signed_len) && signed_len > 100);

	psbt_len = build_btc_psbt(psbt, fp, in_pub, in_hash, 0, 100000, p2wsh, 34, 99000,
				  false, chg_pub, chg_hash, 0, 0);
	put16(req89 + 6, (uint16_t)psbt_len);
	memcpy(req89 + 8, psbt, psbt_len);
	assert(!nu54_hw_v2_return_btc_decode(req89, 8 + psbt_len, &rbtc));
	assert(!nu54_hw_v2_validate_btc_return(&rbtc, &accounts, p2wsh, 34, &btc_pol, &bintent));
	assert(!nu54_btc_finalize(rbtc.psbt, rbtc.psbt_len, &btc_pol, bintent.commitment, btc_sign_cb,
				  signed_tx, sizeof(signed_tx), &signed_len) && signed_len > 100);
	puts("ok 0x8b BTC return registration & 0x89 BIP-143 P2WPKH/P2WSH/P2TR PSBT validation/signing + 1984B clamp");
}

/* ---- PIN 10-failure lockout -> SW1-only fixed return flow ---- */
struct pin_mem { uint8_t fails; const char *secret; };
static int pin_read(void *ctx, uint8_t *c) { *c = ((struct pin_mem *)ctx)->fails; return 0; }
static int pin_write(void *ctx, uint8_t c) { ((struct pin_mem *)ctx)->fails = c; return 0; }
static bool pin_verify(void *ctx, const char *p, size_t l)
{
	const char *s = ((struct pin_mem *)ctx)->secret;
	return l == strlen(s) && memcmp(p, s, l) == 0;
}

static void test_pin_lockout_sw1_return_flow(void)
{
	struct pin_mem mem = {.fails = 0, .secret = "1593"};
	nu54_pin_attempt_storage store = {.context = &mem, .read_count = pin_read,
					  .write_count = pin_write, .verify = pin_verify};
	/* 9 wrong PINs -> backoff waits, not yet locked */
	for (int i = 0; i < 9; ++i) {
		assert(nu54_pin_attempt_lockable(&store, "0000", 4, true) == NU54_PIN_WRONG);
		assert(!nu54_pin_locked(mem.fails, true));
	}
	assert(nu54_pin_wait_seconds(9) == 3600);
	/* 10th wrong PIN locks permanently (pinWait = 0x7fffffff) */
	assert(nu54_pin_attempt_lockable(&store, "0000", 4, true) == NU54_PIN_LOCKED);
	assert(nu54_pin_locked(mem.fails, true));
	/* Even the correct PIN is refused once locked */
	assert(nu54_pin_attempt_lockable(&store, "1593", 4, true) == NU54_PIN_LOCKED);

	/* Status reports pinWait = 0x7fffffff while locked, then 0x7ffffffe after SW1-only return */
	nu54_hw_v2_status st = {0}, dec = {0};
	uint8_t buf[80];
	size_t used = 0;
	st.evm_return_set = true;
	memset(st.primary_account, 0x11, 20);
	memset(st.evm_return_address, 0x22, 20);
	st.pin_wait = NU54_PIN_WAIT_LOCKED;
	st.capabilities = NU54_SPEND_CAP_V2_BASE;
	st.device_mode = NU54_DEVICE_MODE_PERSONAL;
	st.pin_fail_count = NU54_PIN_MAX_FAILURES;
	assert(!nu54_hw_v2_status_encode(&st, true, buf, sizeof(buf), &used));
	assert(!nu54_hw_v2_status_decode(buf, used, &dec) && dec.pin_wait == 0x7fffffffu && dec.pin_fail_count == 10);

	/* SW1-only 0x87 return to fixed address succeeds under pin_locked=true; wrong dest fails */
	nu54_spend_accounts accounts = {{1, 1, 0}};
	const uint8_t token[20] = {0x6c};
	const uint8_t attacker[20] = {0xee};
	const uint8_t nonce[32] = {0x77};
	uint8_t amt[32] = {0}; amt[31] = 100;
	uint8_t wire[NU54_RETURN_V2_REQ_MAX];
	nu54_hw_v2_return_v2_req req;
	size_t wlen = build_return_v2_req(wire, 1, 0, 8283, token, attacker, amt, 0, 1800000100ULL, nonce, "TestKRW3009", "1");
	assert(!nu54_hw_v2_return_v2_decode(wire, wlen, &req));
	assert(nu54_hw_v2_return_v2_policy_check(&req, &accounts, st.evm_return_address, true, NULL, false, true,
						 1800000000ULL, 1800000000ULL) == -1);
	wlen = build_return_v2_req(wire, 1, 0, 8283, token, st.evm_return_address, amt, 0, 1800000100ULL, nonce, "TestKRW3009", "1");
	assert(!nu54_hw_v2_return_v2_decode(wire, wlen, &req));
	assert(!nu54_hw_v2_return_v2_policy_check(&req, &accounts, st.evm_return_address, true, NULL, false, true,
						 1800000000ULL, 1800000000ULL));

	/* After SW1-only return, pinWait becomes 0x7ffffffe (LOCKED_RETURNED) */
	st.pin_wait = NU54_PIN_WAIT_LOCKED_RETURNED;
	assert(!nu54_hw_v2_status_encode(&st, true, buf, sizeof(buf), &used));
	assert(!nu54_hw_v2_status_decode(buf, used, &dec) && dec.pin_wait == 0x7ffffffeu);
	puts("ok PIN 10-failure lockout -> SW1-only fixed return flow (0x7fffffff -> 0x7ffffffe)");
}

int main(void)
{
	test_status_v1_v2_compat();
	test_return_v2_0x87();
	test_return_evm_0x88();
	test_btc_return_0x8b_and_0x89();
	test_pin_lockout_sw1_return_flow();
	puts("spending v2 return: all passed");
	return 0;
}
