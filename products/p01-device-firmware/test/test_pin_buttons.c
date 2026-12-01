/* The light of each button during the board's PIN entry (device_recovery_pin.c): SW1 raises the
 * digit, SW2 starts again and SW3 keeps the digit, and the three look different. */
#include "device_recovery_pin.h"
#include "board_io.h"
#include "status_led.h"
#include <psa/internal_trusted_storage.h>
#include <assert.h>
#include <stdio.h>
#include <string.h>

static uint32_t milliseconds;
static const uint8_t presses[] = {0, 1, 0, 2};
static unsigned pressed;
static status_pin_t shown[16];
static unsigned shows, ends;

uint32_t k_uptime_get_32(void) {return milliseconds;}
int board_button_wait(board_button_event_t *out, int32_t timeout_ms)
{
    milliseconds += (uint32_t)timeout_ms;
    if (pressed == sizeof(presses)) return -1; /* then nothing: the entry runs out of time */
    *out = (board_button_event_t){.button = presses[pressed++], .event = NU54_BTN_CLICK};
    return 0;
}
void status_led_pin(status_pin_t what) {assert(shows < 16); shown[shows++] = what;}
void status_led_pin_end(void) {++ends;}
int psa_its_get_info(psa_storage_uid_t uid, struct psa_storage_info_t *info)
{(void)uid;info->size=33;return PSA_SUCCESS;}
int psa_its_get(psa_storage_uid_t uid, size_t offset, size_t length, void *data, size_t *used)
{(void)uid;assert(!offset && length==33);memset(data,0,length);*used=length;return PSA_SUCCESS;}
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

int main(void)
{
    assert(device_recovery_pin(false) == -1); /* not finished: nothing is stored or compared */
    const status_pin_t expected[] = {STATUS_PIN_START, STATUS_PIN_TAP, STATUS_PIN_CLEAR, STATUS_PIN_TAP, STATUS_PIN_KEEP};
    assert(shows == sizeof(expected) / sizeof(expected[0]) && !memcmp(shown, expected, sizeof(expected)) && ends == 1);
    assert(STATUS_PIN_CLEAR != STATUS_PIN_KEEP);
    puts("pin buttons ok");
    return 0;
}
