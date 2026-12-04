/* NU-54V-DK C-HAL Firmware-Parity Simulator Master HAL Interface.
 *
 * Exposes the 6 simulated hardware subsystems backing the actual P01 C firmware core:
 *   1. hal_clock_timer.c : deterministic virtual ms/sec clock, clock_skew fault, k_work queue
 *   2. hal_gpio_panel.c  : 4 physical buttons (SW1..SW4 -> nu54_button + nu54_pin_entry +
 *                          nu54_pin_attempt) + 4 LEDs (real status_led.c + 24B 0x8c telemetry)
 *   3. hal_psa_its.c     : atomic flash.bin (tmp+fsync+rename) + fault injection + inspection
 *   4. hal_psa_crypto.c  : OpenSSL 3 (Ed25519 0x54b3, SHA-256/512, HMAC, HKDF, AES-GCM, CSPRNG)
 *                          + pure C RIPEMD-160 (device_ripemd160)
 *   5. hal_ble_gatt.c    : NU54_LINK_MAX=2 (nu54_links + nu54_adv_schedule + nu54_frame),
 *                          H-05 (NU54 <6hex> + 4e35<flags>), H-06 immediate adv refresh, ble_drop
 *   6. hal_ipc_ndjson.c  : line-delimited JSON-RPC over stdin/stdout + hex/JSON codecs
 */
#ifndef NU54_SIM_HAL_H
#define NU54_SIM_HAL_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>

#include "nu54_adv_schedule.h"
#include "nu54_button.h"
#include "nu54_frame.h"
#include "nu54_hw_v2.h"
#include "nu54_links.h"
#include "nu54_pin_attempt.h"
#include "nu54_pin_entry.h"

/* ---- Well-known PSA ITS UIDs (matches firmware app/src/device_*.c & nu54_hw_v2.h) ---- */
#define HAL_UID_PIN_FAILS    UINT64_C(0x5472) /* 4B: [fail_count, locked, locked_returned, 0] */
#define HAL_UID_PIN_SECRET   UINT64_C(0x5473) /* 32B: SHA-256("NU54-PIN-v2" || pin4) */
#define HAL_UID_LEGACY_KEY   UINT64_C(0x54b2) /* Legacy single spending key */
#define HAL_UID_IDENTITY_KEY UINT64_C(0x54b3) /* Persistent non-exportable Ed25519 identity key (survives wipes) */
#define HAL_UID_SPEND_RESET  UINT64_C(0x5570)
#define HAL_UID_SPEND_ADDR   UINT64_C(0x5571)
#define HAL_UID_EVM_RETURN   UINT64_C(0x5572) /* 20B EVM return address */
#define HAL_UID_SEED         UINT64_C(0x5573) /* 64B BIP-39 seed (never exported!) */
#define HAL_UID_ACCOUNTS     UINT64_C(0x5574) /* 4B nu54_spend_accounts */
#define HAL_UID_WIPE_JOURNAL NU54_WIPE_JOURNAL_UID /* 0x5575: 80B crash-safe wipe journal */
#define HAL_UID_BTC_RETURN   NU54_BTC_RETURN_UID   /* 0x5576: 35B [len, script...] */
#define HAL_UID_MODE_STATE   NU54_MODE_STATE_UID   /* 0x5577: 64B persisted mode state */
#define HAL_UID_SPEND_DAILY  UINT64_C(0x5561)      /* 16B nu54_order_spending */

/* ---- 1. Clock & Delayable Work Scheduler (hal_clock_timer.c) ---- */

void hal_clock_init(uint64_t wall_sec, uint64_t uptime_ms);
void hal_clock_reset_uptime(void);
uint64_t hal_clock_uptime_ms(void);
uint64_t hal_clock_now_ms(void);
uint64_t hal_clock_now_sec(void);
uint64_t hal_clock_base_wall_sec(void);
void hal_clock_set_wall_sec(uint64_t wall_sec);
void hal_clock_set_skew(int64_t skew_sec);
int64_t hal_clock_get_skew(void);
/* Advances monotonic + wall clock by delta_ms and executes all due k_work_delayable items in order. */
void hal_clock_advance_ms(uint64_t delta_ms);
/* Executes any k_work_delayable items due at current uptime without advancing time. */
void hal_clock_pump_works(void);
void hal_clock_clear_works(void);

