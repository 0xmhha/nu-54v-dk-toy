/* 4-SW / 4-LED live telemetry (0x8c) 24-byte codec + status_led.c / nu54_button.c integration tests. */
#include "../core/include/nu54_hw_v2.h"
#include "board_io.h"
#include "nu54_button.h"
#include "status_led.h"

#include <zephyr/kernel.h>

#include <assert.h>
#include <stdio.h>
#include <string.h>

static struct k_work_delayable *pending_work;
static int64_t fake_uptime, next_tick;
static bool led_lamps[BOARD_IO_COUNT];

int64_t k_uptime_get(void) { return fake_uptime; }
void k_work_reschedule(struct k_work_delayable *work, int delay)
{
	pending_work = work;
	next_tick = fake_uptime + delay;
}
void board_led_set(uint8_t index, bool on)
{
	if (index < BOARD_IO_COUNT) led_lamps[index] = on;
}

static void advance_ms(int ms)
{
	int64_t end = fake_uptime + ms;
	while (pending_work && next_tick <= end) {
		struct k_work_delayable *task = pending_work;
		pending_work = NULL;
		fake_uptime = next_tick;
		task->handler(NULL);
	}
	fake_uptime = end;
}

static void test_telemetry_request_codec(void)
{
	uint8_t sub = 0xff;
	uint8_t req[3] = {NU54_HW_TELEMETRY_OP, NU54_HW_TELEMETRY_SNAPSHOT, 0};
	assert(!nu54_hw_v2_telemetry_req_decode(req, 2, &sub) && sub == 0);
	req[1] = NU54_HW_TELEMETRY_SUBSCRIBE;
	assert(!nu54_hw_v2_telemetry_req_decode(req, 2, &sub) && sub == 1);
	req[1] = NU54_HW_TELEMETRY_UNSUBSCRIBE;
	assert(!nu54_hw_v2_telemetry_req_decode(req, 2, &sub) && sub == 2);
	/* Invalid sub-op, opcode, length */
	req[1] = 3;
	assert(nu54_hw_v2_telemetry_req_decode(req, 2, &sub) == -1);
	req[1] = 0;
	assert(nu54_hw_v2_telemetry_req_decode(req, 1, &sub) == -1);
	assert(nu54_hw_v2_telemetry_req_decode(req, 3, &sub) == -1);
	req[0] = 0x8d;
	assert(nu54_hw_v2_telemetry_req_decode(req, 2, &sub) == -1);
	puts("ok 0x8c telemetry request codec");
}

