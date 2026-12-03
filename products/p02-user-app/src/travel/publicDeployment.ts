// The regular Metro release transform binds the approved distributor input.
export const approvedTravelOrigin: string = '';

// Optional loopback/emulator dev or demo gateway origin injected via NU54_P09_DEV_ORIGIN.
// Release builds leave this empty so strict HTTPS and SPKI-pinned native mTLS remain fail-closed.
export const devTravelOrigin: string = '';
