/* What the PIN entry tells the registering phone (device_recovery_pin.c; owner decision of
 * 2026-12-02): the entry (1 the PIN, 2 the same PIN again) and the digits kept so far, at the start,
 * after each SW3 and after SW2. Never on SW1, whose taps are the digit itself. */
#include "device_recovery_pin.h"
#include "board_io.h"
#include "status_led.h"
#include <psa/internal_trusted_storage.h>
#include <assert.h>
#include <stdio.h>
#include <string.h>

static uint32_t milliseconds;
/* SW1 taps a digit, SW2 clears, SW3 keeps. The first entry: 2, 3 (each kept), SW2, then 5 6 7 8;
 * the second entry: 5 6 7 9, which differs, so nothing is stored. */
static const uint8_t presses[] = {
	0, 0, 2, 0, 0, 0, 2, 1,
	0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 2,
	0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2,
};
static unsigned pressed;
static struct {uint8_t entry, kept;} told[32];
static unsigned tells;

uint32_t k_uptime_get_32(void) {return milliseconds;}
int board_button_wait(board_button_event_t *out, int32_t timeout_ms)
{
	(void)timeout_ms;
	milliseconds += 300;
	if (pressed == sizeof(presses)) return -1;
	*out = (board_button_event_t){.button = presses[pressed++], .event = NU54_BTN_CLICK};
	return 0;
}
void status_led_pin(status_pin_t what) {(void)what;}
void status_led_pin_end(void) {}
void status_led_pin_locked(void) {}
void status_led_locked(void) {}
int psa_its_get_info(psa_storage_uid_t uid, struct psa_storage_info_t *info)
{(void)uid;(void)info;return PSA_ERROR_DOES_NOT_EXIST;} /* no PIN yet: a registration */
int psa_its_get(psa_storage_uid_t uid, size_t offset, size_t length, void *data, size_t *used)
{(void)uid;(void)offset;(void)length;(void)data;(void)used;assert(false);return -1;}
int psa_its_set(psa_storage_uid_t uid, size_t length, const void *data, uint32_t flags)
{(void)uid;(void)length;(void)data;(void)flags;assert(false);return -1;}
int psa_generate_key(const psa_key_attributes_t *attrs, psa_key_id_t *id)
{(void)attrs;(void)id;assert(false);return -1;}
int psa_get_key_attributes(psa_key_id_t id, psa_key_attributes_t *attrs)
{(void)id;(void)attrs;assert(false);return -1;}
int psa_mac_compute(psa_key_id_t id,int alg,const uint8_t *data,size_t size,uint8_t *result,size_t output_size,size_t *used)
{(void)id;(void)alg;(void)data;(void)size;(void)result;(void)output_size;(void)used;assert(false);return -1;}
int psa_mac_verify(psa_key_id_t id,int alg,const uint8_t *data,size_t length,const uint8_t *digest,size_t size)
{(void)id;(void)alg;(void)data;(void)length;(void)digest;(void)size;assert(false);return -1;}

static void hear(uint8_t entry, uint8_t kept)
{
	assert(tells < 32);
	told[tells].entry = entry;
	told[tells++].kept = kept;
}

int main(void)
{
	device_recovery_pin_progress(hear);
	assert(device_recovery_pin(true) == -1); /* the two PINs differ: nothing is stored */
	static const uint8_t expected[][2] = {
		{1, 0}, {1, 1}, {1, 2}, {1, 0},         /* start; 2 kept; 3 kept; SW2 */
		{1, 1}, {1, 2}, {1, 3}, {1, 4},         /* 5 6 7 8 */
		{2, 0}, {2, 1}, {2, 2}, {2, 3}, {2, 4}, /* the same PIN again (it differs) */
	};
	assert(tells == sizeof(expected) / sizeof(expected[0]));
	for (unsigned i = 0; i < tells; ++i) assert(told[i].entry == expected[i][0] && told[i].kept == expected[i][1]);
	/* Nobody listening: the entry goes on as before. */
	device_recovery_pin_progress(NULL);
	tells = 0;
	pressed = 0;
	assert(device_recovery_pin(true) == -1 && tells == 0);
	puts("pin progress ok");
	return 0;
}
