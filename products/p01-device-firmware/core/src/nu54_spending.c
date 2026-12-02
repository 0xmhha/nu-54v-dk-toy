#include "nu54_spending.h"
#include "nu54_keccak.h"

#include <string.h>

#define SPEND_CHAIN UINT64_C(8283)
#define TRANSFER_TYPE \
	"TransferWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"

static bool zero(const uint8_t *data, size_t length)
{
	uint8_t any = 0;
	for (size_t i = 0; i < length; ++i) any |= data[i];
	return !any;
}

static uint64_t get64(const uint8_t *in)
{
	uint64_t value = 0;
	for (size_t i = 0; i < 8; ++i) value = (value << 8) | in[i];
	return value;
}

static void put64(uint8_t *out, uint64_t value)
{
	for (size_t i = 8; i; --i) {
		out[i - 1] = (uint8_t)value;
		value >>= 8;
	}
}

static void word64(uint8_t word[32], uint64_t value)
{
	memset(word, 0, 24);
	put64(word + 24, value);
}

static void word_address(uint8_t word[32], const uint8_t address[20])
{
	memset(word, 0, 12);
	memcpy(word + 12, address, 20);
}

static void hash_text(const char *text, uint8_t out[32])
{
	nu54_keccak256((const uint8_t *)text, strlen(text), out);
}

static bool valid_btc_return_script(const uint8_t *script, size_t len)
{
	if (!script) return false;
	if (len == NU54_BTC_RETURN_SCRIPT_P2WPKH) return script[0] == 0x00u && script[1] == 0x14u && !zero(script + 2, 20);
	if (len == NU54_BTC_RETURN_SCRIPT_MAX)
		return (script[0] == 0x00u || script[0] == 0x51u) && script[1] == 0x20u && !zero(script + 2, 32);
	return false;
}

static bool valid_v2_label(const uint8_t *bytes, size_t len, size_t max_len)
{
	if (!bytes || !len || len > max_len) return false;
	if (bytes[0] < 0x21u || bytes[0] > 0x7eu || bytes[len - 1] < 0x21u || bytes[len - 1] > 0x7eu) return false;
	for (size_t i = 0; i < len; ++i)
		if (bytes[i] < 0x20u || bytes[i] > 0x7eu) return false;
	return true;
}