static void test_telemetry_24b_wire_layout(void)
{
	nu54_hw_v2_telemetry in = {
		.device_mode = NU54_DEVICE_MODE_RENTAL,
		.sw_raw_mask = NU54_SW_MASK_SW2 | NU54_SW_MASK_SW3,
		.sw_debounced_mask = NU54_SW_MASK_SW2 | NU54_SW_MASK_SW3,
		.sw_chord_mask = NU54_SW_CHORD_RESET,
		.last_hold_ms = 3250,
		.led_active_mask = NU54_LED_MASK_LED1 | NU54_LED_MASK_LED3,
		.led_pattern_id = NU54_LED_PAT_RESET_ARMED,
		.situation_id = 19,
		.pin_fail_count = 7,
		.pin_locked_state = NU54_PIN_STATE_WAIT,
		.pin_wait_rem_sec = 900,
		.ble_epoch = 0xab,
		.progress_pct = 75,
		.uptime_ms = UINT64_C(0x0102030405060708),
	};
	uint8_t frame[NU54_HW_TELEMETRY_SIZE];
	assert(!nu54_hw_v2_telemetry_encode(&in, frame));

	/* Verify exact byte-by-byte Section 3.2(6) wire offsets */
	assert(frame[0] == 0x8c);
	assert(frame[1] == 1);      /* RENTAL */
	assert(frame[2] == 0x06);   /* SW2|SW3 */
	assert(frame[3] == 0x06);
	assert(frame[4] == 0x06);
	assert(frame[5] == 0x0c && frame[6] == 0xb2); /* 3250 = 0x0cb2 BE */
	assert(frame[7] == 0x05);   /* LED1|LED3 */
	assert(frame[8] == 16);     /* P_RESET_ARMED */
	assert(frame[9] == 19);
	assert(frame[10] == 7);
	assert(frame[11] == 1);     /* WAIT */
	assert(frame[12] == 0x03 && frame[13] == 0x84); /* 900 = 0x0384 BE */
	assert(frame[14] == 0xab);
	assert(frame[15] == 75);
	for (int i = 0; i < 8; ++i) assert(frame[16 + i] == (uint8_t)(i + 1));

	nu54_hw_v2_telemetry out = {0};
	assert(!nu54_hw_v2_telemetry_decode(frame, &out));
	assert(out.device_mode == in.device_mode && out.sw_raw_mask == in.sw_raw_mask &&
	       out.sw_debounced_mask == in.sw_debounced_mask && out.sw_chord_mask == in.sw_chord_mask &&
	       out.last_hold_ms == in.last_hold_ms && out.led_active_mask == in.led_active_mask &&
	       out.led_pattern_id == in.led_pattern_id && out.situation_id == in.situation_id &&
	       out.pin_fail_count == in.pin_fail_count && out.pin_locked_state == in.pin_locked_state &&
	       out.pin_wait_rem_sec == in.pin_wait_rem_sec && out.ble_epoch == in.ble_epoch &&
	       out.progress_pct == in.progress_pct && out.uptime_ms == in.uptime_ms);

	/* Bounds rejections */
	uint8_t bad[NU54_HW_TELEMETRY_SIZE];
	memcpy(bad, frame, sizeof(bad)); bad[1] = 3;   assert(nu54_hw_v2_telemetry_decode(bad, &out) == -1);
	memcpy(bad, frame, sizeof(bad)); bad[2] = 0x10; assert(nu54_hw_v2_telemetry_decode(bad, &out) == -1);
	memcpy(bad, frame, sizeof(bad)); bad[7] = 0x80; assert(nu54_hw_v2_telemetry_decode(bad, &out) == -1);
	memcpy(bad, frame, sizeof(bad)); bad[8] = 19;  assert(nu54_hw_v2_telemetry_decode(bad, &out) == -1);
	memcpy(bad, frame, sizeof(bad)); bad[10] = 11; assert(nu54_hw_v2_telemetry_decode(bad, &out) == -1);
	memcpy(bad, frame, sizeof(bad)); bad[11] = 4;  assert(nu54_hw_v2_telemetry_decode(bad, &out) == -1);
	memcpy(bad, frame, sizeof(bad)); bad[15] = 101; assert(nu54_hw_v2_telemetry_decode(bad, &out) == -1);
	puts("ok 0x8c 24-byte fixed telemetry wire layout & bounds checks");
}

