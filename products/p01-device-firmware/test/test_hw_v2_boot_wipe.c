/* Host integration & regression tests for Phase 0 hotfixes HW-01 and HW-02:
 *   - HW-01: pre-BLE PSA/vault load in device_pilot_hw_v2_boot_check(), hw_uid derivation parity,
 *            fail-closed vault release in hw_v2_wipe_remove_seed(), and non-blocking 4000 ms
 *            post-wipe BLE drain + cold reboot on 0x8d subOp=4 (operator-signed & owner SW1+PIN)
 *            without clobbering status_led_reset_done().
 *   - HW-02: device_install_account_statement() signs BOTH 0x79 (NU54_ACCOUNT_STATEMENT_SIZE) and
 *            0x85 (NU54_SPEND_STATEMENT_SIZE) with P-256 INSTALL_ID (0x54b0) over sha256(statement)
 *            while 0x8d mode attestations remain on Ed25519 (0x54b3).
 */
#include "../core/include/nu54_hw_v2.h"
#include "../core/include/nu54_owner_idle.h"
#include "board_io.h"
#include "device_order.h"
#include "device_spending.h"
#include "device_spending_hd.h"
#include "device_vault.h"
#include "nu54_btc.h"
#include "nu54_evm_tx.h"
#include "nu54_install.h"
#include "nu54_keccak.h"
#include "nu54_local_approval.h"
#include "nu54_order.h"
#include "nu54_owner.h"
#include "nu54_pilot.h"
#include "nu54_sig.h"
#include "nu54_spend_accounts.h"
#include "nu54_spending.h"
#include "nu54_transport_v2.h"
#include "status_led.h"

#include <openssl/bn.h>
#include <openssl/ecdsa.h>
#include <openssl/evp.h>
#include <openssl/hmac.h>
#include <psa/crypto.h>
#include <psa/internal_trusted_storage.h>
#include <secp256k1.h>
#include <secp256k1_recovery.h>
#include <zephyr/kernel.h>

#include <assert.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <sys/types.h>

/* ---- Extra PSA / Zephyr / mbedTLS / BLE definitions for extracted app code ---- */
#define PSA_ALG_ECDSA(h) (8u | (h))
psa_status_t psa_crypto_init(void);

#define NU54_PILOT_PROMPT_MASK UINT32_C(0x80000000)
#define PILOT_TIMEOUT_MS 120000
#define K_FOREVER 0
#define K_NO_WAIT 0
#define K_MSEC(ms) (ms)
#define SYS_REBOOT_COLD 1
#define MBEDTLS_ERR_SSL_WANT_READ (-0x6900)
#define MBEDTLS_ERR_SSL_WANT_WRITE (-0x6880)
#define BT_ATT_ERR_WRITE_NOT_PERMITTED 3
#define BT_GATT_ERR(e) (-(e))
#define BT_HCI_ERR_REMOTE_USER_TERM_CONN 0x13
#define DEVICE_PIN_LOCKED (-1)
#define DEVICE_PIN_LOCKED_RETURNED (-2)
#define DEVICE_PIN_IS_LOCKED(w) ((w) < 0)

typedef int32_t atomic_t;
typedef int32_t atomic_val_t;
static int32_t atomic_get(const atomic_t *v) { return *v; }
static void atomic_set(atomic_t *v, int32_t n) { *v = n; }

struct k_work { int unused; };
struct k_work_delayable { void (*handler)(struct k_work *); };
#define K_WORK_DELAYABLE_DEFINE(name, cb) struct k_work_delayable name = { cb }

typedef struct { int unused; } mbedtls_ssl_config, mbedtls_x509_crt, mbedtls_pk_context;
typedef struct { uint64_t from, until; } device_tls_v2_validity;
typedef struct { mbedtls_ssl_config config; } device_tls_v2_profile;
struct provisioned_tls {
	mbedtls_x509_crt ca, board;
	mbedtls_pk_context key;
	device_tls_v2_profile profiles[2];
};

struct bt_conn { int references; };
struct bt_gatt_attr { int unused; };

static inline void sys_put_be64(uint64_t v, uint8_t dst[8])
{
	for (int i = 7; i >= 0; --i, v >>= 8) dst[i] = (uint8_t)v;
}
static inline void sys_put_be32(uint32_t v, uint8_t dst[4])
{
	dst[0] = (uint8_t)(v >> 24);
	dst[1] = (uint8_t)(v >> 16);
	dst[2] = (uint8_t)(v >> 8);
	dst[3] = (uint8_t)v;
}
static inline uint64_t sys_get_be64(const uint8_t src[8])
{
	uint64_t v = 0;
	for (int i = 0; i < 8; ++i) v = (v << 8) | src[i];
	return v;
}
static inline uint32_t sys_get_le32(const uint8_t src[4])
{
	return (uint32_t)src[0] | ((uint32_t)src[1] << 8) | ((uint32_t)src[2] << 16) | ((uint32_t)src[3] << 24);
}
static inline uint32_t sys_get_be32(const uint8_t src[4])
{
	return ((uint32_t)src[0] << 24) | ((uint32_t)src[1] << 16) | ((uint32_t)src[2] << 8) | (uint32_t)src[3];
}

/* ---- Fake PSA ITS + Crypto (OpenSSL SHA-256/512, HMAC, P-256, Ed25519) ---- */
struct flash_item { uint64_t uid; size_t size; uint8_t data[160]; };
struct vol_key { bool used; uint8_t bytes[128]; size_t len; };

static struct flash_item flash[64];
static struct vol_key vol_keys[4];
static bool psa_initialized;
static unsigned psa_crypto_init_calls;
static bool fail_psa_crypto_init;
static bool fail_its_write_vault;
static bool fail_vault_load;
static unsigned vault_load_calls;
static int64_t fake_uptime = 1000;
static uint8_t fixed_entropy[32];
static bool use_fixed_entropy;

static EVP_PKEY *p256_install_id;
static EVP_PKEY *ed25519_device_key;
static EVP_PKEY *ed25519_operator_key;
static uint8_t ed25519_device_pub[32];
static uint8_t ed25519_operator_pub[32];

static unsigned p256_sign_hash_calls;
static psa_key_id_t last_sign_key_id;
static psa_algorithm_t last_sign_alg;
static unsigned ed25519_sign_calls;

static uint8_t fake_return_vault[20] = {
	0x10, 0x5d, 0x94, 0xe2, 0x69, 0x0e, 0x5d, 0x67, 0x2f, 0xbf,
	0xf6, 0x3c, 0x2f, 0xc1, 0x11, 0x17, 0x52, 0x78, 0x85, 0xba,
};
static bool fake_return_vault_set = true;

static bool hw_v2_commissioned_vault(uint8_t out[20])
{
	if (!fake_return_vault_set) return false;
	memcpy(out, fake_return_vault, 20);
	return true;
}

static bool hw_v2_commissioned_operator_pub(uint8_t out[32])
{
	memcpy(out, ed25519_operator_pub, 32);
	return true;
}

static struct flash_item *find_item(uint64_t uid)
{
	for (size_t i = 0; i < 64; ++i)
		if (flash[i].uid == uid) return &flash[i];
	return NULL;
}

psa_status_t psa_crypto_init(void)
{
	++psa_crypto_init_calls;
	if (fail_psa_crypto_init) return PSA_ERROR_GENERIC_ERROR;
	psa_initialized = true;
	return PSA_SUCCESS;
}

psa_status_t psa_its_get_info(psa_storage_uid_t uid, struct psa_storage_info_t *info)
{
	struct flash_item *it = find_item(uid);
	if (!it) return PSA_ERROR_DOES_NOT_EXIST;
	info->size = it->size;
	return PSA_SUCCESS;
}

psa_status_t psa_its_get(psa_storage_uid_t uid, size_t offset, size_t size, void *data, size_t *used)
{
	struct flash_item *it = find_item(uid);
	assert(!offset);
	if (!it) return PSA_ERROR_DOES_NOT_EXIST;
	*used = size < it->size ? size : it->size;
	memcpy(data, it->data, *used);
	return PSA_SUCCESS;
}

psa_status_t psa_its_set(psa_storage_uid_t uid, size_t size, const void *data, uint32_t flags)
{
	assert(!flags && uid && size <= 160);
	if (fail_its_write_vault && uid == 0x5420u) return PSA_ERROR_GENERIC_ERROR;
	struct flash_item *slot = find_item(uid);
	for (size_t i = 0; !slot && i < 64; ++i)
		if (!flash[i].uid) slot = &flash[i];
	assert(slot);
	slot->uid = uid;
	slot->size = size;
	memcpy(slot->data, data, size);
	return PSA_SUCCESS;
}

psa_status_t psa_its_remove(psa_storage_uid_t uid)
{
	struct flash_item *it = find_item(uid);
	if (!it) return PSA_ERROR_DOES_NOT_EXIST;
	memset(it, 0, sizeof(*it));
	return PSA_SUCCESS;
}

psa_status_t psa_import_key(const psa_key_attributes_t *attrs, const uint8_t *data, size_t len, psa_key_id_t *id)
{
	assert(attrs->type == PSA_KEY_TYPE_HMAC && len <= 128);
	for (size_t i = 0; i < 4; ++i)
		if (!vol_keys[i].used) {
			vol_keys[i].used = true;
			vol_keys[i].len = len;
			memcpy(vol_keys[i].bytes, data, len);
			*id = 0x1000u + (psa_key_id_t)i;
			return PSA_SUCCESS;
		}
	return PSA_ERROR_GENERIC_ERROR;
}

