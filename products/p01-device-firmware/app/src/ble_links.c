#include "ble_links.h"
#include "ble_link_epoch.h"
#include "device_pilot.h"

#include <errno.h>
#include <string.h>

#include <psa/crypto.h>
#include <zephyr/bluetooth/bluetooth.h>
#include <zephyr/bluetooth/conn.h>
#include <zephyr/bluetooth/gatt.h>
#include <zephyr/bluetooth/uuid.h>
#include <zephyr/kernel.h>
#include <zephyr/logging/log.h>
#include <zephyr/settings/settings.h>

#include "nu54_adv_schedule.h"
#include "nu54_frame.h"
#include "nu54_protocol.h"
#include "status_led.h"

LOG_MODULE_REGISTER(ble_links, LOG_LEVEL_INF);

#define FRAGMENT_MAX BLE_LINKS_FRAGMENT_MAX
#define LINK_MAX CONFIG_BT_MAX_CONN

/* One connected central. Changed on Bluetooth threads under the lock; read with link_conn(). */
typedef struct {
	struct bt_conn *conn;
	uint64_t epoch;
	uint8_t tx_sequence; /* send side only (session work queue) */
#if defined(CONFIG_NU54_OWNER_WAIT_ADV)
	int64_t idle_since; /* owner wait: connected, or last seen in an installation or TLS exchange */
	bool begun;         /* seen in such an exchange since it connected */
#endif
} link_t;

static link_t links[LINK_MAX];
static uint64_t next_link_epoch;
static struct k_spinlock links_lock;
static const ble_links_handlers_t *handlers;

static int link_of(const struct bt_conn *conn)
{
	k_spinlock_key_t key = k_spin_lock(&links_lock);
	int found = -1;
	for (int i = 0; i < LINK_MAX && found < 0; i++) {
		found = links[i].conn == conn ? i : -1;
	}
	k_spin_unlock(&links_lock, key);
	return found;
}

/* A reference to link i's connection, or NULL; the caller unrefs it. */
static struct bt_conn *link_conn(int i)
{
	if (i < 0 || i >= LINK_MAX) {
		return NULL;
	}
	k_spinlock_key_t key = k_spin_lock(&links_lock);
	struct bt_conn *c = links[i].conn ? bt_conn_ref(links[i].conn) : NULL;
	k_spin_unlock(&links_lock, key);
	return c;
}

static struct bt_conn *capture_link(int i, uint64_t expected_epoch, uint64_t *epoch, uint8_t *sequence)
{
	if (i < 0 || i >= LINK_MAX) return NULL;
	k_spinlock_key_t key = k_spin_lock(&links_lock);
	link_t *link = &links[i];
	struct bt_conn *conn = NULL;
	if (link->conn && (!expected_epoch || ble_link_epoch_matches(link->epoch, expected_epoch))) {
		conn = bt_conn_ref(link->conn);
		*epoch = link->epoch;
		if (sequence) *sequence = link->tx_sequence;
	}
	k_spin_unlock(&links_lock, key);
	return conn;
}

bool ble_links_connection_matches(int i, uint64_t expected_epoch)
{
	if (i < 0 || i >= LINK_MAX || !expected_epoch) return false;
	k_spinlock_key_t key = k_spin_lock(&links_lock);
	bool result = links[i].conn && ble_link_epoch_matches(links[i].epoch, expected_epoch);
	k_spin_unlock(&links_lock, key);
	return result;
}

/* ---------------------------------------------------------------- GATT */

/* One more expansion step, so the generated UUID parts become five macro arguments. */
#define UUID128(...) BT_UUID_128_ENCODE(__VA_ARGS__)

static const struct bt_uuid_128 svc_uuid = BT_UUID_INIT_128(UUID128(NU54_GATT_SERVICE_UUID_PARTS));
static const struct bt_uuid_128 rx_uuid = BT_UUID_INIT_128(UUID128(NU54_GATT_RX_UUID_PARTS));
static const struct bt_uuid_128 tx_uuid = BT_UUID_INIT_128(UUID128(NU54_GATT_TX_UUID_PARTS));

static ssize_t rx_write(struct bt_conn *conn, const struct bt_gatt_attr *attr, const void *buf, uint16_t len, uint16_t offset,
			uint8_t flags)
{
	int i = link_of(conn);
	(void)attr;
	(void)flags;
	if (i < 0 || offset != 0 || len > FRAGMENT_MAX) {
		return BT_GATT_ERR(BT_ATT_ERR_INVALID_ATTRIBUTE_LEN);
	}
	k_spinlock_key_t key = k_spin_lock(&links_lock);
	uint64_t epoch = links[i].conn == conn ? links[i].epoch : 0;
	k_spin_unlock(&links_lock, key);
	if (!epoch || handlers->fragment(i, epoch, buf, len) != 0) {
		return BT_GATT_ERR(BT_ATT_ERR_INSUFFICIENT_RESOURCES);
	}
	return len;
}

