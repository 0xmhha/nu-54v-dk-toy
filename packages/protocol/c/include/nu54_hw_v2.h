/* Frozen NU-54V-DK Hardware Wallet V2 wire constants and layouts (Design v3, Sections 3 & 9).
 *
 * Non-colliding opcode allocation:
 *   0x86 is reserved by NU54_OWNER_DOCUMENT_OP (nu54_owner.h)
 *   0x8a is reserved by NU54_SPEND_PIN_CHANGE_OP (nu54_spending.h)
 *   0x87..0x89, 0x8b..0x8d are exclusively allocated to Hardware Wallet V2 extensions.
 *
 * All multi-byte integers on the wire are Big-Endian.
 */
#ifndef NU54_PROTOCOL_HW_V2_H
#define NU54_PROTOCOL_HW_V2_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

/* ---- Non-colliding V2 opcodes ---- */
#define NU54_SPEND_RETURN_V2_OP      0x87u /* Multi-chain / multi-account uint256 EIP-3009 return */
#define NU54_SPEND_RETURN_EVM_OP     0x88u /* Sepolia / EVM EIP-1559 return tx validation & signing */
#define NU54_SPEND_RETURN_BTC_OP     0x89u /* Bitcoin testnet/signet P2WPKH PSBT return sweep */
#define NU54_SPEND_SET_BTC_RETURN_OP 0x8bu /* Register / query BTC P2WPKH/P2WSH/P2TR return script */
#define NU54_HW_TELEMETRY_OP         0x8cu /* 24-byte fixed 4-SW / 4-LED live telemetry frame */
#define NU54_MODE_LIFECYCLE_OP       0x8du /* Factory/Rental/Personal lifecycle & wipe attestation */

/* ---- 0x7f Spending Status V1/V2 sizes and capability bitmask ---- */
#define NU54_SPEND_STATUS_V1_SIZE     71u
#define NU54_SPEND_STATUS_V1_CAP_SIZE 72u
#define NU54_SPEND_STATUS_V2_SIZE     75u

#define NU54_SPEND_CAP_SEND           0x01u /* Legacy byte[71]=1 preserved */
#define NU54_SPEND_CAP_RETURN_V2      0x02u /* Supports 0x87 multi-account uint256 EIP-3009 return */
#define NU54_SPEND_CAP_RETURN_EVM     0x04u /* Supports 0x88 EIP-1559 return */
#define NU54_SPEND_CAP_RETURN_BTC     0x08u /* Supports 0x89 BTC PSBT return */
#define NU54_SPEND_CAP_HW_TELEMETRY   0x10u /* Supports 0x8c 24-byte telemetry */
#define NU54_SPEND_CAP_MODE_LIFECYCLE 0x20u /* Supports 0x8d mode lifecycle & wipe proof */
#define NU54_SPEND_CAP_BTC_RETURN_SET 0x40u /* BTC return scriptPubKey is registered */
#define NU54_SPEND_CAP_EXTENDED_75    0x80u /* Extended 75-byte V2 header present ([72..74]) */

#define NU54_SPEND_CAP_V2_BASE                                                                                 \
	(NU54_SPEND_CAP_SEND | NU54_SPEND_CAP_RETURN_V2 | NU54_SPEND_CAP_RETURN_EVM |                          \
	 NU54_SPEND_CAP_RETURN_BTC | NU54_SPEND_CAP_HW_TELEMETRY | NU54_SPEND_CAP_MODE_LIFECYCLE |             \
	 NU54_SPEND_CAP_EXTENDED_75)

/* ---- Device lifecycle modes ---- */
#define NU54_DEVICE_MODE_FACTORY  0u
#define NU54_DEVICE_MODE_RENTAL   1u
#define NU54_DEVICE_MODE_PERSONAL 2u

/* ---- PIN lockout states & sentinel wait values ---- */
#define NU54_PIN_STATE_OK              0u
#define NU54_PIN_STATE_WAIT            1u
#define NU54_PIN_STATE_LOCKED          2u
#define NU54_PIN_STATE_LOCKED_RETURNED 3u

#define NU54_PIN_WAIT_LOCKED          UINT32_C(0x7fffffff)
#define NU54_PIN_WAIT_LOCKED_RETURNED UINT32_C(0x7ffffffe)
#define NU54_PIN_MAX_FAILURES         10u

