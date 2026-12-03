#include "../include/nu54_hw_v2.h"
#include "nu54_keccak.h"
#include "nu54_owner.h"
#include "nu54_spending.h"

#include <string.h>

/* Compile-time proof that V2 opcodes never collide with existing occupied opcodes. */
_Static_assert(NU54_SPEND_RETURN_V2_OP == 0x87u, "0x87 reserved for RETURN_V2");
_Static_assert(NU54_SPEND_RETURN_EVM_OP == 0x88u, "0x88 reserved for RETURN_EVM");
_Static_assert(NU54_SPEND_RETURN_BTC_OP == 0x89u, "0x89 reserved for RETURN_BTC");
_Static_assert(NU54_SPEND_SET_BTC_RETURN_OP == 0x8bu, "0x8b reserved for SET_BTC_RETURN");
_Static_assert(NU54_HW_TELEMETRY_OP == 0x8cu, "0x8c reserved for HW_TELEMETRY");
_Static_assert(NU54_MODE_LIFECYCLE_OP == 0x8du, "0x8d reserved for MODE_LIFECYCLE");
_Static_assert(NU54_SPEND_RETURN_V2_OP != NU54_OWNER_DOCUMENT_OP, "0x86 collision");
_Static_assert(NU54_SPEND_RETURN_BTC_OP != NU54_SPEND_PIN_CHANGE_OP, "0x8a collision");
_Static_assert(NU54_SPEND_SET_BTC_RETURN_OP != NU54_SPEND_PIN_CHANGE_OP, "0x8a collision");
_Static_assert(NU54_RETURN_BTC_HEADER_SIZE + NU54_RETURN_BTC_PSBT_MAX <= NU54_V2_BODY_MAX - 25u,
	       "0x89 BTC PSBT request exceeds transport v2 body ceiling");
_Static_assert(NU54_RETURN_BTC_PSBT_MAX <= NU54_BTC_PSBT_MAX,
	       "0x89 BTC PSBT limit exceeds core PSBT limit");
_Static_assert(NU54_MODE_ATTEST_PREIMAGE_SIZE == 120u, "0x8d v2 attestation preimage must be 120 bytes");

#define EIP712_DOMAIN_TYPE \
	"EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"
#define TRANSFER_WITH_AUTH_TYPE \
	"TransferWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"
#define RECEIVE_WITH_AUTH_TYPE \
	"ReceiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"

static bool is_zero(const uint8_t *data, size_t len)
{
	uint8_t acc = 0;
	for (size_t i = 0; i < len; ++i) acc |= data[i];
	return acc == 0;
}

static uint16_t get16(const uint8_t *in)
{
	return (uint16_t)(((uint16_t)in[0] << 8) | in[1]);
}

static uint32_t get32(const uint8_t *in)
{
	return ((uint32_t)in[0] << 24) | ((uint32_t)in[1] << 16) | ((uint32_t)in[2] << 8) | in[3];
}

static uint64_t get64(const uint8_t *in)
{
	uint64_t v = 0;
	for (size_t i = 0; i < 8; ++i) v = (v << 8) | in[i];
	return v;
}

static void put16(uint8_t *out, uint16_t v)
{
	out[0] = (uint8_t)(v >> 8);
	out[1] = (uint8_t)v;
}

static void put32(uint8_t *out, uint32_t v)
{
	out[0] = (uint8_t)(v >> 24);
	out[1] = (uint8_t)(v >> 16);
	out[2] = (uint8_t)(v >> 8);
	out[3] = (uint8_t)v;
}

static void put64(uint8_t *out, uint64_t v)
{
	for (size_t i = 8; i; --i) {
		out[i - 1] = (uint8_t)v;
		v >>= 8;
	}
}

static void word64(uint8_t word[32], uint64_t v)
{
	memset(word, 0, 24);
	put64(word + 24, v);
}

static void word_address(uint8_t word[32], const uint8_t addr[20])
{
	memset(word, 0, 12);
	memcpy(word + 12, addr, 20);
}

static bool valid_ascii_label(const uint8_t *bytes, size_t len, size_t max_len)
{
	if (!bytes || !len || len > max_len) return false;
	if (bytes[0] < 0x21u || bytes[0] > 0x7eu) return false;
	if (bytes[len - 1] < 0x21u || bytes[len - 1] > 0x7eu) return false;
	for (size_t i = 0; i < len; ++i) {
		if (bytes[i] < 0x20u || bytes[i] > 0x7eu) return false;
	}
	return true;
}

static bool valid_btc_script_len(uint8_t len)
{
	return len == 0u || len == NU54_BTC_RETURN_SCRIPT_P2WPKH || len == NU54_BTC_RETURN_SCRIPT_MAX;
}

/* ---- 0x7f Spending Status V1 (71B / 72B) & V2 (75B) ---- */