/* The CCC callback does not say which central; listening() asks per connection when it matters. */
static void ccc_changed(const struct bt_gatt_attr *attr, uint16_t value)
{
	(void)attr;
	LOG_DBG("notifications %s", value == BT_GATT_CCC_NOTIFY ? "on" : "off");
}

BT_GATT_SERVICE_DEFINE(pay_svc, BT_GATT_PRIMARY_SERVICE(&svc_uuid),
		       BT_GATT_CHARACTERISTIC(&rx_uuid.uuid, BT_GATT_CHRC_WRITE | BT_GATT_CHRC_WRITE_WITHOUT_RESP, BT_GATT_PERM_WRITE,
					      NULL, rx_write, NULL),
		       BT_GATT_CHARACTERISTIC(&tx_uuid.uuid, BT_GATT_CHRC_NOTIFY, BT_GATT_PERM_NONE, NULL, NULL, NULL),
		       BT_GATT_CCC(ccc_changed, BT_GATT_PERM_READ | BT_GATT_PERM_WRITE));

bool ble_links_rental_peer(int i, uint64_t expected_epoch, uint8_t peer[BLE_RENTAL_PEER_SIZE])
{
	uint64_t epoch;
	struct bt_conn *conn = expected_epoch ? capture_link(i, expected_epoch, &epoch, NULL) : NULL;
	if (!conn) return false;

	struct bt_conn_info info;
	bool ok = bt_conn_get_info(conn, &info) == 0 && info.type == BT_CONN_TYPE_LE &&
		  info.le.dst && info.security.level >= BT_SECURITY_L4 && (info.security.flags & BT_SECURITY_FLAG_SC);
	if (ok) {
		peer[0] = info.le.dst->type;
		memcpy(peer + 1, info.le.dst->a.val, sizeof(info.le.dst->a.val));
	}
	bt_conn_unref(conn);
	return ok;
}

bool ble_links_listening(int i)
{
	struct bt_conn *c = link_conn(i);
	bool on = c && bt_gatt_is_subscribed(c, &pay_svc.attrs[4], BT_GATT_CCC_NOTIFY);
	if (c) {
		bt_conn_unref(c);
	}
	return on;
}

/*
 * Two advertising sets (payment-protocol.md 3). Both a passive scanner (the advertising packet
 * only) and an active one (also the scan response) must find the device and learn what it is,
 * so whatever a central filters on sits in the advertising packet itself.
 *
 * Payment mode is for the one kiosk paying now: no discoverable flag, no name, no appearance,
 * only the payment service UUID the kiosk filters on, so generic scanners and OS settings have
 * nothing to show.
 *
 * Pairing mode is for the renter finding the device: LE Limited Discoverable (a short,
 * button-opened window), the service UUID and the name. The 31-byte packet holds the flags (3),
 * the 128-bit UUID (18) and the first 8 characters of the name as the Shortened Local Name (10);
 * the scan response adds the complete name and the appearance.
 */
#define SHORT_NAME_LEN 8
BUILD_ASSERT(sizeof(CONFIG_BT_DEVICE_NAME) - 1 >= SHORT_NAME_LEN, "the shortened name is a prefix of the name");

static const struct bt_data ad_payment[] = {
	BT_DATA_BYTES(BT_DATA_FLAGS, BT_LE_AD_NO_BREDR),
	BT_DATA_BYTES(BT_DATA_UUID128_ALL, UUID128(NU54_GATT_SERVICE_UUID_PARTS)),
};
static const struct bt_data ad_pairing[] = {
	BT_DATA_BYTES(BT_DATA_FLAGS, (BT_LE_AD_LIMITED | BT_LE_AD_NO_BREDR)),
	BT_DATA_BYTES(BT_DATA_UUID128_ALL, UUID128(NU54_GATT_SERVICE_UUID_PARTS)),
	BT_DATA(BT_DATA_NAME_SHORTENED, CONFIG_BT_DEVICE_NAME, SHORT_NAME_LEN),
};
static const struct bt_data sd_pairing[] = {
	BT_DATA(BT_DATA_NAME_COMPLETE, CONFIG_BT_DEVICE_NAME, sizeof(CONFIG_BT_DEVICE_NAME) - 1),
	BT_DATA_BYTES(BT_DATA_GAP_APPEARANCE, (CONFIG_BT_DEVICE_APPEARANCE & 0xff), (CONFIG_BT_DEVICE_APPEARANCE >> 8)),
};
/* A legacy scan response holds 31 bytes: the name with its length and type, the appearance (4). */
BUILD_ASSERT(sizeof(CONFIG_BT_DEVICE_NAME) - 1 + 2 + 4 <= 31, "the scan response exceeds 31 bytes");
BUILD_ASSERT(CONFIG_BT_DEVICE_APPEARANCE != 0, "the scan response names an appearance");

