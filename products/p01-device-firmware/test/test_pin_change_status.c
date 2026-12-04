/* Contract A (M-01) host integration test:
 * Exercises REAL device_recovery_pin.c + REAL extracted device_pilot.c
 * (spending_button, device_pilot_button, pilot_pin, owner_pin_live, session_live, reset_link)
 * over real nu54_spending.c, nu54_pin_entry.c, nu54_pin_attempt.c, and nu54_transport_v2.c.
 *
 * Verifies:
 *   1. All 6 typed PIN change error codes emit 3-byte [0x8a, 0x01, err_code] over the live TLS link:
 *        0x01 WRONG, 0x02 WAIT, 0x03 LOCKED, 0x04 WEAK, 0x05 MISMATCH, 0x06 TIMEOUT
 *   2. Successful PIN change emits 1-byte [0x8a] and keeps the BLE management link open.
 *   3. SW2 reject emits 1-byte [0x00] and disconnects the management BLE link.
 *   4. On every management failure path, bt_conn_disconnect(conn, BT_HCI_ERR_REMOTE_USER_TERM_CONN)
 *      is called strictly AFTER sending the status frame AND strictly AFTER unlocking pilot_lock,
 *      with conn->references > 0 during disconnect and 0 upon return.
 *   5. Negative guards: non-management profile, already-disconnected link, prompt mismatch,
 *      expired idle session, and never emitting err_code == 0x00.
 */
#include "board_io.h"
#include "device_order.h"
#include "device_recovery_pin.h"
#include "device_spending.h"
#include "device_vault.h"
#include "nu54_install.h"
#include "nu54_keccak.h"
#include "nu54_local_approval.h"
#include "nu54_owner.h"
#include "nu54_owner_idle.h"
#include "nu54_pilot.h"
#include "nu54_pin_attempt.h"
#include "nu54_pin_entry.h"
#include "nu54_sig.h"
#include "nu54_spending.h"
#include "nu54_transport_v2.h"
#include "status_led.h"

#include <psa/crypto.h>
#include <psa/internal_trusted_storage.h>
#include <zephyr/kernel.h>

#include <assert.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

#define NOW UINT64_C(1800000000)
#define NU54_PILOT_PROMPT_MASK UINT32_C(0x80000000)
#define K_FOREVER 0
#define BT_HCI_ERR_REMOTE_USER_TERM_CONN 0x13u

typedef int32_t atomic_t;
typedef int32_t atomic_val_t;
static int32_t atomic_get(const atomic_t *v) { return *v; }
static void atomic_set(atomic_t *v, int32_t n) { *v = n; }

struct bt_conn {
	int references;
};

typedef struct {
	uint64_t from, until;
} device_tls_v2_validity;

/* ---- Fake PSA ITS + MAC storage for real device_recovery_pin.c ---- */
struct item {
	uint64_t uid;
	size_t size;
	uint8_t data[160];
};
struct key_slot {
	psa_key_attributes_t attrs;
	uint8_t seed;
};

static struct item flash[32];
static struct key_slot keys[4];
static uint8_t next_seed = 1;

static struct item *find_item(uint64_t uid)
{
	for (size_t i = 0; i < 32; ++i)
		if (flash[i].uid == uid) return &flash[i];
	return NULL;
}

static struct key_slot *find_key(psa_key_id_t id)
{
	for (size_t i = 0; i < 4; ++i)
		if (keys[i].attrs.id == id) return &keys[i];
	return NULL;
}

psa_status_t psa_its_get_info(psa_storage_uid_t uid, struct psa_storage_info_t *info)
{
	struct item *it = find_item(uid);
	if (!it) return PSA_ERROR_DOES_NOT_EXIST;
	info->size = it->size;
	return PSA_SUCCESS;
}

psa_status_t psa_its_get(psa_storage_uid_t uid, size_t offset, size_t size, void *data, size_t *used)
{
	struct item *it = find_item(uid);
	assert(!offset);
	if (!it) return PSA_ERROR_DOES_NOT_EXIST;
	*used = size < it->size ? size : it->size;
	memcpy(data, it->data, *used);
	return PSA_SUCCESS;
}