psa_status_t psa_get_key_attributes(psa_key_id_t id, psa_key_attributes_t *attrs)
{
	(void)id; (void)attrs;
	return PSA_ERROR_INVALID_HANDLE;
}

psa_status_t psa_destroy_key(psa_key_id_t id)
{
	if (id >= 0x1000u && id < 0x1004u && vol_keys[id - 0x1000u].used) {
		memset(&vol_keys[id - 0x1000u], 0, sizeof(vol_keys[0]));
		return PSA_SUCCESS;
	}
	return PSA_ERROR_INVALID_HANDLE;
}

psa_status_t psa_mac_compute(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *data, size_t len,
			     uint8_t *out, size_t size, size_t *used)
{
	unsigned int w = 0;
	assert(alg == PSA_ALG_HMAC(PSA_ALG_SHA_512) && size == 64 && id >= 0x1000u && id < 0x1004u);
	struct vol_key *k = &vol_keys[id - 0x1000u];
	assert(k->used);
	if (!HMAC(EVP_sha512(), k->bytes, (int)k->len, data, len, out, &w) || w != 64)
		return PSA_ERROR_GENERIC_ERROR;
	*used = 64;
	return PSA_SUCCESS;
}

psa_status_t psa_hash_compute(psa_algorithm_t alg, const uint8_t *data, size_t len, uint8_t *out, size_t size,
			      size_t *used)
{
	const EVP_MD *md = alg == PSA_ALG_SHA_256 ? EVP_sha256() : alg == PSA_ALG_SHA_512 ? EVP_sha512() : NULL;
	unsigned int w = 0;
	assert(md && size >= (size_t)EVP_MD_get_size(md));
	if (EVP_Digest(data, len, out, &w, md, NULL) != 1) return PSA_ERROR_GENERIC_ERROR;
	*used = w;
	return PSA_SUCCESS;
}

psa_status_t psa_generate_random(uint8_t *out, size_t len)
{
	if (use_fixed_entropy && len == 32) {
		memcpy(out, fixed_entropy, 32);
		use_fixed_entropy = false;
		return PSA_SUCCESS;
	}
	for (size_t i = 0; i < len; ++i) out[i] = (uint8_t)(0x5a ^ i);
	return PSA_SUCCESS;
}

psa_status_t psa_sign_hash(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *digest, size_t length,
			   uint8_t *out, size_t size, size_t *used)
{
	++p256_sign_hash_calls;
	last_sign_key_id = id;
	last_sign_alg = alg;
	if (id != 0x54b0u || !p256_install_id || length != 32 || size < 64) return PSA_ERROR_INVALID_HANDLE;
	EVP_PKEY_CTX *ctx = EVP_PKEY_CTX_new(p256_install_id, NULL);
	uint8_t der[80];
	size_t der_len = sizeof(der);
	int ok = ctx && EVP_PKEY_sign_init(ctx) == 1 && EVP_PKEY_CTX_set_signature_md(ctx, EVP_sha256()) == 1 &&
		 EVP_PKEY_sign(ctx, der, &der_len, digest, length) == 1;
	EVP_PKEY_CTX_free(ctx);
	if (!ok) return PSA_ERROR_GENERIC_ERROR;
	const unsigned char *p = der;
	ECDSA_SIG *sig = d2i_ECDSA_SIG(NULL, &p, (long)der_len);
	if (!sig) return PSA_ERROR_GENERIC_ERROR;
	const BIGNUM *r = NULL, *s = NULL;
	ECDSA_SIG_get0(sig, &r, &s);
	int converted = BN_bn2binpad(r, out, 32) == 32 && BN_bn2binpad(s, out + 32, 32) == 32;
	ECDSA_SIG_free(sig);
	if (!converted) return PSA_ERROR_GENERIC_ERROR;
	*used = 64;
	return PSA_SUCCESS;
}

int device_ripemd160(const uint8_t *data, size_t len, uint8_t out[20])
{
	unsigned int w = 0;
	return EVP_Digest(data, len, out, &w, EVP_ripemd160(), NULL) == 1 && w == 20 ? 0 : -1;
}

static int hash(const uint8_t *data, size_t length, uint8_t digest[32])
{
	size_t used = 0;
	return psa_hash_compute(PSA_ALG_SHA_256, data, length, digest, 32, &used) == PSA_SUCCESS && used == 32 ? 0 : -1;
}

/* ---- OpenSSL Ed25519 & P-256 helpers ---- */
static int ed25519_sign_key(EVP_PKEY *key, const uint8_t *msg, size_t len, uint8_t sig64[64])
{
	EVP_MD_CTX *md = EVP_MD_CTX_new();
	size_t slen = 64;
	int ok = md && EVP_DigestSignInit(md, NULL, NULL, NULL, key) == 1 &&
		 EVP_DigestSign(md, sig64, &slen, msg, len) == 1 && slen == 64;
	EVP_MD_CTX_free(md);
	return ok ? 0 : -1;
}

static int ed25519_verify_pub(const uint8_t pub32[32], const uint8_t *msg, size_t len, const uint8_t sig64[64])
{
	EVP_PKEY *pub = EVP_PKEY_new_raw_public_key(EVP_PKEY_ED25519, NULL, pub32, 32);
	EVP_MD_CTX *md = EVP_MD_CTX_new();
	int ok = pub && md && EVP_DigestVerifyInit(md, NULL, NULL, NULL, pub) == 1 &&
		 EVP_DigestVerify(md, sig64, 64, msg, len) == 1;
	EVP_MD_CTX_free(md);
	EVP_PKEY_free(pub);
	return ok ? 0 : -1;
}

static int p256_verify_msg(EVP_PKEY *key, const uint8_t *msg, size_t len, const uint8_t raw64[64])
{
	ECDSA_SIG *sig = ECDSA_SIG_new();
	BIGNUM *r = BN_bin2bn(raw64, 32, NULL);
	BIGNUM *s = BN_bin2bn(raw64 + 32, 32, NULL);
	EVP_MD_CTX *ctx = EVP_MD_CTX_new();
	unsigned char der[80], *p = der;
	int ok = 0;
	if (sig && r && s && ctx && ECDSA_SIG_set0(sig, r, s) == 1) {
		r = NULL;
		s = NULL;
		int dlen = i2d_ECDSA_SIG(sig, &p);
		if (dlen > 0 && EVP_DigestVerifyInit(ctx, NULL, EVP_sha256(), NULL, key) == 1 &&
		    EVP_DigestVerify(ctx, der, (size_t)dlen, msg, len) == 1) {
			ok = 1;
		}
	}
	BN_free(r);
	BN_free(s);
	ECDSA_SIG_free(sig);
	EVP_MD_CTX_free(ctx);
	return ok ? 0 : -1;
}

int device_install_ed25519_public(uint8_t pub32[32])
{
	memcpy(pub32, ed25519_device_pub, 32);
	return 0;
}

int device_install_ed25519_sign(const uint8_t *msg, size_t len, uint8_t sig64[64])
{
	++ed25519_sign_calls;
	return ed25519_sign_key(ed25519_device_key, msg, len, sig64);
}

int device_install_ed25519_verify(const uint8_t pub32[32], const uint8_t *msg, size_t len, const uint8_t sig64[64])
{
	return ed25519_verify_pub(pub32, msg, len, sig64);
}

/* ---- Vault backed by fake flash ---- */
static nu54_vault vault;
static const uint8_t vault_identity[20] = {
	0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80, 0x90, 0xa0,
	0xb0, 0xc0, 0xd0, 0xe0, 0xf0, 0x11, 0x22, 0x33, 0x44, 0x55,
};

static int v_read(void *ctx, unsigned rec, void *data, size_t size)
{
	(void)ctx;
	struct flash_item *it = find_item(0x5420u + rec);
	if (!it) return NU54_VAULT_ABSENT;
	if (it->size != size) return NU54_VAULT_IO;
	memcpy(data, it->data, size);
	return 0;
}

static int v_write(void *ctx, unsigned rec, const void *data, size_t size)
{
	(void)ctx;
	return psa_its_set(0x5420u + rec, size, data, 0) == PSA_SUCCESS ? 0 : NU54_VAULT_IO;
}

static int v_key(void *ctx, bool personal, bool create, uint8_t addr[20])
{
	(void)ctx; (void)create;
	if (personal) return NU54_VAULT_ABSENT;
	memcpy(addr, vault_identity, 20);
	return 0;
}

int device_vault_load(void)
{
	++vault_load_calls;
	if (fail_vault_load || !psa_initialized) return NU54_VAULT_IO;
	const nu54_vault_storage io = {NULL, v_read, v_write, v_key};
	return nu54_vault_open(&vault, &io);
}

nu54_vault *device_vault_owner(void) { return &vault; }

/* ---- Spies for LED, reboot, BLE, TLS, locks, and pilot state ---- */
enum led_state {
	LED_OFF = 0,
	LED_WAITING,
	LED_RESET_DONE,
	LED_REFUSED,
	LED_SIGNED,
	LED_PRESSED,
};

static enum led_state current_led;
static unsigned led_clear_calls, led_reset_done_calls, led_refused_calls, led_waiting_false_calls;
static unsigned sys_reboot_calls;
static int sys_reboot_last_type;
static struct k_work_delayable worker;
static struct k_work_delayable clock_worker;
static struct k_work_delayable *reboot_work_scheduled;
static int reboot_work_delay;
static unsigned reboot_work_calls;
static bool worker_scheduled;
static int pilot_lock;
static int install_forget_calls, pin_erase_calls;

