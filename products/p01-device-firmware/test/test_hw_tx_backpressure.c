/* Host regression & TDD tests for Phase 1 HW-04 (BLE TX backpressure & bounded retries):
 *   - device_pilot.c push(): null connection/data guard, mtu <= 3 underflow guard, ATT MTU - 3 clamp,
 *                            -ENOMEM -> WANT_WRITE mapping, fatal error -> INTERNAL_ERROR.
 *   - device_pilot.c send_frame(): frame/length bounds guard, partial-write offset progress loop,
 *                                  stall counter reset on progress, bounded WANT_WRITE/WANT_READ retries (40).
 *   - ble_links.c ble_links_send_epoch(): mtu <= 5 (chunk == 0) guard, bounded -ENOMEM retry loop (40)
 *                                         with clean bt_conn_unref and no tx_sequence advance on failure.
 */
#include "nu54_frame.h"
#include "nu54_transport_v2.h"

#include <assert.h>
#include <errno.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

/* ---- Minimal Zephyr / BLE / mbedTLS / PSA stand-ins for extracted TX functions ---- */
#define MBEDTLS_ERR_SSL_WANT_READ (-0x6900)
#define MBEDTLS_ERR_SSL_WANT_WRITE (-0x6880)
#define MBEDTLS_ERR_SSL_INTERNAL_ERROR (-0x6C00)
#define BT_GATT_CCC_NOTIFY 1u
#define PSA_ALG_SHA_256 1u
#define PSA_SUCCESS 0
#define FRAGMENT_MAX 244u
#define K_MSEC(ms) (ms)
#define LOG_WRN(...) ((void)0)

struct bt_conn {
	int refs;
};
struct bt_gatt_attr {
	int unused;
};
struct bt_gatt_service_static {
	struct bt_gatt_attr attrs[8];
};

static struct bt_gatt_service_static pilot_service;
static struct bt_gatt_service_static pay_svc;

typedef int k_spinlock_key_t;
static int links_lock;
static k_spinlock_key_t k_spin_lock(int *lock)
{
	(void)lock;
	return 0;
}
static void k_spin_unlock(int *lock, k_spinlock_key_t key)
{
	(void)lock;
	(void)key;
}

static struct bt_conn *connection;
static int tls;

static struct {
	struct bt_conn *conn;
	uint64_t epoch;
	uint8_t tx_sequence;
} links[2];

static bool ble_link_epoch_matches(uint64_t a, uint64_t b)
{
	return a != 0 && a == b;
}

/* ---- Instrumented fake controller / TLS / timer hooks ---- */
static uint16_t fake_mtu = 247u;
static bool fake_subscribed = true;
static unsigned mtu_calls;
static unsigned notify_calls;
static unsigned notify_enomem_budget;
static int notify_forced_error;
static uint8_t last_notify_buf[512];
static size_t last_notify_len;
static uint8_t notify_stream[4096];
static size_t notify_stream_len;

static unsigned sleep_calls;
static int64_t sleep_total_ms;

static void k_sleep(int64_t ms)
{
	++sleep_calls;
	sleep_total_ms += ms;
}

static void k_msleep(int64_t ms)
{
	++sleep_calls;
	sleep_total_ms += ms;
}

static struct bt_conn *capture_link(int i, uint64_t expected_epoch, uint64_t *epoch, uint8_t *sequence)
{
	if (i < 0 || i >= 2 || !links[i].conn) return NULL;
	if (expected_epoch && links[i].epoch != expected_epoch) return NULL;
	links[i].conn->refs++;
	*epoch = links[i].epoch;
	*sequence = links[i].tx_sequence;
	return links[i].conn;
}

static void bt_conn_unref(struct bt_conn *c)
{
	assert(c && c->refs > 0);
	c->refs--;
}

static bool bt_gatt_is_subscribed(struct bt_conn *c, const struct bt_gatt_attr *attr, uint16_t value)
{
	(void)c;
	(void)attr;
	(void)value;
	return fake_subscribed;
}

