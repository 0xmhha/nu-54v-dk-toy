/*
 * P01 payment signer firmware (week-7 development build).
 *
 * Boot: load the stored setup and start the payment link (device_setup.c), then run the key
 * self-test when the device holds a key.
 * Buttons: long-press SW4 enters payment mode (advertising), long-press SW3 pairing mode (a new
 * bond for the phone app or operator tool), SW1 approves and SW2 rejects a payment waiting on
 * the device. While the session asks for the PIN the buttons enter it instead
 * (core/nu54_pin_entry.h: SW1 taps a digit, SW3 keeps it, SW2 starts again; the lamp flashes for
 * each, app/src/status_led.h). LEDs: LED1 payment mode, LED2 waiting for the button, LED3
 * approved, LED4 refused or failed. Every step is logged on the VCOM console.
 */
#include <zephyr/kernel.h>
#include <zephyr/logging/log.h>

#include <string.h>

#include "board_io.h"
#include "device_key.h"
#include "device_pilot.h"
#if defined(CONFIG_NU54_HW_V2)
int device_pilot_hw_v2_boot_check(void);
#endif
#include "device_update.h"
#if defined(CONFIG_NU54_HD_RECOVERY)
#include "device_hd.h"
#endif
#include "pay_link.h"
#include "status_led.h"
#include "nu54_keccak.h"
#include "nu54_pin_entry.h"
#include "nu54_protocol.h"
#include "nu54_sig.h"

LOG_MODULE_REGISTER(nu54_signer, LOG_LEVEL_INF);

static void log_hex(const char *what, const uint8_t *b, size_t n)
{
	char s[2 * 65 + 1];
	for (size_t i = 0; i < n && i < 65; i++) {
		static const char d[] = "0123456789abcdef";
		s[2 * i] = d[b[i] >> 4];
		s[2 * i + 1] = d[b[i] & 15];
	}
	s[2 * (n < 65 ? n : 65)] = 0;
	LOG_INF("%s 0x%s", what, s);
}

/* Device key self-test: sign a fixed digest, finish (low-s, v) and recover our own address. */
static void key_self_test(const uint8_t address[20])
{
	static const char probe[] = "nu54 device key self-test";
	uint8_t digest[32], rs[64], sig[65], back[20];
	nu54_keccak256((const uint8_t *)probe, sizeof(probe) - 1, digest);
	int st = device_key_sign(digest, rs);
	if (st != 0) {
		LOG_ERR("key self-test: sign failed (%d)", st);
		return;
	}
	if (nu54_sig_finish(digest, rs, address, sig) != NU54_SIG_OK || nu54_sig_recover(digest, sig, 65, back) != NU54_SIG_OK ||
	    memcmp(back, address, 20) != 0) {
		LOG_ERR("key self-test: signature does not recover to the device address");
		return;
	}
	log_hex("key self-test digest", digest, 32);
	log_hex("key self-test signature", sig, 65);
}

/* The lamp acknowledges each button: a tap flashes short, keeping a digit flashes long. */
static void pin_feedback(bool tap)
{
	status_led_pin(tap ? STATUS_PIN_TAP : STATUS_PIN_KEEP);
}

static uint32_t pin_prompt;

static void hand_over(const char *pin)
{
	status_led_pin_end();
	pay_link_pin(pin_prompt, pin, pin ? NU54_PIN_LEN : 0);
}

/* A button while the PIN is asked for. Never logs the digits. */
static void pin_button(nu54_pin_entry_t *e, const board_button_event_t *ev)
{
	char pin[NU54_PIN_LEN + 1];
	nu54_pin_event_t pe;

	if (ev->event != NU54_BTN_CLICK || ev->button == 3) {
		return;
	}
	pe = ev->button == 0 ? NU54_PIN_TAP : ev->button == 2 ? NU54_PIN_NEXT : NU54_PIN_CLEAR;
	switch (nu54_pin_entry_event(e, pe, k_uptime_get_32(), pin)) {
	case NU54_PIN_DONE:
		hand_over(pin);
		memset(pin, 0, sizeof(pin));
		break;
	case NU54_PIN_TIMEOUT:
		hand_over(NULL);
		break;
	default:
		if (pe != NU54_PIN_CLEAR) {
			pin_feedback(pe == NU54_PIN_TAP);
		} else {
			status_led_pin(STATUS_PIN_START); /* starting again looks like starting */
		}
	}
}

static void sync_pin_prompt(nu54_pin_entry_t *entry)
{
	uint32_t wanted = pay_link_pin_prompt();
	if (pin_prompt == wanted) return;
	pin_prompt = wanted;
	if (entry->active) {
		nu54_pin_entry_stop(entry);
		status_led_pin_end();
	}
	if (wanted) {
		nu54_pin_entry_start(entry, k_uptime_get_32());
		LOG_INF("enter the PIN: SW1 taps a digit, SW3 keeps it, SW2 starts again");
		status_led_pin(STATUS_PIN_START);
	}
}