/* ---- 2. Atomic Persistent PSA ITS Flash (hal_psa_its.c) ---- */

#define HAL_ITS_MAX_ENTRIES   128u
#define HAL_ITS_MAX_DATA_SIZE 2048u

#define HAL_ITS_FAULT_POWER_LOSS_CUT (-200)

typedef struct {
	uint64_t uid;
	size_t size;
	bool is_secret;
	uint8_t sha256[32];
	uint8_t preview[80]; /* Populated ONLY when !is_secret */
	size_t preview_len;
} hal_its_entry_info_t;

int hal_its_open(const char *flash_path);
int hal_its_reload(void); /* Simulates RAM loss: discards in-memory cache and reloads flash_path */
void hal_its_close(void);
void hal_its_clear_all_for_test(void);
const char *hal_its_path(void);
bool hal_its_exists(uint64_t uid);
bool hal_its_is_secret_uid(uint64_t uid);

/* Fault injection controls for ITS */
void hal_its_set_fault_refuse_erase(bool enabled);
bool hal_its_get_fault_refuse_erase(void);
/* cut_after_writes: 0 = cut right after 0x5575 journal commit, N > 0 = cut after N subsequent ops */
void hal_its_set_fault_power_loss_wipe(bool enabled, int cut_after_writes);
bool hal_its_get_fault_power_loss_wipe(void);
bool hal_its_consume_power_loss_triggered(void);
void hal_its_reset_power_loss_triggered(void);

/* Safe read-only flash inspector (redacts secret UIDs; never exports private keys or seed bytes). */
size_t hal_its_inspect(hal_its_entry_info_t *out, size_t max_entries);

/* ---- 3. PSA Crypto + OpenSSL 3 + Pure C RIPEMD-160 (hal_psa_crypto.c) ---- */

int hal_crypto_init(void);
void hal_crypto_shutdown(void);

int hal_crypto_sha256(const uint8_t *data, size_t len, uint8_t out[32]);
int hal_crypto_sha512(const uint8_t *data, size_t len, uint8_t out[64]);
int hal_crypto_hmac_sha512(const uint8_t *key, size_t key_len, const uint8_t *msg, size_t msg_len,
			   uint8_t out[64]);
int hal_crypto_hkdf_sha256(const uint8_t ikm[32], const uint8_t salt[64], const char *info, uint8_t key[16]);
int hal_crypto_aes128_gcm_seal(const uint8_t key[16], const uint8_t iv[12], const uint8_t *in, size_t len,
			       uint8_t *out);
int hal_crypto_aes128_gcm_open(const uint8_t key[16], const uint8_t iv[12], const uint8_t *in, size_t len,
			       uint8_t *out);
int hal_crypto_random(uint8_t *out, size_t len);

/* Deterministic entropy injection for reproducible BIP-39 differential parity tests (1-shot or repeatable). */
void hal_crypto_set_next_bip39_entropy(const uint8_t entropy32[32]);
void hal_crypto_clear_next_bip39_entropy(void);

/* Persistent board Ed25519 identity key (0x54b3) — survives wipes; private key NEVER exported! */
int hal_crypto_identity_init(const uint8_t *opt_seed32, uint8_t pub32_out[32]);
int hal_crypto_identity_pubkey(uint8_t pub32_out[32]);
int hal_crypto_identity_sign(const uint8_t *msg, size_t len, uint8_t sig64[64]);
int hal_crypto_ed25519_verify(const uint8_t pub32[32], const uint8_t *msg, size_t len, const uint8_t sig64[64]);
int hal_crypto_ed25519_pubkey_from_seed(const uint8_t seed32[32], uint8_t pub32_out[32]);

/* Pure C RIPEMD-160 (zero OpenSSL legacy provider dependency). */
int device_ripemd160(const uint8_t *data, size_t len, uint8_t out[20]);

/* ---- 4. GPIO 4-SW / 4-LED Panel + PIN Engine + 0x8c Telemetry (hal_gpio_panel.c) ---- */

#define HAL_DEBOUNCE_MS            30u
#define HAL_HOLD_POLL_MS           50u
#define HAL_DEFAULT_RESET_CHORD_MS 3000u

typedef enum {
	HAL_GESTURE_NONE = 0,
	HAL_GESTURE_CLICK,
	HAL_GESTURE_LONG,
	HAL_GESTURE_CHORD_RESET,
	HAL_GESTURE_CHORD_MAINT,
	HAL_GESTURE_RELEASE,
} hal_gesture_t;

