/* The spending wallet's PIN rules in core/ (decision 2026-12-01): the lock after ten wrong PINs,
 * weak PINs, and an entry that is timed from the last press. */
#include "nu54_pin_attempt.h"
#include "nu54_pin_entry.h"

#include <assert.h>
#include <stdio.h>
#include <string.h>

/* One stored count. `writes` lists every value written, in order, so the test sees that the count
 * is on flash before the comparison. */
struct disk {
	uint8_t count, writes[16];
	unsigned written, compared, fail_write;
	const char *pin;
};

static int read_count(void *context, uint8_t *count)
{
	*count = ((struct disk *)context)->count;
	return 0;
}

static int write_count(void *context, uint8_t count)
{
	struct disk *disk = context;
	if (disk->fail_write && disk->written + 1 == disk->fail_write) return -1;
	disk->writes[disk->written++] = count;
	disk->count = count;
	return 0;
}

static bool verify(void *context, const char *pin, size_t length)
{
	struct disk *disk = context;
	assert(disk->written > disk->compared); /* never a comparison before its count is written */
	++disk->compared;
	return length == 4 && !memcmp(pin, disk->pin, 4);
}

static int attempt(struct disk *disk, const char *pin, bool lockable)
{
	const nu54_pin_attempt_storage storage = {disk, read_count, write_count, verify};
	return nu54_pin_attempt_lockable(&storage, pin, 4, lockable);
}

static void test_lock_after_ten(void)
{
	struct disk disk = {.pin = "2580"};
	for (unsigned i = 1; i < NU54_PIN_LOCK_FAILURES; ++i) {
		assert(attempt(&disk, "0000", true) == NU54_PIN_WRONG && disk.count == i && !nu54_pin_locked(disk.count, true));
	}
	assert(attempt(&disk, "0000", true) == NU54_PIN_LOCKED && disk.count == NU54_PIN_LOCK_FAILURES);
	assert(nu54_pin_locked(disk.count, true));
	/* Locked: neither written nor compared again, whatever is entered. */
	const unsigned written = disk.written, compared = disk.compared;
	assert(attempt(&disk, "2580", true) == NU54_PIN_LOCKED && attempt(&disk, "0000", true) == NU54_PIN_LOCKED);
	assert(disk.written == written && disk.compared == compared && disk.count == NU54_PIN_LOCK_FAILURES);
}

static void test_right_pin_starts_over(void)
{
	struct disk disk = {.pin = "2580", .count = NU54_PIN_LOCK_FAILURES - 1};
	assert(attempt(&disk, "2580", true) == NU54_PIN_OK && disk.count == 0);
	/* The tenth was written before the comparison, then the match set it back to 0. */
	assert(disk.written == 2 && disk.writes[0] == NU54_PIN_LOCK_FAILURES && disk.writes[1] == 0);
}

static void test_no_lock_without_a_way_out(void)
{
	struct disk disk = {.pin = "2580"};
	for (unsigned i = 1; i < 30; ++i) {
		assert(attempt(&disk, "0000", false) == NU54_PIN_WRONG && disk.count == i);
		assert(!nu54_pin_locked(disk.count, false) && nu54_pin_wait_seconds(disk.count) == (i < 5 ? 0 : i == 5 ? 60 : i == 6 ? 300 : i == 7 ? 900 : 3600));
	}
	assert(attempt(&disk, "2580", false) == NU54_PIN_OK && disk.count == 0);
	disk.count = UINT8_MAX;
	assert(attempt(&disk, "0000", false) == NU54_PIN_WRONG && disk.count == UINT8_MAX); /* never wraps */
}

static void test_failed_write_compares_nothing(void)
{
	struct disk disk = {.pin = "2580", .count = 3, .fail_write = 1};
	assert(attempt(&disk, "2580", true) == NU54_PIN_LOCKED && disk.compared == 0 && disk.count == 3);
	assert(attempt(&disk, "25a0", true) == NU54_PIN_WRONG && disk.written == 0); /* not a PIN: not an attempt */
}

static void test_weak_pins(void)
{
	static const char *const weak[] = {"0000", "1111", "9999", "0123", "1234", "6789", "9876", "3210", "5432"};
	static const char *const fine[] = {"2580", "1357", "1243", "7890", "8901", "1000", "0001", "1122", "9875", "1470"};
	for (size_t i = 0; i < sizeof(weak) / sizeof(weak[0]); ++i) assert(nu54_pin_is_weak(weak[i], 4));
	for (size_t i = 0; i < sizeof(fine) / sizeof(fine[0]); ++i) assert(!nu54_pin_is_weak(fine[i], 4));
	assert(nu54_pin_is_weak("12a4", 4) && nu54_pin_is_weak("123", 3) && nu54_pin_is_weak(NULL, 4));
}

