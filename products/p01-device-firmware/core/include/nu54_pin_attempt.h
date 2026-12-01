#ifndef NU54_PIN_ATTEMPT_H
#define NU54_PIN_ATTEMPT_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#define NU54_PIN_ATTEMPT_LIMIT 5

enum { NU54_PIN_OK, NU54_PIN_WRONG, NU54_PIN_LOCKED };

typedef struct {
	void *context;
	int (*read_count)(void *context, uint8_t *count);
	int (*write_count)(void *context, uint8_t count);
	bool (*verify)(void *context, const char *pin, size_t length);
} nu54_pin_attempt_storage;

bool nu54_pin_is_local_format(const char *pin, size_t length);
int nu54_pin_attempt(const nu54_pin_attempt_storage *storage, const char *pin, size_t length);

/* Waiting instead of a lock: the board key has no backup, so nobody may make the balance
 * unreachable by entering wrong PINs. `failures` is the stored count. */
uint32_t nu54_pin_wait_seconds(uint8_t failures);
/* Same durable-before-compare rule as nu54_pin_attempt, without the permanent lock. The caller
 * has already checked that the wait is over. */
int nu54_pin_attempt_waited(const nu54_pin_attempt_storage *storage, const char *pin, size_t length);

/* Spending wallet (decision 2026-12-01): the waits above stay before the tenth wrong PIN in a
 * row, and the tenth locks the PIN for good. A locked board takes no PIN any more; it can still
 * send what it holds to the return address fixed at registration and be reset. `lockable`: the
 * board holds that return address. Without it a lock would leave the balance with no way out,
 * so such a board keeps waiting (nu54_pin_wait_seconds) instead. */
#define NU54_PIN_LOCK_FAILURES 10
bool nu54_pin_locked(uint8_t failures, bool lockable);
/* nu54_pin_attempt_waited with the lock: LOCKED without a comparison once locked, and LOCKED for
 * the wrong PIN that locks. The count is still durable before the comparison and 0 after a match. */
int nu54_pin_attempt_lockable(const nu54_pin_attempt_storage *storage, const char *pin, size_t length, bool lockable);

/* A PIN that is easy to guess: all digits the same (0000) or a run up or down by one (1234,
 * 9876). Refused when a PIN is set or changed; a PIN set before this rule keeps working. */
bool nu54_pin_is_weak(const char *pin, size_t length);

#endif
