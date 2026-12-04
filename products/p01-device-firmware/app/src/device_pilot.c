#include "device_pilot.h"
#if defined(CONFIG_NU54_HD_RECOVERY)
#include "device_hd.h"
#include "nu54_hd.h"
#include "device_evm.h"
static device_evm direct;
#endif
#if defined(CONFIG_NU54_WALLET_CHAINS)
#include "device_chains.h"
static device_chains chains;
#if defined(CONFIG_NU54_HD_RECOVERY)
_Static_assert(NU54_EVM_SIWE_OP != NU54_CHAIN_XPUB_OP, "Each management request must have a unique operation");
#endif
#endif

#include "board_io.h"
#include "ble_links.h"
#include "device_install.h"
#if defined(CONFIG_NU54_SPENDING_PROFILE)
#include "device_order.h"
#include "device_spending.h"
#include <zephyr/sys/reboot.h>
#if defined(CONFIG_NU54_SPENDING_HD)
#include "device_spending_hd.h"
#endif
#if defined(CONFIG_NU54_HW_V2)
#include "nu54_hw_v2.h"
#include <zephyr/sys/util.h>
static nu54_hw_v2_mode_state hw_v2_mode;
static bool hw_v2_telemetry_subscribed;
static struct k_work hw_v2_telemetry_work;
static uint32_t hw_v2_telemetry_seq;
static bool hw_v2_rebooting;

/* Dedicated pending staging buffer for HW V2 opcodes (0x88, 0x89, 0x8d) without changing nu54_spending.h. */
static struct {
	bool pending;
	uint8_t op;
	uint32_t prompt;
	uint64_t generation;
	uint64_t expires;
	uint8_t session[NU54_V2_EPOCH_SIZE];
	uint8_t request[NU54_V2_ID_SIZE];
	uint8_t evm_chain;
	uint32_t evm_index;
	uint16_t evm_rlp_len;
	bool evm_is_token;
	uint8_t evm_rlp[NU54_RETURN_EVM_RLP_MAX];
	uint8_t btc_chain;
	uint32_t btc_index;
	uint16_t btc_psbt_len;
	uint8_t btc_psbt[NU54_RETURN_BTC_PSBT_MAX];
	uint8_t btc_commitment[32];
	nu54_hw_v2_mode_req mode_req;
} hw_v2_pending;
#endif
#endif
#include "device_firmware_power.h"
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA)
#include "device_owner_limits_ps.h"
#include "device_owner_finality_ps.h"
#include "nu54_owner_limits_wire.h"
#endif
#include "device_recovery_pin.h"
#include <zephyr/sys/byteorder.h>
#include "device_tls_v2.h"
#include "device_vault.h"
#include "nu54_pilot.h"
#include "nu54_owner.h"
#include "nu54_owner_idle.h"
#include "nu54_adv_schedule.h"
#include <mbedtls/pk.h>
#include <mbedtls/platform_util.h>
#include "nu54_keccak.h"
#include "nu54_sig.h"
#include "pay_link.h"
#include "status_led.h"

#include <psa/crypto.h>
#include <psa/internal_trusted_storage.h>
#include <string.h>
#include <zephyr/bluetooth/bluetooth.h>
#include <zephyr/bluetooth/conn.h>
#include <zephyr/bluetooth/gatt.h>
#include <zephyr/bluetooth/hci.h>
#include <zephyr/kernel.h>
#include <zephyr/sys/atomic.h>
#include <zephyr/sys/ring_buffer.h>

#if defined(CONFIG_NU54_SPENDING_PROFILE)
BUILD_ASSERT(IS_ENABLED(CONFIG_REBOOT), "The spending profile restarts after a reset");
#endif

#define PILOT_REFUSAL_UID ((psa_storage_uid_t)0x5530)
#define PILOT_RECEIPT_UID ((psa_storage_uid_t)0x5490)
#define PILOT_TIMEOUT_MS 120000

#define PILOT_UUID128(...) BT_UUID_128_ENCODE(__VA_ARGS__)
static struct bt_uuid_128 pilot_uuid = BT_UUID_INIT_128(PILOT_UUID128(NU54_PILOT_SERVICE_UUID_PARTS));
static struct bt_uuid_128 input_uuid = BT_UUID_INIT_128(BT_UUID_128_ENCODE(0x41ba05a0, 0xe0dd, 0x4fd7, 0x901c, 0x4c25d5010001));
static struct bt_uuid_128 output_uuid = BT_UUID_INIT_128(BT_UUID_128_ENCODE(0x41ba05a0, 0xe0dd, 0x4fd7, 0x901c, 0x4c25d5010002));

static struct bt_uuid_128 offer_uuid = BT_UUID_INIT_128(BT_UUID_128_ENCODE(0x41ba05a0, 0xe0dd, 0x4fd7, 0x901c, 0x4c25d5010003));
static struct bt_uuid_128 provision_uuid = BT_UUID_INIT_128(BT_UUID_128_ENCODE(0x41ba05a0, 0xe0dd, 0x4fd7, 0x901c, 0x4c25d5010004));
static struct bt_uuid_128 display_uuid = BT_UUID_INIT_128(BT_UUID_128_ENCODE(0x41ba05a0, 0xe0dd, 0x4fd7, 0x901c, 0x4c25d5010005));

static ssize_t read_install_nonce(struct bt_conn *, const struct bt_gatt_attr *, void *, uint16_t, uint16_t);
static ssize_t provision(struct bt_conn *, const struct bt_gatt_attr *, const void *, uint16_t, uint16_t, uint8_t);
static ssize_t read_display(struct bt_conn *, const struct bt_gatt_attr *, void *, uint16_t, uint16_t);
static ssize_t confirm_display(struct bt_conn *, const struct bt_gatt_attr *, const void *, uint16_t, uint16_t, uint8_t);
static ssize_t receive_bytes(struct bt_conn *, const struct bt_gatt_attr *, const void *, uint16_t, uint16_t, uint8_t);
BT_GATT_SERVICE_DEFINE(pilot_service, BT_GATT_PRIMARY_SERVICE(&pilot_uuid),
	BT_GATT_CHARACTERISTIC(&input_uuid.uuid, BT_GATT_CHRC_WRITE, BT_GATT_PERM_WRITE, NULL, receive_bytes, NULL),
	BT_GATT_CHARACTERISTIC(&output_uuid.uuid, BT_GATT_CHRC_NOTIFY, BT_GATT_PERM_NONE, NULL, NULL, NULL),
	BT_GATT_CCC(NULL, BT_GATT_PERM_READ | BT_GATT_PERM_WRITE),
	BT_GATT_CHARACTERISTIC(&offer_uuid.uuid, BT_GATT_CHRC_READ, BT_GATT_PERM_READ, read_install_nonce, NULL, NULL),
	BT_GATT_CHARACTERISTIC(&provision_uuid.uuid, BT_GATT_CHRC_WRITE, BT_GATT_PERM_WRITE, NULL, provision, NULL),
	BT_GATT_CHARACTERISTIC(&display_uuid.uuid, BT_GATT_CHRC_READ | BT_GATT_CHRC_WRITE,
			       BT_GATT_PERM_READ | BT_GATT_PERM_WRITE, read_display, confirm_display, NULL));

K_MUTEX_DEFINE(pilot_lock);
RING_BUF_DECLARE(pilot_rx, 8192);
static struct bt_conn *connection;
static struct k_work_delayable worker;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
static struct k_work_delayable clock_worker;
#endif
static mbedtls_ssl_context tls;
struct provisioned_tls {
	mbedtls_x509_crt ca, board;
	mbedtls_pk_context key;
	device_tls_v2_profile profiles[2];
};
static struct provisioned_tls tls_banks[2];
static void free_tls_bank(struct provisioned_tls *bank);
static unsigned tls_bank;
static nu54_v2_profile profile;
static nu54_v2_link link;
static nu54_local_approval approval;
static nu54_pilot_review_binding reviewed_quote;
static unsigned refusal_slot;
static nu54_owner_enrollment enrollment;
static nu54_v2_journal_entry journal_slots[128];
static int hash(const uint8_t *data, size_t length, uint8_t digest[32])
{
	size_t used;
	return psa_hash_compute(PSA_ALG_SHA_256, data, length, digest, 32, &used) == PSA_SUCCESS && used == 32 ? 0 : -1;
}
static int owner_random(uint8_t *data, size_t length)
{
	return psa_generate_random(data, length) == PSA_SUCCESS ? 0 : -1;
}

static int owner_verify(const uint8_t *der, size_t length, const uint8_t digest[32],
                        const uint8_t *signature, size_t signature_length)
{
	/* Canonical DER SPKI for id-ecPublicKey with prime256v1 and an uncompressed point. */
	static const uint8_t p256_spki[] = {
		0x30, 0x59, 0x30, 0x13, 0x06, 0x07, 0x2a, 0x86, 0x48, 0xce, 0x3d, 0x02, 0x01,
		0x06, 0x08, 0x2a, 0x86, 0x48, 0xce, 0x3d, 0x03, 0x01, 0x07, 0x03, 0x42, 0x00, 0x04,
	};
	if (length != sizeof(p256_spki) + 64 || memcmp(der, p256_spki, sizeof(p256_spki))) return -1;
	mbedtls_pk_context key;
	mbedtls_pk_init(&key);
	int rc = mbedtls_pk_parse_public_key(&key, der, length);
	if (!rc) rc = mbedtls_pk_verify(&key, MBEDTLS_MD_SHA256, digest, 32, signature, signature_length);
	mbedtls_pk_free(&key);
	return rc;
}

static const nu54_owner_crypto owner_crypto = {owner_random, hash, owner_verify};
static nu54_v2_journal journal = {journal_slots, ARRAY_SIZE(journal_slots), hash, 0};
static bool initialized, ready, bound, recovering;
static int64_t deadline, enrollment_window, recovery_window;
/* The owner's certificate is not valid yet by a clock that may be late: this session may tell the
 * time and nothing else (nu54_install_session_admits). */
static bool clock_only;
/* This management session was bound while SW4's window was open (nu54_owner_session_admits). */
static bool session_window;
static device_tls_v2_validity session_validity; /* of the owner's certificates, where they were asked for */
static int64_t session_began;                   /* uptime at the first byte of this TLS session */
static nu54_owner_idle owner_idle;
static uint8_t display_challenge[32], active_quote[NU54_V2_SIGNED_SIZE];
static bool display_confirmed;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
static unsigned order_slot;
static uint64_t order_amount, order_expires;
static uint64_t order_life; /* seconds from the order's issue to its end, as the store signed them */
static nu54_spend_action spend_action;
/* A time the owner's phone told that waits for SW1 (clock_request): the message as it arrived,
 * and the running time at which it ends by its own word. Gone with the session. */
static struct {
	nu54_install_clock_told told;
	int64_t until;
	bool pending;
} clock_wait;
/* The time the registering phone told in its registration session (owner decision of 2026-12-02).
 * It is taken when this session's registration completes, as if SW1 were pressed for it: the
 * registration had SW1 and the PIN. Nothing moves if the registration does not complete. */
static struct {
	nu54_install_clock_told told;
	bool pending;
} registration_clock;
/* One at a time, in RAM, kept across sessions so that the operator has time to answer. */
#define RESET_NONCE_MS (15 * 60 * 1000)
static uint8_t reset_nonce[32];
static uint64_t reset_nonce_generation;
static int64_t reset_nonce_until; /* 0: none */
#endif
static uint8_t rental_review_hash[32];
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA)
#define OWNER_LIMITS_READ_OP 23
#define OWNER_LIMITS_CHANGE_OP 24
#define OWNER_LIMITS_ACTIVATE_OP 25
#define OWNER_LIMITS_INITIALIZE_OP 26
#define OWNER_FINALITY_RECONCILE_OP 27
#define OWNER_FINALITY_ENROLL_OP 28
#define OWNER_FINALITY_RESUME_OP 29
#define OWNER_FINALITY_REPLACEMENT_OP 31
static nu54_local_approval limits_approval;
static nu54_limit_change limits_change;
static nu54_limit_recipient_change limits_set_change;
static uint8_t limits_statement[NU54_LIMIT_SET_STATEMENT_MAX], limits_proof[64], limits_operation;
static size_t limits_statement_length;
static bool limits_displayed;
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
static nu54_local_approval finality_approval;
static nu54_finality_enrollment finality_enrollment;
static uint8_t finality_statement[NU54_FINALITY_ENROLL_BODY_SIZE],finality_issuer_proof[64],finality_display_proof[64];
static bool finality_displayed;
#endif
static int present_limits(void *context,const uint8_t *preimage,size_t length)
{
    (void)context;
    return length == NU54_LOCAL_PREIMAGE_SIZE && preimage[0] == 0x19 && preimage[1] == 1 ? 0 : -1;
}
#endif
enum install_phase { INSTALL_IDLE, INSTALL_HANDSHAKE, INSTALL_SEND_OFFER, INSTALL_RECEIVE_GRANT, INSTALL_ACK };
static enum install_phase install_phase;
static uint8_t install_bundle[2 + NU54_INSTALL_BUNDLE_MAX];
#if defined(CONFIG_NU54_SPENDING_PROFILE)
/* The reply to NU54_OWNER_DOCUMENT_OP. Not install_bundle: a station may be writing its ticket there
 * through another connection while a phone reads the document. */
static uint8_t document[NU54_OWNER_DOCUMENT_HEADER + NU54_INSTALL_BUNDLE_MAX];
#endif
static uint8_t install_offer[NU54_INSTALL_BOUND_OFFER_SIZE];
static uint8_t install_public[NU54_INSTALL_BOOTSTRAP_PUBLIC_SIZE];
static size_t install_used, install_total;
static int64_t install_deadline;
static mbedtls_ssl_config install_tls;
static mbedtls_x509_crt install_station;
static struct bt_conn *ticket_peer, *display_connection;
static int apply_install(const uint8_t *, size_t);
static uint8_t display_signature[64];
static size_t display_used;
static unsigned receipt_slot;
static uint8_t wire[NU54_V2_FRAME_MAX + 2];
static size_t wire_length;
static uint32_t next_prompt;
static atomic_t pending_prompt;
static atomic_t window_open_cache;
_Static_assert(sizeof(nu54_pilot_receipt) <= 128, "P01 pilot receipt exceeds ITS limit");
_Static_assert(sizeof(nu54_pilot_refusal) <= 128, "P01 pilot refusal exceeds ITS limit");

static uint64_t trusted_now(void)
{
	return device_install_now();
}

static void reset_display_input(void)
{
	if (display_connection) bt_conn_unref(display_connection);
	display_connection = NULL;
	display_used = 0;
}

static void reset_install_input(void)
{
	if (ticket_peer) bt_conn_unref(ticket_peer);
	ticket_peer = NULL;
	mbedtls_platform_zeroize(install_bundle, sizeof(install_bundle));
	install_used = 0;
	install_total = 0;
}

static void reset_link(void)
{
	if (install_phase != INSTALL_IDLE) {
		mbedtls_ssl_free(&tls);
		mbedtls_ssl_init(&tls);
		mbedtls_ssl_config_free(&install_tls);
		mbedtls_x509_crt_free(&install_station);
		mbedtls_platform_zeroize(install_offer, sizeof(install_offer));
		reset_install_input();
		ring_buf_reset(&pilot_rx);
		bt_conn_unref(connection);
		connection = NULL;
		install_phase = INSTALL_IDLE;
		return;
	}
	nu54_owner_idle_clear(&owner_idle);
	reset_display_input();
	memset(display_signature, 0, sizeof(display_signature));
	receipt_slot = 0;
	refusal_slot = 0;
	memset(&reviewed_quote, 0, sizeof(reviewed_quote));
	memset(rental_review_hash, 0, sizeof(rental_review_hash));
	if (atomic_get(&pending_prompt) && !pay_link_waiting()) {
		board_io_set_prompt(0);
		status_led_waiting(false);
	}
	atomic_set(&pending_prompt, 0);
	display_confirmed = false;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	order_slot = 0;
	order_amount = 0;
	order_expires = 0;
	order_life = 0;
	memset(&spend_action, 0, sizeof(spend_action));
	memset(&clock_wait, 0, sizeof(clock_wait));
#if defined(CONFIG_NU54_HW_V2)
	hw_v2_telemetry_subscribed = false;
	mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
#endif
#endif
	memset(active_quote, 0, sizeof(active_quote));
	memset(display_challenge, 0, sizeof(display_challenge));
	nu54_local_approval_cancel(&approval);
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA)
	nu54_local_approval_cancel(&limits_approval);
	memset(&limits_change,0,sizeof(limits_change)); memset(limits_statement,0,sizeof(limits_statement));
	memset(&limits_set_change,0,sizeof(limits_set_change)); limits_operation=0; limits_statement_length=0;
	memset(limits_proof,0,sizeof(limits_proof)); limits_displayed=false;
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
	nu54_local_approval_cancel(&finality_approval);memset(&finality_enrollment,0,sizeof(finality_enrollment));
	memset(finality_statement,0,sizeof(finality_statement));memset(finality_issuer_proof,0,sizeof(finality_issuer_proof));
	memset(finality_display_proof,0,sizeof(finality_display_proof));finality_displayed=false;
#endif
#endif
	nu54_owner_cancel(&enrollment);
#if defined(CONFIG_NU54_WALLET_CHAINS)
	device_chains_cancel(&chains);
#endif
#if defined(CONFIG_NU54_HD_RECOVERY)
	device_evm_cancel(&direct);
	if (profile == NU54_V2_MANAGEMENT) device_hd_disconnected();
#endif
	nu54_v2_link_close(&link);
	mbedtls_ssl_free(&tls);
	mbedtls_ssl_init(&tls);
	ring_buf_reset(&pilot_rx);
	bound = false;
	recovering = false;
	clock_only = false;
	session_validity = (device_tls_v2_validity){0};
	wire_length = 0;
	if (connection) bt_conn_unref(connection);
	connection = NULL;
}

/* All callers hold pilot_lock except the PIN guard, which acquires it. */
static bool session_live(int64_t now)
{
	if (!connection) return false;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	/* A registration whose proof waits for SW1 and the two PINs (owner decision of 2026-12-02) lives
	 * until its own expiry, in board time and at most NU54_OWNER_ENROLLMENT_SECONDS after its start,
	 * and not only the session's 120 s. It ends at once when the registration completes or is
	 * refused, or the PIN entry fails (each ends the session), or the link drops. */
	const nu54_vault *owned = device_vault_owner();
	if (!owner_idle.generation && now >= deadline && enrollment.proven && session_window && !recovering &&
	    enrollment.record[1] == NU54_OWNER_REGISTER && owned->enabled &&
	    (!owned->record.generation || (owned->record.flags & NU54_VAULT_RELEASED)))
		return trusted_now() < enrollment.expiry;
#endif
	if (!owner_idle.generation) return now < deadline;

	const nu54_vault *vault = device_vault_owner();
	return bound && !recovering && profile == NU54_V2_MANAGEMENT && link.peer == NU54_V2_OWNER &&
	       vault->enabled && !(vault->record.flags & NU54_VAULT_REVOKED) &&
	       !memcmp(link.peer_identity, vault->record.owner, sizeof(vault->record.owner)) &&
	       nu54_owner_idle_live(&owner_idle, vault->record.generation, now);
}

static bool owner_pin_live(void *context, bool local_input, uint32_t input_prompt)
{
	uint32_t prompt = *(const uint32_t *)context;
	k_mutex_lock(&pilot_lock, K_FOREVER);
	int64_t now = k_uptime_get();
	uint64_t current = trusted_now();
	bool live = owner_idle.generation && session_live(now) && device_install_policy() &&
	            prompt == (uint32_t)atomic_get(&pending_prompt) &&
	            current && current < link.pending_expiry;
	if (live && local_input)
		live = input_prompt == prompt && nu54_owner_idle_activity(&owner_idle, owner_idle.generation, now);
	k_mutex_unlock(&pilot_lock);
	return live;
}

/* Called with the mutex held, and returns with it held. */

static int pilot_pin(bool virgin, uint32_t prompt)
{
	bool guarded = owner_idle.generation != 0;
	k_mutex_unlock(&pilot_lock);
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	/* Show the taken press first. A press in between belongs to no digit. */
	const int64_t shown = k_uptime_get() + STATUS_LED_PRESSED_MS;
	for (int64_t left = STATUS_LED_PRESSED_MS; left > 0; left = shown - k_uptime_get()) {
		board_button_event_t early;
		(void)board_button_wait(&early, (int32_t)left);
	}
#endif
	int result = guarded ? device_recovery_pin_guarded(virgin, owner_pin_live, &prompt) : device_recovery_pin(virgin);
	k_mutex_lock(&pilot_lock, K_FOREVER);
	return guarded && !session_live(k_uptime_get()) ? -1 : result;
}

static void disconnected(struct bt_conn *conn, uint8_t reason)
{
	(void)reason;
	k_mutex_lock(&pilot_lock, K_FOREVER);
	if (connection == conn) reset_link();
	if (display_connection == conn) {
		reset_display_input();
		memset(display_signature, 0, sizeof(display_signature));
	}
	if (ticket_peer == conn) reset_install_input();
	k_mutex_unlock(&pilot_lock);
}

BT_CONN_CB_DEFINE(pilot_connection_events) = {.disconnected = disconnected};

static int pull(void *context, unsigned char *data, size_t length)
{
	(void)context;
	size_t found = ring_buf_get(&pilot_rx, data, length);
	return found ? (int)found : MBEDTLS_ERR_SSL_WANT_READ;
}

static int push(void *context, const unsigned char *data, size_t length)
{
	(void)context;
	if (!connection || !data) return MBEDTLS_ERR_SSL_INTERNAL_ERROR;
	uint16_t mtu = bt_gatt_get_mtu(connection);
	if (mtu <= 3u) return MBEDTLS_ERR_SSL_INTERNAL_ERROR;
	size_t capacity = (size_t)(mtu - 3u);
	if (length > capacity) length = capacity;
	int result = bt_gatt_notify(connection, &pilot_service.attrs[4], data, length);
	return result == 0 ? (int)length : (result == -ENOMEM ? MBEDTLS_ERR_SSL_WANT_WRITE : MBEDTLS_ERR_SSL_INTERNAL_ERROR);
}

static int send_frame(void *context, const uint8_t *frame, size_t length)
{
	(void)context;
	if (!frame || !length || length > NU54_V2_FRAME_MAX) return -1;
	uint8_t packet[NU54_V2_FRAME_MAX + 2] = {(uint8_t)(length >> 8), (uint8_t)length};
	memcpy(packet + 2, frame, length);
	const size_t total = length + 2u;
	size_t sent = 0;
	int stall_retries = 0;
	const int max_want_write_retries = 40;
	while (sent < total) {
		int rc = mbedtls_ssl_write(&tls, packet + sent, total - sent);
		if (rc > 0) {
			if ((size_t)rc > total - sent) return -1;
			sent += (size_t)rc;
			stall_retries = 0;
			continue;
		}
#if defined(MBEDTLS_ERR_SSL_WANT_WRITE) && defined(MBEDTLS_ERR_SSL_WANT_READ)
		if (rc == MBEDTLS_ERR_SSL_WANT_WRITE || rc == MBEDTLS_ERR_SSL_WANT_READ) {
			if (++stall_retries > max_want_write_retries) return -1;
			k_msleep(5);
			continue;
		}
#else
		(void)stall_retries;
		(void)max_want_write_retries;
#endif
		return -1;
	}
	return 0;
}

#if defined(CONFIG_NU54_SPENDING_PROFILE)
/* The registering phone that offered progress (op 0x76) hears the PIN entry: the entry and the
 * digits kept so far, never a digit (owner decision of 2026-12-02). The PIN entry runs on the button
 * thread with the lock released (pilot_pin); this takes it for the send. */
static void registration_pin_progress(uint8_t entry, uint8_t kept)
{
	k_mutex_lock(&pilot_lock, K_FOREVER);
	uint8_t body[NU54_V2_PIN_PROGRESS_SIZE];
	if (connection && link.approval_generation && enrollment.proven && link.pending_expiry &&
	    !nu54_v2_pin_progress_body(entry, kept, link.approval_generation, body)) {
		nu54_v2_request note = {.command = NU54_V2_APPROVAL_PROGRESS, .expires = link.pending_expiry,
			.payload = body, .payload_length = sizeof(body)};
		memcpy(note.id, link.pending_id, sizeof(note.id));
		(void)nu54_v2_link_send(&link, &note, send_frame, NULL);
	}
	k_mutex_unlock(&pilot_lock);
}
#endif

