/* PSA Internal Trusted Storage (ITS) API shim for host-native NU-54V-DK C-HAL simulator.
 * Implemented by hal/hal_psa_its.c with atomic flash.bin (tmp + fsync + rename).
 */
#ifndef NU54_SIM_PSA_ITS_H
#define NU54_SIM_PSA_ITS_H

#include "crypto.h"

typedef uint64_t psa_storage_uid_t;

struct psa_storage_info_t {
	size_t size;
	uint32_t flags;
};

#define PSA_STORAGE_FLAG_NONE 0u

psa_status_t psa_its_get_info(psa_storage_uid_t uid, struct psa_storage_info_t *info);
psa_status_t psa_its_get(psa_storage_uid_t uid, size_t offset, size_t size, void *data, size_t *used);
psa_status_t psa_its_set(psa_storage_uid_t uid, size_t size, const void *data, uint32_t flags);
psa_status_t psa_its_remove(psa_storage_uid_t uid);

#endif /* NU54_SIM_PSA_ITS_H */
