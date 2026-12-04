/* NU-54V-DK C-HAL Firmware-Parity Simulator Executable (`nu54_fw_sim`).
 *
 * Directly links ALL 53 P01 firmware core sources (core/src), protocol C sources
 * (packages/protocol/c/src), app/src/{status_led.c,device_spending_hd.c},
 * third_party/{secp256k1,keccak}, and OpenSSL 3 libcrypto/libssl over the 6 C-HAL modules.
 *
 * Runs fail-closed `nu54_hw_v2_boot_check()` (0x5575) BEFORE initializing BLE, handles all
 * V2 binary opcodes (0x79..0x8d) AND Protocol v1 NUS/CBOR sessions, and speaks NDJSON over
 * stdin/stdout to `bridge/cProcessClient.ts`.
 */
#include "hal_sim.h"
#include "device_spending_hd.h"
#include "nu54_bip39.h"
#include "nu54_btc.h"
#include "nu54_cbor.h"
#include "nu54_eip712.h"
#include "nu54_evm_tx.h"
#include "nu54_frame.h"
#include "nu54_hd.h"
#include "nu54_hw_v2.h"
#include "nu54_keccak.h"
#include "nu54_local_approval.h"
#include "nu54_order.h"
#include "nu54_pin_attempt.h"
#include "nu54_quote_v2.h"
#include "nu54_session.h"
#include "nu54_sig.h"
#include "nu54_solana.h"
#include "nu54_spend_accounts.h"
#include "nu54_spending.h"
#include "status_led.h"
#include <psa/internal_trusted_storage.h>

#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define SIM_FW_VERSION       UINT32_C(0x00020000)
#define SIM_PER_PAYMENT_CAP  UINT64_C(500000)
#define SIM_DAILY_CAP        UINT64_C(2000000)
#define SIM_EVM_MAX_FEE_WEI  UINT64_C(50000000000000000)
#define SIM_BTC_MAX_FEE_SATS UINT64_C(50000)
#define SIM_MODE_RECORD_SIZE 64u
#define SIM_LINE_BUF_SIZE    32768u

/* Default TestKRW3009 on StableNet 8283 */
static const uint8_t DEFAULT_ENROLLED_TOKEN[20] = {
	0x6c, 0xc9, 0xa4, 0x06, 0x94, 0xb6, 0x2d, 0x37, 0x70, 0x8c,
	0x49, 0x8f, 0x4f, 0x76, 0x7f, 0x13, 0x80, 0x77, 0x65, 0xea,
};

/* ---- Simulator Runtime State ---- */

static nu54_hw_v2_mode_state s_mode_state;
static bool s_boot_failed_closed = false;
static bool s_recovered_pending_wipe = false;
static bool s_order_open = false;
static bool s_next_physical_approve = true;
static char s_queued_pin[16] = "1593";
static char s_fault_mode[32] = "none";

static bool s_has_operator_pub = false;
static uint8_t s_operator_pub[32];
static bool s_has_return_vault = false;
static uint8_t s_return_vault[20];
static uint8_t s_enrolled_token[20];
static uint64_t s_per_payment_cap = SIM_PER_PAYMENT_CAP;
static uint64_t s_daily_cap = SIM_DAILY_CAP;
static uint32_t s_fw_version = SIM_FW_VERSION;
static bool s_fw_version_overridden = false;
static uint64_t s_btc_max_fee_sats = SIM_BTC_MAX_FEE_SATS;

static bool s_has_reset_nonce = false;
static uint8_t s_reset_nonce[32];

static uint8_t s_last_led_mask = 0xffu;
static uint8_t s_last_led_pat = 0xffu;
static bool s_events_enabled = true;

/* Protocol v1 session engine (real core/src/nu54_session*.c) */
static nu54_device_t s_v1_dev;
static bool s_v1_initialized = false;
static uint8_t s_v1_tx_buf[4096];
static size_t s_v1_tx_count = 0;

/* Optional deterministic seed config across init */
static bool s_has_init_identity_seed = false;
static uint8_t s_init_identity_seed[32];
static bool s_has_init_hw_uid = false;
static uint8_t s_init_hw_uid[16];

static volatile sig_atomic_t s_stop_requested = 0;

static void handle_signal(int sig)
{
	(void)sig;
	s_stop_requested = 1;
}

static void secure_zero(void *p, size_t n)
{
	volatile uint8_t *b = (volatile uint8_t *)p;
	while (n--) *b++ = 0;
}

static bool is_zero_bytes(const uint8_t *p, size_t n)
{
	uint8_t acc = 0;
	for (size_t i = 0; i < n; ++i) acc |= p[i];
	return acc == 0;
}

static uint32_t get32be(const uint8_t *p)
{
	return ((uint32_t)p[0] << 24) | ((uint32_t)p[1] << 16) | ((uint32_t)p[2] << 8) | p[3];
}

static uint64_t get64be(const uint8_t *p)
{
	uint64_t v = 0;
	for (size_t i = 0; i < 8; ++i) v = (v << 8) | p[i];
	return v;
}

static void put32be(uint8_t *p, uint32_t v)
{
	p[0] = (uint8_t)(v >> 24);
	p[1] = (uint8_t)(v >> 16);
	p[2] = (uint8_t)(v >> 8);
	p[3] = (uint8_t)v;
}

static void put64be(uint8_t *p, uint64_t v)
{
	for (size_t i = 8; i; --i) {
		p[i - 1] = (uint8_t)v;
		v >>= 8;
	}
}

static uint32_t get32le(const uint8_t *p)
{
	return (uint32_t)p[0] | ((uint32_t)p[1] << 8) | ((uint32_t)p[2] << 16) | ((uint32_t)p[3] << 24);
}

/* ---- Async Event Emitters (NDJSON stdout) ---- */

static void emit_telemetry_event(const uint8_t frame24[NU54_HW_TELEMETRY_SIZE],
				 const nu54_hw_v2_telemetry *snap, void *ctx)
{
	(void)ctx;
	if (!s_events_enabled) return;

	if (snap->led_active_mask != s_last_led_mask || snap->led_pattern_id != s_last_led_pat) {
		s_last_led_mask = snap->led_active_mask;
		s_last_led_pat = snap->led_pattern_id;
		if (hal_panel_is_telemetry_subscribed()) {
			fprintf(stdout,
				"{\"event\":\"led_changed\",\"type\":\"led_changed\",\"ledMask\":%u,\"patternId\":%u}\n",
				(unsigned)snap->led_active_mask, (unsigned)snap->led_pattern_id);
			fflush(stdout);
		}
	}

	if (!hal_panel_is_telemetry_subscribed()) return;
	char hex[NU54_HW_TELEMETRY_SIZE * 2 + 1];
	hal_hex_encode(frame24, NU54_HW_TELEMETRY_SIZE, hex);
	fprintf(stdout, "{\"event\":\"telemetry\",\"type\":\"telemetry\",\"frameHex\":\"%s\"}\n", hex);
	fflush(stdout);
}

static void emit_adv_event(const hal_ble_adv_snapshot_t *adv, void *ctx)
{
	(void)ctx;
	if (!s_events_enabled) return;
	char maker_hex[7];
	hal_hex_encode(adv->maker_payload, 3, maker_hex);
	fprintf(stdout,
		"{\"event\":\"adv_changed\",\"type\":\"adv_state\",\"name\":\"%s\",\"makerHex\":\"%s\","
		"\"windowOpen\":%s,\"windowRemainingSec\":%u,\"set\":%d,\"advertising\":%s,\"disabled\":%s}\n",
		adv->adv_name, maker_hex, adv->window_open ? "true" : "false",
		(unsigned)adv->window_remaining_sec, (int)adv->active_set,
		adv->advertising ? "true" : "false", adv->disabled ? "true" : "false");
	fflush(stdout);
}

static void emit_pin_prompt_event(bool required)
{
	if (!s_events_enabled || !hal_panel_is_telemetry_subscribed()) return;
	fprintf(stdout,
		"{\"event\":\"pin_prompt\",\"type\":\"pinPrompt\",\"required\":%s,\"mode\":%u,"
		"\"pinWait\":%u,\"pinFailCount\":%u}\n",
		required ? "true" : "false", (unsigned)s_mode_state.device_mode,
		(unsigned)hal_panel_pin_wait_value(), (unsigned)hal_panel_pin_fail_count());
	fflush(stdout);
}

static void emit_pin_progress_event(const hal_pin_entry_progress_t *ev, void *ctx)
{
	(void)ctx;
	if (!ev) return;
	if (strcmp(ev->state, "done") == 0 && ev->pin[0] != '\0') {
		strncpy(s_queued_pin, ev->pin, sizeof(s_queued_pin) - 1);
		s_queued_pin[sizeof(s_queued_pin) - 1] = '\0';
	}
	if (!s_events_enabled) return;
	fprintf(stdout,
		"{\"event\":\"pin_progress\",\"state\":\"%s\",\"entry\":%u,\"kept\":%u,"
		"\"currentDigit\":%u,\"twoPass\":%s,\"notifyV2\":%s,\"action\":\"%s\"",
		ev->state, (unsigned)ev->entry, (unsigned)ev->kept,
		(unsigned)ev->current_digit, ev->two_pass ? "true" : "false",
		ev->notify_v2 ? "true" : "false", ev->action);
	if (ev->error != NULL) {
		fputs(",\"error\":", stdout);
		hal_json_escape_write(stdout, ev->error);
	}
	if (strcmp(ev->state, "done") == 0 && ev->pin[0] != '\0') {
		fputs(",\"pin\":", stdout);
		hal_json_escape_write(stdout, ev->pin);
	}
	fputs("}\n", stdout);
	fflush(stdout);
}

/* ---- Mode State Persistence (0x5577) & Crash-Safe Wipe Ops (0x5575) ---- */

static int save_mode_state_its(void *ctx, const nu54_hw_v2_mode_state *st)
{
	(void)ctx;
	uint8_t raw[SIM_MODE_RECORD_SIZE];
	memset(raw, 0, sizeof(raw));
	raw[0] = 'V';
	raw[1] = '2';
	raw[2] = st->device_mode;
	raw[3] = st->zeroized_flag;
	memcpy(raw + 4, st->hw_uid, 16);
	memcpy(raw + 20, st->prev_seed_digest, 32);
	put64be(raw + 52, st->rental_gen);
	put32be(raw + 60, st->fw_version);
	return psa_its_set(HAL_UID_MODE_STATE, sizeof(raw), raw, PSA_STORAGE_FLAG_NONE) == PSA_SUCCESS ? 0 : -1;
}

static int load_mode_state_its(nu54_hw_v2_mode_state *st)
{
	uint8_t raw[SIM_MODE_RECORD_SIZE];
	size_t used = 0;
	psa_status_t r = psa_its_get(HAL_UID_MODE_STATE, 0, sizeof(raw), raw, &used);
	if (r == PSA_ERROR_DOES_NOT_EXIST) return 1;
	if (r != PSA_SUCCESS || used != sizeof(raw) || raw[0] != 'V' || raw[1] != '2' ||
	    raw[2] > NU54_DEVICE_MODE_PERSONAL || raw[3] > 1u) {
		return -1;
	}
	st->device_mode = raw[2];
	st->zeroized_flag = raw[3];
	memcpy(st->hw_uid, raw + 4, 16);
	memcpy(st->prev_seed_digest, raw + 20, 32);
	st->rental_gen = get64be(raw + 52);
	st->fw_version = get32be(raw + 60);
	return 0;
}

static bool gone_status(psa_status_t st)
{
	return st == PSA_SUCCESS || st == PSA_ERROR_DOES_NOT_EXIST;
}

static int w_read_journal(void *ctx, uint8_t raw[NU54_WIPE_JOURNAL_SIZE])
{
	(void)ctx;
	size_t used = 0;
	psa_status_t st = psa_its_get(HAL_UID_WIPE_JOURNAL, 0, NU54_WIPE_JOURNAL_SIZE, raw, &used);
	if (st == PSA_ERROR_DOES_NOT_EXIST) return 1;
	return (st == PSA_SUCCESS && used == NU54_WIPE_JOURNAL_SIZE) ? 0 : -1;
}

static int w_write_journal(void *ctx, const uint8_t raw[NU54_WIPE_JOURNAL_SIZE])
{
	(void)ctx;
	return psa_its_set(HAL_UID_WIPE_JOURNAL, NU54_WIPE_JOURNAL_SIZE, raw, PSA_STORAGE_FLAG_NONE) == PSA_SUCCESS ? 0 : -1;
}

static int w_remove_journal(void *ctx)
{
	(void)ctx;
	return gone_status(psa_its_remove(HAL_UID_WIPE_JOURNAL)) ? 0 : -1;
}

static int w_remove_seed(void *ctx)
{
	(void)ctx;
	return gone_status(psa_its_remove(HAL_UID_SEED)) ? 0 : -1;
}

static int w_remove_accounts(void *ctx)
{
	(void)ctx;
	bool ok1 = gone_status(psa_its_remove(HAL_UID_ACCOUNTS));
	bool ok2 = gone_status(psa_its_remove(HAL_UID_SPEND_ADDR));
	bool ok3 = gone_status(psa_its_remove(HAL_UID_SPEND_DAILY));
	return (ok1 && ok2 && ok3) ? 0 : -1;
}

static int w_remove_legacy(void *ctx)
{
	(void)ctx;
	return gone_status(psa_its_remove(HAL_UID_LEGACY_KEY)) ? 0 : -1;
}

static int w_remove_evm_return(void *ctx)
{
	(void)ctx;
	return gone_status(psa_its_remove(HAL_UID_EVM_RETURN)) ? 0 : -1;
}

static int w_remove_btc_return(void *ctx)
{
	(void)ctx;
	return gone_status(psa_its_remove(HAL_UID_BTC_RETURN)) ? 0 : -1;
}

static int w_remove_pin(void *ctx)
{
	(void)ctx;
	return hal_panel_pin_erase();
}

static bool w_verify_all_absent(void *ctx)
{
	(void)ctx;
	return !hal_its_exists(HAL_UID_SEED) && !hal_its_exists(HAL_UID_ACCOUNTS) &&
	       !hal_its_exists(HAL_UID_LEGACY_KEY) && !hal_its_exists(HAL_UID_EVM_RETURN) &&
	       !hal_its_exists(HAL_UID_BTC_RETURN) && !hal_its_exists(HAL_UID_PIN_FAILS) &&
	       !hal_its_exists(HAL_UID_PIN_SECRET);
}

static void w_zeroize_ram(void *ctx)
{
	(void)ctx;
	s_order_open = false;
	s_has_reset_nonce = false;
	secure_zero(s_reset_nonce, sizeof(s_reset_nonce));
}

