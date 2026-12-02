// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {ChargeBase} from "./ChargeBase.t.sol";
import {ChargeTypes} from "../src/charge/ChargeTypes.sol";
import {ChargeGovernance} from "../src/charge/ChargeGovernance.sol";
import {ChargeDeposit} from "../src/charge/ChargeDeposit.sol";
import {RedeemTypes} from "../src/charge/RedeemTypes.sol";
import {WonRedeem} from "../src/charge/WonRedeem.sol";
import {WonReturnVault} from "../src/charge/WonReturnVault.sol";

contract WonRedeemTest is ChargeBase {
    uint256 internal constant PER_TX_MAX_USDC = 250e6;
    uint256 internal constant ACCOUNT_DAILY_USDC = 400e6;
    uint256 internal constant TOTAL_DAILY_USDC = 600e6;
    bytes32 internal constant VAULT_BLOCK = keccak256("stablenet-final-block-777");

    WonReturnVault internal vault;
    WonRedeem internal wonRedeem;
    uint256 internal redeemSalt;

    function setUp() public override {
        super.setUp();
        toWon();
        vault = new WonReturnVault(
            keys(),
            WonReturnVault.Config({
                asset: asset,
                assetDecimals: assetDecimals(),
                reserveSink: address(pool),
                treasury: treasury,
                chainId: WON_CHAIN,
                minWon: MIN_WON,
                maxWon: MAX_WON,
                minRate: RATE,
                maxRate: RATE
            })
        );
        toSource();
        wonRedeem = new WonRedeem(
            keys(),
            WonRedeem.Config({
                chargeDeposit: address(deposit),
                chainId: SOURCE_CHAIN,
                sourceChainId: WON_CHAIN,
                sourceVault: address(vault),
                treasury: treasury,
                minRate: RATE,
                maxRate: RATE,
                limits: WonRedeem.Limits({
                    perTxMaxUsdc: PER_TX_MAX_USDC,
                    accountDailyUsdc: ACCOUNT_DAILY_USDC,
                    totalDailyUsdc: TOTAL_DAILY_USDC
                })
            })
        );
        _registerSpender(address(wonRedeem), "register-won-redeem");
    }

    function _registerSpender(address target, bytes32 salt) internal {
        toSource();
        proposeOn(deposit, "setSpender", spenderArgs(target), salt);
        vm.warp(block.timestamp + 24 hours);
        deposit.setSpender(target, target.codehash, salt);
        assertEq(deposit.spender(), target);
        assertEq(deposit.spenderCodeHash(), target.codehash);
    }

    function _finalizedDeposit(uint256 usdcAmount, bool viaConfirmPaid) internal returns (bytes32 id) {
        ChargeTypes.Quote memory q = quoteFor(usdcAmount, board);
        id = depositIt(q);
        payIt(q, false);
        completeIt(id);
        toSource();
        if (viaConfirmPaid) {
            contestIt(id);
            uint256 until = block.timestamp + 1 days;
            deposit.confirmPaid(id, until, two(deposit, "confirmPaid", id, deposit.depositOf(id).round, until));
        } else {
            vm.warp(block.timestamp + deposit.CONTEST_WINDOW());
        }
    }

    function _redeemQuote(bytes32 originDepositId, uint256 wonAmount, address beneficiary_)
        internal
        returns (RedeemTypes.RedeemOrderQuote memory q)
    {
        q = RedeemTypes.RedeemOrderQuote({
            originDepositId: originDepositId,
            board: board,
            beneficiary: beneficiary_,
            wonAmount: wonAmount,
            usdcAmount: RedeemTypes.usdcFor(wonAmount, RATE),
            rate: RATE,
            quoteExpiry: uint64(block.timestamp + 10 minutes),
            salt: bytes32(++redeemSalt)
        });
    }

    function _signRedeemBundle(RedeemTypes.RedeemOrderQuote memory q)
        internal
        view
        returns (
            bytes32 redeemId,
            bytes memory quoterSig,
            RedeemTypes.WitnessAttestation memory att,
            bytes memory witnessSig
        )
    {
        redeemId = wonRedeem.redeemIdOf(q);
        quoterSig = sign(QUOTER_KEY, redeemId);
        att = RedeemTypes.WitnessAttestation({
            redeemId: redeemId,
            sourceChainId: WON_CHAIN,
            vaultContract: address(vault),
            sourceBlockHash: VAULT_BLOCK,
            sourceBlockNumber: 777,
            validUntil: uint64(block.timestamp + 1 hours)
        });
        witnessSig = sign(WITNESS_KEY, wonRedeem.attestationDigest(att));
    }

    // ---- Happy Paths ----

    function testRedeemSingleFinalizedDepositAfterContestWindow() public {
        bytes32 depositId = _finalizedDeposit(100e6, false);
        uint256 wonToRedeem = 67_250 * WON; // 50 USDC exact at RATE=134_500
        RedeemTypes.RedeemOrderQuote memory q = _redeemQuote(depositId, wonToRedeem, payer);
        assertEq(q.usdcAmount, 50e6);

        (bytes32 redeemId, bytes memory quoterSig, RedeemTypes.WitnessAttestation memory att, bytes memory witnessSig) =
            _signRedeemBundle(q);

        uint256 payerBefore = usdc.balanceOf(payer);
        vm.expectEmit(true, true, true, true, address(wonRedeem));
        emit WonRedeem.Redeemed(redeemId, depositId, payer, wonToRedeem, 50e6, VAULT_BLOCK);

        vm.prank(vm.addr(RELAY_KEY));
        bytes32 gotId = wonRedeem.redeem(q, quoterSig, att, witnessSig);

        assertEq(gotId, redeemId);
        assertTrue(wonRedeem.redeemed(redeemId));
        assertEq(usdc.balanceOf(payer), payerBefore + 50e6);
        assertEq(deposit.depositOf(depositId).left, 50e6);
        assertEq(deposit.totalHeld(), 50e6);
        assertEq(wonRedeem.usedByBoard(board), 50e6);
        assertEq(wonRedeem.usedByBeneficiary(payer), 50e6);
        assertEq(wonRedeem.usedTotal(), 50e6);
    }

    function testRedeemImmediatelyAfterConfirmPaidSettlement() public {
        bytes32 depositId = _finalizedDeposit(100e6, true);
        RedeemTypes.RedeemOrderQuote memory q = _redeemQuote(depositId, 134_500 * WON, payer);
        (, bytes memory quoterSig, RedeemTypes.WitnessAttestation memory att, bytes memory witnessSig) =
            _signRedeemBundle(q);

        uint256 payerBefore = usdc.balanceOf(payer);
        vm.prank(vm.addr(RELAY_KEY));
        wonRedeem.redeem(q, quoterSig, att, witnessSig);
        assertEq(usdc.balanceOf(payer), payerBefore + 100e6);
        assertEq(deposit.depositOf(depositId).left, 0);
    }

    function testRedeemFromMultipleDepositsSplitAndPooled() public {
        bytes32 id1 = _finalizedDeposit(60e6, true);
        bytes32 id2 = _finalizedDeposit(80e6, true);
        bytes32 id3 = _finalizedDeposit(40e6, true);
        uint256 payerBefore = usdc.balanceOf(payer);

        // Origin-pinned split across id1 (60) + id2 (40) = 100 USDC.
        {
            RedeemTypes.RedeemOrderQuote memory q1 = _redeemQuote(id1, 134_500 * WON, payer);
            (, bytes memory qSig1, RedeemTypes.WitnessAttestation memory att1, bytes memory wSig1) =
                _signRedeemBundle(q1);
            bytes32[] memory ids1 = new bytes32[](2);
            uint256[] memory amts1 = new uint256[](2);
            (ids1[0], ids1[1]) = (id1, id2);
            (amts1[0], amts1[1]) = (60e6, 40e6);

            vm.prank(vm.addr(RELAY_KEY));
            wonRedeem.redeemFromMultipleDeposits(ids1, amts1, q1, qSig1, att1, wSig1);
            assertEq(usdc.balanceOf(payer), payerBefore + 100e6);
            assertEq(deposit.depositOf(id1).left, 0);
            assertEq(deposit.depositOf(id2).left, 40e6);
        }

        // Pooled redemption (originDepositId == bytes32(0)) drawing remainder of id2 (40) + id3 (40) = 80 USDC.
        {
            RedeemTypes.RedeemOrderQuote memory q2 = _redeemQuote(bytes32(0), 107_600 * WON, payer);
            assertEq(q2.usdcAmount, 80e6);
            (, bytes memory qSig2, RedeemTypes.WitnessAttestation memory att2, bytes memory wSig2) =
                _signRedeemBundle(q2);
            bytes32[] memory ids2 = new bytes32[](2);
            uint256[] memory amts2 = new uint256[](2);
            (ids2[0], ids2[1]) = (id2, id3);
            (amts2[0], amts2[1]) = (40e6, 40e6);

            vm.prank(vm.addr(RELAY_KEY));
            wonRedeem.redeemFromMultipleDeposits(ids2, amts2, q2, qSig2, att2, wSig2);
        }
        assertEq(usdc.balanceOf(payer), payerBefore + 180e6);
        assertEq(deposit.depositOf(id2).left, 0);
        assertEq(deposit.depositOf(id3).left, 0);
        assertEq(deposit.totalHeld(), 0);
    }

    // ---- Attack Cases ----

    function testAttackReplayForgedSignaturesAndExpiredQuote() public {
        bytes32 depositId = _finalizedDeposit(200e6, true);
        RedeemTypes.RedeemOrderQuote memory q = _redeemQuote(depositId, 67_250 * WON, payer);
        (, bytes memory qSig, RedeemTypes.WitnessAttestation memory att, bytes memory wSig) = _signRedeemBundle(q);

        // Non-relay caller rejected.
        vm.prank(stranger);
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        wonRedeem.redeem(q, qSig, att, wSig);

        // Forged quoter signature rejected.
        bytes memory forgedQuoterSig = sign(WITNESS_KEY, wonRedeem.redeemIdOf(q));
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        wonRedeem.redeem(q, forgedQuoterSig, att, wSig);

        // Forged witness signature rejected.
        bytes memory forgedWitnessSig = sign(QUOTER_KEY, wonRedeem.attestationDigest(att));
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        wonRedeem.redeem(q, qSig, att, forgedWitnessSig);

        // Wrong source vault or chain id in attestation rejected.
        RedeemTypes.WitnessAttestation memory badAtt = abi.decode(abi.encode(att), (RedeemTypes.WitnessAttestation));
        badAtt.vaultContract = stranger;
        bytes memory badAttSig = sign(WITNESS_KEY, wonRedeem.attestationDigest(badAtt));
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(WonRedeem.InvalidAttestation.selector);
        wonRedeem.redeem(q, qSig, badAtt, badAttSig);

        // Succeeds once, then replay of same redeemId rejected.
        {
            vm.prank(vm.addr(RELAY_KEY));
            wonRedeem.redeem(q, qSig, att, wSig);

            vm.prank(vm.addr(RELAY_KEY));
            vm.expectRevert(WonRedeem.AlreadyRedeemed.selector);
            wonRedeem.redeem(q, qSig, att, wSig);
        }

        // Expired quote past quoteExpiry + REDEEM_WINDOW rejected.
        {
            RedeemTypes.RedeemOrderQuote memory qExp = _redeemQuote(depositId, 67_250 * WON, payer);
            bytes32 idExp = wonRedeem.redeemIdOf(qExp);
            bytes memory qSigExp = sign(QUOTER_KEY, idExp);
            vm.warp(uint256(qExp.quoteExpiry) + wonRedeem.REDEEM_WINDOW() + 1);
            RedeemTypes.WitnessAttestation memory attExp = RedeemTypes.WitnessAttestation({
                redeemId: idExp,
                sourceChainId: WON_CHAIN,
                vaultContract: address(vault),
                sourceBlockHash: VAULT_BLOCK,
                sourceBlockNumber: 778,
                validUntil: uint64(block.timestamp + 1 hours)
            });
            bytes memory wSigExp = sign(WITNESS_KEY, wonRedeem.attestationDigest(attExp));
            vm.prank(vm.addr(RELAY_KEY));
            vm.expectRevert(ChargeGovernance.InvalidTime.selector);
            wonRedeem.redeem(qExp, qSigExp, attExp, wSigExp);
        }
    }

    function testNonFinalDepositRejected() public {
        // 1) Deposit still open (State.Deposited).
        ChargeTypes.Quote memory qOpen = quoteFor(100e6, board);
        bytes32 openId = depositIt(qOpen);
        toSource();
        RedeemTypes.RedeemOrderQuote memory rqOpen = _redeemQuote(openId, 67_250 * WON, payer);
        (, bytes memory qSig, RedeemTypes.WitnessAttestation memory att, bytes memory wSig) = _signRedeemBundle(rqOpen);
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        wonRedeem.redeem(rqOpen, qSig, att, wSig);

        // 2) Deposit Completed, but still inside 7-day contest window and unsettled.
        payIt(qOpen, false);
        completeIt(openId);
        toSource();
        vm.warp(block.timestamp + deposit.CONTEST_WINDOW() - 1);
        RedeemTypes.RedeemOrderQuote memory rqEarly = _redeemQuote(openId, 67_250 * WON, payer);
        (, qSig, att, wSig) = _signRedeemBundle(rqEarly);
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(ChargeGovernance.InvalidTime.selector);
        wonRedeem.redeem(rqEarly, qSig, att, wSig);

        // 3) Deposit Contested -> rejected.
        contestIt(openId);
        RedeemTypes.RedeemOrderQuote memory rqContested = _redeemQuote(openId, 67_250 * WON, payer);
        (, qSig, att, wSig) = _signRedeemBundle(rqContested);
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        wonRedeem.redeem(rqContested, qSig, att, wSig);
    }

    function testPauseAndUnpauseBlocksAndRestoresRedeem() public {
        bytes32 id1 = _finalizedDeposit(200e6, true);
        vm.prank(vm.addr(PAUSER_KEY));
        wonRedeem.pauseRedeems();
        RedeemTypes.RedeemOrderQuote memory rq = _redeemQuote(id1, 134_500 * WON, payer);
        (, bytes memory qSig, RedeemTypes.WitnessAttestation memory att, bytes memory wSig) = _signRedeemBundle(rq);
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(WonRedeem.RedeemsPaused.selector);
        wonRedeem.redeem(rq, qSig, att, wSig);

        uint256 until = block.timestamp + 1 days;
        wonRedeem.unpauseRedeems(until, two(wonRedeem, "unpauseRedeems", bytes32(0), wonRedeem.pauseRound(), until));
        vm.prank(vm.addr(RELAY_KEY));
        wonRedeem.redeem(rq, qSig, att, wSig);
        assertTrue(wonRedeem.redeemed(wonRedeem.redeemIdOf(rq)));
    }

    function testPerTxAndRollingDailyCapsEnforced() public {
        bytes32 id1 = _finalizedDeposit(200e6, true);
        bytes32 id2 = _finalizedDeposit(200e6, true);
        bytes32 id3 = _finalizedDeposit(200e6, true);

        // Exceeds perTxMaxUsdc (250 USDC).
        RedeemTypes.RedeemOrderQuote memory rqTooBig = _redeemQuote(id1, 350_000 * WON, payer);
        (, bytes memory qSig, RedeemTypes.WitnessAttestation memory att, bytes memory wSig) =
            _signRedeemBundle(rqTooBig);
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(WonRedeem.LimitExceeded.selector);
        wonRedeem.redeem(rqTooBig, qSig, att, wSig);

        // Daily account cap (400 USDC): 200 + 200 succeed, next 10 fails until 25h passes.
        RedeemTypes.RedeemOrderQuote memory r1 = _redeemQuote(id1, 269_000 * WON, payer);
        (, qSig, att, wSig) = _signRedeemBundle(r1);
        vm.prank(vm.addr(RELAY_KEY));
        wonRedeem.redeem(r1, qSig, att, wSig);

        RedeemTypes.RedeemOrderQuote memory r2 = _redeemQuote(id2, 269_000 * WON, payer);
        (, qSig, att, wSig) = _signRedeemBundle(r2);
        vm.prank(vm.addr(RELAY_KEY));
        wonRedeem.redeem(r2, qSig, att, wSig);

        RedeemTypes.RedeemOrderQuote memory r3 = _redeemQuote(id3, 13_450 * WON, payer);
        (, qSig, att, wSig) = _signRedeemBundle(r3);
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(WonRedeem.LimitExceeded.selector);
        wonRedeem.redeem(r3, qSig, att, wSig);

        // Advance 25 hours -> rolling window resets and r3 succeeds.
        vm.warp(block.timestamp + 25 hours);
        r3 = _redeemQuote(id3, 13_450 * WON, payer);
        (, qSig, att, wSig) = _signRedeemBundle(r3);
        vm.prank(vm.addr(RELAY_KEY));
        wonRedeem.redeem(r3, qSig, att, wSig);
        assertEq(wonRedeem.usedTotal(), 10e6);
    }

    function testInvalidSplitRejected() public {
        bytes32 id1 = _finalizedDeposit(100e6, true);
        bytes32 id2 = _finalizedDeposit(100e6, true);
        RedeemTypes.RedeemOrderQuote memory rSplit = _redeemQuote(id1, 26_900 * WON, payer); // 20 USDC
        (, bytes memory qSig, RedeemTypes.WitnessAttestation memory att, bytes memory wSig) = _signRedeemBundle(rSplit);

        // Duplicate deposit IDs rejected.
        bytes32[] memory dupIds = new bytes32[](2);
        uint256[] memory dupAmts = new uint256[](2);
        (dupIds[0], dupIds[1]) = (id1, id1);
        (dupAmts[0], dupAmts[1]) = (10e6, 10e6);
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(WonRedeem.InvalidSplit.selector);
        wonRedeem.redeemFromMultipleDeposits(dupIds, dupAmts, rSplit, qSig, att, wSig);

        // Sum mismatch rejected.
        dupIds[1] = id2;
        dupAmts[1] = 9e6;
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(WonRedeem.InvalidSplit.selector);
        wonRedeem.redeemFromMultipleDeposits(dupIds, dupAmts, rSplit, qSig, att, wSig);

        // Wrong leading originDepositId rejected.
        (dupIds[0], dupIds[1]) = (id2, id1);
        (dupAmts[0], dupAmts[1]) = (10e6, 10e6);
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(WonRedeem.InvalidSplit.selector);
        wonRedeem.redeemFromMultipleDeposits(dupIds, dupAmts, rSplit, qSig, att, wSig);
    }

    function testSpenderCodehashAndClearSpenderEnforced() public {
        bytes32 id = _finalizedDeposit(100e6, true);

        // Spender codehash check on ChargeDeposit: if code at spender address changes, spend reverts SpenderCodeChanged.
        address spenderSlot = address(0xC0DE5000);
        vm.etch(spenderSlot, address(wonRedeem).code);
        _registerSpender(spenderSlot, "slot-spender");
        vm.etch(spenderSlot, hex"6000"); // mutate runtime code at spender address
        vm.prank(spenderSlot);
        vm.expectRevert(ChargeDeposit.SpenderCodeChanged.selector);
        deposit.spend(id, 1e6, payer);

        // Pauser clearSpender immediately revokes spending authority.
        vm.prank(vm.addr(PAUSER_KEY));
        deposit.clearSpender();
        assertEq(deposit.spender(), address(0));

        RedeemTypes.RedeemOrderQuote memory rq = _redeemQuote(id, 13_450 * WON, payer);
        (, bytes memory qSig, RedeemTypes.WitnessAttestation memory att, bytes memory wSig) = _signRedeemBundle(rq);
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        wonRedeem.redeem(rq, qSig, att, wSig);
    }
}
