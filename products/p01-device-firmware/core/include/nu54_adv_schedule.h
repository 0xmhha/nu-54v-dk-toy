/*
 * Low-power advertising schedule for a board that waits for its next owner.
 *
 * A board without an owner (new, or after a factory reset) advertises by itself: a short fast
 * phase so a phone that is already scanning finds it at once, then a slow phase that costs little,
 * and after the total time nothing until a button starts it again.
 *
 *   start ── fast_seconds ──> slow ── until total_seconds ──> off
 *
 * Board-independent: the caller passes the uptime, so the same logic runs on the device and in
 * host tests. Intervals are in 0.625 ms units, as the Bluetooth controller takes them.
 */
#ifndef NU54_ADV_SCHEDULE_H
#define NU54_ADV_SCHEDULE_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

/* Advertising interval limits of the Bluetooth Core Specification: 20 ms and 10.24 s. */
#define NU54_ADV_INTERVAL_MIN 0x0020u
#define NU54_ADV_INTERVAL_MAX 0x4000u

typedef struct {
	uint32_t fast_seconds;  /* length of the fast phase; 0 starts slow */
	uint32_t total_seconds; /* fast and slow together; 0 never stops */
	uint16_t fast_min, fast_max;
	uint16_t slow_min, slow_max;
} nu54_adv_plan;

typedef enum {
	NU54_ADV_OFF = 0,
	NU54_ADV_FAST,
	NU54_ADV_SLOW,
} nu54_adv_phase;

typedef struct {
	nu54_adv_plan plan;
	int64_t started_ms;
	bool running;
} nu54_adv_schedule;

/* Intervals inside the specification, min not above max, the fast phase not slower than the slow
 * one, and a fast phase that fits in the total time. */
bool nu54_adv_plan_valid(const nu54_adv_plan *plan);

/* Starts (or starts again) at now_ms. Returns false and stays off for a plan that is not valid. */
bool nu54_adv_schedule_start(nu54_adv_schedule *schedule, const nu54_adv_plan *plan, int64_t now_ms);
void nu54_adv_schedule_stop(nu54_adv_schedule *schedule);

nu54_adv_phase nu54_adv_schedule_phase(const nu54_adv_schedule *schedule, int64_t now_ms);

/* The interval range of the current phase. Returns false when the schedule is off. */
bool nu54_adv_schedule_interval(const nu54_adv_schedule *schedule, int64_t now_ms, uint16_t *min, uint16_t *max);

/* Milliseconds until the phase changes, or -1 when it never does (off, or slow without an end). */
int64_t nu54_adv_schedule_wait_ms(const nu54_adv_schedule *schedule, int64_t now_ms);

/*
 * Upper estimate of the charge the plan draws in its first `seconds`, in nanoampere-hours.
 * event_nc is the charge of one advertising event in nanocoulombs, idle_na the current between
 * events in nanoamperes. Every event is counted at the shortest interval of its phase, and the
 * random delay the controller adds to each event is left out, so the real charge is lower.
 * A result too large for 64 bits is UINT64_MAX, never a wrapped small number.
 */
uint64_t nu54_adv_plan_charge_nah(const nu54_adv_plan *plan, uint32_t seconds, uint32_t event_nc, uint32_t idle_na);

/* ---- which set the board advertises ---- */

typedef enum {
	NU54_ADV_SET_NONE = 0,
	NU54_ADV_SET_PAYMENT,    /* SW4 window */
	NU54_ADV_SET_PAIRING,    /* SW3 window; carries the payment service too */
	NU54_ADV_SET_OWNER_FAST, /* owner wait, by itself */
	NU54_ADV_SET_OWNER_SLOW,
} nu54_adv_set;

typedef struct {
	unsigned connected, capacity; /* centrals connected now, and how many the board takes */
	bool pairing, payment;        /* the button windows */
	nu54_adv_phase owner_wait;    /* the owner-wait schedule at this moment */
} nu54_adv_state;