bool ble_links_bonded(int i, bool need_passkey)
{
	struct bt_conn *c = link_conn(i);
	struct bt_conn_info info;
	bool ok = false;

	if (c && bt_conn_get_info(c, &info) == 0) {
		ok = info.security.level >= (need_passkey ? BT_SECURITY_L4 : BT_SECURITY_L2) && (info.security.flags & BT_SECURITY_FLAG_SC);
	}
	if (c) {
		bt_conn_unref(c);
	}
	return ok;
}

/* ---------------------------------------------------------------- advertising and modes */

static bool payment_mode;
static bool pairing_mode;
static uint32_t pairing_passkey;

static void mode_end(struct k_work *w);
static K_WORK_DELAYABLE_DEFINE(mode_timer, mode_end);
static void pairing_end(struct k_work *w);
static K_WORK_DELAYABLE_DEFINE(pairing_timer, pairing_end);

/* The scan response of the owner's sets: the board's own name (nu54_adv_owner_name) or, without its
 * identifier, the common name, and the common appearance. Built when the set starts. */
static char owner_name[MAX(NU54_ADV_OWNER_NAME_SIZE, sizeof(CONFIG_BT_DEVICE_NAME) - 1)];
static uint8_t owner_state[NU54_ADV_OWNER_STATE_SIZE]; /* nu54_adv_owner_state: SW4's window */
static struct bt_data sd_owner[] = {
	{.type = BT_DATA_NAME_COMPLETE, .data_len = 0, .data = (const uint8_t *)owner_name},
	BT_DATA_BYTES(BT_DATA_GAP_APPEARANCE, (CONFIG_BT_DEVICE_APPEARANCE & 0xff), (CONFIG_BT_DEVICE_APPEARANCE >> 8)),
	{.type = BT_DATA_MANUFACTURER_DATA, .data_len = sizeof(owner_state), .data = owner_state},
};
BUILD_ASSERT(sizeof(owner_name) + 2 + 4 + sizeof(owner_state) + 2 <= 31, "the owner's scan response exceeds 31 bytes");

static void owner_scan_response(void)
{
	uint8_t device[32];
	/* Only the pilot TLS build has a board identity to name; the others keep the common name. */
	size_t length = !IS_ENABLED(CONFIG_NU54_PILOT_TLS) || device_pilot_device_id(device) ? 0 :
			nu54_adv_owner_name(device, owner_name);
	if (!length) {
		length = sizeof(CONFIG_BT_DEVICE_NAME) - 1;
		memcpy(owner_name, CONFIG_BT_DEVICE_NAME, length);
	}
	sd_owner[0].data_len = (uint8_t)length;
	/* Current at every start, and refreshed immediately via ble_links_refresh_owner_adv()
	 * when SW4's enrollment window opens or closes early (e.g. install completion, SW3). */
	nu54_adv_owner_state(IS_ENABLED(CONFIG_NU54_PILOT_TLS) && device_pilot_window_open(), owner_state);
}

static const struct bt_data ad_pilot[] = {
	BT_DATA_BYTES(BT_DATA_FLAGS, BT_LE_AD_GENERAL | BT_LE_AD_NO_BREDR),
	BT_DATA_BYTES(BT_DATA_UUID128_ALL, UUID128(NU54_PILOT_SERVICE_UUID_PARTS)),
};

/* The Bluetooth threads (connections), the system work queue (timers) and the main thread
 * (buttons) all change what is advertised. The lock makes one of them at a time decide and act,
 * and guards the set on air, the two button modes and the count of failed starts.
 *
 * The holder waits inside the lock for the controller to answer a start or a stop. The system
 * work queue may wait for the lock at that moment, so the host must not need that queue to send
 * the command: it has to send from its own thread. */
BUILD_ASSERT(IS_ENABLED(CONFIG_BT_TX_PROCESSOR_THREAD),
	     "advertising is started under a lock the system work queue also takes");
static K_MUTEX_DEFINE(adv_lock);
static nu54_adv_set advertising; /* the set on air */
static unsigned adv_failures;    /* failed starts in a row */
static void adv_retry(struct k_work *w);
static K_WORK_DELAYABLE_DEFINE(adv_retry_work, adv_retry);

static void set_mode(bool *mode, bool on)
{
	k_mutex_lock(&adv_lock, K_FOREVER);
	*mode = on;
	k_mutex_unlock(&adv_lock);
}

/* Owner wait: the schedule a board without an owner advertises on by itself. The start and the
 * end come from other threads than the Bluetooth callbacks that read it. */
#if defined(CONFIG_NU54_OWNER_WAIT_ADV)
BUILD_ASSERT(CONFIG_NU54_OWNER_WAIT_TOTAL_SECONDS == 0 ||
	     CONFIG_NU54_OWNER_WAIT_FAST_SECONDS <= CONFIG_NU54_OWNER_WAIT_TOTAL_SECONDS,
	     "the fast phase is part of the total time");