int nu54_hw_v2_status_encode(const nu54_hw_v2_status *st, bool extended_v2, uint8_t *out, size_t cap, size_t *written)
{
	if (!st || !out || !written) return -1;
	if (st->evm_return_set == is_zero(st->evm_return_address, 20)) return -1;

	size_t need = NU54_SPEND_STATUS_V1_SIZE;
	if (extended_v2) {
		if (st->device_mode > NU54_DEVICE_MODE_PERSONAL || st->pin_fail_count > NU54_PIN_MAX_FAILURES ||
		    !valid_btc_script_len(st->btc_return_script_len))
			return -1;
		if (st->device_mode != NU54_DEVICE_MODE_FACTORY && is_zero(st->primary_account, 20))
			return -1;
		need = NU54_SPEND_STATUS_V2_SIZE;
	} else if (st->capabilities) {
		if (st->capabilities != NU54_SPEND_CAP_SEND) return -1;
		need = NU54_SPEND_STATUS_V1_CAP_SIZE;
	}
	if (cap < need) return -1;

	out[0] = NU54_SPEND_STATUS_OP;
	out[1] = st->evm_return_set ? 1u : 0u;
	memcpy(out + 2, st->primary_account, 20);
	memcpy(out + 22, st->evm_return_address, 20);
	put64(out + 42, st->per_payment);
	put64(out + 50, st->daily);
	put32(out + 58, st->pin_wait);
	out[62] = st->order_open ? 1u : 0u;
	put64(out + 63, st->left_today);

	if (need == NU54_SPEND_STATUS_V1_CAP_SIZE) {
		out[71] = NU54_SPEND_CAP_SEND;
	} else if (need == NU54_SPEND_STATUS_V2_SIZE) {
		uint8_t caps = (uint8_t)(st->capabilities | NU54_SPEND_CAP_EXTENDED_75);
		if (st->btc_return_script_len > 0) caps |= NU54_SPEND_CAP_BTC_RETURN_SET;
		else caps &= (uint8_t)(~NU54_SPEND_CAP_BTC_RETURN_SET);
		out[71] = caps;
		out[72] = st->device_mode;
		out[73] = st->pin_fail_count;
		out[74] = st->btc_return_script_len;
	}
	*written = need;
	return 0;
}

int nu54_hw_v2_status_decode(const uint8_t *raw, size_t len, nu54_hw_v2_status *out)
{
	if (!raw || !out) return -1;
	if (len != NU54_SPEND_STATUS_V1_SIZE && len != NU54_SPEND_STATUS_V1_CAP_SIZE &&
	    len != NU54_SPEND_STATUS_V2_SIZE)
		return -1;
	if (raw[0] != NU54_SPEND_STATUS_OP || raw[1] > 1u || raw[62] > 1u) return -1;
	if ((raw[1] == 1u) == is_zero(raw + 22, 20)) return -1;

	nu54_hw_v2_status st = {0};
	st.evm_return_set = raw[1] == 1u;
	memcpy(st.primary_account, raw + 2, 20);
	memcpy(st.evm_return_address, raw + 22, 20);
	st.per_payment = get64(raw + 42);
	st.daily = get64(raw + 50);
	st.pin_wait = get32(raw + 58);
	st.order_open = raw[62] == 1u;
	st.left_today = get64(raw + 63);

	if (len == NU54_SPEND_STATUS_V1_CAP_SIZE) {
		if (raw[71] != NU54_SPEND_CAP_SEND) return -1;
		st.capabilities = raw[71];
	} else if (len == NU54_SPEND_STATUS_V2_SIZE) {
		if (!(raw[71] & NU54_SPEND_CAP_EXTENDED_75)) return -1;
		if (raw[72] > NU54_DEVICE_MODE_PERSONAL || raw[73] > NU54_PIN_MAX_FAILURES ||
		    !valid_btc_script_len(raw[74]))
			return -1;
		bool cap_btc_set = (raw[71] & NU54_SPEND_CAP_BTC_RETURN_SET) != 0;
		if (cap_btc_set != (raw[74] > 0u)) return -1;
		if (raw[72] != NU54_DEVICE_MODE_FACTORY && is_zero(st.primary_account, 20)) return -1;
		st.capabilities = raw[71];
		st.device_mode = raw[72];
		st.pin_fail_count = raw[73];
		st.btc_return_script_len = raw[74];
	}
	*out = st;
	return 0;
}

/* ---- 0x87 Multi-Account EIP-3009 Return V2 ---- */

int nu54_hw_v2_return_v2_decode(const uint8_t *raw, size_t len, nu54_hw_v2_return_v2_req *out)
{
	if (!raw || !out || len < NU54_RETURN_V2_HEADER_SIZE || len > NU54_RETURN_V2_REQ_MAX) return -1;
	if (raw[0] != NU54_SPEND_RETURN_V2_OP) return -1;

	uint8_t chain_code = raw[1];
	const nu54_spend_chain *spec = nu54_spend_chain_get(chain_code);
	if (!spec || spec->kind != NU54_SPEND_KIND_EVM) return -1;

	uint32_t account_index = get32(raw + 2);
	uint64_t chain_id = get64(raw + 6);
	if (account_index >= NU54_SPEND_CHAIN_ACCOUNTS || chain_id != spec->chain_id) return -1;

	uint8_t name_len = raw[134];
	uint8_t ver_len = raw[135];
	if (!name_len || name_len > NU54_RETURN_V2_NAME_MAX || !ver_len || ver_len > NU54_RETURN_V2_VER_MAX)
		return -1;
	if (len != NU54_RETURN_V2_HEADER_SIZE + (size_t)name_len + (size_t)ver_len) return -1;

	const uint8_t *token = raw + 14;
	const uint8_t *to = raw + 34;
	const uint8_t *amount = raw + 54;
	uint64_t valid_after = get64(raw + 86);
	uint64_t valid_before = get64(raw + 94);
	const uint8_t *nonce = raw + 102;
	const uint8_t *name = raw + 136;
	const uint8_t *ver = name + name_len;

	if (is_zero(token, 20) || is_zero(to, 20) || is_zero(amount, 32) || is_zero(nonce, 32) ||
	    valid_before <= valid_after || !valid_ascii_label(name, name_len, NU54_RETURN_V2_NAME_MAX) ||
	    !valid_ascii_label(ver, ver_len, NU54_RETURN_V2_VER_MAX))
		return -1;

	nu54_hw_v2_return_v2_req req = {0};
	req.chain_code = chain_code;
	req.account_index = account_index;
	req.chain_id = chain_id;
	memcpy(req.token_contract, token, 20);
	memcpy(req.to_address, to, 20);
	memcpy(req.amount, amount, 32);
	req.valid_after = valid_after;
	req.valid_before = valid_before;
	memcpy(req.nonce, nonce, 32);
	req.name_len = name_len;
	req.ver_len = ver_len;
	memcpy(req.name, name, name_len);
	memcpy(req.version, ver, ver_len);
	*out = req;
	return 0;
}

