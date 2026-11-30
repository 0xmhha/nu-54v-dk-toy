// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {ChargeBase} from "./ChargeBase.t.sol";
import {ChargeTypes} from "../src/charge/ChargeTypes.sol";
import {ChargeDeposit} from "../src/charge/ChargeDeposit.sol";
import {ChargeGovernance} from "../src/charge/ChargeGovernance.sol";
import {WonPool} from "../src/charge/WonPool.sol";
import {BlockListDollar, TwoDoorDollar, ChameleonFactory, RemovableSpender} from "./ChargeStandIns.sol";

/// The fixes of the fourth audit (design chapter 17). Each audit proof is repeated here and must now end in the
/// refusal or the way out; each new path is tried on its own and with every refusal it has.
contract ChargeAuditFixesTest is ChargeBase {
    event Refunded(
        bytes32 indexed id,
        address indexed payer,
        uint256 amount,
        ChargeDeposit.RefundReason reason,
        bytes32 wonBlockHash
    );
    event RefundCredited(bytes32 indexed id, address indexed payer, uint256 amount, ChargeDeposit.RefundReason reason);
    event CreditWithdrawn(address indexed payer, uint256 amount);
    event PaysPausedSet(bool paused);

    // ---- a wallet the token will not pay ----

    /// What a token with a block list does when asked to credit a blocked account.
    function blockThePayer() internal {
        vm.mockCallRevert(address(usdc), abi.encodeWithSignature("transfer(address,uint256)", payer), "blocked account");
    }

    /// The audit proof: a contest nobody answered, for a wallet the token refuses. `refundSelf` still fails as
    /// before; `refundToCredit` closes the deposit and keeps the money for that wallet, and only that wallet
    /// receives it, once the token takes it again.
    function testAnUnansweredContestOfABlockedWalletIsClosedAndKeptForIt() public {
        ChargeTypes.Quote memory quote = quoteForWon(300_000 * WON, board);
        bytes32 id = depositIt(quote);
        completeIt(id);
        contestIt(id);
        vm.warp(block.timestamp + 14 days);
        blockThePayer();
        uint256 inContract = usdc.balanceOf(address(deposit));

        vm.expectRevert(bytes("blocked account"));
        deposit.refundSelf(id); // unchanged

        vm.expectEmit(address(deposit));
        emit RefundCredited(id, payer, quote.usdcAmount, ChargeDeposit.RefundReason.Unanswered);
        vm.prank(stranger);
        deposit.refundToCredit(id);
        assertEq(uint8(state(id)), uint8(ChargeDeposit.State.Refunded));
        assertEq(deposit.depositOf(id).left, 0);
        assertEq(deposit.totalHeld(), 0);
        assertEq(deposit.creditOf(payer), quote.usdcAmount);
        assertEq(deposit.totalCredited(), quote.usdcAmount);
        assertEq(usdc.balanceOf(address(deposit)), inContract, "the money is still here");

        // Closed: nothing else moves it.
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        deposit.refundToCredit(id);
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        deposit.refundSelf(id);

        // While the token refuses the wallet, the withdrawal fails and the money stays kept.
        vm.expectRevert(bytes("blocked account"));
        deposit.withdrawCredit(payer);
        assertEq(deposit.creditOf(payer), quote.usdcAmount);

        // The token takes the wallet again: anyone sends it, to that wallet only.
        vm.clearMockedCalls();
        uint256 before = usdc.balanceOf(payer);
        vm.expectEmit(address(deposit));
        emit CreditWithdrawn(payer, quote.usdcAmount);
        vm.prank(stranger);
        deposit.withdrawCredit(payer);
        assertEq(usdc.balanceOf(payer), before + quote.usdcAmount);
        assertEq(deposit.creditOf(payer), 0);
        assertEq(deposit.totalCredited(), 0);
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        deposit.withdrawCredit(payer);
    }

    /// Kept money belongs to the wallet: no key, alone or together, takes it by any other path.
    function testKeptMoneyLeavesOnlyToItsWallet() public {
        ChargeTypes.Quote memory quote = quoteForWon(300_000 * WON, board);
        bytes32 id = depositIt(quote);
        vm.warp(block.timestamp + 7 days);
        blockThePayer();
        deposit.refundToCredit(id);
        vm.clearMockedCalls();
        uint256 kept = quote.usdcAmount;

        // Two signers, as stray coins, by the token's own address.
        uint256 until = block.timestamp + 1 days;
        bytes32 subject = keccak256(abi.encode(address(usdc), stranger, uint256(1), bytes32("tx"), uint256(0)));
        bytes[2] memory signatures = two(deposit, "returnStray", subject, 0, until);
        vm.expectRevert(ChargeDeposit.NothingStray.selector);
        deposit.returnStray(address(usdc), stranger, 1, "tx", 0, until, signatures);

        // A stray coin sent on top still goes back, and only that.
        usdc.mint(address(deposit), 5e6);
        subject = keccak256(abi.encode(address(usdc), stranger, uint256(5e6), bytes32("tx"), uint256(1)));
        deposit.returnStray(
            address(usdc), stranger, 5e6, "tx", 1, until, two(deposit, "returnStray", subject, 0, until)
        );
        assertEq(usdc.balanceOf(address(deposit)), kept);

        // The emergency exit and the spender take deposits, and this one is refunded.
        proposeExitOn(deposit);
        vm.warp(block.timestamp + 7 days);
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        deposit.emergencyExit(listOf(id));
        assertEq(usdc.balanceOf(treasury), 0);
        assertEq(deposit.creditOf(payer), kept);

        deposit.withdrawCredit(payer);
        assertEq(usdc.balanceOf(address(deposit)), 0);
    }

    /// An open deposit of a blocked wallet is closed the same way after seven days, instead of being
    /// completed by two signers and sent to the treasury.
    function testAnOpenDepositOfABlockedWalletIsClosedAfterSevenDays() public {
        ChargeTypes.Quote memory quote = quoteForWon(100_000 * WON, board);
        bytes32 id = depositIt(quote);
        blockThePayer();
        vm.warp(block.timestamp + 7 days - 1);
        vm.expectRevert(ChargeGovernance.InvalidTime.selector);
        deposit.refundToCredit(id);
        vm.warp(block.timestamp + 1);
        vm.expectEmit(address(deposit));
        emit RefundCredited(id, payer, quote.usdcAmount, ChargeDeposit.RefundReason.Unpaid);
        deposit.refundToCredit(id);
        assertEq(deposit.creditOf(payer), quote.usdcAmount);
    }

    /// Where the token pays the wallet, `refundToCredit` is `refundSelf`: same record, balances and event.
    function testWhereTheTokenPaysItIsTheSelfRefund() public {
        ChargeTypes.Quote memory quote = quoteForWon(100_000 * WON, board);
        bytes32 id = depositIt(quote);
        vm.warp(block.timestamp + 7 days);
        uint256 start = vm.snapshotState();

        vm.expectEmit(address(deposit));
        emit Refunded(id, payer, quote.usdcAmount, ChargeDeposit.RefundReason.Unpaid, bytes32(0));
        deposit.refundSelf(id);
        bytes memory bySelf = abi.encode(
            deposit.depositOf(id), deposit.totalHeld(), usdc.balanceOf(payer), usdc.balanceOf(address(deposit))
        );

        vm.revertToState(start);
        vm.expectEmit(address(deposit));
        emit Refunded(id, payer, quote.usdcAmount, ChargeDeposit.RefundReason.Unpaid, bytes32(0));
        deposit.refundToCredit(id);
        bytes memory byCredit = abi.encode(
            deposit.depositOf(id), deposit.totalHeld(), usdc.balanceOf(payer), usdc.balanceOf(address(deposit))
        );
        assertEq(byCredit, bySelf);
        assertEq(deposit.creditOf(payer), 0);
        assertEq(deposit.totalCredited(), 0);
    }

    /// The same times and states as `refundSelf`, and nothing else.
    function testACreditedRefundOpensWhenTheSelfRefundOpens() public {
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        deposit.refundToCredit(bytes32("none"));

        ChargeTypes.Quote memory quote = quoteForWon(100_000 * WON, board);
        bytes32 id = depositIt(quote);
        completeIt(id);
        blockThePayer();
        vm.warp(block.timestamp + 30 days);
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        deposit.refundToCredit(id); // completed

        bytes32 rejected = depositIt(quoteForWon(100_000 * WON, board));
        completeIt(rejected);
        rejectIt(rejected);
        assertEq(deposit.selfRefundAt(rejected), uint64(block.timestamp + 7 days)); // the later of the two
        vm.warp(block.timestamp + 7 days - 1);
        vm.expectRevert(ChargeGovernance.InvalidTime.selector);
        deposit.refundToCredit(rejected);
        vm.warp(block.timestamp + 1);
        deposit.refundToCredit(rejected);
    }

    /// A deposit contract with the stand-in block-list dollar, and one open deposit of the payer.
    function blockListDeposit(BlockListDollar dollar) internal returns (ChargeDeposit twin, bytes32 id) {
        ChargeDeposit.Config memory config = depositConfig(address(pool));
        config.usdc = address(dollar);
        twin = new ChargeDeposit(keys(), config);
        dollar.mint(payer, 1_000e6);
        ChargeTypes.Quote memory quote = quoteFor(200e6, board);
        quote.usdc = address(dollar);
        id = twin.quoteDigest(quote);
        twin.depositWithAuthorization(quote, sign(QUOTER_KEY, id), new bytes(65));
        vm.warp(block.timestamp + 7 days);
        dollar.setBlacklisted(payer, true);
    }

    /// A token that refuses by answering false is a refusal too.
    function testATokenThatAnswersFalseIsARefusal() public {
        BlockListDollar dollar = new BlockListDollar();
        dollar.setRefusal(BlockListDollar.Refusal.ReturnsFalse);
        (ChargeDeposit twin, bytes32 id) = blockListDeposit(dollar);
        vm.expectRevert(ChargeGovernance.TokenTransferFailed.selector);
        twin.refundSelf(id); // unchanged
        twin.refundToCredit(id);
        assertEq(twin.creditOf(payer), 200e6);
        assertEq(dollar.balanceOf(address(twin)), 200e6);
        vm.expectRevert(ChargeGovernance.TokenTransferFailed.selector);
        twin.withdrawCredit(payer);
        dollar.setBlacklisted(payer, false);
        twin.withdrawCredit(payer);
        assertEq(dollar.balanceOf(payer), 1_000e6);
    }

    /// Running out of gas is no refusal: nobody makes a payable refund look refused by sending too little gas.
    function testRunningOutOfGasIsNoRefusal() public {
        BlockListDollar dollar = new BlockListDollar();
        dollar.setRefusal(BlockListDollar.Refusal.BurnsGas);
        (ChargeDeposit twin, bytes32 id) = blockListDeposit(dollar);
        vm.expectRevert(ChargeGovernance.TokenTransferFailed.selector);
        twin.refundToCredit{gas: 1_000_000}(id);
        assertEq(uint8(twin.depositOf(id).state), uint8(ChargeDeposit.State.Deposited));
        assertEq(twin.creditOf(payer), 0);
    }

    // ---- the spender's code ----

    /// What the end of the transaction does to a contract that destroyed itself in the transaction that
    /// created it (EIP-6780). A test runs as one transaction unless Forge isolates its calls; the local chain
    /// run of chapter 17 does the same with real transactions.
    function endTransactionOf(address created) internal {
        if (created.code.length == 0) return; // isolated: already gone
        vm.etch(created, "");
        vm.resetNonce(created);
    }

    /// The audit proof, as four transactions: the code that spends must be the code two signers read.
    function testOnlyTheReviewedCodeSpends() public {
        ChargeTypes.Quote memory quote = quoteForWon(300_000 * WON, board);
        bytes32 id = depositIt(quote);
        completeIt(id);
        vm.warp(block.timestamp + 7 days);

        ChameleonFactory factory = new ChameleonFactory();
        address seat = factory.seat();
        bytes32 shownHash = keccak256(type(RemovableSpender).runtimeCode);
        bytes32 salt = "spender";
        bytes32 action = deposit.actionOf(keccak256("setSpender"), abi.encode(seat, shownHash), salt);
        uint256 until = block.timestamp + 1 days;
        bytes[2] memory signatures = two(deposit, "propose", action, deposit.generation(), until);

        factory.proposeInOneTransaction(address(deposit), salt, until, signatures);
        endTransactionOf(seat);
        assertEq(seat.code.length, 0);
        vm.warp(block.timestamp + 24 hours);
        factory.applyInOneTransaction(address(deposit), salt);
        endTransactionOf(seat);
        assertEq(deposit.spender(), seat);
        assertEq(seat.code.length, 0);
        assertEq(deposit.spenderCodeHash(), shownHash);

        uint256 snapshot = vm.snapshotState();
        vm.expectRevert(ChargeDeposit.SpenderCodeChanged.selector);
        factory.spendWithOtherCode(address(deposit), id, quote.usdcAmount, stranger);
        assertEq(usdc.balanceOf(stranger), 0);
        assertEq(deposit.depositOf(id).left, quote.usdcAmount);

        // The code that was read spends, as before.
        vm.revertToState(snapshot);
        factory.spendWithTheReviewedCode(address(deposit), id, 1e6, stranger);
        assertEq(usdc.balanceOf(stranger), 1e6);
    }

    /// The same without transactions: code exchanged, removed or lent at the spender's address spends nothing
    /// until the reviewed code is back. Clearing the spender clears the hash too.
    function testTheSpendersCodeIsCheckedAtEverySpend() public {
        ChargeTypes.Quote memory quote = quoteForWon(100_000 * WON, board);
        bytes32 id = depositIt(quote);
        completeIt(id);
        vm.warp(block.timestamp + 7 days);
        RemovableSpender later = new RemovableSpender();
        bytes memory code = address(later).code;
        proposeOn(deposit, "setSpender", spenderArgs(address(later)), "salt");
        vm.warp(block.timestamp + 24 hours);
        deposit.setSpender(address(later), address(later).codehash, "salt");
        later.spend(address(deposit), id, 1, stranger);

        vm.etch(address(later), abi.encodePacked(code, hex"00")); // other code
        vm.expectRevert(ChargeDeposit.SpenderCodeChanged.selector);
        later.spend(address(deposit), id, 1, stranger);
        vm.etch(address(later), ""); // no code: only a call from that address
        vm.prank(address(later));
        vm.expectRevert(ChargeDeposit.SpenderCodeChanged.selector);
        deposit.spend(id, 1, stranger);
        vm.etch(address(later), abi.encodePacked(hex"ef0100", address(this))); // a key account lent out
        vm.prank(address(later));
        vm.expectRevert(ChargeDeposit.SpenderCodeChanged.selector);
        deposit.spend(id, 1, stranger);

        vm.etch(address(later), code);
        later.spend(address(deposit), id, 1, stranger);
        assertEq(usdc.balanceOf(stranger), 2);

        vm.prank(vm.addr(PAUSER_KEY));
        deposit.clearSpender();
        assertEq(deposit.spenderCodeHash(), bytes32(0));
    }

    // ---- a dollar with a second address ----

    /// The audit proof: through the token's second address two signers took the deposits at once. Now the
    /// call is undone; a second address that moves only stray coins still returns them.
    function testASecondAddressOfTheTokenTakesNoDepositMoney() public {
        TwoDoorDollar dollar = new TwoDoorDollar();
        ChargeDeposit.Config memory config = depositConfig(address(pool));
        config.usdc = address(dollar);
        ChargeDeposit twin = new ChargeDeposit(keys(), config);
        dollar.mint(payer, 1_000e6);
        ChargeTypes.Quote memory quote = quoteFor(200e6, board);
        quote.usdc = address(dollar);
        bytes32 id = twin.quoteDigest(quote);
        twin.depositWithAuthorization(quote, sign(QUOTER_KEY, id), new bytes(65));
        address second = dollar.second();

        uint256 until = block.timestamp + 1 days;
        bytes32 subject = keccak256(abi.encode(second, stranger, uint256(200e6), bytes32("tx"), uint256(0)));
        bytes[2] memory signatures = two(twin, "returnStray", subject, 0, until);
        vm.expectRevert(ChargeDeposit.NothingStray.selector);
        twin.returnStray(second, stranger, 200e6, "tx", 0, until, signatures);
        assertEq(dollar.balanceOf(address(twin)), 200e6);

        // One unit too many is refused as well; stray coins alone go back.
        dollar.mint(address(twin), 30e6);
        subject = keccak256(abi.encode(second, stranger, uint256(30e6 + 1), bytes32("tx"), uint256(1)));
        signatures = two(twin, "returnStray", subject, 0, until);
        vm.expectRevert(ChargeDeposit.NothingStray.selector);
        twin.returnStray(second, stranger, 30e6 + 1, "tx", 1, until, signatures);
        subject = keccak256(abi.encode(second, stranger, uint256(30e6), bytes32("tx"), uint256(1)));
        twin.returnStray(second, stranger, 30e6, "tx", 1, until, two(twin, "returnStray", subject, 0, until));
        assertEq(dollar.balanceOf(stranger), 30e6);

        vm.warp(block.timestamp + 7 days);
        twin.refundSelf(id);
        assertEq(dollar.balanceOf(payer), 1_000e6);
    }

    // ---- seats that cannot sign ----

    function acceptSeatAs(ChargeGovernance target, uint256 key, uint8 index, address to, bytes32 salt) internal {
        uint256 until = block.timestamp + 1 hours;
        target.acceptSeat(index, to, salt, until, sign(key, target.acceptSeatDigest(index, to, salt, until)));
    }

    function replaceSigner(ChargeGovernance target, uint256 key, uint8 index, bytes32 salt) internal {
        address to = vm.addr(key);
        proposeOn(target, "setSigner", abi.encode(index, to), salt);
        vm.warp(block.timestamp + 24 hours);
        acceptSeatAs(target, key, index, to, salt);
        target.setSigner(index, to, salt);
    }

    /// A seat goes only to a key that signed for it. An address nobody holds the key of (a typo, a lost key)
    /// can never sign, so it never gets the seat; the day of waiting and the cancel rules are as before.
    function testASignerSeatGoesOnlyToAKeyThatSignedForIt() public {
        address noKey = address(0xE0B);
        uint256 newKey = 0xA0B1;
        address newSigner = vm.addr(newKey);
        proposeOn(deposit, "setSigner", abi.encode(uint8(2), noKey), "dead");
        bytes32 action = proposeOn(deposit, "setSigner", abi.encode(uint8(1), newSigner), "live");
        uint256 until = block.timestamp + 1 hours;

        // Nobody can sign for the address without a key: any other key is refused.
        bytes memory byOther = sign(newKey, deposit.acceptSeatDigest(2, noKey, "dead", until));
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        deposit.acceptSeat(2, noKey, "dead", until, byOther);
        // A signature for one replacement is no signature for another: the dead seat's signer cannot reuse it.
        bytes memory forLive = sign(newKey, deposit.acceptSeatDigest(1, newSigner, "live", until));
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        deposit.acceptSeat(2, noKey, "dead", until, forLive);
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        deposit.acceptSeat(1, newSigner, "other", until, forLive); // nothing waits under that salt
        // Accepting does not shorten the day.
        deposit.acceptSeat(1, newSigner, "live", until, forLive);
        assertEq(uint8(deposit.proposalStatus(action)), uint8(ChargeGovernance.Status.Waiting));
        vm.expectRevert(ChargeGovernance.InvalidTime.selector);
        deposit.setSigner(1, newSigner, "live");

        vm.warp(block.timestamp + 24 hours);
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        deposit.setSigner(2, noKey, "dead");
        assertEq(deposit.signers(2), vm.addr(SIGNER3_KEY));
        deposit.setSigner(1, newSigner, "live");
        assertEq(deposit.signers(1), newSigner);

        // Nothing waits: nothing to accept.
        until = block.timestamp + 1 hours;
        bytes memory late = sign(newKey, deposit.acceptSeatDigest(1, newSigner, "live", until));
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        deposit.acceptSeat(1, newSigner, "live", until, late);
    }

    /// An accepted replacement can still be cancelled; an acceptance counts only in the round it was given.
    function testAnAcceptedReplacementIsStillCancelledAndVoided() public {
        uint256 newKey = 0xA0B2;
        address newSigner = vm.addr(newKey);
        bytes32 action = proposeOn(deposit, "setSigner", abi.encode(uint8(2), newSigner), "salt");
        acceptSeatAs(deposit, newKey, 2, newSigner, "salt");
        uint256 until = block.timestamp + 1 hours;
        deposit.cancelProposal(action, until, cancelSignature(deposit, SIGNER1_KEY, action, until));
        vm.warp(block.timestamp + 24 hours);
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        deposit.setSigner(2, newSigner, "salt");

        // Proposed again in a later round with the same salt: the old acceptance does not count.
        vm.prank(vm.addr(PAUSER_KEY));
        deposit.disableKey(ChargeGovernance.Key.Witness); // moves the round
        proposeOn(deposit, "setSigner", abi.encode(uint8(2), newSigner), "salt");
        vm.warp(block.timestamp + 24 hours);
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        deposit.setSigner(2, newSigner, "salt");
        acceptSeatAs(deposit, newKey, 2, newSigner, "salt");
        deposit.setSigner(2, newSigner, "salt");
        assertEq(deposit.signers(2), newSigner);
    }

    /// The pauser seat needs no proof: the pauser is judged by the caller, may be a contract, and two signers
    /// replace it in a day without its consent.
    function testThePauserSeatNeedsNoProof() public {
        address contractPauser = address(usdc);
        proposeOn(deposit, "setKey", abi.encode(ChargeGovernance.Key.Pauser, contractPauser), "salt");
        vm.warp(block.timestamp + 24 hours);
        deposit.setKey(ChargeGovernance.Key.Pauser, contractPauser, "salt");
        assertEq(deposit.pauser(), contractPauser);
    }

    /// The audit proof: the pool itself and its asset were taken as signers. A contract can never sign, so it
    /// is refused; a key account lent to a contract (EIP-7702) signs with its key and is taken.
    function testAContractIsNeverASigner() public {
        toWon();
        proposeOn(pool, "setSigner", abi.encode(uint8(2), address(pool)), "one");
        proposeOn(pool, "setSigner", abi.encode(uint8(1), asset), "two");
        vm.warp(block.timestamp + 24 hours);
        vm.expectRevert(ChargeGovernance.InvalidParameters.selector);
        pool.setSigner(2, address(pool), "one");
        vm.expectRevert(ChargeGovernance.InvalidParameters.selector);
        pool.setSigner(1, asset, "two");
        assertEq(pool.signers(1), vm.addr(SIGNER2_KEY));
        assertEq(pool.signers(2), vm.addr(SIGNER3_KEY));

        address lent = vm.addr(0xE0A);
        vm.etch(lent, abi.encodePacked(hex"ef0100", address(pool)));
        replaceSigner(pool, 0xE0A, 2, "three");
        assertEq(pool.signers(2), lent);
    }

    function testADeploymentWithAContractSignerFails() public {
        ChargeGovernance.Keys memory withContract = keys();
        withContract.signers[1] = address(usdc);
        vm.expectRevert(ChargeGovernance.InvalidParameters.selector);
        new ChargeDeposit(withContract, depositConfig(address(pool)));
        toWon();
        vm.expectRevert(ChargeGovernance.InvalidParameters.selector);
        new WonPool(withContract, poolConfig(address(deposit)));

        // A contract pauser is still taken: the pauser calls, it does not sign.
        ChargeGovernance.Keys memory contractPauser = keys();
        contractPauser.pauser = address(usdc);
        toSource();
        new ChargeDeposit(contractPauser, depositConfig(address(pool)));
    }

    // ---- two signers stop payouts at once ----

    /// A payout for a quote nobody deposited for: relay, quote and confirmation keys used together.
    function payUnbacked(uint256 wonAmount, address to) internal returns (bool ok) {
        ChargeTypes.Quote memory quote = quoteForWon(wonAmount, to);
        quote.payer = to;
        try this.payItExternal(quote, false) {
            ok = true;
        } catch {}
    }

    function drain(uint256 round) internal returns (uint256 taken) {
        for (uint256 i; i < 40; ++i) {
            address to = address(uint160(0xBAD000 + round * 100 + i / 3));
            if (payUnbacked(MAX_WON, to)) taken += MAX_WON;
        }
    }

    /// The audit proof: relay, quote, confirmation and pauser keys leaked together. Two honest signers stop
    /// payouts the moment they see it, instead of waiting a day for a new pauser.
    function testTwoSignersStopTheLeakedHotKeysAtOnce() public {
        toWon();
        assertEq(drain(0), TOTAL_DAILY);
        uint256 until = block.timestamp + 1 hours;
        vm.expectEmit(address(pool));
        emit PaysPausedSet(true);
        pool.pausePaysBySigners(until, two(pool, "pausePaysBySigners", bytes32(0), pool.pauseRound(), until));
        assertTrue(pool.paysPaused());
        vm.warp(block.timestamp + 26 hours);
        assertEq(drain(1), 0);
        assertEq(POOL_SIZE - assetBalance(address(pool)), TOTAL_DAILY, "lost: what went before the stop");

        // The leaked pauser cannot undo it.
        vm.prank(vm.addr(PAUSER_KEY));
        pool.pausePays();
        assertTrue(pool.paysPaused());
    }

    function testAPauseBySignersIsTwoSignersOnceAndOnlyAPause() public {
        toWon();
        uint256 until = block.timestamp + 1 hours;
        uint256 round = pool.pauseRound();
        bytes32 digest = pool.actionDigest(keccak256("pausePaysBySigners"), bytes32(0), round, until);

        bytes[2] memory oneSignerAndThePauser = [sign(SIGNER1_KEY, digest), sign(PAUSER_KEY, digest)];
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        pool.pausePaysBySigners(until, oneSignerAndThePauser);
        bytes[2] memory sameSigner = [sign(SIGNER1_KEY, digest), sign(SIGNER1_KEY, digest)];
        vm.expectRevert(ChargeGovernance.SignersNotDistinct.selector);
        pool.pausePaysBySigners(until, sameSigner);
        // An unpause signature is no pause signature.
        bytes[2] memory unpause = two(pool, "unpausePays", bytes32(0), round, until);
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        pool.pausePaysBySigners(until, unpause);
        // Signed for the deposit contract's domain.
        toSource();
        bytes[2] memory otherDomain = two(deposit, "pausePaysBySigners", bytes32(0), round, until);
        toWon();
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        pool.pausePaysBySigners(until, otherDomain);

        bytes[2] memory pause = two(pool, "pausePaysBySigners", bytes32(0), round, until);
        pool.pausePaysBySigners(until, pause);
        assertEq(pool.pauseRound(), round + 1);
        vm.expectRevert(ChargeGovernance.InvalidState.selector);
        pool.pausePaysBySigners(until, pause); // already stopped
        // The pause signature does not unpause.
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        pool.unpausePays(until, pause);

        pool.unpausePays(until, two(pool, "unpausePays", bytes32(0), round + 1, until));
        assertFalse(pool.paysPaused());
        // Once used, the round has moved.
        vm.expectRevert(ChargeGovernance.Unauthorized.selector);
        pool.pausePaysBySigners(until, pause);
        vm.warp(until);
        bytes[2] memory late = two(pool, "pausePaysBySigners", bytes32(0), pool.pauseRound(), until);
        vm.expectRevert(ChargeGovernance.InvalidTime.selector);
        pool.pausePaysBySigners(until, late);
    }

    /// The daily window, exactly: hourly buckets, the current hour and the 24 before it. A limit filled in the
    /// last second of an hour is free again 24 hours and one second later, and not one second earlier.
    function testTheDailyWindowOpensAgainAfterTwentyFourHoursAndOneSecond() public {
        toWon();
        fundPool(3 * TOTAL_DAILY); // enough for every window below
        vm.warp((block.timestamp / 1 hours + 1) * 1 hours - 1); // the last second of an hour
        uint256 filledAt = block.timestamp;
        assertEq(drain(0), TOTAL_DAILY);
        vm.warp(filledAt + 24 hours);
        assertEq(drain(1), 0);
        vm.warp(filledAt + 24 hours + 1);
        assertEq(drain(2), TOTAL_DAILY);

        // Filled in the first second of an hour, it is free 25 hours later.
        uint256 start = (block.timestamp / 1 hours + 30) * 1 hours;
        vm.warp(start);
        assertEq(drain(3), TOTAL_DAILY);
        vm.warp(start + 25 hours - 1);
        assertEq(drain(4), 0);
        vm.warp(start + 25 hours);
        assertEq(drain(5), TOTAL_DAILY);
    }

    // ---- a treasury that cannot receive ----

    function testTheTreasuryIsNeverTheToken() public {
        ChargeDeposit.Config memory config = depositConfig(address(pool));
        config.treasury = address(usdc);
        vm.expectRevert(ChargeGovernance.InvalidParameters.selector);
        new ChargeDeposit(keys(), config);
        toWon();
        WonPool.Config memory poolValues = poolConfig(address(deposit));
        poolValues.treasury = asset;
        vm.expectRevert(ChargeGovernance.InvalidParameters.selector);
        new WonPool(keys(), poolValues);
    }
}