static int present(void *context, const uint8_t *preimage, size_t length)
{
	(void)context;
	/* Staging only captures the intent. The physical prompt waits for the signed display confirmation. */
	return length == NU54_LOCAL_PREIMAGE_SIZE && preimage[0] == 0x19 && preimage[1] == 1 &&
	       !owner_random(display_challenge, sizeof(display_challenge)) ? 0 : -1;
}

static int reclaim_receipt(nu54_v2_request *, const nu54_vault *);

#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA) && !defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
static int manage_limit_set(nu54_v2_request *request, const nu54_vault *vault)
{
	uint8_t board[32], reply[NU54_LIMIT_SET_REPLY_SIZE] = {0};
	const uint8_t *wire = request->payload;
	if (request->payload_length < 2 || wire[1] != NU54_LIMIT_SET_WIRE_VERSION ||
	    recovering || enrollment.issued || !vault->enabled || !vault->record.generation ||
	    !(vault->record.flags & NU54_VAULT_PERSONAL) || (vault->record.flags & NU54_VAULT_REVOKED) ||
	    hash(vault->record.identity, sizeof(vault->record.identity), board)) return -1;
	uint64_t generation = vault->record.generation;
	uint64_t lower = device_install_earliest(), upper = device_install_now();
	size_t length = 3;
	if (wire[0] == NU54_LIMIT_SET_ACTIVATE_OP) {
		if (request->payload_length != 26 ||
		    device_owner_limits_activate_set_ps(board, generation, nu54_limits_get64(wire + 2),
							wire + 10, lower, upper)) return -1;
		reply[0] = wire[0]; reply[1] = NU54_LIMIT_SET_WIRE_VERSION; reply[2] = 1;
	} else {
		nu54_owner_limits state;
		nu54_limit_recipients active, pending;
		enum nu54_limit_pending_kind kind;
		bool available = !device_owner_limits_read_set_ps(board, generation, &state, &active, &pending, &kind);
		if (wire[0] == NU54_LIMIT_SET_READ_OP) {
			if (request->payload_length != 2) return -1;
			reply[0] = wire[0]; reply[1] = NU54_LIMIT_SET_WIRE_VERSION;
			if (available) {
				nu54_limits_encode_set(&state, &active, &pending, (uint8_t)kind, reply);
				length = sizeof(reply);
			}
		} else {
			memset(&limits_set_change, 0, sizeof(limits_set_change));
			if (!available || nu54_limits_parse_set(wire, request->payload_length, &active, &limits_set_change) ||
			    request->expires > UINT64_MAX - NU54_LIMIT_CHANGE_DELAY || next_prompt == (NU54_PILOT_PROMPT_MASK >> 1)-1 ||
			    owner_random(limits_set_change.challenge, sizeof(limits_set_change.challenge))) return -1;
			limits_set_change.generation = generation;
			limits_set_change.chain = state.chain;
			limits_set_change.expires = request->expires;
			limits_set_change.not_before = request->expires + NU54_LIMIT_CHANGE_DELAY;
			memcpy(limits_set_change.board, board, sizeof(board));
			memcpy(limits_set_change.asset, state.asset, sizeof(state.asset));
			memcpy(limits_set_change.session, link.epoch, sizeof(link.epoch));
			memcpy(limits_set_change.request, request->id, sizeof(request->id));
			uint32_t prompt = NU54_PILOT_PROMPT_MASK | ++next_prompt;
			if (device_owner_limits_stage_recipients_ps(&limits_set_change, lower, upper, prompt,
			    &limits_approval, hash, present_limits, NULL) ||
			    nu54_limit_set_statement(&state, &active, &limits_set_change, limits_statement,
						     &limits_statement_length)) {
				nu54_local_approval_cancel(&limits_approval);
				return -1;
			}
			limits_operation = wire[0];
			limits_displayed = false;
			return 0;
		}
	}
	request->command = NU54_V2_REPLY;
	request->payload = reply;
	request->payload_length = length;
	return nu54_v2_link_send(&link, request, send_frame, NULL);
}
#endif

static bool payment_generation_current(const nu54_install_policy *policy);
static bool payment_address(const nu54_install_policy *policy, uint8_t address[20]);

static int load_refusal(void *context, unsigned slot, nu54_pilot_refusal *out)
{
	(void)context;
	size_t used;
	psa_status_t read = psa_its_get(PILOT_REFUSAL_UID + slot, 0, sizeof(*out), out, &used);
	if (read == PSA_ERROR_DOES_NOT_EXIST) return 1;
	return read == PSA_SUCCESS && used == sizeof(*out) ? 0 : -1;
}

/* Commercial owner phones never bond: the owner is the C1 TLS generation and the owner service needs
 * no link encryption. Every bond in the legacy store therefore predates commercial mode, so the
 * board removes all of them at boot and at each owner change, and the owner status reports whether
 * the store is empty. A failed removal is retried at the next owner change or boot. */
static void clear_legacy_bonds(void)
{
	(void)ble_links_unpair_all();
}

static void report_legacy_bonds(uint8_t status[NU54_OWNER_STATUS_SIZE])
{
	nu54_owner_status_bonds(status, ble_links_bond_count() == 0);
}

/* New, or released by a factory reset: the grant's phone may register as the owner. */
static bool owner_absent(const nu54_vault *vault)
{
	return !vault->record.generation || (vault->record.flags & NU54_VAULT_RELEASED);
}

#if defined(CONFIG_NU54_SPENDING_PROFILE)
static int reset_nonce_issue(uint64_t generation)
{
	reset_nonce_until = 0;
	if (owner_random(reset_nonce, sizeof(reset_nonce))) return -1;
	reset_nonce_generation = generation;
	reset_nonce_until = k_uptime_get() + RESET_NONCE_MS;
	return 0;
}

/* A new TLS session ends the old one's request records, because nothing of the old one can come
 * back: each frame carries the epoch that only its own session has. A request id was never proof
 * of a new request either, as the phone picks it. What must not happen twice is kept elsewhere:
 * answered orders by request id, returns by their token nonce, the return address and the reset
 * nonce once, registration by its random challenge. The time watermark stays. */
static void journal_new_session(void)
{
	memset(journal_slots, 0, sizeof(journal_slots));
}

/* The board's latest possible time can come down: with a fresh grant, and when the owner's phone
 * tells the time (core/include/nu54_install.h). The transport takes a time below its watermark
 * for a clock that ran backwards and closes the link. So where the time came down, the journal
 * begins anew at the corrected time, as it does with every session of this profile. Its records
 * are not what keeps an action from happening twice here (journal_new_session). */
static void journal_follow_time(void)
{
	if (trusted_now() >= journal.trusted_time) return;
	journal_new_session();
	journal.trusted_time = 0;
}

/* The operator's signed reset also runs on a board that a reset already released. Such a board
 * has no owner, no wallet key, no PIN and no order records. The reset goes through all of it
 * again: it removes a grant that was installed since, with its saved time, raises nothing, and
 * shows again that no key is left. */
static bool reset_of_released(uint8_t op, const nu54_vault *vault)
{
	return op == NU54_SPEND_OPERATOR_RESET_OP && (vault->record.flags & NU54_VAULT_RELEASED);
}

#if defined(CONFIG_NU54_HW_V2)
#define HW_V2_MODE_RECORD_SIZE 64u
#define HW_V2_FW_VERSION UINT32_C(0x00030100) /* Design v3.1.0 */
#define HW_V2_EVM_FEE_LIMIT_WEI UINT64_C(50000000000000000) /* 0.05 ETH */
#define HW_V2_BTC_MAX_FEE_SATS UINT64_C(100000) /* 0.001 BTC */

static bool hw_v2_is_zero(const uint8_t *buf, size_t len)
{
	uint8_t acc = 0;
	for (size_t i = 0; i < len; ++i) acc |= buf[i];
	return acc == 0u;
}

#if defined(CONFIG_NU54_SPENDING_HD)
static bool hw_v2_commissioned_vault(uint8_t out[20])
{
	static const char hex[] = CONFIG_NU54_HW_V2_RETURN_VAULT_HEX;
	if (sizeof(hex) - 1u != 40u) return false;
	if (hex2bin(hex, 40u, out, 20u) != 20u) return false;
	return !hw_v2_is_zero(out, 20u);
}
#endif

static bool hw_v2_commissioned_operator_pub(uint8_t out[32])
{
	static const char hex[] = CONFIG_NU54_HW_V2_OPERATOR_PUB_HEX;
	if (sizeof(hex) - 1u != 64u) return false;
	if (hex2bin(hex, 64u, out, 32u) != 32u) return false;
	return !hw_v2_is_zero(out, 32u);
}

static int hw_v2_sign_ed25519(void *ctx, const uint8_t *msg, size_t len, uint8_t sig64[64])
{
	(void)ctx;
	return device_install_ed25519_sign(msg, len, sig64);
}

static int hw_v2_verify_operator_ed25519(void *ctx, const uint8_t *msg, size_t len, const uint8_t sig64[64])
{
	(void)ctx;
	uint8_t op_pub[32];
	if (!hw_v2_commissioned_operator_pub(op_pub)) return -1;
	return device_install_ed25519_verify(op_pub, msg, len, sig64);
}

static int hw_v2_save_mode_state(void *ctx, const nu54_hw_v2_mode_state *st)
{
	(void)ctx;
	if (!st || st->device_mode > NU54_DEVICE_MODE_PERSONAL || st->zeroized_flag > 1u) return -1;
	uint8_t raw[HW_V2_MODE_RECORD_SIZE] = {0};
	raw[0] = st->device_mode;
	raw[1] = st->zeroized_flag;
	memcpy(raw + 2, st->hw_uid, 16);
	memcpy(raw + 18, st->prev_seed_digest, 32);
	sys_put_be64(st->rental_gen, raw + 50);
	sys_put_be32(st->fw_version, raw + 58);
	raw[62] = 'V';
	raw[63] = '2';
	return psa_its_set((psa_storage_uid_t)NU54_MODE_STATE_UID, sizeof(raw), raw, PSA_STORAGE_FLAG_NONE) ==
		       PSA_SUCCESS
		       ? 0
		       : -1;
}

static int hw_v2_load_mode_state(nu54_hw_v2_mode_state *st)
{
	uint8_t raw[HW_V2_MODE_RECORD_SIZE];
	size_t used = 0;
	psa_status_t rc = psa_its_get((psa_storage_uid_t)NU54_MODE_STATE_UID, 0, sizeof(raw), raw, &used);
	if (rc == PSA_ERROR_DOES_NOT_EXIST) {
		memset(st, 0, sizeof(*st));
		st->device_mode = NU54_DEVICE_MODE_FACTORY;
		st->fw_version = HW_V2_FW_VERSION;
		uint8_t id_hash[32] = {0};
		if (!device_pilot_device_id(id_hash)) {
			memcpy(st->hw_uid, id_hash, 16);
		} else if (!device_install_ed25519_public(id_hash)) {
			memcpy(st->hw_uid, id_hash, 16);
		}
		return 0;
	}
	if (rc != PSA_SUCCESS || used != sizeof(raw) || raw[62] != 'V' || raw[63] != '2' ||
	    raw[0] > NU54_DEVICE_MODE_PERSONAL || raw[1] > 1u)
		return -1;
	st->device_mode = raw[0];
	st->zeroized_flag = raw[1];
	memcpy(st->hw_uid, raw + 2, 16);
	memcpy(st->prev_seed_digest, raw + 18, 32);
	st->rental_gen = sys_get_be64(raw + 50);
	st->fw_version = HW_V2_FW_VERSION;
	return 0;
}

static int hw_v2_wipe_read_journal(void *ctx, uint8_t raw[NU54_WIPE_JOURNAL_SIZE])
{
	(void)ctx;
	size_t used = 0;
	psa_status_t st = psa_its_get((psa_storage_uid_t)NU54_WIPE_JOURNAL_UID, 0, NU54_WIPE_JOURNAL_SIZE, raw, &used);
	if (st == PSA_ERROR_DOES_NOT_EXIST) return 1;
	return (st == PSA_SUCCESS && used == NU54_WIPE_JOURNAL_SIZE) ? 0 : -1;
}

static int hw_v2_wipe_write_journal(void *ctx, const uint8_t raw[NU54_WIPE_JOURNAL_SIZE])
{
	(void)ctx;
	return psa_its_set((psa_storage_uid_t)NU54_WIPE_JOURNAL_UID, NU54_WIPE_JOURNAL_SIZE, raw,
			   PSA_STORAGE_FLAG_NONE) == PSA_SUCCESS
		       ? 0
		       : -1;
}

static int hw_v2_wipe_remove_journal(void *ctx)
{
	(void)ctx;
	psa_status_t st = psa_its_remove((psa_storage_uid_t)NU54_WIPE_JOURNAL_UID);
	return (st == PSA_SUCCESS || st == PSA_ERROR_DOES_NOT_EXIST) ? 0 : -1;
}

static int hw_v2_wipe_remove_seed(void *ctx)
{
	(void)ctx;
	int rc = device_spending_remove_seed_and_accounts();
	if (device_order_erase()) rc = -1;
	if (device_install_forget()) rc = -1;
	nu54_vault *v = device_vault_owner();
	if (!v || !v->enabled || nu54_vault_release(v)) rc = -1;
	return rc;
}

static int hw_v2_wipe_remove_accounts(void *ctx)
{
	(void)ctx;
	return 0; /* Removed atomically alongside seed in device_spending_remove_seed_and_accounts. */
}

static int hw_v2_wipe_remove_legacy(void *ctx)
{
	(void)ctx;
	return 0; /* Removed alongside seed in device_spending_remove_seed_and_accounts. */
}

static int hw_v2_wipe_remove_evm_return(void *ctx)
{
	(void)ctx;
	return device_spending_remove_evm_return();
}

static int hw_v2_wipe_remove_btc_return(void *ctx)
{
	(void)ctx;
	return device_spending_remove_btc_return();
}

static int hw_v2_wipe_remove_pin(void *ctx)
{
	(void)ctx;
	return device_recovery_pin_erase();
}

static bool hw_v2_wipe_verify_absent(void *ctx)
{
	(void)ctx;
	return device_spending_secrets_absent();
}

static void hw_v2_wipe_zeroize_ram(void *ctx)
{
	(void)ctx;
	device_spending_zeroize_ram();
	mbedtls_platform_zeroize(&spend_action, sizeof(spend_action));
	mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
	mbedtls_platform_zeroize(reset_nonce, sizeof(reset_nonce));
}

static const nu54_hw_v2_wipe_ops hw_v2_wipe_ops = {
	.ctx = NULL,
	.read_journal = hw_v2_wipe_read_journal,
	.write_journal = hw_v2_wipe_write_journal,
	.remove_journal = hw_v2_wipe_remove_journal,
	.remove_seed = hw_v2_wipe_remove_seed,
	.remove_accounts = hw_v2_wipe_remove_accounts,
	.remove_legacy_key = hw_v2_wipe_remove_legacy,
	.remove_evm_return = hw_v2_wipe_remove_evm_return,
	.remove_btc_return = hw_v2_wipe_remove_btc_return,
	.remove_pin = hw_v2_wipe_remove_pin,
	.verify_all_absent = hw_v2_wipe_verify_absent,
	.save_mode_state = hw_v2_save_mode_state,
	.zeroize_ram = hw_v2_wipe_zeroize_ram,
};

/* Called by main.c BEFORE pay_link_init(). Fails closed (< 0) if pending 0x5575 wipe cannot finish. */
int device_pilot_hw_v2_boot_check(void)
{
	if (psa_crypto_init() != PSA_SUCCESS || device_vault_load() != 0) {
		status_led_event(NU54_EVENT_REFUSED);
		return -1;
	}
	if (hw_v2_load_mode_state(&hw_v2_mode) != 0) {
		status_led_event(NU54_EVENT_REFUSED);
		return -1;
	}
	int rc = nu54_hw_v2_boot_check(&hw_v2_mode, &hw_v2_wipe_ops);
	if (rc < 0) {
		status_led_event(NU54_EVENT_REFUSED);
		return -1;
	}
	return rc;
}

static void hw_v2_reboot_fn(struct k_work *ignored)
{
	(void)ignored;
	sys_reboot(SYS_REBOOT_COLD);
}

static K_WORK_DELAYABLE_DEFINE(hw_v2_reboot_work, hw_v2_reboot_fn);

static void hw_v2_schedule_factory_reboot(bool attested)
{
	initialized = false;
	ready = false;
	enrollment_window = 0;
	recovery_window = 0;
	hw_v2_rebooting = true;
	atomic_set(&pending_prompt, 0);
	board_io_set_prompt(0);
	status_led_clear();
	if (attested) {
		status_led_reset_done();
	} else {
		status_led_event(NU54_EVENT_REFUSED);
	}
	k_work_reschedule(&hw_v2_reboot_work, K_MSEC(4000));
}

static int hw_v2_build_telemetry(uint8_t frame_buf[NU54_HW_TELEMETRY_SIZE])
{
	nu54_hw_v2_telemetry tel = {0};
	nu54_hw_v2_sw_telemetry(&tel.sw_raw_mask, &tel.sw_debounced_mask, &tel.sw_chord_mask, &tel.last_hold_ms);
	nu54_hw_v2_led_telemetry(&tel.led_active_mask, &tel.led_pattern_id);
	int32_t wait = device_recovery_pin_wait();
	tel.device_mode = hw_v2_mode.device_mode;
	tel.pin_fail_count = device_recovery_pin_fail_count();
	tel.pin_locked_state = wait == DEVICE_PIN_LOCKED ? NU54_PIN_STATE_LOCKED :
			       wait == DEVICE_PIN_LOCKED_RETURNED ? NU54_PIN_STATE_LOCKED_RETURNED :
			       wait > 0 ? NU54_PIN_STATE_WAIT : NU54_PIN_STATE_OK;
	tel.pin_wait_rem_sec = (wait > 0 && !DEVICE_PIN_IS_LOCKED(wait)) ?
			       (uint16_t)(wait > UINT16_MAX ? UINT16_MAX : wait) : 0u;
	tel.ble_epoch = link.epoch[0];
	tel.uptime_ms = (uint64_t)k_uptime_get();
	return nu54_hw_v2_telemetry_encode(&tel, frame_buf);
}

static void hw_v2_telemetry_push_fn(struct k_work *ignored)
{
	(void)ignored;
	k_mutex_lock(&pilot_lock, K_FOREVER);
	if (connection && bound && !link.closed && profile == NU54_V2_MANAGEMENT &&
	    hw_v2_telemetry_subscribed && link.telemetry_enabled) {
		uint64_t now = trusted_now();
		uint8_t frame_buf[NU54_HW_TELEMETRY_SIZE];
		if (now && !hw_v2_build_telemetry(frame_buf)) {
			nu54_v2_request note = {
				.command = NU54_V2_TELEMETRY_NOTIFY,
				.expires = now + 30u,
				.payload = frame_buf,
				.payload_length = sizeof(frame_buf),
			};
			note.id[0] = 'T';
			note.id[1] = 'E';
			note.id[2] = 'L';
			note.id[3] = 'M';
			sys_put_be32(++hw_v2_telemetry_seq, note.id + 4);
			(void)nu54_v2_link_send(&link, &note, send_frame, NULL);
		}
	}
	k_mutex_unlock(&pilot_lock);
}

static void hw_v2_telemetry_on_change(void)
{
	if (hw_v2_telemetry_subscribed) {
		(void)k_work_submit(&hw_v2_telemetry_work);
	}
}

#if defined(CONFIG_NU54_SPENDING_HD)
static int hw_v2_load_accounts(nu54_spend_accounts *accounts)
{
	uint8_t buf[NU54_SPEND_CHAINS_REPLY_SIZE];
	if (!accounts || device_spending_hd_chains(buf, 0)) return -1;
	for (size_t i = 0; i < NU54_SPEND_CHAINS; ++i) {
		accounts->counts[i] = buf[2u + i * NU54_SPEND_CHAIN_INFO_SIZE + 22u];
	}
	return 0;
}

static int hw_v2_btc_hash256(const uint8_t *data, size_t len, uint8_t out[32])
{
	uint8_t first[32];
	return hash(data, len, first) || hash(first, sizeof(first), out) ? -1 : 0;
}

static int hw_v2_btc_derive_cb(void *wallet, uint32_t branch, uint32_t index, uint8_t pub[33], uint8_t hash20[20])
{
	(void)wallet;
	return device_spending_hd_btc_derive(branch, index, pub, hash20);
}

static int hw_v2_btc_sign_cb(void *wallet, const nu54_btc_input *in, uint8_t rs[64])
{
	(void)wallet;
	return device_spending_hd_btc_sign(in->branch, in->index, in->pubkey, in->digest, rs);
}

static int hw_v2_btc_policy_build(nu54_btc_policy *pol)
{
	uint8_t seed_digest[32];
	if (!pol || device_spending_hd_seed_digest(seed_digest)) return -1;
	*pol = (nu54_btc_policy){
		.hash256 = hw_v2_btc_hash256,
		.derive = hw_v2_btc_derive_cb,
		.wallet = NULL,
		.fingerprint = sys_get_le32(seed_digest),
		.coin = 1u,
		.account = 0u,
		.max_fee = HW_V2_BTC_MAX_FEE_SATS,
	};
	return 0;
}

static int hw_v2_stage_evm_return(const nu54_v2_request *request, uint64_t now, const nu54_vault *vault,
				  const nu54_install_policy *policy)
{
	if (hw_v2_mode.device_mode == NU54_DEVICE_MODE_FACTORY || hw_v2_pending.pending || enrollment.issued ||
	    !vault->enabled || !vault->record.generation || (vault->record.flags & NU54_VAULT_REVOKED) ||
	    !device_spending_address() || recovering ||
	    memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner)) ||
	    device_order_open(device_install_earliest(), k_uptime_get()) ||
	    next_prompt == (NU54_PILOT_PROMPT_MASK >> 1) - 1)
		return -1;
	uint8_t reg_ret[20];
	if (!device_spending_return_address(reg_ret)) return -1;
	nu54_hw_v2_return_evm_req req;
	nu54_spend_accounts accounts;
	nu54_evm_intent intent;
	if (nu54_hw_v2_return_evm_decode(request->payload, request->payload_length, &req) ||
	    hw_v2_load_accounts(&accounts))
		return -1;
	bool is_token = false;
	if (nu54_hw_v2_validate_evm_return(&req, &accounts, reg_ret, true, NULL, HW_V2_EVM_FEE_LIMIT_WEI, &intent)) {
		if (!policy || hw_v2_is_zero(policy->allowlist.token, 20) ||
		    nu54_hw_v2_validate_evm_return(&req, &accounts, reg_ret, true, policy->allowlist.token,
						   HW_V2_EVM_FEE_LIMIT_WEI, &intent))
			return -1;
		is_token = true;
	}
	uint32_t prompt = NU54_PILOT_PROMPT_MASK | ++next_prompt;
	mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
	hw_v2_pending.pending = true;
	hw_v2_pending.op = NU54_SPEND_RETURN_EVM_OP;
	hw_v2_pending.prompt = prompt;
	hw_v2_pending.generation = vault->record.generation;
	hw_v2_pending.expires = request->expires;
	memcpy(hw_v2_pending.session, link.epoch, sizeof(hw_v2_pending.session));
	memcpy(hw_v2_pending.request, request->id, sizeof(hw_v2_pending.request));
	hw_v2_pending.evm_chain = req.chain_code;
	hw_v2_pending.evm_index = req.account_index;
	hw_v2_pending.evm_rlp_len = req.rlp_len;
	hw_v2_pending.evm_is_token = is_token;
	memcpy(hw_v2_pending.evm_rlp, req.rlp, req.rlp_len);
	(void)now;
	atomic_set(&pending_prompt, (atomic_val_t)prompt);
	board_io_set_prompt(prompt);
	status_led_waiting(true);
	return 0;
}