#define k_mutex_lock(lock, timeout) ((void)(timeout), (void)++*(lock))
#define k_mutex_unlock(lock) ((void)--*(lock))
#define mbedtls_platform_zeroize(p, n) memset((p), 0, (n))
#define sys_reboot(how) do { ++sys_reboot_calls; sys_reboot_last_type = (how); } while (0)

int64_t k_uptime_get(void) { return fake_uptime; }

static void k_work_reschedule(struct k_work_delayable *work, int delay)
{
	if (work == &worker) {
		worker_scheduled = true;
	} else if (work == &clock_worker) {
		/* unused in this test */
	} else {
		reboot_work_scheduled = work;
		reboot_work_delay = delay;
		++reboot_work_calls;
	}
}

void status_led_clear(void) { ++led_clear_calls; current_led = LED_OFF; }
void status_led_reset_done(void) { ++led_reset_done_calls; current_led = LED_RESET_DONE; }
void status_led_waiting(bool on)
{
	if (on) {
		current_led = LED_WAITING;
	} else {
		++led_waiting_false_calls;
		current_led = LED_OFF;
	}
}
void status_led_pressed(void) { current_led = LED_PRESSED; }
void status_led_event(nu54_event_t ev)
{
	if (ev == NU54_EVENT_REFUSED) {
		++led_refused_calls;
		current_led = LED_REFUSED;
	} else if (ev == NU54_EVENT_SIGNED) {
		current_led = LED_SIGNED;
	}
}

static uint32_t last_board_prompt;
void board_io_set_prompt(uint32_t p) { last_board_prompt = p; }

int device_recovery_pin_erase(void) { ++pin_erase_calls; return 0; }
int32_t device_recovery_pin_wait(void) { return 0; }
int device_recovery_pin_mark_returned(void) { return 0; }
static void device_recovery_pin_progress(void (*cb)(unsigned, unsigned)) { (void)cb; }
static void registration_pin_progress(unsigned a, unsigned b) { (void)a; (void)b; }

int device_install_forget(void) { ++install_forget_calls; return 0; }
static nu54_install_policy active_policy;
static bool policy_enabled = true;
static const nu54_install_policy *device_install_policy(void) { return policy_enabled ? &active_policy : NULL; }
static uint64_t device_install_earliest(void) { return UINT64_C(1800000000); }
static uint64_t trusted_now(void) { return UINT64_C(1800000000); }

static struct bt_conn fake_conn;
static struct bt_conn *connection, *ticket_peer, *display_connection;
static unsigned disconnects;
static struct bt_conn *bt_conn_ref(struct bt_conn *c) { ++c->references; return c; }
static void bt_conn_unref(struct bt_conn *c) { --c->references; }
static int bt_conn_disconnect(struct bt_conn *c, uint8_t reason)
{
	assert(c && reason == BT_HCI_ERR_REMOTE_USER_TERM_CONN);
	++disconnects;
	return 0;
}

static struct { uint8_t bytes[8192]; size_t used; } pilot_rx;
#define ring_buf_reset(r) ((r)->used = 0)
#define ring_buf_space_get(r) (sizeof((r)->bytes) - (r)->used)
#define ring_buf_put(r, d, n) (memcpy((r)->bytes + (r)->used, (d), (n)), (r)->used += (n))

static int tls;
static struct provisioned_tls tls_banks[2];
static unsigned tls_bank;
static mbedtls_ssl_config install_tls;
static mbedtls_x509_crt install_station;
#define mbedtls_ssl_init(c) ((void)(c))
#define mbedtls_ssl_free(c) ((void)(c))
#define mbedtls_ssl_config_free(c) ((void)(c))
#define mbedtls_x509_crt_free(c) ((void)(c))
#define mbedtls_ssl_setup(c, cfg) ((void)(c), (void)(cfg), 0)
#define mbedtls_ssl_set_bio(c, ctx, s, r, t) ((void)(c), (void)(ctx), (void)(s), (void)(r), (void)(t))
#define mbedtls_ssl_handshake(c) ((void)(c), 0)
static int push(void *c, const unsigned char *b, size_t n) { (void)c; (void)b; return (int)n; }
static int pull(void *c, unsigned char *b, size_t n) { (void)c; (void)b; (void)n; return MBEDTLS_ERR_SSL_WANT_READ; }
static int mbedtls_ssl_read(int *c, uint8_t *out, size_t size)
{
	(void)c;
	if (!pilot_rx.used) return MBEDTLS_ERR_SSL_WANT_READ;
	size_t n = pilot_rx.used < size ? pilot_rx.used : size;
	memcpy(out, pilot_rx.bytes, n);
	memmove(pilot_rx.bytes, pilot_rx.bytes + n, pilot_rx.used - n);
	pilot_rx.used -= n;
	return (int)n;
}

/* Captured outbound frames from send_frame */
static uint8_t last_sent_frame[1024];
static size_t last_sent_frame_len;
static uint8_t sent_frames[4][1024];
static size_t sent_frame_lens[4];
static unsigned send_frame_calls;
static bool fail_send_frame;
static bool sent_before_reboot_check;

static int send_frame(void *ctx, const uint8_t *frame_bytes, size_t length)
{
	(void)ctx;
	unsigned idx = send_frame_calls++;
	if (sys_reboot_calls == 0) sent_before_reboot_check = true;
	if (fail_send_frame || length > sizeof(last_sent_frame)) return -1;
	memcpy(last_sent_frame, frame_bytes, length);
	last_sent_frame_len = length;
	if (idx < 4u) {
		memcpy(sent_frames[idx], frame_bytes, length);
		sent_frame_lens[idx] = length;
	}
	return 0;
}

/* Pilot globals needed by extracted functions */
enum install_phase { INSTALL_IDLE, INSTALL_HANDSHAKE, INSTALL_SEND_OFFER, INSTALL_RECEIVE_GRANT, INSTALL_ACK };
static enum install_phase install_phase = INSTALL_IDLE;
static uint8_t install_offer[NU54_INSTALL_BOUND_OFFER_SIZE];
static bool initialized, ready, bound, recovering, clock_only, session_window, display_confirmed;
static int64_t session_began, deadline, enrollment_window, recovery_window;
static nu54_v2_profile profile = NU54_V2_MANAGEMENT;
static nu54_v2_link link;
static nu54_v2_journal_entry journal_slots[16];
static nu54_v2_journal journal = {journal_slots, 16, hash, 0};
static nu54_local_approval approval;
static nu54_pilot_review_binding reviewed_quote;
static nu54_owner_enrollment enrollment;
static const nu54_owner_crypto owner_crypto;
static nu54_owner_idle owner_idle;
static device_tls_v2_validity session_validity;
static nu54_spend_action spend_action;
static struct { bool pending; } clock_wait;
static struct { nu54_install_clock_told told; bool pending; } registration_clock;
static uint8_t reset_nonce[32];
static uint8_t active_quote[NU54_V2_SIGNED_SIZE], display_challenge[32], display_signature[64], rental_review_hash[32];
static unsigned receipt_slot, refusal_slot, order_slot;
static uint64_t order_amount, order_expires, order_life;
static uint8_t wire[NU54_V2_FRAME_MAX + 2];
static size_t wire_length;
static uint32_t next_prompt;
static atomic_t pending_prompt;
static nu54_hw_v2_mode_state hw_v2_mode;
static bool hw_v2_telemetry_subscribed;
static bool hw_v2_rebooting;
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

/* Stubs for non-HW-V2 pilot helpers referenced by poll_tls/device_pilot_button/reset_link */
static void reset_display_input(void) { display_connection = NULL; }
static void reset_install_input(void) { ticket_peer = NULL; }
static int pay_link_waiting(void) { return 0; }
static int poll_install(int64_t now) { (void)now; return -1; }
static bool session_live(int64_t now) { return connection != NULL && now > 0; }
static bool clock_wait_over(int64_t now) { (void)now; return false; }
static bool install_window_live(int64_t now) { (void)now; return false; }
static int device_tls_v2_bind(int *t, nu54_v2_link *l, nu54_v2_profile p, const uint8_t *pin,
			      nu54_v2_journal *j, uint64_t now, device_tls_v2_validity *v)
{
	(void)t; (void)l; (void)p; (void)pin; (void)j; (void)now; (void)v;
	return -1;
}
static int bind_session(const nu54_vault *v, const uint8_t *pin, uint64_t now) { (void)v; (void)pin; (void)now; return -1; }
static void journal_new_session(void) { memset(journal_slots, 0, sizeof(journal_slots)); }
static int ble_links_refresh_owner_adv(void) { return 0; }
static bool owner_absent(const nu54_vault *v) { return !v->record.generation || (v->record.flags & NU54_VAULT_RELEASED); }
static bool pin_ok = true;
static int pilot_pin(bool virgin, uint32_t prompt) { (void)virgin; (void)prompt; return pin_ok ? 0 : -1; }
static int clock_take(const nu54_install_clock_told *t, bool b, uint8_t out[NU54_CLOCK_SET_REPLY_SIZE])
{
	(void)t; (void)b; (void)out;
	return 0;
}
static int clock_button(bool a) { (void)a; return -1; }
static bool owner_pin_live(void *ctx, bool local_input, uint32_t prompt)
{
	(void)ctx;
	(void)local_input;
	(void)prompt;
	return true;
}
static int device_recovery_pin_replace(bool (*guard)(void *, bool, uint32_t), void *ctx)
{
	(void)guard;
	(void)ctx;
	return -1;
}
static void spending_erase_and_reboot(void) {}
static int spending_request(nu54_v2_request *r, uint64_t now, const nu54_vault *v)
{
	(void)r; (void)now; (void)v;
	return -1;
}
static int spending_button(uint32_t prompt, bool approved);
static int spending_accounts(nu54_v2_request *request, uint64_t now, const nu54_vault *vault,
			     const nu54_install_policy *policy);