static nu54_adv_schedule owner_wait;
static bool owner_absent; /* set by ble_links_owner_wait; stays when the schedule ends by itself */
static void owner_wait_turn(struct k_work *w);
static K_WORK_DELAYABLE_DEFINE(owner_wait_timer, owner_wait_turn);
static void idle_guard(struct k_work *w);
static K_WORK_DELAYABLE_DEFINE(idle_guard_work, idle_guard);
#endif

/* The phase of the owner wait now and its interval range. */
static nu54_adv_phase owner_wait_phase(uint16_t *min, uint16_t *max)
{
#if defined(CONFIG_NU54_OWNER_WAIT_ADV)
	const int64_t now = k_uptime_get();
	k_spinlock_key_t key = k_spin_lock(&links_lock);
	nu54_adv_phase phase = nu54_adv_schedule_phase(&owner_wait, now);
	(void)nu54_adv_schedule_interval(&owner_wait, now, min, max);
	k_spin_unlock(&links_lock, key);
	return phase;
#else
	(void)min;
	(void)max;
	return NU54_ADV_OFF;
#endif
}

static bool owner_set_on_air(nu54_adv_set set)
{
	return set == NU54_ADV_SET_OWNER_FAST || set == NU54_ADV_SET_OWNER_SLOW ||
	       (set != NU54_ADV_SET_NONE && IS_ENABLED(CONFIG_NU54_PILOT_TLS) && device_pilot_active());
}

static int start_set(nu54_adv_set set, uint16_t owner_min, uint16_t owner_max)
{
	const bool owner = set == NU54_ADV_SET_OWNER_FAST || set == NU54_ADV_SET_OWNER_SLOW;
	if (owner_set_on_air(set)) owner_scan_response();
	if (owner)
		/* General discoverable and connectable, like the button window, at the schedule's interval. */
		return bt_le_adv_start(BT_LE_ADV_PARAM(BT_LE_ADV_OPT_CONN, owner_min, owner_max, NULL), ad_pilot,
				       ARRAY_SIZE(ad_pilot), sd_owner, ARRAY_SIZE(sd_owner));
	if (IS_ENABLED(CONFIG_NU54_PILOT_TLS) && device_pilot_active())
		return bt_le_adv_start(BT_LE_ADV_CONN_FAST_1, ad_pilot, ARRAY_SIZE(ad_pilot), sd_owner, ARRAY_SIZE(sd_owner));
	return set == NU54_ADV_SET_PAIRING
		       ? bt_le_adv_start(BT_LE_ADV_CONN_FAST_1, ad_pairing, ARRAY_SIZE(ad_pairing), sd_pairing, ARRAY_SIZE(sd_pairing))
		       : bt_le_adv_start(BT_LE_ADV_CONN_FAST_1, ad_payment, ARRAY_SIZE(ad_payment), NULL, 0);
}

/* Advertises the set core/nu54_adv_schedule.h selects; a change of set restarts advertising.
 * `connected`: a new connection just ended the connectable advertising that was on air.
 * `again`: this is a retry of a failed start. Any other call begins a new series of retries. */
static int advertise_as(bool connected, bool again)
{
	nu54_adv_state state = {.capacity = LINK_MAX};
	for (int i = 0; i < LINK_MAX; i++) {
		struct bt_conn *c = link_conn(i);
		if (c) {
			state.connected++;
			bt_conn_unref(c);
		}
	}
	uint16_t owner_min = 0, owner_max = 0;
	int err = 0;
	k_mutex_lock(&adv_lock, K_FOREVER);
	if (connected) advertising = NU54_ADV_SET_NONE;
	if (!again) adv_failures = 0;
	state.pairing = pairing_mode;
	state.payment = payment_mode;
	state.owner_wait = owner_wait_phase(&owner_min, &owner_max);
	const nu54_adv_set want = nu54_adv_select(&state);
	if (want != advertising) {
		(void)bt_le_adv_stop();
		advertising = NU54_ADV_SET_NONE;
		if (want != NU54_ADV_SET_NONE) {
			err = start_set(want, owner_min, owner_max);
			if (err == -EALREADY) {
				/* The controller advertises a set this module lost track of. On air it may be
				 * another set than the wanted one, so stop it and start once more. */
				(void)bt_le_adv_stop();
				err = start_set(want, owner_min, owner_max);
			}
		}
		if (!err && want != NU54_ADV_SET_NONE) {
			advertising = want;
			LOG_INF("advertising for %s", want == NU54_ADV_SET_PAIRING ? "pairing" :
				want == NU54_ADV_SET_PAYMENT ? "payment" :
				want == NU54_ADV_SET_OWNER_FAST ? "the next owner (fast)" : "the next owner (slow)");
		}
	}
	if (!err) adv_failures = 0;
	const int32_t retry = err ? nu54_adv_retry_delay_ms(++adv_failures) : -1;
	k_mutex_unlock(&adv_lock);
	/* A start can fail for a moment, as right after a disconnection while the stack still holds
	 * the connection. Without a retry the board would stay silent until the next event. */
	if (retry >= 0) k_work_reschedule(&adv_retry_work, K_MSEC(retry));
	else if (err) LOG_ERR("advertising failed (%d): waiting for the next event", err);
	return err;
}