static const nu54_hw_v2_wipe_ops s_wipe_ops = {
	.ctx = NULL,
	.read_journal = w_read_journal,
	.write_journal = w_write_journal,
	.remove_journal = w_remove_journal,
	.remove_seed = w_remove_seed,
	.remove_accounts = w_remove_accounts,
	.remove_legacy_key = w_remove_legacy,
	.remove_evm_return = w_remove_evm_return,
	.remove_btc_return = w_remove_btc_return,
	.remove_pin = w_remove_pin,
	.verify_all_absent = w_verify_all_absent,
	.save_mode_state = save_mode_state_its,
	.zeroize_ram = w_zeroize_ram,
};

/* ---- Crypto Adapters for nu54_hw_v2 & nu54_session ---- */

static int cb_sign_identity(void *ctx, const uint8_t *msg, size_t len, uint8_t sig64[64])
{
	(void)ctx;
	return hal_crypto_identity_sign(msg, len, sig64);
}

static int cb_verify_operator(void *ctx, const uint8_t *msg, size_t len, const uint8_t sig64[64])
{
	(void)ctx;
	if (!s_has_operator_pub) return -1;
	return hal_crypto_ed25519_verify(s_operator_pub, msg, len, sig64);
}

static int cb_btc_hash256(const uint8_t *data, size_t len, uint8_t out[32])
{
	uint8_t first[32];
	if (hal_crypto_sha256(data, len, first) != 0) return -1;
	return hal_crypto_sha256(first, 32, out);
}

static int cb_btc_derive(void *wallet, uint32_t branch, uint32_t index, uint8_t pub[33], uint8_t hash[20])
{
	(void)wallet;
	return device_spending_hd_btc_derive(branch, index, pub, hash);
}

static int cb_btc_sign(void *wallet, const nu54_btc_input *in, uint8_t rs[64])
{
	(void)wallet;
	return device_spending_hd_btc_sign(in->branch, in->index, in->pubkey, in->digest, rs);
}

/* ---- Wallet / Account / Return / Daily Spending Helpers ---- */

static bool has_wallet_seed(void)
{
	return hal_its_exists(HAL_UID_SEED) && hal_its_exists(HAL_UID_ACCOUNTS);
}

static bool get_primary_evm_account(uint8_t out20[20])
{
	memset(out20, 0, 20);
	if (!has_wallet_seed()) return false;
	return device_spending_hd_open(out20) == 0;
}

static bool get_evm_return_addr(uint8_t out20[20])
{
	size_t used = 0;
	memset(out20, 0, 20);
	return psa_its_get(HAL_UID_EVM_RETURN, 0, 20, out20, &used) == PSA_SUCCESS && used == 20u;
}

static bool get_btc_return_script(uint8_t out[NU54_BTC_RETURN_SCRIPT_MAX], uint8_t *len_out)
{
	uint8_t raw[1 + NU54_BTC_RETURN_SCRIPT_MAX];
	size_t used = 0;
	if (len_out) *len_out = 0;
	if (psa_its_get(HAL_UID_BTC_RETURN, 0, sizeof(raw), raw, &used) != PSA_SUCCESS || used != sizeof(raw)) {
		return false;
	}
	if (!nu54_hw_v2_btc_script_valid(raw + 1, raw[0])) return false;
	if (out) memcpy(out, raw + 1, raw[0]);
	if (len_out) *len_out = raw[0];
	return true;
}

static int get_spend_accounts(nu54_spend_accounts *accounts)
{
	memset(accounts, 0, sizeof(*accounts));
	uint8_t raw[NU54_SPEND_ACCOUNTS_RECORD_SIZE];
	size_t used = 0;
	psa_status_t st = psa_its_get(HAL_UID_ACCOUNTS, 0, sizeof(raw), raw, &used);
	if (st == PSA_ERROR_DOES_NOT_EXIST) return 1;
	if (st != PSA_SUCCESS || used != sizeof(raw)) return -1;
	return nu54_spend_accounts_read(raw, accounts);
}

static uint32_t compute_master_fingerprint(void)
{
	uint8_t seed[NU54_BIP39_SEED_SIZE], blind[32], pub33[33], sha[32], h160[20];
	size_t used = 0;
	if (psa_its_get(HAL_UID_SEED, 0, sizeof(seed), seed, &used) != PSA_SUCCESS || used != sizeof(seed)) {
		return 0u;
	}
	uint32_t dummy_path[1] = {0};
	uint32_t fp = 0;
	if (hal_crypto_random(blind, sizeof(blind)) == 0 &&
	    nu54_hd_bip32_public_from(seed, sizeof(seed), blind, hal_crypto_hmac_sha512, dummy_path, 0, pub33) == 0 &&
	    hal_crypto_sha256(pub33, sizeof(pub33), sha) == 0 &&
	    device_ripemd160(sha, sizeof(sha), h160) == 0) {
		fp = get32le(h160);
	}
	secure_zero(seed, sizeof(seed));
	secure_zero(blind, sizeof(blind));
	return fp;
}

static uint64_t get_daily_left(void)
{
	nu54_order_spending saved = {0};
	size_t used = 0;
	(void)psa_its_get(HAL_UID_SPEND_DAILY, 0, sizeof(saved), &saved, &used);
	uint64_t now = hal_clock_now_sec();
	return nu54_order_daily_left(&saved, now, s_daily_cap);
}

static int charge_daily(uint64_t amount)
{
	nu54_order_spending saved = {0}, next = {0};
	size_t used = 0;
	(void)psa_its_get(HAL_UID_SPEND_DAILY, 0, sizeof(saved), &saved, &used);
	uint64_t now = hal_clock_now_sec();
	if (nu54_order_charge(&saved, now, amount, s_daily_cap, &next) != 0) return -1;
	return psa_its_set(HAL_UID_SPEND_DAILY, sizeof(next), &next, PSA_STORAGE_FLAG_NONE) == PSA_SUCCESS ? 0 : -1;
}

/* Derive additional multichain public addresses (Solana & XRPL) from 0x5573 seed via real core C. */
static int sol_pubkey_cb(const uint8_t child_seed32[32], void *ctx)
{
	return hal_crypto_ed25519_pubkey_from_seed(child_seed32, (uint8_t *)ctx);
}

static bool derive_solana_pub32(uint8_t pub32_out[32])
{
	uint8_t seed[NU54_BIP39_SEED_SIZE];
	size_t used = 0;
	if (psa_its_get(HAL_UID_SEED, 0, sizeof(seed), seed, &used) != PSA_SUCCESS || used != sizeof(seed)) {
		return false;
	}
	/* nu54_sol_child uses first 32B seed material along m/44'/501'/0'/0' */
	int rc = nu54_sol_child(seed, 0u, hal_crypto_hmac_sha512, sol_pubkey_cb, pub32_out);
	secure_zero(seed, sizeof(seed));
	return rc == 0;
}

static bool derive_xrpl_hash20(uint8_t hash20_out[20])
{
	uint8_t seed[NU54_BIP39_SEED_SIZE], blind[32], pub33[33], sha[32];
	size_t used = 0;
	if (psa_its_get(HAL_UID_SEED, 0, sizeof(seed), seed, &used) != PSA_SUCCESS || used != sizeof(seed)) {
		return false;
	}
	/* BIP-44 XRPL path: m/44'/144'/0'/0/0 */
	static const uint32_t xrpl_path[5] = {
		UINT32_C(0x8000002c), UINT32_C(0x80000090), UINT32_C(0x80000000), 0u, 0u,
	};
	int rc = hal_crypto_random(blind, sizeof(blind)) ||
		 nu54_hd_bip32_public_from(seed, sizeof(seed), blind, hal_crypto_hmac_sha512, xrpl_path, 5, pub33) ||
		 hal_crypto_sha256(pub33, sizeof(pub33), sha) ||
		 device_ripemd160(sha, sizeof(sha), hash20_out);
	secure_zero(seed, sizeof(seed));
	secure_zero(blind, sizeof(blind));
	return rc == 0;
}

/* ---- Physical Confirmation & PIN Helpers ---- */

static bool consume_physical_confirm(void)
{
	bool approve = s_next_physical_approve;
	s_next_physical_approve = true;
	(void)hal_panel_press_button(approve ? 1u : 2u, 150u);
	return approve;
}

static int verify_queued_pin(const char **err_out)
{
	if (s_queued_pin[0] == '\0') {
		hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 10);
		*err_out = "PIN_TIMEOUT";
		return -1;
	}
	char pin4[5];
	memcpy(pin4, s_queued_pin, 4);
	pin4[4] = '\0';
	(void)hal_panel_simulate_pin_entry(pin4);
	uint8_t evm_ret[20];
	bool lockable = get_evm_return_addr(evm_ret);
	hal_pin_verify_result_t r = hal_panel_pin_verify(pin4, lockable);
	secure_zero(pin4, sizeof(pin4));
	if (r == HAL_PIN_RES_OK) return 0;
	if (r == HAL_PIN_RES_LOCKED) *err_out = "PIN_LOCKED";
	else if (r == HAL_PIN_RES_WAIT) *err_out = "PIN_WAIT";
	else *err_out = "PIN_WRONG";
	return -1;
}

/* ---- Protocol v1 Session Platform Callbacks (real nu54_session.c) ---- */

static int v1_sign_cb(void *ctx, const uint8_t digest[32], uint8_t rs[64])
{
	(void)ctx;
	uint8_t addr[20];
	if (!get_primary_evm_account(addr)) return -1;
	return device_spending_hd_sign(addr, digest, rs);
}

static void v1_random_cb(void *ctx, uint8_t *out, size_t n)
{
	(void)ctx;
	(void)hal_crypto_random(out, n);
}

static int v1_random_checked_cb(void *ctx, uint8_t *out, size_t n)
{
	(void)ctx;
	return hal_crypto_random(out, n);
}

static int v1_hkdf_cb(void *ctx, const uint8_t ikm[32], const uint8_t salt[64], const char *info, uint8_t key[16])
{
	(void)ctx;
	return hal_crypto_hkdf_sha256(ikm, salt, info, key);
}

static int v1_aead_seal_cb(void *ctx, const uint8_t key[16], const uint8_t iv[12], const uint8_t *in, size_t len,
			   uint8_t *out)
{
	(void)ctx;
	return hal_crypto_aes128_gcm_seal(key, iv, in, len, out);
}

static int v1_aead_open_cb(void *ctx, const uint8_t key[16], const uint8_t iv[12], const uint8_t *in, size_t len,
			   uint8_t *out)
{
	(void)ctx;
	return hal_crypto_aes128_gcm_open(key, iv, in, len, out);
}

static int v1_payment_mode_cb(void *ctx, int on, uint32_t seconds)
{
	(void)ctx;
	if (on) hal_ble_open_sw4_window(seconds > 0 ? seconds : 120u);
	else hal_ble_close_sw4_window();
	return 0;
}

static uint64_t v1_monotonic_sec_cb(void *ctx)
{
	(void)ctx;
	return hal_clock_uptime_ms() / UINT64_C(1000);
}

static int v1_check_pin_cb(void *ctx, const char *pin, size_t len)
{
	(void)ctx;
	if (!pin || len != NU54_PIN_LEN) return NU54_PIN_WRONG;
	char p[5];
	memcpy(p, pin, 4);
	p[4] = '\0';
	uint8_t evm_ret[20];
	hal_pin_verify_result_t r = hal_panel_pin_verify(p, get_evm_return_addr(evm_ret));
	secure_zero(p, sizeof(p));
	if (r == HAL_PIN_RES_OK) return NU54_PIN_OK;
	if (r == HAL_PIN_RES_LOCKED) return NU54_PIN_LOCKED;
	return NU54_PIN_WRONG;
}

static void init_v1_session(void)
{
	memset(&s_v1_dev, 0, sizeof(s_v1_dev));
	s_v1_dev.cfg.firmware = "2.0.0-sim";
	s_v1_dev.cfg.anchor_clock_skew = 60u;
	s_v1_dev.cfg.authorization_expiry = 180u;
	s_v1_dev.cfg.require_secure = 0;
	s_v1_dev.cfg.require_phone = 0;
	s_v1_dev.cfg.dev_unpaired_anchor = 1;
	s_v1_dev.cfg.platform.sign = v1_sign_cb;
	s_v1_dev.cfg.platform.random = v1_random_cb;
	s_v1_dev.cfg.platform.random_checked = v1_random_checked_cb;
	s_v1_dev.cfg.platform.hkdf = v1_hkdf_cb;
	s_v1_dev.cfg.platform.aead_seal = v1_aead_seal_cb;
	s_v1_dev.cfg.platform.aead_open = v1_aead_open_cb;
	s_v1_dev.cfg.platform.payment_mode = v1_payment_mode_cb;
	s_v1_dev.cfg.platform.monotonic_seconds = v1_monotonic_sec_cb;
	s_v1_dev.cfg.platform.check_pin = v1_check_pin_cb;

	uint8_t addr[20];
	if (get_primary_evm_account(addr)) {
		memcpy(s_v1_dev.address, addr, 20);
		memcpy(s_v1_dev.contract, s_enrolled_token, 20);
		s_v1_dev.chain_id[30] = 0x20;
		s_v1_dev.chain_id[31] = 0x5b; /* 8283 */
		uint8_t nonce_start[32] = {0};
		nonce_start[30] = 0x01;
		nu54_device_init(&s_v1_dev, nonce_start);
	} else {
		nu54_device_init_unprovisioned(&s_v1_dev);
	}
	s_v1_initialized = true;
}

/* ---- Sim Device ID ---- */

#define SIM_HW_UID_SIZE 16u
static const char k_sim_device_id_prefix[] = "nu54-sim-device:";

/* The board's 32B device ID: SHA-256("nu54-sim-device:" || lowercase hex hwUid).
 * The owner GATT bridge reports the same value as the board's device (deviceId32 in
 * bridge/ownerGattSession.ts), as a real board names itself after the ID it reports.
 * Keep the two derivations identical, or the "NU54 <6hex>" name stops matching the
 * ID suffix the app tells the user to compare with the board label. */
static int derive_sim_device_id(const uint8_t hw_uid[SIM_HW_UID_SIZE], uint8_t out[32])
{
	const size_t prefix_len = sizeof(k_sim_device_id_prefix) - 1u;
	uint8_t msg[sizeof(k_sim_device_id_prefix) - 1u + 2u * SIM_HW_UID_SIZE];
	char uid_hex[2u * SIM_HW_UID_SIZE + 1u];

	hal_hex_encode(hw_uid, SIM_HW_UID_SIZE, uid_hex);
	memcpy(msg, k_sim_device_id_prefix, prefix_len);
	memcpy(msg + prefix_len, uid_hex, 2u * SIM_HW_UID_SIZE);
	return hal_crypto_sha256(msg, sizeof(msg), out);
}

