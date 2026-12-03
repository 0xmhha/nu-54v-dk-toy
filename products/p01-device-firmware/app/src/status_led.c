#include "status_led.h"

#include <zephyr/kernel.h>

#include "board_io.h"
#include "nu54_hw_v2.h"

/* A pattern is pairs of on and off times in milliseconds. */
typedef struct {
	const uint16_t *steps;
	uint8_t count; /* number of on/off pairs */
	bool repeat;
} pattern_t;

#define PATTERN(name, rep, ...)                                                                                        \
	static const uint16_t name##_steps[] = {__VA_ARGS__};                                                          \
	static const pattern_t name = {name##_steps, ARRAY_SIZE(name##_steps) / 2, rep}

PATTERN(P_MODE, true, 100, 1900);
PATTERN(P_PAIRING, true, 100, 150, 100, 1650);
PATTERN(P_LOCATE, false, 400, 650, 400, 650, 400, 650, 400, 650);
PATTERN(P_BONDED, false, 1000, 0);
PATTERN(P_WAITING, true, 200, 200);
PATTERN(P_SIGNED, true, 500, 500);
PATTERN(P_APPROVED, false, 2000, 0);
PATTERN(P_FAILED, false, 100, 150, 100, 150, 100, 0);
PATTERN(P_PIN_START, false, 300, 200, 300, 0);
PATTERN(P_PIN_TAP, false, 80, 0);
PATTERN(P_PIN_KEEP, false, 500, 0);
PATTERN(P_PIN_CLEAR, false, 80, 200, 300, 0);
PATTERN(P_PRESSED, false, 600, 0);
PATTERN(P_LOCKED, false, 60, 100, 60, 100, 60, 100, 60, 100, 60, 0);
PATTERN(P_PIN_LOCKED, false, 1000, 300, 1000, 300, 1000, 0);
PATTERN(P_RESET_ARMED, true, 80, 80);
PATTERN(P_RESET_DONE, false, 1500, 300, 1500, 0);
/* While the PIN is entered: one LED at a time, LED1 to LED4 and round again, 0.3 s each (1.2 s a
 * round; owner decision of 2026-12-02). The PIN's own lights play over it with all four. */
PATTERN(P_PIN_CHASE, true, 300, 0);

#define SIGNED_MS 30000

static bool mode, pairing, waiting, signed_wait, pin_active, reset_armed;
static int64_t signed_until;
static const pattern_t *oneshot; /* plays over the ongoing pattern, then ends */
static const pattern_t *playing;
static uint8_t step; /* index of the half-step (on, off, on, off, ...) */
static uint8_t chase; /* the LED P_PIN_CHASE lights next */
static uint8_t active_led_mask;
static nu54_hw_v2_led_cb_t led_telemetry_cb;
static uint8_t last_notified_mask;
static uint8_t last_notified_pat;

static uint8_t pattern_id_of(const pattern_t *p)
{
	if (!p) return NU54_LED_PAT_OFF;
	if (p == &P_MODE) return NU54_LED_PAT_MODE;
	if (p == &P_PAIRING) return NU54_LED_PAT_PAIRING;
	if (p == &P_LOCATE) return NU54_LED_PAT_LOCATE;
	if (p == &P_BONDED) return NU54_LED_PAT_BONDED;
	if (p == &P_WAITING) return NU54_LED_PAT_WAITING;
	if (p == &P_SIGNED) return NU54_LED_PAT_SIGNED;
	if (p == &P_APPROVED) return NU54_LED_PAT_APPROVED;
	if (p == &P_FAILED) return NU54_LED_PAT_FAILED;
	if (p == &P_PIN_START) return NU54_LED_PAT_PIN_START;
	if (p == &P_PIN_TAP) return NU54_LED_PAT_PIN_TAP;
	if (p == &P_PIN_KEEP) return NU54_LED_PAT_PIN_KEEP;
	if (p == &P_PIN_CLEAR) return NU54_LED_PAT_PIN_CLEAR;
	if (p == &P_PRESSED) return NU54_LED_PAT_PRESSED;
	if (p == &P_LOCKED) return NU54_LED_PAT_LOCKED;
	if (p == &P_PIN_LOCKED) return NU54_LED_PAT_PIN_LOCKED;
	if (p == &P_RESET_ARMED) return NU54_LED_PAT_RESET_ARMED;
	if (p == &P_RESET_DONE) return NU54_LED_PAT_RESET_DONE;
	if (p == &P_PIN_CHASE) return NU54_LED_PAT_PIN_CHASE;
	return NU54_LED_PAT_OFF;
}

static void tick(struct k_work *w);
static K_WORK_DELAYABLE_DEFINE(tick_work, tick);
static struct k_spinlock lock; /* callers are the session work queue and the main loop */

/* Must be called with `lock` held. Returns callback to invoke AFTER unlocking if LED state changed. */
static nu54_hw_v2_led_cb_t check_telemetry_locked(void)
{
	uint8_t pat = pattern_id_of(playing);
	if (active_led_mask == last_notified_mask && pat == last_notified_pat) return NULL;
	last_notified_mask = active_led_mask;
	last_notified_pat = pat;
	return led_telemetry_cb;
}

static void lamp(bool on)
{
	active_led_mask = on ? NU54_LED_MASK_ALL : 0u;
	for (uint8_t i = 0; i < BOARD_IO_COUNT; i++) {
		board_led_set(i, on);
	}
}

/* The ongoing indication, by priority; NULL is dark. */
static const pattern_t *ongoing(void)
{
	if (pin_active) {
		return &P_PIN_CHASE;
	}
	if (reset_armed) {
		return &P_RESET_ARMED;
	}
	if (waiting) {
		return &P_WAITING;
	}
	if (signed_wait && k_uptime_get() < signed_until) {
		return &P_SIGNED;
	}
	signed_wait = false;
	if (pairing) {
		return &P_PAIRING;
	}
	return mode ? &P_MODE : NULL;
}

/* Starts the pattern that should show now, from its first step. */
static void restart(void)
{
	playing = oneshot ? oneshot : ongoing();
	step = 0;
	k_work_reschedule(&tick_work, K_NO_WAIT);
}

static void tick(struct k_work *w)
{
	(void)w;
	k_spinlock_key_t key = k_spin_lock(&lock);
	if (playing && step >= 2 * playing->count) {
		if (playing->repeat) {
#if defined(CONFIG_NU54_SPENDING_PROFILE)
			playing = ongoing(); /* the signed pattern ends by itself */
#endif
			step = 0;
		} else {
			oneshot = NULL; /* a one-off ends: hand back to the ongoing pattern */
			playing = ongoing();
			step = 0;
		}
	}
	if (!playing) {
		lamp(false);
		nu54_hw_v2_led_cb_t cb = check_telemetry_locked();
		k_spin_unlock(&lock, key);
		if (cb) cb();
		return;
	}
	bool on = (step % 2) == 0;
	uint16_t ms = playing->steps[step];
	step++;
	if (playing == &P_PIN_CHASE) {
		/* One LED on, the others dark; its off half (0 ms) changes nothing. */
		if (on) {
			active_led_mask = (uint8_t)(1u << chase);
			for (uint8_t i = 0; i < BOARD_IO_COUNT; i++) board_led_set(i, i == chase);
			chase = (uint8_t)((chase + 1) % BOARD_IO_COUNT);
		}
	} else {
		lamp(on && ms > 0);
	}
	nu54_hw_v2_led_cb_t cb = check_telemetry_locked();
	k_spin_unlock(&lock, key);
	if (cb) cb();
	k_work_reschedule(&tick_work, K_MSEC(ms > 0 ? ms : 1));
}

static void set(bool *flag, bool value)
{
	k_spinlock_key_t key = k_spin_lock(&lock);
	if (*flag != value) {
		*flag = value;
		if (value && oneshot == &P_LOCATE) oneshot = NULL;
		if (!oneshot) {
			restart();
		}
	}
	nu54_hw_v2_led_cb_t cb = check_telemetry_locked();
	k_spin_unlock(&lock, key);
	if (cb) cb();
}

static void play(const pattern_t *p)
{
	k_spinlock_key_t key = k_spin_lock(&lock);
	oneshot = p;
	restart();
	nu54_hw_v2_led_cb_t cb = check_telemetry_locked();
	k_spin_unlock(&lock, key);
	if (cb) cb();
}

bool status_led_locate(bool start)
{
	k_spinlock_key_t key = k_spin_lock(&lock);
	bool accepted = !start || (!pin_active && !waiting && !pairing && !mode &&
				  !oneshot && !ongoing());
	if (start && accepted) {
		oneshot = &P_LOCATE;
		restart();
	} else if (!start && oneshot == &P_LOCATE) {
		oneshot = NULL;
		restart();
	}
	nu54_hw_v2_led_cb_t cb = check_telemetry_locked();
	k_spin_unlock(&lock, key);
	if (cb) cb();
	return accepted;
}

void status_led_mode(bool on)
{
	set(&mode, on);
}

void status_led_pairing(bool on)
{
	set(&pairing, on);
}

void status_led_paired(bool ok)
{
	play(ok ? &P_BONDED : &P_FAILED);
}

void status_led_waiting(bool on)
{
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	if (on) { /* a new request: the last result must not come back after it */
		k_spinlock_key_t key = k_spin_lock(&lock);
		signed_wait = false;
		k_spin_unlock(&lock, key);
	}
#endif
	set(&waiting, on);
}

void status_led_event(nu54_event_t event)
{
	if (event == NU54_EVENT_SIGNED) {
		k_spinlock_key_t key = k_spin_lock(&lock);
		signed_wait = true;
		signed_until = k_uptime_get() + SIGNED_MS;
		k_spin_unlock(&lock, key);
		set(&waiting, false);
		play(NULL); /* show the slow blinking now */
	} else if (event == NU54_EVENT_REFUSED) {
		k_spinlock_key_t key = k_spin_lock(&lock);
		signed_wait = false;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
		/* The PIN wait or lock is the reason of this refusal and has its own pattern. */
		if (oneshot == &P_LOCKED || oneshot == &P_PIN_LOCKED) {
			k_spin_unlock(&lock, key);
			return;
		}
#endif
		k_spin_unlock(&lock, key);
		play(&P_FAILED);
	}
}

void status_led_outcome(bool approved)
{
	k_spinlock_key_t key = k_spin_lock(&lock);
	signed_wait = false;
	k_spin_unlock(&lock, key);
	play(approved ? &P_APPROVED : &P_FAILED);
}

void status_led_new_session(void)
{
	k_spinlock_key_t key = k_spin_lock(&lock);
	signed_wait = false;
	oneshot = NULL;
	restart();
	nu54_hw_v2_led_cb_t cb = check_telemetry_locked();
	k_spin_unlock(&lock, key);
	if (cb) cb();
}

void status_led_clear(void)
{
	k_spinlock_key_t key = k_spin_lock(&lock);
	mode = pairing = waiting = signed_wait = pin_active = reset_armed = false;
	oneshot = NULL;
	restart();
	nu54_hw_v2_led_cb_t cb = check_telemetry_locked();
	k_spin_unlock(&lock, key);
	if (cb) cb();
}

void status_led_idle(void)
{
	k_spinlock_key_t key = k_spin_lock(&lock);
	mode = waiting = signed_wait = false;
	if (!oneshot) {
		restart();
	}
	nu54_hw_v2_led_cb_t cb = check_telemetry_locked();
	k_spin_unlock(&lock, key);
	if (cb) cb();
}

void status_led_pin(status_pin_t what)
{
	k_spinlock_key_t key = k_spin_lock(&lock);
	pin_active = true;
	if (what == STATUS_PIN_START) chase = 0; /* each entry's round starts at LED1 */
	k_spin_unlock(&lock, key);
	play(what == STATUS_PIN_START ? &P_PIN_START : what == STATUS_PIN_TAP ? &P_PIN_TAP :
	     what == STATUS_PIN_CLEAR ? &P_PIN_CLEAR : &P_PIN_KEEP);
}

void status_led_pin_end(void)
{
	set(&pin_active, false);
}

void status_led_pressed(void)
{
	play(&P_PRESSED);
}

void status_led_locked(void)
{
	play(&P_LOCKED);
}

void status_led_pin_locked(void)
{
	play(&P_PIN_LOCKED);
}

void status_led_reset_armed(bool on)
{
	set(&reset_armed, on);
}

void status_led_reset_done(void)
{
	play(&P_RESET_DONE);
}

void nu54_hw_v2_led_telemetry(uint8_t *led_mask, uint8_t *pattern_id)
{
	k_spinlock_key_t key = k_spin_lock(&lock);
	if (led_mask) *led_mask = active_led_mask;
	if (pattern_id) *pattern_id = pattern_id_of(playing);
	k_spin_unlock(&lock, key);
}

void nu54_hw_v2_led_set_telemetry_cb(nu54_hw_v2_led_cb_t cb)
{
	k_spinlock_key_t key = k_spin_lock(&lock);
	led_telemetry_cb = cb;
	last_notified_mask = active_led_mask;
	last_notified_pat = pattern_id_of(playing);
	k_spin_unlock(&lock, key);
}
