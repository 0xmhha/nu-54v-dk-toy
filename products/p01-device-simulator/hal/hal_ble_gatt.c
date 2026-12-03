/* Virtual BLE GATT / NUS / Advertising Controller (NU54_LINK_MAX = 2).
 *
 * Directly drives:
 *   - core/src/nu54_links.c        (2-slot session vs phone link arbitration)
 *   - core/src/nu54_adv_schedule.c (H-05 NU54 <6hex> + 4e35<flags>, owner-wait schedule)
 *   - core/src/nu54_frame.c        (10B envelope + 2B fragmenter/reassembler)
 *
 * Implements H-06 (ble_links_refresh_owner_adv immediate 4e3501 -> 4e3500 push on SW4 close)
 * and ble_drop_frame fault injection.
 */
#include "hal_sim.h"

#include <string.h>

static nu54_links_t s_links;
static nu54_reassembler_t s_rx[NU54_LINK_MAX];
static uint16_t s_mtu[NU54_LINK_MAX];
static uint8_t s_tx_seq[NU54_LINK_MAX];

static nu54_adv_schedule s_owner_sched;
static uint8_t s_device_id[32];
static bool s_disabled = false;
static bool s_owner_absent = true;
static bool s_payment_window = false;
static uint64_t s_payment_until_ms = 0;
static bool s_pairing_window = false;
static uint64_t s_pairing_until_ms = 0;
static uint8_t s_ble_epoch = 1;

static bool s_fault_drop_frame = false;

static hal_ble_adv_cb_t s_adv_cb = NULL;
static void *s_adv_ctx = NULL;

static const nu54_adv_plan s_owner_plan = {
	.fast_seconds = 120u,
	.total_seconds = 0u, /* stay in slow owner-wait until enrolled */
	.fast_min = 0x0040u,
	.fast_max = 0x0060u,
	.slow_min = 0x0640u,
	.slow_max = 0x0800u,
};

static unsigned count_connected(void)
{
	unsigned n = 0;
	for (int i = 0; i < NU54_LINK_MAX; ++i) {
		if (s_links.link[i].connected) ++n;
	}
	return n;
}

static void notify_adv_changed(void)
{
	if (!s_adv_cb) return;
	hal_ble_adv_snapshot_t snap;
	hal_ble_get_adv(&snap);
	s_adv_cb(&snap, s_adv_ctx);
}

void hal_ble_init(const uint8_t device_id32[32], bool owner_absent)
{
	nu54_links_init(&s_links);
	for (int i = 0; i < NU54_LINK_MAX; ++i) {
		nu54_reassembler_reset(&s_rx[i]);
		s_mtu[i] = 185u;
		s_tx_seq[i] = 0u;
	}
	if (device_id32) memcpy(s_device_id, device_id32, 32);
	else memset(s_device_id, 0, 32);

	s_disabled = false;
	s_owner_absent = owner_absent;
	s_payment_window = false;
	s_payment_until_ms = 0;
	s_pairing_window = false;
	s_pairing_until_ms = 0;
	s_ble_epoch = (uint8_t)(s_ble_epoch + 1u);
	if (s_ble_epoch == 0u) s_ble_epoch = 1u;
	hal_panel_set_ble_epoch(s_ble_epoch);

	nu54_adv_schedule_stop(&s_owner_sched);
	if (owner_absent) {
		(void)nu54_adv_schedule_start(&s_owner_sched, &s_owner_plan, (int64_t)hal_clock_uptime_ms());
	}
	notify_adv_changed();
}

void hal_ble_set_adv_cb(hal_ble_adv_cb_t cb, void *ctx)
{
	s_adv_cb = cb;
	s_adv_ctx = ctx;
}

void hal_ble_set_disabled(bool disabled)
{
	s_disabled = disabled;
	if (disabled) {
		s_payment_window = false;
		s_pairing_window = false;
		nu54_adv_schedule_stop(&s_owner_sched);
	}
	notify_adv_changed();
}

