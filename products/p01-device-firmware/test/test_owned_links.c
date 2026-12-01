/* Which centrals a board with an owner keeps (core/nu54_adv_schedule.h nu54_owned_link_verdict):
 * one that does not begin an exchange within the limit goes, one that began stays. */
#include "nu54_adv_schedule.h"

#include <assert.h>
#include <stdint.h>
#include <stdio.h>

int main(void)
{
	const int64_t connected = 5000;
	/* Connected and silent: kept up to the limit, dropped from it on. */
	assert(nu54_owned_link_verdict(false, false, connected, connected, 30) == NU54_IDLE_LEAVE);
	assert(nu54_owned_link_verdict(false, false, connected, connected + 29999, 30) == NU54_IDLE_LEAVE);
	assert(nu54_owned_link_verdict(false, false, connected, connected + 30000, 30) == NU54_IDLE_DROP);
	assert(nu54_owned_link_verdict(false, false, connected, INT64_MAX, 30) == NU54_IDLE_DROP);

	/* It began in time: marked once, then left alone however long it stays or idles. */
	assert(nu54_owned_link_verdict(false, true, connected, connected + 1000, 30) == NU54_IDLE_RESTART);
	assert(nu54_owned_link_verdict(true, true, connected, connected + 1000, 30) == NU54_IDLE_LEAVE);
	assert(nu54_owned_link_verdict(true, false, connected, connected + 86400000, 30) == NU54_IDLE_LEAVE);
	/* Engaged right at the limit still counts: the check sees the exchange before it drops. */
	assert(nu54_owned_link_verdict(false, true, connected, connected + 30000, 30) == NU54_IDLE_RESTART);

	/* No limit configured: nothing is dropped. A clock that went back drops nothing. */
	assert(nu54_owned_link_verdict(false, false, connected, connected + 86400000, 0) == NU54_IDLE_LEAVE);
	assert(nu54_owned_link_verdict(false, false, connected, connected - 1, 30) == NU54_IDLE_LEAVE);
	puts("owned links ok");
	return 0;
}