/* ---- Boot Sequence (main.c:140 Fail-Closed Parity) ---- */

static int boot_sequence(bool is_reboot)
{
	s_boot_failed_closed = false;
	s_recovered_pending_wipe = false;
	s_order_open = false;
	s_has_reset_nonce = false;
	secure_zero(s_reset_nonce, sizeof(s_reset_nonce));
	hal_its_reset_power_loss_triggered();

	if (is_reboot) {
		if (hal_its_reload() != 0) {
			s_boot_failed_closed = true;
			hal_ble_set_disabled(true);
			return -1;
		}
		hal_clock_reset_uptime();
		hal_panel_on_power_cycle();
	} else {
		hal_panel_init();
	}

	uint8_t id_pub[32];
	const uint8_t *opt_id_seed = (!is_reboot && s_has_init_identity_seed) ? s_init_identity_seed : NULL;
	if (hal_crypto_identity_init(opt_id_seed, id_pub) != 0) {
		s_boot_failed_closed = true;
		hal_ble_set_disabled(true);
		return -1;
	}

	memset(&s_mode_state, 0, sizeof(s_mode_state));
	int loaded = load_mode_state_its(&s_mode_state);
	if (loaded == 1) {
		s_mode_state.device_mode = NU54_DEVICE_MODE_FACTORY;
		s_mode_state.zeroized_flag = 0u;
		s_mode_state.fw_version = s_fw_version;
		if (s_has_init_hw_uid) {
			memcpy(s_mode_state.hw_uid, s_init_hw_uid, 16);
		} else {
			(void)hal_crypto_random(s_mode_state.hw_uid, 16);
		}
		(void)save_mode_state_its(NULL, &s_mode_state);
	} else if (loaded < 0) {
		s_boot_failed_closed = true;
		hal_ble_set_disabled(true);
		return -1;
	} else if (s_fw_version_overridden) {
		s_mode_state.fw_version = s_fw_version;
	}

	/* CRITICAL FAIL-CLOSED GATE (main.c:140):
	 * Execute nu54_hw_v2_boot_check() BEFORE initializing BLE or accepting connections! */
	int bc = nu54_hw_v2_boot_check(&s_mode_state, &s_wipe_ops);
	if (bc < 0) {
		s_boot_failed_closed = true;
		hal_panel_set_device_mode(s_mode_state.device_mode);
		hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 25);
		hal_ble_set_disabled(true);
		return -1;
	}
	if (bc == 1) {
		s_recovered_pending_wipe = true;
	}

	hal_panel_set_device_mode(s_mode_state.device_mode);
	hal_panel_pin_load_from_its();

	/* H-05 advertising name "NU54 <last6hex>" comes from the same device ID the app is told. */
	uint8_t dev_id32[32];
	if (derive_sim_device_id(s_mode_state.hw_uid, dev_id32) != 0) {
		s_boot_failed_closed = true;
		hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 25);
		hal_ble_set_disabled(true);
		return -1;
	}
	hal_ble_init(dev_id32, s_mode_state.device_mode == NU54_DEVICE_MODE_FACTORY);
	init_v1_session();
	return 0;
}

/* ---- V2 Opcode Dispatcher (0x79 .. 0x8d) ---- */

static int execute_zeroize_now(const uint8_t wipe_nonce[32], const char **err_out)
{
	uint8_t prev_seed_hash[32] = {0};
	if (has_wallet_seed()) {
		(void)device_spending_hd_seed_digest(prev_seed_hash);
	}
	hal_its_reset_power_loss_triggered();
	int rc = nu54_hw_v2_zeroize(&s_mode_state, prev_seed_hash, wipe_nonce, &s_wipe_ops);
	if (rc != 0) {
		if (hal_its_consume_power_loss_triggered()) {
			*err_out = "FAULT_POWER_LOSS_DURING_WIPE";
			return -1;
		}
		if (hal_its_get_fault_refuse_erase()) {
			hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 25);
			*err_out = "FAULT_STORAGE_REFUSE_ERASE";
			return -1;
		}
		*err_out = "ZEROIZE_FAILED";
		return -1;
	}
	hal_panel_set_device_mode(NU54_DEVICE_MODE_FACTORY);
	hal_ble_set_owner_absent(true);
	init_v1_session();
	return 0;
}

/* Extract ERC-20 `to` contract (20B) from unsigned type-2 RLP for 0x88 validation if calldata is present. */
static bool extract_eip1559_to_addr(const uint8_t *rlp, size_t len, uint8_t to_out[20])
{
	if (!rlp || len < 10u || rlp[0] != 0x02u) return false;
	size_t pos = 1;
	if (rlp[pos] < 0xc0u) return false;
	if (rlp[pos] <= 0xf7u) {
		pos += 1u;
	} else {
		size_t ll = (size_t)(rlp[pos] - 0xf7u);
		if (pos + 1u + ll > len) return false;
		pos += 1u + ll;
	}
	/* Skip 5 fields: chainId, nonce, maxPriorityFee, maxFee, gasLimit -> field 5 is `to` */
	for (unsigned f = 0; f < 5u; ++f) {
		if (pos >= len) return false;
		uint8_t b = rlp[pos];
		if (b < 0x80u) {
			pos += 1u;
		} else if (b <= 0xb7u) {
			pos += 1u + (size_t)(b - 0x80u);
		} else if (b <= 0xbfu) {
			size_t ll = (size_t)(b - 0xb7u);
			if (pos + 1u + ll > len) return false;
			size_t flen = 0;
			for (size_t i = 0; i < ll; ++i) flen = (flen << 8) | rlp[pos + 1u + i];
			pos += 1u + ll + flen;
		} else {
			return false;
		}
	}
	if (pos + 21u > len || rlp[pos] != (0x80u + 20u)) return false;
	memcpy(to_out, rlp + pos + 1u, 20);
	return !is_zero_bytes(to_out, 20);
}

