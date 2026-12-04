/* Comprehensive C-HAL Firmware-Parity Unit Test Suite (`c_hal_unit`).
 * Compiled with -Wall -Wextra -Werror and executed by CTest.
 */
#include "hal_sim.h"
#include "device_spending_hd.h"
#include "nu54_bip39.h"
#include "nu54_btc.h"
#include "nu54_button.h"
#include "nu54_eip712.h"
#include "nu54_evm_tx.h"
#include "nu54_frame.h"
#include "nu54_hw_v2.h"
#include "nu54_keccak.h"
#include "nu54_pin_attempt.h"
#include "nu54_pin_entry.h"
#include "nu54_sig.h"
#include "nu54_spend_accounts.h"
#include "status_led.h"
#include <psa/internal_trusted_storage.h>

#include <openssl/evp.h>

#include <assert.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

static void assert_hex_eq(const uint8_t *got, size_t len, const char *expected_hex)
{
	char actual[256];
	assert(len * 2 < sizeof(actual));
	hal_hex_encode(got, len, actual);
	if (strcmp(actual, expected_hex) != 0) {
		fprintf(stderr, "HEX MISMATCH:\n  got: %s\n  exp: %s\n", actual, expected_hex);
		abort();
	}
}

/* ---- 1. Pure C RIPEMD-160 Known Answer Tests (zero OpenSSL legacy provider) ---- */
static void test_ripemd160_kat(void)
{
	struct {
		const char *msg;
		const char *expected;
	} vectors[] = {
		{"", "9c1185a5c5e9fc54612808977ee8f548b2258d31"},
		{"a", "0bdc9d2d256b3ee9daae347be6f4dc835a467ffe"},
		{"abc", "8eb208f7e05d987a9b044a8e98c6b087f15a0bfc"},
		{"message digest", "5d0689ef49d2fae572b881b123a85ffa21595f36"},
		{"abcdefghijklmnopqrstuvwxyz", "f71c27109c692c1b56bbdceb5b9d2865b3708dbc"},
		{"abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq",
		 "12a053384a9c0c88e405a06c27dcf49ada62eb2b"},
		{"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789",
		 "b0e20b6e3116640286ed3a87a5713079b21f5189"},
		{"12345678901234567890123456789012345678901234567890123456789012345678901234567890",
		 "9b752e45573d4b39f4dbd3323cab82bf63326bfb"},
	};
	for (size_t i = 0; i < sizeof(vectors) / sizeof(vectors[0]); ++i) {
		uint8_t digest[20];
		assert(device_ripemd160((const uint8_t *)vectors[i].msg, strlen(vectors[i].msg), digest) == 0);
		assert_hex_eq(digest, 20, vectors[i].expected);
	}
	puts("ok [1] pure C RIPEMD-160 KAT (8 vectors)");
}

/* ---- 2. Buttons (30ms debounce, 1000ms long, 5000ms chord) + 18 LED patterns + 0x8c telemetry ---- */
static unsigned s_tel_hits = 0;
static uint8_t s_last_frame[NU54_HW_TELEMETRY_SIZE];
static void tel_spy(const uint8_t frame24[NU54_HW_TELEMETRY_SIZE], const nu54_hw_v2_telemetry *snap, void *ctx)
{
	(void)snap;
	(void)ctx;
	memcpy(s_last_frame, frame24, NU54_HW_TELEMETRY_SIZE);
	++s_tel_hits;
}

