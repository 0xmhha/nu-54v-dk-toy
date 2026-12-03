/* File-backed atomic PSA Internal Trusted Storage (flash.bin: tmp + fsync + rename).
 * Supports UIDs 0x5570..0x5577, 0x54b2, 0x54b3, 0x5472, 0x5473, plus fault injection
 * (power_loss_during_wipe, storage_refuse_erase) and redacted read-only inspection.
 */
#include "hal_sim.h"
#include <psa/internal_trusted_storage.h>

#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#define FLASH_MAGIC "N5FL"
#define FLASH_VERSION UINT32_C(1)

typedef struct {
	bool used;
	uint64_t uid;
	size_t size;
	uint32_t flags;
	uint8_t data[HAL_ITS_MAX_DATA_SIZE];
} its_slot_t;

static its_slot_t s_slots[HAL_ITS_MAX_ENTRIES];
static char s_flash_path[PATH_MAX];
static bool s_has_file = false;

/* Fault injection state */
static bool s_fault_refuse_erase = false;
static bool s_fault_power_loss_wipe = false;
static int s_power_loss_cut_after = 0;
static bool s_power_loss_armed_journal_seen = false;
static int s_power_loss_countdown = 0;
static bool s_power_loss_triggered = false;

static void secure_zero(void *p, size_t n)
{
	volatile uint8_t *b = (volatile uint8_t *)p;
	while (n--) *b++ = 0;
}

static void put32le(uint8_t out[4], uint32_t v)
{
	out[0] = (uint8_t)(v & 0xffu);
	out[1] = (uint8_t)((v >> 8) & 0xffu);
	out[2] = (uint8_t)((v >> 16) & 0xffu);
	out[3] = (uint8_t)((v >> 24) & 0xffu);
}

static void put64le(uint8_t out[8], uint64_t v)
{
	for (size_t i = 0; i < 8; ++i) out[i] = (uint8_t)((v >> (i * 8)) & 0xffu);
}

static uint32_t get32le(const uint8_t in[4])
{
	return (uint32_t)in[0] | ((uint32_t)in[1] << 8) | ((uint32_t)in[2] << 16) | ((uint32_t)in[3] << 24);
}

static uint64_t get64le(const uint8_t in[8])
{
	uint64_t v = 0;
	for (size_t i = 0; i < 8; ++i) v |= ((uint64_t)in[i] << (i * 8));
	return v;
}

bool hal_its_is_secret_uid(uint64_t uid)
{
	return uid == HAL_UID_SEED || uid == HAL_UID_LEGACY_KEY || uid == HAL_UID_IDENTITY_KEY ||
	       uid == HAL_UID_PIN_SECRET;
}

static bool is_wipe_secret_uid(uint64_t uid)
{
	return uid == HAL_UID_SEED || uid == HAL_UID_ACCOUNTS || uid == HAL_UID_LEGACY_KEY ||
	       uid == HAL_UID_EVM_RETURN || uid == HAL_UID_BTC_RETURN || uid == HAL_UID_PIN_FAILS ||
	       uid == HAL_UID_PIN_SECRET || uid == HAL_UID_SPEND_ADDR || uid == HAL_UID_SPEND_RESET;
}

static its_slot_t *find_slot(uint64_t uid)
{
	for (size_t i = 0; i < HAL_ITS_MAX_ENTRIES; ++i) {
		if (s_slots[i].used && s_slots[i].uid == uid) return &s_slots[i];
	}
	return NULL;
}

static int write_all(int fd, const uint8_t *buf, size_t len)
{
	size_t off = 0;
	while (off < len) {
		ssize_t w = write(fd, buf + off, len - off);
		if (w < 0) {
			if (errno == EINTR) continue;
			return -1;
		}
		off += (size_t)w;
	}
	return 0;
}

static int read_all(int fd, uint8_t *buf, size_t len)
{
	size_t off = 0;
	while (off < len) {
		ssize_t r = read(fd, buf + off, len - off);
		if (r < 0) {
			if (errno == EINTR) continue;
			return -1;
		}
		if (r == 0) return -1;
		off += (size_t)r;
	}
	return 0;
}

