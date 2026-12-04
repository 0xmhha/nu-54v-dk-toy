/* 4-Button (SW1..SW4) + 4-LED (LED1..LED4) Hardware Panel, PIN Engine & 24B 0x8c Telemetry.
 *
 * Directly drives:
 *   - core/src/nu54_button.c       (debounce/click/long 1000ms/chord 5000ms)
 *   - core/src/nu54_pin_entry.c    (SW1 tap, SW3 next, SW2 clear, 20s/90s paced timeouts)
 *   - core/src/nu54_pin_attempt.c  (durable-before-compare, 5x backoff, 10x lock)
 *   - app/src/status_led.c         (18 canonical patterns from app/led-patterns.json)
 *   - core/src/nu54_hw_v2.c        (24B 0x8c telemetry encoder)
 */
#include "hal_sim.h"
#include "board_io.h"
#include "status_led.h"
#include <psa/internal_trusted_storage.h>
#include <zephyr/kernel.h>

#include <errno.h>
#include <stdlib.h>
#include <string.h>

static void secure_zero(void *p, size_t n)
{
	volatile uint8_t *b = (volatile uint8_t *)p;
	while (n--) *b++ = 0;
}

/* ---- Panel State ---- */

static nu54_button_t s_btns[BOARD_IO_COUNT];
static nu54_chord_t s_chord_reset;
static nu54_chord_t s_chord_maint;
static uint32_t s_reset_chord_ms = HAL_DEFAULT_RESET_CHORD_MS;

static uint8_t s_sw_raw_mask = 0;
static uint8_t s_sw_debounced_mask = 0;
static uint8_t s_sw_chord_mask = 0;
static uint16_t s_last_hold_ms = 0;

static bool s_led_lamps[BOARD_IO_COUNT];
static uint8_t s_device_mode = NU54_DEVICE_MODE_FACTORY;
static uint8_t s_situation_id = 0;
static uint8_t s_ble_epoch = 0;
static uint8_t s_progress_pct = 0;
static bool s_telemetry_subscribed = false;

/* Persistent PIN state mirrored with PSA ITS 0x5472 / 0x5473 */
static uint8_t s_pin_fail_count = 0;
static bool s_pin_locked = false;
static bool s_pin_locked_returned = false;
static uint64_t s_pin_wait_until_ms = 0;

/* Callbacks */
static board_io_telemetry_cb_t s_sw_cb = NULL;
static hal_telemetry_push_cb_t s_push_cb = NULL;
static void *s_push_ctx = NULL;
static bool s_suppress_push = false;

/* Interactive PIN entry session state */
static nu54_pin_entry_t s_pin_entry;
static bool s_pin_entry_active = false;
static bool s_pin_entry_virgin = false;
static bool s_pin_entry_two_pass = false;
static uint8_t s_pin_entry_num = 1u;
static char s_pin_first[NU54_PIN_LEN + 1];
static hal_pin_entry_cb_t s_pin_entry_cb = NULL;
static void *s_pin_entry_ctx = NULL;

/* ---- board_io.h Hooks Required by app/src/status_led.c ---- */

void board_led_set(uint8_t led, bool on)
{
	if (led < BOARD_IO_COUNT) s_led_lamps[led] = on;
}

void board_led_toggle(uint8_t led)
{
	if (led < BOARD_IO_COUNT) s_led_lamps[led] = !s_led_lamps[led];
}

void nu54_hw_v2_sw_telemetry(uint8_t *raw_mask, uint8_t *debounced_mask, uint8_t *chord_mask, uint16_t *last_hold_ms)
{
	if (raw_mask) *raw_mask = s_sw_raw_mask;
	if (debounced_mask) *debounced_mask = s_sw_debounced_mask;
	if (chord_mask) *chord_mask = s_sw_chord_mask;
	if (last_hold_ms) *last_hold_ms = s_last_hold_ms;
}

void nu54_hw_v2_sw_set_telemetry_cb(board_io_telemetry_cb_t cb)
{
	s_sw_cb = cb;
}

static void on_led_or_sw_changed(void)
{
	if (!s_suppress_push) hal_panel_emit_telemetry();
}

/* ---- PIN Storage Helpers (PSA ITS 0x5472 & 0x5473) ---- */

static int hash_pin4(const char *pin, size_t len, uint8_t out[32])
{
	uint8_t buf[32];
	static const char domain[] = "NU54-PIN-v2:";
	size_t dlen = sizeof(domain) - 1u;
	if (!pin || len != NU54_PIN_LEN || dlen + len > sizeof(buf)) return -1;
	memcpy(buf, domain, dlen);
	memcpy(buf + dlen, pin, len);
	int rc = hal_crypto_sha256(buf, dlen + len, out);
	secure_zero(buf, sizeof(buf));
	return rc;
}

static int save_pin_meta(void)
{
	uint8_t rec[4] = {
		s_pin_fail_count,
		s_pin_locked ? 1u : 0u,
		s_pin_locked_returned ? 1u : 0u,
		0u,
	};
	return psa_its_set(HAL_UID_PIN_FAILS, sizeof(rec), rec, PSA_STORAGE_FLAG_NONE) == PSA_SUCCESS ? 0 : -1;
}

