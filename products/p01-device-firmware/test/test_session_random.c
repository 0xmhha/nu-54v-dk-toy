/* The legacy session never goes on with bytes its random generator did not make
 * (device_setup.c random_bytes, nu54_session.h random_checked): no session nonce, no channel key
 * and no setup nonce from a failed draw. */
#include "nu54_cbor.h"
#include "nu54_session.h"
#include "../core/src/nu54_session_int.h"

#include <assert.h>
#include <stdio.h>
#include <string.h>

static int fails; /* the next draws that fail */
static unsigned draws, discards;

static int checked_random(void *ctx, uint8_t *out, size_t n)
{
	(void)ctx;
	++draws;
	if (fails) {
		--fails;
		memset(out, 0xee, n); /* what a failed driver may leave behind */
		return -1;
	}
	memset(out, 0x42, n);
	return 0;
}

static int generate_key(void *ctx, uint8_t address[20])
{
	(void)ctx;
	memset(address, 7, 20);
	return 0;
}

static int discard(void *ctx)
{
	(void)ctx;
	++discards;
	return 0;
}

static void device(nu54_device_t *d)
{
	static const uint8_t nonce[32] = {0};
	memset(d, 0, sizeof(*d));
	d->cfg.firmware = "test";
	d->cfg.platform.random_checked = checked_random;
	d->cfg.platform.generate_key = generate_key;
	d->cfg.platform.discard_setup = discard;
	nu54_device_init(d, nonce);
}

/* A plain payment session.open from the kiosk; returns the type of the first reply. */
static const char *open_session(nu54_device_t *d, char reply_type[32])
{
	static const uint8_t session[8] = {1, 2, 3, 4, 5, 6, 7, 8}, kiosk[32] = {9};
	const nu54_cbor_entry_t fields[] = {
		{"v", NU54_V_UINT, NULL, 0, 1}, {"type", NU54_V_TEXT, (const uint8_t *)"session.open", 12, 0},
		{"sessionId", NU54_V_BYTES, session, 8, 0}, {"kioskNonce", NU54_V_BYTES, kiosk, 32, 0},
		{"mode", NU54_V_TEXT, (const uint8_t *)"payment", 7, 0},
	};
	uint8_t wire[256];
	nu54_cbor_writer_t writer;
	nu54_cbor_writer_init(&writer, wire, sizeof(wire));
	assert(nu54_cbor_write_map(&writer, fields, sizeof(fields) / sizeof(fields[0])) == 0);
	const nu54_link_t link = {.phone_present = 1};
	nu54_out_t out;
	memset(&out, 0, sizeof(out));
	nu54_session_handle(d, &link, wire, writer.len, 1000, &out);
	assert(out.kiosk_count == 1);
	nu54_msg_t reply;
	assert(nu54_msg_decode(out.kiosk[0], out.kiosk_len[0], &reply) == NU54_MSG_OK);
	snprintf(reply_type, 32, "%s", reply.message->type);
	return reply_type;
}

int main(void)
{
	nu54_device_t d;
	char type[32];
	static const uint8_t failed[32] = {0};

	/* The session nonce. */
	device(&d);
	fails = 1;
	assert(!strcmp(open_session(&d, type), "error") && !d.session_open);
	assert(!memcmp(d.device_nonce, failed, sizeof(failed)));
	assert(!strcmp(open_session(&d, type), "session.open.ok") && d.session_open);

	/* The channel key: no key from a failed draw, also when an earlier draw was no scalar. */
	device(&d);
	uint8_t kiosk_x[32] = {0}, kiosk_nonce[32] = {0}, device_x[32];
	fails = 1;
	draws = 0;
	assert(ss_start_channel(&d, kiosk_x, kiosk_nonce, device_x) != 0 && draws == 1);

	/* The setup nonce: the key made for the setup is dropped and the setup ends. */
	device(&d);
	nu54_device_init_unprovisioned(&d);
	d.pending = NU54_PENDING_SETUP_CONFIRM;
	nu54_out_t out;
	memset(&out, 0, sizeof(out));
	fails = 1;
	discards = 0;
	ss_setup_confirmed(&d, 1, &out);
	assert(d.pending == NU54_PENDING_NONE && discards == 1);
	/* setup.operator taken, then keygen refused. */
	nu54_msg_t ack;
	assert(out.event == NU54_EVENT_REFUSED && out.kiosk_count == 2);
	assert(nu54_msg_decode(out.kiosk[1], out.kiosk_len[1], &ack) == NU54_MSG_OK);
	int step = nu54_msg_find(&ack, 0, "step"), accepted = nu54_msg_find(&ack, 0, "accepted");
	assert(step >= 0 && ack.items[step].len == 6 && !memcmp(ack.items[step].ptr, "keygen", 6));
	assert(accepted >= 0 && !ack.items[accepted].value);

	/* With a working generator the same setup waits for the PIN. */
	d.pending = NU54_PENDING_SETUP_CONFIRM;
	memset(&out, 0, sizeof(out));
	ss_setup_confirmed(&d, 1, &out);
	assert(d.pending == NU54_PENDING_PIN && d.pending_setup.nonce_start[0] == 0x42 && d.pending_setup.nonce_start[31] == 0);

	puts("session random ok");
	return 0;
}
