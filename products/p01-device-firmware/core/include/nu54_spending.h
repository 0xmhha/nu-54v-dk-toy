#ifndef NU54_SPENDING_H
#define NU54_SPENDING_H

#include "nu54_local_approval.h"
#include "nu54_order.h"
#include "../../../../packages/protocol/c/include/nu54_hw_v2.h"

/* Local actions of the spending wallet that need SW1 and the PIN. */
#define NU54_SPEND_SET_RETURN_OP 0x7a  /* op, address: once per wallet, until a reset */
#define NU54_SPEND_RETURN_OP 0x7b      /* op, amount(8), validBefore(8), nonce(32) */
#define NU54_SPEND_RESET_OP 0x7c       /* op */
#define NU54_SPEND_RESET_NONCE_OP 0x7d /* op: one-time value for the operator's reset */
#define NU54_SPEND_OPERATOR_RESET_OP 0x7e /* op, nonce(32), authority signature(64) */
#define NU54_SPEND_STATUS_OP 0x7f      /* op: caps, PIN wait, return address, left today */
/* op: SW1, the old PIN, then the new PIN twice. Refused on a locked board and for a weak new PIN. */
#define NU54_SPEND_PIN_CHANGE_OP 0x8a
/* Accounts of the seed (core/include/nu54_spend_accounts.h). 0x80 and 0x81 are taken by the
 * planned transfer and the time command. */
#define NU54_SPEND_CHAINS_OP 0x82        /* op: supported chains and their active indices */
#define NU54_SPEND_ACCOUNT_ADD_OP 0x83   /* op, chain code, index(4): SW1, no PIN */
#define NU54_SPEND_ACCOUNTS_OP 0x84      /* op: every active account */
#define NU54_SPEND_ACCOUNT_PROOF_OP 0x85 /* op, chain code, index(4), challenge(32) */
#define NU54_SPEND_STATUS_SIZE (1 + 1 + 20 + 20 + 8 + 8 + 4 + 1 + 8)
#define NU54_SPEND_RETURN_MAX_SECONDS 600
#define NU54_SPEND_OPERATOR_STATEMENT_SIZE (24 + 32 + 8 + 32)

typedef struct {
	uint8_t op, address[20], nonce[32], session[16], request[16];
	uint64_t amount, valid_before, generation, expires;
	uint32_t prompt;
	bool pending;
	uint8_t chain;  /* NU54_SPEND_ACCOUNT_ADD_OP, NU54_SPEND_RETURN_V2_OP */
	uint32_t index; /* NU54_SPEND_ACCOUNT_ADD_OP, NU54_SPEND_RETURN_V2_OP */
	/* V2 extensions (0x87 multi-account EIP-3009 return, 0x8b BTC return script) */
	uint64_t chain_id, valid_after;
	uint8_t token[20], amount_u256[32];
	uint8_t token_name[NU54_RETURN_V2_NAME_MAX], token_ver[NU54_RETURN_V2_VER_MAX];
	uint8_t token_name_len, token_ver_len;
	uint8_t btc_script[NU54_BTC_RETURN_SCRIPT_MAX], btc_script_len;
} nu54_spend_action;

/* Parses one request and keeps it until the physical answer. `earliest` bounds the transfer time. */
int nu54_spend_stage(nu54_spend_action *, const nu54_v2_link *, const nu54_v2_request *, uint64_t now,
		     uint64_t earliest, uint64_t generation, uint32_t prompt);
/* True only for the same request in the same session, before it expires. One use. */
bool nu54_spend_consume(nu54_spend_action *, const nu54_v2_link *, uint64_t now, uint64_t generation,
			uint32_t prompt, nu54_spend_action *out);

/* EIP-3009 TransferWithAuthorization of the enrolled token to the stored return address. */
void nu54_spend_return_preimage(const uint8_t token[20], const uint8_t from[20], const uint8_t to[20],
				uint64_t amount, uint64_t valid_before, const uint8_t nonce[32],
				uint8_t out[NU54_LOCAL_PREIMAGE_SIZE]);

/* V2 EIP-3009 TransferWithAuthorization preimage (arbitrary chainId, uint256 value, dynamic token domain). */
int nu54_spend_return_preimage_v2(uint64_t chain_id, const uint8_t token[20], const uint8_t *name, size_t name_len,
				  const uint8_t *version, size_t ver_len, const uint8_t from[20], const uint8_t to[20],
				  const uint8_t amount[32], uint64_t valid_after, uint64_t valid_before,
				  const uint8_t nonce[32], uint8_t out[NU54_LOCAL_PREIMAGE_SIZE]);

/* An approved order can still execute until its authorization ends, so a reset or a return waits.
 * Without trusted time (no grant since boot) or for an unreadable record the board counts from
 * boot, which outlasts NU54_ORDER_MAX_SECONDS. So neither can hold a reset back forever. The
 * caller applies the same count from boot to every record of an earlier start
 * (app/src/device_order.c): a grant kept through a restart brings a clock that may be late. */
#define NU54_SPEND_ORDER_LIFE_MS INT64_C(240000)
bool nu54_spend_order_open(nu54_order_read, void *context, uint64_t earliest, int64_t uptime_ms);

/* The account in a status reply. A board without an owner has no wallet yet and reports twenty
 * zero bytes. With an owner a missing wallet is a failure and is never reported as the zero
 * account: a phone reads zero as "not registered yet". `account` is NULL without a wallet.
 * Returns 0 with `out` written, or -1. */
int nu54_spend_status_account(const uint8_t *account, bool owner_absent, uint8_t out[20]);

void nu54_spend_operator_statement(const uint8_t board[32], uint64_t generation, const uint8_t nonce[32],
				   uint8_t out[NU54_SPEND_OPERATOR_STATEMENT_SIZE]);

#endif
