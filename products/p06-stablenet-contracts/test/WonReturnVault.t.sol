// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Test} from "forge-std/Test.sol";
import {ChargeTypes} from "../src/charge/ChargeTypes.sol";
import {ChargeGovernance} from "../src/charge/ChargeGovernance.sol";
import {RedeemTypes} from "../src/charge/RedeemTypes.sol";
import {WonReturnVault} from "../src/charge/WonReturnVault.sol";
import {TestKRW3009} from "../src/test-token/TestKRW3009.sol";
import {TestToken3009} from "../src/test-token/TestToken3009.sol";

contract MockWKRC18 is TestToken3009 {
    constructor(address owner_) TestToken3009(owner_, "Wrapped KRW Coin", "WKRC", 18) {}
}

contract WonReturnVaultTest is Test {
    uint256 internal constant WON_CHAIN = 8283;
    uint256 internal constant SEPOLIA_CHAIN = 11155111;

    uint256 internal constant RELAY_KEY = 0xA001;
    uint256 internal constant QUOTER_KEY = 0xA002;
    uint256 internal constant WITNESS_KEY = 0xA003;
    uint256 internal constant PAUSER_KEY = 0xA004;
    uint256 internal constant SIGNER1_KEY = 0xA005;
    uint256 internal constant SIGNER2_KEY = 0xA006;
    uint256 internal constant SIGNER3_KEY = 0xA007;
    uint256 internal constant BOARD_KEY = 0xB0A2D1;

    uint256 internal constant RATE = 140_000; // 1,400.00 won per 1 USDC
    uint256 internal constant WON = 100; // 1 won in 0.01 won units
    uint256 internal constant MIN_WON = 1_000 * WON;
    uint256 internal constant MAX_WON = 500_000 * WON;

    bytes32 internal constant ORIGIN_DEPOSIT = keccak256("origin-deposit-1");
    bytes32 internal constant SEPOLIA_BLOCK = keccak256("sepolia-block-100");

    TestKRW3009 internal krw;
    WonReturnVault internal vault;
    address internal board;
    address internal beneficiary = address(0xBE0EF1C1);
    address internal reserveSink = address(0x510000);
    address internal treasury = address(0x7EA5);
    address internal stranger = address(0x5712A);
    uint256 internal saltSeq;

    function setUp() public {
        vm.warp(1_800_000_000);
        vm.chainId(WON_CHAIN);
        board = vm.addr(BOARD_KEY);
        krw = new TestKRW3009(address(this));
        vault = new WonReturnVault(
            _keys(),
            WonReturnVault.Config({
                asset: address(krw),
                assetDecimals: 2,
                reserveSink: reserveSink,
                treasury: treasury,
                chainId: WON_CHAIN,
                minWon: MIN_WON,
                maxWon: MAX_WON,
                minRate: RATE - 5_000,
                maxRate: RATE + 5_000
            })
        );
        krw.mint(board, 1_000_000 * WON);
    }

    function _keys() internal pure returns (ChargeGovernance.Keys memory) {
        return ChargeGovernance.Keys({
            relay: vm.addr(RELAY_KEY),
            quoter: vm.addr(QUOTER_KEY),
            witness: vm.addr(WITNESS_KEY),
            pauser: vm.addr(PAUSER_KEY),
            signers: [vm.addr(SIGNER1_KEY), vm.addr(SIGNER2_KEY), vm.addr(SIGNER3_KEY)]
        });
    }

    function _sign(uint256 key, bytes32 digest) internal pure returns (bytes memory) {
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(key, digest);
        return abi.encodePacked(r, s, v);
    }

    function _two(string memory kind, bytes32 subject, uint256 round, uint256 until)
        internal
        view
        returns (bytes[2] memory)
    {
        bytes32 digest = vault.actionDigest(keccak256(bytes(kind)), subject, round, until);
        return [_sign(SIGNER1_KEY, digest), _sign(SIGNER2_KEY, digest)];
    }

    function _quote(uint256 wonAmount) internal returns (RedeemTypes.RedeemOrderQuote memory q) {
        q = RedeemTypes.RedeemOrderQuote({
            originDepositId: ORIGIN_DEPOSIT,
            board: board,
            beneficiary: beneficiary,
            wonAmount: wonAmount,
            usdcAmount: RedeemTypes.usdcFor(wonAmount, RATE),
            rate: RATE,
            quoteExpiry: uint64(block.timestamp + 10 minutes),
            salt: bytes32(++saltSeq)
        });
    }

    function _signTransferAuth(
        TestToken3009 token,
        address to,
        uint256 value,
        uint256 validAfter,
        uint256 validBefore,
        bytes32 nonce
    ) internal view returns (uint8 v, bytes32 r, bytes32 s) {
        bytes32 structHash = keccak256(
            abi.encode(token.TRANSFER_WITH_AUTHORIZATION_TYPEHASH(), board, to, value, validAfter, validBefore, nonce)
        );
        bytes32 digest = keccak256(abi.encodePacked(hex"1901", token.DOMAIN_SEPARATOR(), structHash));
        return vm.sign(BOARD_KEY, digest);
    }

    function _signReceiveAuth(
        TestKRW3009 token,
        address to,
        uint256 value,
        uint256 validAfter,
        uint256 validBefore,
        bytes32 nonce
    ) internal view returns (uint8 v, bytes32 r, bytes32 s) {
        bytes32 structHash = keccak256(
            abi.encode(token.RECEIVE_WITH_AUTHORIZATION_TYPEHASH(), board, to, value, validAfter, validBefore, nonce)
        );
        bytes32 digest = keccak256(abi.encodePacked(hex"1901", token.DOMAIN_SEPARATOR(), structHash));
        return vm.sign(BOARD_KEY, digest);
    }

    struct AuthSig {
        uint256 validAfter;
        uint256 validBefore;
        bytes32 nonce;
        uint8 v;
        bytes32 r;
        bytes32 s;
    }

    function _transferAuth(TestToken3009 token, uint256 value, uint256 validBefore, bytes32 nonce)
        internal
        view
        returns (AuthSig memory auth)
    {
        auth.validAfter = block.timestamp - 1;
        auth.validBefore = validBefore;
        auth.nonce = nonce;
        (auth.v, auth.r, auth.s) = _signTransferAuth(token, address(vault), value, auth.validAfter, validBefore, nonce);
    }

    function _initiateWithTransferAuth(RedeemTypes.RedeemOrderQuote memory q) internal returns (bytes32 redeemId) {
        bytes32 digest = vault.quoteDigest(q);
        bytes memory quoterSig = _sign(QUOTER_KEY, digest);
        AuthSig memory auth = _transferAuth(krw, q.wonAmount, q.quoteExpiry, keccak256(abi.encode("auth", digest)));
        redeemId = vault.initiateRedeemWithAuthorization(
            q, quoterSig, auth.validAfter, auth.validBefore, auth.nonce, auth.v, auth.r, auth.s
        );
    }

    // ---- Happy paths ----

    function testInitiateWithTransferAuthorizationEmitsAndLocks() public {
        RedeemTypes.RedeemOrderQuote memory q = _quote(140_000 * WON); // 100 USDC exact
        assertEq(q.usdcAmount, 100e6);
        bytes32 expectedId = vault.quoteDigest(q);
        bytes memory quoterSig = _sign(QUOTER_KEY, expectedId);
        AuthSig memory auth = _transferAuth(krw, q.wonAmount, q.quoteExpiry, keccak256("nonce-1"));

        vm.expectEmit(true, true, true, true, address(vault));
        emit WonReturnVault.RedeemInitiated(
            expectedId, q.originDepositId, q.board, q.beneficiary, q.wonAmount, q.usdcAmount, q.rate, q.quoteExpiry
        );
        bytes32 redeemId = vault.initiateRedeemWithAuthorization(
            q, quoterSig, auth.validAfter, auth.validBefore, auth.nonce, auth.v, auth.r, auth.s
        );
        assertEq(redeemId, expectedId);
        assertTrue(vault.initiated(redeemId));
        assertEq(vault.totalLocked(), q.wonAmount);
        assertEq(krw.balanceOf(address(vault)), q.wonAmount);
        assertEq(krw.balanceOf(board), 1_000_000 * WON - q.wonAmount);

        WonReturnVault.RedeemRecord memory rec = vault.redeemOf(redeemId);
        assertEq(rec.originDepositId, ORIGIN_DEPOSIT);
        assertEq(rec.board, board);
        assertEq(rec.beneficiary, beneficiary);
        assertEq(rec.wonAmount, q.wonAmount);
        assertEq(rec.assetAmount, q.wonAmount);
        assertEq(rec.usdcAmount, 100e6);
        assertEq(rec.rate, RATE);
        assertEq(uint8(rec.state), uint8(WonReturnVault.State.Locked));
    }

    function testInitiateWithReceiveAuthorization() public {
        RedeemTypes.RedeemOrderQuote memory q = _quote(70_000 * WON);
        bytes32 expectedId = vault.quoteDigest(q);
        bytes memory quoterSig = _sign(QUOTER_KEY, expectedId);
        uint256 validAfter = block.timestamp - 1;
        uint256 validBefore = q.quoteExpiry;
        bytes32 nonce = keccak256("receive-nonce-1");
        (uint8 v, bytes32 r, bytes32 s) =
            _signReceiveAuth(krw, address(vault), q.wonAmount, validAfter, validBefore, nonce);

        bytes32 redeemId =
            vault.initiateRedeemWithReceiveAuthorization(q, quoterSig, validAfter, validBefore, nonce, v, r, s);
        assertEq(redeemId, expectedId);
        assertEq(vault.totalLocked(), q.wonAmount);
        assertEq(krw.balanceOf(address(vault)), q.wonAmount);
    }

    function testInitiateDirectWith18DecimalWKRC() public {
        MockWKRC18 wkrc = new MockWKRC18(address(this));
        WonReturnVault wkrcVault = new WonReturnVault(
            _keys(),
            WonReturnVault.Config({
                asset: address(wkrc),
                assetDecimals: 18,
                reserveSink: reserveSink,
                treasury: treasury,
                chainId: WON_CHAIN,
                minWon: MIN_WON,
                maxWon: MAX_WON,
                minRate: RATE,
                maxRate: RATE
            })
        );
        assertEq(wkrcVault.unitScale(), 1e16);

        uint256 wonAmount = 14_000 * WON; // 14,000.00 won = 10 USDC
        uint256 assetAmount = wonAmount * 1e16;
        wkrc.mint(board, assetAmount);

        RedeemTypes.RedeemOrderQuote memory q = _quote(wonAmount);
        bytes memory quoterSig = _sign(QUOTER_KEY, wkrcVault.quoteDigest(q));
        vm.prank(board);
        wkrc.approve(address(wkrcVault), assetAmount);

        bytes32 redeemId = wkrcVault.initiateRedeem(q, quoterSig);
        assertEq(wkrc.balanceOf(address(wkrcVault)), assetAmount);
        assertEq(wkrcVault.totalLocked(), assetAmount);
        assertEq(wkrcVault.redeemOf(redeemId).assetAmount, assetAmount);
    }

    // ---- Completion & Treasury Sweep ----

    function testCompleteRedeemByRelayAndWitnessSweepsToReserveSink() public {
        RedeemTypes.RedeemOrderQuote memory q = _quote(140_000 * WON);
        bytes32 redeemId = _initiateWithTransferAuth(q);

        uint256 until = block.timestamp + 1 hours;
        bytes memory witnessSig = _sign(WITNESS_KEY, vault.completeDigest(redeemId, SEPOLIA_BLOCK, until));

        // Non-relay is rejected.
        vm.prank(stranger);
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        vault.completeRedeem(redeemId, SEPOLIA_BLOCK, until, witnessSig);

        // Forged witness signature is rejected.
        bytes memory badWitnessSig = _sign(QUOTER_KEY, vault.completeDigest(redeemId, SEPOLIA_BLOCK, until));
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        vault.completeRedeem(redeemId, SEPOLIA_BLOCK, until, badWitnessSig);

        // Relay + witness completes and sweeps to reserveSink.
        vm.expectEmit(true, true, false, true, address(vault));
        emit WonReturnVault.RedeemCompleted(redeemId, reserveSink, q.wonAmount, q.wonAmount, SEPOLIA_BLOCK);
        vm.prank(vm.addr(RELAY_KEY));
        vault.completeRedeem(redeemId, SEPOLIA_BLOCK, until, witnessSig);

        assertEq(vault.totalLocked(), 0);
        assertEq(krw.balanceOf(address(vault)), 0);
        assertEq(krw.balanceOf(reserveSink), q.wonAmount);
        assertEq(uint8(vault.redeemOf(redeemId).state), uint8(WonReturnVault.State.Completed));

        // Cannot complete or refund again.
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        vault.completeRedeem(redeemId, SEPOLIA_BLOCK, until, witnessSig);
    }

    function testCompleteRedeemBySigners() public {
        RedeemTypes.RedeemOrderQuote memory q = _quote(50_000 * WON);
        bytes32 redeemId = _initiateWithTransferAuth(q);
        uint256 until = block.timestamp + 1 days;
        bytes[2] memory sigs = _two("completeRedeem", keccak256(abi.encode(redeemId, SEPOLIA_BLOCK)), 0, until);

        vault.completeRedeemBySigners(redeemId, SEPOLIA_BLOCK, until, sigs);
        assertEq(krw.balanceOf(reserveSink), q.wonAmount);
        assertEq(vault.totalLocked(), 0);
    }

    // ---- Timeout Recovery / 2-of-3 Refund ----

    function testRefundRedeemBySignersAfterTimeout() public {
        RedeemTypes.RedeemOrderQuote memory q = _quote(100_000 * WON);
        bytes32 redeemId = _initiateWithTransferAuth(q);
        uint64 opensAt = vault.refundOpensAt(redeemId);
        assertEq(opensAt, q.quoteExpiry + vault.REDEEM_WINDOW() + vault.SIGNED_REFUND_DELAY());

        // Before unlock timestamp -> reverts InvalidTime.
        vm.warp(opensAt - 1);
        uint256 until = block.timestamp + 1 days;
        bytes[2] memory sigs = _two("refundRedeem", keccak256(abi.encode(redeemId, SEPOLIA_BLOCK)), 0, until);
        vm.expectRevert(ChargeGovernance.InvalidTime.selector);
        vault.refundRedeemBySigners(redeemId, SEPOLIA_BLOCK, until, sigs);

        // At unlock timestamp -> refunds locked KRWC back to board.
        vm.warp(opensAt);
        uint256 boardBefore = krw.balanceOf(board);
        vm.expectEmit(true, true, false, true, address(vault));
        emit WonReturnVault.RedeemRefunded(redeemId, board, q.wonAmount, q.wonAmount);
        vault.refundRedeemBySigners(redeemId, SEPOLIA_BLOCK, until, sigs);

        assertEq(krw.balanceOf(board), boardBefore + q.wonAmount);
        assertEq(vault.totalLocked(), 0);
        assertEq(uint8(vault.redeemOf(redeemId).state), uint8(WonReturnVault.State.Refunded));
        assertEq(vault.refundOpensAt(redeemId), 0);

        // Second refund reverts InvalidState.
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        vault.refundRedeemBySigners(redeemId, SEPOLIA_BLOCK, until, sigs);
    }

    // ---- Attack Cases ----

    function testReplayRejectedEvenWithFreshAuthNonce() public {
        RedeemTypes.RedeemOrderQuote memory q = _quote(70_000 * WON);
        _initiateWithTransferAuth(q);

        bytes memory quoterSig = _sign(QUOTER_KEY, vault.quoteDigest(q));
        bytes32 nonce2 = keccak256("fresh-nonce");
        (uint8 v, bytes32 r, bytes32 s) =
            _signTransferAuth(krw, address(vault), q.wonAmount, block.timestamp - 1, q.quoteExpiry, nonce2);
        vm.expectRevert(WonReturnVault.AlreadyInitiated.selector);
        vault.initiateRedeemWithAuthorization(q, quoterSig, block.timestamp - 1, q.quoteExpiry, nonce2, v, r, s);
    }

    function testForgedQuoterAndBadBoundsRejected() public {
        // Forged quoter signature.
        {
            RedeemTypes.RedeemOrderQuote memory q2 = _quote(70_000 * WON);
            bytes memory forgedSig = _sign(WITNESS_KEY, vault.quoteDigest(q2));
            (uint8 v, bytes32 r, bytes32 s) = _signTransferAuth(
                krw, address(vault), q2.wonAmount, block.timestamp - 1, q2.quoteExpiry, keccak256("n2")
            );
            vm.expectRevert(ChargeGovernance.Unauthorized.selector);
            vault.initiateRedeemWithAuthorization(
                q2, forgedSig, block.timestamp - 1, q2.quoteExpiry, keccak256("n2"), v, r, s
            );
        }

        // Over-quoted USDC (1 micro-USDC above floor) rejected even if quoter signed it.
        {
            RedeemTypes.RedeemOrderQuote memory qOver = _quote(1_000 * WON);
            qOver.usdcAmount = RedeemTypes.usdcFor(qOver.wonAmount, qOver.rate) + 1;
            bytes memory overSig = _sign(QUOTER_KEY, vault.quoteDigest(qOver));
            (uint8 v, bytes32 r, bytes32 s) = _signTransferAuth(
                krw, address(vault), qOver.wonAmount, block.timestamp - 1, qOver.quoteExpiry, keccak256("nOver")
            );
            vm.expectRevert(WonReturnVault.InvalidQuote.selector);
            vault.initiateRedeemWithAuthorization(
                qOver, overSig, block.timestamp - 1, qOver.quoteExpiry, keccak256("nOver"), v, r, s
            );
        }

        // Rate out of bounds.
        {
            RedeemTypes.RedeemOrderQuote memory qBadRate = _quote(70_000 * WON);
            qBadRate.rate = RATE + 10_000;
            qBadRate.usdcAmount = RedeemTypes.usdcFor(qBadRate.wonAmount, qBadRate.rate);
            bytes memory rateSig = _sign(QUOTER_KEY, vault.quoteDigest(qBadRate));
            (uint8 v, bytes32 r, bytes32 s) = _signTransferAuth(
                krw, address(vault), qBadRate.wonAmount, block.timestamp - 1, qBadRate.quoteExpiry, keccak256("nRate")
            );
            vm.expectRevert(WonReturnVault.InvalidRate.selector);
            vault.initiateRedeemWithAuthorization(
                qBadRate, rateSig, block.timestamp - 1, qBadRate.quoteExpiry, keccak256("nRate"), v, r, s
            );
        }
    }

    function testExpiredQuoteAndPauseUnpauseRejectedAndRestored() public {
        // Expired quote.
        {
            RedeemTypes.RedeemOrderQuote memory qExp = _quote(70_000 * WON);
            bytes memory expSig = _sign(QUOTER_KEY, vault.quoteDigest(qExp));
            uint256 validBefore = qExp.quoteExpiry + 10 minutes;
            (uint8 v, bytes32 r, bytes32 s) = _signTransferAuth(
                krw, address(vault), qExp.wonAmount, block.timestamp - 1, validBefore, keccak256("nExp")
            );
            vm.warp(qExp.quoteExpiry + 1);
            vm.expectRevert(ChargeGovernance.InvalidTime.selector);
            vault.initiateRedeemWithAuthorization(
                qExp, expSig, block.timestamp - 1, validBefore, keccak256("nExp"), v, r, s
            );
        }

        // Paused state blocks new initiations, unpausing restores.
        {
            vm.prank(vm.addr(PAUSER_KEY));
            vault.pauseRedeems();
            RedeemTypes.RedeemOrderQuote memory qPaused = _quote(70_000 * WON);
            bytes memory pausedSig = _sign(QUOTER_KEY, vault.quoteDigest(qPaused));
            (uint8 v, bytes32 r, bytes32 s) = _signTransferAuth(
                krw, address(vault), qPaused.wonAmount, block.timestamp - 1, qPaused.quoteExpiry, keccak256("nPaused")
            );
            vm.expectRevert(WonReturnVault.RedeemsPaused.selector);
            vault.initiateRedeemWithAuthorization(
                qPaused, pausedSig, block.timestamp - 1, qPaused.quoteExpiry, keccak256("nPaused"), v, r, s
            );

            uint256 unpauseUntil = block.timestamp + 1 days;
            vault.unpauseRedeems(unpauseUntil, _two("unpauseRedeems", bytes32(0), vault.pauseRound(), unpauseUntil));
            vault.initiateRedeemWithAuthorization(
                qPaused, pausedSig, block.timestamp - 1, qPaused.quoteExpiry, keccak256("nPaused"), v, r, s
            );
            assertTrue(vault.initiated(vault.quoteDigest(qPaused)));
        }
    }

    function testStrayRecoveryCannotTouchLockedFunds() public {
        RedeemTypes.RedeemOrderQuote memory q = _quote(70_000 * WON);
        _initiateWithTransferAuth(q);

        // Mint 5,000 won stray into vault.
        krw.mint(address(vault), 5_000 * WON);
        uint256 until = block.timestamp + 1 days;

        // Trying to pull 5,001 won touches locked funds -> NothingStray.
        bytes32 badSubj = keccak256(abi.encode(address(krw), stranger, 5_001 * WON, bytes32("tx1"), uint256(0)));
        bytes[2] memory badSigs = _two("returnStray", badSubj, 0, until);
        vm.expectRevert(WonReturnVault.NothingStray.selector);
        vault.returnStray(address(krw), stranger, 5_001 * WON, bytes32("tx1"), 0, until, badSigs);

        // Pulling exact 5,000 won succeeds.
        bytes32 okSubj = keccak256(abi.encode(address(krw), stranger, 5_000 * WON, bytes32("tx1"), uint256(0)));
        bytes[2] memory okSigs = _two("returnStray", okSubj, 0, until);
        vault.returnStray(address(krw), stranger, 5_000 * WON, bytes32("tx1"), 0, until, okSigs);
        assertEq(krw.balanceOf(stranger), 5_000 * WON);
        assertEq(krw.balanceOf(address(vault)), vault.totalLocked());
    }

    // ---- Rounding-down pool safety math ----

    function testFuzz_RedeemUsdcForRoundsDownAndNeverLeaksPool(uint256 wonAmount, uint256 rate) public pure {
        wonAmount = bound(wonAmount, 1, 1e18);
        rate = bound(rate, 1, 1e12);
        uint256 redeemUsdc = RedeemTypes.usdcFor(wonAmount, rate);
        uint256 forwardUsdc = ChargeTypes.usdcFor(wonAmount, rate);
        // Round-down reverse swap never exceeds round-up forward deposit.
        assertLe(redeemUsdc, forwardUsdc);
        // Never pays more than exact rational value.
        assertLe(redeemUsdc * rate, wonAmount * 1e6);
        // Never more than 1 micro-USDC below exact rational value.
        assertGt((redeemUsdc + 1) * rate, wonAmount * 1e6);
    }
}