bool nu54_hw_v2_return_v2_is_vault(const nu54_hw_v2_return_v2_req *req, const uint8_t authorized_return_vault[20],
				   bool vault_set)
{
	return req && vault_set && authorized_return_vault && !is_zero(authorized_return_vault, 20) &&
	       req->chain_code == NU54_SPEND_CHAIN_STABLENET &&
	       memcmp(req->to_address, authorized_return_vault, 20) == 0;
}

int nu54_hw_v2_return_v2_policy_check(const nu54_hw_v2_return_v2_req *req, const nu54_spend_accounts *accounts,
				      const uint8_t registered_evm_return[20], bool evm_return_set,
				      const uint8_t authorized_return_vault[20], bool vault_set, bool pin_locked,
				      uint64_t now, uint64_t earliest)
{
	(void)pin_locked; /* Destination restriction applies both unlocked and locked */
	if (!req || !accounts || !now) return -1;
	const nu54_spend_chain *spec = nu54_spend_chain_get(req->chain_code);
	if (!spec || spec->kind != NU54_SPEND_KIND_EVM || spec->chain_id != req->chain_id) return -1;
	if (!nu54_spend_accounts_has(accounts, req->chain_code, req->account_index)) return -1;
	if (is_zero(req->amount, 32) || is_zero(req->nonce, 32) || is_zero(req->token_contract, 20) ||
	    is_zero(req->to_address, 20))
		return -1;
	if (req->valid_before <= now || req->valid_before <= req->valid_after || req->valid_after > now) return -1;
	if (earliest) {
		if (req->valid_before < earliest || req->valid_before - earliest > NU54_SPEND_RETURN_MAX_SECONDS)
			return -1;
	}

	bool to_matches_vault = nu54_hw_v2_return_v2_is_vault(req, authorized_return_vault, vault_set);
	bool to_matches_registered =
		evm_return_set && registered_evm_return && !is_zero(registered_evm_return, 20) &&
		memcmp(req->to_address, registered_evm_return, 20) == 0;

	if (!to_matches_vault && !to_matches_registered) return -1;
	return 0;
}

int nu54_hw_v2_return_v2_preimage_for(const nu54_hw_v2_return_v2_req *req, const uint8_t from[20],
				      bool is_receive_auth, uint8_t out[NU54_LOCAL_PREIMAGE_SIZE])
{
	if (!req || !from || !out || is_zero(from, 20) || is_zero(req->to_address, 20) ||
	    is_zero(req->token_contract, 20) || is_zero(req->amount, 32) || is_zero(req->nonce, 32) ||
	    !req->name_len || req->name_len > NU54_RETURN_V2_NAME_MAX || !req->ver_len ||
	    req->ver_len > NU54_RETURN_V2_VER_MAX)
		return -1;

	uint8_t fields[224];
	nu54_keccak256((const uint8_t *)EIP712_DOMAIN_TYPE, strlen(EIP712_DOMAIN_TYPE), fields);
	nu54_keccak256(req->name, req->name_len, fields + 32);
	nu54_keccak256(req->version, req->ver_len, fields + 64);
	word64(fields + 96, req->chain_id);
	word_address(fields + 128, req->token_contract);

	out[0] = 0x19;
	out[1] = 0x01;
	nu54_keccak256(fields, 160, out + 2);

	const char *auth_type = is_receive_auth ? RECEIVE_WITH_AUTH_TYPE : TRANSFER_WITH_AUTH_TYPE;
	nu54_keccak256((const uint8_t *)auth_type, strlen(auth_type), fields);
	word_address(fields + 32, from);
	word_address(fields + 64, req->to_address);
	memcpy(fields + 96, req->amount, 32);
	word64(fields + 128, req->valid_after);
	word64(fields + 160, req->valid_before);
	memcpy(fields + 192, req->nonce, 32);
	nu54_keccak256(fields, 224, out + 34);
	return 0;
}

int nu54_hw_v2_return_v2_preimage(const nu54_hw_v2_return_v2_req *req, const uint8_t from[20],
				  uint8_t out[NU54_LOCAL_PREIMAGE_SIZE])
{
	return nu54_hw_v2_return_v2_preimage_for(req, from, false, out);
}

int nu54_hw_v2_return_v2_encode_reply(uint8_t status, const uint8_t sig65[65],
				      uint8_t out[NU54_RETURN_V2_REPLY_SIZE])
{
	if (!sig65 || !out) return -1;
	out[0] = NU54_SPEND_RETURN_V2_OP;
	out[1] = status;
	memcpy(out + 2, sig65, 65);
	return 0;
}

/* ---- 0x88 EVM EIP-1559 Return ---- */

int nu54_hw_v2_return_evm_decode(const uint8_t *raw, size_t len, nu54_hw_v2_return_evm_req *out)
{
	if (!raw || !out || len < NU54_RETURN_EVM_HEADER_SIZE) return -1;
	if (raw[0] != NU54_SPEND_RETURN_EVM_OP) return -1;
	uint8_t chain_code = raw[1];
	const nu54_spend_chain *spec = nu54_spend_chain_get(chain_code);
	if (!spec || spec->kind != NU54_SPEND_KIND_EVM) return -1;
	uint32_t account_index = get32(raw + 2);
	uint16_t rlp_len = get16(raw + 6);
	if (account_index >= NU54_SPEND_CHAIN_ACCOUNTS || !rlp_len || rlp_len > NU54_RETURN_EVM_RLP_MAX ||
	    len != NU54_RETURN_EVM_HEADER_SIZE + (size_t)rlp_len)
		return -1;
	out->chain_code = chain_code;
	out->account_index = account_index;
	out->rlp_len = rlp_len;
	out->rlp = raw + NU54_RETURN_EVM_HEADER_SIZE;
	return 0;
}