static int order_button(uint32_t p, bool a, bool *d) { (void)p; (void)a; (void)d; return -1; }
static void clear_legacy_bonds(void) {}
static void report_legacy_bonds(uint8_t s[NU54_OWNER_STATUS_SIZE]) { (void)s; }

/* Forward declarations for extracted functions and ops table */
int device_pilot_device_id(uint8_t out[32]);
static void reset_link(void);
static int frame(const uint8_t *data, size_t length);
static int hw_v2_handle_mode_lifecycle(nu54_v2_request *request, const nu54_vault *vault);
static int hw_v2_wipe_read_journal(void *ctx, uint8_t raw[NU54_WIPE_JOURNAL_SIZE]);
static int hw_v2_wipe_write_journal(void *ctx, const uint8_t raw[NU54_WIPE_JOURNAL_SIZE]);
static int hw_v2_wipe_remove_journal(void *ctx);
static int hw_v2_wipe_remove_seed(void *ctx);
static int hw_v2_wipe_remove_accounts(void *ctx);
static int hw_v2_wipe_remove_legacy(void *ctx);
static int hw_v2_wipe_remove_evm_return(void *ctx);
static int hw_v2_wipe_remove_btc_return(void *ctx);
static int hw_v2_wipe_remove_pin(void *ctx);
static bool hw_v2_wipe_verify_absent(void *ctx);
static int hw_v2_save_mode_state(void *ctx, const nu54_hw_v2_mode_state *st);
static void hw_v2_wipe_zeroize_ram(void *ctx);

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

static void hw_v2_reboot_fn(struct k_work *ignored);
static K_WORK_DELAYABLE_DEFINE(hw_v2_reboot_work, hw_v2_reboot_fn);

/* Include the exact production code extracted from device_install.c and device_pilot.c! */
#include "board_hw_v2_install.h"
#include "board_hw_v2_boot_wipe.h"

/* Frame dispatcher for poll_tls -> stream -> frame -> hw_v2_handle_mode_lifecycle */
static int frame(const uint8_t *data, size_t length)
{
	nu54_v2_request req;
	int rc = nu54_v2_link_receive(&link, data, length, trusted_now(), &req);
	if (rc == NU54_V2_MORE) return 0;
	if (rc < 0) return -1;
	if (req.command == NU54_V2_MANAGE && req.payload_length >= 1 && req.payload[0] == NU54_MODE_LIFECYCLE_OP) {
		return hw_v2_handle_mode_lifecycle(&req, device_vault_owner());
	}
	return -1;
}

/* ---- Test fixture helpers ---- */
static void init_keys(void)
{
	p256_install_id = EVP_PKEY_Q_keygen(NULL, NULL, "EC", "prime256v1");
	ed25519_device_key = EVP_PKEY_Q_keygen(NULL, NULL, "ED25519");
	ed25519_operator_key = EVP_PKEY_Q_keygen(NULL, NULL, "ED25519");
	assert(p256_install_id && ed25519_device_key && ed25519_operator_key);
	size_t len = 32;
	assert(EVP_PKEY_get_raw_public_key(ed25519_device_key, ed25519_device_pub, &len) == 1 && len == 32);
	len = 32;
	assert(EVP_PKEY_get_raw_public_key(ed25519_operator_key, ed25519_operator_pub, &len) == 1 && len == 32);
}

static void reset_ram_only(void)
{
	memset(&vault, 0, sizeof(vault));
	memset(&hw_v2_mode, 0, sizeof(hw_v2_mode));
	memset(&hw_v2_pending, 0, sizeof(hw_v2_pending));
	memset(&link, 0, sizeof(link));
	memset(&journal_slots, 0, sizeof(journal_slots));
	journal.trusted_time = 0;
	memset(&pilot_rx, 0, sizeof(pilot_rx));
	memset(last_sent_frame, 0, sizeof(last_sent_frame));
	last_sent_frame_len = 0;
	send_frame_calls = 0;
	fail_send_frame = false;
	sent_before_reboot_check = false;
	psa_initialized = false;
	psa_crypto_init_calls = 0;
	fail_psa_crypto_init = false;
	fail_its_write_vault = false;
	fail_vault_load = false;
	vault_load_calls = 0;
	current_led = LED_OFF;
	led_clear_calls = 0;
	led_reset_done_calls = 0;
	led_refused_calls = 0;
	led_waiting_false_calls = 0;
	sys_reboot_calls = 0;
	sys_reboot_last_type = 0;
	reboot_work_scheduled = NULL;
	reboot_work_delay = 0;
	reboot_work_calls = 0;
	worker_scheduled = false;
	pilot_lock = 0;
	connection = NULL;
	fake_conn.references = 0;
	disconnects = 0;
	initialized = false;
	ready = false;
	bound = false;
	recovering = false;
	hw_v2_rebooting = false;
	enrollment_window = 0;
	recovery_window = 0;
	atomic_set(&pending_prompt, 0);
	last_board_prompt = 0;
	wire_length = 0;
	p256_sign_hash_calls = 0;
	last_sign_key_id = 0;
	last_sign_alg = 0;
	ed25519_sign_calls = 0;
	policy_enabled = true;
	pin_ok = true;
	install_forget_calls = 0;
	pin_erase_calls = 0;
}

static void reset_all(void)
{
	memset(flash, 0, sizeof(flash));
	memset(vol_keys, 0, sizeof(vol_keys));
	reset_ram_only();
}

static void provision_active_owner_and_seed(uint8_t mode, uint64_t rental_gen)
{
	assert(psa_crypto_init() == PSA_SUCCESS);
	assert(device_vault_load() == 0);
	assert(device_spending_init() == 0);
	memset(fixed_entropy, 0x33, 32);
	use_fixed_entropy = true;
	assert(device_spending_enroll() == 0);
	uint8_t owner1[32], owner2[32];
	memset(owner1, 0x41, 32);
	memset(owner2, 0x42, 32);
	assert(nu54_vault_rebind(&vault, 0, owner1) == 0);
	assert(nu54_vault_rebind(&vault, 1, owner2) == 0);
	assert(vault.record.generation == 2);
	assert(device_spending_init() == 0);
	const uint8_t evm_ret[20] = {0x99};
	assert(device_spending_set_return(evm_ret) == 0);

	assert(hw_v2_load_mode_state(&hw_v2_mode) == 0);
	hw_v2_mode.device_mode = mode;
	hw_v2_mode.zeroized_flag = 0;
	hw_v2_mode.rental_gen = rental_gen;
	assert(hw_v2_save_mode_state(NULL, &hw_v2_mode) == 0);
}

static void open_fake_v2_session(const uint8_t peer[32])
{
	uint8_t epoch[NU54_V2_EPOCH_SIZE] = {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16};
	assert(nu54_v2_link_init(&link, NU54_V2_MANAGEMENT, NU54_V2_BOARD, epoch, peer, &journal) == 0);
	fake_conn.references = 1;
	connection = &fake_conn;
	bound = true;
	initialized = true;
	ready = true;
	enrollment_window = fake_uptime + 60000;
	recovery_window = fake_uptime + 60000;
	profile = NU54_V2_MANAGEMENT;
}

static void build_wire_frame(const nu54_v2_request *req, uint8_t out[512], size_t *out_len)
{
	nu54_v2_link phone;
	uint8_t epoch[NU54_V2_EPOCH_SIZE] = {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16};
	uint8_t board_peer[32] = {0xaa};
	nu54_v2_journal_entry pj_slots[4] = {0};
	nu54_v2_journal pj = {pj_slots, 4, hash, 0};
	assert(nu54_v2_link_init(&phone, NU54_V2_MANAGEMENT, NU54_V2_OWNER, epoch, board_peer, &pj) == 0);
	struct {
		uint8_t *buf;
		size_t used;
		size_t cap;
	} sink = {out, 0, 512};
	/* Local frame capture callback via static storage */
	uint8_t saved[1024];
	size_t saved_len = last_sent_frame_len;
	memcpy(saved, last_sent_frame, saved_len);
	unsigned saved_calls = send_frame_calls;
	bool saved_fail = fail_send_frame;
	fail_send_frame = false;
	assert(nu54_v2_link_send(&phone, req, send_frame, NULL) == 0);
	assert(last_sent_frame_len + 2 <= sink.cap);
	out[0] = (uint8_t)(last_sent_frame_len >> 8);
	out[1] = (uint8_t)last_sent_frame_len;
	memcpy(out + 2, last_sent_frame, last_sent_frame_len);
	*out_len = last_sent_frame_len + 2;
	memcpy(last_sent_frame, saved, saved_len);
	last_sent_frame_len = saved_len;
	send_frame_calls = saved_calls;
	fail_send_frame = saved_fail;
}

/* ============================================================================
 * Case 1 (HW-01): Power loss mid-wipe with active owner vault -> boot recovery
 *                 initializes PSA+vault, releases vault, unbricks next init!
 * ============================================================================ */
