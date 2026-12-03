/* Host regression & TDD tests for Phase 1 HW-05 (MCUboot health confirmation gate):
 * Compiled under all three Kconfig build profiles to verify both runtime gating AND linkability:
 *   1. Non-spending release profile (neither CONFIG_NU54_PILOT_TLS nor CONFIG_NU54_SPENDING_PROFILE):
 *      exact CI `fw.py build --release --approtect --security-counter=2` profile -> zero references
 *      to device_pilot_initialized() or device_spending_ready().
 *   2. Pilot-only profile (CONFIG_NU54_PILOT_TLS=1, no spending):
 *      requires vault.enabled && device_pilot_initialized() (works on factory-fresh boards!).
 *   3. Full spending profile (CONFIG_NU54_PILOT_TLS=1 && CONFIG_NU54_SPENDING_PROFILE=1):
 *      links real app/src/device_spending.c + extracted device_pilot_initialized() +
 *      extracted device_update_boot_healthy(), requiring vault.enabled && device_pilot_initialized()
 *      && device_spending_ready().
 */
#include "device_vault.h"

#include <assert.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

#if defined(CONFIG_NU54_SPENDING_PROFILE)
#include "device_order.h"
#include "device_spending.h"
#include <psa/crypto.h>
#include <psa/internal_trusted_storage.h>
#endif

/* ---- Fake MCUboot + Vault ---- */
static bool img_confirmed;
static int confirm_rc;
static unsigned confirm_calls;

static bool boot_is_img_confirmed(void)
{
	return img_confirmed;
}

static int boot_write_img_confirmed(void)
{
	++confirm_calls;
	if (confirm_rc == 0) img_confirmed = true;
	return confirm_rc;
}

static nu54_vault vault;
nu54_vault *device_vault_owner(void)
{
	return &vault;
}

#if defined(CONFIG_NU54_PILOT_TLS)
/* ---- Minimal pilot_lock + initialized state for extracted device_pilot_initialized() ---- */
#define K_FOREVER 0
static int pilot_lock;
static void k_mutex_lock(int *lock, int timeout)
{
	(void)timeout;
	++(*lock);
}
static void k_mutex_unlock(int *lock)
{
	assert(*lock > 0);
	--(*lock);
}
static bool initialized;
#include "board_pilot_initialized.h"
#endif

#if defined(CONFIG_NU54_SPENDING_PROFILE)
/* ---- Minimal fake PSA ITS + PSA Crypto + Vault storage for real app/src/device_spending.c ---- */
struct flash_item {
	uint64_t uid;
	size_t size;
	uint8_t data[160];
};
static struct flash_item flash[32];
static bool fake_key_present;
static int64_t fake_uptime = 1000;

static struct flash_item *find_item(uint64_t uid)
{
	for (size_t i = 0; i < 32; ++i) {
		if (flash[i].uid == uid) return &flash[i];
	}
	return NULL;
}

int64_t k_uptime_get(void)
{
	return fake_uptime;
}

int device_recovery_pin_erase(void)
{
	return 0;
}

int device_install_forget(void)
{
	return 0;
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
	assert(!flags && uid && size <= sizeof(flash[0].data));
	struct flash_item *slot = find_item(uid);
	for (size_t i = 0; !slot && i < 32; ++i) {
		if (!flash[i].uid) slot = &flash[i];
	}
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

psa_status_t psa_get_key_attributes(psa_key_id_t id, psa_key_attributes_t *attrs)
{
	if (!fake_key_present || id != 0x54b2u) return PSA_ERROR_DOES_NOT_EXIST;
	attrs->id = id;
	attrs->lifetime = PSA_KEY_LIFETIME_PERSISTENT;
	attrs->type = PSA_KEY_TYPE_ECC_KEY_PAIR(PSA_ECC_FAMILY_SECP_K1);
	attrs->bits = 256;
	attrs->usage = PSA_KEY_USAGE_SIGN_HASH;
	attrs->algorithm = PSA_ALG_DETERMINISTIC_ECDSA(PSA_ALG_SHA_256);
	return PSA_SUCCESS;
}

psa_status_t psa_generate_key(const psa_key_attributes_t *attrs, psa_key_id_t *id)
{
	fake_key_present = true;
	*id = attrs->id;
	return PSA_SUCCESS;
}

psa_status_t psa_destroy_key(psa_key_id_t id)
{
	(void)id;
	fake_key_present = false;
	return PSA_SUCCESS;
}

psa_status_t psa_export_public_key(psa_key_id_t id, uint8_t *out, size_t size, size_t *used)
{
	if (!fake_key_present || id != 0x54b2u || size < 65) return PSA_ERROR_INVALID_HANDLE;
	out[0] = 4u;
	memset(out + 1, 0x33, 64);
	*used = 65;
	return PSA_SUCCESS;
}

psa_status_t psa_sign_hash(psa_key_id_t id, psa_algorithm_t alg, const uint8_t *digest, size_t len, uint8_t *out,
			   size_t size, size_t *used)
{
	(void)id;
	(void)alg;
	(void)digest;
	(void)len;
	(void)out;
	(void)size;
	(void)used;
	return PSA_ERROR_GENERIC_ERROR;
}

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
	(void)ctx;
	(void)create;
	memset(addr, 0x11, 20);
	return personal ? NU54_VAULT_ABSENT : 0;
}
#endif /* CONFIG_NU54_SPENDING_PROFILE */

/* Extracted verbatim from app/src/device_update.c */
#include "board_boot_health.h"