int nu54_hw_v2_validate_evm_return(const nu54_hw_v2_return_evm_req *req, const nu54_spend_accounts *accounts,
				   const uint8_t registered_evm_return[20], bool evm_return_set,
				   const uint8_t *token_contract_or_null, uint64_t total_fee_limit,
				   nu54_evm_intent *intent)
{
	if (!req || !accounts || !intent || !evm_return_set || !registered_evm_return ||
	    is_zero(registered_evm_return, 20) || !req->rlp || !req->rlp_len)
		return -1;
	const nu54_spend_chain *spec = nu54_spend_chain_get(req->chain_code);
	if (!spec || spec->kind != NU54_SPEND_KIND_EVM) return -1;
	if (!nu54_spend_accounts_has(accounts, req->chain_code, req->account_index)) return -1;

	nu54_evm_policy policy = {.chain = spec->chain_id, .total_fee_limit = total_fee_limit, .l1_fee_bound = 0,
				  .revoke_allowance = false};
	if (token_contract_or_null) memcpy(policy.token, token_contract_or_null, 20);

	if (nu54_evm_decode(req->rlp, req->rlp_len, &policy, intent) != 0) return -1;
	if (memcmp(intent->recipient, registered_evm_return, 20) != 0) return -1;
	return 0;
}

int nu54_hw_v2_return_evm_encode_reply(const uint8_t *signed_tx, size_t signed_len, uint8_t *out, size_t cap,
				       size_t *written)
{
	if (!signed_tx || !out || !written || !signed_len || signed_len > NU54_RETURN_EVM_SIGNED_MAX ||
	    cap < NU54_RETURN_EVM_REPLY_HEADER_SIZE + signed_len)
		return -1;
	out[0] = NU54_SPEND_RETURN_EVM_OP;
	put16(out + 1, (uint16_t)signed_len);
	memcpy(out + 3, signed_tx, signed_len);
	*written = NU54_RETURN_EVM_REPLY_HEADER_SIZE + signed_len;
	return 0;
}

/* ---- 0x8b BTC Return Script Registration & Query ---- */

bool nu54_hw_v2_btc_script_valid(const uint8_t *script, size_t len)
{
	if (!script) return false;
	/* P2WPKH: 0x00 0x14 <20B> */
	if (len == NU54_BTC_RETURN_SCRIPT_P2WPKH) {
		return script[0] == 0x00u && script[1] == 0x14u && !is_zero(script + 2, 20);
	}
	/* P2WSH: 0x00 0x20 <32B> or P2TR: 0x51 0x20 <32B> */
	if (len == NU54_BTC_RETURN_SCRIPT_MAX) {
		return (script[0] == 0x00u || script[0] == 0x51u) && script[1] == 0x20u && !is_zero(script + 2, 32);
	}
	return false;
}

int nu54_hw_v2_btc_return_decode(const uint8_t *raw, size_t len, nu54_hw_v2_btc_return_req *out)
{
	if (!raw || !out || len < NU54_BTC_RETURN_HEADER) return -1;
	if (raw[0] != NU54_SPEND_SET_BTC_RETURN_OP) return -1;
	uint8_t action = raw[1];
	uint8_t script_len = raw[2];
	nu54_hw_v2_btc_return_req req = {0};
	req.action = action;
	req.script_len = script_len;
	if (action == NU54_BTC_RETURN_QUERY) {
		if (script_len != 0u || len != NU54_BTC_RETURN_HEADER) return -1;
	} else if (action == NU54_BTC_RETURN_SET) {
		if (len != NU54_BTC_RETURN_HEADER + (size_t)script_len ||
		    !nu54_hw_v2_btc_script_valid(raw + NU54_BTC_RETURN_HEADER, script_len))
			return -1;
		memcpy(req.script, raw + NU54_BTC_RETURN_HEADER, script_len);
	} else {
		return -1;
	}
	*out = req;
	return 0;
}

int nu54_hw_v2_btc_return_encode_reply(bool is_set, const uint8_t *script, uint8_t script_len, uint8_t *out,
				       size_t cap, size_t *written)
{
	if (!out || !written) return -1;
	if (is_set) {
		if (!script || !nu54_hw_v2_btc_script_valid(script, script_len)) return -1;
		if (cap < NU54_BTC_RETURN_HEADER + (size_t)script_len) return -1;
		out[0] = NU54_SPEND_SET_BTC_RETURN_OP;
		out[1] = 1u;
		out[2] = script_len;
		memcpy(out + 3, script, script_len);
		*written = NU54_BTC_RETURN_HEADER + (size_t)script_len;
		return 0;
	}
	if (cap < NU54_BTC_RETURN_HEADER) return -1;
	out[0] = NU54_SPEND_SET_BTC_RETURN_OP;
	out[1] = 0u;
	out[2] = 0u;
	*written = NU54_BTC_RETURN_HEADER;
	return 0;
}

/* ---- 0x89 BTC PSBT Return ---- */

int nu54_hw_v2_return_btc_decode(const uint8_t *raw, size_t len, nu54_hw_v2_return_btc_req *out)
{
	if (!raw || !out || len < NU54_RETURN_BTC_HEADER_SIZE) return -1;
	if (raw[0] != NU54_SPEND_RETURN_BTC_OP) return -1;
	uint8_t chain_code = raw[1];
	const nu54_spend_chain *spec = nu54_spend_chain_get(chain_code);
	if (!spec || spec->kind != NU54_SPEND_KIND_BITCOIN) return -1;
	uint32_t account_index = get32(raw + 2);
	uint16_t psbt_len = get16(raw + 6);
	if (account_index >= NU54_SPEND_CHAIN_ACCOUNTS || !psbt_len || psbt_len > NU54_RETURN_BTC_PSBT_MAX ||
	    len != NU54_RETURN_BTC_HEADER_SIZE + (size_t)psbt_len)
		return -1;
	out->chain_code = chain_code;
	out->account_index = account_index;
	out->psbt_len = psbt_len;
	out->psbt = raw + NU54_RETURN_BTC_HEADER_SIZE;
	return 0;
}

