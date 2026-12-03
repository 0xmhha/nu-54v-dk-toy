/* Core firmware V2 policy validators and EIP-3009 / EVM / BTC return helpers.
 * Extends packages/protocol/c/include/nu54_hw_v2.h with firmware-core policy hooks.
 */
#ifndef NU54_CORE_HW_V2_H
#define NU54_CORE_HW_V2_H

#include "../../../../packages/protocol/c/include/nu54_hw_v2.h"
#include "nu54_btc.h"
#include "nu54_evm_tx.h"
#include "nu54_local_approval.h"
#include "nu54_spend_accounts.h"

/* Returns true when the 0x87 request targets the commissioned StableNet WonReturnVault.
 * Checked before registered_evm_return so vault ReceiveWithAuthorization takes precedence if equal. */
bool nu54_hw_v2_return_v2_is_vault(const nu54_hw_v2_return_v2_req *req, const uint8_t authorized_return_vault[20],
				   bool vault_set);

/* Computes the EIP-712 0x1901 preimage for 0x87 EIP-3009 return authorization (arbitrary chainId,
 * uint256 amount, validAfter/validBefore, dynamic token name & version).
 * When is_receive_auth is true (StableNet WonReturnVault destination), hashes ReceiveWithAuthorization;
 * when false (non-vault registered EOA destination), hashes TransferWithAuthorization. */
int nu54_hw_v2_return_v2_preimage_for(const nu54_hw_v2_return_v2_req *req, const uint8_t from[20],
				      bool is_receive_auth, uint8_t out[NU54_LOCAL_PREIMAGE_SIZE]);

/* Computes the EIP-712 0x1901 preimage for 0x87 TransferWithAuthorization (non-vault EOA wrapper). */
int nu54_hw_v2_return_v2_preimage(const nu54_hw_v2_return_v2_req *req, const uint8_t from[20],
				  uint8_t out[NU54_LOCAL_PREIMAGE_SIZE]);

/* Enforces on-chip policy for 0x87: active account, valid time bounds, and destination MUST be
 * either the registered EVM return address (0x7a) or the commissioned WonReturnVault on StableNet. */
int nu54_hw_v2_return_v2_policy_check(const nu54_hw_v2_return_v2_req *req, const nu54_spend_accounts *accounts,
				      const uint8_t registered_evm_return[20], bool evm_return_set,
				      const uint8_t authorized_return_vault[20], bool vault_set, bool pin_locked,
				      uint64_t now, uint64_t earliest);

/* Enforces on-chip policy for 0x88: active EVM account, registered EVM return address set,
 * EIP-1559 decode via nu54_evm_decode, matching chainId, and recipient == registered_evm_return
 * (native ETH or ERC-20 transfer(address,uint256)). */
int nu54_hw_v2_validate_evm_return(const nu54_hw_v2_return_evm_req *req, const nu54_spend_accounts *accounts,
				   const uint8_t registered_evm_return[20], bool evm_return_set,
				   const uint8_t *token_contract_or_null, uint64_t total_fee_limit,
				   nu54_evm_intent *intent);

/* Enforces on-chip policy for 0x89: active BTC account, registered BTC return script (0x8b),
 * BIP-143 PSBT review via nu54_btc_review, EVERY output is either registered_btc_script or verified
 * seed change (m/84'/1'/0'/1/k), and at least one output pays registered_btc_script. */
int nu54_hw_v2_validate_btc_return(const nu54_hw_v2_return_btc_req *req, const nu54_spend_accounts *accounts,
				   const uint8_t *registered_btc_script, uint8_t registered_btc_script_len,
				   const nu54_btc_policy *btc_policy, nu54_btc_intent *intent);

/* Read-only hardware telemetry hooks implemented in board_io.c / status_led.c (when built in app). */
typedef void (*nu54_hw_v2_telemetry_cb_t)(void);
void nu54_hw_v2_sw_telemetry(uint8_t *raw_mask, uint8_t *debounced_mask, uint8_t *chord_mask, uint16_t *last_hold_ms);
void nu54_hw_v2_led_telemetry(uint8_t *led_mask, uint8_t *pattern_id);
void nu54_hw_v2_sw_set_telemetry_cb(nu54_hw_v2_telemetry_cb_t cb);
void nu54_hw_v2_led_set_telemetry_cb(nu54_hw_v2_telemetry_cb_t cb);

#endif /* NU54_CORE_HW_V2_H */