/* Nothing without a free connection slot, since advertising is connectable. Pairing wins over
 * payment, and a button window wins over the owner wait. The owner wait goes on while a slot is
 * free, also beside a connected central: one central that stays must not hide the board. */
nu54_adv_set nu54_adv_select(const nu54_adv_state *state);

/* A failed start is tried again a few times, each wait twice the one before, and then left until
 * the next event (a connection, a button, a phase change) asks again. `failures` counts the failed
 * starts in a row, from 1. Returns the wait in milliseconds, or -1 to give up. */
#define NU54_ADV_RETRY_LIMIT 5
int32_t nu54_adv_retry_delay_ms(unsigned failures);

/*
 * A board without an owner takes a central only for the installation or the owner's TLS session.
 * One that does neither is disconnected, so that centrals which merely stay connected cannot use
 * up the connection slots. idle_since_ms is when the central connected or was last seen in such
 * an exchange. Returns the milliseconds it may still stay, 0 to disconnect it now, or -1 when
 * limit_seconds is 0 (no limit).
 */
int64_t nu54_owner_wait_idle_left_ms(int64_t idle_since_ms, int64_t now_ms, uint32_t limit_seconds);

/* Whether a central is in such an exchange now. `session`: it holds the TLS session or the
 * installation, which end by their own deadlines. `display`: it confirms a pending request, which
 * ends with the session. `ticket`: it started an installation ticket; that counts only until
 * ticket_deadline_ms, since nothing else ends a ticket that is never finished. */
bool nu54_owner_wait_engaged(bool session, bool display, bool ticket, int64_t now_ms, int64_t ticket_deadline_ms);

/* What the once-a-second check does with one central. Only a board without an owner drops
 * centrals: with an owner the phone may stay connected for as long as it likes. */
typedef enum {
	NU54_IDLE_LEAVE = 0, /* nothing to do */
	NU54_IDLE_RESTART,   /* in an exchange: its idle time starts again from now */
	NU54_IDLE_DROP,      /* disconnect it */
} nu54_idle_verdict;

nu54_idle_verdict nu54_owner_wait_idle_verdict(bool owner_absent, bool engaged, int64_t idle_since_ms,
					       int64_t now_ms, uint32_t limit_seconds);

/* A board with an owner (decision 2026-12-01): a central that has not begun an exchange (the TLS
 * session, the installation or a display confirmation) within limit_seconds of connecting is
 * dropped, so that two centrals that only connect cannot hold both slots while the owner opens the
 * SW4 window. One that has begun stays as long as it likes, as the owner's phone does. RESTART
 * tells the caller to mark the central as begun. limit_seconds 0: no limit. */
nu54_idle_verdict nu54_owned_link_verdict(bool begun, bool engaged, int64_t connected_ms, int64_t now_ms,
					  uint32_t limit_seconds);

/* The name an owner's phone sees in the scan response before it connects (owner decision of
 * 2026-12-02): "NU54 " and the last six lowercase hex digits of the board's device identifier
 * (the 32 bytes of the install offer and of the status, which the app shows as the board ID's
 * end). Writes NU54_ADV_OWNER_NAME_SIZE characters, no terminator, and returns that length; with no
 * identifier it writes nothing and returns 0 (the caller then uses the common name). */
#define NU54_ADV_OWNER_NAME_SIZE 11
size_t nu54_adv_owner_name(const uint8_t device[32], char out[NU54_ADV_OWNER_NAME_SIZE]);

/* The board's state in the scan response (owner decision of 2026-12-02), as manufacturer-specific
 * data: company 0xFFFF (the test id, little-endian), 'N', '5', then flags; bit 0: SW4's window
 * (installation and registration) is open. The same on every board but for the flag. */
#define NU54_ADV_OWNER_STATE_SIZE 5
#define NU54_ADV_OWNER_STATE_WINDOW 0x01
void nu54_adv_owner_state(bool window, uint8_t out[NU54_ADV_OWNER_STATE_SIZE]);

#endif /* NU54_ADV_SCHEDULE_H */