static int hw_v2_stage_btc_return(const nu54_v2_request *request, uint64_t now, const nu54_vault *vault)
{
	if (hw_v2_mode.device_mode == NU54_DEVICE_MODE_FACTORY || hw_v2_pending.pending || enrollment.issued ||
	    !vault->enabled || !vault->record.generation || (vault->record.flags & NU54_VAULT_REVOKED) ||
	    !device_spending_address() || recovering ||
	    memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner)) ||
	    device_order_open(device_install_earliest(), k_uptime_get()) ||
	    next_prompt == (NU54_PILOT_PROMPT_MASK >> 1) - 1)
		return -1;
	uint8_t btc_script[NU54_BTC_RETURN_SCRIPT_MAX], btc_len = 0;
	if (!device_spending_btc_return(btc_script, &btc_len)) return -1;
	nu54_hw_v2_return_btc_req req;
	nu54_spend_accounts accounts;
	nu54_btc_policy btc_pol;
	nu54_btc_intent intent;
	if (nu54_hw_v2_return_btc_decode(request->payload, request->payload_length, &req) ||
	    hw_v2_load_accounts(&accounts) || hw_v2_btc_policy_build(&btc_pol) ||
	    nu54_hw_v2_validate_btc_return(&req, &accounts, btc_script, btc_len, &btc_pol, &intent))
		return -1;
	uint32_t prompt = NU54_PILOT_PROMPT_MASK | ++next_prompt;
	mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
	hw_v2_pending.pending = true;
	hw_v2_pending.op = NU54_SPEND_RETURN_BTC_OP;
	hw_v2_pending.prompt = prompt;
	hw_v2_pending.generation = vault->record.generation;
	hw_v2_pending.expires = request->expires;
	memcpy(hw_v2_pending.session, link.epoch, sizeof(hw_v2_pending.session));
	memcpy(hw_v2_pending.request, request->id, sizeof(hw_v2_pending.request));
	hw_v2_pending.btc_chain = req.chain_code;
	hw_v2_pending.btc_index = req.account_index;
	hw_v2_pending.btc_psbt_len = req.psbt_len;
	memcpy(hw_v2_pending.btc_psbt, req.psbt, req.psbt_len);
	memcpy(hw_v2_pending.btc_commitment, intent.commitment, 32);
	(void)now;
	atomic_set(&pending_prompt, (atomic_val_t)prompt);
	board_io_set_prompt(prompt);
	status_led_waiting(true);
	return 0;
}
#endif

static int hw_v2_handle_mode_lifecycle(nu54_v2_request *request, const nu54_vault *vault)
{
	nu54_hw_v2_mode_req mreq;
	uint8_t attest[NU54_MODE_ATTEST_SIZE];
	if (hw_v2_pending.pending || enrollment.issued ||
	    nu54_hw_v2_mode_req_decode(request->payload, request->payload_length, &mreq))
		return -1;

	switch (mreq.sub_op) {
	case NU54_MODE_SUBOP_GET_ATTESTATION:
		if (nu54_hw_v2_mode_attest_encode(mreq.sub_op, &hw_v2_mode, mreq.nonce, hw_v2_sign_ed25519, NULL,
						  attest))
			return -1;
		request->command = NU54_V2_REPLY;
		request->payload = attest;
		request->payload_length = sizeof(attest);
		return nu54_v2_link_send(&link, request, send_frame, NULL);

	case NU54_MODE_SUBOP_ENTER_PERSONAL_OWNER: {
		if (hw_v2_mode.device_mode != NU54_DEVICE_MODE_FACTORY ||
		    next_prompt == (NU54_PILOT_PROMPT_MASK >> 1) - 1)
			return -1;
		uint32_t prompt = NU54_PILOT_PROMPT_MASK | ++next_prompt;
		mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
		hw_v2_pending.pending = true;
		hw_v2_pending.op = NU54_MODE_LIFECYCLE_OP;
		hw_v2_pending.prompt = prompt;
		hw_v2_pending.generation = vault->record.generation;
		hw_v2_pending.expires = request->expires;
		memcpy(hw_v2_pending.session, link.epoch, sizeof(hw_v2_pending.session));
		memcpy(hw_v2_pending.request, request->id, sizeof(hw_v2_pending.request));
		hw_v2_pending.mode_req = mreq;
		atomic_set(&pending_prompt, (atomic_val_t)prompt);
		board_io_set_prompt(prompt);
		status_led_waiting(true);
		return 0;
	}

	case NU54_MODE_SUBOP_ENTER_RENTAL_PROV: {
		uint8_t op_pub[32], chal_in[NU54_MODE_RENTAL_CHAL_INPUT_SIZE], chal_hash[32];
		if (!hw_v2_commissioned_operator_pub(op_pub) ||
		    nu54_hw_v2_enter_rental(&hw_v2_mode, mreq.rental_gen, mreq.signature,
					    hw_v2_verify_operator_ed25519, NULL, hw_v2_save_mode_state, NULL) ||
		    nu54_hw_v2_mode_rental_challenge_input(mreq.rental_gen, op_pub, chal_in) ||
		    hash(chal_in, sizeof(chal_in), chal_hash) ||
		    nu54_hw_v2_mode_attest_encode(mreq.sub_op, &hw_v2_mode, chal_hash, hw_v2_sign_ed25519, NULL,
						  attest))
			return -1;
		request->command = NU54_V2_REPLY;
		request->payload = attest;
		request->payload_length = sizeof(attest);
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}

	case NU54_MODE_SUBOP_ZEROIZE_FACTORY: {
		if (hw_v2_mode.device_mode == NU54_DEVICE_MODE_FACTORY ||
		    device_order_open(device_install_earliest(), k_uptime_get()))
			return -1;
		if (mreq.has_op_sig) {
			/* 98B operator-signed wipe (mandatory in RENTAL, also allowed in PERSONAL). */
			if (nu54_hw_v2_authorize_wipe(&hw_v2_mode, &mreq, false, false, hash,
						      hw_v2_verify_operator_ed25519, NULL))
				return -1;
			uint8_t seed_digest[32] = {0};
#if defined(CONFIG_NU54_SPENDING_HD)
			(void)device_spending_hd_seed_digest(seed_digest);
#endif
			if (nu54_hw_v2_zeroize(&hw_v2_mode, seed_digest, mreq.nonce, &hw_v2_wipe_ops) ||
			    nu54_hw_v2_mode_attest_encode(mreq.sub_op, &hw_v2_mode, mreq.nonce, hw_v2_sign_ed25519,
							  NULL, attest))
				return -1;
			request->command = NU54_V2_REPLY;
			request->payload = attest;
			request->payload_length = sizeof(attest);
			int sent = nu54_v2_link_send(&link, request, send_frame, NULL);
			hw_v2_schedule_factory_reboot(sent == 0);
			return sent == 0 ? 0 : -1;
		}
		/* 34B owner wipe: forbidden in RENTAL mode; requires local SW1 + PIN in PERSONAL mode. */
		if (hw_v2_mode.device_mode != NU54_DEVICE_MODE_PERSONAL ||
		    !vault->enabled || !vault->record.generation || (vault->record.flags & NU54_VAULT_REVOKED) ||
		    memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner)) ||
		    next_prompt == (NU54_PILOT_PROMPT_MASK >> 1) - 1)
			return -1;
		uint32_t prompt = NU54_PILOT_PROMPT_MASK | ++next_prompt;
		mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
		hw_v2_pending.pending = true;
		hw_v2_pending.op = NU54_MODE_LIFECYCLE_OP;
		hw_v2_pending.prompt = prompt;
		hw_v2_pending.generation = vault->record.generation;
		hw_v2_pending.expires = request->expires;
		memcpy(hw_v2_pending.session, link.epoch, sizeof(hw_v2_pending.session));
		memcpy(hw_v2_pending.request, request->id, sizeof(hw_v2_pending.request));
		hw_v2_pending.mode_req = mreq;
		atomic_set(&pending_prompt, (atomic_val_t)prompt);
		board_io_set_prompt(prompt);
		status_led_waiting(true);
		return 0;
	}

	default:
		return -1;
	}
}

static int hw_v2_button(uint32_t prompt, bool approved)
{
	nu54_v2_request reply = {.command = NU54_V2_REPLY, .expires = link.pending_expiry};
	memcpy(reply.id, link.pending_id, sizeof(reply.id));
	if (!approved) {
		const uint8_t refused = 0;
		mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
		reply.payload = &refused;
		reply.payload_length = 1;
		nu54_v2_link_send(&link, &reply, send_frame, NULL);
		return -1;
	}
	const uint8_t op = hw_v2_pending.op;
	const uint8_t sub_op = hw_v2_pending.mode_req.sub_op;
	const bool locked = DEVICE_PIN_IS_LOCKED(device_recovery_pin_wait());
	/* Personal mode entry needs SW1 only; 0x88/0x89 allow SW1-only when PIN-locked (fixed return);
	 * 0x8d subOp=4 owner wipe ALWAYS requires both SW1 and PIN. */
	const bool skip_pin = (op == NU54_MODE_LIFECYCLE_OP && sub_op == NU54_MODE_SUBOP_ENTER_PERSONAL_OWNER) ||
			      (locked && (op == NU54_SPEND_RETURN_EVM_OP || op == NU54_SPEND_RETURN_BTC_OP));
	int pin = skip_pin ? 0 : pilot_pin(false, prompt);
	const nu54_vault *vault = device_vault_owner();
	const nu54_install_policy *policy = device_install_policy();
	uint64_t now = trusted_now();
	if (pin || !hw_v2_pending.pending || prompt != hw_v2_pending.prompt ||
	    prompt != (uint32_t)atomic_get(&pending_prompt) || !connection || pay_link_waiting() || !policy ||
	    !now || now >= hw_v2_pending.expires || link.pending_expiry != hw_v2_pending.expires ||
	    memcmp(link.epoch, hw_v2_pending.session, sizeof(hw_v2_pending.session)) ||
	    memcmp(link.pending_id, hw_v2_pending.request, sizeof(hw_v2_pending.request))) {
		mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
		return -1;
	}

	if (op == NU54_MODE_LIFECYCLE_OP) {
		nu54_hw_v2_mode_req mreq = hw_v2_pending.mode_req;
		mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
		uint8_t attest[NU54_MODE_ATTEST_SIZE];
		if (mreq.sub_op == NU54_MODE_SUBOP_ENTER_PERSONAL_OWNER) {
			if (nu54_hw_v2_enter_personal(&hw_v2_mode, true, hw_v2_save_mode_state, NULL) ||
			    nu54_hw_v2_mode_attest_encode(mreq.sub_op, &hw_v2_mode, mreq.owner_hash, hw_v2_sign_ed25519,
							  NULL, attest))
				return -1;
			reply.payload = attest;
			reply.payload_length = sizeof(attest);
			return nu54_v2_link_send(&link, &reply, send_frame, NULL);
		}
		if (mreq.sub_op == NU54_MODE_SUBOP_ZEROIZE_FACTORY) {
			if (device_order_open(device_install_earliest(), k_uptime_get()) ||
			    nu54_hw_v2_authorize_wipe(&hw_v2_mode, &mreq, true, true, hash, NULL, NULL))
				return -1;
			uint8_t seed_digest[32] = {0};
#if defined(CONFIG_NU54_SPENDING_HD)
			(void)device_spending_hd_seed_digest(seed_digest);
#endif
			if (nu54_hw_v2_zeroize(&hw_v2_mode, seed_digest, mreq.nonce, &hw_v2_wipe_ops) ||
			    nu54_hw_v2_mode_attest_encode(mreq.sub_op, &hw_v2_mode, mreq.nonce, hw_v2_sign_ed25519,
							  NULL, attest))
				return -1;
			reply.payload = attest;
			reply.payload_length = sizeof(attest);
			int sent = nu54_v2_link_send(&link, &reply, send_frame, NULL);
			reset_link();
			hw_v2_schedule_factory_reboot(sent == 0);
			return sent == 0 ? 0 : -1;
		}
		return -1;
	}

	(void)vault;
#if defined(CONFIG_NU54_SPENDING_HD)
	if (!vault->enabled || (vault->record.flags & NU54_VAULT_REVOKED) ||
	    vault->record.generation != hw_v2_pending.generation ||
	    device_order_open(device_install_earliest(), k_uptime_get())) {
		mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
		return -1;
	}

	if (op == NU54_SPEND_RETURN_EVM_OP) {
		uint8_t reg_ret[20], pub[33], from[20], raw_sig[64], sig65[65];
		uint8_t signed_tx[NU54_EVM_SIGNED_MAX];
		uint8_t evm_reply[NU54_RETURN_EVM_REPLY_HEADER_SIZE + NU54_EVM_SIGNED_MAX];
		size_t signed_len = 0, reply_len = 0;
		nu54_spend_accounts accounts;
		nu54_evm_intent intent;
		nu54_hw_v2_return_evm_req req = {
			.chain_code = hw_v2_pending.evm_chain,
			.account_index = hw_v2_pending.evm_index,
			.rlp_len = hw_v2_pending.evm_rlp_len,
			.rlp = hw_v2_pending.evm_rlp,
		};
		const uint8_t *tok = hw_v2_pending.evm_is_token ? policy->allowlist.token : NULL;
		const nu54_spend_chain *spec = nu54_spend_chain_get(req.chain_code);
		nu54_evm_policy evm_pol = {.chain = spec ? spec->chain_id : 0u,
					   .total_fee_limit = HW_V2_EVM_FEE_LIMIT_WEI};
		if (tok) memcpy(evm_pol.token, tok, 20);
		int rc = (!spec || !device_spending_return_address(reg_ret) || hw_v2_load_accounts(&accounts) ||
			  nu54_hw_v2_validate_evm_return(&req, &accounts, reg_ret, true, tok, HW_V2_EVM_FEE_LIMIT_WEI,
							 &intent) ||
			  device_spending_hd_sign_account(req.chain_code, req.account_index, intent.digest, pub, from,
							  raw_sig) ||
			  nu54_sig_finish(intent.digest, raw_sig, from, sig65) != NU54_SIG_OK ||
			  nu54_evm_serialize(req.rlp, req.rlp_len, &evm_pol, sig65, signed_tx, &signed_len) ||
			  nu54_hw_v2_return_evm_encode_reply(signed_tx, signed_len, evm_reply, sizeof(evm_reply),
							     &reply_len))
				 ? -1
				 : 0;
		mbedtls_platform_zeroize(raw_sig, sizeof(raw_sig));
		mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
		if (rc || (locked && device_recovery_pin_mark_returned())) return -1;
		reply.payload = evm_reply;
		reply.payload_length = reply_len;
		if (nu54_v2_link_send(&link, &reply, send_frame, NULL)) return -1;
		status_led_event(NU54_EVENT_SIGNED);
		return 0;
	}

	if (op == NU54_SPEND_RETURN_BTC_OP) {
		uint8_t btc_script[NU54_BTC_RETURN_SCRIPT_MAX], btc_len = 0;
		uint8_t signed_tx[NU54_BTC_SIGNED_MAX];
		uint8_t btc_reply[NU54_RETURN_BTC_REPLY_HEADER_SIZE + NU54_BTC_SIGNED_MAX];
		size_t signed_len = 0, reply_len = 0;
		nu54_spend_accounts accounts;
		nu54_btc_policy btc_pol;
		nu54_btc_intent intent;
		nu54_hw_v2_return_btc_req req = {
			.chain_code = hw_v2_pending.btc_chain,
			.account_index = hw_v2_pending.btc_index,
			.psbt_len = hw_v2_pending.btc_psbt_len,
			.psbt = hw_v2_pending.btc_psbt,
		};
		int rc = (!device_spending_btc_return(btc_script, &btc_len) || hw_v2_load_accounts(&accounts) ||
			  hw_v2_btc_policy_build(&btc_pol) ||
			  nu54_hw_v2_validate_btc_return(&req, &accounts, btc_script, btc_len, &btc_pol, &intent) ||
			  memcmp(intent.commitment, hw_v2_pending.btc_commitment, 32) ||
			  nu54_btc_finalize(req.psbt, req.psbt_len, &btc_pol, hw_v2_pending.btc_commitment,
					    hw_v2_btc_sign_cb, signed_tx, sizeof(signed_tx), &signed_len) ||
			  nu54_hw_v2_return_btc_encode_reply(signed_tx, signed_len, btc_reply, sizeof(btc_reply),
							     &reply_len))
				 ? -1
				 : 0;
		mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
		if (rc || (locked && device_recovery_pin_mark_returned())) return -1;
		reply.payload = btc_reply;
		reply.payload_length = reply_len;
		if (nu54_v2_link_send(&link, &reply, send_frame, NULL)) return -1;
		status_led_event(NU54_EVENT_SIGNED);
		return 0;
	}
#endif
	mbedtls_platform_zeroize(&hw_v2_pending, sizeof(hw_v2_pending));
	return -1;
}
#endif /* CONFIG_NU54_HW_V2 */

static int spending_request(const nu54_v2_request *request, uint64_t now, const nu54_vault *vault)
{
	uint8_t board[32], statement[NU54_SPEND_OPERATOR_STATEMENT_SIZE], known[20];
	const uint8_t op = request->payload[0];
	const bool operator_reset = op == NU54_SPEND_OPERATOR_RESET_OP;
	/* Only the operator's signed reset works for a phone that is not the enrolled owner. Every
	 * other action needs an owner and the wallet key the owner's registration made. */
	if (enrollment.issued || !vault->enabled || !vault->record.generation ||
	    (!reset_of_released(op, vault) &&
	     ((vault->record.flags & NU54_VAULT_REVOKED) || !device_spending_address())) ||
	    (!operator_reset && (recovering ||
	      memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner)))) ||
	    next_prompt == (NU54_PILOT_PROMPT_MASK >> 1) - 1) return -1;
	if (op != NU54_SPEND_SET_RETURN_OP && op != NU54_SPEND_PIN_CHANGE_OP && op != NU54_SPEND_ACCOUNT_ADD_OP &&
#if defined(CONFIG_NU54_HW_V2)
	    op != NU54_SPEND_SET_BTC_RETURN_OP &&
#endif
	    device_order_open(device_install_earliest(), k_uptime_get())) return -1;
	if (op == NU54_SPEND_RETURN_OP && !device_spending_return_address(known)) return -1;
	if (op == NU54_SPEND_SET_RETURN_OP && device_spending_return_address(known)) return -1;
#if defined(CONFIG_NU54_HW_V2)
	if (op == NU54_SPEND_RETURN_V2_OP) {
#if defined(CONFIG_NU54_SPENDING_HD)
		nu54_hw_v2_return_v2_req v2_req;
		nu54_spend_accounts accounts;
		uint8_t vault_addr[20] = {0};
		const bool evm_return_set = device_spending_return_address(known);
		const bool vault_set = hw_v2_commissioned_vault(vault_addr);
		const bool pin_locked = DEVICE_PIN_IS_LOCKED(device_recovery_pin_wait());
		if (hw_v2_mode.device_mode == NU54_DEVICE_MODE_FACTORY ||
		    nu54_hw_v2_return_v2_decode(request->payload, request->payload_length, &v2_req) ||
		    hw_v2_load_accounts(&accounts) ||
		    nu54_hw_v2_return_v2_policy_check(&v2_req, &accounts, known, evm_return_set, vault_addr, vault_set,
						      pin_locked, now, device_install_earliest()))
			return -1;
#else
		return -1;
#endif
	}
	if (op == NU54_SPEND_SET_BTC_RETURN_OP) {
		uint8_t btc_existing[NU54_BTC_RETURN_SCRIPT_MAX];
		uint8_t btc_len = 0;
		if (device_spending_btc_return(btc_existing, &btc_len)) return -1;
	}
#endif
	if (operator_reset) {
		bool live = k_uptime_get() < reset_nonce_until && reset_nonce_generation == vault->record.generation;
		reset_nonce_until = 0; /* one try per nonce */
		if (!live || request->payload_length != 97 || memcmp(request->payload + 1, reset_nonce, 32) ||
		    hash(vault->record.identity, sizeof(vault->record.identity), board)) return -1;
		nu54_spend_operator_statement(board, vault->record.generation, reset_nonce, statement);
		if (device_install_verify_authority(statement, sizeof(statement), request->payload + 33)) return -1;
	}
	uint32_t prompt = NU54_PILOT_PROMPT_MASK | ++next_prompt;
	if (nu54_spend_stage(&spend_action, &link, request, now, device_install_earliest(), vault->record.generation, prompt))
		return -1;
	atomic_set(&pending_prompt, (atomic_val_t)prompt);
	board_io_set_prompt(prompt);
	status_led_waiting(true);
	return 0;
}

/* Called with the pilot lock held once, and does not return. */
static void spending_erase_and_reboot(void)
{
	/* An unfinished erase leaves its mark, and the restart continues it. */
	const bool erased = device_spending_erase() == 0;
	/* Nothing starts any more in this boot: no session, no installation, no window. */
	initialized = false;
	ready = false;
	enrollment_window = 0;
	recovery_window = 0;
	status_led_clear();
	if (erased) status_led_reset_done();
	else status_led_event(NU54_EVENT_REFUSED);
	/* The lamp runs on the system work queue. The TLS work item of the session that asked for the
	 * reset is still queued there and waits for this lock, so the lock is given up while the
	 * result is shown. */
	k_mutex_unlock(&pilot_lock);
	k_msleep(4000);
	sys_reboot(SYS_REBOOT_COLD);
}