static int advertise(void)
{
	return advertise_as(false, false);
}

static void adv_retry(struct k_work *w)
{
	(void)w;
	(void)advertise_as(false, true);
}

int ble_links_refresh_owner_adv(void)
{
	int err = 0;
	bool need_restart = false;

	k_mutex_lock(&adv_lock, K_FOREVER);
	if (owner_set_on_air(advertising)) {
		owner_scan_response();
		err = bt_le_adv_update_data(ad_pilot, ARRAY_SIZE(ad_pilot), sd_owner, ARRAY_SIZE(sd_owner));
		if (err) {
			/* Controller rejected live update (e.g. -EAGAIN if a connection just stopped
			 * advertising); force advertise() to re-sync or schedule retries. */
			advertising = NU54_ADV_SET_NONE;
			need_restart = true;
		}
	}
	k_mutex_unlock(&adv_lock);
	if (need_restart) {
		err = advertise();
	}
	return err;
}

#if defined(CONFIG_NU54_OWNER_WAIT_ADV)
/* The schedule started, ended or changed phase: advertise at the interval of now, or stop. */
static void owner_wait_turn(struct k_work *w)
{
	(void)w;
	const int64_t now = k_uptime_get();
	k_spinlock_key_t key = k_spin_lock(&links_lock);
	bool ended = owner_wait.running && nu54_adv_schedule_phase(&owner_wait, now) == NU54_ADV_OFF;
	int64_t wait = nu54_adv_schedule_wait_ms(&owner_wait, now);
	if (ended) nu54_adv_schedule_stop(&owner_wait);
	k_spin_unlock(&links_lock, key);
	if (ended) LOG_INF("owner wait ended: hold SW4 to advertise again");
	(void)advertise(); /* a failed start is retried by advertise_as */
	if (wait >= 0) k_work_reschedule(&owner_wait_timer, K_MSEC(wait));
}

/* A board without an owner drops a central that neither installs nor opens the owner's TLS session,
 * and one with an owner a central that began nothing since it connected (core/nu54_adv_schedule.h).
 * It looks once a second while there is such a central. */
static void idle_guard(struct k_work *w)
{
	(void)w;
	const int64_t now = k_uptime_get();
	bool watching = false;
	for (int i = 0; i < LINK_MAX; i++) {
		k_spinlock_key_t key = k_spin_lock(&links_lock);
		const bool absent = owner_absent, begun = links[i].begun;
		struct bt_conn *c = links[i].conn && (absent || !begun) ? bt_conn_ref(links[i].conn) : NULL;
		int64_t since = links[i].idle_since;
		k_spin_unlock(&links_lock, key);
		if (!c) continue;
		const bool engaged = device_pilot_engaged(c);
		const nu54_idle_verdict verdict = absent ?
			nu54_owner_wait_idle_verdict(true, engaged, since, now, CONFIG_NU54_OWNER_WAIT_IDLE_SECONDS) :
			nu54_owned_link_verdict(begun, engaged, since, now, CONFIG_NU54_OWNED_LINK_START_SECONDS);
		/* Without an owner every central is watched; with one only those that began nothing yet. */
		watching = watching || (absent ? CONFIG_NU54_OWNER_WAIT_IDLE_SECONDS > 0 :
					 CONFIG_NU54_OWNED_LINK_START_SECONDS > 0 && verdict != NU54_IDLE_RESTART);
		switch (verdict) {
		case NU54_IDLE_RESTART:
			key = k_spin_lock(&links_lock);
			if (links[i].conn == c) {
				if (absent) links[i].idle_since = now;
				links[i].begun = true;
			}
			k_spin_unlock(&links_lock, key);
			break;
		case NU54_IDLE_DROP:
			LOG_INF("link %d: no installation or owner session, disconnecting", i);
			(void)bt_conn_disconnect(c, BT_HCI_ERR_REMOTE_USER_TERM_CONN);
			break;
		default:
			break;
		}
		bt_conn_unref(c);
	}
	/* Scheduled, not rescheduled, here and where a central connects: a check that is already
	 * waiting keeps its time, so centrals that connect more often than once a second cannot put
	 * it off for ever. */
	if (watching) k_work_schedule(&idle_guard_work, K_SECONDS(1));
}
#endif