int nu54_hw_v2_validate_btc_return(const nu54_hw_v2_return_btc_req *req, const nu54_spend_accounts *accounts,
				   const uint8_t *registered_btc_script, uint8_t registered_btc_script_len,
				   const nu54_btc_policy *btc_policy, nu54_btc_intent *intent)
{
	if (!req || !accounts || !btc_policy || !intent || !req->psbt || !req->psbt_len) return -1;
	if (req->chain_code != NU54_SPEND_CHAIN_BITCOIN_TESTNET) return -1;
	if (!nu54_spend_accounts_has(accounts, NU54_SPEND_CHAIN_BITCOIN_TESTNET, req->account_index)) return -1;
	if (!registered_btc_script || !nu54_hw_v2_btc_script_valid(registered_btc_script, registered_btc_script_len))
		return -1;
	if (nu54_btc_review(req->psbt, req->psbt_len, btc_policy, intent) != 0) return -1;

	/* Inputs must spend from the requested receiving account (or derived change of same wallet). */
	for (uint8_t i = 0; i < intent->input_count; ++i) {
		const nu54_btc_input *in = &intent->inputs[i];
		if (in->branch == 0u) {
			if (in->index != req->account_index) return -1;
		} else if (in->branch == 1u) {
			if (in->index >= NU54_SPEND_CHAIN_ACCOUNTS) return -1;
		} else {
			return -1;
		}
	}

	/* Every output must be either the registered BTC return script OR verified BIP-84 change. */
	uint8_t return_outputs = 0;
	for (uint8_t i = 0; i < intent->output_count; ++i) {
		const nu54_btc_output *out = &intent->outputs[i];
		if (out->change) continue;
		if (out->length != registered_btc_script_len ||
		    memcmp(out->script, registered_btc_script, registered_btc_script_len) != 0) {
			return -1;
		}
		++return_outputs;
	}
	return return_outputs >= 1u ? 0 : -1;
}

int nu54_hw_v2_return_btc_encode_reply(const uint8_t *signed_tx, size_t tx_len, uint8_t *out, size_t cap,
				       size_t *written)
{
	if (!signed_tx || !out || !written || !tx_len || tx_len > NU54_RETURN_BTC_SIGNED_MAX ||
	    cap < NU54_RETURN_BTC_REPLY_HEADER_SIZE + tx_len)
		return -1;
	out[0] = NU54_SPEND_RETURN_BTC_OP;
	put16(out + 1, (uint16_t)tx_len);
	memcpy(out + 3, signed_tx, tx_len);
	*written = NU54_RETURN_BTC_REPLY_HEADER_SIZE + tx_len;
	return 0;
}

/* ---- 0x8c 24-Byte Fixed Hardware Telemetry ---- */

int nu54_hw_v2_telemetry_req_decode(const uint8_t *raw, size_t len, uint8_t *sub_op)
{
	if (!raw || !sub_op || len != NU54_HW_TELEMETRY_REQ_SIZE) return -1;
	if (raw[0] != NU54_HW_TELEMETRY_OP || raw[1] > NU54_HW_TELEMETRY_UNSUBSCRIBE) return -1;
	*sub_op = raw[1];
	return 0;
}

int nu54_hw_v2_telemetry_encode(const nu54_hw_v2_telemetry *t, uint8_t out[NU54_HW_TELEMETRY_SIZE])
{
	if (!t || !out) return -1;
	if (t->device_mode > NU54_DEVICE_MODE_PERSONAL || (t->sw_raw_mask & ~NU54_SW_MASK_ALL) ||
	    (t->sw_debounced_mask & ~NU54_SW_MASK_ALL) || (t->sw_chord_mask & ~NU54_SW_MASK_ALL) ||
	    (t->led_active_mask & ~NU54_LED_MASK_ALL) || t->led_pattern_id > NU54_LED_PAT_MAX ||
	    t->pin_fail_count > NU54_PIN_MAX_FAILURES || t->pin_locked_state > NU54_PIN_STATE_LOCKED_RETURNED ||
	    t->progress_pct > 100u)
		return -1;
	out[0] = NU54_HW_TELEMETRY_OP;
	out[1] = t->device_mode;
	out[2] = t->sw_raw_mask;
	out[3] = t->sw_debounced_mask;
	out[4] = t->sw_chord_mask;
	put16(out + 5, t->last_hold_ms);
	out[7] = t->led_active_mask;
	out[8] = t->led_pattern_id;
	out[9] = t->situation_id;
	out[10] = t->pin_fail_count;
	out[11] = t->pin_locked_state;
	put16(out + 12, t->pin_wait_rem_sec);
	out[14] = t->ble_epoch;
	out[15] = t->progress_pct;
	put64(out + 16, t->uptime_ms);
	return 0;
}

int nu54_hw_v2_telemetry_decode(const uint8_t raw[NU54_HW_TELEMETRY_SIZE], nu54_hw_v2_telemetry *out)
{
	if (!raw || !out) return -1;
	if (raw[0] != NU54_HW_TELEMETRY_OP || raw[1] > NU54_DEVICE_MODE_PERSONAL ||
	    (raw[2] & ~NU54_SW_MASK_ALL) || (raw[3] & ~NU54_SW_MASK_ALL) || (raw[4] & ~NU54_SW_MASK_ALL) ||
	    (raw[7] & ~NU54_LED_MASK_ALL) || raw[8] > NU54_LED_PAT_MAX || raw[10] > NU54_PIN_MAX_FAILURES ||
	    raw[11] > NU54_PIN_STATE_LOCKED_RETURNED || raw[15] > 100u)
		return -1;
	out->device_mode = raw[1];
	out->sw_raw_mask = raw[2];
	out->sw_debounced_mask = raw[3];
	out->sw_chord_mask = raw[4];
	out->last_hold_ms = get16(raw + 5);
	out->led_active_mask = raw[7];
	out->led_pattern_id = raw[8];
	out->situation_id = raw[9];
	out->pin_fail_count = raw[10];
	out->pin_locked_state = raw[11];
	out->pin_wait_rem_sec = get16(raw + 12);
	out->ble_epoch = raw[14];
	out->progress_pct = raw[15];
	out->uptime_ms = get64(raw + 16);
	return 0;
}