void hal_panel_pin_load_from_its(void)
{
	uint8_t rec[4] = {0};
	size_t used = 0;
	if (psa_its_get(HAL_UID_PIN_FAILS, 0, sizeof(rec), rec, &used) == PSA_SUCCESS && used == sizeof(rec)) {
		s_pin_fail_count = rec[0] <= NU54_PIN_MAX_FAILURES ? rec[0] : NU54_PIN_MAX_FAILURES;
		s_pin_locked = rec[1] != 0u;
		s_pin_locked_returned = s_pin_locked && (rec[2] != 0u);
	} else {
		s_pin_fail_count = 0;
		s_pin_locked = false;
		s_pin_locked_returned = false;
	}
	if (!s_pin_locked && s_pin_fail_count >= 5u) {
		uint32_t wait_s = nu54_pin_wait_seconds(s_pin_fail_count);
		s_pin_wait_until_ms = wait_s > 0 ? hal_clock_now_ms() + (uint64_t)wait_s * UINT64_C(1000) : 0;
	} else {
		s_pin_wait_until_ms = 0;
	}
}

/* ---- Panel Lifecycle ---- */

void hal_panel_init(void)
{
	s_suppress_push = true;
	for (size_t i = 0; i < BOARD_IO_COUNT; ++i) {
		nu54_button_reset(&s_btns[i]);
		s_led_lamps[i] = false;
	}
	memset(&s_chord_reset, 0, sizeof(s_chord_reset));
	memset(&s_chord_maint, 0, sizeof(s_chord_maint));
	s_sw_raw_mask = 0;
	s_sw_debounced_mask = 0;
	s_sw_chord_mask = 0;
	s_last_hold_ms = 0;
	s_situation_id = 0;
	s_progress_pct = 0;
	s_telemetry_subscribed = false;

	hal_panel_pin_entry_cancel();
	status_led_clear();
	hal_clock_pump_works();
	nu54_hw_v2_led_set_telemetry_cb(on_led_or_sw_changed);
	nu54_hw_v2_sw_set_telemetry_cb(on_led_or_sw_changed);
	hal_panel_pin_load_from_its();
	s_suppress_push = false;
}

void hal_panel_on_power_cycle(void)
{
	s_suppress_push = true;
	for (size_t i = 0; i < BOARD_IO_COUNT; ++i) {
		nu54_button_reset(&s_btns[i]);
		s_led_lamps[i] = false;
	}
	memset(&s_chord_reset, 0, sizeof(s_chord_reset));
	memset(&s_chord_maint, 0, sizeof(s_chord_maint));
	s_sw_raw_mask = 0;
	s_sw_debounced_mask = 0;
	s_sw_chord_mask = 0;
	s_last_hold_ms = 0;
	s_situation_id = 0;
	s_progress_pct = 0;
	s_telemetry_subscribed = false;

	hal_panel_pin_entry_cancel();
	status_led_clear();
	hal_clock_pump_works();
	hal_panel_pin_load_from_its();
	s_suppress_push = false;
	hal_panel_emit_telemetry();
}

void hal_panel_set_push_cb(hal_telemetry_push_cb_t cb, void *ctx)
{
	s_push_cb = cb;
	s_push_ctx = ctx;
}

void hal_panel_set_telemetry_subscribed(bool subscribed)
{
	s_telemetry_subscribed = subscribed;
}

bool hal_panel_is_telemetry_subscribed(void)
{
	return s_telemetry_subscribed;
}

void hal_panel_set_device_mode(uint8_t mode)
{
	if (mode <= NU54_DEVICE_MODE_PERSONAL) {
		s_device_mode = mode;
		hal_panel_emit_telemetry();
	}
}

uint8_t hal_panel_get_device_mode(void)
{
	return s_device_mode;
}

void hal_panel_set_ble_epoch(uint8_t epoch)
{
	s_ble_epoch = epoch;
}

void hal_panel_set_progress(uint8_t pct)
{
	s_progress_pct = pct <= 100u ? pct : 100u;
	hal_panel_emit_telemetry();
}

void hal_panel_set_situation(uint8_t situation_id)
{
	s_situation_id = situation_id;
}

/* ---- 4-LED Control via Real app/src/status_led.c ---- */