static void test_buttons_leds_and_telemetry(void)
{
	hal_clock_init(1764720000u, 100u);
	assert(hal_its_open(NULL) == 0);
	hal_panel_init();
	hal_panel_set_push_cb(tel_spy, NULL);
	hal_panel_set_telemetry_subscribed(true);

	/* Sub-30ms bounce glitch ignored */
	assert(hal_panel_press_button(1, 15) == HAL_GESTURE_NONE);
	/* Short click & 1000ms long press */
	assert(hal_panel_press_button(1, 120) == HAL_GESTURE_CLICK);
	assert(hal_panel_press_button(4, 1000) == HAL_GESTURE_LONG);

	/* Exact firmware chord threshold: 4999ms = NONE, 5000ms = NU54_BTN_CHORD */
	nu54_chord_t chord = {0};
	assert(nu54_chord_tick(&chord, true, 1000u) == NU54_BTN_NONE);
	assert(nu54_chord_tick(&chord, true, 1000u + NU54_CHORD_MS - 1u) == NU54_BTN_NONE);
	assert(nu54_chord_tick(&chord, true, 1000u + NU54_CHORD_MS) == NU54_BTN_CHORD);

	/* Default simulator reset chord threshold (3000ms parity with @nu54/device-sim) */
	assert(hal_panel_get_reset_chord_ms() == HAL_DEFAULT_RESET_CHORD_MS);
	assert(hal_panel_press_chord(2, 3, 2999u) == HAL_GESTURE_NONE);
	assert(hal_panel_press_chord(2, 3, 3000u) == HAL_GESTURE_CHORD_RESET);

	/* Strict firmware chord parity mode (NU54_CHORD_MS = 5000ms): 3000ms & 4999ms = NONE, 5000ms = CHORD_RESET */
	hal_panel_set_reset_chord_ms(NU54_CHORD_MS);
	assert(hal_panel_get_reset_chord_ms() == NU54_CHORD_MS);
	assert(hal_panel_press_chord(2, 3, 3000u) == HAL_GESTURE_NONE);
	assert(hal_panel_press_chord(2, 3, NU54_CHORD_MS - 1u) == HAL_GESTURE_NONE);
	assert(hal_panel_press_chord(2, 3, NU54_CHORD_MS) == HAL_GESTURE_CHORD_RESET);

	/* Lower-bound clamp (>= NU54_BUTTON_LONG_MS = 1000ms) & restore default */
	hal_panel_set_reset_chord_ms(500u);
	assert(hal_panel_get_reset_chord_ms() == NU54_BUTTON_LONG_MS);
	assert(hal_panel_press_chord(2, 3, NU54_BUTTON_LONG_MS - 1u) == HAL_GESTURE_NONE);
	assert(hal_panel_press_chord(2, 3, NU54_BUTTON_LONG_MS) == HAL_GESTURE_CHORD_RESET);
	hal_panel_set_reset_chord_ms(HAL_DEFAULT_RESET_CHORD_MS);
	assert(hal_panel_get_reset_chord_ms() == HAL_DEFAULT_RESET_CHORD_MS);
	assert(hal_panel_press_chord(1, 2, NU54_BUTTON_LONG_MS - 1u) == HAL_GESTURE_NONE);
	assert(hal_panel_press_chord(1, 2, NU54_BUTTON_LONG_MS) == HAL_GESTURE_CHORD_MAINT);

	/* Runtime env override parser sanity (hex, decimal, bounds, invalid fallbacks) */
	assert(hal_env_parse_u32(NULL, 0x00020000u, 1u, UINT32_MAX) == 0x00020000u);
	assert(hal_env_parse_u32("", 0x00020000u, 1u, UINT32_MAX) == 0x00020000u);
	assert(hal_env_parse_u32("0", 0x00020000u, 1u, UINT32_MAX) == 0x00020000u);
	assert(hal_env_parse_u32("-1", 0x00020000u, 1u, UINT32_MAX) == 0x00020000u);
	assert(hal_env_parse_u32("0x00030100", 0x00020000u, 1u, UINT32_MAX) == 0x00030100u);
	assert(hal_env_parse_u32("5000", 3000u, NU54_BUTTON_LONG_MS, 60000u) == 5000u);
	assert(hal_env_parse_u32("999", 3000u, NU54_BUTTON_LONG_MS, 60000u) == 3000u);
	assert(hal_env_parse_u32("5000ms", 3000u, NU54_BUTTON_LONG_MS, 60000u) == 3000u);
	assert(hal_env_parse_u64("100000", 50000u, 1u, UINT64_MAX) == 100000u);
	assert(hal_env_parse_u64("0", 50000u, 1u, UINT64_MAX) == 50000u);
	assert(hal_env_parse_u64("-50", 50000u, 1u, UINT64_MAX) == 50000u);
	assert(hal_env_parse_u64("notanumber", 50000u, 1u, UINT64_MAX) == 50000u);

	/* Exercise ALL 18 canonical LED patterns through real app/src/status_led.c */
	for (uint8_t pat = NU54_LED_PAT_OFF; pat <= NU54_LED_PAT_MAX; ++pat) {
		hal_panel_set_led_pattern(pat, pat);
		uint8_t frame[NU54_HW_TELEMETRY_SIZE];
		nu54_hw_v2_telemetry dec;
		assert(hal_panel_encode_telemetry(frame) == 0);
		assert(nu54_hw_v2_telemetry_decode(frame, &dec) == 0);
		assert(dec.led_pattern_id == pat);
		if (pat == NU54_LED_PAT_OFF) assert(dec.led_active_mask == 0);
		else if (pat == NU54_LED_PAT_PIN_CHASE) assert(dec.led_active_mask != 0 && (dec.led_active_mask & (dec.led_active_mask - 1u)) == 0);
		else assert(dec.led_active_mask == NU54_LED_MASK_ALL);
	}

	/* Verify P_WAITING toggles on/off at 200ms via real k_work_delayable scheduler */
	hal_panel_set_led_pattern(NU54_LED_PAT_WAITING, 3);
	assert(hal_panel_led_mask() == NU54_LED_MASK_ALL);
	hal_clock_advance_ms(200);
	assert(hal_panel_led_mask() == 0);
	hal_clock_advance_ms(200);
	assert(hal_panel_led_mask() == NU54_LED_MASK_ALL);

	/* Verify P_PIN_CHASE rotates LED1 -> LED2 -> LED3 -> LED4 every 300ms */
	hal_panel_clear_leds();
	status_led_pin(STATUS_PIN_START);
	hal_clock_pump_works();
	hal_clock_advance_ms(805);
	for (uint8_t i = 0; i < 4; ++i) {
		assert(hal_panel_led_pattern() == NU54_LED_PAT_PIN_CHASE);
		assert(hal_panel_led_mask() == (uint8_t)(1u << i));
		hal_clock_advance_ms(301);
	}
	hal_panel_clear_leds();
	assert(s_tel_hits > 20u);
	hal_its_close();
	puts("ok [2] 4-SW debounce/long/5000ms chord + 18 status_led patterns + 24B 0x8c telemetry");
}