int ble_links_owner_wait(bool on)
{
#if defined(CONFIG_NU54_OWNER_WAIT_ADV)
	static const nu54_adv_plan plan = {
		.fast_seconds = CONFIG_NU54_OWNER_WAIT_FAST_SECONDS,
		.total_seconds = CONFIG_NU54_OWNER_WAIT_TOTAL_SECONDS,
		.fast_min = CONFIG_NU54_OWNER_WAIT_FAST_INTERVAL_MIN,
		.fast_max = CONFIG_NU54_OWNER_WAIT_FAST_INTERVAL_MAX,
		.slow_min = CONFIG_NU54_OWNER_WAIT_SLOW_INTERVAL_MIN,
		.slow_max = CONFIG_NU54_OWNER_WAIT_SLOW_INTERVAL_MAX,
	};
	bool running = false;
	const int64_t now = k_uptime_get();
	k_spinlock_key_t key = k_spin_lock(&links_lock);
	if (on) running = nu54_adv_schedule_start(&owner_wait, &plan, now);
	else nu54_adv_schedule_stop(&owner_wait);
	if (on && !owner_absent) {
		/* A central that was already there gets the whole time from now. */
		for (int i = 0; i < LINK_MAX; i++) links[i].idle_since = now;
	}
	owner_absent = on;
	k_spin_unlock(&links_lock, key);
	if (on ? CONFIG_NU54_OWNER_WAIT_IDLE_SECONDS > 0 : CONFIG_NU54_OWNED_LINK_START_SECONDS > 0)
		k_work_schedule(&idle_guard_work, K_SECONDS(1));
	if (on && !running) return -EINVAL;
	if (on) LOG_INF("owner wait: advertising for the next owner");
	/* The timer advertises the first phase and follows the later ones. */
	k_work_reschedule(&owner_wait_timer, K_NO_WAIT);
	return 0;
#else
	return on ? -ENOTSUP : 0;
#endif
}

/* A mode ended: advertise what is left, or stop. */
static void stop_advertising_if_idle(void)
{
	advertise();
}

static void mode_end(struct k_work *w)
{
	(void)w;
	set_mode(&payment_mode, false);
	stop_advertising_if_idle();
	status_led_mode(false);
	LOG_INF("payment mode ended");
}

static void pairing_end(struct k_work *w)
{
	(void)w;
	set_mode(&pairing_mode, false);
	stop_advertising_if_idle();
	status_led_pairing(false);
	LOG_INF("pairing mode ended");
}

int ble_links_payment_mode(uint32_t seconds)
{
	if (seconds == 0) {
		k_work_cancel_delayable(&mode_timer);
		mode_end(NULL);
		return 0;
	}
	set_mode(&payment_mode, true);
	/* A start that fails is tried again (advertise_as), and the retry reads the mode. So the
	 * window opens whatever the first start says; a failure of a moment would otherwise lose the
	 * button press. */
	int err = advertise();
	if (err) LOG_WRN("advertising failed (%d): the window stays open for the retries", err);
	status_led_mode(true);
	k_work_reschedule(&mode_timer, K_SECONDS(seconds));
	LOG_INF("payment mode for %u s", seconds);
	return 0;
}

bool ble_links_payment_advertising(void)
{
	k_mutex_lock(&adv_lock, K_FOREVER);
	/* Pairing comes before payment (nu54_adv_select), and the board's own advertising for its
	 * next owner is another set again: neither is what the payment window advertises. */
	const bool on_air = advertising == NU54_ADV_SET_PAYMENT;
	k_mutex_unlock(&adv_lock);
	return on_air;
}

/* ---------------------------------------------------------------- connections */

static void connected(struct bt_conn *conn, uint8_t err)
{
	if (err) return;
	k_spinlock_key_t key = k_spin_lock(&links_lock);
	int i;
	for (i = 0; i < LINK_MAX && links[i].conn; ++i) {
	}
	if (i == LINK_MAX || next_link_epoch == UINT64_MAX) {
		k_spin_unlock(&links_lock, key);
		bt_conn_disconnect(conn, BT_HCI_ERR_REMOTE_USER_TERM_CONN);
		return;
	}
	uint64_t epoch = ++next_link_epoch;
	links[i] = (link_t){.conn = bt_conn_ref(conn), .epoch = epoch};
#if defined(CONFIG_NU54_OWNER_WAIT_ADV)
	links[i].idle_since = k_uptime_get();
	const bool guard = owner_absent ? CONFIG_NU54_OWNER_WAIT_IDLE_SECONDS > 0 : CONFIG_NU54_OWNED_LINK_START_SECONDS > 0;
#endif
	k_spin_unlock(&links_lock, key);
	LOG_INF("central connected (link %d)", i);
	handlers->connected(i, epoch);
#if defined(CONFIG_NU54_OWNER_WAIT_ADV)
	if (guard) k_work_schedule(&idle_guard_work, K_SECONDS(1));
#endif
	/* A connection stops connectable advertising; start again while there is room for another central. */
	(void)advertise_as(true, false);
}

/* An UNPROVISIONED device keeps a (Just Works) bond only while that central sets it up. When the
 * central leaves before setup stored a key (refused, timed out, app closed), its bond goes too:
 * the stack would refuse the next Just Works pairing over the old unauthenticated keys. */
static bool unprovisioned_auth;
static bt_addr_le_t setup_leaver;

static void drop_setup_bond(struct k_work *w)
{
	(void)w;
	if (unprovisioned_auth && bt_unpair(BT_ID_DEFAULT, &setup_leaver) == 0) {
		LOG_INF("unprovisioned: bond of the central that left removed");
	}
}
static K_WORK_DEFINE(drop_setup_bond_work, drop_setup_bond);