void hal_panel_set_led_pattern(uint8_t pattern_id, uint8_t situation_id)
{
	s_situation_id = situation_id;
	s_suppress_push = true;
	switch (pattern_id) {
	case NU54_LED_PAT_OFF:
		status_led_clear();
		break;
	case NU54_LED_PAT_MODE:
		status_led_clear();
		status_led_mode(true);
		break;
	case NU54_LED_PAT_PAIRING:
		status_led_clear();
		status_led_pairing(true);
		break;
	case NU54_LED_PAT_LOCATE:
		status_led_clear();
		(void)status_led_locate(true);
		break;
	case NU54_LED_PAT_BONDED:
		status_led_paired(true);
		break;
	case NU54_LED_PAT_WAITING:
		status_led_clear();
		status_led_waiting(true);
		break;
	case NU54_LED_PAT_SIGNED:
		status_led_clear();
		status_led_event(NU54_EVENT_SIGNED);
		break;
	case NU54_LED_PAT_APPROVED:
		status_led_outcome(true);
		break;
	case NU54_LED_PAT_FAILED:
		status_led_outcome(false);
		break;
	case NU54_LED_PAT_PIN_START:
		status_led_pin(STATUS_PIN_START);
		break;
	case NU54_LED_PAT_PIN_TAP:
		status_led_pin(STATUS_PIN_TAP);
		break;
	case NU54_LED_PAT_PIN_KEEP:
		status_led_pin(STATUS_PIN_KEEP);
		break;
	case NU54_LED_PAT_PIN_CLEAR:
		status_led_pin(STATUS_PIN_CLEAR);
		break;
	case NU54_LED_PAT_PRESSED:
		status_led_pressed();
		break;
	case NU54_LED_PAT_LOCKED:
		status_led_locked();
		break;
	case NU54_LED_PAT_PIN_LOCKED:
		status_led_pin_locked();
		break;
	case NU54_LED_PAT_RESET_ARMED:
		status_led_clear();
		status_led_reset_armed(true);
		break;
	case NU54_LED_PAT_RESET_DONE:
		status_led_reset_done();
		break;
	case NU54_LED_PAT_PIN_CHASE:
		/* Activate ongoing PIN chase directly: start pin then advance past start flash or pump */
		status_led_pin(STATUS_PIN_START);
		hal_clock_pump_works();
		hal_clock_advance_ms(805);
		break;
	default:
		status_led_clear();
		break;
	}
	hal_clock_pump_works();
	s_suppress_push = false;
	hal_panel_emit_telemetry();
}

void hal_panel_clear_leds(void)
{
	s_situation_id = 0;
	s_suppress_push = true;
	status_led_clear();
	hal_clock_pump_works();
	s_suppress_push = false;
	hal_panel_emit_telemetry();
}

uint8_t hal_panel_led_mask(void)
{
	uint8_t mask = 0;
	nu54_hw_v2_led_telemetry(&mask, NULL);
	return mask;
}

uint8_t hal_panel_led_pattern(void)
{
	uint8_t pat = 0;
	nu54_hw_v2_led_telemetry(NULL, &pat);
	return pat;
}

/* ---- 4-SW Physical Button Simulation via Real core/src/nu54_button.c ---- */

const char *hal_gesture_name(hal_gesture_t g)
{
	switch (g) {
	case HAL_GESTURE_CLICK:
		return "click";
	case HAL_GESTURE_LONG:
		return "long";
	case HAL_GESTURE_CHORD_RESET:
		return "chord_reset";
	case HAL_GESTURE_CHORD_MAINT:
		return "chord_maint";
	case HAL_GESTURE_RELEASE:
		return "release";
	case HAL_GESTURE_NONE:
	default:
		return "none";
	}
}

hal_gesture_t hal_panel_set_button_level(uint8_t sw1_to_4, bool pressed, uint32_t hold_ms)
{
	if (sw1_to_4 < 1u || sw1_to_4 > BOARD_IO_COUNT) return HAL_GESTURE_NONE;
	uint8_t idx = (uint8_t)(sw1_to_4 - 1u);
	uint8_t bit = (uint8_t)(1u << idx);
	uint32_t now = k_uptime_get_32();
	hal_gesture_t gesture = HAL_GESTURE_NONE;

	if (pressed) {
		s_sw_raw_mask |= bit;
		if (hold_ms >= HAL_DEBOUNCE_MS) {
			s_sw_debounced_mask |= bit;
			s_last_hold_ms = (uint16_t)(hold_ms > 0xffffu ? 0xffffu : hold_ms);
			(void)nu54_button_update(&s_btns[idx], true, now);
			if (hold_ms >= NU54_BUTTON_LONG_MS) {
				if (nu54_button_tick(&s_btns[idx], now + hold_ms) == NU54_BTN_LONG) {
					gesture = HAL_GESTURE_LONG;
				}
			}
		}
		if ((s_sw_debounced_mask & NU54_SW_CHORD_RESET) == NU54_SW_CHORD_RESET) {
			s_sw_chord_mask = NU54_SW_CHORD_RESET;
			(void)nu54_chord_tick(&s_chord_reset, true, now);
			nu54_button_event_t ce = nu54_chord_tick(&s_chord_reset, true, now + hold_ms);
			if (hold_ms >= s_reset_chord_ms || (s_reset_chord_ms <= NU54_CHORD_MS && ce == NU54_BTN_CHORD)) {
				gesture = HAL_GESTURE_CHORD_RESET;
			} else {
				gesture = HAL_GESTURE_NONE;
			}
		} else if ((s_sw_debounced_mask & NU54_SW_CHORD_MAINT) == NU54_SW_CHORD_MAINT) {
			s_sw_chord_mask = NU54_SW_CHORD_MAINT;
			(void)nu54_chord_tick(&s_chord_maint, true, now);
			nu54_button_event_t ce = nu54_chord_tick(&s_chord_maint, true, now + hold_ms);
			if (ce == NU54_BTN_CHORD || hold_ms >= NU54_BUTTON_LONG_MS) {
				gesture = HAL_GESTURE_CHORD_MAINT;
			} else {
				gesture = HAL_GESTURE_NONE;
			}
		}
	} else {
		bool was_debounced = (s_sw_debounced_mask & bit) != 0;
		bool in_chord = (s_sw_chord_mask & bit) != 0;
		s_sw_raw_mask &= (uint8_t)(~bit);
		s_sw_debounced_mask &= (uint8_t)(~bit);
		if (in_chord) {
			s_sw_chord_mask = 0;
			(void)nu54_chord_tick(&s_chord_reset, false, now + hold_ms);
			(void)nu54_chord_tick(&s_chord_maint, false, now + hold_ms);
			nu54_button_suppress(&s_btns[idx]);
			(void)nu54_button_update(&s_btns[idx], false, now + hold_ms);
		} else if (was_debounced) {
			s_last_hold_ms = (uint16_t)(hold_ms > 0xffffu ? 0xffffu : hold_ms);
			nu54_button_event_t ev = nu54_button_update(&s_btns[idx], false, now + hold_ms);
			if (ev == NU54_BTN_CLICK) gesture = HAL_GESTURE_CLICK;
			else if (hold_ms >= NU54_BUTTON_LONG_MS) gesture = HAL_GESTURE_LONG;
		} else {
			nu54_button_reset(&s_btns[idx]);
		}
	}

	if (s_sw_cb) s_sw_cb();
	return gesture;
}