static int handle_opcode(const uint8_t *req, size_t req_len, uint8_t *reply, size_t reply_cap,
			 size_t *reply_len, const char **err_out)
{
	*reply_len = 0;
	*err_out = "OPCODE_FAILED";
	if (!req || req_len == 0) {
		*err_out = "EMPTY_OPCODE";
		return -1;
	}
	if (s_boot_failed_closed || hal_its_exists(HAL_UID_WIPE_JOURNAL)) {
		*err_out = "WIPE_PENDING_BLOCKED";
		return -1;
	}
	if (hal_ble_consume_drop_frame()) {
		*err_out = "BAD_FRAME";
		return -1;
	}

	uint8_t op = req[0];
	switch (op) {
	case NU54_ACCOUNT_PROOF_OP: { /* 0x79 */
		if (req_len != NU54_ACCOUNT_PROOF_REQUEST_SIZE || !has_wallet_seed()) {
			*err_out = "ACCOUNT_PROOF_BAD";
			return -1;
		}
		uint8_t acct[20], pre[NU54_LOCAL_PREIMAGE_SIZE], dig[32], raw[64], sig65[65];
		uint8_t stmt[NU54_ACCOUNT_STATEMENT_SIZE], id_sig[64];
		if (!get_primary_evm_account(acct) || !nu54_account_preimage(acct, req + 1, pre)) {
			*err_out = "ACCOUNT_PROOF_ERR";
			return -1;
		}
		nu54_keccak256(pre, sizeof(pre), dig);
		if (device_spending_hd_sign(acct, dig, raw) != 0 ||
		    nu54_sig_finish(dig, raw, acct, sig65) != NU54_SIG_OK) {
			*err_out = "ACCOUNT_PROOF_SIGN";
			return -1;
		}
		nu54_account_statement(acct, req + 1, sig65, stmt);
		if (hal_crypto_identity_sign(stmt, sizeof(stmt), id_sig) != 0 ||
		    reply_cap < NU54_ACCOUNT_PROOF_REPLY_SIZE) {
			*err_out = "ACCOUNT_PROOF_ID";
			return -1;
		}
		reply[0] = NU54_ACCOUNT_PROOF_OP;
		memcpy(reply + 1, acct, 20);
		memcpy(reply + 21, sig65, 65);
		memcpy(reply + 86, id_sig, 64);
		*reply_len = NU54_ACCOUNT_PROOF_REPLY_SIZE;
		return 0;
	}

	case NU54_SPEND_SET_RETURN_OP: { /* 0x7a */
		if (req_len != 21u || !has_wallet_seed()) {
			*err_out = "SET_RETURN_BAD";
			return -1;
		}
		uint8_t primary[20], existing[20];
		if (!get_primary_evm_account(primary) || is_zero_bytes(req + 1, 20) ||
		    memcmp(req + 1, primary, 20) == 0 || get_evm_return_addr(existing)) {
			*err_out = "SET_RETURN_REFUSED";
			return -1;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
		if (!consume_physical_confirm()) {
			hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 9);
			reply[0] = 0;
			*reply_len = 1;
			return 0;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_PRESSED, 4);
		if (verify_queued_pin(err_out) != 0) return -1;
		if (psa_its_set(HAL_UID_EVM_RETURN, 20, req + 1, PSA_STORAGE_FLAG_NONE) != PSA_SUCCESS) {
			*err_out = "SET_RETURN_IO";
			return -1;
		}
		hal_panel_clear_leds();
		reply[0] = NU54_SPEND_SET_RETURN_OP;
		memcpy(reply + 1, req + 1, 20);
		*reply_len = 21u;
		return 0;
	}

	case NU54_SPEND_RETURN_OP: { /* 0x7b */
		uint8_t primary[20], ret_addr[20];
		if (req_len != 49u || !has_wallet_seed() || !get_primary_evm_account(primary) ||
		    !get_evm_return_addr(ret_addr) || s_order_open) {
			*err_out = "RETURN_LEGACY_REFUSED";
			return -1;
		}
		uint64_t amount = get64be(req + 1);
		uint64_t valid_before = get64be(req + 9);
		const uint8_t *nonce = req + 17;
		uint64_t now = hal_clock_now_sec();
		if (amount == 0 || is_zero_bytes(nonce, 32) || valid_before <= now ||
		    valid_before - now > NU54_SPEND_RETURN_MAX_SECONDS) {
			*err_out = "RETURN_LEGACY_BOUNDS";
			return -1;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
		if (!consume_physical_confirm()) {
			hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 9);
			reply[0] = 0;
			*reply_len = 1;
			return 0;
		}
		bool locked = hal_panel_pin_is_locked();
		hal_panel_set_led_pattern(NU54_LED_PAT_PRESSED, locked ? 16 : 4);
		if (!locked && verify_queued_pin(err_out) != 0) return -1;

		uint8_t pre[NU54_LOCAL_PREIMAGE_SIZE], dig[32], raw[64], sig65[65];
		nu54_spend_return_preimage(s_enrolled_token, primary, ret_addr, amount, valid_before, nonce, pre);
		nu54_keccak256(pre, sizeof(pre), dig);
		if (device_spending_hd_sign(primary, dig, raw) != 0 ||
		    nu54_sig_finish(dig, raw, primary, sig65) != NU54_SIG_OK) {
			*err_out = "RETURN_LEGACY_SIGN";
			return -1;
		}
		if (locked) (void)hal_panel_pin_mark_locked_returned();
		else hal_panel_set_led_pattern(NU54_LED_PAT_SIGNED, 7);
		reply[0] = NU54_SPEND_RETURN_OP;
		memcpy(reply + 1, ret_addr, 20);
		memcpy(reply + 21, sig65, 65);
		*reply_len = 86u;
		return 0;
	}

	case NU54_SPEND_RESET_OP: { /* 0x7c */
		if (req_len != 1u || s_order_open || !has_wallet_seed()) {
			*err_out = "RESET_REFUSED";
			return -1;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
		if (!consume_physical_confirm()) {
			hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 9);
			reply[0] = 0;
			*reply_len = 1;
			return 0;
		}
		if (verify_queued_pin(err_out) != 0) return -1;
		uint8_t nonce[32];
		if (hal_crypto_random(nonce, sizeof(nonce)) != 0 || execute_zeroize_now(nonce, err_out) != 0) {
			return -1;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_RESET_DONE, 18);
		reply[0] = NU54_SPEND_RESET_OP;
		*reply_len = 1u;
		return 0;
	}

	case NU54_SPEND_RESET_NONCE_OP: { /* 0x7d */
		if (req_len != 1u || hal_crypto_random(s_reset_nonce, 32) != 0) {
			*err_out = "RESET_NONCE_BAD";
			return -1;
		}
		s_has_reset_nonce = true;
		reply[0] = NU54_SPEND_RESET_NONCE_OP;
		memcpy(reply + 1, s_reset_nonce, 32);
		*reply_len = 33u;
		return 0;
	}

	case NU54_SPEND_OPERATOR_RESET_OP: { /* 0x7e */
		if (req_len != 97u || !s_has_reset_nonce || !s_has_operator_pub || s_order_open) {
			*err_out = "OPERATOR_RESET_REFUSED";
			return -1;
		}
		bool nonce_ok = (memcmp(req + 1, s_reset_nonce, 32) == 0);
		s_has_reset_nonce = false;
		secure_zero(s_reset_nonce, sizeof(s_reset_nonce));
		if (!nonce_ok) {
			*err_out = "OPERATOR_RESET_NONCE";
			return -1;
		}
		uint8_t stmt[80];
		if (nu54_hw_v2_mode_wipe_statement(s_mode_state.hw_uid, s_mode_state.rental_gen, req + 1, stmt) != 0 ||
		    cb_verify_operator(NULL, stmt, sizeof(stmt), req + 33) != 0) {
			*err_out = "OPERATOR_RESET_SIG";
			return -1;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
		if (!consume_physical_confirm()) {
			reply[0] = 0;
			*reply_len = 1;
			return 0;
		}
		if (execute_zeroize_now(req + 1, err_out) != 0) return -1;
		hal_panel_set_led_pattern(NU54_LED_PAT_RESET_DONE, 18);
		reply[0] = NU54_SPEND_OPERATOR_RESET_OP;
		*reply_len = 1u;
		return 0;
	}

	case NU54_SPEND_STATUS_OP: { /* 0x7f: 75-byte V2 extended status via real nu54_hw_v2_status_encode! */
		if (req_len != 1u) {
			*err_out = "BAD_STATUS_REQ";
			return -1;
		}
		nu54_hw_v2_status st;
		memset(&st, 0, sizeof(st));
		(void)get_primary_evm_account(st.primary_account);
		st.evm_return_set = get_evm_return_addr(st.evm_return_address);
		uint8_t btc_script[NU54_BTC_RETURN_SCRIPT_MAX];
		uint8_t btc_len = 0;
		(void)get_btc_return_script(btc_script, &btc_len);
		st.per_payment = s_per_payment_cap;
		st.daily = s_daily_cap;
		st.pin_wait = hal_panel_pin_wait_value();
		st.order_open = s_order_open;
		st.left_today = get_daily_left();
		st.capabilities = (uint8_t)(NU54_SPEND_CAP_V2_BASE | (btc_len > 0 ? NU54_SPEND_CAP_BTC_RETURN_SET : 0u));
		st.device_mode = s_mode_state.device_mode;
		st.pin_fail_count = hal_panel_pin_fail_count();
		st.btc_return_script_len = btc_len;

		if (nu54_hw_v2_status_encode(&st, true, reply, reply_cap, reply_len) != 0) {
			*err_out = "STATUS_ENCODE_ERR";
			return -1;
		}
		return 0;
	}

	case 0x80u: { /* OrderEscrow ReceiveWithAuthorization payment: [0x80, confirmer(20), quote(672)] */
		if (req_len != 1u + 20u + NU54_V2_UNSIGNED_SIZE) {
			*err_out = "ORDER_REQ_LEN";
			return -1;
		}
		uint8_t primary[20], ret_addr[20];
		if (!has_wallet_seed() || !get_primary_evm_account(primary)) {
			*err_out = "NO_WALLET";
			return -1;
		}
		if (!get_evm_return_addr(ret_addr)) {
			*err_out = "RETURN_ADDRESS_REQUIRED_BEFORE_PAYMENT";
			return -1;
		}
		if (hal_panel_pin_is_locked()) {
			hal_panel_set_led_pattern(NU54_LED_PAT_PIN_LOCKED, 15);
			*err_out = "PIN_LOCKED";
			return -1;
		}
		const uint8_t *confirmer = req + 1;
		const uint8_t *quote = req + 21;
		if (memcmp(quote + NU54_V2_PAYER_OFFSET + 12, primary, 20) != 0) {
			*err_out = "ORDER_PAYER_MISMATCH";
			return -1;
		}
		uint64_t expires_at = get64be(quote + NU54_V2_EXPIRES_AT_OFFSET + 24);
		uint64_t now = hal_clock_now_sec();
		if (expires_at <= now || expires_at - now > NU54_ORDER_MAX_SECONDS) {
			*err_out = "ORDER_EXPIRED_OR_TOO_LONG";
			return -1;
		}
		uint64_t amount = get64be(quote + NU54_V2_AMOUNT_OFFSET + 24);
		if (amount == 0 || amount > s_per_payment_cap) {
			*err_out = "OVER_PER_PAYMENT_CAP";
			return -1;
		}
		if (amount > get_daily_left()) {
			*err_out = "OVER_DAILY_CAP";
			return -1;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
		if (!consume_physical_confirm()) {
			hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 9);
			*err_out = "USER_REJECTED";
			return -1;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_PRESSED, 4);
		if (verify_queued_pin(err_out) != 0) return -1;

		uint8_t pre[NU54_LOCAL_PREIMAGE_SIZE], dig[32], raw[64], sig65[65];
		if (!nu54_order_preimage(quote, confirmer, pre)) {
			*err_out = "ORDER_PREIMAGE_ERR";
			return -1;
		}
		nu54_keccak256(pre, sizeof(pre), dig);
		if (charge_daily(amount) != 0) {
			*err_out = "OVER_DAILY_CAP";
			return -1;
		}
		if (device_spending_hd_sign(primary, dig, raw) != 0 ||
		    nu54_sig_finish(dig, raw, primary, sig65) != NU54_SIG_OK) {
			*err_out = "ORDER_SIGN_ERR";
			return -1;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_SIGNED, 6);
		reply[0] = 0x80u;
		memcpy(reply + 1, sig65, 65);
		*reply_len = 66u;
		return 0;
	}

	case 0x81u: { /* Clock set: [0x81, epochSec(8BE)] */
		if (req_len != 9u) {
			*err_out = "CLOCK_SET_BAD";
			return -1;
		}
		uint64_t ts = get64be(req + 1);
		if (ts > hal_clock_base_wall_sec()) hal_clock_set_wall_sec(ts);
		reply[0] = 0x81u;
		put64be(reply + 1, hal_clock_now_sec());
		*reply_len = 9u;
		return 0;
	}

	case NU54_SPEND_CHAINS_OP: { /* 0x82 */
		if (req_len != 1u || !has_wallet_seed()) {
			*err_out = !has_wallet_seed() ? "NO_SEED" : "BAD_CHAINS_REQ";
			return -1;
		}
		if (reply_cap < NU54_SPEND_CHAINS_REPLY_SIZE ||
		    device_spending_hd_chains(reply, NU54_SPEND_CHAINS_OP) != 0) {
			*err_out = "CHAINS_ERR";
			return -1;
		}
		*reply_len = NU54_SPEND_CHAINS_REPLY_SIZE;
		return 0;
	}

	case NU54_SPEND_ACCOUNT_ADD_OP: { /* 0x83 */
		if (req_len != 6u || !has_wallet_seed()) {
			*err_out = "ACCOUNT_ADD_BAD";
			return -1;
		}
		uint8_t chain = req[1];
		uint32_t idx = get32be(req + 2);
		int check = device_spending_hd_check(chain, idx);
		if (check < 0) {
			*err_out = "ACCOUNT_ADD_GAP_OR_CHAIN";
			return -1;
		}
		if (check == 0) {
			hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
			if (!consume_physical_confirm()) {
				hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 9);
				reply[0] = 0;
				*reply_len = 1;
				return 0;
			}
		}
		reply[0] = NU54_SPEND_ACCOUNT_ADD_OP;
		if (device_spending_hd_add(chain, idx, reply + 1) != 0) {
			*err_out = "ACCOUNT_ADD_ERR";
			return -1;
		}
		if (check == 0) hal_panel_set_led_pattern(NU54_LED_PAT_SIGNED, 7);
		*reply_len = 1u + NU54_SPEND_ENTRY_SIZE;
		return 0;
	}

	case NU54_SPEND_ACCOUNTS_OP: { /* 0x84 */
		if (req_len != 1u) {
			*err_out = "BAD_ACCOUNTS_REQ";
			return -1;
		}
		if (!has_wallet_seed()) {
			reply[0] = NU54_SPEND_ACCOUNTS_OP;
			reply[1] = 0;
			*reply_len = 2u;
			return 0;
		}
		if (device_spending_hd_accounts(NU54_SPEND_ACCOUNTS_OP, reply, reply_cap, reply_len) != 0) {
			*err_out = "ACCOUNTS_ERR";
			return -1;
		}
		return 0;
	}

	case NU54_SPEND_ACCOUNT_PROOF_OP: { /* 0x85 */
		if (req_len != NU54_SPEND_PROOF_REQUEST_SIZE || !has_wallet_seed()) {
			*err_out = "ACCOUNT_PROOF_BAD";
			return -1;
		}
		uint8_t chain = req[1];
		uint32_t idx = get32be(req + 2);
		const uint8_t *chal = req + 6;
		if (is_zero_bytes(chal, 32)) {
			*err_out = "PROOF_CHALLENGE";
			return -1;
		}
		uint8_t entry[NU54_SPEND_ENTRY_SIZE], acct_sig[65];
		uint8_t stmt[NU54_SPEND_STATEMENT_SIZE], id_sig[64];
		if (device_spending_hd_prove(chain, idx, chal, entry, acct_sig) != 0 ||
		    nu54_spend_proof_statement(chain, idx, chal, entry + 5, entry + 38, acct_sig, stmt) != 0 ||
		    hal_crypto_identity_sign(stmt, sizeof(stmt), id_sig) != 0 ||
		    reply_cap < NU54_SPEND_PROOF_REPLY_SIZE) {
			*err_out = "ACCOUNT_PROOF_ERR";
			return -1;
		}
		reply[0] = NU54_SPEND_ACCOUNT_PROOF_OP;
		memcpy(reply + 1, entry, NU54_SPEND_ENTRY_SIZE);
		memcpy(reply + 1 + NU54_SPEND_ENTRY_SIZE, acct_sig, 65);
		memcpy(reply + 1 + NU54_SPEND_ENTRY_SIZE + 65, id_sig, 64);
		*reply_len = NU54_SPEND_PROOF_REPLY_SIZE;
		return 0;
	}

	case NU54_SPEND_RETURN_V2_OP: { /* 0x87 */
		if (!has_wallet_seed() || s_order_open) {
			*err_out = "RETURN_V2_NOT_READY";
			return -1;
		}
		nu54_hw_v2_return_v2_req r;
		if (nu54_hw_v2_return_v2_decode(req, req_len, &r) != 0) {
			*err_out = "RETURN_V2_MALFORMED";
			return -1;
		}
		nu54_spend_accounts accounts;
		if (get_spend_accounts(&accounts) != 0) {
			*err_out = "RETURN_V2_NO_ACCOUNTS";
			return -1;
		}
		uint8_t evm_ret[20];
		bool evm_ret_set = get_evm_return_addr(evm_ret);
		uint64_t now = hal_clock_now_sec();
		if (nu54_hw_v2_return_v2_policy_check(&r, &accounts, evm_ret, evm_ret_set, s_return_vault,
						      s_has_return_vault, hal_panel_pin_is_locked(), now, now) != 0) {
			hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 11);
			*err_out = "RETURN_V2_POLICY_REFUSED";
			return -1;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
		if (!consume_physical_confirm()) {
			hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 9);
			reply[0] = 0;
			*reply_len = 1;
			return 0;
		}
		bool locked = hal_panel_pin_is_locked();
		hal_panel_set_led_pattern(NU54_LED_PAT_PRESSED, locked ? 16 : 4);
		if (!locked && verify_queued_pin(err_out) != 0) return -1;

		const bool to_vault = nu54_hw_v2_return_v2_is_vault(&r, s_return_vault, s_has_return_vault);
		uint8_t pub[33], from[20], pre[NU54_LOCAL_PREIMAGE_SIZE], dig[32], raw[64], sig65[65];
		if (device_spending_hd_derive_account(r.chain_code, r.account_index, pub, from) != 0 ||
		    nu54_hw_v2_return_v2_preimage_for(&r, from, to_vault, pre) != 0) {
			*err_out = "RETURN_V2_PREIMAGE";
			return -1;
		}
		nu54_keccak256(pre, sizeof(pre), dig);
		if (device_spending_hd_sign_account(r.chain_code, r.account_index, dig, pub, from, raw) != 0 ||
		    nu54_sig_finish(dig, raw, from, sig65) != NU54_SIG_OK ||
		    reply_cap < NU54_RETURN_V2_REPLY_SIZE ||
		    nu54_hw_v2_return_v2_encode_reply(0u, sig65, reply) != 0) {
			*err_out = "RETURN_V2_SIGN";
			return -1;
		}
		if (locked) (void)hal_panel_pin_mark_locked_returned();
		else hal_panel_set_led_pattern(NU54_LED_PAT_SIGNED, 7);
		*reply_len = NU54_RETURN_V2_REPLY_SIZE;
		return 0;
	}

	case NU54_SPEND_RETURN_EVM_OP: { /* 0x88 */
		uint8_t evm_ret[20];
		if (!has_wallet_seed() || s_order_open || !get_evm_return_addr(evm_ret)) {
			*err_out = "RETURN_EVM_NOT_READY";
			return -1;
		}
		nu54_hw_v2_return_evm_req r;
		if (nu54_hw_v2_return_evm_decode(req, req_len, &r) != 0) {
			*err_out = "RETURN_EVM_MALFORMED";
			return -1;
		}
		nu54_spend_accounts accounts;
		if (get_spend_accounts(&accounts) != 0) {
			*err_out = "RETURN_EVM_NO_ACCOUNTS";
			return -1;
		}
		nu54_evm_intent intent;
		uint8_t token_addr[20] = {0};
		bool use_token = false;
		if (nu54_hw_v2_validate_evm_return(&r, &accounts, evm_ret, true, NULL, SIM_EVM_MAX_FEE_WEI, &intent) != 0) {
			/* Retry as ERC-20 transfer(address,uint256) where RLP `to` is the token contract */
			if (!extract_eip1559_to_addr(r.rlp, r.rlp_len, token_addr) ||
			    nu54_hw_v2_validate_evm_return(&r, &accounts, evm_ret, true, token_addr,
							   SIM_EVM_MAX_FEE_WEI, &intent) != 0) {
				*err_out = "RETURN_EVM_POLICY_REFUSED";
				return -1;
			}
			use_token = true;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
		if (!consume_physical_confirm()) {
			hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 9);
			reply[0] = 0;
			*reply_len = 1;
			return 0;
		}
		bool locked = hal_panel_pin_is_locked();
		hal_panel_set_led_pattern(NU54_LED_PAT_PRESSED, locked ? 16 : 4);
		if (!locked && verify_queued_pin(err_out) != 0) return -1;

		uint8_t pub[33], from[20], raw[64], sig65[65], signed_tx[NU54_EVM_SIGNED_MAX];
		size_t signed_len = 0;
		const nu54_spend_chain *spec = nu54_spend_chain_get(r.chain_code);
		nu54_evm_policy policy = {.chain = spec->chain_id, .total_fee_limit = SIM_EVM_MAX_FEE_WEI};
		if (use_token) memcpy(policy.token, token_addr, 20);
		if (device_spending_hd_sign_account(r.chain_code, r.account_index, intent.digest, pub, from, raw) != 0 ||
		    nu54_sig_finish(intent.digest, raw, from, sig65) != NU54_SIG_OK ||
		    nu54_evm_serialize(r.rlp, r.rlp_len, &policy, sig65, signed_tx, &signed_len) != 0 ||
		    nu54_hw_v2_return_evm_encode_reply(signed_tx, signed_len, reply, reply_cap, reply_len) != 0) {
			*err_out = "RETURN_EVM_SIGN";
			return -1;
		}
		if (locked) (void)hal_panel_pin_mark_locked_returned();
		else hal_panel_set_led_pattern(NU54_LED_PAT_SIGNED, 7);
		return 0;
	}

	case NU54_SPEND_RETURN_BTC_OP: { /* 0x89 */
		uint8_t btc_script[NU54_BTC_RETURN_SCRIPT_MAX];
		uint8_t btc_len = 0;
		if (!has_wallet_seed() || s_order_open || !get_btc_return_script(btc_script, &btc_len)) {
			*err_out = "RETURN_BTC_NOT_READY";
			return -1;
		}
		nu54_hw_v2_return_btc_req r;
		if (nu54_hw_v2_return_btc_decode(req, req_len, &r) != 0) {
			*err_out = "RETURN_BTC_MALFORMED";
			return -1;
		}
		nu54_spend_accounts accounts;
		if (get_spend_accounts(&accounts) != 0) {
			*err_out = "RETURN_BTC_NO_ACCOUNTS";
			return -1;
		}
		nu54_btc_policy pol = {
			.hash256 = cb_btc_hash256,
			.derive = cb_btc_derive,
			.wallet = NULL,
			.fingerprint = compute_master_fingerprint(),
			.coin = 1u,
			.account = 0u,
			.max_fee = s_btc_max_fee_sats,
		};
		nu54_btc_intent intent;
		if (nu54_hw_v2_validate_btc_return(&r, &accounts, btc_script, btc_len, &pol, &intent) != 0) {
			*err_out = "RETURN_BTC_POLICY_REFUSED";
			return -1;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
		if (!consume_physical_confirm()) {
			hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 9);
			reply[0] = 0;
			*reply_len = 1;
			return 0;
		}
		bool locked = hal_panel_pin_is_locked();
		hal_panel_set_led_pattern(NU54_LED_PAT_PRESSED, locked ? 16 : 4);
		if (!locked && verify_queued_pin(err_out) != 0) return -1;

		uint8_t signed_tx[NU54_RETURN_BTC_SIGNED_MAX];
		size_t signed_len = 0;
		if (nu54_btc_finalize(r.psbt, r.psbt_len, &pol, intent.commitment, cb_btc_sign,
				      signed_tx, sizeof(signed_tx), &signed_len) != 0 ||
		    nu54_hw_v2_return_btc_encode_reply(signed_tx, signed_len, reply, reply_cap, reply_len) != 0) {
			*err_out = "RETURN_BTC_SIGN";
			return -1;
		}
		if (locked) (void)hal_panel_pin_mark_locked_returned();
		else hal_panel_set_led_pattern(NU54_LED_PAT_SIGNED, 7);
		return 0;
	}

	case NU54_SPEND_PIN_CHANGE_OP: { /* 0x8a */
		if (req_len != 1u || !has_wallet_seed()) {
			*err_out = "PIN_CHANGE_BAD";
			return -1;
		}
		if (hal_panel_pin_is_locked()) {
			hal_panel_set_led_pattern(NU54_LED_PAT_PIN_LOCKED, 15);
			*err_out = "PIN_LOCKED";
			return -1;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
		if (!consume_physical_confirm()) {
			reply[0] = 0;
			*reply_len = 1;
			return 0;
		}
		if (verify_queued_pin(err_out) != 0) return -1;
		reply[0] = NU54_SPEND_PIN_CHANGE_OP;
		*reply_len = 1u;
		return 0;
	}

	case NU54_SPEND_SET_BTC_RETURN_OP: { /* 0x8b */
		if (!has_wallet_seed()) {
			*err_out = "BTC_RETURN_NO_WALLET";
			return -1;
		}
		nu54_hw_v2_btc_return_req r;
		if (nu54_hw_v2_btc_return_decode(req, req_len, &r) != 0) {
			*err_out = "BTC_RETURN_REQ";
			return -1;
		}
		uint8_t cur_script[NU54_BTC_RETURN_SCRIPT_MAX];
		uint8_t cur_len = 0;
		bool already_set = get_btc_return_script(cur_script, &cur_len);
		if (r.action == NU54_BTC_RETURN_QUERY) {
			if (nu54_hw_v2_btc_return_encode_reply(already_set, cur_script, cur_len,
							       reply, reply_cap, reply_len) != 0) {
				*err_out = "BTC_RETURN_ENC";
				return -1;
			}
			return 0;
		}
		if (already_set) {
			*err_out = "BTC_RETURN_ALREADY_SET";
			return -1;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
		if (!consume_physical_confirm()) {
			hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 9);
			reply[0] = 0;
			*reply_len = 1;
			return 0;
		}
		hal_panel_set_led_pattern(NU54_LED_PAT_PRESSED, 4);
		if (verify_queued_pin(err_out) != 0) return -1;
		uint8_t rec[1 + NU54_BTC_RETURN_SCRIPT_MAX];
		memset(rec, 0, sizeof(rec));
		rec[0] = r.script_len;
		memcpy(rec + 1, r.script, r.script_len);
		if (psa_its_set(HAL_UID_BTC_RETURN, sizeof(rec), rec, PSA_STORAGE_FLAG_NONE) != PSA_SUCCESS ||
		    nu54_hw_v2_btc_return_encode_reply(true, r.script, r.script_len,
						       reply, reply_cap, reply_len) != 0) {
			*err_out = "BTC_RETURN_IO";
			return -1;
		}
		hal_panel_clear_leds();
		return 0;
	}

	case NU54_HW_TELEMETRY_OP: { /* 0x8c */
		uint8_t sub = 0;
		if (nu54_hw_v2_telemetry_req_decode(req, req_len, &sub) != 0) {
			*err_out = "TELEMETRY_REQ";
			return -1;
		}
		if (sub == NU54_HW_TELEMETRY_SUBSCRIBE) hal_panel_set_telemetry_subscribed(true);
		else if (sub == NU54_HW_TELEMETRY_UNSUBSCRIBE) hal_panel_set_telemetry_subscribed(false);
		if (reply_cap < NU54_HW_TELEMETRY_SIZE || hal_panel_encode_telemetry(reply) != 0) {
			*err_out = "TELEMETRY_ENC";
			return -1;
		}
		*reply_len = NU54_HW_TELEMETRY_SIZE;
		return 0;
	}

	case NU54_MODE_LIFECYCLE_OP: { /* 0x8d */
		nu54_hw_v2_mode_req r;
		if (nu54_hw_v2_mode_req_decode(req, req_len, &r) != 0) {
			*err_out = "MODE_REQ_INVALID";
			return -1;
		}
		switch (r.sub_op) {
		case NU54_MODE_SUBOP_GET_ATTESTATION:
			if (reply_cap < NU54_MODE_ATTEST_SIZE ||
			    nu54_hw_v2_mode_attest_encode(NU54_MODE_SUBOP_GET_ATTESTATION, &s_mode_state, r.nonce,
							  cb_sign_identity, NULL, reply) != 0) {
				*err_out = "MODE_ATTEST_ERR";
				return -1;
			}
			*reply_len = NU54_MODE_ATTEST_SIZE;
			return 0;

		case NU54_MODE_SUBOP_ENTER_PERSONAL_OWNER: {
			if (s_mode_state.device_mode != NU54_DEVICE_MODE_FACTORY) {
				*err_out = "MODE_MUST_BE_FACTORY";
				return -1;
			}
			if (strlen(s_queued_pin) < NU54_PIN_LEN) {
				*err_out = "PIN_NOT_SET";
				return -1;
			}
			char pin4[NU54_PIN_LEN + 1];
			memcpy(pin4, s_queued_pin, NU54_PIN_LEN);
			pin4[NU54_PIN_LEN] = '\0';
			if (nu54_pin_is_weak(pin4, NU54_PIN_LEN)) {
				secure_zero(pin4, sizeof(pin4));
				*err_out = "PIN_WEAK";
				return -1;
			}
			hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
			bool approved = consume_physical_confirm();
			if (!approved) {
				secure_zero(pin4, sizeof(pin4));
				hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 9);
				*err_out = "USER_REJECTED";
				return -1;
			}
			if (nu54_hw_v2_enter_personal(&s_mode_state, true, save_mode_state_its, NULL) != 0) {
				secure_zero(pin4, sizeof(pin4));
				*err_out = "MODE_ENTER_PERSONAL_ERR";
				return -1;
			}
			if (hal_panel_pin_set(pin4) != 0) {
				secure_zero(pin4, sizeof(pin4));
				*err_out = "PIN_WEAK";
				return -1;
			}
			secure_zero(pin4, sizeof(pin4));
			if (device_spending_hd_create() != 0) {
				*err_out = "SEED_CREATE_ERR";
				return -1;
			}
			hal_panel_set_device_mode(NU54_DEVICE_MODE_PERSONAL);
			hal_panel_clear_leds();
			/* H-06: immediately close SW4 window & refresh adv (4e3501 -> 4e3500) */
			hal_ble_close_sw4_window();
			hal_ble_set_owner_absent(false);
			init_v1_session();
			if (reply_cap < NU54_MODE_ATTEST_SIZE ||
			    nu54_hw_v2_mode_attest_encode(NU54_MODE_SUBOP_ENTER_PERSONAL_OWNER, &s_mode_state,
							  r.owner_hash, cb_sign_identity, NULL, reply) != 0) {
				*err_out = "MODE_ATTEST_ERR";
				return -1;
			}
			*reply_len = NU54_MODE_ATTEST_SIZE;
			return 0;
		}

		case NU54_MODE_SUBOP_ENTER_RENTAL_PROV: {
			if (!s_has_operator_pub) {
				*err_out = "MODE_RENTAL_NO_OPERATOR_KEY";
				return -1;
			}
			if (s_mode_state.device_mode != NU54_DEVICE_MODE_FACTORY) {
				*err_out = "MODE_MUST_BE_FACTORY";
				return -1;
			}
			if (r.rental_gen <= s_mode_state.rental_gen) {
				*err_out = "MODE_RENTAL_ROLLBACK";
				return -1;
			}
			if (strlen(s_queued_pin) < NU54_PIN_LEN) {
				*err_out = "PIN_NOT_SET";
				return -1;
			}
			char pin4[NU54_PIN_LEN + 1];
			memcpy(pin4, s_queued_pin, NU54_PIN_LEN);
			pin4[NU54_PIN_LEN] = '\0';
			if (nu54_pin_is_weak(pin4, NU54_PIN_LEN)) {
				secure_zero(pin4, sizeof(pin4));
				*err_out = "PIN_WEAK";
				return -1;
			}
			if (nu54_hw_v2_enter_rental(&s_mode_state, r.rental_gen, r.signature,
						    cb_verify_operator, NULL, save_mode_state_its, NULL) != 0) {
				secure_zero(pin4, sizeof(pin4));
				*err_out = "MODE_RENTAL_BAD_SIG";
				return -1;
			}
			if (hal_panel_pin_set(pin4) != 0) {
				secure_zero(pin4, sizeof(pin4));
				*err_out = "PIN_WEAK";
				return -1;
			}
			secure_zero(pin4, sizeof(pin4));
			if (device_spending_hd_create() != 0) {
				*err_out = "SEED_CREATE_ERR";
				return -1;
			}
			hal_panel_set_device_mode(NU54_DEVICE_MODE_RENTAL);
			hal_panel_clear_leds();
			/* H-06: immediately close SW4 window & refresh adv (4e3501 -> 4e3500) */
			hal_ble_close_sw4_window();
			hal_ble_set_owner_absent(false);
			init_v1_session();

			uint8_t chal_in[NU54_MODE_RENTAL_CHAL_INPUT_SIZE], chal_hash[32];
			if (nu54_hw_v2_mode_rental_challenge_input(r.rental_gen, s_operator_pub, chal_in) != 0 ||
			    hal_crypto_sha256(chal_in, sizeof(chal_in), chal_hash) != 0 ||
			    reply_cap < NU54_MODE_ATTEST_SIZE ||
			    nu54_hw_v2_mode_attest_encode(NU54_MODE_SUBOP_ENTER_RENTAL_PROV, &s_mode_state,
							  chal_hash, cb_sign_identity, NULL, reply) != 0) {
				*err_out = "MODE_RENTAL_ATTEST_ERR";
				return -1;
			}
			*reply_len = NU54_MODE_ATTEST_SIZE;
			return 0;
		}

		case NU54_MODE_SUBOP_ZEROIZE_FACTORY: {
			if (s_order_open) {
				*err_out = "MODE_WIPE_ORDER_OPEN";
				return -1;
			}
			if (s_mode_state.device_mode == NU54_DEVICE_MODE_FACTORY) {
				*err_out = "MODE_ALREADY_FACTORY";
				return -1;
			}
			bool sw1_ok = false;
			bool pin_ok = false;
			if (r.has_op_sig) {
				if (!s_has_operator_pub) {
					*err_out = "MODE_WIPE_NO_OPERATOR_KEY";
					return -1;
				}
			} else if (s_mode_state.device_mode == NU54_DEVICE_MODE_RENTAL) {
				*err_out = "RENTAL_WIPE_AUTH_REQUIRED";
				return -1;
			} else {
				/* PERSONAL mode 34B owner wipe: requires SW1 + PIN! */
				hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
				sw1_ok = consume_physical_confirm();
				if (!sw1_ok) {
					hal_panel_set_led_pattern(NU54_LED_PAT_FAILED, 9);
					*err_out = "USER_REJECTED";
					return -1;
				}
				hal_panel_set_led_pattern(NU54_LED_PAT_PRESSED, 4);
				if (verify_queued_pin(err_out) != 0) return -1;
				pin_ok = true;
			}

			if (nu54_hw_v2_authorize_wipe(&s_mode_state, &r, sw1_ok, pin_ok, hal_crypto_sha256,
						      cb_verify_operator, NULL) != 0) {
				*err_out = r.has_op_sig ? "MODE_WIPE_BAD_SIG" : "RENTAL_WIPE_AUTH_REQUIRED";
				return -1;
			}
			if (execute_zeroize_now(r.nonce, err_out) != 0) return -1;
			hal_panel_set_led_pattern(NU54_LED_PAT_RESET_DONE, 18);
			if (reply_cap < NU54_MODE_ATTEST_SIZE ||
			    nu54_hw_v2_mode_attest_encode(NU54_MODE_SUBOP_ZEROIZE_FACTORY, &s_mode_state,
							  r.nonce, cb_sign_identity, NULL, reply) != 0) {
				*err_out = "MODE_WIPE_ATTEST_ERR";
				return -1;
			}
			*reply_len = NU54_MODE_ATTEST_SIZE;
			return 0;
		}
		default:
			*err_out = "MODE_UNKNOWN_SUBOP";
			return -1;
		}
	}

	default:
		*err_out = "UNSUPPORTED_OPCODE";
		return -1;
	}
}

