#ifndef DEVICE_RECOVERY_PIN_H
#define DEVICE_RECOVERY_PIN_H

#include <stdbool.h>
#include <stdint.h>

/* Main thread only, after the user opens the board's local recovery window. */
int device_recovery_pin(bool virgin);
/* Who hears the PIN entry's progress: the entry (1 the PIN, 2 the same PIN again when it is set)
 * and how many digits are kept so far (0 at the start and after SW2, then 1..4). Once per press
 * that changes it; never a digit, nor the taps on the digit being entered. NULL: nobody. */
typedef void (*device_pin_progress)(uint8_t entry, uint8_t kept);
void device_recovery_pin_progress(device_pin_progress observer);
typedef bool (*device_pin_guard)(void *context, bool local_input, uint32_t input_prompt);
int device_recovery_pin_guarded(bool virgin, device_pin_guard guard, void *context);

typedef enum {
	NU54_PIN_ERR_NONE = 0x00,
	NU54_PIN_ERR_WRONG = 0x01,
	NU54_PIN_ERR_WAIT = 0x02,
	NU54_PIN_ERR_LOCKED = 0x03,
	NU54_PIN_ERR_WEAK = 0x04,
	NU54_PIN_ERR_MISMATCH = 0x05,
	NU54_PIN_ERR_TIMEOUT = 0x06,
} nu54_pin_err_t;

#if defined(CONFIG_NU54_SPENDING_PROFILE)
/* Typed reason for the most recent PIN verification/change failure (Contract A). */
nu54_pin_err_t device_recovery_pin_last_error(void);
/* Seconds until the PIN may be entered again; 0 when it may. Negative when unreadable. One of the
 * two values below when the PIN is locked for good (ten wrong ones in a row, nu54_pin_locked). */
int32_t device_recovery_pin_wait(void);
/* Current consecutive wrong PIN failure count (0..10); 0 when no PIN record exists yet. */
uint8_t device_recovery_pin_fail_count(void);
#define DEVICE_PIN_LOCKED INT32_MAX
#define DEVICE_PIN_LOCKED_RETURNED (INT32_MAX - 1) /* and the board signed the return since */
#define DEVICE_PIN_IS_LOCKED(wait) ((wait) >= DEVICE_PIN_LOCKED_RETURNED)
/* A locked board signed the return to its fixed address: from now on the button reset needs no
 * PIN. Fails on a board that is not locked. */
int device_recovery_pin_mark_returned(void);
/* Takes a new PIN, twice, and keeps it in place of the old one. Only right after the old PIN
 * matched in the same action (the count is 0 then); a weak PIN (nu54_pin_is_weak) is refused. */
int device_recovery_pin_replace(device_pin_guard guard, void *context);
int device_recovery_pin_erase(void);
#endif

#endif