psa_status_t psa_its_set(psa_storage_uid_t uid, size_t size, const void *data, uint32_t flags)
{
	assert(!flags && uid && size <= sizeof(flash[0].data));
	struct item *slot = find_item(uid);
	for (size_t i = 0; !slot && i < 32; ++i)
		if (!flash[i].uid) slot = &flash[i];
	assert(slot);
	slot->uid = uid;
	slot->size = size;
	memcpy(slot->data, data, size);
	return PSA_SUCCESS;
}

psa_status_t psa_its_remove(psa_storage_uid_t uid)
{
	struct item *it = find_item(uid);
	if (!it) return PSA_ERROR_DOES_NOT_EXIST;
	memset(it, 0, sizeof(*it));
	return PSA_SUCCESS;
}

psa_status_t psa_get_key_attributes(psa_key_id_t id, psa_key_attributes_t *attrs)
{
	struct key_slot *k = find_key(id);
	if (!k) return PSA_ERROR_INVALID_HANDLE;
	*attrs = k->attrs;
	return PSA_SUCCESS;
}

psa_status_t psa_generate_key(const psa_key_attributes_t *attrs, psa_key_id_t *id)
{
	if (find_key(attrs->id)) return PSA_ERROR_ALREADY_EXISTS;
	struct key_slot *slot = NULL;
	for (size_t i = 0; !slot && i < 4; ++i)
		if (!keys[i].attrs.id) slot = &keys[i];
	assert(slot);
	slot->attrs = *attrs;
	slot->seed = next_seed++;
	*id = attrs->id;
	return PSA_SUCCESS;
}

psa_status_t psa_destroy_key(psa_key_id_t id)
{
	struct key_slot *k = find_key(id);
	if (!k) return PSA_ERROR_INVALID_HANDLE;
	memset(k, 0, sizeof(*k));
	return PSA_SUCCESS;
}

psa_status_t psa_mac_compute(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *data, size_t length,
			     uint8_t *out, size_t size, size_t *used)
{
	(void)alg;
	struct key_slot *k = find_key(id);
	if (!k) return PSA_ERROR_INVALID_HANDLE;
	memset(out, 0, size);
	memcpy(out, data, length);
	out[31] = k->seed;
	*used = size;
	return PSA_SUCCESS;
}

psa_status_t psa_mac_verify(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *data, size_t length,
			    const uint8_t *mac, size_t size)
{
	uint8_t expected[32];
	size_t used = 0;
	assert(size == 32);
	return psa_mac_compute(id, alg, data, length, expected, sizeof(expected), &used) == PSA_SUCCESS &&
	       !memcmp(expected, mac, sizeof(expected)) ? PSA_SUCCESS : PSA_ERROR_GENERIC_ERROR;
}

/* ---- Clock, buttons, LED, mutex, BLE & transport spies ---- */
static int64_t fake_uptime = 1000;
int64_t k_uptime_get(void) { return fake_uptime; }

static int pilot_lock;
#define k_mutex_lock(lock, timeout) ((void)(timeout), (void)++*(lock))
#define k_mutex_unlock(lock) ((void)--*(lock))
#define mbedtls_platform_zeroize(p, n) memset((p), 0, (n))
#define mbedtls_ssl_init(c) ((void)(c))
#define mbedtls_ssl_free(c) ((void)(c))
#define mbedtls_ssl_config_free(c) ((void)(c))
#define mbedtls_x509_crt_free(c) ((void)(c))
#define ring_buf_reset(r) ((void)(r))

/* Scripted PIN sequence: up to 3 PIN entries ("old", "new1", "new2"), or NULL -> timeout. */
static const char *pin_queue[4];
static unsigned pin_stage, pin_stage_count;
static unsigned digit_pos, digit_taps;
static uint32_t button_prompt_value;
static bool drop_connection_on_button;
static bool expire_idle_on_button;
static bool skip_pressed_wait_done;