/* ---- Protocol v1 NUS Frame Handler (real nu54_frame.c + nu54_cbor.c + nu54_session.c) ---- */

struct v1_emit_ctx {
	const char *role;
	bool emit_events;
	char *out_json;
	size_t out_cap;
	size_t out_used;
	size_t count;
};

static void v1_frag_emit_cb(int link_id, const uint8_t *frag, size_t frag_len, void *opaque)
{
	struct v1_emit_ctx *c = (struct v1_emit_ctx *)opaque;
	char hex[NU54_MAX_ENVELOPE_LEN * 2 + 8];
	if (frag_len * 2 + 1 > sizeof(hex)) return;
	hal_hex_encode(frag, frag_len, hex);

	if (c->emit_events && s_events_enabled) {
		fprintf(stdout,
			"{\"event\":\"v1_tx\",\"type\":\"v1_tx\",\"linkId\":%d,\"role\":\"%s\",\"fragmentHex\":\"%s\"}\n",
			link_id, c->role, hex);
		fflush(stdout);
	}
	if (c->out_json && c->out_used < c->out_cap) {
		int w = snprintf(c->out_json + c->out_used, c->out_cap - c->out_used,
				 "%s{\"linkId\":%d,\"role\":\"%s\",\"fragmentHex\":\"%s\"}",
				 c->count > 0 ? "," : "", link_id, c->role, hex);
		if (w > 0 && (size_t)w < c->out_cap - c->out_used) c->out_used += (size_t)w;
	}
	c->count++;
	(void)s_v1_tx_buf;
	(void)s_v1_tx_count;
}