static uint16_t bt_gatt_get_mtu(struct bt_conn *c)
{
	assert(c != NULL);
	++mtu_calls;
	return fake_mtu;
}

static int bt_gatt_notify(struct bt_conn *c, const struct bt_gatt_attr *attr, const void *data, uint16_t len)
{
	assert(c != NULL && attr != NULL && data != NULL);
	++notify_calls;
	if (notify_forced_error) return notify_forced_error;
	if (notify_enomem_budget > 0) {
		--notify_enomem_budget;
		return -ENOMEM;
	}
	assert(len <= sizeof(last_notify_buf));
	memcpy(last_notify_buf, data, len);
	last_notify_len = len;
	if (notify_stream_len + len <= sizeof(notify_stream)) {
		memcpy(notify_stream + notify_stream_len, data, len);
		notify_stream_len += len;
	}
	return 0;
}

static int psa_hash_compute(unsigned alg, const uint8_t *data, size_t len, uint8_t *out, size_t size, size_t *used)
{
	(void)alg;
	assert(size >= 32);
	memset(out, 0x5a, 32);
	for (size_t i = 0; i < len; ++i) out[i % 32] ^= data[i];
	*used = 32;
	return PSA_SUCCESS;
}

/* Scripted mbedtls_ssl_write outcomes for testing send_frame() */
struct ssl_write_step {
	int ret; /* >0: max bytes written this call; <=0: error code */
};
static struct ssl_write_step ssl_script[128];
static size_t ssl_script_len;
static size_t ssl_script_idx;
static unsigned ssl_write_calls;
static uint8_t ssl_captured[NU54_V2_FRAME_MAX + 16];
static size_t ssl_captured_len;

static int mbedtls_ssl_write(int *ctx, const uint8_t *buf, size_t len)
{
	(void)ctx;
	++ssl_write_calls;
	if (ssl_script_idx < ssl_script_len) {
		int step = ssl_script[ssl_script_idx++].ret;
		if (step <= 0) return step;
		size_t take = (size_t)step < len ? (size_t)step : len;
		assert(ssl_captured_len + take <= sizeof(ssl_captured));
		memcpy(ssl_captured + ssl_captured_len, buf, take);
		ssl_captured_len += take;
		return (int)take;
	}
	assert(ssl_captured_len + len <= sizeof(ssl_captured));
	memcpy(ssl_captured + ssl_captured_len, buf, len);
	ssl_captured_len += len;
	return (int)len;
}

#include "board_tx_backpressure.h"

static void reset_fakes(void)
{
	connection = NULL;
	memset(links, 0, sizeof(links));
	fake_mtu = 247u;
	fake_subscribed = true;
	mtu_calls = 0;
	notify_calls = 0;
	notify_enomem_budget = 0;
	notify_forced_error = 0;
	last_notify_len = 0;
	notify_stream_len = 0;
	sleep_calls = 0;
	sleep_total_ms = 0;
	ssl_script_len = 0;
	ssl_script_idx = 0;
	ssl_write_calls = 0;
	ssl_captured_len = 0;
}