static struct bt_conn fake_conn;
static struct bt_conn *connection, *ticket_peer, *display_connection;
static nu54_owner_idle owner_idle;

static unsigned led_refused_count, led_pin_locked_count, led_locked_count;
void status_led_pin(status_pin_t what) { (void)what; }
void status_led_pin_end(void) {}
void status_led_waiting(bool on) { (void)on; }
void status_led_pressed(void) {}
void status_led_locked(void) { ++led_locked_count; }
void status_led_pin_locked(void) { ++led_pin_locked_count; }
void status_led_event(nu54_event_t ev)
{
	if (ev == NU54_EVENT_REFUSED) ++led_refused_count;
}
void board_io_set_prompt(uint32_t prompt) { (void)prompt; }

static void reset_link(void);

int board_button_wait(board_button_event_t *out, int32_t timeout_ms)
{
	/* pilot_pin drains early clicks for STATUS_LED_PRESSED_MS before calling device_recovery_pin*. */
	if (timeout_ms != 100) {
		fake_uptime += timeout_ms;
		skip_pressed_wait_done = true;
		return -1;
	}
	if (drop_connection_on_button) {
		drop_connection_on_button = false;
		if (connection) reset_link();
		fake_uptime += 100;
		return -1;
	}
	if (expire_idle_on_button) {
		expire_idle_on_button = false;
		fake_uptime += (int64_t)NU54_OWNER_IDLE_SECONDS * 1000 + 1000;
		return -1;
	}
	if (pin_stage >= pin_stage_count || !pin_queue[pin_stage]) {
		/* No buttons -> advance past paced timeout (NU54_PIN_PRESS_MS = 20000ms). */
		fake_uptime += 1000;
		return -1;
	}
	const char *cur = pin_queue[pin_stage];
	fake_uptime += 20;
	*out = (board_button_event_t){.event = NU54_BTN_CLICK, .prompt = button_prompt_value};
	if (digit_taps < (unsigned)(cur[digit_pos] - '0')) {
		++digit_taps;
		out->button = 0; /* SW1 tap */
	} else {
		out->button = 2; /* SW3 next */
		digit_taps = 0;
		++digit_pos;
		if (digit_pos == NU54_PIN_LEN) {
			digit_pos = 0;
			++pin_stage;
		}
	}
	return 0;
}

static bool has_return_address = true;
bool device_spending_return_address(uint8_t out[20])
{
	if (!has_return_address) return false;
	memset(out, 0x22, 20);
	return true;
}

/* Include REAL device_recovery_pin.c so boot reset can clear wait_from & last_pin_err. */
#include "../app/src/device_recovery_pin.c"

/* ---- Spies for BLE disconnect ordering and outbound V2 frames ---- */
static unsigned send_frame_calls;
static uint8_t sent_frames[4][512];
static size_t sent_frame_lens[4];
static unsigned disconnect_calls;
static uint8_t disconnect_reason;
static int lock_at_disconnect = -1;
static int refs_at_disconnect = -1;
static unsigned sends_at_disconnect;
static struct bt_conn *disconnected_conn;

static struct bt_conn *bt_conn_ref(struct bt_conn *c)
{
	assert(c);
	++c->references;
	return c;
}

static void bt_conn_unref(struct bt_conn *c)
{
	assert(c && c->references > 0);
	--c->references;
}

static int bt_conn_disconnect(struct bt_conn *c, uint8_t reason)
{
	assert(c != NULL);
	++disconnect_calls;
	disconnected_conn = c;
	disconnect_reason = reason;
	lock_at_disconnect = pilot_lock;
	refs_at_disconnect = c->references;
	sends_at_disconnect = send_frame_calls;
	return 0;
}

static int send_frame(void *ctx, const uint8_t *bytes, size_t len)
{
	(void)ctx;
	assert(send_frame_calls < 4 && len <= sizeof(sent_frames[0]));
	memcpy(sent_frames[send_frame_calls], bytes, len);
	sent_frame_lens[send_frame_calls] = len;
	++send_frame_calls;
	return 0;
}

