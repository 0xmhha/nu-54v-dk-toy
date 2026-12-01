// The enrollment authority keys a build binds (build-tools/enrollment-authority.js) and how the app takes them
// (boardEnrollment.ts enrollmentAuthorities): the same rules on both sides.
const {transformFileSync} = require('@babel/core');
const path = require('node:path');
const {Buffer} = require('node:buffer');
const {p256} = require('@noble/curves/p256');

const {enrollmentAuthorities: bound} = require('../build-tools/enrollment-authority');
const {enrollmentAuthorities} = require('../src/wallet/boardEnrollment');

const target = path.resolve(__dirname, '../src/wallet/enrollmentAuthorityDeployment.ts');
const point = n => Buffer.from(p256.getPublicKey(new Uint8Array(32).fill(n), false)).toString('hex');
const current = point(1), next = point(2);

function compile(value) {
  const prior = process.env.NU54_INSTALL_AUTHORITY_HEX;
  try {
    if (value === undefined) delete process.env.NU54_INSTALL_AUTHORITY_HEX;
    else process.env.NU54_INSTALL_AUTHORITY_HEX = value;
    return transformFileSync(target, {configFile: path.resolve(__dirname, '../babel.config.js')}).code;
  } finally {
    if (prior === undefined) delete process.env.NU54_INSTALL_AUTHORITY_HEX;
    else process.env.NU54_INSTALL_AUTHORITY_HEX = prior;
  }
}

test('the repository binds no authority, and the app then trusts none', () => {
  expect(compile(undefined).replace(/\s/g, '')).toContain('approvedEnrollmentAuthorities=exports.approvedEnrollmentAuthorities=undefined;');
  expect(compile('').replace(/\s/g, '')).toContain('approvedEnrollmentAuthorities=exports.approvedEnrollmentAuthorities=undefined;');
  expect(enrollmentAuthorities(undefined)).toEqual([]);
});

test('the firmware variable binds one key, or the current key and the next', () => {
  expect(compile(current)).toContain(current);
  const both = compile(`${current}, ${next.toUpperCase()}`);
  expect(both).toContain(current);
  expect(both).toContain(next);
  expect(bound(`${current},${next}`)).toEqual([current, next]);
  expect(enrollmentAuthorities([current, next])).toEqual([current, next]);
});

test('a value the app would refuse stops the bundle, and the app refuses it too', () => {
  const offCurve = '04' + '11'.repeat(64);
  for (const bad of [offCurve, current.slice(2), '02' + current.slice(4, 68), `${current},${current}`, `${current},${next},${point(3)}`, `${current},`, 'x'])
    expect(() => compile(bad)).toThrow('NU54_INSTALL_AUTHORITY_HEX');
  for (const bad of [[offCurve], [current.slice(2)], [current, current], [current, next, point(3)], [], [current.toUpperCase()]])
    expect(enrollmentAuthorities(bad)).toEqual([]);
});
