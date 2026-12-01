/* Put in front of board_host.c by CMakeLists.txt: what the pilot's account requests of the seed need there
 * (device_pilot.c spending_accounts, CONFIG_NU54_SPENDING_HD). */
#ifndef ORDER_FLOW_SEED_BOARD_H
#define ORDER_FLOW_SEED_BOARD_H

#include <stdint.h>

#include "device_spending_hd.h"

static inline uint32_t sys_get_be32(const uint8_t *in)
{
	return (uint32_t)in[0] << 24 | (uint32_t)in[1] << 16 | (uint32_t)in[2] << 8 | in[3];
}

#endif