int nu54_spend_stage(nu54_spend_action *action, const nu54_v2_link *link, const nu54_v2_request *request,
		     uint64_t now, uint64_t earliest, uint64_t generation, uint32_t prompt)
{
	if (!action || action->pending || !link || link->closed || link->local != NU54_V2_BOARD ||
	    link->profile != NU54_V2_MANAGEMENT || link->peer != NU54_V2_OWNER || !request ||
	    request->command != NU54_V2_MANAGE || !request->payload || !request->payload_length || !generation ||
	    !prompt || !now || request->expires <= now || link->pending_expiry != request->expires ||
	    memcmp(link->pending_id, request->id, sizeof(request->id))) return -1;
	nu54_spend_action next = {.op = request->payload[0], .generation = generation, .expires = request->expires,
				  .prompt = prompt, .pending = true};
	const uint8_t *body = request->payload + 1;
	switch (next.op) {
	case NU54_SPEND_SET_RETURN_OP:
		if (request->payload_length != 21 || zero(body, 20)) return -1;
		memcpy(next.address, body, 20);
		break;
	case NU54_SPEND_RETURN_OP:
		if (request->payload_length != 49) return -1;
		next.amount = get64(body);
		next.valid_before = get64(body + 8);
		memcpy(next.nonce, body + 16, 32);
		if (!next.amount || zero(next.nonce, 32) || !earliest || next.valid_before <= now ||
		    next.valid_before - earliest > NU54_SPEND_RETURN_MAX_SECONDS) return -1;
		break;
	case NU54_SPEND_RETURN_V2_OP: {
		if (request->payload_length < NU54_RETURN_V2_HEADER_SIZE ||
		    request->payload_length > NU54_RETURN_V2_REQ_MAX) return -1;
		const uint8_t *raw = request->payload;
		next.chain = raw[1];
		next.index = (uint32_t)raw[2] << 24 | (uint32_t)raw[3] << 16 | (uint32_t)raw[4] << 8 | raw[5];
		next.chain_id = get64(raw + 6);
		if ((next.chain != 1u && next.chain != 2u) || next.index >= 8u ||
		    (next.chain == 1u && next.chain_id != UINT64_C(8283)) ||
		    (next.chain == 2u && next.chain_id != UINT64_C(11155111))) return -1;
		memcpy(next.token, raw + 14, 20);
		memcpy(next.address, raw + 34, 20);
		memcpy(next.amount_u256, raw + 54, 32);
		next.valid_after = get64(raw + 86);
		next.valid_before = get64(raw + 94);
		memcpy(next.nonce, raw + 102, 32);
		next.token_name_len = raw[134];
		next.token_ver_len = raw[135];
		if (!next.token_name_len || next.token_name_len > NU54_RETURN_V2_NAME_MAX ||
		    !next.token_ver_len || next.token_ver_len > NU54_RETURN_V2_VER_MAX ||
		    request->payload_length !=
			NU54_RETURN_V2_HEADER_SIZE + (size_t)next.token_name_len + (size_t)next.token_ver_len ||
		    zero(next.token, 20) || zero(next.address, 20) || zero(next.amount_u256, 32) ||
		    zero(next.nonce, 32) || !earliest || next.valid_before <= now ||
		    next.valid_before <= next.valid_after || next.valid_after > now ||
		    next.valid_before < earliest ||
		    next.valid_before - earliest > NU54_SPEND_RETURN_MAX_SECONDS ||
		    !valid_v2_label(raw + 136, next.token_name_len, NU54_RETURN_V2_NAME_MAX) ||
		    !valid_v2_label(raw + 136 + next.token_name_len, next.token_ver_len, NU54_RETURN_V2_VER_MAX))
			return -1;
		memcpy(next.token_name, raw + 136, next.token_name_len);
		memcpy(next.token_ver, raw + 136 + next.token_name_len, next.token_ver_len);
		break;
	}
	case NU54_SPEND_SET_BTC_RETURN_OP:
		if (request->payload_length < NU54_BTC_RETURN_HEADER || body[0] != NU54_BTC_RETURN_SET ||
		    request->payload_length != NU54_BTC_RETURN_HEADER + (size_t)body[1] ||
		    !valid_btc_return_script(body + 2, body[1])) return -1;
		next.btc_script_len = body[1];
		memcpy(next.btc_script, body + 2, next.btc_script_len);
		break;
	case NU54_SPEND_RESET_OP:
	case NU54_SPEND_PIN_CHANGE_OP:
		if (request->payload_length != 1) return -1;
		break;
	case NU54_SPEND_ACCOUNT_ADD_OP:
		/* Which chain and index the board may add is its own check (device_spending_hd.c). */
		if (request->payload_length != 6 || !body[0]) return -1;
		next.chain = body[0];
		next.index = (uint32_t)body[1] << 24 | (uint32_t)body[2] << 16 | (uint32_t)body[3] << 8 | body[4];
		break;
	case NU54_SPEND_OPERATOR_RESET_OP:
		if (request->payload_length != 97 || zero(body, 32)) return -1;
		memcpy(next.nonce, body, 32);
		break;
	default:
		return -1;
	}
	memcpy(next.session, link->epoch, sizeof(next.session));
	memcpy(next.request, request->id, sizeof(next.request));
	*action = next;
	return 0;
}

bool nu54_spend_consume(nu54_spend_action *action, const nu54_v2_link *link, uint64_t now, uint64_t generation,
			uint32_t prompt, nu54_spend_action *out)
{
	nu54_spend_action current = *action;
	memset(action, 0, sizeof(*action));
	if (!current.pending || link->closed || link->profile != NU54_V2_MANAGEMENT || link->peer != NU54_V2_OWNER ||
	    !now || now >= current.expires || current.prompt != prompt || current.generation != generation ||
	    link->pending_expiry != current.expires || memcmp(link->epoch, current.session, sizeof(current.session)) ||
	    memcmp(link->pending_id, current.request, sizeof(current.request)) ||
	    ((current.op == NU54_SPEND_RETURN_OP || current.op == NU54_SPEND_RETURN_V2_OP) &&
	     now >= current.valid_before)) return false;
	*out = current;
	return true;
}

