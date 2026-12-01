#ifndef NU54_BIP39_H
#define NU54_BIP39_H

/* BIP-39 mnemonic sentences and their seed. The spending wallet makes the sentence inside the board
 * and keeps only the seed; neither the words nor the seed ever leave it (device_spending_hd.c).
 * Hashing comes from the caller: PSA on the board, OpenSSL in the host tests. */

#include <stddef.h>
#include <stdint.h>

#define NU54_BIP39_SEED_SIZE 64
#define NU54_BIP39_ENGLISH_SIZE 13117 /* 2048 words, each with its NUL, and one closing NUL */
/* The longest sentence: 24 words of at most 8 letters and 23 spaces. */
#define NU54_BIP39_SENTENCE_MAX (24 * 8 + 23)

extern const char nu54_bip39_english[NU54_BIP39_ENGLISH_SIZE];

typedef int (*nu54_bip39_sha256)(const uint8_t *, size_t, uint8_t [32]);
/* HMAC-SHA512 under a key the caller set up beforehand (the sentence), so the board imports it once
 * for all 2048 rounds. */
typedef int (*nu54_bip39_prf)(void *context, const uint8_t *, size_t, uint8_t [64]);

/* The word at `index` (0..2047) and its length, or NULL. */
const char *nu54_bip39_word(unsigned index, size_t *length);

/* The sentence of 16, 20, 24, 28 or 32 bytes of entropy, words separated by one space, without a
 * NUL. Returns 0 with `used` set, or -1. Scrubs its own copies of the indices. */
int nu54_bip39_sentence(const uint8_t *entropy, size_t length, nu54_bip39_sha256 sha256,
			char *out, size_t size, size_t *used);

/* PBKDF2-HMAC-SHA512(sentence, "mnemonic" || passphrase, 2048, 64). `prf` must be keyed with the
 * sentence. The passphrase may be "" and is at most 64 bytes here. */
int nu54_bip39_seed(const char *passphrase, nu54_bip39_prf prf, void *context,
		    uint8_t seed[NU54_BIP39_SEED_SIZE]);

#endif