static int spending_button(uint32_t prompt, bool approved)
{
	nu54_spend_action action;
	nu54_v2_request reply = {.command = NU54_V2_REPLY, .expires = link.pending_expiry};
	const nu54_vault *vault = device_vault_owner();
	uint8_t answer[1 + 20 + 65] = {spend_action.op};
	memcpy(reply.id, link.pending_id, sizeof(reply.id));
	reply.payload = answer;
	if (!approved) {
		memset(&spend_action, 0, sizeof(spend_action));
		answer[0] = 0;
		reply.payload_length = 1;
		nu54_v2_link_send(&link, &reply, send_frame, NULL);
		return -1;
	}
	/* The operator resets a board whose PIN is forgotten, so that action skips the PIN. A locked
	 * board sends what it holds to its fixed return address on SW1 alone: nobody can enter its PIN
	 * any more, and that address was fixed with the PIN at registration. */
	const bool locked = DEVICE_PIN_IS_LOCKED(device_recovery_pin_wait());
	/* Adding an account takes SW1 alone (owner decision 2026-12-01): it moves no money. */
	int pin = spend_action.op == NU54_SPEND_OPERATOR_RESET_OP || spend_action.op == NU54_SPEND_ACCOUNT_ADD_OP ||
		  (locked && (spend_action.op == NU54_SPEND_RETURN_OP
#if defined(CONFIG_NU54_HW_V2)
			      || spend_action.op == NU54_SPEND_RETURN_V2_OP
#endif
			      )) ? 0 : pilot_pin(false, prompt);
	if (pin) {
		if (spend_action.op == NU54_SPEND_PIN_CHANGE_OP && prompt == (uint32_t)atomic_get(&pending_prompt) &&
		    connection && !pay_link_waiting() && (!owner_idle.generation || session_live(k_uptime_get()))) {
#if defined(__ZEPHYR__) || defined(NU54_TEST_PIN_ERR_REASON)
			uint8_t err_code = (uint8_t)device_recovery_pin_last_error();
			if (err_code == 0x00u) {
				int32_t wait_now = device_recovery_pin_wait();
				err_code = DEVICE_PIN_IS_LOCKED(wait_now) ? 0x03u : (wait_now > 0 ? 0x02u : 0x01u);
			}
#else
			int32_t wait_now = device_recovery_pin_wait();
			uint8_t err_code = DEVICE_PIN_IS_LOCKED(wait_now) ? 0x03u : (wait_now > 0 ? 0x02u : 0x01u);
#endif
			uint8_t pin_err[3] = {NU54_SPEND_PIN_CHANGE_OP, 0x01u, err_code};
			reply.payload = pin_err;
			reply.payload_length = sizeof(pin_err);
			(void)nu54_v2_link_send(&link, &reply, send_frame, NULL);
		}
		return -1;
	}
	if (prompt != (uint32_t)atomic_get(&pending_prompt) || !connection || pay_link_waiting() ||
	    !device_install_policy() || !vault->enabled ||
	    ((vault->record.flags & NU54_VAULT_REVOKED) && !reset_of_released(spend_action.op, vault)) ||
	    (recovering && k_uptime_get() >= recovery_window) ||
	    !nu54_spend_consume(&spend_action, &link, trusted_now(), vault->record.generation, prompt, &action)) return -1;
	if (action.op == NU54_SPEND_SET_RETURN_OP) {
		if (device_spending_set_return(action.address)) return -1;
		memcpy(answer + 1, action.address, 20);
		reply.payload_length = 21;
		return nu54_v2_link_send(&link, &reply, send_frame, NULL);
	}
#if defined(CONFIG_NU54_HW_V2)
	if (action.op == NU54_SPEND_SET_BTC_RETURN_OP) {
		uint8_t btc_reply[NU54_BTC_RETURN_HEADER + NU54_BTC_RETURN_SCRIPT_MAX];
		size_t btc_used = 0;
		if (device_spending_set_btc_return(action.btc_script, action.btc_script_len) ||
		    nu54_hw_v2_btc_return_encode_reply(true, action.btc_script, action.btc_script_len, btc_reply,
						       sizeof(btc_reply), &btc_used))
			return -1;
		reply.payload = btc_reply;
		reply.payload_length = btc_used;
		return nu54_v2_link_send(&link, &reply, send_frame, NULL);
	}
#endif
	if (action.op == NU54_SPEND_PIN_CHANGE_OP) {
		/* The old PIN matched above. The new one is entered twice, under the same guard. */
		const bool guarded = owner_idle.generation != 0;
		k_mutex_unlock(&pilot_lock);
		int changed = device_recovery_pin_replace(guarded ? owner_pin_live : NULL, &prompt);
		k_mutex_lock(&pilot_lock, K_FOREVER);
		if (changed) {
			if (prompt == (uint32_t)atomic_get(&pending_prompt) && connection && !pay_link_waiting() &&
			    (!guarded || session_live(k_uptime_get()))) {
#if defined(__ZEPHYR__) || defined(NU54_TEST_PIN_ERR_REASON)
				uint8_t err_code = (uint8_t)device_recovery_pin_last_error();
				if (err_code == 0x00u) {
					int32_t wait_now = device_recovery_pin_wait();
					err_code = DEVICE_PIN_IS_LOCKED(wait_now) ? 0x03u : (wait_now > 0 ? 0x02u : 0x01u);
				}
#else
				int32_t wait_now = device_recovery_pin_wait();
				uint8_t err_code = DEVICE_PIN_IS_LOCKED(wait_now) ? 0x03u : (wait_now > 0 ? 0x02u : 0x01u);
#endif
				uint8_t pin_err[3] = {NU54_SPEND_PIN_CHANGE_OP, 0x01u, err_code};
				reply.payload = pin_err;
				reply.payload_length = sizeof(pin_err);
				(void)nu54_v2_link_send(&link, &reply, send_frame, NULL);
			}
			return -1;
		}
		if (guarded && !session_live(k_uptime_get())) return -1;
		reply.payload_length = 1;
		return nu54_v2_link_send(&link, &reply, send_frame, NULL);
	}
#if defined(CONFIG_NU54_SPENDING_HD)
	if (action.op == NU54_SPEND_ACCOUNT_ADD_OP) {
		uint8_t added[1 + NU54_SPEND_ENTRY_SIZE] = {NU54_SPEND_ACCOUNT_ADD_OP};
		if (!device_spending_address() || device_spending_hd_add(action.chain, action.index, added + 1)) return -1;
		reply.payload = added;
		reply.payload_length = sizeof(added);
		if (nu54_v2_link_send(&link, &reply, send_frame, NULL)) return -1;
		status_led_event(NU54_EVENT_SIGNED);
		return 0;
	}
#endif
	if (device_order_open(device_install_earliest(), k_uptime_get())) return -1;
	if (action.op == NU54_SPEND_RETURN_OP) {
		const nu54_install_policy *policy = device_install_policy();
		uint8_t preimage[NU54_LOCAL_PREIMAGE_SIZE], digest[32], raw[64];
		const uint8_t *account = device_spending_address();
		if (!policy || !policy->allowlist.commercial_testnet || !account ||
		    !device_spending_return_address(answer + 1)) return -1;
		nu54_spend_return_preimage(policy->allowlist.token, account, answer + 1, action.amount,
					   action.valid_before, action.nonce, preimage);
		nu54_keccak256(preimage, sizeof(preimage), digest);
		if (device_spending_sign(digest, raw) ||
		    nu54_sig_finish(digest, raw, account, answer + 21) != NU54_SIG_OK) return -1;
		/* Before the phone has it: from here a locked board may be reset by its buttons alone. */
		if (locked && device_recovery_pin_mark_returned()) return -1;
		reply.payload_length = sizeof(answer);
		if (nu54_v2_link_send(&link, &reply, send_frame, NULL)) return -1;
		status_led_event(NU54_EVENT_SIGNED);
		return 0;
	}
#if defined(CONFIG_NU54_HW_V2) && defined(CONFIG_NU54_SPENDING_HD)
	if (action.op == NU54_SPEND_RETURN_V2_OP) {
		uint8_t reg_return[20] = {0}, vault_addr[20] = {0};
		uint8_t pubkey[33], from[20], preimage[NU54_LOCAL_PREIMAGE_SIZE];
		uint8_t digest[32], raw[64], sig65[65], v2_reply[NU54_RETURN_V2_REPLY_SIZE];
		nu54_spend_accounts accounts;
		nu54_hw_v2_return_v2_req v2_req = {
			.chain_code = action.chain,
			.account_index = action.index,
			.chain_id = action.chain_id,
			.valid_after = action.valid_after,
			.valid_before = action.valid_before,
			.name_len = action.token_name_len,
			.ver_len = action.token_ver_len,
		};
		memcpy(v2_req.token_contract, action.token, 20);
		memcpy(v2_req.to_address, action.address, 20);
		memcpy(v2_req.amount, action.amount_u256, 32);
		memcpy(v2_req.nonce, action.nonce, 32);
		memcpy(v2_req.name, action.token_name, action.token_name_len);
		memcpy(v2_req.version, action.token_ver, action.token_ver_len);
		const bool evm_return_set = device_spending_return_address(reg_return);
		const bool vault_set = hw_v2_commissioned_vault(vault_addr);
		const bool to_vault = nu54_hw_v2_return_v2_is_vault(&v2_req, vault_addr, vault_set);
		if (hw_v2_load_accounts(&accounts) ||
		    nu54_hw_v2_return_v2_policy_check(&v2_req, &accounts, reg_return, evm_return_set, vault_addr,
						      vault_set, locked, trusted_now(), device_install_earliest()) ||
		    device_spending_hd_derive_account(action.chain, action.index, pubkey, from) ||
		    nu54_hw_v2_return_v2_preimage_for(&v2_req, from, to_vault, preimage))
			return -1;
		nu54_keccak256(preimage, sizeof(preimage), digest);
		if (device_spending_hd_sign_account(action.chain, action.index, digest, pubkey, from, raw) ||
		    nu54_sig_finish(digest, raw, from, sig65) != NU54_SIG_OK ||
		    nu54_hw_v2_return_v2_encode_reply(0, sig65, v2_reply)) {
			mbedtls_platform_zeroize(raw, sizeof(raw));
			return -1;
		}
		mbedtls_platform_zeroize(raw, sizeof(raw));
		if (locked && device_recovery_pin_mark_returned()) return -1;
		reply.payload = v2_reply;
		reply.payload_length = sizeof(v2_reply);
		if (nu54_v2_link_send(&link, &reply, send_frame, NULL)) return -1;
		status_led_event(NU54_EVENT_SIGNED);
		return 0;
	}
#endif
	reply.payload_length = 1; /* the phone learns that the reset starts; the board then restarts */
	nu54_v2_link_send(&link, &reply, send_frame, NULL);
	reset_link();
	spending_erase_and_reboot();
	return 0;
}

void device_pilot_button_reset(void)
{
	k_mutex_lock(&pilot_lock, K_FOREVER);
	const nu54_vault *vault = device_vault_owner();
	/* A revoked owner's board can still be reset by whoever knows its PIN; nothing else could free it. */
	bool allowed = vault->enabled && vault->record.generation && !(vault->record.flags & NU54_VAULT_RELEASED) &&
		       !approval.pending && !enrollment.issued && !spend_action.pending && !clock_wait.pending &&
#if defined(CONFIG_NU54_HW_V2)
		       !hw_v2_pending.pending && !hw_v2_rebooting &&
#endif
		       !pay_link_waiting() && !device_order_open(device_install_earliest(), k_uptime_get());
	if (allowed) reset_link();
	/* A locked board that sent its balance to the return address is reset without the PIN. Before
	 * that return the PIN is asked for, which a locked board refuses with its lock light. */
	const bool returned = device_recovery_pin_wait() == DEVICE_PIN_LOCKED_RETURNED;
	k_mutex_unlock(&pilot_lock);
	if (!allowed || (!returned && device_recovery_pin(false))) {
		status_led_event(NU54_EVENT_REFUSED);
		return;
	}
	status_led_reset_armed(true);
	const int64_t until = k_uptime_get() + 10000;
	bool confirmed = false;
	while (!confirmed && k_uptime_get() < until) {
		board_button_event_t event;
		if (board_button_wait(&event, 100)) continue;
		if (event.button != 0 || event.event != NU54_BTN_LONG) break; /* anything else cancels */
		confirmed = true;
	}
	status_led_reset_armed(false);
	if (!confirmed) {
		status_led_event(NU54_EVENT_REFUSED);
		return;
	}
	k_mutex_lock(&pilot_lock, K_FOREVER);
	/* A phone may have connected while the PIN was entered. */
	if (!approval.pending && !spend_action.pending && !clock_wait.pending &&
#if defined(CONFIG_NU54_HW_V2)
	    !hw_v2_pending.pending && !hw_v2_rebooting &&
#endif
	    !device_order_open(device_install_earliest(), k_uptime_get())) {
		reset_link();
		spending_erase_and_reboot();
	} else {
		status_led_event(NU54_EVENT_REFUSED);
	}
	k_mutex_unlock(&pilot_lock);
}
#endif

#if defined(CONFIG_NU54_SPENDING_HD)
/* The accounts of the seed (core/include/nu54_spend_accounts.h). Only the registered owner's phone,
 * in its own session, may read them or ask for one more; nothing here returns the seed or a word. */
static int spending_accounts(nu54_v2_request *request, uint64_t now, const nu54_vault *vault,
			     const nu54_install_policy *policy)
{
	static uint8_t answer[DEVICE_SPENDING_HD_ACCOUNTS_MAX];
	const uint8_t op = request->payload[0], *body = request->payload + 1;
	size_t used = 0;
	if (!device_spending_address() || recovering || enrollment.issued || !vault->enabled ||
	    !vault->record.generation || (vault->record.flags & NU54_VAULT_REVOKED) || link.peer != NU54_V2_OWNER ||
	    memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner))) return -1;
	switch (op) {
	case NU54_SPEND_CHAINS_OP:
		if (request->payload_length != 1 || device_spending_hd_chains(answer, op)) return -1;
		used = NU54_SPEND_CHAINS_REPLY_SIZE;
		break;
	case NU54_SPEND_ACCOUNTS_OP:
		if (request->payload_length != 1 || device_spending_hd_accounts(op, answer, sizeof(answer), &used)) return -1;
		break;
	case NU54_SPEND_ACCOUNT_ADD_OP: {
		if (request->payload_length != 6) return -1;
		const int state = device_spending_hd_check(body[0], sys_get_be32(body + 1));
		/* A phone that lost the answer asks again; an active account needs no second press. */
		if (state == 0) return spending_request(request, now, vault);
		answer[0] = op;
		if (state != 1 || device_spending_hd_add(body[0], sys_get_be32(body + 1), answer + 1)) return -1;
		used = 1 + NU54_SPEND_ENTRY_SIZE;
		break;
	}
	case NU54_SPEND_ACCOUNT_PROOF_OP: {
		uint8_t statement[NU54_SPEND_STATEMENT_SIZE];
		uint8_t *entry = answer + 1, *signature = entry + NU54_SPEND_ENTRY_SIZE;
		/* As 0x79: a brief request under a testnet grant, the account key and the board both sign. */
		if (request->payload_length != NU54_SPEND_PROOF_REQUEST_SIZE || !policy->allowlist.commercial_testnet ||
		    policy->payer_role != NU54_V2_OWNER_ROLE || request->expires <= now ||
		    request->expires - now > NU54_PILOT_BRIEF_SECONDS ||
		    device_spending_hd_prove(body[0], sys_get_be32(body + 1), body + 5, entry, signature) ||
		    nu54_spend_proof_statement(body[0], sys_get_be32(body + 1), body + 5, entry + 5, entry + 38, signature,
					       statement) ||
		    device_install_account_statement(statement, sizeof(statement), signature + 65)) return -1;
		answer[0] = op;
		used = NU54_SPEND_PROOF_REPLY_SIZE;
		break;
	}
	default:
		return -1;
	}
	request->command = NU54_V2_REPLY;
	request->payload = answer;
	request->payload_length = used;
	return nu54_v2_link_send(&link, request, send_frame, NULL);
}
#endif

static int manage(nu54_v2_request *request, uint64_t now, const nu54_install_policy *policy)
{
	nu54_vault *vault = device_vault_owner();
	uint8_t status[NU54_OWNER_STATUS_SIZE + 20 + 48];
	const uint8_t *response = status;
	size_t response_length = NU54_OWNER_STATUS_SIZE;
	if (!request->payload_length || profile != NU54_V2_MANAGEMENT || approval.pending) return -1;
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA)
	if (limits_approval.pending) return -1;
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
	if (finality_approval.pending) return -1;