/* ---- Pilot state & stubs required by extracted device_pilot.c functions ---- */
enum install_phase { INSTALL_IDLE, INSTALL_HANDSHAKE };
static enum install_phase install_phase = INSTALL_IDLE;
static int tls, install_tls, install_station, pilot_rx;
static uint8_t install_offer[NU54_INSTALL_BOUND_OFFER_SIZE];
static uint8_t active_quote[NU54_V2_SIGNED_SIZE], display_challenge[32], display_signature[64], rental_review_hash[32];
static unsigned receipt_slot, refusal_slot, order_slot;
static uint64_t order_amount, order_expires, order_life;
static size_t wire_length;
static bool bound, recovering, clock_only, session_window, display_confirmed;
static int64_t deadline, recovery_window;
static device_tls_v2_validity session_validity;
static nu54_v2_profile profile = NU54_V2_MANAGEMENT;
static nu54_v2_link link;
static nu54_v2_journal_entry journal_slots[16];
static nu54_local_approval approval;
static nu54_pilot_review_binding reviewed_quote;
static nu54_owner_enrollment enrollment;
static const nu54_owner_crypto owner_crypto;
static nu54_spend_action spend_action;
static struct {
	bool pending;
} clock_wait;
static struct {
	nu54_install_clock_told told;
	bool pending;
} registration_clock;
static atomic_t pending_prompt;
static nu54_vault vault;
static nu54_install_policy active_policy;

static int hash(const uint8_t *data, size_t len, uint8_t out[32])
{
	nu54_keccak256(data, len, out);
	return 0;
}
static nu54_v2_journal journal = {journal_slots, 16, hash, 0};

nu54_vault *device_vault_owner(void) { return &vault; }
static const nu54_install_policy *device_install_policy(void) { return &active_policy; }
static uint64_t trusted_now(void) { return NOW; }
static uint64_t device_install_earliest(void) { return NOW; }
static int pay_link_waiting(void) { return 0; }
static void reset_display_input(void) { display_connection = NULL; }
static void reset_install_input(void) { ticket_peer = NULL; }
static void spending_erase_and_reboot(void) { assert(false); }
static int clock_button(bool approved) { (void)approved; assert(false); return -1; }
static int order_button(uint32_t p, bool a, bool *d) { (void)p; (void)a; (void)d; assert(false); return -1; }
static void clear_legacy_bonds(void) {}
static void report_legacy_bonds(uint8_t s[NU54_OWNER_STATUS_SIZE]) { (void)s; }
static void registration_pin_progress(uint8_t e, uint8_t k) { (void)e; (void)k; }
static int clock_take(const nu54_install_clock_told *t, bool b, uint8_t r[NU54_CLOCK_SET_REPLY_SIZE])
{
	(void)t; (void)b; (void)r;
	return 0;
}
int device_spending_set_return(const uint8_t addr[20]) { (void)addr; return 0; }
int device_spending_enroll(void) { return 0; }
void device_spending_withdraw(void) {}
const uint8_t *device_spending_address(void)
{
	static const uint8_t addr[20] = {0x11};
	return addr;
}
int device_spending_sign(const uint8_t d[32], uint8_t sig[64]) { (void)d; memset(sig, 1, 64); return 0; }
bool device_order_open(uint64_t e, int64_t u) { (void)e; (void)u; return false; }

void device_pilot_button(uint32_t prompt, bool approved);

#include "board_pin_change.h"

/* ---- Phone-side decoder to parse encrypted/framed V2 reply from send_frame ---- */
static nu54_v2_link phone_link;
static nu54_v2_journal_entry phone_journal_slots[16];
static nu54_v2_journal phone_journal = {phone_journal_slots, 16, hash, 0};