hal_gesture_t hal_panel_press_button(uint8_t sw1_to_4, uint32_t hold_ms)
{
	if (sw1_to_4 < 1u || sw1_to_4 > BOARD_IO_COUNT) return HAL_GESTURE_NONE;
	uint8_t bit = (uint8_t)(1u << (sw1_to_4 - 1u));
	if (hold_ms < HAL_DEBOUNCE_MS) {
		/* Sub-debounce bounce glitch: raw blips, debounced stays 0. */
		s_sw_raw_mask |= bit;
		if (s_sw_cb) s_sw_cb();
		s_sw_raw_mask &= (uint8_t)(~bit);
		if (s_sw_cb) s_sw_cb();
		return HAL_GESTURE_NONE;
	}
	hal_gesture_t down = hal_panel_set_button_level(sw1_to_4, true, hold_ms);
	hal_gesture_t up = hal_panel_set_button_level(sw1_to_4, false, hold_ms);
	return down != HAL_GESTURE_NONE ? down : up;
}

void hal_panel_set_reset_chord_ms(uint32_t chord_ms)
{
	if (chord_ms < NU54_BUTTON_LONG_MS) chord_ms = NU54_BUTTON_LONG_MS;
	s_reset_chord_ms = chord_ms;
}

uint32_t hal_panel_get_reset_chord_ms(void)
{
	return s_reset_chord_ms;
}

uint64_t hal_env_parse_u64(const char *val, uint64_t fallback, uint64_t min_val, uint64_t max_val)
{
	if (!val || val[0] < '0' || val[0] > '9') return fallback;
	char *end = NULL;
	errno = 0;
	unsigned long long parsed = strtoull(val, &end, 0);
	if (errno != 0 || !end || *end != '\0') return fallback;
	if ((uint64_t)parsed < min_val || (uint64_t)parsed > max_val) return fallback;
	return (uint64_t)parsed;
}

uint32_t hal_env_parse_u32(const char *val, uint32_t fallback, uint32_t min_val, uint32_t max_val)
{
	return (uint32_t)hal_env_parse_u64(val, fallback, min_val, max_val);
}

hal_gesture_t hal_panel_press_chord(uint8_t sw_a, uint8_t sw_b, uint32_t hold_ms)
{
	if (sw_a < 1u || sw_a > BOARD_IO_COUNT || sw_b < 1u || sw_b > BOARD_IO_COUNT || sw_a == sw_b) {
		return HAL_GESTURE_NONE;
	}
	uint8_t mask = (uint8_t)((1u << (sw_a - 1u)) | (1u << (sw_b - 1u)));
	bool is_known_chord = (mask == NU54_SW_CHORD_RESET || mask == NU54_SW_CHORD_MAINT);
	hal_gesture_t g1 = hal_panel_set_button_level(sw_a, true, hold_ms);
	hal_gesture_t g2 = hal_panel_set_button_level(sw_b, true, hold_ms);
	(void)hal_panel_set_button_level(sw_a, false, hold_ms);
	(void)hal_panel_set_button_level(sw_b, false, hold_ms);
	if (is_known_chord) return g2;
	return g2 != HAL_GESTURE_NONE ? g2 : g1;
}