static int persist_flash_atomic(void)
{
	if (!s_has_file) return 0;

	uint32_t count = 0;
	size_t body_len = 12; /* magic(4) + version(4) + count(4) */
	for (size_t i = 0; i < HAL_ITS_MAX_ENTRIES; ++i) {
		if (!s_slots[i].used) continue;
		++count;
		body_len += 16u + s_slots[i].size; /* uid(8) + size(4) + flags(4) + data */
	}

	uint8_t *img = (uint8_t *)malloc(body_len + 32u);
	if (!img) return -1;

	memcpy(img, FLASH_MAGIC, 4);
	put32le(img + 4, FLASH_VERSION);
	put32le(img + 8, count);
	size_t off = 12;
	for (size_t i = 0; i < HAL_ITS_MAX_ENTRIES; ++i) {
		if (!s_slots[i].used) continue;
		put64le(img + off, s_slots[i].uid);
		put32le(img + off + 8, (uint32_t)s_slots[i].size);
		put32le(img + off + 12, s_slots[i].flags);
		off += 16;
		if (s_slots[i].size > 0) {
			memcpy(img + off, s_slots[i].data, s_slots[i].size);
			off += s_slots[i].size;
		}
	}

	if (hal_crypto_sha256(img, body_len, img + body_len) != 0) {
		secure_zero(img, body_len + 32u);
		free(img);
		return -1;
	}

	char tmp_path[PATH_MAX];
	int n = snprintf(tmp_path, sizeof(tmp_path), "%s.tmp.%ld", s_flash_path, (long)getpid());
	if (n <= 0 || (size_t)n >= sizeof(tmp_path)) {
		secure_zero(img, body_len + 32u);
		free(img);
		return -1;
	}

	int fd = open(tmp_path, O_WRONLY | O_CREAT | O_TRUNC, 0600);
	if (fd < 0) {
		secure_zero(img, body_len + 32u);
		free(img);
		return -1;
	}

	int rc = write_all(fd, img, body_len + 32u);
	if (rc == 0 && fsync(fd) != 0) rc = -1;
	if (close(fd) != 0) rc = -1;
	if (rc == 0 && rename(tmp_path, s_flash_path) != 0) rc = -1;
	if (rc != 0) (void)unlink(tmp_path);

	secure_zero(img, body_len + 32u);
	free(img);
	return rc;
}

static int load_flash_from_disk(void)
{
	secure_zero(s_slots, sizeof(s_slots));
	if (!s_has_file) return 0;

	int fd = open(s_flash_path, O_RDONLY);
	if (fd < 0) {
		if (errno == ENOENT) return 0; /* Fresh flash image */
		return -1;
	}

	off_t end = lseek(fd, 0, SEEK_END);
	if (end < 44 || end > (off_t)(HAL_ITS_MAX_ENTRIES * (HAL_ITS_MAX_DATA_SIZE + 32u) + 1024u)) {
		(void)close(fd);
		return -1;
	}
	if (lseek(fd, 0, SEEK_SET) != 0) {
		(void)close(fd);
		return -1;
	}

	size_t file_len = (size_t)end;
	uint8_t *img = (uint8_t *)malloc(file_len);
	if (!img) {
		(void)close(fd);
		return -1;
	}
	int rc = read_all(fd, img, file_len);
	(void)close(fd);
	if (rc != 0) {
		secure_zero(img, file_len);
		free(img);
		return -1;
	}

	size_t body_len = file_len - 32u;
	uint8_t digest[32];
	if (hal_crypto_sha256(img, body_len, digest) != 0 || memcmp(digest, img + body_len, 32) != 0 ||
	    memcmp(img, FLASH_MAGIC, 4) != 0 || get32le(img + 4) != FLASH_VERSION) {
		secure_zero(img, file_len);
		free(img);
		return -1;
	}

	uint32_t count = get32le(img + 8);
	if (count > HAL_ITS_MAX_ENTRIES) {
		secure_zero(img, file_len);
		free(img);
		return -1;
	}

	size_t off = 12;
	for (uint32_t i = 0; i < count; ++i) {
		if (off + 16u > body_len) {
			secure_zero(img, file_len);
			free(img);
			secure_zero(s_slots, sizeof(s_slots));
			return -1;
		}
		uint64_t uid = get64le(img + off);
		uint32_t sz = get32le(img + off + 8);
		uint32_t flags = get32le(img + off + 12);
		off += 16u;
		if (sz > HAL_ITS_MAX_DATA_SIZE || off + sz > body_len) {
			secure_zero(img, file_len);
			free(img);
			secure_zero(s_slots, sizeof(s_slots));
			return -1;
		}
		s_slots[i].used = true;
		s_slots[i].uid = uid;
		s_slots[i].size = sz;
		s_slots[i].flags = flags;
		if (sz > 0) memcpy(s_slots[i].data, img + off, sz);
		off += sz;
	}

	secure_zero(img, file_len);
	free(img);
	return off == body_len ? 0 : -1;
}