static void set_pins(const char *p0, const char *p1, const char *p2)
{
	pin_queue[0] = p0;
	pin_queue[1] = p1;
	pin_queue[2] = p2;
	pin_stage = 0;
	pin_stage_count = 3;
	digit_pos = 0;
	digit_taps = 0;
}

static void setup_board_with_pin(const char *initial_pin)
{
	memset(flash, 0, sizeof(flash));
	memset(keys, 0, sizeof(keys));
	fake_uptime = 1000;
	wait_from = 0;
	last_pin_err = NU54_PIN_ERR_NONE;
	has_return_address = true;
	drop_connection_on_button = false;
	expire_idle_on_button = false;

	set_pins(initial_pin, initial_pin, NULL);
	pin_stage_count = 2;
	assert(device_recovery_pin(true) == 0);
	assert(device_recovery_pin_last_error() == NU54_PIN_ERR_NONE);
}

static uint32_t stage_pin_change_session(nu54_v2_profile prof, bool with_owner_idle)
{
	static const uint8_t owner_id[32] = {0xaa, 0xbb, 0xcc};
	static const uint8_t board_id[32] = {0xdd, 0xee, 0xff};
	static uint8_t epoch[NU54_V2_EPOCH_SIZE] = {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16};
	static uint32_t seq = 1;
	epoch[0] = (uint8_t)(seq & 0xffu);

	memset(&vault, 0, sizeof(vault));
	vault.enabled = true;
	vault.record.generation = 1;
	memcpy(vault.record.owner, owner_id, sizeof(owner_id));

	memset(&active_policy, 0, sizeof(active_policy));
	active_policy.allowlist.commercial_testnet = true;
	active_policy.not_after = NOW + 600;

	memset(journal_slots, 0, sizeof(journal_slots));
	journal.trusted_time = 0;
	memset(phone_journal_slots, 0, sizeof(phone_journal_slots));
	phone_journal.trusted_time = 0;

	assert(nu54_v2_link_init(&link, prof, NU54_V2_BOARD, epoch, owner_id, &journal) == 0);
	nu54_v2_role peer_role = (prof == NU54_V2_MANAGEMENT) ? NU54_V2_OWNER : NU54_V2_TERMINAL;
	assert(nu54_v2_link_init(&phone_link, prof, peer_role, epoch, board_id, &phone_journal) == 0);

	profile = prof;
	fake_conn.references = 1;
	connection = &fake_conn;
	bound = true;
	recovering = false;
	deadline = fake_uptime + 120000;
	memset(&owner_idle, 0, sizeof(owner_idle));
	if (with_owner_idle) {
		nu54_owner_idle_start(&owner_idle, vault.record.generation, fake_uptime);
	}

	uint8_t op_body[1] = {NU54_SPEND_PIN_CHANGE_OP};
	uint32_t prompt = NU54_PILOT_PROMPT_MASK | seq++;
	memset(&spend_action, 0, sizeof(spend_action));
	if (prof == NU54_V2_MANAGEMENT) {
		nu54_v2_request req = {
			.command = NU54_V2_MANAGE,
			.expires = NOW + 60,
			.payload = op_body,
			.payload_length = sizeof(op_body),
		};
		memset(req.id, (int)(0x40 + seq), sizeof(req.id));
		/* Round-trip request from phone_link -> link so link.pending_id / sequence match real wire. */
		send_frame_calls = 0;
		assert(nu54_v2_link_send(&phone_link, &req, send_frame, NULL) == 0);
		assert(send_frame_calls == 1);
		nu54_v2_request decoded_req;
		assert(nu54_v2_link_receive(&link, sent_frames[0], sent_frame_lens[0], NOW, &decoded_req) == NU54_V2_NEW);
		assert(nu54_spend_stage(&spend_action, &link, &decoded_req, NOW, NOW, vault.record.generation, prompt) == 0);
	} else {
		/* Synthetic pending spend_action on non-management route to test negative disconnect guard. */
		spend_action.pending = true;
		spend_action.op = NU54_SPEND_PIN_CHANGE_OP;
		spend_action.prompt = prompt;
		spend_action.generation = vault.record.generation;
		spend_action.expires = NOW + 60;
		link.pending_expiry = NOW + 60;
		memset(link.pending_id, (int)(0x40 + seq), sizeof(link.pending_id));
		memcpy(spend_action.session, link.epoch, sizeof(spend_action.session));
		memcpy(spend_action.request, link.pending_id, sizeof(spend_action.request));
	}
	atomic_set(&pending_prompt, (atomic_val_t)prompt);
	button_prompt_value = prompt;

	send_frame_calls = 0;
	disconnect_calls = 0;
	disconnect_reason = 0;
	disconnected_conn = NULL;
	lock_at_disconnect = -1;
	refs_at_disconnect = -1;
	sends_at_disconnect = 0;
	led_refused_count = 0;
	led_pin_locked_count = 0;
	led_locked_count = 0;
	pilot_lock = 0;
	return prompt;
}

