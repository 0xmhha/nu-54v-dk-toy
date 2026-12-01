#include "nu54_bip39.h"

#include <string.h>

#define ROUNDS 2048
#define PASSPHRASE_MAX 64

static void erase(void *data, size_t length)
{
	volatile uint8_t *bytes = data;
	while (length--) *bytes++ = 0;
}

const char *nu54_bip39_word(unsigned index, size_t *length)
{
	if (index >= 2048) return NULL;
	/* A walk over the list: the board looks words up only while it makes a wallet. */
	const char *word = nu54_bip39_english;
	while (index--) word += strlen(word) + 1;
	if (length) *length = strlen(word);
	return word;
}

int nu54_bip39_sentence(const uint8_t *entropy, size_t length, nu54_bip39_sha256 sha256,
			char *out, size_t size, size_t *used)
{
	uint8_t bits[33], digest[32];
	int result = -1;
	if (!entropy || !sha256 || !out || !used || length < 16 || length > 32 || length % 4) return -1;
	/* The checksum is the first length/4 bits of SHA-256(entropy), right after the entropy. */
	if (sha256(entropy, length, digest)) goto done;
	memcpy(bits, entropy, length);
	bits[length] = digest[0];
	const size_t words = (length * 8 + length / 4) / 11;
	size_t at = 0;
	for (size_t i = 0; i < words; ++i) {
		unsigned index = 0;
		for (size_t bit = i * 11; bit < i * 11 + 11; ++bit)
			index = (index << 1) | ((bits[bit / 8] >> (7 - bit % 8)) & 1u);
		size_t word_length;
		const char *word = nu54_bip39_word(index, &word_length);
		index = 0;
		if (at + (i ? 1 : 0) + word_length > size) goto done;
		if (i) out[at++] = ' ';
		memcpy(out + at, word, word_length);
		at += word_length;
	}
	*used = at;
	result = 0;
done:
	erase(bits, sizeof(bits));
	erase(digest, sizeof(digest));
	if (result) erase(out, size);
	return result;
}

int nu54_bip39_seed(const char *passphrase, nu54_bip39_prf prf, void *context,
		    uint8_t seed[NU54_BIP39_SEED_SIZE])
{
	uint8_t salt[8 + PASSPHRASE_MAX + 4], u[64], next[64];
	int result = -1;
	size_t length = passphrase ? strlen(passphrase) : PASSPHRASE_MAX + 1;
	if (!prf || !seed || length > PASSPHRASE_MAX) return -1;
	/* One output block: T1 = U1 ^ ... ^ U2048, U1 = PRF(salt || INT(1)), Un = PRF(Un-1). */
	memcpy(salt, "mnemonic", 8);
	memcpy(salt + 8, passphrase, length);
	memcpy(salt + 8 + length, "\0\0\0\1", 4);
	if (prf(context, salt, 8 + length + 4, u)) goto done;
	memcpy(seed, u, sizeof(u));
	for (unsigned round = 1; round < ROUNDS; ++round) {
		/* Input and output apart: a platform MAC need not accept the same buffer for both. */
		if (prf(context, u, sizeof(u), next)) goto done;
		memcpy(u, next, sizeof(u));
		for (size_t i = 0; i < sizeof(u); ++i) seed[i] ^= u[i];
	}
	result = 0;
done:
	erase(salt, sizeof(salt));
	erase(u, sizeof(u));
	erase(next, sizeof(next));
	if (result) erase(seed, NU54_BIP39_SEED_SIZE);
	return result;
}