static void disconnected(struct bt_conn *conn, uint8_t reason)
{
	int i = link_of(conn);
	if (i < 0) {
		return;
	}
	k_spinlock_key_t key = k_spin_lock(&links_lock);
	struct bt_conn *c = links[i].conn;
	if (c != conn) {
		k_spin_unlock(&links_lock, key);
		return;
	}
	uint64_t epoch = links[i].epoch;
	links[i] = (link_t){0};
	k_spin_unlock(&links_lock, key);
	bt_conn_unref(c);
	LOG_INF("central disconnected (link %d, 0x%02x)", i, reason);
	if (unprovisioned_auth) {
		bt_addr_le_copy(&setup_leaver, bt_conn_get_dst(conn));
		k_work_submit(&drop_setup_bond_work);
	}
	handlers->disconnected(i, epoch);
	advertise();
}

static void security_changed(struct bt_conn *conn, bt_security_t level, enum bt_security_err err)
{
	LOG_INF("link %d security level %d (%d)", link_of(conn), (int)level, (int)err);
}

BT_CONN_CB_DEFINE(conn_cb) = {
	.connected = connected,
	.disconnected = disconnected,
	.security_changed = security_changed,
};

/* ---------------------------------------------------------------- pairing (payment-protocol.md 3) */

/* New bonds only in pairing mode; the renter opens it on the device. */
static enum bt_security_err pairing_accept(struct bt_conn *conn, const struct bt_conn_pairing_feat *const feat)
{
	(void)conn;
	(void)feat;
	return pairing_mode ? BT_SECURITY_ERR_SUCCESS : BT_SECURITY_ERR_PAIR_NOT_ALLOWED;
}

/* The label passkey recorded at setup; the device has no screen, so it "displays" it on the label. */
static uint32_t app_passkey(struct bt_conn *conn)
{
	(void)conn;
	return pairing_passkey;
}

static void passkey_display(struct bt_conn *conn, unsigned int passkey)
{
	(void)passkey; /* never logged: it is the label secret */
	LOG_INF("pairing link %d: the central enters the label passkey", link_of(conn));
}

static void auth_cancel(struct bt_conn *conn)
{
	LOG_INF("pairing link %d cancelled", link_of(conn));
}

static struct bt_conn_auth_cb auth_passkey = {
	.pairing_accept = pairing_accept,
	.passkey_display = passkey_display,
	.app_passkey = app_passkey,
	.cancel = auth_cancel,
};

/* UNPROVISIONED: no passkey yet; the first setup bonds with Just Works and the button confirms. */
static struct bt_conn_auth_cb auth_just_works = {
	.pairing_accept = pairing_accept,
	.cancel = auth_cancel,
};

/* One owner (payment-protocol.md 3): a new bond replaces every older one, so a phone the device
 * was bonded with before (or the operator tool) no longer gets confirm.show. bt_unpair also drops
 * a connected central; it runs off the Bluetooth thread. */
static bt_addr_le_t new_owner;

struct bond_list {
	bt_addr_le_t addr[CONFIG_BT_MAX_PAIRED];
	int n;
};

static void collect_bond(const struct bt_bond_info *info, void *data)
{
	struct bond_list *l = data;
	if (l->n < CONFIG_BT_MAX_PAIRED && !bt_addr_le_eq(&info->addr, &new_owner)) {
		l->addr[l->n++] = info->addr;
	}
}

static void drop_old_bonds(struct k_work *w)
{
	struct bond_list l = {.n = 0};
	(void)w;
	bt_foreach_bond(BT_ID_DEFAULT, collect_bond, &l);
	for (int i = 0; i < l.n; i++) {
		(void)bt_unpair(BT_ID_DEFAULT, &l.addr[i]);
	}
	if (l.n) {
		LOG_INF("%d older bond(s) removed: one owner", l.n);
	}
}
static K_WORK_DEFINE(drop_bonds_work, drop_old_bonds);

static void pairing_complete(struct bt_conn *conn, bool bonded)
{
	LOG_INF("pairing link %d complete (%s)", link_of(conn), bonded ? "bonded" : "not bonded");
	status_led_paired(bonded);
	if (bonded) {
		bt_addr_le_copy(&new_owner, bt_conn_get_dst(conn));
		k_work_submit(&drop_bonds_work);
		k_work_reschedule(&pairing_timer, K_NO_WAIT); /* one bond per pairing mode */
	}
}

static void pairing_failed(struct bt_conn *conn, enum bt_security_err reason)
{
	LOG_WRN("pairing link %d failed (%d)", link_of(conn), (int)reason);
	status_led_paired(false);
}

static struct bt_conn_auth_info_cb auth_info = {
	.pairing_complete = pairing_complete,
	.pairing_failed = pairing_failed,
};

