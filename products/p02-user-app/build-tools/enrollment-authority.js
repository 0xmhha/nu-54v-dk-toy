const path = require('node:path');
const {p256} = require('@noble/curves/p256');

// Binds the enrollment authority keys the app checks a board's grant with (src/wallet/enrollmentAuthorityDeployment.ts,
// board-held-enrollment.md 3.2). NU54_INSTALL_AUTHORITY_HEX is the variable the firmware build pins its authority with
// (CONFIG_NU54_INSTALL_AUTHORITY_HEX; `enroll_board.py authority-pin` prints it), so one export serves both builds.
// The app takes up to two points separated by a comma: the current key and the next, while boards are moved from one to
// the other. The firmware takes one point, so a build of both with two points stops at the firmware (fw.py).
// Unset or empty, nothing is bound. A value the app would refuse (enrollmentAuthorities in boardEnrollment.ts) stops
// the bundle instead.

const fail = () => { throw new Error('NU54_INSTALL_AUTHORITY_HEX: not one or two uncompressed P-256 points (04 and 128 hex digits), separated by a comma'); };

function enrollmentAuthorities(value) {
  if (value === undefined || value === '') return undefined;
  if (typeof value !== 'string') fail();
  const points = value.split(',').map(point => point.trim().toLowerCase());
  if (points.length > 2 || new Set(points).size !== points.length) fail();
  for (const point of points) {
    if (!/^04[0-9a-f]{128}$/.test(point)) fail();
    try { p256.ProjectivePoint.fromHex(point).assertValidity(); } catch { fail(); }
  }
  return points;
}

function inlineEnrollmentAuthorities({types}, {authorities}) {
  const target = path.resolve(__dirname, '../src/wallet/enrollmentAuthorityDeployment.ts');
  return {
    visitor: {
      VariableDeclarator(declaration, state) {
        if (state.filename === target && declaration.node.id.name === 'approvedEnrollmentAuthorities' && authorities !== undefined)
          declaration.node.init = types.valueToNode(authorities);
      },
    },
  };
}

module.exports = {enrollmentAuthorities, inlineEnrollmentAuthorities};
