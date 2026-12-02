/* Registration when the grant names no phone (board-held-enrollment.md, decision 2 of 2026-12-02):
 * any phone opens the session of a board without an owner, asks only what
 * nu54_owner_session_admits lists, and the first phone that proves its key and gets SW1 becomes the
 * owner. A second phone at the same time gets nowhere. The board's own core code with OpenSSL keys. */
#include "nu54_owner.h"
#include "nu54_spending.h"
#include "nu54_install.h"

#include <assert.h>
#include <openssl/evp.h>
#include <openssl/x509.h>
#include <stdio.h>
#include <string.h>

static int save(void *context, unsigned record, const void *data, size_t size)
{
	(void)context; (void)record; (void)data; (void)size;
	return 0;
}

static uint8_t random_fill = 5;
static int random_bytes(uint8_t *bytes, size_t size)
{
	memset(bytes, random_fill++, size);
	return 0;
}

static int hash(const uint8_t *bytes, size_t size, uint8_t digest[32])
{
	return EVP_Digest(bytes, size, digest, NULL, EVP_sha256(), NULL) == 1 ? 0 : -1;
}

static int verify(const uint8_t *bytes, size_t size, const uint8_t digest[32], const uint8_t *sig, size_t sig_size)
{
	EVP_PKEY *key = d2i_PUBKEY(NULL, &bytes, (long)size);
	EVP_PKEY_CTX *ctx = EVP_PKEY_CTX_new(key, NULL);
	bool ok = ctx && EVP_PKEY_verify_init(ctx) == 1 && EVP_PKEY_CTX_set_signature_md(ctx, EVP_sha256()) == 1 &&
		  EVP_PKEY_verify(ctx, sig, sig_size, digest, 32) == 1;
	EVP_PKEY_CTX_free(ctx);
	EVP_PKEY_free(key);
	return ok ? 0 : -1;
}

static const nu54_owner_crypto crypto = {random_bytes, hash, verify};

/* A phone: its key, the SPKI the board pins (SHA-256), and the TLS session it holds. */
struct phone {
	EVP_PKEY *key;
	uint8_t spki[91];
	nu54_v2_link link;
};

static void phone_new(struct phone *phone, uint8_t epoch)
{
	phone->key = EVP_PKEY_Q_keygen(NULL, NULL, "EC", "prime256v1");
	uint8_t *cursor = phone->spki;
	assert(phone->key && i2d_PUBKEY(phone->key, &cursor) == 91);
	phone->link = (nu54_v2_link){.profile = NU54_V2_MANAGEMENT, .local = NU54_V2_BOARD, .peer = NU54_V2_OWNER,
		.epoch = {epoch}};
	assert(!hash(phone->spki, sizeof(phone->spki), phone->link.peer_identity));
}

static int begin(nu54_owner_enrollment *enrollment, const nu54_vault *vault, struct phone *phone, uint64_t now,
		 const uint8_t *named)
{
	uint8_t body[34] = {1, NU54_OWNER_REGISTER};
	memcpy(body + 2, phone->link.peer_identity, 32);
	const nu54_v2_request request = {.command = NU54_V2_MANAGE, .expires = now + 60, .payload = body,
		.payload_length = sizeof(body), .id = {1}};
	return nu54_owner_begin(enrollment, vault, &crypto, &phone->link, &request, now, named);
}

/* The phone signs the challenge it holds as the proof (op 2). */
static int prove(nu54_owner_enrollment *enrollment, const nu54_vault *vault, struct phone *phone,
		 const uint8_t challenge[NU54_OWNER_CHALLENGE_SIZE], uint64_t now)
{
	uint8_t proof[300] = {2};
	memcpy(proof + 1, challenge, NU54_OWNER_CHALLENGE_SIZE);
	proof[131] = sizeof(phone->spki);
	memcpy(proof + 132, phone->spki, sizeof(phone->spki));
	size_t signature_size = 80;
	EVP_MD_CTX *sign = EVP_MD_CTX_new();
	assert(sign && EVP_DigestSignInit(sign, NULL, EVP_sha256(), NULL, phone->key) == 1);
	assert(EVP_DigestSign(sign, proof + 133 + sizeof(phone->spki), &signature_size, challenge,
			      NU54_OWNER_CHALLENGE_SIZE) == 1);
	EVP_MD_CTX_free(sign);
	proof[132 + sizeof(phone->spki)] = (uint8_t)signature_size;
	const nu54_v2_request request = {.command = NU54_V2_MANAGE, .expires = now + 60, .payload = proof,
		.payload_length = 133 + sizeof(phone->spki) + signature_size, .id = {2}};
	return nu54_owner_prove(enrollment, vault, &crypto, &phone->link, &request, now, 9);
}

