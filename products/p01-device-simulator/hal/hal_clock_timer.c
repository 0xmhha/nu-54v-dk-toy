/* Deterministic virtual monotonic & wall-clock timer + Zephyr k_work_delayable scheduler. */
#include "hal_sim.h"
#include <zephyr/kernel.h>

#include <time.h>

static uint64_t s_uptime_ms = 0;
static uint64_t s_base_wall_ms = 0;
static int64_t s_skew_sec = 0;
static struct k_work_delayable *s_work_head = NULL;

static void work_unlink(struct k_work_delayable *work)
{
	struct k_work_delayable **pp = &s_work_head;
	while (*pp) {
		if (*pp == work) {
			*pp = work->next;
			work->next = NULL;
			work->scheduled = false;
			return;
		}
		pp = &(*pp)->next;
	}
	work->scheduled = false;
	work->next = NULL;
}

void hal_clock_init(uint64_t wall_sec, uint64_t uptime_ms)
{
	if (wall_sec == 0) {
		time_t now = time(NULL);
		wall_sec = now > 0 ? (uint64_t)now : UINT64_C(1764720000);
	}
	s_base_wall_ms = wall_sec * UINT64_C(1000);
	s_uptime_ms = uptime_ms;
	s_skew_sec = 0;
	hal_clock_clear_works();
}

void hal_clock_reset_uptime(void)
{
	/* Preserve wall clock across power cycle; monotonic uptime resets to 0. */
	s_base_wall_ms = hal_clock_base_wall_sec() * UINT64_C(1000);
	s_uptime_ms = 0;
	hal_clock_clear_works();
}

uint64_t hal_clock_uptime_ms(void)
{
	return s_uptime_ms;
}

uint64_t hal_clock_base_wall_sec(void)
{
	return (s_base_wall_ms + s_uptime_ms) / UINT64_C(1000);
}

uint64_t hal_clock_now_ms(void)
{
	int64_t wall = (int64_t)(s_base_wall_ms + s_uptime_ms) + s_skew_sec * INT64_C(1000);
	return wall > 0 ? (uint64_t)wall : 0;
}

uint64_t hal_clock_now_sec(void)
{
	return hal_clock_now_ms() / UINT64_C(1000);
}

void hal_clock_set_wall_sec(uint64_t wall_sec)
{
	uint64_t target_ms = wall_sec * UINT64_C(1000);
	s_base_wall_ms = target_ms > s_uptime_ms ? (target_ms - s_uptime_ms) : 0;
}

void hal_clock_set_skew(int64_t skew_sec)
{
	s_skew_sec = skew_sec;
}

int64_t hal_clock_get_skew(void)
{
	return s_skew_sec;
}

int64_t k_uptime_get(void)
{
	return (int64_t)s_uptime_ms;
}

uint32_t k_uptime_get_32(void)
{
	return (uint32_t)s_uptime_ms;
}

void k_work_reschedule(struct k_work_delayable *work, int delay)
{
	if (!work || !work->handler) return;
	work_unlink(work);
	int64_t d = delay > 0 ? (int64_t)delay : 0;
	work->due_ms = (int64_t)s_uptime_ms + d;
	work->scheduled = true;
	work->next = s_work_head;
	s_work_head = work;
}

void k_work_cancel_delayable(struct k_work_delayable *work)
{
	if (!work) return;
	work_unlink(work);
}

void hal_clock_clear_works(void)
{
	while (s_work_head) {
		struct k_work_delayable *w = s_work_head;
		s_work_head = w->next;
		w->next = NULL;
		w->scheduled = false;
	}
}

static struct k_work_delayable *pop_earliest_due(int64_t limit_ms)
{
	struct k_work_delayable *best = NULL;
	for (struct k_work_delayable *w = s_work_head; w; w = w->next) {
		if (!w->scheduled || w->due_ms > limit_ms) continue;
		if (!best || w->due_ms < best->due_ms) best = w;
	}
	if (best) work_unlink(best);
	return best;
}

void hal_clock_pump_works(void)
{
	/* Bound iterations to prevent infinite zero-delay reschedule loops. */
	for (unsigned iter = 0; iter < 64u; ++iter) {
		struct k_work_delayable *w = pop_earliest_due((int64_t)s_uptime_ms);
		if (!w) break;
		w->handler(NULL);
	}
}

void hal_clock_advance_ms(uint64_t delta_ms)
{
	int64_t end_ms = (int64_t)(s_uptime_ms + delta_ms);
	for (unsigned iter = 0; iter < 4096u; ++iter) {
		struct k_work_delayable *w = pop_earliest_due(end_ms);
		if (!w) break;
		if (w->due_ms > (int64_t)s_uptime_ms) {
			s_uptime_ms = (uint64_t)w->due_ms;
		}
		w->handler(NULL);
	}
	s_uptime_ms = (uint64_t)end_ms;
}