/* ---- 0x87 Multi-account EIP-3009 Return V2 wire sizes ---- */
#define NU54_RETURN_V2_HEADER_SIZE 136u
#define NU54_RETURN_V2_NAME_MAX    64u
#define NU54_RETURN_V2_VER_MAX     16u
#define NU54_RETURN_V2_REQ_MAX     (NU54_RETURN_V2_HEADER_SIZE + NU54_RETURN_V2_NAME_MAX + NU54_RETURN_V2_VER_MAX)
#define NU54_RETURN_V2_REPLY_SIZE  67u

/* ---- 0x88 EVM EIP-1559 Return wire sizes ---- */
#define NU54_RETURN_EVM_HEADER_SIZE       8u
#define NU54_RETURN_EVM_RLP_MAX           256u
#define NU54_RETURN_EVM_REPLY_HEADER_SIZE 3u
#define NU54_RETURN_EVM_SIGNED_MAX        324u

/* ---- 0x8b BTC Return Script Registration wire sizes & actions ---- */
#define NU54_BTC_RETURN_QUERY      0u
#define NU54_BTC_RETURN_SET        1u
#define NU54_BTC_RETURN_HEADER     3u
#define NU54_BTC_RETURN_SCRIPT_P2WPKH 22u
#define NU54_BTC_RETURN_SCRIPT_V0_P2WSH 34u
#define NU54_BTC_RETURN_SCRIPT_P2TR 34u
#define NU54_BTC_RETURN_SCRIPT_MAX 34u

/* ---- 0x89 BTC PSBT Return wire sizes ---- */
#define NU54_RETURN_BTC_HEADER_SIZE       8u
#define NU54_RETURN_BTC_PSBT_MAX          1984u /* 8 + 1984 = 1992 <= NU54_V2_BODY_MAX (2048) - 25B header */
#define NU54_RETURN_BTC_REPLY_HEADER_SIZE 3u
#define NU54_RETURN_BTC_SIGNED_MAX        800u

/* ---- 0x8c Live 4-SW / 4-LED Hardware Telemetry wire sizes & sub-ops ---- */
#define NU54_HW_TELEMETRY_REQ_SIZE    2u
#define NU54_HW_TELEMETRY_SIZE        24u
#define NU54_HW_TELEMETRY_SNAPSHOT    0u
#define NU54_HW_TELEMETRY_SUBSCRIBE   1u
#define NU54_HW_TELEMETRY_UNSUBSCRIBE 2u

#define NU54_SW_MASK_SW1   0x01u
#define NU54_SW_MASK_SW2   0x02u
#define NU54_SW_MASK_SW3   0x04u
#define NU54_SW_MASK_SW4   0x08u
#define NU54_SW_MASK_ALL   0x0fu
#define NU54_SW_CHORD_RESET (NU54_SW_MASK_SW2 | NU54_SW_MASK_SW3)
#define NU54_SW_CHORD_MAINT (NU54_SW_MASK_SW1 | NU54_SW_MASK_SW2)

#define NU54_LED_MASK_LED1 0x01u
#define NU54_LED_MASK_LED2 0x02u
#define NU54_LED_MASK_LED3 0x04u
#define NU54_LED_MASK_LED4 0x08u
#define NU54_LED_MASK_ALL  0x0fu

/* Canonical LED pattern IDs matching products/p01-device-firmware/app/led-patterns.json */
#define NU54_LED_PAT_OFF         0u
#define NU54_LED_PAT_MODE        1u
#define NU54_LED_PAT_PAIRING     2u
#define NU54_LED_PAT_LOCATE      3u
#define NU54_LED_PAT_BONDED      4u
#define NU54_LED_PAT_WAITING     5u
#define NU54_LED_PAT_SIGNED      6u
#define NU54_LED_PAT_APPROVED    7u
#define NU54_LED_PAT_FAILED      8u
#define NU54_LED_PAT_PIN_START   9u
#define NU54_LED_PAT_PIN_TAP     10u
#define NU54_LED_PAT_PIN_KEEP    11u
#define NU54_LED_PAT_PIN_CLEAR   12u
#define NU54_LED_PAT_PRESSED     13u
#define NU54_LED_PAT_LOCKED      14u
#define NU54_LED_PAT_PIN_LOCKED  15u
#define NU54_LED_PAT_RESET_ARMED 16u
#define NU54_LED_PAT_RESET_DONE  17u
#define NU54_LED_PAT_PIN_CHASE   18u
#define NU54_LED_PAT_MAX         18u