#endif
#endif
	if (recovering && (k_uptime_get() >= recovery_window ||
	    (request->payload[0] != 1 && request->payload[0] != 2 && request->payload[0] != 3 &&
	     request->payload[0] != 7
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	     && request->payload[0] != NU54_SPEND_RESET_NONCE_OP && request->payload[0] != NU54_SPEND_OPERATOR_RESET_OP
	     /* A new phone checks the original board in a lost-phone replacement (decision of 2026-12-02). */
	     && request->payload[0] != NU54_OWNER_DOCUMENT_OP
#endif
	     ))) return -1;
	switch (request->payload[0]) {
	case NU54_OWNER_IDLE_OP: {
		if (!owner_idle.generation || request->payload_length != 1 || !session_live(k_uptime_get())) return -1;
		uint8_t reply[] = {NU54_OWNER_IDLE_OP, 1, NU54_OWNER_IDLE_FLAGS, 0, NU54_OWNER_IDLE_SECONDS};
		request->command = NU54_V2_REPLY;
		request->payload = reply;
		request->payload_length = sizeof(reply);
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}

#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA)
#if !defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
	case NU54_LIMIT_SET_READ_OP:
	case NU54_LIMIT_SET_CHANGE_OP:
	case NU54_LIMIT_SET_CAPS_OP:
	case NU54_LIMIT_SET_ACTIVATE_OP:
		return manage_limit_set(request, vault);
#endif
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
	case OWNER_FINALITY_ENROLL_OP: {
		uint8_t board[32],address[20];
		if(recovering || enrollment.issued || !vault->enabled || !vault->record.generation ||
		   !(vault->record.flags & NU54_VAULT_PERSONAL) || (vault->record.flags & NU54_VAULT_REVOKED) ||
		   request->payload_length!=1+NU54_FINALITY_GRANT_SIZE+64 || !device_owner_finality_platform_qualified() ||
		   hash(vault->record.identity,sizeof(vault->record.identity),board) ||
		   !device_owner_limits_is_fresh_ps(board,vault->record.generation) || !device_hd_public_address(address) ||
		   nu54_finality_grant_parse(request->payload+1,NU54_FINALITY_GRANT_SIZE,&finality_enrollment) ||
		   memcmp(finality_enrollment.board,board,32) || finality_enrollment.generation!=vault->record.generation ||
		   memcmp(finality_enrollment.signer,address,20) || request->expires>finality_enrollment.expires ||
		   next_prompt==(NU54_PILOT_PROMPT_MASK >> 1)-1 || owner_random(finality_enrollment.challenge,32))return -1;
		memcpy(finality_enrollment.session,link.epoch,16);memcpy(finality_enrollment.request,request->id,16);
		memcpy(finality_issuer_proof,request->payload+1+NU54_FINALITY_GRANT_SIZE,64);
		uint32_t prompt=NU54_PILOT_PROMPT_MASK | ++next_prompt;
		if(nu54_finality_enrollment_stage(&finality_enrollment,device_install_earliest(),device_install_now(),prompt,&finality_approval,
		   hash,device_install_verify_authority,finality_issuer_proof,device_install_independent_finality_key,present_limits,NULL) ||
		   nu54_finality_enrollment_body(&finality_enrollment,finality_statement)) {nu54_local_approval_cancel(&finality_approval);return -1;}
		finality_displayed=false;return 0;
	}
	case OWNER_FINALITY_RESUME_OP: {
		uint8_t board[32],address[20],reply[2]={OWNER_FINALITY_RESUME_OP,0};
		if(request->payload_length!=1 || recovering || !vault->enabled || !vault->record.generation ||
		   !(vault->record.flags & NU54_VAULT_PERSONAL) || (vault->record.flags & NU54_VAULT_REVOKED) ||
		   hash(vault->record.identity,sizeof(vault->record.identity),board) || !device_hd_public_address(address))return -1;
		int result=device_owner_finality_resume_ps(board,vault->record.generation,address);
		if(result!=0 && result!=NU54_FINALITY_ALREADY)return -1;
		reply[1]=(uint8_t)(result==NU54_FINALITY_ALREADY?2:1);request->command=NU54_V2_REPLY;
		request->payload=reply;request->payload_length=2;return nu54_v2_link_send(&link,request,send_frame,NULL);
	}
#endif
	case OWNER_FINALITY_REPLACEMENT_OP: {
		uint8_t board[32],reply[2]={OWNER_FINALITY_REPLACEMENT_OP,0};nu54_finality_claim claim;
		const size_t header=1+NU54_FINALITY_REPLACEMENT_BODY_SIZE+64+4;
		if(recovering || enrollment.issued || !vault->enabled || !vault->record.generation ||
		   !(vault->record.flags & NU54_VAULT_PERSONAL) || (vault->record.flags & NU54_VAULT_REVOKED) ||
		   request->payload_length<header || hash(vault->record.identity,sizeof(vault->record.identity),board) ||
		   nu54_finality_replacement_parse(request->payload+1,NU54_FINALITY_REPLACEMENT_BODY_SIZE,&claim) ||
		   memcmp(claim.board,board,32) || claim.generation!=vault->record.generation)return -1;
		size_t original_len=sys_get_be16(request->payload+header-4),replacement_len=sys_get_be16(request->payload+header-2);
		if(!original_len || original_len>NU54_EVM_TX_MAX || !replacement_len || replacement_len>NU54_EVM_TX_MAX ||
		   request->payload_length!=header+original_len+replacement_len)return -1;
		int result=device_owner_finality_reconcile_replacement_ps(&claim,request->payload+header,original_len,
		  request->payload+header+original_len,replacement_len,request->payload+1+NU54_FINALITY_REPLACEMENT_BODY_SIZE,
		  device_install_earliest(),device_install_now());
		if(result!=0 && result!=NU54_FINALITY_ALREADY)return -1;
		reply[1]=(uint8_t)(result==NU54_FINALITY_ALREADY?2:1);request->command=NU54_V2_REPLY;
		request->payload=reply;request->payload_length=2;return nu54_v2_link_send(&link,request,send_frame,NULL);
	}
	case OWNER_FINALITY_RECONCILE_OP: {
		/* The signed finality claim is checked against the active owner on this
		 * authenticated management channel.  The v2 PS adapter remains
		 * unqualified and unprovisioned by default. */
		uint8_t board[32],reply[2]={OWNER_FINALITY_RECONCILE_OP,0};nu54_finality_claim claim;
		const size_t header=1+NU54_FINALITY_BODY_SIZE+64+2;
		if(recovering || enrollment.issued || !vault->enabled || !vault->record.generation ||
		   !(vault->record.flags & NU54_VAULT_PERSONAL) || (vault->record.flags & NU54_VAULT_REVOKED) ||
		   request->payload_length<header || hash(vault->record.identity,sizeof(vault->record.identity),board) ||
		   nu54_finality_parse(request->payload+1,NU54_FINALITY_BODY_SIZE,&claim) ||
		   memcmp(claim.board,board,32) || claim.generation!=vault->record.generation)return -1;
		size_t raw_length=sys_get_be16(request->payload+header-2);
		if(!raw_length || raw_length>NU54_EVM_TX_MAX || request->payload_length!=header+raw_length)return -1;
		int result=device_owner_finality_reconcile_ps(&claim,request->payload+header,raw_length,
		  request->payload+1+NU54_FINALITY_BODY_SIZE,device_install_earliest(),device_install_now());
		if(result!=0 && result!=NU54_FINALITY_ALREADY)return -1;
		reply[1]=(uint8_t)(result==NU54_FINALITY_ALREADY ? 2 : 1);request->command=NU54_V2_REPLY;
		request->payload=reply;request->payload_length=sizeof(reply);return nu54_v2_link_send(&link,request,send_frame,NULL);
	}
	case OWNER_LIMITS_READ_OP:
	case OWNER_LIMITS_CHANGE_OP:
	case OWNER_LIMITS_ACTIVATE_OP:
	case OWNER_LIMITS_INITIALIZE_OP: {
		uint8_t board[32], reply[176]={0};
		if (recovering || enrollment.issued || !vault->enabled || !vault->record.generation ||
		    !(vault->record.flags & NU54_VAULT_PERSONAL) || (vault->record.flags & NU54_VAULT_REVOKED) ||
		    hash(vault->record.identity,sizeof(vault->record.identity),board)) return -1;
		nu54_owner_limits stored;
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
		nu54_finality_state finality_state;
		int available=device_owner_finality_read_ps(board,vault->record.generation,&finality_state)==0;
		if(available)stored=finality_state.policy;
		if(request->payload[0]!=OWNER_LIMITS_READ_OP)return -1; /* V1 policy writes do not operate on V2. */
#else
		int available=device_owner_limits_read_ps(board,vault->record.generation,&stored)==0;
#endif
		if (request->payload[0] == OWNER_LIMITS_READ_OP) {
			if(request->payload_length!=1)return -1;
			reply[0]=OWNER_LIMITS_READ_OP;
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
			reply[1]=available ? 1 : (device_owner_finality_pending_ps(board,vault->record.generation) ? 4 :
              (device_owner_finality_platform_qualified() && device_owner_limits_is_fresh_ps(board,vault->record.generation) ? 3 : 0));
#else
			reply[1]=available ? 1 : (device_owner_limits_is_fresh_ps(board,vault->record.generation) ? 2 : 0);
#endif
			if (!available) {request->command=NU54_V2_REPLY; request->payload=reply; request->payload_length=2; return nu54_v2_link_send(&link,request,send_frame,NULL);}
			size_t off=2;
			memcpy(reply+off,board,32); off+=32;
			sys_put_be64(stored.generation,reply+off);off+=8; sys_put_be64(stored.revision,reply+off);off+=8;
			sys_put_be64(stored.chain,reply+off);off+=8; memcpy(reply+off,stored.asset,20);off+=20;
			memcpy(reply+off,stored.destination,20);off+=20; sys_put_be64(stored.per_transfer,reply+off);off+=8;
			sys_put_be64(stored.daily,reply+off);off+=8; sys_put_be64(stored.day_spent,reply+off);off+=8;
			reply[off++]=stored.change.pending;
			if(stored.change.pending) {sys_put_be64(stored.change.per_transfer,reply+off);off+=8;
			 sys_put_be64(stored.change.daily,reply+off);off+=8; sys_put_be64(stored.change.not_before,reply+off);off+=8;
			 memcpy(reply+off,stored.change.destination,20);off+=20;}
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
			reply[off++]=2; /* Explicit V2 capability, never interpreted as V1. */
#endif
			request->command=NU54_V2_REPLY;request->payload=reply;request->payload_length=off;
			return nu54_v2_link_send(&link,request,send_frame,NULL);
		}
		if (request->payload[0] == OWNER_LIMITS_INITIALIZE_OP) {
			if(available || nu54_limits_parse_initialize(request->payload,request->payload_length,&limits_change) || next_prompt==(NU54_PILOT_PROMPT_MASK >> 1)-1 ||
			   owner_random(limits_change.challenge,32))return -1;
#if defined(CONFIG_NU54_HD_RECOVERY)
			uint8_t fresh_address[20]; if(!device_hd_public_address(fresh_address))return -1;
#else
			return -1;
#endif
			limits_change.initialize=1;limits_change.generation=vault->record.generation;limits_change.revision=1;
			limits_change.expires=request->expires;limits_change.not_before=0;
			memcpy(limits_change.board,board,32);memcpy(limits_change.session,link.epoch,16);memcpy(limits_change.request,request->id,16);
			nu54_owner_limits baseline={.generation=limits_change.generation,.revision=1,.chain=limits_change.chain,
			 .per_transfer=limits_change.per_transfer,.daily=limits_change.daily};
			memcpy(baseline.board,board,32);memcpy(baseline.asset,limits_change.asset,20);memcpy(baseline.destination,limits_change.destination,20);
			uint32_t prompt=NU54_PILOT_PROMPT_MASK | ++next_prompt;
			if(device_owner_limits_initialize_stage_ps(&limits_change,device_install_earliest(),device_install_now(),prompt,
			 &limits_approval,hash,present_limits,NULL) || nu54_limit_change_statement(&baseline,&limits_change,limits_statement)) {
			 nu54_local_approval_cancel(&limits_approval);return -1;}
			limits_operation=OWNER_LIMITS_INITIALIZE_OP;limits_statement_length=NU54_LIMIT_CHANGE_STATEMENT_SIZE;
			limits_displayed=false;return 0;
		}
		if (!available) return -1;
		if (request->payload[0] == OWNER_LIMITS_ACTIVATE_OP) {
			if(request->payload_length!=1 || device_owner_limits_activate_ps(device_install_earliest(),device_install_now()))return -1;
			reply[0]=OWNER_LIMITS_ACTIVATE_OP; reply[1]=1; request->command=NU54_V2_REPLY;
			request->payload=reply;request->payload_length=2;return nu54_v2_link_send(&link,request,send_frame,NULL);
		}
		if(nu54_limits_parse_change(request->payload,request->payload_length,&limits_change) || next_prompt==(NU54_PILOT_PROMPT_MASK >> 1)-1 ||
		   request->expires>UINT64_MAX-NU54_LIMIT_CHANGE_DELAY || owner_random(limits_change.challenge,32))return -1;
		limits_change.initialize=0;limits_change.generation=stored.generation; limits_change.revision=stored.revision; limits_change.chain=stored.chain;
		limits_change.expires=request->expires; limits_change.not_before=request->expires+NU54_LIMIT_CHANGE_DELAY;
		memcpy(limits_change.board,board,32);memcpy(limits_change.asset,stored.asset,20);
		memcpy(limits_change.session,link.epoch,16);
		memcpy(limits_change.request,request->id,16);
		uint32_t prompt=NU54_PILOT_PROMPT_MASK | ++next_prompt;
		if(device_owner_limits_stage_ps(&limits_change,device_install_earliest(),device_install_now(),prompt,
		   &limits_approval,hash,present_limits,NULL) ||
		   nu54_limit_change_statement(&stored,&limits_change,limits_statement)) {nu54_local_approval_cancel(&limits_approval);return -1;}
		limits_operation=OWNER_LIMITS_CHANGE_OP;limits_statement_length=NU54_LIMIT_CHANGE_STATEMENT_SIZE;
		limits_displayed=false;
		return 0;
	}
#endif
#if defined(CONFIG_NU54_WALLET_CHAINS)
	case NU54_CHAIN_PUBLIC_OP:
	case NU54_CHAIN_BIP48_STATUS:
	case NU54_CHAIN_BIP48_REGISTER:
	case NU54_CHAIN_BIP48_SIGN:
	case NU54_CHAIN_TRANSFER_OP:
	case NU54_CHAIN_XPUB_OP: {
		uint8_t board[32], reply[NU54_CHAIN_INDEXED_REPLY_SIZE];
		if (recovering || enrollment.issued ||
		    !vault->enabled || !vault->record.generation ||
		    (vault->record.flags & NU54_VAULT_REVOKED)) return -1;
		if ((request->payload[0] == NU54_CHAIN_PUBLIC_OP || request->payload[0] == NU54_CHAIN_BIP48_STATUS)) {
			size_t used;
			if (device_chains_public(request, reply, &used)) return -1;
			request->command = NU54_V2_REPLY;
			request->payload = reply;
			request->payload_length = used;
			return nu54_v2_link_send(&link, request, send_frame, NULL);
		}
		if (next_prompt == (NU54_PILOT_PROMPT_MASK >> 1) - 1 ||
		    hash(vault->record.identity, sizeof(vault->record.identity), board)) return -1;
		uint32_t prompt = NU54_PILOT_PROMPT_MASK | ++next_prompt;
		return device_chains_stage(&chains, request, &link, MAX(now, device_install_wallet_replay_floor()), vault->record.generation, prompt, board);
	}
#endif
#if defined(CONFIG_NU54_HD_RECOVERY)
	case 12:
		if (request->payload_length != 1 || enrollment.issued || !vault->record.generation ||
		    device_install_public_authority(status + 1)) return -1;
		status[0] = 12;
		sys_put_be64(policy->revision, status + 66);
		request->command = NU54_V2_REPLY;
		request->payload = status;
		request->payload_length = 74;
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	case NU54_EVM_MARKET_ADDRESS_OP:
		if (request->payload_length != 1 || recovering || enrollment.issued || !device_hd_market_address(status + 1)) return -1;
		status[0] = NU54_EVM_MARKET_ADDRESS_OP;
		request->command = NU54_V2_REPLY;
		request->payload = status;
		request->payload_length = 21;
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	case NU54_EVM_MARKET_OP:
	case NU54_EVM_TRANSFER_OP:
	case NU54_EVM_REVOKE_OP:
	case NU54_EVM_EXTERNAL_OP:
	case NU54_EVM_DAPP_ALLOWANCE_OP:
	case NU54_EVM_SIWE_OP: {
		uint8_t address[20], board[32];
		bool market_scope = request->payload[0] == NU54_EVM_MARKET_OP;
		if (recovering || enrollment.issued || !(market_scope ? device_hd_market_address(address) : device_hd_public_address(address)) ||
		    next_prompt == (NU54_PILOT_PROMPT_MASK >> 1) - 1 ||
		    hash(vault->record.identity, sizeof(vault->record.identity), board)) return -1;
		uint32_t prompt = NU54_PILOT_PROMPT_MASK | ++next_prompt;
		if (market_scope)
			return device_evm_stage_market(&direct, request, &link, MAX(now, device_install_wallet_replay_floor()),
						       vault->record.generation, prompt, board, address);
		if (request->payload[0] == NU54_EVM_SIWE_OP)
			return device_evm_stage_login(&direct, request, &link, now, vault->record.generation, prompt, board, address);
		return device_evm_stage(&direct, request, &link, MAX(now, device_install_wallet_replay_floor()), vault->record.generation, prompt, board, address);
	}
#endif
#if defined(CONFIG_NU54_HD_RECOVERY)
	case 4:
	case 5:
	case 6: {
		uint8_t proof[1 + NU54_RECOVERY_ENVELOPE_MAX];
		size_t length;
		if (enrollment.issued || device_hd_command(&link, request, now, proof, &length)) return -1;
		request->command = NU54_V2_REPLY;
		request->payload = proof;
		request->payload_length = length;
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}
#endif
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	case NU54_SPEND_STATUS_OP: {
#if defined(CONFIG_NU54_HW_V2)
		uint8_t answer[NU54_SPEND_STATUS_V2_SIZE] = {0};
		uint8_t btc_script[NU54_BTC_RETURN_SCRIPT_MAX];
		uint8_t btc_len = 0;
		size_t used = 0;
		const uint8_t *account = device_spending_address();
		int32_t wait = device_recovery_pin_wait();
		nu54_hw_v2_status st = {0};
		const bool allow_zero_account = owner_absent(vault) || hw_v2_mode.device_mode == NU54_DEVICE_MODE_FACTORY;
		if (request->payload_length != 1 || wait < 0 ||
		    nu54_spend_status_account(account, allow_zero_account, st.primary_account)) return -1;
		st.evm_return_set = device_spending_return_address(st.evm_return_address);
		st.per_payment = policy->allowlist.max_amount;
		st.daily = CONFIG_NU54_SPENDING_DAILY_CAP;
		st.pin_wait = (uint32_t)wait;
		st.order_open = device_order_open(device_install_earliest(), k_uptime_get());
		st.left_today = device_order_daily_left(device_install_earliest());
		uint8_t caps = NU54_SPEND_CAP_SEND | NU54_SPEND_CAP_HW_TELEMETRY |
			       NU54_SPEND_CAP_MODE_LIFECYCLE | NU54_SPEND_CAP_EXTENDED_75;
#if defined(CONFIG_NU54_SPENDING_HD)
		caps |= NU54_SPEND_CAP_RETURN_V2 | NU54_SPEND_CAP_RETURN_EVM | NU54_SPEND_CAP_RETURN_BTC;
#endif
		st.capabilities = caps;
		st.device_mode = hw_v2_mode.device_mode;
		st.pin_fail_count = device_recovery_pin_fail_count();
		if (device_spending_btc_return(btc_script, &btc_len)) st.btc_return_script_len = btc_len;
		if (nu54_hw_v2_status_encode(&st, true, answer, sizeof(answer), &used)) return -1;
		request->command = NU54_V2_REPLY;
		request->payload = answer;
		request->payload_length = used;
		return nu54_v2_link_send(&link, request, send_frame, NULL);
#else
		uint8_t answer[NU54_SPEND_STATUS_SIZE] = {NU54_SPEND_STATUS_OP};
		const uint8_t *account = device_spending_address();
		int32_t wait = device_recovery_pin_wait();
		/* A board without an owner has no wallet yet and answers with the zero account. */
		if (request->payload_length != 1 || wait < 0 ||
		    nu54_spend_status_account(account, owner_absent(vault), answer + 2)) return -1;
		answer[1] = device_spending_return_address(answer + 22);
		sys_put_be64(policy->allowlist.max_amount, answer + 42);
		sys_put_be64(CONFIG_NU54_SPENDING_DAILY_CAP, answer + 50);
		sys_put_be32((uint32_t)wait, answer + 58);
		answer[62] = device_order_open(device_install_earliest(), k_uptime_get());
		sys_put_be64(device_order_daily_left(device_install_earliest()), answer + 63);
		request->command = NU54_V2_REPLY;
		request->payload = answer;
		request->payload_length = sizeof(answer);
		return nu54_v2_link_send(&link, request, send_frame, NULL);
#endif
	}
	case NU54_SPEND_RESET_NONCE_OP: {
		uint8_t answer[33] = {NU54_SPEND_RESET_NONCE_OP};
		if (request->payload_length != 1 || enrollment.issued || !vault->record.generation ||
		    reset_nonce_issue(vault->record.generation)) return -1;
		memcpy(answer + 1, reset_nonce, 32);
		request->command = NU54_V2_REPLY;
		request->payload = answer;
		request->payload_length = sizeof(answer);
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}
	case NU54_SPEND_SET_RETURN_OP:
	case NU54_SPEND_RETURN_OP:
	case NU54_SPEND_RESET_OP:
	case NU54_SPEND_OPERATOR_RESET_OP:
	case NU54_SPEND_PIN_CHANGE_OP:
#if defined(CONFIG_NU54_HW_V2)
	case NU54_SPEND_RETURN_V2_OP:
#endif
		return spending_request(request, now, vault);
#if defined(CONFIG_NU54_HW_V2)
#if defined(CONFIG_NU54_SPENDING_HD)
	case NU54_SPEND_RETURN_EVM_OP:
		return hw_v2_stage_evm_return(request, now, vault, policy);
	case NU54_SPEND_RETURN_BTC_OP:
		return hw_v2_stage_btc_return(request, now, vault);
#endif
	case NU54_MODE_LIFECYCLE_OP:
		return hw_v2_handle_mode_lifecycle(request, vault);
	case NU54_SPEND_SET_BTC_RETURN_OP: {
		nu54_hw_v2_btc_return_req btc_req;
		if (nu54_hw_v2_btc_return_decode(request->payload, request->payload_length, &btc_req)) return -1;
		if (btc_req.action == NU54_BTC_RETURN_SET) return spending_request(request, now, vault);
		uint8_t script[NU54_BTC_RETURN_SCRIPT_MAX], reply_buf[NU54_BTC_RETURN_HEADER + NU54_BTC_RETURN_SCRIPT_MAX];
		uint8_t script_len = 0;
		size_t used = 0;
		bool is_set = device_spending_btc_return(script, &script_len);
		if (nu54_hw_v2_btc_return_encode_reply(is_set, script, script_len, reply_buf, sizeof(reply_buf), &used))
			return -1;
		request->command = NU54_V2_REPLY;
		request->payload = reply_buf;
		request->payload_length = used;
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}
	case NU54_HW_TELEMETRY_OP: {
		uint8_t sub_op = 0, frame_buf[NU54_HW_TELEMETRY_SIZE];
		if (nu54_hw_v2_telemetry_req_decode(request->payload, request->payload_length, &sub_op)) return -1;
		if (sub_op == NU54_HW_TELEMETRY_SUBSCRIBE) {
			if (nu54_v2_link_set_telemetry(&link, true)) return -1;
			hw_v2_telemetry_subscribed = true;
		} else if (sub_op == NU54_HW_TELEMETRY_UNSUBSCRIBE) {
			hw_v2_telemetry_subscribed = false;
			(void)nu54_v2_link_set_telemetry(&link, false);
		}
		if (hw_v2_build_telemetry(frame_buf)) return -1;
		request->command = NU54_V2_REPLY;
		request->payload = frame_buf;
		request->payload_length = sizeof(frame_buf);
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}
#endif
#if defined(CONFIG_NU54_SPENDING_HD)
	case NU54_SPEND_CHAINS_OP:
	case NU54_SPEND_ACCOUNTS_OP:
	case NU54_SPEND_ACCOUNT_ADD_OP:
	case NU54_SPEND_ACCOUNT_PROOF_OP:
		return spending_accounts(request, now, vault, policy);
#endif
	case NU54_ACCOUNT_PROOF_OP: {
		uint8_t proof[NU54_ACCOUNT_PROOF_REPLY_SIZE] = {NU54_ACCOUNT_PROOF_OP};
		uint8_t preimage[NU54_LOCAL_PREIMAGE_SIZE], statement[NU54_ACCOUNT_STATEMENT_SIZE], digest[32], raw[64];
		const uint8_t *account = device_spending_address(), *challenge = request->payload + 1;
		if (!account || request->payload_length != NU54_ACCOUNT_PROOF_REQUEST_SIZE || recovering || enrollment.issued ||
		    !vault->enabled || !vault->record.generation || (vault->record.flags & NU54_VAULT_REVOKED) ||
		    link.peer != NU54_V2_OWNER ||
		    memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner)) ||
		    !policy->allowlist.commercial_testnet || policy->payer_role != NU54_V2_OWNER_ROLE ||
		    request->expires <= now || request->expires - now > NU54_PILOT_BRIEF_SECONDS ||
		    !nu54_account_preimage(account, challenge, preimage)) return -1;
		nu54_keccak256(preimage, sizeof(preimage), digest);
		if (device_spending_sign(digest, raw) ||
		    nu54_sig_finish(digest, raw, account, proof + 21) != NU54_SIG_OK) return -1;
		memcpy(proof + 1, account, 20);
		nu54_account_statement(account, challenge, proof + 21, statement);
		if (device_install_account_statement(statement, sizeof(statement), proof + 86)) return -1;
		request->command = NU54_V2_REPLY;
		request->payload = proof;
		request->payload_length = sizeof(proof);
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}
#endif
	case NU54_RUNNING_FIRMWARE_OP: {
		uint8_t running[NU54_RUNNING_FIRMWARE_REPLY_SIZE] = {NU54_RUNNING_FIRMWARE_OP};
		uint64_t generation = vault->record.generation;
		if (recovering || enrollment.issued || !vault->enabled ||
		    (vault->record.flags & NU54_VAULT_REVOKED) || link.peer != NU54_V2_OWNER ||
		    memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner)) ||
		    request->expires <= now || request->expires - now > NU54_PILOT_BRIEF_SECONDS ||
		    !nu54_running_firmware_request(request->payload, request->payload_length, generation)) return -1;
		size_t size = device_install_running_firmware(generation, running) ? 1 : sizeof(running);
		if (trusted_now() >= request->expires || !vault->enabled || vault->record.generation != generation ||
		    (vault->record.flags & NU54_VAULT_REVOKED) ||
		    memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner))) return -1;
		request->command = NU54_V2_REPLY;
		request->payload = running;
		request->payload_length = size;
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}
	case NU54_FIRMWARE_POWER_OP: {
		uint8_t reply[NU54_FIRMWARE_POWER_REPLY_SIZE], board[32];
		uint64_t generation = vault->record.generation;
		if (recovering || enrollment.issued || !vault->enabled ||
		    (vault->record.flags & NU54_VAULT_REVOKED) || link.peer != NU54_V2_OWNER ||
		    memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner)) ||
		    request->expires <= now || request->expires - now > NU54_PILOT_BRIEF_SECONDS ||
		    !nu54_firmware_power_request(request->payload, request->payload_length, generation)) return -1;
		enum nu54_firmware_vin vin = device_firmware_vin();
		if (trusted_now() >= request->expires || !vault->enabled || vault->record.generation != generation ||
		    (vault->record.flags & NU54_VAULT_REVOKED) ||
		    memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner)) ||
		    hash(vault->record.identity, sizeof(vault->record.identity), board) ||
		    nu54_firmware_power_reply(vin, generation, board, reply)) return -1;
		request->command = NU54_V2_REPLY;
		request->payload = reply;
		request->payload_length = sizeof(reply);
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}
    case 16: {
        uint8_t proof[181];
        if (request->payload_length != 49 || recovering || enrollment.issued ||
            (vault->record.flags & NU54_VAULT_REVOKED) ||
            device_install_update_ack(request->payload + 1, proof + 1)) return -1;
        proof[0] = 16;
        request->command = NU54_V2_REPLY;
        request->payload = proof;
        request->payload_length = sizeof(proof);
        return nu54_v2_link_send(&link, request, send_frame, NULL);
    }
#if defined(CONFIG_NU54_EXPERIMENTAL_RENTAL_JOURNAL_PS)
	case NU54_RENTAL_INSTALL_OP: {
		uint8_t proof[1 + NU54_RENTAL_INSTALL_WIRE_SIZE];
		if (request->payload_length != sizeof(proof) || recovering || enrollment.issued ||
		    link.peer != NU54_V2_OWNER || memcmp(link.peer_identity, vault->record.owner, sizeof(vault->record.owner)) ||
		    device_install_rental_ack(request->payload + 1, proof + 1)) return -1;
		proof[0] = NU54_RENTAL_INSTALL_OP;
		request->command = NU54_V2_REPLY;
		request->payload = proof;
		request->payload_length = sizeof(proof);
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}
#endif

	case 0x70: /* Owner device tool capabilities */
	case 0x71: /* Request a bounded LED indication */
	case 0x72: { /* Stop only the locate indication */
		const uint8_t op = request->payload[0];
		if (request->payload_length != 1 || request->expires <= now || request->expires - now > NU54_PILOT_BRIEF_SECONDS ||
		    recovering || enrollment.issued || !vault->enabled ||
		    !vault->record.generation || link.peer != NU54_V2_OWNER ||
		    (vault->record.flags & NU54_VAULT_REVOKED) || memcmp(vault->record.owner, link.peer_identity, 32))
			return -1;
		if (!(vault->record.flags & NU54_VAULT_PERSONAL)) {
#if defined(CONFIG_NU54_HD_RECOVERY)
			/* The personal HD root is recorded outside the legacy vault. */
			memset(status, 0, NU54_OWNER_STATUS_SIZE);
			device_hd_public_status(status);
			if (status[2] != NU54_HD_FORMAT || status[3] != NU54_HD_PROFILE) return -1;
#else
			return -1;
#endif
		}
		/* This board has LEDs and no user audio transport. */
		uint8_t reply[2] = {op, op == 0x70 || status_led_locate(op == 0x71)};
		request->command = NU54_V2_REPLY;
		request->payload = reply;
		request->payload_length = sizeof(reply);
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	case NU54_OWNER_DOCUMENT_OP: { /* the stored grant, for the phone to check (board-held-enrollment.md 4.1),
					also in the SW3 recovery session */
		size_t length;
		if (request->payload_length != 1 ||
		    device_install_document(document + NU54_OWNER_DOCUMENT_HEADER,
					    sizeof(document) - NU54_OWNER_DOCUMENT_HEADER, &length)) return -1;
		document[0] = NU54_OWNER_DOCUMENT_OP;
		sys_put_be16((uint16_t)length, document + 1);
		request->command = NU54_V2_REPLY;
		request->payload = document;
		request->payload_length = NU54_OWNER_DOCUMENT_HEADER + length;
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}
#endif
	case NU54_V2_APPROVAL_PROGRESS_OP: {
		uint64_t generation = vault->record.generation;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
		if (vault->enabled && owner_absent(vault)) {
			/* The registering phone asks to hear at once when SW1 took its registration and the PIN
			 * entry begins (device_pilot_button). It names the generation the registration gives. */
			if (generation == UINT64_MAX) return -1;
			generation++;
			if (recovering || !session_window || enrollment.issued || link.peer != NU54_V2_OWNER ||
			    link.approval_generation || request->expires <= now || policy->payer_generation != generation ||
			    !nu54_v2_approval_progress_offer(request->payload, request->payload_length, generation))
				return -1;
			request->command = NU54_V2_REPLY;
			if (nu54_v2_link_send(&link, request, send_frame, NULL)) return -1;
			return nu54_v2_link_enable_approval_progress(&link, generation);
		}
#endif
		if (recovering || enrollment.issued || !vault->enabled ||
		    (vault->record.flags & NU54_VAULT_REVOKED) ||
		    !payment_generation_current(policy) || policy->payer_role != NU54_V2_OWNER_ROLE ||
		    link.peer != NU54_V2_OWNER || memcmp(vault->record.owner, link.peer_identity, 32) ||
		    link.approval_generation || request->expires <= now || request->expires - now > NU54_PILOT_BRIEF_SECONDS ||
		    !nu54_v2_approval_progress_offer(request->payload, request->payload_length, generation))
			return -1;
		request->command = NU54_V2_REPLY;
		if (nu54_v2_link_send(&link, request, send_frame, NULL)) return -1;
		return nu54_v2_link_enable_approval_progress(&link, generation);
	}
	case NU54_V2_PAYMENT_REVIEW_OP: {
		uint8_t payer[20], evidence[NU54_V2_PAYMENT_REVIEW_REPLY_SIZE];
		uint8_t preimage[NU54_LOCAL_PREIMAGE_SIZE], digest[32];
		nu54_v2_quote_policy order;
		unsigned slot;
		memset(&reviewed_quote, 0, sizeof(reviewed_quote));
		const uint8_t *original, *quote;
		if (recovering || enrollment.issued || !vault->record.generation ||
		    (vault->record.flags & NU54_VAULT_REVOKED) ||
		    memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner)) ||
		    !payment_generation_current(policy) ||
		    !payment_address(policy, payer) ||
		    nu54_v2_payment_review_decode(request->payload, request->payload_length, &original, &quote)) return -1;
		if (nu54_install_quote(policy, quote, NU54_V2_SIGNED_SIZE, now, &order) ||
		    nu54_pilot_verify_quote(quote, NU54_V2_SIGNED_SIZE, &order, &policy->allowlist,
					   payer, policy->payer_generation) ||
		    !nu54_pilot_approval_preimage(quote, preimage) || hash(preimage, sizeof(preimage), digest)) return -1;
		int refusal = nu54_pilot_refusal_find(load_refusal, NULL, device_install_earliest(), original, digest, &slot);
		if (refusal == NU54_PILOT_RECEIPT_NEW) {
			if (nu54_pilot_review_bind(&reviewed_quote, &link, original, quote, hash)) return -1;
		} else if (refusal != NU54_PILOT_RECEIPT_RECORDED) return -1;
		if (nu54_v2_payment_review_reply(request->payload, request->payload_length,
					       refusal == NU54_PILOT_RECEIPT_NEW, hash, evidence)) return -1;
		request->command = NU54_V2_REPLY;
		request->payload = evidence;
		request->payload_length = sizeof(evidence);
		return nu54_v2_link_send(&link, request, send_frame, NULL);
	}
	case 1:
#if defined(CONFIG_NU54_HD_RECOVERY)
		if (device_hd_pending()) return -1;
#endif
		if (request->payload_length != 34 || !device_install_independent_peer(request->payload + 2)) return -1;
		if (recovering ? nu54_owner_begin_lost(&enrollment, vault, &owner_crypto, &link, request, now) :
		    nu54_owner_begin(&enrollment, vault, &owner_crypto, &link, request, now, NULL))
			return -1;
		response = enrollment.record;
		response_length = sizeof(enrollment.record);
		break;
	case 2: {
		if (next_prompt == (NU54_PILOT_PROMPT_MASK >> 1) - 1) return -1;
		uint32_t prompt = NU54_PILOT_PROMPT_MASK | ++next_prompt;
		if (nu54_owner_prove(&enrollment, vault, &owner_crypto, &link, request, now, prompt)) return -1;
		if (!recovering) {
			atomic_set(&pending_prompt, (atomic_val_t)prompt);
			board_io_set_prompt(prompt);
			status_led_waiting(true);
		}
		return 0; /* Reply follows the independent proof (recovery only), PIN and physical outcome. */
	}
	case 3:
		if (request->payload_length != 1) return -1;
		break;
	case 8:
		if (enrollment.issued || !vault->record.generation) return -1;
		return reclaim_receipt(request, vault);
	case 7:
		if (!vault->record.generation) return -1;
		response_length += 20;
		if (request->payload_length == 41) {
			const uint64_t expiry = sys_get_be64(request->payload + 33);
			if (recovering || enrollment.issued || (vault->record.flags & NU54_VAULT_REVOKED) ||
			    device_install_fence_wallet_expiry(expiry)) return -1;
			memcpy(status + response_length, request->payload + 1, 40);
			sys_put_be64(MAX(device_install_earliest(), device_install_wallet_replay_floor()), status + response_length + 40);
			response_length += 48;
		} else if (request->payload_length != 1) {
			return -1;
		}