static void test_mid_wipe_boot_recovery_releases_vault_and_unbricks(void)
{
	reset_all();
	provision_active_owner_and_seed(NU54_DEVICE_MODE_RENTAL, 1);

	/* Write pending 0x5575 wipe journal (simulating power cut mid-0x8d subOp=4). */
	nu54_hw_v2_wipe_journal j = {0};
	j.pending = 1u;
	j.prev_mode = NU54_DEVICE_MODE_RENTAL;
	j.rental_gen = 1;
	memset(j.prev_seed_hash, 0x77, 32);
	memset(j.wipe_nonce, 0x88, 32);
	uint8_t raw_j[NU54_WIPE_JOURNAL_SIZE];
	assert(nu54_hw_v2_wipe_journal_encode(&j, raw_j) == 0);
	assert(psa_its_set((psa_storage_uid_t)NU54_WIPE_JOURNAL_UID, sizeof(raw_j), raw_j, 0) == PSA_SUCCESS);

	/* Cold reboot: RAM cleared, vault.enabled == false, psa_initialized == false. */
	reset_ram_only();
	assert(!vault.enabled);
	assert(!psa_initialized);

	int rc = device_pilot_hw_v2_boot_check();
	assert(rc == 1);
	assert(psa_crypto_init_calls == 1);
	assert(vault_load_calls == 1);
	assert(vault.enabled);
	assert((vault.record.flags & NU54_VAULT_RELEASED) != 0);
	assert((vault.record.flags & NU54_VAULT_REVOKED) != 0);
	assert(vault.record.generation == 3);
	assert(find_item(NU54_WIPE_JOURNAL_UID) == NULL);
	assert(hw_v2_mode.device_mode == NU54_DEVICE_MODE_FACTORY);
	assert(hw_v2_mode.zeroized_flag == 1);
	assert(device_spending_secrets_absent());

	/* Subsequent pay_link_init() -> device_setup_load() -> device_spending_init() is idempotent & NOT bricked! */
	assert(psa_crypto_init() == PSA_SUCCESS);
	assert(device_vault_load() == 0);
	assert(vault.enabled && owner_absent(&vault));
	assert(device_spending_init() == 0);

	/* Fresh re-enrollment succeeds cleanly after recovery. */
	use_fixed_entropy = true;
	memset(fixed_entropy, 0x55, 32);
	assert(device_spending_enroll() == 0);
}

/* ============================================================================
 * Case 2 (HW-01): Fresh boot hw_uid derives from vault identity (device_pilot_device_id)
 *                 and NOT from Ed25519 public key fallback.
 * ============================================================================ */
static void test_hw_uid_consistent_with_device_pilot_device_id(void)
{
	reset_all();
	/* Cold boot on fresh board (0x5574 absent). */
	assert(device_pilot_hw_v2_boot_check() == 0);
	assert(psa_crypto_init_calls == 1);
	assert(vault_load_calls == 1);
	assert(vault.enabled);

	uint8_t expected[32];
	assert(device_pilot_device_id(expected) == 0);
	assert(memcmp(hw_v2_mode.hw_uid, expected, 16) == 0);
	assert(memcmp(hw_v2_mode.hw_uid, ed25519_device_pub, 16) != 0);
}

/* ============================================================================
 * Case 3 (HW-01): Fail-closed when vault release fails, vault is unloaded,
 *                 or PSA/vault init fails during boot check.
 * ============================================================================ */
static void test_fail_closed_when_vault_release_fails_or_unloaded(void)
{
	/* 3a: Vault ITS write failure during mid-wipe boot recovery -> returns < 0, keeps 0x5575! */
	reset_all();
	provision_active_owner_and_seed(NU54_DEVICE_MODE_RENTAL, 1);
	nu54_hw_v2_wipe_journal j = {0};
	j.pending = 1u;
	j.prev_mode = NU54_DEVICE_MODE_RENTAL;
	j.rental_gen = 1;
	memset(j.prev_seed_hash, 0x12, 32);
	memset(j.wipe_nonce, 0x34, 32);
	uint8_t raw_j[NU54_WIPE_JOURNAL_SIZE];
	assert(nu54_hw_v2_wipe_journal_encode(&j, raw_j) == 0);
	assert(psa_its_set((psa_storage_uid_t)NU54_WIPE_JOURNAL_UID, sizeof(raw_j), raw_j, 0) == PSA_SUCCESS);

	reset_ram_only();
	fail_its_write_vault = true;
	assert(device_pilot_hw_v2_boot_check() < 0);
	assert(led_refused_calls >= 1);
	assert(find_item(NU54_WIPE_JOURNAL_UID) != NULL); /* Journal kept so next boot retries! */

	/* 3b: Direct hw_v2_wipe_remove_seed() with !vault.enabled MUST fail closed (-1). */
	reset_ram_only();
	assert(!vault.enabled);
	assert(hw_v2_wipe_remove_seed(NULL) == -1);

	/* 3c: psa_crypto_init() failure -> fail closed. */
	reset_ram_only();
	fail_psa_crypto_init = true;
	assert(device_pilot_hw_v2_boot_check() == -1);
	assert(led_refused_calls == 1);

	/* 3d: device_vault_load() failure -> fail closed. */
	reset_ram_only();
	fail_vault_load = true;
	assert(device_pilot_hw_v2_boot_check() == -1);
	assert(led_refused_calls == 1);
}

/* ============================================================================
 * Case 4 (HW-01): Already-factory (gen=0) and already-released vault tolerance.
 * ============================================================================ */
static void test_already_factory_and_already_released_vault_tolerance(void)
{
	/* 4a: Unowned vault (generation == 0) with pending 0x5575 -> completes cleanly. */
	reset_all();
	nu54_hw_v2_wipe_journal j = {0};
	j.pending = 1u;
	j.prev_mode = NU54_DEVICE_MODE_RENTAL;
	j.rental_gen = 0;
	memset(j.wipe_nonce, 0xaa, 32);
	uint8_t raw_j[NU54_WIPE_JOURNAL_SIZE];
	assert(nu54_hw_v2_wipe_journal_encode(&j, raw_j) == 0);
	assert(psa_its_set((psa_storage_uid_t)NU54_WIPE_JOURNAL_UID, sizeof(raw_j), raw_j, 0) == PSA_SUCCESS);

	assert(device_pilot_hw_v2_boot_check() == 1);
	assert(vault.enabled && vault.record.generation == 0);
	assert(find_item(NU54_WIPE_JOURNAL_UID) == NULL);
	assert(device_spending_init() == 0);

	/* 4b: Already-released vault (gen=3, NU54_VAULT_RELEASED set) with pending 0x5575 -> idempotent! */
	reset_all();
	provision_active_owner_and_seed(NU54_DEVICE_MODE_RENTAL, 1);
	assert(nu54_vault_release(&vault) == 0);
	assert(vault.record.generation == 3 && (vault.record.flags & NU54_VAULT_RELEASED));
	assert(psa_its_set((psa_storage_uid_t)NU54_WIPE_JOURNAL_UID, sizeof(raw_j), raw_j, 0) == PSA_SUCCESS);

	reset_ram_only();
	assert(device_pilot_hw_v2_boot_check() == 1);
	assert(vault.record.generation == 3); /* No spurious double increment */
	assert(find_item(NU54_WIPE_JOURNAL_UID) == NULL);
	assert(device_spending_init() == 0);
}

/* ============================================================================
 * Case 5 (HW-01): Post-wipe 0x8d subOp=4 BLE drain, session teardown, LED
 *                 preservation, write rejection, and delayed 4000 ms reboot.
 * ============================================================================ */