static void assert_received_reply(const uint8_t *expected, size_t expected_len)
{
	assert(send_frame_calls == 1);
	nu54_v2_request reply;
	assert(nu54_v2_link_receive(&phone_link, sent_frames[0], sent_frame_lens[0], NOW, &reply) == NU54_V2_NEW);
	assert(reply.command == NU54_V2_REPLY);
	assert(reply.payload_length == expected_len);
	assert(memcmp(reply.payload, expected, expected_len) == 0);
}

static void assert_disconnected_cleanly_after_unlock(unsigned expected_sends_before_disconnect)
{
	assert(pilot_lock == 0);
	assert(connection == NULL);
	assert(disconnect_calls == 1);
	assert(disconnected_conn == &fake_conn);
	assert(disconnect_reason == BT_HCI_ERR_REMOTE_USER_TERM_CONN);
	assert(lock_at_disconnect == 0); /* MUST disconnect strictly AFTER unlocking pilot_lock! */
	assert(refs_at_disconnect == 1); /* MUST hold bt_conn_ref across reset_link() into disconnect! */
	assert(fake_conn.references == 0); /* MUST bt_conn_unref after disconnect! */
	assert(sends_at_disconnect == expected_sends_before_disconnect);
}

/* ---- Test 1: All 6 typed PIN error codes + BLE disconnect ordering ---- */
static void test_all_six_pin_change_error_codes(void)
{
	setup_board_with_pin("1593");

	/* 1. WRONG (0x01): old PIN wrong */
	uint32_t prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
	set_pins("9999", NULL, NULL);
	device_pilot_button(prompt, true);
	const uint8_t exp_wrong[3] = {NU54_SPEND_PIN_CHANGE_OP, 0x01u, NU54_PIN_ERR_WRONG};
	assert_received_reply(exp_wrong, sizeof(exp_wrong));
	assert_disconnected_cleanly_after_unlock(1);
	assert(led_refused_count == 1);

	/* 2. WEAK (0x04): old PIN right, new PIN weak ("0000", "1234", "9876") */
	static const char *const weak_pins[] = {"0000", "1234", "9876"};
	for (size_t i = 0; i < sizeof(weak_pins) / sizeof(weak_pins[0]); ++i) {
		prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
		set_pins("1593", weak_pins[i], weak_pins[i]);
		device_pilot_button(prompt, true);
		const uint8_t exp_weak[3] = {NU54_SPEND_PIN_CHANGE_OP, 0x01u, NU54_PIN_ERR_WEAK};
		assert_received_reply(exp_weak, sizeof(exp_weak));
		assert_disconnected_cleanly_after_unlock(1);
		assert(led_refused_count == 1);
	}

	/* 3. MISMATCH (0x05): old PIN right, new PIN confirmation differs */
	prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
	set_pins("1593", "2580", "2581");
	device_pilot_button(prompt, true);
	const uint8_t exp_mismatch[3] = {NU54_SPEND_PIN_CHANGE_OP, 0x01u, NU54_PIN_ERR_MISMATCH};
	assert_received_reply(exp_mismatch, sizeof(exp_mismatch));
	assert_disconnected_cleanly_after_unlock(1);
	assert(led_refused_count == 1);

	/* 4a. TIMEOUT (0x06) on old PIN entry */
	prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
	set_pins(NULL, NULL, NULL);
	device_pilot_button(prompt, true);
	const uint8_t exp_timeout[3] = {NU54_SPEND_PIN_CHANGE_OP, 0x01u, NU54_PIN_ERR_TIMEOUT};
	assert_received_reply(exp_timeout, sizeof(exp_timeout));
	assert_disconnected_cleanly_after_unlock(1);
	assert(led_refused_count == 1);

	/* 4b. TIMEOUT (0x06) on new PIN 1st entry */
	prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
	set_pins("1593", NULL, NULL);
	device_pilot_button(prompt, true);
	assert_received_reply(exp_timeout, sizeof(exp_timeout));
	assert_disconnected_cleanly_after_unlock(1);

	/* 4c. TIMEOUT (0x06) on new PIN 2nd confirmation entry */
	prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
	set_pins("1593", "2580", NULL);
	device_pilot_button(prompt, true);
	assert_received_reply(exp_timeout, sizeof(exp_timeout));
	assert_disconnected_cleanly_after_unlock(1);

	/* 5. WAIT (0x02): drive 5 wrong attempts to enter backoff cooldown, then retry during wait */
	for (int i = 0; i < 5; ++i) {
		prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
		set_pins("9999", NULL, NULL);
		device_pilot_button(prompt, true);
		assert_received_reply(exp_wrong, sizeof(exp_wrong));
		assert_disconnected_cleanly_after_unlock(1);
	}
	assert(device_recovery_pin_wait() > 0);
	prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
	set_pins("1593", "2580", "2580");
	device_pilot_button(prompt, true);
	const uint8_t exp_wait[3] = {NU54_SPEND_PIN_CHANGE_OP, 0x01u, NU54_PIN_ERR_WAIT};
	assert_received_reply(exp_wait, sizeof(exp_wait));
	assert_disconnected_cleanly_after_unlock(1);
	assert(led_locked_count == 1);

	/* 6. LOCKED (0x03): advance past cooldowns up to 10th wrong PIN -> LOCKED on 10th AND subsequent try */
	for (int i = 5; i < 10; ++i) {
		int32_t w = device_recovery_pin_wait();
		assert(w > 0 && !DEVICE_PIN_IS_LOCKED(w));
		fake_uptime += (int64_t)w * 1000;
		prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
		set_pins("9999", NULL, NULL);
		device_pilot_button(prompt, true);
		const uint8_t exp[3] = {
			NU54_SPEND_PIN_CHANGE_OP, 0x01u,
			i == 9 ? NU54_PIN_ERR_LOCKED : NU54_PIN_ERR_WRONG,
		};
		assert_received_reply(exp, sizeof(exp));
		assert_disconnected_cleanly_after_unlock(1);
	}
	assert(DEVICE_PIN_IS_LOCKED(device_recovery_pin_wait()));
	prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
	set_pins("1593", "2580", "2580");
	device_pilot_button(prompt, true);
	const uint8_t exp_locked[3] = {NU54_SPEND_PIN_CHANGE_OP, 0x01u, NU54_PIN_ERR_LOCKED};
	assert_received_reply(exp_locked, sizeof(exp_locked));
	assert_disconnected_cleanly_after_unlock(1);
	assert(led_pin_locked_count == 1);

	puts("ok [1] all 6 typed PIN error codes (WRONG/WAIT/LOCKED/WEAK/MISMATCH/TIMEOUT) + unlock-before-disconnect");
}