static void test_pilot_push_guards_and_mtu_clamp(void)
{
	uint8_t buf[300];
	memset(buf, 0xab, sizeof(buf));
	struct bt_conn conn = {.refs = 1};

	/* 1. Null connection fails closed without touching bt_gatt_get_mtu / bt_gatt_notify */
	reset_fakes();
	assert(push(NULL, buf, 20) == MBEDTLS_ERR_SSL_INTERNAL_ERROR);
	assert(mtu_calls == 0 && notify_calls == 0);

	/* 2. Null data fails closed */
	reset_fakes();
	connection = &conn;
	assert(push(NULL, NULL, 20) == MBEDTLS_ERR_SSL_INTERNAL_ERROR);
	assert(notify_calls == 0);

	/* 3. MTU <= 3 underflow guard (0, 1, 2, 3 MUST fail closed without notifying) */
	for (uint16_t bad_mtu = 0; bad_mtu <= 3u; ++bad_mtu) {
		reset_fakes();
		connection = &conn;
		fake_mtu = bad_mtu;
		assert(push(NULL, buf, 20) == MBEDTLS_ERR_SSL_INTERNAL_ERROR);
		assert(mtu_calls == 1 && notify_calls == 0);
	}

	/* 4. MTU=23 clamps 100B payload to 20B (MTU - 3) */
	reset_fakes();
	connection = &conn;
	fake_mtu = 23u;
	assert(push(NULL, buf, 100) == 20);
	assert(notify_calls == 1 && last_notify_len == 20u);

	/* 5. MTU=247 clamps 300B payload to 244B (MTU - 3) */
	reset_fakes();
	connection = &conn;
	fake_mtu = 247u;
	assert(push(NULL, buf, 300) == 244);
	assert(notify_calls == 1 && last_notify_len == 244u);

	/* 6. -ENOMEM maps to MBEDTLS_ERR_SSL_WANT_WRITE; other errors map to INTERNAL_ERROR */
	reset_fakes();
	connection = &conn;
	fake_mtu = 247u;
	notify_enomem_budget = 1;
	assert(push(NULL, buf, 40) == MBEDTLS_ERR_SSL_WANT_WRITE);

	reset_fakes();
	connection = &conn;
	fake_mtu = 247u;
	notify_forced_error = -ENOTCONN;
	assert(push(NULL, buf, 40) == MBEDTLS_ERR_SSL_INTERNAL_ERROR);

	puts("ok push(): null guard, mtu<=3 underflow guard, MTU-3 clamp, WANT_WRITE mapping");
}

static void test_pilot_send_frame_bounded_retries(void)
{
	uint8_t frame[64];
	for (size_t i = 0; i < sizeof(frame); ++i) frame[i] = (uint8_t)(i + 1u);

	/* 1. Null / zero / oversize frame rejected immediately */
	reset_fakes();
	assert(send_frame(NULL, NULL, 10) == -1 && ssl_write_calls == 0);
	assert(send_frame(NULL, frame, 0) == -1 && ssl_write_calls == 0);
	assert(send_frame(NULL, frame, NU54_V2_FRAME_MAX + 1u) == -1 && ssl_write_calls == 0);

	/* 2. Partial writes + intermittent WANT_WRITE / WANT_READ across chunks -> succeeds and resets stall counter */
	reset_fakes();
	size_t idx = 0;
	for (int i = 0; i < 25; ++i) ssl_script[idx++].ret = MBEDTLS_ERR_SSL_WANT_WRITE;
	ssl_script[idx++].ret = 20; /* resets stall counter */
	for (int i = 0; i < 25; ++i) ssl_script[idx++].ret = MBEDTLS_ERR_SSL_WANT_READ;
	ssl_script[idx++].ret = 20; /* resets stall counter; total stalls = 50 > 40, per-stall = 25 <= 40! */
	ssl_script[idx++].ret = 26;
	ssl_script_len = idx;
	assert(send_frame(NULL, frame, sizeof(frame)) == 0);
	assert(sleep_calls == 50u && sleep_total_ms == 250);
	assert(ssl_captured_len == sizeof(frame) + 2u);
	assert(ssl_captured[0] == 0x00u && ssl_captured[1] == (uint8_t)sizeof(frame));
	assert(memcmp(ssl_captured + 2, frame, sizeof(frame)) == 0);

	/* 3. Exactly 40 consecutive WANT_WRITE retries then success -> succeeds (40 sleeps) */
	reset_fakes();
	for (size_t i = 0; i < 40; ++i) ssl_script[i].ret = MBEDTLS_ERR_SSL_WANT_WRITE;
	ssl_script[40].ret = (int)(sizeof(frame) + 2u);
	ssl_script_len = 41;
	assert(send_frame(NULL, frame, sizeof(frame)) == 0);
	assert(ssl_write_calls == 41u && sleep_calls == 40u);

	/* 4. 41 consecutive WANT_WRITE retries -> bounded failure (-1) with exactly 40 sleeps */
	reset_fakes();
	for (size_t i = 0; i < 50; ++i) ssl_script[i].ret = MBEDTLS_ERR_SSL_WANT_WRITE;
	ssl_script_len = 50;
	assert(send_frame(NULL, frame, sizeof(frame)) == -1);
	assert(ssl_write_calls == 41u && sleep_calls == 40u && sleep_total_ms == 200);

	/* 5. Fatal SSL error fails immediately with zero sleeps */
	reset_fakes();
	ssl_script[0].ret = MBEDTLS_ERR_SSL_INTERNAL_ERROR;
	ssl_script_len = 1;
	assert(send_frame(NULL, frame, sizeof(frame)) == -1);
	assert(ssl_write_calls == 1u && sleep_calls == 0u);

	puts("ok send_frame(): bounds guard, partial progress, stall counter reset, bounded 40 retries");
}

