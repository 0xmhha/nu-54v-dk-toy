/* The enrollment document a board gives a phone (board-held-enrollment.md 4.1) and the grant's owner
 * field that names no phone any more (4.4). The board's storage code, with device_install_document,
 * is extracted from device_install.c at build time and runs over the fake flash of
 * test_install_store.c; nu54_install_accept and nu54_install_restore are the board's own. */
#include "install_store_fixture.h"

int device_install_document(uint8_t *bundle, size_t capacity, size_t *length);

/* The owner field of a grant made by make_grant: after contract, token, beneficiary, merchant signer
 * (20 each) and merchant (32). The terminal follows it. */
#define OWNER_FIELD (129 + 49 + 80 + 32)
#define TERMINAL_FIELD (OWNER_FIELD + 32)

static void reseal(uint8_t record[GRANT_SIZE])
{
	hash(record, GRANT_SIZE - 64, record + GRANT_SIZE - 64);
	memcpy(record + GRANT_SIZE - 32, record + GRANT_SIZE - 64, 32);
}

static void name_phone(uint8_t record[GRANT_SIZE], uint8_t byte)
{
	memset(record + OWNER_FIELD, byte, 32);
	reseal(record);
}

/* What the board gives for 0x86 now, compared with `expected`. */
static bool gives(const uint8_t *expected, size_t length)
{
	uint8_t out[NU54_INSTALL_BUNDLE_MAX];
	size_t used = 0;
	return !device_install_document(out, sizeof(out), &used) && used == length && !memcmp(out, expected, length);
}

static bool gives_nothing(void)
{
	uint8_t out[NU54_INSTALL_BUNDLE_MAX];
	size_t used = 0;
	return device_install_document(out, sizeof(out), &used) == -1;
}

static void test_a_grant_names_no_phone(void)
{
	uint8_t record[GRANT_SIZE];
	/* A new grant: the owner field is zero. A board without an owner takes it. */
	wipe(0, 0);
	make_grant(record, 1, 1, ISSUED, ISSUED + 31 * DAY);
	name_phone(record, 0);
	assert(!install(record) && device_install_policy());
	assert(restart() == 0 && device_install_policy()); /* and takes it up again after a restart */
	/* An older grant that names a phone is still taken; the board no longer asks for that phone. */
	wipe(0, 0);
	make_grant(record, 1, 1, ISSUED, ISSUED + 31 * DAY);
	name_phone(record, 0x66);
	assert(!install(record) && device_install_policy());
	/* A named phone that is the terminal is refused as before. */
	wipe(0, 0);
	make_grant(record, 1, 1, ISSUED, ISSUED + 31 * DAY);
	memcpy(record + OWNER_FIELD, record + TERMINAL_FIELD, 32);
	reseal(record);
	assert(install(record) && !device_install_policy());
}

static void test_the_document_is_the_grant_in_use(void)
{
	uint8_t first[GRANT_SIZE], second[GRANT_SIZE];
	wipe(0, 0);
	assert(gives_nothing()); /* no grant */
	make_grant(first, 1, 1, ISSUED, ISSUED + 31 * DAY);
	name_phone(first, 0);
	assert(!install(first) && gives(first, GRANT_SIZE));
	assert(restart() == 0 && gives(first, GRANT_SIZE));

	/* Too small a buffer gives nothing rather than part of it. */
	uint8_t small[GRANT_SIZE - 1];
	size_t used = 0;
	assert(device_install_document(small, sizeof(small), &used) == -1);

	/* A later grant replaces it. */
	run(60);
	make_grant(second, 2, 1, ISSUED + 60, ISSUED + 31 * DAY);
	name_phone(second, 0);
	assert(!install(second) && gives(second, GRANT_SIZE));

	/* A stored copy that changed under the grant in use is not given out. */
	struct item *part = item(INSTALL_GRANT_PART);
	assert(part);
	part->data[40] ^= 1;
	assert(device_install_policy() && gives_nothing());
	part->data[40] ^= 1;
	assert(gives(second, GRANT_SIZE));

	/* Copied back over the newer one, the older grant is not given out either: it is not the
	 * grant the floor committed. */
	uint8_t saved[sizeof(flash)];
	memcpy(saved, flash, sizeof(flash));
	for (size_t at = 0, part_index = 0; at < GRANT_SIZE; at += 128, ++part_index)
		memcpy(item(INSTALL_GRANT_PART + part_index)->data, first + at, MIN(128, GRANT_SIZE - at));
	assert(gives_nothing());
	memcpy(flash, saved, sizeof(flash));
	assert(gives(second, GRANT_SIZE));

	/* A factory reset forgets the grant, and with it the document. */
	assert(!device_install_forget() && gives_nothing());
	assert(restart() == 1 && gives_nothing());
}

int main(void)
{
	test_a_grant_names_no_phone();
	test_the_document_is_the_grant_in_use();
	puts("board document ok");
	return 0;
}