/* What nu54_owner_session_admits must answer for a phone that is not the registered owner. */
static bool listed(nu54_v2_command command, uint8_t op, uint8_t operation, bool window)
{
	/* The registering phone's time, kept until its registration completes (device_pilot.c). */
	if (command == NU54_V2_CLOCK) return window && op == NU54_CLOCK_SET_OP;
	if (command != NU54_V2_MANAGE) return false;
	if (op == 1) return window && operation == NU54_OWNER_REGISTER;
	if (op == NU54_V2_APPROVAL_PROGRESS_OP) return window; /* to hear when SW1 took the registration */
	return op == 2 || op == 3 || op == NU54_OWNER_DOCUMENT_OP || op == NU54_SPEND_RESET_NONCE_OP ||
	       op == NU54_SPEND_OPERATOR_RESET_OP;
}

/* Every command, every op 0..255, both window states, for a phone that is not the owner, and for
 * the owner itself. Returns how many (command, op) pairs the stranger may ask with the window open. */
static unsigned sweep(const nu54_vault *vault, const uint8_t stranger[32], const uint8_t *owner)
{
	static const nu54_v2_command commands[] = {NU54_V2_MANAGE, NU54_V2_PAY_PREPARE, NU54_V2_STATUS,
		NU54_V2_NEARBY_SUBMIT, NU54_V2_REPLY, NU54_V2_CLOCK, (nu54_v2_command)0, (nu54_v2_command)200};
	unsigned admitted = 0;
	for (size_t c = 0; c < sizeof(commands) / sizeof(commands[0]); ++c) {
		for (unsigned op = 0; op < 256; ++op) {
			for (unsigned operation = 0; operation < 7; ++operation) {
				for (int window = 0; window < 2; ++window) {
					uint8_t body[34] = {(uint8_t)op, (uint8_t)operation};
					const bool got = nu54_owner_session_admits(vault, stranger, commands[c], body, sizeof(body),
										   window);
					assert(got == listed(commands[c], (uint8_t)op, (uint8_t)operation, window));
					if (got && window && operation == NU54_OWNER_REGISTER) ++admitted;
					/* The op alone, as the status and the document are sent. */
					assert(nu54_owner_session_admits(vault, stranger, commands[c], body, 1, window) ==
					       (op != 1 && listed(commands[c], (uint8_t)op, 0, window)));
					if (owner)
						assert(nu54_owner_session_admits(vault, owner, commands[c], body, sizeof(body), window));
				}
			}
		}
		/* Nothing to read is nothing to allow. */
		assert(!nu54_owner_session_admits(vault, stranger, commands[c], NULL, 0, true));
	}
	return admitted;
}

static void test_who_may_ask_what(void)
{
	const uint8_t stranger[32] = {0x51}, owner[32] = {0x77};
	nu54_vault vault = {.enabled = true, .record.identity = {42}};
	/* new board: ops 1 (window), 2, 3, 0x76 (window), 0x86, 0x7d, 0x7e, and the time (window) */
	assert(sweep(&vault, stranger, NULL) == 8);
	vault.record = (nu54_vault_record){.generation = 3, .flags = NU54_VAULT_REVOKED | NU54_VAULT_RELEASED};
	assert(sweep(&vault, stranger, NULL) == 8); /* released by a reset */
	vault.record = (nu54_vault_record){.generation = 3, .flags = NU54_VAULT_REVOKED};
	assert(sweep(&vault, stranger, NULL) == 8); /* revoked: the session itself is refused (session_pin) */
	vault.record = (nu54_vault_record){.generation = 4};
	memcpy(vault.record.owner, owner, 32);
	assert(sweep(&vault, stranger, owner) == 8); /* owned: the owner asks anything */
	/* A vault that is off says nothing about who owns the board: only the list. */
	vault.enabled = false;
	assert(sweep(&vault, owner, NULL) == 8);
	assert(!nu54_owner_session_admits(NULL, owner, NU54_V2_MANAGE, (const uint8_t[]){3}, 1, true));
}

