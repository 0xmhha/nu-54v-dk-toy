// The simulator host of ../simulator with a board whose replies can be changed: mockBoardHost.test.ts.
// Used by scripts/simulate_user_app_mock_board.py only.
module.exports = {...require('../simulator/jest.config.cjs'), roots: [__dirname], testMatch: ['**/mockBoardHost.test.ts']};