int hal_its_open(const char *flash_path)
{
	s_power_loss_armed_journal_seen = false;
	s_power_loss_countdown = 0;
	s_power_loss_triggered = false;

	if (flash_path && flash_path[0] != '\0') {
		size_t len = strlen(flash_path);
		if (len >= sizeof(s_flash_path)) return -1;
		memcpy(s_flash_path, flash_path, len + 1);
		s_has_file = true;
	} else {
		s_flash_path[0] = '\0';
		s_has_file = false;
	}
	return load_flash_from_disk();
}

int hal_its_reload(void)
{
	/* Simulate power cycle: wipe RAM cache and re-read from persisted flash.bin (if file-backed). */
	s_power_loss_armed_journal_seen = false;
	s_power_loss_countdown = 0;
	if (!s_has_file) return 0; /* In-memory flash persists across simulated soft reboot */
	return load_flash_from_disk();
}

void hal_its_close(void)
{
	secure_zero(s_slots, sizeof(s_slots));
	s_has_file = false;
	s_flash_path[0] = '\0';
	s_fault_refuse_erase = false;
	s_fault_power_loss_wipe = false;
	s_power_loss_armed_journal_seen = false;
	s_power_loss_triggered = false;
}

void hal_its_clear_all_for_test(void)
{
	secure_zero(s_slots, sizeof(s_slots));
	if (s_has_file) (void)unlink(s_flash_path);
}

const char *hal_its_path(void)
{
	return s_has_file ? s_flash_path : "";
}

bool hal_its_exists(uint64_t uid)
{
	return find_slot(uid) != NULL;
}

void hal_its_set_fault_refuse_erase(bool enabled)
{
	s_fault_refuse_erase = enabled;
}

bool hal_its_get_fault_refuse_erase(void)
{
	return s_fault_refuse_erase;
}

void hal_its_set_fault_power_loss_wipe(bool enabled, int cut_after_writes)
{
	s_fault_power_loss_wipe = enabled;
	s_power_loss_cut_after = cut_after_writes >= 0 ? cut_after_writes : 0;
	s_power_loss_armed_journal_seen = false;
	s_power_loss_countdown = s_power_loss_cut_after;
	if (!enabled) s_power_loss_triggered = false;
}

bool hal_its_get_fault_power_loss_wipe(void)
{
	return s_fault_power_loss_wipe;
}

bool hal_its_consume_power_loss_triggered(void)
{
	bool v = s_power_loss_triggered;
	s_power_loss_triggered = false;
	return v;
}

void hal_its_reset_power_loss_triggered(void)
{
	s_power_loss_triggered = false;
}

static bool maybe_trigger_power_loss_cut(void)
{
	if (!s_fault_power_loss_wipe || !s_power_loss_armed_journal_seen) return false;
	if (s_power_loss_countdown <= 0) {
		/* One-shot power cut! Leave 0x5575 journal durably on flash.bin and clear fault for next boot. */
		s_fault_power_loss_wipe = false;
		s_power_loss_armed_journal_seen = false;
		s_power_loss_triggered = true;
		return true;
	}
	--s_power_loss_countdown;
	return false;
}

/* ---- PSA ITS API Implementation ---- */

psa_status_t psa_its_get_info(psa_storage_uid_t uid, struct psa_storage_info_t *info)
{
	if (!info || uid == 0) return PSA_ERROR_INVALID_ARGUMENT;
	its_slot_t *s = find_slot(uid);
	if (!s) return PSA_ERROR_DOES_NOT_EXIST;
	info->size = s->size;
	info->flags = s->flags;
	return PSA_SUCCESS;
}