static void auth_select(bool just_works)
{
	unprovisioned_auth = just_works;
	bt_conn_auth_cb_register(NULL);
	bt_conn_auth_cb_register(just_works ? &auth_just_works : &auth_passkey);
}

int ble_links_pairing_mode(uint32_t seconds, uint32_t passkey, bool just_works)
{
	pairing_passkey = passkey;
	auth_select(just_works);
	set_mode(&pairing_mode, true);
	/* As in payment mode: the retries of a failed start serve this window. */
	int err = advertise();
	if (err) LOG_WRN("advertising failed (%d): the window stays open for the retries", err);
	status_led_pairing(true);
	k_work_reschedule(&pairing_timer, K_SECONDS(seconds));
	LOG_INF("pairing mode for %u s (%s)", seconds, just_works ? "Just Works" : "label passkey");
	return 0;
}

int ble_links_unpair_all(void)
{
	return bt_is_ready() ? bt_unpair(BT_ID_DEFAULT, BT_ADDR_LE_ANY) : 0;
}

static void count_bond(const struct bt_bond_info *info, void *data)
{
	(void)info;
	(*(int *)data)++;
}

int ble_links_bond_count(void)
{
	int n = 0;
	if (!bt_is_ready()) return -1;
	bt_foreach_bond(BT_ID_DEFAULT, count_bond, &n);
	return n;
}

/* ---------------------------------------------------------------- framing out */

int ble_links_send_epoch(int i, uint64_t expected_epoch, const uint8_t *body, size_t len)
{
	static uint8_t env[NU54_MAX_ENVELOPE_LEN];
	uint8_t digest[32], frag[FRAGMENT_MAX];
	size_t dlen;
	int rc = -ENOTCONN;
	uint64_t epoch;
	uint8_t sequence;
	struct bt_conn *c = capture_link(i, expected_epoch, &epoch, &sequence);

	if (!c || !bt_gatt_is_subscribed(c, &pay_svc.attrs[4], BT_GATT_CCC_NOTIFY)) {
		LOG_WRN("reply dropped: link %d is not listening", i);
		goto out;
	}
	rc = -EINVAL;
	if (psa_hash_compute(PSA_ALG_SHA_256, body, len, digest, sizeof(digest), &dlen) != PSA_SUCCESS ||
	    nu54_envelope_header(env, len, digest) != 0) {
		goto out;
	}
	memcpy(&env[NU54_ENVELOPE_HEADER_LEN], body, len);
	size_t total = NU54_ENVELOPE_HEADER_LEN + len;
	size_t chunk = nu54_fragment_payload(bt_gatt_get_mtu(c));
	if (chunk == 0u) {
		rc = -EINVAL;
		goto out;
	}
	if (chunk > FRAGMENT_MAX - NU54_FRAGMENT_HEADER_LEN) {
		chunk = FRAGMENT_MAX - NU54_FRAGMENT_HEADER_LEN;
	}
	uint8_t index = 0;
	for (size_t off = 0; off < total; off += chunk, index++) {
		size_t n = total - off < chunk ? total - off : chunk;
		frag[0] = sequence;
		frag[1] = index;
		memcpy(&frag[2], &env[off], n);
		unsigned attempts = 0;
		while ((rc = bt_gatt_notify(c, &pay_svc.attrs[4], frag, n + 2)) == -ENOMEM && attempts < 40u) {
			++attempts;
			k_sleep(K_MSEC(5)); /* wait for a TX buffer */
		}
		if (rc) {
			LOG_WRN("notify failed (%d)", rc);
			goto out;
		}
	}
	k_spinlock_key_t key = k_spin_lock(&links_lock);
	if (ble_link_epoch_matches(links[i].epoch, epoch) && links[i].conn == c) links[i].tx_sequence++;
	k_spin_unlock(&links_lock, key);
out:
	if (c) {
		bt_conn_unref(c);
	}
	return rc;
}

/* ---------------------------------------------------------------- init */

int ble_links_send(int i, const uint8_t *body, size_t len)
{
	return ble_links_send_epoch(i, 0, body, len);
}

int ble_links_init(const ble_links_handlers_t *h, uint32_t passkey, bool just_works)
{
	int err;

	handlers = h;
	err = bt_enable(NULL);
	if (!err) {
		err = settings_load_subtree("bt"); /* bonds (CONFIG_BT_SETTINGS) */
	}
	if (!err && just_works) {
		/* No key: any bond left is from a previous rental or a setup that did not finish (a wipe
		 * at boot runs before Bluetooth is up and cannot remove it). An old passkey bond would
		 * refuse the new Just Works one, so the device starts with none. */
		err = bt_unpair(BT_ID_DEFAULT, BT_ADDR_LE_ANY);
		LOG_INF("unprovisioned: bonds cleared (%d)", err);
	}
	if (!err) {
		err = bt_conn_auth_info_cb_register(&auth_info);
	}
	if (!err) {
		pairing_passkey = passkey;
		auth_select(just_works); /* pairing_accept refuses outside pairing mode */
	}
	return err;
}