void hal_panel_release_all(void)
{
	s_sw_raw_mask = 0;
	s_sw_debounced_mask = 0;
	s_sw_chord_mask = 0;
	for (size_t i = 0; i < BOARD_IO_COUNT; ++i) nu54_button_reset(&s_btns[i]);
	memset(&s_chord_reset, 0, sizeof(s_chord_reset));
	memset(&s_chord_maint, 0, sizeof(s_chord_maint));
	if (s_sw_cb) s_sw_cb();
}

/* ---- PIN Engine Backed by Real nu54_pin_entry.c & nu54_pin_attempt.c ---- */

int hal_panel_pin_set(const char *pin4)
{
	if (!pin4 || !nu54_pin_is_local_format(pin4, strlen(pin4)) || nu54_pin_is_weak(pin4, NU54_PIN_LEN)) {
		return -1;
	}
	uint8_t digest[32];
	if (hash_pin4(pin4, NU54_PIN_LEN, digest) != 0) return -1;
	psa_status_t st = psa_its_set(HAL_UID_PIN_SECRET, sizeof(digest), digest, PSA_STORAGE_FLAG_NONE);
	secure_zero(digest, sizeof(digest));
	if (st != PSA_SUCCESS) return -1;

	s_pin_fail_count = 0;
	s_pin_locked = false;
	s_pin_locked_returned = false;
	s_pin_wait_until_ms = 0;
	if (save_pin_meta() != 0) return -1;
	hal_panel_emit_telemetry();
	return 0;
}

int hal_panel_pin_erase(void)
{
	psa_status_t r1 = psa_its_remove(HAL_UID_PIN_SECRET);
	psa_status_t r2 = psa_its_remove(HAL_UID_PIN_FAILS);
	bool ok1 = (r1 == PSA_SUCCESS || r1 == PSA_ERROR_DOES_NOT_EXIST);
	bool ok2 = (r2 == PSA_SUCCESS || r2 == PSA_ERROR_DOES_NOT_EXIST);
	if (!ok1 || !ok2) return -1;
	s_pin_fail_count = 0;
	s_pin_locked = false;
	s_pin_locked_returned = false;
	s_pin_wait_until_ms = 0;
	hal_panel_emit_telemetry();
	return 0;
}

bool hal_panel_pin_is_set(void)
{
	return hal_its_exists(HAL_UID_PIN_SECRET);
}

int hal_panel_simulate_pin_entry(const char *pin4)
{
	if (!pin4 || !nu54_pin_is_local_format(pin4, strlen(pin4))) return -1;

	nu54_pin_entry_t entry;
	uint32_t t = k_uptime_get_32();
	nu54_pin_entry_start_paced(&entry, t, NU54_PIN_PRESS_MS, NU54_PIN_PACED_MS);
	hal_panel_set_led_pattern(NU54_LED_PAT_PIN_START, 4);

	char out[NU54_PIN_LEN + 1];
	memset(out, 0, sizeof(out));
	nu54_pin_result_t res = NU54_PIN_ENTERING;

	for (size_t pos = 0; pos < NU54_PIN_LEN; ++pos) {
		int taps = pin4[pos] - '0';
		for (int k = 0; k < taps; ++k) {
			t += 80u;
			(void)hal_panel_press_button(1, 80);
			res = nu54_pin_entry_event(&entry, NU54_PIN_TAP, t, out);
			if (res != NU54_PIN_ENTERING) return -1;
			hal_panel_set_led_pattern(NU54_LED_PAT_PIN_TAP, 4);
		}
		t += 120u;
		(void)hal_panel_press_button(3, 120);
		res = nu54_pin_entry_event(&entry, NU54_PIN_NEXT, t, out);
		hal_panel_set_led_pattern(NU54_LED_PAT_PIN_KEEP, 4);
	}
	hal_panel_clear_leds();
	int match = (res == NU54_PIN_DONE && memcmp(out, pin4, NU54_PIN_LEN) == 0) ? 0 : -1;
	secure_zero(out, sizeof(out));
	return match;
}

static int pin_read_count_cb(void *ctx, uint8_t *count)
{
	(void)ctx;
	*count = s_pin_fail_count;
	return 0;
}

static int pin_write_count_cb(void *ctx, uint8_t count)
{
	(void)ctx;
	s_pin_fail_count = count > NU54_PIN_MAX_FAILURES ? NU54_PIN_MAX_FAILURES : count;
	return save_pin_meta();
}

static bool pin_verify_cb(void *ctx, const char *pin, size_t len)
{
	(void)ctx;
	uint8_t stored[32], cand[32];
	size_t used = 0;
	if (psa_its_get(HAL_UID_PIN_SECRET, 0, sizeof(stored), stored, &used) != PSA_SUCCESS || used != sizeof(stored)) {
		return false;
	}
	if (hash_pin4(pin, len, cand) != 0) {
		secure_zero(stored, sizeof(stored));
		return false;
	}
	uint8_t diff = 0;
	for (size_t i = 0; i < sizeof(stored); ++i) diff |= (uint8_t)(stored[i] ^ cand[i]);
	secure_zero(stored, sizeof(stored));
	secure_zero(cand, sizeof(cand));
	return diff == 0;
}