static void test_post_wipe_reboot_scheduling_and_led_preservation(void)
{
	/* 5a: Operator-signed 98B 0x8d subOp=4 through poll_tls() */
	reset_all();
	provision_active_owner_and_seed(NU54_DEVICE_MODE_RENTAL, 1);
	uint8_t peer[32];
	memset(peer, 0x42, 32);
	open_fake_v2_session(peer);

	uint8_t nonce[32], wipe_in[NU54_MODE_RENTAL_WIPE_INPUT_SIZE], wipe_digest[32], op_sig[64];
	memset(nonce, 0xbc, 32);
	assert(nu54_hw_v2_mode_rental_wipe_input(hw_v2_mode.hw_uid, hw_v2_mode.rental_gen, nonce, wipe_in) == 0);
	assert(hash(wipe_in, sizeof(wipe_in), wipe_digest) == 0);
	assert(ed25519_sign_key(ed25519_operator_key, wipe_digest, sizeof(wipe_digest), op_sig) == 0);

	uint8_t payload[2 + NU54_MODE_ZEROIZE_PAYLOAD_SIZE];
	payload[0] = NU54_MODE_LIFECYCLE_OP;
	payload[1] = NU54_MODE_SUBOP_ZEROIZE_FACTORY;
	memcpy(payload + 2, nonce, 32);
	memcpy(payload + 34, op_sig, 64);

	nu54_v2_request req = {
		.command = NU54_V2_MANAGE,
		.expires = trusted_now() + 60,
		.payload = payload,
		.payload_length = sizeof(payload),
	};
	memset(req.id, 0x71, sizeof(req.id));
	uint8_t encoded[512];
	size_t encoded_len = 0;
	build_wire_frame(&req, encoded, &encoded_len);
	ring_buf_put(&pilot_rx, encoded, encoded_len);
	/* Append trailing bytes to verify stream() stops cleanly on hw_v2_rebooting without setting refused! */
	const uint8_t trailing[8] = {0xff, 0xff, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06};
	ring_buf_put(&pilot_rx, trailing, sizeof(trailing));

	poll_tls(NULL);

	assert(pilot_lock == 0);
	assert(send_frame_calls == 1);
	assert(sent_before_reboot_check);
	assert(last_sent_frame_len >= NU54_MODE_ATTEST_SIZE);
	/* Verify the transmitted 128B attestation decodes to FACTORY + zeroized=1 and verifies under Ed25519. */
	const uint8_t *attest_out = last_sent_frame + (last_sent_frame_len - NU54_MODE_ATTEST_SIZE);
	uint8_t dec_sub = 0, dec_sig[64], preimage[NU54_MODE_ATTEST_PREIMAGE_SIZE];
	nu54_hw_v2_mode_state dec_st = {0};
	assert(nu54_hw_v2_mode_attest_decode(attest_out, &dec_sub, &dec_st, dec_sig) == 0);
	assert(dec_sub == NU54_MODE_SUBOP_ZEROIZE_FACTORY);
	assert(dec_st.device_mode == NU54_DEVICE_MODE_FACTORY && dec_st.zeroized_flag == 1 && dec_st.rental_gen == 1);
	assert(nu54_hw_v2_mode_attest_preimage_v2(attest_out, nonce, preimage) == 0);
	assert(ed25519_verify_pub(ed25519_device_pub, preimage, sizeof(preimage), dec_sig) == 0);
	assert(hw_v2_rebooting);
	assert(!ready && !initialized);
	assert(enrollment_window == 0 && recovery_window == 0);
	assert(connection == NULL && !bound);
	assert(disconnects == 0); /* Keep BLE PHY up so 128B ATT notify drains cleanly! */
	assert(current_led == LED_RESET_DONE);
	assert(led_reset_done_calls == 1);
	assert(led_waiting_false_calls == 0);
	assert(sys_reboot_calls == 0); /* Must NOT reboot synchronously before BLE drain! */
	assert(reboot_work_calls == 1 && reboot_work_scheduled != NULL && reboot_work_delay == 4000);

	/* Subsequent BLE GATT writes during 4s drain window must be rejected! */
	const uint8_t probe[4] = {NU54_V2_MANAGEMENT, 1, 2, 3};
	assert(receive_bytes(&fake_conn, NULL, probe, sizeof(probe), 0, 0) ==
	       BT_GATT_ERR(BT_ATT_ERR_WRITE_NOT_PERMITTED));
	assert(connection == NULL);

	/* Firing the 4000 ms delayed work cold-reboots the DK. */
	reboot_work_scheduled->handler(NULL);
	assert(sys_reboot_calls == 1 && sys_reboot_last_type == SYS_REBOOT_COLD);

	/* 5b: Owner SW1+PIN 34B 0x8d subOp=4 via device_pilot_button() */
	reset_all();
	provision_active_owner_and_seed(NU54_DEVICE_MODE_PERSONAL, 0);
	open_fake_v2_session(peer);

	uint32_t prompt = NU54_PILOT_PROMPT_MASK | 1u;
	uint8_t owner_nonce[32];
	memset(owner_nonce, 0xde, 32);
	uint8_t owner_payload[2 + 32];
	owner_payload[0] = NU54_MODE_LIFECYCLE_OP;
	owner_payload[1] = NU54_MODE_SUBOP_ZEROIZE_FACTORY;
	memcpy(owner_payload + 2, owner_nonce, 32);

	nu54_v2_request oreq = {
		.command = NU54_V2_MANAGE,
		.expires = trusted_now() + 60,
		.payload = owner_payload,
		.payload_length = sizeof(owner_payload),
	};
	memset(oreq.id, 0x72, sizeof(oreq.id));
	build_wire_frame(&oreq, encoded, &encoded_len);
	ring_buf_put(&pilot_rx, encoded, encoded_len);

	/* Stage pending prompt via poll_tls -> hw_v2_handle_mode_lifecycle */
	poll_tls(NULL);
	assert(hw_v2_pending.pending);
	assert((uint32_t)atomic_get(&pending_prompt) == prompt);
	assert(current_led == LED_WAITING);
	assert(!hw_v2_rebooting);

	/* Owner confirms SW1 + PIN via device_pilot_button() */
	device_pilot_button(prompt, true);

	assert(pilot_lock == 0);
	assert(send_frame_calls == 1);
	assert(sent_before_reboot_check);
	assert(hw_v2_rebooting);
	assert(!ready && !initialized);
	assert(connection == NULL);
	assert(current_led == LED_RESET_DONE); /* NOT overwritten by answered: status_led_waiting(false)! */
	assert(led_reset_done_calls == 1);
	assert(sys_reboot_calls == 0);
	assert(reboot_work_calls == 1 && reboot_work_scheduled != NULL && reboot_work_delay == 4000);
	reboot_work_scheduled->handler(NULL);
	assert(sys_reboot_calls == 1 && sys_reboot_last_type == SYS_REBOOT_COLD);

	/* 5c: Send failure after zeroize still schedules delayed reboot & shows REFUSED LED. */
	reset_all();
	provision_active_owner_and_seed(NU54_DEVICE_MODE_RENTAL, 1);
	open_fake_v2_session(peer);
	fail_send_frame = true;

	assert(nu54_hw_v2_mode_rental_wipe_input(hw_v2_mode.hw_uid, hw_v2_mode.rental_gen, nonce, wipe_in) == 0);
	assert(hash(wipe_in, sizeof(wipe_in), wipe_digest) == 0);
	assert(ed25519_sign_key(ed25519_operator_key, wipe_digest, sizeof(wipe_digest), op_sig) == 0);
	memcpy(payload + 34, op_sig, 64);
	memset(req.id, 0x73, sizeof(req.id));
	build_wire_frame(&req, encoded, &encoded_len);
	ring_buf_put(&pilot_rx, encoded, encoded_len);

	poll_tls(NULL);
	assert(hw_v2_rebooting);
	assert(current_led == LED_REFUSED);
	assert(reboot_work_calls == 1 && reboot_work_delay == 4000);
	assert(sys_reboot_calls == 0);
	reboot_work_scheduled->handler(NULL);
	assert(sys_reboot_calls == 1 && sys_reboot_last_type == SYS_REBOOT_COLD);
}

/* ============================================================================
 * Case 6 (HW-02): device_install_account_statement() signs BOTH 0x85 (203B) and
 *                 0x79 (149B) using P-256 INSTALL_ID (0x54b0), NOT Ed25519 0x54b3,
 *                 while 0x8d mode attestation stays on Ed25519 0x54b3.
 * ============================================================================ */
static void test_hw_02_account_statement_uses_p256_not_ed25519(void)
{
	reset_all();
	uint8_t stmt_85[NU54_SPEND_STATEMENT_SIZE];
	uint8_t stmt_79[NU54_ACCOUNT_STATEMENT_SIZE];
	uint8_t sig[64];
	for (size_t i = 0; i < sizeof(stmt_85); ++i) stmt_85[i] = (uint8_t)(i * 7 + 3);
	for (size_t i = 0; i < sizeof(stmt_79); ++i) stmt_79[i] = (uint8_t)(i * 11 + 5);

	/* 0x85 (203B): MUST sign sha256(stmt_85) with P-256 INSTALL_ID (0x54b0), ZERO Ed25519 calls! */
	assert(device_install_account_statement(stmt_85, sizeof(stmt_85), sig) == 0);
	assert(ed25519_sign_calls == 0);
	assert(p256_sign_hash_calls == 1);
	assert(last_sign_key_id == 0x54b0u);
	assert(last_sign_alg == PSA_ALG_ECDSA(PSA_ALG_SHA_256));
	assert(p256_verify_msg(p256_install_id, stmt_85, sizeof(stmt_85), sig) == 0);

	/* 0x79 (149B): MUST ALSO sign sha256(stmt_79) with P-256 INSTALL_ID (0x54b0)! */
	assert(device_install_account_statement(stmt_79, sizeof(stmt_79), sig) == 0);
	assert(ed25519_sign_calls == 0);
	assert(p256_sign_hash_calls == 2);
	assert(last_sign_key_id == 0x54b0u);
	assert(p256_verify_msg(p256_install_id, stmt_79, sizeof(stmt_79), sig) == 0);

	/* Negative cases: wrong sizes and missing policy fail closed without signing. */
	assert(device_install_account_statement(stmt_85, NU54_SPEND_STATEMENT_SIZE - 1, sig) == -1);
	assert(device_install_account_statement(stmt_85, NU54_SPEND_STATEMENT_SIZE + 1, sig) == -1);
	policy_enabled = false;
	assert(device_install_account_statement(stmt_85, sizeof(stmt_85), sig) == -1);
	assert(device_install_account_statement(stmt_79, sizeof(stmt_79), sig) == -1);
	policy_enabled = true;
	assert(p256_sign_hash_calls == 2 && ed25519_sign_calls == 0);

	/* 0x8d GET_ATTESTATION MUST stay on Ed25519 (0x54b3)! */
	assert(device_pilot_hw_v2_boot_check() == 0);
	uint8_t nonce[32], attest[NU54_MODE_ATTEST_SIZE];
	memset(nonce, 0xab, 32);
	assert(nu54_hw_v2_mode_attest_encode(NU54_MODE_SUBOP_GET_ATTESTATION, &hw_v2_mode, nonce,
					     hw_v2_sign_ed25519, NULL, attest) == 0);
	assert(ed25519_sign_calls == 1);
	assert(p256_sign_hash_calls == 2);
	uint8_t preimage[NU54_MODE_ATTEST_PREIMAGE_SIZE];
	assert(nu54_hw_v2_mode_attest_preimage_v2(attest, nonce, preimage) == 0);
	assert(ed25519_verify_pub(ed25519_device_pub, preimage, sizeof(preimage),
				  attest + NU54_MODE_ATTEST_BODY_SIZE) == 0);
}