/* ---- 3. PIN 5x Backoff -> 10x Lockout (0x7fffffff -> 0x7ffffffe) & Flash Persistence ---- */
static void test_pin_backoff_and_lockout(void)
{
	char flash_path[128];
	snprintf(flash_path, sizeof(flash_path), "c_hal_unit_pin_%ld.bin", (long)getpid());
	(void)unlink(flash_path);

	hal_clock_init(1764720000u, 0);
	assert(hal_its_open(flash_path) == 0);
	hal_panel_init();

	/* Weak PINs refused */
	assert(hal_panel_pin_set("0000") == -1);
	assert(hal_panel_pin_set("1234") == -1);
	assert(hal_panel_pin_set("9876") == -1);
	assert(hal_panel_pin_set("1593") == 0);

	/* Real nu54_pin_entry.c button tap simulation */
	assert(hal_panel_simulate_pin_entry("1593") == 0);
	assert(hal_panel_pin_verify("1593", true) == HAL_PIN_RES_OK);
	assert(hal_panel_pin_fail_count() == 0);

	/* 1..4 failures: no wait; 5..9 failures: exact backoff [60, 300, 900, 3600, 3600] */
	static const uint32_t expected_waits[10] = {0, 0, 0, 0, 60, 300, 900, 3600, 3600, NU54_PIN_WAIT_LOCKED};
	for (unsigned i = 0; i < 10; ++i) {
		hal_pin_verify_result_t r = hal_panel_pin_verify("9999", true);
		if (i < 9) {
			assert(r == HAL_PIN_RES_WRONG);
			assert(hal_panel_pin_fail_count() == i + 1);
			assert(hal_panel_pin_wait_value() == expected_waits[i]);
			if (expected_waits[i] > 0) {
				/* Immediate retry refused with WAIT */
				assert(hal_panel_pin_verify("1593", true) == HAL_PIN_RES_WAIT);
				hal_clock_advance_ms((uint64_t)(expected_waits[i] + 1u) * UINT64_C(1000));
			}
		} else {
			assert(r == HAL_PIN_RES_LOCKED);
			assert(hal_panel_pin_fail_count() == 10u);
			assert(hal_panel_pin_wait_value() == NU54_PIN_WAIT_LOCKED);
			assert(hal_panel_pin_locked_state() == NU54_PIN_STATE_LOCKED);
		}
	}

	/* Persist across simulated power cycle (reload from flash.bin) */
	assert(hal_its_reload() == 0);
	hal_panel_on_power_cycle();
	assert(hal_panel_pin_is_locked());
	assert(hal_panel_pin_wait_value() == NU54_PIN_WAIT_LOCKED);

	/* SW1-only return transitions 0x7fffffff -> 0x7ffffffe */
	assert(hal_panel_pin_mark_locked_returned() == 0);
	assert(hal_panel_pin_wait_value() == NU54_PIN_WAIT_LOCKED_RETURNED);
	assert(hal_panel_pin_locked_state() == NU54_PIN_STATE_LOCKED_RETURNED);

	/* Verify reload keeps 0x7ffffffe */
	assert(hal_its_reload() == 0);
	hal_panel_on_power_cycle();
	assert(hal_panel_pin_wait_value() == NU54_PIN_WAIT_LOCKED_RETURNED);

	hal_its_close();
	(void)unlink(flash_path);
	puts("ok [3] PIN 5x backoff -> 10x lock (0x7fffffff -> 0x7ffffffe) + flash.bin reload");
}

/* ---- 4. Atomic flash.bin 0x5575 Power-Loss Crash Recovery & storage_refuse_erase ---- */
static bool gone_ok(psa_status_t st) { return st == PSA_SUCCESS || st == PSA_ERROR_DOES_NOT_EXIST; }
static int u_read_j(void *c, uint8_t r[NU54_WIPE_JOURNAL_SIZE])
{
	(void)c;
	size_t u = 0;
	psa_status_t st = psa_its_get(HAL_UID_WIPE_JOURNAL, 0, NU54_WIPE_JOURNAL_SIZE, r, &u);
	return st == PSA_ERROR_DOES_NOT_EXIST ? 1 : (st == PSA_SUCCESS && u == NU54_WIPE_JOURNAL_SIZE ? 0 : -1);
}
static int u_write_j(void *c, const uint8_t r[NU54_WIPE_JOURNAL_SIZE])
{
	(void)c;
	return psa_its_set(HAL_UID_WIPE_JOURNAL, NU54_WIPE_JOURNAL_SIZE, r, 0) == PSA_SUCCESS ? 0 : -1;
}
static int u_rm_j(void *c) { (void)c; return gone_ok(psa_its_remove(HAL_UID_WIPE_JOURNAL)) ? 0 : -1; }
static int u_rm_seed(void *c) { (void)c; return gone_ok(psa_its_remove(HAL_UID_SEED)) ? 0 : -1; }
static int u_rm_acc(void *c) { (void)c; return gone_ok(psa_its_remove(HAL_UID_ACCOUNTS)) ? 0 : -1; }
static int u_rm_leg(void *c) { (void)c; return gone_ok(psa_its_remove(HAL_UID_LEGACY_KEY)) ? 0 : -1; }
static int u_rm_evm(void *c) { (void)c; return gone_ok(psa_its_remove(HAL_UID_EVM_RETURN)) ? 0 : -1; }
static int u_rm_btc(void *c) { (void)c; return gone_ok(psa_its_remove(HAL_UID_BTC_RETURN)) ? 0 : -1; }
static int u_rm_pin(void *c) { (void)c; return hal_panel_pin_erase(); }
static bool u_absent(void *c)
{
	(void)c;
	return !hal_its_exists(HAL_UID_SEED) && !hal_its_exists(HAL_UID_ACCOUNTS) &&
	       !hal_its_exists(HAL_UID_LEGACY_KEY) && !hal_its_exists(HAL_UID_EVM_RETURN) &&
	       !hal_its_exists(HAL_UID_BTC_RETURN) && !hal_its_exists(HAL_UID_PIN_FAILS) &&
	       !hal_its_exists(HAL_UID_PIN_SECRET);
}
static int u_save_mode(void *c, const nu54_hw_v2_mode_state *st)
{
	(void)c;
	return psa_its_set(HAL_UID_MODE_STATE, sizeof(*st), st, 0) == PSA_SUCCESS ? 0 : -1;
}

