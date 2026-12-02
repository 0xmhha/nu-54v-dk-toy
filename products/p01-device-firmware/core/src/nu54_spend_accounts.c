#include "nu54_spend_accounts.h"
#include "nu54_keccak.h"
#include "nu54_local_approval.h"
#include "nu54_order.h"
#include "nu54_sig.h"

#include <secp256k1.h>
#include <string.h>

#define HARDENED UINT32_C(0x80000000)
#define RECORD_VERSION 1

static const nu54_spend_chain chains[NU54_SPEND_CHAINS] = {
	{NU54_SPEND_CHAIN_STABLENET, NU54_SPEND_KIND_EVM, 8283, 44, 60, 0},
	{NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA, NU54_SPEND_KIND_EVM, 11155111, 44, 60, 0},
	{NU54_SPEND_CHAIN_BITCOIN_TESTNET, NU54_SPEND_KIND_BITCOIN, 0, 84, 1, 0},
};

static void put32(uint8_t *out, uint32_t value)
{
	for (size_t i = 0; i < 4; ++i) out[i] = (uint8_t)(value >> (24 - 8 * i));
}

static void put64(uint8_t *out, uint64_t value)
{
	for (size_t i = 0; i < 8; ++i) out[i] = (uint8_t)(value >> (56 - 8 * i));
}

const nu54_spend_chain *nu54_spend_chain_get(uint8_t code)
{
	return code >= 1 && code <= NU54_SPEND_CHAINS ? &chains[code - 1] : NULL;
}

int nu54_spend_path(uint8_t code, uint32_t index, uint32_t path[NU54_SPEND_PATH_DEPTH])
{
	const nu54_spend_chain *chain = nu54_spend_chain_get(code);
	if (!chain || !path || index >= NU54_SPEND_CHAIN_ACCOUNTS) return -1;
	path[0] = HARDENED | chain->purpose;
	path[1] = HARDENED | chain->coin;
	path[2] = HARDENED | chain->account;
	path[3] = 0; /* receiving addresses */
	path[4] = index;
	return 0;
}

int nu54_spend_btc_path(uint32_t branch, uint32_t index, uint32_t path[NU54_SPEND_PATH_DEPTH])
{
	const nu54_spend_chain *chain = nu54_spend_chain_get(NU54_SPEND_CHAIN_BITCOIN_TESTNET);
	if (!chain || !path || branch > 1u || index >= NU54_SPEND_CHAIN_ACCOUNTS) return -1;
	path[0] = HARDENED | chain->purpose;
	path[1] = HARDENED | chain->coin;
	path[2] = HARDENED | chain->account;
	path[3] = branch;
	path[4] = index;
	return 0;
}

int nu54_spend_btc_p2wpkh_script(const uint8_t hash[20], uint8_t out[22])
{
	uint8_t any = 0;
	if (!hash || !out) return -1;
	for (size_t i = 0; i < 20; ++i) any |= hash[i];
	if (!any) return -1;
	out[0] = 0x00u;
	out[1] = 0x14u;
	memcpy(out + 2, hash, 20);
	return 0;
}

int nu54_spend_accounts_read(const uint8_t raw[NU54_SPEND_ACCOUNTS_RECORD_SIZE], nu54_spend_accounts *accounts)
{
	if (!raw || !accounts || raw[0] != RECORD_VERSION || !raw[1]) return -1;
	for (size_t i = 0; i < NU54_SPEND_CHAINS; ++i)
		if (raw[1 + i] > NU54_SPEND_CHAIN_ACCOUNTS) return -1;
	memcpy(accounts->counts, raw + 1, NU54_SPEND_CHAINS);
	return 0;
}

void nu54_spend_accounts_write(const nu54_spend_accounts *accounts, uint8_t raw[NU54_SPEND_ACCOUNTS_RECORD_SIZE])
{
	raw[0] = RECORD_VERSION;
	memcpy(raw + 1, accounts->counts, NU54_SPEND_CHAINS);
}

void nu54_spend_accounts_first(nu54_spend_accounts *accounts)
{
	memset(accounts, 0, sizeof(*accounts));
	accounts->counts[NU54_SPEND_CHAIN_STABLENET - 1] = 1;
}

bool nu54_spend_accounts_has(const nu54_spend_accounts *accounts, uint8_t code, uint32_t index)
{
	return accounts && nu54_spend_chain_get(code) && index < accounts->counts[code - 1];
}

int nu54_spend_accounts_add(nu54_spend_accounts *accounts, uint8_t code, uint32_t index)
{
	if (!accounts || !nu54_spend_chain_get(code) || index >= NU54_SPEND_CHAIN_ACCOUNTS) return -1;
	if (index < accounts->counts[code - 1]) return 1;
	if (index != accounts->counts[code - 1]) return -1;
	accounts->counts[code - 1]++;
	return 0;
}

int nu54_spend_evm_address(const uint8_t public_key[33], uint8_t out[20])
{
	secp256k1_pubkey point;
	uint8_t full[65];
	size_t length = sizeof(full);
	if (!public_key || !out || !secp256k1_ec_pubkey_parse(secp256k1_context_static, &point, public_key, 33) ||
	    !secp256k1_ec_pubkey_serialize(secp256k1_context_static, full, &length, &point, SECP256K1_EC_UNCOMPRESSED))
		return -1;
	nu54_address_of_pubkey(full, out);
	return 0;
}

