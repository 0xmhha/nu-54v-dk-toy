#ifndef DEVICE_INSTALL_H
#define DEVICE_INSTALL_H

#include "device_tls_v2.h"
#include "nu54_install.h"
#include "nu54_running_firmware.h"

bool device_install_required(void);
int device_install_init(void);
int device_install_bound_offer(const uint8_t exporter[32], uint8_t output[NU54_INSTALL_BOUND_OFFER_SIZE]);
int device_install_public_pins(uint8_t output[64]);
bool device_install_distinct_station(const mbedtls_x509_crt *);
int device_install_load(const uint8_t *, size_t, mbedtls_x509_crt *, mbedtls_x509_crt *,
			mbedtls_pk_context *, device_tls_v2_profile [2]);
#if defined(CONFIG_NU54_SPENDING_PROFILE)
/* The spending profile keeps the accepted grant in protected storage and uses it again after a
 * restart, without the operator. Call restore once at start, after an interrupted reset was
 * finished: 0 with the grant in use, 1 with none. `bundle` is working space for the grant. The
 * stored grant must be the one the floor was committed for and must fit the owner's generation.
 *
 * The board has no clock that runs without power. It saves its time every
 * CONFIG_NU54_CLOCK_SAVE_SECONDS and at the grant's end (keep_time; returns the milliseconds to the
 * next call, or -1 when there is nothing to keep) and continues from the saved time, so its clock
 * is late by the time it was off and by what passed since the last save. Without the phone it is
 * never early. */
int device_install_restore(uint8_t *bundle, size_t capacity, mbedtls_x509_crt *, mbedtls_x509_crt *,
			   mbedtls_pk_context *, device_tls_v2_profile [2]);
int64_t device_install_keep_time(void);
/* The enrollment document (board-held-enrollment.md 4.1): the grant in use, as it is stored, read
 * back and checked against the committed floor, so that a copy that is not the grant in use (a
 * write that failed, an older one) is never given out. 0 with *length set, else -1. */
int device_install_document(uint8_t *bundle, size_t capacity, size_t *length);
/* The registered owner's phone tells the time; the caller has checked who asks. Forward only,
 * before the grant's end, not from a session older than CONFIG_NU54_CLOCK_SESSION_SECONDS, saved
 * before it is used. Returns one of the results of nu54_install_clock_set with the reply written,
 * or -1. After NU54_CLOCK_MOVED the latest possible time may be earlier than it was.
 *
 * Since its last start the board lets the phone move the clock by CONFIG_NU54_CLOCK_FREE_SECONDS
 * at the most without SW1; a move beyond that returns NU54_CLOCK_BUTTON and changes nothing. With
 * `button` the caller says that SW1 was pressed for this message. The message is then taken as of
 * the moment it arrived: the board adds the seconds it has run since to the phone's time, and the
 * distance to the latest possible time is the one the message had on arrival. So a message that
 * waited for the button brings no older time than one that did not wait, and no wider interval.
 *
 * `hold_seconds` is the running time for which an order that is open now must stay open whatever
 * the new time says (device_order_hold_seconds). It is saved in the same write as the time, so
 * that a restart right after the move keeps it. */
/* The answer to a time message that moves nothing now, with the board's time as it is. */
void device_install_clock_answer(int result, uint8_t reply[NU54_CLOCK_SET_REPLY_SIZE]);
int device_install_set_time(const nu54_install_clock_told *told, bool button, uint64_t hold_seconds,
			    uint8_t reply[NU54_CLOCK_SET_REPLY_SIZE]);
/* Call when an order is approved, before its signature is stored or sent: the order must count as
 * open for `hold_seconds` of running time from now, whatever the time says later and through a
 * restart (device_order_hold_approved has the reason). Saved as a board time with the time the
 * board has now. Returns -1 when the storage refuses the write; the caller then approves nothing. */
int device_install_hold_order(uint64_t hold_seconds);
/* The running time, in seconds, that is left of the hold the storage has. Asked once at start,
 * with or without a grant in use; a restart found the time it saved last, so this is at least
 * what was left when the power went. */
uint64_t device_install_order_hold(void);
#endif
/* A factory reset: removes the stored grant and the saved time and ends the grant in use. The
 * floors stay. Safe to repeat after a power cut. */
int device_install_forget(void);
const nu54_install_policy *device_install_policy(void);
const uint8_t *device_install_payer(void);
uint64_t device_install_now(void);
uint64_t device_install_earliest(void);
int device_install_fence_wallet_expiry(uint64_t expiry);
uint64_t device_install_wallet_replay_floor(void);
int device_install_fence_receipt_expiry(uint64_t expiry);
int device_install_public_authority(uint8_t [65]);
int device_install_verify_authority(const uint8_t *, size_t, const uint8_t [64]);
#if defined(CONFIG_NU54_EXPERIMENTAL_RENTAL_JOURNAL_PS)
#define NU54_RENTAL_INSTALL_OP 0x74
#define NU54_RENTAL_INSTALL_BODY_SIZE 375
#define NU54_RENTAL_INSTALL_WIRE_SIZE (NU54_RENTAL_INSTALL_BODY_SIZE + 64)
int device_install_rental_ack(const uint8_t [NU54_RENTAL_INSTALL_WIRE_SIZE],
			      uint8_t [NU54_RENTAL_INSTALL_WIRE_SIZE]);
#endif
int device_install_running_firmware(uint64_t generation, uint8_t [NU54_RUNNING_FIRMWARE_REPLY_SIZE]);
int device_install_rental_review(const nu54_local_approval *, const nu54_v2_link *,
    const nu54_v2_request *, const uint8_t [32], uint8_t [NU54_V2_RENTAL_REVIEW_RECEIPT_SIZE]);
int device_install_rental_decision(const nu54_v2_link *, uint64_t generation, const uint8_t review_hash[32],
    const uint8_t *payer_signature, uint8_t output[NU54_W10_DECISION_SIZE]);
int device_install_update_ack(const uint8_t [48], uint8_t [180]);
int device_install_check_hd(const uint8_t *, size_t);
void device_install_consume_offer(void);
int device_install_sign(const uint8_t [32], uint8_t [64]);
#if defined(CONFIG_NU54_SPENDING_PROFILE)
/* Signs only the fixed-size account statement with the board identity key. */
int device_install_account_statement(const uint8_t *statement, size_t length, uint8_t [64]);
#endif
#if defined(CONFIG_NU54_HW_V2)
/* Non-exportable persistent Ed25519 hardware identity key (PSA slot 0x54b3) unified across 0x85 & 0x8d. */
int device_install_ed25519_public(uint8_t pub32[32]);
int device_install_ed25519_sign(const uint8_t *msg, size_t len, uint8_t sig64[64]);
int device_install_ed25519_verify(const uint8_t pub32[32], const uint8_t *msg, size_t len, const uint8_t sig64[64]);
#endif
int device_install_independent_finality_key(const uint8_t [65]);
bool device_install_independent_peer(const uint8_t [32]);
int device_install_verify_recovery(const uint8_t *, size_t, const uint8_t [64]);
int device_install_verify_display(const uint8_t *, size_t, const uint8_t [64]);

#endif
