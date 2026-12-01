// The account asset reader against Anvil (assets.anvil.ts). Needs Foundry's anvil on PATH (or ANVIL=path); no network.
//   cd products/p02-user-app && node ../../scripts/test-jest.cjs --runInBand --config test/account-assets/anvil.jest.config.cjs
const path = require('node:path');

module.exports = {...require('../../jest.config.js'), rootDir: path.resolve(__dirname, '../..'), roots: [__dirname],
  testMatch: ['**/*.anvil.ts'], testTimeout: 60_000};