static void test_the_session_is_pinned_to_no_phone(void)
{
	const uint8_t *pin = (const uint8_t *)"x";
	nu54_vault vault = {.enabled = true};
	assert(nu54_owner_session_pin(&vault, NULL, &pin) && pin == NULL); /* new */
	vault.record = (nu54_vault_record){.generation = 3, .flags = NU54_VAULT_REVOKED | NU54_VAULT_RELEASED};
	pin = (const uint8_t *)"x";
	assert(nu54_owner_session_pin(&vault, NULL, &pin) && pin == NULL); /* released */
	vault.record = (nu54_vault_record){.generation = 3, .flags = NU54_VAULT_REVOKED};
	assert(!nu54_owner_session_pin(&vault, NULL, &pin)); /* revoked: nobody */
	vault.record = (nu54_vault_record){.generation = 4, .owner = {9}};
	assert(nu54_owner_session_pin(&vault, NULL, &pin) && pin == vault.record.owner); /* owned: the owner */
}

static void test_first_phone_registers_and_a_second_gets_nowhere(void)
{
	nu54_vault vault = {.enabled = true, .storage.write = save, .record.identity = {42}};
	struct phone first, second;
	phone_new(&first, 1);
	phone_new(&second, 2);
	nu54_owner_enrollment enrollment = {0};

	/* With no phone named, the session's own phone may start; a target other than itself may not. */
	uint8_t body[34] = {1, NU54_OWNER_REGISTER};
	memcpy(body + 2, second.link.peer_identity, 32);
	const nu54_v2_request other = {.command = NU54_V2_MANAGE, .expires = 100, .payload = body,
		.payload_length = sizeof(body), .id = {1}};
	assert(nu54_owner_begin(&enrollment, &vault, &crypto, &first.link, &other, 10, NULL) < 0);
	assert(begin(&enrollment, &vault, &first, 10, NULL) == 0);
	uint8_t challenge[NU54_OWNER_CHALLENGE_SIZE];
	memcpy(challenge, enrollment.record, sizeof(challenge));

	/* The second phone, in its own session at the same time: no second start, and the first
	 * phone's challenge proved with its key or relayed by it does not count. */
	assert(begin(&enrollment, &vault, &second, 11, NULL) < 0);
	assert(prove(&enrollment, &vault, &second, challenge, 11) < 0);
	nu54_v2_link relayed = second.link;
	memcpy(second.link.epoch, first.link.epoch, sizeof(first.link.epoch)); /* even on the first's session */
	assert(prove(&enrollment, &vault, &second, challenge, 11) < 0);
	second.link = relayed;
	assert(!enrollment.proven);

	/* The first phone proves its key; SW1 makes it the owner. */
	assert(prove(&enrollment, &vault, &first, challenge, 12) == 0);
	assert(nu54_owner_confirm(&enrollment, &vault, &first.link, 13, 9, true) == 0);
	assert(vault.record.generation == 1 && !memcmp(vault.record.owner, first.link.peer_identity, 32));

	/* From now on the second phone may not register, and asks only what the list allows. */
	assert(begin(&enrollment, &vault, &second, 14, NULL) < 0);
	const uint8_t status[1] = {3}, account[1] = {0x7f};
	assert(nu54_owner_session_admits(&vault, second.link.peer_identity, NU54_V2_MANAGE, status, 1, true));
	assert(!nu54_owner_session_admits(&vault, second.link.peer_identity, NU54_V2_MANAGE, account, 1, true));
	assert(nu54_owner_session_admits(&vault, first.link.peer_identity, NU54_V2_MANAGE, account, 1, false));

	/* A reset releases the owner, and the second phone may register then. */
	assert(nu54_vault_release(&vault) == 0);
	assert(begin(&enrollment, &vault, &second, 20, NULL) == 0);
	nu54_owner_cancel(&enrollment);

	/* A phone a caller still names keeps its meaning in the core: another phone may not start. */
	uint8_t named[32] = {0x66};
	assert(begin(&enrollment, &vault, &second, 21, named) < 0);
	EVP_PKEY_free(first.key);
	EVP_PKEY_free(second.key);
}