static void test_live_status_led_and_button_telemetry(void)
{
	uint8_t led_mask = 0, pat_id = 0;
	status_led_clear();
	advance_ms(10);
	nu54_hw_v2_led_telemetry(&led_mask, &pat_id);
	assert(led_mask == 0 && pat_id == NU54_LED_PAT_OFF);

	/* Waiting pattern lights all 4 LEDs then dark */
	status_led_waiting(true);
	advance_ms(0);
	nu54_hw_v2_led_telemetry(&led_mask, &pat_id);
	assert(led_mask == NU54_LED_MASK_ALL && pat_id == NU54_LED_PAT_WAITING);
	advance_ms(200);
	nu54_hw_v2_led_telemetry(&led_mask, &pat_id);
	assert(led_mask == 0 && pat_id == NU54_LED_PAT_WAITING);
	status_led_waiting(false);

	/* PIN chase lights LED1 -> LED2 -> LED3 -> LED4 individually */
	status_led_pin(STATUS_PIN_START);
	advance_ms(0);
	nu54_hw_v2_led_telemetry(&led_mask, &pat_id);
	assert(led_mask == NU54_LED_MASK_ALL && pat_id == NU54_LED_PAT_PIN_START);
	advance_ms(801 + 100);
	for (uint8_t i = 0; i < 4; ++i) {
		nu54_hw_v2_led_telemetry(&led_mask, &pat_id);
		assert(led_mask == (uint8_t)(1u << i) && pat_id == NU54_LED_PAT_PIN_CHASE);
		advance_ms(301);
	}
	status_led_pin_end();
	advance_ms(400);

	/* PIN locked & reset armed patterns */
	status_led_pin_locked();
	advance_ms(0);
	nu54_hw_v2_led_telemetry(&led_mask, &pat_id);
	assert(led_mask == NU54_LED_MASK_ALL && pat_id == NU54_LED_PAT_PIN_LOCKED);
	status_led_clear();
	status_led_reset_armed(true);
	advance_ms(0);
	nu54_hw_v2_led_telemetry(&led_mask, &pat_id);
	assert(led_mask == NU54_LED_MASK_ALL && pat_id == NU54_LED_PAT_RESET_ARMED);

	/* Feed live telemetry frame with SW2+SW3 reset chord */
	nu54_chord_t chord = {0};
	assert(nu54_chord_tick(&chord, true, 1000) == NU54_BTN_NONE);
	assert(nu54_chord_tick(&chord, true, 1000 + NU54_CHORD_MS) == NU54_BTN_CHORD);
	nu54_hw_v2_telemetry snap = {
		.device_mode = NU54_DEVICE_MODE_PERSONAL,
		.sw_raw_mask = NU54_SW_CHORD_RESET,
		.sw_debounced_mask = NU54_SW_CHORD_RESET,
		.sw_chord_mask = NU54_SW_CHORD_RESET,
		.last_hold_ms = NU54_CHORD_MS,
		.led_active_mask = led_mask,
		.led_pattern_id = pat_id,
		.pin_fail_count = 0,
		.pin_locked_state = NU54_PIN_STATE_OK,
		.uptime_ms = (uint64_t)fake_uptime,
	};
	uint8_t frame[NU54_HW_TELEMETRY_SIZE];
	nu54_hw_v2_telemetry back = {0};
	assert(!nu54_hw_v2_telemetry_encode(&snap, frame) && !nu54_hw_v2_telemetry_decode(frame, &back));
	assert(back.sw_chord_mask == NU54_SW_CHORD_RESET && back.led_pattern_id == NU54_LED_PAT_RESET_ARMED);
	puts("ok live status_led + button chord telemetry integration");
}

static unsigned telemetry_cb_hits;
static void telemetry_cb_spy(void)
{
	++telemetry_cb_hits;
}

static void test_led_telemetry_callback_notifications(void)
{
	status_led_clear();
	advance_ms(10);
	telemetry_cb_hits = 0;
	nu54_hw_v2_led_set_telemetry_cb(telemetry_cb_spy);

	status_led_waiting(true);
	assert(telemetry_cb_hits >= 1u);
	unsigned before_tick = telemetry_cb_hits;
	advance_ms(0);
	assert(telemetry_cb_hits > before_tick);
	unsigned after_on = telemetry_cb_hits;
	advance_ms(200);
	assert(telemetry_cb_hits > after_on);

	status_led_clear();
	advance_ms(10);
	nu54_hw_v2_led_set_telemetry_cb(NULL);
	unsigned stopped = telemetry_cb_hits;
	status_led_waiting(true);
	advance_ms(200);
	assert(telemetry_cb_hits == stopped);
	status_led_clear();
	advance_ms(10);
	puts("ok status_led telemetry push callback notifications & unsubscribe");
}

int main(void)
{
	test_telemetry_request_codec();
	test_telemetry_24b_wire_layout();
	test_live_status_led_and_button_telemetry();
	test_led_telemetry_callback_notifications();
	puts("hw telemetry: all passed");
	return 0;
}
