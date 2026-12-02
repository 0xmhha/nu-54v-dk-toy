// The enrollment authority keys this build trusts (board-held-enrollment.md 3.2): the uncompressed P-256 points whose
// signature on a board's grant makes it a board of this operator. The bundler binds them from NU54_INSTALL_AUTHORITY_HEX,
// the variable the firmware build takes its CONFIG_NU54_INSTALL_AUTHORITY_HEX from (build-tools/enrollment-authority.js);
// a comma between two points trusts both, as for a change of keys. Unset, the list stays undefined, which is what the
// repository ships: such a build finds boards but registers none.
export const approvedEnrollmentAuthorities: readonly string[] | undefined = undefined;
