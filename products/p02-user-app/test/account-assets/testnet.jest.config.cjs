// The account asset reader against the public StableNet test network (testnet.smoke.ts). It uses the internet, so it
// refuses to load unless NU54_TESTNET_SMOKE=1 is set for this one run. `make test` never loads it. testnet-scenario.sh
// (make test-account-assets-testnet) runs it after sending the scenario's transactions; read checks alone:
//   NU54_TESTNET_SMOKE=1 NU54_SMOKE_ACCOUNT=0x… node ../../scripts/test-jest.cjs --runInBand --config test/account-assets/testnet.jest.config.cjs
const path = require('node:path');

if (process.env.NU54_TESTNET_SMOKE !== '1') {
  throw new Error('The StableNet testnet smoke reads a public network. Set NU54_TESTNET_SMOKE=1 to run it.');
}

module.exports = {...require('../../jest.config.js'), rootDir: path.resolve(__dirname, '../..'), roots: [__dirname],
  testMatch: ['**/*.smoke.ts'], testTimeout: 120_000};
