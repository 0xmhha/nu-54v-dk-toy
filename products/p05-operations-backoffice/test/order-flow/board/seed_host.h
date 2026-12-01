/* The spending wallet's seed on the host board (CONFIG_NU54_SPENDING_HD, as the shipping image builds).
 * Put in front of device_spending_hd.c by CMakeLists.txt: its PSA calls for random bytes, hashes and
 * HMAC go to seed_host.c, under their own names, so they never meet the stand-ins of board_host.c.
 * The flash is board_host.c's, and so is the single key of earlier firmware that a reset removes. */
#ifndef ORDER_FLOW_SEED_HOST_H
#define ORDER_FLOW_SEED_HOST_H

#include <psa/crypto.h>

#define PSA_ALG_SHA_512 64u
#define PSA_KEY_ID_NULL 0u

psa_status_t seed_import_key(const psa_key_attributes_t *, const uint8_t *, size_t, psa_key_id_t *);
psa_status_t seed_destroy_key(psa_key_id_t);
psa_status_t seed_mac_compute(psa_key_id_t, psa_algorithm_t, const uint8_t *, size_t, uint8_t *, size_t, size_t *);
psa_status_t seed_hash_compute(psa_algorithm_t, const uint8_t *, size_t, uint8_t *, size_t, size_t *);
psa_status_t seed_generate_random(uint8_t *, size_t);

#define psa_import_key seed_import_key
#define psa_destroy_key seed_destroy_key
#define psa_mac_compute seed_mac_compute
#define psa_hash_compute seed_hash_compute
#define psa_generate_random seed_generate_random

#endif