psa_status_t psa_its_get(psa_storage_uid_t uid, size_t offset, size_t size, void *data, size_t *used)
{
	if (uid == 0 || !used || (size > 0 && !data)) return PSA_ERROR_INVALID_ARGUMENT;
	its_slot_t *s = find_slot(uid);
	if (!s) return PSA_ERROR_DOES_NOT_EXIST;
	if (offset > s->size) return PSA_ERROR_INVALID_ARGUMENT;
	size_t avail = s->size - offset;
	size_t n = size < avail ? size : avail;
	if (n > 0) memcpy(data, s->data + offset, n);
	*used = n;
	return PSA_SUCCESS;
}

psa_status_t psa_its_set(psa_storage_uid_t uid, size_t size, const void *data, uint32_t flags)
{
	if (uid == 0 || size > HAL_ITS_MAX_DATA_SIZE || (size > 0 && !data)) {
		return PSA_ERROR_INVALID_ARGUMENT;
	}
	if (s_power_loss_triggered) return HAL_ITS_FAULT_POWER_LOSS_CUT;
	if (uid != HAL_UID_WIPE_JOURNAL && maybe_trigger_power_loss_cut()) {
		return HAL_ITS_FAULT_POWER_LOSS_CUT;
	}

	its_slot_t *s = find_slot(uid);
	if (!s) {
		for (size_t i = 0; i < HAL_ITS_MAX_ENTRIES; ++i) {
			if (!s_slots[i].used) {
				s = &s_slots[i];
				break;
			}
		}
	}
	if (!s) return PSA_ERROR_STORAGE_FAILURE;

	s->used = true;
	s->uid = uid;
	s->size = size;
	s->flags = flags;
	if (size > 0) memcpy(s->data, data, size);

	if (persist_flash_atomic() != 0) return PSA_ERROR_STORAGE_FAILURE;

	/* Arm power-loss cut immediately AFTER 0x5575 journal has been durably persisted! */
	if (uid == HAL_UID_WIPE_JOURNAL && s_fault_power_loss_wipe) {
		s_power_loss_armed_journal_seen = true;
		s_power_loss_countdown = s_power_loss_cut_after;
	}
	return PSA_SUCCESS;
}

psa_status_t psa_its_remove(psa_storage_uid_t uid)
{
	if (uid == 0) return PSA_ERROR_INVALID_ARGUMENT;
	if (s_power_loss_triggered) return HAL_ITS_FAULT_POWER_LOSS_CUT;
	if (uid != HAL_UID_WIPE_JOURNAL && maybe_trigger_power_loss_cut()) {
		return HAL_ITS_FAULT_POWER_LOSS_CUT;
	}
	if (s_fault_refuse_erase && is_wipe_secret_uid(uid)) {
		return PSA_ERROR_STORAGE_FAILURE;
	}
	its_slot_t *s = find_slot(uid);
	if (!s) return PSA_ERROR_DOES_NOT_EXIST;
	secure_zero(s, sizeof(*s));
	if (persist_flash_atomic() != 0) return PSA_ERROR_STORAGE_FAILURE;
	return PSA_SUCCESS;
}

size_t hal_its_inspect(hal_its_entry_info_t *out, size_t max_entries)
{
	size_t written = 0;
	for (size_t i = 0; i < HAL_ITS_MAX_ENTRIES && written < max_entries; ++i) {
		if (!s_slots[i].used) continue;
		hal_its_entry_info_t *e = &out[written++];
		memset(e, 0, sizeof(*e));
		e->uid = s_slots[i].uid;
		e->size = s_slots[i].size;
		e->is_secret = hal_its_is_secret_uid(s_slots[i].uid);
		(void)hal_crypto_sha256(s_slots[i].data, s_slots[i].size, e->sha256);
		if (!e->is_secret) {
			size_t n = s_slots[i].size < sizeof(e->preview) ? s_slots[i].size : sizeof(e->preview);
			memcpy(e->preview, s_slots[i].data, n);
			e->preview_len = n;
		}
	}
	return written;
}