/* ============================================================================
 * Case 7 (H-01): Extracted device_pilot.c spending_button() 0x87 handler signs
 *                ReceiveWithAuthorization for StableNet WonReturnVault (taking
 *                precedence when vault == registered EOA) and
 *                TransferWithAuthorization for non-vault registered EOA.
 * ============================================================================ */
static void test_h01_device_pilot_0x87_receive_vs_transfer(void)
{
	uint8_t reg_ret[20] = {0};
	const uint8_t token[20] = {
		0x6c, 0xc9, 0xa4, 0x06, 0x94, 0xb6, 0x2d, 0x37, 0x70, 0x8c,
		0x49, 0x8f, 0x4f, 0x76, 0x7f, 0x13, 0x80, 0x77, 0x65, 0xea,
	};
	uint8_t peer[32];
	memset(peer, 0x42, 32);

	/* 7a: StableNet 0x87 targeting WonReturnVault -> ReceiveWithAuthorization */
	reset_all();
	fake_return_vault_set = true;
	provision_active_owner_and_seed(NU54_DEVICE_MODE_RENTAL, 1);
	assert(device_spending_return_address(reg_ret));
	assert(memcmp(reg_ret, fake_return_vault, 20) != 0);
	open_fake_v2_session(peer);

	uint8_t pub[33], from[20];
	assert(device_spending_hd_derive_account(NU54_SPEND_CHAIN_STABLENET, 0, pub, from) == 0);

	uint32_t prompt = NU54_PILOT_PROMPT_MASK | 7u;
	uint8_t req_id[NU54_V2_ID_SIZE];
	memset(req_id, 0x51, sizeof(req_id));
	link.pending_expiry = trusted_now() + 60;
	memcpy(link.pending_id, req_id, sizeof(req_id));
	atomic_set(&pending_prompt, (atomic_val_t)prompt);

	uint8_t amount[32] = {0};
	amount[31] = 250u;
	uint8_t nonce_v[32];
	memset(nonce_v, 0x31, sizeof(nonce_v));
	uint8_t wire_v[NU54_RETURN_V2_REQ_MAX];
	wire_v[0] = NU54_SPEND_RETURN_V2_OP;
	wire_v[1] = NU54_SPEND_CHAIN_STABLENET;
	sys_put_be32(0u, wire_v + 2);
	sys_put_be64(UINT64_C(8283), wire_v + 6);
	memcpy(wire_v + 14, token, 20);
	memcpy(wire_v + 34, fake_return_vault, 20);
	memcpy(wire_v + 54, amount, 32);
	sys_put_be64(trusted_now() - 10u, wire_v + 86);
	sys_put_be64(trusted_now() + 300u, wire_v + 94);
	memcpy(wire_v + 102, nonce_v, 32);
	wire_v[134] = 11u;
	wire_v[135] = 1u;
	memcpy(wire_v + 136, "TestKRW3009", 11);
	wire_v[147] = '1';

	nu54_v2_request v2req = {
		.command = NU54_V2_MANAGE,
		.expires = link.pending_expiry,
		.payload = wire_v,
		.payload_length = 148u,
	};
	memcpy(v2req.id, req_id, sizeof(req_id));
	assert(nu54_spend_stage(&spend_action, &link, &v2req, trusted_now(), device_install_earliest(),
				vault.record.generation, prompt) == 0);
	assert(spending_button(prompt, true) == 0);
	assert(send_frame_calls == 1 && last_sent_frame_len >= NU54_RETURN_V2_REPLY_SIZE);
	const uint8_t *rep_v = last_sent_frame + (last_sent_frame_len - NU54_RETURN_V2_REPLY_SIZE);
	assert(rep_v[0] == NU54_SPEND_RETURN_V2_OP && rep_v[1] == 0u);

	nu54_hw_v2_return_v2_req decoded_v;
	assert(nu54_hw_v2_return_v2_decode(wire_v, 148u, &decoded_v) == 0);
	uint8_t pre_recv[NU54_LOCAL_PREIMAGE_SIZE], pre_xfr[NU54_LOCAL_PREIMAGE_SIZE];
	uint8_t dig_recv[32], dig_xfr[32], rec_ok[20], rec_bad[20];
	assert(nu54_hw_v2_return_v2_preimage_for(&decoded_v, from, true, pre_recv) == 0);
	assert(nu54_hw_v2_return_v2_preimage_for(&decoded_v, from, false, pre_xfr) == 0);
	nu54_keccak256(pre_recv, sizeof(pre_recv), dig_recv);
	nu54_keccak256(pre_xfr, sizeof(pre_xfr), dig_xfr);
	assert(nu54_sig_recover(dig_recv, rep_v + 2, 65, rec_ok) == NU54_SIG_OK && memcmp(rec_ok, from, 20) == 0);
	assert(nu54_sig_recover(dig_xfr, rep_v + 2, 65, rec_bad) != NU54_SIG_OK || memcmp(rec_bad, from, 20) != 0);

	/* 7b: StableNet 0x87 targeting non-vault registered EOA -> TransferWithAuthorization */
	send_frame_calls = 0;
	last_sent_frame_len = 0;
	prompt = NU54_PILOT_PROMPT_MASK | 8u;
	memset(req_id, 0x52, sizeof(req_id));
	link.pending_expiry = trusted_now() + 60;
	memcpy(link.pending_id, req_id, sizeof(req_id));
	atomic_set(&pending_prompt, (atomic_val_t)prompt);
	memcpy(wire_v + 34, reg_ret, 20);
	memset(wire_v + 102, 0x32, 32);
	memcpy(v2req.id, req_id, sizeof(req_id));
	assert(nu54_spend_stage(&spend_action, &link, &v2req, trusted_now(), device_install_earliest(),
				vault.record.generation, prompt) == 0);
	assert(spending_button(prompt, true) == 0);
	assert(send_frame_calls == 1 && last_sent_frame_len >= NU54_RETURN_V2_REPLY_SIZE);
	const uint8_t *rep_e = last_sent_frame + (last_sent_frame_len - NU54_RETURN_V2_REPLY_SIZE);
	assert(rep_e[0] == NU54_SPEND_RETURN_V2_OP && rep_e[1] == 0u);
	assert(nu54_hw_v2_return_v2_decode(wire_v, 148u, &decoded_v) == 0);
	assert(nu54_hw_v2_return_v2_preimage_for(&decoded_v, from, false, pre_xfr) == 0);
	assert(nu54_hw_v2_return_v2_preimage_for(&decoded_v, from, true, pre_recv) == 0);
	nu54_keccak256(pre_xfr, sizeof(pre_xfr), dig_xfr);
	nu54_keccak256(pre_recv, sizeof(pre_recv), dig_recv);
	assert(nu54_sig_recover(dig_xfr, rep_e + 2, 65, rec_ok) == NU54_SIG_OK && memcmp(rec_ok, from, 20) == 0);
	assert(nu54_sig_recover(dig_recv, rep_e + 2, 65, rec_bad) != NU54_SIG_OK || memcmp(rec_bad, from, 20) != 0);

	/* 7c: Precedence edge case when authorized_return_vault == registered_evm_return on StableNet -> ReceiveWithAuthorization */
	uint8_t saved_vault[20];
	memcpy(saved_vault, fake_return_vault, 20);
	memcpy(fake_return_vault, reg_ret, 20);
	send_frame_calls = 0;
	last_sent_frame_len = 0;
	prompt = NU54_PILOT_PROMPT_MASK | 9u;
	memset(req_id, 0x53, sizeof(req_id));
	link.pending_expiry = trusted_now() + 60;
	memcpy(link.pending_id, req_id, sizeof(req_id));
	atomic_set(&pending_prompt, (atomic_val_t)prompt);
	memset(wire_v + 102, 0x33, 32);
	memcpy(v2req.id, req_id, sizeof(req_id));
	assert(nu54_spend_stage(&spend_action, &link, &v2req, trusted_now(), device_install_earliest(),
				vault.record.generation, prompt) == 0);
	assert(spending_button(prompt, true) == 0);
	memcpy(fake_return_vault, saved_vault, 20);
	assert(send_frame_calls == 1 && last_sent_frame_len >= NU54_RETURN_V2_REPLY_SIZE);
	const uint8_t *rep_p = last_sent_frame + (last_sent_frame_len - NU54_RETURN_V2_REPLY_SIZE);
	assert(rep_p[0] == NU54_SPEND_RETURN_V2_OP && rep_p[1] == 0u);
	assert(nu54_hw_v2_return_v2_decode(wire_v, 148u, &decoded_v) == 0);
	assert(nu54_hw_v2_return_v2_preimage_for(&decoded_v, from, true, pre_recv) == 0);
	assert(nu54_hw_v2_return_v2_preimage_for(&decoded_v, from, false, pre_xfr) == 0);
	nu54_keccak256(pre_recv, sizeof(pre_recv), dig_recv);
	nu54_keccak256(pre_xfr, sizeof(pre_xfr), dig_xfr);
	assert(nu54_sig_recover(dig_recv, rep_p + 2, 65, rec_ok) == NU54_SIG_OK && memcmp(rec_ok, from, 20) == 0);
	assert(nu54_sig_recover(dig_xfr, rep_p + 2, 65, rec_bad) != NU54_SIG_OK || memcmp(rec_bad, from, 20) != 0);
}