/* ---- a board that is behind the phone (decision of 2026-12-02) ---- */
static struct {
	uint8_t bytes[NU54_V2_FRAGMENT_MAX][NU54_V2_FRAME_MAX];
	size_t length[NU54_V2_FRAGMENT_MAX], count;
} air;
static int to_air(void *context, const uint8_t *bytes, size_t length)
{
	(void)context;
	assert(air.count < NU54_V2_FRAGMENT_MAX);
	memcpy(air.bytes[air.count], bytes, length);
	air.length[air.count++] = length;
	return 0;
}

/* One request from a phone to a fresh board link, received at board time `now`. */
static int board_takes(nu54_v2_command command, uint64_t expires, uint64_t now, bool late, nu54_v2_journal_entry *kept)
{
	static const uint8_t epoch[16] = {3}, phone_key[32] = {4}, board_key[32] = {5};
	nu54_v2_journal_entry board_slots[2] = {0}, phone_slots[2] = {0};
	nu54_v2_journal board_journal = {board_slots, 2, hash, 0}, phone_journal = {phone_slots, 2, hash, 0};
	nu54_v2_link board, phone;
	assert(!nu54_v2_link_init(&board, NU54_V2_MANAGEMENT, NU54_V2_BOARD, epoch, phone_key, &board_journal));
	assert(!nu54_v2_link_init(&phone, NU54_V2_MANAGEMENT, NU54_V2_OWNER, epoch, board_key, &phone_journal));
	assert(!board.late_clock); /* off unless turned on */
	if (late) nu54_v2_link_allow_late_clock(&board);
	const uint8_t body[NU54_CLOCK_SET_REQUEST_SIZE] = {command == NU54_V2_CLOCK ? NU54_CLOCK_SET_OP : 3};
	nu54_v2_request request = {.command = command, .expires = expires, .payload = body,
		.payload_length = command == NU54_V2_CLOCK ? sizeof(body) : 1, .id = {9, 9}};
	air.count = 0;
	assert(!nu54_v2_link_send(&phone, &request, to_air, NULL));
	int result = NU54_V2_ERROR;
	nu54_v2_request out;
	for (size_t i = 0; i < air.count; ++i) result = nu54_v2_link_receive(&board, air.bytes[i], air.length[i], now, &out);
	if (kept) *kept = board_slots[0];
	return result;
}

static void test_a_late_board_link(void)
{
	const uint64_t now = 1800000000;
	nu54_v2_journal_entry kept;
	/* Ten minutes and a day ahead of the board: refused as before, taken where the link allows it. */
	for (uint64_t ahead = 600; ahead <= 86400 + 600; ahead += 86400) {
		assert(board_takes(NU54_V2_MANAGE, now + ahead, now, false, NULL) == NU54_V2_ERROR);
		assert(board_takes(NU54_V2_MANAGE, now + ahead, now, true, &kept) == NU54_V2_NEW);
		assert(kept.retain_until == now + 600); /* kept no longer than any other request can be */
	}
	/* An ended request stays refused, and a near one is kept as before. */
	assert(board_takes(NU54_V2_MANAGE, now, now, true, NULL) == NU54_V2_ERROR);
	assert(board_takes(NU54_V2_MANAGE, now + 60, now, true, &kept) == NU54_V2_NEW && kept.retain_until == now + 360);
	assert(board_takes(NU54_V2_MANAGE, now + 60, now, false, &kept) == NU54_V2_NEW && kept.retain_until == now + 360);
	/* The time command was taken far ahead before; it is unchanged. */
	assert(board_takes(NU54_V2_CLOCK, now + 3600, now, false, &kept) == NU54_V2_NEW && kept.retain_until == now + 600);
}

/* A registration whose request ends a day ahead of the board's clock: the challenge repeats the
 * phone's expiry, and the board waits by its own clock for NU54_OWNER_ENROLLMENT_SECONDS at most. */