static void populate_flash_wallet(nu54_hw_v2_mode_state *st)
{
	uint8_t zero_ent[32] = {0};
	hal_crypto_set_next_bip39_entropy(zero_ent);
	assert(device_spending_hd_create() == 0);
	uint8_t evm_ret[20];
	memset(evm_ret, 0x33, 20);
	assert(psa_its_set(HAL_UID_EVM_RETURN, 20, evm_ret, 0) == PSA_SUCCESS);
	uint8_t btc_ret[35] = {22, 0x00, 0x14};
	memset(btc_ret + 3, 0x44, 20);
	assert(psa_its_set(HAL_UID_BTC_RETURN, sizeof(btc_ret), btc_ret, 0) == PSA_SUCCESS);
	assert(hal_panel_pin_set("1593") == 0);
	memset(st, 0, sizeof(*st));
	st->device_mode = NU54_DEVICE_MODE_RENTAL;
	st->rental_gen = 3u;
	st->fw_version = 0x00020000u;
	for (uint8_t i = 0; i < 16; ++i) st->hw_uid[i] = (uint8_t)(0x10 + i);
	assert(u_save_mode(NULL, st) == 0);
}

static void test_flash_0x5575_crash_recovery_and_refuse_erase(void)
{
	char flash_path[128];
	snprintf(flash_path, sizeof(flash_path), "c_hal_unit_wipe_%ld.bin", (long)getpid());
	(void)unlink(flash_path);

	const nu54_hw_v2_wipe_ops ops = {
		.ctx = NULL, .read_journal = u_read_j, .write_journal = u_write_j,
		.remove_journal = u_rm_j, .remove_seed = u_rm_seed, .remove_accounts = u_rm_acc,
		.remove_legacy_key = u_rm_leg, .remove_evm_return = u_rm_evm,
		.remove_btc_return = u_rm_btc, .remove_pin = u_rm_pin,
		.verify_all_absent = u_absent, .save_mode_state = u_save_mode, .zeroize_ram = NULL,
	};

	hal_clock_init(1764720000u, 0);
	assert(hal_its_open(flash_path) == 0);
	hal_panel_init();

	uint8_t id_pub_before[32], id_pub_after[32];
	assert(hal_crypto_identity_init(NULL, id_pub_before) == 0);

	/* Verify power-loss cuts at steps 0..3 recover cleanly across real flash.bin close+reopen */
	for (int cut = 0; cut <= 3; ++cut) {
		nu54_hw_v2_mode_state st;
		populate_flash_wallet(&st);

		/* Verify flash inspector redacts secret UIDs (0x5573, 0x54b3, 0x5473) */
		hal_its_entry_info_t infos[32];
		size_t cnt = hal_its_inspect(infos, 32);
		bool saw_seed = false, saw_id = false;
		for (size_t i = 0; i < cnt; ++i) {
			if (infos[i].uid == HAL_UID_SEED) {
				saw_seed = true;
				assert(infos[i].is_secret && infos[i].preview_len == 0);
			}
			if (infos[i].uid == HAL_UID_IDENTITY_KEY) {
				saw_id = true;
				assert(infos[i].is_secret && infos[i].preview_len == 0);
			}
		}
		assert(saw_seed && saw_id);

		uint8_t seed_dig[32], nonce[32];
		assert(device_spending_hd_seed_digest(seed_dig) == 0);
		memset(nonce, (int)(0x70 + cut), 32);

		hal_its_set_fault_power_loss_wipe(true, cut);
		assert(nu54_hw_v2_zeroize(&st, seed_dig, nonce, &ops) == -1);
		assert(hal_its_consume_power_loss_triggered());
		assert(hal_its_exists(HAL_UID_WIPE_JOURNAL));

		/* Cold reopen from flash.bin on disk! */
		hal_its_close();
		assert(hal_its_open(flash_path) == 0);
		assert(hal_its_exists(HAL_UID_WIPE_JOURNAL));
		assert(nu54_hw_v2_boot_check(&st, &ops) == 1);
		assert(st.device_mode == NU54_DEVICE_MODE_FACTORY);
		assert(st.zeroized_flag == 1u);
		assert(memcmp(st.prev_seed_digest, seed_dig, 32) == 0);
		assert(u_absent(NULL));
		assert(!hal_its_exists(HAL_UID_WIPE_JOURNAL));
		/* Board identity key 0x54b3 MUST survive every wipe! */
		assert(hal_crypto_identity_init(NULL, id_pub_after) == 0);
		assert(memcmp(id_pub_before, id_pub_after, 32) == 0);
	}

	/* storage_refuse_erase: wipe fails closed AND reboot boot_check fails closed until cleared */
	nu54_hw_v2_mode_state st;
	populate_flash_wallet(&st);
	uint8_t seed_dig[32], nonce[32];
	assert(device_spending_hd_seed_digest(seed_dig) == 0);
	memset(nonce, 0xee, 32);

	hal_its_set_fault_refuse_erase(true);
	assert(nu54_hw_v2_zeroize(&st, seed_dig, nonce, &ops) == -1);
	assert(hal_its_exists(HAL_UID_WIPE_JOURNAL));
	assert(hal_its_reload() == 0);
	assert(nu54_hw_v2_boot_check(&st, &ops) == -1); /* Fail-closed! */

	hal_its_set_fault_refuse_erase(false);
	assert(nu54_hw_v2_boot_check(&st, &ops) == 1); /* Recovers cleanly once fault cleared */
	assert(u_absent(NULL) && !hal_its_exists(HAL_UID_WIPE_JOURNAL));

	hal_its_close();
	(void)unlink(flash_path);
	puts("ok [4] atomic flash.bin 0x5575 crash-wipe recovery (cuts 0..3) & storage_refuse_erase fail-closed");
}

