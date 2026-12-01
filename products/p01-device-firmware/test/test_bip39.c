/* BIP-39 of the spending wallet against the published English wordlist checksum and the Trezor
 * reference vectors (python-mnemonic vectors.json, passphrase "TREZOR"). The vectors below were
 * also recomputed offline with Python's hashlib PBKDF2 over the same wordlist before they were
 * written here. */
#include "nu54_bip39.h"

#include <openssl/evp.h>
#include <openssl/hmac.h>

#include <assert.h>
#include <stdio.h>
#include <string.h>

static int sha256(const uint8_t *data, size_t length, uint8_t out[32])
{
	unsigned int used = 0;
	return EVP_Digest(data, length, out, &used, EVP_sha256(), NULL) == 1 && used == 32 ? 0 : -1;
}

struct key {const char *bytes; size_t length; unsigned calls;};
static int prf(void *context, const uint8_t *data, size_t length, uint8_t out[64])
{
	struct key *key = context;
	unsigned int used = 0;
	++key->calls;
	return HMAC(EVP_sha512(), key->bytes, (int)key->length, data, length, out, &used) && used == 64 ? 0 : -1;
}

static void from_hex(const char *text, uint8_t *out, size_t length)
{
	assert(strlen(text) == 2 * length);
	for (size_t i = 0; i < length; ++i) {
		unsigned value;
		assert(sscanf(text + 2 * i, "%2x", &value) == 1);
		out[i] = (uint8_t)value;
	}
}

static const struct {const char *entropy, *sentence, *seed;} trezor[] = {
	{"00000000000000000000000000000000",
	 "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about",
	 "c55257c360c07c72029aebc1b53c05ed0362ada38ead3e3e9efa3708e53495531f09a6987599d18264c1e1c92f2cf141630c7a3c4ab7c81b2f001698e7463b04"},
	{"7f7f7f7f7f7f7f7f7f7f7f7f7f7f7f7f",
	 "legal winner thank year wave sausage worth useful legal winner thank yellow",
	 "2e8905819b8723fe2c1d161860e5ee1830318dbf49a83bd451cfb8440c28bd6fa457fe1296106559a3c80937a1c1069be3a3a5bd381ee6260e8d9739fce1f607"},
	{"80808080808080808080808080808080",
	 "letter advice cage absurd amount doctor acoustic avoid letter advice cage above",
	 "d71de856f81a8acc65e6fc851a38d4d7ec216fd0796d0a6827a3ad6ed5511a30fa280f12eb2e47ed2ac03b5c462a0358d18d69fe4f985ec81778c1b370b652a8"},
	{"ffffffffffffffffffffffffffffffff",
	 "zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo wrong",
	 "ac27495480225222079d7be181583751e86f571027b0497b5b5d11218e0a8a13332572917f0f8e5a589620c6f15b11c61dee327651a14c34e18231052e48c069"},
	{"0000000000000000000000000000000000000000000000000000000000000000",
	 "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon "
	 "abandon abandon abandon abandon abandon abandon abandon abandon abandon art",
	 "bda85446c68413707090a52022edd26a1c9462295029f2e60cd7c4f2bbd3097170af7a4d73245cafa9c3cca8d561a7c3de6f5d4a10be8ed2a5e608d68f92fcc8"},
	{"ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff",
	 "zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo vote",
	 "dd48c104698c30cfe2b6142103248622fb7bb0ff692eebb00089b32d22484e1613912f0a5b694407be899ffd31ed3992c456cdf60f5d4564b8ba3f05a69890ad"},
	{"9e885d952ad362caeb4efe34a8e91bd2",
	 "ozone drill grab fiber curtain grace pudding thank cruise elder eight picnic",
	 "274ddc525802f7c828d8ef7ddbcdc5304e87ac3535913611fbbfa986d0c9e5476c91689f9c8a54fd55bd38606aa6a8595ad213d4c9c9f9aca3fb217069a41028"},
};

