/*
 * GPIO handling for LEDs and buttons.
 *
 * Buttons: press interrupt -> 30 ms debounce work -> while held, a 50 ms poll
 * reads the level, detects the release and the long press through nu54_button
 * (core/) -> event queue read by the application thread. The release is polled
 * rather than taken from a both-edge interrupt: on this SoC the GPIO driver
 * emulates both-edge with SENSE toggling, and in testing the release callback
 * did not arrive reliably.
 * The buttons sit on two GPIO ports (SW4 is P0.04, the others P1.x), so the
 * interrupt handler matches both the port and the pin.
 */
#include "board_io.h"
#include "nu54_hw_v2.h"

#include <errno.h>
#include <zephyr/drivers/gpio.h>
#include <zephyr/kernel.h>
#include <zephyr/logging/log.h>
#include <zephyr/sys/atomic.h>

LOG_MODULE_REGISTER(board_io, LOG_LEVEL_INF);

#define DEBOUNCE_MS 30
#define HOLD_POLL_MS 50

static const struct gpio_dt_spec leds[BOARD_IO_COUNT] = {
	GPIO_DT_SPEC_GET(DT_ALIAS(led0), gpios),
	GPIO_DT_SPEC_GET(DT_ALIAS(led1), gpios),
	GPIO_DT_SPEC_GET(DT_ALIAS(led2), gpios),
	GPIO_DT_SPEC_GET(DT_ALIAS(led3), gpios),
};

static const struct gpio_dt_spec buttons[BOARD_IO_COUNT] = {
	GPIO_DT_SPEC_GET(DT_ALIAS(sw0), gpios),
	GPIO_DT_SPEC_GET(DT_ALIAS(sw1), gpios),
	GPIO_DT_SPEC_GET(DT_ALIAS(sw2), gpios),
	GPIO_DT_SPEC_GET(DT_ALIAS(sw3), gpios),
};

static struct gpio_callback button_cb[BOARD_IO_COUNT];
static struct k_work_delayable debounce[BOARD_IO_COUNT];
static struct k_work_delayable hold_poll;
static nu54_button_t state[BOARD_IO_COUNT];
#if defined(CONFIG_NU54_SPENDING_PROFILE)
static nu54_chord_t reset_chord; /* SW2 and SW3 together */
#endif
static atomic_t debounce_pending;
static atomic_t current_prompt, edge_prompt[BOARD_IO_COUNT];
static uint32_t gesture_prompt[BOARD_IO_COUNT];
static atomic_t hw_sw_debounced_mask, hw_sw_chord_mask, hw_sw_last_hold_ms;
static struct k_spinlock sw_cb_lock;
static board_io_telemetry_cb_t sw_telemetry_cb;

static void notify_sw_telemetry(void)
{
	k_spinlock_key_t key = k_spin_lock(&sw_cb_lock);
	board_io_telemetry_cb_t cb = sw_telemetry_cb;
	k_spin_unlock(&sw_cb_lock, key);
	if (cb) {
		cb();
	}
}

K_MSGQ_DEFINE(button_events, sizeof(board_button_event_t), 8, 4);

static void post(uint8_t i, nu54_button_event_t ev)
{
	if (ev == NU54_BTN_NONE) {
		return;
	}
	board_button_event_t msg = {.button = i, .event = ev, .prompt = gesture_prompt[i]};
	if (k_msgq_put(&button_events, &msg, K_NO_WAIT) != 0) {
		LOG_WRN("button event dropped (queue full)");
	}
}

static void hold_poll_fn(struct k_work *work)
{
	ARG_UNUSED(work);
	bool any_held = false;
	uint32_t now = k_uptime_get_32();
	atomic_val_t prev_debounced = atomic_get(&hw_sw_debounced_mask);
	atomic_val_t prev_chord = atomic_get(&hw_sw_chord_mask);

#if defined(CONFIG_NU54_SPENDING_PROFILE)
	bool both = state[1].pressed && state[2].pressed && gpio_pin_get_dt(&buttons[1]) > 0 &&
		    gpio_pin_get_dt(&buttons[2]) > 0;
	if (both) {
		/* The pair means only the reset gesture, never a rejection or the recovery window. */
		nu54_button_suppress(&state[1]);
		nu54_button_suppress(&state[2]);
		atomic_set(&hw_sw_chord_mask, NU54_SW_CHORD_RESET);
	} else {
		atomic_set(&hw_sw_chord_mask, 0);
	}
	nu54_button_event_t chord = nu54_chord_tick(&reset_chord, both, now);
	if (chord != NU54_BTN_NONE) {
		gesture_prompt[1] |= gesture_prompt[2]; /* a press begun during an approval stays tied to it */
		post(1, chord);
	}
#endif

	uint8_t debounced = 0;
	uint32_t max_hold = 0;
	for (uint8_t i = 0; i < BOARD_IO_COUNT; i++) {
		if (!state[i].pressed) {
			continue;
		}
		if (gpio_pin_get_dt(&buttons[i]) > 0) {
			uint32_t held = now - state[i].pressed_at;
			if (held > max_hold) max_hold = held;
			debounced |= (uint8_t)(1u << i);
			post(i, nu54_button_tick(&state[i], now));
			any_held = true;
		} else {
			uint32_t held = now - state[i].pressed_at;
			if (held > max_hold) max_hold = held;
			post(i, nu54_button_update(&state[i], false, now));
		}
	}
	atomic_set(&hw_sw_debounced_mask, debounced);
	if (max_hold > 0) {
		atomic_set(&hw_sw_last_hold_ms, (atomic_val_t)(max_hold > UINT16_MAX ? UINT16_MAX : max_hold));
	}
	if ((atomic_val_t)debounced != prev_debounced || atomic_get(&hw_sw_chord_mask) != prev_chord) {
		notify_sw_telemetry();
	}
	if (any_held) {
		k_work_schedule(&hold_poll, K_MSEC(HOLD_POLL_MS));
	}
}