/* ---- 5. BLE H-05 (4e35<flags>) / H-06 Immediate Refresh / Framing / ble_drop_frame ---- */
static unsigned s_adv_events = 0;
static uint8_t s_last_maker[3];
static void adv_spy(const hal_ble_adv_snapshot_t *adv, void *ctx)
{
	(void)ctx;
	memcpy(s_last_maker, adv->maker_payload, 3);
	++s_adv_events;
}

struct frag_collect {
	nu54_reassembler_t rx;
	bool done;
	uint8_t body[NU54_MAX_BODY_LEN];
	size_t body_len;
};

static void frag_feed_cb(int link_id, const uint8_t *frag, size_t frag_len, void *ctx)
{
	(void)link_id;
	struct frag_collect *fc = (struct frag_collect *)ctx;
	nu54_frame_result_t r = nu54_reassembler_feed(&fc->rx, frag, frag_len);
	assert(r != NU54_FRAME_BAD);
	if (r == NU54_FRAME_DONE) {
		const uint8_t *b = nu54_reassembler_body(&fc->rx, &fc->body_len);
		memcpy(fc->body, b, fc->body_len);
		fc->done = true;
	}
}

static void test_ble_adv_h05_h06_and_framing(void)
{
	hal_clock_init(1764720000u, 0);
	assert(hal_its_open(NULL) == 0);
	hal_panel_init();

	uint8_t dev_id[32] = {0};
	dev_id[29] = 0xa1;
	dev_id[30] = 0xb2;
	dev_id[31] = 0xc3;

	s_adv_events = 0;
	hal_ble_set_adv_cb(adv_spy, NULL);
	hal_ble_init(dev_id, true);

	hal_ble_adv_snapshot_t adv;
	hal_ble_get_adv(&adv);
	assert(strcmp(adv.adv_name, "NU54 a1b2c3") == 0);
	assert_hex_eq(adv.maker_payload, 3, "4e3500");
	assert(!adv.window_open);

	/* SW4 opens window -> H-05 4e3501 immediately pushed */
	unsigned before_open = s_adv_events;
	hal_ble_open_sw4_window(120u);
	assert(s_adv_events > before_open);
	assert_hex_eq(s_last_maker, 3, "4e3501");

	/* H-06: closing SW4 window immediately refreshes to 4e3500 without waiting for timeout */
	unsigned before_close = s_adv_events;
	hal_ble_close_sw4_window();
	assert(s_adv_events > before_close);
	assert_hex_eq(s_last_maker, 3, "4e3500");

	/* Multi-fragment NUS framing round-trip over MTU=23 (18B payload/frag) */
	assert(hal_ble_link_connect(0, true, true, 23u) == 0);
	uint8_t payload[64];
	for (size_t i = 0; i < sizeof(payload); ++i) payload[i] = (uint8_t)(0x40 + i);
	struct frag_collect fc;
	memset(&fc, 0, sizeof(fc));
	nu54_reassembler_reset(&fc.rx);
	assert(hal_ble_frame_body(0, payload, sizeof(payload), frag_feed_cb, &fc) == 0);
	assert(fc.done && fc.body_len == sizeof(payload) && memcmp(fc.body, payload, sizeof(payload)) == 0);

	/* ble_drop_frame one-shot fault */
	hal_ble_set_fault_drop_frame(true);
	assert(hal_ble_consume_drop_frame() == true);
	assert(hal_ble_consume_drop_frame() == false);

	hal_its_close();
	puts("ok [5] BLE H-05 (NU54 a1b2c3 / 4e35<flags>) + H-06 immediate refresh + framing + ble_drop");
}

/* ---- 6. HD Derivation + EIP-712 + 120B Ed25519 0x8d Attestation + Clock Skew + AEAD ---- */
static int sign_id_cb(void *ctx, const uint8_t *msg, size_t len, uint8_t sig[64])
{
	(void)ctx;
	return hal_crypto_identity_sign(msg, len, sig);
}