hal_pin_verify_result_t hal_panel_pin_verify(const char *pin4, bool lockable)
{
	if (s_pin_locked) {
		hal_panel_set_led_pattern(NU54_LED_PAT_PIN_LOCKED, 15);
		return HAL_PIN_RES_LOCKED;
	}
	if (!hal_panel_pin_is_set()) return HAL_PIN_RES_WRONG;
	if (hal_panel_pin_wait_value() > 0u) {
		hal_panel_set_led_pattern(NU54_LED_PAT_LOCKED, 12);
		return HAL_PIN_RES_WAIT;
	}
	if (!pin4 || strlen(pin4) != NU54_PIN_LEN) return HAL_PIN_RES_WRONG;

	const nu54_pin_attempt_storage st = {
		.context = NULL,
		.read_count = pin_read_count_cb,
		.write_count = pin_write_count_cb,
		.verify = pin_verify_cb,
	};
	int rc = nu54_pin_attempt_lockable(&st, pin4, NU54_PIN_LEN, lockable);
	if (rc == NU54_PIN_OK) {
		s_pin_wait_until_ms = 0;
		hal_panel_emit_telemetry();
		return HAL_PIN_RES_OK;
	}
	if (rc == NU54_PIN_LOCKED || nu54_pin_locked(s_pin_fail_count, lockable)) {
		s_pin_locked = true;
		s_pin_locked_returned = false;
		s_pin_wait_until_ms = 0;
		(void)save_pin_meta();
		hal_panel_set_led_pattern(NU54_LED_PAT_PIN_LOCKED, 14);
		return HAL_PIN_RES_LOCKED;
	}

	uint32_t wait_s = nu54_pin_wait_seconds(s_pin_fail_count);
	s_pin_wait_until_ms = wait_s > 0 ? hal_clock_now_ms() + (uint64_t)wait_s * UINT64_C(1000) : 0;
	hal_panel_set_led_pattern(wait_s > 0 ? NU54_LED_PAT_LOCKED : NU54_LED_PAT_FAILED, 10);
	return HAL_PIN_RES_WRONG;
}

void hal_panel_pin_force_10x_lock(bool lockable)
{
	/* Rapidly advance past wait timers to inject 10 consecutive wrong PIN attempts. */
	for (unsigned i = 0; i < NU54_PIN_MAX_FAILURES && !s_pin_locked; ++i) {
		if (!hal_panel_pin_is_set()) {
			/* Ensure a PIN exists if lock is injected in factory/test state. */
			(void)hal_panel_pin_set("1593");
		}
		s_pin_wait_until_ms = 0;
		(void)hal_panel_pin_verify("0000", lockable);
	}
	if (!lockable && s_pin_fail_count >= NU54_PIN_MAX_FAILURES) {
		/* Even without return address, fail count reaches 10 with 3600s wait. */
		s_pin_wait_until_ms = hal_clock_now_ms() + UINT64_C(3600) * UINT64_C(1000);
		hal_panel_set_led_pattern(NU54_LED_PAT_LOCKED, 14);
	}
}

int hal_panel_pin_mark_locked_returned(void)
{
	if (!s_pin_locked) return -1;
	s_pin_locked_returned = true;
	(void)save_pin_meta();
	hal_panel_set_led_pattern(NU54_LED_PAT_SIGNED, 16);
	return 0;
}

uint8_t hal_panel_pin_fail_count(void)
{
	return s_pin_fail_count;
}

uint32_t hal_panel_pin_wait_value(void)
{
	if (s_pin_locked) {
		return s_pin_locked_returned ? NU54_PIN_WAIT_LOCKED_RETURNED : NU54_PIN_WAIT_LOCKED;
	}
	uint64_t now = hal_clock_now_ms();
	if (s_pin_wait_until_ms <= now) return 0u;
	uint64_t rem_ms = s_pin_wait_until_ms - now;
	return (uint32_t)((rem_ms + 999u) / 1000u);
}

uint8_t hal_panel_pin_locked_state(void)
{
	if (s_pin_locked) {
		return s_pin_locked_returned ? NU54_PIN_STATE_LOCKED_RETURNED : NU54_PIN_STATE_LOCKED;
	}
	return hal_panel_pin_wait_value() > 0u ? NU54_PIN_STATE_WAIT : NU54_PIN_STATE_OK;
}

bool hal_panel_pin_is_locked(void)
{
	return s_pin_locked;
}

bool hal_panel_pin_is_locked_returned(void)
{
	return s_pin_locked && s_pin_locked_returned;
}

/* ---- Interactive Button-Driven PIN Entry (core/src/nu54_pin_entry.c) ---- */