static void debounce_fn(struct k_work *work)
{
	struct k_work_delayable *dw = k_work_delayable_from_work(work);

	for (uint8_t i = 0; i < BOARD_IO_COUNT; i++) {
		if (dw != &debounce[i]) {
			continue;
		}
		atomic_clear_bit(&debounce_pending, i);
		/* Count the press only if the button is still down after the debounce. */
		if (gpio_pin_get_dt(&buttons[i]) > 0 && !state[i].pressed) {
			gesture_prompt[i] = (uint32_t)atomic_get(&edge_prompt[i]);
			nu54_button_update(&state[i], true, k_uptime_get_32());
			atomic_or(&hw_sw_debounced_mask, (atomic_val_t)(1u << i));
			notify_sw_telemetry();
			k_work_schedule(&hold_poll, K_MSEC(HOLD_POLL_MS));
		}
		return;
	}
}

static void button_isr(const struct device *port, struct gpio_callback *cb, uint32_t pins)
{
	ARG_UNUSED(cb);
	for (uint8_t i = 0; i < BOARD_IO_COUNT; i++) {
		if (buttons[i].port != port || !(pins & BIT(buttons[i].pin))) {
			continue;
		}
		/* One debounce per burst of edges: chatter does not count twice. */
		if (!atomic_test_and_set_bit(&debounce_pending, i)) {
			atomic_set(&edge_prompt[i], atomic_get(&current_prompt));
			k_work_schedule(&debounce[i], K_MSEC(DEBOUNCE_MS));
		}
	}
}

int board_io_init(void)
{
	k_work_init_delayable(&hold_poll, hold_poll_fn);

	for (uint8_t i = 0; i < BOARD_IO_COUNT; i++) {
		if (!gpio_is_ready_dt(&leds[i]) || !gpio_is_ready_dt(&buttons[i])) {
			LOG_ERR("GPIO for LED%u or SW%u not ready", i + 1, i + 1);
			return -ENODEV;
		}
		int err = gpio_pin_configure_dt(&leds[i], GPIO_OUTPUT_INACTIVE);
		err = err ? err : gpio_pin_configure_dt(&buttons[i], GPIO_INPUT);
		err = err ? err : gpio_pin_interrupt_configure_dt(&buttons[i], GPIO_INT_EDGE_TO_ACTIVE);
		if (err) {
			LOG_ERR("SW%u/LED%u configure failed (%d)", i + 1, i + 1, err);
			return err;
		}
		nu54_button_reset(&state[i]);
		k_work_init_delayable(&debounce[i], debounce_fn);
		gpio_init_callback(&button_cb[i], button_isr, BIT(buttons[i].pin));
		gpio_add_callback(buttons[i].port, &button_cb[i]);
		LOG_INF("LED%u %s pin %u, SW%u %s pin %u", i + 1, leds[i].port->name, leds[i].pin, i + 1,
			buttons[i].port->name, buttons[i].pin);
	}
	return 0;
}

bool board_update_chord(void)
{
	return gpio_pin_get_dt(&buttons[0]) > 0 && gpio_pin_get_dt(&buttons[1]) > 0;
}

void board_led_set(uint8_t led, bool on)
{
	if (led < BOARD_IO_COUNT) {
		gpio_pin_set_dt(&leds[led], on);
	}
}

void board_led_toggle(uint8_t led)
{
	if (led < BOARD_IO_COUNT) {
		gpio_pin_toggle_dt(&leds[led]);
	}
}

void board_io_set_prompt(uint32_t prompt)
{
	atomic_set(&current_prompt, (atomic_val_t)prompt);
}

int board_button_wait(board_button_event_t *out, int32_t timeout_ms)
{
	return k_msgq_get(&button_events, out, timeout_ms < 0 ? K_FOREVER : K_MSEC(timeout_ms));
}

void nu54_hw_v2_sw_telemetry(uint8_t *raw_mask, uint8_t *debounced_mask, uint8_t *chord_mask, uint16_t *last_hold_ms)
{
	uint8_t raw = 0;
	for (uint8_t i = 0; i < BOARD_IO_COUNT; i++) {
		if (gpio_pin_get_dt(&buttons[i]) > 0) raw |= (uint8_t)(1u << i);
	}
	if (raw_mask) *raw_mask = raw;
	if (debounced_mask) *debounced_mask = (uint8_t)(atomic_get(&hw_sw_debounced_mask) & NU54_SW_MASK_ALL);
	if (chord_mask) *chord_mask = (uint8_t)(atomic_get(&hw_sw_chord_mask) & NU54_SW_MASK_ALL);
	if (last_hold_ms) *last_hold_ms = (uint16_t)atomic_get(&hw_sw_last_hold_ms);
}

void nu54_hw_v2_sw_set_telemetry_cb(board_io_telemetry_cb_t cb)
{
	k_spinlock_key_t key = k_spin_lock(&sw_cb_lock);
	sw_telemetry_cb = cb;
	k_spin_unlock(&sw_cb_lock, key);
}
