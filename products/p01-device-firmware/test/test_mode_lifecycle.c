/* Mode lifecycle (0x8d: Factory <-> Rental / Personal), Ed25519 wipe attestation & crash-safe
 * zeroization journal (WIPE_JOURNAL_UID = 0x5575) power-loss recovery tests. */
#include "../core/include/nu54_hw_v2.h"

#include <openssl/evp.h>

#include <assert.h>
#include <setjmp.h>
#include <stdio.h>
#include <string.h>

/* ---- OpenSSL Ed25519 sign/verify helpers for device key & operator key ---- */
static int ed25519_sign(void *ctx, const uint8_t *msg, size_t len, uint8_t sig64[64])
{
	EVP_PKEY *key = (EVP_PKEY *)ctx;
	EVP_MD_CTX *md = EVP_MD_CTX_new();
	size_t slen = 64;
	int ok = md && EVP_DigestSignInit(md, NULL, NULL, NULL, key) == 1 &&
		 EVP_DigestSign(md, sig64, &slen, msg, len) == 1 && slen == 64;
	EVP_MD_CTX_free(md);
	return ok ? 0 : -1;
}

static int ed25519_verify(void *ctx, const uint8_t *msg, size_t len, const uint8_t sig64[64])
{
	EVP_PKEY *key = (EVP_PKEY *)ctx;
	EVP_MD_CTX *md = EVP_MD_CTX_new();
	int ok = md && EVP_DigestVerifyInit(md, NULL, NULL, NULL, key) == 1 &&
		 EVP_DigestVerify(md, sig64, 64, msg, len) == 1;
	EVP_MD_CTX_free(md);
	return ok ? 0 : -1;
}

/* ---- Simulated persistent storage with injectable power cuts ---- */
struct mock_store {
	bool has_journal;
	uint8_t journal[NU54_WIPE_JOURNAL_SIZE];
	bool has_seed, has_accounts, has_legacy, has_evm_ret, has_btc_ret, has_pin;
	uint8_t ram_secret[64];
	nu54_hw_v2_mode_state persisted_mode;
	bool refuse_remove_seed;
	int writes_left;
	bool cut_after;
	jmp_buf power_cut;
};

static void maybe_cut(struct mock_store *s, bool after)
{
	if (s->writes_left < 0) return;
	if (s->cut_after != after) return;
	if (s->writes_left == 0) {
		s->writes_left = -1;
		longjmp(s->power_cut, 1);
	}
	--s->writes_left;
}

static void step_count(struct mock_store *s)
{
	if (s->writes_left < 0) return;
	if (s->writes_left == 0) {
		s->writes_left = -1;
		longjmp(s->power_cut, 1);
	}
	--s->writes_left;
}

static int s_read_journal(void *ctx, uint8_t raw[NU54_WIPE_JOURNAL_SIZE])
{
	struct mock_store *s = ctx;
	if (!s->has_journal) return 1;
	memcpy(raw, s->journal, NU54_WIPE_JOURNAL_SIZE);
	return 0;
}

static int s_write_journal(void *ctx, const uint8_t raw[NU54_WIPE_JOURNAL_SIZE])
{
	struct mock_store *s = ctx;
	if (!s->cut_after) step_count(s);
	memcpy(s->journal, raw, NU54_WIPE_JOURNAL_SIZE);
	s->has_journal = true;
	if (s->cut_after) step_count(s);
	return 0;
}

static int s_remove_journal(void *ctx)
{
	struct mock_store *s = ctx;
	if (!s->has_journal) return 0;
	if (!s->cut_after) step_count(s);
	memset(s->journal, 0, sizeof(s->journal));
	s->has_journal = false;
	if (s->cut_after) step_count(s);
	return 0;
}

static int s_remove_seed(void *ctx)
{
	struct mock_store *s = ctx;
	if (!s->has_seed) return 0;
	if (s->refuse_remove_seed) return 0; /* lies about removal; verify_all_absent catches it! */
	if (!s->cut_after) step_count(s);
	s->has_seed = false;
	if (s->cut_after) step_count(s);
	return 0;
}

static int s_remove_accounts(void *ctx)
{
	struct mock_store *s = ctx;
	if (!s->has_accounts) return 0;
	if (!s->cut_after) step_count(s);
	s->has_accounts = false;
	if (s->cut_after) step_count(s);
	return 0;
}

static int s_remove_legacy(void *ctx)
{
	struct mock_store *s = ctx;
	if (!s->has_legacy) return 0;
	if (!s->cut_after) step_count(s);
	s->has_legacy = false;
	if (s->cut_after) step_count(s);
	return 0;
}