static void test_hd_eip712_attestation_and_crypto(void)
{
	hal_clock_init(1764720000u, 0);
	assert(hal_its_open(NULL) == 0);
	hal_panel_init();

	uint8_t id_pub[32];
	assert(hal_crypto_identity_init(NULL, id_pub) == 0);

	/* Deterministic BIP-39 all-zero 32B entropy -> known 24-word seed */
	uint8_t zero_ent[32] = {0};
	hal_crypto_set_next_bip39_entropy(zero_ent);
	assert(device_spending_hd_create() == 0);

	uint8_t evm_addr[20], pub33[33], btc_h160[20], entry[NU54_SPEND_ENTRY_SIZE];
	assert(device_spending_hd_open(evm_addr) == 0);
	assert(device_spending_hd_add(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, entry) == 0);
	assert(device_spending_hd_derive_account(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, pub33, btc_h160) == 0);

	/* Verify BTC HASH160 = RIPEMD160(SHA256(pub33)) */
	uint8_t sha[32], check_h160[20];
	assert(hal_crypto_sha256(pub33, 33, sha) == 0);
	assert(device_ripemd160(sha, 32, check_h160) == 0);
	assert(memcmp(btc_h160, check_h160, 20) == 0);

	/* Verify EIP-712 0x87 preimage + HD ECDSA sign + secp256k1 recovery matches derived EVM address */
	nu54_hw_v2_return_v2_req r = {0};
	r.chain_code = NU54_SPEND_CHAIN_STABLENET;
	r.account_index = 0;
	r.chain_id = 8283u;
	memset(r.token_contract, 0x11, 20);
	memset(r.to_address, 0x22, 20);
	r.amount[31] = 100u;
	r.valid_after = 1764719000u;
	r.valid_before = 1764720500u;
	memset(r.nonce, 0x55, 32);
	memcpy(r.name, "NU54 Test KRW", 13);
	r.name_len = 13;
	memcpy(r.version, "1", 1);
	r.ver_len = 1;

	uint8_t pre[NU54_LOCAL_PREIMAGE_SIZE], pre_recv[NU54_LOCAL_PREIMAGE_SIZE], dig[32], raw[64], sig65[65], rec[20];
	assert(nu54_hw_v2_return_v2_preimage(&r, evm_addr, pre) == 0);
	assert(nu54_hw_v2_return_v2_preimage_for(&r, evm_addr, false, pre_recv) == 0);
	assert(memcmp(pre, pre_recv, sizeof(pre)) == 0);
	nu54_keccak256(pre, sizeof(pre), dig);
	assert(device_spending_hd_sign_account(NU54_SPEND_CHAIN_STABLENET, 0, dig, pub33, evm_addr, raw) == 0);
	assert(nu54_sig_finish(dig, raw, evm_addr, sig65) == NU54_SIG_OK);
	assert(nu54_sig_recover(dig, sig65, 65, rec) == NU54_SIG_OK);
	assert(memcmp(rec, evm_addr, 20) == 0);

	/* H-01: Verify ReceiveWithAuthorization preimage for WonReturnVault differs from TransferWithAuthorization */
	assert(nu54_hw_v2_return_v2_is_vault(&r, r.to_address, true));
	assert(!nu54_hw_v2_return_v2_is_vault(&r, r.to_address, false));
	assert(nu54_hw_v2_return_v2_preimage_for(&r, evm_addr, true, pre_recv) == 0);
	assert(memcmp(pre, pre_recv, 34) == 0);
	assert(memcmp(pre + 34, pre_recv + 34, 32) != 0);
	nu54_keccak256(pre_recv, sizeof(pre_recv), dig);
	assert(device_spending_hd_sign_account(NU54_SPEND_CHAIN_STABLENET, 0, dig, pub33, evm_addr, raw) == 0);
	assert(nu54_sig_finish(dig, raw, evm_addr, sig65) == NU54_SIG_OK);
	assert(nu54_sig_recover(dig, sig65, 65, rec) == NU54_SIG_OK);
	assert(memcmp(rec, evm_addr, 20) == 0);

	/* 128B 0x8d Ed25519 attestation (120B v2 preimage) + replay rejection */
	nu54_hw_v2_mode_state st = {.device_mode = NU54_DEVICE_MODE_PERSONAL, .fw_version = 0x00020000u};
	for (uint8_t i = 0; i < 16; ++i) st.hw_uid[i] = (uint8_t)(0xa0 + i);
	uint8_t chal1[32], chal2[32], att[NU54_MODE_ATTEST_SIZE], pre120[NU54_MODE_ATTEST_PREIMAGE_SIZE];
	memset(chal1, 0x3a, 32);
	memset(chal2, 0x3b, 32);
	assert(nu54_hw_v2_mode_attest_encode(NU54_MODE_SUBOP_GET_ATTESTATION, &st, chal1, sign_id_cb, NULL, att) == 0);
	assert(nu54_hw_v2_mode_attest_preimage_v2(att, chal1, pre120) == 0);
	assert(hal_crypto_ed25519_verify(id_pub, pre120, sizeof(pre120), att + 64) == 0);
	assert(nu54_hw_v2_mode_attest_preimage_v2(att, chal2, pre120) == 0);
	assert(hal_crypto_ed25519_verify(id_pub, pre120, sizeof(pre120), att + 64) == -1);

	/* Clock skew + HKDF + AES-128-GCM round-trip */
	uint64_t t0 = hal_clock_now_sec();
	hal_clock_set_skew(600);
	assert(hal_clock_now_sec() == t0 + 600u);
	hal_clock_set_skew(0);

	uint8_t ikm[32], salt[64], key[16], iv[12], ct[32], pt[16];
	memset(ikm, 0x42, sizeof(ikm));
	memset(salt, 0x24, sizeof(salt));
	memset(iv, 0x11, sizeof(iv));
	assert(hal_crypto_hkdf_sha256(ikm, salt, "nu54-v1", key) == 0);
	static const uint8_t msg[16] = {'h','e','l','l','o',' ','n','u','5','4',' ','g','c','m','!','!'};
	assert(hal_crypto_aes128_gcm_seal(key, iv, msg, sizeof(msg), ct) == 0);
	assert(hal_crypto_aes128_gcm_open(key, iv, ct, sizeof(msg) + 16u, pt) == 0);
	assert(memcmp(pt, msg, sizeof(msg)) == 0);
	ct[0] ^= 1u;
	assert(hal_crypto_aes128_gcm_open(key, iv, ct, sizeof(msg) + 16u, pt) == -1);

	hal_its_close();
	puts("ok [6] BIP-39/32 HD + EIP-712 + 120B Ed25519 attestation + clock_skew + HKDF/AES-GCM");
}

/* ---- 7. Interactive Button-Driven PIN Entry Engine (nu54_pin_entry.c) ---- */
typedef struct {
	char state[16];
	uint8_t entry;
	uint8_t kept;
	uint8_t current_digit;
	bool two_pass;
	bool notify_v2;
	char action[16];
	char error[32];
	char pin[NU54_PIN_LEN + 1];
} pin_ev_rec_t;

typedef struct {
	pin_ev_rec_t items[128];
	size_t count;
} pin_ev_log_t;