/* ---- 0x8d Mode Lifecycle & Crash-Safe Zeroization ---- */

int nu54_hw_v2_wipe_journal_encode(const nu54_hw_v2_wipe_journal *j, uint8_t out[NU54_WIPE_JOURNAL_SIZE])
{
	if (!j || !out || j->pending > 1u || j->prev_mode > NU54_DEVICE_MODE_PERSONAL) return -1;
	put32(out, NU54_WIPE_JOURNAL_MAGIC);
	out[4] = j->pending;
	out[5] = j->prev_mode;
	out[6] = 0;
	out[7] = 0;
	memcpy(out + 8, j->prev_seed_hash, 32);
	put64(out + 40, j->rental_gen);
	memcpy(out + 48, j->wipe_nonce, 32);
	return 0;
}

int nu54_hw_v2_wipe_journal_decode(const uint8_t raw[NU54_WIPE_JOURNAL_SIZE], nu54_hw_v2_wipe_journal *out)
{
	if (!raw || !out) return -1;
	if (get32(raw) != NU54_WIPE_JOURNAL_MAGIC || raw[4] > 1u || raw[5] > NU54_DEVICE_MODE_PERSONAL ||
	    raw[6] != 0u || raw[7] != 0u)
		return -1;
	out->pending = raw[4];
	out->prev_mode = raw[5];
	memcpy(out->prev_seed_hash, raw + 8, 32);
	out->rental_gen = get64(raw + 40);
	memcpy(out->wipe_nonce, raw + 48, 32);
	return 0;
}

int nu54_hw_v2_mode_req_decode(const uint8_t *raw, size_t len, nu54_hw_v2_mode_req *out)
{
	if (!raw || !out || len < 2u || raw[0] != NU54_MODE_LIFECYCLE_OP) return -1;
	nu54_hw_v2_mode_req req = {0};
	req.sub_op = raw[1];
	switch (req.sub_op) {
	case NU54_MODE_SUBOP_GET_ATTESTATION:
		if (len != 34u || is_zero(raw + 2, 32)) return -1;
		memcpy(req.nonce, raw + 2, 32);
		req.has_nonce = true;
		break;
	case NU54_MODE_SUBOP_ENTER_PERSONAL_OWNER:
		if (len != 34u || is_zero(raw + 2, 32)) return -1;
		memcpy(req.owner_hash, raw + 2, 32);
		req.has_owner_hash = true;
		break;
	case NU54_MODE_SUBOP_ENTER_RENTAL_PROV:
		if (len != 2u + NU54_MODE_RENTAL_PROV_PAYLOAD_SIZE) return -1;
		req.rental_gen = get64(raw + 2);
		if (!req.rental_gen) return -1;
		memcpy(req.signature, raw + 10, 64);
		break;
	case NU54_MODE_SUBOP_ZEROIZE_FACTORY:
		if (len == 2u + NU54_MODE_ZEROIZE_OWNER_SIZE) {
			if (is_zero(raw + 2, 32)) return -1;
			memcpy(req.nonce, raw + 2, 32);
			req.has_nonce = true;
			req.has_op_sig = false;
		} else if (len == 2u + NU54_MODE_ZEROIZE_PAYLOAD_SIZE) {
			if (is_zero(raw + 2, 32)) return -1;
			memcpy(req.nonce, raw + 2, 32);
			req.has_nonce = true;
			memcpy(req.signature, raw + 34, 64);
			req.has_op_sig = true;
		} else {
			return -1;
		}
		break;
	default:
		return -1;
	}
	*out = req;
	return 0;
}

int nu54_hw_v2_mode_rental_statement(const uint8_t hw_uid[16], uint64_t rental_gen, uint8_t out[48])
{
	static const uint8_t domain[24] = "NU54 rental prov v2";
	if (!hw_uid || !out || !rental_gen) return -1;
	memcpy(out, domain, 24);
	memcpy(out + 24, hw_uid, 16);
	put64(out + 40, rental_gen);
	return 0;
}

int nu54_hw_v2_mode_wipe_statement(const uint8_t hw_uid[16], uint64_t rental_gen, const uint8_t wipe_nonce[32],
				   uint8_t out[80])
{
	static const uint8_t domain[24] = "NU54 factory wipe v2";
	if (!hw_uid || !wipe_nonce || !out || is_zero(wipe_nonce, 32)) return -1;
	memcpy(out, domain, 24);
	memcpy(out + 24, hw_uid, 16);
	put64(out + 40, rental_gen);
	memcpy(out + 48, wipe_nonce, 32);
	return 0;
}

int nu54_hw_v2_mode_rental_challenge_input(uint64_t rental_gen, const uint8_t operator_pub[32],
					   uint8_t out[NU54_MODE_RENTAL_CHAL_INPUT_SIZE])
{
	if (!rental_gen || !operator_pub || !out || is_zero(operator_pub, 32)) return -1;
	memcpy(out, NU54_MODE_RENTAL_CHAL_DOMAIN, NU54_MODE_RENTAL_CHAL_DOMAIN_LEN);
	put64(out + NU54_MODE_RENTAL_CHAL_DOMAIN_LEN, rental_gen);
	memcpy(out + NU54_MODE_RENTAL_CHAL_DOMAIN_LEN + 8u, operator_pub, 32);
	return 0;
}