static void test_ble_links_send_epoch_bounded_enomem(void)
{
	struct bt_conn conn = {.refs = 1};
	uint8_t body[48];
	for (size_t i = 0; i < sizeof(body); ++i) body[i] = (uint8_t)(0x20u + i);

	/* 1. MTU <= 5 (chunk == 0) returns -EINVAL cleanly without infinite loop or conn ref leak */
	reset_fakes();
	links[0].conn = &conn;
	links[0].epoch = 7u;
	links[0].tx_sequence = 3u;
	fake_mtu = 5u;
	assert(ble_links_send_epoch(0, 7u, body, sizeof(body)) == -EINVAL);
	assert(conn.refs == 1 && notify_calls == 0 && links[0].tx_sequence == 3u);

	/* 2. Intermittent -ENOMEM (40 stalls on first fragment, then succeeds) -> returns 0 & advances tx_sequence */
	reset_fakes();
	links[0].conn = &conn;
	links[0].epoch = 7u;
	links[0].tx_sequence = 3u;
	fake_mtu = 23u; /* chunk = 18B -> total 58B -> 4 fragments */
	notify_enomem_budget = 40u;
	assert(ble_links_send_epoch(0, 7u, body, sizeof(body)) == 0);
	assert(conn.refs == 1);
	assert(sleep_calls == 40u && sleep_total_ms == 200);
	assert(notify_calls == 44u); /* 40 -ENOMEM + 4 successful fragments */
	assert(links[0].tx_sequence == 4u);

	/* 3. Persistent -ENOMEM (> 40 stalls) -> bounded return -ENOMEM, zero ref leak, tx_sequence unchanged */
	reset_fakes();
	links[0].conn = &conn;
	links[0].epoch = 7u;
	links[0].tx_sequence = 9u;
	fake_mtu = 247u;
	notify_enomem_budget = 100u;
	assert(ble_links_send_epoch(0, 7u, body, sizeof(body)) == -ENOMEM);
	assert(conn.refs == 1);
	assert(notify_calls == 41u && sleep_calls == 40u && sleep_total_ms == 200);
	assert(links[0].tx_sequence == 9u);

	/* 4. Disconnected error (-ENOTCONN) aborts immediately with 0 sleeps and unrefs conn */
	reset_fakes();
	links[0].conn = &conn;
	links[0].epoch = 7u;
	links[0].tx_sequence = 11u;
	fake_mtu = 247u;
	notify_forced_error = -ENOTCONN;
	assert(ble_links_send_epoch(0, 7u, body, sizeof(body)) == -ENOTCONN);
	assert(conn.refs == 1 && notify_calls == 1u && sleep_calls == 0u && links[0].tx_sequence == 11u);

	puts("ok ble_links_send_epoch(): mtu<=5 guard, bounded 40 -ENOMEM retries, clean unref & seq integrity");
}

int main(void)
{
	test_pilot_push_guards_and_mtu_clamp();
	test_pilot_send_frame_bounded_retries();
	test_ble_links_send_epoch_bounded_enomem();
	puts("test_hw_tx_backpressure: all HW-04 tests passed");
	return 0;
}