bool hal_ble_is_disabled(void)
{
	return s_disabled;
}

void hal_ble_set_owner_absent(bool owner_absent)
{
	bool changed = (s_owner_absent != owner_absent);
	s_owner_absent = owner_absent;
	if (owner_absent && !s_disabled) {
		(void)nu54_adv_schedule_start(&s_owner_sched, &s_owner_plan, (int64_t)hal_clock_uptime_ms());
	} else {
		nu54_adv_schedule_stop(&s_owner_sched);
	}
	if (changed) notify_adv_changed();
}

void hal_ble_open_sw4_window(uint32_t duration_sec)
{
	if (s_disabled) return;
	uint32_t dur = duration_sec > 0 ? duration_sec : 120u;
	s_payment_window = true;
	s_payment_until_ms = hal_clock_uptime_ms() + (uint64_t)dur * UINT64_C(1000);
	notify_adv_changed();
}

void hal_ble_close_sw4_window(void)
{
	/* H-06: ble_links_refresh_owner_adv() immediately refreshes scan response (4e3501 -> 4e3500). */
	if (s_payment_window) {
		s_payment_window = false;
		s_payment_until_ms = 0;
		notify_adv_changed();
	}
}

void hal_ble_open_pairing_window(uint32_t duration_sec)
{
	if (s_disabled) return;
	uint32_t dur = duration_sec > 0 ? duration_sec : 120u;
	/* SW3 recovery/pairing closes SW4 enrollment window (H-06). */
	s_payment_window = false;
	s_payment_until_ms = 0;
	s_pairing_window = true;
	s_pairing_until_ms = hal_clock_uptime_ms() + (uint64_t)dur * UINT64_C(1000);
	notify_adv_changed();
}

void hal_ble_tick(void)
{
	uint64_t now = hal_clock_uptime_ms();
	bool changed = false;
	if (s_payment_window && now >= s_payment_until_ms) {
		s_payment_window = false;
		s_payment_until_ms = 0;
		changed = true;
	}
	if (s_pairing_window && now >= s_pairing_until_ms) {
		s_pairing_window = false;
		s_pairing_until_ms = 0;
		changed = true;
	}
	if (changed) notify_adv_changed();
}

void hal_ble_get_adv(hal_ble_adv_snapshot_t *out)
{
	if (!out) return;
	memset(out, 0, sizeof(*out));
	out->disabled = s_disabled;
	out->ble_epoch = s_ble_epoch;

	/* H-05: Name "NU54 <6hex>" from nu54_adv_owner_name() */
	size_t nlen = nu54_adv_owner_name(s_device_id, out->adv_name);
	if (nlen == 0) {
		memcpy(out->adv_name, "NU54 000000", NU54_ADV_OWNER_NAME_SIZE);
		nlen = NU54_ADV_OWNER_NAME_SIZE;
	}
	out->adv_name[nlen] = '\0';

	uint64_t now = hal_clock_uptime_ms();
	bool win_open = !s_disabled && s_payment_window && (now < s_payment_until_ms);
	out->window_open = win_open;
	out->window_remaining_sec = win_open ? (uint32_t)((s_payment_until_ms - now + 999u) / 1000u) : 0u;

	/* H-05: Manufacturer-specific data ff ff 4e 35 <flags> via nu54_adv_owner_state() */
	nu54_adv_owner_state(win_open, out->maker_data);
	memcpy(out->maker_payload, out->maker_data + 2, 3);

	if (s_disabled) {
		out->active_set = NU54_ADV_SET_NONE;
		out->advertising = false;
		return;
	}

	nu54_adv_state st = {
		.connected = count_connected(),
		.capacity = NU54_LINK_MAX,
		.pairing = s_pairing_window && (now < s_pairing_until_ms),
		.payment = win_open,
		.owner_wait = s_owner_absent ? nu54_adv_schedule_phase(&s_owner_sched, (int64_t)now) : NU54_ADV_OFF,
	};
	out->active_set = nu54_adv_select(&st);
	out->advertising = (out->active_set != NU54_ADV_SET_NONE);
}