static int s_remove_evm_ret(void *ctx)
{
	struct mock_store *s = ctx;
	if (!s->has_evm_ret) return 0;
	if (!s->cut_after) step_count(s);
	s->has_evm_ret = false;
	if (s->cut_after) step_count(s);
	return 0;
}

static int s_remove_btc_ret(void *ctx)
{
	struct mock_store *s = ctx;
	if (!s->has_btc_ret) return 0;
	if (!s->cut_after) step_count(s);
	s->has_btc_ret = false;
	if (s->cut_after) step_count(s);
	return 0;
}

static int s_remove_pin(void *ctx)
{
	struct mock_store *s = ctx;
	if (!s->has_pin) return 0;
	if (!s->cut_after) step_count(s);
	s->has_pin = false;
	if (s->cut_after) step_count(s);
	return 0;
}

static bool s_verify_absent(void *ctx)
{
	struct mock_store *s = ctx;
	return !s->has_seed && !s->has_accounts && !s->has_legacy &&
	       !s->has_evm_ret && !s->has_btc_ret && !s->has_pin;
}

static int s_save_mode(void *ctx, const nu54_hw_v2_mode_state *st)
{
	struct mock_store *s = ctx;
	if (!s->cut_after) step_count(s);
	s->persisted_mode = *st;
	if (s->cut_after) step_count(s);
	return 0;
}

static void s_zeroize_ram(void *ctx)
{
	struct mock_store *s = ctx;
	memset(s->ram_secret, 0, sizeof(s->ram_secret));
}

static nu54_hw_v2_wipe_ops make_ops(struct mock_store *s)
{
	(void)maybe_cut;
	return (nu54_hw_v2_wipe_ops){
		.ctx = s,
		.read_journal = s_read_journal,
		.write_journal = s_write_journal,
		.remove_journal = s_remove_journal,
		.remove_seed = s_remove_seed,
		.remove_accounts = s_remove_accounts,
		.remove_legacy_key = s_remove_legacy,
		.remove_evm_return = s_remove_evm_ret,
		.remove_btc_return = s_remove_btc_ret,
		.remove_pin = s_remove_pin,
		.verify_all_absent = s_verify_absent,
		.save_mode_state = s_save_mode,
		.zeroize_ram = s_zeroize_ram,
	};
}

static void populate_active_wallet(struct mock_store *s, uint8_t mode, uint64_t rental_gen)
{
	memset(s, 0, sizeof(*s));
	s->writes_left = -1;
	s->has_seed = s->has_accounts = s->has_legacy = s->has_evm_ret = s->has_btc_ret = s->has_pin = true;
	memset(s->ram_secret, 0xaa, sizeof(s->ram_secret));
	s->persisted_mode.device_mode = mode;
	s->persisted_mode.rental_gen = rental_gen;
	s->persisted_mode.fw_version = 0x00020001u;
	for (uint8_t i = 0; i < 16; ++i) s->persisted_mode.hw_uid[i] = (uint8_t)(0x10 + i);
}

static void test_mode_req_codec(void)
{
	nu54_hw_v2_mode_req req;
	uint8_t buf[100] = {NU54_MODE_LIFECYCLE_OP, NU54_MODE_SUBOP_GET_ATTESTATION};
	assert(!nu54_hw_v2_mode_req_decode(buf, 2, &req) && req.sub_op == 1 && !req.has_nonce);
	buf[2] = 0x77;
	assert(!nu54_hw_v2_mode_req_decode(buf, 34, &req) && req.has_nonce);
	assert(nu54_hw_v2_mode_req_decode(buf, 33, &req) == -1);

	buf[1] = NU54_MODE_SUBOP_ENTER_PERSONAL_OWNER;
	assert(!nu54_hw_v2_mode_req_decode(buf, 2, &req) && req.sub_op == 2 && !req.has_owner_hash);
	assert(!nu54_hw_v2_mode_req_decode(buf, 34, &req) && req.has_owner_hash);

	buf[1] = NU54_MODE_SUBOP_ENTER_RENTAL_PROV;
	memset(buf + 2, 0, 72);
	buf[9] = 5; /* rental_gen = 5 */
	assert(!nu54_hw_v2_mode_req_decode(buf, 74, &req) && req.rental_gen == 5);
	buf[9] = 0; /* rental_gen = 0 rejected */
	assert(nu54_hw_v2_mode_req_decode(buf, 74, &req) == -1);

	buf[1] = NU54_MODE_SUBOP_ZEROIZE_FACTORY;
	memset(buf + 2, 0, 96);
	assert(nu54_hw_v2_mode_req_decode(buf, 98, &req) == -1); /* zero nonce rejected */
	buf[2] = 0x44;
	assert(!nu54_hw_v2_mode_req_decode(buf, 98, &req) && req.has_nonce);

	buf[1] = 5;
	assert(nu54_hw_v2_mode_req_decode(buf, 2, &req) == -1);
	puts("ok 0x8d mode lifecycle request codec");
}