static void test_wordlist(void)
{
	/* The published file is the words, one per line, each ending in LF. */
	char file[NU54_BIP39_ENGLISH_SIZE];
	uint8_t digest[32], expected[32];
	size_t at = 0, length;
	const char *previous = "";
	for (unsigned i = 0; i < 2048; ++i) {
		const char *word = nu54_bip39_word(i, &length);
		assert(word && length >= 3 && length <= 8 && strcmp(previous, word) < 0);
		assert(i == 0 || strncmp(previous, word, 4)); /* the first four letters tell the words apart */
		memcpy(file + at, word, length);
		at += length;
		file[at++] = '\n';
		previous = word;
	}
	assert(!nu54_bip39_word(2048, &length) && at == NU54_BIP39_ENGLISH_SIZE - 1);
	assert(nu54_bip39_english[NU54_BIP39_ENGLISH_SIZE - 1] == 0 && nu54_bip39_english[NU54_BIP39_ENGLISH_SIZE - 2] == 0);
	assert(!sha256((const uint8_t *)file, at, digest));
	from_hex("2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda", expected, 32);
	assert(!memcmp(digest, expected, 32));
	puts("ok wordlist: 2048 words, published SHA-256");
}

static void test_trezor_vectors(void)
{
	for (size_t i = 0; i < sizeof(trezor) / sizeof(trezor[0]); ++i) {
		uint8_t entropy[32], seed[64], expected[64];
		char sentence[NU54_BIP39_SENTENCE_MAX];
		size_t length, used;
		length = strlen(trezor[i].entropy) / 2;
		from_hex(trezor[i].entropy, entropy, length);
		assert(!nu54_bip39_sentence(entropy, length, sha256, sentence, sizeof(sentence), &used));
		assert(used == strlen(trezor[i].sentence) && !memcmp(sentence, trezor[i].sentence, used));
		struct key key = {sentence, used, 0};
		assert(!nu54_bip39_seed("TREZOR", prf, &key, seed) && key.calls == 2048);
		from_hex(trezor[i].seed, expected, 64);
		assert(!memcmp(seed, expected, 64));
	}
	printf("ok %zu Trezor vectors: sentence and seed\n", sizeof(trezor) / sizeof(trezor[0]));
}

static void test_refusals(void)
{
	uint8_t entropy[32] = {0}, seed[64];
	char sentence[NU54_BIP39_SENTENCE_MAX];
	size_t used = 7;
	/* Only 16, 20, 24, 28 or 32 bytes of entropy. */
	assert(nu54_bip39_sentence(entropy, 15, sha256, sentence, sizeof(sentence), &used));
	assert(nu54_bip39_sentence(entropy, 33, sha256, sentence, sizeof(sentence), &used));
	assert(nu54_bip39_sentence(entropy, 18, sha256, sentence, sizeof(sentence), &used));
	assert(nu54_bip39_sentence(NULL, 16, sha256, sentence, sizeof(sentence), &used) && used == 7);
	/* A buffer too small for the sentence is refused and left cleared. */
	memset(sentence, 'x', sizeof(sentence));
	assert(nu54_bip39_sentence(entropy, 32, sha256, sentence, 100, &used) && used == 7);
	for (size_t i = 0; i < 100; ++i) assert(!sentence[i]);
	assert(!nu54_bip39_sentence(entropy, 32, sha256, sentence, sizeof(sentence), &used));
	/* An overlong passphrase is refused; the board passes "". */
	char longer[66];
	memset(longer, 'p', 65);
	longer[65] = 0;
	struct key key = {sentence, used, 0};
	assert(nu54_bip39_seed(longer, prf, &key, seed) && !key.calls);
	assert(nu54_bip39_seed(NULL, prf, &key, seed));
	puts("ok refusals");
}

int main(void)
{
	test_wordlist();
	test_trezor_vectors();
	test_refusals();
	return 0;
}