int main(void)
{
	static nu54_pin_entry_t pin_entry;
	uint8_t address[20];

	LOG_INF("nu54 signer, protocol v%d, %d reason codes", NU54_PROTOCOL_VERSION, NU54_REASON_COUNT);
	if (board_io_init() != 0) {
		return 0;
	}
	if (IS_ENABLED(CONFIG_NU54_COUNTED_UPDATE) && board_update_chord()) {
		k_msleep(50);
		if (board_update_chord()) device_update_maintenance();
	}
#if defined(CONFIG_NU54_HW_V2)
	/* Fail-closed crash-safe wipe recovery (0x5575) BEFORE initializing BLE or accepting connections. */
	if (device_pilot_hw_v2_boot_check() < 0) {
		LOG_ERR("hw v2 boot check failed closed: pending wipe incomplete; BLE disabled");
		while (true) {
			k_msleep(1000);
		}
	}
#endif
	int st = pay_link_init();
	if (st != 0) {
		LOG_ERR("payment link unavailable (%d)", st);
		return 0;
	}
	if (IS_ENABLED(CONFIG_NU54_COUNTED_UPDATE) && device_update_boot_healthy() != 0) {
		LOG_ERR("trial image remains unconfirmed");
		return 0;
	}
	if (pay_link_address(address)) {
		log_hex("device address", address, 20);
		key_self_test(address);
	}
	/* Week-7 development mapping (design 3): SW4 long press enters payment mode, SW1 approves,
	 * SW2 rejects. The final layout comes with the PIN LED guidance design. */
	LOG_INF("ready: long-press SW4 for payment mode, SW3 for pairing; SW1 approves, SW2 rejects");
	/* A commercial board without an owner (new, or restarted by a factory reset) gets ready for
	 * the next one by itself. The enrollment window and every approval stay on the buttons. */
	if (IS_ENABLED(CONFIG_NU54_OWNER_WAIT_ADV) && device_pilot_owner_absent() && pay_link_owner_wait(true) != 0) {
		LOG_WRN("owner wait unavailable: hold SW4 to advertise");
	}

	while (true) {
		board_button_event_t ev;
		sync_pin_prompt(&pin_entry);
		if (pin_entry.active && nu54_pin_entry_poll(&pin_entry, k_uptime_get_32()) == NU54_PIN_TIMEOUT) {
			hand_over(NULL);
			continue;
		}
		/* Poll while the session waits for the renter, so the PIN entry starts as soon as the
		 * session asks for it (right after the approve button) and a timeout or a closed
		 * session is noticed. */
		if (board_button_wait(&ev, pin_prompt || pin_entry.active || pay_link_waiting() ? 250 : -1) != 0) {
			continue;
		}
		sync_pin_prompt(&pin_entry);
#if defined(CONFIG_NU54_HD_RECOVERY)
		if (ev.button == 2 && ev.event == NU54_BTN_LONG && device_hd_physical(ev.prompt)) continue;
#endif
		if (IS_ENABLED(CONFIG_NU54_PILOT_TLS) && (ev.prompt & NU54_PILOT_PROMPT_MASK)) {
			if (ev.event == NU54_BTN_CLICK && ev.button <= 1) {
				/* Registers the first owner, and then stops the owner wait itself. */
				device_pilot_button(ev.prompt, ev.button == 0);
			}
			continue;
		}
		if (pin_entry.active && ev.prompt == pin_prompt) {
			pin_button(&pin_entry, &ev);
			continue;
		}
		if (pin_prompt) continue;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
		if (ev.event == NU54_BTN_CHORD) {
			if (!ev.prompt && !pin_entry.active && !pay_link_waiting() && !device_pilot_waiting())
				device_pilot_button_reset();
			continue;
		}
#endif
		LOG_INF("SW%u %s", ev.button + 1, ev.event == NU54_BTN_CLICK ? "click" : "long press");
		if (ev.button == 3 && ev.event == NU54_BTN_LONG) {
			status_led_clear();
			if (IS_ENABLED(CONFIG_NU54_PILOT_TLS)) device_pilot_enrollment_window();
			pay_link_payment_mode(120);
			/* Without an owner the button also starts the owner wait again after it ended. */
			if (IS_ENABLED(CONFIG_NU54_OWNER_WAIT_ADV) && device_pilot_owner_absent()) (void)pay_link_owner_wait(true);
		} else if (ev.button == 2 && ev.event == NU54_BTN_LONG) {
			if (IS_ENABLED(CONFIG_NU54_PILOT_TLS) && device_pilot_active()) {
				if (device_pilot_recovery_window()) pay_link_payment_mode(120);
			} else {
				pay_link_pairing_mode(120); /* LE limited discovery stays under the 180 s the GAP allows */
			}
		} else if (ev.button == 0 && ev.event == NU54_BTN_CLICK) {
			pay_link_button(ev.prompt, 1);
		} else if (ev.button == 1 && ev.event == NU54_BTN_CLICK) {
			pay_link_button(ev.prompt, 0);
		} else if (ev.button <= 1) {
			LOG_WRN("SW%u was held: approve and reject need a short press", ev.button + 1);
		}
	}
	return 0;
}