/* ---- 0x8d Mode Lifecycle & Crash-Safe Zeroization wire sizes & sub-ops ---- */
#define NU54_MODE_SUBOP_GET_ATTESTATION      1u
#define NU54_MODE_SUBOP_ENTER_PERSONAL_OWNER 2u
#define NU54_MODE_SUBOP_ENTER_RENTAL_PROV    3u
#define NU54_MODE_SUBOP_ZEROIZE_FACTORY      4u

#define NU54_MODE_ATTEST_BODY_SIZE         64u
#define NU54_MODE_ATTEST_SIG_SIZE          64u
#define NU54_MODE_ATTEST_SIZE              128u
#define NU54_MODE_ATTEST_DOMAIN_SIZE       24u
#define NU54_MODE_ATTEST_CHALLENGE_SIZE    32u
#define NU54_MODE_ATTEST_PREIMAGE_SIZE                                                                         \
	(NU54_MODE_ATTEST_DOMAIN_SIZE + NU54_MODE_ATTEST_CHALLENGE_SIZE + NU54_MODE_ATTEST_BODY_SIZE) /* 120u */
#define NU54_MODE_ATTEST_DOMAIN            "NU54 mode attest v2"
#define NU54_MODE_RENTAL_CHAL_DOMAIN       "NU54 rental chal v2"
#define NU54_MODE_RENTAL_CHAL_DOMAIN_LEN   19u
#define NU54_MODE_RENTAL_CHAL_INPUT_SIZE   (NU54_MODE_RENTAL_CHAL_DOMAIN_LEN + 8u + 32u) /* 59u */
#define NU54_MODE_RENTAL_WIPE_DOMAIN       "NU54 wipe rental v1"
#define NU54_MODE_RENTAL_WIPE_DOMAIN_SIZE  20u /* Includes trailing NUL byte */
#define NU54_MODE_RENTAL_WIPE_INPUT_SIZE   (NU54_MODE_RENTAL_WIPE_DOMAIN_SIZE + 16u + 8u + 32u) /* 76u */

#define NU54_MODE_RENTAL_PROV_PAYLOAD_SIZE 72u /* rentalGen(8) || operatorSig(64) */
#define NU54_MODE_ZEROIZE_OWNER_SIZE       32u /* wipeNonce(32) */
#define NU54_MODE_ZEROIZE_PAYLOAD_SIZE     96u /* wipeNonce(32) || authSig(64) */

/* PSA ITS UIDs for V2 crash-safe zeroization and BTC return script */
#define NU54_WIPE_JOURNAL_UID  UINT64_C(0x5575)
#define NU54_BTC_RETURN_UID    UINT64_C(0x5576)
#define NU54_MODE_STATE_UID    UINT64_C(0x5577)
#define NU54_WIPE_JOURNAL_MAGIC UINT32_C(0x4e35574a) /* "N5WJ" */
#define NU54_WIPE_JOURNAL_SIZE 80u

/* ---- Wire structures ---- */
typedef struct {
	bool evm_return_set;
	uint8_t primary_account[20];
	uint8_t evm_return_address[20];
	uint64_t per_payment;
	uint64_t daily;
	uint32_t pin_wait;
	bool order_open;
	uint64_t left_today;
	uint8_t capabilities;
	uint8_t device_mode;
	uint8_t pin_fail_count;
	uint8_t btc_return_script_len;
} nu54_hw_v2_status;

typedef struct {
	uint8_t chain_code;
	uint32_t account_index;
	uint64_t chain_id;
	uint8_t token_contract[20];
	uint8_t to_address[20];
	uint8_t amount[32]; /* uint256 big-endian */
	uint64_t valid_after;
	uint64_t valid_before;
	uint8_t nonce[32];
	uint8_t name_len;
	uint8_t ver_len;
	uint8_t name[NU54_RETURN_V2_NAME_MAX];
	uint8_t version[NU54_RETURN_V2_VER_MAX];
} nu54_hw_v2_return_v2_req;

typedef struct {
	uint8_t chain_code;
	uint32_t account_index;
	uint16_t rlp_len;
	const uint8_t *rlp; /* borrowed view into request buffer */
} nu54_hw_v2_return_evm_req;

typedef struct {
	uint8_t action; /* 0 = query, 1 = set */
	uint8_t script_len;
	uint8_t script[NU54_BTC_RETURN_SCRIPT_MAX];
} nu54_hw_v2_btc_return_req;

typedef struct {
	uint8_t chain_code;
	uint32_t account_index;
	uint16_t psbt_len;
	const uint8_t *psbt; /* borrowed view into request buffer */
} nu54_hw_v2_return_btc_req;