static void test_lifecycle_transitions_and_ed25519_attestation(void)
{
	EVP_PKEY *device_key = EVP_PKEY_Q_keygen(NULL, NULL, "ED25519");
	EVP_PKEY *operator_key = EVP_PKEY_Q_keygen(NULL, NULL, "ED25519");
	EVP_PKEY *wrong_key = EVP_PKEY_Q_keygen(NULL, NULL, "ED25519");
	assert(device_key && operator_key && wrong_key);

	struct mock_store store;
	memset(&store, 0, sizeof(store));
	store.writes_left = -1;
	nu54_hw_v2_mode_state st = {.device_mode = NU54_DEVICE_MODE_FACTORY, .fw_version = 0x00020100u};
	for (uint8_t i = 0; i < 16; ++i) st.hw_uid[i] = (uint8_t)(0x20 + i);
	nu54_hw_v2_wipe_ops ops = make_ops(&store);

	/* 1. FACTORY -> PERSONAL requires SW1 approval */
	assert(nu54_hw_v2_enter_personal(&st, false, s_save_mode, &store) == -1);
	assert(!nu54_hw_v2_enter_personal(&st, true, s_save_mode, &store));
	assert(st.device_mode == NU54_DEVICE_MODE_PERSONAL && st.zeroized_flag == 0);

	/* 2. Direct PERSONAL -> RENTAL refused (must zeroize first) */
	uint8_t stmt[48], op_sig[64];
	assert(!nu54_hw_v2_mode_rental_statement(st.hw_uid, 1, stmt));
	assert(!ed25519_sign(operator_key, stmt, sizeof(stmt), op_sig));
	assert(nu54_hw_v2_enter_rental(&st, 1, op_sig, ed25519_verify, operator_key, s_save_mode, &store) == -1);

	/* 3. Zeroize PERSONAL -> FACTORY + verify 128B Ed25519 attestation */
	store.has_seed = store.has_accounts = store.has_evm_ret = store.has_btc_ret = store.has_pin = true;
	memset(store.ram_secret, 0x55, sizeof(store.ram_secret));
	uint8_t seed_hash[32], wipe_nonce[32];
	memset(seed_hash, 0xa1, 32);
	memset(wipe_nonce, 0xb2, 32);
	assert(!nu54_hw_v2_zeroize(&st, seed_hash, wipe_nonce, &ops));
	assert(st.device_mode == NU54_DEVICE_MODE_FACTORY && st.zeroized_flag == 1);
	assert(!memcmp(st.prev_seed_digest, seed_hash, 32));
	assert(s_verify_absent(&store) && !store.has_journal && store.ram_secret[0] == 0);

	uint8_t attest[NU54_MODE_ATTEST_SIZE];
	assert(!nu54_hw_v2_mode_attest_encode(NU54_MODE_SUBOP_ZEROIZE_FACTORY, &st, ed25519_sign, device_key, attest));
	uint8_t dec_sub = 0, dec_sig[64], preimage[NU54_MODE_ATTEST_PREIMAGE_SIZE];
	nu54_hw_v2_mode_state dec_st = {0};
	assert(!nu54_hw_v2_mode_attest_decode(attest, &dec_sub, &dec_st, dec_sig));
	assert(dec_sub == NU54_MODE_SUBOP_ZEROIZE_FACTORY && dec_st.device_mode == NU54_DEVICE_MODE_FACTORY &&
	       dec_st.zeroized_flag == 1 && dec_st.fw_version == 0x00020100u &&
	       !memcmp(dec_st.prev_seed_digest, seed_hash, 32));
	assert(!nu54_hw_v2_mode_attest_preimage(attest, preimage));
	assert(!ed25519_verify(device_key, preimage, sizeof(preimage), dec_sig));
	assert(ed25519_verify(wrong_key, preimage, sizeof(preimage), dec_sig) == -1);

	/* 4. FACTORY -> RENTAL (reject wrong operator sig, accept valid rental_gen=1) */
	uint8_t bad_sig[64];
	assert(!ed25519_sign(wrong_key, stmt, sizeof(stmt), bad_sig));
	assert(nu54_hw_v2_enter_rental(&st, 1, bad_sig, ed25519_verify, operator_key, s_save_mode, &store) == -1);
	assert(!nu54_hw_v2_enter_rental(&st, 1, op_sig, ed25519_verify, operator_key, s_save_mode, &store));
	assert(st.device_mode == NU54_DEVICE_MODE_RENTAL && st.rental_gen == 1 && st.zeroized_flag == 0);

	/* 5. Direct RENTAL -> PERSONAL refused */
	assert(nu54_hw_v2_enter_personal(&st, true, s_save_mode, &store) == -1);

	/* 6. Zeroize RENTAL -> FACTORY, then anti-rollback rejects rental_gen=1 and accepts rental_gen=2 */
	store.has_seed = true;
	memset(seed_hash, 0xc3, 32);
	assert(!nu54_hw_v2_zeroize(&st, seed_hash, wipe_nonce, &ops));
	assert(st.device_mode == NU54_DEVICE_MODE_FACTORY && st.rental_gen == 1 && st.zeroized_flag == 1);
	assert(nu54_hw_v2_enter_rental(&st, 1, op_sig, ed25519_verify, operator_key, s_save_mode, &store) == -1);
	assert(!nu54_hw_v2_mode_rental_statement(st.hw_uid, 2, stmt));
	assert(!ed25519_sign(operator_key, stmt, sizeof(stmt), op_sig));
	assert(!nu54_hw_v2_enter_rental(&st, 2, op_sig, ed25519_verify, operator_key, s_save_mode, &store));
	assert(st.device_mode == NU54_DEVICE_MODE_RENTAL && st.rental_gen == 2);

	EVP_PKEY_free(device_key);
	EVP_PKEY_free(operator_key);
	EVP_PKEY_free(wrong_key);
	puts("ok 0x8d Rental <-> Personal <-> Factory lifecycle & Ed25519 attestation");
}