#if defined(CONFIG_NU54_SPENDING_PROFILE)
		/* The wallet key is made when the first owner registers. Until then the status carries
		 * twenty zero bytes in place of the address. */
		if (nu54_spend_status_account(device_spending_address(), owner_absent(vault),
					      status + NU54_OWNER_STATUS_SIZE)) return -1;
		break;
#endif
		if (vault->record.flags & NU54_VAULT_PERSONAL)
			memcpy(status + NU54_OWNER_STATUS_SIZE, vault->record.personal, 20);
#if defined(CONFIG_NU54_HD_RECOVERY)
		else if (device_hd_public_address(status + NU54_OWNER_STATUS_SIZE)) {}
#endif
		else memcpy(status + NU54_OWNER_STATUS_SIZE, device_install_payer(), 20);
		break;
	default:
		return -1;
	}
	if (response == status) {
		if (nu54_owner_status(vault, &owner_crypto, &enrollment, status)) return -1;
#if defined(CONFIG_NU54_HD_RECOVERY)
		device_hd_public_status(status);
#endif
		report_legacy_bonds(status); /* after the HD status, which rewrites byte 4 */
	}
	request->command = NU54_V2_REPLY;
	request->payload = response;
	request->payload_length = response_length;
	return nu54_v2_link_send(&link, request, send_frame, NULL);
}

static int load_receipt(void *context, unsigned slot, nu54_pilot_receipt *out)
{
	(void)context;
	size_t used;
	psa_status_t read = psa_its_get(PILOT_RECEIPT_UID + slot, 0, sizeof(*out), out, &used);
	if (read == PSA_ERROR_DOES_NOT_EXIST) return 1;
	return read == PSA_SUCCESS && used == sizeof(*out) && out->complete == 1 ? 0 : -1;
}

static int send_receipt(nu54_v2_request *request, const uint8_t *signature, size_t length)
{
	request->command = NU54_V2_REPLY;
	request->payload = signature;
	request->payload_length = length;
	return nu54_v2_link_send(&link, request, send_frame, NULL);
}

#if !defined(CONFIG_NU54_SPENDING_PROFILE)
/* A W10 decision is emitted only by the physical handler after durable commitment. */
static int send_payment_decision(nu54_v2_request *request, uint64_t generation, const uint8_t *signature)
{
	if (!link.pending_rental_review) {
		const uint8_t refused = 0;
		return signature ? send_receipt(request, signature, 65) : send_receipt(request, &refused, 1);
	}
	uint8_t decision[NU54_W10_DECISION_SIZE];
	if (device_install_rental_decision(&link, generation, rental_review_hash, signature, decision))
		return -1;
	memset(rental_review_hash, 0, sizeof(rental_review_hash));
	return send_receipt(request, decision, sizeof(decision));
}
#endif


/* Reclaim only after an independent signed disposition for the exact archived approval. */
static int reclaim_receipt(nu54_v2_request *request, const nu54_vault *vault)
{
	const size_t fields = 1 + 16 + NU54_V2_UNSIGNED_SIZE;
	if (request->payload_length != fields + 1 + 64) return -1;
	const uint8_t *original = request->payload + 1;
	const uint8_t *quote = original + 16;
	uint8_t disposition = request->payload[fields];
	uint8_t board[32], statement[NU54_PILOT_RECLAIM_BODY_SIZE];
	if (hash(vault->record.identity, sizeof(vault->record.identity), board)) return -1;
	for (unsigned slot = 1; slot <= NU54_PILOT_RECEIPTS; ++slot) {
		nu54_pilot_receipt saved;
		int read = load_receipt(NULL, slot, &saved);
		if (read < 0) return -1;
		if (read || memcmp(saved.request, original, sizeof(saved.request))) continue;
		if (nu54_pilot_reclaim_body(board, &saved, quote, device_install_earliest(), disposition, hash, statement) ||
		    device_install_verify_authority(statement, sizeof(statement), request->payload + fields + 1) ||
		    device_install_fence_receipt_expiry(sys_get_be64(quote + NU54_V2_EXPIRES_AT_OFFSET + 24)) ||
		    psa_its_remove(PILOT_RECEIPT_UID + slot) != PSA_SUCCESS) return -1;
		const uint8_t reclaimed = 1;
		return send_receipt(request, &reclaimed, sizeof(reclaimed));
	}
	const uint8_t absent = 0;
	return send_receipt(request, &absent, sizeof(absent));
}

static int receipt_status(nu54_v2_request *request, const nu54_install_policy *policy)
{
	if (request->payload_length != 49 || request->payload[0] != 1 || approval.pending || enrollment.issued)
		return -1;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	ARG_UNUSED(policy);
	nu54_order_record answer;
	unsigned slot;
	int known = device_order_find(device_install_earliest(), request->payload + 1, request->payload + 17, &answer, &slot);
	if (known == NU54_PILOT_RECEIPT_ERROR) return -1;
	if (known == NU54_PILOT_RECEIPT_RECORDED && answer.outcome == NU54_ORDER_APPROVED)
		return send_receipt(request, answer.signature, sizeof(answer.signature));
	const uint8_t none = 0;
	return send_receipt(request, &none, sizeof(none));
#else
	nu54_pilot_receipt saved;
	unsigned free_slot;
	int found = nu54_pilot_receipt_find(load_receipt, NULL, policy->payer_generation,
					   request->payload + 1, request->payload + 17, &saved, &free_slot);
	if (found == NU54_PILOT_RECEIPT_ERROR) return -1;
	if (found == NU54_PILOT_RECEIPT_RECORDED)
		return send_receipt(request, saved.signature, sizeof(saved.signature));
	const uint8_t unknown = 0;
	return send_receipt(request, &unknown, sizeof(unknown));
#endif
}

static bool payment_generation_current(const nu54_install_policy *policy)
{
	if (policy->payer_role != NU54_V2_OWNER_ROLE) return true;
	const nu54_vault *vault = device_vault_owner();
	return vault->enabled && !(vault->record.flags & NU54_VAULT_REVOKED) &&
	       vault->record.generation == policy->payer_generation;
}

static bool payment_address(const nu54_install_policy *policy, uint8_t address[20])
{
#if !defined(CONFIG_NU54_SPENDING_PROFILE)
	if (policy->payer_role == NU54_V2_RENTER_ROLE) {
		memcpy(address, device_install_payer(), 20);
		return true;
	}
#else
	if (policy->payer_role != NU54_V2_OWNER_ROLE) return false;
#endif
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	if (!device_spending_address()) return false;
	memcpy(address, device_spending_address(), 20);
	return true;
#elif defined(CONFIG_NU54_HD_RECOVERY)
	return device_hd_public_address(address);
#else
	return false;
#endif
}

static int sign(void *context, const uint8_t digest[32], uint8_t signature[64]);

#if defined(CONFIG_NU54_SPENDING_PROFILE)
static int order_request(nu54_v2_request *request, int state, uint64_t now, const nu54_install_policy *policy,
			 const uint8_t payer[20])
{
	const nu54_vault *vault = device_vault_owner();
	const uint8_t *confirmer, *quote;
	nu54_v2_quote_policy order;
	nu54_order_record saved;
	uint8_t digest[32], home[20];
	/* No payment before the return address is stored (decision 2026-12-01): a board that locks its
	 * PIN must have somewhere to send what it holds. Until then it has nothing to pay with. */
	if (!device_spending_return_address(home)) return -1;
	if (request->command != NU54_V2_PAY_PREPARE || policy->payer_role != NU54_V2_OWNER_ROLE ||
	    !vault->enabled || !vault->record.generation || (vault->record.flags & NU54_VAULT_REVOKED) ||
	    memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner)) ||
	    !nu54_order_decode(request->payload, request->payload_length, &confirmer, &quote) ||
	    nu54_install_quote(policy, quote, NU54_V2_SIGNED_SIZE, now, &order)) return -1;
	uint32_t prompt = NU54_PILOT_PROMPT_MASK | ++next_prompt;
	if (nu54_order_stage(&approval, &link, request, confirmer, quote, &order, &policy->allowlist, payer,
			     policy->payer_generation, device_install_earliest(), prompt, present, NULL)) return -1;
	if (hash(approval.intent.preimage, sizeof(approval.intent.preimage), digest)) return -1;
	int found = device_order_find(device_install_earliest(), request->id, digest, &saved, &order_slot);
	if (found == NU54_PILOT_RECEIPT_RECORDED) {
		const uint8_t refused = 0;
		nu54_local_approval_cancel(&approval);
		return saved.outcome == NU54_ORDER_APPROVED ? send_receipt(request, saved.signature, sizeof(saved.signature)) :
							      send_receipt(request, &refused, 1);
	}
	if (found != NU54_PILOT_RECEIPT_NEW) return -1;
	order_amount = sys_get_be64(quote + NU54_V2_AMOUNT_OFFSET + 24);
	order_expires = sys_get_be64(quote + NU54_V2_EXPIRES_AT_OFFSET + 24);
	order_life = order_expires - sys_get_be64(quote + NU54_V2_ISSUED_AT_OFFSET + 24);
	if (!device_order_within_daily(device_install_earliest(), order_amount)) return -1;
	if (state == NU54_V2_NEW && link.approval_generation &&
	    link.approval_generation == vault->record.generation && trusted_now() < request->expires) {
		uint8_t progress[NU54_V2_APPROVAL_PROGRESS_SIZE];
		if (nu54_v2_approval_progress_body(1, link.approval_generation, progress)) return -1;
		request->command = NU54_V2_APPROVAL_PROGRESS;
		request->payload = progress;
		request->payload_length = sizeof(progress);
		if (nu54_v2_link_send(&link, request, send_frame, NULL)) return -1;
	}
	/* The phone shows the order in this profile, so the physical prompt opens without the
	 * independent display. SW1 and the PIN still decide. */
	display_confirmed = true;
	atomic_set(&pending_prompt, (atomic_val_t)prompt);
	board_io_set_prompt(prompt);
	status_led_waiting(true);
	return 0;
}

/* *approval_stored: the phone can read the signature back, so the lamp shows it as signed. */
static int order_button(uint32_t prompt, bool approved, bool *approval_stored)
{
	nu54_order_record record = {.expires = order_expires};
	nu54_v2_request reply = {.expires = link.pending_expiry};
	if (!display_confirmed || !order_slot) return -1;
	memcpy(record.request, approval.intent.request, sizeof(record.request));
	memcpy(reply.id, record.request, sizeof(reply.id));
	if (hash(approval.intent.preimage, sizeof(approval.intent.preimage), record.digest)) return -1;
	if (!approved) {
		const uint8_t refused = 0;
		record.outcome = NU54_ORDER_REFUSED;
		nu54_local_approval_cancel(&approval);
		return device_order_store(order_slot, &record) ? -1 : send_receipt(&reply, &refused, 1);
	}
	/* The PIN consumes its own physical events. Revalidate everything after unlocking. */
	int pin = pilot_pin(false, prompt);
	const nu54_install_policy *policy = device_install_policy();
	const nu54_vault *vault = device_vault_owner();
	uint8_t payer[20];
	if (pin || prompt != (uint32_t)atomic_get(&pending_prompt) || !policy || !approval.pending || !display_confirmed ||
	    !connection || pay_link_waiting() || !order_slot || !policy->allowlist.commercial_testnet ||
	    !vault->enabled || (vault->record.flags & NU54_VAULT_REVOKED) ||
	    !payment_generation_current(policy) || !payment_address(policy, payer) ||
	    trusted_now() >= approval.intent.expires ||
	    device_order_charge(device_install_earliest(), order_amount) ||
	    nu54_pilot_complete(&approval, &link, policy->payer_generation, trusted_now(), prompt, NU54_LOCAL_APPROVE,
				payer, sign, payer, record.signature)) return -1;
	/* The record ends with the order, by the store's calendar. The board's time may be ahead of
	 * that since the owner's phone moved it, and would then end the order early for a return or a
	 * reset. So the order is also held open for as long as the store let it run, in running time
	 * from now. The hold is in storage before the signature is stored or sent: where that write
	 * fails the phone gets no signature, now or by asking again, and a restart never finds the
	 * record without the hold. */
	const uint64_t hold = order_life < NU54_ORDER_MAX_SECONDS ? order_life : NU54_ORDER_MAX_SECONDS;
	if (device_install_hold_order(hold)) return -1;
	device_order_hold_approved(k_uptime_get(), hold);
	record.outcome = NU54_ORDER_APPROVED;
	if (device_order_store(order_slot, &record)) return -1;
	*approval_stored = true;
	status_led_event(NU54_EVENT_SIGNED);
	return send_receipt(&reply, record.signature, sizeof(record.signature));
}
#endif

#if defined(CONFIG_NU54_SPENDING_PROFILE)
/* The registered owner's phone tells a board that was without power the time (decisions of
 * 2026-11-27; core/include/nu54_install.h). It is asked for no PIN, and for SW1 only where the
 * move is more than the phone may make by itself in one start: the board cannot take an order, a
 * return or a reset before its clock is right, and each of those still asks for SW1 and the PIN.
 *
 * Who may tell the time: the phone whose key the vault holds as the owner, in a TLS session bound
 * to that key as the owner's (bind_session noted the period of its certificates), under a grant of
 * the owner's generation, and not while a registration or a recovery is under way.
 *
 * A session that was bound while the board had no owner has no such period. The board ends it the
 * moment a registration completes (device_pilot_button), so none should ever ask. Were one to ask,
 * the board could not judge afterwards whether it may go on, and so it does not take the time from
 * it at all: nothing moves before the session ends. */
static bool clock_teller(const nu54_vault *vault, const nu54_install_policy *policy)
{
	return profile == NU54_V2_MANAGEMENT && link.peer == NU54_V2_OWNER && !recovering && !enrollment.issued &&
	       vault->enabled && vault->record.generation && !(vault->record.flags & NU54_VAULT_REVOKED) &&
	       !memcmp(vault->record.owner, link.peer_identity, sizeof(vault->record.owner)) &&
	       policy->payer_generation == vault->record.generation && session_validity.until;
}

/* Hands the phone's time to the clock, with SW1 pressed for it or not, and lets everything that
 * depends on the time follow a clock that moved. Returns what device_install_set_time returns. */
static int clock_take(const nu54_install_clock_told *told, bool button, uint8_t reply[NU54_CLOCK_SET_REPLY_SIZE])
{
	const int64_t uptime = k_uptime_get();
	const uint64_t before = device_install_earliest();
	/* Judged by the time before the move: the new time must not end an open order early, in this
	 * start or after a restart. The hold goes into storage with the moved time. */
	const int result = device_install_set_time(told, button, device_order_hold_seconds(before, uptime), reply);
	if (result == NU54_CLOCK_MOVED) {
		if (device_install_earliest() > before) device_order_hold_open(before, uptime);
		journal_follow_time(); /* the latest possible time may have come down */
		k_work_reschedule(&clock_worker, K_NO_WAIT);
	}
	return result;
}

/* After the clock was looked at: the session goes on only with certificates that are valid at the
 * time the board has now. An early one may have become valid, and a jump may have passed the end
 * of another. */
static int clock_session_goes_on(void)
{
	if (nu54_install_certificate_window(session_validity.from, session_validity.until, trusted_now()) !=
	    NU54_CERTIFICATE_CURRENT) return -1;
	clock_only = false;
	return 0;
}

/* The caller has refused the message while anything waits for a button. */
static int clock_request(nu54_v2_request *request, const nu54_install_policy *policy)
{
	uint8_t reply[NU54_CLOCK_SET_REPLY_SIZE];
	const nu54_vault *vault = device_vault_owner();
	if (vault->enabled && owner_absent(vault)) {
		/* The phone that started a registration in this session tells its time before its proof.
		 * The board keeps it for the registration; the answer says that it waits (for the
		 * registration's SW1). nu54_owner_session_admits let only a session of SW4's window here. */
		const uint8_t *body = request->payload;
		if (!session_window || recovering || !enrollment.issued || enrollment.proven || registration_clock.pending ||
		    enrollment.record[1] != NU54_OWNER_REGISTER || request->payload_length != NU54_CLOCK_SET_REQUEST_SIZE ||
		    body[0] != NU54_CLOCK_SET_OP) return -1;
		const int64_t uptime = k_uptime_get();
		registration_clock.told = (nu54_install_clock_told){.time = sys_get_be64(body + 1), .expires = request->expires,
			.session_seconds = uptime > session_began ? ((uint64_t)(uptime - session_began) + 999u) / 1000u : 0,
			.received = uptime};
		registration_clock.pending = true;
		device_install_clock_answer(NU54_CLOCK_BUTTON, reply);
		request->command = NU54_V2_REPLY;
		request->payload = reply;
		request->payload_length = sizeof(reply);
		return nu54_v2_link_send(&link, request, send_frame, NULL) ? -1 : 0;
	}
	if (!clock_teller(device_vault_owner(), policy) || request->payload_length != NU54_CLOCK_SET_REQUEST_SIZE ||
	    request->payload[0] != NU54_CLOCK_SET_OP) return -1;
	const int64_t uptime = k_uptime_get();
	/* The phone read its clock after this session began. */
	const nu54_install_clock_told told = {.time = sys_get_be64(request->payload + 1), .expires = request->expires,
		.session_seconds = uptime > session_began ? ((uint64_t)(uptime - session_began) + 999u) / 1000u : 0,
		.received = uptime};
	const int result = clock_take(&told, false, reply);
	if (result < 0) return -1;
	if (result == NU54_CLOCK_BUTTON) {
		/* The move is more than the phone may make by itself. The answer says so and nothing has
		 * changed; the board now waits for SW1 as it does for an order, with the same lamp, for as
		 * long as the message has to run by its own word (clock_button). */
		if (next_prompt == (NU54_PILOT_PROMPT_MASK >> 1) - 1) return -1;
		const uint32_t prompt = NU54_PILOT_PROMPT_MASK | ++next_prompt;
		clock_wait.told = told;
		clock_wait.until = uptime + (int64_t)(told.expires - told.time) * 1000;
		clock_wait.pending = true;
		atomic_set(&pending_prompt, (atomic_val_t)prompt);
		board_io_set_prompt(prompt);
		status_led_waiting(true);
	}
	request->command = NU54_V2_REPLY;
	request->payload = reply;
	request->payload_length = sizeof(reply);
	if (nu54_v2_link_send(&link, request, send_frame, NULL)) return -1;
	/* While the board waits for SW1 the session stays as it is: one that may only tell the time
	 * still may do nothing else, and any message ends it (frame). */
	return result == NU54_CLOCK_BUTTON ? 0 : clock_session_goes_on();
}

/* A time that waits for SW1 is dropped when its message has ended by its own word (poll_tls). */
static bool clock_wait_over(int64_t uptime)
{
	return clock_wait.pending && uptime >= clock_wait.until;
}

/* SW1 or SW2 for a time that waits for the button. SW1 takes the message as of its arrival, which
 * is why nothing stale comes in and the interval is no wider than without the wait
 * (device_install.h). The phone was answered when the message came and hears nothing now; it asks
 * again. Returns 0 where the clock moved and the session goes on, 1 where it moved and the session
 * ends with it, and -1 where nothing moved: SW2, a press after the message's end, or a board that
 * is no longer in the state in which the message was taken. */
static int clock_button(bool approved)
{
	const nu54_install_clock_told told = clock_wait.told;
	const bool late = clock_wait_over(k_uptime_get());
	const nu54_install_policy *policy = device_install_policy();
	uint8_t reply[NU54_CLOCK_SET_REPLY_SIZE];
	memset(&clock_wait, 0, sizeof(clock_wait));
	if (!approved || late || !connection || !policy || pay_link_waiting() ||
	    !clock_teller(device_vault_owner(), policy) || clock_take(&told, true, reply) != NU54_CLOCK_MOVED) return -1;
	return clock_session_goes_on() ? 1 : 0;
}
#endif

static int frame(const uint8_t *data, size_t length)
{
	nu54_v2_request request;
	uint64_t now = trusted_now();
	const nu54_install_policy *policy = device_install_policy();
	int rc = nu54_v2_link_receive(&link, data, length, now, &request);
	if (rc == NU54_V2_MORE) return 0;
	if (rc < 0 || pay_link_waiting() || !policy || enrollment.proven || approval.pending) return -1;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	if (spend_action.pending || clock_wait.pending) return -1;
#if defined(CONFIG_NU54_HW_V2)
	if (hw_v2_pending.pending) return -1;
#endif
#endif
	if (!nu54_install_session_admits(clock_only, request.command)) return -1;
	/* A phone that is not the registered owner asks only what nu54_owner_session_admits lists. */
#if defined(CONFIG_NU54_HW_V2)
	const bool hw_v2_admit =
		request.command == NU54_V2_MANAGE && request.payload_length >= 1 &&
		((owner_absent(device_vault_owner()) &&
		  (request.payload[0] == NU54_SPEND_STATUS_OP || request.payload[0] == NU54_HW_TELEMETRY_OP ||
		   request.payload[0] == NU54_MODE_LIFECYCLE_OP)) ||
		 (request.payload[0] == NU54_MODE_LIFECYCLE_OP && request.payload_length >= 2 &&
		  (request.payload[1] == NU54_MODE_SUBOP_GET_ATTESTATION ||
		   (request.payload[1] == NU54_MODE_SUBOP_ZEROIZE_FACTORY &&
		    request.payload_length == 2u + NU54_MODE_ZEROIZE_PAYLOAD_SIZE))));
	if (profile == NU54_V2_MANAGEMENT && !recovering && !hw_v2_admit &&
	    !nu54_owner_session_admits(device_vault_owner(), link.peer_identity, request.command, request.payload,
				       request.payload_length, session_window)) return -1;
#else
	if (profile == NU54_V2_MANAGEMENT && !recovering &&
	    !nu54_owner_session_admits(device_vault_owner(), link.peer_identity, request.command, request.payload,
				       request.payload_length, session_window)) return -1;
#endif
	if (request.command == NU54_V2_CLOCK) {
#if defined(CONFIG_NU54_SPENDING_PROFILE)
		return clock_request(&request, policy);
#else
		return -1; /* only the profile that keeps its grant through a restart has a late clock */
#endif
	}
#if defined(CONFIG_NU54_WALLET_CHAINS)
	if (chains.pending) return -1;
#endif
#if defined(CONFIG_NU54_HD_RECOVERY)
	if (direct.pending || (device_hd_pending() &&
	    (request.command != NU54_V2_MANAGE || request.payload_length != 1 || request.payload[0] != 4)))
		return -1; /* Read-only HD status is the only message during an HD physical prompt. */
#endif
	if (request.command == NU54_V2_MANAGE) return manage(&request, now, policy);
	if (recovering || enrollment.issued) return -1;
	uint8_t payer[20];
	if (!payment_generation_current(policy) || !payment_address(policy, payer)) return -1;
	if (request.command == NU54_V2_STATUS) return receipt_status(&request, policy);
	if (next_prompt == (NU54_PILOT_PROMPT_MASK >> 1) - 1) return -1;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	return order_request(&request, rc, now, policy, payer);
#else
	const uint8_t *renter_challenge = NULL;
	if (nu54_v2_rental_review_prepare(request.payload, request.payload_length)) {
		if (profile != NU54_V2_PAYMENT || request.command != NU54_V2_PAY_PREPARE ||
		    !policy->allowlist.commercial_testnet || policy->payer_role != NU54_V2_RENTER_ROLE ||
		    now >= request.expires || request.expires - now > 120) return -1;
		renter_challenge = request.payload + 4;
		request.payload += 36;
		request.payload_length -= 36;
		if (sys_get_be64(request.payload + NU54_V2_EXPIRES_AT_OFFSET + 24) != request.expires ||
		    request.payload[NU54_V2_MODE_OFFSET + 31] != NU54_V2_ESCROW_MODE) return -1;
	}
	nu54_v2_quote_policy order;
	if (nu54_install_quote(policy, request.payload, request.payload_length, now, &order)) return -1;
	if (profile == NU54_V2_MANAGEMENT && nu54_pilot_review_consume(&reviewed_quote, &link, &request, hash))
		return -1;
	uint32_t prompt = NU54_PILOT_PROMPT_MASK | ++next_prompt;
	if (nu54_pilot_stage(&approval, &link, &request, &order, &policy->allowlist, payer,
			    policy->payer_generation, prompt, present, NULL)) return -1;
	nu54_pilot_receipt saved;
	uint8_t digest[32];
	if (hash(approval.intent.preimage, sizeof(approval.intent.preimage), digest)) return -1;
	int found = nu54_pilot_receipt_find(load_receipt, NULL, policy->payer_generation, request.id,
					   digest, &saved, &receipt_slot);
	if (found == NU54_PILOT_RECEIPT_RECORDED) {
		nu54_local_approval_cancel(&approval);
		return send_receipt(&request, saved.signature, sizeof(saved.signature));
	}
	if (found != NU54_PILOT_RECEIPT_NEW) return -1;
	int refusal = nu54_pilot_refusal_find(load_refusal, NULL, device_install_earliest(), request.id, digest, &refusal_slot);
	if (refusal == NU54_PILOT_RECEIPT_RECORDED) {
		const uint8_t refused = 0;
		nu54_local_approval_cancel(&approval);
		return send_receipt(&request, &refused, 1);
	}
	if (refusal != NU54_PILOT_RECEIPT_NEW) return -1;

	memcpy(active_quote, request.payload, sizeof(active_quote));
	display_confirmed = false;
	if (renter_challenge) {
		uint8_t receipt[NU54_V2_RENTAL_REVIEW_RECEIPT_SIZE];
		if (rc != NU54_V2_NEW || device_install_rental_review(&approval, &link, &request,
								     renter_challenge, receipt)) return -1;
		if (hash(receipt, sizeof(receipt), rental_review_hash)) return -1;
		request.command = NU54_V2_RENTAL_REVIEW;
		request.payload = receipt;
		request.payload_length = sizeof(receipt);
		return nu54_v2_link_send(&link, &request, send_frame, NULL);
	}
	if (rc == NU54_V2_NEW && profile == NU54_V2_MANAGEMENT && link.approval_generation &&
	    policy->payer_role == NU54_V2_OWNER_ROLE &&
	    link.approval_generation == device_vault_owner()->record.generation &&
	    trusted_now() < request.expires) {
		uint8_t progress[NU54_V2_APPROVAL_PROGRESS_SIZE];
		if (nu54_v2_approval_progress_body(1, link.approval_generation, progress)) return -1;
		request.command = NU54_V2_APPROVAL_PROGRESS;
		request.payload = progress;
		request.payload_length = sizeof(progress);
		if (nu54_v2_link_send(&link, &request, send_frame, NULL)) return -1;
	}
	return 0;
#endif
}