static void test_a_registration_on_a_late_board(void)
{
	nu54_vault vault = {.enabled = true, .storage.write = save, .record.identity = {42}};
	struct phone phone;
	phone_new(&phone, 7);
	nu54_owner_enrollment enrollment = {0};
	const uint64_t now = 1800000000, phone_expires = now + 86400 + 90;
	uint8_t body[34] = {1, NU54_OWNER_REGISTER};
	memcpy(body + 2, phone.link.peer_identity, 32);
	const nu54_v2_request request = {.command = NU54_V2_MANAGE, .expires = phone_expires, .payload = body,
		.payload_length = sizeof(body), .id = {1}};
	assert(nu54_owner_begin(&enrollment, &vault, &crypto, &phone.link, &request, now, NULL) == 0);
	uint64_t said = 0;
	for (int i = 0; i < 8; ++i) said = (said << 8) | enrollment.record[122 + i];
	assert(said == phone_expires && enrollment.expiry == now + NU54_OWNER_ENROLLMENT_SECONDS);
	uint8_t challenge[NU54_OWNER_CHALLENGE_SIZE];
	memcpy(challenge, enrollment.record, sizeof(challenge));
	/* Past the board's own limit the proof is refused, although the phone's expiry is far away. */
	assert(prove(&enrollment, &vault, &phone, challenge, now + NU54_OWNER_ENROLLMENT_SECONDS) < 0);
	/* Within it the registration completes by the board's clock. */
	assert(prove(&enrollment, &vault, &phone, challenge, now + 30) == 0);
	assert(nu54_owner_confirm(&enrollment, &vault, &phone.link, now + 60, 9, true) == 0 && vault.record.generation == 1);
	/* A request within the limit keeps its own expiry. */
	nu54_vault fresh = {.enabled = true, .storage.write = save, .record.identity = {42}};
	const nu54_v2_request near = {.command = NU54_V2_MANAGE, .expires = now + 90, .payload = body,
		.payload_length = sizeof(body), .id = {2}};
	nu54_owner_cancel(&enrollment);
	assert(nu54_owner_begin(&enrollment, &fresh, &crypto, &phone.link, &near, now, NULL) == 0 && enrollment.expiry == now + 90);
	EVP_PKEY_free(phone.key);
}

/* The PIN entry's progress on the wire (tag 2; owner decision of 2026-12-02): several times while a
 * MANAGE request waits, to a peer that offered progress; never for an order, a wrong generation, an
 * entry other than 1 or 2, or more than four digits. Tag 1 is as before. */
struct pair {
	nu54_v2_link board, phone;
	nu54_v2_journal_entry board_slots[2], phone_slots[2];
	nu54_v2_journal board_journal, phone_journal;
	nu54_v2_request pending;
};

static void pair_open(struct pair *p, nu54_v2_command waiting, uint64_t offered)
{
	static const uint8_t epoch[16] = {6}, phone_key[32] = {4}, board_key[32] = {5};
	memset(p, 0, sizeof(*p));
	p->board_journal = (nu54_v2_journal){p->board_slots, 2, hash, 0};
	p->phone_journal = (nu54_v2_journal){p->phone_slots, 2, hash, 0};
	assert(!nu54_v2_link_init(&p->board, NU54_V2_MANAGEMENT, NU54_V2_BOARD, epoch, phone_key, &p->board_journal));
	assert(!nu54_v2_link_init(&p->phone, NU54_V2_MANAGEMENT, NU54_V2_OWNER, epoch, board_key, &p->phone_journal));
	if (offered) {
		assert(!nu54_v2_link_enable_approval_progress(&p->board, offered));
		assert(!nu54_v2_link_enable_approval_progress(&p->phone, offered));
	}
	static uint8_t body[NU54_V2_SIGNED_SIZE + 64];
	memset(body, 0, sizeof(body));
	body[0] = 2;
	nu54_v2_request request = {.command = waiting, .expires = 1800000300, .payload = body,
		.payload_length = waiting == NU54_V2_MANAGE ? 1 : sizeof(body), .id = {7, 7}};
	air.count = 0;
	assert(!nu54_v2_link_send(&p->phone, &request, to_air, NULL));
	int result = NU54_V2_ERROR;
	for (size_t i = 0; i < air.count; ++i) result = nu54_v2_link_receive(&p->board, air.bytes[i], air.length[i], 1800000000, &p->pending);
	assert(result == NU54_V2_NEW);
}

