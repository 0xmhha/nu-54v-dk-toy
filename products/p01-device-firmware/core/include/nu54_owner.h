#ifndef NU54_OWNER_H
#define NU54_OWNER_H

#include "nu54_vault.h"
#include "nu54_transport_v2.h"

#define NU54_OWNER_CHALLENGE_SIZE 130
#define NU54_OWNER_STATUS_SIZE 77
#define NU54_OWNER_REGISTER 1
#define NU54_OWNER_REPLACE 2
#define NU54_OWNER_REVOKE 3
#define NU54_OWNER_RECOVER 4
#define NU54_OWNER_REPLACE_LOST 5
/* The longest a registration (or replacement) waits for its proof, SW1 and the PIN, by the board's
 * own clock. The phone's request may end later by the phone's clock when the board is behind it. */
#define NU54_OWNER_ENROLLMENT_SECONDS 300

typedef struct {
	int (*random)(uint8_t *, size_t);
	int (*hash)(const uint8_t *, size_t, uint8_t[32]);
	int (*verify)(const uint8_t *, size_t, const uint8_t[32], const uint8_t *, size_t);
} nu54_owner_crypto;

typedef struct {
	uint8_t record[NU54_OWNER_CHALLENGE_SIZE], epoch[16], peer[32];
	uint64_t generation, expiry;
	uint32_t prompt;
	bool issued, proven, independent;
} nu54_owner_enrollment;

/* Which phone may open an owner session: the enrolled owner, or `enrollment` while the board has no
 * owner (new, or released by a reset). A revoked owner leaves no one. Grants name no phone any more
 * (board-held-enrollment.md, decision 2 of 2026-12-02): the board passes NULL, and *pin is then
 * NULL while there is no owner, so that any phone opens the session and
 * nu54_owner_session_admits decides what it may ask. */
bool nu54_owner_session_pin(const nu54_vault *, const uint8_t enrollment[32], const uint8_t **pin);

/* The enrollment document (board-held-enrollment.md 4.1). Request: the op alone. Reply: the op, the
 * grant's length (2, big-endian) and the grant the board stores, byte for byte. */
#define NU54_OWNER_DOCUMENT_OP 0x86
#define NU54_OWNER_DOCUMENT_HEADER 3

/* Whether a management session may ask this. The registered owner's session may ask anything (each
 * handler checks its own rules). Any other phone's session (the board has no owner, and grants name
 * no phone) may ask only: the status (3), the enrollment document (0x86), the proof of a
 * registration (2), the operator's signed reset (0x7d, 0x7e), and, when the session was bound
 * while SW4's window was open (`window`), the start of a registration (1 with operation 1), the
 * registering phone's time (NU54_V2_CLOCK, kept until the registration completes) and its offer to
 * hear when SW1 took the registration (NU54_V2_APPROVAL_PROGRESS_OP). Every other
 * request, of every command, is refused. A recovery session (SW3) has its own list and does not come
 * here. */
bool nu54_owner_session_admits(const nu54_vault *, const uint8_t peer[32], nu54_v2_command,
			       const uint8_t *payload, size_t length, bool window);
int nu54_owner_status(const nu54_vault *, const nu54_owner_crypto *, const nu54_owner_enrollment *,
		      uint8_t [NU54_OWNER_STATUS_SIZE]);

/* Status byte 4: bit 0 is the backup flag; bit 1 reports an empty legacy BLE bond store. Commercial
 * owner phones never bond (owner authority is the C1 TLS generation), so the board clears every
 * legacy bond and reports here that none is left for a previous phone. */
#define NU54_OWNER_STATUS_BACKUP 0x01
#define NU54_OWNER_STATUS_BONDS_CLEAR 0x02
void nu54_owner_status_bonds(uint8_t status[NU54_OWNER_STATUS_SIZE], bool clear);
int nu54_owner_begin(nu54_owner_enrollment *, const nu54_vault *, const nu54_owner_crypto *,
		     const nu54_v2_link *, const nu54_v2_request *, uint64_t now, const uint8_t enrollment_peer[32]);
int nu54_owner_begin_lost(nu54_owner_enrollment *, const nu54_vault *, const nu54_owner_crypto *,
			  const nu54_v2_link *, const nu54_v2_request *, uint64_t now);
int nu54_owner_prove(nu54_owner_enrollment *, const nu54_vault *, const nu54_owner_crypto *,
		     const nu54_v2_link *, const nu54_v2_request *, uint64_t now, uint32_t prompt);
int nu54_owner_authorize_lost(nu54_owner_enrollment *, const nu54_vault *, const nu54_v2_link *, uint64_t,
			      int (*verify)(const uint8_t *, size_t, const uint8_t [64]), const uint8_t [64]);
int nu54_owner_confirm(nu54_owner_enrollment *, nu54_vault *, const nu54_v2_link *, uint64_t now,
		       uint32_t prompt, bool approved);
void nu54_owner_cancel(nu54_owner_enrollment *);

#endif