void nu54_spend_return_preimage(const uint8_t token[20], const uint8_t from[20], const uint8_t to[20],
				uint64_t amount, uint64_t valid_before, const uint8_t nonce[32],
				uint8_t out[NU54_LOCAL_PREIMAGE_SIZE])
{
	uint8_t fields[224];
	hash_text("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)", fields);
	hash_text("NU54 Test USD", fields + 32);
	hash_text("1", fields + 64);
	word64(fields + 96, SPEND_CHAIN);
	word_address(fields + 128, token);
	out[0] = 0x19;
	out[1] = 1;
	nu54_keccak256(fields, 160, out + 2);
	hash_text(TRANSFER_TYPE, fields);
	word_address(fields + 32, from);
	word_address(fields + 64, to);
	word64(fields + 96, amount);
	word64(fields + 128, 0);
	word64(fields + 160, valid_before);
	memcpy(fields + 192, nonce, 32);
	nu54_keccak256(fields, 224, out + 34);
}

int nu54_spend_return_preimage_v2(uint64_t chain_id, const uint8_t token[20], const uint8_t *name, size_t name_len,
				  const uint8_t *version, size_t ver_len, const uint8_t from[20], const uint8_t to[20],
				  const uint8_t amount[32], uint64_t valid_after, uint64_t valid_before,
				  const uint8_t nonce[32], uint8_t out[NU54_LOCAL_PREIMAGE_SIZE])
{
	if (!chain_id || !token || !from || !to || !amount || !nonce || !out || zero(token, 20) || zero(from, 20) ||
	    zero(to, 20) || zero(amount, 32) || zero(nonce, 32) ||
	    !valid_v2_label(name, name_len, NU54_RETURN_V2_NAME_MAX) ||
	    !valid_v2_label(version, ver_len, NU54_RETURN_V2_VER_MAX))
		return -1;
	uint8_t fields[224];
	hash_text("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)", fields);
	nu54_keccak256(name, name_len, fields + 32);
	nu54_keccak256(version, ver_len, fields + 64);
	word64(fields + 96, chain_id);
	word_address(fields + 128, token);
	out[0] = 0x19;
	out[1] = 1;
	nu54_keccak256(fields, 160, out + 2);
	hash_text(TRANSFER_TYPE, fields);
	word_address(fields + 32, from);
	word_address(fields + 64, to);
	memcpy(fields + 96, amount, 32);
	word64(fields + 128, valid_after);
	word64(fields + 160, valid_before);
	memcpy(fields + 192, nonce, 32);
	nu54_keccak256(fields, 224, out + 34);
	return 0;
}

_Static_assert(NU54_SPEND_ORDER_LIFE_MS > NU54_ORDER_MAX_SECONDS * INT64_C(1000), "an order outlives the boot wait");

bool nu54_spend_order_open(nu54_order_read read_slot, void *context, uint64_t earliest, int64_t uptime_ms)
{
	const bool young = uptime_ms < NU54_SPEND_ORDER_LIFE_MS;
	for (unsigned slot = 1; slot <= NU54_ORDER_RECORDS; ++slot) {
		nu54_order_record saved;
		int read = read_slot(context, slot, &saved);
		if (read > 0) continue;
		if (read < 0) {
			if (young) return true;
			continue;
		}
		if (saved.outcome == NU54_ORDER_APPROVED && (earliest ? saved.expires > earliest : young)) return true;
	}
	return false;
}

void nu54_spend_operator_statement(const uint8_t board[32], uint64_t generation, const uint8_t nonce[32],
				   uint8_t out[NU54_SPEND_OPERATOR_STATEMENT_SIZE])
{
	static const uint8_t domain[24] = "NU54 operator reset v1";
	memcpy(out, domain, sizeof(domain));
	memcpy(out + 24, board, 32);
	put64(out + 56, generation);
	memcpy(out + 64, nonce, 32);
}

int nu54_spend_status_account(const uint8_t *account, bool owner_absent, uint8_t out[20])
{
	if (!out || (!account && !owner_absent)) return -1;
	if (account) memcpy(out, account, 20);
	else memset(out, 0, 20);
	return 0;
}