typedef struct {
	uint8_t device_mode;
	uint8_t sw_raw_mask;
	uint8_t sw_debounced_mask;
	uint8_t sw_chord_mask;
	uint16_t last_hold_ms;
	uint8_t led_active_mask;
	uint8_t led_pattern_id;
	uint8_t situation_id;
	uint8_t pin_fail_count;
	uint8_t pin_locked_state;
	uint16_t pin_wait_rem_sec;
	uint8_t ble_epoch;
	uint8_t progress_pct;
	uint64_t uptime_ms;
} nu54_hw_v2_telemetry;

typedef struct {
	uint8_t device_mode;
	uint8_t zeroized_flag;
	uint8_t hw_uid[16];
	uint8_t prev_seed_digest[32];
	uint64_t rental_gen;
	uint32_t fw_version;
} nu54_hw_v2_mode_state;

typedef struct {
	uint8_t sub_op;
	uint64_t rental_gen;          /* sub_op == 3 */
	uint8_t nonce[32];            /* sub_op == 1 or sub_op == 4 */
	uint8_t owner_hash[32];       /* sub_op == 2 */
	uint8_t signature[64];        /* sub_op == 3 or sub_op == 4 (when has_op_sig) */
	bool has_nonce;
	bool has_owner_hash;
	bool has_op_sig;              /* sub_op == 4: true for 98B operator-signed, false for 34B owner */
} nu54_hw_v2_mode_req;

typedef struct {
	uint8_t pending;
	uint8_t prev_mode;
	uint8_t prev_seed_hash[32];
	uint64_t rental_gen;
	uint8_t wipe_nonce[32];
} nu54_hw_v2_wipe_journal;

typedef int (*nu54_hw_v2_sign_fn)(void *ctx, const uint8_t *msg, size_t msg_len, uint8_t sig64[64]);
typedef int (*nu54_hw_v2_verify_fn)(void *ctx, const uint8_t *msg, size_t msg_len, const uint8_t sig64[64]);

typedef struct {
	void *ctx;
	/* Returns 0 read, 1 absent, -1 io/corrupt error */
	int (*read_journal)(void *ctx, uint8_t raw[NU54_WIPE_JOURNAL_SIZE]);
	int (*write_journal)(void *ctx, const uint8_t raw[NU54_WIPE_JOURNAL_SIZE]);
	int (*remove_journal)(void *ctx);
	int (*remove_seed)(void *ctx);       /* 0x5573 */
	int (*remove_accounts)(void *ctx);   /* 0x5574 */
	int (*remove_legacy_key)(void *ctx); /* 0x54b2 */
	int (*remove_evm_return)(void *ctx); /* 0x5572 */
	int (*remove_btc_return)(void *ctx); /* 0x5576 */
	int (*remove_pin)(void *ctx);
	bool (*verify_all_absent)(void *ctx);
	int (*save_mode_state)(void *ctx, const nu54_hw_v2_mode_state *state);
	void (*zeroize_ram)(void *ctx);
} nu54_hw_v2_wipe_ops;

/* ---- Pure portable wire codec & lifecycle API ---- */
int nu54_hw_v2_status_encode(const nu54_hw_v2_status *st, bool extended_v2, uint8_t *out, size_t cap, size_t *written);
int nu54_hw_v2_status_decode(const uint8_t *raw, size_t len, nu54_hw_v2_status *out);

int nu54_hw_v2_return_v2_decode(const uint8_t *raw, size_t len, nu54_hw_v2_return_v2_req *out);
int nu54_hw_v2_return_v2_encode_reply(uint8_t status, const uint8_t sig65[65],
				      uint8_t out[NU54_RETURN_V2_REPLY_SIZE]);

int nu54_hw_v2_return_evm_decode(const uint8_t *raw, size_t len, nu54_hw_v2_return_evm_req *out);
int nu54_hw_v2_return_evm_encode_reply(const uint8_t *signed_tx, size_t signed_len, uint8_t *out, size_t cap,
				       size_t *written);

bool nu54_hw_v2_btc_script_valid(const uint8_t *script, size_t len);
int nu54_hw_v2_btc_return_decode(const uint8_t *raw, size_t len, nu54_hw_v2_btc_return_req *out);
int nu54_hw_v2_btc_return_encode_reply(bool is_set, const uint8_t *script, uint8_t script_len, uint8_t *out,
				       size_t cap, size_t *written);

int nu54_hw_v2_return_btc_decode(const uint8_t *raw, size_t len, nu54_hw_v2_return_btc_req *out);
int nu54_hw_v2_return_btc_encode_reply(const uint8_t *signed_tx, size_t tx_len, uint8_t *out, size_t cap,
				       size_t *written);