/* Taps then next for each digit, each press `step` ms after the previous one. */
static nu54_pin_result_t enter(nu54_pin_entry_t *e, const char *pin, uint32_t *t, uint32_t step, char out[5])
{
	nu54_pin_result_t r = NU54_PIN_ENTERING;
	for (const char *p = pin; *p && r == NU54_PIN_ENTERING; ++p) {
		for (int k = 0; k < *p - '0' && r == NU54_PIN_ENTERING; ++k) r = nu54_pin_entry_event(e, NU54_PIN_TAP, *t += step, out);
		if (r == NU54_PIN_ENTERING) r = nu54_pin_entry_event(e, NU54_PIN_NEXT, *t += step, out);
	}
	return r;
}

static void test_paced_entry(void)
{
	nu54_pin_entry_t e;
	char out[5];
	uint32_t t = 1000;

	/* 9999 is forty presses: three seconds apart they take two minutes of a 45 s whole-entry
	 * limit, and pass when the time runs from the last press (up to the cap). */
	nu54_pin_entry_start(&e, t);
	assert(enter(&e, "9999", &t, 3000, out) == NU54_PIN_TIMEOUT);
	t = 1000;
	nu54_pin_entry_start_paced(&e, t, NU54_PIN_PRESS_MS, 200000);
	assert(enter(&e, "9999", &t, 3000, out) == NU54_PIN_DONE && !strcmp(out, "9999"));

	/* Up to the per-press limit after the start and after each press, not a millisecond more. */
	t = 5000;
	nu54_pin_entry_start_paced(&e, t, NU54_PIN_PRESS_MS, NU54_PIN_PACED_MS);
	assert(nu54_pin_entry_poll(&e, t + NU54_PIN_PRESS_MS) == NU54_PIN_ENTERING);
	assert(nu54_pin_entry_event(&e, NU54_PIN_TAP, t += NU54_PIN_PRESS_MS, out) == NU54_PIN_ENTERING);
	assert(nu54_pin_entry_poll(&e, t + NU54_PIN_PRESS_MS) == NU54_PIN_ENTERING);
	assert(nu54_pin_entry_poll(&e, t + NU54_PIN_PRESS_MS + 1) == NU54_PIN_TIMEOUT && !e.active);
	assert(nu54_pin_entry_event(&e, NU54_PIN_NEXT, t + 1, out) == NU54_PIN_TIMEOUT);

	/* A press that comes too late ends the entry instead of counting. */
	t = 0;
	nu54_pin_entry_start_paced(&e, t, NU54_PIN_PRESS_MS, NU54_PIN_PACED_MS);
	assert(nu54_pin_entry_event(&e, NU54_PIN_TAP, NU54_PIN_PRESS_MS + 1, out) == NU54_PIN_TIMEOUT && !e.active);

	/* The cap holds however often the hand presses. */
	t = 0;
	nu54_pin_entry_start_paced(&e, t, NU54_PIN_PRESS_MS, NU54_PIN_PACED_MS);
	nu54_pin_result_t r = NU54_PIN_ENTERING;
	while (r == NU54_PIN_ENTERING && t <= NU54_PIN_PACED_MS) {
		r = nu54_pin_entry_event(&e, NU54_PIN_CLEAR, t += 1000, out);
	}
	assert(r == NU54_PIN_TIMEOUT && t == NU54_PIN_PACED_MS + 1000);

	/* Across the wrap of the millisecond clock. */
	t = 0xfffff000u;
	nu54_pin_entry_start_paced(&e, t, NU54_PIN_PRESS_MS, NU54_PIN_PACED_MS);
	assert(enter(&e, "2580", &t, 500, out) == NU54_PIN_DONE && !strcmp(out, "2580") && t < 0xfffff000u);

	/* The entry of the other profiles is as before: 45 s from the start, presses or not. */
	t = 0;
	nu54_pin_entry_start(&e, t);
	assert(e.press_ms == 0 && e.total_ms == NU54_PIN_ENTRY_MS);
	assert(nu54_pin_entry_event(&e, NU54_PIN_TAP, 44000, out) == NU54_PIN_ENTERING);
	assert(nu54_pin_entry_poll(&e, NU54_PIN_ENTRY_MS + 1) == NU54_PIN_TIMEOUT);
}

int main(void)
{
	test_lock_after_ten();
	test_right_pin_starts_over();
	test_no_lock_without_a_way_out();
	test_failed_write_compares_nothing();
	test_weak_pins();
	test_paced_entry();
	puts("pin lock ok");
	return 0;
}
