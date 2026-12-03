/* Minimal Zephyr kernel shim for host-native NU-54V-DK C-HAL simulator.
 * Backs real app/src/status_led.c with hal_clock_timer.c's deterministic delay queue.
 */
#ifndef NU54_SIM_ZEPHYR_KERNEL_H
#define NU54_SIM_ZEPHYR_KERNEL_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#ifndef ARRAY_SIZE
#define ARRAY_SIZE(a) (sizeof(a) / sizeof((a)[0]))
#endif

#define K_MSEC(ms) ((int)(ms))
#define K_NO_WAIT  0

struct k_work {
	int placeholder;
};

struct k_work_delayable {
	void (*handler)(struct k_work *work);
	int64_t due_ms;
	bool scheduled;
	struct k_work_delayable *next;
};

#define K_WORK_DELAYABLE_DEFINE(name, callback) \
	struct k_work_delayable name = { (callback), 0, false, NULL }

struct k_spinlock {
	int placeholder;
};

typedef int k_spinlock_key_t;

static inline k_spinlock_key_t k_spin_lock(struct k_spinlock *lock)
{
	(void)lock;
	return 0;
}

static inline void k_spin_unlock(struct k_spinlock *lock, k_spinlock_key_t key)
{
	(void)lock;
	(void)key;
}

int64_t k_uptime_get(void);
uint32_t k_uptime_get_32(void);
void k_work_reschedule(struct k_work_delayable *work, int delay);
void k_work_cancel_delayable(struct k_work_delayable *work);

#endif /* NU54_SIM_ZEPHYR_KERNEL_H */