int hal_ble_link_connect(int link_id, bool bonded, bool listening, uint16_t att_mtu)
{
	if (s_disabled || link_id < 0 || link_id >= NU54_LINK_MAX) return -1;
	nu54_links_connected(&s_links, link_id);
	nu54_links_facts(&s_links, link_id, bonded ? 1 : 0, listening ? 1 : 0);
	nu54_reassembler_reset(&s_rx[link_id]);
	s_mtu[link_id] = att_mtu >= 23u ? att_mtu : 185u;
	s_tx_seq[link_id] = 0u;
	s_ble_epoch = (uint8_t)(s_ble_epoch + 1u);
	if (s_ble_epoch == 0u) s_ble_epoch = 1u;
	hal_panel_set_ble_epoch(s_ble_epoch);
	notify_adv_changed();
	return 0;
}

int hal_ble_link_disconnect(int link_id)
{
	if (link_id < 0 || link_id >= NU54_LINK_MAX) return -1;
	int held_session = nu54_links_disconnected(&s_links, link_id);
	nu54_reassembler_reset(&s_rx[link_id]);
	notify_adv_changed();
	return held_session;
}

int hal_ble_link_set_facts(int link_id, bool bonded, bool listening)
{
	if (link_id < 0 || link_id >= NU54_LINK_MAX) return -1;
	nu54_links_facts(&s_links, link_id, bonded ? 1 : 0, listening ? 1 : 0);
	return 0;
}

nu54_links_t *hal_ble_links(void)
{
	return &s_links;
}

uint16_t hal_ble_link_mtu(int link_id)
{
	if (link_id < 0 || link_id >= NU54_LINK_MAX) return 185u;
	return s_mtu[link_id];
}

nu54_reassembler_t *hal_ble_link_reassembler(int link_id)
{
	if (link_id < 0 || link_id >= NU54_LINK_MAX) return NULL;
	return &s_rx[link_id];
}

void hal_ble_set_fault_drop_frame(bool enabled)
{
	s_fault_drop_frame = enabled;
}

bool hal_ble_get_fault_drop_frame(void)
{
	return s_fault_drop_frame;
}

bool hal_ble_consume_drop_frame(void)
{
	if (!s_fault_drop_frame) return false;
	s_fault_drop_frame = false;
	return true;
}

int hal_ble_frame_body(int link_id, const uint8_t *body, size_t body_len,
		       void (*emit_frag)(int link_id, const uint8_t *frag, size_t frag_len, void *ctx),
		       void *ctx)
{
	if (link_id < 0 || link_id >= NU54_LINK_MAX || !emit_frag || body_len > NU54_MAX_BODY_LEN ||
	    (body_len > 0 && !body)) {
		return -1;
	}
	size_t chunk = nu54_fragment_payload(s_mtu[link_id]);
	if (chunk == 0) return -1;

	uint8_t digest[32];
	if (hal_crypto_sha256(body ? body : (const uint8_t *)"", body_len, digest) != 0) return -1;

	uint8_t env[NU54_MAX_ENVELOPE_LEN];
	if (nu54_envelope_header(env, body_len, digest) != 0) return -1;
	if (body_len > 0) memcpy(env + NU54_ENVELOPE_HEADER_LEN, body, body_len);

	size_t total = NU54_ENVELOPE_HEADER_LEN + body_len;
	uint8_t seq = s_tx_seq[link_id]++;
	uint8_t frag[NU54_MAX_ENVELOPE_LEN + NU54_FRAGMENT_HEADER_LEN];
	uint8_t idx = 0;

	for (size_t off = 0; off < total; off += chunk) {
		size_t take = total - off;
		if (take > chunk) take = chunk;
		frag[0] = seq;
		frag[1] = idx++;
		memcpy(frag + NU54_FRAGMENT_HEADER_LEN, env + off, take);
		emit_frag(link_id, frag, NU54_FRAGMENT_HEADER_LEN + take, ctx);
	}
	return 0;
}