typedef enum {
	HAL_PIN_RES_OK = 0,
	HAL_PIN_RES_WRONG,
	HAL_PIN_RES_WAIT,
	HAL_PIN_RES_LOCKED,
} hal_pin_verify_result_t;

typedef void (*hal_telemetry_push_cb_t)(const uint8_t frame24[NU54_HW_TELEMETRY_SIZE],
					const nu54_hw_v2_telemetry *snap, void *ctx);

void hal_panel_init(void);
void hal_panel_on_power_cycle(void);
void hal_panel_set_push_cb(hal_telemetry_push_cb_t cb, void *ctx);
void hal_panel_set_telemetry_subscribed(bool subscribed);
bool hal_panel_is_telemetry_subscribed(void);

void hal_panel_set_device_mode(uint8_t mode);
uint8_t hal_panel_get_device_mode(void);
void hal_panel_set_ble_epoch(uint8_t epoch);
void hal_panel_set_progress(uint8_t pct);
void hal_panel_set_situation(uint8_t situation_id);

/* LED helpers wrapping real app/src/status_led.c */
void hal_panel_set_led_pattern(uint8_t pattern_id, uint8_t situation_id);
void hal_panel_clear_leds(void);
uint8_t hal_panel_led_mask(void);
uint8_t hal_panel_led_pattern(void);

/* Button simulation backed by real core/src/nu54_button.c */
hal_gesture_t hal_panel_press_button(uint8_t sw1_to_4, uint32_t hold_ms);
hal_gesture_t hal_panel_set_button_level(uint8_t sw1_to_4, bool pressed, uint32_t hold_ms);
hal_gesture_t hal_panel_press_chord(uint8_t sw_a, uint8_t sw_b, uint32_t hold_ms);
void hal_panel_set_reset_chord_ms(uint32_t chord_ms);
uint32_t hal_panel_get_reset_chord_ms(void);
void hal_panel_release_all(void);
const char *hal_gesture_name(hal_gesture_t g);

/* Strict runtime environment override integer parsers (hex 0x... or decimal, bounded). */
uint32_t hal_env_parse_u32(const char *val, uint32_t fallback, uint32_t min_val, uint32_t max_val);
uint64_t hal_env_parse_u64(const char *val, uint64_t fallback, uint64_t min_val, uint64_t max_val);

/* PIN entry & attempt logic backed by real nu54_pin_entry.c & nu54_pin_attempt.c + ITS 0x5472/0x5473 */
int hal_panel_pin_set(const char *pin4);
int hal_panel_pin_erase(void);
bool hal_panel_pin_is_set(void);
void hal_panel_pin_load_from_its(void);
/* Drives real nu54_pin_entry_t with SW1 taps + SW3 next + LED chase, verifies output matches pin4. */
int hal_panel_simulate_pin_entry(const char *pin4);
hal_pin_verify_result_t hal_panel_pin_verify(const char *pin4, bool lockable);
void hal_panel_pin_force_10x_lock(bool lockable);
int hal_panel_pin_mark_locked_returned(void);

uint8_t hal_panel_pin_fail_count(void);
uint32_t hal_panel_pin_wait_value(void); /* seconds, or 0x7fffffff locked, or 0x7ffffffe locked-returned */
uint8_t hal_panel_pin_locked_state(void); /* 0..3 */
bool hal_panel_pin_is_locked(void);
bool hal_panel_pin_is_locked_returned(void);

/* Interactive button-driven PIN entry session backed by real core/src/nu54_pin_entry.c */
typedef struct {
	const char *state;   /* "entering" | "done" | "error" */
	uint8_t entry;       /* 1 or 2 */
	uint8_t kept;        /* 0..4 */
	uint8_t current_digit; /* 0..9, current candidate digit for local simulator UI display ONLY */
	bool two_pass;
	bool notify_v2;
	const char *action;  /* "start" | "tap" | "next" | "clear" | "done" | "error" */
	const char *error;   /* NULL or "PIN_WEAK" | "PIN_MISMATCH" | "PIN_TIMEOUT" */
	char pin[NU54_PIN_LEN + 1]; /* 4-digit ASCII ONLY when state == "done", otherwise empty */
} hal_pin_entry_progress_t;