int nu54_spend_account_hash(const nu54_spend_chain *chain, const uint8_t public_key[33],
			    const nu54_spend_hashes *hashes, uint8_t out[20])
{
	if (!chain || !public_key || !out) return -1;
	if (chain->kind == NU54_SPEND_KIND_EVM) return nu54_spend_evm_address(public_key, out);
	uint8_t digest[32];
	if (chain->kind != NU54_SPEND_KIND_BITCOIN || !hashes || !hashes->sha256 || !hashes->ripemd160 ||
	    (public_key[0] != 2 && public_key[0] != 3)) return -1;
	return hashes->sha256(public_key, 33, digest) || hashes->ripemd160(digest, sizeof(digest), out) ? -1 : 0;
}

void nu54_spend_entry(uint8_t code, uint32_t index, const uint8_t public_key[33], const uint8_t hash[20],
		      uint8_t out[NU54_SPEND_ENTRY_SIZE])
{
	out[0] = code;
	put32(out + 1, index);
	memcpy(out + 5, public_key, 33);
	memcpy(out + 38, hash, 20);
}

void nu54_spend_chains_reply(const nu54_spend_accounts *accounts, uint8_t op, uint8_t out[NU54_SPEND_CHAINS_REPLY_SIZE])
{
	out[0] = op;
	out[1] = NU54_SPEND_CHAINS;
	for (size_t i = 0; i < NU54_SPEND_CHAINS; ++i) {
		uint8_t *at = out + 2 + i * NU54_SPEND_CHAIN_INFO_SIZE;
		at[0] = chains[i].code;
		at[1] = chains[i].kind;
		put64(at + 2, chains[i].chain_id);
		put32(at + 10, chains[i].purpose);
		put32(at + 14, chains[i].coin);
		put32(at + 18, chains[i].account);
		at[22] = accounts->counts[i];
		at[23] = NU54_SPEND_CHAIN_ACCOUNTS;
	}
}

int nu54_spend_proof_digest(const nu54_spend_chain *chain, const uint8_t hash[20], const uint8_t challenge[32],
			    nu54_spend_digest sha256, uint8_t digest[32])
{
	static const char hex[] = "0123456789abcdef";
	if (!chain || !hash || !challenge || !digest) return -1;
	if (chain->kind == NU54_SPEND_KIND_EVM) {
		uint8_t preimage[NU54_LOCAL_PREIMAGE_SIZE];
		if (!nu54_account_preimage_on(chain->chain_id, hash, challenge, preimage)) return -1;
		nu54_keccak256(preimage, sizeof(preimage), digest);
		return 0;
	}
	if (chain->kind != NU54_SPEND_KIND_BITCOIN || !sha256) return -1;
	/* "\x18Bitcoin Signed Message:\n", the length as one byte (below 253), the text. */
	uint8_t message[25 + 1 + sizeof(NU54_SPEND_BTC_PROOF_TEXT) - 1 + 64], first[32];
	const size_t text = sizeof(NU54_SPEND_BTC_PROOF_TEXT) - 1;
	uint8_t any = 0;
	for (size_t i = 0; i < 32; ++i) any |= challenge[i];
	if (!any) return -1;
	memcpy(message, "\x18" "Bitcoin Signed Message:\n", 25);
	message[25] = (uint8_t)(text + 64);
	memcpy(message + 26, NU54_SPEND_BTC_PROOF_TEXT, text);
	for (size_t i = 0; i < 32; ++i) {
		message[26 + text + 2 * i] = (uint8_t)hex[challenge[i] >> 4];
		message[26 + text + 2 * i + 1] = (uint8_t)hex[challenge[i] & 15];
	}
	return sha256(message, sizeof(message), first) || sha256(first, sizeof(first), digest) ? -1 : 0;
}

int nu54_spend_proof_statement(uint8_t code, uint32_t index, const uint8_t challenge[32],
			       const uint8_t public_key[33], const uint8_t hash[20], const uint8_t signature[65],
			       uint8_t out[NU54_SPEND_STATEMENT_SIZE])
{
	static const uint8_t domain[24] = "NU54 account address v2";
	uint32_t path[NU54_SPEND_PATH_DEPTH];
	const nu54_spend_chain *chain = nu54_spend_chain_get(code);
	if (!chain || nu54_spend_path(code, index, path) || !challenge || !public_key || !hash || !signature || !out)
		return -1;
	uint8_t *at = out;
	memcpy(at, domain, sizeof(domain));
	at += sizeof(domain);
	memcpy(at, challenge, 32);
	at += 32;
	*at++ = code;
	put64(at, chain->chain_id);
	at += 8;
	for (size_t i = 0; i < NU54_SPEND_PATH_DEPTH; ++i, at += 4) put32(at, path[i]);
	memcpy(at, public_key, 33);
	at += 33;
	memcpy(at, hash, 20);
	at += 20;
	memcpy(at, signature, 65);
	return 0;
}