static void test_crash_safe_wipe_recovery(void)
{
	uint8_t seed_hash[32], wipe_nonce[32];
	memset(seed_hash, 0x7e, 32);
	memset(wipe_nonce, 0x3a, 32);
	unsigned cuts = 0;

	for (int after = 0; after < 2; ++after) {
		for (int step = 0;; ++step) {
			struct mock_store store;
			populate_active_wallet(&store, NU54_DEVICE_MODE_RENTAL, 4);
			nu54_hw_v2_mode_state st = store.persisted_mode;
			nu54_hw_v2_wipe_ops ops = make_ops(&store);
			store.cut_after = after != 0;
			store.writes_left = step;
			volatile bool finished = false;
			if (!setjmp(store.power_cut)) {
				assert(!nu54_hw_v2_zeroize(&st, seed_hash, wipe_nonce, &ops));
				finished = true;
			}
			store.writes_left = -1;

			/* Reboot: reload persisted mode and run nu54_hw_v2_boot_check */
			nu54_hw_v2_mode_state reboot_st = store.persisted_mode;
			int boot_rc = nu54_hw_v2_boot_check(&reboot_st, &ops);
			if (!after && step == 0) {
				/* Cut BEFORE journal write: wallet untouched, normal boot */
				assert(boot_rc == 0 && store.has_seed && reboot_st.device_mode == NU54_DEVICE_MODE_RENTAL);
			} else {
				/* Journal had landed: boot_check MUST complete wipe cleanly */
				assert(boot_rc == 0 || boot_rc == 1);
				assert(s_verify_absent(&store) && !store.has_journal);
				assert(reboot_st.device_mode == NU54_DEVICE_MODE_FACTORY && reboot_st.zeroized_flag == 1);
				assert(!memcmp(reboot_st.prev_seed_digest, seed_hash, 32) && reboot_st.rental_gen == 4);
			}
			++cuts;
			if (finished) break;
			assert(step < 30);
		}
	}

	/* Fail-closed when storage lies about removing seed: journal stays pending=1 and boot_check returns -1 */
	struct mock_store stuck;
	populate_active_wallet(&stuck, NU54_DEVICE_MODE_RENTAL, 5);
	stuck.refuse_remove_seed = true;
	nu54_hw_v2_mode_state st = stuck.persisted_mode;
	nu54_hw_v2_wipe_ops ops = make_ops(&stuck);
	assert(nu54_hw_v2_zeroize(&st, seed_hash, wipe_nonce, &ops) == -1);
	assert(stuck.has_journal && stuck.has_seed);
	assert(nu54_hw_v2_boot_check(&st, &ops) == -1); /* BLE & signing stay blocked */
	stuck.refuse_remove_seed = false;
	assert(nu54_hw_v2_boot_check(&st, &ops) == 1); /* completes once storage cooperates */
	assert(s_verify_absent(&stuck) && !stuck.has_journal && st.device_mode == NU54_DEVICE_MODE_FACTORY);

	printf("ok crash-safe wipe journal (0x5575): %u power-loss recovery points + fail-closed test\n", cuts);
}

int main(void)
{
	test_mode_req_codec();
	test_lifecycle_transitions_and_ed25519_attestation();
	test_crash_safe_wipe_recovery();
	puts("mode lifecycle: all passed");
	return 0;
}