/* ============================================================================
 * Case 8 (M-02): Positive & negative 0x85 (NU54_SPEND_ACCOUNT_PROOF_OP) wire
 *                execution through extracted spending_accounts() + P-256
 *                device_install_account_statement() + secp256k1 recovery.
 * ============================================================================ */
static void test_m02_0x85_account_proof_wire_and_p256_verification(void)
{
	uint8_t peer[32];
	memset(peer, 0x42, 32);

	reset_all();
	provision_active_owner_and_seed(NU54_DEVICE_MODE_PERSONAL, 0);
	uint8_t entry_tmp[NU54_SPEND_ENTRY_SIZE];
	assert(device_spending_hd_add(NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, 0, entry_tmp) == 0);
	assert(device_spending_hd_add(NU54_SPEND_CHAIN_BITCOIN_TESTNET, 0, entry_tmp) == 0);
	open_fake_v2_session(peer);

	memset(&active_policy, 0, sizeof(active_policy));
	active_policy.allowlist.commercial_testnet = true;
	active_policy.payer_role = NU54_V2_OWNER_ROLE;
	active_policy.not_after = trusted_now() + 600;

	/* Phone-side link to decode and authenticate the board's 0x85 wire replies. */
	nu54_v2_link phone;
	uint8_t epoch[NU54_V2_EPOCH_SIZE] = {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16};
	uint8_t board_peer[32] = {0xaa};
	nu54_v2_journal_entry pj_slots[8] = {0};
	nu54_v2_journal pj = {pj_slots, 8, hash, 0};
	assert(nu54_v2_link_init(&phone, NU54_V2_MANAGEMENT, NU54_V2_OWNER, epoch, board_peer, &pj) == 0);

	/* Positive 0x85 proofs across ALL 3 chains (StableNet, Ethereum Sepolia, Bitcoin Testnet). */
	static const uint8_t chains[3] = {
		NU54_SPEND_CHAIN_STABLENET,
		NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA,
		NU54_SPEND_CHAIN_BITCOIN_TESTNET,
	};
	for (size_t i = 0; i < 3; ++i) {
		uint8_t req_buf[NU54_SPEND_PROOF_REQUEST_SIZE];
		uint8_t challenge[32];
		memset(challenge, (int)(0x60 + i), sizeof(challenge));
		req_buf[0] = NU54_SPEND_ACCOUNT_PROOF_OP;
		req_buf[1] = chains[i];
		sys_put_be32(0u, req_buf + 2);
		memcpy(req_buf + 6, challenge, 32);

		nu54_v2_request req = {
			.command = NU54_V2_MANAGE,
			.expires = trusted_now() + 30u,
			.payload = req_buf,
			.payload_length = sizeof(req_buf),
		};
		memset(req.id, (int)(0x85 + i), sizeof(req.id));
		send_frame_calls = 0;
		assert(nu54_v2_link_send(&phone, &req, send_frame, NULL) == 0);
		assert(send_frame_calls == 1);
		nu54_v2_request board_req;
		assert(nu54_v2_link_receive(&link, last_sent_frame, last_sent_frame_len, trusted_now(), &board_req) ==
		       NU54_V2_NEW);

		send_frame_calls = 0;
		last_sent_frame_len = 0;
		unsigned p256_before = p256_sign_hash_calls;
		assert(spending_accounts(&board_req, trusted_now(), device_vault_owner(), &active_policy) == 0);
		assert(send_frame_calls >= 1 && send_frame_calls <= 4);
		assert(p256_sign_hash_calls == p256_before + 1);
		assert(ed25519_sign_calls == 0);
		assert(last_sign_key_id == 0x54b0u);

		nu54_v2_request reply;
		nu54_v2_result rr = NU54_V2_MORE;
		for (unsigned f = 0; f < send_frame_calls; ++f) {
			rr = nu54_v2_link_receive(&phone, sent_frames[f], sent_frame_lens[f], trusted_now(), &reply);
			if (f + 1u < send_frame_calls) assert(rr == NU54_V2_MORE);
		}
		assert(rr == NU54_V2_NEW);
		assert(reply.command == NU54_V2_REPLY);
		assert(reply.payload_length == NU54_SPEND_PROOF_REPLY_SIZE);
		const uint8_t *p = reply.payload;
		assert(p[0] == NU54_SPEND_ACCOUNT_PROOF_OP);
		const uint8_t *entry = p + 1;
		const uint8_t *acct_sig = entry + NU54_SPEND_ENTRY_SIZE;
		const uint8_t *board_sig = acct_sig + 65;
		assert(entry[0] == chains[i] && sys_get_be32(entry + 1) == 0u);

		/* Verify 65B recoverable secp256k1 account signature over nu54_spend_proof_digest. */
		uint8_t digest[32], recovered_pub[33];
		size_t pub_len = 33;
		secp256k1_ecdsa_recoverable_signature rsig;
		secp256k1_pubkey point;
		assert(nu54_spend_proof_digest(nu54_spend_chain_get(chains[i]), entry + 38, challenge, hash, digest) == 0);
		assert(acct_sig[64] == 27u || acct_sig[64] == 28u);
		assert(secp256k1_ecdsa_recoverable_signature_parse_compact(secp256k1_context_static, &rsig, acct_sig,
									   acct_sig[64] - 27));
		assert(secp256k1_ecdsa_recover(secp256k1_context_static, &point, &rsig, digest));
		assert(secp256k1_ec_pubkey_serialize(secp256k1_context_static, recovered_pub, &pub_len, &point,
						     SECP256K1_EC_COMPRESSED));
		assert(memcmp(recovered_pub, entry + 5, 33) == 0);

		/* Verify 64B P-256 board identity signature over 203B nu54_spend_proof_statement. */
		uint8_t stmt[NU54_SPEND_STATEMENT_SIZE];
		assert(nu54_spend_proof_statement(chains[i], 0u, challenge, entry + 5, entry + 38, acct_sig, stmt) == 0);
		assert(p256_verify_msg(p256_install_id, stmt, sizeof(stmt), board_sig) == 0);
	}

	/* Negative 0x85 wire rejections: bad length, invalid chain, unadded index, zero challenge, expiry, policy. */
	uint8_t bad_req[NU54_SPEND_PROOF_REQUEST_SIZE + 1];
	memset(bad_req, 0x55, sizeof(bad_req));
	bad_req[0] = NU54_SPEND_ACCOUNT_PROOF_OP;
	bad_req[1] = NU54_SPEND_CHAIN_STABLENET;
	sys_put_be32(0u, bad_req + 2);
	nu54_v2_request neg = {
		.command = NU54_V2_MANAGE,
		.expires = trusted_now() + 30u,
		.payload = bad_req,
		.payload_length = NU54_SPEND_PROOF_REQUEST_SIZE - 1u,
	};
	send_frame_calls = 0;
	assert(spending_accounts(&neg, trusted_now(), device_vault_owner(), &active_policy) == -1);
	neg.payload_length = NU54_SPEND_PROOF_REQUEST_SIZE + 1u;
	assert(spending_accounts(&neg, trusted_now(), device_vault_owner(), &active_policy) == -1);
	neg.payload_length = NU54_SPEND_PROOF_REQUEST_SIZE;
	bad_req[1] = 0u; /* invalid chain 0 */
	assert(spending_accounts(&neg, trusted_now(), device_vault_owner(), &active_policy) == -1);
	bad_req[1] = 4u; /* unknown chain 4 */
	assert(spending_accounts(&neg, trusted_now(), device_vault_owner(), &active_policy) == -1);
	bad_req[1] = NU54_SPEND_CHAIN_BITCOIN_TESTNET;
	sys_put_be32(1u, bad_req + 2); /* unadded BTC index 1 */
	assert(spending_accounts(&neg, trusted_now(), device_vault_owner(), &active_policy) == -1);
	sys_put_be32(0u, bad_req + 2);
	memset(bad_req + 6, 0, 32); /* all-zero challenge */
	assert(spending_accounts(&neg, trusted_now(), device_vault_owner(), &active_policy) == -1);
	memset(bad_req + 6, 0x77, 32);
	neg.expires = trusted_now() + NU54_PILOT_BRIEF_SECONDS + 1u; /* exceeds brief window */
	assert(spending_accounts(&neg, trusted_now(), device_vault_owner(), &active_policy) == -1);
	neg.expires = trusted_now(); /* expired */
	assert(spending_accounts(&neg, trusted_now(), device_vault_owner(), &active_policy) == -1);
	neg.expires = trusted_now() + 30u;
	active_policy.allowlist.commercial_testnet = false;
	assert(spending_accounts(&neg, trusted_now(), device_vault_owner(), &active_policy) == -1);
	active_policy.allowlist.commercial_testnet = true;
	assert(send_frame_calls == 0);
}

int main(void)
{
	init_keys();
	test_mid_wipe_boot_recovery_releases_vault_and_unbricks();
	test_hw_uid_consistent_with_device_pilot_device_id();
	test_fail_closed_when_vault_release_fails_or_unloaded();
	test_already_factory_and_already_released_vault_tolerance();
	test_post_wipe_reboot_scheduling_and_led_preservation();
	test_hw_02_account_statement_uses_p256_not_ed25519();
	test_h01_device_pilot_0x87_receive_vs_transfer();
	test_m02_0x85_account_proof_wire_and_p256_verification();

	EVP_PKEY_free(p256_install_id);
	EVP_PKEY_free(ed25519_device_key);
	EVP_PKEY_free(ed25519_operator_key);
	printf("test_hw_v2_boot_wipe: all 8 HW-01/HW-02/H-01/M-02 test suites passed\n");
	return 0;
}