static int stream(const uint8_t *data, size_t length)
{
	for (size_t i = 0; i < length; ++i) {
		wire[wire_length++] = data[i];
		if (wire_length < 2) continue;
		size_t wanted = ((size_t)wire[0] << 8) | wire[1];
		if (wanted <= 22 || wanted > NU54_V2_FRAME_MAX) return -1;
		if (wire_length == wanted + 2) {
			if (frame(wire + 2, wanted)) return -1;
			wire_length = 0;
#if defined(CONFIG_NU54_HW_V2)
			if (hw_v2_rebooting) return 0;
#endif
		}
	}
	return 0;
}

static bool install_window_live(int64_t now)
{
	return initialized && now < enrollment_window && now >= recovery_window && !pay_link_waiting();
}

static bool tls_retry(int result)
{
	return result == MBEDTLS_ERR_SSL_WANT_READ || result == MBEDTLS_ERR_SSL_WANT_WRITE;
}

/* No installation data enters this function before a verified TLS handshake. */
static int poll_install(int64_t now)
{
	if (now >= install_deadline || (install_phase != INSTALL_ACK && !install_window_live(now))) return -1;
	if (install_phase == INSTALL_HANDSHAKE) {
		int result = mbedtls_ssl_handshake(&tls);
		if (tls_retry(result)) return 0;
		uint8_t exporter[32];
		if (result || device_tls_bootstrap_bind(&tls, &install_station, install_public + 1, exporter) ||
		    device_install_bound_offer(exporter, install_offer)) return -1;
		install_phase = INSTALL_SEND_OFFER;
	}
	if (install_phase == INSTALL_SEND_OFFER) {
		int result = mbedtls_ssl_write(&tls, install_offer, sizeof(install_offer));
		if (tls_retry(result)) return 0;
		if (result != (int)sizeof(install_offer)) return -1;
		mbedtls_platform_zeroize(install_offer, sizeof(install_offer));
		install_total = 2;
		install_phase = INSTALL_RECEIVE_GRANT;
	}
	for (unsigned reads = 0; reads < 4 && install_phase == INSTALL_RECEIVE_GRANT; ++reads) {
		int result = mbedtls_ssl_read(&tls, install_bundle + install_used, install_total - install_used);
		if (tls_retry(result)) return 0;
		if (result <= 0) return -1;
		install_used += (size_t)result;
		if (install_used < install_total) continue;
		if (install_total == 2) {
			size_t length = sys_get_be16(install_bundle);
			if (!length || length > NU54_INSTALL_BUNDLE_MAX) return -1;
			install_total = length + 2;
			continue;
		}
		if (apply_install(install_bundle + 2, install_total - 2)) return -1;
		enrollment_window = 0;
		atomic_set(&window_open_cache, 0);
		mbedtls_platform_zeroize(install_bundle, sizeof(install_bundle));
		install_phase = INSTALL_ACK;
	}
	if (install_phase == INSTALL_ACK) {
		static const uint8_t ack[] = "N54K";
		int result = mbedtls_ssl_write(&tls, ack, sizeof(ack) - 1);
		return tls_retry(result) ? 0 : -1;
	}
	return 0;
}

/* Binds the session that just finished its handshake to the pinned peer. `now` is the board's
 * latest possible time.
 *
 * A board that was without power is behind the calendar, so the certificate of its registered
 * owner may have been issued after the time the board has reached. That owner, and nobody else,
 * is then still let in, to tell the time and for nothing else (clock_only). */
static int bind_session(const nu54_vault *vault, const uint8_t *pin, uint64_t now)
{
	device_tls_v2_validity *early = NULL;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	if (profile == NU54_V2_MANAGEMENT && pin == vault->record.owner) early = &session_validity;
#else
	(void)vault;
#endif
	if (device_tls_v2_bind(&tls, &link, profile, pin, &journal, now, early)) return -1;
	clock_only = early && nu54_install_certificate_window(early->from, early->until, now) != NU54_CERTIFICATE_CURRENT;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	memset(&registration_clock, 0, sizeof(registration_clock)); /* a new session told no time */
	/* A board without an owner may be behind the phone after a restart, and only the owner tells it
	 * the time (after the registration). Until then its requests are not refused for an expiry far
	 * ahead of the board's clock; they must still lie ahead (decision of 2026-12-02). */
	if (profile == NU54_V2_MANAGEMENT && (!vault->record.generation || (vault->record.flags & NU54_VAULT_RELEASED)))
		nu54_v2_link_allow_late_clock(&link);
#endif
	return 0;
}

static void poll_tls(struct k_work *ignored)
{
	(void)ignored;
	struct bt_conn *refused = NULL; /* the radio link of a management session whose message was refused */
	bool refresh_adv = false;
	k_mutex_lock(&pilot_lock, K_FOREVER);
	if (!connection) goto done;
#if defined(CONFIG_NU54_HW_V2)
	if (hw_v2_rebooting) goto failed;
#endif
	if (install_phase != INSTALL_IDLE) {
		const bool had_window = enrollment_window != 0;
		const int rc = poll_install(k_uptime_get());
		refresh_adv = had_window && enrollment_window == 0;
		if (rc) goto failed;
		goto wait;
	}
	const nu54_install_policy *policy = device_install_policy();
	if (!policy || !session_live(k_uptime_get()) || (approval.pending && pay_link_waiting())) goto failed;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	if (clock_wait_over(k_uptime_get())) goto failed;
#endif
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA)
	if (limits_approval.pending && (pay_link_waiting() || trusted_now() >= limits_approval.intent.expires)) goto failed;
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
	if (finality_approval.pending && (pay_link_waiting() || trusted_now() >= finality_approval.intent.expires || trusted_now() >= link.pending_expiry)) goto failed;
#endif
#endif
#if defined(CONFIG_NU54_HD_RECOVERY)
	if (direct.pending && (pay_link_waiting() || trusted_now() >= direct.expiry)) goto failed;
#endif
#if defined(CONFIG_NU54_WALLET_CHAINS)
	if (chains.pending && (pay_link_waiting() || trusted_now() >= chains.expiry)) goto failed;
#endif
	if (!bound) {
		int result = mbedtls_ssl_handshake(&tls);
		if (result == MBEDTLS_ERR_SSL_WANT_READ || result == MBEDTLS_ERR_SSL_WANT_WRITE) goto wait;
		const nu54_vault *vault = device_vault_owner();
		const uint8_t *pin = policy->terminal;
		/* Grants name no phone: without an owner the session is pinned to none. */
		if (profile == NU54_V2_MANAGEMENT && !nu54_owner_session_pin(vault, NULL, &pin)) goto failed;
		if (result || trusted_now() >= policy->not_after) goto failed;
		if (k_uptime_get() < recovery_window) {
			if (profile != NU54_V2_MANAGEMENT || !vault->record.generation ||
			    (vault->record.flags & NU54_VAULT_REVOKED) ||
			    device_tls_v2_bind(&tls, &link, profile, NULL, &journal, trusted_now(), NULL) ||
			    !memcmp(pin, link.peer_identity, 32)) goto failed;
			recovering = true;
		} else if (bind_session(vault, pin, trusted_now())) goto failed;
		bound = true;
		/* Only a session that began while SW4's window was open may start a registration. */
		session_window = profile == NU54_V2_MANAGEMENT && !recovering && install_window_live(k_uptime_get());
#if defined(CONFIG_NU54_SPENDING_PROFILE)
		journal_new_session();
#endif
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA)
		if (profile == NU54_V2_MANAGEMENT && !recovering && vault->record.generation &&
		    (vault->record.flags & NU54_VAULT_PERSONAL) && device_owner_limits_platform_qualified())
			nu54_owner_idle_start(&owner_idle, vault->record.generation, k_uptime_get());
#endif
	}
	for (unsigned reads = 0; reads < 8; ++reads) {
		uint8_t bytes[256];
		int result = mbedtls_ssl_read(&tls, bytes, sizeof(bytes));
		if (result == MBEDTLS_ERR_SSL_WANT_READ || result == MBEDTLS_ERR_SSL_WANT_WRITE) goto wait;
		if (result <= 0) goto failed;
		if (stream(bytes, (size_t)result)) {
			/* reset_link leaves the radio link up, and the phone would wait for an answer that does
			 * not come. A refused management message ends the link, so the phone learns it at once. */
			if (profile == NU54_V2_MANAGEMENT) refused = bt_conn_ref(connection);
			goto failed;
		}
#if defined(CONFIG_NU54_HW_V2)
		if (hw_v2_rebooting) goto failed;
#endif
	}
wait:
	k_work_reschedule(&worker, K_MSEC(25));
	goto done;
failed:
	reset_link();
done:
	k_mutex_unlock(&pilot_lock);
	if (refresh_adv) (void)ble_links_refresh_owner_adv();
	if (refused) {
		bt_conn_disconnect(refused, BT_HCI_ERR_REMOTE_USER_TERM_CONN);
		bt_conn_unref(refused);
	}
}

static int sign(void *context, const uint8_t digest[32], uint8_t signature[64])
{
	const nu54_install_policy *policy = device_install_policy();
	if (!policy) return -1;
#if defined(CONFIG_NU54_HD_RECOVERY)
	if (policy->payer_role == NU54_V2_OWNER_ROLE) return device_hd_sign(context, digest, signature);
#else
	(void)context;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	return policy->payer_role == NU54_V2_OWNER_ROLE ? device_spending_sign(digest, signature) : -1;
#else
	if (policy->payer_role == NU54_V2_OWNER_ROLE) return -1;
#endif
#endif
	return device_install_sign(digest, signature);
}

void device_pilot_button(uint32_t prompt, bool approved)
{
	k_mutex_lock(&pilot_lock, K_FOREVER);
#if defined(__ZEPHYR__) || defined(NU54_TEST_PILOT_DISCONNECT_ON_FAIL)
	struct bt_conn *failed_conn = NULL;
#endif
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	bool done_well = false; /* the session ends, but nothing was refused */
	bool unowned_pin = false; /* the PIN was set for a first owner the vault has not taken */
#endif
	if (prompt != (uint32_t)atomic_get(&pending_prompt)) goto done;
	if (owner_idle.generation) {
		int64_t now = k_uptime_get();
		uint64_t current = trusted_now();
		if (!session_live(now) || !current || current >= link.pending_expiry) goto failed;
		if (approved && !nu54_owner_idle_activity(&owner_idle, owner_idle.generation, now)) goto failed;
	}
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA)
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
	if (finality_approval.pending) {
		nu54_v2_request reply={.command=NU54_V2_REPLY,.expires=link.pending_expiry};uint8_t answer[2]={OWNER_FINALITY_ENROLL_OP,0};
		memcpy(reply.id,link.pending_id,sizeof(reply.id));
		if(!approved){reply.payload=answer;reply.payload_length=2;nu54_v2_link_send(&link,&reply,send_frame,NULL);goto failed;}
		int pin = pilot_pin(false, prompt);
		const nu54_vault *vault=device_vault_owner();
		if(pin || prompt!=(uint32_t)atomic_get(&pending_prompt) || !finality_displayed || !connection || !device_install_policy() ||
		   !vault->enabled || (vault->record.flags & NU54_VAULT_REVOKED) || vault->record.generation!=finality_enrollment.generation ||
		   link.closed || link.profile!=NU54_V2_MANAGEMENT || link.peer!=NU54_V2_OWNER ||
		   memcmp(link.epoch,finality_enrollment.session,16) || memcmp(link.pending_id,finality_enrollment.request,16) ||
		   trusted_now()>=link.pending_expiry || pay_link_waiting())goto failed;
		int result=device_owner_finality_enroll_ps(&finality_enrollment,device_install_earliest(),device_install_now(),prompt,NU54_LOCAL_APPROVE,
		 &finality_approval,device_install_verify_authority,finality_issuer_proof,device_install_verify_display,finality_display_proof,device_install_independent_finality_key);
		if(result!=0 && result!=NU54_FINALITY_ALREADY)goto failed;
		answer[1]=(uint8_t)(result==NU54_FINALITY_ALREADY?2:1);reply.payload=answer;reply.payload_length=2;
		nu54_v2_link_send(&link,&reply,send_frame,NULL);goto failed;
	}
#endif
	if (limits_approval.pending) {
		bool set = limits_operation == NU54_LIMIT_SET_CHANGE_OP || limits_operation == NU54_LIMIT_SET_CAPS_OP;
		size_t status = set ? 2 : 1;
		uint8_t answer[11] = {limits_operation, set ? NU54_LIMIT_SET_WIRE_VERSION : 0};
		nu54_v2_request reply = {.command=NU54_V2_REPLY,.expires=link.pending_expiry};
		memcpy(reply.id,link.pending_id,sizeof(reply.id));
		if (!approved) {
			reply.payload=answer; reply.payload_length=status+1;
			nu54_v2_link_send(&link,&reply,send_frame,NULL);
			goto failed;
		}
		int pin=pilot_pin(false,prompt);
		const nu54_vault *vault=device_vault_owner();
		const nu54_local_intent *intent=&limits_approval.intent;
		if (pin || prompt!=(uint32_t)atomic_get(&pending_prompt) || !limits_displayed || !connection ||
		    !device_install_policy() || !vault->enabled || (vault->record.flags & NU54_VAULT_REVOKED) ||
		    vault->record.generation!=intent->generation || link.closed || link.profile!=NU54_V2_MANAGEMENT ||
		    link.peer!=NU54_V2_OWNER || memcmp(link.epoch,intent->session,sizeof(link.epoch)) ||
		    memcmp(link.pending_id,intent->request,sizeof(link.pending_id)) || pay_link_waiting()) goto failed;
		uint64_t lower=device_install_earliest(),upper=device_install_now();
		int result;
		if (set) {
			result=device_owner_limits_confirm_recipients_ps(&limits_set_change,lower,upper,prompt,
				NU54_LOCAL_APPROVE,&limits_approval,limits_proof,hash,device_install_verify_display);
		} else if (limits_change.initialize) {
			result=device_owner_limits_initialize_confirm_ps(&limits_change,lower,upper,prompt,
				NU54_LOCAL_APPROVE,&limits_approval,limits_proof,hash,device_install_verify_display);
		} else {
			result=device_owner_limits_confirm_ps(&limits_change,lower,upper,prompt,
				NU54_LOCAL_APPROVE,&limits_approval,limits_proof,hash,device_install_verify_display);
		}
		if (result) goto failed;
		answer[status]=1;
		sys_put_be64(set ? limits_set_change.not_before : limits_change.not_before,answer+status+1);
		reply.payload=answer;
		reply.payload_length=status+1+(limits_change.initialize && !set ? 0 : 8);
		nu54_v2_link_send(&link,&reply,send_frame,NULL);
		goto failed;
	}
#endif
#if defined(CONFIG_NU54_WALLET_CHAINS)
	if (chains.pending) {
		nu54_v2_request reply = {.expires = link.pending_expiry};
		memcpy(reply.id, link.pending_id, sizeof(reply.id));
		if (!approved) {
			const uint8_t refused = 0;
			send_receipt(&reply, &refused, 1);
			goto failed;
		}
		int pin = pilot_pin(false, prompt);
		if (prompt != (uint32_t)atomic_get(&pending_prompt)) goto done;
		const nu54_vault *vault = device_vault_owner();
		uint8_t tx[NU54_CHAIN_REPLY_MAX];
		size_t length;
		if (pin || !connection || pay_link_waiting() || !vault->enabled ||
		    (vault->record.flags & NU54_VAULT_REVOKED) ||
		    device_chains_complete(&chains, &link, trusted_now(), vault->record.generation,
					   prompt, tx, &length) || trusted_now() >= chains.expiry) goto failed;
		send_receipt(&reply, tx, length);
		goto failed;
	}
#endif
#if defined(CONFIG_NU54_HD_RECOVERY)
	if (direct.pending) {
		if (!approved) {
			const uint8_t refused = 0;
			nu54_v2_request reply = {.expires = link.pending_expiry};
			memcpy(reply.id, link.pending_id, sizeof(reply.id));
			send_receipt(&reply, &refused, 1);
			goto failed;
		}
		int pin = pilot_pin(false, prompt);
		if (prompt != (uint32_t)atomic_get(&pending_prompt)) goto done;
		uint8_t address[20], tx[LAB_TX_LENGTH];
		size_t length;
		if (pin || !connection || pay_link_waiting() ||
		    !(direct.market ? device_hd_market_address(address) : device_hd_public_address(address)) ||
		    device_evm_complete(&direct, &link, trusted_now(), device_vault_owner()->record.generation,
					prompt, address, tx, &length) || trusted_now() >= direct.expiry) goto failed;
		nu54_v2_request reply = {.expires = link.pending_expiry};
		memcpy(reply.id, link.pending_id, sizeof(reply.id));
		send_receipt(&reply, tx, length);
		goto failed;
	}
#endif
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	if (approved) status_led_pressed();
#endif
	if (enrollment.proven) {
		if (recovering && (!enrollment.independent || k_uptime_get() >= recovery_window)) goto failed;
		if (approved) {
			bool virgin = !recovering && owner_absent(device_vault_owner());
#if defined(CONFIG_NU54_SPENDING_PROFILE)
			if (virgin && link.approval_generation) {
				/* SW1 took the registration: the PIN entry begins now. A phone that offered to hear
				 * it (op 0x76) is told at once, before the PIN, so it can show how to enter it. */
				uint8_t progress[NU54_V2_APPROVAL_PROGRESS_SIZE];
				nu54_v2_request note = {.command = NU54_V2_APPROVAL_PROGRESS, .expires = link.pending_expiry,
					.payload = progress, .payload_length = sizeof(progress)};
				memcpy(note.id, link.pending_id, sizeof(note.id));
				if (!nu54_v2_approval_progress_body(1, link.approval_generation, progress))
					(void)nu54_v2_link_send(&link, &note, send_frame, NULL);
			}
			if (virgin && link.approval_generation) device_recovery_pin_progress(registration_pin_progress);
#endif
			int pin = pilot_pin(virgin, prompt);
#if defined(CONFIG_NU54_SPENDING_PROFILE)
			device_recovery_pin_progress(NULL);
			unowned_pin = virgin;
			if (pin) status_led_event(NU54_EVENT_REFUSED);
#endif
			if (prompt != (uint32_t)atomic_get(&pending_prompt)) goto done;
			if (pin || !device_install_policy() || !enrollment.proven ||
			    (recovering && (!enrollment.independent || k_uptime_get() >= recovery_window))) goto failed;
		}
		nu54_vault *vault = device_vault_owner();
		uint64_t now = trusted_now();
		if (link.pending_expiry <= now) goto failed;
		const bool first_owner = approved && !recovering && vault->enabled && owner_absent(vault);
#if defined(CONFIG_NU54_SPENDING_PROFILE)
		/* The wallet key is made here, for the first owner, right before the vault takes that
		 * owner. A board without an owner holds no key, also after a factory reset. */
		if (first_owner && device_spending_enroll()) goto failed;
#endif
		if (nu54_owner_confirm(&enrollment, vault, &link, now, prompt, approved)) {
#if defined(CONFIG_NU54_OWNER_WAIT_ADV)
			/* A write that failed may have stored the owner all the same; the vault then stops
			 * and says nothing until the restart. The board must not go on advertising for a
			 * next owner, and dropping centrals that wait, as if it surely had none. */
			if (first_owner && !(vault->enabled && owner_absent(vault))) (void)pay_link_owner_wait(false);
#endif
			goto failed;
		}
#if defined(CONFIG_NU54_SPENDING_PROFILE)
		unowned_pin = false;
		if (first_owner && registration_clock.pending) {
			/* The registration completed: its SW1 and PIN stand for the button. What the clock rule
			 * says (moved, not forward, past the grant's end, late) the owner's next session reads. */
			uint8_t moved[NU54_CLOCK_SET_REPLY_SIZE];
			nu54_install_told_carry(&registration_clock.told, k_uptime_get());
			(void)clock_take(&registration_clock.told, true, moved);
		}
		memset(&registration_clock, 0, sizeof(registration_clock));
#endif
#if defined(CONFIG_NU54_OWNER_WAIT_ADV)
		/* Only this registers an owner. With one the board stops advertising by itself. */
		if (first_owner) (void)pay_link_owner_wait(false);
#else
		(void)first_owner;
#endif
		uint8_t status[NU54_OWNER_STATUS_SIZE];
		/* The owner changed: no bond may outlive the previous owner phone. This runs on the TLS
		 * work item, off the Bluetooth thread, and the phone in session holds no bond. */
		clear_legacy_bonds();
		if (nu54_owner_status(vault, &owner_crypto, &enrollment, status)) goto failed;
		report_legacy_bonds(status);
		nu54_v2_request reply = {.command = NU54_V2_REPLY, .expires = link.pending_expiry,
			.payload = status, .payload_length = sizeof(status)};
		memcpy(reply.id, link.pending_id, sizeof(reply.id));
		nu54_v2_link_send(&link, &reply, send_frame, NULL);
		if (recovering) {
			recovery_window = 0;
		}
#if defined(CONFIG_NU54_SPENDING_PROFILE)
		done_well = true;
#endif
		goto failed; /* A changed generation retires the authenticated session. */
	}
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	if (clock_wait.pending) {
		const int took = clock_button(approved);
		if (!took) goto answered;
		done_well = took > 0; /* the clock moved, and the session ends by its certificate */
		goto failed;
	}
	if (spend_action.pending) {
		if (spending_button(prompt, approved)) goto failed;
		goto answered;
	}
#if defined(CONFIG_NU54_HW_V2)
	if (hw_v2_pending.pending) {
		if (hw_v2_button(prompt, approved)) goto failed;
		if (hw_v2_rebooting) goto done;
		goto answered;
	}