/* ---- Test 2: Success (1-byte [0x8a], no disconnect) & SW2 Cancel (1-byte [0x00], disconnects) ---- */
static void test_pin_change_success_and_sw2_cancel(void)
{
	setup_board_with_pin("1593");

	/* Success: old PIN "1593" -> new PIN "2580" twice -> [0x8a] and BLE link stays open! */
	uint32_t prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, true);
	set_pins("1593", "2580", "2580");
	device_pilot_button(prompt, true);
	const uint8_t exp_ok[1] = {NU54_SPEND_PIN_CHANGE_OP};
	assert_received_reply(exp_ok, sizeof(exp_ok));
	assert(pilot_lock == 0);
	assert(disconnect_calls == 0);
	assert(connection == &fake_conn && fake_conn.references == 1);
	assert(led_refused_count == 0);

	/* Verify new PIN "2580" actually took effect! */
	set_pins("2580", NULL, NULL);
	pin_stage_count = 1;
	assert(device_recovery_pin(false) == 0);

	/* SW2 cancel: [0x00] sent and management BLE disconnected after unlock */
	prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, true);
	device_pilot_button(prompt, false);
	const uint8_t exp_cancel[1] = {0x00u};
	assert_received_reply(exp_cancel, sizeof(exp_cancel));
	assert_disconnected_cleanly_after_unlock(1);
	assert(led_refused_count == 1);

	puts("ok [2] PIN change success keeps link open; SW2 cancel emits [0x00] and disconnects");
}