typedef void (*hal_pin_entry_cb_t)(const hal_pin_entry_progress_t *ev, void *ctx);

void hal_panel_set_pin_entry_cb(hal_pin_entry_cb_t cb, void *ctx);
bool hal_panel_pin_entry_active(void);
void hal_panel_pin_entry_start(bool virgin, bool two_pass);
void hal_panel_pin_entry_cancel(void);
bool hal_panel_pin_entry_handle_button(uint8_t sw1_to_4, hal_gesture_t gesture);
void hal_panel_pin_entry_poll(void);

/* Telemetry 24B 0x8c snapshot & emission */
void hal_panel_snapshot(nu54_hw_v2_telemetry *out);
int hal_panel_encode_telemetry(uint8_t out24[NU54_HW_TELEMETRY_SIZE]);
void hal_panel_emit_telemetry(void);

/* ---- 5. BLE GATT / Advertising / Framing (hal_ble_gatt.c) ---- */

typedef struct {
	bool disabled; /* true on boot_failed_closed */
	bool advertising;
	bool window_open; /* SW4 enrollment/registration window */
	uint32_t window_remaining_sec;
	nu54_adv_set active_set;
	char adv_name[NU54_ADV_OWNER_NAME_SIZE + 1]; /* "NU54 <6hex>\0" */
	uint8_t maker_data[NU54_ADV_OWNER_STATE_SIZE]; /* ff ff 4e 35 <flags> */
	uint8_t maker_payload[3]; /* 4e 35 <flags> */
	uint8_t ble_epoch;
} hal_ble_adv_snapshot_t;

typedef void (*hal_ble_adv_cb_t)(const hal_ble_adv_snapshot_t *adv, void *ctx);

void hal_ble_init(const uint8_t device_id32[32], bool owner_absent);
void hal_ble_set_adv_cb(hal_ble_adv_cb_t cb, void *ctx);
void hal_ble_set_disabled(bool disabled);
bool hal_ble_is_disabled(void);

void hal_ble_set_owner_absent(bool owner_absent);
void hal_ble_open_sw4_window(uint32_t duration_sec);
void hal_ble_close_sw4_window(void); /* H-06 immediate adv refresh (4e3501 -> 4e3500) */
void hal_ble_open_pairing_window(uint32_t duration_sec);
void hal_ble_tick(void);
void hal_ble_get_adv(hal_ble_adv_snapshot_t *out);

/* Link slots (NU54_LINK_MAX = 2) using real nu54_links.c */
int hal_ble_link_connect(int link_id, bool bonded, bool listening, uint16_t att_mtu);
int hal_ble_link_disconnect(int link_id);
int hal_ble_link_set_facts(int link_id, bool bonded, bool listening);
nu54_links_t *hal_ble_links(void);
uint16_t hal_ble_link_mtu(int link_id);
nu54_reassembler_t *hal_ble_link_reassembler(int link_id);

/* BLE fault injection */
void hal_ble_set_fault_drop_frame(bool enabled);
bool hal_ble_get_fault_drop_frame(void);
bool hal_ble_consume_drop_frame(void);

/* Fragmenter for outgoing Protocol v1 NUS bodies (uses real nu54_envelope_header + SHA-256 prefix) */
int hal_ble_frame_body(int link_id, const uint8_t *body, size_t body_len,
		       void (*emit_frag)(int link_id, const uint8_t *frag, size_t frag_len, void *ctx),
		       void *ctx);

/* ---- 6. NDJSON IPC Helpers (hal_ipc_ndjson.c) ---- */

void hal_hex_encode(const uint8_t *in, size_t len, char *out);
int hal_hex_decode(const char *hex, uint8_t *out, size_t max_len, size_t *out_len);

/* Minimal strict JSON object field extractors (zero external dependencies) */
bool hal_json_get_string(const char *json, const char *key, char *out, size_t out_cap);
bool hal_json_get_int64(const char *json, const char *key, int64_t *out);
bool hal_json_get_bool(const char *json, const char *key, bool *out);
bool hal_json_get_int_pair(const char *json, const char *key, int *a, int *b);

void hal_json_escape_write(FILE *fp, const char *s);
void hal_ipc_write_line(const char *line);
int hal_ipc_read_line(FILE *fp, char *buf, size_t cap);

#endif /* NU54_SIM_HAL_H */