static void reset_boot_fakes(void)
{
	img_confirmed = false;
	confirm_rc = 0;
	confirm_calls = 0;
	memset(&vault, 0, sizeof(vault));
#if defined(CONFIG_NU54_PILOT_TLS)
	pilot_lock = 0;
	initialized = false;
#endif
#if defined(CONFIG_NU54_SPENDING_PROFILE)
	memset(flash, 0, sizeof(flash));
	fake_key_present = false;
#endif
}

int main(void)
{
	/* 1. Already confirmed image short-circuits to 0 without re-writing flash */
	reset_boot_fakes();
	img_confirmed = true;
	assert(device_update_boot_healthy() == 0);
	assert(confirm_calls == 0);

	/* 2. Vault disabled MUST fail closed without confirming image */
	reset_boot_fakes();
	assert(device_update_boot_healthy() == -1);
	assert(confirm_calls == 0 && !img_confirmed);

#if !defined(CONFIG_NU54_PILOT_TLS) && !defined(CONFIG_NU54_SPENDING_PROFILE)
	/* Non-spending CI release profile: vault enabled confirms cleanly (no pilot/spending link deps!) */
	reset_boot_fakes();
	vault.enabled = true;
	assert(device_update_boot_healthy() == 0);
	assert(confirm_calls == 1 && img_confirmed);

	/* Propagate boot_write_img_confirmed() failure */
	reset_boot_fakes();
	vault.enabled = true;
	confirm_rc = -5;
	assert(device_update_boot_healthy() == -5);
	assert(confirm_calls == 1 && !img_confirmed);
	puts("ok HW-05 non-spending release profile: compiles/links cleanly and confirms when vault enabled");
#endif

#if defined(CONFIG_NU54_PILOT_TLS) && !defined(CONFIG_NU54_SPENDING_PROFILE)
	/* Pilot-only profile: requires vault.enabled AND device_pilot_initialized() */
	reset_boot_fakes();
	vault.enabled = true;
	initialized = false;
	assert(!device_pilot_initialized());
	assert(device_update_boot_healthy() == -1);
	assert(confirm_calls == 0 && !img_confirmed);
	assert(pilot_lock == 0);

	/* Factory-fresh board (generation == 0, no owner) once device_pilot_init() succeeds -> confirms! */
	initialized = true;
	assert(device_pilot_initialized());
	assert(device_update_boot_healthy() == 0);
	assert(confirm_calls == 1 && img_confirmed);
	assert(pilot_lock == 0);
	puts("ok HW-05 pilot-only profile: blocks uninitialized pilot, confirms factory-fresh initialized board");
#endif

#if defined(CONFIG_NU54_PILOT_TLS) && defined(CONFIG_NU54_SPENDING_PROFILE)
	/* Full spending profile: requires vault.enabled && device_pilot_initialized() && device_spending_ready() */
	reset_boot_fakes();
	const nu54_vault_storage io = {NULL, v_read, v_write, v_key};
	assert(nu54_vault_open(&vault, &io) == 0);
	assert(vault.enabled && vault.record.generation == 0);

	/* Before device_spending_init() runs, spending is NOT ready -> MUST reject confirmation! */
	initialized = true;
	assert(!device_spending_ready());
	assert(device_update_boot_healthy() == -1);
	assert(confirm_calls == 0 && !img_confirmed);

	/* Factory-fresh board: device_spending_init() succeeds with no owner -> ready == true, wallet == false */
	assert(device_spending_init() == 0);
	assert(device_spending_ready());
	assert(device_spending_address() == NULL); /* Still factory-fresh without owner! */

	/* Pilot still uninitialized -> MUST reject confirmation! */
	initialized = false;
	assert(device_update_boot_healthy() == -1);
	assert(confirm_calls == 0 && !img_confirmed);

	/* Both pilot initialized AND spending ready on factory-fresh board -> confirms MCUboot image! */
	initialized = true;
	assert(device_update_boot_healthy() == 0);
	assert(confirm_calls == 1 && img_confirmed);

	/* Owned board with missing key -> device_spending_init() fails -> ready == false -> MUST reject! */
	reset_boot_fakes();
	assert(nu54_vault_open(&vault, &io) == 0);
	assert(device_spending_init() == 0);
	assert(device_spending_enroll() == 0);
	const uint8_t owner[32] = {0x42};
	assert(nu54_vault_rebind(&vault, vault.record.generation, owner) == 0);
	fake_key_present = false; /* Simulate lost key / corrupt keystore */
	assert(device_spending_init() == -1);
	assert(!device_spending_ready());
	initialized = true;
	assert(device_update_boot_healthy() == -1);
	assert(confirm_calls == 0 && !img_confirmed);

	/* After device_spending_erase(), ready becomes false -> refuses confirmation until clean reboot! */
	reset_boot_fakes();
	assert(nu54_vault_open(&vault, &io) == 0);
	assert(device_spending_init() == 0);
	assert(device_spending_enroll() == 0);
	assert(nu54_vault_rebind(&vault, vault.record.generation, owner) == 0);
	assert(device_spending_ready());
	assert(device_spending_erase() == 0);
	assert(!device_spending_ready());
	initialized = true;
	assert(device_update_boot_healthy() == -1);
	assert(confirm_calls == 0 && !img_confirmed);

	puts("ok HW-05 spending profile: enforces vault + pilot_initialized + spending_ready (incl. factory-fresh & failure paths)");
#endif
	return 0;
}