int nu54_hw_v2_mode_rental_wipe_input(const uint8_t hw_uid[16], uint64_t rental_gen, const uint8_t wipe_nonce[32],
				      uint8_t out[NU54_MODE_RENTAL_WIPE_INPUT_SIZE])
{
	if (!hw_uid || !wipe_nonce || !out || is_zero(wipe_nonce, 32)) return -1;
	memcpy(out, NU54_MODE_RENTAL_WIPE_DOMAIN, NU54_MODE_RENTAL_WIPE_DOMAIN_SIZE);
	memcpy(out + NU54_MODE_RENTAL_WIPE_DOMAIN_SIZE, hw_uid, 16);
	put64(out + NU54_MODE_RENTAL_WIPE_DOMAIN_SIZE + 16u, rental_gen);
	memcpy(out + NU54_MODE_RENTAL_WIPE_DOMAIN_SIZE + 24u, wipe_nonce, 32);
	return 0;
}

int nu54_hw_v2_mode_attest_body(uint8_t sub_op, const nu54_hw_v2_mode_state *st,
				uint8_t out[NU54_MODE_ATTEST_BODY_SIZE])
{
	if (!st || !out || sub_op < NU54_MODE_SUBOP_GET_ATTESTATION || sub_op > NU54_MODE_SUBOP_ZEROIZE_FACTORY ||
	    st->device_mode > NU54_DEVICE_MODE_PERSONAL || st->zeroized_flag > 1u)
		return -1;
	out[0] = NU54_MODE_LIFECYCLE_OP;
	out[1] = sub_op;
	out[2] = st->device_mode;
	out[3] = st->zeroized_flag;
	memcpy(out + 4, st->hw_uid, 16);
	memcpy(out + 20, st->prev_seed_digest, 32);
	put64(out + 52, st->rental_gen);
	put32(out + 60, st->fw_version);
	return 0;
}

int nu54_hw_v2_mode_attest_preimage_v2(const uint8_t body[NU54_MODE_ATTEST_BODY_SIZE],
				       const uint8_t challenge_hash[NU54_MODE_ATTEST_CHALLENGE_SIZE],
				       uint8_t out[NU54_MODE_ATTEST_PREIMAGE_SIZE])
{
	static const uint8_t domain[NU54_MODE_ATTEST_DOMAIN_SIZE] = NU54_MODE_ATTEST_DOMAIN;
	if (!body || !challenge_hash || !out || is_zero(challenge_hash, NU54_MODE_ATTEST_CHALLENGE_SIZE)) return -1;
	memcpy(out, domain, NU54_MODE_ATTEST_DOMAIN_SIZE);
	memcpy(out + NU54_MODE_ATTEST_DOMAIN_SIZE, challenge_hash, NU54_MODE_ATTEST_CHALLENGE_SIZE);
	memcpy(out + NU54_MODE_ATTEST_DOMAIN_SIZE + NU54_MODE_ATTEST_CHALLENGE_SIZE, body, NU54_MODE_ATTEST_BODY_SIZE);
	return 0;
}

int nu54_hw_v2_mode_attest_encode(uint8_t sub_op, const nu54_hw_v2_mode_state *st,
				  const uint8_t challenge_hash[NU54_MODE_ATTEST_CHALLENGE_SIZE],
				  nu54_hw_v2_sign_fn sign_fn, void *sign_ctx, uint8_t out[NU54_MODE_ATTEST_SIZE])
{
	uint8_t preimage[NU54_MODE_ATTEST_PREIMAGE_SIZE];
	if (!st || !challenge_hash || !sign_fn || !out) return -1;
	if (nu54_hw_v2_mode_attest_body(sub_op, st, out) != 0) return -1;
	if (nu54_hw_v2_mode_attest_preimage_v2(out, challenge_hash, preimage) != 0) return -1;
	if (sign_fn(sign_ctx, preimage, sizeof(preimage), out + NU54_MODE_ATTEST_BODY_SIZE) != 0) return -1;
	return 0;
}

int nu54_hw_v2_mode_attest_decode(const uint8_t raw[NU54_MODE_ATTEST_SIZE], uint8_t *sub_op,
				  nu54_hw_v2_mode_state *st, uint8_t sig64[NU54_MODE_ATTEST_SIG_SIZE])
{
	if (!raw || !sub_op || !st || !sig64) return -1;
	if (raw[0] != NU54_MODE_LIFECYCLE_OP || raw[1] < NU54_MODE_SUBOP_GET_ATTESTATION ||
	    raw[1] > NU54_MODE_SUBOP_ZEROIZE_FACTORY || raw[2] > NU54_DEVICE_MODE_PERSONAL || raw[3] > 1u)
		return -1;
	*sub_op = raw[1];
	st->device_mode = raw[2];
	st->zeroized_flag = raw[3];
	memcpy(st->hw_uid, raw + 4, 16);
	memcpy(st->prev_seed_digest, raw + 20, 32);
	st->rental_gen = get64(raw + 52);
	st->fw_version = get32(raw + 60);
	memcpy(sig64, raw + NU54_MODE_ATTEST_BODY_SIZE, NU54_MODE_ATTEST_SIG_SIZE);
	return 0;
}

static int execute_wipe_steps(nu54_hw_v2_mode_state *state, const nu54_hw_v2_wipe_journal *j,
			      const nu54_hw_v2_wipe_ops *ops)
{
	/* Run every removal even if an earlier one fails, then verify nothing remains. */
	int rc = 0;
	if (ops->remove_seed && ops->remove_seed(ops->ctx)) rc = -1;
	if (ops->remove_accounts && ops->remove_accounts(ops->ctx)) rc = -1;
	if (ops->remove_legacy_key && ops->remove_legacy_key(ops->ctx)) rc = -1;
	if (ops->remove_evm_return && ops->remove_evm_return(ops->ctx)) rc = -1;
	if (ops->remove_btc_return && ops->remove_btc_return(ops->ctx)) rc = -1;
	if (ops->remove_pin && ops->remove_pin(ops->ctx)) rc = -1;
	if (ops->zeroize_ram) ops->zeroize_ram(ops->ctx);
	if (rc != 0 || !ops->verify_all_absent || !ops->verify_all_absent(ops->ctx)) return -1;

	state->device_mode = NU54_DEVICE_MODE_FACTORY;
	state->zeroized_flag = 1u;
	memcpy(state->prev_seed_digest, j->prev_seed_hash, 32);
	if (j->rental_gen > state->rental_gen) state->rental_gen = j->rental_gen;
	if (ops->save_mode_state && ops->save_mode_state(ops->ctx, state)) return -1;
	if (ops->remove_journal && ops->remove_journal(ops->ctx)) return -1;
	return 0;
}