#endif
#endif
	if (!approval.pending) goto done;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	if (order_button(prompt, approved, &done_well)) goto failed;
	if (!approved) goto failed; /* a refusal ends the session, as on the other payment routes */
	goto answered;
#else
	if (!approved) {
		const uint64_t generation = approval.intent.generation;
		nu54_pilot_refusal refusal;
		if (!display_confirmed || !refusal_slot ||
		    nu54_pilot_refuse(&approval, &link, active_quote, trusted_now(), prompt, hash, &refusal) ||
		    psa_its_set(PILOT_REFUSAL_UID + refusal_slot, sizeof(refusal), &refusal, PSA_STORAGE_FLAG_NONE)
		        != PSA_SUCCESS) goto failed;
		nu54_v2_request reply = {.expires = link.pending_expiry};
		memcpy(reply.id, refusal.request, sizeof(reply.id));
		send_payment_decision(&reply, generation, NULL);
		goto failed;
	}
	if (!display_confirmed || !receipt_slot) goto failed;
	/* Board PIN consumes its own physical events. Revalidate the approval after unlocking. */
	int pin = pilot_pin(false, prompt);
	const nu54_install_policy *policy = device_install_policy();
	if (prompt != (uint32_t)atomic_get(&pending_prompt)) goto done;
	uint8_t payer[20];
	if (pin || !policy || !approval.pending || !display_confirmed || !connection || pay_link_waiting() ||
	    !payment_generation_current(policy) || !payment_address(policy, payer) ||
	    trusted_now() >= approval.intent.expires) goto failed;
	nu54_pilot_receipt receipt = {.generation = policy->payer_generation};
	memcpy(receipt.request, approval.intent.request, sizeof(receipt.request));
	struct psa_storage_info_t info;
	if (psa_its_get_info(PILOT_RECEIPT_UID + receipt_slot, &info) != PSA_ERROR_DOES_NOT_EXIST ||
	    hash(approval.intent.preimage, sizeof(approval.intent.preimage), receipt.digest)) goto failed;
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA)
	if (device_vault_owner()->record.flags & NU54_VAULT_PERSONAL) {
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
		goto failed; /* Personal commerce quotes are not in the 8283 direct-EVM scope. */
#else
		uint8_t board[32];
		if (hash(device_vault_owner()->record.identity,sizeof(device_vault_owner()->record.identity),board) ||
		    device_owner_limits_authorize_pilot_ps(board,policy->payer_generation,active_quote,
			    receipt.request,receipt.digest,approval.intent.expires,device_install_earliest(),device_install_now())) goto failed;
#endif
	}
#endif
	if (nu54_pilot_complete(&approval, &link, policy->payer_generation, trusted_now(), prompt,
				NU54_LOCAL_APPROVE, payer, sign, payer, receipt.signature)) goto failed;
	receipt.complete = 1;
	if (psa_its_set(PILOT_RECEIPT_UID + receipt_slot, sizeof(receipt), &receipt, PSA_STORAGE_FLAG_NONE) != PSA_SUCCESS) goto failed;
	nu54_v2_request reply = {.expires = link.pending_expiry};
	memcpy(reply.id, receipt.request, sizeof(reply.id));
	if (send_payment_decision(&reply, receipt.generation, receipt.signature)) goto failed;
#endif
#if defined(CONFIG_NU54_SPENDING_PROFILE)
answered:
#endif
	atomic_set(&pending_prompt, 0);
	board_io_set_prompt(0);
	status_led_waiting(false);
	goto done;
failed:
#if defined(__ZEPHYR__) || defined(NU54_TEST_PILOT_DISCONNECT_ON_FAIL)
	failed_conn = (profile == NU54_V2_MANAGEMENT && connection) ? bt_conn_ref(connection) : NULL;
#endif
	reset_link();
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	if (!done_well) status_led_event(NU54_EVENT_REFUSED);
#endif
done:
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	/* The registration did not complete, wherever it stopped: the board still has no owner, so it
	 * keeps neither the key nor the PIN that were set for one. The next person sets a new PIN. */
	if (unowned_pin) device_spending_withdraw();
#endif
	k_mutex_unlock(&pilot_lock);
#if defined(__ZEPHYR__) || defined(NU54_TEST_PILOT_DISCONNECT_ON_FAIL)
	if (failed_conn) {
		bt_conn_disconnect(failed_conn, BT_HCI_ERR_REMOTE_USER_TERM_CONN);
		bt_conn_unref(failed_conn);
	}
#endif
}

bool device_pilot_waiting(void)
{
	return atomic_get(&pending_prompt) != 0;
}

bool device_pilot_active(void) { return device_install_required(); }

bool device_pilot_window_open(void)
{
	/* The Bluetooth side asks while it holds its own locks, and this thread may wait for those with
	 * the pilot lock held: it never waits here, and keeps the last answer when the lock is busy. */
	if (!k_mutex_lock(&pilot_lock, K_NO_WAIT)) {
		atomic_set(&window_open_cache, install_window_live(k_uptime_get()) ? 1 : 0);
		k_mutex_unlock(&pilot_lock);
	}
	return atomic_get(&window_open_cache) != 0;
}

int device_pilot_device_id(uint8_t out[32])
{
	/* The identity never changes once the vault holds it; no lock is taken, so the Bluetooth side
	 * may ask while it holds its own. */
	const nu54_vault *vault = device_vault_owner();
	return vault->enabled ? hash(vault->record.identity, sizeof(vault->record.identity), out) : -1;
}

bool device_pilot_initialized(void)
{
	k_mutex_lock(&pilot_lock, K_FOREVER);
	bool ok = initialized;
	k_mutex_unlock(&pilot_lock);
	return ok;
}

bool device_pilot_owner_absent(void)
{
	k_mutex_lock(&pilot_lock, K_FOREVER);
	const nu54_vault *vault = device_vault_owner();
	/* A vault that stopped after a failed write does not say who owns the board. */
	bool absent = initialized && device_pilot_active() && vault->enabled && owner_absent(vault);
	k_mutex_unlock(&pilot_lock);
	return absent;
}

bool device_pilot_engaged(const struct bt_conn *conn)
{
	k_mutex_lock(&pilot_lock, K_FOREVER);
	/* The session and the installation end by their own deadlines. A ticket that was started is
	 * only cleared by the next write, so its deadline is applied here. */
	bool engaged = conn && nu54_owner_wait_engaged(conn == connection, conn == display_connection,
						       conn == ticket_peer, k_uptime_get(), install_deadline);
	k_mutex_unlock(&pilot_lock);
	return engaged;
}

void device_pilot_enrollment_window(void)
{
	k_mutex_lock(&pilot_lock, K_FOREVER);
	if (install_phase != INSTALL_IDLE) reset_link();
	reset_install_input();
	device_install_consume_offer();
	install_public[0] = NU54_INSTALL_BOOTSTRAP_VERSION;
	const int64_t now = k_uptime_get();
	enrollment_window = initialized && psa_generate_random(install_public + 1, sizeof(install_public) - 1) == PSA_SUCCESS ?
			    now + PILOT_TIMEOUT_MS : 0;
	atomic_set(&window_open_cache, install_window_live(now) ? 1 : 0);
	k_mutex_unlock(&pilot_lock);
	(void)ble_links_refresh_owner_adv();
}

int device_pilot_install_pins(uint8_t output[64])
{
	k_mutex_lock(&pilot_lock, K_FOREVER);
	int result = install_window_live(k_uptime_get()) ? device_install_public_pins(output) : -1;
	k_mutex_unlock(&pilot_lock);
	return result;
}

bool device_pilot_recovery_window(void)
{
	k_mutex_lock(&pilot_lock, K_FOREVER);
	bool available = ready && device_install_policy() && device_vault_owner()->enabled &&
			 device_vault_owner()->record.generation &&
			 !(device_vault_owner()->record.flags & NU54_VAULT_REVOKED) && !pay_link_waiting();
	struct bt_conn *prior = NULL;
	if (available) {
		if (connection) prior = bt_conn_ref(connection);
		reset_link();
		reset_install_input();
		enrollment_window = 0;
		atomic_set(&window_open_cache, 0);
		recovery_window = k_uptime_get() + 120000;
	}
	k_mutex_unlock(&pilot_lock);
	if (available) (void)ble_links_refresh_owner_adv();
	if (prior) {
		bt_conn_disconnect(prior, BT_HCI_ERR_REMOTE_USER_TERM_CONN);
		bt_conn_unref(prior);
	}
	return available;
}

#if defined(CONFIG_NU54_SPENDING_PROFILE)
/* Saves the board's time while a grant runs, so a restart continues from it. */
static void keep_time(struct k_work *ignored)
{
	(void)ignored;
	k_mutex_lock(&pilot_lock, K_FOREVER);
	const int64_t wait = device_install_keep_time();
	k_mutex_unlock(&pilot_lock);
	if (wait >= 0) k_work_reschedule(&clock_worker, K_MSEC(wait));
}

/* Once at start, after the stored grant was looked for, with or without one found: an order that
 * was open when the owner's phone moved the clock stays open through the restart. */
static void resume_order_hold(void)
{
	device_order_resume(k_uptime_get(), device_install_order_hold());
}
#endif

void device_pilot_init(void)
{
	mbedtls_ssl_init(&tls);
	k_work_init_delayable(&worker, poll_tls);
	initialized = device_install_init() == 0;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	k_work_init_delayable(&clock_worker, keep_time);
#if defined(CONFIG_NU54_HW_V2)
	k_work_init(&hw_v2_telemetry_work, hw_v2_telemetry_push_fn);
	nu54_hw_v2_sw_set_telemetry_cb(hw_v2_telemetry_on_change);
	nu54_hw_v2_led_set_telemetry_cb(hw_v2_telemetry_on_change);
	if (hw_v2_is_zero(hw_v2_mode.hw_uid, sizeof(hw_v2_mode.hw_uid))) {
		uint8_t id_hash[32] = {0};
		if (!device_pilot_device_id(id_hash)) memcpy(hw_v2_mode.hw_uid, id_hash, sizeof(hw_v2_mode.hw_uid));
	}
#endif
	/* The reset that a power cut interrupted is finished first: it removes the stored grant. */
	initialized = initialized && device_spending_init() == 0;
	if (initialized) {
		struct provisioned_tls *bank = &tls_banks[tls_bank];
		if (device_install_restore(install_bundle, sizeof(install_bundle), &bank->ca, &bank->board, &bank->key,
					   bank->profiles) == 0) {
			ready = true;
			k_work_reschedule(&clock_worker, K_NO_WAIT);
		} else {
			free_tls_bank(bank);
		}
		mbedtls_platform_zeroize(install_bundle, sizeof(install_bundle));
		resume_order_hold();
	}
#endif
	/* Bluetooth and its bond settings are loaded before this runs (pay_link_init). A commercial
	 * board keeps no legacy bond, including one a power cut left behind after an owner change. */
	if (initialized && device_pilot_active()) clear_legacy_bonds();
}

static ssize_t receive_bytes(struct bt_conn *conn, const struct bt_gatt_attr *attribute,
			     const void *data, uint16_t length, uint16_t offset, uint8_t flags)
{
	(void)attribute;
	(void)flags;
	if (offset || !length) return BT_GATT_ERR(BT_ATT_ERR_WRITE_NOT_PERMITTED);
	const uint8_t *bytes = data;
	k_mutex_lock(&pilot_lock, K_FOREVER);
	ssize_t result = BT_GATT_ERR(BT_ATT_ERR_WRITE_NOT_PERMITTED);
#if defined(CONFIG_NU54_HW_V2)
	if (hw_v2_rebooting) goto done;
#endif
	if (install_phase == INSTALL_IDLE && (!ready || !device_install_policy())) goto done;
	if (!connection) {
		if (bytes[0] != NU54_V2_MANAGEMENT && bytes[0] != NU54_V2_PAYMENT) goto done;
		if (k_uptime_get() < recovery_window && bytes[0] != NU54_V2_MANAGEMENT) goto done;
		profile = (nu54_v2_profile)bytes[0];
		if (mbedtls_ssl_setup(&tls, &tls_banks[tls_bank].profiles[profile - 1].config)) goto done;
		connection = bt_conn_ref(conn);
		session_began = k_uptime_get();
		deadline = session_began + PILOT_TIMEOUT_MS;
		mbedtls_ssl_set_bio(&tls, NULL, push, pull, NULL);
		++bytes;
	} else if (connection != conn) goto done;
	size_t count = length - (size_t)(bytes != data);
	if (ring_buf_space_get(&pilot_rx) < count) {
		reset_link();
		goto done;
	}
	ring_buf_put(&pilot_rx, bytes, count);
	k_work_reschedule(&worker, K_NO_WAIT);
	result = length;
done:
	k_mutex_unlock(&pilot_lock);
	return result;
}

static ssize_t read_install_nonce(struct bt_conn *conn, const struct bt_gatt_attr *attribute,
			  void *data, uint16_t length, uint16_t offset)
{
	uint8_t public_value[NU54_INSTALL_BOOTSTRAP_PUBLIC_SIZE];
	k_mutex_lock(&pilot_lock, K_FOREVER);
	bool live = install_window_live(k_uptime_get());
	memcpy(public_value, install_public, sizeof(public_value));
	k_mutex_unlock(&pilot_lock);
	return live ? bt_gatt_attr_read(conn, attribute, data, length, offset, public_value, sizeof(public_value)) :
	       BT_GATT_ERR(BT_ATT_ERR_READ_NOT_PERMITTED);
}

static void free_tls_bank(struct provisioned_tls *bank)
{
	mbedtls_ssl_config_free(&bank->profiles[0].config);
	mbedtls_ssl_config_free(&bank->profiles[1].config);
	mbedtls_pk_free(&bank->key);
	mbedtls_x509_crt_free(&bank->board);
	mbedtls_x509_crt_free(&bank->ca);
	memset(bank, 0, sizeof(*bank));
}

static int apply_install(const uint8_t *bundle, size_t length)
{
#if defined(CONFIG_NU54_HD_RECOVERY)
	if (device_hd_pending()) return -1;
	if (length >= 4 && !memcmp(bundle, "N54H", 4)) {
		struct provisioned_tls *active = &tls_banks[tls_bank];
		if (!ready || device_install_check_hd(bundle, length) ||
		    device_hd_configure(&active->board, &active->key, trusted_now, bundle + 141, length - 141 - 64)) return -1;
		device_install_consume_offer();
		return 0;
	}
#endif
	unsigned next = tls_bank ^ 1;
	struct provisioned_tls *bank = &tls_banks[next];
	if (device_install_load(bundle, length, &bank->ca, &bank->board, &bank->key, bank->profiles)) {
		free_tls_bank(bank);
		return -1;
	}
#if defined(CONFIG_NU54_HD_RECOVERY)
	device_hd_clear();
#endif
	free_tls_bank(&tls_banks[tls_bank]);
	tls_bank = next;
	ready = true;
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	journal_follow_time(); /* a fresh grant sets the latest possible time, also to an earlier one */
	k_work_reschedule(&clock_worker, K_NO_WAIT);
#endif
	return 0;
}

/* Only the public authority ticket may be assembled before TLS. */
static ssize_t provision(struct bt_conn *conn, const struct bt_gatt_attr *attribute,
			 const void *data, uint16_t length, uint16_t offset, uint8_t flags)
{
	(void)attribute;
	if (offset || flags || length <= 4) return BT_GATT_ERR(BT_ATT_ERR_INVALID_ATTRIBUTE_LEN);
	const uint8_t *bytes = data;
	size_t total = sys_get_be16(bytes), position = sys_get_be16(bytes + 2);
	size_t payload = length - 4u;
	if (total > NU54_INSTALL_BOOTSTRAP_TICKET_MAX || position > total || payload > total - position)
		return BT_GATT_ERR(BT_ATT_ERR_INVALID_ATTRIBUTE_LEN);
	k_mutex_lock(&pilot_lock, K_FOREVER);
	ssize_t result = BT_GATT_ERR(BT_ATT_ERR_WRITE_NOT_PERMITTED);
	int64_t now = k_uptime_get();
	if (!install_window_live(now) || connection ||
	    !bt_gatt_is_subscribed(conn, &pilot_service.attrs[4], BT_GATT_CCC_NOTIFY)) goto done;
#if defined(CONFIG_NU54_HD_RECOVERY)
	if (device_hd_pending()) goto done;
#endif
	if (ticket_peer && now >= install_deadline) reset_install_input();
	if (ticket_peer && ticket_peer != conn) goto done;
	if (position == 0) {
		reset_install_input();
		ticket_peer = bt_conn_ref(conn);
		install_total = total;
		install_deadline = now + 15000;
	}
	if (ticket_peer != conn || install_total != total || install_used != position) goto done;
	memcpy(install_bundle + position, bytes + 4, payload);
	install_used += payload;
	if (install_used == total) {
		const uint8_t *certificate;
		size_t certificate_length;
		int rc = nu54_install_bootstrap_ticket(install_bundle, total, install_public,
					      device_install_verify_authority, &certificate, &certificate_length);
		if (!rc) rc = mbedtls_x509_crt_parse_der(&install_station, certificate, certificate_length);
		if (!rc && !device_install_distinct_station(&install_station)) rc = -1;
		if (!rc) rc = device_tls_bootstrap_setup(&tls, &install_tls, &install_station);
		reset_install_input();
		if (rc) {
			mbedtls_ssl_free(&tls);
			mbedtls_ssl_init(&tls);
			mbedtls_ssl_config_free(&install_tls);
			mbedtls_x509_crt_free(&install_station);
			goto done;
		}
		connection = bt_conn_ref(conn);
		install_phase = INSTALL_HANDSHAKE;
		install_deadline = MIN(enrollment_window, now + 30000);
		mbedtls_ssl_set_bio(&tls, NULL, push, pull, NULL);
		k_work_reschedule(&worker, K_NO_WAIT);
	}
	result = length;
done:
	k_mutex_unlock(&pilot_lock);
	return result;
}

/* The independent display reconstructs the approval separately. The public
 * characteristic can return only a slice of the pending random challenge. */
static ssize_t read_display(struct bt_conn *conn, const struct bt_gatt_attr *attribute,
			    void *data, uint16_t length, uint16_t offset)
{
	k_mutex_lock(&pilot_lock, K_FOREVER);
	ssize_t result = BT_GATT_ERR(BT_ATT_ERR_READ_NOT_PERMITTED);
	if (owner_idle.generation && !session_live(k_uptime_get())) {
		reset_link();
		k_mutex_unlock(&pilot_lock);
		return result;
	}
	const uint8_t (*challenge)[32] = NULL;
	uint64_t now = trusted_now();
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA)
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
	if (finality_approval.pending && !finality_displayed && now < link.pending_expiry &&
	    now < finality_approval.intent.expires)
		challenge = &finality_enrollment.challenge;
	else
#endif
	if (limits_approval.pending && !limits_displayed && now < limits_approval.intent.expires)
		challenge = (limits_operation == NU54_LIMIT_SET_CHANGE_OP || limits_operation == NU54_LIMIT_SET_CAPS_OP) ?
			    &limits_set_change.challenge : &limits_change.challenge;
	else
#endif
	if (approval.pending && !display_confirmed && now < approval.intent.expires)
		challenge = &display_challenge;
#if defined(CONFIG_NU54_HD_RECOVERY)
	else if (direct.pending && !direct.displayed && now < direct.expiry)
		challenge = &direct.challenge;
#endif
#if defined(CONFIG_NU54_WALLET_CHAINS)
	else if (chains.pending && !chains.displayed && now < chains.expiry)
		challenge = &chains.challenge;
#endif
	if (challenge)
		result = bt_gatt_attr_read(conn, attribute, data, length, offset, *challenge, sizeof(*challenge));
	k_mutex_unlock(&pilot_lock);
	return result;
}

static ssize_t confirm_display(struct bt_conn *conn, const struct bt_gatt_attr *attribute,
			       const void *data, uint16_t length, uint16_t offset, uint8_t flags)
{
	(void)attribute;
	if (offset || flags || length <= 1 || length > 65) return BT_GATT_ERR(BT_ATT_ERR_INVALID_ATTRIBUTE_LEN);
	k_mutex_lock(&pilot_lock, K_FOREVER);
	ssize_t result = BT_GATT_ERR(BT_ATT_ERR_WRITE_NOT_PERMITTED);
	bool completed = false;
	if (conn == connection || !device_install_policy() ||
	    (owner_idle.generation && !session_live(k_uptime_get()))) goto done;
	bool waiting = approval.pending || enrollment.proven;
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA)
	waiting |= limits_approval.pending;
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
	waiting |= finality_approval.pending;
#endif
#endif
#if defined(CONFIG_NU54_HD_RECOVERY)
	waiting |= direct.pending;
#endif
#if defined(CONFIG_NU54_WALLET_CHAINS)
	waiting |= chains.pending;
#endif
	if (!waiting) goto done;
	const uint8_t *bytes = data;
	size_t position = bytes[0], count = length - 1u;
	if (position >= sizeof(display_signature) || count > sizeof(display_signature) - position) goto done;
	if (!position && (!display_connection || display_connection == conn)) {
		if (!display_connection) display_connection = bt_conn_ref(conn);
		display_used = 0;
	}
	if (display_connection != conn || position != display_used) goto done;
	memcpy(display_signature + position, bytes + 1, count);
	display_used += count;
	if (display_used < sizeof(display_signature)) {
		result = length;
		goto done;
	}
	completed = true;
	reset_display_input();
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_LIMITS_PSA)
#if defined(CONFIG_NU54_EXPERIMENTAL_OWNER_FINALITY_ONLY)
	if(finality_approval.pending && !finality_displayed && trusted_now()<link.pending_expiry &&
	   trusted_now()<finality_approval.intent.expires){
		if(device_install_verify_display(finality_statement,sizeof(finality_statement),display_signature))goto done;
		memcpy(finality_display_proof,display_signature,sizeof(finality_display_proof));finality_displayed=true;
		atomic_set(&pending_prompt,(atomic_val_t)finality_approval.intent.physical_prompt);
		board_io_set_prompt(finality_approval.intent.physical_prompt);status_led_waiting(true);result=length;goto done;
	}
#endif
	if (limits_approval.pending && !limits_displayed && trusted_now() < limits_approval.intent.expires) {
		if (device_install_verify_display(limits_statement,limits_statement_length,display_signature)) goto done;
		memcpy(limits_proof,display_signature,sizeof(limits_proof)); limits_displayed=true;
		atomic_set(&pending_prompt,(atomic_val_t)limits_approval.intent.physical_prompt);
		board_io_set_prompt(limits_approval.intent.physical_prompt); status_led_waiting(true);
		result=length; goto done;
	}
#endif
#if defined(CONFIG_NU54_WALLET_CHAINS)
	if (chains.pending) {
		if (device_chains_display(&chains, trusted_now(), display_signature)) goto done;
		atomic_set(&pending_prompt, (atomic_val_t)chains.prompt);
		board_io_set_prompt(chains.prompt);
		status_led_waiting(true);
		result = length;
		goto done;
	}
#endif
#if defined(CONFIG_NU54_HD_RECOVERY)
	if (direct.pending) {
		if (device_evm_display(&direct, trusted_now(), display_signature)) goto done;
		atomic_set(&pending_prompt, (atomic_val_t)direct.prompt);
		board_io_set_prompt(direct.prompt);
		status_led_waiting(true);
		result = length;
		goto done;
	}
#endif
	if (recovering && enrollment.proven && !enrollment.independent && k_uptime_get() < recovery_window &&
	    trusted_now() < enrollment.expiry) {
		if (nu54_owner_authorize_lost(&enrollment, device_vault_owner(), &link, trusted_now(),
					     device_install_verify_recovery, display_signature)) goto done;
		atomic_set(&pending_prompt, (atomic_val_t)enrollment.prompt);
		board_io_set_prompt(enrollment.prompt);
		status_led_waiting(true);
		result = length;
		goto done;
	}
	if (!approval.pending || display_confirmed || trusted_now() >= approval.intent.expires) goto done;
	if (nu54_pilot_display(&approval, active_quote, display_challenge, display_signature,
			       device_install_verify_display)) goto done;
	display_confirmed = true;
	atomic_set(&pending_prompt, (atomic_val_t)approval.intent.physical_prompt);
	board_io_set_prompt(approval.intent.physical_prompt);
	status_led_waiting(true);
	result = length;
done:
	if (completed) memset(display_signature, 0, sizeof(display_signature));
	k_mutex_unlock(&pilot_lock);
	return result;
}