static void emit_v1_session_out(int link_id, const nu54_out_t *out, struct v1_emit_ctx *ectx)
{
	for (int i = 0; i < out->kiosk_count; ++i) {
		ectx->role = "kiosk";
		(void)hal_ble_frame_body(link_id, out->kiosk[i], out->kiosk_len[i], v1_frag_emit_cb, ectx);
	}
	if (out->phone_count > 0) {
		ectx->role = "phone";
		for (int p = 0; p < NU54_LINK_MAX; ++p) {
			if (nu54_links_is_phone(hal_ble_links(), p)) {
				(void)hal_ble_frame_body(p, out->phone, out->phone_len, v1_frag_emit_cb, ectx);
			}
		}
	}
}

/* ---- JSON Response Builders ---- */

static void write_id_prefix(const char *id)
{
	fputc('{', stdout);
	if (id && id[0] != '\0') {
		fputs("\"id\":", stdout);
		hal_json_escape_write(stdout, id);
		fputc(',', stdout);
	}
}

static void write_error_reply(const char *id, const char *err_code)
{
	write_id_prefix(id);
	fputs("\"ok\":false,\"error\":", stdout);
	hal_json_escape_write(stdout, err_code ? err_code : "INTERNAL_ERROR");
	fputs("}\n", stdout);
	fflush(stdout);
}

static void write_active_faults_json(void)
{
	bool first = true;
	fputc('[', stdout);
	if (hal_ble_get_fault_drop_frame()) {
		fputs("\"ble_drop_frame\"", stdout);
		first = false;
	}
	if (hal_panel_pin_is_locked() || strcmp(s_fault_mode, "pin_lock_trigger") == 0) {
		if (!first) fputc(',', stdout);
		fputs("\"pin_wrong_10x\"", stdout);
		first = false;
	}
	if (hal_its_get_fault_power_loss_wipe()) {
		if (!first) fputc(',', stdout);
		fputs("\"power_loss_during_wipe\"", stdout);
		first = false;
	}
	if (hal_its_get_fault_refuse_erase()) {
		if (!first) fputc(',', stdout);
		fputs("\"storage_refuse_erase\"", stdout);
		first = false;
	}
	if (hal_clock_get_skew() != 0) {
		if (!first) fputc(',', stdout);
		fputs("\"clock_skew\"", stdout);
	}
	fputc(']', stdout);
}

static void write_flash_entries_json(void)
{
	hal_its_entry_info_t items[64];
	size_t n = hal_its_inspect(items, 64);
	fputc('[', stdout);
	for (size_t i = 0; i < n; ++i) {
		char sha_hex[65], preview_hex[161];
		hal_hex_encode(items[i].sha256, 32, sha_hex);
		if (i > 0) fputc(',', stdout);
		fprintf(stdout, "{\"uid\":\"0x%04llx\",\"size\":%zu,\"secret\":%s,\"sha256\":\"%s\"",
			(unsigned long long)items[i].uid, items[i].size,
			items[i].is_secret ? "true" : "false", sha_hex);
		if (!items[i].is_secret) {
			hal_hex_encode(items[i].preview, items[i].preview_len, preview_hex);
			fprintf(stdout, ",\"hex\":\"%s\"", preview_hex);
		} else {
			fputs(",\"hex\":null", stdout);
		}
		fputc('}', stdout);
	}
	fputc(']', stdout);
}

static void write_adv_json_obj(void)
{
	hal_ble_adv_snapshot_t adv;
	hal_ble_get_adv(&adv);
	char maker_hex[7], raw_hex[11];
	hal_hex_encode(adv.maker_payload, 3, maker_hex);
	hal_hex_encode(adv.maker_data, NU54_ADV_OWNER_STATE_SIZE, raw_hex);
	fprintf(stdout,
		"{\"name\":\"%s\",\"makerHex\":\"%s\",\"manufacturerDataHex\":\"%s\","
		"\"windowOpen\":%s,\"windowRemainingSec\":%u,\"set\":%d,\"advertising\":%s,\"disabled\":%s}",
		adv.adv_name, maker_hex, raw_hex, adv.window_open ? "true" : "false",
		(unsigned)adv.window_remaining_sec, (int)adv.active_set,
		adv.advertising ? "true" : "false", adv.disabled ? "true" : "false");
}

static void write_state_reply(const char *id)
{
	uint8_t frame24[NU54_HW_TELEMETRY_SIZE];
	char frame_hex[NU54_HW_TELEMETRY_SIZE * 2 + 1];
	(void)hal_panel_encode_telemetry(frame24);
	hal_hex_encode(frame24, sizeof(frame24), frame_hex);

	uint8_t id_pub[32] = {0};
	char id_pub_hex[65], op_pub_hex[65], hw_uid_hex[33];
	(void)hal_crypto_identity_pubkey(id_pub);
	hal_hex_encode(id_pub, 32, id_pub_hex);
	hal_hex_encode(s_mode_state.hw_uid, 16, hw_uid_hex);
	if (s_has_operator_pub) hal_hex_encode(s_operator_pub, 32, op_pub_hex);

	bool wipe_pending = hal_its_exists(HAL_UID_WIPE_JOURNAL);
	bool has_wallet = has_wallet_seed();

	/* Encode 0x7f 75B status if not blocked by pending wipe */
	uint8_t status_buf[NU54_SPEND_STATUS_V2_SIZE];
	char status_hex[NU54_SPEND_STATUS_V2_SIZE * 2 + 1];
	bool has_status = false;
	if (!wipe_pending && !s_boot_failed_closed) {
		nu54_hw_v2_status st;
		memset(&st, 0, sizeof(st));
		(void)get_primary_evm_account(st.primary_account);
		st.evm_return_set = get_evm_return_addr(st.evm_return_address);
		uint8_t btc_s[NU54_BTC_RETURN_SCRIPT_MAX];
		uint8_t btc_l = 0;
		(void)get_btc_return_script(btc_s, &btc_l);
		st.per_payment = s_per_payment_cap;
		st.daily = s_daily_cap;
		st.pin_wait = hal_panel_pin_wait_value();
		st.order_open = s_order_open;
		st.left_today = get_daily_left();
		st.capabilities = (uint8_t)(NU54_SPEND_CAP_V2_BASE | (btc_l > 0 ? NU54_SPEND_CAP_BTC_RETURN_SET : 0u));
		st.device_mode = s_mode_state.device_mode;
		st.pin_fail_count = hal_panel_pin_fail_count();
		st.btc_return_script_len = btc_l;
		size_t slen = 0;
		if (nu54_hw_v2_status_encode(&st, true, status_buf, sizeof(status_buf), &slen) == 0 &&
		    slen == NU54_SPEND_STATUS_V2_SIZE) {
			hal_hex_encode(status_buf, slen, status_hex);
			has_status = true;
		}
	}

	write_id_prefix(id);
	fprintf(stdout, "\"ok\":true,\"deviceMode\":%u,\"hwUidHex\":\"%s\",\"frameHex\":\"%s\",",
		(unsigned)s_mode_state.device_mode, hw_uid_hex, frame_hex);
	if (has_status) fprintf(stdout, "\"statusHex\":\"%s\",", status_hex);
	else fputs("\"statusHex\":null,", stdout);

	fprintf(stdout, "\"faultMode\":\"%s\",\"activeFaults\":", s_fault_mode);
	write_active_faults_json();
	fprintf(stdout, ",\"identityPubHex\":\"%s\",", id_pub_hex);
	if (s_has_operator_pub) fprintf(stdout, "\"operatorPubHex\":\"%s\",", op_pub_hex);
	else fputs("\"operatorPubHex\":null,", stdout);

	/* Active HD accounts */
	fputs("\"accounts\":[", stdout);
	if (has_wallet) {
		nu54_spend_accounts accs;
		if (get_spend_accounts(&accs) == 0) {
			bool first = true;
			for (uint8_t c = 1; c <= NU54_SPEND_CHAINS; ++c) {
				for (uint32_t idx = 0; idx < accs.counts[c - 1]; ++idx) {
					uint8_t pub33[33], h20[20];
					if (device_spending_hd_derive_account(c, idx, pub33, h20) != 0) continue;
					char phex[67], hhex[41];
					hal_hex_encode(pub33, 33, phex);
					hal_hex_encode(h20, 20, hhex);
					if (!first) fputc(',', stdout);
					first = false;
					fprintf(stdout,
						"{\"chainCode\":%u,\"index\":%u,\"publicKeyHex\":\"%s\",\"hashHex\":\"%s\"}",
						(unsigned)c, (unsigned)idx, phex, hhex);
				}
			}
		}
	}
	fputs("],", stdout);

	/* Multichain preview (Solana Ed25519 pubkey + XRPL HASH160) */
	fputs("\"multichain\":{", stdout);
	uint8_t sol_pub[32], xrpl_h[20];
	if (has_wallet && derive_solana_pub32(sol_pub)) {
		char shex[65];
		hal_hex_encode(sol_pub, 32, shex);
		fprintf(stdout, "\"solanaPubHex\":\"%s\",", shex);
	} else {
		fputs("\"solanaPubHex\":null,", stdout);
	}
	if (has_wallet && derive_xrpl_hash20(xrpl_h)) {
		char xhex[41];
		hal_hex_encode(xrpl_h, 20, xhex);
		fprintf(stdout, "\"xrplHashHex\":\"%s\"", xhex);
	} else {
		fputs("\"xrplHashHex\":null", stdout);
	}
	fputs("},", stdout);

	/* Return addresses */
	uint8_t evm_ret[20], btc_ret[NU54_BTC_RETURN_SCRIPT_MAX];
	uint8_t btc_len = 0;
	fputs("\"returnAddresses\":{", stdout);
	if (get_evm_return_addr(evm_ret)) {
		char ehex[41];
		hal_hex_encode(evm_ret, 20, ehex);
		fprintf(stdout, "\"evm\":\"0x%s\",", ehex);
	} else {
		fputs("\"evm\":null,", stdout);
	}
	if (get_btc_return_script(btc_ret, &btc_len)) {
		char bhex[NU54_BTC_RETURN_SCRIPT_MAX * 2 + 1];
		hal_hex_encode(btc_ret, btc_len, bhex);
		fprintf(stdout, "\"btcHex\":\"%s\"", bhex);
	} else {
		fputs("\"btcHex\":null", stdout);
	}
	fputs("},\"adv\":", stdout);
	write_adv_json_obj();
	fputs(",\"flash\":", stdout);
	write_flash_entries_json();
	fprintf(stdout,
		",\"wipeJournalPending\":%s,\"bootFailedClosed\":%s,\"hasWallet\":%s,"
		"\"masterFingerprint\":%u,\"rentalGen\":\"%llu\",\"clockSkewSec\":%lld,"
		"\"engine\":{\"kind\":\"c-hal\",\"firmwareCoreModules\":53,\"flashPath\":",
		wipe_pending ? "true" : "false", s_boot_failed_closed ? "true" : "false",
		has_wallet ? "true" : "false", (unsigned)compute_master_fingerprint(),
		(unsigned long long)s_mode_state.rental_gen, (long long)hal_clock_get_skew());
	hal_json_escape_write(stdout, hal_its_path());
	fputs("}}\n", stdout);
	fflush(stdout);
}

/* ---- Main NDJSON Command Dispatcher ---- */