int nu54_hw_v2_boot_check(nu54_hw_v2_mode_state *state, const nu54_hw_v2_wipe_ops *ops)
{
	if (!state || !ops || !ops->read_journal) return -1;
	uint8_t raw[NU54_WIPE_JOURNAL_SIZE];
	int found = ops->read_journal(ops->ctx, raw);
	if (found == 1) return 0; /* No pending wipe journal */
	if (found < 0) return -1;
	nu54_hw_v2_wipe_journal j;
	if (nu54_hw_v2_wipe_journal_decode(raw, &j) != 0) return -1;
	if (!j.pending) {
		if (ops->remove_journal && ops->remove_journal(ops->ctx)) return -1;
		return 0;
	}
	/* Interrupted zeroization detected: finish wipe before enabling BLE or signing. */
	return execute_wipe_steps(state, &j, ops) == 0 ? 1 : -1;
}

int nu54_hw_v2_enter_personal(nu54_hw_v2_mode_state *state, bool sw1_approved,
			      int (*save_mode)(void *, const nu54_hw_v2_mode_state *), void *ctx)
{
	if (!state || !sw1_approved || state->device_mode != NU54_DEVICE_MODE_FACTORY) return -1;
	nu54_hw_v2_mode_state next = *state;
	next.device_mode = NU54_DEVICE_MODE_PERSONAL;
	next.zeroized_flag = 0u;
	if (save_mode && save_mode(ctx, &next) != 0) return -1;
	*state = next;
	return 0;
}

int nu54_hw_v2_enter_rental(nu54_hw_v2_mode_state *state, uint64_t rental_gen, const uint8_t operator_sig[64],
			    nu54_hw_v2_verify_fn verify_operator, void *verify_ctx,
			    int (*save_mode)(void *, const nu54_hw_v2_mode_state *), void *save_ctx)
{
	if (!state || !operator_sig || !verify_operator || state->device_mode != NU54_DEVICE_MODE_FACTORY ||
	    !rental_gen || rental_gen <= state->rental_gen)
		return -1;
	uint8_t stmt[48];
	if (nu54_hw_v2_mode_rental_statement(state->hw_uid, rental_gen, stmt) != 0) return -1;
	if (verify_operator(verify_ctx, stmt, sizeof(stmt), operator_sig) != 0) return -1;

	nu54_hw_v2_mode_state next = *state;
	next.device_mode = NU54_DEVICE_MODE_RENTAL;
	next.zeroized_flag = 0u;
	next.rental_gen = rental_gen;
	if (save_mode && save_mode(save_ctx, &next) != 0) return -1;
	*state = next;
	return 0;
}

int nu54_hw_v2_authorize_wipe(const nu54_hw_v2_mode_state *state, const nu54_hw_v2_mode_req *req,
			      bool sw1_approved, bool pin_verified,
			      int (*sha256_fn)(const uint8_t *, size_t, uint8_t [32]),
			      nu54_hw_v2_verify_fn verify_operator, void *verify_ctx)
{
	if (!state || !req || req->sub_op != NU54_MODE_SUBOP_ZEROIZE_FACTORY || !req->has_nonce ||
	    is_zero(req->nonce, 32))
		return -1;
	if (state->device_mode == NU54_DEVICE_MODE_FACTORY) return -1;
	if (req->has_op_sig) {
		if (!sha256_fn || !verify_operator) return -1;
		uint8_t input[NU54_MODE_RENTAL_WIPE_INPUT_SIZE];
		uint8_t digest[32];
		if (nu54_hw_v2_mode_rental_wipe_input(state->hw_uid, state->rental_gen, req->nonce, input) != 0)
			return -1;
		if (sha256_fn(input, sizeof(input), digest) != 0) return -1;
		return verify_operator(verify_ctx, digest, sizeof(digest), req->signature) == 0 ? 0 : -1;
	}
	if (state->device_mode == NU54_DEVICE_MODE_RENTAL) return -1;
	if (state->device_mode == NU54_DEVICE_MODE_PERSONAL) return (sw1_approved && pin_verified) ? 0 : -1;
	return -1;
}

int nu54_hw_v2_zeroize(nu54_hw_v2_mode_state *state, const uint8_t prev_seed_hash[32], const uint8_t wipe_nonce[32],
		       const nu54_hw_v2_wipe_ops *ops)
{
	if (!state || !ops || !ops->write_journal || !ops->verify_all_absent) return -1;
	nu54_hw_v2_wipe_journal j = {.pending = 1u, .prev_mode = state->device_mode, .rental_gen = state->rental_gen};
	if (prev_seed_hash) memcpy(j.prev_seed_hash, prev_seed_hash, 32);
	if (wipe_nonce) memcpy(j.wipe_nonce, wipe_nonce, 32);
	uint8_t raw[NU54_WIPE_JOURNAL_SIZE];
	if (nu54_hw_v2_wipe_journal_encode(&j, raw) != 0) return -1;
	/* Persist pending=1 journal BEFORE touching any secret slot so power loss resumes wipe. */
	if (ops->write_journal(ops->ctx, raw) != 0) return -1;
	return execute_wipe_steps(state, &j, ops);
}