static void pin_progress_spy(const hal_pin_entry_progress_t *ev, void *ctx)
{
	pin_ev_log_t *log = (pin_ev_log_t *)ctx;
	assert(log->count < sizeof(log->items) / sizeof(log->items[0]));
	pin_ev_rec_t *r = &log->items[log->count++];
	memset(r, 0, sizeof(*r));
	snprintf(r->state, sizeof(r->state), "%s", ev->state ? ev->state : "");
	r->entry = ev->entry;
	r->kept = ev->kept;
	r->current_digit = ev->current_digit;
	r->two_pass = ev->two_pass;
	r->notify_v2 = ev->notify_v2;
	snprintf(r->action, sizeof(r->action), "%s", ev->action ? ev->action : "");
	if (ev->error) snprintf(r->error, sizeof(r->error), "%s", ev->error);
	memcpy(r->pin, ev->pin, sizeof(r->pin));
}

static void click_btn_pin(uint8_t sw, bool expect_consumed)
{
	hal_clock_advance_ms(50);
	hal_gesture_t g = hal_panel_press_button(sw, 80);
	assert(g == HAL_GESTURE_CLICK);
	assert(hal_panel_pin_entry_handle_button(sw, g) == expect_consumed);
}

static void enter_digits_via_buttons(const char *digits4)
{
	for (size_t i = 0; i < NU54_PIN_LEN; ++i) {
		int taps = digits4[i] - '0';
		for (int k = 0; k < taps; ++k) {
			click_btn_pin(1u, true);
		}
		click_btn_pin(3u, true);
	}
}