/* The board sends `body` as progress for the waiting request; the phone takes it. 0, or -1 where
 * the board's transport refuses to send it. */
static int progress(struct pair *p, const uint8_t *body, size_t length)
{
	nu54_v2_request note = {.command = NU54_V2_APPROVAL_PROGRESS, .expires = p->pending.expires, .payload = body,
		.payload_length = length};
	memcpy(note.id, p->pending.id, sizeof(note.id));
	air.count = 0;
	if (nu54_v2_link_send(&p->board, &note, to_air, NULL)) return -1;
	nu54_v2_request heard;
	int result = NU54_V2_ERROR;
	for (size_t i = 0; i < air.count; ++i) result = nu54_v2_link_receive(&p->phone, air.bytes[i], air.length[i], 1800000001, &heard);
	assert(result != NU54_V2_ERROR && heard.command == NU54_V2_APPROVAL_PROGRESS && heard.payload_length == length &&
	       !memcmp(heard.payload, body, length));
	return 0;
}

static void test_the_pin_progress_wire(void)
{
	uint8_t pin[NU54_V2_PIN_PROGRESS_SIZE], one[NU54_V2_APPROVAL_PROGRESS_SIZE];
	assert(nu54_v2_pin_progress_body(1, 0, 3, pin) == 0);
	assert(pin[0] == 2 && pin[1] == 1 && pin[2] == 0 && pin[10] == 3 && !pin[3]);
	assert(nu54_v2_pin_progress_body(3, 0, 3, pin) < 0 && nu54_v2_pin_progress_body(1, 5, 3, pin) < 0 &&
	       nu54_v2_pin_progress_body(1, 0, 0, pin) < 0);

	struct pair p;
	pair_open(&p, NU54_V2_MANAGE, 3);
	assert(!nu54_v2_approval_progress_body(1, 3, one) && progress(&p, one, sizeof(one)) == 0); /* SW1 */
	const uint8_t steps[][2] = {{1, 0}, {1, 1}, {1, 2}, {1, 0}, {1, 4}, {2, 0}, {2, 4}};
	for (size_t i = 0; i < sizeof(steps) / sizeof(steps[0]); ++i) {
		assert(!nu54_v2_pin_progress_body(steps[i][0], steps[i][1], 3, pin));
		assert(progress(&p, pin, sizeof(pin)) == 0); /* as often as the proof waits */
	}
	/* Refused: an entry 3, five digits, another generation; then the link is closed. */
	pin[1] = 3;
	pair_open(&p, NU54_V2_MANAGE, 3);
	assert(progress(&p, pin, sizeof(pin)) < 0);
	assert(!nu54_v2_pin_progress_body(1, 0, 3, pin));
	pin[2] = 5;
	pair_open(&p, NU54_V2_MANAGE, 3);
	assert(progress(&p, pin, sizeof(pin)) < 0);
	assert(!nu54_v2_pin_progress_body(1, 0, 4, pin));
	pair_open(&p, NU54_V2_MANAGE, 3);
	assert(progress(&p, pin, sizeof(pin)) < 0);
	/* Not offered, or for an order: none. */
	assert(!nu54_v2_pin_progress_body(1, 0, 3, pin));
	pair_open(&p, NU54_V2_MANAGE, 0);
	assert(progress(&p, pin, sizeof(pin)) < 0);
	pair_open(&p, NU54_V2_PAY_PREPARE, 3);
	assert(progress(&p, pin, sizeof(pin)) < 0);
	/* Tag 1 for an order is as before: once. */
	pair_open(&p, NU54_V2_PAY_PREPARE, 3);
	assert(progress(&p, one, sizeof(one)) == 0 && progress(&p, one, sizeof(one)) < 0);
}

int main(void)
{
	test_the_pin_progress_wire();
	test_a_late_board_link();
	test_a_registration_on_a_late_board();
	test_who_may_ask_what();
	test_the_session_is_pinned_to_no_phone();
	test_first_phone_registers_and_a_second_gets_nowhere();
	puts("owner unnamed ok");
	return 0;
}