static void dispatch_line(const char *line)
{
	char cmd[64] = {0};
	char id[64] = {0};
	(void)hal_json_get_string(line, "id", id, sizeof(id));
	if (!hal_json_get_string(line, "cmd", cmd, sizeof(cmd))) {
		if (!hal_json_get_string(line, "type", cmd, sizeof(cmd))) {
			write_error_reply(id, "MISSING_CMD");
			return;
		}
	}

	if (strcmp(cmd, "init") == 0) {
		char str[512];
		int64_t iv = 0;
		if (hal_json_get_int64(line, "nowSec", &iv) && iv > 0) {
			hal_clock_init((uint64_t)iv, 0);
		} else if (hal_json_get_int64(line, "nowMs", &iv) && iv > 0) {
			hal_clock_init((uint64_t)(iv / 1000), 0);
		}
		if (hal_json_get_string(line, "hwUidHex", str, sizeof(str))) {
			size_t n = 0;
			if (hal_hex_decode(str, s_init_hw_uid, 16, &n) == 0 && n == 16u) {
				s_has_init_hw_uid = true;
			}
		}
		if (hal_json_get_string(line, "operatorPubHex", str, sizeof(str))) {
			size_t n = 0;
			if (hal_hex_decode(str, s_operator_pub, 32, &n) == 0 && n == 32u) {
				s_has_operator_pub = true;
			}
		}
		if (hal_json_get_string(line, "returnVaultHex", str, sizeof(str))) {
			size_t n = 0;
			if (hal_hex_decode(str, s_return_vault, 20, &n) == 0 && n == 20u) {
				s_has_return_vault = true;
			}
		}
		if (hal_json_get_string(line, "entropyHex", str, sizeof(str)) ||
		    hal_json_get_string(line, "seedHex", str, sizeof(str))) {
			uint8_t ent[32];
			size_t n = 0;
			if (hal_hex_decode(str, ent, 32, &n) == 0 && n == 32u) {
				hal_crypto_set_next_bip39_entropy(ent);
				secure_zero(ent, sizeof(ent));
			}
		}
		if (hal_json_get_string(line, "identitySeedHex", str, sizeof(str))) {
			size_t n = 0;
			if (hal_hex_decode(str, s_init_identity_seed, 32, &n) == 0 && n == 32u) {
				s_has_init_identity_seed = true;
			}
		}
		if (hal_json_get_string(line, "defaultPin", str, sizeof(str)) && strlen(str) >= 4 && strlen(str) <= 8) {
			strncpy(s_queued_pin, str, sizeof(s_queued_pin) - 1);
			s_queued_pin[sizeof(s_queued_pin) - 1] = '\0';
		}
		if (hal_json_get_string(line, "flashPath", str, sizeof(str))) {
			(void)hal_its_open(str);
		}
		(void)boot_sequence(false);
		uint8_t id_pub[32] = {0};
		char id_hex[65], hw_hex[33];
		(void)hal_crypto_identity_pubkey(id_pub);
		hal_hex_encode(id_pub, 32, id_hex);
		hal_hex_encode(s_mode_state.hw_uid, 16, hw_hex);
		write_id_prefix(id);
		fprintf(stdout,
			"\"ok\":true,\"type\":\"ready\",\"bootFailedClosed\":%s,\"recoveredPendingWipe\":%s,"
			"\"deviceMode\":%u,\"hwUidHex\":\"%s\",\"identityPubHex\":\"%s\"}\n",
			s_boot_failed_closed ? "true" : "false", s_recovered_pending_wipe ? "true" : "false",
			(unsigned)s_mode_state.device_mode, hw_hex, id_hex);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "health") == 0) {
		char hw_hex[33];
		hal_hex_encode(s_mode_state.hw_uid, 16, hw_hex);
		write_id_prefix(id);
		fprintf(stdout,
			"\"ok\":true,\"version\":\"3.1\",\"engine\":\"c-hal\",\"firmwareCoreModules\":53,"
			"\"deviceMode\":%u,\"hwUid\":\"%s\",\"bootFailedClosed\":%s,\"wipeJournalPending\":%s}\n",
			(unsigned)s_mode_state.device_mode, hw_hex,
			s_boot_failed_closed ? "true" : "false",
			hal_its_exists(HAL_UID_WIPE_JOURNAL) ? "true" : "false");
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "state") == 0) {
		write_state_reply(id);
		return;
	}

	if (strcmp(cmd, "adv_state") == 0) {
		write_id_prefix(id);
		fputs("\"ok\":true,\"adv\":", stdout);
		write_adv_json_obj();
		fputs("}\n", stdout);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "flash_inspect") == 0) {
		write_id_prefix(id);
		fputs("\"ok\":true,\"flash\":", stdout);
		write_flash_entries_json();
		fputs("}\n", stdout);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "subscribe_telemetry") == 0) {
		bool enabled = true;
		(void)hal_json_get_bool(line, "enabled", &enabled);
		hal_panel_set_telemetry_subscribed(enabled);
		uint8_t frame24[NU54_HW_TELEMETRY_SIZE];
		char frame_hex[NU54_HW_TELEMETRY_SIZE * 2 + 1];
		(void)hal_panel_encode_telemetry(frame24);
		hal_hex_encode(frame24, sizeof(frame24), frame_hex);
		write_id_prefix(id);
		fprintf(stdout, "\"ok\":true,\"subscribed\":%s,\"frameHex\":\"%s\"}\n",
			enabled ? "true" : "false", frame_hex);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "tick") == 0) {
		int64_t delta = 25;
		(void)hal_json_get_int64(line, "deltaMs", &delta);
		if (delta < 0) delta = 0;
		if (delta > 3600000) delta = 3600000;
		hal_clock_advance_ms((uint64_t)delta);
		hal_ble_tick();
		hal_panel_pin_entry_poll();
		uint8_t frame24[NU54_HW_TELEMETRY_SIZE];
		char frame_hex[NU54_HW_TELEMETRY_SIZE * 2 + 1];
		(void)hal_panel_encode_telemetry(frame24);
		hal_hex_encode(frame24, sizeof(frame24), frame_hex);
		write_id_prefix(id);
		fprintf(stdout, "\"ok\":true,\"uptimeMs\":\"%llu\",\"nowSec\":%llu,\"frameHex\":\"%s\"}\n",
			(unsigned long long)hal_clock_uptime_ms(), (unsigned long long)hal_clock_now_sec(),
			frame_hex);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "set_order_open") == 0) {
		bool open = false;
		(void)hal_json_get_bool(line, "open", &open);
		s_order_open = open;
		write_id_prefix(id);
		fprintf(stdout, "\"ok\":true,\"orderOpen\":%s}\n", s_order_open ? "true" : "false");
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "opcode") == 0) {
		static char hex_in[16384];
		static uint8_t req_buf[4096];
		static uint8_t rep_buf[4096];
		if (!hal_json_get_string(line, "hex", hex_in, sizeof(hex_in))) {
			write_error_reply(id, "HEX_REQUIRED");
			return;
		}
		size_t req_len = 0;
		if (hal_hex_decode(hex_in, req_buf, sizeof(req_buf), &req_len) != 0 || req_len == 0) {
			write_error_reply(id, "INVALID_HEX");
			return;
		}
		size_t rep_len = 0;
		const char *err = NULL;
		if (handle_opcode(req_buf, req_len, rep_buf, sizeof(rep_buf), &rep_len, &err) != 0) {
			write_error_reply(id, err);
			return;
		}
		static char hex_out[8194];
		hal_hex_encode(rep_buf, rep_len, hex_out);
		write_id_prefix(id);
		fprintf(stdout, "\"ok\":true,\"opcode\":%u,\"replyHex\":\"%s\"}\n",
			rep_len > 0 ? (unsigned)rep_buf[0] : 0u, hex_out);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "button") == 0) {
		int64_t btn = 0;
		int64_t hold_ms = -1;
		char action[32] = {0};
		if (!hal_json_get_int64(line, "button", &btn) || btn < 1 || btn > 4) {
			write_error_reply(id, "INVALID_BUTTON");
			return;
		}
		if (!hal_json_get_string(line, "action", action, sizeof(action))) {
			write_error_reply(id, "INVALID_ACTION");
			return;
		}
		bool has_hold = hal_json_get_int64(line, "holdMs", &hold_ms);
		if (!has_hold) {
			hold_ms = strcmp(action, "chord") == 0 ? (int64_t)(hal_panel_get_reset_chord_ms() + 100u) : 150;
		}
		if (hold_ms < 0 || hold_ms > 60000) {
			write_error_reply(id, "INVALID_HOLD_MS");
			return;
		}

		hal_gesture_t gesture = HAL_GESTURE_NONE;
		if (strcmp(action, "chord") == 0) {
			int a = (btn == 1) ? 1 : 2;
			int b = (btn == 1) ? 2 : 3;
			if (hal_json_get_int_pair(line, "buttons", &a, &b)) {
				if (a < 1 || a > 4 || b < 1 || b > 4 || a == b) {
					write_error_reply(id, "INVALID_CHORD_BUTTONS");
					return;
				}
			}
			gesture = hal_panel_press_chord((uint8_t)a, (uint8_t)b, (uint32_t)hold_ms);
			if (gesture == HAL_GESTURE_CHORD_RESET) {
				hal_panel_set_led_pattern(NU54_LED_PAT_RESET_ARMED, 19);
			}
		} else if (strcmp(action, "release") == 0) {
			gesture = HAL_GESTURE_RELEASE;
			hal_panel_release_all();
		} else if (strcmp(action, "press") == 0 || strcmp(action, "tap") == 0) {
			gesture = hal_panel_press_button((uint8_t)btn, (uint32_t)hold_ms);
			bool consumed_by_pin = hal_panel_pin_entry_handle_button((uint8_t)btn, gesture);
			if (!consumed_by_pin) {
				if (btn == 1) s_next_physical_approve = true;
				else if (btn == 2) s_next_physical_approve = false;
			}
			/* Hardware button effects matching main.c:207-218 */
			if (btn == 4 && gesture == HAL_GESTURE_LONG && !s_boot_failed_closed) {
				hal_panel_set_led_pattern(NU54_LED_PAT_MODE, 1);
				hal_ble_open_sw4_window(120u);
			} else if (btn == 3 && gesture == HAL_GESTURE_LONG && !s_boot_failed_closed) {
				hal_panel_set_led_pattern(NU54_LED_PAT_PAIRING, 2);
				hal_ble_open_pairing_window(120u);
			}
		} else {
			write_error_reply(id, "INVALID_ACTION");
			return;
		}

		uint8_t frame24[NU54_HW_TELEMETRY_SIZE];
		char frame_hex[NU54_HW_TELEMETRY_SIZE * 2 + 1];
		(void)hal_panel_encode_telemetry(frame24);
		hal_hex_encode(frame24, sizeof(frame24), frame_hex);
		write_id_prefix(id);
		fprintf(stdout,
			"\"ok\":true,\"button\":%lld,\"action\":\"%s\",\"gesture\":\"%s\",\"frameHex\":\"%s\",\"adv\":",
			(long long)btn, action, hal_gesture_name(gesture), frame_hex);
		write_adv_json_obj();
		fputs("}\n", stdout);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "pin") == 0) {
		char pin[32] = {0};
		if (!hal_json_get_string(line, "pin", pin, sizeof(pin))) {
			write_error_reply(id, "INVALID_PIN_FORMAT");
			return;
		}
		size_t plen = strlen(pin);
		if (plen < 4 || plen > 8) {
			write_error_reply(id, "INVALID_PIN_FORMAT");
			return;
		}
		for (size_t i = 0; i < plen; ++i) {
			if (pin[i] < '0' || pin[i] > '9') {
				write_error_reply(id, "INVALID_PIN_FORMAT");
				return;
			}
		}
		strncpy(s_queued_pin, pin, sizeof(s_queued_pin) - 1);
		s_queued_pin[sizeof(s_queued_pin) - 1] = '\0';

		const char *result_str = "queued";
		if (!(s_mode_state.device_mode == NU54_DEVICE_MODE_FACTORY && !has_wallet_seed())) {
			char pin4[5];
			memcpy(pin4, pin, 4);
			pin4[4] = '\0';
			(void)hal_panel_simulate_pin_entry(pin4);
			uint8_t evm_ret[20];
			hal_pin_verify_result_t vr = hal_panel_pin_verify(pin4, get_evm_return_addr(evm_ret));
			secure_zero(pin4, sizeof(pin4));
			switch (vr) {
			case HAL_PIN_RES_OK: result_str = "ok"; break;
			case HAL_PIN_RES_WAIT: result_str = "wait"; break;
			case HAL_PIN_RES_LOCKED: result_str = "locked"; break;
			case HAL_PIN_RES_WRONG:
			default: result_str = "wrong"; break;
			}
		}
		emit_pin_prompt_event(strcmp(result_str, "ok") != 0 && strcmp(result_str, "queued") != 0);

		uint8_t frame24[NU54_HW_TELEMETRY_SIZE];
		char frame_hex[NU54_HW_TELEMETRY_SIZE * 2 + 1];
		(void)hal_panel_encode_telemetry(frame24);
		hal_hex_encode(frame24, sizeof(frame24), frame_hex);
		write_id_prefix(id);
		fprintf(stdout,
			"\"ok\":true,\"result\":\"%s\",\"pinFailCount\":%u,\"pinWait\":%u,"
			"\"pinLockedState\":%u,\"frameHex\":\"%s\"}\n",
			result_str, (unsigned)hal_panel_pin_fail_count(),
			(unsigned)hal_panel_pin_wait_value(), (unsigned)hal_panel_pin_locked_state(), frame_hex);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "pin_entry_start") == 0) {
		bool virgin = false;
		(void)hal_json_get_bool(line, "virgin", &virgin);
		bool two_pass = virgin;
		(void)hal_json_get_bool(line, "twoPass", &two_pass);
		hal_panel_pin_entry_start(virgin, two_pass);
		uint8_t frame24[NU54_HW_TELEMETRY_SIZE];
		char frame_hex[NU54_HW_TELEMETRY_SIZE * 2 + 1];
		(void)hal_panel_encode_telemetry(frame24);
		hal_hex_encode(frame24, sizeof(frame24), frame_hex);
		write_id_prefix(id);
		fprintf(stdout, "\"ok\":true,\"active\":%s,\"entry\":1,\"kept\":0,\"frameHex\":\"%s\"}\n",
			hal_panel_pin_entry_active() ? "true" : "false", frame_hex);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "pin_entry_cancel") == 0) {
		hal_panel_pin_entry_cancel();
		uint8_t frame24[NU54_HW_TELEMETRY_SIZE];
		char frame_hex[NU54_HW_TELEMETRY_SIZE * 2 + 1];
		(void)hal_panel_encode_telemetry(frame24);
		hal_hex_encode(frame24, sizeof(frame24), frame_hex);
		write_id_prefix(id);
		fprintf(stdout, "\"ok\":true,\"active\":%s,\"frameHex\":\"%s\"}\n",
			hal_panel_pin_entry_active() ? "true" : "false", frame_hex);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "fault") == 0) {
		char fault[64] = {0};
		if (!hal_json_get_string(line, "fault", fault, sizeof(fault))) {
			write_error_reply(id, "INVALID_FAULT");
			return;
		}
		bool has_recovered = false;
		bool recovered = false;

		if (strcmp(fault, "none") == 0) {
			hal_ble_set_fault_drop_frame(false);
			hal_its_set_fault_power_loss_wipe(false, 0);
			hal_its_set_fault_refuse_erase(false);
			hal_clock_set_skew(0);
			strcpy(s_fault_mode, "none");
		} else if (strcmp(fault, "power_loss_during_wipe") == 0) {
			int64_t cut = 0;
			(void)hal_json_get_int64(line, "writeCutAfter", &cut);
			hal_its_set_fault_power_loss_wipe(true, (int)cut);
			strcpy(s_fault_mode, "power_loss_during_wipe");
		} else if (strcmp(fault, "storage_refuse_erase") == 0) {
			hal_its_set_fault_refuse_erase(true);
			strcpy(s_fault_mode, "storage_refuse_erase");
		} else if (strcmp(fault, "pin_lock_trigger") == 0) {
			uint8_t evm_ret[20];
			hal_panel_pin_force_10x_lock(get_evm_return_addr(evm_ret));
			strcpy(s_fault_mode, "pin_lock_trigger");
			emit_pin_prompt_event(true);
		} else if (strcmp(fault, "ble_drop_frame") == 0) {
			hal_ble_set_fault_drop_frame(true);
			strcpy(s_fault_mode, "ble_drop_frame");
		} else if (strcmp(fault, "clock_skew") == 0) {
			int64_t skew = 600;
			(void)hal_json_get_int64(line, "clockSkewSec", &skew);
			hal_clock_set_skew(skew);
			strcpy(s_fault_mode, "clock_skew");
		} else if (strcmp(fault, "reboot") == 0) {
			int brc = boot_sequence(true);
			if (brc != 0) {
				write_id_prefix(id);
				fprintf(stdout,
					"\"ok\":false,\"httpStatus\":409,\"error\":\"FAULT_STORAGE_REFUSE_ERASE\","
					"\"wipeJournalPending\":%s,\"bootFailedClosed\":true}\n",
					hal_its_exists(HAL_UID_WIPE_JOURNAL) ? "true" : "false");
				fflush(stdout);
				return;
			}
			has_recovered = true;
			recovered = s_recovered_pending_wipe;
		} else {
			write_error_reply(id, "INVALID_FAULT");
			return;
		}

		uint8_t frame24[NU54_HW_TELEMETRY_SIZE];
		char frame_hex[NU54_HW_TELEMETRY_SIZE * 2 + 1];
		(void)hal_panel_encode_telemetry(frame24);
		hal_hex_encode(frame24, sizeof(frame24), frame_hex);
		write_id_prefix(id);
		fprintf(stdout, "\"ok\":true,\"faultMode\":\"%s\",\"activeFaults\":", s_fault_mode);
		write_active_faults_json();
		fprintf(stdout, ",\"deviceMode\":%u,\"wipeJournalPending\":%s,\"bootFailedClosed\":%s",
			(unsigned)s_mode_state.device_mode,
			hal_its_exists(HAL_UID_WIPE_JOURNAL) ? "true" : "false",
			s_boot_failed_closed ? "true" : "false");
		if (has_recovered) {
			fprintf(stdout, ",\"recoveredPendingWipe\":%s", recovered ? "true" : "false");
		}
		fprintf(stdout, ",\"frameHex\":\"%s\"}\n", frame_hex);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "reboot") == 0) {
		int brc = boot_sequence(true);
		uint8_t frame24[NU54_HW_TELEMETRY_SIZE];
		char frame_hex[NU54_HW_TELEMETRY_SIZE * 2 + 1];
		(void)hal_panel_encode_telemetry(frame24);
		hal_hex_encode(frame24, sizeof(frame24), frame_hex);
		if (brc != 0) {
			write_id_prefix(id);
			fprintf(stdout,
				"\"ok\":false,\"httpStatus\":409,\"error\":\"FAULT_STORAGE_REFUSE_ERASE\","
				"\"wipeJournalPending\":%s,\"bootFailedClosed\":true,\"frameHex\":\"%s\"}\n",
				hal_its_exists(HAL_UID_WIPE_JOURNAL) ? "true" : "false", frame_hex);
			fflush(stdout);
			return;
		}
		write_id_prefix(id);
		fprintf(stdout,
			"\"ok\":true,\"recoveredPendingWipe\":%s,\"bootFailedClosed\":false,"
			"\"deviceMode\":%u,\"wipeJournalPending\":%s,\"frameHex\":\"%s\"}\n",
			s_recovered_pending_wipe ? "true" : "false",
			(unsigned)s_mode_state.device_mode,
			hal_its_exists(HAL_UID_WIPE_JOURNAL) ? "true" : "false", frame_hex);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "v1_nus") == 0 || strcmp(cmd, "v1_rx") == 0) {
		if (s_boot_failed_closed || hal_ble_is_disabled()) {
			write_error_reply(id, "BLE_DISABLED_FAIL_CLOSED");
			return;
		}
		if (!s_v1_initialized) init_v1_session();

		int64_t link_id = 0, mtu = 185;
		bool bonded = true, listening = true;
		char action[32] = "rx";
		(void)hal_json_get_int64(line, "linkId", &link_id);
		(void)hal_json_get_int64(line, "mtu", &mtu);
		(void)hal_json_get_bool(line, "bonded", &bonded);
		(void)hal_json_get_bool(line, "listening", &listening);
		(void)hal_json_get_string(line, "action", action, sizeof(action));
		if (link_id < 0 || link_id >= NU54_LINK_MAX) {
			write_error_reply(id, "INVALID_LINK_ID");
			return;
		}

		if (strcmp(action, "connect") == 0) {
			(void)hal_ble_link_connect((int)link_id, bonded, listening, (uint16_t)mtu);
			write_id_prefix(id);
			fprintf(stdout, "\"ok\":true,\"action\":\"connect\",\"linkId\":%lld,\"tx\":[]}\n",
				(long long)link_id);
			fflush(stdout);
			return;
		}
		if (strcmp(action, "disconnect") == 0) {
			if (hal_ble_link_disconnect((int)link_id) == 1) {
				nu54_session_link_closed(&s_v1_dev);
			}
			write_id_prefix(id);
			fprintf(stdout, "\"ok\":true,\"action\":\"disconnect\",\"linkId\":%lld,\"tx\":[]}\n",
				(long long)link_id);
			fflush(stdout);
			return;
		}

		/* Ensure link is connected & facts updated */
		if (!hal_ble_links()->link[link_id].connected) {
			(void)hal_ble_link_connect((int)link_id, bonded, listening, (uint16_t)mtu);
		} else {
			(void)hal_ble_link_set_facts((int)link_id, bonded, listening);
		}

		static char tx_json[16384];
		tx_json[0] = '\0';
		struct v1_emit_ctx ectx = {
			.role = "kiosk",
			.emit_events = true,
			.out_json = tx_json,
			.out_cap = sizeof(tx_json),
			.out_used = 0,
			.count = 0,
		};

		if (strcmp(action, "button") == 0) {
			bool approve = true;
			(void)hal_json_get_bool(line, "approve", &approve);
			nu54_out_t out;
			memset(&out, 0, sizeof(out));
			nu54_session_button(&s_v1_dev, approve ? 1 : 0, &out);
			int slink = nu54_links_session(hal_ble_links());
			emit_v1_session_out(slink >= 0 ? slink : (int)link_id, &out, &ectx);
			write_id_prefix(id);
			fprintf(stdout, "\"ok\":true,\"action\":\"button\",\"tx\":[%s]}\n", tx_json);
			fflush(stdout);
			return;
		}

		if (hal_ble_consume_drop_frame()) {
			write_error_reply(id, "BAD_FRAME");
			return;
		}

		static char hex_in[8192];
		static uint8_t body_buf[NU54_MAX_ENVELOPE_LEN];
		const uint8_t *body_ptr = NULL;
		size_t body_len = 0;
		bool complete = false;

		if (hal_json_get_string(line, "fragmentHex", hex_in, sizeof(hex_in))) {
			size_t flen = 0;
			if (hal_hex_decode(hex_in, body_buf, sizeof(body_buf), &flen) != 0) {
				write_error_reply(id, "INVALID_HEX");
				return;
			}
			nu54_reassembler_t *r = hal_ble_link_reassembler((int)link_id);
			nu54_frame_result_t fr = nu54_reassembler_feed(r, body_buf, flen);
			if (fr == NU54_FRAME_BAD) {
				write_error_reply(id, "BAD_FRAME");
				return;
			}
			if (fr == NU54_FRAME_DONE) {
				body_ptr = nu54_reassembler_body(r, &body_len);
				const uint8_t *got_dig = nu54_reassembler_digest(r);
				uint8_t calc_dig[32];
				if (!body_ptr || hal_crypto_sha256(body_ptr, body_len, calc_dig) != 0 ||
				    memcmp(got_dig, calc_dig, 8) != 0) {
					nu54_reassembler_reset(r);
					write_error_reply(id, "BAD_FRAME_DIGEST");
					return;
				}
				complete = true;
			}
		} else if (hal_json_get_string(line, "cborHex", hex_in, sizeof(hex_in))) {
			if (hal_hex_decode(hex_in, body_buf, NU54_MAX_BODY_LEN, &body_len) != 0 || body_len == 0) {
				write_error_reply(id, "INVALID_HEX");
				return;
			}
			body_ptr = body_buf;
			complete = true;
		} else {
			write_error_reply(id, "FRAGMENT_OR_CBOR_REQUIRED");
			return;
		}

		char reply_cbor_hex[NU54_OUT_MAX * 2 + 1] = "";
		if (complete && body_ptr) {
			int was_open = s_v1_dev.session_open;
			nu54_link_t call = nu54_links_call(hal_ble_links(), (int)link_id, was_open);
			nu54_out_t out;
			memset(&out, 0, sizeof(out));
			nu54_session_handle(&s_v1_dev, &call, body_ptr, body_len, hal_clock_now_sec(), &out);
			nu54_links_after(hal_ble_links(), (int)link_id, (!was_open && s_v1_dev.session_open) ? 1 : 0);
			emit_v1_session_out((int)link_id, &out, &ectx);
			if (out.kiosk_count > 0 && out.kiosk_len[0] <= NU54_OUT_MAX) {
				hal_hex_encode(out.kiosk[0], out.kiosk_len[0], reply_cbor_hex);
			}
		}

		write_id_prefix(id);
		fprintf(stdout,
			"\"ok\":true,\"complete\":%s,\"sessionOpen\":%s,\"deviceState\":%d,"
			"\"replyCborHex\":\"%s\",\"tx\":[%s]}\n",
			complete ? "true" : "false", s_v1_dev.session_open ? "true" : "false",
			(int)s_v1_dev.state, reply_cbor_hex, tx_json);
		fflush(stdout);
		return;
	}

	if (strcmp(cmd, "shutdown") == 0 || strcmp(cmd, "quit") == 0) {
		write_id_prefix(id);
		fputs("\"ok\":true,\"bye\":true}\n", stdout);
		fflush(stdout);
		s_stop_requested = 1;
		return;
	}

	write_error_reply(id, "UNKNOWN_CMD");
}