/* ---- Test 3: Negative Guards (non-management, already-disconnected, prompt mismatch, expired idle, non-zero fallback) ---- */
static void test_negative_guards_and_nonzero_fallback(void)
{
	setup_board_with_pin("1593");

	/* 3a. Prompt mismatch -> no reply sent, no disconnect, link untouched */
	uint32_t prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
	set_pins("9999", NULL, NULL);
	device_pilot_button(prompt + 1u, true);
	assert(send_frame_calls == 0);
	assert(disconnect_calls == 0);
	assert(connection == &fake_conn && fake_conn.references == 1);
	assert(pilot_lock == 0);

	/* 3b. Connection drops mid-PIN entry -> no reply sent, no disconnect */
	prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
	set_pins("9999", NULL, NULL);
	drop_connection_on_button = true;
	device_pilot_button(prompt, true);
	assert(send_frame_calls == 0);
	assert(disconnect_calls == 0);
	assert(connection == NULL && fake_conn.references == 0);
	assert(pilot_lock == 0);

	/* 3c. Idle session expires mid-PIN entry -> no reply sent (session not live), disconnects management conn */
	prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, true);
	set_pins("9999", NULL, NULL);
	expire_idle_on_button = true;
	device_pilot_button(prompt, true);
	assert(send_frame_calls == 0);
	assert_disconnected_cleanly_after_unlock(0);

	/* 3d. Non-management profile (NU54_V2_PAYMENT) -> failed: does NOT call bt_conn_disconnect */
	prompt = stage_pin_change_session(NU54_V2_PAYMENT, false);
	set_pins("9999", NULL, NULL);
	device_pilot_button(prompt, true);
	assert(disconnect_calls == 0);
	assert(connection == NULL && fake_conn.references == 0);
	assert(pilot_lock == 0);

	/* 3e. Never emit err_code == 0x00 even if ITS PIN record is missing (last_pin_err == NONE) */
	assert(device_recovery_pin_erase() == 0);
	prompt = stage_pin_change_session(NU54_V2_MANAGEMENT, false);
	set_pins("1593", "2580", "2580");
	device_pilot_button(prompt, true);
	const uint8_t exp_fallback[3] = {NU54_SPEND_PIN_CHANGE_OP, 0x01u, NU54_PIN_ERR_WRONG};
	assert_received_reply(exp_fallback, sizeof(exp_fallback));
	assert_disconnected_cleanly_after_unlock(1);

	puts("ok [3] negative guards (prompt mismatch, drop, expired idle, non-management, non-zero err fallback)");
}

int main(void)
{
	test_all_six_pin_change_error_codes();
	test_pin_change_success_and_sw2_cancel();
	test_negative_guards_and_nonzero_fallback();
	puts("test_pin_change_status: all M-01 Contract A tests passed");
	return 0;
}