int nu54_hw_v2_telemetry_req_decode(const uint8_t *raw, size_t len, uint8_t *sub_op);
int nu54_hw_v2_telemetry_encode(const nu54_hw_v2_telemetry *t, uint8_t out[NU54_HW_TELEMETRY_SIZE]);
int nu54_hw_v2_telemetry_decode(const uint8_t raw[NU54_HW_TELEMETRY_SIZE], nu54_hw_v2_telemetry *out);

int nu54_hw_v2_wipe_journal_encode(const nu54_hw_v2_wipe_journal *j, uint8_t out[NU54_WIPE_JOURNAL_SIZE]);
int nu54_hw_v2_wipe_journal_decode(const uint8_t raw[NU54_WIPE_JOURNAL_SIZE], nu54_hw_v2_wipe_journal *out);

int nu54_hw_v2_mode_req_decode(const uint8_t *raw, size_t len, nu54_hw_v2_mode_req *out);
int nu54_hw_v2_mode_rental_statement(const uint8_t hw_uid[16], uint64_t rental_gen, uint8_t out[48]);
int nu54_hw_v2_mode_wipe_statement(const uint8_t hw_uid[16], uint64_t rental_gen, const uint8_t wipe_nonce[32],
				   uint8_t out[80]);
int nu54_hw_v2_mode_rental_challenge_input(uint64_t rental_gen, const uint8_t operator_pub[32],
					   uint8_t out[NU54_MODE_RENTAL_CHAL_INPUT_SIZE]);
int nu54_hw_v2_mode_rental_wipe_input(const uint8_t hw_uid[16], uint64_t rental_gen, const uint8_t wipe_nonce[32],
				      uint8_t out[NU54_MODE_RENTAL_WIPE_INPUT_SIZE]);
int nu54_hw_v2_mode_attest_body(uint8_t sub_op, const nu54_hw_v2_mode_state *st,
				uint8_t out[NU54_MODE_ATTEST_BODY_SIZE]);
int nu54_hw_v2_mode_attest_preimage_v2(const uint8_t body[NU54_MODE_ATTEST_BODY_SIZE],
				       const uint8_t challenge_hash[NU54_MODE_ATTEST_CHALLENGE_SIZE],
				       uint8_t out[NU54_MODE_ATTEST_PREIMAGE_SIZE]);
int nu54_hw_v2_mode_attest_encode(uint8_t sub_op, const nu54_hw_v2_mode_state *st,
				  const uint8_t challenge_hash[NU54_MODE_ATTEST_CHALLENGE_SIZE],
				  nu54_hw_v2_sign_fn sign_fn, void *sign_ctx, uint8_t out[NU54_MODE_ATTEST_SIZE]);
int nu54_hw_v2_mode_attest_decode(const uint8_t raw[NU54_MODE_ATTEST_SIZE], uint8_t *sub_op,
				  nu54_hw_v2_mode_state *st, uint8_t sig64[NU54_MODE_ATTEST_SIG_SIZE]);

/* Lifecycle transitions, dual-auth wipe gate & crash-safe zeroization */
int nu54_hw_v2_boot_check(nu54_hw_v2_mode_state *state, const nu54_hw_v2_wipe_ops *ops);
int nu54_hw_v2_enter_personal(nu54_hw_v2_mode_state *state, bool sw1_approved,
			      int (*save_mode)(void *, const nu54_hw_v2_mode_state *), void *ctx);
int nu54_hw_v2_enter_rental(nu54_hw_v2_mode_state *state, uint64_t rental_gen, const uint8_t operator_sig[64],
			    nu54_hw_v2_verify_fn verify_operator, void *verify_ctx,
			    int (*save_mode)(void *, const nu54_hw_v2_mode_state *), void *save_ctx);
int nu54_hw_v2_authorize_wipe(const nu54_hw_v2_mode_state *state, const nu54_hw_v2_mode_req *req,
			      bool sw1_approved, bool pin_verified,
			      int (*sha256_fn)(const uint8_t *, size_t, uint8_t [32]),
			      nu54_hw_v2_verify_fn verify_operator, void *verify_ctx);
int nu54_hw_v2_zeroize(nu54_hw_v2_mode_state *state, const uint8_t prev_seed_hash[32], const uint8_t wipe_nonce[32],
		       const nu54_hw_v2_wipe_ops *ops);

#endif /* NU54_PROTOCOL_HW_V2_H */