int main(int argc, char **argv)
{
	signal(SIGINT, handle_signal);
	signal(SIGTERM, handle_signal);
	signal(SIGPIPE, SIG_IGN);

	memcpy(s_enrolled_token, DEFAULT_ENROLLED_TOKEN, 20);
	const char *env_fw_ver = getenv("NU54_SIM_FW_VERSION");
	if (env_fw_ver && env_fw_ver[0] != '\0') {
		uint32_t parsed_fw = hal_env_parse_u32(env_fw_ver, 0u, 1u, UINT32_MAX);
		if (parsed_fw > 0u) {
			s_fw_version = parsed_fw;
			s_fw_version_overridden = true;
		}
	}
	s_btc_max_fee_sats = hal_env_parse_u64(getenv("NU54_SIM_BTC_MAX_FEE_SATS"), SIM_BTC_MAX_FEE_SATS, 1u, UINT64_MAX);
	const char *env_chord_ms = getenv("NU54_SIM_RESET_CHORD_MS");
	if (env_chord_ms && env_chord_ms[0] != '\0') {
		hal_panel_set_reset_chord_ms(
			hal_env_parse_u32(env_chord_ms, HAL_DEFAULT_RESET_CHORD_MS, NU54_BUTTON_LONG_MS, 60000u));
	}
	const char *flash_path = NULL;
	uint64_t init_now_sec = 0;

	if (hal_crypto_init() != 0) {
		fprintf(stderr, "nu54_fw_sim: crypto init failed\n");
		return 1;
	}

	for (int i = 1; i < argc; ++i) {
		if (strcmp(argv[i], "--flash") == 0 && i + 1 < argc) {
			flash_path = argv[++i];
		} else if (strcmp(argv[i], "--hw-uid") == 0 && i + 1 < argc) {
			size_t n = 0;
			if (hal_hex_decode(argv[++i], s_init_hw_uid, 16, &n) == 0 && n == 16u) {
				s_has_init_hw_uid = true;
			}
		} else if (strcmp(argv[i], "--operator-pub") == 0 && i + 1 < argc) {
			size_t n = 0;
			if (hal_hex_decode(argv[++i], s_operator_pub, 32, &n) == 0 && n == 32u) {
				s_has_operator_pub = true;
			}
		} else if (strcmp(argv[i], "--return-vault") == 0 && i + 1 < argc) {
			size_t n = 0;
			if (hal_hex_decode(argv[++i], s_return_vault, 20, &n) == 0 && n == 20u) {
				s_has_return_vault = true;
			}
		} else if ((strcmp(argv[i], "--seed") == 0 || strcmp(argv[i], "--seed-hex") == 0) && i + 1 < argc) {
			uint8_t ent[32];
			size_t n = 0;
			if (hal_hex_decode(argv[++i], ent, 32, &n) == 0 && n == 32u) {
				hal_crypto_set_next_bip39_entropy(ent);
				secure_zero(ent, sizeof(ent));
			}
		} else if (strcmp(argv[i], "--identity-seed-hex") == 0 && i + 1 < argc) {
			size_t n = 0;
			if (hal_hex_decode(argv[++i], s_init_identity_seed, 32, &n) == 0 && n == 32u) {
				s_has_init_identity_seed = true;
			}
		} else if (strcmp(argv[i], "--default-pin") == 0 && i + 1 < argc) {
			strncpy(s_queued_pin, argv[++i], sizeof(s_queued_pin) - 1);
			s_queued_pin[sizeof(s_queued_pin) - 1] = '\0';
		} else if (strcmp(argv[i], "--now-sec") == 0 && i + 1 < argc) {
			init_now_sec = strtoull(argv[++i], NULL, 10);
		}
	}

	hal_clock_init(init_now_sec, 0);
	if (hal_its_open(flash_path) != 0) {
		fprintf(stderr, "nu54_fw_sim: failed to open flash store\n");
		hal_crypto_shutdown();
		return 1;
	}

	hal_panel_set_push_cb(emit_telemetry_event, NULL);
	hal_panel_set_pin_entry_cb(emit_pin_progress_event, NULL);
	hal_ble_set_adv_cb(emit_adv_event, NULL);

	s_events_enabled = false;
	(void)boot_sequence(false);
	s_events_enabled = true;

	/* Emit initial ready banner so bridge knows C-HAL booted and ran 0x5575 boot check. */
	uint8_t id_pub[32] = {0};
	char id_hex[65], hw_hex[33];
	(void)hal_crypto_identity_pubkey(id_pub);
	hal_hex_encode(id_pub, 32, id_hex);
	hal_hex_encode(s_mode_state.hw_uid, 16, hw_hex);
	fprintf(stdout,
		"{\"event\":\"ready\",\"type\":\"ready\",\"bootFailedClosed\":%s,\"recoveredPendingWipe\":%s,"
		"\"deviceMode\":%u,\"hwUidHex\":\"%s\",\"identityPubHex\":\"%s\",\"firmwareCoreModules\":53}\n",
		s_boot_failed_closed ? "true" : "false", s_recovered_pending_wipe ? "true" : "false",
		(unsigned)s_mode_state.device_mode, hw_hex, id_hex);
	fflush(stdout);

	static char line_buf[SIM_LINE_BUF_SIZE];
	while (!s_stop_requested) {
		int rr = hal_ipc_read_line(stdin, line_buf, sizeof(line_buf));
		if (rr == 0) break; /* EOF */
		if (rr < 0) {
			write_error_reply("", "LINE_TOO_LONG");
			continue;
		}
		if (line_buf[0] == '\0') continue;
		dispatch_line(line_buf);
	}

	secure_zero(s_queued_pin, sizeof(s_queued_pin));
	secure_zero(s_init_identity_seed, sizeof(s_init_identity_seed));
	secure_zero(s_reset_nonce, sizeof(s_reset_nonce));
	hal_its_close();
	hal_crypto_shutdown();
	return 0;
}