static void test_interactive_pin_entry(void)
{
	hal_clock_init(1764720000u, 0);
	assert(hal_its_open(NULL) == 0);
	hal_panel_init();

	pin_ev_log_t log;
	memset(&log, 0, sizeof(log));
	hal_panel_set_pin_entry_cb(pin_progress_spy, &log);

	/* Inactive session ignores button clicks */
	assert(!hal_panel_pin_entry_active());
	click_btn_pin(1u, false);
	assert(log.count == 0);

	/* 1) 2-pass button entry: 1593 x 2 */
	hal_panel_pin_entry_start(true, true);
	assert(hal_panel_pin_entry_active());
	/* Non-click gestures & SW4 ignored while active */
	assert(!hal_panel_pin_entry_handle_button(4u, HAL_GESTURE_CLICK));
	assert(!hal_panel_pin_entry_handle_button(1u, HAL_GESTURE_LONG));

	enter_digits_via_buttons("1593");
	assert(hal_panel_pin_entry_active());
	enter_digits_via_buttons("1593");
	assert(!hal_panel_pin_entry_active());

	/* Verify exact sequence: 1 start + (2+6+10+4) + 1 start + (2+6+10+4) + 1 done = 47 events */
	assert(log.count == 47u);
	assert(strcmp(log.items[0].state, "entering") == 0 && log.items[0].entry == 1 && log.items[0].kept == 0 &&
	       log.items[0].notify_v2 && strcmp(log.items[0].action, "start") == 0);
	/* Digit '1' tap + next */
	assert(log.items[1].entry == 1 && log.items[1].kept == 0 && log.items[1].current_digit == 1 &&
	       !log.items[1].notify_v2 && strcmp(log.items[1].action, "tap") == 0);
	assert(log.items[2].entry == 1 && log.items[2].kept == 1 && log.items[2].current_digit == 0 &&
	       log.items[2].notify_v2 && strcmp(log.items[2].action, "next") == 0);
	/* End of pass 1: kept=4 (next) followed immediately by pass 2 start */
	assert(log.items[22].entry == 1 && log.items[22].kept == 4 && log.items[22].notify_v2 &&
	       strcmp(log.items[22].action, "next") == 0);
	assert(log.items[23].entry == 2 && log.items[23].kept == 0 && log.items[23].notify_v2 &&
	       strcmp(log.items[23].action, "start") == 0);
	/* End of pass 2: kept=4 (next) followed by done with pin="1593" */
	assert(log.items[45].entry == 2 && log.items[45].kept == 4 && log.items[45].notify_v2 &&
	       strcmp(log.items[45].action, "next") == 0);
	assert(strcmp(log.items[46].state, "done") == 0 && log.items[46].entry == 2 && log.items[46].kept == 4 &&
	       !log.items[46].notify_v2 && strcmp(log.items[46].action, "done") == 0 &&
	       log.items[46].error[0] == '\0' && strcmp(log.items[46].pin, "1593") == 0);
	for (size_t i = 0; i + 1 < log.count; ++i) {
		assert(log.items[i].pin[0] == '\0');
	}

	/* 2) SW2 clear resets kept to 0 with notify_v2=true + 10-tap wraps 9->0 */
	memset(&log, 0, sizeof(log));
	hal_panel_pin_entry_start(false, false);
	click_btn_pin(1u, true);
	click_btn_pin(3u, true); /* kept=1 */
	click_btn_pin(1u, true);
	click_btn_pin(3u, true); /* kept=2 */
	click_btn_pin(2u, true); /* SW2 clear */
	assert(log.items[log.count - 1].entry == 1 && log.items[log.count - 1].kept == 0 &&
	       log.items[log.count - 1].current_digit == 0 && log.items[log.count - 1].notify_v2 &&
	       strcmp(log.items[log.count - 1].action, "clear") == 0);
	/* 10 taps on digit 0 wraps back to 0 -> "0000" allowed in single-pass non-virgin unlock */
	for (int k = 0; k < 10; ++k) click_btn_pin(1u, true);
	assert(log.items[log.count - 1].current_digit == 0);
	click_btn_pin(3u, true); /* digit 1 = '0', kept = 1 */
	click_btn_pin(3u, true); /* digit 2 = '0', kept = 2 */
	click_btn_pin(3u, true); /* digit 3 = '0', kept = 3 */
	click_btn_pin(3u, true); /* digit 4 = '0', kept = 4 -> done */
	assert(!hal_panel_pin_entry_active());
	assert(strcmp(log.items[log.count - 1].state, "done") == 0);
	assert(strcmp(log.items[log.count - 1].pin, "0000") == 0);

	/* Cancel & power cycle clear active session and PIN LED pattern */
	hal_panel_pin_entry_start(true, true);
	assert(hal_panel_pin_entry_active());
	hal_panel_pin_entry_cancel();
	assert(!hal_panel_pin_entry_active());
	assert(hal_panel_led_pattern() == NU54_LED_PAT_OFF);

	hal_panel_pin_entry_start(true, true);
	assert(hal_panel_pin_entry_active());
	hal_panel_on_power_cycle();
	assert(!hal_panel_pin_entry_active());
	assert(hal_panel_led_pattern() == NU54_LED_PAT_OFF);

	/* Verify single-pass non-virgin unlock accepts existing weak PIN ("1111") without PIN_WEAK */
	memset(&log, 0, sizeof(log));
	hal_panel_pin_entry_start(false, false);
	enter_digits_via_buttons("1111");
	assert(!hal_panel_pin_entry_active());
	assert(strcmp(log.items[log.count - 1].state, "done") == 0);
	assert(strcmp(log.items[log.count - 1].pin, "1111") == 0);

	/* 3) Weak PIN (1234 and 1111) fails at end of pass 1 with error="PIN_WEAK" */
	const char *weak_pins[] = {"1234", "1111"};
	for (size_t w = 0; w < 2; ++w) {
		memset(&log, 0, sizeof(log));
		hal_panel_pin_entry_start(true, true);
		enter_digits_via_buttons(weak_pins[w]);
		assert(!hal_panel_pin_entry_active());
		assert(log.count >= 2u);
		assert(log.items[log.count - 2].entry == 1 && log.items[log.count - 2].kept == 4 &&
		       log.items[log.count - 2].notify_v2 && strcmp(log.items[log.count - 2].action, "next") == 0);
		assert(strcmp(log.items[log.count - 1].state, "error") == 0 &&
		       log.items[log.count - 1].entry == 1 && log.items[log.count - 1].kept == 4 &&
		       !log.items[log.count - 1].notify_v2 &&
		       strcmp(log.items[log.count - 1].action, "error") == 0 &&
		       strcmp(log.items[log.count - 1].error, "PIN_WEAK") == 0 &&
		       log.items[log.count - 1].pin[0] == '\0');
	}

	/* 4) Mismatched pass 2 (1593 then 1594) fails with error="PIN_MISMATCH" */
	memset(&log, 0, sizeof(log));
	hal_panel_pin_entry_start(true, true);
	enter_digits_via_buttons("1593");
	assert(hal_panel_pin_entry_active());
	enter_digits_via_buttons("1594");
	assert(!hal_panel_pin_entry_active());
	assert(strcmp(log.items[log.count - 1].state, "error") == 0 &&
	       log.items[log.count - 1].entry == 2 && log.items[log.count - 1].kept == 4 &&
	       !log.items[log.count - 1].notify_v2 &&
	       strcmp(log.items[log.count - 1].action, "error") == 0 &&
	       strcmp(log.items[log.count - 1].error, "PIN_MISMATCH") == 0 &&
	       log.items[log.count - 1].pin[0] == '\0');

	/* 5) Idle timeout (>20s = NU54_PIN_PRESS_MS) + hal_panel_pin_entry_poll() emits error="PIN_TIMEOUT" */
	memset(&log, 0, sizeof(log));
	hal_panel_pin_entry_start(true, true);
	click_btn_pin(1u, true);
	click_btn_pin(3u, true); /* kept=1 */
	hal_clock_advance_ms(NU54_PIN_PRESS_MS);
	hal_panel_pin_entry_poll();
	assert(hal_panel_pin_entry_active()); /* exactly 20000ms is not timed out yet */
	hal_clock_advance_ms(1u);
	hal_panel_pin_entry_poll();
	assert(!hal_panel_pin_entry_active());
	assert(strcmp(log.items[log.count - 1].state, "error") == 0 &&
	       log.items[log.count - 1].entry == 1 && log.items[log.count - 1].kept == 1 &&
	       !log.items[log.count - 1].notify_v2 &&
	       strcmp(log.items[log.count - 1].action, "error") == 0 &&
	       strcmp(log.items[log.count - 1].error, "PIN_TIMEOUT") == 0 &&
	       log.items[log.count - 1].pin[0] == '\0');

	hal_panel_set_pin_entry_cb(NULL, NULL);
	hal_its_close();
	puts("ok [7] interactive button-driven PIN entry (2-pass, SW2 clear, PIN_WEAK, PIN_MISMATCH, PIN_TIMEOUT)");
}

int main(void)
{
	assert(hal_crypto_init() == 0);
	test_ripemd160_kat();
	test_buttons_leds_and_telemetry();
	test_pin_backoff_and_lockout();
	test_flash_0x5575_crash_recovery_and_refuse_erase();
	test_ble_adv_h05_h06_and_framing();
	test_hd_eip712_attestation_and_crypto();
	test_interactive_pin_entry();
	hal_crypto_shutdown();
	puts("ALL C-HAL UNIT TESTS PASSED (7/7)");
	return 0;
}