static void emit_pin_progress(const char *state, uint8_t entry, uint8_t kept, uint8_t current_digit,
			      bool two_pass, bool notify_v2, const char *action, const char *error,
			      const char *pin4)
{
	if (!s_pin_entry_cb) return;
	hal_pin_entry_progress_t ev;
	memset(&ev, 0, sizeof(ev));
	ev.state = state;
	ev.entry = entry;
	ev.kept = kept;
	ev.current_digit = current_digit;
	ev.two_pass = two_pass;
	ev.notify_v2 = notify_v2;
	ev.action = action;
	ev.error = error;
	if (pin4 && strcmp(state, "done") == 0) {
		memcpy(ev.pin, pin4, NU54_PIN_LEN);
		ev.pin[NU54_PIN_LEN] = '\0';
	}
	s_pin_entry_cb(&ev, s_pin_entry_ctx);
	secure_zero(&ev, sizeof(ev));
}

void hal_panel_set_pin_entry_cb(hal_pin_entry_cb_t cb, void *ctx)
{
	s_pin_entry_cb = cb;
	s_pin_entry_ctx = ctx;
}

bool hal_panel_pin_entry_active(void)
{
	return s_pin_entry_active;
}

void hal_panel_pin_entry_cancel(void)
{
	bool was_active = s_pin_entry_active;
	nu54_pin_entry_stop(&s_pin_entry);
	secure_zero(s_pin_first, sizeof(s_pin_first));
	s_pin_entry_active = false;
	s_pin_entry_virgin = false;
	s_pin_entry_two_pass = false;
	s_pin_entry_num = 1u;
	if (was_active) {
		status_led_pin_end();
		uint8_t pat = hal_panel_led_pattern();
		if (pat == NU54_LED_PAT_PIN_START || pat == NU54_LED_PAT_PIN_TAP ||
		    pat == NU54_LED_PAT_PIN_KEEP || pat == NU54_LED_PAT_PIN_CLEAR ||
		    pat == NU54_LED_PAT_PIN_CHASE) {
			status_led_new_session();
		}
		hal_clock_pump_works();
		if (!s_suppress_push) hal_panel_emit_telemetry();
	}
}

void hal_panel_pin_entry_start(bool virgin, bool two_pass)
{
	hal_panel_pin_entry_cancel();
	s_pin_entry_active = true;
	s_pin_entry_virgin = virgin;
	s_pin_entry_two_pass = two_pass;
	s_pin_entry_num = 1u;
	nu54_pin_entry_start_paced(&s_pin_entry, (uint32_t)hal_clock_uptime_ms(), NU54_PIN_PRESS_MS,
				   NU54_PIN_PACED_MS);
	hal_panel_set_led_pattern(NU54_LED_PAT_PIN_START, 4);
	emit_pin_progress("entering", 1u, 0u, 0u, two_pass, true, "start", NULL, NULL);
}

bool hal_panel_pin_entry_handle_button(uint8_t sw1_to_4, hal_gesture_t gesture)
{
	if (!s_pin_entry_active || gesture != HAL_GESTURE_CLICK || sw1_to_4 < 1u || sw1_to_4 > 3u) {
		return false;
	}

	uint32_t now_ms = (uint32_t)hal_clock_uptime_ms();
	uint8_t entry_num = s_pin_entry_num;
	uint8_t prev_kept = (uint8_t)s_pin_entry.kept;
	bool virgin = s_pin_entry_virgin;
	bool two_pass = s_pin_entry_two_pass;
	char digits[NU54_PIN_LEN + 1];
	memset(digits, 0, sizeof(digits));

	nu54_pin_event_t ev = (sw1_to_4 == 1u) ? NU54_PIN_TAP : (sw1_to_4 == 2u) ? NU54_PIN_CLEAR : NU54_PIN_NEXT;
	nu54_pin_result_t res = nu54_pin_entry_event(&s_pin_entry, ev, now_ms, digits);

	if (res == NU54_PIN_TIMEOUT) {
		secure_zero(digits, sizeof(digits));
		hal_panel_pin_entry_cancel();
		emit_pin_progress("error", entry_num, prev_kept, 0u, two_pass, false, "error", "PIN_TIMEOUT", NULL);
		return true;
	}

	if (sw1_to_4 == 1u) {
		hal_panel_set_led_pattern(NU54_LED_PAT_PIN_TAP, 4);
		emit_pin_progress("entering", entry_num, (uint8_t)s_pin_entry.kept, (uint8_t)s_pin_entry.current,
				  two_pass, false, "tap", NULL, NULL);
		return true;
	}

	if (sw1_to_4 == 2u) {
		hal_panel_set_led_pattern(NU54_LED_PAT_PIN_CLEAR, 4);
		emit_pin_progress("entering", entry_num, 0u, 0u, two_pass, true, "clear", NULL, NULL);
		return true;
	}

	/* sw1_to_4 == 3u (SW3 -> NU54_PIN_NEXT) */
	hal_panel_set_led_pattern(NU54_LED_PAT_PIN_KEEP, 4);
	if (res == NU54_PIN_ENTERING) {
		emit_pin_progress("entering", entry_num, (uint8_t)s_pin_entry.kept, (uint8_t)s_pin_entry.current,
				  two_pass, true, "next", NULL, NULL);
		return true;
	}

	/* res == NU54_PIN_DONE: emit kept=4 first so P02 displays ●●●● matching device_recovery_pin.c:86 */
	emit_pin_progress("entering", entry_num, NU54_PIN_LEN, 0u, two_pass, true, "next", NULL, NULL);

	if (entry_num == 1u && (virgin || two_pass) && nu54_pin_is_weak(digits, NU54_PIN_LEN)) {
		secure_zero(digits, sizeof(digits));
		hal_panel_pin_entry_cancel();
		emit_pin_progress("error", 1u, NU54_PIN_LEN, 0u, two_pass, false, "error", "PIN_WEAK", NULL);
		return true;
	}

	if (two_pass && entry_num == 1u) {
		memcpy(s_pin_first, digits, NU54_PIN_LEN + 1u);
		secure_zero(digits, sizeof(digits));
		s_pin_entry_num = 2u;
		nu54_pin_entry_start_paced(&s_pin_entry, now_ms, NU54_PIN_PRESS_MS, NU54_PIN_PACED_MS);
		hal_panel_set_led_pattern(NU54_LED_PAT_PIN_START, 4);
		emit_pin_progress("entering", 2u, 0u, 0u, true, true, "start", NULL, NULL);
		return true;
	}

	if (two_pass && memcmp(s_pin_first, digits, NU54_PIN_LEN) != 0) {
		secure_zero(digits, sizeof(digits));
		hal_panel_pin_entry_cancel();
		emit_pin_progress("error", 2u, NU54_PIN_LEN, 0u, true, false, "error", "PIN_MISMATCH", NULL);
		return true;
	}

	char pin_done[NU54_PIN_LEN + 1];
	memcpy(pin_done, digits, NU54_PIN_LEN + 1u);
	secure_zero(digits, sizeof(digits));
	hal_panel_pin_entry_cancel();
	emit_pin_progress("done", entry_num, NU54_PIN_LEN, 0u, two_pass, false, "done", NULL, pin_done);
	secure_zero(pin_done, sizeof(pin_done));
	return true;
}

