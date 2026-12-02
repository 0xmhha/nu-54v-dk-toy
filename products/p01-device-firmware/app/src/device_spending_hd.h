#ifndef DEVICE_SPENDING_HD_H
#define DEVICE_SPENDING_HD_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "nu54_spend_accounts.h"

/* The spending wallet's seed (CONFIG_NU54_SPENDING_HD). The board makes 32 bytes of entropy with
 * the platform's random generator, turns them into a 24-word BIP-39 sentence and that into the
 * 64-byte seed with an empty passphrase. Only the seed and the count of active accounts are
 * stored; no function hands out the entropy, the words or the seed, and every copy in memory is
 * cleared before the function returns. device_spending.c owns the life cycle (made at the first
 * owner's registration, removed by every reset); the pilot answers the phone's account requests.
 * All callers hold the pilot lock. */

/* 1 without a seed, 0 with the seed and the account list (`address` is StableNet index 0), -1 for a
 * failure or for a list that does not belong to a seed. */
int device_spending_hd_open(uint8_t address[20]);
/* A new seed and a list with StableNet index 0. Fails closed when the random generator fails. */
int device_spending_hd_create(void);
/* Removes the list, the seed and the single key of earlier firmware (PSA key 0x54b2). True when the
 * store reports each of them gone. */
bool device_spending_hd_destroy(void);
/* Asks the store itself whether the seed, the list and the earlier key are all absent. */
bool device_spending_hd_absent(void);
/* Signs with StableNet index 0 after checking that it still has `address`. */
int device_spending_hd_sign(const uint8_t address[20], const uint8_t digest[32], uint8_t signature[64]);

int device_spending_hd_chains(uint8_t out[NU54_SPEND_CHAINS_REPLY_SIZE], uint8_t op);
/* op, count, then one NU54_SPEND_ENTRY_SIZE entry per active account in chain and index order. */
#define DEVICE_SPENDING_HD_ACCOUNTS_MAX (2 + NU54_SPEND_CHAINS * NU54_SPEND_CHAIN_ACCOUNTS * NU54_SPEND_ENTRY_SIZE)
int device_spending_hd_accounts(uint8_t op, uint8_t *out, size_t size, size_t *used);
/* 1 when the account is active, 0 when it is the next one of its chain, -1 otherwise. */
int device_spending_hd_check(uint8_t chain, uint32_t index);
/* Makes the account active (nothing changes when it already is) and returns its entry. */
int device_spending_hd_add(uint8_t chain, uint32_t index, uint8_t entry[NU54_SPEND_ENTRY_SIZE]);
/* The address proof of an active account: its entry and the account key's signature (r, s, v). */
int device_spending_hd_prove(uint8_t chain, uint32_t index, const uint8_t challenge[32],
			     uint8_t entry[NU54_SPEND_ENTRY_SIZE], uint8_t signature[65]);

/* V2 multi-chain / multi-account derivation & signing (never exports seed or private key). */
int device_spending_hd_derive_account(uint8_t chain, uint32_t index, uint8_t public_key[33], uint8_t hash[20]);
int device_spending_hd_sign_account(uint8_t chain, uint32_t index, const uint8_t digest[32],
				    uint8_t public_key[33], uint8_t hash[20], uint8_t signature[64]);
int device_spending_hd_btc_derive(uint32_t branch, uint32_t index, uint8_t public_key[33], uint8_t hash[20]);
int device_spending_hd_btc_sign(uint32_t branch, uint32_t index, const uint8_t expected_pubkey[33],
				const uint8_t digest[32], uint8_t signature[64]);
/* SHA-256 digest of the stored seed (for 0x8d wipe attestation only; never reveals the seed). */
int device_spending_hd_seed_digest(uint8_t digest[32]);

#endif
