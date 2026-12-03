#ifndef DEVICE_PILOT_H
#define DEVICE_PILOT_H

#include <stdbool.h>
#include <stdint.h>

#define NU54_PILOT_SERVICE_UUID_PARTS 0x41ba05a0, 0xe0dd, 0x4fd7, 0x901c, 0x4c25d5010000
#define NU54_PILOT_PROMPT_MASK UINT32_C(0x80000000)

void device_pilot_init(void);
/* True once device_pilot_init() finished NVS/install/TLS initialization (even before an owner enrolls). */
bool device_pilot_initialized(void);
void device_pilot_enrollment_window(void);
int device_pilot_install_pins(uint8_t output[64]);
bool device_pilot_recovery_window(void);
bool device_pilot_active(void);
/* A commercial board that works and has no owner: new, or after a factory reset. */
bool device_pilot_owner_absent(void);
/* The board's device identifier (SHA-256 of the vault's identity), as the install offer and the
 * status carry it. It exists from the first start, before any grant, and stays through a factory
 * reset. 0, or -1 while the vault is not readable. */
int device_pilot_device_id(uint8_t out[32]);
/* Whether SW4's window (installation and registration) is open now, for the scan response. */
bool device_pilot_window_open(void);
/* This central is in an installation (ticket or TLS), a TLS session or a display confirmation. */
struct bt_conn;
bool device_pilot_engaged(const struct bt_conn *conn);
void device_pilot_button(uint32_t prompt, bool approved);
bool device_pilot_waiting(void);
#if defined(CONFIG_NU54_SPENDING_PROFILE)
/* Main thread: PIN, then SW1 held within ten seconds, then everything of the user is erased. */
void device_pilot_button_reset(void);
#endif

#endif