void hal_panel_pin_entry_poll(void)
{
	if (!s_pin_entry_active) return;
	uint8_t entry_num = s_pin_entry_num;
	uint8_t prev_kept = (uint8_t)s_pin_entry.kept;
	bool two_pass = s_pin_entry_two_pass;
	if (nu54_pin_entry_poll(&s_pin_entry, (uint32_t)hal_clock_uptime_ms()) == NU54_PIN_TIMEOUT) {
		hal_panel_pin_entry_cancel();
		emit_pin_progress("error", entry_num, prev_kept, 0u, two_pass, false, "error", "PIN_TIMEOUT", NULL);
	}
}

/* ---- 24B 0x8c Telemetry Snapshot & Push ---- */

void hal_panel_snapshot(nu54_hw_v2_telemetry *out)
{
	if (!out) return;
	uint8_t led_mask = 0, pat_id = 0;
	nu54_hw_v2_led_telemetry(&led_mask, &pat_id);
	uint32_t wait_val = hal_panel_pin_wait_value();
	uint16_t wait_rem = (wait_val == NU54_PIN_WAIT_LOCKED || wait_val == NU54_PIN_WAIT_LOCKED_RETURNED)
				    ? 0u
				    : (uint16_t)(wait_val > 0xffffu ? 0xffffu : wait_val);
	out->device_mode = s_device_mode;
	out->sw_raw_mask = (uint8_t)(s_sw_raw_mask & NU54_SW_MASK_ALL);
	out->sw_debounced_mask = (uint8_t)(s_sw_debounced_mask & NU54_SW_MASK_ALL);
	out->sw_chord_mask = (uint8_t)(s_sw_chord_mask & NU54_SW_MASK_ALL);
	out->last_hold_ms = s_last_hold_ms;
	out->led_active_mask = (uint8_t)(led_mask & NU54_LED_MASK_ALL);
	out->led_pattern_id = pat_id <= NU54_LED_PAT_MAX ? pat_id : NU54_LED_PAT_OFF;
	out->situation_id = s_situation_id;
	out->pin_fail_count = s_pin_fail_count <= NU54_PIN_MAX_FAILURES ? s_pin_fail_count : NU54_PIN_MAX_FAILURES;
	out->pin_locked_state = hal_panel_pin_locked_state();
	out->pin_wait_rem_sec = wait_rem;
	out->ble_epoch = s_ble_epoch;
	out->progress_pct = s_progress_pct;
	out->uptime_ms = hal_clock_uptime_ms();
}

int hal_panel_encode_telemetry(uint8_t out24[NU54_HW_TELEMETRY_SIZE])
{
	nu54_hw_v2_telemetry snap;
	hal_panel_snapshot(&snap);
	return nu54_hw_v2_telemetry_encode(&snap, out24);
}

void hal_panel_emit_telemetry(void)
{
	if (!s_push_cb) return;
	nu54_hw_v2_telemetry snap;
	uint8_t frame[NU54_HW_TELEMETRY_SIZE];
	hal_panel_snapshot(&snap);
	if (nu54_hw_v2_telemetry_encode(&snap, frame) == 0) {
		s_push_cb(frame, &snap, s_push_ctx);
	}
}
