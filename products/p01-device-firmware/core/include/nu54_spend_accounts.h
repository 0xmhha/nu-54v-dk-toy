#ifndef NU54_SPEND_ACCOUNTS_H
#define NU54_SPEND_ACCOUNTS_H

/* Accounts of the spending wallet: one BIP-39 seed inside the board, one BIP-32/44 path per chain
 * and account index. The phone picks which chains are active and asks the board for more indices;
 * the board keeps only the count per chain and derives the keys from the seed when it needs them.
 *
 *   StableNet test network (EVM 8283)   m/44'/60'/0'/0/i   the order and return wallet is i = 0
 *   Ethereum Sepolia (EVM 11155111)     m/44'/60'/0'/0/i   same keys and addresses as StableNet
 *   Bitcoin testnet (P2WPKH, tb1...)    m/84'/1'/0'/0/i
 *
 * EVM chains share SLIP-44 coin type 60 the way common wallets do, so index i has one address on
 * both: the chain is told apart by the chainId every EVM signature carries, not by the key. */

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

enum {
	NU54_SPEND_CHAIN_STABLENET = 1,
	NU54_SPEND_CHAIN_ETHEREUM_SEPOLIA = 2,
	NU54_SPEND_CHAIN_BITCOIN_TESTNET = 3,
};
enum { NU54_SPEND_KIND_EVM = 1, NU54_SPEND_KIND_BITCOIN = 2 };
#define NU54_SPEND_CHAINS 3
#define NU54_SPEND_CHAIN_ACCOUNTS 8 /* indices 0..7 on each chain */
#define NU54_SPEND_PATH_DEPTH 5

typedef struct {
	uint8_t code, kind;
	uint64_t chain_id; /* EVM chainId; 0 for Bitcoin */
	uint32_t purpose, coin, account; /* the hardened levels of the path, without the hardened bit */
} nu54_spend_chain;

const nu54_spend_chain *nu54_spend_chain_get(uint8_t code); /* NULL for a code the board does not know */
int nu54_spend_path(uint8_t code, uint32_t index, uint32_t path[NU54_SPEND_PATH_DEPTH]);
/* BIP-84 Bitcoin testnet path m/84'/1'/0'/branch/index (branch 0=external, 1=change). */
int nu54_spend_btc_path(uint32_t branch, uint32_t index, uint32_t path[NU54_SPEND_PATH_DEPTH]);
/* Native SegWit v0 P2WPKH scriptPubKey: 0x00 0x14 <20B hash160>. */
int nu54_spend_btc_p2wpkh_script(const uint8_t hash[20], uint8_t out[22]);

/* The stored list: a version byte and the number of active indices per chain, in code order. A
 * wallet always has StableNet index 0, made with the seed. */
#define NU54_SPEND_ACCOUNTS_RECORD_SIZE (1 + NU54_SPEND_CHAINS)
typedef struct {
	uint8_t counts[NU54_SPEND_CHAINS];
} nu54_spend_accounts;
int nu54_spend_accounts_read(const uint8_t raw[NU54_SPEND_ACCOUNTS_RECORD_SIZE], nu54_spend_accounts *);
void nu54_spend_accounts_write(const nu54_spend_accounts *, uint8_t raw[NU54_SPEND_ACCOUNTS_RECORD_SIZE]);
void nu54_spend_accounts_first(nu54_spend_accounts *);
bool nu54_spend_accounts_has(const nu54_spend_accounts *, uint8_t code, uint32_t index);
/* Indices are added in order, so a phone that scans a chain finds no gap: `index` must be the next
 * one. Returns 1 when it is already active (nothing changes), 0 when added, -1 when refused. */
int nu54_spend_accounts_add(nu54_spend_accounts *, uint8_t code, uint32_t index);

typedef int (*nu54_spend_digest)(const uint8_t *, size_t, uint8_t *);
typedef struct {
	nu54_spend_digest sha256;    /* 32-byte output */
	nu54_spend_digest ripemd160; /* 20-byte output */
} nu54_spend_hashes;

/* The 20 bytes that make the address: the EVM address, or HASH160 of the compressed key that is
 * the P2WPKH witness program (the phone writes it as bech32 with "tb"). */
int nu54_spend_account_hash(const nu54_spend_chain *, const uint8_t public_key[33], const nu54_spend_hashes *,
			    uint8_t out[20]);
/* The EVM address of a compressed key. */
int nu54_spend_evm_address(const uint8_t public_key[33], uint8_t out[20]);

/* One account in a reply: chain code, index (4, big endian), compressed key (33), address hash (20). */
#define NU54_SPEND_ENTRY_SIZE (1 + 4 + 33 + 20)
void nu54_spend_entry(uint8_t code, uint32_t index, const uint8_t public_key[33], const uint8_t hash[20],
		      uint8_t out[NU54_SPEND_ENTRY_SIZE]);

/* Supported chains: op, count, then per chain code, kind, chainId (8), purpose (4), coin (4),
 * account (4), active indices (1), most indices (1). */
#define NU54_SPEND_CHAIN_INFO_SIZE 24
#define NU54_SPEND_CHAINS_REPLY_SIZE (2 + NU54_SPEND_CHAINS * NU54_SPEND_CHAIN_INFO_SIZE)
void nu54_spend_chains_reply(const nu54_spend_accounts *, uint8_t op, uint8_t out[NU54_SPEND_CHAINS_REPLY_SIZE]);

/* Address proof of one account: request op, chain code, index (4), challenge (32). */
#define NU54_SPEND_PROOF_REQUEST_SIZE (1 + 1 + 4 + 32)
/* Reply: op, entry, account signature (65: r, s, v = 27 or 28), identity signature (64). */
#define NU54_SPEND_PROOF_REPLY_SIZE (1 + NU54_SPEND_ENTRY_SIZE + 65 + 64)
/* What the account key signs. EVM: the AccountProof of nu54_account_preimage_on with the chain's
 * chainId (for StableNet index 0 the value 0x79 signs). Bitcoin: the "Bitcoin Signed Message"
 * digest of "NU54 account proof v1\n" and the challenge in lower-case hex (BIP-137 verifiers check
 * it with header byte 39 + v - 27 for P2WPKH). */
#define NU54_SPEND_BTC_PROOF_TEXT "NU54 account proof v1\n"
int nu54_spend_proof_digest(const nu54_spend_chain *, const uint8_t hash[20], const uint8_t challenge[32],
			    nu54_spend_digest sha256, uint8_t digest[32]);
/* What the board identity key signs, so the phone can tie the account to a genuine board:
 * "NU54 account address v2" padded to 24, challenge, chain code, chainId (8), path (5 x 4),
 * compressed key, address hash, account signature. */
#define NU54_SPEND_STATEMENT_SIZE (24 + 32 + 1 + 8 + 4 * NU54_SPEND_PATH_DEPTH + 33 + 20 + 65)
int nu54_spend_proof_statement(uint8_t code, uint32_t index, const uint8_t challenge[32],
			       const uint8_t public_key[33], const uint8_t hash[20], const uint8_t signature[65],
			       uint8_t out[NU54_SPEND_STATEMENT_SIZE]);

#endif
